package database

import (
    "context"
    "database/sql"
    "fmt"
    "strings"
    "time"

    "github.com/jmoiron/sqlx"
    "github.com/supabase-community/supabase-go"
)

// SupabaseProvider implements DatabaseProvider for Supabase
type SupabaseProvider struct {
    config    ProviderConfig
    client    *supabase.Client
    db        *sqlx.DB
    proxyConn *ProxyConnection
    proxyMgr  *ProxyManager
}

// NewSupabaseDatabase creates a new Supabase provider
func NewSupabaseDatabase(config ProviderConfig) (*SupabaseProvider, error) {
    if err := ValidateConfig(config); err != nil {
        return nil, fmt.Errorf("invalid config: %w", err)
    }
    provider := &SupabaseProvider{config: config, proxyMgr: NewProxyManager()}
    return provider, nil
}

// Connect establishes connection to Supabase
func (p *SupabaseProvider) Connect(ctx context.Context) error {
    client, err := supabase.NewClient(p.config.Host, p.config.Password, &supabase.ClientOptions{})
    if err != nil { return fmt.Errorf("failed to create Supabase client: %w", err) }
    p.client = client
    if p.config.Proxy != nil && p.config.Proxy.Type != ProxyTypeNone {
        proxyConn, err := p.proxyMgr.GetProxyConnection(p.config.Proxy, p.config.Name)
        if err != nil { return fmt.Errorf("failed to setup proxy connection: %w", err) }
        p.proxyConn = proxyConn
    }
    connStr := p.buildConnectionString()
    db, err := sqlx.Open("postgres", connStr)
    if err != nil { return fmt.Errorf("failed to open database connection: %w", err) }
    db.SetMaxOpenConns(p.config.MaxOpenConns)
    db.SetMaxIdleConns(p.config.MaxIdleConns)
    db.SetConnMaxLifetime(p.config.ConnMaxLifetime)
    if err := db.PingContext(ctx); err != nil { db.Close(); return fmt.Errorf("failed to ping database: %w", err) }
    p.db = db
    return nil
}

// buildConnectionString builds the PostgreSQL connection string for Supabase
func (p *SupabaseProvider) buildConnectionString() string {
    if p.config.ConnectionURL != "" { return p.config.ConnectionURL }
    host := p.config.Host
    port := p.config.Port
    if p.proxyConn != nil {
        proxyHost, proxyPort, err := p.proxyConn.GetConnectionString(host, port)
        if err == nil { host = proxyHost; port = proxyPort }
    }
    sslMode := "require"
    if !p.config.SSL { sslMode = "disable" }
    dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s", host, port, p.config.Username, p.config.Password, p.config.Database, sslMode)
    return dsn
}

// Disconnect closes the Supabase connection
func (p *SupabaseProvider) Disconnect(ctx context.Context) error {
    if p.proxyConn != nil { p.proxyConn.Stop(); p.proxyConn = nil }
    if p.proxyMgr != nil { p.proxyMgr.Cleanup() }
    if p.db != nil { return p.db.Close() }
    return nil
}

// Ping tests the Supabase connection
func (p *SupabaseProvider) Ping(ctx context.Context) error { if p.db == nil { return fmt.Errorf("Supabase database not connected") }; return p.db.PingContext(ctx) }

// GetConnection returns the database connection
func (p *SupabaseProvider) GetConnection() (*sqlx.DB, error) { if p.db == nil { return nil, fmt.Errorf("Supabase database not connected") }; return p.db, nil }

// GetSchema returns Supabase database schema information
func (p *SupabaseProvider) GetSchema(ctx context.Context) (string, error) {
    if p.db == nil { return "", fmt.Errorf("Supabase database not connected") }
    schema := fmt.Sprintf("Supabase (PostgreSQL) Database: %s\\n", p.config.Database)
    schema += "===============================\\n\\n"
    tables, err := p.GetTableNames(ctx)
    if err != nil { return schema + fmt.Sprintf("Error retrieving tables: %v", err), nil }
    for _, table := range tables {
        schema += fmt.Sprintf("Table: %s\\n", table)
        query := `
            SELECT column_name, data_type, is_nullable, column_default
            FROM information_schema.columns
            WHERE table_name = $1 AND table_schema = 'public'
            ORDER BY ordinal_position`
        rows, err := p.db.QueryContext(ctx, query, table)
        if err == nil {
            schema += "  Columns:\\n"
            for rows.Next() {
                var colName, dataType, nullable, defaultVal sql.NullString
                if rows.Scan(&colName, &dataType, &nullable, &defaultVal) == nil {
                    nullableStr := "NOT NULL"
                    if nullable.String == "YES" { nullableStr = "NULL" }
                    schema += fmt.Sprintf("    - %s %s %s\\n", colName.String, dataType.String, nullableStr)
                }
            }
            rows.Close()
        }
        schema += "\\n"
    }
    return schema, nil
}

// GetTableNames returns Supabase table names
func (p *SupabaseProvider) GetTableNames(ctx context.Context) ([]string, error) {
    if p.db == nil { return nil, fmt.Errorf("Supabase database not connected") }
    query := `SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename`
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

// GenerateDDL generates DDL for Supabase tables
func (p *SupabaseProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
    if p.db == nil { return "", fmt.Errorf("Supabase database not connected") }
    var ddl strings.Builder
    ddl.WriteString("-- Supabase PostgreSQL DDL\\n")
    ddl.WriteString(fmt.Sprintf("-- Project: %s\\n", p.config.Host))
    ddl.WriteString("\\n")
    tables := tableNames
    if len(tables) == 0 {
        var err error
        tables, err = p.GetTableNames(ctx)
        if err != nil { return "", fmt.Errorf("failed to get table names: %w", err) }
    }
    for _, table := range tables {
        query := `
            SELECT 
                'CREATE TABLE ' || quote_ident(schemaname) || '.' || quote_ident(tablename) || ' (' ||
                string_agg(
                    quote_ident(attname) || ' ' || 
                    format_type(atttypid, atttypmod) ||
                    CASE WHEN attnotnull THEN ' NOT NULL' ELSE '' END,
                    ', ' ORDER BY attnum
                ) || ');' as ddl
            FROM pg_tables t
            JOIN pg_class c ON c.relname = t.tablename
            JOIN pg_attribute a ON a.attrelid = c.oid
            WHERE t.schemaname = 'public' 
                AND t.tablename = $1 
                AND a.attnum > 0
                AND NOT a.attisdropped
            GROUP BY schemaname, tablename`
        var tableDDL string
        err := p.db.QueryRowContext(ctx, query, table).Scan(&tableDDL)
        if err == nil { ddl.WriteString(tableDDL); ddl.WriteString("\\n\\n") } else {
            ddl.WriteString(fmt.Sprintf("-- Table: %s (DDL generation error: %v)\\n", table, err))
        }
    }
    return ddl.String(), nil
}

// ExecuteQuery executes a query on Supabase
func (p *SupabaseProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
    start := time.Now()
    if p.db == nil { return nil, fmt.Errorf("Supabase database not connected") }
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
func (p *SupabaseProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
    return nil, fmt.Errorf("natural language queries not implemented for Supabase provider")
}

// GetProviderType returns the provider type
func (p *SupabaseProvider) GetProviderType() ProviderType { return ProviderSupabase }

// GetDatabaseType returns the database type
func (p *SupabaseProvider) GetDatabaseType() DatabaseType { return PostgreSQL }

// GetConnectionInfo returns connection information
func (p *SupabaseProvider) GetConnectionInfo() ConnectionInfo {
    return ConnectionInfo{
        Provider:     p.GetProviderType(),
        DatabaseType: p.GetDatabaseType(),
        Host:         p.config.Host,
        Database:     p.config.Database,
        Username:     p.config.Username,
        SSL:          p.config.SSL,
        Features:     []DatabaseFeature{FeatureTransactions, FeatureJSONSupport, FeatureCloudBackup, FeatureScaling},
        Metadata: map[string]interface{}{
            "project": p.config.Host,
        },
    }
}

// SupportsFeature checks if a feature is supported
func (p *SupabaseProvider) SupportsFeature(feature DatabaseFeature) bool {
    supported := []DatabaseFeature{FeatureTransactions, FeatureJSONSupport, FeatureCloudBackup, FeatureScaling}
    for _, f := range supported { if f == feature { return true } }
    return false
}

// Extra Supabase capabilities (stubs for future)
func (p *SupabaseProvider) CreateRealtimeSubscription(table string, events []string) error { return fmt.Errorf("realtime not implemented") }
func (p *SupabaseProvider) UploadFile(bucket, path string, file []byte) error { return fmt.Errorf("storage not implemented") }
func (p *SupabaseProvider) InvokeFunction(name string, payload map[string]interface{}) (map[string]interface{}, error) {
    return nil, fmt.Errorf("rpc not implemented")
}
