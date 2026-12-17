package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"strings"
	"time"

	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/repositories"
)

var (
	ErrPurchaseNotFound     = errors.New("purchase not found")
	ErrReceiptNotFound      = errors.New("receipt not found")
	ErrProjectNotActive     = errors.New("project not found or not active")
	ErrProjectNotAssigned   = errors.New("project is not assigned to you")
	ErrProjectNotPermitted  = errors.New("not permitted to submit purchases for this project")
	ErrNoItems              = errors.New("purchase must contain at least one item")
	ErrInvalidItem          = errors.New("invalid item: quantity must be positive and unit required")
	ErrMaterialNotInProject = errors.New("one or more materials do not belong to the selected project")
)

const (
	defaultPerPage = 25
	maxPerPage     = 100
)

// materialPurchasesRepo is the repository interface used by MaterialPurchasesService.
// Defining it here (rather than in repositories/) follows Go's "accept interfaces,
// return structs" convention and keeps the service testable without a live database.
type materialPurchasesRepo interface {
	GetAllActiveProjects(ctx context.Context, companyID string) ([]dto.PurchaseFormProject, error)
	GetFormProjects(ctx context.Context, companyID, role, employeeID string) ([]dto.PurchaseFormProject, error)
	GetFormMaterials(ctx context.Context, companyID, projectID string) ([]dto.PurchaseFormMaterial, error)
	GetActiveProject(ctx context.Context, companyID, projectID string) (string, error)
	IsProjectAssigned(ctx context.Context, companyID, projectID, employeeID string) (bool, error)
	ValidateMaterials(ctx context.Context, companyID, projectID string, materialIDs []string) (map[string]string, error)
	Create(ctx context.Context, p repositories.CreatePurchaseParams) (string, error)
	Count(ctx context.Context, companyID string, f dto.PurchaseFilter) (int, error)
	List(ctx context.Context, companyID string, f dto.PurchaseFilter, limit, offset int) ([]dto.PurchaseListItem, error)
	GetByID(ctx context.Context, companyID, id string) (*dto.PurchaseDetail, error)
	GetFileKey(ctx context.Context, companyID, id string) (fileKey, origFilename string, err error)
	Update(ctx context.Context, p repositories.UpdatePurchaseParams) error
}

type MaterialPurchasesService struct {
	repo     materialPurchasesRepo
	audit    *repositories.AuditRepository
	storage  StorageService
	permEval permissions.PermissionEvaluator
}

func NewMaterialPurchasesService(
	repo materialPurchasesRepo,
	audit *repositories.AuditRepository,
	storage StorageService,
	permEval permissions.PermissionEvaluator,
) *MaterialPurchasesService {
	return &MaterialPurchasesService{repo: repo, audit: audit, storage: storage, permEval: permEval}
}

// ── Form data ─────────────────────────────────────────────────────────────────

func (s *MaterialPurchasesService) GetFormData(ctx context.Context, companyID, role, employeeID, projectID string) (*dto.PurchaseFormDataResponse, error) {
	// Fetch ALL active company projects. Filtering by assignment before evaluation
	// would exclude projects reachable only via an explicit grant override.
	allProjects, err := s.repo.GetAllActiveProjects(ctx, companyID)
	if err != nil {
		return nil, fmt.Errorf("get all active projects: %w", err)
	}

	// Evaluate the employee's effective permission across all candidate projects in
	// a single batch (one override query + one assignment query for poslovoda).
	projectIDs := make([]string, len(allProjects))
	for i, p := range allProjects {
		projectIDs[i] = p.ID
	}
	actor := permissions.ActorFromAuth(employeeID, companyID, role)
	decisions := s.permEval.EvaluateBatch(ctx, actor, permissions.MaterialPurchaseCreate, projectIDs)

	projects := make([]dto.PurchaseFormProject, 0)
	for _, p := range allProjects {
		if dec, ok := decisions[p.ID]; ok && dec.Allowed {
			projects = append(projects, p)
		}
	}

	// If a project was selected, re-evaluate for that specific project to block
	// direct URL/API access to form data for projects the caller cannot create
	// purchases on (e.g. a permission revoked after the dropdown was loaded).
	var materials []dto.PurchaseFormMaterial
	if projectID != "" {
		pidRef := projectID
		dec := s.permEval.Evaluate(ctx, permissions.PermissionRequest{
			Actor:     actor,
			Key:       permissions.MaterialPurchaseCreate,
			ProjectID: &pidRef,
		})
		if !dec.Allowed {
			return nil, ErrForbidden
		}
		materials, err = s.repo.GetFormMaterials(ctx, companyID, projectID)
		if err != nil {
			return nil, fmt.Errorf("get form materials: %w", err)
		}
	}
	if materials == nil {
		materials = []dto.PurchaseFormMaterial{}
	}

	return &dto.PurchaseFormDataResponse{
		Projects:  projects,
		Materials: materials,
	}, nil
}

// ── List ──────────────────────────────────────────────────────────────────────

func (s *MaterialPurchasesService) List(ctx context.Context, companyID, role, employeeID string, f dto.PurchaseFilter, page, perPage int) (*dto.PurchaseListResponse, error) {
	// Poslovoda: restrict to own purchases only
	if role == "poslovoda" {
		f.BuyerID = &employeeID
	}

	page, perPage = clampPage(page, perPage)
	limit := perPage
	offset := (page - 1) * perPage

	total, err := s.repo.Count(ctx, companyID, f)
	if err != nil {
		return nil, fmt.Errorf("count purchases: %w", err)
	}

	data, err := s.repo.List(ctx, companyID, f, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list purchases: %w", err)
	}

	totalPages := 1
	if perPage > 0 && total > 0 {
		totalPages = (total + perPage - 1) / perPage
	}

	return &dto.PurchaseListResponse{
		Data: data,
		Pagination: dto.PurchasePagination{
			Page:       page,
			PerPage:    perPage,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

// ── Detail ────────────────────────────────────────────────────────────────────

func (s *MaterialPurchasesService) GetByID(ctx context.Context, companyID, role, employeeID, id string) (*dto.PurchaseDetail, error) {
	d, err := s.repo.GetByID(ctx, companyID, id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, ErrPurchaseNotFound
	}
	// Poslovoda may only see own purchases
	if role == "poslovoda" && d.Buyer.ID != employeeID {
		return nil, ErrForbidden
	}
	return d, nil
}

// ── Receipt ───────────────────────────────────────────────────────────────────

func (s *MaterialPurchasesService) GetReceipt(ctx context.Context, companyID, role, employeeID, id string) (reader io.ReadCloser, contentType, originalFilename string, err error) {
	fileKey, origName, err := s.repo.GetFileKey(ctx, companyID, id)
	if err != nil {
		return nil, "", "", err
	}
	if fileKey == "" {
		// Check if purchase exists at all
		d, err := s.repo.GetByID(ctx, companyID, id)
		if err != nil {
			return nil, "", "", err
		}
		if d == nil {
			return nil, "", "", ErrPurchaseNotFound
		}
		if role == "poslovoda" && d.Buyer.ID != employeeID {
			return nil, "", "", ErrForbidden
		}
		return nil, "", "", ErrReceiptNotFound
	}

	// Permission check
	d, err := s.repo.GetByID(ctx, companyID, id)
	if err != nil {
		return nil, "", "", err
	}
	if d == nil {
		return nil, "", "", ErrPurchaseNotFound
	}
	if role == "poslovoda" && d.Buyer.ID != employeeID {
		return nil, "", "", ErrForbidden
	}

	r, ct, err := s.storage.ReadReceiptFile(ctx, fileKey)
	if err != nil {
		return nil, "", "", fmt.Errorf("read receipt file: %w", err)
	}
	return r, ct, origName, nil
}

// ── Create ────────────────────────────────────────────────────────────────────

func (s *MaterialPurchasesService) Create(
	ctx context.Context,
	companyID, role, employeeID, userID string,
	projectID, itemsJSON, notesStr, purchasedAtStr string,
	receiptFile multipart.File,
	receiptHeader *multipart.FileHeader,
) (string, error) {
	// ── Parse & validate inputs ───────────────────────────────────────────────

	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return "", fmt.Errorf("project_id is required")
	}

	var items []dto.CreatePurchaseItemRequest
	if err := json.Unmarshal([]byte(itemsJSON), &items); err != nil {
		return "", fmt.Errorf("invalid items JSON: %w", err)
	}
	if len(items) == 0 {
		return "", ErrNoItems
	}
	for _, item := range items {
		if item.Quantity <= 0 || strings.TrimSpace(item.Unit) == "" || strings.TrimSpace(item.ProjectMaterialID) == "" {
			return "", ErrInvalidItem
		}
	}

	var purchasedAt time.Time
	if purchasedAtStr != "" {
		t, err := time.Parse("2006-01-02", purchasedAtStr)
		if err != nil {
			t, err = time.Parse(time.RFC3339, purchasedAtStr)
			if err != nil {
				return "", fmt.Errorf("invalid purchased_at: use YYYY-MM-DD or ISO 8601")
			}
		}
		purchasedAt = t
	} else {
		purchasedAt = time.Now()
	}

	var notes *string
	if n := strings.TrimSpace(notesStr); n != "" {
		notes = &n
	}

	// ── Validate receipt file ──────────────────────────────────────────────────
	if receiptHeader != nil {
		if err := ValidateReceiptFile(receiptHeader); err != nil {
			return "", err
		}
	}

	// ── Validate project ──────────────────────────────────────────────────────
	projectName, err := s.repo.GetActiveProject(ctx, companyID, projectID)
	if err != nil {
		return "", err
	}
	if projectName == "" {
		return "", ErrProjectNotActive
	}

	// Evaluate permission at submission time — do not rely on the project appearing
	// in the dropdown as proof of authorization. This catches revocations and
	// expirations that occurred after the form was loaded (retries, offline queues).
	{
		pidRef := projectID
		actor := permissions.ActorFromAuth(employeeID, companyID, role)
		dec := s.permEval.Evaluate(ctx, permissions.PermissionRequest{
			Actor:     actor,
			Key:       permissions.MaterialPurchaseCreate,
			ProjectID: &pidRef,
		})
		if !dec.Allowed {
			return "", ErrProjectNotPermitted
		}
	}

	// ── Validate materials ────────────────────────────────────────────────────
	materialIDs := make([]string, len(items))
	for i, item := range items {
		materialIDs[i] = item.ProjectMaterialID
	}
	validMaterials, err := s.repo.ValidateMaterials(ctx, companyID, projectID, materialIDs)
	if err != nil {
		return "", err
	}
	for _, item := range items {
		if _, ok := validMaterials[item.ProjectMaterialID]; !ok {
			return "", ErrMaterialNotInProject
		}
	}

	// ── Save receipt file (before DB transaction) ─────────────────────────────
	var fileKey, origFilename *string
	if receiptFile != nil && receiptHeader != nil {
		key, name, err := s.storage.SaveReceiptFile(ctx, receiptFile, receiptHeader, companyID, projectID)
		if err != nil {
			return "", fmt.Errorf("save receipt file: %w", err)
		}
		fileKey = &key
		origFilename = &name
	}

	// ── DB transaction ────────────────────────────────────────────────────────
	params := repositories.CreatePurchaseParams{
		CompanyID:    companyID,
		ProjectID:    projectID,
		BuyerID:      employeeID,
		UserID:       userID,
		PurchasedAt:  purchasedAt,
		Notes:        notes,
		FileKey:      fileKey,
		OrigFilename: origFilename,
		Items:        items,
	}

	sessionID, err := s.repo.Create(ctx, params)
	if err != nil {
		// Clean up file if transaction failed
		if fileKey != nil {
			if cleanErr := s.storage.DeleteReceiptFile(ctx, *fileKey); cleanErr != nil {
				log.Printf("[material_purchases] failed to cleanup receipt file %s after tx error: %v", *fileKey, cleanErr)
			}
		}
		return "", fmt.Errorf("create purchase: %w", err)
	}

	// ── Audit log ─────────────────────────────────────────────────────────────
	if s.audit != nil {
		newData := map[string]interface{}{
			"session_id":   sessionID,
			"project_id":   projectID,
			"project_name": projectName,
			"buyer_id":     employeeID,
			"items_count":  len(items),
			"purchased_at": purchasedAt,
			"has_receipt":  fileKey != nil,
		}
		s.audit.Log(ctx, repositories.AuditParams{
			CompanyID:  companyID,
			UserID:     &userID,
			EmployeeID: &employeeID,
			Action:     "material_purchase.create",
			EntityType: "material_purchase_sessions",
			EntityID:   &sessionID,
			NewData:    newData,
		})
	}

	return sessionID, nil
}

// ── Update ────────────────────────────────────────────────────────────────────

// Update corrects an existing purchase session's items and metadata.
// Only direktor and inzenjer may call this; the route middleware enforces it,
// and this method double-checks to prevent escalation through direct service calls.
// The project and buyer are never changed; only items, notes, and purchased_at.
func (s *MaterialPurchasesService) Update(
	ctx context.Context,
	companyID, role, employeeID, userID, sessionID string,
	req dto.UpdatePurchaseRequest,
) (*dto.PurchaseDetail, error) {
	if role != "direktor" && role != "inzenjer" {
		return nil, ErrForbidden
	}

	// Load existing session to confirm ownership and get the project ID for material validation.
	existing, err := s.repo.GetByID(ctx, companyID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("fetch purchase: %w", err)
	}
	if existing == nil {
		return nil, ErrPurchaseNotFound
	}

	// Validate replacement items.
	if len(req.Items) == 0 {
		return nil, &ValidationError{Message: "Upis mora sadržavati najmanje jednu stavku materijala"}
	}
	for _, item := range req.Items {
		if strings.TrimSpace(item.ProjectMaterialID) == "" || item.Quantity <= 0 || strings.TrimSpace(item.Unit) == "" {
			return nil, &ValidationError{Message: "Sve stavke moraju imati odabrani materijal, pozitivnu količinu i mjeru"}
		}
	}

	// Validate that every replacement material belongs to the same project and is active.
	materialIDs := make([]string, len(req.Items))
	for i, item := range req.Items {
		materialIDs[i] = item.ProjectMaterialID
	}
	validMats, err := s.repo.ValidateMaterials(ctx, companyID, existing.Project.ID, materialIDs)
	if err != nil {
		return nil, fmt.Errorf("validate materials: %w", err)
	}
	for _, item := range req.Items {
		if _, ok := validMats[item.ProjectMaterialID]; !ok {
			return nil, &ValidationError{Message: "Jedan ili više materijala ne pripada projektu ovog upisa ili je neaktivan"}
		}
	}
	// Enrich items with the authoritative unit from the DB.
	for i, item := range req.Items {
		req.Items[i].Unit = validMats[item.ProjectMaterialID]
		_ = item // suppress unused warning
	}

	// Parse purchased_at.
	if strings.TrimSpace(req.PurchasedAt) == "" {
		return nil, &ValidationError{Message: "Datum kupnje je obavezan"}
	}
	purchasedAt, err := time.Parse("2006-01-02", strings.TrimSpace(req.PurchasedAt))
	if err != nil {
		return nil, &ValidationError{Message: "Neispravan format datuma kupnje (očekivano: YYYY-MM-DD)"}
	}

	var notes *string
	if req.Notes != nil {
		if n := strings.TrimSpace(*req.Notes); n != "" {
			notes = &n
		}
	}

	// Record old state for audit before the transaction modifies anything.
	oldData := map[string]interface{}{
		"items_count":  len(existing.Items),
		"purchased_at": existing.PurchasedAt,
		"notes":        existing.Notes,
	}

	params := repositories.UpdatePurchaseParams{
		CompanyID:   companyID,
		SessionID:   sessionID,
		PurchasedAt: purchasedAt,
		Notes:       notes,
		NewItems:    req.Items,
	}
	if err := s.repo.Update(ctx, params); err != nil {
		if errors.Is(err, repositories.ErrNotFound) {
			return nil, ErrPurchaseNotFound
		}
		var invErr *repositories.InventoryConflictError
		if errors.As(err, &invErr) {
			return nil, &ValidationError{Message: invErr.Message}
		}
		return nil, fmt.Errorf("update purchase: %w", err)
	}

	// Fetch the fresh detail to return and for audit new_data.
	updated, err := s.repo.GetByID(ctx, companyID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("reload purchase after update: %w", err)
	}
	if updated == nil {
		return nil, ErrPurchaseNotFound
	}

	if s.audit != nil {
		newData := map[string]interface{}{
			"items_count":  len(updated.Items),
			"purchased_at": updated.PurchasedAt,
			"notes":        updated.Notes,
		}
		s.audit.Log(ctx, repositories.AuditParams{
			CompanyID:  companyID,
			UserID:     &userID,
			EmployeeID: &employeeID,
			Action:     "material_purchase.update",
			EntityType: "material_purchase_sessions",
			EntityID:   &sessionID,
			OldData:    oldData,
			NewData:    newData,
		})
	}

	return updated, nil
}

func clampPage(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = defaultPerPage
	}
	if perPage > maxPerPage {
		perPage = maxPerPage
	}
	return page, perPage
}
