package main

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	_ "github.com/mattn/go-sqlite3"
	"github.com/mcpdb/mcpdb/config"
	"github.com/mcpdb/mcpdb/llm"
	"github.com/mcpdb/mcpdb/mcp"
	"github.com/mcpdb/mcpdb/monitoring"
)

// MCPTool implements the MCP server interface for the CLI tool
type MCPTool struct {
	config       *config.Config
	logger       *monitoring.Logger
	geminiClient *llm.GeminiClient
}

// Initialize implements MCP server initialization
func (t *MCPTool) Initialize(ctx context.Context, req mcp.InitializeRequest) (*mcp.InitializeResult, error) {
	return &mcp.InitializeResult{
		ProtocolVersion: "2024-11-05",
		Capabilities: mcp.ServerCapabilities{
			Tools: &mcp.ToolsCapability{
				ListChanged: false,
			},
		},
		ServerInfo: mcp.ServerInfo{
			Name:    "mcpdb-tool",
			Version: t.config.GetServiceVersion(),
		},
	}, nil
}

// ListTools implements MCP tools listing
func (t *MCPTool) ListTools(ctx context.Context) (*mcp.ListToolsResult, error) {
	tools := []mcp.MCPTool{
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

	return &mcp.ListToolsResult{
		Tools: tools,
	}, nil
}

// CallTool implements MCP tool execution
func (t *MCPTool) CallTool(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	// Initialize Gemini client if needed and available
	if t.geminiClient == nil && t.config.Gemini.APIKey != "" && t.config.Gemini.APIKey != "YOUR_GEMINI_API_KEY" {
		var err error
		t.geminiClient, err = llm.NewGeminiClient(t.config.Gemini)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize Gemini client: %w", err)
		}
	}

	switch req.Name {
	case "get_database_schema":
		return t.handleGetDatabaseSchema(ctx, req)
	case "execute_query_natural_language":
		return t.handleExecuteQueryNaturalLanguage(ctx, req)
	case "analyze_database":
		return t.handleAnalyzeDatabase(ctx, req)
	default:
		return nil, fmt.Errorf("unknown tool: %s", req.Name)
	}
}

func (t *MCPTool) handleGetDatabaseSchema(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	databaseName, ok := req.Arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	schema, err := t.getDatabaseSchema(databaseName)
	if err != nil {
		return nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: schema},
		},
	}, nil
}

func (t *MCPTool) handleExecuteQueryNaturalLanguage(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	databaseName, ok := req.Arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	query, ok := req.Arguments["query"].(string)
	if !ok {
		return nil, fmt.Errorf("query is required")
	}

	if t.geminiClient == nil {
		return nil, fmt.Errorf("Gemini client not available - please set a valid API key in config.yaml")
	}

	// Get database schema for context
	schema, err := t.getDatabaseSchema(databaseName)
	if err != nil {
		return nil, fmt.Errorf("failed to get database schema: %w", err)
	}

	// Generate SQL from natural language
	sqlQuery, err := t.geminiClient.GenerateSQL(query, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to generate SQL: %w", err)
	}

	// Execute the SQL query
	queryResult, err := t.executeSQL(databaseName, sqlQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to execute SQL: %w", err)
	}

	// Generate natural language summary
	summary, err := t.geminiClient.GenerateNaturalLanguageResponse(query, queryResult, schema)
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

func (t *MCPTool) handleAnalyzeDatabase(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	databaseName, ok := req.Arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	if t.geminiClient == nil {
		return nil, fmt.Errorf("Gemini client not available - please set a valid API key in config.yaml")
	}

	schema, err := t.getDatabaseSchema(databaseName)
	if err != nil {
		return nil, err
	}

	analysis, err := t.geminiClient.AnalyzeSchema(schema)
	if err != nil {
		return nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: analysis},
		},
	}, nil
}

// Helper functions
func (t *MCPTool) getDatabaseSchema(databaseName string) (string, error) {
	dbPath := filepath.Join(t.config.Databases.DefaultPath, databaseName)
	if !strings.HasSuffix(databaseName, ".db") {
		dbPath += ".db"
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return "", fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	// Get table names
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return "", fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var schema strings.Builder
	schema.WriteString("Database Schema:\n")
	schema.WriteString("================\n\n")

	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			return "", fmt.Errorf("failed to scan table name: %w", err)
		}

		// Get table info
		tableInfo, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", tableName))
		if err != nil {
			return "", fmt.Errorf("failed to get table info for %s: %w", tableName, err)
		}

		schema.WriteString(fmt.Sprintf("Table: %s\n", tableName))
		schema.WriteString("--------------\n")
		schema.WriteString("Columns:\n")

		for tableInfo.Next() {
			var cid int
			var name, dataType string
			var notNull int
			var defaultValue sql.NullString
			var pk int

			if err := tableInfo.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
				return "", fmt.Errorf("failed to scan column info: %w", err)
			}

			constraints := []string{}
			if notNull != 0 {
				constraints = append(constraints, "NOT NULL")
			}
			if pk != 0 {
				constraints = append(constraints, "PRIMARY KEY")
			}

			constraintStr := ""
			if len(constraints) > 0 {
				constraintStr = " [" + strings.Join(constraints, ", ") + "]"
			}

			schema.WriteString(fmt.Sprintf("  - %s (%s)%s\n", name, dataType, constraintStr))
		}
		schema.WriteString("\n")
		tableInfo.Close()
	}

	return schema.String(), nil
}

func (t *MCPTool) executeSQL(databaseName, sqlQuery string) (*mcp.QueryResult, error) {
	dbPath := filepath.Join(t.config.Databases.DefaultPath, databaseName)
	if !strings.HasSuffix(databaseName, ".db") {
		dbPath += ".db"
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	rows, err := db.Query(sqlQuery)
	if err != nil {
		return &mcp.QueryResult{
			SQL:   sqlQuery,
			Error: err.Error(),
		}, nil
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	var allRows [][]interface{}
	rowCount := 0

	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		allRows = append(allRows, values)
		rowCount++
	}

	return &mcp.QueryResult{
		SQL:      sqlQuery,
		Columns:  columns,
		Rows:     allRows,
		RowCount: rowCount,
	}, nil
}
