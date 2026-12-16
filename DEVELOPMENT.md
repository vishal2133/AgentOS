# Development reference

Use the [local dashboard guide](README.md#local-dashboard) for routine development. The commands below are for running individual components. Stop any existing native API before starting another on the same port. Run each example from the repository root in a fresh PowerShell window unless indicated.

## Run locally

With Go 1.27 and Docker Desktop running, use a fresh PowerShell window from the repository root. The setup script creates a Git-ignored `.env` on first use. Keep it with the local volume. Changing it will not rotate existing database passwords.

```powershell
.\dev.ps1
docker compose up -d --wait db
Set-Location apps/api
..\..\dev.ps1 -Migration
go run ./cmd/migrate
..\..\dev.ps1
go run .
```

The migration uses the local database administrator. Running dev.ps1 again without -Migration clears POSTGRES_PASSWORD from this shell before API startup. For later starts, run `.\dev.ps1` from the root, then `Set-Location apps/api` and `go run .`. Use `go run . -port=18081` if 18080 is busy.

Check http://127.0.0.1:18080/health and http://127.0.0.1:18080/ready. Stop the API with Ctrl+C. Run `docker compose stop db` from the root to stop PostgreSQL while keeping its data.

## First operator

After migration 6, open a second PowerShell window at the repository root. See the [authentication walkthrough](API.md) to create the operator once and exercise the API. Restart older servers to load the new routes.

## Python model gateway

From the repository root in PowerShell, use Python 3.11 or later. The first two setup commands after changing directories are only needed for a new environment or dependency changes.

```powershell
Set-Location apps/worker
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r requirements-dev.txt
.\.venv\Scripts\python.exe -m pytest -q
```

With Ollama running locally and qwen3:4b installed, run `.\.venv\Scripts\python.exe -m gateway.smoke` from apps/worker. This verifies one synthetic tool proposal. It does not contact any payment service. The Go API and database are independent of this check.

## Week 1 verification

From the root, run `.\tests\week1.ps1` after database and worker setup. Add `-LiveModel` for a separate Ollama check. See [testing](TESTING.md) and the [architecture review](ARCHITECTURE.md).

## Concurrent workers

For a self-contained end-to-end check, start Docker and Ollama and run `.\tests\queue.ps1 -LiveModel` from the repository root. This uses a disposable database.

To process your own queue, start from a fresh PowerShell window at the root after setup. Stop any older server on port 18080 first. The following creates a temporary service token and opens an API window that inherits it. Only that window loads database credentials.

```powershell
$env:AGENTOS_WORKER_TOKEN = python -c "import secrets; print(secrets.token_hex(32))"
Start-Process powershell.exe -WorkingDirectory $PWD.Path -ArgumentList '-NoExit', '-Command', '.\dev.ps1; Set-Location apps/api; go run .'
```

Use the [API walkthrough](API.md) to submit a task with a generous budget (the defaults are sufficient for a short prompt). In the original window, run the following to process the next eligible job, then [fetch its result](API.md#read-the-answer). The worker exits after one batch. Start a new batch for additional queued work.

```powershell
Push-Location apps/worker
.\.venv\Scripts\python.exe -m gateway.run --concurrency 1
Pop-Location
```

Stop the API with Ctrl+C in its own window. Clear the service credential with `Remove-Item Env:AGENTOS_WORKER_TOKEN` in the original window.

Run `.\tests\queue.ps1` from the root with Docker and the worker environment ready. This exercises synthetic jobs on an isolated database through an ephemeral Go server. For integration details see [internal worker API](API.md#internal-worker-api). No background consumer starts automatically.
