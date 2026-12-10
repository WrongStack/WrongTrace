@echo off
rem WrongTrace dev runner (Windows / cmd.exe): thin wrapper around dev.ps1.
rem
rem Usage:  dev [-Port 3444] [-WatchDir .] [-NoBuild] [-NoUI]
rem
rem All arguments are passed through to dev.ps1 unchanged. Prefers PowerShell 7
rem (pwsh) and falls back to Windows PowerShell. -ExecutionPolicy Bypass applies
rem only to this one process, so a restrictive machine policy does not block it.
setlocal
set "WT_DEV_PS1=%~dp0dev.ps1"

where pwsh >nul 2>&1
if %ERRORLEVEL% equ 0 (
    pwsh -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%WT_DEV_PS1%" %*
) else (
    where powershell >nul 2>&1
    if errorlevel 1 (
        echo dev.cmd: neither pwsh nor powershell found in PATH 1>&2
        exit /b 1
    )
    powershell -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%WT_DEV_PS1%" %*
)
exit /b %ERRORLEVEL%
