import type { QueryClient } from '@tanstack/react-query'
import { useApp } from './store'
import type { Status } from './types'

// Live device statuses live outside React so the 3D scene can update instance colors
// without re-rendering thousands of objects.
const statusMap = new Map<number, Status>()
const listeners = new Set<(id: number, s: Status) => void>()

export function onStatus(fn: (id: number, s: Status) => void) {
  listeners.add(fn)
  return () => {
    listeners.delete(fn)
  }
}

export function liveStatus(id: number, fallback: Status): Status {
  return statusMap.get(id) ?? fallback
}

let ws: WebSocket | null = null
let stopped = false

export function connectLive(qc: QueryClient) {
  stopped = false
  let attempt = 0
  const dirty = new Set<string>()
  const flush = setInterval(() => {
    for (const k of dirty) qc.invalidateQueries({ queryKey: [k] })
    dirty.clear()
  }, 3000)

  const open = () => {
    if (stopped) return
    useApp.getState().setWs('connecting')
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    ws = new WebSocket(`${proto}://${location.host}/api/ws`)
    ws.onopen = () => {
      attempt = 0
      useApp.getState().setWs('open')
    }
    ws.onmessage = (ev) => {
      let msg: { type: string; data: any }
      try {
        msg = JSON.parse(ev.data)
      } catch {
        return
      }
      const push = useApp.getState().pushFeed
      switch (msg.type) {
        case 'device_status': {
          const { id, status, prev } = msg.data as { id: number; status: Status; prev: string }
          statusMap.set(id, status)
          listeners.forEach((fn) => fn(id, status))
          dirty.add('overview')
          dirty.add('devices')
          dirty.add('device')
          push({
            type: 'status',
            deviceId: id,
            text: `#${id}: ${prev || '—'} → ${status}`,
            tone: status === 'offline' ? 'bad' : status === 'degraded' ? 'warn' : 'ok',
          })
          break
        }
        case 'alert': {
          const d = msg.data as { id: number; action: string; title?: string; severity?: string; source?: string; device_id?: number }
          dirty.add('alerts')
          dirty.add('overview')
          if (d.action === 'opened')
            push({
              type: 'alert',
              text: d.title ?? `Alert #${d.id}`,
              tone: d.severity === 'critical' || d.severity === 'high' ? 'bad' : 'warn',
              deviceId: d.device_id,
              sim: d.source === 'simulated',
            })
          break
        }
        case 'port_status':
          dirty.add('network-points')
          dirty.add('scene')
          dirty.add('interfaces')
          break
        case 'discovery':
          dirty.add('discovery')
          dirty.add('devices')
          push({ type: 'discovery', text: `Discovery: ${msg.data.status}${msg.data.new_devices != null ? `, yangi: ${msg.data.new_devices}` : ''}`, tone: 'info' })
          break
        case 'device_moved':
          dirty.add('scene')
          break
      }
    }
    ws.onclose = () => {
      useApp.getState().setWs('closed')
      if (stopped) return
      attempt++
      setTimeout(open, Math.min(30000, 1000 * 2 ** Math.min(attempt, 5)) + Math.random() * 500)
    }
  }
  open()
  return () => {
    stopped = true
    clearInterval(flush)
    ws?.close()
  }
}
