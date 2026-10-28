# Builds the UI and the single-file program into dist\.
#
#   scripts\build.ps1                 # dist\kleos.exe for this PC
#   scripts\build.ps1 -All            # also macOS and Linux binaries
#   scripts\build.ps1 -SkipWeb        # Go only (UI already built)

param(
    [switch]$All,
    [switch]$SkipWeb,
    [string]$Version = ''
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
if (-not (Get-Command go -ErrorAction SilentlyContinue) -and (Test-Path 'C:\Program Files\Go\bin\go.exe')) {
    $env:Path = "C:\Program Files\Go\bin;$env:Path"
}

if (-not $Version) {
    $Version = (Get-Content VERSION -ErrorAction SilentlyContinue | Select-Object -First 1)
    if (-not $Version) { $Version = '1.0.0' }
    $sha = ''
    try { $sha = (git rev-parse --short HEAD 2>$null) } catch {}
    if ($sha) { $Version = "$Version+$sha" }
}

if (-not $SkipWeb) {
    Write-Host '==> Building the UI' -ForegroundColor Cyan
    Push-Location web
    if (-not (Test-Path node_modules)) { npm ci --no-audit --no-fund }
    npm run build
    if ($LASTEXITCODE -ne 0) { Pop-Location; throw 'UI build failed' }
    Pop-Location
}

New-Item -ItemType Directory -Force dist | Out-Null
# The GitHub repository (owner/name) the studio checks for updates.
$repo = ''
try {
    $origin = (git remote get-url origin 2>$null)
    if ($origin -match 'github\.com[:/](.+?)(\.git)?$') { $repo = $Matches[1] }
} catch {}
$ldflags = "-s -w -X main.version=$Version -X main.updateRepo=$repo"

function Build-One($goos, $goarch, $out) {
    Write-Host "==> go build $goos/$goarch -> $out" -ForegroundColor Cyan
    $env:GOOS = $goos; $env:GOARCH = $goarch; $env:CGO_ENABLED = '0'
    go build -trimpath -ldflags $ldflags -o $out ./cmd/kleos
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $goos/$goarch" }
}

# The clip engine source is embedded as it is on disk: drop Python caches first.
Get-ChildItem -Path clipengine -Recurse -Directory -Filter __pycache__ -ErrorAction SilentlyContinue | Remove-Item -Recurse -Force -ErrorAction SilentlyContinue

$hostOs = (go env GOHOSTOS)
$hostArch = (go env GOHOSTARCH)
$ext = if ($hostOs -eq 'windows') { '.exe' } else { '' }
Build-One $hostOs $hostArch "dist/kleos$ext"
if ($All) {
    Build-One 'windows' 'amd64' 'dist/kleos-windows-amd64.exe'
    Build-One 'darwin' 'arm64' 'dist/kleos-macos-arm64'
    Build-One 'darwin' 'amd64' 'dist/kleos-macos-amd64'
    Build-One 'linux' 'amd64' 'dist/kleos-linux-amd64'
}
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
Write-Host "==> Built Kleos Studio $Version into dist\" -ForegroundColor Green
