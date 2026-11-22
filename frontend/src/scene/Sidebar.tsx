import { useEffect, useRef, useState, type ChangeEvent } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Upload, Pencil, Trash2, MapPin } from 'lucide-react'
import clsx from 'clsx'
import { api, del, get, post, put, qs, errorText } from '@/lib/api'
import { deviceTypeLabel } from '@/lib/i18n'
import { occupancyColor, statusColor } from '@/lib/format'
import { can, useApp } from '@/lib/store'
import type { Building, Device, Floor, Paged, Room } from '@/lib/types'
import { Button, ErrorBox, Field, Input, Modal, Select, SimBadge } from '@/components/ui'
import { roomKindColor, roomKindLabel } from './selection'

function useMutate() {
  const qc = useQueryClient()
  const toast = useApp((s) => s.toast)
  return { qc, toast }
}

export function BuildingFloorPanel({
  buildings, floors, building, floor, onSelect,
}: {
  buildings: Building[] | undefined
  floors: Floor[] | undefined
  building: Building | null
  floor: Floor | null
  onSelect: (b: number | null, f: number | null) => void
}) {
  const me = useApp((s) => s.me)
  const { qc, toast } = useMutate()
  const [bForm, setBForm] = useState<Building | 'new' | null>(null)
  const [fForm, setFForm] = useState<Floor | 'new' | null>(null)
  const file = useRef<HTMLInputElement>(null)
  const op = can(me, 'operator')
  const upload = async (f: File) => {
    if (!building) return
    try {
      await api(`/buildings/${building.id}/model`, { method: 'POST', body: f })
      qc.invalidateQueries({ queryKey: ['buildings'] })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('3D model yuklandi')
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }
  return (
    <div className="space-y-3">
      <div>
        <div className="label flex items-center justify-between">
          Bino
          {op && (
            <span className="flex gap-1">
              {building && (
                <button title="Tahrirlash" onClick={() => setBForm(building)}>
                  <Pencil className="h-3 w-3" />
                </button>
              )}
              <button title="Yangi bino" onClick={() => setBForm('new')}>
                <Plus className="h-3.5 w-3.5" />
              </button>
            </span>
          )}
        </div>
        <Select value={building?.id ?? ''} onChange={(e) => onSelect(Number(e.target.value) || null, null)}>
          {!buildings?.length && <option value="">— bino yo‘q —</option>}
          {buildings?.map((b) => (
            <option key={b.id} value={b.id}>
              {b.is_simulated ? '🧪 ' : ''}
              {b.name}
            </option>
          ))}
        </Select>
        {building?.is_simulated && (
          <div className="mt-1">
            <SimBadge />
          </div>
        )}
      </div>
      {building && (
        <div>
          <div className="label flex items-center justify-between">
            Qavatlar
            {op && (
              <button title="Yangi qavat" onClick={() => setFForm('new')}>
                <Plus className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
          <div className="flex flex-wrap gap-1">
            {floors?.map((f) => (
              <button
                key={f.id}
                onClick={() => onSelect(building.id, f.id)}
                onDoubleClick={() => op && setFForm(f)}
                title={`${f.name} · ${f.devices} qurilma · ikki marta bosing — tahrirlash`}
                className={clsx('rounded-md border px-2.5 py-1 text-[12px]', f.id === floor?.id ? 'border-accent bg-accent/15 text-accent' : 'border-line hover:bg-panel2')}
              >
                {f.level}
              </button>
            ))}
            {!floors?.length && <span className="text-[12px] text-muted">Qavat yo‘q</span>}
          </div>
          {floor && <div className="mt-1 text-[11px] text-muted">{floor.name} · {floor.rooms} xona · {floor.devices} qurilma</div>}
        </div>
      )}
      {building && op && (
        <div>
          <input ref={file} type="file" accept=".glb,model/gltf-binary" className="hidden" onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])} />
          <Button size="sm" className="w-full" onClick={() => file.current?.click()}>
            <Upload className="h-3.5 w-3.5" /> GLB model import
          </Button>
          {building.model_file && <div className="mt-1 text-[11px] text-muted">Model yuklangan</div>}
        </div>
      )}
      <BuildingForm v={bForm} onClose={() => setBForm(null)} onCreated={(id) => onSelect(id, null)} />
      {building && <FloorForm v={fForm} buildingId={building.id} onClose={() => setFForm(null)} onCreated={(id) => onSelect(building.id, id)} />}
    </div>
  )
}

function BuildingForm({ v, onClose, onCreated }: { v: Building | 'new' | null; onClose: () => void; onCreated: (id: number) => void }) {
  const { qc, toast } = useMutate()
  const me = useApp((s) => s.me)
  const [f, setF] = useState({ name: '', address: '', width: 60, depth: 30 })
  const [err, setErr] = useState<unknown>(null)
  useEffect(() => {
    setErr(null)
    if (v && v !== 'new') setF({ name: v.name, address: v.address ?? '', width: v.width, depth: v.depth })
    else setF({ name: '', address: '', width: 60, depth: 30 })
  }, [v])
  const save = async () => {
    try {
      if (v && v !== 'new') await put(`/buildings/${v.id}`, f)
      else {
        const r = await post<{ id: number }>('/buildings', f)
        onCreated(r.id)
      }
      qc.invalidateQueries({ queryKey: ['buildings'] })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Saqlandi')
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  const remove = async () => {
    if (!v || v === 'new' || !confirm(`"${v.name}" binosi va uning qavatlari/xonalari o‘chirilsinmi? Qurilmalar joylashuvsiz qoladi.`)) return
    try {
      await del(`/buildings/${v.id}`)
      qc.invalidateQueries({ queryKey: ['buildings'] })
      toast('Bino o‘chirildi')
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  return (
    <Modal
      open={!!v}
      onClose={onClose}
      title={v === 'new' ? 'Yangi bino' : 'Binoni tahrirlash'}
      footer={
        <>
          {v !== 'new' && can(me, 'admin') && (
            <Button variant="danger" className="mr-auto" onClick={remove}>
              O‘chirish
            </Button>
          )}
          <Button onClick={onClose}>Bekor qilish</Button>
          <Button variant="primary" onClick={save}>
            Saqlash
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-3">
        <Field label="Nomi" className="col-span-2">
          <Input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
        </Field>
        <Field label="Manzil" className="col-span-2">
          <Input value={f.address} onChange={(e) => setF({ ...f, address: e.target.value })} />
        </Field>
        <Field label="Eni, m (X)">
          <Input type="number" value={f.width} onChange={(e) => setF({ ...f, width: Number(e.target.value) })} />
        </Field>
        <Field label="Bo‘yi, m (Z)">
          <Input type="number" value={f.depth} onChange={(e) => setF({ ...f, depth: Number(e.target.value) })} />
        </Field>
      </div>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

function FloorForm({ v, buildingId, onClose, onCreated }: { v: Floor | 'new' | null; buildingId: number; onClose: () => void; onCreated: (id: number) => void }) {
  const { qc, toast } = useMutate()
  const me = useApp((s) => s.me)
  const [f, setF] = useState({ level: 1, name: '1-qavat', height: 3.5 })
  const [err, setErr] = useState<unknown>(null)
  useEffect(() => {
    setErr(null)
    if (v && v !== 'new') setF({ level: v.level, name: v.name, height: v.height })
    else setF({ level: 1, name: '1-qavat', height: 3.5 })
  }, [v])
  const save = async () => {
    try {
      if (v && v !== 'new') await put(`/floors/${v.id}`, f)
      else {
        const r = await post<{ id: number }>(`/buildings/${buildingId}/floors`, f)
        onCreated(r.id)
      }
      qc.invalidateQueries({ queryKey: ['floors'] })
      qc.invalidateQueries({ queryKey: ['buildings'] })
      toast('Saqlandi')
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  const remove = async () => {
    if (!v || v === 'new' || !confirm(`"${v.name}" o‘chirilsinmi? Undagi qurilmalar joylashuvsiz qoladi.`)) return
    try {
      await del(`/floors/${v.id}`)
      qc.invalidateQueries({ queryKey: ['floors'] })
      toast('Qavat o‘chirildi')
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  return (
    <Modal
      open={!!v}
      onClose={onClose}
      title={v === 'new' ? 'Yangi qavat' : 'Qavatni tahrirlash'}
      footer={
        <>
          {v !== 'new' && can(me, 'admin') && (
            <Button variant="danger" className="mr-auto" onClick={remove}>
              O‘chirish
            </Button>
          )}
          <Button onClick={onClose}>Bekor qilish</Button>
          <Button variant="primary" onClick={save}>
            Saqlash
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-3 gap-3">
        <Field label="Raqami (level)">
          <Input type="number" value={f.level} onChange={(e) => setF({ ...f, level: Number(e.target.value), name: v === 'new' ? `${e.target.value}-qavat` : f.name })} />
        </Field>
        <Field label="Nomi">
          <Input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
        </Field>
        <Field label="Balandligi, m">
          <Input type="number" step="0.1" value={f.height} onChange={(e) => setF({ ...f, height: Number(e.target.value) })} />
        </Field>
      </div>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

export function RoomForm({ v, floorId, onClose, initial }: { v: Room | 'new' | null; floorId: number; onClose: () => void; initial?: Partial<Room> | null }) {
  const { qc, toast } = useMutate()
  const [f, setF] = useState({ number: '', name: '', department: '', kind: 'office', x: 1, z: 1, w: 6, d: 5 })
  const [err, setErr] = useState<unknown>(null)
  useEffect(() => {
    setErr(null)
    if (v && v !== 'new') setF({ number: v.number, name: v.name ?? '', department: v.department ?? '', kind: v.kind, x: v.x, z: v.z, w: v.w, d: v.d })
    else setF({ number: '', name: '', department: '', kind: 'production', x: initial?.x ?? 1, z: initial?.z ?? 1, w: initial?.w ?? 6, d: initial?.d ?? 5 })
  }, [v, initial])
  const save = async () => {
    try {
      if (v && v !== 'new') await put(`/rooms/${v.id}`, f)
      else await post(`/floors/${floorId}/rooms`, f)
      qc.invalidateQueries({ queryKey: ['scene'] })
      qc.invalidateQueries({ queryKey: ['rooms'] })
      qc.invalidateQueries({ queryKey: ['floors'] })
      toast('Xona saqlandi')
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  const remove = async () => {
    if (!v || v === 'new' || !confirm(`${v.number}-xona o‘chirilsinmi?`)) return
    try {
      await del(`/rooms/${v.id}`)
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Xona o‘chirildi')
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  const n = (k: 'x' | 'z' | 'w' | 'd') => (e: ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: Number(e.target.value) })
  return (
    <Modal
      open={!!v}
      onClose={onClose}
      title={v === 'new' ? 'Yangi xona / zona' : `Xona ${f.number}`}
      footer={
        <>
          {v !== 'new' && (
            <Button variant="danger" className="mr-auto" onClick={remove}>
              <Trash2 className="h-3.5 w-3.5" /> O‘chirish
            </Button>
          )}
          <Button onClick={onClose}>Bekor qilish</Button>
          <Button variant="primary" onClick={save}>
            Saqlash
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-3">
        <Field label="Raqami">
          <Input value={f.number} onChange={(e) => setF({ ...f, number: e.target.value })} />
        </Field>
        <Field label="Turi">
          <Select value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>
            {Object.entries(roomKindLabel).map(([k, l]) => (
              <option key={k} value={k}>
                {l}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Nomi">
          <Input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
        </Field>
        <Field label="Bo‘lim">
          <Input value={f.department} onChange={(e) => setF({ ...f, department: e.target.value })} />
        </Field>
        <Field label="X, m (chap chekka)">
          <Input type="number" step="0.1" value={f.x} onChange={n('x')} />
        </Field>
        <Field label="Z, m (yuqori chekka)">
          <Input type="number" step="0.1" value={f.z} onChange={n('z')} />
        </Field>
        <Field label="Eni, m">
          <Input type="number" step="0.1" value={f.w} onChange={n('w')} />
        </Field>
        <Field label="Bo‘yi, m">
          <Input type="number" step="0.1" value={f.d} onChange={n('d')} />
        </Field>
      </div>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

/** Devices without a location. Operators pick one and click (3D) or drag (2D) it onto the plan. */
export function UnplacedList({ placingId, onPlaceStart, draggable }: { placingId: number | null; onPlaceStart: (d: Device | null) => void; draggable?: boolean }) {
  const [q, setQ] = useState('')
  const { data } = useQuery({
    queryKey: ['devices', 'unplaced', q],
    queryFn: () => get<Paged<Device>>('/devices' + qs({ placed: 'no', q, limit: 50, sort: 'name' })),
  })
  return (
    <div>
      <div className="label">Joylashtirilmagan ({data?.total ?? 0})</div>
      <Input placeholder="Qidirish…" value={q} onChange={(e) => setQ(e.target.value)} />
      <div className="mt-1 max-h-56 overflow-y-auto rounded-md border border-line">
        {data?.items.map((d) => (
          <div
            key={d.id}
            draggable={draggable}
            onDragStart={(e) => {
              e.dataTransfer.setData('text/device-id', String(d.id))
              e.dataTransfer.effectAllowed = 'move'
            }}
            onClick={() => onPlaceStart(placingId === d.id ? null : d)}
            className={clsx('flex cursor-pointer items-center gap-2 border-b border-line/50 px-2 py-1 text-[12px] last:border-0', placingId === d.id ? 'bg-accent/20' : 'hover:bg-panel2')}
          >
            <MapPin className="h-3 w-3 shrink-0 text-muted" />
            <span className="h-2 w-2 shrink-0 rounded-full" style={{ background: statusColor[d.status] }} />
            <span className="flex-1 truncate">{d.name}</span>
            <span className="text-[10px] text-muted">{deviceTypeLabel[d.type] ?? d.type}</span>
          </div>
        ))}
        {data?.items.length === 0 && <div className="p-2 text-[12px] text-muted">Hammasi joylashtirilgan</div>}
      </div>
      <div className="mt-1 text-[11px] text-muted">{draggable ? 'Qurilmani rejaga sudrab olib boring yoki tanlab, so‘ng rejada joyni bosing.' : 'Tanlang, so‘ng 3D sahnada joyni bosing.'}</div>
    </div>
  )
}

export function TypeFilter({ hidden, setHidden }: { hidden: Set<string>; setHidden: (s: Set<string>) => void }) {
  const groups: [string, string[]][] = [
    ['Tarmoq', ['switch', 'router', 'firewall']],
    ['Wi-Fi', ['access_point']],
    ['Serverlar', ['windows_server', 'linux_server', 'storage', 'ups', 'smtp_server']],
    ['Ish joyi', ['desktop', 'laptop', 'printer', 'ip_phone']],
    ['Kameralar', ['ip_camera', 'nvr']],
    ['Boshqa', ['iot', 'other']],
  ]
  return (
    <div>
      <div className="label">Kategoriyalar</div>
      <div className="flex flex-wrap gap-1">
        {groups.map(([label, types]) => {
          const off = types.every((t) => hidden.has(t))
          return (
            <button
              key={label}
              onClick={() => {
                const n = new Set(hidden)
                types.forEach((t) => (off ? n.delete(t) : n.add(t)))
                setHidden(n)
              }}
              className={clsx('rounded border px-2 py-0.5 text-[11px]', off ? 'border-line text-muted line-through' : 'border-accent/50 bg-accent/10')}
            >
              {label}
            </button>
          )
        })}
      </div>
    </div>
  )
}

export function Legend() {
  return (
    <div className="space-y-1 text-[11px]">
      <div className="label">Belgilar</div>
      <div className="flex flex-wrap gap-x-3 gap-y-1">
        {Object.entries(statusColor).map(([k, c]) => (
          <span key={k} className="flex items-center gap-1">
            <span className="h-2 w-2 rounded-sm" style={{ background: c }} />
            {k}
          </span>
        ))}
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-1">
        {Object.entries(occupancyColor).map(([k, c]) => (
          <span key={k} className="flex items-center gap-1">
            <span className="h-2 w-2 rounded-full" style={{ background: c }} />
            {k}
          </span>
        ))}
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-1">
        {Object.entries(roomKindColor).map(([k, c]) => (
          <span key={k} className="flex items-center gap-1">
            <span className="h-2 w-3 border" style={{ borderColor: c }} />
            {roomKindLabel[k]}
          </span>
        ))}
      </div>
    </div>
  )
}
