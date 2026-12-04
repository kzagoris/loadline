// Types and fetch helpers for the Go API. Dates travel as "YYYY-MM-DD".

export type Person = {
  id: number
  name: string
  email: string
  country_code: string
  weekly_hours: number
  archived: boolean
}

export type Project = {
  id: number
  name: string
  client: string
  color: string
  archived: boolean
}

export type Allocation = {
  id: number
  person_id: number
  project_id: number
  start_date: string
  end_date: string
  hours_per_day: number
  note: string
  version: number
  updated_at: string
  updated_by: string
}

export type AllocationInput = Omit<Allocation, 'id' | 'version' | 'updated_at' | 'updated_by'>

export type TimeOff = {
  id: number
  person_id: number
  start_date: string
  end_date: string
  reason: string
}

export type Holiday = { country_code: string; day: string; name: string }

export type HeatmapCell = { capacity: number; allocated: number }
export type Heatmap = {
  weeks: string[]
  rows: { person_id: number; name: string; country_code: string; cells: HeatmapCell[] }[]
}

export type UtilisationReport = {
  from: string
  to: string
  people: { person_id: number; name: string; capacity: number; allocated: number }[]
  projects: {
    project_id: number
    name: string
    color: string
    allocated: number
    people: number
    people_capacity: number
  }[]
  cells: { person_id: number; project_id: number; allocated: number }[]
}

export type FieldChange = { field: string; mine: unknown; theirs: unknown }

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

/** Thrown on 409: someone saved the allocation after it was loaded. */
export class ConflictError extends ApiError {
  current: Allocation
  changes: FieldChange[]
  constructor(current: Allocation, changes: FieldChange[]) {
    super(409, 'conflict')
    this.current = current
    this.changes = changes
  }
}

const USER_KEY = 'loadline.user'

export function currentUser(): string {
  return localStorage.getItem(USER_KEY) ?? ''
}

export function setCurrentUser(name: string) {
  localStorage.setItem(USER_KEY, name)
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: {
      'Content-Type': 'application/json',
      'X-User': currentUser(),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => ({}))
  if (res.status === 409 && data.current) {
    throw new ConflictError(data.current, data.changes ?? [])
  }
  if (!res.ok) {
    throw new ApiError(res.status, data.error ?? res.statusText)
  }
  return data as T
}

function qs(params: Record<string, string | number | undefined>) {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== '' && v !== 0) p.set(k, String(v))
  }
  return p.toString()
}

export const api = {
  people: () => request<Person[]>('GET', '/api/people'),
  createPerson: (p: Omit<Person, 'id' | 'archived'>) => request<Person>('POST', '/api/people', p),
  updatePerson: (p: Person) => request<Person>('PUT', `/api/people/${p.id}`, p),

  projects: () => request<Project[]>('GET', '/api/projects'),
  createProject: (p: Omit<Project, 'id' | 'archived'>) => request<Project>('POST', '/api/projects', p),
  updateProject: (p: Project) => request<Project>('PUT', `/api/projects/${p.id}`, p),

  countries: () => request<Record<string, string>>('GET', '/api/countries'),

  allocations: (f: { person_id?: number; project_id?: number; from: string; to: string }) =>
    request<Allocation[]>('GET', `/api/allocations?${qs(f)}`),
  createAllocation: (a: AllocationInput) => request<Allocation>('POST', '/api/allocations', a),
  /** Sends the version the user started from. Throws ConflictError on 409. */
  updateAllocation: (a: Allocation) => request<Allocation>('PUT', `/api/allocations/${a.id}`, a),
  deleteAllocation: (a: Pick<Allocation, 'id' | 'version'>) =>
    request<void>('DELETE', `/api/allocations/${a.id}?version=${a.version}`),

  timeOff: (f: { person_id?: number; from: string; to: string }) =>
    request<TimeOff[]>('GET', `/api/time-off?${qs(f)}`),
  createTimeOff: (t: Omit<TimeOff, 'id'>) => request<TimeOff>('POST', '/api/time-off', t),
  deleteTimeOff: (id: number) => request<void>('DELETE', `/api/time-off/${id}`),

  holidays: (f: { country?: string; from: string; to: string }) =>
    request<Holiday[]>('GET', `/api/holidays?${qs(f)}`),

  heatmap: (from: string, to: string) => request<Heatmap>('GET', `/api/reports/heatmap?${qs({ from, to })}`),
  utilisation: (from: string, to: string) =>
    request<UtilisationReport>('GET', `/api/reports/utilisation?${qs({ from, to })}`),
}
