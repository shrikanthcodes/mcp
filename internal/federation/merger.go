package federation

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/google/generative-ai-go/genai"
	"github.com/mcpdb/mcpdb/internal/llm"
)

// IntelligentResultMerger merges results from multiple data sources
type IntelligentResultMerger struct {
	geminiClient *llm.GeminiClient
}

// NewIntelligentResultMerger creates a new result merger
func NewIntelligentResultMerger(geminiClient *llm.GeminiClient) *IntelligentResultMerger {
	return &IntelligentResultMerger{
		geminiClient: geminiClient,
	}
}

// MergeResults merges query results from multiple sources based on the federated query plan
func (m *IntelligentResultMerger) MergeResults(ctx context.Context, query *FederatedQuery, results []QueryResult) (*FederatedResult, error) {
	if len(results) == 0 {
		return &FederatedResult{
			QueryID:      query.ID,
			NaturalQuery: query.NaturalQuery,
			Status:       StatusCompleted,
			Error:        "No results to merge",
		}, nil
	}

	// If only one result, return it directly
	if len(results) == 1 {
		result := results[0]
		return &FederatedResult{
			QueryID:      query.ID,
			NaturalQuery: query.NaturalQuery,
			MergedRows:   result.Rows,
			RowCount:     result.RowCount,
			SourcesUsed:  []string{result.DataSource},
			SubResults:   results,
			Status:       StatusCompleted,
		}, nil
	}

	// Merge results based on join strategy
	var mergedRows []map[string]interface{}
	var err error

	switch query.JoinStrategy.Type {
	case JoinTypeInner:
		mergedRows, err = m.mergeInnerJoin(query, results)
	case JoinTypeLeft:
		mergedRows, err = m.mergeLeftJoin(query, results)
	case JoinTypeUnion:
		mergedRows, err = m.mergeUnion(query, results)
	default:
		mergedRows, err = m.mergeWithAIAssistance(query, results)
	}

	if err != nil {
		return &FederatedResult{
			QueryID:      query.ID,
			NaturalQuery: query.NaturalQuery,
			Status:       StatusFailed,
			Error:        fmt.Sprintf("Failed to merge results: %v", err),
			SubResults:   results,
		}, err
	}

	// Collect sources used
	sourcesUsed := make([]string, len(results))
	for i, result := range results {
		sourcesUsed[i] = result.DataSource
	}

	return &FederatedResult{
		QueryID:      query.ID,
		NaturalQuery: query.NaturalQuery,
		MergedRows:   mergedRows,
		RowCount:     len(mergedRows),
		SourcesUsed:  sourcesUsed,
		SubResults:   results,
		Status:       StatusCompleted,
	}, nil
}

// mergeInnerJoin performs an inner join on results
func (m *IntelligentResultMerger) mergeInnerJoin(query *FederatedQuery, results []QueryResult) ([]map[string]interface{}, error) {
	if len(results) != 2 {
		return nil, fmt.Errorf("inner join requires exactly 2 result sets")
	}

	leftResult := results[0]
	rightResult := results[1]

	var mergedRows []map[string]interface{}

	// Find join conditions
	for _, leftRow := range leftResult.Rows {
		for _, rightRow := range rightResult.Rows {
			if m.rowsMatch(leftRow, rightRow, query.JoinStrategy.Conditions) {
				mergedRow := m.combineRows(leftRow, rightRow)
				mergedRows = append(mergedRows, mergedRow)
			}
		}
	}

	return mergedRows, nil
}

// mergeLeftJoin performs a left join on results
func (m *IntelligentResultMerger) mergeLeftJoin(query *FederatedQuery, results []QueryResult) ([]map[string]interface{}, error) {
	if len(results) != 2 {
		return nil, fmt.Errorf("left join requires exactly 2 result sets")
	}

	leftResult := results[0]
	rightResult := results[1]

	var mergedRows []map[string]interface{}

	// For each left row, find matching right rows or add nulls
	for _, leftRow := range leftResult.Rows {
		found := false

		for _, rightRow := range rightResult.Rows {
			if m.rowsMatch(leftRow, rightRow, query.JoinStrategy.Conditions) {
				mergedRow := m.combineRows(leftRow, rightRow)
				mergedRows = append(mergedRows, mergedRow)
				found = true
			}
		}

		if !found {
			// Add left row with null right values
			mergedRow := m.combineRows(leftRow, nil)
			mergedRows = append(mergedRows, mergedRow)
		}
	}

	return mergedRows, nil
}

// mergeUnion performs a union of results
func (m *IntelligentResultMerger) mergeUnion(query *FederatedQuery, results []QueryResult) ([]map[string]interface{}, error) {
	var allRows []map[string]interface{}

	// Simple union - just concatenate all rows
	for _, result := range results {
		allRows = append(allRows, result.Rows...)
	}

	return allRows, nil
}

// mergeWithAIAssistance uses AI to determine the best merge strategy
func (m *IntelligentResultMerger) mergeWithAIAssistance(query *FederatedQuery, results []QueryResult) ([]map[string]interface{}, error) {
	if m.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available for AI-assisted merging")
	}

	// Create context for AI
	mergeContext := m.buildMergeContext(query, results)

	// Generate merge strategy using AI
	strategyJSON, err := m.generateMergeStrategy(query.NaturalQuery, mergeContext)
	if err != nil {
		return nil, fmt.Errorf("failed to generate merge strategy: %w", err)
	}

	// Apply the AI-generated strategy
	return m.applyMergeStrategy(strategyJSON, results)
}

// rowsMatch checks if two rows match based on join conditions
func (m *IntelligentResultMerger) rowsMatch(leftRow, rightRow map[string]interface{}, conditions []JoinCondition) bool {
	if rightRow == nil {
		return false
	}

	for _, condition := range conditions {
		leftValue := leftRow[condition.LeftColumn]
		rightValue := rightRow[condition.RightColumn]

		if !reflect.DeepEqual(leftValue, rightValue) {
			return false
		}
	}

	return true
}

// combineRows combines two rows into a single row
func (m *IntelligentResultMerger) combineRows(leftRow, rightRow map[string]interface{}) map[string]interface{} {
	combined := make(map[string]interface{})

	// Add all left row values
	for key, value := range leftRow {
		combined[key] = value
	}

	// Add all right row values (with suffix to avoid conflicts)
	if rightRow != nil {
		for key, value := range rightRow {
			// Check for column name conflicts
			if _, exists := combined[key]; exists {
				combined[key+"_right"] = value
			} else {
				combined[key] = value
			}
		}
	}

	return combined
}

// buildMergeContext creates context information for AI-assisted merging
func (m *IntelligentResultMerger) buildMergeContext(query *FederatedQuery, results []QueryResult) string {
	var context strings.Builder

	context.WriteString("Federated Query Information:\n")
	context.WriteString(fmt.Sprintf("Natural Query: %s\n", query.NaturalQuery))
	context.WriteString(fmt.Sprintf("Join Strategy: %s\n\n", query.JoinStrategy.Type))

	context.WriteString("Data Sources and Results:\n")
	for i, result := range results {
		context.WriteString(fmt.Sprintf("Source %d (%s):\n", i+1, result.DataSource))
		context.WriteString(fmt.Sprintf("  Rows: %d\n", result.RowCount))
		context.WriteString(fmt.Sprintf("  Error: %s\n", result.Error))

		if len(result.Rows) > 0 {
			context.WriteString("  Sample Row: ")
			sampleRow := result.Rows[0]
			var columns []string
			for col := range sampleRow {
				columns = append(columns, col)
			}
			sort.Strings(columns)
			context.WriteString(strings.Join(columns, ", "))
			context.WriteString("\n")
		}
		context.WriteString("\n")
	}

	return context.String()
}

// generateMergeStrategy uses AI to generate an optimal merge strategy
func (m *IntelligentResultMerger) generateMergeStrategy(naturalQuery, mergeContext string) (string, error) {
	prompt := fmt.Sprintf(`You are a data integration specialist. Given the following federated query information, determine the optimal strategy for merging results from multiple data sources.

CONTEXT:
%s

USER QUERY: %s

INSTRUCTIONS:
1. Analyze the data sources and their schemas
2. Determine the best merge strategy (inner_join, left_join, union, aggregation, etc.)
3. Identify key columns for joining or correlating data
4. Specify any data transformations needed
5. Consider data quality and completeness

REQUIRED JSON FORMAT:
Respond with a JSON object containing the merge strategy:

{
  "strategy": "inner_join|left_join|union|aggregation|custom",
  "primary_source": "source_name",
  "join_keys": [
    {
      "source1": "source_name",
      "column1": "column_name",
      "source2": "source_name",
      "column2": "column_name"
    }
  ],
  "transformations": [
    {
      "action": "rename|combine|aggregate",
      "source": "source_name",
      "column": "column_name",
      "new_name": "new_column_name",
      "parameters": {}
    }
  ],
  "explanation": "Explanation of why this strategy was chosen"
}

GUIDELINES:
- Choose the strategy that best preserves data integrity
- Consider the user's intent in the natural language query
- Minimize data loss while maximizing information value
- Prefer inner joins for related data, unions for similar data

Respond ONLY with the JSON object, no additional text or explanation.`, mergeContext, naturalQuery)

	response, err := m.geminiClient.GetModel().GenerateContent(context.Background(), genai.Text(prompt))
	if err != nil {
		return "", fmt.Errorf("failed to generate merge strategy: %w", err)
	}

	if len(response.Candidates) == 0 {
		return "", fmt.Errorf("no response candidates from Gemini")
	}

	candidate := response.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return "", fmt.Errorf("no content parts in response")
	}

	// Extract the JSON response
	var jsonText string
	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		jsonText = string(textPart)
	} else {
		return "", fmt.Errorf("unexpected response format")
	}

	// Clean up the response (remove markdown formatting if present)
	jsonText = strings.TrimSpace(jsonText)
	jsonText = strings.TrimPrefix(jsonText, "```json")
	jsonText = strings.TrimPrefix(jsonText, "```")
	jsonText = strings.TrimSuffix(jsonText, "```")
	jsonText = strings.TrimSpace(jsonText)

	return jsonText, nil
}

// applyMergeStrategy applies an AI-generated merge strategy
func (m *IntelligentResultMerger) applyMergeStrategy(strategyJSON string, results []QueryResult) ([]map[string]interface{}, error) {
	// This would parse the strategy JSON and apply the specified merge logic
	// For now, return a simple concatenation as a placeholder
	var allRows []map[string]interface{}
	for _, result := range results {
		allRows = append(allRows, result.Rows...)
	}

	return allRows, nil
}

// ApplyAggregations applies aggregation rules to merged data
func (m *IntelligentResultMerger) ApplyAggregations(rows []map[string]interface{}, aggregations []AggregationRule) ([]map[string]interface{}, error) {
	if len(aggregations) == 0 {
		return rows, nil
	}

	// Group rows by aggregation keys
	groups := make(map[string][]map[string]interface{})

	for _, row := range rows {
		key := m.buildAggregationKey(row, aggregations)
		groups[key] = append(groups[key], row)
	}

	// Apply aggregations
	var aggregatedRows []map[string]interface{}
	for _, groupRows := range groups {
		aggregatedRow := make(map[string]interface{})

		for _, agg := range aggregations {
			switch agg.Function {
			case "SUM":
				sum := 0.0
				for _, row := range groupRows {
					if val, ok := row[agg.Column]; ok {
						if numericVal, ok := m.toFloat64(val); ok {
							sum += numericVal
						}
					}
				}
				aggregatedRow[agg.Column+"_sum"] = sum

			case "AVG":
				sum := 0.0
				count := 0
				for _, row := range groupRows {
					if val, ok := row[agg.Column]; ok {
						if numericVal, ok := m.toFloat64(val); ok {
							sum += numericVal
							count++
						}
					}
				}
				if count > 0 {
					aggregatedRow[agg.Column+"_avg"] = sum / float64(count)
				}

			case "COUNT":
				aggregatedRow[agg.Column+"_count"] = len(groupRows)
			}
		}

		// Add group-by columns
		if len(groupRows) > 0 {
			for _, agg := range aggregations {
				for _, groupBy := range agg.GroupBy {
					if val, ok := groupRows[0][groupBy]; ok {
						aggregatedRow[groupBy] = val
					}
				}
			}
		}

		aggregatedRows = append(aggregatedRows, aggregatedRow)
	}

	return aggregatedRows, nil
}

// buildAggregationKey builds a key for grouping rows during aggregation
func (m *IntelligentResultMerger) buildAggregationKey(row map[string]interface{}, aggregations []AggregationRule) string {
	var keyParts []string

	for _, agg := range aggregations {
		for _, groupBy := range agg.GroupBy {
			if val, ok := row[groupBy]; ok {
				keyParts = append(keyParts, fmt.Sprintf("%v", val))
			}
		}
	}

	return strings.Join(keyParts, "|")
}

// toFloat64 converts a value to float64 if possible
func (m *IntelligentResultMerger) toFloat64(val interface{}) (float64, bool) {
	switch v := val.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}
