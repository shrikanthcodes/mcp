package database

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"time"
)

// RetryConfig holds configuration for retry behavior
type RetryConfig struct {
	MaxRetries      int           `yaml:"max_retries"`
	InitialDelay    time.Duration `yaml:"initial_delay"`
	MaxDelay        time.Duration `yaml:"max_delay"`
	BackoffFactor   float64       `yaml:"backoff_factor"`
	Jitter          bool          `yaml:"jitter"`
	RetryableErrors []ErrorCode   `yaml:"retryable_errors"`
}

// DefaultRetryConfig returns a sensible default retry configuration
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:    3,
		InitialDelay:  100 * time.Millisecond,
		MaxDelay:      30 * time.Second,
		BackoffFactor: 2.0,
		Jitter:        true,
		RetryableErrors: []ErrorCode{
			ErrConnectionTimeout,
			ErrConnectionLost,
			ErrNetworkError,
			ErrQueryTimeout,
			ErrResourceExhausted,
			ErrServiceUnavailable,
		},
	}
}

// RetryableFunc is a function that can be retried
type RetryableFunc func() error

// RetryWithContext executes a function with retry logic and context support
func RetryWithContext(ctx context.Context, config RetryConfig, operation string, fn RetryableFunc) error {
	var lastErr error
	
	for attempt := 0; attempt <= config.MaxRetries; attempt++ {
		// Check if context is cancelled
		select {
		case <-ctx.Done():
			return NewMCPDBError(ErrOperationCancelled, "Operation cancelled by context", ctx.Err())
		default:
		}
		
		// Execute the function
		lastErr = fn()
		if lastErr == nil {
			return nil // Success!
		}
		
		// Check if we should retry
		if !shouldRetry(lastErr, config) || attempt == config.MaxRetries {
			// Enhance error with retry information
			if mcpdbErr, ok := lastErr.(*MCPDBError); ok {
				mcpdbErr.Details = fmt.Sprintf("Failed after %d attempts. %s", attempt+1, mcpdbErr.Details)
				return mcpdbErr
			}
			return WrapError(lastErr, ErrInternalError, fmt.Sprintf("Operation '%s' failed after %d attempts", operation, attempt+1))
		}
		
		// Calculate delay for next retry
		delay := calculateDelay(attempt, config)
		
		// Wait with context cancellation support
		select {
		case <-ctx.Done():
			return NewMCPDBError(ErrOperationCancelled, "Operation cancelled during retry wait", ctx.Err())
		case <-time.After(delay):
			// Continue to next attempt
		}
	}
	
	return lastErr
}

// shouldRetry determines if an error should trigger a retry
func shouldRetry(err error, _ RetryConfig) bool {
	if err == nil {
		return false
	}
	
	// Check if it's an MCPDB error with retry info
	if mcpdbErr, ok := err.(*MCPDBError); ok {
		return mcpdbErr.IsRetryable()
	}
	
	// For non-MCPDB errors, classify them first
	classifiedErr := ClassifyError(err, "")
	return classifiedErr.IsRetryable()
}

// calculateDelay calculates the delay for the next retry attempt
func calculateDelay(attempt int, config RetryConfig) time.Duration {
	// Exponential backoff
	delay := float64(config.InitialDelay) * math.Pow(config.BackoffFactor, float64(attempt))
	
	// Apply max delay limit
	if time.Duration(delay) > config.MaxDelay {
		delay = float64(config.MaxDelay)
	}
	
	// Add jitter if enabled
	if config.Jitter {
		jitter := delay * 0.1 * rand.Float64() // Up to 10% jitter
		delay += jitter
	}
	
	return time.Duration(delay)
}

// OperationResult holds the result of a retryable operation
type OperationResult struct {
	Success    bool          `json:"success"`
	Attempts   int           `json:"attempts"`
	Duration   time.Duration `json:"duration"`
	Error      error         `json:"error,omitempty"`
}

// RetryableOperation represents an operation that can be retried
type RetryableOperation struct {
	Name        string        `json:"name"`
	Config      RetryConfig   `json:"config"`
	ErrorHandler *ErrorHandler `json:"-"`
}

// NewRetryableOperation creates a new retryable operation
func NewRetryableOperation(name string, config RetryConfig) *RetryableOperation {
	return &RetryableOperation{
		Name:         name,
		Config:       config,
		ErrorHandler: NewErrorHandler(true),
	}
}

// Execute executes the operation with retry logic
func (ro *RetryableOperation) Execute(ctx context.Context, fn RetryableFunc) *OperationResult {
	start := time.Now()
	
	result := &OperationResult{
		Success: false,
	}
	
	err := RetryWithContext(ctx, ro.Config, ro.Name, fn)
	result.Duration = time.Since(start)
	
	if err != nil {
		result.Error = ro.ErrorHandler.Handle(err, ro.Name)
		result.Success = false
	} else {
		result.Success = true
	}
	
	// Count attempts from the error details if available
	if mcpdbErr, ok := result.Error.(*MCPDBError); ok && mcpdbErr.Details != "" {
		// Extract attempt count from error details (simplified)
		result.Attempts = ro.Config.MaxRetries + 1
	} else {
		result.Attempts = 1
	}
	
	return result
}

// CircuitBreakerState represents the state of a circuit breaker
type CircuitBreakerState string

const (
	CircuitClosed   CircuitBreakerState = "CLOSED"
	CircuitOpen     CircuitBreakerState = "OPEN"
	CircuitHalfOpen CircuitBreakerState = "HALF_OPEN"
)

// CircuitBreakerConfig holds circuit breaker configuration
type CircuitBreakerConfig struct {
	FailureThreshold int           `yaml:"failure_threshold"`
	SuccessThreshold int           `yaml:"success_threshold"`
	Timeout          time.Duration `yaml:"timeout"`
	MaxRequests      int           `yaml:"max_requests"`
}

// DefaultCircuitBreakerConfig returns default circuit breaker configuration
func DefaultCircuitBreakerConfig() CircuitBreakerConfig {
	return CircuitBreakerConfig{
		FailureThreshold: 5,
		SuccessThreshold: 3,
		Timeout:          60 * time.Second,
		MaxRequests:      3,
	}
}

// CircuitBreaker implements the circuit breaker pattern
type CircuitBreaker struct {
	config          CircuitBreakerConfig
	state           CircuitBreakerState
	failureCount    int
	successCount    int
	lastFailureTime time.Time
	requestCount    int
}

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(config CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{
		config: config,
		state:  CircuitClosed,
	}
}

// Execute executes a function through the circuit breaker
func (cb *CircuitBreaker) Execute(fn RetryableFunc) error {
	if !cb.allowRequest() {
		return NewMCPDBError(ErrServiceUnavailable, "Circuit breaker is open", nil)
	}
	
	err := fn()
	cb.recordResult(err)
	
	return err
}

// allowRequest determines if a request should be allowed
func (cb *CircuitBreaker) allowRequest() bool {
	switch cb.state {
	case CircuitClosed:
		return true
	case CircuitOpen:
		return cb.shouldAttemptReset()
	case CircuitHalfOpen:
		return cb.requestCount < cb.config.MaxRequests
	default:
		return false
	}
}

// shouldAttemptReset checks if circuit breaker should attempt to reset
func (cb *CircuitBreaker) shouldAttemptReset() bool {
	return time.Since(cb.lastFailureTime) > cb.config.Timeout
}

// recordResult records the result of an operation
func (cb *CircuitBreaker) recordResult(err error) {
	if err != nil {
		cb.onFailure()
	} else {
		cb.onSuccess()
	}
}

// onFailure handles a failed operation
func (cb *CircuitBreaker) onFailure() {
	cb.failureCount++
	cb.lastFailureTime = time.Now()
	cb.successCount = 0
	
	if cb.state == CircuitHalfOpen {
		cb.state = CircuitOpen
	} else if cb.failureCount >= cb.config.FailureThreshold {
		cb.state = CircuitOpen
	}
}

// onSuccess handles a successful operation
func (cb *CircuitBreaker) onSuccess() {
	cb.successCount++
	cb.failureCount = 0
	
	if cb.state == CircuitHalfOpen && cb.successCount >= cb.config.SuccessThreshold {
		cb.state = CircuitClosed
		cb.requestCount = 0
	} else if cb.state == CircuitOpen && cb.shouldAttemptReset() {
		cb.state = CircuitHalfOpen
		cb.requestCount = 0
	}
}

// GetState returns the current circuit breaker state
func (cb *CircuitBreaker) GetState() CircuitBreakerState {
	return cb.state
}

// GetMetrics returns current circuit breaker metrics
func (cb *CircuitBreaker) GetMetrics() map[string]interface{} {
	return map[string]interface{}{
		"state":         cb.state,
		"failure_count": cb.failureCount,
		"success_count": cb.successCount,
		"request_count": cb.requestCount,
	}
}