# Local AgentOS deployment

Use Docker Desktop with Linux containers and PowerShell. Keep Ollama running on the Windows host for local inference. The default stack is isolated from the development database and credentials. Only the dashboard port is published, on loopback. This is a local deployment. Do not expose it through a public tunnel or open Ollama to your LAN.

## From a source checkout

Run in the repository root.

```powershell
.\stack.ps1 Up
.\stack.ps1 Bootstrap
```

The first command builds the three application images and starts the services. The second creates an operator only on an empty database and prints a password once. Store that password securely. Skip Bootstrap on subsequent starts. Open [the dashboard](http://127.0.0.1:18088). To choose another port use `.\stack.ps1 Up -Port 18089` and open the corresponding local URL.

## From the Linux AMD64 release bundle

Extract the workflow artifact in its own folder. Use only a trusted build. Check the archive against its bundled checksum to detect transfer damage. Loading the archive sets the local image tags used by this stack and postgres:18-alpine.

```powershell
foreach ($entry in Get-Content SHA256SUMS) {
    $expected, $path = $entry -split '\s+', 2
    $path = $path.TrimStart('*')
    if ((Get-FileHash -LiteralPath $path -Algorithm SHA256 -ErrorAction Stop).Hash -ne $expected) {
        throw "Checksum mismatch for $path"
    }
}
docker image load -i images.tar.gz
if ($LASTEXITCODE) { throw 'Image import failed' }
.\stack.ps1 Up -NoBuild
```

Run `.\stack.ps1 Bootstrap` on first use only. Use `-NoBuild` on every Up command from the bundle. No Go, Node, Python or source checkout is required to run the bundle.

## Operation and storage

- `.\stack.ps1 Status` shows the services. A successful migrate container exits with code zero. The API waits for migrations and the dashboard waits for database readiness.
- `.\stack.ps1 Down` removes the stack's containers and networks but keeps the named database volume. Start again with Up. The separate development stack on port 5173 is unchanged.
- `.env.stack` stores random local database and worker credentials. Keep it private and retain it with the volume across upgrades. All copies of stack.ps1 on this Docker host use the same agentos-stack project. When moving to a different checkout or bundle, stop the old stack and transfer its existing .env.stack securely before starting the replacement. Back up the database before upgrading. Never commit credentials or include them in a release.
- The worker reaches Qwen through host.docker.internal on port 11434. Check Models for the worker report. If unavailable, confirm Docker Desktop can reach the host and `ollama list` contains `qwen3:4b`. Hosted fallback is disabled. The incident simulation runs without Ollama.
- To enable the optional simulator run `.\stack.ps1 Up -Lab -NoBuild` after building or loading images. Each lab startup generates a fresh lab key and resets the simulator. Finish any active investigation first. Create an agent with default limits, assign incident lab permissions, select Incident lab when submitting and review the pending action. Return to normal mode with `.\stack.ps1 Up -NoBuild`.
- Check the API through `Invoke-RestMethod http://127.0.0.1:18088/ready`. For diagnostics use `docker compose -p agentos-stack --env-file .env.stack -f compose.stack.yaml logs --tail 40 api worker web`. Avoid sharing private logs or rendered Compose configuration.

## Delivery

GitHub Actions validates pull requests, main branch pushes, version tags and manual dispatches. A successful v-prefixed tag push or manual dispatch also produces an image bundle as a workflow artifact. No registry credentials, live model, personal data or automatic public deployment are involved. The workflow artifact expires after 14 days. Save a trusted copy if needed.
