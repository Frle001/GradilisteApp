package repositories

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrOverrideDuplicate is returned when an active override with the same
// (company, employee, project, key, effect) already exists.
var ErrOverrideDuplicate = errors.New("an active override already exists for this combination")

// ErrOverrideNotFound is returned when the requested override does not exist
// or does not belong to the caller's company.
var ErrOverrideNotFound = errors.New("permission override not found")

// ErrNotExpired is returned by ReplaceExpired when the target override is still
// active or has not yet started — it must be explicitly revoked instead.
var ErrNotExpired = errors.New("permission override is not expired")

// ErrOverrideAlreadyRevoked is returned by RevokeWithTx when the override is
// already revoked, allowing callers to distinguish it from ErrOverrideNotFound.
var ErrOverrideAlreadyRevoked = errors.New("permission override is already revoked")

// PermissionOverrideRepository defines the data access contract.
//
// Design note: every method accepts companyID as an explicit parameter rather
// than relying on the caller to embed it in filter structs. This makes
// company-scoping visible at the call site and prevents accidental omission.
//
// The interface is intentionally narrow for Phase 2.1 (no resolver methods).
// Phase 2.2 will add Can(ctx, actor, key, projectID) using these primitives.
type PermissionOverrideRepository interface {
	// Create inserts a new override and returns the created row.
	// Returns ErrOverrideDuplicate if an active row with the same
	// (company, employee, project, key, effect) already exists.
	Create(ctx context.Context, companyID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (dto.PermissionOverride, error)

	// ListByEmployee returns all overrides for an employee, ordered by
	// created_at DESC. Active-only filters to revoked_at IS NULL.
	ListByEmployee(ctx context.Context, companyID, employeeID string, activeOnly bool) ([]dto.PermissionOverride, error)

	// ListByProject returns all overrides for a project, ordered by
	// created_at DESC. Active-only filters to revoked_at IS NULL.
	ListByProject(ctx context.Context, companyID, projectID string, activeOnly bool) ([]dto.PermissionOverride, error)

	// GetActiveForEmployee returns all currently valid overrides for an employee.
	// "Currently valid" means: revoked_at IS NULL AND valid_from <= now AND
	// (valid_until IS NULL OR valid_until > now).
	// This is the hot path for the future permission resolver.
	GetActiveForEmployee(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error)

	// Revoke marks an override as revoked. Returns ErrOverrideNotFound if the
	// override does not exist, is already revoked, or belongs to another company.
	Revoke(ctx context.Context, companyID, overrideID, revokedByUserID string) error

	// GetByID returns a single override. Returns ErrOverrideNotFound if not
	// found or company mismatch.
	GetByID(ctx context.Context, companyID, overrideID string) (dto.PermissionOverride, error)

	// ReplaceExpired atomically revokes an expired override and creates a new
	// one in its place, preserving the history of both records.
	// Returns ErrNotExpired if the target override is still active or future-dated.
	// Returns ErrOverrideNotFound if the override doesn't exist or belongs to
	// another company.
	// Returns ErrOverrideDuplicate if another active override for the same
	// (company, employee, project, key, effect) already exists.
	// Concurrent calls on the same override are serialised via FOR UPDATE.
	ReplaceExpired(ctx context.Context, companyID, expiredOverrideID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (dto.PermissionOverride, error)

	// CreateWithTx inserts a new override within the given transaction.
	// Returns the new override's UUID, or ErrOverrideDuplicate on conflict.
	CreateWithTx(ctx context.Context, tx pgx.Tx, companyID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error)

	// RevokeWithTx revokes an override within the given transaction using SELECT
	// FOR UPDATE. Returns ErrOverrideNotFound if not found or wrong company.
	// Returns ErrOverrideAlreadyRevoked if the override is already revoked.
	RevokeWithTx(ctx context.Context, tx pgx.Tx, companyID, overrideID, revokedByUserID string) error

	// ReplaceExpiredWithTx checks expiry, revokes the expired override, and
	// inserts a replacement — all within the given transaction.
	// Returns the new override's UUID on success.
	// Returns ErrOverrideNotFound if the target doesn't exist or is already revoked.
	// Returns ErrNotExpired if the target is still active or future-dated.
	// Returns ErrOverrideDuplicate if another active override for the same
	// (company, employee, project, key, effect) already exists.
	ReplaceExpiredWithTx(ctx context.Context, tx pgx.Tx, companyID, expiredOverrideID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error)

	// ListHistory returns all overrides (active and revoked) for an employee,
	// ordered by created_at DESC. Equivalent to ListByEmployee with activeOnly=false.
	ListHistory(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error)
}

// permissionOverrideRepo is the pgx implementation.
type permissionOverrideRepo struct {
	db *pgxpool.Pool
}

// NewPermissionOverrideRepository returns a live database implementation.
func NewPermissionOverrideRepository(db *pgxpool.Pool) PermissionOverrideRepository {
	return &permissionOverrideRepo{db: db}
}

// ── SQL constants ─────────────────────────────────────────────────────────────

// overrideSelectCols is the column list shared across SELECT queries.
// The granted_by_name column concatenates the granting user's employee names.
const overrideSelectCols = `
    epo.id,
    epo.company_id,
    epo.employee_id,
    epo.project_id,
    epo.permission_key,
    epo.effect,
    epo.valid_from,
    epo.valid_until,
    epo.granted_by,
    COALESCE(ge.first_name || ' ' || ge.last_name, epo.granted_by::text) AS granted_by_name,
    epo.reason,
    epo.created_at,
    epo.revoked_at,
    epo.revoked_by`

const overrideJoin = `
    FROM employee_permission_overrides epo
    LEFT JOIN users gu ON gu.id = epo.granted_by AND gu.company_id = epo.company_id
    LEFT JOIN employees ge ON ge.id = gu.employee_id AND ge.company_id = epo.company_id`

// ── Create ────────────────────────────────────────────────────────────────────

const overrideInsertSQL = `
INSERT INTO employee_permission_overrides
    (company_id, employee_id, project_id, permission_key, effect,
     valid_from, valid_until, granted_by, reason)
VALUES
    ($1::uuid, $2::uuid, $3::uuid, $4, $5,
     COALESCE($6, now()), $7, $8::uuid, $9)
RETURNING id, created_at`

func (r *permissionOverrideRepo) Create(ctx context.Context, companyID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (dto.PermissionOverride, error) {
	var id string
	var createdAt time.Time

	err := r.db.QueryRow(ctx, overrideInsertSQL,
		companyID,
		req.EmployeeID,
		req.ProjectID,
		req.PermissionKey,
		req.Effect,
		req.ValidFrom,
		req.ValidUntil,
		grantedByUserID,
		req.Reason,
	).Scan(&id, &createdAt)
	if err != nil {
		if isUniqueViolation(err) {
			return dto.PermissionOverride{}, ErrOverrideDuplicate
		}
		return dto.PermissionOverride{}, fmt.Errorf("create permission override: %w", err)
	}

	return r.GetByID(ctx, companyID, id)
}

// ── ListByEmployee ────────────────────────────────────────────────────────────

func (r *permissionOverrideRepo) ListByEmployee(ctx context.Context, companyID, employeeID string, activeOnly bool) ([]dto.PermissionOverride, error) {
	q := `SELECT` + overrideSelectCols + overrideJoin + `
    WHERE epo.company_id = $1::uuid
      AND epo.employee_id = $2::uuid`
	if activeOnly {
		q += `
      AND epo.revoked_at IS NULL`
	}
	q += `
    ORDER BY epo.created_at DESC`

	rows, err := r.db.Query(ctx, q, companyID, employeeID)
	if err != nil {
		return nil, fmt.Errorf("list overrides by employee: %w", err)
	}
	return scanOverrides(rows)
}

// ── ListByProject ─────────────────────────────────────────────────────────────

func (r *permissionOverrideRepo) ListByProject(ctx context.Context, companyID, projectID string, activeOnly bool) ([]dto.PermissionOverride, error) {
	q := `SELECT` + overrideSelectCols + overrideJoin + `
    WHERE epo.company_id = $1::uuid
      AND epo.project_id = $2::uuid`
	if activeOnly {
		q += `
      AND epo.revoked_at IS NULL`
	}
	q += `
    ORDER BY epo.created_at DESC`

	rows, err := r.db.Query(ctx, q, companyID, projectID)
	if err != nil {
		return nil, fmt.Errorf("list overrides by project: %w", err)
	}
	return scanOverrides(rows)
}

// ── GetActiveForEmployee ──────────────────────────────────────────────────────

const overrideActiveSQL = `SELECT` + overrideSelectCols + overrideJoin + `
    WHERE epo.company_id = $1::uuid
      AND epo.employee_id = $2::uuid
      AND epo.revoked_at IS NULL
      AND epo.valid_from <= now()
      AND (epo.valid_until IS NULL OR epo.valid_until > now())
    ORDER BY epo.project_id NULLS LAST, epo.permission_key`

func (r *permissionOverrideRepo) GetActiveForEmployee(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error) {
	rows, err := r.db.Query(ctx, overrideActiveSQL, companyID, employeeID)
	if err != nil {
		return nil, fmt.Errorf("get active overrides: %w", err)
	}
	return scanOverrides(rows)
}

// ── Revoke ────────────────────────────────────────────────────────────────────

const overrideRevokeSQL = `
UPDATE employee_permission_overrides
SET    revoked_at = now(),
       revoked_by = $3::uuid
WHERE  id         = $1::uuid
  AND  company_id = $2::uuid
  AND  revoked_at IS NULL`

func (r *permissionOverrideRepo) Revoke(ctx context.Context, companyID, overrideID, revokedByUserID string) error {
	tag, err := r.db.Exec(ctx, overrideRevokeSQL, overrideID, companyID, revokedByUserID)
	if err != nil {
		return fmt.Errorf("revoke permission override: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrOverrideNotFound
	}
	return nil
}

// ── GetByID ───────────────────────────────────────────────────────────────────

const overrideGetByIDSQL = `SELECT` + overrideSelectCols + overrideJoin + `
    WHERE epo.id = $1::uuid
      AND epo.company_id = $2::uuid`

func (r *permissionOverrideRepo) GetByID(ctx context.Context, companyID, overrideID string) (dto.PermissionOverride, error) {
	rows, err := r.db.Query(ctx, overrideGetByIDSQL, overrideID, companyID)
	if err != nil {
		return dto.PermissionOverride{}, fmt.Errorf("get override by id: %w", err)
	}
	overrides, err := scanOverrides(rows)
	if err != nil {
		return dto.PermissionOverride{}, err
	}
	if len(overrides) == 0 {
		return dto.PermissionOverride{}, ErrOverrideNotFound
	}
	return overrides[0], nil
}

// ── ReplaceExpired ────────────────────────────────────────────────────────────

// overrideCheckExpiredSQL locks the target row and returns its validity window
// and revocation state. Used exclusively by ReplaceExpired.
const overrideCheckExpiredSQL = `
SELECT valid_until, revoked_at
FROM   employee_permission_overrides
WHERE  id         = $1::uuid
  AND  company_id = $2::uuid
FOR UPDATE`

const overrideRevokeByIDSQL = `
UPDATE employee_permission_overrides
SET    revoked_at = now(),
       revoked_by = $3::uuid
WHERE  id         = $1::uuid
  AND  company_id = $2::uuid`

func (r *permissionOverrideRepo) ReplaceExpired(ctx context.Context, companyID, expiredOverrideID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (dto.PermissionOverride, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return dto.PermissionOverride{}, fmt.Errorf("begin replace-expired transaction: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Lock the row and check its state.
	var validUntil *time.Time
	var revokedAt *time.Time
	err = tx.QueryRow(ctx, overrideCheckExpiredSQL, expiredOverrideID, companyID).
		Scan(&validUntil, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return dto.PermissionOverride{}, ErrOverrideNotFound
		}
		return dto.PermissionOverride{}, fmt.Errorf("lock expired override: %w", err)
	}
	if revokedAt != nil {
		// Already revoked — treat as not found so the caller doesn't re-revoke.
		return dto.PermissionOverride{}, ErrOverrideNotFound
	}
	if validUntil == nil || !time.Now().After(*validUntil) {
		// Active or future-dated: must use Revoke instead.
		return dto.PermissionOverride{}, ErrNotExpired
	}

	// Revoke the expired row.
	_, err = tx.Exec(ctx, overrideRevokeByIDSQL, expiredOverrideID, companyID, grantedByUserID)
	if err != nil {
		return dto.PermissionOverride{}, fmt.Errorf("revoke expired override: %w", err)
	}

	// Insert the replacement.
	var newID string
	var newCreatedAt time.Time
	err = tx.QueryRow(ctx, overrideInsertSQL,
		companyID, req.EmployeeID, req.ProjectID, req.PermissionKey, req.Effect,
		req.ValidFrom, req.ValidUntil, grantedByUserID, req.Reason,
	).Scan(&newID, &newCreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return dto.PermissionOverride{}, ErrOverrideDuplicate
		}
		return dto.PermissionOverride{}, fmt.Errorf("insert replacement override: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return dto.PermissionOverride{}, fmt.Errorf("commit replace-expired: %w", err)
	}

	// Read back through the pool so the full join (granted_by_name) is populated.
	return r.GetByID(ctx, companyID, newID)
}

// ── Tx methods ────────────────────────────────────────────────────────────────

// CreateWithTx inserts a new override within the caller's transaction.
func (r *permissionOverrideRepo) CreateWithTx(ctx context.Context, tx pgx.Tx, companyID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error) {
	var id string
	var createdAt time.Time
	err := tx.QueryRow(ctx, overrideInsertSQL,
		companyID,
		req.EmployeeID,
		req.ProjectID,
		req.PermissionKey,
		req.Effect,
		req.ValidFrom,
		req.ValidUntil,
		grantedByUserID,
		req.Reason,
	).Scan(&id, &createdAt)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrOverrideDuplicate
		}
		return "", fmt.Errorf("create permission override with tx: %w", err)
	}
	return id, nil
}

// overrideCheckRevokedSQL locks the target row and returns its revocation state.
const overrideCheckRevokedSQL = `
SELECT revoked_at
FROM   employee_permission_overrides
WHERE  id         = $1::uuid
  AND  company_id = $2::uuid
FOR UPDATE`

// RevokeWithTx revokes an override within the caller's transaction.
// Uses SELECT FOR UPDATE to prevent concurrent double-revocations.
func (r *permissionOverrideRepo) RevokeWithTx(ctx context.Context, tx pgx.Tx, companyID, overrideID, revokedByUserID string) error {
	var revokedAt *time.Time
	err := tx.QueryRow(ctx, overrideCheckRevokedSQL, overrideID, companyID).Scan(&revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrOverrideNotFound
		}
		return fmt.Errorf("lock override for revoke: %w", err)
	}
	if revokedAt != nil {
		return ErrOverrideAlreadyRevoked
	}
	_, err = tx.Exec(ctx, overrideRevokeByIDSQL, overrideID, companyID, revokedByUserID)
	if err != nil {
		return fmt.Errorf("revoke override with tx: %w", err)
	}
	return nil
}

// ReplaceExpiredWithTx revokes an expired override and inserts a replacement
// within the caller's transaction.
func (r *permissionOverrideRepo) ReplaceExpiredWithTx(ctx context.Context, tx pgx.Tx, companyID, expiredOverrideID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error) {
	var validUntil *time.Time
	var revokedAt *time.Time
	err := tx.QueryRow(ctx, overrideCheckExpiredSQL, expiredOverrideID, companyID).
		Scan(&validUntil, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrOverrideNotFound
		}
		return "", fmt.Errorf("lock expired override: %w", err)
	}
	if revokedAt != nil {
		return "", ErrOverrideNotFound // already revoked — treat as not found
	}
	if validUntil == nil || !time.Now().After(*validUntil) {
		return "", ErrNotExpired
	}

	_, err = tx.Exec(ctx, overrideRevokeByIDSQL, expiredOverrideID, companyID, grantedByUserID)
	if err != nil {
		return "", fmt.Errorf("revoke expired override in tx: %w", err)
	}

	var newID string
	var newCreatedAt time.Time
	err = tx.QueryRow(ctx, overrideInsertSQL,
		companyID, req.EmployeeID, req.ProjectID, req.PermissionKey, req.Effect,
		req.ValidFrom, req.ValidUntil, grantedByUserID, req.Reason,
	).Scan(&newID, &newCreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return "", ErrOverrideDuplicate
		}
		return "", fmt.Errorf("insert replacement override in tx: %w", err)
	}
	return newID, nil
}

// ListHistory returns all overrides for an employee, including revoked ones.
func (r *permissionOverrideRepo) ListHistory(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error) {
	return r.ListByEmployee(ctx, companyID, employeeID, false)
}

// ── helpers ───────────────────────────────────────────────────────────────────

func scanOverrides(rows pgx.Rows) ([]dto.PermissionOverride, error) {
	defer rows.Close()
	out := make([]dto.PermissionOverride, 0)
	for rows.Next() {
		var o dto.PermissionOverride
		if err := rows.Scan(
			&o.ID, &o.CompanyID, &o.EmployeeID, &o.ProjectID,
			&o.PermissionKey, &o.Effect,
			&o.ValidFrom, &o.ValidUntil,
			&o.GrantedBy, &o.GrantedByName,
			&o.Reason, &o.CreatedAt,
			&o.RevokedAt, &o.RevokedBy,
		); err != nil {
			return nil, fmt.Errorf("scan permission override: %w", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate permission overrides: %w", err)
	}
	return out, nil
}

// isUniqueViolation returns true if err is a PostgreSQL unique-constraint violation.
func isUniqueViolation(err error) bool {
	// pgconn.PgError code 23505 = unique_violation
	type pgErr interface{ SQLState() string }
	var pe pgErr
	if errors.As(err, &pe) {
		return pe.SQLState() == "23505"
	}
	return false
}
