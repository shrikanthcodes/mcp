package rag

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/generative-ai-go/genai"
	"github.com/mcpdb/mcpdb/internal/llm"
)

// InMemoryConversationStore implements ConversationStore using in-memory storage
type InMemoryConversationStore struct {
	conversations map[string]*Conversation
	mu            sync.RWMutex
}

// NewInMemoryConversationStore creates a new in-memory conversation store
func NewInMemoryConversationStore() *InMemoryConversationStore {
	return &InMemoryConversationStore{
		conversations: make(map[string]*Conversation),
	}
}

// CreateConversation creates a new conversation
func (cs *InMemoryConversationStore) CreateConversation(ctx context.Context, conv *Conversation) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if conv.ID == "" {
		return fmt.Errorf("conversation ID is required")
	}

	if _, exists := cs.conversations[conv.ID]; exists {
		return fmt.Errorf("conversation already exists")
	}

	// Create a copy to prevent external modifications
	conversationCopy := *conv
	cs.conversations[conv.ID] = &conversationCopy

	return nil
}

// GetConversation retrieves a conversation by ID
func (cs *InMemoryConversationStore) GetConversation(ctx context.Context, conversationID string) (*Conversation, error) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	conversation, exists := cs.conversations[conversationID]
	if !exists {
		return nil, fmt.Errorf("conversation not found")
	}

	// Return a copy to prevent external modifications
	conversationCopy := *conversation
	if len(conversation.Messages) > 0 {
		conversationCopy.Messages = make([]Message, len(conversation.Messages))
		copy(conversationCopy.Messages, conversation.Messages)
	}

	return &conversationCopy, nil
}

// UpdateConversation updates an existing conversation
func (cs *InMemoryConversationStore) UpdateConversation(ctx context.Context, conv *Conversation) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if _, exists := cs.conversations[conv.ID]; !exists {
		return fmt.Errorf("conversation not found")
	}

	// Create a copy to prevent external modifications
	conversationCopy := *conv
	if len(conv.Messages) > 0 {
		conversationCopy.Messages = make([]Message, len(conv.Messages))
		copy(conversationCopy.Messages, conv.Messages)
	}

	cs.conversations[conv.ID] = &conversationCopy
	return nil
}

// DeleteConversation deletes a conversation
func (cs *InMemoryConversationStore) DeleteConversation(ctx context.Context, conversationID string) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if _, exists := cs.conversations[conversationID]; !exists {
		return fmt.Errorf("conversation not found")
	}

	delete(cs.conversations, conversationID)
	return nil
}

// ListConversations returns a list of conversations for a user
func (cs *InMemoryConversationStore) ListConversations(ctx context.Context, userID string, limit int, offset int) ([]*Conversation, error) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	var conversations []*Conversation

	for _, conv := range cs.conversations {
		if conv.UserID == userID {
			// Create a copy to prevent external modifications
			conversationCopy := *conv
			conversations = append(conversations, &conversationCopy)
		}
	}

	// Sort by creation time (newest first)
	for i := 0; i < len(conversations)-1; i++ {
		for j := i + 1; j < len(conversations); j++ {
			if conversations[i].CreatedAt.Before(conversations[j].CreatedAt) {
				conversations[i], conversations[j] = conversations[j], conversations[i]
			}
		}
	}

	// Apply pagination
	start := offset
	if start >= len(conversations) {
		return []*Conversation{}, nil
	}

	end := start + limit
	if limit == 0 || end > len(conversations) {
		end = len(conversations)
	}

	return conversations[start:end], nil
}

// AddMessage adds a message to a conversation
func (cs *InMemoryConversationStore) AddMessage(ctx context.Context, conversationID string, message *Message) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	conversation, exists := cs.conversations[conversationID]
	if !exists {
		return fmt.Errorf("conversation not found")
	}

	message.ID = generateID()
	message.Timestamp = time.Now()

	conversation.Messages = append(conversation.Messages, *message)
	conversation.LastActivity = message.Timestamp
	conversation.UpdatedAt = message.Timestamp

	return nil
}

// GetMessages retrieves messages from a conversation
func (cs *InMemoryConversationStore) GetMessages(ctx context.Context, conversationID string, limit int, offset int) ([]Message, error) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	conversation, exists := cs.conversations[conversationID]
	if !exists {
		return nil, fmt.Errorf("conversation not found")
	}

	messages := make([]Message, len(conversation.Messages))
	copy(messages, conversation.Messages)

	// Sort by timestamp (newest first)
	for i := 0; i < len(messages)-1; i++ {
		for j := i + 1; j < len(messages); j++ {
			if messages[i].Timestamp.Before(messages[j].Timestamp) {
				messages[i], messages[j] = messages[j], messages[i]
			}
		}
	}

	// Apply pagination
	start := offset
	if start >= len(messages) {
		return []Message{}, nil
	}

	end := start + limit
	if limit == 0 || end > len(messages) {
		end = len(messages)
	}

	return messages[start:end], nil
}

// CleanupExpired removes conversations that have been inactive for longer than the TTL
func (cs *InMemoryConversationStore) CleanupExpired(ctx context.Context, ttl time.Duration) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	now := time.Now()
	var toDelete []string

	for id, conversation := range cs.conversations {
		if now.Sub(conversation.LastActivity) > ttl {
			toDelete = append(toDelete, id)
		}
	}

	for _, id := range toDelete {
		delete(cs.conversations, id)
	}

	return nil
}

// SimpleContextBuilder builds context from retrieved documents and conversation history
type SimpleContextBuilder struct {
	maxLength int
}

// NewSimpleContextBuilder creates a new simple context builder
func NewSimpleContextBuilder(maxLength int) *SimpleContextBuilder {
	if maxLength <= 0 {
		maxLength = 4000 // Default token limit
	}
	return &SimpleContextBuilder{
		maxLength: maxLength,
	}
}

// BuildContext builds context for RAG queries
func (cb *SimpleContextBuilder) BuildContext(ctx context.Context, query string, retrievedDocs []RetrievalResult, conversationHistory []Message) (string, error) {
	var contextBuilder strings.Builder

	// Add conversation history context
	if len(conversationHistory) > 0 {
		contextBuilder.WriteString("CONVERSATION HISTORY:\n")
		for _, message := range conversationHistory {
			role := strings.Title(message.Role)
			contextBuilder.WriteString(fmt.Sprintf("%s: %s\n", role, message.Content))
		}
		contextBuilder.WriteString("\n")
	}

	// Add retrieved documents context
	if len(retrievedDocs) > 0 {
		contextBuilder.WriteString("RELEVANT INFORMATION:\n")
		for i, result := range retrievedDocs {
			if i >= 5 { // Limit to top 5 most relevant documents
				break
			}

			doc := result.Document
			contextBuilder.WriteString(fmt.Sprintf("Source: %s (%s)\n", doc.Source, doc.Type))
			contextBuilder.WriteString(fmt.Sprintf("Relevance: %.2f\n", result.Score))
			contextBuilder.WriteString(fmt.Sprintf("Content: %s\n\n", cb.truncateContent(doc.Content, 500)))
		}
	}

	// Add current query context
	contextBuilder.WriteString(fmt.Sprintf("CURRENT QUERY: %s\n", query))

	context := contextBuilder.String()

	// Truncate if too long
	if len(context) > cb.maxLength {
		context = context[:cb.maxLength-3] + "..."
	}

	return context, nil
}

// truncateContent truncates content to a specified length
func (cb *SimpleContextBuilder) truncateContent(content string, maxLength int) string {
	if len(content) <= maxLength {
		return content
	}

	// Try to truncate at a word boundary
	truncated := content[:maxLength]
	if lastSpace := strings.LastIndex(truncated, " "); lastSpace > maxLength/2 {
		truncated = truncated[:lastSpace]
	}

	return truncated + "..."
}

// GeminiResponseGenerator generates responses using Gemini with RAG context
type GeminiResponseGenerator struct {
	geminiClient *llm.GeminiClient
}

// NewGeminiResponseGenerator creates a new Gemini response generator
func NewGeminiResponseGenerator(geminiClient *llm.GeminiClient) *GeminiResponseGenerator {
	return &GeminiResponseGenerator{
		geminiClient: geminiClient,
	}
}

// GenerateResponse generates a response using retrieved context
func (rg *GeminiResponseGenerator) GenerateResponse(ctx context.Context, query string, context string, conversationHistory []Message) (*RAGResponse, error) {
	if rg.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available")
	}

	startTime := time.Now()

	prompt := rg.buildPrompt(query, context, conversationHistory)

	response, err := rg.geminiClient.GetModel().GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("failed to generate response: %w", err)
	}

	if len(response.Candidates) == 0 {
		return nil, fmt.Errorf("no response candidates from Gemini")
	}

	candidate := response.Candidates[0]
	if len(candidate.Content.Parts) == 0 {
		return nil, fmt.Errorf("no content parts in response")
	}

	var responseText string
	if textPart, ok := candidate.Content.Parts[0].(genai.Text); ok {
		responseText = string(textPart)
	} else {
		return nil, fmt.Errorf("unexpected response format")
	}

	// Parse the response to extract structured information
	ragResponse := &RAGResponse{
		Response:       responseText,
		ProcessingTime: time.Since(startTime),
		Tokens:         len(responseText) / 4, // Rough estimation
	}

	// Try to extract suggested queries and data queries from the response
	ragResponse.SuggestedQueries = rg.extractSuggestedQueries(responseText)
	ragResponse.DataQueries = rg.extractDataQueries(responseText)
	ragResponse.Visualizations = rg.extractVisualizationSuggestions(responseText)

	return ragResponse, nil
}

// buildPrompt builds the prompt for Gemini
func (rg *GeminiResponseGenerator) buildPrompt(query, context string, conversationHistory []Message) string {
	var promptBuilder strings.Builder

	promptBuilder.WriteString(`You are an intelligent database assistant with access to comprehensive data across multiple sources. Use the provided context to give accurate, helpful answers.

`)

	if context != "" {
		promptBuilder.WriteString(fmt.Sprintf("CONTEXT:\n%s\n\n", context))
	}

	promptBuilder.WriteString(fmt.Sprintf("USER QUERY: %s\n\n", query))

	promptBuilder.WriteString(`INSTRUCTIONS:
1. Use the provided context to inform your answer
2. Be specific about which data sources you're referencing
3. If you need to query data, suggest specific queries
4. If visualizations would help, suggest appropriate chart types
5. Ask clarifying questions if the query is ambiguous
6. Provide actionable next steps when relevant

RESPONSE GUIDELINES:
- Reference specific data sources when citing information
- Suggest follow-up queries when appropriate
- Recommend visualizations for data analysis
- Be conversational but informative
- If no relevant context is available, say so clearly

`)

	if len(conversationHistory) > 0 {
		promptBuilder.WriteString("CONVERSATION CONTEXT:\n")
		for _, message := range conversationHistory {
			role := strings.Title(message.Role)
			promptBuilder.WriteString(fmt.Sprintf("%s: %s\n", role, message.Content))
		}
		promptBuilder.WriteString("\n")
	}

	promptBuilder.WriteString("Provide a helpful, accurate response:")

	return promptBuilder.String()
}

// extractSuggestedQueries extracts suggested queries from the response
func (rg *GeminiResponseGenerator) extractSuggestedQueries(response string) []string {
	var queries []string

	// Look for patterns like "You could also ask:" or "Try these queries:"
	lines := strings.Split(response, "\n")
	inSuggestions := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.Contains(strings.ToLower(line), "suggest") ||
			strings.Contains(strings.ToLower(line), "also ask") ||
			strings.Contains(strings.ToLower(line), "try") {
			inSuggestions = true
			continue
		}

		if inSuggestions && line != "" && !strings.HasPrefix(line, "-") {
			// Extract query-like text
			if strings.Contains(line, "SELECT") || strings.Contains(line, "SHOW") ||
				strings.Contains(line, "COUNT") || strings.Contains(line, "SUM") {
				queries = append(queries, line)
			}
		}
	}

	return queries
}

// extractDataQueries extracts data queries from the response
func (rg *GeminiResponseGenerator) extractDataQueries(response string) []string {
	var queries []string

	// Look for SQL queries in the response
	lines := strings.Split(response, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToUpper(line), "SELECT") ||
			strings.HasPrefix(strings.ToUpper(line), "SHOW") ||
			strings.HasPrefix(strings.ToUpper(line), "DESCRIBE") {
			queries = append(queries, line)
		}
	}

	return queries
}

// extractVisualizationSuggestions extracts visualization suggestions from the response
func (rg *GeminiResponseGenerator) extractVisualizationSuggestions(response string) []VisualizationSuggestion {
	var suggestions []VisualizationSuggestion

	// Look for visualization-related keywords
	responseLower := strings.ToLower(response)

	if strings.Contains(responseLower, "chart") ||
		strings.Contains(responseLower, "graph") ||
		strings.Contains(responseLower, "visual") ||
		strings.Contains(responseLower, "plot") {

		suggestion := VisualizationSuggestion{
			Type:        rg.inferChartType(responseLower),
			Title:       "Data Visualization",
			Description: "Visualization recommended based on query analysis",
			Query:       "SELECT * FROM relevant_table", // Placeholder
		}

		suggestions = append(suggestions, suggestion)
	}

	return suggestions
}

// inferChartType infers the chart type from response text
func (rg *GeminiResponseGenerator) inferChartType(response string) string {
	response = strings.ToLower(response)

	if strings.Contains(response, "bar") {
		return "bar"
	}
	if strings.Contains(response, "line") {
		return "line"
	}
	if strings.Contains(response, "pie") {
		return "pie"
	}
	if strings.Contains(response, "scatter") {
		return "scatter"
	}

	return "table"
}
