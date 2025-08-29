package services

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	_ "github.com/mattn/go-sqlite3"
	"github.com/mcpdb/mcpdb/internal/config"
	"github.com/mcpdb/mcpdb/internal/mcp"
)

// DatabaseService provides a unified interface for database operations
type DatabaseService struct {
	config *config.Config
}

// NewDatabaseService creates a new database service
func NewDatabaseService(cfg *config.Config) *DatabaseService {
	return &DatabaseService{
		config: cfg,
	}
}

// GetSchema retrieves the schema for a given database
func (s *DatabaseService) GetSchema(ctx context.Context, databaseName string) (string, error) {
	dbPath := filepath.Join(s.config.Databases.DefaultPath, databaseName)
	if !strings.HasSuffix(databaseName, ".db") {
		dbPath += ".db"
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return "", fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	// Get table names
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return "", fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var schema strings.Builder
	schema.WriteString("Database Schema:\n")
	schema.WriteString("================\n\n")

	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return "", fmt.Errorf("failed to scan table name: %w", err)
		}

		// Get table info
		tableInfo, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", tableName))
		if err != nil {
			return "", fmt.Errorf("failed to get table info for %s: %w", tableName, err)
		}

		schema.WriteString(fmt.Sprintf("Table: %s\n", tableName))
		schema.WriteString("--------------\n")
		schema.WriteString("Columns:\n")

		for tableInfo.Next() {
			var cid int
			var name, dataType string
			var notNull int
			var defaultValue sql.NullString
			var pk int

			if err := tableInfo.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
				return "", fmt.Errorf("failed to scan column info: %w", err)
			}

			constraints := []string{}
			if notNull != 0 {
				constraints = append(constraints, "NOT NULL")
			}
			if pk != 0 {
				constraints = append(constraints, "PRIMARY KEY")
			}

			constraintStr := ""
			if len(constraints) > 0 {
				constraintStr = " [" + strings.Join(constraints, ", ") + "]"
			}

			schema.WriteString(fmt.Sprintf("  - %s (%s)%s\n", name, dataType, constraintStr))
		}
		schema.WriteString("\n")
		tableInfo.Close()
	}

	return schema.String(), nil
}

// ExecuteSQL executes a SQL query and returns the results
func (s *DatabaseService) ExecuteSQL(ctx context.Context, databaseName, sqlQuery string) (*mcp.QueryResult, error) {
	dbPath := filepath.Join(s.config.Databases.DefaultPath, databaseName)
	if !strings.HasSuffix(databaseName, ".db") {
		dbPath += ".db"
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	rows, err := db.Query(sqlQuery)
	if err != nil {
		return &mcp.QueryResult{
			SQL:   sqlQuery,
			Error: err.Error(),
		}, nil
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	var allRows [][]interface{}
	rowCount := 0

	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		allRows = append(allRows, values)
		rowCount++
	}

	return &mcp.QueryResult{
		SQL:      sqlQuery,
		Columns:  columns,
		Rows:     allRows,
		RowCount: rowCount,
	}, nil
}

// ValidateConfig checks if the configuration is valid for database operations
func (s *DatabaseService) ValidateConfig() error {
	if s.config.Databases.DefaultPath == "" {
		return fmt.Errorf("database default path is not configured")
	}
	return nil
}