package test

import (
	"context"
	"testing"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
)

// TestEnhancedHealthChecking tests the comprehensive health checking system
func TestEnhancedHealthChecking(t *testing.T) {
	// Create a database manager
	dm := database.NewDatabaseManager()

	// Add a simple SQLite provider for testing
	config := database.ProviderConfig{
		Name:            "test-sqlite",
		Provider:        database.ProviderLocal,
		DatabaseType:    database.SQLite,
		Path:            ":memory:",
		MaxOpenConns:    5,
		MaxIdleConns:    2,
		ConnMaxLifetime: 1 * time.Minute,
	}

	err := dm.AddProvider("test-sqlite", config)
	if err != nil {
		t.Fatalf("Failed to add SQLite provider: %v", err)
	}

	// Connect to the provider
	ctx := context.Background()
	err = dm.ConnectAll(ctx)
	if err != nil {
		t.Fatalf("Failed to connect to providers: %v", err)
	}

	// Test basic health check
	t.Run("BasicHealthCheck", func(t *testing.T) {
		healthResults := dm.HealthCheck(ctx)
		
		if len(healthResults) != 1 {
			t.Errorf("Expected 1 health result, got %d", len(healthResults))
		}

		sqliteHealth, exists := healthResults["test-sqlite"]
		if !exists {
			t.Error("SQLite provider not found in health results")
		}

		if sqliteHealth.Status != "healthy" {
			t.Errorf("Expected healthy status, got %s", sqliteHealth.Status)
		}
	})

	// Test enhanced health check
	t.Run("EnhancedHealthCheck", func(t *testing.T) {
		enhancedResults := dm.EnhancedHealthCheck(ctx)
		
		if len(enhancedResults) != 1 {
			t.Errorf("Expected 1 enhanced health result, got %d", len(enhancedResults))
		}

		sqliteHealth, exists := enhancedResults["test-sqlite"]
		if !exists {
			t.Error("SQLite provider not found in enhanced health results")
		}

		if sqliteHealth.Status != "healthy" {
			t.Errorf("Expected healthy status, got %s", sqliteHealth.Status)
		}

		if sqliteHealth.ResponseTime == 0 {
			t.Error("Expected non-zero response time")
		}
	})

	// Test comprehensive validation
	t.Run("ComprehensiveValidation", func(t *testing.T) {
		validationResults := dm.ValidateAllProviders(ctx)
		
		if len(validationResults) != 1 {
			t.Errorf("Expected 1 validation result, got %d", len(validationResults))
		}

		sqliteError, exists := validationResults["test-sqlite"]
		if !exists {
			t.Error("SQLite provider not found in validation results")
		}

		if sqliteError != nil {
			t.Errorf("Expected no validation error, got: %v", sqliteError)
		}
	})

	// Test individual provider validation
	t.Run("IndividualProviderValidation", func(t *testing.T) {
		err := dm.ValidateProvider(ctx, "test-sqlite")
		if err != nil {
			t.Errorf("Individual provider validation failed: %v", err)
		}
	})

	// Test proxy health checking (should show no proxy for SQLite)
	t.Run("ProxyHealthCheck", func(t *testing.T) {
		proxyHealthResults := database.CheckAllProxyHealth(ctx, dm)
		
		if len(proxyHealthResults) != 1 {
			t.Errorf("Expected 1 proxy health result, got %d", len(proxyHealthResults))
		}

		sqliteProxy, exists := proxyHealthResults["test-sqlite"]
		if !exists {
			t.Error("SQLite provider not found in proxy health results")
		}

		if sqliteProxy.HasProxy {
			t.Error("SQLite provider should not have proxy configuration")
		}

		if sqliteProxy.Status != "no_proxy" {
			t.Errorf("Expected no_proxy status, got %s", sqliteProxy.Status)
		}
	})

	// Clean up
	dm.Shutdown()
}

// TestProxyConfiguration tests proxy configuration validation
func TestProxyConfiguration(t *testing.T) {
	testCases := []struct {
		name        string
		proxyConfig *database.ProxyConfig
		expectError bool
	}{
		{
			name:        "NoProxy",
			proxyConfig: nil,
			expectError: false,
		},
		{
			name: "ValidCloudSQLProxy",
			proxyConfig: &database.ProxyConfig{
				Type:     database.ProxyTypeCloudSQLProxy,
				Instance: "my-project:us-central1:my-instance",
			},
			expectError: false,
		},
		{
			name: "InvalidCloudSQLProxy",
			proxyConfig: &database.ProxyConfig{
				Type:     database.ProxyTypeCloudSQLProxy,
				Instance: "invalid-format",
			},
			expectError: true,
		},
		{
			name: "ValidAWSRDSProxy",
			proxyConfig: &database.ProxyConfig{
				Type:   database.ProxyTypeAWSRDSProxy,
				Host:   "proxy-endpoint.region.rds.amazonaws.com",
				Region: "us-west-2",
			},
			expectError: false,
		},
		{
			name: "InvalidAWSRDSProxy",
			proxyConfig: &database.ProxyConfig{
				Type: database.ProxyTypeAWSRDSProxy,
				Host: "proxy-endpoint.region.rds.amazonaws.com",
				// Missing region
			},
			expectError: true,
		},
		{
			name: "ValidSSHProxy",
			proxyConfig: &database.ProxyConfig{
				Type:     database.ProxyTypeSSH,
				Host:     "bastion.example.com",
				Username: "ssh_user",
				Password: "password",
			},
			expectError: false,
		},
		{
			name: "InvalidSSHProxy",
			proxyConfig: &database.ProxyConfig{
				Type: database.ProxyTypeSSH,
				Host: "bastion.example.com",
				// Missing username and auth
			},
			expectError: true,
		},
		{
			name: "ValidSOCKSProxy",
			proxyConfig: &database.ProxyConfig{
				Type: database.ProxyTypeSOCKS,
				Host: "socks.example.com",
				Port: 1080,
			},
			expectError: false,
		},
		{
			name: "ValidHTTPProxy",
			proxyConfig: &database.ProxyConfig{
				Type: database.ProxyTypeHTTP,
				Host: "proxy.example.com",
				Port: 8080,
			},
			expectError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			config := database.ProviderConfig{
				Name:         "test-provider",
				Provider:     database.ProviderLocal,
				DatabaseType: database.SQLite,
				Path:         ":memory:",
				Proxy:        tc.proxyConfig,
			}

			err := database.ValidateProxyConfiguration(config)
			
			if tc.expectError && err == nil {
				t.Errorf("Expected error for %s, but got none", tc.name)
			}
			
			if !tc.expectError && err != nil {
				t.Errorf("Expected no error for %s, but got: %v", tc.name, err)
			}
		})
	}
}

// TestConnectionValidator tests the connection validator functionality
func TestConnectionValidator(t *testing.T) {
	// Create a simple SQLite provider for testing
	config := database.ProviderConfig{
		Name:         "test-validator",
		Provider:     database.ProviderLocal,
		DatabaseType: database.SQLite,
		Path:         ":memory:",
	}

	factory := database.NewProviderFactory()
	provider, err := factory.CreateProvider(config)
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	// Connect to the provider
	ctx := context.Background()
	err = provider.Connect(ctx)
	if err != nil {
		t.Fatalf("Failed to connect to provider: %v", err)
	}
	defer provider.Disconnect(ctx)

	// Test the validator
	validator := database.NewConnectionValidator()
	
	t.Run("ValidateProvider", func(t *testing.T) {
		err := validator.ValidateProvider(ctx, provider)
		if err != nil {
			t.Errorf("Provider validation failed: %v", err)
		}
	})

	t.Run("ValidateConnectivity", func(t *testing.T) {
		// Test connectivity by pinging
		err := provider.Ping(ctx)
		if err != nil {
			t.Errorf("Connectivity test failed: %v", err)
		}
	})

	t.Run("ValidateConnectionPool", func(t *testing.T) {
		db, err := provider.GetConnection()
		if err != nil {
			t.Fatalf("Failed to get connection: %v", err)
		}

		stats := db.Stats()
		if stats.OpenConnections == 0 {
			t.Error("Expected at least one open connection")
		}
	})
}