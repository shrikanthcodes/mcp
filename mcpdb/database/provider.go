package database

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// ProviderType represents different database provider types
type ProviderType string

const (
	ProviderLocal       ProviderType = "local"
	ProviderSupabase    ProviderType = "supabase"
	ProviderPlanetScale ProviderType = "planetscale"
	ProviderAWSRDS      ProviderType = "aws_rds"
	ProviderGoogleCloud ProviderType = "google_cloud"
	ProviderMongoDB     ProviderType = "mongodb"
	ProviderBigQuery    ProviderType = "bigquery"
)

// DatabaseProvider defines the interface that all database providers must implement
type DatabaseProvider interface {
	// Connection management
	Connect(ctx context.Context) error
	Disconnect(ctx context.Context) error
	Ping(ctx context.Context) error
	GetConnection() (*sqlx.DB, error)

	// Schema operations
	GetSchema(ctx context.Context) (string, error)
	GetTableNames(ctx context.Context) ([]string, error)
	GenerateDDL(ctx context.Context, tableNames ...string) (string, error)

	// Query operations
	ExecuteQuery(ctx context.Context, query string) (*QueryResult, error)
	ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error)

	// Provider-specific information
	GetProviderType() ProviderType
	GetDatabaseType() DatabaseType
	GetConnectionInfo() ConnectionInfo
	SupportsFeature(feature DatabaseFeature) bool
}

// DatabaseFeature represents features that providers may or may not support
type DatabaseFeature string

const (
	FeatureNaturalLanguageQuery DatabaseFeature = "natural_language_query"
	FeatureTransactions         DatabaseFeature = "transactions"
	FeatureStoredProcedures     DatabaseFeature = "stored_procedures"
	FeatureJSONSupport          DatabaseFeature = "json_support"
	FeatureFullTextSearch       DatabaseFeature = "full_text_search"
	FeatureRealtimeUpdates      DatabaseFeature = "realtime_updates"
	FeatureCloudBackup          DatabaseFeature = "cloud_backup"
	FeatureScaling              DatabaseFeature = "scaling"
	FeatureBranching            DatabaseFeature = "branching"
	FeaturePointInTimeRecovery  DatabaseFeature = "point_in_time_recovery"
)

// ConnectionInfo holds provider connection information
type ConnectionInfo struct {
	Provider     ProviderType           `json:"provider"`
	DatabaseType DatabaseType           `json:"database_type"`
	Host         string                 `json:"host,omitempty"`
	Port         int                    `json:"port,omitempty"`
	Database     string                 `json:"database"`
	Username     string                 `json:"username,omitempty"`
	SSL          bool                   `json:"ssl"`
	Region       string                 `json:"region,omitempty"`
	Features     []DatabaseFeature      `json:"supported_features"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// ProviderConfig holds unified configuration for all provider types
type ProviderConfig struct {
	// Basic configuration
	Name         string       `yaml:"name"`
	Provider     ProviderType `yaml:"provider"`
	DatabaseType DatabaseType `yaml:"database_type"`

	// Connection details
	ConnectionURL string `yaml:"connection_url,omitempty"`
	Host          string `yaml:"host,omitempty"`
	Port          int    `yaml:"port,omitempty"`
	Username      string `yaml:"username,omitempty"`
	Password      string `yaml:"password,omitempty"`
	Database      string `yaml:"database,omitempty"`
	Path          string `yaml:"path,omitempty"` // For local SQLite files

	// SSL/TLS configuration
	SSL         bool   `yaml:"ssl,omitempty"`
	SSLMode     string `yaml:"ssl_mode,omitempty"`
	SSLCAPath   string `yaml:"ssl_ca_path,omitempty"`
	SSLCertPath string `yaml:"ssl_cert_path,omitempty"`
	SSLKeyPath  string `yaml:"ssl_key_path,omitempty"`

	// Proxy configuration
	Proxy *ProxyConfig `yaml:"proxy,omitempty"`

	// Cloud provider specific
	Region       string `yaml:"region,omitempty"`
	ProjectID    string `yaml:"project_id,omitempty"`   // Google Cloud
	InstanceID   string `yaml:"instance_id,omitempty"`  // Google Cloud SQL
	Organization string `yaml:"organization,omitempty"` // PlanetScale
	APIKey       string `yaml:"api_key,omitempty"`      // Provider API key

	// Connection pool settings
	MaxOpenConns    int           `yaml:"max_open_conns,omitempty"`
	MaxIdleConns    int           `yaml:"max_idle_conns,omitempty"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime,omitempty"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time,omitempty"`

	// Features to enable/disable
	EnabledFeatures  []DatabaseFeature `yaml:"enabled_features,omitempty"`
	DisabledFeatures []DatabaseFeature `yaml:"disabled_features,omitempty"`

	// Additional metadata
	Metadata map[string]interface{} `yaml:"metadata,omitempty"`
}

// ProxyConfig holds configuration for database proxy connections
type ProxyConfig struct {
	// Proxy type
	Type ProxyType `yaml:"type"`

	// Proxy connection details
	Host     string `yaml:"host,omitempty"`
	Port     int    `yaml:"port,omitempty"`
	Username string `yaml:"username,omitempty"`
	Password string `yaml:"password,omitempty"`

	// Cloud-specific proxy settings
	Instance string `yaml:"instance,omitempty"` // For cloud-sql-proxy: PROJECT:REGION:INSTANCE
	Region   string `yaml:"region,omitempty"`   // For AWS RDS Proxy

	// Local proxy settings
	LocalPort int `yaml:"local_port,omitempty"` // Local port for proxy to bind to

	// Proxy authentication
	AuthToken string `yaml:"auth_token,omitempty"`

	// Proxy options
	AutoStart bool `yaml:"auto_start,omitempty"` // Automatically start proxy process
	Timeout   int  `yaml:"timeout,omitempty"`    // Proxy connection timeout in seconds

	// Additional proxy-specific options
	Options map[string]interface{} `yaml:"options,omitempty"`
}

// ProxyType represents the type of proxy connection
type ProxyType string

const (
	ProxyTypeNone          ProxyType = "none"
	ProxyTypeCloudSQLProxy ProxyType = "cloud-sql-proxy"
	ProxyTypeAWSRDSProxy   ProxyType = "aws-rds-proxy"
	ProxyTypeSOCKS         ProxyType = "socks"
	ProxyTypeHTTP          ProxyType = "http"
	ProxyTypeSSH           ProxyType = "ssh"
	ProxyTypeCustom        ProxyType = "custom"
)

// QueryResult represents the result of a database query
type QueryResult struct {
	Columns    []string                 `json:"columns"`
	Rows       []map[string]interface{} `json:"rows"`
	RowCount   int64                    `json:"row_count"`
	ExecutedAt time.Time                `json:"executed_at"`
	Duration   time.Duration            `json:"duration"`
	SQL        string                   `json:"sql,omitempty"`
	Error      string                   `json:"error,omitempty"`
}

// ProviderFactory creates database providers based on configuration
type ProviderFactory struct {
	providers map[string]DatabaseProvider
}

// NewProviderFactory creates a new provider factory
func NewProviderFactory() *ProviderFactory {
	return &ProviderFactory{
		providers: make(map[string]DatabaseProvider),
	}
}

// CreateProvider creates a database provider based on the configuration
func (f *ProviderFactory) CreateProvider(config ProviderConfig) (DatabaseProvider, error) {
	switch config.Provider {
	case ProviderLocal:
		return NewLocalProvider(config)
	case ProviderSupabase:
		return NewSupabaseProvider(config)
	case ProviderPlanetScale:
		return NewPlanetScaleProvider(config)
	case ProviderAWSRDS:
		return NewAWSRDSProvider(config)
	case ProviderGoogleCloud:
		return NewGoogleCloudProvider(config)
	case ProviderMongoDB:
		return NewMongoDBProvider(config)
	case ProviderBigQuery:
		return NewBigQueryProvider(config)
	default:
		return nil, fmt.Errorf("unsupported provider type: %s", config.Provider)
	}
}

// RegisterProvider registers a provider instance with a name
func (f *ProviderFactory) RegisterProvider(name string, provider DatabaseProvider) {
	f.providers[name] = provider
}

// GetProvider returns a registered provider by name
func (f *ProviderFactory) GetProvider(name string) (DatabaseProvider, error) {
	provider, exists := f.providers[name]
	if !exists {
		return nil, fmt.Errorf("provider not found: %s", name)
	}
	return provider, nil
}

// ListProviders returns all registered provider names
func (f *ProviderFactory) ListProviders() []string {
	names := make([]string, 0, len(f.providers))
	for name := range f.providers {
		names = append(names, name)
	}
	return names
}

// DetectProviderFromURL automatically detects the provider type from a connection URL
func DetectProviderFromURL(connectionURL string) (ProviderType, DatabaseType, error) {
	u, err := url.Parse(connectionURL)
	if err != nil {
		return "", "", fmt.Errorf("invalid connection URL: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())

	switch {
	// Supabase detection
	case strings.Contains(host, "supabase.co") || strings.Contains(host, "supabase.com"):
		return ProviderSupabase, PostgreSQL, nil

	// PlanetScale detection
	case strings.Contains(host, "psdb.cloud") || strings.Contains(host, "planetscale"):
		return ProviderPlanetScale, MySQL, nil

	// AWS RDS detection
	case strings.Contains(host, "rds.amazonaws.com") || strings.Contains(host, "amazonaws.com"):
		if scheme == "mysql" {
			return ProviderAWSRDS, MySQL, nil
		} else if scheme == "postgres" || scheme == "postgresql" {
			return ProviderAWSRDS, PostgreSQL, nil
		}

	// Google Cloud SQL detection
	case strings.Contains(host, "googleapis.com") || strings.Contains(host, "cloudsql"):
		if scheme == "mysql" {
			return ProviderGoogleCloud, MySQL, nil
		} else if scheme == "postgres" || scheme == "postgresql" {
			return ProviderGoogleCloud, PostgreSQL, nil
		}

	// MongoDB detection
	case scheme == "mongodb" || scheme == "mongodb+srv":
		return ProviderMongoDB, "mongodb", nil

	// BigQuery detection (usually accessed via service account JSON, but could have custom scheme)
	case scheme == "bigquery":
		return ProviderBigQuery, "bigquery", nil

	// Local database detection
	case scheme == "sqlite" || scheme == "sqlite3" || scheme == "file":
		return ProviderLocal, SQLite, nil
	case scheme == "mysql":
		return ProviderLocal, MySQL, nil
	case scheme == "postgres" || scheme == "postgresql":
		return ProviderLocal, PostgreSQL, nil
	}

	return "", "", fmt.Errorf("unable to detect provider from URL: %s", connectionURL)
}

// GenerateMinimalConfig creates a minimal configuration from basic parameters
func GenerateMinimalConfig(name, connectionURL string) (ProviderConfig, error) {
	provider, dbType, err := DetectProviderFromURL(connectionURL)
	if err != nil {
		return ProviderConfig{}, err
	}

	config := ProviderConfig{
		Name:          name,
		Provider:      provider,
		DatabaseType:  dbType,
		ConnectionURL: connectionURL,
		SSL:           true, // Default to SSL for cloud providers
	}

	// Set reasonable defaults based on provider
	switch provider {
	case ProviderSupabase:
		config.EnabledFeatures = []DatabaseFeature{
			FeatureRealtimeUpdates,
			FeatureJSONSupport,
			FeatureCloudBackup,
		}
	case ProviderPlanetScale:
		config.EnabledFeatures = []DatabaseFeature{
			FeatureBranching,
			FeatureScaling,
			FeaturePointInTimeRecovery,
		}
	case ProviderAWSRDS:
		config.EnabledFeatures = []DatabaseFeature{
			FeatureCloudBackup,
			FeatureScaling,
			FeaturePointInTimeRecovery,
		}
	case ProviderLocal:
		config.SSL = false // Local databases typically don't use SSL
		config.EnabledFeatures = []DatabaseFeature{
			FeatureTransactions,
			FeatureFullTextSearch,
		}
	}

	// Set default connection pool settings
	config.MaxOpenConns = 25
	config.MaxIdleConns = 10
	config.ConnMaxLifetime = 5 * time.Minute
	config.ConnMaxIdleTime = 1 * time.Minute

	return config, nil
}

// ValidateConfig validates a provider configuration
func ValidateConfig(config ProviderConfig) error {
	if config.Name == "" {
		return fmt.Errorf("provider name is required")
	}

	if config.Provider == "" {
		return fmt.Errorf("provider type is required")
	}

	if config.DatabaseType == "" {
		return fmt.Errorf("database type is required")
	}

	// Validate connection information
	if config.ConnectionURL == "" {
		// If no connection URL, check for individual parameters
		switch config.Provider {
		case ProviderLocal:
			if config.DatabaseType == SQLite && config.Path == "" && config.Database == "" {
				return fmt.Errorf("path or database name is required for SQLite")
			}
			if config.DatabaseType != SQLite && (config.Host == "" || config.Database == "") {
				return fmt.Errorf("host and database are required for %s", config.DatabaseType)
			}
		default:
			if config.Host == "" || config.Database == "" {
				return fmt.Errorf("host and database are required for %s provider", config.Provider)
			}
		}
	}

	// Validate cloud provider specific requirements
	switch config.Provider {
	case ProviderGoogleCloud:
		if config.ProjectID == "" {
			return fmt.Errorf("project_id is required for Google Cloud provider")
		}
	case ProviderPlanetScale:
		if config.Organization == "" {
			return fmt.Errorf("organization is required for PlanetScale provider")
		}
	}

	return nil
}
