# Kleos Studio - one-command setup for Windows.
#
# Installs what is missing (Go, Node.js) with winget, installs the UI
# packages, builds the UI and the single-file program dist\kleos.exe.
#
#   powershell -ExecutionPolicy Bypass -File scripts\setup.ps1
#
# Then start the studio with "Start Kleos Studio.bat" (or dist\kleos.exe).

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Write-Step($text) { Write-Host "`n==> $text" -ForegroundColor Cyan }

function Test-Command($name) { return [bool](Get-Command $name -ErrorAction SilentlyContinue) }

function Update-PathFromRegistry {
    $machine = [Environment]::GetEnvironmentVariable('Path', 'Machine')
    $user = [Environment]::GetEnvironmentVariable('Path', 'User')
    $env:Path = "$machine;$user"
}

function Install-WithWinget($id, $label) {
    if (-not (Test-Command 'winget')) {
        throw "winget is not available. Install $label manually, then run this script again."
    }
    Write-Host "Installing $label with winget..."
    winget install --id $id -e --silent --accept-package-agreements --accept-source-agreements --disable-interactivity
    Update-PathFromRegistry
}

Write-Step 'Checking Go'
if (-not (Test-Command 'go')) {
    if (Test-Path 'C:\Program Files\Go\bin\go.exe') { $env:Path = "C:\Program Files\Go\bin;$env:Path" }
    else { Install-WithWinget 'GoLang.Go' 'Go' }
}
go version

Write-Step 'Checking Node.js'
if (-not (Test-Command 'node')) {
    Install-WithWinget 'OpenJS.NodeJS.LTS' 'Node.js LTS'
}
node --version

Write-Step 'Installing UI packages (web/)'
Push-Location web
if (Test-Path package-lock.json) { npm ci --no-audit --no-fund } else { npm install --no-audit --no-fund }
Pop-Location

Write-Step 'Building the studio'
& "$PSScriptRoot\build.ps1"

Write-Step 'Optional tools'
foreach ($tool in @('claude', 'codex', 'gemini', 'yt-dlp')) {
    if (Test-Command $tool) { Write-Host ("  [x] {0,-8} found" -f $tool) -ForegroundColor Green }
    else { Write-Host ("  [ ] {0,-8} not found (optional)" -f $tool) -ForegroundColor DarkGray }
}
Write-Host @"

Optional AI command-line tools (they use your existing subscriptions):
  npm install -g @anthropic-ai/claude-code   (Claude Code)
  npm install -g @openai/codex               (OpenAI Codex)  then: codex login
  npm install -g @google/gemini-cli          (Gemini CLI)    then: gemini

Done. Start the studio:
  double-click "Start Kleos Studio.bat"   or   dist\kleos.exe
Share it with your team on the network:
  dist\kleos.exe --host 0.0.0.0
"@ -ForegroundColor Green
