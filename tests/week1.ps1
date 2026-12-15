param([switch]$LiveModel)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$python = Join-Path $root 'apps/worker/.venv/Scripts/python.exe'
if (!(Test-Path -LiteralPath $python)) { throw 'Set up the worker environment first. See README.md.' }
if (!(Test-Path -LiteralPath (Join-Path $root '.env'))) { throw 'Set up the local database first. See README.md.' }

Push-Location $root
try {
    Set-Location apps/worker
    & $python -m pip check
    if ($LASTEXITCODE) { throw 'Worker dependency check failed' }
    & $python -m pytest -q
    if ($LASTEXITCODE) { throw 'Worker tests failed' }
    if ($LiveModel) {
        & $python -m gateway.smoke
        if ($LASTEXITCODE) { throw 'Local model check failed' }
    }

    Set-Location ../api
    go vet ./...
    if ($LASTEXITCODE) { throw 'Go vet failed' }
    go build ./...
    if ($LASTEXITCODE) { throw 'Go build failed' }
    $names = 'AGENTOS_PASSWORD','POSTGRES_PASSWORD','AGENTOS_TEST_PYTHON','AGENTOS_TEST_DB'
    $previous = @{}
    foreach ($name in $names) {
        $previous[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
    }
    try {
        ..\..\dev.ps1
        $env:AGENTOS_TEST_DB = '1'
        $env:AGENTOS_TEST_PYTHON = $python
        go test -count=1 -v ./...
        if ($LASTEXITCODE) { throw 'Go or cross-language tests failed' }
    } finally {
        foreach ($name in $names) {
            [Environment]::SetEnvironmentVariable($name, $previous[$name], 'Process')
        }
    }
} finally {
    Pop-Location
}
