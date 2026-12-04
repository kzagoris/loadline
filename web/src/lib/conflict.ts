import type { Allocation } from '../api'

export type ConflictField = keyof Pick<
  Allocation,
  'person_id' | 'project_id' | 'start_date' | 'end_date' | 'hours_per_day' | 'note'
>

export const conflictFields: ConflictField[] = [
  'person_id',
  'project_id',
  'start_date',
  'end_date',
  'hours_per_day',
  'note',
]

export type FieldComparison = {
  field: ConflictField
  base: Allocation[ConflictField]
  mine: Allocation[ConflictField]
  theirs: Allocation[ConflictField]
  /** I changed it from what I loaded. */
  changedByMe: boolean
  /** The other person changed it from what I loaded. */
  changedByThem: boolean
  /** Both changed it to different values. */
  clash: boolean
}

/**
 * Three-way comparison for a save conflict. base is the row as I loaded
 * it, mine is my edit, theirs is the row now stored on the server.
 * Only fields that someone changed are returned.
 */
export function compareVersions(base: Allocation, mine: Allocation, theirs: Allocation): FieldComparison[] {
  const out: FieldComparison[] = []
  for (const field of conflictFields) {
    const changedByMe = mine[field] !== base[field]
    const changedByThem = theirs[field] !== base[field]
    if (!changedByMe && !changedByThem) continue
    out.push({
      field,
      base: base[field],
      mine: mine[field],
      theirs: theirs[field],
      changedByMe,
      changedByThem,
      clash: changedByMe && changedByThem && mine[field] !== theirs[field],
    })
  }
  return out
}

/**
 * "Keep mine": start from the stored row (and its version number), then
 * apply every field I changed. Fields only they changed keep their value.
 * Saving the result replaces their version only where we disagree.
 */
export function mergeVersions(base: Allocation, mine: Allocation, theirs: Allocation): Allocation {
  const merged: Allocation = { ...theirs }
  for (const field of conflictFields) {
    if (mine[field] !== base[field]) {
      ;(merged as Record<ConflictField, unknown>)[field] = mine[field]
    }
  }
  return merged
}
