package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	mathrand "math/rand"
	"strings"
	"sync"
	"time"
)

// TokenManager provides secure token management with theft protection
type TokenManager struct {
	config          *TokenConfig
	issuedTokens    map[string]*TokenMetadata
	revokedTokens   map[string]time.Time
	tokenStore      TokenStore
	securityService *SecurityService
	mu              sync.RWMutex
	cleanupTicker   *time.Ticker
	stopCleanup     chan bool
}

// TokenConfig configures token management behavior
type TokenConfig struct {
	// Token lifetime settings
	AccessTokenTTL  time.Duration `yaml:"access_token_ttl"`  // Default 15 minutes
	RefreshTokenTTL time.Duration `yaml:"refresh_token_ttl"` // Default 24 hours
	SessionTokenTTL time.Duration `yaml:"session_token_ttl"` // Default 8 hours

	// Security settings
	EnableTokenRotation  bool `yaml:"enable_token_rotation"`  // Rotate tokens on use
	EnableTheftDetection bool `yaml:"enable_theft_detection"` // Detect token theft
	EnableGeoBlocking    bool `yaml:"enable_geo_blocking"`    // Block by geographic location
	EnableDeviceTracking bool `yaml:"enable_device_tracking"` // Track device fingerprints

	// Token format
	TokenFormat   string `yaml:"token_format"`   // jwt, opaque
	SigningMethod string `yaml:"signing_method"` // HS256, RS256, ES256
	Issuer        string `yaml:"issuer"`         // Token issuer
	Audience      string `yaml:"audience"`       // Token audience

	// Rate limiting
	MaxTokensPerUser        int `yaml:"max_tokens_per_user"`         // Max active tokens per user
	MaxTokenRequestsPerHour int `yaml:"max_token_requests_per_hour"` // Rate limit token requests

	// Cleanup settings
	CleanupInterval      time.Duration `yaml:"cleanup_interval"`       // How often to clean expired tokens
	TokenRetentionPeriod time.Duration `yaml:"token_retention_period"` // How long to keep revoked tokens
}

// TokenStore interface for token persistence
type TokenStore interface {
	StoreToken(tokenID string, metadata *TokenMetadata) error
	RetrieveToken(tokenID string) (*TokenMetadata, error)
	RevokeToken(tokenID string, revokedAt time.Time) error
	ListUserTokens(userID string) ([]*TokenMetadata, error)
	CleanupExpiredTokens() error
}

// TokenMetadata contains metadata about issued tokens
type TokenMetadata struct {
	TokenID       string                 `json:"token_id"`
	UserID        string                 `json:"user_id"`
	SessionID     string                 `json:"session_id,omitempty"`
	TokenType     TokenType              `json:"token_type"`
	Scopes        []string               `json:"scopes"`
	IssuedAt      time.Time              `json:"issued_at"`
	ExpiresAt     time.Time              `json:"expires_at"`
	IPAddress     string                 `json:"ip_address,omitempty"`
	UserAgent     string                 `json:"user_agent,omitempty"`
	DeviceID      string                 `json:"device_id,omitempty"`
	Location      *TokenLocation         `json:"location,omitempty"`
	Fingerprint   string                 `json:"fingerprint,omitempty"`
	ParentTokenID string                 `json:"parent_token_id,omitempty"` // For token rotation
	IsActive      bool                   `json:"is_active"`
	LastUsedAt    *time.Time             `json:"last_used_at,omitempty"`
	UseCount      int                    `json:"use_count"`
	Attributes    map[string]interface{} `json:"attributes,omitempty"`
}

// TokenLocation represents geographic location of token issuance/use
type TokenLocation struct {
	Country   string  `json:"country,omitempty"`
	Region    string  `json:"region,omitempty"`
	City      string  `json:"city,omitempty"`
	Latitude  float64 `json:"latitude,omitempty"`
	Longitude float64 `json:"longitude,omitempty"`
	TimeZone  string  `json:"timezone,omitempty"`
}

// TokenType defines the type of token
type TokenType string

const (
	TokenTypeAccess   TokenType = "access"
	TokenTypeRefresh  TokenType = "refresh"
	TokenTypeSession  TokenType = "session"
	TokenTypeAPIToken TokenType = "api_token"
)

// TokenRequest represents a request to issue a token
type TokenRequest struct {
	UserID    string            `json:"user_id"`
	SessionID string            `json:"session_id,omitempty"`
	TokenType TokenType         `json:"token_type"`
	Scopes    []string          `json:"scopes"`
	IPAddress string            `json:"ip_address,omitempty"`
	UserAgent string            `json:"user_agent,omitempty"`
	DeviceID  string            `json:"device_id,omitempty"`
	Location  *TokenLocation    `json:"location,omitempty"`
	Context   map[string]string `json:"context,omitempty"`
}

// TokenResponse represents the response from token issuance
type TokenResponse struct {
	Token     string                 `json:"token"`
	TokenType TokenType              `json:"token_type"`
	ExpiresAt time.Time              `json:"expires_at"`
	Scopes    []string               `json:"scopes"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// TokenValidationRequest represents a token validation request
type TokenValidationRequest struct {
	Token     string         `json:"token"`
	TokenType TokenType      `json:"token_type,omitempty"`
	IPAddress string         `json:"ip_address,omitempty"`
	UserAgent string         `json:"user_agent,omitempty"`
	DeviceID  string         `json:"device_id,omitempty"`
	Location  *TokenLocation `json:"location,omitempty"`
	Resource  string         `json:"resource,omitempty"`
	Action    string         `json:"action,omitempty"`
}

// TokenValidationResponse represents the response from token validation
type TokenValidationResponse struct {
	Valid           bool     `json:"valid"`
	UserID          string   `json:"user_id,omitempty"`
	SessionID       string   `json:"session_id,omitempty"`
	Scopes          []string `json:"scopes,omitempty"`
	Error           string   `json:"error,omitempty"`
	RiskScore       float64  `json:"risk_score"`
	TheftIndicators []string `json:"theft_indicators,omitempty"`
	Suggestions     []string `json:"suggestions,omitempty"`
}

// TheftDetectionResult represents the result of token theft detection
type TheftDetectionResult struct {
	IsTheft    bool     `json:"is_theft"`
	RiskLevel  string   `json:"risk_level"`
	Indicators []string `json:"indicators"`
	Confidence float64  `json:"confidence"`
	Actions    []string `json:"actions"`
}

// NewTokenManager creates a new token manager
func NewTokenManager(config *TokenConfig, tokenStore TokenStore, securityService *SecurityService) *TokenManager {
	if config == nil {
		config = DefaultTokenConfig()
	}

	tm := &TokenManager{
		config:          config,
		issuedTokens:    make(map[string]*TokenMetadata),
		revokedTokens:   make(map[string]time.Time),
		tokenStore:      tokenStore,
		securityService: securityService,
		stopCleanup:     make(chan bool),
	}

	// Start cleanup routine
	tm.startCleanupRoutine()

	return tm
}

// DefaultTokenConfig returns default token configuration
func DefaultTokenConfig() *TokenConfig {
	return &TokenConfig{
		AccessTokenTTL:          15 * time.Minute,
		RefreshTokenTTL:         24 * time.Hour,
		SessionTokenTTL:         8 * time.Hour,
		EnableTokenRotation:     true,
		EnableTheftDetection:    true,
		EnableGeoBlocking:       false,
		EnableDeviceTracking:    true,
		TokenFormat:             "opaque",
		SigningMethod:           "HS256",
		Issuer:                  "mcpdb",
		Audience:                "mcp-clients",
		MaxTokensPerUser:        10,
		MaxTokenRequestsPerHour: 100,
		CleanupInterval:         30 * time.Minute,
		TokenRetentionPeriod:    24 * time.Hour,
	}
}

// IssueToken issues a new token with specified parameters
func (tm *TokenManager) IssueToken(ctx context.Context, req *TokenRequest) (*TokenResponse, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	// Validate request
	if err := tm.validateTokenRequest(req); err != nil {
		return nil, fmt.Errorf("invalid token request: %w", err)
	}

	// Check rate limits
	if err := tm.checkRateLimits(req.UserID); err != nil {
		return nil, fmt.Errorf("rate limit exceeded: %w", err)
	}

	// Check max tokens per user
	if err := tm.checkMaxTokensPerUser(req.UserID); err != nil {
		return nil, fmt.Errorf("maximum tokens exceeded: %w", err)
	}

	// Generate token ID and secret
	tokenID := tm.generateSecureToken()
	tokenSecret := tm.generateSecureToken()

	var tokenString string
	var expiresAt time.Time

	switch tm.config.TokenFormat {
	case "jwt":
		// JWT implementation would go here
		tokenString = tm.generateJWT(tokenID, req)
		expiresAt = tm.getTokenExpiration(req.TokenType)
	case "opaque":
		fallthrough
	default:
		// Opaque token format
		tokenString = tm.generateOpaqueToken(tokenID, tokenSecret)
		expiresAt = tm.getTokenExpiration(req.TokenType)
	}

	// Create token metadata
	metadata := &TokenMetadata{
		TokenID:     tokenID,
		UserID:      req.UserID,
		SessionID:   req.SessionID,
		TokenType:   req.TokenType,
		Scopes:      req.Scopes,
		IssuedAt:    time.Now(),
		ExpiresAt:   expiresAt,
		IPAddress:   req.IPAddress,
		UserAgent:   req.UserAgent,
		DeviceID:    req.DeviceID,
		Location:    req.Location,
		Fingerprint: tm.generateDeviceFingerprint(req),
		IsActive:    true,
		UseCount:    0,
		Attributes:  make(map[string]interface{}),
	}

	// Store token metadata
	if tm.tokenStore != nil {
		if err := tm.tokenStore.StoreToken(tokenID, metadata); err != nil {
			return nil, fmt.Errorf("failed to store token: %w", err)
		}
	}

	// Store in memory for fast access
	tm.issuedTokens[tokenID] = metadata

	// Log token issuance
	if tm.securityService != nil {
		tm.securityService.LogSecurityEvent(ctx, &SecurityEvent{
			Type:        EventTypeCredentialCreated,
			UserID:      req.UserID,
			SessionID:   req.SessionID,
			Resource:    fmt.Sprintf("token:%s", tokenID),
			Description: fmt.Sprintf("Token issued: %s", req.TokenType),
			Severity:    SeverityLow,
			Details: map[string]interface{}{
				"token_type": req.TokenType,
				"scopes":     req.Scopes,
				"expires_at": expiresAt,
			},
		})
	}

	return &TokenResponse{
		Token:     tokenString,
		TokenType: req.TokenType,
		ExpiresAt: expiresAt,
		Scopes:    req.Scopes,
		Metadata: map[string]interface{}{
			"token_id": tokenID,
		},
	}, nil
}

// ValidateToken validates a token and checks for theft
func (tm *TokenManager) ValidateToken(ctx context.Context, req *TokenValidationRequest) (*TokenValidationResponse, error) {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	// Parse token
	tokenID, err := tm.parseToken(req.Token)
	if err != nil {
		return &TokenValidationResponse{
			Valid: false,
			Error: "Invalid token format",
		}, nil
	}

	// Check if token is revoked
	if _, exists := tm.revokedTokens[tokenID]; exists {
		return &TokenValidationResponse{
			Valid:           false,
			Error:           "Token has been revoked",
			RiskScore:       1.0,
			TheftIndicators: []string{"Token revoked"},
			Suggestions:     []string{"Request a new token"},
		}, nil
	}

	// Retrieve token metadata
	var metadata *TokenMetadata
	if tm.tokenStore != nil {
		metadata, err = tm.tokenStore.RetrieveToken(tokenID)
		if err != nil {
			return &TokenValidationResponse{
				Valid: false,
				Error: "Token not found",
			}, nil
		}
	} else {
		var exists bool
		metadata, exists = tm.issuedTokens[tokenID]
		if !exists {
			return &TokenValidationResponse{
				Valid: false,
				Error: "Token not found",
			}, nil
		}
	}

	// Check if token is active
	if !metadata.IsActive {
		return &TokenValidationResponse{
			Valid:     false,
			Error:     "Token is not active",
			RiskScore: 0.8,
		}, nil
	}

	// Check expiration
	if time.Now().After(metadata.ExpiresAt) {
		return &TokenValidationResponse{
			Valid:     false,
			Error:     "Token has expired",
			RiskScore: 0.5,
		}, nil
	}

	// Perform theft detection
	theftResult := tm.detectTokenTheft(metadata, req)

	if theftResult.IsTheft {
		// Revoke token immediately
		tm.revokeToken(tokenID)

		// Log security event
		if tm.securityService != nil {
			tm.securityService.LogSecurityEvent(ctx, &SecurityEvent{
				Type:        EventTypeSecurityBreach,
				UserID:      metadata.UserID,
				SessionID:   metadata.SessionID,
				Resource:    fmt.Sprintf("token:%s", tokenID),
				Description: "Token theft detected",
				Severity:    SeverityCritical,
				Details: map[string]interface{}{
					"theft_indicators": theftResult.Indicators,
					"confidence":       theftResult.Confidence,
				},
			})
		}

		return &TokenValidationResponse{
			Valid:           false,
			Error:           "Token security violation detected",
			RiskScore:       1.0,
			TheftIndicators: theftResult.Indicators,
			Suggestions:     theftResult.Actions,
		}, nil
	}

	// Check scope authorization
	if !tm.hasRequiredScopes(metadata.Scopes, req.Resource, req.Action) {
		return &TokenValidationResponse{
			Valid:     false,
			Error:     "Insufficient scope permissions",
			RiskScore: 0.3,
		}, nil
	}

	// Update token usage
	tm.updateTokenUsage(metadata)

	// Log successful validation
	if tm.securityService != nil {
		tm.securityService.LogSecurityEvent(ctx, &SecurityEvent{
			Type:        EventTypeAccessGranted,
			UserID:      metadata.UserID,
			SessionID:   metadata.SessionID,
			Resource:    req.Resource,
			Action:      req.Action,
			Description: "Token validated successfully",
			Severity:    SeverityLow,
			Details: map[string]interface{}{
				"token_type": metadata.TokenType,
				"risk_score": theftResult.RiskLevel,
			},
		})
	}

	return &TokenValidationResponse{
		Valid:     true,
		UserID:    metadata.UserID,
		SessionID: metadata.SessionID,
		Scopes:    metadata.Scopes,
		RiskScore: tm.calculateRiskScore(theftResult),
	}, nil
}

// RevokeToken revokes a token
func (tm *TokenManager) RevokeToken(ctx context.Context, tokenID string, userID string) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	// Mark as revoked
	tm.revokedTokens[tokenID] = time.Now()

	// Update storage
	if tm.tokenStore != nil {
		if err := tm.tokenStore.RevokeToken(tokenID, time.Now()); err != nil {
			return fmt.Errorf("failed to revoke token in store: %w", err)
		}
	}

	// Remove from active tokens
	delete(tm.issuedTokens, tokenID)

	// Log revocation
	if tm.securityService != nil {
		tm.securityService.LogSecurityEvent(ctx, &SecurityEvent{
			Type:        EventTypeCredentialDeleted,
			UserID:      userID,
			Resource:    fmt.Sprintf("token:%s", tokenID),
			Description: "Token revoked",
			Severity:    SeverityMedium,
			Details: map[string]interface{}{
				"revocation_time": time.Now(),
			},
		})
	}

	return nil
}

// RotateToken rotates an existing token with a new one
func (tm *TokenManager) RotateToken(ctx context.Context, currentToken string, req *TokenRequest) (*TokenResponse, error) {
	// Validate current token
	validationReq := &TokenValidationRequest{
		Token:    currentToken,
		Resource: "token:rotate",
	}

	validationResp, err := tm.ValidateToken(ctx, validationReq)
	if err != nil || !validationResp.Valid {
		return nil, fmt.Errorf("invalid current token")
	}

	// Revoke current token
	tokenID, _ := tm.parseToken(currentToken)
	tm.revokeToken(tokenID)

	// Issue new token
	req.UserID = validationResp.UserID
	req.SessionID = validationResp.SessionID

	newToken, err := tm.IssueToken(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to issue new token: %w", err)
	}

	return newToken, nil
}

// Helper methods

func (tm *TokenManager) validateTokenRequest(req *TokenRequest) error {
	if req.UserID == "" {
		return fmt.Errorf("user ID is required")
	}

	if len(req.Scopes) == 0 {
		return fmt.Errorf("at least one scope is required")
	}

	return nil
}

func (tm *TokenManager) checkRateLimits(userID string) error {
	// This would implement rate limiting logic
	// For now, return nil (no rate limiting)
	return nil
}

func (tm *TokenManager) checkMaxTokensPerUser(userID string) error {
	var userTokens []*TokenMetadata

	if tm.tokenStore != nil {
		var err error
		userTokens, err = tm.tokenStore.ListUserTokens(userID)
		if err != nil {
			return err
		}
	} else {
		// Count from memory
		for _, metadata := range tm.issuedTokens {
			if metadata.UserID == userID && metadata.IsActive {
				userTokens = append(userTokens, metadata)
			}
		}
	}

	if len(userTokens) >= tm.config.MaxTokensPerUser {
		return fmt.Errorf("maximum tokens per user exceeded (%d)", tm.config.MaxTokensPerUser)
	}

	return nil
}

func (tm *TokenManager) generateSecureToken() string {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		// Fallback to timestamp-based token
		return fmt.Sprintf("%d-%d", time.Now().UnixNano(), mathrand.Int63())
	}
	return base64.URLEncoding.EncodeToString(bytes)
}

func (tm *TokenManager) generateOpaqueToken(tokenID, secret string) string {
	// Create a hash of the token ID and secret
	hash := sha256.New()
	hash.Write([]byte(tokenID + secret))
	return base64.URLEncoding.EncodeToString(hash.Sum(nil))
}

func (tm *TokenManager) generateJWT(tokenID string, req *TokenRequest) string {
	// JWT implementation would go here
	// For now, return opaque token
	return tm.generateOpaqueToken(tokenID, tm.generateSecureToken())
}

func (tm *TokenManager) parseToken(token string) (string, error) {
	// For opaque tokens, we can't parse them directly
	// In a real implementation, you'd validate JWTs or look up opaque tokens
	// For now, return the token as-is (assuming it's the token ID)
	return token, nil
}

func (tm *TokenManager) getTokenExpiration(tokenType TokenType) time.Time {
	now := time.Now()
	switch tokenType {
	case TokenTypeAccess:
		return now.Add(tm.config.AccessTokenTTL)
	case TokenTypeRefresh:
		return now.Add(tm.config.RefreshTokenTTL)
	case TokenTypeSession:
		return now.Add(tm.config.SessionTokenTTL)
	default:
		return now.Add(tm.config.AccessTokenTTL)
	}
}

func (tm *TokenManager) generateDeviceFingerprint(req *TokenRequest) string {
	fingerprint := req.IPAddress + req.UserAgent + req.DeviceID
	hash := sha256.New()
	hash.Write([]byte(fingerprint))
	return base64.URLEncoding.EncodeToString(hash.Sum(nil))
}

func (tm *TokenManager) detectTokenTheft(metadata *TokenMetadata, req *TokenValidationRequest) *TheftDetectionResult {
	result := &TheftDetectionResult{
		IsTheft:    false,
		RiskLevel:  "low",
		Indicators: []string{},
		Confidence: 0.0,
		Actions:    []string{},
	}

	if !tm.config.EnableTheftDetection {
		return result
	}

	// Check IP address change
	if metadata.IPAddress != "" && req.IPAddress != "" && metadata.IPAddress != req.IPAddress {
		result.Indicators = append(result.Indicators, "IP address mismatch")
		result.Confidence += 0.6
	}

	// Check user agent change
	if metadata.UserAgent != "" && req.UserAgent != "" && metadata.UserAgent != req.UserAgent {
		result.Indicators = append(result.Indicators, "User agent mismatch")
		result.Confidence += 0.4
	}

	// Check device fingerprint
	if metadata.Fingerprint != "" {
		currentFingerprint := tm.generateDeviceFingerprint(&TokenRequest{
			IPAddress: req.IPAddress,
			UserAgent: req.UserAgent,
			DeviceID:  req.DeviceID,
		})
		if metadata.Fingerprint != currentFingerprint {
			result.Indicators = append(result.Indicators, "Device fingerprint mismatch")
			result.Confidence += 0.7
		}
	}

	// Check geographic location change
	if tm.config.EnableGeoBlocking && metadata.Location != nil && req.Location != nil {
		if metadata.Location.Country != req.Location.Country {
			result.Indicators = append(result.Indicators, "Geographic location change")
			result.Confidence += 0.5
		}
	}

	// Check unusual usage patterns
	if metadata.UseCount > 100 {
		result.Indicators = append(result.Indicators, "Unusually high usage count")
		result.Confidence += 0.3
	}

	// Determine if theft is detected
	if result.Confidence >= 0.7 {
		result.IsTheft = true
		result.RiskLevel = "high"
		result.Actions = []string{"Revoke token", "Alert user", "Require re-authentication"}
	} else if result.Confidence >= 0.4 {
		result.RiskLevel = "medium"
		result.Actions = []string{"Log suspicious activity", "Send notification"}
	}

	return result
}

func (tm *TokenManager) hasRequiredScopes(tokenScopes []string, resource, action string) bool {
	requiredScope := fmt.Sprintf("%s:%s", resource, action)

	for _, scope := range tokenScopes {
		if scope == requiredScope || scope == "*" || scope == "*:*" {
			return true
		}
		// Check wildcard patterns
		if strings.HasSuffix(scope, ":*") {
			resourcePrefix := strings.TrimSuffix(scope, ":*")
			if strings.HasPrefix(requiredScope, resourcePrefix+":") {
				return true
			}
		}
	}

	return false
}

func (tm *TokenManager) updateTokenUsage(metadata *TokenMetadata) {
	now := time.Now()
	metadata.LastUsedAt = &now
	metadata.UseCount++

	// Rotate token if enabled and usage count is high
	if tm.config.EnableTokenRotation && metadata.UseCount > 10 {
		// Token rotation logic would go here
	}
}

func (tm *TokenManager) calculateRiskScore(theftResult *TheftDetectionResult) float64 {
	score := 0.0

	switch theftResult.RiskLevel {
	case "low":
		score = 0.2
	case "medium":
		score = 0.5
	case "high":
		score = 0.8
	case "critical":
		score = 1.0
	}

	return score
}

func (tm *TokenManager) revokeToken(tokenID string) {
	tm.revokedTokens[tokenID] = time.Now()
	delete(tm.issuedTokens, tokenID)
}

func (tm *TokenManager) startCleanupRoutine() {
	tm.cleanupTicker = time.NewTicker(tm.config.CleanupInterval)

	go func() {
		for {
			select {
			case <-tm.cleanupTicker.C:
				tm.cleanupExpiredTokens()
			case <-tm.stopCleanup:
				tm.cleanupTicker.Stop()
				return
			}
		}
	}()
}

func (tm *TokenManager) cleanupExpiredTokens() {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	now := time.Now()
	cutoffTime := now.Add(-tm.config.TokenRetentionPeriod)

	// Clean up revoked tokens
	for tokenID, revokedAt := range tm.revokedTokens {
		if revokedAt.Before(cutoffTime) {
			delete(tm.revokedTokens, tokenID)
		}
	}

	// Clean up expired tokens from storage
	if tm.tokenStore != nil {
		tm.tokenStore.CleanupExpiredTokens()
	}

	// Clean up expired tokens from memory
	for tokenID, metadata := range tm.issuedTokens {
		if metadata.ExpiresAt.Before(now) {
			delete(tm.issuedTokens, tokenID)
		}
	}
}

// Shutdown gracefully shuts down the token manager
func (tm *TokenManager) Shutdown() {
	if tm.stopCleanup != nil {
		tm.stopCleanup <- true
	}
}
