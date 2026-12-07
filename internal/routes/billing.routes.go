package routes

import (
	"kanbano-api/internal/handler"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
)

func BillingRoutes(api huma.API, h *handler.BillingHandler) {
	tags := []string{"billing"}

	huma.Register(api, huma.Operation{
		OperationID: "get-billing",
		Method:      http.MethodGet,
		Path:        "/billing",
		Summary:     "Get the caller's plan",
		Description: "Returns the plan the caller is entitled to, their trial, their Stripe subscription and " +
			"what the plan allows in their organisation.",
		Tags: tags,
	}, h.Get)

	huma.Register(api, huma.Operation{
		OperationID: "create-billing-checkout",
		Method:      http.MethodPost,
		Path:        "/billing/checkout",
		Summary:     "Subscribe to a plan",
		Description: "Returns the URL of the Stripe Checkout page subscribing the caller to the plan. What is " +
			"left of the trial carries over: the first payment happens when it ends. Stripe sends the caller " +
			"back to /abonnement, and the subscription is recorded by the webhook. 409 if the caller already " +
			"has a subscription in good standing: change plan instead.",
		Tags:   tags,
		Errors: []int{http.StatusConflict, http.StatusServiceUnavailable},
	}, h.Checkout)

	huma.Register(api, huma.Operation{
		OperationID: "change-billing-plan",
		Method:      http.MethodPost,
		Path:        "/billing/plan",
		Summary:     "Change plan",
		Description: "Moves the caller's subscription to the plan, prorated on the next invoice. 409 without a " +
			"subscription in good standing: subscribe first.",
		Tags:   tags,
		Errors: []int{http.StatusConflict, http.StatusServiceUnavailable},
	}, h.ChangePlan)

	huma.Register(api, huma.Operation{
		OperationID: "create-billing-portal",
		Method:      http.MethodPost,
		Path:        "/billing/portal",
		Summary:     "Open the Stripe customer portal",
		Description: "Returns the URL of the Stripe customer portal: card, invoices, cancellation. 409 if the " +
			"caller never subscribed.",
		Tags:   tags,
		Errors: []int{http.StatusConflict, http.StatusServiceUnavailable},
	}, h.Portal)
}

// StripeWebhookRoutes mounts the Stripe webhook, outside of the JWT-protected
// API: it is authenticated by its signature.
func StripeWebhookRoutes(r chi.Router, h *handler.BillingHandler) {
	r.Post("/webhooks/stripe", h.StripeWebhook)
}
