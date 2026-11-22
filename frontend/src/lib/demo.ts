import { useQuery } from '@tanstack/react-query'
import { get } from './api'

export interface DemoInfo {
  enabled: boolean
  devices: number
  buildings: number
  alerts: number
  state: 'idle' | 'working'
  action?: 'on' | 'off'
  error?: string
  at?: string
}

/** Demo-mode status; polls quickly while the worker is loading or removing data. */
export function useDemo() {
  return useQuery({
    queryKey: ['demo'],
    queryFn: () => get<DemoInfo>('/demo'),
    refetchInterval: (q) => (q.state.data?.state === 'working' ? 2000 : 60_000),
  })
}
