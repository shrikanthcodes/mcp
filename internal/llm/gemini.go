package llm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

// GeminiConfig holds the configuration for Gemini API
type GeminiConfig struct {
	APIKey  string `yaml:"api_key"`
	Model   string `yaml:"model"`
	Timeout string `yaml:"timeout"`
}

// GeminiClient wraps the Gemini API client
type GeminiClient struct {
	client  *genai.Client
	model   *genai.GenerativeModel
	config  GeminiConfig
	timeout time.Duration
}

// NewGeminiClient creates a new Gemini client
func NewGeminiClient(config GeminiConfig) (*GeminiClient, error) {
	if config.APIKey == "" {
		return nil, fmt.Errorf("Gemini API key is required")
	}

	if config.Model == "" {
		config.Model = "gemini-pro"
	}

	timeout := 30 * time.Second
	if config.Timeout != "" {
		var err error
		timeout, err = time.ParseDuration(config.Timeout)
		if err != nil {
			return nil, fmt.Errorf("failed to parse timeout: %w", err)
		}
	}

	ctx := context.Background()
	client, err := genai.NewClient(ctx, option.WithAPIKey(config.APIKey))
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}

	model := client.GenerativeModel(config.Model)

	// Configure model safety settings and generation config
	model.SafetySettings = []*genai.SafetySetting{
		{
			Category:  genai.HarmCategoryHarassment,
			Threshold: genai.HarmBlockMediumAndAbove,
		},
		{
			Category:  genai.HarmCategoryHateSpeech,
			Threshold: genai.HarmBlockMediumAndAbove,
		},
		{
			Category:  genai.HarmCategoryDangerousContent,
			Threshold: genai.HarmBlockMediumAndAbove,
		},
		{
			Category:  genai.HarmCategorySexuallyExplicit,
			Threshold: genai.HarmBlockMediumAndAbove,
		},
	}

	return &GeminiClient{
		client:  client,
		model:   model,
		config:  config,
		timeout: timeout,
	}, nil
}

// Close closes the Gemini client
func (gc *GeminiClient) Close() error {
	if gc.client != nil {
		return gc.client.Close()
	}
	return nil
}

// GetModel returns the generative model for direct access
func (gc *GeminiClient) GetModel() *genai.GenerativeModel {
	return gc.model
}

// GenerateSQL generates SQL queries based on natural language input
func (gc *GeminiClient) GenerateSQL(prompt string, schemaContext string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gc.timeout)
	defer cancel()

	fullPrompt := fmt.Sprintf(`You are a SQL expert. Given the following database schema, generate appropriate SQL queries based on the user's request.

Database Schema:
%s

User Request: %s

Please provide ONLY the SQL query without any explanations, markdown formatting, or code blocks. Make sure the query is syntactically correct for SQLite.`, schemaContext, prompt)

	resp, err := gc.model.GenerateContent(ctx, genai.Text(fullPrompt))
	if err != nil {
		return "", fmt.Errorf("failed to generate SQL: %w", err)
	}

	if len(resp.Candidates) == 0 {
		return "", fmt.Errorf("no response candidates from Gemini")
	}

	candidate := resp.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("no content parts in response")
	}

	// Extract text from the first part
	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		sqlQuery := string(textPart)
		// Clean up any markdown formatting
		sqlQuery = strings.TrimSpace(sqlQuery)
		sqlQuery = strings.TrimPrefix(sqlQuery, "```sql")
		sqlQuery = strings.TrimPrefix(sqlQuery, "```")
		sqlQuery = strings.TrimSuffix(sqlQuery, "```")
		sqlQuery = strings.TrimSpace(sqlQuery)
		return sqlQuery, nil
	}

	return "", fmt.Errorf("unexpected response format from Gemini")
}

// AnalyzeSchema provides natural language analysis of database schema
func (gc *GeminiClient) AnalyzeSchema(schemaInfo string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gc.timeout)
	defer cancel()

	prompt := fmt.Sprintf(`You are a database expert. Please analyze the following database schema and provide:
1. A brief overview of what this database represents
2. Key relationships between tables
3. Notable patterns or design decisions
4. Suggestions for potential queries or analysis

Database Schema:
%s

Please provide a clear, informative analysis.`, schemaInfo)

	resp, err := gc.model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return "", fmt.Errorf("failed to analyze schema: %w", err)
	}

	if len(resp.Candidates) == 0 {
		return "", fmt.Errorf("no response candidates from Gemini")
	}

	candidate := resp.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("no content parts in response")
	}

	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		return string(textPart), nil
	}

	return "", fmt.Errorf("unexpected response format from Gemini")
}

// ExplainQuery provides explanation for SQL queries
func (gc *GeminiClient) ExplainQuery(query string, schemaContext string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gc.timeout)
	defer cancel()

	prompt := fmt.Sprintf(`You are a SQL expert. Please explain what the following SQL query does in plain English.

Database Schema:
%s

SQL Query:
%s

Please provide a clear explanation of what this query does, what data it returns, and any notable aspects of its logic.`, schemaContext, query)

	resp, err := gc.model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return "", fmt.Errorf("failed to explain query: %w", err)
	}

	if len(resp.Candidates) == 0 {
		return "", fmt.Errorf("no response candidates from Gemini")
	}

	candidate := resp.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("no content parts in response")
	}

	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		return string(textPart), nil
	}

	return "", fmt.Errorf("unexpected response format from Gemini")
}

// OptimizeQuery suggests optimizations for SQL queries
func (gc *GeminiClient) OptimizeQuery(query string, schemaContext string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gc.timeout)
	defer cancel()

	prompt := fmt.Sprintf(`You are a database optimization expert. Please analyze the following SQL query and provide optimization suggestions.

Database Schema:
%s

SQL Query:
%s

Please provide:
1. Performance analysis of the current query
2. Specific optimization recommendations
3. Improved version of the query if possible
4. Index suggestions if applicable

Focus on SQLite-specific optimizations.`, schemaContext, query)

	resp, err := gc.model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return "", fmt.Errorf("failed to optimize query: %w", err)
	}

	if len(resp.Candidates) == 0 {
		return "", fmt.Errorf("no response candidates from Gemini")
	}

	candidate := resp.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("no content parts in response")
	}

	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		return string(textPart), nil
	}

	return "", fmt.Errorf("unexpected response format from Gemini")
}

// GenerateNaturalLanguageResponse generates a natural language response for query results
func (gc *GeminiClient) GenerateNaturalLanguageResponse(query string, results interface{}, schemaContext string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gc.timeout)
	defer cancel()

	prompt := fmt.Sprintf(`You are a data analyst assistant. Based on the following SQL query and its results, provide a natural language summary and insights.

Database Schema:
%s

SQL Query:
%s

Query Results:
%v

Please provide:
1. A summary of what the query retrieved
2. Key insights from the data
3. Any notable patterns or trends

Keep the response conversational and informative.`, schemaContext, query, results)

	resp, err := gc.model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return "", fmt.Errorf("failed to generate natural language response: %w", err)
	}

	if len(resp.Candidates) == 0 {
		return "", fmt.Errorf("no response candidates from Gemini")
	}

	candidate := resp.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("no content parts in response")
	}

	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		return string(textPart), nil
	}

	return "", fmt.Errorf("unexpected response format from Gemini")
}