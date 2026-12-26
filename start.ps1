param([ValidateSet('Api','Worker','Watch','Bootstrap','Check','Web')][string]$Mode = 'Api',
      [switch]$GroqFallback, [switch]$LocalOnly, [switch]$Incident, [switch]$Jarvis)

$ErrorActionPreference = 'Stop'
$previous = @{}
foreach ($name in 'AGENTOS_WORKER_TOKEN','POSTGRES_PASSWORD','AGENTOS_PASSWORD','GROQ_API_KEY','AGENTOS_DEMO_KEY','AGENTOS_JARVIS') {
    $previous[$name] = [Environment]::GetEnvironmentVariable($name)
}
Push-Location $PSScriptRoot
try {
    Remove-Item Env:AGENTOS_DEMO_KEY -ErrorAction SilentlyContinue
    Remove-Item Env:AGENTOS_JARVIS -ErrorAction SilentlyContinue
    if ($Jarvis -and $Mode -ne 'Api') { throw 'Jarvis is a native API option' }
    if ($Incident -and $Mode -ne 'Api') { throw 'Incident is an API option' }
    if ($GroqFallback -and $Mode -notin 'Watch','Worker' -and !$Jarvis) { throw 'Use GroqFallback with Watch, Worker or -Jarvis' }
    if ($Mode -eq 'Web') {
        foreach ($name in $previous.Keys) {
            [Environment]::SetEnvironmentVariable($name, $null, 'Process')
        }
        Set-Location apps/web
        npm.cmd run dev
        if ($LASTEXITCODE) { throw 'Dashboard startup failed. Run npm.cmd ci in apps/web first.' }
        return
    }
    if ($LocalOnly -and ($GroqFallback -or $Mode -notin 'Worker','Watch')) {
        throw 'Use -LocalOnly with Worker or Watch without -GroqFallback.'
    }
    if ($Mode -in 'Worker','Watch' -and !$LocalOnly) {
        $savedKey = Join-Path $env:LOCALAPPDATA 'AgentOS\worker-groq.dpapi'
        if (Test-Path -LiteralPath $savedKey) {
            if (!$env:GROQ_API_KEY) {
                try {
                    if ($PSVersionTable.PSEdition -eq 'Desktop') {
                        Import-Module "$PSHOME\Modules\Microsoft.PowerShell.Security\Microsoft.PowerShell.Security.psd1"
                    }
                    $stored = Get-Content -LiteralPath $savedKey | ConvertTo-SecureString
                    try {
                        $env:GROQ_API_KEY = [System.Net.NetworkCredential]::new('', $stored).Password
                    } finally { $stored.Dispose() }
                } catch {
                    throw 'Cannot unlock the worker key. Run .\worker-key.ps1 Save or use -LocalOnly.'
                }
            }
            $GroqFallback = $true
        }
    }
    $workerOptions = @()
    if ($GroqFallback) {
        $workerOptions += '--groq-fallback'
    } else {
        Remove-Item Env:GROQ_API_KEY -ErrorAction SilentlyContinue
    }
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
            if ($Jarvis -and $GroqFallback -and !$env:GROQ_API_KEY) {
                $groqSecret = Read-Host 'Optional Groq key for Jarvis auto routing (Enter for local only)' -AsSecureString
                try {
                    if ($groqSecret.Length) { $env:GROQ_API_KEY = [System.Net.NetworkCredential]::new('', $groqSecret).Password }
                } finally { $groqSecret.Dispose() }
            }
            if ($Jarvis) { $env:AGENTOS_JARVIS = '1' }
            if ($Incident) { $env:AGENTOS_DEMO_KEY = Get-Content -LiteralPath .env.incident }
            Set-Location apps/api
            go run .
        } else {
            Remove-Item Env:AGENTOS_PASSWORD -ErrorAction SilentlyContinue
            if ($GroqFallback -and !$env:GROQ_API_KEY) {
                $groqSecret = Read-Host 'Groq API key for this worker only' -AsSecureString
                try {
                    if (!$groqSecret.Length) { throw 'Groq fallback requires a key. Use Watch -LocalOnly for local inference.' }
                    $env:GROQ_API_KEY = [System.Net.NetworkCredential]::new('', $groqSecret).Password
                } finally {
                    $groqSecret.Dispose()
                }
            }
            Set-Location apps/worker
            if ($Mode -eq 'Check') {
                .\.venv\Scripts\python.exe -m gateway.run --help
            } elseif ($Mode -eq 'Watch') {
                .\.venv\Scripts\python.exe -m gateway.run --watch @workerOptions
            } else {
                .\.venv\Scripts\python.exe -m gateway.run @workerOptions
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
