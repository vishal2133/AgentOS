param([switch]$Check,[switch]$CheckEcho,[switch]$Setup,[switch]$ListMics,[switch]$TestMic,[switch]$MicLevels,[ValidateRange(-1,65535)][int]$Microphone=-1)
$ErrorActionPreference = 'Stop'
$folder = Join-Path $PSScriptRoot 'apps/windows'
if ($Setup) { & "$folder/setup.ps1"; return }
$python = Join-Path $folder '.venv/Scripts/python.exe'
if (!(Test-Path $python)) { throw 'Run .\jarvis.ps1 -Setup first.' }
if ($ListMics) { & $python -I "$folder/speech.py" --devices; return }
if ($MicLevels) { & $python -I "$folder/mic_levels.py"; return }
if ($TestMic) {
    Write-Host 'Local test only. After ready, say Hey Jarvis, open Calculator. No command will run.'
    & $python -I -u "$folder/speech.py" --test-mic $Microphone
    if ($LASTEXITCODE) { throw 'Check the speech setup and Windows microphone permissions.' }
    return
}
if ($PSVersionTable.PSEdition -ne 'Desktop' -or ('JarvisWindow' -as [type])) {
    $options = @('-Microphone',"$Microphone")
    if ($CheckEcho) { $options += '-CheckEcho' }
    if ($Check) { $options += '-Check' }
    & "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -STA -File $PSCommandPath @options
    if ($LASTEXITCODE) { throw 'Windows Jarvis companion failed' }
    return
}
Add-Type -AssemblyName System.Speech,System.Windows.Forms,System.Drawing,System.Net.Http,System.Web.Extensions
$references = @('System.Speech','System.Windows.Forms','System.Drawing','System.Net.Http','System.Web.Extensions','System.Core','System','System.Security')
Add-Type -Path @((Join-Path $PSScriptRoot 'apps/windows/EchoInput.cs'),(Join-Path $PSScriptRoot 'apps/windows/Jarvis.cs'),(Join-Path $PSScriptRoot 'apps/windows/Routines.cs'),(Join-Path $PSScriptRoot 'apps/windows/DeviceLogin.cs'),(Join-Path $PSScriptRoot 'apps/windows/AgentVoice.cs')) -ReferencedAssemblies $references
[JarvisWindow]::Configure($folder,$Microphone)
if ($CheckEcho) { [JarvisWindow]::CheckEcho(); return }
if ($Check) { [JarvisWindow]::Check(); return }
$companion = New-Object System.Threading.Mutex($false, 'Local\AgentOS.Jarvis.Companion')
try {
    try { $owned = $companion.WaitOne(0) }
    catch [System.Threading.AbandonedMutexException] { $owned = $true }
    if (!$owned) { Write-Host 'Jarvis is already open. Check the system tray.'; return }
    try { [JarvisWindow]::RunAssistant() }
    finally { $companion.ReleaseMutex() }
} finally { $companion.Dispose() }
