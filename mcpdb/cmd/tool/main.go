package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/mcpdb/mcpdb/config"
	"github.com/mcpdb/mcpdb/mcp"
	"github.com/mcpdb/mcpdb/monitoring"
	"github.com/spf13/cobra"
)

func main() {
	rootCmd := createRootCommand()
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func createRootCommand() *cobra.Command {
	var configPath string
	var databaseName string

	rootCmd := &cobra.Command{
		Use:   "mcpdb-tool",
		Short: "MCP Database Tool - AI-powered database interaction",
		Long:  "A command-line tool for interacting with SQLite databases using AI assistance via the Model Context Protocol.",
	}

	// Global flags
	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "config.yaml", "Configuration file path")
	rootCmd.PersistentFlags().StringVarP(&databaseName, "database", "d", "", "Database name (required for most commands)")

	// Add subcommands
	rootCmd.AddCommand(createSchemaCommand(&configPath, &databaseName))
	rootCmd.AddCommand(createQueryCommand(&configPath, &databaseName))
	rootCmd.AddCommand(createAnalyzeCommand(&configPath, &databaseName))
	rootCmd.AddCommand(createMCPServerCommand(&configPath))
	rootCmd.AddCommand(createGoldenCommand(&configPath, &databaseName))

	return rootCmd
}

func createSchemaCommand(configPath, databaseName *string) *cobra.Command {
	return &cobra.Command{
		Use:   "schema",
		Short: "Display database schema information",
		Long:  "Retrieve and display detailed schema information for the specified database",
		RunE: func(cmd *cobra.Command, args []string) error {
			if *databaseName == "" {
				return fmt.Errorf("database name is required (use -d or --database flag)")
			}

			cfg, err := config.LoadConfig(*configPath)
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			// Create a simple MCP tool instance
			tool := &MCPTool{config: cfg}

			result, err := tool.CallTool(context.Background(), mcp.CallToolRequest{
				Name: "get_database_schema",
				Arguments: map[string]interface{}{
					"databaseName": *databaseName,
				},
			})
			if err != nil {
				return fmt.Errorf("failed to get schema: %w", err)
			}

			if len(result.Content) > 0 {
				fmt.Print(result.Content[0].Text)
			}

			return nil
		},
	}
}

func createQueryCommand(configPath, databaseName *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "query \"natural language query\"",
		Short: "Execute natural language queries against the database",
		Long:  "Use AI to convert natural language queries into SQL and execute them",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if *databaseName == "" {
				return fmt.Errorf("database name is required (use -d or --database flag)")
			}

			cfg, err := config.LoadConfig(*configPath)
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			if cfg.Gemini.APIKey == "" || cfg.Gemini.APIKey == "YOUR_GEMINI_API_KEY" {
				return fmt.Errorf("Gemini API key not configured. Please set gemini.api_key in %s", *configPath)
			}

			tool := &MCPTool{config: cfg}

			result, err := tool.CallTool(context.Background(), mcp.CallToolRequest{
				Name: "execute_query_natural_language",
				Arguments: map[string]interface{}{
					"databaseName": *databaseName,
					"query":        args[0],
				},
			})
			if err != nil {
				return fmt.Errorf("failed to execute query: %w", err)
			}

			if len(result.Content) > 0 {
				fmt.Print(result.Content[0].Text)
			}

			return nil
		},
	}

	return cmd
}

func createAnalyzeCommand(configPath, databaseName *string) *cobra.Command {
	return &cobra.Command{
		Use:   "analyze",
		Short: "Analyze database schema using AI",
		Long:  "Get AI-powered analysis and insights about the database schema",
		RunE: func(cmd *cobra.Command, args []string) error {
			if *databaseName == "" {
				return fmt.Errorf("database name is required (use -d or --database flag)")
			}

			cfg, err := config.LoadConfig(*configPath)
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			if cfg.Gemini.APIKey == "" || cfg.Gemini.APIKey == "YOUR_GEMINI_API_KEY" {
				return fmt.Errorf("Gemini API key not configured. Please set gemini.api_key in %s", *configPath)
			}

			tool := &MCPTool{config: cfg}

			result, err := tool.CallTool(context.Background(), mcp.CallToolRequest{
				Name: "analyze_database",
				Arguments: map[string]interface{}{
					"databaseName": *databaseName,
				},
			})
			if err != nil {
				return fmt.Errorf("failed to analyze database: %w", err)
			}

			fmt.Printf("Database Analysis\n")
			fmt.Printf("%s\n\n", strings.Repeat("=", 50))

			if len(result.Content) > 0 {
				fmt.Print(result.Content[0].Text)
			}

			return nil
		},
	}
}

func createMCPServerCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp-server",
		Short: "Run as MCP server (Model Context Protocol)",
		Long:  "Start the tool in MCP server mode to interact via standard input/output using the Model Context Protocol",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadConfig(*configPath)
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			// Initialize monitoring
			logger := monitoring.NewLogger(cfg.Logging)

			// Create MCP tool instance
			tool := &MCPTool{
				config: cfg,
				logger: logger,
			}

			// Start MCP server
			transport := mcp.NewMCPTransport(os.Stdin, os.Stdout)

			logger.Info("Starting MCP Database Tool Server...")

			// Main MCP server loop
			for {
				req, err := transport.ReadMessage()
				if err != nil {
					if err.Error() != "EOF" {
						logger.Error("Error reading message", "error", err)
					}
					break
				}

				var resp mcp.MCPResponse
				resp.JSONRPC = "2.0"
				resp.ID = req.ID

				switch req.Method {
				case mcp.MethodInitialize:
					initResult, err := tool.Initialize(context.Background(), mcp.InitializeRequest{})
					if err != nil {
						resp.Error = mcp.NewMCPError(mcp.ErrorCodeInternalError, err.Error(), nil)
					} else {
						resp.Result = initResult
					}

				case mcp.MethodListTools:
					toolsResult, err := tool.ListTools(context.Background())
					if err != nil {
						resp.Error = mcp.NewMCPError(mcp.ErrorCodeInternalError, err.Error(), nil)
					} else {
						resp.Result = toolsResult
					}

				case mcp.MethodCallTool:
					var callReq mcp.CallToolRequest
					if params, ok := req.Params.(map[string]interface{}); ok {
						if name, ok := params["name"].(string); ok {
							callReq.Name = name
						}
						if args, ok := params["arguments"].(map[string]interface{}); ok {
							callReq.Arguments = args
						}
					}

					result, err := tool.CallTool(context.Background(), callReq)
					if err != nil {
						resp.Error = mcp.NewMCPError(mcp.ErrorCodeInternalError, err.Error(), nil)
					} else {
						resp.Result = result
					}

				default:
					resp.Error = mcp.NewMCPError(mcp.ErrorCodeMethodNotFound, "Method not found", nil)
				}

				if err := transport.WriteMessage(&resp); err != nil {
					logger.Error("Error writing message", "error", err)
					break
				}
			}

			return nil
		},
	}
}
