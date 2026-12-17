'use client'

import { useEffect, useState } from 'react'
import { Shield, AlertTriangle, ChevronDown, ChevronUp, Plus } from 'lucide-react'
import { fetchCatalogue, fetchOverrides, revokeOverride } from '@/lib/api/permissions'
import type { CatalogueEntry, PermissionOverride } from '@/lib/types/permissions'
import { canManagePermissions } from '@/lib/types/permissions'
import GrantOverrideModal from './GrantOverrideModal'
import RevokeConfirmDialog from './RevokeConfirmDialog'
import EffectivePermissionsPreview from './EffectivePermissionsPreview'
import PermissionHistoryList from './PermissionHistoryList'

interface Props {
  employeeId: string
  viewerRole: string
}

const dateFmt = new Intl.DateTimeFormat('hr-HR', { dateStyle: 'medium' })

function formatDateRange(from: string, until: string | null): string {
  const fromStr = dateFmt.format(new Date(from))
  if (!until) return `Od ${fromStr}`
  return `${fromStr} – ${dateFmt.format(new Date(until))}`
}

export default function PermissionsSection({ employeeId, viewerRole }: Props) {
  const [catalogue, setCatalogue] = useState<CatalogueEntry[]>([])
  const [overrides, setOverrides] = useState<PermissionOverride[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [showGrantModal, setShowGrantModal] = useState(false)
  const [revokeTarget, setRevokeTarget] = useState<PermissionOverride | null>(null)
  const [showEffective, setShowEffective] = useState(false)
  const [showHistory, setShowHistory] = useState(false)

  async function load() {
    setError(null)
    try {
      const [cat, ovr] = await Promise.all([fetchCatalogue(), fetchOverrides(employeeId)])
      setCatalogue(cat)
      setOverrides(ovr)
    } catch {
      setError('Greška pri učitavanju ovlasti.')
    }
  }

  useEffect(() => {
    setLoading(true)
    load().finally(() => setLoading(false))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [employeeId])

  function labelFor(key: string): string {
    return catalogue.find(c => c.Key === key)?.Label ?? key
  }

  function isEnforced(key: string): boolean {
    return catalogue.find(c => c.Key === key)?.Enforced ?? false
  }

  const hasUnenforced = overrides.some(o => !isEnforced(o.permission_key))

  async function handleRevoke(override: PermissionOverride) {
    await revokeOverride(employeeId, override.id)
    setRevokeTarget(null)
    await load()
  }

  const canManage = canManagePermissions(viewerRole)

  return (
    <div className="bg-gi-card border border-gi-border rounded-xl px-5 py-4 space-y-3">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Shield className="w-4 h-4 text-gi-text-subtle" />
          <h2 className="text-xs font-medium text-gi-text-subtle uppercase tracking-wider">
            Ovlasti
          </h2>
        </div>
        {canManage && !loading && (
          <button
            onClick={() => setShowGrantModal(true)}
            className="inline-flex items-center gap-1.5 text-sm text-gi-text-muted border border-gi-border hover:bg-gi-card-elevated px-3 py-1.5 rounded-lg transition-colors"
          >
            <Plus className="w-3.5 h-3.5" />
            Dodaj ovlast
          </button>
        )}
      </div>

      {/* Enforcement notice — only shown when at least one override is for a non-enforced module */}
      {(!loading && hasUnenforced) && (
        <div className="flex items-start gap-2.5 bg-amber-900/20 border border-amber-700/50 rounded-lg px-3.5 py-2.5">
          <AlertTriangle className="w-4 h-4 text-amber-300 shrink-0 mt-0.5" />
          <p className="text-xs text-amber-300">
            Neke ovlasti još nisu u primjeni u operativnim modulima — označene su oznakom &quot;Čeka&quot;.
          </p>
        </div>
      )}

      {/* Loading skeleton */}
      {loading && (
        <div className="space-y-2 animate-pulse">
          {[...Array(2)].map((_, i) => (
            <div key={i} className="h-10 bg-gi-card-elevated rounded-lg" />
          ))}
        </div>
      )}

      {/* Error */}
      {!loading && error && <p className="text-sm text-red-400">{error}</p>}

      {/* Override list */}
      {!loading && !error && (
        <>
          {overrides.length === 0 ? (
            <p className="text-sm text-gi-text-subtle">Nema aktivnih ovlasti.</p>
          ) : (
            <div className="space-y-0">
              {overrides.map(o => (
                <div
                  key={o.id}
                  className="flex items-start justify-between gap-3 py-2.5 border-b border-gi-border/40 last:border-0"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="text-sm text-gi-text-muted">{labelFor(o.permission_key)}</span>
                      <span
                        className={`text-[10px] font-semibold uppercase tracking-wider px-1.5 py-0.5 rounded ${
                          o.effect === 'allow'
                            ? 'bg-green-900/40 text-green-400 border border-green-800/60'
                            : 'bg-red-900/40 text-red-400 border border-red-800/60'
                        }`}
                      >
                        {o.effect === 'allow' ? 'Odobrava' : 'Zabranjuje'}
                      </span>
                      {isEnforced(o.permission_key) ? (
                        <span className="text-[10px] font-medium px-1.5 py-0.5 rounded bg-sky-900/30 text-sky-400 border border-sky-800/50">
                          U primjeni
                        </span>
                      ) : (
                        <span className="text-[10px] font-medium px-1.5 py-0.5 rounded bg-amber-900/20 text-amber-400/80 border border-amber-800/40">
                          Čeka
                        </span>
                      )}
                    </div>
                    <div className="mt-0.5 flex items-center gap-2 flex-wrap">
                      <span className="text-xs text-gi-text-subtle">
                        {formatDateRange(o.valid_from, o.valid_until)}
                      </span>
                      {o.reason && (
                        <span className="text-xs text-gi-text-subtle truncate max-w-xs">
                          {o.reason}
                        </span>
                      )}
                    </div>
                  </div>
                  {canManage && (
                    <button
                      onClick={() => setRevokeTarget(o)}
                      className="text-xs text-red-400/70 hover:text-red-400 border border-red-900/40 hover:border-red-700/60 px-2.5 py-1 rounded-lg transition-colors shrink-0"
                    >
                      Opozovi
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </>
      )}

      {/* Effective permissions toggle */}
      {!loading && (
        <div className="pt-1 border-t border-gi-border/40">
          <button
            onClick={() => setShowEffective(v => !v)}
            className="flex items-center gap-1.5 text-xs text-gi-text-subtle hover:text-gi-text-muted transition-colors"
          >
            {showEffective ? (
              <ChevronUp className="w-3.5 h-3.5" />
            ) : (
              <ChevronDown className="w-3.5 h-3.5" />
            )}
            Efektivne ovlasti
          </button>
          {showEffective && (
            <div className="mt-2">
              <EffectivePermissionsPreview employeeId={employeeId} />
            </div>
          )}
        </div>
      )}

      {/* History toggle */}
      {!loading && (
        <div className="border-t border-gi-border/40 pt-1">
          <button
            onClick={() => setShowHistory(v => !v)}
            className="flex items-center gap-1.5 text-xs text-gi-text-subtle hover:text-gi-text-muted transition-colors"
          >
            {showHistory ? (
              <ChevronUp className="w-3.5 h-3.5" />
            ) : (
              <ChevronDown className="w-3.5 h-3.5" />
            )}
            Povijest
          </button>
          {showHistory && (
            <div className="mt-2">
              <PermissionHistoryList employeeId={employeeId} />
            </div>
          )}
        </div>
      )}

      {/* Modals */}
      {showGrantModal && (
        <GrantOverrideModal
          employeeId={employeeId}
          viewerRole={viewerRole}
          catalogue={catalogue}
          onSuccess={() => {
            setShowGrantModal(false)
            load()
          }}
          onClose={() => setShowGrantModal(false)}
        />
      )}

      {revokeTarget && (
        <RevokeConfirmDialog
          override={revokeTarget}
          permissionLabel={labelFor(revokeTarget.permission_key)}
          onConfirm={() => handleRevoke(revokeTarget)}
          onClose={() => setRevokeTarget(null)}
        />
      )}
    </div>
  )
}
