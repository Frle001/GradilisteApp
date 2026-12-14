package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/gradiliste/api/handlers"
)

// RegisterEmployeeRoutes mounts all employee and asset endpoints on the given router group.
// authRequired and requireRoles are passed from package main to avoid import cycles.
func RegisterEmployeeRoutes(
	api *gin.RouterGroup,
	h *handlers.EmployeeHandler,
	authRequired gin.HandlerFunc,
	requireRoles func(roles ...string) gin.HandlerFunc,
) {
	manageRoles := requireRoles("direktor", "inzenjer", "administracija")
	resetRoles := requireRoles("direktor", "inzenjer")
	direktorOnly := requireRoles("direktor")

	// readRoles: roles that may read the full employee directory (name, role, email, phone, supervisor).
	// Radnik is intentionally excluded — they should use /employees/selector for operational use.
	readRoles := requireRoles("direktor", "inzenjer", "administracija", "poslovoda")

	employees := api.Group("/employees", authRequired)
	{
		// Selector: minimal fields (id, first_name, last_name, role) for operational dropdowns.
		// All authenticated roles may access this — no PII fields are returned.
		employees.GET("/selector", h.Selector)

		employees.GET("", readRoles, h.List)
		employees.GET("/:id", readRoles, h.GetByID)
		employees.POST("", manageRoles, h.Create)
		employees.PUT("/:id", manageRoles, h.Update)
		employees.PATCH("/:id/deactivate", manageRoles, h.Deactivate)
		employees.PATCH("/:id/activate", manageRoles, h.Activate)
		employees.PATCH("/:id/reset-password", resetRoles, h.ResetPassword)
		employees.DELETE("/:id", direktorOnly, h.HardDelete)

		employees.GET("/:id/assets", readRoles, h.ListAssets)
		employees.POST("/:id/assets", manageRoles, h.CreateAsset)
		employees.PUT("/:id/assets/:asset_id", manageRoles, h.UpdateAsset)
		employees.PATCH("/:id/assets/:asset_id/deactivate", manageRoles, h.DeactivateAsset)
	}
}
