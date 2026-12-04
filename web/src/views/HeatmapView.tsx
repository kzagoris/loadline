import { useQuery } from '@tanstack/react-query'
import { useVirtualizer } from '@tanstack/react-virtual'
import { useMemo, useRef, useState } from 'react'
import { api, type HeatmapCell } from '../api'
import { addDays, isoWeek, mondayOf, shortLabel, today } from '../lib/dates'
import { band, bandClass, bandLabel, hours, percent, utilisation, type Band } from '../lib/utilisation'

const ROW_HEIGHT = 26
const NAME_WIDTH = 220
const CELL_WIDTH = 46

type Sort = 'name' | 'busiest' | 'free'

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

export function HeatmapView({ onOpenPerson }: { onOpenPerson: (id: number) => void }) {
  const [start, setStart] = useState(() => mondayOf(today()))
  const [weeks, setWeeks] = useState(16)
  const [search, setSearch] = useState('')
  const [country, setCountry] = useState('')
  const [sort, setSort] = useState<Sort>('name')
  const [showHours, setShowHours] = useState(false)

  const end = addDays(start, weeks * 7 - 1)
  const query = useQuery({
    queryKey: ['heatmap', start, end],
    queryFn: () => api.heatmap(start, end),
    placeholderData: (prev) => prev,
  })

  const rows = useMemo(() => {
    const data = query.data?.rows ?? []
    const q = search.trim().toLowerCase()
    const filtered = data
      .filter((r) => (!q || r.name.toLowerCase().includes(q)) && (!country || r.country_code === country))
      .map((r) => ({ ...r, totals: rowTotals(r.cells) }))
    if (sort === 'busiest') filtered.sort((a, b) => (b.totals.utilisation ?? 0) - (a.totals.utilisation ?? 0))
    if (sort === 'free') filtered.sort((a, b) => (a.totals.utilisation ?? 0) - (b.totals.utilisation ?? 0))
    return filtered
  }, [query.data, search, country, sort])

  const countries = useMemo(
    () => [...new Set((query.data?.rows ?? []).map((r) => r.country_code))].sort(),
    [query.data],
  )
  const overCount = rows.filter((r) => r.cells.some((c) => band(c.allocated, c.capacity) === 'over')).length

  const scrollRef = useRef<HTMLDivElement>(null)
  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => ROW_HEIGHT,
    overscan: 12,
  })

  const weekList = query.data?.weeks ?? []
  const gridWidth = NAME_WIDTH + weekList.length * CELL_WIDTH + 70

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-stone-200 bg-white px-4 py-2 text-sm">
        <button className="btn" onClick={() => setStart(addDays(start, -7 * 4))} aria-label="Back four weeks">
          ←
        </button>
        <button className="btn" onClick={() => setStart(mondayOf(today()))}>
          This week
        </button>
        <button className="btn" onClick={() => setStart(addDays(start, 7 * 4))} aria-label="Forward four weeks">
          →
        </button>
        <select className="input" value={weeks} onChange={(e) => setWeeks(Number(e.target.value))}>
          {[8, 16, 26, 52].map((n) => (
            <option key={n} value={n}>
              {n} weeks
            </option>
          ))}
        </select>
        <input
          className="input w-48"
          placeholder="Filter people"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <select className="input" value={country} onChange={(e) => setCountry(e.target.value)}>
          <option value="">All countries</option>
          {countries.map((c) => (
            <option key={c}>{c}</option>
          ))}
        </select>
        <select className="input" value={sort} onChange={(e) => setSort(e.target.value as Sort)}>
          <option value="name">Sort by name</option>
          <option value="busiest">Busiest first</option>
          <option value="free">Most free first</option>
        </select>
        <label className="flex items-center gap-1 text-xs">
          <input type="checkbox" checked={showHours} onChange={(e) => setShowHours(e.target.checked)} />
          Free hours instead of %
        </label>
        <span className="ml-auto text-xs text-stone-500">
          {rows.length} people, {overCount} over capacity in some week
          {query.isFetching && ' · loading'}
        </span>
      </div>

      <Legend />

      {query.error && <p className="p-4 text-sm text-rose-600">{String(query.error)}</p>}

      <div ref={scrollRef} className="min-h-0 flex-1 overflow-auto" data-testid="heatmap-scroll">
        <div style={{ width: gridWidth }}>
          <div className="sticky top-0 z-20 flex bg-stone-100 text-[11px] text-stone-600">
            <div className="sticky left-0 z-30 bg-stone-100 px-2 py-1 font-semibold" style={{ width: NAME_WIDTH }}>
              Person
            </div>
            {weekList.map((w) => (
              <div key={w} className="py-1 text-center leading-tight" style={{ width: CELL_WIDTH }} title={`Week of ${w}`}>
                <div className="font-semibold">W{isoWeek(w)}</div>
                <div>{shortLabel(w)}</div>
              </div>
            ))}
            <div className="py-1 text-center font-semibold" style={{ width: 70 }}>
              Total
            </div>
          </div>

          <div style={{ height: virtualizer.getTotalSize(), position: 'relative' }}>
            {virtualizer.getVirtualItems().map((item) => {
              const r = rows[item.index]
              return (
                <div
                  key={r.person_id}
                  className="absolute left-0 flex border-b border-white"
                  style={{ top: item.start, height: ROW_HEIGHT }}
                >
                  <button
                    className="sticky left-0 z-10 truncate border-r border-stone-200 bg-white px-2 text-left text-xs hover:text-indigo-700"
                    style={{ width: NAME_WIDTH }}
                    onClick={() => onOpenPerson(r.person_id)}
                    title={`${r.name} (${r.country_code})`}
                  >
                    {r.name} <span className="text-stone-400">{r.country_code}</span>
                  </button>
                  {r.cells.map((c, i) => (
                    <Cell key={weekList[i]} cell={c} week={weekList[i]} showHours={showHours} />
                  ))}
                  <div className="flex items-center justify-center text-xs font-medium" style={{ width: 70 }}>
                    {percent(r.totals.utilisation)}
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      </div>
    </div>
  )
}

function Cell({ cell, week, showHours }: { cell: HeatmapCell; week: string; showHours: boolean }) {
  const b: Band = band(cell.allocated, cell.capacity)
  const u = utilisation(cell.allocated, cell.capacity)
  const free = cell.capacity - cell.allocated
  const label = showHours ? (cell.capacity > 0 ? hours(Math.round(free * 10) / 10) : '') : u === null ? '' : percent(u)
  return (
    <div
      className={`m-px flex items-center justify-center rounded-sm text-[10px] ${bandClass[b]}`}
      style={{ width: CELL_WIDTH - 2 }}
      title={`Week of ${week}: ${hours(cell.allocated)} h planned of ${hours(cell.capacity)} h (${percent(u)})`}
    >
      {label}
    </div>
  )
}

function Legend() {
  const order: Band[] = ['none', 'idle', 'low', 'good', 'full', 'over']
  return (
    <div className="flex flex-wrap gap-3 border-b border-stone-200 bg-white px-4 py-1 text-[11px] text-stone-600">
      {order.map((b) => (
        <span key={b} className="flex items-center gap-1">
          <span className={`inline-block h-3 w-4 rounded-sm border border-stone-200 ${bandClass[b]}`} />
          {bandLabel[b]}
        </span>
      ))}
    </div>
  )
}
