package security

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mcpdb/mcpdb/internal/contracts"
)

// StandardRiskGate implements SQL safety analysis
type StandardRiskGate struct {
	config RiskGateConfig
}

// RiskGateConfig holds configuration for risk analysis
type RiskGateConfig struct {
	MaxRowsWithoutLimit int      `json:"max_rows_without_limit"`
	BlockedStatements   []string `json:"blocked_statements"`
	RequireLimit        bool     `json:"require_limit"`
	AllowWildcardSelect bool     `json:"allow_wildcard_select"`
}

// DefaultRiskGateConfig returns default configuration
func DefaultRiskGateConfig() RiskGateConfig {
	return RiskGateConfig{
		MaxRowsWithoutLimit: 1000,
		BlockedStatements: []string{
			"DROP", "DELETE", "UPDATE", "INSERT", "CREATE", "ALTER",
			"TRUNCATE", "COPY", "BULK", "LOAD DATA", "MERGE",
		},
		RequireLimit:        true,
		AllowWildcardSelect: false,
	}
}

// NewStandardRiskGate creates a new risk gate with configuration
func NewStandardRiskGate(config RiskGateConfig) *StandardRiskGate {
	return &StandardRiskGate{
		config: config,
	}
}

// NewDefaultRiskGate creates a risk gate with default configuration
func NewDefaultRiskGate() *StandardRiskGate {
	return NewStandardRiskGate(DefaultRiskGateConfig())
}

// Parse analyzes SQL for safety and returns risk level with reason
func (g *StandardRiskGate) Parse(sql string, dialect string) (contracts.RiskLevel, string) {
	sql = strings.TrimSpace(sql)
	sqlUpper := strings.ToUpper(sql)

	// Check for empty query
	if sql == "" {
		return contracts.Block, "empty query"
	}

	// Check for multiple statements
	if g.hasMultipleStatements(sql) {
		return contracts.Block, "multiple statements not allowed"
	}

	// Check for blocked statement types
	if blocked, reason := g.checkBlockedStatements(sqlUpper); blocked {
		return contracts.Block, reason
	}

	// Check for dangerous patterns
	if dangerous, reason := g.checkDangerousPatterns(sql, dialect); dangerous {
		return contracts.Block, reason
	}

	// Check SELECT-specific rules
	if strings.HasPrefix(sqlUpper, "SELECT") {
		return g.analyzeSelectQuery(sql, sqlUpper, dialect)
	}

	// If we get here, it's probably a safe query
	return contracts.Safe, "query appears safe"
}

// hasMultipleStatements checks for multiple SQL statements
func (g *StandardRiskGate) hasMultipleStatements(sql string) bool {
	// Simple check for semicolons (not perfect but good for basic protection)
	semicolonCount := strings.Count(sql, ";")
	
	// Allow one trailing semicolon
	if semicolonCount <= 1 && strings.HasSuffix(strings.TrimSpace(sql), ";") {
		return false
	}
	
	return semicolonCount > 0
}

// checkBlockedStatements checks for dangerous SQL statement types
func (g *StandardRiskGate) checkBlockedStatements(sqlUpper string) (bool, string) {
	for _, blocked := range g.config.BlockedStatements {
		if strings.HasPrefix(sqlUpper, blocked+" ") || strings.HasPrefix(sqlUpper, blocked+"\t") || strings.HasPrefix(sqlUpper, blocked+"\n") {
			return true, fmt.Sprintf("%s statements are not allowed", blocked)
		}
	}
	return false, ""
}

// checkDangerousPatterns checks for dangerous SQL patterns
func (g *StandardRiskGate) checkDangerousPatterns(sql, dialect string) (bool, string) {
	dangerousPatterns := []struct {
		pattern string
		reason  string
	}{
		{`(?i)\bCOPY\b`, "COPY statements not allowed"},
		{`(?i)\bUNION\s+ALL\b.*\bFROM\s+\w+`, "UNION ALL with unknown tables"},
		{`(?i)\b(xp_|sp_)\w+`, "system stored procedures not allowed"},
		{`(?i)\bEXEC\b|\bEXECUTE\b`, "dynamic SQL execution not allowed"},
		{`(?i)\bINTO\s+OUTFILE\b|\bINTO\s+DUMPFILE\b`, "file operations not allowed"},
		{`(?i)\bLOAD_FILE\b|\bLOAD\s+DATA\b`, "file loading operations not allowed"},
		{`--[^']*$|/\*.*?\*/`, "SQL comments might indicate injection"},
	}

	for _, pattern := range dangerousPatterns {
		matched, _ := regexp.MatchString(pattern.pattern, sql)
		if matched {
			return true, pattern.reason
		}
	}

	return false, ""
}

// analyzeSelectQuery analyzes SELECT queries for safety
func (g *StandardRiskGate) analyzeSelectQuery(sql, sqlUpper, dialect string) (contracts.RiskLevel, string) {
	warnings := []string{}
	
	// Check for LIMIT clause
	hasLimit := g.hasLimitClause(sqlUpper, dialect)
	if g.config.RequireLimit && !hasLimit {
		return contracts.Block, "LIMIT clause is required for SELECT queries"
	}

	// Check for wildcard select on potentially wide tables
	if !g.config.AllowWildcardSelect && g.hasWildcardSelect(sqlUpper) {
		if !hasLimit {
			return contracts.Block, "SELECT * without LIMIT not allowed"
		}
		warnings = append(warnings, "wildcard select detected")
	}

	// Check for potential performance issues
	if g.hasPotentialPerformanceIssues(sqlUpper) {
		warnings = append(warnings, "query may have performance implications")
	}

	// Check for ORDER BY with LIMIT (good for pagination)
	if hasLimit && !g.hasOrderBy(sqlUpper) {
		warnings = append(warnings, "LIMIT without ORDER BY may return inconsistent results")
	}

	// Return appropriate level based on warnings
	if len(warnings) > 0 {
		return contracts.Warn, strings.Join(warnings, "; ")
	}

	return contracts.Safe, "SELECT query appears safe"
}

// hasLimitClause checks if query has LIMIT clause
func (g *StandardRiskGate) hasLimitClause(sqlUpper, dialect string) bool {
	switch dialect {
	case "postgres", "mysql", "sqlite":
		return strings.Contains(sqlUpper, " LIMIT ")
	default:
		// For other dialects, assume LIMIT syntax
		return strings.Contains(sqlUpper, " LIMIT ")
	}
}

// hasWildcardSelect checks for SELECT *
func (g *StandardRiskGate) hasWildcardSelect(sqlUpper string) bool {
	// Simple regex to match SELECT *
	matched, _ := regexp.MatchString(`(?i)SELECT\s+\*`, sqlUpper)
	return matched
}

// hasOrderBy checks for ORDER BY clause
func (g *StandardRiskGate) hasOrderBy(sqlUpper string) bool {
	return strings.Contains(sqlUpper, " ORDER BY ")
}

// hasPotentialPerformanceIssues checks for patterns that might cause performance issues
func (g *StandardRiskGate) hasPotentialPerformanceIssues(sqlUpper string) bool {
	performancePatterns := []string{
		"LIKE '%", // Leading wildcard
		"NOT EXISTS", // Can be expensive
		"NOT IN", // Can be expensive with NULLs
	}

	for _, pattern := range performancePatterns {
		if strings.Contains(sqlUpper, pattern) {
			return true
		}
	}

	return false
}

// SQLPatcher provides SQL patching functionality to enforce safety
type SQLPatcher struct {
	maxRows     int
	pageSize    int
	defaultSort string
}

// NewSQLPatcher creates a new SQL patcher
func NewSQLPatcher(maxRows, pageSize int) *SQLPatcher {
	return &SQLPatcher{
		maxRows:     maxRows,
		pageSize:    pageSize,
		defaultSort: "1", // Sort by first column as fallback
	}
}

// PatchSQL modifies SQL to enforce safety constraints
func (p *SQLPatcher) PatchSQL(sql, dialect string) (string, []string) {
	warnings := []string{}
	sqlUpper := strings.ToUpper(strings.TrimSpace(sql))
	
	// Only patch SELECT statements
	if !strings.HasPrefix(sqlUpper, "SELECT") {
		return sql, warnings
	}

	// Inject LIMIT if missing
	if !strings.Contains(sqlUpper, " LIMIT ") {
		limitValue := p.pageSize
		if limitValue > p.maxRows {
			limitValue = p.maxRows
		}
		
		sql = strings.TrimRight(sql, ";") + fmt.Sprintf(" LIMIT %d", limitValue)
		warnings = append(warnings, "LIMIT injected")
	}

	// Add ORDER BY if missing and we added LIMIT
	if strings.Contains(strings.ToUpper(sql), " LIMIT ") && !strings.Contains(sqlUpper, " ORDER BY ") {
		// Insert ORDER BY before LIMIT
		limitIndex := strings.LastIndex(strings.ToUpper(sql), " LIMIT ")
		if limitIndex > 0 {
			orderBy := fmt.Sprintf(" ORDER BY %s", p.defaultSort)
			sql = sql[:limitIndex] + orderBy + sql[limitIndex:]
			warnings = append(warnings, "ORDER BY added for consistent pagination")
		}
	}

	return sql, warnings
}

