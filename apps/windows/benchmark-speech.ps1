# Synthetic speech only. Nothing executes and no microphone is opened.
$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Speech
$voice=New-Object System.Speech.Synthesis.SpeechSynthesizer
try{
    $samples=foreach($rate in -1,0,1){
        $voice.Rate=$rate
        foreach($text in 'Open Calculator','Open Notepad','Open YouTube','Open Google','Open Chrome','Scroll down','Go back','Open the third one','Pause the video','Turn the volume down'){
            $stream=New-Object IO.MemoryStream
            try{
                $voice.SetOutputToWaveStream($stream)
                $voice.Speak($text)
                $voice.SetOutputToNull()
                $text+'|'+[Convert]::ToBase64String($stream.ToArray())
            }finally{$stream.Dispose()}
        }
    }
    $samples | & "$PSScriptRoot\.venv\Scripts\python.exe" -I -u "$PSScriptRoot\speech.py" --benchmark
    if($LASTEXITCODE){throw 'Benchmark failed'}
}finally{$voice.Dispose()}
