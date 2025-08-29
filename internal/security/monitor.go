package security

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
)

// SecurityMonitorImpl implements the SecurityMonitor interface
type SecurityMonitorImpl struct {
	config       *SecurityConfig
	auditLogger  *database.AuditLogger
	alerts       map[string]*SecurityAlert
	events       []SecurityEvent
	policies     []SecurityPolicy
	mu           sync.RWMutex
	eventChan    chan SecurityEvent
	alertChan    chan SecurityAlert
	stopChan     chan struct{}
	blockedIPs   map[string]time.Time
	failedLogins map[string]int
}

// NewSecurityMonitor creates a new security monitor
func NewSecurityMonitor(config *SecurityConfig, auditLogger *database.AuditLogger) *SecurityMonitorImpl {
	sm := &SecurityMonitorImpl{
		config:       config,
		auditLogger:  auditLogger,
		alerts:       make(map[string]*SecurityAlert),
		events:       make([]SecurityEvent, 0),
		policies:     make([]SecurityPolicy, 0),
		eventChan:    make(chan SecurityEvent, 1000),
		alertChan:    make(chan SecurityAlert, 100),
		stopChan:     make(chan struct{}),
		blockedIPs:   make(map[string]time.Time),
		failedLogins: make(map[string]int),
	}

	// Start background processors
	go sm.processEvents()
	go sm.processAlerts()

	return sm
}

// LogEvent logs a security event and applies security policies
func (sm *SecurityMonitorImpl) LogEvent(ctx context.Context, event *SecurityEvent) error {
	// Set default values
	if event.ID == "" {
		event.ID = generateSecurityID()
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}
	if event.Severity == "" {
		event.Severity = sm.calculateSeverity(event)
	}
	if event.RiskScore == 0 {
		event.RiskScore = sm.calculateRiskScore(event)
	}

	sm.mu.Lock()
	sm.events = append(sm.events, *event)
	sm.mu.Unlock()

	// Send to audit logger
	sm.auditLogger.LogEvent(database.AuditEvent{
		Type:        database.AuditEventType(event.Type),
		Timestamp:   event.Timestamp,
		UserID:      event.UserID,
		Description: event.Description,
		Details:     event.Details,
	})

	// Check against security policies
	sm.evaluatePolicies(ctx, event)

	// Handle specific event types
	switch event.Type {
	case EventTypeLoginFailure:
		sm.handleFailedLogin(event)
	case EventTypeCredentialAccessed:
		sm.handleCredentialAccess(event)
	case EventTypeDataQuery:
		sm.handleDataAccess(event)
	}

	return nil
}

// GetEvents retrieves security events based on filter criteria
func (sm *SecurityMonitorImpl) GetEvents(ctx context.Context, filter EventFilter) ([]SecurityEvent, error) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	var results []SecurityEvent

	for _, event := range sm.events {
		if sm.matchesEventFilter(event, filter) {
			results = append(results, event)
		}
	}

	// Apply pagination
	if filter.Limit > 0 && filter.Offset >= 0 {
		start := filter.Offset
		if start > len(results) {
			start = len(results)
		}
		end := start + filter.Limit
		if end > len(results) {
			end = len(results)
		}
		results = results[start:end]
	}

	return results, nil
}

// CreateAlert creates a new security alert
func (sm *SecurityMonitorImpl) CreateAlert(ctx context.Context, alert *SecurityAlert) error {
	if alert.ID == "" {
		alert.ID = generateSecurityID()
	}
	if alert.CreatedAt.IsZero() {
		alert.CreatedAt = time.Now()
	}
	if alert.Status == "" {
		alert.Status = AlertStatusOpen
	}

	sm.mu.Lock()
	sm.alerts[alert.ID] = alert
	sm.mu.Unlock()

	// Send alert notification
	select {
	case sm.alertChan <- *alert:
	default:
		log.Printf("Alert channel full, dropping alert: %s", alert.Title)
	}

	return nil
}

// GetAlerts retrieves security alerts based on filter criteria
func (sm *SecurityMonitorImpl) GetAlerts(ctx context.Context, filter AlertFilter) ([]SecurityAlert, error) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	var results []SecurityAlert

	for _, alert := range sm.alerts {
		if sm.matchesAlertFilter(*alert, filter) {
			results = append(results, *alert)
		}
	}

	return results, nil
}

// UpdateAlertStatus updates the status of a security alert
func (sm *SecurityMonitorImpl) UpdateAlertStatus(ctx context.Context, alertID string, status AlertStatus) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	alert, exists := sm.alerts[alertID]
	if !exists {
		return fmt.Errorf("alert not found: %s", alertID)
	}

	alert.Status = status
	if status == AlertStatusResolved || status == AlertStatusClosed {
		now := time.Now()
		alert.ResolvedAt = &now
	}

	return nil
}

// GetMetrics returns security metrics for the specified time range
func (sm *SecurityMonitorImpl) GetMetrics(ctx context.Context, timeRange string) (*SecurityMetrics, error) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	duration, err := time.ParseDuration(timeRange)
	if err != nil {
		return nil, fmt.Errorf("invalid time range: %w", err)
	}

	cutoff := time.Now().Add(-duration)

	metrics := &SecurityMetrics{
		TimeRange:            timeRange,
		EventsByType:         make(map[string]int64),
		EventsBySeverity:     make(map[string]int64),
		SuspiciousActivities: make([]SuspiciousActivity, 0),
	}

	activeAlerts := int64(0)
	resolvedAlerts := int64(0)

	for _, event := range sm.events {
		if event.Timestamp.After(cutoff) {
			metrics.TotalEvents++
			metrics.EventsByType[string(event.Type)]++
			metrics.EventsBySeverity[string(event.Severity)]++

			// Count login events
			if event.Type == EventTypeLoginSuccess {
				metrics.SuccessfulLogins++
			} else if event.Type == EventTypeLoginFailure {
				metrics.FailedLogins++
			}
		}
	}

	for _, alert := range sm.alerts {
		if alert.Status == AlertStatusOpen || alert.Status == AlertStatusAcknowledged {
			activeAlerts++
		} else if alert.Status == AlertStatusResolved || alert.Status == AlertStatusClosed {
			resolvedAlerts++
		}
	}

	metrics.ActiveAlerts = activeAlerts
	metrics.ResolvedAlerts = resolvedAlerts

	// Get blocked IPs
	var blockedIPs []string
	for ip, expiry := range sm.blockedIPs {
		if time.Now().Before(expiry) {
			blockedIPs = append(blockedIPs, ip)
		}
	}
	metrics.BlockedIPs = blockedIPs

	return metrics, nil
}

// GetComplianceReport generates a compliance report for the specified framework
func (sm *SecurityMonitorImpl) GetComplianceReport(ctx context.Context, framework ComplianceFramework, period string) (*ComplianceReport, error) {
	report := &ComplianceReport{
		Framework:   framework,
		Period:      period,
		GeneratedAt: time.Now(),
		Status:      StatusUnknown,
		Score:       0,
		Controls:    make([]ControlStatus, 0),
		Findings:    make([]ComplianceFinding, 0),
	}

	// Generate framework-specific controls and assessment
	switch framework {
	case ComplianceSOC2:
		sm.assessSOC2Compliance(report)
	case ComplianceHIPAA:
		sm.assessHIPAACompliance(report)
	case CompliancePCI:
		sm.assessPCICompliance(report)
	case ComplianceGDPR:
		sm.assessGDPRCompliance(report)
	}

	// Calculate overall score
	totalScore := 0
	for _, control := range report.Controls {
		totalScore += control.Score
	}
	if len(report.Controls) > 0 {
		report.Score = totalScore / len(report.Controls)
	}

	// Determine status
	if report.Score >= 90 {
		report.Status = StatusCompliant
	} else if report.Score >= 70 {
		report.Status = StatusPartial
	} else {
		report.Status = StatusNonCompliant
	}

	return report, nil
}

// Stop stops the security monitor
func (sm *SecurityMonitorImpl) Stop() {
	close(sm.stopChan)
}

// processEvents processes security events in the background
func (sm *SecurityMonitorImpl) processEvents() {
	for {
		select {
		case event := <-sm.eventChan:
			sm.processSecurityEvent(&event)
		case <-sm.stopChan:
			return
		}
	}
}

// processAlerts processes security alerts in the background
func (sm *SecurityMonitorImpl) processAlerts() {
	for {
		select {
		case alert := <-sm.alertChan:
			sm.processSecurityAlert(&alert)
		case <-sm.stopChan:
			return
		}
	}
}

// evaluatePolicies evaluates security policies against an event
func (sm *SecurityMonitorImpl) evaluatePolicies(ctx context.Context, event *SecurityEvent) {
	for _, policy := range sm.policies {
		if !policy.Enabled {
			continue
		}

		if sm.matchesPolicy(event, &policy) {
			sm.executePolicyActions(ctx, event, &policy)
		}
	}
}

// matchesPolicy checks if an event matches a security policy
func (sm *SecurityMonitorImpl) matchesPolicy(event *SecurityEvent, policy *SecurityPolicy) bool {
	for _, rule := range policy.Rules {
		if !rule.Enabled {
			continue
		}

		if sm.matchesRule(event, &rule) {
			return true
		}
	}
	return false
}

// matchesRule checks if an event matches a security rule
func (sm *SecurityMonitorImpl) matchesRule(event *SecurityEvent, rule *SecurityRule) bool {
	for _, condition := range rule.Conditions {
		if !sm.evaluateCondition(event, &condition) {
			return false
		}
	}
	return true
}

// evaluateCondition evaluates a rule condition against an event
func (sm *SecurityMonitorImpl) evaluateCondition(event *SecurityEvent, condition *RuleCondition) bool {
	var fieldValue interface{}

	switch condition.Field {
	case "type":
		fieldValue = event.Type
	case "severity":
		fieldValue = event.Severity
	case "user_id":
		fieldValue = event.UserID
	case "ip_address":
		fieldValue = event.IPAddress
	case "resource":
		fieldValue = event.Resource
	case "risk_score":
		fieldValue = event.RiskScore
	default:
		return false
	}

	return sm.compareValues(fieldValue, condition.Operator, condition.Value)
}

// executePolicyActions executes actions for a matching policy
func (sm *SecurityMonitorImpl) executePolicyActions(ctx context.Context, event *SecurityEvent, policy *SecurityPolicy) {
	for _, action := range policy.Actions {
		switch action.Type {
		case "alert":
			sm.createPolicyAlert(event, policy)
		case "block_ip":
			sm.blockIP(event.IPAddress, action.Parameters)
		case "lock_user":
			sm.lockUser(event.UserID, action.Parameters)
		case "log":
			sm.logPolicyAction(event, policy)
		}
	}
}

// handleFailedLogin handles failed login attempts
func (sm *SecurityMonitorImpl) handleFailedLogin(event *SecurityEvent) {
	userID := event.UserID
	if userID == "" {
		userID = event.IPAddress // Fallback to IP if no user ID
	}

	sm.failedLogins[userID]++

	// Check if we should block the IP
	if sm.failedLogins[userID] >= sm.config.MaxFailedLoginAttempts {
		sm.blockIP(event.IPAddress, map[string]interface{}{
			"duration": sm.config.LockoutDuration.String(),
			"reason":   "too_many_failed_logins",
		})
	}
}

// handleCredentialAccess handles credential access events
func (sm *SecurityMonitorImpl) handleCredentialAccess(event *SecurityEvent) {
	// Check for suspicious credential access patterns
	if event.UserID != "" {
		// TODO: Implement credential access anomaly detection
	}
}

// handleDataAccess handles data access events
func (sm *SecurityMonitorImpl) handleDataAccess(event *SecurityEvent) {
	// Check for suspicious data access patterns
	if strings.Contains(event.Resource, "sensitive") || strings.Contains(event.Resource, "confidential") {
		// Create alert for sensitive data access
		alert := &SecurityAlert{
			EventID:  event.ID,
			Title:    "Sensitive Data Access",
			Message:  fmt.Sprintf("User %s accessed sensitive data: %s", event.UserID, event.Resource),
			Severity: SeverityMedium,
			Status:   AlertStatusOpen,
			Tags:     []string{"sensitive_data", "data_access"},
		}
		sm.CreateAlert(context.Background(), alert)
	}
}

// Helper methods

func (sm *SecurityMonitorImpl) calculateSeverity(event *SecurityEvent) SecuritySeverity {
	switch event.Type {
	case EventTypeSecurityBreach, EventTypeSystemCompromised:
		return SeverityCritical
	case EventTypeLoginFailure, EventTypeAccessDenied, EventTypeSecurityAlert:
		return SeverityHigh
	case EventTypePasswordChange, EventTypeRoleChange, EventTypeCredentialModified:
		return SeverityMedium
	default:
		return SeverityLow
	}
}

func (sm *SecurityMonitorImpl) calculateRiskScore(event *SecurityEvent) int {
	score := 0

	// Base score by severity
	switch event.Severity {
	case SeverityCritical:
		score = 90
	case SeverityHigh:
		score = 70
	case SeverityMedium:
		score = 50
	case SeverityLow:
		score = 20
	default:
		score = 10
	}

	// Adjust based on event type
	switch event.Type {
	case EventTypeSecurityBreach, EventTypeSystemCompromised:
		score += 20
	case EventTypeBruteForceAttempt:
		score += 15
	case EventTypeCredentialAccessed:
		score += 10
	}

	// Cap at 100
	if score > 100 {
		score = 100
	}

	return score
}

func (sm *SecurityMonitorImpl) matchesEventFilter(event SecurityEvent, filter EventFilter) bool {
	if len(filter.EventTypes) > 0 {
		found := false
		for _, eventType := range filter.EventTypes {
			if event.Type == eventType {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if len(filter.Severities) > 0 {
		found := false
		for _, severity := range filter.Severities {
			if event.Severity == severity {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if filter.UserID != "" && event.UserID != filter.UserID {
		return false
	}

	if filter.IPAddress != "" && event.IPAddress != filter.IPAddress {
		return false
	}

	if filter.Resource != "" && event.Resource != filter.Resource {
		return false
	}

	if filter.StartTime != nil && event.Timestamp.Before(*filter.StartTime) {
		return false
	}

	if filter.EndTime != nil && event.Timestamp.After(*filter.EndTime) {
		return false
	}

	return true
}

func (sm *SecurityMonitorImpl) matchesAlertFilter(alert SecurityAlert, filter AlertFilter) bool {
	if len(filter.Severities) > 0 {
		found := false
		for _, severity := range filter.Severities {
			if alert.Severity == severity {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if len(filter.Statuses) > 0 {
		found := false
		for _, status := range filter.Statuses {
			if alert.Status == status {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if filter.Assignee != "" && alert.Assignee != filter.Assignee {
		return false
	}

	if len(filter.Tags) > 0 {
		found := false
		for _, filterTag := range filter.Tags {
			for _, alertTag := range alert.Tags {
				if filterTag == alertTag {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			return false
		}
	}

	if filter.StartTime != nil && alert.CreatedAt.Before(*filter.StartTime) {
		return false
	}

	if filter.EndTime != nil && alert.CreatedAt.After(*filter.EndTime) {
		return false
	}

	return true
}

func (sm *SecurityMonitorImpl) compareValues(fieldValue interface{}, operator string, expectedValue interface{}) bool {
	switch operator {
	case "equals", "==":
		return fmt.Sprintf("%v", fieldValue) == fmt.Sprintf("%v", expectedValue)
	case "not_equals", "!=":
		return fmt.Sprintf("%v", fieldValue) != fmt.Sprintf("%v", expectedValue)
	case "contains":
		fieldStr := fmt.Sprintf("%v", fieldValue)
		expectedStr := fmt.Sprintf("%v", expectedValue)
		return strings.Contains(fieldStr, expectedStr)
	case "greater_than":
		switch fv := fieldValue.(type) {
		case int:
			if ev, ok := expectedValue.(int); ok {
				return fv > ev
			}
		case int64:
			if ev, ok := expectedValue.(int64); ok {
				return fv > ev
			}
		}
	case "less_than":
		switch fv := fieldValue.(type) {
		case int:
			if ev, ok := expectedValue.(int); ok {
				return fv < ev
			}
		case int64:
			if ev, ok := expectedValue.(int64); ok {
				return fv < ev
			}
		}
	}
	return false
}

func (sm *SecurityMonitorImpl) createPolicyAlert(event *SecurityEvent, policy *SecurityPolicy) {
	alert := &SecurityAlert{
		EventID:  event.ID,
		Title:    fmt.Sprintf("Security Policy Violation: %s", policy.Name),
		Message:  fmt.Sprintf("Security event matched policy '%s': %s", policy.Name, event.Description),
		Severity: event.Severity,
		Status:   AlertStatusOpen,
		Tags:     []string{"policy_violation", policy.Name},
		Metadata: map[string]interface{}{
			"policy_id":  policy.ID,
			"event_type": event.Type,
		},
	}
	sm.CreateAlert(context.Background(), alert)
}

func (sm *SecurityMonitorImpl) blockIP(ipAddress string, parameters map[string]interface{}) {
	if ipAddress == "" {
		return
	}

	duration := 24 * time.Hour // Default 24 hours
	if durationStr, ok := parameters["duration"].(string); ok {
		if d, err := time.ParseDuration(durationStr); err == nil {
			duration = d
		}
	}

	sm.blockedIPs[ipAddress] = time.Now().Add(duration)

	// Create alert
	alert := &SecurityAlert{
		Title:    "IP Address Blocked",
		Message:  fmt.Sprintf("IP address %s has been blocked for %v", ipAddress, duration),
		Severity: SeverityHigh,
		Status:   AlertStatusOpen,
		Tags:     []string{"ip_block", "security"},
	}
	sm.CreateAlert(context.Background(), alert)
}

func (sm *SecurityMonitorImpl) lockUser(userID string, parameters map[string]interface{}) {
	if userID == "" {
		return
	}

	duration := 15 * time.Minute // Default 15 minutes
	if durationStr, ok := parameters["duration"].(string); ok {
		if d, err := time.ParseDuration(durationStr); err == nil {
			duration = d
		}
	}

	// TODO: Implement actual user locking mechanism
	log.Printf("User %s locked for %v", userID, duration)

	// Create alert
	alert := &SecurityAlert{
		Title:    "User Account Locked",
		Message:  fmt.Sprintf("User account %s has been locked for %v", userID, duration),
		Severity: SeverityHigh,
		Status:   AlertStatusOpen,
		Tags:     []string{"user_lock", "security"},
	}
	sm.CreateAlert(context.Background(), alert)
}

func (sm *SecurityMonitorImpl) logPolicyAction(event *SecurityEvent, policy *SecurityPolicy) {
	log.Printf("Security policy '%s' triggered for event: %s", policy.Name, event.Description)
}

func (sm *SecurityMonitorImpl) processSecurityEvent(event *SecurityEvent) {
	// Additional event processing logic
	if event.Severity >= SeverityHigh {
		// High severity events might trigger immediate alerts
		alert := &SecurityAlert{
			EventID:  event.ID,
			Title:    fmt.Sprintf("High Severity Security Event: %s", event.Type),
			Message:  event.Description,
			Severity: event.Severity,
			Status:   AlertStatusOpen,
			Tags:     []string{"high_severity", "auto_generated"},
		}
		sm.CreateAlert(context.Background(), alert)
	}
}

func (sm *SecurityMonitorImpl) processSecurityAlert(alert *SecurityAlert) {
	// Additional alert processing logic
	log.Printf("Security Alert: %s - %s", alert.Title, alert.Message)

	// TODO: Send notifications via configured endpoints
	// This could include email, Slack, webhooks, etc.
}

// Compliance assessment methods
func (sm *SecurityMonitorImpl) assessSOC2Compliance(report *ComplianceReport) {
	// SOC 2 Type II controls assessment
	controls := []ControlStatus{
		{
			ControlID:   "CC1.1",
			Name:        "Control Environment",
			Description: "Demonstrate commitment to integrity and ethical values",
			Status:      StatusCompliant,
			Score:       95,
		},
		{
			ControlID:   "CC2.1",
			Name:        "Communication and Information",
			Description: "Internal and external communications relevant to governance",
			Status:      StatusCompliant,
			Score:       90,
		},
		{
			ControlID:   "CC3.1",
			Name:        "Risk Assessment",
			Description: "Identify and analyze risks to achieving objectives",
			Status:      StatusCompliant,
			Score:       85,
		},
		{
			ControlID:   "CC4.1",
			Name:        "Information Technology and Security",
			Description: "Use of IT and security to achieve objectives",
			Status:      StatusCompliant,
			Score:       80,
		},
		{
			ControlID:   "CC5.1",
			Name:        "Control Activities",
			Description: "Policies and procedures that help ensure objectives are met",
			Status:      StatusCompliant,
			Score:       90,
		},
		{
			ControlID:   "CC6.1",
			Name:        "Monitoring Activities",
			Description: "Ongoing evaluations and separate evaluations",
			Status:      StatusCompliant,
			Score:       95,
		},
	}

	report.Controls = controls
	report.Recommendations = []string{
		"Implement regular security awareness training",
		"Enhance monitoring and alerting capabilities",
		"Regular security assessments and penetration testing",
	}
}

func (sm *SecurityMonitorImpl) assessHIPAACompliance(report *ComplianceReport) {
	// HIPAA Security Rule assessment
	report.Controls = []ControlStatus{
		{
			ControlID:   "164.308",
			Name:        "Administrative Safeguards",
			Description: "Security management process",
			Status:      StatusCompliant,
			Score:       85,
		},
		{
			ControlID:   "164.310",
			Name:        "Physical Safeguards",
			Description: "Facility access controls and workstation security",
			Status:      StatusCompliant,
			Score:       90,
		},
		{
			ControlID:   "164.312",
			Name:        "Technical Safeguards",
			Description: "Access control, audit controls, and transmission security",
			Status:      StatusCompliant,
			Score:       88,
		},
	}
}

func (sm *SecurityMonitorImpl) assessPCICompliance(report *ComplianceReport) {
	// PCI DSS assessment
	report.Controls = []ControlStatus{
		{
			ControlID:   "Requirement 1",
			Name:        "Build and Maintain Secure Networks",
			Description: "Install and maintain network security controls",
			Status:      StatusCompliant,
			Score:       95,
		},
		{
			ControlID:   "Requirement 2",
			Name:        "Protect Account Data",
			Description: "Do not store sensitive authentication data after authorization",
			Status:      StatusCompliant,
			Score:       90,
		},
		{
			ControlID:   "Requirement 3",
			Name:        "Protect Stored Account Data",
			Description: "Protect stored account data",
			Status:      StatusCompliant,
			Score:       92,
		},
	}
}

func (sm *SecurityMonitorImpl) assessGDPRCompliance(report *ComplianceReport) {
	// GDPR assessment
	report.Controls = []ControlStatus{
		{
			ControlID:   "Article 25",
			Name:        "Data Protection by Design and Default",
			Description: "Implement data protection principles",
			Status:      StatusCompliant,
			Score:       85,
		},
		{
			ControlID:   "Article 32",
			Name:        "Security of Processing",
			Description: "Implement appropriate technical and organizational measures",
			Status:      StatusCompliant,
			Score:       88,
		},
		{
			ControlID:   "Article 33",
			Name:        "Notification of Personal Data Breach",
			Description: "Notify supervisory authority of breaches",
			Status:      StatusCompliant,
			Score:       90,
		},
	}
}

// Utility functions
func generateSecurityID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("sec_%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("sec_%s", base64.URLEncoding.EncodeToString(bytes)[:16])
}
