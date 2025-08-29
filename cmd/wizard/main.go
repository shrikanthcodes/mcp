package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/mcpdb/mcpdb/internal/wizard"
)

func main() {
	fmt.Println("🔗 MCPDB Database Configuration Wizard")
	fmt.Println("======================================")
	fmt.Println()

	wizard := wizard.NewConfigurationWizard()

	config, err := wizard.RunInteractiveSetup()
	if err != nil {
		fmt.Printf("❌ Error during setup: %v\n", err)
		os.Exit(1)
	}

	fmt.Println()
	fmt.Println("✅ Configuration complete!")
	fmt.Println()
	fmt.Printf("📝 Configuration saved to: %s\n", config.ConfigPath)
	fmt.Printf("🗄️  Database name: %s\n", config.Provider.Name)
	fmt.Printf("🏷️  Provider type: %s\n", config.Provider.Provider)
	fmt.Printf("💾 Database type: %s\n", config.Provider.DatabaseType)

	fmt.Println()
	fmt.Println("🚀 Your database is ready to use with MCPDB!")
}

// Helper function to get user input
func getUserInput(prompt string) string {
	fmt.Print(prompt)
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	return strings.TrimSpace(scanner.Text())
}
