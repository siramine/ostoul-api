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

- Multipart POD on stop; storage via `storage.Store`
- Delivery kind requires POD to complete
- Auto-complete job when all required stops done

## API / DB / Events

- `POST /jobs/{id}/stops/{stopId}/pod`, POD download
- Table `job_pods`
- Event `pod.submitted`
