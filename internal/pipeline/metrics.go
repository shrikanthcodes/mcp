package pipeline

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// PipelineMetrics holds all Prometheus metrics for the execution pipeline
type PipelineMetrics struct {
	// Counters
	RequestsTotal     *prometheus.CounterVec
	ExecutionSuccess  *prometheus.CounterVec
	ErrorsTotal       *prometheus.CounterVec
	BlockedTotal      *prometheus.CounterVec

	// Histograms
	NLToSQLDuration     *prometheus.HistogramVec
	SQLExecutionDuration *prometheus.HistogramVec
	RowsReturned        *prometheus.HistogramVec
}

// NewPipelineMetrics creates and registers all pipeline metrics
func NewPipelineMetrics() *PipelineMetrics {
	return &PipelineMetrics{
		RequestsTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "nl_sql_requests_total",
				Help: "Total number of NL→SQL requests",
			},
			[]string{"provider"},
		),

		ExecutionSuccess: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "nl_sql_exec_ok_total",
				Help: "Total number of successful query executions",
			},
			[]string{"provider"},
		),

		ErrorsTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "nl_sql_exec_err_total",
				Help: "Total number of query execution errors",
			},
			[]string{"provider", "error_type"},
		),

		BlockedTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "nl_sql_blocked_total",
				Help: "Total number of blocked queries",
			},
			[]string{"provider", "model", "blocked_reason"},
		),

		NLToSQLDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name: "nl_to_sql_duration_seconds",
				Help: "Time spent converting natural language to SQL",
				Buckets: prometheus.ExponentialBuckets(0.1, 2, 10), // 0.1s to ~100s
			},
			[]string{"provider", "model"},
		),

		SQLExecutionDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name: "sql_exec_duration_seconds",
				Help: "Time spent executing SQL queries",
				Buckets: prometheus.ExponentialBuckets(0.01, 2, 10), // 10ms to ~10s
			},
			[]string{"provider"},
		),

		RowsReturned: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name: "rows_returned_total",
				Help: "Number of rows returned by queries",
				Buckets: []float64{1, 10, 50, 100, 200, 500, 1000, 2000, 5000},
			},
			[]string{"provider"},
		),
	}
}

// RecordRequest records a new request
func (m *PipelineMetrics) RecordRequest(provider string) {
	if m.RequestsTotal != nil {
		m.RequestsTotal.WithLabelValues(provider).Inc()
	}
}

// RecordSuccess records a successful execution
func (m *PipelineMetrics) RecordSuccess(provider string) {
	if m.ExecutionSuccess != nil {
		m.ExecutionSuccess.WithLabelValues(provider).Inc()
	}
}

// RecordError records an error
func (m *PipelineMetrics) RecordError(provider, errorType string) {
	if m.ErrorsTotal != nil {
		m.ErrorsTotal.WithLabelValues(provider, errorType).Inc()
	}
}

// RecordBlocked records a blocked query
func (m *PipelineMetrics) RecordBlocked(provider, model, reason string) {
	if m.BlockedTotal != nil {
		m.BlockedTotal.WithLabelValues(provider, model, reason).Inc()
	}
}

// RecordNLToSQLDuration records NL→SQL conversion time
func (m *PipelineMetrics) RecordNLToSQLDuration(provider, model string, duration float64) {
	if m.NLToSQLDuration != nil {
		m.NLToSQLDuration.WithLabelValues(provider, model).Observe(duration)
	}
}

// RecordSQLExecutionDuration records SQL execution time
func (m *PipelineMetrics) RecordSQLExecutionDuration(provider string, duration float64) {
	if m.SQLExecutionDuration != nil {
		m.SQLExecutionDuration.WithLabelValues(provider).Observe(duration)
	}
}

// RecordRowsReturned records number of rows returned
func (m *PipelineMetrics) RecordRowsReturned(provider string, rows float64) {
	if m.RowsReturned != nil {
		m.RowsReturned.WithLabelValues(provider).Observe(rows)
	}
}