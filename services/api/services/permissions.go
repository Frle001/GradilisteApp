package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ── Permission-specific sentinel errors ───────────────────────────────────────

var (
	ErrPermTargetInactive  = errors.New("target employee is inactive")
	ErrPermProtectedRole   = errors.New("cannot manage permissions for this role")
	ErrPermSelf            = errors.New("cannot modify your own permissions")
	ErrPermNotGrantable    = errors.New("permission key does not allow grant overrides")
	ErrPermNotDeniable     = errors.New("permission key does not allow deny overrides")
	ErrPermRoleCeiling     = errors.New("permission ceiling exceeded for target role")
	ErrPermConflict        = errors.New("active or scheduled override already exists")
	ErrPermAlreadyRevoked  = errors.New("override is already revoked")
	ErrPermProjectInactive = errors.New("project is not active")
	ErrPermProjectNotFound = errors.New("project not found in this company")
)

// ── Narrow repository interfaces ──────────────────────────────────────────────

type permOverrideRepo interface {
	CreateWithTx(ctx context.Context, tx pgx.Tx, companyID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error)
	RevokeWithTx(ctx context.Context, tx pgx.Tx, companyID, overrideID, revokedByUserID string) error
	ReplaceExpiredWithTx(ctx context.Context, tx pgx.Tx, companyID, expiredOverrideID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error)
	GetByID(ctx context.Context, companyID, overrideID string) (dto.PermissionOverride, error)
	ListByEmployee(ctx context.Context, companyID, employeeID string, activeOnly bool) ([]dto.PermissionOverride, error)
	ListHistory(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error)
}

type permEmpRepo interface {
	GetByID(ctx context.Context, companyID, id string) (*repositories.Employee, error)
}

type permProjRepo interface {
	GetByID(ctx context.Context, companyID, id string) (*repositories.Project, error)
}

type permAuditRepo interface {
	LogWithTx(ctx context.Context, tx pgx.Tx, p repositories.AuditParams) error
}

// ── Service ───────────────────────────────────────────────────────────────────

// PermissionManagementService manages permission overrides for employees.
// Only direktor and inzenjer callers may use the mutating methods; this is
// enforced at the route layer. The service enforces target-role restrictions
// (poslovoda and radnik only) and catalogue constraints.
type PermissionManagementService struct {
	beginTx   func(context.Context) (pgx.Tx, error)
	overrides permOverrideRepo
	empRepo   permEmpRepo
	projRepo  permProjRepo
	auditRepo permAuditRepo
	evaluator permissions.PermissionEvaluator
}

// NewPermissionManagementService wires the service with its dependencies.
func NewPermissionManagementService(
	db *pgxpool.Pool,
	overrides permOverrideRepo,
	empRepo permEmpRepo,
	projRepo permProjRepo,
	auditRepo permAuditRepo,
	evaluator permissions.PermissionEvaluator,
) *PermissionManagementService {
	return &PermissionManagementService{
		beginTx:   db.Begin,
		overrides: overrides,
		empRepo:   empRepo,
		projRepo:  projRepo,
		auditRepo: auditRepo,
		evaluator: evaluator,
	}
}

// GetCatalogue returns the full permission catalogue.
func (s *PermissionManagementService) GetCatalogue() []permissions.Definition {
	return permissions.All()
}

// ListActiveOverrides returns non-revoked overrides for an employee.
func (s *PermissionManagementService) ListActiveOverrides(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error) {
	return s.overrides.ListByEmployee(ctx, companyID, employeeID, true)
}

// ListHistory returns all overrides (active and revoked) for an employee.
func (s *PermissionManagementService) ListHistory(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error) {
	return s.overrides.ListHistory(ctx, companyID, employeeID)
}

// EffectivePermissions returns a preview of all catalogue permissions for the
// target employee, evaluated using the permission evaluator.
func (s *PermissionManagementService) EffectivePermissions(ctx context.Context, companyID, targetEmployeeID string, projectID *string) ([]permissions.EffectivePermissionEntry, error) {
	target, err := s.empRepo.GetByID(ctx, companyID, targetEmployeeID)
	if err != nil {
		return nil, ErrNotFound
	}
	actor := permissions.EvaluatorActor{
		EmployeeID: target.ID,
		CompanyID:  companyID,
		Role:       target.Role,
		Active:     target.Active,
	}
	return s.evaluator.EffectivePermissions(ctx, actor, projectID), nil
}

// GrantOverride creates a new permission override for a target employee.
// actorEmployeeID prevents self-modification; actorUserID is stored as granted_by.
func (s *PermissionManagementService) GrantOverride(
	ctx context.Context,
	companyID, actorUserID, actorEmployeeID string,
	targetEmployeeID string,
	req dto.CreateOverrideHTTPRequest,
) (dto.PermissionOverride, error) {
	// Self-modification guard.
	if actorEmployeeID != "" && actorEmployeeID == targetEmployeeID {
		return dto.PermissionOverride{}, ErrPermSelf
	}

	// Validate target employee: must exist, be active, and have an overridable role.
	target, err := s.empRepo.GetByID(ctx, companyID, targetEmployeeID)
	if err != nil {
		return dto.PermissionOverride{}, ErrNotFound
	}
	if !target.Active {
		return dto.PermissionOverride{}, ErrPermTargetInactive
	}
	if target.Role != "poslovoda" && target.Role != "radnik" {
		return dto.PermissionOverride{}, ErrPermProtectedRole
	}

	// Validate permission key.
	def, ok := permissions.Lookup(req.PermissionKey)
	if !ok {
		return dto.PermissionOverride{}, validationErr("unknown permission key: " + req.PermissionKey)
	}

	// Validate effect.
	if req.Effect != "allow" && req.Effect != "deny" {
		return dto.PermissionOverride{}, validationErr("effect must be 'allow' or 'deny'")
	}
	if req.Effect == "allow" && !def.AllowGrant {
		return dto.PermissionOverride{}, ErrPermNotGrantable
	}
	if req.Effect == "deny" && !def.AllowDeny {
		return dto.PermissionOverride{}, ErrPermNotDeniable
	}

	// Role ceiling check: target role must meet the permission's minimum ceiling.
	if def.Ceiling != "" && permRoleRank(target.Role) < permRoleRank(def.Ceiling) {
		return dto.PermissionOverride{}, ErrPermRoleCeiling
	}

	// Scope vs projectID consistency.
	if def.Scope == permissions.ScopeProject && req.ProjectID == nil {
		return dto.PermissionOverride{}, validationErr("project_id is required for project-scoped permission: " + req.PermissionKey)
	}
	if def.Scope == permissions.ScopeGlobal && req.ProjectID != nil {
		return dto.PermissionOverride{}, validationErr("project_id must be omitted for global permission: " + req.PermissionKey)
	}

	// Duration guard: DB enforces chk_epo_max_duration; catch it here for a clean 400.
	if req.ValidFrom != nil && req.ValidUntil != nil && req.ValidUntil.After(req.ValidFrom.Add(365*24*time.Hour)) {
		return dto.PermissionOverride{}, validationErr("valid_until may not exceed valid_from by more than 365 days")
	}

	// Validate project if provided.
	if req.ProjectID != nil {
		proj, err := s.projRepo.GetByID(ctx, companyID, *req.ProjectID)
		if err != nil {
			return dto.PermissionOverride{}, ErrPermProjectNotFound
		}
		if proj.Status != "active" {
			return dto.PermissionOverride{}, ErrPermProjectInactive
		}
	}

	// If replace_expired_id is set, verify the expired override belongs to the
	// target employee before entering the transaction.
	if req.ReplaceExpiredID != nil {
		expiredOverride, err := s.overrides.GetByID(ctx, companyID, *req.ReplaceExpiredID)
		if err != nil {
			return dto.PermissionOverride{}, ErrNotFound
		}
		if expiredOverride.EmployeeID != targetEmployeeID {
			return dto.PermissionOverride{}, ErrNotFound
		}
	}

	createReq := dto.CreatePermissionOverrideRequest{
		EmployeeID:    targetEmployeeID,
		ProjectID:     req.ProjectID,
		PermissionKey: req.PermissionKey,
		Effect:        req.Effect,
		ValidFrom:     req.ValidFrom,
		ValidUntil:    req.ValidUntil,
		Reason:        req.Reason,
	}

	tx, err := s.beginTx(ctx)
	if err != nil {
		return dto.PermissionOverride{}, fmt.Errorf("begin grant transaction: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var newID string
	if req.ReplaceExpiredID != nil {
		newID, err = s.overrides.ReplaceExpiredWithTx(ctx, tx, companyID, *req.ReplaceExpiredID, createReq, actorUserID)
	} else {
		newID, err = s.overrides.CreateWithTx(ctx, tx, companyID, createReq, actorUserID)
	}
	if err != nil {
		switch {
		case errors.Is(err, repositories.ErrOverrideDuplicate):
			return dto.PermissionOverride{}, ErrPermConflict
		case errors.Is(err, repositories.ErrOverrideNotFound):
			return dto.PermissionOverride{}, ErrNotFound
		case errors.Is(err, repositories.ErrNotExpired):
			return dto.PermissionOverride{}, validationErr("the specified replace_expired_id is not expired")
		}
		return dto.PermissionOverride{}, fmt.Errorf("create permission override: %w", err)
	}

	entityID := newID
	if err := s.auditRepo.LogWithTx(ctx, tx, repositories.AuditParams{
		CompanyID:  companyID,
		UserID:     &actorUserID,
		EmployeeID: &targetEmployeeID,
		Action:     "permission_override.grant",
		EntityType: "permission_override",
		EntityID:   &entityID,
		NewData:    createReq,
	}); err != nil {
		return dto.PermissionOverride{}, fmt.Errorf("audit log grant: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return dto.PermissionOverride{}, fmt.Errorf("commit grant transaction: %w", err)
	}

	return s.overrides.GetByID(ctx, companyID, newID)
}

// RevokeOverride revokes a specific permission override for the target employee.
// The override must belong to that employee; if not, ErrNotFound is returned.
func (s *PermissionManagementService) RevokeOverride(
	ctx context.Context,
	companyID, actorUserID, actorEmployeeID string,
	targetEmployeeID, overrideID string,
) error {
	// Self-modification guard.
	if actorEmployeeID != "" && actorEmployeeID == targetEmployeeID {
		return ErrPermSelf
	}

	// Pre-check: verify the override exists, belongs to the company and employee.
	override, err := s.overrides.GetByID(ctx, companyID, overrideID)
	if err != nil {
		return ErrNotFound
	}
	if override.EmployeeID != targetEmployeeID {
		return ErrNotFound
	}
	if override.RevokedAt != nil {
		return ErrPermAlreadyRevoked
	}

	tx, err := s.beginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin revoke transaction: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if err := s.overrides.RevokeWithTx(ctx, tx, companyID, overrideID, actorUserID); err != nil {
		switch {
		case errors.Is(err, repositories.ErrOverrideAlreadyRevoked):
			return ErrPermAlreadyRevoked
		case errors.Is(err, repositories.ErrOverrideNotFound):
			return ErrNotFound
		}
		return fmt.Errorf("revoke permission override: %w", err)
	}

	entityID := overrideID
	if err := s.auditRepo.LogWithTx(ctx, tx, repositories.AuditParams{
		CompanyID:  companyID,
		UserID:     &actorUserID,
		EmployeeID: &targetEmployeeID,
		Action:     "permission_override.revoke",
		EntityType: "permission_override",
		EntityID:   &entityID,
		OldData:    override,
	}); err != nil {
		return fmt.Errorf("audit log revoke: %w", err)
	}

	return tx.Commit(ctx)
}

// permRoleRank returns a numeric rank for role hierarchy comparisons.
func permRoleRank(role string) int {
	switch role {
	case "direktor":
		return 5
	case "inzenjer":
		return 4
	case "administracija":
		return 3
	case "poslovoda":
		return 2
	case "radnik":
		return 1
	default:
		return 0
	}
}
