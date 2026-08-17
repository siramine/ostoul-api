# Feature: Renter history & return report

| Field | Value |
|-------|-------|
| **Status** | in progress |
| **Owner** | platform |
| **Created** | 2026-08-16 |
| **Updated** | 2026-08-17 |
| **Parent plan** | [renter-history-implementation-plan.md](../renter-history-implementation-plan.md) |
| **Related** | [vehicle-rental.md](vehicle-rental.md) |

## Goal

After a rental ends, operators record return condition (mileage, fuel/battery text, damage status, photos) and a structured **renter review**. Ops can open **renter history** (averages, completed count, prior reviews) before the next agreement. Admins can hide flagged reviews.

## Product mapping

Ostoul is B2B fleet rental ops, not a P2P marketplace.

| Product term | Ostoul |
|--------------|--------|
| Booking | `rental_agreements` |
| Completed rental | status `returned` or `closed` |
| Renter | `rental_customers` (CRM; not a login principal) |
| Owner | Tenant operator with write + `rental` entitlement |
| Return report | `rental_returns` (extended) |
| Renter review | `rental_renter_reviews` |

UI copy: **Review renter**, not “rate guest”.

## Locked defaults

See parent plan D1–D13. Summary: extend `internal/rental`; one review per agreement; reviews only when `returned`/`closed`; photos via storage object keys (max 8); aggregates on `rental_customers`; hidden reviews excluded from averages and from non-admin reads; **tenant-scoped** (cross-tenant network score is post-MVP, plan §17).

## API (entitlement `rental`)

| Method | Path | Who |
|--------|------|-----|
| POST | `/agreements/{id}/return` | Write — `damageStatus`, `damageNotes`, existing odo/fuel/photos |
| GET | `/agreements/{id}/return` | Read |
| POST | `/agreements/{id}/return/photos` | Write — multipart `file`; returns `{key}` or updated return |
| GET | `/agreements/{id}/return/photos/{idx}` | Read — stream photo by index |
| POST | `/agreements/{id}/renter-review` | Write — once per completed agreement |
| GET | `/agreements/{id}/renter-review` | Read (hidden → 404 unless Admin) |
| GET | `/customers/{id}/history` | Read |
| GET | `/customers/{id}/reviews` | Read |
| POST | `/renter-reviews/{id}/flags` | Write |
| GET | `/renter-reviews/flags` | Admin |
| POST | `/renter-reviews/flags/{id}/resolve` | Admin |
| POST | `/renter-reviews/{id}/visibility` | Admin |

## Events

| Type | When |
|------|------|
| `rental.renter_reviewed` | review create |
| `rental.renter_review_flagged` | flag create |

## Out of scope (MVP)

Renter login / renter reviewing the fleet, auto-blacklist, review edits (except admin hide), separate media table. Cross-tenant reputation is **out of MVP**; the recommended follow-up is an opt-in network score (averages only) — see parent plan §17.
