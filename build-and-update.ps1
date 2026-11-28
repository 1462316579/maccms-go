# Quick Start:
#   1. Open PowerShell in the hellogf directory
#   2. Run: .\build-and-update.ps1
#
# What it does:
#   * Compiles the Go project into maccms-go.exe
#   * If updates/pending/ already contains a stale exe from a previous
#     rollout (that the running process failed to consume, for instance
#     because the service was stopped) the script clears it first.
#   * Copies the freshly compiled EXE to updates/pending/maccms-go.exe
#   * The running service auto-detects this via fsnotify and then:
#       1. Replaces the running executable
#       2. Runs any pending database migrations (resource/migrations/*.sql)
#       3. Gracefully shuts down the HTTP server (releases the port)
#       4. Waits ~1.5s for the OS to release the socket
#       5. Spawns a new detached process that binds to the same port
#       6. Exits the old process
#   * No manual stop/start needed. The service port is only down for
#     ~2 seconds during the restart.
#
# IMPORTANT: Do NOT manually kill the maccms-go.exe process before running
#   this script. The hot-update mechanism handles everything automatically.
#   Manually killing the process will cause the port to be released
#   abruptly and may require a manual restart.
#
# For template / configuration / translation edits you don't even need to
# build: just save the file on disk and the hot-reload watcher picks it up
# within ~1 second without restarting.
#
# Database migrations: place SQL files in resource/migrations/ with names
#   like YYYYMMDDHHMMSS_description.sql. They will be executed automatically
#   during the hot-update process, before the new process starts.

param(
    [switch]$NoAutoRestart   # Build + copy only; do not rely on auto-restart (for manual environments)
)

$ErrorActionPreference = "Stop"

$ProjectRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $ProjectRoot

$TargetExe  = Join-Path $ProjectRoot "maccms-go.exe"
$PendingDir = Join-Path $ProjectRoot (Join-Path "updates" "pending")
$StagedExe  = Join-Path $PendingDir "maccms-go.exe"

Write-Host ""
Write-Host "[1/4] go build maccms-go.exe ..." -ForegroundColor Cyan
go build -o $TargetExe .
if ($LASTEXITCODE -ne 0) {
    throw "go build failed (exit=$LASTEXITCODE)"
}
Write-Host "  built: $TargetExe  ($([math]::Round((Get-Item $TargetExe).Length/1MB,2)) MB)" -ForegroundColor Green

Write-Host ""
Write-Host "[2/4] preparing updates/pending/ directory ..." -ForegroundColor Cyan
if (!(Test-Path $PendingDir)) {
    New-Item -ItemType Directory -Path $PendingDir -Force | Out-Null
}
# Clean any partial / stale update file (fsnotify emits multiple events so a
# half-overwritten file would cause the replace attempt to fail).
if (Test-Path $StagedExe) {
    $retry  = 0
    while ($retry -lt 3) {
        try {
            Remove-Item $StagedExe -Force -ErrorAction Stop
            break
        } catch {
            Start-Sleep -Milliseconds 500
            $retry++
        }
    }
}

Write-Host ""
Write-Host "[3/4] staging new executable for hot-update: $StagedExe" -ForegroundColor Cyan
# Move via a temp filename then rename into place so fsnotify only sees a
# single CREATE for the fully-written file. This avoids reading a partial
# binary on slow I/O systems.
$tempStaged = Join-Path $PendingDir ("maccms-go.exe.tmp." + [guid]::NewGuid().ToString("N").Substring(0,8))
Copy-Item -LiteralPath $TargetExe -Destination $tempStaged -Force
Move-Item -LiteralPath $tempStaged -Destination $StagedExe -Force

Write-Host ""
if ($NoAutoRestart) {
    Write-Host "[4/4] --no-auto-restart flag supplied. Exe staged; restart the service manually." -ForegroundColor Yellow
} else {
    Write-Host "[4/4] waiting for the running service to detect and apply the update ..." -ForegroundColor Cyan
    # The service usually consumes the staged file within 1-3 seconds.
    $deadline = (Get-Date).AddSeconds(30)
    $applied  = $false
    while ((Get-Date) -lt $deadline) {
        if (!(Test-Path $StagedExe)) {
            $applied = $true
            break
        }
        Start-Sleep -Milliseconds 500
    }
    if ($applied) {
        Write-Host "  Staged file was consumed by the running service -> update applied." -ForegroundColor Green
    } else {
        Write-Host "  WARNING: Staged file still present after 30s." -ForegroundColor Yellow
        Write-Host "  If maccms-go is *not* running right now, just start it normally --"
        Write-Host "  on startup it consumes updates/pending/*.exe automatically."
    }
}

Write-Host ""
Write-Host "Done." -ForegroundColor Green
