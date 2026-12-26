# Testing

## Conversation and spoken answers

Use `.\jarvis.ps1 -Check` for speech output to memory and stop-phrase checks. The companion unit suite covers the pause between turns and the ten-turn limit. Run `.\tests\week1.ps1` with `AGENTOS_TEST_CHAT=1` in a fresh terminal for an optional two-turn authenticated Qwen recall check. For a hardware check try the [conversation walkthrough](README.md#hands-free-conversation-and-automatic-replies). Verify that the microphone closes before playback, that a follow-up needs no wake phrase and that Stop prevents another turn.

## Local planner and Windows listener

Run `.\tests\week1.ps1` for proposal schema, validation and API authorization tests. With Ollama running, use the following optional check in a fresh PowerShell window. It proposes a synthetic two-step plan and performs no desktop actions.

```powershell
Set-Location apps/api
$env:AGENTOS_TEST_PLANNER = '1'
try { go test -count=1 -run TestLiveLocalPlanner . } finally { Remove-Item Env:AGENTOS_TEST_PLANNER }
```

From the repository root, `.\jarvis.ps1 -Check` exercises actual Faster-Whisper Small on five synthetic clips with no microphone. In `apps/windows`, run `.\.venv\Scripts\python.exe -m unittest -v test_speech` for silence, clicks, timing, strict wake matching, confidence handling, buffered speech and parent shutdown. Run `.\jarvis.ps1 -TestMic` from the root to compare spoken commands with the transcript without executing actions. These checks do not measure real-world word error rates. See [companion setup](README.md#windows-background-assistant). The separate Chrome fixture in `apps/web/voice-test.mjs` covers the browser preview.

## Files and desktop sequences

Run `.\tests\week1.ps1` for temporary workspace and transactional API tests. They cover all-step validation, exclusive creation, read bounds, links, audit redaction, failure ordering and a simulated application launch. In `apps/web`, run `node voice-test.mjs` for the browser preview, partial failure and skipped-step display. The [manual example](README.md#jarvis-files-and-multi-step-commands) creates real files and opens Calculator when confirmed.

## Native desktop and browser commands

Use `.\tests\week1.ps1` for the command grammar, ticket expiry, concurrency, session enforcement, failure handling and PostgreSQL audit checks. From `apps/web`, run `node voice-test.mjs` for simulated wake input, preview, cancellation and confirmation. Tests substitute launch and browser API responses to avoid opening windows or sending searches. For a Windows smoke check, use the [desktop instructions](README.md#jarvis-desktop-commands), cancel a preview first, then confirm Calculator. Verify the window and the matching audit entries. A browser launch alone does not prove playback.

## Wake phrase and conversation

Run `node voice-test.mjs` from `apps/web`. Chrome receives simulated final phrases, including unrelated speech, near matches, a separate command and exact or rejected confirmation. The dashboard test uses mock API responses to walk through five turns and check that only three exchanges carry forward. Separate checks cover removing context, hosted fallback isolation and a fresh run.

For a microphone check, try [Hey Jarvis](README.md#hey-jarvis) with spoken submission off. Check that unrelated speech leaves the task empty and that switching tabs disarms listening. Then try [follow-ups](README.md#conversational-follow-ups) with a fictional name and inspect the attached context before submission.

## Phase 2 spoken responses

From `apps/web`, run `node voice-test.mjs` to exercise run details with simulated speech synthesis. Checks cover completed answers, local voice selection, delayed voice discovery, long replies, pause and resume, replay, stop, stale callbacks, errors and closing the panel. For a speaker check, open a non-sensitive completed answer and follow [spoken responses](README.md#jarvis-spoken-responses). Confirm that opening the run stays silent and closing it stops playback.

## Phase 2 voice input

From `apps/web` with npm dependencies and desktop Chrome installed, run `node voice-test.mjs` and `npm.cmd run build`. The test mounts the run form on loopback port 4198 with simulated browser speech events. It checks installation, local recognition flags, preview, cancellation, stale callbacks, permission denial, append, manual submission, incident isolation and cleanup. No microphone or model is used.

For a hardware check, follow [Jarvis voice input](README.md#jarvis-voice-input). Speak a short phrase and compare the transcript with your words. Cancel a second phrase and confirm that the first stays intact. Verify that the run count changes only after submission.

## Day 28

With Docker Desktop running, use `python demo.py --check` to test approval and denial in separate disposable stacks. Run `python demo.py --browser-check --no-build` after that to exercise the guided interface in Chrome. See [demo prerequisites and acceptance checks](DEMO.md).

## Day 27

After building the images with `.\stack.ps1 Up`, run `.\apps\worker\.venv\Scripts\python.exe tests/stack.py` from the repository root. Add `--live` for a host Ollama inference check. Each test uses a random project, random local port, synthetic operator and disposable volume. It checks frontend delivery, credential enforcement, blocked internal routes, worker execution, incident approval, simulated recovery, SSE replay, a second migration, persistence after container recreation and logout. Cleanup affects only that temporary project.

The [workflow](.github/workflows/verify.yml) runs deterministic tests in GitHub Actions, with the hosted fallback and live model disabled. The load suite uses real leases. Version tags and manual runs package images only after tests pass. See [deployment](DEPLOYMENT.md) for the release procedure.

## Day 26

Run `.\tests\queue.ps1 -Load` for the [loopback benchmark and timed worker crash](benchmarks/load.md). Inspect the generated JSON in `tmp/load` for percentiles and recovery evidence. Use `.\tests\queue.ps1` separately for the full queue regression suite. The load switch cannot be combined with live inference.

## Day 25

Run `.\evaluate.ps1` from the repository root to exercise the scripted matrix and recovery checks. From apps/worker run `.\.venv\Scripts\python.exe -m pytest -q tests/test_evaluation.py` for negative cases, scoring and permission checks. Run the [live comparison](benchmarks/README.md) separately from CI.

## Day 24 checks

Run the disposable browser suite below to verify the open timeline moves from queued to waiting for approval, tool timings and approval counts appear, and replay skips previously delivered events. The queue suite checks foreign-run isolation and application-key restrictions. Run Go tests from apps/api and pytest from apps/worker for worker authentication and bounded model discovery.

## Day 21 and browser integration

Run `go test ./...` from apps/api for the signed lab response and controlled failure checks. For a disposable integration run, install the frontend dependencies and Chrome. Start with no incident lab running. From the root in PowerShell run

```powershell
npm.cmd run build --prefix apps/web
if ($LASTEXITCODE) { throw 'Dashboard build failed' }
.\incident.ps1 Up
try {
    $env:AGENTOS_TEST_WEB = '1'
    .\incident.ps1 Test
} finally {
    Remove-Item Env:AGENTOS_TEST_WEB -ErrorAction SilentlyContinue
    .\incident.ps1 Down
}
```

The queue test checks isolation between users, invalid offsets and API-key rejection. Chrome uses a disposable test account, the built UI, Go and a Python worker. It creates an agent, sets permissions, submits an investigation, denies a restart, issues and revokes a test key and checks mobile layout. The subsequent incident test exercises recovery. No personal password is required.

## Days 19 and 20

With a fresh disposable lab and no interactive demo running, run `.\incident.ps1 Up`, then `.\incident.ps1 Test`, then `.\incident.ps1 Down` even if testing fails. The integration test uses an isolated queue database and a test operator. It denies one restart, approves a separate run, checks recovery and exercises an already healthy service. This consumes the simulated fault. For manual approval use the [interactive walkthrough](README.md#run-the-incident-demo).

## Day 18 provider fallback

The regression runner uses HTTPX mock transport for Groq request shape, response validation, redirection, rate limits and failures. Tests cover disabled routing, token and retry exhaustion and interrupted hosted execution. HostedFallback uses two Python processes to exercise a transient local error and an authorized retry with scripted providers. The live switch exercises local Ollama only. No hosted key or external inference is required.

## Day 17 audit and limits

The regression runner checks iteration, retry, tool, token and reservation limits. The isolated queue test rejects oversized checkpoints and premature completion. It checks audit ownership, application-key denial, metadata redaction, approval correlation and database role privileges.

## Day 16 approvals

The disposable queue suite covers session and owner isolation, request substitution, eight concurrent approvals, denial, expiry before and after approval, and revocation before and after a decision. It attempts to skip the tool through completion and checkpoint writes, then forces lease loss before a replacement Python process executes the approved action. Expiry tests advance timestamps in the disposable database.

## Day 15 policy checks

The Week 2 runner includes Go policy tests for identity, permissions, resource restrictions, proposal matching, malformed usage, limits and precedence. The isolated queue test exercises policy replacement rollback, relaxing approval after submission, tightening policy before replay and revocation. It checks for zero executed calls, the exact pending operation, a released lease and manual resume rejection.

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

From `apps/api` run `$env:AGENTOS_TEST_VIDEO=1` then `go test -run TestLiveBraveSelection -count=1` for live YouTube selection with Brave. This contacts YouTube without opening a personal tab.
