package wizard

import (
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
)

// ConfigurationTemplates provides pre-made configurations for common scenarios
type ConfigurationTemplates struct{}

// NewConfigurationTemplates creates a new templates instance
func NewConfigurationTemplates() *ConfigurationTemplates {
	return &ConfigurationTemplates{}
}

// GetLocalSQLiteTemplate returns a template for local SQLite database
func (t *ConfigurationTemplates) GetLocalSQLiteTemplate(name, path string) database.ProviderConfig {
	return database.ProviderConfig{
		Name:            name,
		Provider:        database.ProviderLocal,
		DatabaseType:    database.SQLite,
		Path:            path,
		SSL:             false,
		MaxOpenConns:    25,
		MaxIdleConns:    10,
		ConnMaxLifetime: 5 * time.Minute,
		EnabledFeatures: []database.DatabaseFeature{
			database.FeatureTransactions,
			database.FeatureFullTextSearch,
			database.FeatureJSONSupport,
		},
	}
}

// ListAvailableTemplates returns a list of available template names with descriptions
func (t *ConfigurationTemplates) ListAvailableTemplates() map[string]string {
	return map[string]string{
		"local-sqlite":     "Local SQLite database file",
		"local-mysql":      "Local MySQL server",
		"local-postgresql": "Local PostgreSQL server",
		"supabase":         "Supabase PostgreSQL cloud database",
		"aws-rds":          "AWS RDS (MySQL or PostgreSQL)",
		"google-cloud-sql": "Google Cloud SQL (MySQL or PostgreSQL)",
		"mongodb":          "MongoDB (local or Atlas)",
		"bigquery":         "Google BigQuery analytics database",
	}
}

// GetLocalMySQLTemplate returns a template for local MySQL database
func (t *ConfigurationTemplates) GetLocalMySQLTemplate(name, host, username, password, dbName string, port int) database.ProviderConfig {
	if port == 0 {
		port = 3306
	}

	return database.ProviderConfig{
		Name:            name,
		Provider:        database.ProviderLocal,
		DatabaseType:    database.MySQL,
		Host:            host,
		Port:            port,
		Username:        username,
		Password:        password,
		Database:        dbName,
		SSL:             false,
		SSLMode:         "",
		MaxOpenConns:    25,
		MaxIdleConns:    10,
		ConnMaxLifetime: 5 * time.Minute,
		EnabledFeatures: []database.DatabaseFeature{
			database.FeatureTransactions,
			database.FeatureStoredProcedures,
			database.FeatureFullTextSearch,
			database.FeatureJSONSupport,
		},
	}
}

// GetLocalPostgreSQLTemplate returns a template for local PostgreSQL database
func (t *ConfigurationTemplates) GetLocalPostgreSQLTemplate(name, host, username, password, dbName string, port int) database.ProviderConfig {
	if port == 0 {
		port = 5432
	}

	return database.ProviderConfig{
		Name:            name,
		Provider:        database.ProviderLocal,
		DatabaseType:    database.PostgreSQL,
		Host:            host,
		Port:            port,
		Username:        username,
		Password:        password,
		Database:        dbName,
		SSL:             false,
		SSLMode:         "disable",
		MaxOpenConns:    25,
		MaxIdleConns:    10,
		ConnMaxLifetime: 5 * time.Minute,
		EnabledFeatures: []database.DatabaseFeature{
			database.FeatureTransactions,
			database.FeatureStoredProcedures,
			database.FeatureFullTextSearch,
			database.FeatureJSONSupport,
		},
	}
}

// GetSupabaseTemplate returns a template for Supabase PostgreSQL database
func (t *ConfigurationTemplates) GetSupabaseTemplate(name, projectRef, password string) database.ProviderConfig {
	return database.ProviderConfig{
		Name:            name,
		Provider:        database.ProviderSupabase,
		DatabaseType:    database.PostgreSQL,
		Host:            "db." + projectRef + ".supabase.co",
		Port:            5432,
		Username:        "postgres",
		Password:        password,
		Database:        "postgres",
		SSL:             true,
		SSLMode:         "require",
		Region:          "auto-detect",
		MaxOpenConns:    20, // Supabase has connection limits
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
		EnabledFeatures: []database.DatabaseFeature{
			database.FeatureRealtimeUpdates,
			database.FeatureJSONSupport,
			database.FeatureCloudBackup,
			database.FeatureTransactions,
			database.FeatureStoredProcedures,
			database.FeatureFullTextSearch,
		},
		Metadata: map[string]interface{}{
			"project_ref": projectRef,
			"api_url":     "https://" + projectRef + ".supabase.co",
		},
	}
}
