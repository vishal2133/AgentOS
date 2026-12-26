# Roadmap

## Phase 2 · Jarvis

Days 43 and 44 add [continuous local conversation and automatic spoken replies](README.md#hands-free-conversation-and-automatic-replies) in the Windows companion.

Days 41 and 42 add [local Faster-Whisper Small and improved wake detection](README.md#windows-background-assistant) to the Windows companion. Chrome uses its own speech engine.

Days 39 and 40 add [natural language planning](README.md#jarvis-local-ai-planner) and [Windows background wake detection](README.md#windows-background-assistant) with operator confirmation.

Days 37 and 38 add [workspace files and ordered desktop actions](README.md#jarvis-files-and-multi-step-commands) with one operator review and per-step results.

Days 35 and 36 add [Windows app launches and Chrome navigation](README.md#jarvis-desktop-commands). Automatic video selection by title and playback verification remain future work.

Day 31 added [on-device English dictation](README.md#jarvis-voice-input) to the local task form. Day 32 added [local playback controls](README.md#jarvis-spoken-responses) for completed answers. Days 33 and 34 added [Hey Jarvis](README.md#hey-jarvis) and [same-agent follow-ups](README.md#conversational-follow-ups).

## Long-term goal

Build JARVIS as a voice-first personal assistant powered by AgentOS. A future milestone is a spoken request to find a channel on YouTube, play a selected video and confirm playback. Browser and desktop integrations should expose narrow, validated actions through the tool registry, preserve operator control over sensitive actions and verify results.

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

## Day 15 Deterministic policy engine (complete)

Go evaluates deny-by-default tool permissions and persists approval pauses. Day 16 adds human approval workflows.

## Day 16 Human approval workflows (complete)

Operator review, approval and denial, automatic expiry, policy revalidation and one-time consumption. Day 17 covers audit logging and execution limits.

## Day 17 Audit logging and execution limits (complete)

Operator audit history, transactional security events, checkpoint usage checks and cumulative execution time across recovery. Day 18 covers secondary provider support and fallback.

## Day 18 Secondary provider and fallback (complete)

Optional single hosted retry for explicitly authorized text-only tasks. Day 19 covers restricted DevOps tools.

## Day 19 Restricted DevOps tools (complete)

Five diagnostics and an approval-only restart scoped to a disposable lab.

## Day 20 Incident investigation (complete)

Checkpointed investigation, operator decision, recovery probes and incident report. Day 21 covers security tests and controlled failures.

## Day 21 Security and failure review (complete)

Operator isolation, controlled lab transport failures and Week 3 handover.

## Days 22–23 React dashboard (complete)

Local operator console, agent and tool permissions, runs, approvals, credentials, model usage and audit events. Day 24 adds streaming and observability.

## Day 24 Live execution and observability (complete)

Authenticated execution streams, replay, worker health, model and tool latency and owner-scoped operational metrics. Next up is Day 25 evaluation.

## Day 25 Incident evaluation (complete)

Compare rules, fixed-log Qwen and a tool-using agent on six controlled incidents. Record failures and score recovery separately. Day 26 covers load and recovery tests.

## Day 26 Load and recovery tests (complete)

Ten concurrent worker slots, API latency distributions, queue and execution timings, SSE reconnection, worker crash and timed checkpoint recovery. Next is Day 27 Docker deployment and CI/CD.

## Day 27 Docker deployment and CI/CD (complete)

Local Compose stack, optional incident services, automated checks and downloadable image bundles for tags and manual builds. Day 28 evaluates a restricted demo independently of the personal stack.

## Day 28 restricted demo evaluation (complete)

The [local rehearsal](DEMO.md) gives one visitor a single synthetic incident and an approval decision. Keep hosting on hold until visitor isolation and public deployment requirements are met.

## Day 29 documentation (complete)

[Setup, first run and troubleshooting](README.md) cover the supported local environments. Day 30 covers verification, release and handover.

## Day 30 verification and handover (complete)

The [handover](HANDOVER.md) records verification results, the local release candidate and remaining publication steps.

## MVP milestones

1. Backend foundation: schema, migrations, authentication, agent configuration, provider contract.
2. Execution infrastructure: durable jobs, workers, bounded agent loop, tools, checkpoints, recovery.
3. Security and DevOps capability: deterministic policy, approvals, audit, restricted diagnostic tools.
4. Release readiness: dashboard, events, evaluation, load/failure tests, Docker, CI, documentation.

Days 45 and 46 implemented optional Groq chat routing and Brave-first YouTube selection.
