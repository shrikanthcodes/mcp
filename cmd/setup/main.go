package main

import (
	"fmt"
	"os"

	"github.com/mcpdb/mcpdb/internal/wizard"
	"github.com/spf13/cobra"
)

var (
	quickMode bool
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "mcpdb-setup",
		Short: "MCPDB Database Configuration Tool",
		Long: `A simple wizard to configure your database connections for MCPDB.
This tool helps you set up database connections with minimal configuration.`,
		Run: runSetup,
	}

	rootCmd.Flags().BoolVarP(&quickMode, "quick", "q", false, "Run quick setup for common scenarios")

	if err := rootCmd.Execute(); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

func runSetup(cmd *cobra.Command, args []string) {
	fmt.Println("🔗 MCPDB Database Setup")
	fmt.Println("======================")
	fmt.Println()

	var result *wizard.ConfigurationResult
	var err error

	if quickMode {
		fmt.Println("Running quick setup...")
		result, err = wizard.QuickSetup()
	} else {
		// Check for existing databases
		existing := wizard.DetectExistingDatabases()
		if len(existing) > 0 {
			fmt.Printf("Found %d existing SQLite database(s):\n", len(existing))
			for i, config := range existing {
				fmt.Printf("  %d. %s (%s)\n", i+1, config.Name, config.Path)
			}
			fmt.Println()

			if askYesNo("Would you like to use one of these existing databases? (y/n): ") {
				// Implementation for using existing database would go here
				fmt.Println("Using existing database functionality not yet implemented.")
				fmt.Println("Proceeding with new database setup...")
			}
		}

		wizard := wizard.NewConfigurationWizard()
		result, err = wizard.RunInteractiveSetup()
	}

	if err != nil {
		fmt.Printf("❌ Setup failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println()
	fmt.Println("✅ Configuration complete!")
	fmt.Println()
	fmt.Printf("📝 Configuration saved to: %s\n", result.ConfigPath)
	fmt.Printf("🗄️  Database name: %s\n", result.Provider.Name)
	fmt.Printf("🏷️  Provider type: %s\n", result.Provider.Provider)
	fmt.Printf("💾 Database type: %s\n", result.Provider.DatabaseType)

	// Test connection
	fmt.Println()
	fmt.Print("🔍 Testing connection... ")

	if err := wizard.TestConnection(result.Provider); err != nil {
		fmt.Printf("❌ Failed: %v\n", err)
		fmt.Println()
		fmt.Println("💡 Your configuration has been saved, but the connection test failed.")
		fmt.Println("   You may need to:")
		fmt.Println("   - Check your credentials")
		fmt.Println("   - Ensure the database server is running")
		fmt.Println("   - Verify network connectivity")
		fmt.Println("   - Update the configuration file manually")
		fmt.Println()
		fmt.Printf("   Configuration file: %s\n", result.ConfigPath)
	} else {
		fmt.Println("✅ Success!")
		fmt.Println()
		fmt.Println("🚀 Your database is ready to use with MCPDB!")
		fmt.Println()
		fmt.Println("Next steps:")
		fmt.Println("  1. Start the MCPDB server: ./mcpdb-server")
		fmt.Println("  2. Or use the CLI tool: ./mcpdb-tool")
		fmt.Println("  3. Try a natural language query: 'Show me all tables'")
	}
}

// Helper function for yes/no questions
func askYesNo(prompt string) bool {
	fmt.Print(prompt)
	var response string
	fmt.Scanln(&response)

	switch response {
	case "y", "Y", "yes", "Yes", "YES":
		return true
	default:
		return false
	}
}
