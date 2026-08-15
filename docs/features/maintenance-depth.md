# Feature: Maintenance Depth

| Field | Value |
|-------|-------|
| **Status** | implemented |
| **Owner** | platform |
| **Created** | 2026-08-09 |
| **Updated** | 2026-08-09 |
| **Related ADRs** | ADR-0003, ADR-0004 |

## Goal / problem statement

Make maintenance commercially credible: recurring templates, vendors, parts/labour lines, approvals, invoice attachments, custom compliance doc types with verification, and configurable reminder windows — without Kafka or auto-odometer from positions.

## Scope

### In scope

- Recurring service templates (interval days / km / engine hours; materialize work orders)
- Hour schedules binding vehicles to hour-interval templates (auto WO from `construction.hours_updated`, O13 CX3)
- Vendors / workshops CRUD
- Work order parts/labour line items + cost rollup
- Approval states (`draft` → `pending_approval` → `approved` / `rejected` → existing WO status)
- Invoice / attachment metadata (storage key via existing file pattern)
- Custom compliance document types + verification status
- Reminder settings (days-before windows) + API-process ticker (SMTP), same pattern as scheduled reports
- Entitlement `maintenance_depth` (Professional+)
- Extend existing `work_orders` / compliance — no event bus

### Out of scope

- Auto-update odometer from live positions
- Kafka notification workers
- Full CMMS / parts inventory warehouse
- DVIR redesign (already shipped)

## Dependencies

- Domains: catalog work orders / compliance, notifications SMTP, platform/storage
- Feature docs: dvir-checklists, scheduled-executive-reports, fleet-vehicle-crud

## API changes

- `/api/v1/maintenance/vendors`
- `/api/v1/maintenance/templates` (+ `POST .../{id}/materialize`)
- `/api/v1/maintenance/work-orders/{id}/lines`
- `/api/v1/maintenance/work-orders/{id}/approve|reject|submit-approval`
- `/api/v1/maintenance/work-orders/{id}/attachments`
- `/api/v1/maintenance/doc-types`
- `/api/v1/maintenance/reminder-settings`
- Existing `/work-orders` remains; depth fields optional when entitlement on

## Database changes

- `maintenance_vendors`, `maintenance_templates`, `work_order_lines`, `work_order_attachments`
- `compliance_doc_types`; `compliance_docs` verification columns
- `work_orders` vendor_id / approval_status / template_id
- `maintenance_reminder_settings`
- Migration `000051_maintenance_depth.sql`

## Event changes

- None

## UI changes

- ostoul-web Fleet → deepen Maintenance (vendors, templates, lines, approvals) + doc types / reminder settings FormSpecs

## Edge cases

- Cross-tenant → 404
- Reject without entitlement on depth endpoints
- Reminder ticker skips tenants without SMTP / entitlement
- Do not rewrite vehicle odometer from GPS

## Rollout plan

- Entitlement `maintenance_depth`; goose migration; start reminder ticker in API process

## Open questions

- None for MVP
