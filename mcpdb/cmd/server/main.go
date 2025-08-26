package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/mcpdb/mcpdb/config"
	"github.com/mcpdb/mcpdb/database"
	"github.com/mcpdb/mcpdb/llm"
	"github.com/mcpdb/mcpdb/monitoring"
)

func main() {
	// Load configuration
	cfg, err := config.LoadConfig("config.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize monitoring
	logger := monitoring.NewLogger(cfg.Logging)
	metrics := monitoring.NewMetrics(cfg.Metrics)

	// Start metrics server in background
	if metrics != nil {
		go func() {
			if err := metrics.StartMetricsServer(cfg.Metrics); err != nil {
				logger.Error("Failed to start metrics server", "error", err)
			}
		}()
	}

	// Initialize Gemini client
	var geminiClient *llm.GeminiClient
	if cfg.Gemini.APIKey != "" && cfg.Gemini.APIKey != "YOUR_GEMINI_API_KEY" {
		geminiClient, err = llm.NewGeminiClient(cfg.Gemini)
		if err != nil {
			logger.Warn("Failed to initialize Gemini client", "error", err)
			geminiClient = nil
		}
	} else {
		logger.Warn("No valid Gemini API key provided")
	}

	// Initialize database manager
	dbManager, err := database.NewDBManager(cfg.Databases)
	if err != nil {
		logger.Warn("Failed to initialize database manager", "error", err)
		dbManager = nil
	}

	// Create MCP server
	server := &MCPServer{
		config:       cfg,
		logger:       logger,
		metrics:      metrics,
		geminiClient: geminiClient,
		dbManager:    dbManager,
	}

	// Setup middleware
	middleware := monitoring.NewHTTPMiddleware(logger, metrics, cfg.GetServiceName())

	// Setup HTTP routes
	mux := http.NewServeMux()

	// MCP protocol endpoint
	mux.Handle("/", middleware.CombinedMiddleware(http.HandlerFunc(server.handleMCPRequest)))

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "healthy",
			"service": cfg.GetServiceName(),
			"version": cfg.GetServiceVersion(),
		})
	})

	logger.Info("Starting MCP Database Server",
		"service", cfg.GetServiceName(),
		"version", cfg.GetServiceVersion(),
		"port", cfg.Server.Port,
	)

	logger.Info("Available tools: get_database_schema, execute_query_natural_language, generate_ddl, analyze_database")

	// Start HTTP server
	go func() {
		if err := http.ListenAndServe(fmt.Sprintf(":%d", cfg.Server.Port), mux); err != nil {
			logger.Emergency(context.TODO(), "HTTP server failed", err, nil)
		}
	}()

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	<-sigChan
	logger.Info("Shutting down MCP server...")

	// Cleanup
	if dbManager != nil {
		dbManager.Close()
	}
	if geminiClient != nil {
		geminiClient.Close()
	}
}
