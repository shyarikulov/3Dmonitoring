import { Suspense, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { Canvas, useFrame, useLoader, useThree, type ThreeEvent } from '@react-three/fiber'
import { AdaptiveDpr, Html, OrbitControls, useGLTF } from '@react-three/drei'
import * as THREE from 'three'
import { RoomEnvironment } from 'three/examples/jsm/environments/RoomEnvironment.js'
import { liveStatus, onStatus } from '@/lib/live'
import { occupancyColor, statusColor } from '@/lib/format'
import type { Floor, Room, Scene, SceneDevice, ScenePoint, Shape } from '@/lib/types'
import { rackTypes, roomKindColor } from './selection'
import { hasSector, sectorPolygon } from './geometry'
import {
  buildAccess, buildCeiling, buildColumns, buildConveyors, buildFloors, buildGround, buildMachines, buildRacks, buildWalls,
  deviceModels, deviceShape, type DevShape,
} from './factoryModels'
import { withDetail } from './materials'
import { PostFX } from './PostFX'
import { buildColliders, roomAt, startPose, step, type Colliders, type Pose } from './walk'

const shapeOf = (d: Pick<SceneDevice, 'type' | 'mount_h'>): DevShape => deviceShape(d.type, d.mount_h, rackTypes)

// Real-world-sized device models, built once and shared by every instance.
const models = deviceModels()
// connection point used by cables, beacons and tooltips when a device has no mount height
const defaultY: Record<DevShape, number> = { netcab: 1.2, rack: 1.6, cam: 3, dome: 3, ap: 3, pc: 0.95, printer: 0.9, box: 0.95 }
const bodyMat = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 0.5, metalness: 0.15 })
// LEDs and light panels are HDR (> 1) so only they bloom in high quality
const ledMat = new THREE.MeshBasicMaterial({ toneMapped: false })
ledMat.color.setScalar(3)
const pinGeom = new THREE.OctahedronGeometry(0.22, 0)
const pinMat = new THREE.MeshBasicMaterial({ toneMapped: false, transparent: true, opacity: 0.9 })
// plan materials with world-space procedural detail (materials.ts): matte building
// elements, brushed metal for machines, patterned zone floors, asphalt yard, clear glass
const planMat = withDetail(new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 0.85, metalness: 0.02 }), { scale: 0.35, strength: 0.07 })
const metalMat = withDetail(new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 0.38, metalness: 0.55 }), { scale: 0.9, strength: 0.05 })
const floorMat = withDetail(new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 0.75, metalness: 0.05 }), { scale: 0.18, strength: 0.09, floor: true })
const groundMat = withDetail(new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 0.95, metalness: 0 }), { scale: 0.5, strength: 0.14 })
const glassMat = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 0.05, metalness: 0.1, transparent: true, opacity: 0.35, depthWrite: false })
const lightGeom = new THREE.BoxGeometry(1.4, 0.07, 0.35)
const lightMat = new THREE.MeshBasicMaterial({ color: '#fff4dc', toneMapped: false })
lightMat.color.multiplyScalar(2.6)
const EYE = 1.65
const pointGeom = new THREE.CylinderGeometry(0.13, 0.13, 0.05, 10)
const pointMaterial = new THREE.MeshStandardMaterial({ roughness: 0.6 })
const beaconGeom = new THREE.CylinderGeometry(0.12, 0.12, 1, 8)
const beaconMat = new THREE.MeshBasicMaterial({ color: '#FF5D62', transparent: true, opacity: 0.85 })
const noRaycast = () => null

export interface Layers {
  coverage: boolean
  wifi: boolean
  links: boolean
  points: boolean
  shapes: boolean
  lowWalls: boolean
  model: boolean
  beacons: boolean
  /** status markers floating above devices (readable from far away) */
  pins?: boolean
  /** high-quality rendering: shadows, ambient occlusion, bloom (off on weak GPUs) */
  hq?: boolean
}

export interface SceneProps {
  scene: Scene
  floors: Floor[]
  hiddenTypes: Set<string>
  layers: Layers
  iconScale: number
  placing: boolean
  querying: boolean
  selectedRoom: Room | null
  selectedDevice: number | null
  path: number[]
  focus: { x: number; z: number; dist: number; key: number } | null
  onPickDevice: (d: SceneDevice) => void
  onPickRoom: (r: Room | null) => void
  onPickPoint: (p: ScenePoint) => void
  onPlace: (x: number, z: number) => void
  onQuery: (x: number, z: number) => void
  /** first-person walk through the floor (WASD + drag to look) */
  walk?: boolean
  onWalkExit?: () => void
  /** zone the walker is currently in */
  onZone?: (r: Room | null) => void
  /** walker position and heading (throttled), for the minimap */
  onPose?: (p: Pose) => void
  /** receives a function that renders the current view and returns it as a PNG data URL */
  onCapture?: (capture: () => string) => void
}

const devY = (d: SceneDevice) => d.mount_h ?? defaultY[shapeOf(d)]

export function BuildingScene(p: SceneProps) {
  const { width: w, depth: d } = p.scene.floor
  const walk = !!p.walk
  // a walk always shows full-height walls: you cannot walk through a cut-away building
  const low = walk ? false : p.layers.lowWalls
  const hq = p.layers.hq !== false
  return (
    <Canvas
      // always on demand: a frame is drawn only when something changes (also while walking)
      frameloop="demand"
      performance={{ min: 0.5 }}
      dpr={[1, 1.5]}
      shadows={hq ? 'soft' : false}
      gl={{ antialias: true, powerPreference: 'high-performance' }}
      camera={{ position: [w / 2, Math.max(w, d) * 0.75, d * 1.35], fov: 45, near: 0.1, far: 4000 }}
      style={{ cursor: p.placing || p.querying ? 'crosshair' : walk ? 'grab' : 'default' }}
      onPointerMissed={() => p.onPickRoom(null)}
    >
      <color attach="background" args={[walk ? '#151a21' : '#0B0E14']} />
      {walk && <fog attach="fog" args={['#151a21', 35, 160]} />}
      <ambientLight intensity={walk ? 0.4 : 0.3} />
      <Sun floor={p.scene.floor} walk={walk} shadows={hq} />
      <hemisphereLight args={['#e8eefc', '#3a3f46', walk ? 0.85 : 0.6]} />
      <Env />
      {/* lowers the pixel ratio while the camera moves, back to full when it stops */}
      <AdaptiveDpr pixelated />
      <PostFX enabled={hq} />
      <Capture onCapture={p.onCapture} />
      {walk ? (
        <WalkControls scene={p.scene} room={p.selectedRoom} onExit={p.onWalkExit} onZone={p.onZone} onPose={p.onPose} />
      ) : (
        <OrbitControls makeDefault regress enableDamping dampingFactor={0.12} target={[w / 2, 0, d / 2]} maxPolarAngle={Math.PI / 2.05} minDistance={2} maxDistance={Math.max(w, d) * 4} />
      )}
      <Slab {...p} />
      <Ground floor={p.scene.floor} />
      <ZoneFloors rooms={p.scene.rooms} />
      {p.scene.floor.plan_image && (
        <Suspense fallback={null}>
          <PlanImage floor={p.scene.floor} />
        </Suspense>
      )}
      {!walk && <OtherFloors floors={p.floors} current={p.scene.floor} />}
      {p.scene.rooms.map((r) => (
        <RoomMesh key={r.id} room={r} selected={p.selectedRoom?.id === r.id} capture={p.placing || p.querying} label={!walk} onPick={p.onPickRoom} onPoint={p.placing ? p.onPlace : p.onQuery} />
      ))}
      {p.layers.shapes && <Shapes shapes={p.scene.shapes} floor={p.scene.floor} low={low} walk={walk} />}
      {walk && <Ceiling floor={p.scene.floor} />}
      <Devices devices={p.scene.devices} hidden={p.hiddenTypes} scale={p.iconScale} walk={walk} pins={p.layers.pins !== false} onPick={p.onPickDevice} />
      {p.layers.beacons && <Beacons devices={p.scene.devices} hidden={p.hiddenTypes} />}
      {p.layers.coverage && !p.hiddenTypes.has('ip_camera') && <Coverage devices={p.scene.devices} />}
      {p.layers.wifi && !p.hiddenTypes.has('access_point') && <WifiRings devices={p.scene.devices} />}
      {(p.layers.links || p.path.length > 1) && <Links scene={p.scene} all={p.layers.links} path={p.path} />}
      {p.layers.points && <Points points={p.scene.points} onPick={p.onPickPoint} />}
      <Selected devices={p.scene.devices} id={p.selectedDevice} />
      {p.layers.model && p.scene.floor.model_file && (
        <Suspense fallback={null}>
          <Model url={`/api/models/${p.scene.floor.model_file}`} />
        </Suspense>
      )}
      <FocusRoom room={p.selectedRoom} />
      <FocusPoint focus={p.focus} />
    </Canvas>
  )
}

function Slab({ scene, placing, querying, onPlace, onQuery }: SceneProps) {
  const { width: w, depth: d } = scene.floor
  const grid = useMemo(() => {
    const step = Math.max(w, d) > 120 ? 10 : 1
    const size = Math.ceil(Math.max(w, d) / step) * step
    const g = new THREE.GridHelper(size, size / step, '#334155', '#1e293b')
    g.position.set(size / 2, 0.005, size / 2)
    return g
  }, [w, d])
  const click = (e: ThreeEvent<MouseEvent>) => {
    if (!placing && !querying) return
    e.stopPropagation()
    if (placing) onPlace(e.point.x, e.point.z)
    else onQuery(e.point.x, e.point.z)
  }
  return (
    <group>
      <mesh position={[w / 2, -0.1, d / 2]} onClick={click} receiveShadow>
        <boxGeometry args={[w, 0.2, d]} />
        <meshStandardMaterial color="#111827" />
      </mesh>
      <primitive object={grid} raycast={noRaycast} />
    </group>
  )
}

function PlanImage({ floor }: { floor: Scene['floor'] }) {
  const tex = useLoader(THREE.TextureLoader, `/api/plans/${floor.plan_image}`)
  const invalidate = useThree((s) => s.invalidate)
  useEffect(() => {
    tex.colorSpace = THREE.SRGBColorSpace
    invalidate()
  }, [tex, invalidate])
  const pw = floor.plan_w ?? floor.width
  const pd = floor.plan_d ?? floor.depth
  return (
    // just above the zone floor finishes (0.04 m) so an uploaded plan stays visible
    <mesh rotation-x={-Math.PI / 2} position={[floor.plan_x + pw / 2, 0.043, floor.plan_z + pd / 2]} raycast={noRaycast}>
      <planeGeometry args={[pw, pd]} />
      <meshBasicMaterial map={tex} transparent opacity={floor.plan_opacity} depthWrite={false} />
    </mesh>
  )
}

function OtherFloors({ floors, current }: { floors: Floor[]; current: Scene['floor'] }) {
  return (
    <group>
      {floors
        .filter((f) => f.id !== current.id)
        .map((f) => {
          const y = f.level < current.level ? -0.4 * (current.level - f.level) : current.height * (f.level - current.level)
          return f.level < current.level ? (
            <mesh key={f.id} position={[current.width / 2, y - 0.1, current.depth / 2]} raycast={noRaycast}>
              <boxGeometry args={[current.width, 0.2, current.depth]} />
              <meshStandardMaterial color="#1f2937" transparent opacity={0.3} />
            </mesh>
          ) : (
            <FloorOutline key={f.id} y={y} w={current.width} d={current.depth} />
          )
        })}
    </group>
  )
}

function FloorOutline({ y, w, d }: { y: number; w: number; d: number }) {
  const geo = useMemo(() => new THREE.EdgesGeometry(new THREE.BoxGeometry(w, 0.2, d)), [w, d])
  return (
    <lineSegments geometry={geo} position={[w / 2, y, d / 2]} raycast={noRaycast}>
      <lineBasicMaterial color="#334155" transparent opacity={0.6} />
    </lineSegments>
  )
}

/** All zone floor finishes (epoxy, concrete, tiles ...) in one mesh. */
function ZoneFloors({ rooms }: { rooms: Room[] }) {
  const geo = useMemo(() => buildFloors(rooms), [rooms])
  useEffect(() => () => geo?.dispose(), [geo])
  if (!geo) return null
  return <mesh geometry={geo} material={floorMat} receiveShadow raycast={noRaycast} />
}

/** Transparent pick surface + outline + name of a zone (the visible finish is ZoneFloors). */
function RoomMesh({ room: r, selected, capture, label, onPick, onPoint }: { room: Room; selected: boolean; capture: boolean; label: boolean; onPick: (r: Room) => void; onPoint: (x: number, z: number) => void }) {
  const color = roomKindColor[r.kind] ?? '#64748b'
  const edges = useMemo(() => {
    const g = new THREE.BufferGeometry()
    const y = 0.05
    g.setAttribute('position', new THREE.Float32BufferAttribute([0, y, 0, r.w, y, 0, r.w, y, 0, r.w, y, r.d, r.w, y, r.d, 0, y, r.d, 0, y, r.d, 0, y, 0], 3))
    return g
  }, [r.w, r.d])
  return (
    <group position={[r.x, 0, r.z]}>
      <mesh
        rotation-x={-Math.PI / 2}
        position={[r.w / 2, 0.02, r.d / 2]}
        onClick={(e) => {
          e.stopPropagation()
          if (capture) onPoint(e.point.x, e.point.z)
          else onPick(r)
        }}
      >
        <planeGeometry args={[r.w, r.d]} />
        <meshBasicMaterial color={color} transparent opacity={selected ? 0.28 : 0} depthWrite={false} />
      </mesh>
      <lineSegments geometry={edges} raycast={noRaycast}>
        <lineBasicMaterial color={selected ? '#93c5fd' : color} transparent opacity={selected ? 1 : 0.35} />
      </lineSegments>
      {label && (
        <Html position={[r.w / 2, 0.5, r.d / 2]} center distanceFactor={Math.max(30, Math.min(r.w, r.d) * 3)} zIndexRange={[10, 0]} style={{ pointerEvents: 'none' }}>
          <div className="whitespace-nowrap rounded bg-black/55 px-1.5 py-0.5 text-center text-[11px] font-medium leading-tight text-white">
            <div>{r.number}</div>
            {r.name && <div className="text-[10px] font-normal text-white/75">{r.name}</div>}
          </div>
        </Html>
      )}
    </group>
  )
}

// ---------- floor plan: every category is one merged, vertex-coloured mesh ----------

const signKinds = new Set(['label', 'conveyor', 'dock_in', 'dock_out', 'entrance', 'exit', 'stairs'])
const signColor: Record<string, string> = {
  dock_in: 'bg-cyan-500/80 text-white',
  dock_out: 'bg-indigo-500/80 text-white',
  entrance: 'bg-emerald-600/85 text-white',
  exit: 'bg-green-600/90 text-white',
  stairs: 'bg-slate-600/85 text-white',
}

function Shapes({ shapes, floor, low, walk }: { shapes: Shape[]; floor: Scene['floor']; low: boolean; walk: boolean }) {
  const floorH = floor.height
  const geos = useMemo(
    () => ({
      walls: buildWalls(shapes, floorH, low),
      columns: buildColumns(shapes, floorH, low),
      conveyors: buildConveyors(shapes),
      machines: buildMachines(shapes),
      racks: buildRacks(shapes, low),
      access: buildAccess(shapes, floorH, floor.width, floor.depth, low),
    }),
    [shapes, floorH, low, floor.width, floor.depth],
  )
  useEffect(
    () => () => {
      for (const g of [geos.walls, geos.columns, geos.conveyors, geos.machines, geos.racks, geos.access.solid, geos.access.glass]) g?.dispose()
    },
    [geos],
  )
  const labels = shapes.filter((s) => s.label && signKinds.has(s.kind))
  return (
    <group>
      {geos.walls && <mesh geometry={geos.walls} material={planMat} castShadow receiveShadow raycast={noRaycast} />}
      {geos.columns && <mesh geometry={geos.columns} material={planMat} castShadow receiveShadow raycast={noRaycast} />}
      {geos.racks && <mesh geometry={geos.racks} material={planMat} castShadow receiveShadow raycast={noRaycast} />}
      {geos.access.solid && <mesh geometry={geos.access.solid} material={planMat} castShadow receiveShadow raycast={noRaycast} />}
      {geos.access.glass && <mesh geometry={geos.access.glass} material={glassMat} raycast={noRaycast} renderOrder={1} />}
      {geos.conveyors && <mesh geometry={geos.conveyors} material={metalMat} castShadow receiveShadow raycast={noRaycast} />}
      {geos.machines && <mesh geometry={geos.machines} material={metalMat} castShadow receiveShadow raycast={noRaycast} />}
      {labels.slice(0, 160).map((s, i) => {
        const gate = s.kind !== 'label' && s.kind !== 'conveyor'
        // gate signs hang above the opening, line names float over the belt
        const y = s.kind === 'stairs' ? Math.max(2.5, s.h * 0.6) : gate ? Math.min(floorH - 0.3, (s.h || 2.2) + 1.2) : (s.h || 1) + 0.8
        return (
          <Html
            key={i}
            position={[s.x + (s.kind === 'label' ? 0 : s.w / 2), y, s.z + (s.kind === 'label' ? 0 : s.d / 2)]}
            center
            distanceFactor={walk ? 14 : 60}
            zIndexRange={[5, 0]}
            style={{ pointerEvents: 'none' }}
          >
            <div className={`whitespace-nowrap rounded px-1.5 py-0.5 text-[10px] font-medium ${signColor[s.kind] ?? 'bg-amber-500/25 text-amber-100'}`}>{s.label}</div>
          </Html>
        )
      })}
    </group>
  )
}

/** Ceiling, roof trusses and LED high-bay lights — only while walking (they would hide the plan from above). */
function Ceiling({ floor }: { floor: Scene['floor'] }) {
  const { geo, lights } = useMemo(() => buildCeiling(floor.width, floor.depth, floor.height), [floor.width, floor.depth, floor.height])
  useEffect(() => () => geo?.dispose(), [geo])
  const ref = useRef<THREE.InstancedMesh>(null)
  useLayoutEffect(() => {
    const m = ref.current
    if (!m) return
    const mx = new THREE.Matrix4()
    lights.forEach(([x, z], i) => m.setMatrixAt(i, mx.makeTranslation(x, floor.height - 1.2, z)))
    m.instanceMatrix.needsUpdate = true
    m.computeBoundingSphere()
  }, [lights, floor.height])
  return (
    <group>
      {/* the ceiling must not cast the sun's shadow, or the whole hall would be in shade */}
      {geo && <mesh geometry={geo} material={planMat} raycast={noRaycast} />}
      {lights.length > 0 && <instancedMesh key={lights.length} ref={ref} args={[lightGeom, lightMat, lights.length]} raycast={noRaycast} />}
    </group>
  )
}

/** Soft studio reflections for metal and glass, generated locally (no HDR download). */
function Env() {
  const gl = useThree((s) => s.gl)
  const scene = useThree((s) => s.scene)
  useEffect(() => {
    const pm = new THREE.PMREMGenerator(gl)
    const env = pm.fromScene(new RoomEnvironment(), 0.04).texture
    scene.environment = env
    scene.environmentIntensity = 0.45
    return () => {
      scene.environment = null
      env.dispose()
      pm.dispose()
    }
  }, [gl, scene])
  return null
}

/**
 * Daylight through the roof. In high quality it casts one soft shadow map over the whole
 * floor (machines, racks, walls and devices onto the floor finishes).
 */
function Sun({ floor, walk, shadows }: { floor: Scene['floor']; walk: boolean; shadows: boolean }) {
  const ref = useRef<THREE.DirectionalLight>(null)
  const scene = useThree((s) => s.scene)
  const { width: w, depth: d } = floor
  useLayoutEffect(() => {
    const l = ref.current
    if (!l) return
    l.target.position.set(w / 2, 0, d / 2)
    scene.add(l.target)
    const half = Math.hypot(w, d) / 2 + 4
    const cam = l.shadow.camera as THREE.OrthographicCamera
    cam.left = -half
    cam.right = half
    cam.top = half
    cam.bottom = -half
    cam.near = 1
    cam.far = 400
    cam.updateProjectionMatrix()
    l.shadow.mapSize.set(2048, 2048)
    l.shadow.bias = -0.0004
    l.shadow.normalBias = 0.04
    l.shadow.radius = 3
    l.shadow.needsUpdate = true
    return () => {
      scene.remove(l.target)
    }
  }, [w, d, scene])
  return <directionalLight ref={ref} position={[w * 0.5 + 60, 140, d * 0.5 - 70]} intensity={walk ? 0.55 : 1.15} castShadow={shadows} />
}

function Ground({ floor }: { floor: Scene['floor'] }) {
  const geo = useMemo(() => buildGround(floor.width, floor.depth), [floor.width, floor.depth])
  useEffect(() => () => geo.dispose(), [geo])
  return <mesh geometry={geo} material={groundMat} receiveShadow raycast={noRaycast} />
}

/**
 * First-person walk: W/A/S/D or arrows to move, Shift to run, Q/E to turn, drag with the
 * mouse to look around, Esc to leave. Walls, machines, racks and conveyors block the way.
 */
function WalkControls({ scene, room, onExit, onZone, onPose }: { scene: Scene; room: Room | null; onExit?: () => void; onZone?: (r: Room | null) => void; onPose?: (p: Pose) => void }) {
  const camera = useThree((s) => s.camera) as THREE.PerspectiveCamera
  const gl = useThree((s) => s.gl)
  const invalidate = useThree((s) => s.invalidate)
  const colliders = useMemo<Colliders>(() => buildColliders(scene.shapes, scene.floor.width, scene.floor.depth), [scene.shapes, scene.floor.width, scene.floor.depth])
  // start pose is decided once per walk; later room/scene refetches must not teleport the walker
  const pose = useRef<Pose & { pitch: number }>({ ...startPose(scene.shapes, colliders, room), pitch: -0.04 })
  const keys = useRef(new Set<string>())
  const zone = useRef<number | null | undefined>(undefined)
  const zoneT = useRef(0)
  const exitRef = useRef(onExit)
  exitRef.current = onExit

  useEffect(() => {
    const prev = { pos: camera.position.clone(), quat: camera.quaternion.clone(), fov: camera.fov, near: camera.near }
    camera.fov = 72
    camera.near = 0.05
    camera.updateProjectionMatrix()
    const typing = (e: KeyboardEvent) => e.target instanceof HTMLElement && /INPUT|TEXTAREA|SELECT/.test(e.target.tagName)
    const down = (e: KeyboardEvent) => {
      if (typing(e)) return
      if (e.key === 'Escape') exitRef.current?.()
      keys.current.add(e.code)
      if (e.code.startsWith('Arrow')) e.preventDefault()
      invalidate()
    }
    const up = (e: KeyboardEvent) => keys.current.delete(e.code)
    const clear = () => keys.current.clear()
    let drag: { x: number; y: number } | null = null
    const pd = (e: PointerEvent) => {
      drag = { x: e.clientX, y: e.clientY }
    }
    const pm = (e: PointerEvent) => {
      if (!drag) return
      const p = pose.current
      p.yaw -= (e.clientX - drag.x) * 0.0035
      p.pitch = Math.max(-1.2, Math.min(1.2, p.pitch - (e.clientY - drag.y) * 0.0035))
      drag = { x: e.clientX, y: e.clientY }
      invalidate()
    }
    const pu = () => {
      drag = null
    }
    const el = gl.domElement
    el.addEventListener('pointerdown', pd)
    window.addEventListener('pointermove', pm)
    window.addEventListener('pointerup', pu)
    window.addEventListener('keydown', down)
    window.addEventListener('keyup', up)
    window.addEventListener('blur', clear)
    invalidate()
    return () => {
      el.removeEventListener('pointerdown', pd)
      window.removeEventListener('pointermove', pm)
      window.removeEventListener('pointerup', pu)
      window.removeEventListener('keydown', down)
      window.removeEventListener('keyup', up)
      window.removeEventListener('blur', clear)
      camera.position.copy(prev.pos)
      camera.quaternion.copy(prev.quat)
      camera.fov = prev.fov
      camera.near = prev.near
      camera.updateProjectionMatrix()
      onZone?.(null)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [camera, gl])

  useFrame((_, delta) => {
    const dt = Math.min(delta, 0.05)
    const k = keys.current
    const p = pose.current
    if (k.has('KeyQ')) p.yaw += 1.6 * dt
    if (k.has('KeyE')) p.yaw -= 1.6 * dt
    const f = (k.has('KeyW') || k.has('ArrowUp') ? 1 : 0) - (k.has('KeyS') || k.has('ArrowDown') ? 1 : 0)
    const r = (k.has('KeyD') || k.has('ArrowRight') ? 1 : 0) - (k.has('KeyA') || k.has('ArrowLeft') ? 1 : 0)
    // keep drawing only while a movement key is held; standing still costs no GPU time
    if (f || r || k.has('KeyQ') || k.has('KeyE')) invalidate()
    if (f || r) {
      const speed = (k.has('ShiftLeft') || k.has('ShiftRight') ? 9 : 3.5) * dt
      const len = Math.hypot(f, r)
      const s = Math.sin(p.yaw)
      const c = Math.cos(p.yaw)
      // forward = (-sin, -cos), right = (cos, -sin)
      const dx = ((-s * f + c * r) / len) * speed
      const dz = ((-c * f - s * r) / len) * speed
      ;[p.x, p.z] = step(colliders, p.x, p.z, dx, dz)
    }
    camera.position.set(p.x, EYE, p.z)
    camera.rotation.set(p.pitch, p.yaw, 0, 'YXZ')
    // real elapsed time (not the capped dt) so the zone name also updates on slow GPUs
    zoneT.current += delta
    if (zone.current === undefined || zoneT.current > 0.3) {
      zoneT.current = 0
      onPose?.({ x: p.x, z: p.z, yaw: p.yaw })
      const z = roomAt(scene.rooms, p.x, p.z)
      if ((z?.id ?? null) !== zone.current) {
        zone.current = z?.id ?? null
        onZone?.(z)
      }
    }
  })
  return null
}

// ---------- devices ----------

function Devices({ devices, hidden, scale, walk, pins, onPick }: { devices: SceneDevice[]; hidden: Set<string>; scale: number; walk: boolean; pins: boolean; onPick: (d: SceneDevice) => void }) {
  const groups = useMemo(() => {
    const g: Record<DevShape, SceneDevice[]> = { netcab: [], rack: [], cam: [], dome: [], ap: [], pc: [], printer: [], box: [] }
    for (const d of devices) g[shapeOf(d)].push(d)
    return g
  }, [devices])
  return (
    <>
      {(Object.keys(groups) as DevShape[]).map((s) =>
        groups[s].length ? (
          <DeviceGroup key={s + groups[s].length} shape={s} devices={groups[s]} hidden={hidden} scale={scale} walk={walk} pins={pins} onPick={onPick} />
        ) : null,
      )}
    </>
  )
}

const tmpColor = new THREE.Color()

/**
 * One device category = three InstancedMeshes: the real-looking body (neutral colours),
 * its LEDs and a status pin above it, both in the live status colour. Thousands of
 * devices stay at a handful of draw calls; status changes recolour single instances.
 */
function DeviceGroup({ shape, devices, hidden, scale, walk, pins, onPick }: { shape: DevShape; devices: SceneDevice[]; hidden: Set<string>; scale: number; walk: boolean; pins: boolean; onPick: (d: SceneDevice) => void }) {
  const body = useRef<THREE.InstancedMesh>(null)
  const led = useRef<THREE.InstancedMesh>(null)
  const pin = useRef<THREE.InstancedMesh>(null)
  const invalidate = useThree((s) => s.invalidate)
  const [hover, setHover] = useState<SceneDevice | null>(null)
  const index = useMemo(() => new Map(devices.map((d, i) => [d.id, i])), [devices])
  const model = models[shape]
  // small mounted devices are enlarged in the overview so they stay findable; furniture-sized ones never are
  const bodyScale = walk || model.floor ? 1 : scale
  const pinScale = walk ? 0.45 : scale

  useLayoutEffect(() => {
    const b = body.current
    const l = led.current
    const p = pin.current
    if (!b || !l || !p) return
    const o = new THREE.Object3D()
    devices.forEach((d, i) => {
      const off = hidden.has(d.type)
      const y = model.floor ? 0 : devY(d)
      o.position.set(d.x, y, d.z)
      o.rotation.set(0, d.heading != null ? (-d.heading * Math.PI) / 180 : 0, 0)
      o.scale.setScalar(off ? 0 : bodyScale)
      o.updateMatrix()
      b.setMatrixAt(i, o.matrix)
      l.setMatrixAt(i, o.matrix)
      o.position.set(d.x, y + model.top * bodyScale + 0.35 * pinScale, d.z)
      o.rotation.set(0, 0, 0)
      o.scale.setScalar(off || !pins ? 0 : pinScale)
      o.updateMatrix()
      p.setMatrixAt(i, o.matrix)
      tmpColor.set(statusColor[liveStatus(d.id, d.status)])
      l.setColorAt(i, tmpColor)
      p.setColorAt(i, tmpColor)
    })
    for (const m of [b, l, p]) {
      m.instanceMatrix.needsUpdate = true
      if (m.instanceColor) m.instanceColor.needsUpdate = true
      m.computeBoundingSphere()
    }
    invalidate()
  }, [devices, hidden, bodyScale, pinScale, pins, model, invalidate])

  // live status -> recolour one LED + pin, no React re-render
  useEffect(
    () =>
      onStatus((id, s) => {
        const i = index.get(id)
        if (i === undefined || !led.current || !pin.current) return
        tmpColor.set(statusColor[s])
        for (const m of [led.current, pin.current]) {
          m.setColorAt(i, tmpColor)
          if (m.instanceColor) m.instanceColor.needsUpdate = true
        }
        invalidate()
      }),
    [index, invalidate],
  )

  const events = {
    onClick: (e: ThreeEvent<MouseEvent>) => {
      e.stopPropagation()
      // a drag (looking around / orbiting) is not a click
      if (e.delta > 5) return
      if (e.instanceId != null) onPick(devices[e.instanceId])
    },
    onPointerMove: (e: ThreeEvent<PointerEvent>) => {
      e.stopPropagation()
      if (e.instanceId != null && devices[e.instanceId] !== hover) setHover(devices[e.instanceId])
    },
    onPointerOut: () => setHover(null),
  }
  return (
    <>
      <instancedMesh ref={body} args={[model.body, bodyMat, devices.length]} castShadow {...events} />
      <instancedMesh ref={led} args={[model.led, ledMat, devices.length]} raycast={noRaycast} />
      <instancedMesh ref={pin} args={[pinGeom, pinMat, devices.length]} {...events} />
      {hover && (
        <Html position={[hover.x, devY(hover) + 1, hover.z]} center style={{ pointerEvents: 'none' }}>
          <div className="whitespace-nowrap rounded-md border border-white/10 bg-black/80 px-2 py-1 text-[11px] text-white shadow">
            <b>{hover.name}</b>
            {hover.ip && <span className="ml-1.5 text-white/60">{hover.ip}</span>}
            <span className="ml-1.5" style={{ color: statusColor[liveStatus(hover.id, hover.status)] }}>
              ● {liveStatus(hover.id, hover.status)}
            </span>
            {hover.sim && <span className="ml-1.5 text-purple-300">SIM</span>}
          </div>
        </Html>
      )}
    </>
  )
}

/** Tall red markers above offline devices — visible from across a 200 m hall. */
function Beacons({ devices, hidden }: { devices: SceneDevice[]; hidden: Set<string> }) {
  const ref = useRef<THREE.InstancedMesh>(null)
  const invalidate = useThree((s) => s.invalidate)
  const index = useMemo(() => new Map(devices.map((d, i) => [d.id, i])), [devices])
  const place = (m: THREE.InstancedMesh, i: number, d: SceneDevice, on: boolean) => {
    const o = new THREE.Object3D()
    const top = devY(d) + 0.4
    o.position.set(d.x, top + 4, d.z)
    o.scale.set(on ? 1 : 0, on ? 8 : 0, on ? 1 : 0)
    o.updateMatrix()
    m.setMatrixAt(i, o.matrix)
  }
  useLayoutEffect(() => {
    const m = ref.current
    if (!m) return
    devices.forEach((d, i) => place(m, i, d, !hidden.has(d.type) && liveStatus(d.id, d.status) === 'offline'))
    m.instanceMatrix.needsUpdate = true
    m.computeBoundingSphere()
    invalidate()
  }, [devices, hidden, invalidate])
  useEffect(
    () =>
      onStatus((id, s) => {
        const i = index.get(id)
        const m = ref.current
        if (i === undefined || !m) return
        const d = devices[i]
        place(m, i, d, !hidden.has(d.type) && s === 'offline')
        m.instanceMatrix.needsUpdate = true
        m.computeBoundingSphere()
        invalidate()
      }),
    [index, devices, hidden, invalidate],
  )
  if (!devices.length) return null
  return <instancedMesh key={devices.length} ref={ref} args={[beaconGeom, beaconMat, devices.length]} raycast={noRaycast} />
}

const SECTOR_STEPS = 12

/** All camera viewing sectors in ONE mesh; colors follow live status (offline = blind spot). */
function Coverage({ devices }: { devices: SceneDevice[] }) {
  const cams = useMemo(() => devices.filter((d) => d.type === 'ip_camera' && hasSector(d)), [devices])
  const invalidate = useThree((s) => s.invalidate)
  const vertsPer = SECTOR_STEPS * 3
  const geo = useMemo(() => {
    const pos = new Float32Array(cams.length * vertsPer * 3)
    const col = new Float32Array(cams.length * vertsPer * 3)
    cams.forEach((c, ci) => {
      const poly = sectorPolygon({ x: c.x, z: c.z, heading: c.heading!, fov: c.fov!, range: c.range! }, SECTOR_STEPS)
      for (let k = 0; k < SECTOR_STEPS; k++) {
        const tri = [poly[0], poly[k + 1], poly[k + 2]]
        tri.forEach(([x, z], v) => {
          const o = (ci * vertsPer + k * 3 + v) * 3
          pos[o] = x
          pos[o + 1] = 0.06
          pos[o + 2] = z
        })
      }
    })
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.BufferAttribute(pos, 3))
    g.setAttribute('color', new THREE.BufferAttribute(col, 3))
    return g
  }, [cams, vertsPer])
  useEffect(() => () => geo.dispose(), [geo])
  const paint = (ci: number, s: string) => {
    const col = geo.getAttribute('color') as THREE.BufferAttribute
    tmpColor.set(s === 'offline' ? '#FF5D62' : s === 'online' ? '#42D6A0' : s === 'degraded' ? '#FFB454' : '#64748b')
    for (let v = 0; v < vertsPer; v++) col.setXYZ(ci * vertsPer + v, tmpColor.r, tmpColor.g, tmpColor.b)
    col.needsUpdate = true
  }
  useLayoutEffect(() => {
    cams.forEach((c, i) => paint(i, liveStatus(c.id, c.status)))
    invalidate()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cams, geo])
  const index = useMemo(() => new Map(cams.map((c, i) => [c.id, i])), [cams])
  useEffect(
    () =>
      onStatus((id, s) => {
        const i = index.get(id)
        if (i === undefined) return
        paint(i, s)
        invalidate()
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [index, geo],
  )
  if (!cams.length) return null
  return (
    <mesh geometry={geo} raycast={noRaycast} renderOrder={2}>
      <meshBasicMaterial vertexColors transparent opacity={0.2} depthWrite={false} side={THREE.DoubleSide} />
    </mesh>
  )
}

function WifiRings({ devices }: { devices: SceneDevice[] }) {
  const aps = useMemo(() => devices.filter((d) => d.type === 'access_point' && d.range), [devices])
  const invalidate = useThree((s) => s.invalidate)
  const N = 40
  const geo = useMemo(() => {
    const pos = new Float32Array(aps.length * N * 2 * 3)
    aps.forEach((a, ai) => {
      for (let k = 0; k < N; k++) {
        const t1 = (k / N) * Math.PI * 2
        const t2 = ((k + 1) / N) * Math.PI * 2
        const o = (ai * N + k) * 6
        pos.set([a.x + Math.cos(t1) * a.range!, 0.08, a.z + Math.sin(t1) * a.range!, a.x + Math.cos(t2) * a.range!, 0.08, a.z + Math.sin(t2) * a.range!], o)
      }
    })
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.BufferAttribute(pos, 3))
    g.setAttribute('color', new THREE.BufferAttribute(new Float32Array(pos.length), 3))
    return g
  }, [aps])
  useEffect(() => () => geo.dispose(), [geo])
  const index = useMemo(() => new Map(aps.map((a, i) => [a.id, i])), [aps])
  const paint = (ai: number, s: string) => {
    const col = geo.getAttribute('color') as THREE.BufferAttribute
    tmpColor.set(s === 'offline' ? '#FF5D62' : s === 'online' ? '#38bdf8' : '#64748b')
    for (let v = 0; v < N * 2; v++) col.setXYZ(ai * N * 2 + v, tmpColor.r, tmpColor.g, tmpColor.b)
    col.needsUpdate = true
  }
  useLayoutEffect(() => {
    aps.forEach((a, i) => paint(i, liveStatus(a.id, a.status)))
    invalidate()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [aps, geo])
  useEffect(
    () =>
      onStatus((id, s) => {
        const i = index.get(id)
        if (i === undefined) return
        paint(i, s)
        invalidate()
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [index, geo],
  )
  if (!aps.length) return null
  return (
    <lineSegments geometry={geo} raycast={noRaycast}>
      <lineBasicMaterial vertexColors transparent opacity={0.55} />
    </lineSegments>
  )
}

const linkColor: Record<string, string> = { manual: '#a3e635', lldp: '#38bdf8', fdb: '#94a3b8' }

/** Cables (device -> its switch) on this floor; the selected device's chain is highlighted. */
function Links({ scene, all, path }: { scene: Scene; all: boolean; path: number[] }) {
  const byId = useMemo(() => new Map(scene.devices.map((d) => [d.id, d])), [scene.devices])
  const geo = useMemo(() => {
    const pos: number[] = []
    const col: number[] = []
    if (all) {
      for (const l of scene.links) {
        const a = byId.get(l.a)
        const b = byId.get(l.b)
        if (!a || !b) continue
        tmpColor.set(linkColor[l.source] ?? '#94a3b8')
        pos.push(a.x, devY(a), a.z, b.x, devY(b), b.z)
        col.push(tmpColor.r, tmpColor.g, tmpColor.b, tmpColor.r, tmpColor.g, tmpColor.b)
      }
    }
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(pos, 3))
    g.setAttribute('color', new THREE.Float32BufferAttribute(col, 3))
    return g
  }, [scene.links, byId, all])
  const pathGeo = useMemo(() => {
    const pos: number[] = []
    for (let i = 1; i < path.length; i++) {
      const a = byId.get(path[i - 1])
      const b = byId.get(path[i])
      if (a && b) pos.push(a.x, devY(a) + 0.05, a.z, b.x, devY(b) + 0.05, b.z)
    }
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(pos, 3))
    return g
  }, [path, byId])
  useEffect(() => () => geo.dispose(), [geo])
  useEffect(() => () => pathGeo.dispose(), [pathGeo])
  return (
    <group>
      <lineSegments geometry={geo} raycast={noRaycast}>
        <lineBasicMaterial vertexColors transparent opacity={0.45} />
      </lineSegments>
      <lineSegments geometry={pathGeo} raycast={noRaycast} renderOrder={3}>
        <lineBasicMaterial color="#fde047" depthTest={false} />
      </lineSegments>
    </group>
  )
}

function Points({ points, onPick }: { points: ScenePoint[]; onPick: (p: ScenePoint) => void }) {
  const ref = useRef<THREE.InstancedMesh>(null)
  const invalidate = useThree((s) => s.invalidate)
  useLayoutEffect(() => {
    const m = ref.current
    if (!m) return
    const mat = new THREE.Matrix4()
    points.forEach((p, i) => {
      m.setMatrixAt(i, mat.makeTranslation(p.x, 0.04, p.z))
      m.setColorAt(i, tmpColor.set(occupancyColor[p.occupancy]))
    })
    m.instanceMatrix.needsUpdate = true
    if (m.instanceColor) m.instanceColor.needsUpdate = true
    m.computeBoundingSphere()
    invalidate()
  }, [points, invalidate])
  if (!points.length) return null
  return (
    <instancedMesh
      key={points.length}
      ref={ref}
      args={[pointGeom, pointMaterial, points.length]}
      onClick={(e) => {
        e.stopPropagation()
        if (e.instanceId != null) onPick(points[e.instanceId])
      }}
    />
  )
}

function Selected({ devices, id }: { devices: SceneDevice[]; id: number | null }) {
  const d = id != null ? devices.find((x) => x.id === id) : null
  const invalidate = useThree((s) => s.invalidate)
  useEffect(() => invalidate(), [d, invalidate])
  if (!d) return null
  return (
    <group>
      <mesh position={[d.x, 0.04, d.z]} rotation-x={-Math.PI / 2} raycast={noRaycast}>
        <ringGeometry args={[0.7, 1.0, 32]} />
        <meshBasicMaterial color="#60a5fa" />
      </mesh>
      <mesh position={[d.x, devY(d) / 2, d.z]} raycast={noRaycast}>
        <cylinderGeometry args={[0.03, 0.03, devY(d), 6]} />
        <meshBasicMaterial color="#60a5fa" />
      </mesh>
    </group>
  )
}

function Model({ url }: { url: string }) {
  // Draco disabled: the decoder would be fetched from a CDN (offline requirement).
  const gltf = useGLTF(url, false, true)
  const invalidate = useThree((s) => s.invalidate)
  useEffect(() => invalidate(), [gltf, invalidate])
  return <primitive object={gltf.scene} />
}

type Controls = { target: THREE.Vector3; update: () => void } | null

function FocusRoom({ room }: { room: Room | null }) {
  const controls = useThree((s) => s.controls) as unknown as Controls
  const camera = useThree((s) => s.camera)
  const invalidate = useThree((s) => s.invalidate)
  useEffect(() => {
    if (!room || !controls) return
    const cx = room.x + room.w / 2
    const cz = room.z + room.d / 2
    const dist = Math.max(room.w, room.d) * 1.1 + 4
    controls.target.set(cx, 0, cz)
    camera.position.set(cx, dist, cz + dist)
    controls.update()
    invalidate()
  }, [room, controls, camera, invalidate])
  return null
}

function FocusPoint({ focus }: { focus: SceneProps['focus'] }) {
  const controls = useThree((s) => s.controls) as unknown as Controls
  const camera = useThree((s) => s.camera)
  const invalidate = useThree((s) => s.invalidate)
  useEffect(() => {
    if (!focus || !controls) return
    controls.target.set(focus.x, 0, focus.z)
    camera.position.set(focus.x, focus.dist, focus.z + focus.dist)
    controls.update()
    invalidate()
  }, [focus, controls, camera, invalidate])
  return null
}

/**
 * Snapshot of the current view: renders one frame synchronously (PostFX included, via
 * advance) and reads the canvas in the same task, before the browser clears the buffer —
 * so preserveDrawingBuffer (a permanent cost) is not needed.
 */
function Capture({ onCapture }: { onCapture?: (capture: () => string) => void }) {
  const gl = useThree((s) => s.gl)
  const advance = useThree((s) => s.advance)
  useEffect(() => {
    onCapture?.(() => {
      advance(performance.now())
      return gl.domElement.toDataURL('image/png')
    })
  }, [gl, advance, onCapture])
  return null
}
