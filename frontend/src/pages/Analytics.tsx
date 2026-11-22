import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { get, qs } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { num, severityColor, statusColor } from '@/lib/format'
import { useApp } from '@/lib/store'
import type { Severity } from '@/lib/types'
import { Card, Empty, Notice, PageHeader, Select, SimBadge, Spinner } from '@/components/ui'
import { Chart, baseOption, useChartColors } from '@/components/Chart'

interface A {
  bucket: string
  source: string
  availability: { t: string; v: number | null }[]
  rtt: { t: string; v: number | null }[]
  incidents: { t: string; severity: Severity; n: number }[]
  top_devices: { device_id: number; name: string | null; alerts: number; occurrences: number }[]
  vlans: { vlan: number | null; total: number; used: number }[]
}

export default function AnalyticsPage() {
  const t = useT()
  const c = useChartColors()
  const openDevice = useApp((s) => s.openDevice)
  const [range, setRange] = useState('24h')
  const [source, setSource] = useState<'real' | 'simulated'>('real')
  const { data } = useQuery({ queryKey: ['analytics', range, source], queryFn: () => get<A>('/analytics' + qs({ range, source })), refetchInterval: 60_000 })

  const line = (pts: { t: string; v: number | null }[], name: string, color: string, unit: string, max?: number) => ({
    ...baseOption(c),
    xAxis: { ...baseOption(c).xAxis, type: 'time' },
    yAxis: { ...baseOption(c).yAxis, type: 'value', max, axisLabel: { color: c.text, formatter: `{value}${unit}` } },
    series: [{ name, type: 'line', showSymbol: false, smooth: true, lineStyle: { color, width: 1.6 }, itemStyle: { color }, areaStyle: { color, opacity: 0.1 }, data: pts.map((p) => [p.t, p.v == null ? null : +p.v.toFixed(2)]) }],
  })
  const incidents = () => {
    const times = [...new Set(data!.incidents.map((i) => i.t))].sort()
    const sevs: Severity[] = ['critical', 'high', 'medium', 'low', 'info']
    return {
      ...baseOption(c),
      xAxis: { ...baseOption(c).xAxis, type: 'category', data: times.map((x) => new Date(x).toLocaleString()) },
      yAxis: { ...baseOption(c).yAxis, type: 'value', minInterval: 1 },
      series: sevs.map((s) => ({
        name: t(`sev_${s}`),
        type: 'bar',
        stack: 'a',
        itemStyle: { color: severityColor[s] },
        data: times.map((x) => data!.incidents.find((i) => i.t === x && i.severity === s)?.n ?? 0),
      })),
    }
  }
  return (
    <div className="space-y-4">
      <PageHeader
        title={t('nav_analytics')}
        subtitle="Tarixiy ko‘rsatkichlar TimescaleDB time_bucket orqali agregatsiya qilinadi."
        actions={
          <>
            <Select className="!w-32" value={range} onChange={(e) => setRange(e.target.value)}>
              <option value="1h">1 soat</option>
              <option value="24h">Kunlik</option>
              <option value="7d">Haftalik</option>
              <option value="30d">Oylik</option>
              <option value="365d">Yillik</option>
            </Select>
            <Select className="!w-44" value={source} onChange={(e) => setSource(e.target.value as 'real' | 'simulated')}>
              <option value="real">Real ma’lumot</option>
              <option value="simulated">Simulyatsiya</option>
            </Select>
          </>
        }
      />
      {source === 'simulated' && (
        <Notice>
          <SimBadge /> Quyidagi grafiklar SNMP simulyatori ma’lumotlari — real infratuzilmani aks ettirmaydi.
        </Notice>
      )}
      {!data ? (
        <Spinner />
      ) : (
        <>
          <div className="grid gap-4 lg:grid-cols-2">
            <Card title={`Qurilmalar mavjudligi, % (oraliq: ${data.bucket})`}>
              {data.availability.length ? <Chart option={line(data.availability, 'Mavjudlik', statusColor.online, '%', 100)} /> : <Empty text="Bu davrda o‘lchov yo‘q" />}
            </Card>
            <Card title="O‘rtacha javob vaqti (RTT), ms">
              {data.rtt.length ? <Chart option={line(data.rtt, 'RTT', '#8B9CFF', ' ms')} /> : <Empty text="ICMP o‘lchovi yo‘q" />}
            </Card>
          </div>
          <Card title="Hodisalar dinamikasi">{data.incidents.length ? <Chart option={incidents()} height={260} /> : <Empty text="Bu davrda hodisa yo‘q" />}</Card>
          <div className="grid gap-4 lg:grid-cols-2">
            <Card title="Eng ko‘p muammo bergan qurilmalar" bodyClass="p-0">
              {data.top_devices.length === 0 ? (
                <Empty />
              ) : (
                <table className="w-full">
                  <thead>
                    <tr className="border-b border-line">
                      <th className="th">Qurilma</th>
                      <th className="th text-right">Hodisalar</th>
                      <th className="th text-right">Takrorlar</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.top_devices.map((d) => (
                      <tr key={d.device_id} className="cursor-pointer border-b border-line/50 hover:bg-panel2" onClick={() => openDevice(d.device_id)}>
                        <td className="td">{d.name}</td>
                        <td className="td text-right tabular-nums">{d.alerts}</td>
                        <td className="td text-right tabular-nums">{d.occurrences}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </Card>
            <Card title="VLAN bo‘yicha network point bandligi" bodyClass="p-0">
              {data.vlans.length === 0 ? (
                <Empty text="Network point’larda VLAN kiritilmagan" />
              ) : (
                <table className="w-full">
                  <thead>
                    <tr className="border-b border-line">
                      <th className="th">VLAN</th>
                      <th className="th text-right">Nuqtalar</th>
                      <th className="th text-right">Band</th>
                      <th className="th">Bandlik</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.vlans.map((v) => (
                      <tr key={v.vlan ?? 0} className="border-b border-line/50">
                        <td className="td">{v.vlan}</td>
                        <td className="td text-right tabular-nums">{v.total}</td>
                        <td className="td text-right tabular-nums">{v.used}</td>
                        <td className="td w-40">
                          <div className="h-1.5 overflow-hidden rounded bg-panel2">
                            <div className="h-full bg-accent" style={{ width: `${(v.used / Math.max(1, v.total)) * 100}%` }} />
                          </div>
                          <span className="text-[11px] text-muted">{num((v.used / Math.max(1, v.total)) * 100, 0, '%')}</span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </Card>
          </div>
        </>
      )}
    </div>
  )
}
