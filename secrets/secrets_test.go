package secrets

import (
	"context"
	"os"
	"testing"
)

func TestSecretManagerFallback(t *testing.T) {
	// Test fallback to environment variable when not in GCP
	ctx := context.Background()

	// Set a test environment variable
	testKey := "test-api-key-12345"
	os.Setenv("GEMINI_API_KEY", testKey)
	defer os.Unsetenv("GEMINI_API_KEY")

	// Create secret manager (should return nil when not in GCP)
	sm, err := NewSecretManager(ctx)
	if err != nil {
		t.Fatalf("Failed to create secret manager: %v", err)
	}

	// Should not be available when not in GCP
	if sm.IsAvailable() {
		t.Error("Secret manager should not be available when not in GCP")
	}

	// Should fallback to environment variable
	apiKey, err := sm.GetGeminiAPIKey()
	if err != nil {
		t.Fatalf("Failed to get API key: %v", err)
	}

	if apiKey != testKey {
		t.Errorf("Expected API key %s, got %s", testKey, apiKey)
	}
}

func TestSecretManagerClose(t *testing.T) {
	ctx := context.Background()
	sm, err := NewSecretManager(ctx)
	if err != nil {
		t.Fatalf("Failed to create secret manager: %v", err)
	}

	// Should not panic when closing nil client
	err = sm.Close()
	if err != nil {
		t.Errorf("Close should not return error for nil client: %v", err)
	}
}
