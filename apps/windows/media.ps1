param(
    [Parameter(Mandatory)][ValidateSet('pause','resume','next','previous','forward','back','mute','unmute','louder','quieter','volume','probe','initialize','brighter','dimmer','brightness','screenshot','minimize','restore')][string]$Action,
    [ValidateRange(0,100)][int]$Level
)
$ErrorActionPreference = 'Stop'
if ($Action -in 'brightness','brighter','dimmer') {
    if ($Action -ne 'brightness') {
        $display = Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightness | Where-Object Active | Select-Object -First 1
        if (!$display) { throw 'No supported display' }
        if (!$Level) { $Level = 10 }
        $delta = if ($Action -eq 'brighter') { $Level } else { -$Level }
        $Level = [Math]::Min(100,[Math]::Max(1,([int]$display.CurrentBrightness + $delta)))
    }
    if ($Level -lt 1) { throw 'Brightness must be 1 to 100' }
    $monitor = Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightnessMethods | Where-Object { $_.Active -and (!$display -or $_.InstanceName -eq $display.InstanceName) } | Select-Object -First 1
    if (!$monitor) { throw 'No supported display' }
    $result = Invoke-CimMethod -InputObject $monitor -MethodName WmiSetBrightness -Arguments @{Timeout=[uint32]0;Brightness=[byte]$Level}
    if ($result.ReturnValue -ne 0) { throw 'Brightness rejected' }
    return
}
if ($Action -in 'minimize','restore') {
    $shell = New-Object -ComObject Shell.Application
    if ($Action -eq 'minimize') { $shell.MinimizeAll() } else { $shell.UndoMinimizeALL() }
    return
}
if ($Action -eq 'screenshot') {
    Add-Type -AssemblyName System.Drawing,System.Windows.Forms
    $dir = Join-Path ([Environment]::GetFolderPath('MyPictures')) 'Jarvis Screenshots'
    [void][IO.Directory]::CreateDirectory($dir)
    $bounds = [Windows.Forms.Screen]::PrimaryScreen.Bounds
    $image = New-Object Drawing.Bitmap($bounds.Width,$bounds.Height)
    try {
        $graphics = [Drawing.Graphics]::FromImage($image)
        try { $graphics.CopyFromScreen($bounds.Location,[Drawing.Point]::Empty,$bounds.Size) } finally { $graphics.Dispose() }
        $image.Save((Join-Path $dir ([guid]::NewGuid().ToString()+'.png')),[Drawing.Imaging.ImageFormat]::Png)
    } finally { $image.Dispose() }
    return
}
if ($Action -eq 'volume' -and !$PSBoundParameters.ContainsKey('Level')) { throw 'Missing percentage' }
if ($Action -in 'volume','louder','quieter','mute','unmute','probe','initialize') {
    # The method order follows the Windows Core Audio COM interfaces.
    if (!('JarvisVolume' -as [type])) {
    Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
[ComImport,Guid("BCDE0395-E52F-467C-8E3D-C4579291692E")]
class DeviceEnumerator {}
[ComImport,Guid("A95664D2-9614-4F35-A746-DE8DB63617E6"),InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
interface IDevices {
    void EnumAudioEndpoints();
    void GetDefaultAudioEndpoint(int flow,int role,out IDevice device);
}
[ComImport,Guid("D666063F-1587-4E43-81F1-B948E807363F"),InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
interface IDevice {
    void Activate(ref Guid id,uint context,IntPtr options,[MarshalAs(UnmanagedType.Interface)] out IVolume volume);
}
[ComImport,Guid("5CDF2C82-841E-4546-9722-0CF74078229A"),InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
interface IVolume {
    void Register(); void Unregister(); void ChannelCount(); void SetDB();
    void SetScalar(float level,IntPtr context);
    void GetDB(); void GetScalar(out float level);
    void SetChannelDB(); void SetChannelScalar(); void GetChannelDB(); void GetChannelScalar();
    void SetMute([MarshalAs(UnmanagedType.Bool)]bool mute,IntPtr context);
}
public static class JarvisVolume {
    public static void Apply(string action,int percent){
        IDevice device; IVolume volume;
        ((IDevices)new DeviceEnumerator()).GetDefaultAudioEndpoint(0,1,out device);
        Guid id=typeof(IVolume).GUID;
        device.Activate(ref id,23,IntPtr.Zero,out volume);
        float current;
        volume.GetScalar(out current);
        switch(action){
            case "probe":return;
            case "mute":case "unmute":volume.SetMute(action=="mute",IntPtr.Zero);return;
            case "louder":current+=(percent==0?5:percent)/100f;break;
            case "quieter":current-=(percent==0?5:percent)/100f;break;
            case "volume":current=percent/100f;break;
            default:throw new ArgumentException();
        }
        volume.SetScalar(Math.Max(0f,Math.Min(1f,current)),IntPtr.Zero);
    }
}
'@
    }
    if ($Action -eq "initialize") { return }
    [JarvisVolume]::Apply($Action,$Level)
    if ($Action -ne 'probe') { return }
    Write-Output 'Default audio endpoint readable'
}

Add-Type -AssemblyName System.Runtime.WindowsRuntime
$managerType = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager,Windows.Media.Control,ContentType=WindowsRuntime]
$asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'
} | Select-Object -First 1
function Wait-JarvisMediaOperation($operation,[Type]$resultType) {
    $task = $asTask.MakeGenericMethod($resultType).Invoke($null,@($operation))
    if (!$task.Wait(2200)) { throw 'Media session timeout' }
    return $task.Result
}
$manager = Wait-JarvisMediaOperation ($managerType::RequestAsync()) $managerType
$player = $manager.GetCurrentSession()
if ($Action -eq 'probe') { Write-Output 'Media session manager available'; return }
if (!$player) { throw 'No active player' }
$operation = switch ($Action) {
    'pause' { $player.TryPauseAsync() }
    'resume' { $player.TryPlayAsync() }
    'next' { $player.TrySkipNextAsync() }
    'previous' { $player.TrySkipPreviousAsync() }
    { $_ -in 'forward','back' } {
        $timeline = $player.GetTimelineProperties()
        $info = $player.GetPlaybackInfo()
        if (!$info.Controls.IsPlaybackPositionEnabled) { throw 'Seeking unavailable' }
        $position = $timeline.Position.TotalSeconds
        if ($info.PlaybackStatus.ToString() -eq 'Playing') {
            $rate = if ($null -eq $info.PlaybackRate) { 1.0 } else { [double]$info.PlaybackRate }
            $position += ([DateTimeOffset]::Now - $timeline.LastUpdatedTime).TotalSeconds * $rate
        }
        if ($Action -eq 'forward') { $position += 10 } else { $position -= 10 }
        if ($timeline.MaxSeekTime -le $timeline.MinSeekTime) { throw 'No seek range' }
        $target = [Math]::Max($timeline.MinSeekTime.TotalSeconds,[Math]::Min($position,$timeline.MaxSeekTime.TotalSeconds))
        $player.TryChangePlaybackPositionAsync([TimeSpan]::FromSeconds($target).Ticks)
    }
}
if (!(Wait-JarvisMediaOperation $operation ([bool]))) { throw 'Player declined command' }
