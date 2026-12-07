package billing

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/stripe/stripe-go/v87"
)

// Lookup keys of the Stripe prices: the code never holds a price ID, so the
// same code runs against the sandbox and the live account.
const (
	lookupKeyEssentiel = "kanbano_essentiel_monthly"
	lookupKeyPro       = "kanbano_pro_monthly"
	lookupKeyMember    = "kanbano_member_monthly"
)

// minTrialCarryOver is the shortest trial Stripe accepts on a new
// subscription: a user subscribing with less than that left in their trial
// pays right away.
const minTrialCarryOver = 48 * time.Hour

// ErrNoPlanItem is returned when a Stripe subscription has no Essentiel or
// Pro price, which only a manual edit in the Stripe Dashboard can cause.
var ErrNoPlanItem = errors.New("stripe subscription has no plan item")

// Client wraps the Stripe API calls of Kanbano.
type Client struct {
	sc            *stripe.Client
	webhookSecret string

	pricesOnce sync.Mutex
	prices     map[string]string // lookup key -> price ID
}

// NewClient returns the Stripe client, or nil when secretKey is empty: the
// billing routes then answer 503.
func NewClient(secretKey, webhookSecret string) *Client {
	if secretKey == "" {
		return nil
	}
	return &Client{sc: stripe.NewClient(secretKey), webhookSecret: webhookSecret}
}

// priceID returns the ID of the price with the lookup key, resolved once
// for all the prices.
func (c *Client) priceID(ctx context.Context, lookupKey string) (string, error) {
	c.pricesOnce.Lock()
	defer c.pricesOnce.Unlock()

	if c.prices == nil {
		prices := make(map[string]string, 3)
		params := &stripe.PriceListParams{
			Active:     stripe.Bool(true),
			LookupKeys: stripe.StringSlice([]string{lookupKeyEssentiel, lookupKeyPro, lookupKeyMember}),
		}
		for price, err := range c.sc.V1Prices.List(ctx, params).All(ctx) {
			if err != nil {
				return "", err
			}
			prices[price.LookupKey] = price.ID
		}
		c.prices = prices
	}

	id, ok := c.prices[lookupKey]
	if !ok {
		return "", fmt.Errorf("no active stripe price with lookup key %q", lookupKey)
	}
	return id, nil
}

func planLookupKey(p Plan) (string, error) {
	switch p {
	case PlanEssentiel:
		return lookupKeyEssentiel, nil
	case PlanPro:
		return lookupKeyPro, nil
	default:
		return "", fmt.Errorf("plan %q cannot be subscribed to", p)
	}
}

// CreateCustomer creates the Stripe customer of a user. The user ID in the
// metadata only helps finding them in the Dashboard: events are mapped back
// to the user by the customer ID.
func (c *Client) CreateCustomer(ctx context.Context, userID, email string, name *string) (string, error) {
	params := &stripe.CustomerCreateParams{
		Email:    stripe.String(email),
		Metadata: map[string]string{"user_id": userID},
	}
	params.SetIdempotencyKey("customer-" + userID)
	if name != nil {
		params.Name = name
	}
	customer, err := c.sc.V1Customers.Create(ctx, params)
	if err != nil {
		return "", err
	}
	return customer.ID, nil
}

// CheckoutParams describes the subscription a user is about to pay for.
type CheckoutParams struct {
	CustomerID  string
	Plan        Plan
	Members     int64
	TrialEndsAt time.Time
	SuccessURL  string
	CancelURL   string
}

// CreateCheckout returns the URL of the Stripe Checkout page subscribing the
// customer to the plan. What is left of the trial carries over: the first
// payment happens when it ends.
func (c *Client) CreateCheckout(ctx context.Context, p CheckoutParams) (string, error) {
	planKey, err := planLookupKey(p.Plan)
	if err != nil {
		return "", err
	}
	planPrice, err := c.priceID(ctx, planKey)
	if err != nil {
		return "", err
	}

	lineItems := []*stripe.CheckoutSessionCreateLineItemParams{
		{Price: stripe.String(planPrice), Quantity: stripe.Int64(1)},
	}
	if p.Members > 0 {
		memberPrice, err := c.priceID(ctx, lookupKeyMember)
		if err != nil {
			return "", err
		}
		lineItems = append(lineItems, &stripe.CheckoutSessionCreateLineItemParams{
			Price: stripe.String(memberPrice), Quantity: stripe.Int64(p.Members),
		})
	}

	subscriptionData := &stripe.CheckoutSessionCreateSubscriptionDataParams{}
	if time.Until(p.TrialEndsAt) > minTrialCarryOver {
		subscriptionData.TrialEnd = stripe.Int64(p.TrialEndsAt.Unix())
	}

	identifier, err := integrationIdentifier()
	if err != nil {
		return "", err
	}

	// No payment_method_types: Stripe offers the payment methods enabled in
	// the Dashboard.
	session, err := c.sc.V1CheckoutSessions.Create(ctx, &stripe.CheckoutSessionCreateParams{
		Mode:                  stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		Customer:              stripe.String(p.CustomerID),
		LineItems:             lineItems,
		SubscriptionData:      subscriptionData,
		Locale:                stripe.String("fr"),
		SuccessURL:            stripe.String(p.SuccessURL),
		CancelURL:             stripe.String(p.CancelURL),
		IntegrationIdentifier: stripe.String(identifier),
	})
	if err != nil {
		return "", err
	}
	return session.URL, nil
}

// integrationIdentifier tags the Checkout sessions in the Dashboard, with
// the 8 random letters suffix Stripe asks for.
func integrationIdentifier() (string, error) {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	suffix := make([]byte, 8)
	for i := range suffix {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if err != nil {
			return "", err
		}
		suffix[i] = letters[n.Int64()]
	}
	return "kanbano-subscription-" + string(suffix), nil
}

// CreatePortal returns the URL of the Stripe customer portal, where the
// customer updates their card, downloads their invoices or cancels.
func (c *Client) CreatePortal(ctx context.Context, customerID, returnURL string) (string, error) {
	session, err := c.sc.V1BillingPortalSessions.Create(ctx, &stripe.BillingPortalSessionCreateParams{
		Customer:  stripe.String(customerID),
		ReturnURL: stripe.String(returnURL),
		Locale:    stripe.String("fr"),
	})
	if err != nil {
		return "", err
	}
	return session.URL, nil
}

// RemoteSubscription is a subscription as read from Stripe.
type RemoteSubscription struct {
	ID                string
	CustomerID        string
	Plan              Plan
	Status            string
	CurrentPeriodEnd  *time.Time
	CancelAtPeriodEnd bool

	planItemID   string
	memberItemID string
	members      int64
}

// GetSubscription reads a subscription from Stripe.
func (c *Client) GetSubscription(ctx context.Context, id string) (RemoteSubscription, error) {
	sub, err := c.sc.V1Subscriptions.Retrieve(ctx, id, nil)
	if err != nil {
		return RemoteSubscription{}, err
	}

	remote := RemoteSubscription{
		ID:                sub.ID,
		Status:            string(sub.Status),
		CancelAtPeriodEnd: sub.CancelAtPeriodEnd || sub.CancelAt > 0,
	}
	if sub.Customer != nil {
		remote.CustomerID = sub.Customer.ID
	}
	if sub.Items != nil {
		for _, item := range sub.Items.Data {
			if item.Price == nil {
				continue
			}
			switch item.Price.LookupKey {
			case lookupKeyEssentiel, lookupKeyPro:
				remote.Plan = PlanEssentiel
				if item.Price.LookupKey == lookupKeyPro {
					remote.Plan = PlanPro
				}
				remote.planItemID = item.ID
				if item.CurrentPeriodEnd > 0 {
					end := time.Unix(item.CurrentPeriodEnd, 0)
					remote.CurrentPeriodEnd = &end
				}
			case lookupKeyMember:
				remote.memberItemID = item.ID
				remote.members = item.Quantity
			}
		}
	}
	if remote.planItemID == "" {
		return remote, ErrNoPlanItem
	}
	return remote, nil
}

// ChangePlan moves the subscription to the plan, with the member quantity
// it bills (see BilledMembers). Stripe prorates the difference on the next
// invoice.
func (c *Client) ChangePlan(ctx context.Context, sub RemoteSubscription, plan Plan, members int64) error {
	planKey, err := planLookupKey(plan)
	if err != nil {
		return err
	}
	planPrice, err := c.priceID(ctx, planKey)
	if err != nil {
		return err
	}

	items := []*stripe.SubscriptionUpdateItemParams{
		{ID: stripe.String(sub.planItemID), Price: stripe.String(planPrice)},
	}
	memberItem, err := c.memberItemParams(ctx, sub, members)
	if err != nil {
		return err
	}
	if memberItem != nil {
		items = append(items, memberItem)
	}

	_, err = c.sc.V1Subscriptions.Update(ctx, sub.ID, &stripe.SubscriptionUpdateParams{
		Items:             items,
		ProrationBehavior: stripe.String("create_prorations"),
	})
	return err
}

// SyncMembers sets the member quantity billed by the subscription, when it
// changed. Two webhooks of the same subscription may sync at once: when the
// update fails, the subscription is read again and the update retried once.
func (c *Client) SyncMembers(ctx context.Context, sub RemoteSubscription, members int64) error {
	err := c.syncMembers(ctx, sub, members)
	if err == nil {
		return nil
	}
	fresh, getErr := c.GetSubscription(ctx, sub.ID)
	if getErr != nil {
		return errors.Join(err, getErr)
	}
	return c.syncMembers(ctx, fresh, members)
}

func (c *Client) syncMembers(ctx context.Context, sub RemoteSubscription, members int64) error {
	memberItem, err := c.memberItemParams(ctx, sub, members)
	if err != nil || memberItem == nil {
		return err
	}
	_, err = c.sc.V1Subscriptions.Update(ctx, sub.ID, &stripe.SubscriptionUpdateParams{
		Items:             []*stripe.SubscriptionUpdateItemParams{memberItem},
		ProrationBehavior: stripe.String("create_prorations"),
	})
	return err
}

// memberItemParams returns the item update setting the member quantity, nil
// when there is nothing to change. The item is removed at 0 member.
func (c *Client) memberItemParams(ctx context.Context, sub RemoteSubscription, members int64) (*stripe.SubscriptionUpdateItemParams, error) {
	switch {
	case sub.memberItemID == "" && members == 0:
		return nil, nil
	case sub.memberItemID == "":
		memberPrice, err := c.priceID(ctx, lookupKeyMember)
		if err != nil {
			return nil, err
		}
		return &stripe.SubscriptionUpdateItemParams{Price: stripe.String(memberPrice), Quantity: stripe.Int64(members)}, nil
	case members == 0:
		return &stripe.SubscriptionUpdateItemParams{ID: stripe.String(sub.memberItemID), Deleted: stripe.Bool(true)}, nil
	case members == sub.members:
		return nil, nil
	default:
		return &stripe.SubscriptionUpdateItemParams{ID: stripe.String(sub.memberItemID), Quantity: stripe.Int64(members)}, nil
	}
}

// ConstructEvent checks the signature of a webhook and decodes its event.
func (c *Client) ConstructEvent(payload []byte, signature string) (stripe.Event, error) {
	if c.webhookSecret == "" {
		return stripe.Event{}, errors.New("STRIPE_WEBHOOK_SECRET is not set")
	}
	return c.sc.ConstructEvent(payload, signature, c.webhookSecret)
}

// ChargeCustomer returns the customer of a charge, for the dispute events
// which only carry the charge ID.
func (c *Client) ChargeCustomer(ctx context.Context, chargeID string) (string, error) {
	charge, err := c.sc.V1Charges.Retrieve(ctx, chargeID, nil)
	if err != nil {
		return "", err
	}
	if charge.Customer == nil {
		return "", nil
	}
	return charge.Customer.ID, nil
}
