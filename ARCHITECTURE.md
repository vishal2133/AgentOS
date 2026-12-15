# Architecture

## Week 2 architecture review

Keep the Go API, Python worker and PostgreSQL queue together in the monorepo. The Python process uses authenticated loopback HTTP to claim work, save steps, request tools, renew leases and report outcomes. Database credentials stay in the control plane. Go owns the locks, authorization and writes. A second queue would introduce another commit boundary without measured need.

| Boundary | Evidence and remaining risk |
| --- | --- |
| Submission | A unique owner/key pair and one transaction protect run, grants, job and queued event. Repeated unkeyed submissions are independent. |
| Ownership | Job and run row locks serialize claims and recovery. Lease checks and increasing fencing tokens reject late writers. A live worker process is required for progress. |
| Replay | The saved tool proposal determines the next eligible call. The review found that an authorized call could previously lack a proposal. Go now rejects missing or mismatched proposals before execution. The database probe, evidence, step and event commit together. Future external actions need operation IDs and independent deduplication. |
| Budgets | Workers account for interrupted model calls and preserve saved usage. Active time since the last checkpoint can be lost. Go trusts worker-reported usage. Review strict checkpoint validation and elapsed time before enabling higher-risk tools. |
| Visibility | Go appends each transition and checkpoint under the job lock in the transaction that made the change. The per-run sequence supports reconnects and separates progress from private results. Heartbeats leave the timeline unchanged. These events do not provide the actor and policy evidence required for a security audit. |

Migration 9 stores compact event metadata in PostgreSQL. Private step content remains sensitive. Define retention before wider deployment. The event endpoint uses bounded JSON polling. Future SSE readers can reuse the sequence cursor without holding a job lock or coupling worker lifetime to a browser.

## Day 11 tool calling

PostgreSQL holds the versioned catalog and operator allowlists. Go binds each supported name and version to a compiled validator and handler. A new run receives a grant snapshot in its submission transaction. Claiming filters the snapshot against current grants, agent archival and global tool availability. Previously queued runs gain no new grants.

Python offers native Ollama functions only when there is room for a follow-up turn. It passes proposals to Go using the existing internal client. Go locks the run and job, verifies worker identity, fence, lease and timeout, rechecks current permissions and counts recorded calls against the snapshot limit. The only handler executes a fixed local read query and records the arguments and response in the same transaction. The worker sends this evidence back as a tool message. A model never receives worker credentials.

The current transaction pattern is limited to short database-local operations. External actions require separate idempotency, approval and recovery designs. Denied requests do not execute or create successful call records. Full audit history and approval workflows remain pending.

## Day 10 execution loop

The worker validates the claim, then constructs system instructions from the immutable agent snapshot and a user message containing the task and context. The provider receives a JSON schema for final or revise. Only a user-facing draft goes into a revision turn. No tools are offered. An unexpected proposal fails closed.

Every call consumes one iteration. Only transient errors and rate limits qualify for bounded backoff. Model retries use the same deadline and iteration budget. A retry never resubmits a job. The engine reserves prompt bytes plus framing overhead before each call and caps generation by the remaining budget, context space and 768 tokens. This is an estimate, not exact tokenization. Reported usage replaces the estimate, and an over-budget response is rejected. Failed calls with unknown usage retain a separate reservation.

The Go service persists the final answer or sanitized error via the existing fenced finish transaction. Run results require a separate read permission.

## Day 12 checkpoints

PostgreSQL retains private drafts, proposed calls, evidence, usage and answers as ordered events. Treat database backups as sensitive. Public history contains metadata only. The worker reconstructs messages from the original snapshot and events. An unfinished model call consumes its iteration and reserved tokens. Only active time through the last saved boundary is charged on resume. In-flight time after that boundary is lost. Recovery is capped at 64 claims and 64 events per run.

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
