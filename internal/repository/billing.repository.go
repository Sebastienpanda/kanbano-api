package repository

import (
	"context"
	"kanbano-api/internal/billing"
	"kanbano-api/internal/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BillingRepository struct {
	db *pgxpool.Pool
}

func NewBillingRepository(db *pgxpool.Pool) *BillingRepository {
	return &BillingRepository{db: db}
}

// GetAccount returns what the billing of the user is computed from.
func (r *BillingRepository) GetAccount(ctx context.Context, userID uuid.UUID) (models.BillingAccount, error) {
	return queryStruct[models.BillingAccount](ctx, r.db, `
		SELECT
			u.id,
			u.email,
			u.name,
			u.trial_ends_at,
			u.stripe_customer_id,
			s.stripe_subscription_id,
			s.plan,
			s.status,
			s.current_period_end,
			s.cancel_at_period_end,
			(
				SELECT COUNT(*)::int
				FROM organisations o
				JOIN organisation_members om ON om.organisation_id = o.id
				WHERE o.user_id = u.id
				  AND o.deleted_at IS NULL
			) AS members
		FROM users u
		LEFT JOIN subscriptions s ON s.user_id = u.id
		WHERE u.id = $1
		`,
		userID)
}

// OrganisationOwner returns the owner of the organisation, pgx.ErrNoRows if
// it does not exist.
func (r *BillingRepository) OrganisationOwner(ctx context.Context, organisationID uuid.UUID) (uuid.UUID, error) {
	var ownerID uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT user_id FROM organisations WHERE id = $1 AND deleted_at IS NULL
		`,
		organisationID).Scan(&ownerID)
	return ownerID, err
}

// CountWorkspaces returns the workspaces of the organisation, deleted ones
// aside.
func (r *BillingRepository) CountWorkspaces(ctx context.Context, organisationID uuid.UUID) (int, error) {
	var count int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM workspaces WHERE organisation_id = $1 AND deleted_at IS NULL
		`,
		organisationID).Scan(&count)
	return count, err
}

// CountGuests returns the guests of the workspace's organisation, all tasks
// together: accepted, or invited and not expired yet. A guest counts once
// whatever their number of tasks; exceptEmail (an email about to be
// invited) is left out, so that inviting someone already counted is free.
func (r *BillingRepository) CountGuests(ctx context.Context, workspaceID uuid.UUID, exceptEmail string) (int, error) {
	var count int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(DISTINCT LOWER(tg.email))::int
		FROM task_guests tg
		JOIN tasks t ON t.id = tg.task_id
		JOIN columns c ON c.id = t.column_id
		JOIN workspaces w ON w.id = c.workspace_id
		WHERE w.organisation_id = (SELECT organisation_id FROM workspaces WHERE id = $1)
		  AND t.deleted_at IS NULL
		  AND (tg.status = 'accepted' OR (tg.status = 'pending' AND tg.expires_at > NOW()))
		  AND LOWER(tg.email) <> LOWER($2)
		`,
		workspaceID,
		exceptEmail).Scan(&count)
	return count, err
}

// SetCustomerID records the Stripe customer of the user, unless one is
// already recorded: it then returns that one, so that two concurrent
// requests end up with the same customer.
func (r *BillingRepository) SetCustomerID(ctx context.Context, userID uuid.UUID, customerID string) (string, error) {
	var recorded string
	err := r.db.QueryRow(ctx, `
		UPDATE users
		SET stripe_customer_id = COALESCE(stripe_customer_id, $2)
		WHERE id = $1
		RETURNING stripe_customer_id
		`,
		userID,
		customerID).Scan(&recorded)
	return recorded, err
}

// UserIDByCustomer returns the user of a Stripe customer, pgx.ErrNoRows if
// none.
func (r *BillingRepository) UserIDByCustomer(ctx context.Context, customerID string) (uuid.UUID, error) {
	var userID uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT id FROM users WHERE stripe_customer_id = $1
		`,
		customerID).Scan(&userID)
	return userID, err
}

// SaveSubscription records the subscription of the user as read from
// Stripe. A user has one subscription: a new one replaces the previous,
// but a late event of an ended subscription never replaces one Stripe
// still grants.
func (r *BillingRepository) SaveSubscription(ctx context.Context, userID uuid.UUID, sub billing.RemoteSubscription) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO subscriptions (user_id, stripe_subscription_id, plan, status, current_period_end, cancel_at_period_end)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id) DO UPDATE SET
			stripe_subscription_id = EXCLUDED.stripe_subscription_id,
			plan                   = EXCLUDED.plan,
			status                 = EXCLUDED.status,
			current_period_end     = EXCLUDED.current_period_end,
			cancel_at_period_end   = EXCLUDED.cancel_at_period_end,
			updated_at             = NOW()
		WHERE subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
		   OR subscriptions.status NOT IN ('active', 'trialing', 'past_due')
		   OR EXCLUDED.status IN ('active', 'trialing', 'past_due')
		`,
		userID,
		sub.ID,
		string(sub.Plan),
		sub.Status,
		sub.CurrentPeriodEnd,
		sub.CancelAtPeriodEnd)
	return err
}

// EventProcessed reports whether the Stripe event was already processed.
func (r *BillingRepository) EventProcessed(ctx context.Context, eventID string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM stripe_events WHERE id = $1)
		`,
		eventID).Scan(&exists)
	return exists, err
}

// MarkEventProcessed records that the Stripe event was processed.
func (r *BillingRepository) MarkEventProcessed(ctx context.Context, eventID, eventType string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO stripe_events (id, type) VALUES ($1, $2)
		ON CONFLICT (id) DO NOTHING
		`,
		eventID,
		eventType)
	return err
}
