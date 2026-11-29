<#
.SYNOPSIS
    WrongTrace installer for Windows.

.DESCRIPTION
    Downloads the WrongTrace release binary, verifies its published SHA-256
    checksum, installs it as wrongtrace.exe, and adds the
    install directory to the user PATH.

        irm https://raw.githubusercontent.com/WrongStack/WrongTrace/master/install.ps1 | iex

    Environment overrides (useful with `irm | iex`, which cannot pass parameters):
      WRONGTRACE_VERSION       release tag to install (default: latest), e.g. v0.3.20
      WRONGTRACE_INSTALL_DIR   target directory (default: %LOCALAPPDATA%\Programs\WrongTrace)
      WRONGTRACE_NO_MODIFY_PATH=1  never touch the user PATH

.EXAMPLE
    .\install.ps1 -Version v0.3.20 -InstallDir C:\tools\wrongtrace

.EXAMPLE
    .\install.ps1 -Uninstall
#>
[CmdletBinding()]
param(
    [string]$Version = $env:WRONGTRACE_VERSION,
    [string]$InstallDir = $env:WRONGTRACE_INSTALL_DIR,
    [switch]$NoModifyPath = ($env:WRONGTRACE_NO_MODIFY_PATH -eq '1'),
    [switch]$Uninstall
)

$ErrorActionPreference = 'Stop'
# Invoke-WebRequest's progress bar slows large downloads dramatically on Windows PowerShell 5.1.
$ProgressPreference = 'SilentlyContinue'
# Windows PowerShell 5.1 may default to TLS 1.0, which GitHub rejects.
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$RepoUrl = 'https://github.com/WrongStack/WrongTrace'

function Write-Info([string]$Message) { Write-Host "==> $Message" -ForegroundColor Cyan }
function Write-Warn([string]$Message) { Write-Host "warning: $Message" -ForegroundColor Yellow }

if (-not $InstallDir) {
    $InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\WrongTrace'
}
$InstallDir = [IO.Path]::GetFullPath($InstallDir)
$Target = Join-Path $InstallDir 'wrongtrace.exe'

function Get-UserPathEntries {
    $raw = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not $raw) { return @() }
    return @($raw -split ';' | Where-Object { $_ })
}

function Test-SamePath([string]$A, [string]$B) {
    $entry = [Environment]::ExpandEnvironmentVariables($A.Trim().Trim('"'))
    return $entry.TrimEnd('\', '/') -ieq $B.TrimEnd('\', '/')
}

function Open-InstallLock {
    $handle = [IO.File]::Open("$Target.update.lock", 'OpenOrCreate', 'ReadWrite', 'ReadWrite')
    try {
        $handle.Lock(0, 1)
        return $handle
    } catch {
        $handle.Dispose()
        throw "Could not lock $Target for installation. Another install or update may be running: $($_.Exception.Message)"
    }
}

function Clear-InstallBackups {
    Remove-Item -LiteralPath "$Target.old" -Force -ErrorAction SilentlyContinue
    foreach ($backup in Get-ChildItem -LiteralPath $InstallDir -File -Filter 'wrongtrace.exe.update-*.exe.old') {
        Remove-Item -LiteralPath $backup.FullName -Force -ErrorAction SilentlyContinue
    }
}

if ($Uninstall) {
    if (Test-Path -LiteralPath $InstallDir -PathType Container) {
        $installLock = Open-InstallLock
        try {
            if (Test-Path -LiteralPath $Target) {
                Remove-Item -LiteralPath $Target -Force
                Write-Info "Removed $Target"
            }
            Clear-InstallBackups
        } finally { $installLock.Dispose() }
    }
    $entries = Get-UserPathEntries
    $kept = @($entries | Where-Object { -not (Test-SamePath $_ $InstallDir) })
    if (-not $NoModifyPath -and $kept.Count -ne $entries.Count) {
        [Environment]::SetEnvironmentVariable('Path', ($kept -join ';'), 'User')
        Write-Info "Removed $InstallDir from the user PATH"
    }
    Write-Info 'Data in %WRONGTRACE_HOME% (default ~\.wrongtrace) was left in place; delete it manually if unwanted.'
    return
}

# --- Platform ----------------------------------------------------------------
$cpu = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $cpu = $env:PROCESSOR_ARCHITEW6432 }
switch ($cpu) {
    'AMD64' { $Arch = 'amd64' }
    'ARM64' {
        # No native arm64 build yet; Windows on ARM runs the amd64 binary under emulation.
        Write-Warn 'No native Windows ARM64 build is published; installing the amd64 binary (runs under emulation).'
        $Arch = 'amd64'
    }
    default { throw "Unsupported architecture '$cpu'. Build from source: $RepoUrl" }
}

# --- Version -----------------------------------------------------------------
if (-not $Version) {
    Write-Info 'Resolving latest release'
    $req = [Net.HttpWebRequest]::Create("$RepoUrl/releases/latest")
    $req.Method = 'HEAD'
    $req.AllowAutoRedirect = $true
    $req.Timeout = 30000
    $resp = $req.GetResponse()
    try { $final = $resp.ResponseUri.AbsoluteUri } finally { $resp.Close() }
    if ($final -notmatch '/tag/([^/]+)$') {
        throw "Could not determine the latest release (resolved to $final)"
    }
    $Version = $Matches[1]
}
if (-not $Version.StartsWith('v')) { $Version = "v$Version" }

$Asset = "wrongtrace-$Version-windows-$Arch.exe"
$Base = "$RepoUrl/releases/download/$Version"

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$download = Join-Path $InstallDir ("wrongtrace.exe.update-" + [Guid]::NewGuid().ToString('N') + '.exe')
$sumsFile = "$download.sha256"
try {
    Write-Info "Downloading WrongTrace $Version (windows-$Arch)"
    try {
        Invoke-WebRequest -Uri "$Base/$Asset" -OutFile $download -UseBasicParsing -TimeoutSec 300
    } catch {
        throw "Download failed: $Base/$Asset ($($_.Exception.Message))"
    }

    # --- Checksum ------------------------------------------------------------
    try {
        Invoke-WebRequest -Uri "$Base/checksums.txt" -OutFile $sumsFile -UseBasicParsing -TimeoutSec 30
    } catch {
        throw "Could not download checksums.txt for $Version ($($_.Exception.Message))"
    }
    $expected = $null
    foreach ($line in Get-Content -LiteralPath $sumsFile) {
        $parts = $line -split '\s+', 2
        if ($parts.Count -eq 2 -and $parts[1].TrimStart('*').Trim() -ceq $Asset) { $expected = $parts[0] }
    }
    if ($expected -notmatch '^[0-9a-fA-F]{64}$') { throw "No valid checksum for $Asset in checksums.txt" }
    $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $download).Hash
    if ($actual -ine $expected) { throw "Checksum mismatch (expected $expected, got $actual)" }
    Write-Info 'Checksum verified'

    $reported = & $download --version
    if ($LASTEXITCODE -ne 0 -or $reported -cne "wrongtrace version $Version") {
        throw "The downloaded binary did not report the expected version $Version (got '$reported')."
    }

    $installLock = Open-InstallLock
    $backup = "$download.old"
    try {
        if (Test-Path -LiteralPath $Target) {
            Move-Item -LiteralPath $Target -Destination $backup
        }
        try {
            Move-Item -LiteralPath $download -Destination $Target
        } catch {
            if (Test-Path -LiteralPath $backup) { Move-Item -LiteralPath $backup -Destination $Target }
            throw
        }
        Clear-InstallBackups
    } finally { $installLock.Dispose() }
    Write-Info "Installed $reported to $Target"
} finally {
    Remove-Item -LiteralPath $download,$sumsFile -Force -ErrorAction SilentlyContinue
}

# --- PATH --------------------------------------------------------------------
$onUserPath = [bool](Get-UserPathEntries | Where-Object { Test-SamePath $_ $InstallDir })
if (-not $onUserPath) {
    if ($NoModifyPath) {
        Write-Warn "$InstallDir is not on your PATH; add it manually."
    } else {
        $entries = @($InstallDir) + @(Get-UserPathEntries)
        [Environment]::SetEnvironmentVariable('Path', ($entries -join ';'), 'User')
        Write-Info "Added $InstallDir to the user PATH (new terminals pick it up automatically)"
    }
}
# Make it usable in this session immediately.
$currentEntries = @($env:Path -split ';' | Where-Object { $_ -and -not (Test-SamePath $_ $InstallDir) })
$env:Path = (@($InstallDir) + $currentEntries) -join ';'

$resolved = Get-Command wrongtrace -ErrorAction SilentlyContinue
if ($resolved -and ($resolved.CommandType -ne 'Application' -or -not (Test-SamePath $resolved.Source $Target))) {
    Write-Warn "'wrongtrace' resolves to $($resolved.Definition). Use '$Target' or remove the conflicting command."
}

Write-Host ''
Write-Info 'Done. Get started with:'
Write-Host '    wrongtrace init     # agent rules, .mcp.json, git hooks'
Write-Host '    wrongtrace start    # daemon + dashboard on http://localhost:3444'
Write-Host '    wrongtrace update   # upgrade to the latest release later'
