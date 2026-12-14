-- Phase 1.2: Drop the partial unique index that enforced at most one active
-- poslovoda per project per company. Multiple active poslovodas on the same
-- project are now supported. The service layer enforces uniqueness per
-- (project, employee) pair via the existing UNIQUE(project_id, employee_id,
-- company_id) constraint on project_assignments.
BEGIN;
DROP INDEX IF EXISTS uq_project_active_poslovoda;
COMMIT;
