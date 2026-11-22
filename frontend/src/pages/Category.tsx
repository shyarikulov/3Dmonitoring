import { useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { get, qs } from '@/lib/api'
import { useT, type TKey } from '@/lib/i18n'
import { can, useApp } from '@/lib/store'
import { statusColor } from '@/lib/format'
import type { Device, Paged, Status } from '@/lib/types'
import { Button, Card, Empty, Notice, PageHeader, Pager, Spinner, Stat } from '@/components/ui'
import { DeviceTable, baseCols, type Col } from '@/components/DeviceTable'
import { DeviceForm } from '@/components/DeviceForm'

type Kind = 'cctv' | 'telephony' | 'servers' | 'smtp'

const cfg: Record<Kind, { title: TKey; types: string[]; defaultType: string; note: string; extra?: Col[] }> = {
  cctv: {
    title: 'nav_cctv',
    types: ['ip_camera', 'nvr'],
    defaultType: 'ip_camera',
    note:
      'Kameralar va NVR/DVR hozir ICMP va TCP port tekshiruvi (masalan 554 — RTSP, 80/443 — web) orqali kuzatiladi. ONVIF discovery, video oqim va yozuv holati adapteri hali qo‘shilmagan — bu ko‘rsatkichlar shuning uchun ko‘rsatilmaydi. Video oqim monitoring backendi orqali uzatilmaydi.',
  },
  telephony: {
    title: 'nav_telephony',
    types: ['ip_phone'],
    defaultType: 'ip_phone',
    note:
      'IP telefonlar ICMP va (yoqilgan bo‘lsa) SNMP orqali kuzatiladi; ulangan switch porti va VLAN network point yozuvidan olinadi. SIP registration adapteri hali qo‘shilmagan — SIP holati ko‘rsatilmaydi.',
  },
  servers: {
    title: 'nav_servers',
    types: ['windows_server', 'linux_server', 'storage', 'ups', 'desktop', 'laptop'],
    defaultType: 'linux_server',
    note:
      'Serverlar va kompyuterlar ICMP, SNMP (CPU/RAM — UCD-SNMP-MIB) va TCP xizmat portlari orqali kuzatiladi. Windows/Linux agenti hali yo‘q, shuning uchun xizmatlar ro‘yxati, antivirus va disk ko‘rsatkichlari yig‘ilmaydi.',
    extra: [{ key: 'ports', label: 'Xizmat portlari', width: '140px', render: (d) => <span className="font-mono text-[12px]">{d.tcp_ports.join(', ') || '—'}</span> }],
  },
  smtp: {
    title: 'nav_smtp',
    types: ['smtp_server'],
    defaultType: 'smtp_server',
    note:
      'SMTP serverlar uchun TCP 25/465/587 portlariga ulanish, EHLO javobi, STARTTLS/TLS va sertifikat muddati tekshiriladi (xat yuborilmaydi, autentifikatsiya qilinmaydi). Sertifikat 14 kundan kam qolsa hodisa ochiladi. Grafiklar — qurilma panelida.',
    extra: [{ key: 'ports', label: 'SMTP portlar', width: '120px', render: (d) => <span className="font-mono text-[12px]">{d.tcp_ports.filter((p) => [25, 465, 587].includes(p)).join(', ') || '—'}</span> }],
  },
}

export function CategoryPage({ kind }: { kind: Kind }) {
  const t = useT()
  const me = useApp((s) => s.me)
  const c = cfg[kind]
  const [offset, setOffset] = useState(0)
  const [create, setCreate] = useState(false)
  const { data } = useQuery({
    queryKey: ['devices', 'cat', kind, offset],
    queryFn: () => get<Paged<Device>>('/devices' + qs({ type: c.types.join(','), limit: 200, offset, sort: 'status' })),
    placeholderData: keepPreviousData,
    refetchInterval: 20_000,
  })
  const count = (s: Status) => (data ? data.items.filter((d) => d.status === s).length : 0)
  const cols = c.extra ? [...baseCols.slice(0, 5), ...c.extra, ...baseCols.slice(5)] : baseCols
  return (
    <div className="space-y-4">
      <PageHeader
        title={t(c.title)}
        actions={
          can(me, 'operator') && (
            <Button variant="primary" onClick={() => setCreate(true)}>
              <Plus className="h-4 w-4" /> Qo‘shish
            </Button>
          )
        }
      />
      <Notice>{c.note}</Notice>
      {data && (
        <div className="grid grid-cols-2 gap-3 md:grid-cols-5">
          <Stat label="Jami" value={data.total} />
          <Stat label={t('st_online')} value={count('online')} color={statusColor.online} />
          <Stat label={t('st_degraded')} value={count('degraded')} color={statusColor.degraded} />
          <Stat label={t('st_offline')} value={count('offline')} color={statusColor.offline} />
          <Stat label={t('st_unmonitored')} value={count('unmonitored') + count('unknown')} />
        </div>
      )}
      <Card bodyClass="p-0">
        {!data ? (
          <Spinner />
        ) : data.items.length === 0 ? (
          <Empty text="Bu turdagi qurilma hali qo‘shilmagan" />
        ) : (
          <>
            <DeviceTable items={data.items} cols={cols} />
            <Pager total={data.total} limit={200} offset={offset} onChange={setOffset} />
          </>
        )}
      </Card>
      <DeviceForm open={create} onClose={() => setCreate(false)} defaultType={c.defaultType} />
    </div>
  )
}
