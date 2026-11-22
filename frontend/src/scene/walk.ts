import type { Room, Shape } from '@/lib/types'

/** Walk-mode helpers (pure, unit-tested): what blocks a person, where to start, where am I. */

export interface Seg {
  ax: number
  az: number
  bx: number
  bz: number
  half: number // half wall thickness
}
export interface Box {
  x0: number
  z0: number
  x1: number
  z1: number
}
export interface Colliders {
  segs: Seg[]
  boxes: Box[]
  w: number
  d: number
}

const solidKinds = new Set(['column', 'machine', 'conveyor', 'rack', 'stairs'])

/** Axis-aligned bounds of a (possibly rotated) rectangle shape. */
function aabb(s: Shape): Box {
  const cx = s.x + s.w / 2
  const cz = s.z + s.d / 2
  const a = (s.rotation * Math.PI) / 180
  const hw = (Math.abs(Math.cos(a)) * s.w + Math.abs(Math.sin(a)) * s.d) / 2
  const hd = (Math.abs(Math.sin(a)) * s.w + Math.abs(Math.cos(a)) * s.d) / 2
  return { x0: cx - hw, z0: cz - hd, x1: cx + hw, z1: cz + hd }
}

export function buildColliders(shapes: Shape[], w: number, d: number): Colliders {
  const segs: Seg[] = []
  const boxes: Box[] = []
  for (const s of shapes) {
    if (s.kind === 'wall' && s.points) {
      for (let i = 1; i < s.points.length; i++) {
        const [ax, az] = s.points[i - 1]
        const [bx, bz] = s.points[i]
        segs.push({ ax, az, bx, bz, half: s.thickness / 2 })
      }
    } else if (solidKinds.has(s.kind) && !(s.kind === 'stairs' && s.h <= 0)) {
      boxes.push(aabb(s))
    }
  }
  return { segs, boxes, w, d }
}

function distSeg(px: number, pz: number, s: Seg) {
  const dx = s.bx - s.ax
  const dz = s.bz - s.az
  const l2 = dx * dx + dz * dz
  const t = l2 ? Math.max(0, Math.min(1, ((px - s.ax) * dx + (pz - s.az) * dz) / l2)) : 0
  return Math.hypot(px - (s.ax + t * dx), pz - (s.az + t * dz))
}

/** Is a person of radius r standing at (x, z) inside a wall, a machine or outside the building? */
export function blocked(c: Colliders, x: number, z: number, r = 0.3): boolean {
  if (x < r || z < r || x > c.w - r || z > c.d - r) return true
  for (const s of c.segs) if (distSeg(x, z, s) < s.half + r) return true
  for (const b of c.boxes) if (x > b.x0 - r && x < b.x1 + r && z > b.z0 - r && z < b.z1 + r) return true
  return false
}

/** Moves by (dx, dz) and slides along obstacles instead of stopping dead. */
export function step(c: Colliders, x: number, z: number, dx: number, dz: number, r = 0.3): [number, number] {
  if (!blocked(c, x + dx, z + dz, r)) return [x + dx, z + dz]
  if (!blocked(c, x + dx, z, r)) return [x + dx, z]
  if (!blocked(c, x, z + dz, r)) return [x, z + dz]
  return [x, z]
}

export interface Pose {
  x: number
  z: number
  /** yaw in radians; 0 looks along -Z (north) */
  yaw: number
}

/**
 * Where the walk starts: the selected room's centre, else just inside the main entrance
 * looking in, else the floor centre. A start inside an obstacle is nudged to the nearest free spot.
 */
export function startPose(shapes: Shape[], c: Colliders, room: Room | null): Pose {
  let p: Pose
  const entrance = shapes.find((s) => s.kind === 'entrance') ?? shapes.find((s) => s.kind === 'dock_in' || s.kind === 'dock_out')
  if (room) {
    p = { x: room.x + room.w / 2, z: room.z + room.d / 2, yaw: 0 }
  } else if (entrance) {
    const cx = entrance.x + entrance.w / 2
    const cz = entrance.z + entrance.d / 2
    // into the building = towards the floor centre along the thin axis of the opening
    if (entrance.w >= entrance.d) {
      const dir = cz < c.d / 2 ? 1 : -1
      p = { x: cx, z: cz + dir * 3, yaw: dir > 0 ? Math.PI : 0 }
    } else {
      const dir = cx < c.w / 2 ? 1 : -1
      p = { x: cx + dir * 3, z: cz, yaw: dir > 0 ? -Math.PI / 2 : Math.PI / 2 }
    }
  } else {
    p = { x: c.w / 2, z: c.d / 2, yaw: 0 }
  }
  if (!blocked(c, p.x, p.z)) return p
  for (let r = 1; r < 30; r += 1) {
    for (let k = 0; k < 16; k++) {
      const a = (k / 16) * Math.PI * 2
      const x = p.x + Math.cos(a) * r
      const z = p.z + Math.sin(a) * r
      if (!blocked(c, x, z)) return { ...p, x, z }
    }
  }
  return p
}

/** The smallest room containing (x, z) — corridors overlap less specific zones. */
export function roomAt(rooms: Room[], x: number, z: number): Room | null {
  let best: Room | null = null
  for (const r of rooms) {
    if (x >= r.x && x <= r.x + r.w && z >= r.z && z <= r.z + r.d && (!best || r.w * r.d < best.w * best.d)) best = r
  }
  return best
}
