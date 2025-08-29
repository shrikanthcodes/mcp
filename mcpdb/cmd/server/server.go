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
	"github.com/mcpdb/mcpdb/federation"
	"github.com/mcpdb/mcpdb/llm"
	"github.com/mcpdb/mcpdb/mcp"
	"github.com/mcpdb/mcpdb/monitoring"
	"github.com/mcpdb/mcpdb/rag"
	"github.com/mcpdb/mcpdb/security"
	"github.com/mcpdb/mcpdb/visualization"
)

// MCPServer represents the MCP HTTP server
type MCPServer struct {
	config            *config.Config
	logger            *monitoring.Logger
	metrics           *monitoring.Metrics
	geminiClient      *llm.GeminiClient
	dbManager         *database.DBManager
	visualizationSvc  *visualization.VisualizationService
	chartRenderer     *visualization.ChartRenderer
	federationManager *federation.FederationManager
	ragManager        *rag.RAGManager
	securityService   *security.SecurityService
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
			Description: "Execute a natural language query and return results in natural language with optional visualizations",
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
					"includeVisualization": map[string]interface{}{
						"type":        "boolean",
						"description": "Whether to include AI-generated visualizations in the response",
						"default":     false,
					},
					"chartTypes": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional array of preferred chart types (bar, line, pie, scatter, table)",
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
		{
			Name:        "generate_visualization",
			Description: "Generate AI-powered visualizations from query results",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"databaseName": map[string]interface{}{
						"type":        "string",
						"description": "Name of the database file (without .db extension)",
					},
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Natural language query to execute and visualize",
					},
					"chartTypes": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional array of preferred chart types (bar, line, pie, scatter, table)",
					},
				},
				"required": []string{"databaseName", "query"},
			},
		},
		{
			Name:        "execute_federated_query",
			Description: "Execute natural language queries across multiple database sources with intelligent merging",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Natural language query to execute across multiple data sources",
					},
					"dataSources": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional array of data source names to query (defaults to all available)",
					},
					"includeVisualization": map[string]interface{}{
						"type":        "boolean",
						"description": "Whether to include AI-generated visualizations in the response",
						"default":     false,
					},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "copilot_chat",
			Description: "AI-powered database assistant with full context awareness and conversation memory",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"message": map[string]interface{}{
						"type":        "string",
						"description": "Your message or question about the database",
					},
					"conversationId": map[string]interface{}{
						"type":        "string",
						"description": "Optional conversation ID for continuing an existing conversation",
					},
					"userId": map[string]interface{}{
						"type":        "string",
						"description": "Optional user ID for personalization",
					},
					"dataSources": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional array of data source names to focus on",
					},
					"includeVisualization": map[string]interface{}{
						"type":        "boolean",
						"description": "Whether to include visualization suggestions",
						"default":     true,
					},
				},
				"required": []string{"message"},
			},
		},
		{
			Name:        "get_security_events",
			Description: "Retrieve security events with filtering and pagination",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"eventTypes": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional array of event types to filter by",
					},
					"severities": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional array of severities to filter by (info, low, medium, high, critical)",
					},
					"userId": map[string]interface{}{
						"type":        "string",
						"description": "Optional user ID to filter by",
					},
					"startTime": map[string]interface{}{
						"type":        "string",
						"description": "Optional start time in RFC3339 format",
					},
					"endTime": map[string]interface{}{
						"type":        "string",
						"description": "Optional end time in RFC3339 format",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "Maximum number of events to return",
						"default":     100,
					},
					"offset": map[string]interface{}{
						"type":        "integer",
						"description": "Number of events to skip",
						"default":     0,
					},
				},
			},
		},
		{
			Name:        "get_security_alerts",
			Description: "Retrieve security alerts with filtering and pagination",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"severities": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional array of severities to filter by",
					},
					"statuses": map[string]interface{}{
						"type":        "array",
						"items":       map[string]interface{}{"type": "string"},
						"description": "Optional array of statuses to filter by (open, acknowledged, resolved, closed)",
					},
					"startTime": map[string]interface{}{
						"type":        "string",
						"description": "Optional start time in RFC3339 format",
					},
					"endTime": map[string]interface{}{
						"type":        "string",
						"description": "Optional end time in RFC3339 format",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": "Maximum number of alerts to return",
						"default":     50,
					},
					"offset": map[string]interface{}{
						"type":        "integer",
						"description": "Number of alerts to skip",
						"default":     0,
					},
				},
			},
		},
		{
			Name:        "get_security_metrics",
			Description: "Retrieve security metrics for a specified time range",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"timeRange": map[string]interface{}{
						"type":        "string",
						"description": "Time range for metrics (e.g., '24h', '7d', '30d')",
						"default":     "24h",
					},
				},
			},
		},
		{
			Name:        "get_compliance_report",
			Description: "Generate a compliance report for specified framework and period",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"framework": map[string]interface{}{
						"type":        "string",
						"description": "Compliance framework (soc2, hipaa, pci, gdpr)",
						"enum":        []string{"soc2", "hipaa", "pci", "gdpr"},
						"default":     "soc2",
					},
					"period": map[string]interface{}{
						"type":        "string",
						"description": "Reporting period (e.g., '2024-Q1', '2024-01', 'last-month')",
						"default":     "current-month",
					},
				},
			},
		},
		{
			Name:        "update_alert_status",
			Description: "Update the status of a security alert",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"alertId": map[string]interface{}{
						"type":        "string",
						"description": "ID of the alert to update",
					},
					"status": map[string]interface{}{
						"type":        "string",
						"description": "New status for the alert",
						"enum":        []string{"open", "acknowledged", "resolved", "closed"},
					},
				},
				"required": []string{"alertId", "status"},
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
	case "generate_visualization":
		return s.handleGenerateVisualization(ctx, req)
	case "execute_federated_query":
		return s.handleExecuteFederatedQuery(ctx, req)
	case "copilot_chat":
		return s.handleCopilotChat(ctx, req)
	case "get_security_events":
		return s.handleGetSecurityEvents(ctx, req)
	case "get_security_alerts":
		return s.handleGetSecurityAlerts(ctx, req)
	case "get_security_metrics":
		return s.handleGetSecurityMetrics(ctx, req)
	case "get_compliance_report":
		return s.handleGetComplianceReport(ctx, req)
	case "update_alert_status":
		return s.handleUpdateAlertStatus(ctx, req)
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

	// Check if visualizations are requested
	includeVisualization := false
	if visParam, ok := req.Arguments["includeVisualization"].(bool); ok {
		includeVisualization = visParam
	}

	result, err := s.executeQueryNaturalLanguage(ctx, databaseName, query)
	if err != nil {
		return nil, err
	}

	content := []mcp.ToolContent{
		{Type: "text", Text: fmt.Sprintf("Query: %s\n\nSQL: %s\n\nSummary: %s",
			result.Query, result.SQL, result.Summary)},
	}

	if result.Insights != "" {
		content[0].Text += fmt.Sprintf("\n\nInsights: %s", result.Insights)
	}

	// Add visualizations if requested and available
	if includeVisualization && s.visualizationSvc != nil {
		visResult, err := s.visualizationSvc.GenerateVisualization(ctx, query, &result.RawResult, "")
		if err != nil {
			// Log error but don't fail the entire request
			s.logger.Warn("Failed to generate visualizations", "error", err)
		} else {
			// Add visualization specs as structured data
			for _, vis := range visResult.Visualizations {
				visJSON, _ := json.Marshal(vis)
				content = append(content, mcp.ToolContent{
					Type:     "text",
					Text:     fmt.Sprintf("Visualization: %s\n%s", vis.Title, string(visJSON)),
					MimeType: "application/json",
				})

				// Generate HTML for web display
				if s.chartRenderer != nil {
					html, err := s.chartRenderer.RenderChart(&vis)
					if err == nil {
						content = append(content, mcp.ToolContent{
							Type:     "text",
							Text:     html,
							MimeType: "text/html",
						})
					}
				}
			}
		}
	}

	return &mcp.CallToolResult{
		Content: content,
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

func (s *MCPServer) handleGenerateVisualization(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	if s.visualizationSvc == nil {
		return nil, fmt.Errorf("visualization service not available")
	}

	// Get database schema for context
	schema, err := s.getDatabaseSchema(ctx, databaseName)
	if err != nil {
		return nil, fmt.Errorf("failed to get database schema: %w", err)
	}

	// Generate SQL from natural language
	sqlQuery, err := s.geminiClient.GenerateSQL(query, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to generate SQL: %w", err)
	}

	// Execute the SQL query
	queryResult, err := s.executeSQL(ctx, databaseName, sqlQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to execute SQL: %w", err)
	}

	// Generate visualizations
	visResult, err := s.visualizationSvc.GenerateVisualization(ctx, query, queryResult, schema)
	if err != nil {
		return nil, fmt.Errorf("failed to generate visualization: %w", err)
	}

	// Prepare content for response
	content := []mcp.ToolContent{
		{Type: "text", Text: fmt.Sprintf("Query: %s\n\nSQL: %s\n\nSummary: %s",
			visResult.Query, visResult.SQL, visResult.Summary)},
	}

	// Add visualization specs as structured data
	for _, vis := range visResult.Visualizations {
		visJSON, _ := json.Marshal(vis)
		content = append(content, mcp.ToolContent{
			Type:     "text",
			Text:     fmt.Sprintf("Visualization: %s\n%s", vis.Title, string(visJSON)),
			MimeType: "application/json",
		})

		// Generate HTML for web display
		if s.chartRenderer != nil {
			html, err := s.chartRenderer.RenderChart(&vis)
			if err == nil {
				content = append(content, mcp.ToolContent{
					Type:     "text",
					Text:     html,
					MimeType: "text/html",
				})
			}
		}
	}

	return &mcp.CallToolResult{
		Content: content,
	}, nil
}

func (s *MCPServer) handleExecuteFederatedQuery(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	query, ok := req.Arguments["query"].(string)
	if !ok {
		return nil, fmt.Errorf("query is required")
	}

	if s.federationManager == nil {
		return nil, fmt.Errorf("federation service not available")
	}

	// Execute federated query
	result, err := s.federationManager.ExecuteFederatedQuery(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to execute federated query: %w", err)
	}

	// Prepare content for response
	content := []mcp.ToolContent{
		{Type: "text", Text: fmt.Sprintf("Federated Query: %s\n\nSources Used: %v\nTotal Rows: %d\nExecution Time: %v\nStatus: %s",
			result.NaturalQuery, result.SourcesUsed, result.RowCount, result.ExecutionTime, result.Status)},
	}

	if result.Error != "" {
		content[0].Text += fmt.Sprintf("\n\nError: %s", result.Error)
	}

	// Add merged data as JSON
	if len(result.MergedRows) > 0 {
		resultJSON, _ := json.Marshal(result.MergedRows)
		content = append(content, mcp.ToolContent{
			Type:     "text",
			Text:     fmt.Sprintf("Merged Results:\n%s", string(resultJSON)),
			MimeType: "application/json",
		})
	}

	// Add visualizations if requested
	includeVisualization := false
	if visParam, ok := req.Arguments["includeVisualization"].(bool); ok {
		includeVisualization = visParam
	}

	if includeVisualization && s.visualizationSvc != nil && len(result.MergedRows) > 0 {
		// Create a mock query result for visualization
		mockQueryResult := &mcp.QueryResult{
			SQL:      "Federated Query Result",
			RowCount: len(result.MergedRows),
		}

		if len(result.MergedRows) > 0 {
			// Extract column names from the first row
			var columns []string
			for col := range result.MergedRows[0] {
				columns = append(columns, col)
			}
			mockQueryResult.Columns = columns

			// Convert rows to the expected format
			for _, row := range result.MergedRows {
				var values []interface{}
				for _, col := range columns {
					values = append(values, row[col])
				}
				mockQueryResult.Rows = append(mockQueryResult.Rows, values)
			}
		}

		visResult, err := s.visualizationSvc.GenerateVisualization(ctx, query, mockQueryResult, "")
		if err != nil {
			s.logger.Warn("Failed to generate visualizations for federated query", "error", err)
		} else {
			// Add visualization specs
			for _, vis := range visResult.Visualizations {
				visJSON, _ := json.Marshal(vis)
				content = append(content, mcp.ToolContent{
					Type:     "text",
					Text:     fmt.Sprintf("Federated Visualization: %s\n%s", vis.Title, string(visJSON)),
					MimeType: "application/json",
				})

				// Generate HTML for web display
				if s.chartRenderer != nil {
					html, err := s.chartRenderer.RenderChart(&vis)
					if err == nil {
						content = append(content, mcp.ToolContent{
							Type:     "text",
							Text:     html,
							MimeType: "text/html",
						})
					}
				}
			}
		}
	}

	return &mcp.CallToolResult{
		Content: content,
	}, nil
}

func (s *MCPServer) handleCopilotChat(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	message, ok := req.Arguments["message"].(string)
	if !ok {
		return nil, fmt.Errorf("message is required")
	}

	if s.ragManager == nil {
		return nil, fmt.Errorf("RAG service not available")
	}

	// Extract optional parameters
	conversationID := ""
	if cid, ok := req.Arguments["conversationId"].(string); ok {
		conversationID = cid
	}

	userID := ""
	if uid, ok := req.Arguments["userId"].(string); ok {
		userID = uid
	}

	var dataSources []string
	if ds, ok := req.Arguments["dataSources"].([]interface{}); ok {
		for _, d := range ds {
			if source, ok := d.(string); ok {
				dataSources = append(dataSources, source)
			}
		}
	}

	includeVisualization := true
	if iv, ok := req.Arguments["includeVisualization"].(bool); ok {
		includeVisualization = iv
	}

	// Create RAG request
	ragReq := &rag.RAGRequest{
		Query:                message,
		ConversationID:       conversationID,
		UserID:               userID,
		DataSources:          dataSources,
		IncludeVisualization: includeVisualization,
	}

	// Process the request
	response, err := s.ragManager.ProcessQuery(ctx, ragReq)
	if err != nil {
		return nil, fmt.Errorf("failed to process copilot request: %w", err)
	}

	// Prepare content for response
	content := []mcp.ToolContent{
		{Type: "text", Text: fmt.Sprintf("🤖 Copilot Response:\n\n%s\n\nProcessing time: %v | Tokens used: %d",
			response.Response, response.ProcessingTime, response.Tokens)},
	}

	// Add conversation ID if this is a new conversation
	if conversationID == "" && response.ConversationID != "" {
		content[0].Text += fmt.Sprintf("\n\n💬 Conversation ID: %s", response.ConversationID)
	}

	// Add retrieved documents information
	if len(response.RetrievedDocs) > 0 {
		docsInfo := "📚 Retrieved Information:\n"
		for i, doc := range response.RetrievedDocs {
			if i >= 3 { // Limit to top 3 for brevity
				docsInfo += "... and more"
				break
			}
			docsInfo += fmt.Sprintf("• %s (%.2f relevance)\n", doc.Document.Content[:100], doc.Score)
		}
		content = append(content, mcp.ToolContent{
			Type:     "text",
			Text:     docsInfo,
			MimeType: "text/plain",
		})
	}

	// Add suggested queries
	if len(response.SuggestedQueries) > 0 {
		suggestions := "💡 Suggested Follow-ups:\n"
		for _, query := range response.SuggestedQueries {
			suggestions += fmt.Sprintf("• %s\n", query)
		}
		content = append(content, mcp.ToolContent{
			Type:     "text",
			Text:     suggestions,
			MimeType: "text/plain",
		})
	}

	// Add data queries that were suggested
	if len(response.DataQueries) > 0 {
		queries := "🔍 Suggested Data Queries:\n"
		for _, query := range response.DataQueries {
			queries += fmt.Sprintf("• %s\n", query)
		}
		content = append(content, mcp.ToolContent{
			Type:     "text",
			Text:     queries,
			MimeType: "text/plain",
		})
	}

	// Add visualization suggestions
	if len(response.Visualizations) > 0 {
		for _, vis := range response.Visualizations {
			visInfo := fmt.Sprintf("📊 Visualization Suggestion:\n• Type: %s\n• Title: %s\n• Description: %s",
				vis.Type, vis.Title, vis.Description)

			content = append(content, mcp.ToolContent{
				Type:     "text",
				Text:     visInfo,
				MimeType: "text/plain",
			})
		}
	}

	return &mcp.CallToolResult{
		Content: content,
	}, nil
}

func (s *MCPServer) handleGetSecurityEvents(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.securityService == nil {
		return nil, fmt.Errorf("security service not available")
	}

	// Parse filter parameters
	filter := security.EventFilter{}

	if eventTypes, ok := req.Arguments["eventTypes"].([]interface{}); ok {
		for _, et := range eventTypes {
			if eventType, ok := et.(string); ok {
				filter.EventTypes = append(filter.EventTypes, security.SecurityEventType(eventType))
			}
		}
	}

	if severities, ok := req.Arguments["severities"].([]interface{}); ok {
		for _, sev := range severities {
			if severity, ok := sev.(string); ok {
				filter.Severities = append(filter.Severities, security.SecuritySeverity(severity))
			}
		}
	}

	if userID, ok := req.Arguments["userId"].(string); ok {
		filter.UserID = userID
	}

	if startTime, ok := req.Arguments["startTime"].(string); ok {
		if t, err := time.Parse(time.RFC3339, startTime); err == nil {
			filter.StartTime = &t
		}
	}

	if endTime, ok := req.Arguments["endTime"].(string); ok {
		if t, err := time.Parse(time.RFC3339, endTime); err == nil {
			filter.EndTime = &t
		}
	}

	if limit, ok := req.Arguments["limit"].(float64); ok {
		filter.Limit = int(limit)
	}

	if offset, ok := req.Arguments["offset"].(float64); ok {
		filter.Offset = int(offset)
	}

	events, err := s.securityService.GetSecurityEvents(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to get security events: %w", err)
	}

	// Format events for response
	eventStrings := make([]string, len(events))
	for i, event := range events {
		eventStrings[i] = fmt.Sprintf("• %s [%s] %s (Risk: %d) - %s",
			event.Timestamp.Format(time.RFC3339), event.Severity, event.Type, event.RiskScore, event.Description)
	}

	content := []mcp.ToolContent{
		{
			Type: "text",
			Text: fmt.Sprintf("🔒 Security Events (%d found):\n\n%s",
				len(events), strings.Join(eventStrings, "\n")),
		},
	}

	return &mcp.CallToolResult{
		Content: content,
	}, nil
}

func (s *MCPServer) handleGetSecurityAlerts(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.securityService == nil {
		return nil, fmt.Errorf("security service not available")
	}

	// Parse filter parameters
	filter := security.AlertFilter{}

	if severities, ok := req.Arguments["severities"].([]interface{}); ok {
		for _, sev := range severities {
			if severity, ok := sev.(string); ok {
				filter.Severities = append(filter.Severities, security.SecuritySeverity(severity))
			}
		}
	}

	if statuses, ok := req.Arguments["statuses"].([]interface{}); ok {
		for _, stat := range statuses {
			if status, ok := stat.(string); ok {
				filter.Statuses = append(filter.Statuses, security.AlertStatus(status))
			}
		}
	}

	if startTime, ok := req.Arguments["startTime"].(string); ok {
		if t, err := time.Parse(time.RFC3339, startTime); err == nil {
			filter.StartTime = &t
		}
	}

	if endTime, ok := req.Arguments["endTime"].(string); ok {
		if t, err := time.Parse(time.RFC3339, endTime); err == nil {
			filter.EndTime = &t
		}
	}

	if limit, ok := req.Arguments["limit"].(float64); ok {
		filter.Limit = int(limit)
	}

	if offset, ok := req.Arguments["offset"].(float64); ok {
		filter.Offset = int(offset)
	}

	alerts, err := s.securityService.GetSecurityAlerts(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to get security alerts: %w", err)
	}

	// Format alerts for response
	alertStrings := make([]string, len(alerts))
	for i, alert := range alerts {
		alertStrings[i] = fmt.Sprintf("• %s [%s] %s - %s",
			alert.CreatedAt.Format(time.RFC3339), alert.Severity, alert.Title, alert.Message)
	}

	content := []mcp.ToolContent{
		{
			Type: "text",
			Text: fmt.Sprintf("🚨 Security Alerts (%d found):\n\n%s",
				len(alerts), strings.Join(alertStrings, "\n")),
		},
	}

	return &mcp.CallToolResult{
		Content: content,
	}, nil
}

func (s *MCPServer) handleGetSecurityMetrics(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.securityService == nil {
		return nil, fmt.Errorf("security service not available")
	}

	timeRange := "24h"
	if tr, ok := req.Arguments["timeRange"].(string); ok {
		timeRange = tr
	}

	metrics, err := s.securityService.GetSecurityMetrics(ctx, timeRange)
	if err != nil {
		return nil, fmt.Errorf("failed to get security metrics: %w", err)
	}

	// Format metrics for response
	metricsText := fmt.Sprintf(`📊 Security Metrics (%s):

🔢 Event Summary:
• Total Events: %d
• Successful Logins: %d
• Failed Logins: %d
• Active Alerts: %d
• Resolved Alerts: %d

🚨 Events by Type:`,
		metrics.TimeRange, metrics.TotalEvents, metrics.SuccessfulLogins, metrics.FailedLogins,
		metrics.ActiveAlerts, metrics.ResolvedAlerts)

	for eventType, count := range metrics.EventsByType {
		metricsText += fmt.Sprintf("\n• %s: %d", eventType, count)
	}

	metricsText += "\n\n⚠️  Events by Severity:"
	for severity, count := range metrics.EventsBySeverity {
		metricsText += fmt.Sprintf("\n• %s: %d", severity, count)
	}

	if len(metrics.BlockedIPs) > 0 {
		metricsText += fmt.Sprintf("\n\n🚫 Blocked IPs (%d):", len(metrics.BlockedIPs))
		for _, ip := range metrics.BlockedIPs {
			metricsText += fmt.Sprintf("\n• %s", ip)
		}
	}

	content := []mcp.ToolContent{
		{
			Type: "text",
			Text: metricsText,
		},
	}

	return &mcp.CallToolResult{
		Content: content,
	}, nil
}

func (s *MCPServer) handleGetComplianceReport(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.securityService == nil {
		return nil, fmt.Errorf("security service not available")
	}

	framework := security.ComplianceSOC2
	if fw, ok := req.Arguments["framework"].(string); ok {
		switch fw {
		case "soc2":
			framework = security.ComplianceSOC2
		case "hipaa":
			framework = security.ComplianceHIPAA
		case "pci":
			framework = security.CompliancePCI
		case "gdpr":
			framework = security.ComplianceGDPR
		}
	}

	period := "current-month"
	if p, ok := req.Arguments["period"].(string); ok {
		period = p
	}

	report, err := s.securityService.GetComplianceReport(ctx, framework, period)
	if err != nil {
		return nil, fmt.Errorf("failed to get compliance report: %w", err)
	}

	// Format compliance report
	reportText := fmt.Sprintf(`📋 %s Compliance Report
Period: %s
Generated: %s
Status: %s
Score: %d/100

🎯 Controls Assessment:`,
		report.Framework, report.Period, report.GeneratedAt.Format(time.RFC3339),
		report.Status, report.Score)

	for _, control := range report.Controls {
		statusIcon := "❌"
		if control.Status == "compliant" {
			statusIcon = "✅"
		} else if control.Status == "partial" {
			statusIcon = "⚠️"
		}

		reportText += fmt.Sprintf("\n%s %s (%s) - Score: %d%%",
			statusIcon, control.Name, control.ControlID, control.Score)
	}

	if len(report.Recommendations) > 0 {
		reportText += "\n\n💡 Recommendations:"
		for _, rec := range report.Recommendations {
			reportText += fmt.Sprintf("\n• %s", rec)
		}
	}

	content := []mcp.ToolContent{
		{
			Type: "text",
			Text: reportText,
		},
	}

	return &mcp.CallToolResult{
		Content: content,
	}, nil
}

func (s *MCPServer) handleUpdateAlertStatus(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if s.securityService == nil {
		return nil, fmt.Errorf("security service not available")
	}

	alertID, ok := req.Arguments["alertId"].(string)
	if !ok {
		return nil, fmt.Errorf("alertId is required")
	}

	statusStr, ok := req.Arguments["status"].(string)
	if !ok {
		return nil, fmt.Errorf("status is required")
	}

	var status security.AlertStatus
	switch statusStr {
	case "open":
		status = security.AlertStatusOpen
	case "acknowledged":
		status = security.AlertStatusAcknowledged
	case "resolved":
		status = security.AlertStatusResolved
	case "closed":
		status = security.AlertStatusClosed
	default:
		return nil, fmt.Errorf("invalid status: %s", statusStr)
	}

	err := s.securityService.UpdateAlertStatus(ctx, alertID, status)
	if err != nil {
		return nil, fmt.Errorf("failed to update alert status: %w", err)
	}

	content := []mcp.ToolContent{
		{
			Type: "text",
			Text: fmt.Sprintf("✅ Alert %s status updated to %s", alertID, status),
		},
	}

	return &mcp.CallToolResult{
		Content: content,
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
