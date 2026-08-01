# Feature: Ops Exception Board

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | product |
| **Created** | 2026-08-01 |
| **Updated** | 2026-08-01 |

## Goal / problem statement

Dispatchers need one actionable queue of today’s problems (late stops, offline on job, compliance, blocking WO/DVIR, critical alerts).

## Scope

- `GET /ops/exceptions?date=`
- Web Exceptions view with deep links; late-stop nav badge on Jobs
- Job-linked `driver_messages` (job_id, direction, read_at)
- Operations → Inbox lists messages; `POST /driver-messages/{id}/read`

## Out of scope

- SMS provider (channel=sms → sent|failed when Twilio configured; see I11)
