package monitoring

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// HTTPMiddleware provides HTTP request monitoring
type HTTPMiddleware struct {
	logger  *Logger
	metrics *Metrics
	service string
}

// NewHTTPMiddleware creates a new HTTP middleware
func NewHTTPMiddleware(logger *Logger, metrics *Metrics, service string) *HTTPMiddleware {
	return &HTTPMiddleware{
		logger:  logger,
		metrics: metrics,
		service: service,
	}
}

// LoggingMiddleware adds request logging
func (m *HTTPMiddleware) LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		
		// Create a response writer that captures the status code
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		
		// Add request ID to context
		ctx := context.WithValue(r.Context(), "request_id", generateRequestID())
		r = r.WithContext(ctx)
		
		// Call the next handler
		next.ServeHTTP(rw, r)
		
		duration := time.Since(start)
		
		// Log the request
		if m.logger != nil {
			fields := map[string]interface{}{
				"remote_addr":  r.RemoteAddr,
				"user_agent":   r.UserAgent(),
				"content_type": r.Header.Get("Content-Type"),
			}
			
			m.logger.LogRequest(ctx, r.Method, r.URL.Path, rw.statusCode, duration, fields)
		}
	})
}

// MetricsMiddleware adds request metrics
func (m *HTTPMiddleware) MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		
		// Increment in-flight requests
		if m.metrics != nil {
			m.metrics.RecordHTTPInFlight(1)
			defer m.metrics.RecordHTTPInFlight(-1)
		}
		
		// Create a response writer that captures the status code
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		
		// Call the next handler
		next.ServeHTTP(rw, r)
		
		duration := time.Since(start)
		
		// Record metrics
		if m.metrics != nil {
			m.metrics.RecordHTTPRequest(r.Method, r.URL.Path, rw.statusCode, duration, m.service)
		}
	})
}

// CombinedMiddleware applies both logging and metrics middleware
func (m *HTTPMiddleware) CombinedMiddleware(next http.Handler) http.Handler {
	return m.LoggingMiddleware(m.MetricsMiddleware(next))
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// generateRequestID generates a simple request ID
func generateRequestID() string {
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

// DatabaseMiddleware provides database operation monitoring
type DatabaseMiddleware struct {
	logger  *Logger
	metrics *Metrics
	service string
}

// NewDatabaseMiddleware creates a new database middleware
func NewDatabaseMiddleware(logger *Logger, metrics *Metrics, service string) *DatabaseMiddleware {
	return &DatabaseMiddleware{
		logger:  logger,
		metrics: metrics,
		service: service,
	}
}

// WrapDatabaseOperation wraps a database operation with monitoring
func (m *DatabaseMiddleware) WrapDatabaseOperation(ctx context.Context, operation, database string, fn func() error) error {
	start := time.Now()
	err := fn()
	duration := time.Since(start)
	
	// Log the operation
	if m.logger != nil {
		fields := map[string]interface{}{
			"rows_affected": 0, // This would need to be passed in for real implementations
		}
		m.logger.LogDatabaseOperation(ctx, operation, database, duration, err, fields)
	}
	
	// Record metrics
	if m.metrics != nil {
		m.metrics.RecordDatabaseOperation(operation, database, duration, err, m.service)
	}
	
	return err
}

// LLMMiddleware provides LLM operation monitoring
type LLMMiddleware struct {
	logger  *Logger
	metrics *Metrics
	service string
}

// NewLLMMiddleware creates a new LLM middleware
func NewLLMMiddleware(logger *Logger, metrics *Metrics, service string) *LLMMiddleware {
	return &LLMMiddleware{
		logger:  logger,
		metrics: metrics,
		service: service,
	}
}

// WrapLLMOperation wraps an LLM operation with monitoring
func (m *LLMMiddleware) WrapLLMOperation(ctx context.Context, operation, model string, fn func() (int, error)) error {
	start := time.Now()
	tokenCount, err := fn()
	duration := time.Since(start)
	
	// Log the operation
	if m.logger != nil {
		fields := map[string]interface{}{
			"prompt_tokens": tokenCount, // This would be more granular in real implementation
		}
		m.logger.LogLLMOperation(ctx, operation, model, tokenCount, duration, err, fields)
	}
	
	// Record metrics
	if m.metrics != nil {
		m.metrics.RecordLLMRequest(model, operation, duration, tokenCount, err, m.service)
	}
	
	return err
}

// MCPMiddleware provides MCP operation monitoring
type MCPMiddleware struct {
	logger  *Logger
	metrics *Metrics
	service string
}

// NewMCPMiddleware creates a new MCP middleware
func NewMCPMiddleware(logger *Logger, metrics *Metrics, service string) *MCPMiddleware {
	return &MCPMiddleware{
		logger:  logger,
		metrics: metrics,
		service: service,
	}
}

// WrapMCPOperation wraps an MCP operation with monitoring
func (m *MCPMiddleware) WrapMCPOperation(ctx context.Context, method, tool string, fn func() error) error {
	start := time.Now()
	err := fn()
	duration := time.Since(start)
	
	// Log the operation
	if m.logger != nil {
		fields := map[string]interface{}{
			"client_info": "unknown", // This would be extracted from the MCP request
		}
		m.logger.LogMCPOperation(ctx, method, tool, duration, err, fields)
	}
	
	// Record metrics
	if m.metrics != nil {
		m.metrics.RecordMCPRequest(method, tool, duration, err, m.service)
	}
	
	return err
}