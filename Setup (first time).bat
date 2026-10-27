@echo off
rem One-time setup: installs Go + Node.js if needed and builds dist\kleos.exe
cd /d "%~dp0"
powershell -ExecutionPolicy Bypass -File "scripts\setup.ps1"
pause
