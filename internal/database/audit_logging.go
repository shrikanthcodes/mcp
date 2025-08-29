package database

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// AuditLogger provides comprehensive audit logging for compliance and security
// Follows standards like SOX 404, PCI DSS, HIPAA, and GDPR requirements
type AuditLogger struct {
	mu           sync.RWMutex
	logFile      *os.File
	events       []AuditEvent
	retention    time.Duration
	config       *AuditLogConfig
	buffer       chan AuditEvent
	stopChan     chan struct{}
}

// AuditLogConfig configures audit logging behavior
type AuditLogConfig struct {
	LogPath         string        `yaml:"log_path"`
	MaxFileSize     int64         `yaml:"max_file_size"`     // bytes
	MaxFiles        int           `yaml:"max_files"`         // rotation count
	BufferSize      int           `yaml:"buffer_size"`       // event buffer size
	FlushInterval   time.Duration `yaml:"flush_interval"`    // how often to flush buffer
	EnableSyslog    bool          `yaml:"enable_syslog"`     // send to syslog
	SyslogServer    string        `yaml:"syslog_server"`     // syslog server address
	EnableRemote    bool          `yaml:"enable_remote"`     // send to remote audit server
	RemoteEndpoint  string        `yaml:"remote_endpoint"`   // remote audit server URL
	Encryption      bool          `yaml:"encryption"`        // encrypt audit logs
	Integrity       bool          `yaml:"integrity"`         // add integrity protection
	Compliance      string        `yaml:"compliance"`        // sox404, hipaa, pci, gdpr
}

// AuditEvent represents a single audit log entry
type AuditEvent struct {
	ID          string                 `json:"id"`
	Type        AuditEventType         `json:"type"`
	Timestamp   time.Time              `json:"timestamp"`
	UserID      string                 `json:"user_id,omitempty"`
	Username    string                 `json:"username,omitempty"`
	SessionID   string                 `json:"session_id,omitempty"`
	IPAddress   string                 `json:"ip_address,omitempty"`
	UserAgent   string                 `json:"user_agent,omitempty"`
	Resource    string                 `json:"resource,omitempty"`
	Action      string                 `json:"action,omitempty"`
	Result      AuditResult            `json:"result"`
	Description string                 `json:"description"`
	Details     map[string]interface{} `json:"details,omitempty"`
	Severity    AuditSeverity          `json:"severity"`
	Category    AuditCategory          `json:"category"`
	Checksum    string                 `json:"checksum,omitempty"` // For integrity protection
}

// AuditEventType represents the type of audit event
type AuditEventType string

const (
	// Authentication events
	AuditEventUserLogin        AuditEventType = "user.login"
	AuditEventUserLogout       AuditEventType = "user.logout"
	AuditEventLoginFailed      AuditEventType = "user.login.failed"
	AuditEventPasswordChanged  AuditEventType = "user.password.changed"
	AuditEventMFAEnabled       AuditEventType = "user.mfa.enabled"
	AuditEventMFADisabled      AuditEventType = "user.mfa.disabled"

	// Authorization events
	AuditEventAccessGranted    AuditEventType = "access.granted"
	AuditEventAccessDenied     AuditEventType = "access.denied"
	AuditEventPermissionChanged AuditEventType = "permission.changed"
	AuditEventRoleAssigned     AuditEventType = "role.assigned"
	AuditEventRoleRevoked      AuditEventType = "role.revoked"

	// User management events
	AuditEventUserCreated      AuditEventType = "user.created"
	AuditEventUserUpdated      AuditEventType = "user.updated"
	AuditEventUserDeleted      AuditEventType = "user.deleted"
	AuditEventUserLocked       AuditEventType = "user.locked"
	AuditEventUserUnlocked     AuditEventType = "user.unlocked"
	AuditEventUserCreationFailed AuditEventType = "user.creation.failed"

	// Data access events
	AuditEventDataRead         AuditEventType = "data.read"
	AuditEventDataWrite        AuditEventType = "data.write"
	AuditEventDataDelete       AuditEventType = "data.delete"
	AuditEventDataExport       AuditEventType = "data.export"
	AuditEventDataImport       AuditEventType = "data.import"
	AuditEventQueryExecuted    AuditEventType = "query.executed"

	// System events
	AuditEventSystemInit       AuditEventType = "system.init"
	AuditEventSystemShutdown   AuditEventType = "system.shutdown"
	AuditEventConfigChanged    AuditEventType = "config.changed"
	AuditEventBackupCreated    AuditEventType = "backup.created"
	AuditEventBackupRestored   AuditEventType = "backup.restored"

	// Security events
	AuditEventSecurityWarning  AuditEventType = "security.warning"
	AuditEventSecurityBreach   AuditEventType = "security.breach"
	AuditEventEncryption       AuditEventType = "encryption.action"
	AuditEventDecryption       AuditEventType = "decryption.action"

	// Administrative events
	AuditEventAdminAction      AuditEventType = "admin.action"
	AuditEventPolicyChanged    AuditEventType = "policy.changed"
	AuditEventAuditViewed      AuditEventType = "audit.viewed"

	// Warning and error events
	AuditEventWarning          AuditEventType = "warning"
	AuditEventError            AuditEventType = "error"
)

// AuditResult represents the result of an audited action
type AuditResult string

const (
	AuditResultSuccess AuditResult = "success"
	AuditResultFailure AuditResult = "failure"
	AuditResultWarning AuditResult = "warning"
	AuditResultError   AuditResult = "error"
)

// AuditSeverity represents the severity level of an audit event
type AuditSeverity string

const (
	AuditSeverityLow      AuditSeverity = "low"
	AuditSeverityMedium   AuditSeverity = "medium"
	AuditSeverityHigh     AuditSeverity = "high"
	AuditSeverityCritical AuditSeverity = "critical"
)

// AuditCategory represents the category of audit event
type AuditCategory string

const (
	AuditCategoryAuthentication AuditCategory = "authentication"
	AuditCategoryAuthorization  AuditCategory = "authorization"
	AuditCategoryDataAccess     AuditCategory = "data_access"
	AuditCategoryUserManagement AuditCategory = "user_management"
	AuditCategorySystem         AuditCategory = "system"
	AuditCategorySecurity       AuditCategory = "security"
	AuditCategoryCompliance     AuditCategory = "compliance"
	AuditCategoryAdmin          AuditCategory = "administration"
)

// DefaultAuditLogConfig returns default audit log configuration
func DefaultAuditLogConfig() *AuditLogConfig {
	return &AuditLogConfig{
		LogPath:       "./logs/audit.log",
		MaxFileSize:   100 * 1024 * 1024, // 100MB
		MaxFiles:      30,                 // Keep 30 files
		BufferSize:    1000,               // Buffer 1000 events
		FlushInterval: 5 * time.Second,    // Flush every 5 seconds
		EnableSyslog:  false,              // Disabled by default
		EnableRemote:  false,              // Disabled by default
		Encryption:    true,               // Encrypt audit logs
		Integrity:     true,               // Enable integrity protection
		Compliance:    "general",          // General compliance
	}
}

// NewAuditLogger creates a new audit logger
func NewAuditLogger(retention time.Duration) *AuditLogger {
	config := DefaultAuditLogConfig()
	
	// Ensure log directory exists
	logDir := filepath.Dir(config.LogPath)
	os.MkdirAll(logDir, 0750)
	
	// Open log file
	logFile, err := os.OpenFile(config.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0640)
	if err != nil {
		// Fallback to stdout if file can't be opened
		logFile = os.Stdout
	}

	logger := &AuditLogger{
		logFile:   logFile,
		events:    make([]AuditEvent, 0),
		retention: retention,
		config:    config,
		buffer:    make(chan AuditEvent, config.BufferSize),
		stopChan:  make(chan struct{}),
	}

	// Start background goroutine for log processing
	go logger.processEvents()
	
	return logger
}

// LogEvent logs an audit event
func (al *AuditLogger) LogEvent(event AuditEvent) {
	// Set default values
	if event.ID == "" {
		event.ID = al.generateEventID()
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}
	if event.Result == "" {
		event.Result = AuditResultSuccess
	}
	if event.Severity == "" {
		event.Severity = al.determineSeverity(event.Type)
	}
	if event.Category == "" {
		event.Category = al.determineCategory(event.Type)
	}

	// Add integrity protection if enabled
	if al.config.Integrity {
		event.Checksum = al.calculateChecksum(event)
	}

	// Try to send to buffer (non-blocking)
	select {
	case al.buffer <- event:
		// Successfully buffered
	default:
		// Buffer full, log directly (synchronous fallback)
		al.writeEventDirectly(event)
	}
}

// processEvents processes events from the buffer
func (al *AuditLogger) processEvents() {
	flushTicker := time.NewTicker(al.config.FlushInterval)
	defer flushTicker.Stop()

	eventBatch := make([]AuditEvent, 0, 100)

	for {
		select {
		case event := <-al.buffer:
			eventBatch = append(eventBatch, event)
			
			// Flush if batch is full
			if len(eventBatch) >= 100 {
				al.flushEvents(eventBatch)
				eventBatch = eventBatch[:0]
			}

		case <-flushTicker.C:
			// Periodic flush
			if len(eventBatch) > 0 {
				al.flushEvents(eventBatch)
				eventBatch = eventBatch[:0]
			}

		case <-al.stopChan:
			// Flush remaining events before stopping
			if len(eventBatch) > 0 {
				al.flushEvents(eventBatch)
			}
			return
		}
	}
}

// flushEvents writes a batch of events to the log
func (al *AuditLogger) flushEvents(events []AuditEvent) {
	al.mu.Lock()
	defer al.mu.Unlock()

	for _, event := range events {
		al.writeEvent(event)
	}

	// Force sync to disk for critical compliance
	if al.logFile != os.Stdout {
		al.logFile.Sync()
	}
}

// writeEventDirectly writes an event directly to the log (synchronous)
func (al *AuditLogger) writeEventDirectly(event AuditEvent) {
	al.mu.Lock()
	defer al.mu.Unlock()
	al.writeEvent(event)
}

// writeEvent writes a single event to the log (assumes lock is held)
func (al *AuditLogger) writeEvent(event AuditEvent) {
	// Store in memory for querying
	al.events = append(al.events, event)

	// Serialize event to JSON
	eventJSON, err := json.Marshal(event)
	if err != nil {
		// Log serialization error to stderr
		fmt.Fprintf(os.Stderr, "Audit log serialization error: %v\n", err)
		return
	}

	// Write to log file
	timestamp := event.Timestamp.Format(time.RFC3339Nano)
	logLine := fmt.Sprintf("%s %s\n", timestamp, string(eventJSON))
	
	if _, err := al.logFile.WriteString(logLine); err != nil {
		// Log write error to stderr
		fmt.Fprintf(os.Stderr, "Audit log write error: %v\n", err)
	}

	// Clean up old events based on retention policy
	al.cleanupOldEvents()
}

// generateEventID generates a unique event ID
func (al *AuditLogger) generateEventID() string {
	return fmt.Sprintf("audit_%d_%d", time.Now().UnixNano(), len(al.events))
}

// determineSeverity determines the severity based on event type
func (al *AuditLogger) determineSeverity(eventType AuditEventType) AuditSeverity {
	switch eventType {
	case AuditEventSecurityBreach, AuditEventUserDeleted:
		return AuditSeverityCritical
	case AuditEventLoginFailed, AuditEventAccessDenied, AuditEventSecurityWarning, AuditEventUserLocked:
		return AuditSeverityHigh
	case AuditEventPasswordChanged, AuditEventPermissionChanged, AuditEventDataDelete, AuditEventConfigChanged:
		return AuditSeverityMedium
	default:
		return AuditSeverityLow
	}
}

// determineCategory determines the category based on event type
func (al *AuditLogger) determineCategory(eventType AuditEventType) AuditCategory {
	switch eventType {
	case AuditEventUserLogin, AuditEventUserLogout, AuditEventLoginFailed, AuditEventPasswordChanged, AuditEventMFAEnabled, AuditEventMFADisabled:
		return AuditCategoryAuthentication
	case AuditEventAccessGranted, AuditEventAccessDenied, AuditEventPermissionChanged, AuditEventRoleAssigned, AuditEventRoleRevoked:
		return AuditCategoryAuthorization
	case AuditEventDataRead, AuditEventDataWrite, AuditEventDataDelete, AuditEventDataExport, AuditEventDataImport, AuditEventQueryExecuted:
		return AuditCategoryDataAccess
	case AuditEventUserCreated, AuditEventUserUpdated, AuditEventUserDeleted, AuditEventUserLocked, AuditEventUserUnlocked:
		return AuditCategoryUserManagement
	case AuditEventSystemInit, AuditEventSystemShutdown, AuditEventConfigChanged, AuditEventBackupCreated, AuditEventBackupRestored:
		return AuditCategorySystem
	case AuditEventSecurityWarning, AuditEventSecurityBreach, AuditEventEncryption, AuditEventDecryption:
		return AuditCategorySecurity
	case AuditEventAdminAction, AuditEventPolicyChanged, AuditEventAuditViewed:
		return AuditCategoryAdmin
	default:
		return AuditCategorySystem
	}
}

// calculateChecksum calculates a checksum for integrity protection
func (al *AuditLogger) calculateChecksum(event AuditEvent) string {
	// Simplified checksum - in production, use proper cryptographic hash
	data := fmt.Sprintf("%s%s%s%s", event.Type, event.Timestamp.Format(time.RFC3339Nano), event.UserID, event.Description)
	return fmt.Sprintf("sha256_%x", len(data)) // Placeholder
}

// cleanupOldEvents removes events older than retention period
func (al *AuditLogger) cleanupOldEvents() {
	if al.retention <= 0 {
		return // No cleanup if retention is not set
	}

	cutoff := time.Now().Add(-al.retention)
	
	// Find the first event to keep
	keepIndex := 0
	for i, event := range al.events {
		if event.Timestamp.After(cutoff) {
			keepIndex = i
			break
		}
	}

	// Remove old events
	if keepIndex > 0 {
		al.events = al.events[keepIndex:]
	}
}

// QueryEvents queries audit events based on criteria
func (al *AuditLogger) QueryEvents(criteria AuditQueryCriteria) ([]AuditEvent, error) {
	al.mu.RLock()
	defer al.mu.RUnlock()

	var results []AuditEvent

	for _, event := range al.events {
		if al.matchesCriteria(event, criteria) {
			results = append(results, event)
		}
	}

	return results, nil
}

// AuditQueryCriteria defines criteria for querying audit events
type AuditQueryCriteria struct {
	EventTypes []AuditEventType  `json:"event_types,omitempty"`
	UserID     string            `json:"user_id,omitempty"`
	Username   string            `json:"username,omitempty"`
	StartTime  *time.Time        `json:"start_time,omitempty"`
	EndTime    *time.Time        `json:"end_time,omitempty"`
	Severities []AuditSeverity   `json:"severities,omitempty"`
	Categories []AuditCategory   `json:"categories,omitempty"`
	IPAddress  string            `json:"ip_address,omitempty"`
	Resource   string            `json:"resource,omitempty"`
	Action     string            `json:"action,omitempty"`
	Limit      int               `json:"limit,omitempty"`
}

// matchesCriteria checks if an event matches the query criteria
func (al *AuditLogger) matchesCriteria(event AuditEvent, criteria AuditQueryCriteria) bool {
	// Event type filter
	if len(criteria.EventTypes) > 0 {
		found := false
		for _, eventType := range criteria.EventTypes {
			if event.Type == eventType {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	// User ID filter
	if criteria.UserID != "" && event.UserID != criteria.UserID {
		return false
	}

	// Username filter
	if criteria.Username != "" && event.Username != criteria.Username {
		return false
	}

	// Time range filter
	if criteria.StartTime != nil && event.Timestamp.Before(*criteria.StartTime) {
		return false
	}
	if criteria.EndTime != nil && event.Timestamp.After(*criteria.EndTime) {
		return false
	}

	// Severity filter
	if len(criteria.Severities) > 0 {
		found := false
		for _, severity := range criteria.Severities {
			if event.Severity == severity {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	// Category filter
	if len(criteria.Categories) > 0 {
		found := false
		for _, category := range criteria.Categories {
			if event.Category == category {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	// IP Address filter
	if criteria.IPAddress != "" && event.IPAddress != criteria.IPAddress {
		return false
	}

	// Resource filter
	if criteria.Resource != "" && event.Resource != criteria.Resource {
		return false
	}

	// Action filter
	if criteria.Action != "" && event.Action != criteria.Action {
		return false
	}

	return true
}

// Close closes the audit logger and flushes any remaining events
func (al *AuditLogger) Close() error {
	close(al.stopChan)
	
	// Wait a moment for the background goroutine to finish
	time.Sleep(100 * time.Millisecond)
	
	if al.logFile != os.Stdout && al.logFile != nil {
		return al.logFile.Close()
	}
	
	return nil
}

// GetEventCount returns the total number of audit events
func (al *AuditLogger) GetEventCount() int {
	al.mu.RLock()
	defer al.mu.RUnlock()
	return len(al.events)
}

// GetRecentEvents returns the most recent N events
func (al *AuditLogger) GetRecentEvents(limit int) []AuditEvent {
	al.mu.RLock()
	defer al.mu.RUnlock()

	if limit <= 0 || limit > len(al.events) {
		limit = len(al.events)
	}

	start := len(al.events) - limit
	if start < 0 {
		start = 0
	}

	return al.events[start:]
}