package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mcpdb/mcpdb/internal/config"
	"github.com/mcpdb/mcpdb/internal/contracts"
	"github.com/mcpdb/mcpdb/internal/engine"
	"github.com/mcpdb/mcpdb/internal/llm"
	"github.com/mcpdb/mcpdb/internal/pipeline"
	"github.com/mcpdb/mcpdb/internal/security"
)

var (
	// Global flags
	configFile string
	verbose    bool
	provider   string
	
	// Environment variables
	mcpdbModel   string
	mcpdbMaxRows int
	mcpdbPageSize int
	
	// Services (initialized once)
	globalPipeline *pipeline.ExecutionPipeline
)

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "mcpdb",
	Short: "MCPDB - Natural Language SQL Query Tool",
	Long: `MCPDB allows you to query databases using natural language.
It converts your questions into safe SQL queries and executes them
against Postgres, MySQL, SQLite, and other supported databases.`,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		initializeServices()
	},
}

func main() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVar(&configFile, "config", "", "config file (default is $HOME/.mcpdb.yaml)")
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "verbose output")
	rootCmd.PersistentFlags().StringVar(&provider, "provider", "postgres", "database provider (postgres, mysql, sqlite)")

	// Environment variable defaults
	mcpdbModel = getEnv("MCPDB_MODEL", "gemini-1.5-pro")
	mcpdbMaxRows = getEnvInt("MCPDB_MAX_ROWS", 5000)
	mcpdbPageSize = getEnvInt("MCPDB_PAGE_SIZE", 200)

	// Add subcommands
	rootCmd.AddCommand(nlCmd)
	rootCmd.AddCommand(sqlCmd)
	rootCmd.AddCommand(schemaCmd)
	rootCmd.AddCommand(versionCmd)
}

// nlCmd handles natural language queries
var nlCmd = &cobra.Command{
	Use:   "nl [question]",
	Short: "Execute natural language queries",
	Long: `Convert natural language questions into SQL and execute them.
	
Examples:
  mcpdb nl "top products by revenue last 30 days"
  mcpdb nl --provider=mysql "show me all customers from California"
  mcpdb nl --explain "what are the most popular categories"`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		question := args[0]
		
		enableExplain, _ := cmd.Flags().GetBool("explain")
		pageSize, _ := cmd.Flags().GetInt("page-size")
		
		request := pipeline.NLQueryRequest{
			Provider:      provider,
			Question:      question,
			PageSize:      pageSize,
			EnableExplain: enableExplain,
		}
		
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		
		response, err := globalPipeline.ExecuteNaturalLanguageQuery(ctx, request)
		if err != nil {
			return fmt.Errorf("query execution failed: %w", err)
		}
		
		return displayQueryResponse(response, enableExplain)
	},
}

// sqlCmd handles direct SQL queries
var sqlCmd = &cobra.Command{
	Use:   "sql [sql-query]",
	Short: "Execute SQL queries directly",
	Long: `Execute SQL queries directly with safety checks.
	
Examples:
  mcpdb sql --provider=postgres "SELECT * FROM orders LIMIT 10"
  mcpdb sql --explain "SELECT COUNT(*) FROM customers"`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		sqlQuery := args[0]
		
		enableExplain, _ := cmd.Flags().GetBool("explain")
		pageSize, _ := cmd.Flags().GetInt("page-size")
		
		request := pipeline.DirectSQLRequest{
			Provider:      provider,
			SQL:           sqlQuery,
			PageSize:      pageSize,
			EnableExplain: enableExplain,
		}
		
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		
		response, err := globalPipeline.ExecuteDirectSQL(ctx, request)
		if err != nil {
			return fmt.Errorf("query execution failed: %w", err)
		}
		
		return displayQueryResponse(response, enableExplain)
	},
}

// schemaCmd handles schema operations
var schemaCmd = &cobra.Command{
	Use:   "schema",
	Short: "Show database schema information",
	Long: `Display database schema information including tables, columns, and relationships.
	
Examples:
  mcpdb schema --provider=mysql
  mcpdb schema --refresh --provider=postgres`,
	RunE: func(cmd *cobra.Command, args []string) error {
		refresh, _ := cmd.Flags().GetBool("refresh")
		format, _ := cmd.Flags().GetString("format")
		
		// Get snapshotter from pipeline
		snapshotter := getSchemaSnapshotter()
		if snapshotter == nil {
			return fmt.Errorf("schema snapshotter not initialized")
		}
		
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		
		var schemaSnap contracts.SchemaSnap
		var err error
		
		if refresh {
			schemaSnap, err = snapshotter.RefreshSchema(ctx, provider)
		} else {
			schemaSnap, err = snapshotter.GetSchema(ctx, provider)
		}
		
		if err != nil {
			return fmt.Errorf("failed to get schema: %w", err)
		}
		
		if format == "json" {
			schemaJSON, err := snapshotter.GenerateSchemaJSON(ctx, provider)
			if err != nil {
				return err
			}
			fmt.Println(schemaJSON)
		} else {
			fmt.Println(formatSchemaForDisplay(schemaSnap))
		}
		
		return nil
	},
}

// versionCmd shows version information
var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show version information",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("MCPDB v1.0.0-alpha")
		fmt.Println("Natural Language SQL Query Tool")
	},
}

func init() {
	// nl command flags
	nlCmd.Flags().Bool("explain", false, "show query execution plan")
	nlCmd.Flags().Int("page-size", mcpdbPageSize, "number of rows per page")
	
	// sql command flags  
	sqlCmd.Flags().Bool("explain", false, "show query execution plan")
	sqlCmd.Flags().Int("page-size", mcpdbPageSize, "number of rows per page")
	
	// schema command flags
	schemaCmd.Flags().Bool("refresh", false, "refresh schema cache")
	schemaCmd.Flags().String("format", "table", "output format (table, json)")
}

// Helper functions

func initializeServices() {
	if globalPipeline != nil {
		return // Already initialized
	}
	
	// Load configuration from file if available, otherwise use defaults
	var cfg *config.Config
	var err error
	
	if configFile != "" {
		cfg, err = config.LoadConfig(configFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to load specified config file: %v\n", err)
			os.Exit(1)
		}
	} else {
		// Try default locations
		if _, err := os.Stat("config.yaml"); err == nil {
			cfg, err = config.LoadConfig("config.yaml")
		} else if homeDir, err := os.UserHomeDir(); err == nil {
			if _, err := os.Stat(homeDir + "/.mcpdb.yaml"); err == nil {
				cfg, err = config.LoadConfig(homeDir + "/.mcpdb.yaml")
			}
		}
		
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: Failed to load configuration: %v, using defaults\n", err)
		}
	}
	
	// Initialize OpenAI configuration
	var openaiConfig llm.OpenAIConfig
	if cfg != nil {
		openaiConfig = cfg.OpenAI
	} else {
		openaiConfig = llm.DefaultOpenAIConfig()
	}
	
	if openaiConfig.Model == "" {
		openaiConfig.Model = "gpt-4o-mini"
	}
	
	// Override with environment variables if set
	if envKey := getEnv("OPENAI_API_KEY", ""); envKey != "" {
		openaiConfig.APIKey = envKey
	}
	if mcpdbModel != "gemini-1.5-pro" && mcpdbModel != "gpt-4o-mini" {
		openaiConfig.Model = mcpdbModel
	}
	
	// Initialize Gemini configuration
	var geminiConfig llm.NLSQLConfig
	if cfg != nil {
		geminiConfig = llm.NLSQLConfig{
			APIKey:      cfg.Gemini.APIKey,
			Model:       cfg.Gemini.Model,
			Temperature: 0.1,
			TopK:        40,
			Timeout:     cfg.Gemini.Timeout,
		}
	} else {
		geminiConfig = llm.DefaultNLSQLConfig()
	}
	
	// Override with environment variables if set
	if envKey := getEnv("GEMINI_API_KEY", ""); envKey != "" {
		geminiConfig.APIKey = envKey
	}
	if envModel := getEnv("GEMINI_MODEL", ""); envModel != "" {
		geminiConfig.Model = envModel
	}
	
	// Initialize fallback service (OpenAI -> Gemini)
	nlsqlService, err := llm.NewFallbackNLSQLService(openaiConfig, geminiConfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize LLM services: %v\n", err)
		os.Exit(1)
	}
	
	// Log which services are active
	activeServices := nlsqlService.GetActiveServices()
	fmt.Fprintf(os.Stderr, "Initialized LLM services - OpenAI: %v, Gemini: %v\n", 
		activeServices["openai"], activeServices["gemini"])
	
	// Initialize risk gate
	riskGate := security.NewDefaultRiskGate()
	
	// Initialize schema snapshotter
	snapshotter := engine.NewSchemaSnapshotter(10*time.Minute, mcpdbMaxRows)
	
	// Initialize pipeline
	pipelineConfig := pipeline.DefaultPipelineConfig()
	pipelineConfig.MaxRows = mcpdbMaxRows
	pipelineConfig.PageSize = mcpdbPageSize
	
	globalPipeline = pipeline.NewExecutionPipeline(
		nlsqlService,
		riskGate,
		snapshotter,
		pipelineConfig,
	)
	
	// Register database engines based on configuration
	// For testing, register SQLite engine for chinook database
	sqliteEngine, err := engine.NewQueryEngine("benchmarks/db/chinook.db", "sqlite", mcpdbMaxRows)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize SQLite engine: %v\n", err)
	} else {
		globalPipeline.RegisterQueryEngine("sqlite", sqliteEngine)
	}
	
	// TODO: Register other engines from config file
}

func displayQueryResponse(response *contracts.QueryResponse, showExplain bool) error {
	if response.Blocked {
		fmt.Printf("❌ Query blocked: %s\n", response.BlockedReason)
		if len(response.Followups) > 0 {
			fmt.Println("\nSuggestions:")
			for _, followup := range response.Followups {
				fmt.Printf("  • %s\n", followup)
			}
		}
		return nil
	}
	
	// Show SQL query
	fmt.Printf("SQL:\n%s\n\n", response.SQL)
	
	// Show warnings if any
	if len(response.Warnings) > 0 {
		fmt.Printf("⚠️  Warnings: %s\n", response.Warnings)
	}
	
	// Show results
	if len(response.Rows.Items) > 0 {
		fmt.Printf("Results (%d rows):\n", response.Rows.Count)
		displayResultsAsTable(response.Rows.Items)
		
		if response.Rows.HasMore {
			fmt.Println("\n... (more results available)")
		}
	} else {
		fmt.Println("No results returned.")
	}
	
	// Show execution plan if requested
	if showExplain && response.Explain != "" {
		fmt.Printf("\nExecution Plan:\n%s\n", response.Explain)
	}
	
	// Show followup suggestions
	if len(response.Followups) > 0 {
		fmt.Println("\nFollow-up suggestions:")
		for _, followup := range response.Followups {
			fmt.Printf("  • %s\n", followup)
		}
	}
	
	// Show execution time
	fmt.Printf("\nExecuted in %dms (ID: %s)\n", response.ExecutionTime, response.MetricsID)
	
	return nil
}

func displayResultsAsTable(rows []map[string]interface{}) {
	if len(rows) == 0 {
		return
	}
	
	// Get columns from first row
	var columns []string
	for col := range rows[0] {
		columns = append(columns, col)
	}
	
	// Print header
	for i, col := range columns {
		if i > 0 {
			fmt.Print(" | ")
		}
		fmt.Printf("%-15s", col)
	}
	fmt.Println()
	
	// Print separator
	for i := range columns {
		if i > 0 {
			fmt.Print("-+-")
		}
		fmt.Print("---------------")
	}
	fmt.Println()
	
	// Print rows
	for _, row := range rows {
		for i, col := range columns {
			if i > 0 {
				fmt.Print(" | ")
			}
			val := row[col]
			if val == nil {
				val = "<nil>"
			}
			fmt.Printf("%-15v", val)
		}
		fmt.Println()
	}
}

func formatSchemaForDisplay(schema contracts.SchemaSnap) string {
	var result strings.Builder
	
	result.WriteString(fmt.Sprintf("Database: %s (%s)\n", schema.DB, schema.Dialect))
	result.WriteString(fmt.Sprintf("Max Rows: %d\n\n", schema.Limits.MaxRows))
	
	result.WriteString("Tables:\n")
	result.WriteString("========\n\n")
	
	for _, table := range schema.Tables {
		result.WriteString(fmt.Sprintf("Table: %s\n", table.Name))
		result.WriteString("Columns:\n")
		
		for _, col := range table.Columns {
			marker := ""
			if col.PK {
				marker = " (PK)"
			}
			result.WriteString(fmt.Sprintf("  - %s %s%s\n", col.Name, col.Type, marker))
		}
		
		if len(table.FKs) > 0 {
			result.WriteString("Foreign Keys:\n")
			for _, fk := range table.FKs {
				result.WriteString(fmt.Sprintf("  - %s → %s.%s\n", fk.Column, fk.RefTable, fk.RefColumn))
			}
		}
		
		result.WriteString("\n")
	}
	
	return result.String()
}

func getSchemaSnapshotter() *engine.SchemaSnapshotter {
	// This is a placeholder - would extract from pipeline
	return nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}

