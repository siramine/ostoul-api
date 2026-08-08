# Pilot smoke section 11.1: login -> positions -> trips -> alerts -> jobs.
# Prefer Admin-provisioned bootstrap user (prod posture). Local seed is fallback only.
# Usage: make smoke-pilot
# Env:
#   OSTOUL_API_BASE
#   OSTOUL_SMOKE_EMAIL / OSTOUL_SMOKE_PASSWORD  (required for bootstrap Admin)
#   OSTOUL_SMOKE_ORG_ID                        optional X-Org-Id
#   OSTOUL_SMOKE_ALLOW_SEED=1                  allow atlas seed login fallback

param(
  [string]$ApiBase = $(if ($env:OSTOUL_API_BASE) { $env:OSTOUL_API_BASE } else { "http://localhost:8080" }),
  [string]$Email = $(if ($env:OSTOUL_SMOKE_EMAIL) { $env:OSTOUL_SMOKE_EMAIL } else { "" }),
  [string]$Password = $(if ($env:OSTOUL_SMOKE_PASSWORD) { $env:OSTOUL_SMOKE_PASSWORD } else { "" }),
  [string]$OrgId = $(if ($env:OSTOUL_SMOKE_ORG_ID) { $env:OSTOUL_SMOKE_ORG_ID } else { "" })
)

$ErrorActionPreference = "Stop"
$gaps = @()
$failed = 0

function Note-Gap([string]$msg) { $script:gaps += $msg; Write-Host "GAP: $msg" -ForegroundColor Yellow }
function Fail([string]$msg) { Write-Host "FAIL: $msg" -ForegroundColor Red; $script:failed++ }
function Pass([string]$msg) { Write-Host "PASS: $msg" -ForegroundColor Green }

Write-Host "==> pilot smoke against $ApiBase"

foreach ($path in @("/health", "/ready")) {
  try {
    $r = Invoke-WebRequest -UseBasicParsing -Uri "$ApiBase$path" -TimeoutSec 10
    if ($r.StatusCode -eq 200) { Pass "$path -> 200" } else { Fail "$path -> $($r.StatusCode)" }
  } catch { Fail "$path $($_.Exception.Message)" }
}

$usedSeed = $false
if (-not $Email -or -not $Password) {
  if ($env:OSTOUL_SMOKE_ALLOW_SEED -eq "1") {
    $Email = "dispatcher@atlas-transport.ma"
    $Password = "password"
    $usedSeed = $true
    Note-Gap "OSTOUL_SMOKE_EMAIL/PASSWORD unset - using local seed dispatcher (not prod posture)"
  } else {
    Fail "set OSTOUL_SMOKE_EMAIL and OSTOUL_SMOKE_PASSWORD (bootstrap Admin), or OSTOUL_SMOKE_ALLOW_SEED=1 for local only"
    Write-Host "Hint: make bootstrap ARGS='-tenant-name PilotCo -email admin@pilot.ma -name Ada -password ...'"
    exit 1
  }
}

Write-Host "==> login as $Email"
try {
  $login = Invoke-RestMethod -Method Post -Uri "$ApiBase/api/v1/auth/login" `
    -ContentType "application/json" `
    -Body (@{ email = $Email; password = $Password } | ConvertTo-Json)
} catch {
  Fail "login failed: $($_.Exception.Message)"
  exit 1
}
$token = $login.accessToken
if (-not $token) { Fail "empty accessToken"; exit 1 }
Pass "login (accessToken present)"
if ($usedSeed) { Note-Gap "authenticated via make seed user - staging/prod must use bootstrap Admin" }

$headers = @{ Authorization = "Bearer $token" }
if (-not $OrgId) {
  try {
    $me = Invoke-RestMethod -Method Get -Uri "$ApiBase/api/v1/auth/me" -Headers $headers
    if ($me.tenantId) { $OrgId = $me.tenantId }
  } catch { Note-Gap "/auth/me failed: $($_.Exception.Message)" }
}
if ($OrgId) { $headers["X-Org-Id"] = $OrgId }

function Get-Api([string]$path) {
  return Invoke-RestMethod -Method Get -Uri "$ApiBase$path" -Headers $headers
}

try {
  $pos = Get-Api "/api/v1/vehicles/positions"
  $n = 0
  if ($pos.items) { $n = @($pos.items).Count }
  elseif ($pos -is [array]) { $n = $pos.Count }
  Pass "positions -> 200 (items=$n)"
  if ($n -eq 0) { Note-Gap "positions empty - map needs devices/telemetry (bootstrap Admin alone has no fleet)" }
} catch { Fail "positions: $($_.Exception.Message)" }

try {
  $trips = Get-Api "/api/v1/trips?limit=5"
  Pass "trips -> 200"
  $tn = 0
  if ($trips.items) { $tn = @($trips.items).Count }
  if ($tn -eq 0) { Note-Gap "trips empty (OK if no telemetry yet)" }
} catch { Fail "trips: $($_.Exception.Message)" }

try {
  $null = Get-Api "/api/v1/alerts?limit=5"
  Pass "alerts -> 200"
} catch { Fail "alerts: $($_.Exception.Message)" }

try {
  $jobs = Get-Api "/api/v1/jobs?limit=5"
  Pass "jobs -> 200"
  $jn = 0
  if ($jobs.items) { $jn = @($jobs.items).Count }
  if ($jn -eq 0) { Note-Gap "jobs empty - PoD path needs a dispatch job (seed fixtures or create via UI)" }
} catch { Fail "jobs: $($_.Exception.Message)" }

try {
  $req = [System.Net.HttpWebRequest]::Create("$ApiBase/api/v1/fleets?access_token=$token")
  $req.Method = "GET"
  $req.Timeout = 10000
  try {
    $resp = $req.GetResponse(); $code = [int]$resp.StatusCode; $resp.Close()
  } catch [System.Net.WebException] {
    if ($_.Exception.Response) { $code = [int]$_.Exception.Response.StatusCode } else { throw }
  }
  if ($code -eq 401) { Pass "query access_token on /fleets -> 401" }
  else { Fail "query access_token on /fleets expected 401, got $code" }
} catch { Fail "query-token probe: $($_.Exception.Message)" }

Write-Host ""
Write-Host "=== pilot smoke summary ==="
if ($gaps.Count -gt 0) {
  Write-Host "Gaps ($($gaps.Count)):"
  $gaps | ForEach-Object { Write-Host "  - $_" }
}
if ($failed -gt 0) {
  Write-Host "FAIL: $failed check(s)"
  exit 1
}
Write-Host "PASS: pilot smoke (see gaps above if any)"
exit 0
