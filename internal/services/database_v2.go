package services

import (
	"context"
	"fmt"

	"github.com/mcpdb/mcpdb/internal/config"
	"github.com/mcpdb/mcpdb/internal/database"
)

// DatabaseServiceV2 provides a unified interface for database operations using the new provider system
type DatabaseServiceV2 struct {
	manager *database.DatabaseManager
	config  *config.Config
}

// NewDatabaseServiceV2 creates a new database service with the updated provider system
func NewDatabaseServiceV2(cfg *config.Config) (*DatabaseServiceV2, error) {
	manager := database.NewDatabaseManager()
	
	service := &DatabaseServiceV2{
		manager: manager,
		config:  cfg,
	}

	// Load providers from config
	if err := service.loadProvidersFromConfig(); err != nil {
		return nil, fmt.Errorf("failed to load providers: %w", err)
	}

	return service, nil
}

// loadProvidersFromConfig converts legacy config to new provider system
func (s *DatabaseServiceV2) loadProvidersFromConfig() error {
	// Convert legacy database configurations to new provider configs
	var providerConfigs []database.ProviderConfig

	// Handle configured databases from the legacy system
	if s.config.Databases.Databases != nil {
		for name, dbConfig := range s.config.Databases.Databases {
			providerConfig := database.ProviderConfig{
				Name:            name,
				Provider:        database.ProviderLocal, // Assume local for legacy configs
				DatabaseType:    dbConfig.Type,
				ConnectionURL:   dbConfig.ConnectionURL,
				Host:            dbConfig.Host,
				Port:            dbConfig.Port,
				Username:        dbConfig.Username,
				Password:        dbConfig.Password,
				Database:        dbConfig.Database,
				Path:            dbConfig.Path,
				SSL:             dbConfig.UseSSL,
				SSLMode:         dbConfig.SSLMode,
				SSLCAPath:       dbConfig.SSLCA,
				SSLCertPath:     dbConfig.SSLCert,
				SSLKeyPath:      dbConfig.SSLKey,
				MaxOpenConns:    s.config.Databases.ConnectionPool.MaxOpenConns,
				MaxIdleConns:    s.config.Databases.ConnectionPool.MaxIdleConns,
			}

			// Try to detect cloud provider if connection URL is provided
			if providerConfig.ConnectionURL != "" {
				if provider, dbType, err := database.DetectProviderFromURL(providerConfig.ConnectionURL); err == nil {
					providerConfig.Provider = provider
					providerConfig.DatabaseType = dbType
				}
			}

			providerConfigs = append(providerConfigs, providerConfig)
		}
	}

	// If no databases are configured, set up a default SQLite database
	if len(providerConfigs) == 0 {
		defaultConfig := database.ProviderConfig{
			Name:         "default",
			Provider:     database.ProviderLocal,
			DatabaseType: database.SQLite,
			Path:         s.config.Databases.DefaultPath,
			MaxOpenConns: 25,
			MaxIdleConns: 10,
		}
		providerConfigs = append(providerConfigs, defaultConfig)
	}

	// Load all provider configurations
	managerConfig := database.DatabaseManagerConfig{
		Providers: providerConfigs,
	}

	return s.manager.LoadConfig(managerConfig)
}

// GetManager returns the underlying database manager
func (s *DatabaseServiceV2) GetManager() *database.DatabaseManager {
	return s.manager
}

// GetSchema retrieves the schema for a given database
func (s *DatabaseServiceV2) GetSchema(ctx context.Context, databaseName string) (string, error) {
	return s.manager.GetSchema(ctx, databaseName)
}

// ExecuteSQL executes a SQL query and returns the results
func (s *DatabaseServiceV2) ExecuteSQL(ctx context.Context, databaseName, sqlQuery string) (*database.QueryResult, error) {
	return s.manager.ExecuteQuery(ctx, databaseName, sqlQuery)
}

// ExecuteNaturalLanguageQuery executes a natural language query
func (s *DatabaseServiceV2) ExecuteNaturalLanguageQuery(ctx context.Context, databaseName, nlQuery string) (*database.QueryResult, error) {
	return s.manager.ExecuteNaturalLanguageQuery(ctx, databaseName, nlQuery)
}

// GetTableNames returns table names for a database
func (s *DatabaseServiceV2) GetTableNames(ctx context.Context, databaseName string) ([]string, error) {
	return s.manager.GetTableNames(ctx, databaseName)
}

// GenerateDDL generates DDL statements for tables
func (s *DatabaseServiceV2) GenerateDDL(ctx context.Context, databaseName string, tableNames ...string) (string, error) {
	return s.manager.GenerateDDL(ctx, databaseName, tableNames...)
}

// AddDatabase adds a new database provider at runtime
func (s *DatabaseServiceV2) AddDatabase(name, connectionURL string) error {
	return s.manager.DetectAndAddProvider(name, connectionURL)
}

// ListDatabases returns all available database names
func (s *DatabaseServiceV2) ListDatabases() []string {
	return s.manager.ListProviders()
}

// GetDatabaseInfo returns information about a specific database
func (s *DatabaseServiceV2) GetDatabaseInfo(databaseName string) (database.ConnectionInfo, error) {
	return s.manager.GetConnectionInfo(databaseName)
}

// GetAllDatabaseInfo returns information about all databases
func (s *DatabaseServiceV2) GetAllDatabaseInfo() map[string]database.ConnectionInfo {
	return s.manager.GetAllConnectionInfo()
}

// ConnectAll connects to all configured databases
func (s *DatabaseServiceV2) ConnectAll(ctx context.Context) error {
	return s.manager.ConnectAll(ctx)
}

// ConnectDatabase connects to a specific database
func (s *DatabaseServiceV2) ConnectDatabase(ctx context.Context, databaseName string) error {
	return s.manager.ConnectProvider(ctx, databaseName)
}

// HealthCheck performs health checks on all databases
func (s *DatabaseServiceV2) HealthCheck(ctx context.Context) map[string]database.HealthStatus {
	return s.manager.HealthCheck(ctx)
}

// PingAll pings all databases
func (s *DatabaseServiceV2) PingAll(ctx context.Context) map[string]error {
	return s.manager.PingAll(ctx)
}

// ValidateConfig checks if the configuration is valid for database operations
func (s *DatabaseServiceV2) ValidateConfig() error {
	if s.config.Databases.DefaultPath == "" {
		return fmt.Errorf("database default path is not configured")
	}
	return nil
}

// Shutdown gracefully shuts down the database service
func (s *DatabaseServiceV2) Shutdown() error {
	return s.manager.Shutdown()
}

// QuickAddLocalDatabase is a convenience method for adding local databases
func (s *DatabaseServiceV2) QuickAddLocalDatabase(name, dbType, path string) error {
	var connectionString string
	switch dbType {
	case "sqlite", "sqlite3":
		connectionString = "sqlite://" + path
	case "mysql":
		connectionString = path // Assume path is already a connection string
	case "postgres", "postgresql":
		connectionString = path // Assume path is already a connection string
	default:
		return fmt.Errorf("unsupported database type: %s", dbType)
	}

	return s.manager.QuickSetupLocal(name, dbType, connectionString)
}