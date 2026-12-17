import apiClient from '@/lib/api-client'
import type {
  CatalogueEntry,
  PermissionOverride,
  EffectivePermission,
  CreateOverrideRequest,
} from '@/lib/types/permissions'

export async function fetchCatalogue(): Promise<CatalogueEntry[]> {
  const res = await apiClient.get<{ catalogue: CatalogueEntry[] }>('/permissions/catalogue')
  return res.data.catalogue ?? []
}

export async function fetchOverrides(employeeId: string): Promise<PermissionOverride[]> {
  const res = await apiClient.get<{ overrides: PermissionOverride[] }>(
    `/employees/${employeeId}/permissions`
  )
  return res.data.overrides ?? []
}

export async function fetchEffective(employeeId: string): Promise<EffectivePermission[]> {
  const res = await apiClient.get<{ effective_permissions: EffectivePermission[] }>(
    `/employees/${employeeId}/permissions/effective`
  )
  return res.data.effective_permissions ?? []
}

export async function grantOverride(
  employeeId: string,
  req: CreateOverrideRequest
): Promise<PermissionOverride> {
  const res = await apiClient.post<{ override: PermissionOverride }>(
    `/employees/${employeeId}/permissions`,
    req
  )
  return res.data.override
}

export async function revokeOverride(employeeId: string, overrideId: string): Promise<void> {
  await apiClient.delete(`/employees/${employeeId}/permissions/${overrideId}`)
}

export async function fetchHistory(employeeId: string): Promise<PermissionOverride[]> {
  const res = await apiClient.get<{ history: PermissionOverride[] }>(
    `/employees/${employeeId}/permissions/history`
  )
  return res.data.history ?? []
}
