package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"

	"github.com/mcpdb/mcpdb/internal/contracts"
)

// NLSQLConfig holds configuration for NL→SQL service
type NLSQLConfig struct {
	APIKey      string  `yaml:"api_key"`
	Model       string  `yaml:"model"`        // Default: gemini-1.5-pro
	Temperature float32 `yaml:"temperature"`  // Default: 0.1
	TopK        int32   `yaml:"top_k"`        // Default: 40
	Timeout     string  `yaml:"timeout"`      // Default: 30s
}

// SQLGenerationRequest represents a request to generate SQL
type SQLGenerationRequest struct {
	Question    string                 `json:"question"`
	SchemaJSON  string                 `json:"schema_json"`
	Constraints map[string]interface{} `json:"constraints,omitempty"`
}

// SQLGenerationResponse represents the response from SQL generation
type SQLGenerationResponse struct {
	SQL                    string   `json:"sql"`
	Reasoning              string   `json:"reasoning"`
	RequiresDisambiguation bool     `json:"requires_disambiguation"`
	Followups              []string `json:"followups"`
	Confidence             float32  `json:"confidence,omitempty"`
}

// DefaultNLSQLConfig returns default configuration
func DefaultNLSQLConfig() NLSQLConfig {
	return NLSQLConfig{
		Model:       "gemini-1.5-pro",
		Temperature: 0.1, // Low temperature for more deterministic SQL generation
		TopK:        40,
		Timeout:     "30s",
	}
}

// SimpleNLSQLService provides a simplified Natural Language to SQL conversion using Gemini
type SimpleNLSQLService struct {
	client *genai.Client
	model  *genai.GenerativeModel
	config NLSQLConfig
}

// NewSimpleNLSQLService creates a new simplified NL→SQL service
func NewSimpleNLSQLService(config NLSQLConfig) (*SimpleNLSQLService, error) {
	if config.APIKey == "" {
		return nil, fmt.Errorf("Gemini API key is required")
	}

	if config.Model == "" {
		config.Model = "gemini-1.5-pro"
	}

	ctx := context.Background()
	client, err := genai.NewClient(ctx, option.WithAPIKey(config.APIKey))
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}

	model := client.GenerativeModel(config.Model)
	
	// Configure model for SQL generation
	model.SafetySettings = []*genai.SafetySetting{
		{Category: genai.HarmCategoryHarassment, Threshold: genai.HarmBlockNone},
		{Category: genai.HarmCategoryHateSpeech, Threshold: genai.HarmBlockNone},
		{Category: genai.HarmCategoryDangerousContent, Threshold: genai.HarmBlockNone},
		{Category: genai.HarmCategorySexuallyExplicit, Threshold: genai.HarmBlockNone},
	}
	
	// Configure for deterministic JSON output
	model.Temperature = &config.Temperature
	model.TopK = &config.TopK

	return &SimpleNLSQLService{
		client: client,
		model:  model,
		config: config,
	}, nil
}

// Close closes the Gemini client
func (s *SimpleNLSQLService) Close() error {
	if s.client != nil {
		return s.client.Close()
	}
	return nil
}

// GenerateSQL generates SQL from natural language using direct prompting
func (s *SimpleNLSQLService) GenerateSQL(ctx context.Context, request SQLGenerationRequest) (*SQLGenerationResponse, error) {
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

	// Generate content
	resp, err := s.model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("failed to generate SQL: %w", err)
	}

	if len(resp.Candidates) == 0 {
		return nil, fmt.Errorf("no response candidates from Gemini")
	}

	candidate := resp.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return nil, fmt.Errorf("no content parts in response")
	}

	// Extract response
	var response SQLGenerationResponse
	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		responseText := string(textPart)
		
		// Parse as JSON directly (should be clean JSON now)
		if err := json.Unmarshal([]byte(responseText), &response); err != nil {
			// If direct JSON fails, try cleaning and fallback
			cleanedText := s.cleanMarkdownSQL(responseText)
			if err := json.Unmarshal([]byte(cleanedText), &response); err != nil {
				// Final fallback: extract SQL from text response
				response = SQLGenerationResponse{
					SQL:                    s.extractSQLFromText(responseText),
					Reasoning:              "Generated SQL from natural language query",
					RequiresDisambiguation: false,
					Followups:              s.generateFollowups(request.Question),
					Confidence:             0.8,
				}
			}
		}
	} else {
		return nil, fmt.Errorf("unexpected response format from Gemini")
	}

	// Validate and enhance the response
	if err := s.validateAndEnhanceResponse(&response, schema); err != nil {
		return nil, fmt.Errorf("response validation failed: %w", err)
	}

	return &response, nil
}

// buildPrompt creates the complete prompt for SQL generation
func (s *SimpleNLSQLService) buildPrompt(question string, schema contracts.SchemaSnap, constraints map[string]interface{}) string {
	maxRows := 1000
	if constraints != nil {
		if mr, ok := constraints["max_rows"].(int); ok {
			maxRows = mr
		}
	}

	prompt := fmt.Sprintf(`You are an expert SQL generator. Generate safe, read-only SQL queries based on natural language questions.

RULES:
1. Generate %s-compatible SQL only
2. Always include LIMIT clause (max %d rows)  
3. Only SELECT queries - no DDL/DML
4. Only use tables and columns from the provided schema
5. Use deterministic ORDER BY for consistent results
6. IMPORTANT: Respond with ONLY valid JSON, no markdown, no explanations outside JSON

DATABASE SCHEMA:
%s

AVAILABLE TABLES:
%s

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
func (s *SimpleNLSQLService) formatSchemaForPrompt(schema contracts.SchemaSnap) string {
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
func (s *SimpleNLSQLService) getTableSummary(schema contracts.SchemaSnap) string {
	var tables []string
	for _, table := range schema.Tables {
		tables = append(tables, table.Name)
	}
	return strings.Join(tables, ", ")
}

// extractSQLFromText extracts SQL from a text response (fallback)
func (s *SimpleNLSQLService) extractSQLFromText(text string) string {
	// Remove markdown formatting
	text = s.cleanMarkdownSQL(text)
	
	// Look for SQL patterns
	lines := strings.Split(text, "\n")
	var sqlLines []string
	inSQL := false
	
	for _, line := range lines {
		line = strings.TrimSpace(line)
		upperLine := strings.ToUpper(line)
		
		if strings.HasPrefix(upperLine, "SELECT") || strings.Contains(upperLine, `"sql"`) {
			inSQL = true
		}
		
		if inSQL && line != "" {
			// Skip JSON keys
			if strings.Contains(line, `"sql":`) {
				// Extract SQL from JSON-like format
				if idx := strings.Index(line, `"`); idx != -1 {
					remaining := line[idx+1:]
					if endIdx := strings.LastIndex(remaining, `"`); endIdx != -1 {
						sqlLines = append(sqlLines, remaining[:endIdx])
						break
					}
				}
			} else {
				sqlLines = append(sqlLines, line)
				if strings.HasSuffix(line, ";") || strings.Contains(strings.ToUpper(line), "LIMIT") {
					break
				}
			}
		}
	}
	
	sql := strings.Join(sqlLines, " ")
	sql = strings.TrimSuffix(strings.TrimSpace(sql), ";")
	
	// Clean up any remaining artifacts
	sql = strings.ReplaceAll(sql, `"`, "")
	return strings.TrimSpace(sql)
}

// cleanMarkdownSQL removes markdown formatting from SQL and JSON
func (s *SimpleNLSQLService) cleanMarkdownSQL(text string) string {
	text = strings.ReplaceAll(text, "```json", "")
	text = strings.ReplaceAll(text, "```sql", "")
	text = strings.ReplaceAll(text, "```", "")
	text = strings.ReplaceAll(text, "`", "")
	return strings.TrimSpace(text)
}

// generateFollowups generates default followup questions
func (s *SimpleNLSQLService) generateFollowups(question string) []string {
	return []string{
		"Would you like to filter by date range?",
		"Should I add specific column selection?",
		"Do you want results sorted differently?",
	}
}

// validateAndEnhanceResponse validates and enhances the SQL generation response
func (s *SimpleNLSQLService) validateAndEnhanceResponse(response *SQLGenerationResponse, schema contracts.SchemaSnap) error {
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
		response.Confidence = 0.7
	}

	// Add default followups if none provided
	if len(response.Followups) == 0 {
		response.Followups = s.generateFollowups("")
	}

	return nil
}