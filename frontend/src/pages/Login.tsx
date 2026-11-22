import { useState, type FormEvent, type ReactNode } from 'react'
import { ShieldCheck } from 'lucide-react'
import { ApiError, post, setCsrf } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { useApp } from '@/lib/store'
import type { Me } from '@/lib/types'
import { Button, ErrorBox, Field, Input } from '@/components/ui'
import { BrandLogo } from '@/components/BrandLogo'
import { appName, useBranding } from '@/lib/branding'

function Shell({ children, title }: { children: ReactNode; title: string }) {
  const t = useT()
  const { data: branding } = useBranding()
  return (
    <div className="flex min-h-full items-center justify-center bg-[radial-gradient(ellipse_at_top,rgb(var(--accent)/0.15),transparent_60%)] p-6">
      <div className="glass w-full max-w-sm rounded-2xl p-6 shadow-2xl">
        <div className="mb-6 flex flex-col items-center gap-3 text-center">
          <BrandLogo size={88} />
          <div>
            <div className="text-lg font-semibold tracking-tight">{branding?.org_name ?? appName(branding)}</div>
            <div className="text-[12px] text-muted">{branding?.org_name ? `${appName(branding)} · ${t('app_tagline')}` : t('app_tagline')}</div>
          </div>
        </div>
        <h1 className="mb-4 text-sm font-semibold">{title}</h1>
        {children}
      </div>
    </div>
  )
}

export function LoginPage() {
  const t = useT()
  const setMe = useApp((s) => s.setMe)
  const [username, setU] = useState('')
  const [password, setP] = useState('')
  const [code, setCode] = useState('')
  const [mfa, setMfa] = useState(false)
  const [err, setErr] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  const finish = (m: Me) => {
    setCsrf(m.csrf)
    setMe(m)
  }
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setErr(null)
    setBusy(true)
    try {
      if (!mfa) {
        const r = await post<{ mfa_required: boolean; user?: Me }>('/auth/login', { username, password })
        if (r.mfa_required) setMfa(true)
        else if (r.user) finish(r.user)
      } else {
        const r = await post<{ user: Me }>('/auth/mfa', { code })
        finish(r.user)
      }
    } catch (e) {
      if (e instanceof ApiError && e.code === 'unauthenticated' && mfa) setMfa(false)
      setErr(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Shell title={t('login_title')}>
      <form onSubmit={submit} className="space-y-3">
        {!mfa ? (
          <>
            <Field label={t('username')}>
              <Input autoFocus autoComplete="username" value={username} onChange={(e) => setU(e.target.value)} required />
            </Field>
            <Field label={t('password')}>
              <Input type="password" autoComplete="current-password" value={password} onChange={(e) => setP(e.target.value)} required />
            </Field>
          </>
        ) : (
          <Field label={t('mfa_code')}>
            <Input autoFocus inputMode="numeric" autoComplete="one-time-code" maxLength={6} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))} required />
          </Field>
        )}
        <ErrorBox error={err} />
        <Button variant="primary" className="w-full" loading={busy} type="submit">
          {mfa ? (
            <>
              <ShieldCheck className="h-4 w-4" /> {t('verify')}
            </>
          ) : (
            t('sign_in')
          )}
        </Button>
      </form>
    </Shell>
  )
}

export function ChangePasswordForm({ onDone }: { onDone?: () => void }) {
  const setMe = useApp((s) => s.setMe)
  const toast = useApp((s) => s.toast)
  const [cur, setCur] = useState('')
  const [n1, setN1] = useState('')
  const [n2, setN2] = useState('')
  const [err, setErr] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setErr(null)
    if (n1 !== n2) return setErr(new Error('Yangi parollar mos emas'))
    setBusy(true)
    try {
      const m = await post<Me>('/auth/password', { current: cur, new: n1 })
      setCsrf(m.csrf)
      setMe(m)
      toast('Parol almashtirildi')
      setCur('')
      setN1('')
      setN2('')
      onDone?.()
    } catch (e) {
      setErr(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <form onSubmit={submit} className="space-y-3">
      <Field label="Joriy parol">
        <Input type="password" autoComplete="current-password" value={cur} onChange={(e) => setCur(e.target.value)} required />
      </Field>
      <Field label="Yangi parol" hint="Kamida 12 belgi va 3 turdagi belgi: katta, kichik harf, raqam, maxsus belgi">
        <Input type="password" autoComplete="new-password" value={n1} onChange={(e) => setN1(e.target.value)} required minLength={12} />
      </Field>
      <Field label="Yangi parol (takror)">
        <Input type="password" autoComplete="new-password" value={n2} onChange={(e) => setN2(e.target.value)} required minLength={12} />
      </Field>
      <ErrorBox error={err} />
      <Button variant="primary" type="submit" loading={busy}>
        Parolni almashtirish
      </Button>
    </form>
  )
}

export function ChangePasswordPage({ forced }: { forced?: boolean }) {
  return (
    <Shell title={forced ? 'Birinchi kirish: parolni almashtiring' : 'Parolni almashtirish'}>
      <ChangePasswordForm />
    </Shell>
  )
}
