# Testing

## Week 2 integration

Run `.\start.ps1 Check` to migrate the local database, then `.\tests\week2.ps1` from the repository root. Add `-LiveModel` for the local Qwen3 4B engine and tool probes. The suite runs dependency checks, Python tests, Go vet/build, rollback-only database tests and the isolated queue suite. Docker Desktop is required. No development jobs are claimed.

The isolated tests exercise a real 10-second heartbeat interval, 16 concurrent duplicate submissions, competing claims and recovery scans. They verify one tool result across interrupted workers and all 12 ordered events through two recoveries. Additional checks cover cursor continuation, event privacy, cross-owner denial and forced event-write rollback. Lease expiry and backoff tests advance database timestamps. Host power loss and sustained load remain untested.

## Day 13 recovery

Run `.\tests\week1.ps1` for Python heartbeat cancellation and Go regressions. Run `.\tests\queue.ps1` for concurrent recovery scans, stale receipts, attempt exhaustion, durable provider retry and automatic checkpoint replay. Tests advance lease and eligibility timestamps in disposable PostgreSQL. Add `-LiveModel` for local Qwen.

## Day 12 recovery

`.\tests\queue.ps1` runs CheckpointResume across three Python processes. It interrupts after tool commit and again after final answer persistence, checks redaction and stale resume rejection, and verifies one stored tool call and cached completion. Python tests exercise draft replay and interrupted model reservations.

## Day 11 registry

Apply migration 6. Run `.\tests\week1.ps1` for regressions and `.\tests\queue.ps1 -LiveModel` for the disposable end-to-end test. The latter uses synthetic records and checks grants, revocation, global disablement, stale worker rejection, invalid arguments, unknown tools, stored results and the concurrency limit. Eight competing requests for one call slot produced one success. A live Qwen3 run used two iterations, one recorded check_health call, 392 input tokens and 350 output tokens. These counts describe one run only.

## Day 10 execution engine

Run `.\tests\week1.ps1` for Go regressions and 44 worker tests. Run `.\tests\queue.ps1` for isolated scripted execution. Add `-LiveModel` to run the batch CLI with Ollama and Qwen3 4B against a synthetic service-name extraction task.

The scripted two-turn revision completed. A repeated revision failed with iteration_limit after two calls. Both outcomes were read through the result endpoint. A live run returned payments in two calls using 225 input and 36 output tokens. This single example tests integration only. No real service or tool was accessed.

## Day 9 concurrent workers

With Docker running and apps/worker/.venv installed, run `.\tests\queue.ps1`. The disposable cluster applies migrations 1–5. One job stays locked, one is scheduled later and four eligible jobs reach a shared Python barrier before completion. The test checks persisted outcomes, releases the lock and races sixteen requests for one job. Exactly one succeeded. Wrong worker IDs, mismatched fences, duplicate acknowledgements and expired leases returned 409. This exercises a synthetic handler without model calls or external effects.

## Day 8 queue

Apply migration 4 before running the current suite. Run `.\tests\week1.ps1` for regression and TestRunsPostgres. The rollback test shadows jobs with a temporary rejecting table, verifies 503 and checks the run count. It also exercises scopes, ownership, input conflicts, unkeyed requests, snapshot isolation from later edits and archived retries.

Run `.\tests\queue.ps1` separately with Docker. It starts a fresh PostgreSQL 18 container on a dynamic loopback port, applies all migrations, and sends 16 parallel requests through Go handlers with one key. Verified one run and one job, then a successful status read through a new pool and router. The script stops the disposable container on exit. This checks committed visibility after reconnect, not host crash recovery.

## Week 1 regression

Run `.\tests\week1.ps1 -LiveModel` in PowerShell at the repository root after following the README. PostgreSQL must be running with all migrations applied. Omit -LiveModel to skip Ollama. No running Go server or permanent operator account is required.

The full run passed pip check, 31 Python tests, go vet, go build and six top-level Go tests including the WorkerContract subtest under TestAgentsPostgres. That subtest feeds a scoped GET response from the in-process Go router to the Python interpreter over stdin after a database update. The Python probe checks zero-valued limits and builds a mock request without tools. Separately, the live smoke check produced the expected payments proposal with 143 input and 365 output tokens in 8249 ms. No tools ran. These tests do not exercise queue delivery or worker recovery.

## Day 6 Python gateway

From apps/worker run `.\.venv\Scripts\python.exe -m pytest -q`. All 22 offline tests passed using scripted results and HTTPX mock transport. Coverage includes normalization, unlisted tools, invalid output, truncation, error mapping, timeouts, local model selection and redirects.

Run `.\.venv\Scripts\python.exe -m gateway.smoke` separately with Ollama. One live qwen3:4b request took 10,830 ms end to end and reported 143 input and 365 output tokens. It proposed check_health with service payments. No action was executed. This single observation does not estimate typical latency.

## Authentication

After applying migration 3, run from the root in PowerShell.

```powershell
.\dev.ps1
Set-Location apps/api
$env:AGENTOS_TEST_DB='1'
go test -count=1 -v ./...
go vet ./...
```

TestAuthPostgres uses a rollback transaction with temporary tables if an operator exists. It passed with an empty local database. Verified duplicate bootstrap refusal, failed login, invalid credentials, scope restrictions, metadata filtering, repeated revocation, logout and expired sessions. Live checks returned 401 for anonymous key listing and 200 for readiness. The database contained zero users, keys and sessions after the run.

## Agent management

The same commands run TestAgentValidation and TestAgentsPostgres. The integration test creates two disposable owners inside a rolled-back transaction. Verified cross-owner denial, read-only restrictions, duplicate names, partial limit changes, archival and name reuse. Run without AGENTOS_TEST_DB for the database-independent suite.

## Database recovery

Goose applied version 1 and skipped it on subsequent runs. With the API on 18081, GET /ready returned 200. After `docker compose stop db`, GET /health returned 200 and GET /ready returned 503. After `docker compose up -d --wait db`, readiness returned 200 without restarting Go. Repeat only against an idle development database.

The project will use Go unit/integration tests, pytest for the execution plane, and later k6 for load tests.

## Go API

From `apps/api`, run `go test -v ./...` and `go vet ./...`. The router tests use in-memory HTTP requests and require no running server. GET /health returned 200 with JSON, POST /health returned 405 and GET /unknown returned 404. Vet passed. A live GET to http://127.0.0.1:18080/health also returned 200 and `{"status":"ok"}`.

## Local model smoke test

Ollama 0.40.22 served qwen3:4b (359d7dd4bcda) on an RTX 4050 Laptop GPU. Ollama reported 100% GPU placement and 3.2 GB loaded with a 4096-token context.

Two requests to /api/chat at temperature zero with think=false exhausted 128 output tokens without a structured call. With /no_think appended and the cap raised to 768, the model returned check_health with the correct service argument for payments (6.26 s, 365 tokens) and orders (6.10 s, 371 tokens). Both settings changed together, so the test cannot isolate their effects. No tools ran. These samples do not establish reliability.

Mandatory scenarios include revoked-key rejection, duplicate submission handling, exclusive job claiming, stale-worker rejection, authorization denial, approval expiry, bounded model retry, iteration limits, restart durability, and prompt-injection resistance.
