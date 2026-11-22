import { useEffect } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { get } from '@/lib/api'
import type { Scene } from '@/lib/types'
import { useBuildings, useFloors } from '@/components/pickers'

/** Building/floor selection kept in the URL (?b=&f=) so 2D and 3D views stay in sync. */
export function useBuildingFloor() {
  const [sp, setSp] = useSearchParams()
  const { data: buildings } = useBuildings()
  const b = sp.get('b') ? Number(sp.get('b')) : null
  const bid = b ?? buildings?.[0]?.id ?? null
  const { data: floors } = useFloors(bid)
  const f = sp.get('f') ? Number(sp.get('f')) : null
  const fid = f && floors?.some((x) => x.id === f) ? f : (floors?.[0]?.id ?? null)

  useEffect(() => {
    if (bid && fid && (b !== bid || f !== fid)) {
      const n = new URLSearchParams(sp)
      n.set('b', String(bid))
      n.set('f', String(fid))
      setSp(n, { replace: true })
    }
  }, [bid, fid, b, f, sp, setSp])

  const select = (nb: number | null, nf: number | null) => {
    const n = new URLSearchParams(sp)
    if (nb) n.set('b', String(nb))
    else n.delete('b')
    if (nf) n.set('f', String(nf))
    else n.delete('f')
    setSp(n, { replace: true })
  }
  return {
    buildings,
    floors,
    building: buildings?.find((x) => x.id === bid) ?? null,
    floor: floors?.find((x) => x.id === fid) ?? null,
    select,
  }
}

export function useScene(floorId: number | null | undefined) {
  return useQuery({
    queryKey: ['scene', floorId],
    queryFn: () => get<Scene>(`/floors/${floorId}/scene`),
    enabled: !!floorId,
    refetchInterval: 60_000,
  })
}

export const rackTypes = new Set(['switch', 'router', 'firewall', 'windows_server', 'linux_server', 'storage', 'ups', 'nvr', 'smtp_server'])

export const roomKindColor: Record<string, string> = {
  production: '#f97316',
  packaging: '#eab308',
  warehouse: '#0ea5e9',
  cold_storage: '#67e8f9',
  loading: '#84cc16',
  lab: '#ec4899',
  canteen: '#10b981',
  office: '#8B9CFF',
  server: '#a855f7',
  technical: '#FFB454',
  corridor: '#64748b',
  other: '#14b8a6',
}

export const roomKindLabel: Record<string, string> = {
  production: 'Ishlab chiqarish sexi',
  packaging: 'Qadoqlash',
  warehouse: 'Ombor',
  cold_storage: 'Sovutish kamerasi',
  loading: 'Yuklash rampasi',
  lab: 'Laboratoriya',
  canteen: 'Oshxona',
  office: 'Ofis',
  server: 'Server xonasi',
  technical: 'Texnik zona',
  corridor: 'Yo‘lak',
  other: 'Boshqa',
}

export const shapeKindLabel: Record<string, string> = {
  wall: 'Devor',
  column: 'Ustun',
  machine: 'Uskuna / stanok',
  conveyor: 'Konveyer / liniya',
  rack: 'Stellaj',
  door: 'Eshik / darvoza',
  label: 'Yozuv',
  dock_in: 'Yuk qabul darvozasi',
  dock_out: 'Yuk jo‘natish darvozasi',
  entrance: 'Kirish',
  exit: 'Favqulodda chiqish',
  stairs: 'Zinapoya',
}

export const shapeKindColor: Record<string, string> = {
  wall: '#94a3b8',
  column: '#64748b',
  machine: '#FFB454',
  conveyor: '#78716c',
  rack: '#0ea5e9',
  door: '#42D6A0',
  label: '#e2e8f0',
  dock_in: '#64D8FF',
  dock_out: '#8B9CFF',
  entrance: '#42D6A0',
  exit: '#22c55e',
  stairs: '#cbd5e1',
}
