package models

import (
	"time"

	"github.com/google/uuid"
)

// BillingAccount is what the billing of a user is computed from.
type BillingAccount struct {
	ID               uuid.UUID
	Email            string
	Name             *string
	TrialEndsAt      time.Time
	StripeCustomerID *string
	// Subscription fields, nil when the user never subscribed.
	StripeSubscriptionID *string
	Plan                 *string
	Status               *string
	CurrentPeriodEnd     *time.Time
	CancelAtPeriodEnd    *bool
	// Members of the organisation the user owns (the owner and the guests
	// are not members).
	Members int
}

// Billing is the caller's plan, as shown on the subscription page.
type Billing struct {
	Plan         string               `json:"plan" enum:"none,trial,essentiel,pro" doc:"Plan the caller is entitled to now: their subscription when Stripe grants it, else the trial until trial_ends_at, else none (their organisation is read-only)"`
	TrialEndsAt  time.Time            `json:"trial_ends_at" doc:"End of the 14-day trial, past or not"`
	Subscription *BillingSubscription `json:"subscription" doc:"The caller's Stripe subscription, null if they never subscribed"`
	Members      int                  `json:"members" doc:"Members of the caller's organisation: with Pro, the first 2 are free, then 2 €/month each"`
	Limits       BillingLimits        `json:"limits"`
}

type BillingSubscription struct {
	Plan              string     `json:"plan" enum:"essentiel,pro"`
	Status            string     `json:"status" doc:"Stripe status: active, trialing, past_due, unpaid, canceled, paused, incomplete..."`
	CurrentPeriodEnd  *time.Time `json:"current_period_end" doc:"End of the paid period: next payment, or end of access when cancel_at_period_end"`
	CancelAtPeriodEnd bool       `json:"cancel_at_period_end" doc:"The subscription is cancelled and ends at current_period_end"`
}

// BillingLimits is what the plan allows in the caller's organisation.
type BillingLimits struct {
	EditableWorkspaces int  `json:"editable_workspaces" doc:"Workspaces the caller may edit and create in their organisation, -1 for no limit. Past the limit, the most recently modified ones stay editable, the others are read-only."`
	Guests             int  `json:"guests" doc:"Guests the organisation may have on its tasks, -1 for no limit"`
	CanInviteMembers   bool `json:"can_invite_members" doc:"The caller may invite members into their organisation and share its workspaces"`
}

// BillingRedirect is a Stripe page to send the caller to.
type BillingRedirect struct {
	URL string `json:"url" doc:"Stripe Checkout or customer portal URL"`
}
