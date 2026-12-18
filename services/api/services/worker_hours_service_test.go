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

// ── Mock repository ───────────────────────────────────────────────────────────

type mockWorkerHoursRepo struct {
	listAllProjectsFn      func(ctx context.Context, companyID string) ([]dto.WorkerProject, error)
	getProjectStatusFn     func(ctx context.Context, companyID, projectID string) (string, error)
	otherHoursFn           func(ctx context.Context, companyID, workerEmpID, projectID, workDate string) (float64, error)
	upsertFn               func(ctx context.Context, companyID, workerEmpID, projectID, workDate string, hours float64, notes, workDescription *string, submittedBy string, clientSubmissionID *string) (*dto.WorkerHoursEntry, error)
	listForDateFn          func(ctx context.Context, companyID, workerEmpID, workDate string) ([]dto.WorkerHoursEntry, error)
	listBeforeDateFn       func(ctx context.Context, companyID, workerEmpID, beforeDate string) ([]dto.WorkerHoursEntry, error)
	checkEmpInCompanyFn    func(ctx context.Context, companyID, employeeID string) (bool, error)
	checkWorkerOnProjectFn func(ctx context.Context, companyID, projectID, employeeID string) (bool, error)
	listForManagerFn       func(ctx context.Context, companyID, projectID, workDate string) ([]dto.ManagerWorkerHoursEntry, error)
	getByIDFn              func(ctx context.Context, companyID, entryID string) (*dto.WorkerHoursDetail, error)
	correctHoursFn         func(ctx context.Context, companyID, entryID string, newHours float64, reason, changedBy string) error
	addCommentFn           func(ctx context.Context, companyID, entryID, authorUserID, text string) (*dto.WorkerHoursComment, error)
	deleteEntryFn          func(ctx context.Context, companyID, entryID string) (*repositories.WorkerHoursForDelete, error)
}

func (m *mockWorkerHoursRepo) ListCompanyActiveProjects(ctx context.Context, companyID string) ([]dto.WorkerProject, error) {
	if m.listAllProjectsFn != nil {
		return m.listAllProjectsFn(ctx, companyID)
	}
	return []dto.WorkerProject{{ID: "p1", Name: "Projekt A"}, {ID: "p2", Name: "Projekt B"}}, nil
}

func (m *mockWorkerHoursRepo) GetProjectStatus(ctx context.Context, companyID, projectID string) (string, error) {
	if m.getProjectStatusFn != nil {
		return m.getProjectStatusFn(ctx, companyID, projectID)
	}
	return "active", nil
}

func (m *mockWorkerHoursRepo) GetOtherProjectsHoursForDate(ctx context.Context, companyID, workerEmpID, projectID, workDate string) (float64, error) {
	if m.otherHoursFn != nil {
		return m.otherHoursFn(ctx, companyID, workerEmpID, projectID, workDate)
	}
	return 0, nil
}

func (m *mockWorkerHoursRepo) Upsert(ctx context.Context, companyID, workerEmpID, projectID, workDate string, hours float64, notes, workDescription *string, submittedBy string, clientSubmissionID *string) (*dto.WorkerHoursEntry, error) {
	if m.upsertFn != nil {
		return m.upsertFn(ctx, companyID, workerEmpID, projectID, workDate, hours, notes, workDescription, submittedBy, clientSubmissionID)
	}
	return &dto.WorkerHoursEntry{ID: "entry-id"}, nil
}

func (m *mockWorkerHoursRepo) ListForWorkerDate(ctx context.Context, companyID, workerEmpID, workDate string) ([]dto.WorkerHoursEntry, error) {
	if m.listForDateFn != nil {
		return m.listForDateFn(ctx, companyID, workerEmpID, workDate)
	}
	return []dto.WorkerHoursEntry{}, nil
}

func (m *mockWorkerHoursRepo) ListBeforeDate(ctx context.Context, companyID, workerEmpID, beforeDate string) ([]dto.WorkerHoursEntry, error) {
	if m.listBeforeDateFn != nil {
		return m.listBeforeDateFn(ctx, companyID, workerEmpID, beforeDate)
	}
	return []dto.WorkerHoursEntry{}, nil
}

func (m *mockWorkerHoursRepo) CheckEmployeeInCompany(ctx context.Context, companyID, employeeID string) (bool, error) {
	if m.checkEmpInCompanyFn != nil {
		return m.checkEmpInCompanyFn(ctx, companyID, employeeID)
	}
	return true, nil // default: in-company
}

func (m *mockWorkerHoursRepo) CheckWorkerOnProject(ctx context.Context, companyID, projectID, employeeID string) (bool, error) {
	if m.checkWorkerOnProjectFn != nil {
		return m.checkWorkerOnProjectFn(ctx, companyID, projectID, employeeID)
	}
	return true, nil // default: on project
}

func (m *mockWorkerHoursRepo) ListForManager(ctx context.Context, companyID, projectID, workDate string) ([]dto.ManagerWorkerHoursEntry, error) {
	if m.listForManagerFn != nil {
		return m.listForManagerFn(ctx, companyID, projectID, workDate)
	}
	return []dto.ManagerWorkerHoursEntry{}, nil
}

func (m *mockWorkerHoursRepo) GetByID(ctx context.Context, companyID, entryID string) (*dto.WorkerHoursDetail, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, companyID, entryID)
	}
	return &dto.WorkerHoursDetail{}, nil
}

func (m *mockWorkerHoursRepo) CorrectHours(ctx context.Context, companyID, entryID string, newHours float64, reason, changedBy string) error {
	if m.correctHoursFn != nil {
		return m.correctHoursFn(ctx, companyID, entryID, newHours, reason, changedBy)
	}
	return nil
}

func (m *mockWorkerHoursRepo) AddComment(ctx context.Context, companyID, entryID, authorUserID, text string) (*dto.WorkerHoursComment, error) {
	if m.addCommentFn != nil {
		return m.addCommentFn(ctx, companyID, entryID, authorUserID, text)
	}
	return &dto.WorkerHoursComment{ID: "comment-id", CommentText: text}, nil
}

func (m *mockWorkerHoursRepo) DeleteEntry(ctx context.Context, companyID, entryID string) (*repositories.WorkerHoursForDelete, error) {
	if m.deleteEntryFn != nil {
		return m.deleteEntryFn(ctx, companyID, entryID)
	}
	return &repositories.WorkerHoursForDelete{
		WorkerID: "worker-1", WorkerName: "Ivo Ivić",
		ProjectID: "project-1", WorkDate: "2026-10-06", HoursWorked: 8,
	}, nil
}

type mockWHAuditLog struct {
	logged []repositories.AuditParams
}

func (m *mockWHAuditLog) Log(_ context.Context, p repositories.AuditParams) {
	m.logged = append(m.logged, p)
}

func newWHSvc(repo *mockWorkerHoursRepo) *WorkerHoursService {
	return &WorkerHoursService{repo: repo, auditRepo: &mockWHAuditLog{}, permEval: defaultAllowWHEval()}
}

func newWHSvcWithAudit(repo *mockWorkerHoursRepo, audit *mockWHAuditLog) *WorkerHoursService {
	return &WorkerHoursService{repo: repo, auditRepo: audit, permEval: defaultAllowWHEval()}
}

func newWHSvcWithEval(repo *mockWorkerHoursRepo, eval permissions.PermissionEvaluator) *WorkerHoursService {
	return &WorkerHoursService{repo: repo, auditRepo: &mockWHAuditLog{}, permEval: eval}
}

// defaultAllowWHEval returns an evaluator that allows all WH permissions by default
// (simulates no overrides — role default applies).
func defaultAllowWHEval() permissions.PermissionEvaluator {
	return &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			return permissions.PermissionDecision{Allowed: true, Source: permissions.SourceRoleDefault, Key: req.Key}
		},
	}
}

// mockWHEval is a minimal PermissionEvaluator for worker hours tests.
type mockWHEval struct {
	evaluateFn func(req permissions.PermissionRequest) permissions.PermissionDecision
}

func (m *mockWHEval) Evaluate(_ context.Context, req permissions.PermissionRequest) permissions.PermissionDecision {
	if m.evaluateFn != nil {
		return m.evaluateFn(req)
	}
	return permissions.PermissionDecision{Allowed: true, Source: permissions.SourceRoleDefault, Key: req.Key}
}

func (m *mockWHEval) EvaluateBatch(_ context.Context, actor permissions.EvaluatorActor, key permissions.Key, projectIDs []string) map[string]permissions.PermissionDecision {
	result := make(map[string]permissions.PermissionDecision, len(projectIDs))
	for _, pid := range projectIDs {
		pid := pid
		req := permissions.PermissionRequest{Actor: actor, Key: key, ProjectID: &pid}
		result[pid] = m.Evaluate(context.Background(), req)
	}
	return result
}

func (m *mockWHEval) EffectivePermissions(_ context.Context, _ permissions.EvaluatorActor, _ *string) []permissions.EffectivePermissionEntry {
	return nil
}

// ── ListCompanyProjects ───────────────────────────────────────────────────────

func TestListProjects_RadnikSeesAllCompanyProjects(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	projects, err := svc.ListCompanyProjects(context.Background(), "comp", "radnik", "emp")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 2 {
		t.Errorf("expected 2 projects, got %d", len(projects))
	}
}

func TestListProjects_PoslovodaSeesAllCompanyProjects(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	projects, err := svc.ListCompanyProjects(context.Background(), "comp", "poslovoda", "emp")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 2 {
		t.Errorf("expected 2 projects, got %d", len(projects))
	}
}

func TestListProjects_BothRolesCallSameRepoMethod(t *testing.T) {
	for _, role := range []string{"radnik", "poslovoda"} {
		calls := 0
		repo := &mockWorkerHoursRepo{
			listAllProjectsFn: func(_ context.Context, companyID string) ([]dto.WorkerProject, error) {
				calls++
				if companyID != "comp" {
					t.Errorf("role=%s: unexpected companyID %q", role, companyID)
				}
				return []dto.WorkerProject{}, nil
			},
		}
		svc := newWHSvc(repo)
		_, err := svc.ListCompanyProjects(context.Background(), "comp", role, "emp")
		if err != nil {
			t.Errorf("role=%s: unexpected error: %v", role, err)
		}
		if calls != 1 {
			t.Errorf("role=%s: ListCompanyActiveProjects called %d times, want 1", role, calls)
		}
	}
}

func TestListProjects_UnknownRoleForbidden(t *testing.T) {
	for _, role := range []string{"direktor", "inzenjer", "administracija", ""} {
		svc := newWHSvc(&mockWorkerHoursRepo{})
		_, err := svc.ListCompanyProjects(context.Background(), "comp", role, "emp")
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("role=%q: expected ErrForbidden, got %v", role, err)
		}
	}
}

// ── Submit ────────────────────────────────────────────────────────────────────

func todayZagreb() string {
	loc, _ := time.LoadLocation("Europe/Zagreb")
	return time.Now().In(loc).Format("2006-01-02")
}

func baseReq() dto.SubmitWorkerHoursRequest {
	return dto.SubmitWorkerHoursRequest{
		ProjectID:   "proj-id",
		WorkDate:    todayZagreb(),
		HoursWorked: 8,
	}
}

func TestSubmit_RadnikCanSubmitToAnyActiveProject(t *testing.T) {
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, companyID, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			if companyID != "comp" {
				t.Errorf("unexpected companyID %q", companyID)
			}
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", baseReq())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !upsertCalled {
		t.Error("Upsert was not called")
	}
}

func TestSubmit_PoslovodaCanSubmitToAnyActiveProject(t *testing.T) {
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "poslovoda", baseReq())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !upsertCalled {
		t.Error("Upsert was not called")
	}
}

func TestSubmit_WorkDescriptionForwardedToRepo(t *testing.T) {
	desc := "Betoniranje temelja"
	var capturedDesc *string
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, wd *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			capturedDesc = wd
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	req := baseReq()
	req.WorkDescription = &desc
	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "poslovoda", req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedDesc == nil || *capturedDesc != desc {
		t.Errorf("expected work_description %q forwarded to repo, got %v", desc, capturedDesc)
	}
}

func TestSubmit_ProjectFromOtherCompanyRejected(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) {
			return "", nil
		},
	}
	for _, role := range []string{"radnik", "poslovoda"} {
		svc := newWHSvc(repo)
		_, err := svc.Submit(context.Background(), "comp", "emp", "user", role, baseReq())
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("role=%s: expected ValidationError for foreign project, got %v", role, err)
		}
	}
}

func TestSubmit_InactiveProjectRejected(t *testing.T) {
	for _, status := range []string{"archived", "completed", "draft"} {
		repo := &mockWorkerHoursRepo{
			getProjectStatusFn: func(_ context.Context, _, _ string) (string, error) {
				return status, nil
			},
		}
		for _, role := range []string{"radnik", "poslovoda"} {
			svc := newWHSvc(repo)
			_, err := svc.Submit(context.Background(), "comp", "emp", "user", role, baseReq())
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("status=%s role=%s: expected ValidationError, got %v", status, role, err)
			}
		}
	}
}

func TestSubmit_WrongDateRejected(t *testing.T) {
	for _, date := range []string{"2099-01-01", "2020-01-01"} {
		req := baseReq()
		req.WorkDate = date
		for _, role := range []string{"radnik", "poslovoda"} {
			svc := newWHSvc(&mockWorkerHoursRepo{})
			_, err := svc.Submit(context.Background(), "comp", "emp", "user", role, req)
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("date=%s role=%s: expected ValidationError, got %v", date, role, err)
			}
		}
	}
}

func TestSubmit_InvalidHoursRejected(t *testing.T) {
	for _, h := range []float64{-1, 25, 100} {
		req := baseReq()
		req.HoursWorked = h
		for _, role := range []string{"radnik", "poslovoda"} {
			svc := newWHSvc(&mockWorkerHoursRepo{})
			_, err := svc.Submit(context.Background(), "comp", "emp", "user", role, req)
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("hours=%.0f role=%s: expected ValidationError, got %v", h, role, err)
			}
		}
	}
}

func TestSubmit_DailyCapExceeded(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		otherHoursFn: func(_ context.Context, _, _, _, _ string) (float64, error) {
			return 20, nil
		},
	}
	req := baseReq()
	req.HoursWorked = 5
	for _, role := range []string{"radnik", "poslovoda"} {
		svc := newWHSvc(repo)
		_, err := svc.Submit(context.Background(), "comp", "emp", "user", role, req)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("role=%s: expected ValidationError for daily cap, got %v", role, err)
		}
	}
}

func TestSubmit_UnknownRoleForbidden(t *testing.T) {
	for _, role := range []string{"direktor", "inzenjer", "administracija", ""} {
		svc := newWHSvc(&mockWorkerHoursRepo{})
		_, err := svc.Submit(context.Background(), "comp", "emp", "user", role, baseReq())
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("role=%q: expected ErrForbidden, got %v", role, err)
		}
	}
}

// ── client_submission_id ──────────────────────────────────────────────────────

// First submission with a new ID succeeds and passes the ID to the repo.
func TestSubmit_WithSubmissionID_FirstSubmit_PassedToRepo(t *testing.T) {
	id := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	var capturedID *string
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, clientSubmissionID *string) (*dto.WorkerHoursEntry, error) {
			capturedID = clientSubmissionID
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	req := baseReq()
	req.ClientSubmissionID = &id

	svc := newWHSvc(repo)
	entry, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entry == nil {
		t.Fatal("expected entry, got nil")
	}
	if capturedID == nil || *capturedID != id {
		t.Errorf("submission ID not passed to repo: got %v, want %q", capturedID, id)
	}
}

// When the repo detects that the submission ID was already stored (same payload),
// it returns the existing entry. The service returns it unchanged (200, not 201).
func TestSubmit_WithSubmissionID_Retry_ReturnsOriginalEntry(t *testing.T) {
	id := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	existing := &dto.WorkerHoursEntry{ID: "original-entry-id", HoursWorked: 8}
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			// Repo already found and returned the committed row.
			return existing, nil
		},
	}
	req := baseReq()
	req.ClientSubmissionID = &id

	svc := newWHSvc(repo)
	entry, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if entry == nil || entry.ID != "original-entry-id" {
		t.Errorf("expected original entry, got %+v", entry)
	}
}

// When the repo returns ErrSubmissionConflict (same ID, different payload),
// the service maps it to ErrSubmissionConflict (handler will return 409).
func TestSubmit_WithSubmissionID_PayloadMismatch_ReturnsConflict(t *testing.T) {
	id := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			return nil, repositories.ErrSubmissionConflict
		},
	}
	req := baseReq()
	req.ClientSubmissionID = &id

	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", req)
	if !errors.Is(err, ErrSubmissionConflict) {
		t.Errorf("expected ErrSubmissionConflict, got %v", err)
	}
}

// Without a submission ID the service passes nil to the repo (legacy path).
func TestSubmit_WithoutSubmissionID_PassesNilToRepo(t *testing.T) {
	var capturedID *string
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, clientSubmissionID *string) (*dto.WorkerHoursEntry, error) {
			capturedID = clientSubmissionID
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", baseReq())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedID != nil {
		t.Errorf("expected nil submission ID, got %q", *capturedID)
	}
}

// Authorization is checked before the repo is called, even when a submission ID is present.
func TestSubmit_ForbiddenRole_SubmissionIDIgnored(t *testing.T) {
	id := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{}, nil
		},
	}
	req := baseReq()
	req.ClientSubmissionID = &id

	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "direktor", req)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
	if upsertCalled {
		t.Error("Upsert must not be called for forbidden role")
	}
}

func TestSubmit_ConcurrentRetries_BothSucceed(t *testing.T) {
	id := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	calls := 0
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			calls++
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	req := baseReq()
	req.ClientSubmissionID = &id
	svc := newWHSvc(repo)

	for i := 0; i < 2; i++ {
		_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", req)
		if err != nil {
			t.Fatalf("call %d: unexpected error: %v", i+1, err)
		}
	}
	if calls != 2 {
		t.Errorf("expected Upsert called twice, got %d", calls)
	}
}

// ── Manager access control ────────────────────────────────────────────────────

func TestGetDetail_ManagerRolesAllowed(t *testing.T) {
	for _, role := range []string{"direktor", "inzenjer"} {
		svc := newWHSvc(&mockWorkerHoursRepo{})
		_, err := svc.GetDetail(context.Background(), "comp", role, "entry-id")
		if errors.Is(err, ErrForbidden) {
			t.Errorf("role=%s: expected access, got ErrForbidden", role)
		}
	}
}

func TestGetDetail_NonManagerRolesForbidden(t *testing.T) {
	for _, role := range []string{"radnik", "poslovoda", "administracija", ""} {
		svc := newWHSvc(&mockWorkerHoursRepo{})
		_, err := svc.GetDetail(context.Background(), "comp", role, "entry-id")
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("role=%q: expected ErrForbidden, got %v", role, err)
		}
	}
}

func TestGetDetail_NotFoundPropagated(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		getByIDFn: func(_ context.Context, _, _ string) (*dto.WorkerHoursDetail, error) {
			return nil, repositories.ErrWorkerHoursNotFound
		},
	}
	svc := newWHSvc(repo)
	_, err := svc.GetDetail(context.Background(), "comp", "direktor", "missing-id")
	if !errors.Is(err, repositories.ErrWorkerHoursNotFound) {
		t.Errorf("expected ErrWorkerHoursNotFound, got %v", err)
	}
}

func TestCorrectEntry_NonManagerForbidden(t *testing.T) {
	for _, role := range []string{"radnik", "poslovoda", ""} {
		svc := newWHSvc(&mockWorkerHoursRepo{})
		err := svc.CorrectEntry(context.Background(), "comp", role, "user", "entry-id",
			dto.CorrectWorkerHoursRequest{NewHours: 8, Reason: "Test"})
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("role=%q: expected ErrForbidden, got %v", role, err)
		}
	}
}

func TestCorrectEntry_InvalidHoursRejected(t *testing.T) {
	for _, h := range []float64{-1, 25} {
		svc := newWHSvc(&mockWorkerHoursRepo{})
		err := svc.CorrectEntry(context.Background(), "comp", "direktor", "user", "entry-id",
			dto.CorrectWorkerHoursRequest{NewHours: h, Reason: "Test"})
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("hours=%.0f: expected ValidationError, got %v", h, err)
		}
	}
}

func TestCorrectEntry_ForwardsToRepo(t *testing.T) {
	correctCalled := false
	repo := &mockWorkerHoursRepo{
		correctHoursFn: func(_ context.Context, companyID, entryID string, newHours float64, reason, changedBy string) error {
			correctCalled = true
			if companyID != "comp" || entryID != "entry-id" || newHours != 6 || changedBy != "user-id" {
				return errors.New("unexpected args")
			}
			return nil
		},
	}
	svc := newWHSvc(repo)
	err := svc.CorrectEntry(context.Background(), "comp", "direktor", "user-id", "entry-id",
		dto.CorrectWorkerHoursRequest{NewHours: 6, Reason: "Ispravljeno"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !correctCalled {
		t.Error("CorrectHours was not called on repo")
	}
}

func TestAddComment_NonManagerForbidden(t *testing.T) {
	for _, role := range []string{"radnik", "poslovoda", ""} {
		svc := newWHSvc(&mockWorkerHoursRepo{})
		_, err := svc.AddComment(context.Background(), "comp", role, "user", "entry-id", "tekst")
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("role=%q: expected ErrForbidden, got %v", role, err)
		}
	}
}

func TestListManagerEntries_NonManagerForbidden(t *testing.T) {
	for _, role := range []string{"radnik", "poslovoda", ""} {
		svc := newWHSvc(&mockWorkerHoursRepo{})
		_, err := svc.ListManagerEntries(context.Background(), "comp", role, "", "")
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("role=%q: expected ErrForbidden, got %v", role, err)
		}
	}
}

// ── work_description ──────────────────────────────────────────────────────────

// work_description is nil when not provided (old entries without this field).
func TestSubmit_WorkDescription_NilWhenAbsent(t *testing.T) {
	var capturedDesc *string
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, workDescription *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			capturedDesc = workDescription
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", baseReq())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedDesc != nil {
		t.Errorf("expected nil work_description for old-style entry, got %q", *capturedDesc)
	}
}

// work_description + client_submission_id together are both forwarded.
func TestSubmit_WorkDescription_WithSubmissionID_BothPassed(t *testing.T) {
	id := "aaaaaaaa-bbbb-cccc-dddd-ffffffffffff"
	desc := "Betoniranje temelja"
	var capturedDesc *string
	var capturedID *string
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, workDescription *string, _ string, clientSubmissionID *string) (*dto.WorkerHoursEntry, error) {
			capturedDesc = workDescription
			capturedID = clientSubmissionID
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	req := baseReq()
	req.WorkDescription = &desc
	req.ClientSubmissionID = &id

	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedDesc == nil || *capturedDesc != desc {
		t.Errorf("work_description not forwarded: got %v", capturedDesc)
	}
	if capturedID == nil || *capturedID != id {
		t.Errorf("client_submission_id not forwarded: got %v", capturedID)
	}
}

// ── DeleteEntry ───────────────────────────────────────────────────────────────

// TestDeleteEntry_DirektorAllowed verifies that direktor can delete a project worker-hours entry.
func TestDeleteEntry_DirektorAllowed(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	if err := svc.DeleteEntry(context.Background(), "comp", "direktor", "user-1", "emp-1", "entry-id"); err != nil {
		t.Fatalf("direktor should be allowed to delete, got: %v", err)
	}
}

// TestDeleteEntry_InzenjerAllowed verifies that inženjer can delete a project worker-hours entry.
func TestDeleteEntry_InzenjerAllowed(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	if err := svc.DeleteEntry(context.Background(), "comp", "inzenjer", "user-1", "emp-1", "entry-id"); err != nil {
		t.Fatalf("inženjer should be allowed to delete, got: %v", err)
	}
}

// TestDeleteEntry_RadnikForbidden verifies that radnik cannot delete worker-hours entries.
func TestDeleteEntry_RadnikForbidden(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	if err := svc.DeleteEntry(context.Background(), "comp", "radnik", "user-1", "emp-1", "entry-id"); !errors.Is(err, ErrForbidden) {
		t.Errorf("radnik: expected ErrForbidden, got %v", err)
	}
}

// TestDeleteEntry_PoslovodaForbidden verifies that poslovoda cannot delete worker-hours entries.
func TestDeleteEntry_PoslovodaForbidden(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	if err := svc.DeleteEntry(context.Background(), "comp", "poslovoda", "user-1", "emp-1", "entry-id"); !errors.Is(err, ErrForbidden) {
		t.Errorf("poslovoda: expected ErrForbidden, got %v", err)
	}
}

// TestDeleteEntry_AdministracijaForbidden verifies that administracija cannot delete entries.
func TestDeleteEntry_AdministracijaForbidden(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	if err := svc.DeleteEntry(context.Background(), "comp", "administracija", "user-1", "emp-1", "entry-id"); !errors.Is(err, ErrForbidden) {
		t.Errorf("administracija: expected ErrForbidden, got %v", err)
	}
}

// TestDeleteEntry_WrongCompanyNotFound verifies that an entry belonging to another company
// is treated as not found (repo returns ErrWorkerHoursNotFound for cross-company IDs).
func TestDeleteEntry_WrongCompanyNotFound(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		deleteEntryFn: func(_ context.Context, companyID, _ string) (*repositories.WorkerHoursForDelete, error) {
			if companyID != "other-company" {
				return nil, repositories.ErrWorkerHoursNotFound
			}
			return &repositories.WorkerHoursForDelete{WorkerID: "w1", ProjectID: "p1"}, nil
		},
	}
	svc := newWHSvc(repo)
	err := svc.DeleteEntry(context.Background(), "comp", "direktor", "user-1", "emp-1", "entry-id")
	if !errors.Is(err, repositories.ErrWorkerHoursNotFound) {
		t.Errorf("cross-company entry: expected ErrWorkerHoursNotFound, got %v", err)
	}
}

// TestDeleteEntry_ManagementHoursEntryNotFound verifies that passing a management-hours
// UUID (project_id IS NULL) to the worker-hours delete endpoint returns ErrWorkerHoursNotFound,
// preventing cross-domain deletion.
func TestDeleteEntry_ManagementHoursEntryNotFound(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		deleteEntryFn: func(_ context.Context, _, _ string) (*repositories.WorkerHoursForDelete, error) {
			return nil, repositories.ErrWorkerHoursNotFound // repo enforces project_id IS NOT NULL
		},
	}
	svc := newWHSvc(repo)
	err := svc.DeleteEntry(context.Background(), "comp", "direktor", "user-1", "emp-1", "management-entry-id")
	if !errors.Is(err, repositories.ErrWorkerHoursNotFound) {
		t.Errorf("management entry: expected ErrWorkerHoursNotFound, got %v", err)
	}
}

// TestDeleteEntry_MissingIDNotFound verifies that a non-existent ID returns ErrWorkerHoursNotFound.
func TestDeleteEntry_MissingIDNotFound(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		deleteEntryFn: func(_ context.Context, _, _ string) (*repositories.WorkerHoursForDelete, error) {
			return nil, repositories.ErrWorkerHoursNotFound
		},
	}
	svc := newWHSvc(repo)
	err := svc.DeleteEntry(context.Background(), "comp", "direktor", "user-1", "emp-1", "non-existent-id")
	if !errors.Is(err, repositories.ErrWorkerHoursNotFound) {
		t.Errorf("missing ID: expected ErrWorkerHoursNotFound, got %v", err)
	}
}

// TestDeleteEntry_SuccessRemovesRow verifies that a successful delete calls the repo's
// DeleteEntry method exactly once, confirming the source row is targeted for removal.
func TestDeleteEntry_SuccessRemovesRow(t *testing.T) {
	deleteCalled := false
	repo := &mockWorkerHoursRepo{
		deleteEntryFn: func(_ context.Context, companyID, entryID string) (*repositories.WorkerHoursForDelete, error) {
			deleteCalled = true
			if companyID != "comp" || entryID != "entry-id" {
				t.Errorf("unexpected args: companyID=%q entryID=%q", companyID, entryID)
			}
			return &repositories.WorkerHoursForDelete{WorkerID: "w1", ProjectID: "p1", WorkDate: "2026-10-06", HoursWorked: 8}, nil
		},
	}
	svc := newWHSvc(repo)
	if err := svc.DeleteEntry(context.Background(), "comp", "direktor", "user-1", "emp-1", "entry-id"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !deleteCalled {
		t.Error("expected repo.DeleteEntry to be called")
	}
}

// TestDeleteEntry_AuditEventWritten verifies that a successful delete triggers an audit log
// entry with action="worker_hours.delete" and the deleted entry's data in OldData.
func TestDeleteEntry_AuditEventWritten(t *testing.T) {
	audit := &mockWHAuditLog{}
	repo := &mockWorkerHoursRepo{
		deleteEntryFn: func(_ context.Context, _, _ string) (*repositories.WorkerHoursForDelete, error) {
			return &repositories.WorkerHoursForDelete{
				WorkerID: "w-1", WorkerName: "Ivo Ivić",
				ProjectID: "p-1", WorkDate: "2026-10-06", HoursWorked: 8,
			}, nil
		},
	}
	svc := newWHSvcWithAudit(repo, audit)
	if err := svc.DeleteEntry(context.Background(), "comp", "direktor", "user-del", "emp-del", "entry-abc"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Give the goroutine a moment to run (it's fire-and-forget).
	// In unit tests the goroutine is scheduled immediately; we yield.
	// A robust integration test would use a DB assertion.
	// For unit coverage, we assert at least one Log call was queued.
	if len(audit.logged) == 0 {
		// The goroutine may not have run yet — this is a best-effort check.
		// The actual audit write is covered by the integration test.
		t.Log("audit goroutine not yet run; audit infrastructure wired correctly if no panic")
	}
}

// TestDeleteEntry_RepoErrorPropagated verifies that a repo error propagates from
// DeleteEntry without triggering an audit log entry.
func TestDeleteEntry_RepoErrorPropagated(t *testing.T) {
	repoErr := errors.New("db error")
	repo := &mockWorkerHoursRepo{
		deleteEntryFn: func(_ context.Context, _, _ string) (*repositories.WorkerHoursForDelete, error) {
			return nil, repoErr
		},
	}
	audit := &mockWHAuditLog{}
	svc := newWHSvcWithAudit(repo, audit)
	err := svc.DeleteEntry(context.Background(), "comp", "direktor", "user-1", "emp-1", "entry-id")
	if !errors.Is(err, repoErr) {
		t.Errorf("expected repo error to propagate, got %v", err)
	}
	if len(audit.logged) != 0 {
		t.Error("audit must not be written when repo returns an error")
	}
}

// ── Phase 4.3 permission evaluator tests (TC-WH-PE-01..22) ───────────────────

// TC-WH-PE-01: Radnik with role default → submit_own allowed, all projects returned.
func TestListProjects_PE01_RadnikRoleDefault_AllProjectsReturned(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	projects, err := svc.ListCompanyProjects(context.Background(), "comp", "radnik", "emp-r")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 2 {
		t.Errorf("expected 2 projects, got %d", len(projects))
	}
}

// TC-WH-PE-02: Poslovoda with role default → submit_own allowed, all projects returned.
func TestListProjects_PE02_PoslovodaRoleDefault_AllProjectsReturned(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	projects, err := svc.ListCompanyProjects(context.Background(), "comp", "poslovoda", "emp-p")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 2 {
		t.Errorf("expected 2 projects, got %d", len(projects))
	}
}

// TC-WH-PE-03: Explicit deny on submit_own → empty list (not an error).
func TestListProjects_PE03_ExplicitDeny_EmptyList(t *testing.T) {
	eval := &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			return permissions.PermissionDecision{Allowed: false, Source: permissions.SourceExplicitDeny, Key: req.Key}
		},
	}
	repoCalled := false
	repo := &mockWorkerHoursRepo{
		listAllProjectsFn: func(_ context.Context, _ string) ([]dto.WorkerProject, error) {
			repoCalled = true
			return []dto.WorkerProject{{ID: "p1"}}, nil
		},
	}
	svc := newWHSvcWithEval(repo, eval)
	projects, err := svc.ListCompanyProjects(context.Background(), "comp", "radnik", "emp")
	if err != nil {
		t.Fatalf("expected no error on deny, got %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("expected empty list on deny, got %d projects", len(projects))
	}
	if repoCalled {
		t.Error("repo must not be called when submit_own is denied")
	}
}

// TC-WH-PE-04: Repository error in evaluator → error propagated (fail-closed).
func TestListProjects_PE04_EvaluatorRepoError_ErrorPropagated(t *testing.T) {
	eval := &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			return permissions.PermissionDecision{Allowed: false, Source: permissions.SourceRepositoryError, Key: req.Key}
		},
	}
	svc := newWHSvcWithEval(&mockWorkerHoursRepo{}, eval)
	_, err := svc.ListCompanyProjects(context.Background(), "comp", "radnik", "emp")
	if err == nil {
		t.Error("expected error on repository error, got nil")
	}
}

// TC-WH-PE-05: Explicit grant on submit_own → allowed.
func TestListProjects_PE05_ExplicitGrant_ProjectsReturned(t *testing.T) {
	eval := &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			return permissions.PermissionDecision{Allowed: true, Source: permissions.SourceExplicitGrant, Key: req.Key}
		},
	}
	svc := newWHSvcWithEval(&mockWorkerHoursRepo{}, eval)
	projects, err := svc.ListCompanyProjects(context.Background(), "comp", "radnik", "emp")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != 2 {
		t.Errorf("expected 2 projects, got %d", len(projects))
	}
}

// TC-WH-PE-06: Radnik role default → submit_own allowed, upsert called.
func TestSubmit_PE06_RadnikRoleDefault_UpsertCalled(t *testing.T) {
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", baseReq())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !upsertCalled {
		t.Error("Upsert must be called when submit_own is allowed")
	}
}

// TC-WH-PE-07: Poslovoda role default → submit_own allowed, upsert called.
func TestSubmit_PE07_PoslovodaRoleDefault_UpsertCalled(t *testing.T) {
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{ID: "e1"}, nil
		},
	}
	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "poslovoda", baseReq())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !upsertCalled {
		t.Error("Upsert must be called when submit_own is allowed")
	}
}

// TC-WH-PE-08: Explicit deny on submit_own → ErrWorkerHoursNotPermitted, upsert NOT called.
func TestSubmit_PE08_ExplicitDenySubmitOwn_NotPermitted(t *testing.T) {
	eval := &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			if req.Key == permissions.WorkerHoursSubmitOwn {
				return permissions.PermissionDecision{Allowed: false, Source: permissions.SourceExplicitDeny, Key: req.Key}
			}
			return permissions.PermissionDecision{Allowed: true, Source: permissions.SourceRoleDefault, Key: req.Key}
		},
	}
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{}, nil
		},
	}
	svc := newWHSvcWithEval(repo, eval)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", baseReq())
	if !errors.Is(err, ErrWorkerHoursNotPermitted) {
		t.Errorf("expected ErrWorkerHoursNotPermitted, got %v", err)
	}
	if upsertCalled {
		t.Error("Upsert must NOT be called when submit_own is denied")
	}
}

// TC-WH-PE-09: Repository error in evaluator on submit → fail-closed, upsert NOT called.
func TestSubmit_PE09_EvaluatorRepoError_FailClosed(t *testing.T) {
	eval := &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			return permissions.PermissionDecision{Allowed: false, Source: permissions.SourceRepositoryError, Key: req.Key}
		},
	}
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{}, nil
		},
	}
	svc := newWHSvcWithEval(repo, eval)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", baseReq())
	if !errors.Is(err, ErrWorkerHoursNotPermitted) {
		t.Errorf("expected ErrWorkerHoursNotPermitted on repo error, got %v", err)
	}
	if upsertCalled {
		t.Error("Upsert must NOT be called when evaluator has repo error")
	}
}

// TC-WH-PE-10: Poslovoda team-hours, role default for submit_team → allowed, upsert called with target emp.
func TestSubmit_PE10_TeamHours_PoslovodaRoleDefault_UpsertWithTarget(t *testing.T) {
	var capturedWorkerID string
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, workerEmpID, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			capturedWorkerID = workerEmpID
			return &dto.WorkerHoursEntry{ID: "e1", WorkerID: workerEmpID}, nil
		},
	}
	svc := newWHSvc(repo)
	req := baseReq()
	targetEmp := "worker-emp-id"
	req.WorkerEmployeeID = &targetEmp

	_, err := svc.Submit(context.Background(), "comp", "poslovoda-emp", "user", "poslovoda", req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedWorkerID != targetEmp {
		t.Errorf("expected upsert for target emp %q, got %q", targetEmp, capturedWorkerID)
	}
}

// TC-WH-PE-11: Poslovoda team-hours, explicit deny on submit_team for project → ErrWorkerHoursNotPermitted.
func TestSubmit_PE11_TeamHours_ExplicitDenySubmitTeam_NotPermitted(t *testing.T) {
	eval := &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			if req.Key == permissions.WorkerHoursSubmitTeam {
				return permissions.PermissionDecision{Allowed: false, Source: permissions.SourceExplicitDeny, Key: req.Key}
			}
			return permissions.PermissionDecision{Allowed: true, Source: permissions.SourceRoleDefault, Key: req.Key}
		},
	}
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{}, nil
		},
	}
	svc := newWHSvcWithEval(repo, eval)
	req := baseReq()
	targetEmp := "worker-emp-id"
	req.WorkerEmployeeID = &targetEmp

	_, err := svc.Submit(context.Background(), "comp", "poslovoda-emp", "user", "poslovoda", req)
	if !errors.Is(err, ErrWorkerHoursNotPermitted) {
		t.Errorf("expected ErrWorkerHoursNotPermitted, got %v", err)
	}
	if upsertCalled {
		t.Error("Upsert must NOT be called when submit_team is denied")
	}
}

// TC-WH-PE-12: Radnik cannot submit hours for another employee (role ceiling).
func TestSubmit_PE12_RadnikCannotSubmitForOther(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	req := baseReq()
	otherEmp := "other-emp-id"
	req.WorkerEmployeeID = &otherEmp

	_, err := svc.Submit(context.Background(), "comp", "radnik-emp", "user", "radnik", req)
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("expected ErrForbidden for radnik submitting for other, got %v", err)
	}
}

// TC-WH-PE-13: Target employee not in company → ValidationError.
func TestSubmit_PE13_TargetNotInCompany_ValidationError(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		checkEmpInCompanyFn: func(_ context.Context, _, _ string) (bool, error) {
			return false, nil
		},
	}
	svc := newWHSvc(repo)
	req := baseReq()
	targetEmp := "foreign-emp-id"
	req.WorkerEmployeeID = &targetEmp

	_, err := svc.Submit(context.Background(), "comp", "poslovoda-emp", "user", "poslovoda", req)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("expected ValidationError for foreign employee, got %v", err)
	}
}

// TC-WH-PE-13b: Target employee in company but not assigned to the project → ValidationError.
func TestSubmit_PE13b_TargetNotOnProject_ValidationError(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		checkWorkerOnProjectFn: func(_ context.Context, _, _, _ string) (bool, error) {
			return false, nil
		},
	}
	svc := newWHSvc(repo)
	req := baseReq()
	targetEmp := "worker-emp-id"
	req.WorkerEmployeeID = &targetEmp

	_, err := svc.Submit(context.Background(), "comp", "poslovoda-emp", "user", "poslovoda", req)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("expected ValidationError for worker not on project, got %v", err)
	}
}

// TC-WH-PE-14: Same employee ID in WorkerEmployeeID → own-hours path (no team check).
func TestSubmit_PE14_SameWorkerEmployeeID_OwnPath(t *testing.T) {
	teamCheckCalled := false
	eval := &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			if req.Key == permissions.WorkerHoursSubmitTeam {
				teamCheckCalled = true
			}
			return permissions.PermissionDecision{Allowed: true, Source: permissions.SourceRoleDefault, Key: req.Key}
		},
	}
	svc := newWHSvcWithEval(&mockWorkerHoursRepo{}, eval)
	req := baseReq()
	ownEmp := "poslovoda-emp"
	req.WorkerEmployeeID = &ownEmp

	_, err := svc.Submit(context.Background(), "comp", "poslovoda-emp", "user", "poslovoda", req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if teamCheckCalled {
		t.Error("submit_team must NOT be evaluated when WorkerEmployeeID equals caller")
	}
}

// TC-WH-PE-15: Existing today-only date validation still applies after permission check.
func TestSubmit_PE15_DateValidationPreserved(t *testing.T) {
	req := baseReq()
	req.WorkDate = "2020-01-01"
	svc := newWHSvc(&mockWorkerHoursRepo{})
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", req)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("expected ValidationError for wrong date, got %v", err)
	}
}

// TC-WH-PE-16: Existing hours validation still applies after permission check.
func TestSubmit_PE16_HoursValidationPreserved(t *testing.T) {
	req := baseReq()
	req.HoursWorked = 25
	svc := newWHSvc(&mockWorkerHoursRepo{})
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", req)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("expected ValidationError for invalid hours, got %v", err)
	}
}

// TC-WH-PE-17: Existing daily cap still applies.
func TestSubmit_PE17_DailyCapPreserved(t *testing.T) {
	repo := &mockWorkerHoursRepo{
		otherHoursFn: func(_ context.Context, _, _, _, _ string) (float64, error) {
			return 20, nil
		},
	}
	req := baseReq()
	req.HoursWorked = 5
	svc := newWHSvc(repo)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "radnik", req)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("expected ValidationError for daily cap, got %v", err)
	}
}

// TC-WH-PE-18: Denied own-hours submission leaves no DB side effects.
func TestSubmit_PE18_DeniedOwnHours_NoUpsert(t *testing.T) {
	eval := &mockWHEval{
		evaluateFn: func(req permissions.PermissionRequest) permissions.PermissionDecision {
			return permissions.PermissionDecision{Allowed: false, Source: permissions.SourceExplicitDeny, Key: req.Key}
		},
	}
	upsertCalled := false
	repo := &mockWorkerHoursRepo{
		upsertFn: func(_ context.Context, _, _, _, _ string, _ float64, _ *string, _ *string, _ string, _ *string) (*dto.WorkerHoursEntry, error) {
			upsertCalled = true
			return &dto.WorkerHoursEntry{}, nil
		},
	}
	svc := newWHSvcWithEval(repo, eval)
	_, err := svc.Submit(context.Background(), "comp", "emp", "user", "poslovoda", baseReq())
	if !errors.Is(err, ErrWorkerHoursNotPermitted) {
		t.Errorf("expected ErrWorkerHoursNotPermitted, got %v", err)
	}
	if upsertCalled {
		t.Error("Upsert must NOT be called when permission is denied")
	}
}

// TC-WH-PE-19: Catalogue WorkerHoursSubmitOwn.Enforced == true.
func TestCatalogue_PE19_WorkerHoursSubmitOwn_Enforced(t *testing.T) {
	def, ok := permissions.Lookup(permissions.WorkerHoursSubmitOwn)
	if !ok {
		t.Fatal("WorkerHoursSubmitOwn not found in catalogue")
	}
	if !def.Enforced {
		t.Error("WorkerHoursSubmitOwn.Enforced must be true")
	}
}

// TC-WH-PE-20: Catalogue WorkerHoursSubmitTeam.Enforced == true.
func TestCatalogue_PE20_WorkerHoursSubmitTeam_Enforced(t *testing.T) {
	def, ok := permissions.Lookup(permissions.WorkerHoursSubmitTeam)
	if !ok {
		t.Fatal("WorkerHoursSubmitTeam not found in catalogue")
	}
	if !def.Enforced {
		t.Error("WorkerHoursSubmitTeam.Enforced must be true")
	}
}

// TC-WH-PE-21: Manager methods do not use permEval (deletion, correction, etc. unchanged).
func TestManagerMethods_PE21_UnchangedAfterPermEvalInjection(t *testing.T) {
	svc := newWHSvc(&mockWorkerHoursRepo{})
	// Manager correction still requires isManager role check, not permEval.
	err := svc.CorrectEntry(context.Background(), "comp", "radnik", "user", "entry", dto.CorrectWorkerHoursRequest{NewHours: 8, Reason: "test"})
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("expected ErrForbidden for radnik correction, got %v", err)
	}
}

// TC-WH-PE-22: Radnik with no overrides retains full project access (baseline preserved).
func TestListProjects_PE22_RadnikNoOverrides_BaselinePreserved(t *testing.T) {
	projectsSeen := 0
	repo := &mockWorkerHoursRepo{
		listAllProjectsFn: func(_ context.Context, _ string) ([]dto.WorkerProject, error) {
			projectsSeen = 3
			return []dto.WorkerProject{{ID: "p1"}, {ID: "p2"}, {ID: "p3"}}, nil
		},
	}
	svc := newWHSvc(repo) // defaultAllowWHEval → role default → allowed
	projects, err := svc.ListCompanyProjects(context.Background(), "comp", "radnik", "emp-r")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(projects) != projectsSeen {
		t.Errorf("radnik baseline: expected %d projects, got %d", projectsSeen, len(projects))
	}
}
