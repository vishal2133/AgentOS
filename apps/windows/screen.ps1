param([Parameter(Mandatory)][string]$Action)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes,WindowsBase
Add-Type -Path (Join-Path $PSScriptRoot ScreenControl.cs) -ReferencedAssemblies UIAutomationClient,UIAutomationTypes,WindowsBase,System,System.Core,System.Drawing
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
$query = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::ReadLine()))
$stamp=[Console]::ReadLine()
$result=[JarvisScreen]::Run($Action,$query,$stamp)
# Earlier API processes send only the query line and expect the original response.
if($null -eq $stamp){$result.Substring($result.IndexOf("`n")+1)}else{$result}
