'use client'

import { useState } from 'react'
import { Pencil, X, Check } from 'lucide-react'
import { type MaterialListItem, TRACKING_TYPE_LABELS } from '@/lib/types/project-materials'
import apiClient from '@/lib/api-client'

interface Props {
  materials: MaterialListItem[]
  projectId: string
  canManage: boolean
  canCorrect: boolean
  onEdit: (m: MaterialListItem) => void
  onDelete: (id: string) => void
  onCorrectionSaved: () => void
  showInactive: boolean
}

function fmtQty(n: number): string {
  return n % 1 === 0 ? n.toString() : n.toFixed(2)
}

function StockIndicator({ available, planned }: { available: number; planned: number }) {
  if (available > 0 && available >= planned) {
    return <span className="text-green-400 font-semibold">{fmtQty(available)}</span>
  }
  if (available > 0) {
    return <span className="text-gi-yellow font-semibold">{fmtQty(available)}</span>
  }
  return <span className="text-red-400 font-semibold">{fmtQty(available)}</span>
}

interface CorrectionState {
  materialId: string
  newQty: string
  reason: string
  submitting: boolean
  error: string | null
}

export default function ProjectMaterialTable({
  materials,
  projectId,
  canManage,
  canCorrect,
  onEdit,
  onDelete,
  onCorrectionSaved,
  showInactive,
}: Props) {
  const visible = showInactive ? materials : materials.filter((m) => m.active)
  const [correction, setCorrection] = useState<CorrectionState | null>(null)

  function openCorrection(m: MaterialListItem) {
    setCorrection({
      materialId: m.id,
      newQty: fmtQty(m.available_quantity),
      reason: '',
      submitting: false,
      error: null,
    })
  }

  function closeCorrection() {
    setCorrection(null)
  }

  async function submitCorrection(m: MaterialListItem) {
    if (!correction) return
    const parsed = parseFloat(correction.newQty.replace(',', '.'))
    if (isNaN(parsed) || parsed < 0) {
      setCorrection(c => c ? { ...c, error: 'Unesite valjanu količinu (≥ 0).' } : c)
      return
    }
    setCorrection(c => c ? { ...c, submitting: true, error: null } : c)
    try {
      await apiClient.patch(`/projects/${projectId}/materials/${m.id}/correct`, {
        new_quantity: parsed,
        reason: correction.reason.trim() || undefined,
      })
      setCorrection(null)
      onCorrectionSaved()
    } catch (e: unknown) {
      const err = e as { response?: { data?: { error?: string } } }
      setCorrection(c => c ? {
        ...c,
        submitting: false,
        error: err?.response?.data?.error ?? 'Greška pri korekciji količine.',
      } : c)
    }
  }

  if (visible.length === 0) {
    return (
      <div className="text-center py-12 text-gi-text-subtle text-sm">
        Nema materijala za prikaz.
      </div>
    )
  }

  return (
    <>
      {/* Desktop table */}
      <div className="hidden sm:block overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-gi-border text-gi-text-subtle text-xs uppercase tracking-wider">
              <th className="text-left py-2.5 pr-4 font-medium">Naziv</th>
              <th className="text-left py-2.5 pr-4 font-medium">Šifra</th>
              <th className="text-right py-2.5 pr-4 font-medium">Planirano</th>
              <th className="text-right py-2.5 pr-4 font-medium">Utrošeno</th>
              <th className="text-right py-2.5 pr-4 font-medium">Dostupno</th>
              <th className="text-left py-2.5 pr-4 font-medium">JM</th>
              <th className="text-left py-2.5 pr-4 font-medium">Tip</th>
              <th className="text-left py-2.5 pr-4 font-medium">Izvor</th>
              {(canManage || canCorrect) && <th className="text-right py-2.5 font-medium">Akcije</th>}
            </tr>
          </thead>
          <tbody className="divide-y divide-gi-border/50">
            {visible.map((m) => (
              <>
                <tr
                  key={m.id}
                  className={`hover:bg-gi-card-elevated/40 transition-colors ${!m.active ? 'opacity-40' : ''}`}
                >
                  <td className="py-2.5 pr-4 text-gi-text font-medium">{m.material_name}</td>
                  <td className="py-2.5 pr-4 text-gi-text-subtle">{m.material_code ?? '—'}</td>
                  <td className="py-2.5 pr-4 text-gi-text-muted text-right">{fmtQty(m.planned_quantity)}</td>
                  <td className="py-2.5 pr-4 text-gi-text-muted text-right">{fmtQty(m.used_quantity)}</td>
                  <td className="py-2.5 pr-4 text-right">
                    <div className="flex items-center justify-end gap-1.5">
                      <StockIndicator available={m.available_quantity} planned={m.planned_quantity} />
                      {canCorrect && m.active && (
                        <button
                          onClick={() => correction?.materialId === m.id ? closeCorrection() : openCorrection(m)}
                          title="Ručna korekcija dostupne količine"
                          className="text-gi-text-subtle hover:text-gi-yellow transition-colors"
                        >
                          <Pencil className="w-3 h-3" />
                        </button>
                      )}
                    </div>
                  </td>
                  <td className="py-2.5 pr-4 text-gi-text-subtle">{m.unit}</td>
                  <td className="py-2.5 pr-4">
                    <span className={`inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-semibold ${
                      m.tracking_type === 'work'
                        ? 'bg-emerald-500/15 text-emerald-300 border border-emerald-600/40'
                        : 'bg-gi-card-elevated text-gi-text-muted border border-gi-border'
                    }`}>
                      {TRACKING_TYPE_LABELS[m.tracking_type] ?? m.tracking_type}
                    </span>
                  </td>
                  <td className="py-2.5 pr-4 text-gi-text-subtle text-xs">{m.source ?? '—'}</td>
                  {(canManage || canCorrect) && (
                    <td className="py-2.5 text-right space-x-3 whitespace-nowrap">
                      {canManage && m.active && (
                        <>
                          <button
                            onClick={() => onEdit(m)}
                            className="text-xs text-gi-text-muted hover:text-gi-text transition-colors"
                          >
                            Uredi
                          </button>
                          <button
                            onClick={() => onDelete(m.id)}
                            className="text-xs text-red-500 hover:text-red-400 transition-colors"
                          >
                            Ukloni
                          </button>
                        </>
                      )}
                    </td>
                  )}
                </tr>
                {correction?.materialId === m.id && (
                  <tr key={`${m.id}-correction`} className="bg-gi-card-elevated/60">
                    <td colSpan={canManage || canCorrect ? 9 : 8} className="py-3 px-4">
                      <CorrectionForm
                        material={m}
                        correction={correction}
                        onChange={(patch) => setCorrection(c => c ? { ...c, ...patch } : c)}
                        onSubmit={() => submitCorrection(m)}
                        onCancel={closeCorrection}
                      />
                    </td>
                  </tr>
                )}
              </>
            ))}
          </tbody>
        </table>
      </div>

      {/* Mobile cards */}
      <div className="sm:hidden space-y-2.5">
        {visible.map((m) => (
          <div key={m.id}>
            <div
              className={`bg-gi-card-elevated border border-gi-border rounded-xl p-4 ${!m.active ? 'opacity-40' : ''}`}
            >
              <div className="flex justify-between items-start gap-2 mb-2">
                <div>
                  <p className="text-gi-text font-medium text-sm">{m.material_name}</p>
                  {m.material_code && <p className="text-gi-text-subtle text-xs mt-0.5">{m.material_code}</p>}
                  <span className={`inline-flex items-center mt-1.5 px-1.5 py-0.5 rounded text-[10px] font-semibold ${
                    m.tracking_type === 'work'
                      ? 'bg-emerald-500/15 text-emerald-300 border border-emerald-600/40'
                      : 'bg-gi-card text-gi-text-muted border border-gi-border'
                  }`}>
                    {TRACKING_TYPE_LABELS[m.tracking_type] ?? m.tracking_type}
                  </span>
                </div>
                <span className="text-gi-text-subtle text-xs flex-shrink-0">{m.unit}</span>
              </div>
              <div className="grid grid-cols-3 gap-2 text-xs mb-3">
                <div>
                  <p className="text-gi-text-subtle mb-0.5">Planirano</p>
                  <p className="text-gi-text-muted font-medium">{fmtQty(m.planned_quantity)}</p>
                </div>
                <div>
                  <p className="text-gi-text-subtle mb-0.5">Utrošeno</p>
                  <p className="text-gi-text-muted font-medium">{fmtQty(m.used_quantity)}</p>
                </div>
                <div>
                  <p className="text-gi-text-subtle mb-0.5">Dostupno</p>
                  <div className="flex items-center gap-1.5">
                    <StockIndicator available={m.available_quantity} planned={m.planned_quantity} />
                    {canCorrect && m.active && (
                      <button
                        onClick={() => correction?.materialId === m.id ? closeCorrection() : openCorrection(m)}
                        title="Ručna korekcija"
                        className="text-gi-text-subtle hover:text-gi-yellow transition-colors"
                      >
                        <Pencil className="w-3 h-3" />
                      </button>
                    )}
                  </div>
                </div>
              </div>
              {(canManage && m.active) && (
                <div className="flex gap-3 pt-2.5 border-t border-gi-border">
                  <button onClick={() => onEdit(m)} className="text-xs text-gi-text-muted hover:text-gi-text transition-colors">
                    Uredi
                  </button>
                  <button onClick={() => onDelete(m.id)} className="text-xs text-red-500 hover:text-red-400 transition-colors">
                    Ukloni
                  </button>
                </div>
              )}
            </div>
            {correction?.materialId === m.id && (
              <div className="mt-1 bg-gi-card-elevated border border-gi-border rounded-xl p-4">
                <CorrectionForm
                  material={m}
                  correction={correction}
                  onChange={(patch) => setCorrection(c => c ? { ...c, ...patch } : c)}
                  onSubmit={() => submitCorrection(m)}
                  onCancel={closeCorrection}
                />
              </div>
            )}
          </div>
        ))}
      </div>
    </>
  )
}

interface CorrectionFormProps {
  material: MaterialListItem
  correction: CorrectionState
  onChange: (patch: Partial<Pick<CorrectionState, 'newQty' | 'reason'>>) => void
  onSubmit: () => void
  onCancel: () => void
}

function CorrectionForm({ material, correction, onChange, onSubmit, onCancel }: CorrectionFormProps) {
  return (
    <div className="space-y-2">
      <p className="text-gi-text-subtle text-xs font-medium uppercase tracking-wider">
        Korekcija dostupne količine — {material.material_name}
      </p>
      <div className="flex flex-wrap gap-2 items-start">
        <div className="flex-shrink-0">
          <p className="text-gi-text-subtle text-xs mb-1">Trenutno</p>
          <p className="text-gi-text font-semibold text-sm">
            {fmtQty(material.available_quantity)} {material.unit}
          </p>
        </div>
        <div className="flex-1 min-w-[7rem]">
          <label className="block text-gi-text-subtle text-xs mb-1">
            Nova vrijednost ({material.unit}) *
          </label>
          <input
            type="number"
            min="0"
            step="any"
            value={correction.newQty}
            onChange={(e) => onChange({ newQty: e.target.value })}
            disabled={correction.submitting}
            className="w-full bg-gi-workspace border border-gi-border rounded-lg px-3 py-1.5 text-sm text-gi-text focus:outline-none focus:border-gi-yellow disabled:opacity-50"
            autoFocus
          />
        </div>
        <div className="flex-[2_1_12rem] min-w-[10rem]">
          <label className="block text-gi-text-subtle text-xs mb-1">Razlog (neobavezno)</label>
          <input
            type="text"
            maxLength={200}
            placeholder="Npr. ispravak po inventuri"
            value={correction.reason}
            onChange={(e) => onChange({ reason: e.target.value })}
            disabled={correction.submitting}
            className="w-full bg-gi-workspace border border-gi-border rounded-lg px-3 py-1.5 text-sm text-gi-text placeholder:text-gi-text-subtle focus:outline-none focus:border-gi-yellow disabled:opacity-50"
          />
        </div>
        <div className="flex gap-1.5 items-end pb-0.5">
          <button
            onClick={onSubmit}
            disabled={correction.submitting}
            className="flex items-center gap-1 px-3 py-1.5 bg-gi-yellow hover:bg-gi-yellow-hover text-gi-navy text-xs font-semibold rounded-lg transition-colors disabled:opacity-50"
          >
            <Check className="w-3.5 h-3.5" />
            {correction.submitting ? 'Sprema...' : 'Spremi'}
          </button>
          <button
            onClick={onCancel}
            disabled={correction.submitting}
            className="flex items-center gap-1 px-3 py-1.5 border border-gi-border text-gi-text-muted hover:text-gi-text text-xs rounded-lg transition-colors disabled:opacity-50"
          >
            <X className="w-3.5 h-3.5" />
            Odustani
          </button>
        </div>
      </div>
      {correction.error && (
        <p className="text-red-400 text-xs">{correction.error}</p>
      )}
    </div>
  )
}
