package provider_integrations

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/mcpdb/mcpdb/internal/database"
	"github.com/mcpdb/mcpdb/internal/providers"
)

func ProviderIntegrationsExample() {
	fmt.Println("=== Provider Integration Examples ===\n")

	// Example 1: Supabase Provider
	fmt.Println("1. Supabase Provider Example")
	supabaseConfig := providers.SupabaseConfig{
		ProjectURL: "https://your-project.supabase.co",
		APIKey:     "your-supabase-api-key",
		Database: database.DatabaseConfig{
			Type:     database.PostgreSQL,
			Host:     "db.your-project.supabase.co",
			Port:     5432,
			Username: "postgres",
			Password: "your-password",
			Database: "postgres",
			SSLMode:  "require",
		},
	}

	supabaseProvider, err := providers.NewSupabaseProvider(supabaseConfig)
	if err != nil {
		log.Printf("Error creating Supabase provider: %v", err)
	} else {
		// Get project info
		projectInfo := supabaseProvider.GetProjectInfo()
		fmt.Printf("Supabase Project Info: %+v\n", projectInfo)

		// Example of real-time subscription
		err = supabaseProvider.GetRealtimeSubscription("users", func(data interface{}) {
			fmt.Printf("Real-time update: %+v\n", data)
		})
		if err != nil {
			log.Printf("Error setting up real-time subscription: %v", err)
		}

		// Example of RPC call
		result, err := supabaseProvider.ExecuteRPC(context.Background(), "calculate_stats", map[string]interface{}{
			"user_id": 123,
			"period":  "last_30_days",
		})
		if err != nil {
			log.Printf("Error executing RPC: %v", err)
		} else {
			fmt.Printf("RPC Result: %+v\n", result)
		}
	}

	fmt.Println("\n" + strings.Repeat("=", 50) + "\n")

	// Example 2: PlanetScale Provider (commented out - not implemented yet)
	fmt.Println("2. PlanetScale Provider Example")
	fmt.Println("Note: PlanetScale provider is not yet implemented in the providers package")
	/*
		planetscaleConfig := providers.PlanetScaleConfig{
			Organization: "your-org",
			DatabaseName: "your-database",
			APIKey:       "your-planetscale-api-key",
			Region:       "us-east-1",
			Database: database.DatabaseConfig{
				Type:     database.MySQL,
				Host:     "aws.connect.psdb.cloud",
				Port:     3306,
				Username: "username",
				Password: "password",
				Database: "database",
				UseSSL:   true,
			},
		}

		planetscaleProvider, err := providers.NewPlanetScaleProvider(planetscaleConfig)
		if err != nil {
			log.Printf("Error creating PlanetScale provider: %v", err)
		} else {
			// Get database info
			dbInfo := planetscaleProvider.GetDatabaseInfo()
			fmt.Printf("PlanetScale Database Info: %+v\n", dbInfo)

			// List branches
			branches, err := planetscaleProvider.ListBranches(context.Background())
			if err != nil {
				log.Printf("Error listing branches: %v", err)
			} else {
				fmt.Printf("Available branches: %+v\n", branches)
			}

			// Create a new branch
			newBranch, err := planetscaleProvider.CreateBranch(context.Background(), "feature-branch", "main")
			if err != nil {
				log.Printf("Error creating branch: %v", err)
			} else {
				fmt.Printf("Created branch: %+v\n", newBranch)
			}

			// Create deploy request
			deployReq, err := planetscaleProvider.CreateDeployRequest(context.Background(), "feature-branch", "Add new feature")
			if err != nil {
				log.Printf("Error creating deploy request: %v", err)
			} else {
				fmt.Printf("Created deploy request: %+v\n", deployReq)
			}

			// Get metrics
			metrics, err := planetscaleProvider.GetDatabaseMetrics(context.Background())
			if err != nil {
				log.Printf("Error getting metrics: %v", err)
			} else {
				fmt.Printf("Database metrics: %+v\n", metrics)
			}

			// Get optimized connection string
			connString := planetscaleProvider.GetConnectionString()
			fmt.Printf("Optimized connection string: %s\n", connString)
		}
	*/

	fmt.Println("\n" + strings.Repeat("=", 50) + "\n")

	// Example 3: Comparison with Broad-Based Approach
	fmt.Println("3. Comparison: Provider-Specific vs Broad-Based")

	// Broad-based approach (what you already have)
	fmt.Println("\nBroad-Based Approach:")
	// Example of broad-based configuration
	_ = database.DatabaseConfig{
		Type:          database.PostgreSQL,
		ConnectionURL: "postgresql://postgres:password@db.project.supabase.co:5432/postgres",
		SSLMode:       "require",
	}

	poolConfig := &database.ConnectionConfig{
		DefaultPath:     "test/data",
		MaxOpenConns:    10,
		MaxIdleConns:    5,
		ConnMaxLifetime: 3600000000000, // 1 hour
	}

	pool := database.NewConnectionPool(poolConfig)
	fmt.Printf("Broad-based connection pool created: %T\n", pool)

	// Provider-specific approach
	fmt.Println("\nProvider-Specific Approach:")
	fmt.Println("- Access to provider-specific APIs")
	fmt.Println("- Optimized connection settings")
	fmt.Println("- Provider-specific error handling")
	fmt.Println("- Native feature integration")

	fmt.Println("\n" + strings.Repeat("=", 50) + "\n")

	// Example 4: When to Use Each Approach
	fmt.Println("4. When to Use Each Approach")

	fmt.Println("\nUse Broad-Based When:")
	fmt.Println("✅ You need universal compatibility")
	fmt.Println("✅ You want minimal dependencies")
	fmt.Println("✅ You're doing basic database operations")
	fmt.Println("✅ You want simple configuration")

	fmt.Println("\nUse Provider-Specific When:")
	fmt.Println("✅ You need provider-specific features")
	fmt.Println("✅ You want optimized performance")
	fmt.Println("✅ You need advanced monitoring")
	fmt.Println("✅ You're building provider-specific tools")

	fmt.Println("\n" + strings.Repeat("=", 50) + "\n")

	// Example 5: Hybrid Approach
	fmt.Println("5. Hybrid Approach Example")

	fmt.Println("You can use both approaches together:")
	fmt.Println("- Use broad-based for basic database operations")
	fmt.Println("- Use provider-specific for advanced features")
	fmt.Println("- Fall back to broad-based when provider-specific fails")

	fmt.Println("\nExample workflow:")
	fmt.Println("1. Try provider-specific features first")
	fmt.Println("2. Fall back to broad-based for compatibility")
	fmt.Println("3. Use broad-based for new/unsupported providers")
}
