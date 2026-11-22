import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { get, qs } from '@/lib/api'
import { deviceTypeLabel, useT } from '@/lib/i18n'
import { num, occupancyColor, severityColor, statusColor } from '@/lib/format'
import { heartbeatText } from '@/lib/health'
import type { CountRow, Occupancy, Severity } from '@/lib/types'
import { Card, ErrorBox, Notice, PageHeader, Select, Spinner, Stat } from '@/components/ui'
import { Chart, baseOption, useChartColors } from '@/components/Chart'

interface OverviewData {
  devices: { total: number; online: number; offline: number; degraded: number; unknown: number; unmonitored: number; simulated: number; unplaced: number; avg_rtt_ms: number | null }
  by_type: CountRow[]
  by_floor: CountRow[]
  alerts_by_severity: CountRow[]
  network_points: CountRow[]
  pending_approval: number
  switch_ports: { total: number; up: number }
}

export default function Overview() {
  const t = useT()
  const nav = useNavigate()
  const c = useChartColors()
  const [sim, setSim] = useState<'' | 'yes' | 'no'>('')
  const { data, error } = useQuery({
    queryKey: ['overview', sim],
    queryFn: () => get<OverviewData>('/overview' + qs({ simulated: sim })),
    refetchInterval: 15_000,
  })
  const { data: sys } = useQuery({ queryKey: ['system'], queryFn: () => get<any>('/system'), refetchInterval: 10_000 })

  if (error) return <ErrorBox error={error} />
  if (!data) return <Spinner />
  const d = data.devices
  const openAlerts = data.alerts_by_severity.reduce((s, r) => s + r.total, 0)

  const statusPie = {
    tooltip: { trigger: 'item' },
    series: [
      {
        type: 'pie',
        radius: ['55%', '80%'],
        label: { show: false },
        data: (['online', 'degraded', 'offline', 'unknown', 'unmonitored'] as const).map((s) => ({
          name: t(`st_${s}`),
          value: d[s],
          itemStyle: { color: statusColor[s] },
        })),
      },
    ],
  }
  const typeBar = {
    ...baseOption(c),
    grid: { left: 110, right: 20, top: 10, bottom: 20 },
    tooltip: { trigger: 'axis' },
    xAxis: { ...baseOption(c).xAxis, type: 'value' },
    yAxis: { ...baseOption(c).yAxis, type: 'category', data: data.by_type.map((r) => deviceTypeLabel[r.key] ?? r.key).reverse() },
    series: [
      { name: 'Ishlayapti', type: 'bar', stack: 'a', data: data.by_type.map((r) => r.up).reverse(), itemStyle: { color: statusColor.online } },
      { name: 'Boshqa', type: 'bar', stack: 'a', data: data.by_type.map((r) => r.total - r.up).reverse(), itemStyle: { color: '#475569' } },
    ],
  }
  const occPie = {
    tooltip: { trigger: 'item' },
    series: [
      {
        type: 'pie',
        radius: ['55%', '80%'],
        label: { show: false },
        data: data.network_points.map((r) => ({ name: t(`occ_${r.key as Occupancy}`), value: r.total, itemStyle: { color: occupancyColor[r.key as Occupancy] } })),
      },
    ],
  }
  const w = sys?.worker

  return (
    <div className="space-y-4">
      <PageHeader
        title={t('nav_overview')}
        subtitle="Barcha raqamlar monitoring bazasidagi haqiqiy holatdan olinadi; simulyatsiya alohida belgilanadi."
        actions={
          <Select value={sim} onChange={(e) => setSim(e.target.value as typeof sim)} className="!w-64">
            <option value="">{t('data_source')}: {t('all')}</option>
            <option value="no">{t('only_real')}</option>
            <option value="yes">{t('only_sim')}</option>
          </Select>
        }
      />
      {d.simulated > 0 && sim !== 'no' && (
        <Notice>
          Hisobda <b>{d.simulated}</b> ta SIMULYATSIYA qurilmasi bor (SNMP simulyatori, yuklama testi uchun). Faqat real qurilmalarni ko‘rish uchun yuqoridagi filtrdan foydalaning.
        </Notice>
      )}
      <div className="grid grid-cols-2 gap-3 md:grid-cols-4 xl:grid-cols-8">
        <Stat label="Jami qurilma" value={d.total} onClick={() => nav('/devices')} />
        <Stat label={t('st_online')} value={d.online} color={statusColor.online} onClick={() => nav('/devices?status=online')} />
        <Stat label={t('st_offline')} value={d.offline} color={statusColor.offline} onClick={() => nav('/devices?status=offline')} />
        <Stat label={t('st_degraded')} value={d.degraded} color={statusColor.degraded} onClick={() => nav('/devices?status=degraded')} />
        <Stat label={t('st_unmonitored')} value={d.unmonitored} hint={`${d.unknown} noma’lum`} onClick={() => nav('/devices?status=unmonitored')} />
        <Stat label="Ochiq hodisalar" value={openAlerts} color={openAlerts ? severityColor.high : undefined} onClick={() => nav('/alerts')} />
        <Stat label="O‘rtacha RTT" value={num(d.avg_rtt_ms, 1, ' ms')} />
        <Stat label="Tasdiq kutmoqda" value={data.pending_approval} hint="discovery" onClick={() => nav('/admin?tab=discovery')} />
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card title="Qurilmalar holati">
          {d.total === 0 ? <Notice>Hali qurilma qo‘shilmagan. “Qurilmalar” bo‘limidan qo‘shing yoki discovery ishga tushiring.</Notice> : <Chart option={statusPie} height={220} />}
        </Card>
        <Card title="Turlar bo‘yicha" className="lg:col-span-2">
          {data.by_type.length ? <Chart option={typeBar} height={220} /> : <Notice>Ma’lumot yo‘q</Notice>}
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card title="Network point bandligi">
          {data.network_points.length ? <Chart option={occPie} height={200} /> : <Notice>Network point kiritilmagan.</Notice>}
          <div className="mt-2 text-[12px] text-muted">
            Switch portlari: {data.switch_ports.up} / {data.switch_ports.total} ulangan (SNMP ifOperStatus)
          </div>
        </Card>
        <Card title="Ochiq hodisalar darajasi">
          <div className="space-y-2">
            {(['critical', 'high', 'medium', 'low', 'info'] as Severity[]).map((s) => {
              const n = data.alerts_by_severity.find((r) => r.key === s)?.total ?? 0
              return (
                <button key={s} onClick={() => nav(`/alerts?severity=${s}`)} className="flex w-full items-center gap-2 text-left">
                  <span className="w-20 text-muted">{t(`sev_${s}`)}</span>
                  <div className="h-2 flex-1 overflow-hidden rounded bg-panel2">
                    <div className="h-full" style={{ width: `${openAlerts ? (n / openAlerts) * 100 : 0}%`, background: severityColor[s] }} />
                  </div>
                  <span className="w-10 text-right tabular-nums">{n}</span>
                </button>
              )
            })}
          </div>
        </Card>
        <Card title="Monitoring tizimining o‘zi">
          {!w ? (
            <Notice tone="warn">
              Monitoring worker hisobot bermayapti — qurilmalar holati yangilanmayapti va xabarlar yuborilmayapti. Rejalashtiruvchi: {heartbeatText(sys?.heartbeats?.engine)}. Worker konteynerini tekshiring.
            </Notice>
          ) : (
            <div className="grid grid-cols-2 gap-2 text-[12px]">
              <div className="text-muted">Nishonlar</div>
              <div className="text-right tabular-nums">{w.targets}</div>
              <div className="text-muted">Poll/s</div>
              <div className="text-right tabular-nums">{num(w.polls_per_sec, 1)}</div>
              <div className="text-muted">O‘rtacha poll</div>
              <div className="text-right tabular-nums">{num(w.avg_poll_ms, 0, ' ms')}</div>
              <div className="text-muted">Navbat</div>
              <div className="text-right tabular-nums">
                {w.queue_len} / {w.queue_cap}
              </div>
              <div className="text-muted">Navbat to‘lgani sababli o‘tkazilgan</div>
              <div className="text-right tabular-nums">{w.skipped_queue_full}</div>
              <div className="text-muted">WebSocket mijozlar</div>
              <div className="text-right tabular-nums">{sys.ws_clients}</div>
            </div>
          )}
        </Card>
      </div>

      <Card title="Qavatlar bo‘yicha qurilmalar" bodyClass="p-0">
        <table className="w-full">
          <thead>
            <tr className="border-b border-line">
              <th className="th">Bino / qavat</th>
              <th className="th text-right">Jami</th>
              <th className="th text-right">Ishlayapti</th>
              <th className="th w-1/3">Ulush</th>
            </tr>
          </thead>
          <tbody>
            {data.by_floor.map((r) => (
              <tr key={r.key} className="border-b border-line/50">
                <td className="td">{r.key}</td>
                <td className="td text-right tabular-nums">{r.total}</td>
                <td className="td text-right tabular-nums">{r.up}</td>
                <td className="td">
                  <div className="h-1.5 overflow-hidden rounded bg-panel2">
                    <div className="h-full bg-emerald-500" style={{ width: `${r.total ? (r.up / r.total) * 100 : 0}%` }} />
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
    </div>
  )
}
