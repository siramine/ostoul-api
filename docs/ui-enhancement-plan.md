# Ostoul UI enhancement plan

**Status:** proposed (not started)  
**Created:** 2026-08-17  
**Repos:** ostoul-web (primary) · ostoul-api only where counts/RBAC/seed disagree with the UI  
**Evidence:** live walk of compose UI at `http://localhost:3000` (dispatcher, driver, admin seed users), 17 Aug 2026  
**Related:** [roadmap.md](roadmap.md) workstream **O** (web shell) · [go-live-plan.md](go-live-plan.md) · [o13-verticals-implementation-plan.md](o13-verticals-implementation-plan.md) · [renter-history-implementation-plan.md](renter-history-implementation-plan.md)

This is **not** go-live ops (TLS, SMTP, Stripe live, backups). Those stay in the go-live docs. This plan is what using the product still feels like, and how to make it feel like one fleet-control app instead of a module catalog.

---

## 1. Goal / problem statement

Visual craft is ahead of information architecture. A dispatcher can already run a fleet from Live Map, Vehicles, and Drivers. The same person then faces **80 sidebar items** (91 as admin), duplicate labels, empty verticals, a home screen that disagrees with itself, a Jobs empty state that pretends a filter is on, and a **phone layout that cannot open navigation**.

The driver role correctly shrinks the nav to five items, but the chrome is still a dispatcher console.

### Done means

A new Atlas dispatcher can land, see one coherent fleet number, open Jobs without being told a filter is wrong, and reach Map / Vehicles / Drivers without scrolling past school buses and waste contracts they are not operating. A driver on a phone can open nav and see *their* work. Unused verticals stay reachable from search / Billing, not from a permanently expanded catalog.

### In scope

- Navigation IA (collapse, unique labels, hide screens the role cannot use)
- Mobile shell (hamburger CSS, phone Jobs/Map)
- Overview count honesty and Jobs empty-state language
- Driver persona chrome (not a new native app)
- Command palette keyboard use, toast noise, leaked internal IDs
- i18n/RTL leftovers (en/fr/ar parity for nav + overview)
- Form density on the hottest create flows
- Vertical UX that currently lies (Review flags, Renter history picker)
- Tests for the CSS/count/empty-state bugs so they do not regress

### Out of scope

- New verticals, video/ADAS, HOS/ELD, route-optimization solver
- Renter self-service portal / marketplace
- Splitting Ostoul into separate apps
- Visual redesign / new design system (keep cream, terracotta, Source Serif)
- Rewriting `App.tsx` as a prerequisite (U8 is optional, after UX exits)
- Seed data richness as a substitute for empty-state UX (empty is allowed; dishonest empty is not)

---

## 2. What the walk established (do not relitigate)

| Surface | Observed | Implication |
|---------|----------|-------------|
| Login | Complete: forgot, SSO, signup, terms | Leave it. Low priority polish only. |
| Live Map | Strongest screen; 8 offline units; cluster 5 | Keep as the hero. Fix count mismatch with list. |
| Sidebar (dispatcher) | 80 items, 15 groups, none collapsible | Primary product problem. |
| Sidebar (admin) | 91 items + Administration | Same problem, worse. |
| Driver nav | 5 items (Map, Exceptions, Inbox, Jobs, Compliance) | Size is right; chrome is wrong. |
| Overview | 8 vehicles in subtitle, donut **9 ACTIVE** while Offline=9, KPIs at 0, 10/11 onboarding + due-soon banners | Home screen cannot be trusted. |
| Jobs | “No jobs match this filter” with no filter; Overview can show an active job the list does not | Core loop feels broken. |
| Phone (390px) | Sidebar off-canvas; hamburger stays `display:none` | Unusable. |
| Arabic | `dir=rtl` works; mixed English on KPIs / “live” / plan names | Layout flip, not a locale. |
| Review flags | In dispatcher nav → “Admin only” | Nav must not promise a forbidden screen. |
| Renter history | “Pick a renter” instead of a scored list | Extra click, no overview. |
| Add vehicle | 15-field modal; required vs optional only by missing OPTIONAL | Schema dump, not a register-truck flow. |
| Toasts | “Connected to Ostoul API / signed in as …” covers the map | Topbar already has Connected. |
| Org chip | `Enterprise · org_atlas` | Internal tenant id in chrome. |
| Command palette | Opens on Ctrl+K; no arrow-key highlight / Enter | Power-user path is mouse-only. |
| Trend chart | SVG `NaN` when series length is 1 | Quiet fleets show a broken chart. |

Seed Atlas has **all vertical entitlements on**. Entitlement hiding already works (`navEntitlements.ts`). The walk is what a fully entitled tenant looks like — which is also what demos and early Enterprise deals will look like unless IA changes.

---

## 3. Principles (locked unless you override)

1. **One number, one meaning.** Fleet size, active vs offline, and map “shown” must match or the UI must say why they differ (e.g. “5 in view”).
2. **Nav is a day’s work, not a catalog.** Entitled-but-idle verticals collapse. Search and Billing still find them.
3. **Do not show a screen the role cannot use.** Empty “Admin only” is a bug, not a feature.
4. **Empty ≠ filtered.** “None yet” and “nothing matches” are different sentences, and the former has a primary action when the user can create.
5. **Driver is a persona, not a permission trim.** Different landing, copy, and chrome. Same design tokens.
6. **Keep the look.** No new palette, no dashboard-template rewrite.
7. **Fix in ostoul-web first.** Only touch the API when the UI cannot tell the truth (vehicle counts, driver-scoped map).

---

## 4. Phases

No calendar estimates. Do not start U2 until U0 exits. U5–U7 can overlap after U1. U8 is optional.

### U0 — Broken and dishonest (P0)

**Goal:** The app works on a phone and stops lying on the first two screens.

| # | Change | Where | Exit |
|---|--------|-------|------|
| U0.1 | Move `.navMenuBtn { display: none }` **above** the `@media (max-width: 900px)` block so `display: grid` wins on phone. Confirm backdrop + `navOpen` still close on navigate. | `ostoul-web/src/components/layout/layout.module.css` | At 390×844, hamburger is visible; tap opens sidebar; tap overlay or a nav item closes it. |
| U0.2 | Donut center: never use `activeTotal \|\| distTotal`. If every unit is offline, show **0** and label Offline / “In fleet”, not Active. | `OverviewView.tsx` (`donutTotal` / `donutActive`) | Offline-only fleet does not read as “9 Active”. |
| U0.3 | Jobs empty copy: if `query` and `statusFilter` are empty → “No jobs yet” + hint to create; else keep filter language. Same for driver “My Jobs”. Put **New job** in the empty state when `allowWrite`. | `JobsView.tsx`, `en.json` / `fr.json` / `ar.json` `jobs.empty*` | Unfiltered empty is not “match this filter”. |
| U0.4 | Trend chart: if `data.length < 2`, render a flat line or empty hint; do not divide by `length - 1`. | `src/lib/charts.tsx` `TrendChart` | No SVG `NaN` console errors on a quiet fleet. |
| U0.5 | Stop the login success toast that restates Connected + email. Keep failure toasts. Topbar Connected stays. | `App.tsx` auth/bootstrap toast | First Overview/Map paint is not covered by a green toast. |

**U0 tests:** CSS regression (hamburger computed style at 900px vs 901px if you add a layout test), Jobs empty i18n keys, TrendChart unit test for `[0]` and `[]`.

---

### U1 — Information architecture

**Goal:** A fully entitled tenant still looks like Fleet Control.

| # | Change | Where | Exit |
|---|--------|-------|------|
| U1.1 | **Collapsible nav groups.** Default **expanded:** Live, Dispatch, Fleet, People. Default **collapsed:** Maintenance, Field ops, all verticals (Rental → Waste), Places, Organization, Devices, Administration. Persist in `localStorage` (`ostoul_nav_groups`). | `Sidebar.tsx`, `layout.module.css`, `nav.ts` | Dispatcher can reach Jobs without scrolling past School. Cmd+K still lists collapsed items. |
| U1.2 | **Hide what the role cannot use.** `rentalReviewFlags` (and any similar admin-only view) gated in `canAccessNavItem`, not only inside the page. Direct URL may keep the empty state. | `rbac.ts`, `rbac.test.ts` | Dispatcher nav has no Review flags. Admin still does. |
| U1.3 | **Unique labels.** Rename collisions: Rental Utilization vs Construction Utilization; School Routes vs Waste Routes; School Today’s runs vs Waste Today’s runs. i18n keys in en/fr/ar. | `nav.ts`, locale files | Sidebar has no duplicate visible labels. |
| U1.4 | **Missing locale keys.** Add `nav.rentalCustomerHistory`, `nav.rentalReviewFlags` (and any other nav id without a key). | `en.json` / `fr.json` / `ar.json` | Arabic/French nav does not fall back to English for those items. |
| U1.5 | **Org chip.** Show plan name, not tenant id (`Enterprise`, not `Enterprise · org_atlas`). Optional HQ/city later. | `App.tsx` `orgMeta` | No `org_*` ids in the chrome. |
| U1.6 | **Demo vs production.** Keep entitlement hiding as the hard gate. Add a one-line admin hint on collapsed verticals: “Included in your plan — expand to use.” Do **not** strip seed entitlements as a fake UX fix; operators with all SKUs need U1.1. | Sidebar collapsed footer / Billing | Fully entitled demo is usable. |

**U1 tests:** rbac: dispatcher cannot see `rentalReviewFlags`; snapshot or unit: unique nav labels; locale key presence test for every `NAV_GROUPS` id.

---

### U2 — Dispatcher home and Jobs loop

**Goal:** Overview and Jobs tell the same story.

| # | Change | Where | Exit |
|---|--------|-------|------|
| U2.1 | Single **fleet size** helper used by subtitle, map “tracked”, reliability, and donut. If a device/row is not a vehicle, do not count it as a vehicle. Investigate 8 vs 9 (vehicles table vs reliability vs overview charts). | `App.tsx` overview props, reliability loader, map list | Subtitle, map chip “All”, vehicles table, and donut total agree — or a visible “why” (e.g. 1 unpaired device). |
| U2.2 | Map cluster vs list: if 8 listed and 5 clustered, show “5 in view · 8 in fleet” or fit-bounds on enter. | `MapView.tsx` / `FleetMapCanvas` | Operator is not left wondering where three trucks went. |
| U2.3 | Overview **Active jobs** vs Jobs list: same filter (active / in_progress / assigned). If Overview shows a row, Jobs with default filter shows it. | Overview job query + Jobs default filter | No ghost job on home. |
| U2.4 | Fold the two Overview banners (onboarding + due-soon) into one compact bar or a single “Needs attention” chip when both are present. Five header actions can wrap; keep them, but do not push the map below the fold on 1440px. | `OverviewView.tsx` | Map or KPIs visible without scrolling on 1440×900. |
| U2.5 | Replace hardcoded-feeling subtitle “Africa/Casablanca · updated just now” with org timezone + actual last position / last bootstrap time. | `en.json` `overview.subtitleDefault`, provider | No “just now” unless it is. |
| U2.6 | KPI cards: if value is 0, keep them, but drop fake-looking “live / derived” noise; one short source line. | `OverviewView` stats | Zeros look like a quiet fleet, not a broken feed. |

---

### U3 — Driver persona

**Goal:** Driver is a today-view, not a skinny dispatcher.

| # | Change | Where | Exit |
|---|--------|-------|------|
| U3.1 | Driver search placeholder: “Search my jobs…” not “Search fleet, drivers, devices…”. Hide density control and command-palette hint if you keep Cmd+K (or keep Cmd+K with driver-only results: own jobs + map). | `Topbar.tsx`, `App.tsx` | Driver chrome does not talk about “the fleet”. |
| U3.2 | Hide org switcher when `listOrgs` length is 1. Driver footer stays name + role. | `Sidebar.tsx` | No Enterprise / org id theatre. |
| U3.3 | Driver Jobs empty: “No jobs assigned to you” / “You’re clear for now.” No status-filter lecture. No **New job**. | `JobsView` via props | Matches the persona. |
| U3.4 | Driver map: only assigned vehicle(s) + current job stops, not the whole tenant fleet. If the API cannot scope, hide the list count that implies 7 company units. Confirm with `GET` jobs/vehicles for the driver role before inventing a new endpoint. | Map loader + RBAC | Driver does not see seven offline trucks that are not theirs. |
| U3.5 | Phone: after U0.1, driver landing is Jobs; hamburger works; map is full-bleed under the list toggle. | layout + MapView | Usable one-handed. |

Do **not** build a separate driver PWA in this plan (IPC W9 already covered installable PWA). This is shell + copy + scoping.

---

### U4 — Chrome, keyboard, accessibility

**Goal:** Power users and a11y catch up with the visual design.

| # | Change | Where | Exit |
|---|--------|-------|------|
| U4.1 | Command palette: ArrowUp/Down, Enter, highlighted row, scroll into view. | `CommandPalette.tsx` | Keyboard-only can open Vehicles. |
| U4.2 | Contrast pass on crumb text, table headers, muted sidebar labels vs `--canvas`. Aim WCAG AA for body and nav labels. | `tokens.css`, `layout.module.css`, `views.module.css` | Headers are not beige-on-beige. |
| U4.3 | Login inputs already have `<label htmlFor>`. Keep it. Add `aria-invalid` + visible error on failed sign-in (already `role="alert"`). | `LoginView.tsx` | No change unless a gap shows in a second walk. |
| U4.4 | Document title: ensure the em dash in `index.html` (“Ostoul — Fleet Control”) survives the production nginx image (walk saw mojibake in the raw HTML probe). | web Dockerfile / nginx charset | Tab title is not `Ostoul �??`. |
| U4.5 | Density “Operational” vs “Calm”: add a short tooltip or first-use hint. | Topbar | New users know it is row density, not connection health. |

---

### U5 — i18n / RTL finish

**Goal:** Arabic and French are translations, not English with `dir=rtl`.

| # | Change | Exit |
|---|--------|------|
| U5.1 | Overview KPI labels, “live”, donut “Active”, map style names, density, Connected — all through i18n. | Arabic Overview has no English metric titles except proper nouns (Ostoul, Atlas). |
| U5.2 | Form spec `defaultValue` labels that leak English in RTL (OPTIONAL is already translated in FormModal; field labels use `forms.fields.*` with fallback to English `field.label`). Add keys for the hottest specs (vehicle, job, renter review). | Add vehicle in `ar` does not read as a mixed form. |
| U5.3 | Plan names (Professional / Enterprise) may stay as product names; add a translator comment. RMA can stay RMA. | Intentional leftovers only. |
| U5.4 | Sidebar `textAlign: 'left'` on the user block breaks RTL. Use start/end logical properties. | `Sidebar.tsx` footer aligns with `dir`. |

---

### U6 — Forms and empty → action

**Goal:** Creating a truck or a job feels like an operation, not a schema.

| # | Change | Exit |
|---|--------|------|
| U6.1 | Add vehicle: two steps or “Required” then “More details”. Required: plate, model. Optional collapsed: VIN, class, group, device, branch, fuel, year, color, notes, photo. | First save is two fields + submit. |
| U6.2 | New job: keep the existing flow, but empty Jobs state (U0.3) deep-links into it. | Zero-to-first-job is one click. |
| U6.3 | Generic empty tables (Alerts, Trips, Templates, …) that show headers and a blank body: use `EmptyState` with a verb when the user can create; otherwise one honest sentence. | No “empty grid with no message”. |
| U6.4 | Review the list views that reported 0 rows without an empty component (Alerts, Trips, Recurring, Assets, Maintenance, …). Same pattern as Jobs. | Consistent emptiness. |

Do not invent per-resource custom forms for every catalog. Specialize **vehicle** and **job** first; leave FormModal for the long tail.

---

### U7 — Vertical honesty (entitled but idle)

**Goal:** Verticals that shipped as MVPs do not feel like dead nav.

| # | Change | Exit |
|---|--------|------|
| U7.1 | Renter history: table of customers with completed count + average score; click opens the dossier. Keep “pick a renter” as search, not the only UI. | `RentalCustomerHistoryView.tsx` | Landing is a list, not a blank picker. |
| U7.2 | After U1.2, Review flags is admin-only in nav. Empty copy stays for direct URL. | Already in U1.2. | — |
| U7.3 | Idle vertical empty states: one line on **why** it is empty + link to the create screen (preset, contract, probe). Drop “Professional+” from the empty hint when the tenant already has the entitlement (the walk showed that copy on construction hours while Atlas is Enterprise). | Construction / field service / waste empties | No upsell on a screen the plan already includes. |
| U7.4 | Optional: badge on a vertical group when it has open exceptions (overdue rentals, missed waste, cold-chain excursion). Do not badge everything. | Sidebar badges | Attention without 80 red dots. |

Deeper rental close-out wizard stays in [renter-history-implementation-plan.md](renter-history-implementation-plan.md) (post-MVP). This phase is navigation and first-paint only.

---

### U8 — Optional: shell maintainability

**Goal:** UX changes stop requiring a 7k-line `App.tsx` edit.

Not a user-facing exit. Split by view: Overview, Jobs, Map, catalog lists. Only start after U0–U3 so behavior is stable. No new features in the same PR as the split.

---

## 5. Suggested implementation order

```
U0.1 mobile hamburger
U0.2 overview donut
U0.3 jobs empty copy
U0.4 trend NaN
U0.5 login toast
     ↓
U1.2 hide Review flags for non-admin
U1.5 org chip without tenant id
U1.3 unique nav labels + U1.4 locale keys
U1.1 collapsible groups
     ↓
U2 counts + jobs/overview agreement
U3 driver chrome + map scope
     ↓
U4 cmdk keyboard + contrast
U5 RTL leftovers
U6 vehicle form + empty tables
U7 renter history list
     ↓
U8 App.tsx split (optional)
```

Ship U0 as one PR. U1 as one PR. Do not mix U8 with either.

---

## 6. File map (primary)

| Area | Files |
|------|--------|
| Mobile nav | `ostoul-web/src/components/layout/layout.module.css`, `AppShell.tsx`, `Topbar.tsx` |
| Sidebar IA | `Sidebar.tsx`, `data/nav.ts`, `lib/rbac.ts`, `lib/billing/navEntitlements.ts` |
| Overview truth | `views/OverviewView.tsx`, `App.tsx` (stats/jobs/trend props), `lib/charts.tsx` |
| Jobs empty | `views/JobsView.tsx`, `i18n/locales/{en,fr,ar}.json` |
| Driver | `lib/rbac.ts`, `App.tsx` topbar/sidebar props, map vehicle filter |
| Cmdk | `components/overlays/CommandPalette.tsx` |
| Org chrome | `App.tsx` `orgMeta` |
| Rental | `views/RentalCustomerHistoryView.tsx`, `RentalReviewFlagsView.tsx` |
| Forms | `lib/forms/specs.ts` (vehicle spec), `FormModal.tsx` only if stepping is generic |

API touch (only if U2.1 / U3.4 cannot be done in the client): vehicle vs device count in overview/reliability; driver-scoped vehicle list.

---

## 7. Test plan

- **U0:** Phone viewport walk (390×844): hamburger, overlay, Jobs, Map. Dispatcher Overview: all-offline fleet → donut not “Active 9”. Jobs with no rows and no filter → “No jobs yet”. Console: no SVG `NaN`.
- **U1:** Dispatcher cannot see Review flags; admin can. Collapsed School/Waste by default. Unique labels. Org chip has no `org_`.
- **U2:** Vehicles count matches Overview subtitle and map “All”. Overview active job appears on Jobs.
- **U3:** Driver: 5 nav items, no New job, empty copy is assignment language, map list ≠ full company fleet (or documented API gap).
- **U4:** Ctrl+K, arrow to Live Map, Enter.
- **U5:** `ostoul_locale=ar`, reload, Overview + Add vehicle.
- **Regression:** Login, SSO button still present, entitlements still hide unpaid verticals for a starter tenant (if you have one besides Atlas).

Seed users stay: `dispatcher@atlas-transport.ma`, `driver@atlas-transport.ma`, `admin@atlas-transport.ma` / `password`.

---

## 8. What this plan will not fix

- Offline GPS (all seed units were offline ~30m). That is ingest/sim, not UI.
- `/ready` `routing.healthy: false` (OSRM). Unrelated; see [osrm-integration-plan.md](osrm-integration-plan.md).
- Empty verticals with no customer data. Honest empty after U6/U7 is success.
- Public SaaS go-live checklist.

---

## 9. Tracking

| Phase | Status | PR / notes |
|-------|--------|------------|
| U0 Broken and dishonest | done | ostoul-web: hamburger CSS order, donut 0/not Active, jobs empty copy, TrendChart short series, login toast removed. Tests: layout CSS, Jobs empty keys, TrendChart `[0]`/`[]`. |
| U1 Information architecture | done | ostoul-web: collapsible nav (ostoul_nav_groups), Review flags admin-only, unique vertical labels, missing nav locale keys, org chip is plan name only. Tests: rbac, unique labels, locale keys for every NAV_GROUPS id. |
| U2 Dispatcher home and Jobs | done | ostoul-web: shared fleetSize helper (subtitle, map All/tracked, reliability, donut segments). Map “N in view · M in fleet” + fit-bounds on enter. Overview/Jobs share assigned+in_progress default. One attention bar. Subtitle is org TZ + last position. KPI zeros drop live/derived noise. Tests: fleet, jobs filter, overview clock, KPI cards. |
| U3 Driver persona | done | ostoul-web: driver search “Search my jobs…”, hide density + Cmd+K hint (Cmd+K stays: own jobs + map + assigned vehicle). Org switcher hidden when listOrgs=1; driver hides org chip. Jobs empty assignment copy, no New job. Map scoped client-side via vehicles.driverId + job vehicleIds (GET /vehicles as driver still returns tenant fleet — confirmed seed_drv_1 → seed_veh_1). Phone: Jobs landing (U0), list overlays map at ≤900px. Tests: driverScope, Jobs empty, cmdk, map phone CSS. |
| U4 Chrome / keyboard / a11y | done | ostoul-web: cmdk ArrowUp/Down/Enter + active row scrollIntoView; muted/text-2 contrast ≥ AA on canvas; crumbs/nav group labels/table headers use text-2; login aria-invalid + describedby on error; nginx charset utf-8 for title em dash; density tooltip + first-use hint (ostoul_density_hint_seen). Tests: CommandPalette keyboard, contrast tokens, nginx/index title, density hint storage. |
| U5 i18n / RTL | done | ostoul-web: Overview KPI/status via i18n keys; FormModal prefers forms.{spec}.fields/ph/hint; vehicle branchId + job pickup/delivery + rental-renter-review locales; plan/RMA translator notes; sidebar userMeta text-align:start. Tests: overview keys, ar KPI/form coverage, sidebar RTL CSS. |
| U6 Forms and empty→action | done | ostoul-web: Add vehicle Required + collapsed More details (plate/model first save); Jobs empty still deep-links New job; ListView/CalendarView EmptyState (create verb vs honest sentence); Alerts table/timeline/rules empty. Tests: vehicle form sections/validate, listEmpty keys. |
| U7 Vertical honesty | done | ostoul-web: renter history lands on scored customer list (search + click dossier); construction/field/waste empties explain why and link to worksite/preset/contract; drop Professional+ from entitled construction hints; sidebar badges Rental/Waste/Cold-chain only when overdue/misses/open excursions exist. Tests: rentalHistory filter, verticalGroupBadges, empty i18n keys. |
| U8 App.tsx split | todo (optional) | |

Update this table in place when a phase exits. Do not mark a phase done until its Exit column is true in a live walk on `:3000` (compose) or `:5173` (vite).
