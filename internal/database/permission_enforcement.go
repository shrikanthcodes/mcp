package database

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// PermissionEnforcer enforces database-level and table-level permissions
// Implements fine-grained access control following security best practices
type PermissionEnforcer struct {
	rbac           *RBACManager
	policies       map[string]*DataAccessPolicy
	queryAnalyzer  *QueryAnalyzer
	columnFilters  map[string]*ColumnFilter
	rowFilters     map[string]*RowFilter
	mu             sync.RWMutex
	config         *PermissionConfig
}

// PermissionConfig configures permission enforcement behavior
type PermissionConfig struct {
	EnableRowLevelSecurity    bool          `yaml:"enable_row_level_security"`    // Enable RLS
	EnableColumnLevelSecurity bool          `yaml:"enable_column_level_security"` // Enable column masking
	EnableQueryRewriting      bool          `yaml:"enable_query_rewriting"`       // Rewrite queries for security
	EnableDataMasking         bool          `yaml:"enable_data_masking"`           // Mask sensitive data
	DefaultDenyPolicy         bool          `yaml:"default_deny_policy"`           // Default deny vs allow
	AuditAllAccess            bool          `yaml:"audit_all_access"`              // Audit all data access
	CachePermissionChecks     bool          `yaml:"cache_permission_checks"`       // Cache permission decisions
	PermissionCacheTTL        time.Duration `yaml:"permission_cache_ttl"`          // Permission cache TTL
	EnableDataClassification  bool          `yaml:"enable_data_classification"`    // Data classification support
	StrictComplianceMode      bool          `yaml:"strict_compliance_mode"`        // HIPAA/PCI strict mode
}

// DataAccessPolicy defines fine-grained data access policies
type DataAccessPolicy struct {
	ID                string                    `json:"id"`
	Name              string                    `json:"name"`
	Description       string                    `json:"description"`
	DatabasePattern   string                    `json:"database_pattern"`   // Regex pattern for database names
	TablePattern      string                    `json:"table_pattern"`      // Regex pattern for table names
	ColumnPatterns    []string                  `json:"column_patterns"`    // Regex patterns for column names
	AllowedOperations []DatabaseOperation       `json:"allowed_operations"` // SELECT, INSERT, UPDATE, DELETE
	DeniedOperations  []DatabaseOperation       `json:"denied_operations"`  // Explicitly denied operations
	Conditions        []AccessCondition         `json:"conditions"`         // When this policy applies
	RowLevelFilters   []RowLevelFilter         `json:"row_level_filters"`  // Row-level security filters
	ColumnMasking     []ColumnMaskingRule      `json:"column_masking"`     // Column masking rules
	DataClassification DataClassificationLevel `json:"data_classification"` // Data sensitivity level
	Priority          int                       `json:"priority"`           // Policy precedence (higher = more important)
	IsActive          bool                      `json:"is_active"`
	CreatedAt         time.Time                 `json:"created_at"`
	UpdatedAt         time.Time                 `json:"updated_at"`
}

// DatabaseOperation represents operations that can be performed on data
type DatabaseOperation string

const (
	OperationSelect DatabaseOperation = "SELECT"
	OperationInsert DatabaseOperation = "INSERT"
	OperationUpdate DatabaseOperation = "UPDATE"
	OperationDelete DatabaseOperation = "DELETE"
	OperationCreate DatabaseOperation = "CREATE"
	OperationAlter  DatabaseOperation = "ALTER"
	OperationDrop   DatabaseOperation = "DROP"
	OperationGrant  DatabaseOperation = "GRANT"
	OperationRevoke DatabaseOperation = "REVOKE"
)

// AccessCondition defines conditions under which a policy applies
type AccessCondition struct {
	Type      ConditionType         `json:"type"`      // user, role, time, location, etc.
	Operator  ConditionOperator     `json:"operator"`  // equals, in, not_in, etc.
	Values    []string              `json:"values"`    // Condition values
	Metadata  map[string]string     `json:"metadata,omitempty"`
}

// ConditionType represents different types of access conditions
type ConditionType string

const (
	ConditionTypeUser     ConditionType = "user"
	ConditionTypeRole     ConditionType = "role"
	ConditionTypeTime     ConditionType = "time"
	ConditionTypeLocation ConditionType = "location"
	ConditionTypeNetwork  ConditionType = "network"
	ConditionTypeDevice   ConditionType = "device"
	ConditionTypeAttribute ConditionType = "attribute"
)

// ConditionOperator represents condition operators
type ConditionOperator string

const (
	OperatorEquals    ConditionOperator = "equals"
	OperatorNotEquals ConditionOperator = "not_equals"
	OperatorIn        ConditionOperator = "in"
	OperatorNotIn     ConditionOperator = "not_in"
	OperatorContains  ConditionOperator = "contains"
	OperatorRegex     ConditionOperator = "regex"
	OperatorRange     ConditionOperator = "range"
)

// RowLevelFilter defines row-level security filters
type RowLevelFilter struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Condition   string            `json:"condition"`   // SQL WHERE condition
	Parameters  map[string]string `json:"parameters"`  // Dynamic parameters
	IsActive    bool              `json:"is_active"`
}

// ColumnMaskingRule defines column masking/redaction rules
type ColumnMaskingRule struct {
	ID          string                `json:"id"`
	ColumnName  string                `json:"column_name"`  // Column name or pattern
	MaskingType ColumnMaskingType     `json:"masking_type"` // How to mask the data
	MaskValue   string                `json:"mask_value"`   // Replacement value
	Conditions  []AccessCondition     `json:"conditions"`   // When to apply masking
	IsActive    bool                  `json:"is_active"`
}

// ColumnMaskingType represents different types of column masking
type ColumnMaskingType string

const (
	MaskingTypeRedact     ColumnMaskingType = "redact"     // Replace with [REDACTED]
	MaskingTypeHash       ColumnMaskingType = "hash"       // Replace with hash
	MaskingTypePartial    ColumnMaskingType = "partial"    // Show only part (e.g., email: j***@example.com)
	MaskingTypeNullify    ColumnMaskingType = "nullify"    // Replace with NULL
	MaskingTypeCustom     ColumnMaskingType = "custom"     // Custom replacement value
	MaskingTypeEncrypt    ColumnMaskingType = "encrypt"    // Return encrypted value
	MaskingTypeTokenize   ColumnMaskingType = "tokenize"   // Replace with token
)

// DataClassificationLevel represents data sensitivity levels
type DataClassificationLevel string

const (
	ClassificationPublic       DataClassificationLevel = "public"
	ClassificationInternal     DataClassificationLevel = "internal"
	ClassificationConfidential DataClassificationLevel = "confidential"
	ClassificationRestricted   DataClassificationLevel = "restricted"
	ClassificationSecret       DataClassificationLevel = "secret"
	ClassificationTopSecret    DataClassificationLevel = "top_secret"
)

// QueryAnalyzer analyzes SQL queries for security enforcement
type QueryAnalyzer struct {
	mu sync.RWMutex
}

// ColumnFilter handles column-level access control
type ColumnFilter struct {
	Rules  []ColumnAccessRule `json:"rules"`
	IsActive bool            `json:"is_active"`
}

// ColumnAccessRule defines column access rules
type ColumnAccessRule struct {
	ID          string                  `json:"id"`
	TableName   string                  `json:"table_name"`
	ColumnName  string                  `json:"column_name"`
	AccessLevel ColumnAccessLevel       `json:"access_level"`
	Conditions  []AccessCondition       `json:"conditions"`
	MaskingRule *ColumnMaskingRule      `json:"masking_rule,omitempty"`
}

// ColumnAccessLevel defines levels of column access
type ColumnAccessLevel string

const (
	ColumnAccessFull    ColumnAccessLevel = "full"    // Full access
	ColumnAccessMasked  ColumnAccessLevel = "masked"  // Masked/redacted access
	ColumnAccessDenied  ColumnAccessLevel = "denied"  // No access
)

// RowFilter handles row-level security
type RowFilter struct {
	Filters  []RowSecurityFilter `json:"filters"`
	IsActive bool               `json:"is_active"`
}

// RowSecurityFilter defines row-level security filters
type RowSecurityFilter struct {
	ID          string            `json:"id"`
	TableName   string            `json:"table_name"`
	FilterSQL   string            `json:"filter_sql"`   // SQL WHERE clause
	Parameters  map[string]string `json:"parameters"`   // Dynamic parameters
	Conditions  []AccessCondition `json:"conditions"`   // When to apply
	Priority    int               `json:"priority"`     // Filter precedence
	IsActive    bool              `json:"is_active"`
}

// AccessRequest represents a request to access database resources
type AccessRequest struct {
	UserID      string                 `json:"user_id"`
	SessionID   string                 `json:"session_id"`
	Database    string                 `json:"database"`
	Table       string                 `json:"table"`
	Columns     []string               `json:"columns"`
	Operation   DatabaseOperation      `json:"operation"`
	Query       string                 `json:"query"`
	Parameters  map[string]interface{} `json:"parameters"`
	Context     map[string]string      `json:"context"`
	IPAddress   string                 `json:"ip_address"`
	UserAgent   string                 `json:"user_agent"`
	RequestTime time.Time              `json:"request_time"`
}

// AccessDecision represents the result of an access control decision
type AccessDecision struct {
	Allowed              bool                  `json:"allowed"`
	DeniedReason         string                `json:"denied_reason,omitempty"`
	ModifiedQuery        string                `json:"modified_query,omitempty"`
	RowFilters           []string              `json:"row_filters,omitempty"`
	ColumnMasking        []ColumnMaskingRule   `json:"column_masking,omitempty"`
	RequiredPermissions  []string              `json:"required_permissions"`
	AppliedPolicies      []string              `json:"applied_policies"`
	ComplianceFlags      []string              `json:"compliance_flags,omitempty"`
	AuditRequired        bool                  `json:"audit_required"`
	DecisionTime         time.Time             `json:"decision_time"`
	CacheKey             string                `json:"cache_key,omitempty"`
}

// DefaultPermissionConfig returns secure default permission configuration
func DefaultPermissionConfig() *PermissionConfig {
	return &PermissionConfig{
		EnableRowLevelSecurity:    true,
		EnableColumnLevelSecurity: true,
		EnableQueryRewriting:      true,
		EnableDataMasking:         true,
		DefaultDenyPolicy:         true,  // Secure default: deny unless explicitly allowed
		AuditAllAccess:            true,  // Full audit trail
		CachePermissionChecks:     true,
		PermissionCacheTTL:        5 * time.Minute,
		EnableDataClassification:  true,
		StrictComplianceMode:      false, // Can be enabled for regulated industries
	}
}

// NewPermissionEnforcer creates a new permission enforcer
func NewPermissionEnforcer(rbac *RBACManager, config *PermissionConfig) *PermissionEnforcer {
	if config == nil {
		config = DefaultPermissionConfig()
	}

	enforcer := &PermissionEnforcer{
		rbac:          rbac,
		policies:      make(map[string]*DataAccessPolicy),
		queryAnalyzer: &QueryAnalyzer{},
		columnFilters: make(map[string]*ColumnFilter),
		rowFilters:    make(map[string]*RowFilter),
		config:        config,
	}

	// Initialize default policies
	enforcer.initializeDefaultPolicies()

	return enforcer
}

// initializeDefaultPolicies creates secure default data access policies
func (pe *PermissionEnforcer) initializeDefaultPolicies() {
	defaultPolicies := []*DataAccessPolicy{
		{
			ID:              "admin-full-access",
			Name:            "Administrator Full Access",
			Description:     "Administrators have full access to all data",
			DatabasePattern: ".*",
			TablePattern:    ".*",
			ColumnPatterns:  []string{".*"},
			AllowedOperations: []DatabaseOperation{
				OperationSelect, OperationInsert, OperationUpdate, OperationDelete,
				OperationCreate, OperationAlter, OperationDrop, OperationGrant, OperationRevoke,
			},
			Conditions: []AccessCondition{
				{
					Type:     ConditionTypeRole,
					Operator: OperatorEquals,
					Values:   []string{"admin"},
				},
			},
			DataClassification: ClassificationRestricted,
			Priority:           1000,
			IsActive:           true,
			CreatedAt:          time.Now(),
			UpdatedAt:          time.Now(),
		},
		{
			ID:              "viewer-read-only",
			Name:            "Viewer Read-Only Access",
			Description:     "Viewers can only read public and internal data",
			DatabasePattern: ".*",
			TablePattern:    ".*",
			ColumnPatterns:  []string{".*"},
			AllowedOperations: []DatabaseOperation{
				OperationSelect,
			},
			DeniedOperations: []DatabaseOperation{
				OperationInsert, OperationUpdate, OperationDelete,
				OperationCreate, OperationAlter, OperationDrop,
			},
			Conditions: []AccessCondition{
				{
					Type:     ConditionTypeRole,
					Operator: OperatorEquals,
					Values:   []string{"viewer"},
				},
			},
			DataClassification: ClassificationInternal,
			Priority:           100,
			IsActive:           true,
			CreatedAt:          time.Now(),
			UpdatedAt:          time.Now(),
		},
		{
			ID:              "analyst-data-access",
			Name:            "Data Analyst Access",
			Description:     "Data analysts can read most data but with sensitive column masking",
			DatabasePattern: ".*",
			TablePattern:    ".*",
			ColumnPatterns:  []string{".*"},
			AllowedOperations: []DatabaseOperation{
				OperationSelect,
			},
			Conditions: []AccessCondition{
				{
					Type:     ConditionTypeRole,
					Operator: OperatorEquals,
					Values:   []string{"analyst"},
				},
			},
			ColumnMasking: []ColumnMaskingRule{
				{
					ID:          "mask-pii",
					ColumnName:  "(email|phone|ssn|credit_card).*",
					MaskingType: MaskingTypePartial,
					Conditions: []AccessCondition{
						{
							Type:     ConditionTypeRole,
							Operator: OperatorEquals,
							Values:   []string{"analyst"},
						},
					},
					IsActive: true,
				},
			},
			DataClassification: ClassificationConfidential,
			Priority:           500,
			IsActive:           true,
			CreatedAt:          time.Now(),
			UpdatedAt:          time.Now(),
		},
		{
			ID:              "developer-dev-access",
			Name:            "Developer Development Access",
			Description:     "Developers have full access to development databases only",
			DatabasePattern: "(dev|development|test|staging).*",
			TablePattern:    ".*",
			ColumnPatterns:  []string{".*"},
			AllowedOperations: []DatabaseOperation{
				OperationSelect, OperationInsert, OperationUpdate, OperationDelete,
				OperationCreate, OperationAlter, OperationDrop,
			},
			Conditions: []AccessCondition{
				{
					Type:     ConditionTypeRole,
					Operator: OperatorEquals,
					Values:   []string{"developer"},
				},
			},
			DataClassification: ClassificationInternal,
			Priority:           300,
			IsActive:           true,
			CreatedAt:          time.Now(),
			UpdatedAt:          time.Now(),
		},
		{
			ID:              "auditor-audit-access",
			Name:            "Auditor Audit Access",
			Description:     "Auditors can read audit logs and compliance data",
			DatabasePattern: "(audit|compliance|log).*",
			TablePattern:    ".*",
			ColumnPatterns:  []string{".*"},
			AllowedOperations: []DatabaseOperation{
				OperationSelect,
			},
			Conditions: []AccessCondition{
				{
					Type:     ConditionTypeRole,
					Operator: OperatorEquals,
					Values:   []string{"auditor"},
				},
			},
			DataClassification: ClassificationRestricted,
			Priority:           800,
			IsActive:           true,
			CreatedAt:          time.Now(),
			UpdatedAt:          time.Now(),
		},
	}

	for _, policy := range defaultPolicies {
		pe.policies[policy.ID] = policy
	}

	// Log policy initialization
	pe.rbac.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventSystemInit,
		Timestamp:   time.Now(),
		Description: "Permission enforcement policies initialized",
		Details: map[string]interface{}{
			"policies_created": len(defaultPolicies),
			"default_policies": defaultPolicies,
		},
	})
}

// CheckAccess performs comprehensive access control evaluation
func (pe *PermissionEnforcer) CheckAccess(ctx context.Context, req *AccessRequest) (*AccessDecision, error) {
	pe.mu.RLock()
	defer pe.mu.RUnlock()

	startTime := time.Now()
	
	decision := &AccessDecision{
		Allowed:             false,
		RequiredPermissions: []string{},
		AppliedPolicies:     []string{},
		DecisionTime:        startTime,
		AuditRequired:       pe.config.AuditAllAccess,
	}

	// 1. Get user and check basic authentication
	user, err := pe.rbac.accessControl.GetUserByID(req.UserID)
	if err != nil {
		decision.DeniedReason = "User not found or not authenticated"
		return decision, nil
	}

	// 2. Analyze query if provided
	var queryInfo *QueryInfo
	if req.Query != "" {
		queryInfo, err = pe.queryAnalyzer.AnalyzeQuery(req.Query)
		if err != nil {
			decision.DeniedReason = fmt.Sprintf("Query analysis failed: %v", err)
			return decision, nil
		}
		
		// Validate query against security policies
		if err := pe.validateQuery(queryInfo, req); err != nil {
			decision.DeniedReason = fmt.Sprintf("Query security validation failed: %v", err)
			return decision, nil
		}
	}

	// 3. Apply data access policies
	applicablePolicies := pe.findApplicablePolicies(req, user)
	if len(applicablePolicies) == 0 {
		if pe.config.DefaultDenyPolicy {
			decision.DeniedReason = "No applicable access policies found (default deny)"
			return decision, nil
		}
		// Default allow - but still apply basic permission checks
		decision.Allowed = true
	}

	// 4. Evaluate each applicable policy
	policyResults := make(map[string]bool)
	for _, policy := range applicablePolicies {
		allowed, reason := pe.evaluatePolicy(policy, req, user)
		policyResults[policy.ID] = allowed
		decision.AppliedPolicies = append(decision.AppliedPolicies, policy.ID)
		
		if !allowed {
			decision.DeniedReason = fmt.Sprintf("Policy '%s' denied access: %s", policy.Name, reason)
			break
		}
	}

	// 5. Determine final access decision
	finalDecision := pe.config.DefaultDenyPolicy // Start with default
	
	for policyID, allowed := range policyResults {
		if allowed {
			finalDecision = true
			
			// Check if this is a high-priority policy
			if policy, exists := pe.policies[policyID]; exists && policy.Priority >= 1000 {
				finalDecision = true
				break // High priority policy overrides others
			}
		} else {
			// Any denial fails the request (most restrictive)
			finalDecision = false
			break
		}
	}

	decision.Allowed = finalDecision

	// 6. Apply security filters and transformations if access is allowed
	if decision.Allowed {
		pe.applySecurityFilters(decision, req, user, applicablePolicies)
	}

	// 7. Generate cache key for future requests
	if pe.config.CachePermissionChecks {
		decision.CacheKey = pe.generateCacheKey(req, user.ID)
	}

	// 8. Audit the access decision
	pe.auditAccessDecision(req, user, decision, time.Since(startTime))

	return decision, nil
}

// findApplicablePolicies finds policies that apply to the current request
func (pe *PermissionEnforcer) findApplicablePolicies(req *AccessRequest, user *User) []*DataAccessPolicy {
	var applicablePolicies []*DataAccessPolicy

	for _, policy := range pe.policies {
		if !policy.IsActive {
			continue
		}

		// Check database pattern
		if !pe.matchesPattern(policy.DatabasePattern, req.Database) {
			continue
		}

		// Check table pattern
		if !pe.matchesPattern(policy.TablePattern, req.Table) {
			continue
		}

		// Check operation
		if !pe.operationAllowed(policy, req.Operation) {
			continue
		}

		// Check conditions
		if !pe.evaluateConditions(policy.Conditions, req, user) {
			continue
		}

		applicablePolicies = append(applicablePolicies, policy)
	}

	// Sort by priority (higher priority first)
	for i := 0; i < len(applicablePolicies)-1; i++ {
		for j := i + 1; j < len(applicablePolicies); j++ {
			if applicablePolicies[i].Priority < applicablePolicies[j].Priority {
				applicablePolicies[i], applicablePolicies[j] = applicablePolicies[j], applicablePolicies[i]
			}
		}
	}

	return applicablePolicies
}

// matchesPattern checks if a value matches a regex pattern
func (pe *PermissionEnforcer) matchesPattern(pattern, value string) bool {
	if pattern == "" || pattern == ".*" {
		return true
	}

	regex, err := regexp.Compile(pattern)
	if err != nil {
		return false // Invalid regex doesn't match
	}

	return regex.MatchString(value)
}

// operationAllowed checks if an operation is allowed by a policy
func (pe *PermissionEnforcer) operationAllowed(policy *DataAccessPolicy, operation DatabaseOperation) bool {
	// Check denied operations first
	for _, deniedOp := range policy.DeniedOperations {
		if deniedOp == operation {
			return false
		}
	}

	// Check allowed operations
	for _, allowedOp := range policy.AllowedOperations {
		if allowedOp == operation {
			return true
		}
	}

	return false
}

// evaluateConditions evaluates policy conditions
func (pe *PermissionEnforcer) evaluateConditions(conditions []AccessCondition, req *AccessRequest, user *User) bool {
	for _, condition := range conditions {
		if !pe.evaluateCondition(condition, req, user) {
			return false // All conditions must be true
		}
	}
	return true
}

// evaluateCondition evaluates a single condition
func (pe *PermissionEnforcer) evaluateCondition(condition AccessCondition, req *AccessRequest, user *User) bool {
	switch condition.Type {
	case ConditionTypeUser:
		return pe.evaluateUserCondition(condition, user)
	case ConditionTypeRole:
		return pe.evaluateRoleCondition(condition, user)
	case ConditionTypeTime:
		return pe.evaluateTimeCondition(condition, req)
	case ConditionTypeNetwork:
		return pe.evaluateNetworkCondition(condition, req)
	// Add more condition types as needed
	default:
		return true // Unknown conditions default to true
	}
}

// evaluateUserCondition evaluates user-based conditions
func (pe *PermissionEnforcer) evaluateUserCondition(condition AccessCondition, user *User) bool {
	switch condition.Operator {
	case OperatorEquals:
		for _, value := range condition.Values {
			if user.Username == value || user.ID == value {
				return true
			}
		}
		return false
	case OperatorIn:
		for _, value := range condition.Values {
			if user.Username == value || user.ID == value {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// evaluateRoleCondition evaluates role-based conditions
func (pe *PermissionEnforcer) evaluateRoleCondition(condition AccessCondition, user *User) bool {
	switch condition.Operator {
	case OperatorEquals, OperatorIn:
		for _, conditionValue := range condition.Values {
			for _, userRole := range user.Roles {
				if userRole == conditionValue {
					return true
				}
			}
		}
		return false
	case OperatorNotIn:
		for _, conditionValue := range condition.Values {
			for _, userRole := range user.Roles {
				if userRole == conditionValue {
					return false
				}
			}
		}
		return true
	default:
		return true
	}
}

// evaluateTimeCondition evaluates time-based conditions
func (pe *PermissionEnforcer) evaluateTimeCondition(condition AccessCondition, req *AccessRequest) bool {
	// Simplified time condition evaluation
	// In production, implement proper time range checking
	return true
}

// evaluateNetworkCondition evaluates network-based conditions
func (pe *PermissionEnforcer) evaluateNetworkCondition(condition AccessCondition, req *AccessRequest) bool {
	// Simplified network condition evaluation
	// In production, implement proper IP range checking
	return true
}

// evaluatePolicy evaluates a single policy
func (pe *PermissionEnforcer) evaluatePolicy(policy *DataAccessPolicy, req *AccessRequest, user *User) (bool, string) {
	// Check RBAC permissions
	hasPermission := false
	requiredPermission := fmt.Sprintf("database:%s:%s", req.Database, strings.ToLower(string(req.Operation)))
	
	userPermissions, err := pe.rbac.GetUserEffectivePermissions(context.Background(), user.ID)
	if err == nil {
		for _, perm := range userPermissions {
			if pe.rbac.matchesWildcard(perm, requiredPermission) {
				hasPermission = true
				break
			}
		}
	}

	if !hasPermission {
		return false, fmt.Sprintf("Missing required permission: %s", requiredPermission)
	}

	// Additional policy-specific validations can be added here
	return true, ""
}

// applySecurityFilters applies row-level and column-level security
func (pe *PermissionEnforcer) applySecurityFilters(decision *AccessDecision, req *AccessRequest, user *User, policies []*DataAccessPolicy) {
	// Apply row-level filters
	if pe.config.EnableRowLevelSecurity {
		decision.RowFilters = pe.generateRowFilters(req, user, policies)
		if len(decision.RowFilters) > 0 && req.Query != "" {
			decision.ModifiedQuery = pe.applyRowFiltersToQuery(req.Query, decision.RowFilters)
		}
	}

	// Apply column masking
	if pe.config.EnableColumnLevelSecurity {
		decision.ColumnMasking = pe.generateColumnMasking(req, user, policies)
	}

	// Set compliance flags
	decision.ComplianceFlags = pe.determineComplianceFlags(req, user, policies)
}

// generateRowFilters generates row-level security filters
func (pe *PermissionEnforcer) generateRowFilters(req *AccessRequest, user *User, policies []*DataAccessPolicy) []string {
	var filters []string

	for _, policy := range policies {
		for _, rls := range policy.RowLevelFilters {
			if rls.IsActive {
				// Replace parameters with actual values
				filter := pe.replaceFilterParameters(rls.Condition, user, req)
				filters = append(filters, filter)
			}
		}
	}

	return filters
}

// generateColumnMasking generates column masking rules
func (pe *PermissionEnforcer) generateColumnMasking(req *AccessRequest, user *User, policies []*DataAccessPolicy) []ColumnMaskingRule {
	var maskingRules []ColumnMaskingRule

	for _, policy := range policies {
		for _, maskRule := range policy.ColumnMasking {
			if maskRule.IsActive && pe.evaluateConditions(maskRule.Conditions, req, user) {
				maskingRules = append(maskingRules, maskRule)
			}
		}
	}

	return maskingRules
}

// Helper methods

func (pe *PermissionEnforcer) validateQuery(queryInfo *QueryInfo, req *AccessRequest) error {
	// Add query validation logic
	// Check for SQL injection patterns, unauthorized operations, etc.
	return nil
}

func (pe *PermissionEnforcer) replaceFilterParameters(filter string, user *User, req *AccessRequest) string {
	// Replace placeholders like {user_id}, {user_department}, etc.
	result := strings.ReplaceAll(filter, "{user_id}", fmt.Sprintf("'%s'", user.ID))
	result = strings.ReplaceAll(result, "{username}", fmt.Sprintf("'%s'", user.Username))
	
	// Add more parameter replacements as needed
	return result
}

func (pe *PermissionEnforcer) applyRowFiltersToQuery(originalQuery string, filters []string) string {
	if len(filters) == 0 {
		return originalQuery
	}

	// Simplified query modification - in production, use proper SQL parser
	filterClause := strings.Join(filters, " AND ")
	
	// Add WHERE clause or append to existing WHERE
	if strings.Contains(strings.ToUpper(originalQuery), "WHERE") {
		return strings.ReplaceAll(originalQuery, " WHERE ", fmt.Sprintf(" WHERE (%s) AND ", filterClause))
	} else {
		// Add WHERE clause
		return fmt.Sprintf("%s WHERE %s", originalQuery, filterClause)
	}
}

func (pe *PermissionEnforcer) determineComplianceFlags(req *AccessRequest, user *User, policies []*DataAccessPolicy) []string {
	var flags []string

	// Check for GDPR compliance requirements
	for _, policy := range policies {
		if policy.DataClassification == ClassificationConfidential || policy.DataClassification == ClassificationRestricted {
			flags = append(flags, "GDPR")
		}
	}

	// Add HIPAA flag if healthcare data is accessed
	if req.Database == "healthcare" || strings.Contains(req.Database, "medical") {
		flags = append(flags, "HIPAA")
	}

	// Add PCI flag if payment data is accessed
	if strings.Contains(req.Database, "payment") || strings.Contains(req.Table, "credit_card") {
		flags = append(flags, "PCI_DSS")
	}

	return flags
}

func (pe *PermissionEnforcer) generateCacheKey(req *AccessRequest, userID string) string {
	return fmt.Sprintf("perm_%s_%s_%s_%s", userID, req.Database, req.Table, req.Operation)
}

func (pe *PermissionEnforcer) auditAccessDecision(req *AccessRequest, user *User, decision *AccessDecision, duration time.Duration) {
	pe.rbac.accessControl.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventAccessGranted,
		Timestamp:   time.Now(),
		UserID:      user.ID,
		Username:    user.Username,
		SessionID:   req.SessionID,
		IPAddress:   req.IPAddress,
		UserAgent:   req.UserAgent,
		Resource:    fmt.Sprintf("%s.%s", req.Database, req.Table),
		Action:      string(req.Operation),
		Result:      AuditResultSuccess,
		Description: fmt.Sprintf("Data access %s", map[bool]string{true: "granted", false: "denied"}[decision.Allowed]),
		Details: map[string]interface{}{
			"database":            req.Database,
			"table":               req.Table,
			"columns":             req.Columns,
			"operation":           req.Operation,
			"allowed":             decision.Allowed,
			"denied_reason":       decision.DeniedReason,
			"applied_policies":    decision.AppliedPolicies,
			"row_filters_applied": len(decision.RowFilters) > 0,
			"column_masking_applied": len(decision.ColumnMasking) > 0,
			"compliance_flags":    decision.ComplianceFlags,
			"decision_time_ms":    duration.Milliseconds(),
		},
	})
}

// QueryInfo represents analyzed query information
type QueryInfo struct {
	Operation    DatabaseOperation `json:"operation"`
	Tables       []string          `json:"tables"`
	Columns      []string          `json:"columns"`
	Conditions   []string          `json:"conditions"`
	IsValid      bool              `json:"is_valid"`
	RiskLevel    string            `json:"risk_level"`
}

// AnalyzeQuery analyzes a SQL query for security purposes
func (qa *QueryAnalyzer) AnalyzeQuery(query string) (*QueryInfo, error) {
	qa.mu.Lock()
	defer qa.mu.Unlock()

	// Simplified query analysis - in production, use proper SQL parser
	queryUpper := strings.ToUpper(strings.TrimSpace(query))
	
	info := &QueryInfo{
		IsValid:   true,
		RiskLevel: "low",
	}

	// Determine operation
	switch {
	case strings.HasPrefix(queryUpper, "SELECT"):
		info.Operation = OperationSelect
	case strings.HasPrefix(queryUpper, "INSERT"):
		info.Operation = OperationInsert
		info.RiskLevel = "medium"
	case strings.HasPrefix(queryUpper, "UPDATE"):
		info.Operation = OperationUpdate
		info.RiskLevel = "medium"
	case strings.HasPrefix(queryUpper, "DELETE"):
		info.Operation = OperationDelete
		info.RiskLevel = "high"
	case strings.HasPrefix(queryUpper, "DROP"), strings.HasPrefix(queryUpper, "TRUNCATE"):
		info.Operation = OperationDrop
		info.RiskLevel = "critical"
	default:
		info.IsValid = false
		return info, fmt.Errorf("unsupported or unrecognized query operation")
	}

	// Basic validation for malicious patterns
	suspiciousPatterns := []string{
		"UNION", "EXEC", "EXECUTE", "SP_", "XP_", "-- ", "/*", "*/",
		"SCRIPT", "JAVASCRIPT", "VBSCRIPT", "ONLOAD", "ONERROR",
	}

	for _, pattern := range suspiciousPatterns {
		if strings.Contains(queryUpper, pattern) {
			info.RiskLevel = "critical"
			info.IsValid = false
			return info, fmt.Errorf("query contains potentially malicious pattern: %s", pattern)
		}
	}

	return info, nil
}