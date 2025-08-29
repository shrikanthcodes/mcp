package wizard

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
)

// AutoDetector provides automatic detection of database configurations
type AutoDetector struct{}

// NewAutoDetector creates a new auto detector
func NewAutoDetector() *AutoDetector {
	return &AutoDetector{}
}

// DetectionResult holds the result of automatic detection
type DetectionResult struct {
	DatabasesFound []DatabaseInfo `json:"databases_found"`
	Suggestions    []string       `json:"suggestions"`
	Confidence     float64        `json:"confidence"` // 0.0 to 1.0
}

// DatabaseInfo holds information about a detected database
type DatabaseInfo struct {
	Name           string                   `json:"name"`
	Type           database.DatabaseType    `json:"type"`
	Provider       database.ProviderType    `json:"provider"`
	Path           string                   `json:"path,omitempty"`
	Host           string                   `json:"host,omitempty"`
	Port           int                      `json:"port,omitempty"`
	Confidence     float64                  `json:"confidence"`
	DetectionMethod string                  `json:"detection_method"`
	Suggestions    []string                 `json:"suggestions,omitempty"`
}

// ScanEnvironment scans the environment for databases
func (ad *AutoDetector) ScanEnvironment() (*DetectionResult, error) {
	result := &DetectionResult{
		DatabasesFound: []DatabaseInfo{},
		Suggestions:    []string{},
	}

	// 1. Scan for SQLite files
	sqliteDBs := ad.scanForSQLiteFiles()
	result.DatabasesFound = append(result.DatabasesFound, sqliteDBs...)

	// 2. Scan for local database services
	localServices := ad.scanForLocalServices()
	result.DatabasesFound = append(result.DatabasesFound, localServices...)

	// 3. Scan environment variables for cloud database URLs
	cloudDBs := ad.scanEnvironmentVariables()
	result.DatabasesFound = append(result.DatabasesFound, cloudDBs...)

	// 4. Scan for existing config files
	configDBs := ad.scanForExistingConfigs()
	result.DatabasesFound = append(result.DatabasesFound, configDBs...)

	// Generate suggestions based on findings
	result.Suggestions = ad.generateSuggestions(result.DatabasesFound)

	// Calculate overall confidence
	result.Confidence = ad.calculateOverallConfidence(result.DatabasesFound)

	return result, nil
}

// scanForSQLiteFiles looks for SQLite database files in common locations
func (ad *AutoDetector) scanForSQLiteFiles() []DatabaseInfo {
	var databases []DatabaseInfo

	// Common locations to check for SQLite files
	searchPaths := []string{
		".", "./data", "./db", "./database", "./databases", 
		"./storage", "./var", "./tmp",
		"~/Documents", "~/Desktop", "~/Downloads",
	}

	for _, searchPath := range searchPaths {
		// Expand home directory
		if strings.HasPrefix(searchPath, "~/") {
			home, err := os.UserHomeDir()
			if err == nil {
				searchPath = filepath.Join(home, searchPath[2:])
			}
		}

		// Skip if path doesn't exist
		if _, err := os.Stat(searchPath); os.IsNotExist(err) {
			continue
		}

		// Walk directory looking for .db files
		filepath.Walk(searchPath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil // Continue despite errors
			}

			// Skip directories and non-.db files
			if info.IsDir() || !strings.HasSuffix(strings.ToLower(path), ".db") {
				return nil
			}

			// Skip very small files (likely not real databases)
			if info.Size() < 1024 {
				return nil
			}

			// Try to determine if it's a real SQLite database
			confidence := ad.verifySQLiteFile(path)
			if confidence > 0.3 {
				name := strings.TrimSuffix(filepath.Base(path), ".db")
				
				db := DatabaseInfo{
					Name:            name,
					Type:            database.SQLite,
					Provider:        database.ProviderLocal,
					Path:            path,
					Confidence:      confidence,
					DetectionMethod: "file_scan",
					Suggestions: []string{
						fmt.Sprintf("Found SQLite database: %s", path),
						"Consider using this existing database",
					},
				}
				databases = append(databases, db)
			}

			return nil
		})
	}

	return databases
}

// scanForLocalServices checks for local database services running on common ports
func (ad *AutoDetector) scanForLocalServices() []DatabaseInfo {
	var databases []DatabaseInfo

	// Common database ports to check
	services := map[int]database.DatabaseType{
		3306: database.MySQL,     // MySQL
		5432: database.PostgreSQL, // PostgreSQL
		27017: "mongodb",          // MongoDB
	}

	for port, dbType := range services {
		if ad.isPortOpen("localhost", port) {
			confidence := 0.8 // High confidence if service is responding
			
			db := DatabaseInfo{
				Name:            fmt.Sprintf("local-%s", string(dbType)),
				Type:            dbType,
				Provider:        database.ProviderLocal,
				Host:            "localhost",
				Port:            port,
				Confidence:      confidence,
				DetectionMethod: "port_scan",
				Suggestions: []string{
					fmt.Sprintf("Found %s service running on localhost:%d", dbType, port),
					"You can connect to this local database",
				},
			}

			// Add database type specific suggestions
			switch dbType {
			case database.MySQL:
				db.Suggestions = append(db.Suggestions, 
					"Default username is usually 'root'",
					"Try connecting without a password first")
			case database.PostgreSQL:
				db.Suggestions = append(db.Suggestions,
					"Default username is usually 'postgres'",
					"Default database name is usually 'postgres'")
			}

			databases = append(databases, db)
		}
	}

	return databases
}

// scanEnvironmentVariables looks for database connection URLs in environment variables
func (ad *AutoDetector) scanEnvironmentVariables() []DatabaseInfo {
	var databases []DatabaseInfo

	// Common environment variable names that might contain database URLs
	envVars := []string{
		"DATABASE_URL", "DB_URL", "POSTGRES_URL", "MYSQL_URL",
		"SUPABASE_URL", "PLANETSCALE_URL", "MONGODB_URL",
		"DATABASE_CONNECTION_STRING", "CONNECTION_STRING",
	}

	for _, envVar := range envVars {
		value := os.Getenv(envVar)
		if value == "" {
			continue
		}

		// Try to parse the connection URL
		if provider, dbType, err := database.DetectProviderFromURL(value); err == nil {
			db := DatabaseInfo{
				Name:            strings.ToLower(envVar),
				Type:            dbType,
				Provider:        provider,
				Confidence:      0.9, // High confidence for environment variables
				DetectionMethod: "environment_variable",
				Suggestions: []string{
					fmt.Sprintf("Found %s connection URL in %s", provider, envVar),
					"This appears to be ready for use",
				},
			}
			databases = append(databases, db)
		}
	}

	return databases
}

// scanForExistingConfigs looks for existing database configuration files
func (ad *AutoDetector) scanForExistingConfigs() []DatabaseInfo {
	var databases []DatabaseInfo

	// Common config file locations and names
	configPaths := []string{
		"./config.yaml", "./config.yml",
		"./mcpdb.yaml", "./mcpdb.yml",
		"./database.yaml", "./database.yml",
		"./config/config.yaml", "./config/mcpdb.yaml",
		"./.env",
	}

	for _, configPath := range configPaths {
		if _, err := os.Stat(configPath); err == nil {
			// File exists, try to parse it
			parsedDBs := ad.parseConfigFile(configPath)
			databases = append(databases, parsedDBs...)
		}
	}

	return databases
}

// verifySQLiteFile checks if a file is likely a SQLite database
func (ad *AutoDetector) verifySQLiteFile(path string) float64 {
	file, err := os.Open(path)
	if err != nil {
		return 0.0
	}
	defer file.Close()

	// Read first 16 bytes to check for SQLite file header
	header := make([]byte, 16)
	n, err := file.Read(header)
	if err != nil || n < 16 {
		return 0.0
	}

	// SQLite files start with "SQLite format 3\000"
	sqliteHeader := "SQLite format 3\x00"
	if string(header) == sqliteHeader {
		return 0.9 // High confidence
	}

	// Check for other indicators
	headerStr := string(header)
	if strings.Contains(headerStr, "SQLite") {
		return 0.7 // Medium-high confidence
	}

	// Check file extension and size as fallback
	if strings.HasSuffix(strings.ToLower(path), ".db") {
		info, err := os.Stat(path)
		if err == nil && info.Size() > 1024 {
			return 0.5 // Medium confidence
		}
	}

	return 0.1 // Very low confidence
}

// isPortOpen checks if a TCP port is open
func (ad *AutoDetector) isPortOpen(host string, port int) bool {
	timeout := time.Second * 2
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)), timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	return true
}

// parseConfigFile attempts to parse database information from config files
func (ad *AutoDetector) parseConfigFile(path string) []DatabaseInfo {
	var databases []DatabaseInfo

	// This is a simplified parser - in a real implementation,
	// you'd want to properly parse YAML/JSON files
	content, err := os.ReadFile(path)
	if err != nil {
		return databases
	}

	contentStr := strings.ToLower(string(content))
	
	// Look for database-related configuration
	if strings.Contains(contentStr, "database") || 
	   strings.Contains(contentStr, "mysql") ||
	   strings.Contains(contentStr, "postgres") ||
	   strings.Contains(contentStr, "sqlite") {
		
		db := DatabaseInfo{
			Name:            "config-detected",
			Type:            "", // Would need proper parsing to determine
			Provider:        "", // Would need proper parsing to determine
			Confidence:      0.6,
			DetectionMethod: "config_file_scan",
			Suggestions: []string{
				fmt.Sprintf("Found database configuration in %s", path),
				"Review and import this existing configuration",
			},
		}
		databases = append(databases, db)
	}

	return databases
}

// generateSuggestions creates helpful suggestions based on detected databases
func (ad *AutoDetector) generateSuggestions(databases []DatabaseInfo) []string {
	var suggestions []string

	if len(databases) == 0 {
		suggestions = append(suggestions,
			"No existing databases detected",
			"Consider starting with a local SQLite database for simplicity",
			"Use the quick setup option for fastest configuration",
		)
		return suggestions
	}

	// Count databases by type
	typeCounts := make(map[database.DatabaseType]int)
	providerCounts := make(map[database.ProviderType]int)
	
	for _, db := range databases {
		typeCounts[db.Type]++
		providerCounts[db.Provider]++
	}

	// Generate suggestions based on findings
	if typeCounts[database.SQLite] > 0 {
		suggestions = append(suggestions,
			"SQLite databases found - these are great for development and testing",
		)
	}

	if typeCounts[database.MySQL] > 0 || typeCounts[database.PostgreSQL] > 0 {
		suggestions = append(suggestions,
			"Local database services detected - these are good for production-like development",
		)
	}

	if providerCounts[database.ProviderSupabase] > 0 || 
	   providerCounts[database.ProviderPlanetScale] > 0 ||
	   providerCounts[database.ProviderAWSRDS] > 0 ||
	   providerCounts[database.ProviderGoogleCloud] > 0 {
		suggestions = append(suggestions,
			"Cloud database configurations detected - these provide scalability and managed services",
		)
	}

	// Priority suggestions
	highConfidenceDBs := []DatabaseInfo{}
	for _, db := range databases {
		if db.Confidence > 0.7 {
			highConfidenceDBs = append(highConfidenceDBs, db)
		}
	}

	if len(highConfidenceDBs) > 0 {
		suggestions = append([]string{
			"High-confidence database configurations found - these are likely ready to use",
		}, suggestions...)
	}

	return suggestions
}

// calculateOverallConfidence calculates an overall confidence score
func (ad *AutoDetector) calculateOverallConfidence(databases []DatabaseInfo) float64 {
	if len(databases) == 0 {
		return 0.0
	}

	total := 0.0
	for _, db := range databases {
		total += db.Confidence
	}

	return total / float64(len(databases))
}

// SmartSetup performs intelligent setup based on environment detection
func (ad *AutoDetector) SmartSetup() (*ConfigurationResult, error) {
	detection, err := ad.ScanEnvironment()
	if err != nil {
		return nil, fmt.Errorf("failed to scan environment: %w", err)
	}

	// If we have high confidence databases, present them to user
	if detection.Confidence > 0.7 && len(detection.DatabasesFound) > 0 {
		fmt.Println("🔍 Smart Setup - Databases Detected!")
		fmt.Println("=====================================")
		fmt.Printf("Found %d database(s) with %.0f%% confidence\n\n", 
			len(detection.DatabasesFound), detection.Confidence*100)

		// Show detected databases
		for i, db := range detection.DatabasesFound {
			fmt.Printf("%d. %s (%s)\n", i+1, db.Name, db.Type)
			fmt.Printf("   Provider: %s\n", db.Provider)
			fmt.Printf("   Confidence: %.0f%%\n", db.Confidence*100)
			if db.Path != "" {
				fmt.Printf("   Path: %s\n", db.Path)
			}
			if db.Host != "" {
				fmt.Printf("   Host: %s:%d\n", db.Host, db.Port)
			}
			fmt.Println()
		}

		// Let user choose
		wizard := NewConfigurationWizard()
		choice := wizard.getUserInput("Select a database to configure (1-N), or press Enter to skip: ")
		
		if choice != "" {
			// Parse choice and configure selected database
			// This would involve converting DatabaseInfo to ProviderConfig
			// For now, we'll fall back to manual configuration
		}
	}

	// Fall back to regular setup
	fmt.Println("Proceeding with guided setup...")
	wizard := NewConfigurationWizard()
	return wizard.RunInteractiveSetup()
}

// CreateConfigFromDetection creates a provider config from detected database info
func (ad *AutoDetector) CreateConfigFromDetection(dbInfo DatabaseInfo, name string) database.ProviderConfig {
	config := database.ProviderConfig{
		Name:            name,
		Provider:        dbInfo.Provider,
		DatabaseType:    dbInfo.Type,
		Path:            dbInfo.Path,
		Host:            dbInfo.Host,
		Port:            dbInfo.Port,
		MaxOpenConns:    25,
		MaxIdleConns:    10,
		ConnMaxLifetime: 5 * time.Minute,
	}

	// Set reasonable defaults based on detected type
	switch dbInfo.Type {
	case database.SQLite:
		config.SSL = false
		config.EnabledFeatures = []database.DatabaseFeature{
			database.FeatureTransactions,
			database.FeatureFullTextSearch,
		}
	case database.MySQL:
		config.SSL = dbInfo.Provider != database.ProviderLocal
		config.EnabledFeatures = []database.DatabaseFeature{
			database.FeatureTransactions,
			database.FeatureStoredProcedures,
		}
	case database.PostgreSQL:
		config.SSL = dbInfo.Provider != database.ProviderLocal
		if config.SSL {
			config.SSLMode = "require"
		} else {
			config.SSLMode = "disable"
		}
		config.EnabledFeatures = []database.DatabaseFeature{
			database.FeatureTransactions,
			database.FeatureStoredProcedures,
			database.FeatureFullTextSearch,
		}
	}

	return config
}