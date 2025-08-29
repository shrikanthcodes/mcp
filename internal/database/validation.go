package database

import (
	"context"
	"fmt"
	"time"
)

// ConnectionValidator provides enhanced connection validation for database providers
type ConnectionValidator struct{}

// NewConnectionValidator creates a new connection validator
func NewConnectionValidator() *ConnectionValidator {
	return &ConnectionValidator{}
}

// ValidateProvider performs comprehensive validation of a database provider
func (cv *ConnectionValidator) ValidateProvider(ctx context.Context, provider DatabaseProvider) error {
	// 1. Basic connectivity test
	if err := cv.validateConnectivity(ctx, provider); err != nil {
		return fmt.Errorf("connectivity validation failed: %w", err)
	}

	// 2. Connection pool validation
	if err := cv.validateConnectionPool(ctx, provider); err != nil {
		return fmt.Errorf("connection pool validation failed: %w", err)
	}

	// 3. Provider-specific validation
	if err := cv.validateProviderSpecific(ctx, provider); err != nil {
		return fmt.Errorf("provider-specific validation failed: %w", err)
	}

	return nil
}

// validateConnectivity tests basic database connectivity
func (cv *ConnectionValidator) validateConnectivity(ctx context.Context, provider DatabaseProvider) error {
	// Create context with timeout
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Test basic ping
	if err := provider.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping failed: %w", err)
	}

	return nil
}

// validateConnectionPool tests connection pool functionality
func (cv *ConnectionValidator) validateConnectionPool(ctx context.Context, provider DatabaseProvider) error {
	// Get connection to test pool
	db, err := provider.GetConnection()
	if err != nil {
		return fmt.Errorf("failed to get connection: %w", err)
	}

	// Check connection stats
	stats := db.Stats()
	if stats.OpenConnections == 0 {
		return fmt.Errorf("no open connections available")
	}

	// Test connection pool limits
	if stats.MaxOpenConnections > 0 && stats.OpenConnections > stats.MaxOpenConnections {
		return fmt.Errorf("connection count exceeds maximum: %d > %d", 
			stats.OpenConnections, stats.MaxOpenConnections)
	}

	return nil
}

// validateProviderSpecific performs provider-specific validations
func (cv *ConnectionValidator) validateProviderSpecific(ctx context.Context, provider DatabaseProvider) error {
	switch provider.GetProviderType() {
	case ProviderLocal:
		return cv.validateLocalProvider(ctx, provider)
	case ProviderGoogleCloud:
		return cv.validateGoogleCloudProvider(ctx, provider)
	case ProviderAWSRDS:
		return cv.validateAWSRDSProvider(ctx, provider)
	case ProviderSupabase:
		return cv.validateSupabaseProvider(ctx, provider)
	case ProviderMongoDB:
		return cv.validateMongoDBProvider(ctx, provider)
	case ProviderBigQuery:
		return cv.validateBigQueryProvider(ctx, provider)
	default:
		// Generic validation for unknown providers
		return cv.validateGenericProvider(ctx, provider)
	}
}

// validateLocalProvider validates local database providers
func (cv *ConnectionValidator) validateLocalProvider(ctx context.Context, provider DatabaseProvider) error {
	// Test basic query execution
	switch provider.GetDatabaseType() {
	case MySQL, PostgreSQL:
		return cv.validateSQLProvider(ctx, provider)
	case SQLite:
		return cv.validateSQLiteProvider(ctx, provider)
	default:
		return fmt.Errorf("unsupported local database type: %s", provider.GetDatabaseType())
	}
}

// validateSQLProvider validates SQL-based providers (MySQL, PostgreSQL)
func (cv *ConnectionValidator) validateSQLProvider(ctx context.Context, provider DatabaseProvider) error {
	// Test a simple query
	query := "SELECT 1"
	if provider.GetDatabaseType() == PostgreSQL {
		query = "SELECT 1 AS test"
	}

	result, err := provider.ExecuteQuery(ctx, query)
	if err != nil {
		return fmt.Errorf("test query failed: %w", err)
	}

	if result.RowCount == 0 {
		return fmt.Errorf("test query returned no rows")
	}

	// Test table access
	_, err = provider.GetTableNames(ctx)
	if err != nil {
		return fmt.Errorf("failed to get table names: %w", err)
	}

	return nil
}

// validateSQLiteProvider validates SQLite providers
func (cv *ConnectionValidator) validateSQLiteProvider(ctx context.Context, provider DatabaseProvider) error {
	// Test basic query
	result, err := provider.ExecuteQuery(ctx, "SELECT 1")
	if err != nil {
		return fmt.Errorf("SQLite test query failed: %w", err)
	}

	if result.RowCount == 0 {
		return fmt.Errorf("SQLite test query returned no rows")
	}

	return nil
}

// validateGoogleCloudProvider validates Google Cloud SQL providers
func (cv *ConnectionValidator) validateGoogleCloudProvider(ctx context.Context, provider DatabaseProvider) error {
	// Test connection info
	info := provider.GetConnectionInfo()
	if info.Region == "" {
		return fmt.Errorf("Google Cloud provider missing region information")
	}

	// Test SQL functionality
	return cv.validateSQLProvider(ctx, provider)
}

// validateAWSRDSProvider validates AWS RDS providers
func (cv *ConnectionValidator) validateAWSRDSProvider(ctx context.Context, provider DatabaseProvider) error {
	// Test connection info
	info := provider.GetConnectionInfo()
	if info.Region == "" {
		return fmt.Errorf("AWS RDS provider missing region information")
	}

	// Test SQL functionality
	return cv.validateSQLProvider(ctx, provider)
}

// validateSupabaseProvider validates Supabase providers
func (cv *ConnectionValidator) validateSupabaseProvider(ctx context.Context, provider DatabaseProvider) error {
	// Supabase is PostgreSQL-based
	return cv.validateSQLProvider(ctx, provider)
}

// validateMongoDBProvider validates MongoDB providers
func (cv *ConnectionValidator) validateMongoDBProvider(ctx context.Context, provider DatabaseProvider) error {
	// Test basic ping (MongoDB-specific validation would be more complex)
	if err := provider.Ping(ctx); err != nil {
		return fmt.Errorf("MongoDB ping failed: %w", err)
	}

	return nil
}

// validateBigQueryProvider validates BigQuery providers
func (cv *ConnectionValidator) validateBigQueryProvider(ctx context.Context, provider DatabaseProvider) error {
	// BigQuery validation is complex and would require specific implementation
	// For now, just test basic connection
	if err := provider.Ping(ctx); err != nil {
		return fmt.Errorf("BigQuery connection test failed: %w", err)
	}

	return nil
}

// validateGenericProvider provides basic validation for unknown provider types
func (cv *ConnectionValidator) validateGenericProvider(ctx context.Context, provider DatabaseProvider) error {
	// Just test basic connectivity
	return cv.validateConnectivity(ctx, provider)
}

// ValidateAllProviders validates all providers in a database manager
func (cv *ConnectionValidator) ValidateAllProviders(ctx context.Context, dm *DatabaseManager) map[string]error {
	results := make(map[string]error)
	
	// Get all provider names
	providerNames := dm.ListProviders()
	
	for _, name := range providerNames {
		provider, err := dm.GetProvider(name)
		if err != nil {
			results[name] = fmt.Errorf("failed to get provider: %w", err)
			continue
		}
		
		// Validate the provider
		if err := cv.ValidateProvider(ctx, provider); err != nil {
			results[name] = err
		} else {
			results[name] = nil // Success
		}
	}
	
	return results
}

// EnhancedHealthCheck performs an enhanced health check that extends the basic one
func EnhancedHealthCheck(ctx context.Context, provider DatabaseProvider) (*HealthStatus, error) {
	startTime := time.Now()
	
	status := &HealthStatus{
		Provider:  string(provider.GetProviderType()),
		Timestamp: startTime,
		Status:    "healthy",
	}
	
	// Create validator and run validation
	validator := NewConnectionValidator()
	
	// Test with timeout
	checkCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	
	if err := validator.ValidateProvider(checkCtx, provider); err != nil {
		status.Status = "unhealthy"
		status.Error = err.Error()
		status.ResponseTime = time.Since(startTime)
		return status, err
	}
	
	status.ResponseTime = time.Since(startTime)
	return status, nil
}