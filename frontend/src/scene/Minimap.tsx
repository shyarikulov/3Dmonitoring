import { useEffect, useRef } from 'react'
import type { Scene } from '@/lib/types'
import { floorColor } from './factoryModels'
import { shapeKindColor } from './selection'
import type { Pose } from './walk'

const W = 220

/** Walk-mode minimap: zones, walls and gates of the floor, the walker and the view direction. */
export function Minimap({ scene, pose }: { scene: Scene; pose: Pose | null }) {
  const ref = useRef<HTMLCanvasElement>(null)
  const { width: fw, depth: fd } = scene.floor
  const k = W / fw
  const H = Math.round(fd * k)
  useEffect(() => {
    const c = ref.current?.getContext('2d')
    if (!c) return
    const dpr = window.devicePixelRatio || 1
    c.setTransform(dpr, 0, 0, dpr, 0, 0)
    c.clearRect(0, 0, W, H)
    c.fillStyle = 'rgba(20,24,30,0.85)'
    c.fillRect(0, 0, W, H)
    for (const r of [...scene.rooms].sort((a, b) => b.w * b.d - a.w * a.d)) {
      c.fillStyle = (floorColor[r.kind] ?? floorColor.other) + 'cc'
      c.fillRect(r.x * k, r.z * k, r.w * k, r.d * k)
    }
    c.strokeStyle = '#e9e5dc'
    c.lineWidth = 1.2
    for (const s of scene.shapes) {
      if (s.kind === 'wall' && s.points) {
        c.beginPath()
        s.points.forEach(([x, z], i) => (i ? c.lineTo(x * k, z * k) : c.moveTo(x * k, z * k)))
        c.stroke()
      } else if (s.kind === 'dock_in' || s.kind === 'dock_out' || s.kind === 'entrance' || s.kind === 'exit') {
        c.fillStyle = shapeKindColor[s.kind]
        c.fillRect(s.x * k - 1, s.z * k - 1, Math.max(3, s.w * k + 2), Math.max(3, s.d * k + 2))
      } else if (s.kind === 'conveyor' || s.kind === 'machine' || s.kind === 'rack') {
        c.fillStyle = 'rgba(30,34,40,0.7)'
        c.fillRect(s.x * k, s.z * k, s.w * k, s.d * k)
      }
    }
    if (pose) {
      const x = pose.x * k
      const z = pose.z * k
      // view cone: forward = (-sin yaw, -cos yaw)
      const a = Math.atan2(-Math.cos(pose.yaw), -Math.sin(pose.yaw))
      c.fillStyle = 'rgba(139,156,255,0.35)'
      c.beginPath()
      c.moveTo(x, z)
      c.arc(x, z, 22, a - 0.6, a + 0.6)
      c.closePath()
      c.fill()
      c.fillStyle = '#8B9CFF'
      c.strokeStyle = '#0B0E14'
      c.lineWidth = 1.5
      c.beginPath()
      c.arc(x, z, 4, 0, Math.PI * 2)
      c.fill()
      c.stroke()
    }
  }, [scene, pose, k, H])
  const dpr = typeof window === 'undefined' ? 1 : window.devicePixelRatio || 1
  return (
    <canvas
      ref={ref}
      width={W * dpr}
      height={H * dpr}
      style={{ width: W, height: H }}
      className="rounded-lg"
      data-testid="walk-minimap"
      aria-label="Mini-xarita"
    />
  )
}
