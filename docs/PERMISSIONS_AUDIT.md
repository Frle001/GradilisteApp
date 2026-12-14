# Phase 1 Permissions Audit — Gradilište App

**Date:** 2026-12-14  
**Scope:** Read-only analysis of existing authorization architecture  
**Status:** Findings only — no implementation changes

---

## 1. Executive Summary

The Gradilište App implements a five-role hierarchy (direktor → inženjer → administracija → poslovoda → radnik) enforced at three layers: HTTP middleware (`RequireRoles`), service-level role checks, and repository-level SQL scoping. Authentication is JWT-based (HS256) with `auth_version` for immediate revocation and rotating refresh tokens.

The overall security posture is **solid but inconsistent**. The JWT + auth_version + refresh token rotation design is well-thought-out. Company isolation (all queries scoped by `company_id` from the JWT) is correctly and consistently applied. However, the system has grown organically and shows several structural gaps:

- **Employee enumeration is unguarded** — any authenticated user can list all company employees.
- **Daily reports bypass project assignment checks** while material purchases correctly enforce them.
- **Worker hours submission** has no assignment check either, allowing a poslovoda to submit hours on any active project.
- **Frontend authorization is entirely client-side** — there is no `middleware.ts`, so direct URL navigation bypasses all role-based redirects until the client hydrates.
- **The `project_assignments` UNIQUE constraint** (one row per employee per project) structurally prevents assigning multiple poslovodas to a single project.
- **Stale navigation URL** in `MobileBottomNav` points `poslovoda`/`radnik` "Moji sati" to a non-canonical route.
- **Audit logging is fire-and-forget** (goroutine) — failures are silent.

A centralized permission system is feasible as an incremental layer on top of the existing architecture. The auth_version + audit_logs infrastructure is already in place as a foundation.

---

## 2. Authorization Matrix

> **Key:** ✅ Allowed | ❌ Denied | ⚠️ Conditional | — Not applicable  
> **Enforcement layers:** R = Route middleware | S = Service layer | DB = Repository/SQL | FE = Frontend client-side

### 2.1 Projects

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List projects | ✅ | ✅ | ❌ | ✅ | ✅ | — | R |
| View project detail | ✅ | ✅ | ❌ | ✅ | ✅ | — | R |
| Create project | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Update project | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Delete project | ✅ | ❌ | ❌ | ❌ | ❌ | — | R |
| View archived projects | ✅ | ✅ | ❌ | ❌ | ❌ | canViewArchive in FE | FE only |
| Manage project assignments | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |

### 2.2 Project Materials

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List materials | ✅ | ✅ | ❌ | ✅ | ✅ | Inherits project access | R (parent) |
| Create material | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Update material | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Delete material | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Report usage | ✅ | ✅ | ❌ | ✅ | ❌ | — | R |
| Correct available qty | ✅ | ✅ | ❌ | ❌ | ❌ | Logs to corrections table | R + S |
| View correction history | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |

### 2.3 Material Purchases

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List purchases | ✅ | ✅ | ❌ | ⚠️ | ❌ | Poslovoda sees own only | R + S |
| View purchase detail | ✅ | ✅ | ❌ | ⚠️ | ❌ | Poslovoda: must be buyer | R + S |
| Create purchase | ✅ | ✅ | ❌ | ⚠️ | ❌ | Poslovoda: must be assigned to project | R + S |
| Update purchase | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Delete purchase | — | — | — | — | — | Always 405 | Handler |
| Form data (projects) | ✅ | ✅ | ❌ | ⚠️ | ❌ | Poslovoda: assigned projects only | S |

### 2.4 Daily Reports

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List reports | ✅ | ✅ | ✅ | ⚠️ | ❌ | Poslovoda: own reports only | R + S |
| View report detail | ✅ | ✅ | ✅ | ⚠️ | ❌ | Poslovoda: own reports only | R + S |
| Create report | ✅ | ✅ | ❌ | ✅ | ❌ | Poslovoda: any active project (⚠️ no assignment check) | R + S |
| Update/edit report | ✅ | ✅ | ❌ | ⚠️ | ❌ | Not if approved; poslovoda: own only | R + S |
| Approve report | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Reject report | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Delete report | — | — | — | — | — | Always 405 | Handler |
| Form data (workers) | ✅ | ✅ | ❌ | ⚠️ | ❌ | Poslovoda: supervised workers only | S |

### 2.5 Worker Hours

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| Submit hours | ❌ | ❌ | ❌ | ✅ | ✅ | Any active project (⚠️ no assignment check); today only | S |
| List own hours | — | — | — | ✅ | ✅ | — | S |
| Manager list all | ✅ | ✅ | ❌ | ❌ | ❌ | — | S |
| Manager detail | ✅ | ✅ | ❌ | ❌ | ❌ | — | S |
| Correct hours | ✅ | ✅ | ❌ | ❌ | ❌ | — | S |
| Comment on hours | ✅ | ✅ | ❌ | ❌ | ❌ | — | S |
| Delete hours entry | ✅ | ✅ | ❌ | ❌ | ❌ | — | S |

### 2.6 Management Hours

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List own hours | ✅ | ✅ | ✅ | ❌ | ❌ | Direktor sees inženjer+administracija too; others own only | R + S |
| Submit hours | ✅ | ✅ | ✅ | ❌ | ❌ | Today only | R + S |
| Update hours | ✅ | ✅ | ✅ | ❌ | ❌ | Own entry only | R + S |
| Delete hours | ✅ | ✅ | ✅ | ❌ | ❌ | Own entry only | R + S |

### 2.7 Employees

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List all employees | ✅ | ✅ | ✅ | ✅ | ✅ | ⚠️ No route guard — all roles | None (!) |
| View employee detail | ✅ | ✅ | ✅ | ⚠️ | ❌ | Poslovoda: self or supervised | S |
| Create employee | ✅ | ✅ | ✅ | ❌ | ❌ | — | R |
| Update employee | ✅ | ✅ | ✅ | ❌ | ❌ | — | R |
| Reset password | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Delete employee | ✅ | ❌ | ❌ | ❌ | ❌ | Direktor only | R |
| Assign supervisor | ✅ | ✅ | ✅ | ❌ | ❌ | — | R |

### 2.8 Schedule

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| View schedule | ✅ | ✅ | ❌ | ✅ | ✅ | — | R |
| Create/edit entry | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |
| Delete entry | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |

### 2.9 Warehouse

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| View warehouse | ✅ | ✅ | ✅ | ✅ | ✅ | — | R |
| View financial values | ✅ | ✅ | ❌ | ❌ | ❌ | Non-financial roles get zeroed totals | S |
| Create/edit items | ✅ | ✅ | ✅ | ❌ | ❌ | — | R + S |
| Delete items | ✅ | ✅ | ✅ | ❌ | ❌ | — | R + S |
| Issue items | ✅ | ✅ | ✅ | ✅ | ❌ | — | R + S |
| Transfer items | ✅ | ✅ | ✅ | ✅ | ❌ | — | R + S |

### 2.10 Inventory (Personal)

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| View own inventory | ✅ | ✅ | ✅ | ✅ | ❌ | Requires non-empty employeeID | R + S |
| View employee inventory | ✅ | ✅ | ✅ | ❌ | ❌ | — | S |
| Create transfer | ✅ | ✅ | ✅ | ✅ | ❌ | — | R + S |

### 2.11 Finance — Invoices (Računi)

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List invoices | ✅ | ❌ | ✅ | ❌ | ❌ | — | R + S |
| View invoice detail | ✅ | ❌ | ✅ | ❌ | ❌ | — | R + S |
| Create invoice | ✅ | ❌ | ✅ | ❌ | ❌ | — | R + S |
| Update invoice | ✅ | ❌ | ✅ | ❌ | ❌ | — | R + S |
| Delete invoice | ✅ | ❌ | ✅ | ❌ | ❌ | — | R + S |

### 2.12 Finance — R1 (Work Orders)

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List own R1s | ✅ | ✅ | ✅ | ✅ | ✅ | Non-mgmt sees own only | R + S |
| View R1 detail | ✅ | ✅ | ✅ | ✅ | ✅ | Non-mgmt sees own only | R + S |
| Create R1 | ✅ | ✅ | ❌ | ✅ | ✅ | Administracija blocked at service level (⚠️ route allows) | R + S |
| Update R1 | ✅ | ✅ | ❌ | ✅ | ✅ | — | R |
| Download R1 PDF | ✅ | ✅ | ✅ | ✅ | ✅ | Non-mgmt: own only | S |

### 2.13 Finance — Gorivo (Fuel)

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| List fuel entries | ✅ | ✅ | ✅ | ✅ | ✅ | Non-mgmt: own only | R + S |
| Create fuel entry | ✅ | ✅ | ✅ | ✅ | ✅ | — | R |
| Update fuel entry | ✅ | ✅ | ✅ | ✅ | ✅ | — | R |
| Delete fuel entry | ✅ | ❌ | ✅ | ❌ | ❌ | — | R + S |
| Download fuel PDF | ✅ | ✅ | ✅ | ✅ | ✅ | Non-mgmt: own only | S |

### 2.14 Analytics

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| Overview (pregled) | ✅ | ✅ | ❌ | ❌ | ❌ | Frontend redirect on forbidden | R + FE |
| Place analytics | ✅ | ✅ | ❌ | ❌ | ❌ | — | R + FE |
| Project analytics | ✅ | ✅ | ❌ | ❌ | ❌ | — | R + FE |
| Revenue (prihodi) | ✅ | ✅ | ❌ | ❌ | ❌ | — | R + FE |
| Hladni pogon | ✅ | ✅ | ❌ | ❌ | ❌ | — | R + FE |

### 2.15 Documentation (Dokumentacija)

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| All operations | ✅ | ❌ | ✅ | ❌ | ❌ | Frontend redirect enforces | R + S + FE |

### 2.16 Company Assets

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| All operations | ✅ | ❌ | ✅ | ❌ | ❌ | — | R + S |

### 2.17 Project Documents

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| View documents | ✅ | ✅ | ❌ | ✅ | ✅ | — | R |
| Upload/manage documents | ✅ | ✅ | ❌ | ❌ | ❌ | — | R |

### 2.18 Reports (Izvještaji)

| Action | Direktor | Inženjer | Administracija | Poslovoda | Radnik | Conditions | Enforcement |
|--------|----------|----------|----------------|-----------|--------|------------|-------------|
| All reports | ✅ | ✅ | ✅ | ✅ | ❌ | — | R |

---

## 3. Module-by-Module Findings

### 3.1 Authentication & Session Management

**Strengths:**
- JWT HS256 with short-lived access tokens and 30-day HTTP-only refresh cookies.
- `auth_version` on the `users` table (migration 031) enables immediate session revocation: `AuthRequired` middleware compares JWT `AuthVersion` against the database value on every request.
- Refresh tokens are SHA-256 hashed before storage, rotated on every use, and revoked on logout or password change (`ChangePasswordHandler` runs this in a transaction).
- `RegisterHandler` returns 403 (self-registration is disabled).
- `CompanyID()` always derives from JWT, never from request body — prevents cross-company data access.

**Gaps:**
- No token blacklist for access tokens — a compromised access token is valid until expiry. The `auth_version` mechanism mitigates this but only on password change, not on ad-hoc device revocation.
- `useAuth` caches user data in `localStorage` and re-fetches on `window online` event, but re-verification on tab focus is not present.

### 3.2 Projects & Project Assignments

**Findings:**
- `project_assignments` has `UNIQUE(project_id, employee_id, company_id)` — structurally limits to **one assignment per employee per project**. This means only one poslovoda role can be assigned per project (a second poslovoda would require a second employee record). Multi-poslovoda projects are blocked at the database layer.
- `role_on_project` values are `poslovoda`, `worker`, `engineer` — there is no migration that adds more values.
- Project deletion is correctly limited to `direktor` only at route level.
- Administracija has no project access — this appears intentional.

### 3.3 Daily Reports

**Findings:**
- Route allows `direktor/inženjer/administracija/poslovoda` to list/view.
- **Service overrides this**: `List` and `GetByID` force `PoslovodaID` filter to the caller's own employee ID.
- `Create`: Poslovoda can create a report for **any active project** — there is no `IsProjectAssigned` check here, unlike `material_purchases_service.go`.
- `GetFormData`: Returns **all active projects** to all roles (no assignment filter). Poslovoda workers are filtered (supervised only), but project scope is unrestricted.
- Date is enforced to today (Europe/Zagreb) server-side — prevents backdating.
- Approved reports are immutable (service `checkEditPermission`).

**Risk:** A poslovoda can create daily reports for projects they are not assigned to. This may be intentional (operational flexibility) but is inconsistent with material purchases behavior. See section 4.

### 3.4 Material Purchases

**Findings:**
- Poslovoda access is correctly scoped: `IsProjectAssigned` check on `Create`, `GetFormProjects` does a JOIN on `project_assignments` for form data.
- `List` and `GetByID` force `BuyerID` to the caller's employee ID for poslovoda.
- `DELETE` route has no `RequireRoles` middleware but handler returns 405 — this is functional but architecturally inconsistent (the route is registered but always rejects).
- Editors (update) is limited to `direktor/inzenjer` — poslovoda cannot update after creation.

### 3.5 Worker Hours

**Findings:**
- `Submit` is restricted to `radnik/poslovoda` at service level (others get `ErrForbidden`).
- Like daily reports, **no assignment check** — poslovoda can submit hours on any active project.
- Date is enforced to today server-side.
- Manager operations (list/detail/correct/comment/delete) restricted to `direktor/inzenjer` at service level.

**Risk:** Same as daily reports — poslovoda scope on projects is not enforced at the resource creation level for worker hours.

### 3.6 Management Hours

**Findings:**
- Correctly scoped: `direktor` sees all inženjer+administracija entries (but not other directors); inženjer and administracija see only their own.
- Update and delete enforce ownership (`entry.EmployeeID == callerEmployeeID`).
- Route group uses `direktor/inženjer/administracija`.

### 3.7 Employees

**Critical finding:**
- `GET /employees` and `GET /employees/:id` have **no `RequireRoles` middleware** at the route level.
- Any authenticated user (including `radnik`) can enumerate all company employees by name, role, supervisor, and other profile data.
- The `GetByID` service does apply `poslovodaCanAccess` (self or supervised) for poslovoda, but `List` has no filtering at all — all roles see all employees.
- This is likely an oversight; the sensitive data exposed includes employee names, roles, and hierarchy.

### 3.8 Finance

**Findings:**
- R1 routes include `administracija` in the read group at route level, but `requireR1CreateAccess` in the service blocks administracija from creating R1s. This is a double-layer guard but the inconsistency between route and service layer makes the access model harder to reason about.
- Fuel: `gorivo` routes allow all 5 roles, but service-level filtering means non-mgmt (not direktor/administracija) sees their own entries only.
- Fuel delete: direktor/administracija only — consistent at both route and service.
- Invoices (racuni): direktor/administracija only — consistently enforced.

### 3.9 Warehouse

**Findings:**
- Financial visibility is correctly gated: `canSeeFinancials` = direktor/inženjer only. Non-financial roles receive zeroed totals.
- `canWriteWarehouse` correctly restricts creation/deletion to direktor/inženjer/administracija.
- `canIssueWarehouse` includes poslovoda — allows field teams to issue items without full write access.

### 3.10 Analytics

**Findings:**
- Route middleware enforces `direktor/inzenjer` for all analytics endpoints.
- Frontend pages implement client-side `FORBIDDEN_ROLES` check with `router.replace('/dashboard')`.
- Hladni pogon, place, projects, and prihodi analytics all consistently follow this pattern.
- Annual place analytics also protected.

### 3.11 Documentation & Company Assets

**Findings:**
- Both modules consistently enforce `administracija/direktor` at route level and service level.
- Frontend redirect enforces the same constraint.

### 3.12 Frontend Authorization

**Findings:**
- No `middleware.ts` — Next.js route protection is entirely client-side.
- `useAuth` hook calls `/auth/me` on mount and redirects to `/login` on 401/403, to `/change-password` if `mustChangePassword` is set.
- A user who navigates directly to a protected URL will see a flash of the loading screen followed by a redirect — no server-rendered 403.
- Frontend type helpers (`canCreateDailyReport`, `canManageProjects`, etc.) are present in `lib/types/` for some modules but absent for analytics and material purchases.
- **Stale URL in `MobileBottomNav`:** poslovoda/radnik "Moji sati" links to `/dashboard/my-hours` while the sidebar uses `/dashboard/radni-sati`.

### 3.13 Audit Logging

**Findings:**
- `CreateAuditLog` inserts into `audit_logs` with `company_id`, `user_id`, `employee_id`, `action`, `entity_type`, `entity_id`, `old_data`, `new_data`.
- Called via `go CreateAuditLog(...)` — asynchronous, fire-and-forget. A database error will not surface to the caller or be retried.
- Not all write operations call `CreateAuditLog` — coverage is partial and not audited in this phase.

---

## 4. Inconsistencies and Security Risks

### 4.1 Critical

| # | Finding | Location | Risk |
|---|---------|----------|------|
| C1 | Employee list/detail GET routes have no `RequireRoles` middleware | `routes/employees.go` | Any authenticated user (including radnik) can enumerate all company employees |
| C2 | No server-side route protection (no `middleware.ts`) | `apps/web/` | Direct URL access bypasses all client-side role guards until React hydration |

### 4.2 High

| # | Finding | Location | Risk |
|---|---------|----------|------|
| H1 | Daily reports: poslovoda can create reports on any active project, not just assigned ones | `services/daily_reports_service.go:Create` | A poslovoda can record work on projects they have no business relationship with |
| H2 | Worker hours: same — no assignment check on submission | `services/worker_hours_service.go:Submit` | As above, for hour submission |
| H3 | `project_assignments` UNIQUE constraint blocks multi-poslovoda projects | `database/migrations/003_projects.sql` | Cannot assign two poslovodas to one project; constraint must be relaxed before any multi-supervisor feature |

### 4.3 Medium

| # | Finding | Location | Risk |
|---|---------|----------|------|
| M1 | R1 route includes administracija in read group but service blocks them from creating — split enforcement | `routes/finance.go` + `services/finance_service.go` | Authorization model is harder to reason about; a route-level change could inadvertently grant create access |
| M2 | Audit logging is fire-and-forget (goroutine) — failures are silent | `audit.go` | Audit events may be silently lost; compliance trail is not guaranteed |
| M3 | Stale navigation URL in MobileBottomNav: "Moji sati" → `/dashboard/my-hours` (should be `/dashboard/radni-sati`) | `components/layout/MobileBottomNav.tsx` | Broken navigation for poslovoda and radnik on mobile |
| M4 | material_purchases DELETE route registered but no role guard; handler always returns 405 | `routes/material_purchases.go` | Inconsistent architecture; a handler change could expose an unguarded route |
| M5 | Access token has no revocation path besides password change (auth_version) | `auth_middleware.go` | A stolen access token is valid until expiry; no per-device revocation |

### 4.4 Low / Structural

| # | Finding | Location | Risk |
|---|---------|----------|------|
| L1 | Frontend type helpers missing for analytics and material purchases modules | `lib/types/` | Inconsistency; role checks in those pages are inline string comparisons rather than centralized helpers |
| L2 | `poslovodaCanAccess` function is in `services/employees.go` but pattern is duplicated across services | Multiple service files | Logic divergence risk over time |
| L3 | Administracija has no project access but no documented rationale in code | `routes/projects.go` | Intent may be lost; future developers may add it inconsistently |
| L4 | Daily reports: `GetFormData` returns all active projects to all roles (no assignment scoping) | `services/daily_reports_service.go:GetFormData` | Form shows irrelevant projects to poslovoda; UX concern and data leakage |

---

## 5. Proposed Permission Management Architecture

### 5.1 Design Goals

1. **Central authority** — permission decisions made in one place, not scattered across route middleware, service checks, and inline conditionals.
2. **Role-based with project-scoped overrides** — the five-role system remains primary; project assignments grant contextual elevation.
3. **Temporary permissions** — time-boxed grants for contractors, deputies, or auditors.
4. **Immediate revocation** — extend the existing `auth_version` mechanism to cover permission changes, not only password changes.
5. **Full audit trail** — every permission grant/revocation/check is logged; build on the existing `audit_logs` table.
6. **Incremental migration** — no big-bang rewrite; new system co-exists with current guards during transition.

### 5.2 Architecture Overview

```
┌─────────────────────────────────────────────────────────┐
│                    Permission Engine                     │
│                                                         │
│  ┌──────────────┐   ┌──────────────┐   ┌────────────┐  │
│  │  Role Policy │   │ Project Scope│   │  Temp Grant│  │
│  │  (static)    │   │  (dynamic)   │   │  (timed)   │  │
│  └──────────────┘   └──────────────┘   └────────────┘  │
│          │                 │                  │         │
│          └────────────┬────┘                  │         │
│                       ▼                       │         │
│           ┌───────────────────────┐           │         │
│           │  Permission Resolver  │◄──────────┘         │
│           │  Can(actor, action,   │                     │
│           │      resource)        │                     │
│           └───────────┬───────────┘                     │
│                       │                                 │
│           ┌───────────▼───────────┐                     │
│           │    Audit Logger       │                     │
│           └───────────────────────┘                     │
└─────────────────────────────────────────────────────────┘
```

### 5.3 Permission Resolution Order

1. **Company isolation** — always applied first (from JWT, as today).
2. **Explicit deny** — any `deny` rule wins (future: blacklists for suspended accounts).
3. **Temporary grant** — if a time-boxed permission applies, allow.
4. **Project-scoped override** — if actor has a `role_on_project` for the resource's project, evaluate project-role policy.
5. **Global role policy** — apply the actor's company-wide role policy.
6. **Default deny** — anything not explicitly allowed is denied.

### 5.4 Permission Categories

| Category | Description | Examples |
|----------|-------------|---------|
| `global:<action>` | Company-wide, role-only | `global:manage_employees`, `global:view_analytics` |
| `project:<action>` | Scoped to a specific project | `project:create_daily_report`, `project:manage_materials` |
| `resource:<action>` | Scoped to a specific record | `resource:edit_report:<id>` (ownership) |
| `temp:<action>` | Time-boxed override | `temp:view_financials` until 2026-12-31 |

---

## 6. Proposed Database Schema

### 6.1 Permission Definitions (static)

```sql
CREATE TABLE permission_definitions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id  UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    code        TEXT NOT NULL,                -- e.g. "project:create_daily_report"
    scope       TEXT NOT NULL CHECK (scope IN ('global', 'project', 'resource', 'temp')),
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (company_id, code)
);
```

### 6.2 Role Policies (which roles get which permissions by default)

```sql
CREATE TABLE role_permission_policies (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id            UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    role                  TEXT NOT NULL CHECK (role IN ('direktor','inzenjer','administracija','poslovoda','radnik')),
    permission_code       TEXT NOT NULL,
    granted               BOOLEAN NOT NULL DEFAULT true,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by_user_id    UUID REFERENCES users(id),
    UNIQUE (company_id, role, permission_code)
);
```

### 6.3 Project Assignment Overrides (relax UNIQUE constraint)

The current `project_assignments` UNIQUE constraint must be relaxed to allow multiple employees with the same `role_on_project`:

```sql
-- Remove old constraint (single assignment per employee per project is correct,
-- but the unique key already guarantees that — no change needed for that).
-- The issue is a business rule, not the schema: nothing prevents two employees
-- both having role_on_project='poslovoda' on the same project EXCEPT if
-- we add a check. Actually on re-reading: UNIQUE(project_id, employee_id, company_id)
-- is correct — one employee one slot. The BUSINESS rule prevents two poslovodas
-- because there is a UI/service assumption of "the poslovoda". To support multiple,
-- the service layer must handle a list, not a single row.
-- No schema change required for multi-poslovoda — only service layer changes.

-- Additional project-scoped permission overrides:
CREATE TABLE project_permission_grants (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id         UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    project_id         UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    employee_id        UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    permission_code    TEXT NOT NULL,
    granted            BOOLEAN NOT NULL DEFAULT true,
    granted_by_user_id UUID REFERENCES users(id),
    expires_at         TIMESTAMPTZ,          -- NULL = permanent
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at         TIMESTAMPTZ,
    UNIQUE (company_id, project_id, employee_id, permission_code)
);

CREATE INDEX idx_ppg_project ON project_permission_grants (company_id, project_id, employee_id)
    WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now());
```

### 6.4 Temporary Global Grants

```sql
CREATE TABLE temp_permission_grants (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id         UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_id        UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    permission_code    TEXT NOT NULL,
    granted_by_user_id UUID REFERENCES users(id),
    reason             TEXT,
    expires_at         TIMESTAMPTZ NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at         TIMESTAMPTZ,
    UNIQUE (company_id, employee_id, permission_code)
        WHERE revoked_at IS NULL
);

CREATE INDEX idx_tpg_active ON temp_permission_grants (company_id, employee_id)
    WHERE revoked_at IS NULL AND expires_at > now();
```

### 6.5 Permission Change Events (extends audit_logs)

Add to `audit_logs.action` vocabulary: `permission_granted`, `permission_revoked`, `temp_permission_granted`, `temp_permission_expired`.

---

## 7. Proposed Permission Management UI

### 7.1 Access

- Visible to: `direktor` only (or `direktor + administracija` for read-only view)
- Route: `/dashboard/settings/permissions`

### 7.2 Screens

**Screen 1 — Role Policy Editor**

A matrix view: roles as columns, permission codes as rows. Toggle switches. Changes require confirmation. Writes to `role_permission_policies`.

```
                    Direktor  Inženjer  Administracija  Poslovoda  Radnik
─────────────────────────────────────────────────────────────────────────
view_analytics         ●        ●            ○              ○        ○
manage_employees       ●        ●            ●              ○        ○
create_daily_report    ●        ●            ○              ●        ○
...
```

**Screen 2 — Employee Overrides**

Search by employee → show their effective permissions (role defaults + project grants + temp grants). Grant or revoke individual permissions with an optional expiry date and reason.

**Screen 3 — Temporary Grants**

List of active temporary grants, sorted by expiry. One-click revocation. Visual countdown for expiring grants.

**Screen 4 — Project Permission Map**

Select a project → see which employees have what access on it. Add project-scoped grants (e.g., give a poslovoda view-financial access on this project only).

**Screen 5 — Audit Log**

Filterable log of all permission changes: who granted what to whom, when, and why. Read-only.

---

## 8. Implementation Roadmap

### Phase 1A — Fix Critical Gaps (no new architecture)

Prerequisite before any other work. Directly patches the gaps found in this audit.

| Task | Effort | Priority |
|------|--------|----------|
| Add `RequireRoles` to employee GET routes | XS (< 1h) | Critical |
| Fix `MobileBottomNav` stale URL for "Moji sati" | XS (< 1h) | High |
| Add `IsProjectAssigned` check to daily reports `Create` and `GetFormData` | S (2–4h) | High |
| Add `IsProjectAssigned` check to worker hours `Submit` | S (2–4h) | High |
| Add Next.js `middleware.ts` for server-side route protection | M (1 day) | High |

### Phase 1B — Structural Consistency (no new architecture)

| Task | Effort | Priority |
|------|--------|----------|
| Move R1 administracija block from service to route | XS | Medium |
| Create centralized frontend permission helpers for analytics, material purchases | S | Medium |
| Add `RequireRoles` to DELETE route stubs (or remove them) | XS | Medium |
| Improve audit log coverage — identify and add missing `CreateAuditLog` calls | M | Medium |

### Phase 2 — Permission Engine Foundation

| Task | Effort |
|------|--------|
| Write migration for `permission_definitions`, `role_permission_policies` | S |
| Implement `PermissionChecker` interface in Go backend | M |
| Seed default policy rows matching current behavior | S |
| Write tests for resolver (all roles × all permissions) | M |
| Integrate checker in existing service layer (replace inline role checks) | L |

### Phase 3 — Project-Scoped and Temporary Grants

| Task | Effort |
|------|--------|
| Write migration for `project_permission_grants`, `temp_permission_grants` | S |
| Implement resolution order in `PermissionChecker` | M |
| Wire auth_version increment on permission changes (immediate revocation) | S |
| Extend audit_logs vocabulary | XS |

### Phase 4 — Management UI

| Task | Effort |
|------|--------|
| Role policy editor screen | M |
| Employee override screen | M |
| Temporary grants screen | S |
| Project permission map screen | M |
| Audit log screen | S |

### Phase 5 — Multi-Poslovoda Support (optional, post-schema work)

| Task | Effort |
|------|--------|
| Update service layer to handle multiple poslovoda assignments per project | L |
| Update daily report form to show/filter by assignment | M |
| Update mobile navigation per assignment | M |

---

## 9. Open Business-Rule Decisions

The following questions cannot be resolved from code alone and require product/stakeholder input:

| # | Question | Current behavior | Options |
|---|----------|-----------------|---------|
| B1 | Should poslovoda be restricted to assigned projects for daily reports? | No restriction (any active project) | (a) Enforce assignment like material purchases; (b) Keep open (operational flexibility); (c) Soft-warn on form but allow |
| B2 | Should poslovoda be restricted to assigned projects for worker hours? | No restriction | Same options as B1 |
| B3 | Can multiple poslovodas be assigned to one project? | No (UNIQUE+service assumption) | (a) Allow via schema+service change; (b) Keep single-poslovoda as a business rule |
| B4 | Should radnik be able to see employee list at all? | Yes (no route guard) | (a) Block at route; (b) Allow read-only list (current de facto); (c) Allow but filter to own team |
| B5 | Should administracija be able to create R1s? | No (blocked at service) | (a) Keep block, also apply at route; (b) Allow administracija to create on behalf of others |
| B6 | Should there be per-device session revocation? | No (only password change invalidates all sessions) | (a) Add per-device refresh token revocation UI; (b) Keep current behavior |
| B7 | Who can manage the permission system (if built)? | N/A | (a) Direktor only; (b) Direktor + administracija (read/write); (c) Configurable per company |
| B8 | Should temporary permission grants have a maximum duration? | N/A | Suggest 90 days max; decision needed |
| B9 | Should inženjer have access to invoices (racuni)? | No | No change proposed but confirm this is intentional |
| B10 | Should administracija be able to approve/reject daily reports? | No (not in write/manage roles) | Confirm intentional |

---

## 10. Estimated Complexity

| Phase | Scope | Backend | Frontend | Testing | Total |
|-------|-------|---------|----------|---------|-------|
| 1A — Critical gap fixes | 5 targeted changes | 1 day | 1 day | 0.5 day | **~2.5 days** |
| 1B — Structural consistency | 4 cleanup items | 1 day | 0.5 day | 0.5 day | **~2 days** |
| 2 — Permission engine | New DB tables + Go interface | 3 days | — | 2 days | **~5 days** |
| 3 — Scoped/temp grants | Extend engine + DB | 2 days | — | 1 day | **~3 days** |
| 4 — Management UI | 5 screens | 1 day | 5 days | 1 day | **~7 days** |
| 5 — Multi-poslovoda | Service + UI changes | 3 days | 2 days | 1 day | **~6 days** |
| **Total** | | **11 days** | **8.5 days** | **6 days** | **~25.5 days** |

**Risk multipliers:**
- Business-rule decisions (section 9) unresolved: add 20% to estimate.
- Existing test coverage is thin: integration tests for permission engine add ~3 days.
- Phase 5 (multi-poslovoda) has high service-layer coupling risk; isolate behind a feature flag.

**Recommended immediate actions (this week):**
1. Fix employee route guard (C1) — 1 hour.
2. Fix `MobileBottomNav` stale URL (M3) — 30 minutes.
3. Decide B1/B2 (poslovoda project scope) — required before Phase 1A is complete.
4. Add Next.js `middleware.ts` for server-side protection (C2) — 1 day.

---

*Report generated by read-only code analysis. No application code was modified. No migrations were run. All findings are based on static inspection of route files, service files, middleware, migration files, and frontend source as of commit `4ec7409`.*

---

## 11. Deep-Dive Investigations

*Added 2026-12-14 as part of Phase 1.1 architecture refinement.*

---

### 11.1 C1 — Employee Endpoint: Full Consumer Map

#### Backend route configuration

File: `services/api/routes/employees.go`

```
employees := api.Group("/employees", authRequired)   // ← only authRequired on group
employees.GET("",    h.List)                          // ← no RequireRoles
employees.GET("/:id", h.GetByID)                     // ← no RequireRoles
employees.POST("", manageRoles, h.Create)             // manageRoles = direktor/inzenjer/administracija
employees.PUT("/:id", manageRoles, h.Update)
employees.PATCH("/:id/deactivate", manageRoles, ...)
employees.PATCH("/:id/activate",   manageRoles, ...)
employees.PATCH("/:id/reset-password", resetRoles, ...) // resetRoles = direktor/inzenjer
employees.DELETE("/:id", direktorOnly, ...)
employees.GET("/:id/assets", h.ListAssets)            // ← no RequireRoles
employees.POST("/:id/assets", manageRoles, ...)
```

All GET endpoints on this group are unguarded at the route level.

#### DTO fields exposed

**`EmployeeListItem`** (returned by `GET /employees`):

| Field | Sensitive? | Notes |
|-------|-----------|-------|
| `id` | No | UUID |
| `first_name` | Low | PII |
| `last_name` | Low | PII |
| `role` | Medium | Reveals organizational hierarchy |
| `email` | High | PII — used for login |
| `phone` | Medium | PII |
| `active` | Low | Employment status |
| `supervisor_id` | Medium | Reveals management structure |
| `created_at` | Low | Employment start indicator |

**`EmployeeDetail`** (returned by `GET /employees/:id`): same fields plus `company_id`, `supervisor` (object: id, name, role), `updated_at`.

No salary, national ID, or financial fields are in these DTOs.

#### Service-layer behavior

`services/employees.go:145` — `List`: receives `callerRole` and `callerEmpID` but applies **no filtering** based on them. All roles receive all company employees. The `callerRole`/`callerEmpID` params are present but unused.

`services/employees.go:166` — `GetByID`: enforces poslovoda restriction: `if callerRole == "poslovoda" && !poslovodaCanAccess(emp, callerEmpID)` returns `ErrForbidden`. All other roles can retrieve any employee.

#### Frontend consumers of `GET /employees`

| File | Line | Purpose | Access class |
|------|------|---------|--------------|
| `apps/web/app/dashboard/employees/page.tsx` | 35 | Employee management list (name, role, status, supervisor) | Administrative — needs full list |
| `apps/web/app/dashboard/schedule/page.tsx` | 673 | Loads all active employees for shift assignment form | Operational selector — needs id, name, role |

#### Frontend consumers of `GET /employees/:id`

| File | Line | Purpose | Access class |
|------|------|---------|--------------|
| `apps/web/app/dashboard/employees/[id]/page.tsx` | 45 | Employee detail view (all fields) | Administrative |
| `apps/web/app/dashboard/employees/[id]/edit/page.tsx` | 30 | Pre-populates edit form | Administrative |

**Other `/employees/...` paths** (documentation, inventory, analytics sub-paths) go to separate handler groups and are not affected.

#### Risk assessment

A `radnik` with network access can call `GET https://gradiliste-api.onrender.com/api/employees` and enumerate all company employees by name, role, email, phone, and supervisor. No exploit required — standard `curl` or browser fetch with a valid JWT is sufficient.

The `GET /employees/:id/assets` route is similarly unguarded, exposing each employee's assigned tools and equipment.

#### Recommended fix

**Immediate (Phase 1.1):** Add `requireRoles("direktor", "inzenjer", "administracija", "poslovoda")` to `employees.GET("")` and `employees.GET("/:id")` in `routes/employees.go`. The service-level poslovoda restriction on `GetByID` already limits what a poslovoda can see. This one-line change eliminates the radnik exposure.

**Add same guard to** `employees.GET("/:id/assets")` — same route group, same issue.

**Future (permission engine):** When the permission engine is live, replace the hardcoded role list with a `permissions:employees:list` permission check. Consider a separate `GET /employees/selector` endpoint returning only `{id, first_name, last_name, role}` for operational use cases (schedule form, assignment dropdowns) that could safely be granted to a broader set of roles.

---

### 11.2 C2 — Next.js Route Protection: Reality Check

#### What exists

- `apps/web/middleware.ts` — **does not exist** (confirmed by directory listing)
- `apps/web/next.config.js` — no redirects or header rules; rewrites are only for local development (proxying to Render)
- `apps/web/vercel.json` — does not exist (no server-side Vercel route rules)
- No server components in `apps/web/app/dashboard/` make API calls; all pages are `'use client'`

#### Token storage and flow

```
Access token:   localStorage key 'gradiliste_token'   ← client-side only, never sent to Vercel
Refresh token:  httpOnly SameSite cookie               ← sent to Render backend only (cross-origin)
Cached user:    localStorage key 'gradiliste_user'     ← decoded from /auth/me response
```

The access token is in `localStorage`, which is inaccessible to Next.js server-side rendering or Vercel edge functions. This is by design — it prevents CSRF but also means server-side route protection cannot read the token.

#### Request sequence on direct URL access

```
1. Browser → Vercel:  GET /dashboard/analytics
2. Vercel → Browser:  200 OK — static HTML shell (empty <div id="__next">) + JS bundle
3. React mounts in browser
4. useAuth() runs:
   a. Checks localStorage for access token
   b. If none → router.replace('/login') immediately
   c. If stale cached user exists → renders briefly with cached role data
   d. Calls GET /auth/me on Render backend
   e. Render backend validates JWT (including auth_version check)
   f. If 401/403 → clearAuth() + router.replace('/login')
   g. If 200 → renders with fresh role data
```

#### What an attacker actually gains

| Attack scenario | Data exposed | Assessment |
|----------------|-------------|-----------|
| No token in localStorage | Nothing — instant redirect to /login | None |
| Valid JWT for wrong role | Static HTML shell + JS bundle (< 1 second before redirect) | None — no API calls complete |
| Stolen JWT, role not authorized for page | Same — client checks role and redirects | None |
| Valid JWT, server has revoked auth_version | Brief flash of cached `user` object from localStorage (name, role) — no API data | Negligible |
| Valid JWT, authorized role | Full page renders with API data | Expected behavior |

**All API data requires a valid JWT accepted by the Render backend.** The Render backend enforces roles on every endpoint independently of the frontend. The absence of `middleware.ts` does not create a path to retrieve unauthorized API responses.

#### What is NOT protected

- The HTML/JS bundle of any page is always served (but this is public code, not sensitive)
- A user with a locally-valid cached session that has been server-revoked will see their cached `first_name` and `role` for a brief moment before `useAuth()` completes and redirects them

#### Recommendation

**Security classification: LOW.** This is a UX concern, not a data security breach path.

Adding `middleware.ts` would improve UX (eliminate the loading flash, improve SEO). However, since the access token is in `localStorage` and cannot be read server-side, the middleware cannot verify the JWT. The practical implementation is a **session indicator cookie**: on login, set an additional non-httpOnly cookie (e.g. `gradiliste_authed=1`) that middleware can read to redirect unauthenticated users server-side. The cookie carries no token or sensitive data.

Do not store the access token in a cookie to work around this — that re-introduces CSRF risk.

**Priority:** Fix C1 (actual data exposure) before C2 (cosmetic). Do not block other work on middleware.ts.

---

### 11.3 H3 — Multiple Poslovodas: Exact Constraints and Impact

#### Database schema

The `project_assignments` table has a UNIQUE constraint on `(project_id, employee_id, company_id)`. This prevents one employee from having multiple assignment rows for the same project. It does **not** prevent two different employees both having `role_on_project = 'poslovoda'` on the same project.

There is **no CHECK constraint** that limits poslovoda count per project. The schema structurally supports multiple poslovodas today.

#### Where single-poslovoda is enforced

Enforcement is entirely in service code — not the database schema.

**`services/projects.go:213` — `AssignPoslovoda`:**
```go
// Step 1: Lock all poslovoda rows for this project
s.projRepo.LockProjectForUpdate(ctx, tx, projectID, companyID)
// Step 2: Deactivate ALL current poslovoda assignments ← this enforces single-poslovoda
s.projRepo.DeactivatePoslovodaAssignments(ctx, tx, companyID, projectID)
// Step 3: Insert or reactivate the new poslovoda
s.projRepo.UpsertPoslovodaAssignment(ctx, tx, companyID, projectID, poslovodaID, callerUserID)
```

`DeactivatePoslovodaAssignments` (`repositories/projects.go:405`) runs:
```sql
UPDATE project_assignments SET active = false
WHERE project_id = $1::uuid AND company_id = $2::uuid
  AND role_on_project = 'poslovoda' AND active = true
```

**This is the sole enforcement point.** Removing or conditionalizing this call enables multi-poslovoda without any schema change.

#### Existing multi-poslovoda resilience in SQL

The codebase already anticipates and handles the case of multiple active poslovoda rows:

**`repositories/projects.go:75-91`** — `poslovodaIDSubquery` and `poslovodaNameSubquery`:
```sql
SELECT pa.employee_id::text FROM project_assignments pa
WHERE pa.project_id = p.id AND pa.role_on_project = 'poslovoda' AND pa.active = true
ORDER BY pa.updated_at DESC, pa.id DESC
LIMIT 1
```
Both use `LIMIT 1 ORDER BY updated_at DESC` — designed for safe operation with multiple rows.

**`repositories/projects.go:656-676`** — `GetArchiveSummary` already queries all poslovodas as a list, not a single row.

**`repositories/schedule_repository.go`** — no references to `poslovoda` or `project_assignments`; schedule is unaffected.

#### Impact by module

| Module | Impact of multi-poslovoda | Risk |
|--------|--------------------------|------|
| Project list/detail | Shows `primary_poslovoda` (LIMIT 1) — others invisible | Low — display only; no data loss |
| Project assignment UI | Shows single assignment form — needs update | Medium — UI work required |
| `AssignPoslovoda` service | Deactivates all before inserting — must change | Low — single function |
| Daily reports `Create` | No assignment check — will work naturally | Low |
| Daily reports `GetFormData` | Workers fetched by supervisor relationship, not project | Low — unaffected |
| Worker hours `Submit` | No assignment check — will work naturally | Low |
| Schedule | No poslovoda references | None |
| Material purchases | Uses `IsProjectAssigned` for poslovoda — works per-poslovoda | Low — works as-is |
| Notifications | No dedicated notification service found in codebase | None |
| Employee offboarding | `employees.go:341` queries daily reports by `poslovoda_id = $1` for hard-delete check — works with any count | None |
| Archive summary | Already queries multiple poslovodas as a list | None |

#### Schema migration required?

**No.** The database already supports multiple poslovodas. Only service and frontend changes are needed.

#### Required service/repository changes

1. `services/projects.go:213` — Remove or feature-flag the `DeactivatePoslovodaAssignments` call in `AssignPoslovoda`
2. Frontend `apps/web/app/dashboard/projects/[id]/page.tsx` — Update assignment UI to show/manage a list of poslovodas instead of one
3. API `PATCH /projects/:id/assign-poslovoda` — Optionally change semantics (add vs replace), or add `POST /projects/:id/poslovode` and `DELETE /projects/:id/poslovode/:emp_id`
4. Daily report project dropdown — With assignment enforcement (B1), must fetch projects where caller is in any of the multiple poslovoda rows

#### Conclusion

Multi-poslovoda support is a **service-layer change, not a migration**. The changes are localized and low-risk. The main effort is UI work and updating the assignment API semantics. Suggested rollout: behind a `MULTI_POSLOVODA_ENABLED` feature flag.

---

*Deep-dive section added 2026-12-14. No application code was modified.*
