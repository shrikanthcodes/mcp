package engine

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/mcpdb/mcpdb/internal/contracts"
)

// SchemaCacheEntry represents a cached schema snapshot
type SchemaCacheEntry struct {
	Schema    contracts.SchemaSnap `json:"schema"`
	CachedAt  time.Time           `json:"cached_at"`
	TTL       time.Duration       `json:"ttl"`
	DSNHash   string              `json:"dsn_hash"`
}

// SchemaCache provides caching for database schema snapshots
type SchemaCache struct {
	cache map[string]*SchemaCacheEntry
	mutex sync.RWMutex
	ttl   time.Duration
}

// NewSchemaCache creates a new schema cache with specified TTL
func NewSchemaCache(ttl time.Duration) *SchemaCache {
	return &SchemaCache{
		cache: make(map[string]*SchemaCacheEntry),
		ttl:   ttl,
	}
}

// Get retrieves a schema from cache if valid, otherwise loads from engine
func (c *SchemaCache) Get(ctx context.Context, dsn string, engine contracts.QueryEngine) (contracts.SchemaSnap, error) {
	cacheKey := c.generateCacheKey(dsn)
	
	// Try to get from cache first
	c.mutex.RLock()
	entry, exists := c.cache[cacheKey]
	c.mutex.RUnlock()

	if exists && c.isValid(entry) {
		return entry.Schema, nil
	}

	// Cache miss or expired, fetch from engine
	schema, err := engine.DescribeSchema(ctx)
	if err != nil {
		return contracts.SchemaSnap{}, err
	}

	// Store in cache
	c.set(cacheKey, schema, dsn)

	return schema, nil
}

// Refresh forces a refresh of the schema for the given DSN
func (c *SchemaCache) Refresh(ctx context.Context, dsn string, engine contracts.QueryEngine) (contracts.SchemaSnap, error) {
	cacheKey := c.generateCacheKey(dsn)
	
	// Remove from cache
	c.mutex.Lock()
	delete(c.cache, cacheKey)
	c.mutex.Unlock()

	// Fetch fresh schema
	schema, err := engine.DescribeSchema(ctx)
	if err != nil {
		return contracts.SchemaSnap{}, err
	}

	// Store in cache
	c.set(cacheKey, schema, dsn)

	return schema, nil
}

// InvalidateByDSN removes a specific DSN from cache
func (c *SchemaCache) InvalidateByDSN(dsn string) {
	cacheKey := c.generateCacheKey(dsn)
	c.mutex.Lock()
	delete(c.cache, cacheKey)
	c.mutex.Unlock()
}

// InvalidateAll clears the entire cache
func (c *SchemaCache) InvalidateAll() {
	c.mutex.Lock()
	c.cache = make(map[string]*SchemaCacheEntry)
	c.mutex.Unlock()
}

// GetCacheStats returns cache statistics
func (c *SchemaCache) GetCacheStats() map[string]interface{} {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	totalEntries := len(c.cache)
	validEntries := 0
	expiredEntries := 0

	for _, entry := range c.cache {
		if c.isValid(entry) {
			validEntries++
		} else {
			expiredEntries++
		}
	}

	return map[string]interface{}{
		"total_entries":   totalEntries,
		"valid_entries":   validEntries,
		"expired_entries": expiredEntries,
		"ttl_seconds":     c.ttl.Seconds(),
	}
}

// CleanupExpired removes expired entries from cache
func (c *SchemaCache) CleanupExpired() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	removed := 0
	for key, entry := range c.cache {
		if !c.isValid(entry) {
			delete(c.cache, key)
			removed++
		}
	}

	return removed
}

// StartCleanupTask starts a background goroutine to periodically clean expired entries
func (c *SchemaCache) StartCleanupTask(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			c.CleanupExpired()
		}
	}()
}

// Private methods

func (c *SchemaCache) generateCacheKey(dsn string) string {
	hash := md5.Sum([]byte(dsn))
	return fmt.Sprintf("schema_%x", hash)
}

func (c *SchemaCache) isValid(entry *SchemaCacheEntry) bool {
	return time.Since(entry.CachedAt) < entry.TTL
}

func (c *SchemaCache) set(cacheKey string, schema contracts.SchemaSnap, dsn string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.cache[cacheKey] = &SchemaCacheEntry{
		Schema:   schema,
		CachedAt: time.Now(),
		TTL:      c.ttl,
		DSNHash:  c.generateCacheKey(dsn),
	}
}

// SchemaSnapshotter provides high-level schema operations with caching
type SchemaSnapshotter struct {
	cache    *SchemaCache
	engines  map[string]contracts.QueryEngine
	maxRows  int
}

// NewSchemaSnapshotter creates a new schema snapshotter
func NewSchemaSnapshotter(cacheTTL time.Duration, maxRows int) *SchemaSnapshotter {
	cache := NewSchemaCache(cacheTTL)
	
	// Start cleanup task every hour
	cache.StartCleanupTask(time.Hour)
	
	return &SchemaSnapshotter{
		cache:   cache,
		engines: make(map[string]contracts.QueryEngine),
		maxRows: maxRows,
	}
}

// RegisterEngine registers a query engine for a provider
func (s *SchemaSnapshotter) RegisterEngine(provider string, engine contracts.QueryEngine) {
	s.engines[provider] = engine
}

// GetSchema retrieves schema for a provider (from cache if available)
func (s *SchemaSnapshotter) GetSchema(ctx context.Context, provider string) (contracts.SchemaSnap, error) {
	engine, exists := s.engines[provider]
	if !exists {
		return contracts.SchemaSnap{}, fmt.Errorf("no engine registered for provider: %s", provider)
	}

	// Use provider name as DSN for cache key (in real implementation, this would be the actual DSN)
	return s.cache.Get(ctx, provider, engine)
}

// RefreshSchema forces a schema refresh for a provider
func (s *SchemaSnapshotter) RefreshSchema(ctx context.Context, provider string) (contracts.SchemaSnap, error) {
	engine, exists := s.engines[provider]
	if !exists {
		return contracts.SchemaSnap{}, fmt.Errorf("no engine registered for provider: %s", provider)
	}

	return s.cache.Refresh(ctx, provider, engine)
}

// GenerateSchemaJSON returns the schema as formatted JSON
func (s *SchemaSnapshotter) GenerateSchemaJSON(ctx context.Context, provider string) (string, error) {
	schema, err := s.GetSchema(ctx, provider)
	if err != nil {
		return "", err
	}

	data, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal schema to JSON: %w", err)
	}

	return string(data), nil
}

// GetCacheStats returns cache statistics
func (s *SchemaSnapshotter) GetCacheStats() map[string]interface{} {
	return s.cache.GetCacheStats()
}