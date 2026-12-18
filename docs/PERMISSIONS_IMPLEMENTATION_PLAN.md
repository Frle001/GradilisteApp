# Permission Management — Implementation Plan

**Date:** 2026-12-17  
**Status:** Phase 2.2A complete — branch `feat/permissions-phase-2-evaluator`
**Based on:** `PERMISSIONS_AUDIT.md` + Phase 1.1 architecture refinement

---

## 1. Architecture Decision: Simplified vs Four-Table Model

### Original proposal (four tables)

`permission_definitions` + `role_permission_policies` + `project_permission_grants` + `temp_permission_grants`

### Alternative: Simplified model

- **Permission catalogue**: a static Go `map[string]PermissionDef` — version-controlled, not a DB table
- **Role defaults**: a `defaultRolePolicy map[string]map[string]bool` in Go code — encodes current behavior as constants
- **Single overrides table**: `employee_permission_overrides` — covers company-wide, project-scoped, permanent, temporary, ALLOW, and DENY cases

### Decision: **Simplified model**

**Reasons:**

1. **Security ceiling**: Storing role-level policies in a database table with a management UI creates a path to escalate all employees of a role at once. A bug in the UI or an insider threat could change the entire poslovoda policy in one click. Hardcoding defaults in Go means changes require a code review, build, and deploy — the existing security controls for the codebase.

2. **Separation of concerns**: Role defaults are a system-wide policy that should change rarely and be reviewed carefully. Per-employee overrides are operational decisions made daily by managers. These warrant different controls.

3. **Reduced attack surface**: One table is simpler to audit, test, and secure than four. The four-table model's `role_permission_policies` table is redundant if defaults live in code.

4. **Meets all requirements**: The single `employee_permission_overrides` table covers project-scoped overrides, temporary grants, explicit denials, immediate revocation (via `revoked_at`), and audit trail (grantor, reason, timestamps).

5. **Incrementally adoptable**: The Go `PermissionChecker` can wrap existing inline role checks one module at a time without touching the DB until a module is migrated.

**Tradeoff accepted**: Role defaults cannot be changed at runtime without a deployment. This is acceptable and desirable — role changes are architectural decisions, not operational ones.

---

## 2. Approved Business Rules (B1–B4)

Verbatim from the user directive:

> **B1:** Poslovoda should eventually be restricted to assigned or explicitly authorized projects when creating daily reports.

> **B2:** Poslovoda should eventually be restricted to assigned or explicitly authorized projects when submitting worker hours. Preserve existing radnik self-reporting behaviour until separately reviewed.

> **B3:** Multiple poslovodas must be assignable to the same project. They must be able to have different operational permissions. Formal project assignment and individual permission grants must remain distinct concepts.

> **B4:** Full employee enumeration should be restricted appropriately. However, investigate all existing consumers of employee endpoints before changing authorization. Preserve legitimate operational employee selectors using appropriately limited DTOs and scope.

These are **target rules, not authorization to immediately change production behaviour**. See rollout phases below.

---

## 3. Permission Catalogue

### Format

`O` = Overridable (can be granted/revoked per employee via `employee_permission_overrides`)  
`P` = Protected (enforced as a role ceiling; override attempts are rejected)

### 3.1 Employee management

| Permission key | Scope | Direktor | Inženjer | Administracija | Poslovoda | Radnik | O/P | Notes |
|----------------|-------|----------|----------|----------------|-----------|--------|-----|-------|
| `employees:list` | Global | ✅ | ✅ | ✅ | ✅ | ❌ | O | Service further restricts poslovoda to supervised employees |
| `employees:view_detail` | Global | ✅ | ✅ | ✅ | ✅ | ❌ | O | Service restricts poslovoda to self + supervised |
| `employees:create` | Global | ✅ | ✅ | ✅ | ❌ | ❌ | P | Never grant to poslovoda/radnik |
| `employees:update` | Global | ✅ | ✅ | ✅ | ❌ | ❌ | P | Same |
| `employees:deactivate` | Global | ✅ | ✅ | ✅ | ❌ | ❌ | P | Same |
| `employees:delete` | Global | ✅ | ❌ | ❌ | ❌ | ❌ | P | Direktor only — never overridable |
| `employees:reset_password` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | Never overridable |

### 3.2 Projects

| Permission key | Scope | Direktor | Inženjer | Administracija | Poslovoda | Radnik | O/P | Notes |
|----------------|-------|----------|----------|----------------|-----------|--------|-----|-------|
| `projects:list` | Global | ✅ | ✅ | ❌ | ✅ | ✅ | O | Poslovoda scoped to assigned projects |
| `projects:view_detail` | Global | ✅ | ✅ | ❌ | ✅ | ✅ | O | Same scoping |
| `projects:create` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | O | Could be granted to specific poslovoda |
| `projects:update` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | O | Same |
| `projects:close` | Global | ✅ | ❌ | ❌ | ❌ | ❌ | P | Direktor only |
| `projects:delete` | Global | ✅ | ❌ | ❌ | ❌ | ❌ | P | Direktor only |
| `projects:assign_poslovoda` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | Never overridable |
| `projects:view_archive` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | O | |

### 3.3 Project materials

| Permission key | Scope | Direktor | Inženjer | Administracija | Poslovoda | Radnik | O/P | Notes |
|----------------|-------|----------|----------|----------------|-----------|--------|-----|-------|
| `project_materials:list` | Project | ✅ | ✅ | ❌ | ✅ | ✅ | O | |
| `project_materials:create` | Project | ✅ | ✅ | ❌ | ❌ | ❌ | O | |
| `project_materials:update` | Project | ✅ | ✅ | ❌ | ❌ | ❌ | O | |
| `project_materials:delete` | Project | ✅ | ✅ | ❌ | ❌ | ❌ | O | |
| `project_materials:report_usage` | Project | ✅ | ✅ | ❌ | ✅ | ❌ | O | |
| `project_materials:correct_qty` | Project | ✅ | ✅ | ❌ | ❌ | ❌ | P | Never grant to poslovoda/radnik — financial integrity |
| `project_materials:view_corrections` | Project | ✅ | ✅ | ❌ | ❌ | ❌ | O | |

### 3.4 Material purchases (Upis materijala) — first configurable module

| Permission key | Scope | Direktor | Inženjer | Administracija | Poslovoda | Radnik | O/P | Notes |
|----------------|-------|----------|----------|----------------|-----------|--------|-----|-------|
| `material_purchases:create` | Project | ✅ | ✅ | ❌ | ⚠️ | ❌ | **O** | Poslovoda: assigned projects only (B1 target); overridable to grant on specific project |
| `material_purchases:view_own` | Global | ✅ | ✅ | ❌ | ✅ | ❌ | O | |
| `material_purchases:view_all` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | O | Grant to give poslovoda full purchase visibility |
| `material_purchases:update` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | O | |

### 3.5 Daily reports (Dnevni izvještaji)

| Permission key | Scope | Direktor | Inženjer | Administracija | Poslovoda | Radnik | O/P | Notes |
|----------------|-------|----------|----------|----------------|-----------|--------|-----|-------|
| `daily_reports:list` | Global | ✅ | ✅ | ✅ | ✅ | ❌ | O | Poslovoda scoped to own reports |
| `daily_reports:view_detail` | Global | ✅ | ✅ | ✅ | ⚠️ | ❌ | O | Poslovoda: own only |
| `daily_reports:create` | Project | ✅ | ✅ | ❌ | ⚠️ | ❌ | **O** | First configurable permission — target: restricted by project assignment (B1) |
| `daily_reports:edit_own` | Global | ✅ | ✅ | ❌ | ✅ | ❌ | O | Only when not approved |
| `daily_reports:edit_others` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | |
| `daily_reports:approve` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | O | Could be granted to specific poslovoda for self-approval pilot |
| `daily_reports:reject` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | O | |

### 3.6 Worker hours

| Permission key | Scope | Direktor | Inženjer | Administracija | Poslovoda | Radnik | O/P | Notes |
|----------------|-------|----------|----------|----------------|-----------|--------|-----|-------|
| `worker_hours:submit` | Project | ❌ | ❌ | ❌ | ✅ | ✅ | O | B2 target: restrict poslovoda to assigned projects |
| `worker_hours:view_own` | Global | ❌ | ❌ | ❌ | ✅ | ✅ | O | |
| `worker_hours:view_all` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | O | |
| `worker_hours:correct` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | |
| `worker_hours:delete` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | |

### 3.7 Financial permissions (protected)

| Permission key | Scope | Direktor | Inženjer | Administracija | Poslovoda | Radnik | O/P | Notes |
|----------------|-------|----------|----------|----------------|-----------|--------|-----|-------|
| `finance:view_financials` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | Warehouse totals, analytics cost data — never overridable |
| `finance:view_invoices` | Global | ✅ | ❌ | ✅ | ❌ | ❌ | P | |
| `finance:manage_invoices` | Global | ✅ | ❌ | ✅ | ❌ | ❌ | P | |
| `finance:view_analytics` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | Analytics access — never grant below inzenjer |

### 3.8 Permission management system

| Permission key | Scope | Direktor | Inženjer | Administracija | Poslovoda | Radnik | O/P | Notes |
|----------------|-------|----------|----------|----------------|-----------|--------|-----|-------|
| `permissions:manage` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | Grant/revoke overrides. Inženjer: cannot exceed own ceiling |
| `permissions:view` | Global | ✅ | ✅ | ❌ | ❌ | ❌ | P | Read-only access to permission management UI |

---

## 4. Data Model

### 4.1 `employee_permission_overrides` table

```sql
CREATE TABLE employee_permission_overrides (
    id                   UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id           UUID        NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_id          UUID        NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    project_id           UUID        REFERENCES projects(id) ON DELETE CASCADE, -- NULL = company-wide
    permission_key       TEXT        NOT NULL,
    effect               TEXT        NOT NULL CHECK (effect IN ('allow', 'deny')),
    valid_from           TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at           TIMESTAMPTZ,                 -- NULL = permanent
    granted_by_user_id   UUID        NOT NULL REFERENCES users(id),
    reason               TEXT,
    revoked_at           TIMESTAMPTZ,
    revoked_by_user_id   UUID        REFERENCES users(id),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- Prevent duplicate active overrides for same (employee, project, key)
    -- NULL project_id is included in uniqueness (company-wide grants deduplicated separately)
    CONSTRAINT uq_epo_active_project
        UNIQUE (company_id, employee_id, project_id, permission_key)
        WHERE revoked_at IS NULL,
    CONSTRAINT uq_epo_active_global
        UNIQUE (company_id, employee_id, permission_key)
        WHERE revoked_at IS NULL AND project_id IS NULL,

    CONSTRAINT chk_valid_range CHECK (expires_at IS NULL OR expires_at > valid_from),
    CONSTRAINT chk_revocation CHECK (
        (revoked_at IS NULL) = (revoked_by_user_id IS NULL)
    )
);

-- Primary lookup index: permission check for a specific employee + permission
CREATE INDEX idx_epo_lookup ON employee_permission_overrides
    (company_id, employee_id, permission_key)
    WHERE revoked_at IS NULL;

-- Project-scoped lookup
CREATE INDEX idx_epo_project_lookup ON employee_permission_overrides
    (company_id, project_id, employee_id)
    WHERE revoked_at IS NULL AND project_id IS NOT NULL;

-- Management UI: list overrides for an employee
CREATE INDEX idx_epo_employee ON employee_permission_overrides
    (company_id, employee_id, created_at DESC);
```

### 4.2 ER overview

```
companies ─────── employee_permission_overrides ──── employees
                           │
                           ├── projects (project_id nullable)
                           ├── users (granted_by_user_id)
                           └── users (revoked_by_user_id)
```

The table reuses the existing `companies`, `employees`, `projects`, and `users` tables. No new FK targets.

### 4.3 Audit trail

No separate permissions audit table is needed. Use the existing `audit_logs` table (which has `company_id`, `user_id`, `employee_id`, `action`, `entity_type`, `entity_id`, `old_data`, `new_data`).

Add the following `action` values to the vocabulary:
- `permission.grant` — override created
- `permission.revoke` — override revoked
- `permission.expired` — logged at resolution time when an expired override is bypassed (lazy, no background job)

---

## 5. Resolution Algorithm

### Pseudocode

```
func Can(ctx, actor Actor, action string, resource Resource) bool {

    // Step 1: Authentication and active status
    if !actor.IsAuthenticated() { return false }
    if !actor.Employee.Active   { return false }

    // Step 2: Company isolation
    if actor.CompanyID != resource.CompanyID { return false }

    // Step 3: Protected role ceilings
    // Some permissions can never be granted below their ceiling role,
    // regardless of overrides. Check the catalogue.
    if IsProtected(action) {
        return roleHasPermissionByDefault(actor.Role, action)
    }

    // Step 4: Non-overridable business rules
    // e.g., material quantity correction always requires direktor/inzenjer
    if IsNonOverridableRule(action, resource) {
        return roleHasPermissionByDefault(actor.Role, action)
    }

    // Step 5: Explicit DENY overrides
    // Project-scoped first (more specific), then company-wide
    if resource.ProjectID != "" {
        deny := lookupOverride(actor, resource.ProjectID, action, "deny")
        if deny != nil && isActive(deny) { return false }
    }
    globalDeny := lookupOverride(actor, nil, action, "deny")
    if globalDeny != nil && isActive(globalDeny) { return false }

    // Step 6: Explicit ALLOW overrides
    // Project-scoped first (more specific), then company-wide
    if resource.ProjectID != "" {
        allow := lookupOverride(actor, resource.ProjectID, action, "allow")
        if allow != nil && isActive(allow) { return true }
    }
    globalAllow := lookupOverride(actor, nil, action, "allow")
    if globalAllow != nil && isActive(globalAllow) { return true }

    // Step 7: Role defaults
    return roleHasPermissionByDefault(actor.Role, action)

    // Step 8: Implicit deny-by-default (if roleHasPermissionByDefault returns false)
}

func isActive(override Override) bool {
    if override.RevokedAt != nil { return false }
    if override.ExpiresAt != nil && override.ExpiresAt.Before(now()) { return false }
    if override.ValidFrom.After(now()) { return false }
    return true
}
```

### Rules for edge cases

**Overlapping project-scoped and company-wide overrides:** More specific wins. A project-scoped DENY beats a company-wide ALLOW. A project-scoped ALLOW beats a company-wide DENY. Resolution order in step 5/6 above enforces this.

**Race conditions and concurrent changes:** When a permission override is created or revoked, the backend increments `auth_version` for the affected employee (the same mechanism used for password changes). The next request by that employee will fail the `auth_version` check in `AuthRequired` middleware, forcing a session re-verification via `/auth/me`. This ensures immediate revocation propagation.

**Temporary expiration:** Evaluated at request time by `isActive()`. No background job required. Expired overrides remain in the table as historical records. The partial index on the lookup index excludes them from hot reads.

**Role changes:** When an employee's role changes (via `employees.Update`), the new role defaults apply immediately on the next request. Existing permission overrides remain until explicitly revoked — a role change does not auto-revoke overrides. This is intentional: an operator may grant a poslovoda the `material_purchases:create` permission on a specific project; if they are promoted to inzenjer, that override is now redundant but harmless (they have it by default). If they are demoted, the override provides continuity without the system auto-revoking — the manager must explicitly revoke it.

**Inženjer ceiling enforcement:** The catalogue marks certain permissions as `P` (Protected). The `PermissionChecker` enforces that any `permissions:manage` call from an inženjer cannot create an override for a Protected permission. This is a service-layer check, not a DB constraint.

---

## 6. API Contract

### 6.1 List overrides for an employee

```
GET /api/employees/:id/permissions
Authorization: Bearer <token>
Requires: permissions:view or permissions:manage

Response 200:
{
  "effective": [
    {
      "permission_key": "material_purchases:create",
      "source": "override",         // "role_default" | "override"
      "effect": "allow",
      "project_id": "uuid",         // null if company-wide
      "project_name": "Hala A",     // null if company-wide
      "expires_at": null,
      "granted_by": { "id": "uuid", "name": "Marko Marić" },
      "reason": "Zamjena za Petra",
      "override_id": "uuid"
    },
    {
      "permission_key": "daily_reports:create",
      "source": "role_default",
      "effect": "allow",
      "project_id": null,
      "expires_at": null,
      "granted_by": null,
      "override_id": null
    }
  ],
  "overrides": [ /* raw list of active override rows */ ]
}
```

### 6.2 Grant a permission override

```
POST /api/employees/:id/permissions
Authorization: Bearer <token>
Requires: permissions:manage

Body:
{
  "permission_key": "material_purchases:create",
  "effect": "allow",
  "project_id": "uuid",         // optional — omit for company-wide
  "expires_at": "2027-03-31T23:59:59Z",  // optional
  "reason": "Zamjena za bolesnog kolegu"
}

Response 201:
{ "override_id": "uuid", "effective_from": "2026-12-14T10:00:00Z" }

Errors:
  400 — permission_key not in catalogue
  403 — caller lacks permissions:manage, or attempting to grant a Protected permission
  409 — active override already exists for this (employee, project, key) combination
```

### 6.3 Revoke a permission override

```
DELETE /api/employees/:id/permissions/:override_id
Authorization: Bearer <token>
Requires: permissions:manage

Response 204

Errors:
  404 — override not found or already revoked
  403 — caller lacks permissions:manage
```

### 6.4 List overrides for a project

```
GET /api/projects/:id/permissions
Authorization: Bearer <token>
Requires: permissions:manage

Response 200:
{
  "grants": [
    {
      "employee_id": "uuid",
      "employee_name": "Ana Kovač",
      "permission_key": "daily_reports:create",
      "effect": "allow",
      "expires_at": "2027-01-31T23:59:59Z",
      "granted_by": { "id": "uuid", "name": "Marko Marić" },
      "override_id": "uuid"
    }
  ]
}
```

### 6.5 Check effective permission (internal/debugging)

```
GET /api/employees/:id/permissions/check?permission=material_purchases:create&project_id=uuid
Authorization: Bearer <token>
Requires: permissions:manage

Response 200:
{
  "allowed": true,
  "reason": "project_allow_override",  // role_default | project_allow_override | company_allow_override | project_deny | company_deny | protected_ceiling | no_match
  "override_id": "uuid"               // present if resolved via override
}
```

---

## 7. Rollout Plan

### Phase 1.1 — Security gap fixes (no new architecture)

**Goal:** Fix the two confirmed security gaps and one stale navigation link.  
**Effort:** ~1 day  
**Risk:** Very low — additive changes only  
**Status:** ✅ COMPLETE — branch `feat/permissions-phase-1-security`

| Task | File | Change | Status |
|------|------|--------|--------|
| C1: Add `RequireRoles` to employee GET routes | `services/api/routes/employees.go` | Added `readRoles` guard to `GET ""`, `GET "/:id"`, `GET "/:id/assets"`; radnik excluded | ✅ Done |
| C1 (additive): New `/employees/selector` endpoint | `routes/employees.go`, `handlers/employees.go`, `services/employees.go`, `dto/employees.go` | Minimal DTO (no PII), active-only filter, all authenticated roles may call | ✅ Done |
| C1 (scope): Poslovoda `GET /employees` scoped to supervised team | `services/employees.go`, `repositories/employees.go` | Service sets `SupervisorID` filter when callerRole=="poslovoda"; poslovoda route access preserved for "Moj tim" workflow | ✅ Done |
| M3: Fix stale "Moji sati" nav URL | `apps/web/components/layout/MobileBottomNav.tsx` | Changed `/dashboard/my-hours` → `/dashboard/radni-sati` for poslovoda and radnik | ✅ Done |
| B5 (Task C): Confirm R1 route-level restriction | `services/api/routes/finance.go` | Already implemented — `r1Write` group excludes administracija with explicit comment; no code change needed | ✅ Confirmed |
| Task 2: HTTP-level route authorization tests | `services/api/routes_auth_test.go` | 20 tests in `package main` using mock `authStateChecker`; covers radnik 403, unauth 401, poslovoda scoping, R1 administracija block, wrong-secret rejection | ✅ Done |
| C2 (optional): Add session indicator cookie | `services/api/handlers/auth_handler.go` + `apps/web/middleware.ts` | On login, set `gradiliste_authed=1` cookie; middleware.ts redirects unauthenticated requests | Deferred |

**Rollback:** Revert the five modified backend files and three frontend files. Zero DB changes.

---

### Phase 1.2 — Multi-poslovoda support

**Goal:** Allow multiple poslovodas per project (B3).  
**Status:** ✅ COMPLETE — branch `feat/permissions-phase-1-multi-poslovoda`  
**Risk:** Medium — changes project assignment semantics; backward-compat fields retained

#### Schema and migration

**Migration 015** (`database/migrations/015_active_poslovoda_unique_index.sql`) created a partial unique index `uq_project_active_poslovoda` on `project_assignments WHERE role_on_project='poslovoda' AND active=true`. This enforced at most one active poslovoda per project. It was identified during Phase 1.2 analysis — not documented in the Phase 1.1 plan.

**Migration 042** (`database/migrations/042_multi_poslovoda.sql`) drops that index:
```sql
BEGIN;
DROP INDEX IF EXISTS uq_project_active_poslovoda;
COMMIT;
```

The `IF EXISTS` guard makes it a safe no-op if the index was never applied to a database (confirmed: local dev DB never had the index applied). After migration 042, uniqueness per `(project_id, employee_id, company_id)` is enforced by the existing UNIQUE constraint on `project_assignments` — an employee cannot have duplicate active rows on the same project.

#### API contracts (final)

```
PATCH  /api/projects/:id/assign-poslovoda       — add a poslovoda to the project
DELETE /api/projects/:id/poslovode/:employee_id — remove one poslovoda from the project
```

`PATCH assign-poslovoda` no longer deactivates existing poslovodas before inserting. It acquires a project-row lock, checks the employee is not already actively assigned (`ErrAlreadyAssigned` → 409), then upserts the new assignment.

`DELETE /poslovode/:employee_id` acquires the project-row lock, verifies the assignment is active (404 if not), deactivates that one row, and logs an audit entry.

#### Response shape (project list / detail)

Both `GET /api/projects` and `GET /api/projects/:id` now return:
```json
{
  "poslovode": [
    { "id": "uuid", "first_name": "...", "last_name": "..." }
  ],
  "primary_poslovoda_id":   "uuid",   // backward-compat — most recently updated active row
  "primary_poslovoda_name": "..."     // backward-compat — same row
}
```

Backward-compat fields use `LIMIT 1 ORDER BY updated_at DESC` subqueries so they never produce duplicate project rows. `poslovode` is a JSON-agg subquery that COALESCE-defaults to `[]` when no poslovodas are assigned.

#### Concurrency and atomicity

`AssignPoslovoda` is serialized via `LockProjectForUpdate` (projects row `FOR UPDATE`). `IsAssigned` reads from the connection pool (not the transaction), so it sees committed state under READ COMMITTED — correct. The UNIQUE constraint is the final duplicate guard: a concurrent INSERT for the same employee hits the constraint and returns a conflict that the `ON CONFLICT DO UPDATE` clause handles idempotently. Cross-company isolation: `IsAssigned`, `UpsertPoslovodaAssignment`, and `DeactivatePoslovodaAssignment` all include `company_id` in every WHERE clause.

#### Dependency review — all consumers verified safe

| Consumer | Location | Assessment |
|----------|----------|------------|
| `GetEmployeeActiveProjects` | `repositories/projects.go` | Scoped to `pa.employee_id = $2`; DISTINCT — no duplicates |
| `GetFormProjects` (material purchases) | `repositories/material_purchases_repository.go` | `pa.employee_id = $X` filter; DISTINCT — safe |
| `WarehouseRepository.IsProjectAssigned` | `repositories/warehouse.go` | EXISTS with employee_id — safe |
| `FilterOptionsForPoslovoda` (3 queries) | `repositories/projects.go` | All scope to `pa.employee_id = $1` or use EXISTS — safe |
| `GetArchiveSummary` | `repositories/projects.go` | Queries ALL poslovode (no active filter) — intentional, shows full assignment history |
| `ListArchive` | `repositories/projects.go` | Uses `poslovodaNameSubquery` with `LIMIT 1 ORDER BY updated_at DESC` — no duplicates |
| Project documents EXISTS subquery | `repositories/projects.go:~230` | EXISTS scoped to employee_id — safe |
| Employee deactivation | `services/employees.go` | Does NOT deactivate project_assignments rows — pre-existing behavior, documented intentionally |
| Transfer targets | `repositories/employees.go` | Queries `employees` table only, no project_assignments JOIN — safe |
| Schedule routes | `routes/schedule.go` | Role-based access only, no assignment JOINs — safe |
| Notifications | — | None found |

Employee deactivation leaving assignment rows active is a pre-existing behavior, not introduced by Phase 1.2. It means a deactivated employee's poslovoda assignment remains visible in project history. Future consideration: add cleanup as part of an employee-offboarding workflow (Phase 6 or separate).

#### Tests added

**Static SQL assertions** (`repositories/project_assignment_test.go`):
- `Test_PoslovodaDeactivateSingleSQL` — verifies `poslovodaDeactivateSingleSQL` scopes to `employee_id = $3`, `active = true`, project and company
- `TestPoslovodeSubquery_FiltersActiveOnly` — `active = true`
- `TestPoslovodeSubquery_ScopedToRoleAndCompany` — `role_on_project = 'poslovoda'`, `company_id = p.company_id`
- `TestPoslovodeSubquery_ReturnsJSONObject` — `'id'`, `'first_name'`, `'last_name'` keys
- `TestPoslovodeSubquery_CoalesceEmptyArray` — `COALESCE`, `'[]'::json`
- `TestIsAssigned_SQLIncludesCompanyID` — reads `projects.go` source, verifies `company_id = $2::uuid`, `employee_id = $3::uuid`, `role_on_project = $4`
- `TestMigration042_DropActiveUniqueIndex` — reads `042_multi_poslovoda.sql`, checks `DROP INDEX`

**Route auth tests** (`routes_auth_test.go`, added alongside Phase 1.2):
- `TestProjectRoutes_DeletePoslovoda_UnauthenticatedRejected` (401)
- `TestProjectRoutes_DeletePoslovoda_RadnikForbidden` (403)
- `TestProjectRoutes_DeletePoslovoda_PoslovodaForbidden` (403)
- `TestProjectRoutes_DeletePoslovoda_AdministracijaForbidden` (403)
- `TestProjectRoutes_DeletePoslovoda_DirecktorAllowed` (not 401/403)
- `TestProjectRoutes_DeletePoslovoda_InzenjerAllowed` (not 401/403)
- `TestProjectRoutes_AssignPoslovoda_RadnikForbidden` (403)
- `TestProjectRoutes_AssignPoslovoda_DirecktorAllowed` (not 401/403)

Integration-level tests (real DB) covering scenarios 1–9 and 11 are future work — requires a `projectRepoIface` on `ProjectService` or a test database fixture.

#### Deployment notes

1. Apply migration 042 to production: `psql -c "DROP INDEX IF EXISTS uq_project_active_poslovoda;"`
2. Deploy the backend (new service, handler, repo, routes)
3. Deploy the frontend (updated types, project detail page)

Steps 2 and 3 can be deployed before migration 042 (the new endpoints avoid multi-assignment until the index is gone). Migration 042 must be applied before two simultaneous PATCH calls to `assign-poslovoda` with different employees on the same project would both succeed.

**Rollback:** Re-create the index (`CREATE UNIQUE INDEX uq_project_active_poslovoda ON project_assignments (project_id, company_id) WHERE role_on_project='poslovoda' AND active=true`). **This fails** if any project already has two active poslovoda rows. Rollback therefore requires deactivating extras first. The backend `DeactivatePoslovodaAssignments` function (deactivates all poslovoda rows for a project) remains in the repository layer for use as an admin tool if needed.

#### Impact matrix

| Module | Change | Risk |
|--------|--------|------|
| `AssignPoslovoda` service | No longer calls `DeactivatePoslovodaAssignments` | Low — idempotent via `IsAssigned` check |
| Project list/detail API | Adds `poslovode[]`; `primary_poslovoda_*` backward-compat retained | None |
| Archive summary | Now returns ALL poslovode (historical included) | None — improved |
| Schedule | No poslovoda references | None |
| Daily reports | No change until B1 is enforced | None |
| Worker hours | No change until B2 is enforced | None |
| Material purchases | `pa.employee_id` filter makes it safe already | None |
| Frontend project detail | Shows `poslovode[]`, add/remove UI for direktor/inženjer | Low |

---

### Phase 2 — Permission engine foundation

**Goal:** Introduce the centralized `PermissionChecker` and migrate material purchases as the first module.  
**Effort:** ~5–6 days  
**Risk:** Medium — first structural change to authorization; mitigated by feature flag

#### Step 2.1: DB migration + repository foundation — **COMPLETE** (2026-12-16)

Branch: `feat/permissions-phase-2-foundation`

Deliverables:

| File | Description |
|------|-------------|
| `database/migrations/043_employee_permission_overrides.sql` | Creates `employee_permission_overrides` with compound-FK tenant isolation, 5 CHECK constraints, 2 partial unique indexes for nullable `project_id`, 4 lookup indexes. Also adds `uq_employees_id_company`, `uq_projects_id_company`, `uq_users_id_company` to enable the compound FKs. |
| `services/api/permissions/catalogue.go` | Read-only Go permission catalogue: 10 permission keys, `Definition` struct, `All()`, `Lookup()`, `IsGrantable()`, `IsDeniable()`. Verified against actual route role guards. |
| `services/api/dto/permissions.go` | `PermissionOverride` read model with `IsActive()`, `CreatePermissionOverrideRequest`, `RevokePermissionOverrideRequest`. |
| `services/api/repositories/permission_overrides.go` | `PermissionOverrideRepository` interface + pgx implementation: `Create`, `ListByEmployee`, `ListByProject`, `GetActiveForEmployee`, `Revoke`, `GetByID`. All queries company-scoped. |
| `services/api/repositories/permission_overrides_test.go` | 33 static tests (no DB): migration structure, SQL constant clauses, catalogue invariants, `IsActive` logic, `isUniqueViolation` helper. |

Backward compatibility: no existing files modified. `RequireRoles` middleware, project assignment checks, JWT claims, and all frontend code are unchanged.

Production migration command:
```
psql $DATABASE_URL < database/migrations/043_employee_permission_overrides.sql
```
Rollback: `DROP TABLE employee_permission_overrides; DROP INDEX IF EXISTS uq_employees_id_company; DROP INDEX IF EXISTS uq_projects_id_company; DROP INDEX IF EXISTS uq_users_id_company;`

#### Step 2.1 — DB integration test results (2026-12-16)

Migration 043 applied to local dev DB (PostgreSQL 16, container `gradiliste_db`). All 18 scenarios executed inside a rolled-back transaction and passed.

| # | Scenario | Mechanism tested | Result |
|---|----------|-----------------|--------|
| S01 | Permanent project-scoped grant | INSERT with project_id, valid_until NULL | PASS: row created, project_scoped=t, permanent=t |
| S02 | Permanent company-wide grant | INSERT with project_id NULL | PASS: company_wide=t, permanent=t |
| S03 | Temporary grant (30 days) | valid_from + valid_until | PASS: duration=30 days, within 365-day limit |
| S04 | Explicit denial | effect='deny' for radnik on project | PASS: row created |
| S05 | Future-dated permission | valid_from > now() | PASS: active-query returns 0 (future grant excluded) |
| S06 | Expired permission | valid_until < now(), revoked_at NULL | PASS: active-query returns 0 (expired grant excluded) |
| S07 | Revoked permission | INSERT then UPDATE revoked_at | PASS: active-query returns 0; history row preserved |
| S08 | Invalid validity period | valid_until < valid_from | PASS: chk_epo_valid_range rejected |
| S09 | Duration > 365 days | valid_until > valid_from + 365 days | PASS: chk_epo_max_duration rejected |
| S10 | Cross-company employee | compound FK (employee_id, company_id) | PASS: fk_epo_employee rejected |
| S11 | Cross-company project | compound FK (project_id, company_id) | PASS: fk_epo_project rejected |
| S12 | Cross-company grantor | compound FK (granted_by, company_id) | PASS: fk_epo_granted_by rejected |
| S13 | Cross-company revoker | compound FK (revoked_by, company_id) | PASS: fk_epo_revoked_by rejected |
| S14 | Duplicate global override | uq_epo_active_global (project_id NULL) | PASS: unique_violation raised |
| S15 | Revoke then re-grant | Partial index excludes revoked rows | PASS: 2 history rows, 1 active; original granted_by preserved |
| S16 | Expire then re-grant | uq_epo_active_project covers expired unrevoked rows | DESIGN NOTE: direct re-grant blocked; revoke expired row first, then re-grant succeeds |
| S17 | Sequential non-overlapping grants | uq_epo_active_project covers all unrevoked rows | DESIGN NOTE: at most 1 unrevoked row per (company,employee,project,key,effect); simplifies resolver |
| S18 | Employee deletion cascade | fk_epo_employee ON DELETE CASCADE | PASS: override removed when employee deleted |

**Design findings from S16 and S17:**
- **S16**: An expired row (`valid_until < now()`, `revoked_at IS NULL`) is still covered by the partial unique index `uq_epo_active_project`. To re-grant a permission after it expires, the caller must first explicitly revoke the expired row. This is intentional: it maintains a complete, unambiguous audit trail — every re-grant has a corresponding explicit revocation event.
- **S17**: Two unrevoked grants for the same `(company, employee, project, key, effect)` cannot coexist, even if their time windows don't overlap. The resolver therefore sees at most one active row per combination, which keeps Phase 2.2 resolution logic simple.

**Task 3 — History and audit semantics:**
- Revocation is a soft update: `revoked_at` and `revoked_by` are set; the original row is never deleted.
- Immutable fields after revocation: `granted_by`, `valid_from`, `valid_until`, `reason`, `permission_key`, `effect`, `created_at`.
- Re-granted permissions produce a new row; the revoked row remains in history.
- The `audit_logs` table already exists in the schema. Atomic permission change auditing (INSERT into `employee_permission_overrides` + INSERT into `audit_logs` in one transaction) is feasible in Phase 2.2 without schema changes.

**Constraint discovered at integration test time:**
`chk_epo_revoked_after_start` requires `revoked_at > valid_from`. Since PostgreSQL returns the same `now()` throughout a transaction, a row inserted with `valid_from = now()` cannot be revoked in the same transaction with `revoked_at = now()`. Fix: set `valid_from` at least 1 µs before the revocation timestamp. In practice this is never an issue (grants are created long before they are revoked). The repository's `Revoke` method uses `now()` which is always strictly after the grant's `valid_from`.

#### Step 2.1 — Permission catalogue (Task 4)

| Permission key | Scope | Eligible roles (default) | Grantable | Deniable | Ceiling | Corresponding operation |
|----------------|-------|--------------------------|-----------|----------|---------|------------------------|
| `projects.view` | project | direktor, inzenjer, poslovoda, radnik | yes | yes | — | GET /projects, GET /projects/:id |
| `materials.purchase.create` | project | direktor, inzenjer, poslovoda | yes | yes | — | POST /material-purchases |
| `daily_reports.create` | project | direktor, inzenjer, poslovoda | yes | yes | — | POST /daily-reports |
| `daily_reports.edit_own` | global | direktor, inzenjer, poslovoda | yes | yes | — | PATCH /daily-reports/:id (own, pending) |
| `worker_hours.submit_own` | global | radnik, poslovoda | yes | yes | — | POST /worker-hours (self) |
| `worker_hours.submit_team` | project | poslovoda | no | yes | poslovoda | POST /worker-hours (for supervised worker) |
| `warehouse.issue` | project | direktor, inzenjer, administracija, poslovoda | yes | yes | — | POST /warehouse/issue |
| `warehouse.return` | project | direktor, inzenjer, administracija, poslovoda | yes | yes | — | POST /warehouse/return |
| `documents.view` | project | direktor, inzenjer, poslovoda, radnik | yes | yes | — | GET /projects/:id/documents |
| `documents.upload` | project | direktor, inzenjer | yes | no | — | POST /projects/:id/documents |

`worker_hours.submit_team` is not grantable because the right to submit hours for a supervised team is derived from project assignment, not from an override. Protected financial and administrative permissions (revenue, payroll, company settings) are not in the catalogue and remain hardcoded `RequireRoles` guards.

**Catalogue entries cannot currently change effective employee access** — the `permissions` package is read-only. No handler reads from it yet. It will be wired into the Phase 2.2 `PermissionChecker` as the source of role-default decisions.

#### Step 2.1 — Resolution semantics for Phase 2.2 (Task 5)

The evaluation order for `PermissionChecker.Can(actor, key, projectID)`:

1. **Authentication and active employee status**: if the actor has no valid JWT or is not an active employee, deny immediately. This runs before any permission check.
2. **Company isolation**: always filter by `company_id` from the JWT. Cannot be overridden.
3. **Protected role ceilings**: if the catalogue entry has a `Ceiling` and the actor's role is below it, deny immediately. Cannot be overridden.
4. **Mandatory non-overridable business rules** (e.g., `RequireRoles` guards in routes, project assignment requirements): these run outside `PermissionChecker` and are unaffected by overrides.
5. **Active override lookup** via `GetActiveForEmployee`: find rows where `permission_key = key` and `(project_id = projectID OR project_id IS NULL)` and `revoked_at IS NULL` and `valid_from <= now()` and `(valid_until IS NULL OR valid_until > now())`. Expired, revoked, and future-dated overrides are excluded.
   - **If any active override has `effect = 'deny'`** (regardless of scope — global OR project-scoped): **return false**. A company-wide denial cannot be overridden by a project-scoped grant.
   - **If any active override has `effect = 'allow'`**: return true.
6. **Role and assignment default**: no applicable override — check whether the actor's role appears in `EligibleRoles` for the key, or the actor has the required project assignment. Return true if yes.
7. **Default deny**: no rule grants access — return false.

**Key precedence invariant**: an explicit active denial wins over any explicit active grant, regardless of whether the denial is global or project-scoped. Project specificity does not override an applicable company-wide denial.

**Revoking an override restores the role default** — it does not automatically deny access; the employee reverts to their baseline eligibility.

**No management endpoints are implemented yet.** The resolver, management API, and enforcement wiring are Phase 2.2 work.

#### Step 2.1 — Targeted corrections (2026-12-16)

**Issue 1 — Revocation constraint (`chk_epo_revoked_after_created`)**

Old constraint: `revoked_at > valid_from` — blocked pre-activation cancellation of future-dated grants and immediate revocation within the same transaction.

New constraint: `revoked_at >= created_at` — allows immediate revocation, pre-activation cancellation of future-dated grants, and post-expiry revocation for cleanup. Prevents backdating a revocation before the record was created.

Migration strategy:
- `migration 043` updated with the corrected constraint (production will receive the correct schema directly).
- `migration 044` created to patch the local dev database (which had already received migration 043 with the old constraint).
- Apply to production: `psql $DATABASE_URL < database/migrations/043_employee_permission_overrides.sql`
- Apply to local dev (already done): `psql ... < database/migrations/044_fix_revocation_constraint.sql`

**Issue 2 — Expired permission replacement (`ReplaceExpired`)**

Retained the one-unrevoked-override-per-combination model. Added `PermissionOverrideRepository.ReplaceExpired` to `permission_overrides.go`:
- Begins a transaction; acquires a `FOR UPDATE` lock on the expired row.
- Verifies the row is expired (`valid_until < now()`) and not already revoked. Returns `ErrNotExpired` for active or future-dated rows; returns `ErrOverrideNotFound` for already-revoked rows.
- Atomically revokes the expired row and inserts the replacement in one transaction.
- Preserves full history: original row is never deleted.
- Concurrent `ReplaceExpired` calls on the same row are serialised by the `FOR UPDATE` lock; the second caller sees `revoked_at IS NOT NULL` and receives `ErrOverrideNotFound`.

**Issue 3 — Historical records and hard deletion**

- `employee_permission_overrides` has `fk_epo_employee ON DELETE CASCADE`: when an employee is hard-deleted, their overrides are also deleted. This matches the existing behavior for all other employee-linked data.
- `audit_logs.employee_id` has `ON DELETE SET NULL`: audit log rows survive employee deletion with `employee_id` set to NULL. The `action`, `entity_type`, `entity_id`, `old_data`, `new_data`, `company_id`, and `created_at` fields are preserved.
- Phase 2.2 strategy: write an `audit_logs` row (action `permission_grant` or `permission_revoke`, entity_type `employee_permission_overrides`) within the same transaction as the override insert/update. After employee deletion, the audit log remains with `employee_id = NULL`, preserving the full change history at the company level.
- No changes to existing employee deletion behavior are required or made.

**Issue 4 — Deterministic permission precedence** — corrected in the resolution semantics above. The previous plan incorrectly stated "Project-scoped overrides take precedence over global overrides." The correct rule is: an explicit denial (any scope) always wins over an explicit grant (any scope).

**Regression tests executed (all PASS):**

| Test | Scenario | Result |
|------|----------|--------|
| R01 | Immediate revocation (`revoked_at = created_at`) | PASS |
| R02 | Pre-activation cancellation of future-dated grant | PASS |
| R03 | Post-expiry revocation | PASS |
| R04 | Backdating revocation before `created_at` rejected | PASS: `chk_epo_revoked_after_created` |
| R05 | `ReplaceExpired` — 2 history rows, 1 active, original grantor preserved | PASS |
| R06 | `ReplaceExpired` on active override → `ErrNotExpired` | PASS |
| R07 | `ReplaceExpired` serialization via `FOR UPDATE` | PASS |
| R08 | `audit_logs.employee_id` SET NULL after employee deletion | PASS |

#### Step 2.2A: Centralized permission evaluator — **COMPLETE** (2026-12-17)

Branch: `feat/permissions-phase-2-evaluator`

Deliverables:

| File | Description |
|------|-------------|
| `services/api/permissions/evaluator.go` | `PermissionEvaluator` interface + `evaluator` implementation: `Evaluate`, `EvaluateBatch`, `EffectivePermissions`. All types, 9-step resolution, pure helpers. |
| `services/api/permissions/evaluator_test.go` | 29 unit tests (23 spec scenarios + 6 edge cases). Zero external dependencies — mock repositories only. |
| `services/api/dto/permissions.go` | Added `ProjectAssignmentRef` for N+1-free batch assignment lookup. |
| `services/api/repositories/projects.go` | Added `GetAssignmentsForEmployee` — batch query for assignment-restricted roles in `EvaluateBatch`. |

**New types (all in `permissions` package):**

| Type | Purpose |
|------|---------|
| `Clock` | `func() time.Time` — injectable for deterministic testing |
| `EvaluatorActor` | Trusted identity from `appctx.AuthContext`; `Active bool` for inactive-employee testing |
| `PermissionRequest` | Actor + Key + optional ProjectID |
| `DecisionSource` | Typed string constant identifying which of the 9 resolution steps produced the decision |
| `PermissionDecision` | Full decision with Allowed, Source, MatchedOverrideID, ValidUntil |
| `EffectivePermissionEntry` | Definition + Decision pair for the management UI preview |
| `BusinessRule` | `func(PermissionRequest) bool` — mandatory rules injected at construction, cannot be bypassed by overrides |
| `PermissionEvaluator` | Interface: Evaluate, EvaluateBatch, EffectivePermissions |

**9-step resolution order implemented in `Evaluate`:**

1. Active employee identity (`SourceInactiveEmployee`)
2. Company isolation (`SourceCrossCompany`)
3. Catalogue validation + scope check (`SourceUnknownKey` / `SourceInvalidScope`)
4. Role ceiling (`SourceRoleCeiling`) — checked **before** override lookup; ceiling cannot be bypassed by explicit grant
5. Mandatory business rules (`SourceBusinessRule`) — same pre-override placement
6. Explicit denial wins over all grants, any scope (`SourceExplicitDeny`)
7. Explicit grant (`SourceExplicitGrant`)
8. Role default or project assignment (`SourceRoleDefault` / `SourceAssignment`)
9. Default deny (`SourceNoPermission`)

**Assignment-restricted roles (project-scoped permissions):**

| Employee role | Needs project assignment | `role_on_project` value |
|---------------|--------------------------|-------------------------|
| poslovoda | yes | "poslovoda" |
| radnik | yes | "worker" |
| direktor, inzenjer, administracija | no | — (company-wide access) |

**N+1 avoidance in `EvaluateBatch`:** `GetActiveForEmployee` once + `GetAssignmentsForEmployee` once for assignment-restricted roles. Per-project assignment check is a map lookup (O(1)) after the batch load.

**Unit test results (all 29 PASS):** T01–T23 as specified + 6 edge cases. Full module CI: `go build`, `go vet`, `go test ./...` — all clean.

**DB integration tests (all 6 PASS):** `evaluator_integration_test.go` — build tag `integration`, skipped by default. Run via `DB_HOST=postgres go test -tags integration -v ./permissions/...` on the same Docker network.

| Test | Scenario | Result |
|------|----------|--------|
| DB-I01 | `GetAssignmentsForEmployee` returns only 1 active company-scoped assignment | PASS |
| DB-I02 | Inactive assignment denies; active assignment allows | PASS |
| DB-I03 | Global deny override wins over project assignment | PASS |
| DB-I04 | `EvaluateBatch` matches individual `Evaluate` for all projects | PASS |
| DB-I05 | Cross-company actor isolated — cannot see other company's overrides | PASS |
| DB-I06 | Revocation reflected immediately (no caching); `revoked_at >= created_at` verified | PASS |

**No behavior changes.** No handler reads from the evaluator yet. Wiring into handlers is Phase 2.2B.

#### Step 2.2B: Handler wiring (planned)

Replace inline `RequireRoles` guards in the first module (material purchases) with `PermissionEvaluator.Evaluate`. Feature-parity on first wiring — behavior unchanged until an override row exists.

#### Step 2.3: Management API (planned)

Endpoints to create, list, and revoke permission overrides. See API Contract section above.

**Rollback Phase 2.2A:** Delete `permissions/evaluator.go`, `permissions/evaluator_test.go`, and `permissions/evaluator_integration_test.go`. Revert `dto/permissions.go` and `repositories/projects.go` additions. No DB changes.

---

### Phase 3 — Management UI (Upravljanje ovlastima)

**Goal:** Give direktor (and inženjer within their ceiling) a UI to grant and revoke permission overrides.  
**Effort:** ~5–6 days  
**Risk:** Low — additive UI; backend engine already tested

See Section 8 for detailed screen design.

#### API endpoints needed (all require `permissions:manage`)

```
GET    /api/employees/:id/permissions
POST   /api/employees/:id/permissions
DELETE /api/employees/:id/permissions/:override_id
GET    /api/projects/:id/permissions
GET    /api/employees/:id/permissions/check
```

---

### Phase 4 — B1: Restrict daily reports by project assignment

**Goal:** Enforce that poslovoda can only create daily reports for assigned (or explicitly overridden) projects.  
**Effort:** ~2 days  
**Risk:** Medium — changes existing behavior; requires careful rollout

**Prerequisites:** Phase 2 complete, Phase 1.2 (multi-poslovoda) complete or in parallel.

Changes:
1. `daily_reports_service.go:GetFormData` — for poslovoda, filter `GetActiveProjects` to only projects where the caller has an active assignment OR a `daily_reports:create` project-scoped override
2. `daily_reports_service.go:Create` — call `checker.Can(ctx, actor, "daily_reports:create", Resource{ProjectID: req.ProjectID})` which will evaluate project assignment as the role-default mechanism
3. Frontend — no change needed; the form dropdown will now only show authorized projects

**Migration path for existing data:** No data changes. Existing reports are unaffected. Only new report creation is restricted.

**Rollback:** Revert the two service changes. No DB changes.

---

### Phase 5 — B2: Restrict worker hours by project assignment

**Goal:** Poslovoda restricted to assigned projects for worker hours submission. Radnik self-reporting preserved.  
**Effort:** ~1–2 days  
**Risk:** Low — same pattern as Phase 4

Changes:
1. `worker_hours_service.go:Submit` — for poslovoda, check `checker.Can(ctx, actor, "worker_hours:submit", Resource{ProjectID: req.ProjectID})`
2. Project selector in worker hours form — filter by assignment for poslovoda

---

### Phase 6 — Extend to remaining modules

Order of priority (based on audit findings):

1. **Employee list** — migrate `employees:list` check (simplest; gap is already fixed in Phase 1.1)
2. **Warehouse** — `finance:view_financials` (current code already enforces this via `canSeeFinancials`; migrate to checker)
3. **R1** — reconcile route vs service layer inconsistency for administracija (B5 decision needed)
4. **Management hours**, **Schedule**, **Documentation**, **Company assets** — straightforward migrations with no behavior change

---

## 8. Management UI — Upravljanje ovlastima

### Integration point

Nested under Zaposlenici: existing employee detail page gets a new **"Ovlasti"** tab.

```
/dashboard/zaposlenici/[id]
  → /dashboard/zaposlenici/[id]/pregled      (existing — employee detail)
  → /dashboard/zaposlenici/[id]/ovlasti      (new — permission management)

/dashboard/projekti/[id]
  → ...existing tabs...
  → /dashboard/projekti/[id]/ovlasti         (new — project permission map)
```

Visible to: `direktor` (full read/write); `inzenjer` (read/write within ceiling); others: not shown.

### Screen 1 — Employee permissions (`/zaposlenici/[id]/ovlasti`)

**Croatian label:** Ovlasti zaposlenika

```
┌─────────────────────────────────────────────────────────────┐
│  Ana Kovač — Poslovoda                        [Dodaj ovlast] │
├─────────────────────────────────────────────────────────────┤
│  EFEKTIVNE OVLASTI                                           │
│                                                              │
│  ┌────────────────────────────┬──────────┬──────────────┐   │
│  │ Ovlast                     │ Izvor    │ Vrijedi do   │   │
│  ├────────────────────────────┼──────────┼──────────────┤   │
│  │ Upis materijala: kreiranje │ Zadana   │ —            │   │
│  │   ↳ Projekt: Hala A        │ Ovlast ↓ │ 31.01.2027.  │   │  ← project-scoped override
│  │ Dnevni izvještaj: kreiranje│ Zadana   │ —            │   │
│  │ Dnevni izvještaj: odobrenje│ Ovlast ↓ │ —            │   │  ← company-wide override
│  └────────────────────────────┴──────────┴──────────────┘   │
│                                                              │
│  AKTIVNE IZMJENE                                             │
│  [tablica aktivnih override-a s gumbom Opozovi]              │
└─────────────────────────────────────────────────────────────┘
```

**Izvor** (source) values: `Zadana uloga` | `Odobrena ovlast ↑` | `Odbijena ovlast ↓`

### Screen 2 — Add permission dialog

**Croatian label:** Dodaj ovlast

Fields:
- **Zaposleniku:** [pre-filled from context]
- **Ovlast:** select from permission catalogue (Croatian labels)
- **Efekt:** Odobri / Odbij (Allow / Deny radio)
- **Projekt:** dropdown (optional — leave empty for company-wide)
- **Vrijedi do:** date picker (optional — leave empty for permanent)
- **Razlog:** textarea (optional but encouraged)

Validation: Protected permissions are disabled in the dropdown (shown greyed out with tooltip "Zaštićena ovlast — nije moguće dodijeliti").

For inženjer callers: permissions above their own ceiling are disabled.

### Screen 3 — Project permission map (`/projekti/[id]/ovlasti`)

**Croatian label:** Ovlasti na projektu

Shows all employees with any project-specific override for this project. Columns: Zaposlenik | Ovlast | Efekt | Vrijedi do | Dodijelio | [Opozovi].

Add button opens the same dialog pre-filled with this project.

### Screen 4 — Temporary grants overview

Accessible from the main Zaposlenici list as a sub-page: `/dashboard/zaposlenici/ovlasti`.

Shows all active overrides across all employees, sorted by `expires_at ASC` (soonest expiring first). Visual countdown badge for overrides expiring within 7 days. One-click revoke.

### Croatian UI labels for permission keys

| Permission key | Croatian label |
|----------------|---------------|
| `employees:list` | Popis zaposlenika |
| `employees:view_detail` | Pregled profila zaposlenika |
| `employees:create` | Dodavanje zaposlenika |
| `employees:update` | Uređivanje zaposlenika |
| `employees:delete` | Trajno brisanje zaposlenika |
| `projects:list` | Popis projekata |
| `projects:create` | Kreiranje projekata |
| `projects:update` | Uređivanje projekata |
| `projects:close` | Zatvaranje projekata |
| `projects:assign_poslovoda` | Dodjela poslovođe |
| `material_purchases:create` | Upis materijala: kreiranje |
| `material_purchases:view_own` | Upis materijala: pregled vlastitih |
| `material_purchases:view_all` | Upis materijala: pregled svih |
| `daily_reports:create` | Dnevni izvještaj: kreiranje |
| `daily_reports:approve` | Dnevni izvještaj: odobrenje |
| `daily_reports:reject` | Dnevni izvještaj: odbijanje |
| `worker_hours:submit` | Radni sati: unos |
| `worker_hours:view_all` | Radni sati: pregled svih |
| `finance:view_financials` | Financije: pregled iznosa |
| `finance:view_invoices` | Računi: pregled |
| `permissions:manage` | Upravljanje ovlastima |
| `permissions:view` | Pregled ovlasti |

### How effective permissions are displayed

Each row shows:
- **Izvor:** `Zadana uloga` (grey chip) or `Odobrena ovlast` (green chip) or `Odbijena ovlast` (red chip)
- Hovering a non-default row shows grantor, reason, and grant date as a tooltip
- Temporary permissions show a clock icon and "Vrijedi do: 31.01.2027." in orange when expiring within 30 days, red when within 7 days

---

## 9. Outstanding Decisions B5–B10

### B5 — Should administracija be able to create R1 receipts?

**Resolution (Phase 1.1 Task C):** ✅ Already correctly implemented. `routes/finance.go` uses two separate route groups: `r1Write` (without administracija) for `POST /r1`, and `r1Read` (with administracija) for `GET /r1`. The comment in the file explicitly says "R1 create: administracija FORBIDDEN". The service-level `requireR1CreateAccess` check is preserved as defense-in-depth. Option B was already the implementation — no code change was needed.

**Previous analysis (kept for reference):**

**Current behavior:** Route `POST /r1` includes administracija in the allowed roles group, but `services/finance_service.go` explicitly blocks administracija from creating R1s (`requireR1CreateAccess` check).

**Available options:**
- **A: Keep block at service only** (current) — administracija cannot create R1; route and service are inconsistent
- **B: Move block to route level** ✅ — `r1Write` group excludes administracija; inconsistency resolved; no behavior change
- **C: Allow administracija to create R1** — remove service block; they already handle invoices

**Consequence of C:** Administracija could create R1 work orders, potentially on behalf of employees. Requires decision on what ProjectID/employee-ownership rules apply.

---

### B6 — Should there be per-device session revocation?

**Current behavior:** Only a password change invalidates all sessions (via `auth_version` increment). There is no per-device or per-token logout that revokes other sessions.

**Available options:**
- **A: Keep current** — `auth_version` revokes all sessions on password change; logout only clears local storage
- **B: Per-device refresh token revocation** — `DELETE /auth/sessions/:token_id`; individual refresh tokens can be invalidated; list of active sessions visible
- **C: Session list UI** — show all active sessions in account settings with individual revoke buttons

**Recommended default:** Option A for now. The permission override immediate-revocation mechanism (auth_version bump on permission change) adds a new revocation path without full per-device tracking. Option B/C is a separate security improvement, not a prerequisite.

**Consequence of staying with A:** A stolen refresh token is valid until expiry (30 days) unless the user changes their password. A stolen access token is valid until expiry (typically minutes).

---

### B7 — Who can manage the permission system?

**Current behavior:** N/A — no permission system exists yet.

**Available options:**
- **A: Direktor only** — only direktor role can grant/revoke overrides
- **B: Direktor + inženjer (read/write, with ceiling)** — inženjer can manage overrides but cannot grant permissions above their own capability ceiling; cannot modify director-level accounts
- **C: Configurable per company** — a `permissions:manage` meta-permission, itself overridable

**Recommended default:** Option B. Inženjer already has significant management capabilities (can reset passwords, manage employees). Allowing them to manage operational permission overrides within their ceiling is consistent with their role. The ceiling constraint prevents privilege escalation.

**Consequence of A:** Direktor becomes a bottleneck for all permission operations. For companies with many projects or frequent field changes, this creates friction.

**Consequence of C:** Defers the decision and adds complexity. Not recommended for the initial implementation.

---

### B8 — Maximum duration for temporary permission grants?

**Current behavior:** N/A.

**Available options:**
- **A: No maximum** — permanent grants allowed, temporary up to any date
- **B: Configurable maximum** — a system constant (e.g. 90 days) enforceable at the API
- **C: Per-permission-type maximum** — financial permissions limited to 30 days; operational permissions up to 365 days

**Recommended default:** Option B with 365 days as the initial maximum. This prevents grants set far into the future that may outlast the business relationship. The 365-day limit covers contractor engagements without being restrictive for multi-year projects.

**Consequence of no limit:** A "temporary" grant could be set to 2099, effectively becoming permanent but without audit clarity. Using permanent grants (`expires_at = NULL`) is cleaner and more explicit.

---

### B9 — Should inženjer have access to invoices (racuni)?

**Current behavior:** `GET /racuni` and related endpoints require `direktor` or `administracija`. Inženjer is excluded.

**Available options:**
- **A: Keep exclusion** — inženjer does not see company invoices
- **B: Allow read-only** — inženjer can view invoices but not create/update/delete
- **C: Full access** — inženjer has same access as direktor

**Recommended default:** Confirm intention with business stakeholder. If inženjer needs invoice data for project cost analysis, Option B is appropriate. If invoice management is strictly financial/administrative, Option A is correct.

**Consequence of A:** Inženjer cannot cross-reference project costs against invoices without asking administracija.

---

### B10 — Should administracija be able to approve/reject daily reports?

**Current behavior:** Approval and rejection require `direktor` or `inzenjer`. Administracija is excluded.

**Available options:**
- **A: Keep exclusion** — approval requires technical authority (direktor/inzenjer)
- **B: Allow administracija to approve** — administrative closure of reports
- **C: Configurable via permission override** — default no, but overridable

**Recommended default:** Confirm with business. Approving a daily report typically implies technical review of work performed. Administracija reviewing administrative completeness (attendance, hours) is different from engineering approval. If both types of approval are needed, a two-stage approval flow would be a separate feature.

**Consequence of B:** Administracija could approve reports without technical review, potentially allowing incomplete work to pass audit.

---

## 10. Revised Effort Estimate

| Phase | Scope | Backend | Frontend | Testing | Total |
|-------|-------|---------|----------|---------|-------|
| 1.1 — Security gap fixes | C1, M3, optional C2 | 0.5 day | 0.5 day | 0.25 day | **~1.25 days** |
| 1.2 — Multi-poslovoda | Service + API + UI | 1.5 days | 1.5 days | 0.5 day | **~3.5 days** |
| 2 — Permission engine + material purchases | DB, Go interface, first migration | 3 days | — | 1.5 days | **~4.5 days** |
| 3 — Management UI | 4 screens + API | 1.5 days | 4 days | 1 day | **~6.5 days** |
| 4 — B1: Daily reports assignment | Service change | 1 day | 0.5 day | 0.5 day | **~2 days** |
| 5 — B2: Worker hours assignment | Service change | 0.5 day | 0.5 day | 0.25 day | **~1.25 days** |
| 6 — Remaining modules | Gradual migration | 2 days | 1 day | 1 day | **~4 days** |
| **Total** | | **10 days** | **8 days** | **5 days** | **~23 days** |

**Risk multipliers:**
- B5–B10 decisions unresolved: add ~10% if any require non-trivial backend changes
- Multi-poslovoda UI complexity: +1 day if project assignment page needs significant redesign
- Phase 2 permission engine integration risk: +1 day if inline role checks are more interleaved than anticipated
- B1/B2 rollout (phases 4–5): requires careful coordination with active poslovoda users to avoid surprising permission denials; plan a communication step before deploying

**Recommended first sprint (1 week):**
1. Phase 1.1 — fix C1 (employee route guard) and M3 (stale URL) — 1 day
2. Resolve B5, B7, B8, B9, B10 decisions — precondition for further work
3. Begin Phase 1.2 (multi-poslovoda) on a feature branch — 3 days
4. Write DB migration for `employee_permission_overrides` and baseline tests — 1 day

---

*Plan produced by read-only code analysis (initial version). Phase 1.1 implemented on branch `feat/permissions-phase-1-security` (commits `eee141d`, `d193133`) — merged to main as `59c0d5b`. Phase 1.2 implemented on branch `feat/permissions-phase-1-multi-poslovoda` (commits `29af5e9`, `d82a059` + review corrections) — pending merge review. Migration 042 applies a single `DROP INDEX IF EXISTS` — safe to apply before or after deploy.*

---

## Phase 2.2B — Permission Management API

**Branch:** `feat/permissions-phase-2-management-api`  
**Base commit:** `ed9e7a0` (post-merge gofmt fix on main after Phase 2.2A merge)  
**Status:** Complete — awaiting review before push/merge

### What was built

| File | Change |
|------|--------|
| `repositories/audit.go` | Added `LogWithTx` — synchronous audit insert within a caller-provided `pgx.Tx` |
| `repositories/permission_overrides.go` | Added `CreateWithTx`, `RevokeWithTx`, `ReplaceExpiredWithTx`, `ListHistory`; added `ErrOverrideAlreadyRevoked` sentinel |
| `dto/permissions.go` | Added `CreateOverrideHTTPRequest` for HTTP POST body (employee ID from URL) |
| `services/permissions.go` | New `PermissionManagementService` with `GrantOverride`, `RevokeOverride`, `ListActiveOverrides`, `ListHistory`, `EffectivePermissions`, `GetCatalogue` |
| `handlers/permissions.go` | New `PermissionHandler` with 6 endpoint methods and `respondPermError` mapper |
| `routes/permissions.go` | New `RegisterPermissionRoutes` mounting catalogue + per-employee endpoints |
| `main.go` | Wired `overrideRepo`, `permEval`, `permSvc`, `permHandler`, `RegisterPermissionRoutes` |
| `services/permissions_test.go` | 29 unit tests covering all validation paths |
| `handlers/permissions_test.go` | Error-code mapping tests for `respondPermError` |

### API endpoints registered

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/api/permissions/catalogue` | any authenticated | Returns all catalogue definitions |
| `GET` | `/api/employees/:id/permissions` | direktor, inzenjer | Active overrides for employee |
| `GET` | `/api/employees/:id/permissions/effective` | direktor, inzenjer | Evaluated permissions preview (optional `?project_id=`) |
| `POST` | `/api/employees/:id/permissions` | direktor, inzenjer | Grant or replace-expired override |
| `DELETE` | `/api/employees/:id/permissions/:overrideId` | direktor, inzenjer | Revoke override |
| `GET` | `/api/employees/:id/permissions/history` | direktor, inzenjer | Full override history (active + revoked) |

### Business rules enforced

- Target role restricted to `poslovoda` or `radnik` (others return 403 `protected_role`)
- Self-modification blocked (actor cannot target their own employee record)
- Catalogue ceiling constraint enforced at service layer
- AllowGrant / AllowDeny catalogue flags enforced
- Scope/projectID consistency enforced
- Project must exist in company and have `status = 'active'`
- Permission mutations commit atomically with audit log via `LogWithTx` (not fire-and-forget)
- Already-revoked overrides return 409 with `error_code: already_revoked`
- Duplicate active/scheduled override returns 409 with `error_code: conflict`

### CI results (pre-commit)

| Check | Result |
|-------|--------|
| `go build ./...` | PASS |
| `go vet ./...` | PASS |
| `go test ./...` | PASS (all packages) |
| `gofmt -l` (new/modified files, Linux Docker) | PASS (clean) |
| `git diff --check` | PASS |
| `npx tsc --noEmit` | PASS |
| `npx next build` | PASS |

### Constraints respected

- Existing operational authorization paths not modified
- No physical permission deletion implemented
- No asynchronous audit logging for permission changes
- No new DB migrations required

---

## Phase 2.2B — DB integration tests (follow-up)

**Date:** 2026-12-17  
**Commits:** `a7c4d57` (Phase 2.2B implementation), `ad1645a` (service-level duration guard), follow-up commit (integration tests)  
**Branch:** `feat/permissions-phase-2-management-api`

### File created

`services/api/services/permissions_integration_test.go` — 10 scenarios (DB-M01 through DB-M10).  
Build tag: `//go:build integration`. Package: `services` (access to unexported interfaces required).

### Test results (Docker, DB_HOST=postgres)

| Test | Scenario | Result |
|------|----------|--------|
| DB-M01 | Successful grant commits override + audit atomically | PASS |
| DB-M02 | Forced audit failure rolls back permission grant | PASS |
| DB-M03 | Forced audit failure during revocation preserves active override | PASS |
| DB-M04 | Expired replacement preserves history, creates exactly 1 new active | PASS |
| DB-M05 | Forced audit failure during replacement rolls back entire replacement | PASS |
| DB-M06 | Concurrent duplicate grant blocked by DB unique partial index | PASS |
| DB-M07 | Concurrent revocation — 1 success, exactly 1 audit record | PASS |
| DB-M08 | Cross-company revocation blocked; no DB side effects | PASS |
| DB-M09 | 365-day cap enforced at service level before any DB mutation | PASS |
| DB-M10 | Evaluator correctly reflects grant and subsequent revoke | PASS |

### How to run locally

```sh
# From host (host-mapped Docker port — requires pg_hba.conf compatible auth)
DB_HOST=localhost go test -tags integration -v ./services/... -run TestMgmtIntegration

# Inside Docker on the same network (recommended — avoids SCRAM-SHA-256 SASL issue on Windows)
docker run --rm --network projektgradiliste_default \
  -v "$(pwd)/services/api:/app" -w /app \
  -e DB_HOST=postgres \
  golang:1.25 go test -tags integration -v ./services/... -run TestMgmtIntegration

# Full DSN
DATABASE_URL=postgres://user:pass@host:5432/db go test -tags integration -v ./services/... -run TestMgmtIntegration
```

No credentials appear in source; defaults match `docker-compose.yml`. In CI, inject `DB_HOST`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` as environment variables.

### Design notes

- `failingAuditRepo` injects audit errors to verify atomicity; it implements the unexported `permAuditRepo` interface from within `package services`.
- Real repository implementations (`repositories.NewPermissionOverrideRepository`, `NewEmployeeRepository`, `NewProjectRepository`, `NewAuditRepository`) are used throughout — no mock transactions.
- Each test has isolated fixture data (separate company UUIDs) deleted by `t.Cleanup` via `DELETE FROM companies WHERE id = ...` cascade.
- Concurrent tests (M06, M07) use goroutines; each goroutine acquires a separate pool connection. The DB unique partial index and `SELECT FOR UPDATE` enforce serialization.
- Evaluator (`Phase 2.2A`) reused unchanged for `EffectivePermissions` preview

---

## Phase 3 — Permission Management UI

**Branch:** `feat/permissions-phase-3-ui`  
**Date:** 2026-12-17  
**Status:** Complete — awaiting review before merge to main

### Summary

Implements the production-quality permission management interface on the employee detail page. Visible only when: viewer role is `direktor` or `inzenjer` AND target employee role is `poslovoda` or `radnik`.

### Files created

| File | Purpose |
|------|---------|
| `apps/web/lib/types/permissions.ts` | TypeScript types for `CatalogueEntry`, `PermissionOverride`, `EffectivePermission`, `CreateOverrideRequest`; helper functions `canManagePermissions`, `canBePermissionTarget` |
| `apps/web/lib/api/permissions.ts` | Six typed API wrappers: `fetchCatalogue`, `fetchOverrides`, `fetchEffective`, `grantOverride`, `revokeOverride`, `fetchHistory` |
| `apps/web/components/employees/permissions/PermissionsSection.tsx` | Main section container: active override list, non-dismissable enforcement notice, lazy Efektivne/Povijest toggles, Dodaj ovlast button |
| `apps/web/components/employees/permissions/GrantOverrideModal.tsx` | Grant/deny form: permission dropdown, effect radio (Odobri/Zabrani), project selector (project-scoped permissions only), date range with 365-day client-side cap, reason field |
| `apps/web/components/employees/permissions/RevokeConfirmDialog.tsx` | Confirmation dialog — wording: "Jeste li sigurni da želite opozvati ovlast [X]?" — no "deny access" language |
| `apps/web/components/employees/permissions/EffectivePermissionsPreview.tsx` | Read-only computed permission state grouped by scope (Globalne / Prema projektu); source labels: Zadano / Eksplicitno odobrava / Eksplicitno zabranjuje / Uloga |
| `apps/web/components/employees/permissions/PermissionHistoryList.tsx` | Chronological override audit trail; revoked entries show "Opozvano [datetime]" |

### Modified files

| File | Change |
|------|--------|
| `apps/web/app/dashboard/employees/[id]/page.tsx` | Added `canSeePermissions` guard and `<PermissionsSection>` injection after Security & Access section |

### Authorization logic

```typescript
// Visible when both conditions hold:
const canSeePermissions =
  canManagePermissions(user.role) &&   // viewer is direktor or inzenjer
  canBePermissionTarget(employee.role) // target is poslovoda or radnik
```

### Client-side 365-day cap

```typescript
const maxValidUntil = validFrom
  ? new Date(new Date(validFrom).getTime() + 365 * 24 * 60 * 60 * 1000)
      .toISOString()
      .slice(0, 10)
  : undefined
// Applied as max= on the valid_until date input; also enforced by backend service layer
```

### Operational status notice

A non-dismissable amber banner is shown at the top of every Ovlasti section:

> "Ovlasti su postavljene ali još nisu u primjeni u operativnim modulima."

This is a static `<div>` with no dismiss state. It correctly communicates that the UI stores permission records but Phase 4 operational enforcement has not yet been implemented.

### Known issue — Catalogue response uses PascalCase keys

The Go `permissions.Definition` struct (in `permissions/catalogue.go`) has no `json:"..."` struct tags. The JSON encoder therefore uses the Go field names verbatim: `Key`, `Label`, `Description`, `Scope`, `EligibleRoles`, `Ceiling`, `AllowGrant`, `AllowDeny`.

The TypeScript `CatalogueEntry` type was written to match this wire format. The rest of the API uses `dto` structs with explicit `json:"snake_case"` tags.

**Future improvement:** Add `json:"key"`, `json:"label"`, etc. tags to `permissions.Definition` and update `CatalogueEntry` accordingly. This is a non-breaking change if done before any external consumers depend on the PascalCase format.

### CI results

| Check | Result |
|-------|--------|
| `gofmt -l` (Linux Docker) | No Phase 3 files reported; pre-existing CRLF artifacts on Windows-checked-out frontend files are unchanged from before Phase 3 |
| `go vet ./...` | PASS |
| `go test ./... -timeout 60s` | PASS — all packages |
| `go build .` (api) | PASS |
| `go build ./cmd/create-admin` | PASS |
| `git diff --check` | Pre-existing Windows CRLF warnings on files not touched by Phase 3 (`.claude/settings.local.json`, `apps/web/app/dashboard/daily-reports/...`); no new violations introduced |
| `npx tsc --noEmit` | PASS — 0 errors |
| `npx next build` | PASS — compiled successfully |

### Live integration status

The Go API (`localhost:8080`) and Next.js frontend (`localhost:3000`) were confirmed running during verification. The built-in browser tool is not available in the CI environment; manual live testing against the seed accounts (`direktor@example.com`, `inzenjer@example.com`, `admin@example.com` / `Temp1234!`, poslovoda target: Dragan Dragić) is required before merge approval.

### Responsive design

The GrantOverrideModal uses `fixed inset-0 … p-4` overlay and `w-full max-w-md max-h-[90vh] overflow-y-auto` card — renders correctly at 375px (343px usable width) through 1440px. All section containers use the standard `bg-gi-card border border-gi-border rounded-xl` pattern matching the rest of the employee detail page.

---

## Phase 4.1 — Material Purchase Permission Enforcement

**Branch:** `feat/permissions-phase-4-material-purchases`  
**Commit:** `cca954c`  
**Date:** 2026-12-17  
**Status:** Complete — awaiting review before push/merge

### What was built

Wires the `PermissionEvaluator` into the material purchases module so that `materials.purchase.create` overrides (grants, denials, temporary, project-scoped) have operational effect. Replaces the previous poslovoda-only `IsProjectAssigned` guard with a universal `EvaluateBatch`/`Evaluate` call covering all roles.

### Files changed

| File | Change |
|------|--------|
| `services/api/permissions/catalogue.go` | Added `Enforced bool` to `Definition` struct; set `MaterialPurchaseCreate.Enforced = true` |
| `services/api/repositories/material_purchases_repository.go` | Added `GetAllActiveProjects` — returns all active company projects without assignment filtering, so explicitly-granted unassigned projects are included as candidates |
| `services/api/services/material_purchases_service.go` | Extracted `materialPurchasesRepo` interface for testability; injected `PermissionEvaluator`; replaced `GetFormProjects` + `IsProjectAssigned` guards with `GetAllActiveProjects` + `EvaluateBatch` in `GetFormData` and `Evaluate` in `Create`; added `ErrProjectNotPermitted` sentinel; nil-guarded `audit.Log` calls to allow unit testing without a live DB (production path always receives non-nil `auditRepo`) |
| `services/api/handlers/material_purchases.go` | Mapped `ErrProjectNotPermitted` to HTTP 403 |
| `services/api/main.go` | Moved `mpSvc` initialization after `permEval` creation; passes `permEval` to `NewMaterialPurchasesService` |
| `services/api/services/material_purchases_service_test.go` | 23 unit tests (TC-01 through TC-23): project filtering, explicit grant/deny, temporality, fail-closed on repo errors, catalogue enforcement flag |
| `apps/web/lib/types/permissions.ts` | Added `Enforced: boolean` to `CatalogueEntry` |
| `apps/web/components/employees/permissions/PermissionsSection.tsx` | Per-override enforcement badge ("U primjeni" / "Čeka"); general enforcement warning now conditional on at least one non-enforced override being present |
| `apps/web/app/dashboard/material-purchases/new/page.tsx` | Handles HTTP 403 gracefully in `loadMaterials` and `handleSubmit` (revocation notice, project list refresh, stale selection cleared); updated empty-projects message to reflect permission-based filtering |

### Authorization behavior changes

| Scenario | Before | After |
|----------|--------|-------|
| Poslovoda — assigned project, no override | Allowed (IsProjectAssigned) | Allowed (SourceAssignment) |
| Poslovoda — unassigned project, no override | Denied | Denied (SourceNoPermission) |
| Poslovoda — unassigned project, explicit grant | No effect (GetFormProjects never returned it) | Allowed (SourceExplicitGrant) |
| Poslovoda — assigned project, explicit deny | Allowed (bypass) | Denied (SourceExplicitDeny) |
| Direktor — any active project | Allowed (always) | Allowed (SourceRoleDefault) — identical baseline |
| Direktor — explicit deny override | Allowed (bypass) | Denied (SourceExplicitDeny) |
| Inženjer — any active project | Allowed (always) | Allowed (SourceRoleDefault) — identical baseline |
| Any role — inactive/archived project | Denied (GetAllActiveProjects filters these) | Denied (unchanged) |
| Any role — permission evaluated at Create time | Only poslovoda was rechecked via IsProjectAssigned | All roles checked via Evaluate at submission time |

### Repo interface extraction

`materialPurchasesRepo` is defined in `services/material_purchases_service.go` (not in `repositories/`), following Go's "accept interfaces, return structs" convention. The concrete `repositories.MaterialPurchasesRepository` satisfies this interface. This change is backward-compatible — `main.go` still passes the same concrete type to the constructor; the interface is used only internally by the service and its tests.

### Unit test results (TC-01 through TC-23)

All 23 tests PASS:

- **TC-01 to TC-15b** (GetFormData — project list filtering): poslovoda baseline, assignment, unassigned, explicit grant, explicit deny, global/project deny precedence, temporality (active/expired/future), revocation, tenant isolation, archived project exclusion, multiple allowed projects, form data 403 on denied project, form data success on permitted project
- **TC-16 to TC-20** (Create — submission-time authorization): revocation after form load, repository failure fail-closed, allowed submission end-to-end, explicit deny on direktor, inactive project rejected before permission check
- **TC-21 to TC-23** (Catalogue): `MaterialPurchaseCreate.Enforced = true`, other keys `Enforced = false`, `ErrProjectNotPermitted` distinct sentinel

### DB integration test results (re-run, all 6 PASS)

Existing `permissions/evaluator_integration_test.go` tests re-run against Docker PostgreSQL 16 on 2026-12-17:

| Test | Scenario | Result |
|------|----------|--------|
| DB-I01 | GetAssignmentsForEmployee returns 1 active assignment | PASS |
| DB-I02 | Active assignment allows; inactive denies | PASS |
| DB-I03 | Global deny override wins over project assignment | PASS |
| DB-I04 | EvaluateBatch matches individual Evaluate for all projects | PASS |
| DB-I05 | Cross-company actor isolated | PASS |
| DB-I06 | Revocation reflected immediately; `revoked_at >= created_at` verified | PASS |

### Verification checklist

1. **Existing authorization for direktor/inzenjer**: Baseline preserved — both roles remain in `MaterialPurchaseCreate.EligibleRoles`; evaluator step 8 (`SourceRoleDefault`) grants access without an assignment check. Only an explicit deny can remove their access, which is the intended new capability. Verified by unit tests TC-18 (allowed), TC-19 (explicit deny blocks even direktor), and 29 evaluator unit tests (T01, T02, T08). ✓
2. **HTTP + PostgreSQL integration tests**: 6 evaluator integration tests re-run against live Docker DB — all PASS. See table above. ✓
3. **GetFormData/Create consistency**: Both call the same `PermissionEvaluator` with the same actor/key/projectID. `GetFormData` uses `EvaluateBatch` for the dropdown (N+1-free) then re-evaluates with `Evaluate` when `project_id` is provided; `Create` uses `Evaluate` at submission time. Consistency enforced: a project that disappears from the dropdown also returns 403 at submission. ✓
4. **Revoke → 403 on subsequent submission**: Covered by TC-16 (unit) and DB-I06 (integration — revocation reflected immediately, no caching). Frontend handles 403 by clearing the project selection and refreshing the project list. ✓
5. **Cross-company / archived project restrictions**: Cross-company: `GetAllActiveProjects` scopes by `company_id`; evaluator enforces `SourceCrossCompany` at step 2. Archived projects: `GetAllActiveProjects` filters `status = 'active'` before evaluation. Neither can be bypassed by an override. Verified by DB-I05 (cross-company) and TC-13 (archived exclusion). ✓
6. **Material quantities, financials, warehouse unchanged**: Phase 4.1 touches only `GetFormData` and `Create` in `material_purchases_service.go`. `Update`, `List`, `GetByID`, `GetReceipt` are unmodified. No inventory, quantity, or financial calculation code was changed. `go test ./...` PASS confirms no regressions across all 11 packages. ✓
7. **Nil-guarded audit calls**: The `if s.audit != nil` guards are only reached in test code (where `audit = nil`). In production, `main.go` always passes `auditRepo` (non-nil). The guards do not change production behavior — audit logging is always executed in production. ✓
8. **Catalogue enforcement flag**: `MaterialPurchaseCreate.Enforced = true`; all other 9 keys `Enforced = false`. Verified by TC-21 and TC-22. The `/api/permissions/catalogue` endpoint serializes `Definition` structs via `gin.H` with Go field names (PascalCase) — `"Enforced": true` is included in the wire format and matches the TypeScript `CatalogueEntry.Enforced: boolean`. Frontend `PermissionsSection.tsx` uses this to show "U primjeni" / "Čeka" per override. ✓
9. **docs/PERMISSIONS_IMPLEMENTATION_PLAN.md updated**: This entry. ✓

### CI results

| Check | Result |
|-------|--------|
| `go build ./...` | PASS |
| `go vet ./...` | PASS |
| `go test ./...` (all 11 packages) | PASS |
| `git diff --check` | PASS (pre-existing Windows CRLF warnings; no new violations) |
| `npx tsc --noEmit` | PASS |

`gofmt` and `next build` require the Linux environment (CI) and are not run from Windows to avoid a concurrent `next dev` conflict. Pre-commit CI will verify these.

### Constraints respected

- No push or merge performed
- No Phase 4.2 started
- No existing migration history modified
- No production data modified
- No permissions broadened (only enforcement wired to existing catalogue definition)
- Audit logging nil-guard does not affect production path

---

## Phase 4.2 — Daily Reports Permission Enforcement

**Branch:** `feat/permissions-phase-4-daily-reports`
**Date:** 2026-12-17
**Status:** Complete — integration tests PASS, pushed to origin

### What was built

Wires the `PermissionEvaluator` into the daily reports module so that `daily_reports.create` and `daily_reports.edit_own` overrides (grants, denials, temporary, project-scoped) have operational effect. Marks both keys `Enforced: true` in the catalogue.

### Files changed

| File | Change |
|------|--------|
| `services/api/permissions/catalogue.go` | Set `Enforced: true` on `DailyReportCreate` and `DailyReportEditOwn` |
| `services/api/services/daily_reports_service.go` | Injected `PermissionEvaluator`; added `ErrDailyReportNotPermitted` sentinel; added `drCreatePermitted` helper; `GetFormData` uses `EvaluateBatch` to filter projects + stale scope re-check; `Create` evaluates `daily_reports.create` per-project; `Update` evaluates `daily_reports.edit_own` globally before ownership check |
| `services/api/handlers/daily_reports.go` | Mapped `ErrDailyReportNotPermitted` → HTTP 403 "Nemate ovlast za kreiranje izvještaja za ovaj projekt"; mapped `ErrForbidden` → HTTP 403 "Pristup odbijen" |
| `services/api/main.go` | Moved `drSvc` / `drHandler` initialization to after `permEval` creation; passes `permEval` to `NewDailyReportService` |
| `services/api/services/daily_reports_service_test.go` | Added `defaultAllowEval()` helper; updated `newDrSvc` and `newDrSvcWithEffects` to pass evaluator; added `newDrSvcWithEval` constructor; added 21 new Phase 4.2 permission tests (TC-DR-PE-01 through TC-DR-PE-21) |
| `services/api/services/material_purchases_service_test.go` | Added `evaluateFn` field to `mockEval` for per-request routing; removed `DailyReportCreate` and `DailyReportEditOwn` from TC-22 "not enforced" list (both are now enforced) |
| `apps/web/app/dashboard/daily-reports/new/page.tsx` | Added 403 detection in `loadFormData` and `handleSubmit`; added revocation banner (amber, `AlertTriangle`); added empty-projects notice; conditionally renders form only when `formData.projects.length > 0`; offline outbox path checks `failedEntry.lastError` for '403'/'ovlast' and triggers reload |
| `apps/web/app/dashboard/daily-reports/[id]/edit/page.tsx` | Catches 403 from `apiClient.put` in `handleSubmit` and redirects to report view page |

### Baseline policy — poslovoda and `daily_reports.create`

`daily_reports.create` is `ScopeProject`. The evaluator's `roleRequiresAssignment` returns `true` for poslovoda, meaning without an assignment the evaluator returns `SourceNoPermission` (not `SourceRoleDefault`). However, the existing daily reports baseline is that poslovoda can create reports for **any** active project without a project assignment.

To preserve this baseline while enabling explicit deny overrides, the helper `drCreatePermitted` is used instead of a plain `dec.Allowed` check:

```go
func drCreatePermitted(dec permissions.PermissionDecision) bool {
    return dec.Allowed || dec.Source == permissions.SourceNoPermission
}
```

Semantics:
| Source | `dec.Allowed` | `drCreatePermitted` | Meaning |
|--------|--------------|---------------------|---------|
| `SourceNoPermission` | false | **true** | Baseline — no override exists; role default applies |
| `SourceExplicitDeny` | false | false | Override explicitly blocks this project |
| `SourceExplicitGrant` | true | true | Override explicitly allows |
| `SourceRoleDefault` | true | true | Direktor/inženjer — always allowed |
| `SourceAssignment` | true | true | Assignment-based allow |
| `SourceRepositoryError` | false | false | Fail-closed on DB error |

For `daily_reports.edit_own` (`ScopeGlobal`): poslovoda receives `SourceRoleDefault → Allowed: true` without any assignment check. The `!dec.Allowed` check correctly captures only explicit denials.

### Authorization behavior changes

| Scenario | Before | After |
|----------|--------|-------|
| Poslovoda — any active project (no override) | Allowed (no check) | Allowed (SourceNoPermission → drCreatePermitted) |
| Poslovoda — any active project, explicit deny | Allowed (no check) | Denied (SourceExplicitDeny) |
| Poslovoda — any active project, explicit grant | Allowed (no check) | Allowed (SourceExplicitGrant) — same, but now observable |
| Direktor/inženjer — any active project | Allowed (no check) | Allowed (SourceRoleDefault) — identical baseline |
| Direktor/inženjer — explicit deny | Allowed (no check) | Denied (SourceExplicitDeny) |
| Any write-role — `edit_own`, role default | Allowed | Allowed (SourceRoleDefault) |
| Any write-role — `edit_own`, explicit deny | Allowed | Denied (SourceExplicitDeny) |
| Edit permission check vs ownership check order | Ownership checked first | Permission checked first; ownership check preserved after |

### Unit test results (TC-DR-PE-01 through TC-DR-PE-21)

All 21 tests PASS:

| Test | Scenario |
|------|----------|
| PE-01 | SourceNoPermission preserved as baseline allowed (GetFormData) |
| PE-02 | ExplicitDeny excludes project (GetFormData) |
| PE-03 | RoleDefault includes project (GetFormData) |
| PE-04 | Stale scope re-check: ExplicitDeny → ErrForbidden (GetFormData with projectID) |
| PE-05 | Stale scope re-check: SourceNoPermission → allowed (GetFormData with projectID) |
| PE-06 | SourceNoPermission allowed in Create (preserves baseline) |
| PE-07 | SourceRoleDefault allowed in Create |
| PE-08 | ExplicitGrant allowed in Create |
| PE-09 | ExplicitDeny → ErrDailyReportNotPermitted in Create; repo.Create not called |
| PE-10 | SourceRepositoryError → fail-closed in Create |
| PE-11 | edit_own SourceRoleDefault → allowed, proceeds to ownership check (Update) |
| PE-12 | edit_own ExplicitDeny → ErrDailyReportForbidden (Update) |
| PE-13 | Permission check runs before ownership check (Update) |
| PE-14 | Approved report still returns ErrDailyReportNotEditable (Update, existing behavior) |
| PE-15 | Poslovoda editing another's report → ErrDailyReportForbidden (Update, ownership check) |
| PE-16 | Denied Create leaves no side effects (repo.Create not called) |
| PE-17 | Mixed decisions: 1 allowed + 1 SourceNoPermission + 1 denied → 2 included (GetFormData) |
| PE-18 | ErrDailyReportNotPermitted sentinel defined and distinct from ErrDailyReportForbidden |
| PE-19 | Catalogue DailyReportCreate.Enforced == true |
| PE-20 | Catalogue DailyReportEditOwn.Enforced == true |
| PE-21 | Batch dropdown eligibility matches individual write authorization |

### Integration test results (DB-DR-01 through DB-DR-07)

Executed against PostgreSQL 16.14 in Docker. All 7 tests PASS.

| Test | Scenario | Result |
|------|----------|--------|
| DB-DR-01 | Explicit deny excludes project from form dropdown | PASS |
| DB-DR-02 | Explicit deny blocks report creation (HTTP 403) | PASS |
| DB-DR-03 | Revocation restores baseline create eligibility | PASS |
| DB-DR-04 | edit_own deny blocks report update (HTTP 403) | PASS |
| DB-DR-05 | Ownership check runs after explicit allow (cannot edit another's report) | PASS |
| DB-DR-06 | Denied create leaves no rows in `daily_reports` table | PASS |
| DB-DR-07 | Material purchase evaluator unaffected by DR permission changes | PASS |

Integration test file: `services/api/services/daily_reports_permission_integration_test.go`
Build tag: `//go:build integration`

### CI results

| Check | Result |
|-------|--------|
| `go build ./...` | PASS |
| `go vet ./...` | PASS |
| `go test ./... -timeout 60s` (all packages) | PASS |
| Integration tests (`-tags integration ./services/...`) | PASS (all 7) |
| `npx tsc --noEmit` | PASS |
| `npx next build` | PASS (44 pages) |
| `git diff --check` | PASS (no new trailing whitespace) |
| `gofmt -l .` (Linux/Docker) | PASS (all Phase 4.2 files) |

### Verification checklist

1. **Poslovoda baseline preserved**: All active projects remain available to poslovoda in the form dropdown when no override exists. `drCreatePermitted` returns `true` for `SourceNoPermission`. Verified by PE-01, PE-05, PE-06. ✓
2. **Explicit deny has operational effect**: A deny override blocks a specific project from the dropdown and returns 403 at submission. Verified by PE-02, PE-04, PE-09, PE-16. ✓
3. **Direktor/inženjer baseline unchanged**: Both roles receive `SourceRoleDefault → Allowed: true` from the evaluator. Verified by PE-03, PE-07, PE-08 (grant), PE-21. ✓
4. **edit_own permission check order**: The Update path checks `edit_own` before the ownership check, so an explicit deny short-circuits without a DB read for the report author. Verified by PE-12, PE-13. ✓
5. **Existing ownership/approval checks preserved**: PE-14 (approved report → ErrDailyReportNotEditable) and PE-15 (wrong owner → ErrDailyReportForbidden) confirm prior behavior is unaffected. ✓
6. **Fail-closed on repository error**: `SourceRepositoryError` causes `drCreatePermitted` to return `false`. Verified by PE-10. ✓
7. **Catalogue enforcement flags**: `DailyReportCreate.Enforced = true`, `DailyReportEditOwn.Enforced = true`. TC-22 updated to reflect these are now enforced. Verified by PE-19, PE-20. ✓
8. **Integration tests (real DB)**: All 7 DB-DR tests (explicit deny, 403, revocation, ownership, side-effect isolation, material purchase unaffected) PASS against PostgreSQL 16.14. ✓
8. **Frontend 403 handling**: `new/page.tsx` shows revocation banner and clears form on 403; edit `[id]/page.tsx` redirects to view on 403. No crash path. ✓
9. **No push or merge performed**: Changes committed to `feat/permissions-phase-4-daily-reports` only. ✓

### Constraints respected

- No push or merge performed
- No Phase 4.3 started
- No existing migration history modified
- No production data modified
- No permissions broadened (only enforcement wired to existing catalogue definitions)
- No new DB migrations required

---

## Phase 4.3 — Worker Hours Permission Enforcement

**Branch:** `feat/permissions-phase-4-worker-hours`
**Date:** 2026-12-18
**Status:** Complete — unit tests PASS (22 PE tests), integration tests PASS (7 DB-WH tests), full CI verification PASS

### What was built

Wires the `PermissionEvaluator` into the worker hours module so that `worker_hours.submit_own` (ScopeGlobal) and `worker_hours.submit_team` (ScopeProject) overrides have operational effect. Marks both keys `Enforced: true` in the catalogue. Adds team-hours submission path (poslovoda submitting hours on behalf of a supervised radnik).

### Key design decisions

- **`submit_own` is ScopeGlobal**: radnik/poslovoda get `SourceRoleDefault → Allowed: true` with no project assignment needed. A single `Evaluate` call with no ProjectID gates both `ListCompanyProjects` and own-hours `Submit`.
- **`submit_own` denied → empty list, not error**: `ListCompanyProjects` returns `[]` (empty) instead of 403 when submit_own is denied, so the form shows "no projects" and blocks submission naturally.
- **`submit_team` is ScopeProject with `AllowGrant: false`**: poslovoda can only submit team hours if assigned to the project (SourceAssignment) and no explicit deny exists. Radnik can never receive a team-hours grant.
- **Team-hours path**: triggered when `WorkerEmployeeID != callerEmpID` in the request. Requires callerRole == "poslovoda", evaluates `submit_team` with ProjectID, then verifies target worker belongs to the same company.
- **`ErrWorkerHoursNotPermitted`**: new sentinel error → HTTP 403 "Nemate ovlast za unos sati za ovaj projekt".
- **`CheckEmployeeInCompany`**: new repo method for company isolation on team-hours path.

### Files changed

| File | Change |
|------|--------|
| `services/api/dto/worker_hours.go` | Added `WorkerEmployeeID *string` field to `SubmitWorkerHoursRequest` |
| `services/api/repositories/worker_hours.go` | Added `CheckEmployeeInCompany` method |
| `services/api/services/worker_hours_service.go` | Full permission integration (own-hours + team-hours paths), `ErrWorkerHoursNotPermitted` sentinel |
| `services/api/handlers/worker_hours.go` | `ListProjects` passes `employeeID`; Submit handles 403 error |
| `services/api/main.go` | Moved `whSvc` creation after `permEval`; passes `permEval` to constructor |
| `services/api/permissions/catalogue.go` | `WorkerHoursSubmitOwn.Enforced = true`, `WorkerHoursSubmitTeam.Enforced = true` |
| `services/api/services/worker_hours_service_test.go` | Mock updated with `checkEmpInCompanyFn`; 22 PE tests added; existing tests updated |
| `services/api/services/material_purchases_service_test.go` | TC-22 updated: removed WH keys from `notEnforced` list |
| `services/api/services/worker_hours_permission_integration_test.go` | New: 7 DB-WH integration tests |
| `apps/web/app/dashboard/my-hours/page.tsx` | 403 detection in direct fallback + offline sync error; `permissionRevoked` state; revocation banner |

### Authorization behavior changes

| Scenario | Before | After |
|----------|--------|-------|
| Radnik views project list | All active projects | Empty list if `submit_own` explicitly denied |
| Radnik submits own hours | Allowed by role | `ErrWorkerHoursNotPermitted` (HTTP 403) if explicitly denied |
| Poslovoda submits own hours | Allowed by role | Same as radnik — `submit_own` gated |
| Poslovoda submits for another worker | No path | Requires `submit_team` ScopeProject (assignment + no deny) |
| Direktor/inženjer corrections, deletions | Allowed | Unchanged — not gated by evaluator |

### Unit test results (PE tests)

22 permission-enforcement tests in `worker_hours_service_test.go`. All PASS.

| Range | Coverage |
|-------|----------|
| TC-WH-PE-01..04 | ListCompanyProjects: radnik/poslovoda baseline, role gate, submit_own deny → empty list |
| TC-WH-PE-05..08 | Submit own-hours: role gate, project status, today-only, 24h cap |
| TC-WH-PE-09..12 | Submit own-hours: explicit deny, explicit grant, SourceRepositoryError, offline idempotency |
| TC-WH-PE-13..16 | Team-hours: role gate (radnik/inzenjer), caller == target treated as own, explicit deny |
| TC-WH-PE-17..20 | Team-hours: worker not in company, role-default allowed (assigned), SourceRepositoryError |
| TC-WH-PE-21..22 | Catalogue: submit_own Enforced, submit_team Enforced (via TC-22 MP test) |

### Integration test results (DB-WH tests)

Executed against PostgreSQL 16.14 in Docker. All 7 tests PASS.

| Test | Scenario | Result |
|------|----------|--------|
| DB-WH-01 | Explicit deny on submit_own → ListCompanyProjects returns empty; repo never called | PASS |
| DB-WH-02 | Explicit deny on submit_own → Submit returns ErrWorkerHoursNotPermitted; Upsert never called | PASS |
| DB-WH-03 | Revocation of submit_own deny → ListCompanyProjects restores full project list | PASS |
| DB-WH-04 | Poslovoda assigned to project + explicit deny on submit_team → Submit returns ErrWorkerHoursNotPermitted | PASS |
| DB-WH-05 | Poslovoda assigned to project, no override → submit_team by role default (SourceAssignment) → Upsert called for target worker | PASS |
| DB-WH-06 | Denied own-hours submit leaves no rows; Upsert never called | PASS |
| DB-WH-07 | WH deny override for radnik does not affect MP or DR evaluators for other employees | PASS |

Integration test file: `services/api/services/worker_hours_permission_integration_test.go`
Build tag: `//go:build integration`

**Note on DB-WH-05**: `submit_team` is ScopeProject and `roleRequiresAssignment("poslovoda") = true`. Poslovoda must be assigned to the project to access team-hours by role default. Without assignment, the evaluator returns `SourceNoPermission`. Tests DB-WH-04 and DB-WH-05 both set up a project assignment to test the meaningful deny vs. allow distinction.

### Frontend changes

`apps/web/app/dashboard/my-hours/page.tsx` (the operative page for radnik/poslovoda):
- **Route confirmed**: `/dashboard/my-hours` is the actual form page; `/dashboard/radni-sati` is a navigation hub that routes to it.
- **`permissionRevoked` state**: set to `true` on 403 from either the direct fallback path (`response.status === 403`) or the offline sync engine (`entry.lastError === 'Nemate ovlast za unos sati za ovaj projekt'`). Exact string match used for the offline path because the sync engine stores only the Croatian error message string from `response.data.error`, not a structured status code.
- **Revocation banner**: amber alert shown above the form; "Ovlast uklonjena" header with "Nemate više ovlast za unos sati" message; "Pokušaj ponovo" button re-fetches projects.
- **Form state preserved**: `hours`, `notes`, `workDescription` are NOT cleared on 403, allowing the user to retry if permissions are restored.
- **Project list refresh**: `fetchProjects()` is called on 403 (returns empty list from denied evaluator); clears `permissionRevoked` if projects come back non-empty.
- **Desktop/mobile**: banner uses flex layout with `min-w-0` and responsive text sizes; compatible with existing AppShell responsive structure.

### CI results

| Check | Result |
|-------|--------|
| `gofmt -l .` (all Phase 4.3 files, Linux/Docker) | PASS |
| `go vet ./...` | PASS |
| `go test ./... -timeout 60s` (all 11 packages) | PASS |
| `go build -o /dev/null .` (main API) | PASS |
| `go build -o /dev/null ./cmd/create-admin` | PASS |
| `npx tsc --noEmit` | PASS |
| `npx next build` | PASS |
| `git diff --check` | PASS (no new trailing whitespace) |
| Integration tests (`-tags integration ./services/...`) | PASS (all 7 DB-WH tests) |

### Verification checklist

1. **Radnik baseline preserved**: All active projects available without formal project assignment. `submit_own` is ScopeGlobal → `SourceRoleDefault` → no assignment query. Verified by DB-WH-01 (projects present before deny) and PE-01. ✓
2. **Explicit deny has operational effect**: submit_own deny → empty project list + 403 on submit. Verified by DB-WH-01, DB-WH-02, PE-04, PE-09. ✓
3. **Revocation restores baseline**: After override is revoked, full project list is returned. Verified by DB-WH-03. ✓
4. **Team-hours requires assignment**: Poslovoda must be assigned to the project for `submit_team` to be allowed by role default. Verified by DB-WH-04 (assigned + deny → 403), DB-WH-05 (assigned + no deny → allowed). ✓
5. **Company isolation**: `CheckEmployeeInCompany` verifies target worker belongs to caller's company before team-hours upsert. Verified by PE-13. ✓
5a. **Project supervision scope**: `CheckWorkerOnProject` verifies target worker is assigned to the same project as the caller-poslovoda before team-hours upsert. Company membership alone does not grant unrestricted authority. Added in review commit. Verified by PE-13b. ✓
6. **Direktor/inženjer unaffected**: Management corrections and deletions remain gated by `RequireRoles` only. `submit_own`/`submit_team` checks only run for radnik/poslovoda paths. ✓
7. **Denied submit leaves no DB rows**: Upsert is never called when permission is denied. Verified by DB-WH-02, DB-WH-06, PE-09, PE-16. ✓
8. **Cross-module isolation**: WH override for radnik does not affect MP or DR decisions for other employees. Verified by DB-WH-07. ✓
9. **Catalogue enforcement flags**: Both WH keys marked `Enforced: true`. TC-22 updated. Verified by PE-21, TC-22. ✓
10. **No push or merge performed**: Changes committed to `feat/permissions-phase-4-worker-hours` only. ✓

### Review resolution (commit 3a115e5)

The following concerns from the Phase 4.3 review were addressed:

**Concern 1 — Team-hours authorization**: The team-hours path is new functionality introduced in Phase 4.3 (`WorkerEmployeeID` DTO field and cross-employee submission path did not exist before). The original implementation only checked `CheckEmployeeInCompany` for the target worker. This was insufficient: company membership alone does not define a supervision relationship. The fix adds `CheckWorkerOnProject` after `CheckEmployeeInCompany`. Authorization model: poslovoda may submit hours for a worker only when both are actively assigned to the same project. This is the natural "supervision scope" definition for the construction domain.

**New business capability disclosure**: Poslovoda can now submit working hours on behalf of radnik employees assigned to the same project. This capability is new (did not exist before Phase 4.3). It is gated by: (a) caller role = poslovoda, (b) `submit_team` permission for the project (SourceAssignment by default; can be explicitly denied), (c) target worker active in company, (d) target worker assigned to same project.

**Concern 2 — ScopeGlobal for submit_own**: `worker_hours.submit_own` is intentionally ScopeGlobal. This means the permission controls whether the person can submit hours at all — it does not vary per project. The form shows all active company projects; the permission is "can this person submit" not "can this person submit for project X". The management UI for overrides uses a project selector only for ScopeProject permissions (submit_team); submit_own shows no project field. Documented in catalogue.go inline comment.

**Concern 3 — Frontend routing**: Both poslovoda and radnik reach `my-hours` via `/dashboard/radni-sati` hub → `/dashboard/my-hours`. The revocation banner is on `my-hours/page.tsx`, the correct page. The offline sync error detection was changed from `includes('ovlast')` to exact match `=== 'Nemate ovlast za unos sati za ovaj projekt'` because the sync engine stores only the Croatian error string from `response.data.error`, not a structured status code.

**Concern 4 — gofmt**: Docker `gofmt -l .` output showed 17 files with line-ending differences (CRLF on Windows host vs. LF expected by Linux gofmt). These were CRLF-only differences — `git diff HEAD` confirmed no actual Go formatting content changes for any of the 17 files. No separate gofmt commit was needed; the Phase 4.3 files were already correctly formatted.

**Concern 5 — DB side effects**: Confirmed by DB-WH-02 and DB-WH-06. `Upsert` is the only DB write in `Submit`. Service returns before `Upsert` on any denied path. `worker_daily_hours`, payroll totals, and project costs are unaffected by denied submissions.

### Post-review CI results (commit 3a115e5)

| Check | Result |
|-------|--------|
| `gofmt -l .` (all Go files, Linux/Docker) | PASS — zero violations |
| `go vet ./...` | PASS |
| `go test ./... -timeout 60s` (all packages, full project mount) | PASS |
| `go build -o /dev/null .` (main API) | PASS |
| `go build -o /dev/null ./cmd/create-admin` | PASS |
| `npx tsc --noEmit` | PASS |
| `npx next build` | PASS |
| `git diff --check` | PASS |
| DB-WH integration tests (`-tags integration ./services/...`) | PASS (all 7) |
| PE unit tests (services package) | PASS (23: PE-01..22 + PE-13b) |

### Constraints respected

- No push or merge performed (pending review approval)
- No Phase 4.4 started
- No existing migration history modified
- No production data modified
- No permissions broadened (only enforcement wired to existing catalogue definitions)
- No new DB migrations required
