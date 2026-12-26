$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    $python = '.\.venv\Scripts\python.exe'
    if (!(Test-Path $python)) {
        & ..\worker\.venv\Scripts\python.exe -m venv .venv
        if ($LASTEXITCODE) { throw 'Could not prepare the speech environment.' }
    }
    & $python -m pip install --only-binary=:all: -r requirements.txt
    if ($LASTEXITCODE) { throw 'Speech dependency installation failed.' }
    & $python -m pip check
    if ($LASTEXITCODE) { throw 'Incompatible speech dependencies.' }
    $revision='536b0662742c02347bc0e980a01041f333bce120'
    $files=@{
        'config.json'='B55496AC7940A7AE47D2C01EAB40EDFD8701FEEC1229D9CCE3B40014383FB828'
        'tokenizer.json'='FB7B63191E9BB045082C79FD742A3106A12C99513AB30DF4A0D47FA6CB6FD0AB'
        'vocabulary.txt'='34CE3FE1C5041027B3F8D42912270993F986DBC4BB34CF27F951E34A1E453913'
        'model.bin'='3E305921506D8872816023E4C273E75D2419FB89B24DA97B4FE7BCE14170D671'
    }
    New-Item -ItemType Directory -Path data/small -Force | Out-Null
    foreach($name in $files.Keys) {
        $file = "data/small/$name"
        if ((Test-Path $file) -and (Get-FileHash $file).Hash -eq $files[$name]) { continue }
        curl.exe -fsSL --retry 2 --max-time 600 --proto '=https' --proto-redir '=https' -o "$file.part" "https://huggingface.co/Systran/faster-whisper-small/resolve/$revision/${name}?download=true"
        if ($LASTEXITCODE -or (Get-FileHash "$file.part").Hash -ne $files[$name]) { throw "Download or checksum failed for $name" }
        Move-Item -LiteralPath "$file.part" -Destination $file -Force
    }
    Write-Host 'Faster-Whisper Small installed and verified.'
} finally { Pop-Location }
