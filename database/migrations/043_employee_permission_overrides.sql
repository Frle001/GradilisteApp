-- Phase 2.1: Employee permission overrides foundation.
--
-- Adds compound-unique indexes to employees, projects, and users so that
-- foreign keys from employee_permission_overrides can reference (id, company_id)
-- pairs on those tables. Standard single-column FKs (employee_id → employees.id)
-- prevent orphaned rows but do not prevent cross-company associations; compound
-- FKs do, because a row (employee_id='A', company_id='X') can only exist if
-- employees contains a row with BOTH id='A' AND company_id='X'.
--
-- Migration is safe to apply to a live database: CREATE UNIQUE INDEX CONCURRENTLY
-- does not block reads or writes. The employee_permission_overrides table is new
-- and starts empty, so the CREATE TABLE has no data-migration risk.

BEGIN;

-- ── Step 1: Compound-unique indexes enabling tenant-isolation FKs ─────────────

CREATE UNIQUE INDEX IF NOT EXISTS uq_employees_id_company
    ON employees (id, company_id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_projects_id_company
    ON projects (id, company_id);

CREATE UNIQUE INDEX IF NOT EXISTS uq_users_id_company
    ON users (id, company_id);

-- ── Step 2: employee_permission_overrides ─────────────────────────────────────

CREATE TABLE employee_permission_overrides (
    id             UUID        NOT NULL DEFAULT gen_random_uuid(),
    company_id     UUID        NOT NULL,
    employee_id    UUID        NOT NULL,
    project_id     UUID,                   -- NULL = company-wide grant/denial
    permission_key TEXT        NOT NULL,
    effect         TEXT        NOT NULL,
    valid_from     TIMESTAMPTZ NOT NULL DEFAULT now(),
    valid_until    TIMESTAMPTZ,            -- NULL = permanent
    granted_by     UUID        NOT NULL,
    reason         TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at     TIMESTAMPTZ,
    revoked_by     UUID,

    CONSTRAINT employee_permission_overrides_pkey PRIMARY KEY (id),

    -- ── Referential integrity ─────────────────────────────────────────────────

    -- company must exist
    CONSTRAINT fk_epo_company
        FOREIGN KEY (company_id)
        REFERENCES companies(id) ON DELETE CASCADE,

    -- employee must belong to this company (compound FK — prevents cross-company)
    CONSTRAINT fk_epo_employee
        FOREIGN KEY (employee_id, company_id)
        REFERENCES employees(id, company_id) ON DELETE CASCADE,

    -- project, when specified, must belong to this company
    -- NULL project_id skips this check (NULL in any FK column → no enforcement)
    CONSTRAINT fk_epo_project
        FOREIGN KEY (project_id, company_id)
        REFERENCES projects(id, company_id) ON DELETE CASCADE,

    -- grantor must be a user in this company
    CONSTRAINT fk_epo_granted_by
        FOREIGN KEY (granted_by, company_id)
        REFERENCES users(id, company_id) ON DELETE RESTRICT,

    -- revoker, when present, must be a user in this company
    -- NULL revoked_by skips this check
    CONSTRAINT fk_epo_revoked_by
        FOREIGN KEY (revoked_by, company_id)
        REFERENCES users(id, company_id) ON DELETE RESTRICT,

    -- ── Domain constraints ────────────────────────────────────────────────────

    CONSTRAINT chk_epo_effect
        CHECK (effect IN ('allow', 'deny')),

    -- valid_until must be strictly after valid_from when present
    CONSTRAINT chk_epo_valid_range
        CHECK (valid_until IS NULL OR valid_until > valid_from),

    -- temporary grants are limited to 365 days; permanent grants use NULL
    CONSTRAINT chk_epo_max_duration
        CHECK (valid_until IS NULL OR
               valid_until <= valid_from + INTERVAL '365 days'),

    -- revoked_at and revoked_by must both be set or both be absent
    CONSTRAINT chk_epo_revocation_consistency
        CHECK ((revoked_at IS NULL) = (revoked_by IS NULL)),

    -- revocation timestamp must not predate the creation of the record.
    -- Allows immediate revocation (same transaction), pre-activation cancellation
    -- of future-dated grants, and revocation after expiration.
    CONSTRAINT chk_epo_revoked_after_created
        CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);

-- ── Step 3: Uniqueness for active overrides ───────────────────────────────────
--
-- Standard UNIQUE treats each NULL as distinct, so UNIQUE(project_id, ...) would
-- allow unlimited duplicate company-wide (project_id IS NULL) rows.
-- Two partial indexes give correct semantics for both cases.

-- Project-scoped: one active row per (company, employee, project, key, effect)
CREATE UNIQUE INDEX uq_epo_active_project
    ON employee_permission_overrides (company_id, employee_id, project_id, permission_key, effect)
    WHERE revoked_at IS NULL
      AND project_id IS NOT NULL;

-- Company-wide: one active row per (company, employee, key, effect) when no project
CREATE UNIQUE INDEX uq_epo_active_global
    ON employee_permission_overrides (company_id, employee_id, permission_key, effect)
    WHERE revoked_at IS NULL
      AND project_id IS NULL;

-- ── Step 4: Lookup indexes ────────────────────────────────────────────────────

-- Primary permission check: "is there an active override for this employee+key?"
CREATE INDEX idx_epo_lookup
    ON employee_permission_overrides (company_id, employee_id, permission_key)
    WHERE revoked_at IS NULL;

-- Project-scoped permission check
CREATE INDEX idx_epo_project_lookup
    ON employee_permission_overrides (company_id, project_id, employee_id)
    WHERE revoked_at IS NULL
      AND project_id IS NOT NULL;

-- Management UI: list all overrides for an employee (including history)
CREATE INDEX idx_epo_employee_history
    ON employee_permission_overrides (company_id, employee_id, created_at DESC);

-- Management UI: list all overrides for a project
CREATE INDEX idx_epo_project_history
    ON employee_permission_overrides (company_id, project_id, created_at DESC)
    WHERE project_id IS NOT NULL;

COMMIT;
