param(
    [Parameter(Mandatory,Position=0)]
    [ValidateSet('Calendar','CalendarWrite','Spotify','YouTube','Playlist','Status')][string]$Service,
    [switch]$Disconnect
)
$ErrorActionPreference = 'Stop'
$directory = Join-Path $env:LOCALAPPDATA 'AgentOS\Jarvis'
$file = Join-Path $directory 'playlists.json'
$brave = 'C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe'
if ($Service -eq 'Status') {
    if ($Disconnect) { throw 'Choose a specific service to disconnect.' }
    Write-Host 'Local setup only. This does not contact your accounts.'
    foreach ($name in 'calendar','calendarwrite','spotify','youtube') {
        $found = Test-Path -LiteralPath (Join-Path $directory "$name.dpapi") -PathType Leaf
        $state = if ($found) { 'credential saved, authorization unverified' } else { 'not configured' }
        Write-Host "$name - $state"
    }
    $count = 0
    if (Test-Path -LiteralPath $file) {
        $aliases = Get-Content -LiteralPath $file -Raw -Encoding UTF8 | ConvertFrom-Json
        $count = @($aliases.PSObject.Properties | Where-Object MemberType -eq NoteProperty).Count
    }
    Write-Host "YouTube playlist nicknames - $count"
    Write-Host "Brave installed - $(Test-Path -LiteralPath $brave -PathType Leaf)"
    Write-Host "Go installed - $([bool](Get-Command go.exe -ErrorAction SilentlyContinue))"
    return
}
if ($Service -eq 'Playlist') {
    [void][IO.Directory]::CreateDirectory($directory)
    $lists = [pscustomobject]@{}
    if (Test-Path -LiteralPath $file) { $lists = Get-Content -LiteralPath $file -Raw -Encoding UTF8 | ConvertFrom-Json }
    $name = (Read-Host 'Spoken playlist nickname, for example Study').Trim()
    if ($name -notmatch '^[\p{L}\p{N}][\p{L}\p{N} _-]{0,60}$') { throw 'Use letters, digits, spaces, hyphens or underscores.' }
    if ($Disconnect) {
        if (!$lists.PSObject.Properties[$name]) { throw 'No playlist found with that nickname.' }
        $lists.PSObject.Properties.Remove($name)
    } else {
        $link = [uri](Read-Host 'Play the first song in your saved playlist, then paste its YouTube watch URL including list=')
        Add-Type -AssemblyName System.Web
        $query = [System.Web.HttpUtility]::ParseQueryString($link.Query)
        if (!$link.IsAbsoluteUri -or !$link.IsDefaultPort -or $link.UserInfo -or $link.Scheme -ne 'https' -or $link.Host -notin 'www.youtube.com','youtube.com','music.youtube.com' -or $link.AbsolutePath -ne '/watch' -or $query['v'] -cnotmatch '^[A-Za-z0-9_-]{11}$' -or $query['list'] -cnotmatch '^[A-Za-z0-9_-]{2,100}$') { throw 'Use the full YouTube watch address from inside your playlist.' }
        $safe = 'https://www.youtube.com/watch?v=' + $query['v'] + '&list=' + $query['list']
        $lists | Add-Member -NotePropertyName $name -NotePropertyValue $safe -Force
    }
    $temp = Join-Path $directory ([guid]::NewGuid().ToString()+'.tmp')
    try {
        [IO.File]::WriteAllText($temp,($lists | ConvertTo-Json))
        if ([IO.File]::Exists($file)) { [IO.File]::Replace($temp,$file,[System.Management.Automation.Language.NullString]::Value) }
        else { [IO.File]::Move($temp,$file) }
    } finally { if ([IO.File]::Exists($temp)) { [IO.File]::Delete($temp) } }
    Write-Host 'Updated local YouTube playlist nicknames.'
    return
}
if (!(Get-Command go.exe -ErrorAction SilentlyContinue)) { throw 'Go is required for account setup.' }
if (!$Disconnect -and !(Test-Path -LiteralPath $brave)) { throw 'Brave is missing from the expected install location.' }
$previous = @{}
foreach ($key in 'JARVIS_SERVICE','JARVIS_DISCONNECT','JARVIS_CLIENT_ID','JARVIS_CLIENT_FILE') {
    $previous[$key] = [Environment]::GetEnvironmentVariable($key,'Process')
}
Push-Location (Join-Path $PSScriptRoot 'apps\api')
try {
    $env:JARVIS_SERVICE = $Service.ToLowerInvariant()
    $env:JARVIS_DISCONNECT = '0'
    if ($Disconnect) { $env:JARVIS_DISCONNECT = '1' }
    elseif ($Service -eq 'Spotify') {
        Write-Host 'Register http://127.0.0.1:18763/callback in your Spotify app.'
        $env:JARVIS_CLIENT_ID = (Read-Host 'Spotify client ID (never the client secret)').Trim()
        if (!$env:JARVIS_CLIENT_ID -or $env:JARVIS_CLIENT_ID -match '\s') { throw 'Enter the client ID from the Spotify app settings.' }
    } else {
        $env:JARVIS_CLIENT_FILE = (Resolve-Path -LiteralPath ((Read-Host 'Full path to the downloaded Google Desktop app JSON').Trim().Trim('"'))).Path
        try { $installed = (Get-Content -LiteralPath $env:JARVIS_CLIENT_FILE -Raw -Encoding UTF8 | ConvertFrom-Json).installed }
        catch { throw 'Could not read Google credentials. Select a downloaded Desktop app JSON file.' }
        if (!$installed.client_id -or !$installed.client_secret) { throw 'Expected Google Desktop app credentials. Check the client type and download its JSON again.' }
    }
    go run ./cmd/connect
    if ($LASTEXITCODE) { throw 'Account setup failed.' }
    if ($Disconnect) { Write-Host 'Local credential removed. Revoke provider access in your account settings too.' }
} finally {
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key,$previous[$key],'Process') }
    Pop-Location
}
