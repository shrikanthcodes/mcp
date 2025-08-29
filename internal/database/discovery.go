package database

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// DatabaseDiscovery automatically discovers local databases in development environments
// Implements safe scanning practices and follows security guidelines
type DatabaseDiscovery struct {
	scanners  map[string]DatabaseScanner
	mu        sync.RWMutex
	config    *DiscoveryConfig
	results   []DiscoveredDatabase
	auditLogger *AuditLogger
}

// DiscoveryConfig configures database discovery behavior
type DiscoveryConfig struct {
	EnableFileSystemScanning    bool          `yaml:"enable_filesystem_scanning"`    // Scan filesystem for DB files
	EnableNetworkScanning       bool          `yaml:"enable_network_scanning"`       // Scan network for DB services
	EnableProcessScanning       bool          `yaml:"enable_process_scanning"`       // Scan running processes
	EnableConfigFileScanning    bool          `yaml:"enable_config_file_scanning"`   // Scan config files for DB URIs
	EnableEnvironmentScanning   bool          `yaml:"enable_environment_scanning"`   // Scan environment variables
	
	// Security settings
	OnlyDevelopmentMode         bool          `yaml:"only_development_mode"`         // Only run in dev mode
	RequireExplicitEnable       bool          `yaml:"require_explicit_enable"`       // Require explicit enabling
	RestrictToLocalhost         bool          `yaml:"restrict_to_localhost"`         // Only scan localhost
	MaxScanTime                 time.Duration `yaml:"max_scan_time"`                 // Maximum scan duration
	
	// Filesystem settings
	ScanPaths                   []string      `yaml:"scan_paths"`                    // Paths to scan
	ExcludePaths                []string      `yaml:"exclude_paths"`                 // Paths to exclude
	FileExtensions              []string      `yaml:"file_extensions"`               // DB file extensions to look for
	MaxFileSize                 int64         `yaml:"max_file_size"`                 // Max file size to scan
	
	// Network settings
	PortRanges                  []PortRange   `yaml:"port_ranges"`                   // Port ranges to scan
	NetworkInterfaces           []string      `yaml:"network_interfaces"`            // Network interfaces to scan
	ConnectionTimeout           time.Duration `yaml:"connection_timeout"`            // Network connection timeout
	
	// Process settings
	ProcessNamePatterns         []string      `yaml:"process_name_patterns"`         // Process names to look for
	
	// Config file settings
	ConfigFilePatterns          []string      `yaml:"config_file_patterns"`          // Config file patterns
	URIPatterns                 []string      `yaml:"uri_patterns"`                  // URI patterns to extract
	
	// Environment settings
	EnvironmentVariablePatterns []string      `yaml:"environment_variable_patterns"` // Env var patterns
	
	// Output settings
	EnableAutoConfiguration     bool          `yaml:"enable_auto_configuration"`     // Automatically configure found DBs
	CreateBackupConfigs         bool          `yaml:"create_backup_configs"`         // Backup existing configs
	OutputFormat                string        `yaml:"output_format"`                 // json, yaml, toml
}

// PortRange represents a range of ports to scan
type PortRange struct {
	Start int `yaml:"start"`
	End   int `yaml:"end"`
}

// DiscoveredDatabase represents a discovered database
type DiscoveredDatabase struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	Type             DatabaseType           `json:"type"`
	Provider         ProviderType           `json:"provider"`
	Location         DatabaseLocation       `json:"location"`
	ConnectionURL    string                 `json:"connection_url,omitempty"`
	Host             string                 `json:"host,omitempty"`
	Port             int                    `json:"port,omitempty"`
	Path             string                 `json:"path,omitempty"`
	Version          string                 `json:"version,omitempty"`
	Status           DiscoveryStatus        `json:"status"`
	Confidence       float64                `json:"confidence"`        // 0.0 - 1.0 confidence score
	DiscoveryMethod  DiscoveryMethod        `json:"discovery_method"`
	DiscoveryDetails map[string]interface{} `json:"discovery_details"`
	Security         SecurityAssessment     `json:"security"`
	CreatedAt        time.Time              `json:"created_at"`
	LastSeen         time.Time              `json:"last_seen"`
	Metadata         map[string]string      `json:"metadata,omitempty"`
}

// DatabaseLocation represents where a database is located
type DatabaseLocation string

const (
	LocationLocal     DatabaseLocation = "local"
	LocationNetwork   DatabaseLocation = "network"
	LocationContainer DatabaseLocation = "container"
	LocationCloud     DatabaseLocation = "cloud"
	LocationProcess   DatabaseLocation = "process"
)

// DiscoveryStatus represents the status of discovery
type DiscoveryStatus string

const (
	StatusDiscovered    DiscoveryStatus = "discovered"
	StatusVerified      DiscoveryStatus = "verified"
	StatusConnectable   DiscoveryStatus = "connectable"
	StatusInaccessible  DiscoveryStatus = "inaccessible"
	StatusError         DiscoveryStatus = "error"
)

// DiscoveryMethod represents how a database was discovered
type DiscoveryMethod string

const (
	MethodFilesystem    DiscoveryMethod = "filesystem"
	MethodNetwork       DiscoveryMethod = "network"
	MethodProcess       DiscoveryMethod = "process"
	MethodConfigFile    DiscoveryMethod = "config_file"
	MethodEnvironment   DiscoveryMethod = "environment"
	MethodManual        DiscoveryMethod = "manual"
)

// SecurityAssessment represents basic security assessment
type SecurityAssessment struct {
	IsSecure          bool     `json:"is_secure"`
	SecurityIssues    []string `json:"security_issues,omitempty"`
	Recommendations   []string `json:"recommendations,omitempty"`
	RequiresAuth      bool     `json:"requires_auth"`
	HasDefaultCreds   bool     `json:"has_default_creds,omitempty"`
	IsPubliclyExposed bool     `json:"is_publicly_exposed,omitempty"`
}

// DatabaseScanner interface for different discovery methods
type DatabaseScanner interface {
	Scan(ctx context.Context, config *DiscoveryConfig) ([]DiscoveredDatabase, error)
	GetScannerType() DiscoveryMethod
	IsEnabled(config *DiscoveryConfig) bool
}

// DefaultDiscoveryConfig returns secure default discovery configuration
func DefaultDiscoveryConfig() *DiscoveryConfig {
	return &DiscoveryConfig{
		EnableFileSystemScanning:  true,
		EnableNetworkScanning:     false, // Disabled by default for security
		EnableProcessScanning:     true,
		EnableConfigFileScanning:  true,
		EnableEnvironmentScanning: true,
		
		// Security settings
		OnlyDevelopmentMode:   true,
		RequireExplicitEnable: true,
		RestrictToLocalhost:   true,
		MaxScanTime:          5 * time.Minute,
		
		// Filesystem settings
		ScanPaths: []string{
			"./",
			"../",
			os.Getenv("HOME"),
			"/tmp",
			"/var/lib",
		},
		ExcludePaths: []string{
			"/proc",
			"/sys",
			"/dev",
			"/.git",
			"/node_modules",
			"/.npm",
			"/.cache",
		},
		FileExtensions: []string{".db", ".sqlite", ".sqlite3", ".db3"},
		MaxFileSize:    100 * 1024 * 1024, // 100MB
		
		// Network settings
		PortRanges: []PortRange{
			{Start: 3306, End: 3306}, // MySQL
			{Start: 5432, End: 5432}, // PostgreSQL
			{Start: 27017, End: 27017}, // MongoDB
			{Start: 6379, End: 6379}, // Redis
		},
		NetworkInterfaces: []string{"127.0.0.1", "localhost"},
		ConnectionTimeout: 2 * time.Second,
		
		// Process settings
		ProcessNamePatterns: []string{
			"mysql", "mysqld", "postgres", "postgresql", "mongod", "redis-server",
			"sqlite", "sqlite3", "mariadb", "oracle", "sqlserver",
		},
		
		// Config file settings
		ConfigFilePatterns: []string{
			"*.conf", "*.config", "*.yaml", "*.yml", "*.json", "*.toml",
			"*.env", ".env*", "config/*", "conf/*",
		},
		URIPatterns: []string{
			`mysql://[^"'\s]+`,
			`postgresql://[^"'\s]+`,
			`mongodb://[^"'\s]+`,
			`sqlite://[^"'\s]+`,
			`redis://[^"'\s]+`,
		},
		
		// Environment settings
		EnvironmentVariablePatterns: []string{
			"DATABASE_URL", "DB_URL", "*_DATABASE_URL", "*_DB_URL",
			"MYSQL_*", "POSTGRES_*", "POSTGRESQL_*", "MONGO_*", "MONGODB_*",
		},
		
		// Output settings
		EnableAutoConfiguration: false, // Safe default
		CreateBackupConfigs:     true,
		OutputFormat:           "json",
	}
}

// NewDatabaseDiscovery creates a new database discovery service
func NewDatabaseDiscovery(auditLogger *AuditLogger, config *DiscoveryConfig) *DatabaseDiscovery {
	if config == nil {
		config = DefaultDiscoveryConfig()
	}

	dd := &DatabaseDiscovery{
		scanners:    make(map[string]DatabaseScanner),
		config:      config,
		results:     make([]DiscoveredDatabase, 0),
		auditLogger: auditLogger,
	}

	// Initialize scanners
	dd.initializeScanners()

	return dd
}

// initializeScanners initializes all available scanners
func (dd *DatabaseDiscovery) initializeScanners() {
	// Filesystem scanner
	dd.scanners[string(MethodFilesystem)] = &FilesystemScanner{}
	
	// Network scanner
	dd.scanners[string(MethodNetwork)] = &NetworkScanner{}
	
	// Process scanner
	dd.scanners[string(MethodProcess)] = &ProcessScanner{}
	
	// Config file scanner
	dd.scanners[string(MethodConfigFile)] = &ConfigFileScanner{}
	
	// Environment scanner
	dd.scanners[string(MethodEnvironment)] = &EnvironmentScanner{}
}

// DiscoverDatabases performs comprehensive database discovery
func (dd *DatabaseDiscovery) DiscoverDatabases(ctx context.Context) ([]DiscoveredDatabase, error) {
	dd.mu.Lock()
	defer dd.mu.Unlock()

	// Security checks
	if err := dd.validateDiscoveryRequest(); err != nil {
		return nil, fmt.Errorf("discovery validation failed: %w", err)
	}

	startTime := time.Now()
	var allResults []DiscoveredDatabase
	
	// Create context with timeout
	ctx, cancel := context.WithTimeout(ctx, dd.config.MaxScanTime)
	defer cancel()

	// Log discovery start
	dd.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventSystemInit,
		Timestamp:   time.Now(),
		Description: "Database discovery started",
		Details: map[string]interface{}{
			"config": dd.config,
		},
	})

	// Run enabled scanners
	for scannerName, scanner := range dd.scanners {
		if !scanner.IsEnabled(dd.config) {
			continue
		}

		scannerResults, err := scanner.Scan(ctx, dd.config)
		if err != nil {
			// Log error but continue with other scanners
			dd.auditLogger.LogEvent(AuditEvent{
				Type:        AuditEventError,
				Timestamp:   time.Now(),
				Description: fmt.Sprintf("Scanner %s failed", scannerName),
				Details: map[string]interface{}{
					"scanner": scannerName,
					"error":   err.Error(),
				},
			})
			continue
		}

		allResults = append(allResults, scannerResults...)
	}

	// Deduplicate and validate results
	finalResults := dd.deduplicateResults(allResults)
	finalResults = dd.validateResults(ctx, finalResults)

	// Store results
	dd.results = finalResults

	// Log discovery completion
	dd.auditLogger.LogEvent(AuditEvent{
		Type:        AuditEventSystemInit,
		Timestamp:   time.Now(),
		Description: "Database discovery completed",
		Details: map[string]interface{}{
			"duration_ms":       time.Since(startTime).Milliseconds(),
			"databases_found":   len(finalResults),
			"scanners_used":     len(dd.scanners),
		},
	})

	return finalResults, nil
}

// validateDiscoveryRequest validates the discovery request
func (dd *DatabaseDiscovery) validateDiscoveryRequest() error {
	// Check if discovery is explicitly enabled
	if dd.config.RequireExplicitEnable {
		envVar := os.Getenv("MCPDB_ENABLE_DISCOVERY")
		if envVar != "true" && envVar != "1" {
			return fmt.Errorf("discovery not explicitly enabled (set MCPDB_ENABLE_DISCOVERY=true)")
		}
	}

	// Check if we're in development mode
	if dd.config.OnlyDevelopmentMode {
		env := os.Getenv("ENVIRONMENT")
		if env != "" && env != "development" && env != "dev" && env != "local" {
			return fmt.Errorf("discovery only allowed in development mode")
		}
	}

	return nil
}

// deduplicateResults removes duplicate discoveries
func (dd *DatabaseDiscovery) deduplicateResults(results []DiscoveredDatabase) []DiscoveredDatabase {
	seen := make(map[string]bool)
	var unique []DiscoveredDatabase

	for _, result := range results {
		// Create a unique key based on type, host, port, and path
		key := fmt.Sprintf("%s:%s:%d:%s", result.Type, result.Host, result.Port, result.Path)
		
		if !seen[key] {
			seen[key] = true
			unique = append(unique, result)
		}
	}

	return unique
}

// validateResults validates discovered databases
func (dd *DatabaseDiscovery) validateResults(ctx context.Context, results []DiscoveredDatabase) []DiscoveredDatabase {
	var validated []DiscoveredDatabase

	for _, result := range results {
		// Perform basic security assessment
		result.Security = dd.assessSecurity(result)
		
		// Try to verify connectivity
		if dd.verifyConnectivity(ctx, &result) {
			result.Status = StatusConnectable
		} else {
			result.Status = StatusDiscovered
		}

		validated = append(validated, result)
	}

	return validated
}

// assessSecurity performs basic security assessment
func (dd *DatabaseDiscovery) assessSecurity(db DiscoveredDatabase) SecurityAssessment {
	assessment := SecurityAssessment{
		IsSecure:        true,
		SecurityIssues:  []string{},
		Recommendations: []string{},
		RequiresAuth:    true,
	}

	// Check for common security issues
	if db.Host == "0.0.0.0" || db.Host == "::" {
		assessment.IsSecure = false
		assessment.IsPubliclyExposed = true
		assessment.SecurityIssues = append(assessment.SecurityIssues, "Database bound to all interfaces")
		assessment.Recommendations = append(assessment.Recommendations, "Bind to localhost only")
	}

	// Check for default ports on non-localhost
	if db.Host != "127.0.0.1" && db.Host != "localhost" {
		commonPorts := map[int]string{
			3306:  "MySQL",
			5432:  "PostgreSQL", 
			27017: "MongoDB",
			6379:  "Redis",
		}
		
		if dbType, isCommon := commonPorts[db.Port]; isCommon {
			assessment.SecurityIssues = append(assessment.SecurityIssues, 
				fmt.Sprintf("%s running on default port %d", dbType, db.Port))
			assessment.Recommendations = append(assessment.Recommendations, "Change default port")
		}
	}

	// SQLite files in public directories
	if db.Type == SQLite && strings.Contains(db.Path, "/tmp/") {
		assessment.IsSecure = false
		assessment.SecurityIssues = append(assessment.SecurityIssues, "SQLite database in public tmp directory")
		assessment.Recommendations = append(assessment.Recommendations, "Move database to secure location")
	}

	return assessment
}

// verifyConnectivity attempts to verify database connectivity
func (dd *DatabaseDiscovery) verifyConnectivity(ctx context.Context, db *DiscoveredDatabase) bool {
	if db.Location == LocationLocal && db.Type == SQLite {
		// For SQLite, just check if file exists and is readable
		if db.Path != "" {
			if _, err := os.Stat(db.Path); err == nil {
				return true
			}
		}
		return false
	}

	if db.Host != "" && db.Port > 0 {
		// For network databases, try TCP connection
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", db.Host, db.Port), dd.config.ConnectionTimeout)
		if err == nil {
			conn.Close()
			return true
		}
	}

	return false
}

// FilesystemScanner scans the filesystem for database files
type FilesystemScanner struct{}

func (fs *FilesystemScanner) Scan(ctx context.Context, config *DiscoveryConfig) ([]DiscoveredDatabase, error) {
	var results []DiscoveredDatabase

	for _, scanPath := range config.ScanPaths {
		// Expand home directory
		if strings.HasPrefix(scanPath, "~/") {
			scanPath = filepath.Join(os.Getenv("HOME"), scanPath[2:])
		}

		// Walk the directory
		err := filepath.Walk(scanPath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil // Continue on errors
			}

			// Check context for cancellation
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			// Skip excluded paths
			for _, excludePath := range config.ExcludePaths {
				if strings.Contains(path, excludePath) {
					if info.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
			}

			// Skip directories and large files
			if info.IsDir() || info.Size() > config.MaxFileSize {
				return nil
			}

			// Check file extension
			for _, ext := range config.FileExtensions {
				if strings.HasSuffix(strings.ToLower(path), ext) {
					db := DiscoveredDatabase{
						ID:              fmt.Sprintf("fs_%s", filepath.Base(path)),
						Name:            filepath.Base(path),
						Type:            SQLite, // Assume SQLite for file-based discovery
						Provider:        ProviderLocal,
						Location:        LocationLocal,
						Path:            path,
						Status:          StatusDiscovered,
						Confidence:      0.8, // High confidence for file extension match
						DiscoveryMethod: MethodFilesystem,
						DiscoveryDetails: map[string]interface{}{
							"file_size":     info.Size(),
							"file_mode":     info.Mode().String(),
							"modified_time": info.ModTime(),
						},
						CreatedAt: time.Now(),
						LastSeen:  time.Now(),
					}

					results = append(results, db)
					break
				}
			}

			return nil
		})

		if err != nil && err != ctx.Err() {
			// Log error but continue with other paths
			continue
		}
	}

	return results, nil
}

func (fs *FilesystemScanner) GetScannerType() DiscoveryMethod {
	return MethodFilesystem
}

func (fs *FilesystemScanner) IsEnabled(config *DiscoveryConfig) bool {
	return config.EnableFileSystemScanning
}

// NetworkScanner scans the network for database services
type NetworkScanner struct{}

func (ns *NetworkScanner) Scan(ctx context.Context, config *DiscoveryConfig) ([]DiscoveredDatabase, error) {
	if !config.EnableNetworkScanning {
		return nil, nil
	}

	var results []DiscoveredDatabase

	for _, iface := range config.NetworkInterfaces {
		for _, portRange := range config.PortRanges {
			for port := portRange.Start; port <= portRange.End; port++ {
				select {
				case <-ctx.Done():
					return results, ctx.Err()
				default:
				}

				// Try to connect to the port
				conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", iface, port), config.ConnectionTimeout)
				if err != nil {
					continue // Port not open
				}
				conn.Close()

				// Determine database type by port
				dbType := ns.detectDatabaseType(port)
				providerType := ProviderLocal

				db := DiscoveredDatabase{
					ID:              fmt.Sprintf("net_%s_%d", iface, port),
					Name:            fmt.Sprintf("%s_%d", dbType, port),
					Type:            dbType,
					Provider:        providerType,
					Location:        LocationNetwork,
					Host:            iface,
					Port:            port,
					Status:          StatusDiscovered,
					Confidence:      0.6, // Medium confidence for port-based detection
					DiscoveryMethod: MethodNetwork,
					DiscoveryDetails: map[string]interface{}{
						"port_scan": true,
					},
					CreatedAt: time.Now(),
					LastSeen:  time.Now(),
				}

				results = append(results, db)
			}
		}
	}

	return results, nil
}

func (ns *NetworkScanner) detectDatabaseType(port int) DatabaseType {
	portMap := map[int]DatabaseType{
		3306:  MySQL,
		5432:  PostgreSQL,
		27017: "mongodb",
		6379:  "redis",
	}

	if dbType, exists := portMap[port]; exists {
		return dbType
	}

	return "unknown"
}

func (ns *NetworkScanner) GetScannerType() DiscoveryMethod {
	return MethodNetwork
}

func (ns *NetworkScanner) IsEnabled(config *DiscoveryConfig) bool {
	return config.EnableNetworkScanning
}

// ProcessScanner scans running processes for database services
type ProcessScanner struct{}

func (ps *ProcessScanner) Scan(ctx context.Context, config *DiscoveryConfig) ([]DiscoveredDatabase, error) {
	var results []DiscoveredDatabase

	// This is a simplified implementation
	// In production, use proper process scanning libraries
	
	return results, nil
}

func (ps *ProcessScanner) GetScannerType() DiscoveryMethod {
	return MethodProcess
}

func (ps *ProcessScanner) IsEnabled(config *DiscoveryConfig) bool {
	return config.EnableProcessScanning
}

// ConfigFileScanner scans configuration files for database URIs
type ConfigFileScanner struct{}

func (cs *ConfigFileScanner) Scan(ctx context.Context, config *DiscoveryConfig) ([]DiscoveredDatabase, error) {
	var results []DiscoveredDatabase

	for _, scanPath := range config.ScanPaths {
		err := filepath.Walk(scanPath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			// Skip excluded paths and directories
			for _, excludePath := range config.ExcludePaths {
				if strings.Contains(path, excludePath) {
					if info.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
			}

			if info.IsDir() {
				return nil
			}

			// Check if file matches config patterns
			matched := false
			for _, pattern := range config.ConfigFilePatterns {
				if matched, _ = filepath.Match(pattern, filepath.Base(path)); matched {
					break
				}
			}

			if !matched {
				return nil
			}

			// Read and scan file for database URIs
			found := cs.scanFileForURIs(path, config.URIPatterns)
			results = append(results, found...)

			return nil
		})

		if err != nil && err != ctx.Err() {
			continue
		}
	}

	return results, nil
}

func (cs *ConfigFileScanner) scanFileForURIs(filePath string, patterns []string) []DiscoveredDatabase {
	var results []DiscoveredDatabase

	file, err := os.Open(filePath)
	if err != nil {
		return results
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		for _, pattern := range patterns {
			regex, err := regexp.Compile(pattern)
			if err != nil {
				continue
			}

			matches := regex.FindAllString(line, -1)
			for _, match := range matches {
				db := cs.parseConnectionString(match)
				db.ID = fmt.Sprintf("config_%s_%d", filepath.Base(filePath), lineNum)
				db.DiscoveryMethod = MethodConfigFile
				db.DiscoveryDetails = map[string]interface{}{
					"config_file":  filePath,
					"line_number": lineNum,
					"matched_pattern": pattern,
				}
				db.CreatedAt = time.Now()
				db.LastSeen = time.Now()
				db.Confidence = 0.9 // High confidence for config file URIs

				results = append(results, db)
			}
		}
	}

	return results
}

func (cs *ConfigFileScanner) parseConnectionString(connStr string) DiscoveredDatabase {
	// Simplified connection string parsing
	// In production, use proper URI parsing libraries
	
	db := DiscoveredDatabase{
		Status:   StatusDiscovered,
		Location: LocationNetwork,
		Provider: ProviderLocal,
	}

	if strings.HasPrefix(connStr, "mysql://") {
		db.Type = MySQL
		db.Name = "MySQL Database"
	} else if strings.HasPrefix(connStr, "postgresql://") {
		db.Type = PostgreSQL
		db.Name = "PostgreSQL Database"
	} else if strings.HasPrefix(connStr, "mongodb://") {
		db.Type = "mongodb"
		db.Name = "MongoDB Database"
	} else if strings.HasPrefix(connStr, "sqlite://") {
		db.Type = SQLite
		db.Location = LocationLocal
		db.Name = "SQLite Database"
	}

	db.ConnectionURL = connStr
	return db
}

func (cs *ConfigFileScanner) GetScannerType() DiscoveryMethod {
	return MethodConfigFile
}

func (cs *ConfigFileScanner) IsEnabled(config *DiscoveryConfig) bool {
	return config.EnableConfigFileScanning
}

// EnvironmentScanner scans environment variables for database URIs
type EnvironmentScanner struct{}

func (es *EnvironmentScanner) Scan(ctx context.Context, config *DiscoveryConfig) ([]DiscoveredDatabase, error) {
	var results []DiscoveredDatabase

	// Get all environment variables
	environ := os.Environ()

	for _, envVar := range environ {
		parts := strings.SplitN(envVar, "=", 2)
		if len(parts) != 2 {
			continue
		}

		envName := parts[0]
		envValue := parts[1]

		// Check if env var name matches patterns
		matched := false
		for _, pattern := range config.EnvironmentVariablePatterns {
			if matched, _ = filepath.Match(pattern, envName); matched {
				break
			}
		}

		if !matched {
			continue
		}

		// Check if value looks like a database URI
		for _, uriPattern := range config.URIPatterns {
			regex, err := regexp.Compile(uriPattern)
			if err != nil {
				continue
			}

			if regex.MatchString(envValue) {
				db := es.parseConnectionString(envValue)
				db.ID = fmt.Sprintf("env_%s", envName)
				db.DiscoveryMethod = MethodEnvironment
				db.DiscoveryDetails = map[string]interface{}{
					"environment_variable": envName,
				}
				db.CreatedAt = time.Now()
				db.LastSeen = time.Now()
				db.Confidence = 0.9 // High confidence for env vars

				results = append(results, db)
				break
			}
		}
	}

	return results, nil
}

func (es *EnvironmentScanner) parseConnectionString(connStr string) DiscoveredDatabase {
	// Reuse the same parsing logic as ConfigFileScanner
	cs := &ConfigFileScanner{}
	return cs.parseConnectionString(connStr)
}

func (es *EnvironmentScanner) GetScannerType() DiscoveryMethod {
	return MethodEnvironment
}

func (es *EnvironmentScanner) IsEnabled(config *DiscoveryConfig) bool {
	return config.EnableEnvironmentScanning
}

// GetDiscoveredDatabases returns all discovered databases
func (dd *DatabaseDiscovery) GetDiscoveredDatabases() []DiscoveredDatabase {
	dd.mu.RLock()
	defer dd.mu.RUnlock()
	
	// Return a copy to prevent external modification
	result := make([]DiscoveredDatabase, len(dd.results))
	copy(result, dd.results)
	
	return result
}

// GetDiscoveredDatabasesByType returns discovered databases filtered by type
func (dd *DatabaseDiscovery) GetDiscoveredDatabasesByType(dbType DatabaseType) []DiscoveredDatabase {
	dd.mu.RLock()
	defer dd.mu.RUnlock()
	
	var filtered []DiscoveredDatabase
	for _, db := range dd.results {
		if db.Type == dbType {
			filtered = append(filtered, db)
		}
	}
	
	return filtered
}

// GenerateConfigFromDiscovery generates MCPDB configuration from discovered databases
func (dd *DatabaseDiscovery) GenerateConfigFromDiscovery(selectedIDs []string) (*DatabaseManagerConfig, error) {
	dd.mu.RLock()
	defer dd.mu.RUnlock()

	config := &DatabaseManagerConfig{
		Providers: []ProviderConfig{},
	}

	for _, db := range dd.results {
		// Skip if not in selected list (if provided)
		if len(selectedIDs) > 0 {
			selected := false
			for _, id := range selectedIDs {
				if db.ID == id {
					selected = true
					break
				}
			}
			if !selected {
				continue
			}
		}

		// Skip inaccessible databases
		if db.Status == StatusInaccessible || db.Status == StatusError {
			continue
		}

		providerConfig := ProviderConfig{
			Name:         db.Name,
			Provider:     db.Provider,
			DatabaseType: db.Type,
		}

		if db.ConnectionURL != "" {
			providerConfig.ConnectionURL = db.ConnectionURL
		} else {
			providerConfig.Host = db.Host
			providerConfig.Port = db.Port
			providerConfig.Path = db.Path
		}

		// Set default connection pool settings
		providerConfig.MaxOpenConns = 10
		providerConfig.MaxIdleConns = 5
		providerConfig.ConnMaxLifetime = 5 * time.Minute

		config.Providers = append(config.Providers, providerConfig)
	}

	return config, nil
}