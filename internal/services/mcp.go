package services

import (
	"context"
	"fmt"

	"github.com/mcpdb/mcpdb/internal/config"
	"github.com/mcpdb/mcpdb/internal/llm"
	"github.com/mcpdb/mcpdb/internal/mcp"
)

// MCPService provides shared MCP tool implementations
type MCPService struct {
	config          *config.Config
	databaseService *DatabaseService
	geminiClient    *llm.GeminiClient
}

// NewMCPService creates a new MCP service
func NewMCPService(cfg *config.Config, dbService *DatabaseService, geminiClient *llm.GeminiClient) *MCPService {
	return &MCPService{
		config:          cfg,
		databaseService: dbService,
		geminiClient:    geminiClient,
	}
}

// GetTools returns the list of available MCP tools
func (s *MCPService) GetTools() []mcp.MCPTool {
	return []mcp.MCPTool{
		{
			Name:        "get_database_schema",
			Description: "Get the schema of a database including all tables and their columns",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"databaseName": map[string]interface{}{
						"type":        "string",
						"description": "Name of the database file (without .db extension)",
					},
				},
				"required": []string{"databaseName"},
			},
		},
		{
			Name:        "execute_query_natural_language",
			Description: "Execute a natural language query and return results in natural language",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"databaseName": map[string]interface{}{
						"type":        "string",
						"description": "Name of the database file (without .db extension)",
					},
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Natural language query to execute",
					},
				},
				"required": []string{"databaseName", "query"},
			},
		},
		{
			Name:        "generate_ddl",
			Description: "Generate DDL statements for database tables",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"databaseName": map[string]interface{}{
						"type":        "string",
						"description": "Name of the database file (without .db extension)",
					},
					"tableNames": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional list of table names to generate DDL for",
					},
				},
				"required": []string{"databaseName"},
			},
		},
		{
			Name:        "analyze_database",
			Description: "Provide AI-powered analysis of the database structure and content",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"databaseName": map[string]interface{}{
						"type":        "string",
						"description": "Name of the database file (without .db extension)",
					},
				},
				"required": []string{"databaseName"},
			},
		},
	}
}

// ExecuteTool executes a specified MCP tool
func (s *MCPService) ExecuteTool(ctx context.Context, toolName string, arguments map[string]interface{}) (*mcp.CallToolResult, error) {
	switch toolName {
	case "get_database_schema":
		return s.handleGetDatabaseSchema(ctx, arguments)
	case "execute_query_natural_language":
		return s.handleExecuteQueryNaturalLanguage(ctx, arguments)
	case "generate_ddl":
		return s.handleGenerateDDL(ctx, arguments)
	case "analyze_database":
		return s.handleAnalyzeDatabase(ctx, arguments)
	default:
		return nil, fmt.Errorf("unknown tool: %s", toolName)
	}
}

func (s *MCPService) handleGetDatabaseSchema(ctx context.Context, arguments map[string]interface{}) (*mcp.CallToolResult, error) {
	databaseName, ok := arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	schema, err := s.databaseService.GetSchema(ctx, databaseName)
	if err != nil {
		return nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: schema},
		},
	}, nil
}

func (s *MCPService) handleExecuteQueryNaturalLanguage(ctx context.Context, arguments map[string]interface{}) (*mcp.CallToolResult, error) {
	databaseName, ok := arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	query, ok := arguments["query"].(string)
	if !ok {
		return nil, fmt.Errorf("query is required")
	}

	if s.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available - please set a valid api key in config.yaml")
	}

	// Get database schema for context
	schema, err := s.databaseService.GetSchema(ctx, databaseName)
	if err != nil {
		return nil, fmt.Errorf("failed to get database schema: %w", err)
	}

	// Generate SQL from natural language
	sqlQuery, err := s.geminiClient.GenerateSQL(query, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to generate SQL: %w", err)
	}

	// Execute the SQL query
	queryResult, err := s.databaseService.ExecuteSQL(ctx, databaseName, sqlQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to execute SQL: %w", err)
	}

	// Generate natural language summary
	summary, err := s.geminiClient.GenerateNaturalLanguageResponse(query, queryResult, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to generate summary: %w", err)
	}

	content := fmt.Sprintf("Query: %s\n\nSQL: %s\n\nSummary: %s", query, sqlQuery, summary)

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: content},
		},
	}, nil
}

func (s *MCPService) handleGenerateDDL(ctx context.Context, arguments map[string]interface{}) (*mcp.CallToolResult, error) {
	databaseName, ok := arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	// This is a simplified implementation - in a full implementation,
	// you would use the database schema service to generate proper DDL
	ddl := fmt.Sprintf("-- DDL for database: %s\n-- (Implementation needed)", databaseName)

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: ddl},
		},
	}, nil
}

func (s *MCPService) handleAnalyzeDatabase(ctx context.Context, arguments map[string]interface{}) (*mcp.CallToolResult, error) {
	databaseName, ok := arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	if s.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available - please set a valid api key in config.yaml")
	}

	schema, err := s.databaseService.GetSchema(ctx, databaseName)
	if err != nil {
		return nil, err
	}

	analysis, err := s.geminiClient.AnalyzeSchema(schema)
	if err != nil {
		return nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: analysis},
		},
	}, nil
}
