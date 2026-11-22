import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Map as MapIcon, Plus, Move, Info, Pencil, Search, Crosshair, AlertTriangle, X, Footprints } from 'lucide-react'
import clsx from 'clsx'
import { get, put, qs, errorText } from '@/lib/api'
import { deviceTypeLabel, useT } from '@/lib/i18n'
import { liveStatus, onStatus } from '@/lib/live'
import { statusColor } from '@/lib/format'
import { can, useApp } from '@/lib/store'
import type { Device, Paged, Room, SceneDevice, ScenePoint } from '@/lib/types'
import { Button, Check, Empty, Input, Notice, OccupancyBadge, Spinner, StatusBadge } from '@/components/ui'
import { ConnectionPath, usePath } from '@/components/Connectivity'
import { BuildingScene, type Layers } from '@/scene/BuildingScene'
import { ViewTools } from '@/scene/ViewTools'
import { Minimap } from '@/scene/Minimap'
import type { Pose } from '@/scene/walk'
import { sees } from '@/scene/geometry'
import { useBuildingFloor, useScene, roomKindLabel } from '@/scene/selection'
import { BuildingFloorPanel, Legend, RoomForm, TypeFilter, UnplacedList } from '@/scene/Sidebar'

const defaultLayers: Layers = { coverage: false, wifi: false, links: false, points: false, shapes: true, lowWalls: true, model: true, beacons: true, pins: true, hq: false }

function loadLayers(): Layers {
  try {
    return { ...defaultLayers, ...JSON.parse(localStorage.getItem('infra3d.layers') ?? '{}') }
  } catch {
    return defaultLayers
  }
}

/** Re-render at most every `ms` when live statuses change (lists, counters). */
function useLiveTick(ms = 1500) {
  const [n, bump] = useState(0)
  useEffect(() => {
    let pending = false
    return onStatus(() => {
      if (pending) return
      pending = true
      setTimeout(() => {
        pending = false
        bump((x) => x + 1)
      }, ms)
    })
  }, [ms])
  return n
}

export default function BuildingPage() {
  const t = useT()
  const me = useApp((s) => s.me)
  const toast = useApp((s) => s.toast)
  const openDevice = useApp((s) => s.openDevice)
  const qc = useQueryClient()
  const { buildings, floors, building, floor, select } = useBuildingFloor()
  const { data: scene, isLoading } = useScene(floor?.id)
  const [hidden, setHidden] = useState<Set<string>>(new Set())
  const [layers, setLayers] = useState<Layers>(loadLayers)
  const [iconScale, setIconScale] = useState(1.5)
  const [placing, setPlacing] = useState<{ id: number; name: string } | null>(null)
  const [querying, setQuerying] = useState(false)
  const [queryPt, setQueryPt] = useState<{ x: number; z: number } | null>(null)
  const [room, setRoom] = useState<Room | null>(null)
  const [roomForm, setRoomForm] = useState<Room | 'new' | null>(null)
  const [picked, setPicked] = useState<SceneDevice | null>(null)
  const [point, setPoint] = useState<ScenePoint | null>(null)
  const [focus, setFocus] = useState<{ x: number; z: number; dist: number; key: number } | null>(null)
  const [pendingFocus, setPendingFocus] = useState<number | null>(null)
  const [q, setQ] = useState('')
  const [walk, setWalk] = useState(false)
  const [zone, setZone] = useState<Room | null>(null)
  const [pose, setPose] = useState<Pose | null>(null)
  // 3D view container (fullscreen target) and the scene's snapshot function
  const viewRef = useRef<HTMLDivElement>(null)
  const captureRef = useRef<(() => string) | null>(null)
  const onCapture = useCallback((fn: () => string) => {
    captureRef.current = fn
  }, [])
  const tick = useLiveTick()
  const op = can(me, 'operator')

  const setLayer = (k: keyof Layers, v: boolean) => {
    const n = { ...layers, [k]: v }
    setLayers(n)
    try {
      localStorage.setItem('infra3d.layers', JSON.stringify(n))
    } catch {
      /* storage unavailable */
    }
  }

  useEffect(() => {
    setRoom(null)
    setPoint(null)
    setQueryPt(null)
    setWalk(false)
    if (pendingFocus == null) setPicked(null)
  }, [floor?.id]) // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    const h = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setPlacing(null)
        setQuerying(false)
      }
    }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [])

  // fly to a device found by search once its floor's scene is loaded
  useEffect(() => {
    if (pendingFocus == null || !scene) return
    const d = scene.devices.find((x) => x.id === pendingFocus)
    if (!d) return
    setPicked(d)
    setFocus({ x: d.x, z: d.z, dist: 18, key: Date.now() })
    setPendingFocus(null)
  }, [pendingFocus, scene])

  const { data: found } = useQuery({
    queryKey: ['devices', 'search3d', building?.id, q],
    queryFn: () => get<Paged<Device>>('/devices' + qs({ q, building_id: building?.id, placed: 'yes', limit: 8 })),
    enabled: q.trim().length >= 2 && !!building,
  })

  const goTo = (d: { id: number; floor_id: number | null }) => {
    setQ('')
    if (!building || !d.floor_id) return
    setPendingFocus(d.id)
    if (d.floor_id !== floor?.id) select(building.id, d.floor_id)
  }

  const place = async (x: number, z: number) => {
    if (!placing || !floor) return
    try {
      await put(`/devices/${placing.id}/position`, { floor_id: floor.id, x: +x.toFixed(2), z: +z.toFixed(2) })
      qc.invalidateQueries({ queryKey: ['scene'] })
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['floors'] })
      toast(`${placing.name} joylashtirildi`)
      setPlacing(null)
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }

  const { data: pathData } = usePath(picked?.id ?? null)
  const pathIds = useMemo(() => pathData?.path.map((h) => h.device_id) ?? [], [pathData])

  const roomDevices = useMemo(() => (room && scene ? scene.devices.filter((d) => d.room_id === room.id) : []), [room, scene])
  const problems = useMemo(() => {
    if (!scene) return []
    return scene.devices
      .map((d) => ({ d, s: liveStatus(d.id, d.status) }))
      .filter((x) => (x.s === 'offline' || x.s === 'degraded') && !hidden.has(x.d.type))
      .sort((a, b) => (a.s === b.s ? a.d.name.localeCompare(b.d.name) : a.s === 'offline' ? -1 : 1))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [scene, hidden, tick])
  const seeing = useMemo(() => {
    if (!queryPt || !scene) return []
    return scene.devices
      .filter((d) => d.type === 'ip_camera' && sees(d, queryPt.x, queryPt.z))
      .map((d) => ({ d, dist: Math.hypot(d.x - queryPt.x, d.z - queryPt.z) }))
      .sort((a, b) => a.dist - b.dist)
  }, [queryPt, scene])
  const camsTotal = scene?.devices.filter((d) => d.type === 'ip_camera').length ?? 0
  const camsNoSector = scene?.devices.filter((d) => d.type === 'ip_camera' && (d.heading == null || d.fov == null || d.range == null)).length ?? 0

  const pick = (d: SceneDevice) => {
    setPicked(d)
    setPoint(null)
  }

  return (
    <div className="-m-5 flex h-[calc(100%+2.5rem)]">
      <aside className="w-72 shrink-0 space-y-4 overflow-y-auto border-r border-line bg-panel p-4">
        <div className="flex items-center justify-between">
          <h1 className="text-sm font-semibold">{t('nav_building')}</h1>
          <Link to={`/floorplan?b=${building?.id ?? ''}&f=${floor?.id ?? ''}`} className="flex items-center gap-1 text-[12px] text-accent hover:underline">
            <MapIcon className="h-3.5 w-3.5" /> 2D reja / muharrir
          </Link>
        </div>
        <BuildingFloorPanel buildings={buildings} floors={floors} building={building} floor={floor} onSelect={select} />

        {building && (
          <div className="relative">
            <div className="label">Qurilmani topish</div>
            <div className="relative">
              <Search className="pointer-events-none absolute left-2 top-2 h-3.5 w-3.5 text-muted" />
              <Input className="pl-7" placeholder="Nomi, IP yoki MAC…" value={q} onChange={(e) => setQ(e.target.value)} />
            </div>
            {q.trim().length >= 2 && found && (
              <div className="glass-strong absolute z-20 mt-1 w-full overflow-hidden rounded-xl">
                {found.items.length === 0 && <div className="p-2 text-[12px] text-muted">Bu binoda joylashtirilgan qurilma topilmadi</div>}
                {found.items.map((d) => (
                  <button key={d.id} onClick={() => goTo(d)} className="flex w-full items-center gap-2 border-b border-line/50 px-2 py-1.5 text-left text-[12px] last:border-0 hover:bg-panel2">
                    <span className="h-2 w-2 rounded-full" style={{ background: statusColor[liveStatus(d.id, d.status)] }} />
                    <span className="flex-1 truncate">{d.name}</span>
                    <span className="text-[10px] text-muted">{d.floor_name}</span>
                  </button>
                ))}
              </div>
            )}
          </div>
        )}

        <div className="space-y-1">
          <div className="label">Qatlamlar</div>
          <Check label="Kamera ko‘rish sektorlari" checked={layers.coverage} onChange={(v) => setLayer('coverage', v)} />
          <Check label="Wi-Fi qamrovi" checked={layers.wifi} onChange={(v) => setLayer('wifi', v)} />
          <Check label="Kabel ulanishlari (switch → qurilma)" checked={layers.links} onChange={(v) => setLayer('links', v)} />
          <Check label="Offline mayoqlari" checked={layers.beacons} onChange={(v) => setLayer('beacons', v)} />
          <Check label="Holat belgilari (qurilma ustida)" checked={layers.pins !== false} onChange={(v) => setLayer('pins', v)} />
          <Check label="Yuqori grafika (soya, AO, yorug‘lik)" checked={layers.hq !== false} onChange={(v) => setLayer('hq', v)} />
          <Check label="Reja elementlari (devor, liniya, stellaj)" checked={layers.shapes} onChange={(v) => setLayer('shapes', v)} />
          {layers.shapes && <Check label="Past devorlar (kesim ko‘rinishi)" checked={layers.lowWalls} onChange={(v) => setLayer('lowWalls', v)} />}
          <Check label="Network point’lar" checked={layers.points} onChange={(v) => setLayer('points', v)} />
          {scene?.floor.model_file && <Check label="Import qilingan GLB model" checked={layers.model} onChange={(v) => setLayer('model', v)} />}
          <label className="flex items-center gap-2 pt-1 text-[12px]">
            <span className="text-muted">Belgilar o‘lchami</span>
            <input type="range" min={1} max={5} step={0.5} value={iconScale} onChange={(e) => setIconScale(Number(e.target.value))} className="flex-1 accent-[rgb(var(--accent))]" />
            <span className="w-6 tabular-nums">{iconScale}×</span>
          </label>
        </div>

        {floor && (
          <Button size="sm" className={clsx('w-full', querying && '!border-accent !bg-accent/20')} onClick={() => setQuerying(!querying)}>
            <Crosshair className="h-3.5 w-3.5" /> {querying ? 'Nuqtani bosing… (Esc)' : 'Bu joyni qaysi kameralar ko‘radi?'}
          </Button>
        )}
        {floor && op && (
          <Button size="sm" className="w-full" onClick={() => setRoomForm('new')}>
            <Plus className="h-3.5 w-3.5" /> Zona / xona qo‘shish
          </Button>
        )}
        <TypeFilter hidden={hidden} setHidden={setHidden} />
        {op && floor && <UnplacedList placingId={placing?.id ?? null} onPlaceStart={(d: Device | null) => setPlacing(d ? { id: d.id, name: d.name } : null)} />}
        <Legend />
      </aside>

      <div ref={viewRef} className="relative min-w-0 flex-1 bg-[#0b1018]">
        {!buildings ? (
          <Spinner />
        ) : buildings.length === 0 ? (
          <Empty text="Hali bino yaratilmagan. Chap paneldagi “+” orqali bino va qavat qo‘shing.">{null}</Empty>
        ) : !floor ? (
          <Empty text="Bu binoda qavat yo‘q. Chap paneldan qavat qo‘shing." />
        ) : isLoading || !scene ? (
          <Spinner />
        ) : (
          <BuildingScene
            scene={scene}
            floors={floors ?? []}
            hiddenTypes={hidden}
            layers={layers}
            iconScale={iconScale}
            placing={!!placing}
            querying={querying}
            selectedRoom={room}
            selectedDevice={picked?.id ?? null}
            path={pathIds}
            focus={focus}
            onPickDevice={pick}
            onPickRoom={setRoom}
            onPickPoint={(p) => {
              setPoint(p)
              setPicked(null)
            }}
            onPlace={place}
            onQuery={(x, z) => {
              setQueryPt({ x, z })
              setQuerying(false)
            }}
            walk={walk}
            onWalkExit={() => setWalk(false)}
            onZone={setZone}
            onPose={setPose}
            onCapture={onCapture}
          />
        )}

        {scene && floor && (
          <ViewTools
            target={viewRef}
            capture={() => captureRef.current?.() ?? null}
            floorId={floor.id}
            name={`${building?.name ?? 'bino'}-${floor.name}`}
            walk={walk}
          />
        )}

        {scene && !walk && !placing && (
          <button
            onClick={() => {
              setQuerying(false)
              setWalk(true)
            }}
            className="glass-strong absolute left-3 top-3 flex items-center gap-2 rounded-full px-3.5 py-2 text-[12px] font-medium text-fg transition-colors hover:border-accent/50"
            title="Birinchi shaxs ko‘rinishida zavod ichida yurish"
            data-testid="walk-enter"
          >
            <Footprints className="h-4 w-4 text-accent" /> Ichkariga kirish
          </button>
        )}

        {walk && (
          <>
            <div className="pointer-events-none absolute left-1/2 top-1/2 h-3 w-3 -translate-x-1/2 -translate-y-1/2 rounded-full border border-white/70" />
            <div className="glass-strong absolute left-1/2 top-3 flex -translate-x-1/2 items-center gap-3 rounded-full py-1.5 pl-4 pr-1.5 text-[12px]" data-testid="walk-hud">
              <span className="flex items-center gap-1.5 whitespace-nowrap">
                <Footprints className="h-3.5 w-3.5 text-accent" />
                {zone ? (
                  <>
                    <b>{zone.number}</b> {zone.name} <span className="text-muted">· {roomKindLabel[zone.kind] ?? zone.kind}</span>
                  </>
                ) : (
                  <span className="text-muted">Zonadan tashqarida</span>
                )}
              </span>
              <span className="hidden whitespace-nowrap text-muted xl:inline">W A S D — yurish · Shift — tez · sichqonchani bosib suring — qarash · Q/E — burilish</span>
              <button className="whitespace-nowrap rounded-full bg-accent px-3 py-1 font-medium text-[#0B0E14]" onClick={() => setWalk(false)} data-testid="walk-exit">
                Chiqish (Esc)
              </button>
            </div>
            {scene && (
              <div className="glass-strong absolute bottom-14 left-3 rounded-xl p-1.5">
                <Minimap scene={scene} pose={pose} />
              </div>
            )}
          </>
        )}

        {placing && (
          <div className="absolute left-1/2 top-3 -translate-x-1/2 rounded-full bg-accent px-3.5 py-1.5 text-[12px] font-medium text-[#0B0E14] shadow-lg">
            <b>{placing.name}</b> — joylashtirish uchun qavat yoki zonani bosing (Esc — bekor qilish)
          </div>
        )}

        {scene && (
          <div className="glass absolute bottom-3 left-3 max-w-[60%] rounded-md px-3 py-1.5 text-[11px] text-muted">
            {scene.devices.length} qurilma · {scene.rooms.length} zona · {scene.shapes.length} reja elementi · {scene.links.length} ulanish
            {layers.coverage && camsNoSector > 0 && ` · ${camsNoSector}/${camsTotal} kamerada sektor kiritilmagan`}
            {scene.devices.some((d) => d.sim) && <span className="ml-1 text-purple-300">· SIMULYATSIYA</span>}
          </div>
        )}

        {scene && !walk && problems.length > 0 && !picked && !room && !queryPt && (
          <div className="glass absolute right-3 top-3 w-72 rounded-xl p-3 shadow-xl">
            <div className="mb-1.5 flex items-center gap-1.5 text-[12px] font-semibold">
              <AlertTriangle className="h-3.5 w-3.5 text-red-400" /> Shu qavatdagi muammolar: {problems.length}
            </div>
            <div className="max-h-72 space-y-0.5 overflow-y-auto">
              {problems.slice(0, 100).map(({ d, s }) => (
                <button
                  key={d.id}
                  onClick={() => {
                    pick(d)
                    setFocus({ x: d.x, z: d.z, dist: 18, key: Date.now() })
                  }}
                  className="flex w-full items-center gap-2 rounded px-1.5 py-1 text-left text-[12px] hover:bg-panel2"
                >
                  <span className="h-2 w-2 shrink-0 rounded-full" style={{ background: statusColor[s] }} />
                  <span className="flex-1 truncate">{d.name}</span>
                  <span className="text-[10px] text-muted">{deviceTypeLabel[d.type] ?? d.type}</span>
                </button>
              ))}
            </div>
          </div>
        )}

        {(picked || point || room || queryPt) && (
          <div className="glass absolute right-3 top-3 max-h-[calc(100%-1.5rem)] w-96 space-y-3 overflow-y-auto rounded-xl p-3 shadow-xl">
            <div className="flex justify-end">
              <button
                className="text-muted hover:text-fg"
                onClick={() => {
                  setPicked(null)
                  setPoint(null)
                  setRoom(null)
                  setQueryPt(null)
                }}
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            {queryPt && (
              <div className="space-y-1.5">
                <b className="text-[13px]">
                  Nuqta ({queryPt.x.toFixed(1)}; {queryPt.z.toFixed(1)}) — {seeing.length} ta kamera ko‘radi
                </b>
                {seeing.length === 0 && <Notice tone="warn">Bu nuqta hech bir kamera sektoriga tushmaydi (ko‘r zona) yoki kameralarda sektor kiritilmagan.</Notice>}
                {seeing.length > 0 && seeing.every(({ d }) => liveStatus(d.id, d.status) !== 'online') && <Notice tone="warn">Bu nuqtani ko‘radigan kameralarning hech biri hozir online emas.</Notice>}
                {seeing.map(({ d, dist }) => (
                  <button key={d.id} onClick={() => pick(d)} className="flex w-full items-center gap-2 rounded border border-line px-2 py-1 text-left text-[12px] hover:bg-panel2">
                    <span className="flex-1 truncate">{d.name}</span>
                    <span className="text-[10px] text-muted">{dist.toFixed(0)} m</span>
                    <StatusBadge status={liveStatus(d.id, d.status)} />
                  </button>
                ))}
                <div className="text-[10px] text-muted">Hisob kiritilgan yo‘nalish/burchak/masofa bo‘yicha; devorlar to‘sishi hisobga olinmaydi.</div>
              </div>
            )}
            {picked && (
              <div className="space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <b className="block truncate">{picked.name}</b>
                    <span className="text-[11px] text-muted">
                      {deviceTypeLabel[picked.type] ?? picked.type}
                      {picked.ip ? ` · ${picked.ip}` : ''}
                    </span>
                  </div>
                  <StatusBadge status={liveStatus(picked.id, picked.status)} />
                </div>
                {picked.sim && <Notice>Simulyatsiya qurilmasi — real uskuna emas</Notice>}
                <div>
                  <div className="label">Ulanish zanjiri</div>
                  <ConnectionPath id={picked.id} compact />
                </div>
                <div className="flex gap-2">
                  <Button size="sm" onClick={() => openDevice(picked.id)}>
                    <Info className="h-3.5 w-3.5" /> To‘liq panel
                  </Button>
                  {op && (
                    <Button size="sm" onClick={() => setPlacing({ id: picked.id, name: picked.name })}>
                      <Move className="h-3.5 w-3.5" /> Ko‘chirish
                    </Button>
                  )}
                </div>
              </div>
            )}
            {point && (
              <div className="space-y-1">
                <div className="flex items-center justify-between">
                  <b>Network point {point.point_number}</b>
                  <OccupancyBadge o={point.occupancy} />
                </div>
                <Link to={`/network-points`} className="text-[12px] text-accent hover:underline">
                  Network point’lar ro‘yxatida ko‘rish →
                </Link>
              </div>
            )}
            {room && (
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <div>
                    <b>
                      {room.number} {room.name}
                    </b>
                    <div className="text-[11px] text-muted">
                      {roomKindLabel[room.kind]} {room.department && `· ${room.department}`} · {room.w}×{room.d} m
                    </div>
                  </div>
                  {op && (
                    <Button size="sm" variant="ghost" onClick={() => setRoomForm(room)}>
                      <Pencil className="h-3.5 w-3.5" />
                    </Button>
                  )}
                </div>
                <div className="text-[11px] text-muted">
                  {roomDevices.length} qurilma · offline: {roomDevices.filter((d) => liveStatus(d.id, d.status) === 'offline').length}
                </div>
                <div className="max-h-60 overflow-y-auto rounded-md border border-line">
                  {roomDevices.length === 0 ? (
                    <div className="p-2 text-[12px] text-muted">Zonada qurilma yo‘q</div>
                  ) : (
                    roomDevices.map((d) => (
                      <button key={d.id} onClick={() => pick(d)} className="flex w-full items-center justify-between gap-2 border-b border-line/50 px-2 py-1 text-left text-[12px] hover:bg-panel2">
                        <span className="truncate">{d.name}</span>
                        <StatusBadge status={liveStatus(d.id, d.status)} />
                      </button>
                    ))
                  )}
                </div>
              </div>
            )}
          </div>
        )}
      </div>
      {floor && <RoomForm v={roomForm} floorId={floor.id} onClose={() => setRoomForm(null)} />}
    </div>
  )
}
