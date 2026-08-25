# Telemetry storage baseline sampler (before optimization).
# Prerequisites: seed-heavy + compose-sim-heavy running after reset-telemetry.
$ErrorActionPreference = "Continue"
$outDir = "tmp"
$log = Join-Path $outDir "tso-baseline-run.log"
$csv = Join-Path $outDir "tso-baseline-samples.csv"
$pg = "docker-postgres-1"
$windowSec = if ($env:OSTOUL_TSO_WINDOW_SEC) { [int]$env:OSTOUL_TSO_WINDOW_SEC } else { 900 }
$sampleEvery = if ($env:OSTOUL_TSO_SAMPLE_SEC) { [int]$env:OSTOUL_TSO_SAMPLE_SEC } else { 60 }
$steadyMinRate = if ($env:OSTOUL_TSO_MIN_RATE) { [double]$env:OSTOUL_TSO_MIN_RATE } else { 90.0 }

"# tso baseline started $(Get-Date -Format o) window=${windowSec}s sample=${sampleEvery}s" | Set-Content $log
"ts_iso,elapsed_s,ok_rate,ok_total,err_total,dlq_total,positions,outbox,processed,geofence_state,geofence_events,trips,alerts,audit,db_bytes,positions_bytes,outbox_bytes,processed_bytes,geofence_state_bytes,pg_cpu,pg_mem,kafka_cpu,kafka_mem,ingest_http_cpu,ingest_http_mem,worker_cpu_sum,worker_mem_sum,sim_cpu,sim_mem" | Set-Content $csv

function Get-Metrics([string]$container, [string]$url) {
  try {
    $raw = docker exec $container wget -qO- $url 2>$null
    if ($null -eq $raw) { return "" }
    if ($raw -is [array]) { return ($raw -join "`n") }
    return [string]$raw
  } catch { return "" }
}

function Sum-Counter([string]$text, [string]$name, [string]$labelMatch = "") {
  $sum = 0.0
  foreach ($line in ($text -split "`r?`n")) {
    if ($line -match '^\s*#') { continue }
    if ($line -notmatch ("^" + [regex]::Escape($name) + '(\{| )')) { continue }
    if ($labelMatch -and ($line -notmatch $labelMatch)) { continue }
    if ($line -match '([0-9]+(?:\.[0-9]+)?)\s*$') { $sum += [double]$Matches[1] }
  }
  return $sum
}

function Invoke-Pg([string]$sql) {
  $raw = docker exec -i $pg psql -U ostoul -d ostoul -At -F "," -c $sql 2>$null
  if ($raw -is [array]) { return ($raw -join "`n") }
  return [string]$raw
}

function Get-DbSnapshot {
  $sql = @"
SELECT
  (SELECT count(*) FROM positions),
  (SELECT count(*) FROM event_outbox),
  (SELECT count(*) FROM processed_events),
  (SELECT count(*) FROM vehicle_geofence_state),
  (SELECT count(*) FROM geofence_events),
  (SELECT count(*) FROM trips),
  (SELECT count(*) FROM alerts),
  (SELECT count(*) FROM traccar_webhook_audit),
  pg_database_size(current_database()),
  COALESCE((SELECT hypertable_size('public.positions'::regclass)), pg_total_relation_size('public.positions'::regclass)),
  pg_total_relation_size('public.event_outbox'::regclass),
  pg_total_relation_size('public.processed_events'::regclass),
  pg_total_relation_size('public.vehicle_geofence_state'::regclass);
"@
  $line = (Invoke-Pg $sql).Trim().Split("`n")[0]
  $p = $line.Split(",")
  return @{
    positions = [long]$p[0]
    outbox = [long]$p[1]
    processed = [long]$p[2]
    geofence_state = [long]$p[3]
    geofence_events = [long]$p[4]
    trips = [long]$p[5]
    alerts = [long]$p[6]
    audit = [long]$p[7]
    db_bytes = [long]$p[8]
    positions_bytes = [long]$p[9]
    outbox_bytes = [long]$p[10]
    processed_bytes = [long]$p[11]
    geofence_state_bytes = [long]$p[12]
  }
}

function Get-DockerStats {
  $raw = docker stats --no-stream --format "{{.Name}},{{.CPUPerc}},{{.MemUsage}}" 2>$null
  $map = @{}
  foreach ($line in ($raw -split "`r?`n")) {
    if (-not $line) { continue }
    $parts = $line.Split(",", 3)
    if ($parts.Length -lt 3) { continue }
    $cpu = [double]($parts[1] -replace '%','')
    $mem = ($parts[2] -split '/')[0].Trim()
    $map[$parts[0]] = @{ cpu = $cpu; mem = $mem }
  }
  return $map
}

function Mem-To-Bytes([string]$s) {
  if (-not $s) { return 0 }
  if ($s -match '([\d.]+)\s*([KMGiB]+)') {
    $n = [double]$Matches[1]
    switch ($Matches[2]) {
      "B" { return [long]$n }
      "KiB" { return [long]($n * 1024) }
      "MiB" { return [long]($n * 1024 * 1024) }
      "GiB" { return [long]($n * 1024 * 1024 * 1024) }
      "kB" { return [long]($n * 1000) }
      "MB" { return [long]($n * 1000 * 1000) }
      "GB" { return [long]($n * 1000 * 1000 * 1000) }
      default { return 0 }
    }
  }
  return 0
}

# Wait for steady ingest rate
Write-Host "Waiting for steady rate >= $steadyMinRate /s ..."
$prevOk = $null
$prevTs = $null
$steadyHits = 0
for ($i = 0; $i -lt 60; $i++) {
  $ingest = Get-Metrics "docker-ingest-http-1" "http://127.0.0.1:2113/metrics"
  $ok = Sum-Counter $ingest "ostoul_raw_webhook_processed_total" 'status="ok"'
  $now = Get-Date
  $rate = 0.0
  if ($null -ne $prevOk -and $null -ne $prevTs) {
    $dt = ($now - $prevTs).TotalSeconds
    if ($dt -gt 0) { $rate = ($ok - $prevOk) / $dt }
  }
  $msg = "precheck rate=$([math]::Round($rate,1))/s ok_total=$ok"
  Write-Host $msg
  Add-Content $log $msg
  if ($rate -ge $steadyMinRate) {
    $steadyHits++
    if ($steadyHits -ge 2) { break }
  } else {
    $steadyHits = 0
  }
  $prevOk = $ok
  $prevTs = $now
  Start-Sleep -Seconds 15
}
if ($steadyHits -lt 2) {
  Write-Host "WARNING: did not reach steady $steadyMinRate/s; continuing anyway"
  Add-Content $log "WARNING: steady gate missed"
}

$t0 = Get-Date
$prevOk = $null
$prevTs = $null
$end = $t0.AddSeconds($windowSec)
$sampleIdx = 0

while ((Get-Date) -lt $end -or $sampleIdx -eq 0) {
  $now = Get-Date
  $elapsed = [math]::Round(($now - $t0).TotalSeconds, 1)
  $ingest = Get-Metrics "docker-ingest-http-1" "http://127.0.0.1:2113/metrics"
  $ok = Sum-Counter $ingest "ostoul_raw_webhook_processed_total" 'status="ok"'
  $err = Sum-Counter $ingest "ostoul_raw_webhook_processed_total" 'status="error"'
  $dlq = Sum-Counter $ingest "ostoul_raw_webhook_dlq_total"
  $rate = 0.0
  if ($null -ne $prevOk -and $null -ne $prevTs) {
    $dt = ($now - $prevTs).TotalSeconds
    if ($dt -gt 0) { $rate = ($ok - $prevOk) / $dt }
  }
  $db = Get-DbSnapshot
  $st = Get-DockerStats
  $pgCpu = if ($st.ContainsKey($pg)) { $st[$pg].cpu } else { 0 }
  $pgMem = if ($st.ContainsKey($pg)) { $st[$pg].mem } else { "" }
  $kCpu = if ($st.ContainsKey("docker-kafka-1")) { $st["docker-kafka-1"].cpu } else { 0 }
  $kMem = if ($st.ContainsKey("docker-kafka-1")) { $st["docker-kafka-1"].mem } else { "" }
  $ihCpu = if ($st.ContainsKey("docker-ingest-http-1")) { $st["docker-ingest-http-1"].cpu } else { 0 }
  $ihMem = if ($st.ContainsKey("docker-ingest-http-1")) { $st["docker-ingest-http-1"].mem } else { "" }
  $wCpu = 0.0
  $wMem = 0L
  foreach ($n in @("docker-worker-1","docker-worker-2","docker-worker-3")) {
    if ($st.ContainsKey($n)) { $wCpu += $st[$n].cpu; $wMem += (Mem-To-Bytes $st[$n].mem) }
  }
  $simCpu = if ($st.ContainsKey("docker-simulate-1")) { $st["docker-simulate-1"].cpu } else { 0 }
  $simMem = if ($st.ContainsKey("docker-simulate-1")) { $st["docker-simulate-1"].mem } else { "" }

  $row = "$(Get-Date -Format o),$elapsed,$([math]::Round($rate,2)),$ok,$err,$dlq,$($db.positions),$($db.outbox),$($db.processed),$($db.geofence_state),$($db.geofence_events),$($db.trips),$($db.alerts),$($db.audit),$($db.db_bytes),$($db.positions_bytes),$($db.outbox_bytes),$($db.processed_bytes),$($db.geofence_state_bytes),$pgCpu,$pgMem,$kCpu,$kMem,$ihCpu,$ihMem,$([math]::Round($wCpu,2)),$wMem,$simCpu,$simMem"
  Add-Content $csv $row
  $line = "t+$elapsed s rate=$([math]::Round($rate,1))/s positions=$($db.positions) db=$([math]::Round($db.db_bytes/1MB,2))MB pos=$([math]::Round($db.positions_bytes/1MB,2))MB outbox=$([math]::Round($db.outbox_bytes/1MB,2))MB processed=$([math]::Round($db.processed_bytes/1MB,2))MB"
  Write-Host $line
  Add-Content $log $line

  $prevOk = $ok
  $prevTs = $now
  $sampleIdx++
  if ((Get-Date) -ge $end) { break }
  Start-Sleep -Seconds $sampleEvery
}

# Detailed end snapshot
$detailSql = @"
SELECT '=== END DETAIL ' || now()::text || ' ===';
SELECT relname AS table,
       pg_size_pretty(pg_total_relation_size(c.oid)) AS total,
       pg_total_relation_size(c.oid) AS bytes,
       (xpath('/row/c/text()', query_to_xml(format('select count(*) as c from %I.%I', n.nspname, c.relname), false, true, '')))[1]::text::bigint AS rows
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public'
  AND relname IN (
    'positions','event_outbox','processed_events','vehicle_current_state',
    'vehicle_geofence_state','geofence_events','trips','alerts',
    'traccar_webhook_audit','notifications','event_dlq','webhook_deliveries'
  )
ORDER BY pg_total_relation_size(c.oid) DESC;
SELECT hypertable_name,
       pg_size_pretty(hypertable_size(format('%I.%I', hypertable_schema, hypertable_name)::regclass)) AS hypertable,
       hypertable_size(format('%I.%I', hypertable_schema, hypertable_name)::regclass) AS bytes
FROM timescaledb_information.hypertables;
SELECT pg_size_pretty(pg_database_size(current_database())) AS db_size,
       pg_database_size(current_database()) AS db_bytes;
SELECT round(avg(octet_length(attributes::text))) AS avg_attr_bytes,
       round(avg(pg_column_size(p.*))) AS avg_row_bytes,
       count(*) AS n
FROM positions p
WHERE recorded_at > now() - interval '5 minutes';
SELECT topic, count(*) AS n,
       round(avg(octet_length(payload::text))) AS avg_payload_bytes,
       round(avg(pg_column_size(payload))) AS avg_payload_storage_bytes
FROM event_outbox
WHERE created_at > now() - interval '5 minutes'
GROUP BY 1
ORDER BY n DESC
LIMIT 10;
"@
docker exec -i $pg psql -U ostoul -d ostoul -c $detailSql | Tee-Object -FilePath (Join-Path $outDir "tso-baseline-tend.txt") | Out-Host

Add-Content $log "done $(Get-Date -Format o)"
Write-Host "Baseline sampling complete. CSV=$csv LOG=$log"
