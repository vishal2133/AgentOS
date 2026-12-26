param([ValidateSet('Status','Enable','Disable','Check','Run')][string]$Mode='Status')
$ErrorActionPreference='Stop'
$hostExe=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
$shortcut=Join-Path ([Environment]::GetFolderPath('Startup')) 'AgentOS Jarvis.lnk'
$arguments='-NoProfile -STA -File "'+$PSCommandPath+'" Run'
$description='AgentOS Jarvis - start local API and open sign-in'
function Test-JarvisShortcut([string]$Path) {
    if (!(Test-Path -LiteralPath $Path -PathType Leaf)) { return $false }
    $link=(New-Object -ComObject WScript.Shell).CreateShortcut($Path)
    if ($link.TargetPath -ne $hostExe -or $link.Arguments -ne $arguments -or $link.Description -ne $description) {
        throw 'The shortcut belongs to another installation. Check shell:startup before changing it.'
    }
    return $true
}
function Write-JarvisShortcut([string]$Path) {
    if (Test-JarvisShortcut $Path) { return }
    $link=(New-Object -ComObject WScript.Shell).CreateShortcut($Path)
    $link.TargetPath=$hostExe
    $link.Arguments=$arguments
    $link.Description=$description
    $link.WorkingDirectory=$PSScriptRoot
    $link.WindowStyle=7
    $link.Save()
    if (!(Test-JarvisShortcut $Path)) { throw 'Unable to verify startup shortcut.' }
}
function Test-JarvisApi {
    try {
        $ready=Invoke-RestMethod 'http://127.0.0.1:18080/ready' -TimeoutSec 2 -MaximumRedirection 0
    } catch { return $false }
    if ($ready.status -ne 'ready') { return $false }
    try {
        $null=Invoke-RestMethod 'http://127.0.0.1:18080/v1/desktop/proactive' -Method Post -TimeoutSec 2 -MaximumRedirection 0
    } catch { return [int]$_.Exception.Response.StatusCode -eq 401 }
    return $false
}
function Test-AgentOSWorker {
    $python = Join-Path $PSScriptRoot 'apps\worker\.venv\Scripts\python.exe'
    $session = (Get-Process -Id $PID).SessionId
    foreach ($process in Get-CimInstance Win32_Process -Filter "Name='python.exe' AND SessionId=$session" -OperationTimeoutSec 5) {
        if ($process.ExecutablePath -eq $python -and
            $process.CommandLine -match '\s-m\s+gateway\.run\s+--watch(?:\s|$)') { return $true }
    }
    return $false
}
function Start-AgentOSWorker {
    if (Test-AgentOSWorker) { return }
    $argsLine = '-NoProfile -NonInteractive -File "' + (Join-Path $PSScriptRoot 'start.ps1') + '" Watch'
    $worker = Start-Process -FilePath $hostExe -WorkingDirectory $PSScriptRoot -WindowStyle Hidden -PassThru -ArgumentList $argsLine
    for ($attempt = 0; $attempt -lt 15; $attempt++) {
        Start-Sleep -Seconds 1
        if ($worker.HasExited) { break }
        if (Test-AgentOSWorker) { return }
    }
    throw 'Worker startup could not be verified. Run .\start.ps1 Watch to diagnose it.'
}
function Test-AgentOSDashboard {
    try {
        $page = Invoke-WebRequest -UseBasicParsing -Uri 'http://127.0.0.1:5173/' -TimeoutSec 2 -MaximumRedirection 0
        return ($page.StatusCode -eq 200 -and $page.Content -match '<title>AgentOS .*Operator console</title>' -and $page.Content.Contains('/src/main.tsx'))
    } catch { return $false }
}
function Start-AgentOSDashboard {
    if (Test-AgentOSDashboard) { return }
    if (Get-NetTCPConnection -LocalPort 5173 -State Listen -ErrorAction SilentlyContinue) {
        throw 'Port 5173 is already occupied. The existing listener was left running.'
    }
    $argsLine = '-NoProfile -NonInteractive -File "' + (Join-Path $PSScriptRoot 'start.ps1') + '" Web'
    $web = Start-Process -FilePath $hostExe -WorkingDirectory $PSScriptRoot -WindowStyle Hidden -PassThru -ArgumentList $argsLine
    for ($attempt = 0; $attempt -lt 15; $attempt++) {
        Start-Sleep -Seconds 1
        if ($web.HasExited) { break }
        if (Test-AgentOSDashboard) { return }
    }
    throw 'Dashboard unavailable. Check npm and apps/web dependencies.'
}
function Test-JarvisWindow {
    $mutex=$null
    if ([Threading.Mutex]::TryOpenExisting('Local\AgentOS.Jarvis.Companion',[ref]$mutex)) {
        $mutex.Dispose()
        return $true
    }
    # Also recognize a companion opened before the single-instance update.
    $session=(Get-Process -Id $PID).SessionId
    foreach ($process in Get-Process -Name powershell -ErrorAction SilentlyContinue) {
        if ($process.SessionId -eq $session -and $process.MainWindowTitle -like 'Jarvis | Faster-Whisper*') { return $true }
    }
    return $false
}
function Test-JarvisFiles {
    foreach ($file in 'start.ps1','jarvis.ps1','apps\windows\.venv\Scripts\python.exe','.env.worker') {
        if (!(Test-Path -LiteralPath (Join-Path $PSScriptRoot $file) -PathType Leaf)) { throw "Missing $file. Finish local setup first." }
    }
    foreach ($tool in 'go.exe','docker.exe') { $null=Get-Command $tool -CommandType Application }
}
switch ($Mode) {
    'Disable' {
        if (Test-JarvisShortcut $shortcut) { Remove-Item -LiteralPath $shortcut }
        Write-Host 'Jarvis startup disabled. Running apps are unchanged.'
        return
    }
    'Status' {
        Write-Host "Startup shortcut installed: $(Test-JarvisShortcut $shortcut)"
        Write-Host "Jarvis API ready: $(Test-JarvisApi)"
        Write-Host "Background worker running: $(Test-AgentOSWorker)"
        Write-Host "Dashboard ready at http://127.0.0.1:5173/: $(Test-AgentOSDashboard)"
        Write-Host "Companion open: $(Test-JarvisWindow)"
        return
    }
    'Enable' {
        Test-JarvisFiles
        Write-JarvisShortcut $shortcut
        Write-Host 'Jarvis startup shortcut verified for this Windows user.'
        return
    }
    'Check' {
        Test-JarvisFiles
        $probe=Join-Path $env:TEMP ("Jarvis-"+[guid]::NewGuid().ToString()+".lnk")
        try { Write-JarvisShortcut $probe; Write-JarvisShortcut $probe }
        finally { if (Test-JarvisShortcut $probe) { Remove-Item -LiteralPath $probe } }
        Write-Host 'Launch prerequisites and temporary shortcut verification passed.'
        return
    }
}
$guard=New-Object System.Threading.Mutex($false,'Local\AgentOS.Jarvis.Starting')
try {
    try { $owned=$guard.WaitOne(0) }
    catch [System.Threading.AbandonedMutexException] { $owned=$true }
    if (!$owned) { return }
    try {
        Test-JarvisFiles
        if (!(Test-JarvisApi)) {
            if (Get-NetTCPConnection -LocalPort 18080 -State Listen -ErrorAction SilentlyContinue) {
                throw 'Port 18080 is occupied. Check the existing API before retrying.'
            }
            docker.exe desktop start --timeout 120
            if ($LASTEXITCODE) { throw 'Start Docker Desktop and retry.' }
            if (!(Test-JarvisApi)) {
                $api=Start-Process -FilePath $hostExe -WorkingDirectory $PSScriptRoot -WindowStyle Minimized -PassThru -ArgumentList ('-NoProfile -File "'+(Join-Path $PSScriptRoot 'start.ps1')+'" -Jarvis')
                $limit=[DateTime]::UtcNow.AddSeconds(150)
                while (!(Test-JarvisApi)) {
                    if ($api.HasExited -or [DateTime]::UtcNow -ge $limit) { throw 'API unavailable. Run .\start.ps1 -Jarvis to see startup errors.' }
                    Start-Sleep -Seconds 2
                }
            }
        }
        # Only start polling once the API is ready, under the same startup lock.
        try { Start-AgentOSWorker }
        catch {
            $log = Join-Path $env:LOCALAPPDATA 'AgentOS\worker-startup.log'
            Add-Content -LiteralPath $log -Value "$(Get-Date -Format o) Worker startup failed: $($_.Exception.Message)" -ErrorAction SilentlyContinue
            Write-Warning 'Worker startup failed. Check the AgentOS worker startup log.'
        }
        try { Start-AgentOSDashboard }
        catch {
            $log = Join-Path $env:LOCALAPPDATA 'AgentOS\dashboard-startup.log'
            Add-Content -LiteralPath $log -Value "$(Get-Date -Format o) Dashboard startup failed: $($_.Exception.Message)" -ErrorAction SilentlyContinue
            Write-Warning 'Dashboard startup failed. Check the AgentOS dashboard startup log.'
        }
        $open=Test-JarvisWindow
    } finally { $guard.ReleaseMutex() }
} catch {
    Add-Type -AssemblyName System.Windows.Forms
    [void][Windows.Forms.MessageBox]::Show($_.Exception.Message,'Jarvis startup')
    throw
} finally { $guard.Dispose() }
if (!$open) { & (Join-Path $PSScriptRoot 'jarvis.ps1') }
else { Write-Host 'Jarvis is already running.' }
