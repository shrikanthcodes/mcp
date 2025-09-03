package config

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
	"github.com/mcpdb/mcpdb/internal/federation"
	"github.com/mcpdb/mcpdb/internal/llm"
	"github.com/mcpdb/mcpdb/internal/monitoring"
	"github.com/mcpdb/mcpdb/internal/rag"
	"github.com/mcpdb/mcpdb/secrets"
	"github.com/mcpdb/mcpdb/internal/security"

	"gopkg.in/yaml.v3"
)

// Config holds the complete application configuration
type Config struct {
	Service       ServiceConfig               `yaml:"service"`
	Databases     database.DBConfig           `yaml:"databases"`
	Gemini        llm.GeminiConfig            `yaml:"gemini"`
	OpenAI        llm.OpenAIConfig            `yaml:"openai"`
	Logging       monitoring.Config           `yaml:"logging"`
	Metrics       monitoring.MetricsConfig    `yaml:"metrics"`
	Server        ServerConfig                `yaml:"server,omitempty"`
	Security      security.SecurityConfig     `yaml:"security,omitempty"`
	Visualization VizConfig                   `yaml:"visualization,omitempty"`
	Federation    federation.FederationConfig `yaml:"federation,omitempty"`
	RAG           rag.RAGConfig               `yaml:"rag,omitempty"`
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

// VizConfig holds visualization service configuration
type VizConfig struct {
	Enabled           bool          `yaml:"enabled"`
	DefaultChartType  string        `yaml:"default_chart_type"`   // bar, line, pie, scatter, table
	MaxDataPoints     int           `yaml:"max_data_points"`      // Maximum data points to visualize
	EnableImageExport bool          `yaml:"enable_image_export"`  // Enable PNG/SVG export
	ImageWidth        int           `yaml:"image_width"`          // Default image width
	ImageHeight       int           `yaml:"image_height"`         // Default image height
	CacheEnabled      bool          `yaml:"cache_enabled"`        // Cache visualization results
	CacheTTL          time.Duration `yaml:"cache_ttl"`            // Cache expiration time
	CustomCSS         string        `yaml:"custom_css,omitempty"` // Custom CSS for web rendering
	Theme             string        `yaml:"theme"`                // light, dark, auto
	AnimationEnabled  bool          `yaml:"animation_enabled"`    // Enable chart animations
	ResponsiveDesign  bool          `yaml:"responsive_design"`    // Make charts responsive
}

// FederationConfig holds federation service configuration
type FederationConfig struct {
	Enabled                 bool          `yaml:"enabled"`
	MaxConcurrentQueries    int           `yaml:"max_concurrent_queries"`
	QueryTimeout            time.Duration `yaml:"query_timeout"`
	EnableCaching           bool          `yaml:"enable_caching"`
	CacheTTL                time.Duration `yaml:"cache_ttl"`
	SchemaSyncInterval      time.Duration `yaml:"schema_sync_interval"`
	MaxFederatedResults     int           `yaml:"max_federated_results"`
	DefaultJoinStrategy     string        `yaml:"default_join_strategy"` // inner, left, union
	EnableQueryOptimization bool          `yaml:"enable_query_optimization"`
	EnableParallelExecution bool          `yaml:"enable_parallel_execution"`
	ResultMergeTimeout      time.Duration `yaml:"result_merge_timeout"`
	QueryPlanCacheSize      int           `yaml:"query_plan_cache_size"`
	EnableFederationMetrics bool          `yaml:"enable_federation_metrics"`
}

// RAGConfig holds RAG/Copilot service configuration
type RAGConfig struct {
	Enabled                        bool          `yaml:"enabled"`
	EmbeddingModel                 string        `yaml:"embedding_model"`
	EmbeddingDimensions            int           `yaml:"embedding_dimensions"`
	MaxContextLength               int           `yaml:"max_context_length"`
	SimilarityThreshold            float64       `yaml:"similarity_threshold"`
	MaxRetrievedDocs               int           `yaml:"max_retrieved_docs"`
	ConversationTTL                time.Duration `yaml:"conversation_ttl"`
	EnableCaching                  bool          `yaml:"enable_caching"`
	CacheTTL                       time.Duration `yaml:"cache_ttl"`
	EnableAutoIndexing             bool          `yaml:"enable_auto_indexing"`
	IndexBatchSize                 int           `yaml:"index_batch_size"`
	ReindexInterval                time.Duration `yaml:"reindex_interval"`
	EnableConversationalMemory     bool          `yaml:"enable_conversational_memory"`
	MaxConversationLength          int           `yaml:"max_conversation_length"`
	SuggestedQueriesLimit          int           `yaml:"suggested_queries_limit"`
	EnableVisualizationSuggestions bool          `yaml:"enable_visualization_suggestions"`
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

	// Load OpenAI API key from Secret Manager if not already set
	if config.OpenAI.APIKey == "" || strings.HasPrefix(config.OpenAI.APIKey, "sk-svcacct-") || config.OpenAI.APIKey == "YOUR_OPENAI_API_KEY" {
		if secretManager.IsAvailable() {
			apiKey, err := secretManager.GetOpenAIAPIKey()
			if err != nil {
				return fmt.Errorf("failed to get OpenAI API key from secret manager: %w", err)
			}
			config.OpenAI.APIKey = apiKey
		} else {
			// Fallback to environment variable
			if envKey := os.Getenv("OPENAI_API_KEY"); envKey != "" {
				config.OpenAI.APIKey = envKey
			}
		}
	}

	return nil
}

// setDefaults sets default values for configuration
func setDefaults(config *Config) {
	// Service defaults
	if config.Service.Name == "" {
		config.Service.Name = "mcp-service"
	}

	if config.Service.Version == "" {
		config.Service.Version = "1.0.0"
	}

	if config.Service.Env == "" {
		config.Service.Env = "dev"
	}

	// Database defaults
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

	// Gemini defaults
	if config.Gemini.Model == "" {
		config.Gemini.Model = "gemini-2.5-flash"
	}

	if config.Gemini.Timeout == "" {
		config.Gemini.Timeout = "30s"
	}

	// Logging defaults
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

	// Metrics defaults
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

	// Server defaults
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

	// Security defaults
	setSecurityDefaults(&config.Security)

	// Visualization defaults
	setVisualizationDefaults(&config.Visualization)

	// Federation defaults
	setFederationDefaults(&config.Federation)

	// RAG defaults
	setRAGDefaults(&config.RAG)
}

// setSecurityDefaults sets default values for security configuration
func setSecurityDefaults(config *security.SecurityConfig) {
	if config.EventRetentionPeriod == 0 {
		config.EventRetentionPeriod = 90 * 24 * time.Hour
	}
	if config.AlertRetentionPeriod == 0 {
		config.AlertRetentionPeriod = 30 * 24 * time.Hour
	}
	if !config.EnableRealTimeAlerts {
		config.EnableRealTimeAlerts = true
	}
	if !config.EnableAnomalyDetection {
		config.EnableAnomalyDetection = true
	}
	if config.AnomalyThreshold == 0 {
		config.AnomalyThreshold = 0.7
	}
	if !config.EnableComplianceReports {
		config.EnableComplianceReports = true
	}
	if len(config.ComplianceFrameworks) == 0 {
		config.ComplianceFrameworks = []security.ComplianceFramework{security.ComplianceSOC2}
	}
	if !config.EnableIPBlacklisting {
		config.EnableIPBlacklisting = true
	}
	if config.MaxFailedLoginAttempts == 0 {
		config.MaxFailedLoginAttempts = 5
	}
	if config.LockoutDuration == 0 {
		config.LockoutDuration = 15 * time.Minute
	}
	if !config.EnableRateLimiting {
		config.EnableRateLimiting = true
	}
	if config.RateLimitRequests == 0 {
		config.RateLimitRequests = 100
	}
	if config.RateLimitWindow == 0 {
		config.RateLimitWindow = time.Minute
	}
}

// setVisualizationDefaults sets default values for visualization configuration
func setVisualizationDefaults(config *VizConfig) {
	if !config.Enabled {
		config.Enabled = true
	}
	if config.DefaultChartType == "" {
		config.DefaultChartType = "bar"
	}
	if config.MaxDataPoints == 0 {
		config.MaxDataPoints = 1000
	}
	if !config.EnableImageExport {
		config.EnableImageExport = true
	}
	if config.ImageWidth == 0 {
		config.ImageWidth = 800
	}
	if config.ImageHeight == 0 {
		config.ImageHeight = 600
	}
	if !config.CacheEnabled {
		config.CacheEnabled = true
	}
	if config.CacheTTL == 0 {
		config.CacheTTL = 1 * time.Hour
	}
	if config.Theme == "" {
		config.Theme = "auto"
	}
	if !config.AnimationEnabled {
		config.AnimationEnabled = true
	}
	if !config.ResponsiveDesign {
		config.ResponsiveDesign = true
	}
}

// setFederationDefaults sets default values for federation configuration
func setFederationDefaults(config *federation.FederationConfig) {
	// Note: FederationConfig only has these fields: MaxConcurrentQueries, QueryTimeout, EnableCaching, CacheTTL, SchemaSyncInterval
	if config.MaxConcurrentQueries == 0 {
		config.MaxConcurrentQueries = 10
	}
	if config.QueryTimeout == 0 {
		config.QueryTimeout = 30 * time.Second
	}
	if !config.EnableCaching {
		config.EnableCaching = true
	}
	if config.CacheTTL == 0 {
		config.CacheTTL = 5 * time.Minute
	}
	if config.SchemaSyncInterval == 0 {
		config.SchemaSyncInterval = 10 * time.Minute
	}
}

// setRAGDefaults sets default values for RAG configuration
func setRAGDefaults(config *rag.RAGConfig) {
	// Note: RAGConfig only has these fields: EmbeddingModel, EmbeddingDimensions, MaxContextLength, SimilarityThreshold, MaxRetrievedDocs, ConversationTTL, EnableCaching, CacheTTL
	if config.EmbeddingModel == "" {
		config.EmbeddingModel = "embedding-001"
	}
	if config.EmbeddingDimensions == 0 {
		config.EmbeddingDimensions = 768
	}
	if config.MaxContextLength == 0 {
		config.MaxContextLength = 4000
	}
	if config.SimilarityThreshold == 0 {
		config.SimilarityThreshold = 0.1
	}
	if config.MaxRetrievedDocs == 0 {
		config.MaxRetrievedDocs = 5
	}
	if config.ConversationTTL == 0 {
		config.ConversationTTL = 24 * time.Hour
	}
	if !config.EnableCaching {
		config.EnableCaching = true
	}
	if config.CacheTTL == 0 {
		config.CacheTTL = 1 * time.Hour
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

	// Validate security config
	if err := validateSecurityConfig(&config.Security); err != nil {
		return fmt.Errorf("invalid security config: %w", err)
	}

	// Validate visualization config
	if err := validateVisualizationConfig(&config.Visualization); err != nil {
		return fmt.Errorf("invalid visualization config: %w", err)
	}

	// Validate federation config
	if err := validateFederationConfig(&config.Federation); err != nil {
		return fmt.Errorf("invalid federation config: %w", err)
	}

	// Validate RAG config
	if err := validateRAGConfig(&config.RAG); err != nil {
		return fmt.Errorf("invalid RAG config: %w", err)
	}

	return nil
}

// validateSecurityConfig validates security configuration
func validateSecurityConfig(config *security.SecurityConfig) error {
	if config.EventRetentionPeriod < time.Hour {
		return fmt.Errorf("event retention period must be at least 1 hour")
	}
	if config.AlertRetentionPeriod < time.Hour {
		return fmt.Errorf("alert retention period must be at least 1 hour")
	}
	if config.MaxFailedLoginAttempts < 1 {
		return fmt.Errorf("max failed login attempts must be at least 1")
	}
	if config.LockoutDuration < time.Minute {
		return fmt.Errorf("lockout duration must be at least 1 minute")
	}
	if config.RateLimitRequests < 1 {
		return fmt.Errorf("rate limit requests must be at least 1")
	}
	if config.RateLimitWindow < time.Second {
		return fmt.Errorf("rate limit window must be at least 1 second")
	}
	return nil
}

// validateVisualizationConfig validates visualization configuration
func validateVisualizationConfig(config *VizConfig) error {
	validChartTypes := []string{"bar", "line", "pie", "scatter", "table"}
	validChartType := false
	for _, chartType := range validChartTypes {
		if config.DefaultChartType == chartType {
			validChartType = true
			break
		}
	}
	if !validChartType {
		return fmt.Errorf("invalid default chart type: %s", config.DefaultChartType)
	}

	if config.MaxDataPoints < 1 {
		return fmt.Errorf("max data points must be at least 1")
	}
	if config.ImageWidth < 100 {
		return fmt.Errorf("image width must be at least 100")
	}
	if config.ImageHeight < 100 {
		return fmt.Errorf("image height must be at least 100")
	}
	if config.CacheTTL < time.Minute {
		return fmt.Errorf("cache TTL must be at least 1 minute")
	}

	validThemes := []string{"light", "dark", "auto"}
	validTheme := false
	for _, theme := range validThemes {
		if config.Theme == theme {
			validTheme = true
			break
		}
	}
	if !validTheme {
		return fmt.Errorf("invalid theme: %s", config.Theme)
	}

	return nil
}

// validateFederationConfig validates federation configuration
func validateFederationConfig(config *federation.FederationConfig) error {
	if config.MaxConcurrentQueries < 1 {
		return fmt.Errorf("max concurrent queries must be at least 1")
	}
	if config.QueryTimeout < time.Second {
		return fmt.Errorf("query timeout must be at least 1 second")
	}
	if config.CacheTTL < time.Minute {
		return fmt.Errorf("cache TTL must be at least 1 minute")
	}
	if config.SchemaSyncInterval < time.Minute {
		return fmt.Errorf("schema sync interval must be at least 1 minute")
	}

	return nil
}

// validateRAGConfig validates RAG configuration
func validateRAGConfig(config *rag.RAGConfig) error {
	if config.EmbeddingDimensions < 100 {
		return fmt.Errorf("embedding dimensions must be at least 100")
	}
	if config.MaxContextLength < 100 {
		return fmt.Errorf("max context length must be at least 100")
	}
	if config.SimilarityThreshold < 0 || config.SimilarityThreshold > 1 {
		return fmt.Errorf("similarity threshold must be between 0 and 1")
	}
	if config.MaxRetrievedDocs < 1 {
		return fmt.Errorf("max retrieved docs must be at least 1")
	}
	if config.ConversationTTL < time.Hour {
		return fmt.Errorf("conversation TTL must be at least 1 hour")
	}
	if config.CacheTTL < time.Minute {
		return fmt.Errorf("cache TTL must be at least 1 minute")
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
