# API

## Local conversation

On the native Jarvis API an operator session can send `{"question":"What is my project called?","memory":true}` to `POST /v1/desktop/chat`. The API rejects auto routing and nonempty client history with memory enabled. Memory retains up to 100 exchanges and 16 short user profile statements. The server selects relevant prior messages for local inference. `GET /v1/desktop/memory` returns chronological `history` and a `profile` string array. `DELETE /v1/desktop/memory` clears both and returns 429 if inference is busy. Both routes reject API keys.

On the Jarvis-enabled Windows API, POST `{"question":"What is my project called?","history":[{"question":"Remember Cedar Finch","answer":"Got it."}]}` to `/v1/desktop/chat` using the operator session. The response contains `answer`, `provider` and `reason`. Optional `"auto":true` permits hosted routing when a Groq key is configured. Questions and answers are bounded to 1000 characters each with up to three previous exchanges and a 32 KiB request limit. The endpoint shares the local planner inference slot and returns 429 when busy. Chat requires operator authentication and cannot execute actions.

## Desktop actions

For media commands send a desktop preview with `plan:true`. The returned step has `operation:"media"`, `app:"Windows"` and a validated `control`. Confirm the one-use ticket through the normal operator endpoint. Media commands accept only the fixed controls described in the README. Generated planner proposals cannot authorize them.

With the native Windows Jarvis API, an operator may POST `{"command":"I need a text editor"}` to `/v1/desktop/plan`. This accepts up to 1000 characters. Exact video selections bypass inference. Other proposals use local Qwen. A video step includes a one-based `pick` and a YouTube listing URL resolved only on confirmation. On success, show all returned steps and confirm the ticket through the same endpoint used for exact previews. The server rejects unsupported proposals with 422, concurrent generation with 429 and provider failures with 503. No execution occurs during generation.

For file operations and sequences send `{"plan":true,"command":"Create note Ideas saying Hello then read note Ideas"}` to the preview endpoint. Review the entire `steps` array before confirming the ticket. A bad step rejects the whole preview. One plan can run at a time. A new preview replaces the previous unconfirmed ticket.

For plans check the response body even on HTTP 200. A stopped plan lists attempted steps in order. Possible result statuses are `completed`, `failed`, `blocked` and `uncertain`. Steps without a corresponding result were skipped. Outputs may contain private text. Avoid logging them. Earlier clients without the plan flag can request only a single application or browser launch.

The full dashboard exposes a boolean `desktop` capability. On the opt-in native Windows API, an operator session can POST `{"command":"Open Calculator"}` to `/v1/desktop/preview`. The response contains a normalized action and an opaque ticket. Show the action to the operator before POSTing only `{"ticket":"…"}` to `/v1/desktop/confirm`. No generic argument, path or URL override is accepted. See [command examples](README.md#jarvis-desktop-commands).

The latest preview replaces any earlier one. Tickets are session-bound, single-use and valid for 60 seconds. Invalid commands return 400. Stale tickets return 409 and attempts within two seconds of a launch return 429. A Windows start failure returns 502. On a timeout or 503, check the desktop and audit history before making another request. Success reports process start only.

For the development server, start with [first local login](#first-local-login), then [create an agent](#agent-management), [submit a run](#submit-and-inspect-a-run) and [read the answer](#read-the-answer). Keep the same PowerShell session for examples that reuse variables.

## Restricted demo API

Only the [disposable rehearsal](DEMO.md) exposes `POST /v1/demo/run`. Use the visitor session with an empty body and no query parameters. Go supplies the task and grants. A successful response returns HTTP 202 with `run_id` and `status`. Invalid input returns 400, a consumed quota returns 429 and unavailable provisioning returns 503. Signing out does not reset the quota.

The visitor can sign in and out, read the dashboard, inspect approvals, approve or deny, and read run results, events and streams. Agent editing, API key issuance and free-form submissions are unavailable. The remaining examples describe the full application.

## Live streams and metrics

- `GET /v1/runs/{id}/stream` takes the same owner session or runs:read key as event history. Each SSE execution event has an ID matching its sequence and JSON metadata matching the REST history. Pass the last processed sequence in Last-Event-ID or the after query parameter. The header takes precedence.
- `GET /v1/dashboard/stream` accepts only an operator session. The changed event carries an empty object and the operator's committed run audit count. Refresh the current view on change.
- `GET /v1/metrics` accepts only an operator session. The runs object covers the latest 100 submissions, including mean timings in milliseconds. Success uses completed and failed runs. Tool and provider samples require a recorded timing. Token counts use reported result usage. API call count and mean latency are process-wide since startup. Provider status is the latest Watch report, or null when stale.

Send the bearer token in the Authorization header. Streams rotate after four seconds or close on terminal execution events. Reconnect with the last received ID. No prompts, credentials or model output appear in event frames.

## Dashboard

`GET /v1/dashboard?offset=0` requires an operator session. It returns owner-scoped run totals, the count of registered agents, current tool policies, lab configuration, seven UTC submission days with activity and a 50-run page ordered newest first. Missing days have zero submissions. The offset applies only to runs. Queued includes retry waits. Pending counts runs waiting for approval. The response omits task text, instructions and result answers. Inspect an individual result through its existing endpoint.

## Incident workflow

With the [lab running](README.md#run-the-incident-demo), an operator session can POST `{"task":"Investigate HTTP 500","workflow":"incident"}` to `/v1/agents/{id}/runs`. Reserve at least four iterations and eight tool calls. Hosted fallback is incompatible. The API binds the run to the lab instance. Ordinary runs retain their usual tool selection.

Grant the following five reads via `allow`. Each tool accepts exactly one argument named `service`.

| Tool | Required service | Result |
| --- | --- | --- |
| get_container_status | demo-api | Running process |
| check_service_health | demo-api | HTTP status |
| get_application_logs | demo-api | Recent sanitized observations |
| get_resource_metrics | demo-api | Memory bytes and cumulative CPU microseconds |
| check_dependency_health | demo-db | HTTP status |

Place `restart_test_container` in `require_approval` only. It accepts only `{"service":"demo-db"}`. The pending approval includes an `evidence` summary. The worker resumes through the normal approval flow.

## Optional Groq fallback

The default `.\start.ps1 Watch` keeps inference local. Hosted fallback requires both a configured worker and an operator session explicitly adding `"fallback":"groq"` to a new submission. A key in the environment alone never enables it. The operator consents to sending the agent instructions, system rules, task and full context to Groq. Review those fields first. Hosted use may incur charges under your account. AgentOS does not check billing or remaining free quota.

To opt in, run `.\start.ps1 Watch -GroqFallback`. The launcher prompts securely if GROQ_API_KEY is absent, then restores the original environment on exit. If providing the key yourself, set it in the worker terminal only. This alternative clears it when the worker exits.

```powershell
$secret = Read-Host 'Groq key' -AsSecureString
try {
    $env:GROQ_API_KEY = [System.Net.NetworkCredential]::new('', $secret).Password
    .\start.ps1 Watch -GroqFallback
} finally {
    Remove-Item Env:GROQ_API_KEY -ErrorAction SilentlyContinue
    $secret.Dispose()
}
```

In a separate terminal use the login example to obtain `$admin`. Use a text-only agent with max_tool_calls 0, max_retries at least 1, max_iterations at least 2 and enough tokens for both attempts. Application keys cannot opt in. The following request authorizes one hosted retry only for this submission.

```powershell
$body = @{task='Name a primary color'; fallback='groq'} | ConvertTo-Json
$receipt = Invoke-RestMethod "$base/agents/$($agent.id)/runs" -Method Post -Headers $admin -ContentType application/json -Body $body
```

Ollama runs first. Only a transient failure or rate limit on that first attempt qualifies. The retry uses the existing queue and budgets. If a local-only worker claims it, the retry stays local. Use consistent settings across workers for predictable routing. The audit log records fallback.authorized and provider.attempt. An attempt records authorization to start, without confirming delivery.

## Audit history

Use an operator session to call `GET /v1/audit`. The response contains up to 50 events for the session owner in descending ID order. Use `?run_id=<uuid>` for a single run and `before=<id>` for older records. Application keys cannot read this endpoint.

```powershell
$history = Invoke-RestMethod "$base/audit" -Headers $admin
$history.events | Format-Table id, created_at, actor, event_type, run_id
if ($history.events.Count -eq 50) {
    $older = Invoke-RestMethod "$base/audit?before=$($history.events[-1].id)" -Headers $admin
}
Invoke-RestMethod "$base/audit?run_id=$($receipt.run_id)" -Headers $admin | ConvertTo-Json -Depth 6
```

Audit history starts at migration 12. Event metadata includes identifiers, policy decisions, reasons and counters. Prompts, credentials, model text, tool arguments and tool responses stay outside the log. Run history remains available separately through the events endpoint.

Worker checkpoints must include all six nonnegative usage counters. Go checks the saved run limits, turn order and accumulated usage before accepting a checkpoint. Completing a run requires the same JSON result as the final checkpoint. A failed run can still report failure after exhausting its time budget.

## Tool policy

An operator replaces the whole policy with `PUT /v1/agents/{id}/policies`. The required `allow` list and optional `require_approval` list must be disjoint. Unknown, disabled or duplicate tools reject the entire update. Omitted tools are denied. Existing allow-only requests continue to work.

| Body | Effect on new runs |
| --- | --- |
| `{"allow":[]}` | Deny all tools |
| `{"allow":["check_health"]}` | Permit a validated check of agentos-db |
| `{"allow":[],"require_approval":["check_health"]}` | Pause before checking agentos-db |

Both the grant saved at submission and current policy must permit the same version. Either can require approval. Revocation blocks execution. The service and arguments must match the next saved proposal, and all execution limits still apply.

## Human approvals

Use an operator session from the login example. Application keys cannot view or decide requests. The owning operator can review the exact action, run, agent, sequence, version, arguments and expiry. This example assumes the agent has a tool budget and a follow-up iteration available.

```powershell
$policy = "$base/agents/$($agent.id)/policies"
Invoke-RestMethod $policy -Method Put -Headers $admin -ContentType application/json -Body '{"allow":[],"require_approval":["check_health"]}'
# Submit a new health-check task with Watch running, then review its request.
$pending = Invoke-RestMethod "$base/approvals?status=pending" -Headers $admin
$pending.approvals | ConvertTo-Json -Depth 8
$id = [guid](Read-Host 'Enter the reviewed approval ID')
```

Choose **one** decision for that ID. To authorize the displayed operation, run

```powershell
Invoke-RestMethod "$base/approvals/$id/approve" -Method Post -Headers $admin
```

To reject it, run

```powershell
Invoke-RestMethod "$base/approvals/$id/deny" -Method Post -Headers $admin
```

GET /v1/approvals returns the newest 50 entries, including history. Use offset=50 for the next page. Optional status values are pending, approved, consumed, denied and expired. Compare status with run_status. An approved action can still fail if permissions change. A consumed action has committed its tool result.

Decisions take an empty body or `{}`. Approval requeues the run. The worker must consume the authorization within 15 minutes of the original request. Denial and expiry fail an active run with approval_denied or approval_expired. The API checks expiry every five seconds and rejects late decisions and execution immediately. Foreign requests return 404. Duplicate, expired or currently unauthorized approvals return 409. A revoked pending request may still be denied.

## Execution events

An owner session or key with `runs:read` can poll `GET /v1/runs/{id}/events?after=0`. After submitting a run, use the following commands.

```powershell
$eventsUrl = "$base/runs/$($receipt.run_id)/events"
$page = Invoke-RestMethod $eventsUrl -Headers $admin
$page.events | Format-Table
# Repeat these two lines to read the next page.
$page = Invoke-RestMethod "${eventsUrl}?after=$($page.next_after)" -Headers $admin
$page.events | Format-Table
```

Pages contain at most 50 events in ascending run-local sequence order. An empty page retains the cursor. The initial queued event has attempt 0. A queued event after execution indicates manual resume. Checkpoint events reference a step. A final checkpoint means an answer was saved. Wait for completed or failed before reading the outcome with runs:result. Migration 9 seeds one observed status for existing jobs. Their earlier transitions are unavailable.

The worker must checkpoint a tools proposal before requesting a call. Go matches the next pending name and arguments and rechecks the current grant, version, schema, budget and lease.

## Resume an interrupted run

Use the operator session and receipt from the submission example. Confirm the worker was interrupted first. Resuming immediately invalidates the existing worker's claim.

```powershell
$run = "$base/runs/$($receipt.run_id)"
$history = Invoke-RestMethod "$run/steps" -Headers $admin
$history.steps | Format-Table
if (!$history.steps.Count) { throw 'No checkpoint available' }
$body = @{sequence=$history.steps[-1].sequence} | ConvertTo-Json
Invoke-RestMethod "$run/resume" -Method Post -Headers $admin -ContentType application/json -Body $body
.\start.ps1 Worker
Invoke-RestMethod "$run/result" -Headers $admin | ConvertTo-Json -Depth 6
```

History requires runs:read or an operator session. Only an owner session can resume. A stale sequence, queued, retry_wait or terminal run returns 409. With the API and Watch running, expired jobs recover automatically even before the first checkpoint. The worker takes the next eligible job, which may be an earlier submission.

POST /internal/jobs/{id}/heartbeat accepts the service bearer token and a JSON body containing worker_id and fencing_token. Success returns 204. A stale or expired claim returns 409. POST /internal/jobs/{id}/finish accepts outcome retry for transient and rate_limit errors backed by a current retry checkpoint. Check run status for retry_wait. Keep polling the original run ID.

Internal claims include ordered steps with private payloads. POST /internal/jobs/{id}/steps requires the worker receipt, next sequence, kind and payload with usage. Tool requests also require the next sequence. Only Go records tool_result.

## First local login

With the migrated server running on port 18080, open another PowerShell window at the project root. Run bootstrap once. It refuses to overwrite an existing operator. Store the displayed password in a password manager immediately. There is no recovery endpoint.

```powershell
.\dev.ps1
Set-Location apps/api
go run . -bootstrap
```

For each login, enter that password at the masked prompt. Keep credentials out of shell history, screenshots and chat.

```powershell
$base = 'http://127.0.0.1:18080/v1'
$credential = Get-Credential -UserName operator -Message 'AgentOS local operator'
$session = Invoke-RestMethod "$base/auth/login" -Method Post -ContentType application/json -Body (@{password=$credential.GetNetworkCredential().Password} | ConvertTo-Json)
$admin = @{Authorization="Bearer $($session.token)"}
$issued = Invoke-RestMethod "$base/api-keys" -Method Post -Headers $admin -ContentType application/json -Body '{"name":"demo","scopes":["identity:read"]}'
$app = @{Authorization="Bearer $($issued.key)"}
Invoke-RestMethod "$base/auth/me" -Headers $app
Invoke-RestMethod "$base/api-keys" -Headers $admin
Invoke-RestMethod "$base/api-keys/$($issued.metadata.id)" -Method Delete -Headers $admin
Invoke-RestMethod "$base/auth/logout" -Method Post -Headers $admin
Remove-Variable credential,session,admin,issued,app
```

The example revokes its demo key. For a persistent integration, save the one-time `key` response securely before clearing variables and omit the DELETE. The list only returns metadata. Logout ends one operator session. Issued keys stay active until revoked.

Standard bearer sessions expire after eight hours. The local dashboard at `http://127.0.0.1:5173` supports `remember: true` on login. This issues a 30-day HttpOnly, SameSite=Strict cookie scoped to /v1/ and returns the marker `dashboard`. Same-origin requests must also send `Authorization: Bearer dashboard`. GET /v1/auth/me validates a remembered session. Logout revokes it and clears the cookie. The restricted demo has no persistent login. Only sessions may create or revoke keys. Keys support `identity:read` for /auth/me and `keys:read` for the owner's key list. Login allows ten attempts per rolling minute per process. JSON input is limited to 4096 bytes. Expect 400 for invalid bodies, 401 for missing or invalid credentials, 403 for insufficient scope and 503 for database errors.

## Agent management

Run the login example above through the line that sets `$admin`. Use that active session for the following example. It stores a definition without starting a run.

```powershell
$body = @{
    name = 'DevOps Investigator'
    instructions = 'Investigate failures using approved diagnostics. Cite the evidence.'
    limits = @{ max_iterations = 6 }
} | ConvertTo-Json
$agent = Invoke-RestMethod "$base/agents" -Method Post -Headers $admin -ContentType application/json -Body $body
$url = "$base/agents/$($agent.id)"
Invoke-RestMethod "$base/agents?limit=25&offset=0" -Headers $admin
Invoke-RestMethod $url -Method Patch -Headers $admin -ContentType application/json -Body '{"limits":{"max_retries":0}}'
Invoke-RestMethod $url -Headers $admin
# Optional archive
# Invoke-RestMethod $url -Method Delete -Headers $admin
Invoke-RestMethod "$base/auth/logout" -Method Post -Headers $admin
Remove-Variable credential,session,admin
```

Operator sessions can manage all their own definitions. Application keys need `agents:read` for GET. Issue both `agents:read` and `agents:write` for mutations because the responses include instructions. No scope here grants tool access.

POST requires a nonblank name (80 characters maximum) and instructions (3000 maximum). The entire encoded request must fit 4096 bytes. Active names are unique per owner ignoring case (409 on conflict). PATCH updates only supplied fields, including nested limits. Empty changes, nulls, unrecognized fields and unsupported models return 400. Only `model_config.provider=ollama` and `model_config.model=qwen3:4b` are supported and defaulted. List returns an agents array newest first, default 25, maximum 100. DELETE archives the record and releases its name. Archived and foreign IDs return 404.

| limits field | Default | Allowed |
| --- | --- | --- |
| max_iterations | 10 | 1–10 |
| max_tool_calls | 15 | 0–15 |
| timeout_seconds | 180 | 1–180 |
| token_budget | 8192 | 1–32768 |
| max_retries | 2 | 0–3 |

The token budget is cumulative across a future run. Model context size is separate. Enforcement during runs belongs to the future execution engine.

## Tool registry

Use an active operator session and an existing agent before logout. GET /v1/tools also accepts a key with tools:read. Only operator sessions can replace an allowlist or toggle a tool. New agents have no grants. PUT replaces the entire list. An invalid replacement leaves the previous policy intact.

```powershell
Invoke-RestMethod "$base/tools" -Headers $admin | ConvertTo-Json -Depth 10
$policy = "$base/agents/$($agent.id)/policies"
$url = "$base/agents/$($agent.id)"
Invoke-RestMethod $policy -Method Put -Headers $admin -ContentType application/json -Body '{"allow":["check_health"]}'
Invoke-RestMethod $url -Method Patch -Headers $admin -ContentType application/json -Body '{"limits":{"max_tool_calls":1,"max_iterations":2}}'
$payload = '{"task":"Check the health of the agentos-db service using the available tool. /no_think"}'
$receipt = Invoke-RestMethod "$base/agents/$($agent.id)/runs" -Method Post -Headers $admin -ContentType application/json -Body $payload
```

Run a [worker batch](DEVELOPMENT.md#concurrent-workers) and read the answer using the receipt below. The tool checks whether Go can execute a fixed SELECT 1 on its own PostgreSQL connection. A successful probe establishes connectivity at that moment. It does not inspect other databases, performance or container health. Model answers can be inaccurate. Check the tool call count.

To revoke this agent's permissions, PUT `{"allow":[]}` to the policy URL. To disable the tool across the local instance, PATCH `/v1/tools/check_health` with `{"enabled":false}`. Re-enabling restores existing grants that still match the registered version. Submit a fresh run after a new grant.

## Submit and inspect a run

Use an active operator session and the agent from the previous example before logout. API keys can instead have independent `runs:submit` and `runs:read` scopes. Run submission does not grant tool permissions.

```powershell
$headers = $admin.Clone()
$headers['Idempotency-Key'] = [guid]::NewGuid().ToString()
$payload = '{"task":"Investigate backend errors","context":{"service":"sample-backend"}}'
$receipt = Invoke-RestMethod "$base/agents/$($agent.id)/runs" -Method Post -Headers $headers -ContentType application/json -Body $payload
Invoke-RestMethod "$base/runs/$($receipt.run_id)" -Headers $admin
```

POST returns 202 after commit with run_id, status and status_url. The Location header points to the same status resource. The task must be nonblank. Context is an optional object. The entire body fits within 4096 bytes. Avoid secrets because inputs persist. GET returns owner-scoped metadata without the prompt or snapshot. Runs remain queued until a worker claims them.

For a timeout or 503, retry only the POST with the original headers and body. Keep the key across client restarts if retries must survive a crash. Omit the key only for independent submissions. Keys accept 1–128 ASCII letters, digits, dots, underscores, colons or hyphens. Each key is reserved for its owner while its run exists. Task whitespace at the edges is trimmed, absent or null context becomes an empty object, and PostgreSQL compares JSONB values independent of object key order. A different agent or input with the same key returns 409. Matching retries return the original run ID and current status even after archival.

## Read the answer

After a worker batch, use the operator session or a key with `runs:result`. The existing `runs:read` scope only grants metadata access. Model answers can repeat sensitive input. Treat them as untrusted text.

```powershell
Invoke-RestMethod "$base/runs/$($receipt.run_id)/result" -Headers $admin | ConvertTo-Json -Depth 6
```

The route returns status and result. The result is null while pending. A successful engine run returns answer and usage. A controlled failure returns an error code and usage when available. A missing run or a run belonging to another owner returns 404.

## Internal worker API

Routes are disabled unless the Go process receives AGENTOS_WORKER_TOKEN, a dedicated random 32-byte secret encoded as 64 lowercase hex characters. Use this bearer token only with trusted local workers. Holders can claim jobs across owners. Keep it out of application clients, shell history and public proxies.

- POST /internal/jobs/claim accepts `{"worker_id":"slot_1"}`. A 200 response contains job metadata, input and agent snapshot. A 204 response means no eligible unlocked job.
- POST /internal/jobs/{id}/tools accepts `{"worker_id":"slot_1","fencing_token":1,"name":"check_health","version":1,"arguments":{"service":"agentos-db"}}` using the actual claim and advertised tool version. Invalid arguments return 400, denied requests return 403 and invalid claims return 409. No automatic replay occurs.
- POST /internal/jobs/{id}/finish accepts `{"worker_id":"slot_1","fencing_token":1,"outcome":"completed","result":{}}`. Use the actual job UUID and returned fencing token. Outcomes are completed or failed. The full body is limited to 4096 bytes. Success returns 204. A lost or expired claim returns 409. Never rerun work blindly after an uncertain acknowledgement.

Call `await run_batch(handler, token=token, concurrency=2, port=18080)` from gateway.workers. Each slot claims once, runs an asynchronous handler returning a JSON object, and acknowledges the outcome. The return count includes acknowledged failures. The shared service credential is the trust boundary. Worker IDs identify slots and are not independent credentials.

## Public probes

Unauthenticated `GET /ready` checks access to the identity and session tables within two seconds. It returns JSON with status `ready` (200) or `unavailable` (503). No database errors are exposed.

The unversioned, unauthenticated `GET /health` liveness probe returns HTTP 200 and `{"status":"ok"}` as JSON. It only checks whether the HTTP process can respond. PostgreSQL and Ollama availability are outside this check.

Unsupported methods on this path return 405. Unknown paths return 404. See the [OpenAPI contract](contracts/openapi/agentos.yaml).
