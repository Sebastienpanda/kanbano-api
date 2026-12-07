// Package billing holds the Kanbano plans and what each one allows, as pure
// functions like the permissions package, along with the Stripe client.
//
// Every user has a 14-day trial from sign-up, with no card and nothing
// created at Stripe, then their own plan: Essentiel (5 €/month) or Pro
// (10 €/month). An organisation's workspaces follow its owner's plan: the
// owner of a Pro organisation also pays for its members (free up to the
// 2nd, 2 € from the 3rd), and its members pay nothing for it.
package billing

import "time"

// Plan is what a user is entitled to: a paid plan, the trial, or nothing.
type Plan string

const (
	// PlanNone is a user whose trial is over, with no subscription in good
	// standing: their organisation is read-only.
	PlanNone Plan = "none"
	// PlanTrial is a user in their trial: everything of Pro.
	PlanTrial     Plan = "trial"
	PlanEssentiel Plan = "essentiel"
	PlanPro       Plan = "pro"
)

// TrialDays is the length of the trial, from sign-up.
const TrialDays = 14

// EssentielWorkspaces is the number of editable workspaces with Essentiel.
// The others stay visible, read-only: the most recently modified ones are
// the editable ones.
const EssentielWorkspaces = 2

// EssentielGuests is the number of guests an Essentiel organisation may
// have on its tasks, all tasks together.
const EssentielGuests = 2

// Subscription is the part of a Stripe subscription the plan depends on.
type Subscription struct {
	Plan   Plan
	Status string
}

// paidStatuses are the Stripe statuses granting the plan. past_due keeps it
// while Stripe retries the payment; unpaid, canceled, paused and incomplete
// drop it.
var paidStatuses = map[string]bool{
	"active":   true,
	"trialing": true,
	"past_due": true,
}

// Effective returns the plan a user is entitled to at now: their
// subscription when Stripe grants it, else the trial until trialEndsAt,
// else PlanNone.
func Effective(sub *Subscription, trialEndsAt, now time.Time) Plan {
	if sub != nil && paidStatuses[sub.Status] {
		return sub.Plan
	}
	if now.Before(trialEndsAt) {
		return PlanTrial
	}
	return PlanNone
}

// IsProLike reports whether the plan grants everything: Pro or the trial.
func IsProLike(p Plan) bool {
	return p == PlanPro || p == PlanTrial
}

// EditableWorkspaces returns how many workspaces of their organisation an
// owner with the plan may edit (and create), -1 for no limit.
func EditableWorkspaces(p Plan) int {
	switch {
	case IsProLike(p):
		return -1
	case p == PlanEssentiel:
		return EssentielWorkspaces
	default:
		return 0
	}
}

// WorkspaceReadOnly reports whether a workspace of an organisation whose
// owner has the plan is read-only. rank is the workspace's position among
// the organisation's workspaces, the most recently modified first (1).
// member is true for an admin or member of the organisation, false for its
// owner or a guest.
func WorkspaceReadOnly(p Plan, rank int, member bool) bool {
	if limit := EditableWorkspaces(p); limit >= 0 && rank > limit {
		return true
	}
	return member && !MembersCanEdit(p)
}

// CanInviteMembers reports whether an owner with the plan may invite
// members into their organisation and share its workspaces with them.
func CanInviteMembers(p Plan) bool {
	return IsProLike(p)
}

// MembersCanEdit reports whether the members of an organisation whose
// owner has the plan may edit its workspaces. Without Pro, they keep a
// read-only access to what was shared with them.
func MembersCanEdit(p Plan) bool {
	return IsProLike(p)
}

// GuestLimit returns how many guests an organisation whose owner has the
// plan may have on its tasks, -1 for no limit.
func GuestLimit(p Plan) int {
	switch {
	case IsProLike(p):
		return -1
	case p == PlanEssentiel:
		return EssentielGuests
	default:
		return 0
	}
}

// BilledMembers returns the member quantity sent to Stripe for an owner
// with the plan: every member of the organisation (the owner and the
// guests are not members) with Pro, none otherwise. Stripe's tiered price
// makes the first 2 free.
func BilledMembers(p Plan, members int) int64 {
	if p != PlanPro {
		return 0
	}
	return int64(members)
}
