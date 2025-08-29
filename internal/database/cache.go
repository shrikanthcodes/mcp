package database

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"
)

// CacheConfig holds configuration for the query cache
type CacheConfig struct {
	Enabled        bool          `yaml:"enabled"`
	MaxSize        int           `yaml:"max_size"`         // Maximum number of cached entries
	TTL            time.Duration `yaml:"ttl"`              // Time to live for cache entries
	CleanupInterval time.Duration `yaml:"cleanup_interval"` // How often to clean up expired entries
}

// DefaultCacheConfig returns a sensible default cache configuration
func DefaultCacheConfig() CacheConfig {
	return CacheConfig{
		Enabled:         true,
		MaxSize:         1000,
		TTL:             5 * time.Minute,
		CleanupInterval: 1 * time.Minute,
	}
}

// CacheEntry represents a single cache entry
type CacheEntry struct {
	Key        string       `json:"key"`
	Result     *QueryResult `json:"result"`
	Provider   string       `json:"provider"`
	ExpiresAt  time.Time    `json:"expires_at"`
	CreatedAt  time.Time    `json:"created_at"`
	AccessedAt time.Time    `json:"accessed_at"`
	HitCount   int64        `json:"hit_count"`
}

// IsExpired checks if the cache entry has expired
func (ce *CacheEntry) IsExpired() bool {
	return time.Now().After(ce.ExpiresAt)
}

// Touch updates the accessed time and increments hit count
func (ce *CacheEntry) Touch() {
	ce.AccessedAt = time.Now()
	ce.HitCount++
}

// QueryCache provides caching functionality for database queries
type QueryCache struct {
	config   CacheConfig
	entries  map[string]*CacheEntry
	mu       sync.RWMutex
	stopChan chan struct{}
	stats    CacheStats
}

// CacheStats holds cache performance statistics
type CacheStats struct {
	Hits        int64 `json:"hits"`
	Misses      int64 `json:"misses"`
	Evictions   int64 `json:"evictions"`
	TotalSize   int   `json:"total_size"`
	HitRate     float64 `json:"hit_rate"`
	LastCleanup time.Time `json:"last_cleanup"`
}

// NewQueryCache creates a new query cache
func NewQueryCache(config CacheConfig) *QueryCache {
	cache := &QueryCache{
		config:   config,
		entries:  make(map[string]*CacheEntry),
		stopChan: make(chan struct{}),
	}
	
	if config.Enabled {
		// Start cleanup goroutine
		go cache.cleanupRoutine()
	}
	
	return cache
}

// generateKey generates a cache key from provider, query, and parameters
func (qc *QueryCache) generateKey(provider, query string, params map[string]interface{}) string {
	data := struct {
		Provider string                 `json:"provider"`
		Query    string                 `json:"query"`
		Params   map[string]interface{} `json:"params"`
	}{
		Provider: provider,
		Query:    query,
		Params:   params,
	}
	
	jsonData, _ := json.Marshal(data)
	hash := sha256.Sum256(jsonData)
	return hex.EncodeToString(hash[:])
}

// Get retrieves a cached query result
func (qc *QueryCache) Get(provider, query string, params map[string]interface{}) (*QueryResult, bool) {
	if !qc.config.Enabled {
		return nil, false
	}
	
	key := qc.generateKey(provider, query, params)
	
	qc.mu.RLock()
	entry, exists := qc.entries[key]
	qc.mu.RUnlock()
	
	if !exists {
		qc.mu.Lock()
		qc.stats.Misses++
		qc.updateHitRate()
		qc.mu.Unlock()
		return nil, false
	}
	
	// Check if expired
	if entry.IsExpired() {
		qc.mu.Lock()
		delete(qc.entries, key)
		qc.stats.Misses++
		qc.updateHitRate()
		qc.mu.Unlock()
		return nil, false
	}
	
	// Update access info
	qc.mu.Lock()
	entry.Touch()
	qc.stats.Hits++
	qc.updateHitRate()
	qc.mu.Unlock()
	
	// Return a copy of the result to prevent modification
	resultCopy := *entry.Result
	return &resultCopy, true
}

// Put stores a query result in the cache
func (qc *QueryCache) Put(provider, query string, params map[string]interface{}, result *QueryResult) {
	if !qc.config.Enabled || result == nil {
		return
	}
	
	key := qc.generateKey(provider, query, params)
	now := time.Now()
	
	entry := &CacheEntry{
		Key:        key,
		Result:     result,
		Provider:   provider,
		ExpiresAt:  now.Add(qc.config.TTL),
		CreatedAt:  now,
		AccessedAt: now,
		HitCount:   0,
	}
	
	qc.mu.Lock()
	defer qc.mu.Unlock()
	
	// Check if we need to evict entries
	if len(qc.entries) >= qc.config.MaxSize {
		qc.evictLRU()
	}
	
	qc.entries[key] = entry
	qc.stats.TotalSize = len(qc.entries)
}

// evictLRU evicts the least recently used entry
func (qc *QueryCache) evictLRU() {
	var oldestKey string
	var oldestTime time.Time
	
	for key, entry := range qc.entries {
		if oldestKey == "" || entry.AccessedAt.Before(oldestTime) {
			oldestKey = key
			oldestTime = entry.AccessedAt
		}
	}
	
	if oldestKey != "" {
		delete(qc.entries, oldestKey)
		qc.stats.Evictions++
	}
}

// Clear removes all entries from the cache
func (qc *QueryCache) Clear() {
	qc.mu.Lock()
	defer qc.mu.Unlock()
	
	qc.entries = make(map[string]*CacheEntry)
	qc.stats.TotalSize = 0
}

// ClearProvider removes all entries for a specific provider
func (qc *QueryCache) ClearProvider(provider string) {
	qc.mu.Lock()
	defer qc.mu.Unlock()
	
	for key, entry := range qc.entries {
		if entry.Provider == provider {
			delete(qc.entries, key)
		}
	}
	qc.stats.TotalSize = len(qc.entries)
}

// GetStats returns current cache statistics
func (qc *QueryCache) GetStats() CacheStats {
	qc.mu.RLock()
	defer qc.mu.RUnlock()
	
	stats := qc.stats
	stats.TotalSize = len(qc.entries)
	return stats
}

// updateHitRate updates the cache hit rate
func (qc *QueryCache) updateHitRate() {
	total := qc.stats.Hits + qc.stats.Misses
	if total > 0 {
		qc.stats.HitRate = float64(qc.stats.Hits) / float64(total)
	}
}

// cleanupRoutine runs periodically to remove expired entries
func (qc *QueryCache) cleanupRoutine() {
	ticker := time.NewTicker(qc.config.CleanupInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			qc.cleanup()
		case <-qc.stopChan:
			return
		}
	}
}

// cleanup removes expired entries
func (qc *QueryCache) cleanup() {
	qc.mu.Lock()
	defer qc.mu.Unlock()
	
	now := time.Now()
	for key, entry := range qc.entries {
		if entry.IsExpired() {
			delete(qc.entries, key)
		}
	}
	
	qc.stats.TotalSize = len(qc.entries)
	qc.stats.LastCleanup = now
}

// Stop stops the cache cleanup routine
func (qc *QueryCache) Stop() {
	if qc.config.Enabled {
		close(qc.stopChan)
	}
}

// PerformanceOptimizer provides query performance optimization
type PerformanceOptimizer struct {
	cache          *QueryCache
	queryAnalyzer  *PerformanceQueryAnalyzer
	enableProfiling bool
}

// PerformanceQueryAnalyzer analyzes queries for performance optimization opportunities
type PerformanceQueryAnalyzer struct {
	slowQueryThreshold time.Duration
	indexSuggestions   map[string][]IndexSuggestion
	mu                 sync.RWMutex
}

// IndexSuggestion represents a suggested database index
type IndexSuggestion struct {
	Table       string   `json:"table"`
	Columns     []string `json:"columns"`
	Type        string   `json:"type"` // btree, hash, etc.
	Reason      string   `json:"reason"`
	EstimatedImpact string `json:"estimated_impact"`
}

// QueryProfile contains performance profiling information
type QueryProfile struct {
	Query         string            `json:"query"`
	Provider      string            `json:"provider"`
	Duration      time.Duration     `json:"duration"`
	RowsReturned  int64             `json:"rows_returned"`
	CacheHit      bool              `json:"cache_hit"`
	Optimized     bool              `json:"optimized"`
	Suggestions   []string          `json:"suggestions"`
	ExecutionPlan string            `json:"execution_plan,omitempty"`
	Timestamp     time.Time         `json:"timestamp"`
}

// NewPerformanceOptimizer creates a new performance optimizer
func NewPerformanceOptimizer(cacheConfig CacheConfig, enableProfiling bool) *PerformanceOptimizer {
	return &PerformanceOptimizer{
		cache: NewQueryCache(cacheConfig),
		queryAnalyzer: &PerformanceQueryAnalyzer{
			slowQueryThreshold: 1 * time.Second,
			indexSuggestions:   make(map[string][]IndexSuggestion),
		},
		enableProfiling: enableProfiling,
	}
}

// OptimizeQuery attempts to optimize a query execution
func (po *PerformanceOptimizer) OptimizeQuery(provider, query string, params map[string]interface{}) (*QueryResult, *QueryProfile) {
	start := time.Now()
	
	profile := &QueryProfile{
		Query:     query,
		Provider:  provider,
		Timestamp: start,
	}
	
	// Check cache first
	if result, hit := po.cache.Get(provider, query, params); hit {
		profile.Duration = time.Since(start)
		profile.CacheHit = true
		profile.RowsReturned = int64(len(result.Rows))
		return result, profile
	}
	
	// If not in cache, we would execute the query here
	// For now, return nil to indicate the query needs to be executed
	return nil, profile
}

// RecordQueryResult records the result of a query execution for optimization
func (po *PerformanceOptimizer) RecordQueryResult(profile *QueryProfile, result *QueryResult, err error) {
	if err != nil {
		return
	}
	
	// Update profile
	profile.RowsReturned = int64(len(result.Rows))
	
	// Cache the result if it's not already cached
	if !profile.CacheHit {
		params := make(map[string]interface{}) // Would extract from query context
		po.cache.Put(profile.Provider, profile.Query, params, result)
	}
	
	// Analyze for optimization opportunities
	if profile.Duration > po.queryAnalyzer.slowQueryThreshold {
		suggestions := po.analyzeSlowQuery(profile, result)
		profile.Suggestions = suggestions
	}
}

// analyzeSlowQuery analyzes a slow query and provides suggestions
func (po *PerformanceOptimizer) analyzeSlowQuery(profile *QueryProfile, result *QueryResult) []string {
	var suggestions []string
	
	// Basic analysis based on query patterns
	query := profile.Query
	
	// Check for missing WHERE clauses on large result sets
	if profile.RowsReturned > 1000 && !containsWhere(query) {
		suggestions = append(suggestions, "Consider adding WHERE clause to limit result set")
	}
	
	// Check for SELECT *
	if containsSelectStar(query) {
		suggestions = append(suggestions, "Consider selecting only required columns instead of SELECT *")
	}
	
	// Check for potential index opportunities
	if profile.Duration > 5*time.Second {
		suggestions = append(suggestions, "Query execution time is high - consider adding database indexes")
	}
	
	// Check for potential JOINs without proper indexing
	if containsJoin(query) && profile.Duration > 2*time.Second {
		suggestions = append(suggestions, "JOIN operations detected - ensure proper indexes on join columns")
	}
	
	return suggestions
}

// Helper functions for query analysis
func containsWhere(query string) bool {
	// Simplified check - would use proper SQL parsing in production
	return len(query) > 0 // Placeholder
}

func containsSelectStar(query string) bool {
	// Simplified check - would use proper SQL parsing in production
	return len(query) > 0 // Placeholder
}

func containsJoin(query string) bool {
	// Simplified check - would use proper SQL parsing in production
	return len(query) > 0 // Placeholder
}

// GetOptimizationReport generates a performance optimization report
func (po *PerformanceOptimizer) GetOptimizationReport() map[string]interface{} {
	cacheStats := po.cache.GetStats()
	
	return map[string]interface{}{
		"cache_stats": cacheStats,
		"query_analyzer": map[string]interface{}{
			"slow_query_threshold": po.queryAnalyzer.slowQueryThreshold,
			"index_suggestions":    po.queryAnalyzer.indexSuggestions,
		},
		"profiling_enabled": po.enableProfiling,
	}
}

// Stop stops the performance optimizer
func (po *PerformanceOptimizer) Stop() {
	po.cache.Stop()
}