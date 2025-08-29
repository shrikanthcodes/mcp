package database

import (
	"database/sql"
	"fmt"
	"strings"
)

// SchemaService provides database schema operations
type SchemaService struct {
	pool *ConnectionPool
}

// NewSchemaService creates a new schema service
func NewSchemaService(pool *ConnectionPool) *SchemaService {
	return &SchemaService{
		pool: pool,
	}
}

// GetDatabaseSchema returns the complete schema of a database
func (s *SchemaService) GetDatabaseSchema(databaseName string) (string, error) {
	db, err := s.pool.GetConnection(databaseName)
	if err != nil {
		return "", err
	}
	defer s.pool.CloseConnection(db)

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

// GetTableNames returns a list of table names in the database
func (s *SchemaService) GetTableNames(databaseName string) ([]string, error) {
	db, err := s.pool.GetConnection(databaseName)
	if err != nil {
		return nil, err
	}
	defer s.pool.CloseConnection(db)

	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var tableNames []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return nil, fmt.Errorf("failed to scan table name: %w", err)
		}
		tableNames = append(tableNames, tableName)
	}

	return tableNames, nil
}

// GenerateDDL generates CREATE TABLE statements for specified tables or all tables
func (s *SchemaService) GenerateDDL(databaseName string, tableNames ...string) (string, error) {
	db, err := s.pool.GetConnection(databaseName)
	if err != nil {
		return "", err
	}
	defer s.pool.CloseConnection(db)

	// If no table names provided, get all tables
	if len(tableNames) == 0 {
		allTables, err := s.GetTableNames(databaseName)
		if err != nil {
			return "", err
		}
		tableNames = allTables
	}

	var ddlBuilder strings.Builder
	ddlBuilder.WriteString("-- DDL Statements\n")
	ddlBuilder.WriteString("-- ===============\n\n")

	for _, tableName := range tableNames {
		// Get the CREATE TABLE statement
		var createStmt string
		err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name=?", tableName).Scan(&createStmt)
		if err != nil {
			return "", fmt.Errorf("failed to get DDL for table %s: %w", tableName, err)
		}

		ddlBuilder.WriteString(fmt.Sprintf("-- Table: %s\n", tableName))
		ddlBuilder.WriteString(createStmt)
		ddlBuilder.WriteString(";\n\n")
	}

	return ddlBuilder.String(), nil
}
