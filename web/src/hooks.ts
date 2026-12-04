import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo } from 'react'
import { api } from './api'

export function usePeople() {
  return useQuery({ queryKey: ['people'], queryFn: api.people })
}

export function useProjects() {
  return useQuery({ queryKey: ['projects'], queryFn: api.projects })
}

export function useCountries() {
  return useQuery({ queryKey: ['countries'], queryFn: api.countries, staleTime: Infinity })
}

/** Lookup maps by id, rebuilt only when the lists change. */
export function useLookups() {
  const people = usePeople()
  const projects = useProjects()
  return useMemo(
    () => ({
      person: new Map((people.data ?? []).map((p) => [p.id, p])),
      project: new Map((projects.data ?? []).map((p) => [p.id, p])),
      people: people.data ?? [],
      projects: projects.data ?? [],
    }),
    [people.data, projects.data],
  )
}

/** Anything that changes allocations or time off makes reports stale. */
export function useInvalidatePlan() {
  const qc = useQueryClient()
  return () => {
    qc.invalidateQueries({ queryKey: ['allocations'] })
    qc.invalidateQueries({ queryKey: ['time-off'] })
    qc.invalidateQueries({ queryKey: ['heatmap'] })
    qc.invalidateQueries({ queryKey: ['utilisation'] })
  }
}
