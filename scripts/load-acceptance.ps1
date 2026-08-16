# Load acceptance gate.
# Default: 500 devices @ 5s (~100 pos/s). For 1,500 @ 5s use:
#   $env:OSTOUL_LOAD_TARGET_RATE='300'; make load-acceptance
# Usage (after stack + seed-heavy + compose-sim-heavy have been running):
#   make load-acceptance
# Optional:
#   OSTOUL_LOAD_WINDOW_SEC=900   # steady-state window (default 900 = 15m)
#   OSTOUL_LOAD_TARGET_RATE=100  # min unique process rate (300 for 1,500×5s)
#   OSTOUL_LOAD_KAFKA_PAUSE=1    # pause kafka 30s mid-run then require recovery

$ErrorActionPreference = "Stop"

$windowSec = if ($env:OSTOUL_LOAD_WINDOW_SEC) { [int]$env:OSTOUL_LOAD_WINDOW_SEC } else { 900 }
$targetRate = if ($env:OSTOUL_LOAD_TARGET_RATE) { [double]$env:OSTOUL_LOAD_TARGET_RATE } else { 100 }
$ingestMetrics = if ($env:OSTOUL_INGEST_HTTP_METRICS) { $env:OSTOUL_INGEST_HTTP_METRICS } else { "http://localhost:2113/metrics" }
$outboxMetrics = if ($env:OSTOUL_INGEST_METRICS) { $env:OSTOUL_INGEST_METRICS } else { "http://localhost:2114/metrics" }
$workerMetrics = if ($env:OSTOUL_WORKER_METRICS) { $env:OSTOUL_WORKER_METRICS } else { "http://localhost:2115/metrics" }
$composeFile = "deploy/docker/docker-compose.yml"

function Get-Metrics([string]$url) {
  try {
    return (Invoke-WebRequest -UseBasicParsing -Uri $url -TimeoutSec 5).Content
  } catch {
    # Compose often keeps metrics on the container network only — fall back to docker exec.
    $map = @{
      "http://localhost:2113/metrics" = @("docker-ingest-http-1", "http://127.0.0.1:2113/metrics")
      "http://localhost:2114/metrics" = @("docker-ingest-1", "http://127.0.0.1:2114/metrics")
      "http://localhost:2115/metrics" = @("docker-worker-1", "http://127.0.0.1:2115/metrics")
    }
    if ($map.ContainsKey($url)) {
      $c = $map[$url][0]
      $inner = $map[$url][1]
      $raw = docker exec $c wget -qO- $inner 2>$null
      if ($null -eq $raw) { throw "metrics unavailable via host and docker exec ($c)" }
      if ($raw -is [array]) { return ($raw -join "`n") }
      return [string]$raw
    }
    throw
  }
}

function Get-Counter([string]$text, [string]$name, [string]$labelMatch = "") {
  $sum = 0.0
  foreach ($line in ($text -split "`n")) {
    if ($line -match '^\s*#') { continue }
    if ($line -notmatch [regex]::Escape($name)) { continue }
    if ($labelMatch -and ($line -notmatch $labelMatch)) { continue }
    if ($line -match '([0-9]+(?:\.[0-9]+)?)\s*$') {
      $sum += [double]$Matches[1]
    }
  }
  return $sum
}

function Get-GaugeMax([string]$text, [string]$name) {
  $max = 0.0
  foreach ($line in ($text -split "`n")) {
    if ($line -match '^\s*#') { continue }
    if ($line -notmatch [regex]::Escape($name)) { continue }
    if ($line -match '([0-9]+(?:\.[0-9]+)?)\s*$') {
      $v = [double]$Matches[1]
      if ($v -gt $max) { $max = $v }
    }
  }
  return $max
}

Write-Host "load-acceptance: target_rate>=${targetRate}/s window=${windowSec}s from $ingestMetrics"

$t0Ingest = Get-Metrics $ingestMetrics
$ok0 = Get-Counter $t0Ingest "ostoul_raw_webhook_processed_total" 'status="ok"'
$err0 = Get-Counter $t0Ingest "ostoul_raw_webhook_processed_total" 'status="error"'
$dlq0 = Get-Counter $t0Ingest "ostoul_raw_webhook_dlq_total"
$enqErr0 = Get-Counter $t0Ingest "ostoul_raw_webhook_publish_errors_total"
$enqSum0 = Get-Counter $t0Ingest "ostoul_traccar_webhook_enqueue_duration_ms_sum"
$enqCnt0 = Get-Counter $t0Ingest "ostoul_traccar_webhook_enqueue_duration_ms_count"

if ($env:OSTOUL_LOAD_KAFKA_PAUSE -eq "1") {
  $mid = [Math]::Floor($windowSec / 2)
  Write-Host "sleeping ${mid}s then pausing kafka 30s"
  Start-Sleep -Seconds $mid
  docker compose --env-file .env -f $composeFile pause kafka
  Start-Sleep -Seconds 30
  docker compose --env-file .env -f $composeFile unpause kafka
  $remain = $windowSec - $mid - 30
  if ($remain -gt 0) { Start-Sleep -Seconds $remain }
} else {
  Start-Sleep -Seconds $windowSec
}

$t1Ingest = Get-Metrics $ingestMetrics
$t1Outbox = Get-Metrics $outboxMetrics
$t1Worker = Get-Metrics $workerMetrics

$ok1 = Get-Counter $t1Ingest "ostoul_raw_webhook_processed_total" 'status="ok"'
$err1 = Get-Counter $t1Ingest "ostoul_raw_webhook_processed_total" 'status="error"'
$dlq1 = Get-Counter $t1Ingest "ostoul_raw_webhook_dlq_total"
$enqErr1 = Get-Counter $t1Ingest "ostoul_raw_webhook_publish_errors_total"
$enqSum1 = Get-Counter $t1Ingest "ostoul_traccar_webhook_enqueue_duration_ms_sum"
$enqCnt1 = Get-Counter $t1Ingest "ostoul_traccar_webhook_enqueue_duration_ms_count"
$lag = Get-GaugeMax $t1Ingest "ostoul_raw_webhook_consumer_lag"
$outboxPending = Get-GaugeMax $t1Outbox "ostoul_ingest_outbox_pending"
$workerLag = Get-GaugeMax $t1Worker "ostoul_worker_consumer_lag"

$okDelta = $ok1 - $ok0
$errDelta = $err1 - $err0
$dlqDelta = $dlq1 - $dlq0
$enqErrDelta = $enqErr1 - $enqErr0
$rate = $okDelta / [Math]::Max(1, $windowSec)
$enqCntDelta = $enqCnt1 - $enqCnt0
$enqAvgMs = 0
if ($enqCntDelta -gt 0) {
  $enqAvgMs = ($enqSum1 - $enqSum0) / $enqCntDelta
}

Write-Host ("processed_ok={0:N0} rate={1:N1}/s enqueue_avg_ms={2:N1} lag={3} outbox_pending={4} worker_lag={5}" -f $okDelta, $rate, $enqAvgMs, $lag, $outboxPending, $workerLag)
Write-Host ("errors={0} dlq={1} enqueue_errors={2}" -f $errDelta, $dlqDelta, $enqErrDelta)

$failed = $false
if ($rate -lt $targetRate) {
  Write-Host "FAIL: unique process rate $rate < ${targetRate}/s"
  $failed = $true
}
if ($errDelta -gt 0 -or $dlqDelta -gt 0 -or $enqErrDelta -gt 0) {
  Write-Host "FAIL: non-zero process/dlq/enqueue errors"
  $failed = $true
}
if ($lag -gt 500) {
  Write-Host "FAIL: raw consumer lag $lag > 500"
  $failed = $true
}
if ($enqAvgMs -gt 200) {
  Write-Host "FAIL: enqueue avg ${enqAvgMs}ms > 200ms (p99 proxy)"
  $failed = $true
}
if ($outboxPending -gt 1000) {
  Write-Host "FAIL: outbox pending $outboxPending > 1000"
  $failed = $true
}
if ($workerLag -gt 5000) {
  Write-Host "FAIL: worker lag $workerLag > 5000"
  $failed = $true
}

# Pipeline delay: use histogram count growth as presence check; avg from _ms summary when present.
$delaySum0 = Get-Counter $t0Ingest "ostoul_position_pipeline_delay_ms_sum"
$delayCnt0 = Get-Counter $t0Ingest "ostoul_position_pipeline_delay_ms_count"
$delaySum1 = Get-Counter $t1Ingest "ostoul_position_pipeline_delay_ms_sum"
$delayCnt1 = Get-Counter $t1Ingest "ostoul_position_pipeline_delay_ms_count"
$delayCntDelta = $delayCnt1 - $delayCnt0
if ($delayCntDelta -gt 0) {
  $delayAvgMs = ($delaySum1 - $delaySum0) / $delayCntDelta
  Write-Host ("pipeline_delay_avg_ms={0:N1}" -f $delayAvgMs)
  if ($delayAvgMs -gt 5000) {
    Write-Host "FAIL: pipeline delay avg ${delayAvgMs}ms > 5000ms (p99 proxy)"
    $failed = $true
  }
}

$recv1 = Get-Counter $t1Ingest "ostoul_positions_received_total"
$pers1 = Get-Counter $t1Ingest "ostoul_positions_persisted_total"
$hot1 = Get-Counter $t1Ingest "ostoul_position_events_emitted_total" 'path="hot"'
Write-Host ("positions_received={0} persisted={1} events_hot={2}" -f $recv1, $pers1, $hot1)
if ($okDelta -gt 0) {
  if ($recv1 -le 0) {
    Write-Host "FAIL: ostoul_positions_received_total missing/zero after traffic"
    $failed = $true
  }
  if ($pers1 -le 0) {
    Write-Host "FAIL: ostoul_positions_persisted_total missing/zero after traffic"
    $failed = $true
  }
  if ($hot1 -le 0) {
    Write-Host "FAIL: ostoul_position_events_emitted_total{path=hot} missing/zero after traffic"
    $failed = $true
  }
}

if ($failed) {
  exit 1
}
Write-Host "PASS: load-acceptance gates met (target_rate>=${targetRate}/s)"
exit 0
