// Utilisation display rules shared by the heatmap and the report.

import type { HeatmapCell } from '../api'

/** allocated / capacity, or null when there is no capacity to fill. */
export function utilisation(allocated: number, capacity: number): number | null {
  if (capacity <= 0) return null
  return allocated / capacity
}

export type Band = 'none' | 'idle' | 'low' | 'good' | 'full' | 'over'

/**
 * Bands for colouring. "full" is 90 to 100 percent, "over" is anything
 * above 100. A week with no capacity but allocated hours is "over",
 * because work is planned on days nobody is available.
 */
export function band(allocated: number, capacity: number): Band {
  const u = utilisation(allocated, capacity)
  if (u === null) return allocated > 0 ? 'over' : 'none'
  if (u === 0) return 'idle'
  if (u < 0.6) return 'low'
  if (u < 0.9) return 'good'
  if (u <= 1.0001) return 'full'
  return 'over'
}

export const bandClass: Record<Band, string> = {
  none: 'bg-stone-100 text-stone-400',
  idle: 'bg-white text-stone-400',
  low: 'bg-sky-100 text-sky-900',
  good: 'bg-emerald-200 text-emerald-950',
  full: 'bg-emerald-500 text-white',
  over: 'bg-rose-500 text-white',
}

export const bandLabel: Record<Band, string> = {
  none: 'No capacity',
  idle: 'Nothing planned',
  low: 'Under 60%',
  good: '60 to 90%',
  full: '90 to 100%',
  over: 'Over capacity',
}

export function percent(u: number | null): string {
  if (u === null) return 'n/a'
  return `${Math.round(u * 100)}%`
}

export function hours(h: number): string {
  return Number.isInteger(h) ? `${h}` : h.toFixed(1)
}

/** Sums of a row over the visible weeks, for sorting and the total column. */
export function rowTotals(cells: HeatmapCell[]) {
  let capacity = 0
  let allocated = 0
  for (const c of cells) {
    capacity += c.capacity
    allocated += c.allocated
  }
  return { capacity, allocated, utilisation: utilisation(allocated, capacity) }
}
