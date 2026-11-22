// End-to-end API test. Runs INSIDE a container (docker compose --profile tools run --rm smoke).
// Exercises the real stack through nginx: TLS, auth, CSRF, RBAC, MFA, CRUD, live ICMP/TCP
// monitoring, alerts, reports, discovery, syslog ingestion and audit.
import crypto from 'node:crypto'
import dgram from 'node:dgram'
import zlib from 'node:zlib'

const BASE = process.env.BASE_URL ?? 'https://web:8443'
const ADMIN_USER = process.env.ADMIN_USER ?? 'admin'
const ADMIN_PW = process.env.ADMIN_PASSWORD
const NEW_PW = process.env.NEW_ADMIN_PASSWORD
const REAL_IP = process.env.REAL_IP
const DEAD_IP = process.env.DEAD_IP
const DISCOVERY_CIDR = process.env.DISCOVERY_CIDR
const SYSLOG_HOST = process.env.SYSLOG_HOST ?? 'host.docker.internal'
const SYSLOG_PORT = Number(process.env.SYSLOG_PORT ?? 1514)

let pass = 0
let failed = 0
const results = []
function check(name, ok, detail = '') {
  results.push({ name, ok })
  if (ok) pass++
  else failed++
  console.log(`${ok ? 'PASS' : 'FAIL'}  ${name}${detail ? '  — ' + detail : ''}`)
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

// minimal RGB PNG encoder (test fixture without binary files in the repo)
function makePng(w, h) {
  const crcTable = Array.from({ length: 256 }, (_, n) => {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    return c >>> 0
  })
  const crc = (buf) => {
    let c = 0xffffffff
    for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8)
    return (c ^ 0xffffffff) >>> 0
  }
  const chunk = (type, data) => {
    const len = Buffer.alloc(4)
    len.writeUInt32BE(data.length)
    const td = Buffer.concat([Buffer.from(type), data])
    const c = Buffer.alloc(4)
    c.writeUInt32BE(crc(td))
    return Buffer.concat([len, td, c])
  }
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(w, 0)
  ihdr.writeUInt32BE(h, 4)
  ihdr[8] = 8 // bit depth
  ihdr[9] = 2 // RGB
  const raw = Buffer.alloc((w * 3 + 1) * h)
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) raw.set([x * 4, y * 4, 160], y * (w * 3 + 1) + 1 + x * 3)
  return Buffer.concat([Buffer.from('\x89PNG\r\n\x1a\n', 'binary'), chunk('IHDR', ihdr), chunk('IDAT', zlib.deflateSync(raw)), chunk('IEND', Buffer.alloc(0))])
}
async function waitFor(fn, timeoutMs, stepMs = 2000) {
  const end = Date.now() + timeoutMs
  while (Date.now() < end) {
    const v = await fn().catch(() => null)
    if (v) return v
    await sleep(stepMs)
  }
  return null
}

class Client {
  cookie = ''
  csrf = ''
  async req(method, path, body, { raw = false, csrf = true } = {}) {
    const h = {}
    if (this.cookie) h.cookie = this.cookie
    if (method !== 'GET' && csrf) h['x-csrf-token'] = this.csrf
    // Buffers are uploads (raw bytes), everything else is JSON
    const bin = Buffer.isBuffer(body)
    if (body !== undefined) h['content-type'] = bin ? 'application/octet-stream' : 'application/json'
    const r = await fetch(BASE + path, { method, headers: h, body: body === undefined ? undefined : bin ? body : JSON.stringify(body), redirect: 'manual' })
    for (const c of r.headers.getSetCookie?.() ?? []) {
      const v = c.split(';')[0]
      if (v.startsWith('infra3d_session=')) this.cookie = v === 'infra3d_session=' ? '' : v
    }
    const ct = r.headers.get('content-type') ?? ''
    const data = raw ? Buffer.from(await r.arrayBuffer()) : ct.includes('json') ? await r.json() : await r.text()
    if (data && typeof data === 'object' && !Buffer.isBuffer(data) && data.csrf) this.csrf = data.csrf
    if (data?.user?.csrf) this.csrf = data.user.csrf
    return { status: r.status, data, headers: r.headers }
  }
  get = (p, o) => this.req('GET', p, undefined, o)
  post = (p, b = {}, o) => this.req('POST', p, b, o)
  put = (p, b = {}, o) => this.req('PUT', p, b, o)
  del = (p, o) => this.req('DELETE', p, undefined, o)
}

function b32decode(s) {
  const a = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = ''
  for (const c of s.replace(/=+$/, '')) bits += a.indexOf(c).toString(2).padStart(5, '0')
  const out = []
  for (let i = 0; i + 8 <= bits.length; i += 8) out.push(parseInt(bits.slice(i, i + 8), 2))
  return Buffer.from(out)
}
function totp(secret, t = Date.now()) {
  const buf = Buffer.alloc(8)
  buf.writeBigUInt64BE(BigInt(Math.floor(t / 30000)))
  const h = crypto.createHmac('sha1', b32decode(secret)).update(buf).digest()
  const o = h[h.length - 1] & 15
  return String((h.readUInt32BE(o) & 0x7fffffff) % 1e6).padStart(6, '0')
}

async function main() {
  const anon = new Client()
  const admin = new Client()

  // ---------- transport / headers ----------
  let r = await anon.get('/healthz')
  check('nginx healthz', r.status === 200)
  r = await anon.get('/')
  check('SPA served over TLS', r.status === 200 && String(r.data).includes('<div id="root">'))
  check('CSP header', (r.headers.get('content-security-policy') ?? '').includes("default-src 'self'"))
  check('HSTS header', !!r.headers.get('strict-transport-security'))
  check('X-Frame-Options DENY', r.headers.get('x-frame-options') === 'DENY')
  check('server version hidden', !(r.headers.get('server') ?? '').match(/\d/))

  // ---------- authentication ----------
  r = await anon.get('/api/devices')
  check('unauthenticated API → 401', r.status === 401)
  r = await anon.post('/api/auth/login', { username: ADMIN_USER, password: 'wrong-password-123' })
  check('wrong password → 401', r.status === 401 && r.data.error === 'invalid_credentials')
  r = await admin.post('/api/auth/login', { username: ADMIN_USER, password: ADMIN_PW })
  check('admin login', r.status === 200 && r.data.user?.must_change_password === true, `status ${r.status}`)
  check('session cookie HttpOnly+Secure+SameSite=Strict', (r.headers.getSetCookie?.() ?? []).some((c) => /HttpOnly/i.test(c) && /Secure/i.test(c) && /SameSite=Strict/i.test(c)))
  r = await admin.get('/api/overview')
  check('forced password change blocks API', r.status === 403 && r.data.error === 'password_change_required')
  r = await admin.post('/api/auth/password', { current: ADMIN_PW, new: NEW_PW }, { csrf: false })
  check('missing CSRF token → 403', r.status === 403 && r.data.error === 'csrf')
  r = await admin.post('/api/auth/password', { current: ADMIN_PW, new: 'weakpassword' })
  check('weak password rejected', r.status === 400)
  r = await admin.post('/api/auth/password', { current: ADMIN_PW, new: NEW_PW })
  check('password changed', r.status === 200 && r.data.must_change_password === false)
  r = await admin.get('/api/overview')
  check('overview after change', r.status === 200 && typeof r.data.devices?.total === 'number')

  // ---------- locations ----------
  r = await admin.post('/api/buildings', { name: 'E2E bino', address: 'test', width: 40, depth: 20 })
  const bid = r.data.id
  check('create building', r.status === 201 && bid > 0)
  r = await admin.post(`/api/buildings/${bid}/floors`, { level: 1, name: '1-qavat', height: 3.5 })
  const fid = r.data.id
  check('create floor', r.status === 201)
  r = await admin.post(`/api/floors/${fid}/rooms`, { number: '101', name: 'Server', kind: 'server', x: 1, z: 1, w: 8, d: 6 })
  check('create room', r.status === 201)
  r = await admin.post(`/api/floors/${fid}/rooms`, { number: 'x', kind: 'bogus', x: 1, z: 1, w: 8, d: 6 })
  check('invalid room kind rejected', r.status === 400)

  // ---------- devices + validation ----------
  r = await admin.post('/api/devices', { name: 'bad', type: 'desktop', ip: '127.0.0.1', monitoring_enabled: true, monitor_icmp: true })
  check('loopback IP rejected (SSRF guard)', r.status === 400)
  r = await admin.post('/api/devices', { name: 'e2e-postgres', type: 'linux_server', ip: REAL_IP, monitoring_enabled: true, monitor_icmp: true, tcp_ports: [5432], poll_interval_sec: 10, criticality: 'high' })
  const realId = r.data.id
  check('create real device', r.status === 201)
  r = await admin.post('/api/devices', { name: 'e2e-dead', type: 'ip_camera', ip: DEAD_IP, monitoring_enabled: true, monitor_icmp: true, poll_interval_sec: 10, criticality: 'high' })
  const deadId = r.data.id
  check('create unreachable device', r.status === 201)
  r = await admin.put(`/api/devices/${realId}/position`, { floor_id: fid, x: 5, z: 4 })
  check('place device (room auto-detected)', r.status === 200 && r.data.room_id != null)
  r = await admin.put(`/api/devices/${deadId}/position`, { floor_id: fid, x: 500, z: 4 })
  check('out-of-bounds position rejected', r.status === 400)
  r = await admin.get(`/api/floors/${fid}/scene`)
  check('scene contains placed device', r.status === 200 && r.data.devices.some((d) => d.id === realId) && !r.data.devices.some((d) => d.id === deadId))

  // ---------- live monitoring ----------
  const online = await waitFor(async () => {
    const x = await admin.get(`/api/devices/${realId}`)
    return x.data.status === 'online' ? x.data : null
  }, 90000)
  check('real device becomes ONLINE via ICMP+TCP', !!online, online ? `rtt=${online.last_rtt_ms?.toFixed(2)}ms` : 'timeout')
  const offline = await waitFor(async () => {
    const x = await admin.get(`/api/devices/${deadId}`)
    return x.data.status === 'offline' ? x.data : null
  }, 90000)
  check('unreachable device becomes OFFLINE', !!offline)
  const alert = await waitFor(async () => {
    const x = await admin.get(`/api/alerts?device_id=${deadId}`)
    return x.data.items.find((a) => a.type === 'camera_offline' && a.status === 'open')
  }, 30000)
  check('offline alert opened (type/severity from device)', !!alert && alert.severity === 'high' && alert.source === 'real')
  const metrics = await waitFor(async () => {
    const x = await admin.get(`/api/devices/${realId}/metrics?range=1h&names=up,rtt_ms,tcp_5432`)
    return x.data.series.rtt_ms?.length && x.data.series.tcp_5432?.length ? x.data : null
  }, 30000)
  check('time-series metrics stored (rtt, tcp)', !!metrics)

  // ---------- alert workflow ----------
  if (alert) {
    r = await admin.post(`/api/alerts/${alert.id}/ack`)
    check('alert acknowledged', r.status === 200)
    r = await admin.post(`/api/alerts/${alert.id}/note`, { note: 'E2E: kamera manzili tekshirilmoqda' })
    check('alert note', r.status === 200)
    r = await admin.get(`/api/alerts/${alert.id}/history`)
    check('alert history recorded', r.status === 200 && r.data.length >= 3)
  }

  // ---------- network points ----------
  r = await admin.post('/api/network-points', { point_number: 'E2E-101-A', floor_id: fid, pos_x: 4, pos_z: 2, vlan: 20, connected_device_id: realId, cable_connected: true })
  check('create network point', r.status === 201)
  r = await admin.get('/api/network-points?q=E2E-101')
  check('network point occupancy is evidence-based (no switch → unknown)', r.data.items[0]?.occupancy === 'unknown')
  r = await admin.post('/api/network-points', { point_number: 'bad', vlan: 5000 })
  check('invalid VLAN rejected', r.status === 400)

  // ---------- credentials never leak ----------
  r = await admin.post('/api/credentials', { name: 'e2e-cred', version: 'v2c', community: 'TopSecretCommunity42' })
  check('create SNMP credential', r.status === 201)
  r = await admin.get('/api/credentials')
  check('credential secret not returned by API', r.status === 200 && !JSON.stringify(r.data).includes('TopSecretCommunity42'))
  r = await admin.get('/api/audit?limit=50')
  check('credential secret not in audit log', !JSON.stringify(r.data).includes('TopSecretCommunity42'))

  // ---------- reports ----------
  r = await admin.get('/api/reports/devices?format=csv', { raw: true })
  check('CSV report', r.status === 200 && r.data.toString().includes('e2e-postgres'))
  r = await admin.get('/api/reports/devices?format=xlsx', { raw: true })
  check('Excel report (xlsx zip)', r.status === 200 && r.data.subarray(0, 2).toString() === 'PK')
  r = await admin.get('/api/reports/alerts?format=pdf', { raw: true })
  check('PDF report', r.status === 200 && r.data.subarray(0, 4).toString() === '%PDF')

  // ---------- RBAC ----------
  const viewer = new Client()
  const VPW = 'Viewer-Pass-2026!'
  r = await admin.post('/api/users', { username: 'e2e-viewer', password: 'Temp-Viewer-2026!', role: 'viewer' })
  check('create viewer', r.status === 201)
  await viewer.post('/api/auth/login', { username: 'e2e-viewer', password: 'Temp-Viewer-2026!' })
  r = await viewer.post('/api/auth/password', { current: 'Temp-Viewer-2026!', new: VPW })
  check('viewer first-login password change', r.status === 200)
  r = await viewer.get('/api/devices')
  check('viewer can read devices', r.status === 200)
  r = await viewer.post('/api/buildings', { name: 'x', width: 10, depth: 10 })
  check('viewer cannot create (403)', r.status === 403)
  r = await viewer.get('/api/users')
  check('viewer cannot list users (403)', r.status === 403)
  r = await viewer.del(`/api/devices/${realId}`)
  check('viewer cannot delete (403)', r.status === 403)
  r = await viewer.get('/api/demo')
  check('viewer sees demo status (DEMO marker)', r.status === 200 && typeof r.data.enabled === 'boolean')
  check('viewer cannot switch demo mode (403)', (await viewer.put('/api/demo', { enabled: false })).status === 403)

  // ---------- MFA ----------
  const op = new Client()
  r = await admin.post('/api/users', { username: 'e2e-operator', password: 'Temp-Operator-2026!', role: 'operator' })
  await op.post('/api/auth/login', { username: 'e2e-operator', password: 'Temp-Operator-2026!' })
  await op.post('/api/auth/password', { current: 'Temp-Operator-2026!', new: 'Operator-Pass-2026!' })
  r = await op.post('/api/auth/mfa/setup')
  const secret = r.data.secret
  check('MFA setup returns secret', r.status === 200 && /^[A-Z2-7]{32}$/.test(secret))
  r = await op.post('/api/auth/mfa/enable', { code: '000000' })
  check('MFA enable rejects wrong code', r.status === 400)
  r = await op.post('/api/auth/mfa/enable', { code: totp(secret) })
  check('MFA enabled', r.status === 200)
  await op.post('/api/auth/logout')
  r = await op.get('/api/auth/me')
  check('logout invalidates session', r.status === 401)
  r = await op.post('/api/auth/login', { username: 'e2e-operator', password: 'Operator-Pass-2026!' })
  check('login requires MFA', r.status === 200 && r.data.mfa_required === true)
  r = await op.get('/api/devices')
  check('MFA-pending session cannot use API', r.status === 401)
  r = await op.post('/api/auth/mfa', { code: '123456' })
  check('wrong TOTP rejected', r.status === 401)
  r = await op.post('/api/auth/mfa', { code: totp(secret) })
  check('correct TOTP completes login', r.status === 200 && r.data.user?.mfa_enabled === true)
  r = await op.post('/api/buildings', { name: 'Operator bino', width: 20, depth: 20 })
  check('operator can create building', r.status === 201)
  if (r.data?.id) await admin.del(`/api/buildings/${r.data.id}`)
  r = await op.post('/api/discovery/ranges', { cidr: '10.0.0.0/24' })
  check('operator cannot manage discovery (403)', r.status === 403)

  // ---------- discovery ----------
  r = await admin.post('/api/discovery/ranges', { cidr: '8.8.8.0/24' })
  check('public CIDR rejected', r.status === 400)
  r = await admin.post('/api/discovery/ranges', { cidr: '10.0.0.0/16' })
  check('oversized CIDR rejected', r.status === 400)
  r = await admin.post('/api/discovery/ranges', { cidr: DISCOVERY_CIDR, description: 'E2E docker data network' })
  const rangeId = r.data.id
  check('create discovery range', r.status === 201)
  r = await admin.post(`/api/discovery/ranges/${rangeId}/run`)
  check('discovery queued', r.status === 202)
  const run = await waitFor(async () => {
    const x = await admin.get('/api/discovery/runs')
    const it = x.data.find((y) => y.id === r.data.run_id)
    return it && (it.status === 'done' || it.status === 'failed') ? it : null
  }, 90000)
  check('discovery finished', run?.status === 'done', run ? `scanned=${run.hosts_scanned} alive=${run.hosts_alive} new=${run.new_devices}` : 'timeout')
  r = await admin.get('/api/devices?approval=pending&limit=50')
  const pending = r.data.items ?? []
  check('discovered devices await approval (not monitored)', pending.length > 0 && pending.every((d) => !d.monitoring_enabled && d.pos_x == null))
  check('known device not duplicated', !pending.some((d) => d.ip === REAL_IP))
  if (pending[0]) {
    r = await admin.post(`/api/devices/${pending[0].id}/approve`, { type: 'linux_server' })
    check('approve discovered device', r.status === 200)
    for (const p of pending.slice(1)) await admin.post(`/api/devices/${p.id}/reject`)
  }

  // ---------- syslog ingestion ----------
  const marker = 'e2e-syslog-' + crypto.randomBytes(4).toString('hex')
  const sock = dgram.createSocket('udp4')
  await new Promise((res) => sock.send(Buffer.from(`<10>Nov 21 10:00:00 e2e-host app: ${marker}`), SYSLOG_PORT, SYSLOG_HOST, () => res()))
  sock.close()
  const ev = await waitFor(async () => {
    const x = await admin.get('/api/events?kind=syslog&limit=50')
    return x.data.find((e) => e.message.includes(marker))
  }, 20000)
  check('syslog over UDP stored', !!ev, ev ? `severity=${ev.severity}` : 'timeout')

  // ---------- self-monitoring / audit ----------
  r = await admin.get('/api/system')
  check('worker self-monitoring reported', r.status === 200 && r.data.worker && r.data.worker.targets >= 2)
  const hb = r.data.heartbeats ?? {}
  check('scheduler and notifier heartbeats are fresh', hb.engine?.age_sec != null && !hb.engine.stale && hb.notifier?.age_sec != null && !hb.notifier.stale,
    `engine ${hb.engine?.age_sec}s, notifier ${hb.notifier?.age_sec}s`)
  r = await admin.get('/api/alerts?status=active&type=system_worker_down')
  check('no worker-down system alert while the worker runs', r.status === 200 && r.data.total === 0)
  r = await admin.get('/api/alerts?status=all&limit=1')
  const a0 = r.data.items[0]
  check('alert rows carry grouping fields (additive)', !!a0 && 'parent_alert_id' in a0 && typeof a0.child_count === 'number' && typeof a0.child_active === 'number')
  const all = (await admin.get('/api/alerts?status=all&limit=1')).data.total
  const top = (await admin.get('/api/alerts?status=all&top=1&limit=1')).data.total
  check('default alert list unchanged; ?top=1 returns a subset', top <= all, `top ${top} / all ${all}`)
  r = await admin.get('/api/audit?limit=500')
  const actions = new Set(r.data.map((a) => a.action))
  check('audit trail (login, failures, changes)', ['login', 'login_failed', 'device_created', 'password_changed', 'mfa_enabled'].every((a) => actions.has(a)))

  // ---------- branding (organisation logo) ----------
  {
    const before = (await admin.get('/api/branding')).data
    const anon = new Client()
    r = await anon.get('/api/branding')
    check('branding is public (login page logo)', r.status === 200 && typeof r.data.has_logo === 'boolean')
    // 1x1 transparent PNG
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64')
    r = await anon.req('POST', '/api/branding/logo', png, { csrf: false })
    check('anonymous logo upload refused', r.status === 401 || r.status === 403)
    r = await admin.req('POST', '/api/branding/logo', Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>'))
    check('SVG logo refused (script risk)', r.status === 400)
    r = await admin.req('POST', '/api/branding/logo', png)
    check('PNG logo uploaded', r.status === 200 && r.data.has_logo === true)
    const img = await anon.req('GET', '/api/branding/logo', undefined, { raw: true })
    check('logo served as image/png with nosniff', img.status === 200 && img.headers.get('content-type') === 'image/png' && /nosniff/.test(img.headers.get('x-content-type-options') ?? '') && /^public/.test(img.headers.get('cache-control') ?? '') && Buffer.compare(img.data, png) === 0,
      `status ${img.status}, type ${img.headers.get('content-type')}, nosniff ${img.headers.get('x-content-type-options')}, cache ${img.headers.get('cache-control')}, bytes ${img.data?.length}/${png.length}`)
    r = await admin.put('/api/branding', { org_name: 'E2E zavod', effect: 'sparkle' })
    check('unknown logo effect rejected', r.status === 400)
    r = await admin.put('/api/branding', { org_name: 'E2E zavod', effect: 'glow' })
    check('org name and effect saved', r.status === 200 && r.data.org_name === 'E2E zavod' && r.data.effect === 'glow')
    r = await admin.del('/api/branding/logo')
    check('logo removed', r.status === 200 && r.data.has_logo === false)
    // system display name
    check('default system name is Infra3D', before.app_name_custom || before.app_name === 'Infra3D')
    r = await admin.put('/api/branding', { org_name: before.org_name, effect: before.effect, app_name: 'Bad<script>' })
    check('system name with markup rejected', r.status === 400)
    r = await admin.put('/api/branding', { org_name: before.org_name, effect: before.effect, app_name: '  Zavod   NOC ' })
    check('system name saved (normalised)', r.status === 200 && r.data.app_name === 'Zavod NOC' && r.data.app_name_custom === true)
    check('system name is public (login page)', (await anon.get('/api/branding')).data.app_name === 'Zavod NOC')
    r = await admin.put('/api/branding', { org_name: before.org_name, effect: before.effect })
    check('system name kept when not sent', r.data.app_name === 'Zavod NOC')
    r = await admin.post('/api/auth/mfa/setup')
    check('MFA app shows the system name as issuer', r.status === 200 && /issuer=Zavod%20NOC/.test(r.data.uri ?? ''), r.data?.uri?.replace(/secret=[^&]+/, 'secret=…'))
    r = await admin.put('/api/branding', { org_name: before.org_name, effect: before.effect, app_name: '' })
    check('empty system name returns to the default', r.data.app_name === 'Infra3D' && r.data.app_name_custom === false)
    // leave branding as it was before the test
    await admin.put('/api/branding', { org_name: before.org_name, effect: before.effect, app_name: before.app_name_custom ? before.app_name : '' })
  }

  // ---------- Uptime Kuma (simulated instance in the lab) ----------
  {
    r = await admin.get('/api/kuma/summary')
    const sim = (r.data.integrations ?? []).find((i) => i.sim)
    if (!sim) {
      console.log('SKIP  Uptime Kuma checks (simulated Kuma not registered)')
    } else {
      check('kuma summary: simulated instance synced', r.status === 200 && sim.monitors >= 10 && !!sim.last_ok_at && !sim.last_error, `${sim.monitors} monitors`)
      const m = await admin.get('/api/kuma/monitors')
      const maint = m.data.find((x) => x.status === 3)
      check('kuma monitors listed with uptime and simulation label', m.status === 200 && m.data.length >= 10 && m.data.every((x) => x.sim) && m.data.some((x) => x.uptime_24h != null) && !!maint)
      const h = await admin.get(`/api/kuma/monitors/${m.data[0].id}/history?range=1h`)
      check('kuma history buckets', h.status === 200 && h.data.points.length >= 1)
      check('kuma bad status filter rejected', (await admin.get('/api/kuma/monitors?status=9')).status === 400)
      const t = await admin.post(`/api/integrations/${sim.id}/test`)
      check('kuma connection test', t.status === 200 && t.data.hosts >= 10)
      check('expiring certificate opened an alert', (await admin.get('/api/alerts?status=active&type=kuma_cert')).data.total >= 1)
      r = await admin.post('/api/integrations', { kind: 'uptime_kuma', name: 'E2E kuma', url: 'ftp://x', token: 'abcdefgh1234' })
      check('kuma: non-http URL rejected', r.status === 400)
      r = await admin.post('/api/integrations', { kind: 'uptime_kuma', name: 'E2E kuma', url: sim.url, token: 'has space key' })
      check('kuma: malformed API key rejected', r.status === 400)
      r = await admin.post('/api/integrations', { kind: 'uptime_kuma', name: 'E2E kuma', url: sim.url, token: 'uk1_wrong-key-for-test', enabled: false })
      const tmp = r.data.id
      const bad = await admin.post(`/api/integrations/${tmp}/test`)
      check('kuma: wrong API key reported, not hidden', r.status === 201 && bad.status === 502 && /API kalit/.test(bad.data.error ?? ''))
      const list = await admin.get('/api/integrations')
      check('integration list never returns the API key', !JSON.stringify(list.data).includes('uk1_wrong-key-for-test'))
      await admin.del(`/api/integrations/${tmp}`)
    }
  }

  // ---------- factory digital twin (requires SIM_MODE=factory lab) ----------
  await factoryChecks(admin, bid)

  // ---------- cleanup of E2E objects ----------
  for (const id of [realId, deadId]) await admin.del(`/api/devices/${id}`)
  // devices found by the discovery run (approved/rejected above) — keep reruns repeatable
  const disc = await admin.get('/api/devices?approval=all&limit=200&q=' + encodeURIComponent((DISCOVERY_CIDR ?? '').split('.').slice(0, 3).join('.') + '.'))
  for (const d of disc.data.items ?? []) if (d.discovered_at && !d.is_simulated) await admin.del(`/api/devices/${d.id}`)
  await admin.del(`/api/discovery/ranges/${rangeId}`)
  const creds = await admin.get('/api/credentials')
  for (const c of creds.data ?? []) if (c.name === 'e2e-cred') await admin.del(`/api/credentials/${c.id}`)
  await admin.del(`/api/buildings/${bid}`)

  // ---------- demo mode: off -> on through the worker (runs last: it recreates the lab) ----------
  r = await admin.put('/api/demo', {})
  check('demo: request without "enabled" rejected', r.status === 400)
  const demoWait = (want) =>
    waitFor(async () => {
      const d = (await admin.get('/api/demo')).data
      return d.state === 'idle' && d.action === want ? d : null
    }, 300000, 3000)
  r = await admin.put('/api/demo', { enabled: false })
  check('demo: switch-off accepted', r.status === 202 && r.data.state === 'working')
  check('demo: second request while busy refused (409)', (await admin.put('/api/demo', { enabled: true })).status === 409)
  let d = await demoWait('off')
  const realLeft = (await admin.get('/api/devices?limit=1')).data.total
  check('demo off: every simulated device, building and alert removed', !!d && !d.error && d.devices === 0 && d.buildings === 0 && d.alerts === 0, JSON.stringify(d))
  r = await admin.put('/api/demo', { enabled: true })
  d = await demoWait('on')
  check('demo on: simulated factory loaded by the worker', !!d && !d.error && d.devices > 1000 && d.buildings >= 1, JSON.stringify(d))
  check('demo toggling leaves real devices alone', (await admin.get('/api/devices?limit=1')).data.total >= realLeft)
  const kumaSim = (await admin.get('/api/kuma/summary')).data.integrations.some((i) => i.sim)
  check('demo on: simulated Uptime Kuma registered again', kumaSim)
  r = await admin.get('/api/audit?limit=50')
  check('demo switches are audited', JSON.stringify(r.data).includes('demo_enabled') && JSON.stringify(r.data).includes('demo_disabled'))

  r = await admin.post('/api/auth/logout')
  r = await admin.get('/api/auth/me')
  check('admin logout', r.status === 401)

  console.log(`\n${pass} passed, ${failed} failed`)
  process.exit(failed ? 1 : 0)
}

function makeWav(sec = 1, rate = 16000) {
  const n = sec * rate
  const data = Buffer.alloc(n * 2)
  for (let i = 0; i < n; i++) data.writeInt16LE(Math.round(Math.sin((2 * Math.PI * 440 * i) / rate) * 8000), i * 2)
  const h = Buffer.alloc(44)
  h.write('RIFF', 0)
  h.writeUInt32LE(36 + data.length, 4)
  h.write('WAVEfmt ', 8)
  h.writeUInt32LE(16, 16)
  h.writeUInt16LE(1, 20)
  h.writeUInt16LE(1, 22)
  h.writeUInt32LE(rate, 24)
  h.writeUInt32LE(rate * 2, 28)
  h.writeUInt16LE(2, 32)
  h.writeUInt16LE(16, 34)
  h.write('data', 36)
  h.writeUInt32LE(data.length, 40)
  return Buffer.concat([h, data])
}

// phone-call channel against the lab PBX simulator (snmpsim:5060, extension 6099).
// Returns the channel id for the escalation check, or null when the lab is not running.
async function voiceChecks(admin) {
  const community = process.env.SIM_COMMUNITY
  if (!community) {
    console.log('SKIP  voice: SIM_COMMUNITY not set')
    return null
  }
  let h = 0x811c9dc5
  for (const b of Buffer.from('sip:' + community)) h = Math.imul(h ^ b, 0x01000193) >>> 0
  const pass = 'sip_sim_' + h.toString(16).padStart(8, '0')
  const base = { sip_host: 'snmpsim', sip_port: 5060, sip_user: '6099', ring_sec: 10, rounds: 1, require_ack: false }

  let r = await admin.post('/api/notify/channels', { name: 'E2E ATS', kind: 'voice', config: { ...base, sip_password: pass, numbers: ['101@evil.host'] } })
  check('voice: SIP-injection number rejected', r.status === 400)
  r = await admin.post('/api/notify/channels', { name: 'E2E ATS', kind: 'voice', config: { ...base, sip_password: 'wrong-password', numbers: ['200'] } })
  const id = r.data?.id
  check('voice channel created', r.status === 201)
  r = await admin.post(`/api/notify/channels/${id}/test`)
  check('voice: wrong SIP password reported by the PBX', r.status === 502 && /login yoki parol/.test(r.data.error ?? ''), r.data?.error)
  await admin.put(`/api/notify/channels/${id}`, { name: 'E2E ATS', enabled: true, config: { ...base, sip_password: pass, numbers: ['200'] } })
  r = await admin.get('/api/notify/channels')
  const ch = r.data.find((c) => c.id === id)
  check('voice: SIP password never returned', !!ch && ch.config.has_password === true && !JSON.stringify(r.data).includes(pass))
  r = await admin.post(`/api/notify/channels/${id}/test`)
  check('voice: test call answered through the PBX', r.status === 200, r.data?.error)
  r = await admin.get(`/api/notify/channels/${id}/audio`, { raw: true })
  check('voice: built-in signal served as WAV', r.status === 200 && r.headers.get('x-audio-source') === 'default' && r.data.subarray(0, 4).toString() === 'RIFF')
  r = await admin.post(`/api/notify/channels/${id}/audio`, makeWav(1, 16000))
  check('voice: WAV recording converted to 8 kHz', r.status === 200 && Math.abs(r.data.seconds - 1) < 0.01, JSON.stringify(r.data))
  r = await admin.get(`/api/notify/channels/${id}/audio`, { raw: true })
  check('voice: recording served back', r.headers.get('x-audio-source') === 'recording' && r.data.length === 44 + 16000)
  r = await admin.post(`/api/notify/channels/${id}/audio`, Buffer.from('ID3\x03 this is an mp3, not a wav file at all..........................'))
  check('voice: non-WAV upload rejected', r.status === 400)
  r = await admin.del(`/api/notify/channels/${id}/audio`)
  r = await admin.get(`/api/notify/channels/${id}/audio`, { raw: true })
  check('voice: recording removed, back to the signal', r.headers.get('x-audio-source') === 'default')
  return id
}

async function factoryChecks(admin, scratchBuilding) {
  let r = await admin.get('/api/buildings')
  const fac = r.data.find((b) => b.is_simulated && b.name.includes('zavod'))
  if (!fac) {
    console.log('SKIP  factory checks (factory simulation not seeded)')
    return
  }
  r = await admin.get(`/api/buildings/${fac.id}/floors`)
  const f1 = r.data.find((f) => f.level === 1)
  r = await admin.get(`/api/floors/${f1.id}/scene`)
  const sc = r.data
  const cams = sc.devices.filter((d) => d.type === 'ip_camera')
  check('factory scene: zones, walls/lines, cameras with sectors', sc.rooms.length >= 10 && sc.shapes.some((s) => s.kind === 'wall') && sc.shapes.some((s) => s.kind === 'conveyor') && cams.length > 500 && cams.every((c) => c.heading != null && c.fov && c.range))
  check('factory scene carries discovered cable links', sc.links.length > 500, `${sc.links.length} links`)
  const kinds = sc.shapes.reduce((m, s) => ((m[s.kind] = (m[s.kind] ?? 0) + 1), m), {})
  check('factory has receiving/shipping docks, entrances, exits, stairs and named machines',
    kinds.dock_in >= 1 && kinds.dock_out >= 1 && kinds.entrance >= 1 && kinds.exit >= 1 && kinds.stairs >= 1 &&
      sc.shapes.filter((s) => s.kind === 'machine').every((s) => s.label),
    JSON.stringify(kinds))
  r = await admin.put(`/api/floors/${f1.id}/shapes`, [{ kind: 'teleport', x: 1, z: 1, w: 1, d: 1, h: 1, rotation: 0, thickness: 0.3, label: null, color: null }])
  check('unknown plan element kind rejected (plan untouched)', r.status === 400)

  // connection chain camera -> access -> distribution -> core
  const cam = cams.find((c) => sc.links.some((l) => l.a === c.id))
  r = await admin.get(`/api/devices/${cam.id}/path`)
  const path = r.data.path
  check('camera path reaches the core switch', path.length === 4 && path[path.length - 1].name === 'SIM-CORE-01' && !!path[0].peer_port, path.map((h) => `${h.name}${h.peer_port ? '[' + h.peer_port + ']' : ''}`).join(' -> '))
  r = await admin.get(`/api/devices/${path[1].device_id}/ports`)
  check('access switch port panel lists the camera on its port', r.status === 200 && r.data.some((p) => p.device_id === cam.id && p.name === path[0].peer_port) && r.data.some((p) => p.uplink))

  // topology page shows discovered uplinks (LLDP/FDB/manual), not only network points
  r = await admin.get('/api/topology?simulated=yes')
  const tl = r.data.links ?? []
  const ids = new Set(r.data.nodes.map((n) => n.id))
  check('topology carries discovered links', r.status === 200 && tl.length > 500 && tl.some((l) => l.kind === 'lldp') && tl.some((l) => l.kind === 'fdb') && Array.isArray(r.data.edges),
    `${tl.length} links, ${r.data.edges.length} point edges, ${r.data.nodes.length} nodes`)
  check('every topology link ends on a returned node', tl.every((l) => ids.has(l.source) && ids.has(l.target)))
  check('camera uplink visible in topology', tl.some((l) => l.target === cam.id && l.source === path[1].device_id))

  // printable PDF of a 3D view: picture from the client, numbers from the database
  r = await admin.req('POST', `/api/floors/${f1.id}/snapshot.pdf`, makePng(320, 180), { raw: true })
  check('3D snapshot → printable PDF', r.status === 200 && r.headers.get('content-type') === 'application/pdf' && r.data.subarray(0, 4).toString() === '%PDF', `${r.data.length} bytes`)
  r = await admin.req('POST', `/api/floors/${f1.id}/snapshot.pdf`, Buffer.from('GIF89a not a png'), { raw: true })
  check('snapshot PDF refuses non-PNG input', r.status === 400)
  r = await new Client().req('POST', `/api/floors/${f1.id}/snapshot.pdf`, makePng(32, 32), { raw: true, csrf: false })
  check('snapshot PDF requires sign-in', r.status === 401)

  // grouped alerts: children of an upstream failure are listed under the parent
  r = await admin.get('/api/alerts?status=all&top=1&limit=500&source=simulated')
  const parent = r.data.items.find((a) => a.child_count > 0)
  if (parent) {
    const kids = await admin.get(`/api/alerts?status=all&parent=${parent.id}&limit=500`)
    check('alert group: ?parent lists exactly child_count children', kids.data.total === parent.child_count && kids.data.items.every((k) => k.parent_alert_id === parent.id),
      `#${parent.id} ${parent.title}: ${kids.data.total}`)
    const hidden = await admin.get(`/api/alerts?status=all&top=1&parent=${parent.id}&limit=500`)
    const parentActive = parent.status !== 'resolved'
    check('top=1 hides children only while the parent is active', hidden.data.total === (parentActive ? 0 : parent.child_count))
  } else {
    console.log('SKIP  alert group checks (no grouped simulated outage yet)')
  }
  // acknowledging a parent can take its open children along (simulated alerts only)
  r = await admin.get('/api/alerts?status=open&top=1&limit=500&source=simulated')
  const openParent = r.data.items.find((a) => a.child_active > 0)
  if (openParent) {
    const openKids = (await admin.get(`/api/alerts?status=open&parent=${openParent.id}&limit=500`)).data.total
    r = await admin.post(`/api/alerts/${openParent.id}/ack?children=1`)
    check('ack with children acknowledges the open child alerts', r.status === 200 && r.data.children_acknowledged === openKids, `${r.data.children_acknowledged}/${openKids}`)
    const acked = (await admin.get(`/api/alerts?status=acknowledged&parent=${openParent.id}&limit=5`)).data.items
    let found = false
    for (const k of acked) {
      const h = (await admin.get(`/api/alerts/${k.id}/history`)).data
      if (h.some((x) => x.action === 'acknowledged' && (x.note ?? '').includes(`#${openParent.id}`))) found = true
    }
    check('each child gets its own history row', openKids === 0 || found)
  } else {
    console.log('SKIP  ack-with-children check (no open grouped outage right now)')
  }

  // manual uplink beats discovery; loop refused
  r = await admin.put(`/api/devices/${path[3].device_id}/uplink`, { switch_id: cam.id })
  check('uplink creating a loop is refused', r.status === 400)

  // floor plan editor round trip on the scratch building
  r = await admin.get(`/api/buildings/${scratchBuilding}/floors`)
  const sf = r.data[0]
  const shapes = [
    { kind: 'wall', points: [[0, 0], [10, 0], [10, 8]], thickness: 0.3, h: 0, x: 0, z: 0, w: 0, d: 0, rotation: 0, label: null, color: null },
    { kind: 'conveyor', x: 2, z: 3, w: 6, d: 1.2, h: 1, rotation: 0, thickness: 0.25, label: 'Test liniya', color: null },
  ]
  r = await admin.put(`/api/floors/${sf.id}/shapes`, shapes)
  const back = await admin.get(`/api/floors/${sf.id}/shapes`)
  check('plan shapes saved and read back', r.status === 200 && back.data.length === 2 && back.data[0].points.length === 3 && back.data[1].label === 'Test liniya')
  r = await admin.put(`/api/floors/${sf.id}/shapes`, [{ ...shapes[0], points: [[0, 0], [5000, 0]] }])
  check('shape outside the building is rejected', r.status === 400)

  // e-mail channel through the local mailpit sink + automatic notification of a simulated fault
  r = await admin.post('/api/notify/channels', { name: 'E2E mailpit', kind: 'email', config: { host: 'mailpit', port: 1025, security: 'none', from: 'NOC <noc@zavod.test>', to: ['it@zavod.test'] } })
  const chId = r.data.id
  check('e-mail channel created', r.status === 201)
  r = await admin.get('/api/notify/channels')
  check('channel secrets never returned', !JSON.stringify(r.data).includes('password":"') && r.data.some((c) => c.id === chId))
  r = await admin.post(`/api/notify/channels/${chId}/test`)
  const mail = await waitFor(async () => {
    const m = await fetch('http://mailpit:8025/api/v1/messages').then((x) => x.json())
    return m.messages?.find((x) => x.Subject.includes('sinov'))
  }, 15000)
  check('test e-mail delivered (mailpit)', r.status === 200 && !!mail)

  const voice = await voiceChecks(admin)

  await admin.put('/api/notify/settings', { hold_sec: 5, public_url: 'https://noc.zavod.test:9443' })
  r = await admin.post('/api/notify/rules', { name: 'E2E sim', channel_id: chId, min_severity: 'low', include_simulated: true, notify_resolved: false })
  const ruleId = r.data.id
  let voiceRule = null
  if (voice) {
    // escalation: busy -> next person answers and presses 1 -> alert acknowledged by phone
    await admin.put(`/api/notify/channels/${voice}`, { name: 'E2E ATS', enabled: true, config: { sip_host: 'snmpsim', sip_user: '6099', numbers: ['486', '100'], ring_sec: 10, rounds: 1, require_ack: true } })
    voiceRule = (await admin.post('/api/notify/rules', { name: 'E2E ATS', channel_id: voice, min_severity: 'low', include_simulated: true, notify_resolved: false })).data.id
  }
  // a factory device (placed + cabled) so the message can name location and switch port
  const sent = await waitFor(async () => {
    const l = await admin.get('/api/notify/log?limit=100')
    return l.data.find((x) => x.channel_id === chId && x.kind === 'opened' && x.status === 'sent' && x.message.includes('SIM-'))
  }, 240000, 5000)
  check('simulated fault notified automatically', !!sent, sent ? sent.message.split('\n').slice(0, 2).join(' | ') : 'timeout (no fault within 3 min)')
  // a root-cause switch has no uplink of its own: then the message lists the affected devices instead
  check('notification names location and switch port (or affected devices)', !!sent && /Joy: .+/.test(sent.message) && (/Ulanish: .+port/.test(sent.message) || /Ta'sirlangan: \d+/.test(sent.message) || sent.kind === 'digest'))
  if (voice) {
    const call = await waitFor(async () => {
      const l = await admin.get('/api/notify/log?limit=100')
      // later queued calls for the same alert stop once it is acknowledged: find the call that did it
      return l.data.find((x) => x.channel_id === voice && x.kind !== 'test' && /1 bosildi/.test(x.message))
    }, 120000, 3000)
    check(
      'phone escalation: busy number skipped, next one pressed 1',
      !!call && call.status === 'sent' && /486 · band/.test(call.message) && /100 · javob berdi, 1 bosildi/.test(call.message),
      call ? call.message.split('Qo\'ng\'iroqlar:')[1]?.trim().replace(/\n/g, ' | ') : 'timeout',
    )
    let byPhone = false
    for (const id of call?.alert_ids ?? []) {
      const h = await admin.get(`/api/alerts/${id}/history`)
      if (JSON.stringify(h.data).includes('telefon 100')) byPhone = true
    }
    check('alert acknowledged by the phone call (history names the number)', byPhone)
    await admin.del(`/api/notify/rules/${voiceRule}`)
    await admin.del(`/api/notify/channels/${voice}`)
  }
  await admin.del(`/api/notify/rules/${ruleId}`)
  await admin.del(`/api/notify/channels/${chId}`)
  await admin.put('/api/notify/settings', { hold_sec: 60, public_url: null })

  // root cause on simulated outages
  r = await admin.get('/api/alerts?status=open&limit=200')
  // only factory devices: their cabling is known, so a cause must be stated (no link = no claim)
  const offline = r.data.items.filter((a) => a.type.endsWith('_offline') && a.source === 'simulated' && (a.device_name ?? '').startsWith('SIM-'))
  const explained = offline.filter((a) => a.root_cause)
  check('offline alerts carry an evidence-based root cause', offline.length === 0 || explained.length / offline.length >= 0.8, `${explained.length}/${offline.length}`)
}

main().catch((e) => {
  console.error('FATAL', e)
  process.exit(2)
})
