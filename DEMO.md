# Restricted demo evaluation · Day 28

**Decision — ready for a supervised local walkthrough. Internet hosting remains on hold.** This experiment uses disposable demo data, an ephemeral certificate and one shared visitor identity. It is designed for one presenter and one decision. Never expose the personal deployment, forward this port publicly or distribute the temporary password.

## Run a rehearsal

Start Docker Desktop with Linux containers. From the repository root run

```powershell
.\apps\worker\.venv\Scripts\python.exe demo.py
```

The launcher needs only Python 3.11+ and Docker Compose. You can substitute `python` for the virtual environment interpreter. A first build requires registry access. Use `--no-build` for another rehearsal with existing demo images.

1. Keep the terminal open. It prints the project name, a temporary password and a SHA-256 certificate fingerprint. Keep the terminal out of any screen recording.
2. Open [the local rehearsal](https://127.0.0.1:18443). The certificate is self-signed and short lived. Compare the browser's SHA-256 fingerprint to the terminal before entering the temporary password. If the browser cannot verify the fingerprint, stop and use the automated browser check. Do not install the certificate system-wide.
3. Choose **Start investigation**. The fixed worker workflow gathers five observations from a synthetic backend and database dependency. Match the evidence references against the numbered steps.
4. Approve the simulator restart to see both health probes recover, or deny to leave the fault unresolved. Approval requests expire after 15 minutes. Refresh and sign in again if the state changes in another tab.
5. Sign out. End the launcher with Ctrl+C or let its 20-minute timer expire. It removes only the generated project and its volume. Run it again for a fresh decision. An abrupt host shutdown can interrupt cleanup. Check Docker Desktop for the exact printed rehearsal project if interrupted.

## Controls and scope

| Area | Implemented behavior |
| --- | --- |
| Isolation | Random Compose project, separate images, credentials, networks and fresh PostgreSQL volume. No bind mounts or Docker socket. Only Nginx publishes a loopback port. |
| Identity | A temporary operator password is generated within the isolated API. The page keeps the bearer token in memory. Login throttling and logout use Go session handling. |
| Proxy | Per-client limits of eight API requests per second with a burst allowance of twenty, twelve simultaneous connections and a 2 KiB request body limit. Proxy and API both use allowlists. |
| Execution | One fixed investigation per demo database. A unique agent name reserves the quota in the transaction that grants tools and enqueues the job. The demo API cannot archive that agent. |
| Tools | Five diagnostic reads and an approval-only restart of demo-db. Go checks persisted evidence and exact arguments. No custom task, external tool, agent editing or API key issuance. |
| Runtime | Four workflow iterations, eight tool calls, 90 seconds of active execution, zero model retries. Existing bounded lease recovery still applies. The worker skips host monitoring and disables inference. |
| Cost | No model tokens or cloud service required for the local rehearsal. No public hosting cost or capacity estimate has been verified. |

## Repeatable evaluation

```powershell
.\apps\worker\.venv\Scripts\python.exe demo.py --check
.\apps\worker\.venv\Scripts\python.exe demo.py --browser-check --no-build
```

The first command creates two independent environments on random loopback ports. It checks the rendered network and mount configuration, verifies HTTPS using the generated certificate, rejects anonymous access and management routes, tests payload and request limits, races four submissions and requires a single accepted run. It exercises both outcomes, duplicate decisions, SSE replay and logout. Docker must record one dependency restart for approval and zero for denial.

The second uses installed Chrome and the existing Playwright Core dependency in apps/web. It pins the disposable certificate's public key in a temporary browser profile and verifies the actual interaction. The evidence screenshot is saved under `tmp/demo-review.png`. No personal browser session or operator credential is needed.

## Before an Internet pilot

Use separate hosted infrastructure with a trusted TLS certificate, no path to the personal host and explicitly restricted network egress. Establish separate visitor identities or isolated short-lived environments, independent approval authority if needed, quotas across sessions, abuse monitoring and automated cleanup independent of the launcher's lifetime. Validate isolation, latency, concurrency, retention and spending limits there. The local checks do not establish multi-user isolation or public readiness. Until then, use the reproducible local build for a supervised walkthrough.
