package config

import (
	"context"
	"fmt"
	"os"

	"github.com/mcpdb/mcpdb/database"
	"github.com/mcpdb/mcpdb/llm"
	"github.com/mcpdb/mcpdb/monitoring"
	"github.com/mcpdb/mcpdb/secrets"
	"gopkg.in/yaml.v3"
)

// Config holds the complete application configuration
type Config struct {
	Service   ServiceConfig            `yaml:"service"`
	Databases database.DBConfig        `yaml:"databases"`
	Gemini    llm.GeminiConfig         `yaml:"gemini"`
	Logging   monitoring.Config        `yaml:"logging"`
	Metrics   monitoring.MetricsConfig `yaml:"metrics"`
	Server    ServerConfig             `yaml:"server,omitempty"`
}

// ServiceConfig holds service-level configuration
type ServiceConfig struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
	Env     string `yaml:"env"` // dev, staging, prod
}

// ServerConfig holds HTTP server configuration
type ServerConfig struct {
	Port         int    `yaml:"port"`
	ReadTimeout  string `yaml:"read_timeout"`
	WriteTimeout string `yaml:"write_timeout"`
	IdleTimeout  string `yaml:"idle_timeout"`
}

// LoadConfig loads configuration from a YAML file
func LoadConfig(filePath string) (*Config, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	err = yaml.Unmarshal(data, &config)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Set defaults
	setDefaults(&config)

	// Load secrets from Google Secret Manager if available
	if err := loadSecrets(&config); err != nil {
		return nil, fmt.Errorf("failed to load secrets: %w", err)
	}

	// Validate configuration
	if err := validateConfig(&config); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &config, nil
}

// loadSecrets loads sensitive configuration from Google Secret Manager
func loadSecrets(config *Config) error {
	ctx := context.Background()
	secretManager, err := secrets.NewSecretManager(ctx)
	if err != nil {
		return fmt.Errorf("failed to initialize secret manager: %w", err)
	}
	defer secretManager.Close()

	// Load Gemini API key from Secret Manager if not already set
	if config.Gemini.APIKey == "" || config.Gemini.APIKey == "YOUR_GEMINI_API_KEY" || config.Gemini.APIKey == "AIzaSyC1F6JC5GSwDe732P16pNNIUsKj6u1BLWo" {
		if secretManager.IsAvailable() {
			apiKey, err := secretManager.GetGeminiAPIKey()
			if err != nil {
				return fmt.Errorf("failed to get Gemini API key from secret manager: %w", err)
			}
			config.Gemini.APIKey = apiKey
		} else {
			// Fallback to environment variable
			if envKey := os.Getenv("GEMINI_API_KEY"); envKey != "" {
				config.Gemini.APIKey = envKey
			}
		}
	}

	return nil
}

// setDefaults sets default values for configuration
func setDefaults(config *Config) {
	if config.Service.Name == "" {
		config.Service.Name = "mcp-service"
	}

	if config.Service.Version == "" {
		config.Service.Version = "1.0.0"
	}

	if config.Service.Env == "" {
		config.Service.Env = "dev"
	}

	if config.Databases.DefaultPath == "" {
		config.Databases.DefaultPath = "/data"
	}

	if config.Databases.ConnectionPool.MaxOpenConns == 0 {
		config.Databases.ConnectionPool.MaxOpenConns = 25
	}

	if config.Databases.ConnectionPool.MaxIdleConns == 0 {
		config.Databases.ConnectionPool.MaxIdleConns = 10
	}

	if config.Databases.ConnectionPool.ConnMaxLifetime == "" {
		config.Databases.ConnectionPool.ConnMaxLifetime = "5m"
	}

	if config.Gemini.Model == "" {
		config.Gemini.Model = "gemini-2.5-flash"
	}

	if config.Gemini.Timeout == "" {
		config.Gemini.Timeout = "30s"
	}

	if config.Logging.Level == "" {
		config.Logging.Level = monitoring.LogLevelInfo
	}

	if config.Logging.Format == "" {
		config.Logging.Format = "text"
	}

	if config.Logging.Service == "" {
		config.Logging.Service = config.Service.Name
	}

	if config.Logging.Version == "" {
		config.Logging.Version = config.Service.Version
	}

	if config.Metrics.Port == 0 {
		config.Metrics.Port = 9090
	}

	if config.Metrics.Path == "" {
		config.Metrics.Path = "/metrics"
	}

	if config.Metrics.ServiceName == "" {
		config.Metrics.ServiceName = config.Service.Name
	}

	if config.Metrics.Version == "" {
		config.Metrics.Version = config.Service.Version
	}

	if config.Server.Port == 0 {
		config.Server.Port = 8080
	}

	if config.Server.ReadTimeout == "" {
		config.Server.ReadTimeout = "15s"
	}

	if config.Server.WriteTimeout == "" {
		config.Server.WriteTimeout = "15s"
	}

	if config.Server.IdleTimeout == "" {
		config.Server.IdleTimeout = "60s"
	}
}

// validateConfig validates the configuration
func validateConfig(config *Config) error {
	// Validate service config
	if config.Service.Name == "" {
		return fmt.Errorf("service.name is required")
	}

	// Validate database config
	if config.Databases.DefaultPath == "" {
		return fmt.Errorf("databases.default_path is required")
	}

	// Validate Gemini config if API key is provided
	if config.Gemini.APIKey != "" && config.Gemini.APIKey != "YOUR_GEMINI_API_KEY" {
		if config.Gemini.Model == "" {
			return fmt.Errorf("gemini.model is required when API key is provided")
		}
	}

	// Validate logging config
	validLogLevels := []monitoring.LogLevel{
		monitoring.LogLevelDebug,
		monitoring.LogLevelInfo,
		monitoring.LogLevelWarn,
		monitoring.LogLevelError,
	}

	validLevel := false
	for _, level := range validLogLevels {
		if config.Logging.Level == level {
			validLevel = true
			break
		}
	}

	if !validLevel {
		return fmt.Errorf("invalid logging level: %s", config.Logging.Level)
	}

	// Validate metrics config
	if config.Metrics.Port < 1 || config.Metrics.Port > 65535 {
		return fmt.Errorf("invalid metrics port: %d", config.Metrics.Port)
	}

	// Validate server config
	if config.Server.Port < 1 || config.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", config.Server.Port)
	}

	return nil
}

// IsProduction returns true if the service is running in production
func (c *Config) IsProduction() bool {
	return c.Service.Env == "prod" || c.Service.Env == "production"
}

// IsDevelopment returns true if the service is running in development
func (c *Config) IsDevelopment() bool {
	return c.Service.Env == "dev" || c.Service.Env == "development"
}

// GetServiceName returns the service name
func (c *Config) GetServiceName() string {
	return c.Service.Name
}

// GetServiceVersion returns the service version
func (c *Config) GetServiceVersion() string {
	return c.Service.Version
}
