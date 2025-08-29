package database

import (
	"context"
	"fmt"
	"time"
)

// ProxyHealthChecker provides health checking for proxy connections
type ProxyHealthChecker struct{}

// NewProxyHealthChecker creates a new proxy health checker
func NewProxyHealthChecker() *ProxyHealthChecker {
	return &ProxyHealthChecker{}
}

// CheckProxyHealth checks the health of proxy connections for providers
func (phc *ProxyHealthChecker) CheckProxyHealth(ctx context.Context, provider DatabaseProvider) (*ProxyHealthReport, error) {
	report := &ProxyHealthReport{
		Provider:  string(provider.GetProviderType()),
		Timestamp: time.Now(),
		Status:    "no_proxy",
	}

	// Check if provider has proxy configuration
	hasProxy, proxyMgr, proxyConn := phc.getProxyInfo(provider)
	if !hasProxy {
		return report, nil
	}

	report.Status = "proxy_configured"
	report.HasProxy = true

	// Check proxy manager status
	if proxyMgr != nil {
		status := proxyMgr.GetProxyStatus()
		report.ProxyManagerStatus = status
		report.ProxyCount = len(status)
	}

	// Check specific proxy connection health
	if proxyConn != nil {
		start := time.Now()
		err := proxyConn.HealthCheck()
		responseTime := time.Since(start)

		report.ProxyResponseTime = responseTime
		
		if err != nil {
			report.Status = "proxy_unhealthy"
			report.Error = err.Error()
			return report, err
		}

		report.Status = "proxy_healthy"
		report.ProxyDetails = map[string]interface{}{
			"local_port":  proxyConn.LocalPort,
			"is_running":  proxyConn.IsRunning,
			"start_time":  proxyConn.StartTime,
			"last_health": proxyConn.LastHealth,
		}
	}

	return report, nil
}

// getProxyInfo attempts to extract proxy information from providers
func (phc *ProxyHealthChecker) getProxyInfo(provider DatabaseProvider) (bool, *ProxyManager, *ProxyConnection) {
	// Type assertions to access proxy information from different provider types
	switch p := provider.(type) {
	case *GoogleCloudProvider:
		if p.proxyMgr != nil || p.proxyConn != nil {
			return true, p.proxyMgr, p.proxyConn
		}
	case *AWSRDSProvider:
		if p.proxyMgr != nil || p.proxyConn != nil {
			return true, p.proxyMgr, p.proxyConn
		}
	case *SupabaseProvider:
		if p.proxyMgr != nil || p.proxyConn != nil {
			return true, p.proxyMgr, p.proxyConn
		}
	}

	return false, nil, nil
}

// ProxyHealthReport contains the results of a proxy health check
type ProxyHealthReport struct {
	Provider             string                            `json:"provider"`
	Timestamp            time.Time                         `json:"timestamp"`
	HasProxy             bool                              `json:"has_proxy"`
	Status               string                            `json:"status"` // no_proxy, proxy_configured, proxy_healthy, proxy_unhealthy
	Error                string                            `json:"error,omitempty"`
	ProxyCount           int                               `json:"proxy_count"`
	ProxyResponseTime    time.Duration                     `json:"proxy_response_time"`
	ProxyManagerStatus   map[string]map[string]interface{} `json:"proxy_manager_status,omitempty"`
	ProxyDetails         map[string]interface{}            `json:"proxy_details,omitempty"`
}

// ValidateProxyConfiguration validates proxy configuration for a provider
func ValidateProxyConfiguration(config ProviderConfig) error {
	if config.Proxy == nil {
		return nil // No proxy configuration is valid
	}

	proxy := config.Proxy

	// Validate proxy type
	if proxy.Type == ProxyTypeNone {
		return nil // No proxy is valid
	}

	// Basic validation for all proxy types
	switch proxy.Type {
	case ProxyTypeCloudSQLProxy:
		return validateCloudSQLProxyConfig(proxy)
	case ProxyTypeAWSRDSProxy:
		return validateAWSRDSProxyConfig(proxy)
	case ProxyTypeSSH:
		return validateSSHProxyConfig(proxy)
	case ProxyTypeSOCKS:
		return validateSOCKSProxyConfig(proxy)
	case ProxyTypeHTTP:
		return validateHTTPProxyConfig(proxy)
	case ProxyTypeCustom:
		return validateCustomProxyConfig(proxy)
	default:
		return fmt.Errorf("unsupported proxy type: %s", proxy.Type)
	}
}

// validateCloudSQLProxyConfig validates Cloud SQL Proxy configuration
func validateCloudSQLProxyConfig(config *ProxyConfig) error {
	if config.Instance == "" {
		return fmt.Errorf("cloud-sql-proxy requires instance configuration")
	}

	// Instance should be in format: PROJECT:REGION:INSTANCE
	if len(config.Instance) < 5 || !containsColons(config.Instance, 2) {
		return fmt.Errorf("cloud-sql-proxy instance format should be PROJECT:REGION:INSTANCE")
	}

	return nil
}

// validateAWSRDSProxyConfig validates AWS RDS Proxy configuration
func validateAWSRDSProxyConfig(config *ProxyConfig) error {
	if config.Host == "" {
		return fmt.Errorf("aws-rds-proxy requires host configuration")
	}

	if config.Region == "" {
		return fmt.Errorf("aws-rds-proxy requires region configuration")
	}

	return nil
}

// validateSSHProxyConfig validates SSH tunnel proxy configuration
func validateSSHProxyConfig(config *ProxyConfig) error {
	if config.Host == "" {
		return fmt.Errorf("ssh proxy requires host configuration")
	}

	if config.Username == "" {
		return fmt.Errorf("ssh proxy requires username configuration")
	}

	if config.Password == "" && config.AuthToken == "" {
		return fmt.Errorf("ssh proxy requires either password or auth_token (private key)")
	}

	if config.Port == 0 {
		config.Port = 22 // Default SSH port
	}

	return nil
}

// validateSOCKSProxyConfig validates SOCKS proxy configuration
func validateSOCKSProxyConfig(config *ProxyConfig) error {
	if config.Host == "" {
		return fmt.Errorf("socks proxy requires host configuration")
	}

	if config.Port == 0 {
		config.Port = 1080 // Default SOCKS port
	}

	return nil
}

// validateHTTPProxyConfig validates HTTP proxy configuration
func validateHTTPProxyConfig(config *ProxyConfig) error {
	if config.Host == "" {
		return fmt.Errorf("http proxy requires host configuration")
	}

	if config.Port == 0 {
		config.Port = 8080 // Default HTTP proxy port
	}

	return nil
}

// validateCustomProxyConfig validates custom proxy configuration
func validateCustomProxyConfig(config *ProxyConfig) error {
	if config.Host == "" {
		return fmt.Errorf("custom proxy requires host configuration")
	}

	if config.Port == 0 {
		return fmt.Errorf("custom proxy requires port configuration")
	}

	return nil
}

// Helper function to check if string contains specified number of colons
func containsColons(s string, count int) bool {
	actual := 0
	for _, ch := range s {
		if ch == ':' {
			actual++
		}
	}
	return actual == count
}

// CheckAllProxyHealth checks proxy health for all providers in a database manager
func CheckAllProxyHealth(ctx context.Context, dm *DatabaseManager) map[string]*ProxyHealthReport {
	checker := NewProxyHealthChecker()
	results := make(map[string]*ProxyHealthReport)

	providerNames := dm.ListProviders()
	for _, name := range providerNames {
		provider, err := dm.GetProvider(name)
		if err != nil {
			results[name] = &ProxyHealthReport{
				Provider:  name,
				Timestamp: time.Now(),
				Status:    "error",
				Error:     fmt.Sprintf("Failed to get provider: %v", err),
			}
			continue
		}

		report, _ := checker.CheckProxyHealth(ctx, provider)
		results[name] = report
	}

	return results
}