#!/usr/bin/env bash
# Load acceptance gate.
# Default: 500 devices @ 5s (~100 pos/s). For 1,500 @ 5s use:
#   OSTOUL_LOAD_TARGET_RATE=300 make load-acceptance
# Usage: make load-acceptance
set -euo pipefail

WINDOW_SEC="${OSTOUL_LOAD_WINDOW_SEC:-900}"
TARGET_RATE="${OSTOUL_LOAD_TARGET_RATE:-100}"
INGEST_METRICS="${OSTOUL_INGEST_HTTP_METRICS:-http://localhost:2113/metrics}"
OUTBOX_METRICS="${OSTOUL_INGEST_METRICS:-http://localhost:2114/metrics}"
WORKER_METRICS="${OSTOUL_WORKER_METRICS:-http://localhost:2115/metrics}"
COMPOSE_FILE="deploy/docker/docker-compose.yml"

fetch() { curl -fsS --max-time 10 "$1"; }

counter() {
  local text="$1" name="$2" label="${3:-}"
  echo "$text" | awk -v name="$name" -v label="$label" '
    $0 ~ /^#/ { next }
    index($0, name) == 0 { next }
    label != "" && index($0, label) == 0 { next }
    { sum += $NF }
    END { printf "%.0f", sum+0 }
  '
}

gauge_max() {
  local text="$1" name="$2"
  echo "$text" | awk -v name="$name" '
    $0 ~ /^#/ { next }
    index($0, name) == 0 { next }
    { if ($NF+0 > max) max=$NF+0 }
    END { printf "%.0f", max+0 }
  '
}

echo "load-acceptance: target_rate>=${TARGET_RATE}/s window=${WINDOW_SEC}s from ${INGEST_METRICS}"
t0=$(fetch "$INGEST_METRICS")
ok0=$(counter "$t0" "ostoul_raw_webhook_processed_total" 'status="ok"')
err0=$(counter "$t0" "ostoul_raw_webhook_processed_total" 'status="error"')
dlq0=$(counter "$t0" "ostoul_raw_webhook_dlq_total")
enq_err0=$(counter "$t0" "ostoul_raw_webhook_publish_errors_total")
enq_sum0=$(counter "$t0" "ostoul_traccar_webhook_enqueue_duration_ms_sum")
enq_cnt0=$(counter "$t0" "ostoul_traccar_webhook_enqueue_duration_ms_count")

if [[ "${OSTOUL_LOAD_KAFKA_PAUSE:-0}" == "1" ]]; then
  mid=$((WINDOW_SEC / 2))
  echo "sleeping ${mid}s then pausing kafka 30s"
  sleep "$mid"
  docker compose --env-file .env -f "$COMPOSE_FILE" pause kafka
  sleep 30
  docker compose --env-file .env -f "$COMPOSE_FILE" unpause kafka
  remain=$((WINDOW_SEC - mid - 30))
  if (( remain > 0 )); then sleep "$remain"; fi
else
  sleep "$WINDOW_SEC"
fi

t1=$(fetch "$INGEST_METRICS")
t_out=$(fetch "$OUTBOX_METRICS")
t_w=$(fetch "$WORKER_METRICS")

ok1=$(counter "$t1" "ostoul_raw_webhook_processed_total" 'status="ok"')
err1=$(counter "$t1" "ostoul_raw_webhook_processed_total" 'status="error"')
dlq1=$(counter "$t1" "ostoul_raw_webhook_dlq_total")
enq_err1=$(counter "$t1" "ostoul_raw_webhook_publish_errors_total")
enq_sum1=$(counter "$t1" "ostoul_traccar_webhook_enqueue_duration_ms_sum")
enq_cnt1=$(counter "$t1" "ostoul_traccar_webhook_enqueue_duration_ms_count")
lag=$(gauge_max "$t1" "ostoul_raw_webhook_consumer_lag")
outbox_pending=$(gauge_max "$t_out" "ostoul_ingest_outbox_pending")
worker_lag=$(gauge_max "$t_w" "ostoul_worker_consumer_lag")

ok_delta=$((ok1 - ok0))
err_delta=$((err1 - err0))
dlq_delta=$((dlq1 - dlq0))
enq_err_delta=$((enq_err1 - enq_err0))
rate=$(awk -v d="$ok_delta" -v w="$WINDOW_SEC" 'BEGIN{ printf "%.1f", d/((w>0)?w:1) }')
enq_cnt_delta=$((enq_cnt1 - enq_cnt0))
enq_avg_ms=0
if (( enq_cnt_delta > 0 )); then
  enq_avg_ms=$(awk -v s0="$enq_sum0" -v s1="$enq_sum1" -v c="$enq_cnt_delta" 'BEGIN{ printf "%.1f", (s1-s0)/c }')
fi

echo "processed_ok=${ok_delta} rate=${rate}/s enqueue_avg_ms=${enq_avg_ms} lag=${lag} outbox_pending=${outbox_pending} worker_lag=${worker_lag}"
echo "errors=${err_delta} dlq=${dlq_delta} enqueue_errors=${enq_err_delta}"

failed=0
awk -v r="$rate" -v t="$TARGET_RATE" 'BEGIN{ exit !(r+0 < t+0) }' && { echo "FAIL: rate ${rate} < ${TARGET_RATE}/s"; failed=1; }
(( err_delta > 0 || dlq_delta > 0 || enq_err_delta > 0 )) && { echo "FAIL: non-zero process/dlq/enqueue errors"; failed=1; }
(( lag > 500 )) && { echo "FAIL: raw lag ${lag} > 500"; failed=1; }
awk -v m="$enq_avg_ms" 'BEGIN{ exit !(m+0 > 200) }' && { echo "FAIL: enqueue avg ${enq_avg_ms}ms > 200ms"; failed=1; }
(( outbox_pending > 1000 )) && { echo "FAIL: outbox pending ${outbox_pending} > 1000"; failed=1; }
(( worker_lag > 5000 )) && { echo "FAIL: worker lag ${worker_lag} > 5000"; failed=1; }

delay_sum0=$(counter "$t0" "ostoul_position_pipeline_delay_ms_sum")
delay_cnt0=$(counter "$t0" "ostoul_position_pipeline_delay_ms_count")
delay_sum1=$(counter "$t1" "ostoul_position_pipeline_delay_ms_sum")
delay_cnt1=$(counter "$t1" "ostoul_position_pipeline_delay_ms_count")
delay_cnt_delta=$((delay_cnt1 - delay_cnt0))
if (( delay_cnt_delta > 0 )); then
  delay_avg_ms=$(awk -v s0="$delay_sum0" -v s1="$delay_sum1" -v c="$delay_cnt_delta" 'BEGIN{ printf "%.1f", (s1-s0)/c }')
  echo "pipeline_delay_avg_ms=${delay_avg_ms}"
  awk -v m="$delay_avg_ms" 'BEGIN{ exit !(m+0 > 5000) }' && { echo "FAIL: pipeline delay avg ${delay_avg_ms}ms > 5000ms"; failed=1; }
fi

# Path counters (§5.4) — require presence when any positions were processed.
recv1=$(counter "$t1" "ostoul_positions_received_total")
pers1=$(counter "$t1" "ostoul_positions_persisted_total")
hot1=$(counter "$t1" "ostoul_position_events_emitted_total" 'path="hot"')
echo "positions_received=${recv1} persisted=${pers1} events_hot=${hot1}"
if (( ok_delta > 0 )); then
  awk -v r="$recv1" 'BEGIN{ exit !(r+0 <= 0) }' && { echo "FAIL: ostoul_positions_received_total missing/zero after traffic"; failed=1; }
  awk -v p="$pers1" 'BEGIN{ exit !(p+0 <= 0) }' && { echo "FAIL: ostoul_positions_persisted_total missing/zero after traffic"; failed=1; }
  awk -v h="$hot1" 'BEGIN{ exit !(h+0 <= 0) }' && { echo "FAIL: ostoul_position_events_emitted_total{path=hot} missing/zero after traffic"; failed=1; }
fi

if (( failed )); then exit 1; fi
echo "PASS: load-acceptance gates met (target_rate>=${TARGET_RATE}/s)"
