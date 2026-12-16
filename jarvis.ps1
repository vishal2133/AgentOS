param([switch]$Check)
$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSEdition -ne 'Desktop') {
    $options = @()
    if ($Check) { $options += '-Check' }
    & "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -STA -File $PSCommandPath @options
    if ($LASTEXITCODE) { throw 'Windows Jarvis companion failed' }
    return
}
Add-Type -AssemblyName System.Speech,System.Windows.Forms,System.Drawing,System.Net.Http,System.Web.Extensions
$references = @('System.Speech','System.Windows.Forms','System.Drawing','System.Net.Http','System.Web.Extensions','System.Core','System')
Add-Type -Path (Join-Path $PSScriptRoot 'apps/windows/Jarvis.cs') -ReferencedAssemblies $references
if ($Check) { [JarvisWindow]::Check(); return }
[JarvisWindow]::RunAssistant()
