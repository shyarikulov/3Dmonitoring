import { useState, type ReactNode } from 'react'
import { useSearchParams } from 'react-router-dom'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { get, post, qs, errorText } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { fmtTime } from '@/lib/format'
import { can, useApp } from '@/lib/store'
import type { Alert, EventRow, Paged, Severity } from '@/lib/types'
import { Badge, Button, Card, Check, Drawer, Empty, Field, KV, PageHeader, Pager, Select, SeverityBadge, SimBadge, Spinner, Tabs } from '@/components/ui'

export default function AlertsPage() {
  const t = useT()
  const [sp, setSp] = useSearchParams()
  const [tab, setTab] = useState<'alerts' | 'events'>('alerts')
  const [offset, setOffset] = useState(0)
  const [sel, setSel] = useState<Alert | null>(null)
  const [open, setOpen] = useState<Set<number>>(new Set())
  const status = sp.get('status') ?? 'active'
  const severity = sp.get('severity') ?? ''
  const source = sp.get('source') ?? ''
  // grouped by default: related alerts are folded under the upstream failure that caused them
  const grouped = sp.get('group') !== '0'
  const set = (k: string, v: string) => {
    const n = new URLSearchParams(sp)
    if (v) n.set(k, v)
    else n.delete(k)
    setSp(n, { replace: true })
    setOffset(0)
  }
  const toggle = (id: number) =>
    setOpen((s) => {
      const n = new Set(s)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  const { data } = useQuery({
    queryKey: ['alerts', status, severity, source, grouped, offset],
    queryFn: () => get<Paged<Alert>>('/alerts' + qs({ status, severity, source, top: grouped ? '1' : '', limit: 100, offset })),
    placeholderData: keepPreviousData,
    refetchInterval: 20_000,
    enabled: tab === 'alerts',
  })
  return (
    <div className="space-y-4">
      <PageHeader title={t('nav_alerts')} subtitle="Takroriy hodisalar bitta yozuvga birlashtiriladi (dedup). Ildiz sabab faqat dalil bo‘lsa ko‘rsatiladi." />
      <Tabs
        value={tab}
        onChange={setTab}
        items={[
          { id: 'alerts', label: 'Hodisalar (alert)' },
          { id: 'events', label: 'Syslog va SNMP trap' },
        ]}
      />
      {tab === 'alerts' ? (
        <Card bodyClass="p-0">
          <div className="flex flex-wrap gap-2 border-b border-line p-3">
            <Select className="!w-40" value={status} onChange={(e) => set('status', e.target.value)}>
              <option value="active">Faol (ochiq + qabul)</option>
              <option value="open">Ochiq</option>
              <option value="acknowledged">Qabul qilingan</option>
              <option value="resolved">Hal qilingan</option>
              <option value="all">Hammasi</option>
            </Select>
            <Select className="!w-36" value={severity} onChange={(e) => set('severity', e.target.value)}>
              <option value="">Daraja: hammasi</option>
              {(['critical', 'high', 'medium', 'low', 'info'] as Severity[]).map((s) => (
                <option key={s} value={s}>
                  {t(`sev_${s}`)}
                </option>
              ))}
            </Select>
            <Select className="!w-44" value={source} onChange={(e) => set('source', e.target.value)}>
              <option value="">Manba: hammasi</option>
              <option value="real">Faqat real</option>
              <option value="simulated">Faqat simulyatsiya</option>
            </Select>
            <span className="self-center">
              <Check label="Bog‘liq hodisalarni guruhlash" checked={grouped} onChange={(v) => set('group', v ? '' : '0')} />
            </span>
          </div>
          {!data ? (
            <Spinner />
          ) : data.items.length === 0 ? (
            <Empty text="Hodisa yo‘q" />
          ) : (
            <>
              <table className="w-full">
                <thead>
                  <tr className="border-b border-line">
                    <th className="th">Daraja</th>
                    <th className="th">Hodisa</th>
                    <th className="th">Qurilma / joylashuv</th>
                    <th className="th">Holat</th>
                    <th className="th text-right">Takror</th>
                    <th className="th">Mas’ul</th>
                    <th className="th">Oxirgi</th>
                  </tr>
                </thead>
                <tbody>
                  {data.items.map((a) => (
                    <AlertGroup key={a.id} a={a} grouped={grouped} expanded={open.has(a.id)} onToggle={() => toggle(a.id)} onSelect={setSel} />
                  ))}
                </tbody>
              </table>
              <Pager total={data.total} limit={100} offset={offset} onChange={setOffset} />
            </>
          )}
        </Card>
      ) : (
        <EventsTab />
      )}
      <Drawer open={!!sel} onClose={() => setSel(null)} title={sel ? `Hodisa #${sel.id}` : ''}>
        {sel && <AlertDetail a={sel} onChanged={() => setSel(null)} />}
      </Drawer>
    </div>
  )
}

const statusBadgeColor = (s: Alert['status']) => (s === 'open' ? '#FF5D62' : s === 'acknowledged' ? '#FFB454' : '#42D6A0')

function AlertRow({ a, child, onSelect, extra }: { a: Alert; child?: boolean; onSelect: (a: Alert) => void; extra?: ReactNode }) {
  return (
    <tr className={`cursor-pointer border-b border-line/50 hover:bg-panel2 ${child ? 'bg-panel2/40' : ''}`} onClick={() => onSelect(a)} data-testid={child ? 'alert-child' : 'alert-row'}>
      <td className={`td ${child ? 'pl-8' : ''}`}>
        <SeverityBadge s={a.severity} />
      </td>
      <td className="td">
        <div className="flex flex-wrap items-center gap-1.5">
          {child && <span className="text-muted">↳</span>}
          <span className="font-medium">{a.title}</span>
          <SimBadge show={a.source === 'simulated'} />
          {extra}
        </div>
        {a.root_cause && <div className="text-[11px] text-amber-400">Sabab: {a.root_cause}</div>}
      </td>
      <td className="td">
        <div>{a.device_name ?? '—'}</div>
        <div className="text-[11px] text-muted">{a.location ?? ''}</div>
      </td>
      <td className="td">
        <Badge color={statusBadgeColor(a.status)}>{a.status}</Badge>
      </td>
      <td className="td text-right tabular-nums">{a.occurrences}</td>
      <td className="td">{a.assigned_name ?? '—'}</td>
      <td className="td text-muted">{fmtTime(a.last_at)}</td>
    </tr>
  )
}

/** A top-level alert and, when expanded, the alerts grouped under it. */
function AlertGroup({ a, grouped, expanded, onToggle, onSelect }: { a: Alert; grouped: boolean; expanded: boolean; onToggle: () => void; onSelect: (a: Alert) => void }) {
  const n = a.child_count ?? 0
  const { data: kids } = useQuery({
    queryKey: ['alerts', 'children', a.id],
    queryFn: () => get<Paged<Alert>>('/alerts' + qs({ parent: a.id, status: 'all', limit: 500 })),
    enabled: expanded && n > 0,
    refetchInterval: 20_000,
  })
  const extra =
    n > 0 ? (
      <button
        className="rounded border border-line px-1.5 py-0.5 text-[11px] text-accent hover:bg-panel2"
        title="Shu nosozlik sababli ochilgan bog‘liq hodisalar"
        data-testid="alert-children-toggle"
        onClick={(e) => {
          e.stopPropagation()
          onToggle()
        }}
      >
        {expanded ? '▾' : '▸'} {n} ta bog‘liq{a.child_active !== n ? ` · ${a.child_active ?? 0} faol` : ''}
      </button>
    ) : !grouped && a.parent_alert_id ? (
      <span className="text-[11px] text-muted">↳ #{a.parent_alert_id} guruhida</span>
    ) : null
  return (
    <>
      <AlertRow a={a} onSelect={onSelect} extra={extra} />
      {expanded &&
        n > 0 &&
        (!kids ? (
          <tr>
            <td colSpan={7} className="td pl-8 text-muted">
              Yuklanmoqda…
            </td>
          </tr>
        ) : (
          kids.items.map((c) => <AlertRow key={c.id} a={c} child onSelect={onSelect} />)
        ))}
    </>
  )
}

function AlertDetail({ a, onChanged }: { a: Alert; onChanged: () => void }) {
  const me = useApp((s) => s.me)
  const toast = useApp((s) => s.toast)
  const openDevice = useApp((s) => s.openDevice)
  const qc = useQueryClient()
  const [notes, setNotes] = useState('')
  const [busy, setBusy] = useState(false)
  const { data: hist } = useQuery({ queryKey: ['alerts', a.id, 'history'], queryFn: () => get<any[]>(`/alerts/${a.id}/history`) })
  const { data: users } = useQuery({ queryKey: ['users-brief'], queryFn: () => get<{ id: number; username: string }[]>('/users/brief') })
  const act = async (path: string, body?: unknown, msg = 'Saqlandi') => {
    setBusy(true)
    try {
      await post(`/alerts/${a.id}/${path}`, body)
      qc.invalidateQueries({ queryKey: ['alerts'] })
      qc.invalidateQueries({ queryKey: ['overview'] })
      toast(msg)
      onChanged()
    } catch (e) {
      toast(errorText(e), 'bad')
    } finally {
      setBusy(false)
    }
  }
  const op = can(me, 'operator') && a.status !== 'resolved'
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <SeverityBadge s={a.severity} />
        <SimBadge show={a.source === 'simulated'} />
        <span className="font-semibold">{a.title}</span>
      </div>
      <div className="rounded-lg border border-line p-3">
        <KV k="Turi" v={a.type} />
        <KV
          k="Qurilma"
          v={
            a.device_id ? (
              <button className="text-accent hover:underline" onClick={() => openDevice(a.device_id)}>
                {a.device_name} {a.device_ip && `(${a.device_ip})`}
              </button>
            ) : (
              '—'
            )
          }
        />
        <KV k="Joylashuv" v={a.location} />
        <KV k="Holat" v={a.status} />
        <KV k="Takrorlar" v={a.occurrences} />
        <KV k="Boshlangan" v={fmtTime(a.first_at)} />
        <KV k="Oxirgi" v={fmtTime(a.last_at)} />
        <KV k="Hal qilingan" v={fmtTime(a.resolved_at)} />
        <KV k="Mas’ul" v={a.assigned_name} />
        {a.parent_alert_id ? <KV k="Guruh" v={`#${a.parent_alert_id} hodisasi sababli`} /> : null}
        {(a.child_count ?? 0) > 0 ? <KV k="Bog‘liq hodisalar" v={`${a.child_count} ta (${a.child_active ?? 0} faol)`} /> : null}
      </div>
      {a.description && <p className="text-[13px]">{a.description}</p>}
      <div className="rounded-md bg-panel2 p-3 text-[12px]">
        <div className="label">Ildiz sabab</div>
        {a.root_cause ?? 'Aniqlanmagan — dalil yo‘q (taxmin qilinmaydi).'}
      </div>
      {a.resolution_notes && (
        <div className="rounded-md border border-emerald-500/30 bg-emerald-500/10 p-3 text-[12px]">
          <div className="label">Yechim</div>
          {a.resolution_notes}
        </div>
      )}
      {op && (
        <div className="space-y-3 rounded-lg border border-line p-3">
          <div className="flex flex-wrap gap-2">
            {a.status === 'open' && (
              <Button loading={busy} onClick={() => act('ack', {}, 'Qabul qilindi')}>
                Qabul qilish
              </Button>
            )}
            {a.status === 'open' && (a.child_active ?? 0) > 0 && (
              <Button loading={busy} onClick={() => act('ack?children=1', {}, 'Bog‘liq hodisalari bilan qabul qilindi')} data-testid="ack-with-children">
                Bog‘liqlari bilan qabul qilish
              </Button>
            )}
            <Select className="!w-48" value={a.assigned_to ?? ''} onChange={(e) => act('assign', { user_id: e.target.value ? Number(e.target.value) : null }, 'Tayinlandi')}>
              <option value="">— mas’ul tayinlash —</option>
              {users?.map((u) => (
                <option key={u.id} value={u.id}>
                  {u.username}
                </option>
              ))}
            </Select>
          </div>
          <Field label="Izoh / yechim">
            <textarea className="input min-h-[80px]" value={notes} onChange={(e) => setNotes(e.target.value)} />
          </Field>
          <div className="flex gap-2">
            <Button disabled={!notes.trim()} loading={busy} onClick={() => act('note', { note: notes }, 'Izoh qo‘shildi')}>
              Izoh qo‘shish
            </Button>
            <Button variant="primary" disabled={!notes.trim()} loading={busy} onClick={() => act('resolve', { notes }, 'Hal qilindi')}>
              Hal qilindi deb yopish
            </Button>
          </div>
        </div>
      )}
      <div>
        <div className="label">Tarix</div>
        <div className="space-y-1">
          {hist?.map((h, i) => (
            <div key={i} className="flex justify-between gap-2 border-b border-line/50 py-1 text-[12px]">
              <span>
                <b>{h.action}</b> {h.username && `· ${h.username}`} {h.note && <span className="text-muted">— {h.note}</span>}
              </span>
              <span className="shrink-0 text-muted">{fmtTime(h.at)}</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

function EventsTab() {
  const [kind, setKind] = useState('')
  const { data } = useQuery({ queryKey: ['events', kind], queryFn: () => get<EventRow[]>('/events' + qs({ kind, limit: 300 })), refetchInterval: 15_000 })
  const openDevice = useApp((s) => s.openDevice)
  return (
    <Card bodyClass="p-0">
      <div className="flex gap-2 border-b border-line p-3">
        <Select className="!w-44" value={kind} onChange={(e) => setKind(e.target.value)}>
          <option value="">Hammasi</option>
          <option value="syslog">Syslog</option>
          <option value="trap">SNMP trap</option>
        </Select>
        <span className="self-center text-[12px] text-muted">Qabul portlari (host): syslog UDP 1514, SNMP trap UDP 1162 — .env dagi SYSLOG_PORT / TRAP_PORT orqali o‘zgartiriladi</span>
      </div>
      {!data ? (
        <Spinner />
      ) : data.length === 0 ? (
        <Empty text="Hali syslog yoki trap qabul qilinmagan" />
      ) : (
        <table className="w-full">
          <thead>
            <tr className="border-b border-line">
              <th className="th">Vaqt</th>
              <th className="th">Tur</th>
              <th className="th">Sev</th>
              <th className="th">Manba</th>
              <th className="th">Xabar</th>
            </tr>
          </thead>
          <tbody>
            {data.map((e, i) => (
              <tr key={i} className="border-b border-line/50 align-top">
                <td className="td whitespace-nowrap text-muted">{fmtTime(e.time)}</td>
                <td className="td">{e.kind}</td>
                <td className="td tabular-nums">{e.severity ?? '—'}</td>
                <td className="td whitespace-nowrap">
                  {e.device_id ? (
                    <button className="text-accent hover:underline" onClick={() => openDevice(e.device_id)}>
                      {e.device_name}
                    </button>
                  ) : (
                    <span className="font-mono text-[12px]">{e.remote_ip}</span>
                  )}
                  {e.source === 'simulated' && <SimBadge />}
                </td>
                <td className="td break-all font-mono text-[11px]">{e.message}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  )
}
