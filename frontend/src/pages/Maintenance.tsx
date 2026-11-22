import { useQuery } from '@tanstack/react-query'
import { get } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { fmtTime, num } from '@/lib/format'
import { heartbeatText } from '@/lib/health'
import { Card, KV, Notice, PageHeader, Spinner } from '@/components/ui'

export default function MaintenancePage() {
  const t = useT()
  const { data: sys } = useQuery({ queryKey: ['system'], queryFn: () => get<any>('/system'), refetchInterval: 5_000 })
  const { data: health } = useQuery({ queryKey: ['health'], queryFn: () => get<{ db: boolean; redis: boolean }>('/health'), refetchInterval: 10_000 })
  const w = sys?.worker
  return (
    <div className="space-y-4">
      <PageHeader title={t('nav_maintenance')} subtitle="Platformaning o‘z holati (self-monitoring), zaxira nusxa va simulyatsiya laboratoriyasi." />
      {!sys ? (
        <Spinner />
      ) : (
        <div className="grid gap-4 lg:grid-cols-3">
          <Card title="Servislar">
            <KV k="PostgreSQL / TimescaleDB" v={health?.db ? '✅ ishlayapti' : '❌'} />
            <KV k="Redis" v={health?.redis ? '✅ ishlayapti' : '❌'} />
            <KV k="Monitoring worker" v={w ? `✅ hisobot: ${fmtTime(w.at)}` : '❌ hisobot yo‘q'} />
            <KV k="Rejalashtiruvchi (poll sikli)" v={heartbeatText(sys.heartbeats?.engine)} />
            <KV k="Bildirishnoma xizmati" v={heartbeatText(sys.heartbeats?.notifier)} />
            <KV k="DB hajmi" v={sys.db_size} />
            <KV k="Metrika yozuvlari (taxm.)" v={Number(sys.metric_rows).toLocaleString()} />
            <KV k="DB pool (band/jami/max)" v={`${sys.db_pool.total - sys.db_pool.idle} / ${sys.db_pool.total} / ${sys.db_pool.max}`} />
            <KV k="WebSocket mijozlar" v={sys.ws_clients} />
            <KV k="Sekin mijoz uzilgan" v={sys.ws_dropped} />
          </Card>
          <Card title="Monitoring engine">
            {!w ? (
              <Notice tone="warn">Worker hisobot bermayapti.</Notice>
            ) : (
              <>
                <KV k="Nishonlar" v={w.targets} />
                <KV k="Workerlar" v={w.workers} />
                <KV k="Navbat" v={`${w.queue_len} / ${w.queue_cap}`} />
                <KV k="Bajarilmoqda" v={w.inflight} />
                <KV k="Poll / soniya" v={num(w.polls_per_sec, 2)} />
                <KV k="O‘rtacha poll vaqti" v={num(w.avg_poll_ms, 0, ' ms')} />
                <KV k="Jami poll" v={w.polls_total.toLocaleString()} />
                <KV k="Navbat to‘lib o‘tkazilgan" v={w.skipped_queue_full} />
                <KV k="Yo‘qotilgan yozuvlar" v={w.dropped_rows} />
                <KV k="Metrika buferi" v={w.metric_buffer} />
                <KV k="Rate-limit bo‘yicha tashlangan" v={w.rate_limited} />
              </>
            )}
          </Card>
          <Card title="Saqlash siyosati">
            <KV k="Metrikalar" v="365 kun (7 kundan keyin siqiladi)" />
            <KV k="Syslog / trap" v="90 kun" />
            <KV k="Hodisalar, audit" v="cheklanmagan" />
            <div className="mt-3 text-[12px] text-muted">TimescaleDB retention va compression policy migratsiyada o‘rnatilgan.</div>
          </Card>
          <Card title="Zaxira nusxa (backup) va tiklash" className="lg:col-span-2">
            <p className="mb-2 text-[12px] text-muted">Barcha amallar faqat Docker konteynerida bajariladi (hostga hech narsa o‘rnatilmaydi):</p>
            <pre className="overflow-x-auto rounded-md bg-panel2 p-3 font-mono text-[12px]">
{`# zaxira nusxa  ->  ./backups/infra3d-YYYYMMDD-HHMMSS.dump  (oxirgi 14 tasi saqlanadi)
docker compose --profile tools run --rm backup

# tiklash
docker compose --profile tools run --rm backup restore infra3d-YYYYMMDD-HHMMSS.dump`}
            </pre>
          </Card>
          <Card title="Simulyatsiya laboratoriyasi">
            <p className="mb-2 text-[12px] text-muted">3000 virtual SNMP switch — faqat sinov/yuklama testi uchun. Barcha yozuvlar “SIMULYATSIYA” deb belgilanadi.</p>
            <pre className="overflow-x-auto rounded-md bg-panel2 p-3 font-mono text-[11px]">
{`docker compose --profile lab up -d snmpsim
docker compose --profile tools run --rm seed-sim
# o‘chirish:
docker compose --profile tools run --rm seed-sim seed-sim --remove
docker compose --profile lab stop snmpsim`}
            </pre>
          </Card>
        </div>
      )}
    </div>
  )
}
