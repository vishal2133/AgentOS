# Test real commits in a fresh disposable database, separate from Compose.
param([switch]$LiveModel)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
$names = 'POSTGRES_PASSWORD','AGENTOS_PASSWORD','AGENTOS_QUEUE_TEST_PORT','AGENTOS_TEST_PYTHON','AGENTOS_TEST_MODEL'
$previous = @{}
foreach ($name in $names) {
    $previous[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}
$container = $null
try {
    $env:AGENTOS_TEST_MODEL = if ($LiveModel) { '1' } else { '0' }
    $env:AGENTOS_TEST_PYTHON = (Resolve-Path apps/worker/.venv/Scripts/python.exe).Path
    $env:POSTGRES_PASSWORD = [guid]::NewGuid().ToString('N')
    $env:AGENTOS_PASSWORD = [guid]::NewGuid().ToString('N')
    $container = docker run -d --rm -p 127.0.0.1::5432 -e POSTGRES_PASSWORD -e AGENTOS_PASSWORD -e POSTGRES_DB=queue_test -v "${root}/infra/docker/init.sql:/docker-entrypoint-initdb.d/01-role.sql:ro" postgres:18-alpine
    if ($LASTEXITCODE -or $container -notmatch '^[a-f0-9]{64}$') { throw 'Test container failed to start' }
    $env:AGENTOS_QUEUE_TEST_PORT = (docker port $container 5432/tcp).Split(':')[-1]
    for ($i = 0; $i -lt 30; $i++) {
        docker exec $container pg_isready -h 127.0.0.1 -U postgres -d queue_test -q
        if (!$LASTEXITCODE) { break }
        Start-Sleep -Seconds 1
    }
    if ($LASTEXITCODE) { throw 'Test database did not become ready' }
    Set-Location apps/api
    go test -count=1 -v -run '^TestConcurrentQueue$' .
    if ($LASTEXITCODE) { throw 'Queue concurrency check failed' }
} finally {
    foreach ($name in $names) {
        [Environment]::SetEnvironmentVariable($name, $previous[$name], 'Process')
    }
    Pop-Location
    if ($container -match '^[a-f0-9]{64}$') { docker stop $container | Out-Null }
}
