package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
)

var ErrWorkerHoursNotPermitted = errors.New("not permitted to submit worker hours for this project")

// DeleteEntry removes a project-based worker-hours entry.
// Only direktor and inženjer may call this. Management-hours entries (project_id IS NULL)
// cannot be deleted through this method — the repo returns ErrWorkerHoursNotFound for them.
func (s *WorkerHoursService) DeleteEntry(ctx context.Context, companyID, callerRole, callerUserID, callerEmpID, entryID string) error {
	if !s.isManager(callerRole) {
		return ErrForbidden
	}
	deleted, err := s.repo.DeleteEntry(ctx, companyID, entryID)
	if err != nil {
		return err
	}
	go s.auditRepo.Log(context.Background(), repositories.AuditParams{
		CompanyID:  companyID,
		UserID:     &callerUserID,
		EmployeeID: nilIfEmpty(callerEmpID),
		Action:     "worker_hours.delete",
		EntityType: "worker_hours",
		EntityID:   &entryID,
		OldData: map[string]interface{}{
			"worker_id":    deleted.WorkerID,
			"worker_name":  deleted.WorkerName,
			"project_id":   deleted.ProjectID,
			"work_date":    deleted.WorkDate,
			"hours_worked": deleted.HoursWorked,
			"notes":        deleted.Notes,
		},
	})
	return nil
}

// workerHoursRepoIface is the repository surface used by WorkerHoursService.
type workerHoursRepoIface interface {
	ListCompanyActiveProjects(ctx context.Context, companyID string) ([]dto.WorkerProject, error)
	GetProjectStatus(ctx context.Context, companyID, projectID string) (string, error)
	GetOtherProjectsHoursForDate(ctx context.Context, companyID, workerEmpID, projectID, workDate string) (float64, error)
	Upsert(ctx context.Context, companyID, workerEmpID, projectID, workDate string, hoursWorked float64, notes, workDescription *string, submittedByUserID string, clientSubmissionID *string) (*dto.WorkerHoursEntry, error)
	ListForWorkerDate(ctx context.Context, companyID, workerEmpID, workDate string) ([]dto.WorkerHoursEntry, error)
	ListBeforeDate(ctx context.Context, companyID, workerEmpID, beforeDate string) ([]dto.WorkerHoursEntry, error)
	CheckEmployeeInCompany(ctx context.Context, companyID, employeeID string) (bool, error)
	CheckWorkerOnProject(ctx context.Context, companyID, projectID, employeeID string) (bool, error)

	// Manager methods
	ListForManager(ctx context.Context, companyID, projectID, workDate string) ([]dto.ManagerWorkerHoursEntry, error)
	GetByID(ctx context.Context, companyID, entryID string) (*dto.WorkerHoursDetail, error)
	CorrectHours(ctx context.Context, companyID, entryID string, newHours float64, reason, changedByUserID string) error
	AddComment(ctx context.Context, companyID, entryID, authorUserID, text string) (*dto.WorkerHoursComment, error)
	DeleteEntry(ctx context.Context, companyID, entryID string) (*repositories.WorkerHoursForDelete, error)
}

type WorkerHoursService struct {
	repo      workerHoursRepoIface
	auditRepo auditLogRepoIface
	permEval  permissions.PermissionEvaluator
}

func NewWorkerHoursService(repo workerHoursRepoIface, auditRepo auditLogRepoIface, permEval permissions.PermissionEvaluator) *WorkerHoursService {
	return &WorkerHoursService{repo: repo, auditRepo: auditRepo, permEval: permEval}
}

// ListCompanyProjects returns active projects available to the caller for own-hours submission.
// An explicit denial on worker_hours.submit_own returns an empty list rather than an error,
// so the form shows "no projects" and blocks further submission naturally.
func (s *WorkerHoursService) ListCompanyProjects(ctx context.Context, companyID, callerRole, callerEmpID string) ([]dto.WorkerProject, error) {
	switch callerRole {
	case "radnik", "poslovoda":
	default:
		return nil, ErrForbidden
	}

	dec := s.permEval.Evaluate(ctx, permissions.PermissionRequest{
		Actor: permissions.ActorFromAuth(callerEmpID, companyID, callerRole),
		Key:   permissions.WorkerHoursSubmitOwn,
	})
	if dec.Source == permissions.SourceRepositoryError {
		return nil, fmt.Errorf("list worker hours projects: permission evaluator error")
	}
	if !dec.Allowed {
		return []dto.WorkerProject{}, nil
	}

	return s.repo.ListCompanyActiveProjects(ctx, companyID)
}

// ListForDate returns the employee's hour entries for a given date.
// If date is empty, today (Europe/Zagreb) is used.
func (s *WorkerHoursService) ListForDate(ctx context.Context, companyID, workerEmpID, date string) ([]dto.WorkerHoursEntry, error) {
	if date == "" {
		loc, _ := time.LoadLocation("Europe/Zagreb")
		date = time.Now().In(loc).Format("2006-01-02")
	}
	return s.repo.ListForWorkerDate(ctx, companyID, workerEmpID, date)
}

// ListHistory returns the employee's hour entries for all days strictly before
// today (Europe/Zagreb), newest date first.
func (s *WorkerHoursService) ListHistory(ctx context.Context, companyID, workerEmpID string) ([]dto.WorkerHoursEntry, error) {
	loc, _ := time.LoadLocation("Europe/Zagreb")
	today := time.Now().In(loc).Format("2006-01-02")
	return s.repo.ListBeforeDate(ctx, companyID, workerEmpID, today)
}

// Submit validates and upserts worker hours for today.
//
// Own-hours path (default): caller submits their own hours; worker_hours.submit_own is
// evaluated globally (ScopeGlobal) — an explicit denial blocks the entire operation.
//
// Team-hours path: triggered when req.WorkerEmployeeID is set to a different employee ID.
// Caller must be poslovoda; worker_hours.submit_team is evaluated per-project (ScopeProject).
// The target worker must be an active member of the same company.
func (s *WorkerHoursService) Submit(ctx context.Context, companyID, callerEmpID, callerUserID, callerRole string, req dto.SubmitWorkerHoursRequest) (*dto.WorkerHoursEntry, error) {
	switch callerRole {
	case "radnik", "poslovoda":
	default:
		return nil, ErrForbidden
	}

	// Resolve target employee and permission key.
	targetEmpID := callerEmpID
	isTeamSubmission := req.WorkerEmployeeID != nil && *req.WorkerEmployeeID != callerEmpID

	if isTeamSubmission {
		// Team-hours: only poslovoda may submit on behalf of another worker.
		if callerRole != "poslovoda" {
			return nil, ErrForbidden
		}
		projID := req.ProjectID
		dec := s.permEval.Evaluate(ctx, permissions.PermissionRequest{
			Actor:     permissions.ActorFromAuth(callerEmpID, companyID, callerRole),
			Key:       permissions.WorkerHoursSubmitTeam,
			ProjectID: &projID,
		})
		if !dec.Allowed {
			return nil, ErrWorkerHoursNotPermitted
		}
		// Company isolation: target worker must be active in the same company.
		inCompany, err := s.repo.CheckEmployeeInCompany(ctx, companyID, *req.WorkerEmployeeID)
		if err != nil {
			return nil, fmt.Errorf("submit worker hours: %w", err)
		}
		if !inCompany {
			return nil, validationErr("Zaposlenik nije pronađen u ovoj kompaniji")
		}
		// Supervision scope: target worker must be assigned to the same project.
		onProject, err := s.repo.CheckWorkerOnProject(ctx, companyID, req.ProjectID, *req.WorkerEmployeeID)
		if err != nil {
			return nil, fmt.Errorf("submit worker hours: %w", err)
		}
		if !onProject {
			return nil, validationErr("Zaposlenik nije dodijeljen na ovaj projekt")
		}
		targetEmpID = *req.WorkerEmployeeID
	} else {
		// Own-hours: worker_hours.submit_own (ScopeGlobal).
		dec := s.permEval.Evaluate(ctx, permissions.PermissionRequest{
			Actor: permissions.ActorFromAuth(callerEmpID, companyID, callerRole),
			Key:   permissions.WorkerHoursSubmitOwn,
		})
		if !dec.Allowed {
			return nil, ErrWorkerHoursNotPermitted
		}
	}

	// Enforce today-only in Europe/Zagreb timezone.
	loc, _ := time.LoadLocation("Europe/Zagreb")
	today := time.Now().In(loc).Format("2006-01-02")
	if req.WorkDate != today {
		return nil, validationErr(fmt.Sprintf("Sati se mogu unositi samo za današnji datum (%s)", today))
	}

	if req.HoursWorked < 0 || req.HoursWorked > 24 {
		return nil, validationErr("Broj sati mora biti između 0 i 24")
	}

	// Validate project belongs to company and is active.
	status, err := s.repo.GetProjectStatus(ctx, companyID, req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("submit worker hours: %w", err)
	}
	if status == "" {
		return nil, validationErr("Projekt nije pronađen")
	}
	if status != "active" {
		return nil, validationErr("Sati se mogu unositi samo za aktivne projekte")
	}

	// Enforce daily total ≤ 24 across all projects for the target worker.
	otherHours, err := s.repo.GetOtherProjectsHoursForDate(ctx, companyID, targetEmpID, req.ProjectID, req.WorkDate)
	if err != nil {
		return nil, fmt.Errorf("submit worker hours: %w", err)
	}
	if otherHours+req.HoursWorked > 24 {
		return nil, validationErr(fmt.Sprintf("Ukupni sati za danas bi premašili 24 sata (već upisano: %.1f h na ostalim projektima)", otherHours))
	}

	entry, err := s.repo.Upsert(ctx, companyID, targetEmpID, req.ProjectID, req.WorkDate, req.HoursWorked, req.Notes, req.WorkDescription, callerUserID, req.ClientSubmissionID)
	if errors.Is(err, repositories.ErrSubmissionConflict) {
		return nil, ErrSubmissionConflict
	}
	return entry, err
}

// ── Manager methods ───────────────────────────────────────────────────────────

func (s *WorkerHoursService) isManager(role string) bool {
	return role == "direktor" || role == "inzenjer"
}

// ListManagerEntries returns all worker-hours entries visible to a manager.
// projectID and workDate are optional filters (empty string = no filter).
func (s *WorkerHoursService) ListManagerEntries(ctx context.Context, companyID, callerRole, projectID, workDate string) ([]dto.ManagerWorkerHoursEntry, error) {
	if !s.isManager(callerRole) {
		return nil, ErrForbidden
	}
	return s.repo.ListForManager(ctx, companyID, projectID, workDate)
}

// GetDetail returns the full entry detail including revision history and comments.
func (s *WorkerHoursService) GetDetail(ctx context.Context, companyID, callerRole, entryID string) (*dto.WorkerHoursDetail, error) {
	if !s.isManager(callerRole) {
		return nil, ErrForbidden
	}
	return s.repo.GetByID(ctx, companyID, entryID)
}

// CorrectEntry validates and applies a manager correction to worker hours.
// The correction is recorded in the revisions table within a single transaction.
func (s *WorkerHoursService) CorrectEntry(ctx context.Context, companyID, callerRole, callerUserID, entryID string, req dto.CorrectWorkerHoursRequest) error {
	if !s.isManager(callerRole) {
		return ErrForbidden
	}
	if req.NewHours < 0 || req.NewHours > 24 {
		return validationErr("Ispravljeni broj sati mora biti između 0 i 24")
	}
	if req.Reason == "" {
		return validationErr("Razlog ispravka je obavezan")
	}
	return s.repo.CorrectHours(ctx, companyID, entryID, req.NewHours, req.Reason, callerUserID)
}

// AddComment adds a private internal comment on a worker-hours entry.
// Comments are only visible to direktor and inženjer.
func (s *WorkerHoursService) AddComment(ctx context.Context, companyID, callerRole, callerUserID, entryID, text string) (*dto.WorkerHoursComment, error) {
	if !s.isManager(callerRole) {
		return nil, ErrForbidden
	}
	if text == "" {
		return nil, validationErr("Komentar ne smije biti prazan")
	}
	return s.repo.AddComment(ctx, companyID, entryID, callerUserID, text)
}
