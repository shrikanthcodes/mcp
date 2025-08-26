# MCPDB Complete Walkthrough Guide

This guide will walk you through every aspect of MCPDB, from installation to advanced usage. Follow along step-by-step to master this multi-database MCP server.

## 📋 Table of Contents

1. [Prerequisites and Setup](#prerequisites-and-setup)
2. [Understanding the Architecture](#understanding-the-architecture)
3. [Configuration Deep Dive](#configuration-deep-dive)
4. [Database Setup](#database-setup)
5. [Building and Running](#building-and-running)
6. [Using the CLI Tool](#using-the-cli-tool)
7. [MCP Server Usage](#mcp-server-usage)
8. [AI Integration](#ai-integration)
9. [Monitoring and Debugging](#monitoring-and-debugging)
10. [Production Deployment](#production-deployment)
11. [Troubleshooting](#troubleshooting)

## 🛠️ Prerequisites and Setup

### Step 1: Environment Requirements

Before starting, ensure you have:

```bash
# Check Go version (requires 1.21+)
go version

# Should output: go version go1.21.x or higher
```

### Step 2: Clone and Explore the Project

```bash
# Navigate to your workspace
cd /path/to/your/workspace

# If you don't have the project yet
git clone <repository-url>
cd mcpdb

# Explore the project structure
tree -L 2
```

**What you'll see:**
```
mcpdb/
├── cmd/                 # Entry points (server & CLI)
├── config/              # Configuration handling
├── database/            # Database connection logic
├── llm/                 # AI integration
├── mcp/                 # MCP protocol implementation
├── monitoring/          # Logging and metrics
├── k8s/                 # Kubernetes deployment files
├── config.yaml          # Main configuration
├── go.mod              # Go dependencies
└── README.md           # Documentation
```

### Step 3: Install Dependencies

```bash
# Download all required Go modules
go mod tidy

# Verify dependencies are installed
go mod verify
```

**Understanding the key dependencies:**
- `github.com/jmoiron/sqlx`: Enhanced SQL interface
- `github.com/mattn/go-sqlite3`: SQLite driver
- `github.com/go-sql-driver/mysql`: MySQL driver
- `github.com/lib/pq`: PostgreSQL driver
- `github.com/google/generative-ai-go`: Gemini AI integration

## 🏗️ Understanding the Architecture

### Step 4: Code Structure Deep Dive

Let's examine each component:

#### A. Entry Points (`cmd/`)
```bash
# Look at the server entry point
cat cmd/server/main.go
```

**Key concepts:**
- Server starts HTTP listener for MCP protocol
- Loads configuration from YAML file
- Initializes database connections
- Sets up monitoring and logging

#### B. Database Layer (`database/`)
```bash
# Examine the connection handling
head -50 database/connection.go
```

**Key concepts:**
- `DatabaseType` enum: SQLite, MySQL, PostgreSQL
- `DatabaseConfig` struct: Connection parameters
- Connection pooling for performance
- Multi-database support in single instance

#### C. Configuration (`config/`)
```bash
# View configuration structure
cat config/config.go
```

**Key concepts:**
- YAML-based configuration
- Validation and defaults
- Environment-specific settings

## ⚙️ Configuration Deep Dive

### Step 5: Understanding config.yaml

```bash
# View the current configuration
cat config.yaml
```

Let's break down each section:

#### Database Configuration
```yaml
databases:
  default_path: "../db"          # Default path for SQLite files
  connection_pool:
    max_open_conns: 10          # Maximum concurrent connections
    max_idle_conns: 5           # Idle connections to keep alive
    conn_max_lifetime: "1h"     # How long connections stay alive
  databases:                    # Named database configurations
    chinook:                    # Database identifier
      type: "sqlite"            # Database type
      path: "../db/chinook.db"  # SQLite file path
```

#### AI Integration
```yaml
gemini:
  api_key: "your-api-key"       # Gemini API key
  model: "gemini-2.5-flash"     # Model version
  timeout: "30s"                # Request timeout
```

#### Server Settings
```yaml
server:
  port: 8080                    # HTTP port
  host: "0.0.0.0"              # Bind address
  timeout:
    read: "30s"                 # Read timeout
    write: "30s"                # Write timeout
    idle: "60s"                 # Idle timeout
```

### Step 6: Create Your Custom Configuration

```bash
# Copy the example configuration
cp config.yaml my-config.yaml

# Edit your configuration
nano my-config.yaml
```

**Example customization:**
```yaml
# Add your databases
databases:
  default_path: "./data"
  connection_pool:
    max_open_conns: 25
    max_idle_conns: 10
    conn_max_lifetime: "2h"
  databases:
    # Local SQLite for development
    dev_db:
      type: "sqlite"
      path: "./data/development.db"
    
    # Production MySQL
    prod_users:
      type: "mysql"
      host: "mysql.example.com"
      port: 3306
      username: "app_user"
      password: "${MYSQL_PASSWORD}"  # Use environment variables
      database: "users"
    
    # Analytics PostgreSQL
    analytics:
      type: "postgres"
      host: "postgres.example.com"
      port: 5432
      username: "analyst"
      password: "${POSTGRES_PASSWORD}"
      database: "analytics"
      sslmode: "require"

# Update AI settings
gemini:
  api_key: "${GEMINI_API_KEY}"
  model: "gemini-2.5-flash"
  timeout: "45s"
```

## 🗄️ Database Setup

### Step 7: SQLite Setup (Easiest Start)

```bash
# Create data directory
mkdir -p data

# Download sample SQLite database
wget https://www.sqlitetutorial.net/wp-content/uploads/2018/03/chinook.zip
unzip chinook.zip
mv chinook.db data/

# Or create your own
sqlite3 data/test.db << 'EOF'
CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT UNIQUE,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO users (name, email) VALUES 
('Alice Johnson', 'alice@example.com'),
('Bob Smith', 'bob@example.com'),
('Charlie Brown', 'charlie@example.com');
EOF
```

### Step 8: MySQL Setup (Local Development)

```bash
# Install MySQL (macOS with Homebrew)
brew install mysql
brew services start mysql

# Create database and user
mysql -u root << 'EOF'
CREATE DATABASE mcpdb_test;
CREATE USER 'mcpdb_user'@'localhost' IDENTIFIED BY 'mcpdb_pass';
GRANT ALL PRIVILEGES ON mcpdb_test.* TO 'mcpdb_user'@'localhost';
FLUSH PRIVILEGES;

USE mcpdb_test;
CREATE TABLE products (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    price DECIMAL(10,2),
    category VARCHAR(100),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO products (name, price, category) VALUES
('Laptop', 999.99, 'Electronics'),
('Coffee Mug', 12.50, 'Kitchen'),
('Book', 24.99, 'Education');
EOF
```

### Step 9: PostgreSQL Setup (Local Development)

```bash
# Install PostgreSQL (macOS with Homebrew)
brew install postgresql@15
brew services start postgresql@15

# Create database
createdb mcpdb_test

# Set up tables
psql mcpdb_test << 'EOF'
CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    customer_name VARCHAR(255) NOT NULL,
    total_amount DECIMAL(10,2),
    status VARCHAR(50) DEFAULT 'pending',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

INSERT INTO orders (customer_name, total_amount, status) VALUES
('John Doe', 156.78, 'completed'),
('Jane Smith', 89.99, 'pending'),
('Mike Johnson', 234.50, 'shipped');
EOF
```

## 🚀 Building and Running

### Step 10: Build the Applications

```bash
# Build both server and CLI tool
go build -o mcpdb-server ./cmd/server
go build -o mcpdb-tool ./cmd/tool

# Verify builds
ls -la mcpdb-*
```

### Step 11: Test Configuration

```bash
# Test configuration loading
./mcpdb-server -config my-config.yaml -dry-run

# Expected output: Configuration loaded successfully
```

### Step 12: Start the Server

```bash
# Start with default configuration
./mcpdb-server

# Or with custom configuration
./mcpdb-server -config my-config.yaml

# Expected output:
# INFO[2024-01-15T10:30:00Z] Starting MCPDB server
# INFO[2024-01-15T10:30:00Z] Server listening on :8080
# INFO[2024-01-15T10:30:00Z] Metrics server listening on :9090
```

**Understanding the startup process:**
1. Configuration is loaded and validated
2. Database connections are established
3. HTTP server starts listening
4. Metrics endpoint becomes available
5. Server is ready to accept MCP connections

## 🔧 Using the CLI Tool

### Step 13: Basic CLI Operations

```bash
# List available databases
./mcpdb-tool list-databases

# Expected output:
# Available databases:
# - chinook (sqlite)
# - prod_users (mysql)
# - analytics (postgres)
```

### Step 14: Query Databases

```bash
# Query SQLite database
./mcpdb-tool query --database chinook --sql "SELECT name FROM sqlite_master WHERE type='table' LIMIT 5"

# Query with formatting
./mcpdb-tool query --database chinook --sql "SELECT * FROM artists LIMIT 3" --format table

# Query MySQL database
./mcpdb-tool query --database prod_users --sql "SELECT * FROM products WHERE category='Electronics'"

# Query PostgreSQL database
./mcpdb-tool query --database analytics --sql "SELECT customer_name, total_amount FROM orders WHERE status='completed'"
```

### Step 15: Schema Exploration

```bash
# View database schema
./mcpdb-tool schema --database chinook

# View specific table schema
./mcpdb-tool schema --database chinook --table artists

# Export schema to file
./mcpdb-tool schema --database chinook --output schema.json
```

### Step 16: Advanced CLI Usage

```bash
# Execute SQL from file
echo "SELECT COUNT(*) as total_artists FROM artists;" > query.sql
./mcpdb-tool query --database chinook --file query.sql

# Interactive mode
./mcpdb-tool interactive --database chinook
# This opens an interactive SQL prompt

# Batch operations
./mcpdb-tool batch --config batch-config.yaml
```

## 🌐 MCP Server Usage

### Step 17: Understanding MCP Protocol

The Model Context Protocol (MCP) allows AI assistants to interact with your databases. Here's how it works:

```bash
# Server exposes these MCP tools:
curl -X POST http://localhost:8080/mcp/tools/list

# Expected response:
# {
#   "tools": [
#     {
#       "name": "query_database",
#       "description": "Execute SQL queries on databases"
#     },
#     {
#       "name": "list_tables", 
#       "description": "List all tables in a database"
#     },
#     {
#       "name": "describe_table",
#       "description": "Get schema information for a table"
#     }
#   ]
# }
```

### Step 18: MCP Client Integration

Create a simple Python MCP client:

```python
# Save as mcp_client.py
import asyncio
import json
import aiohttp

class MCPClient:
    def __init__(self, base_url="http://localhost:8080"):
        self.base_url = base_url
    
    async def query_database(self, database, query):
        async with aiohttp.ClientSession() as session:
            payload = {
                "name": "query_database",
                "arguments": {
                    "database": database,
                    "query": query
                }
            }
            
            async with session.post(
                f"{self.base_url}/mcp/tools/call",
                json=payload
            ) as response:
                return await response.json()
    
    async def list_tables(self, database):
        async with aiohttp.ClientSession() as session:
            payload = {
                "name": "list_tables",
                "arguments": {"database": database}
            }
            
            async with session.post(
                f"{self.base_url}/mcp/tools/call",
                json=payload
            ) as response:
                return await response.json()

async def main():
    client = MCPClient()
    
    # List tables in chinook database
    tables = await client.list_tables("chinook")
    print("Tables:", json.dumps(tables, indent=2))
    
    # Query artists
    artists = await client.query_database(
        "chinook", 
        "SELECT Name FROM artists LIMIT 5"
    )
    print("Artists:", json.dumps(artists, indent=2))

if __name__ == "__main__":
    asyncio.run(main())
```

```bash
# Install dependencies and run
pip install aiohttp
python mcp_client.py
```

## 🤖 AI Integration

### Step 19: Set Up Gemini API

```bash
# Get your API key from Google AI Studio
export GEMINI_API_KEY="your-actual-api-key"

# Update configuration
cat > ai-config.yaml << 'EOF'
gemini:
  api_key: "${GEMINI_API_KEY}"
  model: "gemini-2.5-flash"
  timeout: "30s"
EOF
```

### Step 20: AI-Powered Queries

```bash
# Restart server with AI enabled
./mcpdb-server -config ai-config.yaml

# Use AI to generate SQL
curl -X POST http://localhost:8080/mcp/tools/call -H "Content-Type: application/json" -d '{
  "name": "ai_query",
  "arguments": {
    "database": "chinook",
    "natural_language": "Show me the top 5 customers by total purchase amount"
  }
}'
```

### Step 21: Understanding AI Features

The AI integration provides:

1. **Natural Language to SQL**: Convert questions to SQL queries
2. **Query Optimization**: Suggest better query structures
3. **Result Explanation**: Explain what query results mean
4. **Schema Understanding**: AI learns your database structure

Example AI interactions:
```bash
# Natural language query
"Show me all rock albums from the 1970s"
# Converts to: SELECT a.Title, ar.Name FROM albums a JOIN artists ar ON a.ArtistId = ar.ArtistId WHERE a.Title LIKE '%rock%' AND ...

# Query optimization
"SELECT * FROM large_table WHERE column = 'value'"
# Suggests: "Consider adding an index on 'column' for better performance"
```

## 📊 Monitoring and Debugging

### Step 22: Metrics and Logging

```bash
# View Prometheus metrics
curl http://localhost:9090/metrics

# Key metrics to watch:
# - mcpdb_database_connections_active
# - mcpdb_query_duration_seconds
# - mcpdb_query_errors_total
# - mcpdb_ai_requests_total
```

### Step 23: Log Analysis

```bash
# Server logs show:
tail -f /var/log/mcpdb/server.log

# Key log events:
# - Database connection status
# - Query execution times
# - Error details
# - AI API usage
```

### Step 24: Health Checks

```bash
# Check server health
curl http://localhost:8080/health

# Check database connectivity
curl http://localhost:8080/health/databases

# Expected healthy response:
# {
#   "status": "healthy",
#   "databases": {
#     "chinook": "connected",
#     "prod_users": "connected", 
#     "analytics": "connected"
#   }
# }
```

## 🚢 Production Deployment

### Step 25: Docker Deployment

```bash
# Build Docker image
docker build -t mcpdb:latest .

# Run with environment variables
docker run -d \
  --name mcpdb \
  -p 8080:8080 \
  -p 9090:9090 \
  -e GEMINI_API_KEY="${GEMINI_API_KEY}" \
  -e MYSQL_PASSWORD="${MYSQL_PASSWORD}" \
  -e POSTGRES_PASSWORD="${POSTGRES_PASSWORD}" \
  -v $(pwd)/production-config.yaml:/app/config.yaml \
  mcpdb:latest
```

### Step 26: Kubernetes Deployment

```bash
# Create namespace
kubectl create namespace mcpdb

# Apply secrets
kubectl create secret generic mcpdb-secrets \
  --from-literal=gemini-api-key="${GEMINI_API_KEY}" \
  --from-literal=mysql-password="${MYSQL_PASSWORD}" \
  --from-literal=postgres-password="${POSTGRES_PASSWORD}" \
  -n mcpdb

# Deploy
kubectl apply -f k8s/ -n mcpdb

# Check deployment
kubectl get pods -n mcpdb
kubectl logs -f deployment/mcpdb -n mcpdb
```

### Step 27: Production Configuration

Create `production-config.yaml`:

```yaml
service:
  name: "mcpdb-prod"
  version: "1.0.0"
  env: "production"

databases:
  default_path: "/data"
  connection_pool:
    max_open_conns: 100
    max_idle_conns: 25
    conn_max_lifetime: "1h"
  databases:
    primary:
      type: "postgres"
      host: "postgres-primary.internal"
      port: 5432
      username: "mcpdb"
      password: "${POSTGRES_PASSWORD}"
      database: "production"
      sslmode: "require"
    
    readonly:
      type: "postgres"
      host: "postgres-replica.internal"
      port: 5432
      username: "mcpdb_ro"
      password: "${POSTGRES_RO_PASSWORD}"
      database: "production"
      sslmode: "require"

gemini:
  api_key: "${GEMINI_API_KEY}"
  model: "gemini-2.5-flash"
  timeout: "60s"

server:
  port: 8080
  host: "0.0.0.0"
  timeout:
    read: "60s"
    write: "60s"
    idle: "120s"

logging:
  level: "info"
  format: "json"
  output: "stdout"

metrics:
  enabled: true
  port: 9090
  path: "/metrics"
```

## 🐛 Troubleshooting

### Step 28: Common Issues and Solutions

#### Issue 1: Database Connection Failures
```bash
# Symptom: "failed to connect to database"
# Check 1: Verify database is running
systemctl status mysql
systemctl status postgresql

# Check 2: Test connection manually
mysql -h localhost -u mcpdb_user -p mcpdb_test
psql -h localhost -U mcpdb_user -d mcpdb_test

# Check 3: Verify credentials in config
./mcpdb-tool test-connection --database problematic_db
```

#### Issue 2: Permission Errors
```bash
# Symptom: "permission denied" or "access denied"
# Solution: Check database user permissions
mysql -u root << 'EOF'
SHOW GRANTS FOR 'mcpdb_user'@'localhost';
GRANT SELECT, INSERT, UPDATE, DELETE ON mcpdb_test.* TO 'mcpdb_user'@'localhost';
EOF
```

#### Issue 3: Port Conflicts
```bash
# Symptom: "bind: address already in use"
# Check what's using the port
lsof -i :8080
netstat -tulpn | grep :8080

# Change port in configuration or stop conflicting service
```

#### Issue 4: AI API Issues
```bash
# Symptom: AI features not working
# Check 1: Verify API key
curl -H "Authorization: Bearer ${GEMINI_API_KEY}" \
  https://generativelanguage.googleapis.com/v1beta/models

# Check 2: Check quotas and billing
# Visit Google Cloud Console

# Check 3: Test without AI
./mcpdb-server -config config-no-ai.yaml
```

### Step 29: Debug Mode

```bash
# Enable debug logging
export LOG_LEVEL=debug
./mcpdb-server -config my-config.yaml

# Or in configuration:
logging:
  level: "debug"
  format: "text"  # More readable for debugging
```

### Step 30: Performance Tuning

```bash
# Monitor query performance
curl http://localhost:9090/metrics | grep query_duration

# Optimize connection pools based on usage
# Increase max_open_conns if you see connection timeouts
# Decrease if you're hitting database connection limits

# Monitor memory usage
ps aux | grep mcpdb
top -p $(pgrep mcpdb)
```

## 🎓 Best Practices and Next Steps

### Security Best Practices
1. **Never commit credentials** to version control
2. **Use environment variables** for sensitive data
3. **Enable SSL/TLS** for database connections
4. **Implement rate limiting** for API endpoints
5. **Regular security updates** for dependencies

### Performance Best Practices
1. **Monitor connection pools** and adjust based on usage
2. **Use database indexes** for frequently queried columns
3. **Implement query timeouts** to prevent long-running queries
4. **Cache frequently accessed data** when appropriate
5. **Use read replicas** for query-heavy workloads

### Operational Best Practices
1. **Set up monitoring** and alerting
2. **Implement health checks** for all dependencies
3. **Use structured logging** for better debugging
4. **Regular backups** of configuration and databases
5. **Document your setup** for team members

## 🏁 Conclusion

You now have a comprehensive understanding of MCPDB! You've learned:

- ✅ How to set up and configure multiple database types
- ✅ Building and running both CLI and server components
- ✅ Integrating with AI for natural language queries
- ✅ Monitoring and debugging techniques
- ✅ Production deployment strategies
- ✅ Troubleshooting common issues

### Next Steps
1. **Experiment** with your own databases and queries
2. **Integrate** with your favorite AI assistant using MCP
3. **Extend** the functionality with custom tools
4. **Contribute** back to the project with improvements
5. **Share** your experience with the community

### Resources
- [MCP Protocol Documentation](https://modelcontextprotocol.io/)
- [Gemini AI Documentation](https://ai.google.dev/)
- [Project GitHub Repository](https://github.com/your-org/mcpdb)
- [Community Discord/Slack](https://discord.gg/your-community)

Happy querying! 🎉