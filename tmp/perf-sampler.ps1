$ErrorActionPreference = "Continue"
$out = "tmp\perf-sample.log"
$csv = "tmp\perf-sample.csv"
"ts,ok_rate,ok_total,err_total,dlq_total,pub_err,lag_max,inflight_max,enq_avg_ms,delay_avg_ms,proc_avg_ms,outbox_pending,worker_lag_max,ingest_pub_total,pg_cpu,kafka_cpu,ingest_http_cpu,worker_cpu_sum" | Set-Content $csv
"# perf sampler started $(Get-Date -Format o)" | Set-Content $out

function Get-Metrics([string]$container, [string]$url) {
  try {
    $raw = docker exec $container wget -qO- $url 2>$null
    if ($null -eq $raw) { return "" }
    if ($raw -is [array]) { return ($raw -join "`n") }
    return [string]$raw
  } catch {
    return ""
  }
}

function Get-Lines([string]$text) {
  if (-not $text) { return @() }
  return ($text -split "`r?`n")
}

function Sum-Counter([string]$text, [string]$name, [string]$labelMatch = "") {
  $sum = 0.0
  foreach ($line in (Get-Lines $text)) {
    if ($line -match '^\s*#') { continue }
    if ($line -notmatch ("^" + [regex]::Escape($name) + '(\{| )')) { continue }
    if ($labelMatch -and ($line -notmatch $labelMatch)) { continue }
    if ($line -match '([0-9]+(?:\.[0-9]+)?)\s*$') { $sum += [double]$Matches[1] }
  }
  return $sum
}

function Max-Gauge([string]$text, [string]$name) {
  $max = 0.0
  foreach ($line in (Get-Lines $text)) {
    if ($line -match '^\s*#') { continue }
    if ($line -notmatch ("^" + [regex]::Escape($name) + '(\{| )')) { continue }
    if ($line -match '([0-9]+(?:\.[0-9]+)?)\s*$') {
      $v = [double]$Matches[1]
      if ($v -gt $max) { $max = $v }
    }
  }
  return $max
}

$prevOk = $null
$prevErr = $null
$prevDlq = $null
$prevPubErr = $null
$prevEnqSum = $null
$prevEnqCnt = $null
$prevDelaySum = $null
$prevDelayCnt = $null
$prevProcSum = $null
$prevProcCnt = $null
$prevTs = $null
$samples = 0
$maxSamples = 20  # ~15 min at 45s

while ($samples -lt $maxSamples) {
  $now = Get-Date
  $ts = $now.ToString("HH:mm:ss")
  $ingest = Get-Metrics "docker-ingest-http-1" "http://127.0.0.1:2113/metrics"
  $outbox = Get-Metrics "docker-ingest-1" "http://127.0.0.1:2114/metrics"
  # aggregate workers 1-3
  $w1 = Get-Metrics "docker-worker-1" "http://127.0.0.1:2115/metrics"
  $w2 = Get-Metrics "docker-worker-2" "http://127.0.0.1:2115/metrics"
  $w3 = Get-Metrics "docker-worker-3" "http://127.0.0.1:2115/metrics"
  $workers = ($w1 + "`n" + $w2 + "`n" + $w3)

  $ok = Sum-Counter $ingest "ostoul_raw_webhook_processed_total" 'status="ok"'
  $err = Sum-Counter $ingest "ostoul_raw_webhook_processed_total" 'status="error"'
  $dlq = Sum-Counter $ingest "ostoul_raw_webhook_dlq_total"
  $pubErr = Sum-Counter $ingest "ostoul_raw_webhook_publish_errors_total"
  $lag = Max-Gauge $ingest "ostoul_raw_webhook_consumer_lag"
  $inflight = Max-Gauge $ingest "ostoul_raw_webhook_inflight"
  $enqSum = Sum-Counter $ingest "ostoul_traccar_webhook_enqueue_duration_ms_sum"
  $enqCnt = Sum-Counter $ingest "ostoul_traccar_webhook_enqueue_duration_ms_count"
  $delaySum = Sum-Counter $ingest "ostoul_position_pipeline_delay_ms_sum"
  $delayCnt = Sum-Counter $ingest "ostoul_position_pipeline_delay_ms_count"
  $procSum = Sum-Counter $ingest "ostoul_raw_webhook_process_duration_ms_sum"
  $procCnt = Sum-Counter $ingest "ostoul_raw_webhook_process_duration_ms_count"
  $outboxPending = Max-Gauge $outbox "ostoul_ingest_outbox_pending"
  $workerLag = Max-Gauge $workers "ostoul_worker_consumer_lag"
  $ingestPub = Sum-Counter $outbox "ostoul_ingest_published_total"

  # stage avgs from cumulative - report absolute avg for now on first, then interval
  $okRate = "n/a"
  $enqAvg = "n/a"
  $delayAvg = "n/a"
  $procAvg = "n/a"
  if ($null -ne $prevOk -and $null -ne $prevTs) {
    $dt = ($now - $prevTs).TotalSeconds
    if ($dt -gt 0) {
      $okRate = [math]::Round(($ok - $prevOk) / $dt, 1)
      $enqD = $enqCnt - $prevEnqCnt
      if ($enqD -gt 0) { $enqAvg = [math]::Round(($enqSum - $prevEnqSum) / $enqD, 1) }
      $delayD = $delayCnt - $prevDelayCnt
      if ($delayD -gt 0) { $delayAvg = [math]::Round(($delaySum - $prevDelaySum) / $delayD, 1) }
      $procD = $procCnt - $prevProcCnt
      if ($procD -gt 0) { $procAvg = [math]::Round(($procSum - $prevProcSum) / $procD, 1) }
    }
  }

  $stats = docker stats --no-stream --format "{{.Name}}={{.CPUPerc}}" 2>$null
  $pgCpu = "0"; $kafkaCpu = "0"; $ihCpu = "0"; $wCpu = 0.0
  foreach ($s in ($stats -split "`n")) {
    if ($s -match 'docker-postgres-1=([0-9.]+)%') { $pgCpu = $Matches[1] }
    if ($s -match 'docker-kafka-1=([0-9.]+)%') { $kafkaCpu = $Matches[1] }
    if ($s -match 'docker-ingest-http-1=([0-9.]+)%') { $ihCpu = $Matches[1] }
    if ($s -match 'docker-worker-\d+=([0-9.]+)%') { $wCpu += [double]$Matches[1] }
  }

  $line = "[$ts] rate=$okRate/s ok=$ok err=$err dlq=$dlq pubErr=$pubErr lag=$lag inflight=$inflight enqAvgMs=$enqAvg delayAvgMs=$delayAvg procAvgMs=$procAvg outbox=$outboxPending workerLag=$workerLag ingestPub=$ingestPub | cpu pg=$pgCpu% kafka=$kafkaCpu% ingest-http=$ihCpu% workers=$([math]::Round($wCpu,1))%"
  Add-Content $out $line
  Write-Host $line
  "$ts,$okRate,$ok,$err,$dlq,$pubErr,$lag,$inflight,$enqAvg,$delayAvg,$procAvg,$outboxPending,$workerLag,$ingestPub,$pgCpu,$kafkaCpu,$ihCpu,$([math]::Round($wCpu,1))" | Add-Content $csv

  # detailed snapshot every 4 samples
  if (($samples % 4) -eq 0) {
    $detail = @()
    $detail += "--- DETAIL $ts ---"
    $queued = Sum-Counter $ingest "ostoul_traccar_webhook_total" 'status="queued"'
    $detail += "webhook_queued_total=$queued"
    foreach ($stage in @('insert_position','apply_state','insert_outbox','sql_total','commit','tx_total')) {
      $ss = Sum-Counter $ingest "ostoul_ingest_stage_duration_ms_sum" "stage=`"$stage`""
      $sc = Sum-Counter $ingest "ostoul_ingest_stage_duration_ms_count" "stage=`"$stage`""
      if ($sc -gt 0) { $detail += "stage_$stage avgMs=$([math]::Round($ss/$sc,1)) n=$sc" }
    }
    $detail += "outbox_claim_err=$(Sum-Counter $outbox 'ostoul_ingest_claim_errors_total') publish_err=$(Sum-Counter $outbox 'ostoul_ingest_publish_errors_total')"
    $detail += "worker_success=$(Sum-Counter $workers 'ostoul_worker_handle_success_total') worker_err=$(Sum-Counter $workers 'ostoul_worker_handle_errors_total') worker_dlq=$(Sum-Counter $workers 'ostoul_worker_dlq_total') worker_retry=$(Sum-Counter $workers 'ostoul_worker_retry_total')"
    $dtext = $detail -join "`n"
    Add-Content $out $dtext
    Write-Host $dtext
  }

  $prevOk = $ok; $prevErr = $err; $prevDlq = $dlq; $prevPubErr = $pubErr
  $prevEnqSum = $enqSum; $prevEnqCnt = $enqCnt
  $prevDelaySum = $delaySum; $prevDelayCnt = $delayCnt
  $prevProcSum = $procSum; $prevProcCnt = $procCnt
  $prevTs = $now
  $samples++
  if ($samples -lt $maxSamples) { Start-Sleep -Seconds 45 }
}

Add-Content $out "# sampler done $(Get-Date -Format o)"
Write-Host "SAMPLER_DONE samples=$samples"
