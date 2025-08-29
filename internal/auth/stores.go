package auth

import (
	"context"
	"errors"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// MemoryUserStore implements UserStore using in-memory storage
type MemoryUserStore struct {
	users map[string]*User
	mu    sync.RWMutex
}

// NewMemoryUserStore creates a new memory-based user store
func NewMemoryUserStore() *MemoryUserStore {
	return &MemoryUserStore{
		users: make(map[string]*User),
	}
}

// CreateUser creates a new user
func (s *MemoryUserStore) CreateUser(ctx context.Context, user *User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if user already exists
	for _, existingUser := range s.users {
		if existingUser.Username == user.Username {
			return errors.New("username already exists")
		}
		if existingUser.Email == user.Email {
			return errors.New("email already exists")
		}
	}

	// Store user
	s.users[user.ID] = user
	return nil
}

// GetUserByID retrieves a user by ID
func (s *MemoryUserStore) GetUserByID(ctx context.Context, userID string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, exists := s.users[userID]
	if !exists {
		return nil, errors.New("user not found")
	}

	// Return a copy to prevent external modifications
	userCopy := *user
	return &userCopy, nil
}

// GetUserByUsername retrieves a user by username
func (s *MemoryUserStore) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, user := range s.users {
		if user.Username == username {
			// Return a copy to prevent external modifications
			userCopy := *user
			return &userCopy, nil
		}
	}

	return nil, errors.New("user not found")
}

// GetUserByEmail retrieves a user by email
func (s *MemoryUserStore) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, user := range s.users {
		if user.Email == email {
			// Return a copy to prevent external modifications
			userCopy := *user
			return &userCopy, nil
		}
	}

	return nil, errors.New("user not found")
}

// UpdateUser updates an existing user
func (s *MemoryUserStore) UpdateUser(ctx context.Context, user *User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.users[user.ID]; !exists {
		return errors.New("user not found")
	}

	// Update timestamp
	user.UpdatedAt = time.Now()

	// Store updated user
	s.users[user.ID] = user
	return nil
}

// DeleteUser deletes a user
func (s *MemoryUserStore) DeleteUser(ctx context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.users[userID]; !exists {
		return errors.New("user not found")
	}

	delete(s.users, userID)
	return nil
}

// ListUsers returns a list of users with optional filtering
func (s *MemoryUserStore) ListUsers(ctx context.Context, filters UserFilters) ([]*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var results []*User

	for _, user := range s.users {
		// Apply filters
		if filters.Role != "" && user.Role != filters.Role {
			continue
		}

		if filters.IsActive != nil && user.IsActive != *filters.IsActive {
			continue
		}

		// Create a copy to prevent external modifications
		userCopy := *user
		userCopy.HashedPassword = "" // Don't include sensitive data
		userCopy.TwoFactorSecret = ""

		results = append(results, &userCopy)
	}

	// Apply pagination
	start := filters.Offset
	if start >= len(results) {
		return []*User{}, nil
	}

	end := start + filters.Limit
	if filters.Limit == 0 || end > len(results) {
		end = len(results)
	}

	return results[start:end], nil
}

// IncrementFailedAttempts increments the failed login attempts for a user
func (s *MemoryUserStore) IncrementFailedAttempts(ctx context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[userID]
	if !exists {
		return errors.New("user not found")
	}

	user.FailedAttempts++
	user.UpdatedAt = time.Now()

	return nil
}

// ResetFailedAttempts resets the failed login attempts for a user
func (s *MemoryUserStore) ResetFailedAttempts(ctx context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[userID]
	if !exists {
		return errors.New("user not found")
	}

	user.FailedAttempts = 0
	user.LockedUntil = nil
	user.UpdatedAt = time.Now()

	return nil
}

// LockUser locks a user until the specified time
func (s *MemoryUserStore) LockUser(ctx context.Context, userID string, until time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[userID]
	if !exists {
		return errors.New("user not found")
	}

	user.LockedUntil = &until
	user.UpdatedAt = time.Now()

	return nil
}

// MemorySessionStore implements SessionStore using in-memory storage
type MemorySessionStore struct {
	sessions map[string]*Session
	mu       sync.RWMutex
}

// NewMemorySessionStore creates a new memory-based session store
func NewMemorySessionStore() *MemorySessionStore {
	return &MemorySessionStore{
		sessions: make(map[string]*Session),
	}
}

// CreateSession creates a new session
func (s *MemorySessionStore) CreateSession(ctx context.Context, session *Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sessions[session.ID] = session
	return nil
}

// GetSession retrieves a session by ID
func (s *MemorySessionStore) GetSession(ctx context.Context, sessionID string) (*Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	session, exists := s.sessions[sessionID]
	if !exists {
		return nil, errors.New("session not found")
	}

	// Return a copy to prevent external modifications
	sessionCopy := *session
	return &sessionCopy, nil
}

// GetSessionByToken retrieves a session by token (either access or refresh token)
func (s *MemorySessionStore) GetSessionByToken(ctx context.Context, token string) (*Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, session := range s.sessions {
		if session.Token == token || session.RefreshToken == token {
			// Return a copy to prevent external modifications
			sessionCopy := *session
			return &sessionCopy, nil
		}
	}

	return nil, errors.New("session not found")
}

// UpdateSession updates an existing session
func (s *MemorySessionStore) UpdateSession(ctx context.Context, session *Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.sessions[session.ID]; !exists {
		return errors.New("session not found")
	}

	s.sessions[session.ID] = session
	return nil
}

// DeleteSession deletes a session
func (s *MemorySessionStore) DeleteSession(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.sessions, sessionID)
	return nil
}

// DeleteUserSessions deletes all sessions for a user
func (s *MemorySessionStore) DeleteUserSessions(ctx context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var toDelete []string
	for sessionID, session := range s.sessions {
		if session.UserID == userID {
			toDelete = append(toDelete, sessionID)
		}
	}

	for _, sessionID := range toDelete {
		delete(s.sessions, sessionID)
	}

	return nil
}

// CleanupExpiredSessions removes expired sessions
func (s *MemorySessionStore) CleanupExpiredSessions(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	var toDelete []string

	for sessionID, session := range s.sessions {
		if !session.IsActive || now.After(session.ExpiresAt) {
			toDelete = append(toDelete, sessionID)
		}
	}

	for _, sessionID := range toDelete {
		delete(s.sessions, sessionID)
	}

	return nil
}

// StartCleanupRoutine starts a background routine to clean up expired sessions
func (s *MemorySessionStore) StartCleanupRoutine(interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for range ticker.C {
			s.CleanupExpiredSessions(context.Background())
		}
	}()
}

// DatabaseUserStore would implement UserStore using a SQL database
type DatabaseUserStore struct {
	// Database connection would go here
	// db *sql.DB
}

// DatabaseSessionStore would implement SessionStore using a SQL database
type DatabaseSessionStore struct {
	// Database connection would go here
	// db *sql.DB
}

// Example of how to create default admin user
func CreateDefaultAdminUser(userStore UserStore) error {
	ctx := context.Background()

	// Check if admin user already exists
	if _, err := userStore.GetUserByUsername(ctx, "admin"); err == nil {
		return nil // Admin already exists
	}

	// Hash default password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	admin := &User{
		ID:              generateRandomString(16),
		Username:        "admin",
		Email:           "admin@mcpdb.local",
		HashedPassword:  string(hashedPassword),
		FirstName:       "System",
		LastName:        "Administrator",
		Role:            RoleAdmin,
		IsActive:        true,
		IsEmailVerified: true,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
		Permissions:     getDefaultPermissions(RoleAdmin),
	}

	return userStore.CreateUser(ctx, admin)
}

// UserManager provides higher-level user management operations
type UserManager struct {
	authManager *AuthManager
	userStore   UserStore
}

// NewUserManager creates a new user manager
func NewUserManager(authManager *AuthManager, userStore UserStore) *UserManager {
	return &UserManager{
		authManager: authManager,
		userStore:   userStore,
	}
}

// CreateUser creates a new user (admin operation)
func (um *UserManager) CreateUser(ctx context.Context, req CreateUserRequest) (*User, error) {
	// Validate input
	if req.Username == "" {
		return nil, errors.New("username is required")
	}

	if req.Email == "" {
		return nil, errors.New("email is required")
	}

	if req.Password == "" {
		return nil, errors.New("password is required")
	}

	// Check if username or email already exists
	if existingUser, _ := um.userStore.GetUserByUsername(ctx, req.Username); existingUser != nil {
		return nil, errors.New("username already exists")
	}

	if existingUser, _ := um.userStore.GetUserByEmail(ctx, req.Email); existingUser != nil {
		return nil, errors.New("email already exists")
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// Create user
	user := &User{
		ID:             generateRandomString(16),
		Username:       req.Username,
		Email:          req.Email,
		HashedPassword: string(hashedPassword),
		FirstName:      req.FirstName,
		LastName:       req.LastName,
		Role:           req.Role,
		IsActive:       req.IsActive,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
		Permissions:    getDefaultPermissions(req.Role),
	}

	if err := um.userStore.CreateUser(ctx, user); err != nil {
		return nil, err
	}

	// Remove sensitive data from response
	user.HashedPassword = ""
	return user, nil
}

// UpdateUser updates an existing user (admin operation)
func (um *UserManager) UpdateUser(ctx context.Context, userID string, req UpdateUserRequest) (*User, error) {
	user, err := um.userStore.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Update fields
	if req.FirstName != nil {
		user.FirstName = *req.FirstName
	}
	if req.LastName != nil {
		user.LastName = *req.LastName
	}
	if req.Email != nil {
		user.Email = *req.Email
	}
	if req.Role != nil {
		user.Role = *req.Role
		user.Permissions = getDefaultPermissions(*req.Role)
	}
	if req.IsActive != nil {
		user.IsActive = *req.IsActive
	}

	user.UpdatedAt = time.Now()

	if err := um.userStore.UpdateUser(ctx, user); err != nil {
		return nil, err
	}

	// Remove sensitive data from response
	user.HashedPassword = ""
	user.TwoFactorSecret = ""
	return user, nil
}

// CreateUserRequest represents a request to create a user
type CreateUserRequest struct {
	Username  string   `json:"username"`
	Email     string   `json:"email"`
	Password  string   `json:"password"`
	FirstName string   `json:"first_name"`
	LastName  string   `json:"last_name"`
	Role      UserRole `json:"role"`
	IsActive  bool     `json:"is_active"`
}

// UpdateUserRequest represents a request to update a user
type UpdateUserRequest struct {
	FirstName *string   `json:"first_name,omitempty"`
	LastName  *string   `json:"last_name,omitempty"`
	Email     *string   `json:"email,omitempty"`
	Role      *UserRole `json:"role,omitempty"`
	IsActive  *bool     `json:"is_active,omitempty"`
}
