package visualization

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/generative-ai-go/genai"
	"github.com/mcpdb/mcpdb/internal/llm"
	"github.com/mcpdb/mcpdb/internal/mcp"
)

// VisualizationService provides AI-powered visualization generation
type VisualizationService struct {
	geminiClient *llm.GeminiClient
}

// NewVisualizationService creates a new visualization service
func NewVisualizationService(geminiClient *llm.GeminiClient) *VisualizationService {
	return &VisualizationService{
		geminiClient: geminiClient,
	}
}

// GenerateVisualization generates visualizations from query results
func (vs *VisualizationService) GenerateVisualization(
	ctx context.Context,
	query string,
	queryResult *mcp.QueryResult,
	schemaContext string,
) (*mcp.VisualizationResult, error) {

	if vs.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available")
	}

	// Convert query result to a more readable format for AI
	dataSummary := vs.summarizeQueryResult(queryResult)

	// Generate visualization specifications using AI
	visSpecs, err := vs.generateVisualizationSpecs(query, dataSummary, schemaContext)
	if err != nil {
		return nil, fmt.Errorf("failed to generate visualization specs: %w", err)
	}

	// Generate natural language summary
	summary, err := vs.geminiClient.GenerateNaturalLanguageResponse(query, queryResult, schemaContext)
	if err != nil {
		return nil, fmt.Errorf("failed to generate summary: %w", err)
	}

	return &mcp.VisualizationResult{
		Query:          query,
		SQL:            queryResult.SQL,
		Summary:        summary,
		Visualizations: visSpecs,
		RawResult:      *queryResult,
	}, nil
}

// generateVisualizationSpecs uses AI to determine appropriate visualizations
func (vs *VisualizationService) generateVisualizationSpecs(
	query, dataSummary, schemaContext string,
) ([]mcp.VisualizationSpec, error) {

	prompt := fmt.Sprintf(`You are a senior data analyst and visualization expert. Your task is to analyze query results and create meaningful visualizations.

CONTEXT:
Query: %s
Schema: %s
Data Summary: %s

INSTRUCTIONS:
1. Analyze the query intent and data characteristics
2. Determine 1-3 most appropriate visualization types
3. Structure data for Chart.js compatibility
4. Provide clear, descriptive titles and explanations

VISUALIZATION GUIDELINES:
- For aggregation queries (COUNT, SUM, AVG): Use bar charts or pie charts
- For time series data: Use line charts
- For correlations: Use scatter plots
- For distributions: Use histograms or box plots
- For comparisons: Use grouped bar charts
- For part-to-whole relationships: Use pie/donut charts
- For detailed tabular data: Include table view

REQUIRED JSON FORMAT:
Respond with a JSON array containing visualization objects:

[
  {
    "type": "bar|line|pie|scatter|table",
    "title": "Clear, descriptive title",
    "data": {
      "labels": ["Array of labels"],
      "datasets": [
        {
          "label": "Dataset name",
          "data": [1, 2, 3, 4, 5],
          "backgroundColor": "rgba(75, 192, 192, 0.2)",
          "borderColor": "rgba(75, 192, 192, 1)",
          "borderWidth": 1
        }
      ]
    },
    "options": {
      "responsive": true,
      "scales": {
        "y": {
          "beginAtZero": true
        }
      }
    },
    "description": "Explain what this visualization shows and key insights"
  }
]

DATA STRUCTURE REQUIREMENTS:
- Bar/Line/Scatter: Use "labels" array and "datasets" array
- Pie: Use "labels" array and single dataset with "data" array
- Table: Use custom structure with headers and rows
- Ensure all numeric data is properly formatted
- Use consistent color schemes

Respond ONLY with the JSON array, no additional text or explanation.`, query, schemaContext, dataSummary)

	response, err := vs.geminiClient.GetModel().GenerateContent(context.Background(), genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("failed to generate visualization specs: %w", err)
	}

	if len(response.Candidates) == 0 {
		return nil, fmt.Errorf("no response candidates from Gemini")
	}

	candidate := response.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return nil, fmt.Errorf("no content parts in response")
	}

	// Extract the JSON response
	var jsonText string
	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		jsonText = string(textPart)
	} else {
		return nil, fmt.Errorf("unexpected response format")
	}

	// Clean up the response (remove markdown formatting if present)
	jsonText = strings.TrimSpace(jsonText)
	jsonText = strings.TrimPrefix(jsonText, "```json")
	jsonText = strings.TrimPrefix(jsonText, "```")
	jsonText = strings.TrimSuffix(jsonText, "```")
	jsonText = strings.TrimSpace(jsonText)

	var visSpecs []mcp.VisualizationSpec
	if err := json.Unmarshal([]byte(jsonText), &visSpecs); err != nil {
		return nil, fmt.Errorf("failed to parse visualization specs: %w, response: %s", err, jsonText)
	}

	return visSpecs, nil
}

// summarizeQueryResult creates a human-readable summary of query results for AI processing
func (vs *VisualizationService) summarizeQueryResult(result *mcp.QueryResult) string {
	if result == nil || len(result.Columns) == 0 {
		return "No data available"
	}

	var summary strings.Builder
	summary.WriteString(fmt.Sprintf("Columns (%d total): %v\n", len(result.Columns), result.Columns))
	summary.WriteString(fmt.Sprintf("Total Rows: %d\n", result.RowCount))

	// Analyze data types and characteristics
	dataTypes := vs.analyzeDataTypes(result)
	summary.WriteString(fmt.Sprintf("Data Types: %v\n", dataTypes))

	// Analyze data patterns
	patterns := vs.analyzeDataPatterns(result)
	summary.WriteString(fmt.Sprintf("Data Patterns: %v\n", patterns))

	if len(result.Rows) > 0 {
		summary.WriteString("\nSample Data (first 10 rows):\n")

		maxRows := 10
		if len(result.Rows) < maxRows {
			maxRows = len(result.Rows)
		}

		// Show column headers
		for i, col := range result.Columns {
			if i > 0 {
				summary.WriteString("\t")
			}
			summary.WriteString(fmt.Sprintf("%-15s", col))
		}
		summary.WriteString("\n")
		summary.WriteString(strings.Repeat("-", 15*len(result.Columns)))
		summary.WriteString("\n")

		// Show data rows
		for i := 0; i < maxRows; i++ {
			for j, col := range result.Rows[i] {
				if j > 0 {
					summary.WriteString("\t")
				}
				if col != nil {
					summary.WriteString(fmt.Sprintf("%-15v", col))
				} else {
					summary.WriteString(fmt.Sprintf("%-15s", "NULL"))
				}
			}
			summary.WriteString("\n")
		}

		if result.RowCount > maxRows {
			summary.WriteString(fmt.Sprintf("... and %d more rows\n", result.RowCount-maxRows))
		}
	}

	return summary.String()
}

// analyzeDataTypes determines the likely data types of each column
func (vs *VisualizationService) analyzeDataTypes(result *mcp.QueryResult) map[string]string {
	types := make(map[string]string)

	if len(result.Rows) == 0 {
		for _, col := range result.Columns {
			types[col] = "unknown"
		}
		return types
	}

	for i, col := range result.Columns {
		sampleValues := []interface{}{}
		for j := 0; j < len(result.Rows) && j < 10; j++ {
			if i < len(result.Rows[j]) {
				sampleValues = append(sampleValues, result.Rows[j][i])
			}
		}

		types[col] = vs.inferDataType(sampleValues)
	}

	return types
}

// inferDataType infers the data type from sample values
func (vs *VisualizationService) inferDataType(values []interface{}) string {
	if len(values) == 0 {
		return "unknown"
	}

	hasNumbers := false
	hasStrings := false
	hasDates := false

	for _, val := range values {
		if val == nil {
			continue
		}

		switch v := val.(type) {
		case int, int64, float64, float32:
			hasNumbers = true
		case string:
			hasStrings = true
			// Check if it looks like a date
			if len(v) >= 8 && (strings.Contains(v, "-") || strings.Contains(v, "/")) {
				hasDates = true
			}
		}
	}

	if hasDates {
		return "datetime"
	}
	if hasNumbers && !hasStrings {
		return "numeric"
	}
	if hasStrings && !hasNumbers {
		return "categorical"
	}
	return "mixed"
}

// analyzeDataPatterns identifies patterns in the data that could inform visualization choices
func (vs *VisualizationService) analyzeDataPatterns(result *mcp.QueryResult) []string {
	patterns := []string{}

	if result.RowCount == 0 {
		return patterns
	}

	// Check for aggregation patterns
	if len(result.Columns) >= 2 {
		// Look for potential X-Y relationships
		numericCols := 0
		categoricalCols := 0

		dataTypes := vs.analyzeDataTypes(result)
		for _, dataType := range dataTypes {
			if dataType == "numeric" {
				numericCols++
			} else if dataType == "categorical" || dataType == "datetime" {
				categoricalCols++
			}
		}

		if numericCols >= 2 {
			patterns = append(patterns, "correlation_analysis")
		}

		if categoricalCols >= 1 && numericCols >= 1 {
			patterns = append(patterns, "group_comparison")
		}

		if numericCols == 1 && categoricalCols >= 1 {
			patterns = append(patterns, "distribution_by_category")
		}
	}

	// Check for time series patterns
	dataTypes := vs.analyzeDataTypes(result)
	for col, dataType := range dataTypes {
		if dataType == "datetime" {
			patterns = append(patterns, fmt.Sprintf("time_series_on_%s", col))
		}
	}

	// Check for large datasets
	if result.RowCount > 100 {
		patterns = append(patterns, "large_dataset")
	}

	// Check for potential hierarchical data
	if len(result.Columns) > 3 {
		patterns = append(patterns, "multi_dimensional")
	}

	return patterns
}

// ValidateVisualizationRequest validates that a query result can be visualized
func (vs *VisualizationService) ValidateVisualizationRequest(result *mcp.QueryResult) error {
	if result == nil {
		return fmt.Errorf("query result is nil")
	}

	if len(result.Columns) == 0 {
		return fmt.Errorf("no columns in query result")
	}

	if result.RowCount == 0 {
		return fmt.Errorf("no data rows to visualize")
	}

	return nil
}
