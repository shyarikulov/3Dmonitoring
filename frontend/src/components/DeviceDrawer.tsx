import { useMemo, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, MapPinOff, Trash2 } from 'lucide-react'
import { del, get, put, qs, errorText } from '@/lib/api'
import { deviceTypeLabel } from '@/lib/i18n'
import { ago, fmtTime, num, uptime, statusColor } from '@/lib/format'
import { can, useApp } from '@/lib/store'
import type { Alert, Device, EventRow, Paged } from '@/lib/types'
import { Badge, Button, Drawer, KV, Notice, Select, SeverityBadge, SimBadge, Spinner, StatusBadge, Tabs } from './ui'
import { Chart, baseOption, useChartColors } from './Chart'
import { DeviceForm } from './DeviceForm'
import { ConnectionPath, SectorEditor, SwitchPorts, UplinkEditor } from './Connectivity'

type Pt = { t: string; avg: number | null; max: number | null }

export function DeviceDrawer() {
  const id = useApp((s) => s.selectedDevice)
  const open = useApp((s) => s.openDevice)
  return (
    <Drawer open={id != null} onClose={() => open(null)} title="Qurilma" width="max-w-2xl">
      {id != null && <DeviceDetail id={id} />}
    </Drawer>
  )
}

function DeviceDetail({ id }: { id: number }) {
  const me = useApp((s) => s.me)
  const toast = useApp((s) => s.toast)
  const close = useApp((s) => s.openDevice)
  const qc = useQueryClient()
  const [tab, setTab] = useState<'conn' | 'metrics' | 'ifaces' | 'events' | 'alerts'>('conn')
  const [range, setRange] = useState('24h')
  const [edit, setEdit] = useState(false)
  const { data: d, isLoading } = useQuery({ queryKey: ['device', id], queryFn: () => get<Device>(`/devices/${id}`), refetchInterval: 15_000 })

  const names = useMemo(() => {
    const n = ['up', 'rtt_ms', 'packet_loss', 'cpu', 'mem']
    d?.tcp_ports.forEach((p) => {
      n.push(`tcp_${p}`)
      if ([25, 465, 587].includes(p)) n.push(`smtp_response_ms_${p}`, `smtp_cert_days_${p}`)
    })
    return n.slice(0, 10)
  }, [d?.tcp_ports])
  const { data: m } = useQuery({
    queryKey: ['device', id, 'metrics', range, names],
    queryFn: () => get<{ bucket: string; series: Record<string, Pt[]> }>(`/devices/${id}/metrics` + qs({ range, names: names.join(',') })),
    enabled: !!d && tab === 'metrics',
    refetchInterval: 30_000,
  })
  const { data: ifaces } = useQuery({
    queryKey: ['interfaces', id],
    queryFn: () => get<any[]>(`/devices/${id}/interfaces`),
    enabled: tab === 'ifaces',
  })
  const { data: events } = useQuery({ queryKey: ['device', id, 'events'], queryFn: () => get<EventRow[]>(`/devices/${id}/events`), enabled: tab === 'events' })
  const { data: alerts } = useQuery({
    queryKey: ['alerts', 'device', id],
    queryFn: () => get<Paged<Alert>>(`/alerts?status=all&device_id=${id}&limit=50`),
    enabled: tab === 'alerts',
  })
  const c = useChartColors()

  if (isLoading || !d) return <Spinner />

  const line = (keys: { k: string; label: string; color: string }[], unit: string, max?: number) => ({
    ...baseOption(c),
    xAxis: { ...baseOption(c).xAxis, type: 'time' },
    yAxis: { ...baseOption(c).yAxis, type: 'value', max, axisLabel: { color: c.text, formatter: `{value}${unit}` } },
    series: keys.map((s) => ({
      name: s.label,
      type: 'line',
      showSymbol: false,
      smooth: true,
      lineStyle: { width: 1.5, color: s.color },
      itemStyle: { color: s.color },
      areaStyle: { opacity: 0.08, color: s.color },
      data: (m?.series[s.k] ?? []).map((p) => [p.t, p.avg == null ? null : s.k === 'up' ? +(p.avg * 100).toFixed(1) : +p.avg.toFixed(2)]),
    })),
  })

  const unplace = async () => {
    try {
      await put(`/devices/${id}/position`, { floor_id: null })
      qc.invalidateQueries({ queryKey: ['device'] })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Joylashuv olib tashlandi')
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }
  const remove = async () => {
    if (!confirm(`"${d.name}" qurilmasini o‘chirasizmi? Bu amalni qaytarib bo‘lmaydi.`)) return
    try {
      await del(`/devices/${id}`)
      qc.invalidateQueries({ queryKey: ['devices'] })
      qc.invalidateQueries({ queryKey: ['scene'] })
      toast('Qurilma o‘chirildi')
      close(null)
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }

  const hasMetric = (k: string) => (m?.series[k]?.length ?? 0) > 0

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="truncate text-base font-semibold">{d.name}</h2>
            <StatusBadge status={d.status} />
            <SimBadge show={d.is_simulated} />
            {d.approval !== 'approved' && <Badge color="#FFB454">{d.approval}</Badge>}
          </div>
          <div className="mt-0.5 text-[12px] text-muted">
            {deviceTypeLabel[d.type] ?? d.type} · {d.ip ?? 'IP yo‘q'} {d.mac && `· ${d.mac}`}
          </div>
        </div>
        <div className="flex shrink-0 gap-1">
          {can(me, 'operator') && (
            <Button size="sm" onClick={() => setEdit(true)}>
              <Pencil className="h-3.5 w-3.5" /> Tahrirlash
            </Button>
          )}
          {can(me, 'operator') && d.floor_id && (
            <Button size="sm" variant="ghost" onClick={unplace} title="Joylashuvni olib tashlash">
              <MapPinOff className="h-3.5 w-3.5" />
            </Button>
          )}
          {can(me, 'admin') && (
            <Button size="sm" variant="ghost" onClick={remove} title="O‘chirish">
              <Trash2 className="h-3.5 w-3.5 text-red-500" />
            </Button>
          )}
        </div>
      </div>

      {d.is_simulated && <Notice>Bu qurilma SNMP simulyatoridan olinadi — real uskuna emas. Uning ko‘rsatkichlari faqat sinov va yuklama testi uchun.</Notice>}
      {!d.monitoring_enabled && <Notice tone="warn">Monitoring o‘chirilgan — ko‘rsatilgan qiymatlar jonli emas.</Notice>}

      <div className="grid grid-cols-2 gap-x-6 rounded-lg border border-line p-3">
        <div>
          <KV k="Joylashuv" v={d.building_name ? `${d.building_name} / ${d.floor_name ?? ''}${d.room_number ? ' / ' + d.room_number : ''}` : 'Joylashtirilmagan'} />
          <KV k="Oxirgi faollik" v={d.last_seen ? `${ago(d.last_seen)}` : '—'} />
          <KV k="Javob vaqti" v={num(d.last_rtt_ms, 1, ' ms')} />
          <KV k="Packet loss" v={num(d.last_loss, 0, '%')} />
          <KV k="Uptime" v={uptime(d.uptime_sec)} />
        </div>
        <div>
          <KV k="CPU" v={num(d.cpu, 0, '%')} />
          <KV k="RAM" v={num(d.mem, 0, '%')} />
          <KV k="Vendor / model" v={[d.vendor, d.model].filter(Boolean).join(' ') || '—'} />
          <KV k="Tekshiruvlar" v={[d.monitor_icmp && 'ICMP', d.monitor_snmp && `SNMP:${d.snmp_port}`, ...d.tcp_ports.map((p) => `TCP:${p}`)].filter(Boolean).join(', ') || '—'} />
          <KV k="Interval" v={`${d.poll_interval_sec} s · ${d.criticality}`} />
        </div>
      </div>
      {d.sys_descr && <div className="rounded-md bg-panel2 px-3 py-2 font-mono text-[11px] text-muted">{d.sys_descr}</div>}

      <Tabs
        value={tab}
        onChange={setTab}
        items={[
          { id: 'conn', label: 'Ulanish va joy' },
          { id: 'metrics', label: 'Metrikalar' },
          { id: 'ifaces', label: 'Interfeyslar' },
          { id: 'events', label: 'Syslog / trap' },
          { id: 'alerts', label: 'Hodisalar' },
        ]}
      />

      {tab === 'conn' && (
        <div className="space-y-4">
          <section>
            <div className="label">Fizik ulanish zanjiri (qurilma → switch porti → … → core)</div>
            <ConnectionPath id={d.id} />
          </section>
          <UplinkEditor device={d} />
          {['switch', 'router', 'firewall'].includes(d.type) && (
            <section>
              <div className="label">Portlar paneli</div>
              <SwitchPorts id={d.id} />
            </section>
          )}
          {['ip_camera', 'access_point'].includes(d.type) && (
            <section>
              <div className="label">{d.type === 'ip_camera' ? 'Kamera ko‘rish sektori' : 'Wi-Fi qamrovi'}</div>
              <SectorEditor device={d} />
            </section>
          )}
          <div className="grid grid-cols-2 gap-x-6 rounded-lg border border-line p-3">
            <KV k="MAC manbasi" v={d.mac ? ({ manual: 'qo‘lda', arp: 'ARP jadvalidan', zabbix: 'Zabbix inventari', discovery: 'discovery' } as Record<string, string>)[d.mac_source ?? ''] ?? '—' : 'MAC noma’lum'} />
            <KV k="Monitoring manbasi" v={{ native: 'o‘z poller (ICMP/SNMP/TCP)', zabbix: 'Zabbix', both: 'o‘z poller + Zabbix triggerlari' }[d.monitor_source]} />
          </div>
        </div>
      )}

      {tab === 'metrics' && (
        <div className="space-y-3">
          <div className="flex justify-end">
            <Select value={range} onChange={(e) => setRange(e.target.value)} className="!w-32">
              <option value="1h">1 soat</option>
              <option value="6h">6 soat</option>
              <option value="24h">24 soat</option>
              <option value="7d">7 kun</option>
              <option value="30d">30 kun</option>
              <option value="365d">1 yil</option>
            </Select>
          </div>
          {!m ? (
            <Spinner />
          ) : Object.keys(m.series).length === 0 ? (
            <Notice>Bu davr uchun o‘lchangan metrika yo‘q. Monitoring yangi yoqilgan bo‘lsa, birinchi natijalar 1–2 polling davridan keyin chiqadi.</Notice>
          ) : (
            <>
              <Chart height={180} option={line([{ k: 'up', label: 'Mavjudlik %', color: statusColor.online }], '%', 100)} />
              {(hasMetric('rtt_ms') || hasMetric('packet_loss')) && (
                <Chart
                  height={180}
                  option={line(
                    [
                      { k: 'rtt_ms', label: 'RTT ms', color: '#8B9CFF' },
                      { k: 'packet_loss', label: 'Loss %', color: '#FF5D62' },
                    ],
                    '',
                  )}
                />
              )}
              {(hasMetric('cpu') || hasMetric('mem')) && (
                <Chart
                  height={180}
                  option={line(
                    [
                      { k: 'cpu', label: 'CPU %', color: '#FFB454' },
                      { k: 'mem', label: 'RAM %', color: '#a855f7' },
                    ],
                    '%',
                    100,
                  )}
                />
              )}
              {names.filter((n) => n.startsWith('smtp_cert_days') && hasMetric(n)).map((n) => (
                <Chart key={n} height={160} option={line([{ k: n, label: 'TLS sertifikat (kun)', color: '#14b8a6' }], '')} />
              ))}
            </>
          )}
        </div>
      )}

      {tab === 'ifaces' &&
        (!ifaces ? (
          <Spinner />
        ) : ifaces.length === 0 ? (
          <Notice>Interfeys ma’lumoti yo‘q (SNMP monitoring yoqilmagan yoki qurilma javob bermagan).</Notice>
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-line">
                <th className="th">#</th>
                <th className="th">Port</th>
                <th className="th">Holat</th>
                <th className="th">Tezlik</th>
                <th className="th">Xatolar</th>
                <th className="th">Network point</th>
              </tr>
            </thead>
            <tbody>
              {ifaces.map((i) => (
                <tr key={i.if_index} className="border-b border-line/50">
                  <td className="td tabular-nums text-muted">{i.if_index}</td>
                  <td className="td">{i.name}</td>
                  <td className="td">
                    <Badge color={i.oper_status === 'up' ? '#42D6A0' : i.admin_status === 'down' ? '#64748b' : '#FFB454'}>
                      {i.oper_status ?? '—'}
                      {i.admin_status === 'down' ? ' (admin down)' : ''}
                    </Badge>
                  </td>
                  <td className="td tabular-nums">{i.speed_mbps ? `${i.speed_mbps} Mb/s` : '—'}</td>
                  <td className="td tabular-nums">{(i.in_errors ?? 0) + (i.out_errors ?? 0)}</td>
                  <td className="td">{i.point_number ?? '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ))}

      {tab === 'events' &&
        (!events ? (
          <Spinner />
        ) : events.length === 0 ? (
          <Notice>Bu qurilmadan syslog yoki SNMP trap qabul qilinmagan.</Notice>
        ) : (
          <div className="space-y-1">
            {events.map((e, i) => (
              <div key={i} className="rounded border border-line/60 px-2 py-1.5">
                <div className="flex justify-between text-[11px] text-muted">
                  <span>
                    {e.kind} · sev {e.severity ?? '—'} {e.source === 'simulated' && '· SIM'}
                  </span>
                  <span>{fmtTime(e.time)}</span>
                </div>
                <div className="break-all font-mono text-[11px]">{e.message}</div>
              </div>
            ))}
          </div>
        ))}

      {tab === 'alerts' &&
        (!alerts ? (
          <Spinner />
        ) : alerts.items.length === 0 ? (
          <Notice>Bu qurilma bo‘yicha hodisa qayd etilmagan.</Notice>
        ) : (
          <div className="space-y-1">
            {alerts.items.map((a) => (
              <div key={a.id} className="flex items-center justify-between gap-2 rounded border border-line/60 px-2 py-1.5">
                <div className="flex min-w-0 items-center gap-2">
                  <SeverityBadge s={a.severity} />
                  <span className="truncate">{a.title}</span>
                </div>
                <span className="shrink-0 text-[11px] text-muted">
                  {a.status} · {fmtTime(a.first_at)}
                </span>
              </div>
            ))}
          </div>
        ))}

      <DeviceForm open={edit} onClose={() => setEdit(false)} device={d} />
    </div>
  )
}
