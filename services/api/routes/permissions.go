package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/gradiliste/api/handlers"
)

// RegisterPermissionRoutes mounts permission catalogue and override management
// endpoints. authRequired and requireRoles are passed from package main to
// avoid import cycles.
func RegisterPermissionRoutes(
	api *gin.RouterGroup,
	h *handlers.PermissionHandler,
	authRequired gin.HandlerFunc,
	requireRoles func(roles ...string) gin.HandlerFunc,
) {
	manageRoles := requireRoles("direktor", "inzenjer")

	// Catalogue is readable by all authenticated users.
	api.GET("/permissions/catalogue", authRequired, h.GetCatalogue)

	// Per-employee permission management; direktor and inzenjer only.
	empPerms := api.Group("/employees/:id/permissions", authRequired, manageRoles)
	{
		empPerms.GET("", h.ListOverrides)
		empPerms.GET("/effective", h.EffectivePermissions)
		empPerms.POST("", h.GrantOverride)
		empPerms.DELETE("/:overrideId", h.RevokeOverride)
		empPerms.GET("/history", h.ListHistory)
	}
}
