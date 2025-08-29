package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/mcpdb/mcpdb/internal/cloud"
	"github.com/mcpdb/mcpdb/internal/database"
)

// Deps bundles dependencies required by HTTP handlers.
type Deps struct {
	DB    *database.DatabaseManager
	Cloud *cloud.CloudService
}

// Health returns the health status of services.
func Health(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		resp := map[string]interface{}{
			"status":    "healthy",
			"timestamp": time.Now(),
			"services":  map[string]interface{}{},
		}

		if d.DB != nil {
			// Simple health check for DatabaseManager - ping all providers
			healthResults := d.DB.PingAll(r.Context())
			dbHealth := map[string]interface{}{
				"status": "healthy",
				"providers": healthResults,
			}
			
			// Check if any provider is unhealthy
			for _, err := range healthResults {
				if err != nil {
					dbHealth["status"] = "unhealthy"
					break
				}
			}
			
			resp["services"].(map[string]interface{})["database"] = dbHealth
		}
		if d.Cloud != nil {
			cloudHealth := d.Cloud.GetHealthStatus()
			resp["services"].(map[string]interface{})["cloud"] = cloudHealth
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}
}

// Providers manages database providers (list/add).
func Providers(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if d.DB == nil {
				http.Error(w, "database service unavailable", http.StatusServiceUnavailable)
				return
			}
			// For DatabaseManager, get list of providers
			providers := d.DB.ListProviders()

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"providers": providers})

		case http.MethodPost:
			// DatabaseManager doesn't support adding providers dynamically via web API
			http.Error(w, "Provider management not supported via web API", http.StatusNotImplemented)
			return

		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// Databases returns connection info and tables for a provider.
func Databases(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if d.DB == nil {
			http.Error(w, "database service unavailable", http.StatusServiceUnavailable)
			return
		}

		provider := r.URL.Query().Get("provider")
		if provider == "" {
			http.Error(w, "Provider name required", http.StatusBadRequest)
			return
		}

		tables, err := d.DB.GetTableNames(r.Context(), provider)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		connInfo, err := d.DB.GetConnectionInfo(provider)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"connection_info": connInfo,
			"tables":          tables,
		})
	}
}

// Query executes SQL or natural language queries.
func Query(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if d.DB == nil {
			http.Error(w, "database service unavailable", http.StatusServiceUnavailable)
			return
		}

		var req struct {
			Provider string `json:"provider"`
			Query    string `json:"query"`
			Natural  bool   `json:"natural"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		var result *database.QueryResult
		var err error
		if req.Natural {
			result, err = d.DB.ExecuteNaturalLanguageQuery(r.Context(), req.Provider, req.Query)
		} else {
			result, err = d.DB.ExecuteQuery(r.Context(), req.Provider, req.Query)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}

// Schema returns database schema information.
func Schema(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if d.DB == nil {
			http.Error(w, "database service unavailable", http.StatusServiceUnavailable)
			return
		}

		provider := r.URL.Query().Get("provider")
		if provider == "" {
			http.Error(w, "Provider name required", http.StatusBadRequest)
			return
		}
		schema, err := d.DB.GetSchema(r.Context(), provider)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"schema": schema})
	}
}

// History returns recent query history (placeholder).
func History(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 50
		}
		_ = limit // placeholder for future filtering
		history := []database.HistoryEntry{}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"history": history})
	}
}

// Favorites manages favorite queries (placeholder).
func Favorites(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			favorites := []database.FavoriteQuery{}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"favorites": favorites})
		case http.MethodPost:
			var fav database.FavoriteQuery
			if err := json.NewDecoder(r.Body).Decode(&fav); err != nil {
				http.Error(w, "Invalid request body", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"message": "Favorite added successfully"})
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// Backup manages database backups (placeholder).
func Backup(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			backups := []database.BackupMetadata{}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"backups": backups})
		case http.MethodPost:
			var req struct {
				Provider    string              `json:"provider"`
				BackupType  database.BackupType `json:"backup_type"`
				Description string              `json:"description"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "Invalid request body", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"message": "Backup created successfully"})
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// Metrics returns system metrics (cloud-backed if available).
func Metrics(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		metrics := map[string]interface{}{
			"timestamp": time.Now(),
		}
		if d.Cloud != nil {
			metrics["cloud"] = d.Cloud.GetMetrics()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(metrics)
	}
}
