# API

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

Sessions expire after eight hours. Only sessions may create or revoke keys. Keys support `identity:read` for /auth/me and `keys:read` for the owner's key list. Login allows ten attempts per rolling minute per process. JSON input is limited to 4096 bytes. Expect 400 for invalid bodies, 401 for missing or invalid credentials, 403 for insufficient scope and 503 for database errors.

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

Run a [worker batch](README.md#concurrent-workers) and read the answer using the receipt below. The tool checks whether Go can execute a fixed SELECT 1 on its own PostgreSQL connection. A successful probe establishes connectivity at that moment. It does not inspect other databases, performance or container health. Model answers can be inaccurate. Check the tool call count.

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
