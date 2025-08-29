package rag

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/mcpdb/mcpdb/internal/llm"
)

// NewRAGManager creates a new RAG manager with all components
func NewRAGManager(config *RAGConfig, geminiClient *llm.GeminiClient) *RAGManager {
	return &RAGManager{
		config: config,
		embeddingService: &GeminiEmbeddingService{
			geminiClient: geminiClient,
		},
		vectorStore: &InMemoryVectorStore{
			documents: make(map[string]*Document),
		},
		conversationStore: &InMemoryConversationStore{
			conversations: make(map[string]*Conversation),
		},
		contextBuilder: &SimpleContextBuilder{
			maxLength: config.MaxContextLength,
		},
		responseGenerator: &GeminiResponseGenerator{
			geminiClient: geminiClient,
		},
	}
}

// ProcessQuery processes a natural language query using RAG
func (rm *RAGManager) ProcessQuery(ctx context.Context, req *RAGRequest) (*RAGResponse, error) {
	startTime := time.Now()

	// Get or create conversation
	conversation, err := rm.getOrCreateConversation(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to get conversation: %w", err)
	}

	// Generate embedding for the query
	embedding, err := rm.embeddingService.GenerateEmbedding(ctx, req.Query)
	if err != nil {
		return nil, fmt.Errorf("failed to generate embedding: %w", err)
	}

	// Retrieve relevant documents
	retrievalReq := &RetrievalRequest{
		Query:     req.Query,
		Embedding: embedding.Embedding,
		TopK:      rm.config.MaxRetrievedDocs,
		Filters: map[string]interface{}{
			"data_sources": req.DataSources,
		},
	}

	retrievedDocs, err := rm.vectorStore.Retrieve(ctx, retrievalReq)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve documents: %w", err)
	}

	// Get conversation history
	conversationHistory, err := rm.getConversationHistory(ctx, conversation.ID, 10)
	if err != nil {
		return nil, fmt.Errorf("failed to get conversation history: %w", err)
	}

	// Build context from retrieved documents and conversation history
	context, err := rm.contextBuilder.BuildContext(ctx, req.Query, retrievedDocs, conversationHistory)
	if err != nil {
		return nil, fmt.Errorf("failed to build context: %w", err)
	}

	// Generate response using retrieved context
	response, err := rm.responseGenerator.GenerateResponse(ctx, req.Query, context, conversationHistory)
	if err != nil {
		return nil, fmt.Errorf("failed to generate response: %w", err)
	}

	// Add user message to conversation
	userMessage := &Message{
		ID:        generateID(),
		Role:      "user",
		Content:   req.Query,
		Timestamp: time.Now(),
		Tokens:    embedding.Tokens,
	}

	if err := rm.conversationStore.AddMessage(ctx, conversation.ID, userMessage); err != nil {
		return nil, fmt.Errorf("failed to add user message: %w", err)
	}

	// Add assistant response to conversation
	assistantMessage := &Message{
		ID:        generateID(),
		Role:      "assistant",
		Content:   response.Response,
		Timestamp: time.Now(),
		Tokens:    response.Tokens,
		Metadata: map[string]interface{}{
			"retrieved_docs":  len(retrievedDocs),
			"processing_time": response.ProcessingTime,
		},
	}

	if err := rm.conversationStore.AddMessage(ctx, conversation.ID, assistantMessage); err != nil {
		return nil, fmt.Errorf("failed to add assistant message: %w", err)
	}

	// Update conversation
	conversation.LastActivity = time.Now()
	conversation.UpdatedAt = time.Now()
	if err := rm.conversationStore.UpdateConversation(ctx, conversation); err != nil {
		return nil, fmt.Errorf("failed to update conversation: %w", err)
	}

	response.ConversationID = conversation.ID
	response.ProcessingTime = time.Since(startTime)
	response.RetrievedDocs = retrievedDocs

	return response, nil
}

// AddDocument adds a document to the vector store
func (rm *RAGManager) AddDocument(ctx context.Context, doc *Document) error {
	// Generate embedding for the document
	embedding, err := rm.embeddingService.GenerateEmbedding(ctx, doc.Content)
	if err != nil {
		return fmt.Errorf("failed to generate embedding: %w", err)
	}

	doc.Embedding = embedding.Embedding
	doc.CreatedAt = time.Now()
	doc.UpdatedAt = time.Now()

	// Store in vector store
	return rm.vectorStore.Store(ctx, doc)
}

// SearchDocuments searches for documents using natural language
func (rm *RAGManager) SearchDocuments(ctx context.Context, query string, filters map[string]interface{}) ([]RetrievalResult, error) {
	// Generate embedding for the query
	embedding, err := rm.embeddingService.GenerateEmbedding(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to generate embedding: %w", err)
	}

	// Search vector store
	return rm.vectorStore.Search(ctx, query, embedding.Embedding, rm.config.MaxRetrievedDocs)
}

// StartConversation starts a new conversation
func (rm *RAGManager) StartConversation(ctx context.Context, title string, userID string) (*Conversation, error) {
	conversation := &Conversation{
		ID:           generateID(),
		UserID:       userID,
		Title:        title,
		Messages:     []Message{},
		Context:      ConversationContext{},
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
		LastActivity: time.Now(),
		IsActive:     true,
	}

	if err := rm.conversationStore.CreateConversation(ctx, conversation); err != nil {
		return nil, fmt.Errorf("failed to create conversation: %w", err)
	}

	return conversation, nil
}

// GetConversation retrieves a conversation by ID
func (rm *RAGManager) GetConversation(ctx context.Context, conversationID string) (*Conversation, error) {
	return rm.conversationStore.GetConversation(ctx, conversationID)
}

// AddMessage adds a message to a conversation
func (rm *RAGManager) AddMessage(ctx context.Context, conversationID string, message *Message) error {
	return rm.conversationStore.AddMessage(ctx, conversationID, message)
}

// GetConversationHistory retrieves conversation history
func (rm *RAGManager) GetConversationHistory(ctx context.Context, conversationID string, limit int) ([]Message, error) {
	return rm.conversationStore.GetMessages(ctx, conversationID, limit, 0)
}

// EndConversation ends a conversation
func (rm *RAGManager) EndConversation(ctx context.Context, conversationID string) error {
	conversation, err := rm.conversationStore.GetConversation(ctx, conversationID)
	if err != nil {
		return err
	}

	conversation.IsActive = false
	conversation.UpdatedAt = time.Now()

	return rm.conversationStore.UpdateConversation(ctx, conversation)
}

// CleanupExpiredConversations cleans up expired conversations
func (rm *RAGManager) CleanupExpiredConversations(ctx context.Context) error {
	return rm.conversationStore.CleanupExpired(ctx, rm.config.ConversationTTL)
}

// IndexDataSource indexes a data source for RAG
func (rm *RAGManager) IndexDataSource(ctx context.Context, source *DataSourceInfo) error {
	// Index schema
	schemaDoc := &Document{
		ID:      fmt.Sprintf("schema_%s", source.Name),
		Content: source.Schema,
		Metadata: map[string]interface{}{
			"source":        source.Name,
			"type":          source.Type,
			"document_type": DocumentTypeSchema,
		},
		Source: source.Name,
		Type:   DocumentTypeSchema,
	}

	if err := rm.AddDocument(ctx, schemaDoc); err != nil {
		return fmt.Errorf("failed to index schema: %w", err)
	}

	// Index sample data
	for i, sample := range source.SampleData {
		sampleDoc := &Document{
			ID:      fmt.Sprintf("sample_%s_%d", source.Name, i),
			Content: sample,
			Metadata: map[string]interface{}{
				"source":        source.Name,
				"type":          source.Type,
				"document_type": DocumentTypeSampleData,
				"sample_index":  i,
			},
			Source: source.Name,
			Type:   DocumentTypeSampleData,
		}

		if err := rm.AddDocument(ctx, sampleDoc); err != nil {
			return fmt.Errorf("failed to index sample data %d: %w", i, err)
		}
	}

	return nil
}

// getOrCreateConversation gets an existing conversation or creates a new one
func (rm *RAGManager) getOrCreateConversation(ctx context.Context, req *RAGRequest) (*Conversation, error) {
	if req.ConversationID != "" {
		conversation, err := rm.conversationStore.GetConversation(ctx, req.ConversationID)
		if err == nil {
			return conversation, nil
		}
	}

	// Create new conversation
	title := rm.generateConversationTitle(req.Query)
	return rm.StartConversation(ctx, title, req.UserID)
}

// getConversationHistory retrieves recent conversation history
func (rm *RAGManager) getConversationHistory(ctx context.Context, conversationID string, limit int) ([]Message, error) {
	messages, err := rm.conversationStore.GetMessages(ctx, conversationID, limit, 0)
	if err != nil {
		return nil, err
	}

	// Reverse to get chronological order (newest first to oldest)
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}

	return messages, nil
}

// generateConversationTitle generates a title for a conversation based on the first query
func (rm *RAGManager) generateConversationTitle(query string) string {
	// Simple title generation - take first few words
	words := strings.Fields(query)
	if len(words) > 5 {
		words = words[:5]
	}
	title := strings.Join(words, " ")
	if len(title) > 50 {
		title = title[:47] + "..."
	}
	return title
}

// generateID generates a unique ID
func generateID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return base64.URLEncoding.EncodeToString(bytes)[:16]
}
