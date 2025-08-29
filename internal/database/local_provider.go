package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// LocalProvider implements DatabaseProvider for local databases
type LocalProvider struct {
	config    ProviderConfig
	db        *sqlx.DB
	schema    *SchemaService
	proxyConn *ProxyConnection
	proxyMgr  *ProxyManager
}

// NewLocalProvider creates a new local database provider
func NewLocalProvider(config ProviderConfig) (*LocalProvider, error) {
	if err := ValidateConfig(config); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	provider := &LocalProvider{
		config:   config,
		proxyMgr: NewProxyManager(),
	}

	return provider, nil
}

// Connect establishes connection to the local database
func (p *LocalProvider) Connect(ctx context.Context) error {
	// Handle proxy connection if configured
	if p.config.Proxy != nil && p.config.Proxy.Type != ProxyTypeNone {
		proxyConn, err := p.proxyMgr.GetProxyConnection(p.config.Proxy, p.config.Name)
		if err != nil {
			return fmt.Errorf("failed to setup proxy connection: %w", err)
		}
		p.proxyConn = proxyConn
	}

	driverName, dataSourceName, err := p.buildConnectionString()
	if err != nil {
		return fmt.Errorf("failed to build connection string: %w", err)
	}

	db, err := sqlx.ConnectContext(ctx, driverName, dataSourceName)
	if err != nil {
		return fmt.Errorf("failed to connect to %s database: %w", p.config.DatabaseType, err)
	}

	// Configure connection pool
	p.configureConnectionPool(db)

	// Test the connection
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("failed to ping database: %w", err)
	}

	p.db = db

	// Create schema service - we'll need to make this database-type aware
	connectionPool := &ConnectionPool{
		config: &ConnectionConfig{
			DefaultPath:     "/tmp", // This will be updated to be more flexible
			MaxOpenConns:    p.config.MaxOpenConns,
			MaxIdleConns:    p.config.MaxIdleConns,
			ConnMaxLifetime: p.config.ConnMaxLifetime,
		},
		dbConfigs: map[string]DatabaseConfig{
			p.config.Name: p.convertToLegacyConfig(),
		},
	}
	p.schema = NewSchemaService(connectionPool)

	return nil
}

// Disconnect closes the database connection
func (p *LocalProvider) Disconnect(ctx context.Context) error {
	// Close proxy connection if exists
	if p.proxyConn != nil {
		p.proxyConn.Stop()
		p.proxyConn = nil
	}

	// Clean up proxy manager
	if p.proxyMgr != nil {
		p.proxyMgr.Cleanup()
	}

	if p.db != nil {
		return p.db.Close()
	}
	return nil
}

// Ping tests the database connection
func (p *LocalProvider) Ping(ctx context.Context) error {
	if p.db == nil {
		return fmt.Errorf("not connected to database")
	}
	return p.db.PingContext(ctx)
}

// GetConnection returns the database connection
func (p *LocalProvider) GetConnection() (*sqlx.DB, error) {
	if p.db == nil {
		return nil, fmt.Errorf("not connected to database")
	}
	return p.db, nil
}

// GetSchema returns the database schema
func (p *LocalProvider) GetSchema(ctx context.Context) (string, error) {
	if p.db == nil {
		return "", fmt.Errorf("not connected to database")
	}

	switch p.config.DatabaseType {
	case SQLite:
		return p.getSQLiteSchema(ctx)
	case MySQL:
		return p.getMySQLSchema(ctx)
	case PostgreSQL:
		return p.getPostgreSQLSchema(ctx)
	default:
		return "", fmt.Errorf("unsupported database type: %s", p.config.DatabaseType)
	}
}

// GetTableNames returns list of table names
func (p *LocalProvider) GetTableNames(ctx context.Context) ([]string, error) {
	if p.db == nil {
		return nil, fmt.Errorf("not connected to database")
	}

	var query string
	switch p.config.DatabaseType {
	case SQLite:
		query = "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
	case MySQL:
		query = "SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() ORDER BY table_name"
	case PostgreSQL:
		query = "SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename"
	default:
		return nil, fmt.Errorf("unsupported database type: %s", p.config.DatabaseType)
	}

	rows, err := p.db.QueryContext(ctx, query)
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

// GenerateDDL generates CREATE TABLE statements
func (p *LocalProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
	if p.db == nil {
		return "", fmt.Errorf("not connected to database")
	}

	// If no table names provided, get all tables
	if len(tableNames) == 0 {
		allTables, err := p.GetTableNames(ctx)
		if err != nil {
			return "", err
		}
		tableNames = allTables
	}

	var ddlBuilder strings.Builder
	ddlBuilder.WriteString(fmt.Sprintf("-- DDL Statements for %s Database\n", p.config.DatabaseType))
	ddlBuilder.WriteString("-- ====================================\n\n")

	for _, tableName := range tableNames {
		ddl, err := p.getTableDDL(ctx, tableName)
		if err != nil {
			return "", fmt.Errorf("failed to get DDL for table %s: %w", tableName, err)
		}

		ddlBuilder.WriteString(fmt.Sprintf("-- Table: %s\n", tableName))
		ddlBuilder.WriteString(ddl)
		ddlBuilder.WriteString(";\n\n")
	}

	return ddlBuilder.String(), nil
}

// ExecuteQuery executes a SQL query
func (p *LocalProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
	if p.db == nil {
		return nil, fmt.Errorf("not connected to database")
	}

	start := time.Now()

	// Execute the query
	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return &QueryResult{
			SQL:        query,
			Error:      err.Error(),
			ExecutedAt: start,
			Duration:   time.Since(start),
		}, nil
	}
	defer rows.Close()

	// Get column names
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	// Prepare result
	result := &QueryResult{
		Columns:    columns,
		Rows:       make([]map[string]interface{}, 0),
		SQL:        query,
		ExecutedAt: start,
	}

	// Scan all rows
	for rows.Next() {
		// Create interface slice for scanning
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		// Scan the row
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Convert to map
		row := make(map[string]interface{})
		for i, col := range columns {
			val := values[i]
			if b, ok := val.([]byte); ok {
				row[col] = string(b)
			} else {
				row[col] = val
			}
		}

		result.Rows = append(result.Rows, row)
	}

	result.RowCount = int64(len(result.Rows))
	result.Duration = time.Since(start)

	return result, nil
}

// ExecuteNaturalLanguageQuery executes a natural language query (placeholder)
func (p *LocalProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
	// This would need to integrate with an LLM service
	// For now, return an error indicating it's not implemented
	return nil, fmt.Errorf("natural language queries not implemented for local provider")
}

// GetProviderType returns the provider type
func (p *LocalProvider) GetProviderType() ProviderType {
	return ProviderLocal
}

// GetDatabaseType returns the database type
func (p *LocalProvider) GetDatabaseType() DatabaseType {
	return p.config.DatabaseType
}

// GetConnectionInfo returns connection information
func (p *LocalProvider) GetConnectionInfo() ConnectionInfo {
	return ConnectionInfo{
		Provider:     p.GetProviderType(),
		DatabaseType: p.GetDatabaseType(),
		Host:         p.config.Host,
		Port:         p.config.Port,
		Database:     p.config.Database,
		Username:     p.config.Username,
		SSL:          p.config.SSL,
		Features:     p.getSupportedFeatures(),
		Metadata: map[string]interface{}{
			"path": p.config.Path,
		},
	}
}

// SupportsFeature checks if a feature is supported
func (p *LocalProvider) SupportsFeature(feature DatabaseFeature) bool {
	supportedFeatures := p.getSupportedFeatures()
	for _, f := range supportedFeatures {
		if f == feature {
			return true
		}
	}
	return false
}

// Helper methods

func (p *LocalProvider) buildConnectionString() (string, string, error) {
	if p.config.ConnectionURL != "" {
		// Use provided connection URL
		switch p.config.DatabaseType {
		case SQLite:
			return "sqlite3", p.config.ConnectionURL, nil
		case MySQL:
			return "mysql", p.config.ConnectionURL, nil
		case PostgreSQL:
			return "postgres", p.config.ConnectionURL, nil
		}
	}

	// Get connection host and port (may be modified by proxy)
	host := p.config.Host
	port := p.config.Port

	// Apply proxy configuration if available
	if p.proxyConn != nil {
		proxyHost, proxyPort, err := p.proxyConn.GetConnectionString(host, port)
		if err == nil {
			host = proxyHost
			port = proxyPort
		}
	}

	// Build connection string from components
	switch p.config.DatabaseType {
	case SQLite:
		path := p.config.Path
		if path == "" {
			path = p.config.Database
			if !strings.HasSuffix(path, ".db") {
				path += ".db"
			}
		}
		return "sqlite3", path, nil

	case MySQL:
		if port == 0 {
			port = 3306
		}
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true",
			p.config.Username, p.config.Password, host, port, p.config.Database)
		// Only add SSL if not using proxy (proxy handles SSL)
		if p.config.SSL && p.proxyConn == nil {
			dsn += "&tls=true"
		}
		return "mysql", dsn, nil

	case PostgreSQL:
		if port == 0 {
			port = 5432
		}
		sslMode := p.config.SSLMode
		if sslMode == "" {
			if p.config.SSL && p.proxyConn == nil {
				sslMode = "require"
			} else {
				sslMode = "disable"
			}
		}
		// Disable SSL when using proxy (proxy handles SSL)
		if p.proxyConn != nil {
			sslMode = "disable"
		}
		dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			host, port, p.config.Username, p.config.Password, p.config.Database, sslMode)
		return "postgres", dsn, nil
	}

	return "", "", fmt.Errorf("unsupported database type: %s", p.config.DatabaseType)
}

func (p *LocalProvider) configureConnectionPool(db *sqlx.DB) {
	if p.config.MaxOpenConns > 0 {
		db.SetMaxOpenConns(p.config.MaxOpenConns)
	}
	if p.config.MaxIdleConns > 0 {
		db.SetMaxIdleConns(p.config.MaxIdleConns)
	}
	if p.config.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(p.config.ConnMaxLifetime)
	}
	if p.config.ConnMaxIdleTime > 0 {
		db.SetConnMaxIdleTime(p.config.ConnMaxIdleTime)
	}
}

func (p *LocalProvider) getSupportedFeatures() []DatabaseFeature {
	baseFeatures := []DatabaseFeature{
		FeatureTransactions,
	}

	switch p.config.DatabaseType {
	case SQLite:
		return append(baseFeatures, FeatureFullTextSearch, FeatureJSONSupport)
	case MySQL:
		return append(baseFeatures, FeatureStoredProcedures, FeatureFullTextSearch, FeatureJSONSupport)
	case PostgreSQL:
		return append(baseFeatures, FeatureStoredProcedures, FeatureFullTextSearch, FeatureJSONSupport)
	}

	return baseFeatures
}

func (p *LocalProvider) getSQLiteSchema(ctx context.Context) (string, error) {
	var schema strings.Builder
	schema.WriteString("SQLite Database Schema:\n")
	schema.WriteString("========================\n\n")

	// Get tables
	rows, err := p.db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		return "", fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return "", fmt.Errorf("failed to scan table name: %w", err)
		}

		schema.WriteString(fmt.Sprintf("Table: %s\n", tableName))
		schema.WriteString(strings.Repeat("-", len(tableName)+7) + "\n")

		// Get table info
		tableRows, err := p.db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", tableName))
		if err != nil {
			return "", fmt.Errorf("failed to get table info: %w", err)
		}

		schema.WriteString("Columns:\n")
		for tableRows.Next() {
			var cid int
			var name, dataType string
			var notNull int
			var defaultValue sql.NullString
			var pk int

			if err := tableRows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
				tableRows.Close()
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
		tableRows.Close()
		schema.WriteString("\n")
	}

	return schema.String(), nil
}

func (p *LocalProvider) getMySQLSchema(ctx context.Context) (string, error) {
	var schema strings.Builder
	schema.WriteString("MySQL Database Schema:\n")
	schema.WriteString("======================\n\n")

	// Get tables with their columns
	query := `
		SELECT 
			t.table_name,
			c.column_name,
			c.data_type,
			c.is_nullable,
			c.column_key,
			c.column_default,
			c.extra
		FROM information_schema.tables t
		LEFT JOIN information_schema.columns c ON t.table_name = c.table_name 
		WHERE t.table_schema = DATABASE() 
		ORDER BY t.table_name, c.ordinal_position`

	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return "", fmt.Errorf("failed to query schema: %w", err)
	}
	defer rows.Close()

	currentTable := ""
	for rows.Next() {
		var tableName, columnName, dataType, isNullable, columnKey string
		var columnDefault, extra sql.NullString

		if err := rows.Scan(&tableName, &columnName, &dataType, &isNullable, &columnKey, &columnDefault, &extra); err != nil {
			return "", fmt.Errorf("failed to scan schema row: %w", err)
		}

		if tableName != currentTable {
			if currentTable != "" {
				schema.WriteString("\n")
			}
			schema.WriteString(fmt.Sprintf("Table: %s\n", tableName))
			schema.WriteString(strings.Repeat("-", len(tableName)+7) + "\n")
			schema.WriteString("Columns:\n")
			currentTable = tableName
		}

		constraints := []string{}
		if isNullable == "NO" {
			constraints = append(constraints, "NOT NULL")
		}
		if columnKey == "PRI" {
			constraints = append(constraints, "PRIMARY KEY")
		}
		if columnKey == "UNI" {
			constraints = append(constraints, "UNIQUE")
		}
		if extra.Valid && extra.String == "auto_increment" {
			constraints = append(constraints, "AUTO_INCREMENT")
		}

		constraintStr := ""
		if len(constraints) > 0 {
			constraintStr = " [" + strings.Join(constraints, ", ") + "]"
		}

		schema.WriteString(fmt.Sprintf("  - %s (%s)%s\n", columnName, dataType, constraintStr))
	}

	return schema.String(), nil
}

func (p *LocalProvider) getPostgreSQLSchema(ctx context.Context) (string, error) {
	var schema strings.Builder
	schema.WriteString("PostgreSQL Database Schema:\n")
	schema.WriteString("===========================\n\n")

	// Get tables with their columns
	query := `
		SELECT 
			t.table_name,
			c.column_name,
			c.data_type,
			c.is_nullable,
			c.column_default,
			CASE WHEN pk.column_name IS NOT NULL THEN 'YES' ELSE 'NO' END as is_primary_key
		FROM information_schema.tables t
		LEFT JOIN information_schema.columns c ON t.table_name = c.table_name
		LEFT JOIN (
			SELECT ku.table_name, ku.column_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage ku ON tc.constraint_name = ku.constraint_name
			WHERE tc.constraint_type = 'PRIMARY KEY'
		) pk ON t.table_name = pk.table_name AND c.column_name = pk.column_name
		WHERE t.table_schema = 'public' 
		ORDER BY t.table_name, c.ordinal_position`

	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return "", fmt.Errorf("failed to query schema: %w", err)
	}
	defer rows.Close()

	currentTable := ""
	for rows.Next() {
		var tableName, columnName, dataType, isNullable, isPrimaryKey string
		var columnDefault sql.NullString

		if err := rows.Scan(&tableName, &columnName, &dataType, &isNullable, &columnDefault, &isPrimaryKey); err != nil {
			return "", fmt.Errorf("failed to scan schema row: %w", err)
		}

		if tableName != currentTable {
			if currentTable != "" {
				schema.WriteString("\n")
			}
			schema.WriteString(fmt.Sprintf("Table: %s\n", tableName))
			schema.WriteString(strings.Repeat("-", len(tableName)+7) + "\n")
			schema.WriteString("Columns:\n")
			currentTable = tableName
		}

		constraints := []string{}
		if isNullable == "NO" {
			constraints = append(constraints, "NOT NULL")
		}
		if isPrimaryKey == "YES" {
			constraints = append(constraints, "PRIMARY KEY")
		}

		constraintStr := ""
		if len(constraints) > 0 {
			constraintStr = " [" + strings.Join(constraints, ", ") + "]"
		}

		schema.WriteString(fmt.Sprintf("  - %s (%s)%s\n", columnName, dataType, constraintStr))
	}

	return schema.String(), nil
}

func (p *LocalProvider) getTableDDL(ctx context.Context, tableName string) (string, error) {
	switch p.config.DatabaseType {
	case SQLite:
		var ddl string
		err := p.db.QueryRowContext(ctx, "SELECT sql FROM sqlite_master WHERE type='table' AND name=?", tableName).Scan(&ddl)
		return ddl, err

	case MySQL:
		var tableName2, ddl string
		err := p.db.QueryRowContext(ctx, "SHOW CREATE TABLE "+tableName).Scan(&tableName2, &ddl)
		return ddl, err

	case PostgreSQL:
		// PostgreSQL doesn't have a direct equivalent to SHOW CREATE TABLE
		// We'll build a basic CREATE TABLE statement
		query := `
			SELECT 
				'CREATE TABLE ' || t.table_name || ' (' || chr(10) ||
				string_agg(
					'  ' || c.column_name || ' ' || 
					CASE 
						WHEN c.data_type = 'character varying' THEN 'VARCHAR(' || c.character_maximum_length || ')'
						WHEN c.data_type = 'character' THEN 'CHAR(' || c.character_maximum_length || ')'
						ELSE UPPER(c.data_type)
					END ||
					CASE WHEN c.is_nullable = 'NO' THEN ' NOT NULL' ELSE '' END,
					',' || chr(10)
				) || chr(10) || ')' as ddl
			FROM information_schema.tables t
			JOIN information_schema.columns c ON t.table_name = c.table_name
			WHERE t.table_schema = 'public' AND t.table_name = $1
			GROUP BY t.table_name`

		var ddl string
		err := p.db.QueryRowContext(ctx, query, tableName).Scan(&ddl)
		return ddl, err

	default:
		return "", fmt.Errorf("unsupported database type for DDL generation: %s", p.config.DatabaseType)
	}
}

// convertToLegacyConfig converts the new ProviderConfig to the legacy DatabaseConfig format
// This is used to maintain compatibility with existing schema service
func (p *LocalProvider) convertToLegacyConfig() DatabaseConfig {
	return DatabaseConfig{
		Type:          p.config.DatabaseType,
		Host:          p.config.Host,
		Port:          p.config.Port,
		Username:      p.config.Username,
		Password:      p.config.Password,
		Database:      p.config.Database,
		Path:          p.config.Path,
		SSLMode:       p.config.SSLMode,
		ConnectionURL: p.config.ConnectionURL,
		UseSSL:        p.config.SSL,
		SSLCA:         p.config.SSLCAPath,
		SSLCert:       p.config.SSLCertPath,
		SSLKey:        p.config.SSLKeyPath,
	}
}
