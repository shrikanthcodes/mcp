package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
)

func main() {
	fmt.Println("MCPDB Enhanced Health Checking and Validation Demo")
	fmt.Println("==================================================")

	// Create a database manager
	dm := database.NewDatabaseManager()
	ctx := context.Background()

	// Configure multiple providers for demonstration
	providers := []database.ProviderConfig{
		{
			Name:            "local-sqlite",
			Provider:        database.ProviderLocal,
			DatabaseType:    database.SQLite,
			Path:            ":memory:",
			MaxOpenConns:    10,
			MaxIdleConns:    5,
			ConnMaxLifetime: 5 * time.Minute,
		},
		{
			Name:            "local-sqlite-with-ssh-proxy",
			Provider:        database.ProviderLocal,
			DatabaseType:    database.SQLite,
			Path:            ":memory:",
			MaxOpenConns:    10,
			MaxIdleConns:    5,
			ConnMaxLifetime: 5 * time.Minute,
			Proxy: &database.ProxyConfig{
				Type:      database.ProxyTypeSSH,
				Host:      "bastion.example.com",
				Port:      22,
				Username:  "ssh_user",
				Password:  "ssh_password",
				LocalPort: 3306,
				AutoStart: false, // Don't actually start for demo
			},
		},
	}

	// Add providers to manager
	fmt.Println("\n1. Adding Database Providers")
	fmt.Println("-----------------------------")
	for _, config := range providers {
		fmt.Printf("Adding provider: %s (%s)\n", config.Name, config.Provider)
		if err := dm.AddProvider(config.Name, config); err != nil {
			log.Printf("Failed to add provider %s: %v", config.Name, err)
			continue
		}
	}

	// Connect to providers
	fmt.Println("\n2. Connecting to Providers")
	fmt.Println("--------------------------")
	if err := dm.ConnectAll(ctx); err != nil {
		fmt.Printf("Some connections failed: %v\n", err)
	}

	// Basic health check
	fmt.Println("\n3. Basic Health Check")
	fmt.Println("---------------------")
	basicHealth := dm.HealthCheck(ctx)
	for name, health := range basicHealth {
		fmt.Printf("Provider: %s\n", name)
		fmt.Printf("  Status: %s\n", health.Status)
		fmt.Printf("  Response Time: %v\n", health.ResponseTime)
		if health.Error != "" {
			fmt.Printf("  Error: %s\n", health.Error)
		}
		fmt.Println()
	}

	// Enhanced health check
	fmt.Println("\n4. Enhanced Health Check")
	fmt.Println("------------------------")
	enhancedHealth := dm.EnhancedHealthCheck(ctx)
	for name, health := range enhancedHealth {
		fmt.Printf("Provider: %s\n", name)
		fmt.Printf("  Status: %s\n", health.Status)
		fmt.Printf("  Response Time: %v\n", health.ResponseTime)
		if health.Error != "" {
			fmt.Printf("  Error: %s\n", health.Error)
		}

		// Print connection info
		fmt.Printf("  Database Type: %s\n", health.ConnectionInfo.DatabaseType)
		fmt.Printf("  SSL Enabled: %t\n", health.ConnectionInfo.SSL)
		if len(health.ConnectionInfo.Features) > 0 {
			fmt.Printf("  Features: %v\n", health.ConnectionInfo.Features)
		}
		fmt.Println()
	}

	// Comprehensive validation
	fmt.Println("\n5. Comprehensive Provider Validation")
	fmt.Println("------------------------------------")
	validationResults := dm.ValidateAllProviders(ctx)
	for name, err := range validationResults {
		fmt.Printf("Provider: %s\n", name)
		if err == nil {
			fmt.Printf("  Validation: PASSED\n")
		} else {
			fmt.Printf("  Validation: FAILED - %v\n", err)
		}
		fmt.Println()
	}

	// Proxy health check
	fmt.Println("\n6. Proxy Health Check")
	fmt.Println("---------------------")
	proxyHealth := database.CheckAllProxyHealth(ctx, dm)
	for name, report := range proxyHealth {
		fmt.Printf("Provider: %s\n", name)
		fmt.Printf("  Has Proxy: %t\n", report.HasProxy)
		fmt.Printf("  Proxy Status: %s\n", report.Status)
		if report.Error != "" {
			fmt.Printf("  Error: %s\n", report.Error)
		}
		if report.ProxyResponseTime > 0 {
			fmt.Printf("  Proxy Response Time: %v\n", report.ProxyResponseTime)
		}
		if len(report.ProxyDetails) > 0 {
			fmt.Printf("  Proxy Details: %v\n", report.ProxyDetails)
		}
		fmt.Println()
	}

	// Demonstrate proxy configuration validation
	fmt.Println("\n7. Proxy Configuration Validation")
	fmt.Println("----------------------------------")

	testConfigs := []struct {
		name   string
		config database.ProviderConfig
	}{
		{
			name: "Valid Cloud SQL Proxy",
			config: database.ProviderConfig{
				Name:         "test-gcp",
				Provider:     database.ProviderGoogleCloud,
				DatabaseType: database.MySQL,
				Proxy: &database.ProxyConfig{
					Type:     database.ProxyTypeCloudSQLProxy,
					Instance: "my-project:us-central1:my-instance",
				},
			},
		},
		{
			name: "Invalid Cloud SQL Proxy",
			config: database.ProviderConfig{
				Name:         "test-gcp-invalid",
				Provider:     database.ProviderGoogleCloud,
				DatabaseType: database.MySQL,
				Proxy: &database.ProxyConfig{
					Type:     database.ProxyTypeCloudSQLProxy,
					Instance: "invalid-format",
				},
			},
		},
		{
			name: "Valid AWS RDS Proxy",
			config: database.ProviderConfig{
				Name:         "test-aws",
				Provider:     database.ProviderAWSRDS,
				DatabaseType: database.MySQL,
				Proxy: &database.ProxyConfig{
					Type:   database.ProxyTypeAWSRDSProxy,
					Host:   "proxy.region.rds.amazonaws.com",
					Region: "us-west-2",
				},
			},
		},
	}

	for _, tc := range testConfigs {
		err := database.ValidateProxyConfiguration(tc.config)
		fmt.Printf("%s: ", tc.name)
		if err == nil {
			fmt.Println("VALID")
		} else {
			fmt.Printf("INVALID - %v\n", err)
		}
	}

	// Show detailed JSON output for one provider
	fmt.Println("\n8. Detailed Health Report (JSON)")
	fmt.Println("---------------------------------")
	if len(enhancedHealth) > 0 {
		// Get first provider for detailed output
		for name, health := range enhancedHealth {
			fmt.Printf("Detailed health report for %s:\n", name)
			jsonData, err := json.MarshalIndent(health, "", "  ")
			if err != nil {
				fmt.Printf("Error marshaling JSON: %v\n", err)
			} else {
				fmt.Printf("%s\n", jsonData)
			}
			break // Just show first one
		}
	}

	// Connection metrics demonstration
	fmt.Println("\n9. Connection Pool Metrics")
	fmt.Println("--------------------------")
	connectedProviders := dm.GetConnectedProviders()
	for _, name := range connectedProviders {
		provider, err := dm.GetProvider(name)
		if err != nil {
			continue
		}

		db, err := provider.GetConnection()
		if err != nil {
			continue
		}

		stats := db.Stats()
		fmt.Printf("Provider: %s\n", name)
		fmt.Printf("  Open Connections: %d\n", stats.OpenConnections)
		fmt.Printf("  In Use: %d\n", stats.InUse)
		fmt.Printf("  Idle: %d\n", stats.Idle)
		fmt.Printf("  Max Open: %d\n", stats.MaxOpenConnections)
		fmt.Printf("  Wait Count: %d\n", stats.WaitCount)
		fmt.Printf("  Wait Duration: %v\n", stats.WaitDuration)
		fmt.Println()
	}

	// Clean up
	fmt.Println("\n10. Cleanup")
	fmt.Println("-----------")
	if err := dm.Shutdown(); err != nil {
		fmt.Printf("Shutdown error: %v\n", err)
	} else {
		fmt.Println("Database manager shut down successfully")
	}

	fmt.Println("\nDemo completed!")
	fmt.Println("===============")
	fmt.Println()
	fmt.Println("Key Features Demonstrated:")
	fmt.Println("• Basic and enhanced health checking")
	fmt.Println("• Comprehensive provider validation")
	fmt.Println("• Proxy configuration validation")
	fmt.Println("• Proxy health monitoring")
	fmt.Println("• Connection pool metrics")
	fmt.Println("• Concurrent health checking")
	fmt.Println("• Detailed error reporting")
}
