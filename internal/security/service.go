package security

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
)

// SecurityService provides comprehensive security management and monitoring
type SecurityService struct {
	config        *SecurityConfig
	monitor       SecurityMonitor
	credentialMgr *database.CredentialManager
	auditLogger   *database.AuditLogger
	mu            sync.RWMutex
	isInitialized bool
}

// NewSecurityService creates a new security service
func NewSecurityService(config *SecurityConfig, auditLogger *database.AuditLogger) (*SecurityService, error) {
	if config == nil {
		config = &SecurityConfig{
			Enabled:                 true,
			EventRetentionPeriod:    90 * 24 * time.Hour,
			AlertRetentionPeriod:    30 * 24 * time.Hour,
			EnableRealTimeAlerts:    true,
			EnableAnomalyDetection:  true,
			AnomalyThreshold:        0.7,
			EnableComplianceReports: true,
			ComplianceFrameworks:    []ComplianceFramework{ComplianceSOC2},
			EnableIPBlacklisting:    true,
			MaxFailedLoginAttempts:  5,
			LockoutDuration:         15 * time.Minute,
			EnableRateLimiting:      true,
			RateLimitRequests:       100,
			RateLimitWindow:         time.Minute,
		}
	}

	service := &SecurityService{
		config:        config,
		auditLogger:   auditLogger,
		isInitialized: false,
	}

	// Initialize security monitor
	service.monitor = NewSecurityMonitor(config, auditLogger)

	return service, nil
}

// Initialize initializes the security service
func (ss *SecurityService) Initialize(ctx context.Context, credentialMgr *database.CredentialManager) error {
	ss.mu.Lock()
	defer ss.mu.Unlock()

	if ss.isInitialized {
		return fmt.Errorf("security service already initialized")
	}

	ss.credentialMgr = credentialMgr

	// Log security service initialization
	ss.auditLogger.LogEvent(database.AuditEvent{
		Type:        database.AuditEventSystemInit,
		Timestamp:   time.Now(),
		Description: "Security service initialized",
		Details: map[string]interface{}{
			"config": ss.config,
		},
	})

	ss.isInitialized = true
	log.Println("Security service initialized successfully")
	return nil
}

// LogSecurityEvent logs a security event
func (ss *SecurityService) LogSecurityEvent(ctx context.Context, event *SecurityEvent) error {
	if !ss.isInitialized {
		return fmt.Errorf("security service not initialized")
	}

	// Add context information
	if event.IPAddress == "" {
		event.IPAddress = getIPAddressFromContext(ctx)
	}
	if event.UserAgent == "" {
		event.UserAgent = getUserAgentFromContext(ctx)
	}

	return ss.monitor.LogEvent(ctx, event)
}

// CreateAlert creates a security alert
func (ss *SecurityService) CreateAlert(ctx context.Context, alert *SecurityAlert) error {
	if !ss.isInitialized {
		return fmt.Errorf("security service not initialized")
	}

	return ss.monitor.CreateAlert(ctx, alert)
}

// GetSecurityEvents retrieves security events
func (ss *SecurityService) GetSecurityEvents(ctx context.Context, filter EventFilter) ([]SecurityEvent, error) {
	if !ss.isInitialized {
		return nil, fmt.Errorf("security service not initialized")
	}

	return ss.monitor.GetEvents(ctx, filter)
}

// GetSecurityAlerts retrieves security alerts
func (ss *SecurityService) GetSecurityAlerts(ctx context.Context, filter AlertFilter) ([]SecurityAlert, error) {
	if !ss.isInitialized {
		return nil, fmt.Errorf("security service not initialized")
	}

	return ss.monitor.GetAlerts(ctx, filter)
}

// GetSecurityMetrics retrieves security metrics
func (ss *SecurityService) GetSecurityMetrics(ctx context.Context, timeRange string) (*SecurityMetrics, error) {
	if !ss.isInitialized {
		return nil, fmt.Errorf("security service not initialized")
	}

	return ss.monitor.GetMetrics(ctx, timeRange)
}

// GetComplianceReport generates a compliance report
func (ss *SecurityService) GetComplianceReport(ctx context.Context, framework ComplianceFramework, period string) (*ComplianceReport, error) {
	if !ss.isInitialized {
		return nil, fmt.Errorf("security service not initialized")
	}

	return ss.monitor.GetComplianceReport(ctx, framework, period)
}

// UpdateAlertStatus updates the status of a security alert
func (ss *SecurityService) UpdateAlertStatus(ctx context.Context, alertID string, status AlertStatus) error {
	if !ss.isInitialized {
		return fmt.Errorf("security service not initialized")
	}

	return ss.monitor.UpdateAlertStatus(ctx, alertID, status)
}

// StoreCredential securely stores a credential with security monitoring
func (ss *SecurityService) StoreCredential(ctx context.Context, credential *database.Credential, masterPassword, userID string) error {
	if !ss.isInitialized {
		return fmt.Errorf("security service not initialized")
	}

	// Log credential creation attempt
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeCredentialCreated,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", credential.ID),
		Description: fmt.Sprintf("Credential %s created by user %s", credential.Name, userID),
		Severity:    SeverityMedium,
		Details: map[string]interface{}{
			"credential_id":   credential.ID,
			"credential_name": credential.Name,
			"credential_type": credential.Type,
			"metadata":        credential.Metadata,
		},
	})

	// Store the credential
	err := ss.credentialMgr.StoreCredential(credential, masterPassword)
	if err != nil {
		// Log failed credential creation
		ss.LogSecurityEvent(ctx, &SecurityEvent{
			Type:        EventTypeCredentialCreated,
			UserID:      userID,
			Resource:    fmt.Sprintf("credential:%s", credential.ID),
			Description: fmt.Sprintf("Failed to create credential %s: %v", credential.Name, err),
			Severity:    SeverityHigh,
			Result:      ResultFailure,
			Details: map[string]interface{}{
				"credential_id":   credential.ID,
				"credential_name": credential.Name,
				"error":           err.Error(),
			},
		})
		return err
	}

	// Log successful credential creation
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeCredentialCreated,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", credential.ID),
		Description: fmt.Sprintf("Credential %s created successfully", credential.Name),
		Severity:    SeverityLow,
		Result:      ResultSuccess,
		Details: map[string]interface{}{
			"credential_id":   credential.ID,
			"credential_name": credential.Name,
			"credential_type": credential.Type,
		},
	})

	return nil
}

// RetrieveCredential securely retrieves a credential with security monitoring
func (ss *SecurityService) RetrieveCredential(ctx context.Context, id, masterPassword, userID string) (*database.Credential, error) {
	if !ss.isInitialized {
		return nil, fmt.Errorf("security service not initialized")
	}

	// Log credential access attempt
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeCredentialAccessed,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", id),
		Description: fmt.Sprintf("Credential %s accessed by user %s", id, userID),
		Severity:    SeverityLow,
		Details: map[string]interface{}{
			"credential_id": id,
			"user_id":       userID,
		},
	})

	// Retrieve the credential
	credential, err := ss.credentialMgr.RetrieveCredential(id, masterPassword, userID)
	if err != nil {
		// Log failed credential access
		ss.LogSecurityEvent(ctx, &SecurityEvent{
			Type:        EventTypeCredentialAccessed,
			UserID:      userID,
			Resource:    fmt.Sprintf("credential:%s", id),
			Description: fmt.Sprintf("Failed to access credential %s: %v", id, err),
			Severity:    SeverityHigh,
			Result:      ResultFailure,
			Details: map[string]interface{}{
				"credential_id": id,
				"error":         err.Error(),
			},
		})
		return nil, err
	}

	// Log successful credential access
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeCredentialAccessed,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", id),
		Description: fmt.Sprintf("Credential %s accessed successfully", credential.Name),
		Severity:    SeverityLow,
		Result:      ResultSuccess,
		Details: map[string]interface{}{
			"credential_id":   id,
			"credential_name": credential.Name,
			"credential_type": credential.Type,
		},
	})

	return credential, nil
}

// DeleteCredential securely deletes a credential with security monitoring
func (ss *SecurityService) DeleteCredential(ctx context.Context, id, userID string) error {
	if !ss.isInitialized {
		return fmt.Errorf("security service not initialized")
	}

	// Log credential deletion attempt
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeCredentialDeleted,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", id),
		Description: fmt.Sprintf("Credential %s deleted by user %s", id, userID),
		Severity:    SeverityHigh,
		Details: map[string]interface{}{
			"credential_id": id,
			"user_id":       userID,
		},
	})

	// Delete the credential
	err := ss.credentialMgr.DeleteCredential(id, userID)
	if err != nil {
		// Log failed credential deletion
		ss.LogSecurityEvent(ctx, &SecurityEvent{
			Type:        EventTypeCredentialDeleted,
			UserID:      userID,
			Resource:    fmt.Sprintf("credential:%s", id),
			Description: fmt.Sprintf("Failed to delete credential %s: %v", id, err),
			Severity:    SeverityHigh,
			Result:      ResultFailure,
			Details: map[string]interface{}{
				"credential_id": id,
				"error":         err.Error(),
			},
		})
		return err
	}

	// Log successful credential deletion
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeCredentialDeleted,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", id),
		Description: fmt.Sprintf("Credential %s deleted successfully", id),
		Severity:    SeverityHigh,
		Result:      ResultSuccess,
		Details: map[string]interface{}{
			"credential_id": id,
		},
	})

	return nil
}

// RotateCredentialKey rotates the encryption key for a credential
func (ss *SecurityService) RotateCredentialKey(ctx context.Context, id, oldMasterPassword, newMasterPassword, userID string) error {
	if !ss.isInitialized {
		return fmt.Errorf("security service not initialized")
	}

	// Log key rotation attempt
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeCredentialRotated,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", id),
		Description: fmt.Sprintf("Key rotation initiated for credential %s", id),
		Severity:    SeverityHigh,
		Details: map[string]interface{}{
			"credential_id": id,
			"user_id":       userID,
		},
	})

	// Rotate the key
	err := ss.credentialMgr.RotateCredentialKey(id, oldMasterPassword, newMasterPassword)
	if err != nil {
		// Log failed key rotation
		ss.LogSecurityEvent(ctx, &SecurityEvent{
			Type:        EventTypeCredentialRotated,
			UserID:      userID,
			Resource:    fmt.Sprintf("credential:%s", id),
			Description: fmt.Sprintf("Key rotation failed for credential %s: %v", id, err),
			Severity:    SeverityCritical,
			Result:      ResultFailure,
			Details: map[string]interface{}{
				"credential_id": id,
				"error":         err.Error(),
			},
		})
		return err
	}

	// Log successful key rotation
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeCredentialRotated,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", id),
		Description: fmt.Sprintf("Key rotation completed successfully for credential %s", id),
		Severity:    SeverityMedium,
		Result:      ResultSuccess,
		Details: map[string]interface{}{
			"credential_id": id,
		},
	})

	return nil
}

// CheckCredentialAccess checks if a user has access to a credential
func (ss *SecurityService) CheckCredentialAccess(ctx context.Context, credentialID, userID string) error {
	if !ss.isInitialized {
		return fmt.Errorf("security service not initialized")
	}

	// This is a placeholder - in a real implementation, you would check RBAC policies
	// For now, we'll just log the access check
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeAccessGranted,
		UserID:      userID,
		Resource:    fmt.Sprintf("credential:%s", credentialID),
		Description: fmt.Sprintf("Access check performed for credential %s", credentialID),
		Severity:    SeverityLow,
		Result:      ResultSuccess,
		Details: map[string]interface{}{
			"credential_id": credentialID,
			"user_id":       userID,
			"action":        "access_check",
		},
	})

	return nil
}

// LogUserLogin logs a user login event
func (ss *SecurityService) LogUserLogin(ctx context.Context, userID, username, ipAddress, userAgent string, success bool) {
	eventType := EventTypeLoginSuccess
	severity := SeverityLow
	result := ResultSuccess
	description := fmt.Sprintf("User %s logged in successfully", username)

	if !success {
		eventType = EventTypeLoginFailure
		severity = SeverityMedium
		result = ResultFailure
		description = fmt.Sprintf("Failed login attempt for user %s", username)
	}

	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        eventType,
		UserID:      userID,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		Description: description,
		Severity:    severity,
		Result:      result,
		Details: map[string]interface{}{
			"username": username,
			"success":  success,
		},
	})
}

// LogUserLogout logs a user logout event
func (ss *SecurityService) LogUserLogout(ctx context.Context, userID, username, ipAddress string) {
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeLogout,
		UserID:      userID,
		IPAddress:   ipAddress,
		Description: fmt.Sprintf("User %s logged out", username),
		Severity:    SeverityLow,
		Result:      ResultSuccess,
		Details: map[string]interface{}{
			"username": username,
		},
	})
}

// LogDataAccess logs data access events
func (ss *SecurityService) LogDataAccess(ctx context.Context, userID, resource, action, ipAddress string) {
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeDataRead,
		UserID:      userID,
		Resource:    resource,
		Action:      action,
		IPAddress:   ipAddress,
		Description: fmt.Sprintf("Data access: %s %s by user %s", action, resource, userID),
		Severity:    SeverityLow,
		Result:      ResultSuccess,
		Details: map[string]interface{}{
			"resource": resource,
			"action":   action,
		},
	})
}

// LogQueryExecution logs query execution events
func (ss *SecurityService) LogQueryExecution(ctx context.Context, userID, query, database, ipAddress string) {
	ss.LogSecurityEvent(ctx, &SecurityEvent{
		Type:        EventTypeDataQuery,
		UserID:      userID,
		Resource:    database,
		IPAddress:   ipAddress,
		Description: fmt.Sprintf("Query executed by user %s on %s", userID, database),
		Severity:    SeverityLow,
		Result:      ResultSuccess,
		Details: map[string]interface{}{
			"database":     database,
			"query_length": len(query),
			// Note: We don't log the actual query for security reasons
		},
	})
}

// IsBlockedIP checks if an IP address is blocked
func (ss *SecurityService) IsBlockedIP(ipAddress string) bool {
	if !ss.isInitialized {
		return false
	}

	// This is a simplified check - in a real implementation, you'd check the monitor's blocked IPs
	// For now, we'll return false
	return false
}

// GetBlockedIPs returns the list of blocked IP addresses
func (ss *SecurityService) GetBlockedIPs() []string {
	if !ss.isInitialized {
		return []string{}
	}

	metrics, err := ss.GetSecurityMetrics(context.Background(), "24h")
	if err != nil {
		return []string{}
	}

	return metrics.BlockedIPs
}

// Shutdown gracefully shuts down the security service
func (ss *SecurityService) Shutdown() error {
	ss.mu.Lock()
	defer ss.mu.Unlock()

	if !ss.isInitialized {
		return nil
	}

	// Log shutdown
	ss.auditLogger.LogEvent(database.AuditEvent{
		Type:        database.AuditEventSystemShutdown,
		Timestamp:   time.Now(),
		Description: "Security service shutting down",
	})

	// Stop the monitor
	if monitor, ok := ss.monitor.(*SecurityMonitorImpl); ok {
		monitor.Stop()
	}

	ss.isInitialized = false
	log.Println("Security service shut down successfully")
	return nil
}

// Helper functions

func getIPAddressFromContext(ctx context.Context) string {
	// In a real implementation, this would extract the IP from the HTTP request context
	// For now, return a placeholder
	return "127.0.0.1"
}

func getUserAgentFromContext(ctx context.Context) string {
	// In a real implementation, this would extract the User-Agent from the HTTP request context
	// For now, return a placeholder
	return "Unknown"
}

// GenerateSecureToken generates a cryptographically secure token
func GenerateSecureToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", bytes), nil
}
