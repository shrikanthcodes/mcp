package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mcpdb/mcpdb/internal/contracts"
	"github.com/mcpdb/mcpdb/internal/engine"
	"github.com/mcpdb/mcpdb/internal/llm"
	"github.com/mcpdb/mcpdb/internal/security"
)

// ExecutionPipeline orchestrates the NL→SQL→Results flow
type ExecutionPipeline struct {
	nlsqlService  llm.NLSQLService
	riskGate      contracts.RiskGate
	sqlPatcher    *security.SQLPatcher
	snapshotter   *engine.SchemaSnapshotter
	engines       map[string]contracts.QueryEngine
	metrics       *PipelineMetrics
}

// PipelineConfig holds pipeline configuration
type PipelineConfig struct {
	MaxRows      int    `yaml:"max_rows"`      // Default: 5000
	PageSize     int    `yaml:"page_size"`     // Default: 200
	EnableExplain bool  `yaml:"enable_explain"`
	MetricsEnabled bool `yaml:"metrics_enabled"`
}

// DefaultPipelineConfig returns default configuration
func DefaultPipelineConfig() PipelineConfig {
	return PipelineConfig{
		MaxRows:        5000,
		PageSize:       200,
		EnableExplain:  true,
		MetricsEnabled: true,
	}
}

// NewExecutionPipeline creates a new execution pipeline
func NewExecutionPipeline(
	nlsqlService llm.NLSQLService,
	riskGate contracts.RiskGate,
	snapshotter *engine.SchemaSnapshotter,
	config PipelineConfig,
) *ExecutionPipeline {
	sqlPatcher := security.NewSQLPatcher(config.MaxRows, config.PageSize)
	
	var metrics *PipelineMetrics
	if config.MetricsEnabled {
		metrics = NewPipelineMetrics()
	}

	return &ExecutionPipeline{
		nlsqlService: nlsqlService,
		riskGate:     riskGate,
		sqlPatcher:   sqlPatcher,
		snapshotter:  snapshotter,
		engines:      make(map[string]contracts.QueryEngine),
		metrics:      metrics,
	}
}

// RegisterQueryEngine registers a query engine for a provider
func (p *ExecutionPipeline) RegisterQueryEngine(provider string, engine contracts.QueryEngine) {
	p.engines[provider] = engine
	if p.snapshotter != nil {
		p.snapshotter.RegisterEngine(provider, engine)
	}
}

// ExecuteNaturalLanguageQuery executes the complete NL→SQL pipeline
func (p *ExecutionPipeline) ExecuteNaturalLanguageQuery(ctx context.Context, request NLQueryRequest) (*contracts.QueryResponse, error) {
	startTime := time.Now()
	metricsID := fmt.Sprintf("req-%d", startTime.UnixNano())
	
	if p.metrics != nil {
		p.metrics.RequestsTotal.WithLabelValues(request.Provider).Inc()
	}

	// Step 1: Get schema snapshot
	schema, err := p.snapshotter.GetSchema(ctx, request.Provider)
	if err != nil {
		p.recordError("schema_fetch_failed", request.Provider)
		return nil, fmt.Errorf("failed to get schema: %w", err)
	}

	// Step 2: Generate SQL using NL→SQL service
	nlStart := time.Now()
	schemaJSON, _ := json.Marshal(schema)
	
	sqlReq := llm.SQLGenerationRequest{
		Question:   request.Question,
		SchemaJSON: string(schemaJSON),
		Constraints: map[string]interface{}{
			"max_rows": schema.Limits.MaxRows,
			"dialect":  schema.Dialect,
		},
	}

	sqlResp, err := p.nlsqlService.GenerateSQL(ctx, sqlReq)
	if err != nil {
		p.recordError("sql_generation_failed", request.Provider)
		return nil, fmt.Errorf("failed to generate SQL: %w", err)
	}

	nlDuration := time.Since(nlStart)
	if p.metrics != nil {
		p.metrics.NLToSQLDuration.WithLabelValues(request.Provider, "gemini-1.5-pro").Observe(nlDuration.Seconds())
	}

	// Step 3: Risk analysis
	riskLevel, riskReason := p.riskGate.Parse(sqlResp.SQL, schema.Dialect)
	
	if riskLevel == contracts.Block {
		if p.metrics != nil {
			p.metrics.BlockedTotal.WithLabelValues(request.Provider, "gemini-1.5-pro", riskReason).Inc()
		}
		
		return &contracts.QueryResponse{
			SQL:           sqlResp.SQL,
			Blocked:       true,
			BlockedReason: riskReason,
			Followups:     sqlResp.Followups,
			MetricsID:     metricsID,
			GeneratedAt:   startTime,
		}, nil
	}

	// Step 4: SQL patching if needed
	patchedSQL := sqlResp.SQL
	var warnings []string
	
	if riskLevel == contracts.Warn {
		var patchWarnings []string
		patchedSQL, patchWarnings = p.sqlPatcher.PatchSQL(sqlResp.SQL, schema.Dialect)
		warnings = append(warnings, patchWarnings...)
		warnings = append(warnings, riskReason)
	}

	// Step 5: Get query engine
	engine, exists := p.engines[request.Provider]
	if !exists {
		return nil, fmt.Errorf("no engine registered for provider: %s", request.Provider)
	}

	// Step 6: Execute query
	execStart := time.Now()
	rows, err := engine.Query(ctx, patchedSQL)
	if err != nil {
		p.recordError("sql_execution_failed", request.Provider)
		return nil, fmt.Errorf("query execution failed: %w", err)
	}

	execDuration := time.Since(execStart)
	if p.metrics != nil {
		p.metrics.SQLExecutionDuration.WithLabelValues(request.Provider).Observe(execDuration.Seconds())
		p.metrics.RowsReturned.WithLabelValues(request.Provider).Observe(float64(rows.Count))
		p.metrics.ExecutionSuccess.WithLabelValues(request.Provider).Inc()
	}

	// Step 7: Get explanation if requested
	var explain string
	if request.EnableExplain {
		explain, _ = engine.Explain(ctx, patchedSQL) // Ignore explain errors
	}

	// Build final response
	response := &contracts.QueryResponse{
		SQL:           patchedSQL,
		Warnings:      warnings,
		Rows:          rows,
		Explain:       explain,
		Followups:     sqlResp.Followups,
		MetricsID:     metricsID,
		ExecutionTime: time.Since(startTime).Milliseconds(),
		GeneratedAt:   startTime,
	}

	return response, nil
}

// ExecuteDirectSQL executes SQL directly (with safety checks)
func (p *ExecutionPipeline) ExecuteDirectSQL(ctx context.Context, request DirectSQLRequest) (*contracts.QueryResponse, error) {
	startTime := time.Now()
	metricsID := fmt.Sprintf("req-%d", startTime.UnixNano())

	if p.metrics != nil {
		p.metrics.RequestsTotal.WithLabelValues(request.Provider).Inc()
	}

	// Step 1: Get schema for dialect context
	schema, err := p.snapshotter.GetSchema(ctx, request.Provider)
	if err != nil {
		return nil, fmt.Errorf("failed to get schema: %w", err)
	}

	// Step 2: Risk analysis
	riskLevel, riskReason := p.riskGate.Parse(request.SQL, schema.Dialect)
	
	if riskLevel == contracts.Block {
		if p.metrics != nil {
			p.metrics.BlockedTotal.WithLabelValues(request.Provider, "direct", riskReason).Inc()
		}
		
		return &contracts.QueryResponse{
			SQL:           request.SQL,
			Blocked:       true,
			BlockedReason: riskReason,
			MetricsID:     metricsID,
			GeneratedAt:   startTime,
		}, nil
	}

	// Step 3: SQL patching if needed
	patchedSQL := request.SQL
	var warnings []string
	
	if riskLevel == contracts.Warn {
		var patchWarnings []string
		patchedSQL, patchWarnings = p.sqlPatcher.PatchSQL(request.SQL, schema.Dialect)
		warnings = append(warnings, patchWarnings...)
		warnings = append(warnings, riskReason)
	}

	// Step 4: Execute query
	engine, exists := p.engines[request.Provider]
	if !exists {
		return nil, fmt.Errorf("no engine registered for provider: %s", request.Provider)
	}

	execStart := time.Now()
	rows, err := engine.Query(ctx, patchedSQL)
	if err != nil {
		p.recordError("sql_execution_failed", request.Provider)
		return nil, fmt.Errorf("query execution failed: %w", err)
	}

	execDuration := time.Since(execStart)
	if p.metrics != nil {
		p.metrics.SQLExecutionDuration.WithLabelValues(request.Provider).Observe(execDuration.Seconds())
		p.metrics.RowsReturned.WithLabelValues(request.Provider).Observe(float64(rows.Count))
		p.metrics.ExecutionSuccess.WithLabelValues(request.Provider).Inc()
	}

	// Step 5: Get explanation if requested
	var explain string
	if request.EnableExplain {
		explain, _ = engine.Explain(ctx, patchedSQL)
	}

	return &contracts.QueryResponse{
		SQL:           patchedSQL,
		Warnings:      warnings,
		Rows:          rows,
		Explain:       explain,
		MetricsID:     metricsID,
		ExecutionTime: time.Since(startTime).Milliseconds(),
		GeneratedAt:   startTime,
	}, nil
}

// Helper methods

func (p *ExecutionPipeline) recordError(errorType, provider string) {
	if p.metrics != nil {
		p.metrics.ErrorsTotal.WithLabelValues(provider, errorType).Inc()
	}
}

// Request types

type NLQueryRequest struct {
	Provider      string `json:"provider"`
	Question      string `json:"question"`
	PageSize      int    `json:"page_size,omitempty"`
	PageToken     string `json:"page_token,omitempty"`
	EnableExplain bool   `json:"enable_explain,omitempty"`
}

type DirectSQLRequest struct {
	Provider      string `json:"provider"`
	SQL           string `json:"sql"`
	PageSize      int    `json:"page_size,omitempty"`
	PageToken     string `json:"page_token,omitempty"`
	EnableExplain bool   `json:"enable_explain,omitempty"`
}

