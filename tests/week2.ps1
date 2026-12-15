# Run from any directory after the local database has been migrated.
param([switch]$LiveModel)
$ErrorActionPreference = 'Stop'
& (Join-Path $PSScriptRoot 'week1.ps1')
& (Join-Path $PSScriptRoot 'queue.ps1') -LiveModel:$LiveModel
Write-Host 'Week 2 regression and execution integration suites passed.'
