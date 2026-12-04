import { useState } from 'react'
import { currentUser, setCurrentUser } from './api'
import { HeatmapView } from './views/HeatmapView'
import { PeopleView } from './views/PeopleView'
import { PlannerView } from './views/PlannerView'
import { ProjectsView } from './views/ProjectsView'
import { ReportView } from './views/ReportView'

const tabs = ['Heatmap', 'Planner', 'Report', 'People', 'Projects'] as const
type Tab = (typeof tabs)[number]

export default function App() {
  const [tab, setTab] = useState<Tab>('Heatmap')
  const [personId, setPersonId] = useState<number | null>(null)
  const [user, setUser] = useState(currentUser())

  const openPerson = (id: number) => {
    setPersonId(id)
    setTab('Planner')
  }

  return (
    <div className="flex h-screen flex-col">
      <header className="flex items-center gap-6 border-b border-stone-200 bg-white px-4 py-2">
        <h1 className="text-base font-semibold tracking-tight">Loadline</h1>
        <nav className="flex gap-1">
          {tabs.map((t) => (
            <button
              key={t}
              onClick={() => setTab(t)}
              className={`rounded px-3 py-1 text-sm ${
                tab === t ? 'bg-stone-900 text-white' : 'text-stone-600 hover:bg-stone-100'
              }`}
            >
              {t}
            </button>
          ))}
        </nav>
        <label className="ml-auto flex items-center gap-2 text-xs text-stone-500">
          Editing as
          <input
            className="input w-32"
            placeholder="your name"
            value={user}
            onChange={(e) => {
              setUser(e.target.value)
              setCurrentUser(e.target.value)
            }}
          />
        </label>
      </header>
      <main className="min-h-0 flex-1 overflow-auto">
        {tab === 'Heatmap' && <HeatmapView onOpenPerson={openPerson} />}
        {tab === 'Planner' && <PlannerView personId={personId} onSelectPerson={setPersonId} />}
        {tab === 'Report' && <ReportView />}
        {tab === 'People' && <PeopleView onOpenPerson={openPerson} />}
        {tab === 'Projects' && <ProjectsView />}
      </main>
    </div>
  )
}
