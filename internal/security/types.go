package security

import (
	"context"
	"time"
)

// SecurityEvent represents a security-related event that occurred in the system
type SecurityEvent struct {
	ID          string                 `json:"id"`
	Type        SecurityEventType      `json:"type"`
	Severity    SecuritySeverity       `json:"severity"`
	Description string                 `json:"description"`
	Timestamp   time.Time              `json:"timestamp"`
	UserID      string                 `json:"user_id,omitempty"`
	SessionID   string                 `json:"session_id,omitempty"`
	IPAddress   string                 `json:"ip_address,omitempty"`
	UserAgent   string                 `json:"user_agent,omitempty"`
	Resource    string                 `json:"resource,omitempty"`
	Action      string                 `json:"action,omitempty"`
	Result      SecurityEventResult    `json:"result"`
	Details     map[string]interface{} `json:"details,omitempty"`
	Compliance  ComplianceFramework    `json:"compliance,omitempty"`
	RiskScore   int                    `json:"risk_score"` // 1-100 scale
}

// SecurityEventType defines different types of security events
type SecurityEventType string

const (
	// Authentication events
	EventTypeLoginSuccess      SecurityEventType = "auth.login.success"
	EventTypeLoginFailure      SecurityEventType = "auth.login.failure"
	EventTypeLogout            SecurityEventType = "auth.logout"
	EventTypePasswordChange    SecurityEventType = "auth.password.change"
	EventTypeMFAEnabled        SecurityEventType = "auth.mfa.enabled"
	EventTypeMFADisabled       SecurityEventType = "auth.mfa.disabled"
	EventTypeSessionExpired    SecurityEventType = "auth.session.expired"
	EventTypeBruteForceAttempt SecurityEventType = "auth.brute_force.attempt"

	// Authorization events
	EventTypeAccessGranted       SecurityEventType = "authz.access.granted"
	EventTypeAccessDenied        SecurityEventType = "authz.access.denied"
	EventTypePrivilegeEscalation SecurityEventType = "authz.privilege.escalation"
	EventTypeRoleChange          SecurityEventType = "authz.role.change"

	// Credential events
	EventTypeCredentialCreated  SecurityEventType = "credential.created"
	EventTypeCredentialAccessed SecurityEventType = "credential.accessed"
	EventTypeCredentialModified SecurityEventType = "credential.modified"
	EventTypeCredentialDeleted  SecurityEventType = "credential.deleted"
	EventTypeCredentialExpired  SecurityEventType = "credential.expired"
	EventTypeCredentialRotated  SecurityEventType = "credential.rotated"

	// Data access events
	EventTypeDataRead   SecurityEventType = "data.read"
	EventTypeDataWrite  SecurityEventType = "data.write"
	EventTypeDataDelete SecurityEventType = "data.delete"
	EventTypeDataExport SecurityEventType = "data.export"
	EventTypeDataQuery  SecurityEventType = "data.query"

	// System security events
	EventTypeSecurityAlert       SecurityEventType = "system.security.alert"
	EventTypeSecurityBreach      SecurityEventType = "system.security.breach"
	EventTypeAnomalyDetected     SecurityEventType = "system.anomaly.detected"
	EventTypeComplianceViolation SecurityEventType = "system.compliance.violation"
	EventTypeSystemCompromised   SecurityEventType = "system.compromised"

	// Network security events
	EventTypeSuspiciousTraffic SecurityEventType = "network.suspicious.traffic"
	EventTypePortScan          SecurityEventType = "network.port.scan"
	EventTypeDDoSAttempt       SecurityEventType = "network.ddos.attempt"
	EventTypeIPBlacklisted     SecurityEventType = "network.ip.blacklisted"
)

// SecuritySeverity represents the severity level of a security event
type SecuritySeverity string

const (
	SeverityInfo     SecuritySeverity = "info"
	SeverityLow      SecuritySeverity = "low"
	SeverityMedium   SecuritySeverity = "medium"
	SeverityHigh     SecuritySeverity = "high"
	SeverityCritical SecuritySeverity = "critical"
)

// SecurityEventResult represents the outcome of a security event
type SecurityEventResult string

const (
	ResultSuccess SecurityEventResult = "success"
	ResultFailure SecurityEventResult = "failure"
	ResultBlocked SecurityEventResult = "blocked"
	ResultAllowed SecurityEventResult = "allowed"
	ResultWarning SecurityEventResult = "warning"
	ResultError   SecurityEventResult = "error"
)

// ComplianceFramework represents different compliance frameworks
type ComplianceFramework string

const (
	ComplianceSOC2     ComplianceFramework = "soc2"
	ComplianceHIPAA    ComplianceFramework = "hipaa"
	CompliancePCI      ComplianceFramework = "pci"
	ComplianceGDPR     ComplianceFramework = "gdpr"
	ComplianceCCPA     ComplianceFramework = "ccpa"
	ComplianceSOX      ComplianceFramework = "sox"
	ComplianceNIST     ComplianceFramework = "nist"
	ComplianceISO27001 ComplianceFramework = "iso27001"
)

// SecurityAlert represents a security alert that requires attention
type SecurityAlert struct {
	ID         string                 `json:"id"`
	EventID    string                 `json:"event_id"`
	Title      string                 `json:"title"`
	Message    string                 `json:"message"`
	Severity   SecuritySeverity       `json:"severity"`
	Status     AlertStatus            `json:"status"`
	CreatedAt  time.Time              `json:"created_at"`
	ResolvedAt *time.Time             `json:"resolved_at,omitempty"`
	Assignee   string                 `json:"assignee,omitempty"`
	Tags       []string               `json:"tags,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
}

// AlertStatus represents the status of a security alert
type AlertStatus string

const (
	AlertStatusOpen         AlertStatus = "open"
	AlertStatusAcknowledged AlertStatus = "acknowledged"
	AlertStatusResolved     AlertStatus = "resolved"
	AlertStatusClosed       AlertStatus = "closed"
)

// SecurityPolicy represents a security policy configuration
type SecurityPolicy struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Enabled     bool                   `json:"enabled"`
	Rules       []SecurityRule         `json:"rules"`
	Actions     []SecurityAction       `json:"actions"`
	CreatedAt   time.Time              `json:"created_at"`
	UpdatedAt   time.Time              `json:"updated_at"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

// SecurityRule represents a rule within a security policy
type SecurityRule struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Conditions  []RuleCondition  `json:"conditions"`
	Enabled     bool             `json:"enabled"`
	Severity    SecuritySeverity `json:"severity"`
}

// RuleCondition represents a condition in a security rule
type RuleCondition struct {
	Field    string      `json:"field"`
	Operator string      `json:"operator"`
	Value    interface{} `json:"value"`
}

// SecurityAction represents an action to take when a security rule is triggered
type SecurityAction struct {
	Type       string                 `json:"type"`
	Parameters map[string]interface{} `json:"parameters,omitempty"`
}

// SecurityMetrics represents security-related metrics
type SecurityMetrics struct {
	TotalEvents          int64                `json:"total_events"`
	EventsByType         map[string]int64     `json:"events_by_type"`
	EventsBySeverity     map[string]int64     `json:"events_by_severity"`
	ActiveAlerts         int64                `json:"active_alerts"`
	ResolvedAlerts       int64                `json:"resolved_alerts"`
	FailedLogins         int64                `json:"failed_logins"`
	SuccessfulLogins     int64                `json:"successful_logins"`
	BlockedIPs           []string             `json:"blocked_ips"`
	SuspiciousActivities []SuspiciousActivity `json:"suspicious_activities"`
	TimeRange            string               `json:"time_range"`
}

// SuspiciousActivity represents a suspicious activity pattern
type SuspiciousActivity struct {
	Type          string    `json:"type"`
	Description   string    `json:"description"`
	Severity      string    `json:"severity"`
	FirstSeen     time.Time `json:"first_seen"`
	LastSeen      time.Time `json:"last_seen"`
	Count         int64     `json:"count"`
	AffectedUsers []string  `json:"affected_users,omitempty"`
	AffectedIPs   []string  `json:"affected_ips,omitempty"`
}

// ComplianceReport represents a compliance report for different frameworks
type ComplianceReport struct {
	Framework       ComplianceFramework `json:"framework"`
	Period          string              `json:"period"`
	GeneratedAt     time.Time           `json:"generated_at"`
	Status          ComplianceStatus    `json:"status"`
	Score           int                 `json:"score"` // 0-100
	Controls        []ControlStatus     `json:"controls"`
	Findings        []ComplianceFinding `json:"findings"`
	Recommendations []string            `json:"recommendations"`
}

// ComplianceStatus represents the overall compliance status
type ComplianceStatus string

const (
	StatusCompliant    ComplianceStatus = "compliant"
	StatusNonCompliant ComplianceStatus = "non_compliant"
	StatusPartial      ComplianceStatus = "partial"
	StatusUnknown      ComplianceStatus = "unknown"
)

// ControlStatus represents the status of a specific control
type ControlStatus struct {
	ControlID   string           `json:"control_id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Status      ComplianceStatus `json:"status"`
	Score       int              `json:"score"`
	Evidence    []string         `json:"evidence,omitempty"`
	Issues      []string         `json:"issues,omitempty"`
}

// ComplianceFinding represents a finding in a compliance assessment
type ComplianceFinding struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Severity    string   `json:"severity"`
	Status      string   `json:"status"`
	ControlID   string   `json:"control_id,omitempty"`
	Evidence    []string `json:"evidence,omitempty"`
	Remediation string   `json:"remediation,omitempty"`
}

// SecurityMonitor is the main interface for security monitoring
type SecurityMonitor interface {
	LogEvent(ctx context.Context, event *SecurityEvent) error
	GetEvents(ctx context.Context, filter EventFilter) ([]SecurityEvent, error)
	CreateAlert(ctx context.Context, alert *SecurityAlert) error
	GetAlerts(ctx context.Context, filter AlertFilter) ([]SecurityAlert, error)
	UpdateAlertStatus(ctx context.Context, alertID string, status AlertStatus) error
	GetMetrics(ctx context.Context, timeRange string) (*SecurityMetrics, error)
	GetComplianceReport(ctx context.Context, framework ComplianceFramework, period string) (*ComplianceReport, error)
}

// EventFilter defines filters for querying security events
type EventFilter struct {
	EventTypes []SecurityEventType `json:"event_types,omitempty"`
	Severities []SecuritySeverity  `json:"severities,omitempty"`
	UserID     string              `json:"user_id,omitempty"`
	StartTime  *time.Time          `json:"start_time,omitempty"`
	EndTime    *time.Time          `json:"end_time,omitempty"`
	IPAddress  string              `json:"ip_address,omitempty"`
	Resource   string              `json:"resource,omitempty"`
	Limit      int                 `json:"limit,omitempty"`
	Offset     int                 `json:"offset,omitempty"`
}

// AlertFilter defines filters for querying security alerts
type AlertFilter struct {
	Severities []SecuritySeverity `json:"severities,omitempty"`
	Statuses   []AlertStatus      `json:"statuses,omitempty"`
	Assignee   string             `json:"assignee,omitempty"`
	StartTime  *time.Time         `json:"start_time,omitempty"`
	EndTime    *time.Time         `json:"end_time,omitempty"`
	Tags       []string           `json:"tags,omitempty"`
	Limit      int                `json:"limit,omitempty"`
	Offset     int                `json:"offset,omitempty"`
}

// SecurityConfig holds configuration for the security monitoring system
type SecurityConfig struct {
	Enabled                 bool                  `yaml:"enabled"`
	EventRetentionPeriod    time.Duration         `yaml:"event_retention_period"`
	AlertRetentionPeriod    time.Duration         `yaml:"alert_retention_period"`
	EnableRealTimeAlerts    bool                  `yaml:"enable_real_time_alerts"`
	AlertEndpoints          []string              `yaml:"alert_endpoints"`
	EnableAnomalyDetection  bool                  `yaml:"enable_anomaly_detection"`
	AnomalyThreshold        float64               `yaml:"anomaly_threshold"`
	EnableComplianceReports bool                  `yaml:"enable_compliance_reports"`
	ComplianceFrameworks    []ComplianceFramework `yaml:"compliance_frameworks"`
	EnableIPBlacklisting    bool                  `yaml:"enable_ip_blacklisting"`
	MaxFailedLoginAttempts  int                   `yaml:"max_failed_login_attempts"`
	LockoutDuration         time.Duration         `yaml:"lockout_duration"`
	EnableGeoBlocking       bool                  `yaml:"enable_geo_blocking"`
	AllowedCountries        []string              `yaml:"allowed_countries"`
	EnableRateLimiting      bool                  `yaml:"enable_rate_limiting"`
	RateLimitRequests       int                   `yaml:"rate_limit_requests"`
	RateLimitWindow         time.Duration         `yaml:"rate_limit_window"`
}
