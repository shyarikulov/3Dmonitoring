import { useState } from 'react'
import { post, setCsrf, get, errorText } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { useApp } from '@/lib/store'
import type { Me } from '@/lib/types'
import { Badge, Button, Card, ErrorBox, Field, Input, KV, Notice, PageHeader, Select } from '@/components/ui'
import { ChangePasswordForm } from './Login'

export default function SettingsPage() {
  const t = useT()
  const { me, setMe, lang, setLang, theme, setTheme, toast } = useApp()
  const [setup, setSetup] = useState<{ secret: string; uri: string } | null>(null)
  const [code, setCode] = useState('')
  const [pw, setPw] = useState('')
  const [err, setErr] = useState<unknown>(null)
  const refresh = async () => {
    const m = await get<Me>('/auth/me')
    setCsrf(m.csrf)
    setMe(m)
  }
  const start = async () => {
    setErr(null)
    try {
      setSetup(await post('/auth/mfa/setup'))
    } catch (e) {
      setErr(e)
    }
  }
  const enable = async () => {
    setErr(null)
    try {
      await post('/auth/mfa/enable', { code })
      setSetup(null)
      setCode('')
      await refresh()
      toast('MFA yoqildi')
    } catch (e) {
      setErr(e)
    }
  }
  const disable = async () => {
    setErr(null)
    try {
      await post('/auth/mfa/disable', { password: pw })
      setPw('')
      await refresh()
      toast('MFA o‘chirildi')
    } catch (e) {
      toast(errorText(e), 'bad')
    }
  }
  return (
    <div className="space-y-4">
      <PageHeader title={t('nav_settings')} />
      <div className="grid gap-4 lg:grid-cols-3">
        <Card title="Profil va interfeys">
          <KV k="Login" v={me?.username} />
          <KV k="Rol" v={me?.role} />
          <div className="mt-3 grid grid-cols-2 gap-3">
            <Field label={t('language')}>
              <Select value={lang} onChange={(e) => setLang(e.target.value as 'uz' | 'en')}>
                <option value="uz">O‘zbekcha (lotin)</option>
                <option value="en">English</option>
              </Select>
            </Field>
            <Field label={t('theme')}>
              <Select value={theme} onChange={(e) => setTheme(e.target.value as 'dark' | 'light')}>
                <option value="dark">{t('theme_dark')}</option>
                <option value="light">{t('theme_light')}</option>
              </Select>
            </Field>
          </div>
        </Card>
        <Card title="Parolni almashtirish">
          <ChangePasswordForm />
        </Card>
        <Card title={<span className="flex items-center gap-2">Ikki bosqichli autentifikatsiya (TOTP) {me?.mfa_enabled ? <Badge color="#42D6A0">yoqilgan</Badge> : <Badge color="#FFB454">yo‘q</Badge>}</span>}>
          {me?.mfa_enabled ? (
            <div className="space-y-3">
              <Notice>Har kirishda autentifikator ilovasidagi 6 xonali kod so‘raladi.</Notice>
              <Field label="O‘chirish uchun parolingiz">
                <Input type="password" value={pw} onChange={(e) => setPw(e.target.value)} />
              </Field>
              <Button variant="danger" disabled={!pw} onClick={disable}>
                MFA ni o‘chirish
              </Button>
            </div>
          ) : !setup ? (
            <div className="space-y-3">
              <p className="text-[12px] text-muted">Google Authenticator, Microsoft Authenticator, FreeOTP yoki boshqa TOTP ilovasi bilan ishlaydi. Internet talab qilinmaydi.</p>
              <Button variant="primary" onClick={start}>
                MFA ni sozlash
              </Button>
            </div>
          ) : (
            <div className="space-y-3">
              <p className="text-[12px]">Ilovada “kalitni qo‘lda kiritish” ni tanlang va quyidagi kalitni kiriting (vaqtga asoslangan, 6 raqam, 30 s):</p>
              <div className="select-all break-all rounded-md bg-panel2 p-2 font-mono text-[13px] tracking-wider">{setup.secret.match(/.{1,4}/g)?.join(' ')}</div>
              <details className="text-[11px] text-muted">
                <summary className="cursor-pointer">otpauth URI</summary>
                <div className="select-all break-all font-mono">{setup.uri}</div>
              </details>
              <Field label="Ilovadagi kod">
                <Input inputMode="numeric" maxLength={6} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))} />
              </Field>
              <div className="flex gap-2">
                <Button onClick={() => setSetup(null)}>Bekor qilish</Button>
                <Button variant="primary" disabled={code.length !== 6} onClick={enable}>
                  Tasdiqlash va yoqish
                </Button>
              </div>
            </div>
          )}
          <div className="mt-3">
            <ErrorBox error={err} />
          </div>
        </Card>
      </div>
    </div>
  )
}
