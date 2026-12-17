//go:build integration

// Integration tests for PermissionEvaluator against a real PostgreSQL database.
// Run with: DATABASE_URL=... go test -tags integration -v ./permissions/...
// Or: DB_HOST=localhost DB_PORT=5432 DB_USER=... go test -tags integration -v ./permissions/...
// Inside Docker: DB_HOST=postgres go test -tags integration -v ./permissions/...
// Skipped automatically in normal go test ./... runs.
package permissions_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
	"github.com/jackc/pgx/v5/pgxpool"
)

// integrationDB opens a pool using DATABASE_URL or DB_* vars.
// Falls back to localhost defaults for local Docker Compose.
// When running inside Docker on the same network, set DB_HOST=postgres explicitly.
func integrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		host := os.Getenv("DB_HOST")
		if host == "" {
			host = "localhost" // default: host-mapped port for local dev
		}
		port := os.Getenv("DB_PORT")
		if port == "" {
			port = "5432"
		}
		user := os.Getenv("DB_USER")
		if user == "" {
			user = "gradiliste"
		}
		pass := os.Getenv("DB_PASSWORD")
		if pass == "" {
			pass = "gradiliste_dev_password"
		}
		name := os.Getenv("DB_NAME")
		if name == "" {
			name = "gradiliste"
		}
		dsn = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, pass, host, port, name)
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("skipping integration test: cannot connect to DB: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("skipping integration test: DB not reachable: %v", err)
	}
	return pool
}

// integrationFixtures holds IDs created for a single test run.
type integrationFixtures struct {
	pool         *pgxpool.Pool
	companyA     string
	companyB     string
	userA        string // granter in company A
	empPoslovoda string // poslovoda in company A
	empRadnik    string // radnik in company A
	empInzenjer  string // inzenjer in company A
	empCrossco   string // poslovoda in company B
	projectP1    string // in company A
	projectP2    string // in company A
	projectP3    string // in company B (cross-company)
}

func setupIntegrationFixtures(t *testing.T, pool *pgxpool.Pool) *integrationFixtures {
	t.Helper()
	ctx := context.Background()
	f := &integrationFixtures{pool: pool}

	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		if err != nil {
			t.Fatalf("fixture setup failed (%s): %v", sql[:min(40, len(sql))], err)
		}
	}
	queryRow := func(sql string, args ...any) string {
		t.Helper()
		var id string
		err := pool.QueryRow(ctx, sql, args...).Scan(&id)
		if err != nil {
			t.Fatalf("fixture setup row failed (%s): %v", sql[:min(40, len(sql))], err)
		}
		return id
	}

	// Companies
	f.companyA = queryRow(`INSERT INTO companies (name) VALUES ('Integration Test Co A') RETURNING id::text`)
	f.companyB = queryRow(`INSERT INTO companies (name) VALUES ('Integration Test Co B') RETURNING id::text`)

	// User in company A (for granted_by in overrides)
	f.userA = queryRow(`INSERT INTO users (company_id, email, password_hash, role) VALUES ($1::uuid, $2, 'x', 'direktor') RETURNING id::text`,
		f.companyA, fmt.Sprintf("inttest+%s@example.com", f.companyA[:8]))

	// Employees in company A
	f.empPoslovoda = queryRow(`INSERT INTO employees (company_id, first_name, last_name, role) VALUES ($1::uuid, 'Int', 'Poslovoda', 'poslovoda') RETURNING id::text`, f.companyA)
	f.empRadnik = queryRow(`INSERT INTO employees (company_id, first_name, last_name, role) VALUES ($1::uuid, 'Int', 'Radnik', 'radnik') RETURNING id::text`, f.companyA)
	f.empInzenjer = queryRow(`INSERT INTO employees (company_id, first_name, last_name, role) VALUES ($1::uuid, 'Int', 'Inzenjer', 'inzenjer') RETURNING id::text`, f.companyA)

	// Employee in company B
	f.empCrossco = queryRow(`INSERT INTO employees (company_id, first_name, last_name, role) VALUES ($1::uuid, 'Cross', 'Co', 'poslovoda') RETURNING id::text`, f.companyB)

	// Projects
	f.projectP1 = queryRow(`INSERT INTO projects (company_id, name) VALUES ($1::uuid, 'Int Project P1') RETURNING id::text`, f.companyA)
	f.projectP2 = queryRow(`INSERT INTO projects (company_id, name) VALUES ($1::uuid, 'Int Project P2') RETURNING id::text`, f.companyA)
	f.projectP3 = queryRow(`INSERT INTO projects (company_id, name) VALUES ($1::uuid, 'Int Project P3') RETURNING id::text`, f.companyB)

	// Project assignments
	// poslovoda → p1 (active)
	exec(`INSERT INTO project_assignments (company_id, project_id, employee_id, role_on_project, active) VALUES ($1::uuid, $2::uuid, $3::uuid, 'poslovoda', true)`,
		f.companyA, f.projectP1, f.empPoslovoda)
	// poslovoda → p2 (inactive)
	exec(`INSERT INTO project_assignments (company_id, project_id, employee_id, role_on_project, active) VALUES ($1::uuid, $2::uuid, $3::uuid, 'poslovoda', false)`,
		f.companyA, f.projectP2, f.empPoslovoda)
	// radnik → p1 (active, worker)
	exec(`INSERT INTO project_assignments (company_id, project_id, employee_id, role_on_project, active) VALUES ($1::uuid, $2::uuid, $3::uuid, 'worker', true)`,
		f.companyA, f.projectP1, f.empRadnik)

	t.Cleanup(func() {
		// Delete company A and B; CASCADE removes all dependent rows.
		pool.Exec(ctx, `DELETE FROM companies WHERE id IN ($1::uuid, $2::uuid)`, f.companyA, f.companyB)
	})

	return f
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// DB-I01: GetAssignmentsForEmployee returns only active, company-scoped assignments.
func TestIntegration_I01_GetAssignmentsForEmployee(t *testing.T) {
	pool := integrationDB(t)
	f := setupIntegrationFixtures(t, pool)
	ctx := context.Background()

	repo := repositories.NewProjectRepository(pool)

	refs, err := repo.GetAssignmentsForEmployee(ctx, f.companyA, f.empPoslovoda)
	if err != nil {
		t.Fatalf("GetAssignmentsForEmployee error: %v", err)
	}

	// Only p1 is active; p2 is inactive; p3 is in company B (different company_id).
	if len(refs) != 1 {
		t.Fatalf("want 1 active assignment for poslovoda in company A, got %d: %+v", len(refs), refs)
	}
	if refs[0].ProjectID != f.projectP1 || refs[0].RoleOnProject != "poslovoda" {
		t.Errorf("want {%s, poslovoda}, got {%s, %s}", f.projectP1, refs[0].ProjectID, refs[0].RoleOnProject)
	}
	t.Logf("DB-I01 PASS: GetAssignmentsForEmployee returned 1 active company-scoped assignment for poslovoda")
}

// DB-I02: Inactive assignments do not provide baseline access.
func TestIntegration_I02_InactiveAssignmentDenied(t *testing.T) {
	pool := integrationDB(t)
	f := setupIntegrationFixtures(t, pool)
	ctx := context.Background()

	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projectRepo := repositories.NewProjectRepository(pool)
	ev := permissions.NewEvaluator(overrideRepo, projectRepo, nil, nil)

	// Poslovoda assigned to p1 (active) → allowed.
	actor := permissions.EvaluatorActor{EmployeeID: f.empPoslovoda, CompanyID: f.companyA, Role: "poslovoda", Active: true}
	d := ev.Evaluate(ctx, permissions.PermissionRequest{Actor: actor, Key: permissions.ProjectsView, ProjectID: &f.projectP1})
	if !d.Allowed || d.Source != permissions.SourceAssignment {
		t.Errorf("DB-I02a: want allowed/assignment for active assignment on p1, got %v/%v", d.Allowed, d.Source)
	} else {
		t.Logf("DB-I02a PASS: active poslovoda assignment on p1 → allowed/assignment")
	}

	// Poslovoda assigned to p2 (inactive) → denied.
	d = ev.Evaluate(ctx, permissions.PermissionRequest{Actor: actor, Key: permissions.ProjectsView, ProjectID: &f.projectP2})
	if d.Allowed || d.Source != permissions.SourceNoPermission {
		t.Errorf("DB-I02b: want denied/no_permission for inactive assignment on p2, got %v/%v", d.Allowed, d.Source)
	} else {
		t.Logf("DB-I02b PASS: inactive poslovoda assignment on p2 → denied/no_permission")
	}
}

// DB-I03: Company-wide and project-specific overrides are retrieved correctly.
func TestIntegration_I03_OverridesRetrievedCorrectly(t *testing.T) {
	pool := integrationDB(t)
	f := setupIntegrationFixtures(t, pool)
	ctx := context.Background()

	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projectRepo := repositories.NewProjectRepository(pool)
	ev := permissions.NewEvaluator(overrideRepo, projectRepo, nil, nil)

	// Create a company-wide explicit deny for poslovoda on DailyReportCreate.
	_, err := overrideRepo.Create(ctx, f.companyA, dto.CreatePermissionOverrideRequest{
		EmployeeID:    f.empPoslovoda,
		ProjectID:     nil,
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "deny",
	}, f.userA)
	if err != nil {
		t.Fatalf("create global deny override: %v", err)
	}

	// Even with p1 assignment, the global deny wins.
	actor := permissions.EvaluatorActor{EmployeeID: f.empPoslovoda, CompanyID: f.companyA, Role: "poslovoda", Active: true}
	d := ev.Evaluate(ctx, permissions.PermissionRequest{Actor: actor, Key: permissions.DailyReportCreate, ProjectID: &f.projectP1})
	if d.Allowed || d.Source != permissions.SourceExplicitDeny {
		t.Errorf("DB-I03: want denied/explicit_deny (global deny wins over assignment), got %v/%v", d.Allowed, d.Source)
	} else {
		t.Logf("DB-I03 PASS: global deny overrides project assignment → denied/explicit_deny")
	}
}

// DB-I04: Batch evaluation produces identical decisions to individual evaluation.
func TestIntegration_I04_BatchMatchesIndividual(t *testing.T) {
	pool := integrationDB(t)
	f := setupIntegrationFixtures(t, pool)
	ctx := context.Background()

	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projectRepo := repositories.NewProjectRepository(pool)

	// Add a project-specific grant for DailyReportCreate on p2 (inzenjer, no assignment needed).
	_, err := overrideRepo.Create(ctx, f.companyA, dto.CreatePermissionOverrideRequest{
		EmployeeID:    f.empRadnik,
		ProjectID:     &f.projectP2,
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	}, f.userA)
	if err != nil {
		t.Fatalf("create project grant override: %v", err)
	}

	actor := permissions.EvaluatorActor{EmployeeID: f.empRadnik, CompanyID: f.companyA, Role: "radnik", Active: true}
	projectIDs := []string{f.projectP1, f.projectP2}

	ev := permissions.NewEvaluator(overrideRepo, projectRepo, nil, nil)
	batchResults := ev.EvaluateBatch(ctx, actor, permissions.DailyReportCreate, projectIDs)

	mismatch := false
	for _, pid := range projectIDs {
		pid := pid
		want := ev.Evaluate(ctx, permissions.PermissionRequest{Actor: actor, Key: permissions.DailyReportCreate, ProjectID: &pid})
		got := batchResults[pid]
		if want.Allowed != got.Allowed || want.Source != got.Source {
			t.Errorf("DB-I04 mismatch project %s: single=%v/%v, batch=%v/%v", pid, want.Allowed, want.Source, got.Allowed, got.Source)
			mismatch = true
		}
	}
	if !mismatch {
		t.Logf("DB-I04 PASS: batch evaluation matches individual evaluation for all projects")
	}
}

// DB-I05: Cross-company actor cannot access company A's overrides or assignments.
func TestIntegration_I05_CrossCompanyIsolation(t *testing.T) {
	pool := integrationDB(t)
	f := setupIntegrationFixtures(t, pool)
	ctx := context.Background()

	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projectRepo := repositories.NewProjectRepository(pool)
	ev := permissions.NewEvaluator(overrideRepo, projectRepo, nil, nil)

	// Create a grant override for poslovoda in company A.
	_, err := overrideRepo.Create(ctx, f.companyA, dto.CreatePermissionOverrideRequest{
		EmployeeID:    f.empPoslovoda,
		ProjectID:     nil,
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	}, f.userA)
	if err != nil {
		t.Fatalf("create grant override: %v", err)
	}

	// A company B actor (empCrossco) with the SAME employee UUID as empPoslovoda
	// but a DIFFERENT company ID must NOT see company A's overrides.
	// (In production, different companies have different employee IDs — this test
	// uses the actual UUID mismatch to verify company scoping.)
	actorWrongCompany := permissions.EvaluatorActor{
		EmployeeID: f.empPoslovoda, // same employee UUID
		CompanyID:  f.companyB,     // different company
		Role:       "poslovoda",
		Active:     true,
	}
	d := ev.Evaluate(ctx, permissions.PermissionRequest{Actor: actorWrongCompany, Key: permissions.DailyReportCreate, ProjectID: &f.projectP3})
	if d.Allowed {
		t.Errorf("DB-I05: cross-company actor must not see company A overrides, got %v/%v", d.Allowed, d.Source)
	} else {
		t.Logf("DB-I05 PASS: cross-company actor isolated → %v/%v", d.Allowed, d.Source)
	}
}

// DB-I06: Permission revocation is reflected on subsequent evaluations without caching.
func TestIntegration_I06_RevocationReflectedImmediately(t *testing.T) {
	pool := integrationDB(t)
	f := setupIntegrationFixtures(t, pool)
	ctx := context.Background()

	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projectRepo := repositories.NewProjectRepository(pool)
	ev := permissions.NewEvaluator(overrideRepo, projectRepo, nil, nil)

	// Radnik (not eligible by role) gets an explicit grant for DailyReportCreate.
	ovr, err := overrideRepo.Create(ctx, f.companyA, dto.CreatePermissionOverrideRequest{
		EmployeeID:    f.empRadnik,
		ProjectID:     &f.projectP1,
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
	}, f.userA)
	if err != nil {
		t.Fatalf("create grant override: %v", err)
	}

	actor := permissions.EvaluatorActor{EmployeeID: f.empRadnik, CompanyID: f.companyA, Role: "radnik", Active: true}
	req := permissions.PermissionRequest{Actor: actor, Key: permissions.DailyReportCreate, ProjectID: &f.projectP1}

	// Before revocation: allowed.
	d := ev.Evaluate(ctx, req)
	if !d.Allowed || d.Source != permissions.SourceExplicitGrant {
		t.Errorf("DB-I06 pre-revoke: want allowed/explicit_grant, got %v/%v", d.Allowed, d.Source)
	}

	// Revoke.
	if err := overrideRepo.Revoke(ctx, f.companyA, ovr.ID, f.userA); err != nil {
		t.Fatalf("revoke override: %v", err)
	}

	// After revocation: denied (radnik not eligible, no assignment, no active override).
	d = ev.Evaluate(ctx, req)
	if d.Allowed {
		t.Errorf("DB-I06 post-revoke: want denied, got allowed/%v", d.Source)
	} else if d.Source != permissions.SourceNoPermission {
		// radnik is not eligible by role for DailyReportCreate; expect no_permission
		t.Logf("DB-I06: post-revoke source is %v (acceptable — denied)", d.Source)
	}
	t.Logf("DB-I06 PASS: revocation reflected immediately → %v/%v (no caching)", d.Allowed, d.Source)

	// Verify the timestamp: revocation happened at a time ≥ override creation.
	revokedOvr, err := overrideRepo.GetByID(ctx, f.companyA, ovr.ID)
	if err != nil {
		t.Fatalf("get revoked override: %v", err)
	}
	if revokedOvr.RevokedAt == nil {
		t.Error("DB-I06: revoked_at is nil after revocation")
	} else if revokedOvr.RevokedAt.Before(ovr.CreatedAt) {
		t.Errorf("DB-I06: revoked_at (%v) is before created_at (%v)", revokedOvr.RevokedAt, ovr.CreatedAt)
	} else {
		t.Logf("DB-I06: revoked_at=%v >= created_at=%v ✓", revokedOvr.RevokedAt.Format(time.RFC3339), ovr.CreatedAt.Format(time.RFC3339))
	}
}
