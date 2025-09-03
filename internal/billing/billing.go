package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mcpdb/mcpdb/internal/auth"
)

// BillingConfig holds billing system configuration
type BillingConfig struct {
	StripeSecretKey      string             `yaml:"stripe_secret_key"`
	StripePublishableKey string             `yaml:"stripe_publishable_key"`
	WebhookSecret        string             `yaml:"webhook_secret"`
	Currency             string             `yaml:"currency"`
	TaxRate              float64            `yaml:"tax_rate"`
	TrialPeriodDays      int                `yaml:"trial_period_days"`
	GracePeriodDays      int                `yaml:"grace_period_days"`
	Plans                map[string]Plan    `yaml:"plans"`
	Features             map[string]Feature `yaml:"features"`
}

// DefaultBillingConfig returns a default billing configuration
func DefaultBillingConfig() BillingConfig {
	return BillingConfig{
		Currency:        "usd",
		TaxRate:         0.08, // 8% tax rate
		TrialPeriodDays: 14,
		GracePeriodDays: 7,
		Plans: map[string]Plan{
			"free": {
				ID:           "free",
				Name:         "Free",
				Price:        0,
				Interval:     "month",
				MaxProviders: 2,
				MaxQueries:   100,
				Features:     []string{"basic_queries", "schema_browser"},
			},
			"pro": {
				ID:           "pro",
				Name:         "Professional",
				Price:        2900, // $29.00 in cents
				Interval:     "month",
				MaxProviders: 10,
				MaxQueries:   10000,
				Features:     []string{"basic_queries", "schema_browser", "query_history", "backup_restore", "performance_monitoring"},
			},
			"enterprise": {
				ID:           "enterprise",
				Name:         "Enterprise",
				Price:        9900, // $99.00 in cents
				Interval:     "month",
				MaxProviders: -1,            // Unlimited
				MaxQueries:   -1,            // Unlimited
				Features:     []string{"*"}, // All features
			},
		},
		Features: map[string]Feature{
			"basic_queries": {
				ID:          "basic_queries",
				Name:        "Basic Queries",
				Description: "Execute SQL queries across database providers",
			},
			"schema_browser": {
				ID:          "schema_browser",
				Name:        "Schema Browser",
				Description: "Browse database schemas and table structures",
			},
			"query_history": {
				ID:          "query_history",
				Name:        "Query History",
				Description: "Save and manage query history and favorites",
			},
			"backup_restore": {
				ID:          "backup_restore",
				Name:        "Backup & Restore",
				Description: "Create and restore database backups",
			},
			"performance_monitoring": {
				ID:          "performance_monitoring",
				Name:        "Performance Monitoring",
				Description: "Monitor query performance and system metrics",
			},
			"cloud_deployment": {
				ID:          "cloud_deployment",
				Name:        "Cloud Deployment",
				Description: "Deploy MCPDB on cloud infrastructure",
			},
			"team_collaboration": {
				ID:          "team_collaboration",
				Name:        "Team Collaboration",
				Description: "Share queries and collaborate with team members",
			},
			"api_access": {
				ID:          "api_access",
				Name:        "API Access",
				Description: "Programmatic access via REST API",
			},
		},
	}
}

// Plan represents a subscription plan
type Plan struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Description     string    `json:"description,omitempty"`
	Price           int64     `json:"price"`    // Price in cents
	Interval        string    `json:"interval"` // month, year
	TrialPeriodDays int       `json:"trial_period_days"`
	MaxProviders    int       `json:"max_providers"` // -1 for unlimited
	MaxQueries      int       `json:"max_queries"`   // -1 for unlimited
	MaxUsers        int       `json:"max_users"`     // -1 for unlimited
	MaxStorage      int64     `json:"max_storage"`   // in bytes, -1 for unlimited
	Features        []string  `json:"features"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Feature represents a premium feature
type Feature struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsActive    bool   `json:"is_active"`
}

// Subscription represents a user subscription
type Subscription struct {
	ID                   string             `json:"id"`
	UserID               string             `json:"user_id"`
	PlanID               string             `json:"plan_id"`
	Status               SubscriptionStatus `json:"status"`
	StripeSubscriptionID string             `json:"stripe_subscription_id,omitempty"`
	StripeCustomerID     string             `json:"stripe_customer_id,omitempty"`
	CurrentPeriodStart   time.Time          `json:"current_period_start"`
	CurrentPeriodEnd     time.Time          `json:"current_period_end"`
	TrialEnd             *time.Time         `json:"trial_end,omitempty"`
	CancelAtPeriodEnd    bool               `json:"cancel_at_period_end"`
	CanceledAt           *time.Time         `json:"canceled_at,omitempty"`
	CreatedAt            time.Time          `json:"created_at"`
	UpdatedAt            time.Time          `json:"updated_at"`
	Usage                *UsageMetrics      `json:"usage,omitempty"`
}

// SubscriptionStatus represents subscription status
type SubscriptionStatus string

const (
	StatusTrialing   SubscriptionStatus = "trialing"
	StatusActive     SubscriptionStatus = "active"
	StatusPastDue    SubscriptionStatus = "past_due"
	StatusCanceled   SubscriptionStatus = "canceled"
	StatusUnpaid     SubscriptionStatus = "unpaid"
	StatusIncomplete SubscriptionStatus = "incomplete"
)

// UsageMetrics tracks subscription usage
type UsageMetrics struct {
	QueriesThisPeriod  int       `json:"queries_this_period"`
	ProvidersConnected int       `json:"providers_connected"`
	StorageUsed        int64     `json:"storage_used"`
	LastUpdated        time.Time `json:"last_updated"`
}

// Invoice represents a billing invoice
type Invoice struct {
	ID              string        `json:"id"`
	SubscriptionID  string        `json:"subscription_id"`
	UserID          string        `json:"user_id"`
	StripeInvoiceID string        `json:"stripe_invoice_id,omitempty"`
	Amount          int64         `json:"amount"` // in cents
	Tax             int64         `json:"tax"`
	Total           int64         `json:"total"`
	Currency        string        `json:"currency"`
	Status          InvoiceStatus `json:"status"`
	PeriodStart     time.Time     `json:"period_start"`
	PeriodEnd       time.Time     `json:"period_end"`
	DueDate         time.Time     `json:"due_date"`
	PaidAt          *time.Time    `json:"paid_at,omitempty"`
	CreatedAt       time.Time     `json:"created_at"`
	LineItems       []LineItem    `json:"line_items"`
}

// InvoiceStatus represents invoice status
type InvoiceStatus string

const (
	InvoiceDraft         InvoiceStatus = "draft"
	InvoiceOpen          InvoiceStatus = "open"
	InvoicePaid          InvoiceStatus = "paid"
	InvoiceVoid          InvoiceStatus = "void"
	InvoiceUncollectible InvoiceStatus = "uncollectible"
)

// LineItem represents an invoice line item
type LineItem struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Amount      int64  `json:"amount"`
	Quantity    int    `json:"quantity"`
	UnitAmount  int64  `json:"unit_amount"`
}

// PaymentMethod represents a payment method
type PaymentMethod struct {
	ID                    string    `json:"id"`
	UserID                string    `json:"user_id"`
	StripePaymentMethodID string    `json:"stripe_payment_method_id"`
	Type                  string    `json:"type"` // card, bank_account
	Last4                 string    `json:"last4"`
	Brand                 string    `json:"brand,omitempty"`
	ExpMonth              int       `json:"exp_month,omitempty"`
	ExpYear               int       `json:"exp_year,omitempty"`
	IsDefault             bool      `json:"is_default"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// BillingManager manages subscriptions and billing
type BillingManager struct {
	config            BillingConfig
	subscriptionStore SubscriptionStore
	invoiceStore      InvoiceStore
	paymentStore      PaymentStore
	userStore         auth.UserStore
}

// SubscriptionStore interface for subscription persistence
type SubscriptionStore interface {
	CreateSubscription(ctx context.Context, subscription *Subscription) error
	GetSubscription(ctx context.Context, subscriptionID string) (*Subscription, error)
	GetSubscriptionByUser(ctx context.Context, userID string) (*Subscription, error)
	UpdateSubscription(ctx context.Context, subscription *Subscription) error
	DeleteSubscription(ctx context.Context, subscriptionID string) error
	ListSubscriptions(ctx context.Context, filters SubscriptionFilters) ([]*Subscription, error)
}

// InvoiceStore interface for invoice persistence
type InvoiceStore interface {
	CreateInvoice(ctx context.Context, invoice *Invoice) error
	GetInvoice(ctx context.Context, invoiceID string) (*Invoice, error)
	UpdateInvoice(ctx context.Context, invoice *Invoice) error
	ListInvoices(ctx context.Context, userID string, filters InvoiceFilters) ([]*Invoice, error)
}

// PaymentStore interface for payment method persistence
type PaymentStore interface {
	CreatePaymentMethod(ctx context.Context, paymentMethod *PaymentMethod) error
	GetPaymentMethod(ctx context.Context, paymentMethodID string) (*PaymentMethod, error)
	ListPaymentMethods(ctx context.Context, userID string) ([]*PaymentMethod, error)
	UpdatePaymentMethod(ctx context.Context, paymentMethod *PaymentMethod) error
	DeletePaymentMethod(ctx context.Context, paymentMethodID string) error
}

// SubscriptionFilters defines filters for listing subscriptions
type SubscriptionFilters struct {
	Status SubscriptionStatus `json:"status,omitempty"`
	PlanID string             `json:"plan_id,omitempty"`
	Limit  int                `json:"limit,omitempty"`
	Offset int                `json:"offset,omitempty"`
}

// InvoiceFilters defines filters for listing invoices
type InvoiceFilters struct {
	Status InvoiceStatus `json:"status,omitempty"`
	Limit  int           `json:"limit,omitempty"`
	Offset int           `json:"offset,omitempty"`
}

// NewBillingManager creates a new billing manager
func NewBillingManager(
	config BillingConfig,
	subscriptionStore SubscriptionStore,
	invoiceStore InvoiceStore,
	paymentStore PaymentStore,
	userStore auth.UserStore,
) *BillingManager {
	return &BillingManager{
		config:            config,
		subscriptionStore: subscriptionStore,
		invoiceStore:      invoiceStore,
		paymentStore:      paymentStore,
		userStore:         userStore,
	}
}

// CreateSubscription creates a new subscription for a user
func (bm *BillingManager) CreateSubscription(ctx context.Context, userID, planID string) (*Subscription, error) {
	// Get user
	// user, err := bm.userStore.GetUserByID(ctx, userID)
	// if err != nil {
	// 	return nil, fmt.Errorf("user not found: %w", err)
	// }

	// Get plan
	plan, exists := bm.config.Plans[planID]
	if !exists {
		return nil, errors.New("plan not found")
	}

	// Check if user already has a subscription
	if existingSub, _ := bm.subscriptionStore.GetSubscriptionByUser(ctx, userID); existingSub != nil {
		return nil, errors.New("user already has a subscription")
	}

	now := time.Now()

	// Create subscription
	subscription := &Subscription{
		ID:                 generateRandomString(16),
		UserID:             userID,
		PlanID:             planID,
		Status:             StatusTrialing,
		CurrentPeriodStart: now,
		CurrentPeriodEnd:   now.AddDate(0, 1, 0), // 1 month
		CreatedAt:          now,
		UpdatedAt:          now,
		Usage: &UsageMetrics{
			LastUpdated: now,
		},
	}

	// Set trial end if plan has trial period
	if plan.TrialPeriodDays > 0 {
		trialEnd := now.AddDate(0, 0, plan.TrialPeriodDays)
		subscription.TrialEnd = &trialEnd
	}

	// For free plan, set as active immediately
	if planID == "free" {
		subscription.Status = StatusActive
	}

	// Create Stripe subscription for paid plans
	if plan.Price > 0 {
		// In real implementation, would create Stripe customer and subscription
		subscription.StripeCustomerID = fmt.Sprintf("cus_%s", generateRandomString(14))
		subscription.StripeSubscriptionID = fmt.Sprintf("sub_%s", generateRandomString(14))
	}

	if err := bm.subscriptionStore.CreateSubscription(ctx, subscription); err != nil {
		return nil, fmt.Errorf("failed to create subscription: %w", err)
	}

	return subscription, nil
}

// UpdateSubscription updates a subscription (upgrade/downgrade)
func (bm *BillingManager) UpdateSubscription(ctx context.Context, subscriptionID, newPlanID string) (*Subscription, error) {
	subscription, err := bm.subscriptionStore.GetSubscription(ctx, subscriptionID)
	if err != nil {
		return nil, fmt.Errorf("subscription not found: %w", err)
	}

	// Get new plan
	newPlan, exists := bm.config.Plans[newPlanID]
	if !exists {
		return nil, errors.New("plan not found")
	}

	oldPlanID := subscription.PlanID
	subscription.PlanID = newPlanID
	subscription.UpdatedAt = time.Now()

	// Update Stripe subscription if needed
	if newPlan.Price > 0 && subscription.StripeSubscriptionID != "" {
		// In real implementation, would update Stripe subscription
		fmt.Printf("Would update Stripe subscription %s from %s to %s\n",
			subscription.StripeSubscriptionID, oldPlanID, newPlanID)
	}

	if err := bm.subscriptionStore.UpdateSubscription(ctx, subscription); err != nil {
		return nil, fmt.Errorf("failed to update subscription: %w", err)
	}

	return subscription, nil
}

// CancelSubscription cancels a subscription
func (bm *BillingManager) CancelSubscription(ctx context.Context, subscriptionID string, immediate bool) (*Subscription, error) {
	subscription, err := bm.subscriptionStore.GetSubscription(ctx, subscriptionID)
	if err != nil {
		return nil, fmt.Errorf("subscription not found: %w", err)
	}

	now := time.Now()

	if immediate {
		subscription.Status = StatusCanceled
		subscription.CanceledAt = &now
	} else {
		subscription.CancelAtPeriodEnd = true
	}

	subscription.UpdatedAt = now

	// Cancel Stripe subscription if needed
	if subscription.StripeSubscriptionID != "" {
		// In real implementation, would cancel Stripe subscription
		fmt.Printf("Would cancel Stripe subscription %s\n", subscription.StripeSubscriptionID)
	}

	if err := bm.subscriptionStore.UpdateSubscription(ctx, subscription); err != nil {
		return nil, fmt.Errorf("failed to cancel subscription: %w", err)
	}

	return subscription, nil
}

// GetSubscription retrieves a subscription
func (bm *BillingManager) GetSubscription(ctx context.Context, subscriptionID string) (*Subscription, error) {
	return bm.subscriptionStore.GetSubscription(ctx, subscriptionID)
}

// GetUserSubscription retrieves a user's subscription
func (bm *BillingManager) GetUserSubscription(ctx context.Context, userID string) (*Subscription, error) {
	return bm.subscriptionStore.GetSubscriptionByUser(ctx, userID)
}

// CheckFeatureAccess checks if a user has access to a feature
func (bm *BillingManager) CheckFeatureAccess(ctx context.Context, userID, featureID string) (bool, error) {
	subscription, err := bm.subscriptionStore.GetSubscriptionByUser(ctx, userID)
	if err != nil {
		// If no subscription, check if feature is available in free plan
		freePlan := bm.config.Plans["free"]
		return bm.planHasFeature(freePlan, featureID), nil
	}

	// Check if subscription is active
	if subscription.Status != StatusActive && subscription.Status != StatusTrialing {
		return false, nil
	}

	// Get plan
	plan, exists := bm.config.Plans[subscription.PlanID]
	if !exists {
		return false, errors.New("plan not found")
	}

	return bm.planHasFeature(plan, featureID), nil
}

// CheckUsageLimit checks if a user has exceeded usage limits
func (bm *BillingManager) CheckUsageLimit(ctx context.Context, userID string, usageType string, current int) (bool, error) {
	subscription, err := bm.subscriptionStore.GetSubscriptionByUser(ctx, userID)
	if err != nil {
		// Use free plan limits
		subscription = &Subscription{PlanID: "free"}
	}

	plan, exists := bm.config.Plans[subscription.PlanID]
	if !exists {
		return false, errors.New("plan not found")
	}

	switch usageType {
	case "providers":
		if plan.MaxProviders == -1 {
			return false, nil // Unlimited
		}
		return current >= plan.MaxProviders, nil

	case "queries":
		if plan.MaxQueries == -1 {
			return false, nil // Unlimited
		}
		return current >= plan.MaxQueries, nil

	default:
		return false, errors.New("unknown usage type")
	}
}

// UpdateUsage updates subscription usage metrics
func (bm *BillingManager) UpdateUsage(ctx context.Context, userID string, usage UsageMetrics) error {
	subscription, err := bm.subscriptionStore.GetSubscriptionByUser(ctx, userID)
	if err != nil {
		return nil // No subscription to update
	}

	subscription.Usage = &usage
	subscription.UpdatedAt = time.Now()

	return bm.subscriptionStore.UpdateSubscription(ctx, subscription)
}

// CreateInvoice creates an invoice for a subscription
func (bm *BillingManager) CreateInvoice(ctx context.Context, subscriptionID string) (*Invoice, error) {
	subscription, err := bm.subscriptionStore.GetSubscription(ctx, subscriptionID)
	if err != nil {
		return nil, fmt.Errorf("subscription not found: %w", err)
	}

	plan, exists := bm.config.Plans[subscription.PlanID]
	if !exists {
		return nil, errors.New("plan not found")
	}

	if plan.Price == 0 {
		return nil, errors.New("cannot create invoice for free plan")
	}

	now := time.Now()
	tax := int64(float64(plan.Price) * bm.config.TaxRate)
	total := plan.Price + tax

	invoice := &Invoice{
		ID:             generateRandomString(16),
		SubscriptionID: subscriptionID,
		UserID:         subscription.UserID,
		Amount:         plan.Price,
		Tax:            tax,
		Total:          total,
		Currency:       bm.config.Currency,
		Status:         InvoiceOpen,
		PeriodStart:    subscription.CurrentPeriodStart,
		PeriodEnd:      subscription.CurrentPeriodEnd,
		DueDate:        now.AddDate(0, 0, 30), // Due in 30 days
		CreatedAt:      now,
		LineItems: []LineItem{
			{
				ID:          generateRandomString(8),
				Description: fmt.Sprintf("%s - %s", plan.Name, formatPeriod(subscription.CurrentPeriodStart, subscription.CurrentPeriodEnd)),
				Amount:      plan.Price,
				Quantity:    1,
				UnitAmount:  plan.Price,
			},
		},
	}

	if err := bm.invoiceStore.CreateInvoice(ctx, invoice); err != nil {
		return nil, fmt.Errorf("failed to create invoice: %w", err)
	}

	return invoice, nil
}

// GetUserInvoices retrieves invoices for a user
func (bm *BillingManager) GetUserInvoices(ctx context.Context, userID string, filters InvoiceFilters) ([]*Invoice, error) {
	return bm.invoiceStore.ListInvoices(ctx, userID, filters)
}

// ProcessWebhook processes Stripe webhooks
func (bm *BillingManager) ProcessWebhook(ctx context.Context, eventType string, data map[string]interface{}) error {
	switch eventType {
	case "customer.subscription.updated":
		return bm.handleSubscriptionUpdated(ctx, data)
	case "customer.subscription.deleted":
		return bm.handleSubscriptionDeleted(ctx, data)
	case "invoice.payment_succeeded":
		return bm.handlePaymentSucceeded(ctx, data)
	case "invoice.payment_failed":
		return bm.handlePaymentFailed(ctx, data)
	default:
		// Unknown event type, ignore
		return nil
	}
}

// Helper methods

// planHasFeature checks if a plan includes a feature
func (bm *BillingManager) planHasFeature(plan Plan, featureID string) bool {
	for _, feature := range plan.Features {
		if feature == "*" || feature == featureID {
			return true
		}
	}
	return false
}

// handleSubscriptionUpdated handles subscription updated webhook
func (bm *BillingManager) handleSubscriptionUpdated(ctx context.Context, data map[string]interface{}) error {
	// In real implementation, would parse Stripe webhook data and update subscription
	fmt.Printf("Would handle subscription updated: %v\n", data)
	return nil
}

// handleSubscriptionDeleted handles subscription deleted webhook
func (bm *BillingManager) handleSubscriptionDeleted(ctx context.Context, data map[string]interface{}) error {
	// In real implementation, would parse Stripe webhook data and cancel subscription
	fmt.Printf("Would handle subscription deleted: %v\n", data)
	return nil
}

// handlePaymentSucceeded handles payment succeeded webhook
func (bm *BillingManager) handlePaymentSucceeded(ctx context.Context, data map[string]interface{}) error {
	// In real implementation, would mark invoice as paid
	fmt.Printf("Would handle payment succeeded: %v\n", data)
	return nil
}

// handlePaymentFailed handles payment failed webhook
func (bm *BillingManager) handlePaymentFailed(ctx context.Context, data map[string]interface{}) error {
	// In real implementation, would mark subscription as past due
	fmt.Printf("Would handle payment failed: %v\n", data)
	return nil
}

// formatPeriod formats a billing period
func formatPeriod(start, end time.Time) string {
	return fmt.Sprintf("%s - %s",
		start.Format("Jan 2, 2006"),
		end.Format("Jan 2, 2006"))
}

// generateRandomString generates a random string (utility function)
func generateRandomString(length int) string {
	// Implementation would generate random string
	str := fmt.Sprintf("rnd_%d", time.Now().Unix())
	if len(str) >= length {
		return str[:length]
	}
	// Pad with zeros if too short
	for len(str) < length {
		str += "0"
	}
	return str[:length]
}

// GetAvailablePlans returns all available plans
func (bm *BillingManager) GetAvailablePlans() []Plan {
	var plans []Plan
	for _, plan := range bm.config.Plans {
		if plan.IsActive {
			plans = append(plans, plan)
		}
	}
	return plans
}

// GetPlan returns a specific plan
func (bm *BillingManager) GetPlan(planID string) (*Plan, error) {
	plan, exists := bm.config.Plans[planID]
	if !exists {
		return nil, errors.New("plan not found")
	}
	return &plan, nil
}

// ValidateUpgrade checks if an upgrade is valid
func (bm *BillingManager) ValidateUpgrade(currentPlanID, newPlanID string) error {
	currentPlan, exists := bm.config.Plans[currentPlanID]
	if !exists {
		return errors.New("current plan not found")
	}

	newPlan, exists := bm.config.Plans[newPlanID]
	if !exists {
		return errors.New("new plan not found")
	}

	if newPlan.Price < currentPlan.Price {
		return errors.New("cannot downgrade mid-cycle")
	}

	return nil
}
