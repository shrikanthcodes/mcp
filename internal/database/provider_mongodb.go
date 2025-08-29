package database

import (
    "context"
    "encoding/json"
    "fmt"
    "strings"
    "time"

    "github.com/jmoiron/sqlx"
    "go.mongodb.org/mongo-driver/bson"
    "go.mongodb.org/mongo-driver/mongo"
    "go.mongodb.org/mongo-driver/mongo/options"
)

// MongoDBProvider implements DatabaseProvider for MongoDB
type MongoDBProvider struct {
    config ProviderConfig
    client *mongo.Client
    db     *mongo.Database
}

// NewMongoDBAtlasProvider creates a new MongoDB provider
func NewMongoDBAtlasProvider(config ProviderConfig) (*MongoDBProvider, error) {
    if err := ValidateConfig(config); err != nil {
        return nil, fmt.Errorf("invalid config: %w", err)
    }
    provider := &MongoDBProvider{config: config}
    return provider, nil
}

// buildConnectionURI builds MongoDB connection URI from config
func (p *MongoDBProvider) buildConnectionURI() string {
    if p.config.ConnectionURL != "" {
        return p.config.ConnectionURL
    }
    // Build URI manually
    var uri strings.Builder
    uri.WriteString("mongodb")
    if p.config.SSL { uri.WriteString("+srv") }
    uri.WriteString("://")
    if p.config.Username != "" {
        uri.WriteString(p.config.Username)
        if p.config.Password != "" { uri.WriteString(":"+p.config.Password) }
        uri.WriteString("@")
    }
    uri.WriteString(p.config.Host)
    if p.config.Port > 0 && !p.config.SSL { uri.WriteString(fmt.Sprintf(":%d", p.config.Port)) }
    if p.config.Database != "" { uri.WriteString("/"+p.config.Database) }
    return uri.String()
}

// Connect establishes connection to MongoDB
func (p *MongoDBProvider) Connect(ctx context.Context) error {
    uri := p.buildConnectionURI()
    client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
    if err != nil { return fmt.Errorf("failed to connect to MongoDB: %w", err) }
    if err := client.Ping(ctx, nil); err != nil {
        return fmt.Errorf("failed to ping MongoDB: %w", err)
    }
    p.client = client
    p.db = client.Database(p.config.Database)
    return nil
}

// Disconnect closes the MongoDB connection
func (p *MongoDBProvider) Disconnect(ctx context.Context) error {
    if p.client != nil { return p.client.Disconnect(ctx) }
    return nil
}

// Ping tests the MongoDB connection
func (p *MongoDBProvider) Ping(ctx context.Context) error {
    if p.client == nil { return fmt.Errorf("MongoDB client not connected") }
    return p.client.Ping(ctx, nil)
}

// GetConnection returns nil for MongoDB (doesn't use traditional SQL connections)
func (p *MongoDBProvider) GetConnection() (*sqlx.DB, error) { return nil, fmt.Errorf("MongoDB doesn't use traditional SQL connections") }

// GetSchema returns MongoDB database schema information
func (p *MongoDBProvider) GetSchema(ctx context.Context) (string, error) {
    if p.db == nil { return "", fmt.Errorf("MongoDB database not connected") }
    collectionNames, err := p.db.ListCollectionNames(ctx, bson.D{})
    if err != nil { return "", fmt.Errorf("failed to list collections: %w", err) }
    schema := fmt.Sprintf("MongoDB Database: %s\n", p.config.Database)
    schema += "========================\n\n"
    for _, collName := range collectionNames {
        schema += fmt.Sprintf("Collection: %s\n", collName)
        coll := p.db.Collection(collName)
        var sampleDoc bson.M
        err := coll.FindOne(ctx, bson.D{}).Decode(&sampleDoc)
        if err == nil {
            schema += "  Fields (inferred from sample document):\n"
            for field := range sampleDoc { schema += fmt.Sprintf("    - %s\n", field) }
        } else {
            schema += "  Empty collection or no accessible documents\n"
        }
        schema += "\n"
    }
    return schema, nil
}

// GetTableNames returns MongoDB collection names (equivalent to table names)
func (p *MongoDBProvider) GetTableNames(ctx context.Context) ([]string, error) {
    if p.db == nil { return nil, fmt.Errorf("MongoDB database not connected") }
    return p.db.ListCollectionNames(ctx, bson.D{})
}

// GenerateDDL generates collection schema for MongoDB (returns JSON schema)
func (p *MongoDBProvider) GenerateDDL(ctx context.Context, tableNames ...string) (string, error) {
    return "-- MongoDB collections use flexible JSON schema\n-- DDL not applicable for document databases", nil
}

// ExecuteQuery executes a MongoDB query (translated from SQL or native MongoDB query)
func (p *MongoDBProvider) ExecuteQuery(ctx context.Context, query string) (*QueryResult, error) {
    start := time.Now()
    if p.db == nil { return nil, fmt.Errorf("MongoDB database not connected") }
    lower := strings.ToLower(query)
    if strings.Contains(lower, "show collections") || strings.Contains(lower, "show tables") {
        collectionNames, err := p.db.ListCollectionNames(ctx, bson.D{})
        if err != nil { return nil, fmt.Errorf("failed to list collections: %w", err) }
        rows := make([]map[string]interface{}, len(collectionNames))
        for i, name := range collectionNames { rows[i] = map[string]interface{}{"collection_name": name} }
        return &QueryResult{Columns: []string{"collection_name"}, Rows: rows, RowCount: int64(len(rows)), SQL: query, ExecutedAt: start, Duration: time.Since(start)}, nil
    }
    if strings.Contains(lower, "select") && strings.Contains(lower, "from") {
        parts := strings.Split(lower, "from")
        if len(parts) > 1 {
            collectionName := strings.TrimSpace(strings.Split(parts[1], " ")[0])
            coll := p.db.Collection(collectionName)
            cursor, err := coll.Find(ctx, bson.D{}, options.Find().SetLimit(10))
            if err != nil { return nil, fmt.Errorf("failed to query collection %s: %w", collectionName, err) }
            defer cursor.Close(ctx)
            var documents []bson.M
            if err := cursor.All(ctx, &documents); err != nil { return nil, fmt.Errorf("failed to decode documents: %w", err) }
            rows := make([]map[string]interface{}, len(documents))
            columns := []string{"document"}
            for i, doc := range documents {
                jsonBytes, _ := json.Marshal(doc)
                rows[i] = map[string]interface{}{"document": string(jsonBytes)}
            }
            return &QueryResult{Columns: columns, Rows: rows, RowCount: int64(len(rows)), SQL: query, ExecutedAt: start, Duration: time.Since(start)}, nil
        }
    }
    return &QueryResult{Columns: []string{"result"}, Rows: []map[string]interface{}{{"result": "MongoDB query translation not fully implemented. Try 'SHOW COLLECTIONS' or basic SELECT queries."}}, RowCount: 1, SQL: query, ExecutedAt: start, Duration: time.Since(start)}, nil
}

// ExecuteNaturalLanguageQuery executes a natural language query
func (p *MongoDBProvider) ExecuteNaturalLanguageQuery(ctx context.Context, nlQuery string) (*QueryResult, error) {
    return nil, fmt.Errorf("natural language queries not implemented for MongoDB provider")
}

// GetProviderType returns the provider type
func (p *MongoDBProvider) GetProviderType() ProviderType { return ProviderMongoDB }

// GetDatabaseType returns the database type
func (p *MongoDBProvider) GetDatabaseType() DatabaseType { return "mongodb" }

// GetConnectionInfo returns connection information
func (p *MongoDBProvider) GetConnectionInfo() ConnectionInfo {
    return ConnectionInfo{
        Provider:     p.GetProviderType(),
        DatabaseType: p.GetDatabaseType(),
        Host:         p.config.Host,
        Database:     p.config.Database,
        Username:     p.config.Username,
        SSL:          p.config.SSL,
        Features:     []DatabaseFeature{FeatureJSONSupport, FeatureScaling, FeatureCloudBackup},
        Metadata: map[string]interface{}{
            "document_database": true,
            "aggregation":       true,
            "atlas":             true,
        },
    }
}

// SupportsFeature checks if a feature is supported
func (p *MongoDBProvider) SupportsFeature(feature DatabaseFeature) bool {
    supported := []DatabaseFeature{FeatureJSONSupport, FeatureScaling, FeatureCloudBackup, FeatureFullTextSearch}
    for _, f := range supported { if f == feature { return true } }
    return false
}
