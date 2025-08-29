# MCPDB Refactor & Hardening Checklist
*Last updated: 2025-08-27*

> Use this as a step-by-step, low‑overwhelm guide to stabilize MCPDB. Each section has a clear **Definition of Done (DoD)** and checkboxes you can tick as you go.

---

## 0) Freeze & Baseline (≤ half day)
- [ ] Create a release/tag on main (`git tag -a baseline-refactor -m "pre-refactor baseline"`; `git push --tags`).
- [ ] Enable verbose structured logs + metrics across adapters.
- [ ] Capture a small **golden set** of sample queries (5–10/provider) and save their results (e.g., as JSON fixtures).
- [ ] Record current p50/p95 connect + query latency for the reference provider.
**DoD:** You can reproduce the same golden outputs from a clean checkout; metrics snapshot saved.

---

## 1) Safety Net: Interfaces → Contract Tests → Fixtures
**Define the contracts (interfaces + errors + timeouts) for these seams:**
- [ ] `ConnectionManager` (includes proxies/tunnels)
- [ ] `UniversalQuery` (DDL/DML/metadata, pagination, transactions, type mapping)
- [ ] `AuthZInterceptor` (RBAC + column/row filters)
- [ ] `SecretsProvider` (fetch, decrypt, rotate)
- [ ] `BackupService` (dump/restore)

**Contract tests (run against all adapters):**
- [ ] Connect/validate with health check
- [ ] Simple CRUD (SELECT/INSERT/UPDATE/DELETE) with parameter binding
- [ ] List tables/collections + describe schema
- [ ] Transactions (commit/rollback)
- [ ] Pagination stable across pages
- [ ] Error mapping (syntax, timeout, auth, permission)
- [ ] Timeouts and retry semantics

**Fixtures:**
- [ ] Spin local/ephemeral containers for the fastest provider(s) to run tests tight-loop.
**DoD:** A single `make test-contract` runs and passes against the reference provider locally.

---

## 2) Cross-Cutting Stabilization (highest blast radius)
- [ ] **Error model unification:** standard codes, retryable/non-retryable, user-facing message map.
- [ ] **RBAC interceptor** at the query boundary (deny-by-default, emits audit entries).
- [ ] **Secrets**: single fetch/decrypt/rotate path; remove all one-off secret reads.
- [ ] **Connection validation/health checks** unified (startup probe + periodic/liveness).

**DoD:** All cross-cutting contract tests pass for the reference provider with unified errors + RBAC active.

---

## 3) Harden a Reference Provider (Postgres/Supabase)
- [ ] Choose Postgres (or Supabase Postgres) as the canonical path.
- [ ] Make `UniversalQuery` fully correct here (transactions, prepared statements, type round-trips).
- [ ] Implement **query history + favorites** (provider-agnostic) on this path.
- [ ] Document any capability caveats (e.g., JSON types, timestamp TZ).

**DoD:** All cross-cutting tests + history/favorites pass green on the reference provider.

---

## 4) Provider Bring-Up (similar → exotic)
**Order & per-adapter tasks. Tick each block when complete.**

### 4.1 AWS RDS (Postgres)
- [ ] Adapter implements contracts only (no ad-hoc calls)
- [ ] IAM auth flow covered in connect + refresh
- [ ] Conformance suite green
- [ ] Provider-specific tests (IAM, parameter group oddities) green
**DoD:** Same behavior as reference with IAM-specific docs added.

### 4.2 Google Cloud SQL (MySQL)
- [ ] MySQL SQL/type differences mapped
- [ ] Proxy nuances (cloud-sql-proxy) behind Dialer
- [ ] Conformance suite green
- [ ] Provider tests (timezone, charset, decimal) green
**DoD:** Stable CRUD/transactions + documented diffs vs Postgres.

### 4.3 Generic MySQL (if used)
- [ ] Remove cloud assumptions; SSL modes tested
- [ ] Conformance suite + provider tests green
**DoD:** Matches Cloud SQL semantics or documented deltas.

### 4.4 Supabase (if not reference)
- [ ] SDK features used **behind** the same contracts
- [ ] Row Level Security interplay with RBAC documented
- [ ] Conformance + provider tests green
**DoD:** Seamless swap with/without SDK extras.

### 4.5 BigQuery
- [ ] Async job semantics wrapped as `UniversalQuery` (with job polling)
- [ ] Dry-run cost estimation endpoint
- [ ] Dataset/project scoping
- [ ] Pagination for large results
- [ ] Provider tests (sync small query, async large, dry-run, permission errors) green
**DoD:** Clear capability matrix—what maps to SQL, what is provider-only.

### 4.6 MongoDB Atlas
- [ ] NoSQL ops mapped: find/projection/limit/agg write-safe fallbacks
- [ ] Clear gating for unsupported SQL features
- [ ] Provider tests (aggregation basics, pagination, index hint rejection) green
**DoD:** UniversalQuery gracefully degrades; capability matrix updated.

---

## 5) Networking/Proxy Layer
- [ ] Introduce `Dialer` interface (direct, cloud-sql-proxy, SSH tunnel, SOCKS, HTTP proxy).
- [ ] Central retry/backoff with jitter.
- [ ] Fault injection tests (proxy down, creds expired, DNS slow).
**DoD:** Adapters do not know which dialer is used; swap requires no code change.

---

## 6) Performance & Stability Features
- [ ] **Result cache** keyed by (query + role + params + schema version); with TTL + invalidation hooks.
- [ ] **Error UX**: user-friendly messages mapped from unified error codes; include remediation tips.
- [ ] **Backup/restore**: start with Postgres; dump → restore → checksum small dataset; permission errors clear.

**DoD:** p95 latency improved or unchanged with cache enabled; clean fallback on cache miss.

---

## 7) Premium Cloud Surface (behind flags, later)
- [ ] Web UI calls only stabilized contracts
- [ ] Account/auth + billing behind feature flags
- [ ] No UI-only business logic

**DoD:** Disabling flags leaves CLI/SDK fully functional.

---

## 8) Documentation & Testing (Phase 7 wrap-up)
- [ ] **API docs** generated from interfaces (OpenAPI/Protobuf/etc.) with runnable examples.
- [ ] **Testing suite**: target coverage (core 70–80%, adapters ≥50% with critical paths higher).
- [ ] **Benchmarking**: connect latency; p50/p95/p99 query latency; throughput with/without cache.
- [ ] **CI/CD**:
  - [ ] PR: run contract tests + one SQL adapter matrix
  - [ ] Nightly: full provider matrix + benchmarks
  - [ ] Artifacts: HTML test report + benchmark trend chart

**DoD:** CI is the source of truth; red builds block merge.

---

## Daily Working Loop (micro-playbook)
1. [ ] **Surface**: Define/confirm the interface (methods, errors, timeouts).
2. [ ] **Characterize**: Golden tests around current behavior.
3. [ ] **Extract**: Move code behind the interface (no logic changes).
4. [ ] **Strangle**: Replace direct calls at boundaries with the interface.
5. [ ] **Refactor**: Improve internals (naming, cohesion, structure).
6. [ ] **Harden**: Add property tests, fuzz edges, document.

---

## Minimal UI Guidance (Can Safely Wait)
- [ ] Defer rich frontend. Keep a minimal CLI or thin admin page for smoke-validation only.
- [ ] Gate any UI behind flags; it should call the same stabilized contracts.
- [ ] Add a simple “query runner” page *only if* it accelerates backend verification.

**Rule of thumb:** No UI work that isn’t directly validating backend behavior.

---

## Capability & Conformance Matrix (fill as you go)

| Provider        | Connect/Validate | CRUD | Txns | Pagination | Types Round-Trip | RBAC Intercept | Backup | Proxy Modes | Notes |
|----------------|------------------|------|------|------------|------------------|----------------|--------|-------------|-------|
| Postgres (ref) | [ ]              | [ ]  | [ ]  | [ ]        | [ ]              | [ ]            | [ ]    | [ ]         |       |
| AWS RDS (PG)   | [ ]              | [ ]  | [ ]  | [ ]        | [ ]              | [ ]            | [ ]    | [ ]         |       |
| Cloud SQL (MySQL) | [ ]           | [ ]  | [ ]  | [ ]        | [ ]              | [ ]            | [ ]    | [ ]         |       |
| MySQL (generic)| [ ]              | [ ]  | [ ]  | [ ]        | [ ]              | [ ]            | [ ]    | [ ]         |       |
| Supabase       | [ ]              | [ ]  | [ ]  | [ ]        | [ ]              | [ ]            | [ ]    | [ ]         |       |
| BigQuery       | [ ]              | [ ]  | n/a  | [ ]        | [ ]              | [ ]            | n/a    | [ ]         |       |
| MongoDB Atlas  | [ ]              | [ ]  | n/a  | [ ]        | [ ]              | [ ]            | n/a    | [ ]         |       |

---

### Useful Commands (example)
- `make test-contract PROVIDER=postgres`
- `make test-provider PROVIDER=bigquery`
- `make bench`
- `make lint && make ci`

---

**Done is better than ornate.** Work left-to-right; only move to the next swimlane when the current one’s DoD is met.