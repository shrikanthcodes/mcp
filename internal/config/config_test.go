package config

import (
	"os"
	"testing"
)

func TestLoadConfigWithSecretManager(t *testing.T) {
	// Set a test environment variable
	testKey := "test-api-key-from-env"
	os.Setenv("GEMINI_API_KEY", testKey)
	defer os.Unsetenv("GEMINI_API_KEY")

	// Load config from the actual config file
	config, err := LoadConfig("../../config.yaml")
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify that the API key was loaded from environment variable
	if config.Gemini.APIKey != testKey {
		t.Errorf("Expected API key %s, got %s", testKey, config.Gemini.APIKey)
	}
}

func TestLoadConfigWithoutSecretManager(t *testing.T) {
	// Clear any existing environment variable
	os.Unsetenv("GEMINI_API_KEY")

	// Load config from the actual config file
	config, err := LoadConfig("../../config.yaml")
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Should have empty API key since no secret manager and no env var
	if config.Gemini.APIKey != "" {
		t.Errorf("Expected empty API key, got %s", config.Gemini.APIKey)
	}
}
