import * as THREE from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import type { Room, Shape } from '@/lib/types'
import { wallSegments } from './geometry'
import { floorPattern } from './materials'

/*
 * Procedural, offline 3D models for the factory twin. Everything is built from the
 * floor-plan data (rooms + shapes) — nothing is placed that the plan does not contain.
 * Each builder returns ONE merged BufferGeometry with per-vertex colours, so a whole
 * category (all conveyors, all racks, all cameras' bodies ...) costs a single draw call.
 */

const tmpM = new THREE.Matrix4()
const tmpQ = new THREE.Quaternion()
const tmpE = new THREE.Euler()
const tmpS = new THREE.Vector3()
const tmpP = new THREE.Vector3()
const tmpC = new THREE.Color()

/** Collects coloured primitives in a local frame and merges them. */
export class Builder {
  private parts: THREE.BufferGeometry[] = []
  frame = new THREE.Matrix4()

  /** Local frame for the following primitives: origin (x, z) on the floor, rotation about Y in radians. */
  setFrame(x: number, z: number, rotY = 0, y = 0) {
    this.frame.compose(tmpP.set(x, y, z), tmpQ.setFromEuler(tmpE.set(0, rotY, 0)), tmpS.set(1, 1, 1))
    return this
  }

  private push(g: THREE.BufferGeometry, color: string, local: THREE.Matrix4) {
    g.deleteAttribute('uv')
    g.applyMatrix4(tmpM.multiplyMatrices(this.frame, local))
    tmpC.set(color)
    const n = g.getAttribute('position').count
    const col = new Float32Array(n * 3)
    for (let i = 0; i < n; i++) col.set([tmpC.r, tmpC.g, tmpC.b], i * 3)
    g.setAttribute('color', new THREE.BufferAttribute(col, 3))
    this.parts.push(g.index ? g.toNonIndexed() : g)
    if (g.index) g.dispose()
  }

  /** Box centred at (x, y, z) in the local frame; rx/rz rotate it (radians). */
  box(w: number, h: number, d: number, x: number, y: number, z: number, color: string, rx = 0, ry = 0, rz = 0) {
    if (w <= 0 || h <= 0 || d <= 0) return this
    const local = new THREE.Matrix4().compose(tmpP.set(x, y, z), tmpQ.setFromEuler(tmpE.set(rx, ry, rz)), tmpS.set(1, 1, 1))
    this.push(new THREE.BoxGeometry(w, h, d), color, local)
    return this
  }

  /** Cylinder along local Y centred at (x, y, z); rx/rz tilt it (e.g. rx = π/2 lays it along Z). */
  cyl(rTop: number, rBot: number, h: number, x: number, y: number, z: number, color: string, seg = 12, rx = 0, rz = 0) {
    const local = new THREE.Matrix4().compose(tmpP.set(x, y, z), tmpQ.setFromEuler(tmpE.set(rx, 0, rz)), tmpS.set(1, 1, 1))
    this.push(new THREE.CylinderGeometry(rTop, rBot, h, seg), color, local)
    return this
  }

  sphere(r: number, x: number, y: number, z: number, color: string, half = false) {
    const local = new THREE.Matrix4().makeTranslation(x, y, z)
    this.push(new THREE.SphereGeometry(r, 14, 8, 0, Math.PI * 2, 0, half ? Math.PI / 2 : Math.PI), color, local)
    return this
  }

  get count() {
    return this.parts.length
  }

  build(): THREE.BufferGeometry | null {
    if (!this.parts.length) return null
    const g = mergeGeometries(this.parts)
    this.parts.forEach((p) => p.dispose())
    this.parts = []
    g.computeBoundingSphere()
    g.computeBoundingBox()
    return g
  }
}

// ---------------------------------------------------------------- palette

export const C = {
  wall: '#c9c4b8',
  wallOuter: '#b9b4a8',
  concrete: '#8d9196',
  steel: '#c3cad1',
  steelDark: '#7d868f',
  frame: '#4b5563',
  black: '#16191d',
  belt: '#25292e',
  yellow: '#f2c230',
  orange: '#e8742a',
  rackBlue: '#2453a8',
  wood: '#a7763f',
  carton: '#c49a63',
  wrap: '#d9dde2',
  white: '#eef1f4',
  glass: '#9fc7d9',
  green: '#1f9d55',
  screen: '#2a7fd4',
}

/** Floor finish per zone kind: epoxy in production, concrete in warehouses, tiles in offices. */
export const floorColor: Record<string, string> = {
  production: '#7f8f88',
  packaging: '#8a8f80',
  warehouse: '#7a7e84',
  cold_storage: '#a9bcc8',
  loading: '#6c7076',
  lab: '#c4cbd1',
  canteen: '#a8a194',
  office: '#8b7d6c',
  server: '#5b6470',
  technical: '#6f747a',
  corridor: '#646b74',
  other: '#7d8389',
}

// ---------------------------------------------------------------- plan elements

/** Local frame of a rectangular shape: centre, long axis along local X. */
function frameOf(b: Builder, s: Shape, alongLong = true) {
  const rot = (-s.rotation * Math.PI) / 180
  const swap = alongLong && s.d > s.w
  b.setFrame(s.x + s.w / 2, s.z + s.d / 2, rot + (swap ? Math.PI / 2 : 0))
  return swap ? { L: s.d, D: s.w } : { L: s.w, D: s.d }
}

/** Zone floors; `aPattern` tells the floor shader which finish to draw (see materials.ts). */
export function buildFloors(rooms: Room[]): THREE.BufferGeometry | null {
  const b = new Builder()
  const pattern: number[] = []
  // smaller zones last and slightly higher, so a corridor drawn over a hall wins the z-fight
  const ordered = [...rooms].sort((a, c) => c.w * c.d - a.w * a.d)
  ordered.forEach((r, i) => {
    b.box(r.w, 0.04, r.d, r.x + r.w / 2, 0.02 + i * 0.0004, r.z + r.d / 2, floorColor[r.kind] ?? floorColor.other)
    for (let v = 0; v < 36; v++) pattern.push(floorPattern[r.kind] ?? 1) // a box = 36 non-indexed vertices
  })
  const g = b.build()
  g?.setAttribute('aPattern', new THREE.Float32BufferAttribute(pattern, 1))
  return g
}

/** Asphalt yard around the building, so the hall stands on a site instead of in a void. */
export function buildGround(floorW: number, floorD: number): THREE.BufferGeometry {
  const m = 60
  const b = new Builder()
  b.box(floorW + 2 * m, 0.1, floorD + 2 * m, floorW / 2, -0.06, floorD / 2, '#34383d')
  // painted kerb line around the building
  b.box(floorW + 4, 0.012, 0.25, floorW / 2, 0.0, -2, '#c9cdd2')
  b.box(floorW + 4, 0.012, 0.25, floorW / 2, 0.0, floorD + 2, '#c9cdd2')
  b.box(0.25, 0.012, floorD + 4, -2, 0.0, floorD / 2, '#c9cdd2')
  b.box(0.25, 0.012, floorD + 4, floorW + 2, 0.0, floorD / 2, '#c9cdd2')
  return b.build()!
}

/** Walls as solid boxes; h = 0 means full storey height. */
export function buildWalls(shapes: Shape[], floorH: number, low: boolean): THREE.BufferGeometry | null {
  const b = new Builder()
  for (const s of shapes) {
    if (s.kind !== 'wall' || !s.points) continue
    const h = low ? 1.4 : s.h > 0 ? s.h : floorH
    for (const seg of wallSegments(s.points)) {
      b.setFrame(seg.cx, seg.cz, -seg.angle)
      b.box(seg.len + s.thickness, h, s.thickness, 0, h / 2, 0, C.wall)
      // painted lower band (washable industrial finish) and dark skirting
      b.box(seg.len + s.thickness + 0.01, Math.min(1.2, h), s.thickness + 0.02, 0, Math.min(1.2, h) / 2, 0, '#8b939b')
      b.box(seg.len + s.thickness + 0.02, Math.min(0.15, h), s.thickness + 0.04, 0, 0.075, 0, '#4d5056')
      // horizontal panel joints on tall walls
      if (h > 4) for (let y = 2.4; y < h - 0.3; y += 1.2) b.box(seg.len + s.thickness + 0.005, 0.03, s.thickness + 0.012, 0, y, 0, '#b3aea2')
    }
  }
  return b.build()
}

export function buildColumns(shapes: Shape[], floorH: number, low: boolean): THREE.BufferGeometry | null {
  const b = new Builder()
  for (const s of shapes) {
    if (s.kind !== 'column') continue
    const h = low ? Math.min(1.4, floorH) : s.h > 0 ? s.h : floorH
    b.setFrame(s.x + s.w / 2, s.z + s.d / 2)
    b.box(s.w, h, s.d, 0, h / 2, 0, C.concrete)
    // yellow/black impact guard at forklift height
    b.box(s.w + 0.1, 0.4, s.d + 0.1, 0, 0.2, 0, C.yellow)
    b.box(s.w + 0.11, 0.12, s.d + 0.11, 0, 0.5, 0, C.black)
    b.box(s.w + 0.1, 0.3, s.d + 0.1, 0, 0.75, 0, C.yellow)
  }
  return b.build()
}

/** Belt conveyors: frame, belt, legs every 2 m, end drums; yellow walkway lines on both sides. */
export function buildConveyors(shapes: Shape[]): THREE.BufferGeometry | null {
  const b = new Builder()
  for (const s of shapes) {
    if (s.kind !== 'conveyor') continue
    const { L, D } = frameOf(b, s)
    const h = s.h > 0 ? s.h : 1
    b.box(L, 0.05, D * 0.82, 0, h - 0.02, 0, C.belt)
    for (const side of [-1, 1]) {
      b.box(L, 0.14, 0.06, 0, h, side * (D / 2 - 0.03), C.steel)
      for (let x = -L / 2 + 0.3; x <= L / 2 - 0.3; x += 2) b.box(0.07, h - 0.06, 0.07, x, (h - 0.06) / 2, side * (D / 2 - 0.12), C.steelDark)
    }
    for (let x = -L / 2 + 0.3; x <= L / 2 - 0.3; x += 2) b.box(0.05, 0.05, D - 0.25, x, 0.3, 0, C.steelDark)
    for (const end of [-1, 1]) b.cyl(0.11, 0.11, D * 0.86, end * (L / 2 - 0.08), h - 0.08, 0, C.steel, 12, Math.PI / 2)
    // walkway marking: machines stand on the -z side, operators walk on +z
    b.box(L + 4, 0.012, 0.12, 0, 0.045, -D / 2 - 4.2, C.yellow)
    b.box(L + 4, 0.012, 0.12, 0, 0.045, D / 2 + 1.3, C.yellow)
  }
  return b.build()
}

type MachineKind = 'mixer' | 'oven' | 'tunnel' | 'packer' | 'scale' | 'labeler' | 'depositor' | 'generic'

export function machineKind(label: string | null): MachineKind {
  const l = (label ?? '').toLowerCase()
  if (l.includes('mikser') || l.includes('mixer')) return 'mixer'
  if (l.includes('pech') || l.includes('oven') || l.includes('pishir')) return 'oven'
  if (l.includes('tunnel') || l.includes('sovut')) return 'tunnel'
  if (l.includes('qadoq') || l.includes('qutila') || l.includes('pack')) return 'packer'
  if (l.includes('tarozi') || l.includes('scale')) return 'scale'
  if (l.includes('etiket') || l.includes('label')) return 'labeler'
  if (l.includes('quyish') || l.includes('temper') || l.includes('shakl')) return 'depositor'
  return 'generic'
}

/** Production machines; the model follows the machine's name on the plan. */
export function buildMachines(shapes: Shape[]): THREE.BufferGeometry | null {
  const b = new Builder()
  for (const s of shapes) {
    if (s.kind !== 'machine') continue
    const { L, D } = frameOf(b, s)
    const H = s.h > 0 ? s.h : 2
    switch (machineKind(s.label)) {
      case 'mixer': {
        const r = Math.min(L, D) * 0.36
        b.box(L * 0.9, 0.5, D * 0.9, 0, 0.25, 0, C.steelDark)
        b.cyl(r, r, H * 0.5, 0, 0.5 + H * 0.25, 0, C.steel, 20)
        b.cyl(r * 0.35, r, H * 0.18, 0, 0.5 + H * 0.59, 0, C.steel, 20)
        b.box(r * 0.9, 0.45, r * 0.7, 0, 0.5 + H * 0.68 + 0.22, 0, '#2f5d9b')
        b.box(0.5, 1.2, 0.25, L / 2 - 0.25, 0.9, D / 2 - 0.1, C.white)
        b.box(0.3, 0.2, 0.02, L / 2 - 0.25, 1.2, D / 2 + 0.03, C.screen)
        break
      }
      case 'oven': {
        b.box(L, 0.35, D, 0, 0.175, 0, C.frame)
        b.box(L, H * 0.62, D, 0, 0.35 + H * 0.31, 0, '#a7aeb5')
        b.box(L * 0.92, 0.22, 0.03, 0, 0.35 + H * 0.36, D / 2 + 0.01, '#20242a')
        for (let x = -L / 2 + 0.6; x < L / 2; x += 1.2) b.box(0.05, H * 0.62, 0.04, x, 0.35 + H * 0.31, D / 2 + 0.02, C.steelDark)
        for (const x of [-L / 4, L / 4]) b.cyl(0.16, 0.16, H * 0.55, x, 0.35 + H * 0.62 + H * 0.27, 0, C.steelDark, 10)
        b.box(0.9, H, 0.7, L / 2 + 0.45, H / 2, 0, C.white)
        b.box(0.4, 0.3, 0.02, L / 2 + 0.45, H * 0.65, 0.36, C.screen)
        b.box(0.12, 0.12, 0.02, L / 2 + 0.45, H * 0.45, 0.36, '#d23b3b')
        break
      }
      case 'tunnel': {
        for (let x = -L / 2 + 0.4; x <= L / 2 - 0.4; x += 1.5) for (const z of [-1, 1]) b.box(0.08, 0.7, 0.08, x, 0.35, z * (D / 2 - 0.15), C.steelDark)
        b.box(L, H - 0.7, D * 0.9, 0, 0.7 + (H - 0.7) / 2, 0, '#d9e3ea')
        for (let x = -L / 2 + 0.5; x < L / 2; x += 1) b.box(0.07, 0.07, D * 0.92, x, H + 0.02, 0, '#8aa4b8')
        b.box(L, 0.08, 0.02, 0, 0.7 + (H - 0.7) * 0.7, D * 0.45 + 0.01, '#3b7bd4')
        b.box(0.8, 1.6, 0.5, -L / 2 - 0.5, 0.8, 0, '#cfd6dc')
        break
      }
      case 'packer': {
        b.box(L, H * 0.45, D, 0, H * 0.225, 0, '#e4e7ea')
        b.box(L + 0.04, 0.12, D + 0.04, 0, 0.06, 0, C.yellow)
        for (const x of [-L / 2, L / 2]) for (const z of [-D / 2, D / 2]) b.box(0.06, H * 0.55, 0.06, x, H * 0.45 + H * 0.275, z, '#9aa3ab')
        b.box(L, 0.06, D, 0, H, 0, '#9aa3ab')
        b.box(L * 0.8, 0.05, D * 0.6, 0, H * 0.46, 0, C.belt)
        b.box(0.45, 0.35, 0.05, L / 2 - 0.4, H * 0.6, D / 2 + 0.05, C.black)
        b.box(0.38, 0.27, 0.02, L / 2 - 0.4, H * 0.6, D / 2 + 0.08, C.screen)
        break
      }
      case 'scale': {
        b.box(L, H * 0.35, D, 0, H * 0.175, 0, C.steel)
        b.cyl(Math.min(L, D) * 0.45, Math.min(L, D) * 0.12, H * 0.35, 0, H * 0.35 + H * 0.3, 0, C.steel, 16)
        b.cyl(Math.min(L, D) * 0.45, Math.min(L, D) * 0.45, H * 0.15, 0, H * 0.35 + H * 0.55, 0, C.steel, 16)
        b.box(0.35, 0.25, 0.04, L / 2 - 0.2, H * 0.5, D / 2, C.screen)
        break
      }
      case 'labeler': {
        b.box(L, H * 0.45, D, 0, H * 0.225, 0, '#dfe3e7')
        b.cyl(0.25, 0.25, 0.12, -L / 4, H * 0.55, 0, C.white, 18)
        b.box(0.12, H * 0.4, 0.12, L / 4, H * 0.65, 0, C.steelDark)
        b.box(0.3, 0.22, 0.03, L / 2 - 0.2, H * 0.5, D / 2 + 0.02, C.screen)
        break
      }
      case 'depositor': {
        b.box(L, H * 0.5, D, 0, H * 0.25, 0, C.steel)
        b.cyl(D * 0.4, D * 0.12, H * 0.4, -L / 4, H * 0.5 + H * 0.2, 0, C.steel, 16)
        for (let x = -L / 2 + 0.4; x < L / 2; x += 0.6) b.cyl(0.08, 0.08, D * 0.85, x, H * 0.52, 0, C.steelDark, 8, Math.PI / 2)
        b.box(0.5, 0.35, 0.04, L / 2 - 0.3, H * 0.75, D / 2, C.screen)
        break
      }
      default: {
        b.box(L, H * 0.75, D, 0, H * 0.375, 0, '#b4bcc4')
        b.box(L * 0.7, H * 0.25, D * 0.7, 0, H * 0.875, 0, C.steelDark)
        b.box(L + 0.04, 0.12, D + 0.04, 0, 0.06, 0, C.yellow)
        b.box(0.4, 0.3, 0.03, L / 2 - 0.3, H * 0.55, D / 2 + 0.02, C.screen)
      }
    }
  }
  return b.build()
}

/** Pallet racking: blue uprights, orange beams, pallets with cartons / wrapped loads. */
export function buildRacks(shapes: Shape[], low: boolean): THREE.BufferGeometry | null {
  const b = new Builder()
  for (const s of shapes) {
    if (s.kind !== 'rack') continue
    const { L, D } = frameOf(b, s)
    const H = low ? Math.min(1.4, s.h || 4) : s.h > 0 ? s.h : 4
    const bays = Math.max(1, Math.round(L / 2.7))
    const bay = L / bays
    const levels = Math.max(1, Math.floor(H / 1.5))
    for (let i = 0; i <= bays; i++) {
      const x = -L / 2 + i * bay
      for (const z of [-D / 2 + 0.04, D / 2 - 0.04]) b.box(0.08, H, 0.08, x, H / 2, z, C.rackBlue)
    }
    for (let lv = 0; lv < levels; lv++) {
      const y = lv * 1.5
      for (let i = 0; i < bays; i++) {
        const cx = -L / 2 + (i + 0.5) * bay
        if (lv > 0) for (const z of [-D / 2 + 0.04, D / 2 - 0.04]) b.box(bay - 0.08, 0.1, 0.06, cx, y, z, C.orange)
        // deterministic fill pattern (~80 % of positions), so the view is stable between reloads
        for (const k of [-1, 1]) {
          const hash = (Math.abs(Math.round(s.x * 7 + s.z * 13)) + i * 31 + lv * 17 + (k + 1) * 5) % 10
          if (hash < 2 || y + 1.4 > H) continue
          const px = cx + k * bay * 0.24
          b.box(bay * 0.42, 0.14, D * 0.9, px, y + 0.12, 0, C.wood)
          b.box(bay * 0.4, 1.05, D * 0.86, px, y + 0.19 + 0.525, 0, hash % 3 === 0 ? C.wrap : C.carton)
        }
      }
    }
  }
  return b.build()
}

/** Side of the outer wall a gate sits on → unit vector pointing INTO the building. */
export function inwardNormal(s: Shape, floorW: number, floorD: number): [number, number] {
  const cx = s.x + s.w / 2
  const cz = s.z + s.d / 2
  if (s.w <= s.d) return [cx < floorW / 2 ? 1 : -1, 0]
  return [0, cz < floorD / 2 ? 1 : -1]
}

/**
 * Doors, dock gates, entrances, emergency exits and stairs. Openings get a frame, the
 * wall above the opening and a kind-specific leaf; glass goes to a separate (transparent) geometry.
 */
export function buildAccess(shapes: Shape[], floorH: number, floorW: number, floorD: number, low: boolean) {
  const b = new Builder()
  const glass = new Builder()
  for (const s of shapes) {
    if (!['door', 'dock_in', 'dock_out', 'entrance', 'exit', 'stairs'].includes(s.kind)) continue
    if (s.kind === 'stairs') {
      stairs(b, s, low)
      continue
    }
    // local frame: X along the opening, Z across the wall, +Z = into the building
    const wide = s.w >= s.d
    const W = wide ? s.w : s.d
    const T = Math.max(0.3, wide ? s.d : s.w)
    const [nx, nz] = inwardNormal(s, floorW, floorD)
    // rotation θ about Y maps local +Z to world (sin θ, cos θ): choose θ so local +Z points inside
    const rot = wide ? (nz >= 0 ? 0 : Math.PI) : nx >= 0 ? Math.PI / 2 : -Math.PI / 2
    b.setFrame(s.x + s.w / 2, s.z + s.d / 2, rot)
    glass.frame.copy(b.frame)
    const H = Math.min(s.h > 0 ? s.h : 2.2, floorH)
    const top = low ? 1.4 : floorH
    if (!low && top > H + 0.3) b.box(W + 0.2, top - H - 0.3, T, 0, H + 0.3 + (top - H - 0.3) / 2, 0, C.wall)
    const jamb = s.kind === 'dock_in' || s.kind === 'dock_out' ? '#e3b22b' : C.frame
    for (const side of [-1, 1]) b.box(0.15, Math.min(H, top), T + 0.06, side * (W / 2 + 0.075), Math.min(H, top) / 2, 0, jamb)
    if (!low) b.box(W + 0.3, 0.3, T + 0.06, 0, H + 0.15, 0, jamb)
    switch (s.kind) {
      case 'door':
        b.box(W, 0.012, 0.15, 0, 0.045, T / 2 + 0.3, C.yellow)
        b.box(W, 0.012, 0.15, 0, 0.045, -T / 2 - 0.3, C.yellow)
        break
      case 'dock_in':
      case 'dock_out': {
        // roller shutter, rolled up to ~60 %: shutter box under the lintel + lower slats
        if (!low) {
          b.cyl(0.25, 0.25, W, 0, H - 0.25, 0.25, '#9aa3ab', 12, 0, Math.PI / 2)
          for (let y = H - 0.5; y > H * 0.45; y -= 0.14) b.box(W, 0.12, 0.04, 0, y, 0.12, '#b5bdc5')
          // coloured sign above the gate (cyan = receiving, indigo = shipping)
          b.box(W * 0.7, 0.45, 0.05, 0, H + 0.6, 0.2, s.kind === 'dock_in' ? '#1fa9c9' : '#5865d6')
        }
        // inside: hatched loading apron; outside: dock leveler, bumpers, concrete apron
        b.box(W + 1, 0.012, 3.5, 0, 0.045, T / 2 + 1.8, C.yellow)
        for (let x = -W / 2 - 0.3; x < W / 2 + 0.5; x += 0.6) b.box(0.22, 0.014, 3.5, x, 0.047, T / 2 + 1.8, C.black, 0, 0.6, 0)
        b.box(W - 0.2, 0.08, 1.2, 0, 0.04, -T / 2 - 0.6, '#5d6369')
        for (const side of [-1, 1]) b.box(0.25, 0.45, 0.2, side * (W / 2 - 0.2), 0.9, -T / 2 - 0.1, C.black)
        b.box(W + 3, 0.06, 7, 0, -0.03, -T / 2 - 3.5, '#4a4f55')
        break
      }
      case 'entrance': {
        for (const side of [-1, 1]) glass.box(W / 2 - 0.05, H - 0.1, 0.03, side * (W / 4), (H - 0.1) / 2, 0, C.glass)
        b.box(0.04, H - 0.1, 0.06, 0, (H - 0.1) / 2, 0, C.frame)
        if (!low) b.box(W + 2.4, 0.18, 2.2, 0, H + 0.5, -T / 2 - 1.1, '#6b7280')
        b.box(W + 0.6, 0.015, 1.6, 0, 0.045, T / 2 + 0.9, '#2b2f35')
        b.box(W + 1.5, 0.05, 3, 0, -0.025, -T / 2 - 1.5, '#7c8086')
        break
      }
      case 'exit': {
        b.box(W - 0.04, H - 0.05, 0.06, 0, (H - 0.05) / 2, 0, '#8a939b')
        b.box(W * 0.8, 0.06, 0.06, 0, 1.0, 0.07, C.steelDark)
        if (!low) b.box(0.6, 0.22, 0.06, 0, H + 0.55, 0.08, C.green)
        b.box(W + 0.4, 0.012, 1.2, 0, 0.045, T / 2 + 0.7, C.green)
        break
      }
    }
  }
  return { solid: b.build(), glass: glass.build() }
}

function stairs(b: Builder, s: Shape, low: boolean) {
  const { L, D } = frameOf(b, s)
  if (s.h <= 0 || low) {
    // upper end of a stair well: guard rail around the opening
    for (const z of [-D / 2, D / 2]) b.box(L, 0.05, 0.05, 0, 1.1, z, C.yellow)
    b.box(0.05, 0.05, D, -L / 2, 1.1, 0, C.yellow)
    for (let x = -L / 2; x <= L / 2; x += 1.5) for (const z of [-D / 2, D / 2]) b.box(0.05, 1.1, 0.05, x, 0.55, z, C.yellow)
    b.box(L, 0.02, D, 0, 0.01, 0, '#2a2e33')
    return
  }
  const n = Math.max(3, Math.ceil(s.h / 0.18))
  const run = L / n
  const rise = s.h / n
  for (let i = 0; i < n; i++) b.box(run, rise * (i + 1), D, -L / 2 + run * (i + 0.5), (rise * (i + 1)) / 2, 0, i % 2 ? '#9ca3af' : '#a6adb5')
  const ang = Math.atan2(s.h, L)
  const len = Math.hypot(L, s.h)
  for (const z of [-D / 2 + 0.05, D / 2 - 0.05]) {
    b.box(len, 0.05, 0.05, 0, s.h / 2 + 1.0, z, C.yellow, 0, 0, ang)
    for (let i = 0; i <= n; i += 4) b.box(0.04, 1.0, 0.04, -L / 2 + run * i, rise * i + 0.5, z, C.yellow)
  }
}

/** Ceiling and hanging LED high-bay fixtures — only drawn in walk mode. */
export function buildCeiling(floorW: number, floorD: number, floorH: number) {
  const b = new Builder()
  b.box(floorW, 0.1, floorD, floorW / 2, floorH + 0.05, floorD / 2, '#22272e')
  // roof trusses every 12 m
  for (let x = 6; x < floorW; x += 12) b.box(0.25, 0.6, floorD, x, floorH - 0.3, floorD / 2, '#3a4048')
  const lights: [number, number][] = []
  for (let x = 4; x < floorW; x += 8) for (let z = 4; z < floorD; z += 8) lights.push([x, z])
  return { geo: b.build(), lights }
}

// ---------------------------------------------------------------- devices

export type DevShape = 'netcab' | 'rack' | 'cam' | 'dome' | 'ap' | 'pc' | 'printer' | 'box'

export interface DeviceModel {
  /** neutral body with per-vertex colours, origin = mount point */
  body: THREE.BufferGeometry
  /** small parts lit in the live status colour (LEDs, light strips) */
  led: THREE.BufferGeometry
  /** height of the model top above its origin (status pin goes above it) */
  top: number
  /** whether the origin is on the floor (true) or at the mount height (false) */
  floor: boolean
}

function only(b: Builder) {
  return b.build() ?? new THREE.BoxGeometry(0.01, 0.01, 0.01)
}

/** Real-world-sized device models. Cameras look along local -Z (heading 0 = north). */
export function deviceModels(): Record<DevShape, DeviceModel> {
  const m = {} as Record<DevShape, DeviceModel>
  {
    // bullet camera on a wall bracket
    const b = new Builder()
    b.box(0.12, 0.18, 0.02, 0, 0, 0.21, C.white)
    b.box(0.04, 0.04, 0.16, 0, 0.02, 0.12, C.white)
    b.cyl(0.055, 0.055, 0.28, 0, 0.05, -0.02, C.white, 14, Math.PI / 2)
    b.box(0.15, 0.012, 0.32, 0, 0.115, -0.04, '#dfe3e6')
    b.cyl(0.042, 0.042, 0.012, 0, 0.05, -0.165, '#0c0f13', 14, Math.PI / 2)
    const l = new Builder()
    l.cyl(0.058, 0.058, 0.02, 0, 0.05, -0.13, '#fff', 14, Math.PI / 2)
    m.cam = { body: only(b), led: only(l), top: 0.15, floor: false }
  }
  {
    // dome camera on the ceiling / wall top
    const b = new Builder()
    b.cyl(0.08, 0.08, 0.03, 0, 0, 0, C.white, 18)
    b.sphere(0.065, 0, -0.015, 0, '#1b2026')
    const l = new Builder()
    l.cyl(0.083, 0.083, 0.012, 0, -0.01, 0, '#fff', 18)
    m.dome = { body: only(b), led: only(l), top: 0.05, floor: false }
  }
  {
    // ceiling access point
    const b = new Builder()
    b.cyl(0.11, 0.11, 0.035, 0, 0, 0, C.white, 24)
    b.box(0.02, 0.3, 0.02, 0, 0.17, 0, '#9aa3ab')
    const l = new Builder()
    l.cyl(0.03, 0.03, 0.005, 0, -0.02, 0, '#fff', 16)
    m.ap = { body: only(b), led: only(l), top: 0.35, floor: false }
  }
  {
    // workstation: desk, monitor, tower, keyboard
    const b = new Builder()
    b.box(1.4, 0.035, 0.7, 0, 0.74, 0, '#9a8466')
    for (const x of [-0.65, 0.65]) for (const z of [-0.3, 0.3]) b.box(0.04, 0.72, 0.04, x, 0.36, z, '#3b3f45')
    b.box(0.06, 0.2, 0.06, 0, 0.86, -0.2, '#2a2e33')
    b.box(0.22, 0.015, 0.16, 0, 0.765, -0.2, '#2a2e33')
    b.box(0.58, 0.36, 0.03, 0, 1.12, -0.22, '#15181c')
    b.box(0.54, 0.31, 0.005, 0, 1.125, -0.203, '#20364d')
    b.box(0.44, 0.02, 0.14, 0, 0.77, 0.08, '#2f343a')
    b.box(0.2, 0.44, 0.44, 0.5, 0.22, -0.05, '#1f2328')
    const l = new Builder()
    l.box(0.025, 0.025, 0.01, 0.5, 0.38, 0.175, '#fff')
    l.box(0.06, 0.008, 0.006, 0.2, 0.955, -0.203, '#fff')
    m.pc = { body: only(b), led: only(l), top: 1.3, floor: true }
  }
  {
    // floor-standing multifunction printer
    const b = new Builder()
    b.box(0.6, 0.9, 0.62, 0, 0.45, 0, '#e3e6e9')
    for (const y of [0.18, 0.36, 0.54]) b.box(0.56, 0.012, 0.01, 0, y, 0.315, '#9aa1a8')
    b.box(0.6, 0.1, 0.06, 0, 0.82, 0.3, '#2b2f35')
    b.box(0.62, 0.14, 0.58, 0, 0.97, -0.01, '#d1d5d9')
    b.box(0.26, 0.03, 0.12, 0.12, 1.06, 0.24, '#15181c', -0.35)
    const l = new Builder()
    l.box(0.03, 0.02, 0.02, -0.05, 1.07, 0.28, '#fff')
    m.printer = { body: only(b), led: only(l), top: 1.1, floor: true }
  }
  {
    // network cabinet with switches behind a glass door
    const b = new Builder()
    b.box(0.6, 1.4, 0.6, 0, 0.7, 0, '#15181c')
    b.box(0.5, 1.2, 0.01, 0, 0.72, 0.302, '#283038')
    for (const y of [1.05, 0.95, 0.85]) b.box(0.48, 0.044, 0.02, 0, y, 0.29, '#4b5563')
    b.box(0.6, 0.06, 0.6, 0, 1.43, 0, '#0d0f12')
    const l = new Builder()
    for (const y of [1.05, 0.95, 0.85]) l.box(0.3, 0.012, 0.012, 0.03, y + 0.012, 0.306, '#fff')
    m.netcab = { body: only(b), led: only(l), top: 1.46, floor: true }
  }
  {
    // 42U server rack
    const b = new Builder()
    b.box(0.6, 2.0, 1.0, 0, 1.0, 0, '#121418')
    for (let y = 0.25; y < 1.9; y += 0.05) b.box(0.5, 0.012, 0.01, 0, y, 0.502, '#262b31')
    const l = new Builder()
    for (let y = 0.4; y < 1.8; y += 0.3) l.box(0.02, 0.02, 0.01, 0.2, y, 0.508, '#fff')
    m.rack = { body: only(b), led: only(l), top: 2.02, floor: true }
  }
  {
    const b = new Builder()
    b.box(0.3, 0.12, 0.22, 0, 0.06, 0, '#3a3f46')
    const l = new Builder()
    l.box(0.04, 0.015, 0.01, 0.08, 0.08, 0.112, '#fff')
    m.box = { body: only(b), led: only(l), top: 0.15, floor: false }
  }
  return m
}

/** Picks the model for a device: rack equipment, cameras by mounting, end devices. */
export function deviceShape(type: string, mountH: number | null | undefined, rackTypes: Set<string>): DevShape {
  if (type === 'ip_camera') return mountH != null && mountH <= 3.5 ? 'dome' : 'cam'
  if (type === 'access_point') return 'ap'
  if (type === 'desktop' || type === 'laptop') return 'pc'
  if (type === 'printer') return 'printer'
  if (type === 'switch' || type === 'router' || type === 'firewall') return 'netcab'
  if (rackTypes.has(type)) return 'rack'
  return 'box'
}
