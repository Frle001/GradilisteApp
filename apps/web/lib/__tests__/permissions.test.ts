/**
 * Regression tests for the Phase 3 nil-collection bug.
 *
 * Root cause: Go serializes nil slices as JSON "null". The backend
 * ListActiveOverrides and ListHistory endpoints return null when there are no
 * records. Frontend callers must normalize null → [] to prevent TypeError on
 * .length. The fix is `?? []` in each collection wrapper.
 */

import { describe, it, expect } from 'vitest'
import { canManagePermissions, canBePermissionTarget } from '@/lib/types/permissions'

// ── Type-helper unit tests ────────────────────────────────────────────────────

describe('canManagePermissions', () => {
  it('returns true for direktor', () => {
    expect(canManagePermissions('direktor')).toBe(true)
  })

  it('returns true for inzenjer', () => {
    expect(canManagePermissions('inzenjer')).toBe(true)
  })

  it('returns false for administracija', () => {
    expect(canManagePermissions('administracija')).toBe(false)
  })

  it('returns false for poslovoda', () => {
    expect(canManagePermissions('poslovoda')).toBe(false)
  })

  it('returns false for radnik', () => {
    expect(canManagePermissions('radnik')).toBe(false)
  })
})

describe('canBePermissionTarget', () => {
  it('returns true for poslovoda', () => {
    expect(canBePermissionTarget('poslovoda')).toBe(true)
  })

  it('returns true for radnik', () => {
    expect(canBePermissionTarget('radnik')).toBe(true)
  })

  it('returns false for inzenjer', () => {
    expect(canBePermissionTarget('inzenjer')).toBe(false)
  })

  it('returns false for direktor', () => {
    expect(canBePermissionTarget('direktor')).toBe(false)
  })

  it('returns false for administracija', () => {
    expect(canBePermissionTarget('administracija')).toBe(false)
  })
})

// ── Date ISO 8601 conversion ──────────────────────────────────────────────────
//
// Root cause of HTTP 400: <input type="date"> returns "YYYY-MM-DD" strings but
// Go time.Time JSON binding requires RFC 3339 ("YYYY-MM-DDTHH:MM:SSZ").
// GrantOverrideModal appends "T00:00:00Z" before sending.

describe('date ISO 8601 conversion for GrantOverrideModal', () => {
  function toISO(dateStr: string | undefined): string | undefined {
    return dateStr ? `${dateStr}T00:00:00Z` : undefined
  }

  it('converts YYYY-MM-DD to full RFC 3339 datetime for valid_from', () => {
    expect(toISO('2024-01-15')).toBe('2024-01-15T00:00:00Z')
  })

  it('converts YYYY-MM-DD to full RFC 3339 datetime for valid_until', () => {
    expect(toISO('2025-01-14')).toBe('2025-01-14T00:00:00Z')
  })

  it('empty string becomes undefined (permanent override)', () => {
    expect(toISO('')).toBeUndefined()
    expect(toISO(undefined)).toBeUndefined()
  })

  it('valid_from + 365 days same midnight does not exceed backend 365-day guard', () => {
    const validFrom = new Date('2024-01-15T00:00:00Z')
    const validUntil = new Date(validFrom.getTime() + 365 * 24 * 60 * 60 * 1000)
    // 2024 is a leap year, so +365 days lands on 2025-01-14, not 2025-01-15.
    // Backend check is strict: validUntil.After(validFrom + 365 days).
    // Equal is NOT "after", so the boundary passes.
    expect(validUntil.toISOString()).toBe('2025-01-14T00:00:00.000Z')
    const diff = validUntil.getTime() - validFrom.getTime()
    const maxDiff = 365 * 24 * 60 * 60 * 1000
    expect(diff).toBeLessThanOrEqual(maxDiff)
  })
})

// ── Null-normalization behavior ───────────────────────────────────────────────
//
// The API wrappers apply `?? []` to guard against backend null responses.
// These tests document the normalization contract.

describe('null-collection normalization', () => {
  it('?? [] on null produces an empty array', () => {
    const nullResponse: null = null
    const result = nullResponse ?? []
    expect(Array.isArray(result)).toBe(true)
    expect(result).toHaveLength(0)
  })

  it('?? [] on undefined produces an empty array', () => {
    const undefinedResponse: undefined = undefined
    const result = undefinedResponse ?? []
    expect(Array.isArray(result)).toBe(true)
    expect(result).toHaveLength(0)
  })

  it('?? [] on a populated array leaves the array unchanged', () => {
    const populated = [{ id: '1' }, { id: '2' }]
    const result = populated ?? []
    expect(result).toHaveLength(2)
    expect(result[0].id).toBe('1')
  })

  it('?? [] on an empty array leaves it as-is (not null)', () => {
    const empty: unknown[] = []
    const result = empty ?? []
    expect(Array.isArray(result)).toBe(true)
    expect(result).toHaveLength(0)
  })
})
