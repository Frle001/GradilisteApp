-- Phase 2.1 correction: replace chk_epo_revoked_after_start with
-- chk_epo_revoked_after_created.
--
-- Context:
--   Migration 043 was originally applied to the local dev database with the
--   constraint chk_epo_revoked_after_start (revoked_at > valid_from). After
--   the problem was identified, 043 was updated with the corrected constraint
--   chk_epo_revoked_after_created (revoked_at >= created_at).
--
-- This migration is idempotent:
--   - Environments where 043 was applied with the OLD constraint (local dev):
--     drops chk_epo_revoked_after_start, adds chk_epo_revoked_after_created.
--   - Environments where 043 was applied with the NEW constraint, or where 043
--     has not yet been applied (fresh install, production): the DO block detects
--     that chk_epo_revoked_after_start does not exist and exits as a no-op.
--
-- Production applies 043 directly and does not need this migration.
--
-- Old: revoked_at > valid_from
--   Problem: blocks pre-activation cancellation of future-dated grants, and
--   blocks immediate revocation within the same transaction (same now()).
--
-- New: revoked_at >= created_at
--   Allows: immediate revocation, pre-activation cancellation, post-expiry
--   revocation. Prevents: backdating revocation before record creation.

BEGIN;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'chk_epo_revoked_after_start'
          AND conrelid = 'employee_permission_overrides'::regclass
    ) THEN
        ALTER TABLE employee_permission_overrides
            DROP CONSTRAINT chk_epo_revoked_after_start;
        ALTER TABLE employee_permission_overrides
            ADD CONSTRAINT chk_epo_revoked_after_created
            CHECK (revoked_at IS NULL OR revoked_at >= created_at);
        RAISE NOTICE 'migration 044: replaced chk_epo_revoked_after_start with chk_epo_revoked_after_created';
    ELSE
        RAISE NOTICE 'migration 044: chk_epo_revoked_after_start not found — schema already correct, no-op';
    END IF;
END;
$$;

COMMIT;
