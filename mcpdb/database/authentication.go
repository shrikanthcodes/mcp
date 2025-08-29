package database

import (
	"context"
	"fmt"
	"net"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// AuthenticationService handles user authentication and session management
// Implements security best practices and industry standards
type AuthenticationService struct {
	accessControl *AccessControlManager
	config        *AuthenticationConfig
}

// AuthenticationConfig configures authentication behavior
type AuthenticationConfig struct {
	EnableBruteForceProtection bool          `yaml:"enable_brute_force_protection"`
	EnableSessionIpValidation  bool          `yaml:"enable_session_ip_validation"`
	EnableDeviceFingerprinting bool          `yaml:"enable_device_fingerprinting"`
	SessionSecureOnly          bool          `yaml:"session_secure_only"`
	SessionSameSite            string        `yaml:"session_same_site"` // strict, lax, none
	AllowedNetworks            []string      `yaml:"allowed_networks"`  // CIDR notation
	BlockedNetworks            []string      `yaml:"blocked_networks"`  // CIDR notation
	PasswordRotationPeriod     time.Duration `yaml:"password_rotation_period"`
	MaxConcurrentSessions      int           `yaml:"max_concurrent_sessions"`
}

// AuthenticationRequest represents a login request
type AuthenticationRequest struct {
	Username       string            `json:"username"`
	Password       string            `json:"password"`
	MFACode        string            `json:"mfa_code,omitempty"`
	IPAddress      string            `json:"ip_address"`
	UserAgent      string            `json:"user_agent"`
	DeviceID       string            `json:"device_id,omitempty"`
	RememberDevice bool              `json:"remember_device"`
	Context        map[string]string `json:"context,omitempty"`
}

// AuthenticationResponse represents the result of an authentication attempt
type AuthenticationResponse struct {
	Success         bool              `json:"success"`
	SessionID       string            `json:"session_id,omitempty"`
	SessionToken    string            `json:"session_token,omitempty"`
	ExpiresAt       time.Time         `json:"expires_at,omitempty"`
	RequiresMFA     bool              `json:"requires_mfa"`
	MFASetupRequired bool             `json:"mfa_setup_required"`
	User            *User             `json:"user,omitempty"`
	Permissions     []string          `json:"permissions,omitempty"`
	Error           string            `json:"error,omitempty"`
	RetryAfter      *time.Duration    `json:"retry_after,omitempty"`
	Metadata        map[string]string `json:"metadata,omitempty"`
}

// SessionValidationRequest represents a session validation request
type SessionValidationRequest struct {
	SessionID     string `json:"session_id"`
	SessionToken  string `json:"session_token"`
	IPAddress     string `json:"ip_address"`
	UserAgent     string `json:"user_agent"`
	RequestedResource string `json:"requested_resource,omitempty"`
}

// SessionValidationResponse represents the result of session validation
type SessionValidationResponse struct {
	Valid       bool              `json:"valid"`
	User        *User             `json:"user,omitempty"`
	Session     *Session          `json:"session,omitempty"`
	Permissions []string          `json:"permissions,omitempty"`
	Error       string            `json:"error,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// NewAuthenticationService creates a new authentication service
func NewAuthenticationService(acm *AccessControlManager, config *AuthenticationConfig) *AuthenticationService {
	if config == nil {
		config = DefaultAuthenticationConfig()
	}

	return &AuthenticationService{
		accessControl: acm,
		config:        config,
	}
}

// DefaultAuthenticationConfig returns secure default authentication configuration
func DefaultAuthenticationConfig() *AuthenticationConfig {
	return &AuthenticationConfig{
		EnableBruteForceProtection: true,
		EnableSessionIpValidation:  true,
		EnableDeviceFingerprinting: false, // Optional feature
		SessionSecureOnly:          true,
		SessionSameSite:            "strict",
		AllowedNetworks:            []string{}, // Empty means allow all
		BlockedNetworks:            []string{}, // Empty means block none
		PasswordRotationPeriod:     90 * 24 * time.Hour, // 90 days
		MaxConcurrentSessions:      5,                    // Limit concurrent sessions
	}
}

// Authenticate authenticates a user and creates a session
func (auth *AuthenticationService) Authenticate(ctx context.Context, req *AuthenticationRequest) (*AuthenticationResponse, error) {
	// Input validation
	if err := auth.validateAuthenticationRequest(req); err != nil {
		auth.logFailedAuthentication(req.Username, req.IPAddress, "invalid request", err.Error())
		return &AuthenticationResponse{
			Success: false,
			Error:   "Invalid authentication request",
		}, nil
	}

	// Network access control
	if err := auth.validateNetworkAccess(req.IPAddress); err != nil {
		auth.logFailedAuthentication(req.Username, req.IPAddress, "network blocked", err.Error())
		return &AuthenticationResponse{
			Success: false,
			Error:   "Access denied from your network",
		}, nil
	}

	// Get user
	user, err := auth.accessControl.GetUserByUsername(req.Username)
	if err != nil {
		auth.logFailedAuthentication(req.Username, req.IPAddress, "user not found", err.Error())
		// Return generic error to prevent username enumeration
		return &AuthenticationResponse{
			Success: false,
			Error:   "Invalid credentials",
		}, nil
	}

	// Check account status
	if err := auth.validateAccountStatus(user); err != nil {
		auth.logFailedAuthentication(req.Username, req.IPAddress, "account locked/suspended", err.Error())
		
		response := &AuthenticationResponse{
			Success: false,
			Error:   err.Error(),
		}
		
		// Add retry after for locked accounts
		if user.LockedUntil != nil && user.LockedUntil.After(time.Now()) {
			retryAfter := time.Until(*user.LockedUntil)
			response.RetryAfter = &retryAfter
		}
		
		return response, nil
	}

	// Brute force protection
	if auth.config.EnableBruteForceProtection {
		if err := auth.checkBruteForceProtection(user); err != nil {
			auth.logFailedAuthentication(req.Username, req.IPAddress, "brute force protection", err.Error())
			return &AuthenticationResponse{
				Success: false,
				Error:   "Account temporarily locked due to failed login attempts",
			}, nil
		}
	}

	// Verify password
	if err := auth.verifyPassword(user.PasswordHash, req.Password); err != nil {
		auth.incrementFailedAttempts(user)
		auth.logFailedAuthentication(req.Username, req.IPAddress, "invalid password", "Password verification failed")
		return &AuthenticationResponse{
			Success: false,
			Error:   "Invalid credentials",
		}, nil
	}

	// Check if MFA is required
	if user.MFAEnabled && req.MFACode == "" {
		return &AuthenticationResponse{
			Success:     false,
			RequiresMFA: true,
			Error:       "Multi-factor authentication required",
		}, nil
	}

	// Verify MFA if provided
	if user.MFAEnabled && req.MFACode != "" {
		if err := auth.verifyMFACode(user, req.MFACode); err != nil {
			auth.incrementFailedAttempts(user)
			auth.logFailedAuthentication(req.Username, req.IPAddress, "invalid mfa", err.Error())
			return &AuthenticationResponse{
				Success: false,
				Error:   "Invalid multi-factor authentication code",
			}, nil
		}
	}

	// Check concurrent sessions
	if err := auth.enforceSessionLimits(user.ID); err != nil {
		auth.logFailedAuthentication(req.Username, req.IPAddress, "session limit", err.Error())
		return &AuthenticationResponse{
			Success: false,
			Error:   "Maximum number of concurrent sessions reached",
		}, nil
	}

	// Create session
	session, err := auth.createSession(user, req)
	if err != nil {
		auth.logFailedAuthentication(req.Username, req.IPAddress, "session creation failed", err.Error())
		return &AuthenticationResponse{
			Success: false,
			Error:   "Failed to create session",
		}, nil
	}

	// Reset failed attempts on successful login
	auth.resetFailedAttempts(user)

	// Update last login time
	now := time.Now()
	user.LastLogin = &now

	// Log successful authentication
	auth.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventUserLogin,
		Timestamp:   time.Now(),
		UserID:      user.ID,
		Username:    user.Username,
		IPAddress:   req.IPAddress,
		UserAgent:   req.UserAgent,
		Description: "User authenticated successfully",
		Details: map[string]interface{}{
			"session_id":   session.ID,
			"mfa_used":     user.MFAEnabled,
			"device_id":    req.DeviceID,
		},
	})

	// Resolve user permissions
	permissions, err := auth.resolveUserPermissions(user)
	if err != nil {
		// Log but don't fail - use basic permissions
		auth.accessControl.auditLogger.LogEvent(AuditEvent{
			Type:        AuditEventWarning,
			Timestamp:   time.Now(),
			UserID:      user.ID,
			Description: "Failed to resolve user permissions, using basic permissions",
			Details:     map[string]interface{}{"error": err.Error()},
		})
		permissions = []string{"basic:read"}
	}

	return &AuthenticationResponse{
		Success:      true,
		SessionID:    session.ID,
		SessionToken: session.ID, // Simplified - in production, use signed JWT
		ExpiresAt:    session.ExpiresAt,
		User:         user,
		Permissions:  permissions,
		Metadata: map[string]string{
			"login_time": session.CreatedAt.Format(time.RFC3339),
			"session_timeout": auth.accessControl.config.SessionTimeout.String(),
		},
	}, nil
}

// ValidateSession validates an existing session
func (auth *AuthenticationService) ValidateSession(ctx context.Context, req *SessionValidationRequest) (*SessionValidationResponse, error) {
	// Input validation
	if req.SessionID == "" {
		return &SessionValidationResponse{
			Valid: false,
			Error: "Session ID required",
		}, nil
	}

	// Get session
	auth.accessControl.mu.RLock()
	session, exists := auth.accessControl.sessions[req.SessionID]
	auth.accessControl.mu.RUnlock()

	if !exists {
		return &SessionValidationResponse{
			Valid: false,
			Error: "Invalid session",
		}, nil
	}

	// Check session expiration
	if time.Now().After(session.ExpiresAt) {
		// Remove expired session
		auth.removeSession(session.ID)
		return &SessionValidationResponse{
			Valid: false,
			Error: "Session expired",
		}, nil
	}

	// Check inactivity timeout
	inactivityLimit := session.LastActivity.Add(auth.accessControl.config.SessionTimeout)
	if time.Now().After(inactivityLimit) {
		auth.removeSession(session.ID)
		return &SessionValidationResponse{
			Valid: false,
			Error: "Session timed out due to inactivity",
		}, nil
	}

	// IP validation if enabled
	if auth.config.EnableSessionIpValidation && req.IPAddress != session.IPAddress {
		auth.accessControl.auditLogger.LogEvent(AuditEvent{
			Type:        AuditEventSecurityWarning,
			Timestamp:   time.Now(),
			UserID:      session.UserID,
			SessionID:   session.ID,
			IPAddress:   req.IPAddress,
			Description: "Session IP address mismatch detected",
			Details: map[string]interface{}{
				"original_ip": session.IPAddress,
				"current_ip":  req.IPAddress,
			},
		})
		
		// Invalidate session on IP mismatch for security
		auth.removeSession(session.ID)
		return &SessionValidationResponse{
			Valid: false,
			Error: "Session security validation failed",
		}, nil
	}

	// Get user
	user, err := auth.accessControl.GetUserByID(session.UserID)
	if err != nil {
		auth.removeSession(session.ID)
		return &SessionValidationResponse{
			Valid: false,
			Error: "User not found",
		}, nil
	}

	// Check user status
	if err := auth.validateAccountStatus(user); err != nil {
		auth.removeSession(session.ID)
		return &SessionValidationResponse{
			Valid: false,
			Error: "Account no longer active",
		}, nil
	}

	// Update session activity
	auth.updateSessionActivity(session)

	return &SessionValidationResponse{
		Valid:       true,
		User:        user,
		Session:     session,
		Permissions: session.Permissions,
		Metadata: map[string]string{
			"last_activity": session.LastActivity.Format(time.RFC3339),
			"expires_at":    session.ExpiresAt.Format(time.RFC3339),
		},
	}, nil
}

// Helper methods

func (auth *AuthenticationService) validateAuthenticationRequest(req *AuthenticationRequest) error {
	if req.Username == "" {
		return fmt.Errorf("username required")
	}
	if req.Password == "" {
		return fmt.Errorf("password required")
	}
	if req.IPAddress == "" {
		return fmt.Errorf("IP address required")
	}
	return nil
}

func (auth *AuthenticationService) validateNetworkAccess(ipAddress string) error {
	clientIP := net.ParseIP(ipAddress)
	if clientIP == nil {
		return fmt.Errorf("invalid IP address")
	}

	// Check blocked networks
	for _, cidr := range auth.config.BlockedNetworks {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			continue // Skip invalid CIDR
		}
		if network.Contains(clientIP) {
			return fmt.Errorf("access denied from blocked network")
		}
	}

	// Check allowed networks (if configured)
	if len(auth.config.AllowedNetworks) > 0 {
		allowed := false
		for _, cidr := range auth.config.AllowedNetworks {
			_, network, err := net.ParseCIDR(cidr)
			if err != nil {
				continue // Skip invalid CIDR
			}
			if network.Contains(clientIP) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("access denied - not in allowed networks")
		}
	}

	return nil
}

func (auth *AuthenticationService) validateAccountStatus(user *User) error {
	switch user.Status {
	case UserStatusActive:
		// Check if account is temporarily locked
		if user.LockedUntil != nil && user.LockedUntil.After(time.Now()) {
			return fmt.Errorf("account is temporarily locked")
		}
		return nil
	case UserStatusLocked:
		return fmt.Errorf("account is locked")
	case UserStatusSuspended:
		return fmt.Errorf("account is suspended")
	case UserStatusExpired:
		return fmt.Errorf("account has expired")
	case UserStatusInactive:
		return fmt.Errorf("account is inactive")
	default:
		return fmt.Errorf("invalid account status")
	}
}

func (auth *AuthenticationService) checkBruteForceProtection(user *User) error {
	maxAttempts := auth.accessControl.config.MaxLoginAttempts
	if user.FailedAttempts >= maxAttempts {
		// Lock account temporarily
		lockDuration := auth.accessControl.config.AccountLockoutDuration
		lockUntil := time.Now().Add(lockDuration)
		user.LockedUntil = &lockUntil
		
		return fmt.Errorf("account locked due to too many failed attempts")
	}
	return nil
}

func (auth *AuthenticationService) verifyPassword(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

func (auth *AuthenticationService) verifyMFACode(user *User, code string) error {
	// Simplified MFA verification - in production, use proper TOTP library
	if code == "" {
		return fmt.Errorf("MFA code required")
	}
	
	// For demonstration, accept a simple pattern
	if len(code) != 6 {
		return fmt.Errorf("invalid MFA code format")
	}
	
	// In production, verify against TOTP algorithm with user's secret
	return nil
}

func (auth *AuthenticationService) enforceSessionLimits(userID string) error {
	if auth.config.MaxConcurrentSessions <= 0 {
		return nil // No limit
	}

	count := 0
	auth.accessControl.mu.RLock()
	for _, session := range auth.accessControl.sessions {
		if session.UserID == userID && time.Now().Before(session.ExpiresAt) {
			count++
		}
	}
	auth.accessControl.mu.RUnlock()

	if count >= auth.config.MaxConcurrentSessions {
		return fmt.Errorf("maximum concurrent sessions exceeded")
	}

	return nil
}

func (auth *AuthenticationService) createSession(user *User, req *AuthenticationRequest) (*Session, error) {
	sessionID, err := auth.accessControl.generateSecureID()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	session := &Session{
		ID:              sessionID,
		UserID:          user.ID,
		CreatedAt:       now,
		LastActivity:    now,
		ExpiresAt:       now.Add(auth.accessControl.config.SessionAbsoluteTimeout),
		IPAddress:       req.IPAddress,
		UserAgent:       req.UserAgent,
		IsAuthenticated: true,
		MFAVerified:     user.MFAEnabled,
		Attributes:      make(map[string]string),
	}

	// Resolve permissions for session
	permissions, err := auth.resolveUserPermissions(user)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve permissions: %w", err)
	}
	session.Permissions = permissions

	// Store session
	auth.accessControl.mu.Lock()
	auth.accessControl.sessions[sessionID] = session
	auth.accessControl.mu.Unlock()

	return session, nil
}

func (auth *AuthenticationService) resolveUserPermissions(user *User) ([]string, error) {
	permissions := make(map[string]bool)

	// Add direct permissions
	for _, perm := range user.Permissions {
		permissions[perm] = true
	}

	// Add role-based permissions
	for _, roleID := range user.Roles {
		role, exists := auth.accessControl.roles[roleID]
		if !exists {
			continue
		}

		// Add role permissions
		for _, perm := range role.Permissions {
			permissions[perm] = true
		}

		// Handle role inheritance (recursive)
		inherited := auth.resolveInheritedPermissions(role, make(map[string]bool))
		for perm := range inherited {
			permissions[perm] = true
		}
	}

	// Convert to slice
	result := make([]string, 0, len(permissions))
	for perm := range permissions {
		result = append(result, perm)
	}

	return result, nil
}

func (auth *AuthenticationService) resolveInheritedPermissions(role *Role, visited map[string]bool) map[string]bool {
	permissions := make(map[string]bool)
	
	// Prevent infinite recursion
	if visited[role.ID] {
		return permissions
	}
	visited[role.ID] = true

	for _, inheritedRoleID := range role.Inherits {
		inheritedRole, exists := auth.accessControl.roles[inheritedRoleID]
		if !exists {
			continue
		}

		// Add inherited role permissions
		for _, perm := range inheritedRole.Permissions {
			permissions[perm] = true
		}

		// Recursively resolve inherited permissions
		nested := auth.resolveInheritedPermissions(inheritedRole, visited)
		for perm := range nested {
			permissions[perm] = true
		}
	}

	return permissions
}

func (auth *AuthenticationService) incrementFailedAttempts(user *User) {
	auth.accessControl.mu.Lock()
	user.FailedAttempts++
	auth.accessControl.mu.Unlock()
}

func (auth *AuthenticationService) resetFailedAttempts(user *User) {
	auth.accessControl.mu.Lock()
	user.FailedAttempts = 0
	user.LockedUntil = nil
	auth.accessControl.mu.Unlock()
}

func (auth *AuthenticationService) removeSession(sessionID string) {
	auth.accessControl.mu.Lock()
	delete(auth.accessControl.sessions, sessionID)
	auth.accessControl.mu.Unlock()
}

func (auth *AuthenticationService) updateSessionActivity(session *Session) {
	auth.accessControl.mu.Lock()
	session.LastActivity = time.Now()
	auth.accessControl.mu.Unlock()
}

func (auth *AuthenticationService) logFailedAuthentication(username, ipAddress, reason, details string) {
	auth.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventLoginFailed,
		Timestamp:   time.Now(),
		Username:    username,
		IPAddress:   ipAddress,
		Description: fmt.Sprintf("Authentication failed: %s", reason),
		Details: map[string]interface{}{
			"reason":  reason,
			"details": details,
		},
	})
}

// Logout terminates a session
func (auth *AuthenticationService) Logout(ctx context.Context, sessionID string) error {
	auth.accessControl.mu.Lock()
	session, exists := auth.accessControl.sessions[sessionID]
	if exists {
		delete(auth.accessControl.sessions, sessionID)
	}
	auth.accessControl.mu.Unlock()

	if exists {
		// Log logout
		auth.accessControl.auditLogger.LogEvent(AuditEvent{
			Type:        AuditEventUserLogout,
			Timestamp:   time.Now(),
			UserID:      session.UserID,
			SessionID:   sessionID,
			Description: "User logged out",
			Details: map[string]interface{}{
				"session_duration": time.Since(session.CreatedAt).String(),
			},
		})
	}

	return nil
}