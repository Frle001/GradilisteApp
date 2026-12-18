//go:build integration

// Worker hours permission integration tests — DB-WH-01 through DB-WH-07.
// These tests wire a real PermissionEvaluator (backed by PostgreSQL) into a
// WorkerHoursService that uses a mock repo, confirming that override rows
// written to the DB have the expected effect on ListCompanyProjects and Submit.
//
// # Running locally
//
//	DB_HOST=localhost go test -tags integration -v ./services/... -run TestWHPermIntegration
//
// # Inside Docker on the same network
//
//	DB_HOST=postgres go test -tags integration -v ./services/... -run TestWHPermIntegration
//
// No credentials appear in source; defaults match docker-compose.yml.
package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
)

// ── Fixtures ──────────────────────────────────────────────────────────────────

type whPermFixtures struct {
	pool         *pgxpool.Pool
	companyID    string
	granter      string // direktor user ID (for override.granted_by)
	empRadnik    string // subject of submit_own tests
	empPoslovoda string // subject of submit_team tests
	empWorker    string // target worker for team-hours tests
	projectID    string
}

func setupWHPermFixtures(t *testing.T, pool *pgxpool.Pool) *whPermFixtures {
	t.Helper()
	ctx := context.Background()
	f := &whPermFixtures{pool: pool}

	row := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("fixture row: %v", err)
		}
		return id
	}

	f.companyID = row(`INSERT INTO companies (name) VALUES ('WH Perm IntTest Co') RETURNING id::text`)

	f.granter = row(`INSERT INTO users (company_id, email, password_hash, role)
		VALUES ($1::uuid, $2, 'x', 'direktor') RETURNING id::text`,
		f.companyID, fmt.Sprintf("wh-perm+%s@example.com", f.companyID[:8]))

	f.empRadnik = row(`INSERT INTO employees (company_id, first_name, last_name, role, active)
		VALUES ($1::uuid, 'WH', 'Radnik', 'radnik', true) RETURNING id::text`, f.companyID)

	f.empPoslovoda = row(`INSERT INTO employees (company_id, first_name, last_name, role, active)
		VALUES ($1::uuid, 'WH', 'Poslovoda', 'poslovoda', true) RETURNING id::text`, f.companyID)

	f.empWorker = row(`INSERT INTO employees (company_id, first_name, last_name, role, active)
		VALUES ($1::uuid, 'WH', 'Worker', 'radnik', true) RETURNING id::text`, f.companyID)

	f.projectID = row(`INSERT INTO projects (company_id, name, status)
		VALUES ($1::uuid, 'WH Perm IntTest Project', 'active') RETURNING id::text`, f.companyID)

	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `DELETE FROM companies WHERE id = $1::uuid`, f.companyID); err != nil {
			t.Logf("cleanup warning: %v", err)
		}
	})
	return f
}

// ── Override helpers ──────────────────────────────────────────────────────────

func grantWHOverride(t *testing.T, pool *pgxpool.Pool, companyID, empID, granterID, key, effect string, projectID *string) string {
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
		t.Fatalf("grantWHOverride: %v", err)
	}
	return id
}

// assignToProject creates a project_assignments row so a poslovoda or worker
// can access project-scoped permissions by role default.
func assignToProject(t *testing.T, pool *pgxpool.Pool, companyID, projectID, employeeID, roleOnProject string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO project_assignments (company_id, project_id, employee_id, role_on_project, active)
		 VALUES ($1::uuid, $2::uuid, $3::uuid, $4, true)
		 ON CONFLICT (project_id, employee_id, company_id) DO NOTHING`,
		companyID, projectID, employeeID, roleOnProject,
	); err != nil {
		t.Fatalf("assignToProject: %v", err)
	}
}

func revokeWHOverride(t *testing.T, pool *pgxpool.Pool, companyID, overrideID, revokerUserID string) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := pool.Exec(context.Background(),
		`UPDATE employee_permission_overrides SET revoked_at = $1, revoked_by = $2::uuid
		 WHERE id = $3::uuid AND company_id = $4::uuid`,
		now, revokerUserID, overrideID, companyID,
	); err != nil {
		t.Fatalf("revokeWHOverride: %v", err)
	}
}

// ── Service factory ───────────────────────────────────────────────────────────

// newWHPermSvc builds a WorkerHoursService with a real evaluator (backed by pool)
// and the supplied mock repo.
func newWHPermSvc(pool *pgxpool.Pool, repo *mockWorkerHoursRepo) *WorkerHoursService {
	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projRepo := repositories.NewProjectRepository(pool)
	eval := permissions.NewEvaluator(overrideRepo, projRepo, nil, nil)
	return &WorkerHoursService{
		repo:      repo,
		auditRepo: &mockWHAuditLog{},
		permEval:  eval,
	}
}

// ── Tests ─────────────────────────────────────────────────────────────────────

// DB-WH-01: Explicit denial on submit_own → ListCompanyProjects returns empty list.
func TestWHPermIntegration_01_ExplicitDenyExcludesFromProjects(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupWHPermFixtures(t, pool)

	grantWHOverride(t, pool, f.companyID, f.empRadnik, f.granter,
		permissions.WorkerHoursSubmitOwn, "deny", nil)

	repoCalled := false
	repo := &mockWorkerHoursRepo{
		listAllProjectsFn: func(_ context.Context, _ string) ([]dto.WorkerProject, error) {
			repoCalled = true
			return []dto.WorkerProject{{ID: f.projectID, Name: "WH Perm IntTest Project"}}, nil
		},
	}

	svc := newWHPermSvc(pool, repo)
	projects, err := svc.ListCompanyProjects(context.Background(), f.companyID, "radnik", f.empRadnik)
	if err != nil {
		t.Fatalf("DB-WH-01: unexpected error: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("DB-WH-01: want empty projects after submit_own deny, got %d", len(projects))
	}
	if repoCalled {
		t.Error("DB-WH-01: repo.ListCompanyActiveProjects must not be called when submit_own denied")
	}
}

// DB-WH-02: Explicit denial on submit_own → Submit returns ErrWorkerHoursNotPermitted;
// upsert is never called.
func TestWHPermIntegration_02_ExplicitDenyBlocksSubmit(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupWHPermFixtures(t, pool)

	grantWHOverride(t, pool, f.companyID, f.empRadnik, f.granter,
		permissions.WorkerHoursSubmitOwn, "deny", nil)

	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) {
			return "active", nil
		},
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{ID: "should-not-be-reached"}, nil
		},
	}

	svc := newWHPermSvc(pool, repo)
	_, err := svc.Submit(context.Background(), f.companyID, f.empRadnik, f.granter, "radnik", dto.SubmitWorkerHoursRequest{
		ProjectID:   f.projectID,
		WorkDate:    whTodayStr(),
		HoursWorked: 8,
	})
	if !errors.Is(err, ErrWorkerHoursNotPermitted) {
		t.Errorf("DB-WH-02: expected ErrWorkerHoursNotPermitted, got %v", err)
	}
	if upsertCalled {
		t.Error("DB-WH-02: Upsert must not be called when submit_own is denied")
	}
}

// DB-WH-03: Revocation restores baseline eligibility.
func TestWHPermIntegration_03_RevokeRestoresBaseline(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupWHPermFixtures(t, pool)

	overrideID := grantWHOverride(t, pool, f.companyID, f.empRadnik, f.granter,
		permissions.WorkerHoursSubmitOwn, "deny", nil)

	// Verify deny is in effect.
	repoDenyCalled := false
	repoAlow := &mockWorkerHoursRepo{
		listAllProjectsFn: func(_ context.Context, _ string) ([]dto.WorkerProject, error) {
			repoDenyCalled = true
			return []dto.WorkerProject{{ID: f.projectID}}, nil
		},
	}
	projects, _ := newWHPermSvc(pool, repoAlow).ListCompanyProjects(
		context.Background(), f.companyID, "radnik", f.empRadnik)
	if len(projects) != 0 || repoDenyCalled {
		t.Fatal("DB-WH-03: deny did not take effect before revocation")
	}

	// Revoke override.
	revokeWHOverride(t, pool, f.companyID, overrideID, f.granter)

	// After revocation, baseline (all active projects) should be restored.
	repoAfter := &mockWorkerHoursRepo{
		listAllProjectsFn: func(_ context.Context, _ string) ([]dto.WorkerProject, error) {
			return []dto.WorkerProject{{ID: f.projectID, Name: "WH Perm IntTest Project"}}, nil
		},
	}
	projectsAfter, err := newWHPermSvc(pool, repoAfter).ListCompanyProjects(
		context.Background(), f.companyID, "radnik", f.empRadnik)
	if err != nil {
		t.Fatalf("DB-WH-03: unexpected error after revocation: %v", err)
	}
	if len(projectsAfter) != 1 {
		t.Errorf("DB-WH-03: want 1 project after revocation, got %d", len(projectsAfter))
	}
}

// DB-WH-04: Poslovoda explicit denial on submit_team for a project → team-hours returns ErrWorkerHoursNotPermitted.
// Poslovoda is assigned to the project first so the deny override is the operative blocker (not lack of assignment).
func TestWHPermIntegration_04_TeamHoursExplicitDenyBlocksSubmit(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupWHPermFixtures(t, pool)

	assignToProject(t, pool, f.companyID, f.projectID, f.empPoslovoda, "poslovoda")
	grantWHOverride(t, pool, f.companyID, f.empPoslovoda, f.granter,
		permissions.WorkerHoursSubmitTeam, "deny", &f.projectID)

	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) {
			return "active", nil
		},
		checkEmpInCompanyFn: func(_ context.Context, _, _ string) (bool, error) {
			return true, nil
		},
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{ID: "should-not-be-reached"}, nil
		},
	}

	svc := newWHPermSvc(pool, repo)
	_, err := svc.Submit(context.Background(), f.companyID, f.empPoslovoda, f.granter, "poslovoda", dto.SubmitWorkerHoursRequest{
		ProjectID:        f.projectID,
		WorkDate:         whTodayStr(),
		HoursWorked:      8,
		WorkerEmployeeID: &f.empWorker,
	})
	if !errors.Is(err, ErrWorkerHoursNotPermitted) {
		t.Errorf("DB-WH-04: expected ErrWorkerHoursNotPermitted, got %v", err)
	}
	if upsertCalled {
		t.Error("DB-WH-04: Upsert must not be called when submit_team is denied")
	}
}

// DB-WH-05: Poslovoda assigned to a project with no override → submit_team by role default is allowed.
func TestWHPermIntegration_05_TeamHoursRoleDefault_UpsertCalled(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupWHPermFixtures(t, pool)

	assignToProject(t, pool, f.companyID, f.projectID, f.empPoslovoda, "poslovoda")

	var capturedWorkerID string
	repo := &mockWorkerHoursRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) {
			return "active", nil
		},
		otherHoursFn: func(_ context.Context, _, _, _, _ string) (float64, error) {
			return 0, nil
		},
		checkEmpInCompanyFn: func(_ context.Context, _, _ string) (bool, error) {
			return true, nil
		},
		checkWorkerOnProjectFn: func(_ context.Context, _, _, _ string) (bool, error) {
			return true, nil // worker is assigned to this project
		},
		upsertFn: func(_ context.Context, _, workerEmpID, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			capturedWorkerID = workerEmpID
			return &dto.WorkerHoursEntry{ID: "e1", WorkerID: workerEmpID}, nil
		},
	}

	svc := newWHPermSvc(pool, repo)
	_, err := svc.Submit(context.Background(), f.companyID, f.empPoslovoda, f.granter, "poslovoda", dto.SubmitWorkerHoursRequest{
		ProjectID:        f.projectID,
		WorkDate:         whTodayStr(),
		HoursWorked:      8,
		WorkerEmployeeID: &f.empWorker,
	})
	if err != nil {
		t.Fatalf("DB-WH-05: unexpected error: %v", err)
	}
	if capturedWorkerID != f.empWorker {
		t.Errorf("DB-WH-05: expected upsert for target worker %q, got %q", f.empWorker, capturedWorkerID)
	}
}

// DB-WH-06: Denied own-hours submission leaves no rows in worker_daily_hours.
func TestWHPermIntegration_06_DeniedSubmitLeavesNoRows(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupWHPermFixtures(t, pool)

	grantWHOverride(t, pool, f.companyID, f.empRadnik, f.granter,
		permissions.WorkerHoursSubmitOwn, "deny", nil)

	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{}, nil
		},
	}

	svc := newWHPermSvc(pool, repo)
	_, err := svc.Submit(context.Background(), f.companyID, f.empRadnik, f.granter, "radnik", dto.SubmitWorkerHoursRequest{
		ProjectID:   f.projectID,
		WorkDate:    whTodayStr(),
		HoursWorked: 8,
	})
	if !errors.Is(err, ErrWorkerHoursNotPermitted) {
		t.Errorf("DB-WH-06: expected ErrWorkerHoursNotPermitted, got %v", err)
	}
	if upsertCalled {
		t.Error("DB-WH-06: Upsert must not be called — no rows should be written on deny")
	}
}

// DB-WH-07: Material purchase evaluator and daily report evaluator are unaffected
// by worker hours permission changes.
func TestWHPermIntegration_07_OtherEvaluatorsUnaffected(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupWHPermFixtures(t, pool)

	// Deny submit_own for empRadnik — should NOT affect MP or DR evaluation.
	grantWHOverride(t, pool, f.companyID, f.empRadnik, f.granter,
		permissions.WorkerHoursSubmitOwn, "deny", nil)

	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projRepo := repositories.NewProjectRepository(pool)
	eval := permissions.NewEvaluator(overrideRepo, projRepo, nil, nil)

	// material purchase create for empRadnik should be unaffected (radnik doesn't have MP baseline, but no crash).
	decMP := eval.Evaluate(context.Background(), permissions.PermissionRequest{
		Actor:     permissions.ActorFromAuth(f.empRadnik, f.companyID, "radnik"),
		Key:       permissions.MaterialPurchaseCreate,
		ProjectID: &f.projectID,
	})
	// Radnik is not in EligibleRoles for MP — SourceNoPermission expected, NOT SourceExplicitDeny.
	if decMP.Source == permissions.SourceExplicitDeny {
		t.Errorf("DB-WH-07: MP decision for radnik should not be ExplicitDeny, got %s", decMP.Source)
	}

	// daily_reports.create for empPoslovoda (no override for DR) should be allowed by role default.
	decDR := eval.Evaluate(context.Background(), permissions.PermissionRequest{
		Actor:     permissions.ActorFromAuth(f.empPoslovoda, f.companyID, "poslovoda"),
		Key:       permissions.DailyReportCreate,
		ProjectID: &f.projectID,
	})
	if decDR.Source == permissions.SourceExplicitDeny {
		t.Errorf("DB-WH-07: DR decision for poslovoda should not be ExplicitDeny, got %s", decDR.Source)
	}
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func whTodayStr() string {
	loc, _ := time.LoadLocation("Europe/Zagreb")
	return time.Now().In(loc).Format("2006-01-02")
}
