# Feature: OpenTelemetry traces (IPC W11)

| Field | Value |
|-------|-------|
| **Status** | tested |
| **Owner** | platform |
| **Created** | 2026-08-13 |
| **Updated** | 2026-08-13 |
| **Wave** | IPC W11 |
| **Related** | [incomplete-present-closure-plan](../incomplete-present-closure-plan.md) (P11, D11) · [architecture](../architecture.md) · [deploy.md](../deploy.md) §13.2 · existing `internal/platform/observ` metrics |

## Goal / problem statement

Ostoul ships Prometheus metrics, private `/metrics`, `/ready`, and opaque `X-Trace-Id` request ids, but **no distributed traces**. Operators and engineers cannot follow one login (or webhook) across API → Postgres → Kafka → worker. W11 adds optional OpenTelemetry export so a collector can show that path when configured — with **zero behavior change** when unset.

## Locked decisions (D11 + MVP locks)

| # | Decision |
|---|----------|
| **D11** | OpenTelemetry **OTLP** exporter; **off unless `OSTOUL_OTEL_ENDPOINT` is set**. |
| Exporter protocol | **OTLP/HTTP** (`otlptracehttp`). gRPC deferred. |
| Endpoint env | `OSTOUL_OTEL_ENDPOINT` = collector URL (e.g. `http://localhost:4318`) or `host:port`. Empty/unset → SDK not started. |
| Service names | `ostoul-api`, `ostoul-worker`, `ostoul-ingest-http`. |
| Propagation | **W3C `traceparent` / `tracestate`**. Keep **`X-Trace-Id`**; when OTel is on, correlate to OTel trace id hex. |
| HTTP | **`otelhttp`** via `observ.HTTPHandler` wrapping existing `HTTPMiddleware` on **api** and **ingest-http**. |
| DB | Minimal **pgx `QueryTracer`** on shared pool when tracing enabled (truncated SQL attribute; no otelpgx / Go 1.25 bump). |
| Kafka | Selective publish/consume spans in `internal/eventbus/kafka`; W3C inject/extract on message headers. |
| Sampling | **parent-based + AlwaysOn** when endpoint set. |
| Compose | Optional **`--profile otel`** (Jaeger all-in-one OTLP :4318 + UI :16686). Not in default compose. |
| Processes | **api**, **worker**, **ingest-http** only. |
| Bad endpoint | **Fail-open**: validate + log; continue without traces. |

### Explicitly out of scope

- Sentry DSN wiring; Jaeger required in default compose; Redis; new microservice; blanket auto-instrument; web RUM; `cmd/ingest`; reopen W1–W10 / W12

## Implementation map

| Piece | Location |
|-------|----------|
| Init / shutdown | `internal/platform/observ/otel.go` |
| Config | `OSTOUL_OTEL_ENDPOINT` → `config.OTelEndpoint` |
| HTTP | `observ.HTTPHandler` in `cmd/api`, `cmd/ingest-http` |
| DB | `internal/platform/db` query tracer when enabled |
| Kafka | `internal/eventbus/kafka` publish + handler loops |
| Compose | `deploy/docker/docker-compose.yml` profile `otel` |
| Docs | `.env.example`, `.env.production.example`, `deploy.md` §13.2 |

## Exit criteria

- [x] One login → DB query (or equivalent) span visible in collector when `OSTOUL_OTEL_ENDPOINT` configured
- [x] Unset endpoint → no export, no functional change
- [x] Feature doc status ≥ `implemented` / `tested`
- [x] Closure plan W11 = done; program DoD OTel checkbox checked
- [x] Go-live / assessment incomplete-present rows for traces closed

## How to demo

```bash
cd deploy/docker && docker compose --profile otel up -d
# Host API: OSTOUL_OTEL_ENDPOINT=http://localhost:4318
# Compose API: OSTOUL_OTEL_ENDPOINT=http://jaeger:4318
# POST /auth/login → Jaeger UI http://localhost:16686 → search service ostoul-api
```

## Open questions

Resolved 2026-08-13: (1) OTLP/HTTP (2) AlwaysOn (3) fail-open (4) api / worker / ingest-http only.
