package database

import (
    "context"
    "fmt"
    "strings"
    "time"

    "github.com/aws/aws-sdk-go-v2/aws"
    "github.com/aws/aws-sdk-go-v2/config"
    "github.com/aws/aws-sdk-go-v2/feature/rds/auth"
    "github.com/aws/aws-sdk-go-v2/service/rds"
    "github.com/jmoiron/sqlx"
)

// AWSRDSProvider implements DatabaseProvider for AWS RDS
type AWSRDSProvider struct {
    config    ProviderConfig
    rdsClient *rds.Client
    awsConfig *aws.Config
    db        *sqlx.DB
    proxyConn *ProxyConnection
    proxyMgr  *ProxyManager
}

// NewAWSRDSDatabase creates a new AWS RDS provider
func NewAWSRDSDatabase(config ProviderConfig) (*AWSRDSProvider, error) {
    if err := ValidateConfig(config); err != nil {
        return nil, fmt.Errorf("invalid config: %w", err)
    }
    provider := &AWSRDSProvider{config: config, proxyMgr: NewProxyManager()}
    return provider, nil
}

// Connect establishes connection to AWS RDS
func (p *AWSRDSProvider) Connect(ctx context.Context) error {
    // Initialize AWS configuration
    awsCfg, err := config.LoadDefaultConfig(ctx)
    if err != nil { return fmt.Errorf("failed to load AWS config: %w", err) }
    p.awsConfig = &awsCfg
    // Create RDS client
    p.rdsClient = rds.NewFromConfig(awsCfg)
    // Handle proxy connection if configured
    if p.config.Proxy != nil && p.config.Proxy.Type != ProxyTypeNone {
        proxyConn, err := p.proxyMgr.GetProxyConnection(p.config.Proxy, p.config.Name)
        if err != nil { return fmt.Errorf("failed to setup proxy connection: %w", err) }
        p.proxyConn = proxyConn
    }
    // Build connection string
    connStr, err := p.buildConnectionString(ctx)
    if err != nil { return fmt.Errorf("failed to build connection string: %w", err) }
    // Determine driver based on database type
    var driver string
    switch p.config.DatabaseType {
    case MySQL:
        driver = "mysql"
    case PostgreSQL:
        driver = "postgres"
    default:
        return fmt.Errorf("unsupported database type for AWS RDS: %s", p.config.DatabaseType)
    }
    // Open database connection
    db, err := sqlx.Open(driver, connStr)
    if err != nil { return fmt.Errorf("failed to open database connection: %w", err) }
    // Configure connection pool
    db.SetMaxOpenConns(p.config.MaxOpenConns)
    db.SetMaxIdleConns(p.config.MaxIdleConns)
    db.SetConnMaxLifetime(p.config.ConnMaxLifetime)
    // Test connection
    if err := db.PingContext(ctx); err != nil { db.Close(); return fmt.Errorf("failed to ping database: %w", err) }
    p.db = db
    return nil
}

// buildConnectionString builds the connection string with IAM authentication if enabled
func (p *AWSRDSProvider) buildConnectionString(ctx context.Context) (string, error) {
    if p.config.ConnectionURL != "" { return p.config.ConnectionURL, nil }
    // Get connection host and port (may be modified by proxy)
    host := p.config.Host
    port := p.config.Port
    if p.proxyConn != nil {
        proxyHost, proxyPort, err := p.proxyConn.GetConnectionString(host, port)
        if err != nil { return "", fmt.Errorf("failed to get proxy connection string: %w", err) }
        host = proxyHost
        port = proxyPort
    }
    var connStr string
    if p.useIAMAuth() {
        // Generate IAM auth token
        token, err := p.generateIAMAuthToken(ctx)
        if err != nil { return "", fmt.Errorf("failed to generate IAM auth token: %w", err) }
        switch p.config.DatabaseType {
        case MySQL:
            connStr = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?tls=%s", p.config.Username, token, host, port, p.config.Database, p.getTLSConfig())
        case PostgreSQL:
            sslMode := "require"
            if !p.config.SSL { sslMode = "disable" }
            connStr = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s", host, port, p.config.Username, token, p.config.Database, sslMode)
        }
    } else {
        switch p.config.DatabaseType {
        case MySQL:
            connStr = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?tls=%s", p.config.Username, p.config.Password, host, port, p.config.Database, p.getTLSConfig())
        case PostgreSQL:
            sslMode := "require"
            if !p.config.SSL { sslMode = "disable" }
            connStr = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s", host, port, p.config.Username, p.config.Password, p.config.Database, sslMode)
        }
    }
    return connStr, nil
}

// useIAMAuth determines if IAM authentication should be used
func (p *AWSRDSProvider) useIAMAuth() bool {
    if !p.config.SSL { return false }
    return p.config.Password == "" && p.awsConfig != nil
}

// generateIAMAuthToken generates an IAM authentication token
func (p *AWSRDSProvider) generateIAMAuthToken(ctx context.Context) (string, error) {
    if p.awsConfig == nil { return "", fmt.Errorf("AWS config not initialized") }
    endpoint := fmt.Sprintf("%s:%d", p.config.Host, p.config.Port)
    token, err := auth.BuildAuthToken(ctx, endpoint, p.config.Region, p.config.Username, p.awsConfig.Credentials)
    if err != nil { return "", fmt.Errorf("failed to build auth token: %w", err) }
    return token, nil
}

// getTLSConfig returns the appropriate TLS configuration
func (p *AWSRDSProvider) getTLSConfig() string { if p.config.SSL { return "true" }; return "false" }

// Disconnect closes the AWS RDS connection
func (p *AWSRDSProvider) Disconnect(ctx context.Context) error {
    if p.proxyConn != nil { p.proxyConn.Stop(); p.proxyConn = nil }
    if p.proxyMgr != nil { p.proxyMgr.Cleanup() }
    if p.db != nil { return p.db.Close() }
    return nil
}

// Ping tests the AWS RDS connection
func (p *AWSRDSProvider) Ping(ctx context.Context) error { if p.db == nil { return fmt.Errorf("AWS RDS database not connected") }; return p.db.PingContext(ctx) }

// GetConnection returns the database connection
func (p *AWSRDSProvider) GetConnection() (*sqlx.DB, error) { if p.db == nil { return nil, fmt.Errorf("AWS RDS database not connected") }; return p.db, nil }

// GetSchema returns AWS RDS database schema information
func (p *AWSRDSProvider) GetSchema(ctx context.Context) (string, error) {
    if p.db == nil { return "", fmt.Errorf("AWS RDS database not connected") }
    schema := fmt.Sprintf("AWS RDS Database: %s (%s)\\n", p.config.Database, p.config.DatabaseType)
    schema += fmt.Sprintf("Host: %s:%d\\n", p.config.Host, p.config.Port)
    schema += "================================\\n\\n"
    tables, err := p.GetTableNames(ctx)
    if err != nil { return schema + fmt.Sprintf("Error retrieving tables: %v", err), nil }
    for _, table := range tables {
        schema += fmt.Sprintf("Table: %s\\n", table)
    }
    return schema, nil
}

// GetTableNames returns AWS RDS table names
func (p *AWSRDSProvider) GetTableNames(ctx context.Context) ([]string, error) {
    if p.db == nil { return nil, fmt.Errorf("AWS RDS database not connected") }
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
    if err != nil { return nil, fmt.Errorf("failed to query tables: %w", err) }
    defer rows.Close()
    var tables []string
    for rows.Next() {
        var tableName string
        if err := rows.Scan(&tableName); err != nil { return nil, fmt.Errorf("failed to scan table name: %w", err) }
        tables = append(tables, tableName)
    }
    return tables, nil
}

// GenerateDDL generates DDL for AWS RDS tables
func (p *AWSRDSProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
    if p.db == nil { return "", fmt.Errorf("AWS RDS database not connected") }
    var ddl strings.Builder
    ddl.WriteString(fmt.Sprintf("-- AWS RDS DDL for %s\\n", p.config.DatabaseType))
    ddl.WriteString(fmt.Sprintf("-- Host: %s:%d\\n", p.config.Host, p.config.Port))
    ddl.WriteString("\\n")
    tables := tableNames
    if len(tables) == 0 {
        var err error
        tables, err = p.GetTableNames(ctx)
        if err != nil { return "", fmt.Errorf("failed to get table names: %w", err) }
    }
    for _, table := range tables {
        switch p.config.DatabaseType {
        case MySQL:
            query := fmt.Sprintf("SHOW CREATE TABLE %s", table)
            row := p.db.QueryRowContext(ctx, query)
            var tableName, createSQL string
            if err := row.Scan(&tableName, &createSQL); err == nil { ddl.WriteString(createSQL); ddl.WriteString(";\\n\\n") }
        case PostgreSQL:
            ddl.WriteString(fmt.Sprintf("-- DDL for table %s (requires pg_dump for complete DDL)\\n", table))
        }
    }
    return ddl.String(), nil
}

// ExecuteQuery executes a query on AWS RDS
func (p *AWSRDSProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
    start := time.Now()
    if p.db == nil { return nil, fmt.Errorf("AWS RDS database not connected") }
    rows, err := p.db.QueryContext(ctx, query)
    if err != nil { return nil, fmt.Errorf("failed to execute query: %w", err) }
    defer rows.Close()
    columns, err := rows.Columns()
    if err != nil { return nil, fmt.Errorf("failed to get columns: %w", err) }
    var results []map[string]interface{}
    for rows.Next() {
        values := make([]interface{}, len(columns))
        pointers := make([]interface{}, len(columns))
        for i := range values { pointers[i] = &values[i] }
        if err := rows.Scan(pointers...); err != nil { return nil, fmt.Errorf("failed to scan row: %w", err) }
        row := make(map[string]interface{})
        for i, col := range columns {
            val := values[i]
            if b, ok := val.([]byte); ok { row[col] = string(b) } else { row[col] = val }
        }
        results = append(results, row)
    }
    return &QueryResult{Columns: columns, Rows: results, RowCount: int64(len(results)), SQL: query, ExecutedAt: start, Duration: time.Since(start)}, nil
}

// ExecuteNaturalLanguageQuery executes a natural language query
func (p *AWSRDSProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
    return nil, fmt.Errorf("natural language queries not implemented for AWS RDS provider")
}

// GetProviderType returns the provider type
func (p *AWSRDSProvider) GetProviderType() ProviderType { return ProviderAWSRDS }

// GetDatabaseType returns the database type
func (p *AWSRDSProvider) GetDatabaseType() DatabaseType { return p.config.DatabaseType }

// GetConnectionInfo returns connection information
func (p *AWSRDSProvider) GetConnectionInfo() ConnectionInfo {
    return ConnectionInfo{
        Provider:     p.GetProviderType(),
        DatabaseType: p.GetDatabaseType(),
        Host:         p.config.Host,
        Database:     p.config.Database,
        Username:     p.config.Username,
        SSL:          p.config.SSL,
        Features:     []DatabaseFeature{FeatureTransactions, FeatureStoredProcedures, FeatureCloudBackup, FeatureScaling},
        Metadata: map[string]interface{}{
            "aws_region": p.config.Region,
            "iam_auth":   p.useIAMAuth(),
            "engine":     string(p.config.DatabaseType),
            "host":       p.config.Host,
            "port":       p.config.Port,
        },
    }
}

// SupportsFeature checks if a feature is supported
func (p *AWSRDSProvider) SupportsFeature(feature DatabaseFeature) bool {
    supportedFeatures := []DatabaseFeature{
        FeatureTransactions,
        FeatureStoredProcedures,
        FeatureCloudBackup,
        FeatureScaling,
        FeaturePointInTimeRecovery,
    }
    switch p.config.DatabaseType {
    case MySQL:
        supportedFeatures = append(supportedFeatures, FeatureJSONSupport)
    case PostgreSQL:
        supportedFeatures = append(supportedFeatures, FeatureJSONSupport, FeatureFullTextSearch)
    }
    for _, f := range supportedFeatures { if f == feature { return true } }
    return false
}
