//go:build integration

// Permission management service DB integration tests — DB-M01 through DB-M10.
// These tests exercise PermissionManagementService and the underlying repositories
// against a real PostgreSQL database. All 10 scenarios from spec 2.2B are covered.
//
// # Running locally (host-mapped Docker port)
//
//	DB_HOST=localhost go test -tags integration -v ./services/...
//
// # Inside Docker on the same network
//
//	DB_HOST=postgres go test -tags integration -v ./services/...
//
// # Using a full DSN
//
//	DATABASE_URL=postgres://user:pass@host:5432/db go test -tags integration -v ./services/...
//
// No credentials appear in source; defaults match docker-compose.yml.
// In CI, inject DB_HOST / DB_USER / DB_PASSWORD / DB_NAME as environment variables.
//
// Migrations 043 (employee_permission_overrides table) and 044 (constraints) must
// be applied before these tests run.
package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ── DB connection ─────────────────────────────────────────────────────────────

func mgmtIntegrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		host := os.Getenv("DB_HOST")
		if host == "" {
			host = "localhost"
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
		t.Skipf("skipping management integration test: cannot connect to DB: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("skipping management integration test: DB not reachable: %v", err)
	}
	return pool
}

// ── Fixtures ──────────────────────────────────────────────────────────────────

type mgmtFixtures struct {
	pool            *pgxpool.Pool
	companyA        string // primary company for most tests
	companyB        string // second company for cross-company isolation tests
	userA           string // direktor user in company A — used as actorUserID
	empDirektor     string // direktor employee in company A — used as actorEmployeeID
	empPoslovoda    string // poslovoda employee in company A — target for most tests
	empRadnik       string // radnik employee in company A — target for radnik tests
	projectActive   string // active project in company A
	projectInactive string // closed project in company A
}

func setupMgmtFixtures(t *testing.T, pool *pgxpool.Pool) *mgmtFixtures {
	t.Helper()
	ctx := context.Background()
	f := &mgmtFixtures{pool: pool}

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("fixture exec failed: %v", err)
		}
	}
	row := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("fixture row failed: %v", err)
		}
		return id
	}

	f.companyA = row(`INSERT INTO companies (name) VALUES ('Mgmt IntTest Co A') RETURNING id::text`)
	f.companyB = row(`INSERT INTO companies (name) VALUES ('Mgmt IntTest Co B') RETURNING id::text`)

	// A direktor user in company A (no linked employee — only user UUID needed as granted_by).
	f.userA = row(`INSERT INTO users (company_id, email, password_hash, role) VALUES ($1::uuid, $2, 'x', 'direktor') RETURNING id::text`,
		f.companyA, fmt.Sprintf("mgmt-inttest+%s@example.com", f.companyA[:8]))

	// Employees in company A.
	f.empDirektor = row(`INSERT INTO employees (company_id, first_name, last_name, role, active) VALUES ($1::uuid, 'Mgmt', 'Direktor', 'direktor', true) RETURNING id::text`, f.companyA)
	f.empPoslovoda = row(`INSERT INTO employees (company_id, first_name, last_name, role, active) VALUES ($1::uuid, 'Mgmt', 'Poslovoda', 'poslovoda', true) RETURNING id::text`, f.companyA)
	f.empRadnik = row(`INSERT INTO employees (company_id, first_name, last_name, role, active) VALUES ($1::uuid, 'Mgmt', 'Radnik', 'radnik', true) RETURNING id::text`, f.companyA)

	// Projects in company A.
	f.projectActive = row(`INSERT INTO projects (company_id, name, status) VALUES ($1::uuid, 'Mgmt IntTest Active Project', 'active') RETURNING id::text`, f.companyA)
	f.projectInactive = row(`INSERT INTO projects (company_id, name, status) VALUES ($1::uuid, 'Mgmt IntTest Closed Project', 'closed') RETURNING id::text`, f.companyA)

	// Clean up all fixture data on test completion.
	t.Cleanup(func() {
		exec(`DELETE FROM companies WHERE id IN ($1::uuid, $2::uuid)`, f.companyA, f.companyB)
	})

	return f
}

// ── Service factory ───────────────────────────────────────────────────────────

// newRealSvc wires the real service with real repositories backed by pool.
// Pass a non-nil auditOverride to inject a custom audit repo (e.g. for failure tests).
func newRealSvc(pool *pgxpool.Pool, auditOverride permAuditRepo) *PermissionManagementService {
	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	empRepo := repositories.NewEmployeeRepository(pool)
	projRepo := repositories.NewProjectRepository(pool)
	var ar permAuditRepo
	if auditOverride != nil {
		ar = auditOverride
	} else {
		ar = repositories.NewAuditRepository(pool)
	}
	eval := permissions.NewEvaluator(overrideRepo, projRepo, nil, nil)
	return NewPermissionManagementService(pool, overrideRepo, empRepo, projRepo, ar, eval)
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// failingAuditRepo returns an error from every LogWithTx call, simulating a
// failed audit write to verify that the transaction is rolled back atomically.
type failingAuditRepo struct{}

func (f *failingAuditRepo) LogWithTx(_ context.Context, _ pgx.Tx, _ repositories.AuditParams) error {
	return errors.New("forced audit failure (integration test)")
}

// countActiveOverrides returns the number of unrevoked overrides for an employee and key.
func countActiveOverrides(t *testing.T, pool *pgxpool.Pool, companyID, employeeID, key string) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM employee_permission_overrides
		 WHERE company_id = $1::uuid AND employee_id = $2::uuid
		   AND permission_key = $3 AND revoked_at IS NULL`,
		companyID, employeeID, key).Scan(&n)
	if err != nil {
		t.Fatalf("countActiveOverrides query failed: %v", err)
	}
	return n
}

// countAuditRecords returns the number of audit_logs rows matching company, entity, action.
func countAuditRecords(t *testing.T, pool *pgxpool.Pool, companyID, entityID, action string) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM audit_logs
		 WHERE company_id = $1::uuid AND entity_id = $2::uuid AND action = $3`,
		companyID, entityID, action).Scan(&n)
	if err != nil {
		t.Fatalf("countAuditRecords query failed: %v", err)
	}
	return n
}

// overrideIsRevoked reports whether the given override has revoked_at IS NOT NULL.
func overrideIsRevoked(t *testing.T, pool *pgxpool.Pool, companyID, overrideID string) bool {
	t.Helper()
	var revokedAt *time.Time
	err := pool.QueryRow(context.Background(),
		`SELECT revoked_at FROM employee_permission_overrides WHERE id = $1::uuid AND company_id = $2::uuid`,
		overrideID, companyID).Scan(&revokedAt)
	if err != nil {
		t.Fatalf("overrideIsRevoked query failed: %v", err)
	}
	return revokedAt != nil
}

// globalGrantReq builds a minimal global-scoped allow override request.
func globalGrantReq(key, reason string) dto.CreateOverrideHTTPRequest {
	r := reason
	return dto.CreateOverrideHTTPRequest{
		PermissionKey: key,
		Effect:        "allow",
		Reason:        &r,
	}
}

// ── DB-M01 ─────────────────────────────────────────────────────────────────────

// DB-M01: Successful grant creates both the override record and the audit record
// within the same committed transaction.
func TestMgmtIntegration_M01_SuccessfulGrantCreatesOverrideAndAudit(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	svc := newRealSvc(pool, nil)
	ctx := context.Background()

	req := globalGrantReq(permissions.DailyReportEditOwn, "DB-M01 test grant")
	override, err := svc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empPoslovoda, req)
	if err != nil {
		t.Fatalf("DB-M01: GrantOverride failed: %v", err)
	}

	// Override must exist in the database.
	if n := countActiveOverrides(t, pool, f.companyA, f.empPoslovoda, permissions.DailyReportEditOwn); n != 1 {
		t.Errorf("DB-M01: want 1 active override, got %d", n)
	}

	// Audit record must exist in the same committed transaction.
	if n := countAuditRecords(t, pool, f.companyA, override.ID, "permission_override.grant"); n != 1 {
		t.Errorf("DB-M01: want 1 audit record for grant, got %d", n)
	}

	t.Logf("DB-M01 PASS: override %s and its audit record committed atomically", override.ID)
}

// ── DB-M02 ─────────────────────────────────────────────────────────────────────

// DB-M02: Forced audit failure during grant rolls back the override insert.
// Neither the override nor any audit record must remain committed.
func TestMgmtIntegration_M02_AuditFailureRollsBackGrant(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	svc := newRealSvc(pool, &failingAuditRepo{})
	ctx := context.Background()

	req := globalGrantReq(permissions.WorkerHoursSubmitOwn, "DB-M02 forced audit failure")
	_, err := svc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empPoslovoda, req)
	if err == nil {
		t.Fatal("DB-M02: expected an error when audit fails, got nil")
	}

	// No override must remain after the rollback.
	if n := countActiveOverrides(t, pool, f.companyA, f.empPoslovoda, permissions.WorkerHoursSubmitOwn); n != 0 {
		t.Errorf("DB-M02: override insert was NOT rolled back: found %d active override(s)", n)
	}

	// No orphaned audit row must exist (the audit INSERT was in the same rolled-back tx).
	var total int
	pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM audit_logs WHERE company_id = $1::uuid AND action = 'permission_override.grant' AND employee_id = $2::uuid`,
		f.companyA, f.empPoslovoda).Scan(&total)
	if total != 0 {
		t.Errorf("DB-M02: found %d audit row(s) after rolled-back grant", total)
	}

	t.Log("DB-M02 PASS: grant override and audit both rolled back on forced audit failure")
}

// ── DB-M03 ─────────────────────────────────────────────────────────────────────

// DB-M03: Forced audit failure during revocation preserves the original active override.
// The override's revoked_at must remain NULL after the failed revocation attempt.
func TestMgmtIntegration_M03_AuditFailurePreservesActivePermission(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	ctx := context.Background()

	// First, create a real override using the real service.
	realSvc := newRealSvc(pool, nil)
	req := globalGrantReq(permissions.DailyReportEditOwn, "DB-M03 setup grant")
	override, err := realSvc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empRadnik, req)
	if err != nil {
		t.Fatalf("DB-M03 setup: GrantOverride failed: %v", err)
	}

	// Attempt revocation with a failing audit repo.
	failSvc := newRealSvc(pool, &failingAuditRepo{})
	err = failSvc.RevokeOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empRadnik, override.ID)
	if err == nil {
		t.Fatal("DB-M03: expected an error when audit fails during revocation, got nil")
	}

	// The override must still be active (revoked_at IS NULL).
	if overrideIsRevoked(t, pool, f.companyA, override.ID) {
		t.Error("DB-M03: override was revoked despite audit failure — transaction was not rolled back")
	}

	// No revocation audit record should have been committed.
	if n := countAuditRecords(t, pool, f.companyA, override.ID, "permission_override.revoke"); n != 0 {
		t.Errorf("DB-M03: found %d revoke audit record(s) after failed revocation", n)
	}

	t.Logf("DB-M03 PASS: active override %s preserved after forced audit failure during revocation", override.ID)
}

// ── DB-M04 ─────────────────────────────────────────────────────────────────────

// DB-M04: Expired permission replacement preserves the previous history record
// and creates exactly one new active override.
func TestMgmtIntegration_M04_ExpiredReplacementPreservesHistoryCreatesOne(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	ctx := context.Background()
	svc := newRealSvc(pool, nil)

	// Insert an already-expired override directly into the DB.
	past := time.Now().Add(-48 * time.Hour)
	expired := past.Add(-24 * time.Hour)
	var expiredID string
	err := pool.QueryRow(ctx, `
		INSERT INTO employee_permission_overrides
			(company_id, employee_id, permission_key, effect, valid_from, valid_until, granted_by, reason)
		VALUES ($1::uuid, $2::uuid, $3, 'allow',
		        $4, $5,
		        $6::uuid, 'expired override for DB-M04')
		RETURNING id::text`,
		f.companyA, f.empPoslovoda, permissions.DailyReportEditOwn,
		expired, past,
		f.userA,
	).Scan(&expiredID)
	if err != nil {
		t.Fatalf("DB-M04: failed to insert expired override: %v", err)
	}

	// Replace the expired override.
	reason := "DB-M04 replacement"
	replaceReq := dto.CreateOverrideHTTPRequest{
		PermissionKey:    permissions.DailyReportEditOwn,
		Effect:           "allow",
		Reason:           &reason,
		ReplaceExpiredID: &expiredID,
	}
	newOverride, err := svc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empPoslovoda, replaceReq)
	if err != nil {
		t.Fatalf("DB-M04: ReplaceExpired failed: %v", err)
	}

	// Exactly one active override for the target employee and key.
	if n := countActiveOverrides(t, pool, f.companyA, f.empPoslovoda, permissions.DailyReportEditOwn); n != 1 {
		t.Errorf("DB-M04: want exactly 1 active override after replacement, got %d", n)
	}

	// The expired override must be recorded as revoked (history preserved).
	if !overrideIsRevoked(t, pool, f.companyA, expiredID) {
		t.Error("DB-M04: expired override was not revoked as part of replacement")
	}

	// Two history rows must exist: the original expired + the new replacement.
	var histCount int
	pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM employee_permission_overrides
		 WHERE company_id = $1::uuid AND employee_id = $2::uuid AND permission_key = $3`,
		f.companyA, f.empPoslovoda, permissions.DailyReportEditOwn).Scan(&histCount)
	if histCount != 2 {
		t.Errorf("DB-M04: want 2 total history rows (expired + replacement), got %d", histCount)
	}

	// New override is different from the expired one.
	if newOverride.ID == expiredID {
		t.Error("DB-M04: new override ID must differ from expired override ID")
	}

	t.Logf("DB-M04 PASS: expired %s replaced by %s; 2 history rows; 1 active", expiredID, newOverride.ID)
}

// ── DB-M05 ─────────────────────────────────────────────────────────────────────

// DB-M05: Audit failure during expired permission replacement rolls back the entire
// replacement atomically — the expired override is not revoked and no new override is created.
func TestMgmtIntegration_M05_AuditFailureRollsBackExpiredReplacement(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	ctx := context.Background()

	// Insert an already-expired override.
	past := time.Now().Add(-48 * time.Hour)
	expired := past.Add(-24 * time.Hour)
	var expiredID string
	err := pool.QueryRow(ctx, `
		INSERT INTO employee_permission_overrides
			(company_id, employee_id, permission_key, effect, valid_from, valid_until, granted_by, reason)
		VALUES ($1::uuid, $2::uuid, $3, 'allow',
		        $4, $5,
		        $6::uuid, 'expired for DB-M05')
		RETURNING id::text`,
		f.companyA, f.empRadnik, permissions.DailyReportEditOwn,
		expired, past,
		f.userA,
	).Scan(&expiredID)
	if err != nil {
		t.Fatalf("DB-M05: insert expired override: %v", err)
	}

	// Try to replace with a failing audit repo.
	failSvc := newRealSvc(pool, &failingAuditRepo{})
	reason := "DB-M05 replacement attempt"
	replaceReq := dto.CreateOverrideHTTPRequest{
		PermissionKey:    permissions.DailyReportEditOwn,
		Effect:           "allow",
		Reason:           &reason,
		ReplaceExpiredID: &expiredID,
	}
	_, err = failSvc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empRadnik, replaceReq)
	if err == nil {
		t.Fatal("DB-M05: expected an error on forced audit failure, got nil")
	}

	// The expired override must NOT have been revoked (transaction rolled back).
	if overrideIsRevoked(t, pool, f.companyA, expiredID) {
		t.Error("DB-M05: expired override was revoked despite audit failure — partial commit detected")
	}

	// Only 1 total row must exist — the original expired one, unchanged.
	// The replacement INSERT was rolled back along with the revocation.
	var total int
	pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM employee_permission_overrides
		 WHERE company_id = $1::uuid AND employee_id = $2::uuid AND permission_key = $3`,
		f.companyA, f.empRadnik, permissions.DailyReportEditOwn).Scan(&total)
	if total != 1 {
		t.Errorf("DB-M05: want 1 total row (original expired only), got %d — replacement was not rolled back", total)
	}

	t.Log("DB-M05 PASS: expired replacement rolled back atomically on forced audit failure")
}

// ── DB-M06 ─────────────────────────────────────────────────────────────────────

// DB-M06: Two concurrent requests for the same employee, scope, and permission key
// cannot create duplicate unrevoked overrides. Exactly one must succeed; the other
// must receive ErrPermConflict, enforced by the DB unique partial index.
func TestMgmtIntegration_M06_ConcurrentDuplicateGrantBlocked(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	ctx := context.Background()

	req := globalGrantReq(permissions.WorkerHoursSubmitOwn, "DB-M06 concurrent grant")

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = newRealSvc(pool, nil).GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empPoslovoda, req)
		}(i)
	}
	wg.Wait()

	successes := 0
	for _, err := range errs {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrPermConflict) {
			t.Errorf("DB-M06: unexpected error (want ErrPermConflict): %v", err)
		}
	}
	if successes != 1 {
		t.Errorf("DB-M06: want exactly 1 successful grant, got %d (errors: %v, %v)", successes, errs[0], errs[1])
	}

	// DB must hold exactly one active override.
	if n := countActiveOverrides(t, pool, f.companyA, f.empPoslovoda, permissions.WorkerHoursSubmitOwn); n != 1 {
		t.Errorf("DB-M06: want exactly 1 active override after concurrent grants, got %d", n)
	}

	t.Log("DB-M06 PASS: DB unique partial index blocked duplicate concurrent grant")
}

// ── DB-M07 ─────────────────────────────────────────────────────────────────────

// DB-M07: Concurrent revocation requests produce consistent, documented responses.
// Exactly one revocation must succeed; the other must return ErrPermAlreadyRevoked.
// The audit log must contain exactly one revocation event (no duplicates).
func TestMgmtIntegration_M07_ConcurrentRevocationConsistent(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	ctx := context.Background()

	// Create a single override to revoke concurrently.
	svc := newRealSvc(pool, nil)
	req := globalGrantReq(permissions.DailyReportEditOwn, "DB-M07 setup for concurrent revoke")
	override, err := svc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empPoslovoda, req)
	if err != nil {
		t.Fatalf("DB-M07 setup: GrantOverride failed: %v", err)
	}

	// Two goroutines, each with a separate service instance backed by the same pool,
	// attempt to revoke the same override concurrently.
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs[idx] = newRealSvc(pool, nil).RevokeOverride(ctx,
				f.companyA, f.userA, f.empDirektor, f.empPoslovoda, override.ID)
		}(i)
	}
	wg.Wait()

	// Count successes and expected failures.
	successes := 0
	for _, err := range errs {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrPermAlreadyRevoked) && !errors.Is(err, ErrNotFound) {
			t.Errorf("DB-M07: unexpected error (want ErrPermAlreadyRevoked or ErrNotFound): %v", err)
		}
	}
	if successes != 1 {
		t.Errorf("DB-M07: want exactly 1 successful revocation, got %d (errors: %v, %v)", successes, errs[0], errs[1])
	}

	// Exactly one audit record for the revocation — no duplicates.
	if n := countAuditRecords(t, pool, f.companyA, override.ID, "permission_override.revoke"); n != 1 {
		t.Errorf("DB-M07: want exactly 1 revocation audit record, got %d", n)
	}

	// The override must be revoked in the DB.
	if !overrideIsRevoked(t, pool, f.companyA, override.ID) {
		t.Error("DB-M07: override is not revoked after concurrent revocation")
	}

	t.Logf("DB-M07 PASS: concurrent revocation of %s — 1 success, 1 audit record", override.ID)
}

// ── DB-M08 ─────────────────────────────────────────────────────────────────────

// DB-M08: Cross-company revocation attempts cannot modify permission records or
// audit history. Using company B's context to revoke an override in company A
// must return ErrNotFound and leave both DB tables unchanged.
func TestMgmtIntegration_M08_CrossCompanyRevocationBlocked(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	ctx := context.Background()

	// Create an override in company A.
	svc := newRealSvc(pool, nil)
	req := globalGrantReq(permissions.WorkerHoursSubmitOwn, "DB-M08 company A override")
	override, err := svc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empPoslovoda, req)
	if err != nil {
		t.Fatalf("DB-M08 setup: GrantOverride failed: %v", err)
	}

	// A user from company B creates a separate employee record in B for the target
	// lookup (the service companyID-scopes GetByID).
	userB := ""
	pool.QueryRow(ctx, `INSERT INTO users (company_id, email, password_hash, role) VALUES ($1::uuid, $2, 'x', 'direktor') RETURNING id::text`,
		f.companyB, fmt.Sprintf("mgmt-inttest+b+%s@example.com", f.companyB[:8])).Scan(&userB)
	empPoslovodaB := ""
	pool.QueryRow(ctx, `INSERT INTO employees (company_id, first_name, last_name, role, active) VALUES ($1::uuid, 'Cross', 'Poslovoda', 'poslovoda', true) RETURNING id::text`,
		f.companyB).Scan(&empPoslovodaB)

	// Attempt to revoke company A's override using company B's companyID.
	// The service's GetByID scopes by companyID — company B cannot see company A's override.
	err = svc.RevokeOverride(ctx, f.companyB, userB, "", empPoslovodaB, override.ID)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("DB-M08: want ErrNotFound for cross-company revoke, got %v", err)
	}

	// Company A override must remain active.
	if overrideIsRevoked(t, pool, f.companyA, override.ID) {
		t.Error("DB-M08: override in company A was revoked by cross-company request")
	}

	// No revoke audit record for company A override.
	if n := countAuditRecords(t, pool, f.companyA, override.ID, "permission_override.revoke"); n != 0 {
		t.Errorf("DB-M08: found %d revoke audit record(s) after cross-company attempt", n)
	}

	t.Log("DB-M08 PASS: cross-company revocation blocked; no DB side effects")
}

// ── DB-M09 ─────────────────────────────────────────────────────────────────────

// DB-M09: Service-level duration validation rejects valid_until - valid_from > 365 days
// before attempting any database mutation. The DB must remain unchanged.
func TestMgmtIntegration_M09_DurationCapEnforcedBeforeDB(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	ctx := context.Background()
	svc := newRealSvc(pool, nil)

	from := time.Now()
	until := from.Add(366 * 24 * time.Hour) // exceeds 365-day cap
	reason := "DB-M09 duration test"
	req := dto.CreateOverrideHTTPRequest{
		PermissionKey: permissions.DailyReportEditOwn,
		Effect:        "allow",
		ValidFrom:     &from,
		ValidUntil:    &until,
		Reason:        &reason,
	}

	_, err := svc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empPoslovoda, req)
	if AsValidationError(err) == nil {
		t.Fatalf("DB-M09: want ValidationError for >365-day duration, got %v", err)
	}

	// No override must have been inserted.
	if n := countActiveOverrides(t, pool, f.companyA, f.empPoslovoda, permissions.DailyReportEditOwn); n != 0 {
		t.Errorf("DB-M09: found %d override(s) after service-level validation rejection", n)
	}

	// No audit record must exist.
	var total int
	pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM audit_logs
		 WHERE company_id = $1::uuid AND employee_id = $2::uuid AND action = 'permission_override.grant'`,
		f.companyA, f.empPoslovoda).Scan(&total)
	if total != 0 {
		t.Errorf("DB-M09: found %d audit row(s) after validation-rejected grant", total)
	}

	t.Log("DB-M09 PASS: 366-day duration rejected at service level; DB unchanged")
}

// ── DB-M10 ─────────────────────────────────────────────────────────────────────

// DB-M10: Granting or revoking an override through the management service is correctly
// reflected by the evaluator, confirming that the evaluator reads from the same committed
// DB rows written by the management service.
//
// Note on operational-endpoint authorization: existing route-level RequireRoles guards
// are not wired to the evaluator (that integration is Phase 3). This test verifies the
// storage and read path are consistent, not that endpoint behavior changes.
func TestMgmtIntegration_M10_EvaluatorReflectsGrantAndRevoke(t *testing.T) {
	pool := mgmtIntegrationDB(t)
	f := setupMgmtFixtures(t, pool)
	ctx := context.Background()
	svc := newRealSvc(pool, nil)

	// Baseline: radnik does NOT hold DailyReportEditOwn by default (not in EligibleRoles).
	overrideRepo := repositories.NewPermissionOverrideRepository(pool)
	projRepo := repositories.NewProjectRepository(pool)
	eval := permissions.NewEvaluator(overrideRepo, projRepo, nil, nil)

	radnikActor := permissions.EvaluatorActor{
		EmployeeID: f.empRadnik,
		CompanyID:  f.companyA,
		Role:       "radnik",
		Active:     true,
	}

	baselineDecision := eval.Evaluate(ctx, permissions.PermissionRequest{Actor: radnikActor, Key: permissions.DailyReportEditOwn})
	if baselineDecision.Allowed {
		t.Error("DB-M10 baseline: radnik should NOT hold daily_reports.edit_own by default")
	}

	// Grant the override via the management service.
	req := globalGrantReq(permissions.DailyReportEditOwn, "DB-M10 grant for radnik")
	override, err := svc.GrantOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empRadnik, req)
	if err != nil {
		t.Fatalf("DB-M10: GrantOverride failed: %v", err)
	}

	// The evaluator must now show allowed for radnik.
	afterGrantDecision := eval.Evaluate(ctx, permissions.PermissionRequest{Actor: radnikActor, Key: permissions.DailyReportEditOwn})
	if !afterGrantDecision.Allowed {
		t.Errorf("DB-M10: evaluator should show allowed after grant, got source=%s", afterGrantDecision.Source)
	}
	if afterGrantDecision.Source != permissions.SourceExplicitGrant {
		t.Errorf("DB-M10: want source=%s after grant, got %s", permissions.SourceExplicitGrant, afterGrantDecision.Source)
	}

	// Revoke the override via the management service.
	err = svc.RevokeOverride(ctx, f.companyA, f.userA, f.empDirektor, f.empRadnik, override.ID)
	if err != nil {
		t.Fatalf("DB-M10: RevokeOverride failed: %v", err)
	}

	// The evaluator must revert to denied for radnik.
	afterRevokeDecision := eval.Evaluate(ctx, permissions.PermissionRequest{Actor: radnikActor, Key: permissions.DailyReportEditOwn})
	if afterRevokeDecision.Allowed {
		t.Errorf("DB-M10: evaluator should show denied after revoke, got source=%s", afterRevokeDecision.Source)
	}

	// Effective preview confirms target-employee evaluation (not requesting manager).
	radnikEffective, err := svc.EffectivePermissions(ctx, f.companyA, f.empRadnik, nil)
	if err != nil {
		t.Fatalf("DB-M10: EffectivePermissions for radnik failed: %v", err)
	}
	for _, entry := range radnikEffective {
		if entry.Definition.Key == permissions.DailyReportEditOwn {
			if entry.Decision.Allowed {
				t.Error("DB-M10: effective preview shows radnik as allowed for edit_own after revoke")
			}
			break
		}
	}

	t.Logf("DB-M10 PASS: evaluator correctly reflected grant (source=%s) and subsequent revoke",
		permissions.SourceExplicitGrant)
}
