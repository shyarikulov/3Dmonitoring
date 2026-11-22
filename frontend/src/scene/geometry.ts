// Pure plan geometry shared by the 3D scene, the 2D plan and the editor.
// Plan coordinates: x to the east, z to the south (metres). Heading: 0° = north (−z),
// clockwise (90° = east, 180° = south, 270° = west).

export interface SectorDevice {
  x: number
  z: number
  heading: number | null
  fov: number | null
  range: number | null
}

export function hasSector(d: SectorDevice): d is SectorDevice & { heading: number; fov: number; range: number } {
  return d.heading != null && d.fov != null && d.range != null && d.range > 0 && d.fov > 0
}

export function dirOf(headingDeg: number): [number, number] {
  const r = (headingDeg * Math.PI) / 180
  return [Math.sin(r), -Math.cos(r)]
}

/** Polygon outline of a viewing sector (apex first), `steps` arc segments. */
export function sectorPolygon(d: { x: number; z: number; heading: number; fov: number; range: number }, steps = 16): [number, number][] {
  const pts: [number, number][] = [[d.x, d.z]]
  const fov = Math.min(d.fov, 359.9)
  const start = d.heading - fov / 2
  for (let i = 0; i <= steps; i++) {
    const [dx, dz] = dirOf(start + (fov * i) / steps)
    pts.push([d.x + dx * d.range, d.z + dz * d.range])
  }
  return pts
}

/** SVG path for a sector. */
export function sectorPath(d: { x: number; z: number; heading: number; fov: number; range: number }): string {
  if (d.fov >= 359.9) return `M ${d.x - d.range} ${d.z} a ${d.range} ${d.range} 0 1 0 ${2 * d.range} 0 a ${d.range} ${d.range} 0 1 0 ${-2 * d.range} 0`
  const [ax, az] = dirOf(d.heading - d.fov / 2)
  const [bx, bz] = dirOf(d.heading + d.fov / 2)
  const large = d.fov > 180 ? 1 : 0
  return `M ${d.x} ${d.z} L ${d.x + ax * d.range} ${d.z + az * d.range} A ${d.range} ${d.range} 0 ${large} 1 ${d.x + bx * d.range} ${d.z + bz * d.range} Z`
}

/** Angle difference in [-180, 180). */
export function angDiff(a: number, b: number) {
  return ((((a - b) % 360) + 540) % 360) - 180
}

/** Is the plan point inside the camera's viewing sector (no occlusion by walls)? */
export function sees(d: SectorDevice, x: number, z: number): boolean {
  if (!hasSector(d)) return false
  const dx = x - d.x
  const dz = z - d.z
  const dist = Math.hypot(dx, dz)
  if (dist > d.range) return false
  if (dist < 1e-6 || d.fov >= 360) return true
  const bearing = (Math.atan2(dx, -dz) * 180) / Math.PI
  return Math.abs(angDiff(bearing, d.heading)) <= d.fov / 2
}

/** Heading (deg) from a point towards another (for the rotate handle). */
export function headingTo(fromX: number, fromZ: number, toX: number, toZ: number) {
  const h = (Math.atan2(toX - fromX, -(toZ - fromZ)) * 180) / Math.PI
  return Math.round(((h % 360) + 360) % 360)
}

/** Snap to a grid step; with `ortho`, keep the segment horizontal or vertical. */
export function snapPoint(x: number, z: number, step: number, prev?: [number, number] | null, ortho?: boolean): [number, number] {
  let sx = Math.round(x / step) * step
  let sz = Math.round(z / step) * step
  if (ortho && prev) {
    if (Math.abs(sx - prev[0]) >= Math.abs(sz - prev[1])) sz = prev[1]
    else sx = prev[0]
  }
  return [+sx.toFixed(2), +sz.toFixed(2)]
}

/** Wall polyline -> segments with length and angle (for 3D boxes). */
export function wallSegments(points: [number, number][]) {
  const out: { cx: number; cz: number; len: number; angle: number }[] = []
  for (let i = 1; i < points.length; i++) {
    const [x1, z1] = points[i - 1]
    const [x2, z2] = points[i]
    const len = Math.hypot(x2 - x1, z2 - z1)
    if (len < 0.01) continue
    out.push({ cx: (x1 + x2) / 2, cz: (z1 + z2) / 2, len, angle: Math.atan2(z2 - z1, x2 - x1) })
  }
  return out
}

/** Distance from a point to a segment (wall hit-testing in the editor). */
export function distToSegment(px: number, pz: number, x1: number, z1: number, x2: number, z2: number) {
  const vx = x2 - x1
  const vz = z2 - z1
  const l2 = vx * vx + vz * vz
  const t = l2 === 0 ? 0 : Math.max(0, Math.min(1, ((px - x1) * vx + (pz - z1) * vz) / l2))
  return Math.hypot(px - (x1 + t * vx), pz - (z1 + t * vz))
}
