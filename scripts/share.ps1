# Shares the running studio on the internet with a free Cloudflare Tunnel.
#
#   scripts\share.ps1            # temporary https://<random>.trycloudflare.com link
#
# Your teammates open the link and sign in. Everyone works on the same data
# (the data folder on this computer). Keep this window open while you share.
#
# Security: a shared studio needs accounts. When none exists, this script
# creates the first admin account for you.

param([int]$Port = 7654)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$exe = Join-Path $root 'dist\kleos.exe'
if (-not (Test-Path $exe)) { throw "Build the studio first: run 'Setup (first time).bat'." }

if (-not (Get-Command cloudflared -ErrorAction SilentlyContinue)) {
    Write-Host 'Installing cloudflared (Cloudflare Tunnel)...'
    winget install --id Cloudflare.cloudflared -e --silent --accept-package-agreements --accept-source-agreements
    $env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')
}

# 1. Accounts are required before the studio is reachable from the internet.
$users = & $exe user list 2>$null
if (-not $users) {
    Write-Host 'No accounts yet. Create the first admin account (it turns on sign-in):' -ForegroundColor Yellow
    $name = Read-Host 'Your name'
    $email = Read-Host 'Your e-mail'
    $pw = Read-Host 'Password (min 6 characters)' -AsSecureString
    $plain = [Runtime.InteropServices.Marshal]::PtrToStringAuto([Runtime.InteropServices.Marshal]::SecureStringToBSTR($pw))
    & $exe user add --name $name --email $email --password $plain --role admin
    if ($LASTEXITCODE -ne 0) { throw 'Could not create the account.' }
    Write-Host 'Add your teammates later in Settings -> Team & API.' -ForegroundColor Green
}

# 2. Make sure the studio runs.
try { Invoke-RestMethod "http://127.0.0.1:$Port/api/health" -TimeoutSec 3 | Out-Null }
catch {
    Write-Host 'Starting the studio...'
    Start-Process -FilePath $exe -ArgumentList 'serve', '--no-browser', '--port', $Port -WindowStyle Minimized
    Start-Sleep -Seconds 3
}

# 3. Open the tunnel. cloudflared prints the public https link.
Write-Host "`nOpening the tunnel. Send the https://....trycloudflare.com link below to your teammates." -ForegroundColor Cyan
Write-Host "The link changes every time; for a fixed address use a free Cloudflare account (see README)." -ForegroundColor DarkGray
cloudflared tunnel --no-autoupdate --url "http://127.0.0.1:$Port"
