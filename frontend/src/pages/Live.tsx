import { useQuery } from '@tanstack/react-query'
import clsx from 'clsx'
import { get } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { num } from '@/lib/format'
import { useApp } from '@/lib/store'
import type { Device, Paged } from '@/lib/types'
import { Card, Empty, Notice, PageHeader, SimBadge, Spinner, Stat } from '@/components/ui'
import { DeviceTable } from '@/components/DeviceTable'

export default function LivePage() {
  const t = useT()
  const feed = useApp((s) => s.feed)
  const ws = useApp((s) => s.wsState)
  const openDevice = useApp((s) => s.openDevice)
  const { data: problems } = useQuery({
    queryKey: ['devices', 'problems'],
    queryFn: () => get<Paged<Device>>('/devices?status=offline,degraded&sort=status&limit=500'),
    refetchInterval: 10_000,
  })
  const { data: sys } = useQuery({ queryKey: ['system'], queryFn: () => get<any>('/system'), refetchInterval: 5_000 })
  const w = sys?.worker
  return (
    <div className="space-y-4">
      <PageHeader title={t('nav_live')} subtitle="Holat o‘zgarishlari va hodisalar WebSocket orqali real vaqtda keladi (polling emas)." />
      {ws !== 'open' && <Notice tone="warn">Jonli ulanish yo‘q — qayta ulanilmoqda…</Notice>}
      <div className="grid grid-cols-2 gap-3 md:grid-cols-6">
        <Stat label="Monitoring nishonlari" value={w?.targets ?? '—'} />
        <Stat label="Poll / soniya" value={num(w?.polls_per_sec, 1)} />
        <Stat label="O‘rtacha poll" value={num(w?.avg_poll_ms, 0, ' ms')} />
        <Stat label="Bajarilmoqda" value={w?.inflight ?? '—'} />
        <Stat label="Trap / syslog" value={w ? `${w.traps_total} / ${w.syslog_total}` : '—'} />
        <Stat label="Muammoli qurilmalar" value={problems?.total ?? '—'} color="#FF5D62" />
      </div>
      <div className="grid gap-4 xl:grid-cols-5">
        <Card title="Jonli oqim" className="xl:col-span-2" bodyClass="p-0">
          {feed.length === 0 ? (
            <Empty text="Sahifa ochilgandan beri o‘zgarish bo‘lmadi" />
          ) : (
            <div className="max-h-[62vh] overflow-y-auto">
              {feed.map((f) => (
                <button
                  key={f.id}
                  disabled={!f.deviceId}
                  onClick={() => f.deviceId && openDevice(f.deviceId)}
                  className="flex w-full items-center gap-2 border-b border-line/50 px-3 py-1.5 text-left hover:bg-panel2"
                >
                  <span
                    className={clsx('h-2 w-2 shrink-0 rounded-full', {
                      'bg-emerald-500': f.tone === 'ok',
                      'bg-red-500': f.tone === 'bad',
                      'bg-amber-500': f.tone === 'warn',
                      'bg-sky-500': f.tone === 'info',
                    })}
                  />
                  <span className="w-16 shrink-0 tabular-nums text-[11px] text-muted">{new Date(f.at).toLocaleTimeString()}</span>
                  <span className="w-14 shrink-0 text-[11px] uppercase text-muted">{f.type}</span>
                  <span className="min-w-0 flex-1 truncate">{f.text}</span>
                  <SimBadge show={!!f.sim} />
                </button>
              ))}
            </div>
          )}
        </Card>
        <Card title="Hozir offline yoki muammoli" className="xl:col-span-3" bodyClass="p-0">
          {!problems ? <Spinner /> : problems.items.length === 0 ? <Empty text="Barcha kuzatilayotgan qurilmalar ishlayapti" /> : <DeviceTable items={problems.items} />}
        </Card>
      </div>
    </div>
  )
}
