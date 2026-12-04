import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { HeatmapCell, UtilisationReport } from '../api'
import { rowTotals } from '../lib/utilisation'
import { ReportTables } from './ReportView'

const report: UtilisationReport = {
  from: '2026-03-02',
  to: '2026-03-08',
  people: [
    { person_id: 1, name: 'Kostas', capacity: 50, allocated: 54 },
    { person_id: 2, name: 'Maria', capacity: 40, allocated: 20 },
    { person_id: 3, name: 'Nikos', capacity: 0, allocated: 0 },
  ],
  projects: [
    { project_id: 10, name: 'Day job', color: '#000', allocated: 40, people: 1, people_capacity: 50 },
    { project_id: 11, name: 'Freelance bid', color: '#f00', allocated: 34, people: 2, people_capacity: 90 },
  ],
  cells: [
    { person_id: 1, project_id: 10, allocated: 40 },
    { person_id: 1, project_id: 11, allocated: 14 },
    { person_id: 2, project_id: 11, allocated: 20 },
  ],
}

describe('ReportTables', () => {
  it('sorts people by utilisation and shows over-allocation', () => {
    render(<ReportTables report={report} />)
    const rows = screen.getAllByRole('row').filter((r) => within(r).queryByText(/Kostas|Maria|Nikos/))
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringContaining('Kostas'),
      expect.stringContaining('Maria'),
      expect.stringContaining('Nikos'),
    ])
    expect(within(rows[0]).getByText('108%')).toBeInTheDocument()
    expect(within(rows[0]).getByText('-4')).toHaveClass('text-rose-600')
    expect(within(rows[2]).getByText('n/a')).toBeInTheDocument()
    expect(screen.getByText(/74 h planned of 90 h, 82%/)).toBeInTheDocument()
  })

  it('expands a project into the people on it', async () => {
    const user = userEvent.setup()
    render(<ReportTables report={report} />)
    await user.click(screen.getByText('Freelance bid'))
    const projectTable = screen.getAllByRole('table')[1]
    expect(within(projectTable).getByText('Kostas')).toBeInTheDocument()
    expect(within(projectTable).getByText('Maria')).toBeInTheDocument()
  })
})

describe('rowTotals', () => {
  it('sums a heatmap row', () => {
    const cells: HeatmapCell[] = [
      { capacity: 40, allocated: 30 },
      { capacity: 0, allocated: 0 },
      { capacity: 32, allocated: 42 },
    ]
    expect(rowTotals(cells)).toEqual({ capacity: 72, allocated: 72, utilisation: 1 })
  })
})
