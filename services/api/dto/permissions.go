package dto

import "time"

// PermissionOverride is the read model for a single override row.
type PermissionOverride struct {
	ID            string     `json:"id"`
	CompanyID     string     `json:"company_id"`
	EmployeeID    string     `json:"employee_id"`
	ProjectID     *string    `json:"project_id"`
	PermissionKey string     `json:"permission_key"`
	Effect        string     `json:"effect"`
	ValidFrom     time.Time  `json:"valid_from"`
	ValidUntil    *time.Time `json:"valid_until"`
	GrantedBy     string     `json:"granted_by"`
	GrantedByName string     `json:"granted_by_name"` // first + last name of the granting user's employee record
	Reason        *string    `json:"reason"`
	CreatedAt     time.Time  `json:"created_at"`
	RevokedAt     *time.Time `json:"revoked_at"`
	RevokedBy     *string    `json:"revoked_by"`
}

// IsActive reports whether the override is currently in effect.
func (o PermissionOverride) IsActive(now time.Time) bool {
	if o.RevokedAt != nil {
		return false
	}
	if o.ValidFrom.After(now) {
		return false
	}
	if o.ValidUntil != nil && !o.ValidUntil.After(now) {
		return false
	}
	return true
}

// CreatePermissionOverrideRequest is the write model for creating an override.
type CreatePermissionOverrideRequest struct {
	EmployeeID    string     `json:"employee_id"    binding:"required"`
	ProjectID     *string    `json:"project_id"`
	PermissionKey string     `json:"permission_key" binding:"required"`
	Effect        string     `json:"effect"         binding:"required"`
	ValidFrom     *time.Time `json:"valid_from"`  // nil → now()
	ValidUntil    *time.Time `json:"valid_until"` // nil → permanent
	Reason        *string    `json:"reason"`
}

// RevokePermissionOverrideRequest carries the revoker's identity.
type RevokePermissionOverrideRequest struct {
	RevokedByUserID string `json:"revoked_by"` // set from JWT, not body
}

// CreateOverrideHTTPRequest is the request body for POST /api/employees/:id/permissions.
// The target employee ID is taken from the URL path, not this struct.
type CreateOverrideHTTPRequest struct {
	PermissionKey    string     `json:"permission_key"     binding:"required"`
	Effect           string     `json:"effect"             binding:"required"`
	ProjectID        *string    `json:"project_id"`
	ValidFrom        *time.Time `json:"valid_from"`
	ValidUntil       *time.Time `json:"valid_until"`
	Reason           *string    `json:"reason"`
	ReplaceExpiredID *string    `json:"replace_expired_id"` // when replacing an expired override
}

// ProjectAssignmentRef is a minimal assignment record used by the permission
// evaluator. It carries only what the evaluator needs to avoid importing
// the full repositories package.
type ProjectAssignmentRef struct {
	ProjectID     string
	RoleOnProject string // "poslovoda", "worker", "engineer" — values from project_assignments
}
