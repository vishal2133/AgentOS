# Optional local neural speech for the companion. Run after jarvis.ps1 -Setup.
$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try {
    & .\.venv\Scripts\python.exe -m pip install --only-binary=:all: piper-tts==1.5.0
    if ($LASTEXITCODE) { throw 'Piper installation failed.' }
    $base='https://huggingface.co/rhasspy/piper-voices/resolve/6f75de497640247e030d7607ac2a5fe335b6f8e9/en/en_GB/jenny_dioco/medium'
    $files=[ordered]@{
        'MODEL_CARD'='851F5B7FFE4B50FF3235192BAEF96A1943CDA6B4BFA1C9BADCF6CF78B6FFC292'
        'en_GB-jenny_dioco-medium.onnx.json'='2D28804145E37CF6B277D17417769A2C84F6E4157273678DFE495240CC6E00E9'
        'en_GB-jenny_dioco-medium.onnx'='62BA183A504CFCD8816EC1B50EE856ED318CCC9DD22FD0BEDD7D839C95DFA20E'
    }
    New-Item -ItemType Directory -Force data/voice | Out-Null
    foreach($name in $files.Keys) {
        $file="data/voice/$name"
        if ((Test-Path $file) -and (Get-FileHash $file).Hash -eq $files[$name]) { continue }
        curl.exe -fsSL --retry 2 --max-time 300 --proto '=https' --proto-redir '=https' -o "$file.part" "$base/${name}?download=true"
        if ($LASTEXITCODE -or (Get-FileHash "$file.part").Hash -ne $files[$name]) { throw "Voice download failed for $name" }
        Move-Item -LiteralPath "$file.part" -Destination $file -Force
    }
} finally { Pop-Location }
