export type PermissionEffect = 'allow' | 'deny'
export type PermissionScope = 'global' | 'project'

// CatalogueEntry matches permissions.Definition — no json tags on the Go struct, so keys are PascalCase.
export interface CatalogueEntry {
  Key: string
  Label: string
  Description: string
  Scope: PermissionScope
  EligibleRoles: string[]
  Ceiling: string
  AllowGrant: boolean
  AllowDeny: boolean
  Enforced: boolean
}

// PermissionOverride matches dto.PermissionOverride (json tags → snake_case).
export interface PermissionOverride {
  id: string
  company_id: string
  employee_id: string
  project_id: string | null
  permission_key: string
  effect: PermissionEffect
  valid_from: string
  valid_until: string | null
  granted_by: string
  granted_by_name: string
  reason: string | null
  created_at: string
  revoked_at: string | null
  revoked_by: string | null
}

// EffectivePermission matches the effectiveEntry struct in handlers/permissions.go.
export interface EffectivePermission {
  key: string
  label: string
  scope: PermissionScope
  allowed: boolean
  source: 'default' | 'explicit_grant' | 'explicit_deny' | 'role'
  override_id?: string
  valid_until?: string
}

export interface CreateOverrideRequest {
  permission_key: string
  effect: PermissionEffect
  project_id?: string
  valid_from?: string
  valid_until?: string
  reason?: string
  replace_expired_id?: string
}

export function canManagePermissions(role: string): boolean {
  return ['direktor', 'inzenjer'].includes(role)
}

export function canBePermissionTarget(role: string): boolean {
  return ['poslovoda', 'radnik'].includes(role)
}
