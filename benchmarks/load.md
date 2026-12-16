# Day 26 · Local load and crash recovery

From the repository root with Docker Desktop running and the Go and Python development environments installed, run

```powershell
.\tests\queue.ps1 -Load
```

This starts a disposable PostgreSQL 18 container on a random loopback port, migrates it, runs the benchmark, and stops the container in a cleanup block. The test starts its own Go HTTP server and Python processes. No operator login, running dashboard, Ollama service, hosted key or incident containers are needed. Only the test worker exits abruptly.

## Workload

- The existing queue fixture uses an eight-connection PostgreSQL pool. The development API uses five. The HTTP server runs in the Go test process with the real routes, authorization, database transactions, checkpoints and audits.
- Ten clients start together. Each submits ten unique synthetic tasks in sequence with one outstanding request. Each then reads ten queued statuses in a separate phase. No application retry or warm-up is performed. Each response must return the expected status and a valid matching run ID.
- An SSE client reads the first queued event for one run and disconnects. Later the test reconnects after sequence one and requires a completion event without replaying the first event.
- The Python worker starts after the HTTP waves. It drains ten batches of ten jobs. A barrier inside the handler ensures ten distinct simultaneous claims before work continues. The actual execution engine uses deterministic mock replies. Each input must match its own result, and each normal run must have one attempt and one completion event.
- A second worker claims ten new jobs. It exits with the designated crash code after all final checkpoints commit but before sending any completion acknowledgements. The test closes the HTTP server and pool and recreates both against the same database. This simulates API restart without restarting PostgreSQL.
- The normal lease sweeper runs against real time. The recovery phase allows 55 seconds for the 30-second leases, five-second sweep cadence and initial two-second retry delay. A stale completion must return HTTP 409. A fresh worker replays all ten checkpoints with no provider replies available. Each recovered job needs two attempts, one lease-expiry record, one final checkpoint, one completion event and the original answer.
- Run `.\tests\queue.ps1` separately for competing claims, duplicate submissions, retry exhaustion, stale heartbeats, policy checks, approvals and provider retry tests. That suite accelerates selected deadlines in its disposable database.

## Interpreting reports

The Go test writes timestamped JSON under `tmp/load`. Inspect `phase` and `checks_passed` first. The 200 ms p95 target applies separately to submission and status requests. Each wave records a `below_200ms` flag. Timing misses are advisory because host load varies. Invalid results, duplicate receipts, missing jobs or failed recovery fail the test. The entire fixture has a 200-second deadline.

HTTP times include request construction, loopback network, handler, body and receipt validation. Throughput divides request count by wave wall time. The queue timer begins at PostgreSQL run creation and includes time waiting for both waves and the worker process to start. Execution measures the first start to completion, including batch synchronization. Drain throughput includes Python startup. Recovery measures observed crash to replacement worker exit, including reconnection and backoff. Percentiles use nearest rank. Raw samples are in milliseconds.

These small closed-loop bursts do not estimate sustained production capacity. For separate local model measurements use the [Day 25 comparison](README.md).

## Local observations · 16 December 2026

| Measurement | First run | Repeat |
| --- | ---: | ---: |
| Submit p95 | 42.56 ms | 40.55 ms |
| Status p95 | 4.23 ms | 4.25 ms |
| Queue wait p95 | 5.17 s | 4.59 s |
| Execution p95 | 197.22 ms | 190.42 ms |
| Drain throughput | 18.66 runs/s | 21.13 runs/s |
| Normal completions | 100/100 | 100/100 |
| Recovered jobs | 10/10 | 10/10 |
| Recovery time | 32.97 s | 33.17 s |

Both trials rejected stale completion and replayed the SSE history. The long queue tail reflects deliberately preloading the queue before starting the worker and then consuming it in batches.
