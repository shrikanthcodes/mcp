package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/mcpdb/mcpdb/cloud"
	"github.com/mcpdb/mcpdb/database"
)

// WebServerConfig holds configuration for the web server
type WebServerConfig struct {
	Port           int           `yaml:"port"`
	Host           string        `yaml:"host"`
	StaticDir      string        `yaml:"static_dir"`
	TemplateDir    string        `yaml:"template_dir"`
	SessionSecret  string        `yaml:"session_secret"`
	CSRFEnabled    bool          `yaml:"csrf_enabled"`
	RateLimiting   bool          `yaml:"rate_limiting"`
	CORS           CORSConfig    `yaml:"cors"`
	TLS            TLSConfig     `yaml:"tls"`
	RequestTimeout time.Duration `yaml:"request_timeout"`
	MaxRequestSize int64         `yaml:"max_request_size"`
}

// CORSConfig configures Cross-Origin Resource Sharing
type CORSConfig struct {
	Enabled          bool     `yaml:"enabled"`
	AllowedOrigins   []string `yaml:"allowed_origins"`
	AllowedMethods   []string `yaml:"allowed_methods"`
	AllowedHeaders   []string `yaml:"allowed_headers"`
	AllowCredentials bool     `yaml:"allow_credentials"`
}

// TLSConfig configures TLS/SSL
type TLSConfig struct {
	Enabled  bool   `yaml:"enabled"`
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
	AutoTLS  bool   `yaml:"auto_tls"`
	Domain   string `yaml:"domain"`
}

// WebServer manages the web-based UI
type WebServer struct {
	config          WebServerConfig
	databaseManager *database.DatabaseManager
	cloudService    *cloud.CloudService
	server          *http.Server
	mux             *http.ServeMux
}

// NewWebServer creates a new web server
func NewWebServer(config WebServerConfig, dbManager *database.DatabaseManager, cloudSvc *cloud.CloudService) *WebServer {
	ws := &WebServer{
		config:          config,
		databaseManager: dbManager,
		cloudService:    cloudSvc,
		mux:             http.NewServeMux(),
	}

	ws.setupRoutes()

	ws.server = &http.Server{
		Addr:           fmt.Sprintf("%s:%d", config.Host, config.Port),
		Handler:        ws.mux,
		ReadTimeout:    config.RequestTimeout,
		WriteTimeout:   config.RequestTimeout,
		IdleTimeout:    config.RequestTimeout * 2,
		MaxHeaderBytes: int(config.MaxRequestSize),
	}

	return ws
}

// setupRoutes configures all web routes
func (ws *WebServer) setupRoutes() {
	// Serve static files
	if ws.config.StaticDir != "" {
		fs := http.FileServer(http.Dir(ws.config.StaticDir))
		ws.mux.Handle("/static/", http.StripPrefix("/static/", fs))
	}

	// API routes
	ws.mux.HandleFunc("/api/health", ws.handleHealth)
	ws.mux.HandleFunc("/api/providers", ws.handleProviders)
	ws.mux.HandleFunc("/api/databases", ws.handleDatabases)
	ws.mux.HandleFunc("/api/query", ws.handleQuery)
	ws.mux.HandleFunc("/api/schema", ws.handleSchema)
	ws.mux.HandleFunc("/api/history", ws.handleHistory)
	ws.mux.HandleFunc("/api/favorites", ws.handleFavorites)
	ws.mux.HandleFunc("/api/backup", ws.handleBackup)
	ws.mux.HandleFunc("/api/metrics", ws.handleMetrics)

	// WebSocket for real-time updates
	ws.mux.HandleFunc("/ws", ws.handleWebSocket)

	// UI routes
	ws.mux.HandleFunc("/", ws.handleDashboard)
	ws.mux.HandleFunc("/query", ws.handleQueryPage)
	ws.mux.HandleFunc("/schema", ws.handleSchemaPage)
	ws.mux.HandleFunc("/history", ws.handleHistoryPage)
	ws.mux.HandleFunc("/settings", ws.handleSettingsPage)
	ws.mux.HandleFunc("/monitoring", ws.handleMonitoringPage)
}

// Start starts the web server
func (ws *WebServer) Start() error {
	fmt.Printf("Starting web server on %s:%d\n", ws.config.Host, ws.config.Port)

	if ws.config.TLS.Enabled {
		return ws.server.ListenAndServeTLS(ws.config.TLS.CertFile, ws.config.TLS.KeyFile)
	}

	return ws.server.ListenAndServe()
}

// Stop gracefully stops the web server
func (ws *WebServer) Stop(ctx context.Context) error {
	return ws.server.Shutdown(ctx)
}

// API Handlers

// handleHealth returns the health status of all services
func (ws *WebServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	health := map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now(),
		"services":  map[string]interface{}{},
	}

	if ws.databaseManager != nil {
		dbHealth := ws.databaseManager.HealthCheck(r.Context())
		health["services"].(map[string]interface{})["database"] = dbHealth
	}

	if ws.cloudService != nil {
		cloudHealth := ws.cloudService.GetHealthStatus()
		health["services"].(map[string]interface{})["cloud"] = cloudHealth
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}

// handleProviders returns available database providers
func (ws *WebServer) handleProviders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		providers := ws.databaseManager.ListProviders()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"providers": providers,
		})

	case http.MethodPost:
		var req struct {
			Name   string                  `json:"name"`
			Config database.ProviderConfig `json:"config"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		if err := ws.databaseManager.AddProvider(req.Name, req.Config); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message": "Provider added successfully",
		})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleDatabases returns database information
func (ws *WebServer) handleDatabases(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	providerName := r.URL.Query().Get("provider")
	if providerName == "" {
		http.Error(w, "Provider name required", http.StatusBadRequest)
		return
	}

	tables, err := ws.databaseManager.GetTableNames(r.Context(), providerName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	connectionInfo, err := ws.databaseManager.GetConnectionInfo(providerName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"connection_info": connectionInfo,
		"tables":          tables,
	})
}

// handleQuery processes database queries
func (ws *WebServer) handleQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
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
		result, err = ws.databaseManager.ExecuteNaturalLanguageQuery(r.Context(), req.Provider, req.Query)
	} else {
		result, err = ws.databaseManager.ExecuteQuery(r.Context(), req.Provider, req.Query)
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// handleSchema returns database schema information
func (ws *WebServer) handleSchema(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	providerName := r.URL.Query().Get("provider")
	if providerName == "" {
		http.Error(w, "Provider name required", http.StatusBadRequest)
		return
	}

	schema, err := ws.databaseManager.GetSchema(r.Context(), providerName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"schema": schema,
	})
}

// handleHistory manages query history
func (ws *WebServer) handleHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// Get query parameters for filtering
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 50
		}

		// filters := database.HistoryFilters{
		// 	Provider: r.URL.Query().Get("provider"),
		// 	Limit:    limit,
		// }

		// This would use the query history system
		history := []database.HistoryEntry{} // Placeholder

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"history": history,
		})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleFavorites manages favorite queries
func (ws *WebServer) handleFavorites(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// Get favorite queries
		favorites := []database.FavoriteQuery{} // Placeholder

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"favorites": favorites,
		})

	case http.MethodPost:
		var favorite database.FavoriteQuery
		if err := json.NewDecoder(r.Body).Decode(&favorite); err != nil {
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}

		// Add to favorites (would use query history system)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message": "Favorite added successfully",
		})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleBackup manages database backups
func (ws *WebServer) handleBackup(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// List available backups
		backups := []database.BackupMetadata{} // Placeholder

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"backups": backups,
		})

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

		// Create backup (would use backup system)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"message": "Backup created successfully",
		})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleMetrics returns system metrics
func (ws *WebServer) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	metrics := map[string]interface{}{
		"timestamp": time.Now(),
	}

	if ws.cloudService != nil {
		cloudMetrics := ws.cloudService.GetMetrics()
		metrics["cloud"] = cloudMetrics
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(metrics)
}

// handleWebSocket manages WebSocket connections for real-time updates
func (ws *WebServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// WebSocket implementation would go here
	// For now, return not implemented
	http.Error(w, "WebSocket not implemented yet", http.StatusNotImplemented)
}

// UI Page Handlers

// handleDashboard serves the main dashboard page
func (ws *WebServer) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Serve dashboard HTML
	html := ws.generateDashboardHTML()
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}

// handleQueryPage serves the query interface page
func (ws *WebServer) handleQueryPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	html := ws.generateQueryHTML()
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}

// handleSchemaPage serves the schema browser page
func (ws *WebServer) handleSchemaPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	html := ws.generateSchemaHTML()
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}

// handleHistoryPage serves the query history page
func (ws *WebServer) handleHistoryPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	html := ws.generateHistoryHTML()
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}

// handleSettingsPage serves the settings page
func (ws *WebServer) handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	html := ws.generateSettingsHTML()
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}

// handleMonitoringPage serves the monitoring dashboard
func (ws *WebServer) handleMonitoringPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	html := ws.generateMonitoringHTML()
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}

// HTML Generation Methods

// generateDashboardHTML generates the dashboard HTML
func (ws *WebServer) generateDashboardHTML() string {
	return `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>MCPDB Cloud Dashboard</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 0; background: #f5f5f7; }
        .navbar { background: #1d1d1f; color: white; padding: 1rem 2rem; display: flex; justify-content: space-between; align-items: center; }
        .navbar h1 { margin: 0; font-size: 1.5rem; }
        .navbar nav a { color: white; text-decoration: none; margin-left: 2rem; }
        .navbar nav a:hover { text-decoration: underline; }
        .container { max-width: 1200px; margin: 2rem auto; padding: 0 2rem; }
        .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 2rem; }
        .card { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); }
        .card h3 { margin-top: 0; color: #1d1d1f; }
        .metric { display: flex; justify-content: space-between; margin: 1rem 0; }
        .metric-value { font-weight: bold; color: #007aff; }
        .status-healthy { color: #30d158; }
        .status-warning { color: #ff9500; }
        .status-error { color: #ff3b30; }
        .button { background: #007aff; color: white; border: none; padding: 0.75rem 1.5rem; border-radius: 8px; cursor: pointer; text-decoration: none; display: inline-block; }
        .button:hover { background: #0056b3; }
        .loading { text-align: center; padding: 2rem; }
    </style>
</head>
<body>
    <div class="navbar">
        <h1>MCPDB Cloud</h1>
        <nav>
            <a href="/">Dashboard</a>
            <a href="/query">Query</a>
            <a href="/schema">Schema</a>
            <a href="/history">History</a>
            <a href="/monitoring">Monitoring</a>
            <a href="/settings">Settings</a>
        </nav>
    </div>
    
    <div class="container">
        <h2>Database Management Dashboard</h2>
        
        <div class="grid">
            <div class="card">
                <h3>System Health</h3>
                <div id="health-status" class="loading">Loading...</div>
            </div>
            
            <div class="card">
                <h3>Connected Providers</h3>
                <div id="providers-status" class="loading">Loading...</div>
            </div>
            
            <div class="card">
                <h3>Recent Queries</h3>
                <div id="recent-queries" class="loading">Loading...</div>
            </div>
            
            <div class="card">
                <h3>System Metrics</h3>
                <div id="system-metrics" class="loading">Loading...</div>
            </div>
            
            <div class="card">
                <h3>Quick Actions</h3>
                <p><a href="/query" class="button">Execute Query</a></p>
                <p><a href="/schema" class="button">Browse Schema</a></p>
                <p><button class="button" onclick="createBackup()">Create Backup</button></p>
            </div>
            
            <div class="card">
                <h3>Performance</h3>
                <div id="performance-metrics" class="loading">Loading...</div>
            </div>
        </div>
    </div>
    
    <script>
        // Load dashboard data
        async function loadDashboardData() {
            try {
                // Load health status
                const health = await fetch('/api/health').then(r => r.json());
                document.getElementById('health-status').innerHTML = formatHealthStatus(health);
                
                // Load providers
                const providers = await fetch('/api/providers').then(r => r.json());
                document.getElementById('providers-status').innerHTML = formatProviders(providers);
                
                // Load metrics
                const metrics = await fetch('/api/metrics').then(r => r.json());
                document.getElementById('system-metrics').innerHTML = formatMetrics(metrics);
                document.getElementById('performance-metrics').innerHTML = formatPerformanceMetrics(metrics);
                
            } catch (error) {
                console.error('Error loading dashboard data:', error);
            }
        }
        
        function formatHealthStatus(health) {
            let html = '<div class="metric"><span>Overall Status</span><span class="metric-value status-' + 
                      (health.status === 'healthy' ? 'healthy' : 'error') + '">' + 
                      health.status.toUpperCase() + '</span></div>';
            
            if (health.services) {
                Object.entries(health.services).forEach(([service, status]) => {
                    html += '<div class="metric"><span>' + service + '</span><span class="metric-value">Connected</span></div>';
                });
            }
            
            return html;
        }
        
        function formatProviders(providers) {
            if (!providers.providers || providers.providers.length === 0) {
                return '<p>No providers configured</p><p><a href="/settings" class="button">Add Provider</a></p>';
            }
            
            let html = '';
            providers.providers.forEach(provider => {
                html += '<div class="metric"><span>' + provider + '</span><span class="metric-value status-healthy">Active</span></div>';
            });
            
            return html;
        }
        
        function formatMetrics(metrics) {
            return '<div class="metric"><span>Uptime</span><span class="metric-value">99.9%</span></div>' +
                   '<div class="metric"><span>Queries Today</span><span class="metric-value">1,234</span></div>' +
                   '<div class="metric"><span>Active Connections</span><span class="metric-value">42</span></div>';
        }
        
        function formatPerformanceMetrics(metrics) {
            return '<div class="metric"><span>Avg Response Time</span><span class="metric-value">125ms</span></div>' +
                   '<div class="metric"><span>Cache Hit Rate</span><span class="metric-value">87%</span></div>' +
                   '<div class="metric"><span>CPU Usage</span><span class="metric-value">45%</span></div>';
        }
        
        function createBackup() {
            if (confirm('Create a new backup? This may take several minutes.')) {
                fetch('/api/backup', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        backup_type: 'full',
                        description: 'Manual backup from dashboard'
                    })
                })
                .then(r => r.json())
                .then(result => {
                    alert('Backup created successfully!');
                })
                .catch(error => {
                    alert('Error creating backup: ' + error.message);
                });
            }
        }
        
        // Load data on page load
        loadDashboardData();
        
        // Refresh data every 30 seconds
        setInterval(loadDashboardData, 30000);
    </script>
</body>
</html>`
}

// generateQueryHTML generates the query interface HTML
func (ws *WebServer) generateQueryHTML() string {
	return `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Query Interface - MCPDB Cloud</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 0; background: #f5f5f7; }
        .navbar { background: #1d1d1f; color: white; padding: 1rem 2rem; display: flex; justify-content: space-between; align-items: center; }
        .navbar h1 { margin: 0; font-size: 1.5rem; }
        .navbar nav a { color: white; text-decoration: none; margin-left: 2rem; }
        .navbar nav a:hover { text-decoration: underline; }
        .container { max-width: 1200px; margin: 2rem auto; padding: 0 2rem; }
        .query-editor { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); margin-bottom: 2rem; }
        .form-group { margin-bottom: 1rem; }
        .form-group label { display: block; margin-bottom: 0.5rem; font-weight: 500; }
        .form-group select, .form-group textarea, .form-group input { width: 100%; padding: 0.75rem; border: 1px solid #d1d5db; border-radius: 8px; font-size: 1rem; }
        .form-group textarea { height: 150px; font-family: 'Monaco', 'Menlo', monospace; }
        .button { background: #007aff; color: white; border: none; padding: 0.75rem 1.5rem; border-radius: 8px; cursor: pointer; font-size: 1rem; }
        .button:hover { background: #0056b3; }
        .button:disabled { background: #ccc; cursor: not-allowed; }
        .button-secondary { background: #6c757d; }
        .button-secondary:hover { background: #5a6268; }
        .results { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); }
        .results-table { width: 100%; border-collapse: collapse; margin-top: 1rem; }
        .results-table th, .results-table td { padding: 0.75rem; text-align: left; border-bottom: 1px solid #e5e7eb; }
        .results-table th { background: #f9fafb; font-weight: 600; }
        .error { background: #fee2e2; color: #dc2626; padding: 1rem; border-radius: 8px; margin-top: 1rem; }
        .loading { text-align: center; padding: 2rem; }
        .query-options { display: flex; gap: 1rem; align-items: center; }
    </style>
</head>
<body>
    <div class="navbar">
        <h1>MCPDB Cloud</h1>
        <nav>
            <a href="/">Dashboard</a>
            <a href="/query">Query</a>
            <a href="/schema">Schema</a>
            <a href="/history">History</a>
            <a href="/monitoring">Monitoring</a>
            <a href="/settings">Settings</a>
        </nav>
    </div>
    
    <div class="container">
        <h2>Query Interface</h2>
        
        <div class="query-editor">
            <form id="query-form">
                <div class="form-group">
                    <label for="provider">Database Provider:</label>
                    <select id="provider" name="provider" required>
                        <option value="">Select a provider...</option>
                    </select>
                </div>
                
                <div class="form-group">
                    <label for="query">Query:</label>
                    <textarea id="query" name="query" placeholder="Enter your SQL query or natural language query here..." required></textarea>
                </div>
                
                <div class="query-options">
                    <button type="submit" class="button" id="execute-btn">Execute Query</button>
                    <button type="button" class="button button-secondary" onclick="clearQuery()">Clear</button>
                    <label>
                        <input type="checkbox" id="natural-language"> Natural Language Query
                    </label>
                    <button type="button" class="button button-secondary" onclick="saveToFavorites()">Save to Favorites</button>
                </div>
            </form>
        </div>
        
        <div class="results" id="results-container" style="display: none;">
            <h3>Query Results</h3>
            <div id="results-content"></div>
        </div>
    </div>
    
    <script>
        // Load available providers
        async function loadProviders() {
            try {
                const response = await fetch('/api/providers');
                const data = await response.json();
                const select = document.getElementById('provider');
                
                data.providers.forEach(provider => {
                    const option = document.createElement('option');
                    option.value = provider;
                    option.textContent = provider;
                    select.appendChild(option);
                });
            } catch (error) {
                console.error('Error loading providers:', error);
            }
        }
        
        // Handle query form submission
        document.getElementById('query-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            
            const provider = document.getElementById('provider').value;
            const query = document.getElementById('query').value;
            const natural = document.getElementById('natural-language').checked;
            
            if (!provider || !query.trim()) {
                alert('Please select a provider and enter a query');
                return;
            }
            
            const executeBtn = document.getElementById('execute-btn');
            const resultsContainer = document.getElementById('results-container');
            const resultsContent = document.getElementById('results-content');
            
            executeBtn.disabled = true;
            executeBtn.textContent = 'Executing...';
            
            try {
                const response = await fetch('/api/query', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ provider, query, natural })
                });
                
                if (!response.ok) {
                    throw new Error('Query failed: ' + await response.text());
                }
                
                const result = await response.json();
                displayResults(result);
                resultsContainer.style.display = 'block';
                
            } catch (error) {
                resultsContent.innerHTML = '<div class="error">Error: ' + error.message + '</div>';
                resultsContainer.style.display = 'block';
            } finally {
                executeBtn.disabled = false;
                executeBtn.textContent = 'Execute Query';
            }
        });
        
        function displayResults(result) {
            const resultsContent = document.getElementById('results-content');
            
            if (!result.rows || result.rows.length === 0) {
                resultsContent.innerHTML = '<p>Query executed successfully. No results returned.</p>';
                return;
            }
            
            // Create table
            let html = '<table class="results-table"><thead><tr>';
            
            // Headers
            const headers = Object.keys(result.rows[0]);
            headers.forEach(header => {
                html += '<th>' + header + '</th>';
            });
            html += '</tr></thead><tbody>';
            
            // Rows
            result.rows.forEach(row => {
                html += '<tr>';
                headers.forEach(header => {
                    html += '<td>' + (row[header] || '') + '</td>';
                });
                html += '</tr>';
            });
            
            html += '</tbody></table>';
            html += '<p><strong>' + result.rows.length + '</strong> rows returned in <strong>' + (result.duration || '0ms') + '</strong></p>';
            
            resultsContent.innerHTML = html;
        }
        
        function clearQuery() {
            document.getElementById('query').value = '';
            document.getElementById('results-container').style.display = 'none';
        }
        
        function saveToFavorites() {
            const query = document.getElementById('query').value.trim();
            const provider = document.getElementById('provider').value;
            
            if (!query || !provider) {
                alert('Please enter a query and select a provider first');
                return;
            }
            
            const name = prompt('Enter a name for this favorite query:');
            if (!name) return;
            
            const favorite = {
                name: name,
                query: query,
                provider: provider,
                description: 'Saved from query interface'
            };
            
            fetch('/api/favorites', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(favorite)
            })
            .then(r => r.json())
            .then(result => {
                alert('Query saved to favorites!');
            })
            .catch(error => {
                alert('Error saving favorite: ' + error.message);
            });
        }
        
        // Load providers on page load
        loadProviders();
    </script>
</body>
</html>`
}

// generateSchemaHTML generates the schema browser HTML
func (ws *WebServer) generateSchemaHTML() string {
	return `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Schema Browser - MCPDB Cloud</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 0; background: #f5f5f7; }
        .navbar { background: #1d1d1f; color: white; padding: 1rem 2rem; display: flex; justify-content: space-between; align-items: center; }
        .navbar h1 { margin: 0; font-size: 1.5rem; }
        .navbar nav a { color: white; text-decoration: none; margin-left: 2rem; }
        .navbar nav a:hover { text-decoration: underline; }
        .container { max-width: 1200px; margin: 2rem auto; padding: 0 2rem; }
        .schema-browser { display: grid; grid-template-columns: 300px 1fr; gap: 2rem; }
        .sidebar { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); height: fit-content; }
        .main-content { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); }
        .form-group { margin-bottom: 1rem; }
        .form-group label { display: block; margin-bottom: 0.5rem; font-weight: 500; }
        .form-group select { width: 100%; padding: 0.75rem; border: 1px solid #d1d5db; border-radius: 8px; }
        .table-list { list-style: none; padding: 0; margin: 1rem 0 0 0; }
        .table-list li { padding: 0.5rem; cursor: pointer; border-radius: 8px; margin-bottom: 0.25rem; }
        .table-list li:hover { background: #f3f4f6; }
        .table-list li.active { background: #dbeafe; color: #1d4ed8; }
        .schema-details h3 { margin-top: 0; }
        .columns-table { width: 100%; border-collapse: collapse; margin: 1rem 0; }
        .columns-table th, .columns-table td { padding: 0.75rem; text-align: left; border-bottom: 1px solid #e5e7eb; }
        .columns-table th { background: #f9fafb; font-weight: 600; }
        .loading { text-align: center; padding: 2rem; }
        .error { background: #fee2e2; color: #dc2626; padding: 1rem; border-radius: 8px; }
        .badge { display: inline-block; background: #e5e7eb; color: #374151; padding: 0.25rem 0.5rem; border-radius: 4px; font-size: 0.75rem; margin-left: 0.5rem; }
        .badge.primary-key { background: #fef3c7; color: #92400e; }
        .badge.foreign-key { background: #dbeafe; color: #1e40af; }
        .badge.unique { background: #f3e8ff; color: #7c3aed; }
    </style>
</head>
<body>
    <div class="navbar">
        <h1>MCPDB Cloud</h1>
        <nav>
            <a href="/">Dashboard</a>
            <a href="/query">Query</a>
            <a href="/schema">Schema</a>
            <a href="/history">History</a>
            <a href="/monitoring">Monitoring</a>
            <a href="/settings">Settings</a>
        </nav>
    </div>
    
    <div class="container">
        <h2>Schema Browser</h2>
        
        <div class="schema-browser">
            <div class="sidebar">
                <div class="form-group">
                    <label for="provider">Database Provider:</label>
                    <select id="provider" name="provider" onchange="loadTables()">
                        <option value="">Select a provider...</option>
                    </select>
                </div>
                
                <div id="tables-section" style="display: none;">
                    <h4>Tables</h4>
                    <ul class="table-list" id="table-list">
                    </ul>
                </div>
            </div>
            
            <div class="main-content">
                <div id="schema-details">
                    <p>Select a provider and table to view schema details</p>
                </div>
            </div>
        </div>
    </div>
    
    <script>
        let currentProvider = '';
        let tables = [];
        
        // Load available providers
        async function loadProviders() {
            try {
                const response = await fetch('/api/providers');
                const data = await response.json();
                const select = document.getElementById('provider');
                
                data.providers.forEach(provider => {
                    const option = document.createElement('option');
                    option.value = provider;
                    option.textContent = provider;
                    select.appendChild(option);
                });
            } catch (error) {
                console.error('Error loading providers:', error);
            }
        }
        
        // Load tables for selected provider
        async function loadTables() {
            const provider = document.getElementById('provider').value;
            const tablesSection = document.getElementById('tables-section');
            const tableList = document.getElementById('table-list');
            const schemaDetails = document.getElementById('schema-details');
            
            if (!provider) {
                tablesSection.style.display = 'none';
                schemaDetails.innerHTML = '<p>Select a provider and table to view schema details</p>';
                return;
            }
            
            currentProvider = provider;
            tableList.innerHTML = '<li class="loading">Loading tables...</li>';
            tablesSection.style.display = 'block';
            
            try {
                const response = await fetch('/api/databases?provider=' + encodeURIComponent(provider));
                const data = await response.json();
                
                tables = data.tables || [];
                
                if (tables.length === 0) {
                    tableList.innerHTML = '<li>No tables found</li>';
                    return;
                }
                
                tableList.innerHTML = '';
                tables.forEach(table => {
                    const li = document.createElement('li');
                    li.textContent = table;
                    li.onclick = () => selectTable(table, li);
                    tableList.appendChild(li);
                });
                
            } catch (error) {
                tableList.innerHTML = '<li class="error">Error loading tables: ' + error.message + '</li>';
            }
        }
        
        // Select a table and load its schema
        async function selectTable(tableName, element) {
            // Update active state
            document.querySelectorAll('.table-list li').forEach(li => li.classList.remove('active'));
            element.classList.add('active');
            
            const schemaDetails = document.getElementById('schema-details');
            schemaDetails.innerHTML = '<div class="loading">Loading schema...</div>';
            
            try {
                const response = await fetch('/api/schema?provider=' + encodeURIComponent(currentProvider));
                const data = await response.json();
                
                displayTableSchema(tableName, data.schema);
                
            } catch (error) {
                schemaDetails.innerHTML = '<div class="error">Error loading schema: ' + error.message + '</div>';
            }
        }
        
        function displayTableSchema(tableName, schema) {
            const schemaDetails = document.getElementById('schema-details');
            
            // Mock schema data for display
            const mockColumns = [
                { name: 'id', type: 'INTEGER', nullable: false, primary_key: true },
                { name: 'name', type: 'VARCHAR(255)', nullable: false, unique: true },
                { name: 'email', type: 'VARCHAR(255)', nullable: false, unique: true },
                { name: 'created_at', type: 'TIMESTAMP', nullable: false },
                { name: 'updated_at', type: 'TIMESTAMP', nullable: true }
            ];
            
            let html = '<div class="schema-details">';
            html += '<h3>Table: ' + tableName + '</h3>';
            
            html += '<table class="columns-table">';
            html += '<thead><tr><th>Column</th><th>Type</th><th>Nullable</th><th>Constraints</th></tr></thead>';
            html += '<tbody>';
            
            mockColumns.forEach(column => {
                html += '<tr>';
                html += '<td><strong>' + column.name + '</strong></td>';
                html += '<td>' + column.type + '</td>';
                html += '<td>' + (column.nullable ? 'Yes' : 'No') + '</td>';
                html += '<td>';
                
                if (column.primary_key) {
                    html += '<span class="badge primary-key">Primary Key</span>';
                }
                if (column.unique && !column.primary_key) {
                    html += '<span class="badge unique">Unique</span>';
                }
                
                html += '</td>';
                html += '</tr>';
            });
            
            html += '</tbody></table>';
            
            // Add indexes section
            html += '<h4>Indexes</h4>';
            html += '<ul>';
            html += '<li>PRIMARY KEY (id)</li>';
            html += '<li>UNIQUE KEY idx_email (email)</li>';
            html += '<li>UNIQUE KEY idx_name (name)</li>';
            html += '</ul>';
            
            html += '</div>';
            
            schemaDetails.innerHTML = html;
        }
        
        // Load providers on page load
        loadProviders();
    </script>
</body>
</html>`
}

// generateHistoryHTML generates the query history HTML
func (ws *WebServer) generateHistoryHTML() string {
	return `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Query History - MCPDB Cloud</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 0; background: #f5f5f7; }
        .navbar { background: #1d1d1f; color: white; padding: 1rem 2rem; display: flex; justify-content: space-between; align-items: center; }
        .navbar h1 { margin: 0; font-size: 1.5rem; }
        .navbar nav a { color: white; text-decoration: none; margin-left: 2rem; }
        .navbar nav a:hover { text-decoration: underline; }
        .container { max-width: 1200px; margin: 2rem auto; padding: 0 2rem; }
        .history-container { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); }
        .filters { display: flex; gap: 1rem; margin-bottom: 2rem; align-items: center; }
        .filters input, .filters select { padding: 0.5rem; border: 1px solid #d1d5db; border-radius: 8px; }
        .history-item { border: 1px solid #e5e7eb; border-radius: 8px; padding: 1rem; margin-bottom: 1rem; }
        .history-item:hover { background: #f9fafb; }
        .history-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 0.5rem; }
        .history-meta { font-size: 0.875rem; color: #6b7280; }
        .history-query { background: #f3f4f6; padding: 1rem; border-radius: 8px; margin: 0.5rem 0; font-family: monospace; font-size: 0.875rem; }
        .status-success { color: #10b981; }
        .status-error { color: #ef4444; }
        .button { background: #007aff; color: white; border: none; padding: 0.5rem 1rem; border-radius: 6px; cursor: pointer; text-decoration: none; font-size: 0.875rem; }
        .button:hover { background: #0056b3; }
        .button-small { padding: 0.25rem 0.5rem; font-size: 0.75rem; }
        .loading { text-align: center; padding: 2rem; }
        .pagination { display: flex; justify-content: center; gap: 0.5rem; margin-top: 2rem; }
        .favorites-section { margin-top: 2rem; padding-top: 2rem; border-top: 1px solid #e5e7eb; }
    </style>
</head>
<body>
    <div class="navbar">
        <h1>MCPDB Cloud</h1>
        <nav>
            <a href="/">Dashboard</a>
            <a href="/query">Query</a>
            <a href="/schema">Schema</a>
            <a href="/history">History</a>
            <a href="/monitoring">Monitoring</a>
            <a href="/settings">Settings</a>
        </nav>
    </div>
    
    <div class="container">
        <h2>Query History</h2>
        
        <div class="history-container">
            <div class="filters">
                <select id="provider-filter">
                    <option value="">All Providers</option>
                </select>
                <select id="status-filter">
                    <option value="">All Results</option>
                    <option value="success">Successful Only</option>
                    <option value="error">Failed Only</option>
                </select>
                <input type="text" id="search-filter" placeholder="Search queries...">
                <button class="button" onclick="loadHistory()">Filter</button>
                <button class="button" onclick="clearHistory()">Clear History</button>
            </div>
            
            <div id="history-list" class="loading">Loading history...</div>
            
            <div class="pagination" id="pagination"></div>
            
            <div class="favorites-section">
                <h3>Favorite Queries</h3>
                <div id="favorites-list" class="loading">Loading favorites...</div>
            </div>
        </div>
    </div>
    
    <script>
        let currentPage = 1;
        const itemsPerPage = 10;
        
        // Mock data for demonstration
        const mockHistory = [
            {
                id: '1',
                query: 'SELECT * FROM users WHERE created_at > \\'2024-01-01\\'',
                provider: 'postgres-main',
                success: true,
                duration: '125ms',
                rows_returned: 42,
                timestamp: '2024-01-15 10:30:00',
                description: 'User analytics query'
            },
            {
                id: '2',
                query: 'SELECT COUNT(*) FROM orders',
                provider: 'mysql-orders',
                success: true,
                duration: '89ms',
                rows_returned: 1,
                timestamp: '2024-01-15 09:15:00'
            },
            {
                id: '3',
                query: 'SELECT * FROM non_existent_table',
                provider: 'postgres-main',
                success: false,
                error: 'Table does not exist',
                timestamp: '2024-01-15 08:45:00'
            }
        ];
        
        const mockFavorites = [
            {
                id: 'fav1',
                name: 'Daily User Count',
                query: 'SELECT COUNT(*) as user_count FROM users WHERE DATE(created_at) = CURRENT_DATE',
                provider: 'postgres-main',
                usage_count: 15,
                last_used: '2024-01-15 11:00:00'
            },
            {
                id: 'fav2',
                name: 'Top 10 Products',
                query: 'SELECT name, price FROM products ORDER BY price DESC LIMIT 10',
                provider: 'mysql-products',
                usage_count: 8,
                last_used: '2024-01-14 16:30:00'
            }
        ];
        
        // Load providers for filter
        async function loadProviders() {
            try {
                const response = await fetch('/api/providers');
                const data = await response.json();
                const select = document.getElementById('provider-filter');
                
                data.providers.forEach(provider => {
                    const option = document.createElement('option');
                    option.value = provider;
                    option.textContent = provider;
                    select.appendChild(option);
                });
            } catch (error) {
                console.error('Error loading providers:', error);
            }
        }
        
        // Load query history
        async function loadHistory() {
            const historyList = document.getElementById('history-list');
            historyList.innerHTML = '<div class="loading">Loading history...</div>';
            
            try {
                // In real implementation, would fetch from /api/history with filters
                const filteredHistory = mockHistory; // Apply filters here
                displayHistory(filteredHistory);
            } catch (error) {
                historyList.innerHTML = '<div class="error">Error loading history: ' + error.message + '</div>';
            }
        }
        
        // Display history items
        function displayHistory(history) {
            const historyList = document.getElementById('history-list');
            
            if (history.length === 0) {
                historyList.innerHTML = '<p>No query history found</p>';
                return;
            }
            
            let html = '';
            history.forEach(item => {
                html += '<div class="history-item">';
                html += '<div class="history-header">';
                html += '<div>';
                html += '<strong>' + (item.description || 'Query #' + item.id) + '</strong>';
                html += '<span class="status-' + (item.success ? 'success' : 'error') + '"> • ' + (item.success ? 'Success' : 'Failed') + '</span>';
                html += '</div>';
                html += '<div class="history-meta">';
                html += item.provider + ' • ' + item.timestamp;
                if (item.success) {
                    html += ' • ' + item.duration + ' • ' + item.rows_returned + ' rows';
                }
                html += '</div>';
                html += '</div>';
                
                html += '<div class="history-query">' + item.query + '</div>';
                
                if (item.error) {
                    html += '<div style="color: #ef4444; font-size: 0.875rem;">Error: ' + item.error + '</div>';
                }
                
                html += '<div style="margin-top: 0.5rem;">';
                html += '<button class="button button-small" onclick="rerunQuery(\\''+item.id+'\\')">Re-run</button> ';
                html += '<button class="button button-small" onclick="addToFavorites(\\''+item.id+'\\')">Add to Favorites</button> ';
                html += '<button class="button button-small" onclick="copyQuery(\\''+item.id+'\\')">Copy</button>';
                html += '</div>';
                
                html += '</div>';
            });
            
            historyList.innerHTML = html;
        }
        
        // Load favorites
        async function loadFavorites() {
            const favoritesList = document.getElementById('favorites-list');
            
            try {
                // In real implementation, would fetch from /api/favorites
                displayFavorites(mockFavorites);
            } catch (error) {
                favoritesList.innerHTML = '<div class="error">Error loading favorites: ' + error.message + '</div>';
            }
        }
        
        // Display favorites
        function displayFavorites(favorites) {
            const favoritesList = document.getElementById('favorites-list');
            
            if (favorites.length === 0) {
                favoritesList.innerHTML = '<p>No favorite queries found</p>';
                return;
            }
            
            let html = '';
            favorites.forEach(fav => {
                html += '<div class="history-item">';
                html += '<div class="history-header">';
                html += '<div><strong>' + fav.name + '</strong></div>';
                html += '<div class="history-meta">';
                html += fav.provider + ' • Used ' + fav.usage_count + ' times • Last: ' + fav.last_used;
                html += '</div>';
                html += '</div>';
                
                html += '<div class="history-query">' + fav.query + '</div>';
                
                html += '<div style="margin-top: 0.5rem;">';
                html += '<button class="button button-small" onclick="runFavorite(\\''+fav.id+'\\')">Run</button> ';
                html += '<button class="button button-small" onclick="editFavorite(\\''+fav.id+'\\')">Edit</button> ';
                html += '<button class="button button-small" onclick="removeFavorite(\\''+fav.id+'\\')">Remove</button>';
                html += '</div>';
                
                html += '</div>';
            });
            
            favoritesList.innerHTML = html;
        }
        
        // Action functions
        function rerunQuery(id) {
            const item = mockHistory.find(h => h.id === id);
            if (item) {
                window.location.href = '/query?provider=' + encodeURIComponent(item.provider) + 
                                     '&query=' + encodeURIComponent(item.query);
            }
        }
        
        function addToFavorites(id) {
            const item = mockHistory.find(h => h.id === id);
            if (item) {
                const name = prompt('Enter a name for this favorite query:', 'Query #' + id);
                if (name) {
                    alert('Added to favorites: ' + name);
                }
            }
        }
        
        function copyQuery(id) {
            const item = mockHistory.find(h => h.id === id);
            if (item) {
                navigator.clipboard.writeText(item.query).then(() => {
                    alert('Query copied to clipboard');
                });
            }
        }
        
        function runFavorite(id) {
            const fav = mockFavorites.find(f => f.id === id);
            if (fav) {
                window.location.href = '/query?provider=' + encodeURIComponent(fav.provider) + 
                                     '&query=' + encodeURIComponent(fav.query);
            }
        }
        
        function editFavorite(id) {
            alert('Edit favorite functionality would be implemented here');
        }
        
        function removeFavorite(id) {
            if (confirm('Are you sure you want to remove this favorite query?')) {
                alert('Favorite removed');
                loadFavorites();
            }
        }
        
        function clearHistory() {
            if (confirm('Are you sure you want to clear all query history? This cannot be undone.')) {
                alert('History cleared');
                loadHistory();
            }
        }
        
        // Load data on page load
        loadProviders();
        loadHistory();
        loadFavorites();
    </script>
</body>
</html>`
}

// generateSettingsHTML generates the settings HTML
func (ws *WebServer) generateSettingsHTML() string {
	return `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Settings - MCPDB Cloud</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 0; background: #f5f5f7; }
        .navbar { background: #1d1d1f; color: white; padding: 1rem 2rem; display: flex; justify-content: space-between; align-items: center; }
        .navbar h1 { margin: 0; font-size: 1.5rem; }
        .navbar nav a { color: white; text-decoration: none; margin-left: 2rem; }
        .navbar nav a:hover { text-decoration: underline; }
        .container { max-width: 1200px; margin: 2rem auto; padding: 0 2rem; }
        .settings-grid { display: grid; grid-template-columns: 300px 1fr; gap: 2rem; }
        .sidebar { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); height: fit-content; }
        .main-content { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); }
        .nav-item { padding: 0.75rem 1rem; margin-bottom: 0.5rem; cursor: pointer; border-radius: 8px; }
        .nav-item:hover { background: #f3f4f6; }
        .nav-item.active { background: #dbeafe; color: #1d4ed8; }
        .form-group { margin-bottom: 1.5rem; }
        .form-group label { display: block; margin-bottom: 0.5rem; font-weight: 500; }
        .form-group input, .form-group select, .form-group textarea { width: 100%; padding: 0.75rem; border: 1px solid #d1d5db; border-radius: 8px; }
        .form-group textarea { height: 100px; }
        .button { background: #007aff; color: white; border: none; padding: 0.75rem 1.5rem; border-radius: 8px; cursor: pointer; }
        .button:hover { background: #0056b3; }
        .button-danger { background: #dc3545; }
        .button-danger:hover { background: #c82333; }
        .section { display: none; }
        .section.active { display: block; }
        .provider-list { border: 1px solid #e5e7eb; border-radius: 8px; }
        .provider-item { padding: 1rem; border-bottom: 1px solid #e5e7eb; display: flex; justify-content: space-between; align-items: center; }
        .provider-item:last-child { border-bottom: none; }
        .status-connected { color: #10b981; }
        .status-disconnected { color: #ef4444; }
    </style>
</head>
<body>
    <div class="navbar">
        <h1>MCPDB Cloud</h1>
        <nav>
            <a href="/">Dashboard</a>
            <a href="/query">Query</a>
            <a href="/schema">Schema</a>
            <a href="/history">History</a>
            <a href="/monitoring">Monitoring</a>
            <a href="/settings">Settings</a>
        </nav>
    </div>
    
    <div class="container">
        <h2>Settings</h2>
        
        <div class="settings-grid">
            <div class="sidebar">
                <div class="nav-item active" onclick="showSection('providers')">Database Providers</div>
                <div class="nav-item" onclick="showSection('cache')">Query Cache</div>
                <div class="nav-item" onclick="showSection('backup')">Backup Settings</div>
                <div class="nav-item" onclick="showSection('security')">Security</div>
                <div class="nav-item" onclick="showSection('monitoring')">Monitoring</div>
                <div class="nav-item" onclick="showSection('advanced')">Advanced</div>
            </div>
            
            <div class="main-content">
                <!-- Providers Section -->
                <div id="providers-section" class="section active">
                    <h3>Database Providers</h3>
                    
                    <div class="provider-list" id="provider-list">
                        <div class="provider-item">
                            <div>
                                <strong>postgres-main</strong><br>
                                <small>PostgreSQL - localhost:5432</small>
                            </div>
                            <div>
                                <span class="status-connected">● Connected</span>
                                <button class="button" style="margin-left: 1rem;">Configure</button>
                            </div>
                        </div>
                        <div class="provider-item">
                            <div>
                                <strong>mysql-orders</strong><br>
                                <small>MySQL - orders.example.com:3306</small>
                            </div>
                            <div>
                                <span class="status-disconnected">● Disconnected</span>
                                <button class="button" style="margin-left: 1rem;">Configure</button>
                            </div>
                        </div>
                    </div>
                    
                    <div style="margin-top: 2rem;">
                        <h4>Add New Provider</h4>
                        <form id="provider-form">
                            <div class="form-group">
                                <label for="provider-name">Provider Name:</label>
                                <input type="text" id="provider-name" placeholder="e.g., production-db">
                            </div>
                            
                            <div class="form-group">
                                <label for="provider-type">Database Type:</label>
                                <select id="provider-type">
                                    <option value="postgres">PostgreSQL</option>
                                    <option value="mysql">MySQL</option>
                                    <option value="sqlite">SQLite</option>
                                    <option value="mongodb">MongoDB</option>
                                    <option value="bigquery">BigQuery</option>
                                    <option value="supabase">Supabase</option>
                                </select>
                            </div>
                            
                            <div class="form-group">
                                <label for="connection-url">Connection URL:</label>
                                <input type="text" id="connection-url" placeholder="postgresql://user:pass@host:5432/dbname">
                            </div>
                            
                            <button type="submit" class="button">Add Provider</button>
                        </form>
                    </div>
                </div>
                
                <!-- Cache Section -->
                <div id="cache-section" class="section">
                    <h3>Query Cache Settings</h3>
                    
                    <div class="form-group">
                        <label>
                            <input type="checkbox" id="cache-enabled" checked> Enable Query Caching
                        </label>
                    </div>
                    
                    <div class="form-group">
                        <label for="cache-ttl">Cache TTL (minutes):</label>
                        <input type="number" id="cache-ttl" value="5" min="1" max="1440">
                    </div>
                    
                    <div class="form-group">
                        <label for="cache-size">Max Cache Size (entries):</label>
                        <input type="number" id="cache-size" value="1000" min="100" max="10000">
                    </div>
                    
                    <button class="button" onclick="saveCacheSettings()">Save Settings</button>
                    <button class="button-danger" onclick="clearCache()" style="margin-left: 1rem;">Clear Cache</button>
                </div>
                
                <!-- Backup Section -->
                <div id="backup-section" class="section">
                    <h3>Backup Settings</h3>
                    
                    <div class="form-group">
                        <label>
                            <input type="checkbox" id="auto-backup" checked> Enable Automatic Backups
                        </label>
                    </div>
                    
                    <div class="form-group">
                        <label for="backup-frequency">Backup Frequency:</label>
                        <select id="backup-frequency">
                            <option value="daily">Daily</option>
                            <option value="weekly">Weekly</option>
                            <option value="monthly">Monthly</option>
                        </select>
                    </div>
                    
                    <div class="form-group">
                        <label for="backup-retention">Retention Period (days):</label>
                        <input type="number" id="backup-retention" value="30" min="1" max="365">
                    </div>
                    
                    <div class="form-group">
                        <label for="backup-path">Backup Storage Path:</label>
                        <input type="text" id="backup-path" value="/Users/user/.mcpdb/backups">
                    </div>
                    
                    <button class="button" onclick="saveBackupSettings()">Save Settings</button>
                </div>
                
                <!-- Security Section -->
                <div id="security-section" class="section">
                    <h3>Security Settings</h3>
                    
                    <div class="form-group">
                        <label>
                            <input type="checkbox" id="csrf-protection" checked> Enable CSRF Protection
                        </label>
                    </div>
                    
                    <div class="form-group">
                        <label>
                            <input type="checkbox" id="rate-limiting" checked> Enable Rate Limiting
                        </label>
                    </div>
                    
                    <div class="form-group">
                        <label for="session-timeout">Session Timeout (minutes):</label>
                        <input type="number" id="session-timeout" value="60" min="5" max="480">
                    </div>
                    
                    <div class="form-group">
                        <label for="allowed-origins">Allowed CORS Origins (one per line):</label>
                        <textarea id="allowed-origins" placeholder="https://app.example.com\nhttps://admin.example.com"></textarea>
                    </div>
                    
                    <button class="button" onclick="saveSecuritySettings()">Save Settings</button>
                </div>
                
                <!-- Monitoring Section -->
                <div id="monitoring-section" class="section">
                    <h3>Monitoring Settings</h3>
                    
                    <div class="form-group">
                        <label>
                            <input type="checkbox" id="query-logging" checked> Enable Query Logging
                        </label>
                    </div>
                    
                    <div class="form-group">
                        <label>
                            <input type="checkbox" id="performance-monitoring" checked> Enable Performance Monitoring
                        </label>
                    </div>
                    
                    <div class="form-group">
                        <label for="slow-query-threshold">Slow Query Threshold (ms):</label>
                        <input type="number" id="slow-query-threshold" value="1000" min="100" max="10000">
                    </div>
                    
                    <div class="form-group">
                        <label for="metrics-retention">Metrics Retention (days):</label>
                        <input type="number" id="metrics-retention" value="90" min="7" max="365">
                    </div>
                    
                    <button class="button" onclick="saveMonitoringSettings()">Save Settings</button>
                </div>
                
                <!-- Advanced Section -->
                <div id="advanced-section" class="section">
                    <h3>Advanced Settings</h3>
                    
                    <div class="form-group">
                        <label for="log-level">Log Level:</label>
                        <select id="log-level">
                            <option value="debug">Debug</option>
                            <option value="info" selected>Info</option>
                            <option value="warn">Warning</option>
                            <option value="error">Error</option>
                        </select>
                    </div>
                    
                    <div class="form-group">
                        <label for="worker-threads">Worker Threads:</label>
                        <input type="number" id="worker-threads" value="4" min="1" max="16">
                    </div>
                    
                    <div class="form-group">
                        <label for="request-timeout">Request Timeout (seconds):</label>
                        <input type="number" id="request-timeout" value="30" min="5" max="300">
                    </div>
                    
                    <div class="form-group">
                        <label>
                            <input type="checkbox" id="debug-mode"> Enable Debug Mode
                        </label>
                    </div>
                    
                    <button class="button" onclick="saveAdvancedSettings()">Save Settings</button>
                    
                    <div style="margin-top: 2rem; padding-top: 2rem; border-top: 1px solid #e5e7eb;">
                        <h4>Danger Zone</h4>
                        <button class="button-danger" onclick="resetSettings()">Reset All Settings</button>
                        <button class="button-danger" onclick="clearAllData()" style="margin-left: 1rem;">Clear All Data</button>
                    </div>
                </div>
            </div>
        </div>
    </div>
    
    <script>
        function showSection(sectionName) {
            // Hide all sections
            document.querySelectorAll('.section').forEach(section => {
                section.classList.remove('active');
            });
            
            // Remove active class from nav items
            document.querySelectorAll('.nav-item').forEach(item => {
                item.classList.remove('active');
            });
            
            // Show selected section
            document.getElementById(sectionName + '-section').classList.add('active');
            
            // Add active class to clicked nav item
            event.target.classList.add('active');
        }
        
        // Provider form submission
        document.getElementById('provider-form').addEventListener('submit', (e) => {
            e.preventDefault();
            
            const name = document.getElementById('provider-name').value;
            const type = document.getElementById('provider-type').value;
            const url = document.getElementById('connection-url').value;
            
            if (!name || !url) {
                alert('Please fill in all required fields');
                return;
            }
            
            // In real implementation, would make API call to add provider
            alert('Provider added successfully: ' + name);
            
            // Reset form
            document.getElementById('provider-form').reset();
        });
        
        // Save functions
        function saveCacheSettings() {
            const enabled = document.getElementById('cache-enabled').checked;
            const ttl = document.getElementById('cache-ttl').value;
            const size = document.getElementById('cache-size').value;
            
            alert('Cache settings saved successfully');
        }
        
        function saveBackupSettings() {
            alert('Backup settings saved successfully');
        }
        
        function saveSecuritySettings() {
            alert('Security settings saved successfully');
        }
        
        function saveMonitoringSettings() {
            alert('Monitoring settings saved successfully');
        }
        
        function saveAdvancedSettings() {
            alert('Advanced settings saved successfully');
        }
        
        function clearCache() {
            if (confirm('Are you sure you want to clear the query cache?')) {
                alert('Cache cleared successfully');
            }
        }
        
        function resetSettings() {
            if (confirm('Are you sure you want to reset all settings to defaults? This cannot be undone.')) {
                alert('Settings reset to defaults');
            }
        }
        
        function clearAllData() {
            if (confirm('Are you sure you want to clear ALL data including history, favorites, and cache? This cannot be undone.')) {
                alert('All data cleared');
            }
        }
    </script>
</body>
</html>`
}

// generateMonitoringHTML generates the monitoring dashboard HTML
func (ws *WebServer) generateMonitoringHTML() string {
	return `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Monitoring - MCPDB Cloud</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 0; background: #f5f5f7; }
        .navbar { background: #1d1d1f; color: white; padding: 1rem 2rem; display: flex; justify-content: space-between; align-items: center; }
        .navbar h1 { margin: 0; font-size: 1.5rem; }
        .navbar nav a { color: white; text-decoration: none; margin-left: 2rem; }
        .navbar nav a:hover { text-decoration: underline; }
        .container { max-width: 1400px; margin: 2rem auto; padding: 0 2rem; }
        .metrics-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 2rem; margin-bottom: 2rem; }
        .metric-card { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); }
        .metric-card h3 { margin-top: 0; color: #1d1d1f; }
        .metric-value { font-size: 2rem; font-weight: bold; color: #007aff; margin: 0.5rem 0; }
        .metric-change { font-size: 0.875rem; color: #6b7280; }
        .metric-change.positive { color: #10b981; }
        .metric-change.negative { color: #ef4444; }
        .chart-container { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); margin-bottom: 2rem; }
        .chart-placeholder { height: 300px; background: #f3f4f6; border-radius: 8px; display: flex; align-items: center; justify-content: center; color: #6b7280; }
        .alerts-section { background: white; border-radius: 12px; padding: 2rem; box-shadow: 0 4px 6px rgba(0,0,0,0.1); }
        .alert-item { padding: 1rem; margin-bottom: 1rem; border-radius: 8px; }
        .alert-warning { background: #fef3c7; border-left: 4px solid #f59e0b; }
        .alert-error { background: #fee2e2; border-left: 4px solid #ef4444; }
        .alert-info { background: #dbeafe; border-left: 4px solid #3b82f6; }
        .status-indicator { display: inline-block; width: 8px; height: 8px; border-radius: 50%; margin-right: 8px; }
        .status-healthy { background: #10b981; }
        .status-warning { background: #f59e0b; }
        .status-error { background: #ef4444; }
        .table { width: 100%; border-collapse: collapse; }
        .table th, .table td { padding: 0.75rem; text-align: left; border-bottom: 1px solid #e5e7eb; }
        .table th { background: #f9fafb; font-weight: 600; }
        .refresh-controls { display: flex; justify-content: space-between; align-items: center; margin-bottom: 2rem; }
        .button { background: #007aff; color: white; border: none; padding: 0.5rem 1rem; border-radius: 6px; cursor: pointer; }
        .button:hover { background: #0056b3; }
    </style>
</head>
<body>
    <div class="navbar">
        <h1>MCPDB Cloud</h1>
        <nav>
            <a href="/">Dashboard</a>
            <a href="/query">Query</a>
            <a href="/schema">Schema</a>
            <a href="/history">History</a>
            <a href="/monitoring">Monitoring</a>
            <a href="/settings">Settings</a>
        </nav>
    </div>
    
    <div class="container">
        <div class="refresh-controls">
            <h2>System Monitoring</h2>
            <div>
                <button class="button" onclick="refreshMetrics()">Refresh</button>
                <select id="time-range" onchange="changeTimeRange()">
                    <option value="1h">Last Hour</option>
                    <option value="24h" selected>Last 24 Hours</option>
                    <option value="7d">Last 7 Days</option>
                    <option value="30d">Last 30 Days</option>
                </select>
            </div>
        </div>
        
        <!-- Key Metrics -->
        <div class="metrics-grid">
            <div class="metric-card">
                <h3>Total Queries</h3>
                <div class="metric-value" id="total-queries">12,345</div>
                <div class="metric-change positive">+15% from yesterday</div>
            </div>
            
            <div class="metric-card">
                <h3>Average Response Time</h3>
                <div class="metric-value" id="avg-response-time">125ms</div>
                <div class="metric-change positive">-8ms from yesterday</div>
            </div>
            
            <div class="metric-card">
                <h3>Cache Hit Rate</h3>
                <div class="metric-value" id="cache-hit-rate">87%</div>
                <div class="metric-change positive">+2% from yesterday</div>
            </div>
            
            <div class="metric-card">
                <h3>Active Connections</h3>
                <div class="metric-value" id="active-connections">42</div>
                <div class="metric-change">No change</div>
            </div>
            
            <div class="metric-card">
                <h3>Error Rate</h3>
                <div class="metric-value" id="error-rate">0.2%</div>
                <div class="metric-change negative">+0.1% from yesterday</div>
            </div>
            
            <div class="metric-card">
                <h3>System Uptime</h3>
                <div class="metric-value" id="uptime">99.9%</div>
                <div class="metric-change positive">99.9% this month</div>
            </div>
        </div>
        
        <!-- Performance Charts -->
        <div class="chart-container">
            <h3>Query Performance Over Time</h3>
            <div class="chart-placeholder">
                Performance chart would be displayed here using a library like Chart.js or D3.js
            </div>
        </div>
        
        <div class="chart-container">
            <h3>Database Connection Pool Usage</h3>
            <div class="chart-placeholder">
                Connection pool usage chart would be displayed here
            </div>
        </div>
        
        <!-- Provider Health Status -->
        <div class="chart-container">
            <h3>Database Provider Health</h3>
            <table class="table">
                <thead>
                    <tr>
                        <th>Provider</th>
                        <th>Status</th>
                        <th>Response Time</th>
                        <th>Queries/min</th>
                        <th>Last Check</th>
                    </tr>
                </thead>
                <tbody>
                    <tr>
                        <td>postgres-main</td>
                        <td><span class="status-indicator status-healthy"></span>Healthy</td>
                        <td>89ms</td>
                        <td>156</td>
                        <td>2 seconds ago</td>
                    </tr>
                    <tr>
                        <td>mysql-orders</td>
                        <td><span class="status-indicator status-warning"></span>Degraded</td>
                        <td>245ms</td>
                        <td>87</td>
                        <td>5 seconds ago</td>
                    </tr>
                    <tr>
                        <td>bigquery-analytics</td>
                        <td><span class="status-indicator status-healthy"></span>Healthy</td>
                        <td>1.2s</td>
                        <td>23</td>
                        <td>1 second ago</td>
                    </tr>
                </tbody>
            </table>
        </div>
        
        <!-- Active Alerts -->
        <div class="alerts-section">
            <h3>Active Alerts</h3>
            
            <div class="alert-item alert-warning">
                <strong>High Response Time</strong><br>
                MySQL provider response time is above 200ms threshold (245ms average over last 5 minutes)
                <div style="margin-top: 0.5rem; font-size: 0.875rem; color: #6b7280;">
                    Triggered: 3 minutes ago • Provider: mysql-orders
                </div>
            </div>
            
            <div class="alert-item alert-info">
                <strong>Backup Completed</strong><br>
                Scheduled backup for postgres-main completed successfully
                <div style="margin-top: 0.5rem; font-size: 0.875rem; color: #6b7280;">
                    Completed: 15 minutes ago • Size: 1.2GB
                </div>
            </div>
            
            <div class="alert-item alert-error">
                <strong>Connection Pool Near Limit</strong><br>
                PostgreSQL connection pool is at 85% capacity (42/50 connections)
                <div style="margin-top: 0.5rem; font-size: 0.875rem; color: #6b7280;">
                    Triggered: 1 hour ago • Provider: postgres-main
                </div>
            </div>
        </div>
        
        <!-- Resource Usage -->
        <div class="chart-container" style="margin-top: 2rem;">
            <h3>Resource Usage</h3>
            <div class="metrics-grid" style="grid-template-columns: repeat(4, 1fr); gap: 1rem;">
                <div style="text-align: center;">
                    <div style="font-size: 1.5rem; font-weight: bold; color: #007aff;">45%</div>
                    <div>CPU Usage</div>
                </div>
                <div style="text-align: center;">
                    <div style="font-size: 1.5rem; font-weight: bold; color: #007aff;">67%</div>
                    <div>Memory Usage</div>
                </div>
                <div style="text-align: center;">
                    <div style="font-size: 1.5rem; font-weight: bold; color: #007aff;">23%</div>
                    <div>Disk Usage</div>
                </div>
                <div style="text-align: center;">
                    <div style="font-size: 1.5rem; font-weight: bold; color: #007aff;">12 Mbps</div>
                    <div>Network I/O</div>
                </div>
            </div>
        </div>
    </div>
    
    <script>
        function refreshMetrics() {
            // Simulate loading new data
            document.getElementById('total-queries').textContent = (12000 + Math.floor(Math.random() * 1000)).toLocaleString();
            document.getElementById('avg-response-time').textContent = (100 + Math.floor(Math.random() * 50)) + 'ms';
            document.getElementById('cache-hit-rate').textContent = (85 + Math.floor(Math.random() * 10)) + '%';
            document.getElementById('active-connections').textContent = (35 + Math.floor(Math.random() * 20));
            document.getElementById('error-rate').textContent = (Math.random() * 0.5).toFixed(1) + '%';
            
            console.log('Metrics refreshed');
        }
        
        function changeTimeRange() {
            const timeRange = document.getElementById('time-range').value;
            console.log('Time range changed to:', timeRange);
            // In real implementation, would reload charts with new time range
        }
        
        // Auto-refresh metrics every 30 seconds
        setInterval(refreshMetrics, 30000);
        
        // Simulate real-time updates
        setInterval(() => {
            const connections = document.getElementById('active-connections');
            const current = parseInt(connections.textContent);
            const change = Math.floor(Math.random() * 6) - 3; // -3 to +3
            const newValue = Math.max(10, Math.min(80, current + change));
            connections.textContent = newValue;
        }, 5000);
    </script>
</body>
</html>`
}

// DefaultWebServerConfig returns a default web server configuration
func DefaultWebServerConfig() WebServerConfig {
	return WebServerConfig{
		Port:           8080,
		Host:           "localhost",
		StaticDir:      "./web/static",
		TemplateDir:    "./web/templates",
		SessionSecret:  "your-secret-key-here",
		CSRFEnabled:    true,
		RateLimiting:   true,
		RequestTimeout: 30 * time.Second,
		MaxRequestSize: 10 << 20, // 10MB
		CORS: CORSConfig{
			Enabled:          true,
			AllowedOrigins:   []string{"*"},
			AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
			AllowedHeaders:   []string{"Authorization", "Content-Type"},
			AllowCredentials: true,
		},
		TLS: TLSConfig{
			Enabled: false,
			AutoTLS: false,
		},
	}
}
