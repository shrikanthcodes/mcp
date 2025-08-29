package database

import (
	"context"
	"fmt"
	"time"
)

// QueryService provides a high-level interface for executing queries across all providers
type QueryService struct {
	manager *DatabaseManager
	adapter *QueryAdapter
}

// NewQueryService creates a new query service
func NewQueryService(manager *DatabaseManager) *QueryService {
	return &QueryService{
		manager: manager,
		adapter: NewQueryAdapter(manager),
	}
}

// QueryRequest represents a query request with multiple input formats
type QueryRequest struct {
	// Query inputs (one of these should be provided)
	NaturalLanguage *string        `json:"natural_language,omitempty"`
	SQL             *string        `json:"sql,omitempty"`
	Universal       *UniversalQuery `json:"universal,omitempty"`
	
	// Target providers (if empty, uses default provider)
	Providers []string `json:"providers,omitempty"`
	
	// Query options
	Options QueryOptions `json:"options,omitempty"`
}

// QueryOptions configures query execution
type QueryOptions struct {
	// Timeout for query execution
	Timeout time.Duration `json:"timeout,omitempty"`
	
	// Whether to explain the query instead of executing it
	Explain bool `json:"explain,omitempty"`
	
	// Whether to validate the query without executing it
	Validate bool `json:"validate,omitempty"`
	
	// Whether to cache results
	Cache bool `json:"cache,omitempty"`
	
	// Maximum number of results to return
	MaxResults int64 `json:"max_results,omitempty"`
	
	// Whether to return metadata about the query
	IncludeMetadata bool `json:"include_metadata,omitempty"`
}

// QueryResponse represents the response from a query
type QueryResponse struct {
	// Results from each provider
	Results map[string]*QueryResult `json:"results"`
	
	// Query metadata
	Metadata *QueryMetadata `json:"metadata,omitempty"`
	
	// Query explanation (if requested)
	Explanation *QueryExplanation `json:"explanation,omitempty"`
	
	// Errors from providers that failed
	Errors map[string]string `json:"errors,omitempty"`
	
	// Total execution time
	Duration time.Duration `json:"duration"`
}

// QueryMetadata contains metadata about the executed query
type QueryMetadata struct {
	// Original query inputs
	OriginalQuery string `json:"original_query"`
	
	// Translated queries for each provider
	TranslatedQueries map[string]string `json:"translated_queries"`
	
	// Provider capabilities used
	ProviderCapabilities map[string]ProviderCapabilities `json:"provider_capabilities"`
	
	// Query complexity analysis
	Complexity QueryComplexity `json:"complexity"`
}

// QueryComplexity analyzes the complexity of a query
type QueryComplexity struct {
	Level       ComplexityLevel `json:"level"`
	Factors     []string        `json:"factors"`
	Score       int             `json:"score"`       // 1-100
	Suggestions []string        `json:"suggestions"`
}

// ComplexityLevel defines query complexity levels
type ComplexityLevel string

const (
	Simple     ComplexityLevel = "simple"
	Moderate   ComplexityLevel = "moderate"
	Complex    ComplexityLevel = "complex"
	VeryComplex ComplexityLevel = "very_complex"
)

// QueryExplanation provides an explanation of how the query will be executed
type QueryExplanation struct {
	// Execution plan for each provider
	ExecutionPlans map[string]string `json:"execution_plans"`
	
	// Estimated performance impact
	PerformanceImpact map[string]PerformanceEstimate `json:"performance_impact"`
	
	// Recommendations
	Recommendations []string `json:"recommendations"`
}

// PerformanceEstimate estimates query performance
type PerformanceEstimate struct {
	EstimatedRows     int64         `json:"estimated_rows"`
	EstimatedDuration time.Duration `json:"estimated_duration"`
	ResourceUsage     ResourceUsage `json:"resource_usage"`
	Impact            ImpactLevel   `json:"impact"`
}

// ResourceUsage estimates resource consumption
type ResourceUsage struct {
	CPUIntensive    bool `json:"cpu_intensive"`
	MemoryIntensive bool `json:"memory_intensive"`
	IOIntensive     bool `json:"io_intensive"`
	NetworkBandwidth bool `json:"network_bandwidth"`
}

// ImpactLevel defines the performance impact level
type ImpactLevel string

const (
	LowImpact    ImpactLevel = "low"
	MediumImpact ImpactLevel = "medium"
	HighImpact   ImpactLevel = "high"
)

// Execute executes a query request
func (qs *QueryService) Execute(ctx context.Context, request *QueryRequest) (*QueryResponse, error) {
	start := time.Now()
	
	// Apply timeout if specified
	if request.Options.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, request.Options.Timeout)
		defer cancel()
	}
	
	// Convert query request to universal query
	universalQuery, originalQuery, err := qs.convertToUniversalQuery(request)
	if err != nil {
		return nil, fmt.Errorf("failed to convert query: %w", err)
	}
	
	// Apply max results limit
	if request.Options.MaxResults > 0 {
		universalQuery.Limit = &request.Options.MaxResults
	}
	
	// Validate query if requested
	if request.Options.Validate {
		if err := qs.validateQuery(universalQuery); err != nil {
			return nil, fmt.Errorf("query validation failed: %w", err)
		}
	}
	
	// Get target providers
	providers := request.Providers
	if len(providers) == 0 {
		// Use all connected providers
		providers = qs.manager.GetConnectedProviders()
		if len(providers) == 0 {
			return nil, fmt.Errorf("no providers available")
		}
	}
	
	// Explain query if requested
	var explanation *QueryExplanation
	if request.Options.Explain {
		explanation = qs.explainQuery(universalQuery, providers)
	}
	
	// Execute query across providers
	results, err := qs.adapter.ExecuteMultiProviderQuery(ctx, providers, universalQuery)
	if err != nil && len(results) == 0 {
		return nil, fmt.Errorf("query execution failed: %w", err)
	}
	
	// Build response
	response := &QueryResponse{
		Results:  results,
		Duration: time.Since(start),
	}
	
	// Add metadata if requested
	if request.Options.IncludeMetadata {
		response.Metadata = qs.buildQueryMetadata(originalQuery, universalQuery, providers)
	}
	
	// Add explanation if requested
	if explanation != nil {
		response.Explanation = explanation
	}
	
	// Collect errors from failed providers
	if len(providers) > len(results) {
		response.Errors = make(map[string]string)
		for _, provider := range providers {
			if _, exists := results[provider]; !exists {
				response.Errors[provider] = "execution failed"
			}
		}
	}
	
	return response, nil
}

// convertToUniversalQuery converts various query formats to UniversalQuery
func (qs *QueryService) convertToUniversalQuery(request *QueryRequest) (*UniversalQuery, string, error) {
	// Priority: Universal > SQL > Natural Language
	if request.Universal != nil {
		return request.Universal, "universal_query", nil
	}
	
	if request.SQL != nil {
		query, err := qs.adapter.ConvertSQLToUniversal(*request.SQL)
		return query, *request.SQL, err
	}
	
	if request.NaturalLanguage != nil {
		query, err := qs.adapter.ParseNaturalLanguageToUniversal(*request.NaturalLanguage)
		return query, *request.NaturalLanguage, err
	}
	
	return nil, "", fmt.Errorf("no query provided in request")
}

// validateQuery validates a universal query
func (qs *QueryService) validateQuery(query *UniversalQuery) error {
	// Basic validation
	if query.Operation == "" {
		return fmt.Errorf("query operation is required")
	}
	
	if query.Collection == "" && query.RawQuery == "" {
		return fmt.Errorf("collection name or raw query is required")
	}
	
	// Validate operations that require data
	if (query.Operation == OpInsert || query.Operation == OpUpdate) && len(query.Data) == 0 && query.RawQuery == "" {
		return fmt.Errorf("%s operation requires data", query.Operation)
	}
	
	// Validate field references
	for _, condition := range query.Where {
		if condition.Field == "" {
			return fmt.Errorf("condition field cannot be empty")
		}
	}
	
	return nil
}

// explainQuery generates an explanation of how the query will be executed
func (qs *QueryService) explainQuery(query *UniversalQuery, providers []string) *QueryExplanation {
	explanation := &QueryExplanation{
		ExecutionPlans:    make(map[string]string),
		PerformanceImpact: make(map[string]PerformanceEstimate),
	}
	
	for _, providerName := range providers {
		provider, exists := qs.manager.providers[providerName]
		if !exists {
			continue
		}
		
		// Generate execution plan
		plan := qs.generateExecutionPlan(query, provider)
		explanation.ExecutionPlans[providerName] = plan
		
		// Estimate performance impact
		impact := qs.estimatePerformanceImpact(query, provider)
		explanation.PerformanceImpact[providerName] = impact
	}
	
	// Generate recommendations
	explanation.Recommendations = qs.generateRecommendations(query, providers)
	
	return explanation
}

// generateExecutionPlan generates an execution plan description
func (qs *QueryService) generateExecutionPlan(query *UniversalQuery, provider DatabaseProvider) string {
	switch query.Operation {
	case OpSelect:
		plan := fmt.Sprintf("SELECT operation on %s", query.Collection)
		if len(query.Where) > 0 {
			plan += " with filtering"
		}
		if len(query.OrderBy) > 0 {
			plan += " with sorting"
		}
		if query.Limit != nil {
			plan += fmt.Sprintf(" limited to %d rows", *query.Limit)
		}
		return plan
		
	case OpCount:
		return fmt.Sprintf("COUNT operation on %s", query.Collection)
		
	case OpInsert:
		return fmt.Sprintf("INSERT operation into %s", query.Collection)
		
	case OpUpdate:
		plan := fmt.Sprintf("UPDATE operation on %s", query.Collection)
		if len(query.Where) > 0 {
			plan += " with filtering"
		}
		return plan
		
	case OpDelete:
		plan := fmt.Sprintf("DELETE operation on %s", query.Collection)
		if len(query.Where) > 0 {
			plan += " with filtering"
		}
		return plan
		
	default:
		return fmt.Sprintf("Unknown operation: %s", query.Operation)
	}
}

// estimatePerformanceImpact estimates the performance impact of a query
func (qs *QueryService) estimatePerformanceImpact(query *UniversalQuery, provider DatabaseProvider) PerformanceEstimate {
	estimate := PerformanceEstimate{
		Impact: LowImpact,
	}
	
	// Simple heuristics for performance estimation
	switch query.Operation {
	case OpSelect:
		if len(query.Where) == 0 {
			// Full table scan
			estimate.Impact = MediumImpact
			estimate.ResourceUsage.IOIntensive = true
		}
		if len(query.Joins) > 0 {
			estimate.Impact = MediumImpact
			estimate.ResourceUsage.CPUIntensive = true
		}
		if query.Limit == nil || *query.Limit > 1000 {
			estimate.Impact = MediumImpact
			estimate.ResourceUsage.MemoryIntensive = true
		}
		
	case OpUpdate, OpDelete:
		if len(query.Where) == 0 {
			// Mass update/delete
			estimate.Impact = HighImpact
			estimate.ResourceUsage.IOIntensive = true
		}
		
	case OpInsert:
		estimate.Impact = LowImpact
		
	case OpCount:
		if len(query.Where) == 0 {
			estimate.Impact = MediumImpact
			estimate.ResourceUsage.IOIntensive = true
		}
	}
	
	// Adjust for database type
	if provider.GetDatabaseType() == "bigquery" {
		// BigQuery operations can be more resource intensive
		if estimate.Impact == MediumImpact {
			estimate.Impact = HighImpact
		}
		estimate.ResourceUsage.NetworkBandwidth = true
	}
	
	return estimate
}

// generateRecommendations generates query optimization recommendations
func (qs *QueryService) generateRecommendations(query *UniversalQuery, providers []string) []string {
	var recommendations []string
	
	// General recommendations
	if query.Operation == OpSelect {
		if len(query.Fields) == 0 {
			recommendations = append(recommendations, "Consider specifying only needed fields instead of SELECT *")
		}
		
		if len(query.Where) == 0 && query.Limit == nil {
			recommendations = append(recommendations, "Consider adding WHERE conditions or LIMIT to reduce result set")
		}
		
		if query.Limit != nil && *query.Limit > 10000 {
			recommendations = append(recommendations, "Large LIMIT values may impact performance - consider pagination")
		}
	}
	
	if (query.Operation == OpUpdate || query.Operation == OpDelete) && len(query.Where) == 0 {
		recommendations = append(recommendations, "WARNING: Mass UPDATE/DELETE operations detected - consider adding WHERE conditions")
	}
	
	// Provider-specific recommendations
	for _, providerName := range providers {
		provider, exists := qs.manager.providers[providerName]
		if !exists {
			continue
		}
		
		if provider.GetDatabaseType() == "mongodb" && len(query.Joins) > 0 {
			recommendations = append(recommendations, fmt.Sprintf("JOINs are not supported in MongoDB (%s) - consider using aggregation pipeline", providerName))
		}
		
		if provider.GetDatabaseType() == "bigquery" && query.Operation != OpSelect && query.Operation != OpCount {
			recommendations = append(recommendations, fmt.Sprintf("BigQuery (%s) is optimized for analytical queries - consider using dedicated OLTP database for transactional operations", providerName))
		}
	}
	
	return recommendations
}

// buildQueryMetadata builds metadata about the executed query
func (qs *QueryService) buildQueryMetadata(originalQuery string, universalQuery *UniversalQuery, providers []string) *QueryMetadata {
	metadata := &QueryMetadata{
		OriginalQuery:        originalQuery,
		TranslatedQueries:    make(map[string]string),
		ProviderCapabilities: qs.adapter.GetQueryCapabilities(),
		Complexity:           qs.analyzeQueryComplexity(universalQuery),
	}
	
	// Generate translated queries for each provider
	for _, providerName := range providers {
		provider, exists := qs.manager.providers[providerName]
		if !exists {
			continue
		}
		
		executor := NewUniversalQueryExecutor(provider)
		if translatedQuery, err := executor.translateQuery(universalQuery); err == nil {
			metadata.TranslatedQueries[providerName] = translatedQuery
		}
	}
	
	return metadata
}

// analyzeQueryComplexity analyzes the complexity of a query
func (qs *QueryService) analyzeQueryComplexity(query *UniversalQuery) QueryComplexity {
	complexity := QueryComplexity{
		Level: Simple,
		Score: 10,
	}
	
	// Analyze various complexity factors
	if len(query.Joins) > 0 {
		complexity.Score += len(query.Joins) * 20
		complexity.Factors = append(complexity.Factors, fmt.Sprintf("%d JOINs", len(query.Joins)))
	}
	
	if len(query.Where) > 3 {
		complexity.Score += 15
		complexity.Factors = append(complexity.Factors, "Multiple WHERE conditions")
	}
	
	if len(query.GroupBy) > 0 {
		complexity.Score += 10
		complexity.Factors = append(complexity.Factors, "GROUP BY clause")
	}
	
	if len(query.Having) > 0 {
		complexity.Score += 15
		complexity.Factors = append(complexity.Factors, "HAVING clause")
	}
	
	if len(query.Pipeline) > 0 {
		complexity.Score += len(query.Pipeline) * 10
		complexity.Factors = append(complexity.Factors, "Aggregation pipeline")
	}
	
	// Determine complexity level
	switch {
	case complexity.Score >= 80:
		complexity.Level = VeryComplex
	case complexity.Score >= 50:
		complexity.Level = Complex
	case complexity.Score >= 25:
		complexity.Level = Moderate
	default:
		complexity.Level = Simple
	}
	
	// Generate suggestions based on complexity
	if complexity.Level == VeryComplex {
		complexity.Suggestions = append(complexity.Suggestions, "Consider breaking this query into smaller parts")
		complexity.Suggestions = append(complexity.Suggestions, "Review indexes on involved tables")
	}
	
	return complexity
}

// GetProviderStatus returns the status of all providers
func (qs *QueryService) GetProviderStatus(ctx context.Context) map[string]ProviderStatus {
	status := make(map[string]ProviderStatus)
	
	for name, provider := range qs.manager.providers {
		providerStatus := ProviderStatus{
			Name:         name,
			DatabaseType: provider.GetDatabaseType(),
			ProviderType: provider.GetProviderType(),
		}
		
		// Test connection
		if err := provider.Ping(ctx); err == nil {
			providerStatus.Status = "connected"
		} else {
			providerStatus.Status = "disconnected"
			providerStatus.LastError = err.Error()
		}
		
		// Get connection info
		providerStatus.ConnectionInfo = provider.GetConnectionInfo()
		
		status[name] = providerStatus
	}
	
	return status
}

// ProviderStatus represents the status of a database provider
type ProviderStatus struct {
	Name           string         `json:"name"`
	Status         string         `json:"status"` // connected, disconnected, error
	DatabaseType   DatabaseType   `json:"database_type"`
	ProviderType   ProviderType   `json:"provider_type"`
	ConnectionInfo ConnectionInfo `json:"connection_info"`
	LastError      string         `json:"last_error,omitempty"`
}