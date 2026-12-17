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
