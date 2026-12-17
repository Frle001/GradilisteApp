'use client'

import { useState } from 'react'
import type { PermissionOverride } from '@/lib/types/permissions'

interface Props {
  override: PermissionOverride
  permissionLabel: string
  onConfirm: () => Promise<void>
  onClose: () => void
}

export default function RevokeConfirmDialog({ permissionLabel, onConfirm, onClose }: Props) {
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function handleConfirm() {
    setLoading(true)
    setError(null)
    try {
      await onConfirm()
    } catch {
      setError('Greška pri opozivanju ovlasti.')
      setLoading(false)
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm p-4"
      onClick={onClose}
    >
      <div
        className="bg-gi-card border border-gi-border rounded-xl p-6 w-full max-w-sm space-y-4 shadow-2xl"
        onClick={e => e.stopPropagation()}
      >
        <p className="text-gi-text font-semibold text-sm">Opoziv ovlasti</p>
        <p className="text-gi-text-muted text-sm">
          Jeste li sigurni da želite opozvati ovlast{' '}
          <span className="font-semibold text-gi-text">{permissionLabel}</span>?
        </p>
        {error && <p className="text-xs text-red-400">{error}</p>}
        <div className="flex gap-2 pt-1">
          <button
            type="button"
            onClick={onClose}
            disabled={loading}
            className="flex-1 px-3 py-2 text-sm text-gi-text-muted hover:text-gi-text border border-gi-border hover:bg-gi-card-elevated rounded-lg transition disabled:opacity-50"
          >
            Odustani
          </button>
          <button
            type="button"
            onClick={handleConfirm}
            disabled={loading}
            className="flex-1 px-3 py-2 bg-red-700 hover:bg-red-600 disabled:opacity-50 text-white text-sm font-semibold rounded-lg transition"
          >
            {loading ? 'Opozivanje…' : 'Opozovi'}
          </button>
        </div>
      </div>
    </div>
  )
}
