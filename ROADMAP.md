# Roadmap

## Day 1 Foundation (complete)

1. Verify required development tooling.
2. Create the isolated repository and initial monorepo layout.
3. Establish living project documentation.
4. Record blockers and Day 2 entry criteria.

## Day 2 HTTP server (complete)

Go module, Chi router, local liveness probe and route tests verified.

## Day 3 PostgreSQL (complete)

Database setup, identity schema and readiness verified. Day 4 covers API keys and authentication.

## Day 4 Authentication (complete)

Local operator sessions and scoped API keys verified.

## Day 5 Agent management (complete)

Scoped agent CRUD and bounded configuration verified. Day 6 introduces Python model adapters.

## Day 6 Model gateway (complete)

Local Ollama inference and mock provider verified. Day 7 reviews the first week and tests compatibility between stored agent definitions and the worker.

## Day 7 Integration and architecture review (complete)

Verified the stored agent representation across Go and Python. Day 8 starts transactional run and job creation.

## Day 8 Persistent queue (complete)

Transactional submission, snapshots, owner-scoped idempotency and status reads verified. Day 9 introduces concurrent worker claims.

## Day 9 Concurrent workers (complete)

Verified bounded Python batches, atomic claims and guarded completion. Day 10 adds the model-driven execution handler.

## Day 10 Custom execution engine (complete)

Bounded model calls, revision turns, failure reporting and result retrieval verified. Day 11 introduces the tool registry and structured proposals.

## Day 11 Tool registry (complete)

Verified a versioned, read-only database probe with operator grants and native model tool calls.

## Day 12 Checkpoints (complete)

Operators can requeue interrupted runs from their latest checkpoint.

## Day 13 Recovery (complete)

Renewable worker leases, automatic recovery, failure history and bounded retry scheduling.

## Day 14 Integration and architecture review (complete)

Durable run events, Week 2 integration suite and [handover](PROGRESS.md#week-2-handover). Day 15 begins deterministic policy evaluation.

## MVP milestones

1. Backend foundation: schema, migrations, authentication, agent configuration, provider contract.
2. Execution infrastructure: durable jobs, workers, bounded agent loop, tools, checkpoints, recovery.
3. Security and DevOps capability: deterministic policy, approvals, audit, restricted diagnostic tools.
4. Release readiness: dashboard, events, evaluation, load/failure tests, Docker, CI, documentation.
