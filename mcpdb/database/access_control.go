package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// AccessControlManager manages user permissions and access control
// Implements industry standards including NIST 800-63, OWASP guidelines, and RBAC principles
type AccessControlManager struct {
	users       map[string]*User
	roles       map[string]*Role
	sessions    map[string]*Session
	policies    map[string]*AccessPolicy
	auditLogger *AuditLogger
	mu          sync.RWMutex
	config      *AccessControlConfig
}

// AccessControlConfig holds configuration for access control system
type AccessControlConfig struct {
	// Security settings following NIST guidelines
	PasswordMinLength       int           `yaml:"password_min_length"`        // NIST 800-63B: minimum 8 characters
	PasswordMaxLength       int           `yaml:"password_max_length"`        // NIST 800-63B: maximum 64 characters  
	SessionTimeout          time.Duration `yaml:"session_timeout"`            // Session inactivity timeout
	SessionAbsoluteTimeout  time.Duration `yaml:"session_absolute_timeout"`   // Maximum session duration
	MaxLoginAttempts        int           `yaml:"max_login_attempts"`         // Account lockout threshold
	AccountLockoutDuration  time.Duration `yaml:"account_lockout_duration"`   // Lockout duration
	RequireMFA              bool          `yaml:"require_mfa"`                // Multi-factor authentication
	AuditLogRetention       time.Duration `yaml:"audit_log_retention"`        // Audit log retention period
	
	// Compliance settings
	EnableGDPRCompliance    bool          `yaml:"enable_gdpr_compliance"`     // GDPR compliance features
	EnableHIPAACompliance   bool          `yaml:"enable_hipaa_compliance"`    // HIPAA compliance features
	EnableSOX404Compliance  bool          `yaml:"enable_sox404_compliance"`   // SOX 404 compliance features
	DataClassificationLevel string        `yaml:"data_classification_level"`  // public, internal, confidential, restricted
}

// User represents a system user with authentication and authorization info
type User struct {
	ID                string              `json:"id"`
	Username          string              `json:"username"`
	Email             string              `json:"email,omitempty"`
	PasswordHash      string              `json:"-"` // Never serialize password hash
	Roles             []string            `json:"roles"`
	Permissions       []string            `json:"permissions"` // Direct permissions
	Status            UserStatus          `json:"status"`
	CreatedAt         time.Time           `json:"created_at"`
	LastLogin         *time.Time          `json:"last_login,omitempty"`
	FailedAttempts    int                 `json:"-"`
	LockedUntil       *time.Time          `json:"-"`
	MFAEnabled        bool                `json:"mfa_enabled"`
	MFASecret         string              `json:"-"` // TOTP secret
	Attributes        map[string]string   `json:"attributes,omitempty"`
	DataAccess        *DataAccessProfile  `json:"data_access,omitempty"`
}

// UserStatus represents the status of a user account
type UserStatus string

const (
	UserStatusActive    UserStatus = "active"
	UserStatusInactive  UserStatus = "inactive"
	UserStatusLocked    UserStatus = "locked"
	UserStatusSuspended UserStatus = "suspended"
	UserStatusExpired   UserStatus = "expired"
)

// Role represents a role in the RBAC system
// Follows RBAC0 (Core RBAC) and RBAC1 (Hierarchical RBAC) standards
type Role struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Permissions []string          `json:"permissions"`
	Inherits    []string          `json:"inherits"`    // Parent roles for hierarchy
	Attributes  map[string]string `json:"attributes,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	IsSystem    bool              `json:"is_system"`   // System roles cannot be deleted
}

// Session represents an active user session
type Session struct {
	ID               string            `json:"id"`
	UserID           string            `json:"user_id"`
	CreatedAt        time.Time         `json:"created_at"`
	LastActivity     time.Time         `json:"last_activity"`
	ExpiresAt        time.Time         `json:"expires_at"`
	IPAddress        string            `json:"ip_address"`
	UserAgent        string            `json:"user_agent"`
	Permissions      []string          `json:"permissions"` // Resolved permissions for this session
	Attributes       map[string]string `json:"attributes,omitempty"`
	IsAuthenticated  bool              `json:"is_authenticated"`
	MFAVerified      bool              `json:"mfa_verified"`
}

// AccessPolicy defines access control policies
// Implements Attribute-Based Access Control (ABAC) principles
type AccessPolicy struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Effect      PolicyEffect           `json:"effect"`      // ALLOW or DENY
	Subjects    []PolicySubject        `json:"subjects"`    // Who (users, roles)
	Resources   []PolicyResource       `json:"resources"`   // What (databases, tables)
	Actions     []PolicyAction         `json:"actions"`     // How (read, write, execute)
	Conditions  []PolicyCondition      `json:"conditions"`  // When/Where (time, location)
	Priority    int                    `json:"priority"`    // Policy precedence
	CreatedAt   time.Time              `json:"created_at"`
	IsActive    bool                   `json:"is_active"`
}

// PolicyEffect represents the effect of a policy
type PolicyEffect string

const (
	PolicyEffectAllow PolicyEffect = "ALLOW"
	PolicyEffectDeny  PolicyEffect = "DENY"
)

// PolicySubject represents who the policy applies to
type PolicySubject struct {
	Type       string            `json:"type"`        // user, role, group
	Identifier string            `json:"identifier"`  // specific ID or pattern
	Attributes map[string]string `json:"attributes,omitempty"`
}

// PolicyResource represents what the policy applies to
type PolicyResource struct {
	Type       string            `json:"type"`        // database, table, column, query
	Identifier string            `json:"identifier"`  // specific name or pattern
	Attributes map[string]string `json:"attributes,omitempty"`
}

// PolicyAction represents what actions are allowed/denied
type PolicyAction struct {
	Type       string            `json:"type"`        // read, write, execute, admin
	Scope      string            `json:"scope"`       // full, limited, conditional
	Attributes map[string]string `json:"attributes,omitempty"`
}

// PolicyCondition represents when/where the policy applies
type PolicyCondition struct {
	Type       string            `json:"type"`        // time, location, network, device
	Operator   string            `json:"operator"`    // eq, ne, in, not_in, range
	Values     []string          `json:"values"`      // condition values
	Attributes map[string]string `json:"attributes,omitempty"`
}

// DataAccessProfile defines data access controls for compliance
type DataAccessProfile struct {
	DataClassification   string            `json:"data_classification"`    // public, internal, confidential, restricted
	AccessLevel         string            `json:"access_level"`           // read_only, read_write, admin
	DataRetention       *time.Duration    `json:"data_retention,omitempty"`
	PurposeOfUse        []string          `json:"purpose_of_use"`         // GDPR/HIPAA purpose limitation
	DataMinimization    bool              `json:"data_minimization"`      // GDPR data minimization principle
	ConsentRequired     bool              `json:"consent_required"`       // GDPR consent requirement
	RightToErasure      bool              `json:"right_to_erasure"`       // GDPR right to be forgotten
	AuditTrail          bool              `json:"audit_trail"`            // Full audit trail required
	Attributes          map[string]string `json:"attributes,omitempty"`
}

// DefaultAccessControlConfig returns a secure default configuration
func DefaultAccessControlConfig() *AccessControlConfig {
	return &AccessControlConfig{
		// NIST 800-63B compliant password requirements
		PasswordMinLength:       8,   // NIST minimum
		PasswordMaxLength:       128, // Increased from NIST 64 for better security
		SessionTimeout:          30 * time.Minute, // Inactivity timeout
		SessionAbsoluteTimeout:  8 * time.Hour,    // Maximum session duration
		MaxLoginAttempts:        5,                // OWASP recommended
		AccountLockoutDuration:  15 * time.Minute, // Progressive lockout
		RequireMFA:              true,             // Enhanced security
		AuditLogRetention:       90 * 24 * time.Hour, // 90 days retention
		
		// Compliance defaults
		EnableGDPRCompliance:    true,
		EnableHIPAACompliance:   false,
		EnableSOX404Compliance:  false,
		DataClassificationLevel: "internal",
	}
}

// NewAccessControlManager creates a new access control manager
func NewAccessControlManager(config *AccessControlConfig) *AccessControlManager {
	if config == nil {
		config = DefaultAccessControlConfig()
	}

	acm := &AccessControlManager{
		users:       make(map[string]*User),
		roles:       make(map[string]*Role),
		sessions:    make(map[string]*Session),
		policies:    make(map[string]*AccessPolicy),
		auditLogger: NewAuditLogger(config.AuditLogRetention),
		config:      config,
	}

	// Initialize built-in system roles
	acm.initializeSystemRoles()

	return acm
}

// initializeSystemRoles creates built-in system roles following industry standards
func (acm *AccessControlManager) initializeSystemRoles() {
	systemRoles := []*Role{
		{
			ID:          "admin",
			Name:        "Administrator",
			Description: "Full system administration privileges",
			Permissions: []string{"*:*:*"}, // All permissions
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "dba",
			Name:        "Database Administrator", 
			Description: "Database administration privileges",
			Permissions: []string{
				"database:*:admin",
				"database:*:read",
				"database:*:write",
				"database:*:execute",
				"schema:*:admin",
			},
			IsSystem:  true,
			CreatedAt: time.Now(),
		},
		{
			ID:          "developer",
			Name:        "Developer",
			Description: "Development and testing privileges",
			Permissions: []string{
				"database:dev:*",
				"database:test:*",
				"database:staging:read",
				"query:*:execute",
			},
			IsSystem:  true,
			CreatedAt: time.Now(),
		},
		{
			ID:          "analyst",
			Name:        "Data Analyst",
			Description: "Read-only access for data analysis",
			Permissions: []string{
				"database:*:read",
				"query:select:execute",
				"export:data:execute",
			},
			IsSystem:  true,
			CreatedAt: time.Now(),
		},
		{
			ID:          "auditor",
			Name:        "Auditor",
			Description: "Audit and compliance access",
			Permissions: []string{
				"audit:*:read",
				"database:*:read",
				"logs:*:read",
				"compliance:*:read",
			},
			IsSystem:  true,
			CreatedAt: time.Now(),
		},
		{
			ID:          "viewer",
			Name:        "Viewer",
			Description: "Minimal read-only access",
			Permissions: []string{
				"database:public:read",
				"query:select:execute",
			},
			IsSystem:  true,
			CreatedAt: time.Now(),
		},
	}

	for _, role := range systemRoles {
		acm.roles[role.ID] = role
	}

	// Log system initialization
	acm.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventSystemInit,
		Timestamp:   time.Now(),
		Description: "Access control system initialized with built-in roles",
		Details: map[string]interface{}{
			"roles_created": len(systemRoles),
			"system_roles":  systemRoles,
		},
	})
}

// CreateUser creates a new user with secure defaults
func (acm *AccessControlManager) CreateUser(ctx context.Context, req *CreateUserRequest) (*User, error) {
	acm.mu.Lock()
	defer acm.mu.Unlock()

	// Validate request
	if err := acm.validateCreateUserRequest(req); err != nil {
		acm.auditLogger.LogEvent(AuditEvent{
			Type:        AuditEventUserCreationFailed,
			Timestamp:   time.Now(),
			UserID:      req.Username,
			Description: "User creation failed - validation error",
			Details:     map[string]interface{}{"error": err.Error(), "request": req},
		})
		return nil, fmt.Errorf("user creation validation failed: %w", err)
	}

	// Check if user already exists
	if acm.userExists(req.Username) {
		return nil, fmt.Errorf("user already exists: %s", req.Username)
	}

	// Hash password using bcrypt (OWASP recommended)
	passwordHash, err := acm.hashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	// Generate user ID
	userID, err := acm.generateSecureID()
	if err != nil {
		return nil, fmt.Errorf("failed to generate user ID: %w", err)
	}

	// Create user
	user := &User{
		ID:           userID,
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: passwordHash,
		Roles:        req.Roles,
		Status:       UserStatusActive,
		CreatedAt:    time.Now(),
		MFAEnabled:   acm.config.RequireMFA,
		Attributes:   req.Attributes,
		DataAccess:   req.DataAccess,
	}

	// Generate MFA secret if required
	if acm.config.RequireMFA {
		user.MFASecret, err = acm.generateMFASecret()
		if err != nil {
			return nil, fmt.Errorf("failed to generate MFA secret: %w", err)
		}
	}

	// Store user
	acm.users[user.ID] = user

	// Log successful creation
	acm.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventUserCreated,
		Timestamp:   time.Now(),
		UserID:      user.ID,
		Username:    user.Username,
		Description: "User account created successfully",
		Details: map[string]interface{}{
			"roles":        user.Roles,
			"mfa_enabled":  user.MFAEnabled,
			"data_access":  user.DataAccess,
		},
	})

	return user, nil
}

// CreateUserRequest represents a request to create a new user
type CreateUserRequest struct {
	Username   string                 `json:"username"`
	Email      string                 `json:"email"`
	Password   string                 `json:"password"`
	Roles      []string               `json:"roles"`
	Attributes map[string]string      `json:"attributes,omitempty"`
	DataAccess *DataAccessProfile     `json:"data_access,omitempty"`
}

// validateCreateUserRequest validates a user creation request
func (acm *AccessControlManager) validateCreateUserRequest(req *CreateUserRequest) error {
	// Username validation
	if req.Username == "" {
		return fmt.Errorf("username is required")
	}
	if len(req.Username) < 3 || len(req.Username) > 64 {
		return fmt.Errorf("username must be between 3 and 64 characters")
	}

	// Password validation (NIST 800-63B guidelines)
	if err := acm.validatePassword(req.Password); err != nil {
		return fmt.Errorf("password validation failed: %w", err)
	}

	// Email validation (optional but if provided must be valid)
	if req.Email != "" && !acm.isValidEmail(req.Email) {
		return fmt.Errorf("invalid email format")
	}

	// Role validation
	for _, roleID := range req.Roles {
		if !acm.roleExists(roleID) {
			return fmt.Errorf("role does not exist: %s", roleID)
		}
	}

	return nil
}

// validatePassword validates password according to NIST 800-63B guidelines
func (acm *AccessControlManager) validatePassword(password string) error {
	if len(password) < acm.config.PasswordMinLength {
		return fmt.Errorf("password must be at least %d characters", acm.config.PasswordMinLength)
	}
	if len(password) > acm.config.PasswordMaxLength {
		return fmt.Errorf("password must not exceed %d characters", acm.config.PasswordMaxLength)
	}
	
	// NIST 800-63B: Check against common passwords (simplified check)
	commonPasswords := []string{"password", "123456", "password123", "admin", "qwerty"}
	lowerPassword := strings.ToLower(password)
	for _, common := range commonPasswords {
		if lowerPassword == common {
			return fmt.Errorf("password is too common")
		}
	}

	return nil
}

// hashPassword creates a secure hash of the password using bcrypt
func (acm *AccessControlManager) hashPassword(password string) (string, error) {
	// Use bcrypt with cost 12 (OWASP recommended minimum cost)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// generateSecureID generates a cryptographically secure random ID
func (acm *AccessControlManager) generateSecureID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// generateMFASecret generates a secret for TOTP MFA
func (acm *AccessControlManager) generateMFASecret() (string, error) {
	bytes := make([]byte, 20)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// Helper functions
func (acm *AccessControlManager) userExists(username string) bool {
	for _, user := range acm.users {
		if user.Username == username {
			return true
		}
	}
	return false
}

func (acm *AccessControlManager) roleExists(roleID string) bool {
	_, exists := acm.roles[roleID]
	return exists
}

func (acm *AccessControlManager) isValidEmail(email string) bool {
	// Simplified email validation
	return strings.Contains(email, "@") && strings.Contains(email, ".")
}

// GetUserByID retrieves a user by ID
func (acm *AccessControlManager) GetUserByID(userID string) (*User, error) {
	acm.mu.RLock()
	defer acm.mu.RUnlock()

	user, exists := acm.users[userID]
	if !exists {
		return nil, fmt.Errorf("user not found: %s", userID)
	}

	return user, nil
}

// GetUserByUsername retrieves a user by username
func (acm *AccessControlManager) GetUserByUsername(username string) (*User, error) {
	acm.mu.RLock()
	defer acm.mu.RUnlock()

	for _, user := range acm.users {
		if user.Username == username {
			return user, nil
		}
	}

	return nil, fmt.Errorf("user not found: %s", username)
}