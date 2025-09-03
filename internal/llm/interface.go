package llm

import "context"

// NLSQLService defines the interface for natural language to SQL services
type NLSQLService interface {
	GenerateSQL(ctx context.Context, request SQLGenerationRequest) (*SQLGenerationResponse, error)
}