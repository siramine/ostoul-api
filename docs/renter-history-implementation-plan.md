# Renter History & Return Report — Implementation Plan

**Status:** in progress (MVP implemented)  
**Created:** 2026-08-16  
**Updated:** 2026-08-17 (cross-tenant network score follow-up)  
**Parent vertical:** [features/vehicle-rental.md](features/vehicle-rental.md) (O12 R1–R5 shipped)  
**Related:** [o12-verticals-implementation-plan.md](o12-verticals-implementation-plan.md), [api/implemented.md](api/implemented.md), [events.md](events.md)

---

## 0. Product mapping (Ostoul is not a P2P marketplace)

Ostoul’s rental vertical is **B2B fleet rental ops**. Requirements that sound marketplace-native map as follows:

| Requirement term | Ostoul equivalent | Notes |
|------------------|-------------------|--------|
| Booking | `rental_agreements` | Status machine: `draft` → `reserved` → `active` → `returned` → `closed` |
| Completed rental | Agreement in `returned` or `closed` | Prefer allowing review submit once status is **`returned` or `closed`** (not while `active`) |
| Renter | `rental_customers` | CRM record; **not** a JWT login principal |
| Owner | Tenant org operator (Admin / Dispatcher / Manager with `rental` entitlement) | There is no per-vehicle “owner” user role; ownership = tenant isolation |
| Vehicle | `vehicles` via `rental_agreements.vehicle_id` | |
| Return report | Extend existing `rental_returns` (+ damage linkage) | Already 1:1 per agreement (`UNIQUE (tenant_id, agreement_id)`) |
| Renter review | **New** `rental_renter_reviews` | No review/rating schema exists today |

**Do not** invent a parallel `bookings` domain or a consumer “renter portal” in MVP. Stay inside `internal/rental` + `/api/v1/rental/…` + ostoul-web Rental nav.

---

## 1. Goal / problem statement

After a rental ends, operators need a durable **return condition record** (mileage, energy level, damage, photos) and a structured **renter review** (punctuality, cleanliness, communication, vehicle respect + comment). Ops must see **renter history** (averages, completed count, prior reviews) before accepting a new agreement, and admins need a light **moderation** path when a review is disputed.

### In scope (MVP)

- Enrich return condition capture (damage status, energy/fuel-or-battery, multi-photo upload UX)
- One renter review per completed agreement (four 1–5 categories + comment)
- Link review/report to agreement, customer, vehicle, and submitting operator (`created_by`)
- Customer history API + UI (aggregates + prior reviews)
- Once-per-agreement enforcement; write gated like other rental mutations
- Flag / hide review for admin moderation (tenant Admin role)

### Out of scope (MVP)

- Peer marketplace / renter login / renter reviewing the fleet
- Cross-tenant public reputation scores (see §17 — not a flag flip; identity + consent required)
- Stripe / billing impact from ratings
- Automatic blacklist from low scores
- Editing reviews after submit (immutable except admin hide/unhide)
- Separate media library table (keep storage object keys pattern)
- Soft-delete / GDPR retention polish for review PII (align later with O11 rental PII work)

### Optional later (post-MVP)

- Combined “close-out wizard” (return + review + damage in one multi-step UI)
- Renter self-service dispute portal
- Score-based risk badges / auto-suggest blacklist
- Checkout multi-photo parity polish
- PDF/CSV export of renter dossier
- Platform-wide (super-admin) moderation across tenants
- **Cross-tenant network score** (opt-in hashed matching + shared averages only) — §17
- Full shared renter dossier (comments/photos/reviewer identity across tenants) — §17.4, later than network score

---

## 2. Current foundation (inspected)

### 2.1 Database

| Table | Role today | Gap vs feature |
|-------|------------|----------------|
| `rental_customers` | Renter CRM + `blacklisted` | No rating aggregates |
| `rental_agreements` | Booking lifecycle | No “completed” status name; use `returned`/`closed` |
| `rental_returns` | odo, fuel, `photo_keys` JSONB, notes, `created_by`; **one per agreement** | No `damage_status`; UI never sends photos; no battery field |
| `rental_damage_reports` | Cost lines + photos; **many per agreement** | Separate from review; keep for chargeable damage |
| `rental_checkouts` | Symmetric handoff record | Out of MVP except shared upload helper |

Migrations: `000058_rental_registry.sql`, `000059_rental_checkout_return_damage.sql`. Next free numbers after tip (currently through `000097_*` in tree) — use **`000098+`** when implementing.

### 2.2 Backend

- Domain: `internal/rental/rental.go` (`Return`, `ReturnInput`, `Service`)
- Store: `internal/rental/postgres/repo.go` (`ReturnAgreement` already rejects second return)
- HTTP: `internal/transport/http/v1/rental.go` + routes in `handler.go`
- Auth: JWT + `withWrite` / `withAuth` + `requireRental()` entitlement
- Storage: `internal/platform/storage` (S3 or local); keys via `storage.ObjectKey(...)`
- Rental accepts **pre-uploaded** `photoKeys` strings; no dedicated rental multipart upload route yet
- Events: `rental.returned`, `rental.damage_reported` already exist

### 2.3 Frontend (ostoul-web)

- Vite + React SPA; rental lists via `ListView` + `catalogActions.manageRentalAgreement`
- Return form (`editFormSpecs.rentalReturn`) = odo / fuel / notes only — **no images**
- `FormValues` supports a **single** `File` per field today (`string | File | null`) — multi-photo needs sequential upload or a small FormModal extension
- Patterns to copy: Job POD FormData (`submitJobPod`), `uploadEntityPhoto`, Waste completion / proof-pack report views
- Nav entitlement: `'rental'` in `navEntitlements.ts`
- No customer history deep link (`/rentalCustomers/:id` does not exist)

### 2.4 Admin / moderation today

- Admin = `PermAdmin` (`withAdmin`), not a separate product surface for content
- Closest rental risk control: `rental_customers.blacklisted`
- Support tickets (`support_tickets`) are ops tickets, not content moderation — **do not overload**; add a small rental-review flag model instead

---

## 3. Locked defaults (override only via explicit decision)

| # | Topic | Default |
|---|--------|---------|
| D1 | Domain package | Extend `internal/rental` — no new top-level package |
| D2 | “Completed” gate | Review create allowed when agreement `status ∈ {returned, closed}` |
| D3 | Once-per-booking | `UNIQUE (tenant_id, agreement_id)` on reviews (mirror returns) |
| D4 | Return vs review | **Separate resources**: enhance return for condition; new review for ratings. UI may offer both actions after return |
| D5 | Damage status on return | Enum: `none` \| `minor` \| `major` (+ free-text `damage_notes`). Chargeable detail stays on `rental_damage_reports` |
| D6 | Energy level | Keep `fuel_level` TEXT; document it as fuel **or** battery %/level string (e.g. `75%`, `3/8`, `full`). Optional later: typed `energy_kind` |
| D7 | Photos | Multipart upload → storage key → append to `photo_keys` (max **8** photos, jpeg/png/webp, ≤5MB each unless `MaxImageBytes` overrides) |
| D8 | Aggregates | Denormalized columns on `rental_customers` updated in same DB transaction as review insert |
| D9 | Visibility | Reviews visible to all tenant members with `rental` + read; hidden reviews visible only to Admin |
| D10 | Events | Add `rental.renter_reviewed` and `rental.renter_review_flagged` (constants only when producer ships) |
| D11 | ID prefixes | Reviews `rrv_…`; flags `rrf_…` |
| D12 | Entitlement | Existing `rental` (Professional+) — no new entitlement |
| D13 | Tenant isolation | Reviews, flags, photos, and customer aggregates stay **tenant-scoped**. Cross-tenant reads are out of MVP. Any later network score is opt-in, aggregate-only, and must not leak comments, photos, or reviewing-agency identity (§17) |

---

## 4. Database / schema changes

### 4.1 Alter `rental_returns` (MVP)

```text
ALTER rental_returns ADD:
  damage_status   TEXT NOT NULL DEFAULT 'none'
                  CHECK (damage_status IN ('none','minor','major'))
  damage_notes    TEXT NOT NULL DEFAULT ''
```

Existing columns already cover: `odo_km`, `fuel_level`, `photo_keys`, `notes`, `created_by`, `agreement_id`, `tenant_id`.

Optional PATCH endpoint for attaching photos **after** return (if upload happens after POST return) — see §5.

### 4.2 New `rental_renter_reviews` (MVP)

```text
rental_renter_reviews (
  id                    TEXT PK,                    -- rrv_…
  tenant_id             TEXT NOT NULL → tenants
  agreement_id          TEXT NOT NULL → rental_agreements
  customer_id           TEXT NOT NULL → rental_customers
  vehicle_id            TEXT NOT NULL DEFAULT ''    -- denormalized from agreement at write time
  punctuality           SMALLINT NOT NULL CHECK (1..5)
  cleanliness           SMALLINT NOT NULL CHECK (1..5)
  communication         SMALLINT NOT NULL CHECK (1..5)
  vehicle_respect       SMALLINT NOT NULL CHECK (1..5)
  comment               TEXT NOT NULL DEFAULT ''
  overall_score         NUMERIC(3,2) NOT NULL       -- avg of four categories, stored
  created_by            TEXT NOT NULL DEFAULT ''    -- operator user id
  visibility            TEXT NOT NULL DEFAULT 'visible'
                        CHECK (visibility IN ('visible','hidden'))
  created_at            TIMESTAMPTZ NOT NULL DEFAULT now()
  UNIQUE (tenant_id, agreement_id)
)
INDEX (tenant_id, customer_id, created_at DESC)
INDEX (tenant_id, visibility, created_at DESC)  -- admin moderation queue
```

Denormalize `customer_id` / `vehicle_id` at insert from the agreement (immutable snapshot). Do **not** store a separate “owner_id” column beyond `created_by` + `tenant_id` (D1/D3 mapping).

### 4.3 Alter `rental_customers` aggregates (MVP)

```text
ALTER rental_customers ADD:
  review_count              INT NOT NULL DEFAULT 0
  completed_agreement_count INT NOT NULL DEFAULT 0   -- count of returned|closed
  avg_punctuality           NUMERIC(3,2)
  avg_cleanliness           NUMERIC(3,2)
  avg_communication         NUMERIC(3,2)
  avg_vehicle_respect       NUMERIC(3,2)
  avg_overall               NUMERIC(3,2)
  rating_updated_at         TIMESTAMPTZ
```

Update rules:

- On review insert (visibility=`visible`): increment `review_count`, recompute category + overall averages from **visible** reviews only.
- On admin hide/unhide: recompute averages and adjust `review_count`.
- `completed_agreement_count`: maintain on agreement transition to `returned` or `closed` (idempotent: only bump once when first entering a completed state; do not double-count `returned`→`closed`). Prefer: increment when entering `returned` **or** when jumping `active`→`closed`; do not increment again on `returned`→`closed`.

### 4.4 New `rental_renter_review_flags` (MVP moderation)

```text
rental_renter_review_flags (
  id              TEXT PK,                 -- rrf_…
  tenant_id       TEXT NOT NULL
  review_id       TEXT NOT NULL → rental_renter_reviews ON DELETE CASCADE
  reason          TEXT NOT NULL            -- short code or free text (max length validated)
  notes           TEXT NOT NULL DEFAULT ''
  status          TEXT NOT NULL DEFAULT 'open'
                  CHECK (status IN ('open','resolved','dismissed'))
  created_by      TEXT NOT NULL DEFAULT ''
  resolved_by     TEXT NOT NULL DEFAULT ''
  resolved_at     TIMESTAMPTZ
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
)
INDEX (tenant_id, status, created_at DESC)
```

MVP: any write-capable rental operator can **flag**; only Admin can **resolve** and **hide/unhide** the review.

### 4.5 Migrations (required)

| Migration (suggested) | Contents |
|-----------------------|----------|
| `000098_rental_return_damage_status.sql` | `damage_status`, `damage_notes` on `rental_returns` |
| `000099_rental_renter_reviews.sql` | `rental_renter_reviews` + customer aggregate columns |
| `000100_rental_renter_review_flags.sql` | flags table |

Adjust numbers to the next free sequence at implement time. Each file: goose `Up`/`Down`, indexes, CHECKs.

---

## 5. Backend / API changes

Base: `/api/v1/rental` — entitlement `rental`; Viewer read; Admin/Dispatcher/Manager write (existing RBAC).

### 5.1 Photo upload (new)

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/agreements/{id}/return/photos` | Multipart field `file`; stores object; appends key to return `photo_keys` **or** returns `{ key }` for client to include in return body |

**Recommended approach (match Job POD / waste evidence):**

1. If return **does not exist yet**: `POST …/return/photos` uploads to storage under `ObjectKey(tenant, "rental_return", agreementID, "photo", filename)` and returns `{ "key": "…" }`. Client collects keys and passes `photoKeys` on `POST …/return`.
2. If return **already exists**: same endpoint appends to `photo_keys` (enforce max 8) and returns updated return.

Also accept keys on existing `POST /agreements/{id}/return` (`ReturnInput.PhotoKeys`) — already in domain; wire UI.

Validate: content-type jpeg/png/webp; size; tenant match; agreement exists; for append path, agreement must be `returned`/`closed` or about to return.

Reuse helpers from `internal/transport/http/v1/uploads.go` (`parseUpload`, `allowedImageTypes`).

### 5.2 Return enhancements

| Method | Path | Change |
|--------|------|--------|
| POST | `/agreements/{id}/return` | Accept `damageStatus`, `damageNotes`; keep odo/fuel/photoKeys/notes |
| GET | `/agreements/{id}/return` | Return new fields |
| PATCH | `/agreements/{id}/return` (optional MVP+) | Allow adding photos / damage notes only — **not** required if upload-append covers photos |

Keep one-return-per-agreement behavior.

### 5.3 Reviews

| Method | Path | Purpose |
|--------|------|---------|
| POST | `/agreements/{id}/renter-review` | Create review (once) |
| GET | `/agreements/{id}/renter-review` | Get review for agreement (404 if none) |
| GET | `/customers/{id}/history` | Aggregates + recent agreements + reviews |
| GET | `/customers/{id}/reviews` | Paginated reviews for customer |
| POST | `/renter-reviews/{id}/flags` | Flag review |
| GET | `/renter-reviews/flags` | Admin list open flags (`?status=`) |
| POST | `/renter-reviews/flags/{id}/resolve` | Admin resolve/dismiss |
| POST | `/renter-reviews/{id}/visibility` | Admin body `{ "visibility": "hidden"\|"visible" }` |

**Create body example:**

```json
{
  "punctuality": 5,
  "cleanliness": 4,
  "communication": 5,
  "vehicleRespect": 3,
  "comment": "Returned late; cabin tidy."
}
```

**History response shape (illustrative):**

```json
{
  "customer": { "id": "rcu_…", "name": "…", "blacklisted": false },
  "stats": {
    "reviewCount": 12,
    "completedAgreementCount": 15,
    "avgPunctuality": 4.2,
    "avgCleanliness": 4.5,
    "avgCommunication": 4.1,
    "avgVehicleRespect": 3.9,
    "avgOverall": 4.18
  },
  "recentAgreements": [ /* id, status, vehicleId, startAt, endAt, hasReturn, hasReview */ ],
  "recentReviews": [ /* review cards; omit hidden unless admin */ ]
}
```

### 5.4 Domain / store touchpoints

Extend `internal/rental/rental.go`:

- `Return` / `ReturnInput` fields
- `RenterReview`, `CreateRenterReviewInput`, `CustomerHistory`, `ReviewFlag`, …
- `Service` methods: `CreateRenterReview`, `GetRenterReview`, `GetCustomerHistory`, `ListCustomerReviews`, `FlagRenterReview`, `ListReviewFlags`, `ResolveReviewFlag`, `SetReviewVisibility`, `AddReturnPhoto` (or HTTP-only storage + repo append)

Postgres: `internal/rental/postgres/repo.go` (+ small `reviews.go` if file size warrants).

HTTP: `internal/transport/http/v1/rental.go`, route registration in `handler.go`, audit actions e.g. `rental.renter_review.create`, `rental.renter_review.hide`.

Docs: `docs/openapi.yaml`, `docs/api/implemented.md`, short feature doc `docs/features/renter-history.md` (or section appended to `vehicle-rental.md`).

Events: `docs/events.md` + producer on create/flag.

### 5.5 Validation rules (summary)

| Rule | Error |
|------|--------|
| Ratings not in 1–5 | 400 validation |
| Comment length (e.g. max 2000) | 400 |
| Agreement not `returned`/`closed` | 409 conflict |
| Review already exists | 409 conflict |
| Agreement customer/vehicle mismatch | 400 / 404 |
| Viewer POST | 403 |
| Missing `rental` entitlement | 403 |
| Flag reason empty | 400 |
| Non-admin hide/resolve | 403 |
| Photo over limit / bad type | 400 |

---

## 6. Permissions and validation

| Action | Who |
|--------|-----|
| Submit return / upload return photos | Write + rental entitlement; agreement in tenant |
| Submit renter review | Same; agreement completed; once |
| Read history / reviews | Read + rental; hidden reviews filtered unless Admin |
| Flag review | Write + rental |
| List/resolve flags; hide review | Admin + rental |
| Blacklist customer | Existing customer PATCH (unchanged) |

There is **no** check that `created_by` equals a marketplace “vehicle owner.” Tenant membership + write permission **is** the ownership model (see §0). Document this in the feature doc so product language stays accurate.

---

## 7. Photo upload / storage approach

1. Use existing `storage.Store` (S3 if `OSTOUL_S3_BUCKET`, else local `./data/uploads`).
2. Key layout: `{tenantId}/rental_return/{agreementId}/photo/{uuid}-{safeName}` via `storage.ObjectKey`.
3. Persist keys in `rental_returns.photo_keys` JSONB array (already present).
4. Serve/read via existing authenticated blob patterns used for vehicle photos / POD (`fetchAuthenticatedBlob` / storage GET) — add a small GET if missing for rental keys (reuse generic object GET if one exists; otherwise mirror install/POD thumbnail fetch).
5. Do **not** create a `media_assets` table in MVP.
6. Damage report photos remain on `rental_damage_reports.photo_keys`; return photos are condition evidence; review has **no** photos in MVP (comment only).

---

## 8. Renter rating aggregation

**Write path (preferred):**

```text
BEGIN
  INSERT review (UNIQUE agreement)
  UPDATE rental_customers SET
    review_count = (SELECT count(*) FROM reviews WHERE customer AND visibility=visible),
    avg_* = (SELECT avg(...) ...),
    avg_overall = (SELECT avg(overall_score) ...),
    rating_updated_at = now()
  WHERE id = customer_id
COMMIT
```

**Overall score per review:** arithmetic mean of the four integers, stored as `NUMERIC(3,2)`.

**Read path:** prefer denormalized columns on customer; history endpoint may also return last N raw reviews.

**Hide path:** same recompute without the hidden row.

**Completed count:** maintain on status transition in `ReturnAgreement` / `CloseAgreement` (and any shortcut `active`→`closed`).

---

## 9. Frontend pages / components (ostoul-web)

### 9.1 MVP UI

| Surface | Change |
|---------|--------|
| Return modal | Extend `editFormSpecs.rentalReturn`: damage status select, damage notes, multi-image upload (sequential keys → `photoKeys`) |
| Agreement row actions | After `returned`/`closed`: **Review renter** action if no review yet |
| Review modal | New `rentalRenterReview` FormSpec: four rating fields (1–5 select), comment |
| Customer list | Show `avgOverall` + `reviewCount` columns/badges when present |
| Customer history | New view `rentalCustomerHistory` **or** deep link `/rentalCustomers/:id` with stats, agreements table, reviews list |
| Return detail | When editing/viewing agreement, show GET return (odo/fuel/damage/photos gallery) |
| Admin moderation | Lightweight list under Rental or Administration: open flags + hide/resolve actions |

### 9.2 Files likely to change (web)

- `src/lib/forms/specs.ts` — return + review specs
- `src/lib/forms/types.ts` / `FormModal.tsx` — only if multi-file in one field is required; otherwise sequential single-image uploads avoid FormModal redesign
- `src/lib/api/client.ts` — new API methods
- `src/app/catalogActions.ts` — return photo upload + review action
- `src/app/catalogRowActions.ts` — row actions gating
- `src/app/catalogLoaders.ts` / `listModel.ts` — customer columns
- `src/data/nav.ts`, `src/data/types.ts`, `src/app/meta.ts`, `src/lib/billing/navEntitlements.ts` — history/moderation views
- `src/App.tsx` — view switch / deep link
- New: `src/views/RentalCustomerHistoryView.tsx` (clone patterns from Waste completion / utilization)
- Optional: photo gallery snippet from `JobDetailView` POD thumbs

### 9.3 UX flow (MVP)

```text
Agreement active
  → Return (odo, fuel/battery, damage status/notes, photos) → status returned
  → Review renter (4 ratings + comment) → once
  → optional Damage report (charges) — existing
  → Close
```

Customer open → History: averages, completed count, prior reviews (visible), past agreements.

---

## 10. Testing strategy

### API (ostoul-api)

| Layer | Coverage |
|-------|----------|
| Unit | Rating average math; completed-count transition rules; visibility filtering |
| Store / integration | Unique review per agreement; aggregate update on insert/hide; photo key append max |
| HTTP trust | Tenant isolation; entitlement 403; Viewer cannot POST; Admin-only hide; 409 on duplicate review; 409 if not completed |
| Existing | Extend `rental_trust_test.go` patterns |

### Web

- Manual / smoke: return with photos, review submit, history renders, flag + hide
- No new E2E framework required unless repo already has one for rental

### Docs gates

- OpenAPI + `implemented.md` rows before calling wave “done”
- Event constants registered when producers land

---

## 11. Exact files / modules likely to change

### ostoul-api

| Area | Paths |
|------|--------|
| Migrations | `migrations/000098_*.sql` … `000100_*.sql` (numbers may shift) |
| Domain | `internal/rental/rental.go`, `internal/rental/rental_test.go` |
| Store | `internal/rental/postgres/repo.go`, new `reviews.go` |
| HTTP | `internal/transport/http/v1/rental.go`, `handler.go`, reuse `uploads.go` helpers |
| Events | event type registry used by rental package + `docs/events.md` |
| Docs | `docs/features/vehicle-rental.md` or `docs/features/renter-history.md`, `docs/openapi.yaml`, `docs/api/implemented.md` |
| Tests | `internal/transport/http/v1/rental_trust_test.go` (or sibling) |

### ostoul-web

| Area | Paths |
|------|--------|
| API | `src/lib/api/client.ts` |
| Forms / actions | `src/lib/forms/specs.ts`, `src/app/catalogActions.ts`, `src/app/catalogRowActions.ts` |
| Catalog / nav | `src/app/catalogLoaders.ts`, `src/app/listModel.ts`, `src/data/nav.ts`, `src/data/types.ts`, `src/data/domains.ts` |
| Views | new history (+ optional flags) view; `src/App.tsx` wiring |

---

## 12. Recommended implementation order

```text
Wave RH0  Docs lock (this plan + feature stub + OpenAPI stubs + event names)
    ↓
Wave RH1  Migrations: return damage_status/notes + reviews + customer aggregates
          Domain types + postgres create/get review + aggregate update
          HTTP POST/GET renter-review + trust tests
    ↓
Wave RH2  Return field extensions + multipart return photo upload
          Wire ostoul-web return modal (damage + photos)
    ↓
Wave RH3  GET customers/{id}/history (+ reviews list)
          ostoul-web Review action + Customer history view + list badges
    ↓
Wave RH4  Flags + admin visibility + flags list UI
          Events rental.renter_reviewed / rental.renter_review_flagged
          Feature doc closeout
```

**Do not** start RH1 domain code until RH0 stubs are checked in (same discipline as O12/O13 F0).

**Parallelism:** RH2 (return photos) can overlap late RH1 once return ALTER migration exists.

**Post-MVP:** Wave **RH5** (opt-in network score) is specified in §17. Do not start it from this order until product/legal confirm N1–N5.

---

## 13. MVP vs optional future (checklist)

### MVP (ship)

- [x] `damage_status` / `damage_notes` on returns
- [x] Multi return photos via storage keys + upload route + web UI
- [x] `rental_renter_reviews` once per completed agreement
- [x] Four category ratings + comment + stored overall
- [x] Customer denormalized averages + completed count
- [x] Customer history API + web view
- [x] Flag + admin hide/resolve
- [x] Audit + trust tests + OpenAPI/`implemented.md`

### Optional later

- [ ] Single close-out wizard (return + review + damage)
- [ ] `energy_kind` enum (fuel vs battery)
- [ ] Edit/delete review by author within grace period
- [ ] Auto-blacklist suggestions from low `avg_overall`
- [ ] Renter-facing dispute portal
- [ ] Cross-tenant **network score** (opt-in, hashed match, averages only) — §17
- [ ] Full shared renter dossier across tenants — §17.4 (not default)
- [ ] PDF renter dossier export
- [ ] Review photos
- [ ] PATCH return for non-photo fields
- [ ] Deep analytics / Prometheus metrics on review distributions

---

## 14. Risks & mitigations

| Risk | Mitigation |
|------|------------|
| Product language (“owner/renter”) confuses marketplace expectations | Document §0 mapping in feature doc and UI copy (“Review renter”, not “Rate guest”) |
| Dual write return + review forgotten | Row action prompts after return; history shows “missing review” badge |
| Aggregate drift | Recompute from visible reviews in one transaction; optional admin “recompute stats” later |
| FormModal single-file limit | Sequential uploads returning keys; defer multi-File FormValues change |
| Photo orphans if return never submitted | Periodic cleanup job later; or require return in same session after uploads |
| Hidden reviews still in averages | Always filter `visibility=visible` in aggregate SQL |
| Cross-tenant “same customer” is actually two CRM rows | Do not fake a network score from name/email; wait for hashed ID/license match (§17) |
| Sharing comments across agencies without consent | RH5 is averages-only; full dossier is a later product (§17.4) |

---

## 15. Success criteria

1. Operator can complete return with mileage, fuel/battery text, damage status/notes, and ≥1 photo.
2. Operator can submit exactly one renter review after return/close; second attempt returns 409.
3. Customer history shows averages, completed rental count, and prior visible reviews linked to agreements/vehicles.
4. Admin can hide a flagged review; averages update; Viewer cannot moderate.
5. All mutations tenant-scoped, entitlement-gated, audited; docs and trust tests green.

---

## 16. Non-goals reminder

This feature **extends** the shipped vehicle-rental vertical. It does **not** replace `rental_returns` / `rental_damage_reports`, invent marketplace bookings, or add a renter mobile app.

---

## 17. Post-MVP: cross-tenant network reputation

**Status:** planned follow-up, **not** in MVP. Product/legal sign-off required before RH5.

Today every review query filters `tenant_id`. The same person at two agencies is two `rental_customers` rows with two scores. Sharing “how this customer is” with **all Ostoul clients** is a **medium** change: not a rewrite of RH1–RH4, and **not** a toggle.

### 17.1 Why it is not small

| Blocker | Today | What a network score needs |
|---------|-------|----------------------------|
| Identity | No global person. Email, phone, `national_id`, and `license_no` are free text **per tenant** (no unique constraint across tenants). | A **match key** (hashed national ID and/or license) or an explicit global renter identity |
| Isolation | JWT + `tenant_id` on every rental table | A new **read path** that is allowed to see aggregates from other tenants without leaking PII, comments, or photos |
| Aggregates | Denormalized on `rental_customers` (tenant-local) | A **global profile** (or hashed-key table) updated on review insert/hide; keep tenant-local reviews as source of truth |
| Privacy / legal | Reviews are one company’s ops notes | Reputation data shared with competitors: consent, opt-in, dispute, defamation, GDPR |
| UI | “Your reviews” on the customer | Split **your reviews** vs **Ostoul network (N agencies)** |

Engineering without a match key would be guesswork (same name ≠ same person). Engineering without consent would be a product/legal defect even if the SQL is easy.

### 17.2 Recommended first slice (RH5): opt-in network score only

**In scope**

- Tenant setting: **join the Ostoul renter network** (default off).
- Match on a **hashed** key from `national_id` and/or `license_no` (normalize then HMAC/hash; never store the raw ID in the network table).
- Shared **counts + category/overall averages** only.
- Customer history shows a second stats block: network score + participating-agency count (not agency names).
- Recalc on visible review insert/hide, same transaction discipline as local aggregates.

**Out of RH5**

- Comments, return photos, damage notes, reviewer `created_by`, reviewing tenant name
- Automatic merge of CRM rows across tenants
- Super-admin “see all reviews for this person”
- Using network score to auto-blacklist

**Effort (order of magnitude):** a few days to about a week of API + UI after matching + consent rules are locked — plus legal review. New tables + matching + opt-in, not a one-file change.

### 17.3 Sketch (do not implement until approved)

```text
rental_network_identities (
  match_hash     TEXT PK,           -- HMAC(normalized national_id or license)
  review_count   INT NOT NULL DEFAULT 0
  avg_*          NUMERIC(3,2)
  agency_count   INT NOT NULL DEFAULT 0   -- distinct tenants that contributed
  updated_at     TIMESTAMPTZ
)

tenants / settings:
  renter_network_opt_in BOOLEAN NOT NULL DEFAULT false
```

Rules:

- Only tenants with `renter_network_opt_in` contribute and may **read** network aggregates.
- Skip publish when the match fields are empty or too weak (short/placeholder IDs).
- Hidden reviews do not count toward the network score (same as local).
- History API: `stats` stays tenant-local; add `networkStats` (null if tenant opted out or no hash).
- Trust tests: tenant A must not receive tenant B comments/photos; opted-out tenant must not read or write network rows.

Suggested API delta (illustrative):

| Method | Path | Purpose |
|--------|------|---------|
| GET | `/customers/{id}/history` | Add `networkStats` when opted in and hash exists |
| PATCH | existing tenant/settings | `renterNetworkOptIn` (Admin) |

No new entitlement. Keep `rental` + existing RBAC.

### 17.4 Later than RH5: full shared dossier

Other agencies see comments, damage, photos, or who reviewed. Treat as a **separate product**, not a small follow-up:

- Explicit renter and/or agency consent beyond opt-in-to-averages
- Dispute / takedown across tenants
- Redaction of PII in comments
- Platform (super-admin) moderation
- Higher defamation and GDPR risk

Do **not** ship this as the first cross-tenant step.

### 17.5 Locked defaults for any network work

| # | Topic | Default |
|---|--------|---------|
| N1 | Default | Network **off**; local history unchanged |
| N2 | Payload | Averages + counts only in RH5 |
| N3 | Matching | Hash of normalized national ID and/or license; no email/phone as primary key (too collision-prone / PII-heavy) |
| N4 | Isolation | Source reviews stay in `rental_renter_reviews` with `tenant_id`; network table holds aggregates only |
| N5 | UI | Label clearly: “Your agency” vs “Ostoul network” so operators do not treat a 1-review local score as platform-wide |

### 17.6 Wave (when product says go)

```text
Wave RH5  Tenant opt-in + hashed match + network aggregate table
          Recalc on review insert/hide
          history.networkStats + web second stats block
          Trust tests: no comment/photo leak; opt-out isolation
```

Do not start RH5 until N1–N5 and legal/consent copy are confirmed.
