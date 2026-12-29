param([ValidateSet('read','analyze','fixture')][Parameter(Mandatory)][string]$Mode)
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=New-Object System.Text.UTF8Encoding($false)
Add-Type -AssemblyName System.Drawing,System.Windows.Forms,System.Runtime.WindowsRuntime
Add-Type -TypeDefinition 'using System; using System.Runtime.InteropServices; public static class ScreenPixels { [DllImport("user32.dll")] public static extern bool SetProcessDPIAware(); [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow(); }'
[void][ScreenPixels]::SetProcessDPIAware()
$engineType=[Windows.Media.Ocr.OcrEngine,Windows.Foundation,ContentType=WindowsRuntime]
$resultType=[Windows.Media.Ocr.OcrResult,Windows.Foundation,ContentType=WindowsRuntime]
$pixel=[Windows.Graphics.Imaging.BitmapPixelFormat,Windows.Foundation,ContentType=WindowsRuntime]::Bgra8
$software=[Windows.Graphics.Imaging.SoftwareBitmap,Windows.Foundation,ContentType=WindowsRuntime]
$engine=$engineType::TryCreateFromUserProfileLanguages()
if(!$engine){throw 'No OCR language'}
$convert=[System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -like 'IAsyncOperation?1'
} | Select-Object -First 1
$convert=$convert.MakeGenericMethod($resultType)
if($Mode -eq 'fixture'){
    $rect=[Drawing.Rectangle]::new(0,0,1280,720)
}else{
    if([ScreenPixels]::GetForegroundWindow() -eq [IntPtr]::Zero){throw 'No interactive desktop'}
    $rect=[Windows.Forms.SystemInformation]::VirtualScreen
}
$w=$rect.Width
$h=$rect.Height
if($w -le 0 -or $h -le 0 -or [long]$w*$h -gt 40000000){throw 'Unsupported desktop size'}
$format=[Drawing.Imaging.PixelFormat]::Format32bppArgb
$bitmap=[Drawing.Bitmap]::new($w,$h,$format)
try{
    $g=[Drawing.Graphics]::FromImage($bitmap)
    try{
        if($Mode -eq 'fixture'){
            $g.Clear([Drawing.Color]::White)
            $font=[Drawing.Font]::new('Segoe UI',32)
            try{
                $g.DrawString('AgentOS local screen test',$font,[Drawing.Brushes]::Black,40,35)
                $g.DrawString('Build failed: missing config file',$font,[Drawing.Brushes]::Black,40,140)
                $g.FillEllipse([Drawing.Brushes]::Red,820,360,240,240)
            }finally{$font.Dispose()}
        }else{$g.CopyFromScreen($rect.Location,[Drawing.Point]::Empty,$rect.Size)}
    }finally{$g.Dispose()}
    $lines=[Collections.Generic.List[string]]::new()
    $max=[Math]::Min(4096,[int]$engineType::MaxImageDimension)
    for($y=0;$y -lt $h;$y+=$max){
        for($x=0;$x -lt $w;$x+=$max){
            $tile=[Drawing.Rectangle]::new($x,$y,[Math]::Min($w-$x,$max),[Math]::Min($h-$y,$max))
            $part=$bitmap.Clone($tile,$format)
            try{
                $bits=$part.LockBits([Drawing.Rectangle]::new(0,0,$tile.Width,$tile.Height),[Drawing.Imaging.ImageLockMode]::ReadOnly,$format)
                try{
                    $bytes=New-Object byte[] ($bits.Stride*$part.Height)
                    [Runtime.InteropServices.Marshal]::Copy($bits.Scan0,$bytes,0,$bytes.Length)
                }finally{$part.UnlockBits($bits)}
            }finally{$part.Dispose()}
            $buf=[System.Runtime.InteropServices.WindowsRuntime.WindowsRuntimeBufferExtensions]::AsBuffer($bytes)
            $image=$software::CreateCopyFromBuffer($buf,$pixel,$tile.Width,$tile.Height)
            try{
                $task=$convert.Invoke($null,@($engine.RecognizeAsync($image)))
                if(!$task.Wait(6000)){throw 'OCR timeout'}
                foreach($line in $task.Result.Lines){if($line.Text){$lines.Add($line.Text)}}
            }finally{$image.Dispose()}
        }
    }
    $jpeg=''
    if($Mode -ne 'read'){
        $ratio=[Math]::Min(1.0,704.0/[Math]::Max($w,$h))
        $thumb=[Drawing.Bitmap]::new($bitmap,[int]($w*$ratio),[int]($h*$ratio))
        $stream=[IO.MemoryStream]::new()
        try{
            $thumb.Save($stream,[Drawing.Imaging.ImageFormat]::Jpeg)
            $jpeg=[Convert]::ToBase64String($stream.ToArray())
        }finally{$stream.Dispose();$thumb.Dispose()}
    }
    $text=$lines -join [Environment]::NewLine
    if($text.Length -gt 20000){$text=$text.Substring(0,20000)+' [text truncated]'}
    [Console]::WriteLine((@{text=$text;image=$jpeg} | ConvertTo-Json -Compress))
}finally{$bitmap.Dispose()}
