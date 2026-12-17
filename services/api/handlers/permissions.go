package handlers

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gradiliste/api/appctx"
	"github.com/gradiliste/api/dto"
	"github.com/gradiliste/api/permissions"
	"github.com/gradiliste/api/services"
)

// PermissionHandler serves permission catalogue and override management endpoints.
type PermissionHandler struct {
	svc *services.PermissionManagementService
}

// NewPermissionHandler constructs a PermissionHandler.
func NewPermissionHandler(svc *services.PermissionManagementService) *PermissionHandler {
	return &PermissionHandler{svc: svc}
}

// GetCatalogue GET /api/permissions/catalogue
// All authenticated users may call this endpoint.
func (h *PermissionHandler) GetCatalogue(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"catalogue": h.svc.GetCatalogue()})
}

// ListOverrides GET /api/employees/:id/permissions
func (h *PermissionHandler) ListOverrides(c *gin.Context) {
	u := appctx.GetAuthUser(c)
	employeeID := c.Param("id")

	overrides, err := h.svc.ListActiveOverrides(c.Request.Context(), u.CompanyID, employeeID)
	if err != nil {
		respondPermError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"overrides": overrides, "count": len(overrides)})
}

// EffectivePermissions GET /api/employees/:id/permissions/effective
// Optional query param: project_id (UUID).
func (h *PermissionHandler) EffectivePermissions(c *gin.Context) {
	u := appctx.GetAuthUser(c)
	employeeID := c.Param("id")

	var projectID *string
	if pID := c.Query("project_id"); pID != "" {
		projectID = &pID
	}

	entries, err := h.svc.EffectivePermissions(c.Request.Context(), u.CompanyID, employeeID, projectID)
	if err != nil {
		respondPermError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"effective_permissions": formatEffective(entries)})
}

// GrantOverride POST /api/employees/:id/permissions
func (h *PermissionHandler) GrantOverride(c *gin.Context) {
	u := appctx.GetAuthUser(c)
	employeeID := c.Param("id")

	var req dto.CreateOverrideHTTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request", "details": err.Error()})
		return
	}

	override, err := h.svc.GrantOverride(c.Request.Context(), u.CompanyID, u.UserID, u.EmployeeID, employeeID, req)
	if err != nil {
		respondPermError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"override": override})
}

// RevokeOverride DELETE /api/employees/:id/permissions/:overrideId
func (h *PermissionHandler) RevokeOverride(c *gin.Context) {
	u := appctx.GetAuthUser(c)
	employeeID := c.Param("id")
	overrideID := c.Param("overrideId")

	err := h.svc.RevokeOverride(c.Request.Context(), u.CompanyID, u.UserID, u.EmployeeID, employeeID, overrideID)
	if err != nil {
		respondPermError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListHistory GET /api/employees/:id/permissions/history
func (h *PermissionHandler) ListHistory(c *gin.Context) {
	u := appctx.GetAuthUser(c)
	employeeID := c.Param("id")

	history, err := h.svc.ListHistory(c.Request.Context(), u.CompanyID, employeeID)
	if err != nil {
		respondPermError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"history": history, "count": len(history)})
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// effectiveEntry is the JSON representation of an evaluated permission.
type effectiveEntry struct {
	Key        string     `json:"key"`
	Label      string     `json:"label"`
	Scope      string     `json:"scope"`
	Allowed    bool       `json:"allowed"`
	Source     string     `json:"source"`
	OverrideID *string    `json:"override_id,omitempty"`
	ValidUntil *time.Time `json:"valid_until,omitempty"`
}

func formatEffective(entries []permissions.EffectivePermissionEntry) []effectiveEntry {
	out := make([]effectiveEntry, len(entries))
	for i, e := range entries {
		out[i] = effectiveEntry{
			Key:        e.Definition.Key,
			Label:      e.Definition.Label,
			Scope:      string(e.Definition.Scope),
			Allowed:    e.Decision.Allowed,
			Source:     string(e.Decision.Source),
			OverrideID: e.Decision.MatchedOverrideID,
			ValidUntil: e.Decision.ValidUntil,
		}
	}
	return out
}

// respondPermError maps permission service errors to appropriate HTTP responses.
func respondPermError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, services.ErrPermSelf):
		c.JSON(http.StatusForbidden, gin.H{"error": "cannot modify your own permissions", "error_code": "self_modify"})
	case errors.Is(err, services.ErrPermTargetInactive):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "target employee is inactive", "error_code": "target_inactive"})
	case errors.Is(err, services.ErrPermProtectedRole):
		c.JSON(http.StatusForbidden, gin.H{"error": "cannot manage permissions for this role", "error_code": "protected_role"})
	case errors.Is(err, services.ErrPermNotGrantable):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "permission key does not allow grant overrides", "error_code": "not_grantable"})
	case errors.Is(err, services.ErrPermNotDeniable):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "permission key does not allow deny overrides", "error_code": "not_deniable"})
	case errors.Is(err, services.ErrPermRoleCeiling):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "permission ceiling exceeded for target role", "error_code": "role_ceiling"})
	case errors.Is(err, services.ErrPermConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "active or scheduled override already exists", "error_code": "conflict"})
	case errors.Is(err, services.ErrPermAlreadyRevoked):
		c.JSON(http.StatusConflict, gin.H{"error": "override is already revoked", "error_code": "already_revoked"})
	case errors.Is(err, services.ErrPermProjectInactive):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "project is not active", "error_code": "project_inactive"})
	case errors.Is(err, services.ErrPermProjectNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "project not found", "error_code": "project_not_found"})
	default:
		if ve := services.AsValidationError(err); ve != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": ve.Message})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
