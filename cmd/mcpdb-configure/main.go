package main

import (
	"fmt"
	"os"

	"github.com/mcpdb/mcpdb/internal/wizard"
	"github.com/spf13/cobra"
)

var (
	quickMode  bool
	smartMode  bool
	autoDetect bool
	outputPath string
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "mcpdb-configure",
		Short: "MCPDB Dynamic Configuration Wizard",
		Long: `An intelligent configuration wizard for MCPDB that automatically detects 
your database environment and guides you through setup with minimal input required.`,
		Run: runConfigure,
	}

	// Flags
	rootCmd.Flags().BoolVarP(&quickMode, "quick", "q", false, "Quick setup with minimal questions")
	rootCmd.Flags().BoolVarP(&smartMode, "smart", "s", false, "Smart setup with automatic detection")
	rootCmd.Flags().BoolVarP(&autoDetect, "detect", "d", false, "Auto-detect only (show what was found)")
	rootCmd.Flags().StringVarP(&outputPath, "output", "o", "", "Output configuration file path")

	// Subcommands
	rootCmd.AddCommand(createDetectCommand())
	rootCmd.AddCommand(createTemplatesCommand())
	rootCmd.AddCommand(createValidateCommand())

	if err := rootCmd.Execute(); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

func runConfigure(cmd *cobra.Command, args []string) {
	fmt.Println("🚀 MCPDB Dynamic Configuration Wizard")
	fmt.Println("=====================================")
	fmt.Println()

	var result *wizard.ConfigurationResult
	var err error

	switch {
	case autoDetect:
		// Just run detection and show results
		runDetectionOnly()
		return

	case smartMode:
		// Smart setup with auto-detection
		fmt.Println("🧠 Running smart setup with automatic detection...")
		detector := wizard.NewAutoDetector()
		result, err = detector.SmartSetup()

	case quickMode:
		// Quick setup with minimal questions
		fmt.Println("⚡ Running quick setup...")
		result, err = wizard.QuickSetup()

	default:
		// Full interactive setup
		fmt.Println("🔧 Running full interactive setup...")
		wizard := wizard.NewConfigurationWizard()
		result, err = wizard.RunInteractiveSetup()
	}

	if err != nil {
		fmt.Printf("❌ Configuration failed: %v\n", err)
		os.Exit(1)
	}

	// Display results
	displayResults(result)

	// Test connection
	testConnection(result)

	// Show next steps
	showNextSteps(result)
}

func runDetectionOnly() {
	fmt.Println("🔍 Scanning environment for database configurations...")
	fmt.Println()

	detector := wizard.NewAutoDetector()
	detection, err := detector.ScanEnvironment()
	if err != nil {
		fmt.Printf("❌ Detection failed: %v\n", err)
		os.Exit(1)
	}

	// Display detection results
	fmt.Printf("📊 Detection Results (%.0f%% confidence)\n", detection.Confidence*100)
	fmt.Println("==========================================")
	fmt.Println()

	if len(detection.DatabasesFound) == 0 {
		fmt.Println("❌ No databases detected in your environment")
		fmt.Println()
		fmt.Println("💡 Suggestions:")
		for _, suggestion := range detection.Suggestions {
			fmt.Printf("   • %s\n", suggestion)
		}
		return
	}

	fmt.Printf("✅ Found %d database(s):\n\n", len(detection.DatabasesFound))

	for i, db := range detection.DatabasesFound {
		fmt.Printf("%d. %s\n", i+1, db.Name)
		fmt.Printf("   Type: %s\n", db.Type)
		fmt.Printf("   Provider: %s\n", db.Provider)
		fmt.Printf("   Confidence: %.0f%%\n", db.Confidence*100)
		fmt.Printf("   Detection Method: %s\n", db.DetectionMethod)
		
		if db.Path != "" {
			fmt.Printf("   Path: %s\n", db.Path)
		}
		if db.Host != "" {
			fmt.Printf("   Host: %s:%d\n", db.Host, db.Port)
		}
		
		if len(db.Suggestions) > 0 {
			fmt.Println("   Suggestions:")
			for _, suggestion := range db.Suggestions {
				fmt.Printf("   • %s\n", suggestion)
			}
		}
		fmt.Println()
	}

	fmt.Println("💡 Overall Suggestions:")
	for _, suggestion := range detection.Suggestions {
		fmt.Printf("   • %s\n", suggestion)
	}

	fmt.Println()
	fmt.Println("To configure one of these databases, run:")
	fmt.Println("   mcpdb-configure --smart")
}

func displayResults(result *wizard.ConfigurationResult) {
	fmt.Println()
	fmt.Println("✅ Configuration Complete!")
	fmt.Println("==========================")
	fmt.Println()
	
	fmt.Printf("📝 Configuration file: %s\n", result.ConfigPath)
	fmt.Printf("🗄️  Database name: %s\n", result.Provider.Name)
	fmt.Printf("🏷️  Provider: %s\n", result.Provider.Provider)
	fmt.Printf("💾 Database type: %s\n", result.Provider.DatabaseType)
	
	if result.Provider.Host != "" {
		fmt.Printf("🌐 Host: %s:%d\n", result.Provider.Host, result.Provider.Port)
	}
	
	if result.Provider.Path != "" {
		fmt.Printf("📂 Path: %s\n", result.Provider.Path)
	}
	
	if len(result.Provider.EnabledFeatures) > 0 {
		fmt.Println("✨ Features enabled:")
		for _, feature := range result.Provider.EnabledFeatures {
			fmt.Printf("   • %s\n", feature)
		}
	}
}

func testConnection(result *wizard.ConfigurationResult) {
	fmt.Println()
	fmt.Print("🔍 Testing database connection... ")

	if err := wizard.TestConnection(result.Provider); err != nil {
		fmt.Printf("❌ Failed\n")
		fmt.Printf("   Error: %v\n", err)
		fmt.Println()
		fmt.Println("💡 Your configuration has been saved, but the connection test failed.")
		fmt.Println("   This might be due to:")
		fmt.Println("   • Incorrect credentials")
		fmt.Println("   • Database server not running")
		fmt.Println("   • Network connectivity issues")
		fmt.Println("   • Firewall restrictions")
		fmt.Println()
		fmt.Println("   You can update the configuration manually later.")
	} else {
		fmt.Printf("✅ Success!\n")
	}
}

func showNextSteps(result *wizard.ConfigurationResult) {
	fmt.Println()
	fmt.Println("🚀 Next Steps")
	fmt.Println("=============")
	fmt.Println()

	fmt.Println("1. Start the MCPDB server:")
	fmt.Printf("   cd %s && ./mcpdb-server\n", result.ConfigPath[:len(result.ConfigPath)-len("mcpdb.yaml")])
	fmt.Println()

	fmt.Println("2. Or use the CLI tool:")
	fmt.Println("   ./mcpdb-tool --help")
	fmt.Println()

	fmt.Println("3. Try some natural language queries:")
	fmt.Println("   • 'Show me all tables'")
	fmt.Println("   • 'What are the column names in the users table?'")
	fmt.Println("   • 'Find the top 10 customers by order count'")
	fmt.Println()

	fmt.Println("4. View your configuration:")
	fmt.Printf("   cat %s\n", result.ConfigPath)
	fmt.Println()

	fmt.Println("📚 For more help:")
	fmt.Println("   • Documentation: https://docs.mcpdb.dev")
	fmt.Println("   • Examples: ./examples/")
	fmt.Println("   • Support: https://github.com/mcpdb/mcpdb/internal/issues")
}

// Subcommands

func createDetectCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "detect",
		Short: "Detect databases in your environment",
		Long:  "Scan your environment for existing database configurations without setting up MCPDB",
		Run: func(cmd *cobra.Command, args []string) {
			runDetectionOnly()
		},
	}
}

func createTemplatesCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "templates",
		Short: "List available configuration templates",
		Long:  "Show available configuration templates for different database providers",
		Run: func(cmd *cobra.Command, args []string) {
			templates := wizard.NewConfigurationTemplates()
			available := templates.ListAvailableTemplates()

			fmt.Println("📋 Available Configuration Templates")
			fmt.Println("===================================")
			fmt.Println()

			for name, description := range available {
				fmt.Printf("%-20s %s\n", name, description)
			}

			fmt.Println()
			fmt.Println("To use a template:")
			fmt.Println("   mcpdb-configure --quick")
		},
	}
}

func createValidateCommand() *cobra.Command {
	var configFile string

	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate an existing configuration file",
		Long:  "Check if a configuration file is valid and test database connections",
		Run: func(cmd *cobra.Command, args []string) {
			if configFile == "" {
				fmt.Println("❌ Please specify a configuration file with --config")
				os.Exit(1)
			}

			fmt.Printf("🔍 Validating configuration file: %s\n", configFile)
			// Implementation would go here
			fmt.Println("✅ Configuration validation not yet implemented")
		},
	}

	cmd.Flags().StringVarP(&configFile, "config", "c", "", "Configuration file to validate")
	cmd.MarkFlagRequired("config")

	return cmd
}