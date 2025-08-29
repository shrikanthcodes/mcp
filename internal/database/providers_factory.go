package database

import "fmt"

// Factory functions for provider creation. Implementations live in provider_*.go

// NewSupabaseProvider creates a Supabase provider
func NewSupabaseProvider(config ProviderConfig) (DatabaseProvider, error) { return NewSupabaseDatabase(config) }

// NewPlanetScaleProvider creates a PlanetScale provider (placeholder)
func NewPlanetScaleProvider(config ProviderConfig) (DatabaseProvider, error) {
    return nil, fmt.Errorf("PlanetScale provider not yet implemented - will be implemented in Phase 2")
}

// NewAWSRDSProvider creates an AWS RDS provider
func NewAWSRDSProvider(config ProviderConfig) (DatabaseProvider, error) { return NewAWSRDSDatabase(config) }

// NewGoogleCloudProvider creates a Google Cloud SQL provider
func NewGoogleCloudProvider(config ProviderConfig) (DatabaseProvider, error) { return NewGoogleCloudSQLProvider(config) }

// NewMongoDBProvider creates a MongoDB provider
func NewMongoDBProvider(config ProviderConfig) (DatabaseProvider, error) { return NewMongoDBAtlasProvider(config) }

// NewBigQueryProvider creates a BigQuery provider
func NewBigQueryProvider(config ProviderConfig) (DatabaseProvider, error) { return NewBigQueryAnalyticsProvider(config) }

