# ADR-0010: Traccar custom command as OTA firmware channel

| Field | Value |
|-------|-------|
| **Status** | accepted |
| **Date** | 2026-08-01 |
| **Deciders** | Ostoul platform |

## Context

OTA campaign start/resume/retry already queue best-effort Traccar `custom` commands, but device rows never leave an honest ack lifecycle. Native per-protocol firmware OTA is uneven across Traccar device families and would delay I12 indefinitely.

Traccar’s `commandResult` events exist only for some protocols; many devices accept a command with HTTP 200 and never emit a result.

## Decision

**v1 firmware channel = Traccar `custom` command** with attributes:

```json
{ "action": "firmwareUpdate", "version": "<campaign.firmware>", "campaignId": "<id>" }
```

Device row state machine:

`pending` → `sent` (Traccar accepted the command and we persisted `command_id`) → `succeeded` | `failed`

Ack sources (any may finish a `sent` row):

1. Webhook / EventData `commandResult` (success or failure text)
2. Reported firmware hint on inbound position attributes (`version` / `firmware` / `fw`) matching the campaign version
3. Stale timeout poller marks `sent` rows `failed` when ack never arrives (`OSTOUL_OTA_ACK_TIMEOUT`, default 24h)

Pause stops further enqueue; cancel marks remaining non-terminal rows `cancelled` (in-flight flashes are not recalled).

## Consequences

### Positive

- Ships real progress without waiting for a native OTA protocol matrix
- Fits existing `internal/traccar` boundary and device mapping
- Honest OpenAPI: lifecycle is `implemented` with documented ack limits

### Negative / trade-offs

- Not all devices emit `commandResult`; some campaigns rely on firmware hints or timeout
- Custom payload format is Ostoul convention; device firmware must understand it
- Cannot recall a command already accepted by Traccar / the device

## Alternatives considered

- Wait for native Traccar firmware OTA API — too protocol-specific; blocks product
- Mark success on Traccar HTTP accept alone — lies about flash completion
- Build a separate OTA agent outside Traccar — out of scope for I12
