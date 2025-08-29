package database

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// QueryAdapter adapts between natural language, SQL, and universal queries
type QueryAdapter struct {
	manager *DatabaseManager
}

// NewQueryAdapter creates a new query adapter
func NewQueryAdapter(manager *DatabaseManager) *QueryAdapter {
	return &QueryAdapter{
		manager: manager,
	}
}

// ExecuteUniversalQuery executes a universal query against a specific provider
func (qa *QueryAdapter) ExecuteUniversalQuery(ctx context.Context, providerName string, query *UniversalQuery) (*QueryResult, error) {
	provider, exists := qa.manager.providers[providerName]
	if !exists {
		return nil, fmt.Errorf("provider not found: %s", providerName)
	}

	executor := NewUniversalQueryExecutor(provider)
	return executor.Execute(ctx, query)
}

// ParseNaturalLanguageToUniversal converts natural language to UniversalQuery
// TODO: Implement proper natural language parsing using llm (gemini client)
func (qa *QueryAdapter) ParseNaturalLanguageToUniversal(nlQuery string) (*UniversalQuery, error) {
	nlQuery = strings.ToLower(strings.TrimSpace(nlQuery))

	// Simple natural language parsing - in production this would use NLP/AI
	if strings.Contains(nlQuery, "show") && (strings.Contains(nlQuery, "table") || strings.Contains(nlQuery, "collection")) {
		return qa.parseShowTables(nlQuery)
	}

	if strings.HasPrefix(nlQuery, "select") || strings.Contains(nlQuery, "find") || strings.Contains(nlQuery, "get") {
		return qa.parseSelectQuery(nlQuery)
	}

	if strings.Contains(nlQuery, "count") {
		return qa.parseCountQuery(nlQuery)
	}

	if strings.Contains(nlQuery, "insert") || strings.Contains(nlQuery, "add") || strings.Contains(nlQuery, "create") {
		return qa.parseInsertQuery(nlQuery)
	}

	if strings.Contains(nlQuery, "update") || strings.Contains(nlQuery, "modify") || strings.Contains(nlQuery, "change") {
		return qa.parseUpdateQuery(nlQuery)
	}

	if strings.Contains(nlQuery, "delete") || strings.Contains(nlQuery, "remove") {
		return qa.parseDeleteQuery(nlQuery)
	}

	return nil, fmt.Errorf("unable to parse natural language query: %s", nlQuery)
}

// parseShowTables handles "show tables" type queries
func (qa *QueryAdapter) parseShowTables(nlQuery string) (*UniversalQuery, error) {
	// This would typically translate to provider-specific schema queries
	return &UniversalQuery{
		Operation: OpSelect,
		RawQuery:  "SHOW TABLES", // Fallback to raw SQL
	}, nil
}

// parseSelectQuery handles SELECT-like queries
func (qa *QueryAdapter) parseSelectQuery(nlQuery string) (*UniversalQuery, error) {
	query := &UniversalQuery{
		Operation: OpSelect,
	}

	// Extract table/collection name
	if tableName := qa.extractTableName(nlQuery); tableName != "" {
		query.Collection = tableName
	}

	// Extract fields
	if fields := qa.extractFields(nlQuery); len(fields) > 0 {
		query.Fields = fields
	}

	// Extract conditions
	if conditions := qa.extractConditions(nlQuery); len(conditions) > 0 {
		query.Where = conditions
	}

	// Extract limit
	if limit := qa.extractLimit(nlQuery); limit > 0 {
		query.Limit = &limit
	}

	return query, nil
}

// parseCountQuery handles COUNT queries
func (qa *QueryAdapter) parseCountQuery(nlQuery string) (*UniversalQuery, error) {
	query := &UniversalQuery{
		Operation: OpCount,
	}

	if tableName := qa.extractTableName(nlQuery); tableName != "" {
		query.Collection = tableName
	}

	if conditions := qa.extractConditions(nlQuery); len(conditions) > 0 {
		query.Where = conditions
	}

	return query, nil
}

// parseInsertQuery handles INSERT queries
func (qa *QueryAdapter) parseInsertQuery(nlQuery string) (*UniversalQuery, error) {
	query := &UniversalQuery{
		Operation: OpInsert,
	}

	if tableName := qa.extractTableName(nlQuery); tableName != "" {
		query.Collection = tableName
	}

	// In a real implementation, this would extract data from the query
	// For now, return a basic structure
	query.Data = map[string]interface{}{
		// Would extract actual data here
	}

	return query, nil
}

// parseUpdateQuery handles UPDATE queries
func (qa *QueryAdapter) parseUpdateQuery(nlQuery string) (*UniversalQuery, error) {
	query := &UniversalQuery{
		Operation: OpUpdate,
	}

	if tableName := qa.extractTableName(nlQuery); tableName != "" {
		query.Collection = tableName
	}

	if conditions := qa.extractConditions(nlQuery); len(conditions) > 0 {
		query.Where = conditions
	}

	query.Data = map[string]interface{}{
		// Would extract update data here
	}

	return query, nil
}

// parseDeleteQuery handles DELETE queries
func (qa *QueryAdapter) parseDeleteQuery(nlQuery string) (*UniversalQuery, error) {
	query := &UniversalQuery{
		Operation: OpDelete,
	}

	if tableName := qa.extractTableName(nlQuery); tableName != "" {
		query.Collection = tableName
	}

	if conditions := qa.extractConditions(nlQuery); len(conditions) > 0 {
		query.Where = conditions
	}

	return query, nil
}

// extractTableName extracts table/collection name from natural language
func (qa *QueryAdapter) extractTableName(nlQuery string) string {
	// Simple pattern matching - in production would use proper NLP
	words := strings.Fields(nlQuery)

	// Look for patterns like "from users", "in products", "users table"
	for i, word := range words {
		if (word == "from" || word == "in" || word == "table") && i+1 < len(words) {
			return words[i+1]
		}
		if i+1 < len(words) && words[i+1] == "table" {
			return word
		}
	}

	// Look for common table names
	commonTables := []string{"users", "products", "orders", "customers", "items", "posts", "comments"}
	for _, table := range commonTables {
		if strings.Contains(nlQuery, table) {
			return table
		}
	}

	return ""
}

// extractFields extracts field names from natural language
func (qa *QueryAdapter) extractFields(nlQuery string) []string {
	// Simple field extraction - would be more sophisticated in production
	if strings.Contains(nlQuery, "all") || strings.Contains(nlQuery, "*") {
		return []string{} // Empty means SELECT *
	}

	// Look for specific field mentions
	var fields []string
	commonFields := []string{"id", "name", "email", "title", "description", "price", "created_at", "updated_at"}

	for _, field := range commonFields {
		if strings.Contains(nlQuery, field) {
			fields = append(fields, field)
		}
	}

	return fields
}

// extractConditions extracts WHERE conditions from natural language
func (qa *QueryAdapter) extractConditions(nlQuery string) []QueryCondition {
	var conditions []QueryCondition

	// Simple condition extraction - would use proper parsing in production
	if strings.Contains(nlQuery, "where") {
		// Extract conditions after "where"
		parts := strings.Split(nlQuery, "where")
		if len(parts) > 1 {
			conditionText := strings.TrimSpace(parts[1])

			// Simple pattern matching for common conditions
			if strings.Contains(conditionText, "=") {
				// Handle equality conditions
				eqParts := strings.Split(conditionText, "=")
				if len(eqParts) == 2 {
					field := strings.TrimSpace(eqParts[0])
					value := strings.Trim(strings.TrimSpace(eqParts[1]), "'\"")

					conditions = append(conditions, QueryCondition{
						Field:    field,
						Operator: OpEqual,
						Value:    value,
					})
				}
			}
		}
	}

	return conditions
}

// extractLimit extracts LIMIT from natural language
func (qa *QueryAdapter) extractLimit(nlQuery string) int64 {
	// Look for patterns like "limit 10", "top 5", "first 3"
	words := strings.Fields(nlQuery)

	for i, word := range words {
		if (word == "limit" || word == "top" || word == "first") && i+1 < len(words) {
			if num, err := strconv.ParseInt(words[i+1], 10, 64); err == nil {
				return num
			}
		}
	}

	return 0
}

// ConvertSQLToUniversal converts SQL query to UniversalQuery
func (qa *QueryAdapter) ConvertSQLToUniversal(sqlQuery string) (*UniversalQuery, error) {
	sqlQuery = strings.TrimSpace(sqlQuery)
	upperSQL := strings.ToUpper(sqlQuery)

	// Determine operation type
	var operation QueryOperation
	switch {
	case strings.HasPrefix(upperSQL, "SELECT"):
		operation = OpSelect
	case strings.HasPrefix(upperSQL, "INSERT"):
		operation = OpInsert
	case strings.HasPrefix(upperSQL, "UPDATE"):
		operation = OpUpdate
	case strings.HasPrefix(upperSQL, "DELETE"):
		operation = OpDelete
	default:
		// For complex queries, use raw query
		return &UniversalQuery{
			RawQuery: sqlQuery,
		}, nil
	}

	query := &UniversalQuery{
		Operation: operation,
		RawQuery:  sqlQuery, // Fallback to raw query for complex parsing
	}

	// Basic SQL parsing - in production would use a proper SQL parser
	if operation == OpSelect {
		// Extract table name from FROM clause
		if tableName := qa.extractTableFromSQL(sqlQuery); tableName != "" {
			query.Collection = tableName
		}

		// Extract fields from SELECT clause
		if fields := qa.extractFieldsFromSQL(sqlQuery); len(fields) > 0 {
			query.Fields = fields
		}
	}

	return query, nil
}

// extractTableFromSQL extracts table name from SQL FROM clause
func (qa *QueryAdapter) extractTableFromSQL(sqlQuery string) string {
	upperSQL := strings.ToUpper(sqlQuery)

	// Find FROM keyword
	fromIdx := strings.Index(upperSQL, " FROM ")
	if fromIdx == -1 {
		return ""
	}

	// Extract text after FROM
	fromClause := sqlQuery[fromIdx+6:] // +6 for " FROM "
	words := strings.Fields(fromClause)

	if len(words) > 0 {
		// Return first word (table name)
		return strings.TrimSpace(words[0])
	}

	return ""
}

// extractFieldsFromSQL extracts field names from SQL SELECT clause
func (qa *QueryAdapter) extractFieldsFromSQL(sqlQuery string) []string {
	upperSQL := strings.ToUpper(sqlQuery)

	// Find SELECT and FROM
	selectIdx := strings.Index(upperSQL, "SELECT")
	fromIdx := strings.Index(upperSQL, " FROM ")

	if selectIdx == -1 || fromIdx == -1 || selectIdx >= fromIdx {
		return []string{}
	}

	// Extract fields between SELECT and FROM
	fieldsClause := strings.TrimSpace(sqlQuery[selectIdx+6 : fromIdx])

	if fieldsClause == "*" {
		return []string{} // Empty means SELECT *
	}

	// Split by comma and clean up
	var fields []string
	parts := strings.Split(fieldsClause, ",")
	for _, part := range parts {
		field := strings.TrimSpace(part)
		if field != "" {
			fields = append(fields, field)
		}
	}

	return fields
}

// ExecuteMultiProviderQuery executes the same query across multiple providers
func (qa *QueryAdapter) ExecuteMultiProviderQuery(ctx context.Context, providerNames []string, query *UniversalQuery) (map[string]*QueryResult, error) {
	results := make(map[string]*QueryResult)
	errors := make(map[string]error)

	for _, providerName := range providerNames {
		result, err := qa.ExecuteUniversalQuery(ctx, providerName, query)
		if err != nil {
			errors[providerName] = err
		} else {
			results[providerName] = result
		}
	}

	// If all providers failed, return error
	if len(results) == 0 && len(errors) > 0 {
		var errorMsgs []string
		for provider, err := range errors {
			errorMsgs = append(errorMsgs, fmt.Sprintf("%s: %v", provider, err))
		}
		return nil, fmt.Errorf("all providers failed: %s", strings.Join(errorMsgs, "; "))
	}

	return results, nil
}

// GetQueryCapabilities returns the query capabilities for each provider
func (qa *QueryAdapter) GetQueryCapabilities() map[string]ProviderCapabilities {
	capabilities := make(map[string]ProviderCapabilities)

	for name, provider := range qa.manager.providers {
		dbType := provider.GetDatabaseType()

		var caps ProviderCapabilities
		switch dbType {
		case MySQL, PostgreSQL:
			caps = ProviderCapabilities{
				SupportsSQL:          true,
				SupportsTransactions: true,
				SupportsJoins:        true,
				SupportsAggregation:  true,
				SupportsFullText:     provider.SupportsFeature(FeatureFullTextSearch),
				SupportsJSON:         provider.SupportsFeature(FeatureJSONSupport),
			}
		case "mongodb":
			caps = ProviderCapabilities{
				SupportsSQL:          false,
				SupportsNoSQL:        true,
				SupportsTransactions: true,
				SupportsJoins:        false,
				SupportsAggregation:  true,
				SupportsFullText:     true,
				SupportsJSON:         true,
			}
		case "bigquery":
			caps = ProviderCapabilities{
				SupportsSQL:          true,
				SupportsTransactions: false,
				SupportsJoins:        true,
				SupportsAggregation:  true,
				SupportsFullText:     false,
				SupportsJSON:         true,
				SupportsAnalytics:    true,
			}
		default:
			caps = ProviderCapabilities{
				SupportsSQL: true,
			}
		}

		capabilities[name] = caps
	}

	return capabilities
}

// ProviderCapabilities describes what each provider supports
type ProviderCapabilities struct {
	SupportsSQL          bool `json:"supports_sql"`
	SupportsNoSQL        bool `json:"supports_nosql"`
	SupportsTransactions bool `json:"supports_transactions"`
	SupportsJoins        bool `json:"supports_joins"`
	SupportsAggregation  bool `json:"supports_aggregation"`
	SupportsFullText     bool `json:"supports_fulltext"`
	SupportsJSON         bool `json:"supports_json"`
	SupportsAnalytics    bool `json:"supports_analytics"`
}
