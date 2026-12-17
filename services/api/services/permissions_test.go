package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
	"github.com/jackc/pgx/v5"
)

// ── Mock repositories ─────────────────────────────────────────────────────────

type mockPermOverrideRepo struct {
	createWithTxFn         func(ctx context.Context, tx pgx.Tx, companyID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error)
	revokeWithTxFn         func(ctx context.Context, tx pgx.Tx, companyID, overrideID, revokedByUserID string) error
	replaceExpiredWithTxFn func(ctx context.Context, tx pgx.Tx, companyID, expiredOverrideID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error)
	getByIDFn              func(ctx context.Context, companyID, overrideID string) (dto.PermissionOverride, error)
	listByEmployeeFn       func(ctx context.Context, companyID, employeeID string, activeOnly bool) ([]dto.PermissionOverride, error)
	listHistoryFn          func(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error)
}

func (m *mockPermOverrideRepo) CreateWithTx(ctx context.Context, tx pgx.Tx, companyID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error) {
	if m.createWithTxFn != nil {
		return m.createWithTxFn(ctx, tx, companyID, req, grantedByUserID)
	}
	return "new-override-id", nil
}

func (m *mockPermOverrideRepo) RevokeWithTx(ctx context.Context, tx pgx.Tx, companyID, overrideID, revokedByUserID string) error {
	if m.revokeWithTxFn != nil {
		return m.revokeWithTxFn(ctx, tx, companyID, overrideID, revokedByUserID)
	}
	return nil
}

func (m *mockPermOverrideRepo) ReplaceExpiredWithTx(ctx context.Context, tx pgx.Tx, companyID, expiredOverrideID string, req dto.CreatePermissionOverrideRequest, grantedByUserID string) (string, error) {
	if m.replaceExpiredWithTxFn != nil {
		return m.replaceExpiredWithTxFn(ctx, tx, companyID, expiredOverrideID, req, grantedByUserID)
	}
	return "new-override-id", nil
}

func (m *mockPermOverrideRepo) GetByID(ctx context.Context, companyID, overrideID string) (dto.PermissionOverride, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, companyID, overrideID)
	}
	return dto.PermissionOverride{ID: overrideID, CompanyID: companyID}, nil
}

func (m *mockPermOverrideRepo) ListByEmployee(ctx context.Context, companyID, employeeID string, activeOnly bool) ([]dto.PermissionOverride, error) {
	if m.listByEmployeeFn != nil {
		return m.listByEmployeeFn(ctx, companyID, employeeID, activeOnly)
	}
	return nil, nil
}

func (m *mockPermOverrideRepo) ListHistory(ctx context.Context, companyID, employeeID string) ([]dto.PermissionOverride, error) {
	if m.listHistoryFn != nil {
		return m.listHistoryFn(ctx, companyID, employeeID)
	}
	return nil, nil
}

// ── Mock employee repo ────────────────────────────────────────────────────────

type mockPermEmpRepo struct {
	getByIDFn func(ctx context.Context, companyID, id string) (*repositories.Employee, error)
}

func (m *mockPermEmpRepo) GetByID(ctx context.Context, companyID, id string) (*repositories.Employee, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, companyID, id)
	}
	return &repositories.Employee{ID: id, CompanyID: companyID, Role: "poslovoda", Active: true}, nil
}

// ── Mock project repo ─────────────────────────────────────────────────────────

type mockPermProjRepo struct {
	getByIDFn func(ctx context.Context, companyID, id string) (*repositories.Project, error)
}

func (m *mockPermProjRepo) GetByID(ctx context.Context, companyID, id string) (*repositories.Project, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, companyID, id)
	}
	return &repositories.Project{ID: id, CompanyID: companyID, Status: "active"}, nil
}

// ── Mock audit repo ───────────────────────────────────────────────────────────

type mockPermAuditRepo struct {
	logWithTxFn func(ctx context.Context, tx pgx.Tx, p repositories.AuditParams) error
}

func (m *mockPermAuditRepo) LogWithTx(ctx context.Context, tx pgx.Tx, p repositories.AuditParams) error {
	if m.logWithTxFn != nil {
		return m.logWithTxFn(ctx, tx, p)
	}
	return nil
}

// ── Mock evaluator ────────────────────────────────────────────────────────────

type mockPermEvaluator struct {
	effectiveFn func(ctx context.Context, actor permissions.EvaluatorActor, projectID *string) []permissions.EffectivePermissionEntry
}

func (m *mockPermEvaluator) Evaluate(_ context.Context, _ permissions.PermissionRequest) permissions.PermissionDecision {
	return permissions.PermissionDecision{}
}

func (m *mockPermEvaluator) EvaluateBatch(_ context.Context, _ permissions.EvaluatorActor, _ permissions.Key, _ []string) map[string]permissions.PermissionDecision {
	return nil
}

func (m *mockPermEvaluator) EffectivePermissions(ctx context.Context, actor permissions.EvaluatorActor, projectID *string) []permissions.EffectivePermissionEntry {
	if m.effectiveFn != nil {
		return m.effectiveFn(ctx, actor, projectID)
	}
	return nil
}

// ── Helper ────────────────────────────────────────────────────────────────────

func newPermSvc(overrides *mockPermOverrideRepo, empRepo *mockPermEmpRepo, projRepo *mockPermProjRepo) *PermissionManagementService {
	return &PermissionManagementService{
		beginTx:   func(_ context.Context) (pgx.Tx, error) { return &stubTx{}, nil },
		overrides: overrides,
		empRepo:   empRepo,
		projRepo:  projRepo,
		auditRepo: &mockPermAuditRepo{},
		evaluator: &mockPermEvaluator{},
	}
}

// ── GetCatalogue ──────────────────────────────────────────────────────────────

// TC-01: GetCatalogue returns the catalogue.
func TestPermission_GetCatalogue_ReturnsAll(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	cat := svc.GetCatalogue()
	if len(cat) == 0 {
		t.Fatal("expected non-empty catalogue")
	}
}

// ── GrantOverride validation ──────────────────────────────────────────────────

// TC-02: GrantOverride - actor cannot modify their own permissions.
func TestGrant_SelfModificationBlocked(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-1", "emp-1", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	})
	if !errors.Is(err, ErrPermSelf) {
		t.Errorf("want ErrPermSelf, got %v", err)
	}
}

// TC-03: GrantOverride - target employee not found returns ErrNotFound.
func TestGrant_TargetNotFound(t *testing.T) {
	empRepo := &mockPermEmpRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*repositories.Employee, error) {
			return nil, repositories.ErrNotFound
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, empRepo, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}

// TC-04: GrantOverride - inactive target returns ErrPermTargetInactive.
func TestGrant_TargetInactive(t *testing.T) {
	empRepo := &mockPermEmpRepo{
		getByIDFn: func(_ context.Context, _, id string) (*repositories.Employee, error) {
			return &repositories.Employee{ID: id, Role: "poslovoda", Active: false}, nil
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, empRepo, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	})
	if !errors.Is(err, ErrPermTargetInactive) {
		t.Errorf("want ErrPermTargetInactive, got %v", err)
	}
}

// TC-05: GrantOverride - direktor target returns ErrPermProtectedRole.
func TestGrant_TargetDirektorProtected(t *testing.T) {
	empRepo := &mockPermEmpRepo{
		getByIDFn: func(_ context.Context, _, id string) (*repositories.Employee, error) {
			return &repositories.Employee{ID: id, Role: "direktor", Active: true}, nil
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, empRepo, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	})
	if !errors.Is(err, ErrPermProtectedRole) {
		t.Errorf("want ErrPermProtectedRole, got %v", err)
	}
}

// TC-06: GrantOverride - inzenjer target returns ErrPermProtectedRole.
func TestGrant_TargetInzenjerProtected(t *testing.T) {
	empRepo := &mockPermEmpRepo{
		getByIDFn: func(_ context.Context, _, id string) (*repositories.Employee, error) {
			return &repositories.Employee{ID: id, Role: "inzenjer", Active: true}, nil
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, empRepo, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	})
	if !errors.Is(err, ErrPermProtectedRole) {
		t.Errorf("want ErrPermProtectedRole, got %v", err)
	}
}

// TC-07: GrantOverride - administracija target returns ErrPermProtectedRole.
func TestGrant_TargetAdministracijaProtected(t *testing.T) {
	empRepo := &mockPermEmpRepo{
		getByIDFn: func(_ context.Context, _, id string) (*repositories.Employee, error) {
			return &repositories.Employee{ID: id, Role: "administracija", Active: true}, nil
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, empRepo, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	})
	if !errors.Is(err, ErrPermProtectedRole) {
		t.Errorf("want ErrPermProtectedRole, got %v", err)
	}
}

// TC-08: GrantOverride - unknown permission key returns ValidationError.
func TestGrant_UnknownPermissionKey(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: "nonexistent.key",
		Effect:        "allow",
	})
	if AsValidationError(err) == nil {
		t.Errorf("want ValidationError, got %v", err)
	}
}

// TC-09: GrantOverride - invalid effect returns ValidationError.
func TestGrant_InvalidEffect(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "grant", // invalid; must be "allow" or "deny"
	})
	if AsValidationError(err) == nil {
		t.Errorf("want ValidationError, got %v", err)
	}
}

// TC-10: GrantOverride - effect=allow on non-grantable key returns ErrPermNotGrantable.
// WorkerHoursSubmitTeam has AllowGrant=false.
func TestGrant_NotGrantable(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.WorkerHoursSubmitTeam,
		Effect:        "allow",
	})
	if !errors.Is(err, ErrPermNotGrantable) {
		t.Errorf("want ErrPermNotGrantable, got %v", err)
	}
}

// TC-11: GrantOverride - effect=deny on non-deniable key returns ErrPermNotDeniable.
// DocumentsUpload has AllowDeny=false.
func TestGrant_NotDeniable(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DocumentsUpload,
		Effect:        "deny",
	})
	if !errors.Is(err, ErrPermNotDeniable) {
		t.Errorf("want ErrPermNotDeniable, got %v", err)
	}
}

// TC-12: GrantOverride - radnik target, WorkerHoursSubmitTeam has ceiling "poslovoda" (rank 2).
// radnik rank is 1 < 2, so ErrPermRoleCeiling is returned.
func TestGrant_RadnikBelowCeiling(t *testing.T) {
	empRepo := &mockPermEmpRepo{
		getByIDFn: func(_ context.Context, _, id string) (*repositories.Employee, error) {
			return &repositories.Employee{ID: id, Role: "radnik", Active: true}, nil
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, empRepo, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.WorkerHoursSubmitTeam,
		Effect:        "deny", // deny is allowed, but ceiling check applies
	})
	if !errors.Is(err, ErrPermRoleCeiling) {
		t.Errorf("want ErrPermRoleCeiling, got %v", err)
	}
}

// TC-13: GrantOverride - project-scoped key without project_id returns ValidationError.
func TestGrant_ProjectScopedMissingProjectID(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate, // ScopeProject
		Effect:        "allow",
		ProjectID:     nil, // missing
	})
	if AsValidationError(err) == nil {
		t.Errorf("want ValidationError for missing project_id, got %v", err)
	}
}

// TC-14: GrantOverride - global-scoped key with project_id returns ValidationError.
func TestGrant_GlobalScopedWithProjectID(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	projID := "proj-1"
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportEditOwn, // ScopeGlobal
		Effect:        "allow",
		ProjectID:     &projID,
	})
	if AsValidationError(err) == nil {
		t.Errorf("want ValidationError for unexpected project_id, got %v", err)
	}
}

// TC-15: GrantOverride - project not found returns ErrPermProjectNotFound.
func TestGrant_ProjectNotFound(t *testing.T) {
	projRepo := &mockPermProjRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*repositories.Project, error) {
			return nil, repositories.ErrNotFound
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, projRepo)
	projID := "proj-missing"
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ProjectID:     &projID,
	})
	if !errors.Is(err, ErrPermProjectNotFound) {
		t.Errorf("want ErrPermProjectNotFound, got %v", err)
	}
}

// TC-16: GrantOverride - inactive project returns ErrPermProjectInactive.
func TestGrant_ProjectInactive(t *testing.T) {
	projRepo := &mockPermProjRepo{
		getByIDFn: func(_ context.Context, _, id string) (*repositories.Project, error) {
			return &repositories.Project{ID: id, Status: "closed"}, nil
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, projRepo)
	projID := "proj-closed"
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ProjectID:     &projID,
	})
	if !errors.Is(err, ErrPermProjectInactive) {
		t.Errorf("want ErrPermProjectInactive, got %v", err)
	}
}

// TC-17: GrantOverride - repo returns ErrOverrideDuplicate → ErrPermConflict.
func TestGrant_DuplicateConflict(t *testing.T) {
	overrideRepo := &mockPermOverrideRepo{
		createWithTxFn: func(_ context.Context, _ pgx.Tx, _ string, _ dto.CreatePermissionOverrideRequest, _ string) (string, error) {
			return "", repositories.ErrOverrideDuplicate
		},
	}
	projID := "proj-1"
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ProjectID:     &projID,
	})
	if !errors.Is(err, ErrPermConflict) {
		t.Errorf("want ErrPermConflict, got %v", err)
	}
}

// TC-18: GrantOverride happy path returns the new override.
func TestGrant_HappyPath(t *testing.T) {
	now := time.Now()
	overrideRepo := &mockPermOverrideRepo{
		createWithTxFn: func(_ context.Context, _ pgx.Tx, _ string, _ dto.CreatePermissionOverrideRequest, _ string) (string, error) {
			return "new-id", nil
		},
		getByIDFn: func(_ context.Context, _, _ string) (dto.PermissionOverride, error) {
			return dto.PermissionOverride{ID: "new-id", PermissionKey: permissions.DailyReportCreate, Effect: "allow", ValidFrom: now, GrantedBy: "user-1", GrantedByName: "Test User"}, nil
		},
	}
	projID := "proj-1"
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	override, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ProjectID:     &projID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if override.ID != "new-id" {
		t.Errorf("override.ID = %q, want %q", override.ID, "new-id")
	}
}

// TC-19: GrantOverride with ReplaceExpiredID — expired override belongs to different employee.
func TestGrant_ReplaceExpiredWrongEmployee(t *testing.T) {
	overrideRepo := &mockPermOverrideRepo{
		getByIDFn: func(_ context.Context, _, id string) (dto.PermissionOverride, error) {
			return dto.PermissionOverride{ID: id, EmployeeID: "other-emp"}, nil
		},
	}
	expiredID := "expired-id"
	projID := "proj-1"
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey:    permissions.DailyReportCreate,
		Effect:           "allow",
		ProjectID:        &projID,
		ReplaceExpiredID: &expiredID,
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound for cross-employee replace, got %v", err)
	}
}

// TC-20: GrantOverride with ReplaceExpiredID — repo returns ErrNotExpired → ValidationError.
func TestGrant_ReplaceNotExpired(t *testing.T) {
	overrideRepo := &mockPermOverrideRepo{
		getByIDFn: func(_ context.Context, _, id string) (dto.PermissionOverride, error) {
			return dto.PermissionOverride{ID: id, EmployeeID: "emp-target"}, nil
		},
		replaceExpiredWithTxFn: func(_ context.Context, _ pgx.Tx, _, _ string, _ dto.CreatePermissionOverrideRequest, _ string) (string, error) {
			return "", repositories.ErrNotExpired
		},
	}
	expiredID := "active-id"
	projID := "proj-1"
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey:    permissions.DailyReportCreate,
		Effect:           "allow",
		ProjectID:        &projID,
		ReplaceExpiredID: &expiredID,
	})
	if AsValidationError(err) == nil {
		t.Errorf("want ValidationError for not-expired replace, got %v", err)
	}
}

// TC-20b: GrantOverride — valid_until exceeds valid_from by more than 365 days → ValidationError.
func TestGrant_DurationExceeds365Days(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	from := time.Now()
	until := from.Add(366 * 24 * time.Hour)
	reason := "test reason"
	_, err := svc.GrantOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ValidFrom:     &from,
		ValidUntil:    &until,
		Reason:        &reason,
	})
	if AsValidationError(err) == nil {
		t.Errorf("want ValidationError for >365-day duration, got %v", err)
	}
}

// ── RevokeOverride validation ─────────────────────────────────────────────────

// TC-21: RevokeOverride - self-modification blocked.
func TestRevoke_SelfModificationBlocked(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	err := svc.RevokeOverride(context.Background(), "co-1", "user-1", "emp-1", "emp-1", "override-id")
	if !errors.Is(err, ErrPermSelf) {
		t.Errorf("want ErrPermSelf, got %v", err)
	}
}

// TC-22: RevokeOverride - override not found returns ErrNotFound.
func TestRevoke_OverrideNotFound(t *testing.T) {
	overrideRepo := &mockPermOverrideRepo{
		getByIDFn: func(_ context.Context, _, _ string) (dto.PermissionOverride, error) {
			return dto.PermissionOverride{}, repositories.ErrOverrideNotFound
		},
	}
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	err := svc.RevokeOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", "missing-id")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}

// TC-23: RevokeOverride - override belongs to different employee returns ErrNotFound.
func TestRevoke_OverrideBelongsToDifferentEmployee(t *testing.T) {
	overrideRepo := &mockPermOverrideRepo{
		getByIDFn: func(_ context.Context, _, id string) (dto.PermissionOverride, error) {
			return dto.PermissionOverride{ID: id, EmployeeID: "other-emp"}, nil
		},
	}
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	err := svc.RevokeOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", "override-id")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound for cross-employee revoke, got %v", err)
	}
}

// TC-24: RevokeOverride - override already revoked returns ErrPermAlreadyRevoked.
func TestRevoke_AlreadyRevoked(t *testing.T) {
	revokedAt := time.Now().Add(-time.Hour)
	overrideRepo := &mockPermOverrideRepo{
		getByIDFn: func(_ context.Context, _, id string) (dto.PermissionOverride, error) {
			return dto.PermissionOverride{ID: id, EmployeeID: "emp-target", RevokedAt: &revokedAt}, nil
		},
	}
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	err := svc.RevokeOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", "override-id")
	if !errors.Is(err, ErrPermAlreadyRevoked) {
		t.Errorf("want ErrPermAlreadyRevoked, got %v", err)
	}
}

// TC-25: RevokeOverride happy path returns nil.
func TestRevoke_HappyPath(t *testing.T) {
	overrideRepo := &mockPermOverrideRepo{
		getByIDFn: func(_ context.Context, _, id string) (dto.PermissionOverride, error) {
			return dto.PermissionOverride{ID: id, EmployeeID: "emp-target"}, nil
		},
		revokeWithTxFn: func(_ context.Context, _ pgx.Tx, _, _, _ string) error {
			return nil
		},
	}
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	err := svc.RevokeOverride(context.Background(), "co-1", "user-1", "emp-actor", "emp-target", "override-id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// ── ListActiveOverrides and ListHistory ───────────────────────────────────────

// TC-26: ListActiveOverrides returns empty list when none exist.
func TestListActiveOverrides_Empty(t *testing.T) {
	svc := newPermSvc(&mockPermOverrideRepo{}, &mockPermEmpRepo{}, &mockPermProjRepo{})
	overrides, err := svc.ListActiveOverrides(context.Background(), "co-1", "emp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if overrides != nil {
		t.Errorf("expected nil/empty list, got %v", overrides)
	}
}

// TC-27: ListHistory returns both active and revoked overrides.
func TestListHistory_ReturnsAll(t *testing.T) {
	revokedAt := time.Now().Add(-time.Hour)
	overrides := []dto.PermissionOverride{
		{ID: "o1", PermissionKey: "daily_reports.create"},
		{ID: "o2", PermissionKey: "projects.view", RevokedAt: &revokedAt},
	}
	overrideRepo := &mockPermOverrideRepo{
		listHistoryFn: func(_ context.Context, _, _ string) ([]dto.PermissionOverride, error) {
			return overrides, nil
		},
	}
	svc := newPermSvc(overrideRepo, &mockPermEmpRepo{}, &mockPermProjRepo{})
	history, err := svc.ListHistory(context.Background(), "co-1", "emp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(history) != 2 {
		t.Errorf("expected 2 history entries, got %d", len(history))
	}
}

// ── EffectivePermissions ──────────────────────────────────────────────────────

// TC-28: EffectivePermissions - target not found returns ErrNotFound.
func TestEffectivePermissions_TargetNotFound(t *testing.T) {
	empRepo := &mockPermEmpRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*repositories.Employee, error) {
			return nil, repositories.ErrNotFound
		},
	}
	svc := newPermSvc(&mockPermOverrideRepo{}, empRepo, &mockPermProjRepo{})
	_, err := svc.EffectivePermissions(context.Background(), "co-1", "emp-missing", nil)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("want ErrNotFound, got %v", err)
	}
}

// TC-29: EffectivePermissions - calls evaluator with target's actor, returns entries.
func TestEffectivePermissions_CallsEvaluator(t *testing.T) {
	entries := []permissions.EffectivePermissionEntry{
		{Definition: permissions.Definition{Key: permissions.DailyReportCreate}},
	}
	eval := &mockPermEvaluator{
		effectiveFn: func(_ context.Context, _ permissions.EvaluatorActor, _ *string) []permissions.EffectivePermissionEntry {
			return entries
		},
	}
	svc := &PermissionManagementService{
		beginTx:   func(_ context.Context) (pgx.Tx, error) { return &stubTx{}, nil },
		overrides: &mockPermOverrideRepo{},
		empRepo:   &mockPermEmpRepo{},
		projRepo:  &mockPermProjRepo{},
		auditRepo: &mockPermAuditRepo{},
		evaluator: eval,
	}
	result, err := svc.EffectivePermissions(context.Background(), "co-1", "emp-1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Errorf("expected 1 entry, got %d", len(result))
	}
}
