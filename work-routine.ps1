[CmdletBinding()]
param(
    [ValidateRange(1,180)][int]$Minutes=25,
    [ValidateCount(1,3)]
    [ValidateSet('GitHub','Google Calendar','LeetCode','ChatGPT','Gmail','Google Drive','Stack Overflow','Go docs','Python docs','Docker docs')]
    [string[]]$Tabs=@('GitHub','Google Calendar','LeetCode')
)
$ErrorActionPreference='Stop'
$dir=Join-Path $env:LOCALAPPDATA 'AgentOS\Jarvis'
$file=Join-Path $dir 'work-routine.json'
$profileData=[pscustomobject]@{Minutes=25;Tabs=@('GitHub','Google Calendar','LeetCode')}
if(Test-Path -LiteralPath $file){
    $profileData=Get-Content -LiteralPath $file -Raw -Encoding UTF8 | ConvertFrom-Json
}
if($PSBoundParameters.ContainsKey('Minutes')){$profileData.Minutes=$Minutes}
if($PSBoundParameters.ContainsKey('Tabs')){$profileData.Tabs=$Tabs}
if($PSBoundParameters.ContainsKey('Minutes') -or $PSBoundParameters.ContainsKey('Tabs')){
    if(@($profileData.Tabs | Sort-Object -Unique).Count -ne $profileData.Tabs.Count){throw 'Choose distinct tabs.'}
    [void][IO.Directory]::CreateDirectory($dir)
    $temp=Join-Path $dir ([guid]::NewGuid().ToString()+'.tmp')
    try{
        [IO.File]::WriteAllText($temp,($profileData | ConvertTo-Json))
        if([IO.File]::Exists($file)){[IO.File]::Replace($temp,$file,[System.Management.Automation.Language.NullString]::Value)}
        else{[IO.File]::Move($temp,$file)}
    }finally{if(Test-Path -LiteralPath $temp){Remove-Item -LiteralPath $temp}}
}
Write-Host "AgentOS in VS Code | $($profileData.Tabs -join ', ') | Today's tasks | $($profileData.Minutes) min focus"
