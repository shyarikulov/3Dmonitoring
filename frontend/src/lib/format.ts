import type { Occupancy, Severity, Status } from './types'

// Glassy palette: healthy #42D6A0, warning #FFB454, critical #FF5D62, primary #8B9CFF, accent #64D8FF.
export const statusColor: Record<Status, string> = {
  online: '#42D6A0',
  degraded: '#FFB454',
  offline: '#FF5D62',
  unknown: '#7C8799',
  unmonitored: '#4A5468',
}

export const occupancyColor: Record<Occupancy, string> = {
  occupied: '#8B9CFF',
  free: '#42D6A0',
  link_down: '#FFB454',
  faulty: '#FF5D62',
  reserved: '#C08CFF',
  unknown: '#7C8799',
}

export const severityColor: Record<Severity, string> = {
  critical: '#FF5D62',
  high: '#FF8A5C',
  medium: '#FFB454',
  low: '#64D8FF',
  info: '#9AA5B8',
}

export function fmtTime(s: string | null | undefined) {
  if (!s) return '—'
  const d = new Date(s)
  return d.toLocaleString('uz-UZ', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

export function ago(s: string | null | undefined, now = Date.now()) {
  if (!s) return '—'
  const sec = Math.max(0, Math.round((now - new Date(s).getTime()) / 1000))
  if (sec < 60) return `${sec} s oldin`
  if (sec < 3600) return `${Math.floor(sec / 60)} daq oldin`
  if (sec < 86400) return `${Math.floor(sec / 3600)} soat oldin`
  return `${Math.floor(sec / 86400)} kun oldin`
}

export function uptime(sec: number | null | undefined) {
  if (sec == null) return '—'
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  return d > 0 ? `${d}k ${h}s` : `${h}s ${m}d`
}

export function num(v: number | null | undefined, digits = 0, suffix = '') {
  if (v == null || Number.isNaN(v)) return '—'
  return v.toFixed(digits) + suffix
}

export function parsePorts(s: string): number[] {
  return s
    .split(/[\s,;]+/)
    .filter(Boolean)
    .map((x) => Number(x))
    .filter((n) => Number.isInteger(n) && n > 0 && n < 65536)
}
