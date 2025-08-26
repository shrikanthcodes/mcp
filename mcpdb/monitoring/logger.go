package monitoring

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"time"
)

// Logger wraps structured logging functionality
type Logger struct {
	*slog.Logger
	service string
	version string
}

// LogLevel represents logging levels
type LogLevel string

const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

// Config holds logger configuration
type Config struct {
	Level   LogLevel `yaml:"level"`
	Format  string   `yaml:"format"` // "json" or "text"
	Service string   `yaml:"service"`
	Version string   `yaml:"version"`
}

// NewLogger creates a new structured logger
func NewLogger(config Config) *Logger {
	var handler slog.Handler
	var level slog.Level

	// Set log level
	switch config.Level {
	case LogLevelDebug:
		level = slog.LevelDebug
	case LogLevelInfo:
		level = slog.LevelInfo
	case LogLevelWarn:
		level = slog.LevelWarn
	case LogLevelError:
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level: level,
		AddSource: true,
	}

	// Choose output format
	if config.Format == "json" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	logger := slog.New(handler)

	return &Logger{
		Logger:  logger,
		service: config.Service,
		version: config.Version,
	}
}

// WithContext adds context values to the logger
func (l *Logger) WithContext(ctx context.Context) *Logger {
	// Extract any context values like request ID, user ID, etc.
	newLogger := l.Logger
	
	if reqID := ctx.Value("request_id"); reqID != nil {
		newLogger = newLogger.With("request_id", reqID)
	}
	
	if userID := ctx.Value("user_id"); userID != nil {
		newLogger = newLogger.With("user_id", userID)
	}

	return &Logger{
		Logger:  newLogger,
		service: l.service,
		version: l.version,
	}
}

// WithFields adds additional fields to the logger
func (l *Logger) WithFields(fields map[string]interface{}) *Logger {
	args := make([]interface{}, 0, len(fields)*2)
	for k, v := range fields {
		args = append(args, k, v)
	}
	
	return &Logger{
		Logger:  l.Logger.With(args...),
		service: l.service,
		version: l.version,
	}
}

// LogRequest logs HTTP request details
func (l *Logger) LogRequest(ctx context.Context, method, path string, statusCode int, duration time.Duration, fields map[string]interface{}) {
	baseFields := map[string]interface{}{
		"http_method":      method,
		"http_path":        path,
		"http_status_code": statusCode,
		"duration_ms":      duration.Milliseconds(),
		"service":          l.service,
		"version":          l.version,
		"timestamp":        time.Now(),
	}

	// Merge additional fields
	for k, v := range fields {
		baseFields[k] = v
	}

	logger := l.WithContext(ctx).WithFields(baseFields)
	
	if statusCode >= 400 {
		logger.Error("HTTP request completed with error")
	} else {
		logger.Info("HTTP request completed")
	}
}

// LogDatabaseOperation logs database operation details
func (l *Logger) LogDatabaseOperation(ctx context.Context, operation, database string, duration time.Duration, err error, fields map[string]interface{}) {
	baseFields := map[string]interface{}{
		"db_operation":  operation,
		"db_name":      database,
		"duration_ms":  duration.Milliseconds(),
		"service":      l.service,
		"version":      l.version,
		"timestamp":    time.Now(),
	}

	// Merge additional fields
	for k, v := range fields {
		baseFields[k] = v
	}

	logger := l.WithContext(ctx).WithFields(baseFields)

	if err != nil {
		logger.Error("Database operation failed", "error", err.Error())
	} else {
		logger.Info("Database operation completed")
	}
}

// LogLLMOperation logs LLM API operation details
func (l *Logger) LogLLMOperation(ctx context.Context, operation, model string, tokenCount int, duration time.Duration, err error, fields map[string]interface{}) {
	baseFields := map[string]interface{}{
		"llm_operation":  operation,
		"llm_model":      model,
		"token_count":    tokenCount,
		"duration_ms":    duration.Milliseconds(),
		"service":        l.service,
		"version":        l.version,
		"timestamp":      time.Now(),
	}

	// Merge additional fields
	for k, v := range fields {
		baseFields[k] = v
	}

	logger := l.WithContext(ctx).WithFields(baseFields)

	if err != nil {
		logger.Error("LLM operation failed", "error", err.Error())
	} else {
		logger.Info("LLM operation completed")
	}
}

// LogMCPOperation logs MCP protocol operation details
func (l *Logger) LogMCPOperation(ctx context.Context, method string, toolName string, duration time.Duration, err error, fields map[string]interface{}) {
	baseFields := map[string]interface{}{
		"mcp_method":   method,
		"mcp_tool":     toolName,
		"duration_ms":  duration.Milliseconds(),
		"service":      l.service,
		"version":      l.version,
		"timestamp":    time.Now(),
	}

	// Merge additional fields
	for k, v := range fields {
		baseFields[k] = v
	}

	logger := l.WithContext(ctx).WithFields(baseFields)

	if err != nil {
		logger.Error("MCP operation failed", "error", err.Error())
	} else {
		logger.Info("MCP operation completed")
	}
}

// LogJSON logs structured data as JSON
func (l *Logger) LogJSON(ctx context.Context, level LogLevel, message string, data interface{}) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		l.Error("Failed to marshal JSON data", "error", err.Error(), "message", message)
		return
	}

	logger := l.WithContext(ctx).WithFields(map[string]interface{}{
		"json_data": string(jsonData),
		"service":   l.service,
		"version":   l.version,
		"timestamp": time.Now(),
	})

	switch level {
	case LogLevelDebug:
		logger.Debug(message)
	case LogLevelInfo:
		logger.Info(message)
	case LogLevelWarn:
		logger.Warn(message)
	case LogLevelError:
		logger.Error(message)
	default:
		logger.Info(message)
	}
}

// Emergency logs critical errors that require immediate attention
func (l *Logger) Emergency(ctx context.Context, message string, err error, fields map[string]interface{}) {
	baseFields := map[string]interface{}{
		"level":     "emergency",
		"service":   l.service,
		"version":   l.version,
		"timestamp": time.Now(),
		"error":     err.Error(),
	}

	// Merge additional fields
	for k, v := range fields {
		baseFields[k] = v
	}

	logger := l.WithContext(ctx).WithFields(baseFields)
	logger.Error(fmt.Sprintf("EMERGENCY: %s", message))
}