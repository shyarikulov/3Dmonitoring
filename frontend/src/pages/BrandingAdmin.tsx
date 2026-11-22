import { useEffect, useRef, useState, type ChangeEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Sparkles, Sun, Square, Upload, Trash2 } from 'lucide-react'
import clsx from 'clsx'
import { api, del, put, errorText } from '@/lib/api'
import { logoUrl, useBranding, type Branding, type LogoEffect } from '@/lib/branding'
import { useApp } from '@/lib/store'
import { BrandLogo } from '@/components/BrandLogo'
import { Button, Card, Field, Input, Notice, Spinner } from '@/components/ui'

const effects: { id: LogoEffect; label: string; hint: string; icon: typeof Sun }[] = [
  { id: 'shine', label: 'Yaltiroq (blesk)', hint: 'Logotip ustidan yorug‘lik chizig‘i o‘tib turadi', icon: Sparkles },
  { id: 'glow', label: 'Nur', hint: 'Logotip atrofida yumshoq, pulsli nur', icon: Sun },
  { id: 'none', label: 'Oddiy', hint: 'Effektsiz, statik', icon: Square },
]

const MAX = 1024 * 1024

/** Organisation logo and name shown in the sidebar and on the login page (admin only). */
export function BrandingAdmin() {
  const { data } = useBranding()
  const toast = useApp((s) => s.toast)
  const qc = useQueryClient()
  const file = useRef<HTMLInputElement>(null)
  const [name, setName] = useState('')
  const [app, setApp] = useState('')
  const [effect, setEffect] = useState<LogoEffect>('shine')
  const [preview, setPreview] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!data) return
    setName(data.org_name ?? '')
    setApp(data.app_name_custom ? data.app_name : '')
    setEffect(data.effect)
  }, [data])
  useEffect(() => () => (preview ? URL.revokeObjectURL(preview) : undefined), [preview])

  const done = (b: Branding, msg: string) => {
    qc.setQueryData(['branding'], b)
    toast(msg)
  }
  const upload = async (e: ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0]
    e.target.value = ''
    if (!f) return
    if (!['image/png', 'image/jpeg', 'image/webp'].includes(f.type)) return toast('Faqat PNG, JPEG yoki WebP rasm (SVG qabul qilinmaydi)', 'bad')
    if (f.size > MAX) return toast('Logotip 1 MB dan katta bo‘lmasin', 'bad')
    setPreview(URL.createObjectURL(f))
    setBusy(true)
    try {
      done(await api<Branding>('/branding/logo', { method: 'POST', body: f }), 'Logotip yuklandi')
      setPreview(null)
    } catch (err) {
      setPreview(null)
      toast(errorText(err), 'bad')
    } finally {
      setBusy(false)
    }
  }
  const save = async () => {
    setBusy(true)
    try {
      done(await put<Branding>('/branding', { org_name: name.trim() || null, app_name: app.trim(), effect }), 'Saqlandi')
    } catch (err) {
      toast(errorText(err), 'bad')
    } finally {
      setBusy(false)
    }
  }
  const remove = async () => {
    if (!confirm('Logotipni o‘chirib, standart belgiga qaytarilsinmi?')) return
    setBusy(true)
    try {
      done(await del<Branding>('/branding/logo'), 'Logotip o‘chirildi')
    } catch (err) {
      toast(errorText(err), 'bad')
    } finally {
      setBusy(false)
    }
  }

  if (!data) return <Spinner />
  const src = preview ?? logoUrl(data)
  const dirty = (data.org_name ?? '') !== name.trim() || (data.app_name_custom ? data.app_name : '') !== app.trim() || data.effect !== effect
  return (
    <div className="grid gap-4 lg:grid-cols-[1.2fr_1fr]">
      <Card title="Logotip">
        <div className="grid gap-4 sm:grid-cols-2">
          {/* the same logo on a dark and on a light surface, as it will appear */}
          <div className="grid place-items-center gap-3 rounded-xl bg-[#0B0E14] p-6 ring-1 ring-white/10">
            <BrandLogo size={112} src={src} effect={effect} />
            <span className="text-[11px] text-white/60">Qorong‘i mavzu</span>
          </div>
          <div className="grid place-items-center gap-3 rounded-xl bg-[#eef1f6] p-6 ring-1 ring-black/5">
            <BrandLogo size={112} src={src} effect={effect} />
            <span className="text-[11px] text-slate-500">Yorug‘ mavzu</span>
          </div>
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-2">
          <input ref={file} type="file" accept="image/png,image/jpeg,image/webp" className="hidden" onChange={upload} data-testid="logo-file" />
          <Button variant="primary" loading={busy} onClick={() => file.current?.click()}>
            <Upload className="h-4 w-4" /> {data.has_logo ? 'Logotipni almashtirish' : 'Logotip yuklash'}
          </Button>
          {data.has_logo && (
            <Button variant="ghost" disabled={busy} onClick={remove}>
              <Trash2 className="h-4 w-4" /> O‘chirish
            </Button>
          )}
        </div>
        <p className="mt-3 text-[12px] text-muted">
          PNG, JPEG yoki WebP, 1 MB gacha. Eng chiroylisi — <b>shaffof fonli PNG</b>, kvadrat (masalan 512×512): yaltiroq effekt aynan logotip shakli bo‘ylab o‘tadi.
        </p>
      </Card>

      <Card title="Ko‘rinish">
        <div className="space-y-4">
          <Field
            label="Tizim nomi"
            hint="Brauzer sarlavhasi, sidebar, kirish sahifasi, PDF hisobotlar, bildirishnomalar va MFA ilovasida chiqadi. Bo‘sh qoldirilsa — “Infra3D”. 40 belgigacha."
          >
            <Input value={app} maxLength={40} placeholder="Infra3D" onChange={(e) => setApp(e.target.value)} data-testid="app-name" />
          </Field>
          <Field label="Tashkilot nomi" hint="Sidebar va kirish sahifasida logotip yonida chiqadi. Bo‘sh qoldirilsa, tizim nomi chiqadi.">
            <Input value={name} maxLength={80} placeholder="Masalan: “Shirin” qandolat zavodi" onChange={(e) => setName(e.target.value)} />
          </Field>
          <div>
            <span className="label">Effekt</span>
            <div className="grid gap-2 sm:grid-cols-3">
              {effects.map((e) => (
                <button
                  key={e.id}
                  type="button"
                  onClick={() => setEffect(e.id)}
                  className={clsx(
                    'flex flex-col items-center gap-2 rounded-xl border p-3 text-center transition-colors',
                    effect === e.id ? 'border-accent/60 bg-accent/10' : 'border-line hover:bg-panel2',
                  )}
                  aria-pressed={effect === e.id}
                  data-testid={`effect-${e.id}`}
                >
                  <BrandLogo size={48} src={src} effect={e.id} />
                  <span className="flex items-center gap-1 text-[12px] font-medium">
                    <e.icon className="h-3.5 w-3.5 text-accent" /> {e.label}
                  </span>
                  <span className="text-[10.5px] leading-snug text-muted">{e.hint}</span>
                </button>
              ))}
            </div>
          </div>
          <Notice>Harakat kamaytirilgan tizimlarda (prefers-reduced-motion) animatsiya avtomatik o‘chadi.</Notice>
          <Button variant="primary" disabled={!dirty} loading={busy} onClick={save}>
            Saqlash
          </Button>
        </div>
      </Card>
    </div>
  )
}
