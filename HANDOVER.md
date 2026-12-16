# AgentOS handover · 17 December 2026

**Local release candidate v0.1.0-rc.1** covers the current working tree, including changes after dff5b36. No commit, tag, hosted CI run or publication is implied. The version is provisional.

## Start here

Use [development startup](README.md#local-dashboard) to keep working with existing agents. For the packaged workspace, run `.\stack.ps1 Status` and open [the dashboard](http://127.0.0.1:18088). Follow [deployment](DEPLOYMENT.md) for installation and the optional incident simulator. The [restricted rehearsal](DEMO.md) runs separately from source and remains local only.

The local ZIP is `tmp/agentos-v0.1.0-rc.1-linux-amd64.zip`. Keep a trusted copy outside temporary storage. Verify with `Get-FileHash` before extraction. Expected SHA-256 for this particular ZIP

```text
0AC8FFCDD1899D0E61D70D2002A81A28F38B7CE9CE57EFFF4A77EAFE3FC53DAF
```

Extract into a fresh folder. Follow the enclosed DEPLOYMENT.md to verify all six files, load images and start with -NoBuild. The archive includes the API, worker, dashboard and PostgreSQL 18 Linux AMD64 images. Supply Ollama and qwen3:4b on the host for text tasks. Credentials, user databases and models stay outside the bundle.

## Verification record

| Local check | Outcome |
| --- | --- |
| Worker dependencies, pytest, Go vet, build and database tests | Passed, 82 Python tests |
| Dashboard type check and production build | Passed |
| Scripted evaluation | Four simulated recovery checks passed. This does not measure model accuracy. |
| Queue integration and load | 100 mock completions, 8.49 runs/s. Submission p95 50.14 ms, status p95 6.68 ms |
| Crash recovery | All ten jobs recovered in 34.26 seconds without repeated model calls |
| Rebuilt Docker stack | Login, simulated restart, event replay, live Ollama inference, persistence after recreation, repeat migration and logout passed |
| Restricted rehearsal | Approval and denial passed with TLS, route restrictions, quotas and throttling |
| Packaging | Bash and PowerShell checksums passed. Verified four archive tags and ZIP integrity. Fresh-machine installation remains untested. |

Reproduce using [testing instructions](TESTING.md), including `.\tests\week2.ps1`, `.\tests\queue.ps1 -Load`, `.\evaluate.ps1`, `python tests/stack.py --live` and `python demo.py --check`. Run the stack test after building the images. Load figures describe this machine and synthetic workload.

## Operations and release checklist

1. Go owns identity, policy, durable job transitions and audit. Python owns bounded execution and inference. PostgreSQL schema version 13 stores the authoritative state. See [architecture](ARCHITECTURE.md) and [API](API.md).
2. Before upgrading, finish active jobs, back up the database and matching private environment files securely, and verify restoration in isolation. Keep the previous bundle. Docker copies on the same host share the stack project name.
3. Check readiness, Models and a sample run after upgrading. If validation fails, stop the replacement, preserve logs privately and restore the previous images with their compatible database snapshot and credentials. Avoid deleting the volume or replaying uncertain actions.
4. Before publishing, review the full working tree including new files, confirm the version and obtain authorization to push. Run hosted verification against the exact commit and test its bundle on a clean host. Local checks do not certify internet exposure.
5. The [voice assistant roadmap](ROADMAP.md#long-term-goal) remains future work. Preserve schema validation, authorization and approval boundaries for any new integration.
