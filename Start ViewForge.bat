@echo off
rem Starts ViewForge and opens it in your browser.
cd /d "%~dp0"
if exist "dist\kleos.exe" (
  "dist\kleos.exe" %*
) else (
  echo ViewForge is not built yet. Running the one-time setup...
  powershell -ExecutionPolicy Bypass -File "scripts\setup.ps1"
  if exist "dist\kleos.exe" "dist\kleos.exe" %*
)
pause
