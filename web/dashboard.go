package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/mcpdb/mcpdb/internal/config"
	"github.com/mcpdb/mcpdb/internal/database"
	"github.com/mcpdb/mcpdb/internal/federation"
	"github.com/mcpdb/mcpdb/internal/llm"
	"github.com/mcpdb/mcpdb/internal/mcp"
	"github.com/mcpdb/mcpdb/internal/monitoring"
	"github.com/mcpdb/mcpdb/internal/rag"
	"github.com/mcpdb/mcpdb/internal/security"
	"github.com/mcpdb/mcpdb/internal/visualization"
)

// DashboardHandler provides web UI for MCPDB features
type DashboardHandler struct {
	config            *config.Config
	dbManager         *database.DBManager
	geminiClient      *llm.GeminiClient
	visualizationSvc  *visualization.VisualizationService
	federationManager *federation.FederationManager
	ragManager        *rag.RAGManager
	securityService   *security.SecurityService
	logger            *monitoring.Logger
	metrics           *monitoring.Metrics
}

// NewDashboardHandler creates a new dashboard handler
func NewDashboardHandler(
	config *config.Config,
	dbManager *database.DBManager,
	geminiClient *llm.GeminiClient,
	visualizationSvc *visualization.VisualizationService,
	federationManager *federation.FederationManager,
	ragManager *rag.RAGManager,
	securityService *security.SecurityService,
	logger *monitoring.Logger,
	metrics *monitoring.Metrics,
) *DashboardHandler {
	return &DashboardHandler{
		config:            config,
		dbManager:         dbManager,
		geminiClient:      geminiClient,
		visualizationSvc:  visualizationSvc,
		federationManager: federationManager,
		ragManager:        ragManager,
		securityService:   securityService,
		logger:            logger,
		metrics:           metrics,
	}
}

// Dashboard shows the main dashboard
func (dh *DashboardHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	data := map[string]interface{}{
		"Title":                "MCPDB Dashboard",
		"ServiceName":          dh.config.Service.Name,
		"ServiceVersion":       dh.config.Service.Version,
		"Environment":          dh.config.Service.Env,
		"VisualizationEnabled": dh.config.Visualization.Enabled,
		"FederationEnabled":    true, // TODO: Add Enabled field to FederationConfig
		"RAGEnabled":           true, // TODO: Add Enabled field to RAGConfig
		"SecurityEnabled":      dh.config.Security.Enabled,
	}

	dh.renderTemplate(w, "dashboard.html", data)
}

// SecurityDashboard shows security monitoring dashboard
func (dh *DashboardHandler) SecurityDashboard(w http.ResponseWriter, r *http.Request) {
	if !dh.config.Security.Enabled {
		http.Error(w, "Security monitoring not enabled", http.StatusServiceUnavailable)
		return
	}

	// Get recent security metrics
	metrics, err := dh.securityService.GetSecurityMetrics(r.Context(), "24h")
	if err != nil {
		dh.logger.Error("Failed to get security metrics", "error", err)
		http.Error(w, "Failed to load security metrics", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"Title":     "Security Dashboard",
		"Metrics":   metrics,
		"TimeRange": "24h",
	}

	dh.renderTemplate(w, "security_dashboard.html", data)
}

// SecurityEventsAPI returns security events as JSON
func (dh *DashboardHandler) SecurityEventsAPI(w http.ResponseWriter, r *http.Request) {
	if !dh.config.Security.Enabled {
		http.Error(w, "Security monitoring not enabled", http.StatusServiceUnavailable)
		return
	}

	// Parse query parameters
	filter := security.EventFilter{}
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil {
			filter.Limit = limit
		}
	}
	if offsetStr := r.URL.Query().Get("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil {
			filter.Offset = offset
		}
	}
	if severities, ok := r.URL.Query()["severity"]; ok {
		for _, severity := range severities {
			filter.Severities = append(filter.Severities, security.SecuritySeverity(severity))
		}
	}

	events, err := dh.securityService.GetSecurityEvents(r.Context(), filter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(events)
}

// CopilotChat shows the AI copilot chat interface
func (dh *DashboardHandler) CopilotChat(w http.ResponseWriter, r *http.Request) {
	// TODO: Add Enabled field to RAGConfig
	// if !dh.config.RAG.Enabled {
	// 	http.Error(w, "RAG/Copilot not enabled", http.StatusServiceUnavailable)
	// 	return
	// }

	conversationID := r.URL.Query().Get("conversation_id")
	data := map[string]interface{}{
		"Title":                "AI Copilot Chat",
		"ConversationID":       conversationID,
		"RAGEnabled":           true, // TODO: Add Enabled field to RAGConfig
		"VisualizationEnabled": dh.config.Visualization.Enabled,
	}

	dh.renderTemplate(w, "copilot_chat.html", data)
}

// CopilotChatAPI handles copilot chat messages
func (dh *DashboardHandler) CopilotChatAPI(w http.ResponseWriter, r *http.Request) {
	// TODO: Add Enabled field to RAGConfig
	// if !dh.config.RAG.Enabled {
	// 	http.Error(w, "RAG/Copilot not enabled", http.StatusServiceUnavailable)
	// 	return
	// }

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Message              string `json:"message"`
		ConversationID       string `json:"conversation_id,omitempty"`
		UserID               string `json:"user_id,omitempty"`
		IncludeVisualization bool   `json:"include_visualization,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Message == "" {
		http.Error(w, "Message is required", http.StatusBadRequest)
		return
	}

	// Create RAG request
	ragReq := &rag.RAGRequest{
		Query:                req.Message,
		ConversationID:       req.ConversationID,
		UserID:               req.UserID,
		IncludeVisualization: req.IncludeVisualization,
	}

	// Process the request
	response, err := dh.ragManager.ProcessQuery(r.Context(), ragReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to process request: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"response":          response.Response,
		"conversation_id":   response.ConversationID,
		"processing_time":   response.ProcessingTime.String(),
		"tokens":            response.Tokens,
		"suggested_queries": response.SuggestedQueries,
		"data_queries":      response.DataQueries,
		"visualizations":    response.Visualizations,
	})
}

// VisualizationDashboard shows visualization tools
func (dh *DashboardHandler) VisualizationDashboard(w http.ResponseWriter, r *http.Request) {
	if !dh.config.Visualization.Enabled {
		http.Error(w, "Visualization not enabled", http.StatusServiceUnavailable)
		return
	}

	data := map[string]interface{}{
		"Title":                "Data Visualization",
		"VisualizationEnabled": dh.config.Visualization.Enabled,
		"DefaultChartType":     dh.config.Visualization.DefaultChartType,
		"Theme":                dh.config.Visualization.Theme,
	}

	dh.renderTemplate(w, "visualization_dashboard.html", data)
}

// FederationDashboard shows multi-source query tools
func (dh *DashboardHandler) FederationDashboard(w http.ResponseWriter, r *http.Request) {
	// TODO: Add Enabled field to FederationConfig
	// if !dh.config.Federation.Enabled {
	// 	http.Error(w, "Federation not enabled", http.StatusServiceUnavailable)
	// 	return
	// }

	data := map[string]interface{}{
		"Title":                "Multi-Source Queries",
		"FederationEnabled":    true, // TODO: Add Enabled field to FederationConfig
		"MaxConcurrentQueries": dh.config.Federation.MaxConcurrentQueries,
	}

	dh.renderTemplate(w, "federation_dashboard.html", data)
}

// ComplianceReport shows compliance reports
func (dh *DashboardHandler) ComplianceReport(w http.ResponseWriter, r *http.Request) {
	if !dh.config.Security.Enabled {
		http.Error(w, "Security monitoring not enabled", http.StatusServiceUnavailable)
		return
	}

	framework := security.ComplianceSOC2
	if fw := r.URL.Query().Get("framework"); fw != "" {
		switch fw {
		case "hipaa":
			framework = security.ComplianceHIPAA
		case "pci":
			framework = security.CompliancePCI
		case "gdpr":
			framework = security.ComplianceGDPR
		}
	}

	period := "current-month"
	if p := r.URL.Query().Get("period"); p != "" {
		period = p
	}

	report, err := dh.securityService.GetComplianceReport(r.Context(), framework, period)
	if err != nil {
		dh.logger.Error("Failed to get compliance report", "error", err)
		http.Error(w, "Failed to load compliance report", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"Title":     "Compliance Report",
		"Report":    report,
		"Framework": string(framework),
		"Period":    period,
	}

	dh.renderTemplate(w, "compliance_report.html", data)
}

// SystemMetrics shows system performance metrics
func (dh *DashboardHandler) SystemMetrics(w http.ResponseWriter, r *http.Request) {
	data := map[string]interface{}{
		"Title":          "System Metrics",
		"ServiceName":    dh.config.Service.Name,
		"ServiceVersion": dh.config.Service.Version,
		"Environment":    dh.config.Service.Env,
	}

	dh.renderTemplate(w, "system_metrics.html", data)
}

// QueryInterface shows the database query interface
func (dh *DashboardHandler) QueryInterface(w http.ResponseWriter, r *http.Request) {
	data := map[string]interface{}{
		"Title":                "Database Query Interface",
		"VisualizationEnabled": dh.config.Visualization.Enabled,
		"FederationEnabled":    true, // TODO: Add Enabled field to FederationConfig
		"RAGEnabled":           true, // TODO: Add Enabled field to RAGConfig
	}

	dh.renderTemplate(w, "query_interface.html", data)
}

// ExecuteQueryAPI handles database query execution
func (dh *DashboardHandler) ExecuteQueryAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Query                string   `json:"query"`
		Database             string   `json:"database"`
		NaturalLanguage      bool     `json:"natural_language"`
		IncludeVisualization bool     `json:"include_visualization"`
		Federated            bool     `json:"federated"`
		DataSources          []string `json:"data_sources,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	response := map[string]interface{}{
		"success": false,
	}

	defer func() {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}()

	// Execute query based on type
	if req.Federated && true { // TODO: Add Enabled field to FederationConfig
		// Execute federated query
		// TODO: Define FederatedQueryRequest type
		// fedReq := &federation.FederatedQueryRequest{
		// 	NaturalQuery:         req.Query,
		// 	DataSources:          req.DataSources,
		// 	IncludeVisualization: req.IncludeVisualization,
		// }

		// result, err := dh.federationManager.ExecuteFederatedQuery(r.Context(), fedReq)
		// if err != nil {
		// 	response["error"] = err.Error()
		// 	return
		// }

		// response["success"] = true
		// response["result"] = result
		response["error"] = "Federated queries not yet implemented"
	} else if req.NaturalLanguage && dh.geminiClient != nil {
		// Execute natural language query
		schemaContext := "Database schema information would be extracted here"
		result, err := dh.geminiClient.GenerateNaturalLanguageResponse(req.Query, nil, schemaContext)
		if err != nil {
			response["error"] = err.Error()
			return
		}

		response["success"] = true
		response["result"] = result

		// Generate visualization if requested
		if req.IncludeVisualization && dh.config.Visualization.Enabled {
			// This would generate a mock query result for visualization
			mockResult := &mcp.QueryResult{
				Columns: []string{"x", "y"},
				Rows:    [][]interface{}{{1, 10}, {2, 20}, {3, 30}},
			}

			visResult, err := dh.visualizationSvc.GenerateVisualization(r.Context(), req.Query, mockResult, schemaContext)
			if err == nil {
				response["visualization"] = visResult
			}
		}
	} else {
		response["error"] = "Query type not supported or service not available"
	}
}

// renderTemplate renders an HTML template
func (dh *DashboardHandler) renderTemplate(w http.ResponseWriter, templateName string, data map[string]interface{}) {
	// In a real implementation, you would have actual HTML templates
	// For now, we'll return JSON for API responses

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

// SetupRoutes sets up the web dashboard routes
func (dh *DashboardHandler) SetupRoutes(mux *http.ServeMux) {
	// Main dashboard
	mux.HandleFunc("/dashboard", dh.Dashboard)

	// Security dashboard
	mux.HandleFunc("/dashboard/security", dh.SecurityDashboard)
	mux.HandleFunc("/api/security/events", dh.SecurityEventsAPI)

	// Copilot chat
	mux.HandleFunc("/dashboard/copilot", dh.CopilotChat)
	mux.HandleFunc("/api/copilot/chat", dh.CopilotChatAPI)

	// Visualization
	mux.HandleFunc("/dashboard/visualization", dh.VisualizationDashboard)

	// Federation
	mux.HandleFunc("/dashboard/federation", dh.FederationDashboard)

	// Compliance
	mux.HandleFunc("/dashboard/compliance", dh.ComplianceReport)

	// System metrics
	mux.HandleFunc("/dashboard/metrics", dh.SystemMetrics)

	// Query interface
	mux.HandleFunc("/dashboard/query", dh.QueryInterface)
	mux.HandleFunc("/api/query/execute", dh.ExecuteQueryAPI)
}
