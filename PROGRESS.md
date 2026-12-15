# Progress

## Current stage

Day 14 completes the Week 2 execution infrastructure milestone. Use migration 9.

## Week 2 handover

- Completed transactional submission, concurrent claims, bounded model execution, the read-only database health tool, checkpoints, leases, retries, automatic recovery and owner-scoped event history.
- Go mediates all worker access to PostgreSQL. Python runs the agent loop using local Qwen3 4B or scripted providers. Keep the existing monorepo and database queue. See the [review](ARCHITECTURE.md#week-2-architecture-review).
- Run `.\start.ps1` and `.\start.ps1 Watch` in separate terminals. Verify with `.\tests\week2.ps1`. Keep local credentials private. No push without explicit instruction.
- Limitations include polling, external worker supervision, trusted worker usage and a single read-only tool. Approval workflows, audit logging, streaming and the dashboard remain pending.
- Day 15 should centralize deterministic policy decisions in Go. Test missing grants, revoked permissions, resource mismatches and version changes through the existing tool boundary before adding actions.

## Week 1 handover

- Verified the Go API with PostgreSQL migration 3 and the Python gateway with the mock and local Qwen3 4B. The cross-language test consumes a real handler response in a rollback transaction.
- Keep one repository with separate builds. No push without an explicit request.
- See [architecture review](ARCHITECTURE.md) for unresolved risks. There is no production dispatcher, shared run budget or tool executor yet.
- Next, define run states and an authenticated submission contract. Persist the owner, configuration snapshot, idempotency key and queued job atomically. Test rollback and duplicate submissions before implementing worker claims.

## Completed

- Day 10 verified 44 Python tests, Go regressions and an isolated live queue-to-result run. The worker exits after one batch.

- Day 9 verified four concurrent Python completions and one winner among sixteen simultaneous claims. Wrong owners, stale fences, expired claims and duplicate finishes were rejected.
- Day 8 verified one committed run and job for sixteen concurrent same-key submissions. A forced enqueue failure left no orphan.

- Verified Python 3.11 worker environment, async provider protocol, scripted mock and local Ollama adapter. 22 offline tests passed. A synthetic live tool proposal passed. No job consumer or execution loop exists yet.

- Applied migration 3 and tested scoped agent CRUD, archive, owner isolation and partial updates in PostgreSQL. Agent execution and tool grants are pending.

- Project scope and architecture baseline agreed.
- Independent Git repository initialized at `C:\Users\Vishal\AgentOS` on `main`.
- Initial monorepo directories and project documentation created.
- Verified locally available: Git 2.50.1, Python 3.11.9, PostgreSQL client 18.3, Node.js 22.23.2, npm 10.9.8.

## Environment verification

- Verified Go 1.27.5, Docker Engine 29.10.1, Compose 5.8.1 and Ollama 0.40.22.
- Selected qwen3:4b for initial development. See TESTING.md for local results.
- Built and verified the Go/Chi liveness endpoint. Windows denied binding port 8080, so local development uses 127.0.0.1:18080.
- Verified Docker PostgreSQL 18, a five-connection pgx pool and recovery of /ready after a database restart.
- Applied Goose migration 2. Verified operator login/logout, scoped key management, revocation and sqlc queries against PostgreSQL. No persistent credentials created.

## Important finding

`C:\Users\Vishal` contains an unrelated Git repository. AgentOS uses its own nested `.git` directory so it remains isolated.
