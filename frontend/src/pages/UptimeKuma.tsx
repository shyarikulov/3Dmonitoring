import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, Plug, RefreshCw, Search, Settings2, ShieldAlert } from 'lucide-react'
import { del, get, post, qs, errorText } from '@/lib/api'
import { ago, fmtTime } from '@/lib/format'
import { can, useApp } from '@/lib/store'
import { Badge, Button, Card, Check, Drawer, Empty, ErrorBox, Field, Input, KV, Modal, Notice, PageHeader, SimBadge, Spinner, Stat, Tabs } from '@/components/ui'
import { Chart, baseOption, useChartColors } from '@/components/Chart'

export interface KumaMonitor {
  id: number
  integration_id: number
  integration: string
  sim: boolean
  name: string
  type: string
  target: string | null
  status: 0 | 1 | 2 | 3
  response_ms: number | null
  cert_days: number | null
  cert_valid: boolean | null
  device_id: number | null
  device_name: string | null
  last_change: string
  updated_at: string
  uptime_24h: number | null
  uptime_7d: number | null
  avg_ms_24h: number | null
  stale: boolean
  last_ok_at: string | null
}
interface KumaIntegration {
  id: number
  name: string
  url: string
  enabled: boolean
  sim: boolean
  last_sync_at: string | null
  last_ok_at: string | null
  last_error: string | null
  monitors: number
  linked: number
  interval_sec: number
}
interface KumaSummary {
  summary: { total: number; up: number; down: number; pending: number; maintenance: number; avg_ms: number | null; cert_soon: number; uptime_24h: number | null }
  integrations: KumaIntegration[]
}

/** Uptime Kuma states (0 down, 1 up, 2 pending, 3 maintenance) with the design-system colours. */
export const kumaStatus: Record<number, { label: string; color: string }> = {
  0: { label: 'Ishlamayapti', color: '#FF5D62' },
  1: { label: 'Ishlayapti', color: '#42D6A0' },
  2: { label: 'Kutilmoqda', color: '#FFB454' },
  3: { label: 'Texnik xizmat', color: '#8B9CFF' },
}

export const pct = (v: number | null | undefined, digits = 2) => (v == null ? '—' : `${(v * 100).toFixed(digits)}%`)
/** Uptime colour: ≥ 99.9 % green, ≥ 99 % amber, below red. */
export const uptimeColor = (v: number | null | undefined) => (v == null ? '#7C8799' : v >= 0.999 ? '#42D6A0' : v >= 0.99 ? '#FFB454' : '#FF5D62')

type Filter = 'all' | '0' | '1' | '2' | '3'

export default function UptimeKumaPage() {
  const me = useApp((s) => s.me)
  const toast = useApp((s) => s.toast)
  const openDevice = useApp((s) => s.openDevice)
  const [filter, setFilter] = useState<Filter>('all')
  const [q, setQ] = useState('')
  const [sel, setSel] = useState<KumaMonitor | null>(null)
  const [connect, setConnect] = useState(false)
  const { data: sum } = useQuery({ queryKey: ['kuma', 'summary'], queryFn: () => get<KumaSummary>('/kuma/summary'), refetchInterval: 15_000 })
  const { data: monitors } = useQuery({
    queryKey: ['kuma', 'monitors', filter, q],
    queryFn: () => get<KumaMonitor[]>('/kuma/monitors' + qs({ status: filter === 'all' ? '' : filter, q: q.trim() })),
    refetchInterval: 15_000,
  })
  const s = sum?.summary
  const ints = sum?.integrations ?? []
  const anyStale = monitors?.some((m) => m.stale)

  const syncAll = async () => {
    try {
      await Promise.all(ints.map((i) => post(`/integrations/${i.id}/sync`)))
      toast('Sinxronlash navbatga qo‘yildi')
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }

  return (
    <div className="space-y-4">
      <PageHeader
        title="Uptime Kuma"
        subtitle="Servislar mavjudligi: Uptime Kuma monitorlari (faqat o‘qiladi). Ishlamay qolgan monitor uchun hodisa ochiladi va bildirishnoma qoidalari bo‘yicha xabar yuboriladi."
        actions={
          can(me, 'admin') && (
            <div className="flex gap-2">
              {ints.length > 0 && (
                <Button onClick={syncAll}>
                  <RefreshCw className="h-4 w-4" /> Hozir sinxronlash
                </Button>
              )}
              <Button variant="primary" onClick={() => setConnect(true)} data-testid="kuma-connect">
                <Plug className="h-4 w-4" /> Uptime Kuma ulash
              </Button>
            </div>
          )
        }
      />
      <KumaConnect open={connect} onClose={() => setConnect(false)} />

      {sum && ints.length === 0 ? (
        <Card>
          <Empty text="Uptime Kuma ulanmagan.">
            {can(me, 'admin') ? (
              <Button variant="primary" onClick={() => setConnect(true)}>
                <Plug className="h-4 w-4" /> Uptime Kuma ulash
              </Button>
            ) : (
              <span>Administrator shu sahifadagi “Uptime Kuma ulash” tugmasi orqali ulaydi.</span>
            )}
          </Empty>
        </Card>
      ) : (
        <>
          <div className="flex flex-wrap gap-2" data-testid="kuma-integrations">
            {ints.map((i) => (
              <div key={i.id} className="glass-card flex items-center gap-2 rounded-xl px-3 py-2 text-[12px]">
                <span className={`h-2 w-2 rounded-full ${i.last_error ? 'bg-bad' : i.last_ok_at ? 'bg-ok' : 'bg-warn'}`} />
                <b>{i.name}</b>
                {i.sim && <SimBadge />}
                <span className="text-muted">{i.monitors} monitor · har {i.interval_sec} s</span>
                <span className="text-muted">· {i.last_ok_at ? `oxirgi ma’lumot ${ago(i.last_ok_at)}` : 'hali ma’lumot olinmagan'}</span>
                {i.last_error && (
                  <span className="max-w-sm truncate text-bad" title={i.last_error}>
                    · {i.last_error}
                  </span>
                )}
                {can(me, 'admin') && (
                  <Link to="/admin?tab=integrations" className="ml-1 text-muted hover:text-accent" title="Sozlash, sinov yoki o‘chirish">
                    <Settings2 className="h-3.5 w-3.5" />
                  </Link>
                )}
              </div>
            ))}
          </div>

          {anyStale && (
            <Notice tone="warn">
              Uptime Kuma bilan aloqa uzilgan: quyidagi holatlar <b>eskirgan</b> (oxirgi muvaffaqiyatli o‘qish vaqti ko‘rsatilgan) va hozirgi holat sifatida qabul qilinmasligi kerak.
            </Notice>
          )}

          <div className="grid grid-cols-2 gap-3 md:grid-cols-4 xl:grid-cols-8">
            <Stat label="Jami monitor" value={s?.total ?? '—'} onClick={() => setFilter('all')} />
            <Stat label="Ishlayapti" value={s?.up ?? '—'} color={kumaStatus[1].color} onClick={() => setFilter('1')} />
            <Stat label="Ishlamayapti" value={s?.down ?? '—'} color={s?.down ? kumaStatus[0].color : undefined} onClick={() => setFilter('0')} />
            <Stat label="Kutilmoqda" value={s?.pending ?? '—'} color={s?.pending ? kumaStatus[2].color : undefined} onClick={() => setFilter('2')} />
            <Stat label="Texnik xizmat" value={s?.maintenance ?? '—'} color={kumaStatus[3].color} onClick={() => setFilter('3')} />
            <Stat label="Uptime (24 soat)" value={pct(s?.uptime_24h)} color={uptimeColor(s?.uptime_24h)} />
            <Stat label="O‘rtacha javob" value={s?.avg_ms != null ? `${Math.round(s.avg_ms)} ms` : '—'} />
            <Stat label="Sertifikat < 14 kun" value={s?.cert_soon ?? '—'} color={s?.cert_soon ? '#FFB454' : undefined} />
          </div>

          <Card bodyClass="p-0">
            <div className="flex flex-wrap items-center gap-3 border-b border-line/60 p-3">
              <Tabs
                value={filter}
                onChange={setFilter}
                items={[
                  { id: 'all', label: 'Hammasi' },
                  { id: '0', label: 'Ishlamayapti' },
                  { id: '1', label: 'Ishlayapti' },
                  { id: '2', label: 'Kutilmoqda' },
                  { id: '3', label: 'Texnik xizmat' },
                ]}
              />
              <div className="relative ml-auto w-64">
                <Search className="pointer-events-none absolute left-2.5 top-2 h-4 w-4 text-muted" />
                <Input className="pl-8" placeholder="Nomi yoki manzil…" value={q} onChange={(e) => setQ(e.target.value)} />
              </div>
            </div>
            {!monitors ? (
              <Spinner />
            ) : monitors.length === 0 ? (
              <Empty text="Bu filtr bo‘yicha monitor yo‘q" />
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full" data-testid="kuma-table">
                  <thead>
                    <tr className="border-b border-line">
                      <th className="th">Holat</th>
                      <th className="th">Monitor</th>
                      <th className="th">Manzil</th>
                      <th className="th text-right">Javob</th>
                      <th className="th">Uptime 24 soat</th>
                      <th className="th text-right">7 kun</th>
                      <th className="th">Sertifikat</th>
                      <th className="th">Qurilma</th>
                      <th className="th">O‘zgargan</th>
                    </tr>
                  </thead>
                  <tbody>
                    {monitors.map((m) => (
                      <tr key={m.id} className="cursor-pointer border-b border-line/50 hover:bg-panel2" onClick={() => setSel(m)}>
                        <td className="td">
                          <StatusPill m={m} />
                        </td>
                        <td className="td">
                          <div className="flex items-center gap-1.5 font-medium">
                            {m.name} <SimBadge show={m.sim} />
                          </div>
                          <div className="text-[11px] uppercase tracking-wide text-muted">{m.type}</div>
                        </td>
                        <td className="td max-w-[260px] truncate font-mono text-[11.5px] text-muted" title={m.target ?? ''}>
                          {m.target ?? '—'}
                        </td>
                        <td className="td text-right tabular-nums">{m.status === 1 && m.response_ms != null ? `${Math.round(m.response_ms)} ms` : '—'}</td>
                        <td className="td">
                          <UptimeBar v={m.uptime_24h} />
                        </td>
                        <td className="td text-right tabular-nums" style={{ color: uptimeColor(m.uptime_7d) }}>
                          {pct(m.uptime_7d)}
                        </td>
                        <td className="td">
                          <CertBadge days={m.cert_days} valid={m.cert_valid} />
                        </td>
                        <td className="td">
                          {m.device_id ? (
                            <button
                              className="text-accent hover:underline"
                              onClick={(e) => {
                                e.stopPropagation()
                                openDevice(m.device_id)
                              }}
                            >
                              {m.device_name}
                            </button>
                          ) : (
                            <span className="text-muted">—</span>
                          )}
                        </td>
                        <td className="td whitespace-nowrap text-muted" title={fmtTime(m.last_change)}>
                          {ago(m.last_change)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </>
      )}
      <Drawer open={!!sel} onClose={() => setSel(null)} title={sel ? sel.name : ''} width="max-w-2xl">
        {sel && <MonitorDetail m={sel} />}
      </Drawer>
    </div>
  )
}

/**
 * Connect an Uptime Kuma instance: guide + form. The connection is tested by the worker
 * before anything is kept, so a typo never leaves a broken integration behind.
 */
function KumaConnect({ open, onClose }: { open: boolean; onClose: () => void }) {
  const qc = useQueryClient()
  const toast = useApp((s) => s.toast)
  const blank = { name: 'Uptime Kuma', url: '', token: '', interval_sec: 60, verify_tls: true }
  const [f, setF] = useState(blank)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<unknown>(null)
  const close = () => {
    setF(blank)
    setErr(null)
    onClose()
  }
  const connect = async () => {
    setBusy(true)
    setErr(null)
    let id: number | null = null
    try {
      id = (await post<{ id: number }>('/integrations', { ...f, kind: 'uptime_kuma', url: f.url.trim(), token: f.token.trim(), enabled: true })).id
      const r = await post<{ hosts: number }>(`/integrations/${id}/test`)
      await post(`/integrations/${id}/sync`)
      qc.invalidateQueries({ queryKey: ['kuma'] })
      qc.invalidateQueries({ queryKey: ['integrations'] })
      toast(`Uptime Kuma ulandi: ${r.hosts} ta monitor topildi. Ma’lumotlar bir necha soniyada chiqadi.`)
      close()
    } catch (e) {
      // the test failed: remove the half-made integration so the admin can simply retry
      if (id != null) await del(`/integrations/${id}`).catch(() => undefined)
      setErr(e)
    } finally {
      setBusy(false)
    }
  }
  const steps = [
    <>
      Uptime Kuma’da <b>Settings → API Keys → Generate</b> ni bosing (Kuma 1.21 yoki undan yangi). Kalitga nom bering, muddatsiz qoldiring va nusxa oling.
    </>,
    <>
      Quyida Kuma manzilini kiriting. U shu server joylashgan tarmoqdan ochilishi kerak. Kuma shu kompyuterdagi Docker’da bo‘lsa:{' '}
      <code className="rounded bg-panel2 px-1">http://host.docker.internal:3001</code>
    </>,
    <>
      Kalitni qo‘ying va <b>Ulash</b>ni bosing. Tizim ulanishni tekshiradi va faqat muvaffaqiyatli bo‘lsa saqlaydi.
    </>,
  ]
  return (
    <Modal
      open={open}
      onClose={close}
      title="Uptime Kuma ulash"
      footer={
        <>
          <Button onClick={close}>Bekor qilish</Button>
          <Button variant="primary" loading={busy} disabled={!f.url.trim() || !f.token.trim()} onClick={connect} data-testid="kuma-connect-submit">
            <CheckCircle2 className="h-4 w-4" /> Tekshirish va ulash
          </Button>
        </>
      }
    >
      <ol className="mb-4 space-y-2 text-[13px]">
        {steps.map((s, i) => (
          <li key={i} className="flex gap-2.5">
            <span className="grid h-5 w-5 shrink-0 place-items-center rounded-full bg-accent/15 text-[11px] font-semibold text-accent">{i + 1}</span>
            <span className="leading-relaxed">{s}</span>
          </li>
        ))}
      </ol>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Uptime Kuma manzili" hint="masalan http://192.168.1.20:3001 — /metrics avtomatik qo‘shiladi" className="col-span-2">
          <Input value={f.url} onChange={(e) => setF({ ...f, url: e.target.value })} placeholder="http://kuma.zavod.local:3001" data-testid="kuma-url" />
        </Field>
        <Field label="API kalit" hint="Shifrlangan holda saqlanadi, brauzerga qaytarilmaydi" className="col-span-2">
          <Input type="password" autoComplete="off" value={f.token} onChange={(e) => setF({ ...f, token: e.target.value })} placeholder="uk1_…" data-testid="kuma-key" />
        </Field>
        <Field label="Nomi">
          <Input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} data-testid="kuma-name" />
        </Field>
        <Field label="Yangilash, soniya" hint="30–3600">
          <Input type="number" min={30} max={3600} value={f.interval_sec} onChange={(e) => setF({ ...f, interval_sec: Number(e.target.value) })} />
        </Field>
        <div className="col-span-2">
          <Check label="HTTPS sertifikatini tekshirish (self-signed bo‘lsa o‘chiring)" checked={f.verify_tls} onChange={(x) => setF({ ...f, verify_tls: x })} />
        </div>
      </div>
      <p className="mt-3 text-[11.5px] text-muted">Integratsiya faqat o‘qiydi: Uptime Kuma’da hech narsa o‘zgartirilmaydi.</p>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

function StatusPill({ m }: { m: KumaMonitor }) {
  const st = kumaStatus[m.status]
  return (
    <span className="inline-flex items-center gap-1.5">
      <Badge color={m.stale ? '#7C8799' : st.color}>
        <span className="h-1.5 w-1.5 rounded-full" style={{ background: m.stale ? '#7C8799' : st.color }} />
        {st.label}
      </Badge>
      {m.stale && <span className="text-[10px] text-warn">eskirgan</span>}
    </span>
  )
}

function UptimeBar({ v }: { v: number | null }) {
  return (
    <div className="flex items-center gap-2">
      <div className="h-1.5 w-20 overflow-hidden rounded-full bg-panel2">
        <div className="h-full rounded-full" style={{ width: v == null ? 0 : `${Math.max(2, v * 100)}%`, background: uptimeColor(v) }} />
      </div>
      <span className="tabular-nums text-[12px]" style={{ color: uptimeColor(v) }}>
        {pct(v)}
      </span>
    </div>
  )
}

function CertBadge({ days, valid }: { days: number | null; valid: boolean | null }) {
  if (days == null) return <span className="text-muted">—</span>
  const bad = valid === false || days < 0
  const color = bad ? '#FF5D62' : days < 14 ? '#FFB454' : '#42D6A0'
  return (
    <Badge color={color}>
      {days < 14 && <ShieldAlert className="h-3 w-3" />}
      {bad ? 'yaroqsiz' : `${days} kun`}
    </Badge>
  )
}

type Range = '1h' | '24h' | '7d' | '30d'

function MonitorDetail({ m }: { m: KumaMonitor }) {
  const c = useChartColors()
  const [range, setRange] = useState<Range>('24h')
  const { data } = useQuery({
    queryKey: ['kuma', 'history', m.id, range],
    queryFn: () => get<{ bucket: string; points: { t: string; avg_ms: number | null; max_ms: number | null; uptime: number | null; down: number }[] }>(`/kuma/monitors/${m.id}/history?range=${range}`),
    refetchInterval: 30_000,
  })
  const option = useMemo(() => {
    if (!data) return null
    const b = baseOption(c)
    return {
      ...b,
      grid: { left: 48, right: 44, top: 32, bottom: 28 },
      legend: { ...b.legend, data: ['O‘rtacha javob, ms', 'Maks. javob, ms', 'Uptime, %'] },
      xAxis: { ...b.xAxis, type: 'time' },
      yAxis: [
        { ...b.yAxis, type: 'value', name: 'ms', nameTextStyle: { color: c.text } },
        { ...b.yAxis, type: 'value', min: 0, max: 100, splitLine: { show: false }, axisLabel: { color: c.text, formatter: '{value}%' } },
      ],
      series: [
        { name: 'O‘rtacha javob, ms', type: 'line', smooth: true, showSymbol: false, areaStyle: { opacity: 0.12 }, data: data.points.map((p) => [p.t, p.avg_ms != null ? Math.round(p.avg_ms) : null]) },
        { name: 'Maks. javob, ms', type: 'line', smooth: true, showSymbol: false, lineStyle: { type: 'dashed', width: 1 }, data: data.points.map((p) => [p.t, p.max_ms != null ? Math.round(p.max_ms) : null]) },
        {
          name: 'Uptime, %',
          type: 'bar',
          yAxisIndex: 1,
          barMaxWidth: 10,
          itemStyle: { opacity: 0.45 },
          data: data.points.map((p) => ({ value: [p.t, p.uptime != null ? +(p.uptime * 100).toFixed(2) : null], itemStyle: { color: uptimeColor(p.uptime) } })),
        },
      ],
    }
  }, [data, c])
  const downs = data?.points.reduce((n, p) => n + p.down, 0) ?? 0
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <StatusPill m={m} />
        <SimBadge show={m.sim} />
        <span className="text-[12px] text-muted">{m.integration}</span>
      </div>
      <div className="rounded-xl border border-line p-3">
        <KV k="Turi" v={m.type} />
        <KV k="Manzil" v={<span className="font-mono text-[12px]">{m.target ?? '—'}</span>} />
        <KV k="Javob vaqti (hozir)" v={m.status === 1 && m.response_ms != null ? `${Math.round(m.response_ms)} ms` : '—'} />
        <KV k="O‘rtacha javob (24 soat)" v={m.avg_ms_24h != null ? `${Math.round(m.avg_ms_24h)} ms` : '—'} />
        <KV k="Uptime 24 soat / 7 kun" v={`${pct(m.uptime_24h)} / ${pct(m.uptime_7d)}`} />
        <KV k="Sertifikat" v={<CertBadge days={m.cert_days} valid={m.cert_valid} />} />
        <KV k="Holat o‘zgargan" v={fmtTime(m.last_change)} />
        <KV k="Oxirgi ma’lumot" v={fmtTime(m.updated_at)} />
      </div>
      <div className="flex items-center justify-between gap-2">
        <Tabs
          value={range}
          onChange={setRange}
          items={[
            { id: '1h', label: '1 soat' },
            { id: '24h', label: '24 soat' },
            { id: '7d', label: '7 kun' },
            { id: '30d', label: '30 kun' },
          ]}
        />
        <span className="text-[12px] text-muted">Ishlamagan tekshiruvlar: {downs}</span>
      </div>
      {!data ? <Spinner /> : data.points.length === 0 ? <Empty text="Bu oraliqda ma’lumot yo‘q" /> : <Chart option={option} height={280} />}
      <p className="text-[11px] text-muted">Uptime = ishlagan / (ishlagan + ishlamagan) tekshiruvlar; “kutilmoqda” va “texnik xizmat” hisobga olinmaydi.</p>
    </div>
  )
}
