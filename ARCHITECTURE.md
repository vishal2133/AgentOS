# Architecture

Native Jarvis uses a Windows offline English grammar during optional speech interruption. Only skip and pause events reach the companion. The Go API owns authenticated memory reads and writes to PostgreSQL, scoped by operator. Saved exchanges only enter local inference. The desktop planning lock serializes writes and deletion.

## Local planning and background speech

Go validates desktop media commands and audits the confirmed ticket before invoking a fixed Windows PowerShell helper. Windows Media Control targets the current player. Core Audio controls the default output. The helper receives only a validated action and optional integer level, never a transcript. It uses built-in Windows APIs to avoid browser debugging access, arbitrary key injection and extra runtime dependencies.

Conversation mode keeps Whisper loaded across up to ten turns. Its audio stream closes before the draft event. The Windows client sends only confident text and up to three earlier exchanges to the authenticated chat route. A fixed Python entry point calls local Ollama with no tools and a 192-token response budget. After Windows speech playback completes and a 450 ms buffer elapses, the client signals the speech process to capture a 15-second follow-up. No signal means no microphone reopening. Stop, desktop lock and listener teardown invalidate pending replies. Conversation context is transient and has no path to desktop confirmation.

The Windows tray client starts an isolated Python process per listening session. Its only outputs to the form are status events and a draft. Faster-Whisper Small uses CPU INT8 inference with six threads so it does not require CUDA libraries or share the GPU with Qwen. WebRTC VAD gates 16 kHz mono speech with a rolling noise estimate, 360 ms pre-roll and gain adjustment. A bounded queue preserves speech during wake inference. Overflow stops capture instead of using a damaged recording.

A wake requires an initial English Hey Jarvis phrase and sufficient recognition confidence. Wake decoding uses no keyword prompt. Separate command decoding uses a longer pause window and app vocabulary hints. Low-confidence drafts are flagged or rejected. One-shot process teardown, stdin EOF, time limits and the Windows lock handler bound capture. Audio remains in RAM. The signed-in companion still uses the Go API for review and execution.

For AI previews Go starts a single fixed Python entry point in the worker virtual environment, with the prompt on stdin and a minimal environment. This keeps provider integration in Python without giving it the operator session or API database credentials. There is one in-flight planning slot, a 50-second model limit, a 55-second process deadline and a 512-token output limit. The command array is untrusted. Go rejects an invalid sequence in full and issues the same short-lived confirmation ticket as for manual commands. No automatic fallback, retry or queued execution is used. Preview data stays transient until a separately confirmed action is audited.

## Native desktop actions

Go validates every step before issuing a session-bound ticket for an ordered plan of up to five actions. Only one plan executes at a time per API process. Every step has a pre-action audit record and an outcome linked by plan ID and position. The first failure, audit uncertainty or cancellation stops further steps. Actions have no automatic retries or rollback. Launch order records Windows process starts, without waiting for windows to load.

File operations use Go directory handles rooted under the operator profile and exclusive creation inside JarvisWorkspace. The API checks path components, file formats, links, read sizes and listing counts. Filenames and contents stay out of the audit metadata. The filesystem owns the documents and PostgreSQL owns the execution audit. There is no model access to documents or interpolation of results into later commands.

The signed-in Windows operator uses a separate synchronous Go route because a queued worker could run unattended, retry a launch or execute on a different host. This route is absent from the tool registry and cannot be invoked by an agent. The default API, containers and restricted rehearsal omit it. No new dependencies or database migrations are needed.

Go parses a bounded command, constructs a fixed destination and retains one ephemeral preview. Confirmation consumes its ticket under a mutex. A PostgreSQL approval audit write precedes a direct executable start with no shell. The API records the outcome with the same random correlation ID and app name. It omits command text, links and search terms. A missing outcome leaves the result uncertain. Restarting invalidates pending tickets. A session credential can authorize both steps, so the preview is an operator review flow, not independent authentication.

## Execution flow

```mermaid
flowchart LR
    UI[Dashboard or API client] -->|Submit or decide| Go[Go API]
    Go -->|Events and results| UI
    Go <-->|Jobs, leases, checkpoints, audit| DB[(PostgreSQL)]
    Worker[Python worker] <-->|Claim, heartbeat, propose, report| Go
    Worker -->|Local inference| Model[Ollama]
    Go -->|Authorized actions| Lab[Incident simulator]
```

1. Go authenticates the caller and commits the run and queued job together. A successful submission means the task entered the queue.
2. Python claims a lease through Go, reports heartbeats and advances the bounded execution loop. PostgreSQL holds durable state across process restarts.
3. Go validates tool arguments, permissions and budgets. A gated action waits for an operator decision. Review the requested action and its evidence before approval.
4. The worker reports progress and the result through Go. Clients can replay committed events after a disconnect. Check the result separately for the answer.

## Restricted rehearsal

The [demo launcher](DEMO.md) starts an independent Compose project with disposable storage. Nginx exposes a loopback HTTPS endpoint. The Go router limits visitor operations and reserves a single investigation in the submission transaction. The worker follows a fixed incident workflow with model access disabled. The simulator receives the approved restart and subsequent health checks. The visitor can decide their own request, so this walkthrough demonstrates the approval flow without establishing independent review.

## Day 27 local deployment

The optional [Compose deployment](DEPLOYMENT.md) uses its own project, volume and credentials. Go serves only inside the Docker networks. Nginx serves compiled React assets and proxies public API and readiness routes on loopback with response buffering disabled for SSE. The worker can reach the host Ollama service on Docker Desktop. Only the migration job and database receive the PostgreSQL administrator credential. The API uses the existing restricted database role. Lab services share only a dedicated network with the API and receive a separate lab key.

The fixed AGENTOS_CONTAINER switch selects service DNS names without accepting arbitrary provider destinations. Native mode remains unchanged. The application images run as non-root users with dropped capabilities. The simulator dependency retains a writable layer for its restart receipt. No Docker socket is mounted. The build context is allowlisted. Delivery uses an explicit file list and image archive, excluding local volumes and credentials.

## Day 24 event delivery

Go reads PostgreSQL every 450 ms per open stream. A workspace stream invalidates dashboard data. Run details replay committed metadata by sequence in pages of 50 and follow new events. Browser fetch supports bearer headers and incremental decoding. Connections rotate inside existing timeouts to revalidate permissions. Interrupted connections retry with backoff capped at ten seconds. This design targets a local console. Large deployments would benefit from shared notifications instead of counting audit rows per subscriber.

Go logs route templates, duration and validated run IDs for run routes. Model responses and tool authorizations record timings in the existing run audit trail. Model timing is removed from checkpoint data before persistence to preserve exact final-result comparisons. Watch checks the local Ollama model list and publishes only fixed status values to the authenticated worker API. Groq configuration never triggers hosted probes. Runtime counters and the latest worker report reset with Go. PostgreSQL retains execution history.

## Operator dashboard

React and TypeScript implement the local console in apps/web. Vite proxies public /v1 requests to the loopback Go service to keep the local client same-origin. Lucide supplies icons. Prettier formats the frontend and Playwright Core tests it in installed Chrome. These packages are isolated from Go and Python. Use the Vite server for local development only.

The bearer token lives in React memory. Go authenticates each request and keeps authorization, database access and human decisions server-side. A single embedded read-only SQL statement gives the operator a consistent summary and run page without exposing raw snapshots. No new migration is needed. The UI polls visible tabs and leaves execution to the worker. Connection status reflects API responses only.

## Days 19 and 20 incident investigation

Python runs a deterministic diagnostic sequence through the existing checkpoint and approval loop. Go checks the committed observations before authorizing a restart. The API must be running but returning 500, the logs must indicate database unavailability and the simulated dependency must return 503. A healthy service needs no action. After recovery the worker checks both endpoints before reporting success.

The lab runs two Go processes in separate containers. The dependency simulates a database over HTTP. Only Go sends signed requests to fixed local endpoints. The worker receives neither the lab key nor Docker access. The dependency records an exclusive receipt before exiting, and Docker's bounded restart policy starts it in healthy mode. The receipt lasts for one disposable container lifetime. PostgreSQL and the external action cannot commit atomically, so a lost response can leave the outcome uncertain. Check health before resetting the lab.

## Day 18 provider fallback

Ollama Qwen3 4B remains primary. Optional Groq fallback uses a fixed [chat endpoint](https://console.groq.com/docs/api-reference) and [openai/gpt-oss-20b](https://console.groq.com/docs/model/openai/gpt-oss-20b). Both adapters share bounded HTTP transport with proxies and redirects disabled. The secondary adapter accepts only one system message and one user message, requests JSON, rejects tool calls and validates model identity and usage. The engine accepts a final decision only from this attempt.

Go stores operator consent in the immutable input, so a changed fallback conflicts on the same idempotency key. Provider selection stays outside prompt data. The worker checks the run consent and local configuration. Go checks consent, the absence of a tool budget and the initial retry checkpoint before committing a hosted start. A worker must receive that acknowledgement before contacting Groq. A crash after that checkpoint keeps the reservation charged and prevents replay of the hosted attempt. The worker process remains a trusted boundary for outbound traffic.

## Day 17 audit and execution limits

The API database role can insert and read audit rows. It cannot update, delete or truncate them. PostgreSQL administrators remain trusted. Operators see their own history, with actor categories for operator sessions, API keys, workers and system actions. The log identifies the account and actor category. Individual credentials and worker identifiers are excluded.

Successful security changes and execution events commit in the same transactions as their audit records. A refused tool request with a valid claim commits a denial record without calling the tool. Invalid credentials without a known owner, malformed requests and stale claims are outside the owner log. The log is separate from the read-scoped progress timeline.

The worker reports cumulative usage. Go validates counters, call order, reservations, limits and completion against durable state. Only the latest reservation can be reconciled on a reply. Earlier interrupted model calls retain their charges. The provider's actual token count still depends on the trusted worker. An expired claim conservatively charges time through lease expiry, which can include time after a crash. Manual resume charges through release. Queue time and approval waiting are excluded.

## Day 16 human approvals

Each request has a UUID and a unique run and result sequence pair. A partial unique index permits one outstanding request per run. The control plane retains the original tool, version, JSON arguments, owner decision and timestamps for review. No approval credential is passed to the worker. This history is separate from the broader Day 17 audit log.

Operator decisions lock the job, run and request. An approval checks the saved proposal and policy, then queues the job atomically. A denial fails the run. The original 15-minute deadline also covers queue delay. A bounded sweep expires up to 32 requests per pass and fences any active claim. Existing Day 15 requests inherit their original creation time.

Execution repeats the policy and lease checks. An open authorization must match the run, step, name, version and JSON arguments even if a gate was relaxed. Consumption, database health probe, tool evidence, checkpoint and event share one transaction. A rollback leaves the grant available until expiry. This guarantee covers the current database-local handler. Future external tools need their own idempotency mechanisms.

## Day 15 deterministic policy

Go holds the job and run locks and a shared agent lock while reading the current policy. Policy replacement locks the same agent exclusively. A shared tool lock protects global enablement. The evaluator compares stored owner and agent identity, the compiled tool and resource schema, both grant versions, the next checkpointed proposal, and call and usage limits. Missing grants and invalid input fail closed. Go rechecks lease and timeout after lock acquisition. Worker-reported token counts remain a trust boundary.

Only ALLOW reaches the compiled handler. DENY takes precedence over approval. REQUIRE_APPROVAL atomically stores the exact tool version, arguments and next result sequence, releases the lease, increments the fence, pauses the run and job, and emits waiting_approval. Python stops processing that claim on HTTP 202.

## Week 2 architecture review

Keep the Go API, Python worker and PostgreSQL queue together in the monorepo. The Python process uses authenticated loopback HTTP to claim work, save steps, request tools, renew leases and report outcomes. Database credentials stay in the control plane. Go owns the locks, authorization and writes. A second queue would introduce another commit boundary without measured need.

| Boundary | Evidence and remaining risk |
| --- | --- |
| Submission | A unique owner/key pair and one transaction protect run, grants, job and queued event. Repeated unkeyed submissions are independent. |
| Ownership | Job and run row locks serialize claims and recovery. Lease checks and increasing fencing tokens reject late writers. A live worker process is required for progress. |
| Replay | The saved tool proposal determines the next eligible call. The review found that an authorized call could previously lack a proposal. Go now rejects missing or mismatched proposals before execution. The database probe, evidence, step and event commit together. Future external actions need operation IDs and independent deduplication. |
| Budgets | Workers account for interrupted model calls. Day 17 added checkpoint validation and elapsed time accounting across attempts. |
| Visibility | Go appends each transition and checkpoint under the job lock in the transaction that made the change. The per-run sequence supports reconnects and separates progress from private results. Heartbeats leave the timeline unchanged. These events do not provide the actor and policy evidence required for a security audit. |

Migration 9 stores compact event metadata in PostgreSQL. Private step content remains sensitive. Define retention before wider deployment. The event endpoint uses bounded JSON polling. Future SSE readers can reuse the sequence cursor without holding a job lock or coupling worker lifetime to a browser.

## Day 11 tool calling

PostgreSQL holds the versioned catalog and operator allowlists. Go binds each supported name and version to a compiled validator and handler. A new run receives a grant snapshot in its submission transaction. Claiming filters the snapshot against current grants, agent archival and global tool availability. Previously queued runs gain no new grants.

Python offers native Ollama functions only when there is room for a follow-up turn. It passes proposals to Go using the existing internal client. Go locks the run and job, verifies worker identity, fence, lease and timeout, rechecks current permissions and counts recorded calls against the snapshot limit. The only handler executes a fixed local read query and records the arguments and response in the same transaction. The worker sends this evidence back as a tool message. A model never receives worker credentials.

The current transaction pattern is limited to short database-local operations. External actions require separate idempotency and recovery designs. Denied requests do not execute or create successful call records.

## Day 10 execution loop

The worker validates the claim, then constructs system instructions from the immutable agent snapshot and a user message containing the task and context. The provider receives a JSON schema for final or revise. Only a user-facing draft goes into a revision turn. No tools are offered. An unexpected proposal fails closed.

Every call consumes one iteration. Only transient errors and rate limits qualify for bounded backoff. Model retries use the same deadline and iteration budget. A retry never resubmits a job. The engine reserves prompt bytes plus framing overhead before each call and caps generation by the remaining budget, context space and 768 tokens. This is an estimate, not exact tokenization. Reported usage replaces the estimate, and an over-budget response is rejected. Failed calls with unknown usage retain a separate reservation.

The Go service persists the final answer or sanitized error via the existing fenced finish transaction. Run results require a separate read permission.

## Day 12 checkpoints

PostgreSQL retains private drafts, proposed calls, evidence, usage and answers as ordered events. Treat database backups as sensitive. Public history contains metadata only. The worker reconstructs messages from the original snapshot and events. An unfinished model call consumes its iteration and reserved tokens. Manual recovery is bounded by 64 claims and 64 checkpoints per run.

Go locks the running job and run before appending, recording a database tool result or requeuing. Each tool result commits with its call. A replacement worker executes only pending calls subject to current authorization. External side effects still require separate idempotency guarantees.

## Day 9 worker boundary

Go selects the earliest eligible job with FOR UPDATE OF j, r SKIP LOCKED, locking both job and run. Skipping locked rows prioritizes concurrency over strict FIFO. Both rows move to running before the transaction commits. Python receives a snapshot after commit and never holds database locks during execution. A second transaction updates both rows only when worker ID, fence, status and lease match.

## Day 13 lease recovery

PostgreSQL measures a 30-second lease. A worker renews every 10 seconds while handling a claim and cancels execution on unconfirmed renewal. Renewal stops after 200 seconds of active ownership. The API with worker credentials scans on startup and every 5 seconds, locking up to 16 expired jobs and runs per transaction with SKIP LOCKED. Each recovery increments the fence, releases ownership and records the reason and retry time in job_failures.

Automatic recovery uses at most four claims including the original and any manual claims. Delays are 2, 4 and 8 seconds. A fourth failure ends the run with attempt_limit. Transient and rate-limited provider calls also require remaining snapshot retries and iterations. The worker saves a retry checkpoint before requesting retry_wait. Permanent errors finish immediately. A crash before any checkpoint starts from the original snapshot. Subsequent claims restore the last saved state. Watch polls every second when idle. Process supervision remains external.

## Day 8 submission boundary

Go authenticates the owner and scope. In a PostgreSQL transaction, it looks up any prior receipt, takes a shared row lock on the active agent, snapshots the API representation, and inserts one run and one job. Failure before commit rolls back both writes. The handler returns 202 after commit. A lost acknowledgement is resolved by replaying the same idempotency key. Status lookup reads the run independently of later agent edits.

Migration 8 adds indexes for expired leases and scheduled retries and grants the API permission to update available_at. Cancellation remains future work.

## Week 1 architecture review

The current Go process serves HTTP, authenticates users and keys, and stores agent definitions in PostgreSQL. Python can parse the returned JSON and call a local model. The integration test passes synthetic JSON over stdin. Production job dispatch and tool execution are still pending.

| Finding | Impact | Decision |
| --- | --- | --- |
| Go checks scopes and binds SQL operations to the credential owner. | An agent ID alone confers no access. | Carry the authenticated owner into run creation. Recheck ownership on every run read and cancel. |
| Agent definitions are mutable. | A queued run could acquire different instructions or limits after a PATCH. | Store a validated snapshot with the run in the same transaction as the job. |
| The gateway bounds a single request. Input tokens also consume budget. | The output cap cannot guarantee the total run budget. | Before enabling runs, account for input, reserve output and share one deadline across calls and retries. |
| Model proposals only validate name and argument shape. | An allowed name can still contain an unauthorized target. | Keep execution disabled until Go validates arguments, resources and required approvals. Never give a worker the API database role or Docker socket. |
| Login throttling is process-local and key listing is unbounded. | Resource limits will not hold across replicas or large key collections. | Keep the deployment local. Add pagination and request limits before a public demo. |
| The Go and Python limit definitions are maintained separately. | Changes can drift between components. | Run the integration check after changing either contract. |

## Target component boundary

```text
Client / Dashboard
       |
Go control plane (API, auth, policies, jobs, approvals, audit)
       |
PostgreSQL (system of record and durable job queue)
       |
Python execution workers (agent runtime and model adapters)
       |
Ollama model inference -> proposed actions -> Go authorization -> approved resources
```

The Python worker may request a tool operation but cannot authorize it. The Go control plane makes the final deterministic policy decision and records the audit event.

## Python gateway

The asynchronous Provider protocol takes a Request and returns a Response. OllamaProvider sends one non-streaming request to loopback with proxies and redirects disabled. MockProvider replays scripted results or failures. Only the adapter handles Ollama wire fields. The smoke check runs independently of the Go API.

The adapter checks tool names and the shape of argument objects. Proposals remain untrusted. Full argument schema checks, resource authorization and approvals belong at the Go tool boundary. Future callers must handle truncation, count usage against the remaining run budget and restrict retries to eligible failures.

## Guiding constraints

- Monorepo; HTTP/JSON between control and execution planes.
- PostgreSQL is the initial durable queue; do not add Redis without a demonstrated requirement.
- Tools are predefined and schema-validated; arbitrary command execution is out of scope.
- Agents have explicit iteration, time, cost, and tool-use limits.

Jarvis chat routing runs in Python with per-request cloud consent. Go binds browser choice to the original command and validates the video ID returned by the isolated Playwright helper before opening a watch URL.
