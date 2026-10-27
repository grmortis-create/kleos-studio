# For developers: get the latest code from GitHub and rebuild.
#   scripts\update.ps1
# (Users of the built program do not need this: the studio updates itself
# from GitHub Releases - Settings -> Updates.)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
git pull --rebase --autostash
Push-Location web
npm ci --no-audit --no-fund
Pop-Location
& "$PSScriptRoot\build.ps1"
Write-Host 'Updated. Restart the studio to use the new version.' -ForegroundColor Green
