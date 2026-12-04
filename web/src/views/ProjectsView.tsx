import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '../api'
import { useProjects } from '../hooks'

export function ProjectsView() {
  const qc = useQueryClient()
  const projects = useProjects()
  const [form, setForm] = useState({ name: '', client: '', color: '#6366f1' })
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ['projects'] })
    qc.invalidateQueries({ queryKey: ['utilisation'] })
  }
  const create = useMutation({
    mutationFn: () => api.createProject(form),
    onSuccess: () => (refresh(), setForm({ ...form, name: '', client: '' })),
  })
  const update = useMutation({ mutationFn: api.updateProject, onSuccess: refresh })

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
          Client
          <input className="input" value={form.client} onChange={(e) => setForm({ ...form, client: e.target.value })} />
        </label>
        <label className="flex flex-col gap-1">
          Colour
          <input type="color" className="h-8 w-12" value={form.color} onChange={(e) => setForm({ ...form, color: e.target.value })} />
        </label>
        <button className="btn-primary">Add project</button>
        {create.error && <span className="text-rose-600">{create.error.message}</span>}
      </form>

      <div className="max-h-[70vh] overflow-auto rounded border border-stone-200 bg-white">
        <table className="w-full border-collapse">
          <thead>
            <tr>
              <th className="th">Project</th>
              <th className="th">Client</th>
              <th className="th">Colour</th>
              <th className="th">Archived</th>
            </tr>
          </thead>
          <tbody>
            {(projects.data ?? []).map((p) => (
              <tr key={p.id} className={p.archived ? 'text-stone-400' : ''}>
                <td className="td">{p.name}</td>
                <td className="td">{p.client}</td>
                <td className="td">
                  <input
                    type="color"
                    value={p.color}
                    onChange={(e) => update.mutate({ ...p, color: e.target.value })}
                    aria-label={`Colour of ${p.name}`}
                  />
                </td>
                <td className="td">
                  <input type="checkbox" checked={p.archived} onChange={(e) => update.mutate({ ...p, archived: e.target.checked })} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
