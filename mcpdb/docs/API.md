# MCPDB Cloud API Documentation

## Overview

The MCPDB Cloud API provides programmatic access to database management, query execution, and administrative functions. This RESTful API supports JSON for request and response payloads.

**Base URL:** `https://api.mcpdb.cloud/v1`

**Authentication:** Bearer token (JWT) required for all endpoints except authentication endpoints.

## Table of Contents

1. [Authentication](#authentication)
2. [Database Providers](#database-providers)
3. [Query Execution](#query-execution)
4. [Schema Management](#schema-management)
5. [Query History](#query-history)
6. [Backup & Restore](#backup--restore)
7. [User Management](#user-management)
8. [Billing & Subscriptions](#billing--subscriptions)
9. [System Monitoring](#system-monitoring)
10. [Error Handling](#error-handling)
11. [Rate Limiting](#rate-limiting)
12. [Webhooks](#webhooks)

## Authentication

### POST /auth/register

Register a new user account.

**Request Body:**
```json
{
  "username": "john_doe",
  "email": "john@example.com",
  "password": "secure_password_123",
  "first_name": "John",
  "last_name": "Doe"
}
```

**Response:**
```json
{
  "id": "user_abc123",
  "username": "john_doe",
  "email": "john@example.com",
  "first_name": "John",
  "last_name": "Doe",
  "role": "user",
  "is_active": true,
  "created_at": "2024-01-15T10:30:00Z"
}
```

### POST /auth/login

Authenticate and receive access tokens.

**Request Body:**
```json
{
  "username": "john_doe",
  "password": "secure_password_123",
  "remember_me": true
}
```

**Response:**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "rt_abc123def456",
  "expires_at": "2024-01-16T10:30:00Z",
  "user": {
    "id": "user_abc123",
    "username": "john_doe",
    "email": "john@example.com",
    "role": "user"
  }
}
```

### POST /auth/refresh

Refresh an access token using a refresh token.

**Request Body:**
```json
{
  "refresh_token": "rt_abc123def456"
}
```

**Response:** Same as login response

### POST /auth/logout

Invalidate current session.

**Headers:** `Authorization: Bearer <token>`

**Response:** `204 No Content`

## Database Providers

### GET /providers

List all database providers for the authenticated user.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "providers": [
    {
      "name": "postgres-main",
      "provider": "postgres",
      "database": "production",
      "status": "connected",
      "last_ping": "2024-01-15T10:25:00Z"
    }
  ]
}
```

### POST /providers

Add a new database provider.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "name": "mysql-analytics",
  "provider": "mysql",
  "connection_url": "mysql://user:pass@host:3306/database",
  "max_open_conns": 25,
  "max_idle_conns": 10
}
```

**Response:**
```json
{
  "message": "Provider added successfully",
  "provider": {
    "name": "mysql-analytics",
    "provider": "mysql",
    "database": "analytics",
    "status": "connected"
  }
}
```

### PUT /providers/{name}

Update an existing provider configuration.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "max_open_conns": 50,
  "connection_timeout": "30s"
}
```

### DELETE /providers/{name}

Remove a database provider.

**Headers:** `Authorization: Bearer <token>`

**Response:** `204 No Content`

### POST /providers/{name}/test

Test connection to a specific provider.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "status": "success",
  "response_time": "125ms",
  "message": "Connection successful"
}
```

## Query Execution

### POST /query

Execute a SQL query.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "provider": "postgres-main",
  "query": "SELECT * FROM users WHERE created_at > '2024-01-01'",
  "parameters": {},
  "timeout": "30s"
}
```

**Response:**
```json
{
  "columns": ["id", "username", "email", "created_at"],
  "rows": [
    {
      "id": 1,
      "username": "john_doe",
      "email": "john@example.com",
      "created_at": "2024-01-15T10:30:00Z"
    }
  ],
  "row_count": 1,
  "duration": "45ms",
  "query_id": "query_abc123"
}
```

### POST /query/natural

Execute a natural language query.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "provider": "postgres-main",
  "query": "Show me all users created this month",
  "context": "users table contains user information"
}
```

**Response:** Same format as SQL query response, plus:
```json
{
  "translated_sql": "SELECT * FROM users WHERE DATE_TRUNC('month', created_at) = DATE_TRUNC('month', CURRENT_DATE)",
  "confidence": 0.92
}
```

### GET /query/{query_id}

Get details about a specific query execution.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "id": "query_abc123",
  "provider": "postgres-main",
  "query": "SELECT * FROM users WHERE created_at > '2024-01-01'",
  "status": "completed",
  "duration": "45ms",
  "row_count": 1,
  "created_at": "2024-01-15T10:30:00Z"
}
```

### POST /query/batch

Execute multiple queries in a batch.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "provider": "postgres-main",
  "queries": [
    "SELECT COUNT(*) FROM users",
    "SELECT COUNT(*) FROM orders",
    "SELECT COUNT(*) FROM products"
  ],
  "atomic": true
}
```

**Response:**
```json
{
  "results": [
    {
      "query": "SELECT COUNT(*) FROM users",
      "rows": [{"count": 1250}],
      "duration": "12ms"
    }
  ],
  "batch_duration": "156ms",
  "success": true
}
```

## Schema Management

### GET /schema

Get database schema information.

**Headers:** `Authorization: Bearer <token>`

**Query Parameters:**
- `provider` (required): Provider name
- `include_data_types` (optional): Include column data types
- `include_constraints` (optional): Include table constraints

**Response:**
```json
{
  "provider": "postgres-main",
  "database": "production",
  "tables": [
    {
      "name": "users",
      "columns": [
        {
          "name": "id",
          "data_type": "integer",
          "is_nullable": false,
          "is_primary_key": true
        }
      ],
      "constraints": [
        {
          "name": "users_pkey",
          "type": "PRIMARY KEY",
          "columns": ["id"]
        }
      ]
    }
  ]
}
```

### GET /schema/{provider}/tables

List all tables for a specific provider.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "tables": ["users", "orders", "products", "categories"]
}
```

### GET /schema/{provider}/tables/{table}

Get detailed schema for a specific table.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "table": "users",
  "columns": [
    {
      "name": "id",
      "data_type": "integer",
      "is_nullable": false,
      "default_value": "nextval('users_id_seq'::regclass)",
      "is_primary_key": true
    }
  ],
  "indexes": [
    {
      "name": "users_pkey",
      "columns": ["id"],
      "is_unique": true,
      "is_primary": true
    }
  ],
  "row_count_estimate": 1250
}
```

### POST /schema/{provider}/ddl

Generate DDL for specified tables.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "tables": ["users", "orders"],
  "include_data": false,
  "include_indexes": true
}
```

**Response:**
```json
{
  "ddl": "CREATE TABLE users (...); CREATE TABLE orders (...);"
}
```

## Query History

### GET /history

Get query history for the authenticated user.

**Headers:** `Authorization: Bearer <token>`

**Query Parameters:**
- `provider` (optional): Filter by provider
- `limit` (optional): Number of results (default: 50, max: 200)
- `offset` (optional): Pagination offset
- `success` (optional): Filter by success status (true/false)
- `from_date` (optional): Filter from date (ISO 8601)
- `to_date` (optional): Filter to date (ISO 8601)

**Response:**
```json
{
  "history": [
    {
      "id": "history_abc123",
      "query": "SELECT * FROM users",
      "provider": "postgres-main",
      "success": true,
      "duration": "45ms",
      "rows_returned": 1250,
      "timestamp": "2024-01-15T10:30:00Z"
    }
  ],
  "total": 1,
  "limit": 50,
  "offset": 0
}
```

### GET /history/{id}

Get details for a specific history entry.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "id": "history_abc123",
  "query": "SELECT * FROM users WHERE created_at > $1",
  "provider": "postgres-main",
  "parameters": {"$1": "2024-01-01"},
  "success": true,
  "duration": "45ms",
  "rows_returned": 1250,
  "timestamp": "2024-01-15T10:30:00Z",
  "error": null
}
```

### DELETE /history

Clear query history for the authenticated user.

**Headers:** `Authorization: Bearer <token>`

**Response:** `204 No Content`

## Favorites

### GET /favorites

Get favorite queries for the authenticated user.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "favorites": [
    {
      "id": "fav_abc123",
      "name": "Daily User Count",
      "query": "SELECT COUNT(*) FROM users WHERE DATE(created_at) = CURRENT_DATE",
      "provider": "postgres-main",
      "usage_count": 15,
      "last_used": "2024-01-15T10:30:00Z"
    }
  ]
}
```

### POST /favorites

Add a query to favorites.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "name": "Monthly Revenue",
  "query": "SELECT SUM(amount) FROM orders WHERE DATE_TRUNC('month', created_at) = DATE_TRUNC('month', CURRENT_DATE)",
  "provider": "postgres-main",
  "description": "Calculate revenue for current month"
}
```

**Response:**
```json
{
  "id": "fav_def456",
  "message": "Favorite added successfully"
}
```

### PUT /favorites/{id}

Update a favorite query.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "name": "Updated Query Name",
  "description": "Updated description"
}
```

### DELETE /favorites/{id}

Remove a favorite query.

**Headers:** `Authorization: Bearer <token>`

**Response:** `204 No Content`

### POST /favorites/{id}/execute

Execute a favorite query.

**Headers:** `Authorization: Bearer <token>`

**Response:** Same as query execution response

## Backup & Restore

### GET /backups

List available backups.

**Headers:** `Authorization: Bearer <token>`

**Query Parameters:**
- `provider` (optional): Filter by provider
- `limit` (optional): Number of results

**Response:**
```json
{
  "backups": [
    {
      "id": "backup_abc123",
      "provider": "postgres-main",
      "database": "production",
      "type": "full",
      "size": 1048576,
      "compressed_size": 524288,
      "created_at": "2024-01-15T02:00:00Z",
      "status": "completed"
    }
  ]
}
```

### POST /backups

Create a new backup.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "provider": "postgres-main",
  "type": "full",
  "description": "Monthly backup",
  "compression": true,
  "include_data": true,
  "include_schema": true
}
```

**Response:**
```json
{
  "id": "backup_def456",
  "message": "Backup started successfully",
  "estimated_duration": "15m"
}
```

### GET /backups/{id}

Get backup details and status.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "id": "backup_abc123",
  "provider": "postgres-main",
  "status": "completed",
  "progress": 100,
  "size": 1048576,
  "tables_backed_up": 15,
  "records_backed_up": 125000,
  "created_at": "2024-01-15T02:00:00Z",
  "completed_at": "2024-01-15T02:12:30Z"
}
```

### POST /backups/{id}/restore

Restore from a backup.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "target_provider": "postgres-staging",
  "restore_data": true,
  "restore_schema": true,
  "drop_existing": false
}
```

**Response:**
```json
{
  "restore_id": "restore_abc123",
  "message": "Restore started successfully"
}
```

### DELETE /backups/{id}

Delete a backup.

**Headers:** `Authorization: Bearer <token>`

**Response:** `204 No Content`

## User Management

*Admin-only endpoints*

### GET /admin/users

List all users.

**Headers:** `Authorization: Bearer <admin_token>`

**Query Parameters:**
- `role` (optional): Filter by role
- `active` (optional): Filter by active status
- `limit` (optional): Number of results
- `offset` (optional): Pagination offset

**Response:**
```json
{
  "users": [
    {
      "id": "user_abc123",
      "username": "john_doe",
      "email": "john@example.com",
      "role": "user",
      "is_active": true,
      "last_login": "2024-01-15T10:30:00Z",
      "created_at": "2024-01-10T15:20:00Z"
    }
  ],
  "total": 1,
  "limit": 50,
  "offset": 0
}
```

### POST /admin/users

Create a new user.

**Headers:** `Authorization: Bearer <admin_token>`

**Request Body:**
```json
{
  "username": "new_user",
  "email": "newuser@example.com",
  "password": "temp_password_123",
  "role": "user",
  "is_active": true
}
```

### PUT /admin/users/{id}

Update a user.

**Headers:** `Authorization: Bearer <admin_token>`

**Request Body:**
```json
{
  "role": "manager",
  "is_active": false
}
```

### DELETE /admin/users/{id}

Delete a user.

**Headers:** `Authorization: Bearer <admin_token>`

**Response:** `204 No Content`

## Billing & Subscriptions

### GET /billing/plans

Get available subscription plans.

**Response:**
```json
{
  "plans": [
    {
      "id": "pro",
      "name": "Professional",
      "price": 2900,
      "interval": "month",
      "features": ["query_history", "backup_restore", "performance_monitoring"],
      "max_providers": 10,
      "max_queries": 10000
    }
  ]
}
```

### GET /billing/subscription

Get current user's subscription.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "subscription": {
    "id": "sub_abc123",
    "plan_id": "pro",
    "status": "active",
    "current_period_start": "2024-01-01T00:00:00Z",
    "current_period_end": "2024-02-01T00:00:00Z",
    "usage": {
      "queries_this_period": 1250,
      "providers_connected": 3
    }
  },
  "plan": {
    "name": "Professional",
    "price": 2900,
    "max_providers": 10
  }
}
```

### POST /billing/subscription

Create or update a subscription.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "plan_id": "pro",
  "payment_method": "pm_abc123"
}
```

### DELETE /billing/subscription

Cancel current subscription.

**Headers:** `Authorization: Bearer <token>`

**Request Body:**
```json
{
  "immediate": false
}
```

### GET /billing/invoices

Get billing history.

**Headers:** `Authorization: Bearer <token>`

**Response:**
```json
{
  "invoices": [
    {
      "id": "inv_abc123",
      "amount": 2900,
      "status": "paid",
      "period_start": "2024-01-01T00:00:00Z",
      "period_end": "2024-02-01T00:00:00Z",
      "paid_at": "2024-01-01T10:30:00Z"
    }
  ]
}
```

## System Monitoring

### GET /health

System health check (no authentication required).

**Response:**
```json
{
  "status": "healthy",
  "timestamp": "2024-01-15T10:30:00Z",
  "version": "1.0.0",
  "components": {
    "database": "healthy",
    "cache": "healthy",
    "queue": "healthy"
  }
}
```

### GET /metrics

Get system metrics.

**Headers:** `Authorization: Bearer <admin_token>`

**Response:**
```json
{
  "queries_per_minute": 45,
  "average_response_time": "125ms",
  "cache_hit_rate": 0.87,
  "active_connections": 42,
  "error_rate": 0.002,
  "uptime_seconds": 86400
}
```

## Error Handling

All API endpoints use consistent error response format:

```json
{
  "error": {
    "code": "INVALID_CREDENTIALS",
    "message": "The provided credentials are invalid",
    "details": "Username or password is incorrect",
    "suggestions": [
      "Double-check your username and password",
      "Verify your account is not locked"
    ],
    "timestamp": "2024-01-15T10:30:00Z"
  }
}
```

### HTTP Status Codes

- `200` - Success
- `201` - Created
- `204` - No Content
- `400` - Bad Request
- `401` - Unauthorized
- `403` - Forbidden
- `404` - Not Found
- `409` - Conflict
- `429` - Too Many Requests
- `500` - Internal Server Error
- `503` - Service Unavailable

### Common Error Codes

- `INVALID_CREDENTIALS` - Authentication failed
- `INSUFFICIENT_PERMISSIONS` - Authorization failed
- `RESOURCE_NOT_FOUND` - Requested resource doesn't exist
- `VALIDATION_ERROR` - Request validation failed
- `RATE_LIMIT_EXCEEDED` - Too many requests
- `SUBSCRIPTION_REQUIRED` - Feature requires paid subscription
- `USAGE_LIMIT_EXCEEDED` - Usage limits reached
- `PROVIDER_CONNECTION_ERROR` - Database connection failed

## Rate Limiting

API requests are rate-limited based on subscription plan:

- **Free Plan**: 100 requests/minute
- **Professional**: 1,000 requests/minute  
- **Enterprise**: 10,000 requests/minute

Rate limit headers are included in responses:

```
X-RateLimit-Limit: 1000
X-RateLimit-Remaining: 999
X-RateLimit-Reset: 1642248000
```

## Webhooks

MCPDB can send webhooks for various events. Configure webhook URLs in your account settings.

### Events

- `query.completed` - Query execution completed
- `backup.completed` - Backup operation completed
- `subscription.updated` - Subscription changed
- `user.created` - New user registered

### Webhook Payload

```json
{
  "event": "query.completed",
  "timestamp": "2024-01-15T10:30:00Z",
  "data": {
    "query_id": "query_abc123",
    "provider": "postgres-main",
    "success": true,
    "duration": "45ms"
  },
  "account_id": "acc_abc123"
}
```

### Webhook Verification

Webhooks include an `X-MCPDB-Signature` header for verification:

```javascript
const crypto = require('crypto');
const signature = req.headers['x-mcpdb-signature'];
const payload = req.body;
const secret = 'your_webhook_secret';

const expectedSignature = crypto
  .createHmac('sha256', secret)
  .update(payload, 'utf8')
  .digest('hex');

if (signature === expectedSignature) {
  // Webhook is authentic
}
```

## SDKs and Examples

Official SDKs are available for:

- **JavaScript/Node.js**: `npm install @mcpdb/client`
- **Python**: `pip install mcpdb-client`
- **Go**: `go get github.com/mcpdb/go-client`
- **Java**: Available on Maven Central

### JavaScript Example

```javascript
import { MCPDBClient } from '@mcpdb/client';

const client = new MCPDBClient({
  apiKey: 'your_api_key',
  baseURL: 'https://api.mcpdb.cloud/v1'
});

// Execute a query
const result = await client.query.execute({
  provider: 'postgres-main',
  query: 'SELECT COUNT(*) FROM users'
});

console.log(result.rows[0].count);
```

### Python Example

```python
from mcpdb import Client

client = Client(api_key='your_api_key')

# Execute a query
result = client.query.execute(
    provider='postgres-main',
    query='SELECT COUNT(*) FROM users'
)

print(result.rows[0]['count'])
```

## Support

- **Documentation**: https://docs.mcpdb.cloud
- **API Status**: https://status.mcpdb.cloud  
- **Support Email**: support@mcpdb.cloud
- **Community**: https://community.mcpdb.cloud