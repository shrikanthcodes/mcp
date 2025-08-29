package rag

import (
	"context"
	"fmt"

	"github.com/mcpdb/mcpdb/internal/llm"
)

// GeminiEmbeddingService uses Gemini AI to generate text embeddings
type GeminiEmbeddingService struct {
	geminiClient *llm.GeminiClient
	model        string
}

// NewGeminiEmbeddingService creates a new Gemini embedding service
func NewGeminiEmbeddingService(geminiClient *llm.GeminiClient, model string) *GeminiEmbeddingService {
	if model == "" {
		model = "embedding-001"
	}
	return &GeminiEmbeddingService{
		geminiClient: geminiClient,
		model:        model,
	}
}

// GenerateEmbedding generates an embedding for a single text
func (es *GeminiEmbeddingService) GenerateEmbedding(ctx context.Context, text string) (*EmbeddingResponse, error) {
	if es.geminiClient == nil {
		return nil, fmt.Errorf("gemini client not available")
	}

	// Use Gemini's embedding API
	// Note: This is a simplified implementation. In practice, you'd use the actual
	// embedding model API when available from Gemini

	// For now, we'll use a workaround by creating a text representation that can be used
	// with the existing Gemini client for semantic similarity

	response := &EmbeddingResponse{
		Tokens: len(text) / 4, // Rough token estimation
	}

	// Generate a pseudo-embedding based on text characteristics
	// This is a placeholder until Gemini provides proper embedding APIs
	response.Embedding = es.generatePseudoEmbedding(text)

	return response, nil
}

// GenerateEmbeddings generates embeddings for multiple texts
func (es *GeminiEmbeddingService) GenerateEmbeddings(ctx context.Context, texts []string) ([]*EmbeddingResponse, error) {
	responses := make([]*EmbeddingResponse, len(texts))

	for i, text := range texts {
		response, err := es.GenerateEmbedding(ctx, text)
		if err != nil {
			return nil, fmt.Errorf("failed to generate embedding for text %d: %w", i, err)
		}
		responses[i] = response
	}

	return responses, nil
}

// generatePseudoEmbedding creates a pseudo-embedding based on text characteristics
// This is a temporary implementation until Gemini provides proper embedding APIs
func (es *GeminiEmbeddingService) generatePseudoEmbedding(text string) []float64 {
	// Create a 768-dimensional embedding (similar to BERT-like models)
	embedding := make([]float64, 768)

	// Use text characteristics to create a deterministic but varied embedding
	hash := 0
	for _, char := range text {
		hash = hash*31 + int(char)
	}

	// Distribute the hash across the embedding dimensions
	for i := range embedding {
		// Create variation based on position and hash
		embedding[i] = float64((hash+i*i)%1000-500) / 500.0
	}

	return embedding
}

// InMemoryVectorStore implements VectorStore using in-memory storage
type InMemoryVectorStore struct {
	documents map[string]*Document
}

// NewInMemoryVectorStore creates a new in-memory vector store
func NewInMemoryVectorStore() VectorStore {
	return &InMemoryVectorStore{
		documents: make(map[string]*Document),
	}
}

// Store stores a document in the vector store
func (vs *InMemoryVectorStore) Store(ctx context.Context, doc *Document) error {
	if doc.ID == "" {
		return fmt.Errorf("document ID is required")
	}

	if len(doc.Embedding) == 0 {
		return fmt.Errorf("document embedding is required")
	}

	vs.documents[doc.ID] = doc
	return nil
}

// Retrieve retrieves documents similar to the given embedding
func (vs *InMemoryVectorStore) Retrieve(ctx context.Context, req *RetrievalRequest) ([]RetrievalResult, error) {
	if len(req.Embedding) == 0 {
		return nil, fmt.Errorf("query embedding is required")
	}

	var results []RetrievalResult

	for _, doc := range vs.documents {
		if len(doc.Embedding) != len(req.Embedding) {
			continue // Skip documents with different embedding dimensions
		}

		// Calculate cosine similarity
		score := vs.cosineSimilarity(req.Embedding, doc.Embedding)

		// Apply similarity threshold
		if score < 0.1 { // Very low threshold for now due to pseudo-embeddings
			continue
		}

		results = append(results, RetrievalResult{
			Document: doc,
			Score:    score,
		})
	}

	// Sort by score (highest first)
	for i := 0; i < len(results)-1; i++ {
		for j := i + 1; j < len(results); j++ {
			if results[i].Score < results[j].Score {
				results[i], results[j] = results[j], results[i]
			}
		}
	}

	// Limit results
	if len(results) > req.TopK {
		results = results[:req.TopK]
	}

	// Assign ranks
	for i := range results {
		results[i].Rank = i + 1
	}

	return results, nil
}

// Update updates a document's embedding
func (vs *InMemoryVectorStore) Update(ctx context.Context, docID string, embedding []float64) error {
	doc, exists := vs.documents[docID]
	if !exists {
		return fmt.Errorf("document not found: %s", docID)
	}

	doc.Embedding = embedding
	doc.UpdatedAt = doc.UpdatedAt // Keep original creation time

	return nil
}

// Delete deletes a document from the vector store
func (vs *InMemoryVectorStore) Delete(ctx context.Context, docID string) error {
	if _, exists := vs.documents[docID]; !exists {
		return fmt.Errorf("document not found: %s", docID)
	}

	delete(vs.documents, docID)
	return nil
}

// Search searches for documents using natural language and embedding
func (vs *InMemoryVectorStore) Search(ctx context.Context, query string, embedding []float64, topK int) ([]RetrievalResult, error) {
	req := &RetrievalRequest{
		Query:     query,
		Embedding: embedding,
		TopK:      topK,
	}

	return vs.Retrieve(ctx, req)
}

// cosineSimilarity calculates cosine similarity between two vectors
func (vs *InMemoryVectorStore) cosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) {
		return 0
	}

	var dotProduct, normA, normB float64

	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (normA * normB)
}
