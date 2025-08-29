# MCPDB Baseline: Multi‑DB Prep & Golden Fixtures

This checklist gets you to a baseline across SQLite, Postgres, and MySQL with:
- Structured logs (with request IDs)
- Prometheus metrics (`/metrics`) labeled by provider
- Golden fixtures per provider (same canonical Chinook queries)
- Baseline p50/p95 latency recorded

Keep this open and check items off as you go. Commands assume repo root.

---

## 0) Repo Prep & Tag

- [ ] Git tag baseline: `git tag -a v0-refactor-baseline -m "pre-refactor"`
- [ ] Push tag: `git push --tags`

DoD: Tag exists in `git tag --list` and remote.

---

## 1) Structured Logging (request IDs)

Repo already has structured logging via `slog` and injects a `request_id` in HTTP middleware:
- `mcpdb/monitoring/logger.go:82`
- `mcpdb/monitoring/middleware.go:35`

Actions
- [ ] Ensure log format is JSON: `logging.format: "json"` in `mcpdb/config.yaml:90`
- [ ] Ensure service name/version populated for log fields (already defaults from `service` block)
- [ ] If you have any custom handlers/routes, wrap them with `HTTPMiddleware` so request IDs flow into logs

DoD: When you hit any HTTP endpoint, logs include `request_id`, `service`, `version`.

---

## 2) Metrics (`/metrics`) with provider labels

Repo already exposes Prometheus metrics via `monitoring.Metrics` and labels DB ops with `operation`, `database`, `status`, `service`.

Actions
- [ ] Ensure metrics are enabled in `mcpdb/config.yaml` under `metrics.enabled: true`
- [ ] Run server locally and verify metrics endpoint
  - Build: `make -C mcpdb build-server`
  - Run: `./mcpdb/bin/mcpdb-server`
  - Verify: `curl -s localhost:9090/metrics | head -n 20`
- [ ] Trigger at least one DB operation (schema read or simple query) so metrics include labels

DoD: `/metrics` includes lines like `database_operations_total{operation="get_schema",database="chinook",...}`.

---

## 3) Databases: local, free, reproducible (Docker)

You already have SQLite + Chinook (`mcpdb/test/data/chinook.db`). For Postgres + MySQL we’ll run containers and load Chinook scripts.

Actions
- [ ] Install Docker Desktop if not already installed
- [ ] Bring up Postgres + MySQL:
  - `docker compose -f benchmarks/docker-compose.baseline.yml up -d`
  - Healthcheck waits are built-in; give it ~10–20s the first time
- [ ] Download Chinook SQL (once) into the paths below:
  - Postgres: place `Chinook_PostgreSql.sql` at `benchmarks/chinook/postgres/chinook.sql`
  - MySQL: place `Chinook_MySql.sql` at `benchmarks/chinook/mysql/chinook.sql`
- [ ] Load Chinook
  - Postgres: `docker exec -i baseline-postgres psql -U postgres -d chinook -f /chinook/chinook.sql`
  - MySQL: `docker exec -i baseline-mysql mysql -uroot -ppassword chinook < benchmarks/chinook/mysql/chinook.sql`

Notes
- SQL assets are readily available from the Chinook sample repo. If the file contains `CREATE DATABASE`/`USE` statements that conflict with the pre-created DB, you can remove those lines or import into the pre-created `chinook` database as shown above.

DoD: You can connect and `SELECT COUNT(*) FROM albums` in each DB without errors.

---

## 4) Configure providers in `config.yaml`

Add (or confirm) entries under `databases.databases` in `mcpdb/config.yaml`:

```yaml
databases:
  default_path: "test/data"
  connection_pool:
    max_open_conns: 10
    max_idle_conns: 5
    conn_max_lifetime: "1h"
  databases:
    chinook:               # SQLite (already present)
      type: "sqlite"
      path: "test/data/chinook.db"

    chinook_pg:            # Postgres (docker local)
      type: "postgres"
      host: "127.0.0.1"
      port: 5432
      username: "postgres"
      password: "postgres"
      database: "chinook"
      sslmode: "disable"

    chinook_mysql:         # MySQL (docker local)
      type: "mysql"
      host: "127.0.0.1"
      port: 3306
      username: "root"
      password: "password"
      database: "chinook"
```

DoD: The server can read this config without validation errors.

---

## 5) Golden fixtures per provider

SQLite is already wired; Postgres/MySQL need one follow-up code task to make the CLI tool use the configured provider/driver (today it’s SQLite-only in `mcpdb/cmd/tool/golden.go` and `tool.go`). You can still complete SQLite now and stage the others.

SQLite (now)
- [ ] Build CLI: `make -C mcpdb build-tool`
- [ ] Generate fixtures: `./mcpdb/bin/mcpdb-tool golden -c mcpdb/config.yaml -d chinook --out testdata/golden/sqlite --runs 5`
- [ ] Inspect outputs under `testdata/golden/sqlite/*.json` and `summary.json`

MySQL + Postgres (next small task)
- [ ] Update CLI to use the `databases.databases` config and connect with the right driver based on provider. Implementation outline (1–2 files):
  - In `mcpdb/cmd/tool/golden.go`, accept a `--provider` name and create a connection via `database.NewConnectionPool(...)` then `GetConnectionWithConfig(...)`, falling back to SQLite path when not provided.
  - In `mcpdb/cmd/tool/tool.go`, mirror that provider selection for schema/query paths so all subcommands are provider-agnostic.
- [ ] Rebuild CLI and run:
  - Postgres: `./mcpdb/bin/mcpdb-tool golden -c mcpdb/config.yaml -d chinook_pg --out testdata/golden/postgres --runs 5`
  - MySQL:    `./mcpdb/bin/mcpdb-tool golden -c mcpdb/config.yaml -d chinook_mysql --out testdata/golden/mysql --runs 5`

DoD: Each provider has 5–10 canonical fixtures in `testdata/golden/<provider>/` with a `summary.json` present.

---

## 6) Baseline p50/p95 latency

Record baseline from each provider’s `summary.json` into `benchmarks/baseline.md`.

Actions
- [ ] Create/update `benchmarks/baseline.md` (template already added). Fill in connect_p50/p95 and query_p50/p95 from each provider’s `summary.json`.
- Optional helpers if you have `jq`:
  - `jq -r '.connect_p50_ms, .connect_p95_ms, .query_p50_ms, .query_p95_ms' testdata/golden/sqlite/summary.json`

DoD: `benchmarks/baseline.md` includes a table with p50/p95 for SQLite, Postgres, MySQL.

---

## 7) Metrics verification with provider labels

We need a DB operation per provider to emit labeled metrics. Until the CLI is provider-agnostic, you can validate SQLite now; once updated, repeat for others.

Actions
- [ ] Start server: `./mcpdb/bin/mcpdb-server`
- [ ] Hit a route that triggers a DB op (e.g., schema introspection if exposed; otherwise run a CLI path that uses the server)
- [ ] Check metrics:
  - `curl -s localhost:9090/metrics | rg database_operations_total | rg chinook`
  - After provider-agnostic updates, verify `chinook_pg` and `chinook_mysql` appear too

DoD: `/metrics` shows `database=` labels for each provider.

---

## 8) DoD – Full Baseline

- [ ] Git tag pushed
- [ ] JSON logs with `request_id` visible
- [ ] `/metrics` scraping works; DB op metrics labeled by provider
- [ ] Golden fixtures for each provider under `testdata/golden/<provider>/`
- [ ] `benchmarks/baseline.md` contains p50/p95 connect+query values per provider
- [ ] Fresh checkout can replay golden fixtures and hashes match

---

## Appendix: Troubleshooting

- Postgres import errors: remove `CREATE DATABASE`/`\c` from the SQL file and import into the already-created `chinook` DB.
- MySQL import errors: remove `CREATE DATABASE`/`USE` lines or pipe into `mysql chinook` as shown so the active DB is correct.
- Metrics not showing DB labels: ensure your code path wraps DB ops with `wrapDatabaseOperation` or `DatabaseMiddleware` so metrics are emitted.

