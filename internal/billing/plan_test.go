package billing

import (
	"testing"
	"time"
)

func TestEffective(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	trialRunning := now.Add(time.Hour)
	trialOver := now.Add(-time.Hour)

	tests := []struct {
		name        string
		sub         *Subscription
		trialEndsAt time.Time
		want        Plan
	}{
		{"trial running, no subscription", nil, trialRunning, PlanTrial},
		{"trial over, no subscription", nil, trialOver, PlanNone},
		{"active essentiel", &Subscription{Plan: PlanEssentiel, Status: "active"}, trialOver, PlanEssentiel},
		{"pro trialing at stripe", &Subscription{Plan: PlanPro, Status: "trialing"}, trialRunning, PlanPro},
		{"past due keeps the plan", &Subscription{Plan: PlanPro, Status: "past_due"}, trialOver, PlanPro},
		{"canceled, trial over", &Subscription{Plan: PlanPro, Status: "canceled"}, trialOver, PlanNone},
		{"unpaid, trial running", &Subscription{Plan: PlanEssentiel, Status: "unpaid"}, trialRunning, PlanTrial},
		{"paused", &Subscription{Plan: PlanPro, Status: "paused"}, trialOver, PlanNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Effective(tt.sub, tt.trialEndsAt, now); got != tt.want {
				t.Errorf("Effective() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLimits(t *testing.T) {
	tests := []struct {
		plan       Plan
		workspaces int
		guests     int
		invite     bool
	}{
		{PlanNone, 0, 0, false},
		{PlanEssentiel, 2, 2, false},
		{PlanPro, -1, -1, true},
		{PlanTrial, -1, -1, true},
	}
	for _, tt := range tests {
		t.Run(string(tt.plan), func(t *testing.T) {
			if got := EditableWorkspaces(tt.plan); got != tt.workspaces {
				t.Errorf("EditableWorkspaces() = %d, want %d", got, tt.workspaces)
			}
			if got := GuestLimit(tt.plan); got != tt.guests {
				t.Errorf("GuestLimit() = %d, want %d", got, tt.guests)
			}
			if got := CanInviteMembers(tt.plan); got != tt.invite {
				t.Errorf("CanInviteMembers() = %v, want %v", got, tt.invite)
			}
		})
	}
}

func TestWorkspaceReadOnly(t *testing.T) {
	tests := []struct {
		name   string
		plan   Plan
		rank   int
		member bool
		want   bool
	}{
		{"pro, any workspace", PlanPro, 10, true, false},
		{"trial, any workspace", PlanTrial, 10, false, false},
		{"essentiel owner, 2nd workspace", PlanEssentiel, 2, false, false},
		{"essentiel owner, 3rd workspace", PlanEssentiel, 3, false, true},
		{"essentiel member, 1st workspace", PlanEssentiel, 1, true, true},
		{"none owner, 1st workspace", PlanNone, 1, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WorkspaceReadOnly(tt.plan, tt.rank, tt.member); got != tt.want {
				t.Errorf("WorkspaceReadOnly() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBilledMembers(t *testing.T) {
	if got := BilledMembers(PlanPro, 5); got != 5 {
		t.Errorf("BilledMembers(pro, 5) = %d, want 5", got)
	}
	// The trial bills nothing: the quantity is set when the user subscribes.
	for _, p := range []Plan{PlanEssentiel, PlanTrial, PlanNone} {
		if got := BilledMembers(p, 5); got != 0 {
			t.Errorf("BilledMembers(%s, 5) = %d, want 0", p, got)
		}
	}
}
