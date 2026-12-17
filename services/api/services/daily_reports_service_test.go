package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
)

// ── Mock daily-report repository ──────────────────────────────────────────────

type mockDrRepo struct {
	listFn                         func(context.Context, string, dto.DailyReportFilter) ([]dto.DailyReportListItem, error)
	getByIDFn                      func(context.Context, string, string) (*dto.DailyReportDetail, error)
	getByIDForEditFn               func(context.Context, string, string) (string, string, string, error)
	getActivitiesForApprovalFn     func(context.Context, string, string) ([]repositories.ActivityForApproval, error)
	createFn                       func(context.Context, pgx.Tx, string, string, string, string, dto.CreateDailyReportRequest) (string, error)
	updateFn                       func(context.Context, pgx.Tx, string, string, dto.CreateDailyReportRequest) error
	setStatusFn                    func(context.Context, pgx.Tx, string, string, string, *string) error
	getProjectStatusFn             func(context.Context, string, string) (string, error)
	getWorkerInfoFn                func(context.Context, string, string) (string, *string, error)
	isMaterialInProjectFn          func(context.Context, string, string, string) (bool, error)
	getMaterialAvailableQuantityFn func(context.Context, string, string, string) (float64, string, error)
	getActiveProjectsFn            func(context.Context, string) ([]dto.FormDataProject, error)
	getWorkersForPoslovodaFn       func(context.Context, string, string) ([]dto.FormDataWorker, error)
	getAllActiveWorkersFn          func(context.Context, string) ([]dto.FormDataWorker, error)
	getMaterialsForProjectFn       func(context.Context, string, string) ([]dto.FormDataMaterial, error)
}

func (m *mockDrRepo) List(ctx context.Context, companyID string, f dto.DailyReportFilter) ([]dto.DailyReportListItem, error) {
	if m.listFn != nil {
		return m.listFn(ctx, companyID, f)
	}
	return nil, nil
}

func (m *mockDrRepo) GetByID(ctx context.Context, id, companyID string) (*dto.DailyReportDetail, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id, companyID)
	}
	return nil, repositories.ErrDailyReportNotFound
}

func (m *mockDrRepo) GetByIDForEdit(ctx context.Context, id, companyID string) (string, string, string, error) {
	if m.getByIDForEditFn != nil {
		return m.getByIDForEditFn(ctx, id, companyID)
	}
	return "submitted", "emp-poslovoda", "project-1", nil
}

func (m *mockDrRepo) GetActivitiesForApproval(ctx context.Context, reportID, companyID string) ([]repositories.ActivityForApproval, error) {
	if m.getActivitiesForApprovalFn != nil {
		return m.getActivitiesForApprovalFn(ctx, reportID, companyID)
	}
	return nil, nil
}

func (m *mockDrRepo) Create(ctx context.Context, tx pgx.Tx, companyID, projectID, poslovodaEmpID, userID string, req dto.CreateDailyReportRequest) (string, error) {
	if m.createFn != nil {
		return m.createFn(ctx, tx, companyID, projectID, poslovodaEmpID, userID, req)
	}
	return "report-id", nil
}

func (m *mockDrRepo) Update(ctx context.Context, tx pgx.Tx, id, companyID string, req dto.CreateDailyReportRequest) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, tx, id, companyID, req)
	}
	return nil
}

func (m *mockDrRepo) SetStatus(ctx context.Context, tx pgx.Tx, id, companyID, status string, notes *string) error {
	if m.setStatusFn != nil {
		return m.setStatusFn(ctx, tx, id, companyID, status, notes)
	}
	return nil
}

func (m *mockDrRepo) GetProjectStatus(ctx context.Context, projectID, companyID string) (string, error) {
	if m.getProjectStatusFn != nil {
		return m.getProjectStatusFn(ctx, projectID, companyID)
	}
	return "active", nil
}

func (m *mockDrRepo) GetWorkerInfo(ctx context.Context, workerID, companyID string) (string, *string, error) {
	if m.getWorkerInfoFn != nil {
		return m.getWorkerInfoFn(ctx, workerID, companyID)
	}
	return "", nil, nil
}

func (m *mockDrRepo) IsMaterialInProject(ctx context.Context, materialID, projectID, companyID string) (bool, error) {
	if m.isMaterialInProjectFn != nil {
		return m.isMaterialInProjectFn(ctx, materialID, projectID, companyID)
	}
	return true, nil
}

func (m *mockDrRepo) GetMaterialAvailableQuantity(ctx context.Context, materialID, projectID, companyID string) (float64, string, error) {
	if m.getMaterialAvailableQuantityFn != nil {
		return m.getMaterialAvailableQuantityFn(ctx, materialID, projectID, companyID)
	}
	return 999, "stock", nil
}

func (m *mockDrRepo) GetActiveProjects(ctx context.Context, companyID string) ([]dto.FormDataProject, error) {
	if m.getActiveProjectsFn != nil {
		return m.getActiveProjectsFn(ctx, companyID)
	}
	return []dto.FormDataProject{}, nil
}

func (m *mockDrRepo) GetWorkersForPoslovoda(ctx context.Context, poslovodaEmpID, companyID string) ([]dto.FormDataWorker, error) {
	if m.getWorkersForPoslovodaFn != nil {
		return m.getWorkersForPoslovodaFn(ctx, poslovodaEmpID, companyID)
	}
	return []dto.FormDataWorker{}, nil
}

func (m *mockDrRepo) GetAllActiveWorkers(ctx context.Context, companyID string) ([]dto.FormDataWorker, error) {
	if m.getAllActiveWorkersFn != nil {
		return m.getAllActiveWorkersFn(ctx, companyID)
	}
	return []dto.FormDataWorker{}, nil
}

func (m *mockDrRepo) GetMaterialsForProject(ctx context.Context, projectID, companyID string) ([]dto.FormDataMaterial, error) {
	if m.getMaterialsForProjectFn != nil {
		return m.getMaterialsForProjectFn(ctx, projectID, companyID)
	}
	return []dto.FormDataMaterial{}, nil
}

// ── Mock audit repository ─────────────────────────────────────────────────────

type mockAuditLog struct{}

func (m *mockAuditLog) Log(_ context.Context, _ repositories.AuditParams) {}

// ── Mock materialEffectsRepoIface ─────────────────────────────────────────────

type mockMaterialEffectsRepo struct {
	alreadyAppliedFn   func(context.Context, pgx.Tx, string) (bool, error)
	validateAndApplyFn func(context.Context, pgx.Tx, string, string, string, string, string, []repositories.ActivityForApproval) error
	applyCallArgs      struct {
		companyID     string
		reportID      string
		projectID     string
		poslovodaID   string
		appliedByID   string
		activityCount int
	}
}

func (m *mockMaterialEffectsRepo) EffectsAlreadyApplied(ctx context.Context, tx pgx.Tx, reportID string) (bool, error) {
	if m.alreadyAppliedFn != nil {
		return m.alreadyAppliedFn(ctx, tx, reportID)
	}
	return false, nil
}

func (m *mockMaterialEffectsRepo) ValidateAndApply(
	ctx context.Context, tx pgx.Tx,
	companyID, reportID, projectID, poslovodaEmpID, appliedByUserID string,
	acts []repositories.ActivityForApproval,
) error {
	m.applyCallArgs.companyID = companyID
	m.applyCallArgs.reportID = reportID
	m.applyCallArgs.projectID = projectID
	m.applyCallArgs.poslovodaID = poslovodaEmpID
	m.applyCallArgs.appliedByID = appliedByUserID
	m.applyCallArgs.activityCount = len(acts)
	if m.validateAndApplyFn != nil {
		return m.validateAndApplyFn(ctx, tx, companyID, reportID, projectID, poslovodaEmpID, appliedByUserID, acts)
	}
	return nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// defaultAllowEval returns a mockEval that permits everything — used to keep
// existing tests unaffected by the newly-added permission checks in Create/Update.
func defaultAllowEval() *mockEval {
	return &mockEval{
		batchDefaultAllow: true,
		evaluateResult: permissions.PermissionDecision{
			Allowed: true,
			Source:  permissions.SourceRoleDefault,
		},
	}
}

func newDrSvc(repo *mockDrRepo) *DailyReportService {
	return &DailyReportService{
		db:        &schedTxBeginner{tx: &schedMockTx{}},
		drRepo:    repo,
		auditRepo: &mockAuditLog{},
		permEval:  defaultAllowEval(),
	}
}

func newDrSvcWithEval(repo *mockDrRepo, eval *mockEval) *DailyReportService {
	return &DailyReportService{
		db:        &schedTxBeginner{tx: &schedMockTx{}},
		drRepo:    repo,
		auditRepo: &mockAuditLog{},
		permEval:  eval,
	}
}

func newDrSvcWithEffects(repo *mockDrRepo, fx *mockMaterialEffectsRepo) *DailyReportService {
	return &DailyReportService{
		db:                  &schedTxBeginner{tx: &schedMockTx{}},
		drRepo:              repo,
		auditRepo:           &mockAuditLog{},
		materialEffectsRepo: fx,
		permEval:            defaultAllowEval(),
	}
}

func drTodayStr() string {
	loc, err := time.LoadLocation("Europe/Zagreb")
	if err != nil {
		loc = time.UTC
	}
	return time.Now().In(loc).Format("2006-01-02")
}

// vtkActivity returns a valid VTK activity that passes validateReport without
// hitting the project-material lookup.
func vtkActivity() dto.ActivityInput {
	name := "Beton B25"
	return dto.ActivityInput{
		Quantity:           2.5,
		Unit:               "m2",
		ActivityType:       "other",
		IsVTK:              true,
		CustomMaterialName: &name,
	}
}

// ── Tests: GetFormData ────────────────────────────────────────────────────────

// TestDailyReport_GetFormData_PoslovodaSeesAllActiveProjects verifies that the
// form-data endpoint returns all active company projects for poslovoda, not only
// the subset of projects they are permanently assigned to.
func TestDailyReport_GetFormData_PoslovodaSeesAllActiveProjects(t *testing.T) {
	allProjects := []dto.FormDataProject{
		{ID: "p-1", Name: "Projekt Alpha"},
		{ID: "p-2", Name: "Projekt Beta"},
		{ID: "p-3", Name: "Projekt Gamma"},
	}
	var activeProjectsCalledWithCompany string
	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, companyID string) ([]dto.FormDataProject, error) {
			activeProjectsCalledWithCompany = companyID
			return allProjects, nil
		},
	}
	fd, err := newDrSvc(repo).GetFormData(context.Background(), "co-1", "emp-poslovoda", "poslovoda", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fd.Projects) != 3 {
		t.Errorf("poslovoda should see all 3 active company projects, got %d", len(fd.Projects))
	}
	if activeProjectsCalledWithCompany != "co-1" {
		t.Errorf("GetActiveProjects should be called with companyID='co-1', got %q", activeProjectsCalledWithCompany)
	}
}

// ── Tests: Create ─────────────────────────────────────────────────────────────

// TestDailyReport_Create_PoslovodaCanSubmitForUnassignedProject is the core
// regression test: a poslovoda must be able to create a report for a project
// they have no permanent project_assignment on.
func TestDailyReport_Create_PoslovodaCanSubmitForUnassignedProject(t *testing.T) {
	created := false
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, projectID, _ string) (string, error) {
			// "project-other" simulates a project not in poslovoda's assignment list
			if projectID == "project-other" {
				return "active", nil
			}
			return "", nil
		},
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			created = true
			return "report-new", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-other",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	id, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("poslovoda should be able to submit for an unassigned project, got: %v", err)
	}
	if id == "" {
		t.Error("expected a non-empty report ID")
	}
	if !created {
		t.Error("expected drRepo.Create to be called")
	}
}

// TestDailyReport_Create_PoslovodaCanSubmitForAssignedProject verifies no
// regression: a project the poslovoda is assigned to still works.
func TestDailyReport_Create_PoslovodaCanSubmitForAssignedProject(t *testing.T) {
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-assigned",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("poslovoda should still be able to submit for an assigned project, got: %v", err)
	}
}

// TestDailyReport_Create_CrossCompanyProjectRejected verifies that a project
// from another company (returns empty status, i.e. not found) is rejected.
func TestDailyReport_Create_CrossCompanyProjectRejected(t *testing.T) {
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) {
			return "", nil // empty = project not found in this company
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-other-company",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err == nil {
		t.Fatal("expected error for cross-company project, got nil")
	}
	if !strings.Contains(err.Error(), "projekt nije pronađen") {
		t.Errorf("expected 'projekt nije pronađen' error, got: %v", err)
	}
}

// TestDailyReport_Create_InactiveProjectRejected verifies that creating a
// report for an archived or otherwise inactive project is rejected.
func TestDailyReport_Create_InactiveProjectRejected(t *testing.T) {
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) {
			return "archived", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-archived",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err == nil {
		t.Fatal("expected error for inactive project, got nil")
	}
	if !strings.Contains(err.Error(), "aktivne projekte") {
		t.Errorf("expected 'aktivne projekte' error, got: %v", err)
	}
}

// TestDailyReport_RoleRestrictionsUnchanged documents that route-level role
// guards remain in place and are not the subject of this service layer.
// POST/PUT daily-reports → requireRoles("direktor", "inzenjer", "poslovoda")
// Approve/Reject          → requireRoles("direktor", "inzenjer")
// Enforcement is in routes/daily_reports.go via middleware; no service test needed.
func TestDailyReport_RoleRestrictionsUnchanged(_ *testing.T) {}

// TestDailyReport_Create_DoesNotCreateProjectAssignment verifies that creating
// a daily report does not write to the project_assignments table.
// drRepoIface has no project-assignment mutation methods, so the interface
// itself makes this invariant impossible to violate from the service layer.
func TestDailyReport_Create_DoesNotCreateProjectAssignment(t *testing.T) {
	createCallCount := 0
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			createCallCount++
			return "report-no-assign", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	if _, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createCallCount != 1 {
		t.Errorf("expected drRepo.Create called exactly once, got %d", createCallCount)
	}
	// drRepoIface exposes no CreateProjectAssignment or similar method, so no
	// assignment row can be written by this service during report creation.
}

// ── Tests: Approve ────────────────────────────────────────────────────────────

// TestDailyReport_Approve_PassesPoslovodaIDToEffects verifies that the poslovodaID
// from GetByIDForEdit is forwarded to ValidateAndApply, so responsibility rows
// are updated for the correct employee during montaža/demontaža approval.
func TestDailyReport_Approve_PassesPoslovodaIDToEffects(t *testing.T) {
	fx := &mockMaterialEffectsRepo{}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda-123", "project-456", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
	}
	svc := newDrSvcWithEffects(repo, fx)
	if err := svc.Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fx.applyCallArgs.poslovodaID != "emp-poslovoda-123" {
		t.Errorf("expected poslovodaID='emp-poslovoda-123' forwarded to ValidateAndApply, got %q", fx.applyCallArgs.poslovodaID)
	}
	if fx.applyCallArgs.projectID != "project-456" {
		t.Errorf("expected projectID='project-456', got %q", fx.applyCallArgs.projectID)
	}
}

// TestDailyReport_Approve_RejectsNonSubmittedStatus verifies that an already-approved
// report cannot be approved again. "rejected" is no longer invalid — it is handled
// by the new tests below.
func TestDailyReport_Approve_RejectsNonSubmittedStatus(t *testing.T) {
	for _, status := range []string{"approved"} {
		status := status
		repo := &mockDrRepo{
			getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
				return status, "emp-poslovoda", "project-1", nil
			},
		}
		err := newDrSvcWithEffects(repo, &mockMaterialEffectsRepo{}).
			Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor")
		if err == nil {
			t.Errorf("status=%s: expected error, got nil", status)
		}
		if !errors.Is(err, ErrDailyReportInvalidStatus) {
			t.Errorf("status=%s: expected ErrDailyReportInvalidStatus, got %v", status, err)
		}
	}
}

// ── Tests: rejected → approved transition ────────────────────────────────────

// TestDailyReport_Approve_RejectedReport_Succeeds verifies that Approve no longer
// returns ErrDailyReportInvalidStatus for a report in "rejected" status.
func TestDailyReport_Approve_RejectedReport_Succeeds(t *testing.T) {
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
	}
	err := newDrSvcWithEffects(repo, &mockMaterialEffectsRepo{}).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor")
	if err != nil {
		t.Fatalf("expected Approve to succeed for rejected report, got: %v", err)
	}
}

// TestDailyReport_Approve_RejectedReport_SetsStatusApproved verifies that a
// rejected report's status is updated to "approved" upon successful approval.
func TestDailyReport_Approve_RejectedReport_SetsStatusApproved(t *testing.T) {
	var setStatus string
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
		setStatusFn: func(_ context.Context, _ pgx.Tx, _, _, status string, _ *string) error {
			setStatus = status
			return nil
		},
	}
	if err := newDrSvcWithEffects(repo, &mockMaterialEffectsRepo{}).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if setStatus != "approved" {
		t.Errorf("expected SetStatus called with 'approved', got %q", setStatus)
	}
}

// TestDailyReport_Approve_RejectedReport_PreservesNotes verifies that SetStatus
// is called with nil notes when approving a rejected report, so the rejection
// reason stored in the notes column is not overwritten.
func TestDailyReport_Approve_RejectedReport_PreservesNotes(t *testing.T) {
	var gotNotes *string
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
		setStatusFn: func(_ context.Context, _ pgx.Tx, _, _, _ string, notes *string) error {
			gotNotes = notes
			return nil
		},
	}
	if err := newDrSvcWithEffects(repo, &mockMaterialEffectsRepo{}).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotNotes != nil {
		t.Errorf("expected SetStatus called with nil notes (preserves rejection reason), got %v", *gotNotes)
	}
}

// TestDailyReport_Approve_RejectedReport_AppliesEffects verifies that material
// effects are applied when approving a previously rejected report, since rejection
// never writes to report_material_effects (EffectsAlreadyApplied returns false).
func TestDailyReport_Approve_RejectedReport_AppliesEffects(t *testing.T) {
	applyCalled := false
	fx := &mockMaterialEffectsRepo{
		alreadyAppliedFn: func(_ context.Context, _ pgx.Tx, _ string) (bool, error) {
			return false, nil // rejection never applied effects
		},
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			applyCalled = true
			return nil
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !applyCalled {
		t.Error("expected ValidateAndApply to be called when effects have not been applied")
	}
}

// TestDailyReport_Approve_RejectedReport_IdempotencyGuard verifies that if effects
// somehow already exist for a rejected report, ValidateAndApply is not called again.
func TestDailyReport_Approve_RejectedReport_IdempotencyGuard(t *testing.T) {
	applyCalled := false
	fx := &mockMaterialEffectsRepo{
		alreadyAppliedFn: func(_ context.Context, _ pgx.Tx, _ string) (bool, error) {
			return true, nil
		},
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			applyCalled = true
			return nil
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if applyCalled {
		t.Error("ValidateAndApply must not be called when effects are already applied")
	}
}

// TestDailyReport_Approve_RejectedReport_InsufficientStockFails verifies that a
// stock error from ValidateAndApply propagates when approving a rejected report.
func TestDailyReport_Approve_RejectedReport_InsufficientStockFails(t *testing.T) {
	stockErr := ErrInsufficientMaterialStock
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			return stockErr
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
	}
	err := newDrSvcWithEffects(repo, fx).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor")
	if !errors.Is(err, stockErr) {
		t.Errorf("expected ErrInsufficientMaterialStock to propagate, got %v", err)
	}
}

// TestDailyReport_Approve_RejectedReport_StockFailureDoesNotSetStatus verifies
// that SetStatus is not called when effects fail for a rejected-report approval.
func TestDailyReport_Approve_RejectedReport_StockFailureDoesNotSetStatus(t *testing.T) {
	setStatusCalled := false
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			return errors.New("stock error")
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
		setStatusFn: func(_ context.Context, _ pgx.Tx, _, _, _ string, _ *string) error {
			setStatusCalled = true
			return nil
		},
	}
	_ = newDrSvcWithEffects(repo, fx).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor")
	if setStatusCalled {
		t.Error("SetStatus must not be called when ValidateAndApply fails for a rejected report")
	}
}

// TestDailyReport_Approve_RejectedReport_ForwardsPoslovodaIDToEffects verifies
// that the stored poslovodaID is forwarded to ValidateAndApply when approving a
// rejected report, so responsibility tracking records the correct poslovoda.
func TestDailyReport_Approve_RejectedReport_ForwardsPoslovodaIDToEffects(t *testing.T) {
	fx := &mockMaterialEffectsRepo{}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda-original", "project-abc", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fx.applyCallArgs.poslovodaID != "emp-poslovoda-original" {
		t.Errorf("expected poslovodaID='emp-poslovoda-original' forwarded to effects, got %q", fx.applyCallArgs.poslovodaID)
	}
	if fx.applyCallArgs.projectID != "project-abc" {
		t.Errorf("expected projectID='project-abc' forwarded to effects, got %q", fx.applyCallArgs.projectID)
	}
}

// TestDailyReport_Approve_ApprovedReport_StillBlocked verifies that the regression
// fix for "rejected" status did not unintentionally allow re-approving an already-
// approved report.
func TestDailyReport_Approve_ApprovedReport_StillBlocked(t *testing.T) {
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "approved", "emp-poslovoda", "project-1", nil
		},
	}
	err := newDrSvcWithEffects(repo, &mockMaterialEffectsRepo{}).
		Approve(context.Background(), "report-1", "co-1", "user-1", "emp-direktor")
	if err == nil {
		t.Fatal("expected error when approving an already-approved report, got nil")
	}
	if !errors.Is(err, ErrDailyReportInvalidStatus) {
		t.Errorf("expected ErrDailyReportInvalidStatus, got %v", err)
	}
}

// TestDailyReport_Approve_RejectedReport_InzenjerSucceeds verifies that the
// inzenjer role can also approve a rejected report (role enforcement is at the
// route middleware level; the service layer does not block by caller identity).
func TestDailyReport_Approve_RejectedReport_InzenjerSucceeds(t *testing.T) {
	var statusSet string
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "rejected", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
		setStatusFn: func(_ context.Context, _ pgx.Tx, _, _, status string, _ *string) error {
			statusSet = status
			return nil
		},
	}
	if err := newDrSvcWithEffects(repo, &mockMaterialEffectsRepo{}).
		Approve(context.Background(), "report-1", "co-1", "user-inzenjer", "emp-inzenjer"); err != nil {
		t.Fatalf("inzenjer approving rejected report should succeed, got: %v", err)
	}
	if statusSet != "approved" {
		t.Errorf("expected status='approved', got %q", statusSet)
	}
}

// TestDailyReport_Approve_IdempotentWhenEffectsAlreadyApplied verifies that if
// effects were already recorded (e.g. a crash after apply but before status update),
// ValidateAndApply is NOT called again.
func TestDailyReport_Approve_IdempotentWhenEffectsAlreadyApplied(t *testing.T) {
	secondApplyCalled := false
	fx := &mockMaterialEffectsRepo{
		alreadyAppliedFn: func(_ context.Context, _ pgx.Tx, _ string) (bool, error) { return true, nil },
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			secondApplyCalled = true
			return nil
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if secondApplyCalled {
		t.Error("ValidateAndApply should not be called when effects are already applied")
	}
}

// TestDailyReport_Approve_PropagatesEffectsError verifies that a validation error
// from ValidateAndApply (e.g. insufficient stock) bubbles up from Approve.
func TestDailyReport_Approve_PropagatesEffectsError(t *testing.T) {
	insufficientErr := errors.New("nedovoljno dostupnih zaliha za materijal")
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			return insufficientErr
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			mat := "mat-1"
			return []repositories.ActivityForApproval{
				{ID: "act-1", ProjectMaterialID: &mat, Quantity: 999, Unit: "kom", ActivityType: "montaza"},
			}, nil
		},
	}
	err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d")
	if !errors.Is(err, insufficientErr) {
		t.Errorf("expected insufficient-stock error to propagate, got %v", err)
	}
}

// TestDailyReport_Approve_StatusNotChangedOnEffectsFailure verifies that SetStatus
// is not called when ValidateAndApply fails (transaction will be rolled back).
func TestDailyReport_Approve_StatusNotChangedOnEffectsFailure(t *testing.T) {
	setStatusCalled := false
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			return errors.New("stock error")
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{}, nil
		},
		setStatusFn: func(_ context.Context, _ pgx.Tx, _, _, _ string, _ *string) error {
			setStatusCalled = true
			return nil
		},
	}
	_ = newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d")
	if setStatusCalled {
		t.Error("SetStatus must not be called when ValidateAndApply fails")
	}
}

// ── Tests: VTR approval ───────────────────────────────────────────────────────

// TestDailyReport_Approve_VTRMontazaZeroStockErrorPropagates verifies that when
// a VTR montaža activity fails because the material has zero stock, the specific
// Croatian error message propagates from the effects repo through the service
// without wrapping or modification.
//
// Scenario 15: VTR montaža on missing zero-stock material returns clear message.
func TestDailyReport_Approve_VTRMontazaZeroStockErrorPropagates(t *testing.T) {
	zeroStockErr := errors.New("Materijal nije dostupan na projektu za ovu VTR montažu.")
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			return zeroStockErr
		},
	}
	matName := "Beton B25"
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{ID: "act-1", IsVTK: true, CustomMaterialName: &matName, Quantity: 5, Unit: "m2", ActivityType: "montaza"},
			}, nil
		},
	}
	err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d")
	if !errors.Is(err, zeroStockErr) {
		t.Errorf("expected zero-stock error to propagate unchanged, got %v", err)
	}
}

// TestDailyReport_Approve_VTRMontazaBlocksStatusChange verifies that a VTR
// montaža stock failure prevents SetStatus from being called (i.e. the report
// remains in "submitted" state and the transaction is rolled back).
//
// Scenario 15 (status guard): stock error from VTR montaža rolls back approval.
func TestDailyReport_Approve_VTRMontazaBlocksStatusChange(t *testing.T) {
	setStatusCalled := false
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, _ []repositories.ActivityForApproval) error {
			return errors.New("Materijal nije dostupan na projektu za ovu VTR montažu.")
		},
	}
	matName := "Beton B25"
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{ID: "act-1", IsVTK: true, CustomMaterialName: &matName, Quantity: 5, Unit: "m2", ActivityType: "montaza"},
			}, nil
		},
		setStatusFn: func(_ context.Context, _ pgx.Tx, _, _, _ string, _ *string) error {
			setStatusCalled = true
			return nil
		},
	}
	_ = newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d")
	if setStatusCalled {
		t.Error("SetStatus must not be called when VTR montaža fails stock validation")
	}
}

// TestDailyReport_Approve_VTRActivitiesForwardedToEffects verifies that VTR
// activities (IsVTK=true) are included in the full activity slice forwarded to
// ValidateAndApply — the service must not filter them out.
//
// Scenarios 4, 6, 7: VTR activities reach the effects layer for processing.
func TestDailyReport_Approve_VTRActivitiesForwardedToEffects(t *testing.T) {
	var gotActCount int
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, acts []repositories.ActivityForApproval) error {
			gotActCount = len(acts)
			return nil
		},
	}
	matName := "Beton B25"
	matID := "mat-1"
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{ID: "act-vtr", IsVTK: true, CustomMaterialName: &matName, Quantity: 2, Unit: "m2", ActivityType: "demontaza"},
				{ID: "act-normal", IsVTK: false, ProjectMaterialID: &matID, Quantity: 1, Unit: "kom", ActivityType: "montaza"},
			}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotActCount != 2 {
		t.Errorf("expected both VTR and normal activities forwarded to effects, got %d", gotActCount)
	}
}

// TestDailyReport_Approve_VTRDemontazaSucceeds verifies that a VTR demontaža
// approval succeeds when the effects repo reports no error — simulating the
// case where the material already exists or was just created in the same tx.
//
// Scenario 17: already-existing VTR material approves without error.
func TestDailyReport_Approve_VTRDemontazaSucceeds(t *testing.T) {
	statusSet := ""
	fx := &mockMaterialEffectsRepo{} // validateAndApplyFn nil → returns nil
	matName := "Beton B25"
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{ID: "act-vtr", IsVTK: true, CustomMaterialName: &matName, Quantity: 3, Unit: "kom", ActivityType: "demontaza"},
			}, nil
		},
		setStatusFn: func(_ context.Context, _ pgx.Tx, _, _, status string, _ *string) error {
			statusSet = status
			return nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d"); err != nil {
		t.Fatalf("VTR demontaža approval should succeed when effects return no error: %v", err)
	}
	if statusSet != "approved" {
		t.Errorf("expected status set to 'approved', got %q", statusSet)
	}
}

// TestDailyReport_Approve_VTRAndNonVTRMixed_PoslovodaIDForwarded verifies that
// a report mixing VTR and non-VTR activities still forwards the correct
// poslovodaEmpID and projectID to ValidateAndApply.
//
// Scenarios 7, 8: poslovoda identity correctly propagated for responsibility tracking.
func TestDailyReport_Approve_VTRAndNonVTRMixed_PoslovodaIDForwarded(t *testing.T) {
	fx := &mockMaterialEffectsRepo{}
	matName := "Beton B25"
	matID := "mat-existing"
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda-xyz", "project-abc", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{ID: "act-vtr", IsVTK: true, CustomMaterialName: &matName, Quantity: 2, Unit: "m3", ActivityType: "demontaza"},
				{ID: "act-std", IsVTK: false, ProjectMaterialID: &matID, Quantity: 1, Unit: "kom", ActivityType: "demontaza"},
			}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fx.applyCallArgs.poslovodaID != "emp-poslovoda-xyz" {
		t.Errorf("expected poslovodaID='emp-poslovoda-xyz' forwarded, got %q", fx.applyCallArgs.poslovodaID)
	}
	if fx.applyCallArgs.projectID != "project-abc" {
		t.Errorf("expected projectID='project-abc' forwarded, got %q", fx.applyCallArgs.projectID)
	}
}

// ── Tests: work-item (tracking_type=work) payload validation ─────────────────

// TestDailyReport_Create_ContradicatoryPayloadRejected verifies that a payload
// with is_vtk=true AND project_material_id set is rejected by validateReport.
// A client must never submit both fields; the backend enforces this defensively.
func TestDailyReport_Create_ContradicatoryPayloadRejected(t *testing.T) {
	matID := "mat-1"
	customName := "Štemanje"
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{
			{
				IsVTK:              true,
				ProjectMaterialID:  &matID,
				CustomMaterialName: &customName,
				Quantity:           25,
				Unit:               "m",
				ActivityType:       "montaza",
			},
		},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err == nil {
		t.Fatal("expected error for contradictory is_vtk+project_material_id payload, got nil")
	}
	if !strings.Contains(err.Error(), "project_material_id mora biti null") {
		t.Errorf("expected 'project_material_id mora biti null' error, got: %v", err)
	}
}

// TestDailyReport_Create_WorkItemWithProjectMaterialIDAccepted verifies that a
// work-type activity submitted with project_material_id and is_vtk=false passes
// validateReport — this is the correct shape for work-item activities.
func TestDailyReport_Create_WorkItemWithProjectMaterialIDAccepted(t *testing.T) {
	matID := "mat-stemanje"
	created := false
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		isMaterialInProjectFn: func(_ context.Context, materialID, _, _ string) (bool, error) {
			if materialID == matID {
				return true, nil
			}
			return false, nil
		},
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			created = true
			return "report-work-item", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{
			{
				IsVTK:             false,
				ProjectMaterialID: &matID,
				Quantity:          25,
				Unit:              "m",
				ActivityType:      "montaza",
			},
		},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("work-item activity with project_material_id should pass validation, got: %v", err)
	}
	if !created {
		t.Error("expected drRepo.Create to be called for a valid work-item activity")
	}
}

// TestDailyReport_Approve_WorkItemActivityForwardedWithCorrectTrackingType
// verifies that when GetActivitiesForApproval returns an activity with
// TrackingType="work" and IsVTK=false, ValidateAndApply receives that activity
// with TrackingType="work" — confirming the service does not touch TrackingType.
// The effects repo (not tested here) branches on TrackingType to bypass stock checks.
func TestDailyReport_Approve_WorkItemActivityForwardedWithCorrectTrackingType(t *testing.T) {
	matID := "mat-stemanje"
	var gotActs []repositories.ActivityForApproval
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, acts []repositories.ActivityForApproval) error {
			gotActs = acts
			return nil
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{
					ID:                "act-work",
					ProjectMaterialID: &matID,
					Quantity:          25,
					Unit:              "m",
					ActivityType:      "montaza",
					IsVTK:             false,
					TrackingType:      "work",
				},
			}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotActs) != 1 {
		t.Fatalf("expected 1 activity forwarded to ValidateAndApply, got %d", len(gotActs))
	}
	act := gotActs[0]
	if act.TrackingType != "work" {
		t.Errorf("expected TrackingType='work' forwarded, got %q", act.TrackingType)
	}
	if act.IsVTK {
		t.Error("expected IsVTK=false for a project-linked work item, got true")
	}
	if act.ProjectMaterialID == nil || *act.ProjectMaterialID != matID {
		t.Errorf("expected ProjectMaterialID=%q forwarded, got %v", matID, act.ProjectMaterialID)
	}
}

// TestDailyReport_Approve_WorkItemZeroStockApproves verifies (at the service layer)
// that a work-item approval is not blocked by the effects layer returning an error.
// The actual no-stock-check behavior lives in applyMontaza (effects repo), but the
// service must propagate a success transparently.
func TestDailyReport_Approve_WorkItemZeroStockApproves(t *testing.T) {
	matID := "mat-stemanje"
	statusSet := ""
	fx := &mockMaterialEffectsRepo{} // validateAndApplyFn nil → success
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{
					ID:                "act-work",
					ProjectMaterialID: &matID,
					Quantity:          25,
					Unit:              "m",
					ActivityType:      "montaza",
					IsVTK:             false,
					TrackingType:      "work",
				},
			}, nil
		},
		setStatusFn: func(_ context.Context, _ pgx.Tx, _, _, status string, _ *string) error {
			statusSet = status
			return nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d"); err != nil {
		t.Fatalf("work-item approval with zero stock should succeed, got: %v", err)
	}
	if statusSet != "approved" {
		t.Errorf("expected status='approved', got %q", statusSet)
	}
}

// TestDailyReport_Approve_VTKActivityNotReroutedAsWorkItem verifies that a genuine
// VTK activity (is_vtk=true, custom_material_name set) retains TrackingType="stock"
// and is NOT routed through work-item logic. The effects repo validates stock for VTK.
func TestDailyReport_Approve_VTKActivityNotReroutedAsWorkItem(t *testing.T) {
	matName := "Beton B25"
	var gotActs []repositories.ActivityForApproval
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, acts []repositories.ActivityForApproval) error {
			gotActs = acts
			return nil
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{
					ID:                 "act-vtk",
					CustomMaterialName: &matName,
					Quantity:           5,
					Unit:               "m3",
					ActivityType:       "montaza",
					IsVTK:              true,
					TrackingType:       "stock",
				},
			}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotActs) != 1 {
		t.Fatalf("expected 1 activity, got %d", len(gotActs))
	}
	if !gotActs[0].IsVTK {
		t.Error("VTK activity must remain IsVTK=true when forwarded to effects repo")
	}
	if gotActs[0].TrackingType != "stock" {
		t.Errorf("VTK activity must retain TrackingType='stock', got %q", gotActs[0].TrackingType)
	}
}

// TestDailyReport_Approve_NormalStockActivityUnchanged verifies that a normal
// stock activity (is_vtk=false, tracking_type=stock) is forwarded unchanged —
// existing stock subtraction behaviour must not be affected by work-item changes.
func TestDailyReport_Approve_NormalStockActivityUnchanged(t *testing.T) {
	matID := "mat-beton"
	var gotActs []repositories.ActivityForApproval
	fx := &mockMaterialEffectsRepo{
		validateAndApplyFn: func(_ context.Context, _ pgx.Tx, _, _, _, _, _ string, acts []repositories.ActivityForApproval) error {
			gotActs = acts
			return nil
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "project-1", nil
		},
		getActivitiesForApprovalFn: func(_ context.Context, _, _ string) ([]repositories.ActivityForApproval, error) {
			return []repositories.ActivityForApproval{
				{
					ID:                "act-stock",
					ProjectMaterialID: &matID,
					Quantity:          3,
					Unit:              "m3",
					ActivityType:      "montaza",
					IsVTK:             false,
					TrackingType:      "stock",
				},
			}, nil
		},
	}
	if err := newDrSvcWithEffects(repo, fx).Approve(context.Background(), "report-1", "co-1", "user-1", "emp-d"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotActs) != 1 {
		t.Fatalf("expected 1 activity, got %d", len(gotActs))
	}
	act := gotActs[0]
	if act.IsVTK {
		t.Error("normal stock activity must remain IsVTK=false")
	}
	if act.TrackingType != "stock" {
		t.Errorf("normal stock activity must retain TrackingType='stock', got %q", act.TrackingType)
	}
	if act.ProjectMaterialID == nil || *act.ProjectMaterialID != matID {
		t.Errorf("expected ProjectMaterialID=%q, got %v", matID, act.ProjectMaterialID)
	}
}

// ── Tests: submission-time stock validation ───────────────────────────────────

// TestDailyReport_Create_ZeroStockMontazaRejected verifies that submitting a
// montaza activity for a stock-type material with available_quantity=0 is rejected
// at submission time with ErrInsufficientMaterialStock.
func TestDailyReport_Create_ZeroStockMontazaRejected(t *testing.T) {
	matID := "mat-zero"
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		isMaterialInProjectFn: func(_ context.Context, materialID, _, _ string) (bool, error) {
			return materialID == matID, nil
		},
		getMaterialAvailableQuantityFn: func(_ context.Context, _, _, _ string) (float64, string, error) {
			return 0.0, "stock", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{
			{
				IsVTK:             false,
				ProjectMaterialID: &matID,
				Quantity:          1,
				Unit:              "kom",
				ActivityType:      "montaza",
			},
		},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err == nil {
		t.Fatal("expected error for zero-stock montaza, got nil")
	}
	if !errors.Is(err, ErrInsufficientMaterialStock) {
		t.Errorf("expected ErrInsufficientMaterialStock, got: %v", err)
	}
}

// TestDailyReport_Create_PartialStockMontazaRejected verifies that requesting
// more quantity than is available is rejected.
func TestDailyReport_Create_PartialStockMontazaRejected(t *testing.T) {
	matID := "mat-partial"
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		isMaterialInProjectFn: func(_ context.Context, materialID, _, _ string) (bool, error) {
			return materialID == matID, nil
		},
		getMaterialAvailableQuantityFn: func(_ context.Context, _, _, _ string) (float64, string, error) {
			return 2.0, "stock", nil // only 2 available
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{
			{
				IsVTK:             false,
				ProjectMaterialID: &matID,
				Quantity:          5, // requesting 5 but only 2 available
				Unit:              "kom",
				ActivityType:      "montaza",
			},
		},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err == nil {
		t.Fatal("expected error when requested quantity exceeds available stock, got nil")
	}
	if !errors.Is(err, ErrInsufficientMaterialStock) {
		t.Errorf("expected ErrInsufficientMaterialStock, got: %v", err)
	}
}

// TestDailyReport_Create_PositiveStockMontazaAccepted verifies that a montaza
// activity passes when available_quantity >= requested quantity.
func TestDailyReport_Create_PositiveStockMontazaAccepted(t *testing.T) {
	matID := "mat-ok"
	created := false
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		isMaterialInProjectFn: func(_ context.Context, materialID, _, _ string) (bool, error) {
			return materialID == matID, nil
		},
		getMaterialAvailableQuantityFn: func(_ context.Context, _, _, _ string) (float64, string, error) {
			return 10.0, "stock", nil
		},
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			created = true
			return "report-ok", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{
			{
				IsVTK:             false,
				ProjectMaterialID: &matID,
				Quantity:          5,
				Unit:              "kom",
				ActivityType:      "montaza",
			},
		},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("stock montaza with sufficient available_quantity should pass, got: %v", err)
	}
	if !created {
		t.Error("expected drRepo.Create to be called")
	}
}

// TestDailyReport_Create_WorkTypeMontazaIgnoresStock verifies that montaza on a
// work-tracking material (tracking_type="work") is not blocked by stock check —
// work items do not deduct from available_quantity.
func TestDailyReport_Create_WorkTypeMontazaIgnoresStock(t *testing.T) {
	matID := "mat-work"
	created := false
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		isMaterialInProjectFn: func(_ context.Context, materialID, _, _ string) (bool, error) {
			return materialID == matID, nil
		},
		getMaterialAvailableQuantityFn: func(_ context.Context, _, _, _ string) (float64, string, error) {
			return 0.0, "work", nil // zero available but tracking_type=work
		},
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			created = true
			return "report-work", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{
			{
				IsVTK:             false,
				ProjectMaterialID: &matID,
				Quantity:          25,
				Unit:              "m",
				ActivityType:      "montaza",
			},
		},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("work-type montaza should not be blocked by stock check, got: %v", err)
	}
	if !created {
		t.Error("expected drRepo.Create to be called for a valid work-type montaza")
	}
}

// TestDailyReport_Create_DemontazaSkipsStockCheck verifies that demontaza does not
// trigger GetMaterialAvailableQuantity — demontaza adds stock, not consumes it.
func TestDailyReport_Create_DemontazaSkipsStockCheck(t *testing.T) {
	matID := "mat-1"
	qtyCallCount := 0
	created := false
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		isMaterialInProjectFn: func(_ context.Context, materialID, _, _ string) (bool, error) {
			return materialID == matID, nil
		},
		getMaterialAvailableQuantityFn: func(_ context.Context, _, _, _ string) (float64, string, error) {
			qtyCallCount++
			return 0.0, "stock", nil
		},
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			created = true
			return "report-demontaza", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{
			{
				IsVTK:             false,
				ProjectMaterialID: &matID,
				Quantity:          5,
				Unit:              "kom",
				ActivityType:      "demontaza",
			},
		},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("demontaza should not be blocked by stock check, got: %v", err)
	}
	if qtyCallCount != 0 {
		t.Errorf("GetMaterialAvailableQuantity must not be called for demontaza, called %d times", qtyCallCount)
	}
	if !created {
		t.Error("expected drRepo.Create to be called for a valid demontaza")
	}
}

// TestDailyReport_Create_VTKMontazaSkipsStockCheck verifies that VTK activities
// (is_vtk=true) do not trigger the stock check — VTK goes through a separate path.
func TestDailyReport_Create_VTKMontazaSkipsStockCheck(t *testing.T) {
	qtyCallCount := 0
	created := false
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		getMaterialAvailableQuantityFn: func(_ context.Context, _, _, _ string) (float64, string, error) {
			qtyCallCount++
			return 0.0, "stock", nil
		},
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			created = true
			return "report-vtk", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("VTK montaza should not be blocked by stock check, got: %v", err)
	}
	if qtyCallCount != 0 {
		t.Errorf("GetMaterialAvailableQuantity must not be called for VTK activity, called %d times", qtyCallCount)
	}
	if !created {
		t.Error("expected drRepo.Create to be called for VTK activity")
	}
}

// TestDailyReport_Create_DemontazaZeroStockAllowed confirms that submitting a
// demontaza activity for a stock-type material with available_quantity = 0 is
// accepted — demontaza returns material to stock and never needs a stock guard.
func TestDailyReport_Create_DemontazaZeroStockAllowed(t *testing.T) {
	matID := "mat-zero"
	created := false
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		isMaterialInProjectFn: func(_ context.Context, materialID, _, _ string) (bool, error) {
			return materialID == matID, nil
		},
		getMaterialAvailableQuantityFn: func(_ context.Context, _, _, _ string) (float64, string, error) {
			// Would return zero stock if called; demontaza must not call this.
			return 0.0, "stock", nil
		},
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			created = true
			return "report-demontaza-zero", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "project-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{
			{
				IsVTK:             false,
				ProjectMaterialID: &matID,
				Quantity:          3,
				Unit:              "kom",
				ActivityType:      "demontaza",
			},
		},
	}
	_, err := newDrSvc(repo).Create(context.Background(), "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("demontaza of zero-stock material must be allowed at submission, got: %v", err)
	}
	if !created {
		t.Error("expected drRepo.Create to be called for demontaza of zero-stock material")
	}
}

// ── Tests: Phase 4.2 permission evaluator integration ────────────────────────

// TC-DR-PE-01: GetFormData — SourceNoPermission preserved as baseline allowed.
// A poslovoda without an override and without a project assignment gets
// SourceNoPermission from the evaluator; the service must still include the
// project because the existing daily reports baseline has no assignment gate.
func TestDailyReport_GetFormData_SourceNoPermissionPreservesBaseline(t *testing.T) {
	pid := "p-1"
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"p-1": {Allowed: false, Source: permissions.SourceNoPermission, ProjectID: &pid},
		},
	}
	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{{ID: "p-1", Name: "Alpha"}}, nil
		},
	}
	fd, err := newDrSvcWithEval(repo, eval).GetFormData(context.Background(), "co-1", "emp-poslovoda", "poslovoda", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fd.Projects) != 1 {
		t.Errorf("SourceNoPermission should preserve baseline: want 1 project, got %d", len(fd.Projects))
	}
}

// TC-DR-PE-02: GetFormData — SourceExplicitDeny excludes the project.
func TestDailyReport_GetFormData_ExplicitDenyExcludesProject(t *testing.T) {
	p1, p2 := "p-1", "p-2"
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"p-1": {Allowed: false, Source: permissions.SourceExplicitDeny, ProjectID: &p1},
			"p-2": {Allowed: true, Source: permissions.SourceRoleDefault, ProjectID: &p2},
		},
	}
	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{
				{ID: "p-1", Name: "Denied"},
				{ID: "p-2", Name: "Allowed"},
			}, nil
		},
	}
	fd, err := newDrSvcWithEval(repo, eval).GetFormData(context.Background(), "co-1", "emp-1", "poslovoda", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fd.Projects) != 1 {
		t.Errorf("want 1 project (p-2 only), got %d", len(fd.Projects))
	}
	if len(fd.Projects) == 1 && fd.Projects[0].ID != "p-2" {
		t.Errorf("expected only p-2 in result, got %s", fd.Projects[0].ID)
	}
}

// TC-DR-PE-03: GetFormData — SourceRoleDefault (direktor) includes project.
func TestDailyReport_GetFormData_RoleDefaultIncludesProject(t *testing.T) {
	pid := "p-1"
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"p-1": {Allowed: true, Source: permissions.SourceRoleDefault, ProjectID: &pid},
		},
	}
	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{{ID: "p-1", Name: "Alpha"}}, nil
		},
	}
	fd, err := newDrSvcWithEval(repo, eval).GetFormData(context.Background(), "co-1", "emp-d", "direktor", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fd.Projects) != 1 {
		t.Errorf("want 1 project, got %d", len(fd.Projects))
	}
}

// TC-DR-PE-04: GetFormData — projectID re-check: explicit deny → ErrForbidden.
func TestDailyReport_GetFormData_ScopeRecheck_ExplicitDeny_ReturnsForbidden(t *testing.T) {
	pid := "p-1"
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"p-1": {Allowed: false, Source: permissions.SourceExplicitDeny, ProjectID: &pid},
		},
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceExplicitDeny,
		},
	}
	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{}, nil
		},
	}
	_, err := newDrSvcWithEval(repo, eval).GetFormData(context.Background(), "co-1", "emp-1", "poslovoda", "p-1")
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("want ErrForbidden when evaluator explicitly denies the project scope, got %v", err)
	}
}

// TC-DR-PE-05: GetFormData — projectID re-check: SourceNoPermission → allowed.
func TestDailyReport_GetFormData_ScopeRecheck_SourceNoPermission_Allowed(t *testing.T) {
	eval := &mockEval{
		batchDefaultAllow: true,
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceNoPermission,
		},
	}
	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{{ID: "p-1", Name: "Alpha"}}, nil
		},
		getMaterialsForProjectFn: func(_ context.Context, _, _ string) ([]dto.FormDataMaterial, error) {
			return []dto.FormDataMaterial{}, nil
		},
	}
	_, err := newDrSvcWithEval(repo, eval).GetFormData(context.Background(), "co-1", "emp-poslovoda", "poslovoda", "p-1")
	if err != nil {
		t.Fatalf("SourceNoPermission on scope re-check should be allowed, got %v", err)
	}
}

// TC-DR-PE-06: Create — SourceNoPermission preserves existing baseline; repo.Create called.
func TestDailyReport_Create_SourceNoPermissionAllowed(t *testing.T) {
	created := false
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceNoPermission,
		},
	}
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			created = true
			return "report-baseline", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "p-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvcWithEval(repo, eval).Create(context.Background(), "co-1", "user-1", "emp-1", "poslovoda", req)
	if err != nil {
		t.Fatalf("SourceNoPermission should preserve create baseline, got %v", err)
	}
	if !created {
		t.Error("expected drRepo.Create to be called")
	}
}

// TC-DR-PE-07: Create — SourceRoleDefault (direktor) is allowed.
func TestDailyReport_Create_RoleDefaultAllowed(t *testing.T) {
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: true, Source: permissions.SourceRoleDefault,
		},
	}
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "p-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvcWithEval(repo, eval).Create(context.Background(), "co-1", "user-1", "emp-d", "direktor", req)
	if err != nil {
		t.Fatalf("SourceRoleDefault should allow creation, got %v", err)
	}
}

// TC-DR-PE-08: Create — SourceExplicitGrant is allowed.
func TestDailyReport_Create_ExplicitGrantAllowed(t *testing.T) {
	overrideID := "override-123"
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: true, Source: permissions.SourceExplicitGrant, MatchedOverrideID: &overrideID,
		},
	}
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "p-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvcWithEval(repo, eval).Create(context.Background(), "co-1", "user-1", "emp-1", "poslovoda", req)
	if err != nil {
		t.Fatalf("SourceExplicitGrant should allow creation, got %v", err)
	}
}

// TC-DR-PE-09: Create — SourceExplicitDeny → ErrDailyReportNotPermitted; repo.Create not called.
func TestDailyReport_Create_ExplicitDenyBlocked(t *testing.T) {
	createCalled := false
	overrideID := "override-deny"
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceExplicitDeny, MatchedOverrideID: &overrideID,
		},
	}
	repo := &mockDrRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			createCalled = true
			return "should-not-be-called", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "p-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvcWithEval(repo, eval).Create(context.Background(), "co-1", "user-1", "emp-1", "poslovoda", req)
	if !errors.Is(err, ErrDailyReportNotPermitted) {
		t.Errorf("want ErrDailyReportNotPermitted, got %v", err)
	}
	if createCalled {
		t.Error("drRepo.Create must not be called when permission is explicitly denied")
	}
}

// TC-DR-PE-10: Create — SourceRepositoryError → blocked (fail closed).
func TestDailyReport_Create_RepositoryErrorFailsClosed(t *testing.T) {
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceRepositoryError,
		},
	}
	repo := &mockDrRepo{}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "p-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvcWithEval(repo, eval).Create(context.Background(), "co-1", "user-1", "emp-1", "poslovoda", req)
	if !errors.Is(err, ErrDailyReportNotPermitted) {
		t.Errorf("SourceRepositoryError should fail closed with ErrDailyReportNotPermitted, got %v", err)
	}
}

// TC-DR-PE-11: Update — edit_own SourceRoleDefault → allowed; proceeds to ownership check.
func TestDailyReport_Update_EditOwnRoleDefaultAllowed(t *testing.T) {
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: true, Source: permissions.SourceRoleDefault,
		},
	}
	report := &dto.DailyReportDetail{}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "p-1", nil
		},
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
		getByIDFn: func(_ context.Context, _, _ string) (*dto.DailyReportDetail, error) {
			return report, nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "p-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvcWithEval(repo, eval).Update(context.Background(), "report-1", "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if err != nil {
		t.Fatalf("edit_own SourceRoleDefault should allow update for the report owner, got %v", err)
	}
}

// TC-DR-PE-12: Update — edit_own SourceExplicitDeny → ErrDailyReportForbidden.
func TestDailyReport_Update_EditOwnExplicitDenyBlocked(t *testing.T) {
	overrideID := "deny-edit-own"
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceExplicitDeny, MatchedOverrideID: &overrideID,
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-poslovoda", "p-1", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "p-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err := newDrSvcWithEval(repo, eval).Update(context.Background(), "report-1", "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if !errors.Is(err, ErrDailyReportForbidden) {
		t.Errorf("edit_own explicit deny: want ErrDailyReportForbidden, got %v", err)
	}
}

// TC-DR-PE-13: Update — permission check runs before ownership check.
// Ensures an explicitly-denied caller gets ErrDailyReportForbidden without
// the service leaking which report or owner is involved.
func TestDailyReport_Update_PermissionCheckPrecedesOwnershipCheck(t *testing.T) {
	ownershipChecked := false
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceExplicitDeny,
		},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-other-poslovoda", "p-1", nil
		},
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) {
			ownershipChecked = true // should not be reached
			return "active", nil
		},
	}
	req := dto.CreateDailyReportRequest{ProjectID: "p-1", ReportDate: drTodayStr(), Activities: []dto.ActivityInput{vtkActivity()}}
	_, err := newDrSvcWithEval(repo, eval).Update(context.Background(), "report-1", "co-1", "user-1", "emp-caller", "poslovoda", req)
	if !errors.Is(err, ErrDailyReportForbidden) {
		t.Errorf("want ErrDailyReportForbidden from permission check, got %v", err)
	}
	if ownershipChecked {
		t.Error("ownership / project-status check must not run when permission is denied")
	}
}

// TC-DR-PE-14: Update — approved report → ErrDailyReportNotEditable (existing behavior preserved).
func TestDailyReport_Update_ApprovedReport_StillNotEditable(t *testing.T) {
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{Allowed: true, Source: permissions.SourceRoleDefault},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "approved", "emp-poslovoda", "p-1", nil
		},
	}
	req := dto.CreateDailyReportRequest{ProjectID: "p-1", ReportDate: drTodayStr(), Activities: []dto.ActivityInput{vtkActivity()}}
	_, err := newDrSvcWithEval(repo, eval).Update(context.Background(), "report-1", "co-1", "user-1", "emp-poslovoda", "poslovoda", req)
	if !errors.Is(err, ErrDailyReportNotEditable) {
		t.Errorf("approved report must still return ErrDailyReportNotEditable, got %v", err)
	}
}

// TC-DR-PE-15: Update — poslovoda editing another's report → ErrDailyReportForbidden.
func TestDailyReport_Update_PoslovodaEditingOtherReport_Forbidden(t *testing.T) {
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{Allowed: true, Source: permissions.SourceRoleDefault},
	}
	repo := &mockDrRepo{
		getByIDForEditFn: func(_ context.Context, _, _ string) (string, string, string, error) {
			return "submitted", "emp-other", "p-1", nil
		},
	}
	req := dto.CreateDailyReportRequest{ProjectID: "p-1", ReportDate: drTodayStr(), Activities: []dto.ActivityInput{vtkActivity()}}
	_, err := newDrSvcWithEval(repo, eval).Update(context.Background(), "report-1", "co-1", "user-1", "emp-caller", "poslovoda", req)
	if !errors.Is(err, ErrDailyReportForbidden) {
		t.Errorf("poslovoda editing another's report: want ErrDailyReportForbidden, got %v", err)
	}
}

// TC-DR-PE-16: Create — denied write leaves no side effects (no project mutation).
func TestDailyReport_Create_DeniedLeavesNoSideEffects(t *testing.T) {
	createCalled := false
	eval := &mockEval{
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceExplicitDeny,
		},
	}
	repo := &mockDrRepo{
		createFn: func(_ context.Context, _ pgx.Tx, _, _, _, _ string, _ dto.CreateDailyReportRequest) (string, error) {
			createCalled = true
			return "should-not-be-called", nil
		},
	}
	req := dto.CreateDailyReportRequest{
		ProjectID:  "p-1",
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, _ = newDrSvcWithEval(repo, eval).Create(context.Background(), "co-1", "user-1", "emp-1", "poslovoda", req)
	if createCalled {
		t.Error("drRepo.Create must not be called when permission is denied — no side effects")
	}
}

// TC-DR-PE-17: GetFormData — mixed decisions: 1 allowed, 1 SourceNoPermission, 1 denied → 2 included.
func TestDailyReport_GetFormData_MixedDecisions(t *testing.T) {
	p1, p2, p3 := "p-1", "p-2", "p-3"
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			"p-1": {Allowed: true, Source: permissions.SourceRoleDefault, ProjectID: &p1},
			"p-2": {Allowed: false, Source: permissions.SourceNoPermission, ProjectID: &p2},
			"p-3": {Allowed: false, Source: permissions.SourceExplicitDeny, ProjectID: &p3},
		},
	}
	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{
				{ID: "p-1", Name: "Alpha"},
				{ID: "p-2", Name: "Beta"},
				{ID: "p-3", Name: "Denied"},
			}, nil
		},
	}
	fd, err := newDrSvcWithEval(repo, eval).GetFormData(context.Background(), "co-1", "emp-1", "poslovoda", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(fd.Projects) != 2 {
		t.Errorf("want 2 projects (p-1 and p-2), got %d", len(fd.Projects))
	}
}

// TC-DR-PE-18: Sentinel error ErrDailyReportNotPermitted is defined and unique.
func TestDailyReport_ErrDailyReportNotPermitted_Defined(t *testing.T) {
	if ErrDailyReportNotPermitted == nil {
		t.Fatal("ErrDailyReportNotPermitted must not be nil")
	}
	if errors.Is(ErrDailyReportNotPermitted, ErrDailyReportForbidden) {
		t.Error("ErrDailyReportNotPermitted and ErrDailyReportForbidden must be distinct errors")
	}
}

// TC-DR-PE-19: Catalogue — DailyReportCreate is marked Enforced.
func TestDailyReport_Catalogue_CreateEnforced(t *testing.T) {
	def, ok := permissions.Lookup(permissions.DailyReportCreate)
	if !ok {
		t.Fatal("DailyReportCreate not found in catalogue")
	}
	if !def.Enforced {
		t.Error("DailyReportCreate.Enforced must be true after Phase 4.2 integration")
	}
}

// TC-DR-PE-20: Catalogue — DailyReportEditOwn is marked Enforced.
func TestDailyReport_Catalogue_EditOwnEnforced(t *testing.T) {
	def, ok := permissions.Lookup(permissions.DailyReportEditOwn)
	if !ok {
		t.Fatal("DailyReportEditOwn not found in catalogue")
	}
	if !def.Enforced {
		t.Error("DailyReportEditOwn.Enforced must be true after Phase 4.2 integration")
	}
}

// TC-DR-PE-21: Batch dropdown eligibility matches individual write authorization.
// A project excluded from GetFormData (batch deny) is also blocked at Create time
// (individual deny), confirming the two evaluation paths are consistent.
func TestDailyReport_BatchDropdownMatchesIndividualWrite(t *testing.T) {
	pid := "p-denied"
	eval := &mockEval{
		batchResults: map[string]permissions.PermissionDecision{
			pid: {Allowed: false, Source: permissions.SourceExplicitDeny, ProjectID: &pid},
		},
		evaluateResult: permissions.PermissionDecision{
			Allowed: false, Source: permissions.SourceExplicitDeny,
		},
	}
	repo := &mockDrRepo{
		getActiveProjectsFn: func(_ context.Context, _ string) ([]dto.FormDataProject, error) {
			return []dto.FormDataProject{{ID: pid, Name: "Denied Project"}}, nil
		},
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) { return "active", nil },
	}

	// Batch: project excluded from dropdown.
	fd, err := newDrSvcWithEval(repo, eval).GetFormData(context.Background(), "co-1", "emp-1", "poslovoda", "")
	if err != nil {
		t.Fatalf("GetFormData unexpected error: %v", err)
	}
	if len(fd.Projects) != 0 {
		t.Errorf("denied project must not appear in dropdown, got %d projects", len(fd.Projects))
	}

	// Individual: same project blocked at submit time.
	req := dto.CreateDailyReportRequest{
		ProjectID:  pid,
		ReportDate: drTodayStr(),
		Activities: []dto.ActivityInput{vtkActivity()},
	}
	_, err = newDrSvcWithEval(repo, eval).Create(context.Background(), "co-1", "user-1", "emp-1", "poslovoda", req)
	if !errors.Is(err, ErrDailyReportNotPermitted) {
		t.Errorf("denied project must be blocked at submit time: want ErrDailyReportNotPermitted, got %v", err)
	}
}
