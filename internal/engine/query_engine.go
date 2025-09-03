package engine

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"

	"github.com/mcpdb/mcpdb/internal/contracts"
)

// StandardQueryEngine implements QueryEngine for Postgres, MySQL, and SQLite
type StandardQueryEngine struct {
	db      *sqlx.DB
	dialect string
	maxRows int
}

// NewQueryEngine creates a new query engine for the specified dialect
func NewQueryEngine(dsn, dialect string, maxRows int) (*StandardQueryEngine, error) {
	var driverName string
	switch strings.ToLower(dialect) {
	case "postgres", "postgresql":
		driverName = "postgres"
		dialect = "postgres"
	case "mysql":
		driverName = "mysql"
		dialect = "mysql"
	case "sqlite", "sqlite3":
		driverName = "sqlite3"
		dialect = "sqlite"
	default:
		return nil, fmt.Errorf("unsupported dialect: %s", dialect)
	}

	db, err := sqlx.Connect(driverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	return &StandardQueryEngine{
		db:      db,
		dialect: dialect,
		maxRows: maxRows,
	}, nil
}

// DescribeSchema returns a normalized schema snapshot
func (e *StandardQueryEngine) DescribeSchema(ctx context.Context) (contracts.SchemaSnap, error) {
	tables, err := e.getTables(ctx)
	if err != nil {
		return contracts.SchemaSnap{}, err
	}

	var schemaSnap contracts.SchemaSnap
	schemaSnap.Dialect = e.dialect
	schemaSnap.DB = e.getDatabaseName()
	schemaSnap.Limits.MaxRows = e.maxRows

	for _, tableName := range tables {
		table := contracts.Table{Name: tableName}
		
		// Get columns
		columns, err := e.getColumns(ctx, tableName)
		if err != nil {
			return contracts.SchemaSnap{}, fmt.Errorf("failed to get columns for table %s: %w", tableName, err)
		}
		table.Columns = columns

		// Get foreign keys
		fks, err := e.getForeignKeys(ctx, tableName)
		if err != nil {
			return contracts.SchemaSnap{}, fmt.Errorf("failed to get foreign keys for table %s: %w", tableName, err)
		}
		table.FKs = fks

		schemaSnap.Tables = append(schemaSnap.Tables, table)
	}

	return schemaSnap, nil
}

// Query executes a SQL query and returns results
func (e *StandardQueryEngine) Query(ctx context.Context, sql string, args ...any) (contracts.Rows, error) {
	rows, err := e.db.QueryxContext(ctx, sql, args...)
	if err != nil {
		return contracts.Rows{}, fmt.Errorf("query execution failed: %w", err)
	}
	defer rows.Close()

	var results []map[string]interface{}
	count := 0

	for rows.Next() && count < e.maxRows {
		row := make(map[string]interface{})
		if err := rows.MapScan(row); err != nil {
			return contracts.Rows{}, fmt.Errorf("failed to scan row: %w", err)
		}
		
		// Convert []byte to string for better JSON serialization
		for k, v := range row {
			if bytes, ok := v.([]byte); ok {
				row[k] = string(bytes)
			}
		}
		
		results = append(results, row)
		count++
	}

	hasMore := false
	if count == e.maxRows {
		// Check if there are more rows
		if rows.Next() {
			hasMore = true
		}
	}

	return contracts.Rows{
		Items:   results,
		Count:   count,
		HasMore: hasMore,
	}, nil
}

// Explain returns the query execution plan
func (e *StandardQueryEngine) Explain(ctx context.Context, sql string) (string, error) {
	var explainQuery string
	switch e.dialect {
	case "postgres":
		explainQuery = "EXPLAIN " + sql
	case "mysql":
		explainQuery = "EXPLAIN " + sql
	case "sqlite":
		explainQuery = "EXPLAIN QUERY PLAN " + sql
	default:
		return "", fmt.Errorf("explain not supported for dialect: %s", e.dialect)
	}

	rows, err := e.db.QueryContext(ctx, explainQuery)
	if err != nil {
		return "", fmt.Errorf("explain failed: %w", err)
	}
	defer rows.Close()

	var result strings.Builder
	columns, err := rows.Columns()
	if err != nil {
		return "", err
	}

	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return "", err
		}

		for i, val := range values {
			if i > 0 {
				result.WriteString(" | ")
			}
			if val != nil {
				result.WriteString(fmt.Sprintf("%v", val))
			} else {
				result.WriteString("<nil>")
			}
		}
		result.WriteString("\n")
	}

	return result.String(), nil
}

// Close closes the database connection
func (e *StandardQueryEngine) Close() error {
	if e.db != nil {
		return e.db.Close()
	}
	return nil
}

// Helper methods for schema introspection

func (e *StandardQueryEngine) getTables(ctx context.Context) ([]string, error) {
	var query string
	switch e.dialect {
	case "postgres":
		query = `SELECT table_name FROM information_schema.tables 
				WHERE table_schema = 'public' AND table_type = 'BASE TABLE' 
				ORDER BY table_name`
	case "mysql":
		query = `SELECT table_name FROM information_schema.tables 
				WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' 
				ORDER BY table_name`
	case "sqlite":
		query = `SELECT name FROM sqlite_master 
				WHERE type='table' AND name NOT LIKE 'sqlite_%' 
				ORDER BY name`
	default:
		return nil, fmt.Errorf("unsupported dialect for table listing: %s", e.dialect)
	}

	rows, err := e.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return nil, err
		}
		tables = append(tables, tableName)
	}

	return tables, nil
}

func (e *StandardQueryEngine) getColumns(ctx context.Context, tableName string) ([]contracts.Column, error) {
	var query string
	var args []interface{}

	switch e.dialect {
	case "postgres":
		query = `SELECT column_name, data_type, 
				CASE WHEN column_name = ANY(
					SELECT kc.column_name 
					FROM information_schema.key_column_usage kc
					JOIN information_schema.table_constraints tc 
						ON kc.constraint_name = tc.constraint_name
					WHERE tc.table_name = $1 AND tc.constraint_type = 'PRIMARY KEY'
				) THEN true ELSE false END as is_primary_key
				FROM information_schema.columns 
				WHERE table_name = $1 AND table_schema = 'public'
				ORDER BY ordinal_position`
		args = []interface{}{tableName}
	case "mysql":
		query = `SELECT column_name, data_type,
				CASE WHEN column_key = 'PRI' THEN true ELSE false END as is_primary_key
				FROM information_schema.columns 
				WHERE table_name = ? AND table_schema = DATABASE()
				ORDER BY ordinal_position`
		args = []interface{}{tableName}
	case "sqlite":
		query = `PRAGMA table_info(` + tableName + `)`
	default:
		return nil, fmt.Errorf("unsupported dialect for column listing: %s", e.dialect)
	}

	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var columns []contracts.Column

	if e.dialect == "sqlite" {
		// SQLite PRAGMA returns: cid, name, type, notnull, dflt_value, pk
		for rows.Next() {
			var cid, notNull, pk int
			var name, dataType string
			var defaultValue sql.NullString

			if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
				return nil, err
			}

			columns = append(columns, contracts.Column{
				Name: name,
				Type: dataType,
				PK:   pk != 0,
			})
		}
	} else {
		// Postgres/MySQL
		for rows.Next() {
			var name, dataType string
			var isPK bool

			if err := rows.Scan(&name, &dataType, &isPK); err != nil {
				return nil, err
			}

			columns = append(columns, contracts.Column{
				Name: name,
				Type: dataType,
				PK:   isPK,
			})
		}
	}

	return columns, nil
}

func (e *StandardQueryEngine) getForeignKeys(ctx context.Context, tableName string) ([]contracts.FK, error) {
	var query string
	var args []interface{}

	switch e.dialect {
	case "postgres":
		query = `SELECT kcu.column_name, ccu.table_name, ccu.column_name
				FROM information_schema.key_column_usage kcu
				JOIN information_schema.constraint_column_usage ccu
					ON kcu.constraint_name = ccu.constraint_name
				JOIN information_schema.table_constraints tc
					ON kcu.constraint_name = tc.constraint_name
				WHERE tc.constraint_type = 'FOREIGN KEY'
					AND kcu.table_name = $1
					AND kcu.table_schema = 'public'`
		args = []interface{}{tableName}
	case "mysql":
		query = `SELECT kcu.column_name, kcu.referenced_table_name, kcu.referenced_column_name
				FROM information_schema.key_column_usage kcu
				WHERE kcu.table_name = ? 
					AND kcu.table_schema = DATABASE()
					AND kcu.referenced_table_name IS NOT NULL`
		args = []interface{}{tableName}
	case "sqlite":
		query = `PRAGMA foreign_key_list(` + tableName + `)`
	default:
		return nil, fmt.Errorf("unsupported dialect for foreign key listing: %s", e.dialect)
	}

	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var fks []contracts.FK

	if e.dialect == "sqlite" {
		// SQLite PRAGMA returns: id, seq, table, from, to, on_update, on_delete, match
		for rows.Next() {
			var id, seq int
			var table, from, to, onUpdate, onDelete, match string

			if err := rows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); err != nil {
				return nil, err
			}

			fks = append(fks, contracts.FK{
				Column:    from,
				RefTable:  table,
				RefColumn: to,
			})
		}
	} else {
		// Postgres/MySQL
		for rows.Next() {
			var column, refTable, refColumn string

			if err := rows.Scan(&column, &refTable, &refColumn); err != nil {
				return nil, err
			}

			fks = append(fks, contracts.FK{
				Column:    column,
				RefTable:  refTable,
				RefColumn: refColumn,
			})
		}
	}

	return fks, nil
}

func (e *StandardQueryEngine) getDatabaseName() string {
	switch e.dialect {
	case "sqlite":
		return "main"
	default:
		var dbName string
		e.db.QueryRow("SELECT DATABASE()").Scan(&dbName)
		if dbName == "" {
			return "unknown"
		}
		return dbName
	}
}