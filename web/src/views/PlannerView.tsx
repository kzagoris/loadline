import { useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api, type Allocation, type AllocationInput } from '../api'
import { AllocationEditor } from '../components/AllocationEditor'
import { useInvalidatePlan, useLookups } from '../hooks'
import { addDays, isoWeek, mondayOf, parseDate, shortLabel, today } from '../lib/dates'
import { band, bandClass, hours, percent, utilisation } from '../lib/utilisation'

const DAY_PX = 9
const WEEKS = 16

function dayIndex(start: string, d: string) {
  return Math.round((parseDate(d).getTime() - parseDate(start).getTime()) / 86400000)
}

type Props = { personId: number | null; onSelectPerson: (id: number) => void }

export function PlannerView({ personId, onSelectPerson }: Props) {
  const { people, project, projects, person } = useLookups()
  const [start, setStart] = useState(() => mondayOf(today()))
  const [editing, setEditing] = useState<Allocation | AllocationInput | null>(null)
  const end = addDays(start, WEEKS * 7 - 1)
  const id = personId ?? people[0]?.id ?? 0
  const p = person.get(id)

  const allocations = useQuery({
    queryKey: ['allocations', id, start, end],
    queryFn: () => api.allocations({ person_id: id, from: start, to: end }),
    enabled: id > 0,
  })
  const timeOff = useQuery({
    queryKey: ['time-off', id, start, end],
    queryFn: () => api.timeOff({ person_id: id, from: start, to: end }),
    enabled: id > 0,
  })
  const holidays = useQuery({
    queryKey: ['holidays', p?.country_code, start, end],
    queryFn: () => api.holidays({ country: p!.country_code, from: start, to: end }),
    enabled: !!p,
  })
  // The same query as the heatmap view, so switching tabs reuses the cache.
  const heatmap = useQuery({
    queryKey: ['heatmap', start, end],
    queryFn: () => api.heatmap(start, end),
  })
  const weekly = heatmap.data?.rows.find((r) => r.person_id === id)

  const weeks = Array.from({ length: WEEKS }, (_, i) => addDays(start, i * 7))
  const width = WEEKS * 7 * DAY_PX

  if (!p) {
    return <p className="p-4 text-sm text-stone-500">No people yet. Add someone on the People tab or run the seed.</p>
  }

  const newAllocation = (): AllocationInput => ({
    person_id: id,
    project_id: projects.find((x) => !x.archived)?.id ?? 0,
    start_date: start,
    end_date: addDays(start, 4),
    hours_per_day: 4,
    note: '',
  })

  return (
    <div className="space-y-4 p-4">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <select className="input" value={id} onChange={(e) => onSelectPerson(Number(e.target.value))}>
          {people
            .filter((x) => !x.archived)
            .map((x) => (
              <option key={x.id} value={x.id}>
                {x.name}
              </option>
            ))}
        </select>
        <span className="text-xs text-stone-500">
          {p.country_code}, {hours(p.weekly_hours)} h a week ({hours(p.weekly_hours / 5)} h a working day)
        </span>
        <button className="btn ml-4" onClick={() => setStart(addDays(start, -28))} aria-label="Back four weeks">
          ←
        </button>
        <button className="btn" onClick={() => setStart(mondayOf(today()))}>
          This week
        </button>
        <button className="btn" onClick={() => setStart(addDays(start, 28))} aria-label="Forward four weeks">
          →
        </button>
        <button className="btn-primary ml-auto" onClick={() => setEditing(newAllocation())}>
          New allocation
        </button>
      </div>

      <div className="overflow-x-auto rounded border border-stone-200 bg-white">
        <div style={{ width: width + 200 }} className="text-xs">
          <div className="flex border-b border-stone-200 bg-stone-100 text-stone-600">
            <div className="w-[200px] shrink-0 px-2 py-1 font-semibold">Week</div>
            {weeks.map((w) => (
              <div key={w} style={{ width: 7 * DAY_PX }} className="border-l border-stone-200 px-1 py-1">
                W{isoWeek(w)} · {shortLabel(w)}
              </div>
            ))}
          </div>
          <div className="flex border-b border-stone-200">
            <div className="w-[200px] shrink-0 px-2 py-1 font-semibold">Planned / capacity</div>
            {weeks.map((w, i) => {
              const c = weekly?.cells[i]
              return (
                <div
                  key={w}
                  style={{ width: 7 * DAY_PX }}
                  className={`border-l border-white px-1 py-1 ${c ? bandClass[band(c.allocated, c.capacity)] : ''}`}
                  title={c ? `${percent(utilisation(c.allocated, c.capacity))}` : ''}
                >
                  {c ? `${hours(c.allocated)}/${hours(c.capacity)}` : ''}
                </div>
              )
            })}
          </div>

          <Lane label="Holidays">
            {(holidays.data ?? []).map((h) => (
              <Block key={h.day} start={start} from={h.day} to={h.day} className="bg-amber-300" title={h.name} />
            ))}
          </Lane>
          <Lane label="Time off">
            {(timeOff.data ?? []).map((t) => (
              <Block
                key={t.id}
                start={start}
                from={t.start_date}
                to={t.end_date}
                className="bg-stone-400"
                title={`${t.reason || 'Time off'}: ${t.start_date} to ${t.end_date}`}
              />
            ))}
          </Lane>
          {(allocations.data ?? []).map((a) => {
            const pr = project.get(a.project_id)
            return (
              <Lane key={a.id} label={pr?.name ?? `Project ${a.project_id}`} sub={`${hours(a.hours_per_day)} h/day`}>
                <Block
                  start={start}
                  from={a.start_date}
                  to={a.end_date}
                  className="cursor-pointer text-white hover:opacity-80"
                  style={{ background: pr?.color }}
                  title={`${a.start_date} to ${a.end_date}, ${a.hours_per_day} h a day${a.note ? `. ${a.note}` : ''}`}
                  onClick={() => setEditing(a)}
                  text={a.note}
                />
              </Lane>
            )
          })}
          {allocations.data?.length === 0 && <p className="px-2 py-3 text-stone-500">Nothing planned in these weeks.</p>}
        </div>
      </div>

      <TimeOffForm personId={id} />

      {editing && <AllocationEditor initial={editing} onClose={() => setEditing(null)} />}
    </div>
  )
}

function Lane({ label, sub, children }: { label: string; sub?: string; children: React.ReactNode }) {
  return (
    <div className="flex h-7 items-center border-b border-stone-100">
      <div className="w-[200px] shrink-0 truncate px-2" title={label}>
        {label} {sub && <span className="text-stone-400">{sub}</span>}
      </div>
      <div className="relative h-full flex-1">{children}</div>
    </div>
  )
}

function Block(props: {
  start: string
  from: string
  to: string
  className: string
  title: string
  style?: React.CSSProperties
  onClick?: () => void
  text?: string
}) {
  const total = WEEKS * 7
  const a = Math.max(0, dayIndex(props.start, props.from))
  const b = Math.min(total - 1, dayIndex(props.start, props.to))
  if (b < 0 || a > total - 1) return null
  return (
    <div
      className={`absolute top-1 bottom-1 truncate rounded-sm px-1 text-[10px] leading-5 ${props.className}`}
      style={{ left: a * DAY_PX, width: (b - a + 1) * DAY_PX - 1, ...props.style }}
      title={props.title}
      onClick={props.onClick}
    >
      {props.text}
    </div>
  )
}

function TimeOffForm({ personId }: { personId: number }) {
  const invalidate = useInvalidatePlan()
  const [from, setFrom] = useState(today())
  const [to, setTo] = useState(today())
  const [reason, setReason] = useState('')
  const list = useQuery({
    queryKey: ['time-off', personId, 'list'],
    queryFn: () => api.timeOff({ person_id: personId, from: addDays(today(), -365), to: addDays(today(), 365) }),
  })
  const create = useMutation({
    mutationFn: () => api.createTimeOff({ person_id: personId, start_date: from, end_date: to, reason }),
    onSuccess: () => (invalidate(), setReason('')),
  })
  const remove = useMutation({ mutationFn: api.deleteTimeOff, onSuccess: invalidate })

  return (
    <section className="max-w-2xl rounded border border-stone-200 bg-white p-3 text-sm">
      <h2 className="mb-2 font-semibold">Time off</h2>
      <form
        className="mb-3 flex flex-wrap items-center gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          create.mutate()
        }}
      >
        <input type="date" className="input" value={from} onChange={(e) => setFrom(e.target.value)} aria-label="Time off from" />
        <input type="date" className="input" value={to} onChange={(e) => setTo(e.target.value)} aria-label="Time off to" />
        <input className="input flex-1" placeholder="Reason" value={reason} onChange={(e) => setReason(e.target.value)} />
        <button className="btn-primary" disabled={create.isPending}>
          Add
        </button>
        {create.error && <span className="text-rose-600">{String(create.error.message)}</span>}
      </form>
      <ul className="divide-y divide-stone-100">
        {(list.data ?? []).map((t) => (
          <li key={t.id} className="flex items-center gap-2 py-1">
            <span className="w-56">
              {t.start_date} to {t.end_date}
            </span>
            <span className="flex-1 text-stone-500">{t.reason}</span>
            <button className="text-xs text-rose-600 hover:underline" onClick={() => remove.mutate(t.id)}>
              Remove
            </button>
          </li>
        ))}
        {list.data?.length === 0 && <li className="py-1 text-stone-500">None in the last or next year.</li>}
      </ul>
    </section>
  )
}
