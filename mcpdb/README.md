# MCPDB - AI-Powered Database MCP Server

An intelligent Model Context Protocol (MCP) server that provides AI-enhanced database interactions with comprehensive support for SQLite, MySQL, and PostgreSQL databases.

## 🚀 Core Features

- **🗄️ Multi-Database Support**: Native support for SQLite, MySQL, and PostgreSQL
- **🤖 AI-Powered Database Queries**: Gemini AI integration for natural language to SQL conversion
- **🔗 Connection Pooling**: Advanced connection pool management with configurable limits
- **🔍 Schema Introspection**: Automatic database schema discovery and analysis
- **📡 MCP Protocol Implementation**: Full MCP 2024-11-05 specification compliance
- **⚙️ Flexible Configuration**: YAML-based configuration with environment variable support
- **📊 Comprehensive Monitoring**: Structured logging and Prometheus metrics
- **🛠️ Dual Interface**: Both HTTP server and command-line tool interfaces
- **🚀 Production Ready**: Docker support with health checks and graceful shutdown

## 🎯 Available MCP Tools

### 1. `get_database_schema`
**Description**: Retrieve comprehensive schema information for a database including all tables and columns.

**Parameters**:
- `databaseName` (string, required): Name of the database file (without .db extension)

**Example Usage**:
```json
{
  "name": "get_database_schema",
  "arguments": {
    "databaseName": "chinook"
  }
}
```

### 2. `execute_query_natural_language`
**Description**: Execute natural language queries that are converted to SQL using AI and return human-readable results.

**Parameters**:
- `databaseName` (string, required): Name of the database file
- `query` (string, required): Natural language query to execute

**Example Usage**:
```json
{
  "name": "execute_query_natural_language",
  "arguments": {
    "databaseName": "chinook",
    "query": "Show me the top 5 artists by number of albums"
  }
}
```

### 3. `generate_ddl`
**Description**: Generate CREATE TABLE DDL statements for database tables.

**Parameters**:
- `databaseName` (string, required): Name of the database file
- `tableNames` (array, optional): List of specific table names to generate DDL for

**Example Usage**:
```json
{
  "name": "generate_ddl",
  "arguments": {
    "databaseName": "chinook",
    "tableNames": ["artists", "albums"]
  }
}
```

### 4. `analyze_database`
**Description**: Provide AI-powered analysis of database structure, relationships, and insights.

**Parameters**:
- `databaseName` (string, required): Name of the database file

**Example Usage**:
```json
{
  "name": "analyze_database",
  "arguments": {
    "databaseName": "chinook"
  }
}
```

## 🏗️ Architecture & Package Overview

### 📁 Project Structure
```
mcpdb/
├── cmd/
│   ├── server/           # 🌐 MCP HTTP Server Implementation
│   │   ├── main.go       # Server entry point & lifecycle management
│   │   └── server.go     # HTTP handlers & MCP protocol routing
│   └── tool/             # 🔧 CLI Tool Implementation  
│       ├── main.go       # CLI command definitions & parsing
│       └── tool.go       # Tool execution logic & MCP client
├── config/
│   └── config.go         # ⚙️ Configuration Management & Validation
├── database/
│   ├── connection.go     # 🔗 Multi-database Connection Pool Management
│   ├── query.go          # 📝 Query Generation & Execution Utilities
│   └── schema.go         # 🔍 Database Schema Introspection Service
├── llm/
│   └── gemini.go         # 🤖 Gemini AI Integration & Query Processing
├── mcp/
│   └── protocol.go       # 📡 MCP Protocol Types & Transport Layer
├── monitoring/
│   ├── logger.go         # 📊 Structured Logging with Context
│   ├── metrics.go        # 📈 Prometheus Metrics Collection
│   └── middleware.go     # 🔀 HTTP Middleware (Logging, Metrics, CORS)
├── secrets/
│   └── secrets.go        # 🔐 Google Secret Manager Integration
├── test/
│   ├── data/             # 🗃️ Test databases and sample data
│   │   └── chinook.db    # SQLite sample database
│   └── queries/          # 📋 Sample SQL queries for testing
├── config.yaml           # 📄 Main Configuration File
└── Dockerfile             # 🐳 Container Build Configuration
```

### 🔄 Data Flow Architecture

```mermaid
graph TB
    Client[MCP Client] -->|MCP Request| Server[HTTP Server]
    Server --> Router[MCP Protocol Router]
    Router --> Tools{Tool Selection}
    
    Tools -->|get_schema| Schema[Schema Service]
    Tools -->|query_nl| NL[Natural Language Query]
    Tools -->|generate_ddl| DDL[DDL Generator]
    Tools -->|analyze_db| Analyze[AI Analysis]
    
    Schema --> DB[(Database)]
    NL --> AI[Gemini AI]
    AI --> DB
    DDL --> DB
    Analyze --> AI
    
    DB --> Pool[Connection Pool]
    Pool --> SQLite[(SQLite)]
    Pool --> MySQL[(MySQL)]
    Pool --> Postgres[(PostgreSQL)]
    
    Server --> Monitor[Monitoring]
    Monitor --> Logs[Structured Logs]
    Monitor --> Metrics[Prometheus Metrics]
```

### 🧩 Core Components

#### **MCP Server (`cmd/server/`)**
- **Purpose**: HTTP-based MCP server that handles protocol requests
- **Key Features**: 
  - MCP 2024-11-05 protocol compliance
  - Tool routing and execution
  - Health checks and graceful shutdown
  - Metrics and logging middleware

#### **CLI Tool (`cmd/tool/`)**
- **Purpose**: Command-line interface for direct database interaction
- **Key Features**:
  - Interactive database querying
  - Schema exploration
  - Batch operations support
  - MCP-compatible client mode

#### **Database Layer (`database/`)**
- **Purpose**: Unified database abstraction with multi-engine support
- **Key Features**:
  - Connection pooling with configurable limits
  - Cross-database SQL dialect handling
  - Schema introspection across database types
  - Query optimization and result formatting

#### **LLM Integration (`llm/`)**
- **Purpose**: AI-powered database query generation and analysis
- **Key Features**:
  - Natural language to SQL conversion
  - Query optimization suggestions
  - Database schema analysis and insights
  - Context-aware response generation

#### **Configuration System (`config/`)**
- **Purpose**: Centralized configuration management
- **Key Features**:
  - YAML-based configuration with validation
  - Environment variable override support
  - Runtime configuration updates
  - Secure credential handling

#### **Secret Management (`secrets/`)**
- **Purpose**: Secure credential management with Google Secret Manager
- **Key Features**:
  - Automatic Google Secret Manager integration
  - Environment variable fallback for local development
  - Secure API key retrieval and management
  - GCP service account authentication

## 📋 Requirements

- Go 1.21 or higher
- Database servers (MySQL/PostgreSQL) if using non-SQLite databases
- Gemini API key (optional, for AI features)

## ⚙️ Configuration

### Database Configuration

Configure databases in `config.yaml`:

#### SQLite (File-based)
```yaml
databases:
  default_path: "./db"
  connection_pool:
    max_open_conns: 10
    max_idle_conns: 5
    conn_max_lifetime: "1h"
  databases:
    chinook:
      type: "sqlite"
      path: "./db/chinook.db"
```

#### MySQL (Network)
```yaml
databases:
  databases:
    production_mysql:
      type: "mysql"
      host: "localhost"
      port: 3306
      username: "dbuser"
      password: "dbpass"
      database: "myapp"
```

#### PostgreSQL (Network)
```yaml
databases:
  databases:
    analytics_postgres:
      type: "postgres"
      host: "localhost"
      port: 5432
      username: "analyst"
      password: "secret"
      database: "analytics"
      sslmode: "require"  # disable, require, verify-ca, verify-full
```

### AI Integration

#### Using Google Secret Manager (Recommended for Production)
The application automatically integrates with Google Secret Manager for secure API key management. When running in Google Cloud Platform (GCP), the application will automatically retrieve the Gemini API key from Secret Manager.

**Setup in Google Cloud**:
1. Create a secret in Google Secret Manager:
   ```bash
   gcloud secrets create gemini-api-key --replication-policy="automatic"
   echo -n "your-actual-api-key" | gcloud secrets versions add gemini-api-key --data-file=-
   ```

2. Grant access to your service account:
   ```bash
   gcloud secrets add-iam-policy-binding gemini-api-key \
     --member="serviceAccount:your-service-account@your-project.iam.gserviceaccount.com" \
     --role="roles/secretmanager.secretAccessor"
   ```

3. Configure your application to run with the appropriate service account or set the `GOOGLE_CLOUD_PROJECT` environment variable.

**Configuration**:
```yaml
gemini:
  # Leave empty to use Secret Manager or environment variable
  api_key: ""
  model: "gemini-2.5-flash"
  timeout: "30s"
```

#### Using Environment Variables (Development/Testing)
For local development or when not running in GCP, you can use environment variables:

```bash
export GEMINI_API_KEY="your-gemini-api-key"
```

```yaml
gemini:
  # Will be loaded from GEMINI_API_KEY environment variable
  api_key: ""
  model: "gemini-2.5-flash"
  timeout: "30s"
```

#### Direct Configuration (Not Recommended for Production)
```yaml
gemini:
  api_key: "your-gemini-api-key"
  model: "gemini-2.5-flash"
  timeout: "30s"
```

### Server Configuration
```yaml
server:
  port: 8080
  host: "0.0.0.0"
  timeout:
    read: "30s"
    write: "30s"
    idle: "60s"

metrics:
  enabled: true
  port: 9090
  path: "/metrics"
```

## 🚀 Usage

### Running the MCP Server

```bash
# Build the server
go build -o mcpdb-server ./cmd/server

# Run with default config
./mcpdb-server

# Run with custom config
./mcpdb-server -config /path/to/config.yaml
```

### Using the CLI Tool

```bash
# Build the CLI tool
go build -o mcpdb-tool ./cmd/tool

# Show database schema
./mcpdb-tool schema --database chinook

# Execute natural language queries
./mcpdb-tool query "Show me all artists" --database chinook

# Analyze database structure with AI
./mcpdb-tool analyze --database chinook

# Run as MCP server (stdio mode)
./mcpdb-tool mcp-server
```

**Available CLI Commands**:
- `schema`: Display database schema information
- `query`: Execute natural language queries against the database  
- `analyze`: Get AI-powered database analysis
- `mcp-server`: Run in MCP server mode for stdio communication

### Docker Deployment

```bash
# Build and run with Docker
docker build -t mcpdb .
docker run -p 8080:8080 -v $(pwd)/config.yaml:/app/config.yaml mcpdb
```

### Kubernetes Deployment

```bash
# Apply Kubernetes manifests
kubectl apply -f k8s/
```

## 🔧 Development

### Building

```bash
# Install dependencies
go mod tidy

# Build both server and tool
make build

# Run tests
go test ./...

# Run with live reload (requires air)
air
```

### Project Dependencies

```go
require (
    github.com/go-sql-driver/mysql v1.7.1      // MySQL driver
    github.com/jmoiron/sqlx v1.3.5             // SQL extensions
    github.com/lib/pq v1.10.9                  // PostgreSQL driver
    github.com/mattn/go-sqlite3 v1.14.32       // SQLite driver
    github.com/google/generative-ai-go v0.8.0  // Gemini AI
    github.com/prometheus/client_golang v1.17.0 // Metrics
    github.com/spf13/cobra v1.8.0              // CLI framework
    gopkg.in/yaml.v3 v3.0.1                   // YAML parsing
)
```

## 🌟 MCP Protocol Integration

This server fully implements the **Model Context Protocol (MCP) 2024-11-05 specification**, providing:

- **🔧 Tool Execution**: Database query execution, schema inspection, DDL generation
- **🤖 AI-Enhanced Queries**: Natural language to SQL conversion with context
- **📊 Resource Discovery**: Dynamic database and table discovery
- **🔄 Streaming Results**: Efficient handling of large result sets
- **📡 Standard Compliance**: Full MCP protocol compatibility

### MCP Server Capabilities

```json
{
  "protocolVersion": "2024-11-05",
  "capabilities": {
    "tools": {
      "listChanged": false
    }
  },
  "serverInfo": {
    "name": "mcpdb",
    "version": "1.0.0"
  }
}
```

### Example MCP Client Integration

#### Python Client Example
```python
import asyncio
from mcp import ClientSession, StdioServerParameters
from mcp.client.stdio import stdio_client

async def main():
    server_params = StdioServerParameters(
        command="./mcpdb-tool",
        args=["mcp-server"]  # Run CLI tool in MCP mode
    )
    
    async with stdio_client(server_params) as (read, write):
        async with ClientSession(read, write) as session:
            # Initialize the session
            await session.initialize()
            
            # List available tools
            tools = await session.list_tools()
            print(f"Available tools: {[tool.name for tool in tools.tools]}")
            
            # Get database schema
            schema_result = await session.call_tool(
                "get_database_schema",
                arguments={"databaseName": "chinook"}
            )
            print("Schema:", schema_result.content[0].text)
            
            # Execute natural language query
            query_result = await session.call_tool(
                "execute_query_natural_language",
                arguments={
                    "databaseName": "chinook",
                    "query": "Show me the top 5 best-selling albums"
                }
            )
            print("Query Result:", query_result.content[0].text)

if __name__ == "__main__":
    asyncio.run(main())
```

#### HTTP Client Example
```bash
# Initialize MCP session
curl -X POST http://localhost:8080/ \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "initialize",
    "params": {
      "protocolVersion": "2024-11-05",
      "capabilities": {},
      "clientInfo": {
        "name": "example-client",
        "version": "1.0.0"
      }
    }
  }'

# List available tools
curl -X POST http://localhost:8080/ \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 2,
    "method": "tools/list"
  }'

# Execute a tool
curl -X POST http://localhost:8080/ \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 3,
    "method": "tools/call",
    "params": {
      "name": "execute_query_natural_language",
      "arguments": {
        "databaseName": "chinook",
        "query": "How many tracks are there in total?"
      }
    }
  }'
```

## 📊 Monitoring & Observability

### Prometheus Metrics

The server exposes comprehensive metrics at `/metrics` (default port 9090):

#### HTTP Metrics
- `http_requests_total`: Total HTTP requests by method, path, and status
- `http_request_duration_seconds`: Request duration histogram  
- `http_requests_in_flight`: Current in-flight HTTP requests

#### Database Metrics
- `database_operations_total`: Total database operations by type and status
- `database_operation_duration_seconds`: Database operation duration histogram
- `database_connections`: Active database connections by state

#### AI/LLM Metrics  
- `llm_requests_total`: Total LLM API requests by model and operation
- `llm_request_duration_seconds`: LLM request duration histogram
- `llm_tokens_total`: Total tokens processed by model

#### MCP Protocol Metrics
- `mcp_requests_total`: Total MCP protocol requests by method and tool
- `mcp_request_duration_seconds`: MCP request duration histogram  
- `mcp_tool_calls_total`: Total tool calls by tool name and status

#### System Metrics
- `build_info`: Build information with version labels
- `process_start_time_seconds`: Process start time

### Structured Logging

The application uses structured JSON logging with contextual information:

```json
{
  "timestamp": "2024-01-15T10:30:45Z",
  "level": "info", 
  "msg": "Database operation completed",
  "db_operation": "query",
  "db_name": "chinook",
  "duration_ms": 15,
  "service": "mcpdb",
  "version": "1.0.0",
  "request_id": "abc123"
}
```

### Health Checks

- **Main health**: `GET /health` - Application health status
- **Metrics health**: `GET /metrics-health` - Metrics server health status

## 🔒 Security Considerations

- Store database credentials securely (use environment variables)
- Enable SSL/TLS for database connections in production
- Implement proper network security for database access
- Regularly rotate API keys and database passwords
- Use read-only database users when possible

## 🤝 Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests for new functionality
5. Submit a pull request

## 📜 License

This project is licensed under the MIT License - see the LICENSE file for details.

## 🆘 Support

- **Documentation**: See the `/docs` directory for detailed guides
- **Issues**: Report bugs and feature requests via GitHub Issues
- **Discussions**: Join community discussions in GitHub Discussions