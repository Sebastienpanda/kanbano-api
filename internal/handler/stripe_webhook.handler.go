package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"kanbano-api/internal/logging"
	"kanbano-api/internal/utils"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/stripe/stripe-go/v87"
)

// maxStripeEventBytes caps the body of a Stripe webhook.
const maxStripeEventBytes = 1 << 20

// StripeWebhook receives the Stripe events, authenticated by their
// signature rather than a JWT. Each subscription event only tells which
// subscription changed: it is then read again from Stripe, so that events
// arriving late or out of order never record a stale state. An error
// answers 500, and Stripe sends the event again later.
func (h *BillingHandler) StripeWebhook(w http.ResponseWriter, r *http.Request) {
	if h.stripe == nil {
		utils.RespondError(w, http.StatusServiceUnavailable, "billing is not configured")
		return
	}

	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxStripeEventBytes))
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, "could not read body")
		return
	}
	event, err := h.stripe.ConstructEvent(payload, r.Header.Get("Stripe-Signature"))
	if err != nil {
		utils.RespondError(w, http.StatusBadRequest, "invalid signature")
		return
	}

	ctx := r.Context()
	processed, err := h.repo.EventProcessed(ctx, event.ID)
	if err != nil {
		h.webhookFailed(w, event, err)
		return
	}
	if !processed {
		if err := h.handleEvent(ctx, event); err != nil {
			h.webhookFailed(w, event, err)
			return
		}
		if err := h.repo.MarkEventProcessed(ctx, event.ID, string(event.Type)); err != nil {
			h.webhookFailed(w, event, err)
			return
		}
	}

	utils.RespondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *BillingHandler) webhookFailed(w http.ResponseWriter, event stripe.Event, err error) {
	logging.Logger.Error("stripe webhook failed",
		slog.String("event_id", event.ID),
		slog.String("event_type", string(event.Type)),
		slog.Any("error", err),
	)
	utils.RespondError(w, http.StatusInternalServerError, "webhook processing failed")
}

// handleEvent processes the events the webhook acts on; the others are
// acknowledged and ignored.
func (h *BillingHandler) handleEvent(ctx context.Context, event stripe.Event) error {
	switch event.Type {
	case "checkout.session.completed":
		return h.onCheckoutCompleted(ctx, event)
	case "customer.subscription.created",
		"customer.subscription.updated",
		"customer.subscription.deleted",
		"customer.subscription.paused",
		"customer.subscription.resumed":
		return h.onSubscriptionChanged(ctx, event)
	case "invoice.paid", "invoice.payment_failed":
		return h.onInvoice(ctx, event)
	case "charge.refunded":
		return h.onChargeRefunded(ctx, event)
	case "charge.dispute.created":
		return h.onDisputeCreated(ctx, event)
	}
	return nil
}

func (h *BillingHandler) onCheckoutCompleted(ctx context.Context, event stripe.Event) error {
	var session stripe.CheckoutSession
	if err := json.Unmarshal(event.Data.Raw, &session); err != nil {
		return err
	}
	if session.Mode != stripe.CheckoutSessionModeSubscription || session.Subscription == nil {
		return nil
	}
	return h.syncSubscription(ctx, session.Subscription.ID)
}

func (h *BillingHandler) onSubscriptionChanged(ctx context.Context, event stripe.Event) error {
	var sub stripe.Subscription
	if err := json.Unmarshal(event.Data.Raw, &sub); err != nil {
		return err
	}
	return h.syncSubscription(ctx, sub.ID)
}

func (h *BillingHandler) onInvoice(ctx context.Context, event stripe.Event) error {
	var invoice stripe.Invoice
	if err := json.Unmarshal(event.Data.Raw, &invoice); err != nil {
		return err
	}
	if invoice.Parent == nil || invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil {
		return nil
	}
	subscriptionID := invoice.Parent.SubscriptionDetails.Subscription.ID
	if event.Type == "invoice.payment_failed" {
		logging.Logger.Warn("stripe invoice payment failed",
			slog.String("invoice_id", invoice.ID),
			slog.String("subscription_id", subscriptionID),
		)
	}
	return h.syncSubscription(ctx, subscriptionID)
}

func (h *BillingHandler) onChargeRefunded(ctx context.Context, event stripe.Event) error {
	var charge stripe.Charge
	if err := json.Unmarshal(event.Data.Raw, &charge); err != nil {
		return err
	}
	logging.Logger.Warn("stripe charge refunded",
		slog.String("charge_id", charge.ID),
		slog.Int64("amount_refunded", charge.AmountRefunded),
	)
	if charge.Customer == nil {
		return nil
	}
	return h.syncCustomer(ctx, charge.Customer.ID)
}

func (h *BillingHandler) onDisputeCreated(ctx context.Context, event stripe.Event) error {
	var dispute stripe.Dispute
	if err := json.Unmarshal(event.Data.Raw, &dispute); err != nil {
		return err
	}
	// A dispute is answered in the Stripe Dashboard, before its deadline.
	logging.Logger.Error("stripe dispute created: answer it in the Stripe Dashboard",
		slog.String("dispute_id", dispute.ID),
		slog.String("reason", string(dispute.Reason)),
		slog.Int64("amount", dispute.Amount),
	)
	if dispute.Charge == nil {
		return nil
	}
	customerID, err := h.stripe.ChargeCustomer(ctx, dispute.Charge.ID)
	if err != nil || customerID == "" {
		return err
	}
	return h.syncCustomer(ctx, customerID)
}

// syncCustomer reads again the subscription of a customer's user, after a
// refund or a dispute which may have changed it.
func (h *BillingHandler) syncCustomer(ctx context.Context, customerID string) error {
	userID, err := h.repo.UserIDByCustomer(ctx, customerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	account, err := h.repo.GetAccount(ctx, userID)
	if err != nil || account.StripeSubscriptionID == nil {
		return err
	}
	return h.syncSubscription(ctx, *account.StripeSubscriptionID)
}
