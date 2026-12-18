//go:build integration

// Daily reports permission integration tests — DB-DR-01 through DB-DR-07.
// These tests wire a real PermissionEvaluator (backed by PostgreSQL) into a
// DailyReportService that uses a mock drRepo, confirming that override rows
// written to the DB have the expected effect on GetFormData and Create/Update.
//
// # Running locally
//
//	DB_HOST=localhost go test -tags integration -v ./services/... -run TestDRPermIntegration
//
// # Inside Docker on the same network
//
//	DB_HOST=postgres go test -tags integration -v ./services/... -run TestDRPermIntegration
//
// No credentials appear in source; defaults match docker-compose.yml.
package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
)

// ── DB connection ─────────────────────────────────────────────────────────────

func drPermIntegrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return mgmtIntegrationDB(t) // reuse helper from permissions_integration_test.go
}

// ── Fixtures ──────────────────────────────────────────────────────────────────

type drPermFixtures struct {
	pool         *pgxpool.Pool
	companyID    string
	granter      string // direktor user ID (for override.granted_by)
	empDirektor  string
	empPoslovoda string // primary poslovoda — subject of most tests
	empOther     string // second poslovoda — used in ownership tests
	projectID    string
}

func setupDRPermFixtures(t *testing.T, pool *pgxpool.Pool) *drPermFixtures {
	t.Helper()
	ctx := context.Background()
	f := &drPermFixtures{pool: pool}

	row := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("fixture row: %v", err)
		}
		return id
	}

	f.companyID = row(`INSERT INTO companies (name) VALUES ('DR Perm IntTest Co') RETURNING id::text`)

	f.granter = row(`INSERT INTO users (company_id, email, password_hash, role)
		VALUES ($1::uuid, $2, 'x', 'direktor') RETURNING id::text`,
		f.companyID, fmt.Sprintf("dr-perm+%s@example.com", f.companyID[:8]))

	f.empDirektor = row(`INSERT INTO employees (company_id, first_name, last_name, role, active)
		VALUES ($1::uuid, 'DR', 'Direktor', 'direktor', true) RETURNING id::text`, f.companyID)

	f.empPoslovoda = row(`INSERT INTO employees (company_id, first_name, last_name, role, active)
		VALUES ($1::uuid, 'DR', 'Poslovoda', 'poslovoda', true) RETURNING id::text`, f.companyID)

	f.empOther = row(`INSERT INTO employees (company_id, first_name, last_name, role, active)
		VALUES ($1::uuid, 'DR', 'OtherPoslovoda', 'poslovoda', true) RETURNING id::text`, f.companyID)

	f.projectID = row(`INSERT INTO projects (company_id, name, status)
		VALUES ($1::uuid, 'DR Perm IntTest Project', 'active') RETURNING id::text`, f.companyID)

	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM companies WHERE id = $1::uuid`, f.companyID); err != nil {
			t.Logf("cleanup warning: %v", err)
		}
	})
	return f
}

// ── Service factory ───────────────────────────────────────────────────────────

// newDRPermSvc builds a DailyReportService with a real evaluator (backed by pool)
// and the supplied mock drRepo. The txBeginner is the pool itself; since the mock
// drRepo does not use the transaction, commits/rollbacks are no-ops in these tests.
func newDRPermSvc(pool *pgxpool.Pool, repo *mockDrRepo) *DailyReportService {
	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projRepo := repositories.NewProjectRepository(pool)
	eval := permissions.NewEvaluator(overrideRepo, projRepo, nil, nil)
	return &DailyReportService{
		db:        pool,
		drRepo:    repo,
		auditRepo: &mockAuditLog{},
		permEval:  eval,
	}
}

// grantDROverride inserts a raw override row directly for test setup.
// Returns the override ID for later revocation.
func grantDROverride(t *testing.T, pool *pgxpool.Pool, companyID, empID, granterID, key, effect string, projectID *string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	var err error
	if projectID != nil {
		err = pool.QueryRow(ctx,
			`INSERT INTO employee_permission_overrides
			  (company_id, employee_id, granted_by, permission_key, effect, project_id)
			 VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6::uuid)
			 RETURNING id::text`,
			companyID, empID, granterID, key, effect, *projectID,
		).Scan(&id)
	} else {
		err = pool.QueryRow(ctx,
			`INSERT INTO employee_permission_overrides
			  (company_id, employee_id, granted_by, permission_key, effect)
			 VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5)
			 RETURNING id::text`,
			companyID, empID, granterID, key, effect,
		).Scan(&id)
	}
	if err != nil {
		t.Fatalf("grantDROverride: %v", err)
	}
	return id
}

// revokeDROverride marks the override as revoked.
// Both revoked_at and revoked_by must be set together per chk_epo_revocation_consistency.
func revokeDROverride(t *testing.T, pool *pgxpool.Pool, companyID, overrideID, revokerUserID string) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := pool.Exec(context.Background(),
		`UPDATE employee_permission_overrides SET revoked_at = $1, revoked_by = $2::uuid
		 WHERE id = $3::uuid AND company_id = $4::uuid`,
		now, revokerUserID, overrideID, companyID,
	); err != nil {
		t.Fatalf("revokeDROverride: %v", err)
	}
}

// ── Tests ─────────────────────────────────────────────────────────────────────

// DB-DR-01: Explicit denial removes the project from the GetFormData dropdown.
func TestDRPermIntegration_01_ExplicitDenyExcludesFromDropdown(t *testing.T) {
	pool := drPermIntegrationDB(t)
	f := setupDRPermFixtures(t, pool)

	grantDROverride(t, pool, f.companyID, f.empPoslovoda, f.granter,
		permissions.DailyReportCreate, "deny", &f.projectID)

	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{{ID: f.projectID, Name: "DR Perm IntTest Project"}}, nil
		},
	}
	fd, err := newDRPermSvc(pool, repo).GetFormData(context.Background(), f.companyID, f.empPoslovoda, "poslovoda", "")
	if err != nil {
		t.Fatalf("DB-DR-01: unexpected error: %v", err)
	}
	if len(fd.Projects) != 0 {
		t.Errorf("DB-DR-01: want empty projects after deny override, got %d", len(fd.Projects))
	}
}

// DB-DR-02: Direct unauthorized report creation returns ErrDailyReportNotPermitted;
// drRepo.Create is never called (no side effects).
func TestDRPermIntegration_02_ExplicitDenyBlocksCreate(t *testing.T) {
	pool := drPermIntegrationDB(t)
	f := setupDRPermFixtures(t, pool)

	grantDROverride(t, pool, f.companyID, f.empPoslovoda, f.granter,
		permissions.DailyReportCreate, "deny", &f.projectID)

	createCalled := false
	repo := &mockDrRepo{
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			createCalled = true
			return "should-not-be-reached", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  f.projectID,
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDRPermSvc(pool, repo).Create(context.Background(), f.companyID, "user-x", f.empPoslovoda, "poslovoda", req)
	if !errors.Is(err, ErrDailyReportNotPermitted) {
		t.Errorf("DB-DR-02: want ErrDailyReportNotPermitted, got %v", err)
	}
	if createCalled {
		t.Error("DB-DR-02: drRepo.Create must not be called when permission is explicitly denied")
	}
}

// DB-DR-03: Revoking the deny override restores baseline eligibility —
// the project reappears in the dropdown after revocation.
func TestDRPermIntegration_03_RevokeRestoresBaseline(t *testing.T) {
	pool := drPermIntegrationDB(t)
	f := setupDRPermFixtures(t, pool)

	overrideID := grantDROverride(t, pool, f.companyID, f.empPoslovoda, f.granter,
		permissions.DailyReportCreate, "deny", &f.projectID)

	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{{ID: f.projectID, Name: "DR Perm IntTest Project"}}, nil
		},
	}
	svc := newDRPermSvc(pool, repo)

	// Before revoke: project must be excluded.
	fd, err := svc.GetFormData(context.Background(), f.companyID, f.empPoslovoda, "poslovoda", "")
	if err != nil {
		t.Fatalf("DB-DR-03 (before revoke): unexpected error: %v", err)
	}
	if len(fd.Projects) != 0 {
		t.Errorf("DB-DR-03 (before revoke): want 0 projects, got %d", len(fd.Projects))
	}

	revokeDROverride(t, pool, f.companyID, overrideID, f.granter)

	// After revoke: SourceNoPermission → drCreatePermitted → project reappears.
	fd, err = svc.GetFormData(context.Background(), f.companyID, f.empPoslovoda, "poslovoda", "")
	if err != nil {
		t.Fatalf("DB-DR-03 (after revoke): unexpected error: %v", err)
	}
	if len(fd.Projects) != 1 {
		t.Errorf("DB-DR-03 (after revoke): want 1 project restored, got %d", len(fd.Projects))
	}
}

// DB-DR-04: Explicit deny on daily_reports.edit_own (global scope) blocks Update.
func TestDRPermIntegration_04_EditOwnDenyBlocksUpdate(t *testing.T) {
	pool := drPermIntegrationDB(t)
	f := setupDRPermFixtures(t, pool)

	grantDROverride(t, pool, f.companyID, f.empPoslovoda, f.granter,
		permissions.DailyReportEditOwn, "deny", nil) // nil = global scope

	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", f.empPoslovoda, f.projectID, nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  f.projectID,
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDRPermSvc(pool, repo).Update(context.Background(), "report-1", f.companyID, "user-x", f.empPoslovoda, "poslovoda", req)
	if !errors.Is(err, ErrDailyReportForbidden) {
		t.Errorf("DB-DR-04: want ErrDailyReportForbidden from edit_own deny, got %v", err)
	}
}

// DB-DR-05: Ownership check still runs after the permission evaluator allows —
// a poslovoda cannot edit another employee's report even without a deny override.
func TestDRPermIntegration_05_OwnershipCheckRunsAfterPermitAllow(t *testing.T) {
	pool := drPermIntegrationDB(t)
	f := setupDRPermFixtures(t, pool)

	// No override — baseline allows edit_own (SourceRoleDefault for poslovoda).
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			// Report belongs to f.empOther, not f.empPoslovoda.
			return "submitted", f.empOther, f.projectID, nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  f.projectID,
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDRPermSvc(pool, repo).Update(context.Background(), "report-1", f.companyID, "user-x", f.empPoslovoda, "poslovoda", req)
	if !errors.Is(err, ErrDailyReportForbidden) {
		t.Errorf("DB-DR-05: want ErrDailyReportForbidden from ownership check, got %v", err)
	}
}

// DB-DR-06: Denied report creation leaves no rows — drRepo.Create is never reached.
func TestDRPermIntegration_06_DeniedCreateLeavesNoRows(t *testing.T) {
	pool := drPermIntegrationDB(t)
	f := setupDRPermFixtures(t, pool)

	grantDROverride(t, pool, f.companyID, f.empPoslovoda, f.granter,
		permissions.DailyReportCreate, "deny", &f.projectID)

	var createCallCount int
	repo := &mockDrRepo{
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			createCallCount++
			return "should-not-be-reached", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  f.projectID,
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, _ = newDRPermSvc(pool, repo).Create(context.Background(), f.companyID, "user-x", f.empPoslovoda, "poslovoda", req)
	if createCallCount != 0 {
		t.Errorf("DB-DR-06: drRepo.Create must not be called (called %d times)", createCallCount)
	}
}

// DB-DR-07: Existing material purchase evaluator still works with the real DB.
// A direktor evaluating MaterialPurchaseCreate against an active project must get
// SourceRoleDefault (allowed). This confirms the shared evaluator and override
// repository remain intact after Phase 4.2.
func TestDRPermIntegration_07_MaterialPurchaseEvaluatorUnaffected(t *testing.T) {
	pool := drPermIntegrationDB(t)
	f := setupDRPermFixtures(t, pool)

	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projRepo := repositories.NewProjectRepository(pool)
	eval := permissions.NewEvaluator(overrideRepo, projRepo, nil, nil)

	actor := permissions.ActorFromAuth(f.empDirektor, f.companyID, "direktor")
	dec := eval.Evaluate(context.Background(), permissions.PermissionRequest{
		Actor:     actor,
		Key:       permissions.MaterialPurchaseCreate,
		ProjectID: &f.projectID,
	})

	if !dec.Allowed {
		t.Errorf("DB-DR-07: direktor must be allowed for MaterialPurchaseCreate (SourceRoleDefault), got source=%s allowed=%v", dec.Source, dec.Allowed)
	}
	if dec.Source != permissions.SourceRoleDefault {
		t.Errorf("DB-DR-07: want SourceRoleDefault, got %s", dec.Source)
	}
}
