# Architectural Decisions

## ADR-010 Durable submission

Use one PostgreSQL transaction and an owner-scoped unique key. Unkeyed requests use SQL NULL and create distinct runs. Concurrent inserts use ON CONFLICT DO NOTHING followed by a fresh READ COMMITTED lookup so a losing transaction can observe the winner. Compare agent ID and JSONB input to reject conflicting retries. A unique jobs.run_id limits each run to one job. Workers will retry this job under at-least-once delivery. External effects require separate safeguards.

## ADR-009 Keep the monorepo

Keep the Go API, Python worker and future React dashboard under apps/api, apps/worker and apps/web. Shared contracts, migrations and integration tests can change together in one review. Each application owns its dependencies, build and deployment. Split repositories only if independent access requirements or release ownership justify the coordination cost.

## ADR-008 Local provider interface

Use Python 3.11 asyncio for cancellation and total request deadlines, HTTPX for asynchronous HTTP and test transports, and Pydantic for typed validation of messages, token counts and proposals. Pytest is development-only. The adapter targets the verified local qwen3:4b configuration with a 4096-token context and 768 default output tokens. Per-call output is capped at 2048 tokens and deadlines at 180 seconds. No implicit retry or cloud fallback. Defer shared client pooling until a long-running worker owns its lifecycle.

## ADR-007 Agent configuration

Use typed columns with database constraints for the initial model and execution limits. Group them as model_config and limits in JSON. An atomic PATCH uses nullable query parameters to preserve omitted fields. Concurrent edits to the same field use last-write-wins behavior. Archive definitions to preserve references for future runs. Tool policies remain separate and deny access by default.

## ADR-006 Single local operator and scoped keys

Local bootstrap generates a password for one fixed operator. Use x/crypto bcrypt at cost 12 for password verification. Sessions and application keys use 32 random bytes each and distinct prefixes. PostgreSQL indexes SHA-256 digests for lookup. Checking status on each request adds a database query and makes revocation effective for subsequent requests. In-flight work may finish. Store session tokens in memory for local clients. Revisit browser storage and transport before dashboard deployment.

Generate the pgx query layer with sqlc 1.29.0 using `sqlc generate` at the repository root. Generated code is checked into the source tree so the server can build without the generator.

## ADR-005 Local PostgreSQL

Compose publishes PostgreSQL 18 on loopback port 15432 to avoid collisions with native installations. Goose runs separately with local administrator credentials. The API uses pgxpool with a five-connection limit and a role restricted to identity data operations. The limit is a starting point for one local process. Use sqlc when implementing the first application queries. The readiness probe reads zero rows and checks table access.

## ADR-001: Go control plane

Use Go for the public API, authentication, policies, approvals, durable job management, and audit recording. It supports the learning goal of infrastructure-oriented backend engineering.

## ADR-002: Python execution plane

Use Python for agent runtime logic and model provider adapters. It does not own authorization or durable control-plane state.

## ADR-003: PostgreSQL-first durability

Use PostgreSQL as the system of record and initial job queue. Add separate queue or cache infrastructure only for demonstrated requirements.

## ADR-004: Tools are governed capabilities

The model proposes tool calls; deterministic application code validates, authorizes, logs, and executes them. The model is never an authority.
