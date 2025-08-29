package federation

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
	"github.com/mcpdb/mcpdb/internal/llm"
)

// NewFederationManager creates a new federation manager
func NewFederationManager(config *FederationConfig, dbManager *database.DBManager, geminiClient *llm.GeminiClient) *FederationManager {
	return &FederationManager{
		config: config,
		planner: &AIQueryPlanner{
			geminiClient: geminiClient,
		},
		executor: &ParallelQueryExecutor{
			maxConcurrent: config.MaxConcurrentQueries,
			timeout:       config.QueryTimeout,
		},
		merger: &IntelligentResultMerger{
			geminiClient: geminiClient,
		},
		dbManager:     dbManager,
		schemaManager: NewSchemaManager(),
		cache:         NewFederationCache(),
	}
}

// ExecuteFederatedQuery executes a natural language query across multiple data sources
func (fm *FederationManager) ExecuteFederatedQuery(ctx context.Context, naturalQuery string) (*FederatedResult, error) {
	startTime := time.Now()

	// Check cache first
	if fm.config.EnableCaching {
		if cached := fm.cache.GetFederatedResult(naturalQuery); cached != nil {
			return cached, nil
		}
	}

	// Get available data sources
	sources := fm.schemaManager.GetDataSources()

	// Plan the federated query
	query, err := fm.planner.PlanQuery(ctx, naturalQuery, sources)
	if err != nil {
		return &FederatedResult{
			QueryID:       generateQueryID(),
			NaturalQuery:  naturalQuery,
			Status:        StatusFailed,
			Error:         fmt.Sprintf("Failed to plan query: %v", err),
			ExecutionTime: time.Since(startTime),
		}, err
	}

	query.ID = generateQueryID()
	query.Status = StatusPlanning
	query.CreatedAt = time.Now()

	// Execute the federated query
	result, err := fm.executor.ExecuteQuery(ctx, query)
	if err != nil {
		query.Status = StatusFailed
		return &FederatedResult{
			QueryID:       query.ID,
			NaturalQuery:  naturalQuery,
			Status:        StatusFailed,
			Error:         fmt.Sprintf("Failed to execute query: %v", err),
			ExecutionTime: time.Since(startTime),
		}, err
	}

	// Merge results from different sources
	finalResult, err := fm.merger.MergeResults(ctx, query, result.SubResults)
	if err != nil {
		query.Status = StatusFailed
		return &FederatedResult{
			QueryID:       query.ID,
			NaturalQuery:  naturalQuery,
			Status:        StatusFailed,
			Error:         fmt.Sprintf("Failed to merge results: %v", err),
			ExecutionTime: time.Since(startTime),
		}, err
	}

	finalResult.QueryID = query.ID
	finalResult.NaturalQuery = naturalQuery
	finalResult.Status = StatusCompleted
	finalResult.ExecutionTime = time.Since(startTime)

	// Cache the result
	if fm.config.EnableCaching {
		fm.cache.SetFederatedResult(naturalQuery, finalResult, fm.config.CacheTTL)
	}

	return finalResult, nil
}

// GetDataSourceSchemas returns schema information for all available data sources
func (fm *FederationManager) GetDataSourceSchemas(ctx context.Context) ([]DataSourceInfo, error) {
	return fm.schemaManager.GetDataSources(), nil
}

// AddDataSource adds a new data source to the federation
func (fm *FederationManager) AddDataSource(ctx context.Context, name, sourceType, description string, provider database.DatabaseProvider) error {
	return fm.schemaManager.AddDataSource(ctx, name, sourceType, description, provider)
}

// RefreshSchemas refreshes schema information for all data sources
func (fm *FederationManager) RefreshSchemas(ctx context.Context) error {
	return fm.schemaManager.RefreshSchemas(ctx)
}

// GetFederationStats returns statistics about the federation
func (fm *FederationManager) GetFederationStats() *FederationStats {
	return &FederationStats{
		DataSources:     len(fm.schemaManager.GetDataSources()),
		CacheSize:       fm.cache.Size(),
		QueriesExecuted: 0, // TODO: Implement execution count tracking
	}
}

// FederationStats contains federation statistics
type FederationStats struct {
	DataSources     int `json:"data_sources"`
	CacheSize       int `json:"cache_size"`
	QueriesExecuted int `json:"queries_executed"`
}

// NewSchemaManager creates a new schema manager
func NewSchemaManager() *SchemaManager {
	return &SchemaManager{
		sources: make(map[string]DataSourceInfo),
	}
}

// NewFederationCache creates a new federation cache
func NewFederationCache() *FederationCache {
	return &FederationCache{
		results: make(map[string]*CacheEntry),
	}
}

// generateQueryID generates a unique query ID
func generateQueryID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		// Fallback to timestamp-based ID
		return fmt.Sprintf("query_%d", time.Now().UnixNano())
	}
	return "query_" + base64.URLEncoding.EncodeToString(bytes)[:16]
}

// GetFederatedResult retrieves a cached federated result
func (fc *FederationCache) GetFederatedResult(query string) *FederatedResult {
	entry := fc.results[query]
	if entry == nil || time.Now().After(entry.ExpiresAt) {
		if entry != nil {
			delete(fc.results, query)
		}
		return nil
	}

	entry.HitCount++
	if result, ok := entry.Value.(*FederatedResult); ok {
		return result
	}

	return nil
}

// SetFederatedResult caches a federated result
func (fc *FederationCache) SetFederatedResult(query string, result *FederatedResult, ttl time.Duration) {
	fc.results[query] = &CacheEntry{
		Key:       query,
		Value:     result,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(ttl),
		HitCount:  0,
	}
}

// Size returns the number of cached entries
func (fc *FederationCache) Size() int {
	return len(fc.results)
}

// CleanupExpired removes expired cache entries
func (fc *FederationCache) CleanupExpired() int {
	now := time.Now()
	expired := 0

	for key, entry := range fc.results {
		if now.After(entry.ExpiresAt) {
			delete(fc.results, key)
			expired++
		}
	}

	return expired
}

// AddDataSource adds a data source to the schema manager
func (sm *SchemaManager) AddDataSource(ctx context.Context, name, sourceType, description string, provider database.DatabaseProvider) error {
	// This would introspect the schema from the provider
	// For now, create a basic data source info
	source := DataSourceInfo{
		Name:         name,
		Type:         sourceType,
		Description:  description,
		Tables:       []TableInfo{}, // Would be populated by schema introspection
		Capabilities: []string{"query", "schema"},
		Metadata:     make(map[string]interface{}),
	}

	sm.sources[name] = source
	return nil
}

// GetDataSources returns all available data sources
func (sm *SchemaManager) GetDataSources() []DataSourceInfo {
	sources := make([]DataSourceInfo, 0, len(sm.sources))
	for _, source := range sm.sources {
		sources = append(sources, source)
	}
	return sources
}

// RefreshSchemas refreshes schema information for all data sources
func (sm *SchemaManager) RefreshSchemas(ctx context.Context) error {
	// Implementation would refresh schema information from all providers
	return nil
}
