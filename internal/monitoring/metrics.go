package monitoring

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds all application metrics
type Metrics struct {
	// HTTP metrics
	httpRequests   *prometheus.CounterVec
	httpDuration   *prometheus.HistogramVec
	httpInFlight   prometheus.Gauge

	// Database metrics
	dbOperations   *prometheus.CounterVec
	dbDuration     *prometheus.HistogramVec
	dbConnections  *prometheus.GaugeVec

	// LLM metrics
	llmRequests    *prometheus.CounterVec
	llmDuration    *prometheus.HistogramVec
	llmTokens      *prometheus.CounterVec

	// MCP metrics
	mcpRequests    *prometheus.CounterVec
	mcpDuration    *prometheus.HistogramVec
	mcpTools       *prometheus.CounterVec

	// System metrics
	buildInfo      *prometheus.GaugeVec
	startTime      prometheus.Gauge

	registry *prometheus.Registry
	mutex    sync.RWMutex
}

// MetricsConfig holds metrics configuration
type MetricsConfig struct {
	Enabled     bool   `yaml:"enabled"`
	Port        int    `yaml:"port"`
	Path        string `yaml:"path"`
	ServiceName string `yaml:"service_name"`
	Version     string `yaml:"version"`
}

// NewMetrics creates a new metrics instance
func NewMetrics(config MetricsConfig) *Metrics {
	if !config.Enabled {
		return nil
	}

	registry := prometheus.NewRegistry()
	
	// HTTP metrics
	httpRequests := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path", "status_code", "service"},
	)

	httpDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path", "status_code", "service"},
	)

	httpInFlight := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "http_requests_in_flight",
		Help: "Number of HTTP requests currently being processed",
	})

	// Database metrics
	dbOperations := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "database_operations_total",
			Help: "Total number of database operations",
		},
		[]string{"operation", "database", "status", "service"},
	)

	dbDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "database_operation_duration_seconds",
			Help:    "Database operation duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"operation", "database", "service"},
	)

	dbConnections := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "database_connections",
			Help: "Number of active database connections",
		},
		[]string{"database", "state", "service"},
	)

	// LLM metrics
	llmRequests := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "llm_requests_total",
			Help: "Total number of LLM API requests",
		},
		[]string{"model", "operation", "status", "service"},
	)

	llmDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "llm_request_duration_seconds",
			Help:    "LLM request duration in seconds",
			Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30, 60},
		},
		[]string{"model", "operation", "service"},
	)

	llmTokens := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "llm_tokens_total",
			Help: "Total number of LLM tokens processed",
		},
		[]string{"model", "type", "service"}, // type: input/output
	)

	// MCP metrics
	mcpRequests := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "mcp_requests_total",
			Help: "Total number of MCP protocol requests",
		},
		[]string{"method", "tool", "status", "service"},
	)

	mcpDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "mcp_request_duration_seconds",
			Help:    "MCP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "tool", "service"},
	)

	mcpTools := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "mcp_tool_calls_total",
			Help: "Total number of MCP tool calls",
		},
		[]string{"tool", "status", "service"},
	)

	// System metrics
	buildInfo := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "build_info",
			Help: "Build information",
		},
		[]string{"version", "service", "go_version"},
	)

	startTime := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "process_start_time_seconds",
		Help: "Process start time in seconds since Unix epoch",
	})

	// Register metrics
	registry.MustRegister(
		httpRequests, httpDuration, httpInFlight,
		dbOperations, dbDuration, dbConnections,
		llmRequests, llmDuration, llmTokens,
		mcpRequests, mcpDuration, mcpTools,
		buildInfo, startTime,
	)

	// Set initial values
	buildInfo.WithLabelValues(config.Version, config.ServiceName, "go1.21").Set(1)
	startTime.Set(float64(time.Now().Unix()))

	return &Metrics{
		httpRequests:   httpRequests,
		httpDuration:   httpDuration,
		httpInFlight:   httpInFlight,
		dbOperations:   dbOperations,
		dbDuration:     dbDuration,
		dbConnections:  dbConnections,
		llmRequests:    llmRequests,
		llmDuration:    llmDuration,
		llmTokens:      llmTokens,
		mcpRequests:    mcpRequests,
		mcpDuration:    mcpDuration,
		mcpTools:       mcpTools,
		buildInfo:      buildInfo,
		startTime:      startTime,
		registry:       registry,
	}
}

// RecordHTTPRequest records HTTP request metrics
func (m *Metrics) RecordHTTPRequest(method, path string, statusCode int, duration time.Duration, service string) {
	if m == nil {
		return
	}

	m.mutex.RLock()
	defer m.mutex.RUnlock()

	status := fmt.Sprintf("%d", statusCode)
	labels := []string{method, path, status, service}

	m.httpRequests.WithLabelValues(labels...).Inc()
	m.httpDuration.WithLabelValues(labels...).Observe(duration.Seconds())
}

// RecordHTTPInFlight records in-flight HTTP requests
func (m *Metrics) RecordHTTPInFlight(delta float64) {
	if m == nil {
		return
	}
	m.httpInFlight.Add(delta)
}

// RecordDatabaseOperation records database operation metrics
func (m *Metrics) RecordDatabaseOperation(operation, database string, duration time.Duration, err error, service string) {
	if m == nil {
		return
	}

	m.mutex.RLock()
	defer m.mutex.RUnlock()

	status := "success"
	if err != nil {
		status = "error"
	}

	m.dbOperations.WithLabelValues(operation, database, status, service).Inc()
	m.dbDuration.WithLabelValues(operation, database, service).Observe(duration.Seconds())
}

// RecordDatabaseConnections records database connection count
func (m *Metrics) RecordDatabaseConnections(database, state string, count float64, service string) {
	if m == nil {
		return
	}
	m.dbConnections.WithLabelValues(database, state, service).Set(count)
}

// RecordLLMRequest records LLM request metrics
func (m *Metrics) RecordLLMRequest(model, operation string, duration time.Duration, tokenCount int, err error, service string) {
	if m == nil {
		return
	}

	m.mutex.RLock()
	defer m.mutex.RUnlock()

	status := "success"
	if err != nil {
		status = "error"
	}

	m.llmRequests.WithLabelValues(model, operation, status, service).Inc()
	m.llmDuration.WithLabelValues(model, operation, service).Observe(duration.Seconds())
	
	if tokenCount > 0 {
		m.llmTokens.WithLabelValues(model, "total", service).Add(float64(tokenCount))
	}
}

// RecordMCPRequest records MCP protocol request metrics
func (m *Metrics) RecordMCPRequest(method, tool string, duration time.Duration, err error, service string) {
	if m == nil {
		return
	}

	m.mutex.RLock()
	defer m.mutex.RUnlock()

	status := "success"
	if err != nil {
		status = "error"
	}

	m.mcpRequests.WithLabelValues(method, tool, status, service).Inc()
	m.mcpDuration.WithLabelValues(method, tool, service).Observe(duration.Seconds())

	if tool != "" && tool != "unknown" {
		m.mcpTools.WithLabelValues(tool, status, service).Inc()
	}
}

// StartMetricsServer starts the Prometheus metrics HTTP server
func (m *Metrics) StartMetricsServer(config MetricsConfig) error {
	if m == nil || !config.Enabled {
		return nil
	}

	mux := http.NewServeMux()
	mux.Handle(config.Path, promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{
		Registry: m.registry,
	}))

	// Add health check for metrics server
	mux.HandleFunc("/metrics-health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"healthy","component":"metrics"}`))
	})

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", config.Port),
		Handler: mux,
	}

	fmt.Printf("Starting metrics server on port %d at path %s\n", config.Port, config.Path)
	return server.ListenAndServe()
}

// GetRegistry returns the Prometheus registry
func (m *Metrics) GetRegistry() *prometheus.Registry {
	if m == nil {
		return nil
	}
	return m.registry
}