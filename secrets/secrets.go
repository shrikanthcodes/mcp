package secrets

import (
	"context"
	"fmt"
	"os"
	"strings"

	secretmanager "cloud.google.com/go/secretmanager/apiv1"
	"cloud.google.com/go/secretmanager/apiv1/secretmanagerpb"
)

// SecretManager handles Google Secret Manager operations
type SecretManager struct {
	client *secretmanager.Client
	ctx    context.Context
}

// NewSecretManager creates a new Secret Manager client
func NewSecretManager(ctx context.Context) (*SecretManager, error) {
	// Check if we're running in Google Cloud (GCP)
	if os.Getenv("GOOGLE_CLOUD_PROJECT") == "" && os.Getenv("GCP_PROJECT") == "" {
		// Not running in GCP, return nil to indicate fallback to environment variables
		return nil, nil
	}

	client, err := secretmanager.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create secret manager client: %w", err)
	}

	return &SecretManager{
		client: client,
		ctx:    ctx,
	}, nil
}

// GetSecret retrieves a secret from Google Secret Manager
func (sm *SecretManager) GetSecret(secretName string) (string, error) {
	if sm == nil || sm.client == nil {
		// Fallback to environment variable
		envVar := strings.ToUpper(strings.ReplaceAll(secretName, "/", "_"))
		envVar = strings.ReplaceAll(envVar, "-", "_")
		if value := os.Getenv(envVar); value != "" {
			return value, nil
		}
		return "", fmt.Errorf("secret not found in environment variable: %s", envVar)
	}

	// Access the secret version
	req := &secretmanagerpb.AccessSecretVersionRequest{
		Name: secretName,
	}

	result, err := sm.client.AccessSecretVersion(sm.ctx, req)
	if err != nil {
		return "", fmt.Errorf("failed to access secret version: %w", err)
	}

	return string(result.Payload.Data), nil
}

// GetGeminiAPIKey retrieves the Gemini API key from Secret Manager
func (sm *SecretManager) GetGeminiAPIKey() (string, error) {
	// Try the specific secret path first
	secretPath := "projects/142753903700/secrets/gemini-api-key/versions/latest"

	// If that fails, try a more generic approach
	secretName := "gemini-api-key"

	// Try the full path first
	if value, err := sm.GetSecret(secretPath); err == nil {
		return value, nil
	}

	// Fallback to just the secret name
	return sm.GetSecret(secretName)
}

// GetOpenAIAPIKey retrieves the OpenAI API key from Secret Manager
func (sm *SecretManager) GetOpenAIAPIKey() (string, error) {
	// Try the specific secret path first
	secretPath := "projects/142753903700/secrets/openai-api-key/versions/latest"

	// If that fails, try a more generic approach
	secretName := "openai-api-key"

	// Try the full path first
	if value, err := sm.GetSecret(secretPath); err == nil {
		return value, nil
	}

	// Fallback to just the secret name
	return sm.GetSecret(secretName)
}

// Close closes the Secret Manager client
func (sm *SecretManager) Close() error {
	if sm != nil && sm.client != nil {
		return sm.client.Close()
	}
	return nil
}

// IsAvailable returns true if Secret Manager is available
func (sm *SecretManager) IsAvailable() bool {
	return sm != nil && sm.client != nil
}
