import { useEffect, useRef } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Presentation, Power, PowerOff } from 'lucide-react'
import { put, errorText } from '@/lib/api'
import { fmtTime } from '@/lib/format'
import { useDemo, type DemoInfo } from '@/lib/demo'
import { useApp } from '@/lib/store'
import { Badge, Button, Card, Notice, Spinner, Stat } from '@/components/ui'

/** Demo mode: load / remove the simulated factory for presentations (admin only). */
export function DemoAdmin() {
  const { data } = useDemo()
  const qc = useQueryClient()
  const toast = useApp((s) => s.toast)
  const prev = useRef<DemoInfo['state'] | undefined>(undefined)

  // when the worker finishes, refresh everything that shows devices/alerts and report the result
  useEffect(() => {
    if (prev.current === 'working' && data?.state === 'idle') {
      qc.invalidateQueries()
      if (data.error) toast(data.error, 'bad')
      else toast(data.action === 'on' ? 'Demo ma’lumotlar yuklandi' : 'Demo ma’lumotlar o‘chirildi')
    }
    prev.current = data?.state
  }, [data, qc, toast])

  if (!data) return <Spinner />
  const working = data.state === 'working'
  const set = async (on: boolean) => {
    const q = on
      ? 'Demo zavod (≈1 500 virtual qurilma, 3D bino, hodisalar, Uptime Kuma) yuklansinmi? Oldingi demo ma’lumotlar qayta yaratiladi. Real ma’lumotlarga tegilmaydi.'
      : 'Barcha demo ma’lumotlar (simulyatsiya qurilmalari, bino, hodisalar, metrikalar) o‘chirilsinmi? Real ma’lumotlarga tegilmaydi.'
    if (!confirm(q)) return
    try {
      qc.setQueryData(['demo'], await put<DemoInfo>('/demo', { enabled: on }))
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }

  return (
    <div className="space-y-4">
      <Card
        title={
          <span className="flex items-center gap-2">
            <Presentation className="h-4 w-4 text-accent" /> Demo rejim (taqdimot uchun)
          </span>
        }
      >
        <div className="flex flex-wrap items-center gap-3">
          <Badge color={data.enabled ? '#FFB454' : '#64748b'}>{data.enabled ? 'yoqilgan' : 'o‘chiq'}</Badge>
          {working && (
            <span className="flex items-center gap-2 text-[13px] text-muted">
              <Spinner /> {data.action === 'on' ? 'Demo ma’lumotlar yuklanmoqda…' : 'Demo ma’lumotlar o‘chirilmoqda…'}
            </span>
          )}
          <div className="flex-1" />
          {data.enabled && (
            <Button disabled={working} onClick={() => set(true)}>
              <Power className="h-4 w-4" /> Qayta yuklash
            </Button>
          )}
          {data.enabled ? (
            <Button variant="danger" disabled={working} onClick={() => set(false)} data-testid="demo-off">
              <PowerOff className="h-4 w-4" /> Demoni o‘chirish
            </Button>
          ) : (
            <Button variant="primary" disabled={working} onClick={() => set(true)} data-testid="demo-on">
              <Power className="h-4 w-4" /> Demoni yoqish
            </Button>
          )}
        </div>
        {data.error && !working && (
          <div className="mt-3">
            <Notice tone="warn">Oxirgi amal xatosi: {data.error}</Notice>
          </div>
        )}
        <div className="mt-4 grid gap-3 sm:grid-cols-3">
          <Stat label="Demo qurilmalar" value={data.devices} />
          <Stat label="Demo binolar" value={data.buildings} />
          <Stat label="Ochiq demo hodisalar" value={data.alerts} />
        </div>
        {data.at && <p className="mt-2 text-[11px] text-muted">Oxirgi amal: {fmtTime(data.at)}</p>}
      </Card>

      <Notice>
        Demo rejim tizimni tanishtirish uchun virtual qandolat zavodini yuklaydi: 3D bino va qavatlar, ≈1 500 qurilma (kamera, switch, kompyuter, printer, Wi-Fi), tarmoq
        topologiyasi, jonli metrikalar va hodisalar, Uptime Kuma monitorlari. Ma’lumotlar ichki simulyatordan keladi va hamma joyda <b>SIMULYATSIYA</b> deb belgilanadi,
        yuqori panelda <b>DEMO</b> belgisi turadi.
        <ul className="mt-2 list-disc space-y-0.5 pl-5">
          <li>Real qurilmalar, sozlamalar va foydalanuvchilarga tegilmaydi. O‘chirilganda faqat demo ma’lumotlar o‘chadi.</li>
          <li>Demo hodisalar bo‘yicha Telegram, e-mail va qo‘ng‘iroq yuborilmaydi (qoidada “simulyatsiya”ga alohida ruxsat berilmagan bo‘lsa).</li>
          <li>Demo yoqilganda server biroz ko‘proq ishlaydi: ≈1 500 virtual qurilma har daqiqada so‘raladi va metrikalar bazaga yoziladi.</li>
        </ul>
      </Notice>
    </div>
  )
}
