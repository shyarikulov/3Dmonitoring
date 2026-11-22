import { useEffect, useMemo, useRef, useState, type ChangeEvent, type PointerEvent as RPointerEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  MousePointer2, Minus, Columns3, Cog, MoveHorizontal, Archive, DoorOpen, Type, Ruler, Save, Undo2, Trash2, Upload, ImageOff, LayoutGrid,
  PackageOpen, Truck, LogIn, LogOut, Footprints,
} from 'lucide-react'
import clsx from 'clsx'
import { api, put, errorText } from '@/lib/api'
import { useApp } from '@/lib/store'
import type { Room, Scene, Shape, ShapeKind } from '@/lib/types'
import { Button, Field, Input, Notice } from '@/components/ui'
import { distToSegment, snapPoint } from './geometry'
import { roomKindColor, shapeKindColor, shapeKindLabel } from './selection'

type Tool = 'select' | 'wall' | 'zone' | 'column' | 'machine' | 'conveyor' | 'rack' | 'door' | 'dock_in' | 'dock_out' | 'entrance' | 'exit' | 'stairs' | 'label' | 'calibrate'

const tools: { id: Tool; label: string; icon: typeof Minus; hint: string }[] = [
  { id: 'select', label: 'Tanlash', icon: MousePointer2, hint: 'Elementni bosing — xususiyatlar o‘ngda. Sudrab ko‘chiring. Delete — o‘chirish.' },
  { id: 'wall', label: 'Devor', icon: Minus, hint: 'Nuqtalarni bosing; ikki marta bosish yoki Enter — tugatish; Shift — faqat to‘g‘ri burchak; Esc — bekor.' },
  { id: 'zone', label: 'Zona / sex', icon: LayoutGrid, hint: 'To‘rtburchak chizing — zona (sex, ombor, ofis) formasi ochiladi.' },
  { id: 'column', label: 'Ustun', icon: Columns3, hint: 'Bosing — 0.6×0.6 m ustun.' },
  { id: 'machine', label: 'Uskuna', icon: Cog, hint: 'To‘rtburchak chizing.' },
  { id: 'conveyor', label: 'Liniya', icon: MoveHorizontal, hint: 'Ishlab chiqarish liniyasi / konveyer: to‘rtburchak chizing.' },
  { id: 'rack', label: 'Stellaj', icon: Archive, hint: 'To‘rtburchak chizing.' },
  { id: 'door', label: 'Eshik', icon: DoorOpen, hint: 'To‘rtburchak chizing (ichki eshik yoki o‘tish joyi).' },
  { id: 'dock_in', label: 'Yuk qabul', icon: PackageOpen, hint: 'Yuk qabul qilish darvozasi: tashqi devor ustida to‘rtburchak chizing (darvoza eni bo‘yicha).' },
  { id: 'dock_out', label: 'Yuk jo‘natish', icon: Truck, hint: 'Yuk jo‘natish darvozasi: tashqi devor ustida to‘rtburchak chizing.' },
  { id: 'entrance', label: 'Kirish', icon: LogIn, hint: 'Xodimlar / mehmonlar kirishi: devor ustida to‘rtburchak chizing.' },
  { id: 'exit', label: 'Favq. chiqish', icon: LogOut, hint: 'Favqulodda chiqish eshigi: devor ustida to‘rtburchak chizing.' },
  { id: 'stairs', label: 'Zinapoya', icon: Footprints, hint: 'Zinapoya: uzunligi bo‘yicha to‘rtburchak chizing (balandlik — qavat balandligi).' },
  { id: 'label', label: 'Yozuv', icon: Type, hint: 'Bosing va matn kiriting.' },
  { id: 'calibrate', label: 'Masshtab', icon: Ruler, hint: 'Reja rasmida ma’lum masofali ikki nuqtani bosing — rasm masshtabi to‘g‘rilanadi.' },
]

const defaultH: Partial<Record<ShapeKind, number>> = { machine: 2, conveyor: 1, rack: 4, door: 2.2, column: 0, dock_in: 4.2, dock_out: 4.2, entrance: 2.6, exit: 2.2, stairs: 4 }

function blank(kind: ShapeKind): Shape {
  return { kind, x: 0, z: 0, w: 1, d: 1, h: defaultH[kind] ?? 1, rotation: 0, thickness: 0.25, label: null, color: null, points: null }
}

export function PlanEditor({ scene, onZone }: { scene: Scene; onZone: (r: Partial<Room>) => void }) {
  const qc = useQueryClient()
  const toast = useApp((s) => s.toast)
  const fl = scene.floor
  const [shapes, setShapes] = useState<Shape[]>(scene.shapes)
  const [history, setHistory] = useState<Shape[][]>([])
  const [dirty, setDirty] = useState(false)
  const [tool, setTool] = useState<Tool>('select')
  const [sel, setSel] = useState<number | null>(null)
  const [draft, setDraft] = useState<[number, number][]>([])
  const [rect, setRect] = useState<{ x0: number; z0: number; x1: number; z1: number } | null>(null)
  const [cursor, setCursor] = useState<[number, number] | null>(null)
  const [moving, setMoving] = useState<{ i: number; dx: number; dz: number } | null>(null)
  const [cal, setCal] = useState<[number, number][]>([])
  const [plan, setPlan] = useState({ x: fl.plan_x, z: fl.plan_z, w: fl.plan_w ?? fl.width, d: fl.plan_d ?? fl.depth, opacity: fl.plan_opacity })
  const [busy, setBusy] = useState(false)
  const svg = useRef<SVGSVGElement>(null)
  const file = useRef<HTMLInputElement>(null)
  const step = Math.max(fl.width, fl.depth) > 150 ? 1 : 0.5

  useEffect(() => {
    setShapes(scene.shapes)
    setDirty(false)
    setHistory([])
  }, [scene.floor.id]) // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => setPlan({ x: fl.plan_x, z: fl.plan_z, w: fl.plan_w ?? fl.width, d: fl.plan_d ?? fl.depth, opacity: fl.plan_opacity }), [fl])

  const commit = (next: Shape[]) => {
    setHistory((h) => [...h.slice(-49), shapes])
    setShapes(next)
    setDirty(true)
  }
  const undo = () => {
    const prev = history[history.length - 1]
    if (!prev) return
    setHistory((h) => h.slice(0, -1))
    setShapes(prev)
    setSel(null)
    setDirty(true)
  }

  const toPlan = (cx: number, cy: number, e?: { shiftKey: boolean }): [number, number] | null => {
    const s = svg.current
    const m = s?.getScreenCTM()
    if (!s || !m) return null
    const pt = s.createSVGPoint()
    pt.x = cx
    pt.y = cy
    const p = pt.matrixTransform(m.inverse())
    const prev = draft.length ? draft[draft.length - 1] : null
    return snapPoint(Math.max(0, Math.min(fl.width, p.x)), Math.max(0, Math.min(fl.depth, p.y)), step, prev, !!e?.shiftKey)
  }

  const finishWall = () => {
    if (draft.length >= 2) commit([...shapes, { ...blank('wall'), points: draft, h: 0 }])
    setDraft([])
  }

  useEffect(() => {
    const h = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement)?.tagName === 'INPUT') return
      if (e.key === 'Escape') {
        setDraft([])
        setRect(null)
        setCal([])
        setSel(null)
      } else if (e.key === 'Enter' && tool === 'wall') finishWall()
      else if ((e.key === 'Delete' || e.key === 'Backspace') && sel != null) {
        commit(shapes.filter((_, i) => i !== sel))
        setSel(null)
      } else if (e.key === 'z' && (e.ctrlKey || e.metaKey)) undo()
    }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  })

  const hit = (x: number, z: number): number | null => {
    for (let i = shapes.length - 1; i >= 0; i--) {
      const s = shapes[i]
      if (s.kind === 'wall' && s.points) {
        for (let k = 1; k < s.points.length; k++)
          if (distToSegment(x, z, s.points[k - 1][0], s.points[k - 1][1], s.points[k][0], s.points[k][1]) < Math.max(0.6, s.thickness)) return i
      } else if (s.kind === 'label') {
        if (Math.hypot(x - s.x, z - s.z) < 2) return i
      } else if (x >= s.x && x <= s.x + s.w && z >= s.z && z <= s.z + s.d) return i
    }
    return null
  }

  const onDown = async (e: RPointerEvent) => {
    const p = toPlan(e.clientX, e.clientY, e)
    if (!p) return
    if (tool === 'select') {
      const i = hit(p[0], p[1])
      setSel(i)
      if (i != null && shapes[i].kind !== 'wall') {
        setMoving({ i, dx: p[0] - shapes[i].x, dz: p[1] - shapes[i].z })
        setHistory((h) => [...h.slice(-49), shapes])
        ;(e.target as Element).setPointerCapture?.(e.pointerId)
      }
    } else if (tool === 'wall') {
      setDraft((d) => (d.length && d[d.length - 1][0] === p[0] && d[d.length - 1][1] === p[1] ? d : [...d, p]))
    } else if (tool === 'column') {
      commit([...shapes, { ...blank('column'), x: p[0] - 0.3, z: p[1] - 0.3, w: 0.6, d: 0.6 }])
    } else if (tool === 'label') {
      const text = prompt('Yozuv matni (masalan: “Karamel liniyasi”)')
      if (text?.trim()) commit([...shapes, { ...blank('label'), x: p[0], z: p[1], label: text.trim().slice(0, 80) }])
    } else if (tool === 'calibrate') {
      const pts = [...cal, p]
      if (pts.length < 2) return setCal(pts)
      setCal([])
      const measured = Math.hypot(pts[1][0] - pts[0][0], pts[1][1] - pts[0][1])
      const real = Number(prompt(`Rejada o‘lchangan masofa ${measured.toFixed(2)} m. Haqiqiy masofa (metr):`))
      if (!real || real <= 0 || measured < 0.1) return
      const k = real / measured
      // scale around the image origin so the plan keeps its top-left corner
      const n = { ...plan, w: +(plan.w * k).toFixed(2), d: +(plan.d * k).toFixed(2) }
      setPlan(n)
      await savePlanGeometry(n)
    } else {
      setRect({ x0: p[0], z0: p[1], x1: p[0], z1: p[1] })
      ;(e.target as Element).setPointerCapture?.(e.pointerId)
    }
  }
  const onMove = (e: RPointerEvent) => {
    const p = toPlan(e.clientX, e.clientY, e)
    setCursor(p)
    if (!p) return
    if (rect) setRect({ ...rect, x1: p[0], z1: p[1] })
    if (moving) {
      const s = shapes[moving.i]
      const nx = Math.max(0, Math.min(fl.width - s.w, p[0] - moving.dx))
      const nz = Math.max(0, Math.min(fl.depth - s.d, p[1] - moving.dz))
      setShapes(shapes.map((x, i) => (i === moving.i ? { ...x, x: +nx.toFixed(2), z: +nz.toFixed(2) } : x)))
      setDirty(true)
    }
  }
  const onUp = () => {
    setMoving(null)
    if (!rect) return
    const x = Math.min(rect.x0, rect.x1)
    const z = Math.min(rect.z0, rect.z1)
    const w = +Math.abs(rect.x1 - rect.x0).toFixed(2)
    const d = +Math.abs(rect.z1 - rect.z0).toFixed(2)
    setRect(null)
    if (w < 0.3 || d < 0.3) return
    if (tool === 'zone') onZone({ x, z, w, d })
    else commit([...shapes, { ...blank(tool as ShapeKind), x, z, w, d }])
  }

  const save = async () => {
    setBusy(true)
    try {
      await put(`/floors/${fl.id}/shapes`, shapes.map(({ id: _id, ...s }) => s))
      qc.invalidateQueries({ queryKey: ['scene'] })
      setDirty(false)
      toast(`Reja saqlandi: ${shapes.length} ta element`)
    } catch (e) {
      toast(errorText(e), 'bad')
    } finally {
      setBusy(false)
    }
  }
  const savePlanGeometry = async (n = plan) => {
    try {
      await put(`/floors/${fl.id}/plan-geometry`, n)
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Reja rasmi joylashuvi saqlandi')
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }
  const upload = async (f: File) => {
    try {
      await api(`/floors/${fl.id}/plan`, { method: 'POST', body: f })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Reja rasmi yuklandi. Endi “Masshtab” asbobi bilan o‘lchamni to‘g‘rilang.')
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }
  const removeImage = async () => {
    if (!confirm('Reja rasmi o‘chirilsinmi?')) return
    try {
      await put(`/floors/${fl.id}/plan-geometry`, { remove: true })
      qc.invalidateQueries({ queryKey: ['scene'] })
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }

  const s = sel != null ? shapes[sel] : null
  const upd = (patch: Partial<Shape>) => sel != null && commit(shapes.map((x, i) => (i === sel ? { ...x, ...patch } : x)))
  const num = (k: keyof Shape) => (e: ChangeEvent<HTMLInputElement>) => upd({ [k]: Number(e.target.value) } as Partial<Shape>)
  const counts = useMemo(() => {
    const c: Record<string, number> = {}
    shapes.forEach((x) => (c[x.kind] = (c[x.kind] ?? 0) + 1))
    return c
  }, [shapes])
  const w = fl.width
  const d = fl.depth
  const sw = Math.max(w, d) / 400 // hairline width in metres
  const hint = tools.find((t) => t.id === tool)?.hint

  return (
    <div className="flex h-full gap-3">
      <div className="flex w-14 shrink-0 flex-col gap-1">
        {tools.map((t) => (
          <button
            key={t.id}
            title={t.label}
            onClick={() => {
              setTool(t.id)
              setDraft([])
              setCal([])
            }}
            className={clsx('flex flex-col items-center gap-0.5 rounded-md border px-1 py-1.5 text-[9px]', tool === t.id ? 'border-accent bg-accent/15 text-accent' : 'border-line hover:bg-panel2')}
          >
            <t.icon className="h-4 w-4" />
            {t.label}
          </button>
        ))}
      </div>

      <div className="relative min-w-0 flex-1">
        <div className="mb-2 flex flex-wrap items-center gap-2">
          <Button size="sm" variant="primary" loading={busy} disabled={!dirty} onClick={save}>
            <Save className="h-3.5 w-3.5" /> Saqlash{dirty ? ' *' : ''}
          </Button>
          <Button size="sm" disabled={!history.length} onClick={undo}>
            <Undo2 className="h-3.5 w-3.5" /> Bekor (Ctrl+Z)
          </Button>
          <span className="text-[11px] text-muted">{hint}</span>
          <span className="ml-auto text-[11px] tabular-nums text-muted">{cursor ? `x ${cursor[0]} · z ${cursor[1]} m` : ''}</span>
        </div>
        <svg
          ref={svg}
          viewBox={`-1 -1 ${w + 2} ${d + 2}`}
          className="h-[calc(100%-2.5rem)] w-full touch-none select-none rounded-lg border border-line bg-[#0B0E14]"
          style={{ cursor: tool === 'select' ? 'default' : 'crosshair', minHeight: 400 }}
          onPointerDown={onDown}
          onPointerMove={onMove}
          onPointerUp={onUp}
          onDoubleClick={() => tool === 'wall' && finishWall()}
        >
          <rect x={0} y={0} width={w} height={d} fill="#111827" stroke="#334155" strokeWidth={sw * 2} />
          {fl.plan_image && <image href={`/api/plans/${fl.plan_image}`} x={plan.x} y={plan.z} width={plan.w} height={plan.d} opacity={plan.opacity} preserveAspectRatio="none" />}
          {Array.from({ length: Math.floor(w / 5) }, (_, i) => (
            <line key={'gx' + i} x1={(i + 1) * 5} y1={0} x2={(i + 1) * 5} y2={d} stroke="#1e293b" strokeWidth={sw * 0.6} />
          ))}
          {Array.from({ length: Math.floor(d / 5) }, (_, i) => (
            <line key={'gz' + i} x1={0} y1={(i + 1) * 5} x2={w} y2={(i + 1) * 5} stroke="#1e293b" strokeWidth={sw * 0.6} />
          ))}
          {scene.rooms.map((r) => (
            <g key={r.id} pointerEvents="none">
              <rect x={r.x} y={r.z} width={r.w} height={r.d} fill={(roomKindColor[r.kind] ?? '#64748b') + '1a'} stroke={roomKindColor[r.kind]} strokeWidth={sw} strokeDasharray={`${sw * 4} ${sw * 3}`} />
              <text x={r.x + 0.5} y={r.z + Math.min(2, r.d / 3)} fontSize={Math.min(2, Math.max(0.7, r.w / 12))} fill="#94a3b8">
                {r.number} {r.name}
              </text>
            </g>
          ))}
          {shapes.map((x, i) => (
            <ShapeSvg key={i} s={x} selected={sel === i} sw={sw} />
          ))}
          {draft.length > 0 && (
            <polyline points={[...draft, ...(cursor ? [cursor] : [])].map((p) => p.join(',')).join(' ')} fill="none" stroke="#60a5fa" strokeWidth={0.3} strokeDasharray="0.6 0.4" />
          )}
          {rect && (
            <rect
              x={Math.min(rect.x0, rect.x1)}
              y={Math.min(rect.z0, rect.z1)}
              width={Math.abs(rect.x1 - rect.x0)}
              height={Math.abs(rect.z1 - rect.z0)}
              fill={(tool === 'zone' ? '#8B9CFF' : shapeKindColor[tool] ?? '#fff') + '33'}
              stroke="#60a5fa"
              strokeWidth={sw * 2}
            />
          )}
          {cal.map((p, i) => (
            <circle key={i} cx={p[0]} cy={p[1]} r={sw * 4} fill="#fde047" />
          ))}
          {rect && (
            <text x={Math.max(rect.x0, rect.x1) + 0.5} y={Math.max(rect.z0, rect.z1)} fontSize={1.2} fill="#93c5fd">
              {Math.abs(rect.x1 - rect.x0).toFixed(1)} × {Math.abs(rect.z1 - rect.z0).toFixed(1)} m
            </text>
          )}
        </svg>
      </div>

      <div className="w-64 shrink-0 space-y-4 overflow-y-auto">
        {s ? (
          <div className="space-y-2 rounded-lg border border-line p-3">
            <div className="flex items-center justify-between">
              <b className="text-[13px]">{shapeKindLabel[s.kind]}</b>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  commit(shapes.filter((_, i) => i !== sel))
                  setSel(null)
                }}
              >
                <Trash2 className="h-3.5 w-3.5 text-red-500" />
              </Button>
            </div>
            <Field label="Yozuv">
              <Input value={s.label ?? ''} onChange={(e) => upd({ label: e.target.value || null })} />
            </Field>
            {s.kind === 'wall' ? (
              <div className="grid grid-cols-2 gap-2">
                <Field label="Qalinlik, m">
                  <Input type="number" step="0.05" value={s.thickness} onChange={num('thickness')} />
                </Field>
                <Field label="Balandlik, m" hint="0 = qavat balandligi">
                  <Input type="number" step="0.1" value={s.h} onChange={num('h')} />
                </Field>
                <div className="col-span-2 text-[11px] text-muted">
                  {s.points?.length} nuqta · uzunligi {s.points?.reduce((a, p, i, arr) => (i ? a + Math.hypot(p[0] - arr[i - 1][0], p[1] - arr[i - 1][1]) : 0), 0).toFixed(1)} m
                </div>
              </div>
            ) : s.kind !== 'label' ? (
              <div className="grid grid-cols-2 gap-2">
                <Field label="X, m">
                  <Input type="number" step="0.1" value={s.x} onChange={num('x')} />
                </Field>
                <Field label="Z, m">
                  <Input type="number" step="0.1" value={s.z} onChange={num('z')} />
                </Field>
                <Field label="Eni, m">
                  <Input type="number" step="0.1" value={s.w} onChange={num('w')} />
                </Field>
                <Field label="Bo‘yi, m">
                  <Input type="number" step="0.1" value={s.d} onChange={num('d')} />
                </Field>
                <Field label="Balandlik, m">
                  <Input type="number" step="0.1" value={s.h} onChange={num('h')} />
                </Field>
                <Field label="Burilish, °">
                  <Input type="number" step="5" value={s.rotation} onChange={num('rotation')} />
                </Field>
              </div>
            ) : null}
          </div>
        ) : (
          <Notice>
            Elementni tanlang yoki chap paneldan asbob oling. Hozir: {Object.entries(counts).map(([k, n]) => `${shapeKindLabel[k]} ${n}`).join(', ') || 'bo‘sh'}.
          </Notice>
        )}

        <div className="space-y-2 rounded-lg border border-line p-3">
          <b className="text-[13px]">Reja rasmi (fon)</b>
          <div className="text-[11px] text-muted">Arxitektura rejasini PNG/JPEG ko‘rinishida yuklang (PDF/DWG’ni avval rasmga eksport qiling), so‘ng “Masshtab” asbobi bilan ma’lum masofani belgilang.</div>
          <input ref={file} type="file" accept="image/png,image/jpeg" className="hidden" onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])} />
          <div className="flex gap-2">
            <Button size="sm" onClick={() => file.current?.click()}>
              <Upload className="h-3.5 w-3.5" /> Yuklash
            </Button>
            {fl.plan_image && (
              <Button size="sm" variant="ghost" onClick={removeImage}>
                <ImageOff className="h-3.5 w-3.5" /> O‘chirish
              </Button>
            )}
          </div>
          {fl.plan_image && (
            <div className="grid grid-cols-2 gap-2">
              {(['x', 'z', 'w', 'd'] as const).map((k) => (
                <Field key={k} label={{ x: 'X, m', z: 'Z, m', w: 'Eni, m', d: 'Bo‘yi, m' }[k]}>
                  <Input type="number" step="0.1" value={plan[k]} onChange={(e) => setPlan({ ...plan, [k]: Number(e.target.value) })} />
                </Field>
              ))}
              <Field label={`Shaffoflik: ${Math.round(plan.opacity * 100)}%`} className="col-span-2">
                <input type="range" min={0.05} max={1} step={0.05} value={plan.opacity} onChange={(e) => setPlan({ ...plan, opacity: Number(e.target.value) })} className="w-full" />
              </Field>
              <Button size="sm" className="col-span-2" onClick={() => savePlanGeometry()}>
                Rasm joylashuvini saqlash
              </Button>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

function ShapeSvg({ s, selected, sw }: { s: Shape; selected: boolean; sw: number }) {
  const color = s.color ?? shapeKindColor[s.kind]
  const stroke = selected ? '#60a5fa' : color
  if (s.kind === 'wall' && s.points)
    return <polyline points={s.points.map((p) => p.join(',')).join(' ')} fill="none" stroke={stroke} strokeWidth={Math.max(s.thickness, sw * 2)} strokeLinecap="square" strokeLinejoin="miter" />
  if (s.kind === 'label')
    return (
      <text x={s.x} y={s.z} fontSize={1.4} fill={selected ? '#60a5fa' : '#e2e8f0'} textAnchor="middle">
        {s.label}
      </text>
    )
  const cx = s.x + s.w / 2
  const cz = s.z + s.d / 2
  return (
    <g transform={s.rotation ? `rotate(${s.rotation} ${cx} ${cz})` : undefined}>
      <rect x={s.x} y={s.z} width={s.w} height={s.d} fill={color + (s.kind === 'door' ? '33' : '88')} stroke={stroke} strokeWidth={selected ? sw * 3 : sw} />
      {s.label && (
        <text x={cx} y={cz + 0.4} fontSize={Math.min(1.2, s.d * 0.9 + 0.3)} fill="#fef3c7" textAnchor="middle">
          {s.label}
        </text>
      )}
    </g>
  )
}

export { ShapeSvg }
