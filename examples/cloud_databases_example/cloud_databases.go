package cloud_databases

import (
	"fmt"
	"log"

	"github.com/mcpdb/mcpdb/internal/database"
)

func CloudDatabasesExample() {
	// Example 1: Connect to Supabase using connection URL
	fmt.Println("=== Supabase Connection Example ===")
	supabaseURL := "postgresql://postgres:your_password@db.your_project_ref.supabase.co:5432/postgres"
	supabaseConfig, err := database.ParseConnectionURL(supabaseURL)
	if err != nil {
		log.Printf("Error parsing Supabase URL: %v", err)
	} else {
		fmt.Printf("Supabase config: %+v\n", supabaseConfig)
	}

	// Example 2: Connect to PlanetScale using connection URL
	fmt.Println("\n=== PlanetScale Connection Example ===")
	planetscaleURL := "mysql://username:password@aws.connect.psdb.cloud/database?sslaccept=strict"
	planetscaleConfig, err := database.ParseConnectionURL(planetscaleURL)
	if err != nil {
		log.Printf("Error parsing PlanetScale URL: %v", err)
	} else {
		fmt.Printf("PlanetScale config: %+v\n", planetscaleConfig)
	}

	// Example 3: Create Supabase config manually
	fmt.Println("\n=== Manual Supabase Config ===")
	supabaseManual := database.CreateSupabaseConfig(
		"db.your_project_ref.supabase.co",
		"your_password",
		"postgres",
	)
	fmt.Printf("Manual Supabase config: %+v\n", supabaseManual)

	// Example 4: Create PlanetScale config manually
	fmt.Println("\n=== Manual PlanetScale Config ===")
	planetscaleManual := database.CreatePlanetScaleConfig(
		"aws.connect.psdb.cloud",
		"username",
		"password",
		"database",
	)
	fmt.Printf("Manual PlanetScale config: %+v\n", planetscaleManual)

	// Example 5: AWS RDS MySQL
	fmt.Println("\n=== AWS RDS MySQL Config ===")
	awsRDSMySQL := database.CreateAWSRDSConfig(
		database.MySQL,
		"your-rds-endpoint.region.rds.amazonaws.com",
		"your_username",
		"your_password",
		"your_database",
		"/path/to/rds-ca-2019-root.pem",
	)
	fmt.Printf("AWS RDS MySQL config: %+v\n", awsRDSMySQL)

	// Example 6: AWS RDS PostgreSQL
	fmt.Println("\n=== AWS RDS PostgreSQL Config ===")
	awsRDSPostgres := database.CreateAWSRDSConfig(
		database.PostgreSQL,
		"your-rds-endpoint.region.rds.amazonaws.com",
		"your_username",
		"your_password",
		"your_database",
		"/path/to/rds-ca-2019-root.pem",
	)
	fmt.Printf("AWS RDS PostgreSQL config: %+v\n", awsRDSPostgres)

	// Example 7: Google Cloud SQL PostgreSQL
	fmt.Println("\n=== Google Cloud SQL PostgreSQL Config ===")
	gcpPostgres := database.CreateGoogleCloudSQLConfig(
		database.PostgreSQL,
		"your-instance-ip",
		"postgres",
		"your_password",
		"your_database",
		"/path/to/server-ca.pem",
		"/path/to/client-cert.pem",
		"/path/to/client-key.pem",
	)
	fmt.Printf("Google Cloud SQL PostgreSQL config: %+v\n", gcpPostgres)

	// Example 8: Using connection pool with cloud databases
	fmt.Println("\n=== Connection Pool Example ===")
	poolConfig := &database.ConnectionConfig{
		DefaultPath:     "test/data",
		MaxOpenConns:    10,
		MaxIdleConns:    5,
		ConnMaxLifetime: 3600000000000, // 1 hour in nanoseconds
	}

	// Add cloud database configurations
	dbConfigs := map[string]database.DatabaseConfig{
		"supabase":    supabaseManual,
		"planetscale": planetscaleManual,
	}

	// Create pool with database configurations
	poolWithDBs := database.NewConnectionPoolWithDatabases(poolConfig, dbConfigs)

	fmt.Printf("Connection pool created with %d database configurations\n", len(dbConfigs))
	fmt.Printf("Pool instance: %T\n", poolWithDBs)

	// Example of getting a connection (commented out since we don't have real credentials)
	/*
		db, err := poolWithDBs.GetConnection("supabase")
		if err != nil {
			log.Printf("Error connecting to Supabase: %v", err)
		} else {
			defer poolWithDBs.CloseConnection(db)
			fmt.Println("Successfully connected to Supabase!")
		}
	*/
}
