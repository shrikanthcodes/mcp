package database

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// HistoryConfig holds configuration for query history
type HistoryConfig struct {
	Enabled     bool   `yaml:"enabled"`
	MaxEntries  int    `yaml:"max_entries"`
	StoragePath string `yaml:"storage_path"`
	AutoSave    bool   `yaml:"auto_save"`
}

// DefaultHistoryConfig returns a sensible default history configuration
func DefaultHistoryConfig() HistoryConfig {
	homeDir, _ := os.UserHomeDir()
	defaultPath := filepath.Join(homeDir, ".mcpdb", "history.json")
	
	return HistoryConfig{
		Enabled:     true,
		MaxEntries:  1000,
		StoragePath: defaultPath,
		AutoSave:    true,
	}
}

// HistoryEntry represents a single query history entry
type HistoryEntry struct {
	ID            string            `json:"id"`
	Query         string            `json:"query"`
	Provider      string            `json:"provider"`
	Database      string            `json:"database,omitempty"`
	Success       bool              `json:"success"`
	Error         string            `json:"error,omitempty"`
	Duration      time.Duration     `json:"duration"`
	RowsReturned  int64             `json:"rows_returned"`
	Timestamp     time.Time         `json:"timestamp"`
	Tags          []string          `json:"tags,omitempty"`
	Description   string            `json:"description,omitempty"`
	Parameters    map[string]any    `json:"parameters,omitempty"`
	ResultPreview string            `json:"result_preview,omitempty"` // First few rows for quick reference
	IsFavorite    bool              `json:"is_favorite"`
}

// FavoriteQuery represents a saved favorite query
type FavoriteQuery struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Query       string         `json:"query"`
	Provider    string         `json:"provider"`
	Database    string         `json:"database,omitempty"`
	Tags        []string       `json:"tags,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	UsageCount  int64          `json:"usage_count"`
	LastUsed    time.Time      `json:"last_used"`
}

// QueryHistory manages query history and favorites
type QueryHistory struct {
	config    HistoryConfig
	entries   []HistoryEntry
	favorites map[string]FavoriteQuery
	mu        sync.RWMutex
	nextID    int64
}

// NewQueryHistory creates a new query history manager
func NewQueryHistory(config HistoryConfig) *QueryHistory {
	qh := &QueryHistory{
		config:    config,
		entries:   make([]HistoryEntry, 0),
		favorites: make(map[string]FavoriteQuery),
		nextID:    1,
	}
	
	if config.Enabled {
		// Try to load existing history
		if err := qh.Load(); err != nil {
			// Log error but continue - we'll start with empty history
		}
	}
	
	return qh
}

// AddEntry adds a new entry to the query history
func (qh *QueryHistory) AddEntry(entry HistoryEntry) error {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.Lock()
	defer qh.mu.Unlock()
	
	// Generate ID if not provided
	if entry.ID == "" {
		entry.ID = qh.generateID()
	}
	
	// Set timestamp if not provided
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now()
	}
	
	// Add to history
	qh.entries = append(qh.entries, entry)
	
	// Sort by timestamp (most recent first)
	sort.Slice(qh.entries, func(i, j int) bool {
		return qh.entries[i].Timestamp.After(qh.entries[j].Timestamp)
	})
	
	// Trim if exceeding max entries
	if len(qh.entries) > qh.config.MaxEntries {
		qh.entries = qh.entries[:qh.config.MaxEntries]
	}
	
	// Auto-save if enabled
	if qh.config.AutoSave {
		return qh.save()
	}
	
	return nil
}

// GetHistory returns the query history with optional filtering
func (qh *QueryHistory) GetHistory(filters HistoryFilters) []HistoryEntry {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.RLock()
	defer qh.mu.RUnlock()
	
	var filtered []HistoryEntry
	
	for _, entry := range qh.entries {
		if qh.matchesFilters(entry, filters) {
			filtered = append(filtered, entry)
		}
	}
	
	// Apply limit if specified
	if filters.Limit > 0 && len(filtered) > filters.Limit {
		filtered = filtered[:filters.Limit]
	}
	
	return filtered
}

// HistoryFilters defines filters for history queries
type HistoryFilters struct {
	Provider    string        `json:"provider,omitempty"`
	Database    string        `json:"database,omitempty"`
	Success     *bool         `json:"success,omitempty"`
	Query       string        `json:"query,omitempty"`       // Substring match
	Tags        []string      `json:"tags,omitempty"`
	DateFrom    *time.Time    `json:"date_from,omitempty"`
	DateTo      *time.Time    `json:"date_to,omitempty"`
	Limit       int           `json:"limit,omitempty"`
	OnlyFavorites bool        `json:"only_favorites,omitempty"`
}

// matchesFilters checks if an entry matches the given filters
func (qh *QueryHistory) matchesFilters(entry HistoryEntry, filters HistoryFilters) bool {
	if filters.Provider != "" && entry.Provider != filters.Provider {
		return false
	}
	
	if filters.Database != "" && entry.Database != filters.Database {
		return false
	}
	
	if filters.Success != nil && entry.Success != *filters.Success {
		return false
	}
	
	if filters.Query != "" && !containsIgnoreCase(entry.Query, filters.Query) {
		return false
	}
	
	if len(filters.Tags) > 0 && !hasAnyTags(entry.Tags, filters.Tags) {
		return false
	}
	
	if filters.DateFrom != nil && entry.Timestamp.Before(*filters.DateFrom) {
		return false
	}
	
	if filters.DateTo != nil && entry.Timestamp.After(*filters.DateTo) {
		return false
	}
	
	if filters.OnlyFavorites && !entry.IsFavorite {
		return false
	}
	
	return true
}

// AddFavorite adds a query to favorites
func (qh *QueryHistory) AddFavorite(favorite FavoriteQuery) error {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.Lock()
	defer qh.mu.Unlock()
	
	// Generate ID if not provided
	if favorite.ID == "" {
		favorite.ID = qh.generateID()
	}
	
	// Set timestamps
	now := time.Now()
	if favorite.CreatedAt.IsZero() {
		favorite.CreatedAt = now
	}
	favorite.UpdatedAt = now
	
	qh.favorites[favorite.ID] = favorite
	
	// Auto-save if enabled
	if qh.config.AutoSave {
		return qh.save()
	}
	
	return nil
}

// GetFavorites returns all favorite queries with optional filtering
func (qh *QueryHistory) GetFavorites(filters FavoriteFilters) []FavoriteQuery {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.RLock()
	defer qh.mu.RUnlock()
	
	var favorites []FavoriteQuery
	
	for _, favorite := range qh.favorites {
		if qh.matchesFavoriteFilters(favorite, filters) {
			favorites = append(favorites, favorite)
		}
	}
	
	// Sort by usage count (most used first), then by last used
	sort.Slice(favorites, func(i, j int) bool {
		if favorites[i].UsageCount != favorites[j].UsageCount {
			return favorites[i].UsageCount > favorites[j].UsageCount
		}
		return favorites[i].LastUsed.After(favorites[j].LastUsed)
	})
	
	// Apply limit if specified
	if filters.Limit > 0 && len(favorites) > filters.Limit {
		favorites = favorites[:filters.Limit]
	}
	
	return favorites
}

// FavoriteFilters defines filters for favorite queries
type FavoriteFilters struct {
	Provider string     `json:"provider,omitempty"`
	Database string     `json:"database,omitempty"`
	Query    string     `json:"query,omitempty"`    // Substring match
	Name     string     `json:"name,omitempty"`     // Substring match
	Tags     []string   `json:"tags,omitempty"`
	Limit    int        `json:"limit,omitempty"`
}

// matchesFavoriteFilters checks if a favorite matches the given filters
func (qh *QueryHistory) matchesFavoriteFilters(favorite FavoriteQuery, filters FavoriteFilters) bool {
	if filters.Provider != "" && favorite.Provider != filters.Provider {
		return false
	}
	
	if filters.Database != "" && favorite.Database != filters.Database {
		return false
	}
	
	if filters.Query != "" && !containsIgnoreCase(favorite.Query, filters.Query) {
		return false
	}
	
	if filters.Name != "" && !containsIgnoreCase(favorite.Name, filters.Name) {
		return false
	}
	
	if len(filters.Tags) > 0 && !hasAnyTags(favorite.Tags, filters.Tags) {
		return false
	}
	
	return true
}

// RemoveFavorite removes a favorite query
func (qh *QueryHistory) RemoveFavorite(id string) error {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.Lock()
	defer qh.mu.Unlock()
	
	delete(qh.favorites, id)
	
	// Auto-save if enabled
	if qh.config.AutoSave {
		return qh.save()
	}
	
	return nil
}

// UpdateFavorite updates a favorite query
func (qh *QueryHistory) UpdateFavorite(id string, updates FavoriteQuery) error {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.Lock()
	defer qh.mu.Unlock()
	
	favorite, exists := qh.favorites[id]
	if !exists {
		return NewMCPDBError(ErrProviderNotFound, "Favorite not found", nil)
	}
	
	// Update fields
	if updates.Name != "" {
		favorite.Name = updates.Name
	}
	if updates.Description != "" {
		favorite.Description = updates.Description
	}
	if updates.Query != "" {
		favorite.Query = updates.Query
	}
	if updates.Provider != "" {
		favorite.Provider = updates.Provider
	}
	if updates.Database != "" {
		favorite.Database = updates.Database
	}
	if len(updates.Tags) > 0 {
		favorite.Tags = updates.Tags
	}
	if len(updates.Parameters) > 0 {
		favorite.Parameters = updates.Parameters
	}
	
	favorite.UpdatedAt = time.Now()
	qh.favorites[id] = favorite
	
	// Auto-save if enabled
	if qh.config.AutoSave {
		return qh.save()
	}
	
	return nil
}

// MarkFavoriteUsed marks a favorite as used (increments usage count and updates last used)
func (qh *QueryHistory) MarkFavoriteUsed(id string) error {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.Lock()
	defer qh.mu.Unlock()
	
	favorite, exists := qh.favorites[id]
	if !exists {
		return NewMCPDBError(ErrProviderNotFound, "Favorite not found", nil)
	}
	
	favorite.UsageCount++
	favorite.LastUsed = time.Now()
	qh.favorites[id] = favorite
	
	// Auto-save if enabled
	if qh.config.AutoSave {
		return qh.save()
	}
	
	return nil
}

// SearchHistory searches through query history
func (qh *QueryHistory) SearchHistory(searchTerm string, maxResults int) []HistoryEntry {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.RLock()
	defer qh.mu.RUnlock()
	
	var results []HistoryEntry
	
	for _, entry := range qh.entries {
		if containsIgnoreCase(entry.Query, searchTerm) ||
			containsIgnoreCase(entry.Description, searchTerm) ||
			hasTagContaining(entry.Tags, searchTerm) {
			results = append(results, entry)
			
			if maxResults > 0 && len(results) >= maxResults {
				break
			}
		}
	}
	
	return results
}

// GetStatistics returns history statistics
func (qh *QueryHistory) GetStatistics() HistoryStatistics {
	if !qh.config.Enabled {
		return HistoryStatistics{}
	}
	
	qh.mu.RLock()
	defer qh.mu.RUnlock()
	
	stats := HistoryStatistics{
		TotalQueries:   len(qh.entries),
		TotalFavorites: len(qh.favorites),
		Providers:      make(map[string]int),
		SuccessRate:    0,
	}
	
	var successful int
	for _, entry := range qh.entries {
		if entry.Success {
			successful++
		}
		stats.Providers[entry.Provider]++
	}
	
	if stats.TotalQueries > 0 {
		stats.SuccessRate = float64(successful) / float64(stats.TotalQueries)
	}
	
	return stats
}

// HistoryStatistics contains query history statistics
type HistoryStatistics struct {
	TotalQueries   int            `json:"total_queries"`
	TotalFavorites int            `json:"total_favorites"`
	SuccessRate    float64        `json:"success_rate"`
	Providers      map[string]int `json:"providers"`
}

// ClearHistory clears all query history
func (qh *QueryHistory) ClearHistory() error {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.Lock()
	defer qh.mu.Unlock()
	
	qh.entries = make([]HistoryEntry, 0)
	
	// Auto-save if enabled
	if qh.config.AutoSave {
		return qh.save()
	}
	
	return nil
}

// Save manually saves the history to disk
func (qh *QueryHistory) Save() error {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.RLock()
	defer qh.mu.RUnlock()
	
	return qh.save()
}

// Load loads history from disk
func (qh *QueryHistory) Load() error {
	if !qh.config.Enabled {
		return nil
	}
	
	qh.mu.Lock()
	defer qh.mu.Unlock()
	
	// Create directory if it doesn't exist
	dir := filepath.Dir(qh.config.StoragePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return WrapError(err, ErrInternalError, "Failed to create history directory")
	}
	
	// Try to load existing file
	if _, err := os.Stat(qh.config.StoragePath); os.IsNotExist(err) {
		// File doesn't exist yet, that's OK
		return nil
	}
	
	data, err := os.ReadFile(qh.config.StoragePath)
	if err != nil {
		return WrapError(err, ErrInternalError, "Failed to read history file")
	}
	
	var historyData struct {
		Entries   []HistoryEntry           `json:"entries"`
		Favorites map[string]FavoriteQuery `json:"favorites"`
		NextID    int64                    `json:"next_id"`
	}
	
	if err := json.Unmarshal(data, &historyData); err != nil {
		return WrapError(err, ErrInternalError, "Failed to parse history file")
	}
	
	qh.entries = historyData.Entries
	qh.favorites = historyData.Favorites
	if historyData.NextID > qh.nextID {
		qh.nextID = historyData.NextID
	}
	
	return nil
}

// save saves history to disk (internal method, assumes lock is held)
func (qh *QueryHistory) save() error {
	// Create directory if it doesn't exist
	dir := filepath.Dir(qh.config.StoragePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return WrapError(err, ErrInternalError, "Failed to create history directory")
	}
	
	historyData := struct {
		Entries   []HistoryEntry           `json:"entries"`
		Favorites map[string]FavoriteQuery `json:"favorites"`
		NextID    int64                    `json:"next_id"`
	}{
		Entries:   qh.entries,
		Favorites: qh.favorites,
		NextID:    qh.nextID,
	}
	
	data, err := json.MarshalIndent(historyData, "", "  ")
	if err != nil {
		return WrapError(err, ErrInternalError, "Failed to marshal history data")
	}
	
	// Write to temporary file first, then rename for atomicity
	tempPath := qh.config.StoragePath + ".tmp"
	if err := os.WriteFile(tempPath, data, 0644); err != nil {
		return WrapError(err, ErrInternalError, "Failed to write history file")
	}
	
	if err := os.Rename(tempPath, qh.config.StoragePath); err != nil {
		os.Remove(tempPath) // Clean up temp file
		return WrapError(err, ErrInternalError, "Failed to save history file")
	}
	
	return nil
}

// generateID generates a unique ID for entries and favorites
func (qh *QueryHistory) generateID() string {
	id := qh.nextID
	qh.nextID++
	return fmt.Sprintf("entry_%d", id)
}

// Helper functions
func containsIgnoreCase(s, substr string) bool {
	return len(s) >= len(substr) && 
		   (s == substr || 
		    len(substr) > 0 && 
		    (s[0]|0x20 == substr[0]|0x20) && 
		    containsIgnoreCase(s[1:], substr[1:]))
}

func hasAnyTags(entryTags, filterTags []string) bool {
	for _, filterTag := range filterTags {
		for _, entryTag := range entryTags {
			if entryTag == filterTag {
				return true
			}
		}
	}
	return false
}

func hasTagContaining(tags []string, searchTerm string) bool {
	for _, tag := range tags {
		if containsIgnoreCase(tag, searchTerm) {
			return true
		}
	}
	return false
}