import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { Plus, Send, Trash2, Pencil, RefreshCw, Play, Download, Link2, PhoneCall, Upload } from 'lucide-react'
import { del, get, post, postForBlob, put, errorText } from '@/lib/api'
import { deviceTypeLabel } from '@/lib/i18n'
import { ago, fmtTime } from '@/lib/format'
import { useApp } from '@/lib/store'
import type { Building } from '@/lib/types'
import { Badge, Button, Card, Check, Empty, ErrorBox, Field, Input, Modal, Notice, Select, Spinner } from '@/components/ui'

function useAct() {
  const qc = useQueryClient()
  const toast = useApp((s) => s.toast)
  const run = async (fn: () => Promise<unknown>, ok: string, keys: string[]) => {
    try {
      await fn()
      keys.forEach((k) => qc.invalidateQueries({ queryKey: [k] }))
      toast(ok)
      return true
    } catch (e) {
      toast(errorText(e), 'bad')
      return false
    }
  }
  return run
}

// ======================= Notifications =======================

interface Channel {
  id: number
  name: string
  kind: 'telegram' | 'email' | 'webhook' | 'voice'
  audio_sec?: number
  enabled: boolean
  rules: number
  last_sent: string | null
  last_error: string | null
  config: Record<string, any>
}
interface Rule {
  id: number
  name: string
  channel_id: number
  channel_name: string
  min_severity: string
  device_types: string[]
  building_id: number | null
  floor_id: number | null
  notify_resolved: boolean
  repeat_min: number
  include_simulated: boolean
  enabled: boolean
}
interface LogRow {
  id: number
  at: string
  channel_name: string | null
  kind: string
  status: 'sent' | 'failed'
  error: string | null
  message: string
  alert_ids: number[]
}

const kindLabel = { telegram: 'Telegram', email: 'E-mail (SMTP)', webhook: 'Webhook', voice: 'Qo‘ng‘iroq (ATS)' }
const sevLabel: Record<string, string> = { critical: 'Kritik', high: 'Yuqori va undan', medium: 'O‘rta va undan', low: 'Past va undan', info: 'Barchasi' }

export function NotifyAdmin() {
  const run = useAct()
  const { data: chans } = useQuery({ queryKey: ['notify-channels'], queryFn: () => get<Channel[]>('/notify/channels') })
  const { data: rules } = useQuery({ queryKey: ['notify-rules'], queryFn: () => get<Rule[]>('/notify/rules') })
  const { data: log } = useQuery({ queryKey: ['notify-log'], queryFn: () => get<LogRow[]>('/notify/log?limit=50'), refetchInterval: 15_000 })
  const { data: settings } = useQuery({ queryKey: ['notify-settings'], queryFn: () => get<{ hold_sec: number; public_url: string | null }>('/notify/settings') })
  const [chForm, setChForm] = useState<Channel | 'new' | null>(null)
  const [ruleForm, setRuleForm] = useState<Rule | 'new' | null>(null)
  const [st, setSt] = useState({ hold_sec: 60, public_url: '' })
  const [testing, setTesting] = useState<number | null>(null)
  useEffect(() => {
    if (settings) setSt({ hold_sec: settings.hold_sec, public_url: settings.public_url ?? '' })
  }, [settings])

  const test = async (c: Channel) => {
    setTesting(c.id)
    await run(
      () => post(`/notify/channels/${c.id}/test`),
      c.kind === 'voice' ? `Sinov qo‘ng‘irog‘i amalga oshdi: ${c.config.numbers?.[0]} javob berdi` : `Sinov xabari yuborildi: ${c.name}`,
      ['notify-log', 'notify-channels'],
    )
    setTesting(null)
  }

  return (
    <div className="space-y-4">
      <Notice>
        Hodisa ochilgach tizim <b>{st.hold_sec} s</b> kutadi: shu vaqt ichida o‘zi tiklangan uzilishlar xabar qilinmaydi, bitta switch o‘chganda unga ulangan qurilmalar{' '}
        <b>bitta xabarga</b> guruhlanadi. Bir siklda 10 dan ortiq hodisa bo‘lsa, ular bitta xulosa xabariga yig‘iladi. Simulyatsiya hodisalari faqat qoidada ruxsat berilsa yuboriladi.
      </Notice>
      <Card title="Umumiy sozlamalar">
        <div className="grid gap-3 md:grid-cols-3">
          <Field label="Kutish oynasi, soniya" hint="0–900. Qisqa uzilishlarni filtrlaydi.">
            <Input type="number" min={0} max={900} value={st.hold_sec} onChange={(e) => setSt({ ...st, hold_sec: Number(e.target.value) })} />
          </Field>
          <Field label="Tizim manzili (xabardagi havola uchun)" hint="masalan https://noc.zavod.local:9443" className="md:col-span-2">
            <Input value={st.public_url} onChange={(e) => setSt({ ...st, public_url: e.target.value })} />
          </Field>
        </div>
        <Button size="sm" className="mt-3" onClick={() => run(() => put('/notify/settings', st), 'Saqlandi', ['notify-settings'])}>
          Saqlash
        </Button>
      </Card>

      <Card
        title="Kanallar"
        actions={
          <Button size="sm" variant="primary" onClick={() => setChForm('new')}>
            <Plus className="h-3.5 w-3.5" /> Kanal
          </Button>
        }
        bodyClass="p-0"
      >
        {!chans ? (
          <Spinner />
        ) : chans.length === 0 ? (
          <Empty text="Kanal yo‘q. Telegram guruhi, e-mail, webhook yoki ATS orqali qo‘ng‘iroq qo‘shing." />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-line">
                <th className="th">Nomi</th>
                <th className="th">Turi</th>
                <th className="th">Manzil</th>
                <th className="th">Oxirgi yuborilgan</th>
                <th className="th">Holat</th>
                <th className="th" />
              </tr>
            </thead>
            <tbody>
              {chans.map((c) => (
                <tr key={c.id} className="border-b border-line/50">
                  <td className="td font-medium">{c.name}</td>
                  <td className="td">{kindLabel[c.kind]}</td>
                  <td className="td text-[12px] text-muted">
                    {c.kind === 'telegram' && `chat ${c.config.chat_id} · token ${c.config.bot_token}`}
                    {c.kind === 'email' && `${c.config.host}:${c.config.port} → ${(c.config.to ?? []).join(', ')}`}
                    {c.kind === 'webhook' && c.config.url}
                    {c.kind === 'voice' && (
                      <>
                        ext {c.config.sip_user}@{c.config.sip_host} → {(c.config.numbers ?? []).join(' → ')}
                        <div className="text-[11px]">
                          {c.config.require_ack ? '1 bosilguncha navbat bilan' : 'birinchi javob bergangacha'} · {c.config.rounds} aylana ·{' '}
                          {c.audio_sec ? `yozuv ${c.audio_sec.toFixed(1)} s` : 'standart signal'}
                        </div>
                      </>
                    )}
                  </td>
                  <td className="td text-[12px]">{c.last_sent ? ago(c.last_sent) : '—'}</td>
                  <td className="td">
                    {!c.enabled ? <Badge color="#64748b">o‘chiq</Badge> : c.last_error ? <Badge color="#FF5D62" >xato</Badge> : <Badge color="#42D6A0">faol</Badge>}
                    {c.last_error && <div className="mt-0.5 max-w-xs truncate text-[11px] text-red-400" title={c.last_error}>{c.last_error}</div>}
                  </td>
                  <td className="td whitespace-nowrap text-right">
                    <Button size="sm" loading={testing === c.id} onClick={() => test(c)}>
                      <Send className="h-3.5 w-3.5" /> Sinov
                    </Button>{' '}
                    <Button size="sm" variant="ghost" onClick={() => setChForm(c)}>
                      <Pencil className="h-3.5 w-3.5" />
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => confirm(`"${c.name}" kanali va uning qoidalari o‘chirilsinmi?`) && run(() => del(`/notify/channels/${c.id}`), 'O‘chirildi', ['notify-channels', 'notify-rules'])}>
                      <Trash2 className="h-3.5 w-3.5 text-red-500" />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>

      <Card
        title="Qoidalar (qaysi hodisa qaysi kanalga)"
        actions={
          <Button size="sm" variant="primary" disabled={!chans?.length} onClick={() => setRuleForm('new')}>
            <Plus className="h-3.5 w-3.5" /> Qoida
          </Button>
        }
        bodyClass="p-0"
      >
        {!rules ? (
          <Spinner />
        ) : rules.length === 0 ? (
          <Empty text="Qoida yo‘q — hech qanday xabar yuborilmaydi." />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-line">
                <th className="th">Nomi</th>
                <th className="th">Kanal</th>
                <th className="th">Daraja</th>
                <th className="th">Qurilmalar</th>
                <th className="th">Qo‘shimcha</th>
                <th className="th" />
              </tr>
            </thead>
            <tbody>
              {rules.map((r) => (
                <tr key={r.id} className="border-b border-line/50">
                  <td className="td font-medium">
                    {r.name} {!r.enabled && <Badge color="#64748b">o‘chiq</Badge>}
                  </td>
                  <td className="td">{r.channel_name}</td>
                  <td className="td">{sevLabel[r.min_severity]}</td>
                  <td className="td text-[12px]">{r.device_types.length ? r.device_types.map((t) => deviceTypeLabel[t] ?? t).join(', ') : 'barchasi'}</td>
                  <td className="td text-[12px] text-muted">
                    {[r.notify_resolved && 'tiklanish', r.repeat_min > 0 && `eslatma ${r.repeat_min} daq`, r.include_simulated && 'simulyatsiya', r.building_id && 'bino filtri', r.floor_id && 'qavat filtri']
                      .filter(Boolean)
                      .join(' · ') || '—'}
                  </td>
                  <td className="td whitespace-nowrap text-right">
                    <Button size="sm" variant="ghost" onClick={() => setRuleForm(r)}>
                      <Pencil className="h-3.5 w-3.5" />
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => confirm('Qoida o‘chirilsinmi?') && run(() => del(`/notify/rules/${r.id}`), 'O‘chirildi', ['notify-rules'])}>
                      <Trash2 className="h-3.5 w-3.5 text-red-500" />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>

      <Card title="Yuborilgan xabarlar jurnali" bodyClass="p-0">
        {!log ? (
          <Spinner />
        ) : log.length === 0 ? (
          <Empty text="Hali xabar yuborilmagan" />
        ) : (
          <div className="max-h-96 overflow-y-auto">
            {log.map((l) => (
              <details key={l.id} className="border-b border-line/50 px-4 py-2">
                <summary className="flex cursor-pointer items-center gap-2 text-[12px]">
                  <Badge color={l.status === 'sent' ? '#42D6A0' : '#FF5D62'}>{l.status === 'sent' ? 'yuborildi' : 'xato'}</Badge>
                  <span className="text-muted">{fmtTime(l.at)}</span>
                  <span>{l.channel_name ?? '—'}</span>
                  <Badge color="#38bdf8">{l.kind}</Badge>
                  <span className="truncate">{l.message.split('\n')[0]}</span>
                </summary>
                {l.error && <div className="mt-1 text-[11px] text-red-400">{l.error}</div>}
                <pre className="mt-1 whitespace-pre-wrap rounded bg-panel2 p-2 text-[11px]">{l.message}</pre>
              </details>
            ))}
          </div>
        )}
      </Card>
      <ChannelForm v={chForm} onClose={() => setChForm(null)} />
      <RuleForm v={ruleForm} channels={chans ?? []} onClose={() => setRuleForm(null)} />
    </div>
  )
}

function ChannelForm({ v, onClose }: { v: Channel | 'new' | null; onClose: () => void }) {
  const run = useAct()
  const [name, setName] = useState('')
  const [kind, setKind] = useState<Channel['kind']>('telegram')
  const [enabled, setEnabled] = useState(true)
  const [c, setC] = useState<Record<string, any>>({})
  const [err, setErr] = useState<unknown>(null)
  const edit = v && v !== 'new'
  useEffect(() => {
    setErr(null)
    if (edit) {
      setName(v.name)
      setKind(v.kind)
      setEnabled(v.enabled)
      const cfg = { ...v.config }
      delete cfg.bot_token
      if (v.kind === 'webhook') cfg.url = ''
      setC({ ...cfg, to: (v.config.to ?? []).join(', '), numbers: (v.config.numbers ?? []).join('\n') })
    } else {
      setName('')
      setKind('telegram')
      setEnabled(true)
      setC({ port: 587, security: 'starttls', sip_port: 5060, ring_sec: 30, rounds: 2, require_ack: true })
    }
  }, [v]) // eslint-disable-line react-hooks/exhaustive-deps
  const set = (k: string, val: unknown) => setC((s) => ({ ...s, [k]: val }))
  const save = async () => {
    const config = {
      ...c,
      port: Number(c.port) || undefined,
      to: typeof c.to === 'string' ? c.to.split(/[,;\s]+/).filter(Boolean) : c.to,
      sip_port: Number(c.sip_port) || undefined,
      ring_sec: Number(c.ring_sec) || undefined,
      rounds: Number(c.rounds) || undefined,
      numbers: typeof c.numbers === 'string' ? c.numbers.split(/[,;\n]+/).map((x: string) => x.trim()).filter(Boolean) : c.numbers,
    }
    try {
      if (edit) await put(`/notify/channels/${v.id}`, { name, enabled, config })
      else await post('/notify/channels', { name, kind, enabled, config })
      await run(async () => {}, 'Kanal saqlandi', ['notify-channels'])
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  const secretHint = edit ? 'Bo‘sh qoldirilsa, saqlangan qiymat o‘zgarmaydi' : undefined
  return (
    <Modal
      open={!!v}
      onClose={onClose}
      title={edit ? `Kanal: ${v.name}` : 'Yangi kanal'}
      footer={
        <>
          <Button onClick={onClose}>Bekor qilish</Button>
          <Button variant="primary" onClick={save}>
            Saqlash
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-3">
        <Field label="Nomi">
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="NOC Telegram guruhi" />
        </Field>
        <Field label="Turi">
          <Select value={kind} disabled={!!edit} onChange={(e) => setKind(e.target.value as Channel['kind'])}>
            {Object.entries(kindLabel).map(([k, l]) => (
              <option key={k} value={k}>
                {l}
              </option>
            ))}
          </Select>
        </Field>
        {kind === 'telegram' && (
          <>
            <Field label="Bot token" hint={secretHint ?? '@BotFather dan olinadi'} className="col-span-2">
              <Input type="password" autoComplete="off" value={c.bot_token ?? ''} onChange={(e) => set('bot_token', e.target.value)} />
            </Field>
            <Field label="Chat ID" hint="Guruh uchun -100…; botni guruhga qo‘shing">
              <Input value={c.chat_id ?? ''} onChange={(e) => set('chat_id', e.target.value)} />
            </Field>
            <Field label="API manzili (ixtiyoriy)" hint="Proksi orqali bo‘lsa">
              <Input value={c.api_base ?? ''} onChange={(e) => set('api_base', e.target.value)} placeholder="https://api.telegram.org" />
            </Field>
            <div className="col-span-2">
              <Notice tone="warn">Telegram internet orqali ishlaydi. Tarmoq yopiq bo‘lsa, ichki SMTP server yoki webhook ishlating.</Notice>
            </div>
          </>
        )}
        {kind === 'email' && (
          <>
            <Field label="SMTP server">
              <Input value={c.host ?? ''} onChange={(e) => set('host', e.target.value)} placeholder="mail.zavod.local" />
            </Field>
            <Field label="Port">
              <Input type="number" value={c.port ?? 587} onChange={(e) => set('port', e.target.value)} />
            </Field>
            <Field label="Xavfsizlik">
              <Select value={c.security ?? 'starttls'} onChange={(e) => set('security', e.target.value)}>
                <option value="starttls">STARTTLS</option>
                <option value="tls">TLS (465)</option>
                <option value="none">Shifrsiz (faqat ichki relay)</option>
              </Select>
            </Field>
            <Field label="Login (ixtiyoriy)">
              <Input value={c.username ?? ''} onChange={(e) => set('username', e.target.value)} autoComplete="off" />
            </Field>
            <Field label="Parol" hint={secretHint}>
              <Input type="password" value={c.password ?? ''} onChange={(e) => set('password', e.target.value)} autoComplete="new-password" />
            </Field>
            <Field label="Jo‘natuvchi (From)">
              <Input value={c.from ?? ''} onChange={(e) => set('from', e.target.value)} placeholder="NOC <noc@zavod.uz>" />
            </Field>
            <Field label="Qabul qiluvchilar" hint="vergul bilan" className="col-span-2">
              <Input value={c.to ?? ''} onChange={(e) => set('to', e.target.value)} placeholder="it@zavod.uz, smena@zavod.uz" />
            </Field>
            <div className="col-span-2">
              <Check label="Sertifikatni tekshirmaslik (ichki self-signed server)" checked={!!c.skip_verify} onChange={(x) => set('skip_verify', x)} />
            </div>
          </>
        )}
        {kind === 'webhook' && (
          <>
            <Field label="URL" hint={secretHint ?? 'POST JSON yuboriladi'} className="col-span-2">
              <Input value={c.url ?? ''} onChange={(e) => set('url', e.target.value)} placeholder="https://hooks.zavod.local/noc" />
            </Field>
            <Field label="HMAC kalit (ixtiyoriy)" hint="X-Infra3d-Signature: sha256=…" className="col-span-2">
              <Input type="password" value={c.secret ?? ''} onChange={(e) => set('secret', e.target.value)} autoComplete="off" />
            </Field>
          </>
        )}
        {kind === 'voice' && (
          <>
            <div className="col-span-2">
              <Notice>
                Tizim ATS’ga oddiy IP telefon kabi <b>alohida extension</b> bilan ulanadi va hodisa ochilganda mas’ul xodimga qo‘ng‘iroq qiladi. Grandstream UCM’da: extension
                yarating (masalan 6099), <b>NAT</b> va <b>DTMF: RFC4733</b> yoqing, kodek PCMU/PCMA, mobil raqamlarga chiqish uchun chiquvchi yo‘nalish huquqini bering.
                Qaysi hodisalarda qo‘ng‘iroq qilinishini “Qoidalar”da belgilang (masalan, faqat kritik). Tiklanish xabari uchun qo‘ng‘iroq qilinmaydi.
              </Notice>
            </div>
            <Field label="ATS manzili" hint="IP yoki host nomi">
              <Input value={c.sip_host ?? ''} onChange={(e) => set('sip_host', e.target.value)} placeholder="192.168.1.10" />
            </Field>
            <Field label="SIP port (UDP)">
              <Input type="number" value={c.sip_port ?? 5060} onChange={(e) => set('sip_port', e.target.value)} />
            </Field>
            <Field label="Extension" hint="tizim uchun ochilgan abonent raqami">
              <Input value={c.sip_user ?? ''} onChange={(e) => set('sip_user', e.target.value)} placeholder="6099" autoComplete="off" />
            </Field>
            <Field label="SIP parol" hint={secretHint ?? 'extension sozlamasidagi SIP/IAX parol'}>
              <Input type="password" value={c.sip_password ?? ''} onChange={(e) => set('sip_password', e.target.value)} autoComplete="new-password" />
            </Field>
            <Field
              label="Mas’ul xodimlar raqamlari"
              hint="Har bir qatorda bitta raqam, shu tartibda qo‘ng‘iroq qilinadi. Raqam stol telefonidan qanday terilsa shunday yozing (ichki: 101, mobil: chiquvchi prefiks bilan)."
              className="col-span-2"
            >
              <textarea
                className="input min-h-[84px] w-full font-mono text-[13px]"
                value={c.numbers ?? ''}
                onChange={(e) => set('numbers', e.target.value)}
                placeholder={'101\n0901234567'}
              />
            </Field>
            <Field label="Jiringlash, soniya" hint="10–90">
              <Input type="number" min={10} max={90} value={c.ring_sec ?? 30} onChange={(e) => set('ring_sec', e.target.value)} />
            </Field>
            <Field label="Ro‘yxatni necha marta aylanish" hint="1–5, oraliq 30 s">
              <Input type="number" min={1} max={5} value={c.rounds ?? 2} onChange={(e) => set('rounds', e.target.value)} />
            </Field>
            <div className="col-span-2">
              <Check
                label="Kimdir telefonda 1 ni bosmaguncha keyingi raqamga o‘tish (1 bosilsa, hodisa tizimda tasdiqlanadi)"
                checked={!!c.require_ack}
                onChange={(x) => set('require_ack', x)}
              />
            </div>
            <div className="col-span-2">
              {edit ? (
                <VoicePrompt channel={v} />
              ) : (
                <Notice>Ovozli xabar yozuvini kanal saqlangandan keyin yuklash mumkin. Yozuv bo‘lmasa, qo‘ng‘iroqda signal ovozi chalinadi.</Notice>
              )}
            </div>
          </>
        )}
        <div className="col-span-2">
          <Check label="Yoqilgan" checked={enabled} onChange={setEnabled} />
        </div>
      </div>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

/** Recorded voice prompt of a phone-call channel: listen, upload a WAV, revert to the signal. */
function VoicePrompt({ channel }: { channel: Channel }) {
  const run = useAct()
  const [ver, setVer] = useState(0)
  const [sec, setSec] = useState(channel.audio_sec ?? 0)
  const [busy, setBusy] = useState(false)
  const upload = async (f: File | undefined) => {
    if (!f) return
    setBusy(true)
    const ok = await run(
      async () => {
        const r = JSON.parse(await (await postForBlob(`/notify/channels/${channel.id}/audio`, f)).text()) as { seconds: number }
        setSec(r.seconds)
      },
      'Ovozli xabar yuklandi',
      ['notify-channels'],
    )
    if (ok) setVer((x) => x + 1)
    setBusy(false)
  }
  const remove = async () => {
    if (await run(() => del(`/notify/channels/${channel.id}/audio`), 'Yozuv o‘chirildi, signal ovozi ishlatiladi', ['notify-channels'])) {
      setSec(0)
      setVer((x) => x + 1)
    }
  }
  return (
    <div className="rounded-lg border border-line p-3" data-testid="voice-prompt">
      <div className="mb-2 flex items-center gap-2 text-[13px] font-medium">
        <PhoneCall className="h-4 w-4" /> Telefonda eshitiladigan xabar
        <Badge color={sec ? '#42D6A0' : '#64748b'}>{sec ? `yozuv · ${sec.toFixed(1)} s` : 'standart signal'}</Badge>
      </div>
      <audio key={ver} controls preload="none" className="h-9 w-full" src={`/api/notify/channels/${channel.id}/audio?v=${ver}`} />
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <label
          className={`inline-flex h-7 cursor-pointer items-center gap-1.5 rounded-lg border border-line bg-panel px-2.5 text-xs font-medium hover:border-accent/40 hover:bg-panel2 ${busy ? 'pointer-events-none opacity-60' : ''}`}
        >
          <Upload className="h-3.5 w-3.5" /> WAV yuklash
          <input type="file" accept=".wav,audio/wav,audio/x-wav" className="hidden" onChange={(e) => upload(e.target.files?.[0])} />
        </label>
        {sec > 0 && (
          <Button size="sm" variant="ghost" onClick={remove}>
            <Trash2 className="h-3.5 w-3.5 text-red-500" /> Yozuvni o‘chirish
          </Button>
        )}
      </div>
      <p className="mt-2 text-[11px] text-muted">
        Masalan: “Diqqat! Monitoring tizimida nosozlik. Tasdiqlash uchun 1 ni bosing.” Telefonda yozib, WAV (PCM, 60 soniyagacha) qilib yuklang. Tasdiqlash talab
        qilinsa, xabar 1 bosilguncha (ko‘pi bilan 45 s) takrorlanadi, aks holda bir marta eshittiriladi.
      </p>
    </div>
  )
}

const ruleTypes = ['ip_camera', 'nvr', 'switch', 'router', 'firewall', 'access_point', 'desktop', 'printer', 'windows_server', 'linux_server', 'ups', 'ip_phone']

function RuleForm({ v, channels, onClose }: { v: Rule | 'new' | null; channels: Channel[]; onClose: () => void }) {
  const run = useAct()
  const { data: buildings } = useQuery({ queryKey: ['buildings'], queryFn: () => get<Building[]>('/buildings'), enabled: !!v })
  const empty = { name: '', channel_id: 0, min_severity: 'high', device_types: [] as string[], building_id: null as number | null, floor_id: null as number | null, notify_resolved: true, repeat_min: 0, include_simulated: false, enabled: true }
  const [f, setF] = useState(empty)
  const [err, setErr] = useState<unknown>(null)
  useEffect(() => {
    setErr(null)
    if (v && v !== 'new') setF({ ...empty, ...v })
    else setF({ ...empty, channel_id: channels[0]?.id ?? 0 })
  }, [v]) // eslint-disable-line react-hooks/exhaustive-deps
  const save = async () => {
    try {
      if (v && v !== 'new') await put(`/notify/rules/${v.id}`, f)
      else await post('/notify/rules', f)
      await run(async () => {}, 'Qoida saqlandi', ['notify-rules'])
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  const toggle = (t: string) => setF({ ...f, device_types: f.device_types.includes(t) ? f.device_types.filter((x) => x !== t) : [...f.device_types, t] })
  return (
    <Modal
      open={!!v}
      onClose={onClose}
      wide
      title={v && v !== 'new' ? `Qoida: ${v.name}` : 'Yangi qoida'}
      footer={
        <>
          <Button onClick={onClose}>Bekor qilish</Button>
          <Button variant="primary" onClick={save}>
            Saqlash
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-3 gap-3">
        <Field label="Nomi">
          <Input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} placeholder="Kameralar — smena guruhi" />
        </Field>
        <Field label="Kanal">
          <Select value={f.channel_id} onChange={(e) => setF({ ...f, channel_id: Number(e.target.value) })}>
            {channels.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Minimal daraja">
          <Select value={f.min_severity} onChange={(e) => setF({ ...f, min_severity: e.target.value })}>
            {Object.entries(sevLabel).map(([k, l]) => (
              <option key={k} value={k}>
                {l}
              </option>
            ))}
          </Select>
        </Field>
        <div className="col-span-3">
          <span className="label">Qurilma turlari (hech biri tanlanmasa — barchasi)</span>
          <div className="flex flex-wrap gap-1">
            {ruleTypes.map((t) => (
              <button key={t} onClick={() => toggle(t)} className={`rounded border px-2 py-0.5 text-[11px] ${f.device_types.includes(t) ? 'border-accent bg-accent/15 text-accent' : 'border-line text-muted'}`}>
                {deviceTypeLabel[t]}
              </button>
            ))}
          </div>
          <div className="mt-1 text-[11px] text-muted">Switch o‘chib, unga ulangan kameralar uzilsa — “IP kamera” qoidasi ham shu switch xabarini oladi.</div>
        </div>
        <Field label="Bino (ixtiyoriy)">
          <Select value={f.building_id ?? ''} onChange={(e) => setF({ ...f, building_id: Number(e.target.value) || null, floor_id: null })}>
            <option value="">barcha binolar</option>
            {buildings?.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Takroriy eslatma, daqiqa" hint="0 — o‘chiq; tasdiqlanmagan hodisa uchun">
          <Input type="number" min={0} max={1440} value={f.repeat_min} onChange={(e) => setF({ ...f, repeat_min: Number(e.target.value) })} />
        </Field>
        <div className="flex flex-col justify-end gap-1">
          <Check label="Tiklanganda xabar berish" checked={f.notify_resolved} onChange={(x) => setF({ ...f, notify_resolved: x })} />
          <Check label="Simulyatsiya hodisalari ham" checked={f.include_simulated} onChange={(x) => setF({ ...f, include_simulated: x })} />
          <Check label="Yoqilgan" checked={f.enabled} onChange={(x) => setF({ ...f, enabled: x })} />
        </div>
      </div>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

// ======================= Zabbix =======================

type IntegrationKind = 'zabbix' | 'uptime_kuma'
const kindName: Record<IntegrationKind, string> = { zabbix: 'Zabbix', uptime_kuma: 'Uptime Kuma' }

interface Integration {
  id: number
  kind: IntegrationKind
  name: string
  url: string
  verify_tls: boolean
  interval_sec: number
  enabled: boolean
  is_simulated: boolean
  version: string | null
  last_sync_at: string | null
  last_ok_at: string | null
  last_error: string | null
  hosts_total: number
  hosts_matched: number
  devices: number
}
interface ZHost {
  hostid: string
  host: string
  name: string | null
  ip: string | null
  mac: string | null
  available: number | null
  icmp_value: number | null
  icmp_clock: string | null
  problems: number
  max_priority: number | null
  status: string | null
  device_id: number | null
  device_name: string | null
  monitor_source: string | null
}

export function IntegrationsAdmin() {
  const run = useAct()
  const { data } = useQuery({ queryKey: ['integrations'], queryFn: () => get<Integration[]>('/integrations'), refetchInterval: 15_000 })
  const [form, setForm] = useState<Integration | 'new' | null>(null)
  const [hostsOf, setHostsOf] = useState<Integration | null>(null)
  const test = async (i: Integration) => {
    try {
      const r = await post<{ version: string; hosts: number }>(`/integrations/${i.id}/test`)
      alert(i.kind === 'uptime_kuma' ? `Ulanish muvaffaqiyatli: Uptime Kuma, ${r.hosts} ta monitor ko‘rinadi` : `Ulanish muvaffaqiyatli: Zabbix ${r.version}, ${r.hosts} ta host ko‘rinadi`)
    } catch (e) {
      alert('Xato: ' + errorText(e))
    }
  }
  return (
    <div className="space-y-4">
      <Notice>
        Zabbix bilan faqat <b>o‘qish</b> rejimida ishlanadi (host.get, item.get, trigger.get) — Zabbix’ga hech narsa yozilmaydi. Holat <b>icmpping</b> qiymati yoki interfeys mavjudligidan olinadi; oxirgi qiymat 3 interval
        (kamida 10 daqiqa)dan eski bo‘lsa, qurilma <b>noma’lum</b> deb ko‘rsatiladi — eskirgan ma’lumot real deb berilmaydi. Hostlar inventarga IP bo‘yicha avtomatik bog‘lanadi; qolganini qo‘lda bog‘lash yoki import qilish mumkin.
        <br />
        <b>Uptime Kuma</b> ham faqat o‘qiladi: <code>/metrics</code> (API kalit bilan) — monitorlar holati, javob vaqti va sertifikat muddati. Natijalar <b>Uptime Kuma</b> bo‘limida.
      </Notice>
      <Card
        title="Tashqi monitoring tizimlari"
        actions={
          <Button size="sm" variant="primary" onClick={() => setForm('new')}>
            <Plus className="h-3.5 w-3.5" /> Qo‘shish
          </Button>
        }
        bodyClass="p-0"
      >
        {!data ? (
          <Spinner />
        ) : data.length === 0 ? (
          <Empty text="Integratsiya yo‘q" />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-line">
                <th className="th">Nomi</th>
                <th className="th">URL / versiya</th>
                <th className="th">Hostlar</th>
                <th className="th">Oxirgi sinxronlash</th>
                <th className="th" />
              </tr>
            </thead>
            <tbody>
              {data.map((i) => (
                <tr key={i.id} className="border-b border-line/50">
                  <td className="td font-medium">
                    {i.name} <Badge color={i.kind === 'uptime_kuma' ? '#42D6A0' : '#8B9CFF'}>{kindName[i.kind] ?? i.kind}</Badge> {!i.enabled && <Badge color="#64748b">o‘chiq</Badge>}{' '}
                    {i.is_simulated && <Badge color="#a855f7">SIM</Badge>}
                  </td>
                  <td className="td text-[12px]">
                    {i.url}
                    <div className="text-muted">
                      {i.kind === 'uptime_kuma' ? 'Uptime Kuma' : i.version ? `Zabbix ${i.version}` : 'versiya aniqlanmagan'} · har {i.interval_sec} s
                    </div>
                  </td>
                  <td className="td text-[12px]">
                    {i.kind === 'uptime_kuma' ? `${i.hosts_total} monitor · ${i.hosts_matched} qurilmaga bog‘langan` : `${i.hosts_total} jami · ${i.hosts_matched} bog‘langan · ${i.devices} holati Zabbix’dan`}
                  </td>
                  <td className="td text-[12px]">
                    {i.last_sync_at ? ago(i.last_sync_at) : '—'}
                    {i.last_error ? <div className="max-w-xs truncate text-red-400" title={i.last_error}>{i.last_error}</div> : i.last_ok_at && <div className="text-emerald-400">muvaffaqiyatli</div>}
                  </td>
                  <td className="td whitespace-nowrap text-right">
                    <Button size="sm" onClick={() => test(i)}>
                      Sinov
                    </Button>{' '}
                    <Button size="sm" onClick={() => run(() => post(`/integrations/${i.id}/sync`), 'Sinxronlash navbatga qo‘yildi', ['integrations'])}>
                      <RefreshCw className="h-3.5 w-3.5" />
                    </Button>{' '}
                    {i.kind === 'zabbix' ? (
                      <Button size="sm" onClick={() => setHostsOf(i)}>
                        Hostlar
                      </Button>
                    ) : (
                      <Link to="/uptime" className="inline-flex h-7 items-center rounded-lg border border-line bg-panel px-2.5 text-xs font-medium hover:bg-panel2">
                        Monitorlar
                      </Link>
                    )}
                    <Button size="sm" variant="ghost" onClick={() => setForm(i)}>
                      <Pencil className="h-3.5 w-3.5" />
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => confirm(`"${i.name}" o‘chirilsinmi? Unga bog‘liq qurilmalar holati noma’lum bo‘ladi.`) && run(() => del(`/integrations/${i.id}`), 'O‘chirildi', ['integrations'])}>
                      <Trash2 className="h-3.5 w-3.5 text-red-500" />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      {hostsOf && <ZabbixHosts integration={hostsOf} onClose={() => setHostsOf(null)} />}
      <IntegrationForm v={form} onClose={() => setForm(null)} />
    </div>
  )
}

function IntegrationForm({ v, onClose }: { v: Integration | 'new' | null; onClose: () => void }) {
  const run = useAct()
  const [f, setF] = useState({ kind: 'zabbix' as IntegrationKind, name: '', url: '', token: '', verify_tls: true, interval_sec: 60, enabled: true })
  const [err, setErr] = useState<unknown>(null)
  const edit = v && v !== 'new'
  useEffect(() => {
    setErr(null)
    if (edit) setF({ kind: v.kind, name: v.name, url: v.url, token: '', verify_tls: v.verify_tls, interval_sec: v.interval_sec, enabled: v.enabled })
    else setF({ kind: 'zabbix', name: 'Zabbix', url: '', token: '', verify_tls: true, interval_sec: 60, enabled: true })
  }, [v]) // eslint-disable-line react-hooks/exhaustive-deps
  const kuma = f.kind === 'uptime_kuma'
  const save = async () => {
    try {
      if (edit) await put(`/integrations/${v.id}`, f)
      else await post('/integrations', f)
      await run(async () => {}, 'Saqlandi', ['integrations'])
      onClose()
    } catch (e) {
      setErr(e)
    }
  }
  return (
    <Modal
      open={!!v}
      onClose={onClose}
      title={edit ? `${kindName[v.kind]}: ${v.name}` : 'Yangi integratsiya'}
      footer={
        <>
          <Button onClick={onClose}>Bekor qilish</Button>
          <Button variant="primary" onClick={save}>
            Saqlash
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-2 gap-3">
        {!edit && (
          <Field label="Tizim" className="col-span-2">
            <Select
              value={f.kind}
              onChange={(e) => {
                const kind = e.target.value as IntegrationKind
                setF({ ...f, kind, name: kindName[kind], url: '', token: '' })
              }}
              data-testid="integration-kind"
            >
              <option value="zabbix">Zabbix</option>
              <option value="uptime_kuma">Uptime Kuma</option>
            </Select>
          </Field>
        )}
        <Field label="Nomi">
          <Input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
        </Field>
        <Field label="Sinxronlash intervali, s">
          <Input type="number" min={30} max={3600} value={f.interval_sec} onChange={(e) => setF({ ...f, interval_sec: Number(e.target.value) })} />
        </Field>
        <Field
          label={kuma ? 'Uptime Kuma URL' : 'Zabbix URL'}
          hint={kuma ? 'http://kuma.zavod.local:3001  (/metrics avtomatik qo‘shiladi)' : 'https://zabbix.zavod.local/  (api_jsonrpc.php avtomatik qo‘shiladi)'}
          className="col-span-2"
        >
          <Input value={f.url} onChange={(e) => setF({ ...f, url: e.target.value })} />
        </Field>
        <Field
          label={kuma ? 'API kalit' : 'API token'}
          hint={
            edit
              ? 'Bo‘sh qoldirilsa, saqlangan kalit o‘zgarmaydi'
              : kuma
                ? 'Uptime Kuma → Settings → API Keys → Generate. Kalit shifrlangan holda saqlanadi va brauzerga qaytarilmaydi.'
                : 'Zabbix → Users → API tokens. Faqat o‘qish huquqli foydalanuvchi tavsiya etiladi.'
          }
          className="col-span-2"
        >
          <Input type="password" autoComplete="off" value={f.token} onChange={(e) => setF({ ...f, token: e.target.value })} />
        </Field>
        <Check label="TLS sertifikatini tekshirish" checked={f.verify_tls} onChange={(x) => setF({ ...f, verify_tls: x })} />
        <Check label="Yoqilgan" checked={f.enabled} onChange={(x) => setF({ ...f, enabled: x })} />
      </div>
      <div className="mt-3">
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

function ZabbixHosts({ integration, onClose }: { integration: Integration; onClose: () => void }) {
  const run = useAct()
  const [onlyFree, setOnlyFree] = useState(true)
  const [type, setType] = useState('ip_camera')
  const [linkTo, setLinkTo] = useState<{ host: ZHost; id: string } | null>(null)
  const { data } = useQuery({
    queryKey: ['integrations', integration.id, 'hosts', onlyFree],
    queryFn: () => get<ZHost[]>(`/integrations/${integration.id}/hosts${onlyFree ? '?unmatched=1' : ''}`),
  })
  return (
    <Modal open onClose={onClose} wide title={`Zabbix hostlari — ${integration.name}`}>
      <div className="mb-2 flex flex-wrap items-center gap-3">
        <Check label="Faqat bog‘lanmaganlar" checked={onlyFree} onChange={setOnlyFree} />
        <span className="text-[12px] text-muted">Import qilinganda turi:</span>
        <Select value={type} onChange={(e) => setType(e.target.value)} className="!w-40">
          {Object.entries(deviceTypeLabel).map(([k, l]) => (
            <option key={k} value={k}>
              {l}
            </option>
          ))}
        </Select>
      </div>
      {!data ? (
        <Spinner />
      ) : data.length === 0 ? (
        <Empty text={onlyFree ? 'Barcha hostlar inventarga bog‘langan' : 'Host yo‘q'} />
      ) : (
        <table className="w-full">
          <thead>
            <tr className="border-b border-line">
              <th className="th">Host</th>
              <th className="th">IP</th>
              <th className="th">Holat</th>
              <th className="th">Muammolar</th>
              <th className="th">Inventar</th>
              <th className="th" />
            </tr>
          </thead>
          <tbody>
            {data.map((h) => (
              <tr key={h.hostid} className="border-b border-line/50">
                <td className="td">
                  <div className="font-medium">{h.name || h.host}</div>
                  <div className="text-[10px] text-muted">{h.host}</div>
                </td>
                <td className="td text-[12px]">{h.ip ?? '—'}</td>
                <td className="td text-[12px]">
                  {h.status ?? '—'}
                  {h.icmp_clock && <div className="text-[10px] text-muted">ping {ago(h.icmp_clock)}</div>}
                </td>
                <td className="td text-[12px]">{h.problems}</td>
                <td className="td text-[12px]">{h.device_name ?? <span className="text-muted">bog‘lanmagan</span>}</td>
                <td className="td whitespace-nowrap text-right">
                  {!h.device_id && (
                    <>
                      <Button size="sm" onClick={() => run(() => post(`/integrations/${integration.id}/hosts/${h.hostid}/import`, { type, monitor_source: 'zabbix' }), `${h.host} import qilindi`, ['integrations', 'devices'])}>
                        <Download className="h-3.5 w-3.5" /> Import
                      </Button>{' '}
                      <Button size="sm" variant="ghost" onClick={() => setLinkTo({ host: h, id: '' })}>
                        <Link2 className="h-3.5 w-3.5" />
                      </Button>
                    </>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {linkTo && (
        <div className="mt-3 flex items-end gap-2 rounded-md border border-line p-2">
          <Field label={`"${linkTo.host.host}" ni mavjud qurilmaga bog‘lash — qurilma ID`}>
            <Input value={linkTo.id} onChange={(e) => setLinkTo({ ...linkTo, id: e.target.value })} placeholder="masalan 1234" />
          </Field>
          <Button
            size="sm"
            variant="primary"
            onClick={async () => {
              if (await run(() => post(`/integrations/${integration.id}/hosts/${linkTo.host.hostid}/link`, { device_id: Number(linkTo.id), monitor_source: 'zabbix' }), 'Bog‘landi', ['integrations', 'devices'])) setLinkTo(null)
            }}
          >
            Bog‘lash
          </Button>
        </div>
      )}
    </Modal>
  )
}

// ======================= Topology =======================

interface TopoRun {
  id: number
  status: string
  requested_by: string | null
  started_at: string | null
  finished_at: string | null
  switches: number
  switches_ok: number
  links_lldp: number
  links_fdb: number
  macs_learned: number
  moved: number
  error: string | null
  created_at: string
}

export function TopologyAdmin() {
  const run = useAct()
  const { data } = useQuery({ queryKey: ['topology-runs'], queryFn: () => get<TopoRun[]>('/topology/runs'), refetchInterval: 5_000 })
  const busy = data?.some((r) => r.status === 'queued' || r.status === 'running')
  return (
    <div className="space-y-4">
      <Notice>
        Fizik ulanishlar SNMP orqali avtomatik aniqlanadi (faqat o‘qish): <b>LLDP</b> — switchlar orasidagi uplinklar va LLDP e’lon qiluvchi qurilmalar (AP, telefon); <b>MAC jadvali (BRIDGE/Q-BRIDGE)</b> — kamera, kompyuter,
        printer qaysi switch portiga ulanganligi; <b>ARP</b> — MAC’i noma’lum qurilmalarning MAC manzili. Trunk portlar chiqarib tashlanadi; dalil bo‘lmasa ulanish yozilmaydi. Har 15 daqiqada avtomatik ishlaydi.
      </Notice>
      <Card
        title="Topologiya tekshiruvlari"
        actions={
          <Button size="sm" variant="primary" disabled={busy} onClick={() => run(() => post('/topology/discover'), 'Navbatga qo‘yildi', ['topology-runs'])}>
            <Play className="h-3.5 w-3.5" /> Hozir tekshirish
          </Button>
        }
        bodyClass="p-0"
      >
        {!data ? (
          <Spinner />
        ) : data.length === 0 ? (
          <Empty text="Hali tekshiruv bo‘lmagan" />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-line">
                <th className="th">#</th>
                <th className="th">Holat</th>
                <th className="th">Kim</th>
                <th className="th">Switchlar</th>
                <th className="th">LLDP / FDB</th>
                <th className="th">MAC (ARP)</th>
                <th className="th">Ko‘chgan</th>
                <th className="th">Vaqt</th>
              </tr>
            </thead>
            <tbody>
              {data.map((r) => (
                <tr key={r.id} className="border-b border-line/50">
                  <td className="td tabular-nums">{r.id}</td>
                  <td className="td">
                    <Badge color={r.status === 'done' ? '#42D6A0' : r.status === 'failed' ? '#FF5D62' : '#FFB454'}>{r.status}</Badge>
                    {r.error && <div className="text-[11px] text-red-400">{r.error}</div>}
                  </td>
                  <td className="td text-[12px]">{r.requested_by}</td>
                  <td className="td tabular-nums">
                    {r.switches_ok}/{r.switches}
                  </td>
                  <td className="td tabular-nums">
                    {r.links_lldp} / {r.links_fdb}
                  </td>
                  <td className="td tabular-nums">{r.macs_learned}</td>
                  <td className="td tabular-nums">{r.moved}</td>
                  <td className="td text-[12px]">
                    {fmtTime(r.created_at)}
                    {r.started_at && r.finished_at && <span className="text-muted"> · {((new Date(r.finished_at).getTime() - new Date(r.started_at).getTime()) / 1000).toFixed(1)} s</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </div>
  )
}
