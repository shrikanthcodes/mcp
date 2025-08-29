package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "github.com/denisenkom/go-mssqldb"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"
	"gopkg.in/yaml.v3"
)

// DatabaseType represents the type of database
type DatabaseType string

const (
	SQLite     DatabaseType = "sqlite"
	MySQL      DatabaseType = "mysql"
	PostgreSQL DatabaseType = "postgres"
	SQLServer  DatabaseType = "sqlserver"
)

// DatabaseConfig holds configuration for a specific database connection
type DatabaseConfig struct {
	Type     DatabaseType `yaml:"type"`
	Host     string       `yaml:"host,omitempty"`
	Port     int          `yaml:"port,omitempty"`
	Username string       `yaml:"username,omitempty"`
	Password string       `yaml:"password,omitempty"`
	Database string       `yaml:"database,omitempty"`
	Path     string       `yaml:"path,omitempty"`    // For SQLite
	SSLMode  string       `yaml:"sslmode,omitempty"` // For PostgreSQL
	// New fields for cloud database support
	ConnectionURL string `yaml:"connection_url,omitempty"` // Full connection string/DSN
	UseSSL        bool   `yaml:"use_ssl,omitempty"`        // Force SSL for MySQL
	SSLCA         string `yaml:"ssl_ca,omitempty"`         // SSL CA certificate path
	SSLCert       string `yaml:"ssl_cert,omitempty"`       // SSL client certificate path
	SSLKey        string `yaml:"ssl_key,omitempty"`        // SSL client key path
}

// ConnectionConfig holds connection pool configuration
type ConnectionConfig struct {
	DefaultPath     string        `yaml:"default_path"`
	MaxOpenConns    int           `yaml:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime"`
}

// DBConfig holds the database connection pool configuration
type DBConfig struct {
	DefaultPath    string                    `yaml:"default_path"`
	ConnectionPool PoolConfig                `yaml:"connection_pool"`
	Databases      map[string]DatabaseConfig `yaml:"databases,omitempty"`
}

// PoolConfig holds the connection pool settings
type PoolConfig struct {
	MaxOpenConns    int    `yaml:"max_open_conns"`
	MaxIdleConns    int    `yaml:"max_idle_conns"`
	ConnMaxLifetime string `yaml:"conn_max_lifetime"`
}

// ConnectionPool manages database connections
type ConnectionPool struct {
	config    *ConnectionConfig
	dbConfigs map[string]DatabaseConfig
}

// DBManager manages database connections with thread safety
type DBManager struct {
	db     *sql.DB
	sqlxDB *sqlx.DB
	mu     sync.RWMutex
	config DBConfig
}

// NewConnectionPool creates a new connection pool
func NewConnectionPool(config *ConnectionConfig) *ConnectionPool {
	return &ConnectionPool{
		config:    config,
		dbConfigs: make(map[string]DatabaseConfig),
	}
}

// NewConnectionPoolWithDatabases creates a new connection pool with database configurations
func NewConnectionPoolWithDatabases(config *ConnectionConfig, dbConfigs map[string]DatabaseConfig) *ConnectionPool {
	return &ConnectionPool{
		config:    config,
		dbConfigs: dbConfigs,
	}
}

// GetConnection returns a database connection for the specified database
func (cp *ConnectionPool) GetConnection(databaseName string) (*sqlx.DB, error) {
	// Check if there's a specific configuration for this database
	if dbConfig, exists := cp.dbConfigs[databaseName]; exists {
		return cp.GetConnectionWithConfig(dbConfig)
	}

	// Fall back to default SQLite behavior
	dbPath := filepath.Join(cp.config.DefaultPath, databaseName)
	if !strings.HasSuffix(databaseName, ".db") {
		dbPath += ".db"
	}

	db, err := sqlx.Connect("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database %s: %w", databaseName, err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(cp.config.MaxOpenConns)
	db.SetMaxIdleConns(cp.config.MaxIdleConns)
	db.SetConnMaxLifetime(cp.config.ConnMaxLifetime)

	return db, nil
}

// GetConnectionWithConfig returns a database connection using the provided database configuration
func (cp *ConnectionPool) GetConnectionWithConfig(dbConfig DatabaseConfig) (*sqlx.DB, error) {
	var driverName string
	var dataSourceName string

	// If a connection URL is provided, use it directly
	if dbConfig.ConnectionURL != "" {
		switch dbConfig.Type {
		case SQLite:
			driverName = "sqlite3"
		case MySQL:
			driverName = "mysql"
		case PostgreSQL:
			driverName = "postgres"
		default:
			return nil, fmt.Errorf("unsupported database type: %s", dbConfig.Type)
		}
		dataSourceName = dbConfig.ConnectionURL
	} else {
		// Build connection string from individual parameters
		switch dbConfig.Type {
		case SQLite:
			driverName = "sqlite3"
			dbPath := dbConfig.Path
			if dbPath == "" {
				dbPath = filepath.Join(cp.config.DefaultPath, dbConfig.Database)
				if !strings.HasSuffix(dbPath, ".db") {
					dbPath += ".db"
				}
			}
			dataSourceName = dbPath

		case MySQL:
			driverName = "mysql"
			port := dbConfig.Port
			if port == 0 {
				port = 3306
			}

			// Build MySQL connection string with SSL options
			params := []string{"parseTime=true"}
			if dbConfig.UseSSL {
				params = append(params, "tls=true")
				if dbConfig.SSLCA != "" {
					params = append(params, fmt.Sprintf("ssl-ca=%s", dbConfig.SSLCA))
				}
				if dbConfig.SSLCert != "" {
					params = append(params, fmt.Sprintf("ssl-cert=%s", dbConfig.SSLCert))
				}
				if dbConfig.SSLKey != "" {
					params = append(params, fmt.Sprintf("ssl-key=%s", dbConfig.SSLKey))
				}
			}

			dataSourceName = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?%s",
				dbConfig.Username, dbConfig.Password, dbConfig.Host, port, dbConfig.Database, strings.Join(params, "&"))

		case PostgreSQL:
			driverName = "postgres"
			port := dbConfig.Port
			if port == 0 {
				port = 5432
			}
			sslMode := dbConfig.SSLMode
			if sslMode == "" {
				sslMode = "disable"
			}

			// Build PostgreSQL connection string with SSL options
			dataSourceName = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
				dbConfig.Host, port, dbConfig.Username, dbConfig.Password, dbConfig.Database, sslMode)

			// Add SSL certificate options if provided
			if dbConfig.SSLCA != "" {
				dataSourceName += fmt.Sprintf(" sslrootcert=%s", dbConfig.SSLCA)
			}
			if dbConfig.SSLCert != "" {
				dataSourceName += fmt.Sprintf(" sslcert=%s", dbConfig.SSLCert)
			}
			if dbConfig.SSLKey != "" {
				dataSourceName += fmt.Sprintf(" sslkey=%s", dbConfig.SSLKey)
			}

		case SQLServer:
			driverName = "sqlserver"
			port := dbConfig.Port
			if port == 0 {
				port = 1433
			}

			// Build SQL Server connection string
			dataSourceName = fmt.Sprintf("server=%s;port=%d;user id=%s;password=%s;database=%s",
				dbConfig.Host, port, dbConfig.Username, dbConfig.Password, dbConfig.Database)

			// Add encryption options if SSL is enabled
			if dbConfig.UseSSL {
				dataSourceName += ";encrypt=true;trustservercertificate=true"
			} else {
				dataSourceName += ";encrypt=false"
			}

		default:
			return nil, fmt.Errorf("unsupported database type: %s", dbConfig.Type)
		}
	}

	db, err := sqlx.Connect(driverName, dataSourceName)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s database: %w", dbConfig.Type, err)
	}

	// Configure connection pool
	db.SetMaxOpenConns(cp.config.MaxOpenConns)
	db.SetMaxIdleConns(cp.config.MaxIdleConns)
	db.SetConnMaxLifetime(cp.config.ConnMaxLifetime)

	return db, nil
}

// CloseConnection closes a database connection
func (cp *ConnectionPool) CloseConnection(db *sqlx.DB) error {
	return db.Close()
}

// NewDBManager creates a new DBManager
func NewDBManager(config DBConfig) (*DBManager, error) {
	conn, err := sql.Open("sqlite3", config.DefaultPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Configure connection pool
	poolConfig := config.ConnectionPool
	conn.SetMaxOpenConns(poolConfig.MaxOpenConns)
	conn.SetMaxIdleConns(poolConfig.MaxIdleConns)

	// Parse ConnMaxLifetime
	lifetime, err := time.ParseDuration(poolConfig.ConnMaxLifetime)
	if err != nil {
		return nil, fmt.Errorf("failed to parse connection max lifetime: %w", err)
	}
	conn.SetConnMaxLifetime(lifetime)

	// Verify connection
	if err = conn.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Create sqlx wrapper
	sqlxDB := sqlx.NewDb(conn, "sqlite3")

	return &DBManager{
		db:     conn,
		sqlxDB: sqlxDB,
		config: config,
	}, nil
}

// NewDBManagerWithConfig creates a new DBManager using a specific database configuration
func NewDBManagerWithConfig(dbConfig DatabaseConfig, poolConfig PoolConfig) (*DBManager, error) {
	var driverName string
	var dataSourceName string

	switch dbConfig.Type {
	case SQLite:
		driverName = "sqlite3"
		dataSourceName = dbConfig.Path
		if dataSourceName == "" {
			dataSourceName = dbConfig.Database
		}

	case MySQL:
		driverName = "mysql"
		port := dbConfig.Port
		if port == 0 {
			port = 3306
		}
		dataSourceName = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true",
			dbConfig.Username, dbConfig.Password, dbConfig.Host, port, dbConfig.Database)

	case PostgreSQL:
		driverName = "postgres"
		port := dbConfig.Port
		if port == 0 {
			port = 5432
		}
		sslMode := dbConfig.SSLMode
		if sslMode == "" {
			sslMode = "disable"
		}
		dataSourceName = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			dbConfig.Host, port, dbConfig.Username, dbConfig.Password, dbConfig.Database, sslMode)

	case SQLServer:
		driverName = "sqlserver"
		port := dbConfig.Port
		if port == 0 {
			port = 1433
		}
		dataSourceName = fmt.Sprintf("server=%s;port=%d;user id=%s;password=%s;database=%s;encrypt=false",
			dbConfig.Host, port, dbConfig.Username, dbConfig.Password, dbConfig.Database)

	default:
		return nil, fmt.Errorf("unsupported database type: %s", dbConfig.Type)
	}

	conn, err := sql.Open(driverName, dataSourceName)
	if err != nil {
		return nil, fmt.Errorf("failed to open %s database: %w", dbConfig.Type, err)
	}

	// Configure connection pool
	conn.SetMaxOpenConns(poolConfig.MaxOpenConns)
	conn.SetMaxIdleConns(poolConfig.MaxIdleConns)

	// Parse ConnMaxLifetime
	lifetime, err := time.ParseDuration(poolConfig.ConnMaxLifetime)
	if err != nil {
		return nil, fmt.Errorf("failed to parse connection max lifetime: %w", err)
	}
	conn.SetConnMaxLifetime(lifetime)

	// Verify connection
	if err = conn.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping %s database: %w", dbConfig.Type, err)
	}

	// Create sqlx wrapper
	sqlxDB := sqlx.NewDb(conn, driverName)

	config := DBConfig{
		ConnectionPool: poolConfig,
	}

	return &DBManager{
		db:     conn,
		sqlxDB: sqlxDB,
		config: config,
	}, nil
}

// GetDB returns the underlying *sql.DB connection
func (m *DBManager) GetDB() *sql.DB {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.db
}

// GetSQLXDB returns the *sqlx.DB connection
func (m *DBManager) GetSQLXDB() *sqlx.DB {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sqlxDB
}

// Close closes the database connection
func (m *DBManager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.db != nil {
		return m.db.Close()
	}
	return nil
}

// GetConnectionPool creates a new connection pool from the DBManager config
func (m *DBManager) GetConnectionPool() *ConnectionPool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Convert duration string to time.Duration
	lifetime, _ := time.ParseDuration(m.config.ConnectionPool.ConnMaxLifetime)

	connectionConfig := &ConnectionConfig{
		DefaultPath:     m.config.DefaultPath,
		MaxOpenConns:    m.config.ConnectionPool.MaxOpenConns,
		MaxIdleConns:    m.config.ConnectionPool.MaxIdleConns,
		ConnMaxLifetime: lifetime,
	}

	return NewConnectionPoolWithDatabases(connectionConfig, m.config.Databases)
}

// LoadDBConfig loads the database configuration from a YAML file
func LoadDBConfig(filePath string) (DBConfig, error) {
	var cfg DBConfig
	data, err := os.ReadFile(filePath)
	if err != nil {
		return cfg, fmt.Errorf("failed to read config file: %w", err)
	}

	err = yaml.Unmarshal(data, &cfg)
	if err != nil {
		return cfg, fmt.Errorf("failed to unmarshal config: %w", err)
	}
	return cfg, nil
}

// GetDatabaseConfig returns the configuration for a named database
func (config *DBConfig) GetDatabaseConfig(name string) (DatabaseConfig, bool) {
	if config.Databases == nil {
		return DatabaseConfig{}, false
	}
	dbConfig, exists := config.Databases[name]
	return dbConfig, exists
}

// AddDatabaseConfig adds or updates a database configuration
func (config *DBConfig) AddDatabaseConfig(name string, dbConfig DatabaseConfig) {
	if config.Databases == nil {
		config.Databases = make(map[string]DatabaseConfig)
	}
	config.Databases[name] = dbConfig
}

// GetAvailableDatabases returns a list of configured database names
func (config *DBConfig) GetAvailableDatabases() []string {
	if config.Databases == nil {
		return []string{}
	}

	var names []string
	for name := range config.Databases {
		names = append(names, name)
	}
	return names
}

// ParseConnectionURL parses a connection URL and returns a DatabaseConfig
func ParseConnectionURL(connectionURL string) (DatabaseConfig, error) {
	var config DatabaseConfig

	// Check if it's a MySQL connection
	if strings.HasPrefix(connectionURL, "mysql://") {
		config.Type = MySQL
		config.ConnectionURL = connectionURL
		return config, nil
	}

	// Check if it's a PostgreSQL connection
	if strings.HasPrefix(connectionURL, "postgresql://") || strings.HasPrefix(connectionURL, "postgres://") {
		config.Type = PostgreSQL
		config.ConnectionURL = connectionURL
		return config, nil
	}

	// Check if it's a SQLite connection
	if strings.HasPrefix(connectionURL, "sqlite://") || strings.HasPrefix(connectionURL, "file:") {
		config.Type = SQLite
		// Extract the file path from the URL
		if strings.HasPrefix(connectionURL, "sqlite://") {
			config.Path = strings.TrimPrefix(connectionURL, "sqlite://")
		} else {
			config.Path = strings.TrimPrefix(connectionURL, "file:")
		}
		return config, nil
	}

	return config, fmt.Errorf("unsupported connection URL format: %s", connectionURL)
}

// CreateSupabaseConfig creates a DatabaseConfig for Supabase
func CreateSupabaseConfig(host, password, database string) DatabaseConfig {
	return DatabaseConfig{
		Type:     PostgreSQL,
		Host:     host,
		Port:     5432,
		Username: "postgres",
		Password: password,
		Database: database,
		SSLMode:  "require",
	}
}

// CreatePlanetScaleConfig creates a DatabaseConfig for PlanetScale
func CreatePlanetScaleConfig(host, username, password, database string) DatabaseConfig {
	return DatabaseConfig{
		Type:     MySQL,
		Host:     host,
		Port:     3306,
		Username: username,
		Password: password,
		Database: database,
		UseSSL:   true,
	}
}

// CreateAWSRDSConfig creates a DatabaseConfig for AWS RDS
func CreateAWSRDSConfig(dbType DatabaseType, host, username, password, database, sslCAPath string) DatabaseConfig {
	config := DatabaseConfig{
		Type:     dbType,
		Host:     host,
		Username: username,
		Password: password,
		Database: database,
		UseSSL:   true,
		SSLCA:    sslCAPath,
	}

	if dbType == MySQL {
		config.Port = 3306
	} else if dbType == PostgreSQL {
		config.Port = 5432
		config.SSLMode = "verify-ca"
	}

	return config
}

// CreateGoogleCloudSQLConfig creates a DatabaseConfig for Google Cloud SQL
func CreateGoogleCloudSQLConfig(dbType DatabaseType, host, username, password, database, sslCAPath, sslCertPath, sslKeyPath string) DatabaseConfig {
	config := DatabaseConfig{
		Type:     dbType,
		Host:     host,
		Username: username,
		Password: password,
		Database: database,
		UseSSL:   true,
		SSLCA:    sslCAPath,
		SSLCert:  sslCertPath,
		SSLKey:   sslKeyPath,
	}

	if dbType == MySQL {
		config.Port = 3306
	} else if dbType == PostgreSQL {
		config.Port = 5432
		config.SSLMode = "verify-ca"
	}

	return config
}
