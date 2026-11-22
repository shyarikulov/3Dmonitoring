# Holat va sinov natijalari

Sana: 2026-11-21 · Versiya: 1.0.0 · Muhit: Windows + Docker Desktop 29.9 (WSL2), 8 vCPU, 7.6 GB RAM — **boshqa ~30 ta konteyner bilan birga** ishlagan (natijalar shu sharoitda o‘lchangan).

## Sinovlar (hammasi Docker konteynerlarida)

| Sinov | Buyruq | Natija |
|---|---|---|
| Backend unit + integration (TOTP RFC 6238 vektori, AES-GCM, SSRF/CIDR validatsiya, circuit breaker, jitter, status mantiqi, poller ↔ SNMP simulyator UDP orqali) | `docker compose --profile tools run --rm go-dev go test ./...` | ✅ hammasi o‘tdi |
| `go vet` | `… go-dev go vet ./...` | ✅ toza |
| Frontend typecheck + unit + production build | `… web-dev npm run build && npm test` | ✅ 5/5, build OK |
| **API E2E** (TLS, sarlavhalar, auth, CSRF, majburiy parol almashtirish, RBAC, MFA/TOTP, CRUD, real ICMP/TCP monitoring, offline alert, metrikalar, alert workflow, network point, credential sirlari oqmasligi, PDF/XLSX/CSV, discovery + tasdiqlash, UDP syslog, audit) | `… run --rm smoke` ([e2e/api-smoke.mjs](../e2e/api-smoke.mjs)) | ✅ **69/69** |
| **UI E2E** (Playwright/Chromium: login, 17 ta sahifa JS xatosiz, jonli WebSocket, 3D sahna, 2D reja, qurilma paneli, til, mavzu) | `… run --rm e2e` ([e2e/tests/ui.spec.mjs](../e2e/tests/ui.spec.mjs)) | ✅ o‘tdi; skrinshotlar: `e2e/screens/` |
| Go dependency zaifliklari | `govulncheck ./...` | ✅ 0 |
| npm (production) zaifliklari | `npm audit --omit=dev` | ✅ 0 (react-router 7.18.6, echarts 6.1.0, drei 9.122.0 ga yangilandi) |

## ATS orqali qo'ng'iroq bilan ogohlantirish (2026-11-22): spec [specs/evolution/voice-calls.md](specs/evolution/voice-calls.md)

| Sinov | Natija |
|---|---|
| Go `sipcall` (simulyatsiya ATS'ga qarshi real UDP) va `notify` | ✅ |
| API smoke: kanal, sinov qo'ng'irog'i, WAV, eskalatsiya, telefon orqali tasdiqlash | ✅ **126 passed, 0 failed** |
| Real Grandstream UCM | ⏳ sinalmagan: foydalanuvchi ATS'ida "Sinov" tugmasi bilan tekshiriladi |

## Uptime Kuma, 3D eksport (PNG/PDF, to'liq ekran), yengillashtirish (2026-11-22): spec [specs/evolution/uptime-kuma.md](specs/evolution/uptime-kuma.md)

| Sinov | Natija |
|---|---|
| Go (yangi `kuma` paketi bilan) + Vitest 28/28 | ✅ |
| API smoke | ✅ **114 passed, 0 failed** |
| UI E2E | ✅ 4/4 |

## Professional 3D render va tashkilot logotipi (2026-11-22)

Speclar:
- [specs/evolution/factory-3d.md](specs/evolution/factory-3d.md) — 2-bosqich;
- [specs/evolution/branding.md](specs/evolution/branding.md).

| Sinov | Natija |
|---|---|
| Go (birinchi `api` unit testi bilan) + Vitest 26/26 | ✅ |
| API smoke | ✅ **103 passed, 0 failed** |
| UI E2E: `glass` (brending + mavzular), `quality` (yuqori grafika), `ui` (to'liq oqim) | ✅ 4/4 |
| Draw call, 1-qavat | Oddiy sifat 59, yuqori sifat 144. Yurish rejimida 42 va 129 |

## Real ko'rinishli 3D zavod va yurish rejimi (2026-11-22): spec [specs/evolution/factory-3d.md](specs/evolution/factory-3d.md)

| Sinov | Natija |
|---|---|
| Go (reja ochiqliklari, uskuna nomlari) + Vitest | ✅ Vitest 26/26 |
| API smoke | ✅ 95 passed, 0 failed |
| UI E2E (yurish rejimi bilan) | ✅ 2/2; skrinshotlar `e2e/screens/03c–03f` |
| Draw call, 1-qavat | 58 (yurishda 41); 329 ming uchburchak |

## Glassy dizayn tizimi (2026-11-22): spec [specs/evolution/glassy-ui.md](specs/evolution/glassy-ui.md)

| Sinov | Natija |
|---|---|
| Vitest + build | ✅ 16/16 |
| UI E2E + vizual test (`glass.spec`: qorong'i va yorug' mavzu, ixcham sidebar) | ✅ 2/2; skrinshotlar `e2e/screens/glass/` |

## Evolyutsiya P0-1…P0-3 (2026-11-22): spec [specs/evolution/P0-1-2-3.md](specs/evolution/P0-1-2-3.md)

| Sinov | Natija |
|---|---|
| Go unit (`go vet` toza) | ✅ 34 test funksiyasi (oldin 29), yangi paket `internal/health` |
| Vitest + build | ✅ 16/16 (oldin 10) |
| **API E2E** | ✅ **91/91** (oldin 82): heartbeat, guruh maydonlari, `?top=1`, `?parent`, topologiya `links` 1484 ta |
| **UI E2E** | ✅ o'tdi; topologiya 1484 ulanish bilan, skrinshot `e2e/screens/11b-topology-links.png` |
| Worker to'xtashi (`docker compose pause worker`) | ✅ `system_worker_down` **112 s** da ochildi, qayta ishga tushgach **21 s** da yopildi |

## Zavod raqamli egizagi (2026-11-22) — spec: [specs/factory-twin.md](specs/factory-twin.md)

Sinov muhiti: `SIM_MODE=factory` — "SIMULYATSIYA: qandolat zavodi" (240×120 m, 2 qavat, 21 zona, 327 reja elementi), **1485 qurilma**: 1000 IP kamera, 242 kompyuter, 56 printer, 120 Wi-Fi AP, 67 switch (core → 4 distribution → 62 access). Simulyator tasodifiy nosozliklar beradi: kabel/PoE uzilishi, qurilma osilib qolishi, access switch quvvati uzilishi.

| Tekshiruv | Natija |
|---|---|
| Topologiya aniqlash (LLDP + Q-BRIDGE FDB + ARP), UDP orqali simulyatorga qarshi integration test | ✅ switch uplink **66/66**, end-qurilma **1418/1418**, noto‘g‘ri bog‘lash **0**, trunk portga bog‘lash 0 |
| Stekda topologiya tekshiruvi | ✅ 67/67 switch, 186 LLDP + 1298 FDB ulanish, **0.6 s** |
| Sabab aniqlash (unit + jonli) | ✅ port down → “switch X port Y: link yo‘q”; port up → “qurilma javob bermayapti”; switch o‘chganda **23 ta bog‘liq alert bitta ota alertga** guruhlandi, sababi “SIM-DIST-02, port Gi1/0/10: link yo‘q” |
| Simulyatsiya alertlarida sabab mavjudligi (E2E) | ✅ 8/8 … 11/11 (zavod qurilmalari) |
| Bildirishnoma: e-mail (mailpit), avtomatik yuborish, matnda joy + switch:port + sabab | ✅ (E2E); Telegram va webhook (HMAC) — httptest unit testlar ✅; sir maydonlari API’da qaytmaydi ✅ |
| Notifier: dedup qoidalar bo‘yicha, digest (>10), flap filtrlash, guruhlangan bolalar yuborilmaydi | ✅ unit |
| Zabbix klienti: 7.0 (Bearer) va 6.0 (`auth` maydoni), host/item/trigger, eskirgan qiymat → `unknown`, trigger → alert | ✅ httptest unit |
| Reja muharriri API: saqlash/o‘qish, bino tashqarisidagi element rad etiladi | ✅ E2E |
| Uplink halqa (loop) rad etiladi | ✅ E2E |
| Kamera sektorlari bino ichida (layout testi, butun sektor) | ✅ 1000/1000 |
| 2D/3D geometriya (sektor, “nuqtani qaysi kamera ko‘radi”, snap) | ✅ vitest 5/5 |
| **API E2E** (eski 69 + zavod 13) | ✅ **82/82** |
| **UI E2E** (3D qatlamlar, 2D sektorlar, reja muharriri, ulanish zanjiri, switch port paneli, yangi Admin tablari) | ✅ o‘tdi; skrinshotlar `e2e/screens/03b, 04b, 04c, 05, 05b, 21–23` |
| Resurs (1485 nishon, SNMP) | worker 28 MB / ~3% CPU · 23 poll/s · o‘rtacha poll 71 ms · navbat 0 · yo‘qotilgan yozuv 0 |

Test jarayonida topilib tuzatilgan xatolar: sinov xabari API konteyneridan yuborilgani (API ataylab tashqi tarmoqqa chiqmaydi — endi worker yuboradi); xabar mavzusida takrorlangan `[SIMULYATSIYA]`; switch port panelida NULL `uplink` (500); topologiya tekshiruvi yangi credential’ni darhol ko‘rmasligi; simulyatsiyada burchak kameralari tashqariga qaragani.

**Ochiq / o‘lchanmagan:**
- **Real Zabbix server bilan sinalmagan** (faqat protokol-mos fake server). Ulashdan oldin “Sinov” tugmasi bilan tekshiring.
- **Telegram real API bilan sinalmagan** (internet talab qiladi; httptest bilan sinalgan).
- Haqiqiy switchlarda LLDP/FDB: vendorlarga xos farqlar (lldpLocPortNum ≠ ifIndex, VLAN bo‘yicha FDB) kod bilan qamrab olingan, lekin real uskunada sinalmagan.
- Kamera sektori devorlar to‘sishini hisobga olmaydi (2D sektor).
- 3D FPS / draw call o‘lchanmagan (UI test swiftshader’da ishlaydi); qurilmalar instanced, devorlar bitta merged mesh.
- ONVIF/RTSP (kamera oqimi), NVR yozuv holati — hali yo‘q; kameralar ICMP/SNMP yoki Zabbix bilan kuzatiladi.

## Yuklama testi — 3000 qurilma

Sharoit: 3000 virtual SNMPv2c switch (24 port, CPU/RAM, 1% javob bermaydi), polling 60 s, 600 network point. Skript: [e2e/load-measure.mjs](../e2e/load-measure.mjs).

| Ko‘rsatkich | Maqsad | O‘lchangan | |
|---|---|---|---|
| Monitoring qilinayotgan qurilmalar | 3000+ | 3001 | ✅ |
| Poll oqimi (tuzatishdan keyin) | bir tekis | 46–55 poll/s (≈3000/60 s) | ✅ |
| O‘rtacha poll (SNMP get + 6 ta ifTable walk) | — | 40–70 ms | ✅ |
| Navbat to‘lishi / o‘tkazilgan poll / yo‘qotilgan yozuv | 0 | 0 / 0 / 0 | ✅ |
| Javob bermaydigan qurilmalar tizimni sekinlashtirmasligi | — | 30 ta offline, circuit breaker; boshqalarga ta’sir yo‘q | ✅ |
| Bir vaqtda WebSocket mijozlar | 500 | 500/500 ulandi, 0 xato, 5 daqiqada 478 000 xabar | ✅ |
| Hodisa → UI kechikishi (worker→Redis→API→Nginx→mijoz) | 1–2 s | p50 39 ms · p95 106 ms · p99 144 ms · max 237 ms | ✅ |
| API @ 40 so‘rov/s (overview, devices, 600 qurilmali scene, alerts, network points) | — | 1094/1094 × 200; p50 9–41 ms, p95 78–148 ms | ✅ |
| Resurs (yuklama ostida) | minimal | worker ~18% CPU / 53 MB · api ~45 MB · postgres ~196 MB · redis 12 MB · nginx 52 MB | ✅ |
| DB o‘sishi | — | ~1.6 MB/daqiqa (3000 qurilma × ~8 metrika/daqiqa, siqishdan oldin) | ℹ️ |

**Topilgan va tuzatilgan muammo:** dastlab poll’lar to‘lqinsimon edi (30 s davomida ~100/s, keyin ~0) — birinchi poll faqat 30 s oynaga yoyilgan edi. Endi butun interval bo‘ylab tarqatiladi.

**O‘lchanmagan / cheklovlar (ochiq aytiladi):**
- 10 000 qurilma sinovi o‘tkazilmagan (arxitektura bunga tayyor, lekin o‘lchanmagan).
- 500 parallel foydalanuvchi faqat WebSocket bo‘yicha sinalgan; HTTP 40 so‘rov/s bitta foydalanuvchidan (per-user va per-IP rate limit bunga ataylab chek qo‘yadi). Ko‘p manbali HTTP yuklama uchun bir nechta load-generator kerak.
- Recovery (Postgres/Redis qayta ishga tushganda) avtomatik sinovi yozilmagan; kod qayta ulanadi (retry), lekin test bilan tasdiqlanmagan.
- Konteyner image skaneri (trivy) ishga tushirilmagan — disk joyi cheklangani sababli (trivy DB ~0.5 GB).

## Fazalar bo‘yicha holat

| Faza | Holat | Izoh |
|---|---|---|
| 1. Arxitektura va poydevor | ✅ | Docker Compose, migratsiyalar, auth, RBAC (viewer/operator/admin), MFA, audit, dizayn tizimi, uz/en, dark/light |
| 2. 3D Digital Twin | ✅ | Bino/qavat/zona CRUD, **reja muharriri** (devor, ustun, uskuna, liniya, stellaj, eshik, yozuv, fon rasmi + masshtab), instanced 3D, 2D reja, kamera sektorlari va Wi-Fi qamrovi, offline mayoqlari, “nuqtani qaysi kamera ko‘radi”, qidiruv + fly-to, GLB import. **Yo‘q:** devor okklyuziyasi, LOD |
| 3. Network management | ✅ | Network point, **fizik ulanishlarni avtomatik aniqlash (LLDP + BRIDGE/Q-BRIDGE + ARP)**, qo‘lda ulanish (ustun), mos kelmaslik alerti, port ko‘chishi hodisasi, ulanish zanjiri, switch port paneli. **Yo‘q:** CDP, real uskunada sinov |
| 4. Monitoring engine | ✅ | ICMP, SNMP v2c/v3, TCP, SNMP trap (linkUp/linkDown → port holati), syslog, discovery (ICMP+SNMP, ARP→MAC, dedup, tasdiqlash) |
| 5. Endpoint’lar | ⚠️ qisman | SMTP (banner/EHLO/STARTTLS/sertifikat muddati) ✅. **Yo‘q:** Windows/Linux agent, ONVIF/RTSP, SIP registration — tegishli sahifalarda ochiq yozilgan; qurilmalar ICMP/SNMP/TCP bilan kuzatiladi |
| 6. Analitika va hodisalar | ✅ | Dedup, auto-resolve, **zanjir bo‘yicha sabab aniqlash va ota/bola korrelyatsiya**, **bildirishnomalar** (Telegram, e-mail, webhook; qoidalar, kutish oynasi, digest, tiklanish, eslatma), ack/assign/resolve, analitika, PDF/Excel/CSV |
| 7. Xavfsizlik va optimallashtirish | ✅ asosiy | Yuqoridagi testlar; backup/restore skripti. **Yo‘q:** trivy, avtomatik recovery testi |
| 8. Yakuniy qabul | ⚠️ | 3000 qurilma ✅; 10 000 va offline bundle’ni toza mashinada tekshirish — qilinmagan |

## Xavfsizlik nazorati (amalga oshirilgan)

TLS (Nginx, TLS 1.2/1.3) · HSTS, CSP, X-Frame-Options, nosniff · HttpOnly+Secure+SameSite=Strict sessiya cookie, MFA’dan keyin token almashtiriladi · CSRF token (har bir o‘zgartiruvchi so‘rov) · bcrypt(12), parol siyosati, birinchi kirishda majburiy almashtirish · TOTP MFA + replay himoyasi · login/API/MFA rate limit (Redis + Nginx) · RBAC + audit log · SNMP credential va MFA sirlari AES-256-GCM, API/log’ga chiqmaydi · SSRF himoyasi (loopback/multicast/link-local bloklangan; discovery faqat xususiy /22 gacha) · parametrlangan SQL · CSV formula injection himoyasi · konteynerlar non-root, read-only FS, `cap_drop: ALL`, `no-new-privileges` · ICMP uchun NET_RAW o‘rniga `ping_group_range` · Postgres/Redis faqat internal tarmoqda · qurilmalarga yozuvchi buyruq yuborilmaydi (faqat read-only).

## Keyingi qadamlar (tavsiya etilgan tartibda)

1. Real uskunada (zavod switchlari, Zabbix serveri) sinov va sozlash; ONVIF (kamera oqimi/NVR yozuv holati).
2. Windows agent (TLS mTLS, minimal resurs) va Linux agent.
3. ONVIF discovery + RTSP mavjudligi; SIP registration adapteri.
4. Wazuh/Grafana read-only adapterlari (Zabbix — tayyor).
5. 10 000 qurilma yuklama testi, recovery testlari, trivy image skaneri, offline bundle’ni toza serverda tekshirish.
