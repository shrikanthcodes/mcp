package database

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// ProxyManager handles proxy connections for database providers
type ProxyManager struct {
	mu      sync.RWMutex
	proxies map[string]*ProxyConnection
}

// ProxyConnection represents an active proxy connection
type ProxyConnection struct {
	Config     *ProxyConfig
	Process    *exec.Cmd
	LocalPort  int
	IsRunning  bool
	StartTime  time.Time
	LastHealth time.Time
	mu         sync.RWMutex
}

// NewProxyManager creates a new proxy manager
func NewProxyManager() *ProxyManager {
	return &ProxyManager{
		proxies: make(map[string]*ProxyConnection),
	}
}

// GetProxyConnection returns or creates a proxy connection
func (pm *ProxyManager) GetProxyConnection(config *ProxyConfig, providerName string) (*ProxyConnection, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	// Check if proxy already exists
	if proxy, exists := pm.proxies[providerName]; exists {
		if proxy.IsRunning {
			return proxy, nil
		}
		// Clean up old proxy
		proxy.Stop()
	}

	// Create new proxy connection
	proxy := &ProxyConnection{
		Config: config,
	}
	pm.proxies[providerName] = proxy

	// Start proxy if auto-start is enabled
	if config.AutoStart {
		if err := proxy.Start(); err != nil {
			return nil, fmt.Errorf("failed to start proxy: %w", err)
		}
	}

	return proxy, nil
}

// Start starts the proxy process
func (pc *ProxyConnection) Start() error {
	pc.mu.Lock()
	defer pc.mu.Unlock()

	if pc.IsRunning {
		return nil
	}

	switch pc.Config.Type {
	case ProxyTypeCloudSQLProxy:
		return pc.startCloudSQLProxy()
	case ProxyTypeAWSRDSProxy:
		return pc.startAWSRDSProxy()
	case ProxyTypeSOCKS, ProxyTypeHTTP:
		return pc.startGenericProxy()
	case ProxyTypeSSH:
		return pc.startSSHProxy()
	default:
		return fmt.Errorf("unsupported proxy type: %s", pc.Config.Type)
	}
}

// Stop stops the proxy process
func (pc *ProxyConnection) Stop() error {
	pc.mu.Lock()
	defer pc.mu.Unlock()

	if !pc.IsRunning || pc.Process == nil {
		return nil
	}

	// Kill the process
	if err := pc.Process.Process.Kill(); err != nil {
		return fmt.Errorf("failed to kill proxy process: %w", err)
	}

	pc.IsRunning = false
	return nil
}

// GetConnectionString returns the connection string for the proxy
func (pc *ProxyConnection) GetConnectionString(originalHost string, originalPort int) (string, int, error) {
	pc.mu.RLock()
	defer pc.mu.RUnlock()

	if pc.Config.Type == ProxyTypeNone {
		return originalHost, originalPort, nil
	}

	// For proxy connections, use localhost and the proxy port
	proxyHost := "localhost"
	proxyPort := pc.LocalPort

	if proxyPort == 0 {
		// Use default ports based on proxy type
		switch pc.Config.Type {
		case ProxyTypeCloudSQLProxy:
			proxyPort = 3306 // Default MySQL port for cloud-sql-proxy
		case ProxyTypeAWSRDSProxy:
			proxyPort = 3306 // Default MySQL port for RDS proxy
		case ProxyTypeSOCKS, ProxyTypeHTTP:
			proxyPort = pc.Config.Port
		default:
			return originalHost, originalPort, nil
		}
	}

	return proxyHost, proxyPort, nil
}

// HealthCheck checks if the proxy is healthy
func (pc *ProxyConnection) HealthCheck() error {
	pc.mu.RLock()
	defer pc.mu.RUnlock()

	if !pc.IsRunning {
		return fmt.Errorf("proxy is not running")
	}

	// Check if process is still running
	if pc.Process.ProcessState != nil && pc.Process.ProcessState.Exited() {
		pc.IsRunning = false
		return fmt.Errorf("proxy process has exited")
	}

	// Test connection to proxy port
	if pc.LocalPort > 0 {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("localhost:%d", pc.LocalPort), 5*time.Second)
		if err != nil {
			return fmt.Errorf("proxy health check failed: %w", err)
		}
		conn.Close()
	}

	pc.LastHealth = time.Now()
	return nil
}

// startCloudSQLProxy starts a cloud-sql-proxy process
func (pc *ProxyConnection) startCloudSQLProxy() error {
	if pc.Config.Instance == "" {
		return fmt.Errorf("cloud-sql-proxy requires instance configuration")
	}

	// Determine local port
	localPort := pc.Config.LocalPort
	if localPort == 0 {
		localPort = 3306 // Default MySQL port
	}

	// Build cloud-sql-proxy command
	args := []string{
		"--instances=" + pc.Config.Instance,
		"--port=" + strconv.Itoa(localPort),
	}

	// Add additional options
	if pc.Config.Timeout > 0 {
		args = append(args, "--timeout="+strconv.Itoa(pc.Config.Timeout))
	}

	// Add custom options
	for key, value := range pc.Config.Options {
		args = append(args, fmt.Sprintf("--%s=%v", key, value))
	}

	// Create command
	cmd := exec.Command("cloud-sql-proxy", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Start the process
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start cloud-sql-proxy: %w", err)
	}

	pc.Process = cmd
	pc.LocalPort = localPort
	pc.IsRunning = true
	pc.StartTime = time.Now()

	// Wait a moment for the proxy to start
	time.Sleep(2 * time.Second)

	// Verify the proxy is running
	if err := pc.HealthCheck(); err != nil {
		pc.Stop()
		return fmt.Errorf("cloud-sql-proxy health check failed: %w", err)
	}

	return nil
}

// startAWSRDSProxy starts an AWS RDS proxy connection
func (pc *ProxyConnection) startAWSRDSProxy() error {
	// AWS RDS Proxy is typically a managed service, so we just configure the connection
	// The actual proxy is managed by AWS
	if pc.Config.Host == "" {
		return fmt.Errorf("AWS RDS proxy requires host configuration")
	}

	pc.LocalPort = pc.Config.Port
	if pc.LocalPort == 0 {
		pc.LocalPort = 3306 // Default MySQL port
	}

	pc.IsRunning = true
	pc.StartTime = time.Now()

	return nil
}

// startGenericProxy starts a generic SOCKS or HTTP proxy
func (pc *ProxyConnection) startGenericProxy() error {
	// For generic proxies, we assume they're already running
	// We just configure the connection parameters
	if pc.Config.Host == "" {
		return fmt.Errorf("generic proxy requires host configuration")
	}

	pc.LocalPort = pc.Config.Port
	if pc.LocalPort == 0 {
		switch pc.Config.Type {
		case ProxyTypeSOCKS:
			pc.LocalPort = 1080 // Default SOCKS port
		case ProxyTypeHTTP:
			pc.LocalPort = 8080 // Default HTTP proxy port
		}
	}

	pc.IsRunning = true
	pc.StartTime = time.Now()

	return nil
}

// startSSHProxy starts an SSH tunnel proxy
func (pc *ProxyConnection) startSSHProxy() error {
	if pc.Config.Host == "" || pc.Config.Username == "" {
		return fmt.Errorf("SSH proxy requires host and username configuration")
	}

	// Determine local port
	localPort := pc.Config.LocalPort
	if localPort == 0 {
		localPort = 3306 // Default MySQL port
	}

	// Build SSH tunnel command
	args := []string{
		"-L", fmt.Sprintf("%d:localhost:%d", localPort, pc.Config.Port),
		"-N", // Don't execute remote command
		"-f", // Background the process
	}

	// Add authentication
	if pc.Config.Password != "" {
		args = append(args, "-o", "PasswordAuthentication=yes")
	} else if pc.Config.AuthToken != "" {
		// Use key-based authentication
		args = append(args, "-i", pc.Config.AuthToken)
	}

	// Add SSH options
	args = append(args, "-o", "StrictHostKeyChecking=no")
	args = append(args, "-o", "UserKnownHostsFile=/dev/null")

	// Add custom SSH options
	for key, value := range pc.Config.Options {
		args = append(args, "-o", fmt.Sprintf("%s=%v", key, value))
	}

	// Add target host
	args = append(args, fmt.Sprintf("%s@%s", pc.Config.Username, pc.Config.Host))

	// Create command
	cmd := exec.Command("ssh", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Start the process
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start SSH tunnel: %w", err)
	}

	pc.Process = cmd
	pc.LocalPort = localPort
	pc.IsRunning = true
	pc.StartTime = time.Now()

	// Wait a moment for the tunnel to establish
	time.Sleep(2 * time.Second)

	// Verify the tunnel is working
	if err := pc.HealthCheck(); err != nil {
		pc.Stop()
		return fmt.Errorf("SSH tunnel health check failed: %w", err)
	}

	return nil
}

// Cleanup stops all proxy connections
func (pm *ProxyManager) Cleanup() {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	for _, proxy := range pm.proxies {
		proxy.Stop()
	}
	pm.proxies = make(map[string]*ProxyConnection)
}

// GetProxyStatus returns the status of all proxy connections
func (pm *ProxyManager) GetProxyStatus() map[string]map[string]interface{} {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	status := make(map[string]map[string]interface{})
	for name, proxy := range pm.proxies {
		proxy.mu.RLock()
		status[name] = map[string]interface{}{
			"type":        proxy.Config.Type,
			"is_running":  proxy.IsRunning,
			"local_port":  proxy.LocalPort,
			"start_time":  proxy.StartTime,
			"last_health": proxy.LastHealth,
		}
		proxy.mu.RUnlock()
	}
	return status
}
