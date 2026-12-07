package handler

import (
	"context"
	"errors"
	"kanbano-api/internal/billing"
	"kanbano-api/internal/logging"
	"kanbano-api/internal/models"
	"kanbano-api/internal/permissions"
	"kanbano-api/internal/repository"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// billingPagePath is the subscription page of the dashboard, where Stripe
// sends the user back.
const billingPagePath = "/abonnement"

type BillingHandler struct {
	repo        *repository.BillingRepository
	stripe      *billing.Client
	frontendURL string
}

// NewBillingHandler returns the billing handler. stripe is nil when Stripe
// is not configured: the routes then answer 503.
func NewBillingHandler(repo *repository.BillingRepository, stripe *billing.Client, frontendURL string) *BillingHandler {
	return &BillingHandler{repo: repo, stripe: stripe, frontendURL: frontendURL}
}

// accountPlan returns the plan the account is entitled to now.
func accountPlan(a models.BillingAccount) billing.Plan {
	return billing.Effective(accountSubscription(a), a.TrialEndsAt, time.Now())
}

func accountSubscription(a models.BillingAccount) *billing.Subscription {
	if a.Plan == nil || a.Status == nil {
		return nil
	}
	return &billing.Subscription{Plan: billing.Plan(*a.Plan), Status: *a.Status}
}

// hasPaidSubscription reports whether Stripe currently grants the account
// its subscription: it then changes plan rather than subscribing again.
func hasPaidSubscription(a models.BillingAccount) bool {
	sub := accountSubscription(a)
	return sub != nil && billing.Effective(sub, time.Time{}, time.Now()) == sub.Plan
}

// Messages of the 403 answered when the plan does not allow an action.
const (
	errPlanWorkspaceLimit = "plan limit reached: upgrade to create more workspaces"
	errPlanMembers        = "plan does not allow members: upgrade to pro"
	errPlanGuestLimit     = "plan limit reached: upgrade to invite more guests"
)

// PlanOf returns the plan the user is entitled to now.
func (h *BillingHandler) PlanOf(ctx context.Context, userID uuid.UUID) (billing.Plan, error) {
	account, err := h.repo.GetAccount(ctx, userID)
	if err != nil {
		return billing.PlanNone, err
	}
	return accountPlan(account), nil
}

// requireWorkspaceSlot answers a 403 when the owner's plan does not allow
// one more workspace in their organisation.
func (h *BillingHandler) requireWorkspaceSlot(ctx context.Context, ownerID, organisationID uuid.UUID) error {
	plan, err := h.PlanOf(ctx, ownerID)
	if err != nil {
		return internalError(ctx, err)
	}
	limit := billing.EditableWorkspaces(plan)
	if limit < 0 {
		return nil
	}
	count, err := h.repo.CountWorkspaces(ctx, organisationID)
	if err != nil {
		return internalError(ctx, err)
	}
	return requirePermission(ctx, count < limit, errPlanWorkspaceLimit)
}

// requireMembersAllowed answers a 403 when the owner's plan does not allow
// members in their organisation.
func (h *BillingHandler) requireMembersAllowed(ctx context.Context, ownerID uuid.UUID) error {
	plan, err := h.PlanOf(ctx, ownerID)
	if err != nil {
		return internalError(ctx, err)
	}
	return requirePermission(ctx, billing.CanInviteMembers(plan), errPlanMembers)
}

// requireGuestSlot answers a 403 when the organisation of the workspace may
// not have one more guest than it has, email aside.
func (h *BillingHandler) requireGuestSlot(ctx context.Context, access permissions.Access, workspaceID uuid.UUID, email string) error {
	if access.GuestLimit < 0 {
		return nil
	}
	guests, err := h.repo.CountGuests(ctx, workspaceID, email)
	if err != nil {
		return internalError(ctx, err)
	}
	return requirePermission(ctx, permissions.CanAddGuest(access, guests), errPlanGuestLimit)
}

// syncMembersLater makes the owner's subscription bill their members after
// a membership change, without delaying nor failing the request: a Stripe
// error is logged.
func (h *BillingHandler) syncMembersLater(ownerID uuid.UUID) {
	if h.stripe == nil {
		return
	}
	safeGo(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := h.SyncMembers(ctx, ownerID); err != nil {
			logging.Logger.Error("failed to sync billed members",
				slog.String("owner_id", ownerID.String()),
				slog.Any("error", err),
			)
		}
	})
}

func (h *BillingHandler) requireStripe(ctx context.Context) error {
	if h.stripe == nil {
		return unavailableError(ctx, "billing is not configured")
	}
	return nil
}

func (h *BillingHandler) Get(ctx context.Context, _ *struct{}) (*JSONOutput[models.Billing], error) {
	account, err := h.repo.GetAccount(ctx, userIDFromContext(ctx))
	if err != nil {
		return nil, internalError(ctx, err)
	}

	plan := accountPlan(account)
	out := models.Billing{
		Plan:        string(plan),
		TrialEndsAt: account.TrialEndsAt,
		Members:     account.Members,
		Limits: models.BillingLimits{
			EditableWorkspaces: billing.EditableWorkspaces(plan),
			Guests:             billing.GuestLimit(plan),
			CanInviteMembers:   billing.CanInviteMembers(plan),
		},
	}
	if account.Plan != nil && account.Status != nil {
		out.Subscription = &models.BillingSubscription{
			Plan:              *account.Plan,
			Status:            *account.Status,
			CurrentPeriodEnd:  account.CurrentPeriodEnd,
			CancelAtPeriodEnd: account.CancelAtPeriodEnd != nil && *account.CancelAtPeriodEnd,
		}
	}
	return jsonBody(out), nil
}

type BillingPlanInput struct {
	Body struct {
		Plan string `json:"plan" enum:"essentiel,pro"`
	}
}

// customerID returns the Stripe customer of the account, created on first
// use.
func (h *BillingHandler) customerID(ctx context.Context, account models.BillingAccount) (string, error) {
	if account.StripeCustomerID != nil {
		return *account.StripeCustomerID, nil
	}
	created, err := h.stripe.CreateCustomer(ctx, account.ID.String(), account.Email, account.Name)
	if err != nil {
		return "", err
	}
	return h.repo.SetCustomerID(ctx, account.ID, created)
}

func (h *BillingHandler) Checkout(ctx context.Context, in *BillingPlanInput) (*JSONOutput[models.BillingRedirect], error) {
	if err := h.requireStripe(ctx); err != nil {
		return nil, err
	}
	account, err := h.repo.GetAccount(ctx, userIDFromContext(ctx))
	if err != nil {
		return nil, internalError(ctx, err)
	}
	if hasPaidSubscription(account) {
		return nil, conflictError(ctx, "already subscribed: change plan instead")
	}

	customerID, err := h.customerID(ctx, account)
	if err != nil {
		return nil, internalError(ctx, err)
	}

	plan := billing.Plan(in.Body.Plan)
	url, err := h.stripe.CreateCheckout(ctx, billing.CheckoutParams{
		CustomerID:  customerID,
		Plan:        plan,
		Members:     billing.BilledMembers(plan, account.Members),
		TrialEndsAt: account.TrialEndsAt,
		SuccessURL:  h.frontendURL + billingPagePath + "?checkout=success",
		CancelURL:   h.frontendURL + billingPagePath,
	})
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return jsonBody(models.BillingRedirect{URL: url}), nil
}

func (h *BillingHandler) Portal(ctx context.Context, _ *struct{}) (*JSONOutput[models.BillingRedirect], error) {
	if err := h.requireStripe(ctx); err != nil {
		return nil, err
	}
	account, err := h.repo.GetAccount(ctx, userIDFromContext(ctx))
	if err != nil {
		return nil, internalError(ctx, err)
	}
	if account.StripeCustomerID == nil {
		return nil, conflictError(ctx, "no subscription yet")
	}

	url, err := h.stripe.CreatePortal(ctx, *account.StripeCustomerID, h.frontendURL+billingPagePath)
	if err != nil {
		return nil, internalError(ctx, err)
	}
	return jsonBody(models.BillingRedirect{URL: url}), nil
}

func (h *BillingHandler) ChangePlan(ctx context.Context, in *BillingPlanInput) (*JSONOutput[models.Billing], error) {
	if err := h.requireStripe(ctx); err != nil {
		return nil, err
	}
	account, err := h.repo.GetAccount(ctx, userIDFromContext(ctx))
	if err != nil {
		return nil, internalError(ctx, err)
	}
	if !hasPaidSubscription(account) || account.StripeSubscriptionID == nil {
		return nil, conflictError(ctx, "no active subscription: subscribe first")
	}

	plan := billing.Plan(in.Body.Plan)
	if *account.Plan != in.Body.Plan {
		remote, err := h.stripe.GetSubscription(ctx, *account.StripeSubscriptionID)
		if err != nil {
			return nil, internalError(ctx, err)
		}
		if err := h.stripe.ChangePlan(ctx, remote, plan, billing.BilledMembers(plan, account.Members)); err != nil {
			return nil, internalError(ctx, err)
		}
		// Recorded now rather than on the webhook, so that the answer shows
		// the new plan.
		if err := h.syncSubscription(ctx, remote.ID); err != nil {
			return nil, internalError(ctx, err)
		}
	}
	return h.Get(ctx, nil)
}

// syncSubscription reads the subscription from Stripe, records it for its
// user, and makes it bill the members of their organisation.
func (h *BillingHandler) syncSubscription(ctx context.Context, subscriptionID string) error {
	remote, err := h.stripe.GetSubscription(ctx, subscriptionID)
	if errors.Is(err, billing.ErrNoPlanItem) {
		// Not a Kanbano subscription (test fixture, Dashboard): nothing to
		// record, and an error would make Stripe send it again.
		logging.Logger.Warn("ignored stripe subscription without a kanbano plan",
			slog.String("subscription_id", subscriptionID),
		)
		return nil
	}
	if err != nil {
		return err
	}

	userID, err := h.repo.UserIDByCustomer(ctx, remote.CustomerID)
	if errors.Is(err, pgx.ErrNoRows) {
		// A customer created outside Kanbano (Dashboard, another app).
		return nil
	}
	if err != nil {
		return err
	}

	if err := h.repo.SaveSubscription(ctx, userID, remote); err != nil {
		return err
	}
	return h.syncMembersOf(ctx, userID, &remote)
}

// SyncMembers makes the subscription of the owner bill the members of their
// organisation, after one joined or left it. Does nothing without Stripe or
// without a subscription in good standing.
func (h *BillingHandler) SyncMembers(ctx context.Context, ownerID uuid.UUID) error {
	if h.stripe == nil {
		return nil
	}
	return h.syncMembersOf(ctx, ownerID, nil)
}

func (h *BillingHandler) syncMembersOf(ctx context.Context, userID uuid.UUID, remote *billing.RemoteSubscription) error {
	account, err := h.repo.GetAccount(ctx, userID)
	if err != nil {
		return err
	}
	if !hasPaidSubscription(account) || account.StripeSubscriptionID == nil {
		return nil
	}
	if remote == nil || remote.ID != *account.StripeSubscriptionID {
		fresh, err := h.stripe.GetSubscription(ctx, *account.StripeSubscriptionID)
		if err != nil {
			return err
		}
		remote = &fresh
	}
	return h.stripe.SyncMembers(ctx, *remote, billing.BilledMembers(remote.Plan, account.Members))
}
