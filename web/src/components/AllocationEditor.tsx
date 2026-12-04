import { useState } from 'react'
import { api, ApiError, ConflictError, type Allocation, type AllocationInput } from '../api'
import { useInvalidatePlan, useLookups } from '../hooks'
import { ConflictPanel } from './ConflictPanel'

type Props = {
  /** The allocation as loaded, or a draft without an id for a new one. */
  initial: Allocation | AllocationInput
  onClose: () => void
}

function isSaved(a: Allocation | AllocationInput): a is Allocation {
  return 'id' in a && typeof a.id === 'number'
}

/**
 * Edits one allocation. The save sends the version that was loaded. If
 * someone saved in between, the server answers 409 and the conflict panel
 * shows what they changed next to what I changed.
 */
export function AllocationEditor({ initial, onClose }: Props) {
  const { people, projects } = useLookups()
  const invalidate = useInvalidatePlan()
  // base is the version my edits started from. It moves forward when I
  // resolve a conflict, so a second conflict compares against the right row.
  const [base, setBase] = useState(initial)
  const [draft, setDraft] = useState(initial)
  const [conflict, setConflict] = useState<{ theirs: Allocation | null } | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const set = <K extends keyof AllocationInput>(k: K, v: AllocationInput[K]) => setDraft({ ...draft, [k]: v })

  async function run(action: () => Promise<unknown>) {
    setBusy(true)
    setError('')
    try {
      await action()
      invalidate()
      onClose()
    } catch (e) {
      if (e instanceof ConflictError) {
        setConflict({ theirs: e.current })
      } else if (e instanceof ApiError && e.status === 404) {
        setConflict({ theirs: null })
      } else {
        setError(e instanceof Error ? e.message : String(e))
      }
    } finally {
      setBusy(false)
    }
  }

  const save = (a: Allocation | AllocationInput) =>
    run(() => (isSaved(a) ? api.updateAllocation(a) : api.createAllocation(a)))

  const remove = () => isSaved(draft) && run(() => api.deleteAllocation(draft))

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center bg-black/30 pt-20" onClick={onClose}>
      <div className="w-[34rem] rounded-lg bg-white p-4 shadow-xl" onClick={(e) => e.stopPropagation()}>
        <h2 className="mb-3 text-sm font-semibold">{isSaved(initial) ? 'Edit allocation' : 'New allocation'}</h2>

        {conflict && isSaved(base) && isSaved(draft) ? (
          <ConflictPanel
            base={base}
            mine={draft}
            theirs={conflict.theirs}
            busy={busy}
            onKeepMine={(merged) => {
              setBase(conflict.theirs!)
              setDraft(merged)
              setConflict(null)
              save(merged)
            }}
            onTakeTheirs={() => {
              invalidate()
              onClose()
            }}
          />
        ) : (
          <form
            className="grid grid-cols-2 gap-3 text-sm"
            onSubmit={(e) => {
              e.preventDefault()
              save(draft)
            }}
          >
            <label className="col-span-1 flex flex-col gap-1">
              Person
              <select
                className="input"
                value={draft.person_id}
                onChange={(e) => set('person_id', Number(e.target.value))}
              >
                {people.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="col-span-1 flex flex-col gap-1">
              Project
              <select
                className="input"
                value={draft.project_id}
                onChange={(e) => set('project_id', Number(e.target.value))}
              >
                {projects
                  .filter((p) => !p.archived || p.id === draft.project_id)
                  .map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
              </select>
            </label>
            <label className="flex flex-col gap-1">
              Start
              <input
                type="date"
                className="input"
                value={draft.start_date}
                onChange={(e) => set('start_date', e.target.value)}
                required
              />
            </label>
            <label className="flex flex-col gap-1">
              End
              <input
                type="date"
                className="input"
                value={draft.end_date}
                onChange={(e) => set('end_date', e.target.value)}
                required
              />
            </label>
            <label className="flex flex-col gap-1">
              Hours per working day
              <input
                type="number"
                step="0.25"
                min="0.25"
                max="24"
                className="input"
                value={draft.hours_per_day}
                onChange={(e) => set('hours_per_day', Number(e.target.value))}
                required
              />
            </label>
            <label className="flex flex-col gap-1">
              Note
              <input className="input" value={draft.note} onChange={(e) => set('note', e.target.value)} />
            </label>
            {isSaved(initial) && (
              <p className="col-span-2 text-xs text-stone-500">
                Version {initial.version}
                {initial.updated_by && `, last saved by ${initial.updated_by}`}
              </p>
            )}
            {error && <p className="col-span-2 text-sm text-rose-600">{error}</p>}
            <div className="col-span-2 flex gap-2">
              <button type="submit" className="btn-primary" disabled={busy}>
                Save
              </button>
              <button type="button" className="btn" onClick={onClose}>
                Cancel
              </button>
              {isSaved(initial) && (
                <button type="button" className="btn ml-auto text-rose-600" onClick={remove} disabled={busy}>
                  Delete
                </button>
              )}
            </div>
          </form>
        )}
      </div>
    </div>
  )
}
