import { useCallback, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { get, qs } from '@/lib/api'
import { deviceTypeLabel, useT } from '@/lib/i18n'
import { statusColor } from '@/lib/format'
import { useApp } from '@/lib/store'
import { kindLabel, mergeEdges, radialLayout, type Topo, type TopoEdge } from '@/lib/topology'
import { Card, Check, Empty, Notice, PageHeader, Spinner } from '@/components/ui'
import { Chart, useChartColors } from '@/components/Chart'

const infra = new Set(['switch', 'router', 'firewall', 'access_point'])

export default function TopologyPage() {
  const t = useT()
  const c = useChartColors()
  const openDevice = useApp((s) => s.openDevice)
  const [sim, setSim] = useState(false)
  const [isolated, setIsolated] = useState(true)
  const [infraOnly, setInfraOnly] = useState(false)
  const { data } = useQuery({ queryKey: ['topology', sim], queryFn: () => get<Topo>('/topology' + qs({ simulated: sim ? 'yes' : '' })), refetchInterval: 60_000 })

  const edges = useMemo(() => (data ? mergeEdges(data) : []), [data])

  const option = useMemo(() => {
    if (!data) return null
    const linked = new Set<number>()
    edges.forEach((e) => {
      linked.add(e.source)
      linked.add(e.target)
    })
    const nodes = data.nodes.filter((n) => (isolated || linked.has(n.id)) && (!infraOnly || infra.has(n.type)))
    const ids = new Set(nodes.map((n) => n.id))
    const big = nodes.length > 400
    // force layout freezes the browser on large graphs; use a precomputed switch-hierarchy layout instead
    const pos = big ? radialLayout(nodes.map((n) => n.id), edges) : null
    return {
      tooltip: {
        formatter: (p: any) => {
          if (p.dataType === 'edge') {
            const e = p.data as TopoEdge
            const parts = [e.point, e.port, e.vlan ? 'VLAN ' + e.vlan : null, e.link ? 'link: ' + e.link : null, e.kind ? 'manba: ' + kindLabel[e.kind] : null]
            return parts.filter(Boolean).join(' · ')
          }
          return `<b>${p.data.name}</b><br/>${deviceTypeLabel[p.data.type] ?? p.data.type} · ${p.data.ip ?? ''}<br/>${p.data.status}${p.data.sim ? ' · SIMULYATSIYA' : ''}`
        },
      },
      series: [
        {
          type: 'graph',
          layout: big ? 'none' : 'force',
          roam: true,
          draggable: !big,
          animation: !big,
          force: { repulsion: 160, edgeLength: [40, 120], gravity: 0.08, layoutAnimation: true },
          label: { show: !big, position: 'right', color: c.text, fontSize: 10, formatter: '{b}' },
          lineStyle: { color: c.line, width: 1.2, opacity: 0.9 },
          emphasis: { focus: 'adjacency', lineStyle: { width: 2.5 } },
          data: nodes.map((n) => ({
            id: String(n.id),
            name: n.name,
            type: n.type,
            ip: n.ip,
            status: n.status,
            sim: n.sim,
            ...(pos ? pos.get(n.id) : {}),
            symbol: infra.has(n.type) ? 'roundRect' : 'circle',
            symbolSize: infra.has(n.type) ? (big ? 8 : 18) : big ? 5 : 10,
            itemStyle: { color: statusColor[n.status], borderColor: n.sim ? '#a855f7' : 'transparent', borderWidth: n.sim ? 2 : 0 },
          })),
          edges: edges
            .filter((e) => ids.has(e.source) && ids.has(e.target))
            .map((e) => ({
              ...e,
              source: String(e.source),
              target: String(e.target),
              lineStyle: {
                // port state from a network point wins; otherwise the line shows how the link was learned
                color: e.link === 'up' ? '#42D6A088' : e.link ? '#FFB454' : e.kind === 'manual' ? '#60a5fa' : c.line,
                type: e.link ? (e.link === 'up' ? 'solid' : 'dashed') : e.kind === 'fdb' ? 'dashed' : 'solid',
              },
            })),
        },
      ],
    }
  }, [data, edges, isolated, infraOnly, c])

  const counts = useMemo(() => {
    const k = { manual: 0, lldp: 0, fdb: 0, point: 0 }
    for (const e of edges) {
      if (e.kind) k[e.kind]++
      if (e.point) k.point++
    }
    return k
  }, [edges])

  const onClick = useCallback(
    (p: any) => {
      if (p.dataType === 'node') openDevice(Number(p.data.id))
    },
    [openDevice],
  )

  return (
    <div className="space-y-4">
      <PageHeader
        title={t('nav_topology')}
        subtitle="Tugunni bosing — qurilma paneli ochiladi. G‘ildirak bilan kattalashtirish, sichqoncha bilan surish."
        actions={
          <>
            <Check label="Faqat tarmoq qurilmalari" checked={infraOnly} onChange={setInfraOnly} />
            <Check label="Bog‘lanmagan tarmoq qurilmalari" checked={isolated} onChange={setIsolated} />
            <Check label="Simulyatsiyani ham ko‘rsatish" checked={sim} onChange={setSim} />
          </>
        }
      />
      {data && <Notice>{data.note}</Notice>}
      {data && edges.length > 0 && (
        <div className="flex flex-wrap gap-x-5 gap-y-1 text-xs text-muted" data-testid="topology-legend">
          <span>Jami ulanish: <b className="text-fg">{edges.length}</b></span>
          <span>Network point: {counts.point}</span>
          <span><span className="inline-block w-4 border-t-2 border-[#60a5fa] align-middle mr-1" />Qo‘lda: {counts.manual}</span>
          <span><span className="inline-block w-4 border-t-2 border-muted align-middle mr-1" />LLDP: {counts.lldp}</span>
          <span><span className="inline-block w-4 border-t-2 border-dashed border-muted align-middle mr-1" />MAC jadvali: {counts.fdb}</span>
          <span><span className="inline-block w-4 border-t-2 border-[#42D6A0] align-middle mr-1" />port up · <span className="inline-block w-4 border-t-2 border-dashed border-[#FFB454] align-middle mx-1" />port down</span>
        </div>
      )}
      <Card bodyClass="p-0">
        {!data || !option ? (
          <Spinner />
        ) : data.nodes.length === 0 ? (
          <Empty text="Topologiya uchun ma’lumot yo‘q: switchlarni SNMP bilan kuzatishga qo‘ying va Boshqaruv → Topologiya → Hozir tekshirish ni bosing yoki network point’larda “switch porti ↔ ulangan qurilma” bog‘lanishini kiriting." />
        ) : (
          <Chart option={option} height={640} onClick={onClick} />
        )}
      </Card>
    </div>
  )
}
