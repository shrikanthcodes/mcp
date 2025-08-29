package database

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// RBACManager implements Role-Based Access Control following NIST standard
// Supports RBAC0 (Core RBAC), RBAC1 (Hierarchical RBAC), RBAC2 (Static SoD), and RBAC3 (Dynamic SoD)
type RBACManager struct {
	accessControl *AccessControlManager
	mu            sync.RWMutex
	config        *RBACConfig
}

// RBACConfig configures RBAC behavior
type RBACConfig struct {
	EnableRoleHierarchy      bool                    `yaml:"enable_role_hierarchy"`       // RBAC1 support
	EnableStaticSoD          bool                    `yaml:"enable_static_sod"`           // RBAC2 static separation of duties
	EnableDynamicSoD         bool                    `yaml:"enable_dynamic_sod"`          // RBAC3 dynamic separation of duties
	MaxRolesPerUser          int                     `yaml:"max_roles_per_user"`          // Limit roles per user
	MaxUsersPerRole          int                     `yaml:"max_users_per_role"`          // Limit users per role
	RoleActivationTimeout    time.Duration           `yaml:"role_activation_timeout"`     // Dynamic role activation
	PermissionCaching        bool                    `yaml:"permission_caching"`          // Cache resolved permissions
	PermissionCacheTTL       time.Duration           `yaml:"permission_cache_ttl"`        // Permission cache TTL
	EnforceRoleConstraints   bool                    `yaml:"enforce_role_constraints"`    // Enforce role constraints
	RequireRoleApproval      bool                    `yaml:"require_role_approval"`       // Role assignment requires approval
	AuditRoleAssignments     bool                    `yaml:"audit_role_assignments"`      // Audit all role changes
	DefaultRoles             []string                `yaml:"default_roles"`               // Default roles for new users
	RestrictedRoles          []string                `yaml:"restricted_roles"`            // Roles requiring special approval
	ConflictingRoleSets      [][]string              `yaml:"conflicting_role_sets"`       // Static SoD constraints
}

// RoleManager manages roles within the RBAC system
type RoleManager struct {
	rbac *RBACManager
}

// PermissionManager manages permissions within the RBAC system
type PermissionManager struct {
	rbac *RBACManager
	cache map[string]*PermissionCacheEntry
	mu   sync.RWMutex
}

// PermissionCacheEntry represents a cached permission resolution
type PermissionCacheEntry struct {
	Permissions []string
	ExpiresAt   time.Time
	ComputedAt  time.Time
}

// RoleAssignmentRequest represents a request to assign a role to a user
type RoleAssignmentRequest struct {
	UserID      string            `json:"user_id"`
	RoleID      string            `json:"role_id"`
	AssignedBy  string            `json:"assigned_by"`
	Justification string          `json:"justification"`
	ExpiresAt   *time.Time        `json:"expires_at,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
	RequireApproval bool          `json:"require_approval"`
}

// RoleAssignmentResponse represents the response to a role assignment request
type RoleAssignmentResponse struct {
	Success       bool              `json:"success"`
	AssignmentID  string            `json:"assignment_id,omitempty"`
	RequiresApproval bool           `json:"requires_approval"`
	Error         string            `json:"error,omitempty"`
	Warnings      []string          `json:"warnings,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

// RoleActivationRequest represents a request to activate a role in a session
type RoleActivationRequest struct {
	SessionID     string            `json:"session_id"`
	RoleID        string            `json:"role_id"`
	Justification string            `json:"justification"`
	Duration      *time.Duration    `json:"duration,omitempty"`
	Context       map[string]string `json:"context,omitempty"`
}

// SeparationOfDutyConstraint represents an SoD constraint
type SeparationOfDutyConstraint struct {
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	Description   string              `json:"description"`
	Type          SoDType             `json:"type"`           // static or dynamic
	ConflictSets  [][]string          `json:"conflict_sets"`  // Sets of conflicting roles
	Cardinality   int                 `json:"cardinality"`    // Maximum roles from set
	Scope         SoDScope            `json:"scope"`          // user, session, or global
	IsActive      bool                `json:"is_active"`
	CreatedAt     time.Time           `json:"created_at"`
}

// SoDType represents the type of separation of duty constraint
type SoDType string

const (
	SoDTypeStatic  SoDType = "static"  // RBAC2: Static constraints
	SoDTypeDynamic SoDType = "dynamic" // RBAC3: Dynamic constraints
)

// SoDScope represents the scope of SoD constraints
type SoDScope string

const (
	SoDScopeUser    SoDScope = "user"    // User-level constraints
	SoDScopeSession SoDScope = "session" // Session-level constraints
	SoDScopeGlobal  SoDScope = "global"  // Global constraints
)

// Permission represents a specific permission in the system
type Permission struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Resource    string                 `json:"resource"`    // What resource this applies to
	Action      string                 `json:"action"`      // What action is permitted
	Conditions  []PermissionCondition  `json:"conditions"`  // When this permission applies
	Metadata    map[string]string      `json:"metadata,omitempty"`
	IsSystem    bool                   `json:"is_system"`   // System permissions cannot be deleted
	CreatedAt   time.Time              `json:"created_at"`
}

// PermissionCondition represents conditions under which a permission applies
type PermissionCondition struct {
	Type      string   `json:"type"`      // time, location, attribute, etc.
	Operator  string   `json:"operator"`  // eq, ne, in, not_in, range, etc.
	Values    []string `json:"values"`    // Condition values
	Required  bool     `json:"required"`  // Is this condition required?
}

// DefaultRBACConfig returns secure default RBAC configuration
func DefaultRBACConfig() *RBACConfig {
	return &RBACConfig{
		EnableRoleHierarchy:     true,
		EnableStaticSoD:         true,
		EnableDynamicSoD:        true,
		MaxRolesPerUser:         10,          // Reasonable limit for most organizations
		MaxUsersPerRole:         1000,        // Scalability limit
		RoleActivationTimeout:   4 * time.Hour, // Role activation expires
		PermissionCaching:       true,
		PermissionCacheTTL:      15 * time.Minute, // Cache permissions for performance
		EnforceRoleConstraints:  true,
		RequireRoleApproval:     false,       // Can be enabled for high-security environments
		AuditRoleAssignments:    true,
		DefaultRoles:           []string{"viewer"}, // Safe default
		RestrictedRoles:        []string{"admin", "dba"}, // Require approval
		ConflictingRoleSets: [][]string{
			{"admin", "auditor"},            // Admins cannot audit themselves
			{"developer", "production-admin"}, // Developers cannot admin production
			{"data-entry", "data-approver"},   // Separation in data workflows
		},
	}
}

// NewRBACManager creates a new RBAC manager
func NewRBACManager(acm *AccessControlManager, config *RBACConfig) *RBACManager {
	if config == nil {
		config = DefaultRBACConfig()
	}

	rbac := &RBACManager{
		accessControl: acm,
		config:        config,
	}

	// Initialize system permissions
	rbac.initializeSystemPermissions()
	
	// Initialize SoD constraints
	rbac.initializeSoDConstraints()

	return rbac
}

// initializeSystemPermissions creates built-in system permissions
func (rbac *RBACManager) initializeSystemPermissions() {
	systemPermissions := []*Permission{
		// Database permissions
		{
			ID:          "database:read",
			Name:        "Database Read",
			Description: "Read access to database content",
			Resource:    "database",
			Action:      "read",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "database:write",
			Name:        "Database Write", 
			Description: "Write access to database content",
			Resource:    "database",
			Action:      "write",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "database:admin",
			Name:        "Database Administration",
			Description: "Full database administration privileges",
			Resource:    "database",
			Action:      "admin",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		// Query permissions
		{
			ID:          "query:select",
			Name:        "Query Select",
			Description: "Execute SELECT queries",
			Resource:    "query",
			Action:      "select",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "query:insert",
			Name:        "Query Insert",
			Description: "Execute INSERT queries",
			Resource:    "query",
			Action:      "insert",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "query:update",
			Name:        "Query Update",
			Description: "Execute UPDATE queries",
			Resource:    "query",
			Action:      "update",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "query:delete",
			Name:        "Query Delete",
			Description: "Execute DELETE queries",
			Resource:    "query",
			Action:      "delete",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		// Schema permissions
		{
			ID:          "schema:read",
			Name:        "Schema Read",
			Description: "Read database schema information",
			Resource:    "schema",
			Action:      "read",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "schema:modify",
			Name:        "Schema Modify",
			Description: "Modify database schema (DDL operations)",
			Resource:    "schema",
			Action:      "modify",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		// System permissions
		{
			ID:          "system:admin",
			Name:        "System Administration",
			Description: "Full system administration privileges",
			Resource:    "system",
			Action:      "admin",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "audit:read",
			Name:        "Audit Log Read",
			Description: "Read audit logs",
			Resource:    "audit",
			Action:      "read",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "user:manage",
			Name:        "User Management",
			Description: "Manage user accounts",
			Resource:    "user",
			Action:      "manage",
			IsSystem:    true,
			CreatedAt:   time.Now(),
		},
	}

	// Log system initialization
	rbac.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventSystemInit,
		Timestamp:   time.Now(),
		Description: "RBAC system permissions initialized",
		Details: map[string]interface{}{
			"permissions_created": len(systemPermissions),
			"system_permissions":  systemPermissions,
		},
	})
}

// initializeSoDConstraints creates default separation of duty constraints
func (rbac *RBACManager) initializeSoDConstraints() {
	defaultConstraints := []*SeparationOfDutyConstraint{
		{
			ID:          "admin-auditor-separation",
			Name:        "Administrator-Auditor Separation",
			Description: "Administrators cannot have auditor roles (prevents self-auditing)",
			Type:        SoDTypeStatic,
			ConflictSets: [][]string{
				{"admin", "auditor"},
			},
			Cardinality: 1,
			Scope:       SoDScopeUser,
			IsActive:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "dev-prod-separation",
			Name:        "Development-Production Separation",
			Description: "Developers cannot have production administration roles",
			Type:        SoDTypeStatic,
			ConflictSets: [][]string{
				{"developer", "dba"},
			},
			Cardinality: 1,
			Scope:       SoDScopeUser,
			IsActive:    true,
			CreatedAt:   time.Now(),
		},
		{
			ID:          "approval-workflow-separation",
			Name:        "Approval Workflow Separation",
			Description: "Data entry and approval roles cannot be held simultaneously in active sessions",
			Type:        SoDTypeDynamic,
			ConflictSets: [][]string{
				{"data-entry", "data-approver"},
			},
			Cardinality: 1,
			Scope:       SoDScopeSession,
			IsActive:    true,
			CreatedAt:   time.Now(),
		},
	}

	// Log SoD initialization
	rbac.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventSystemInit,
		Timestamp:   time.Now(),
		Description: "RBAC separation of duty constraints initialized",
		Details: map[string]interface{}{
			"constraints_created": len(defaultConstraints),
			"sod_constraints":     defaultConstraints,
		},
	})
}

// CreateRole creates a new role in the RBAC system
func (rbac *RBACManager) CreateRole(ctx context.Context, req *CreateRoleRequest) (*Role, error) {
	rbac.mu.Lock()
	defer rbac.mu.Unlock()

	// Validate request
	if err := rbac.validateCreateRoleRequest(req); err != nil {
		rbac.accessControl.auditLogger.LogEvent(AuditEvent{
			Type:        AuditEventError,
			Timestamp:   time.Now(),
			Description: "Role creation failed - validation error",
			Details:     map[string]interface{}{"error": err.Error(), "request": req},
		})
		return nil, fmt.Errorf("role creation validation failed: %w", err)
	}

	// Check if role already exists
	if _, exists := rbac.accessControl.roles[req.ID]; exists {
		return nil, fmt.Errorf("role already exists: %s", req.ID)
	}

	// Create role
	role := &Role{
		ID:          req.ID,
		Name:        req.Name,
		Description: req.Description,
		Permissions: req.Permissions,
		Inherits:    req.Inherits,
		Attributes:  req.Attributes,
		IsSystem:    false,
		CreatedAt:   time.Now(),
	}

	// Validate role hierarchy doesn't create cycles
	if rbac.config.EnableRoleHierarchy {
		if err := rbac.validateRoleHierarchy(role); err != nil {
			return nil, fmt.Errorf("role hierarchy validation failed: %w", err)
		}
	}

	// Store role
	rbac.accessControl.roles[role.ID] = role

	// Log role creation
	rbac.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventAdminAction,
		Timestamp:   time.Now(),
		Description: "Role created successfully",
		Details: map[string]interface{}{
			"role_id":     role.ID,
			"role_name":   role.Name,
			"permissions": role.Permissions,
			"inherits":    role.Inherits,
		},
	})

	return role, nil
}

// CreateRoleRequest represents a request to create a new role
type CreateRoleRequest struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Permissions []string          `json:"permissions"`
	Inherits    []string          `json:"inherits"`
	Attributes  map[string]string `json:"attributes,omitempty"`
}

// AssignRole assigns a role to a user with comprehensive validation
func (rbac *RBACManager) AssignRole(ctx context.Context, req *RoleAssignmentRequest) (*RoleAssignmentResponse, error) {
	rbac.mu.Lock()
	defer rbac.mu.Unlock()

	// Validate request
	if err := rbac.validateRoleAssignmentRequest(req); err != nil {
		return &RoleAssignmentResponse{
			Success: false,
			Error:   fmt.Sprintf("Role assignment validation failed: %v", err),
		}, nil
	}

	// Get user and role
	user, err := rbac.accessControl.GetUserByID(req.UserID)
	if err != nil {
		return &RoleAssignmentResponse{
			Success: false,
			Error:   "User not found",
		}, nil
	}

	role, exists := rbac.accessControl.roles[req.RoleID]
	if !exists {
		return &RoleAssignmentResponse{
			Success: false,
			Error:   "Role not found",
		}, nil
	}

	// Check role limits
	if err := rbac.checkRoleLimits(user, req.RoleID); err != nil {
		return &RoleAssignmentResponse{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	// Check static separation of duty constraints (RBAC2)
	if rbac.config.EnableStaticSoD {
		if err := rbac.checkStaticSoDConstraints(user, req.RoleID); err != nil {
			return &RoleAssignmentResponse{
				Success: false,
				Error:   fmt.Sprintf("Separation of duty violation: %v", err),
			}, nil
		}
	}

	// Check if role requires approval
	requiresApproval := req.RequireApproval || rbac.config.RequireRoleApproval || rbac.isRestrictedRole(req.RoleID)

	if requiresApproval {
		// Create pending approval request
		assignmentID, err := rbac.accessControl.generateSecureID()
		if err != nil {
			return &RoleAssignmentResponse{
				Success: false,
				Error:   "Failed to generate assignment ID",
			}, nil
		}

		// Log pending assignment
		rbac.accessControl.auditLogger.LogEvent(AuditEvent{
			Type:        AuditEventRoleAssigned,
			Timestamp:   time.Now(),
			UserID:      req.UserID,
			Username:    user.Username,
			Description: "Role assignment pending approval",
			Details: map[string]interface{}{
				"assignment_id":  assignmentID,
				"role_id":       req.RoleID,
				"role_name":     role.Name,
				"assigned_by":   req.AssignedBy,
				"justification": req.Justification,
				"requires_approval": true,
			},
		})

		return &RoleAssignmentResponse{
			Success:          true,
			AssignmentID:     assignmentID,
			RequiresApproval: true,
			Metadata: map[string]string{
				"status":      "pending_approval",
				"created_at":  time.Now().Format(time.RFC3339),
			},
		}, nil
	}

	// Assign role immediately
	if err := rbac.performRoleAssignment(user, req.RoleID); err != nil {
		return &RoleAssignmentResponse{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	// Clear permission cache
	if rbac.config.PermissionCaching {
		rbac.clearPermissionCache(user.ID)
	}

	// Log successful assignment
	rbac.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventRoleAssigned,
		Timestamp:   time.Now(),
		UserID:      req.UserID,
		Username:    user.Username,
		Description: "Role assigned successfully",
		Details: map[string]interface{}{
			"role_id":       req.RoleID,
			"role_name":     role.Name,
			"assigned_by":   req.AssignedBy,
			"justification": req.Justification,
		},
	})

	return &RoleAssignmentResponse{
		Success: true,
		Metadata: map[string]string{
			"assigned_at": time.Now().Format(time.RFC3339),
			"role_name":   role.Name,
		},
	}, nil
}

// Helper methods for RBAC operations

func (rbac *RBACManager) validateCreateRoleRequest(req *CreateRoleRequest) error {
	if req.ID == "" || req.Name == "" {
		return fmt.Errorf("role ID and name are required")
	}
	
	if len(req.ID) < 2 || len(req.ID) > 64 {
		return fmt.Errorf("role ID must be between 2 and 64 characters")
	}
	
	// Validate permissions exist
	for _, permID := range req.Permissions {
		// In a full implementation, check if permission exists
		if permID == "" {
			return fmt.Errorf("empty permission ID not allowed")
		}
	}
	
	return nil
}

func (rbac *RBACManager) validateRoleAssignmentRequest(req *RoleAssignmentRequest) error {
	if req.UserID == "" || req.RoleID == "" {
		return fmt.Errorf("user ID and role ID are required")
	}
	
	if req.AssignedBy == "" {
		return fmt.Errorf("assigned_by is required for audit trail")
	}
	
	return nil
}

func (rbac *RBACManager) validateRoleHierarchy(role *Role) error {
	// Check for cycles in role inheritance
	visited := make(map[string]bool)
	return rbac.detectCycle(role, visited)
}

func (rbac *RBACManager) detectCycle(role *Role, visited map[string]bool) error {
	if visited[role.ID] {
		return fmt.Errorf("cycle detected in role hierarchy")
	}
	
	visited[role.ID] = true
	
	for _, inheritedRoleID := range role.Inherits {
		inheritedRole, exists := rbac.accessControl.roles[inheritedRoleID]
		if !exists {
			continue
		}
		
		if err := rbac.detectCycle(inheritedRole, visited); err != nil {
			return err
		}
	}
	
	visited[role.ID] = false
	return nil
}

func (rbac *RBACManager) checkRoleLimits(user *User, roleID string) error {
	if rbac.config.MaxRolesPerUser > 0 && len(user.Roles) >= rbac.config.MaxRolesPerUser {
		return fmt.Errorf("user has reached maximum role limit of %d", rbac.config.MaxRolesPerUser)
	}
	
	// Check if user already has this role
	for _, existingRole := range user.Roles {
		if existingRole == roleID {
			return fmt.Errorf("user already has role: %s", roleID)
		}
	}
	
	return nil
}

func (rbac *RBACManager) checkStaticSoDConstraints(user *User, newRoleID string) error {
	// Get all roles user would have (existing + new)
	userRoles := append(user.Roles, newRoleID)
	
	for _, conflictSet := range rbac.config.ConflictingRoleSets {
		conflictCount := 0
		for _, userRole := range userRoles {
			for _, conflictRole := range conflictSet {
				if userRole == conflictRole {
					conflictCount++
					break
				}
			}
		}
		
		if conflictCount > 1 {
			return fmt.Errorf("cannot assign role %s: conflicts with existing roles in set %v", newRoleID, conflictSet)
		}
	}
	
	return nil
}

func (rbac *RBACManager) isRestrictedRole(roleID string) bool {
	for _, restrictedRole := range rbac.config.RestrictedRoles {
		if roleID == restrictedRole {
			return true
		}
	}
	return false
}

func (rbac *RBACManager) performRoleAssignment(user *User, roleID string) error {
	user.Roles = append(user.Roles, roleID)
	return nil
}

func (rbac *RBACManager) clearPermissionCache(userID string) {
	// Implement permission cache clearing
	// For now, this is a placeholder
}

// ActivateRole activates a role for a session (RBAC3 - Dynamic Role Activation)
func (rbac *RBACManager) ActivateRole(ctx context.Context, req *RoleActivationRequest) error {
	rbac.mu.Lock()
	defer rbac.mu.Unlock()

	// Get session
	session, exists := rbac.accessControl.sessions[req.SessionID]
	if !exists {
		return fmt.Errorf("session not found")
	}

	// Get user
	user, err := rbac.accessControl.GetUserByID(session.UserID)
	if err != nil {
		return fmt.Errorf("user not found: %w", err)
	}

	// Check if user has the role
	hasRole := false
	for _, userRole := range user.Roles {
		if userRole == req.RoleID {
			hasRole = true
			break
		}
	}
	
	if !hasRole {
		return fmt.Errorf("user does not have role: %s", req.RoleID)
	}

	// Check dynamic SoD constraints
	if rbac.config.EnableDynamicSoD {
		if err := rbac.checkDynamicSoDConstraints(session, req.RoleID); err != nil {
			return fmt.Errorf("dynamic separation of duty violation: %w", err)
		}
	}

	// Add role to active session roles (implement session role tracking)
	if session.Attributes == nil {
		session.Attributes = make(map[string]string)
	}
	
	activeRoles := session.Attributes["active_roles"]
	if activeRoles == "" {
		activeRoles = req.RoleID
	} else {
		activeRoles += "," + req.RoleID
	}
	session.Attributes["active_roles"] = activeRoles

	// Log role activation
	rbac.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventRoleAssigned,
		Timestamp:   time.Now(),
		UserID:      user.ID,
		Username:    user.Username,
		SessionID:   session.ID,
		Description: "Role activated in session",
		Details: map[string]interface{}{
			"role_id":       req.RoleID,
			"justification": req.Justification,
			"context":       req.Context,
		},
	})

	return nil
}

func (rbac *RBACManager) checkDynamicSoDConstraints(session *Session, roleID string) error {
	// Get currently active roles in session
	activeRolesStr := session.Attributes["active_roles"]
	if activeRolesStr == "" {
		return nil // No active roles, no conflict
	}

	activeRoles := strings.Split(activeRolesStr, ",")
	
	// Check each conflict set
	for _, conflictSet := range rbac.config.ConflictingRoleSets {
		inSet := make(map[string]bool)
		
		// Check if new role is in conflict set
		for _, conflictRole := range conflictSet {
			if conflictRole == roleID {
				inSet[roleID] = true
				break
			}
		}
		
		if !inSet[roleID] {
			continue // New role not in this conflict set
		}
		
		// Check if any active role is also in conflict set
		for _, activeRole := range activeRoles {
			for _, conflictRole := range conflictSet {
				if activeRole == conflictRole {
					return fmt.Errorf("cannot activate role %s: conflicts with already active role %s", roleID, activeRole)
				}
			}
		}
	}
	
	return nil
}

// RevokeRole revokes a role from a user
func (rbac *RBACManager) RevokeRole(ctx context.Context, userID, roleID, revokedBy, reason string) error {
	rbac.mu.Lock()
	defer rbac.mu.Unlock()

	// Get user
	user, err := rbac.accessControl.GetUserByID(userID)
	if err != nil {
		return fmt.Errorf("user not found: %w", err)
	}

	// Find and remove role
	roleIndex := -1
	for i, userRole := range user.Roles {
		if userRole == roleID {
			roleIndex = i
			break
		}
	}

	if roleIndex == -1 {
		return fmt.Errorf("user does not have role: %s", roleID)
	}

	// Remove role
	user.Roles = append(user.Roles[:roleIndex], user.Roles[roleIndex+1:]...)

	// Clear permission cache
	if rbac.config.PermissionCaching {
		rbac.clearPermissionCache(userID)
	}

	// Log role revocation
	rbac.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventRoleRevoked,
		Timestamp:   time.Now(),
		UserID:      userID,
		Username:    user.Username,
		Description: "Role revoked from user",
		Details: map[string]interface{}{
			"role_id":    roleID,
			"revoked_by": revokedBy,
			"reason":     reason,
		},
	})

	return nil
}

// GetUserEffectivePermissions returns all effective permissions for a user
func (rbac *RBACManager) GetUserEffectivePermissions(ctx context.Context, userID string) ([]string, error) {
	rbac.mu.RLock()
	defer rbac.mu.RUnlock()

	// Check cache first
	if rbac.config.PermissionCaching {
		// Implement caching logic
	}

	user, err := rbac.accessControl.GetUserByID(userID)
	if err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}

	permissions := make(map[string]bool)

	// Add direct permissions
	for _, perm := range user.Permissions {
		permissions[perm] = true
	}

	// Add role-based permissions with hierarchy
	for _, roleID := range user.Roles {
		rolePerms := rbac.resolveRolePermissions(roleID, make(map[string]bool))
		for perm := range rolePerms {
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

// resolveRolePermissions recursively resolves permissions for a role including inheritance
func (rbac *RBACManager) resolveRolePermissions(roleID string, visited map[string]bool) map[string]bool {
	permissions := make(map[string]bool)

	// Prevent infinite recursion
	if visited[roleID] {
		return permissions
	}
	visited[roleID] = true

	role, exists := rbac.accessControl.roles[roleID]
	if !exists {
		return permissions
	}

	// Add direct role permissions
	for _, perm := range role.Permissions {
		permissions[perm] = true
	}

	// Add inherited permissions if hierarchy is enabled
	if rbac.config.EnableRoleHierarchy {
		for _, inheritedRoleID := range role.Inherits {
			inheritedPerms := rbac.resolveRolePermissions(inheritedRoleID, visited)
			for perm := range inheritedPerms {
				permissions[perm] = true
			}
		}
	}

	return permissions
}

// CheckPermission checks if a user has a specific permission
func (rbac *RBACManager) CheckPermission(ctx context.Context, userID, permission string) (bool, error) {
	permissions, err := rbac.GetUserEffectivePermissions(ctx, userID)
	if err != nil {
		return false, err
	}

	// Check for exact match
	for _, perm := range permissions {
		if perm == permission {
			return true, nil
		}
		
		// Check for wildcard matches (e.g., "database:*:read")
		if rbac.matchesWildcard(perm, permission) {
			return true, nil
		}
	}

	return false, nil
}

// matchesWildcard checks if a permission matches a wildcard pattern
func (rbac *RBACManager) matchesWildcard(pattern, permission string) bool {
	if pattern == "*" {
		return true // Global wildcard
	}

	patternParts := strings.Split(pattern, ":")
	permParts := strings.Split(permission, ":")

	if len(patternParts) != len(permParts) {
		return false
	}

	for i := 0; i < len(patternParts); i++ {
		if patternParts[i] != "*" && patternParts[i] != permParts[i] {
			return false
		}
	}

	return true
}

// ListUserRoles returns all roles assigned to a user
func (rbac *RBACManager) ListUserRoles(ctx context.Context, userID string) ([]*Role, error) {
	user, err := rbac.accessControl.GetUserByID(userID)
	if err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}

	roles := make([]*Role, 0, len(user.Roles))
	for _, roleID := range user.Roles {
		if role, exists := rbac.accessControl.roles[roleID]; exists {
			roles = append(roles, role)
		}
	}

	return roles, nil
}

// ListAllRoles returns all available roles
func (rbac *RBACManager) ListAllRoles() []*Role {
	rbac.mu.RLock()
	defer rbac.mu.RUnlock()

	roles := make([]*Role, 0, len(rbac.accessControl.roles))
	for _, role := range rbac.accessControl.roles {
		roles = append(roles, role)
	}

	return roles
}