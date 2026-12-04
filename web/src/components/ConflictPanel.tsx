import type { Allocation } from '../api'
import { useLookups } from '../hooks'
import { compareVersions, mergeVersions, type ConflictField } from '../lib/conflict'

const labels: Record<ConflictField, string> = {
  person_id: 'Person',
  project_id: 'Project',
  start_date: 'Start',
  end_date: 'End',
  hours_per_day: 'Hours per day',
  note: 'Note',
}

type Props = {
  base: Allocation
  mine: Allocation
  /** null when the other person deleted the allocation. */
  theirs: Allocation | null
  busy: boolean
  onKeepMine: (merged: Allocation) => void
  onTakeTheirs: () => void
}

export function ConflictPanel({ base, mine, theirs, busy, onKeepMine, onTakeTheirs }: Props) {
  const { person, project } = useLookups()

  if (!theirs) {
    return (
      <div className="space-y-3 text-sm" role="alert">
        <p className="rounded bg-amber-50 p-2 text-amber-900">
          Someone deleted this allocation while you were editing it.
        </p>
        <button className="btn" onClick={onTakeTheirs}>
          Close
        </button>
      </div>
    )
  }

  const show = (field: ConflictField, v: unknown) => {
    if (field === 'person_id') return person.get(v as number)?.name ?? `#${v}`
    if (field === 'project_id') return project.get(v as number)?.name ?? `#${v}`
    if (v === '') return '(empty)'
    return String(v)
  }

  const rows = compareVersions(base, mine, theirs)
  const who = theirs.updated_by || 'Someone'
  const when = new Date(theirs.updated_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })

  return (
    <div className="space-y-3 text-sm" role="alert">
      <p className="rounded bg-amber-50 p-2 text-amber-900">
        {who} saved this allocation at {when}, after you opened it. Nothing of yours is saved yet.
      </p>
      <table className="w-full border-collapse">
        <thead>
          <tr>
            <th className="th">Field</th>
            <th className="th">When you opened it</th>
            <th className="th">{who}</th>
            <th className="th">You</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.field} className={r.clash ? 'bg-rose-50' : ''}>
              <td className="td font-medium">
                {labels[r.field]}
                {r.clash && <span className="ml-1 text-xs text-rose-600">both changed</span>}
              </td>
              <td className="td text-stone-500">{show(r.field, r.base)}</td>
              <td className={`td ${r.changedByThem ? 'font-semibold' : 'text-stone-400'}`}>{show(r.field, r.theirs)}</td>
              <td className={`td ${r.changedByMe ? 'font-semibold' : 'text-stone-400'}`}>{show(r.field, r.mine)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="text-xs text-stone-500">
        Keep mine saves the fields you changed on top of their version. Fields only they changed keep their value.
      </p>
      <div className="flex gap-2">
        <button className="btn-primary" disabled={busy} onClick={() => onKeepMine(mergeVersions(base, mine, theirs))}>
          Keep mine
        </button>
        <button className="btn" disabled={busy} onClick={onTakeTheirs}>
          Take theirs
        </button>
      </div>
    </div>
  )
}
