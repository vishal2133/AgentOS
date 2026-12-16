param([switch]$LiveModel)
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot 'apps/worker')
try {
    $options = @()
    if ($LiveModel) { $options += '--live' }
    .\.venv\Scripts\python.exe -m evaluation @options
    if ($LASTEXITCODE) { throw 'Evaluation recorded errors or guardrail failures. Inspect the JSON report above.' }
} finally {
    Pop-Location
}
