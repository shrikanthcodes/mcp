package federation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/generative-ai-go/genai"
	"github.com/mcpdb/mcpdb/internal/llm"
)

// AIQueryPlanner uses AI to plan federated queries
type AIQueryPlanner struct {
	geminiClient *llm.GeminiClient
}

// PlanQuery analyzes a natural language query and decomposes it across multiple data sources
func (p *AIQueryPlanner) PlanQuery(ctx context.Context, naturalQuery string, sources []DataSourceInfo) (*FederatedQuery, error) {
	if p.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available")
	}

	// Create schema context for AI
	schemaContext := p.buildSchemaContext(sources)

	// Generate federated query plan using AI
	planJSON, err := p.generateFederatedPlan(naturalQuery, schemaContext)
	if err != nil {
		return nil, fmt.Errorf("failed to generate federated plan: %w", err)
	}

	// Parse the AI response
	var plan FederatedQuery
	if err := json.Unmarshal([]byte(planJSON), &plan); err != nil {
		return nil, fmt.Errorf("failed to parse federated plan: %w, response: %s", err, planJSON)
	}

	// Validate and enhance the plan
	if err := p.validateAndEnhancePlan(&plan, sources); err != nil {
		return nil, fmt.Errorf("failed to validate plan: %w", err)
	}

	return &plan, nil
}

// buildSchemaContext creates a comprehensive schema context for AI planning
func (p *AIQueryPlanner) buildSchemaContext(sources []DataSourceInfo) string {
	var context strings.Builder

	context.WriteString("Available Data Sources:\n")
	context.WriteString("======================\n\n")

	for _, source := range sources {
		context.WriteString(fmt.Sprintf("Data Source: %s (%s)\n", source.Name, source.Type))
		context.WriteString(fmt.Sprintf("Description: %s\n", source.Description))
		context.WriteString("Tables:\n")

		for _, table := range source.Tables {
			context.WriteString(fmt.Sprintf("  - %s: %s\n", table.Name, table.Description))

			// Show sample columns
			if len(table.Columns) > 0 {
				context.WriteString("    Columns: ")
				for i, col := range table.Columns {
					if i > 0 {
						context.WriteString(", ")
					}
					if i >= 5 { // Limit to first 5 columns
						context.WriteString("...")
						break
					}
					context.WriteString(fmt.Sprintf("%s (%s)", col.Name, col.Type))
				}
				context.WriteString("\n")
			}
		}
		context.WriteString("\n")
	}

	return context.String()
}

// generateFederatedPlan uses AI to create a federated query plan
func (p *AIQueryPlanner) generateFederatedPlan(naturalQuery, schemaContext string) (string, error) {
	prompt := fmt.Sprintf(`You are a senior database architect tasked with planning federated queries across multiple data sources.

CONTEXT:
%s

USER QUERY: %s

INSTRUCTIONS:
1. Analyze the user query and identify which data sources are needed
2. Determine how to decompose the query across multiple sources
3. Identify relationships and join conditions between sources
4. Plan the execution order considering dependencies
5. Specify aggregation strategies if needed

REQUIRED JSON FORMAT:
Respond with a JSON object containing the federated query plan:

{
  "natural_query": "%s",
  "sub_queries": [
    {
      "id": "sub_query_1",
      "data_source": "source_name",
      "sql": "SELECT * FROM table WHERE condition",
      "primary_keys": ["id"],
      "foreign_keys": [
        {
          "table": "current_table",
          "column": "foreign_key_column",
          "referenced_table": "referenced_table",
          "referenced_column": "id",
          "data_source": "referenced_source"
        }
      ],
      "expected_schema": [
        {"name": "column_name", "type": "string", "nullable": false}
      ],
      "dependencies": []
    }
  ],
  "join_strategy": {
    "type": "inner|left|union",
    "conditions": [
      {
        "left_source": "source1",
        "left_column": "column1",
        "right_source": "source2",
        "right_column": "column2",
        "operator": "="
      }
    ],
    "aggregations": [
      {
        "column": "column_name",
        "function": "SUM|AVG|COUNT",
        "group_by": ["group_column"],
        "data_source": "source_name"
      }
    ]
  },
  "correlation_key": "correlation_column",
  "status": "planning"
}

GUIDELINES:
- Break down complex queries into simpler sub-queries per source
- Identify foreign key relationships for joins
- Consider execution dependencies (some queries must run before others)
- Use appropriate join strategies (inner, left, union)
- Specify clear aggregation rules when combining data
- Ensure SQL is valid for each source type

Respond ONLY with the JSON object, no additional text or explanation.`, schemaContext, naturalQuery, naturalQuery)

	response, err := p.geminiClient.GetModel().GenerateContent(context.Background(), genai.Text(prompt))
	if err != nil {
		return "", fmt.Errorf("failed to generate plan: %w", err)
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

// validateAndEnhancePlan validates the AI-generated plan and adds enhancements
func (p *AIQueryPlanner) validateAndEnhancePlan(plan *FederatedQuery, sources []DataSourceInfo) error {
	if len(plan.SubQueries) == 0 {
		return fmt.Errorf("plan must contain at least one sub-query")
	}

	// Validate data sources exist
	sourceMap := make(map[string]bool)
	for _, source := range sources {
		sourceMap[source.Name] = true
	}

	for i := range plan.SubQueries {
		subQuery := &plan.SubQueries[i]

		// Validate data source exists
		if !sourceMap[subQuery.DataSource] {
			return fmt.Errorf("data source '%s' not found", subQuery.DataSource)
		}

		// Generate ID if missing
		if subQuery.ID == "" {
			subQuery.ID = fmt.Sprintf("sub_query_%d", i+1)
		}

		// Validate SQL is not empty
		if strings.TrimSpace(subQuery.SQL) == "" {
			return fmt.Errorf("sub-query %s has empty SQL", subQuery.ID)
		}

		// Enhance with default values if missing
		if len(subQuery.ExpectedSchema) == 0 {
			subQuery.ExpectedSchema = []ColumnInfo{} // Will be populated during execution
		}
	}

	// Validate join conditions reference existing sources
	for _, condition := range plan.JoinStrategy.Conditions {
		foundLeft := false
		foundRight := false

		for _, subQuery := range plan.SubQueries {
			if subQuery.DataSource == condition.LeftSource {
				foundLeft = true
			}
			if subQuery.DataSource == condition.RightSource {
				foundRight = true
			}
		}

		if !foundLeft {
			return fmt.Errorf("join condition references unknown left source: %s", condition.LeftSource)
		}
		if !foundRight {
			return fmt.Errorf("join condition references unknown right source: %s", condition.RightSource)
		}
	}

	// Set default join strategy if not specified
	if plan.JoinStrategy.Type == "" {
		if len(plan.SubQueries) == 1 {
			plan.JoinStrategy.Type = JoinTypeUnion
		} else {
			plan.JoinStrategy.Type = JoinTypeInner
		}
	}

	return nil
}

// OptimizePlan applies query optimization techniques to the federated plan
func (p *AIQueryPlanner) OptimizePlan(plan *FederatedQuery) error {
	// Reorder sub-queries to minimize dependencies
	p.optimizeExecutionOrder(plan)

	// Add caching hints for frequently accessed data
	p.addCachingHints(plan)

	// Optimize join strategies
	p.optimizeJoinStrategy(plan)

	return nil
}

// optimizeExecutionOrder reorders sub-queries to minimize blocking dependencies
func (p *AIQueryPlanner) optimizeExecutionOrder(plan *FederatedQuery) {
	// Simple topological sort based on dependencies
	// This is a simplified version - a full implementation would use proper graph algorithms

	executed := make(map[string]bool)
	optimized := make([]SubQuery, 0, len(plan.SubQueries))

	for len(optimized) < len(plan.SubQueries) {
		for _, subQuery := range plan.SubQueries {
			if executed[subQuery.ID] {
				continue
			}

			// Check if all dependencies are satisfied
			canExecute := true
			for _, dep := range subQuery.Dependencies {
				if !executed[dep] {
					canExecute = false
					break
				}
			}

			if canExecute {
				optimized = append(optimized, subQuery)
				executed[subQuery.ID] = true
			}
		}
	}

	plan.SubQueries = optimized
}

// addCachingHints adds hints for result caching
func (p *AIQueryPlanner) addCachingHints(plan *FederatedQuery) {
	// Add caching metadata based on query patterns
	// This would analyze the query structure and add appropriate caching hints
}

// optimizeJoinStrategy improves join strategies for better performance
func (p *AIQueryPlanner) optimizeJoinStrategy(plan *FederatedQuery) {
	// Analyze data sizes and cardinalities to choose optimal join strategies
	// This is a placeholder for more sophisticated join optimization
}
