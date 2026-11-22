import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { get, qs } from '@/lib/api'
import type { Building, Device, Floor, Paged, Room } from '@/lib/types'
import { Input, Select } from './ui'

/** Searchable device picker backed by server-side search (scales to thousands of devices). */
export function DevicePicker({ value, onChange, type, placeholder }: { value: number | null; onChange: (id: number | null, d?: Device) => void; type?: string; placeholder?: string }) {
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const { data: current } = useQuery({
    queryKey: ['device', value],
    queryFn: () => get<Device>(`/devices/${value}`),
    enabled: !!value,
  })
  const { data } = useQuery({
    queryKey: ['devices', 'pick', type, q],
    queryFn: () => get<Paged<Device>>('/devices' + qs({ q, type, limit: 20, sort: 'name' })),
    enabled: open,
  })
  useEffect(() => {
    if (!open) setQ('')
  }, [open])
  return (
    <div className="relative">
      <Input
        placeholder={placeholder ?? 'Qurilmani qidiring…'}
        value={open ? q : current ? `${current.name}${current.ip ? ' (' + current.ip + ')' : ''}` : ''}
        onFocus={() => setOpen(true)}
        onBlur={() => setTimeout(() => setOpen(false), 150)}
        onChange={(e) => setQ(e.target.value)}
      />
      {value && !open && (
        <button type="button" className="absolute right-2 top-1.5 text-muted hover:text-fg" onClick={() => onChange(null)}>
          ×
        </button>
      )}
      {open && (
        <div className="glass-strong absolute z-50 mt-1 max-h-60 w-full overflow-y-auto rounded-xl">
          {(data?.items ?? []).map((d) => (
            <button
              type="button"
              key={d.id}
              className="flex w-full justify-between gap-2 px-2.5 py-1.5 text-left hover:bg-panel2"
              onMouseDown={() => {
                onChange(d.id, d)
                setOpen(false)
              }}
            >
              <span className="truncate">{d.name}</span>
              <span className="font-mono text-[11px] text-muted">{d.ip ?? ''}</span>
            </button>
          ))}
          {data && data.items.length === 0 && <div className="px-2.5 py-2 text-muted">Topilmadi</div>}
        </div>
      )}
    </div>
  )
}

export function useBuildings() {
  return useQuery({ queryKey: ['buildings'], queryFn: () => get<Building[]>('/buildings') })
}
export function useFloors(buildingId: number | null | undefined) {
  return useQuery({ queryKey: ['floors', buildingId], queryFn: () => get<Floor[]>(`/buildings/${buildingId}/floors`), enabled: !!buildingId })
}
export function useRooms(floorId: number | null | undefined) {
  return useQuery({ queryKey: ['rooms', floorId], queryFn: () => get<Room[]>(`/floors/${floorId}/rooms`), enabled: !!floorId })
}

/** Building → floor cascading selector. */
export function FloorPicker({ floorId, onChange }: { floorId: number | null; onChange: (floorId: number | null) => void }) {
  const { data: buildings } = useBuildings()
  const [bid, setBid] = useState<number | null>(null)
  const { data: floors } = useFloors(bid)
  useEffect(() => {
    if (floorId && buildings && !bid) {
      // discover the building of the current floor
      Promise.all(buildings.map((b) => get<Floor[]>(`/buildings/${b.id}/floors`))).then((all) => {
        const hit = all.flat().find((f) => f.id === floorId)
        if (hit) setBid(hit.building_id)
      })
    }
  }, [floorId, buildings, bid])
  return (
    <div className="grid grid-cols-2 gap-2">
      <Select value={bid ?? ''} onChange={(e) => { setBid(e.target.value ? Number(e.target.value) : null); onChange(null) }}>
        <option value="">— bino —</option>
        {buildings?.map((b) => (
          <option key={b.id} value={b.id}>
            {b.name}
          </option>
        ))}
      </Select>
      <Select value={floorId ?? ''} onChange={(e) => onChange(e.target.value ? Number(e.target.value) : null)} disabled={!bid}>
        <option value="">— qavat —</option>
        {floors?.map((f) => (
          <option key={f.id} value={f.id}>
            {f.name}
          </option>
        ))}
      </Select>
    </div>
  )
}
