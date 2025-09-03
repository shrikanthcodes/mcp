package contracts

import (
	"context"
	"time"
)

// QueryEngine provides database query execution interface
type QueryEngine interface {
	DescribeSchema(ctx context.Context) (SchemaSnap, error)
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	Explain(ctx context.Context, sql string) (string, error)
}

// RiskLevel represents the safety assessment of SQL queries
type RiskLevel int

const (
	Safe  RiskLevel = iota // Safe to execute
	Warn                   // Execute with warnings
	Block                  // Block execution
)

// RiskGate analyzes SQL queries for safety
type RiskGate interface {
	Parse(sql string, dialect string) (level RiskLevel, reason string)
}

// NLSQLService provides natural language to SQL conversion
type NLSQLService interface {
    GenerateSQL(ctx context.Context, request NLSQLRequest) (*NLSQLResponse, error)
}

// NLSQLRequest represents a natural language to SQL request
type NLSQLRequest struct {
	Question    string                 `json:"question"`
	SchemaJSON  string                 `json:"schema_json"`
	Constraints map[string]interface{} `json:"constraints,omitempty"`
}

// NLSQLResponse represents the response from SQL generation
type NLSQLResponse struct {
	SQL                    string   `json:"sql"`
	Reasoning              string   `json:"reasoning"`
	RequiresDisambiguation bool     `json:"requires_disambiguation"`
	Followups              []string `json:"followups"`
	Confidence             float32  `json:"confidence,omitempty"`
}

// SchemaSnap represents a normalized database schema snapshot
type SchemaSnap struct {
	Dialect string `json:"dialect"`
	DB      string `json:"db"`
	Tables  []Table `json:"tables"`
	Limits  struct {
		MaxRows int `json:"max_rows"`
	} `json:"limits"`
}

// Table represents a database table with its columns and relationships
type Table struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
	FKs     []FK     `json:"fks"`
}

// Column represents a table column with metadata
type Column struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	PK         bool     `json:"pk"`
	EnumSample []string `json:"enum_sample,omitempty"`
}

// FK represents a foreign key relationship
type FK struct {
	Column    string `json:"column"`
	RefTable  string `json:"ref_table"`
	RefColumn string `json:"ref_column"`
}

// Rows represents query result data
type Rows struct {
	PageToken string                   `json:"page_token,omitempty"`
	Items     []map[string]interface{} `json:"items"`
	Count     int                      `json:"count"`
	HasMore   bool                     `json:"has_more"`
}

// QueryResponse represents the complete response from a query execution
type QueryResponse struct {
	SQL               string    `json:"sql"`
	Warnings          []string  `json:"warnings,omitempty"`
	Rows              Rows      `json:"rows"`
	Explain           string    `json:"explain,omitempty"`
	Followups         []string  `json:"followups,omitempty"`
	MetricsID         string    `json:"metrics_id"`
	ExecutionTime     int64     `json:"execution_time_ms"`
	Blocked           bool      `json:"blocked,omitempty"`
	BlockedReason     string    `json:"blocked_reason,omitempty"`
	GeneratedAt       time.Time `json:"generated_at"`
}