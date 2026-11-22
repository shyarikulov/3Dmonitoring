// Load measurement against the running stack (inside a container).
//  - N concurrent WebSocket clients: end-to-end latency worker → Redis → API → nginx → client
//  - monitoring engine self-metrics sampled over time
//  - API latency at a fixed request rate
const BASE = process.env.BASE_URL ?? 'https://web:8443'
const PW = process.env.NEW_ADMIN_PASSWORD
const DURATION = Number(process.env.DURATION_S ?? 300)
const WS_CLIENTS = Number(process.env.WS_CLIENTS ?? 500)
const RPS = Number(process.env.RPS ?? 40)

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const pct = (arr, p) => {
  if (!arr.length) return null
  const s = [...arr].sort((a, b) => a - b)
  return s[Math.min(s.length - 1, Math.floor((p / 100) * s.length))]
}

let cookie = ''
let csrf = ''
async function req(method, path, body) {
  const h = { cookie }
  if (method !== 'GET') h['x-csrf-token'] = csrf
  if (body) h['content-type'] = 'application/json'
  const r = await fetch(BASE + path, { method, headers: h, body: body ? JSON.stringify(body) : undefined })
  for (const c of r.headers.getSetCookie?.() ?? []) if (c.startsWith('infra3d_session=')) cookie = c.split(';')[0]
  const data = (r.headers.get('content-type') ?? '').includes('json') ? await r.json() : await r.text()
  return { status: r.status, data }
}

async function main() {
  const login = await req('POST', '/api/auth/login', { username: 'admin', password: PW })
  if (login.status !== 200) throw new Error('login failed ' + login.status)
  csrf = login.data.user.csrf

  // ---- WebSocket fan-out ----
  const lat = []
  const perType = {}
  let wsOpen = 0
  let wsErr = 0
  const sockets = []
  const wsURL = BASE.replace('https', 'wss') + '/api/ws'
  for (let i = 0; i < WS_CLIENTS; i++) {
    const ws = new WebSocket(wsURL, { headers: { cookie } })
    ws.onopen = () => wsOpen++
    ws.onerror = () => wsErr++
    ws.onmessage = (ev) => {
      try {
        const m = JSON.parse(ev.data)
        if (m.ts) {
          const d = Date.now() - m.ts
          lat.push(d)
          perType[m.type] = (perType[m.type] ?? 0) + 1
        }
      } catch {}
    }
    sockets.push(ws)
    if (i % 50 === 49) await sleep(100)
  }
  await sleep(3000)
  console.log(`ws: ${wsOpen}/${WS_CLIENTS} connected, errors=${wsErr}`)

  // ---- engine samples ----
  const samples = []
  const started = Date.now()
  const sampler = (async () => {
    while (Date.now() - started < DURATION * 1000) {
      const s = await req('GET', '/api/system')
      const o = await req('GET', '/api/overview?simulated=yes')
      const w = s.data.worker ?? {}
      samples.push({
        t: Math.round((Date.now() - started) / 1000),
        targets: w.targets, pps: +(w.polls_per_sec ?? 0).toFixed(1), avg_ms: +(w.avg_poll_ms ?? 0).toFixed(1),
        queue: w.queue_len, inflight: w.inflight, skipped: w.skipped_queue_full, dropped: w.dropped_rows,
        online: o.data.devices?.online, offline: o.data.devices?.offline, degraded: o.data.devices?.degraded, unknown: o.data.devices?.unknown,
        ws: s.data.ws_clients, db: s.data.db_size,
      })
      console.log(JSON.stringify(samples.at(-1)))
      await sleep(30000)
    }
  })()

  // ---- API latency at fixed rate (after engine has warmed up) ----
  await sleep(Math.min(60, DURATION / 3) * 1000)
  const b = await req('GET', '/api/buildings')
  const sim = b.data.find((x) => x.is_simulated)
  const floors = (await req('GET', `/api/buildings/${sim.id}/floors`)).data
  const endpoints = ['/api/overview', '/api/devices?limit=100&sort=status', `/api/floors/${floors[0].id}/scene`, '/api/alerts?limit=100', '/api/network-points?limit=100']
  const apiLat = Object.fromEntries(endpoints.map((e) => [e, []]))
  const codes = {}
  const testS = 30
  const t0 = Date.now()
  const inflight = []
  let n = 0
  while (Date.now() - t0 < testS * 1000) {
    const ep = endpoints[n++ % endpoints.length]
    const s = performance.now()
    inflight.push(
      fetch(BASE + ep, { headers: { cookie } })
        .then(async (r) => {
          await r.arrayBuffer()
          codes[r.status] = (codes[r.status] ?? 0) + 1
          apiLat[ep].push(performance.now() - s)
        })
        .catch(() => (codes.err = (codes.err ?? 0) + 1)),
    )
    await sleep(1000 / RPS)
  }
  await Promise.all(inflight)

  await sampler
  for (const s of sockets) s.close()

  const summary = {
    duration_s: DURATION,
    ws: { clients: WS_CLIENTS, connected: wsOpen, errors: wsErr, messages: lat.length, by_type: perType, latency_ms: { p50: pct(lat, 50), p95: pct(lat, 95), p99: pct(lat, 99), max: pct(lat, 100) } },
    api: {
      rps: RPS, seconds: testS, status_codes: codes,
      latency_ms: Object.fromEntries(Object.entries(apiLat).map(([k, v]) => [k, { n: v.length, p50: +pct(v, 50)?.toFixed(1), p95: +pct(v, 95)?.toFixed(1), p99: +pct(v, 99)?.toFixed(1) }])),
    },
    engine_last: samples.at(-1),
  }
  console.log('SUMMARY ' + JSON.stringify(summary, null, 2))
  process.exit(0)
}

main().catch((e) => {
  console.error('FATAL', e)
  process.exit(2)
})
