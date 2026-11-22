# Arxitektura

## Umumiy ko‘rinish

```mermaid
flowchart LR
  subgraph edge[edge tarmoq]
    B[Brauzer] -- HTTPS/WSS 9443 --> W[web: Nginx<br/>TLS, CSP, rate limit]
  end
  subgraph app[app tarmoq — internal]
    W -- /api, /api/ws --> A[api: Go<br/>REST + WebSocket<br/>auth, RBAC, MFA, audit]
  end
  subgraph data[data tarmoq — internal]
    A --> P[(PostgreSQL 16<br/>+ TimescaleDB)]
    A --> R[(Redis<br/>sessiya, pub/sub)]
    K --> P
    K --> R
  end
  subgraph monitor[monitor tarmoq]
    K[worker: Go<br/>monitoring engine] -- ICMP / SNMP / TCP / SMTP --> D[Qurilmalar]
    D -- SNMP trap 1162/udp<br/>syslog 1514/udp --> K
  end
  R -- pub/sub: device_status, alert, port_status --> A
```

* **Modular monolith**: bitta Go binary (`infra3d api|worker|…`), lekin `api` va `worker` alohida konteynerlar. Worker gorizontal masshtablash uchun ajratilgan (keyingi bosqich: qurilmalarni worker’lar orasida shard qilish).
* **Tarmoq segmentatsiyasi**: Postgres/Redis faqat `internal` tarmoqda; tashqariga faqat Nginx va trap/syslog UDP portlari ochiq.
* **Real-time**: worker holat o‘zgarishini Redis pub/sub’ga yuboradi → API barcha WebSocket mijozlarga tarqatadi. UI polling qilmaydi; sekin mijoz boshqalarni sekinlashtirmasligi uchun uziladi.

## Backend paketlari (`backend/internal`)

| Paket | Vazifa |
|---|---|
| `api` | HTTP router (chi), middleware: auth → rate limit → CSRF → majburiy parol almashtirish → RBAC; barcha handler’lar |
| `auth` | Redis sessiyalari (HttpOnly/Secure/SameSite=Strict cookie), bcrypt(12), parol siyosati, TOTP (RFC 6238), rate limit |
| `secret` | AES-256-GCM — SNMP credential va MFA sirlari bazada shifrlangan |
| `monitor` | Scheduler + bounded worker pool, per-device circuit breaker, jitter, ICMP (unprivileged), SNMP v2c/v3, TCP, SMTP/TLS, batch COPY writer, alert qoidalari, trap/syslog qabul qiluvchilar, discovery |
| `alerts` | Dedup (partial unique index `dedup_key WHERE status<>'resolved'`), auto-resolve, tarix |
| `realtime` | Redis → WebSocket hub |
| `domain` | Qurilma turlari, IP/CIDR/MAC validatsiyasi (SSRF himoyasi), klassifikatsiya |
| `snmpsim` | Faqat test: SNMPv2c agent simulyatori (UDP port = qurilma) |
| `store` | pgx pool, embedded migratsiyalar (advisory lock) |

## Ma’lumotlar modeli (ER)

```mermaid
erDiagram
  buildings ||--o{ floors : has
  floors ||--o{ rooms : has
  buildings ||--o{ devices : located
  floors ||--o{ devices : located
  rooms ||--o{ devices : located
  credential_profiles ||--o{ devices : "snmp auth"
  devices ||--o{ interfaces : "SNMP ifTable"
  devices ||--o{ network_points : "switch_device_id"
  devices ||--o{ network_points : "connected_device_id"
  interfaces ||..o{ network_points : "switch_port_index → occupancy"
  devices ||--o{ alerts : raises
  alerts ||--o{ alert_history : log
  users ||--o{ alerts : assigned
  discovery_ranges ||--o{ discovery_runs : runs
  devices ||--o{ metrics : "hypertable"
  devices ||--o{ events : "hypertable (syslog/trap)"
```

* `network_points_v` view — bandlik **faqat dalildan** hisoblanadi: qo‘lda belgilangan `reserved/faulty` → switch porti `ifAdminStatus/ifOperStatus` → `cable_connected`. Switch javob bermasa holat `unknown`.
* `metrics`: TimescaleDB hypertable, 1 kunlik chunk, 7 kundan keyin siqish, 365 kun retention. `events`: 90 kun.
* Har bir metrika/alert/event `source = real | simulated`; qurilma `is_simulated`, `monitoring_enabled=false` → `unmonitored`.

## Monitoring engine

```
refresh (15 s) ─► targets map ─► dispatcher (200 ms tick) ─► bounded queue (4096) ─► N workers (128)
                                   │  due? breaker open?          full → skip + count       │
                                   ▼                                                        ▼
                             next = now + interval ± 10% jitter          poll: ICMP / SNMP / TCP / SMTP (timeout’lar bilan)
                                                                                            │
                     batch COPY (2 s / 5000 qator) ◄── metrics ◄────── handle ──► UPDATE devices, interfaces (faqat o‘zgarganlar)
                                                                            └──► holat o‘zgardi → Redis pub/sub + alert (dedup)
```

* 3 ta ketma-ket muvaffaqiyatsizlikdan keyin qurilma eksponensial backoff bilan (maks. 10 daqiqa) tekshiriladi — o‘lik qurilmalar resurs yemaydi.
* Trap/syslog har bir manba IP uchun token-bucket bilan cheklangan.
* Engine o‘z ko‘rsatkichlarini (`poll/s`, navbat, o‘tkazilgan, yo‘qotilgan) har 5 s Redis’ga yozadi → UI “Texnik xizmat” sahifasi.

## Frontend

React 18 + TypeScript + Vite + Tailwind; server holati TanStack Query, UI holati Zustand. 3D — React Three Fiber:

* Har bir qurilma shakli uchun **bitta `InstancedMesh`** (3000 qurilma ≈ 3 draw call), `frameloop="demand"` (o‘zgarish bo‘lmasa GPU ishlamaydi).
* Jonli holat `live.ts` dagi React’dan tashqari Map orqali — WebSocket xabari faqat bitta instance rangini o‘zgartiradi, React qayta render qilmaydi.
* Faqat joriy qavat to‘liq chiziladi; qolganlari shaffof plita/kontur. Sahifalar va og‘ir kutubxonalar (three, echarts) lazy-load.
* Jadval qatorlari virtualizatsiya qilingan, filtr/saralash/pagination serverda.
* GLB import: Draco o‘chirilgan (dekoder CDN’dan yuklanardi — offline talab).
