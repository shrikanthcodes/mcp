package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/bigquery"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/rds/auth"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/jmoiron/sqlx"
	"github.com/supabase-community/supabase-go"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
	"google.golang.org/api/sqladmin/v1"
)

// Placeholder implementations for cloud providers
// These will be implemented in subsequent tasks

// NewSupabaseProvider creates a Supabase provider
func NewSupabaseProvider(config ProviderConfig) (DatabaseProvider, error) {
	return NewSupabaseDatabase(config)
}

// NewPlanetScaleProvider creates a PlanetScale provider (placeholder)
func NewPlanetScaleProvider(config ProviderConfig) (DatabaseProvider, error) {
	return nil, fmt.Errorf("PlanetScale provider not yet implemented - will be implemented in Phase 2")
}

// NewAWSRDSProvider creates an AWS RDS provider
func NewAWSRDSProvider(config ProviderConfig) (DatabaseProvider, error) {
	return NewAWSRDSDatabase(config)
}

// NewGoogleCloudProvider creates a Google Cloud SQL provider
func NewGoogleCloudProvider(config ProviderConfig) (DatabaseProvider, error) {
	return NewGoogleCloudSQLProvider(config)
}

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
func (p *GoogleCloudProvider) GetProviderType() ProviderType {
	return ProviderGoogleCloud
}

// GetDatabaseType returns the database type
func (p *GoogleCloudProvider) GetDatabaseType() DatabaseType {
	return p.config.DatabaseType
}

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

		sslMode := p.config.SSLMode
		if sslMode == "" {
			if p.proxyConn == nil {
				sslMode = "require" // Default to require for Cloud SQL
			} else {
				sslMode = "disable" // Disable SSL when using proxy
			}
		}

		// Google Cloud SQL PostgreSQL connection string with SSL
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
		return append(baseFeatures,
			FeatureStoredProcedures,
			FeatureJSONSupport,
			FeatureFullTextSearch)
	case PostgreSQL:
		return append(baseFeatures,
			FeatureStoredProcedures,
			FeatureJSONSupport,
			FeatureFullTextSearch)
	}

	return baseFeatures
}

func (p *GoogleCloudProvider) getMySQLSchema(ctx context.Context) (string, error) {
	var schema strings.Builder
	schema.WriteString("Google Cloud SQL MySQL Schema:\n")
	schema.WriteString("==============================\n\n")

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

func (p *GoogleCloudProvider) getPostgreSQLSchema(ctx context.Context) (string, error) {
	var schema strings.Builder
	schema.WriteString("Google Cloud SQL PostgreSQL Schema:\n")
	schema.WriteString("====================================\n\n")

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

// NewMongoDBProvider creates a MongoDB provider
func NewMongoDBProvider(config ProviderConfig) (DatabaseProvider, error) {
	return NewMongoDBAtlasProvider(config)
}

// MongoDBProvider implements DatabaseProvider for MongoDB
type MongoDBProvider struct {
	config ProviderConfig
	client *mongo.Client
	db     *mongo.Database
}

// NewMongoDBAtlasProvider creates a new MongoDB provider
func NewMongoDBAtlasProvider(config ProviderConfig) (*MongoDBProvider, error) {
	if err := ValidateConfig(config); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	provider := &MongoDBProvider{
		config: config,
	}

	return provider, nil
}

// buildConnectionURI builds MongoDB connection URI from config
func (p *MongoDBProvider) buildConnectionURI() string {
	if p.config.ConnectionURL != "" {
		return p.config.ConnectionURL
	}

	// Build URI manually
	var uri strings.Builder
	uri.WriteString("mongodb")

	if p.config.SSL {
		uri.WriteString("+srv")
	}

	uri.WriteString("://")

	if p.config.Username != "" {
		uri.WriteString(p.config.Username)
		if p.config.Password != "" {
			uri.WriteString(":")
			uri.WriteString(p.config.Password)
		}
		uri.WriteString("@")
	}

	uri.WriteString(p.config.Host)

	if p.config.Port > 0 && !p.config.SSL {
		uri.WriteString(fmt.Sprintf(":%d", p.config.Port))
	}

	uri.WriteString("/")
	uri.WriteString(p.config.Database)

	// Add common options
	options := []string{}
	if p.config.SSL {
		options = append(options, "ssl=true")
	}

	if len(options) > 0 {
		uri.WriteString("?")
		uri.WriteString(strings.Join(options, "&"))
	}

	return uri.String()
}

// Connect establishes connection to MongoDB
func (p *MongoDBProvider) Connect(ctx context.Context) error {
	// Build MongoDB connection URI
	uri := p.buildConnectionURI()

	// Set client options
	clientOptions := options.Client().ApplyURI(uri)

	// Configure SSL/TLS if enabled
	if p.config.SSL {
		clientOptions.SetTLSConfig(nil) // Use default TLS config
	}

	// Set connection pool options
	clientOptions.SetMaxPoolSize(uint64(p.config.MaxOpenConns))
	clientOptions.SetMinPoolSize(uint64(p.config.MaxIdleConns))
	clientOptions.SetMaxConnIdleTime(p.config.ConnMaxLifetime)

	// Create client
	client, err := mongo.Connect(ctx, clientOptions)
	if err != nil {
		return fmt.Errorf("failed to connect to MongoDB: %w", err)
	}

	// Test the connection
	if err := client.Ping(ctx, nil); err != nil {
		return fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	p.client = client
	p.db = client.Database(p.config.Database)

	return nil
}

// Disconnect closes the MongoDB connection
func (p *MongoDBProvider) Disconnect(ctx context.Context) error {
	if p.client != nil {
		return p.client.Disconnect(ctx)
	}
	return nil
}

// Ping tests the MongoDB connection
func (p *MongoDBProvider) Ping(ctx context.Context) error {
	if p.client == nil {
		return fmt.Errorf("MongoDB client not connected")
	}
	return p.client.Ping(ctx, nil)
}

// GetConnection returns nil for MongoDB (doesn't use traditional SQL connections)
func (p *MongoDBProvider) GetConnection() (*sqlx.DB, error) {
	return nil, fmt.Errorf("MongoDB doesn't use traditional SQL connections")
}

// GetSchema returns MongoDB database schema information
func (p *MongoDBProvider) GetSchema(ctx context.Context) (string, error) {
	if p.db == nil {
		return "", fmt.Errorf("MongoDB database not connected")
	}

	// Get collection names
	collectionNames, err := p.db.ListCollectionNames(ctx, bson.D{})
	if err != nil {
		return "", fmt.Errorf("failed to list collections: %w", err)
	}

	schema := fmt.Sprintf("MongoDB Database: %s\n", p.config.Database)
	schema += "========================\n\n"

	for _, collName := range collectionNames {
		schema += fmt.Sprintf("Collection: %s\n", collName)

		// Sample document to infer schema
		coll := p.db.Collection(collName)
		var sampleDoc bson.M
		err := coll.FindOne(ctx, bson.D{}).Decode(&sampleDoc)
		if err == nil {
			schema += "  Fields (inferred from sample document):\n"
			for field := range sampleDoc {
				schema += fmt.Sprintf("    - %s\n", field)
			}
		} else {
			schema += "  Empty collection or no accessible documents\n"
		}
		schema += "\n"
	}

	return schema, nil
}

// GetTableNames returns MongoDB collection names (equivalent to table names)
func (p *MongoDBProvider) GetTableNames(ctx context.Context) ([]string, error) {
	if p.db == nil {
		return nil, fmt.Errorf("MongoDB database not connected")
	}

	return p.db.ListCollectionNames(ctx, bson.D{})
}

// GenerateDDL generates collection schema for MongoDB (returns JSON schema)
func (p *MongoDBProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
	return "-- MongoDB collections use flexible JSON schema\n-- DDL not applicable for document databases", nil
}

// ExecuteQuery executes a MongoDB query (translated from SQL or native MongoDB query)
func (p *MongoDBProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
	start := time.Now()

	if p.db == nil {
		return nil, fmt.Errorf("MongoDB database not connected")
	}

	// For now, handle simple collection listing and document counting
	// In a complete implementation, this would translate SQL to MongoDB queries
	if strings.Contains(strings.ToLower(query), "show collections") || strings.Contains(strings.ToLower(query), "show tables") {
		collectionNames, err := p.db.ListCollectionNames(ctx, bson.D{})
		if err != nil {
			return nil, fmt.Errorf("failed to list collections: %w", err)
		}

		rows := make([]map[string]interface{}, len(collectionNames))
		for i, name := range collectionNames {
			rows[i] = map[string]interface{}{"collection_name": name}
		}

		return &QueryResult{
			Columns:    []string{"collection_name"},
			Rows:       rows,
			RowCount:   int64(len(rows)),
			SQL:        query,
			ExecutedAt: start,
			Duration:   time.Since(start),
		}, nil
	}

	// Handle basic collection queries (very simplified)
	if strings.Contains(strings.ToLower(query), "select") && strings.Contains(strings.ToLower(query), "from") {
		// Extract collection name (very basic parsing)
		parts := strings.Split(strings.ToLower(query), "from")
		if len(parts) > 1 {
			collectionName := strings.TrimSpace(strings.Split(parts[1], " ")[0])
			coll := p.db.Collection(collectionName)

			// Find documents (limit to 10 for demo)
			cursor, err := coll.Find(ctx, bson.D{}, options.Find().SetLimit(10))
			if err != nil {
				return nil, fmt.Errorf("failed to query collection %s: %w", collectionName, err)
			}
			defer cursor.Close(ctx)

			var documents []bson.M
			if err := cursor.All(ctx, &documents); err != nil {
				return nil, fmt.Errorf("failed to decode documents: %w", err)
			}

			// Convert to QueryResult format
			rows := make([]map[string]interface{}, len(documents))
			columns := []string{"document"}

			for i, doc := range documents {
				jsonBytes, _ := json.Marshal(doc)
				rows[i] = map[string]interface{}{"document": string(jsonBytes)}
			}

			return &QueryResult{
				Columns:    columns,
				Rows:       rows,
				RowCount:   int64(len(rows)),
				SQL:        query,
				ExecutedAt: start,
				Duration:   time.Since(start),
			}, nil
		}
	}

	return &QueryResult{
		Columns:    []string{"result"},
		Rows:       []map[string]interface{}{{"result": "MongoDB query translation not fully implemented. Try 'SHOW COLLECTIONS' or basic SELECT queries."}},
		RowCount:   1,
		SQL:        query,
		ExecutedAt: start,
		Duration:   time.Since(start),
	}, nil
}

// ExecuteNaturalLanguageQuery executes a natural language query
func (p *MongoDBProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
	return nil, fmt.Errorf("natural language queries not implemented for MongoDB provider")
}

// GetProviderType returns the provider type
func (p *MongoDBProvider) GetProviderType() ProviderType {
	return ProviderMongoDB
}

// GetDatabaseType returns the database type
func (p *MongoDBProvider) GetDatabaseType() DatabaseType {
	return "mongodb"
}

// GetConnectionInfo returns connection information
func (p *MongoDBProvider) GetConnectionInfo() ConnectionInfo {
	return ConnectionInfo{
		Provider:     p.GetProviderType(),
		DatabaseType: p.GetDatabaseType(),
		Host:         p.config.Host,
		Database:     p.config.Database,
		Username:     p.config.Username,
		SSL:          p.config.SSL,
		Features:     []DatabaseFeature{FeatureJSONSupport, FeatureScaling, FeatureCloudBackup},
		Metadata: map[string]interface{}{
			"document_database": true,
			"aggregation":       true,
			"atlas":             true,
		},
	}
}

// SupportsFeature checks if a feature is supported
func (p *MongoDBProvider) SupportsFeature(feature DatabaseFeature) bool {
	supportedFeatures := []DatabaseFeature{
		FeatureJSONSupport,
		FeatureScaling,
		FeatureCloudBackup,
		FeatureFullTextSearch,
	}
	for _, f := range supportedFeatures {
		if f == feature {
			return true
		}
	}
	return false
}

// NewBigQueryProvider creates a BigQuery provider
func NewBigQueryProvider(config ProviderConfig) (DatabaseProvider, error) {
	return NewBigQueryAnalyticsProvider(config)
}

// BigQueryProvider implements DatabaseProvider for Google BigQuery
type BigQueryProvider struct {
	config ProviderConfig
	client interface{} // Will be *bigquery.Client
}

// NewBigQueryAnalyticsProvider creates a new BigQuery provider
func NewBigQueryAnalyticsProvider(config ProviderConfig) (*BigQueryProvider, error) {
	if err := ValidateConfig(config); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	provider := &BigQueryProvider{
		config: config,
	}

	return provider, nil
}

// Connect establishes connection to BigQuery
func (p *BigQueryProvider) Connect(ctx context.Context) error {
	// BigQuery uses the Google Cloud client libraries
	// This would initialize the BigQuery client

	// Temporary imports usage to avoid build errors (remove when fully implemented)
	_ = &bigquery.Client{}
	_ = &iterator.Done

	return fmt.Errorf("BigQuery connection implementation - requires Google Cloud authentication")
}

// Disconnect closes the BigQuery client
func (p *BigQueryProvider) Disconnect(ctx context.Context) error {
	// BigQuery client cleanup
	return nil
}

// Ping tests the BigQuery connection
func (p *BigQueryProvider) Ping(ctx context.Context) error {
	// BigQuery ping implementation
	return fmt.Errorf("BigQuery ping not implemented - use connection test")
}

// GetConnection returns nil for BigQuery (doesn't use traditional SQL connections)
func (p *BigQueryProvider) GetConnection() (*sqlx.DB, error) {
	return nil, fmt.Errorf("BigQuery doesn't use traditional SQL connections")
}

// GetSchema returns BigQuery dataset information
func (p *BigQueryProvider) GetSchema(ctx context.Context) (string, error) {
	return "BigQuery Dataset Schema:\n======================\n\nSchema introspection not yet implemented", nil
}

// GetTableNames returns BigQuery table names
func (p *BigQueryProvider) GetTableNames(ctx context.Context) ([]string, error) {
	// This would use the BigQuery client to list tables
	return []string{"sample_table"}, nil
}

// GenerateDDL generates CREATE TABLE statements for BigQuery
func (p *BigQueryProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
	return "-- BigQuery DDL not yet implemented", nil
}

// ExecuteQuery executes a BigQuery SQL query
func (p *BigQueryProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
	// This would use the BigQuery client to execute queries
	start := time.Now()

	return &QueryResult{
		Columns:    []string{"result"},
		Rows:       []map[string]interface{}{{"result": "BigQuery query execution not yet implemented"}},
		RowCount:   1,
		SQL:        query,
		ExecutedAt: start,
		Duration:   time.Since(start),
	}, nil
}

// ExecuteNaturalLanguageQuery executes a natural language query
func (p *BigQueryProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
	return nil, fmt.Errorf("natural language queries not implemented for BigQuery provider")
}

// GetProviderType returns the provider type
func (p *BigQueryProvider) GetProviderType() ProviderType {
	return ProviderBigQuery
}

// GetDatabaseType returns the database type
func (p *BigQueryProvider) GetDatabaseType() DatabaseType {
	return "bigquery"
}

// GetConnectionInfo returns connection information
func (p *BigQueryProvider) GetConnectionInfo() ConnectionInfo {
	return ConnectionInfo{
		Provider:     p.GetProviderType(),
		DatabaseType: p.GetDatabaseType(),
		Database:     p.config.Database,
		Region:       p.config.Region,
		Features:     []DatabaseFeature{FeatureScaling, FeatureCloudBackup, FeatureJSONSupport},
		Metadata: map[string]interface{}{
			"project_id": p.config.ProjectID,
			"dataset_id": p.config.Database,
			"provider":   "gcp",
			"service":    "bigquery",
		},
	}
}

// SupportsFeature checks if a feature is supported
func (p *BigQueryProvider) SupportsFeature(feature DatabaseFeature) bool {
	supportedFeatures := []DatabaseFeature{FeatureScaling, FeatureCloudBackup, FeatureJSONSupport}
	for _, f := range supportedFeatures {
		if f == feature {
			return true
		}
	}
	return false
}

// Cloud provider specific implementations will go here in Phase 2
// For now, these are placeholders that return errors indicating they're not implemented

// Enhanced Supabase Provider (to be implemented in Phase 2)
type SupabaseEnhancedProvider struct {
	config ProviderConfig
	// Will include:
	// - PostgreSQL database connection
	// - Supabase client for real-time features
	// - Authentication integration
	// - Storage bucket access
	// - RPC function calls
}

// PlanetScale Provider (to be implemented in Phase 2)
type PlanetScaleEnhancedProvider struct {
	config ProviderConfig
	// Will include:
	// - MySQL database connection with optimized settings
	// - Branching API integration
	// - Deploy request management
	// - Performance metrics
	// - Connection string management
}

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

	provider := &AWSRDSProvider{
		config:   config,
		proxyMgr: NewProxyManager(),
	}

	return provider, nil
}

// Connect establishes connection to AWS RDS
func (p *AWSRDSProvider) Connect(ctx context.Context) error {
	// Initialize AWS configuration
	awsCfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return fmt.Errorf("failed to load AWS config: %w", err)
	}
	p.awsConfig = &awsCfg

	// Create RDS client
	p.rdsClient = rds.NewFromConfig(awsCfg)

	// Handle proxy connection if configured
	if p.config.Proxy != nil && p.config.Proxy.Type != ProxyTypeNone {
		proxyConn, err := p.proxyMgr.GetProxyConnection(p.config.Proxy, p.config.Name)
		if err != nil {
			return fmt.Errorf("failed to setup proxy connection: %w", err)
		}
		p.proxyConn = proxyConn
	}

	// Build connection string
	connStr, err := p.buildConnectionString(ctx)
	if err != nil {
		return fmt.Errorf("failed to build connection string: %w", err)
	}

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
	if err != nil {
		return fmt.Errorf("failed to open database connection: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(p.config.MaxOpenConns)
	db.SetMaxIdleConns(p.config.MaxIdleConns)
	db.SetConnMaxLifetime(p.config.ConnMaxLifetime)

	// Test connection
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("failed to ping database: %w", err)
	}

	p.db = db
	return nil
}

// buildConnectionString builds the connection string with IAM authentication if enabled
func (p *AWSRDSProvider) buildConnectionString(ctx context.Context) (string, error) {
	if p.config.ConnectionURL != "" {
		return p.config.ConnectionURL, nil
	}

	// Get connection host and port (may be modified by proxy)
	host := p.config.Host
	port := p.config.Port

	// Apply proxy configuration if available
	if p.proxyConn != nil {
		proxyHost, proxyPort, err := p.proxyConn.GetConnectionString(host, port)
		if err != nil {
			return "", fmt.Errorf("failed to get proxy connection string: %w", err)
		}
		host = proxyHost
		port = proxyPort
	}

	var connStr string

	// Check if IAM authentication is enabled
	if p.useIAMAuth() {
		// Generate IAM auth token
		token, err := p.generateIAMAuthToken(ctx)
		if err != nil {
			return "", fmt.Errorf("failed to generate IAM auth token: %w", err)
		}

		// Build connection string with IAM token
		switch p.config.DatabaseType {
		case MySQL:
			connStr = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?tls=%s",
				p.config.Username, token, host, port, p.config.Database,
				p.getTLSConfig())
		case PostgreSQL:
			sslMode := "require"
			if !p.config.SSL {
				sslMode = "disable"
			}
			connStr = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
				host, port, p.config.Username, token, p.config.Database, sslMode)
		}
	} else {
		// Build connection string with regular password
		switch p.config.DatabaseType {
		case MySQL:
			connStr = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?tls=%s",
				p.config.Username, p.config.Password, host, port, p.config.Database,
				p.getTLSConfig())
		case PostgreSQL:
			sslMode := "require"
			if !p.config.SSL {
				sslMode = "disable"
			}
			connStr = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
				host, port, p.config.Username, p.config.Password, p.config.Database, sslMode)
		}
	}

	return connStr, nil
}

// useIAMAuth determines if IAM authentication should be used
func (p *AWSRDSProvider) useIAMAuth() bool {
	// Check if explicitly disabled
	if !p.config.SSL {
		return false
	}

	// Use IAM auth if no password is provided and we have AWS credentials
	return p.config.Password == "" && p.awsConfig != nil
}

// generateIAMAuthToken generates an IAM authentication token
func (p *AWSRDSProvider) generateIAMAuthToken(ctx context.Context) (string, error) {
	if p.awsConfig == nil {
		return "", fmt.Errorf("AWS config not initialized")
	}

	endpoint := fmt.Sprintf("%s:%d", p.config.Host, p.config.Port)

	// Generate auth token
	token, err := auth.BuildAuthToken(ctx, endpoint, p.config.Region, p.config.Username, p.awsConfig.Credentials)
	if err != nil {
		return "", fmt.Errorf("failed to build auth token: %w", err)
	}

	return token, nil
}

// getTLSConfig returns the appropriate TLS configuration
func (p *AWSRDSProvider) getTLSConfig() string {
	if p.config.SSL {
		return "true"
	}
	return "false"
}

// Disconnect closes the AWS RDS connection
func (p *AWSRDSProvider) Disconnect(ctx context.Context) error {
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

// Ping tests the AWS RDS connection
func (p *AWSRDSProvider) Ping(ctx context.Context) error {
	if p.db == nil {
		return fmt.Errorf("AWS RDS database not connected")
	}
	return p.db.PingContext(ctx)
}

// GetConnection returns the database connection
func (p *AWSRDSProvider) GetConnection() (*sqlx.DB, error) {
	if p.db == nil {
		return nil, fmt.Errorf("AWS RDS database not connected")
	}
	return p.db, nil
}

// GetSchema returns AWS RDS database schema information
func (p *AWSRDSProvider) GetSchema(ctx context.Context) (string, error) {
	if p.db == nil {
		return "", fmt.Errorf("AWS RDS database not connected")
	}

	schema := fmt.Sprintf("AWS RDS Database: %s (%s)\\n", p.config.Database, p.config.DatabaseType)
	schema += fmt.Sprintf("Host: %s:%d\\n", p.config.Host, p.config.Port)
	schema += "================================\\n\\n"

	tables, err := p.GetTableNames(ctx)
	if err != nil {
		return schema + fmt.Sprintf("Error retrieving tables: %v", err), nil
	}

	for _, table := range tables {
		schema += fmt.Sprintf("Table: %s\\n", table)

		// Get column information
		var query string
		switch p.config.DatabaseType {
		case MySQL:
			query = fmt.Sprintf("DESCRIBE %s", table)
		case PostgreSQL:
			query = fmt.Sprintf(`
				SELECT column_name, data_type, is_nullable, column_default
				FROM information_schema.columns
				WHERE table_name = '%s'
				ORDER BY ordinal_position`, table)
		}

		if query != "" {
			rows, err := p.db.QueryContext(ctx, query)
			if err == nil {
				schema += "  Columns:\\n"
				columns, _ := rows.Columns()
				for rows.Next() {
					values := make([]interface{}, len(columns))
					pointers := make([]interface{}, len(columns))
					for i := range values {
						pointers[i] = &values[i]
					}
					if rows.Scan(pointers...) == nil {
						schema += fmt.Sprintf("    - %v\\n", values[0])
					}
				}
				rows.Close()
			}
		}
		schema += "\\n"
	}

	return schema, nil
}

// GetTableNames returns AWS RDS table names
func (p *AWSRDSProvider) GetTableNames(ctx context.Context) ([]string, error) {
	if p.db == nil {
		return nil, fmt.Errorf("AWS RDS database not connected")
	}

	var query string
	switch p.config.DatabaseType {
	case MySQL:
		query = "SHOW TABLES"
	case PostgreSQL:
		query = "SELECT tablename FROM pg_tables WHERE schemaname = 'public'"
	default:
		return nil, fmt.Errorf("unsupported database type: %s", p.config.DatabaseType)
	}

	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return nil, fmt.Errorf("failed to scan table name: %w", err)
		}
		tables = append(tables, tableName)
	}

	return tables, nil
}

// GenerateDDL generates DDL for AWS RDS tables
func (p *AWSRDSProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
	if p.db == nil {
		return "", fmt.Errorf("AWS RDS database not connected")
	}

	var ddl strings.Builder
	ddl.WriteString(fmt.Sprintf("-- AWS RDS DDL for %s\\n", p.config.DatabaseType))
	ddl.WriteString(fmt.Sprintf("-- Host: %s:%d\\n", p.config.Host, p.config.Port))
	ddl.WriteString("\\n")

	tables := tableNames
	if len(tables) == 0 {
		var err error
		tables, err = p.GetTableNames(ctx)
		if err != nil {
			return "", fmt.Errorf("failed to get table names: %w", err)
		}
	}

	for _, table := range tables {
		switch p.config.DatabaseType {
		case MySQL:
			query := fmt.Sprintf("SHOW CREATE TABLE %s", table)
			row := p.db.QueryRowContext(ctx, query)
			var tableName, createSQL string
			if err := row.Scan(&tableName, &createSQL); err == nil {
				ddl.WriteString(createSQL)
				ddl.WriteString(";\\n\\n")
			}
		case PostgreSQL:
			// For PostgreSQL, we'd need more complex queries to generate full DDL
			ddl.WriteString(fmt.Sprintf("-- DDL for table %s (requires pg_dump for complete DDL)\\n", table))
		}
	}

	return ddl.String(), nil
}

// ExecuteQuery executes a query on AWS RDS
func (p *AWSRDSProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
	start := time.Now()

	if p.db == nil {
		return nil, fmt.Errorf("AWS RDS database not connected")
	}

	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}
	defer rows.Close()

	// Get column names
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	// Scan results
	var results []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		pointers := make([]interface{}, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}

		if err := rows.Scan(pointers...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		row := make(map[string]interface{})
		for i, col := range columns {
			val := values[i]
			if b, ok := val.([]byte); ok {
				row[col] = string(b)
			} else {
				row[col] = val
			}
		}
		results = append(results, row)
	}

	return &QueryResult{
		Columns:    columns,
		Rows:       results,
		RowCount:   int64(len(results)),
		SQL:        query,
		ExecutedAt: start,
		Duration:   time.Since(start),
	}, nil
}

// ExecuteNaturalLanguageQuery executes a natural language query
func (p *AWSRDSProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
	return nil, fmt.Errorf("natural language queries not implemented for AWS RDS provider")
}

// GetProviderType returns the provider type
func (p *AWSRDSProvider) GetProviderType() ProviderType {
	return ProviderAWSRDS
}

// GetDatabaseType returns the database type
func (p *AWSRDSProvider) GetDatabaseType() DatabaseType {
	return p.config.DatabaseType
}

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

	// Add database-specific features
	switch p.config.DatabaseType {
	case MySQL:
		supportedFeatures = append(supportedFeatures, FeatureJSONSupport)
	case PostgreSQL:
		supportedFeatures = append(supportedFeatures, FeatureJSONSupport, FeatureFullTextSearch)
	}

	for _, f := range supportedFeatures {
		if f == feature {
			return true
		}
	}
	return false
}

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

	provider := &SupabaseProvider{
		config:   config,
		proxyMgr: NewProxyManager(),
	}

	return provider, nil
}

// Connect establishes connection to Supabase
func (p *SupabaseProvider) Connect(ctx context.Context) error {
	// Initialize Supabase client
	client, err := supabase.NewClient(p.config.Host, p.config.Password, &supabase.ClientOptions{})
	if err != nil {
		return fmt.Errorf("failed to create Supabase client: %w", err)
	}
	p.client = client

	// Handle proxy connection if configured
	if p.config.Proxy != nil && p.config.Proxy.Type != ProxyTypeNone {
		proxyConn, err := p.proxyMgr.GetProxyConnection(p.config.Proxy, p.config.Name)
		if err != nil {
			return fmt.Errorf("failed to setup proxy connection: %w", err)
		}
		p.proxyConn = proxyConn
	}

	// Build PostgreSQL connection string for direct database access
	connStr := p.buildConnectionString()

	// Open database connection (Supabase uses PostgreSQL)
	db, err := sqlx.Open("postgres", connStr)
	if err != nil {
		return fmt.Errorf("failed to open database connection: %w", err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(p.config.MaxOpenConns)
	db.SetMaxIdleConns(p.config.MaxIdleConns)
	db.SetConnMaxLifetime(p.config.ConnMaxLifetime)

	// Test connection
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("failed to ping database: %w", err)
	}

	p.db = db
	return nil
}

// buildConnectionString builds the PostgreSQL connection string for Supabase
func (p *SupabaseProvider) buildConnectionString() string {
	if p.config.ConnectionURL != "" {
		return p.config.ConnectionURL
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

	// Supabase uses PostgreSQL with specific formatting
	// Host format: db.{project-ref}.supabase.co
	sslMode := "require"
	if !p.config.SSL {
		sslMode = "disable"
	}

	// Disable SSL when using proxy (proxy handles SSL)
	if p.proxyConn != nil {
		sslMode = "disable"
	}

	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		host, port, p.config.Username, p.config.Password, p.config.Database, sslMode)
}

// Disconnect closes the Supabase connection
func (p *SupabaseProvider) Disconnect(ctx context.Context) error {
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

// Ping tests the Supabase connection
func (p *SupabaseProvider) Ping(ctx context.Context) error {
	if p.db == nil {
		return fmt.Errorf("Supabase database not connected")
	}
	return p.db.PingContext(ctx)
}

// GetConnection returns the database connection
func (p *SupabaseProvider) GetConnection() (*sqlx.DB, error) {
	if p.db == nil {
		return nil, fmt.Errorf("Supabase database not connected")
	}
	return p.db, nil
}

// GetSchema returns Supabase database schema information
func (p *SupabaseProvider) GetSchema(ctx context.Context) (string, error) {
	if p.db == nil {
		return "", fmt.Errorf("Supabase database not connected")
	}

	schema := fmt.Sprintf("Supabase Database: %s\\n", p.config.Database)
	schema += fmt.Sprintf("Project: %s\\n", p.config.Host)
	schema += "================================\\n\\n"

	tables, err := p.GetTableNames(ctx)
	if err != nil {
		return schema + fmt.Sprintf("Error retrieving tables: %v", err), nil
	}

	for _, table := range tables {
		schema += fmt.Sprintf("Table: %s\\n", table)

		// Get column information using PostgreSQL system tables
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
					if nullable.String == "YES" {
						nullableStr = "NULL"
					}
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
	if p.db == nil {
		return nil, fmt.Errorf("Supabase database not connected")
	}

	// Query for user tables in public schema
	query := `SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename`

	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return nil, fmt.Errorf("failed to scan table name: %w", err)
		}
		tables = append(tables, tableName)
	}

	return tables, nil
}

// GenerateDDL generates DDL for Supabase tables
func (p *SupabaseProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
	if p.db == nil {
		return "", fmt.Errorf("Supabase database not connected")
	}

	var ddl strings.Builder
	ddl.WriteString("-- Supabase PostgreSQL DDL\\n")
	ddl.WriteString(fmt.Sprintf("-- Project: %s\\n", p.config.Host))
	ddl.WriteString("\\n")

	tables := tableNames
	if len(tables) == 0 {
		var err error
		tables, err = p.GetTableNames(ctx)
		if err != nil {
			return "", fmt.Errorf("failed to get table names: %w", err)
		}
	}

	for _, table := range tables {
		// Get table definition using pg_dump style query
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
		if err == nil {
			ddl.WriteString(tableDDL)
			ddl.WriteString("\\n\\n")
		} else {
			// Fallback to basic table structure
			ddl.WriteString(fmt.Sprintf("-- Table: %s (DDL generation error: %v)\\n", table, err))
		}
	}

	return ddl.String(), nil
}

// ExecuteQuery executes a query on Supabase
func (p *SupabaseProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
	start := time.Now()

	if p.db == nil {
		return nil, fmt.Errorf("Supabase database not connected")
	}

	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}
	defer rows.Close()

	// Get column names
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	// Scan results
	var results []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		pointers := make([]interface{}, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}

		if err := rows.Scan(pointers...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		row := make(map[string]interface{})
		for i, col := range columns {
			val := values[i]
			if b, ok := val.([]byte); ok {
				row[col] = string(b)
			} else {
				row[col] = val
			}
		}
		results = append(results, row)
	}

	return &QueryResult{
		Columns:    columns,
		Rows:       results,
		RowCount:   int64(len(results)),
		SQL:        query,
		ExecutedAt: start,
		Duration:   time.Since(start),
	}, nil
}

// ExecuteNaturalLanguageQuery executes a natural language query
func (p *SupabaseProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
	return nil, fmt.Errorf("natural language queries not implemented for Supabase provider")
}

// GetProviderType returns the provider type
func (p *SupabaseProvider) GetProviderType() ProviderType {
	return ProviderSupabase
}

// GetDatabaseType returns the database type
func (p *SupabaseProvider) GetDatabaseType() DatabaseType {
	return PostgreSQL
}

// GetConnectionInfo returns connection information
func (p *SupabaseProvider) GetConnectionInfo() ConnectionInfo {
	return ConnectionInfo{
		Provider:     p.GetProviderType(),
		DatabaseType: p.GetDatabaseType(),
		Host:         p.config.Host,
		Database:     p.config.Database,
		Username:     p.config.Username,
		SSL:          p.config.SSL,
		Features:     []DatabaseFeature{FeatureTransactions, FeatureJSONSupport, FeatureFullTextSearch, FeatureRealtimeUpdates, FeatureCloudBackup},
		Metadata: map[string]interface{}{
			"supabase_project": p.config.Host,
			"postgresql":       true,
			"realtime":         true,
			"auth":             true,
			"storage":          true,
		},
	}
}

// SupportsFeature checks if a feature is supported
func (p *SupabaseProvider) SupportsFeature(feature DatabaseFeature) bool {
	supportedFeatures := []DatabaseFeature{
		FeatureTransactions,
		FeatureJSONSupport,
		FeatureFullTextSearch,
		FeatureRealtimeUpdates,
		FeatureCloudBackup,
		FeatureStoredProcedures, // PostgreSQL functions
	}

	for _, f := range supportedFeatures {
		if f == feature {
			return true
		}
	}
	return false
}

// Supabase-specific methods

// CreateRealtimeSubscription creates a realtime subscription for table changes
func (p *SupabaseProvider) CreateRealtimeSubscription(table string, events []string) error {
	if p.client == nil {
		return fmt.Errorf("Supabase client not connected")
	}

	// This would use the Supabase realtime functionality
	// Implementation would depend on specific realtime requirements
	return fmt.Errorf("realtime subscription not yet implemented")
}

// UploadFile uploads a file to Supabase storage
func (p *SupabaseProvider) UploadFile(bucket, path string, file []byte) error {
	if p.client == nil {
		return fmt.Errorf("Supabase client not connected")
	}

	// This would use the Supabase storage functionality
	return fmt.Errorf("file upload not yet implemented")
}

// InvokeFunction invokes a Supabase edge function
func (p *SupabaseProvider) InvokeFunction(name string, payload map[string]interface{}) (map[string]interface{}, error) {
	if p.client == nil {
		return nil, fmt.Errorf("Supabase client not connected")
	}

	// This would use the Supabase functions functionality
	return nil, fmt.Errorf("function invocation not yet implemented")
}

// Google Cloud SQL Provider (to be implemented in Phase 2)
type GoogleCloudSQLProvider struct {
	config ProviderConfig
	// Will include:
	// - Cloud SQL connection with service account auth
	// - SSL certificate management
	// - Cloud SQL Admin API integration
	// - Backup and restore functionality
	// - Performance insights
}

// BigQuery Provider implementation is above
