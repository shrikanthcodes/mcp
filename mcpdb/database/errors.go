package database

import (
	"fmt"
	"strings"
	"time"
)

// ErrorCode represents different types of database errors
type ErrorCode string

const (
	// Connection errors
	ErrConnectionTimeout   ErrorCode = "CONNECTION_TIMEOUT"
	ErrConnectionRefused   ErrorCode = "CONNECTION_REFUSED"
	ErrConnectionLost      ErrorCode = "CONNECTION_LOST"
	ErrInvalidCredentials  ErrorCode = "INVALID_CREDENTIALS"
	ErrInvalidHost         ErrorCode = "INVALID_HOST"
	ErrNetworkError        ErrorCode = "NETWORK_ERROR"

	// Authentication errors
	ErrAuthenticationFailed ErrorCode = "AUTHENTICATION_FAILED"
	ErrPermissionDenied     ErrorCode = "PERMISSION_DENIED"
	ErrInsufficientPrivileges ErrorCode = "INSUFFICIENT_PRIVILEGES"

	// Query errors
	ErrSQLSyntaxError      ErrorCode = "SQL_SYNTAX_ERROR"
	ErrTableNotFound       ErrorCode = "TABLE_NOT_FOUND"
	ErrColumnNotFound      ErrorCode = "COLUMN_NOT_FOUND"
	ErrConstraintViolation ErrorCode = "CONSTRAINT_VIOLATION"
	ErrQueryTimeout        ErrorCode = "QUERY_TIMEOUT"
	ErrInvalidQuery        ErrorCode = "INVALID_QUERY"

	// Configuration errors
	ErrInvalidConfig       ErrorCode = "INVALID_CONFIG"
	ErrMissingConfig       ErrorCode = "MISSING_CONFIG"
	ErrProviderNotFound    ErrorCode = "PROVIDER_NOT_FOUND"
	ErrDatabaseNotFound    ErrorCode = "DATABASE_NOT_FOUND"

	// System errors
	ErrResourceExhausted   ErrorCode = "RESOURCE_EXHAUSTED"
	ErrInternalError       ErrorCode = "INTERNAL_ERROR"
	ErrServiceUnavailable  ErrorCode = "SERVICE_UNAVAILABLE"
	ErrOperationCancelled  ErrorCode = "OPERATION_CANCELLED"

	// Provider-specific errors
	ErrProviderSpecific    ErrorCode = "PROVIDER_SPECIFIC"
	ErrUnsupportedOperation ErrorCode = "UNSUPPORTED_OPERATION"
)

// MCPDBError represents a comprehensive database error
type MCPDBError struct {
	Code         ErrorCode     `json:"code"`
	Message      string        `json:"message"`
	UserMessage  string        `json:"user_message"`
	Details      string        `json:"details,omitempty"`
	Provider     string        `json:"provider,omitempty"`
	Query        string        `json:"query,omitempty"`
	Timestamp    time.Time     `json:"timestamp"`
	Retryable    bool          `json:"retryable"`
	Suggestions  []string      `json:"suggestions,omitempty"`
	OriginalErr  error         `json:"-"`
	Context      ErrorContext  `json:"context,omitempty"`
}

// ErrorContext provides additional context about when/where the error occurred
type ErrorContext struct {
	Operation   string            `json:"operation,omitempty"`
	Database    string            `json:"database,omitempty"`
	Table       string            `json:"table,omitempty"`
	Parameters  map[string]string `json:"parameters,omitempty"`
	Duration    time.Duration     `json:"duration,omitempty"`
}

// Error implements the error interface
func (e *MCPDBError) Error() string {
	if e.Provider != "" {
		return fmt.Sprintf("[%s] %s: %s", e.Provider, e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap returns the original error for error unwrapping
func (e *MCPDBError) Unwrap() error {
	return e.OriginalErr
}

// IsRetryable returns whether the error is retryable
func (e *MCPDBError) IsRetryable() bool {
	return e.Retryable
}

// GetUserMessage returns a user-friendly error message
func (e *MCPDBError) GetUserMessage() string {
	if e.UserMessage != "" {
		return e.UserMessage
	}
	return e.generateUserFriendlyMessage()
}

// generateUserFriendlyMessage creates a user-friendly error message
func (e *MCPDBError) generateUserFriendlyMessage() string {
	switch e.Code {
	case ErrConnectionTimeout:
		return "Connection to the database timed out. Please check your network connection and try again."
	case ErrConnectionRefused:
		return "Unable to connect to the database. Please verify the database server is running and accessible."
	case ErrInvalidCredentials:
		return "Database login failed. Please check your username and password."
	case ErrPermissionDenied:
		return "You don't have permission to perform this operation."
	case ErrTableNotFound:
		return "The specified table does not exist in the database."
	case ErrSQLSyntaxError:
		return "There's a syntax error in your query. Please check the SQL syntax."
	case ErrQueryTimeout:
		return "Your query took too long to execute and was cancelled."
	case ErrProviderNotFound:
		return "The database provider you specified could not be found."
	case ErrInvalidConfig:
		return "There's an error in your database configuration."
	default:
		return "An error occurred while processing your request."
	}
}

// NewMCPDBError creates a new MCPDB error
func NewMCPDBError(code ErrorCode, message string, originalErr error) *MCPDBError {
	err := &MCPDBError{
		Code:        code,
		Message:     message,
		Timestamp:   time.Now(),
		OriginalErr: originalErr,
		Retryable:   isRetryableError(code),
	}
	
	err.Suggestions = generateSuggestions(code, message)
	return err
}

// WrapError wraps an existing error with MCPDB error information
func WrapError(originalErr error, code ErrorCode, message string) *MCPDBError {
	if originalErr == nil {
		return nil
	}
	
	// Check if it's already an MCPDB error
	if mcpdbErr, ok := originalErr.(*MCPDBError); ok {
		return mcpdbErr
	}
	
	return NewMCPDBError(code, message, originalErr)
}

// isRetryableError determines if an error code represents a retryable condition
func isRetryableError(code ErrorCode) bool {
	retryableCodes := map[ErrorCode]bool{
		ErrConnectionTimeout:  true,
		ErrConnectionLost:     true,
		ErrNetworkError:      true,
		ErrQueryTimeout:      true,
		ErrResourceExhausted: true,
		ErrServiceUnavailable: true,
	}
	return retryableCodes[code]
}

// generateSuggestions provides helpful suggestions based on the error code
func generateSuggestions(code ErrorCode, _ string) []string {
	switch code {
	case ErrConnectionTimeout:
		return []string{
			"Check your network connection",
			"Verify the database server is running",
			"Try increasing the connection timeout",
			"Check firewall settings",
		}
	case ErrConnectionRefused:
		return []string{
			"Verify the database server is running",
			"Check the host and port settings",
			"Ensure firewall allows the connection",
			"Verify SSL/TLS configuration if applicable",
		}
	case ErrInvalidCredentials:
		return []string{
			"Double-check your username and password",
			"Verify the database name is correct",
			"Check if the user account is locked or expired",
			"Ensure you have login permissions to this database",
		}
	case ErrSQLSyntaxError:
		return []string{
			"Check your SQL syntax for typos",
			"Verify table and column names exist",
			"Ensure proper use of quotes and brackets",
			"Check for missing commas or semicolons",
		}
	case ErrTableNotFound:
		return []string{
			"Verify the table name is spelled correctly",
			"Check if you're connected to the right database",
			"Ensure you have permission to access this table",
			"Use SHOW TABLES or similar to list available tables",
		}
	case ErrQueryTimeout:
		return []string{
			"Try simplifying your query",
			"Add appropriate indexes to improve performance",
			"Break complex queries into smaller parts",
			"Increase the query timeout setting",
		}
	case ErrPermissionDenied:
		return []string{
			"Contact your database administrator",
			"Verify your user permissions",
			"Check if you need additional grants",
			"Ensure you're using the correct authentication method",
		}
	default:
		return []string{
			"Check the error details for more information",
			"Try the operation again",
			"Contact support if the problem persists",
		}
	}
}

// ClassifyError attempts to classify a generic error into an MCPDB error
func ClassifyError(originalErr error, provider string) *MCPDBError {
	if originalErr == nil {
		return nil
	}
	
	// Check if it's already an MCPDB error
	if mcpdbErr, ok := originalErr.(*MCPDBError); ok {
		if mcpdbErr.Provider == "" {
			mcpdbErr.Provider = provider
		}
		return mcpdbErr
	}
	
	errMsg := strings.ToLower(originalErr.Error())
	
	// Connection-related errors
	if strings.Contains(errMsg, "timeout") || strings.Contains(errMsg, "timed out") {
		return &MCPDBError{
			Code:        ErrConnectionTimeout,
			Message:     "Connection timeout",
			Provider:    provider,
			Timestamp:   time.Now(),
			OriginalErr: originalErr,
			Retryable:   true,
			Suggestions: generateSuggestions(ErrConnectionTimeout, errMsg),
		}
	}
	
	if strings.Contains(errMsg, "connection refused") || strings.Contains(errMsg, "connect: connection refused") {
		return &MCPDBError{
			Code:        ErrConnectionRefused,
			Message:     "Connection refused",
			Provider:    provider,
			Timestamp:   time.Now(),
			OriginalErr: originalErr,
			Retryable:   false,
			Suggestions: generateSuggestions(ErrConnectionRefused, errMsg),
		}
	}
	
	// Authentication errors
	if strings.Contains(errMsg, "access denied") || strings.Contains(errMsg, "authentication failed") ||
		strings.Contains(errMsg, "invalid username") || strings.Contains(errMsg, "invalid password") {
		return &MCPDBError{
			Code:        ErrInvalidCredentials,
			Message:     "Authentication failed",
			Provider:    provider,
			Timestamp:   time.Now(),
			OriginalErr: originalErr,
			Retryable:   false,
			Suggestions: generateSuggestions(ErrInvalidCredentials, errMsg),
		}
	}
	
	// SQL syntax errors
	if strings.Contains(errMsg, "syntax error") || strings.Contains(errMsg, "sql syntax") {
		return &MCPDBError{
			Code:        ErrSQLSyntaxError,
			Message:     "SQL syntax error",
			Provider:    provider,
			Timestamp:   time.Now(),
			OriginalErr: originalErr,
			Retryable:   false,
			Suggestions: generateSuggestions(ErrSQLSyntaxError, errMsg),
		}
	}
	
	// Table not found
	if strings.Contains(errMsg, "table") && (strings.Contains(errMsg, "doesn't exist") || 
		strings.Contains(errMsg, "not found") || strings.Contains(errMsg, "does not exist")) {
		return &MCPDBError{
			Code:        ErrTableNotFound,
			Message:     "Table not found",
			Provider:    provider,
			Timestamp:   time.Now(),
			OriginalErr: originalErr,
			Retryable:   false,
			Suggestions: generateSuggestions(ErrTableNotFound, errMsg),
		}
	}
	
	// Permission denied
	if strings.Contains(errMsg, "permission denied") || strings.Contains(errMsg, "access denied") {
		return &MCPDBError{
			Code:        ErrPermissionDenied,
			Message:     "Permission denied",
			Provider:    provider,
			Timestamp:   time.Now(),
			OriginalErr: originalErr,
			Retryable:   false,
			Suggestions: generateSuggestions(ErrPermissionDenied, errMsg),
		}
	}
	
	// Default to internal error
	return &MCPDBError{
		Code:        ErrInternalError,
		Message:     "Internal error occurred",
		Provider:    provider,
		Timestamp:   time.Now(),
		OriginalErr: originalErr,
		Retryable:   false,
		Suggestions: generateSuggestions(ErrInternalError, errMsg),
	}
}

// ErrorHandler provides centralized error handling and logging
type ErrorHandler struct {
	logErrors bool
}

// NewErrorHandler creates a new error handler
func NewErrorHandler(logErrors bool) *ErrorHandler {
	return &ErrorHandler{
		logErrors: logErrors,
	}
}

// Handle processes and optionally logs an error
func (eh *ErrorHandler) Handle(err error, context string) *MCPDBError {
	if err == nil {
		return nil
	}
	
	var mcpdbErr *MCPDBError
	if e, ok := err.(*MCPDBError); ok {
		mcpdbErr = e
	} else {
		mcpdbErr = ClassifyError(err, "")
	}
	
	// Add context if not already present
	if mcpdbErr.Context.Operation == "" && context != "" {
		mcpdbErr.Context.Operation = context
	}
	
	// Log error if enabled
	if eh.logErrors {
		eh.logError(mcpdbErr)
	}
	
	return mcpdbErr
}

// logError logs the error (in a real implementation, this would use a proper logger)
func (eh *ErrorHandler) logError(err *MCPDBError) {
	// This would typically use a structured logger like logrus or zap
	fmt.Printf("[ERROR] %s - %s: %s\n", err.Timestamp.Format(time.RFC3339), err.Code, err.Message)
	if err.Details != "" {
		fmt.Printf("[ERROR] Details: %s\n", err.Details)
	}
	if err.OriginalErr != nil {
		fmt.Printf("[ERROR] Original: %v\n", err.OriginalErr)
	}
}

// IsErrorCode checks if an error matches a specific error code
func IsErrorCode(err error, code ErrorCode) bool {
	if mcpdbErr, ok := err.(*MCPDBError); ok {
		return mcpdbErr.Code == code
	}
	return false
}

// IsRetryable checks if an error is retryable
func IsRetryable(err error) bool {
	if mcpdbErr, ok := err.(*MCPDBError); ok {
		return mcpdbErr.IsRetryable()
	}
	return false
}