import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowDown, Cable, Link2, Trash2 } from 'lucide-react'
import clsx from 'clsx'
import { del, get, put, qs, errorText } from '@/lib/api'
import { deviceTypeLabel } from '@/lib/i18n'
import { ago, statusColor } from '@/lib/format'
import { liveStatus } from '@/lib/live'
import { can, useApp } from '@/lib/store'
import type { Device, Hop, Paged, SwitchPort } from '@/lib/types'
import { Badge, Button, ErrorBox, Field, Input, Notice, Select, StatusBadge } from './ui'

export const sourceLabel: Record<string, string> = { manual: 'qo‘lda tasdiqlangan', lldp: 'LLDP', fdb: 'MAC jadvali (FDB)' }
const confColor: Record<string, string> = { high: '#42D6A0', medium: '#FFB454', low: '#FF5D62' }

function portState(h: Hop) {
  if (!h.peer_port && h.peer_port_idx == null) return null
  const oper = h.port_admin === 'down' ? 'shutdown' : h.port_oper
  const color = oper === 'up' ? '#42D6A0' : oper == null ? '#64748b' : '#FF5D62'
  return { oper: oper ?? 'holati noma’lum', color }
}

export function usePath(id: number | null) {
  return useQuery({
    queryKey: ['device', id, 'path'],
    queryFn: () => get<{ path: Hop[]; downstream_devices: number }>(`/devices/${id}/path`),
    enabled: id != null,
    refetchInterval: 20_000,
  })
}

/** Device -> switch:port -> uplink -> ... -> core, with live state of every hop and port. */
export function ConnectionPath({ id, compact }: { id: number; compact?: boolean }) {
  const openDevice = useApp((s) => s.openDevice)
  const { data, error } = usePath(id)
  if (error) return <ErrorBox error={error} />
  if (!data) return <div className="text-[12px] text-muted">Yuklanmoqda…</div>
  const path = data.path
  if (path.length === 1 && data.downstream_devices > 0)
    return (
      <Notice>
        Bu qurilma aniqlangan tarmoqning eng yuqori nuqtasi (core): unga {data.downstream_devices} ta qurilma bog‘liq. Undan yuqoriga (router / provayder) ulanish aniqlanmagan — kerak bo‘lsa qo‘lda
        kiriting.
      </Notice>
    )
  if (path.length === 1)
    return (
      <Notice tone="warn">
        Ulanish aniqlanmagan. Topologiya tekshiruvi switchlarni SNMP (LLDP + MAC jadvali) orqali o‘qiydi — qurilma MAC manzili inventarda bo‘lishi va switch SNMP bilan kuzatilishi kerak.
        Yoki ulanishni qo‘lda kiriting.
      </Notice>
    )
  return (
    <div className="space-y-0.5">
      {path.map((h, i) => {
        const st = liveStatus(h.device_id, h.status)
        const ps = i < path.length - 1 ? portState(h) : null
        return (
          <div key={h.device_id}>
            <button
              onClick={() => openDevice(h.device_id)}
              className={clsx('flex w-full items-center gap-2 rounded-md border px-2 py-1.5 text-left hover:bg-panel2', i === 0 ? 'border-accent/50' : 'border-line')}
            >
              <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: statusColor[st] }} />
              <span className="min-w-0 flex-1">
                <span className="block truncate text-[12px] font-medium">{h.name}</span>
                {!compact && (
                  <span className="block truncate text-[10px] text-muted">
                    {deviceTypeLabel[h.type] ?? h.type}
                    {h.ip ? ` · ${h.ip}` : ''}
                    {h.location ? ` · ${h.location}` : ''}
                  </span>
                )}
              </span>
              <StatusBadge status={st} />
            </button>
            {i < path.length - 1 && (
              <div className="ml-3 flex items-center gap-1.5 border-l border-dashed border-line py-1 pl-3 text-[11px] text-muted">
                <ArrowDown className="h-3 w-3" />
                {h.up_port && <span>{h.up_port} →</span>}
                <span className="font-medium text-fg">{h.peer_port ?? `port #${h.peer_port_idx ?? '?'}`}</span>
                {ps && (
                  <Badge color={ps.color}>
                    {ps.oper}
                    {h.port_speed ? ` · ${h.port_speed >= 1000 ? h.port_speed / 1000 + 'G' : h.port_speed + 'M'}` : ''}
                  </Badge>
                )}
                {h.source && <Badge color="#38bdf8">{sourceLabel[h.source]}</Badge>}
                {h.confidence && h.confidence !== 'high' && <Badge color={confColor[h.confidence]}>ishonch: {h.confidence}</Badge>}
                {!compact && h.link_last_seen && h.source !== 'manual' && <span>· {ago(h.link_last_seen)}</span>}
              </div>
            )}
          </div>
        )
      })}
      {data.downstream_devices > 0 && <div className="pt-1 text-[11px] text-muted">Bu qurilmaga bog‘liq: {data.downstream_devices} ta qurilma</div>}
    </div>
  )
}

/** Front-panel view of a switch: every port with its live state and attached device. */
export function SwitchPorts({ id }: { id: number }) {
  const openDevice = useApp((s) => s.openDevice)
  const { data, error } = useQuery({ queryKey: ['interfaces', id, 'ports'], queryFn: () => get<SwitchPort[]>(`/devices/${id}/ports`), refetchInterval: 15_000 })
  if (error) return <ErrorBox error={error} />
  if (!data) return null
  if (!data.length) return <Notice>Port ma’lumoti yo‘q (switch SNMP orqali kuzatilmayapti yoki hali so‘ralmagan).</Notice>
  const up = data.filter((p) => p.oper_status === 'up').length
  return (
    <div className="space-y-2">
      <div className="text-[11px] text-muted">
        {data.length} port · {up} ulangan · {data.filter((p) => p.device_id).length} ta qurilma aniqlangan
      </div>
      <div className="grid grid-cols-6 gap-1 sm:grid-cols-12">
        {data.map((p) => {
          const c = p.admin_status === 'down' ? '#475569' : p.oper_status === 'up' ? '#42D6A0' : p.oper_status ? '#FF5D62' : '#334155'
          return (
            <button
              key={p.if_index}
              disabled={!p.device_id}
              onClick={() => p.device_id && openDevice(p.device_id)}
              title={`${p.name ?? '#' + p.if_index}: ${p.admin_status === 'down' ? 'shutdown' : p.oper_status ?? '?'}${p.device_name ? ' — ' + p.device_name : ''}${p.uplink ? ' (uplink)' : ''}${p.point_number ? ' · ' + p.point_number : ''}`}
              className={clsx('relative flex h-9 flex-col items-center justify-center rounded border text-[9px] leading-none', p.uplink ? 'border-sky-400' : 'border-line', p.device_id && 'hover:ring-1 hover:ring-accent')}
              style={{ background: c + '33' }}
            >
              <span className="font-semibold" style={{ color: c }}>
                {p.if_index}
              </span>
              {p.device_type && <span className="mt-0.5 max-w-full truncate px-0.5 text-muted">{p.uplink ? 'UP' : (deviceTypeLabel[p.device_type] ?? '').slice(0, 4)}</span>}
            </button>
          )
        })}
      </div>
      <div className="max-h-56 overflow-y-auto rounded-md border border-line">
        {data
          .filter((p) => p.device_id)
          .map((p) => (
            <button key={p.if_index} onClick={() => openDevice(p.device_id!)} className="flex w-full items-center gap-2 border-b border-line/50 px-2 py-1 text-left text-[12px] last:border-0 hover:bg-panel2">
              <span className="w-16 shrink-0 text-muted">{p.name ?? p.if_index}</span>
              <span className="h-2 w-2 rounded-full" style={{ background: p.oper_status === 'up' ? '#42D6A0' : '#FF5D62' }} />
              <span className="flex-1 truncate">{p.device_name}</span>
              {p.device_status && <StatusBadge status={liveStatus(p.device_id!, p.device_status)} />}
            </button>
          ))}
      </div>
    </div>
  )
}

/** Operator-verified attachment (wins over discovered links; mismatches raise an alert). */
export function UplinkEditor({ device }: { device: Device }) {
  const me = useApp((s) => s.me)
  const toast = useApp((s) => s.toast)
  const qc = useQueryClient()
  const [q, setQ] = useState('')
  const [sw, setSw] = useState<number | ''>('')
  const [port, setPort] = useState<number | ''>('')
  const [err, setErr] = useState<unknown>(null)
  const { data: sws } = useQuery({
    queryKey: ['devices', 'switches', q],
    queryFn: () => get<Paged<Device>>('/devices' + qs({ type: 'switch,router,firewall', q, limit: 30 })),
    enabled: can(me, 'operator'),
  })
  const { data: ports } = useQuery({ queryKey: ['interfaces', sw, 'ports'], queryFn: () => get<SwitchPort[]>(`/devices/${sw}/ports`), enabled: !!sw })
  useEffect(() => setPort(''), [sw])
  if (!can(me, 'operator')) return null
  const save = async () => {
    try {
      await put(`/devices/${device.id}/uplink`, { switch_id: sw, port: port || null })
      qc.invalidateQueries({ queryKey: ['device', device.id, 'path'] })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Ulanish saqlandi')
      setErr(null)
    } catch (e) {
      setErr(e)
    }
  }
  const remove = async () => {
    try {
      await del(`/devices/${device.id}/uplink`)
      qc.invalidateQueries({ queryKey: ['device', device.id, 'path'] })
      toast('Qo‘lda kiritilgan ulanish o‘chirildi')
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }
  return (
    <details className="rounded-md border border-line p-2">
      <summary className="flex cursor-pointer items-center gap-1.5 text-[12px] font-medium">
        <Link2 className="h-3.5 w-3.5" /> Ulanishni qo‘lda kiritish / tasdiqlash
      </summary>
      <div className="mt-2 grid grid-cols-2 gap-2">
        <Field label="Switch qidirish">
          <Input placeholder="nomi yoki IP" value={q} onChange={(e) => setQ(e.target.value)} />
        </Field>
        <Field label="Switch">
          <Select value={sw} onChange={(e) => setSw(Number(e.target.value) || '')}>
            <option value="">— tanlang —</option>
            {sws?.items
              .filter((s) => s.id !== device.id)
              .map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name} {s.ip ? `(${s.ip})` : ''}
                </option>
              ))}
          </Select>
        </Field>
        <Field label="Port" className="col-span-2">
          <Select value={port} onChange={(e) => setPort(Number(e.target.value) || '')} disabled={!sw}>
            <option value="">— port noma’lum —</option>
            {ports?.map((p) => (
              <option key={p.if_index} value={p.if_index}>
                {p.name ?? p.if_index} · {p.oper_status ?? '?'}
                {p.device_name ? ` · hozir: ${p.device_name}` : ''}
              </option>
            ))}
          </Select>
        </Field>
      </div>
      <ErrorBox error={err} />
      <div className="mt-2 flex gap-2">
        <Button size="sm" variant="primary" disabled={!sw} onClick={save}>
          <Cable className="h-3.5 w-3.5" /> Saqlash
        </Button>
        <Button size="sm" variant="ghost" onClick={remove}>
          <Trash2 className="h-3.5 w-3.5" /> Qo‘lda kiritilganini o‘chirish
        </Button>
      </div>
      <div className="mt-1 text-[11px] text-muted">Qo‘lda kiritilgan ulanish avtomatik aniqlangandan ustun turadi. Ular mos kelmasa, “Ulanish mos kelmaydi” hodisasi ochiladi.</div>
    </details>
  )
}

/** Camera viewing sector / AP radius — entered by an operator, never guessed. */
export function SectorEditor({ device }: { device: Device }) {
  const me = useApp((s) => s.me)
  const toast = useApp((s) => s.toast)
  const qc = useQueryClient()
  const cam = device.type === 'ip_camera'
  const [f, setF] = useState({ mount_h: '', heading_deg: '', fov_deg: '', range_m: '', tilt_deg: '' })
  const [err, setErr] = useState<unknown>(null)
  useEffect(() => {
    const s = (v: number | null) => (v == null ? '' : String(v))
    setF({ mount_h: s(device.mount_h), heading_deg: s(device.heading_deg), fov_deg: s(device.fov_deg), range_m: s(device.range_m), tilt_deg: s(device.tilt_deg) })
  }, [device])
  if (!can(me, 'operator')) return null
  const n = (v: string) => (v.trim() === '' ? null : Number(v))
  const save = async () => {
    try {
      await put(`/devices/${device.id}/sector`, { mount_h: n(f.mount_h), heading_deg: n(f.heading_deg), fov_deg: n(f.fov_deg), range_m: n(f.range_m), tilt_deg: n(f.tilt_deg) })
      qc.invalidateQueries({ queryKey: ['device', device.id] })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Saqlandi')
      setErr(null)
    } catch (e) {
      setErr(e)
    }
  }
  const field = (k: keyof typeof f, label: string, hint?: string) => (
    <Field label={label} hint={hint}>
      <Input type="number" step="any" value={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.value })} />
    </Field>
  )
  return (
    <div className="space-y-2">
      <div className="grid grid-cols-3 gap-2">
        {field('mount_h', 'O‘rnatish balandligi, m')}
        {cam && field('heading_deg', 'Yo‘nalish, °', '0 = shimol, 90 = sharq')}
        {cam && field('fov_deg', 'Ko‘rish burchagi, °')}
        {field('range_m', cam ? 'Ko‘rish masofasi, m' : 'Qamrov radiusi, m')}
        {cam && field('tilt_deg', 'Egilish, °')}
      </div>
      <ErrorBox error={err} />
      <Button size="sm" variant="primary" onClick={save}>
        Saqlash
      </Button>
      {cam && <div className="text-[11px] text-muted">Yo‘nalishni 2D rejada kamera tutqichini sudrab ham o‘rnatish mumkin. Devorlar ko‘rinishni to‘sishi hisobga olinmaydi.</div>}
    </div>
  )
}
