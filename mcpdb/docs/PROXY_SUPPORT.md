# Proxy Support in MCPDB

MCPDB now supports proxy connections for all database providers, enabling secure connections through various proxy types including cloud-sql-proxy, SSH tunnels, SOCKS proxies, and more.

## Overview

Proxy support allows MCPDB to connect to databases through intermediate proxy servers, which is useful for:

- **Security**: Connecting to private databases through bastion hosts
- **Network Access**: Bypassing firewall restrictions
- **Cloud Integration**: Using cloud-specific proxy tools like cloud-sql-proxy
- **Load Balancing**: Connecting through proxy servers for better performance

## Supported Proxy Types

### 1. Cloud SQL Proxy (Google Cloud)

The `cloud-sql-proxy` type automatically starts and manages Google Cloud SQL proxy connections.

```yaml
proxy:
  type: "cloud-sql-proxy"
  instance: "project:region:instance-name"
  local_port: 3306
  auto_start: true
  timeout: 30
  options:
    verbose: true
    structured_logs: true
```

**Features:**
- Automatic proxy process management
- SSL certificate handling
- Instance connection management
- Health monitoring

### 2. AWS RDS Proxy

For AWS RDS Proxy managed service connections.

```yaml
proxy:
  type: "aws-rds-proxy"
  host: "your-proxy-endpoint.proxy-xxxxx.region.rds.amazonaws.com"
  port: 3306
  region: "us-west-2"
  auto_start: false  # Managed by AWS
```

**Features:**
- Connection pooling
- Failover support
- IAM authentication integration
- Automatic scaling

### 3. SSH Tunnel

Secure tunnel connections through SSH bastion hosts.

```yaml
proxy:
  type: "ssh"
  host: "bastion-server.com"
  port: 22
  username: "ssh_user"
  password: "ssh_password"  # Or use auth_token for key-based auth
  local_port: 3306
  auto_start: true
  options:
    StrictHostKeyChecking: "no"
    UserKnownHostsFile: "/dev/null"
```

**Features:**
- Password and key-based authentication
- Port forwarding
- Custom SSH options
- Automatic tunnel management

### 4. SOCKS Proxy

Generic SOCKS proxy support.

```yaml
proxy:
  type: "socks"
  host: "socks-proxy-server.com"
  port: 1080
  username: "proxy_user"  # Optional
  password: "proxy_password"  # Optional
  local_port: 3306
  auto_start: false
  timeout: 30
```

### 5. HTTP Proxy

HTTP proxy support for database connections.

```yaml
proxy:
  type: "http"
  host: "http-proxy-server.com"
  port: 8080
  username: "proxy_user"  # Optional
  password: "proxy_password"  # Optional
  local_port: 5432
  auto_start: false
  timeout: 30
```

### 6. Custom Proxy

Custom proxy configurations for specialized use cases.

```yaml
proxy:
  type: "custom"
  host: "custom-proxy-server.com"
  port: 8080
  username: "proxy_user"
  password: "proxy_password"
  local_port: 3306
  auto_start: false
  timeout: 60
  options:
    custom_option1: "value1"
    custom_option2: "value2"
```

## Configuration Options

### Proxy Configuration Structure

```yaml
proxy:
  # Required: Proxy type
  type: "cloud-sql-proxy" | "aws-rds-proxy" | "ssh" | "socks" | "http" | "custom"
  
  # Connection details
  host: "proxy-server.com"
  port: 8080
  username: "proxy_user"
  password: "proxy_password"
  
  # Cloud-specific settings
  instance: "project:region:instance"  # For cloud-sql-proxy
  region: "us-west-2"                  # For AWS RDS Proxy
  
  # Local settings
  local_port: 3306                     # Local port to bind to
  
  # Authentication
  auth_token: "/path/to/key"           # For SSH key-based auth
  
  # Behavior options
  auto_start: true                     # Automatically start proxy process
  timeout: 30                          # Connection timeout in seconds
  
  # Custom options
  options:
    key1: "value1"
    key2: "value2"
```

### SSL/TLS Handling

When using proxies, SSL/TLS is typically handled by the proxy:

```yaml
# For direct connections (SSL enabled)
ssl: true
ssl_mode: "require"

# For proxy connections (SSL disabled, handled by proxy)
ssl: false
ssl_mode: "disable"
```

## Usage Examples

### Google Cloud SQL with cloud-sql-proxy

```yaml
databases:
  providers:
    - name: "gcp-mysql"
      provider: "google-cloud"
      database_type: "mysql"
      host: "your-instance-ip"
      port: 3306
      username: "your_username"
      password: "your_password"
      database: "your_database"
      ssl: false  # Disabled because cloud-sql-proxy handles SSL
      proxy:
        type: "cloud-sql-proxy"
        instance: "my-project:us-central1:my-instance"
        local_port: 3306
        auto_start: true
        timeout: 30
```

### SSH Tunnel to Private Database

```yaml
databases:
  providers:
    - name: "private-mysql"
      provider: "local"
      database_type: "mysql"
      host: "internal-db.company.com"
      port: 3306
      username: "db_user"
      password: "db_password"
      database: "myapp"
      ssl: false
      proxy:
        type: "ssh"
        host: "bastion.company.com"
        port: 22
        username: "ssh_user"
        auth_token: "/home/user/.ssh/id_rsa"
        local_port: 3306
        auto_start: true
        options:
          StrictHostKeyChecking: "no"
```

### AWS RDS with RDS Proxy

```yaml
databases:
  providers:
    - name: "aws-rds-proxy"
      provider: "aws-rds"
      database_type: "mysql"
      host: "my-proxy.proxy-xxxxx.us-west-2.rds.amazonaws.com"
      port: 3306
      username: "db_user"
      password: "db_password"
      database: "myapp"
      region: "us-west-2"
      ssl: true
      proxy:
        type: "aws-rds-proxy"
        host: "my-proxy.proxy-xxxxx.us-west-2.rds.amazonaws.com"
        port: 3306
        region: "us-west-2"
        auto_start: false
```

## Proxy Management

### Automatic Proxy Management

MCPDB automatically manages proxy connections:

1. **Start**: Proxies are started when `auto_start: true`
2. **Health Checks**: Regular health monitoring
3. **Cleanup**: Automatic cleanup on disconnect
4. **Reconnection**: Automatic reconnection on failures

### Manual Proxy Control

You can manually control proxy connections:

```go
// Get proxy status
status := proxyManager.GetProxyStatus()

// Manually start proxy
proxyConn, err := proxyManager.GetProxyConnection(config, "provider-name")
if err != nil {
    log.Fatal(err)
}

// Check proxy health
err = proxyConn.HealthCheck()
if err != nil {
    log.Printf("Proxy health check failed: %v", err)
}

// Stop proxy
proxyConn.Stop()
```

## Security Considerations

### Authentication

- **SSH Keys**: Use key-based authentication for SSH tunnels
- **Environment Variables**: Store sensitive credentials in environment variables
- **IAM Roles**: Use AWS IAM roles for RDS Proxy authentication

### Network Security

- **Firewall Rules**: Ensure proxy ports are properly configured
- **VPC Access**: Configure VPC access for cloud databases
- **SSL/TLS**: Use SSL/TLS when possible, even through proxies

### Best Practices

1. **Use Environment Variables**:
   ```yaml
   password: "${DB_PASSWORD}"
   proxy:
     password: "${PROXY_PASSWORD}"
   ```

2. **Limit Proxy Access**:
   ```yaml
   proxy:
     local_port: 127.0.0.1:3306  # Bind to localhost only
   ```

3. **Monitor Proxy Health**:
   ```yaml
   proxy:
     timeout: 30
     auto_start: true
   ```

## Troubleshooting

### Common Issues

1. **Proxy Connection Failed**:
   - Check proxy server availability
   - Verify authentication credentials
   - Check firewall rules

2. **Port Already in Use**:
   - Change `local_port` configuration
   - Stop existing proxy processes

3. **SSL/TLS Errors**:
   - Disable SSL when using proxies
   - Verify SSL certificate paths

4. **Authentication Failures**:
   - Check SSH key permissions
   - Verify proxy credentials
   - Test proxy connection manually

### Debug Mode

Enable debug logging for proxy troubleshooting:

```yaml
logging:
  level: "debug"
  format: "json"
```

### Manual Testing

Test proxy connections manually:

```bash
# Test SSH tunnel
ssh -L 3306:localhost:3306 user@bastion-server.com

# Test cloud-sql-proxy
cloud-sql-proxy --instances=project:region:instance

# Test SOCKS proxy
curl --socks5 proxy-server:1080 http://example.com
```

## Integration with Existing Providers

Proxy support is integrated into all database providers:

- **Google Cloud SQL**: Native cloud-sql-proxy support
- **AWS RDS**: RDS Proxy and SSH tunnel support
- **Supabase**: SSH tunnel support for private networks
- **Local Providers**: Full proxy support for any database type

## Performance Considerations

### Connection Pooling

Proxy connections work with connection pooling:

```yaml
max_open_conns: 20
max_idle_conns: 5
conn_max_lifetime: "5m"
```

### Proxy Overhead

- **SSH Tunnels**: Minimal overhead, good for security
- **Cloud Proxies**: Optimized for cloud environments
- **Generic Proxies**: Varies by proxy implementation

### Monitoring

Monitor proxy performance:

```go
status := proxyManager.GetProxyStatus()
for name, info := range status {
    fmt.Printf("Proxy %s: %+v\n", name, info)
}
```

## Future Enhancements

Planned proxy features:

1. **Load Balancing**: Multiple proxy endpoints
2. **Failover**: Automatic proxy failover
3. **Metrics**: Proxy performance metrics
4. **TLS Termination**: Proxy-side TLS termination
5. **Connection Multiplexing**: Efficient connection reuse
