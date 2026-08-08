# Backup + restore-to-scratch smoke (A9) — Windows PowerShell.
# Usage (repo root, local compose stack up):
#   powershell -ExecutionPolicy Bypass -File .\scripts\backup-restore-drill.ps1
param(
  [string]$ComposeFile = "deploy/docker/docker-compose.yml",
  [string]$ComposeEnvFile = ".env",
  [string]$BackupDir = "data/backups",
  [string]$PgUser = $(if ($env:POSTGRES_USER) { $env:POSTGRES_USER } else { "ostoul" }),
  [string]$PgDb = $(if ($env:POSTGRES_DB) { $env:POSTGRES_DB } else { "ostoul" }),
  [string]$ScratchDb = $(if ($env:OSTOUL_RESTORE_SCRATCH_DB) { $env:OSTOUL_RESTORE_SCRATCH_DB } else { "ostoul_restore_drill" })
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

New-Item -ItemType Directory -Force -Path $BackupDir | Out-Null
$Stamp = (Get-Date).ToUniversalTime().ToString("yyyyMMddTHHmmssZ")
$Dump = Join-Path $BackupDir "ostoul-$Stamp.sql.gz"
$Raw = Join-Path $BackupDir "ostoul-$Stamp.sql"

$envArgs = @()
if (Test-Path $ComposeEnvFile) {
  $envArgs = @("--env-file", $ComposeEnvFile)
}

function Invoke-Sql {
  param([string]$Database, [string]$Sql)
  $Sql | & docker compose @envArgs -f $ComposeFile exec -T postgres psql -U $PgUser -d $Database -v ON_ERROR_STOP=1
  if ($LASTEXITCODE -ne 0) { throw "psql failed on $Database" }
}

Write-Host "==> dump $PgDb -> $Dump"
$sw = [System.Diagnostics.Stopwatch]::StartNew()

# Capture pg_dump bytes via cmd redirection (avoids Process ArgumentList quirks).
$dumpCmd = "docker compose $($envArgs -join ' ') -f `"$ComposeFile`" exec -T postgres pg_dump -U $PgUser $PgDb"
cmd /c "$dumpCmd > `"$Raw`""
if ($LASTEXITCODE -ne 0) { throw "pg_dump failed" }
if (-not (Test-Path $Raw) -or (Get-Item $Raw).Length -lt 100) {
  throw "pg_dump produced empty/missing file"
}

Add-Type -AssemblyName System.IO.Compression
$in = [System.IO.File]::OpenRead($Raw)
$out = [System.IO.File]::Create($Dump)
$gzip = New-Object System.IO.Compression.GZipStream($out, [System.IO.Compression.CompressionMode]::Compress)
$in.CopyTo($gzip)
$gzip.Dispose(); $out.Dispose(); $in.Dispose()
Remove-Item $Raw -Force
$DumpSec = [int]$sw.Elapsed.TotalSeconds
$Bytes = (Get-Item $Dump).Length
Write-Host "    dump ok (${DumpSec}s, $Bytes bytes)"

Write-Host "==> recreate scratch DB $ScratchDb"
Invoke-Sql -Database "postgres" -Sql @"
SELECT pg_terminate_backend(pid) FROM pg_stat_activity
  WHERE datname = '$ScratchDb' AND pid <> pg_backend_pid();
DROP DATABASE IF EXISTS $ScratchDb;
CREATE DATABASE $ScratchDb OWNER $PgUser;
"@

Write-Host "==> restore into $ScratchDb"
$sw.Restart()
$gunzip = New-Object System.IO.Compression.GZipStream(
  [System.IO.File]::OpenRead($Dump),
  [System.IO.Compression.CompressionMode]::Decompress)
$fs2 = [System.IO.File]::Create($Raw)
$gunzip.CopyTo($fs2)
$fs2.Dispose(); $gunzip.Dispose()
Get-Content -Raw $Raw | & docker compose @envArgs -f $ComposeFile exec -T postgres psql -U $PgUser -d $ScratchDb -v ON_ERROR_STOP=1 | Out-Null
if ($LASTEXITCODE -ne 0) { throw "restore failed" }
Remove-Item $Raw -Force
$RestoreSec = [int]$sw.Elapsed.TotalSeconds
Write-Host "    restore ok (${RestoreSec}s)"

Write-Host "==> smoke counts"
Invoke-Sql -Database $ScratchDb -Sql @"
SELECT 'tenants' AS rel, count(*)::text AS n FROM tenants
UNION ALL SELECT 'users', count(*)::text FROM users
UNION ALL SELECT 'tenant_memberships', count(*)::text FROM tenant_memberships;
"@

Write-Host "==> drop scratch DB"
Invoke-Sql -Database "postgres" -Sql "DROP DATABASE IF EXISTS $ScratchDb;"

Write-Host ""
Write-Host "RESTORE_DRILL_OK stamp=$Stamp dump=$Dump dump_sec=$DumpSec restore_sec=$RestoreSec"
Write-Host "Record these values in docs/deploy.md section 9 / go-live-plan section 7.1"
