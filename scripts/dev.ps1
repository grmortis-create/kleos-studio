# Development mode: Go API with live data in .\data + Vite UI with hot reload.
#   scripts\dev.ps1     then open http://localhost:5173
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
if (-not (Get-Command go -ErrorAction SilentlyContinue) -and (Test-Path 'C:\Program Files\Go\bin\go.exe')) {
    $env:Path = "C:\Program Files\Go\bin;$env:Path"
}
$api = Start-Process -PassThru -NoNewWindow go -ArgumentList 'run', './cmd/kleos', 'serve', '--no-browser', '--data', "$root\data"
try {
    Push-Location web
    npm run dev
} finally {
    Pop-Location
    if ($api -and -not $api.HasExited) { Stop-Process -Id $api.Id -Force }
}
