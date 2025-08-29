package database

import (
    "context"
    "database/sql"
    "fmt"
    "strings"
    "time"

    "github.com/jmoiron/sqlx"
    "google.golang.org/api/option"
    "google.golang.org/api/sqladmin/v1"
)

// GoogleCloudProvider implements DatabaseProvider for Google Cloud SQL
type GoogleCloudProvider struct {
    config     ProviderConfig
    db         *sqlx.DB
    sqlService *sqladmin.Service
    proxyConn  *ProxyConnection
    proxyMgr   *ProxyManager
}

// NewGoogleCloudSQLProvider creates a new Google Cloud SQL provider
func NewGoogleCloudSQLProvider(config ProviderConfig) (*GoogleCloudProvider, error) {
    if err := ValidateConfig(config); err != nil {
        return nil, fmt.Errorf("invalid config: %w", err)
    }

    provider := &GoogleCloudProvider{
        config:   config,
        proxyMgr: NewProxyManager(),
    }

    return provider, nil
}

// Connect establishes connection to Google Cloud SQL
func (p *GoogleCloudProvider) Connect(ctx context.Context) error {
    // Initialize Cloud SQL Admin API client for metadata operations
    if err := p.initCloudSQLService(ctx); err != nil {
        return fmt.Errorf("failed to initialize Cloud SQL service: %w", err)
    }

    // Handle proxy connection if configured
    if p.config.Proxy != nil && p.config.Proxy.Type != ProxyTypeNone {
        proxyConn, err := p.proxyMgr.GetProxyConnection(p.config.Proxy, p.config.Name)
        if err != nil {
            return fmt.Errorf("failed to setup proxy connection: %w", err)
        }
        p.proxyConn = proxyConn
    }

    // Build connection string for database connection
    driverName, dataSourceName, err := p.buildConnectionString()
    if err != nil {
        return fmt.Errorf("failed to build connection string: %w", err)
    }

    // Connect to the database
    db, err := sqlx.ConnectContext(ctx, driverName, dataSourceName)
    if err != nil {
        return fmt.Errorf("failed to connect to Google Cloud SQL: %w", err)
    }

    // Configure connection pool with Cloud SQL optimized settings
    p.configureConnectionPool(db)

    // Test the connection
    if err := db.PingContext(ctx); err != nil {
        db.Close()
        return fmt.Errorf("failed to ping Google Cloud SQL: %w", err)
    }

    p.db = db
    return nil
}

// Disconnect closes the database connection
func (p *GoogleCloudProvider) Disconnect(ctx context.Context) error {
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
func (p *GoogleCloudProvider) Ping(ctx context.Context) error {
    if p.db == nil {
        return fmt.Errorf("not connected to database")
    }
    return p.db.PingContext(ctx)
}

// GetConnection returns the database connection
func (p *GoogleCloudProvider) GetConnection() (*sqlx.DB, error) {
    if p.db == nil {
        return nil, fmt.Errorf("not connected to database")
    }
    return p.db, nil
}

// GetSchema returns the database schema
func (p *GoogleCloudProvider) GetSchema(ctx context.Context) (string, error) {
    if p.db == nil {
        return "", fmt.Errorf("not connected to database")
    }

    switch p.config.DatabaseType {
    case MySQL:
        return p.getMySQLSchema(ctx)
    case PostgreSQL:
        return p.getPostgreSQLSchema(ctx)
    default:
        return "", fmt.Errorf("unsupported database type: %s", p.config.DatabaseType)
    }
}

// GetTableNames returns list of table names
func (p *GoogleCloudProvider) GetTableNames(ctx context.Context) ([]string, error) {
    if p.db == nil {
        return nil, fmt.Errorf("not connected to database")
    }

    var query string
    switch p.config.DatabaseType {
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
func (p *GoogleCloudProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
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
    ddlBuilder.WriteString(fmt.Sprintf("-- DDL Statements for Google Cloud SQL (%s)\n", p.config.DatabaseType))
    ddlBuilder.WriteString("-- =============================================\n\n")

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
func (p *GoogleCloudProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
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
func (p *GoogleCloudProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
    // This would integrate with an LLM service (like the existing Gemini integration)
    return nil, fmt.Errorf("natural language queries not implemented for Google Cloud provider")
}

// GetProviderType returns the provider type
func (p *GoogleCloudProvider) GetProviderType() ProviderType { return ProviderGoogleCloud }

// GetDatabaseType returns the database type
func (p *GoogleCloudProvider) GetDatabaseType() DatabaseType { return p.config.DatabaseType }

// GetConnectionInfo returns connection information
func (p *GoogleCloudProvider) GetConnectionInfo() ConnectionInfo {
    return ConnectionInfo{
        Provider:     p.GetProviderType(),
        DatabaseType: p.GetDatabaseType(),
        Host:         p.config.Host,
        Port:         p.config.Port,
        Database:     p.config.Database,
        Username:     p.config.Username,
        SSL:          p.config.SSL,
        Region:       p.config.Region,
        Features:     p.getSupportedFeatures(),
        Metadata: map[string]interface{}{
            "project_id":  p.config.ProjectID,
            "instance_id": p.config.InstanceID,
            "provider":    "gcp",
            "service":     "cloud-sql",
        },
    }
}

// SupportsFeature checks if a feature is supported
func (p *GoogleCloudProvider) SupportsFeature(feature DatabaseFeature) bool {
    supportedFeatures := p.getSupportedFeatures()
    for _, f := range supportedFeatures {
        if f == feature {
            return true
        }
    }
    return false
}

// GetInstanceInfo returns Cloud SQL instance information
func (p *GoogleCloudProvider) GetInstanceInfo(ctx context.Context) (*sqladmin.DatabaseInstance, error) {
    if p.sqlService == nil {
        return nil, fmt.Errorf("Cloud SQL service not initialized")
    }
    instance, err := p.sqlService.Instances.Get(p.config.ProjectID, p.config.InstanceID).Context(ctx).Do()
    if err != nil {
        return nil, fmt.Errorf("failed to get instance info: %w", err)
    }
    return instance, nil
}

// ListCloudDatabases returns all databases in the Cloud SQL instance
func (p *GoogleCloudProvider) ListCloudDatabases(ctx context.Context) ([]string, error) {
    if p.sqlService == nil {
        return nil, fmt.Errorf("Cloud SQL service not initialized")
    }
    databases, err := p.sqlService.Databases.List(p.config.ProjectID, p.config.InstanceID).Context(ctx).Do()
    if err != nil {
        return nil, fmt.Errorf("failed to list databases: %w", err)
    }
    var names []string
    for _, db := range databases.Items {
        names = append(names, db.Name)
    }
    return names, nil
}

// Helper methods for GoogleCloudProvider
func (p *GoogleCloudProvider) initCloudSQLService(ctx context.Context) error {
    // Use default credentials (service account, gcloud auth, etc.)
    service, err := sqladmin.NewService(ctx, option.WithScopes(sqladmin.SqlserviceAdminScope))
    if err != nil {
        return fmt.Errorf("failed to create SQL service: %w", err)
    }
    p.sqlService = service
    return nil
}

func (p *GoogleCloudProvider) buildConnectionString() (string, string, error) {
    if p.config.ConnectionURL != "" {
        // Use provided connection URL
        switch p.config.DatabaseType {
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
        if err != nil {
            return "", "", fmt.Errorf("failed to get proxy connection string: %w", err)
        }
        host = proxyHost
        port = proxyPort
    }

    // Build connection string from components
    switch p.config.DatabaseType {
    case MySQL:
        if port == 0 {
            port = 3306
        }
        // Google Cloud SQL MySQL connection string with SSL
        params := []string{"parseTime=true"}
        // Only add TLS if not using proxy (proxy handles SSL)
        if p.proxyConn == nil {
            params = append(params, "tls=true")
            // Add SSL certificate paths if provided
            if p.config.SSLCAPath != "" {
                params = append(params, fmt.Sprintf("tls-ca=%s", p.config.SSLCAPath))
            }
            if p.config.SSLCertPath != "" {
                params = append(params, fmt.Sprintf("tls-cert=%s", p.config.SSLCertPath))
            }
            if p.config.SSLKeyPath != "" {
                params = append(params, fmt.Sprintf("tls-key=%s", p.config.SSLKeyPath))
            }
        }
        dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?%s",
            p.config.Username, p.config.Password, host, port, p.config.Database, strings.Join(params, "&"))
        return "mysql", dsn, nil

    case PostgreSQL:
        if port == 0 {
            port = 5432
        }
        sslMode := "require"
        if !p.config.SSL {
            sslMode = "disable"
        }
        dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
            host, port, p.config.Username, p.config.Password, p.config.Database, sslMode)
        // Add SSL certificate options if provided and not using proxy
        if p.proxyConn == nil {
            if p.config.SSLCAPath != "" {
                dsn += fmt.Sprintf(" sslrootcert=%s", p.config.SSLCAPath)
            }
            if p.config.SSLCertPath != "" {
                dsn += fmt.Sprintf(" sslcert=%s", p.config.SSLCertPath)
            }
            if p.config.SSLKeyPath != "" {
                dsn += fmt.Sprintf(" sslkey=%s", p.config.SSLKeyPath)
            }
        }
        return "postgres", dsn, nil
    }
    return "", "", fmt.Errorf("unsupported database type: %s", p.config.DatabaseType)
}

func (p *GoogleCloudProvider) configureConnectionPool(db *sqlx.DB) {
    // Google Cloud SQL optimized connection pool settings
    maxOpenConns := p.config.MaxOpenConns
    if maxOpenConns == 0 {
        maxOpenConns = 15 // Conservative for Cloud SQL
    }

    maxIdleConns := p.config.MaxIdleConns
    if maxIdleConns == 0 {
        maxIdleConns = 5
    }

    connMaxLifetime := p.config.ConnMaxLifetime
    if connMaxLifetime == 0 {
        connMaxLifetime = 10 * time.Minute // Longer for Cloud SQL
    }

    connMaxIdleTime := p.config.ConnMaxIdleTime
    if connMaxIdleTime == 0 {
        connMaxIdleTime = 5 * time.Minute
    }

    db.SetMaxOpenConns(maxOpenConns)
    db.SetMaxIdleConns(maxIdleConns)
    db.SetConnMaxLifetime(connMaxLifetime)
    db.SetConnMaxIdleTime(connMaxIdleTime)
}

func (p *GoogleCloudProvider) getSupportedFeatures() []DatabaseFeature {
    baseFeatures := []DatabaseFeature{
        FeatureTransactions,
        FeatureCloudBackup,
        FeatureScaling,
        FeaturePointInTimeRecovery,
    }
    switch p.config.DatabaseType {
    case MySQL:
        return append(baseFeatures, FeatureStoredProcedures, FeatureJSONSupport, FeatureFullTextSearch)
    case PostgreSQL:
        return append(baseFeatures, FeatureStoredProcedures, FeatureJSONSupport, FeatureFullTextSearch)
    }
    return baseFeatures
}

func (p *GoogleCloudProvider) getMySQLSchema(ctx context.Context) (string, error) {
    var schema strings.Builder
    schema.WriteString("Google Cloud SQL MySQL Schema:\n")
    schema.WriteString("==============================\n\n")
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
    if err != nil { return "", fmt.Errorf("failed to query schema: %w", err) }
    defer rows.Close()
    currentTable := ""
    for rows.Next() {
        var tableName, columnName, dataType, isNullable, columnKey string
        var columnDefault, extra sql.NullString
        if err := rows.Scan(&tableName, &columnName, &dataType, &isNullable, &columnKey, &columnDefault, &extra); err != nil {
            return "", fmt.Errorf("failed to scan schema row: %w", err)
        }
        if tableName != currentTable {
            if currentTable != "" { schema.WriteString("\n") }
            schema.WriteString(fmt.Sprintf("Table: %s\n", tableName))
            schema.WriteString(strings.Repeat("-", len(tableName)+7) + "\n")
            schema.WriteString("Columns:\n")
            currentTable = tableName
        }
        constraints := []string{}
        if isNullable == "NO" { constraints = append(constraints, "NOT NULL") }
        if columnKey == "PRI" { constraints = append(constraints, "PRIMARY KEY") }
        if columnKey == "UNI" { constraints = append(constraints, "UNIQUE") }
        if extra.Valid && extra.String == "auto_increment" { constraints = append(constraints, "AUTO_INCREMENT") }
        constraintStr := ""
        if len(constraints) > 0 { constraintStr = " [" + strings.Join(constraints, ", ") + "]" }
        schema.WriteString(fmt.Sprintf("  - %s (%s)%s\n", columnName, dataType, constraintStr))
    }
    return schema.String(), nil
}

func (p *GoogleCloudProvider) getPostgreSQLSchema(ctx context.Context) (string, error) {
    var schema strings.Builder
    schema.WriteString("Google Cloud SQL PostgreSQL Schema:\n")
    schema.WriteString("====================================\n\n")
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
    if err != nil { return "", fmt.Errorf("failed to query schema: %w", err) }
    defer rows.Close()
    currentTable := ""
    for rows.Next() {
        var tableName, columnName, dataType, isNullable, isPrimaryKey string
        var columnDefault sql.NullString
        if err := rows.Scan(&tableName, &columnName, &dataType, &isNullable, &columnDefault, &isPrimaryKey); err != nil {
            return "", fmt.Errorf("failed to scan schema row: %w", err)
        }
        if tableName != currentTable {
            if currentTable != "" { schema.WriteString("\n") }
            schema.WriteString(fmt.Sprintf("Table: %s\n", tableName))
            schema.WriteString(strings.Repeat("-", len(tableName)+7) + "\n")
            schema.WriteString("Columns:\n")
            currentTable = tableName
        }
        constraints := []string{}
        if isNullable == "NO" { constraints = append(constraints, "NOT NULL") }
        if isPrimaryKey == "YES" { constraints = append(constraints, "PRIMARY KEY") }
        constraintStr := ""
        if len(constraints) > 0 { constraintStr = " [" + strings.Join(constraints, ", ") + "]" }
        schema.WriteString(fmt.Sprintf("  - %s (%s)%s\n", columnName, dataType, constraintStr))
    }
    return schema.String(), nil
}

func (p *GoogleCloudProvider) getTableDDL(ctx context.Context, tableName string) (string, error) {
    switch p.config.DatabaseType {
    case MySQL:
        var tableName2, ddl string
        err := p.db.QueryRowContext(ctx, "SHOW CREATE TABLE "+tableName).Scan(&tableName2, &ddl)
        return ddl, err
    case PostgreSQL:
        // PostgreSQL DDL generation - basic implementation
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

