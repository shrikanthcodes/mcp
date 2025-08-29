# MCPDB Refactor & Hardening Checklist — Project-Tailored
*Last updated: 2025-08-27*

> Opinionated, MCPDB-specific sequence aligned to your stack: Go monorepo, MCP protocol (2024-11-05), adapters for Postgres/Supabase, MySQL (Cloud SQL + generic), BigQuery, MongoDB Atlas; NL→SQL with Gemini; secrets via Google Secret Manager; metrics with Prometheus + structured logs.

---

## Guiding Rules (for this project)
- **UI waits**: Only keep a thin CLI or smoke-level admin page behind a flag.
- **One way to do each thing**: single Dialer, single Secrets path, single Query interface.
- **Refactor by contract**: Extract interfaces in `internal/contracts`, wire adapters to those interfaces.
- **Every step ships a testable slice**: DoD must be verified by `make` targets.

---

## 0) Repo Prep & Baseline (≤ 2 hrs)
- [ ] Tag baseline: `git tag -a v0-refactor-baseline -m "pre-refactor"`; `git push --tags`
- [ ] Enable structured logs across services (`zap`/`zerolog` or equivalent) with request IDs.
- [ ] Ensure Prometheus `/metrics` is exposed for: connect latency, query latency, errors (labeled by provider/code).
- [ ] Create **golden fixtures** per provider: 5–10 canonical queries + JSON outputs under `testdata/golden/<provider>/`.
- [ ] Record p50/p95 connect + simple query latency (Postgres reference) into `benchmarks/baseline.md`.
**DoD:** Fresh checkout can replay golden fixtures and match hashes; metrics scrape shows provider labels.

---

## 1) Contracts & Error Model (single source of truth)
Create in `internal/contracts`:
- [ ] `ConnectionManager` (ctx, Open/Close, Health, DSN/opts)
- [ ] `Dialer` (Direct | CloudSQLProxy | SSH | SOCKS | HTTP) with retry/backoff
- [ ] `QueryEngine` (Exec, Query, Tx, Describe, Paginate; provider capability flags)
- [ ] `AuthZInterceptor` (role, table/column/row filters; audit hook)
- [ ] `SecretsStore` (Get, Put, Rotate; envelope encryption) → impl via GSM
- [ ] `BackupService` (Dump, Restore, Verify)
- [ ] `Error` model: codes (`Auth`, `Permission`, `Timeout`, `ConnRefused`, `Syntax`, `Unsupported`, `Internal`), retryable bool, user message

**Implementation notes:**
- [ ] Define `internal/errors` with typed errors + mapping helpers
- [ ] Standardize timeouts via `context.WithTimeout` + default budget in config

**DoD:** One unit test per method per interface with fakes in `internal/mocks` passes.

---

## 2) Reference Path: Postgres/Supabase using `pgxpool`
Work in `adapters/postgres` (and `adapters/supabase` if SDK extras).
- [ ] Implement `QueryEngine` with prepared statements, named args mapping, JSONB round-trips, timestamp TZ correctness.
- [ ] Unify error mapping (`pgconn.PgError` → internal codes).
- [ ] Transactions: happy path + rollback on panic; nested via savepoints (if used).
- [ ] Pagination: keyset or limit/offset with deterministic ORDER BY.
- [ ] Wire **query history + favorites** (store in SQLite or Postgres under `internal/state/`).
- [ ] RBAC interception at the engine boundary (deny-by-default) + audit event struct (`who, role, provider, resource, action, status, duration`).

**Make targets**
- [ ] `make test-postgres`
- [ ] `make bench-postgres`

**DoD:** All contract tests pass on Postgres; history/favorites persisted; audit events emitted; p95 not worse than baseline ±10%.

---

## 3) Cross-Cutting: Secrets, Dialer, Health
- [ ] `internal/secrets/gsm` implementation with envelope encryption (DEK+KEK), caching, and rotation hook.
- [ ] `internal/net/dialer` abstraction with strategies (Direct, CloudSQLProxy, SSH, SOCKS, HTTP); central retry with jitter.
- [ ] `internal/health` periodic probes (connectivity + simple query) with Prometheus gauges; expose `/ready` and `/live`.

**DoD:** Swapping dialers requires no adapter change; GSM path used everywhere; health endpoints green in docker-compose dev.

---

## 4) March Adapters (closest → exotic)
**4.1 AWS RDS (Postgres)**
- [ ] IAM auth with auto-refresh; DSN builder
- [ ] Parameter group quirks documented
- [ ] Conformance + provider tests pass
**DoD:** Behavior parity with Postgres reference + IAM covered

**4.2 Google Cloud SQL (MySQL)**
- [ ] MySQL types mapped (DECIMAL, DATETIME, JSON) with lossless scans
- [ ] Cloud SQL Proxy path uses `Dialer` only
- [ ] Error map (`mysql.MySQLError`) → internal codes
- [ ] Provider tests: timezone, charset, `sql_mode`
**DoD:** CRUD/Tx stable; diffs vs Postgres documented

**4.3 MySQL (generic)**
- [ ] SSL/TLS permutations tested; no cloud assumptions
- [ ] Conformance + provider tests
**DoD:** Matches Cloud SQL or documented deltas

**4.4 Supabase (if not ref)**
- [ ] SDK niceties hidden behind `QueryEngine`
- [ ] RLS interplay with RBAC documented
**DoD:** Feature-flag off = still works via pure Postgres path

**4.5 BigQuery**
- [ ] Wrap job lifecycle: submit → poll → page; location + project/dataset scoping
- [ ] Dry-run for cost estimation; cache policy hints
- [ ] Map `googleapi.Error`/`bigquery.Error`
- [ ] Tests: small sync, large async, dry-run, permission error
**DoD:** Capability matrix clearly calls out Tx unsupported, etc.

**4.6 MongoDB Atlas**
- [ ] Support `find`, `projection`, `limit/skip`, minimal `aggregate`
- [ ] Map BSON⇄JSON faithfully (ObjectID, dates, decimals) with explicit rules
- [ ] Reject unsupported SQL features with `Unsupported` code
**DoD:** Graceful degradation with explicit capability flags

---

## 5) Caching & Stability
- [ ] Result cache `{queryHash, role, paramsHash, schemaVersion}` with TTL; opt-in per provider
- [ ] Invalidation hooks on `DDL`/`TRUNCATE`/`VACUUM` events (best-effort)
- [ ] Friendly error messages table (code → human text + remediation)
**DoD:** Cache yields measurable p95 improvement on read-mostly workloads; no stale data after invalidation events in tests.

---

## 6) Backup & Restore (document coverage per provider)
- [ ] Postgres: `pg_dump`/`pg_restore` wrappers + checksum verification
- [ ] MySQL: `mysqldump`/`mysql` restore
- [ ] BigQuery: export to GCS (JSON/Parquet) + import path docs
- [ ] Mongo: `mongodump`/`mongorestore` for small datasets
**DoD:** `make backup-verify PROVIDER=postgres` round-trips a sample DB; failures have actionable errors.

---

## 7) Documentation (dev-first, generated where possible)
- [ ] Godoc for `internal/contracts` published; examples runnable
- [ ] MCP tool docs for `execute_query`, `execute_query_natural_language`, `connection.validate`, etc.
- [ ] Config reference with env vars: `MCPDB_PROVIDER`, `MCPDB_DSN`, `MCPDB_DIALER`, `GCP_PROJECT`, `AWS_REGION`, etc.
- [ ] Error code catalog with examples
**DoD:** `docs/` renders locally; each adapter has a README with capability notes

---

## 8) Test Matrix & CI/CD
- [ ] Unit + contract tests: `go test ./...`
- [ ] Provider matrix in CI using service containers (postgres, mysql, mongo) and GCP/AWS stubs/mocks where possible
- [ ] Nightly job runs BigQuery & Atlas against sandbox projects
- [ ] Artifacts: HTML coverage, junit, benchmark trends
**DoD:** Red builds block merge; nightly flaky tests reported

---

## 9) Performance Benchmarks (keep tiny but useful)
- [ ] Connect latency (cold/warm) per provider
- [ ] Simple read (small rows), medium read (100k rows), simple write (batch insert)
- [ ] With/without cache comparisons
**DoD:** `benchmarks/` plots show trends; regressions auto-flagged in CI

---

## 10) Future Feature Prep (do later; prep now)
- [ ] **Visualization**: standard result schema includes `columns`, `types`, `rowCount`; add `vizHints` field (min/max, categorical?) for charting later
- [ ] **Federation**: maintain a registry `internal/schema` for per-provider introspection (needed by planner later)
- [ ] **Copilot/RAG**: emit schema snapshots so an embedding job can index tables/columns/comments

---

## Minimal UI Guidance (what *not* to do now)
- [ ] No new pages unless they validate a backend slice
- [ ] Gate existing admin page behind `FEATURE_UI=true`
- [ ] Prefer CLI: `mcpdb query --provider=postgres --sql="..."`

---

## Capability Matrix (fill in as you go)

| Provider           | Connect | CRUD | Tx | Pagination | Types OK | RBAC | Backup | Dialers | Notes |
|-------------------|---------|------|----|-----------|----------|------|--------|--------|-------|
| Postgres (ref)    | [ ]     | [ ]  | [ ]| [ ]       | [ ]      | [ ]  | [ ]    | [ ]    |       |
| AWS RDS (PG)      | [ ]     | [ ]  | [ ]| [ ]       | [ ]      | [ ]  | [ ]    | [ ]    | IAM   |
| Cloud SQL (MySQL) | [ ]     | [ ]  | [ ]| [ ]       | [ ]      | [ ]  | [ ]    | [ ]    | Proxy |
| MySQL (generic)   | [ ]     | [ ]  | [ ]| [ ]       | [ ]      | [ ]  | [ ]    | [ ]    |       |
| Supabase          | [ ]     | [ ]  | [ ]| [ ]       | [ ]      | [ ]  | [ ]    | [ ]    | RLS   |
| BigQuery          | [ ]     | [ ]  | n/a| [ ]       | [ ]      | [ ]  | n/a    | [ ]    | Jobs  |
| MongoDB Atlas     | [ ]     | [ ]  | n/a| [ ]       | [ ]      | [ ]  | n/a    | [ ]    | BSON  |

---

### Make Targets (suggested)
- `make lint vet`
- `make test` (unit)
- `make test-contract PROVIDER=postgres`
- `make test-provider PROVIDER=bigquery`
- `make bench`
- `make backup-verify PROVIDER=postgres`
- `make ci`

---

### Quick 10-Session Focus Plan
1) Contracts + errors scaffold
2) Postgres engine correctness
3) RBAC interceptor + audit
4) Secrets (GSM) unified
5) Dialer strategies + health
6) MySQL (Cloud SQL) conformance
7) AWS RDS (PG) + IAM
8) BigQuery adapter hardening
9) MongoDB adapter hardening
10) Caching + backup + docs touch-up

**Definition of Done for the whole effort:** `make ci` runs contract tests on Postgres + provider smoke for MySQL/BigQuery/Mongo; nightly runs full matrix; docs reflect capability matrix; UI remains behind a flag.