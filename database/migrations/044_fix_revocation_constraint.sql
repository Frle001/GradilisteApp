-- Phase 2.1 correction: replace chk_epo_revoked_after_start with
-- chk_epo_revoked_after_created.
--
-- Migration 043 was applied to the local dev database with the old constraint
-- before this correction was identified. Production has not yet received 043,
-- so production gets the corrected constraint directly from 043 and does not
-- need this migration.
--
-- This migration is required only for environments where 043 was already applied
-- (i.e., the local development database).
--
-- Old: revoked_at > valid_from
--   Problem: blocks pre-activation cancellation of future-dated grants, and
--   blocks immediate revocation within the same transaction (same now()).
--
-- New: revoked_at >= created_at
--   Allows: immediate revocation, pre-activation cancellation, post-expiry
--   revocation. Prevents: backdating revocation before record creation.

BEGIN;

ALTER TABLE employee_permission_overrides
    DROP CONSTRAINT IF EXISTS chk_epo_revoked_after_start;

ALTER TABLE employee_permission_overrides
    ADD CONSTRAINT chk_epo_revoked_after_created
    CHECK (revoked_at IS NULL OR revoked_at >= created_at);

COMMIT;
