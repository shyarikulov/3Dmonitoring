import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Play, Trash2, Check as CheckIcon, X } from 'lucide-react'
import { del, get, post, put, errorText } from '@/lib/api'
import { deviceTypeLabel, useT } from '@/lib/i18n'
import { ago, fmtTime } from '@/lib/format'
import { useApp } from '@/lib/store'
import type { Credential, Device, Paged } from '@/lib/types'
import { IntegrationsAdmin, NotifyAdmin, TopologyAdmin } from './AdminOps'
import { BrandingAdmin } from './BrandingAdmin'
import { DemoAdmin } from './DemoAdmin'
import { Badge, Button, Card, Check, Empty, ErrorBox, Field, Input, Modal, Notice, PageHeader, Select, Spinner, Tabs } from '@/components/ui'

type TabId = 'users' | 'credentials' | 'discovery' | 'topology' | 'notify' | 'integrations' | 'branding' | 'demo' | 'audit'

export default function AdminPage() {
  const t = useT()
  const [sp, setSp] = useSearchParams()
  const tab = (sp.get('tab') as TabId) || 'users'
  return (
    <div className="space-y-4">
      <PageHeader title={t('nav_admin')} subtitle="Faqat administratorlar uchun. Barcha o‘zgarishlar audit jurnaliga yoziladi." />
      <Tabs
        value={tab}
        onChange={(v) => setSp({ tab: v }, { replace: true })}
        items={[
          { id: 'users', label: 'Foydalanuvchilar' },
          { id: 'credentials', label: 'Credential profillar' },
          { id: 'discovery', label: 'Discovery va tasdiqlash' },
          { id: 'topology', label: 'Topologiya (LLDP/MAC)' },
          { id: 'notify', label: 'Bildirishnomalar' },
          { id: 'integrations', label: 'Integratsiyalar (Zabbix)' },
          { id: 'branding', label: 'Brending (nom va logotip)' },
          { id: 'demo', label: 'Demo rejim' },
          { id: 'audit', label: 'Audit jurnali' },
        ]}
      />
      {tab === 'users' && <Users />}
      {tab === 'credentials' && <Credentials />}
      {tab === 'discovery' && <Discovery />}
      {tab === 'topology' && <TopologyAdmin />}
      {tab === 'notify' && <NotifyAdmin />}
      {tab === 'integrations' && <IntegrationsAdmin />}
      {tab === 'branding' && <BrandingAdmin />}
      {tab === 'demo' && <DemoAdmin />}
      {tab === 'audit' && <Audit />}
    </div>
  )
}

function useAct() {
  const qc = useQueryClient()
  const toast = useApp((s) => s.toast)
  return async (fn: () => Promise<unknown>, keys: string[], msg: string) => {
    try {
      await fn()
      keys.forEach((k) => qc.invalidateQueries({ queryKey: [k] }))
      toast(msg)
      return true
    } catch (e) {
      toast(errorText(e), 'bad')
      return false
    }
  }
}

function Users() {
  const me = useApp((s) => s.me)
  const act = useAct()
  const { data } = useQuery({ queryKey: ['users'], queryFn: () => get<any[]>('/users') })
  const [create, setCreate] = useState(false)
  const [f, setF] = useState({ username: '', password: '', role: 'viewer' })
  const [err, setErr] = useState<unknown>(null)
  const submit = async () => {
    setErr(null)
    try {
      await post('/users', f)
      setCreate(false)
      setF({ username: '', password: '', role: 'viewer' })
      act(async () => {}, ['users'], 'Foydalanuvchi yaratildi')
    } catch (e) {
      setErr(e)
    }
  }
  const resetPw = (u: any) => {
    const p = prompt(`${u.username} uchun vaqtinchalik parol (kamida 12 belgi, 3 turdagi belgi). Birinchi kirishda almashtirish majburiy bo‘ladi:`)
    if (p) act(() => post(`/users/${u.id}/reset-password`, { password: p }), ['users'], 'Parol tiklandi, sessiyalar bekor qilindi')
  }
  return (
    <Card
      bodyClass="p-0"
      actions={
        <Button variant="primary" size="sm" onClick={() => setCreate(true)}>
          <Plus className="h-3.5 w-3.5" /> Foydalanuvchi
        </Button>
      }
      title="Foydalanuvchilar va rollar (RBAC)"
    >
      <div className="px-4 py-2 text-[12px] text-muted">
        <b>viewer</b> — faqat ko‘rish · <b>operator</b> — qurilma, joylashuv, network point, hodisalar bilan ishlash · <b>admin</b> — foydalanuvchilar, credential, discovery, o‘chirish
      </div>
      {!data ? (
        <Spinner />
      ) : (
        <table className="w-full">
          <thead>
            <tr className="border-b border-line">
              <th className="th">Login</th>
              <th className="th">Rol</th>
              <th className="th">MFA</th>
              <th className="th">Holat</th>
              <th className="th">Oxirgi kirish</th>
              <th className="th"></th>
            </tr>
          </thead>
          <tbody>
            {data.map((u) => (
              <tr key={u.id} className="border-b border-line/50">
                <td className="td font-medium">
                  {u.username} {u.must_change_password && <Badge color="#FFB454">parol almashtirilishi kerak</Badge>}
                </td>
                <td className="td">
                  <Select
                    className="!w-32"
                    value={u.role}
                    disabled={u.id === me?.id}
                    onChange={(e) => act(() => put(`/users/${u.id}`, { role: e.target.value, disabled: u.disabled }), ['users'], 'Rol o‘zgartirildi')}
                  >
                    <option value="viewer">viewer</option>
                    <option value="operator">operator</option>
                    <option value="admin">admin</option>
                  </Select>
                </td>
                <td className="td">{u.mfa_enabled ? <Badge color="#42D6A0">yoqilgan</Badge> : <Badge color="#64748b">yo‘q</Badge>}</td>
                <td className="td">{u.disabled ? <Badge color="#FF5D62">bloklangan</Badge> : <Badge color="#42D6A0">faol</Badge>}</td>
                <td className="td text-muted">{ago(u.last_login_at)}</td>
                <td className="td whitespace-nowrap text-right">
                  {u.id !== me?.id && (
                    <>
                      <Button size="sm" variant="ghost" onClick={() => act(() => put(`/users/${u.id}`, { role: u.role, disabled: !u.disabled }), ['users'], u.disabled ? 'Faollashtirildi' : 'Bloklandi')}>
                        {u.disabled ? 'Faollashtirish' : 'Bloklash'}
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => resetPw(u)}>
                        Parolni tiklash
                      </Button>
                      {u.mfa_enabled && (
                        <Button size="sm" variant="ghost" onClick={() => confirm('MFA o‘chirilsinmi?') && act(() => post(`/users/${u.id}/reset-mfa`), ['users'], 'MFA tiklandi')}>
                          MFA tiklash
                        </Button>
                      )}
                    </>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <Modal
        open={create}
        onClose={() => setCreate(false)}
        title="Yangi foydalanuvchi"
        footer={
          <>
            <Button onClick={() => setCreate(false)}>Bekor qilish</Button>
            <Button variant="primary" onClick={submit}>
              Yaratish
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Field label="Login">
            <Input value={f.username} onChange={(e) => setF({ ...f, username: e.target.value })} />
          </Field>
          <Field label="Vaqtinchalik parol" hint="Birinchi kirishda almashtirish majburiy">
            <Input type="password" autoComplete="new-password" value={f.password} onChange={(e) => setF({ ...f, password: e.target.value })} />
          </Field>
          <Field label="Rol">
            <Select value={f.role} onChange={(e) => setF({ ...f, role: e.target.value })}>
              <option value="viewer">viewer</option>
              <option value="operator">operator</option>
              <option value="admin">admin</option>
            </Select>
          </Field>
          <ErrorBox error={err} />
        </div>
      </Modal>
    </Card>
  )
}

function Credentials() {
  const act = useAct()
  const { data } = useQuery({ queryKey: ['credentials'], queryFn: () => get<Credential[]>('/credentials') })
  const [open, setOpen] = useState(false)
  const blank = { name: '', version: 'v3', community: '', username: '', level: 'authPriv', auth_proto: 'SHA256', auth_pass: '', priv_proto: 'AES', priv_pass: '' }
  const [f, setF] = useState(blank)
  const [err, setErr] = useState<unknown>(null)
  const submit = async () => {
    setErr(null)
    try {
      await post('/credentials', f)
      setOpen(false)
      setF(blank)
      act(async () => {}, ['credentials'], 'Profil saqlandi (shifrlangan)')
    } catch (e) {
      setErr(e)
    }
  }
  return (
    <Card
      title="SNMP credential profillar"
      bodyClass="p-0"
      actions={
        <Button size="sm" variant="primary" onClick={() => setOpen(true)}>
          <Plus className="h-3.5 w-3.5" /> Profil
        </Button>
      }
    >
      <div className="px-4 py-2">
        <Notice>Maxfiy qiymatlar (community, parollar) serverda AES-256-GCM bilan shifrlanadi va hech qachon brauzerga qaytarilmaydi yoki loglarga yozilmaydi. SNMPv3 (authPriv) tavsiya etiladi; qurilmalarda faqat read-only foydalanuvchi ishlating.</Notice>
      </div>
      {!data ? (
        <Spinner />
      ) : data.length === 0 ? (
        <Empty text="Profil yo‘q" />
      ) : (
        <table className="w-full">
          <thead>
            <tr className="border-b border-line">
              <th className="th">Nomi</th>
              <th className="th">Turi</th>
              <th className="th">Ishlatilmoqda</th>
              <th className="th">Yaratilgan</th>
              <th className="th"></th>
            </tr>
          </thead>
          <tbody>
            {data.map((c) => (
              <tr key={c.id} className="border-b border-line/50">
                <td className="td font-medium">{c.name}</td>
                <td className="td">
                  <Badge color={c.kind === 'snmp_v3' ? '#42D6A0' : '#FFB454'}>{c.kind}</Badge>
                </td>
                <td className="td tabular-nums">{c.in_use} qurilma</td>
                <td className="td text-muted">{fmtTime(c.created_at)}</td>
                <td className="td text-right">
                  <Button size="sm" variant="ghost" onClick={() => confirm(`"${c.name}" o‘chirilsinmi? Undan foydalanayotgan qurilmalarda SNMP to‘xtaydi.`) && act(() => del(`/credentials/${c.id}`), ['credentials'], 'O‘chirildi')}>
                    <Trash2 className="h-3.5 w-3.5 text-red-500" />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="Yangi SNMP profil"
        footer={
          <>
            <Button onClick={() => setOpen(false)}>Bekor qilish</Button>
            <Button variant="primary" onClick={submit}>
              Saqlash
            </Button>
          </>
        }
      >
        <div className="grid grid-cols-2 gap-3">
          <Field label="Nomi" className="col-span-2">
            <Input value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
          </Field>
          <Field label="Versiya">
            <Select value={f.version} onChange={(e) => setF({ ...f, version: e.target.value })}>
              <option value="v3">SNMPv3</option>
              <option value="v2c">SNMPv2c</option>
            </Select>
          </Field>
          {f.version === 'v2c' ? (
            <Field label="Community" hint="Faqat read-only community ishlating">
              <Input type="password" autoComplete="off" value={f.community} onChange={(e) => setF({ ...f, community: e.target.value })} />
            </Field>
          ) : (
            <>
              <Field label="Username">
                <Input value={f.username} onChange={(e) => setF({ ...f, username: e.target.value })} />
              </Field>
              <Field label="Security level">
                <Select value={f.level} onChange={(e) => setF({ ...f, level: e.target.value })}>
                  <option value="authPriv">authPriv</option>
                  <option value="authNoPriv">authNoPriv</option>
                  <option value="noAuthNoPriv">noAuthNoPriv</option>
                </Select>
              </Field>
              <Field label="Auth protokol">
                <Select value={f.auth_proto} onChange={(e) => setF({ ...f, auth_proto: e.target.value })}>
                  {['SHA', 'SHA256', 'SHA512', 'MD5'].map((p) => (
                    <option key={p}>{p}</option>
                  ))}
                </Select>
              </Field>
              <Field label="Auth parol">
                <Input type="password" autoComplete="off" value={f.auth_pass} onChange={(e) => setF({ ...f, auth_pass: e.target.value })} />
              </Field>
              <Field label="Priv protokol">
                <Select value={f.priv_proto} onChange={(e) => setF({ ...f, priv_proto: e.target.value })}>
                  {['AES', 'AES256', 'DES'].map((p) => (
                    <option key={p}>{p}</option>
                  ))}
                </Select>
              </Field>
              <Field label="Priv parol">
                <Input type="password" autoComplete="off" value={f.priv_pass} onChange={(e) => setF({ ...f, priv_pass: e.target.value })} />
              </Field>
            </>
          )}
        </div>
        <div className="mt-3">
          <ErrorBox error={err} />
        </div>
      </Modal>
    </Card>
  )
}

function Discovery() {
  const act = useAct()
  const { data: ranges } = useQuery({ queryKey: ['discovery', 'ranges'], queryFn: () => get<any[]>('/discovery/ranges') })
  const { data: runs } = useQuery({ queryKey: ['discovery', 'runs'], queryFn: () => get<any[]>('/discovery/runs'), refetchInterval: 5_000 })
  const { data: pending } = useQuery({ queryKey: ['devices', 'pending'], queryFn: () => get<Paged<Device>>('/devices?approval=pending&limit=500') })
  const { data: creds } = useQuery({ queryKey: ['credentials'], queryFn: () => get<Credential[]>('/credentials') })
  const [f, setF] = useState({ cidr: '', description: '', credential_id: '' })
  const [types, setTypes] = useState<Record<number, string>>({})
  const add = async () => {
    const ok = await act(() => post('/discovery/ranges', { cidr: f.cidr, description: f.description, credential_id: f.credential_id ? Number(f.credential_id) : null }), ['discovery'], 'Diapazon qo‘shildi')
    if (ok) setF({ cidr: '', description: '', credential_id: '' })
  }
  return (
    <div className="space-y-4">
      <Notice>
        Discovery faqat administrator ruxsat bergan xususiy IPv4 diapazonlarini (/22 gacha) skanerlaydi: ICMP + (profil berilsa) SNMP sysName/sysDescr. Topilgan yangi qurilmalar <b>tasdiqlanmaguncha monitoring qilinmaydi</b> va 3D modelga joylashtirilmaydi.
      </Notice>
      <Card title="Ruxsat etilgan diapazonlar" bodyClass="p-0">
        <div className="flex flex-wrap items-end gap-2 border-b border-line p-3">
          <Field label="CIDR">
            <Input className="!w-44" placeholder="192.168.10.0/24" value={f.cidr} onChange={(e) => setF({ ...f, cidr: e.target.value })} />
          </Field>
          <Field label="Izoh">
            <Input className="!w-56" value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
          </Field>
          <Field label="SNMP profil (ixtiyoriy)">
            <Select className="!w-52" value={f.credential_id} onChange={(e) => setF({ ...f, credential_id: e.target.value })}>
              <option value="">— faqat ICMP —</option>
              {creds?.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Button variant="primary" onClick={add} disabled={!f.cidr}>
            <Plus className="h-4 w-4" /> Qo‘shish
          </Button>
        </div>
        {!ranges ? (
          <Spinner />
        ) : ranges.length === 0 ? (
          <Empty text="Diapazon yo‘q" />
        ) : (
          <table className="w-full">
            <tbody>
              {ranges.map((r) => (
                <tr key={r.id} className="border-b border-line/50">
                  <td className="td font-mono">{r.cidr}</td>
                  <td className="td text-muted">{r.description}</td>
                  <td className="td text-muted">{creds?.find((c) => c.id === r.credential_id)?.name ?? 'faqat ICMP'}</td>
                  <td className="td whitespace-nowrap text-right">
                    <Button size="sm" onClick={() => act(() => post(`/discovery/ranges/${r.id}/run`), ['discovery'], 'Skan navbatga qo‘yildi')}>
                      <Play className="h-3.5 w-3.5" /> Skanerlash
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => confirm('Diapazon o‘chirilsinmi?') && act(() => del(`/discovery/ranges/${r.id}`), ['discovery'], 'O‘chirildi')}>
                      <Trash2 className="h-3.5 w-3.5 text-red-500" />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      <Card title={`Tasdiq kutayotgan qurilmalar (${pending?.total ?? 0})`} bodyClass="p-0">
        {!pending ? (
          <Spinner />
        ) : pending.items.length === 0 ? (
          <Empty text="Tasdiq kutayotgan qurilma yo‘q" />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-line">
                <th className="th">IP</th>
                <th className="th">MAC</th>
                <th className="th">Nomi / sysDescr</th>
                <th className="th">Tur (taklif)</th>
                <th className="th">Topilgan</th>
                <th className="th"></th>
              </tr>
            </thead>
            <tbody>
              {pending.items.map((d) => (
                <tr key={d.id} className="border-b border-line/50">
                  <td className="td font-mono">{d.ip}</td>
                  <td className="td font-mono text-[12px]">{d.mac ?? '—'}</td>
                  <td className="td">
                    <div>{d.name}</div>
                    <div className="max-w-md truncate text-[11px] text-muted">{d.sys_descr}</div>
                  </td>
                  <td className="td">
                    <Select className="!w-40" value={types[d.id] ?? d.type} onChange={(e) => setTypes({ ...types, [d.id]: e.target.value })}>
                      {Object.entries(deviceTypeLabel).map(([k, v]) => (
                        <option key={k} value={k}>
                          {v}
                        </option>
                      ))}
                    </Select>
                  </td>
                  <td className="td text-muted">{ago(d.discovered_at)}</td>
                  <td className="td whitespace-nowrap text-right">
                    <Button size="sm" variant="primary" onClick={() => act(() => post(`/devices/${d.id}/approve`, { type: types[d.id] ?? d.type }), ['devices', 'alerts'], 'Tasdiqlandi — monitoring boshlandi')}>
                      <CheckIcon className="h-3.5 w-3.5" /> Tasdiqlash
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => act(() => post(`/devices/${d.id}/reject`), ['devices', 'alerts'], 'Rad etildi')}>
                      <X className="h-3.5 w-3.5" /> Rad etish
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      <Card title="Skanlar tarixi" bodyClass="p-0">
        {!runs ? (
          <Spinner />
        ) : runs.length === 0 ? (
          <Empty />
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-line">
                <th className="th">#</th>
                <th className="th">Diapazon</th>
                <th className="th">Holat</th>
                <th className="th text-right">Skan</th>
                <th className="th text-right">Tirik</th>
                <th className="th text-right">Yangi</th>
                <th className="th">Kim</th>
                <th className="th">Tugagan</th>
              </tr>
            </thead>
            <tbody>
              {runs.map((r) => (
                <tr key={r.id} className="border-b border-line/50">
                  <td className="td text-muted">{r.id}</td>
                  <td className="td font-mono">{r.cidr ?? '—'}</td>
                  <td className="td">
                    <Badge color={r.status === 'done' ? '#42D6A0' : r.status === 'failed' ? '#FF5D62' : '#8B9CFF'}>{r.status}</Badge>
                    {r.error && <div className="text-[11px] text-red-400">{r.error}</div>}
                  </td>
                  <td className="td text-right tabular-nums">{r.hosts_scanned}</td>
                  <td className="td text-right tabular-nums">{r.hosts_alive}</td>
                  <td className="td text-right tabular-nums">{r.new_devices}</td>
                  <td className="td">{r.requested_by}</td>
                  <td className="td text-muted">{fmtTime(r.finished_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
    </div>
  )
}

function Audit() {
  const [mineOnly, setMine] = useState(false)
  const me = useApp((s) => s.me)
  const { data } = useQuery({ queryKey: ['audit'], queryFn: () => get<any[]>('/audit?limit=500'), refetchInterval: 15_000 })
  const rows = (data ?? []).filter((a) => !mineOnly || a.username === me?.username)
  return (
    <Card title="Audit jurnali (oxirgi 500)" bodyClass="p-0" actions={<Check label="Faqat mening amallarim" checked={mineOnly} onChange={setMine} />}>
      {!data ? (
        <Spinner />
      ) : (
        <table className="w-full">
          <thead>
            <tr className="border-b border-line">
              <th className="th">Vaqt</th>
              <th className="th">Foydalanuvchi</th>
              <th className="th">Amal</th>
              <th className="th">Obyekt</th>
              <th className="th">IP</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((a) => (
              <tr key={a.id} className="border-b border-line/50">
                <td className="td whitespace-nowrap text-muted">{fmtTime(a.at)}</td>
                <td className="td">{a.username ?? '—'}</td>
                <td className="td">
                  <Badge color={a.action.includes('failed') || a.action.includes('limited') ? '#FF5D62' : a.action.includes('deleted') ? '#FFB454' : '#8B9CFF'}>{a.action}</Badge>
                </td>
                <td className="td">{a.target}</td>
                <td className="td font-mono text-[12px]">{a.ip}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  )
}
