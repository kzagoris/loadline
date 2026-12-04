import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api, type Person } from '../api'
import { useCountries, usePeople } from '../hooks'

export function PeopleView({ onOpenPerson }: { onOpenPerson: (id: number) => void }) {
  const qc = useQueryClient()
  const people = usePeople()
  const countries = useCountries()
  const [filter, setFilter] = useState('')
  const [form, setForm] = useState({ name: '', email: '', country_code: 'CY', weekly_hours: 40 })

  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['people'] })
    qc.invalidateQueries({ queryKey: ['heatmap'] })
    qc.invalidateQueries({ queryKey: ['utilisation'] })
  }
  const create = useMutation({
    mutationFn: () => api.createPerson(form),
    onSuccess: () => (refresh(), setForm({ ...form, name: '', email: '' })),
  })
  const update = useMutation({ mutationFn: api.updatePerson, onSuccess: refresh })

  const q = filter.trim().toLowerCase()
  const list = (people.data ?? []).filter((p) => !q || p.name.toLowerCase().includes(q))

  return (
    <div className="space-y-4 p-4 text-sm">
      <form
        className="flex flex-wrap items-end gap-2 rounded border border-stone-200 bg-white p-3"
        onSubmit={(e) => {
          e.preventDefault()
          create.mutate()
        }}
      >
        <label className="flex flex-col gap-1">
          Name
          <input className="input" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required />
        </label>
        <label className="flex flex-col gap-1">
          Email
          <input className="input" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
        </label>
        <label className="flex flex-col gap-1">
          Country
          <CountrySelect
            value={form.country_code}
            countries={countries.data}
            onChange={(v) => setForm({ ...form, country_code: v })}
          />
        </label>
        <label className="flex flex-col gap-1">
          Hours a week
          <input
            type="number"
            step="0.5"
            className="input w-24"
            value={form.weekly_hours}
            onChange={(e) => setForm({ ...form, weekly_hours: Number(e.target.value) })}
          />
        </label>
        <button className="btn-primary">Add person</button>
        {create.error && <span className="text-rose-600">{create.error.message}</span>}
      </form>

      <div className="rounded border border-stone-200 bg-white">
        <div className="border-b border-stone-200 p-2">
          <input className="input w-60" placeholder="Filter" value={filter} onChange={(e) => setFilter(e.target.value)} />
          <span className="ml-2 text-xs text-stone-500">{list.length} people</span>
        </div>
        <div className="max-h-[65vh] overflow-auto">
          <table className="w-full border-collapse">
            <thead>
              <tr>
                <th className="th">Name</th>
                <th className="th">Country</th>
                <th className="th">Hours a week</th>
                <th className="th">Archived</th>
                <th className="th" />
              </tr>
            </thead>
            <tbody>
              {list.slice(0, 1000).map((p) => (
                <PersonRow
                  key={p.id}
                  person={p}
                  countries={countries.data}
                  onSave={(next) => update.mutate(next)}
                  onOpen={() => onOpenPerson(p.id)}
                />
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}

function PersonRow({
  person,
  countries,
  onSave,
  onOpen,
}: {
  person: Person
  countries?: Record<string, string>
  onSave: (p: Person) => void
  onOpen: () => void
}) {
  return (
    <tr className={person.archived ? 'text-stone-400' : ''}>
      <td className="td">
        <button className="hover:text-indigo-700" onClick={onOpen}>
          {person.name}
        </button>
      </td>
      <td className="td">
        <CountrySelect value={person.country_code} countries={countries} onChange={(v) => onSave({ ...person, country_code: v })} />
      </td>
      <td className="td">
        <input
          type="number"
          step="0.5"
          className="input w-20"
          defaultValue={person.weekly_hours}
          onBlur={(e) => Number(e.target.value) !== person.weekly_hours && onSave({ ...person, weekly_hours: Number(e.target.value) })}
          aria-label={`Weekly hours for ${person.name}`}
        />
      </td>
      <td className="td">
        <input type="checkbox" checked={person.archived} onChange={(e) => onSave({ ...person, archived: e.target.checked })} />
      </td>
      <td className="td text-right">
        <button className="text-xs text-indigo-700 hover:underline" onClick={onOpen}>
          Plan
        </button>
      </td>
    </tr>
  )
}

function CountrySelect({
  value,
  countries,
  onChange,
}: {
  value: string
  countries?: Record<string, string>
  onChange: (v: string) => void
}) {
  return (
    <select className="input" value={value} onChange={(e) => onChange(e.target.value)}>
      {Object.entries(countries ?? { [value]: value })
        .sort((a, b) => a[1].localeCompare(b[1]))
        .map(([code, name]) => (
          <option key={code} value={code}>
            {name}
          </option>
        ))}
    </select>
  )
}
