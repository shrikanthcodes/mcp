NL→SQL Vertical Slice Plan — MCPDB

Audience: lead implementers • Owner: Data Platform • Status: Draft

Goal: ship a tiny, visible vertical slice that lets users ask natural-language questions and safely run SELECT queries on Postgres/MySQL/SQLite via MCP tools and CLI. Then layer in Supabase and BigQuery.

⸻

0) Scope, Flags, Metrics (Day 0)

Scope
	•	Read-only MVP (block DDL/DML). Server-side pagination; hard row cap (e.g., 5000).
	•	Providers in-scope now: Postgres, MySQL (incl. SQLite for local dev).

Feature flags / env
	•	FEATURE_NL_SQL=true
	•	FEATURE_UI=false (CLI + MCP only)
	•	MCPDB_MODEL=gemini-1.5-pro (configurable)
	•	MCPDB_MAX_ROWS=5000
	•	MCPDB_PAGE_SIZE=200

Telemetry (Prometheus)
	•	Counters: nl_sql_requests, nl_sql_exec_ok, nl_sql_exec_err, nl_sql_blocked
	•	Histograms: nl_to_sql_ms, sql_exec_ms, rows_returned
	•	Labels: provider, model, blocked_reason

Definition of Done (Phase 1)
	•	Any NL request either executes a safe SELECT with LIMIT or returns a clear blocked reason.
	•	Metrics scrape shows up under /metrics with provider/model labels.

⸻

1) Minimal Interfaces (implement only what we need)

// internal/contracts/query.go
package contracts

type QueryEngine interface {
    DescribeSchema(ctx context.Context) (SchemaSnap, error)
    Query(ctx context.Context, sql string, args ...any) (Rows, error)
    Explain(ctx context.Context, sql string) (string, error)
}

type RiskLevel int
const (
    Safe RiskLevel = iota
    Warn
    Block
)

type RiskGate interface {
    Parse(sql string, dialect string) (level RiskLevel, reason string)
}

type SchemaSnap struct {
    Dialect string `json:"dialect"`
    DB      string `json:"db"`
    Tables  []Table `json:"tables"`
    Limits  struct { MaxRows int `json:"max_rows"` } `json:"limits"`
}

type Table struct {
    Name    string   `json:"name"`
    Columns []Column `json:"columns"`
    FKs     []FK     `json:"fks"`
}

type Column struct {
    Name   string   `json:"name"`
    Type   string   `json:"type"`
    PK     bool     `json:"pk"`
    EnumSample []string `json:"enum_sample,omitempty"`
}

type FK struct { Column, RefTable, RefColumn string }

Keep the broader refactor plan, but for the slice we only need QueryEngine, RiskGate, and SchemaSnap.

⸻

2) Schema Snapshotter

Deliverables
	•	Implement for Postgres/MySQL/SQLite generating a normalized JSON snapshot:

{
  "dialect":"postgres",
  "db":"app",
  "tables":[
    {"name":"orders","columns":[
      {"name":"id","type":"bigint","pk":true},
      {"name":"status","type":"text","enum_sample":["pending","shipped","cancelled"]},
      {"name":"created_at","type":"timestamptz"}
    ],"fks":[{"column":"customer_id","ref_table":"customers","ref_column":"id"}]}
  ],
  "limits":{"max_rows":5000}
}

	•	Cache per DSN with TTL (e.g., 10m); best-effort invalidate on DDL.

Make: make schema-refresh PROVIDER=postgres

⸻

3) Gemini Wiring (NL→SQL)

System message (suggested)

Generate dialect-correct, safe SQL for the provided schema. SELECT-only. Always include a LIMIT. Never reference tables/columns not in schema. Prefer partition/date filters and deterministic ORDER BY for pagination.

Tool/function interface

{
  "name": "generate_sql",
  "description": "Turn a user question into safe SQL",
  "parameters": {
    "type": "object",
    "properties": {
      "question": {"type": "string"},
      "schema_json": {"type": "string"},
      "constraints": {"type": "object", "properties":{
        "max_rows": {"type":"integer"},
        "dialect": {"type":"string"}
      }}
    },
    "required": ["question","schema_json"]
  }
}

Model output (expected)

{ "sql": "SELECT ... LIMIT 200", "reasoning": "...", "requires_disambiguation": false, "followups": ["by customer segment?", "last 90 days?"] }

Env knobs: MCPDB_MODEL, MCPDB_TEMPERATURE, MCPDB_TOPK.

⸻

4) Safety: RiskGate + LIMIT Enforcer

Rules
	•	Block if: non-SELECT, multiple statements, COPY, UNION ALL across unknown tables, * without LIMIT (configurable), missing LIMIT.
	•	Warn if: no deterministic ORDER BY with pagination, wildcard select on wide tables.
	•	Patch: inject LIMIT $PAGE_SIZE if absent; append default ORDER BY on PK if known.

Implementation
	•	Use dialect-aware parsers where practical (pg_query, Vitess for MySQL) + simple regex fallback.
	•	Enforce MCPDB_MAX_ROWS.

⸻

5) Execution Pipeline
	1.	Receive question → call generate_sql with current SchemaSnap.
	2.	Run RiskGate.Parse(sql, dialect).
	3.	If Block → return {blocked_reason} (no execution).
	4.	If Warn → inject LIMIT if missing, log warn metric.
	5.	EXPLAIN (not ANALYZE) for PG/MySQL; attach to response when --explain.
	6.	Execute via QueryEngine with server-side pagination (pageSize, pageToken).
	7.	Optional: one-line LLM answer from rows only (no schema context) to keep tokens small.

Response shape

{
  "sql":"...",
  "warnings":["LIMIT injected"],
  "rows": {"pageToken":"...","items":[...]},
  "explain":"...",
  "followups":["..."],
  "metrics_id":"req-1234"
}


⸻

6) User Surfaces

CLI

mcpdb nl "top products by revenue last 30 days"
mcpdb sql --provider=postgres --sql "SELECT ..."
mcpdb schema --provider=mysql

MCP Tools (JSON Schemas)

{
  "name":"execute_query_natural_language",
  "parameters":{
    "type":"object",
    "properties":{
      "provider":{"type":"string","enum":["postgres","mysql","sqlite"]},
      "question":{"type":"string"},
      "pageSize":{"type":"integer","default":200},
      "pageToken":{"type":"string"}
    },
    "required":["provider","question"]
  }
}

{
  "name":"execute_query",
  "parameters":{
    "type":"object",
    "properties":{
      "provider":{"type":"string"},
      "sql":{"type":"string"},
      "pageSize":{"type":"integer"},
      "pageToken":{"type":"string"}
    },
    "required":["provider","sql"]
  }
}

{
  "name":"connection.validate",
  "parameters":{ "type":"object", "properties":{ "provider":{"type":"string"} }, "required":["provider"] }
}

{
  "name":"schema.refresh",
  "parameters":{ "type":"object", "properties":{ "provider":{"type":"string"} }, "required":["provider"] }
}


⸻

7) Evals & Hardening

Golden NL set (testdata/nl/<provider>/case-id/)
	•	question.txt, gold.sql, gold.rows.json (or stable hash).
	•	Include date filters, joins, grouping, top-K, NULL logic.

Harness
	•	make eval-nl runs: Gemini → SQL → RiskGate → Exec → compare rows.
	•	Report: exact-match, result-equivalent, blocked, wrong (HTML in artifacts/).

Success bar (Phase 1)
	•	≥70% result-equivalent across PG/MySQL/SQLite on primary schema.
	•	Zero DDL/DML escaped in logs.

⸻

8) Observability
	•	Add request IDs to logs; sample 1% prompts + generated SQL with PII scrubbing.
	•	Export llm_tokens_in/out, blocked_reason, disambig_count.

⸻

9) Supabase (Postgres + RLS)

Connection modes
	•	Service role: bypasses RLS — gate by feature flag; mark responses elevated=true.
	•	User session: pass JWT; set role/claims on connection; respect RLS.

Schema annotations
	•	rls_enabled: true per table; optional column visibility hints.

Prompt nudge
	•	Add rule: “Prefer queries satisfiable under the current role’s RLS.”

DoD
	•	With user JWT, NL queries return only rows visible under RLS.

⸻

10) BigQuery (Jobs, Cost, Limits)

Adapter
	•	SubmitJob(ctx, sql, location) → jobId
	•	Poll(ctx, jobId) with backoff
	•	DryRun(ctx, sql) → bytesProcessed, estimatedCost

Schema
	•	Capture {project, dataset, location}, partition/cluster fields, and sample values.

Safety
	•	If bytesProcessed > BQ_MAX_BYTES, block and auto-suggest rewrite with partition filters.
	•	Always use Standard SQL; qualify tables as project.dataset.table; include LIMIT.

DoD
	•	Dry-run gating enforced; small job executes with paginated results.

⸻

11) Make Targets (additive to repo)

.PHONY: nl-run eval-nl schema-refresh metrics-dev

nl-run:
	@MCPDB_MODEL?=gemini-1.5-pro
	@QUESTION?=
	@test -n "$(QUESTION)" || (echo "QUESTION required" && exit 1)
	@go run ./cmd/mcpdb nl "$(QUESTION)"

eval-nl:
	@go test ./internal/eval -run TestNLEval -v -count=1

schema-refresh:
	@PROVIDER?=postgres
	@go run ./cmd/mcpdb schema --provider=$(PROVIDER)

metrics-dev:
	@docker compose up -d prometheus grafana


⸻

12) Deliverables Checklist
	•	Minimal QueryEngine for PG/MySQL/SQLite
	•	SchemaSnap + cache
	•	Gemini generate_sql tool + env knobs
	•	RiskGate + LIMIT enforcer
	•	CLI mcpdb nl / sql / schema
	•	MCP tools: execute_query_natural_language, execute_query, connection.validate, schema.refresh
	•	Prometheus metrics + request IDs
	•	15–20 NL evals + make eval-nl
	•	HTML eval report in artifacts/

⸻

13) Acceptance & Timeline
	•	T+3 days: Demo — 5 NL questions → correct SQL → answers on Postgres; metrics visible.
	•	T+5 days: Evals ≥70% result-equivalent across PG/MySQL/SQLite; zero DDL/DML.
	•	T+7 days: Supabase path w/ RLS via JWT vs service-role.
	•	T+9 days: BigQuery path with dry-run gating + cost surfaced.

⸻

14) Pitfalls & Mitigations
	•	Hallucinated tables/cols: hard block anything not in SchemaSnap; offer disambiguation.
	•	Runaway scans: LIMIT enforcement; server-side pagination; BQ dry-run thresholds.
	•	Token bloat: schema summarization (top-K tables, elide wide text columns, sample enums).
	•	Ambiguity: always return followups[] for the next click.
	•	Security: READ-only by default; require --allow-write + second-confirmation for DML (post-MVP).

⸻

Appendix A — Example CLI UX

$ mcpdb nl "top 10 products by revenue in August"
SQL:
SELECT p.id, p.name, SUM(oi.qty * oi.price) AS revenue
FROM order_items oi
JOIN products p ON p.id = oi.product_id
WHERE oi.created_at >= date_trunc('month', now())
  AND oi.created_at < date_trunc('month', now()) + interval '1 month'
GROUP BY 1,2
ORDER BY revenue DESC
LIMIT 10;

Warnings: ["LIMIT ok"]
Rows[10]:
| id | name | revenue |
...
Answer: Top product was “Widget A” with $123k revenue. Follow-ups: ["by segment?", "include returns?"]

Appendix B — Minimal MCP Tool Manifests
	•	Wire the above JSON schemas into your MCP tool config under mcp/tools/.

⸻

Owner sign-off: ______________________    Date: ___________