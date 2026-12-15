param([switch]$Migration)

$ErrorActionPreference = 'Stop'
$configFile = Join-Path $PSScriptRoot '.env'
if (!(Test-Path -LiteralPath $configFile)) {
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        $lines = foreach ($key in 'POSTGRES_PASSWORD', 'AGENTOS_PASSWORD') {
            $bytes = New-Object byte[] 32
            $rng.GetBytes($bytes)
            "$key=$([Convert]::ToBase64String($bytes))"
        }
        $lines | Out-File -LiteralPath $configFile -Encoding ascii -NoClobber
    } finally {
        $rng.Dispose()
    }
}
foreach ($line in Get-Content -LiteralPath $configFile) {
    if ($line -match '^(POSTGRES_PASSWORD|AGENTOS_PASSWORD)=(.+)$') {
        if ($Matches[1] -eq 'AGENTOS_PASSWORD' -or $Migration) {
            [Environment]::SetEnvironmentVariable($Matches[1], $Matches[2], 'Process')
        }
    }
}
if (!$Migration) { Remove-Item Env:POSTGRES_PASSWORD -ErrorAction SilentlyContinue }
