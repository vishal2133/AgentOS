param([ValidateSet('Api','Worker','Watch','Bootstrap','Check')][string]$Mode = 'Api')

$ErrorActionPreference = 'Stop'
$previous = @{}
foreach ($name in 'AGENTOS_WORKER_TOKEN','POSTGRES_PASSWORD','AGENTOS_PASSWORD') {
    $previous[$name] = [Environment]::GetEnvironmentVariable($name)
}
Push-Location $PSScriptRoot
try {
    $tokenFile = Join-Path $PSScriptRoot '.env.worker'
    if ($Mode -in 'Api','Check') {
        .\dev.ps1 -Migration
        docker compose up -d --wait db
        if ($LASTEXITCODE) { throw 'Database startup failed' }
        Set-Location apps/api
        go run ./cmd/migrate
        if ($LASTEXITCODE) { throw 'Migration failed' }
        Set-Location $PSScriptRoot
        if (!(Test-Path -LiteralPath $tokenFile)) {
            $token = & .\apps\worker\.venv\Scripts\python.exe -c 'import secrets; print(secrets.token_hex(32))'
            if ($LASTEXITCODE) { throw 'Worker environment unavailable' }
            $token | Out-File -LiteralPath $tokenFile -NoClobber -Encoding ascii
        }
    }
    .\dev.ps1
    if ($Mode -eq 'Bootstrap') {
        Set-Location apps/api
        go run . -bootstrap
    } else {
        $env:AGENTOS_WORKER_TOKEN = Get-Content -LiteralPath $tokenFile
        if ($env:AGENTOS_WORKER_TOKEN -cnotmatch '^[a-f0-9]{64}$') { throw 'Invalid local worker token' }
        if ($Mode -eq 'Api') {
            Set-Location apps/api
            go run .
        } else {
            Remove-Item Env:AGENTOS_PASSWORD -ErrorAction SilentlyContinue
            Set-Location apps/worker
            if ($Mode -eq 'Check') {
                .\.venv\Scripts\python.exe -m gateway.run --help
            } elseif ($Mode -eq 'Watch') {
                .\.venv\Scripts\python.exe -m gateway.run --watch
            } else {
                .\.venv\Scripts\python.exe -m gateway.run
            }
        }
    }
    if ($LASTEXITCODE) { throw "AgentOS $Mode failed" }
} finally {
    Pop-Location
    foreach ($name in $previous.Keys) {
        [Environment]::SetEnvironmentVariable($name, $previous[$name], 'Process')
    }
}
