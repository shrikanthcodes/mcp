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
	"time"

	"github.com/mcpdb/mcpdb/config"
	"github.com/mcpdb/mcpdb/database"
	"github.com/mcpdb/mcpdb/federation"
	"github.com/mcpdb/mcpdb/llm"
	"github.com/mcpdb/mcpdb/monitoring"
	"github.com/mcpdb/mcpdb/rag"
	"github.com/mcpdb/mcpdb/security"
	"github.com/mcpdb/mcpdb/visualization"
	"github.com/mcpdb/mcpdb/web"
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

	// Initialize visualization service
	var visualizationSvc *visualization.VisualizationService
	var chartRenderer *visualization.ChartRenderer
	if geminiClient != nil {
		visualizationSvc = visualization.NewVisualizationService(geminiClient)
		chartRenderer = visualization.NewChartRenderer()
		logger.Info("Visualization service initialized")
	}

	// Initialize federation service
	var federationManager *federation.FederationManager
	if geminiClient != nil {
		federationConfig := &federation.FederationConfig{
			MaxConcurrentQueries: 10,
			QueryTimeout:         30 * time.Second,
			EnableCaching:        true,
			CacheTTL:             5 * time.Minute,
			SchemaSyncInterval:   10 * time.Minute,
		}

		federationManager = federation.NewFederationManager(federationConfig, nil, geminiClient)
		logger.Info("Federation service initialized")
	}

	// Initialize RAG service
	var ragManager *rag.RAGManager
	if geminiClient != nil {
		ragConfig := &rag.RAGConfig{
			EmbeddingModel:      "embedding-001",
			EmbeddingDimensions: 768,
			MaxContextLength:    4000,
			SimilarityThreshold: 0.1,
			MaxRetrievedDocs:    5,
			ConversationTTL:     24 * time.Hour,
			EnableCaching:       true,
			CacheTTL:            1 * time.Hour,
		}

		ragManager = rag.NewRAGManager(ragConfig, geminiClient)
		logger.Info("RAG/Copilot service initialized")
	}

	// Initialize database manager
	dbManager, err := database.NewDBManager(cfg.Databases)
	if err != nil {
		logger.Warn("Failed to initialize database manager", "error", err)
		dbManager = nil
	}

	// Initialize audit logger
	auditLogger := database.NewAuditLogger(90 * 24 * time.Hour) // 90 days retention
	logger.Info("Audit logger initialized")

	// Initialize credential manager
	var credentialMgr *database.CredentialManager
	if auditLogger != nil {
		credentialConfig := database.DefaultCredentialConfig()
		credentialMgr, err = database.NewCredentialManager(auditLogger, credentialConfig)
		if err != nil {
			logger.Warn("Failed to initialize credential manager", "error", err)
			credentialMgr = nil
		} else {
			logger.Info("Credential manager initialized")
		}
	}

	// Initialize security service
	var securityService *security.SecurityService
	if auditLogger != nil {
		securityConfig := &security.SecurityConfig{
			Enabled:                 true,
			EventRetentionPeriod:    90 * 24 * time.Hour,
			AlertRetentionPeriod:    30 * 24 * time.Hour,
			EnableRealTimeAlerts:    true,
			EnableAnomalyDetection:  true,
			AnomalyThreshold:        0.7,
			EnableComplianceReports: true,
			ComplianceFrameworks:    []security.ComplianceFramework{security.ComplianceSOC2},
			EnableIPBlacklisting:    true,
			MaxFailedLoginAttempts:  5,
			LockoutDuration:         15 * time.Minute,
			EnableRateLimiting:      true,
			RateLimitRequests:       100,
			RateLimitWindow:         time.Minute,
		}

		securityService, err = security.NewSecurityService(securityConfig, auditLogger)
		if err != nil {
			logger.Warn("Failed to initialize security service", "error", err)
			securityService = nil
		} else {
			// Initialize with credential manager if available
			if credentialMgr != nil {
				if err := securityService.Initialize(context.Background(), credentialMgr); err != nil {
					logger.Warn("Failed to initialize security service with credential manager", "error", err)
				}
			}
			logger.Info("Security service initialized")
		}
	}

	// Create MCP server
	server := &MCPServer{
		config:            cfg,
		logger:            logger,
		metrics:           metrics,
		geminiClient:      geminiClient,
		dbManager:         dbManager,
		visualizationSvc:  visualizationSvc,
		chartRenderer:     chartRenderer,
		federationManager: federationManager,
		ragManager:        ragManager,
		securityService:   securityService,
	}

	// Initialize dashboard handler
	dashboardHandler := web.NewDashboardHandler(
		cfg,
		dbManager,
		geminiClient,
		visualizationSvc,
		federationManager,
		ragManager,
		securityService,
		logger,
		metrics,
	)

	// Setup middleware
	middleware := monitoring.NewHTTPMiddleware(logger, metrics, cfg.GetServiceName())

	// Setup HTTP routes
	mux := http.NewServeMux()

	// MCP protocol endpoint
	mux.Handle("/", middleware.CombinedMiddleware(http.HandlerFunc(server.handleMCPRequest)))

	// Dashboard routes
	dashboardHandler.SetupRoutes(mux)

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

	logger.Info("Available tools: get_database_schema, execute_query_natural_language, generate_ddl, analyze_database, generate_visualization, execute_federated_query, copilot_chat, get_security_events, get_security_alerts, get_security_metrics, get_compliance_report, update_alert_status")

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
