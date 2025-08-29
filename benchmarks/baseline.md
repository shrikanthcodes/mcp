# MCPDB Baseline Latency

Record p50/p95 connect + query latency from golden summaries.

Date: 2025-08-29

| Provider       | Connect P50 (μs) | Connect P95 (μs) | Query P50 (μs) | Query P95 (μs) | Notes |
| -------------- | ---------------- | ---------------- | -------------- | -------------- | ----- |
| sqlite         | 92               | 152              | 188            | 537            | Local file database |
| postgres       | 2,840            | 5,122            | 1,142          | 3,067          | Docker container |
| mysql          | 397              | 890              | 512            | 1,485          | Docker container |
| sqlserver      | 5,924            | 90,360           | 1,882          | 24,730         | Docker container |

Sources
- SQLite: `../testdata/golden/sqlite/summary.json`
- Postgres: `../testdata/golden/postgres/summary.json`
- MySQL: `../testdata/golden/mysql/summary.json`
- SQL Server: `../mcpdb/docs/examples/golden/summary.json`

