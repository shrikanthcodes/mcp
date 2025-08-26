package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/mcpdb/mcpdb/config"
	"github.com/mcpdb/mcpdb/database"
	"github.com/mcpdb/mcpdb/llm"
	"github.com/mcpdb/mcpdb/mcp"
	"github.com/mcpdb/mcpdb/monitoring"
)

// MCPServer represents the MCP HTTP server
type MCPServer struct {
	config       *config.Config
	logger       *monitoring.Logger
	metrics      *monitoring.Metrics
	geminiClient *llm.GeminiClient
	dbManager    *database.DBManager
}

// handleMCPRequest handles incoming MCP protocol requests
func (s *MCPServer) handleMCPRequest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	start := time.Now()

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req mcp.MCPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.logger.Error("Failed to decode MCP request", "error", err)
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	var response mcp.MCPResponse
	response.JSONRPC = "2.0"
	response.ID = req.ID

	// Handle MCP methods
	switch req.Method {
	case mcp.MethodInitialize:
		result, err := s.Initialize(ctx, mcp.InitializeRequest{})
		if err != nil {
			response.Error = mcp.NewMCPError(mcp.ErrorCodeInternalError, err.Error(), nil)
		} else {
			response.Result = result
		}

	case mcp.MethodListTools:
		result, err := s.ListTools(ctx)
		if err != nil {
			response.Error = mcp.NewMCPError(mcp.ErrorCodeInternalError, err.Error(), nil)
		} else {
			response.Result = result
		}

	case mcp.MethodCallTool:
		var callReq mcp.CallToolRequest
		if params, ok := req.Params.(map[string]interface{}); ok {
			if name, ok := params["name"].(string); ok {
				callReq.Name = name
			}
			if args, ok := params["arguments"].(map[string]interface{}); ok {
				callReq.Arguments = args
			}
		}

		result, err := s.CallTool(ctx, callReq)
		if err != nil {
			response.Error = mcp.NewMCPError(mcp.ErrorCodeInternalError, err.Error(), nil)
		} else {
			response.Result = result
		}

	default:
		response.Error = mcp.NewMCPError(mcp.ErrorCodeMethodNotFound, "Method not found", nil)
	}

	// Log the request
	duration := time.Since(start)
	status := http.StatusOK
	if response.Error != nil {
		status = http.StatusInternalServerError
	}

	if s.logger != nil {
		s.logger.LogMCPOperation(ctx, req.Method, getToolName(&req), duration,
			func() error {
				if response.Error != nil {
					return fmt.Errorf(response.Error.Message)
				}
				return nil
			}(), nil)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(response)
}

// Initialize implements MCP server initialization
func (s *MCPServer) Initialize(ctx context.Context, req mcp.InitializeRequest) (*mcp.InitializeResult, error) {
	return &mcp.InitializeResult{
		ProtocolVersion: "2024-11-05",
		Capabilities: mcp.ServerCapabilities{
			Tools: &mcp.ToolsCapability{
				ListChanged: false,
			},
		},
		ServerInfo: mcp.ServerInfo{
			Name:    s.config.GetServiceName(),
			Version: s.config.GetServiceVersion(),
		},
	}, nil
}

// ListTools implements MCP tools listing
func (s *MCPServer) ListTools(ctx context.Context) (*mcp.ListToolsResult, error) {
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

	return &mcp.ListToolsResult{
		Tools: tools,
	}, nil
}

// CallTool implements MCP tool execution
func (s *MCPServer) CallTool(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	switch req.Name {
	case "get_database_schema":
		return s.handleGetDatabaseSchema(ctx, req)
	case "execute_query_natural_language":
		return s.handleExecuteQueryNaturalLanguage(ctx, req)
	case "generate_ddl":
		return s.handleGenerateDDL(ctx, req)
	case "analyze_database":
		return s.handleAnalyzeDatabase(ctx, req)
	default:
		return nil, fmt.Errorf("unknown tool: %s", req.Name)
	}
}

// Tool implementations
func (s *MCPServer) handleGetDatabaseSchema(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	databaseName, ok := req.Arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	schema, err := s.getDatabaseSchema(ctx, databaseName)
	if err != nil {
		return nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: schema},
		},
	}, nil
}

func (s *MCPServer) handleExecuteQueryNaturalLanguage(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	databaseName, ok := req.Arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	query, ok := req.Arguments["query"].(string)
	if !ok {
		return nil, fmt.Errorf("query is required")
	}

	if s.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available - please set a valid api key in config.yaml")
	}

	result, err := s.executeQueryNaturalLanguage(ctx, databaseName, query)
	if err != nil {
		return nil, err
	}

	content := fmt.Sprintf("Query: %s\n\nSQL: %s\n\nSummary: %s",
		result.Query, result.SQL, result.Summary)
	if result.Insights != "" {
		content += fmt.Sprintf("\n\nInsights: %s", result.Insights)
	}

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: content},
		},
	}, nil
}

func (s *MCPServer) handleGenerateDDL(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	databaseName, ok := req.Arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	var tableNames []string
	if tableNamesArg, ok := req.Arguments["tableNames"].([]interface{}); ok {
		for _, tn := range tableNamesArg {
			if name, ok := tn.(string); ok {
				tableNames = append(tableNames, name)
			}
		}
	}

	ddl, err := s.generateDDL(ctx, databaseName, tableNames...)
	if err != nil {
		return nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.ToolContent{
			{Type: "text", Text: ddl},
		},
	}, nil
}

func (s *MCPServer) handleAnalyzeDatabase(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	databaseName, ok := req.Arguments["databaseName"].(string)
	if !ok {
		return nil, fmt.Errorf("databaseName is required")
	}

	if s.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available - please set a valid api key in config.yaml")
	}

	schema, err := s.getDatabaseSchema(ctx, databaseName)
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

// Helper functions
func (s *MCPServer) getDatabaseSchema(ctx context.Context, databaseName string) (string, error) {
	err := s.wrapDatabaseOperation(ctx, "get_schema", databaseName, func() error {
		_, err := s.getSchemaInternal(databaseName)
		return err
	})

	if err != nil {
		return "", err
	}

	schema, _ := s.getSchemaInternal(databaseName)
	return schema, nil
}

func (s *MCPServer) getSchemaInternal(databaseName string) (string, error) {
	dbPath := filepath.Join(s.config.Databases.DefaultPath, databaseName)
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

func (s *MCPServer) executeQueryNaturalLanguage(ctx context.Context, databaseName, naturalLanguageQuery string) (*mcp.NaturalLanguageResult, error) {
	// Get database schema for context
	schema, err := s.getDatabaseSchema(ctx, databaseName)
	if err != nil {
		return nil, fmt.Errorf("failed to get database schema: %w", err)
	}

	// Generate SQL from natural language
	sqlQuery, err := s.geminiClient.GenerateSQL(naturalLanguageQuery, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to generate SQL: %w", err)
	}

	// Execute the SQL query
	queryResult, err := s.executeSQL(ctx, databaseName, sqlQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to execute SQL: %w", err)
	}

	// Generate natural language summary
	summary, err := s.geminiClient.GenerateNaturalLanguageResponse(naturalLanguageQuery, queryResult, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to generate summary: %w", err)
	}

	return &mcp.NaturalLanguageResult{
		Query:     naturalLanguageQuery,
		SQL:       sqlQuery,
		Summary:   summary,
		Insights:  "",
		RawResult: *queryResult,
	}, nil
}

func (s *MCPServer) executeSQL(ctx context.Context, databaseName, sqlQuery string) (*mcp.QueryResult, error) {
	dbPath := filepath.Join(s.config.Databases.DefaultPath, databaseName)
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

func (s *MCPServer) generateDDL(ctx context.Context, databaseName string, tableNames ...string) (string, error) {
	if s.dbManager == nil {
		return "", fmt.Errorf("database manager not initialized")
	}

	pool := s.dbManager.GetConnectionPool()
	schemaService := database.NewSchemaService(pool)
	return schemaService.GenerateDDL(databaseName, tableNames...)
}

// Utility functions
func (s *MCPServer) wrapDatabaseOperation(ctx context.Context, operation, database string, fn func() error) error {
	if s.metrics == nil && s.logger == nil {
		return fn()
	}

	start := time.Now()
	err := fn()
	duration := time.Since(start)

	if s.metrics != nil {
		s.metrics.RecordDatabaseOperation(operation, database, duration, err, s.config.GetServiceName())
	}

	if s.logger != nil {
		s.logger.LogDatabaseOperation(ctx, operation, database, duration, err, nil)
	}

	return err
}

func getToolName(req *mcp.MCPRequest) string {
	if req.Method != mcp.MethodCallTool {
		return ""
	}

	if params, ok := req.Params.(map[string]interface{}); ok {
		if name, ok := params["name"].(string); ok {
			return name
		}
	}

	return "unknown"
}
