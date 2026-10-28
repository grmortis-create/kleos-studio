# Publishes a new version of Kleos Studio.
#
#   scripts\release.ps1 1.1.0
#
# It writes VERSION, commits, creates the tag v1.1.0 and pushes. GitHub
# Actions then builds every platform and publishes the release; running
# studios see "Update available" and update themselves.

param([Parameter(Mandatory = $true)][string]$Version)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$Version = $Version.TrimStart('v')
if ($Version -notmatch '^\d+\.\d+\.\d+$') { throw "Use a version like 1.2.3" }
if (git status --porcelain) { throw "Commit or stash your changes first (git status is not clean)." }
if (git tag --list "v$Version") { throw "Tag v$Version already exists." }
if (-not (Select-String -Path CHANGELOG.md -Pattern "^## v?$([regex]::Escape($Version))\b" -Quiet)) {
    throw "Add a '## $Version - <date>' section to CHANGELOG.md first (the studio shows it in What's new)."
}

Set-Content -Path VERSION -Value $Version -NoNewline -Encoding ascii
git add VERSION
git commit -m "Release v$Version"
git tag -a "v$Version" -m "Kleos Studio v$Version"
git push
git push origin "v$Version"

$repo = (gh repo view --json nameWithOwner -q .nameWithOwner 2>$null)
Write-Host "Pushed v$Version. GitHub Actions builds the release now (about 3-5 minutes)." -ForegroundColor Green
if ($repo) { Write-Host "Follow it: https://github.com/$repo/actions" }
