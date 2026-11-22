import { describe, expect, it } from 'vitest'
import { angDiff, dirOf, headingTo, sectorPolygon, sees, snapPoint, wallSegments } from './geometry'

describe('plan geometry', () => {
  it('heading 0 = north (-z), 90 = east (+x)', () => {
    const [nx, nz] = dirOf(0)
    expect(nx).toBeCloseTo(0)
    expect(nz).toBeCloseTo(-1)
    const [ex, ez] = dirOf(90)
    expect(ex).toBeCloseTo(1)
    expect(ez).toBeCloseTo(0)
    expect(headingTo(0, 0, 0, 10)).toBe(180)
    expect(headingTo(0, 0, -5, 0)).toBe(270)
  })

  it('sees(): inside range and angle only', () => {
    const cam = { x: 10, z: 10, heading: 90, fov: 60, range: 20 }
    expect(sees(cam, 25, 10)).toBe(true) // straight ahead (east)
    expect(sees(cam, 25, 17)).toBe(true) // ~25° off axis
    expect(sees(cam, 25, 25)).toBe(false) // 45° off axis > 30°
    expect(sees(cam, 40, 10)).toBe(false) // out of range
    expect(sees(cam, 0, 10)).toBe(false) // behind
    expect(sees({ ...cam, fov: 360 }, 0, 10)).toBe(true)
    expect(sees({ x: 0, z: 0, heading: null, fov: 90, range: 10 }, 1, 1)).toBe(false)
  })

  it('angle wrap-around', () => {
    expect(angDiff(350, 10)).toBe(-20)
    expect(angDiff(10, 350)).toBe(20)
    const cam = { x: 0, z: 0, heading: 350, fov: 40, range: 10 }
    expect(sees(cam, 0.5, -5)).toBe(true) // bearing ~6°, within ±20° of 350°
    expect(sees(cam, 1, -2)).toBe(false) // bearing ~27°, outside
  })

  it('sector polygon starts at the apex and ends on the arc', () => {
    const p = sectorPolygon({ x: 0, z: 0, heading: 0, fov: 90, range: 10 }, 4)
    expect(p).toHaveLength(6)
    expect(p[0]).toEqual([0, 0])
    expect(Math.hypot(...p[3])).toBeCloseTo(10)
  })

  it('snap + ortho and wall segments', () => {
    expect(snapPoint(3.26, 7.74, 0.5)).toEqual([3.5, 7.5])
    expect(snapPoint(10.2, 1.3, 0.5, [0, 0], true)).toEqual([10, 0])
    const s = wallSegments([[0, 0], [10, 0], [10, 0], [10, 5]])
    expect(s).toHaveLength(2)
    expect(s[0].len).toBeCloseTo(10)
    expect(s[1].angle).toBeCloseTo(Math.PI / 2)
  })
})
