'use client'

import { useEffect, useState } from 'react'
import apiClient from '@/lib/api-client'
import { grantOverride } from '@/lib/api/permissions'
import type { CatalogueEntry, CreateOverrideRequest, PermissionEffect } from '@/lib/types/permissions'
import type { ProjectListItem } from '@/lib/types/projects'

interface Props {
  employeeId: string
  viewerRole: string
  catalogue: CatalogueEntry[]
  onSuccess: () => void
  onClose: () => void
}

const inputCls =
  'w-full bg-gi-card-elevated border border-gi-border rounded-lg px-3 py-2 text-sm text-gi-text placeholder:text-gi-text-subtle focus:outline-none focus:border-gi-yellow transition-colors disabled:opacity-50'
const labelCls =
  'block text-xs font-medium text-gi-text-muted uppercase tracking-wider mb-1.5'

export default function GrantOverrideModal({
  employeeId,
  catalogue,
  onSuccess,
  onClose,
}: Props) {
  const [selectedKey, setSelectedKey] = useState('')
  const [effect, setEffect] = useState<PermissionEffect>('grant')
  const [projectId, setProjectId] = useState('')
  const [validFrom, setValidFrom] = useState('')
  const [validUntil, setValidUntil] = useState('')
  const [reason, setReason] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [projects, setProjects] = useState<ProjectListItem[]>([])
  const [projectsLoaded, setProjectsLoaded] = useState(false)

  const selectedDef = catalogue.find(c => c.Key === selectedKey)
  const isProjectScoped = selectedDef?.Scope === 'project'

  useEffect(() => {
    if (isProjectScoped && !projectsLoaded) {
      apiClient
        .get<{ projects: ProjectListItem[] }>('/projects')
        .then(res =>
          setProjects((res.data.projects ?? []).filter(p => p.status === 'active'))
        )
        .catch(() => setProjects([]))
        .finally(() => setProjectsLoaded(true))
    }
  }, [isProjectScoped, projectsLoaded])

  useEffect(() => {
    if (!isProjectScoped) setProjectId('')
  }, [isProjectScoped])

  const maxValidUntil = validFrom
    ? new Date(new Date(validFrom).getTime() + 365 * 24 * 60 * 60 * 1000)
        .toISOString()
        .slice(0, 10)
    : undefined

  const grantableKeys = catalogue.filter(c => c.AllowGrant)
  const deniableKeys = catalogue.filter(c => c.AllowDeny)
  const availableForEffect = effect === 'grant' ? grantableKeys : deniableKeys

  function handleEffectChange(next: PermissionEffect) {
    setEffect(next)
    const list = next === 'grant' ? grantableKeys : deniableKeys
    if (selectedKey && !list.find(c => c.Key === selectedKey)) {
      setSelectedKey('')
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!selectedKey) {
      setError('Odaberite ovlast.')
      return
    }
    if (isProjectScoped && !projectId) {
      setError('Odaberite projekt za ovu ovlast.')
      return
    }

    const req: CreateOverrideRequest = {
      permission_key: selectedKey,
      effect,
      project_id: isProjectScoped && projectId ? projectId : undefined,
      // Go time.Time requires RFC 3339 — append time component to date-only strings.
      valid_from: validFrom ? `${validFrom}T00:00:00Z` : undefined,
      valid_until: validUntil ? `${validUntil}T00:00:00Z` : undefined,
      reason: reason.trim() || undefined,
    }

    setSaving(true)
    setError(null)
    try {
      await grantOverride(employeeId, req)
      onSuccess()
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string; details?: string } } }
      setError(e?.response?.data?.details ?? e?.response?.data?.error ?? 'Greška pri dodavanju ovlasti.')
      setSaving(false)
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4"
      onClick={onClose}
    >
      <div
        className="bg-gi-card border border-gi-border rounded-xl p-6 w-full max-w-md space-y-4 shadow-2xl max-h-[90vh] overflow-y-auto"
        onClick={e => e.stopPropagation()}
      >
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold text-gi-text">Dodaj ovlast</h3>
          <button
            onClick={onClose}
            className="text-gi-text-subtle hover:text-gi-text transition-colors p-0.5"
          >
            <svg
              className="w-4 h-4"
              fill="none"
              viewBox="0 0 24 24"
              stroke="currentColor"
              strokeWidth={2}
            >
              <path strokeLinecap="round" strokeLinejoin="round" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        <form onSubmit={handleSubmit} className="space-y-3">
          {/* Effect */}
          <div>
            <label className={labelCls}>Vrsta</label>
            <div className="flex gap-4">
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="radio"
                  name="effect"
                  value="grant"
                  checked={effect === 'grant'}
                  onChange={() => handleEffectChange('grant')}
                  className="accent-green-500"
                />
                <span className="text-sm text-gi-text-muted">Odobri</span>
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="radio"
                  name="effect"
                  value="deny"
                  checked={effect === 'deny'}
                  onChange={() => handleEffectChange('deny')}
                  className="accent-red-500"
                />
                <span className="text-sm text-gi-text-muted">Zabrani</span>
              </label>
            </div>
          </div>

          {/* Permission key */}
          <div>
            <label className={labelCls}>Ovlast *</label>
            <select
              value={selectedKey}
              onChange={e => setSelectedKey(e.target.value)}
              disabled={saving}
              className={inputCls}
            >
              <option value="">— Odaberite ovlast —</option>
              {availableForEffect.map(c => (
                <option key={c.Key} value={c.Key}>
                  {c.Label}
                </option>
              ))}
            </select>
            {selectedDef && (
              <p className="text-xs text-gi-text-subtle mt-1">{selectedDef.Description}</p>
            )}
          </div>

          {/* Project selector — only for project-scoped permissions */}
          {isProjectScoped && (
            <div>
              <label className={labelCls}>Projekt *</label>
              <select
                value={projectId}
                onChange={e => setProjectId(e.target.value)}
                disabled={saving}
                className={inputCls}
              >
                <option value="">— Odaberite projekt —</option>
                {projects.map(p => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </div>
          )}

          {/* Dates */}
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className={labelCls}>Vrijedi od</label>
              <input
                type="date"
                value={validFrom}
                onChange={e => {
                  setValidFrom(e.target.value)
                  if (validUntil && validUntil < e.target.value) setValidUntil('')
                }}
                disabled={saving}
                className={inputCls}
              />
            </div>
            <div>
              <label className={labelCls}>Vrijedi do</label>
              <input
                type="date"
                value={validUntil}
                onChange={e => setValidUntil(e.target.value)}
                min={validFrom || undefined}
                max={maxValidUntil}
                disabled={saving || !validFrom}
                className={inputCls}
              />
            </div>
          </div>

          {/* Reason */}
          <div>
            <label className={labelCls}>Razlog</label>
            <textarea
              value={reason}
              onChange={e => setReason(e.target.value)}
              disabled={saving}
              rows={2}
              placeholder="Neobavezno..."
              className={inputCls + ' resize-none'}
            />
          </div>

          {error && <p className="text-xs text-red-400">{error}</p>}

          <div className="flex gap-2 pt-1">
            <button
              type="button"
              onClick={onClose}
              disabled={saving}
              className="flex-1 px-3 py-2 text-sm text-gi-text-muted hover:text-gi-text border border-gi-border hover:bg-gi-card-elevated rounded-lg transition disabled:opacity-50"
            >
              Odustani
            </button>
            <button
              type="submit"
              disabled={saving || !selectedKey || (isProjectScoped && !projectId)}
              className="flex-1 px-3 py-2 bg-gi-yellow hover:bg-gi-yellow-hover disabled:opacity-50 text-gi-navy text-sm font-semibold rounded-lg transition"
            >
              {saving ? 'Dodavanje…' : 'Dodaj'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}
