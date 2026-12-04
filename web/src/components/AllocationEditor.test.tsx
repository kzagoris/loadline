import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Allocation } from '../api'
import { AllocationEditor } from './AllocationEditor'

const loaded: Allocation = {
  id: 7,
  person_id: 1,
  project_id: 2,
  start_date: '2026-03-02',
  end_date: '2026-03-13',
  hours_per_day: 4,
  note: '',
  version: 1,
  updated_at: '2026-03-01T10:00:00Z',
  updated_by: 'seed',
}

const theirs: Allocation = {
  ...loaded,
  version: 2,
  end_date: '2026-03-20',
  hours_per_day: 3,
  updated_at: '2026-03-02T09:30:00Z',
  updated_by: 'Maria',
}

function json(status: number, body: unknown) {
  return Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))
}

let puts: Allocation[] = []

beforeEach(() => {
  puts = []
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      if (url === '/api/people') {
        return json(200, [{ id: 1, name: 'Kostas', email: '', country_code: 'CY', weekly_hours: 50, archived: false }])
      }
      if (url === '/api/projects') {
        return json(200, [{ id: 2, name: 'Databases course', client: '', color: '#16a34a', archived: false }])
      }
      if (url === '/api/allocations/7' && init?.method === 'PUT') {
        const body = JSON.parse(String(init.body)) as Allocation
        puts.push(body)
        if (body.version === 1) {
          return json(409, { error: 'conflict', current: theirs, changes: [] })
        }
        return json(200, { ...body, version: body.version + 1 })
      }
      return json(404, { error: 'not found' })
    }),
  )
})

afterEach(() => vi.unstubAllGlobals())

function renderEditor(onClose = vi.fn()) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <AllocationEditor initial={loaded} onClose={onClose} />
    </QueryClientProvider>,
  )
  return onClose
}

describe('AllocationEditor conflicts', () => {
  it('shows what changed and saves my fields on top of their version', async () => {
    const user = userEvent.setup()
    const onClose = renderEditor()

    const hoursInput = screen.getByLabelText('Hours per working day')
    await user.clear(hoursInput)
    await user.type(hoursInput, '6')
    await user.type(screen.getByLabelText('Note'), 'mine')
    await user.click(screen.getByRole('button', { name: 'Save' }))

    // The first save sent version 1 and got a 409.
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Maria saved this allocation')
    expect(screen.getByText('both changed')).toBeInTheDocument()
    expect(puts[0].version).toBe(1)

    await user.click(screen.getByRole('button', { name: 'Keep mine' }))

    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(puts).toHaveLength(2)
    expect(puts[1]).toMatchObject({
      version: 2, // retried on their version
      hours_per_day: 6, // mine, where we both changed it
      note: 'mine', // mine
      end_date: '2026-03-20', // theirs, I did not touch it
    })
  })

  it('discards my edit when I take theirs', async () => {
    const user = userEvent.setup()
    const onClose = renderEditor()

    await user.type(screen.getByLabelText('Note'), 'mine')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await screen.findByRole('alert')
    await user.click(screen.getByRole('button', { name: 'Take theirs' }))

    expect(onClose).toHaveBeenCalled()
    expect(puts).toHaveLength(1)
  })
})
