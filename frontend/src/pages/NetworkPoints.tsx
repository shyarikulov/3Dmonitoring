import { useEffect, useState } from 'react'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Pencil, Trash2 } from 'lucide-react'
import { del, get, post, put, qs, errorText } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { ago, occupancyColor } from '@/lib/format'
import { can, useApp } from '@/lib/store'
import type { NetworkPoint, Occupancy, Paged } from '@/lib/types'
import { Button, Card, Check, Empty, ErrorBox, Field, Input, Modal, OccupancyBadge, PageHeader, Pager, Select, SimBadge, Spinner, Tabs } from '@/components/ui'
import { DevicePicker, FloorPicker, useRooms } from '@/components/pickers'

type Summary = { group: string; total: number; occupied: number; free: number; link_down: number; faulty: number; reserved: number; unknown: number }
const occs: Occupancy[] = ['occupied', 'free', 'link_down', 'faulty', 'reserved', 'unknown']

export default function NetworkPointsPage() {
  const t = useT()
  const me = useApp((s) => s.me)
  const toast = useApp((s) => s.toast)
  const qc = useQueryClient()
  const [tab, setTab] = useState<'list' | 'summary'>('list')
  const [q, setQ] = useState('')
  const [occ, setOcc] = useState('')
  const [sim, setSim] = useState('')
  const [offset, setOffset] = useState(0)
  const [by, setBy] = useState('floor')
  const [edit, setEdit] = useState<NetworkPoint | 'new' | null>(null)
  useEffect(() => setOffset(0), [q, occ, sim])
  const { data } = useQuery({
    queryKey: ['network-points', q, occ, sim, offset],
    queryFn: () => get<Paged<NetworkPoint>>('/network-points' + qs({ q, occupancy: occ, simulated: sim, limit: 200, offset })),
    placeholderData: keepPreviousData,
    refetchInterval: 20_000,
    enabled: tab === 'list',
  })
  const { data: summary } = useQuery({
    queryKey: ['network-points', 'summary', by],
    queryFn: () => get<Summary[]>('/network-points/summary' + qs({ by })),
    enabled: tab === 'summary',
  })
  const remove = async (p: NetworkPoint) => {
    if (!confirm(`${p.point_number} o‘chirilsinmi?`)) return
    try {
      await del(`/network-points/${p.id}`)
      qc.invalidateQueries({ queryKey: ['network-points'] })
      toast('O‘chirildi')
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }
  return (
    <div className="space-y-4">
      <PageHeader
        title={t('nav_points')}
        subtitle="Holat switch portining SNMP ma’lumotidan (ifOperStatus/ifAdminStatus) hisoblanadi. Rozetka bandligi va kabel ulanganligi alohida atributlar sifatida saqlanadi."
        actions={
          can(me, 'operator') && (
            <Button variant="primary" onClick={() => setEdit('new')}>
              <Plus className="h-4 w-4" /> Network point
            </Button>
          )
        }
      />
      <Tabs
        value={tab}
        onChange={setTab}
        items={[
          { id: 'list', label: 'Ro‘yxat' },
          { id: 'summary', label: 'Hisobot (qavat / xona / bino)' },
        ]}
      />
      {tab === 'list' ? (
        <Card bodyClass="p-0">
          <div className="flex flex-wrap gap-2 border-b border-line p-3">
            <Input className="!w-64" placeholder="Nuqta, switch, patch panel…" value={q} onChange={(e) => setQ(e.target.value)} />
            <Select className="!w-40" value={occ} onChange={(e) => setOcc(e.target.value)}>
              <option value="">Holat: hammasi</option>
              {occs.map((o) => (
                <option key={o} value={o}>
                  {t(`occ_${o}`)}
                </option>
              ))}
            </Select>
            <Select className="!w-44" value={sim} onChange={(e) => setSim(e.target.value)}>
              <option value="">Manba: hammasi</option>
              <option value="no">Faqat real</option>
              <option value="yes">Faqat simulyatsiya</option>
            </Select>
          </div>
          {!data ? (
            <Spinner />
          ) : data.items.length === 0 ? (
            <Empty text="Network point yo‘q" />
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[1100px]">
                <thead>
                  <tr className="border-b border-line">
                    <th className="th">Nuqta</th>
                    <th className="th">Holat</th>
                    <th className="th">Qavat / xona</th>
                    <th className="th">Switch / port</th>
                    <th className="th">Link</th>
                    <th className="th">Patch panel</th>
                    <th className="th">VLAN</th>
                    <th className="th">Ulangan qurilma</th>
                    <th className="th">Kabel / rozetka</th>
                    <th className="th">Yangilangan</th>
                    <th className="th"></th>
                  </tr>
                </thead>
                <tbody>
                  {data.items.map((p) => (
                    <tr key={p.id} className="border-b border-line/50">
                      <td className="td font-medium">
                        {p.point_number} <SimBadge show={p.is_simulated} />
                      </td>
                      <td className="td">
                        <OccupancyBadge o={p.occupancy} />
                      </td>
                      <td className="td">
                        {p.floor_level ?? '—'} / {p.room_number ?? '—'}
                      </td>
                      <td className="td">
                        <div>{p.switch_name ?? '—'}</div>
                        <div className="text-[11px] text-muted">{p.port_name ?? (p.switch_port_index ? `ifIndex ${p.switch_port_index}` : '')}</div>
                      </td>
                      <td className="td text-[12px]">
                        {p.link_status ?? '—'}
                        {p.admin_status === 'down' && ' (admin down)'}
                        {p.speed_mbps ? ` · ${p.speed_mbps}M` : ''}
                      </td>
                      <td className="td">{[p.patch_panel, p.patch_panel_port].filter(Boolean).join(' : ') || '—'}</td>
                      <td className="td tabular-nums">{p.vlan ?? '—'}</td>
                      <td className="td">{p.connected_device_name ?? '—'}</td>
                      <td className="td text-[12px] text-muted">
                        {p.cable_connected == null ? '?' : p.cable_connected ? 'kabel bor' : 'kabel yo‘q'} / {p.socket_occupied == null ? '?' : p.socket_occupied ? 'band' : 'bo‘sh'}
                      </td>
                      <td className="td text-muted">{ago(p.last_seen)}</td>
                      <td className="td whitespace-nowrap">
                        {can(me, 'operator') && (
                          <>
                            <Button size="sm" variant="ghost" onClick={() => setEdit(p)}>
                              <Pencil className="h-3.5 w-3.5" />
                            </Button>
                            <Button size="sm" variant="ghost" onClick={() => remove(p)}>
                              <Trash2 className="h-3.5 w-3.5 text-red-500" />
                            </Button>
                          </>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {data && <Pager total={data.total} limit={200} offset={offset} onChange={setOffset} />}
        </Card>
      ) : (
        <Card
          bodyClass="p-0"
          actions={
            <Select className="!w-40" value={by} onChange={(e) => setBy(e.target.value)}>
              <option value="building">Bino bo‘yicha</option>
              <option value="floor">Qavat bo‘yicha</option>
              <option value="room">Xona bo‘yicha</option>
            </Select>
          }
          title="Bandlik hisoboti"
        >
          {!summary ? (
            <Spinner />
          ) : (
            <table className="w-full">
              <thead>
                <tr className="border-b border-line">
                  <th className="th">Guruh</th>
                  <th className="th text-right">Jami</th>
                  {occs.map((o) => (
                    <th key={o} className="th text-right" style={{ color: occupancyColor[o] }}>
                      {t(`occ_${o}`)}
                    </th>
                  ))}
                  <th className="th">Bandlik</th>
                </tr>
              </thead>
              <tbody>
                {summary.map((r) => (
                  <tr key={r.group} className="border-b border-line/50">
                    <td className="td">{r.group}</td>
                    <td className="td text-right tabular-nums">{r.total}</td>
                    {occs.map((o) => (
                      <td key={o} className="td text-right tabular-nums">
                        {r[o]}
                      </td>
                    ))}
                    <td className="td w-48">
                      <div className="flex h-2 overflow-hidden rounded bg-panel2">
                        {occs.map((o) => (
                          <div key={o} style={{ width: `${(r[o] / Math.max(1, r.total)) * 100}%`, background: occupancyColor[o] }} />
                        ))}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>
      )}
      <PointForm point={edit} onClose={() => setEdit(null)} />
    </div>
  )
}

const blank = {
  point_number: '', floor_id: null as number | null, room_id: null as number | null, wall_position: '', pos_x: '', pos_z: '',
  switch_device_id: null as number | null, switch_port_index: null as number | null, patch_panel: '', patch_panel_port: '',
  vlan: '', mac: '', ip: '', connected_device_id: null as number | null, duplex: '',
  socket_occupied: null as boolean | null, cable_connected: null as boolean | null, reserved: false, faulty: false, notes: '',
}

function PointForm({ point, onClose }: { point: NetworkPoint | 'new' | null; onClose: () => void }) {
  const qc = useQueryClient()
  const toast = useApp((s) => s.toast)
  const [f, setF] = useState(blank)
  const [err, setErr] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const { data: rooms } = useRooms(f.floor_id)
  const { data: ifaces } = useQuery({
    queryKey: ['interfaces', f.switch_device_id],
    queryFn: () => get<{ if_index: number; name: string | null; oper_status: string | null }[]>(`/devices/${f.switch_device_id}/interfaces`),
    enabled: !!f.switch_device_id,
  })
  useEffect(() => {
    setErr(null)
    if (point && point !== 'new')
      setF({
        point_number: point.point_number, floor_id: point.floor_id, room_id: point.room_id, wall_position: point.wall_position ?? '',
        pos_x: point.pos_x?.toString() ?? '', pos_z: point.pos_z?.toString() ?? '', switch_device_id: point.switch_device_id,
        switch_port_index: point.switch_port_index, patch_panel: point.patch_panel ?? '', patch_panel_port: point.patch_panel_port ?? '',
        vlan: point.vlan?.toString() ?? '', mac: point.mac ?? '', ip: point.ip ?? '', connected_device_id: point.connected_device_id,
        duplex: point.duplex ?? '', socket_occupied: point.socket_occupied, cable_connected: point.cable_connected,
        reserved: point.reserved, faulty: point.faulty, notes: point.notes ?? '',
      })
    else setF(blank)
  }, [point])
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((s) => ({ ...s, [k]: v }))
  const tri = (v: boolean | null) => (v == null ? '' : v ? '1' : '0')
  const fromTri = (s: string) => (s === '' ? null : s === '1')
  const submit = async () => {
    setErr(null)
    setBusy(true)
    const body = {
      ...f,
      pos_x: f.pos_x === '' ? null : Number(f.pos_x),
      pos_z: f.pos_z === '' ? null : Number(f.pos_z),
      vlan: f.vlan === '' ? null : Number(f.vlan),
    }
    try {
      if (point && point !== 'new') await put(`/network-points/${point.id}`, body)
      else await post('/network-points', body)
      qc.invalidateQueries({ queryKey: ['network-points'] })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Saqlandi')
      onClose()
    } catch (e) {
      setErr(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      open={!!point}
      onClose={onClose}
      wide
      title={point === 'new' ? 'Yangi network point' : 'Network pointni tahrirlash'}
      footer={
        <>
          <Button onClick={onClose}>Bekor qilish</Button>
          <Button variant="primary" loading={busy} onClick={submit}>
            Saqlash
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-3">
        <Field label="Nuqta raqami">
          <Input value={f.point_number} onChange={(e) => set('point_number', e.target.value)} placeholder="3-214-A" />
        </Field>
        <Field label="Devor / pozitsiya">
          <Input value={f.wall_position} onChange={(e) => set('wall_position', e.target.value)} placeholder="Shimoliy devor, 1.2 m" />
        </Field>
        <Field label="Bino / qavat" className="col-span-2">
          <FloorPicker floorId={f.floor_id} onChange={(id) => setF((s) => ({ ...s, floor_id: id, room_id: null }))} />
        </Field>
        <Field label="Xona">
          <Select value={f.room_id ?? ''} onChange={(e) => set('room_id', e.target.value ? Number(e.target.value) : null)} disabled={!f.floor_id}>
            <option value="">—</option>
            {rooms?.map((r) => (
              <option key={r.id} value={r.id}>
                {r.number} {r.name ?? ''}
              </option>
            ))}
          </Select>
        </Field>
        <div className="grid grid-cols-2 gap-2">
          <Field label="X (m)">
            <Input type="number" step="0.1" value={f.pos_x} onChange={(e) => set('pos_x', e.target.value)} />
          </Field>
          <Field label="Z (m)">
            <Input type="number" step="0.1" value={f.pos_z} onChange={(e) => set('pos_z', e.target.value)} />
          </Field>
        </div>
        <Field label="Switch">
          <DevicePicker value={f.switch_device_id} type="switch,router,firewall" onChange={(id) => setF((s) => ({ ...s, switch_device_id: id, switch_port_index: null }))} />
        </Field>
        <Field label="Switch porti" hint={f.switch_device_id && ifaces?.length === 0 ? 'Bu switchdan SNMP interfeys ma’lumoti hali yo‘q' : undefined}>
          <Select value={f.switch_port_index ?? ''} onChange={(e) => set('switch_port_index', e.target.value ? Number(e.target.value) : null)} disabled={!f.switch_device_id}>
            <option value="">—</option>
            {ifaces?.map((i) => (
              <option key={i.if_index} value={i.if_index}>
                {i.if_index} · {i.name ?? ''} ({i.oper_status ?? '?'})
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Patch panel">
          <Input value={f.patch_panel} onChange={(e) => set('patch_panel', e.target.value)} />
        </Field>
        <Field label="Patch panel porti">
          <Input value={f.patch_panel_port} onChange={(e) => set('patch_panel_port', e.target.value)} />
        </Field>
        <Field label="VLAN">
          <Input type="number" min={1} max={4094} value={f.vlan} onChange={(e) => set('vlan', e.target.value)} />
        </Field>
        <Field label="Duplex">
          <Select value={f.duplex} onChange={(e) => set('duplex', e.target.value)}>
            <option value="">—</option>
            <option value="full">full</option>
            <option value="half">half</option>
          </Select>
        </Field>
        <Field label="MAC">
          <Input value={f.mac} onChange={(e) => set('mac', e.target.value)} />
        </Field>
        <Field label="IP">
          <Input value={f.ip} onChange={(e) => set('ip', e.target.value)} />
        </Field>
        <Field label="Ulangan qurilma" className="col-span-2">
          <DevicePicker value={f.connected_device_id} onChange={(id) => set('connected_device_id', id)} />
        </Field>
        <Field label="Kabel ulanganmi (fizik)">
          <Select value={tri(f.cable_connected)} onChange={(e) => set('cable_connected', fromTri(e.target.value))}>
            <option value="">Noma’lum</option>
            <option value="1">Ha</option>
            <option value="0">Yo‘q</option>
          </Select>
        </Field>
        <Field label="Rozetka bandmi (fizik)">
          <Select value={tri(f.socket_occupied)} onChange={(e) => set('socket_occupied', fromTri(e.target.value))}>
            <option value="">Noma’lum</option>
            <option value="1">Ha</option>
            <option value="0">Yo‘q</option>
          </Select>
        </Field>
        <div className="col-span-2 flex gap-6">
          <Check label="Zaxirada (reserved)" checked={f.reserved} onChange={(v) => set('reserved', v)} />
          <Check label="Nosoz (faulty)" checked={f.faulty} onChange={(v) => set('faulty', v)} />
        </div>
        <Field label="Izoh" className="col-span-2">
          <Input value={f.notes} onChange={(e) => set('notes', e.target.value)} />
        </Field>
      </div>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}
