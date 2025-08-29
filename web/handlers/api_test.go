package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mcpdb/mcpdb/internal/cloud"
	"github.com/mcpdb/mcpdb/internal/database"
)

// TestWebHandlers tests the web API handlers
func TestWebHandlers(t *testing.T) {
	// Create test database manager
	dbManager := database.NewDatabaseManager()
	
	// Add a test SQLite provider
	sqliteConfig := database.ProviderConfig{
		Name:         "test-sqlite",
		Provider:     database.ProviderLocal,
		DatabaseType: database.SQLite,
		ConnectionURL: ":memory:",
		MaxOpenConns: 5,
		MaxIdleConns: 2,
		ConnMaxLifetime: 5 * time.Minute,
	}
	
	err := dbManager.AddProvider("test-sqlite", sqliteConfig)
	if err != nil {
		t.Fatalf("Failed to add test provider: %v", err)
	}
	
	// Connect to test provider
	ctx := context.Background()
	err = dbManager.ConnectProvider(ctx, "test-sqlite")
	if err != nil {
		t.Fatalf("Failed to connect to test provider: %v", err)
	}
	
	// Create test table
	_, err = dbManager.ExecuteQuery(ctx, "test-sqlite", `
		CREATE TABLE test_users (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			email TEXT UNIQUE NOT NULL
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}
	
	// Insert test data
	_, err = dbManager.ExecuteQuery(ctx, "test-sqlite", `
		INSERT INTO test_users (name, email) VALUES 
		('Alice', 'alice@example.com'),
		('Bob', 'bob@example.com')
	`)
	if err != nil {
		t.Fatalf("Failed to insert test data: %v", err)
	}
	
	// Create cloud service (can be nil for testing)
	var cloudService *cloud.CloudService = nil
	
	deps := Deps{
		DB:    dbManager,
		Cloud: cloudService,
	}
	
	// Test Health handler
	t.Run("Health", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		w := httptest.NewRecorder()
		
		Health(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		
		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil {
			t.Errorf("Failed to parse response: %v", err)
		}
		
		if response["status"] != "healthy" {
			t.Errorf("Expected status 'healthy', got '%v'", response["status"])
		}
		
		// Check that database service is included
		if services, ok := response["services"].(map[string]interface{}); ok {
			if _, hasDB := services["database"]; !hasDB {
				t.Error("Expected database service in health response")
			}
		}
	})
	
	// Test Providers handler - GET
	t.Run("Providers_GET", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/providers", nil)
		w := httptest.NewRecorder()
		
		Providers(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		
		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil {
			t.Errorf("Failed to parse response: %v", err)
		}
		
		providers, ok := response["providers"].([]interface{})
		if !ok {
			t.Error("Expected providers array in response")
		} else if len(providers) == 0 {
			t.Error("Expected at least one provider")
		}
		
		// Check if our test provider is listed
		found := false
		for _, provider := range providers {
			if provider == "test-sqlite" {
				found = true
				break
			}
		}
		if !found {
			t.Error("Expected test-sqlite provider in list")
		}
	})
	
	// Test Providers handler - POST (should return not implemented)
	t.Run("Providers_POST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/providers", strings.NewReader("{}"))
		w := httptest.NewRecorder()
		
		Providers(deps)(w, req)
		
		if w.Code != http.StatusNotImplemented {
			t.Errorf("Expected status 501, got %d", w.Code)
		}
	})
	
	// Test Databases handler
	t.Run("Databases", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/databases?provider=test-sqlite", nil)
		w := httptest.NewRecorder()
		
		Databases(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		
		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil {
			t.Errorf("Failed to parse response: %v", err)
		}
		
		if _, hasConnInfo := response["connection_info"]; !hasConnInfo {
			t.Error("Expected connection_info in response")
		}
		
		if tables, ok := response["tables"].([]interface{}); ok {
			found := false
			for _, table := range tables {
				if table == "test_users" {
					found = true
					break
				}
			}
			if !found {
				t.Error("Expected test_users table in tables list")
			}
		} else {
			t.Error("Expected tables array in response")
		}
	})
	
	// Test Query handler
	t.Run("Query", func(t *testing.T) {
		queryReq := map[string]interface{}{
			"provider": "test-sqlite",
			"query":    "SELECT COUNT(*) as count FROM test_users",
			"natural":  false,
		}
		
		reqBody, _ := json.Marshal(queryReq)
		req := httptest.NewRequest(http.MethodPost, "/query", strings.NewReader(string(reqBody)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		
		Query(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		
		var response database.QueryResult
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil {
			t.Errorf("Failed to parse response: %v", err)
		}
		
		if len(response.Rows) != 1 {
			t.Errorf("Expected 1 row, got %d", len(response.Rows))
		}
		
		// Check the count value
		if count, ok := response.Rows[0]["count"].(float64); !ok || count != 2 {
			t.Errorf("Expected count of 2, got %v", response.Rows[0]["count"])
		}
	})
	
	// Test Schema handler
	t.Run("Schema", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/schema?provider=test-sqlite", nil)
		w := httptest.NewRecorder()
		
		Schema(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		
		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil {
			t.Errorf("Failed to parse response: %v", err)
		}
		
		if schema, ok := response["schema"]; !ok || schema == "" {
			t.Error("Expected non-empty schema in response")
		}
	})
	
	// Test History handler
	t.Run("History", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/history", nil)
		w := httptest.NewRecorder()
		
		History(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		
		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil {
			t.Errorf("Failed to parse response: %v", err)
		}
		
		if _, hasHistory := response["history"]; !hasHistory {
			t.Error("Expected history field in response")
		}
	})
	
	// Test Favorites handler - GET
	t.Run("Favorites_GET", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/favorites", nil)
		w := httptest.NewRecorder()
		
		Favorites(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		
		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil {
			t.Errorf("Failed to parse response: %v", err)
		}
		
		if _, hasFavorites := response["favorites"]; !hasFavorites {
			t.Error("Expected favorites field in response")
		}
	})
	
	// Test Favorites handler - POST
	t.Run("Favorites_POST", func(t *testing.T) {
		favoriteReq := map[string]interface{}{
			"name":        "Test Query",
			"query":       "SELECT * FROM test_users",
			"provider":    "test-sqlite",
			"description": "Test favorite query",
		}
		
		reqBody, _ := json.Marshal(favoriteReq)
		req := httptest.NewRequest(http.MethodPost, "/favorites", strings.NewReader(string(reqBody)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		
		Favorites(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
	})
	
	// Test Metrics handler
	t.Run("Metrics", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		w := httptest.NewRecorder()
		
		Metrics(deps)(w, req)
		
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
		
		var response map[string]interface{}
		err := json.Unmarshal(w.Body.Bytes(), &response)
		if err != nil {
			t.Errorf("Failed to parse response: %v", err)
		}
		
		if _, hasTimestamp := response["timestamp"]; !hasTimestamp {
			t.Error("Expected timestamp field in response")
		}
	})
	
	// Clean up
	defer func() {
		if err := dbManager.DisconnectAll(); err != nil {
			t.Logf("Warning: Failed to disconnect from databases: %v", err)
		}
	}()
}

// TestWebHandlersErrorCases tests error handling in web handlers
func TestWebHandlersErrorCases(t *testing.T) {
	// Create empty deps (no database manager)
	deps := Deps{
		DB:    nil,
		Cloud: nil,
	}
	
	t.Run("Health_NoDB", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		w := httptest.NewRecorder()
		
		Health(deps)(w, req)
		
		// Should still return 200 but with no database service
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}
	})
	
	t.Run("Providers_NoDB", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/providers", nil)
		w := httptest.NewRecorder()
		
		Providers(deps)(w, req)
		
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("Expected status 503, got %d", w.Code)
		}
	})
	
	t.Run("Databases_NoDB", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/databases?provider=test", nil)
		w := httptest.NewRecorder()
		
		Databases(deps)(w, req)
		
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("Expected status 503, got %d", w.Code)
		}
	})
	
	t.Run("Query_NoDB", func(t *testing.T) {
		queryReq := map[string]interface{}{
			"provider": "test",
			"query":    "SELECT 1",
			"natural":  false,
		}
		
		reqBody, _ := json.Marshal(queryReq)
		req := httptest.NewRequest(http.MethodPost, "/query", strings.NewReader(string(reqBody)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		
		Query(deps)(w, req)
		
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("Expected status 503, got %d", w.Code)
		}
	})
	
	t.Run("Schema_NoDB", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/schema?provider=test", nil)
		w := httptest.NewRecorder()
		
		Schema(deps)(w, req)
		
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("Expected status 503, got %d", w.Code)
		}
	})
	
	// Test method not allowed cases
	t.Run("Health_POST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/health", nil)
		w := httptest.NewRecorder()
		
		Health(deps)(w, req)
		
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("Expected status 405, got %d", w.Code)
		}
	})
	
	t.Run("Databases_POST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/databases", nil)
		w := httptest.NewRecorder()
		
		Databases(deps)(w, req)
		
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("Expected status 405, got %d", w.Code)
		}
	})
	
	t.Run("Query_GET", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/query", nil)
		w := httptest.NewRecorder()
		
		Query(deps)(w, req)
		
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("Expected status 405, got %d", w.Code)
		}
	})
}