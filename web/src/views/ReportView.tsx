import { useQuery } from '@tanstack/react-query'
import { Fragment, useMemo, useState } from 'react'
import { api, type UtilisationReport } from '../api'
import { endOfMonth, endOfQuarter, startOfMonth, startOfQuarter, today } from '../lib/dates'
import { band, bandClass, hours, percent, utilisation } from '../lib/utilisation'

type PersonSort = 'name' | 'utilisation' | 'free'

export function ReportView() {
  const t = today()
  const [from, setFrom] = useState(startOfQuarter(t))
  const [to, setTo] = useState(endOfQuarter(t))

  const query = useQuery({
    queryKey: ['utilisation', from, to],
    queryFn: () => api.utilisation(from, to),
    placeholderData: (prev) => prev,
    enabled: from <= to,
  })

  return (
    <div className="space-y-4 p-4">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <button className="btn" onClick={() => (setFrom(startOfMonth(t)), setTo(endOfMonth(t)))}>
          This month
        </button>
        <button className="btn" onClick={() => (setFrom(startOfQuarter(t)), setTo(endOfQuarter(t)))}>
          This quarter
        </button>
        <input type="date" className="input" value={from} onChange={(e) => setFrom(e.target.value)} aria-label="From" />
        <span>to</span>
        <input type="date" className="input" value={to} onChange={(e) => setTo(e.target.value)} aria-label="To" />
        {query.isFetching && <span className="text-xs text-stone-500">loading</span>}
      </div>
      {query.error && <p className="text-sm text-rose-600">{String(query.error)}</p>}
      {query.data && <ReportTables report={query.data} />}
    </div>
  )
}

export function ReportTables({ report }: { report: UtilisationReport }) {
  const [personSort, setPersonSort] = useState<PersonSort>('utilisation')
  const [filter, setFilter] = useState('')
  const [open, setOpen] = useState<number | null>(null)

  const totals = useMemo(() => {
    const capacity = report.people.reduce((s, p) => s + p.capacity, 0)
    const allocated = report.people.reduce((s, p) => s + p.allocated, 0)
    return { capacity, allocated }
  }, [report])

  const people = useMemo(() => {
    const q = filter.trim().toLowerCase()
    const list = report.people.filter((p) => !q || p.name.toLowerCase().includes(q))
    const u = (p: (typeof list)[number]) => utilisation(p.allocated, p.capacity) ?? -1
    if (personSort === 'name') list.sort((a, b) => a.name.localeCompare(b.name))
    if (personSort === 'utilisation') list.sort((a, b) => u(b) - u(a))
    if (personSort === 'free') list.sort((a, b) => b.capacity - b.allocated - (a.capacity - a.allocated))
    return list
  }, [report, filter, personSort])

  const projects = useMemo(() => [...report.projects].sort((a, b) => b.allocated - a.allocated), [report])
  const names = useMemo(() => new Map(report.people.map((p) => [p.person_id, p.name])), [report])

  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <section className="rounded border border-stone-200 bg-white">
        <header className="flex items-center gap-2 border-b border-stone-200 px-3 py-2">
          <h2 className="text-sm font-semibold">By person</h2>
          <span className="text-xs text-stone-500">
            {hours(Math.round(totals.allocated))} h planned of {hours(Math.round(totals.capacity))} h,{' '}
            {percent(utilisation(totals.allocated, totals.capacity))}
          </span>
          <input
            className="input ml-auto w-40"
            placeholder="Filter"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
          <select className="input" value={personSort} onChange={(e) => setPersonSort(e.target.value as PersonSort)}>
            <option value="utilisation">Busiest first</option>
            <option value="free">Most free hours</option>
            <option value="name">Name</option>
          </select>
        </header>
        <div className="max-h-[70vh] overflow-auto">
          <table className="w-full border-collapse">
            <thead>
              <tr>
                <th className="th">Person</th>
                <th className="th text-right">Capacity</th>
                <th className="th text-right">Planned</th>
                <th className="th text-right">Free</th>
                <th className="th w-40">Utilisation</th>
              </tr>
            </thead>
            <tbody>
              {people.map((p) => {
                const u = utilisation(p.allocated, p.capacity)
                return (
                  <tr key={p.person_id}>
                    <td className="td truncate">{p.name}</td>
                    <td className="td text-right">{hours(p.capacity)}</td>
                    <td className="td text-right">{hours(p.allocated)}</td>
                    <td className={`td text-right ${p.capacity - p.allocated < 0 ? 'text-rose-600' : ''}`}>
                      {hours(Math.round((p.capacity - p.allocated) * 10) / 10)}
                    </td>
                    <td className="td">
                      <Bar allocated={p.allocated} capacity={p.capacity} label={percent(u)} />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </section>

      <section className="rounded border border-stone-200 bg-white">
        <header className="border-b border-stone-200 px-3 py-2">
          <h2 className="text-sm font-semibold">By project</h2>
          <p className="text-xs text-stone-500">
            Share of time is the project's hours divided by the capacity of the people on it. Click a row for people.
          </p>
        </header>
        <div className="max-h-[70vh] overflow-auto">
          <table className="w-full border-collapse">
            <thead>
              <tr>
                <th className="th">Project</th>
                <th className="th text-right">Planned</th>
                <th className="th text-right">People</th>
                <th className="th text-right">Of total</th>
                <th className="th w-40">Share of their time</th>
              </tr>
            </thead>
            <tbody>
              {projects.map((p) => (
                <Fragment key={p.project_id}>
                  <tr
                    className="cursor-pointer hover:bg-stone-50"
                    onClick={() => setOpen(open === p.project_id ? null : p.project_id)}
                  >
                    <td className="td">
                      <span className="mr-2 inline-block h-2.5 w-2.5 rounded-full" style={{ background: p.color }} />
                      {p.name}
                    </td>
                    <td className="td text-right">{hours(p.allocated)}</td>
                    <td className="td text-right">{p.people}</td>
                    <td className="td text-right">{percent(utilisation(p.allocated, totals.allocated))}</td>
                    <td className="td">
                      <Bar
                        allocated={p.allocated}
                        capacity={p.people_capacity}
                        label={percent(utilisation(p.allocated, p.people_capacity))}
                        neutral
                      />
                    </td>
                  </tr>
                  {open === p.project_id &&
                    report.cells
                      .filter((c) => c.project_id === p.project_id)
                      .sort((a, b) => b.allocated - a.allocated)
                      .map((c) => (
                        <tr key={`${p.project_id}-${c.person_id}`} className="bg-stone-50 text-xs">
                          <td className="td pl-8">{names.get(c.person_id) ?? `#${c.person_id}`}</td>
                          <td className="td text-right">{hours(c.allocated)}</td>
                          <td className="td" colSpan={3} />
                        </tr>
                      ))}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  )
}

function Bar({
  allocated,
  capacity,
  label,
  neutral = false,
}: {
  allocated: number
  capacity: number
  label: string
  neutral?: boolean
}) {
  const u = utilisation(allocated, capacity) ?? 0
  const cls = neutral ? 'bg-indigo-400' : bandClass[band(allocated, capacity)].split(' ')[0]
  return (
    <div className="flex items-center gap-2">
      <div className="h-2.5 flex-1 overflow-hidden rounded bg-stone-100">
        <div className={`h-full ${cls}`} style={{ width: `${Math.min(u, 1) * 100}%` }} />
      </div>
      <span className="w-10 text-right text-xs">{label}</span>
    </div>
  )
}
