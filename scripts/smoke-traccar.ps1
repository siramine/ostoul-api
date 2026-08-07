# Smoke: Traccar-shaped position → Ostoul webhook → /vehicles/positions
param(
  [string]$ApiBase = $(if ($env:OSTOUL_API_BASE) { $env:OSTOUL_API_BASE } else { "http://localhost:8080" }),
  [string]$IngestBase = $(if ($env:OSTOUL_INGEST_HTTP_BASE) { $env:OSTOUL_INGEST_HTTP_BASE } else { "http://localhost:8083" }),
  [string]$Secret = $(if ($env:OSTOUL_TRACCAR_WEBHOOK_SECRET) { $env:OSTOUL_TRACCAR_WEBHOOK_SECRET } else { "dev-webhook-secret" }),
  [string]$Email = $(if ($env:OSTOUL_SMOKE_EMAIL) { $env:OSTOUL_SMOKE_EMAIL } else { "dispatcher@atlas-transport.ma" }),
  [string]$Password = $(if ($env:OSTOUL_SMOKE_PASSWORD) { $env:OSTOUL_SMOKE_PASSWORD } else { "password" })
)

$ErrorActionPreference = "Stop"
$posId = Get-Random -Minimum 900000 -Maximum 999999
$lat = 33.5801
$lng = -7.5912
$fixTime = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")

Write-Host "==> POST $IngestBase/internal/traccar/webhook (deviceId=1001)"
$webhookBody = @{
  position = @{
    id         = $posId
    deviceId   = 1001
    latitude   = $lat
    longitude  = $lng
    speed      = 12.5
    course     = 90
    fixTime    = $fixTime
    attributes = @{ ignition = $true; smoke = $true }
  }
} | ConvertTo-Json -Depth 5

Invoke-RestMethod -Method Post -Uri "$IngestBase/internal/traccar/webhook" `
  -Headers @{ "X-Ostoul-Webhook-Secret" = $Secret } `
  -ContentType "application/json" `
  -Body $webhookBody | Out-Null

Write-Host "==> login"
$login = Invoke-RestMethod -Method Post -Uri "$ApiBase/api/v1/auth/login" `
  -ContentType "application/json" `
  -Body (@{ email = $Email; password = $Password } | ConvertTo-Json)
$token = $login.accessToken
if (-not $token) { throw "login failed (empty accessToken)" }

Write-Host "==> GET /api/v1/vehicles/positions"
$positions = Invoke-RestMethod -Method Get -Uri "$ApiBase/api/v1/vehicles/positions" `
  -Headers @{ Authorization = "Bearer $token"; "X-Org-Id" = "org_atlas" }

$wantId = "traccar:1001:$posId"
$match = @($positions.items) | Where-Object { $_.id -eq $wantId }
if (-not $match) {
  throw "expected position id $wantId not found in $($positions | ConvertTo-Json -Depth 6)"
}
if ($match.vehicleId -ne "seed_veh_1") {
  throw "expected vehicleId seed_veh_1, got $($match.vehicleId)"
}
if ([math]::Abs([double]$match.lat - $lat) -gt 0.0001) {
  throw "expected lat $lat, got $($match.lat)"
}

Write-Host "OK: Traccar position ingested with vehicleId"
