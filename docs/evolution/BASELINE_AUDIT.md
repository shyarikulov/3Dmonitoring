# PHASE 0: Baseline audit

Sana: 2026-11-22 · Versiya: 1.0.0 · Audit davomida loyiha kodi o'zgartirilmadi.

## 0. Audit qanday o'tkazildi

- [SYSTEM_BRIEF_FOR_AI.md](../SYSTEM_BRIEF_FOR_AI.md) dagi har bir da'vo repository kodi bilan solishtirildi. Tekshirilganlar:
  - route'lar ([server.go](../../backend/internal/api/server.go));
  - migratsiyalar;
  - handler SQL so'rovlari;
  - monitoring engine;
  - frontend sahifalari va komponentlari;
  - `package.json`, `tailwind.config.js`, `index.css`;
  - `docker-compose.yml`.
- Testlar Docker ichida ishga tushirildi (§6).
- Ishlab turgan stekdagi bazaga faqat o'qish so'rovlari yuborildi (§5).
- Natijalar uch xil belgilanadi:
  - ✅ **tasdiqlandi:** kodda bor va ishlaydi;
  - ⚠️ **farq:** hujjat va kod mos emas;
  - ❌ **yo'q:** kodda topilmadi.

---

## 1. Ishlayotgan stek holati

| Servis | Holat | RAM / limit |
|---|---|---|
| postgres (timescaledb 2.17.2-pg16) | healthy | 453 MiB / 1 GiB |
| redis 7.4 | healthy | 4.5 MiB / 256 MiB |
| api | healthy | 17 MiB / 512 MiB |
| worker | healthy | 27 MiB / 768 MiB |
| web (nginx) | healthy | 20 MiB / 128 MiB |
| snmpsim (lab) | running | 70 MiB / 256 MiB |
| mailpit (lab) | healthy | 17 MiB / 128 MiB |

**Image hajmlari:** `infra3d/backend:1.0.0` 51 MB, `infra3d/web:1.0.0` 86 MB.

**Ma'lumotlar bazasi:**
- Hajmi 261 MB; `data/postgres` papkasi diskda 704 MB.
- 1485 qurilma (hammasi simulyatsiya).
- Alertlar: 39 open, 5 acknowledged, 516 resolved.
- audit_log: 380 yozuv; notify_log: 37 yozuv.

**Frontend bundle** (gzip): three 249 KB, echarts 219 KB, react 69 KB, app 47 KB, Building sahifasi 11 KB.

---

## 2. Mavjud va ishlayotgan funksiyalar (himoyalanadigan ro'yxat)

Bu ro'yxatdagi funksiyalarni qayta yozish yoki takrorlash taqiqlanadi. Ularni faqat kengaytirish mumkin.

### 2.1. Platforma va xavfsizlik
| Funksiya | Dalil |
|---|---|
| ✅ Login, MFA (TOTP + replay himoyasi), birinchi kirishda parolni majburiy almashtirish | `api/auth_handlers.go`, `auth/totp.go`, `auth/session.go` |
| ✅ Login cheklovi: IP boshiga 20, foydalanuvchi boshiga 8 urinish (15 daqiqa); MFA 5 urinish (5 daqiqa) | `auth_handlers.go:45,102` |
| ✅ Sessiya: Redis, TTL 8 soat (sliding), MFA'dan keyin token almashtiriladi | `auth/session.go:35,70`, `auth_handlers.go:120` |
| ✅ CSRF tekshiruvi (constant-time) | `server.go:196` |
| ✅ RBAC: viewer, operator, admin | `server.go:51–167` |
| ✅ Audit log | `audit_log`, `s.audit(...)` |
| ✅ AES-256-GCM: credential, MFA sirlari, kanal va integratsiya konfiguratsiyalari | `secret/`, `notify/channels.go` (`Public()`) |
| ✅ SSRF himoyasi, discovery faqat RFC1918 va /22 gacha | `domain/domain.go` (`MonitorableIP`, `ValidDiscoveryCIDR`) |
| ✅ WebSocket Origin tekshiruvi (Origin = Host) | `realtime/realtime.go:83` |
| ✅ Konteyner limitlari, healthcheck, ichki tarmoqlar | `docker-compose.yml` |

### 2.2. Monitoring
| Funksiya | Dalil |
|---|---|
| ✅ ICMP, SNMP v2c/v3, TCP, SMTP (banner, EHLO, STARTTLS, sertifikat) | `monitor/checks.go`, `monitor/snmp.go` |
| ✅ Metrikalar: `up, rtt_ms, packet_loss, cpu, mem, if_errors_total, tcp_<p>, smtp_response_ms_<p>, smtp_cert_days_<p>` | `monitor/engine.go:268–316` |
| ✅ Alert chegaralari: high_cpu, high_ram, high_packet_loss, high_latency, smtp_failure, smtp_cert | `engine.go:349–361` |
| ✅ Offline alertlari tur bo'yicha: device_offline, camera_offline, nvr_failure, phone_offline | `engine.go:401–405` |
| ✅ SNMP Trap (linkUp/linkDown → `interface_down`), Syslog → `events` | `monitor/receivers.go` |
| ✅ Scheduler, navbat 4096, 128 worker, circuit breaker, jitter, batch COPY | `engine.go`, `breaker.go` |
| ✅ Discovery (ICMP + SNMP, ARP → MAC, tasdiqlash) | `monitor/discovery.go` |
| ✅ Topologiya: LLDP + FDB + ARP, `InferLinks`, har 15 daqiqada, `link_moved` event, `link_mismatch` alert | `monitor/topology*.go` |
| ✅ Sabab aniqlash: yuqoridagi offline qurilma → port holati → network point; `adoptChildren`, `pollNow`, `refreshPortCause` | `monitor/rootcause.go` |
| ✅ Bildirishnoma: Telegram, SMTP, webhook (HMAC); hold, flap, digest, tiklanish, eslatma | `notify/` |
| ✅ Zabbix read-only (host, item, trigger; eskirgan qiymat `unknown`) | `zabbix/` |
| ✅ Worker o'z ko'rsatkichlarini Redis'ga yozadi (`infra3d:worker:stats`, TTL 30 s) | `engine.go:26,669` |

### 2.3. Raqamli egizak (frontend)
| Funksiya | Dalil |
|---|---|
| ✅ 3D bino: InstancedMesh, merged devorlar, offline mayoqlar, fon reja teksturasi | `scene/BuildingScene.tsx` |
| ✅ Qatlamlar: kamera sektorlari, Wi-Fi doiralari, kabellar, belgi o'lchami | `Building.tsx`, `BuildingScene.tsx` |
| ✅ Qidiruv va "uchib borish", muammolar paneli, "bu nuqtani qaysi kameralar ko'radi" | `pages/Building.tsx` |
| ✅ 2D reja: sudrash, kamera yo'nalishi tutqichi; Reja muharriri (asboblar, fon rasmi, masshtab, undo) | `pages/FloorPlan.tsx`, `scene/PlanEditor.tsx` |
| ✅ Ulanish zanjiri, switch port paneli, uplink va sektor muharriri | `components/Connectivity.tsx` |
| ✅ GLB import | `POST /api/buildings/{id}/model` |

### 2.4. Sahifalar (17 ta route, `App.tsx`)
Quyidagi sahifalar ishlaydi:
- Overview, Building, FloorPlan, Topology, NetworkPoints, Devices, Live;
- Category sahifalari: cctv, telephony, servers, smtp;
- Alerts, Analytics (1 soat … 365 kun oralig'i, real/simulyatsiya filtri), Reports (devices, alerts; PDF, XLSX, CSV);
- Maintenance (servislar, engine, saqlash siyosati, backup, lab), Admin + AdminOps, Settings, Login.

Barcha 17 ta route UI E2E testida xatosiz ochiladi.

---

## 3. Hujjat va kod o'rtasidagi farqlar

| # | Hujjatdagi da'vo | Haqiqiy holat (dalil) | Ta'siri |
|---|---|---|---|
| F1 | "Tarmoq topologiyasi: graf ko'rinishi" (barcha ulanishlar nazarda tutilgan) | `GET /api/topology` qirralarni **faqat `network_points_v` dan** oladi (`stats_handlers.go:183–205`). Avtomatik topilgan `links` / `effective_links` ishlatilmaydi. Stekda: network_points 305 ta, effective_links **1484** ta | **Nuqson.** Topologiya sahifasi switch→switch va LLDP/FDB ulanishlarini ko'rsatmaydi, foydalanuvchi to'liq bo'lmagan graf ko'radi |
| F2 | "Hodisalar: … ota/bola guruhlar" | `parent_alert_id` bazada bor va bildirishnomada ishlatiladi. Lekin `alertSelect` (`ops_handlers.go`) uni qaytarmaydi, `Alerts.tsx` va `types.ts` da `parent` maydoni yo'q | **Nuqson.** Switch o'chganda 23 ta bola alert ro'yxatda alohida-alohida ko'rinadi. Guruh faqat `root_cause` matnidan bilinadi |
| F3 | "shadcn/ui" | `package.json` da shadcn/Radix yo'q. Komponentlar o'zimizniki: `components/ui.tsx` (285 qator) | Faqat hujjat xatosi. Dizayn tizimi `ui.tsx` + CSS o'zgaruvchilari asosida kengaytiriladi |
| F4 | "UZ/EN localization" | `i18n.ts` da ~163 kalit bor: navigatsiya, statuslar, umumiy tugmalar. Sahifa matnlarining ko'pi o'zbekcha **qattiq yozilgan** (masalan `Overview.tsx`: "Jami qurilma", "Ochiq hodisalar"). Backend matnlari (alert sarlavhasi, sabab) faqat o'zbekcha | EN rejimi qisman. Inglizcha foydalanuvchi aralash interfeys ko'radi |
| F5 | Shrift: Inter | `tailwind.config.js` da `Inter` ko'rsatilgan, lekin `@font-face` yoki shrift fayli yo'q, ya'ni tizimga o'rnatilgan shriftga tushadi | Offline muhitda tipografiya mashinaga qarab farq qiladi |
| F6 | Worker healthcheck | `pgrep -f 'infra3d worker'`: faqat jarayon tirikligini tekshiradi. Engine sikli osilib qolsa ham konteyner "healthy" ko'rinadi | Ishonchlilik (P0-1 ga qarang) |
| F7 | "Hodisalar: filtr" | Filtrlar faqat `status`, `severity`, `source`. Matn qidiruvi, tur, bino/qavat filtri yo'q | Takomillashtirish (P1) |
| F8 | Unit testlar "hammasi o'tdi" | Bu to'g'ri, lekin `api`, `alerts`, `realtime`, `store` paketlarida **birorta ham unit test yo'q**. RBAC va CSRF faqat E2E smoke bilan himoyalangan | Regressiya xavfi (P0-4) |

F1–F4 bo'yicha `SYSTEM_BRIEF_FOR_AI.md` haqiqiy holatga moslab to'g'rilandi (faqat hujjat). F1, F2 va F6 kodda tuzatilishi kerak. Ular ROADMAP'da P0 sifatida berilgan; kod hali o'zgartirilmagan.

---

## 4. Tasdiqlangan bo'shliqlar (kodda yo'q)

Har bir band repository bo'yicha qidiruv bilan tekshirildi.

| Bo'shliq | Qidiruv dalili |
|---|---|
| Interfeys trafigi va utilizatsiya (ifHCIn/OutOctets), discards | `ifHC*Octets`, `ifInDiscards` topilmadi. `interfaces` jadvalida faqat errors bor |
| Port holati tarixi | `saveIfaces` faqat joriy holatni upsert qiladi va WS'ga yuboradi. Poll orqali aniqlangan o'zgarish `events` ga yozilmaydi; yozuv faqat trap kelganda bo'ladi |
| PoE (POWER-ETHERNET-MIB) | `pethPse`, `1.3.6.1.2.1.105` topilmadi |
| Printer-MIB (toner, qog'oz) | `1.3.6.1.2.1.43` topilmadi |
| UPS-MIB | `1.3.6.1.2.1.33` topilmadi |
| Disk (HOST-RESOURCES hrStorage) | topilmadi |
| VLAN monitoringi | `vlan` faqat network_point maydoni sifatida bor, SNMP orqali o'qilmaydi |
| ONVIF, RTSP, NVR yozuv holati | yo'q (Category sahifasida ochiq yozilgan) |
| Inventarni ommaviy import qilish (CSV/XLSX) va ommaviy tahrir | handler yo'q (faqat Zabbix host importi bor), UI'da ommaviy tanlash yo'q |
| Texnik xizmat oynasi va alertni vaqtincha o'chirish (silence, snooze) | `maintenance`, `silence`, `snooze`, `mute` topilmadi |
| Eskalatsiya va navbatchilik (on-call) | yo'q (faqat bitta kanalga takroriy eslatma bor) |
| SLA hisoboti, MTTR/MTBF | yo'q (Analytics'da umumiy availability grafigi bor) |
| Avtomatik rejalashtirilgan backup | `backup` servisi faqat qo'lda ishga tushiriladi (`profiles: tools`) |
| audit_log, notify_log, alerts, topology_runs uchun saqlash muddati | `DELETE` yoki retention siyosati yo'q (metrics 365 kun, events 90 kun bor) |
| Monitoringning o'zi to'xtaganda xabar berish | worker → stats TTL 30 s; to'xtasa Overview'da faqat matnli ogohlantirish chiqadi. Notifier ham worker ichida ishlaydi, ya'ni xabar yuboradigan hech kim qolmaydi |
| 3D: switch o'chganda bog'liq qurilmalarni ajratib ko'rsatish | Building/BuildingScene'da `downstream` yoki `children` mantig'i yo'q (faqat bitta qurilmaning yo'li yoritiladi) |
| Kamera ko'rinishini devor to'sishi | yo'q (hujjatda ham ochiq yozilgan) |
| Zona bo'yicha kamera qamrovi foizi | yo'q |
| Application shell: yig'iladigan sidebar, global qidiruv, bildirishnomalar markazi, breadcrumb, mobil layout | `Layout.tsx`: sidebar qat'iy `w-56`, faqat alert soni badge'i bor |
| Overview: so'nggi hodisalar, eng muammoli qurilmalar | `Overview.tsx` da yo'q (ular faqat Live sahifasida) |
| LDAP/AD/SSO, Wazuh, Grafana, Wi-Fi controller, SIP, Windows/Linux agent | yo'q |
| SECRET_KEY rotatsiyasi | yo'q |
| Recovery testi, trivy image skaneri, 10 000 qurilma yuklama testi, 3D FPS o'lchovi | o'tkazilmagan |

---

## 5. Ma'lumotlar bazasi sxemasi (tasdiqlangan)

**`001_init.sql`:**
- jadvallar: users, audit_log, buildings, floors, rooms, credential_profiles, devices, interfaces, network_points, alerts, alert_history, discovery_ranges, discovery_runs;
- `network_points_v` view;
- hypertable'lar: `metrics` (siqish 7 kun, retention 365 kun) va `events` (retention 90 kun).

**`002_factory.sql`:**
- jadvallar: floor_shapes, links, topology_runs, notify_channels, notify_rules, notify_log, notify_settings, integrations, zabbix_hosts;
- `effective_links` view;
- devices, alerts va floors jadvallariga yangi ustunlar.

Brief'dagi §5 kod bilan mos keladi.

## 6. Testlarning bazaviy natijalari (2026-11-22, Docker ichida)

| Sinov | Natija |
|---|---|
| `go vet ./...` | ✅ toza |
| `go test -count=1 ./...` | ✅ 7 paket, 29 test funksiyasi, hammasi o'tdi (auth, domain, monitor, notify, secret, snmpsim, zabbix). Testsiz paketlar: api, alerts, realtime, store, config, cmd |
| Vitest | ✅ 2 fayl, 10/10 |
| `tsc --noEmit` + `vite build` | ✅ (build 1 daqiqa 18 soniya) |
| API E2E smoke (vaqtinchalik `e2e_admin` foydalanuvchi bilan; test tugagach o'chirildi) | ✅ **82 passed, 0 failed** |
| UI E2E (Playwright) | ✅ 1/1 (56.6 s): 17 sahifa, 3D va 2D, reja muharriri, port paneli, Admin tablari |

Test tugagach bazada faqat `admin` foydalanuvchisi qoldi. Uning paroliga tegilmadi.

Keyingi fazalarda bu raqamlar regressiya uchun boshlang'ich chiziq bo'ladi. Testlar soni kamaymasligi kerak.
