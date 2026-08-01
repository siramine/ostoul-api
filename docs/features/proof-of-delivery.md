# Feature: Proof of Delivery

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |

## Goal / problem statement

Delivery stops need auditable evidence (signature/photo/notes/geo) before they can close.

## Scope

- Multipart POD on stop (photo + signature + optional lat/lng); storage via `storage.Store`
- Delivery kind requires POD to complete
- HTTP `Idempotency-Key` on submit; unique `(tenant_id, stop_id)` prevents double POD
- Auto-complete job when all required stops done
- Web: signature pad + authenticated gallery downloads on job detail

## API / DB / Events

- `POST /jobs/{id}/stops/{stopId}/pod`, `GET /jobs/pods/{podId}/{kind}`
- Table `job_pods`
- Event `pod.submitted`
