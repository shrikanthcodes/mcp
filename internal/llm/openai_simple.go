package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"

	"github.com/mcpdb/mcpdb/internal/contracts"
)

// OpenAIConfig holds configuration for OpenAI NL→SQL service
type OpenAIConfig struct {
	APIKey      string  `yaml:"api_key"`
	Model       string  `yaml:"model"`        // Default: gpt-4o-mini
	Temperature float32 `yaml:"temperature"`  // Default: 0.1
	Timeout     string  `yaml:"timeout"`      // Default: 30s
}

// DefaultOpenAIConfig returns default configuration
func DefaultOpenAIConfig() OpenAIConfig {
	return OpenAIConfig{
		Model:       "gpt-4o-mini",
		Temperature: 0.1,
		Timeout:     "30s",
	}
}

// OpenAISimpleNLSQLService provides a SimpleNLSQLService interface using OpenAI
type OpenAISimpleNLSQLService struct {
	client *openai.Client
	config OpenAIConfig
}

// NewOpenAISimpleNLSQLService creates a SimpleNLSQLService that uses OpenAI
func NewOpenAISimpleNLSQLService(config OpenAIConfig) (*OpenAISimpleNLSQLService, error) {
	if config.APIKey == "" {
		return nil, fmt.Errorf("OpenAI API key is required")
	}

	if config.Model == "" {
		config.Model = "gpt-4o-mini"
	}

	client := openai.NewClient(config.APIKey)

	return &OpenAISimpleNLSQLService{
		client: client,
		config: config,
	}, nil
}

// GenerateSQL generates SQL from natural language using OpenAI (matches SimpleNLSQLService interface)
func (s *OpenAISimpleNLSQLService) GenerateSQL(ctx context.Context, request SQLGenerationRequest) (*SQLGenerationResponse, error) {
	timeout := 30 * time.Second
	if s.config.Timeout != "" {
		if parsedTimeout, err := time.ParseDuration(s.config.Timeout); err == nil {
			timeout = parsedTimeout
		}
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Parse schema for context
	var schema contracts.SchemaSnap
	if err := json.Unmarshal([]byte(request.SchemaJSON), &schema); err != nil {
		return nil, fmt.Errorf("failed to parse schema JSON: %w", err)
	}

	// Build the prompt
	prompt := s.buildPrompt(request.Question, schema, request.Constraints)

	// Adjust parameters for gpt-5-mini beta limitations
	temperature := s.config.Temperature
	if strings.Contains(s.config.Model, "gpt-5") {
		temperature = 1.0 // Beta limitation: must be 1.0
	}

	// Create chat completion request
	resp, err := s.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       s.config.Model,
		Temperature: temperature,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: "You are an expert SQL generator. Generate safe, read-only SQL queries based on natural language questions. Always respond with valid JSON only.",
			},
			{
				Role:    openai.ChatMessageRoleUser,
				Content: prompt,
			},
		},
		ResponseFormat: &openai.ChatCompletionResponseFormat{
			Type: openai.ChatCompletionResponseFormatTypeJSONObject,
		},
	})

	if err != nil {
		return nil, fmt.Errorf("failed to generate SQL: %w", err)
	}

	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("no response choices from OpenAI")
	}

	responseText := resp.Choices[0].Message.Content

	// Parse JSON response
	var response SQLGenerationResponse
	if err := json.Unmarshal([]byte(responseText), &response); err != nil {
		return nil, fmt.Errorf("failed to parse JSON response: %w", err)
	}

	// Validate and enhance the response
	if err := s.validateAndEnhanceResponse(&response, schema); err != nil {
		return nil, fmt.Errorf("response validation failed: %w", err)
	}

	return &response, nil
}

// buildPrompt creates the complete prompt for SQL generation
func (s *OpenAISimpleNLSQLService) buildPrompt(question string, schema contracts.SchemaSnap, constraints map[string]interface{}) string {
	maxRows := 1000
	if constraints != nil {
		if mr, ok := constraints["max_rows"].(int); ok {
			maxRows = mr
		}
	}

	prompt := fmt.Sprintf(`Generate safe, read-only SQL queries based on natural language questions.

RULES:
1. Generate %s-compatible SQL only
2. Always include LIMIT clause (max %d rows)  
3. Only SELECT queries - no DDL/DML
4. Only use tables and columns from the provided schema
5. Use deterministic ORDER BY for consistent results

DATABASE SCHEMA:
%s

AVAILABLE TABLES: %s

USER QUESTION: %s

Respond with this exact JSON structure:
{
  "sql": "SELECT ... FROM ... ORDER BY ... LIMIT ...",
  "reasoning": "Brief explanation",
  "requires_disambiguation": false,
  "followups": ["suggestion 1", "suggestion 2"],
  "confidence": 0.85
}`, 
		schema.Dialect,
		maxRows,
		s.formatSchemaForPrompt(schema),
		s.getTableSummary(schema),
		question)

	return prompt
}

// formatSchemaForPrompt formats schema for the prompt
func (s *OpenAISimpleNLSQLService) formatSchemaForPrompt(schema contracts.SchemaSnap) string {
	var result strings.Builder
	
	for _, table := range schema.Tables {
		result.WriteString(fmt.Sprintf("\nTable: %s\n", table.Name))
		result.WriteString("Columns:\n")
		
		for _, col := range table.Columns {
			marker := ""
			if col.PK {
				marker = " (PK)"
			}
			result.WriteString(fmt.Sprintf("  - %s %s%s\n", col.Name, col.Type, marker))
		}
		
		if len(table.FKs) > 0 {
			result.WriteString("Foreign Keys:\n")
			for _, fk := range table.FKs {
				result.WriteString(fmt.Sprintf("  - %s → %s.%s\n", fk.Column, fk.RefTable, fk.RefColumn))
			}
		}
	}
	
	return result.String()
}

// getTableSummary provides a simple table list
func (s *OpenAISimpleNLSQLService) getTableSummary(schema contracts.SchemaSnap) string {
	var tables []string
	for _, table := range schema.Tables {
		tables = append(tables, table.Name)
	}
	return strings.Join(tables, ", ")
}

// validateAndEnhanceResponse validates and enhances the SQL generation response
func (s *OpenAISimpleNLSQLService) validateAndEnhanceResponse(response *SQLGenerationResponse, schema contracts.SchemaSnap) error {
	if response.SQL == "" {
		return fmt.Errorf("generated SQL is empty")
	}

	// Ensure LIMIT is present
	if !strings.Contains(strings.ToUpper(response.SQL), " LIMIT ") {
		limitValue := schema.Limits.MaxRows
		if limitValue > 1000 {
			limitValue = 1000 // Default page size
		}
		response.SQL += fmt.Sprintf(" LIMIT %d", limitValue)
		if response.Reasoning != "" {
			response.Reasoning += " (LIMIT added for safety)"
		}
	}

	// Set default confidence if not provided
	if response.Confidence == 0 {
		response.Confidence = 0.8
	}

	// Add default followups if none provided
	if len(response.Followups) == 0 {
		response.Followups = []string{
			"Would you like to filter by date range?",
			"Should I add specific column selection?", 
			"Do you want results sorted differently?",
		}
	}

	return nil
}