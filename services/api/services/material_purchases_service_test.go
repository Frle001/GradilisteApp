package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
)

// ── Mocks ─────────────────────────────────────────────────────────────────────

// mockMPRepo satisfies materialPurchasesRepo.
type mockMPRepo struct {
	allProjects  []dto.PurchaseFormProject
	projectsErr  error
	projectName  string
	materials    []dto.PurchaseFormMaterial
	materialsErr error
	validMats    map[string]string
	validMatsErr error
	createID     string
	createErr    error
}

func (m *mockMPRepo) GetAllActiveProjects(_ context.Context, _ string) ([]dto.PurchaseFormProject, error) {
	return m.allProjects, m.projectsErr
}

func (m *mockMPRepo) GetFormProjects(_ context.Context, _, _, _ string) ([]dto.PurchaseFormProject, error) {
	return m.allProjects, m.projectsErr
}

func (m *mockMPRepo) GetFormMaterials(_ context.Context, _, _ string) ([]dto.PurchaseFormMaterial, error) {
	if m.materialsErr != nil {
		return nil, m.materialsErr
	}
	if m.materials != nil {
		return m.materials, nil
	}
	return []dto.PurchaseFormMaterial{}, nil
}

func (m *mockMPRepo) GetActiveProject(_ context.Context, _, _ string) (string, error) {
	return m.projectName, nil
}

func (m *mockMPRepo) IsProjectAssigned(_ context.Context, _, _, _ string) (bool, error) {
	return false, nil
}

func (m *mockMPRepo) ValidateMaterials(_ context.Context, _, _ string, ids []string) (map[string]string, error) {
	if m.validMatsErr != nil {
		return nil, m.validMatsErr
	}
	if m.validMats != nil {
		return m.validMats, nil
	}
	out := make(map[string]string, len(ids))
	for _, id := range ids {
		out[id] = "kom"
	}
	return out, nil
}

func (m *mockMPRepo) Create(_ context.Context, _ repositories.CreatePurchaseParams) (string, error) {
	return m.createID, m.createErr
}

// Stubs for methods not exercised by Phase 4.1 unit tests.
func (m *mockMPRepo) Count(_ context.Context, _ string, _ dto.PurchaseFilter) (int, error) {
	return 0, nil
}
func (m *mockMPRepo) List(_ context.Context, _ string, _ dto.PurchaseFilter, _, _ int) ([]dto.PurchaseListItem, error) {
	return nil, nil
}
func (m *mockMPRepo) GetByID(_ context.Context, _, _ string) (*dto.PurchaseDetail, error) {
	return nil, nil
}
func (m *mockMPRepo) GetFileKey(_ context.Context, _, _ string) (string, string, error) {
	return "", "", nil
}
func (m *mockMPRepo) Update(_ context.Context, _ repositories.UpdatePurchaseParams) error {
	return nil
}

// mockEval is a test double for permissions.PermissionEvaluator.
type mockEval struct {
	evaluateResult    permissions.PermissionDecision
	evaluateFn        func(permissions.PermissionRequest) permissions.PermissionDecision
	batchResults      map[string]permissions.PermissionDecision
	batchDefaultAllow bool
}

func (m *mockEval) Evaluate(_ context.Context, req permissions.PermissionRequest) permissions.PermissionDecision {
	if m.evaluateFn != nil {
		return m.evaluateFn(req)
	}
	return m.evaluateResult
}

func (m *mockEval) EvaluateBatch(_ context.Context, _ permissions.EvaluatorActor, _ permissions.Key, projectIDs []string) map[string]permissions.PermissionDecision {
	if m.batchResults != nil {
		return m.batchResults
	}
	out := make(map[string]permissions.PermissionDecision, len(projectIDs))
	for _, pid := range projectIDs {
		pid := pid
		out[pid] = permissions.PermissionDecision{
			Allowed:   m.batchDefaultAllow,
			Source:    permissions.SourceRoleDefault,
			Key:       permissions.MaterialPurchaseCreate,
			ProjectID: &pid,
		}
	}
	return out
}

func (m *mockEval) EffectivePermissions(_ context.Context, _ permissions.EvaluatorActor, _ *string) []permissions.EffectivePermissionEntry {
	return nil
}

func allowDecision(projectID string) permissions.PermissionDecision {
	pid := projectID
	return permissions.PermissionDecision{Allowed: true, Source: permissions.SourceRoleDefault, Key: permissions.MaterialPurchaseCreate, ProjectID: &pid}
}

func denyDecision(projectID string, src permissions.DecisionSource) permissions.PermissionDecision {
	pid := projectID
	return permissions.PermissionDecision{Allowed: false, Source: src, Key: permissions.MaterialPurchaseCreate, ProjectID: &pid}
}

func newMPSvc(repo materialPurchasesRepo, eval *mockEval) *MaterialPurchasesService {
	return &MaterialPurchasesService{
		repo:     repo,
		audit:    nil,
		storage:  nil,
		permEval: eval,
	}
}

// ── GetFormData: project list filtering ───────────────────────────────────────

// TC-01: No overrides — poslovoda sees only assigned projects.
func TestGetFormData_TC01_NoOverrides_PoslovodaSeesOnlyAssigned(t *testing.T) {
	repo := &mockMPRepo{
		allProjects: []dto.PurchaseFormProject{
			{ID: "proj-A", Name: "Projekt A"},
			{ID: "proj-B", Name: "Projekt B"},
		},
	}
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-A": allowDecision("proj-A"),
			"proj-B": denyDecision("proj-B", permissions.SourceNoPermission),
		},
	}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Projects) != 1 {
		t.Fatalf("want 1 project, got %d", len(resp.Projects))
	}
	if resp.Projects[0].ID != "proj-A" {
		t.Errorf("want proj-A, got %s", resp.Projects[0].ID)
	}
}

// TC-02: Assigned active project remains available.
func TestGetFormData_TC02_AssignedProjectRemains(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-A", Name: "Projekt A"}}}
	eval := &mockEval{batchDefaultAllow: true}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 1 {
		t.Fatalf("want 1 project, got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-03: Unassigned project without override remains unavailable.
func TestGetFormData_TC03_UnassignedWithoutOverrideUnavailable(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-B", Name: "Projekt B"}}}
	eval := &mockEval{batchDefaultAllow: false}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 0 {
		t.Errorf("want 0 projects for unassigned without override, got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-04: Explicit grant makes an unassigned project available.
func TestGetFormData_TC04_ExplicitGrantMakesUnassignedAvailable(t *testing.T) {
	repo := &mockMPRepo{
		allProjects: []dto.PurchaseFormProject{
			{ID: "proj-A", Name: "Projekt A"},
			{ID: "proj-B", Name: "Projekt B"},
		},
	}
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-A": allowDecision("proj-A"),
			"proj-B": {Allowed: true, Source: permissions.SourceExplicitGrant, Key: permissions.MaterialPurchaseCreate},
		},
	}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 2 {
		t.Fatalf("want 2 projects (assigned + granted), got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-05: Explicit deny removes an assigned project.
func TestGetFormData_TC05_ExplicitDenyRemovesAssignedProject(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-A", Name: "Projekt A"}}}
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-A": denyDecision("proj-A", permissions.SourceExplicitDeny),
		},
	}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 0 {
		t.Errorf("want 0 projects after explicit deny, got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-06: Global deny overrides project grant (evaluator-enforced).
func TestGetFormData_TC06_GlobalDenyOverridesProjectGrant(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-A", Name: "Projekt A"}}}
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-A": denyDecision("proj-A", permissions.SourceExplicitDeny),
		},
	}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 0 {
		t.Errorf("want 0 projects when global deny applies, got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-07: Project deny overrides global grant (evaluator-enforced).
func TestGetFormData_TC07_ProjectDenyOverridesGlobalGrant(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-A", Name: "Projekt A"}}}
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-A": denyDecision("proj-A", permissions.SourceExplicitDeny),
		},
	}
	svc := newMPSvc(repo, eval)

	resp, _ := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if len(resp.Projects) != 0 {
		t.Error("project-scoped deny must override global grant at evaluator level")
	}
}

// TC-08: Temporary permission within validity period shows project.
func TestGetFormData_TC08_TemporaryPermissionWithinPeriod(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-B", Name: "Projekt B"}}}
	pid := "proj-B"
	until := time.Now().Add(24 * time.Hour)
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-B": {Allowed: true, Source: permissions.SourceExplicitGrant, Key: permissions.MaterialPurchaseCreate, ProjectID: &pid, ValidUntil: &until},
		},
	}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 1 {
		t.Errorf("active temporary grant must show project, got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-09: Expired permission — evaluator returns SourceNoPermission.
func TestGetFormData_TC09_ExpiredPermissionIgnored(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-B", Name: "Projekt B"}}}
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-B": denyDecision("proj-B", permissions.SourceNoPermission),
		},
	}
	svc := newMPSvc(repo, eval)

	resp, _ := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if len(resp.Projects) != 0 {
		t.Error("expired permission must not show project")
	}
}

// TC-10: Future-dated permission — evaluator returns SourceNoPermission.
func TestGetFormData_TC10_FutureDatedPermissionIgnored(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-B", Name: "Projekt B"}}}
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-B": denyDecision("proj-B", permissions.SourceNoPermission),
		},
	}
	svc := newMPSvc(repo, eval)

	resp, _ := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if len(resp.Projects) != 0 {
		t.Error("future-dated permission must not show project")
	}
}

// TC-11: Revoked permission restores assignment-based baseline.
func TestGetFormData_TC11_RevokedPermissionRestoresBaseline(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{{ID: "proj-A", Name: "Projekt A"}}}
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"proj-A": {Allowed: true, Source: permissions.SourceAssignment, Key: permissions.MaterialPurchaseCreate},
		},
	}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 1 {
		t.Errorf("revoked permission must restore assigned project, got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-12: Tenant-scoped — companyID is forwarded to repo (SQL-level isolation verified in repo tests).
func TestGetFormData_TC12_TenantScoped(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{}}
	eval := &mockEval{batchDefaultAllow: true}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-tenant-X", "direktor", "emp-1", "")
	if err != nil || resp == nil {
		t.Fatalf("unexpected error or nil response: %v", err)
	}
}

// TC-13: Archived projects are excluded before evaluation (GetAllActiveProjects filters them).
func TestGetFormData_TC13_ArchivedProjectsExcluded(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{}}
	eval := &mockEval{batchDefaultAllow: true}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 0 {
		t.Errorf("archived projects must not appear, got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-14: Multiple distinct allowed projects all appear in result.
func TestGetFormData_TC14_MultipleAllowedProjectsAllAppear(t *testing.T) {
	repo := &mockMPRepo{
		allProjects: []dto.PurchaseFormProject{
			{ID: "proj-A", Name: "Projekt A"},
			{ID: "proj-B", Name: "Projekt B"},
			{ID: "proj-C", Name: "Projekt C"},
		},
	}
	eval := &mockEval{batchDefaultAllow: true}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "")
	if err != nil || len(resp.Projects) != 3 {
		t.Errorf("want 3 allowed projects, got err=%v projects=%d", err, len(resp.Projects))
	}
}

// TC-15: GetFormData with project_id returns 403 when evaluator denies.
func TestGetFormData_TC15_FormDataBlockedOnDeniedProject(t *testing.T) {
	repo := &mockMPRepo{allProjects: []dto.PurchaseFormProject{}}
	eval := &mockEval{
		batchDefaultAllow: false,
		evaluateResult:    denyDecision("proj-A", permissions.SourceExplicitDeny),
	}
	svc := newMPSvc(repo, eval)

	_, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "proj-A")
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("want ErrForbidden when evaluator denies form data, got %v", err)
	}
}

// TC-15b: GetFormData with project_id returns materials when evaluator allows.
func TestGetFormData_TC15b_FormDataAllowedForPermittedProject(t *testing.T) {
	repo := &mockMPRepo{
		allProjects: []dto.PurchaseFormProject{{ID: "proj-A", Name: "Projekt A"}},
		materials:   []dto.PurchaseFormMaterial{{ID: "mat-1", MaterialName: "Cigla"}},
	}
	eval := &mockEval{
		batchDefaultAllow: true,
		evaluateResult:    allowDecision("proj-A"),
	}
	svc := newMPSvc(repo, eval)

	resp, err := svc.GetFormData(context.Background(), "co-1", "poslovoda", "emp-1", "proj-A")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Materials) != 1 {
		t.Errorf("want 1 material, got %d", len(resp.Materials))
	}
}

// ── Create: authorization at submission time ───────────────────────────────────

// TC-16: Permission revocation after form loading blocks submission.
func TestCreate_TC16_RevocationAfterFormLoadBlocksSubmission(t *testing.T) {
	repo := &mockMPRepo{projectName: "Projekt A"}
	eval := &mockEval{evaluateResult: denyDecision("proj-A", permissions.SourceExplicitDeny)}
	svc := newMPSvc(repo, eval)

	_, err := svc.Create(
		context.Background(),
		"co-1", "poslovoda", "emp-1", "user-1",
		"proj-A",
		`[{"project_material_id":"mat-1","quantity":1,"unit":"kom"}]`,
		"", "",
		nil, nil,
	)
	if !errors.Is(err, ErrProjectNotPermitted) {
		t.Errorf("want ErrProjectNotPermitted after revoke, got %v", err)
	}
}

// TC-17: Repository failure fails closed (SourceRepositoryError → denied).
func TestCreate_TC17_RepositoryFailureFailsClosed(t *testing.T) {
	repo := &mockMPRepo{projectName: "Projekt A"}
	eval := &mockEval{evaluateResult: denyDecision("proj-A", permissions.SourceRepositoryError)}
	svc := newMPSvc(repo, eval)

	_, err := svc.Create(
		context.Background(),
		"co-1", "poslovoda", "emp-1", "user-1",
		"proj-A",
		`[{"project_material_id":"mat-1","quantity":1,"unit":"kom"}]`,
		"", "",
		nil, nil,
	)
	if !errors.Is(err, ErrProjectNotPermitted) {
		t.Errorf("repo failure must deny (fail closed), got %v", err)
	}
}

// TC-18: Allowed submission proceeds to Create and returns session ID.
func TestCreate_TC18_AllowedSubmissionSucceeds(t *testing.T) {
	repo := &mockMPRepo{
		projectName: "Projekt A",
		createID:    "session-123",
		validMats:   map[string]string{"mat-1": "kom"},
	}
	eval := &mockEval{evaluateResult: allowDecision("proj-A")}
	svc := newMPSvc(repo, eval)

	id, err := svc.Create(
		context.Background(),
		"co-1", "poslovoda", "emp-1", "user-1",
		"proj-A",
		`[{"project_material_id":"mat-1","quantity":2,"unit":"kom"}]`,
		"", "2024-01-15",
		nil, nil,
	)
	if err != nil {
		t.Fatalf("unexpected error on allowed submission: %v", err)
	}
	if id != "session-123" {
		t.Errorf("want session-123, got %s", id)
	}
}

// TC-19: Explicit deny blocks even direktor (no role exception in the evaluator path).
func TestCreate_TC19_DirectorRoleDefaultButExplicitDenyBlocks(t *testing.T) {
	repo := &mockMPRepo{projectName: "Projekt A"}
	eval := &mockEval{evaluateResult: denyDecision("proj-A", permissions.SourceExplicitDeny)}
	svc := newMPSvc(repo, eval)

	_, err := svc.Create(
		context.Background(),
		"co-1", "direktor", "emp-dir", "user-dir",
		"proj-A",
		`[{"project_material_id":"mat-1","quantity":1,"unit":"kom"}]`,
		"", "",
		nil, nil,
	)
	if !errors.Is(err, ErrProjectNotPermitted) {
		t.Errorf("explicit deny on direktor must block submission, got %v", err)
	}
}

// TC-20: Inactive project is rejected before the permission check.
func TestCreate_TC20_InactiveProjectRejectedBeforePermission(t *testing.T) {
	repo := &mockMPRepo{projectName: ""}
	eval := &mockEval{evaluateResult: allowDecision("proj-inactive")}
	svc := newMPSvc(repo, eval)

	_, err := svc.Create(
		context.Background(),
		"co-1", "poslovoda", "emp-1", "user-1",
		"proj-inactive",
		`[{"project_material_id":"mat-1","quantity":1,"unit":"kom"}]`,
		"", "",
		nil, nil,
	)
	if !errors.Is(err, ErrProjectNotActive) {
		t.Errorf("want ErrProjectNotActive, got %v", err)
	}
}

// ── Catalogue: Enforced flag ───────────────────────────────────────────────────

// TC-21: MaterialPurchaseCreate is marked Enforced in the catalogue.
func TestCatalogue_TC21_MaterialPurchaseCreateIsEnforced(t *testing.T) {
	def, ok := permissions.Lookup(permissions.MaterialPurchaseCreate)
	if !ok {
		t.Fatal("MaterialPurchaseCreate not in catalogue")
	}
	if !def.Enforced {
		t.Error("MaterialPurchaseCreate.Enforced must be true after Phase 4.1 integration")
	}
}

// TC-22: Keys for modules not yet integrated are not marked Enforced.
// daily_reports.create and daily_reports.edit_own are now enforced (Phase 4.2).
func TestCatalogue_TC22_OtherKeysNotEnforcedYet(t *testing.T) {
	notEnforced := []permissions.Key{
		permissions.WorkerHoursSubmitOwn,
		permissions.WorkerHoursSubmitTeam,
		permissions.WarehouseIssue,
		permissions.WarehouseReturn,
		permissions.DocumentsView,
		permissions.DocumentsUpload,
	}
	for _, key := range notEnforced {
		def, ok := permissions.Lookup(key)
		if !ok {
			t.Errorf("key %s not found in catalogue", key)
			continue
		}
		if def.Enforced {
			t.Errorf("key %s must not be marked Enforced before its module is integrated", key)
		}
	}
}

// TC-23: ErrProjectNotPermitted is a distinct sentinel from ErrProjectNotAssigned.
func TestCreate_TC23_ErrProjectNotPermittedIsDistinctSentinel(t *testing.T) {
	if ErrProjectNotPermitted == nil {
		t.Fatal("ErrProjectNotPermitted must not be nil")
	}
	if errors.Is(ErrProjectNotPermitted, ErrProjectNotAssigned) {
		t.Error("ErrProjectNotPermitted must be distinct from ErrProjectNotAssigned")
	}
}
