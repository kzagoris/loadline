import { describe, expect, it } from 'vitest'
import type { Allocation } from '../api'
import { compareVersions, mergeVersions } from './conflict'

const base: Allocation = {
  id: 7,
  person_id: 1,
  project_id: 2,
  start_date: '2026-03-02',
  end_date: '2026-03-13',
  hours_per_day: 4,
  note: '',
  version: 1,
  updated_at: '2026-03-01T10:00:00Z',
  updated_by: 'seed',
}

describe('compareVersions', () => {
  it('lists only fields someone changed and flags clashes', () => {
    const mine = { ...base, hours_per_day: 6, note: 'mine' }
    const theirs = { ...base, version: 2, hours_per_day: 3, end_date: '2026-03-20', updated_by: 'Maria' }

    const rows = compareVersions(base, mine, theirs)
    expect(rows.map((r) => r.field)).toEqual(['end_date', 'hours_per_day', 'note'])

    const hours = rows.find((r) => r.field === 'hours_per_day')!
    expect(hours).toMatchObject({ base: 4, mine: 6, theirs: 3, clash: true })

    const end = rows.find((r) => r.field === 'end_date')!
    expect(end).toMatchObject({ changedByMe: false, changedByThem: true, clash: false })

    const note = rows.find((r) => r.field === 'note')!
    expect(note).toMatchObject({ changedByMe: true, changedByThem: false, clash: false })
  })

  it('does not call it a clash when both made the same change', () => {
    const mine = { ...base, hours_per_day: 5 }
    const theirs = { ...base, version: 2, hours_per_day: 5 }
    expect(compareVersions(base, mine, theirs)[0].clash).toBe(false)
  })

  it('ignores version and audit fields', () => {
    const theirs = { ...base, version: 9, updated_at: 'later', updated_by: 'x' }
    expect(compareVersions(base, base, theirs)).toEqual([])
  })
})

describe('mergeVersions', () => {
  it('keeps my changes, their other changes, and their version number', () => {
    const mine = { ...base, hours_per_day: 6, note: 'mine' }
    const theirs = { ...base, version: 2, hours_per_day: 3, end_date: '2026-03-20' }

    const merged = mergeVersions(base, mine, theirs)
    expect(merged).toMatchObject({
      version: 2,
      hours_per_day: 6, // both changed: mine wins
      note: 'mine', // only I changed
      end_date: '2026-03-20', // only they changed
    })
  })
})
