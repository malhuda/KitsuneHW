# Build the Windows amd64 release from the locked frontend and existing generated bindings.
$ErrorActionPreference = 'Stop'
Push-Location "$PSScriptRoot\.."
$resource = 'wails_windows_amd64.syso'
try {
    if (Test-Path $resource) { throw "Refusing to overwrite $resource" }
    Push-Location frontend
    try {
        npm ci
        if ($LASTEXITCODE) { throw 'Frontend dependency installation failed' }
        npm run build
        if ($LASTEXITCODE) { throw 'Frontend build failed' }
    } finally { Pop-Location }
    wails3 generate syso -arch amd64 -icon build/windows/icon.ico -manifest build/windows/wails.exe.manifest -info build/windows/info.json -out $resource
    if ($LASTEXITCODE) { throw 'Windows icon resource generation failed' }
    try {
        go build -tags production -trimpath '-ldflags=-s -w -H windowsgui' -o bin/KitsuneHW.exe .
        if ($LASTEXITCODE) { throw 'Desktop build failed' }
    } finally { Remove-Item -LiteralPath $resource }
} finally { Pop-Location }
