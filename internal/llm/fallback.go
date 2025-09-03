package llm

import (
	"context"
	"fmt"
	"log"
	"os"
)

// FallbackNLSQLService implements NLSQLService with OpenAI -> Gemini fallback
type FallbackNLSQLService struct {
	openAIService *OpenAISimpleNLSQLService
	geminiService *SimpleNLSQLService
	logger        *log.Logger
}

// NewFallbackNLSQLService creates a new fallback service that tries OpenAI first, then Gemini
func NewFallbackNLSQLService(openAIConfig OpenAIConfig, geminiConfig NLSQLConfig) (*FallbackNLSQLService, error) {
	logger := log.New(os.Stderr, "[FallbackNLSQL] ", log.LstdFlags)
	
	var openAIService *OpenAISimpleNLSQLService
	var geminiService *SimpleNLSQLService
	var err error
	
	// Try to initialize OpenAI service
	if openAIConfig.APIKey != "" {
		openAIService, err = NewOpenAISimpleNLSQLService(openAIConfig)
		if err != nil {
			logger.Printf("Warning: Failed to initialize OpenAI service: %v", err)
		} else {
			logger.Printf("OpenAI service initialized successfully with model: %s", openAIConfig.Model)
		}
	} else {
		logger.Printf("OpenAI API key not provided, skipping OpenAI initialization")
	}
	
	// Try to initialize Gemini service
	if geminiConfig.APIKey != "" {
		geminiService, err = NewSimpleNLSQLService(geminiConfig)
		if err != nil {
			logger.Printf("Warning: Failed to initialize Gemini service: %v", err)
		} else {
			logger.Printf("Gemini service initialized successfully with model: %s", geminiConfig.Model)
		}
	} else {
		logger.Printf("Gemini API key not provided, skipping Gemini initialization")
	}
	
	// Ensure at least one service is available
	if openAIService == nil && geminiService == nil {
		return nil, fmt.Errorf("no LLM services could be initialized - check API keys and configurations")
	}
	
	return &FallbackNLSQLService{
		openAIService: openAIService,
		geminiService: geminiService,
		logger:        logger,
	}, nil
}

// GenerateSQL implements NLSQLService interface with fallback logic
func (f *FallbackNLSQLService) GenerateSQL(ctx context.Context, request SQLGenerationRequest) (*SQLGenerationResponse, error) {
	// Try OpenAI first if available
	if f.openAIService != nil {
		f.logger.Printf("Attempting SQL generation with OpenAI...")
		response, err := f.openAIService.GenerateSQL(ctx, request)
		if err != nil {
			f.logger.Printf("OpenAI failed: %v", err)
			
			// Check if this is a quota/billing error vs other error types
			if f.isRecoverableError(err) {
				f.logger.Printf("Error is recoverable, trying Gemini fallback...")
			} else {
				f.logger.Printf("Error is not recoverable, still trying Gemini fallback...")
			}
		} else {
			f.logger.Printf("OpenAI succeeded")
			return response, nil
		}
	}
	
	// Fallback to Gemini if OpenAI failed or wasn't available
	if f.geminiService != nil {
		f.logger.Printf("Attempting SQL generation with Gemini...")
		response, err := f.geminiService.GenerateSQL(ctx, request)
		if err != nil {
			f.logger.Printf("Gemini also failed: %v", err)
			return nil, fmt.Errorf("both OpenAI and Gemini services failed - OpenAI: %v, Gemini: %v", 
				f.getOpenAIError(), err)
		}
		
		f.logger.Printf("Gemini succeeded")
		return response, nil
	}
	
	return nil, fmt.Errorf("no fallback service available")
}

// isRecoverableError checks if an error from OpenAI is recoverable (should trigger fallback)
func (f *FallbackNLSQLService) isRecoverableError(err error) bool {
	if err == nil {
		return false
	}
	
	errorStr := err.Error()
	
	// These errors suggest we should try the fallback service
	recoverableErrors := []string{
		"status code: 429", // Rate limit exceeded
		"status code: 503", // Service unavailable
		"status code: 502", // Bad gateway
		"status code: 500", // Internal server error
		"exceeded your current quota", // Billing/quota issues
		"rate limit", // Rate limiting
		"timeout", // Timeout errors
		"connection", // Connection issues
	}
	
	for _, recoverable := range recoverableErrors {
		if fmt.Sprintf("%v", errorStr) != "" && len(errorStr) > 0 {
			for i := 0; i < len(errorStr)-len(recoverable)+1; i++ {
				if len(errorStr[i:]) >= len(recoverable) && errorStr[i:i+len(recoverable)] == recoverable {
					return true
				}
			}
		}
	}
	
	return false
}

// getOpenAIError returns a description of the OpenAI error for logging
func (f *FallbackNLSQLService) getOpenAIError() string {
	if f.openAIService == nil {
		return "OpenAI service not initialized"
	}
	return "unknown OpenAI error"
}

// Close closes both services if they exist
func (f *FallbackNLSQLService) Close() error {
	var openAIErr, geminiErr error
	
	if f.openAIService != nil {
		// OpenAI service doesn't have a Close method, so we skip it
		f.logger.Printf("OpenAI service cleanup (no explicit close needed)")
	}
	
	if f.geminiService != nil {
		geminiErr = f.geminiService.Close()
		if geminiErr != nil {
			f.logger.Printf("Error closing Gemini service: %v", geminiErr)
		}
	}
	
	// Return the first error encountered, if any
	if geminiErr != nil {
		return geminiErr
	}
	if openAIErr != nil {
		return openAIErr
	}
	
	return nil
}

// GetActiveServices returns information about which services are available
func (f *FallbackNLSQLService) GetActiveServices() map[string]bool {
	return map[string]bool{
		"openai": f.openAIService != nil,
		"gemini": f.geminiService != nil,
	}
}