package database

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// NLPProcessor provides enhanced natural language query processing with schema awareness
type NLPProcessor struct {
	manager     *DatabaseManager
	schemaCache map[string]*SchemaContext
	patterns    *QueryPatterns
}

// SchemaContext holds database schema information for context-aware processing
type SchemaContext struct {
	Provider     string                       `json:"provider"`
	DatabaseType DatabaseType                 `json:"database_type"`
	Tables       map[string]*TableMetadata    `json:"tables"`
	LastUpdated  time.Time                    `json:"last_updated"`
}

// TableMetadata contains information about a table/collection
type TableMetadata struct {
	Name        string                   `json:"name"`
	Columns     map[string]*ColumnMetadata `json:"columns"`
	Indexes     []string                 `json:"indexes"`
	Relationships []Relationship         `json:"relationships"`
	SampleData  map[string]interface{}   `json:"sample_data,omitempty"`
}

// ColumnMetadata contains information about a column/field
type ColumnMetadata struct {
	Name         string      `json:"name"`
	DataType     string      `json:"data_type"`
	Nullable     bool        `json:"nullable"`
	DefaultValue interface{} `json:"default_value,omitempty"`
	IsPrimaryKey bool        `json:"is_primary_key"`
	IsForeignKey bool        `json:"is_foreign_key"`
	ForeignTable string      `json:"foreign_table,omitempty"`
	CommonValues []string    `json:"common_values,omitempty"` // For better matching
}

// Relationship represents a foreign key relationship
type Relationship struct {
	LocalTable    string `json:"local_table"`
	LocalColumn   string `json:"local_column"`
	ForeignTable  string `json:"foreign_table"`
	ForeignColumn string `json:"foreign_column"`
	Type          string `json:"type"` // "one-to-one", "one-to-many", "many-to-many"
}

// QueryPatterns contains compiled regex patterns for NLP parsing
type QueryPatterns struct {
	Select      []*CompiledPattern
	Insert      []*CompiledPattern
	Update      []*CompiledPattern
	Delete      []*CompiledPattern
	Count       []*CompiledPattern
	Aggregate   []*CompiledPattern
	Comparison  []*CompiledPattern
	Temporal    []*CompiledPattern
	Relationship []*CompiledPattern
}

// CompiledPattern represents a compiled regex pattern with metadata
type CompiledPattern struct {
	Pattern     *regexp.Regexp
	Operation   QueryOperation
	Confidence  float64
	Description string
	Examples    []string
}

// NewNLPProcessor creates a new NLP processor with schema awareness
func NewNLPProcessor(manager *DatabaseManager) *NLPProcessor {
	processor := &NLPProcessor{
		manager:     manager,
		schemaCache: make(map[string]*SchemaContext),
		patterns:    initializeQueryPatterns(),
	}
	
	return processor
}

// ProcessNaturalLanguageQuery processes a natural language query with full context awareness
func (nlp *NLPProcessor) ProcessNaturalLanguageQuery(ctx context.Context, query string, targetProviders []string) (*QueryRequest, error) {
	// Refresh schema cache if needed
	if err := nlp.refreshSchemaCache(ctx, targetProviders); err != nil {
		return nil, fmt.Errorf("failed to refresh schema cache: %w", err)
	}
	
	// Parse the natural language query
	parsedQuery, confidence, err := nlp.parseQuery(query, targetProviders)
	if err != nil {
		return nil, fmt.Errorf("failed to parse natural language query: %w", err)
	}
	
	// Enhance with schema context
	enhancedQuery, err := nlp.enhanceWithSchemaContext(parsedQuery, targetProviders)
	if err != nil {
		return nil, fmt.Errorf("failed to enhance query with schema context: %w", err)
	}
	
	// Build query request
	request := &QueryRequest{
		Universal: enhancedQuery,
		Providers: targetProviders,
		Options: QueryOptions{
			IncludeMetadata: true,
			MaxResults:     1000, // Default limit
		},
	}
	
	// Add confidence metadata
	if request.Universal.RawQuery == "" {
		request.Universal.RawQuery = fmt.Sprintf("-- Generated from: %s (confidence: %.2f)", query, confidence)
	}
	
	return request, nil
}

// parseQuery parses a natural language query into a UniversalQuery
func (nlp *NLPProcessor) parseQuery(query string, providers []string) (*UniversalQuery, float64, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	bestMatch := &QueryMatch{
		Confidence: 0.0,
		Query:      &UniversalQuery{},
	}
	
	// Try different operation types
	operations := []struct {
		patterns []*CompiledPattern
		parser   func(string, []string) (*UniversalQuery, float64, error)
	}{
		{nlp.patterns.Select, nlp.parseSelectQuery},
		{nlp.patterns.Count, nlp.parseCountQuery},
		{nlp.patterns.Insert, nlp.parseInsertQuery},
		{nlp.patterns.Update, nlp.parseUpdateQuery},
		{nlp.patterns.Delete, nlp.parseDeleteQuery},
		{nlp.patterns.Aggregate, nlp.parseAggregateQuery},
	}
	
	for _, op := range operations {
		for _, pattern := range op.patterns {
			if pattern.Pattern.MatchString(query) {
				if parsedQuery, confidence, err := op.parser(query, providers); err == nil {
					if confidence > bestMatch.Confidence {
						bestMatch.Query = parsedQuery
						bestMatch.Confidence = confidence
						bestMatch.Pattern = pattern
					}
				}
			}
		}
	}
	
	if bestMatch.Confidence < 0.3 {
		return nil, 0.0, fmt.Errorf("unable to parse query with sufficient confidence (%.2f < 0.3)", bestMatch.Confidence)
	}
	
	return bestMatch.Query, bestMatch.Confidence, nil
}

// parseSelectQuery parses SELECT-like natural language queries
func (nlp *NLPProcessor) parseSelectQuery(query string, providers []string) (*UniversalQuery, float64, error) {
	uq := &UniversalQuery{
		Operation: OpSelect,
	}
	confidence := 0.7 // Base confidence
	
	// Extract table/collection name
	if table := nlp.extractTableName(query, providers); table != "" {
		uq.Collection = table
		confidence += 0.1
	} else {
		return nil, 0.0, fmt.Errorf("could not identify table/collection")
	}
	
	// Extract fields
	if fields := nlp.extractFields(query, uq.Collection, providers); len(fields) > 0 {
		uq.Fields = fields
		confidence += 0.1
	}
	
	// Extract conditions
	if conditions := nlp.extractConditions(query, uq.Collection, providers); len(conditions) > 0 {
		uq.Where = conditions
		confidence += 0.1
	}
	
	// Extract ordering
	if orderBy := nlp.extractOrderBy(query, uq.Collection, providers); len(orderBy) > 0 {
		uq.OrderBy = orderBy
		confidence += 0.05
	}
	
	// Extract limit
	if limit := nlp.extractLimit(query); limit > 0 {
		uq.Limit = &limit
		confidence += 0.05
	}
	
	return uq, confidence, nil
}

// parseCountQuery parses COUNT queries
func (nlp *NLPProcessor) parseCountQuery(query string, providers []string) (*UniversalQuery, float64, error) {
	uq := &UniversalQuery{
		Operation: OpCount,
	}
	confidence := 0.8 // Higher confidence for count operations
	
	if table := nlp.extractTableName(query, providers); table != "" {
		uq.Collection = table
		confidence += 0.1
	} else {
		return nil, 0.0, fmt.Errorf("could not identify table/collection for count")
	}
	
	if conditions := nlp.extractConditions(query, uq.Collection, providers); len(conditions) > 0 {
		uq.Where = conditions
		confidence += 0.1
	}
	
	return uq, confidence, nil
}

// parseInsertQuery parses INSERT queries
func (nlp *NLPProcessor) parseInsertQuery(query string, providers []string) (*UniversalQuery, float64, error) {
	uq := &UniversalQuery{
		Operation: OpInsert,
		Data:      make(map[string]interface{}),
	}
	confidence := 0.6 // Lower confidence for insert parsing
	
	if table := nlp.extractTableName(query, providers); table != "" {
		uq.Collection = table
		confidence += 0.1
	} else {
		return nil, 0.0, fmt.Errorf("could not identify table/collection for insert")
	}
	
	// Extract data to insert (simplified)
	if data := nlp.extractInsertData(query, uq.Collection, providers); len(data) > 0 {
		uq.Data = data
		confidence += 0.2
	}
	
	return uq, confidence, nil
}

// parseUpdateQuery parses UPDATE queries
func (nlp *NLPProcessor) parseUpdateQuery(query string, providers []string) (*UniversalQuery, float64, error) {
	uq := &UniversalQuery{
		Operation: OpUpdate,
		Data:      make(map[string]interface{}),
	}
	confidence := 0.6
	
	if table := nlp.extractTableName(query, providers); table != "" {
		uq.Collection = table
		confidence += 0.1
	} else {
		return nil, 0.0, fmt.Errorf("could not identify table/collection for update")
	}
	
	if conditions := nlp.extractConditions(query, uq.Collection, providers); len(conditions) > 0 {
		uq.Where = conditions
		confidence += 0.1
	}
	
	if data := nlp.extractUpdateData(query, uq.Collection, providers); len(data) > 0 {
		uq.Data = data
		confidence += 0.2
	}
	
	return uq, confidence, nil
}

// parseDeleteQuery parses DELETE queries
func (nlp *NLPProcessor) parseDeleteQuery(query string, providers []string) (*UniversalQuery, float64, error) {
	uq := &UniversalQuery{
		Operation: OpDelete,
	}
	confidence := 0.7
	
	if table := nlp.extractTableName(query, providers); table != "" {
		uq.Collection = table
		confidence += 0.1
	} else {
		return nil, 0.0, fmt.Errorf("could not identify table/collection for delete")
	}
	
	if conditions := nlp.extractConditions(query, uq.Collection, providers); len(conditions) > 0 {
		uq.Where = conditions
		confidence += 0.2
	} else {
		// Dangerous operation without conditions
		confidence -= 0.3
	}
	
	return uq, confidence, nil
}

// parseAggregateQuery parses aggregation queries
func (nlp *NLPProcessor) parseAggregateQuery(query string, providers []string) (*UniversalQuery, float64, error) {
	uq := &UniversalQuery{
		Operation: OpAggregate,
	}
	confidence := 0.6
	
	if table := nlp.extractTableName(query, providers); table != "" {
		uq.Collection = table
		confidence += 0.1
	}
	
	// Extract aggregation type and fields
	if groupBy := nlp.extractGroupBy(query, uq.Collection, providers); len(groupBy) > 0 {
		uq.GroupBy = groupBy
		confidence += 0.15
	}
	
	if fields := nlp.extractAggregateFields(query, uq.Collection, providers); len(fields) > 0 {
		uq.Fields = fields
		confidence += 0.15
	}
	
	return uq, confidence, nil
}

// extractTableName extracts table/collection name with schema awareness
func (nlp *NLPProcessor) extractTableName(query string, providers []string) string {
	// Get all possible table names from schema cache
	var allTables []string
	for _, providerName := range providers {
		if schema, exists := nlp.schemaCache[providerName]; exists {
			for tableName := range schema.Tables {
				allTables = append(allTables, tableName)
			}
		}
	}
	
	// Sort by length (longer names first for better matching)
	sort.Slice(allTables, func(i, j int) bool {
		return len(allTables[i]) > len(allTables[j])
	})
	
	// Look for exact matches first
	for _, table := range allTables {
		if strings.Contains(query, table) {
			return table
		}
	}
	
	// Look for partial matches with common patterns
	patterns := []string{
		`(?:from|in|into|table|collection)\s+(\w+)`,
		`(\w+)\s+(?:table|collection|data|records)`,
		`(?:update|delete|insert)\s+(?:into\s+)?(\w+)`,
	}
	
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(query); len(matches) > 1 {
			candidate := matches[1]
			// Check if candidate is close to any known table
			for _, table := range allTables {
				if nlp.similarStrings(candidate, table, 0.7) {
					return table
				}
			}
		}
	}
	
	return ""
}

// extractFields extracts field names with schema awareness
func (nlp *NLPProcessor) extractFields(query string, tableName string, providers []string) []string {
	// Get available fields from schema
	var availableFields []string
	for _, providerName := range providers {
		if schema, exists := nlp.schemaCache[providerName]; exists {
			if table, exists := schema.Tables[tableName]; exists {
				for fieldName := range table.Columns {
					availableFields = append(availableFields, fieldName)
				}
			}
		}
	}
	
	// Check for "all" or "*" indicators
	if strings.Contains(query, "all") || strings.Contains(query, "everything") || strings.Contains(query, "*") {
		return []string{} // Empty means SELECT *
	}
	
	// Look for specific field mentions
	var foundFields []string
	for _, field := range availableFields {
		if strings.Contains(query, field) {
			foundFields = append(foundFields, field)
		}
	}
	
	// Look for common field patterns
	fieldPatterns := []string{
		`(?:show|get|select|find)\s+(?:the\s+)?(\w+(?:\s*,\s*\w+)*)`,
		`(?:what|which)\s+(\w+)`,
	}
	
	for _, pattern := range fieldPatterns {
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(query); len(matches) > 1 {
			candidates := strings.Split(matches[1], ",")
			for _, candidate := range candidates {
				candidate = strings.TrimSpace(candidate)
				for _, field := range availableFields {
					if nlp.similarStrings(candidate, field, 0.6) {
						if !contains(foundFields, field) {
							foundFields = append(foundFields, field)
						}
					}
				}
			}
		}
	}
	
	return foundFields
}

// extractConditions extracts WHERE conditions with schema awareness
func (nlp *NLPProcessor) extractConditions(query string, tableName string, providers []string) []QueryCondition {
	var conditions []QueryCondition
	
	// Get available fields and their types from schema
	fieldTypes := make(map[string]string)
	for _, providerName := range providers {
		if schema, exists := nlp.schemaCache[providerName]; exists {
			if table, exists := schema.Tables[tableName]; exists {
				for fieldName, column := range table.Columns {
					fieldTypes[fieldName] = column.DataType
				}
			}
		}
	}
	
	// Common condition patterns
	patterns := []struct {
		regex    string
		operator QueryOperator
	}{
		{`(\w+)\s+(?:is|equals?|=)\s+([^,\s]+)`, OpEqual},
		{`(\w+)\s+(?:is not|!=|<>)\s+([^,\s]+)`, OpNotEqual},
		{`(\w+)\s+(?:greater than|>)\s+([^,\s]+)`, OpGreaterThan},
		{`(\w+)\s+(?:less than|<)\s+([^,\s]+)`, OpLessThan},
		{`(\w+)\s+(?:contains|includes?|like)\s+([^,\s]+)`, OpLike},
		{`(\w+)\s+(?:starts? with|begins? with)\s+([^,\s]+)`, OpStartsWith},
		{`(\w+)\s+(?:ends? with)\s+([^,\s]+)`, OpEndsWith},
		{`(\w+)\s+(?:is null|is empty)`, OpNull},
		{`(\w+)\s+(?:is not null|is not empty)`, OpNotNull},
	}
	
	for _, p := range patterns {
		re := regexp.MustCompile(p.regex)
		matches := re.FindAllStringSubmatch(query, -1)
		
		for _, match := range matches {
			if len(match) >= 2 {
				field := match[1]
				
				// Find matching field in schema
				var actualField string
				for schemaField := range fieldTypes {
					if nlp.similarStrings(field, schemaField, 0.7) {
						actualField = schemaField
						break
					}
				}
				
				if actualField != "" {
					condition := QueryCondition{
						Field:    actualField,
						Operator: p.operator,
					}
					
					// Add value if pattern includes it
					if len(match) >= 3 && p.operator != OpNull && p.operator != OpNotNull {
						value := strings.Trim(match[2], `"'`)
						
						// Type conversion based on schema
						if fieldType, exists := fieldTypes[actualField]; exists {
							condition.Value = nlp.convertValue(value, fieldType)
						} else {
							condition.Value = value
						}
					}
					
					conditions = append(conditions, condition)
				}
			}
		}
	}
	
	return conditions
}

// extractOrderBy extracts ORDER BY clauses
func (nlp *NLPProcessor) extractOrderBy(query string, tableName string, providers []string) []QueryOrderBy {
	var orderBy []QueryOrderBy
	
	// Get available fields
	var availableFields []string
	for _, providerName := range providers {
		if schema, exists := nlp.schemaCache[providerName]; exists {
			if table, exists := schema.Tables[tableName]; exists {
				for fieldName := range table.Columns {
					availableFields = append(availableFields, fieldName)
				}
			}
		}
	}
	
	patterns := []struct {
		regex     string
		direction SortDirection
	}{
		{`(?:order by|sort by|sorted by)\s+(\w+)\s+(?:desc|descending|reverse)`, Desc},
		{`(?:order by|sort by|sorted by)\s+(\w+)\s+(?:asc|ascending)`, Asc},
		{`(?:order by|sort by|sorted by)\s+(\w+)`, Asc}, // Default ascending
	}
	
	for _, p := range patterns {
		re := regexp.MustCompile(p.regex)
		if matches := re.FindStringSubmatch(query); len(matches) > 1 {
			field := matches[1]
			
			// Find matching field in schema
			for _, schemaField := range availableFields {
				if nlp.similarStrings(field, schemaField, 0.7) {
					orderBy = append(orderBy, QueryOrderBy{
						Field:     schemaField,
						Direction: p.direction,
					})
					break
				}
			}
		}
	}
	
	return orderBy
}

// extractLimit extracts LIMIT clauses
func (nlp *NLPProcessor) extractLimit(query string) int64 {
	patterns := []string{
		`(?:limit|top|first|only)\s+(\d+)`,
		`(\d+)\s+(?:rows?|records?|results?)`,
	}
	
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(query); len(matches) > 1 {
			if limit, err := strconv.ParseInt(matches[1], 10, 64); err == nil {
				return limit
			}
		}
	}
	
	return 0
}

// extractGroupBy extracts GROUP BY clauses
func (nlp *NLPProcessor) extractGroupBy(query string, tableName string, providers []string) []string {
	// Get available fields
	var availableFields []string
	for _, providerName := range providers {
		if schema, exists := nlp.schemaCache[providerName]; exists {
			if table, exists := schema.Tables[tableName]; exists {
				for fieldName := range table.Columns {
					availableFields = append(availableFields, fieldName)
				}
			}
		}
	}
	
	patterns := []string{
		`(?:group by|grouped by|categorize by)\s+(\w+)`,
		`(?:by|per)\s+(\w+)`,
	}
	
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(query); len(matches) > 1 {
			field := matches[1]
			
			for _, schemaField := range availableFields {
				if nlp.similarStrings(field, schemaField, 0.7) {
					return []string{schemaField}
				}
			}
		}
	}
	
	return []string{}
}

// extractAggregateFields extracts fields for aggregation
func (nlp *NLPProcessor) extractAggregateFields(query string, tableName string, providers []string) []string {
	// Get available fields
	var availableFields []string
	for _, providerName := range providers {
		if schema, exists := nlp.schemaCache[providerName]; exists {
			if table, exists := schema.Tables[tableName]; exists {
				for fieldName := range table.Columns {
					availableFields = append(availableFields, fieldName)
				}
			}
		}
	}
	
	// Look for aggregation functions
	aggregateFunctions := []string{"count", "sum", "avg", "average", "min", "max"}
	var fields []string
	
	for _, fn := range aggregateFunctions {
		pattern := fmt.Sprintf(`%s\s*\(?(\w+)?\)?`, fn)
		re := regexp.MustCompile(pattern)
		if matches := re.FindStringSubmatch(query); len(matches) > 1 && matches[1] != "" {
			field := matches[1]
			
			for _, schemaField := range availableFields {
				if nlp.similarStrings(field, schemaField, 0.7) {
					fields = append(fields, fmt.Sprintf("%s(%s)", strings.ToUpper(fn), schemaField))
					break
				}
			}
		} else if strings.Contains(query, fn) {
			// Default aggregation
			fields = append(fields, fmt.Sprintf("%s(*)", strings.ToUpper(fn)))
		}
	}
	
	return fields
}

// extractInsertData extracts data for INSERT operations (simplified)
func (nlp *NLPProcessor) extractInsertData(query string, tableName string, providers []string) map[string]interface{} {
	data := make(map[string]interface{})
	
	// Very basic implementation - in production would need more sophisticated parsing
	if strings.Contains(query, "with") {
		// Pattern: "insert user with name john and email john@example.com"
		parts := strings.Split(query, "with")
		if len(parts) > 1 {
			dataPart := parts[1]
			
			// Look for field=value patterns
			re := regexp.MustCompile(`(\w+)\s+(is\s+|=\s*)?([^,\s]+)`)
			matches := re.FindAllStringSubmatch(dataPart, -1)
			
			for _, match := range matches {
				if len(match) >= 3 {
					field := match[1]
					value := strings.Trim(match[3], `"'`)
					data[field] = value
				}
			}
		}
	}
	
	return data
}

// extractUpdateData extracts data for UPDATE operations (simplified)
func (nlp *NLPProcessor) extractUpdateData(query string, tableName string, providers []string) map[string]interface{} {
	data := make(map[string]interface{})
	
	// Pattern: "update user set name to john"
	if strings.Contains(query, "set") {
		parts := strings.Split(query, "set")
		if len(parts) > 1 {
			dataPart := parts[1]
			// Remove WHERE clause if present
			if whereIndex := strings.Index(dataPart, "where"); whereIndex >= 0 {
				dataPart = dataPart[:whereIndex]
			}
			
			re := regexp.MustCompile(`(\w+)\s+(?:to|=)\s+([^,\s]+)`)
			matches := re.FindAllStringSubmatch(dataPart, -1)
			
			for _, match := range matches {
				if len(match) >= 3 {
					field := match[1]
					value := strings.Trim(match[2], `"'`)
					data[field] = value
				}
			}
		}
	}
	
	return data
}

// Helper functions

// QueryMatch represents a matched query with confidence
type QueryMatch struct {
	Query      *UniversalQuery
	Confidence float64
	Pattern    *CompiledPattern
}

// convertValue converts string value to appropriate type based on schema
func (nlp *NLPProcessor) convertValue(value, dataType string) interface{} {
	switch strings.ToLower(dataType) {
	case "int", "integer", "bigint", "smallint":
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	case "float", "double", "decimal", "numeric":
		if floatVal, err := strconv.ParseFloat(value, 64); err == nil {
			return floatVal
		}
	case "bool", "boolean":
		if boolVal, err := strconv.ParseBool(value); err == nil {
			return boolVal
		}
	case "date", "datetime", "timestamp":
		// Try common date formats
		formats := []string{
			"2006-01-02",
			"2006-01-02 15:04:05",
			"01/02/2006",
			"Jan 2, 2006",
		}
		for _, format := range formats {
			if timeVal, err := time.Parse(format, value); err == nil {
				return timeVal
			}
		}
	}
	
	return value // Default to string
}

// similarStrings checks if two strings are similar within threshold
func (nlp *NLPProcessor) similarStrings(a, b string, threshold float64) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	
	if a == b {
		return true
	}
	
	// Simple similarity based on common characters
	common := 0
	for _, char := range a {
		if strings.ContainsRune(b, char) {
			common++
		}
	}
	
	similarity := float64(common) / float64(len(a)+len(b)-common)
	return similarity >= threshold
}

// contains checks if slice contains string
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// enhanceWithSchemaContext enhances the parsed query with schema context
func (nlp *NLPProcessor) enhanceWithSchemaContext(query *UniversalQuery, providers []string) (*UniversalQuery, error) {
	// Add suggested joins based on relationships
	if query.Operation == OpSelect && query.Collection != "" {
		relationships := nlp.findRelationships(query.Collection, providers)
		if len(relationships) > 0 {
			// For now, just add as metadata comment
			if query.RawQuery == "" {
				query.RawQuery = fmt.Sprintf("-- Available relationships: %d", len(relationships))
			}
		}
	}
	
	// Validate field names against schema
	if query.Collection != "" {
		if err := nlp.validateFields(query, providers); err != nil {
			return nil, fmt.Errorf("field validation failed: %w", err)
		}
	}
	
	return query, nil
}

// findRelationships finds relationships for a table
func (nlp *NLPProcessor) findRelationships(tableName string, providers []string) []Relationship {
	var relationships []Relationship
	
	for _, providerName := range providers {
		if schema, exists := nlp.schemaCache[providerName]; exists {
			if table, exists := schema.Tables[tableName]; exists {
				relationships = append(relationships, table.Relationships...)
			}
		}
	}
	
	return relationships
}

// validateFields validates field names against schema
func (nlp *NLPProcessor) validateFields(query *UniversalQuery, providers []string) error {
	// Get all valid field names for the collection
	validFields := make(map[string]bool)
	
	for _, providerName := range providers {
		if schema, exists := nlp.schemaCache[providerName]; exists {
			if table, exists := schema.Tables[query.Collection]; exists {
				for fieldName := range table.Columns {
					validFields[fieldName] = true
				}
			}
		}
	}
	
	// Check query fields
	for _, field := range query.Fields {
		if !validFields[field] && field != "*" {
			return fmt.Errorf("field '%s' not found in table '%s'", field, query.Collection)
		}
	}
	
	// Check WHERE condition fields
	for _, condition := range query.Where {
		if !validFields[condition.Field] {
			return fmt.Errorf("field '%s' in WHERE condition not found in table '%s'", condition.Field, query.Collection)
		}
	}
	
	// Check ORDER BY fields
	for _, order := range query.OrderBy {
		if !validFields[order.Field] {
			return fmt.Errorf("field '%s' in ORDER BY not found in table '%s'", order.Field, query.Collection)
		}
	}
	
	return nil
}

// refreshSchemaCache refreshes the schema cache for specified providers
func (nlp *NLPProcessor) refreshSchemaCache(ctx context.Context, providers []string) error {
	for _, providerName := range providers {
		// Check if cache is fresh (less than 1 hour old)
		if schema, exists := nlp.schemaCache[providerName]; exists {
			if time.Since(schema.LastUpdated) < time.Hour {
				continue
			}
		}
		
		// Refresh schema from provider
		if err := nlp.loadSchemaFromProvider(ctx, providerName); err != nil {
			return fmt.Errorf("failed to load schema for provider %s: %w", providerName, err)
		}
	}
	
	return nil
}

// loadSchemaFromProvider loads schema information from a provider
func (nlp *NLPProcessor) loadSchemaFromProvider(ctx context.Context, providerName string) error {
	provider, err := nlp.manager.GetProvider(providerName)
	if err != nil {
		return err
	}
	
	// Get table names
	tables, err := provider.GetTableNames(ctx)
	if err != nil {
		return fmt.Errorf("failed to get table names: %w", err)
	}
	
	schema := &SchemaContext{
		Provider:     providerName,
		DatabaseType: provider.GetDatabaseType(),
		Tables:       make(map[string]*TableMetadata),
		LastUpdated:  time.Now(),
	}
	
	// Load metadata for each table
	for _, tableName := range tables {
		tableMetadata := &TableMetadata{
			Name:    tableName,
			Columns: make(map[string]*ColumnMetadata),
		}
		
		// For now, create basic metadata
		// In a full implementation, this would query INFORMATION_SCHEMA
		// or equivalent for detailed column information
		schema.Tables[tableName] = tableMetadata
	}
	
	nlp.schemaCache[providerName] = schema
	return nil
}

// initializeQueryPatterns initializes regex patterns for query parsing
func initializeQueryPatterns() *QueryPatterns {
	return &QueryPatterns{
		Select: []*CompiledPattern{
			{
				Pattern:     regexp.MustCompile(`(?:show|get|find|select|list|display|retrieve)\s+(?:all\s+)?(?:the\s+)?(?:data|records|rows|info|information)?(?:\s+from|\s+in|\s+of)?\s+\w+`),
				Operation:   OpSelect,
				Confidence:  0.8,
				Description: "SELECT-like queries",
			},
			{
				Pattern:     regexp.MustCompile(`(?:what|which)\s+.*\s+(?:from|in)\s+\w+`),
				Operation:   OpSelect,
				Confidence:  0.7,
				Description: "Question-style SELECT queries",
			},
		},
		Count: []*CompiledPattern{
			{
				Pattern:     regexp.MustCompile(`(?:count|how many)\s+.*\s+(?:in|from)\s+\w+`),
				Operation:   OpCount,
				Confidence:  0.9,
				Description: "COUNT queries",
			},
		},
		Insert: []*CompiledPattern{
			{
				Pattern:     regexp.MustCompile(`(?:insert|add|create)\s+.*\s+(?:into|in|to)\s+\w+`),
				Operation:   OpInsert,
				Confidence:  0.8,
				Description: "INSERT queries",
			},
		},
		Update: []*CompiledPattern{
			{
				Pattern:     regexp.MustCompile(`(?:update|modify|change|set)\s+\w+\s+.*\s+(?:set|to)`),
				Operation:   OpUpdate,
				Confidence:  0.8,
				Description: "UPDATE queries",
			},
		},
		Delete: []*CompiledPattern{
			{
				Pattern:     regexp.MustCompile(`(?:delete|remove)\s+.*\s+(?:from|in)\s+\w+`),
				Operation:   OpDelete,
				Confidence:  0.9,
				Description: "DELETE queries",
			},
		},
		Aggregate: []*CompiledPattern{
			{
				Pattern:     regexp.MustCompile(`(?:sum|average|avg|min|max|total)\s+.*\s+(?:by|from|in)\s+\w+`),
				Operation:   OpAggregate,
				Confidence:  0.8,
				Description: "Aggregate queries",
			},
		},
	}
}