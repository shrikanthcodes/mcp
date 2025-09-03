package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mcpdb/mcpdb/internal/engine"
	"github.com/mcpdb/mcpdb/internal/pipeline"
)

// MCPToolHandler handles MCP tool calls for database operations
type MCPToolHandler struct {
	pipeline *pipeline.ExecutionPipeline
}

// NewMCPToolHandler creates a new MCP tool handler
func NewMCPToolHandler(pipeline *pipeline.ExecutionPipeline) *MCPToolHandler {
	return &MCPToolHandler{
		pipeline: pipeline,
	}
}

// Tool definitions as per the plan

// ExecuteQueryNaturalLanguageParams represents the parameters for the execute_query_natural_language tool
type ExecuteQueryNaturalLanguageParams struct {
	Provider  string `json:"provider"`
	Question  string `json:"question"`
	PageSize  int    `json:"pageSize,omitempty"`
	PageToken string `json:"pageToken,omitempty"`
}

// ExecuteQueryParams represents the parameters for the execute_query tool
type ExecuteQueryParams struct {
	Provider  string `json:"provider"`
	SQL       string `json:"sql"`
	PageSize  int    `json:"pageSize,omitempty"`
	PageToken string `json:"pageToken,omitempty"`
}

// ConnectionValidateParams represents the parameters for the connection.validate tool
type ConnectionValidateParams struct {
	Provider string `json:"provider"`
}

// SchemaRefreshParams represents the parameters for the schema.refresh tool
type SchemaRefreshParams struct {
	Provider string `json:"provider"`
}

// MCPToolResponse represents a standardized MCP tool response
type MCPToolResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// ExecuteQueryNaturalLanguage handles the execute_query_natural_language MCP tool
func (h *MCPToolHandler) ExecuteQueryNaturalLanguage(ctx context.Context, paramsJSON string) (string, error) {
	var params ExecuteQueryNaturalLanguageParams
	if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
		return h.errorResponse("Invalid parameters: " + err.Error())
	}

	// Validate required parameters
	if params.Provider == "" {
		return h.errorResponse("provider is required")
	}
	if params.Question == "" {
		return h.errorResponse("question is required")
	}

	// Set default page size
	if params.PageSize == 0 {
		params.PageSize = 200
	}

	// Create pipeline request
	request := pipeline.NLQueryRequest{
		Provider:  params.Provider,
		Question:  params.Question,
		PageSize:  params.PageSize,
		PageToken: params.PageToken,
	}

	// Execute query
	response, err := h.pipeline.ExecuteNaturalLanguageQuery(ctx, request)
	if err != nil {
		return h.errorResponse("Query execution failed: " + err.Error())
	}

	return h.successResponse(response)
}

// ExecuteQuery handles the execute_query MCP tool
func (h *MCPToolHandler) ExecuteQuery(ctx context.Context, paramsJSON string) (string, error) {
	var params ExecuteQueryParams
	if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
		return h.errorResponse("Invalid parameters: " + err.Error())
	}

	// Validate required parameters
	if params.Provider == "" {
		return h.errorResponse("provider is required")
	}
	if params.SQL == "" {
		return h.errorResponse("sql is required")
	}

	// Set default page size
	if params.PageSize == 0 {
		params.PageSize = 200
	}

	// Create pipeline request
	request := pipeline.DirectSQLRequest{
		Provider:  params.Provider,
		SQL:       params.SQL,
		PageSize:  params.PageSize,
		PageToken: params.PageToken,
	}

	// Execute query
	response, err := h.pipeline.ExecuteDirectSQL(ctx, request)
	if err != nil {
		return h.errorResponse("Query execution failed: " + err.Error())
	}

	return h.successResponse(response)
}

// ConnectionValidate handles the connection.validate MCP tool
func (h *MCPToolHandler) ConnectionValidate(ctx context.Context, paramsJSON string) (string, error) {
	var params ConnectionValidateParams
	if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
		return h.errorResponse("Invalid parameters: " + err.Error())
	}

	// Validate required parameters
	if params.Provider == "" {
		return h.errorResponse("provider is required")
	}

	// Perform connection validation by attempting to get schema
	// This is a lightweight operation that tests connectivity
	_, err := h.getSchemaSnapshotter().GetSchema(ctx, params.Provider)
	if err != nil {
		return h.successResponse(map[string]interface{}{
			"provider":  params.Provider,
			"connected": false,
			"error":     err.Error(),
		})
	}

	return h.successResponse(map[string]interface{}{
		"provider":  params.Provider,
		"connected": true,
	})
}

// SchemaRefresh handles the schema.refresh MCP tool
func (h *MCPToolHandler) SchemaRefresh(ctx context.Context, paramsJSON string) (string, error) {
	var params SchemaRefreshParams
	if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
		return h.errorResponse("Invalid parameters: " + err.Error())
	}

	// Validate required parameters
	if params.Provider == "" {
		return h.errorResponse("provider is required")
	}

	// Refresh schema
	schema, err := h.getSchemaSnapshotter().RefreshSchema(ctx, params.Provider)
	if err != nil {
		return h.errorResponse("Schema refresh failed: " + err.Error())
	}

	return h.successResponse(map[string]interface{}{
		"provider":    params.Provider,
		"refreshed":   true,
		"table_count": len(schema.Tables),
		"dialect":     schema.Dialect,
	})
}

// GetToolDefinitions returns the MCP tool definitions
func (h *MCPToolHandler) GetToolDefinitions() []MCPToolDefinition {
	return []MCPToolDefinition{
		{
			Name:        "execute_query_natural_language",
			Description: "Execute natural language queries against databases",
			Parameters: MCPToolParameters{
				Type: "object",
				Properties: map[string]MCPToolProperty{
					"provider": {
						Type:        "string",
						Enum:        []string{"postgres", "mysql", "sqlite"},
						Description: "Database provider",
					},
					"question": {
						Type:        "string",
						Description: "Natural language question",
					},
					"pageSize": {
						Type:        "integer",
						Default:     200,
						Description: "Number of rows per page",
					},
					"pageToken": {
						Type:        "string",
						Description: "Page token for pagination",
					},
				},
				Required: []string{"provider", "question"},
			},
		},
		{
			Name:        "execute_query",
			Description: "Execute SQL queries directly with safety checks",
			Parameters: MCPToolParameters{
				Type: "object",
				Properties: map[string]MCPToolProperty{
					"provider": {
						Type:        "string",
						Description: "Database provider",
					},
					"sql": {
						Type:        "string",
						Description: "SQL query to execute",
					},
					"pageSize": {
						Type:        "integer",
						Default:     200,
						Description: "Number of rows per page",
					},
					"pageToken": {
						Type:        "string",
						Description: "Page token for pagination",
					},
				},
				Required: []string{"provider", "sql"},
			},
		},
		{
			Name:        "connection.validate",
			Description: "Validate database connection",
			Parameters: MCPToolParameters{
				Type: "object",
				Properties: map[string]MCPToolProperty{
					"provider": {
						Type:        "string",
						Description: "Database provider to validate",
					},
				},
				Required: []string{"provider"},
			},
		},
		{
			Name:        "schema.refresh",
			Description: "Refresh database schema cache",
			Parameters: MCPToolParameters{
				Type: "object",
				Properties: map[string]MCPToolProperty{
					"provider": {
						Type:        "string",
						Description: "Database provider to refresh",
					},
				},
				Required: []string{"provider"},
			},
		},
	}
}

// Helper methods

func (h *MCPToolHandler) successResponse(data interface{}) (string, error) {
	response := MCPToolResponse{
		Success: true,
		Data:    data,
	}
	
	jsonBytes, err := json.Marshal(response)
	if err != nil {
		return "", fmt.Errorf("failed to marshal success response: %w", err)
	}
	
	return string(jsonBytes), nil
}

func (h *MCPToolHandler) errorResponse(message string) (string, error) {
	response := MCPToolResponse{
		Success: false,
		Error:   message,
	}
	
	jsonBytes, _ := json.Marshal(response)
	return string(jsonBytes), nil
}

func (h *MCPToolHandler) getSchemaSnapshotter() *engine.SchemaSnapshotter {
	// This would need to be extracted from the pipeline
	// For now, return nil and handle gracefully
	return nil
}

// MCP Tool Definition structures

type MCPToolDefinition struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Parameters  MCPToolParameters `json:"parameters"`
}

type MCPToolParameters struct {
	Type       string                      `json:"type"`
	Properties map[string]MCPToolProperty `json:"properties"`
	Required   []string                    `json:"required"`
}

type MCPToolProperty struct {
	Type        string      `json:"type"`
	Description string      `json:"description,omitempty"`
	Enum        []string    `json:"enum,omitempty"`
	Default     interface{} `json:"default,omitempty"`
}

