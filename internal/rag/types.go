package rag

import (
	"context"
	"time"
)

// RAGConfig holds configuration for the RAG system
type RAGConfig struct {
	EmbeddingModel      string        `yaml:"embedding_model"`
	EmbeddingDimensions int           `yaml:"embedding_dimensions"`
	MaxContextLength    int           `yaml:"max_context_length"`
	SimilarityThreshold float64       `yaml:"similarity_threshold"`
	MaxRetrievedDocs    int           `yaml:"max_retrieved_docs"`
	ConversationTTL     time.Duration `yaml:"conversation_ttl"`
	EnableCaching       bool          `yaml:"enable_caching"`
	CacheTTL            time.Duration `yaml:"cache_ttl"`
}

// Document represents a piece of content that can be embedded and retrieved
type Document struct {
	ID        string                 `json:"id"`
	Content   string                 `json:"content"`
	Metadata  map[string]interface{} `json:"metadata"`
	Source    string                 `json:"source"`
	Type      DocumentType           `json:"type"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
	Embedding []float64              `json:"embedding,omitempty"`
}

// DocumentType defines the type of document
type DocumentType string

const (
	DocumentTypeSchema     DocumentType = "schema"
	DocumentTypeSampleData DocumentType = "sample_data"
	DocumentTypeQueryLog   DocumentType = "query_log"
	DocumentTypeUserInput  DocumentType = "user_input"
)

// EmbeddingRequest represents a request to generate embeddings
type EmbeddingRequest struct {
	Text     string                 `json:"text"`
	Type     DocumentType           `json:"type"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// EmbeddingResponse represents the response from embedding generation
type EmbeddingResponse struct {
	Embedding []float64 `json:"embedding"`
	Tokens    int       `json:"tokens"`
}

// RetrievalRequest represents a request to retrieve relevant documents
type RetrievalRequest struct {
	Query     string                 `json:"query"`
	Embedding []float64              `json:"embedding"`
	TopK      int                    `json:"top_k"`
	Filters   map[string]interface{} `json:"filters,omitempty"`
}

// RetrievalResult represents a retrieved document with similarity score
type RetrievalResult struct {
	Document *Document `json:"document"`
	Score    float64   `json:"score"`
	Rank     int       `json:"rank"`
}

// Conversation represents a conversation session
type Conversation struct {
	ID           string              `json:"id"`
	UserID       string              `json:"user_id,omitempty"`
	Title        string              `json:"title"`
	Messages     []Message           `json:"messages"`
	Context      ConversationContext `json:"context"`
	CreatedAt    time.Time           `json:"created_at"`
	UpdatedAt    time.Time           `json:"updated_at"`
	LastActivity time.Time           `json:"last_activity"`
	IsActive     bool                `json:"is_active"`
}

// Message represents a single message in a conversation
type Message struct {
	ID        string                 `json:"id"`
	Role      string                 `json:"role"` // "user", "assistant", "system"
	Content   string                 `json:"content"`
	Timestamp time.Time              `json:"timestamp"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
	Tokens    int                    `json:"tokens,omitempty"`
}

// ConversationContext maintains context across conversation turns
type ConversationContext struct {
	DataSources     []string               `json:"data_sources"`
	ActiveQueries   []string               `json:"active_queries"`
	UserPreferences map[string]interface{} `json:"user_preferences"`
	SessionData     map[string]interface{} `json:"session_data"`
	TopicHistory    []string               `json:"topic_history"`
}

// RAGRequest represents a request to the RAG system
type RAGRequest struct {
	Query                string                 `json:"query"`
	ConversationID       string                 `json:"conversation_id,omitempty"`
	UserID               string                 `json:"user_id,omitempty"`
	DataSources          []string               `json:"data_sources,omitempty"`
	IncludeVisualization bool                   `json:"include_visualization,omitempty"`
	Context              map[string]interface{} `json:"context,omitempty"`
}

// RAGResponse represents the response from the RAG system
type RAGResponse struct {
	ConversationID   string                    `json:"conversation_id"`
	Response         string                    `json:"response"`
	RetrievedDocs    []RetrievalResult         `json:"retrieved_docs,omitempty"`
	SuggestedQueries []string                  `json:"suggested_queries,omitempty"`
	DataQueries      []string                  `json:"data_queries,omitempty"`
	Visualizations   []VisualizationSuggestion `json:"visualizations,omitempty"`
	Tokens           int                       `json:"tokens"`
	ProcessingTime   time.Duration             `json:"processing_time"`
}

// VisualizationSuggestion represents a suggested visualization
type VisualizationSuggestion struct {
	Type        string                 `json:"type"`
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	Query       string                 `json:"query"`
	Data        map[string]interface{} `json:"data,omitempty"`
}

// RAGSystem is the main interface for the RAG system
type RAGSystem interface {
	ProcessQuery(ctx context.Context, req *RAGRequest) (*RAGResponse, error)
	AddDocument(ctx context.Context, doc *Document) error
	UpdateDocument(ctx context.Context, docID string, content string) error
	DeleteDocument(ctx context.Context, docID string) error
	SearchDocuments(ctx context.Context, query string, filters map[string]interface{}) ([]RetrievalResult, error)
	StartConversation(ctx context.Context, title string, userID string) (*Conversation, error)
	GetConversation(ctx context.Context, conversationID string) (*Conversation, error)
	AddMessage(ctx context.Context, conversationID string, message *Message) error
	GetConversationHistory(ctx context.Context, conversationID string, limit int) ([]Message, error)
	EndConversation(ctx context.Context, conversationID string) error
	CleanupExpiredConversations(ctx context.Context) error
}

// EmbeddingService handles text embedding generation
type EmbeddingService interface {
	GenerateEmbedding(ctx context.Context, text string) (*EmbeddingResponse, error)
	GenerateEmbeddings(ctx context.Context, texts []string) ([]*EmbeddingResponse, error)
}

// VectorStore handles storage and retrieval of vector embeddings
type VectorStore interface {
	Store(ctx context.Context, doc *Document) error
	Retrieve(ctx context.Context, req *RetrievalRequest) ([]RetrievalResult, error)
	Update(ctx context.Context, docID string, embedding []float64) error
	Delete(ctx context.Context, docID string) error
	Search(ctx context.Context, query string, embedding []float64, topK int) ([]RetrievalResult, error)
}

// ConversationStore manages conversation persistence
type ConversationStore interface {
	CreateConversation(ctx context.Context, conv *Conversation) error
	GetConversation(ctx context.Context, conversationID string) (*Conversation, error)
	UpdateConversation(ctx context.Context, conv *Conversation) error
	DeleteConversation(ctx context.Context, conversationID string) error
	ListConversations(ctx context.Context, userID string, limit int, offset int) ([]*Conversation, error)
	AddMessage(ctx context.Context, conversationID string, message *Message) error
	GetMessages(ctx context.Context, conversationID string, limit int, offset int) ([]Message, error)
	CleanupExpired(ctx context.Context, ttl time.Duration) error
}

// ContextBuilder builds context for RAG queries
type ContextBuilder interface {
	BuildContext(ctx context.Context, query string, retrievedDocs []RetrievalResult, conversationHistory []Message) (string, error)
}

// ResponseGenerator generates responses using retrieved context
type ResponseGenerator interface {
	GenerateResponse(ctx context.Context, query string, context string, conversationHistory []Message) (*RAGResponse, error)
}

// RAGManager coordinates all RAG components
type RAGManager struct {
	config            *RAGConfig
	embeddingService  EmbeddingService
	vectorStore       VectorStore
	conversationStore ConversationStore
	contextBuilder    ContextBuilder
	responseGenerator ResponseGenerator
}

// DataSourceIndexer indexes data source schemas and sample data
type DataSourceIndexer struct {
	ragManager  *RAGManager
	dataSources map[string]DataSourceInfo
	lastIndexed map[string]time.Time
}

// DataSourceInfo represents information about a data source for RAG indexing
type DataSourceInfo struct {
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Description string    `json:"description"`
	Schema      string    `json:"schema"`
	SampleData  []string  `json:"sample_data"`
	LastUpdated time.Time `json:"last_updated"`
}

// IndexStats represents indexing statistics
type IndexStats struct {
	TotalDocuments   int           `json:"total_documents"`
	DocumentsIndexed int           `json:"documents_indexed"`
	LastIndexTime    time.Time     `json:"last_index_time"`
	IndexDuration    time.Duration `json:"index_duration"`
	DataSources      []string      `json:"data_sources"`
}
