package billing

import (
	"context"
	"errors"
	"sync"
	"time"
)

// MemorySubscriptionStore implements SubscriptionStore using in-memory storage
type MemorySubscriptionStore struct {
	subscriptions map[string]*Subscription
	mu            sync.RWMutex
}

// NewMemorySubscriptionStore creates a new memory-based subscription store
func NewMemorySubscriptionStore() *MemorySubscriptionStore {
	return &MemorySubscriptionStore{
		subscriptions: make(map[string]*Subscription),
	}
}

// CreateSubscription creates a new subscription
func (s *MemorySubscriptionStore) CreateSubscription(ctx context.Context, subscription *Subscription) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.subscriptions[subscription.ID] = subscription
	return nil
}

// GetSubscription retrieves a subscription by ID
func (s *MemorySubscriptionStore) GetSubscription(ctx context.Context, subscriptionID string) (*Subscription, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	subscription, exists := s.subscriptions[subscriptionID]
	if !exists {
		return nil, errors.New("subscription not found")
	}

	// Return a copy to prevent external modifications
	subscriptionCopy := *subscription
	if subscription.Usage != nil {
		usage := *subscription.Usage
		subscriptionCopy.Usage = &usage
	}
	return &subscriptionCopy, nil
}

// GetSubscriptionByUser retrieves a subscription by user ID
func (s *MemorySubscriptionStore) GetSubscriptionByUser(ctx context.Context, userID string) (*Subscription, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, subscription := range s.subscriptions {
		if subscription.UserID == userID {
			// Return a copy to prevent external modifications
			subscriptionCopy := *subscription
			if subscription.Usage != nil {
				usage := *subscription.Usage
				subscriptionCopy.Usage = &usage
			}
			return &subscriptionCopy, nil
		}
	}

	return nil, errors.New("subscription not found")
}

// UpdateSubscription updates an existing subscription
func (s *MemorySubscriptionStore) UpdateSubscription(ctx context.Context, subscription *Subscription) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.subscriptions[subscription.ID]; !exists {
		return errors.New("subscription not found")
	}

	s.subscriptions[subscription.ID] = subscription
	return nil
}

// DeleteSubscription deletes a subscription
func (s *MemorySubscriptionStore) DeleteSubscription(ctx context.Context, subscriptionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.subscriptions[subscriptionID]; !exists {
		return errors.New("subscription not found")
	}

	delete(s.subscriptions, subscriptionID)
	return nil
}

// ListSubscriptions returns a list of subscriptions with optional filtering
func (s *MemorySubscriptionStore) ListSubscriptions(ctx context.Context, filters SubscriptionFilters) ([]*Subscription, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []*Subscription

	for _, subscription := range s.subscriptions {
		// Apply filters
		if filters.Status != "" && subscription.Status != filters.Status {
			continue
		}

		if filters.PlanID != "" && subscription.PlanID != filters.PlanID {
			continue
		}

		// Create a copy to prevent external modifications
		subscriptionCopy := *subscription
		if subscription.Usage != nil {
			usage := *subscription.Usage
			subscriptionCopy.Usage = &usage
		}

		results = append(results, &subscriptionCopy)
	}

	// Apply pagination
	start := filters.Offset
	if start >= len(results) {
		return []*Subscription{}, nil
	}

	end := start + filters.Limit
	if filters.Limit == 0 || end > len(results) {
		end = len(results)
	}

	return results[start:end], nil
}

// MemoryInvoiceStore implements InvoiceStore using in-memory storage
type MemoryInvoiceStore struct {
	invoices map[string]*Invoice
	mu       sync.RWMutex
}

// NewMemoryInvoiceStore creates a new memory-based invoice store
func NewMemoryInvoiceStore() *MemoryInvoiceStore {
	return &MemoryInvoiceStore{
		invoices: make(map[string]*Invoice),
	}
}

// CreateInvoice creates a new invoice
func (s *MemoryInvoiceStore) CreateInvoice(ctx context.Context, invoice *Invoice) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.invoices[invoice.ID] = invoice
	return nil
}

// GetInvoice retrieves an invoice by ID
func (s *MemoryInvoiceStore) GetInvoice(ctx context.Context, invoiceID string) (*Invoice, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	invoice, exists := s.invoices[invoiceID]
	if !exists {
		return nil, errors.New("invoice not found")
	}

	// Return a copy to prevent external modifications
	invoiceCopy := *invoice
	invoiceCopy.LineItems = make([]LineItem, len(invoice.LineItems))
	copy(invoiceCopy.LineItems, invoice.LineItems)
	return &invoiceCopy, nil
}

// UpdateInvoice updates an existing invoice
func (s *MemoryInvoiceStore) UpdateInvoice(ctx context.Context, invoice *Invoice) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.invoices[invoice.ID]; !exists {
		return errors.New("invoice not found")
	}

	s.invoices[invoice.ID] = invoice
	return nil
}

// ListInvoices returns a list of invoices for a user with optional filtering
func (s *MemoryInvoiceStore) ListInvoices(ctx context.Context, userID string, filters InvoiceFilters) ([]*Invoice, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []*Invoice

	for _, invoice := range s.invoices {
		// Filter by user ID
		if invoice.UserID != userID {
			continue
		}

		// Apply additional filters
		if filters.Status != "" && invoice.Status != filters.Status {
			continue
		}

		// Create a copy to prevent external modifications
		invoiceCopy := *invoice
		invoiceCopy.LineItems = make([]LineItem, len(invoice.LineItems))
		copy(invoiceCopy.LineItems, invoice.LineItems)

		results = append(results, &invoiceCopy)
	}

	// Apply pagination
	start := filters.Offset
	if start >= len(results) {
		return []*Invoice{}, nil
	}

	end := start + filters.Limit
	if filters.Limit == 0 || end > len(results) {
		end = len(results)
	}

	return results[start:end], nil
}

// MemoryPaymentStore implements PaymentStore using in-memory storage
type MemoryPaymentStore struct {
	paymentMethods map[string]*PaymentMethod
	mu             sync.RWMutex
}

// NewMemoryPaymentStore creates a new memory-based payment store
func NewMemoryPaymentStore() *MemoryPaymentStore {
	return &MemoryPaymentStore{
		paymentMethods: make(map[string]*PaymentMethod),
	}
}

// CreatePaymentMethod creates a new payment method
func (s *MemoryPaymentStore) CreatePaymentMethod(ctx context.Context, paymentMethod *PaymentMethod) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// If this is set as default, unset all others for this user
	if paymentMethod.IsDefault {
		for _, pm := range s.paymentMethods {
			if pm.UserID == paymentMethod.UserID {
				pm.IsDefault = false
			}
		}
	}

	s.paymentMethods[paymentMethod.ID] = paymentMethod
	return nil
}

// GetPaymentMethod retrieves a payment method by ID
func (s *MemoryPaymentStore) GetPaymentMethod(ctx context.Context, paymentMethodID string) (*PaymentMethod, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	paymentMethod, exists := s.paymentMethods[paymentMethodID]
	if !exists {
		return nil, errors.New("payment method not found")
	}

	// Return a copy to prevent external modifications
	paymentMethodCopy := *paymentMethod
	return &paymentMethodCopy, nil
}

// ListPaymentMethods returns all payment methods for a user
func (s *MemoryPaymentStore) ListPaymentMethods(ctx context.Context, userID string) ([]*PaymentMethod, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []*PaymentMethod

	for _, paymentMethod := range s.paymentMethods {
		if paymentMethod.UserID == userID {
			// Create a copy to prevent external modifications
			paymentMethodCopy := *paymentMethod
			results = append(results, &paymentMethodCopy)
		}
	}

	return results, nil
}

// UpdatePaymentMethod updates an existing payment method
func (s *MemoryPaymentStore) UpdatePaymentMethod(ctx context.Context, paymentMethod *PaymentMethod) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.paymentMethods[paymentMethod.ID]; !exists {
		return errors.New("payment method not found")
	}

	// If this is set as default, unset all others for this user
	if paymentMethod.IsDefault {
		for _, pm := range s.paymentMethods {
			if pm.UserID == paymentMethod.UserID && pm.ID != paymentMethod.ID {
				pm.IsDefault = false
			}
		}
	}

	s.paymentMethods[paymentMethod.ID] = paymentMethod
	return nil
}

// DeletePaymentMethod deletes a payment method
func (s *MemoryPaymentStore) DeletePaymentMethod(ctx context.Context, paymentMethodID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.paymentMethods[paymentMethodID]; !exists {
		return errors.New("payment method not found")
	}

	delete(s.paymentMethods, paymentMethodID)
	return nil
}

// BillingService provides high-level billing operations
type BillingService struct {
	billingManager *BillingManager
}

// NewBillingService creates a new billing service
func NewBillingService(billingManager *BillingManager) *BillingService {
	return &BillingService{
		billingManager: billingManager,
	}
}

// GetUserBillingInfo returns comprehensive billing information for a user
func (bs *BillingService) GetUserBillingInfo(ctx context.Context, userID string) (*UserBillingInfo, error) {
	// Get subscription
	subscription, err := bs.billingManager.GetUserSubscription(ctx, userID)
	if err != nil {
		// User doesn't have subscription, use free plan
		freePlan, _ := bs.billingManager.GetPlan("free")
		return &UserBillingInfo{
			UserID:         userID,
			Plan:           freePlan,
			Subscription:   nil,
			Usage:          &UsageMetrics{},
			PaymentMethods: []*PaymentMethod{},
			RecentInvoices: []*Invoice{},
		}, nil
	}

	// Get plan
	plan, err := bs.billingManager.GetPlan(subscription.PlanID)
	if err != nil {
		return nil, err
	}

	// Get payment methods
	paymentMethods, err := bs.billingManager.paymentStore.ListPaymentMethods(ctx, userID)
	if err != nil {
		paymentMethods = []*PaymentMethod{}
	}

	// Get recent invoices
	recentInvoices, err := bs.billingManager.GetUserInvoices(ctx, userID, InvoiceFilters{Limit: 5})
	if err != nil {
		recentInvoices = []*Invoice{}
	}

	usage := subscription.Usage
	if usage == nil {
		usage = &UsageMetrics{}
	}

	return &UserBillingInfo{
		UserID:         userID,
		Plan:           plan,
		Subscription:   subscription,
		Usage:          usage,
		PaymentMethods: paymentMethods,
		RecentInvoices: recentInvoices,
	}, nil
}

// UserBillingInfo contains comprehensive billing information for a user
type UserBillingInfo struct {
	UserID         string           `json:"user_id"`
	Plan           *Plan            `json:"plan"`
	Subscription   *Subscription    `json:"subscription"`
	Usage          *UsageMetrics    `json:"usage"`
	PaymentMethods []*PaymentMethod `json:"payment_methods"`
	RecentInvoices []*Invoice       `json:"recent_invoices"`
}

// SubscriptionRequest represents a request to create or update a subscription
type SubscriptionRequest struct {
	PlanID        string `json:"plan_id"`
	PaymentMethod string `json:"payment_method,omitempty"`
	PromoCode     string `json:"promo_code,omitempty"`
}

// PaymentMethodRequest represents a request to add a payment method
type PaymentMethodRequest struct {
	Type          string `json:"type"`
	StripeTokenID string `json:"stripe_token_id,omitempty"`
	SetAsDefault  bool   `json:"set_as_default"`
}

// CreateFreeSubscriptionForUser creates a free subscription for a new user
func (bs *BillingService) CreateFreeSubscriptionForUser(ctx context.Context, userID string) error {
	// Check if user already has a subscription
	if _, err := bs.billingManager.GetUserSubscription(ctx, userID); err == nil {
		return nil // User already has subscription
	}

	// Create free subscription
	_, err := bs.billingManager.CreateSubscription(ctx, userID, "free")
	return err
}

// GetPlanComparison returns a comparison of all available plans
func (bs *BillingService) GetPlanComparison() *PlanComparison {
	plans := bs.billingManager.GetAvailablePlans()
	features := bs.billingManager.config.Features

	return &PlanComparison{
		Plans:    plans,
		Features: features,
	}
}

// PlanComparison contains plan comparison data
type PlanComparison struct {
	Plans    []Plan             `json:"plans"`
	Features map[string]Feature `json:"features"`
}

// GenerateBillingReport generates a billing report for admin use
func (bs *BillingService) GenerateBillingReport(ctx context.Context, filters ReportFilters) (*BillingReport, error) {
	// Get all subscriptions
	subscriptions, err := bs.billingManager.subscriptionStore.ListSubscriptions(ctx, SubscriptionFilters{})
	if err != nil {
		return nil, err
	}

	report := &BillingReport{
		GeneratedAt:        time.Now(),
		TotalSubscriptions: len(subscriptions),
		ByStatus:           make(map[SubscriptionStatus]int),
		ByPlan:             make(map[string]int),
	}

	var totalRevenue int64

	for _, sub := range subscriptions {
		report.ByStatus[sub.Status]++
		report.ByPlan[sub.PlanID]++

		if plan, exists := bs.billingManager.config.Plans[sub.PlanID]; exists {
			totalRevenue += plan.Price
		}
	}

	report.TotalRevenue = totalRevenue

	return report, nil
}

// BillingReport contains billing analytics
type BillingReport struct {
	GeneratedAt        time.Time                  `json:"generated_at"`
	TotalSubscriptions int                        `json:"total_subscriptions"`
	TotalRevenue       int64                      `json:"total_revenue"`
	ByStatus           map[SubscriptionStatus]int `json:"by_status"`
	ByPlan             map[string]int             `json:"by_plan"`
}

// ReportFilters defines filters for billing reports
type ReportFilters struct {
	DateFrom *time.Time         `json:"date_from,omitempty"`
	DateTo   *time.Time         `json:"date_to,omitempty"`
	PlanID   string             `json:"plan_id,omitempty"`
	Status   SubscriptionStatus `json:"status,omitempty"`
}
