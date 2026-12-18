'use client'

import { useCallback, useEffect, useState } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { useAuth } from '@/hooks/useAuth'
import LoadingScreen from '@/components/ui/LoadingScreen'
import AppShell from '@/components/layout/AppShell'
import DailyReportForm from '@/components/daily-reports/DailyReportForm'
import { type DailyReportFormData, type CreateDailyReportPayload } from '@/lib/types/daily-reports'
import apiClient from '@/lib/api-client'
import { enqueue, enqueueBlob, getEntry } from '@/lib/offline/outbox'
import { trySyncEntry } from '@/lib/offline/sync-engine'
import { AlertTriangle } from 'lucide-react'

export default function NewDailyReportPage() {
  const { user, employee, isLoading, logout } = useAuth()
  const router = useRouter()
  const searchParams = useSearchParams()
  const initialProjectId = searchParams.get('project_id') ?? ''

  const [formData, setFormData] = useState<DailyReportFormData | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [permissionRevoked, setPermissionRevoked] = useState(false)

  // Lifted photo state — the form reads and updates this via props.
  // Files are never serialised to JSON or localStorage.
  const [pendingPhotos, setPendingPhotos] = useState<File[]>([])

  const loadFormData = useCallback(() => {
    if (!user) return
    setLoadError(null)
    apiClient
      .get('/daily-reports/form-data')
      .then(res => {
        setFormData(res.data)
        setPermissionRevoked(false)
      })
      .catch((err) => {
        if (err?.response?.status === 403) {
          setFormData(prev => prev ? { ...prev, projects: [] } : null)
          setPermissionRevoked(true)
        } else {
          setLoadError('Greška pri učitavanju podataka forme.')
        }
      })
  }, [user])

  useEffect(() => {
    loadFormData()
  }, [loadFormData])

  async function handleSubmit(payload: CreateDailyReportPayload): Promise<{ id: string } | void> {
    const submissionId = crypto.randomUUID()

    try {
      await enqueue({ id: submissionId, type: 'daily-report', payload, ownerId: user?.id, companyId: user?.company_id })
    } catch {
      // IDB unavailable (private browsing, quota exceeded) — direct call fallback.
      try {
        const res = await apiClient.post('/daily-reports', payload)
        return { id: res.data.id as string }
      } catch (err: unknown) {
        const status = (err as { response?: { status?: number } })?.response?.status
        if (status === 403) {
          setPermissionRevoked(true)
          loadFormData()
          throw new Error('Nemate ovlast za kreiranje izvještaja za ovaj projekt.')
        }
        throw err
      }
    }

    const resolvedId = await trySyncEntry(submissionId)

    if (resolvedId) {
      // Report landed on server — form will upload photos directly via its loop.
      return { id: resolvedId }
    }

    // If the server permanently rejected the submission (e.g. 422 insufficient stock or 403),
    // propagate the error so the form can display it and stay open.
    const failedEntry = await getEntry(submissionId)
    if (failedEntry?.status === 'failed') {
      const lastErr = failedEntry.lastError ?? 'Greška pri slanju podataka.'
      if (lastErr.includes('403') || lastErr.includes('ovlast')) {
        setPermissionRevoked(true)
        loadFormData()
      }
      throw new Error(lastErr)
    }

    // Offline or transient server error — queue any pending photos for background upload.
    for (const file of pendingPhotos) {
      try {
        const blobKey = crypto.randomUUID()
        await enqueueBlob(blobKey, file)
        await enqueue({
          id: crypto.randomUUID(),
          type: 'photo-upload',
          payload: null,
          parentId: submissionId,
          blobKey,
          photoName: file.name,
        })
      } catch {
        // Blob storage failed — photo is skipped for offline upload.
      }
    }
    // Return void: form navigates to /dashboard/daily-reports.
    // SyncStatusBanner will show the pending submission.
  }

  if (isLoading) return <LoadingScreen />
  if (!user) { router.replace('/login'); return null }

  return (
    <AppShell
      user={user}
      employee={employee}
      title="Novi dnevni izvještaj"
      backHref="/dashboard/daily-reports"
      onLogout={logout}
    >
      <div className="max-w-5xl mx-auto">
        <div className="mb-6">
          <h1 className="text-xl font-bold text-gi-text">Novi dnevni izvještaj</h1>
          <p className="text-gi-text-subtle text-xs mt-0.5">Zabilježite aktivnosti i materijale za današnji radni dan</p>
        </div>

        {permissionRevoked && (
          <div className="flex items-start gap-3 bg-amber-900/20 border border-amber-700/50 rounded-lg px-4 py-3 mb-5">
            <AlertTriangle className="w-4 h-4 text-amber-400 mt-0.5 shrink-0" />
            <p className="text-amber-300 text-sm">
              Vaše ovlasti su promijenjene. Molimo odaberite projekt za koji imate pristup.
            </p>
          </div>
        )}

        {loadError && (
          <div className="bg-red-900/30 border border-red-800/60 rounded-lg px-4 py-3 mb-5">
            <p className="text-red-300 text-sm">{loadError}</p>
          </div>
        )}

        {!formData && !loadError && (
          <div className="bg-gi-card border border-gi-border rounded-xl p-10 text-center">
            <p className="text-gi-text-subtle text-sm animate-pulse">Učitavanje podataka…</p>
          </div>
        )}

        {formData && formData.projects.length === 0 && !loadError && (
          <div className="bg-gi-card border border-gi-border rounded-xl p-10 text-center">
            <p className="text-gi-text-subtle text-sm">
              Nemate ovlast za kreiranje dnevnih izvještaja ni na jednom aktivnom gradilištu.
            </p>
          </div>
        )}

        {formData && formData.projects.length > 0 && (
          <DailyReportForm
            formData={formData}
            initialProjectId={initialProjectId}
            onSubmit={handleSubmit}
            submitLabel="Kreiraj izvještaj"
            pendingPhotos={pendingPhotos}
            onPendingPhotosChange={setPendingPhotos}
          />
        )}
      </div>
    </AppShell>
  )
}
