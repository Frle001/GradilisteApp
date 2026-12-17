'use client'

import { useEffect, useState } from 'react'
import { fetchHistory } from '@/lib/api/permissions'
import type { PermissionOverride } from '@/lib/types/permissions'

interface Props {
  employeeId: string
}

const fmt = new Intl.DateTimeFormat('hr-HR', { dateStyle: 'medium', timeStyle: 'short' })

export default function PermissionHistoryList({ employeeId }: Props) {
  const [history, setHistory] = useState<PermissionOverride[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    fetchHistory(employeeId)
      .then(setHistory)
      .catch(() => setError('Greška pri učitavanju povijesti.'))
      .finally(() => setLoading(false))
  }, [employeeId])

  if (loading) {
    return (
      <div className="space-y-2 animate-pulse">
        {[...Array(3)].map((_, i) => (
          <div key={i} className="h-10 bg-gi-card-elevated rounded-lg" />
        ))}
      </div>
    )
  }

  if (error) return <p className="text-xs text-red-400">{error}</p>
  if (history.length === 0) {
    return <p className="text-sm text-gi-text-subtle">Nema zapisa u povijesti.</p>
  }

  return (
    <div className="space-y-1">
      {history.map(h => (
        <div
          key={h.id}
          className="flex items-start justify-between gap-3 py-2 border-b border-gi-border/40 last:border-0"
        >
          <div className="min-w-0">
            <p className="text-sm text-gi-text-muted truncate">{h.permission_key}</p>
            <p className="text-xs text-gi-text-subtle">
              {h.effect === 'allow' ? 'Odobreno' : 'Zabranjeno'} · {h.granted_by_name}
              {h.revoked_at && (
                <> · Opozvano {fmt.format(new Date(h.revoked_at))}</>
              )}
            </p>
          </div>
          <p className="text-xs text-gi-text-subtle shrink-0 pt-0.5">
            {fmt.format(new Date(h.created_at))}
          </p>
        </div>
      ))}
    </div>
  )
}
