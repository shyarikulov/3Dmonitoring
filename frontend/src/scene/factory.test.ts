import { describe, expect, it } from 'vitest'
import type { Room, Shape } from '@/lib/types'
import { buildAccess, buildConveyors, buildMachines, buildRacks, buildWalls, deviceModels, deviceShape, inwardNormal, machineKind } from './factoryModels'
import { blocked, buildColliders, roomAt, startPose, step } from './walk'

const shape = (p: Partial<Shape>): Shape => ({ kind: 'machine', x: 0, z: 0, w: 1, d: 1, h: 1, rotation: 0, thickness: 0.3, label: null, color: null, points: null, ...p })

describe('factory models', () => {
  it('a conveyor stays within its footprint (plus walkway lines) and is as high as the plan says', () => {
    const g = buildConveyors([shape({ kind: 'conveyor', x: 10, z: 20, w: 30, d: 1.4, h: 1 })])!
    const b = g.boundingBox!
    expect(b.min.x).toBeGreaterThanOrEqual(10 - 2.01)
    expect(b.max.x).toBeLessThanOrEqual(40 + 2.01)
    expect(b.max.y).toBeLessThanOrEqual(1.1)
    expect(g.getAttribute('color').count).toBe(g.getAttribute('position').count)
  })

  it('machine model follows the name on the plan', () => {
    expect(machineKind('Mikser')).toBe('mixer')
    expect(machineKind('Pech')).toBe('oven')
    expect(machineKind('Sovutish tunneli')).toBe('tunnel')
    expect(machineKind('Qadoqlash mashinasi')).toBe('packer')
    expect(machineKind(null)).toBe('generic')
    for (const label of ['Mikser', 'Pech', 'Sovutish tunneli', 'Qadoqlash mashinasi', 'Tarozi', 'Etiketka', 'Quyish mashinasi', null]) {
      const g = buildMachines([shape({ x: 5, z: 5, w: 5, d: 2, h: 2.6, label })])!
      expect(g.boundingBox!.min.y).toBeGreaterThanOrEqual(-0.01)
      expect(g.boundingBox!.max.y).toBeLessThan(2.6 * 1.6)
    }
  })

  it('racks never exceed their planned height; low (cut-away) mode clips them', () => {
    const s = shape({ kind: 'rack', x: 0, z: 0, w: 27, d: 1.2, h: 6 })
    expect(buildRacks([s], false)!.boundingBox!.max.y).toBeLessThanOrEqual(6.01)
    expect(buildRacks([s], true)!.boundingBox!.max.y).toBeLessThanOrEqual(1.41)
  })

  it('walls are solid storey-high boxes; low mode cuts them at 1.4 m', () => {
    const w = shape({ kind: 'wall', points: [[0, 0], [10, 0]], h: 0 })
    expect(buildWalls([w], 9, false)!.boundingBox!.max.y).toBeCloseTo(9)
    expect(buildWalls([w], 9, true)!.boundingBox!.max.y).toBeCloseTo(1.4)
  })

  it('gates face into the building and their aprons lie inside / outside accordingly', () => {
    const west = shape({ kind: 'dock_in', x: -0.15, z: 8, w: 0.3, d: 3.6, h: 4.2 })
    expect(inwardNormal(west, 240, 120)).toEqual([1, 0])
    const south = shape({ kind: 'entrance', x: 48, z: 119.85, w: 3, d: 0.3, h: 3 })
    expect(inwardNormal(south, 240, 120)).toEqual([0, -1])
    const { solid } = buildAccess([west], 9, 240, 120, false)
    const b = solid!.boundingBox!
    // hatched apron reaches ~3.7 m into the hall (+X), concrete apron ~7 m outside (-X)
    expect(b.max.x).toBeGreaterThan(3.5)
    expect(b.min.x).toBeLessThan(-6)
  })

  it('every device model has a body and status LEDs; cameras pick bullet vs dome by mount height', () => {
    const m = deviceModels()
    for (const k of Object.keys(m) as (keyof typeof m)[]) {
      expect(m[k].body.getAttribute('position').count).toBeGreaterThan(0)
      expect(m[k].led.getAttribute('position').count).toBeGreaterThan(0)
    }
    const racks = new Set(['switch', 'windows_server'])
    expect(deviceShape('ip_camera', 6, racks)).toBe('cam')
    expect(deviceShape('ip_camera', 3, racks)).toBe('dome')
    expect(deviceShape('switch', null, racks)).toBe('netcab')
    expect(deviceShape('windows_server', null, racks)).toBe('rack')
    expect(deviceShape('desktop', null, racks)).toBe('pc')
  })
})

describe('walk mode', () => {
  const shapes: Shape[] = [
    shape({ kind: 'wall', points: [[0, 0], [20, 0], [20, 20], [0, 20], [0, 0]] }),
    shape({ kind: 'wall', points: [[10, 0], [10, 8]] }), // inner wall with a gap 8..20
    shape({ kind: 'machine', x: 14, z: 14, w: 3, d: 2 }),
    shape({ kind: 'entrance', x: 4, z: 19.85, w: 2, d: 0.3, h: 2.6 }),
  ]
  const c = buildColliders(shapes, 20, 20)

  it('walls, machines and the building outline block; open floor does not', () => {
    expect(blocked(c, 5, 5)).toBe(false)
    expect(blocked(c, 10, 4)).toBe(true) // inner wall
    expect(blocked(c, 15, 15)).toBe(true) // machine
    expect(blocked(c, 25, 5)).toBe(true) // outside
    expect(blocked(c, 10, 12)).toBe(false) // through the gap
  })

  it('slides along a wall instead of stopping', () => {
    const [x, z] = step(c, 9.5, 4, 0.5, 0.5)
    expect(x).toBe(9.5)
    expect(z).toBe(4.5)
  })

  it('starts just inside the entrance, looking in', () => {
    const p = startPose(shapes, c, null)
    expect(p.x).toBeCloseTo(5)
    expect(p.z).toBeCloseTo(17)
    expect(p.yaw).toBeCloseTo(0) // entrance on the south wall → look north (-Z)
    expect(blocked(c, p.x, p.z)).toBe(false)
  })

  it('reports the most specific zone', () => {
    const rooms = [
      { id: 1, x: 0, z: 0, w: 20, d: 20 },
      { id: 2, x: 0, z: 0, w: 10, d: 10 },
    ] as Room[]
    expect(roomAt(rooms, 5, 5)?.id).toBe(2)
    expect(roomAt(rooms, 15, 15)?.id).toBe(1)
    expect(roomAt(rooms, 30, 30)).toBeNull()
  })
})
