package database

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// UniversalQuery represents a database-agnostic query interface
type UniversalQuery struct {
	// Query type
	Operation QueryOperation `json:"operation"`

	// Collection/Table name
	Collection string `json:"collection"`

	// SELECT operations
	Fields []string `json:"fields,omitempty"`

	// WHERE conditions
	Where []QueryCondition `json:"where,omitempty"`

	// JOIN operations (SQL only)
	Joins []QueryJoin `json:"joins,omitempty"`

	// ORDER BY
	OrderBy []QueryOrderBy `json:"order_by,omitempty"`

	// Pagination
	Limit  *int64 `json:"limit,omitempty"`
	Offset *int64 `json:"offset,omitempty"`

	// GROUP BY (SQL only)
	GroupBy []string `json:"group_by,omitempty"`

	// HAVING conditions (SQL only)
	Having []QueryCondition `json:"having,omitempty"`

	// INSERT/UPDATE data
	Data map[string]interface{} `json:"data,omitempty"`

	// Aggregation pipeline (NoSQL)
	Pipeline []map[string]interface{} `json:"pipeline,omitempty"`

	// Raw query override
	RawQuery string `json:"raw_query,omitempty"`
}

// QueryOperation defines the type of operation
type QueryOperation string

const (
	OpSelect      QueryOperation = "select"
	OpInsert      QueryOperation = "insert"
	OpUpdate      QueryOperation = "update"
	OpDelete      QueryOperation = "delete"
	OpCount       QueryOperation = "count"
	OpAggregate   QueryOperation = "aggregate"
	OpCreateTable QueryOperation = "create_table"
	OpDropTable   QueryOperation = "drop_table"
)

// QueryCondition represents a WHERE or HAVING condition
type QueryCondition struct {
	Field    string        `json:"field"`
	Operator QueryOperator `json:"operator"`
	Value    interface{}   `json:"value"`
	Values   []interface{} `json:"values,omitempty"` // For IN, NOT IN operations

	// Logical operators
	And []QueryCondition `json:"and,omitempty"`
	Or  []QueryCondition `json:"or,omitempty"`
}

// QueryOperator defines comparison operators
type QueryOperator string

const (
	OpEqual              QueryOperator = "eq"       // =, ==
	OpNotEqual           QueryOperator = "ne"       // !=, <>
	OpGreaterThan        QueryOperator = "gt"       // >
	OpGreaterThanOrEqual QueryOperator = "gte"      // >=
	OpLessThan           QueryOperator = "lt"       // <
	OpLessThanOrEqual    QueryOperator = "lte"      // <=
	OpLike               QueryOperator = "like"     // LIKE, regex
	OpNotLike            QueryOperator = "nlike"    // NOT LIKE
	OpIn                 QueryOperator = "in"       // IN
	OpNotIn              QueryOperator = "nin"      // NOT IN
	OpExists             QueryOperator = "exists"   // EXISTS, field presence
	OpNotExists          QueryOperator = "nexists"  // NOT EXISTS
	OpNull               QueryOperator = "null"     // IS NULL
	OpNotNull            QueryOperator = "nnull"    // IS NOT NULL
	OpContains           QueryOperator = "contains" // Array contains (NoSQL)
	OpStartsWith         QueryOperator = "starts"   // String starts with
	OpEndsWith           QueryOperator = "ends"     // String ends with
)

// QueryJoin represents a SQL JOIN operation
type QueryJoin struct {
	Type       JoinType `json:"type"`
	Table      string   `json:"table"`
	LeftField  string   `json:"left_field"`
	RightField string   `json:"right_field"`
}

// JoinType defines SQL join types
type JoinType string

const (
	InnerJoin JoinType = "inner"
	LeftJoin  JoinType = "left"
	RightJoin JoinType = "right"
	FullJoin  JoinType = "full"
)

// QueryOrderBy represents ORDER BY clause
type QueryOrderBy struct {
	Field     string        `json:"field"`
	Direction SortDirection `json:"direction"`
}

// SortDirection defines sort direction
type SortDirection string

const (
	Asc  SortDirection = "asc"
	Desc SortDirection = "desc"
)

// SQLInjectionDetector provides SQL injection protection
type SQLInjectionDetector struct {
	// Patterns for detecting SQL injection attempts
	sqlInjectionPatterns []*regexp.Regexp
	// Keywords that are suspicious in SQL contexts
	suspiciousKeywords []string
}

// NewSQLInjectionDetector creates a new SQL injection detector
func NewSQLInjectionDetector() *SQLInjectionDetector {
	detector := &SQLInjectionDetector{
		suspiciousKeywords: []string{
			"union", "select", "insert", "update", "delete", "drop", "alter", "create",
			"exec", "execute", "script", "javascript", "vbscript", "onload", "onerror",
			"eval", "alert", "document", "window", "location", "cookie", "session",
			"password", "admin", "root", "system", "information_schema", "sys",
		},
	}

	// Compile regex patterns for common SQL injection attacks
	patterns := []string{
		// Basic SQL injection patterns
		`;\s*--`,                              // Semicolon followed by comment
		`;\s*/\*.*?\*/`,                       // Semicolon followed by block comment
		`\bUNION\b.*?\bSELECT\b`,              // UNION SELECT
		`\bOR\b\s+\d+\s*=\s*\d+`,              // OR 1=1 type patterns
		`\bAND\b\s+\d+\s*=\s*\d+`,             // AND 1=1 type patterns
		`['"]\s*;\s*['"]`,                     // Quoted semicolon
		`['"]\s*OR\s+['"]\s*['"]\s*=\s*['"]`,  // OR 'x'='x'
		`['"]\s*AND\s+['"]\s*['"]\s*=\s*['"]`, // AND 'x'='x'
		`--\s*$`,                              // Line ending with comment
		`/\*.*?\*/`,                           // Block comments
		`\bEXEC\b`,                            // EXEC statements
		`\bXP_\w+\b`,                          // Extended stored procedures
		`\bSP_\w+\b`,                          // System stored procedures
		`['"]\s*;\s*DROP`,                     // Injection with DROP
		`['"]\s*;\s*DELETE`,                   // Injection with DELETE
		`['"]\s*;\s*UPDATE`,                   // Injection with UPDATE
		`['"]\s*;\s*INSERT`,                   // Injection with INSERT
		`\bINFORMATION_SCHEMA\b`,              // Information schema access
		`\bSYS\.\w+\b`,                        // System table access
		`['"]\s*;\s*SELECT`,                   // Injection with SELECT
		`\bHAVING\b\s+\d+\s*=\s*\d+`,          // HAVING 1=1
		`\bGROUP\s+BY\b\s+\d+`,                // GROUP BY with numbers
		`['"]\s*;\s*EXEC`,                     // Injection with EXEC
		`['"]\s*;\s*SHUTDOWN`,                 // Injection with SHUTDOWN
		`['"]\s*;\s*BACKUP`,                   // Injection with BACKUP
		`['"]\s*;\s*RESTORE`,                  // Injection with RESTORE
		`\bWAITFOR\b`,                         // WAITFOR statements
		`\bDELAY\b`,                           // DELAY statements
		`\bSLEEP\b`,                           // SLEEP statements
		`['"]\s*;\s*WAITFOR`,                  // Injection with WAITFOR
		`['"]\s*;\s*DELAY`,                    // Injection with DELAY
		`['"]\s*;\s*SLEEP`,                    // Injection with SLEEP
		`\bLOAD_FILE\b`,                       // File loading functions
		`\bINTO\s+OUTFILE\b`,                  // File writing
		`\bINTO\s+DUMPFILE\b`,                 // File dumping
		`['"]\s*;\s*LOAD_FILE`,                // Injection with LOAD_FILE
		`['"]\s*;\s*INTO\s+OUTFILE`,           // Injection with OUTFILE
		`['"]\s*;\s*INTO\s+DUMPFILE`,          // Injection with DUMPFILE
	}

	detector.sqlInjectionPatterns = make([]*regexp.Regexp, len(patterns))
	for i, pattern := range patterns {
		detector.sqlInjectionPatterns[i] = regexp.MustCompile(`(?i)` + pattern)
	}

	return detector
}

// DetectSQLInjection scans input for SQL injection patterns
func (sid *SQLInjectionDetector) DetectSQLInjection(input string) *InjectionDetectionResult {
	result := &InjectionDetectionResult{
		Input:          input,
		IsInjection:    false,
		RiskLevel:      InjectionRiskNone,
		DetectionRules: []string{},
		Suggestions:    []string{},
	}

	// Check for suspicious keywords
	inputLower := strings.ToLower(input)
	suspiciousFound := []string{}

	for _, keyword := range sid.suspiciousKeywords {
		if strings.Contains(inputLower, keyword) {
			suspiciousFound = append(suspiciousFound, keyword)
		}
	}

	// Check for SQL injection patterns
	for i, pattern := range sid.sqlInjectionPatterns {
		if pattern.MatchString(input) {
			result.IsInjection = true
			result.DetectionRules = append(result.DetectionRules, fmt.Sprintf("Pattern %d", i+1))

			// Determine risk level based on pattern
			switch {
			case strings.Contains(strings.ToLower(pattern.String()), "union"):
				result.RiskLevel = InjectionRiskHigh
			case strings.Contains(strings.ToLower(pattern.String()), "drop"):
				result.RiskLevel = InjectionRiskCritical
			case strings.Contains(strings.ToLower(pattern.String()), "exec"):
				result.RiskLevel = InjectionRiskHigh
			case strings.Contains(strings.ToLower(pattern.String()), "information_schema"):
				result.RiskLevel = InjectionRiskHigh
			default:
				if result.RiskLevel == InjectionRiskNone {
					result.RiskLevel = InjectionRiskMedium
				}
			}
		}
	}

	// Analyze suspicious keywords in context
	if len(suspiciousFound) > 0 {
		result.SuspiciousKeywords = suspiciousFound

		// If we have both suspicious keywords and patterns, increase risk
		if result.IsInjection {
			if result.RiskLevel < InjectionRiskHigh {
				result.RiskLevel = InjectionRiskHigh
			}
		} else if len(suspiciousFound) > 3 {
			// Many suspicious keywords might indicate injection
			result.IsInjection = true
			result.RiskLevel = InjectionRiskMedium
			result.DetectionRules = append(result.DetectionRules, "Multiple suspicious keywords")
		}
	}

	// Provide suggestions
	if result.IsInjection {
		result.Suggestions = append(result.Suggestions, "Use parameterized queries instead of string concatenation")
		result.Suggestions = append(result.Suggestions, "Validate and sanitize all user inputs")
		result.Suggestions = append(result.Suggestions, "Use prepared statements with bound parameters")
		result.Suggestions = append(result.Suggestions, "Implement input length limits")
		result.Suggestions = append(result.Suggestions, "Use allowlists for acceptable characters")
	}

	return result
}

// InjectionDetectionResult represents the result of SQL injection detection
type InjectionDetectionResult struct {
	Input              string             `json:"input"`
	IsInjection        bool               `json:"is_injection"`
	RiskLevel          InjectionRiskLevel `json:"risk_level"`
	DetectionRules     []string           `json:"detection_rules"`
	SuspiciousKeywords []string           `json:"suspicious_keywords,omitempty"`
	Suggestions        []string           `json:"suggestions,omitempty"`
}

// InjectionRiskLevel represents the risk level of detected injection
type InjectionRiskLevel string

const (
	InjectionRiskNone     InjectionRiskLevel = "none"
	InjectionRiskLow      InjectionRiskLevel = "low"
	InjectionRiskMedium   InjectionRiskLevel = "medium"
	InjectionRiskHigh     InjectionRiskLevel = "high"
	InjectionRiskCritical InjectionRiskLevel = "critical"
)

// UniversalQueryExecutor handles database-agnostic query execution
type UniversalQueryExecutor struct {
	provider             DatabaseProvider
	injectionDetector    *SQLInjectionDetector
	enableInjectionCheck bool
}

// NewUniversalQueryExecutor creates a new universal query executor
func NewUniversalQueryExecutor(provider DatabaseProvider) *UniversalQueryExecutor {
	return &UniversalQueryExecutor{
		provider:             provider,
		injectionDetector:    NewSQLInjectionDetector(),
		enableInjectionCheck: true,
	}
}

// NewUniversalQueryExecutorWithConfig creates a new universal query executor with configuration
func NewUniversalQueryExecutorWithConfig(provider DatabaseProvider, enableInjectionCheck bool) *UniversalQueryExecutor {
	return &UniversalQueryExecutor{
		provider:             provider,
		injectionDetector:    NewSQLInjectionDetector(),
		enableInjectionCheck: enableInjectionCheck,
	}
}

// Execute executes a universal query against the configured provider
func (uqe *UniversalQueryExecutor) Execute(ctx context.Context, query *UniversalQuery) (*QueryResult, error) {
	// Security check: Validate raw query for SQL injection
	if query.RawQuery != "" {
		if uqe.enableInjectionCheck {
			detectionResult := uqe.injectionDetector.DetectSQLInjection(query.RawQuery)
			if detectionResult.IsInjection {
				return nil, fmt.Errorf("SQL injection detected in raw query: %s (Risk: %s, Rules: %v)",
					detectionResult.Input, detectionResult.RiskLevel, detectionResult.DetectionRules)
			}
		}
		return uqe.provider.ExecuteQuery(ctx, query.RawQuery)
	}

	// Security check: Validate query parameters for SQL injection
	if uqe.enableInjectionCheck {
		if err := uqe.validateQueryForInjection(query); err != nil {
			return nil, fmt.Errorf("query validation failed: %w", err)
		}
	}

	// Translate universal query to provider-specific query
	translatedQuery, err := uqe.translateQuery(query)
	if err != nil {
		return nil, fmt.Errorf("failed to translate query: %w", err)
	}

	// Final security check on translated query
	if uqe.enableInjectionCheck {
		detectionResult := uqe.injectionDetector.DetectSQLInjection(translatedQuery)
		if detectionResult.IsInjection && detectionResult.RiskLevel >= InjectionRiskMedium {
			return nil, fmt.Errorf("translated query contains potential SQL injection: %s (Risk: %s)",
				detectionResult.Input, detectionResult.RiskLevel)
		}
	}

	// Execute translated query
	return uqe.provider.ExecuteQuery(ctx, translatedQuery)
}

// validateQueryForInjection validates query parameters for potential SQL injection
func (uqe *UniversalQueryExecutor) validateQueryForInjection(query *UniversalQuery) error {
	// Validate collection/table name
	if query.Collection != "" {
		if result := uqe.injectionDetector.DetectSQLInjection(query.Collection); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in collection name: %s", query.Collection)
		}
	}

	// Validate field names
	for _, field := range query.Fields {
		if result := uqe.injectionDetector.DetectSQLInjection(field); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in field name: %s", field)
		}
	}

	// Validate WHERE conditions
	for _, condition := range query.Where {
		if err := uqe.validateConditionForInjection(condition); err != nil {
			return err
		}
	}

	// Validate JOIN conditions
	for _, join := range query.Joins {
		if result := uqe.injectionDetector.DetectSQLInjection(join.Table); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in join table: %s", join.Table)
		}
		if result := uqe.injectionDetector.DetectSQLInjection(join.LeftField); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in join left field: %s", join.LeftField)
		}
		if result := uqe.injectionDetector.DetectSQLInjection(join.RightField); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in join right field: %s", join.RightField)
		}
	}

	// Validate GROUP BY fields
	for _, field := range query.GroupBy {
		if result := uqe.injectionDetector.DetectSQLInjection(field); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in group by field: %s", field)
		}
	}

	// Validate HAVING conditions
	for _, condition := range query.Having {
		if err := uqe.validateConditionForInjection(condition); err != nil {
			return err
		}
	}

	// Validate ORDER BY fields
	for _, order := range query.OrderBy {
		if result := uqe.injectionDetector.DetectSQLInjection(order.Field); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in order by field: %s", order.Field)
		}
	}

	// Validate INSERT/UPDATE data values (check keys for field names)
	for key := range query.Data {
		if result := uqe.injectionDetector.DetectSQLInjection(key); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in data field name: %s", key)
		}
	}

	return nil
}

// validateConditionForInjection validates a query condition for SQL injection
func (uqe *UniversalQueryExecutor) validateConditionForInjection(condition QueryCondition) error {
	// Validate field name
	if result := uqe.injectionDetector.DetectSQLInjection(condition.Field); result.IsInjection {
		return fmt.Errorf("potential SQL injection detected in condition field: %s", condition.Field)
	}

	// For string values, check for injection patterns
	if str, ok := condition.Value.(string); ok {
		if result := uqe.injectionDetector.DetectSQLInjection(str); result.IsInjection {
			return fmt.Errorf("potential SQL injection detected in condition value: %s", str)
		}
	}

	// Validate values array for IN/NOT IN operations
	for _, value := range condition.Values {
		if str, ok := value.(string); ok {
			if result := uqe.injectionDetector.DetectSQLInjection(str); result.IsInjection {
				return fmt.Errorf("potential SQL injection detected in condition values: %s", str)
			}
		}
	}

	// Recursively validate AND/OR conditions
	for _, andCond := range condition.And {
		if err := uqe.validateConditionForInjection(andCond); err != nil {
			return err
		}
	}

	for _, orCond := range condition.Or {
		if err := uqe.validateConditionForInjection(orCond); err != nil {
			return err
		}
	}

	return nil
}

// translateQuery converts UniversalQuery to provider-specific query string
func (uqe *UniversalQueryExecutor) translateQuery(query *UniversalQuery) (string, error) {
	dbType := uqe.provider.GetDatabaseType()

	switch dbType {
	case MySQL, PostgreSQL, "sqlite":
		return uqe.translateToSQL(query)
	case "mongodb":
		return uqe.translateToMongoDB(query)
	case "bigquery":
		return uqe.translateToBigQuery(query)
	default:
		// Default to SQL for unknown types
		return uqe.translateToSQL(query)
	}
}

// translateToSQL converts UniversalQuery to SQL
func (uqe *UniversalQueryExecutor) translateToSQL(query *UniversalQuery) (string, error) {
	switch query.Operation {
	case OpSelect:
		return uqe.buildSQLSelect(query)
	case OpInsert:
		return uqe.buildSQLInsert(query)
	case OpUpdate:
		return uqe.buildSQLUpdate(query)
	case OpDelete:
		return uqe.buildSQLDelete(query)
	case OpCount:
		return uqe.buildSQLCount(query)
	default:
		return "", fmt.Errorf("unsupported operation for SQL: %s", query.Operation)
	}
}

// buildSQLSelect builds a SQL SELECT statement
func (uqe *UniversalQueryExecutor) buildSQLSelect(query *UniversalQuery) (string, error) {
	var sql strings.Builder

	// SELECT clause
	sql.WriteString("SELECT ")
	if len(query.Fields) > 0 {
		sql.WriteString(strings.Join(query.Fields, ", "))
	} else {
		sql.WriteString("*")
	}

	// FROM clause
	sql.WriteString(" FROM ")
	sql.WriteString(query.Collection)

	// JOIN clauses
	for _, join := range query.Joins {
		sql.WriteString(fmt.Sprintf(" %s JOIN %s ON %s = %s",
			strings.ToUpper(string(join.Type)),
			join.Table,
			join.LeftField,
			join.RightField))
	}

	// WHERE clause
	if len(query.Where) > 0 {
		whereClause, err := uqe.buildSQLWhere(query.Where)
		if err != nil {
			return "", err
		}
		sql.WriteString(" WHERE ")
		sql.WriteString(whereClause)
	}

	// GROUP BY clause
	if len(query.GroupBy) > 0 {
		sql.WriteString(" GROUP BY ")
		sql.WriteString(strings.Join(query.GroupBy, ", "))
	}

	// HAVING clause
	if len(query.Having) > 0 {
		havingClause, err := uqe.buildSQLWhere(query.Having)
		if err != nil {
			return "", err
		}
		sql.WriteString(" HAVING ")
		sql.WriteString(havingClause)
	}

	// ORDER BY clause
	if len(query.OrderBy) > 0 {
		sql.WriteString(" ORDER BY ")
		var orderParts []string
		for _, order := range query.OrderBy {
			direction := "ASC"
			if order.Direction == Desc {
				direction = "DESC"
			}
			orderParts = append(orderParts, fmt.Sprintf("%s %s", order.Field, direction))
		}
		sql.WriteString(strings.Join(orderParts, ", "))
	}

	// LIMIT clause
	if query.Limit != nil {
		sql.WriteString(fmt.Sprintf(" LIMIT %d", *query.Limit))
	}

	// OFFSET clause
	if query.Offset != nil {
		sql.WriteString(fmt.Sprintf(" OFFSET %d", *query.Offset))
	}

	return sql.String(), nil
}

// buildSQLWhere builds SQL WHERE conditions
func (uqe *UniversalQueryExecutor) buildSQLWhere(conditions []QueryCondition) (string, error) {
	if len(conditions) == 0 {
		return "", nil
	}

	var parts []string
	for _, condition := range conditions {
		part, err := uqe.buildSQLCondition(condition)
		if err != nil {
			return "", err
		}
		parts = append(parts, part)
	}

	return strings.Join(parts, " AND "), nil
}

// buildSQLCondition builds a single SQL condition
func (uqe *UniversalQueryExecutor) buildSQLCondition(condition QueryCondition) (string, error) {
	// Handle logical operators first
	if len(condition.And) > 0 || len(condition.Or) > 0 {
		var parts []string

		// Add AND conditions
		for _, andCond := range condition.And {
			part, err := uqe.buildSQLCondition(andCond)
			if err != nil {
				return "", err
			}
			parts = append(parts, part)
		}

		// Add OR conditions
		if len(condition.Or) > 0 {
			var orParts []string
			for _, orCond := range condition.Or {
				part, err := uqe.buildSQLCondition(orCond)
				if err != nil {
					return "", err
				}
				orParts = append(orParts, part)
			}
			if len(parts) > 0 {
				parts = append(parts, "("+strings.Join(orParts, " OR ")+")")
			} else {
				return "(" + strings.Join(orParts, " OR ") + ")", nil
			}
		}

		return "(" + strings.Join(parts, " AND ") + ")", nil
	}

	// Handle simple conditions
	field := condition.Field
	value := uqe.formatSQLValue(condition.Value)

	switch condition.Operator {
	case OpEqual:
		return fmt.Sprintf("%s = %s", field, value), nil
	case OpNotEqual:
		return fmt.Sprintf("%s != %s", field, value), nil
	case OpGreaterThan:
		return fmt.Sprintf("%s > %s", field, value), nil
	case OpGreaterThanOrEqual:
		return fmt.Sprintf("%s >= %s", field, value), nil
	case OpLessThan:
		return fmt.Sprintf("%s < %s", field, value), nil
	case OpLessThanOrEqual:
		return fmt.Sprintf("%s <= %s", field, value), nil
	case OpLike:
		return fmt.Sprintf("%s LIKE %s", field, value), nil
	case OpNotLike:
		return fmt.Sprintf("%s NOT LIKE %s", field, value), nil
	case OpIn:
		if len(condition.Values) == 0 {
			return "", fmt.Errorf("IN operator requires values")
		}
		var valueStrs []string
		for _, v := range condition.Values {
			valueStrs = append(valueStrs, uqe.formatSQLValue(v))
		}
		return fmt.Sprintf("%s IN (%s)", field, strings.Join(valueStrs, ", ")), nil
	case OpNotIn:
		if len(condition.Values) == 0 {
			return "", fmt.Errorf("NOT IN operator requires values")
		}
		var valueStrs []string
		for _, v := range condition.Values {
			valueStrs = append(valueStrs, uqe.formatSQLValue(v))
		}
		return fmt.Sprintf("%s NOT IN (%s)", field, strings.Join(valueStrs, ", ")), nil
	case OpNull:
		return fmt.Sprintf("%s IS NULL", field), nil
	case OpNotNull:
		return fmt.Sprintf("%s IS NOT NULL", field), nil
	case OpStartsWith:
		return fmt.Sprintf("%s LIKE '%s%%'", field, uqe.escapeSQLString(fmt.Sprintf("%v", condition.Value))), nil
	case OpEndsWith:
		return fmt.Sprintf("%s LIKE '%%%s'", field, uqe.escapeSQLString(fmt.Sprintf("%v", condition.Value))), nil
	default:
		return "", fmt.Errorf("unsupported operator for SQL: %s", condition.Operator)
	}
}

// buildSQLInsert builds a SQL INSERT statement
func (uqe *UniversalQueryExecutor) buildSQLInsert(query *UniversalQuery) (string, error) {
	if len(query.Data) == 0 {
		return "", fmt.Errorf("INSERT requires data")
	}

	var fields []string
	var values []string

	for field, value := range query.Data {
		fields = append(fields, field)
		values = append(values, uqe.formatSQLValue(value))
	}

	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		query.Collection,
		strings.Join(fields, ", "),
		strings.Join(values, ", ")), nil
}

// buildSQLUpdate builds a SQL UPDATE statement
func (uqe *UniversalQueryExecutor) buildSQLUpdate(query *UniversalQuery) (string, error) {
	if len(query.Data) == 0 {
		return "", fmt.Errorf("UPDATE requires data")
	}

	var setParts []string
	for field, value := range query.Data {
		setParts = append(setParts, fmt.Sprintf("%s = %s", field, uqe.formatSQLValue(value)))
	}

	sql := fmt.Sprintf("UPDATE %s SET %s", query.Collection, strings.Join(setParts, ", "))

	if len(query.Where) > 0 {
		whereClause, err := uqe.buildSQLWhere(query.Where)
		if err != nil {
			return "", err
		}
		sql += " WHERE " + whereClause
	}

	return sql, nil
}

// buildSQLDelete builds a SQL DELETE statement
func (uqe *UniversalQueryExecutor) buildSQLDelete(query *UniversalQuery) (string, error) {
	sql := fmt.Sprintf("DELETE FROM %s", query.Collection)

	if len(query.Where) > 0 {
		whereClause, err := uqe.buildSQLWhere(query.Where)
		if err != nil {
			return "", err
		}
		sql += " WHERE " + whereClause
	}

	return sql, nil
}

// buildSQLCount builds a SQL COUNT statement
func (uqe *UniversalQueryExecutor) buildSQLCount(query *UniversalQuery) (string, error) {
	sql := fmt.Sprintf("SELECT COUNT(*) FROM %s", query.Collection)

	if len(query.Where) > 0 {
		whereClause, err := uqe.buildSQLWhere(query.Where)
		if err != nil {
			return "", err
		}
		sql += " WHERE " + whereClause
	}

	return sql, nil
}

// formatSQLValue formats a value for SQL queries
func (uqe *UniversalQueryExecutor) formatSQLValue(value interface{}) string {
	if value == nil {
		return "NULL"
	}

	switch v := value.(type) {
	case string:
		return "'" + uqe.escapeSQLString(v) + "'"
	case int, int32, int64, float32, float64:
		return fmt.Sprintf("%v", v)
	case bool:
		if v {
			return "TRUE"
		}
		return "FALSE"
	case time.Time:
		return "'" + v.Format(time.RFC3339) + "'"
	default:
		return "'" + uqe.escapeSQLString(fmt.Sprintf("%v", v)) + "'"
	}
}

// escapeSQLString escapes SQL string literals
func (uqe *UniversalQueryExecutor) escapeSQLString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// translateToMongoDB converts UniversalQuery to MongoDB query string (simplified)
func (uqe *UniversalQueryExecutor) translateToMongoDB(query *UniversalQuery) (string, error) {
	// For now, return a simplified MongoDB query representation
	// In a full implementation, this would generate proper MongoDB queries
	switch query.Operation {
	case OpSelect:
		if len(query.Where) == 0 {
			return fmt.Sprintf("db.%s.find({})", query.Collection), nil
		}
		// Simplified WHERE translation - would need full MongoDB query builder
		return fmt.Sprintf("db.%s.find({/* conditions */})", query.Collection), nil
	case OpCount:
		return fmt.Sprintf("db.%s.countDocuments({})", query.Collection), nil
	default:
		return "", fmt.Errorf("MongoDB operation not fully implemented: %s", query.Operation)
	}
}

// translateToBigQuery converts UniversalQuery to BigQuery SQL
func (uqe *UniversalQueryExecutor) translateToBigQuery(query *UniversalQuery) (string, error) {
	// BigQuery uses SQL with some specific syntax differences
	// For now, use the same SQL translation with BigQuery-specific adjustments
	sqlQuery, err := uqe.translateToSQL(query)
	if err != nil {
		return "", err
	}

	// BigQuery-specific adjustments would go here
	// For example: handling table names with project.dataset.table format

	return sqlQuery, nil
}

// QueryBuilder provides a fluent interface for building universal queries
type QueryBuilder struct {
	query *UniversalQuery
}

// NewQueryBuilder creates a new query builder
func NewQueryBuilder() *QueryBuilder {
	return &QueryBuilder{
		query: &UniversalQuery{},
	}
}

// Select sets the query operation to SELECT
func (qb *QueryBuilder) Select(fields ...string) *QueryBuilder {
	qb.query.Operation = OpSelect
	qb.query.Fields = fields
	return qb
}

// From sets the collection/table name
func (qb *QueryBuilder) From(collection string) *QueryBuilder {
	qb.query.Collection = collection
	return qb
}

// Where adds WHERE conditions
func (qb *QueryBuilder) Where(field string, operator QueryOperator, value interface{}) *QueryBuilder {
	condition := QueryCondition{
		Field:    field,
		Operator: operator,
		Value:    value,
	}
	qb.query.Where = append(qb.query.Where, condition)
	return qb
}

// WhereIn adds WHERE IN condition
func (qb *QueryBuilder) WhereIn(field string, values ...interface{}) *QueryBuilder {
	condition := QueryCondition{
		Field:    field,
		Operator: OpIn,
		Values:   values,
	}
	qb.query.Where = append(qb.query.Where, condition)
	return qb
}

// OrderBy adds ORDER BY clause
func (qb *QueryBuilder) OrderBy(field string, direction SortDirection) *QueryBuilder {
	order := QueryOrderBy{
		Field:     field,
		Direction: direction,
	}
	qb.query.OrderBy = append(qb.query.OrderBy, order)
	return qb
}

// Limit sets the LIMIT
func (qb *QueryBuilder) Limit(limit int64) *QueryBuilder {
	qb.query.Limit = &limit
	return qb
}

// Offset sets the OFFSET
func (qb *QueryBuilder) Offset(offset int64) *QueryBuilder {
	qb.query.Offset = &offset
	return qb
}

// Insert creates an INSERT query
func (qb *QueryBuilder) Insert(collection string, data map[string]interface{}) *QueryBuilder {
	qb.query.Operation = OpInsert
	qb.query.Collection = collection
	qb.query.Data = data
	return qb
}

// Update creates an UPDATE query
func (qb *QueryBuilder) Update(collection string, data map[string]interface{}) *QueryBuilder {
	qb.query.Operation = OpUpdate
	qb.query.Collection = collection
	qb.query.Data = data
	return qb
}

// Delete creates a DELETE query
func (qb *QueryBuilder) Delete(collection string) *QueryBuilder {
	qb.query.Operation = OpDelete
	qb.query.Collection = collection
	return qb
}

// Count creates a COUNT query
func (qb *QueryBuilder) Count(collection string) *QueryBuilder {
	qb.query.Operation = OpCount
	qb.query.Collection = collection
	return qb
}

// Build returns the constructed UniversalQuery
func (qb *QueryBuilder) Build() *UniversalQuery {
	return qb.query
}

// Execute executes the query using the provided executor
func (qb *QueryBuilder) Execute(ctx context.Context, executor *UniversalQueryExecutor) (*QueryResult, error) {
	return executor.Execute(ctx, qb.query)
}
