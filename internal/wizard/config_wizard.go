package wizard

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
	"gopkg.in/yaml.v3"
)

// ConfigurationWizard handles interactive database configuration
type ConfigurationWizard struct {
	scanner *bufio.Scanner
}

// ConfigurationResult holds the result of the configuration wizard
type ConfigurationResult struct {
	Provider   database.ProviderConfig `json:"provider"`
	ConfigPath string                  `json:"config_path"`
}

// NewConfigurationWizard creates a new configuration wizard
func NewConfigurationWizard() *ConfigurationWizard {
	return &ConfigurationWizard{
		scanner: bufio.NewScanner(os.Stdin),
	}
}

// RunInteractiveSetup runs the interactive setup process
func (w *ConfigurationWizard) RunInteractiveSetup() (*ConfigurationResult, error) {
	fmt.Println("This wizard will help you configure your database connection.")
	fmt.Println("We'll ask for the minimum information needed to get started.")
	fmt.Println()

	// Step 1: Check if user has a connection URL
	hasConnectionURL := w.askYesNo("Do you have a database connection URL? (y/n): ")
	
	var config database.ProviderConfig
	var err error
	
	if hasConnectionURL {
		config, err = w.setupFromConnectionURL()
	} else {
		config, err = w.setupFromIndividualParams()
	}
	
	if err != nil {
		return nil, fmt.Errorf("setup failed: %w", err)
	}

	// Step 3: Ask for optional name
	name := w.getUserInput("Enter a name for this database connection [default]: ")
	if strings.TrimSpace(name) == "" {
		name = "default"
	}
	config.Name = name

	// Step 4: Validate configuration
	if err := database.ValidateConfig(config); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	// Step 5: Save configuration
	configPath, err := w.saveConfiguration(config)
	if err != nil {
		return nil, fmt.Errorf("failed to save configuration: %w", err)
	}

	return &ConfigurationResult{
		Provider:   config,
		ConfigPath: configPath,
	}, nil
}

// setupFromConnectionURL sets up configuration from a connection URL
func (w *ConfigurationWizard) setupFromConnectionURL() (database.ProviderConfig, error) {
	fmt.Println()
	fmt.Println("📎 Connection URL Setup")
	fmt.Println("Examples:")
	fmt.Println("  • SQLite: sqlite:///path/to/database.db")
	fmt.Println("  • MySQL: mysql://user:pass@host:3306/database")  
	fmt.Println("  • PostgreSQL: postgresql://user:pass@host:5432/database")
	fmt.Println("  • Supabase: postgresql://postgres:pass@db.xxx.supabase.co:5432/postgres")
	fmt.Println("  • PlanetScale: mysql://user:pass@aws.connect.psdb.cloud/database")
	fmt.Println()

	for {
		connectionURL := w.getUserInput("Enter your connection URL: ")
		if connectionURL == "" {
			fmt.Println("❌ Connection URL cannot be empty.")
			continue
		}

		// Try to generate minimal config from URL
		config, err := database.GenerateMinimalConfig("temp", connectionURL)
		if err != nil {
			fmt.Printf("❌ Invalid connection URL: %v\n", err)
			fmt.Println("Please check your URL format and try again.")
			continue
		}

		// Display detected information
		fmt.Println()
		fmt.Println("✅ Connection URL recognized!")
		fmt.Printf("   Provider: %s\n", config.Provider)
		fmt.Printf("   Database Type: %s\n", config.DatabaseType)

		if w.askYesNo("Is this correct? (y/n): ") {
			return config, nil
		}
	}
}

// setupFromIndividualParams sets up configuration from individual parameters
func (w *ConfigurationWizard) setupFromIndividualParams() (database.ProviderConfig, error) {
	fmt.Println()
	fmt.Println("⚙️ Manual Configuration Setup")
	fmt.Println()

	// Step 1: Choose database type
	dbType := w.chooseDatabaseType()
	
	config := database.ProviderConfig{
		Provider:        database.ProviderLocal, // Default to local
		DatabaseType:    dbType,
		MaxOpenConns:    25,
		MaxIdleConns:    10,
		ConnMaxLifetime: 5 * time.Minute,
	}

	// Step 2: Configure based on database type
	switch dbType {
	case database.SQLite:
		return w.setupSQLite(config)
	case database.MySQL:
		return w.setupMySQL(config)
	case database.PostgreSQL:
		return w.setupPostgreSQL(config)
	default:
		return config, fmt.Errorf("unsupported database type: %s", dbType)
	}
}

// chooseDatabaseType lets user choose the database type
func (w *ConfigurationWizard) chooseDatabaseType() database.DatabaseType {
	fmt.Println("Select your database type:")
	fmt.Println("  1. SQLite (local file database)")
	fmt.Println("  2. MySQL (local or cloud)")
	fmt.Println("  3. PostgreSQL (local or cloud)")
	fmt.Println()

	for {
		choice := w.getUserInput("Enter your choice (1-3): ")
		switch choice {
		case "1":
			return database.SQLite
		case "2": 
			return database.MySQL
		case "3":
			return database.PostgreSQL
		default:
			fmt.Println("❌ Invalid choice. Please enter 1, 2, or 3.")
		}
	}
}

// setupSQLite configures SQLite database
func (w *ConfigurationWizard) setupSQLite(config database.ProviderConfig) (database.ProviderConfig, error) {
	fmt.Println()
	fmt.Println("💿 SQLite Configuration")
	fmt.Println()

	// Get database file path
	defaultPath := "./data/database.db"
	path := w.getUserInput(fmt.Sprintf("Enter path to SQLite database file [%s]: ", defaultPath))
	if strings.TrimSpace(path) == "" {
		path = defaultPath
	}

	// Ensure .db extension
	if !strings.HasSuffix(path, ".db") {
		path += ".db"
	}

	// Create directory if it doesn't exist
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return config, fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	config.Path = path
	config.SSL = false // SQLite doesn't use SSL

	return config, nil
}

// setupMySQL configures MySQL database
func (w *ConfigurationWizard) setupMySQL(config database.ProviderConfig) (database.ProviderConfig, error) {
	fmt.Println()
	fmt.Println("🐬 MySQL Configuration")
	fmt.Println()

	// Check if it's a cloud provider
	isCloud := w.askYesNo("Is this a cloud-hosted MySQL database? (y/n): ")
	
	config.Host = w.getUserInput("Enter MySQL host [localhost]: ")
	if config.Host == "" {
		config.Host = "localhost"
	}

	// Try to detect cloud provider from host
	if isCloud {
		if strings.Contains(config.Host, "psdb.cloud") || strings.Contains(config.Host, "planetscale") {
			config.Provider = database.ProviderPlanetScale
			fmt.Println("🚀 PlanetScale detected!")
		} else if strings.Contains(config.Host, "amazonaws.com") {
			config.Provider = database.ProviderAWSRDS
			fmt.Println("☁️  AWS RDS detected!")
		} else if strings.Contains(config.Host, "googleapis.com") {
			config.Provider = database.ProviderGoogleCloud
			fmt.Println("🌩️  Google Cloud SQL detected!")
		}
	}

	// Port
	portStr := w.getUserInput("Enter MySQL port [3306]: ")
	if portStr == "" {
		config.Port = 3306
	} else {
		port, err := strconv.Atoi(portStr)
		if err != nil {
			return config, fmt.Errorf("invalid port number: %s", portStr)
		}
		config.Port = port
	}

	// Credentials
	config.Username = w.getUserInput("Enter MySQL username: ")
	config.Password = w.getUserInput("Enter MySQL password: ")
	config.Database = w.getUserInput("Enter database name: ")

	// SSL for cloud providers
	if isCloud {
		config.SSL = true
		fmt.Println("🔒 SSL enabled for cloud connection")
	} else {
		config.SSL = w.askYesNo("Use SSL/TLS encryption? (y/n): ")
	}

	return config, nil
}

// setupPostgreSQL configures PostgreSQL database
func (w *ConfigurationWizard) setupPostgreSQL(config database.ProviderConfig) (database.ProviderConfig, error) {
	fmt.Println()
	fmt.Println("🐘 PostgreSQL Configuration")
	fmt.Println()

	// Check if it's a cloud provider
	isCloud := w.askYesNo("Is this a cloud-hosted PostgreSQL database? (y/n): ")

	config.Host = w.getUserInput("Enter PostgreSQL host [localhost]: ")
	if config.Host == "" {
		config.Host = "localhost"
	}

	// Try to detect cloud provider from host
	if isCloud {
		if strings.Contains(config.Host, "supabase.co") || strings.Contains(config.Host, "supabase.com") {
			config.Provider = database.ProviderSupabase
			fmt.Println("⚡ Supabase detected!")
		} else if strings.Contains(config.Host, "amazonaws.com") {
			config.Provider = database.ProviderAWSRDS
			fmt.Println("☁️  AWS RDS detected!")
		} else if strings.Contains(config.Host, "googleapis.com") {
			config.Provider = database.ProviderGoogleCloud
			fmt.Println("🌩️  Google Cloud SQL detected!")
		}
	}

	// Port
	portStr := w.getUserInput("Enter PostgreSQL port [5432]: ")
	if portStr == "" {
		config.Port = 5432
	} else {
		port, err := strconv.Atoi(portStr)
		if err != nil {
			return config, fmt.Errorf("invalid port number: %s", portStr)
		}
		config.Port = port
	}

	// Credentials
	config.Username = w.getUserInput("Enter PostgreSQL username: ")
	config.Password = w.getUserInput("Enter PostgreSQL password: ")
	config.Database = w.getUserInput("Enter database name: ")

	// SSL mode
	if isCloud {
		config.SSL = true
		config.SSLMode = "require"
		fmt.Println("🔒 SSL enabled with 'require' mode for cloud connection")
	} else {
		if w.askYesNo("Use SSL/TLS encryption? (y/n): ") {
			config.SSL = true
			fmt.Println("Select SSL mode:")
			fmt.Println("  1. disable")
			fmt.Println("  2. require") 
			fmt.Println("  3. verify-ca")
			fmt.Println("  4. verify-full")
			
			for {
				choice := w.getUserInput("Enter choice (1-4) [2]: ")
				switch choice {
				case "", "2":
					config.SSLMode = "require"
				case "1":
					config.SSLMode = "disable"
					config.SSL = false
				case "3":
					config.SSLMode = "verify-ca"
				case "4":
					config.SSLMode = "verify-full"
				default:
					fmt.Println("❌ Invalid choice. Please enter 1-4.")
					continue
				}
				break
			}
		} else {
			config.SSL = false
			config.SSLMode = "disable"
		}
	}

	return config, nil
}

// saveConfiguration saves the configuration to a YAML file
func (w *ConfigurationWizard) saveConfiguration(config database.ProviderConfig) (string, error) {
	// Create config directory if it doesn't exist
	configDir := "./config"
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create config directory: %w", err)
	}

	// Prepare configuration for saving
	fullConfig := struct {
		Service struct {
			Name    string `yaml:"name"`
			Version string `yaml:"version"`
			Env     string `yaml:"env"`
		} `yaml:"service"`
		Databases struct {
			DefaultPath    string                               `yaml:"default_path"`
			ConnectionPool database.PoolConfig                  `yaml:"connection_pool"`
			Providers      []database.ProviderConfig            `yaml:"providers"`
		} `yaml:"databases"`
	}{}

	// Set service defaults
	fullConfig.Service.Name = "mcpdb"
	fullConfig.Service.Version = "1.0.0"
	fullConfig.Service.Env = "dev"

	// Set database configuration
	fullConfig.Databases.DefaultPath = "./data"
	fullConfig.Databases.ConnectionPool = database.PoolConfig{
		MaxOpenConns:    25,
		MaxIdleConns:    10,
		ConnMaxLifetime: "5m",
	}
	fullConfig.Databases.Providers = []database.ProviderConfig{config}

	// Save to file
	configPath := filepath.Join(configDir, "mcpdb.yaml")
	data, err := yaml.Marshal(fullConfig)
	if err != nil {
		return "", fmt.Errorf("failed to marshal configuration: %w", err)
	}

	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write configuration file: %w", err)
	}

	return configPath, nil
}

// TestConnection tests the database connection
func TestConnection(config database.ProviderConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	factory := database.NewProviderFactory()
	provider, err := factory.CreateProvider(config)
	if err != nil {
		return fmt.Errorf("failed to create provider: %w", err)
	}

	if err := provider.Connect(ctx); err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}
	defer provider.Disconnect(ctx)

	if err := provider.Ping(ctx); err != nil {
		return fmt.Errorf("ping failed: %w", err)
	}

	return nil
}

// Helper methods

func (w *ConfigurationWizard) getUserInput(prompt string) string {
	fmt.Print(prompt)
	w.scanner.Scan()
	return strings.TrimSpace(w.scanner.Text())
}

func (w *ConfigurationWizard) askYesNo(prompt string) bool {
	for {
		response := strings.ToLower(w.getUserInput(prompt))
		switch response {
		case "y", "yes", "true", "1":
			return true
		case "n", "no", "false", "0":
			return false
		default:
			fmt.Println("Please enter 'y' or 'n'")
		}
	}
}

// QuickSetup provides a very quick setup for common scenarios
func QuickSetup() (*ConfigurationResult, error) {
	fmt.Println("🚀 Quick Setup - Choose a common configuration:")
	fmt.Println("  1. Local SQLite database (simplest)")
	fmt.Println("  2. Enter connection URL")
	fmt.Println("  3. Custom setup")
	fmt.Println()

	wizard := NewConfigurationWizard()
	
	choice := wizard.getUserInput("Enter your choice (1-3): ")
	
	switch choice {
	case "1":
		// Quick SQLite setup
		config := database.ProviderConfig{
			Name:            "default",
			Provider:        database.ProviderLocal,
			DatabaseType:    database.SQLite,
			Path:            "./data/database.db",
			MaxOpenConns:    25,
			MaxIdleConns:    10,
			ConnMaxLifetime: 5 * time.Minute,
		}
		
		// Create directory
		if err := os.MkdirAll("./data", 0755); err != nil {
			return nil, fmt.Errorf("failed to create data directory: %w", err)
		}
		
		configPath, err := wizard.saveConfiguration(config)
		if err != nil {
			return nil, err
		}
		
		return &ConfigurationResult{
			Provider:   config,
			ConfigPath: configPath,
		}, nil
		
	case "2":
		// Connection URL setup
		config, err := wizard.setupFromConnectionURL()
		if err != nil {
			return nil, err
		}
		config.Name = "default"
		
		configPath, err := wizard.saveConfiguration(config)
		if err != nil {
			return nil, err
		}
		
		return &ConfigurationResult{
			Provider:   config,
			ConfigPath: configPath,
		}, nil
		
	case "3":
		// Full interactive setup
		return wizard.RunInteractiveSetup()
		
	default:
		return nil, fmt.Errorf("invalid choice: %s", choice)
	}
}

// DetectExistingDatabases scans for existing database files and configurations
func DetectExistingDatabases() []database.ProviderConfig {
	var configs []database.ProviderConfig
	
	// Look for SQLite files in common locations
	commonPaths := []string{
		"./data",
		"./db", 
		"./database",
		"./databases",
		".",
	}
	
	for _, path := range commonPaths {
		if entries, err := os.ReadDir(path); err == nil {
			for _, entry := range entries {
				if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".db") {
					fullPath := filepath.Join(path, entry.Name())
					config := database.ProviderConfig{
						Name:         strings.TrimSuffix(entry.Name(), ".db"),
						Provider:     database.ProviderLocal,
						DatabaseType: database.SQLite,
						Path:         fullPath,
					}
					configs = append(configs, config)
				}
			}
		}
	}
	
	return configs
}

// IsValidConnectionURL checks if a string looks like a valid connection URL
func IsValidConnectionURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	
	validSchemes := []string{"sqlite", "sqlite3", "mysql", "postgres", "postgresql", "mongodb", "bigquery"}
	for _, scheme := range validSchemes {
		if u.Scheme == scheme {
			return true
		}
	}
	
	return false
}