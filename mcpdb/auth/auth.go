package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"github.com/golang-jwt/jwt/v5"
)

// AuthConfig holds authentication configuration
type AuthConfig struct {
	JWTSecret           string        `yaml:"jwt_secret"`
	TokenExpiration     time.Duration `yaml:"token_expiration"`
	RefreshExpiration   time.Duration `yaml:"refresh_expiration"`
	PasswordMinLength   int           `yaml:"password_min_length"`
	RequireTwoFactor    bool          `yaml:"require_two_factor"`
	SessionCookieName   string        `yaml:"session_cookie_name"`
	CSRFTokenName       string        `yaml:"csrf_token_name"`
	MaxFailedAttempts   int           `yaml:"max_failed_attempts"`
	LockoutDuration     time.Duration `yaml:"lockout_duration"`
	OAuthProviders      []OAuthProvider `yaml:"oauth_providers"`
}

// DefaultAuthConfig returns a default authentication configuration
func DefaultAuthConfig() AuthConfig {
	return AuthConfig{
		JWTSecret:         generateRandomString(64),
		TokenExpiration:   24 * time.Hour,
		RefreshExpiration: 7 * 24 * time.Hour,
		PasswordMinLength: 8,
		RequireTwoFactor:  false,
		SessionCookieName: "mcpdb_session",
		CSRFTokenName:     "mcpdb_csrf",
		MaxFailedAttempts: 5,
		LockoutDuration:   15 * time.Minute,
		OAuthProviders:    []OAuthProvider{},
	}
}

// OAuthProvider represents an OAuth provider configuration
type OAuthProvider struct {
	Name         string   `yaml:"name"`
	ClientID     string   `yaml:"client_id"`
	ClientSecret string   `yaml:"client_secret"`
	AuthURL      string   `yaml:"auth_url"`
	TokenURL     string   `yaml:"token_url"`
	UserInfoURL  string   `yaml:"user_info_url"`
	Scopes       []string `yaml:"scopes"`
	RedirectURL  string   `yaml:"redirect_url"`
}

// User represents a user in the system
type User struct {
	ID                string            `json:"id"`
	Username          string            `json:"username"`
	Email             string            `json:"email"`
	HashedPassword    string            `json:"-"`
	FirstName         string            `json:"first_name"`
	LastName          string            `json:"last_name"`
	Role              UserRole          `json:"role"`
	IsActive          bool              `json:"is_active"`
	IsEmailVerified   bool              `json:"is_email_verified"`
	TwoFactorEnabled  bool              `json:"two_factor_enabled"`
	TwoFactorSecret   string            `json:"-"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
	LastLoginAt       *time.Time        `json:"last_login_at"`
	FailedAttempts    int               `json:"failed_attempts"`
	LockedUntil       *time.Time        `json:"locked_until,omitempty"`
	Permissions       []Permission      `json:"permissions"`
	Metadata          map[string]string `json:"metadata,omitempty"`
}

// UserRole defines user roles
type UserRole string

const (
	RoleAdmin     UserRole = "admin"
	RoleManager   UserRole = "manager"
	RoleUser      UserRole = "user"
	RoleReadonly  UserRole = "readonly"
)

// Permission defines user permissions
type Permission struct {
	Resource string   `json:"resource"`
	Actions  []string `json:"actions"`
}

// Session represents a user session
type Session struct {
	ID           string            `json:"id"`
	UserID       string            `json:"user_id"`
	Token        string            `json:"token"`
	RefreshToken string            `json:"refresh_token"`
	CreatedAt    time.Time         `json:"created_at"`
	ExpiresAt    time.Time         `json:"expires_at"`
	IsActive     bool              `json:"is_active"`
	IPAddress    string            `json:"ip_address"`
	UserAgent    string            `json:"user_agent"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// LoginRequest represents a login request
type LoginRequest struct {
	Username     string `json:"username"`
	Password     string `json:"password"`
	TwoFactorCode string `json:"two_factor_code,omitempty"`
	RememberMe   bool   `json:"remember_me"`
}

// LoginResponse represents a login response
type LoginResponse struct {
	Token        string    `json:"token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	User         *User     `json:"user"`
}

// RegisterRequest represents a registration request
type RegisterRequest struct {
	Username  string `json:"username"`
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// ChangePasswordRequest represents a password change request
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// ResetPasswordRequest represents a password reset request
type ResetPasswordRequest struct {
	Email string `json:"email"`
}

// Claims represents JWT claims
type Claims struct {
	UserID   string   `json:"user_id"`
	Username string   `json:"username"`
	Role     UserRole `json:"role"`
	jwt.RegisteredClaims
}

// AuthManager manages authentication and authorization
type AuthManager struct {
	config      AuthConfig
	userStore   UserStore
	sessionStore SessionStore
	tokenManager *TokenManager
}

// UserStore interface for user persistence
type UserStore interface {
	CreateUser(ctx context.Context, user *User) error
	GetUserByID(ctx context.Context, userID string) (*User, error)
	GetUserByUsername(ctx context.Context, username string) (*User, error)
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	UpdateUser(ctx context.Context, user *User) error
	DeleteUser(ctx context.Context, userID string) error
	ListUsers(ctx context.Context, filters UserFilters) ([]*User, error)
	IncrementFailedAttempts(ctx context.Context, userID string) error
	ResetFailedAttempts(ctx context.Context, userID string) error
	LockUser(ctx context.Context, userID string, until time.Time) error
}

// SessionStore interface for session persistence
type SessionStore interface {
	CreateSession(ctx context.Context, session *Session) error
	GetSession(ctx context.Context, sessionID string) (*Session, error)
	GetSessionByToken(ctx context.Context, token string) (*Session, error)
	UpdateSession(ctx context.Context, session *Session) error
	DeleteSession(ctx context.Context, sessionID string) error
	DeleteUserSessions(ctx context.Context, userID string) error
	CleanupExpiredSessions(ctx context.Context) error
}

// UserFilters defines filters for listing users
type UserFilters struct {
	Role     UserRole `json:"role,omitempty"`
	IsActive *bool    `json:"is_active,omitempty"`
	Limit    int      `json:"limit,omitempty"`
	Offset   int      `json:"offset,omitempty"`
}

// TokenManager manages JWT tokens
type TokenManager struct {
	secret []byte
	config AuthConfig
}

// NewTokenManager creates a new token manager
func NewTokenManager(config AuthConfig) *TokenManager {
	return &TokenManager{
		secret: []byte(config.JWTSecret),
		config: config,
	}
}

// GenerateToken generates a new JWT token for a user
func (tm *TokenManager) GenerateToken(user *User) (string, time.Time, error) {
	expirationTime := time.Now().Add(tm.config.TokenExpiration)
	
	claims := &Claims{
		UserID:   user.ID,
		Username: user.Username,
		Role:     user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    "mcpdb-cloud",
			Subject:   user.ID,
		},
	}
	
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(tm.secret)
	if err != nil {
		return "", time.Time{}, err
	}
	
	return tokenString, expirationTime, nil
}

// GenerateRefreshToken generates a refresh token
func (tm *TokenManager) GenerateRefreshToken() (string, time.Time, error) {
	expirationTime := time.Now().Add(tm.config.RefreshExpiration)
	
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", time.Time{}, err
	}
	
	token := base64.URLEncoding.EncodeToString(tokenBytes)
	return token, expirationTime, nil
}

// ValidateToken validates a JWT token and returns the claims
func (tm *TokenManager) ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return tm.secret, nil
	})
	
	if err != nil {
		return nil, err
	}
	
	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}
	
	return nil, errors.New("invalid token")
}

// NewAuthManager creates a new authentication manager
func NewAuthManager(config AuthConfig, userStore UserStore, sessionStore SessionStore) *AuthManager {
	return &AuthManager{
		config:       config,
		userStore:    userStore,
		sessionStore: sessionStore,
		tokenManager: NewTokenManager(config),
	}
}

// Register creates a new user account
func (am *AuthManager) Register(ctx context.Context, req RegisterRequest) (*User, error) {
	// Validate input
	if err := am.validateRegistration(req); err != nil {
		return nil, err
	}
	
	// Check if username or email already exists
	if existingUser, _ := am.userStore.GetUserByUsername(ctx, req.Username); existingUser != nil {
		return nil, errors.New("username already exists")
	}
	
	if existingUser, _ := am.userStore.GetUserByEmail(ctx, req.Email); existingUser != nil {
		return nil, errors.New("email already exists")
	}
	
	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}
	
	// Create user
	user := &User{
		ID:             generateRandomString(16),
		Username:       req.Username,
		Email:          req.Email,
		HashedPassword: string(hashedPassword),
		FirstName:      req.FirstName,
		LastName:       req.LastName,
		Role:           RoleUser, // Default role
		IsActive:       true,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
		Permissions:    getDefaultPermissions(RoleUser),
	}
	
	if err := am.userStore.CreateUser(ctx, user); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	
	// Remove sensitive data from response
	user.HashedPassword = ""
	return user, nil
}

// Login authenticates a user and creates a session
func (am *AuthManager) Login(ctx context.Context, req LoginRequest) (*LoginResponse, error) {
	// Get user by username or email
	user, err := am.getUserByUsernameOrEmail(ctx, req.Username)
	if err != nil {
		return nil, errors.New("invalid credentials")
	}
	
	// Check if user is locked
	if user.LockedUntil != nil && time.Now().Before(*user.LockedUntil) {
		return nil, errors.New("account is temporarily locked")
	}
	
	// Check if user is active
	if !user.IsActive {
		return nil, errors.New("account is disabled")
	}
	
	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(user.HashedPassword), []byte(req.Password)); err != nil {
		// Increment failed attempts
		am.userStore.IncrementFailedAttempts(ctx, user.ID)
		
		// Lock user if too many failed attempts
		if user.FailedAttempts+1 >= am.config.MaxFailedAttempts {
			lockUntil := time.Now().Add(am.config.LockoutDuration)
			am.userStore.LockUser(ctx, user.ID, lockUntil)
		}
		
		return nil, errors.New("invalid credentials")
	}
	
	// Check two-factor authentication if enabled
	if user.TwoFactorEnabled {
		if req.TwoFactorCode == "" {
			return nil, errors.New("two-factor authentication code required")
		}
		
		if !am.validateTwoFactorCode(user.TwoFactorSecret, req.TwoFactorCode) {
			return nil, errors.New("invalid two-factor authentication code")
		}
	}
	
	// Reset failed attempts on successful login
	am.userStore.ResetFailedAttempts(ctx, user.ID)
	
	// Update last login
	now := time.Now()
	user.LastLoginAt = &now
	user.UpdatedAt = now
	am.userStore.UpdateUser(ctx, user)
	
	// Generate tokens
	token, tokenExpires, err := am.tokenManager.GenerateToken(user)
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}
	
	refreshToken, refreshExpires, err := am.tokenManager.GenerateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}
	
	// Create session
	session := &Session{
		ID:           generateRandomString(32),
		UserID:       user.ID,
		Token:        token,
		RefreshToken: refreshToken,
		CreatedAt:    time.Now(),
		ExpiresAt:    refreshExpires,
		IsActive:     true,
		IPAddress:    getIPFromContext(ctx),
		UserAgent:    getUserAgentFromContext(ctx),
	}
	
	if err := am.sessionStore.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}
	
	// Remove sensitive data from response
	user.HashedPassword = ""
	user.TwoFactorSecret = ""
	
	return &LoginResponse{
		Token:        token,
		RefreshToken: refreshToken,
		ExpiresAt:    tokenExpires,
		User:         user,
	}, nil
}

// RefreshToken refreshes an access token using a refresh token
func (am *AuthManager) RefreshToken(ctx context.Context, refreshToken string) (*LoginResponse, error) {
	session, err := am.sessionStore.GetSessionByToken(ctx, refreshToken)
	if err != nil {
		return nil, errors.New("invalid refresh token")
	}
	
	if !session.IsActive || time.Now().After(session.ExpiresAt) {
		return nil, errors.New("refresh token expired")
	}
	
	user, err := am.userStore.GetUserByID(ctx, session.UserID)
	if err != nil {
		return nil, errors.New("user not found")
	}
	
	if !user.IsActive {
		return nil, errors.New("user account is disabled")
	}
	
	// Generate new tokens
	token, tokenExpires, err := am.tokenManager.GenerateToken(user)
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}
	
	newRefreshToken, refreshExpires, err := am.tokenManager.GenerateRefreshToken()
	if err != nil {
		return nil, fmt.Errorf("failed to generate refresh token: %w", err)
	}
	
	// Update session
	session.Token = token
	session.RefreshToken = newRefreshToken
	session.ExpiresAt = refreshExpires
	
	if err := am.sessionStore.UpdateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to update session: %w", err)
	}
	
	// Remove sensitive data from response
	user.HashedPassword = ""
	user.TwoFactorSecret = ""
	
	return &LoginResponse{
		Token:        token,
		RefreshToken: newRefreshToken,
		ExpiresAt:    tokenExpires,
		User:         user,
	}, nil
}

// Logout invalidates a user session
func (am *AuthManager) Logout(ctx context.Context, token string) error {
	session, err := am.sessionStore.GetSessionByToken(ctx, token)
	if err != nil {
		return nil // Already logged out or invalid token
	}
	
	return am.sessionStore.DeleteSession(ctx, session.ID)
}

// ValidateToken validates a JWT token and returns user information
func (am *AuthManager) ValidateToken(ctx context.Context, token string) (*User, error) {
	claims, err := am.tokenManager.ValidateToken(token)
	if err != nil {
		return nil, err
	}
	
	user, err := am.userStore.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, errors.New("user not found")
	}
	
	if !user.IsActive {
		return nil, errors.New("user account is disabled")
	}
	
	// Remove sensitive data
	user.HashedPassword = ""
	user.TwoFactorSecret = ""
	
	return user, nil
}

// ChangePassword changes a user's password
func (am *AuthManager) ChangePassword(ctx context.Context, userID string, req ChangePasswordRequest) error {
	user, err := am.userStore.GetUserByID(ctx, userID)
	if err != nil {
		return errors.New("user not found")
	}
	
	// Verify current password
	if err := bcrypt.CompareHashAndPassword([]byte(user.HashedPassword), []byte(req.CurrentPassword)); err != nil {
		return errors.New("current password is incorrect")
	}
	
	// Validate new password
	if err := am.validatePassword(req.NewPassword); err != nil {
		return err
	}
	
	// Hash new password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	
	// Update user
	user.HashedPassword = string(hashedPassword)
	user.UpdatedAt = time.Now()
	
	if err := am.userStore.UpdateUser(ctx, user); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	
	// Invalidate all user sessions to force re-login
	am.sessionStore.DeleteUserSessions(ctx, userID)
	
	return nil
}

// ResetPassword initiates a password reset process
func (am *AuthManager) ResetPassword(ctx context.Context, req ResetPasswordRequest) error {
	user, err := am.userStore.GetUserByEmail(ctx, req.Email)
	if err != nil {
		// Don't reveal if email exists
		return nil
	}
	
	// Generate reset token (in real implementation, would send via email)
	resetToken := generateRandomString(32)
	
	// Store reset token (would need a separate store for this)
	// For now, just log it
	fmt.Printf("Password reset token for %s: %s\n", user.Email, resetToken)
	
	return nil
}

// Helper methods

// validateRegistration validates registration request
func (am *AuthManager) validateRegistration(req RegisterRequest) error {
	if req.Username == "" {
		return errors.New("username is required")
	}
	
	if req.Email == "" {
		return errors.New("email is required")
	}
	
	if !isValidEmail(req.Email) {
		return errors.New("invalid email format")
	}
	
	return am.validatePassword(req.Password)
}

// validatePassword validates password strength
func (am *AuthManager) validatePassword(password string) error {
	if len(password) < am.config.PasswordMinLength {
		return fmt.Errorf("password must be at least %d characters long", am.config.PasswordMinLength)
	}
	
	// Add additional password strength checks here
	// (uppercase, lowercase, numbers, special characters)
	
	return nil
}

// getUserByUsernameOrEmail gets user by username or email
func (am *AuthManager) getUserByUsernameOrEmail(ctx context.Context, usernameOrEmail string) (*User, error) {
	if strings.Contains(usernameOrEmail, "@") {
		return am.userStore.GetUserByEmail(ctx, usernameOrEmail)
	}
	return am.userStore.GetUserByUsername(ctx, usernameOrEmail)
}

// validateTwoFactorCode validates a TOTP code
func (am *AuthManager) validateTwoFactorCode(secret, code string) bool {
	// In real implementation, would use a TOTP library
	// For now, just check if code is "123456" for demo purposes
	return code == "123456"
}

// getDefaultPermissions returns default permissions for a role
func getDefaultPermissions(role UserRole) []Permission {
	switch role {
	case RoleAdmin:
		return []Permission{
			{Resource: "*", Actions: []string{"*"}},
		}
	case RoleManager:
		return []Permission{
			{Resource: "providers", Actions: []string{"create", "read", "update", "delete"}},
			{Resource: "queries", Actions: []string{"create", "read", "update"}},
			{Resource: "users", Actions: []string{"read", "update"}},
		}
	case RoleUser:
		return []Permission{
			{Resource: "queries", Actions: []string{"create", "read"}},
			{Resource: "providers", Actions: []string{"read"}},
		}
	case RoleReadonly:
		return []Permission{
			{Resource: "*", Actions: []string{"read"}},
		}
	default:
		return []Permission{}
	}
}

// Utility functions

// generateRandomString generates a random string of specified length
func generateRandomString(length int) string {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return base64.URLEncoding.EncodeToString(bytes)[:length]
}

// isValidEmail validates email format (simplified)
func isValidEmail(email string) bool {
	return strings.Contains(email, "@") && strings.Contains(email, ".")
}

// Context helper functions (would extract from HTTP request context)
func getIPFromContext(ctx context.Context) string {
	// In real implementation, would extract from request context
	return "127.0.0.1"
}

func getUserAgentFromContext(ctx context.Context) string {
	// In real implementation, would extract from request context
	return "Unknown"
}

// AuthMiddleware creates HTTP middleware for authentication
func (am *AuthManager) AuthMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Extract token from Authorization header
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				http.Error(w, "Authorization header required", http.StatusUnauthorized)
				return
			}
			
			tokenString := strings.TrimPrefix(authHeader, "Bearer ")
			if tokenString == authHeader {
				http.Error(w, "Invalid authorization header format", http.StatusUnauthorized)
				return
			}
			
			// Validate token
			user, err := am.ValidateToken(r.Context(), tokenString)
			if err != nil {
				http.Error(w, "Invalid token", http.StatusUnauthorized)
				return
			}
			
			// Add user to request context
			ctx := context.WithValue(r.Context(), "user", user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole creates middleware that requires specific role
func (am *AuthManager) RequireRole(requiredRole UserRole) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := r.Context().Value("user").(*User)
			if !ok {
				http.Error(w, "User not found in context", http.StatusInternalServerError)
				return
			}
			
			if user.Role != requiredRole && user.Role != RoleAdmin {
				http.Error(w, "Insufficient permissions", http.StatusForbidden)
				return
			}
			
			next.ServeHTTP(w, r)
		})
	}
}

// HasPermission checks if user has permission for a resource/action
func (am *AuthManager) HasPermission(user *User, resource, action string) bool {
	// Admin has all permissions
	if user.Role == RoleAdmin {
		return true
	}
	
	for _, perm := range user.Permissions {
		if perm.Resource == "*" || perm.Resource == resource {
			for _, allowedAction := range perm.Actions {
				if allowedAction == "*" || allowedAction == action {
					return true
				}
			}
		}
	}
	
	return false
}

// SecureCompare performs a constant-time comparison of two strings
func SecureCompare(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}