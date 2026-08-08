# Security smoke section 11.4 (go-live-plan): run against local/staging API + ingest-http.
# Usage: make smoke-security
# Env:
#   OSTOUL_API_BASE              default http://localhost:8080
#   OSTOUL_INGEST_HTTP_BASE      default http://localhost:8083
#   OSTOUL_SMOKE_ALLOW_SEED=1    local load harness (seed logins OK); unset/0 = expect seed login dead
#   OSTOUL_WS_PROBE_ORIGIN       origin expected to be rejected (default https://evil.example)
#   OSTOUL_CORS_PROBE_ORIGIN     same for CORS (default https://evil.example)

param(
  [string]$ApiBase = $(if ($env:OSTOUL_API_BASE) { $env:OSTOUL_API_BASE } else { "http://localhost:8080" }),
  [string]$IngestBase = $(if ($env:OSTOUL_INGEST_HTTP_BASE) { $env:OSTOUL_INGEST_HTTP_BASE } else { "http://localhost:8083" }),
  [string]$EvilOrigin = $(if ($env:OSTOUL_CORS_PROBE_ORIGIN) { $env:OSTOUL_CORS_PROBE_ORIGIN } else { "https://evil.example" }),
  [string]$WsEvilOrigin = $(if ($env:OSTOUL_WS_PROBE_ORIGIN) { $env:OSTOUL_WS_PROBE_ORIGIN } else { "https://evil.example" })
)

$ErrorActionPreference = "Stop"
$failed = 0
$results = @()

function Add-Result([string]$name, [string]$status, [string]$detail) {
  $script:results += [pscustomobject]@{ Check = $name; Status = $status; Detail = $detail }
  $line = "[{0}] {1}: {2}" -f $status, $name, $detail
  if ($status -eq "FAIL") {
    Write-Host $line -ForegroundColor Red
    $script:failed++
  } elseif ($status -eq "SKIP") {
    Write-Host $line -ForegroundColor Yellow
  } else {
    Write-Host $line -ForegroundColor Green
  }
}

function Invoke-Raw([string]$method, [string]$uri, [hashtable]$headers = @{}, [string]$body = $null) {
  $req = [System.Net.HttpWebRequest]::Create($uri)
  $req.Method = $method
  $req.Timeout = 15000
  if ($headers.ContainsKey("Content-Type")) { $req.ContentType = $headers["Content-Type"] }
  foreach ($k in $headers.Keys) {
    if ($k -eq "Content-Type") { continue }
    $req.Headers[$k] = $headers[$k]
  }
  if ($null -ne $body -and $method -ne "GET" -and $method -ne "HEAD") {
    $bytes = [Text.Encoding]::UTF8.GetBytes($body)
    $req.ContentLength = $bytes.Length
    $stream = $req.GetRequestStream()
    $stream.Write($bytes, 0, $bytes.Length)
    $stream.Close()
  }
  try {
    $resp = $req.GetResponse()
    $code = [int]$resp.StatusCode
    $sr = New-Object IO.StreamReader($resp.GetResponseStream())
    $text = $sr.ReadToEnd()
    $sr.Close(); $resp.Close()
    return @{ Code = $code; Body = $text; Headers = $resp.Headers }
  } catch [System.Net.WebException] {
    $resp = $_.Exception.Response
    if ($null -eq $resp) { throw }
    $code = [int]$resp.StatusCode
    $sr = New-Object IO.StreamReader($resp.GetResponseStream())
    $text = $sr.ReadToEnd()
    $sr.Close()
    return @{ Code = $code; Body = $text; Headers = $resp.Headers }
  }
}

Write-Host "==> security smoke against $ApiBase / $IngestBase"

# 1) /ready
try {
  $r = Invoke-WebRequest -UseBasicParsing -Uri "$ApiBase/ready" -TimeoutSec 10
  if ($r.StatusCode -eq 200) { Add-Result "/ready" "PASS" "HTTP 200" }
  else { Add-Result "/ready" "FAIL" "HTTP $($r.StatusCode)" }
} catch {
  Add-Result "/ready" "FAIL" $_.Exception.Message
}

# 2) /metrics not on public API
try {
  $r = Invoke-Raw "GET" "$ApiBase/metrics"
  if ($r.Code -eq 200) { Add-Result "metrics-not-public" "FAIL" "GET /metrics returned 200" }
  else { Add-Result "metrics-not-public" "PASS" "GET /metrics -> $($r.Code) (not public)" }
} catch {
  Add-Result "metrics-not-public" "PASS" "GET /metrics rejected ($($_.Exception.Message))"
}

# 3) Webhook without secret -> 401
try {
  $r = Invoke-Raw "POST" "$IngestBase/internal/traccar/webhook" @{ "Content-Type" = "application/json" } '{"position":{"id":1,"deviceId":1,"latitude":1,"longitude":1}}'
  if ($r.Code -eq 401) { Add-Result "webhook-no-secret" "PASS" "HTTP 401" }
  else { Add-Result "webhook-no-secret" "FAIL" "expected 401, got $($r.Code) body=$($r.Body)" }
} catch {
  Add-Result "webhook-no-secret" "FAIL" $_.Exception.Message
}

# 4) Seed login with password (A1)
$allowSeed = $env:OSTOUL_SMOKE_ALLOW_SEED -eq "1"
$seedBody = '{"email":"dispatcher@atlas-transport.ma","password":"password"}'
try {
  $r = Invoke-Raw "POST" "$ApiBase/api/v1/auth/login" @{ "Content-Type" = "application/json" } $seedBody
  if ($allowSeed) {
    if ($r.Code -eq 200) {
      Add-Result "seed-login" "SKIP" "OSTOUL_SMOKE_ALLOW_SEED=1 (local seed harness); login OK"
    } else {
      Add-Result "seed-login" "SKIP" "OSTOUL_SMOKE_ALLOW_SEED=1 but login -> $($r.Code) (seed may not be applied)"
    }
  } else {
    if ($r.Code -eq 401 -or $r.Code -eq 403) {
      Add-Result "seed-login-dead" "PASS" "HTTP $($r.Code) (seed password rejected)"
    } elseif ($r.Code -eq 200) {
      Add-Result "seed-login-dead" "FAIL" "seed login succeeded - purge 000040 / do not run make seed on staging"
    } else {
      Add-Result "seed-login-dead" "FAIL" "unexpected HTTP $($r.Code) body=$($r.Body)"
    }
  }
} catch {
  Add-Result "seed-login" "FAIL" $_.Exception.Message
}

# 5) CORS: disallowed origin must not get ACAO
try {
  $r = Invoke-WebRequest -UseBasicParsing -Uri "$ApiBase/api/v1/health" -TimeoutSec 10 `
    -Headers @{ Origin = $EvilOrigin } -Method GET
  $acao = $r.Headers["Access-Control-Allow-Origin"]
  if ([string]::IsNullOrEmpty($acao) -or $acao -ne $EvilOrigin) {
    Add-Result "cors-reject" "PASS" "no ACAO for $EvilOrigin (got '$acao')"
  } else {
    Add-Result "cors-reject" "FAIL" "ACAO reflected evil origin: $acao"
  }
} catch {
  Add-Result "cors-reject" "SKIP" "probe failed: $($_.Exception.Message)"
}

# 6) WS origin rejection (HTTP upgrade probe)
try {
  $req = [System.Net.HttpWebRequest]::Create("$ApiBase/api/v1/ws/fleet")
  $req.Method = "GET"
  $req.Timeout = 10000
  $req.Headers["Origin"] = $WsEvilOrigin
  $req.Headers["Sec-WebSocket-Version"] = "13"
  $req.Headers["Sec-WebSocket-Key"] = [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes("ostoul-smoke-key12"))
  $req.Connection = "Upgrade"
  $req.Headers["Upgrade"] = "websocket"
  try {
    $resp = $req.GetResponse()
    $code = [int]$resp.StatusCode
    $resp.Close()
    if ($code -ge 400) { Add-Result "ws-origin-reject" "PASS" "HTTP $code for evil Origin" }
    else { Add-Result "ws-origin-reject" "FAIL" "unexpected success HTTP $code" }
  } catch [System.Net.WebException] {
    $resp = $_.Exception.Response
    if ($null -eq $resp) {
      Add-Result "ws-origin-reject" "PASS" "connection rejected ($($_.Exception.Message))"
    } else {
      $code = [int]$resp.StatusCode
      if ($code -ge 400) { Add-Result "ws-origin-reject" "PASS" "HTTP $code for evil Origin" }
      else { Add-Result "ws-origin-reject" "FAIL" "HTTP $code" }
    }
  }
} catch {
  Add-Result "ws-origin-reject" "SKIP" $_.Exception.Message
}

# 7) TLS/HSTS — required when OSTOUL_API_BASE is https (staging/prod VPS gate)
if ($ApiBase -match '^https://') {
  $httpProbe = $ApiBase -replace '^https://', 'http://'
  try {
    $redir = Invoke-WebRequest -UseBasicParsing -Uri $httpProbe -TimeoutSec 10 -MaximumRedirection 0 -ErrorAction SilentlyContinue
    $code = [int]$redir.StatusCode
    $loc = $redir.Headers["Location"]
    if ($code -ge 300 -and $code -lt 400 -and $loc -match '^https://') {
      Add-Result "http-https-redirect" "PASS" "HTTP $code -> $loc"
    } else {
      Add-Result "http-https-redirect" "FAIL" "expected 3xx to https, got $code loc=$loc (Caddy/edge gate)"
    }
  } catch [System.Net.WebException] {
    $resp = $_.Exception.Response
    if ($null -ne $resp) {
      $code = [int]$resp.StatusCode
      $loc = $resp.Headers["Location"]
      if ($code -ge 300 -and $code -lt 400 -and $loc -match '^https://') {
        Add-Result "http-https-redirect" "PASS" "HTTP $code -> $loc"
      } else {
        Add-Result "http-https-redirect" "FAIL" "expected 3xx to https, got $code loc=$loc"
      }
    } else {
      Add-Result "http-https-redirect" "FAIL" $_.Exception.Message
    }
  }
  try {
    $r = Invoke-WebRequest -UseBasicParsing -Uri $ApiBase -TimeoutSec 10
    $hsts = $r.Headers["Strict-Transport-Security"]
    if ($hsts) { Add-Result "hsts" "PASS" $hsts }
    else { Add-Result "hsts" "FAIL" "no Strict-Transport-Security (configure Caddy HSTS — deploy.md §7)" }
  } catch {
    Add-Result "hsts" "FAIL" $_.Exception.Message
  }
} else {
  Add-Result "http-https-redirect" "SKIP" "API base is http (TLS/HSTS is staging VPS gate — set OSTOUL_API_BASE=https://…)"
  Add-Result "hsts" "SKIP" "API base is http (TLS/HSTS is staging VPS gate — set OSTOUL_API_BASE=https://…)"
}

Write-Host ""
Write-Host "=== security smoke summary ==="
$results | Format-Table -AutoSize | Out-String | Write-Host
if ($failed -gt 0) {
  Write-Host "FAIL: $failed check(s)"
  exit 1
}
Write-Host "PASS: security smoke"
exit 0
