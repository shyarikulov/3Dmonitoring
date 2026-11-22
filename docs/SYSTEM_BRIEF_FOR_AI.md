# Infra3D: tizim haqida to'liq ma'lumot (AI tahlili uchun)

> **Bu hujjatni o'qiyotgan AI uchun vazifa**
>
> Quyida Infra3D platformasining hozirgi holati to'liq yozilgan: maqsadi, arxitekturasi, texnologiyalari, ma'lumotlar modeli, API, imkoniyatlari, cheklovlari va sinov natijalari. Hujjat oxirida (§14) aniq so'rov bor.
>
> 1. Tizimni tahlil qiling: zaif joylar, yetishmayotgan imkoniyatlar, xavflar.
> 2. Qo'shilishi kerak bo'lgan imkoniyatlarni muhimlik bo'yicha tartiblab bering.
> 3. Har bir imkoniyat uchun kod yozadigan AI agentga (Claude Code) beriladigan **tayyor prompt** yozing.
>
> Prompt §13 dagi qat'iy cheklovlarga mos bo'lishi shart. Hozir mavjud bo'lgan narsani "yangi" deb taklif qilmang: §6 va §7 ni diqqat bilan o'qing.

---

## 1. Tizimning maqsadi

**Infra3D**: korxona binosining 3D raqamli nusxasi (digital twin) va IT infratuzilmani real vaqtda monitoring qilish platformasi.

**Asosiy foydalanish holati.** Yirik qandolat ishlab chiqarish zavodi, quyidagi qurilmalar bilan:
- ~1000 IP kamera;
- ~250 ishchi kompyuter;
- ~60 printer;
- ~120 Wi-Fi access point;
- ~70 switch (core → distribution → access ierarxiyasi).

Tizim ofis, ombor va kampuslar uchun ham mo'ljallangan.

**Tizim javob beradigan savollar:**
- Qaysi qurilma ishlamayapti va u binoning qayerida (bino → qavat → sex/xona → aniq koordinata) joylashgan?
- Nima uchun ishlamayapti? Dalilga asoslangan sabab: kabel/PoE uzilgan, switch porti o'chirilgan, qurilma osilib qolgan, yuqoridagi switch o'chgan.
- Qaysi kamera qaysi switchning qaysi portiga ulangan va switch qayerga ulangan (to'liq fizik zanjir)?
- Kamera qaysi joyni ko'radi? Qaysi joy hozir hech bir ishlayotgan kamera nazoratida emas (ko'r zona)?
- Muammo haqida kimga, qaysi kanal orqali, qachon xabar beriladi?

**Foydalanuvchilar:**
- NOC/IT operatorlari;
- tarmoq administratorlari;
- xavfsizlik (CCTV) bo'limi;
- rahbariyat (umumiy holat va hisobotlar).

**Asosiy tamoyillar (o'zgarmas):**
1. **Faqat aniq ma'lumot.** Har bir metrika, hodisa va event `source = real | simulated` bilan belgilanadi. Qurilma holati `online | offline | degraded | unknown | unmonitored` dan biri. Simulyatsiya hech qachon real sifatida ko'rsatilmaydi. Eskirgan ma'lumot `unknown` hisoblanadi, `online` emas.
2. Ishonchli joylashuv bo'lmasa, qurilma 3D modelga taxminan joylashtirilmaydi.
3. Qurilmalarga faqat **read-only** ulanish. Konfiguratsiya yoki boshqaruv buyrug'i yuborilmaydi; kelajakda faqat alohida ruxsat va tasdiq bilan yuboriladi.
4. Tashqi tizimlar (Zabbix, Wazuh, Grafana) bilan faqat read-only integratsiya.
5. Credentiallar frontendga yuborilmaydi va loglarga yozilmaydi.
6. **Offline ishlash.** Asosiy funksiyalar internetga bog'liq emas: shriftlar, 3D dekoderlar va kutubxonalar lokal.
7. Ishlamaydigan tugma, soxta grafik va dekorativ element yo'q.
8. Unumdorlik va xavfsizlik bo'yicha har bir da'vo o'lchov yoki test bilan tasdiqlanadi.

---

## 2. Arxitektura

```
Brauzer ──HTTPS/WSS 9443──► web (Nginx: TLS, CSP, rate limit, SPA)
                              │ /api, /api/ws
                              ▼
                            api (Go: REST + WebSocket, auth, RBAC, MFA, audit)
                              │                    ▲ Redis pub/sub (device_status, alert, port_status)
                              ▼                    │
                 PostgreSQL 16 + TimescaleDB    Redis 7.4 (sessiya, navbat, pub/sub, rate limit)
                              ▲                    ▲
                              │                    │
                            worker (Go: monitoring engine)
                              │ ICMP / SNMP / TCP / SMTP / LLDP-FDB-ARP / Zabbix API / Telegram / SMTP / Webhook
                              ▼
                        Qurilmalar  ──SNMP trap 1162/udp, syslog 1514/udp──► worker
```

**Modular monolith.** Bitta Go binary bor (`infra3d api | worker | snmpsim | seed-sim ...`), lekin `api` va `worker` alohida konteynerlarda ishlaydi. Worker gorizontal masshtablash uchun ajratilgan, ammo qurilmalarni bir nechta worker orasida bo'lish (sharding) hali qilinmagan.

**Tarmoq segmentatsiyasi.** Docker tarmoqlari: `edge`, `app` (internal), `data` (internal), `monitor`.
- Postgres va Redis faqat ichki tarmoqda.
- Tashqariga faqat Nginx (9443/9080) va trap/syslog UDP portlari ochiq.
- **API konteyneri tashqi tarmoqqa chiqmaydi.** Tashqi so'rovlarni (Telegram, SMTP, Zabbix) faqat worker yuboradi. API vazifani Redis navbati orqali beradi va natijani result kalitidan kutadi.

**Real vaqt.** Oqim: worker → Redis pub/sub → API WebSocket hub → brauzer. UI polling qilmaydi. Sekin mijoz boshqalarni sekinlashtirmasligi uchun uziladi.

**Monitoring engine konveyeri:**
```
refresh (15 s) → targets map → dispatcher (200 ms tick) → bounded queue (4096) → 128 worker goroutine
  → poll (ICMP/SNMP/TCP/SMTP, timeoutlar bilan) → batch COPY (2 s / 5000 qator) metrics
  → faqat o'zgarganlar UPDATE devices/interfaces → holat o'zgarsa Redis pub/sub + alert
```
- Poll vaqti butun interval bo'ylab ±10% jitter bilan tarqatiladi.
- Har bir qurilma uchun circuit breaker bor: 3 ta ketma-ket muvaffaqiyatsizlikdan keyin eksponensial backoff boshlanadi (maksimum 10 daqiqa).
- Trap va syslog har bir manba IP uchun token-bucket bilan cheklanadi.
- Engine o'z ko'rsatkichlarini (poll/s, navbat, o'tkazib yuborilgan, yo'qotilgan) har 5 soniyada Redis'ga yozadi. Ular UI dagi "Texnik xizmat" sahifasida ko'rinadi.

---

## 3. Texnologiyalar

| Qatlam | Texnologiya |
|---|---|
| Frontend | React 18, TypeScript, Vite, Tailwind CSS (CSS o'zgaruvchilari orqali tokenlar), o'zimizning `components/ui.tsx` komponentlari (shadcn/ui ishlatilmaydi), lucide-react, React Router 7 |
| 3D | Three.js, React Three Fiber, Drei (InstancedMesh, `frameloop="demand"`) |
| Grafiklar | ECharts 6 |
| Holat | Zustand (UI), TanStack Query (server), React'dan tashqari `live.ts` Map (jonli holat) |
| Backend | Go 1.26, chi router, pgx, gosnmp, go-redis |
| Ma'lumotlar | PostgreSQL 16 + TimescaleDB 2.17.2 (hypertable, siqish, retention) |
| Kesh va navbat | Redis 7.4 |
| Proxy | Nginx (TLS 1.2/1.3) |
| Infratuzilma | Docker Compose; konteynerlar non-root, read-only FS, `cap_drop: ALL` |
| Testlar | Go test (unit + integratsiya), Vitest, Playwright (Chromium), Node skriptlari (API E2E, yuklama) |
| Sinov vositalari | SNMP simulyatori (o'zimizniki, Go), mailpit (ichki SMTP qopqon) |
| UI tili | O'zbek (lotin) asosiy, ingliz ikkinchi. EN qisman: navigatsiya va umumiy kalitlar tarjima qilingan, sahifa matnlarining ko'pi o'zbekcha qattiq yozilgan. Dark theme asosiy, light ham bor |

Kod hajmi: backend + frontend ≈ 20 000 qator (Go + TS/TSX).

---

## 4. Docker servislari

| Servis | Profil | Vazifasi |
|---|---|---|
| `postgres` | asosiy | TimescaleDB, `./data/postgres` |
| `redis` | asosiy | `./data/redis` |
| `api` | asosiy | REST + WebSocket (ichki :8080) |
| `worker` | asosiy | Monitoring, trap 1162/udp, syslog 1514/udp, topologiya, bildirishnomalar, Zabbix sync |
| `web` | asosiy | Nginx + SPA; 9443 HTTPS, 9080 → HTTPS |
| `snmpsim` | lab | SNMP simulyatori (`SIM_MODE=factory` yoki `lab`) |
| `mailpit` | lab | Sinov e-mail qabul qiluvchi |
| `seed-sim` | tools | Simulyatsiya ma'lumotini yaratish yoki o'chirish |
| `go-dev`, `web-dev` | tools | Build, test, lint (golang:1.26-alpine, node:22-alpine) |
| `smoke` | tools | API E2E |
| `e2e` | tools | Playwright UI E2E |
| `backup` | tools | pg_dump / restore → `./backups` |

Barcha ma'lumotlar loyiha papkasida saqlanadi (bind mount): `data/{postgres,redis,models,certs}` va `.cache/`.

Asosiy muhit o'zgaruvchilari:
- `SECRET_KEY`: AES-GCM kaliti.
- `ADMIN_INITIAL_PASSWORD`, `REDIS_PASSWORD`.
- `HTTPS_PORT`, `HTTP_PORT`, `TRAP_PORT`, `SYSLOG_PORT`.
- `TOPOLOGY_MINUTES` (standart 15).
- `SIM_MODE`, `SIM_COUNT`.

---

## 5. Ma'lumotlar modeli (PostgreSQL)

Migratsiyalar: `001_init.sql`, `002_factory.sql`. Ular binary ichiga joylangan va advisory lock bilan bajariladi.

**Tashkilot va joy**
- `buildings`: name, address, width, depth, model_file (GLB), is_simulated.
- `floors`: building_id, level, name, height, plan_image va uning geometriyasi (fon reja rasmi, masshtab).
- `rooms`: zona yoki xona; x, z, w, d (to'rtburchak). Turlari: `production, warehouse, cold_storage, packaging, loading, lab, canteen, office, server, technical, corridor, other`.
- `floor_shapes`: reja elementlari. Turlari: `wall, column, machine, conveyor, rack, door, label`. Nuqtalari JSON ko'rinishida.

**Qurilmalar**
- `devices`:
  - Identifikatsiya: name, type, ip, mac (`mac_source`), vendor, model, firmware, serial.
  - Joy: building_id, floor_id, room_id, pos_x, pos_z, `mount_h`.
  - Kamera sektori: `heading_deg`, `fov_deg`, `range_m`, `tilt_deg`.
  - Monitoring sozlamalari: monitoring_enabled, monitor_icmp, monitor_snmp, snmp_port, credential_id, tcp_ports[], poll_interval_sec (10–3600).
  - Holat manbasi: `monitor_source` (native | zabbix | both), `zabbix_hostid`.
  - Boshqa xossalar: criticality (low/normal/high/critical), approval (approved/pending/rejected), is_simulated.
  - Joriy holat: status, last_seen, last_rtt_ms, last_loss, sys_name, sys_descr, uptime_sec, cpu, mem.
- Qurilma turlari: `desktop, laptop, windows_server, linux_server, switch, router, firewall, access_point, ip_phone, ip_camera, nvr, printer, ups, storage, smtp_server, iot, other`.
- `interfaces`: SNMP ifTable (device_id, if_index, name, admin_status, oper_status, speed_mbps, in_errors, out_errors).
- `credential_profiles`: snmp_v2c | snmp_v3. Sir AES-256-GCM bilan shifrlangan.

**Ulanishlar va topologiya**
- `links`: qurilma → yuqori qurilma (switch) + port.
  - Manba: `manual | lldp | fdb`; ishonch: high/medium/low.
  - `effective_links` view: har bir qurilma uchun bitta ulanish, ustuvorlik `manual > lldp > fdb`.
- `topology_runs`: har bir topologiya tekshiruvining natijasi va statistikasi.
- `network_points`: devordagi rozetka → patch panel → switch port, VLAN, ulangan qurilma.
  - `network_points_v` bandlikni faqat dalildan hisoblaydi (switch port admin/oper status).

**Hodisalar va metrikalar**
- `alerts`:
  - Asosiy maydonlar: dedup_key, device_id, type, severity (critical/high/medium/low/info), title, description, `root_cause`.
  - Holat va ish jarayoni: status (open/acknowledged/resolved), assigned_to, resolution_notes, occurrences, source.
  - Guruhlash va xabarlar: `parent_alert_id`, `notified_at`, `last_reminder_at`, `resolved_notified_at`.
  - Dedup qisman unique index orqali ishlaydi: `dedup_key WHERE status <> 'resolved'`.
- `alert_history`: ack, assign, note, resolve tarixi.
- `metrics`: TimescaleDB hypertable. 1 kunlik chunk, 7 kundan keyin siqiladi, 365 kun saqlanadi.
- `events`: syslog, trap, ichki hodisalar. Hypertable, 90 kun saqlanadi.

**Bildirishnoma va integratsiya**
- `notify_channels`: telegram | email | webhook. Konfiguratsiya AES-GCM bilan shifrlangan.
- `notify_rules`: daraja, qurilma turi, bino/qavat filtri, tiklanish xabari, eslatma, simulyatsiyani qo'shish.
- `notify_log`: yuborilgan xabarlar jurnali.
- `notify_settings`: `hold_sec`, flap sozlamalari va boshqalar.
- `integrations`: Zabbix URL va token (shifrlangan).
- `zabbix_hosts`: Zabbix hostlari va ularning qurilmalarga bog'lanishi.

**Tizim**
- `users`: role admin/operator/viewer, bcrypt hash, TOTP sir (shifrlangan), must_change_password.
- `audit_log`.
- `discovery_ranges`, `discovery_runs`.

---

## 6. Backend modullari (`backend/internal`)

| Paket | Vazifasi |
|---|---|
| `api` | HTTP router (chi). Middleware tartibi: auth → rate limit → CSRF → majburiy parol almashtirish → RBAC. Barcha handlerlar shu yerda |
| `auth` | Redis sessiyalari, bcrypt(12), parol siyosati, TOTP (RFC 6238) va replay himoyasi, rate limit |
| `secret` | AES-256-GCM shifrlash |
| `monitor` | Scheduler, worker pool, circuit breaker, ICMP (unprivileged), SNMP v2c/v3, TCP, SMTP/TLS, trap va syslog qabul qiluvchilar, discovery, **topologiya** (`topology.go`, `topology_infer.go`), **sabab aniqlash** (`rootcause.go`) |
| `alerts` | Dedup, auto-resolve, tarix, ota/bola alertlar |
| `notify` | Kanallar (Telegram, SMTP, Webhook HMAC), qoidalar, notifier sikli |
| `zabbix` | Read-only JSON-RPC klient va sinxronizator |
| `realtime` | Redis → WebSocket hub |
| `domain` | Enumlar, IP/CIDR/MAC validatsiyasi (SSRF himoyasi), sysDescr bo'yicha tasniflash |
| `snmpsim` | Faqat test uchun: SNMP agent simulyatori va zavod maketi (`factory_layout.go`, `factory_sim.go`) |
| `store` | pgx pool, migratsiyalar |

### 6.1. Monitoring tekshiruvlari va alert qoidalari

| Tekshiruv | Metrikalar | Alert (ochilish / yopilish chegarasi, daraja) |
|---|---|---|
| ICMP | rtt_ms, loss | `device_offline` (javob yo'q); `high_packet_loss` ≥50% / <10% (medium); `high_latency` >300 ms / <150 ms (low) |
| SNMP | sysName, sysDescr, uptime, ifTable, CPU/RAM (UCD-SNMP-MIB) | `high_cpu` >90% / <80% (high); `high_ram` >90% / <80% (high); `interface_down` |
| TCP | tcp_<port> (0/1) | port yopilganda |
| SMTP | banner, EHLO, STARTTLS, sertifikat qolgan kunlar | `smtp_failure_<port>` (high); `smtp_cert_<port>` <14 kun (medium) |
| SNMP Trap | linkUp/linkDown | port holati darhol yangilanadi |
| Syslog | events jadvaliga | — |
| Topologiya | — | `link_mismatch` (qo'lda kiritilgan ≠ topilgan), `link_moved` event |

Kamera uchun `camera_offline`, telefon uchun `phone_offline` alerti ochiladi.

### 6.2. Topologiyani avtomatik aniqlash (read-only SNMP)
- Switchlardan quyidagilar o'qiladi:
  - LLDP-MIB (qo'shni switchlar va AP);
  - Q-BRIDGE / BRIDGE FDB (MAC → port);
  - dot1dBasePortIfIndex;
  - ifName;
  - ARP (ipNetToMediaPhysAddress, IP ↔ MAC).
- Natijani sof funksiya `InferLinks` hisoblaydi:
  - Daraxt ildizi tur, kritiklik va bog'lanishlar soni bo'yicha tanlanadi.
  - Trunk portlar chiqarib tashlanadi.
  - FDB nomzodlari orasidan eng kam MAC ko'rinadigan port tanlanadi.
  - Ishonch darajasi: 1 MAC bo'lsa high, ≤4 bo'lsa medium, ko'proq bo'lsa low.
  - Natija teng bo'lib qolsa (ambiguous), ulanish yaratilmaydi va bu holat hisobga olinadi.
- Tekshiruv har 15 daqiqada ishlaydi; qo'lda ishga tushirish navbati `infra3d:topology:queue`.
- Ulanish halqasi (loop) bo'lsa rad etiladi.

### 6.3. Sabab aniqlash va korrelyatsiya
`RootCause` sababni quyidagi tartibda qidiradi:
1. **Eng yaqin offline yuqori qurilma.** Agar bor bo'lsa, alert uning bolasi bo'ladi (`parent_alert_id`).
2. **Port holati** (`ExplainPort`):
   - "port o'chirilgan (shutdown)";
   - "link yo'q" (kabel yoki PoE);
   - "port faol, qurilma javob bermayapti";
   - "port holati noma'lum".
3. Eski usul: network point ma'lumoti.

Qo'shimcha mexanizmlar:
- `adoptChildren`: switch o'chganda bog'liq alertlar uning alerti ostiga yig'iladi.
- `pollNow(ancestors)`: yuqoridagi qurilmalar darhol qayta tekshiriladi.
- `refreshPortCause`: port holati o'zgarganda sabab yangilanadi.

### 6.4. Bildirishnomalar (worker ichida)
- **Filtrlash:**
  - Kutish oynasi `hold_sec` (standart 60 s) qisqa uzilishlarni filtrlaydi.
  - Tez-tez o'chib-yonish (flap) bostiriladi.
  - Bola alertlar alohida yuborilmaydi; ota xabarda soni ko'rsatiladi.
- **Yuborish:**
  - Har bir kanal bo'yicha dedup.
  - 10 dan ortiq alert bo'lsa, bitta digest yuboriladi.
  - Tiklanish xabari va takroriy eslatmalar.
  - At-most-once belgilash.
- **Kanallar:** Telegram, e-mail (STARTTLS / TLS / none) va webhook (`X-Infra3d-Signature` HMAC). 3 marta qayta urinish; doimiy xatoda qayta urinilmaydi.
- **Xabar matni:** daraja, qurilma, joy (bino/qavat/zona), switch:port, sabab. Simulyatsiya bo'lsa `[SIMULYATSIYA]` belgisi qo'shiladi.
- **Sinov xabari** worker orqali yuboriladi (Redis `infra3d:notify:test`).

### 6.5. Zabbix integratsiyasi
- Zabbix ≥6.4 bilan Bearer token orqali, undan eskisi bilan `auth` maydoni orqali ulanadi.
- O'qiladigan ma'lumotlar: `host.get`, `item.get` (icmpping), `trigger.get`.
- Holatni baholash (`Evaluate`):
  - Qiymat 3 × delay dan (kamida 10 daqiqa) eski bo'lsa, holat `unknown`.
  - Priority ≥4 trigger bo'lsa, holat `degraded`.
- Hostlar qurilmalarga IP bo'yicha avtomatik bog'lanadi; import va qo'lda bog'lash ham bor.
- Trigger'lar alertga aylanadi va Zabbix'da yopilganda o'zi yopiladi.

---

## 7. REST API (asosiy endpointlar)

Barcha so'rovlar sessiya cookie'si bilan, o'zgartiruvchi so'rovlar `X-CSRF-Token` sarlavhasi bilan yuboriladi. Rollar: **viewer** (o'qish), **operator** (joylashuv, qurilma, alert ish jarayoni), **admin** (o'chirish, foydalanuvchilar, credential, integratsiya).

- **Auth:** `POST /api/auth/login | mfa | logout | password | mfa/setup | mfa/enable | mfa/disable`; `GET /api/auth/me`; `GET /api/ws` (WebSocket).
- **Umumiy:** `GET /api/meta | overview | analytics | system | health`.
- **Joy:**
  - `GET/POST/PUT/DELETE /api/buildings`, `POST /api/buildings/{id}/model` (GLB).
  - `GET /api/buildings/{id}/floors`, `POST/PUT/DELETE floors`.
  - `GET /api/floors/{id}/rooms | scene | shapes`; `PUT /api/floors/{id}/shapes`.
  - `POST /api/floors/{id}/plan`, `PUT plan-geometry`.
  - `GET /api/plans/{file}`; `POST/PUT/DELETE rooms`.
- **Qurilmalar:**
  - `GET/POST/PUT/DELETE /api/devices`.
  - `GET /api/devices/{id}/metrics | interfaces | events | path | ports`.
  - `PUT /api/devices/{id}/position | sector | uplink`; `DELETE uplink`.
  - `POST /api/devices/{id}/approve | reject`.
- **Topologiya:** `GET /api/topology`, `GET /api/links`, `POST /api/topology/discover`, `GET /api/topology/runs`.
- **Network point:** `GET/POST/PUT/DELETE /api/network-points`, `GET /api/network-points/summary`.
- **Alertlar:** `GET /api/alerts`, `GET /api/alerts/{id}/history`, `POST /api/alerts/{id}/ack | resolve | assign | note`; `GET /api/events`.
- **Hisobot:** `GET /api/reports/{kind}` (PDF / XLSX / CSV, CSV formula injection himoyasi bilan).
- **Discovery:** `GET/POST/DELETE /api/discovery/ranges`, `POST /api/discovery/ranges/{id}/run`, `GET /api/discovery/runs`.
- **Credential:** `GET/POST/DELETE /api/credentials`. Sir hech qachon qaytarilmaydi.
- **Bildirishnoma:** `/api/notify/channels` (CRUD + `/test`), `/api/notify/rules` (CRUD), `/api/notify/log`, `/api/notify/settings`.
- **Integratsiya:** `/api/integrations` (CRUD + `/test`, `/sync`, `/hosts`, `/hosts/{hostid}/import | link`).
- **Admin:** `/api/users` (CRUD, reset-password, reset-mfa), `/api/users/brief`, `/api/audit`.

**WebSocket eventlari:** `device_status`, `alert`, `port_status`.

---

## 8. Frontend sahifalari va imkoniyatlari

| Sahifa | Imkoniyatlar |
|---|---|
| Kirish | Login, MFA, birinchi kirishda parolni majburiy almashtirish |
| Umumiy ko'rinish | Jami, online, offline va noma'lum qurilmalar, ochiq alertlar, jonli ulanish indikatori |
| **3D bino** | Bino → qavat → zona; devorlar past kesimda (bitta merged mesh); qurilmalar tur bo'yicha InstancedMesh, rang holatga qarab; offline qurilmada qizil mayoq. Qatlamlar va boshqa vositalar ro'yxati jadval ostida |
| **2D reja** | Monitoring rejimi (qurilmani sudrab joylashtirish, kamerani sariq tutqich bilan burish) va **Reja muharriri** (asboblar ro'yxati jadval ostida) |
| Qurilmalar | Virtualizatsiya qilingan jadval; filtr, saralash va pagination serverda; qurilma qo'shish va tahrirlash formasi (holat manbasi native/zabbix/both) |
| Qurilma paneli | Tablar: **"Ulanish va joy"**, Metrikalar (grafiklar), Interfeyslar, Hodisalar |
| Network point'lar | Rozetka → patch panel → switch port, VLAN, dalilga asoslangan bandlik |
| Hodisalar | Ro'yxat, filtr (status, daraja, manba), ack, assign, note, resolve, tarix, sabab. Ota/bola guruhlash backend va bildirishnomada bor, lekin API (`parent_alert_id`) va UI'da hali ko'rsatilmaydi |
| Jonli monitoring | Real vaqt oqimi |
| Analitika | Mavjudlik (availability) va RTT vaqt grafiklari, manba filtri (real / simulyatsiya) |
| Tarmoq topologiyasi | Graf ko'rinishi (ECharts force). Qirralar hozircha faqat network point'lardan olinadi; avtomatik topilgan `links` bu sahifada ko'rsatilmaydi |
| Videokuzatuv / IP telefoniya / Serverlar / SMTP | Tur bo'yicha ro'yxat. Nima kuzatilmayotgani ochiq yozilgan (ONVIF, SIP, agent yo'q) |
| Hisobotlar | Qurilmalar ro'yxati va oxirgi 30 kun alertlari; PDF, Excel, CSV |
| Texnik xizmat | Engine ko'rsatkichlari (poll/s, navbat, yo'qotilgan), tizim resurslari |
| Boshqaruv | Foydalanuvchilar, credential profillar, discovery, **Topologiya (LLDP/MAC)**, **Bildirishnomalar** (kanal, qoida, jurnal, sozlama), **Integratsiyalar (Zabbix)**, audit |
| Sozlamalar | Parol, MFA, til (UZ/EN), mavzu (dark/light) |

**3D bino sahifasidagi qatlamlar va vositalar:**
- Kamera ko'rish sektorlari: bitta mesh, vertex rangi jonli holatga qarab o'zgaradi.
- Wi-Fi qamrov doiralari.
- Kabel ulanishlari (switch → qurilma).
- Belgi o'lchami sozlamasi. Qatlam tanlovi localStorage'da saqlanadi.
- Fon reja rasmi tekstura sifatida.
- Qidiruv (nom, IP, MAC) va qurilmaga "uchib borish", kerak bo'lsa boshqa qavatga o'tib.
- "Muammolar" paneli.
- "Bu nuqtani qaysi kameralar ko'radi?" so'rovi.
- Tanlangan qurilmaning ulanish yo'li yoritiladi.

**Reja muharriri asboblari:**
- Chiziladigan elementlar: devor, zona, ustun, uskuna, konveyer liniyasi, stellaj, eshik, yozuv.
- Fon rasmi (PNG/JPEG, 15 MB gacha), ikki nuqta bilan masshtabni kalibrlash.
- 0.5 m to'rga yopishish, Shift bilan to'g'ri burchak, Ctrl+Z bilan bekor qilish.
- Saqlashda bino tashqarisidagi elementlar rad etiladi.

**"Ulanish va joy" tabi:**
- **Fizik ulanish zanjiri**, masalan: kamera → SIM-ACC-34 Gi1/0/23 (up, 1G) → SIM-DIST-03 → SIM-CORE-01.
- Switch uchun **portlar paneli**: har bir port holati va unga ulangan qurilma.
- Uplinkni qo'lda tahrirlash.
- Kamera sektorini tahrirlash: yo'nalish, burchak, masofa, balandlik, qiyalik.

**3D unumdorlik yechimlari:**
- Har bir qurilma shakli uchun bitta InstancedMesh.
- `frameloop="demand"`: o'zgarish bo'lmasa GPU ishlamaydi.
- Faqat joriy qavat to'liq chiziladi.
- Jonli holat React render'siz yangilanadi (instance rangi to'g'ridan-to'g'ri o'zgaradi).
- Lazy-load qilingan sahifalar.
- GLB import uchun Draco o'chirilgan (offline talab).

---

## 9. Xavfsizlik (amalga oshirilgan)

**Transport va brauzer**
- TLS 1.2/1.3, HSTS, CSP, X-Frame-Options, nosniff.
- Sessiya cookie: HttpOnly + Secure + SameSite=Strict. MFA'dan keyin sessiya tokeni almashtiriladi.
- Har bir o'zgartiruvchi so'rovga CSRF token.

**Autentifikatsiya va huquqlar**
- bcrypt(12), parol siyosati, birinchi kirishda majburiy almashtirish.
- TOTP MFA, replay himoyasi bilan.
- Login, API va MFA uchun rate limit (Redis + Nginx). Login: 15 daqiqada IP boshiga 20 urinish.
- RBAC (3 rol) va audit log.

**Sirlar va ma'lumotlar**
- SNMP, MFA, Telegram, SMTP va Zabbix sirlari AES-256-GCM bilan shifrlangan. Ular API javobida va loglarda ko'rinmaydi (`Public()` maskalaydi).
- SSRF himoyasi: loopback, multicast va link-local manzillar bloklangan; discovery faqat RFC1918 diapazonida, /22 gacha.
- SQL so'rovlari parametrlangan; CSV formula injection himoyasi.

**Konteynerlar**
- Non-root, read-only FS, `cap_drop: ALL`, `no-new-privileges`.
- ICMP uchun NET_RAW o'rniga `ping_group_range` ishlatiladi.

**Boshqalar**
- Webhook xabarlari HMAC bilan imzolanadi.
- Qurilmalarga yozuvchi buyruq yuborilmaydi.

---

## 10. Sinov natijalari (o'lchangan)

Sinov muhiti: Windows + Docker Desktop (WSL2), 8 vCPU, 7.6 GB RAM, yonida yana ~30 ta boshqa konteyner ishlagan.

| Sinov | Natija |
|---|---|
| Backend unit + integratsiya, `go vet` | ✅ hammasi o'tdi |
| Frontend typecheck + build + vitest | ✅ 10/10 |
| API E2E (TLS, auth, CSRF, RBAC, MFA, CRUD, monitoring, alertlar, hisobotlar, discovery, syslog, audit, zavod funksiyalari) | ✅ 82/82 |
| UI E2E (Playwright: 17 sahifa JS xatosiz, 3D qatlamlar, 2D sektorlar, reja muharriri, port paneli, til, mavzu) | ✅ o'tdi |
| Go va npm (production) zaifliklari | ✅ 0 |
| Topologiya: 1485 qurilmali simulyatsiya | ✅ switch uplink 66/66, end-qurilma 1418/1418, noto'g'ri bog'lash 0, vaqt 0.6 s |
| Switch o'chishi | ✅ 23 bog'liq alert bitta ota alertga yig'ildi, sabab: "SIM-DIST-02, port Gi1/0/10: link yo'q" |
| Kamera sektorlari bino ichida | ✅ 1000/1000 |
| Yuklama: 3000 SNMP qurilma, polling 60 s | ✅ 46–55 poll/s, o'rtacha poll 40–70 ms, navbat to'lmadi, yo'qotish 0 |
| 500 parallel WebSocket mijoz | ✅ 500/500, 0 xato, 5 daqiqada 478 000 xabar |
| Hodisa → UI kechikishi | ✅ p50 39 ms, p95 106 ms, p99 144 ms |
| API 40 so'rov/s | ✅ 1094/1094, p95 78–148 ms |
| Resurs (3000 qurilma) | worker ~18% CPU / 53 MB, api ~45 MB, postgres ~196 MB, redis 12 MB |
| Resurs (1485 qurilmali zavod) | worker 28 MB, ~3% CPU |
| Ma'lumotlar bazasining o'sishi | ~1.6 MB/daqiqa (3000 qurilma, siqishdan oldin) |

**Zavod simulyatori** (`SIM_MODE=factory`):
- Bino: 240×120 m, 2 qavat, 21 zona, 327 reja elementi.
- 1485 qurilma: 1000 kamera, 242 kompyuter, 56 printer, 120 AP, 67 switch.
- Har bir qurilmaning o'z SNMP modeli bor: ifTable, FDB, LLDP.
- Tasodifiy nosozliklar: port uzilishi, qurilma osilishi, taxminan har 7 daqiqada access switch quvvatining uzilishi.

---

## 11. Hozir YO'Q yoki sinalmagan (ochiq cheklovlar)

**Real uskunada sinalmagan**
- Real switchlarda LLDP va FDB sinalmagan. Vendorlar orasidagi farqlar kodda hisobga olingan, lekin tekshirilmagan. CDP qo'llab-quvvatlanmaydi.
- Real Zabbix server va real Telegram API bilan sinalmagan; faqat protokolga mos fake serverlar bilan.

**Kameralar**
- ONVIF discovery, RTSP oqim mavjudligi, NVR yozuv holati, kamera tasvirining sifati (qorong'u, to'silgan, siljigan) tekshirilmaydi.
- Kamera sektori devorlar to'sishini hisobga olmaydi (oddiy 2D sektor).

**Endpointlar**
- Windows/Linux agenti yo'q: xizmatlar, disk, antivirus, foydalanuvchi ma'lumotlari yig'ilmaydi.
- SIP registratsiya adapteri yo'q.
- Printer holati (toner, qog'oz, xato) uchun Printer-MIB adapteri yo'q.
- Wi-Fi controller integratsiyasi yo'q (mijozlar soni, signal, kanal yuklamasi).
- PoE byudjeti va port bo'yicha PoE iste'moli kuzatilmaydi.
- UPS holati (UPS-MIB) uchun alohida adapter yo'q; hozir umumiy SNMP orqali.

**Integratsiyalar va identifikatsiya**
- Wazuh va Grafana adapterlari yo'q (faqat Zabbix).
- LDAP / Active Directory / SSO yo'q; foydalanuvchilar faqat lokal.

**Arxitektura va unumdorlik**
- Worker sharding (bir nechta worker orasida qurilmalarni bo'lish) yo'q.
- 3D'da LOD yo'q. FPS va draw call o'lchanmagan.
- 10 000 qurilma bilan yuklama testi, recovery testi va trivy image skaneri o'tkazilmagan.
- Offline o'rnatish paketi toza serverda tekshirilmagan.

**Operatsion imkoniyatlar**
- Analitikada umumiy mavjudlik grafigi bor, lekin qurilma, zona yoki tur bo'yicha SLA hisoboti va MTTR/MTBF analitikasi yo'q.
- Texnik xizmat oynalari (maintenance window, bu vaqtda alert bostiriladi), navbatchilik jadvali (on-call) va eskalatsiya zanjiri yo'q.
- Mobil ilova va mobilga moslashgan NOC ko'rinishi, katta ekran (video wall) rejimi yo'q.
- Inventar hayot sikli (kafolat, xarid sanasi, mas'ul) yo'q.
- Konfiguratsiya zaxirasi (switch config backup) yo'q.

---

## 12. Kod tuzilmasi

```
backend/
  cmd/infra3d/          main.go (api|worker|snmpsim|seed-sim), seed.go
  internal/             api, auth, alerts, config, domain, monitor, notify, realtime, secret, snmpsim, store, zabbix
  internal/store/migrations/  001_init.sql, 002_factory.sql
frontend/src/
  pages/        Overview, Building, FloorPlan, Devices, NetworkPoints, Alerts, Live, Analytics,
                Topology, Category (cctv/telephony/servers/smtp), Reports, Maintenance, Admin, AdminOps, Settings, Login
  scene/        BuildingScene.tsx, PlanEditor.tsx, Sidebar.tsx, geometry.ts (+test), selection.ts
  components/   Connectivity.tsx, DeviceDrawer.tsx, DeviceForm.tsx, DeviceTable.tsx, Chart.tsx, Layout.tsx, ui.tsx
e2e/            api-smoke.mjs, tests/ui.spec.mjs, load-measure.mjs
docs/           MASTER_PROMPT.md (texnik topshiriq), ARCHITECTURE.md, STATUS.md, specs/factory-twin.md
.claude/skills/ docker-only, phase-delivery, monitoring-adapter, digital-twin-3d, security-gate, load-test
```

---

## 13. Yangi imkoniyat promptlari bo'ysunishi SHART bo'lgan qat'iy cheklovlar

1. **Faqat Docker.** Host Windows bo'lib, unda faqat Docker Desktop va brauzer bor. `npm`, `node`, `go`, `python` va boshqalar hostda taqiqlangan. Har qanday build, test, lint, migratsiya va dependency faqat `docker compose ...` konteyneri ichida bajariladi.
2. **Faqat loyiha papkasi.** Bind mount'lar va vaqtinchalik fayllar (`.tmp/`) faqat loyiha papkasi ichida.
3. **Offline.** Yangi kutubxona yoki servis internetsiz ishlashi kerak (CDN yo'q, tashqi SaaS yo'q). Docker image'lar aniq versiya bilan ko'rsatiladi.
4. **Read-only.** Qurilmalarga yozuvchi buyruq yuborilmaydi. Boshqaruv amallari (masalan, port reset, PoE qayta yoqish) faqat alohida rol, ikki bosqichli tasdiq va audit bilan.
5. **Har bir metrika uchun `source` majburiy.** Simulyatsiya va noma'lum holat ochiq ko'rsatiladi, ma'lumot o'ylab topilmaydi.
6. **Credentiallar:** AES-GCM bilan shifrlanadi, API javobida va logda ko'rinmaydi.
7. **Tashqi so'rovlar faqat worker'dan.** API konteyneri tashqi tarmoqqa chiqmaydi.
8. **Yangi migratsiya** `003_*.sql` ko'rinishida bo'ladi. Mavjud migratsiyalar o'zgartirilmaydi.
9. **UI:** o'zbek (lotin) asosiy, ingliz ikkinchi; dark theme. Ishlamaydigan tugma va soxta grafik bo'lmaydi.
10. **Har bir faza tartibi:** spec (`docs/specs/*.md`) → kod → unit + E2E test → hujjat (`STATUS.md`, `README.md`) → security-gate tekshiruvi.
11. **Masshtab:** 3000+ qurilmada (maqsad 10 000) yengil ishlashi kerak. Unumdorlik bo'yicha da'vo o'lchov bilan tasdiqlanadi.
12. Git commit qilinmaydi: foydalanuvchi o'zi commit qiladi.

---

## 14. AI dan so'rov

Yuqoridagi ma'lumot asosida quyidagilarni tayyorlang.

**A. Tahlil**
- Qandolat zavodi (1000 kamera, ishlab chiqarish liniyalari, sovuq omborlar, smenali ish) uchun tizimdagi eng katta bo'shliqlar.
- Operatsion xavflar va xavfsizlik xavflari.
- Arxitektura bo'yicha masshtablash xavflari.

**B. Imkoniyatlar ro'yxati.** Muhimlik bo'yicha tartiblangan: P1 (zarur), P2 (foydali), P3 (kelajak). Har biri uchun:
- nima beradi (biznes foydasi);
- qaysi mavjud modulga tayanadi;
- murakkablik (S / M / L);
- xavf va bog'liqliklar.

**C. Har bir P1 va P2 imkoniyat uchun tayyor prompt.** Prompt Claude Code agentiga beriladi va quyidagilarni o'z ichiga oladi:
- maqsad va qabul mezonlari (o'lchanadigan);
- o'zgaradigan yoki qo'shiladigan fayllar va modullar (§6, §8, §12 asosida);
- DB o'zgarishi (yangi `003_*.sql`);
- API endpointlar va rollar;
- UI o'zgarishi (sahifa, komponent, matnlar o'zbekcha);
- testlar (Go unit, E2E smoke, Playwright) va simulyatorni kengaytirish (real uskunasiz sinash uchun);
- xavfsizlik talablari;
- §13 dagi cheklovlarga to'liq rioya.

**D. Bajarish tartibi** (yo'l xaritasi): qaysi imkoniyat qaysinisiga bog'liq va ularni qaysi ketma-ketlikda qilish kerak.
