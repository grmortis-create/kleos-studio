@echo off
rem Starts Kleos Studio and opens it in your browser.
cd /d "%~dp0"
if exist "dist\kleos.exe" (
  "dist\kleos.exe" %*
) else (
  echo Kleos Studio is not built yet. Running the one-time setup...
  powershell -ExecutionPolicy Bypass -File "scripts\setup.ps1"
  if exist "dist\kleos.exe" "dist\kleos.exe" %*
)
pause
