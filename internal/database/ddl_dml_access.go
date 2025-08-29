package database

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// SecurityServiceInterface defines the interface for security service operations
type SecurityServiceInterface interface {
	LogSecurityEvent(ctx context.Context, event interface{}) error
}

// DDLDMLAccessController provides fine-grained access control for DDL and DML operations
type DDLDMLAccessController struct {
	rbacManager     *RBACManager
	securityService SecurityServiceInterface
	config          *DDLDMLAccessConfig
	// Row-level security policies
	rowLevelPolicies map[string]*RowLevelSecurityPolicy
	// Data ownership tracking
	dataOwnershipRules map[string]*DataOwnershipRule
}

// DDLDMLAccessConfig configures DDL/DML access control
type DDLDMLAccessConfig struct {
	EnableDDLAccessControl bool          `yaml:"enable_ddl_access_control"`
	EnableDMLAccessControl bool          `yaml:"enable_dml_access_control"`
	EnableRowLevelSecurity bool          `yaml:"enable_row_level_security"`
	EnableDataOwnership    bool          `yaml:"enable_data_ownership"`
	EnableQueryAudit       bool          `yaml:"enable_query_audit"`
	DefaultCustomerRole    string        `yaml:"default_customer_role"`
	RestrictedOperations   []string      `yaml:"restricted_operations"`
	QueryTimeout           time.Duration `yaml:"query_timeout"`
	MaxRowsPerQuery        int           `yaml:"max_rows_per_query"`
	AuditRetentionPeriod   time.Duration `yaml:"audit_retention_period"`
}

// RowLevelSecurityPolicy defines row-level security rules
type RowLevelSecurityPolicy struct {
	ID          string                      `json:"id"`
	Name        string                      `json:"name"`
	Description string                      `json:"description"`
	Table       string                      `json:"table"`
	Column      string                      `json:"column"`
	Operator    string                      `json:"operator"` // =, !=, IN, NOT IN, etc.
	ValueSource RowLevelSecurityValueSource `json:"value_source"`
	Value       string                      `json:"value,omitempty"`
	IsActive    bool                        `json:"is_active"`
	CreatedAt   time.Time                   `json:"created_at"`
}

// RowLevelSecurityValueSource defines how to get the value for RLS
type RowLevelSecurityValueSource string

const (
	ValueSourceUserID        RowLevelSecurityValueSource = "user_id"
	ValueSourceUserRole      RowLevelSecurityValueSource = "user_role"
	ValueSourceUserAttribute RowLevelSecurityValueSource = "user_attribute"
	ValueSourceSession       RowLevelSecurityValueSource = "session"
	ValueSourceStatic        RowLevelSecurityValueSource = "static"
	ValueSourceFunction      RowLevelSecurityValueSource = "function"
)

// DataOwnershipRule defines data ownership rules
type DataOwnershipRule struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Table         string            `json:"table"`
	OwnerColumn   string            `json:"owner_column"`
	OwnershipType DataOwnershipType `json:"ownership_type"`
	AccessLevels  []DataAccessLevel `json:"access_levels"`
	InheritFrom   []string          `json:"inherit_from,omitempty"`
	IsActive      bool              `json:"is_active"`
	CreatedAt     time.Time         `json:"created_at"`
}

// DataOwnershipType defines the type of data ownership
type DataOwnershipType string

const (
	OwnershipTypeSingleUser   DataOwnershipType = "single_user"  // One user owns the data
	OwnershipTypeShared       DataOwnershipType = "shared"       // Multiple users can own data
	OwnershipTypeHierarchical DataOwnershipType = "hierarchical" // Hierarchical ownership
	OwnershipTypeRoleBased    DataOwnershipType = "role_based"   // Role-based ownership
)

// DataAccessLevel defines access levels for data ownership
type DataAccessLevel struct {
	Role             string `json:"role"`
	Access           string `json:"access"` // read, write, delete, admin
	Scope            string `json:"scope"`  // own, team, organization, all
	RequiresApproval bool   `json:"requires_approval"`
}

// DDLDMLOperation represents a DDL/DML operation request
type DDLDMLOperation struct {
	UserID     string                 `json:"user_id"`
	SessionID  string                 `json:"session_id"`
	Operation  string                 `json:"operation"` // SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, DROP
	Table      string                 `json:"table"`
	Query      string                 `json:"query"`
	Parameters map[string]interface{} `json:"parameters,omitempty"`
	Context    map[string]string      `json:"context,omitempty"`
	Timestamp  time.Time              `json:"timestamp"`
}

// DDLDMLAccessResult represents the result of access control evaluation
type DDLDMLAccessResult struct {
	Allowed          bool     `json:"allowed"`
	Reason           string   `json:"reason,omitempty"`
	Restrictions     []string `json:"restrictions,omitempty"`
	ModifiedQuery    string   `json:"modified_query,omitempty"`
	AuditRequired    bool     `json:"audit_required"`
	ApprovalRequired bool     `json:"approval_required"`
	RiskLevel        string   `json:"risk_level"`
	Suggestions      []string `json:"suggestions,omitempty"`
}

// NewDDLDMLAccessController creates a new DDL/DML access controller
func NewDDLDMLAccessController(rbacManager *RBACManager, securityService SecurityServiceInterface, config *DDLDMLAccessConfig) *DDLDMLAccessController {
	if config == nil {
		config = DefaultDDLDMLAccessConfig()
	}

	return &DDLDMLAccessController{
		rbacManager:        rbacManager,
		securityService:    securityService,
		config:             config,
		rowLevelPolicies:   make(map[string]*RowLevelSecurityPolicy),
		dataOwnershipRules: make(map[string]*DataOwnershipRule),
	}
}

// DefaultDDLDMLAccessConfig returns default configuration for DDL/DML access control
func DefaultDDLDMLAccessConfig() *DDLDMLAccessConfig {
	return &DDLDMLAccessConfig{
		EnableDDLAccessControl: true,
		EnableDMLAccessControl: true,
		EnableRowLevelSecurity: true,
		EnableDataOwnership:    true,
		EnableQueryAudit:       true,
		DefaultCustomerRole:    "customer",
		RestrictedOperations:   []string{"DROP", "ALTER", "TRUNCATE", "DELETE"},
		QueryTimeout:           30 * time.Second,
		MaxRowsPerQuery:        1000,
		AuditRetentionPeriod:   90 * 24 * time.Hour,
	}
}

// EvaluateAccess evaluates access control for a DDL/DML operation
func (ddlac *DDLDMLAccessController) EvaluateAccess(ctx context.Context, op *DDLDMLOperation) (*DDLDMLAccessResult, error) {
	result := &DDLDMLAccessResult{
		Allowed:      false,
		Restrictions: []string{},
		Suggestions:  []string{},
	}

	// Get user information
	user, err := ddlac.rbacManager.accessControl.GetUserByID(op.UserID)
	if err != nil {
		result.Reason = "User not found"
		return result, nil
	}

	// Check if user is active
	if user.Status != UserStatusActive {
		result.Reason = fmt.Sprintf("User account is %s", user.Status)
		return result, nil
	}

	// Evaluate based on operation type
	switch strings.ToUpper(op.Operation) {
	case "SELECT":
		return ddlac.evaluateSelectAccess(ctx, op, user)
	case "INSERT":
		return ddlac.evaluateInsertAccess(ctx, op, user)
	case "UPDATE":
		return ddlac.evaluateUpdateAccess(ctx, op, user)
	case "DELETE":
		return ddlac.evaluateDeleteAccess(ctx, op, user)
	case "CREATE":
		return ddlac.evaluateCreateAccess(ctx, op, user)
	case "ALTER":
		return ddlac.evaluateAlterAccess(ctx, op, user)
	case "DROP":
		return ddlac.evaluateDropAccess(ctx, op, user)
	default:
		result.Reason = "Unsupported operation"
		return result, nil
	}
}

// evaluateSelectAccess evaluates access for SELECT operations
func (ddlac *DDLDMLAccessController) evaluateSelectAccess(ctx context.Context, op *DDLDMLOperation, user *User) (*DDLDMLAccessResult, error) {
	result := &DDLDMLAccessResult{
		Allowed:      false,
		Restrictions: []string{},
		Suggestions:  []string{},
	}

	// Check basic SELECT permission
	hasPermission, err := ddlac.rbacManager.CheckPermission(ctx, user.ID, "query:select")
	if err != nil {
		result.Reason = "Permission check failed"
		return result, err
	}

	if !hasPermission {
		result.Reason = "No SELECT permission"
		result.Suggestions = append(result.Suggestions, "Request SELECT permission from administrator")
		return result, nil
	}

	// Check for restricted operations
	if ddlac.isRestrictedOperation("SELECT") {
		result.Reason = "SELECT operation is restricted"
		result.Suggestions = append(result.Suggestions, "Contact administrator for access to restricted operations")
		return result, nil
	}

	// Apply row-level security if enabled
	if ddlac.config.EnableRowLevelSecurity {
		modifiedQuery, restrictions := ddlac.applyRowLevelSecurity(op, user)
		if modifiedQuery != "" {
			result.ModifiedQuery = modifiedQuery
			result.Restrictions = append(result.Restrictions, restrictions...)
			result.AuditRequired = true
		}
	}

	// Apply data ownership checks
	if ddlac.config.EnableDataOwnership {
		ownershipResult := ddlac.checkDataOwnership(op, user)
		if !ownershipResult.Allowed {
			result.Reason = ownershipResult.Reason
			result.Suggestions = append(result.Suggestions, ownershipResult.Suggestions...)
			return result, nil
		}
	}

	result.Allowed = true
	result.RiskLevel = ddlac.assessRiskLevel(op, user, "SELECT")

	return result, nil
}

// evaluateInsertAccess evaluates access for INSERT operations
func (ddlac *DDLDMLAccessController) evaluateInsertAccess(ctx context.Context, op *DDLDMLOperation, user *User) (*DDLDMLAccessResult, error) {
	result := &DDLDMLAccessResult{
		Allowed:      false,
		Restrictions: []string{},
		Suggestions:  []string{},
	}

	// Check INSERT permission
	hasPermission, err := ddlac.rbacManager.CheckPermission(ctx, user.ID, "query:insert")
	if err != nil {
		result.Reason = "Permission check failed"
		return result, err
	}

	if !hasPermission {
		result.Reason = "No INSERT permission"
		result.Suggestions = append(result.Suggestions, "Request INSERT permission from administrator")
		return result, nil
	}

	// Check for restricted operations
	if ddlac.isRestrictedOperation("INSERT") {
		result.Reason = "INSERT operation is restricted"
		result.Suggestions = append(result.Suggestions, "Contact administrator for access to restricted operations")
		return result, nil
	}

	// For customers, enforce strict ownership rules
	if ddlac.isCustomerUser(user) {
		if !ddlac.canInsertOwnData(op, user) {
			result.Reason = "Customers can only insert data they own"
			result.Suggestions = append(result.Suggestions, "Use applications that automatically set ownership fields")
			return result, nil
		}
		result.AuditRequired = true
		result.ApprovalRequired = ddlac.requiresApproval(op, user)
	}

	result.Allowed = true
	result.RiskLevel = ddlac.assessRiskLevel(op, user, "INSERT")

	return result, nil
}

// evaluateUpdateAccess evaluates access for UPDATE operations
func (ddlac *DDLDMLAccessController) evaluateUpdateAccess(ctx context.Context, op *DDLDMLOperation, user *User) (*DDLDMLAccessResult, error) {
	result := &DDLDMLAccessResult{
		Allowed:      false,
		Restrictions: []string{},
		Suggestions:  []string{},
	}

	// Check UPDATE permission
	hasPermission, err := ddlac.rbacManager.CheckPermission(ctx, user.ID, "query:update")
	if err != nil {
		result.Reason = "Permission check failed"
		return result, err
	}

	if !hasPermission {
		result.Reason = "No UPDATE permission"
		result.Suggestions = append(result.Suggestions, "Request UPDATE permission from administrator")
		return result, nil
	}

	// Check for restricted operations
	if ddlac.isRestrictedOperation("UPDATE") {
		result.Reason = "UPDATE operation is restricted"
		result.Suggestions = append(result.Suggestions, "Contact administrator for access to restricted operations")
		return result, nil
	}

	// For customers, enforce strict ownership rules
	if ddlac.isCustomerUser(user) {
		if !ddlac.canUpdateOwnData(op, user) {
			result.Reason = "Customers can only update data they own"
			result.Suggestions = append(result.Suggestions, "Use applications that enforce ownership constraints")
			return result, nil
		}
		result.AuditRequired = true
		result.ApprovalRequired = ddlac.requiresApproval(op, user)
	}

	result.Allowed = true
	result.RiskLevel = ddlac.assessRiskLevel(op, user, "UPDATE")

	return result, nil
}

// evaluateDeleteAccess evaluates access for DELETE operations
func (ddlac *DDLDMLAccessController) evaluateDeleteAccess(ctx context.Context, op *DDLDMLOperation, user *User) (*DDLDMLAccessResult, error) {
	result := &DDLDMLAccessResult{
		Allowed:      false,
		Restrictions: []string{},
		Suggestions:  []string{},
	}

	// DELETE is typically highly restricted
	if ddlac.isRestrictedOperation("DELETE") {
		result.Reason = "DELETE operation is restricted"
		result.Suggestions = append(result.Suggestions, "Contact administrator - DELETE operations require special approval")
		return result, nil
	}

	// Check DELETE permission
	hasPermission, err := ddlac.rbacManager.CheckPermission(ctx, user.ID, "query:delete")
	if err != nil {
		result.Reason = "Permission check failed"
		return result, err
	}

	if !hasPermission {
		result.Reason = "No DELETE permission"
		result.Suggestions = append(result.Suggestions, "Request DELETE permission from administrator")
		return result, nil
	}

	// For customers, DELETE is usually not allowed
	if ddlac.isCustomerUser(user) {
		result.Reason = "DELETE operations not allowed for customers"
		result.Suggestions = append(result.Suggestions, "Use data archiving or soft delete through applications")
		return result, nil
	}

	// Apply data ownership checks
	if ddlac.config.EnableDataOwnership {
		ownershipResult := ddlac.checkDataOwnership(op, user)
		if !ownershipResult.Allowed {
			result.Reason = ownershipResult.Reason
			result.Suggestions = append(result.Suggestions, ownershipResult.Suggestions...)
			return result, nil
		}
	}

	result.Allowed = true
	result.AuditRequired = true
	result.ApprovalRequired = true
	result.RiskLevel = "high"

	return result, nil
}

// evaluateCreateAccess evaluates access for CREATE operations
func (ddlac *DDLDMLAccessController) evaluateCreateAccess(ctx context.Context, op *DDLDMLOperation, user *User) (*DDLDMLAccessResult, error) {
	result := &DDLDMLAccessResult{
		Allowed:      false,
		Restrictions: []string{},
		Suggestions:  []string{},
	}

	// CREATE is typically admin-only
	if ddlac.isRestrictedOperation("CREATE") {
		result.Reason = "CREATE operation is restricted"
		result.Suggestions = append(result.Suggestions, "Contact database administrator for schema changes")
		return result, nil
	}

	// Check schema modification permission
	hasPermission, err := ddlac.rbacManager.CheckPermission(ctx, user.ID, "schema:modify")
	if err != nil {
		result.Reason = "Permission check failed"
		return result, err
	}

	if !hasPermission {
		result.Reason = "No schema modification permission"
		result.Suggestions = append(result.Suggestions, "Request schema modification permission from administrator")
		return result, nil
	}

	// For customers, CREATE is not allowed
	if ddlac.isCustomerUser(user) {
		result.Reason = "Schema modification not allowed for customers"
		result.Suggestions = append(result.Suggestions, "Request schema changes through administrator")
		return result, nil
	}

	result.Allowed = true
	result.AuditRequired = true
	result.ApprovalRequired = true
	result.RiskLevel = "critical"

	return result, nil
}

// evaluateAlterAccess evaluates access for ALTER operations
func (ddlac *DDLDMLAccessController) evaluateAlterAccess(ctx context.Context, op *DDLDMLOperation, user *User) (*DDLDMLAccessResult, error) {
	result := &DDLDMLAccessResult{
		Allowed:      false,
		Restrictions: []string{},
		Suggestions:  []string{},
	}

	// ALTER is highly restricted
	if ddlac.isRestrictedOperation("ALTER") {
		result.Reason = "ALTER operation is restricted"
		result.Suggestions = append(result.Suggestions, "Contact database administrator - schema changes require approval")
		return result, nil
	}

	// Check schema modification permission
	hasPermission, err := ddlac.rbacManager.CheckPermission(ctx, user.ID, "schema:modify")
	if err != nil {
		result.Reason = "Permission check failed"
		return result, err
	}

	if !hasPermission {
		result.Reason = "No schema modification permission"
		result.Suggestions = append(result.Suggestions, "Request schema modification permission from administrator")
		return result, nil
	}

	// For customers, ALTER is not allowed
	if ddlac.isCustomerUser(user) {
		result.Reason = "Schema modification not allowed for customers"
		result.Suggestions = append(result.Suggestions, "Request schema changes through administrator")
		return result, nil
	}

	result.Allowed = true
	result.AuditRequired = true
	result.ApprovalRequired = true
	result.RiskLevel = "critical"

	return result, nil
}

// evaluateDropAccess evaluates access for DROP operations
func (ddlac *DDLDMLAccessController) evaluateDropAccess(ctx context.Context, op *DDLDMLOperation, user *User) (*DDLDMLAccessResult, error) {
	result := &DDLDMLAccessResult{
		Allowed:      false,
		Restrictions: []string{},
		Suggestions:  []string{},
	}

	// DROP is extremely restricted
	if ddlac.isRestrictedOperation("DROP") {
		result.Reason = "DROP operation is restricted"
		result.Suggestions = append(result.Suggestions, "DROP operations are not allowed - contact system administrator")
		return result, nil
	}

	// Check admin permission
	hasPermission, err := ddlac.rbacManager.CheckPermission(ctx, user.ID, "system:admin")
	if err != nil {
		result.Reason = "Permission check failed"
		return result, err
	}

	if !hasPermission {
		result.Reason = "No system admin permission"
		result.Suggestions = append(result.Suggestions, "DROP operations require system administrator privileges")
		return result, nil
	}

	result.Allowed = true
	result.AuditRequired = true
	result.ApprovalRequired = true
	result.RiskLevel = "critical"

	return result, nil
}

// Helper methods

func (ddlac *DDLDMLAccessController) isRestrictedOperation(operation string) bool {
	for _, restricted := range ddlac.config.RestrictedOperations {
		if strings.EqualFold(restricted, operation) {
			return true
		}
	}
	return false
}

func (ddlac *DDLDMLAccessController) isCustomerUser(user *User) bool {
	for _, role := range user.Roles {
		if role == ddlac.config.DefaultCustomerRole {
			return true
		}
	}
	return false
}

func (ddlac *DDLDMLAccessController) canInsertOwnData(op *DDLDMLOperation, user *User) bool {
	// Check if the operation includes ownership fields
	// This is a simplified implementation - in practice, you'd parse the SQL
	return strings.Contains(strings.ToLower(op.Query), "user_id") ||
		strings.Contains(strings.ToLower(op.Query), "customer_id") ||
		strings.Contains(strings.ToLower(op.Query), "owner_id")
}

func (ddlac *DDLDMLAccessController) canUpdateOwnData(op *DDLDMLOperation, user *User) bool {
	// Check if the operation includes WHERE clause with ownership
	// This is a simplified implementation - in practice, you'd parse the SQL
	query := strings.ToLower(op.Query)
	return strings.Contains(query, "where") &&
		(strings.Contains(query, "user_id") ||
			strings.Contains(query, "customer_id") ||
			strings.Contains(query, "owner_id"))
}

func (ddlac *DDLDMLAccessController) requiresApproval(op *DDLDMLOperation, user *User) bool {
	// High-risk operations require approval
	if ddlac.isRestrictedOperation(op.Operation) {
		return true
	}

	// Large updates might require approval
	if strings.Contains(strings.ToLower(op.Query), "where") == false {
		return true // UPDATE without WHERE is risky
	}

	return false
}

func (ddlac *DDLDMLAccessController) assessRiskLevel(op *DDLDMLOperation, user *User, operation string) string {
	riskLevel := "low"

	// High risk for restricted operations
	if ddlac.isRestrictedOperation(operation) {
		riskLevel = "high"
	}

	// Critical risk for DDL operations
	if operation == "CREATE" || operation == "ALTER" || operation == "DROP" {
		riskLevel = "critical"
	}

	// Medium risk for customers
	if ddlac.isCustomerUser(user) {
		if riskLevel == "low" {
			riskLevel = "medium"
		}
	}

	// High risk for operations without WHERE clause (for UPDATE/DELETE)
	if (operation == "UPDATE" || operation == "DELETE") &&
		!strings.Contains(strings.ToLower(op.Query), "where") {
		riskLevel = "high"
	}

	return riskLevel
}

func (ddlac *DDLDMLAccessController) applyRowLevelSecurity(op *DDLDMLOperation, user *User) (string, []string) {
	// This is a simplified implementation
	// In practice, you'd parse the SQL and inject RLS conditions
	restrictions := []string{}

	for _, policy := range ddlac.rowLevelPolicies {
		if policy.Table == op.Table && policy.IsActive {
			restrictions = append(restrictions, fmt.Sprintf("RLS policy applied: %s", policy.Name))
		}
	}

	if len(restrictions) > 0 {
		// Modify query to include RLS conditions
		modifiedQuery := ddlac.injectRLSConditions(op.Query, user)
		return modifiedQuery, restrictions
	}

	return "", restrictions
}

func (ddlac *DDLDMLAccessController) injectRLSConditions(query string, user *User) string {
	// This is a simplified implementation
	// In practice, you'd use a proper SQL parser
	if !strings.Contains(strings.ToLower(query), "where") {
		return query + fmt.Sprintf(" WHERE user_id = '%s'", user.ID)
	}
	return strings.Replace(query, " WHERE ", fmt.Sprintf(" WHERE user_id = '%s' AND ", user.ID), 1)
}

func (ddlac *DDLDMLAccessController) checkDataOwnership(op *DDLDMLOperation, user *User) *DDLDMLAccessResult {
	result := &DDLDMLAccessResult{
		Allowed:     true,
		Suggestions: []string{},
	}

	// Check ownership rules for the table
	rule, exists := ddlac.dataOwnershipRules[op.Table]
	if !exists {
		return result // No ownership rules, allow
	}

	if !rule.IsActive {
		return result
	}

	// Check if user has appropriate access level
	userHasAccess := false
	for _, accessLevel := range rule.AccessLevels {
		for _, userRole := range user.Roles {
			if userRole == accessLevel.Role {
				userHasAccess = true
				break
			}
		}
		if userHasAccess {
			break
		}
	}

	if !userHasAccess {
		result.Allowed = false
		result.Reason = "No ownership-based access to this data"
		result.Suggestions = append(result.Suggestions, "Request access from data owner or administrator")
	}

	return result
}

// AddRowLevelSecurityPolicy adds a new RLS policy
func (ddlac *DDLDMLAccessController) AddRowLevelSecurityPolicy(policy *RowLevelSecurityPolicy) {
	ddlac.rowLevelPolicies[policy.ID] = policy
}

// AddDataOwnershipRule adds a new data ownership rule
func (ddlac *DDLDMLAccessController) AddDataOwnershipRule(rule *DataOwnershipRule) {
	ddlac.dataOwnershipRules[rule.ID] = rule
}

// AuditOperation logs the DDL/DML operation for compliance
func (ddlac *DDLDMLAccessController) AuditOperation(ctx context.Context, op *DDLDMLOperation, result *DDLDMLAccessResult) {
	if !ddlac.config.EnableQueryAudit {
		return
	}

	// Log to security service
	if ddlac.securityService != nil {
		// Create a generic event map for security logging
		event := map[string]interface{}{
			"type":        "data.query",
			"user_id":     op.UserID,
			"session_id":  op.SessionID,
			"resource":    fmt.Sprintf("table:%s", op.Table),
			"action":      op.Operation,
			"description": fmt.Sprintf("%s operation on %s", op.Operation, op.Table),
			"severity":    "low",
			"result":      "success",
			"details": map[string]interface{}{
				"operation":         op.Operation,
				"table":             op.Table,
				"query_length":      len(op.Query),
				"access_allowed":    result.Allowed,
				"risk_level":        result.RiskLevel,
				"audit_required":    result.AuditRequired,
				"approval_required": result.ApprovalRequired,
				"restrictions":      result.Restrictions,
			},
		}

		if !result.Allowed {
			event["type"] = "authz.access.denied"
			event["severity"] = "medium"
		} else if result.RiskLevel == "high" || result.RiskLevel == "critical" {
			event["severity"] = "high"
		}

		ddlac.securityService.LogSecurityEvent(ctx, event)
	}
}
