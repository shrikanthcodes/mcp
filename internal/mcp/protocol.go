package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/mcpdb/mcpdb/internal/security"
)

// MCPTool represents a tool that can be called by the client
type MCPTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// MCPRequest represents an MCP request
type MCPRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

// MCPResponse represents an MCP response
type MCPResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *MCPError   `json:"error,omitempty"`
}

// MCPError represents an MCP error
type MCPError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// InitializeRequest represents the initialization request
type InitializeRequest struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    ClientCapabilities `json:"capabilities"`
	ClientInfo      ClientInfo         `json:"clientInfo"`
}

// ClientCapabilities represents client capabilities
type ClientCapabilities struct {
	Roots    *RootsCapability    `json:"roots,omitempty"`
	Sampling *SamplingCapability `json:"sampling,omitempty"`
}

// RootsCapability represents roots capability
type RootsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// SamplingCapability represents sampling capability
type SamplingCapability struct{}

// ClientInfo represents client information
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// InitializeResult represents the initialization result
type InitializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    ServerCapabilities `json:"capabilities"`
	ServerInfo      ServerInfo         `json:"serverInfo"`
}

// ServerCapabilities represents server capabilities
type ServerCapabilities struct {
	Tools     *ToolsCapability     `json:"tools,omitempty"`
	Resources *ResourcesCapability `json:"resources,omitempty"`
	Prompts   *PromptsCapability   `json:"prompts,omitempty"`
	Logging   *LoggingCapability   `json:"logging,omitempty"`
}

// ToolsCapability represents tools capability
type ToolsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// ResourcesCapability represents resources capability
type ResourcesCapability struct {
	Subscribe   bool `json:"subscribe,omitempty"`
	ListChanged bool `json:"listChanged,omitempty"`
}

// PromptsCapability represents prompts capability
type PromptsCapability struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// LoggingCapability represents logging capability
type LoggingCapability struct{}

// ServerInfo represents server information
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// CallToolRequest represents a call tool request
type CallToolRequest struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments,omitempty"`
}

// AuthenticatedCallToolRequest represents an authenticated call tool request
type AuthenticatedCallToolRequest struct {
	CallToolRequest
	Token     string `json:"token,omitempty"`
	UserID    string `json:"user_id,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	ClientIP  string `json:"client_ip,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
}

// CallToolResult represents a call tool result
type CallToolResult struct {
	Content []ToolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// ToolContent represents content returned by a tool
type ToolContent struct {
	Type     string      `json:"type"`
	Text     string      `json:"text,omitempty"`
	Data     interface{} `json:"data,omitempty"`
	MimeType string      `json:"mimeType,omitempty"`
}

// VisualizationSpec represents a visualization specification
type VisualizationSpec struct {
	Type        string                 `json:"type"` // "bar", "line", "pie", "scatter", "table"
	Title       string                 `json:"title"`
	Data        map[string]interface{} `json:"data"`
	Options     map[string]interface{} `json:"options,omitempty"`
	Description string                 `json:"description,omitempty"`
}

// VisualizationResult represents the result of a visualization generation
type VisualizationResult struct {
	Query                 string              `json:"query"`
	SQL                   string              `json:"sql"`
	Summary               string              `json:"summary"`
	Visualizations        []VisualizationSpec `json:"visualizations"`
	RawResult             QueryResult         `json:"raw_result"`
	RecommendedChartTypes []string            `json:"recommended_chart_types,omitempty"`
}

// ListToolsResult represents the result of listing tools
type ListToolsResult struct {
	Tools []MCPTool `json:"tools"`
}

// QueryResult represents a query execution result
type QueryResult struct {
	SQL      string          `json:"sql"`
	Columns  []string        `json:"columns"`
	Rows     [][]interface{} `json:"rows"`
	RowCount int             `json:"row_count"`
	Error    string          `json:"error,omitempty"`
}

// NaturalLanguageResult represents the AI-generated natural language response
type NaturalLanguageResult struct {
	Query     string      `json:"query"`
	SQL       string      `json:"sql"`
	Summary   string      `json:"summary"`
	Insights  string      `json:"insights"`
	RawResult QueryResult `json:"raw_result"`
}

// MCPServer interface defines the methods an MCP server must implement
type MCPServer interface {
	Initialize(req InitializeRequest) (*InitializeResult, error)
	ListTools() (*ListToolsResult, error)
	CallTool(req CallToolRequest) (*CallToolResult, error)
}

// SecureMCPServer wraps an MCPServer with security features
type SecureMCPServer struct {
	server                  MCPServer
	promptInjectionDetector *security.PromptInjectionDetector
	tokenManager            *security.TokenManager
	securityService         *security.SecurityService
	enableSecurity          bool
	blockOnInjection        bool
	requireToken            bool
}

// NewSecureMCPServer creates a new secure MCP server
func NewSecureMCPServer(server MCPServer, securityService *security.SecurityService) *SecureMCPServer {
	return &SecureMCPServer{
		server:                  server,
		promptInjectionDetector: security.NewPromptInjectionDetector(),
		securityService:         securityService,
		enableSecurity:          true,
		blockOnInjection:        true,
		requireToken:            false,
	}
}

// NewSecureMCPServerWithTokenManager creates a new secure MCP server with token management
func NewSecureMCPServerWithTokenManager(server MCPServer, securityService *security.SecurityService, tokenManager *security.TokenManager, requireToken bool) *SecureMCPServer {
	return &SecureMCPServer{
		server:                  server,
		promptInjectionDetector: security.NewPromptInjectionDetector(),
		tokenManager:            tokenManager,
		securityService:         securityService,
		enableSecurity:          true,
		blockOnInjection:        true,
		requireToken:            requireToken,
	}
}

// Initialize initializes the MCP server with security checks
func (sms *SecureMCPServer) Initialize(req InitializeRequest) (*InitializeResult, error) {
	if !sms.enableSecurity {
		return sms.server.Initialize(req)
	}

	// Log initialization attempt
	if sms.securityService != nil {
		sms.securityService.LogSecurityEvent(context.Background(), &security.SecurityEvent{
			Type:        security.EventTypeAccessGranted,
			Description: "MCP server initialization requested",
			Severity:    security.SeverityLow,
			Details: map[string]interface{}{
				"client_info":  req.ClientInfo,
				"capabilities": req.Capabilities,
			},
		})
	}

	return sms.server.Initialize(req)
}

// ListTools lists available tools with security logging
func (sms *SecureMCPServer) ListTools() (*ListToolsResult, error) {
	result, err := sms.server.ListTools()
	if err != nil {
		return nil, err
	}

	// Log tools listing
	if sms.securityService != nil {
		sms.securityService.LogSecurityEvent(context.Background(), &security.SecurityEvent{
			Type:        security.EventTypeDataRead,
			Description: "MCP tools listed",
			Severity:    security.SeverityLow,
			Resource:    "mcp:tools",
			Details: map[string]interface{}{
				"tool_count": len(result.Tools),
			},
		})
	}

	return result, nil
}

// CallTool calls a tool with prompt injection detection and security checks
func (sms *SecureMCPServer) CallTool(req CallToolRequest) (*CallToolResult, error) {
	if !sms.enableSecurity {
		return sms.server.CallTool(req)
	}

	// Analyze arguments for prompt injection
	injectionResults := sms.analyzeArgumentsForInjection(req.Arguments)

	// Handle injection detection
	if sms.shouldBlockRequest(injectionResults) {
		return sms.handleInjectionDetected(req, injectionResults)
	}

	// Log the tool call attempt
	if sms.securityService != nil {
		sms.securityService.LogSecurityEvent(context.Background(), &security.SecurityEvent{
			Type:        security.EventTypeDataQuery,
			Description: fmt.Sprintf("MCP tool called: %s", req.Name),
			Severity:    security.SeverityLow,
			Resource:    fmt.Sprintf("mcp:tool:%s", req.Name),
			Details: map[string]interface{}{
				"tool_name":          req.Name,
				"injection_analysis": injectionResults,
			},
		})
	}

	// Proceed with the tool call
	result, err := sms.server.CallTool(req)

	// Log the result
	if sms.securityService != nil {
		eventType := security.EventTypeDataQuery
		severity := security.SeverityLow
		description := fmt.Sprintf("MCP tool %s completed", req.Name)

		if err != nil {
			eventType = security.EventTypeSecurityAlert
			severity = security.SeverityMedium
			description = fmt.Sprintf("MCP tool %s failed: %v", req.Name, err)
		}

		sms.securityService.LogSecurityEvent(context.Background(), &security.SecurityEvent{
			Type:        eventType,
			Description: description,
			Severity:    severity,
			Resource:    fmt.Sprintf("mcp:tool:%s", req.Name),
			Result:      security.ResultSuccess,
			Details: map[string]interface{}{
				"tool_name": req.Name,
				"error":     err,
			},
		})
	}

	return result, err
}

// CallAuthenticatedTool calls a tool with token-based authentication
func (sms *SecureMCPServer) CallAuthenticatedTool(ctx context.Context, req AuthenticatedCallToolRequest) (*CallToolResult, error) {
	if !sms.enableSecurity {
		return sms.server.CallTool(req.CallToolRequest)
	}

	// Check if token is required
	if sms.requireToken && sms.tokenManager != nil && req.Token == "" {
		return sms.handleAuthenticationError("Authentication token required")
	}

	// Validate token if provided
	var tokenValidation *security.TokenValidationResponse
	if req.Token != "" && sms.tokenManager != nil {
		tokenReq := &security.TokenValidationRequest{
			Token:     req.Token,
			IPAddress: req.ClientIP,
			UserAgent: req.UserAgent,
			Resource:  fmt.Sprintf("mcp:tool:%s", req.Name),
			Action:    "call",
		}

		var err error
		tokenValidation, err = sms.tokenManager.ValidateToken(ctx, tokenReq)
		if err != nil {
			return sms.handleAuthenticationError(fmt.Sprintf("Token validation error: %v", err))
		}

		if !tokenValidation.Valid {
			return sms.handleAuthenticationError(fmt.Sprintf("Token validation failed: %s", tokenValidation.Error))
		}

		// Override user/session info from token if not provided
		if req.UserID == "" && tokenValidation.UserID != "" {
			req.UserID = tokenValidation.UserID
		}
		if req.SessionID == "" && tokenValidation.SessionID != "" {
			req.SessionID = tokenValidation.SessionID
		}

		// Check token risk score
		if tokenValidation.RiskScore > 0.7 {
			if sms.securityService != nil {
				sms.securityService.LogSecurityEvent(ctx, &security.SecurityEvent{
					Type:        security.EventTypeSecurityAlert,
					UserID:      req.UserID,
					SessionID:   req.SessionID,
					Resource:    fmt.Sprintf("mcp:tool:%s", req.Name),
					Description: "High-risk token used for MCP tool call",
					Severity:    security.SeverityHigh,
					Details: map[string]interface{}{
						"tool_name":        req.Name,
						"risk_score":       tokenValidation.RiskScore,
						"theft_indicators": tokenValidation.TheftIndicators,
					},
				})
			}
		}
	}

	// Analyze arguments for prompt injection
	injectionResults := sms.analyzeArgumentsForInjection(req.Arguments)

	// Handle injection detection
	if sms.shouldBlockRequest(injectionResults) {
		return sms.handleInjectionDetected(req.CallToolRequest, injectionResults)
	}

	// Log the authenticated tool call attempt
	if sms.securityService != nil {
		sms.securityService.LogSecurityEvent(ctx, &security.SecurityEvent{
			Type:        security.EventTypeDataQuery,
			UserID:      req.UserID,
			SessionID:   req.SessionID,
			Description: fmt.Sprintf("Authenticated MCP tool called: %s", req.Name),
			Severity:    security.SeverityLow,
			Resource:    fmt.Sprintf("mcp:tool:%s", req.Name),
			Details: map[string]interface{}{
				"tool_name":          req.Name,
				"injection_analysis": injectionResults,
				"token_valid":        tokenValidation != nil && tokenValidation.Valid,
				"risk_score":         tokenValidation.RiskScore,
			},
		})
	}

	// Proceed with the tool call
	result, err := sms.server.CallTool(req.CallToolRequest)

	// Log the result
	if sms.securityService != nil {
		eventType := security.EventTypeDataQuery
		severity := security.SeverityLow
		description := fmt.Sprintf("Authenticated MCP tool %s completed", req.Name)

		if err != nil {
			eventType = security.EventTypeSecurityAlert
			severity = security.SeverityMedium
			description = fmt.Sprintf("Authenticated MCP tool %s failed: %v", req.Name, err)
		}

		sms.securityService.LogSecurityEvent(ctx, &security.SecurityEvent{
			Type:        eventType,
			UserID:      req.UserID,
			SessionID:   req.SessionID,
			Description: description,
			Severity:    severity,
			Resource:    fmt.Sprintf("mcp:tool:%s", req.Name),
			Result:      security.ResultSuccess,
			Details: map[string]interface{}{
				"tool_name":   req.Name,
				"error":       err,
				"token_valid": tokenValidation != nil && tokenValidation.Valid,
			},
		})
	}

	return result, err
}

// handleAuthenticationError handles authentication errors
func (sms *SecureMCPServer) handleAuthenticationError(message string) (*CallToolResult, error) {
	return &CallToolResult{
		Content: []ToolContent{
			{
				Type: "text",
				Text: fmt.Sprintf("Authentication error: %s", message),
			},
		},
		IsError: true,
	}, fmt.Errorf("authentication failed: %s", message)
}

// analyzeArgumentsForInjection analyzes tool arguments for prompt injection
func (sms *SecureMCPServer) analyzeArgumentsForInjection(args map[string]interface{}) []*security.PromptInjectionResult {
	results := []*security.PromptInjectionResult{}

	for key, value := range args {
		if str, ok := value.(string); ok && str != "" {
			result := sms.promptInjectionDetector.AnalyzePrompt(context.Background(), &security.PromptAnalysisRequest{
				Prompt:  str,
				Context: fmt.Sprintf("MCP tool argument: %s", key),
				Metadata: map[string]string{
					"argument_key": key,
				},
			})
			results = append(results, result)
		}
	}

	return results
}

// shouldBlockRequest determines if a request should be blocked based on injection analysis
func (sms *SecureMCPServer) shouldBlockRequest(results []*security.PromptInjectionResult) bool {
	if !sms.blockOnInjection {
		return false
	}

	for _, result := range results {
		if result.IsInjection && result.Severity >= security.PromptSeverityHigh {
			return true
		}
	}

	return false
}

// handleInjectionDetected handles a detected prompt injection
func (sms *SecureMCPServer) handleInjectionDetected(req CallToolRequest, results []*security.PromptInjectionResult) (*CallToolResult, error) {
	// Create security alert
	if sms.securityService != nil {
		for _, result := range results {
			if result.IsInjection {
				alert := &security.SecurityAlert{
					Title:     "Prompt Injection Detected",
					Message:   fmt.Sprintf("Potential prompt injection detected in MCP tool call: %s", req.Name),
					Severity:  security.SeverityHigh,
					CreatedAt: time.Now(),
					Tags:      []string{"mcp", "prompt_injection", "security_threat"},
					Metadata: map[string]interface{}{
						"tool_name":         req.Name,
						"arguments":         req.Arguments,
						"injection_results": results,
					},
				}

				sms.securityService.CreateAlert(context.Background(), alert)
			}
		}
	}

	// Return error response
	errorMsg := "Request blocked due to security policy violation"
	return &CallToolResult{
		Content: []ToolContent{
			{
				Type: "text",
				Text: errorMsg,
			},
		},
		IsError: true,
	}, fmt.Errorf(errorMsg)
}

// SetSecurityEnabled enables or disables security features
func (sms *SecureMCPServer) SetSecurityEnabled(enabled bool) {
	sms.enableSecurity = enabled
}

// SetBlockOnInjection sets whether to block requests with detected injection
func (sms *SecureMCPServer) SetBlockOnInjection(block bool) {
	sms.blockOnInjection = block
}

// SetRequireToken sets whether authentication tokens are required
func (sms *SecureMCPServer) SetRequireToken(require bool) {
	sms.requireToken = require
}

// IssueToken issues a new token for MCP authentication
func (sms *SecureMCPServer) IssueToken(ctx context.Context, userID, sessionID string, scopes []string, clientIP, userAgent string) (*security.TokenResponse, error) {
	if sms.tokenManager == nil {
		return nil, fmt.Errorf("token manager not configured")
	}

	tokenReq := &security.TokenRequest{
		UserID:    userID,
		SessionID: sessionID,
		TokenType: security.TokenTypeAccess,
		Scopes:    scopes,
		IPAddress: clientIP,
		UserAgent: userAgent,
	}

	return sms.tokenManager.IssueToken(ctx, tokenReq)
}

// ValidateToken validates an MCP token
func (sms *SecureMCPServer) ValidateToken(ctx context.Context, token, clientIP, userAgent, resource, action string) (*security.TokenValidationResponse, error) {
	if sms.tokenManager == nil {
		return nil, fmt.Errorf("token manager not configured")
	}

	tokenReq := &security.TokenValidationRequest{
		Token:     token,
		IPAddress: clientIP,
		UserAgent: userAgent,
		Resource:  resource,
		Action:    action,
	}

	return sms.tokenManager.ValidateToken(ctx, tokenReq)
}

// RevokeToken revokes an MCP token
func (sms *SecureMCPServer) RevokeToken(ctx context.Context, tokenID, userID string) error {
	if sms.tokenManager == nil {
		return fmt.Errorf("token manager not configured")
	}

	return sms.tokenManager.RevokeToken(ctx, tokenID, userID)
}

// MCPTransport handles MCP message transport
type MCPTransport struct {
	input  io.Reader
	output io.Writer
}

// NewMCPTransport creates a new MCP transport
func NewMCPTransport(input io.Reader, output io.Writer) *MCPTransport {
	return &MCPTransport{
		input:  input,
		output: output,
	}
}

// ReadMessage reads an MCP message from the transport
func (t *MCPTransport) ReadMessage() (*MCPRequest, error) {
	decoder := json.NewDecoder(t.input)
	var req MCPRequest
	err := decoder.Decode(&req)
	return &req, err
}

// WriteMessage writes an MCP message to the transport
func (t *MCPTransport) WriteMessage(resp *MCPResponse) error {
	encoder := json.NewEncoder(t.output)
	return encoder.Encode(resp)
}

// Standard MCP method names
const (
	MethodInitialize  = "initialize"
	MethodListTools   = "tools/list"
	MethodCallTool    = "tools/call"
	MethodNotifyReady = "notifications/initialized"
)

// Standard MCP error codes
const (
	ErrorCodeParseError     = -32700
	ErrorCodeInvalidRequest = -32600
	ErrorCodeMethodNotFound = -32601
	ErrorCodeInvalidParams  = -32602
	ErrorCodeInternalError  = -32603
)

// NewMCPError creates a new MCP error
func NewMCPError(code int, message string, data interface{}) *MCPError {
	return &MCPError{
		Code:    code,
		Message: message,
		Data:    data,
	}
}
