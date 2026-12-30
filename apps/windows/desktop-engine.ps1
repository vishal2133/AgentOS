# The native API owns stdin. Inputs are data, never PowerShell source.
$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes,WindowsBase
Add-Type -Path (Join-Path $PSScriptRoot ScreenControl.cs) -ReferencedAssemblies UIAutomationClient,UIAutomationTypes,WindowsBase,System,System.Core,System.Drawing
$mediaScript=Join-Path $PSScriptRoot media.ps1
$null=& $mediaScript -Action initialize
$utf8=[Text.UTF8Encoding]::new($false,$true)
[Console]::OutputEncoding=$utf8
[Console]::WriteLine('READY 1')
while($null -ne ($line=[Console]::ReadLine())){
    $parts=$line.Split('|')
    if($line.Length -gt 2048 -or $parts.Length -ne 5 -or $parts[0] -cnotmatch '^[0-9]{1,20}$'){break}
    $id=$parts[0]
    try{
        $control=$utf8.GetString([Convert]::FromBase64String($parts[2]))
        $query=$utf8.GetString([Convert]::FromBase64String($parts[3]))
        $stamp=$parts[4]
        $body=''
        if($parts[1] -ceq 'screen'){
            if($control -cnotmatch '\A[a-z0-9]{1,32}\z' -or $stamp -cnotmatch '\A(?:[vp][a-f0-9]{64})?\z'){throw 'Invalid control'}
            $body=[JarvisScreen]::Run($control,$query,$stamp)
        }elseif($parts[1] -ceq 'media'){
            if($query -or $stamp -or $control -cnotmatch '\A[a-z]+(?: [0-9]{1,3})?\z'){throw 'Invalid media request'}
            $fields=$control.Split(' ')
            if($fields.Length -eq 2){
                $null=& $mediaScript -Action $fields[0] -Level ([int]$fields[1])
            }else{
                $null=& $mediaScript -Action $fields[0]
            }
            $body='done'
        }else{throw 'Invalid kind'}
        $encoded=[Convert]::ToBase64String($utf8.GetBytes($body))
        [Console]::WriteLine("$id|OK|$encoded")
    }catch{
        [Console]::WriteLine("$id|ERR")
        $Error.Clear()
    }
    $line=$parts=$body=$query=$stamp=$encoded=$null
}
