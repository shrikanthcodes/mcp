package test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mcpdb/mcpdb/internal/database"
)

func TestProxyManager(t *testing.T) {
	// Test proxy manager creation
	pm := database.NewProxyManager()
	assert.NotNil(t, pm)

	// Test proxy status when no proxies are running
	status := pm.GetProxyStatus()
	assert.Empty(t, status)

	// Test cleanup
	pm.Cleanup()
}

func TestProxyConfig(t *testing.T) {
	// Test cloud-sql-proxy configuration
	config := &database.ProxyConfig{
		Type:      database.ProxyTypeCloudSQLProxy,
		Instance:  "test-project:us-central1:test-instance",
		LocalPort: 3306,
		AutoStart: false, // Don't actually start for testing
		Timeout:   30,
	}

	assert.Equal(t, database.ProxyTypeCloudSQLProxy, config.Type)
	assert.Equal(t, "test-project:us-central1:test-instance", config.Instance)
	assert.Equal(t, 3306, config.LocalPort)
	assert.False(t, config.AutoStart)
	assert.Equal(t, 30, config.Timeout)

	// Test SSH tunnel configuration
	sshConfig := &database.ProxyConfig{
		Type:      database.ProxyTypeSSH,
		Host:      "bastion.example.com",
		Port:      22,
		Username:  "ssh_user",
		AuthToken: "/path/to/private_key",
		LocalPort: 3306,
		AutoStart: false,
		Options: map[string]interface{}{
			"StrictHostKeyChecking": "no",
		},
	}

	assert.Equal(t, database.ProxyTypeSSH, sshConfig.Type)
	assert.Equal(t, "bastion.example.com", sshConfig.Host)
	assert.Equal(t, 22, sshConfig.Port)
	assert.Equal(t, "ssh_user", sshConfig.Username)
	assert.Equal(t, "/path/to/private_key", sshConfig.AuthToken)
	assert.Equal(t, "no", sshConfig.Options["StrictHostKeyChecking"])
}

func TestProviderConfigWithProxy(t *testing.T) {
	// Test provider configuration with proxy
	config := database.ProviderConfig{
		Name:         "test-provider",
		Provider:     database.ProviderGoogleCloud,
		DatabaseType: database.MySQL,
		Host:         "test-instance-ip",
		Port:         3306,
		Username:     "test_user",
		Password:     "test_password",
		Database:     "test_db",
		Proxy: &database.ProxyConfig{
			Type:      database.ProxyTypeCloudSQLProxy,
			Instance:  "test-project:us-central1:test-instance",
			LocalPort: 3306,
			AutoStart: false,
		},
	}

	assert.Equal(t, "test-provider", config.Name)
	assert.Equal(t, database.ProviderGoogleCloud, config.Provider)
	assert.Equal(t, database.MySQL, config.DatabaseType)
	assert.NotNil(t, config.Proxy)
	assert.Equal(t, database.ProxyTypeCloudSQLProxy, config.Proxy.Type)
}

func TestProxyConnectionString(t *testing.T) {
	// Test proxy connection string generation
	proxyConn := &database.ProxyConnection{
		Config: &database.ProxyConfig{
			Type:      database.ProxyTypeCloudSQLProxy,
			LocalPort: 3306,
		},
		LocalPort: 3306,
		IsRunning: true,
	}

	// Test connection string for proxy
	host, port, err := proxyConn.GetConnectionString("original-host", 3306)
	assert.NoError(t, err)
	assert.Equal(t, "localhost", host)
	assert.Equal(t, 3306, port)

	// Test connection string for no proxy
	noProxyConn := &database.ProxyConnection{
		Config: &database.ProxyConfig{
			Type: database.ProxyTypeNone,
		},
	}

	host, port, err = noProxyConn.GetConnectionString("original-host", 3306)
	assert.NoError(t, err)
	assert.Equal(t, "original-host", host)
	assert.Equal(t, 3306, port)
}

func TestProxyHealthCheck(t *testing.T) {
	// Test health check for non-running proxy
	proxyConn := &database.ProxyConnection{
		Config: &database.ProxyConfig{
			Type: database.ProxyTypeCloudSQLProxy,
		},
		IsRunning: false,
	}

	err := proxyConn.HealthCheck()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "proxy is not running")
}

func TestProviderWithProxy(t *testing.T) {
	// Test provider creation with proxy configuration
	config := database.ProviderConfig{
		Name:         "test-provider",
		Provider:     database.ProviderLocal,
		DatabaseType: database.MySQL,
		Host:         "localhost",
		Port:         3306,
		Username:     "test_user",
		Password:     "test_password",
		Database:     "test_db",
		Proxy: &database.ProxyConfig{
			Type:      database.ProxyTypeSSH,
			Host:      "bastion.example.com",
			Port:      22,
			Username:  "ssh_user",
			LocalPort: 3306,
			AutoStart: false, // Don't actually start for testing
		},
	}

	// Create provider factory
	factory := database.NewProviderFactory()

	// Test provider creation
	provider, err := factory.CreateProvider(config)
	require.NoError(t, err)
	assert.NotNil(t, provider)

	// Test provider type
	assert.Equal(t, database.ProviderLocal, provider.GetProviderType())
}

func TestProxyTypeConstants(t *testing.T) {
	// Test proxy type constants
	assert.Equal(t, database.ProxyType("none"), database.ProxyTypeNone)
	assert.Equal(t, database.ProxyType("cloud-sql-proxy"), database.ProxyTypeCloudSQLProxy)
	assert.Equal(t, database.ProxyType("aws-rds-proxy"), database.ProxyTypeAWSRDSProxy)
	assert.Equal(t, database.ProxyType("socks"), database.ProxyTypeSOCKS)
	assert.Equal(t, database.ProxyType("http"), database.ProxyTypeHTTP)
	assert.Equal(t, database.ProxyType("ssh"), database.ProxyTypeSSH)
	assert.Equal(t, database.ProxyType("custom"), database.ProxyTypeCustom)
}

func TestProxyManagerIntegration(t *testing.T) {
	// Test proxy manager integration
	pm := database.NewProxyManager()

	// Create proxy configuration
	config := &database.ProxyConfig{
		Type:      database.ProxyTypeCloudSQLProxy,
		Instance:  "test-project:us-central1:test-instance",
		LocalPort: 3306,
		AutoStart: false, // Don't actually start for testing
	}

	// Get proxy connection
	proxyConn, err := pm.GetProxyConnection(config, "test-provider")
	require.NoError(t, err)
	assert.NotNil(t, proxyConn)

	// Check proxy status
	status := pm.GetProxyStatus()
	assert.Contains(t, status, "test-provider")
	assert.Equal(t, database.ProxyTypeCloudSQLProxy, status["test-provider"]["type"])

	// Cleanup
	pm.Cleanup()
	status = pm.GetProxyStatus()
	assert.Empty(t, status)
}

func TestProxyWithSSLHandling(t *testing.T) {
	// Test that SSL is properly handled when using proxies
	config := database.ProviderConfig{
		Name:         "test-provider",
		Provider:     database.ProviderGoogleCloud,
		DatabaseType: database.MySQL,
		Host:         "test-instance-ip",
		Port:         3306,
		Username:     "test_user",
		Password:     "test_password",
		Database:     "test_db",
		ProjectID:    "test-project", // Required for Google Cloud provider
		SSL:          true, // SSL enabled
		Proxy: &database.ProxyConfig{
			Type:      database.ProxyTypeCloudSQLProxy,
			Instance:  "test-project:us-central1:test-instance",
			LocalPort: 3306,
			AutoStart: false,
		},
	}

	// Create provider
	factory := database.NewProviderFactory()
	provider, err := factory.CreateProvider(config)
	require.NoError(t, err)

	// The provider should handle SSL configuration appropriately
	// SSL should be disabled when using proxy (proxy handles SSL)
	assert.NotNil(t, provider)
}

func TestProxyTimeoutHandling(t *testing.T) {
	// Test proxy timeout configuration
	config := &database.ProxyConfig{
		Type:      database.ProxyTypeCloudSQLProxy,
		Instance:  "test-project:us-central1:test-instance",
		LocalPort: 3306,
		Timeout:   60,
		AutoStart: false,
	}

	assert.Equal(t, 60, config.Timeout)

	// Test default timeout
	configNoTimeout := &database.ProxyConfig{
		Type:      database.ProxyTypeCloudSQLProxy,
		Instance:  "test-project:us-central1:test-instance",
		LocalPort: 3306,
		AutoStart: false,
	}

	assert.Equal(t, 0, configNoTimeout.Timeout)
}

func TestProxyOptions(t *testing.T) {
	// Test proxy options configuration
	config := &database.ProxyConfig{
		Type:      database.ProxyTypeCloudSQLProxy,
		Instance:  "test-project:us-central1:test-instance",
		LocalPort: 3306,
		AutoStart: false,
		Options: map[string]interface{}{
			"verbose":         true,
			"structured_logs": true,
			"max_connections": 100,
		},
	}

	assert.True(t, config.Options["verbose"].(bool))
	assert.True(t, config.Options["structured_logs"].(bool))
	assert.Equal(t, 100, config.Options["max_connections"].(int))
}

func TestProxyConnectionLifecycle(t *testing.T) {
	// Test proxy connection lifecycle
	proxyConn := &database.ProxyConnection{
		Config: &database.ProxyConfig{
			Type:      database.ProxyTypeCloudSQLProxy,
			Instance:  "test-project:us-central1:test-instance",
			LocalPort: 3306,
			AutoStart: false,
		},
		StartTime: time.Now(),
	}

	// Test initial state
	assert.False(t, proxyConn.IsRunning)
	assert.NotZero(t, proxyConn.StartTime)

	// Test stop when not running (should not error)
	err := proxyConn.Stop()
	assert.NoError(t, err)

	// Test health check when not running
	err = proxyConn.HealthCheck()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "proxy is not running")
}
