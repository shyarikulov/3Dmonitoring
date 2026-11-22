import { FileSpreadsheet, FileText, FileDown } from 'lucide-react'
import { useT } from '@/lib/i18n'
import { Card, Notice, PageHeader } from '@/components/ui'

const reports = [
  { kind: 'devices', title: 'Qurilmalar inventari', desc: 'Barcha tasdiqlangan qurilmalar: tur, IP/MAC, holat, joylashuv, oxirgi faollik, ma’lumot manbasi.' },
  { kind: 'network-points', title: 'Network point’lar', desc: 'Qavat/xona kesimida rozetkalar, switch porti, patch panel, VLAN, ulangan qurilma va bandlik holati.' },
  { kind: 'alerts', title: 'Hodisalar (30 kun)', desc: 'Oxirgi 30 kundagi hodisalar: daraja, qurilma, holat, takrorlar soni va hal qilinish vaqti.' },
]

const formats = [
  { f: 'pdf', label: 'PDF', icon: FileText },
  { f: 'xlsx', label: 'Excel', icon: FileSpreadsheet },
  { f: 'csv', label: 'CSV', icon: FileDown },
]

export default function ReportsPage() {
  const t = useT()
  return (
    <div className="space-y-4">
      <PageHeader title={t('nav_reports')} subtitle="Hisobotlar server tomonida bazadagi joriy ma’lumotdan yaratiladi. Har bir eksport audit jurnaliga yoziladi." />
      <Notice>Simulyatsiya yozuvlari hisobotlarda “simulyatsiya” manbasi bilan alohida belgilanadi. Davriy tahlil (kun/hafta/oy/yil) — “Analitika” bo‘limida.</Notice>
      <div className="grid gap-4 md:grid-cols-3">
        {reports.map((r) => (
          <Card key={r.kind} title={r.title}>
            <p className="mb-4 min-h-[48px] text-[12px] text-muted">{r.desc}</p>
            <div className="flex gap-2">
              {formats.map(({ f, label, icon: Icon }) => (
                <a
                  key={f}
                  href={`/api/reports/${r.kind}?format=${f}`}
                  className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line bg-panel px-3 hover:bg-panel2"
                  download
                >
                  <Icon className="h-4 w-4" /> {label}
                </a>
              ))}
            </div>
          </Card>
        ))}
      </div>
    </div>
  )
}
