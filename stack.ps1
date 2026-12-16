param(
    [ValidateSet('Up','Bootstrap','Status','Down')][string]$Mode = 'Up',
    [switch]$Lab,
    [ValidateRange(1024,65535)][int]$Port = 18088,
    [switch]$NoBuild
)
$ErrorActionPreference = 'Stop'
function New-StackSecret {
    $bytes = New-Object byte[] 32
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    return [BitConverter]::ToString($bytes).Replace('-','').ToLowerInvariant()
}
Push-Location $PSScriptRoot
$prior = @{}
try {
    foreach ($name in 'STACK_ADMIN_PASSWORD','STACK_API_PASSWORD','STACK_WORKER_TOKEN','STACK_LAB_KEY','STACK_PORT') {
        $prior[$name] = [Environment]::GetEnvironmentVariable($name,'Process')
        Remove-Item -LiteralPath "Env:$name" -ErrorAction SilentlyContinue
    }
    if (!(Test-Path -LiteralPath .env.stack)) {
        if ($Mode -ne 'Up') { throw 'Missing .env.stack. Start with .\stack.ps1 Up' }
        @("STACK_ADMIN_PASSWORD=$(New-StackSecret)", "STACK_API_PASSWORD=$(New-StackSecret)",
          "STACK_WORKER_TOKEN=$(New-StackSecret)") | Out-File .env.stack -Encoding ascii -NoClobber
    }
    $compose = @('compose','--project-name','agentos-stack','--env-file','.env.stack','-f','compose.stack.yaml')
    $env:STACK_PORT = "$Port"
    if ($Lab -or $Mode -in 'Down','Status') {
        $env:STACK_LAB_KEY = New-StackSecret
        $compose += @('-f','compose.stack.lab.yaml')
    }
    switch ($Mode) {
        'Up' {
            if (!$NoBuild) {
                docker @compose pull --policy missing db
                if ($LASTEXITCODE) { throw 'PostgreSQL image unavailable' }
                docker @compose build api worker web
                if ($LASTEXITCODE) { throw 'Container build failed' }
            }
            docker @compose up -d --no-build --pull never --remove-orphans --wait --wait-timeout 120
        }
        'Bootstrap' { docker @compose exec -T api /usr/local/bin/api -bootstrap }
        'Status' { docker @compose ps -a }
        'Down' { docker @compose down }
    }
    if ($LASTEXITCODE) { throw "Docker stack $Mode failed" }
    if ($Mode -eq 'Up') {
        Write-Host "Open http://127.0.0.1:$Port. On a fresh stack run .\stack.ps1 Bootstrap once."
    }
} finally {
    foreach ($name in $prior.Keys) {
        if ($null -eq $prior[$name]) {
            Remove-Item -LiteralPath "Env:$name" -ErrorAction SilentlyContinue
        } else {
            [Environment]::SetEnvironmentVariable($name,$prior[$name],'Process')
        }
    }
    Pop-Location
}
