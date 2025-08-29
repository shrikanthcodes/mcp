# MCPDB Code Examples

This directory contains comprehensive examples demonstrating how to use MCPDB across different programming languages and use cases.

## Directory Structure

```
examples/
├── javascript/          # JavaScript/Node.js examples
├── python/              # Python examples
├── go/                  # Go examples
├── java/                # Java examples
├── curl/                # cURL examples
├── postman/             # Postman collection
├── docker/              # Docker deployment examples
├── k8s/                 # Kubernetes deployment examples
└── integration/         # Integration examples
```

## Quick Start Examples

### 1. Basic Query Execution

**JavaScript:**
```javascript
const { MCPDBClient } = require('@mcpdb/client');

const client = new MCPDBClient({
  apiKey: process.env.MCPDB_API_KEY,
  baseURL: 'https://api.mcpdb.cloud/v1'
});

async function getUserCount() {
  const result = await client.query.execute({
    provider: 'postgres-main',
    query: 'SELECT COUNT(*) as user_count FROM users'
  });
  
  return result.rows[0].user_count;
}
```

**Python:**
```python
from mcpdb import Client
import os

client = Client(api_key=os.getenv('MCPDB_API_KEY'))

def get_user_count():
    result = client.query.execute(
        provider='postgres-main',
        query='SELECT COUNT(*) as user_count FROM users'
    )
    return result.rows[0]['user_count']
```

**cURL:**
```bash
curl -X POST https://api.mcpdb.cloud/v1/query \
  -H "Authorization: Bearer $MCPDB_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "provider": "postgres-main",
    "query": "SELECT COUNT(*) as user_count FROM users"
  }'
```

### 2. Natural Language Query

```javascript
const result = await client.query.natural({
  provider: 'postgres-main',
  query: 'Show me all users created this month',
  context: 'Users table contains user registration data'
});

console.log('Translated SQL:', result.translated_sql);
console.log('Results:', result.rows);
```

### 3. Managing Database Providers

```python
# Add a new provider
client.providers.create({
    'name': 'analytics-db',
    'provider': 'mysql',
    'connection_url': 'mysql://user:pass@host:3306/analytics',
    'max_open_conns': 25
})

# List all providers
providers = client.providers.list()
for provider in providers:
    print(f"{provider['name']}: {provider['status']}")
```

### 4. Working with Query History

```javascript
// Get recent query history
const history = await client.history.list({
  limit: 10,
  provider: 'postgres-main'
});

// Add query to favorites
await client.favorites.create({
  name: 'Daily Active Users',
  query: 'SELECT COUNT(DISTINCT user_id) FROM user_activity WHERE DATE(created_at) = CURRENT_DATE',
  provider: 'postgres-main'
});

// Execute a favorite query
const favorite = await client.favorites.get('fav_abc123');
const result = await client.favorites.execute(favorite.id);
```

### 5. Backup Management

```go
package main

import (
    "context"
    "fmt"
    "github.com/mcpdb/go-client"
)

func main() {
    client := mcpdb.NewClient("your-api-key")
    ctx := context.Background()
    
    // Create a backup
    backup, err := client.Backups.Create(ctx, &mcpdb.BackupRequest{
        Provider:    "postgres-main",
        Type:        "full",
        Description: "Weekly backup",
        Compression: true,
    })
    if err != nil {
        panic(err)
    }
    
    fmt.Printf("Backup created: %s\n", backup.ID)
    
    // Monitor backup progress
    for {
        status, err := client.Backups.Get(ctx, backup.ID)
        if err != nil {
            panic(err)
        }
        
        fmt.Printf("Progress: %d%%\n", status.Progress)
        
        if status.Status == "completed" {
            break
        }
        
        time.Sleep(5 * time.Second)
    }
}
```

## Advanced Examples

### Multi-Provider Query Aggregation

```javascript
async function getAggregatedStats() {
  const providers = ['postgres-users', 'mysql-orders', 'mongo-analytics'];
  const queries = [
    'SELECT COUNT(*) as count FROM users',
    'SELECT COUNT(*) as count FROM orders', 
    'db.events.countDocuments({})'
  ];
  
  const results = await Promise.all(
    providers.map((provider, index) => 
      client.query.execute({
        provider,
        query: queries[index]
      })
    )
  );
  
  return {
    users: results[0].rows[0].count,
    orders: results[1].rows[0].count,
    events: results[2].rows[0].count
  };
}
```

### Batch Query Processing

```python
def process_daily_reports():
    queries = [
        "SELECT COUNT(*) as new_users FROM users WHERE DATE(created_at) = CURRENT_DATE",
        "SELECT SUM(amount) as revenue FROM orders WHERE DATE(created_at) = CURRENT_DATE", 
        "SELECT COUNT(*) as active_sessions FROM user_sessions WHERE is_active = true"
    ]
    
    # Execute queries in batch for better performance
    results = client.query.batch({
        'provider': 'postgres-main',
        'queries': queries,
        'atomic': False  # Don't require all to succeed
    })
    
    report = {
        'new_users': results[0]['rows'][0]['new_users'],
        'revenue': results[1]['rows'][0]['revenue'],
        'active_sessions': results[2]['rows'][0]['active_sessions']
    }
    
    return report
```

### Error Handling and Retries

```javascript
const { MCPDBError, RetryableError } = require('@mcpdb/client');

async function executeWithRetry(query, maxRetries = 3) {
  for (let attempt = 1; attempt <= maxRetries; attempt++) {
    try {
      return await client.query.execute(query);
    } catch (error) {
      if (error instanceof RetryableError && attempt < maxRetries) {
        console.log(`Attempt ${attempt} failed, retrying...`);
        await new Promise(resolve => setTimeout(resolve, 1000 * attempt));
        continue;
      }
      
      if (error instanceof MCPDBError) {
        console.error('MCPDB Error:', error.code, error.message);
        console.log('Suggestions:', error.suggestions);
      }
      
      throw error;
    }
  }
}
```

### Real-time Query Monitoring

```python
import asyncio
from mcpdb.websocket import MCPDBWebSocket

async def monitor_queries():
    ws = MCPDBWebSocket(api_key='your-api-key')
    
    async def on_query_complete(event):
        print(f"Query completed: {event['data']['query_id']}")
        print(f"Duration: {event['data']['duration']}")
        print(f"Success: {event['data']['success']}")
    
    async def on_error(error):
        print(f"WebSocket error: {error}")
    
    # Subscribe to query completion events
    await ws.subscribe('query.completed', on_query_complete)
    await ws.on_error(on_error)
    
    # Keep connection alive
    await ws.listen()

# Run the monitor
asyncio.run(monitor_queries())
```

### Schema Analysis and Documentation

```go
func generateSchemaDocumentation(client *mcpdb.Client, provider string) error {
    ctx := context.Background()
    
    // Get all tables
    tables, err := client.Schema.ListTables(ctx, provider)
    if err != nil {
        return err
    }
    
    var docs []string
    docs = append(docs, "# Database Schema Documentation\n")
    
    for _, tableName := range tables {
        // Get detailed table schema
        table, err := client.Schema.GetTable(ctx, provider, tableName)
        if err != nil {
            continue
        }
        
        docs = append(docs, fmt.Sprintf("## Table: %s\n", tableName))
        docs = append(docs, "| Column | Type | Nullable | Key |\n")
        docs = append(docs, "|--------|------|----------|-----|\n")
        
        for _, col := range table.Columns {
            key := ""
            if col.IsPrimaryKey {
                key = "PK"
            }
            
            nullable := "NO"
            if col.IsNullable {
                nullable = "YES"
            }
            
            docs = append(docs, fmt.Sprintf("| %s | %s | %s | %s |\n", 
                col.Name, col.DataType, nullable, key))
        }
        
        docs = append(docs, "\n")
    }
    
    // Write to file
    return os.WriteFile("schema-docs.md", []byte(strings.Join(docs, "")), 0644)
}
```

## Integration Examples

### Express.js API Integration

```javascript
const express = require('express');
const { MCPDBClient } = require('@mcpdb/client');

const app = express();
const mcpdb = new MCPDBClient({ apiKey: process.env.MCPDB_API_KEY });

app.use(express.json());

// Middleware for MCPDB authentication
const requireMCPDBAuth = async (req, res, next) => {
  try {
    const token = req.headers.authorization?.replace('Bearer ', '');
    const user = await mcpdb.auth.validate(token);
    req.user = user;
    next();
  } catch (error) {
    res.status(401).json({ error: 'Unauthorized' });
  }
};

// API endpoint for executing queries
app.post('/api/query', requireMCPDBAuth, async (req, res) => {
  try {
    const { provider, query } = req.body;
    
    // Check if user has access to the provider
    const hasAccess = await mcpdb.providers.checkAccess(req.user.id, provider);
    if (!hasAccess) {
      return res.status(403).json({ error: 'Access denied to provider' });
    }
    
    const result = await mcpdb.query.execute({ provider, query });
    res.json(result);
  } catch (error) {
    res.status(500).json({ error: error.message });
  }
});

app.listen(3000, () => {
  console.log('API server running on port 3000');
});
```

### Django Integration

```python
from django.http import JsonResponse
from django.views.decorators.csrf import csrf_exempt
from django.utils.decorators import method_decorator
from django.views import View
import json
from mcpdb import Client

class QueryExecutorView(View):
    def __init__(self):
        self.mcpdb = Client(api_key=settings.MCPDB_API_KEY)
    
    @method_decorator(csrf_exempt)
    def dispatch(self, *args, **kwargs):
        return super().dispatch(*args, **kwargs)
    
    def post(self, request):
        try:
            data = json.loads(request.body)
            provider = data.get('provider')
            query = data.get('query')
            
            if not provider or not query:
                return JsonResponse({
                    'error': 'Provider and query are required'
                }, status=400)
            
            # Execute query through MCPDB
            result = self.mcpdb.query.execute(
                provider=provider,
                query=query
            )
            
            return JsonResponse(result.__dict__)
            
        except Exception as e:
            return JsonResponse({
                'error': str(e)
            }, status=500)
```

### React Dashboard Component

```jsx
import React, { useState, useEffect } from 'react';
import { MCPDBClient } from '@mcpdb/client';

const QueryDashboard = () => {
  const [client] = useState(() => new MCPDBClient({ 
    apiKey: process.env.REACT_APP_MCPDB_API_KEY 
  }));
  const [providers, setProviders] = useState([]);
  const [query, setQuery] = useState('');
  const [results, setResults] = useState(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    loadProviders();
  }, []);

  const loadProviders = async () => {
    try {
      const providerList = await client.providers.list();
      setProviders(providerList);
    } catch (error) {
      console.error('Failed to load providers:', error);
    }
  };

  const executeQuery = async () => {
    if (!query.trim()) return;

    setLoading(true);
    try {
      const result = await client.query.execute({
        provider: providers[0]?.name,
        query: query
      });
      setResults(result);
    } catch (error) {
      console.error('Query failed:', error);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="query-dashboard">
      <div className="query-input">
        <textarea
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Enter your SQL query here..."
          rows={4}
        />
        <button onClick={executeQuery} disabled={loading}>
          {loading ? 'Executing...' : 'Execute Query'}
        </button>
      </div>

      {results && (
        <div className="query-results">
          <h3>Results ({results.row_count} rows)</h3>
          <table>
            <thead>
              <tr>
                {results.columns.map(col => (
                  <th key={col}>{col}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {results.rows.map((row, index) => (
                <tr key={index}>
                  {results.columns.map(col => (
                    <td key={col}>{row[col]}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
};

export default QueryDashboard;
```

## Best Practices

### 1. Connection Management
```javascript
// Good: Reuse client instance
const client = new MCPDBClient({ apiKey: 'your-key' });

// Bad: Creating new clients for each request
function badExample() {
  const client = new MCPDBClient({ apiKey: 'your-key' });
  return client.query.execute({ ... });
}
```

### 2. Error Handling
```python
try:
    result = client.query.execute(
        provider='postgres-main',
        query='SELECT * FROM users'
    )
except mcpdb.ValidationError as e:
    # Handle validation errors (4xx)
    print(f"Validation error: {e.message}")
except mcpdb.RateLimitError as e:
    # Handle rate limiting
    print(f"Rate limited. Retry after: {e.retry_after}")
except mcpdb.MCPDBError as e:
    # Handle other MCPDB errors
    print(f"MCPDB error: {e.code} - {e.message}")
except Exception as e:
    # Handle unexpected errors
    print(f"Unexpected error: {e}")
```

### 3. Security
```javascript
// Store API keys securely
const client = new MCPDBClient({
  apiKey: process.env.MCPDB_API_KEY, // From environment variable
  baseURL: process.env.MCPDB_BASE_URL || 'https://api.mcpdb.cloud/v1'
});

// Validate user permissions before executing queries
async function executeUserQuery(userId, provider, query) {
  // Check user permissions
  const canExecute = await checkUserPermissions(userId, provider);
  if (!canExecute) {
    throw new Error('Insufficient permissions');
  }
  
  // Sanitize query if needed
  const sanitizedQuery = sanitizeQuery(query);
  
  return await client.query.execute({
    provider,
    query: sanitizedQuery
  });
}
```

### 4. Performance Optimization
```go
// Use connection pooling
client := mcpdb.NewClient("your-api-key", mcpdb.WithConnectionPool(25))

// Batch similar operations
queries := []string{
    "SELECT COUNT(*) FROM users",
    "SELECT COUNT(*) FROM orders", 
    "SELECT COUNT(*) FROM products",
}

results, err := client.Query.Batch(ctx, &mcpdb.BatchRequest{
    Provider: "postgres-main",
    Queries:  queries,
    Atomic:   false,
})
```

## Testing Examples

### Unit Testing with Mock Client

```javascript
// __tests__/query-service.test.js
const { jest } = require('@jest/globals');
const QueryService = require('../src/query-service');

// Mock the MCPDB client
jest.mock('@mcpdb/client');
const { MCPDBClient } = require('@mcpdb/client');

describe('QueryService', () => {
  let queryService;
  let mockClient;

  beforeEach(() => {
    mockClient = {
      query: {
        execute: jest.fn()
      }
    };
    MCPDBClient.mockReturnValue(mockClient);
    queryService = new QueryService();
  });

  test('should execute query and return results', async () => {
    const mockResult = {
      columns: ['id', 'name'],
      rows: [{ id: 1, name: 'John' }],
      row_count: 1
    };

    mockClient.query.execute.mockResolvedValue(mockResult);

    const result = await queryService.getUserById(1);

    expect(mockClient.query.execute).toHaveBeenCalledWith({
      provider: 'postgres-main',
      query: 'SELECT * FROM users WHERE id = $1',
      parameters: { $1: 1 }
    });

    expect(result).toEqual(mockResult);
  });
});
```

### Integration Testing

```python
# tests/integration/test_mcpdb_integration.py
import unittest
import os
from mcpdb import Client

class MCPDBIntegrationTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.client = Client(
            api_key=os.getenv('MCPDB_TEST_API_KEY'),
            base_url=os.getenv('MCPDB_TEST_URL', 'https://api-test.mcpdb.cloud/v1')
        )

    def test_provider_lifecycle(self):
        # Test adding a provider
        provider_config = {
            'name': 'test-sqlite',
            'provider': 'sqlite',
            'connection_url': ':memory:',
        }
        
        self.client.providers.create(provider_config)
        
        # Test listing providers
        providers = self.client.providers.list()
        self.assertIn('test-sqlite', [p['name'] for p in providers])
        
        # Test removing provider
        self.client.providers.delete('test-sqlite')
        
        providers = self.client.providers.list()
        self.assertNotIn('test-sqlite', [p['name'] for p in providers])

if __name__ == '__main__':
    unittest.main()
```

## Contributing

To add new examples:

1. Create a new file in the appropriate language directory
2. Include comprehensive comments explaining the code
3. Add error handling and best practices
4. Include a README.md in each language directory
5. Update this main README.md with links to your example

## Support

If you have questions about these examples or need help implementing MCPDB in your project:

- Check the [API Documentation](../API.md)
- Visit our [Community Forum](https://community.mcpdb.cloud)
- Contact support at support@mcpdb.cloud