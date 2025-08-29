package federation

import (
	"context"
	"time"

	"github.com/mcpdb/mcpdb/internal/database"
)

// FederationConfig holds configuration for the federation layer
type FederationConfig struct {
	MaxConcurrentQueries int           `yaml:"max_concurrent_queries"`
	QueryTimeout         time.Duration `yaml:"query_timeout"`
	EnableCaching        bool          `yaml:"enable_caching"`
	CacheTTL             time.Duration `yaml:"cache_ttl"`
	SchemaSyncInterval   time.Duration `yaml:"schema_sync_interval"`
}

// FederatedQuery represents a query that spans multiple data sources
type FederatedQuery struct {
	ID             string               `json:"id"`
	NaturalQuery   string               `json:"natural_query"`
	SubQueries     []SubQuery           `json:"sub_queries"`
	JoinStrategy   JoinStrategy         `json:"join_strategy"`
	CorrelationKey string               `json:"correlation_key,omitempty"`
	CreatedAt      time.Time            `json:"created_at"`
	Status         FederatedQueryStatus `json:"status"`
}

// SubQuery represents a query against a specific data source
type SubQuery struct {
	ID             string               `json:"id"`
	DataSource     string               `json:"data_source"`
	SQL            string               `json:"sql"`
	PrimaryKeys    []string             `json:"primary_keys"`
	ForeignKeys    []ForeignKeyRelation `json:"foreign_keys"`
	ExpectedSchema []ColumnInfo         `json:"expected_schema"`
	Dependencies   []string             `json:"dependencies,omitempty"` // IDs of queries this depends on
}

// ForeignKeyRelation represents a foreign key relationship
type ForeignKeyRelation struct {
	Table            string `json:"table"`
	Column           string `json:"column"`
	ReferencedTable  string `json:"referenced_table"`
	ReferencedColumn string `json:"referenced_column"`
	DataSource       string `json:"data_source"`
}

// JoinStrategy defines how results from different sources should be combined
type JoinStrategy struct {
	Type         JoinType          `json:"type"`
	Conditions   []JoinCondition   `json:"conditions"`
	Aggregations []AggregationRule `json:"aggregations,omitempty"`
}

// JoinType defines the type of join operation
type JoinType string

const (
	JoinTypeInner     JoinType = "inner"
	JoinTypeLeft      JoinType = "left"
	JoinTypeRight     JoinType = "right"
	JoinTypeFullOuter JoinType = "full_outer"
	JoinTypeUnion     JoinType = "union"
)

// JoinCondition defines a join condition between two sources
type JoinCondition struct {
	LeftSource  string `json:"left_source"`
	LeftColumn  string `json:"left_column"`
	RightSource string `json:"right_source"`
	RightColumn string `json:"right_column"`
	Operator    string `json:"operator"` // "=", ">", "<", etc.
}

// AggregationRule defines how to aggregate data from multiple sources
type AggregationRule struct {
	Column     string   `json:"column"`
	Function   string   `json:"function"` // SUM, AVG, COUNT, etc.
	GroupBy    []string `json:"group_by,omitempty"`
	DataSource string   `json:"data_source"`
}

// FederatedQueryStatus represents the status of a federated query
type FederatedQueryStatus string

const (
	StatusPlanning  FederatedQueryStatus = "planning"
	StatusExecuting FederatedQueryStatus = "executing"
	StatusMerging   FederatedQueryStatus = "merging"
	StatusCompleted FederatedQueryStatus = "completed"
	StatusFailed    FederatedQueryStatus = "failed"
	StatusCancelled FederatedQueryStatus = "cancelled"
)

// QueryResult represents the result from executing a sub-query
type QueryResult struct {
	SubQueryID string                   `json:"sub_query_id"`
	DataSource string                   `json:"data_source"`
	Rows       []map[string]interface{} `json:"rows"`
	RowCount   int                      `json:"row_count"`
	Duration   time.Duration            `json:"duration"`
	Error      string                   `json:"error,omitempty"`
	ExecutedAt time.Time                `json:"executed_at"`
}

// FederatedResult represents the final merged result from all data sources
type FederatedResult struct {
	QueryID       string                   `json:"query_id"`
	NaturalQuery  string                   `json:"natural_query"`
	MergedRows    []map[string]interface{} `json:"merged_rows"`
	RowCount      int                      `json:"row_count"`
	SourcesUsed   []string                 `json:"sources_used"`
	ExecutionTime time.Duration            `json:"execution_time"`
	SubResults    []QueryResult            `json:"sub_results"`
	Status        FederatedQueryStatus     `json:"status"`
	Error         string                   `json:"error,omitempty"`
}

// DataSourceInfo contains metadata about a data source
type DataSourceInfo struct {
	Name         string                 `json:"name"`
	Type         string                 `json:"type"`
	Description  string                 `json:"description"`
	Tables       []TableInfo            `json:"tables"`
	Capabilities []string               `json:"capabilities"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// TableInfo contains schema information about a table
type TableInfo struct {
	Name        string       `json:"name"`
	Columns     []ColumnInfo `json:"columns"`
	PrimaryKey  []string     `json:"primary_key,omitempty"`
	Indexes     []IndexInfo  `json:"indexes,omitempty"`
	RowCount    int64        `json:"row_count,omitempty"`
	Description string       `json:"description,omitempty"`
}

// IndexInfo contains information about a database index
type IndexInfo struct {
	Name     string   `json:"name"`
	Columns  []string `json:"columns"`
	IsUnique bool     `json:"is_unique"`
	Type     string   `json:"type"`
}

// FederationPlanner interface for planning federated queries
type FederationPlanner interface {
	PlanQuery(ctx context.Context, naturalQuery string, sources []DataSourceInfo) (*FederatedQuery, error)
}

// FederationExecutor interface for executing federated queries
type FederationExecutor interface {
	ExecuteQuery(ctx context.Context, query *FederatedQuery) (*FederatedResult, error)
}

// ResultMerger interface for merging results from multiple sources
type ResultMerger interface {
	MergeResults(ctx context.Context, query *FederatedQuery, results []QueryResult) (*FederatedResult, error)
}

// FederationManager coordinates the entire federation process
type FederationManager struct {
	config        *FederationConfig
	planner       FederationPlanner
	executor      FederationExecutor
	merger        ResultMerger
	dbManager     *database.DBManager
	schemaManager *SchemaManager
	cache         *FederationCache
}

// SchemaManager manages schema information across all data sources
type SchemaManager struct {
	sources map[string]DataSourceInfo
}

// FederationCache caches query results and schema information
type FederationCache struct {
	results map[string]*CacheEntry
}

// CacheEntry represents a cached result
type CacheEntry struct {
	Key       string      `json:"key"`
	Value     interface{} `json:"value"`
	CreatedAt time.Time   `json:"created_at"`
	ExpiresAt time.Time   `json:"expires_at"`
	HitCount  int         `json:"hit_count"`
}

// ColumnInfo represents column information (to avoid circular imports)
type ColumnInfo struct {
	Name         string      `json:"name"`
	Type         string      `json:"type"`
	Nullable     bool        `json:"nullable"`
	DefaultValue interface{} `json:"default_value,omitempty"`
	Description  string      `json:"description,omitempty"`
}
