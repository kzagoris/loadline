// Calendar dates as "YYYY-MM-DD" strings, computed in UTC so that time
// zones and daylight saving never shift a day.

export function parseDate(s: string): Date {
  const [y, m, d] = s.split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d))
}

export function formatDate(d: Date): string {
  return d.toISOString().slice(0, 10)
}

export function today(): string {
  const now = new Date()
  return formatDate(new Date(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())))
}

export function addDays(s: string, n: number): string {
  const d = parseDate(s)
  d.setUTCDate(d.getUTCDate() + n)
  return formatDate(d)
}

/** Monday of the ISO week that contains s. */
export function mondayOf(s: string): string {
  const d = parseDate(s)
  const offset = (d.getUTCDay() + 6) % 7
  return addDays(s, -offset)
}

export function startOfMonth(s: string): string {
  return s.slice(0, 8) + '01'
}

export function endOfMonth(s: string): string {
  const d = parseDate(startOfMonth(s))
  d.setUTCMonth(d.getUTCMonth() + 1)
  d.setUTCDate(0)
  return formatDate(d)
}

export function startOfQuarter(s: string): string {
  const d = parseDate(s)
  const m = Math.floor(d.getUTCMonth() / 3) * 3
  return formatDate(new Date(Date.UTC(d.getUTCFullYear(), m, 1)))
}

export function endOfQuarter(s: string): string {
  const start = parseDate(startOfQuarter(s))
  start.setUTCMonth(start.getUTCMonth() + 3)
  start.setUTCDate(0)
  return formatDate(start)
}

const short = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' })

/** "6 Apr" */
export function shortLabel(s: string): string {
  return short.format(parseDate(s))
}

/** ISO week number, for column headers. */
export function isoWeek(s: string): number {
  const thursday = parseDate(addDays(mondayOf(s), 3))
  const yearStart = new Date(Date.UTC(thursday.getUTCFullYear(), 0, 1))
  return Math.ceil(((thursday.getTime() - yearStart.getTime()) / 86400000 + 1) / 7)
}

export function overlaps(aStart: string, aEnd: string, bStart: string, bEnd: string): boolean {
  return aStart <= bEnd && aEnd >= bStart
}
