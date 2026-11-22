import { useEffect, useMemo, useRef, useState, type PointerEvent as RPointerEvent, type DragEvent } from 'react'
import { Link } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { Box, PencilRuler, Eye } from 'lucide-react'
import clsx from 'clsx'
import { put, errorText } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { liveStatus, onStatus } from '@/lib/live'
import { occupancyColor, statusColor } from '@/lib/format'
import { can, useApp } from '@/lib/store'
import type { Device, Room, SceneDevice } from '@/lib/types'
import { Check, Empty, Spinner } from '@/components/ui'
import { useBuildingFloor, useScene, roomKindColor } from '@/scene/selection'
import { BuildingFloorPanel, Legend, RoomForm, TypeFilter, UnplacedList } from '@/scene/Sidebar'
import { PlanEditor, ShapeSvg } from '@/scene/PlanEditor'
import { dirOf, hasSector, headingTo, sectorPath } from '@/scene/geometry'

const linkColor: Record<string, string> = { manual: '#a3e635', lldp: '#38bdf8', fdb: '#94a3b8' }

export default function FloorPlanPage() {
  const t = useT()
  const me = useApp((s) => s.me)
  const toast = useApp((s) => s.toast)
  const openDevice = useApp((s) => s.openDevice)
  const qc = useQueryClient()
  const { buildings, floors, building, floor, select } = useBuildingFloor()
  const { data: scene } = useScene(floor?.id)
  const [mode, setMode] = useState<'view' | 'editor'>('view')
  const [hidden, setHidden] = useState<Set<string>>(new Set())
  const [labels, setLabels] = useState(true)
  const [sectors, setSectors] = useState(true)
  const [wifi, setWifi] = useState(false)
  const [links, setLinks] = useState(false)
  const [edit, setEdit] = useState(false)
  const [placing, setPlacing] = useState<Device | null>(null)
  const [roomForm, setRoomForm] = useState<Room | 'new' | null>(null)
  const [roomInit, setRoomInit] = useState<Partial<Room> | null>(null)
  const [drag, setDrag] = useState<{ id: number; x: number; z: number } | null>(null)
  const [rot, setRot] = useState<{ id: number; heading: number } | null>(null)
  const [selCam, setSelCam] = useState<number | null>(null)
  const [, bump] = useState(0)
  const svg = useRef<SVGSVGElement>(null)
  const op = can(me, 'operator')

  // live status -> throttled repaint (SVG is cheap at a few thousand nodes)
  useEffect(() => {
    let pending = false
    return onStatus(() => {
      if (pending) return
      pending = true
      setTimeout(() => {
        pending = false
        bump((n) => n + 1)
      }, 1000)
    })
  }, [])

  const toPlan = (clientX: number, clientY: number) => {
    const s = svg.current
    if (!s) return null
    const pt = s.createSVGPoint()
    pt.x = clientX
    pt.y = clientY
    const m = s.getScreenCTM()
    if (!m) return null
    const p = pt.matrixTransform(m.inverse())
    return { x: +p.x.toFixed(2), z: +p.y.toFixed(2) }
  }

  const save = async (id: number, name: string, x: number, z: number) => {
    if (!floor || !scene) return
    if (x < 0 || z < 0 || x > scene.floor.width || z > scene.floor.depth) return toast('Bino chegarasidan tashqarida', 'bad')
    try {
      await put(`/devices/${id}/position`, { floor_id: floor.id, x, z })
      qc.invalidateQueries({ queryKey: ['scene'] })
      qc.invalidateQueries({ queryKey: ['devices'] })
      toast(`${name}: joylashuv saqlandi`)
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }

  const saveHeading = async (dev: SceneDevice, heading: number) => {
    try {
      await put(`/devices/${dev.id}/sector`, { mount_h: dev.mount_h, heading_deg: heading, fov_deg: dev.fov ?? 90, range_m: dev.range ?? 15 })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast(`${dev.name}: yo‘nalish ${heading}°`)
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }

  const onDrop = async (e: DragEvent) => {
    e.preventDefault()
    const id = Number(e.dataTransfer.getData('text/device-id'))
    const p = toPlan(e.clientX, e.clientY)
    if (id && p) {
      await save(id, `#${id}`, p.x, p.z)
      setPlacing(null)
    }
  }

  const devices = useMemo(() => (scene?.devices ?? []).filter((d) => !hidden.has(d.type)), [scene, hidden])
  const byId = useMemo(() => new Map((scene?.devices ?? []).map((d) => [d.id, d])), [scene])
  const w = scene?.floor.width ?? 60
  const d = scene?.floor.depth ?? 30
  const r = Math.max(0.28, Math.min(w, d) / 110)
  const sw = Math.max(w, d) / 500

  const startDrag = (e: RPointerEvent, dev: SceneDevice) => {
    e.stopPropagation()
    if (!edit || !op) return openDevice(dev.id)
    if (dev.type === 'ip_camera') setSelCam(dev.id)
    ;(e.target as Element).setPointerCapture(e.pointerId)
    setDrag({ id: dev.id, x: dev.x, z: dev.z })
  }
  const cam = selCam != null ? byId.get(selCam) : null

  return (
    <div className="-m-5 flex h-[calc(100%+2.5rem)]">
      <aside className="w-72 shrink-0 space-y-4 overflow-y-auto border-r border-line bg-panel p-4">
        <div className="flex items-center justify-between">
          <h1 className="text-sm font-semibold">{t('nav_floorplan')}</h1>
          <Link to={`/building?b=${building?.id ?? ''}&f=${floor?.id ?? ''}`} className="flex items-center gap-1 text-[12px] text-accent hover:underline">
            <Box className="h-3.5 w-3.5" /> 3D ko‘rinish
          </Link>
        </div>
        <BuildingFloorPanel buildings={buildings} floors={floors} building={building} floor={floor} onSelect={select} />
        {op && floor && (
          <div className="grid grid-cols-2 gap-1 rounded-md border border-line p-1">
            <button onClick={() => setMode('view')} className={clsx('flex items-center justify-center gap-1 rounded py-1 text-[12px]', mode === 'view' ? 'bg-accent/20 text-accent' : 'text-muted')}>
              <Eye className="h-3.5 w-3.5" /> Monitoring
            </button>
            <button onClick={() => setMode('editor')} className={clsx('flex items-center justify-center gap-1 rounded py-1 text-[12px]', mode === 'editor' ? 'bg-accent/20 text-accent' : 'text-muted')}>
              <PencilRuler className="h-3.5 w-3.5" /> Reja muharriri
            </button>
          </div>
        )}
        {mode === 'view' && (
          <>
            <TypeFilter hidden={hidden} setHidden={setHidden} />
            <div className="flex flex-col gap-1">
              <Check label="Nomlarni ko‘rsatish" checked={labels} onChange={setLabels} />
              <Check label="Kamera sektorlari" checked={sectors} onChange={setSectors} />
              <Check label="Wi-Fi qamrovi" checked={wifi} onChange={setWifi} />
              <Check label="Kabel ulanishlari" checked={links} onChange={setLinks} />
              {op && <Check label="Tahrirlash (sudrash, kamerani burish)" checked={edit} onChange={setEdit} />}
            </div>
            {edit && <div className="text-[11px] text-muted">Qurilmani sudrab ko‘chiring. Kamerani bosing — sariq tutqichni sudrab ko‘rish yo‘nalishini o‘zgartiring.</div>}
            {op && floor && (
              <>
                <button className="text-[12px] text-accent hover:underline" onClick={() => setRoomForm('new')}>
                  + Zona / xona qo‘shish
                </button>
                <UnplacedList draggable placingId={placing?.id ?? null} onPlaceStart={setPlacing} />
              </>
            )}
            <Legend />
          </>
        )}
      </aside>
      <div className="relative min-w-0 flex-1 overflow-auto p-4" onDragOver={(e) => e.preventDefault()} onDrop={onDrop}>
        {!buildings ? (
          <Spinner />
        ) : !floor ? (
          <Empty text="Bino va qavat tanlang yoki yarating" />
        ) : !scene ? (
          <Spinner />
        ) : mode === 'editor' ? (
          <PlanEditor
            scene={scene}
            onZone={(z) => {
              setRoomInit(z)
              setRoomForm('new')
            }}
          />
        ) : (
          <svg
            ref={svg}
            data-testid="floorplan"
            viewBox={`-1 -1 ${w + 2} ${d + 2}`}
            className="h-full max-h-full w-full rounded-lg border border-line bg-[#0b1018]"
            style={{ cursor: placing ? 'crosshair' : 'default', minHeight: 400 }}
            onClick={(e) => {
              if (!placing) return setSelCam(null)
              const p = toPlan(e.clientX, e.clientY)
              if (p) save(placing.id, placing.name, p.x, p.z).then(() => setPlacing(null))
            }}
            onPointerMove={(e) => {
              const p = toPlan(e.clientX, e.clientY)
              if (!p) return
              if (rot && cam) setRot({ id: rot.id, heading: headingTo(cam.x, cam.z, p.x, p.z) })
              else if (drag) setDrag({ ...drag, x: p.x, z: p.z })
            }}
            onPointerUp={() => {
              if (rot && cam) {
                saveHeading(cam, rot.heading)
                setRot(null)
                return
              }
              if (!drag) return
              const dev = scene.devices.find((x) => x.id === drag.id)
              if (dev && (Math.abs(dev.x - drag.x) > 0.05 || Math.abs(dev.z - drag.z) > 0.05)) save(drag.id, dev.name, drag.x, drag.z)
              setDrag(null)
            }}
          >
            <rect x={0} y={0} width={w} height={d} fill="#111827" stroke="#334155" strokeWidth={sw * 2} />
            {scene.floor.plan_image && (
              <image
                href={`/api/plans/${scene.floor.plan_image}`}
                x={scene.floor.plan_x}
                y={scene.floor.plan_z}
                width={scene.floor.plan_w ?? w}
                height={scene.floor.plan_d ?? d}
                opacity={scene.floor.plan_opacity}
                preserveAspectRatio="none"
              />
            )}
            {scene.rooms.map((room) => (
              <g key={room.id} onDoubleClick={() => op && setRoomForm(room)}>
                <rect x={room.x} y={room.z} width={room.w} height={room.d} fill={(roomKindColor[room.kind] ?? '#64748b') + '1f'} stroke={roomKindColor[room.kind]} strokeWidth={sw * 1.5} />
                <text x={room.x + 0.4} y={room.z + Math.min(1.8, room.d / 3)} fontSize={Math.min(1.8, Math.max(0.6, room.w / 14))} fill="#cbd5e1">
                  {room.number} {room.name ?? ''}
                </text>
              </g>
            ))}
            <g pointerEvents="none">
              {scene.shapes.map((s, i) => (
                <ShapeSvg key={i} s={s} selected={false} sw={sw} />
              ))}
            </g>
            {sectors && !hidden.has('ip_camera') && (
              <g pointerEvents="none">
                {devices.filter((x) => x.type === 'ip_camera' && hasSector(x)).map((c) => {
                  const st = liveStatus(c.id, c.status)
                  const heading = rot?.id === c.id ? rot.heading : c.heading!
                  const col = st === 'offline' ? '#FF5D62' : st === 'online' ? '#42D6A0' : st === 'degraded' ? '#FFB454' : '#64748b'
                  return <path key={c.id} d={sectorPath({ x: c.x, z: c.z, heading, fov: c.fov!, range: c.range! })} fill={col} fillOpacity={st === 'offline' ? 0.28 : 0.12} stroke={col} strokeOpacity={0.4} strokeWidth={sw * 0.6} />
                })}
              </g>
            )}
            {wifi && !hidden.has('access_point') && (
              <g pointerEvents="none">
                {devices.filter((x) => x.type === 'access_point' && x.range).map((a) => (
                  <circle key={a.id} cx={a.x} cy={a.z} r={a.range!} fill="none" stroke={liveStatus(a.id, a.status) === 'offline' ? '#FF5D62' : '#38bdf8'} strokeOpacity={0.5} strokeWidth={sw} />
                ))}
              </g>
            )}
            {links && (
              <g pointerEvents="none">
                {scene.links.map((l, i) => {
                  const a = byId.get(l.a)
                  const b = byId.get(l.b)
                  return a && b ? <line key={i} x1={a.x} y1={a.z} x2={b.x} y2={b.z} stroke={linkColor[l.source]} strokeOpacity={0.5} strokeWidth={sw} /> : null
                })}
              </g>
            )}
            {scene.points.map((p) => (
              <rect key={'p' + p.id} x={p.x - r * 0.4} y={p.z - r * 0.4} width={r * 0.8} height={r * 0.8} fill={occupancyColor[p.occupancy]}>
                <title>
                  {p.point_number}: {p.occupancy}
                </title>
              </rect>
            ))}
            {devices.map((dev) => {
              const pos = drag?.id === dev.id ? drag : dev
              const st = liveStatus(dev.id, dev.status)
              return (
                <g key={dev.id} style={{ cursor: edit && op ? 'grab' : 'pointer' }} onPointerDown={(e) => startDrag(e, dev)}>
                  <circle cx={pos.x} cy={pos.z} r={st === 'offline' ? r * 1.35 : r} fill={statusColor[st]} stroke={dev.sim ? '#a855f7' : '#0b1018'} strokeWidth={r * 0.25} />
                  {labels && devices.length <= 400 && (
                    <text x={pos.x + r * 1.3} y={pos.z + r * 0.4} fontSize={r * 1.3} fill="#94a3b8">
                      {dev.name}
                    </text>
                  )}
                  <title>
                    {dev.name} — {st}
                    {dev.ip ? ` · ${dev.ip}` : ''}
                    {dev.sim ? ' (simulyatsiya)' : ''}
                  </title>
                </g>
              )
            })}
            {edit && cam && hasSector(cam) && (() => {
              const heading = rot?.id === cam.id ? rot.heading : cam.heading!
              const [dx, dz] = dirOf(heading)
              const L = Math.max(3, cam.range! * 0.6)
              return (
                <g>
                  <line x1={cam.x} y1={cam.z} x2={cam.x + dx * L} y2={cam.z + dz * L} stroke="#fde047" strokeWidth={sw * 2} />
                  <circle
                    cx={cam.x + dx * L}
                    cy={cam.z + dz * L}
                    r={r * 1.4}
                    fill="#fde047"
                    style={{ cursor: 'grab' }}
                    onPointerDown={(e) => {
                      e.stopPropagation()
                      ;(e.target as Element).setPointerCapture(e.pointerId)
                      setRot({ id: cam.id, heading })
                    }}
                  />
                  <text x={cam.x + dx * L + r * 2} y={cam.z + dz * L} fontSize={r * 1.6} fill="#fde047">
                    {heading}°
                  </text>
                </g>
              )
            })()}
          </svg>
        )}
        {placing && (
          <div className="absolute left-1/2 top-6 -translate-x-1/2 rounded-full bg-accent px-3.5 py-1.5 text-[12px] font-medium text-[#0B0E14] shadow-lg">
            <b>{placing.name}</b> — rejada joyni bosing
          </div>
        )}
      </div>
      {floor && (
        <RoomForm
          v={roomForm}
          floorId={floor.id}
          initial={roomInit}
          onClose={() => {
            setRoomForm(null)
            setRoomInit(null)
          }}
        />
      )}
    </div>
  )
}
