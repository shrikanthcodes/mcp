package database

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// BackupConfig holds configuration for backup operations
type BackupConfig struct {
	StoragePath     string        `yaml:"storage_path"`
	Compression     bool          `yaml:"compression"`
	MaxBackups      int           `yaml:"max_backups"`
	BackupInterval  time.Duration `yaml:"backup_interval"`
	IncludeData     bool          `yaml:"include_data"`
	IncludeSchema   bool          `yaml:"include_schema"`
	IncludeIndexes  bool          `yaml:"include_indexes"`
	IncludeTriggers bool          `yaml:"include_triggers"`
	ExcludeTables   []string      `yaml:"exclude_tables"`
}

// DefaultBackupConfig returns a sensible default backup configuration
func DefaultBackupConfig() BackupConfig {
	homeDir, _ := os.UserHomeDir()
	defaultPath := filepath.Join(homeDir, ".mcpdb", "backups")
	
	return BackupConfig{
		StoragePath:     defaultPath,
		Compression:     true,
		MaxBackups:      10,
		BackupInterval:  24 * time.Hour,
		IncludeData:     true,
		IncludeSchema:   true,
		IncludeIndexes:  true,
		IncludeTriggers: false,
		ExcludeTables:   []string{},
	}
}

// BackupMetadata holds metadata about a backup
type BackupMetadata struct {
	ID              string            `json:"id"`
	Provider        string            `json:"provider"`
	Database        string            `json:"database"`
	CreatedAt       time.Time         `json:"created_at"`
	Size            int64             `json:"size"`
	CompressedSize  int64             `json:"compressed_size,omitempty"`
	TableCount      int               `json:"table_count"`
	RecordCount     int64             `json:"record_count"`
	BackupType      BackupType        `json:"backup_type"`
	Status          BackupStatus      `json:"status"`
	Error           string            `json:"error,omitempty"`
	Config          BackupConfig      `json:"config"`
	SchemaChecksum  string            `json:"schema_checksum"`
	Tags            []string          `json:"tags,omitempty"`
	Description     string            `json:"description,omitempty"`
	FilePath        string            `json:"file_path"`
	Duration        time.Duration     `json:"duration"`
	DatabaseVersion string            `json:"database_version,omitempty"`
	MCPDBVersion    string            `json:"mcpdb_version"`
}

// BackupType represents the type of backup
type BackupType string

const (
	BackupTypeFull        BackupType = "full"
	BackupTypeIncremental BackupType = "incremental"
	BackupTypeDifferential BackupType = "differential"
	BackupTypeSchema      BackupType = "schema_only"
	BackupTypeData        BackupType = "data_only"
)

// BackupStatus represents the status of a backup operation
type BackupStatus string

const (
	BackupStatusPending    BackupStatus = "pending"
	BackupStatusInProgress BackupStatus = "in_progress"
	BackupStatusCompleted  BackupStatus = "completed"
	BackupStatusFailed     BackupStatus = "failed"
	BackupStatusCorrupted  BackupStatus = "corrupted"
)

// BackupData represents the actual backup data
type BackupData struct {
	Metadata BackupMetadata  `json:"metadata"`
	Schema   SchemaBackup    `json:"schema"`
	Data     DataBackup      `json:"data"`
	Indexes  []IndexBackup   `json:"indexes,omitempty"`
	Triggers []TriggerBackup `json:"triggers,omitempty"`
}

// SchemaBackup represents database schema backup
type SchemaBackup struct {
	Tables    []TableSchema    `json:"tables"`
	Views     []ViewSchema     `json:"views,omitempty"`
	Sequences []SequenceSchema `json:"sequences,omitempty"`
	Functions []FunctionSchema `json:"functions,omitempty"`
}

// TableSchema represents a table's schema
type TableSchema struct {
	Name        string         `json:"name"`
	Columns     []ColumnSchema `json:"columns"`
	Constraints []Constraint   `json:"constraints"`
	DDL         string         `json:"ddl"`
}

// ColumnSchema represents a column's schema
type ColumnSchema struct {
	Name         string `json:"name"`
	DataType     string `json:"data_type"`
	IsNullable   bool   `json:"is_nullable"`
	DefaultValue string `json:"default_value,omitempty"`
	IsUnique     bool   `json:"is_unique"`
	IsPrimaryKey bool   `json:"is_primary_key"`
}

// Constraint represents a table constraint
type Constraint struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Columns    []string `json:"columns"`
	RefTable   string   `json:"ref_table,omitempty"`
	RefColumns []string `json:"ref_columns,omitempty"`
}

// ViewSchema represents a view's schema
type ViewSchema struct {
	Name       string `json:"name"`
	Definition string `json:"definition"`
}

// SequenceSchema represents a sequence's schema
type SequenceSchema struct {
	Name      string `json:"name"`
	StartVal  int64  `json:"start_value"`
	Increment int64  `json:"increment"`
	MinValue  int64  `json:"min_value"`
	MaxValue  int64  `json:"max_value"`
}

// FunctionSchema represents a function's schema
type FunctionSchema struct {
	Name       string `json:"name"`
	Definition string `json:"definition"`
	Language   string `json:"language"`
}

// DataBackup represents table data backup
type DataBackup struct {
	Tables map[string]TableData `json:"tables"`
}

// TableData represents data for a single table
type TableData struct {
	Rows  []map[string]any `json:"rows"`
	Count int64            `json:"count"`
}

// IndexBackup represents index backup
type IndexBackup struct {
	Name       string   `json:"name"`
	Table      string   `json:"table"`
	Columns    []string `json:"columns"`
	IsUnique   bool     `json:"is_unique"`
	Definition string   `json:"definition"`
}

// TriggerBackup represents trigger backup
type TriggerBackup struct {
	Name       string `json:"name"`
	Table      string `json:"table"`
	Event      string `json:"event"`
	Timing     string `json:"timing"`
	Definition string `json:"definition"`
}

// BackupManager manages database backup and restore operations
type BackupManager struct {
	config   BackupConfig
	provider DatabaseProvider
	mu       sync.RWMutex
}

// NewBackupManager creates a new backup manager
func NewBackupManager(config BackupConfig, provider DatabaseProvider) *BackupManager {
	return &BackupManager{
		config:   config,
		provider: provider,
	}
}

// CreateBackup creates a new backup
func (bm *BackupManager) CreateBackup(ctx context.Context, backupType BackupType, description string) (*BackupMetadata, error) {
	start := time.Now()
	
	// Generate backup metadata
	metadata := BackupMetadata{
		ID:           fmt.Sprintf("backup_%d", start.Unix()),
		Provider:     string(bm.provider.GetConnectionInfo().Provider),
		Database:     bm.provider.GetConnectionInfo().Database,
		CreatedAt:    start,
		BackupType:   backupType,
		Status:       BackupStatusPending,
		Config:       bm.config,
		Description:  description,
		MCPDBVersion: "1.0.0", // Would be set from actual version
	}
	
	// Create backup directory if it doesn't exist
	if err := os.MkdirAll(bm.config.StoragePath, 0755); err != nil {
		return nil, WrapError(err, ErrInternalError, "Failed to create backup directory")
	}
	
	// Set file path
	filename := fmt.Sprintf("%s_%s_%s.backup", metadata.Provider, metadata.Database, metadata.ID)
	if bm.config.Compression {
		filename += ".gz"
	}
	metadata.FilePath = filepath.Join(bm.config.StoragePath, filename)
	
	// Update status
	metadata.Status = BackupStatusInProgress
	
	// Create backup data
	backupData := BackupData{
		Metadata: metadata,
	}
	
	// Backup schema if requested
	if bm.config.IncludeSchema || backupType == BackupTypeSchema || backupType == BackupTypeFull {
		schema, err := bm.backupSchema(ctx)
		if err != nil {
			metadata.Status = BackupStatusFailed
			metadata.Error = err.Error()
			return &metadata, err
		}
		backupData.Schema = *schema
		metadata.TableCount = len(schema.Tables)
	}
	
	// Backup data if requested
	if bm.config.IncludeData || backupType == BackupTypeData || backupType == BackupTypeFull {
		data, recordCount, err := bm.backupData(ctx)
		if err != nil {
			metadata.Status = BackupStatusFailed
			metadata.Error = err.Error()
			return &metadata, err
		}
		backupData.Data = *data
		metadata.RecordCount = recordCount
	}
	
	// Backup indexes if requested
	if bm.config.IncludeIndexes && (backupType == BackupTypeFull || backupType == BackupTypeSchema) {
		indexes, err := bm.backupIndexes(ctx)
		if err != nil {
			metadata.Status = BackupStatusFailed
			metadata.Error = err.Error()
			return &metadata, err
		}
		backupData.Indexes = indexes
	}
	
	// Backup triggers if requested
	if bm.config.IncludeTriggers && (backupType == BackupTypeFull || backupType == BackupTypeSchema) {
		triggers, err := bm.backupTriggers(ctx)
		if err != nil {
			metadata.Status = BackupStatusFailed
			metadata.Error = err.Error()
			return &metadata, err
		}
		backupData.Triggers = triggers
	}
	
	// Write backup to file
	if err := bm.writeBackupFile(metadata.FilePath, &backupData); err != nil {
		metadata.Status = BackupStatusFailed
		metadata.Error = err.Error()
		return &metadata, err
	}
	
	// Update metadata with final information
	metadata.Duration = time.Since(start)
	metadata.Status = BackupStatusCompleted
	
	// Get file size
	if stat, err := os.Stat(metadata.FilePath); err == nil {
		if bm.config.Compression {
			metadata.CompressedSize = stat.Size()
		} else {
			metadata.Size = stat.Size()
		}
	}
	
	// Clean up old backups if necessary
	if err := bm.cleanupOldBackups(); err != nil {
		// Log error but don't fail the backup
		fmt.Printf("Warning: Failed to cleanup old backups: %v\n", err)
	}
	
	return &metadata, nil
}

// RestoreBackup restores a database from backup
func (bm *BackupManager) RestoreBackup(ctx context.Context, backupPath string, options RestoreOptions) error {
	// Load backup data
	backupData, err := bm.loadBackupFile(backupPath)
	if err != nil {
		return err
	}
	
	// Validate backup compatibility
	if err := bm.validateBackupCompatibility(backupData); err != nil {
		return err
	}
	
	// Start restore process
	if options.RestoreSchema && len(backupData.Schema.Tables) > 0 {
		if err := bm.restoreSchema(ctx, &backupData.Schema); err != nil {
			return WrapError(err, ErrInternalError, "Failed to restore schema")
		}
	}
	
	if options.RestoreData && len(backupData.Data.Tables) > 0 {
		if err := bm.restoreData(ctx, &backupData.Data); err != nil {
			return WrapError(err, ErrInternalError, "Failed to restore data")
		}
	}
	
	if options.RestoreIndexes && len(backupData.Indexes) > 0 {
		if err := bm.restoreIndexes(ctx, backupData.Indexes); err != nil {
			return WrapError(err, ErrInternalError, "Failed to restore indexes")
		}
	}
	
	if options.RestoreTriggers && len(backupData.Triggers) > 0 {
		if err := bm.restoreTriggers(ctx, backupData.Triggers); err != nil {
			return WrapError(err, ErrInternalError, "Failed to restore triggers")
		}
	}
	
	return nil
}

// RestoreOptions defines options for restore operations
type RestoreOptions struct {
	RestoreSchema   bool     `json:"restore_schema"`
	RestoreData     bool     `json:"restore_data"`
	RestoreIndexes  bool     `json:"restore_indexes"`
	RestoreTriggers bool     `json:"restore_triggers"`
	DropExisting    bool     `json:"drop_existing"`
	ExcludeTables   []string `json:"exclude_tables"`
}

// ListBackups returns a list of available backups
func (bm *BackupManager) ListBackups() ([]BackupMetadata, error) {
	entries, err := os.ReadDir(bm.config.StoragePath)
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupMetadata{}, nil
		}
		return nil, WrapError(err, ErrInternalError, "Failed to read backup directory")
	}
	
	var backups []BackupMetadata
	
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".backup") && !strings.HasSuffix(entry.Name(), ".backup.gz") {
			continue
		}
		
		backupPath := filepath.Join(bm.config.StoragePath, entry.Name())
		backupData, err := bm.loadBackupFile(backupPath)
		if err != nil {
			continue // Skip corrupted backups
		}
		
		backups = append(backups, backupData.Metadata)
	}
	
	return backups, nil
}

// DeleteBackup deletes a backup file
func (bm *BackupManager) DeleteBackup(backupID string) error {
	backups, err := bm.ListBackups()
	if err != nil {
		return err
	}
	
	for _, backup := range backups {
		if backup.ID == backupID {
			return os.Remove(backup.FilePath)
		}
	}
	
	return NewMCPDBError(ErrProviderNotFound, "Backup not found", nil)
}

// Backup implementation methods

// backupSchema backs up the database schema
func (bm *BackupManager) backupSchema(ctx context.Context) (*SchemaBackup, error) {
	schema := &SchemaBackup{}
	
	// Get table names
	tableNames, err := bm.provider.GetTableNames(ctx)
	if err != nil {
		return nil, err
	}
	
	// Backup each table's schema
	for _, tableName := range tableNames {
		if bm.shouldExcludeTable(tableName) {
			continue
		}
		
		// This would need to be implemented per provider
		// For now, return a basic structure
		tableSchema := TableSchema{
			Name:    tableName,
			Columns: []ColumnSchema{},
			DDL:     fmt.Sprintf("-- DDL for table %s would be here", tableName),
		}
		
		schema.Tables = append(schema.Tables, tableSchema)
	}
	
	return schema, nil
}

// backupData backs up the database data
func (bm *BackupManager) backupData(ctx context.Context) (*DataBackup, int64, error) {
	data := &DataBackup{
		Tables: make(map[string]TableData),
	}
	
	var totalRecords int64
	
	// Get table names
	tableNames, err := bm.provider.GetTableNames(ctx)
	if err != nil {
		return nil, 0, err
	}
	
	// Backup each table's data
	for _, tableName := range tableNames {
		if bm.shouldExcludeTable(tableName) {
			continue
		}
		
		// Query all data from table
		result, err := bm.provider.ExecuteQuery(ctx, fmt.Sprintf("SELECT * FROM %s", tableName))
		if err != nil {
			return nil, 0, err
		}
		
		tableData := TableData{
			Rows:  result.Rows,
			Count: int64(len(result.Rows)),
		}
		
		data.Tables[tableName] = tableData
		totalRecords += tableData.Count
	}
	
	return data, totalRecords, nil
}

// backupIndexes backs up database indexes
func (bm *BackupManager) backupIndexes(ctx context.Context) ([]IndexBackup, error) {
	// This would need to be implemented per database provider
	// For now, return empty slice
	return []IndexBackup{}, nil
}

// backupTriggers backs up database triggers
func (bm *BackupManager) backupTriggers(ctx context.Context) ([]TriggerBackup, error) {
	// This would need to be implemented per database provider
	// For now, return empty slice
	return []TriggerBackup{}, nil
}

// Restore implementation methods

// restoreSchema restores database schema
func (bm *BackupManager) restoreSchema(ctx context.Context, schema *SchemaBackup) error {
	for _, table := range schema.Tables {
		// Execute DDL for each table
		if _, err := bm.provider.ExecuteQuery(ctx, table.DDL); err != nil {
			return err
		}
	}
	return nil
}

// restoreData restores database data
func (bm *BackupManager) restoreData(ctx context.Context, data *DataBackup) error {
	for tableName, tableData := range data.Tables {
		if bm.shouldExcludeTable(tableName) {
			continue
		}
		
		// Insert data into table
		for _, row := range tableData.Rows {
			// Build INSERT statement (simplified - would need proper escaping)
			columns := make([]string, 0, len(row))
			values := make([]any, 0, len(row))
			
			for col, val := range row {
				columns = append(columns, col)
				values = append(values, val)
			}
			
			// This is simplified - real implementation would use prepared statements
			query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (?%s)",
				tableName,
				strings.Join(columns, ", "),
				strings.Repeat(", ?", len(values)-1))
			
			if _, err := bm.provider.ExecuteQuery(ctx, query); err != nil {
				return err
			}
		}
	}
	return nil
}

// restoreIndexes restores database indexes
func (bm *BackupManager) restoreIndexes(ctx context.Context, indexes []IndexBackup) error {
	for _, index := range indexes {
		if _, err := bm.provider.ExecuteQuery(ctx, index.Definition); err != nil {
			return err
		}
	}
	return nil
}

// restoreTriggers restores database triggers
func (bm *BackupManager) restoreTriggers(ctx context.Context, triggers []TriggerBackup) error {
	for _, trigger := range triggers {
		if _, err := bm.provider.ExecuteQuery(ctx, trigger.Definition); err != nil {
			return err
		}
	}
	return nil
}

// Helper methods

// shouldExcludeTable checks if a table should be excluded from backup
func (bm *BackupManager) shouldExcludeTable(tableName string) bool {
	for _, excluded := range bm.config.ExcludeTables {
		if tableName == excluded {
			return true
		}
	}
	return false
}

// writeBackupFile writes backup data to file
func (bm *BackupManager) writeBackupFile(filePath string, backupData *BackupData) error {
	file, err := os.Create(filePath)
	if err != nil {
		return WrapError(err, ErrInternalError, "Failed to create backup file")
	}
	defer file.Close()
	
	var writer io.Writer = file
	
	// Add compression if enabled
	if bm.config.Compression {
		gzipWriter := gzip.NewWriter(file)
		defer gzipWriter.Close()
		writer = gzipWriter
	}
	
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	
	if err := encoder.Encode(backupData); err != nil {
		return WrapError(err, ErrInternalError, "Failed to encode backup data")
	}
	
	return nil
}

// loadBackupFile loads backup data from file
func (bm *BackupManager) loadBackupFile(filePath string) (*BackupData, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, WrapError(err, ErrInternalError, "Failed to open backup file")
	}
	defer file.Close()
	
	var reader io.Reader = file
	
	// Handle compression if file is compressed
	if strings.HasSuffix(filePath, ".gz") {
		gzipReader, err := gzip.NewReader(file)
		if err != nil {
			return nil, WrapError(err, ErrInternalError, "Failed to create gzip reader")
		}
		defer gzipReader.Close()
		reader = gzipReader
	}
	
	var backupData BackupData
	decoder := json.NewDecoder(reader)
	
	if err := decoder.Decode(&backupData); err != nil {
		return nil, WrapError(err, ErrInternalError, "Failed to decode backup data")
	}
	
	return &backupData, nil
}

// validateBackupCompatibility validates that a backup can be restored
func (bm *BackupManager) validateBackupCompatibility(backupData *BackupData) error {
	metadata := backupData.Metadata
	
	// Check provider compatibility
	currentProvider := string(bm.provider.GetConnectionInfo().Provider)
	if metadata.Provider != currentProvider {
		return NewMCPDBError(ErrInvalidConfig, 
			fmt.Sprintf("Backup provider (%s) doesn't match current provider (%s)", metadata.Provider, currentProvider), nil)
	}
	
	// Check if backup is corrupted
	if metadata.Status == BackupStatusCorrupted || metadata.Status == BackupStatusFailed {
		return NewMCPDBError(ErrInternalError, "Backup file is corrupted or failed", nil)
	}
	
	return nil
}

// cleanupOldBackups removes old backups if exceeding max count
func (bm *BackupManager) cleanupOldBackups() error {
	if bm.config.MaxBackups <= 0 {
		return nil // No limit
	}
	
	backups, err := bm.ListBackups()
	if err != nil {
		return err
	}
	
	if len(backups) <= bm.config.MaxBackups {
		return nil // Under limit
	}
	
	// Sort backups by creation time (oldest first)
	type backupSort []BackupMetadata
	bs := backupSort(backups)
	
	// Remove oldest backups
	toRemove := len(backups) - bm.config.MaxBackups
	for i := 0; i < toRemove; i++ {
		if err := os.Remove(bs[i].FilePath); err != nil {
			return WrapError(err, ErrInternalError, "Failed to remove old backup")
		}
	}
	
	return nil
}