'use client'

import { useEffect, useState } from 'react'
import { CheckCircle, XCircle } from 'lucide-react'
import { fetchEffective } from '@/lib/api/permissions'
import type { EffectivePermission } from '@/lib/types/permissions'

interface Props {
  employeeId: string
}

const SOURCE_LABELS: Record<string, string> = {
  default: 'Zadano',
  explicit_grant: 'Eksplicitno odobrava',
  explicit_deny: 'Eksplicitno zabranjuje',
  role: 'Uloga',
}

export default function EffectivePermissionsPreview({ employeeId }: Props) {
  const [entries, setEntries] = useState<EffectivePermission[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    fetchEffective(employeeId)
      .then(setEntries)
      .catch(() => setError('Greška pri učitavanju efektivnih ovlasti.'))
      .finally(() => setLoading(false))
  }, [employeeId])

  if (loading) {
    return (
      <div className="space-y-2 animate-pulse">
        {[...Array(4)].map((_, i) => (
          <div key={i} className="h-8 bg-gi-card-elevated rounded-lg" />
        ))}
      </div>
    )
  }

  if (error) return <p className="text-xs text-red-400">{error}</p>

  if (entries.length === 0) {
    return <p className="text-sm text-gi-text-subtle">Nema efektivnih ovlasti za prikaz.</p>
  }

  const global = entries.filter(e => e.scope === 'global')
  const project = entries.filter(e => e.scope === 'project')

  function renderGroup(items: EffectivePermission[]) {
    return items.map(e => (
      <div
        key={e.key}
        className="flex items-center justify-between py-2 border-b border-gi-border/40 last:border-0"
      >
        <div>
          <p className="text-sm text-gi-text-muted">{e.label}</p>
          <p className="text-xs text-gi-text-subtle">{SOURCE_LABELS[e.source] ?? e.source}</p>
        </div>
        {e.allowed ? (
          <CheckCircle className="w-4 h-4 text-green-400 shrink-0" />
        ) : (
          <XCircle className="w-4 h-4 text-red-400 shrink-0" />
        )}
      </div>
    ))
  }

  return (
    <div className="space-y-3">
      {global.length > 0 && (
        <div>
          <p className="text-xs font-medium text-gi-text-subtle uppercase tracking-wider mb-1">
            Globalne
          </p>
          {renderGroup(global)}
        </div>
      )}
      {project.length > 0 && (
        <div>
          <p className="text-xs font-medium text-gi-text-subtle uppercase tracking-wider mb-1">
            Prema projektu
          </p>
          {renderGroup(project)}
        </div>
      )}
    </div>
  )
}
