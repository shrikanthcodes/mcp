package database

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// DatabaseManager manages multiple database providers
type DatabaseManager struct {
	providers    map[string]DatabaseProvider
	factory      *ProviderFactory
	queryService *QueryService
	mu           sync.RWMutex
	ctx          context.Context
	cancel       context.CancelFunc
}

// DatabaseManagerConfig holds configuration for the database manager
type DatabaseManagerConfig struct {
	Providers []ProviderConfig `yaml:"providers"`
	Defaults  ManagerDefaults  `yaml:"defaults,omitempty"`
}

// ManagerDefaults holds default settings for the manager
type ManagerDefaults struct {
	ConnectionTimeout time.Duration `yaml:"connection_timeout"`
	QueryTimeout      time.Duration `yaml:"query_timeout"`
	MaxRetries        int           `yaml:"max_retries"`
	RetryDelay        time.Duration `yaml:"retry_delay"`
}

// NewDatabaseManager creates a new database manager
func NewDatabaseManager() *DatabaseManager {
	ctx, cancel := context.WithCancel(context.Background())
	
	dm := &DatabaseManager{
		providers: make(map[string]DatabaseProvider),
		factory:   NewProviderFactory(),
		ctx:       ctx,
		cancel:    cancel,
	}
	
	// Initialize query service
	dm.queryService = NewQueryService(dm)
	
	return dm
}

// LoadConfig loads providers from configuration
func (dm *DatabaseManager) LoadConfig(config DatabaseManagerConfig) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	for _, providerConfig := range config.Providers {
		if err := ValidateConfig(providerConfig); err != nil {
			return fmt.Errorf("invalid config for provider %s: %w", providerConfig.Name, err)
		}

		provider, err := dm.factory.CreateProvider(providerConfig)
		if err != nil {
			return fmt.Errorf("failed to create provider %s: %w", providerConfig.Name, err)
		}

		dm.providers[providerConfig.Name] = provider
		dm.factory.RegisterProvider(providerConfig.Name, provider)
	}

	return nil
}

// AddProvider adds a single provider
func (dm *DatabaseManager) AddProvider(name string, config ProviderConfig) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if err := ValidateConfig(config); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	provider, err := dm.factory.CreateProvider(config)
	if err != nil {
		return fmt.Errorf("failed to create provider: %w", err)
	}

	dm.providers[name] = provider
	dm.factory.RegisterProvider(name, provider)

	return nil
}

// GetProvider returns a provider by name
func (dm *DatabaseManager) GetProvider(name string) (DatabaseProvider, error) {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	provider, exists := dm.providers[name]
	if !exists {
		return nil, fmt.Errorf("provider not found: %s", name)
	}

	return provider, nil
}

// ListProviders returns all provider names
func (dm *DatabaseManager) ListProviders() []string {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	names := make([]string, 0, len(dm.providers))
	for name := range dm.providers {
		names = append(names, name)
	}

	return names
}

// ConnectAll connects to all registered providers
func (dm *DatabaseManager) ConnectAll(ctx context.Context) error {
	dm.mu.RLock()
	providers := make(map[string]DatabaseProvider)
	for k, v := range dm.providers {
		providers[k] = v
	}
	dm.mu.RUnlock()

	var wg sync.WaitGroup
	errors := make(chan error, len(providers))
	
	for name, provider := range providers {
		wg.Add(1)
		go func(name string, provider DatabaseProvider) {
			defer wg.Done()
			
			if err := provider.Connect(ctx); err != nil {
				errors <- fmt.Errorf("failed to connect to provider %s: %w", name, err)
			}
		}(name, provider)
	}

	wg.Wait()
	close(errors)

	// Collect any errors
	var allErrors []error
	for err := range errors {
		allErrors = append(allErrors, err)
	}

	if len(allErrors) > 0 {
		return fmt.Errorf("connection errors: %v", allErrors)
	}

	return nil
}

// ConnectProvider connects to a specific provider
func (dm *DatabaseManager) ConnectProvider(ctx context.Context, name string) error {
	provider, err := dm.GetProvider(name)
	if err != nil {
		return err
	}

	return provider.Connect(ctx)
}

// DisconnectAll disconnects from all providers
func (dm *DatabaseManager) DisconnectAll() error {
	dm.mu.RLock()
	providers := make(map[string]DatabaseProvider)
	for k, v := range dm.providers {
		providers[k] = v
	}
	dm.mu.RUnlock()

	var errors []error
	for name, provider := range providers {
		if err := provider.Disconnect(dm.ctx); err != nil {
			errors = append(errors, fmt.Errorf("failed to disconnect from provider %s: %w", name, err))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("disconnect errors: %v", errors)
	}

	return nil
}

// PingAll pings all providers to check connectivity
func (dm *DatabaseManager) PingAll(ctx context.Context) map[string]error {
	dm.mu.RLock()
	providers := make(map[string]DatabaseProvider)
	for k, v := range dm.providers {
		providers[k] = v
	}
	dm.mu.RUnlock()

	results := make(map[string]error)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for name, provider := range providers {
		wg.Add(1)
		go func(name string, provider DatabaseProvider) {
			defer wg.Done()
			
			err := provider.Ping(ctx)
			mu.Lock()
			results[name] = err
			mu.Unlock()
		}(name, provider)
	}

	wg.Wait()
	return results
}

// ExecuteQuery executes a query on a specific provider
func (dm *DatabaseManager) ExecuteQuery(ctx context.Context, providerName, query string) (*QueryResult, error) {
	provider, err := dm.GetProvider(providerName)
	if err != nil {
		return nil, err
	}

	return provider.ExecuteQuery(ctx, query)
}

// ExecuteNaturalLanguageQuery executes a natural language query on a specific provider
func (dm *DatabaseManager) ExecuteNaturalLanguageQuery(ctx context.Context, providerName, nlQuery string) (*QueryResult, error) {
	provider, err := dm.GetProvider(providerName)
	if err != nil {
		return nil, err
	}

	return provider.ExecuteNaturalLanguageQuery(ctx, nlQuery)
}

// GetSchema returns schema for a specific provider
func (dm *DatabaseManager) GetSchema(ctx context.Context, providerName string) (string, error) {
	provider, err := dm.GetProvider(providerName)
	if err != nil {
		return "", err
	}

	return provider.GetSchema(ctx)
}

// GetTableNames returns table names for a specific provider
func (dm *DatabaseManager) GetTableNames(ctx context.Context, providerName string) ([]string, error) {
	provider, err := dm.GetProvider(providerName)
	if err != nil {
		return nil, err
	}

	return provider.GetTableNames(ctx)
}

// GenerateDDL generates DDL for a specific provider
func (dm *DatabaseManager) GenerateDDL(ctx context.Context, providerName string, tableNames ...string) (string, error) {
	provider, err := dm.GetProvider(providerName)
	if err != nil {
		return "", err
	}

	return provider.GenerateDDL(ctx, tableNames...)
}

// GetConnectionInfo returns connection information for a specific provider
func (dm *DatabaseManager) GetConnectionInfo(providerName string) (ConnectionInfo, error) {
	provider, err := dm.GetProvider(providerName)
	if err != nil {
		return ConnectionInfo{}, err
	}

	return provider.GetConnectionInfo(), nil
}

// GetAllConnectionInfo returns connection information for all providers
func (dm *DatabaseManager) GetAllConnectionInfo() map[string]ConnectionInfo {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	info := make(map[string]ConnectionInfo)
	for name, provider := range dm.providers {
		info[name] = provider.GetConnectionInfo()
	}

	return info
}

// HealthCheck performs health checks on all providers
func (dm *DatabaseManager) HealthCheck(ctx context.Context) map[string]HealthStatus {
	dm.mu.RLock()
	providers := make(map[string]DatabaseProvider)
	for k, v := range dm.providers {
		providers[k] = v
	}
	dm.mu.RUnlock()

	results := make(map[string]HealthStatus)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for name, provider := range providers {
		wg.Add(1)
		go func(name string, provider DatabaseProvider) {
			defer wg.Done()
			
			status := HealthStatus{
				Provider:  name,
				Timestamp: time.Now(),
			}

			start := time.Now()
			if err := provider.Ping(ctx); err != nil {
				status.Status = "unhealthy"
				status.Error = err.Error()
			} else {
				status.Status = "healthy"
			}
			status.ResponseTime = time.Since(start)

			// Get connection info
			status.ConnectionInfo = provider.GetConnectionInfo()

			mu.Lock()
			results[name] = status
			mu.Unlock()
		}(name, provider)
	}

	wg.Wait()
	return results
}

// RemoveProvider removes a provider
func (dm *DatabaseManager) RemoveProvider(name string) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	provider, exists := dm.providers[name]
	if !exists {
		return fmt.Errorf("provider not found: %s", name)
	}

	// Disconnect the provider
	if err := provider.Disconnect(dm.ctx); err != nil {
		return fmt.Errorf("failed to disconnect provider before removal: %w", err)
	}

	delete(dm.providers, name)
	return nil
}

// Shutdown gracefully shuts down the database manager
func (dm *DatabaseManager) Shutdown() error {
	dm.cancel() // Cancel context for all operations

	// Disconnect all providers
	return dm.DisconnectAll()
}

// HealthStatus represents the health status of a database provider
type HealthStatus struct {
	Provider       string           `json:"provider"`
	Status         string           `json:"status"` // "healthy", "unhealthy"
	Error          string           `json:"error,omitempty"`
	ResponseTime   time.Duration    `json:"response_time"`
	Timestamp      time.Time        `json:"timestamp"`
	ConnectionInfo ConnectionInfo   `json:"connection_info"`
}

// QuickSetupLocal creates a local database provider with minimal configuration
func (dm *DatabaseManager) QuickSetupLocal(name, dbType, connectionString string) error {
	var databaseType DatabaseType
	switch dbType {
	case "sqlite", "sqlite3":
		databaseType = SQLite
	case "mysql":
		databaseType = MySQL
	case "postgres", "postgresql":
		databaseType = PostgreSQL
	default:
		return fmt.Errorf("unsupported database type: %s", dbType)
	}

	config := ProviderConfig{
		Name:            name,
		Provider:        ProviderLocal,
		DatabaseType:    databaseType,
		ConnectionURL:   connectionString,
		MaxOpenConns:    25,
		MaxIdleConns:    10,
		ConnMaxLifetime: 5 * time.Minute,
	}

	return dm.AddProvider(name, config)
}

// DetectAndAddProvider detects provider type from URL and adds it
func (dm *DatabaseManager) DetectAndAddProvider(name, connectionURL string) error {
	config, err := GenerateMinimalConfig(name, connectionURL)
	if err != nil {
		return fmt.Errorf("failed to generate config: %w", err)
	}

	return dm.AddProvider(name, config)
}

// GetConnectedProviders returns a list of provider names that are currently connected
func (dm *DatabaseManager) GetConnectedProviders() []string {
	dm.mu.RLock()
	defer dm.mu.RUnlock()
	
	var connected []string
	for name, provider := range dm.providers {
		// Quick ping to check if connected (with short timeout)
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		if err := provider.Ping(ctx); err == nil {
			connected = append(connected, name)
		}
		cancel()
	}
	
	return connected
}

// GetQueryService returns the query service for advanced querying
func (dm *DatabaseManager) GetQueryService() *QueryService {
	return dm.queryService
}

// ExecuteUniversalQuery executes a universal query
func (dm *DatabaseManager) ExecuteUniversalQuery(ctx context.Context, request *QueryRequest) (*QueryResponse, error) {
	return dm.queryService.Execute(ctx, request)
}

// EnhancedHealthCheck performs enhanced health checking on all providers
func (dm *DatabaseManager) EnhancedHealthCheck(ctx context.Context) map[string]HealthStatus {
	dm.mu.RLock()
	providers := make(map[string]DatabaseProvider)
	for k, v := range dm.providers {
		providers[k] = v
	}
	dm.mu.RUnlock()

	results := make(map[string]HealthStatus)
	var mu sync.Mutex
	var wg sync.WaitGroup

	for name, provider := range providers {
		wg.Add(1)
		go func(name string, provider DatabaseProvider) {
			defer wg.Done()
			
			// Use enhanced health check from validation.go
			status, err := EnhancedHealthCheck(ctx, provider)
			if err != nil && status == nil {
				// Create basic status on complete failure
				status = &HealthStatus{
					Provider:  name,
					Status:    "unhealthy",
					Error:     err.Error(),
					Timestamp: time.Now(),
				}
			} else if status != nil {
				// Update provider name to match
				status.Provider = name
			}

			mu.Lock()
			if status != nil {
				results[name] = *status
			}
			mu.Unlock()
		}(name, provider)
	}

	wg.Wait()
	return results
}

// ValidateAllProviders performs comprehensive validation on all providers
func (dm *DatabaseManager) ValidateAllProviders(ctx context.Context) map[string]error {
	validator := NewConnectionValidator()
	return validator.ValidateAllProviders(ctx, dm)
}

// ValidateProvider performs comprehensive validation on a specific provider
func (dm *DatabaseManager) ValidateProvider(ctx context.Context, providerName string) error {
	provider, err := dm.GetProvider(providerName)
	if err != nil {
		return err
	}

	validator := NewConnectionValidator()
	return validator.ValidateProvider(ctx, provider)
}