package permissions_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
)

// ── Mock implementations ──────────────────────────────────────────────────────

type mockOverrides struct {
	overrides []dto.PermissionOverride
	err       error
}

func (m *mockOverrides) GetActiveForEmployee(_ context.Context, _, _ string) ([]dto.PermissionOverride, error) {
	return m.overrides, m.err
}

type mockAssignments struct {
	assigned  bool
	assignErr error
	refs      []dto.ProjectAssignmentRef
	batchErr  error
}

func (m *mockAssignments) IsAssigned(_ context.Context, _, _, _, _ string) (bool, error) {
	return m.assigned, m.assignErr
}

func (m *mockAssignments) GetAssignmentsForEmployee(_ context.Context, _, _ string) ([]dto.ProjectAssignmentRef, error) {
	return m.refs, m.batchErr
}

// ── Test helpers ──────────────────────────────────────────────────────────────

var t0 = time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)

func fixedClock(t time.Time) permissions.Clock {
	return func() time.Time { return t }
}

func strPtr(s string) *string        { return &s }
func timePtr(t time.Time) *time.Time { return &t }

func makeEvaluator(overrides []dto.PermissionOverride, assigned bool) permissions.PermissionEvaluator {
	return permissions.NewEvaluator(
		&mockOverrides{overrides: overrides},
		&mockAssignments{assigned: assigned},
		nil,
		fixedClock(t0),
	)
}

func activeActor(role string) permissions.EvaluatorActor {
	return permissions.EvaluatorActor{
		EmployeeID: "emp-1",
		CompanyID:  "co-1",
		Role:       role,
		Active:     true,
	}
}

func projectReq(actor permissions.EvaluatorActor, key permissions.Key, projectID string) permissions.PermissionRequest {
	return permissions.PermissionRequest{Actor: actor, Key: key, ProjectID: strPtr(projectID)}
}

func globalReq(actor permissions.EvaluatorActor, key permissions.Key) permissions.PermissionRequest {
	return permissions.PermissionRequest{Actor: actor, Key: key}
}

// ── Evaluate tests ────────────────────────────────────────────────────────────

// T01: Baseline role permission granted (direktor, project-scoped, no assignment required).
func TestEvaluate_T01_BaselineRoleDefault(t *testing.T) {
	ev := makeEvaluator(nil, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("direktor"), permissions.DailyReportCreate, "proj-1"))
	if !d.Allowed || d.Source != permissions.SourceRoleDefault {
		t.Fatalf("want allowed/role_default, got %v/%v", d.Allowed, d.Source)
	}
}

// T02: Baseline assignment permission granted (poslovoda assigned to project).
func TestEvaluate_T02_BaselineAssignment(t *testing.T) {
	ev := makeEvaluator(nil, true)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("poslovoda"), permissions.DailyReportCreate, "proj-1"))
	if !d.Allowed || d.Source != permissions.SourceAssignment {
		t.Fatalf("want allowed/assignment, got %v/%v", d.Allowed, d.Source)
	}
}

// T03: No assignment and no override — project-scoped permission denied.
func TestEvaluate_T03_NoAssignmentDenied(t *testing.T) {
	ev := makeEvaluator(nil, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("poslovoda"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceNoPermission {
		t.Fatalf("want denied/no_permission, got %v/%v", d.Allowed, d.Source)
	}
}

// T04: Project-specific explicit grant allows an otherwise ineligible role.
func TestEvaluate_T04_ExplicitProjectGrant(t *testing.T) {
	overrides := []dto.PermissionOverride{{
		ID:            "ov-1",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ValidFrom:     t0.Add(-time.Hour),
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.DailyReportCreate, "proj-1"))
	if !d.Allowed || d.Source != permissions.SourceExplicitGrant || d.MatchedOverrideID == nil || *d.MatchedOverrideID != "ov-1" {
		t.Fatalf("want allowed/explicit_grant ov-1, got %v/%v %v", d.Allowed, d.Source, d.MatchedOverrideID)
	}
}

// T05: Company-wide explicit grant allows an ineligible role on a global permission.
func TestEvaluate_T05_ExplicitGlobalGrant(t *testing.T) {
	// radnik is not in EligibleRoles for DailyReportEditOwn; a global grant makes it allowed.
	overrides := []dto.PermissionOverride{{
		ID:            "ov-2",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     nil,
		PermissionKey: permissions.DailyReportEditOwn,
		Effect:        "allow",
		ValidFrom:     t0.Add(-time.Hour),
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), globalReq(activeActor("radnik"), permissions.DailyReportEditOwn))
	if !d.Allowed || d.Source != permissions.SourceExplicitGrant {
		t.Fatalf("want allowed/explicit_grant, got %v/%v", d.Allowed, d.Source)
	}
}

// T06: Explicit denial overrides role default.
func TestEvaluate_T06_ExplicitDeny(t *testing.T) {
	overrides := []dto.PermissionOverride{{
		ID:            "ov-3",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "deny",
		ValidFrom:     t0.Add(-time.Hour),
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("inzenjer"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceExplicitDeny {
		t.Fatalf("want denied/explicit_deny, got %v/%v", d.Allowed, d.Source)
	}
}

// T07: Project-scoped denial wins over a global grant (deny-wins invariant).
func TestEvaluate_T07_ProjectDenyWinsOverGlobalGrant(t *testing.T) {
	overrides := []dto.PermissionOverride{
		{
			ID:            "ov-global-grant",
			CompanyID:     "co-1",
			EmployeeID:    "emp-1",
			ProjectID:     nil,
			PermissionKey: permissions.DailyReportCreate,
			Effect:        "allow",
			ValidFrom:     t0.Add(-time.Hour),
		},
		{
			ID:            "ov-proj-deny",
			CompanyID:     "co-1",
			EmployeeID:    "emp-1",
			ProjectID:     strPtr("proj-1"),
			PermissionKey: permissions.DailyReportCreate,
			Effect:        "deny",
			ValidFrom:     t0.Add(-time.Hour),
		},
	}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceExplicitDeny {
		t.Fatalf("want denied/explicit_deny, got %v/%v", d.Allowed, d.Source)
	}
}

// T08: Global denial wins over a project-scoped grant (deny-wins invariant).
func TestEvaluate_T08_GlobalDenyWinsOverProjectGrant(t *testing.T) {
	overrides := []dto.PermissionOverride{
		{
			ID:            "ov-proj-grant",
			CompanyID:     "co-1",
			EmployeeID:    "emp-1",
			ProjectID:     strPtr("proj-1"),
			PermissionKey: permissions.DailyReportCreate,
			Effect:        "allow",
			ValidFrom:     t0.Add(-time.Hour),
		},
		{
			ID:            "ov-global-deny",
			CompanyID:     "co-1",
			EmployeeID:    "emp-1",
			ProjectID:     nil,
			PermissionKey: permissions.DailyReportCreate,
			Effect:        "deny",
			ValidFrom:     t0.Add(-time.Hour),
		},
	}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceExplicitDeny {
		t.Fatalf("want denied/explicit_deny, got %v/%v", d.Allowed, d.Source)
	}
}

// T09: Expired override is ignored (valid_until in the past).
func TestEvaluate_T09_ExpiredOverrideIgnored(t *testing.T) {
	pastTime := t0.Add(-time.Hour)
	overrides := []dto.PermissionOverride{{
		ID:            "ov-expired",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ValidFrom:     t0.Add(-2 * time.Hour),
		ValidUntil:    &pastTime,
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.DailyReportCreate, "proj-1"))
	// radnik not eligible by role, assignment=false, expired override → denied
	if d.Allowed || d.Source != permissions.SourceNoPermission {
		t.Fatalf("want denied/no_permission (expired override ignored), got %v/%v", d.Allowed, d.Source)
	}
}

// T10: Future-dated override is ignored (valid_from in the future).
func TestEvaluate_T10_FutureDatedOverrideIgnored(t *testing.T) {
	overrides := []dto.PermissionOverride{{
		ID:            "ov-future",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ValidFrom:     t0.Add(time.Hour),
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed {
		t.Fatalf("want denied (future-dated override ignored), got allowed/%v", d.Source)
	}
}

// T11: Revoked override is ignored (revoked_at is set).
func TestEvaluate_T11_RevokedOverrideIgnored(t *testing.T) {
	revokedAt := t0.Add(-30 * time.Minute)
	overrides := []dto.PermissionOverride{{
		ID:            "ov-revoked",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ValidFrom:     t0.Add(-time.Hour),
		RevokedAt:     &revokedAt,
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed {
		t.Fatalf("want denied (revoked override ignored), got allowed/%v", d.Source)
	}
}

// T12: Override is active exactly at valid_from (boundary inclusive).
func TestEvaluate_T12_ExactBoundaryActiveAtValidFrom(t *testing.T) {
	// valid_from == now: IsActive checks ValidFrom.After(now) which is false → active.
	overrides := []dto.PermissionOverride{{
		ID:            "ov-boundary",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ValidFrom:     t0,
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.DailyReportCreate, "proj-1"))
	if !d.Allowed || d.Source != permissions.SourceExplicitGrant {
		t.Fatalf("want allowed/explicit_grant at exact valid_from, got %v/%v", d.Allowed, d.Source)
	}
}

// T13: Protected role ceiling cannot be bypassed by an explicit grant.
// WorkerHoursSubmitTeam has ceiling "poslovoda"; radnik is below the ceiling.
// The ceiling check (step 4) runs before override lookup (step 6).
func TestEvaluate_T13_CeilingBlocksOverride(t *testing.T) {
	overrides := []dto.PermissionOverride{{
		ID:            "ov-team-grant",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.WorkerHoursSubmitTeam,
		Effect:        "allow",
		ValidFrom:     t0.Add(-time.Hour),
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.WorkerHoursSubmitTeam, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceRoleCeiling {
		t.Fatalf("want denied/role_ceiling, got %v/%v", d.Allowed, d.Source)
	}
}

// T14: Cross-company / empty CompanyID rejected.
func TestEvaluate_T14_EmptyCompanyIDRejected(t *testing.T) {
	actor := permissions.EvaluatorActor{EmployeeID: "emp-1", CompanyID: "", Role: "direktor", Active: true}
	ev := makeEvaluator(nil, false)
	d := ev.Evaluate(context.Background(), projectReq(actor, permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceCrossCompany {
		t.Fatalf("want denied/cross_company, got %v/%v", d.Allowed, d.Source)
	}
}

// T15: Inactive employee rejected.
func TestEvaluate_T15_InactiveEmployeeRejected(t *testing.T) {
	actor := permissions.EvaluatorActor{EmployeeID: "emp-1", CompanyID: "co-1", Role: "direktor", Active: false}
	ev := makeEvaluator(nil, false)
	d := ev.Evaluate(context.Background(), projectReq(actor, permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceInactiveEmployee {
		t.Fatalf("want denied/inactive_employee, got %v/%v", d.Allowed, d.Source)
	}
}

// T16: Unknown permission key rejected.
func TestEvaluate_T16_UnknownKeyRejected(t *testing.T) {
	ev := makeEvaluator(nil, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("direktor"), "nonexistent.key", "proj-1"))
	if d.Allowed || d.Source != permissions.SourceUnknownKey {
		t.Fatalf("want denied/unknown_key, got %v/%v", d.Allowed, d.Source)
	}
}

// T17a: Global permission evaluated with a projectID is an invalid scope.
func TestEvaluate_T17a_InvalidScope_GlobalPermWithProjectID(t *testing.T) {
	ev := makeEvaluator(nil, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("direktor"), permissions.DailyReportEditOwn, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceInvalidScope {
		t.Fatalf("want denied/invalid_scope (global perm + projectID), got %v/%v", d.Allowed, d.Source)
	}
}

// T17b: Project permission evaluated without a projectID is an invalid scope.
func TestEvaluate_T17b_InvalidScope_ProjectPermWithNilProjectID(t *testing.T) {
	ev := makeEvaluator(nil, false)
	d := ev.Evaluate(context.Background(), globalReq(activeActor("direktor"), permissions.DailyReportCreate))
	if d.Allowed || d.Source != permissions.SourceInvalidScope {
		t.Fatalf("want denied/invalid_scope (project perm + nil projectID), got %v/%v", d.Allowed, d.Source)
	}
}

// T18: Mandatory business rule cannot be bypassed by an explicit grant.
// Rules run in step 5, before override lookup in step 6.
func TestEvaluate_T18_BusinessRuleBlocksGrant(t *testing.T) {
	overrides := []dto.PermissionOverride{{
		ID:            "ov-grant",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ValidFrom:     t0.Add(-time.Hour),
	}}
	rule := func(_ permissions.PermissionRequest) bool { return false }
	ev := permissions.NewEvaluator(
		&mockOverrides{overrides: overrides},
		&mockAssignments{},
		[]permissions.BusinessRule{rule},
		fixedClock(t0),
	)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("direktor"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceBusinessRule {
		t.Fatalf("want denied/business_rule, got %v/%v", d.Allowed, d.Source)
	}
}

// T19: Override repository failure denies access (fail closed).
func TestEvaluate_T19_RepositoryErrorFailsClosed(t *testing.T) {
	ev := permissions.NewEvaluator(
		&mockOverrides{err: errors.New("connection refused")},
		&mockAssignments{},
		nil,
		fixedClock(t0),
	)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("direktor"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceRepositoryError {
		t.Fatalf("want denied/repository_error, got %v/%v", d.Allowed, d.Source)
	}
}

// T20: Role change invalidates an incompatible grant due to ceiling.
// A radnik actor with an in-DB grant for WorkerHoursSubmitTeam (ceiling="poslovoda")
// is denied at step 4 — before the override is ever consulted.
func TestEvaluate_T20_RoleChangeCeilingInvalidatesGrant(t *testing.T) {
	overrides := []dto.PermissionOverride{{
		ID:            "ov-team-grant",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.WorkerHoursSubmitTeam,
		Effect:        "allow",
		ValidFrom:     t0.Add(-time.Hour),
	}}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.WorkerHoursSubmitTeam, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceRoleCeiling {
		t.Fatalf("want denied/role_ceiling after role change, got %v/%v", d.Allowed, d.Source)
	}
}

// T21: Multiple applicable overrides resolve deterministically — deny wins over grant.
func TestEvaluate_T21_DenyWinsOverGrantDeterministically(t *testing.T) {
	overrides := []dto.PermissionOverride{
		{
			ID:            "ov-grant",
			CompanyID:     "co-1",
			EmployeeID:    "emp-1",
			ProjectID:     strPtr("proj-1"),
			PermissionKey: permissions.DailyReportCreate,
			Effect:        "allow",
			ValidFrom:     t0.Add(-time.Hour),
		},
		{
			ID:            "ov-deny",
			CompanyID:     "co-1",
			EmployeeID:    "emp-1",
			ProjectID:     strPtr("proj-1"),
			PermissionKey: permissions.DailyReportCreate,
			Effect:        "deny",
			ValidFrom:     t0.Add(-time.Hour),
		},
	}
	ev := makeEvaluator(overrides, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.DailyReportCreate, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceExplicitDeny {
		t.Fatalf("want denied/explicit_deny, got %v/%v", d.Allowed, d.Source)
	}
}

// ── EvaluateBatch tests ───────────────────────────────────────────────────────

// T22: EvaluateBatch matches individual Evaluate for each project.
func TestEvaluateBatch_T22_MatchesIndividualEvaluate(t *testing.T) {
	overrides := []dto.PermissionOverride{{
		ID:            "ov-grant-p2",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-2"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "allow",
		ValidFrom:     t0.Add(-time.Hour),
	}}
	projectIDs := []string{"proj-1", "proj-2", "proj-3"}
	actor := activeActor("radnik")

	batchEv := permissions.NewEvaluator(
		&mockOverrides{overrides: overrides},
		&mockAssignments{assigned: false, refs: nil},
		nil,
		fixedClock(t0),
	)
	batchResults := batchEv.EvaluateBatch(context.Background(), actor, permissions.DailyReportCreate, projectIDs)

	for _, pid := range projectIDs {
		pid := pid
		singleEv := makeEvaluator(overrides, false)
		want := singleEv.Evaluate(context.Background(), projectReq(actor, permissions.DailyReportCreate, pid))
		got := batchResults[pid]
		if want.Allowed != got.Allowed || want.Source != got.Source {
			t.Errorf("project %s: single=%v/%v, batch=%v/%v", pid, want.Allowed, want.Source, got.Allowed, got.Source)
		}
	}
}

// ── EffectivePermissions tests ────────────────────────────────────────────────

// T23: EffectivePermissions returns correct decision sources for all catalogue keys.
func TestEffectivePermissions_T23_CorrectSourcesForAllKeys(t *testing.T) {
	// Set up: inzenjer on project "proj-1" with one denial override for DailyReportCreate.
	overrides := []dto.PermissionOverride{{
		ID:            "ov-deny-create",
		CompanyID:     "co-1",
		EmployeeID:    "emp-1",
		ProjectID:     strPtr("proj-1"),
		PermissionKey: permissions.DailyReportCreate,
		Effect:        "deny",
		ValidFrom:     t0.Add(-time.Hour),
	}}
	ev := makeEvaluator(overrides, false)
	actor := activeActor("inzenjer")
	entries := ev.EffectivePermissions(context.Background(), actor, strPtr("proj-1"))

	entryByKey := make(map[permissions.Key]permissions.EffectivePermissionEntry)
	for _, e := range entries {
		entryByKey[e.Definition.Key] = e
	}

	all := permissions.All()
	if len(entries) != len(all) {
		t.Fatalf("want %d entries (one per catalogue key), got %d", len(all), len(entries))
	}

	// DailyReportCreate: inzenjer is eligible by role but has an explicit denial.
	if e, ok := entryByKey[permissions.DailyReportCreate]; !ok || e.Decision.Allowed || e.Decision.Source != permissions.SourceExplicitDeny {
		t.Errorf("DailyReportCreate: want denied/explicit_deny, got %v/%v", e.Decision.Allowed, e.Decision.Source)
	}
	// DocumentsView: inzenjer is eligible by role, no override.
	if e, ok := entryByKey[permissions.DocumentsView]; !ok || !e.Decision.Allowed || e.Decision.Source != permissions.SourceRoleDefault {
		t.Errorf("DocumentsView: want allowed/role_default, got %v/%v", e.Decision.Allowed, e.Decision.Source)
	}
	// DailyReportEditOwn: global scope, inzenjer eligible → role_default.
	if e, ok := entryByKey[permissions.DailyReportEditOwn]; !ok || !e.Decision.Allowed || e.Decision.Source != permissions.SourceRoleDefault {
		t.Errorf("DailyReportEditOwn: want allowed/role_default, got %v/%v", e.Decision.Allowed, e.Decision.Source)
	}
	// WorkerHoursSubmitTeam: inzenjer not in EligibleRoles (poslovoda only) → denied.
	if e, ok := entryByKey[permissions.WorkerHoursSubmitTeam]; !ok || e.Decision.Allowed {
		t.Errorf("WorkerHoursSubmitTeam: want denied, got allowed/%v", e.Decision.Source)
	}
}

// ── Additional edge cases ─────────────────────────────────────────────────────

// Radnik with no assignment and no override is denied on project-scoped permission.
func TestEvaluate_RadnikNoAssignmentNoOverride(t *testing.T) {
	ev := makeEvaluator(nil, false)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.ProjectsView, "proj-1"))
	if d.Allowed || d.Source != permissions.SourceNoPermission {
		t.Fatalf("want denied/no_permission, got %v/%v", d.Allowed, d.Source)
	}
}

// Radnik assigned to project is allowed on project-scoped permission they are eligible for.
func TestEvaluate_RadnikAssignedAllowed(t *testing.T) {
	ev := makeEvaluator(nil, true)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("radnik"), permissions.ProjectsView, "proj-1"))
	if !d.Allowed || d.Source != permissions.SourceAssignment {
		t.Fatalf("want allowed/assignment, got %v/%v", d.Allowed, d.Source)
	}
}

// Poslovoda meets ceiling for WorkerHoursSubmitTeam and is assigned → allowed.
func TestEvaluate_PoslovodaMeetsCeiling(t *testing.T) {
	ev := makeEvaluator(nil, true)
	d := ev.Evaluate(context.Background(), projectReq(activeActor("poslovoda"), permissions.WorkerHoursSubmitTeam, "proj-1"))
	if !d.Allowed || d.Source != permissions.SourceAssignment {
		t.Fatalf("want allowed/assignment, got %v/%v", d.Allowed, d.Source)
	}
}

// EvaluateBatch returns empty map for empty projectIDs slice.
func TestEvaluateBatch_EmptyProjectIDs(t *testing.T) {
	ev := makeEvaluator(nil, false)
	results := ev.EvaluateBatch(context.Background(), activeActor("direktor"), permissions.DailyReportCreate, nil)
	if len(results) != 0 {
		t.Fatalf("want empty map for nil projectIDs, got %d entries", len(results))
	}
}

// ActorFromAuth sets Active=true.
func TestActorFromAuth_SetsActiveTrue(t *testing.T) {
	a := permissions.ActorFromAuth("emp-1", "co-1", "direktor")
	if !a.Active || a.EmployeeID != "emp-1" || a.CompanyID != "co-1" || a.Role != "direktor" {
		t.Fatalf("unexpected actor: %+v", a)
	}
}

// ── ensure unused imports are used (compilation check) ────────────────────────

var _ = timePtr
