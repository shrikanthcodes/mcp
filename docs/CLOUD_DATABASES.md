# Cloud Database Setup Guide

This guide explains how to configure and use cloud databases with MCPDB, including Supabase, PlanetScale, AWS RDS, and Google Cloud SQL.

## Overview

MCPDB supports connecting to various cloud database providers through:
- **Connection URLs** - Direct connection strings from cloud providers
- **Individual parameters** - Host, port, username, password, etc.
- **SSL/TLS certificates** - For secure connections

## Supported Cloud Providers

### 1. Supabase (PostgreSQL)

Supabase provides a managed PostgreSQL database with a simple connection string.

#### Configuration Options:

**Option 1: Connection URL (Recommended)**
```yaml
databases:
  supabase:
    type: "postgres"
    connection_url: "postgresql://postgres:[YOUR-PASSWORD]@db.[YOUR-PROJECT-REF].supabase.co:5432/postgres"
    sslmode: "require"
```

**Option 2: Individual Parameters**
```yaml
databases:
  supabase:
    type: "postgres"
    host: "db.your_project_ref.supabase.co"
    port: 5432
    username: "postgres"
    password: "your_password"
    database: "postgres"
    sslmode: "require"
```

#### Getting Supabase Connection Details:
1. Go to your Supabase project dashboard
2. Navigate to Settings → Database
3. Copy the connection string or individual parameters

### 2. PlanetScale (MySQL)

PlanetScale provides a serverless MySQL platform with built-in SSL.

#### Configuration Options:

**Option 1: Connection URL (Recommended)**
```yaml
databases:
  planetscale:
    type: "mysql"
    connection_url: "mysql://username:password@aws.connect.psdb.cloud/database?sslaccept=strict"
    use_ssl: true
```

**Option 2: Individual Parameters**
```yaml
databases:
  planetscale:
    type: "mysql"
    host: "aws.connect.psdb.cloud"
    port: 3306
    username: "your_username"
    password: "your_password"
    database: "your_database"
    use_ssl: true
```

#### Getting PlanetScale Connection Details:
1. Go to your PlanetScale dashboard
2. Select your database
3. Click "Connect" to get connection details

### 3. AWS RDS

AWS RDS supports both MySQL and PostgreSQL with SSL certificate verification.

#### MySQL Configuration:
```yaml
databases:
  aws_rds_mysql:
    type: "mysql"
    host: "your-rds-endpoint.region.rds.amazonaws.com"
    port: 3306
    username: "your_username"
    password: "your_password"
    database: "your_database"
    use_ssl: true
    ssl_ca: "/path/to/rds-ca-2019-root.pem"
```

#### PostgreSQL Configuration:
```yaml
databases:
  aws_rds_postgres:
    type: "postgres"
    host: "your-rds-endpoint.region.rds.amazonaws.com"
    port: 5432
    username: "your_username"
    password: "your_password"
    database: "your_database"
    sslmode: "verify-ca"
    ssl_ca: "/path/to/rds-ca-2019-root.pem"
```

#### Getting AWS RDS Connection Details:
1. Go to AWS RDS Console
2. Select your database instance
3. Copy the endpoint and connection details
4. Download the SSL certificate from AWS

### 4. Google Cloud SQL

Google Cloud SQL supports both MySQL and PostgreSQL with client certificate authentication.

#### PostgreSQL Configuration:
```yaml
databases:
  gcp_postgres:
    type: "postgres"
    host: "your-instance-ip"
    port: 5432
    username: "postgres"
    password: "your_password"
    database: "your_database"
    sslmode: "verify-ca"
    ssl_ca: "/path/to/server-ca.pem"
    ssl_cert: "/path/to/client-cert.pem"
    ssl_key: "/path/to/client-key.pem"
```

#### Getting Google Cloud SQL Connection Details:
1. Go to Google Cloud Console
2. Navigate to SQL instances
3. Select your instance
4. Download SSL certificates from the "Connections" tab

## Programmatic Configuration

You can also configure cloud databases programmatically using helper functions:

```go
import "github.com/mcpdb/mcpdb/database"

// Supabase
supabaseConfig := database.CreateSupabaseConfig(
    "db.your_project_ref.supabase.co",
    "your_password",
    "postgres",
)

// PlanetScale
planetscaleConfig := database.CreatePlanetScaleConfig(
    "aws.connect.psdb.cloud",
    "username",
    "password",
    "database",
)

// AWS RDS
awsRDSConfig := database.CreateAWSRDSConfig(
    database.PostgreSQL,
    "your-rds-endpoint.region.rds.amazonaws.com",
    "your_username",
    "your_password",
    "your_database",
    "/path/to/rds-ca-2019-root.pem",
)

// Parse connection URL
config, err := database.ParseConnectionURL("postgresql://user:pass@host:port/db")
```

## Security Best Practices

### 1. Environment Variables
Store sensitive information in environment variables:

```yaml
databases:
  supabase:
    type: "postgres"
    host: "${SUPABASE_HOST}"
    password: "${SUPABASE_PASSWORD}"
    database: "${SUPABASE_DATABASE}"
```

### 2. SSL/TLS Configuration
- Always use SSL for cloud databases
- Use `verify-ca` or `verify-full` for production
- Keep SSL certificates secure and up-to-date

### 3. Connection Pooling
Configure appropriate connection pool settings:

```yaml
connection_pool:
  max_open_conns: 10
  max_idle_conns: 5
  conn_max_lifetime: "1h"
```

## Testing Connections

You can test your cloud database connections using the example:

```bash
cd mcpdb/examples
go run cloud_databases.go
```

## Troubleshooting

### Common Issues:

1. **SSL Certificate Errors**
   - Ensure SSL certificates are properly downloaded and referenced
   - Check certificate paths and permissions

2. **Connection Timeouts**
   - Verify firewall rules allow connections
   - Check network connectivity
   - Ensure correct port numbers

3. **Authentication Errors**
   - Verify username/password
   - Check if IP is whitelisted (if required)
   - Ensure database exists

4. **Connection Pool Exhaustion**
   - Increase `max_open_conns` if needed
   - Check for connection leaks
   - Monitor connection usage

### Debug Mode:
Enable debug logging to troubleshoot connection issues:

```yaml
logging:
  level: "debug"
  format: "json"
```

## Example Complete Configuration

```yaml
# MCPDB Configuration with Cloud Databases
service:
  name: "mcpdb"
  version: "1.0.0"

databases:
  default_path: "test/data"
  connection_pool:
    max_open_conns: 10
    max_idle_conns: 5
    conn_max_lifetime: "1h"
  
  databases:
    # Local SQLite
    chinook:
      type: "sqlite"
      path: "test/data/chinook.db"
    
    # Supabase
    supabase:
      type: "postgres"
      connection_url: "postgresql://postgres:${SUPABASE_PASSWORD}@db.${SUPABASE_PROJECT_REF}.supabase.co:5432/postgres"
      sslmode: "require"
    
    # PlanetScale
    planetscale:
      type: "mysql"
      connection_url: "mysql://${PLANETSCALE_USERNAME}:${PLANETSCALE_PASSWORD}@aws.connect.psdb.cloud/${PLANETSCALE_DATABASE}?sslaccept=strict"
      use_ssl: true
    
    # AWS RDS PostgreSQL
    aws_rds:
      type: "postgres"
      host: "${AWS_RDS_ENDPOINT}"
      port: 5432
      username: "${AWS_RDS_USERNAME}"
      password: "${AWS_RDS_PASSWORD}"
      database: "${AWS_RDS_DATABASE}"
      sslmode: "verify-ca"
      ssl_ca: "/path/to/rds-ca-2019-root.pem"

logging:
  level: "info"
  format: "json"
  output: "stdout"
```
