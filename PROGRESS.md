# Progress

## Current stage

Days 43 and 44 add opt-in [hands-free conversations](README.md#hands-free-conversation-and-automatic-replies). Live two-turn local model recall and speech synthesis to memory passed. Physical microphone and speaker interaction remains a manual check.

Days 41 and 42 add [local Faster-Whisper Small and improved wake detection](README.md#windows-background-assistant) to the Windows companion. Chrome uses its own speech engine.

Days 39 and 40 add an optional [local planner](README.md#jarvis-local-ai-planner) and [Windows tray listener](README.md#windows-background-assistant). A live Qwen proposal and synthesized offline wake check passed. Physical microphone and interactive tray behavior remain manual checks.

Days 37 and 38 add a dedicated Windows file workspace and plans of up to five steps. See [examples and limits](README.md#jarvis-files-and-multi-step-commands).

Days 35 and 36 add operator-confirmed desktop commands, web search, channel navigation and video links on Windows. See [Jarvis setup](README.md#jarvis-desktop-commands). Launch tests use a substitute process starter.

Days 33 and 34 added opt-in local wake listening and session-based follow-ups. The dashboard build and Chrome simulations passed. The Python engine and local Qwen recalled a fictional app name from a prior exchange. Physical wake recognition remains a manual check.

Day 32 added [spoken responses](README.md#jarvis-spoken-responses). Chrome playback simulations and the production build passed. A muted Chrome check completed a phrase using Microsoft David. Audible output remains a hardware check.

Phase 2 started with [Jarvis dictation](README.md#jarvis-voice-input). The production dashboard builds and Chrome simulation passes. Physical microphone recognition remains to be checked.

## Phase 1

Day 30 completed local verification, packaging and [project handover](HANDOVER.md). Publication is pending. The release candidate is for local use.

## Documentation

Day 29 completed the [operator guide](README.md), [development reference](DEVELOPMENT.md) and [execution flow](ARCHITECTURE.md). Day 30 covers final verification, release and handover.

Day 28 completed the [restricted demo evaluation](DEMO.md). The local HTTPS walkthrough passed both decision paths and browser checks. Public hosting remains on hold.

## Deployment

Day 27 adds [Docker deployment and continuous delivery](DEPLOYMENT.md). The isolated stack passed a local incident investigation, SSE replay, host Qwen inference and persistence after recreation. GitHub Actions has been linted locally. Hosted execution awaits a push. Day 28 evaluates a separate restricted demo. The [long-term goal](ROADMAP.md#long-term-goal) remains a voice-first JARVIS assistant.

Day 26 [load testing and crash recovery](benchmarks/load.md) met the submission and status latency target in two trials and recovered all ten interrupted jobs per trial. Day 25 [incident evaluation](benchmarks/README.md) measures model behavior separately.

## Week 3 handover

Day 21 verified owner isolation and controlled lab failures including timeouts, redirects, malformed, oversized and unsigned responses. The disposable lab exercised denial, approval, recovery and the already healthy path. Keep the lab separate from real infrastructure. A restart receipt is bound to the lifetime of its container. Continue using migration 13 and the Go API as the sole database boundary.

Days 19 and 20 add six restricted tools and a [local incident investigation](README.md#run-the-incident-demo). Migration 13 is current. Day 21 covers security and failure testing. Day 18 hosted fallback remains tested with simulated Groq requests only.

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

Days 45 and 46 added opt-in Groq chat routing, explicit Chrome overrides and confirmed YouTube video selection. Tested local Qwen and live Brave selection with mocked Groq responses.
