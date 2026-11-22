# PHASE 1: Takomillashtirish yo'l xaritasi

Asos: [BASELINE_AUDIT.md](BASELINE_AUDIT.md) (2026-11-22). Bu yerdagi har bir band audit §3 (farqlar) yoki §4 (tasdiqlangan bo'shliqlar) dan olingan. Har bir band uchun "Takrorlanmaslik" qatorida qidiruv dalili berilgan.

Quyidagilar ro'yxatga **kiritilmadi**, chunki kodda allaqachon mavjud: qidiruv va fly-to, muammolar paneli, sabab aniqlash, topologiyani aniqlash, kamera sektorlari, Wi-Fi qamrovi, ulanish zanjiri, incident guruhlash (backend), alert ish jarayoni (ack, assign, note, resolve), takroriy eslatma, flap filtri, analitika vaqt oralig'i, Zabbix. Bularni faqat kengaytirish mumkin.

**Belgilar:**
- Murakkablik: S ≤ 2 kun, M ≤ 1 hafta, L > 1 hafta.
- Xavf: Past / O'rta / Yuqori.
- "Real uskuna" ustuni: simulyatorda sinash mumkinmi va real uskunada alohida tasdiqlash kerakmi.

## Umumiy jadval

> ✅ = bajarildi (2026-11-22). Tafsilot va sinov natijalari: [specs/evolution/P0-1-2-3.md](../specs/evolution/P0-1-2-3.md).

| ID | Imkoniyat | Ustuvorlik | Murakkablik | Xavf | Real uskuna |
|---|---|---|---|---|---|
| P0-1 ✅ | Monitoringning o'zini kuzatish (watchdog, dead-man) | P0 | M | O'rta | kerak emas |
| P0-2 ✅ | Topologiya sahifasi avtomatik topilgan ulanishlarni ko'rsatishi | P0 | S | Past | kerak emas |
| P0-3 ✅ | Hodisalar sahifasida ota/bola guruhlash | P0 | S | Past | kerak emas |
| P0-4 | API, RBAC va alerts uchun regressiya testlari | P0 | M | Past | kerak emas |
| P0-5 | Avtomatik backup va tiklash sinovi | P0 | S | O'rta | kerak emas |
| P0-6 | Recovery testi va image skaneri | P0 | S | Past | kerak emas |
| P1-1 | Inventarni ommaviy import va tahrirlash | P1 | M | O'rta | kerak emas |
| P1-2 | Port holati tarixi | P1 | S | Past | kerak emas |
| P1-3 | Interfeys trafigi, utilizatsiya, discards | P1 | M | O'rta | **kerak** |
| P1-4 | PoE monitoringi (port va budget) | P1 | M | O'rta | **kerak** |
| P1-5 | Kamera: RTSP va ONVIF mavjudligi | P1 | M | O'rta | **kerak** |
| P1-6 | Texnik xizmat oynasi va alertni vaqtincha o'chirish | P1 | M | O'rta | kerak emas |
| P1-7 | 3D: ta'sir doirasini ko'rsatish | P1 | S | Past | kerak emas |
| P1-8 | UPS va printer holati (standart MIB'lar) | P1 | M | O'rta | **kerak** |
| P1-9 | Hodisalar filtrlarini kengaytirish | P1 | S | Past | kerak emas |
| P1-10 | 3D unumdorligini o'lchash va 10 000 qurilma testi | P1 | M | Past | kerak emas |
| P2-1 | Eskalatsiya va navbatchilik | P2 | M | O'rta | kerak emas |
| P2-2 | SLA, MTTR va MTBF hisobotlari | P2 | M | Past | kerak emas |
| P2-3 | Kamera qamrovi: devor to'sishi va zona bo'yicha foiz | P2 | M | O'rta | kerak emas |
| P2-4 | Application shell va Overview'ni kengaytirish (Glassy Design System bilan) | P2 | M | O'rta | kerak emas |
| P2-5 | To'liq EN lokalizatsiya va lokal shrift | P2 | M | Past | kerak emas |
| P2-6 | LDAP / Active Directory | P2 | M | Yuqori | **kerak** |
| P2-7 | NVR yozuv holati (vendor adapterlari) | P2 | L | Yuqori | **kerak** |
| P2-8 | IP/MAC o'zgarishlari va takroriy uzilishlar tahlili | P2 | M | Past | kerak emas |
| P2-9 | Log va jurnallarni saqlash muddati | P2 | S | Past | kerak emas |
| P2-10 | Inventar hayot sikli (kafolat, xarid, almashtirish tarixi) | P2 | S | Past | kerak emas |
| P2-11 | Windows/Linux agent | P2 | L | Yuqori | **kerak** |
| P3-1 | Wi-Fi controller integratsiyasi | P3 | L | O'rta | **kerak** |
| P3-2 | SIP registratsiyasi | P3 | M | O'rta | **kerak** |
| P3-3 | Wazuh / Grafana (read-only) | P3 | M | O'rta | **kerak** |
| P3-4 | Switch konfiguratsiyasi zaxirasi | P3 | L | Yuqori | **kerak** |
| P3-5 | Worker sharding va HA | P3 | L | Yuqori | kerak emas |
| P3-6 | Kamera tasviri tahlili (qorong'u, to'silgan, siljigan) | P3 | L | Yuqori | **kerak** |
| P3-7 | Ruxsatlarni bino yoki qurilma turi bo'yicha cheklash | P3 | M | Yuqori | kerak emas |
| P3-8 | SECRET_KEY rotatsiyasi | P3 | S | O'rta | kerak emas |

---

## P0: xavfsizlik va ishonchlilik

### P0-1. Monitoringning o'zini kuzatish

- **Biznes foydasi.** Hozir worker to'xtasa yoki osilib qolsa, zavoddagi 1000 kamera haqida hech qanday xabar bormaydi, chunki xabarni ham worker yuboradi. Bu tizimdagi eng xavfli yolg'iz nuqta (single point of failure).
- **Takrorlanmaslik.** Hozir faqat ikkita mexanizm bor:
  - Healthcheck `pgrep` bilan ishlaydi (F6): engine sikli osilsa ham konteyner "healthy" ko'rinadi.
  - `infra3d:worker:stats` TTL 30 s: Overview'da faqat matn chiqadi.
  - Avtomatik xabar yo'q.
- **Texnik tavsif:**
  1. `infra3d healthcheck worker` rejimi: stats kalitining yoshi 30 s dan oshsa yoki dispatcher heartbeat to'xtasa, `unhealthy` qaytaradi. Shunda Docker `restart` ishlaydi.
  2. Notifier o'zi ham heartbeat yozadi. API `/api/system` javobiga `worker_age_sec` va `notifier_age_sec` maydonlari qo'shiladi (eski maydonlar saqlanadi). UI ogohlantirish matnini shu qiymat bilan to'ldiradi.
  3. **Dead-man kanali.** Ixtiyoriy tashqi heartbeat: worker har N daqiqada sozlangan webhook yoki Zabbix trapper'ga "tirikman" signalini yuboradi. Signal kelmay qolsa, tashqi tizim alert beradi. Signal faqat worker'dan chiqadi (§13.7).
  4. Navbat to'lib, poll'lar o'tkazib yuborilsa, yoki topologiya tekshiruvi ketma-ket muvaffaqiyatsiz bo'lsa, tizim haqida `system_*` turidagi alert ochiladi.
- **Bog'liqlik:** `monitor/engine.go` (stats), `cmd/infra3d/main.go` (healthcheck), `notify/notifier.go`, `api/stats_handlers.go`, `Maintenance.tsx`, `Overview.tsx`.
- **DB:** kerak emas (Redis kalitlari yetadi). Dead-man sozlamasi uchun `notify_settings` ga maydon qo'shiladi (`003_*.sql`).
- **Xavf.** Healthcheck noto'g'ri sozlansa, konteyner qayta-qayta restart bo'lishi mumkin. Buning oldi `start_period` va chegara qiymatlari bilan olinadi.
- **Testlash:**
  - Go unit: heartbeat yoshini hisoblash.
  - E2E: `docker compose pause worker` → 60 s ichida `/api/system` stale holatni ko'rsatadi; mailpit'ga dead-man xabari keladi (sinov webhook'i orqali).
- **Kutiladigan natija.** Worker to'xtaganini 60 s ichida operator ko'radi va tashqi tizim xabar oladi.

### P0-2. Topologiya sahifasi avtomatik topilgan ulanishlarni ko'rsatishi
- **Biznes foydasi.** Hozir sahifa 1484 ta ulanishdan faqat 305 tasini (network point'lar) ko'rsatadi (F1). Operator noto'g'ri, to'liq bo'lmagan tarmoq rasmini ko'radi.
- **Takrorlanmaslik.** `GET /api/topology` faqat `network_points_v` ni o'qiydi, `effective_links` ishlatilmaydi (`stats_handlers.go:183–205`).
- **Texnik tavsif:**
  - Javobga **qo'shimcha** `links[]` maydoni qo'shiladi: `effective_links` dan source, target, port, `source_kind` (manual/lldp/fdb), confidence. Eski `edges[]` o'zgarmaydi, API kontrakti buzilmaydi.
  - `Topology.tsx`:
    - Ulanishlar ustma-ust qo'shiladi; chiziq rangi va turi manbaga qarab farqlanadi.
    - 1500+ tugun bo'lganda switch ierarxiyasi bo'yicha tree layout yoki "faqat switchlar" filtri ishlaydi (force layout katta grafda sekin).
    - Tugun bosilganda mavjud `DeviceDrawer` ochiladi.
- **Bog'liqlik:** `api/stats_handlers.go`, `pages/Topology.tsx`, `effective_links` view.
- **DB:** kerak emas.
- **Xavf:** past (qo'shimcha maydon).
- **Testlash:**
  - Smoke: `/api/topology?simulated=yes` → `links.length == effective_links` soni.
  - Playwright: graf chiziladi, JS xatosiz.
- **Kutiladigan natija:** switch→switch va switch→qurilma ulanishlarining hammasi ko'rinadi.

### P0-3. Hodisalar sahifasida ota/bola guruhlash
- **Biznes foydasi.** Switch o'chganda ro'yxatda 1 ta guruh ko'rinadi, 23 ta alohida qator emas. Operator asl sababni darhol ko'radi.
- **Takrorlanmaslik.** Backend guruhlaydi (`adoptChildren`, `parent_alert_id`), lekin `alertSelect` bu maydonni qaytarmaydi va UI uni ko'rsatmaydi (F2).
- **Texnik tavsif:**
  - `alertSelect` ga `a.parent_alert_id` va bolalar soni (`child_count`, subquery) qo'shiladi.
  - Yangi ixtiyoriy filtr `?top=1`: faqat ota yoki mustaqil alertlar. Standart xatti-harakat o'zgarmaydi.
  - `Alerts.tsx`: ota qatorida "N ta bog'liq" belgisi, ochilganda bolalar ro'yxati.
  - Ommaviy amal: ota alert tasdiqlanganda (ack) bolalarni ham tasdiqlash ixtiyoriy bo'ladi. Har bir bola uchun `alert_history` ga yozuv tushadi.
- **Bog'liqlik:** `api/ops_handlers.go`, `lib/types.ts`, `pages/Alerts.tsx`.
- **DB:** kerak emas (ustun bor). `parent_alert_id` uchun indeks kerak bo'lishi mumkin; avval `EXPLAIN` bilan tekshiriladi.
- **Xavf:** past.
- **Testlash:**
  - Smoke: simulyatorda switch o'chishini kutish → `child_count > 0`.
  - Playwright: guruh ochiladi.
  - Regressiya: eski filtrlar oldingi natijani beradi.
- **Kutiladigan natija:** shovqin kamayadi, guruh UI'da ko'rinadi.

### P0-4. API, RBAC va alerts uchun regressiya testlari

- **Biznes foydasi.** Keyingi UI va funksional o'zgarishlar ruxsatlarni sezdirmasdan buzib qo'ymasligi kerak.
- **Takrorlanmaslik.** `api`, `alerts` va `realtime` paketlarida unit test yo'q (F8). RBAC faqat smoke ichida qisman tekshiriladi.
- **Texnik tavsif.**
  - `api` uchun jadvalga asoslangan RBAC testi: har bir route × har bir rol → kutilgan 200, 401 yoki 403. Route ro'yxati `server.go` dan avtomatik olinadi (chi `Walk`). Shunda yangi route test qilinmay qolib ketmaydi.
  - CSRF: CSRF token'siz POST so'rovi 403 qaytaradi.
  - `alerts`: dedup, auto-resolve va `adoptChildren` integratsiya testi. Test Docker ichidagi vaqtinchalik Postgres sxemasida ishlaydi.
  - `realtime`: Origin tekshiruvi va sekin mijozni uzish.
- **Bog'liqlik:** `api/server.go`, `alerts/`, `realtime/`, `go-dev` servisi.
- **DB:** test uchun alohida sxema yoki baza. Prod ma'lumotiga tegilmaydi.
- **Xavf:** past.
- **Testlash:** testlarning o'zi; `go test ./...` hisobidagi test soni ortadi.
- **Kutiladigan natija:** har bir route uchun ruxsat matritsasi test bilan qamrab olinadi.

### P0-5. Avtomatik backup va tiklash sinovi
- **Biznes foydasi.** Inventar, joylashuv va reja chizmalari qo'lda kiritilgan, qimmat ma'lumot. Hozir backup faqat qo'lda olinadi.
- **Takrorlanmaslik.** `backup` servisi `profiles: tools` da va faqat qo'lda ishga tushiriladi. Jadval yo'q.
- **Texnik tavsif.**
  - Mavjud `scripts/backup.sh` qayta ishlatiladi (yangi skript yozilmaydi).
  - Uni jadval bo'yicha ishga tushiradigan servis qo'shiladi: kuniga 1 marta, oxirgi N ta nusxa `./backups` da saqlanadi.
  - Har bir backup'dan keyin `pg_restore --list` bilan butunlik tekshiriladi.
  - Natija Redis'ga yoziladi; Maintenance sahifasi oxirgi muvaffaqiyatli backup vaqtini ko'rsatadi. Backup 26 soatdan eski bo'lsa, `system_backup_stale` alerti ochiladi.
- **Bog'liqlik:** `docker-compose.yml`, `scripts/backup.sh`, `Maintenance.tsx`, P0-1 (system alertlar).
- **DB:** kerak emas.
- **Xavf:** o'rta.
  - Disk to'lishi mumkin. Retention va disk bo'sh joyi tekshiriladi.
  - Backup ichida shifrlangan sirlar bor. `SECRET_KEY` alohida saqlanishi kerakligi hujjatlashtiriladi.
- **Testlash:**
  - E2E: backup → bo'sh bazaga restore → qurilmalar soni mos keladi.
  - Avtomatik restore sinovi ham shu yerda.
- **Kutiladigan natija:** kunlik backup va tasdiqlangan tiklash jarayoni.

### P0-6. Recovery testi va image skaneri

- **Biznes foydasi.** Hujjatdagi "ma'lumot yo'qolmaydi" degan da'volarni o'lchov bilan isbotlash.
- **Takrorlanmaslik.** STATUS.md da "o'tkazilmagan" deb yozilgan.
- **Texnik tavsif:**
  - `e2e/recovery.mjs` skripti:
    - Postgres va Redis'ni restart qiladi;
    - worker va api o'zi qayta ulanishini tekshiradi;
    - yo'qolgan metrikalar sonini va WebSocket qayta ulanish vaqtini o'lchaydi.
  - Trivy uchun `tools` profilida aniq versiyali image ishlatiladi. Zaifliklar bazasi `./.cache/trivy` da saqlanadi va offline rejimda qayta ishlatiladi.
- **Bog'liqlik:** `docker-compose.yml`, `e2e/`.
- **DB:** kerak emas.
- **Xavf:** past. Trivy zaifliklar bazasi taxminan 0.5 GB disk egallaydi.
- **Testlash:** testlarning o'zi. Natijalar STATUS.md ga yoziladi.
- **Kutiladigan natija:** o'lchangan recovery vaqti va image'lardagi zaifliklar ro'yxati.

---

## P1: asosiy funksional rivojlantirish

### P1-1. Inventarni ommaviy import va tahrirlash

- **Biznes foydasi:** 1000 kamera, 250 kompyuter va 60 printerni bittalab kiritib bo'lmaydi. Zavodda real foydalanishni boshlash uchun bu birinchi to'siq.
- **Takrorlanmaslik:** ommaviy import handleri yo'q. Faqat Zabbix host importi bor (`integration_handlers.go:250`). UI'da ommaviy tanlash ham yo'q.
- **Texnik tavsif:**
  - `POST /api/devices/import?dry_run=1` endpointi, CSV va XLSX qabul qiladi. Ustunlar: name, type, ip, mac, vendor, model, serial, bino/qavat/xona nomi, criticality, credential profil nomi.
  - Avval tekshiruv natijasi qaytadi: har bir qator bo'yicha xato va dublikatlar (IP yoki MAC bo'yicha). Keyin tasdiqlab import qilinadi.
  - Ommaviy tahrir: `POST /api/devices/bulk`, belgilangan maydonlar uchun (credential, poll interval, criticality, monitor_source, xona).
  - Koordinatasi berilmagan qurilmalar 3D'ga joylashtirilmaydi; ular "joylashtirilmagan" holatida qoladi (tamoyil 2).
  - Barcha amallar audit jurnaliga yoziladi.
- **Bog'liqlik:** `api/device_handlers.go`, `domain` validatsiyasi, `Devices.tsx`, `DeviceTable.tsx`.
- **DB:** kerak emas.
- **Xavf:** o'rta.
  - Katta fayl: 5000 qator va 5 MB chegara qo'yiladi.
  - CSV injection: eksportdagi himoya qayta ishlatiladi.
- **Testlash:**
  - Go unit: parser va validatsiya.
  - Smoke: 1000 qatorni dry-run → import → soni mos keladi; dublikat rad etiladi.
  - Playwright: import oqimi.
- **Kutiladigan natija:** 1000 qurilma bir daqiqa ichida tekshiruv bilan import qilinadi.

### P1-2. Port holati tarixi
- **Biznes foydasi.** "Kamera kecha soat 14:20 da nega uzildi?" degan savolga javob berish. Takroriy kabel muammolarini ko'rish.
- **Takrorlanmaslik.** `saveIfaces` port holatini faqat upsert qiladi va WebSocket'ga yuboradi. Poll orqali aniqlangan o'zgarish `events` ga yozilmaydi.
- **Texnik tavsif:**
  - `saveIfaces` da `changedPorts` uchun `events` ga `kind='port_change'` yozuvi qo'shiladi. Mavjud `e.emit(e.eventCh, …)` mexanizmi ishlatiladi; `source` maydoni qo'yiladi.
  - Yangi `GET /api/devices/{id}/ports/{if}/history` endpointi.
  - `SwitchPorts` paneliga port bo'yicha timeline qo'shiladi.
- **Bog'liqlik:** `monitor/engine.go`, `events` hypertable (90 kun), `components/Connectivity.tsx`.
- **DB:** kerak emas. Kerak bo'lsa `events (device_id, kind, time)` indeksi qo'shiladi.
- **Xavf.** Past. Port tez-tez o'chib-yonsa (flapping) events jadvali o'sishi mumkin, shuning uchun port boshiga cheklov qo'yiladi.
- **Testlash:**
  - Go unit: o'zgarish aniqlanadi.
  - Simulyatorda port uzilganda tarixda yozuv paydo bo'ladi.
- **Kutiladigan natija:** har bir port uchun 90 kunlik holat tarixi.

### P1-3. Interfeys trafigi, utilizatsiya va discards
- **Biznes foydasi.** Uplink to'lib qolishi ("bottleneck") va CRC xatolari tufayli kameralar tasviri uzilishini aniqlash.
- **Takrorlanmaslik.** `ifHC*Octets` va `ifInDiscards` kodda yo'q. Hozir faqat `if_errors_total` yig'iladi.
- **Texnik tavsif:**
  - IF-MIB ifXTable o'qiladi: ifHCInOctets, ifHCOutOctets va ifHighSpeed; discards va errors ham shu yerdan. Avval faqat **uplink va trunk portlar** kuzatiladi (yuklama nazorati uchun); qolganlari sozlama bilan yoqiladi.
  - Ketma-ket ikki o'lchov farqidan bps va utilizatsiya foizi hisoblanadi. Counter qayta boshlansa (wrap yoki reboot), o'sha nuqta tashlab yuboriladi.
  - Metrikalar `metrics` ga yoziladi (`if_in_bps:<idx>` va hokazo). Alertlar: utilizatsiya >80% (15 daqiqa davomida) va xatolar o'sish sur'ati.
  - SwitchPorts panelida va Analytics'da ko'rsatiladi. Mavjud grafik komponentlari ishlatiladi.
- **Bog'liqlik:** `monitor/snmp.go`, `engine.go`, `snmpsim` (yangi counterlar), `Connectivity.tsx`.
- **DB:** kerak emas, mavjud `metrics` yetadi. Hajmni o'lchash kerak: 67 switch × ~8 uplink ≈ 500 seriya.
- **Xavf.** O'rta:
  - SNMP yuklamasi ortadi;
  - vendorlarda HC counter qo'llab-quvvatlanishi har xil.
- **Testlash:**
  - Go unit: delta va wrap holati.
  - Simulyatorda counter o'sishi tekshiriladi.
  - Yuklama testi: poll/s va navbat Baseline bilan solishtiriladi.
- **Kutiladigan natija:** uplink yuklamasi va xatolari grafikda ko'rinadi.
- **Real uskuna:** real uskunada sinalmaguncha "ishlab chiqarishga tayyor" deb e'lon qilinmaydi.

### P1-4. PoE monitoringi
- **Biznes foydasi.** Kameralarning ko'pi PoE orqali quvvat oladi. "Link yo'q" holatining sababi kabel uzilishimi yoki PoE budget tugaganimi, shuni ajratish kerak. Bu mavjud sabab aniqlashni kuchaytiradi.
- **Takrorlanmaslik.** `pethPse` kodda yo'q.
- **Texnik tavsif:**
  - POWER-ETHERNET-MIB o'qiladi:
    - port uchun `pethPsePortDetectionStatus`;
    - budget uchun `pethMainPsePower` va `pethMainPseConsumptionPower`.
  - Vendor kengaytmalari (port bo'yicha vatt) ixtiyoriy.
  - `ExplainPort` ga yangi sabablar qo'shiladi:
    - "PoE berilmayapti (fault / budget tugagan)";
    - "PoE budget 90% dan oshgan".
  - Mavjud sabab tartibi saqlanadi, yangi sabab qo'shimcha sifatida qo'shiladi.
  - SwitchPorts paneliga PoE ustuni qo'shiladi.
- **Bog'liqlik:** `monitor/rootcause.go`, `snmp.go`, `interfaces` jadvali, `snmpsim`.
- **DB:** `003_*.sql` da `interfaces` jadvaliga `poe_status`, `poe_mw` ustunlari qo'shiladi (nullable).
- **Xavf:** o'rta, vendorlar orasida farq katta.
- **Testlash:**
  - Simulyatorga PoE fault va budget tugashi ssenariylari qo'shiladi.
  - Sabab aniqlash testlari kengaytiriladi; eski testlar o'zgarishsiz o'tishi shart.
- **Kutiladigan natija:** xabarda "PoE fault" va "kabel uzilgan" alohida ko'rsatiladi.

### P1-5. Kamera: RTSP va ONVIF mavjudligi
- **Biznes foydasi.** Kamera ping'ga javob berishi mumkin, lekin video oqimi o'lgan bo'lishi mumkin. Xavfsizlik bo'limi uchun asosiy ko'rsatkich: tasvir haqiqatan bormi.
- **Takrorlanmaslik.** ONVIF va RTSP kodda yo'q. Category sahifasida bu ochiq yozilgan.
- **Texnik tavsif:**
  - **RTSP:** `OPTIONS` va `DESCRIBE` so'rovlari yuboriladi (video yuklab olinmaydi). Javob kodi va SDP'da video trek borligi tekshiriladi.
  - **ONVIF:** quyidagi read-only so'rovlar ishlatiladi:
    - `GetDeviceInformation` (model, firmware);
    - `GetSystemDateAndTime` (soat siljishi);
    - `GetProfiles`.
  - Autentifikatsiya: WS-Security UsernameToken. Credential yangi `onvif` turidagi profil sifatida AES-GCM bilan shifrlanib saqlanadi.
  - **ONVIF discovery:** WS-Discovery multicast. Docker tarmog'ida multicast cheklangan, shuning uchun alohida tahlil kerak. Muqobil yo'l: ma'lum IP ro'yxatini unicast bilan tekshirish.
  - Yangi holat va alert: `camera_stream_down`. Bunda port "up", ping bor, lekin RTSP oqimi yo'q. Mavjud `camera_offline` alerti o'zgarmaydi.
  - **Xavfsizlik.** Video oqimi backend orqali uzatilmaydi va saqlanmaydi. Kamera paroli UI'ga yuborilmaydi va logga yozilmaydi.
- **Bog'liqlik:** `monitor` (yangi adapter, `monitoring-adapter` skill bo'yicha), `credential_profiles`, Category (cctv) sahifasi, DeviceDrawer.
- **DB:** `003_*.sql`:
  - `credential_profiles.kind` CHECK cheklovi kengaytiriladi;
  - `devices` jadvaliga `monitor_rtsp` va `rtsp_path` ustunlari qo'shiladi.
- **Xavf:** o'rta.
  - Kamera vendorlari ONVIF'ni har xil darajada qo'llaydi.
  - 1000 kameraga RTSP so'rovlari yuklama beradi. Interval 5 daqiqadan kam bo'lmasligi va jitter bilan ishlashi kerak.
- **Testlash:**
  - Go unit: RTSP javobini parse qilish.
  - Simulyatorga oddiy RTSP/ONVIF stub qo'shiladi.
  - Smoke testida oqim o'chirilganda `camera_stream_down` alerti ochiladi.
- **Kutiladigan natija:** "ping bor, oqim yo'q" holati alohida ko'rinadi.

### P1-6. Texnik xizmat oynasi va alertni vaqtincha o'chirish
- **Biznes foydasi.** Switch yoki liniya rejali ta'mirlanganda yuzlab soxta alert va xabar chiqmasligi kerak. Bu operatorlarning tizimga ishonchini saqlaydi.
- **Takrorlanmaslik.** `maintenance`, `silence` va `snooze` kodda topilmadi. Flap filtri boshqa narsa: u qisqa uzilishlarni filtrlaydi, rejali ishni emas.
- **Texnik tavsif:**
  - `maintenance_windows` jadvali:
    - nishon: qurilma, qurilmalar ro'yxati, bino/qavat/zona yoki bog'liq bolalari bilan birga switch;
    - boshlanish va tugash vaqti, takrorlanish, sabab, muallif.
  - Oyna davomida:
    - alert ochiladi, lekin `suppressed` belgisi bilan;
    - xabar yuborilmaydi;
    - UI'da "texnik xizmatda" belgisi chiqadi.
  - Oyna tugaganda muammo saqlanib qolsa, xabar yuboriladi.
  - Ma'lumot yashirilmaydi: holat haqiqiy holicha ko'rsatiladi, faqat xabar yuborish to'xtatiladi.
  - Ruxsatlar: operator yaratadi; admin istalgan oynani bekor qiladi. Har bir amal audit jurnaliga yoziladi.
- **Bog'liqlik:** `alerts`, `notify/notifier.go` (`plan` bosqichi), DeviceDrawer, Alerts, Building (belgi).
- **DB:** `003_*.sql`: `maintenance_windows` jadvali; `alerts` ga `suppressed_by` ustuni.
- **Xavf:** o'rta. Oyna noto'g'ri qo'yilsa, haqiqiy muammo xabarsiz qolishi mumkin. Shuning uchun maksimal davomiylik va yaqinlashayotgan tugash haqida ogohlantirish qo'yiladi.
- **Testlash:**
  - Go unit: vaqt oralig'i va takrorlanish.
  - Smoke: oyna ichida xabar yo'q, oynadan keyin xabar bor (mailpit bilan).
- **Kutiladigan natija:** rejali ishda xabar bormaydi, ish tugagach muammo qolgan bo'lsa xabar keladi.

### P1-7. 3D: ta'sir doirasini ko'rsatish
- **Biznes foydasi.** Switch o'chganda 3D'da unga bog'liq barcha kameralar va kompyuterlar bir rangda ajralib ko'rinadi. Shunda zavodning qaysi qismi ko'r qolgani darhol tushuniladi.
- **Takrorlanmaslik.** Hozir faqat **bitta** qurilmaning yuqoriga ketgan yo'li yoritiladi. Pastga qarab bog'liq qurilmalarni ko'rsatish yo'q.
- **Texnik tavsif:**
  - `GET /api/devices/{id}/downstream`: `effective_links` bo'yicha rekursiv so'rov, mavjud `devicePath` ning teskari yo'nalishi.
  - BuildingScene'da mavjud InstancedMesh ranglari orqali "ta'sir" rejimi qo'shiladi; yangi mesh qo'shilmaydi.
  - Muammolar panelida ota alert bosilganda shu rejim yoqiladi.
  - Kamera sektorlari ham qizilga o'tadi (mavjud mantiq).
- **Bog'liqlik:** `api/link_handlers.go`, `BuildingScene.tsx`, `Building.tsx`, P0-3.
- **DB:** kerak emas.
- **Xavf:** past.
- **Testlash:**
  - Smoke: downstream soni kutilgan qiymatga teng.
  - Playwright: rejim yoqiladi, JS xatosi yo'q.
- **Kutiladigan natija:** bitta bosish bilan ta'sir doirasi ko'rinadi.

### P1-8. UPS va printer holati
- **Biznes foydasi:**
  - Quvvat uzilganda UPS batareyasi qancha vaqtga yetishini bilish kerak.
  - Printer to'xtab qolishining sababi (toner, qog'oz) oldindan ma'lum bo'ladi.
- **Takrorlanmaslik:** UPS-MIB (`1.3.6.1.2.1.33`) va Printer-MIB (`1.3.6.1.2.1.43`) kodda yo'q.
- **Texnik tavsif:**
  - UPS-MIB orqali o'qiladi:
    - upsBatteryStatus;
    - upsEstimatedMinutesRemaining;
    - upsEstimatedChargeRemaining;
    - upsOutputSource (bypass yoki batareya);
    - upsAlarmsPresent.
  - Printer-MIB orqali o'qiladi:
    - prtMarkerSuppliesLevel/MaxCapacity (toner %);
    - prtInputStatus (qog'oz);
    - hrPrinterDetectedErrorState.
  - Qurilma turiga qarab mavjud SNMP poll'ga qo'shimcha so'rov qo'shiladi.
  - Metrikalar `metrics` jadvaliga `source` bilan yoziladi. Chegaralar mavjud `threshold` mexanizmi orqali ishlaydi.
  - Vendor qiymati noma'lum bo'lsa (-2, -3), "noma'lum" deb ko'rsatiladi; taxminiy qiymat chiqarilmaydi.
- **Bog'liqlik:** `monitor/engine.go`, `snmp.go`, Category (servers) sahifasi, DeviceDrawer, `snmpsim`.
- **DB:** kerak emas.
- **Xavf:** o'rta. Real printerlarda Printer-MIB to'liq qo'llab-quvvatlanmasligi mumkin.
- **Testlash:**
  - Go unit: MIB qiymatlarini talqin qilish.
  - Simulyatorga UPS "batareyada" holati va printerda toner 5% ssenariysi qo'shiladi.
  - Smoke: tegishli alertlar ochiladi.
- **Kutiladigan natija:** UPS batareyasining qolgan vaqti va printer toner darajasi ko'rinadi, ular bo'yicha alertlar ochiladi.

### P1-9. Hodisalar filtrlarini kengaytirish
- **Biznes foydasi.** 1500 qurilmali zavodda "2-qavat qadoqlash sexidagi kamera alertlari" kabi ro'yxatni tez topish.
- **Takrorlanmaslik.** Hozir faqat `status`, `severity` va `source` filtrlari bor (F7).
- **Texnik tavsif:**
  - `listAlerts` ga ixtiyoriy parametrlar qo'shiladi: `q` (qurilma nomi yoki IP), `type`, `device_type`, `building_id`, `floor_id`, `room_id`, `from`, `to`.
  - So'rov parametrlangan bo'ladi.
  - `alertSelect` da kerakli JOIN'lar allaqachon bor.
  - Alerts sahifasida filtr paneli. Tanlangan filtrlar URL query'da saqlanadi, mavjud `?severity=` bilan bir xil uslubda.
- **Bog'liqlik:** `api/ops_handlers.go`, `Alerts.tsx`.
- **DB:** kerak emas.
- **Xavf:** past.
- **Testlash:**
  - Smoke: har bir filtr kutilgan natijani beradi.
  - Regressiya: parametrsiz so'rov oldingi natijani beradi.
- **Kutiladigan natija:** istalgan kesim bo'yicha alertlar tez topiladi.

### P1-10. 3D unumdorligini o'lchash va 10 000 qurilma testi
- **Biznes foydasi.** "Yengil ishlaydi" degan da'voni isbotlash va P2-4 dizayn effektlari 3D'ni sekinlashtirmasligini nazorat qilish.
- **Takrorlanmaslik.** FPS va draw call o'lchanmagan; 10 000 qurilma testi o'tkazilmagan (STATUS.md).
- **Texnik tavsif:**
  - BuildingScene'da dev rejimida `gl.info.render` (calls, triangles) va kadr vaqtini ko'rsatish.
  - Playwright skripti 1485 qurilmali sahnada FPS, draw call va kadr vaqtini yozib boradi.
  - `SIM_COUNT=10000` bilan yuklama testi. Mavjud `load-measure.mjs` ishlatiladi.
- **Bog'liqlik:** `BuildingScene.tsx`, `e2e/`, `load-test` skill.
- **DB:** kerak emas.
- **Xavf:** past.
- **Testlash:** o'lchovning o'zi.
- **Kutiladigan natija:** STATUS.md'da raqamlar bo'ladi; ular keyingi UI o'zgarishlari uchun boshlang'ich chiziq hisoblanadi.

---

## P2: professional va operatsion imkoniyatlar

| ID | Biznes foydasi | Texnik tavsif (asosiy) | Bog'liqlik | Takrorlanmaslik dalili | Testlash | Kutiladigan natija |
|---|---|---|---|---|---|---|
| P2-1 Eskalatsiya va navbatchilik | Tasdiqlanmagan kritik alert keyingi mas'ulga o'tadi | `notify_rules` ga eskalatsiya bosqichlari: N daqiqadan keyin boshqa kanal yoki foydalanuvchi. `oncall_schedules` jadvali (smena va hafta kuni). Mavjud reminder mexanizmi kengaytiriladi | `notify/notifier.go`, P1-6 | Hozir faqat o'sha kanalga eslatma yuboriladi | Unit (vaqt simulyatsiyasi), smoke + mailpit | Smenali zavodda xabar doim navbatchi xodimga boradi |
| P2-2 SLA, MTTR, MTBF | Rahbariyat uchun xizmat sifati raqamlari | `alerts` (first_at, resolved_at) va `up` metrikasidan qurilma, tur, zona va bino bo'yicha hisob-kitob. Reports sahifasiga yangi `kind` (mavjud PDF/XLSX/CSV mexanizmi). Simulyatsiya alohida hisoblanadi | `report_handlers.go`, `Analytics.tsx` | Report turlari hozir faqat devices va alerts | Unit (ma'lum ma'lumotda hisob), smoke | Oylik SLA hisoboti |
| P2-3 Kamera qamrovi tahlili | Ko'r zonalarni aniq ko'rsatish | `geometry.ts` da sektorni `floor_shapes` devorlari bilan kesish (2D ray-cast, polygon clipping). Zona bo'yicha qamrov foizi (grid sampling), faqat online kameralar hisobga olinadi. Mavjud sektor mesh'i yangilanadi, yangi engine yaratilmaydi | `geometry.ts`, `BuildingScene.tsx`, `FloorPlan.tsx` | Devor to'sishi va qamrov foizi yo'q | Vitest (geometriya keyslari), Playwright | Zonalar "qamrov %" bilan ko'rsatiladi |
| P2-4 Shell va Overview kengaytmasi | Professional NOC ko'rinishi | PHASE 2–3 doirasida bajariladi: yig'iladigan sidebar, global qidiruv (mavjud `/api/devices?q=`), bildirishnomalar markazi (mavjud `alert` WebSocket eventi), breadcrumb, mobil layout. Overview'ga so'nggi hodisalar (`/api/events`) va eng muammoli qurilmalar qo'shiladi (yangi agregat so'rov). Glassy tokenlar mavjud CSS o'zgaruvchilari va `.glass` klassi ustiga quriladi | `Layout.tsx`, `Overview.tsx`, `ui.tsx`, `index.css`, `tailwind.config.js` | Layout'da bu elementlar yo'q (audit §4) | Playwright (mavjud UI test kengaytiriladi), P1-10 FPS solishtiruvi | Yagona premium shell, funksiyalar yo'qolmaydi |
| P2-5 To'liq EN va lokal shrift | Ingliz tilidagi foydalanuvchi va audit uchun | Sahifa matnlari `i18n.ts` kalitlariga ko'chiriladi. Backend alert matnlari uchun `title_key` + parametrlar (eski `title` saqlanadi). Inter shrifti `public/` ga woff2 sifatida qo'shiladi (offline) | `lib/i18n.ts`, barcha sahifalar | F4, F5 | `i18n.test.ts` da kalitlar to'liqligi tekshiriladi, Playwright EN rejimida | EN rejimida aralash matn qolmaydi |
| P2-6 LDAP / AD | Korporativ foydalanuvchilar, lokal parol kerak emas | Faqat LDAPS. Bind faqat o'qish uchun mo'ljallangan service account bilan. Guruh → rol xaritasi. Lokal admin zaxira sifatida saqlanadi. MFA saqlanadi. So'rov worker emas, API orqali ichki AD'ga ketadi, shuning uchun §13.7 qoidasiga alohida istisno kerak va u hujjatlashtiriladi | `auth/`, `api/auth_handlers.go` | Yo'q | Unit (test LDAP konteyneri: `osixia/openldap`, aniq versiya), smoke | AD foydalanuvchisi o'z guruhiga mos rol bilan kiradi |
| P2-7 NVR yozuv holati | "Kamera ishlayapti, lekin yozilmayapti" holatini aniqlash | Vendor adapterlari (masalan Hikvision ISAPI, Dahua, Milestone), read-only: disk holati, kanal bo'yicha yozuv. Vendor ro'yxati foydalanuvchidan aniqlanadi | `monitor`, `integrations`, P1-5 | Yo'q | Har bir vendor uchun httptest fake, keyin real NVR | Kanal bo'yicha yozuv holati ko'rinadi |
| P2-8 IP/MAC va takroriy uzilish tahlili | Qurilma almashtirilganini yoki noqonuniy ulanishni bilish; doim uziladigan portni topish | Topologiya ishida IP↔MAC farqi `events` ga yoziladi (`ip_changed`, `mac_changed`); `link_moved` saqlanadi. P1-2 tarixidan "N kunda K marta uzilgan" reytingi chiqariladi | `monitor/topology.go`, P1-2, Analytics | Hozir faqat `link_moved` bor | Unit, simulyatorda MAC almashtirish | "Eng beqaror portlar" ro'yxati |
| P2-9 Jurnallar retention | Disk cheksiz o'smasligi | Resolved alertlar, audit_log, notify_log va topology_runs uchun sozlanadigan muddat va kunlik tozalash (worker). Audit uchun standart muddat kamida 1 yil | worker, `notify_settings` yoki yangi sozlama | Audit §4 | Unit, smoke | Bazaning o'sishi nazoratda |
| P2-10 Inventar hayot sikli | Kafolat tugashi va almashtirish rejasi | `devices` ga purchase_date, warranty_until, owner, asset_tag ustunlari (nullable). `device_history` jadvali (serial yoki MAC almashtirish, ta'mir). Kafolat tugashiga 30 kun qolganda info alert | `device_handlers.go`, DeviceForm, Reports | Yo'q | Smoke, Playwright | Kafolat hisoboti |
| P2-11 Windows/Linux agent | CPU, RAM, disk, xizmatlar va antivirus holati | Alohida Go agent, mTLS bilan, faqat outbound (agent → worker). Minimal ma'lumot: foydalanuvchi fayllari va brauzer tarixi yig'ilmaydi. Imzolangan binary va offline o'rnatish paketi. Boshlashdan oldin alohida xavfsizlik tahlili (`security-gate`) qilinadi | yangi servis, `monitor` | Yo'q | Agent unit, Docker ichida Linux agent, Windows real mashinada | Endpoint qamrovi % |

---

## P3: kelajakdagi rivojlanish

| ID | Nima uchun keyinga qoldirildi | Shart |
|---|---|---|
| P3-1 Wi-Fi controller (mijozlar, signal, kanal) | Vendorga bog'liq API: Cisco, Aruba, UniFi, Ruckus | Zavoddagi controller vendori va API versiyasi ma'lum bo'lishi kerak |
| P3-2 SIP registratsiyasi | Zavodda IP telefonlar soni va PBX turi noma'lum | PBX (Asterisk/FreePBX/Cisco) read-only API yoki AMI |
| P3-3 Wazuh / Grafana | Monitoring uchun shart emas; xavfsizlik hodisalarini bog'lash uchun | Real ehtiyoj tasdiqlansa. Zabbix uslubidagi read-only adapter |
| P3-4 Switch config backup | Config'ni o'qish uchun kuchli credential kerak. Bu read-only tamoyilga yaqin turadi va jiddiy xavfsizlik tahlilini talab qiladi | Alohida rol, ikki bosqichli tasdiq, shifrlangan saqlash; faqat SNMP yoki SSH "show" buyruqlari |
| P3-5 Worker sharding va HA | 3000 qurilmada worker 18% CPU ishlatadi; 10 000 o'lchanmaguncha zarurati isbotlanmagan | P1-10 natijasi |
| P3-6 Kamera tasviri tahlili | Kadrni olish va qayta ishlash kerak. Bu CPU va GPU yuklamasi, maxfiylik va video saqlash siyosati masalalarini keltirib chiqaradi | P1-5 va P2-7 tayyor bo'lishi, alohida maxfiylik siyosati |
| P3-7 Ruxsatlarni bino yoki qurilma turi bo'yicha cheklash (CCTV operatori, rahbariyat) | Hozirgi 3 rolga yangi rol qo'shish RBAC'ni murakkablashtiradi. Ehtiyoj aniqlanmagan | Haqiqiy foydalanuvchilar bilan ehtiyojni aniqlash, P0-4 RBAC testlari tayyor bo'lishi |
| P3-8 SECRET_KEY rotatsiyasi | Hozir bitta kalit ishlatiladi. Rotatsiya uchun qayta shifrlash migratsiyasi kerak | Backup (P0-5) tayyor bo'lishi |

---

## Bajarish tartibi (bog'liqliklar)

```
1-bosqich (P0, ishonch poydevori)
  P0-4 RBAC va regressiya testlari ─┐
  P0-1 Monitoringni kuzatish ───────┼─► P0-5 Backup ─► P0-6 Recovery va trivy
  P0-2 Topologiya sahifasi ─────────┤
  P0-3 Alert guruhlash ─────────────┘
2-bosqich (zavodni ishga tushirish)
  P1-1 Ommaviy import ──► real zavod ma'lumoti
  P1-9 Alert filtrlari, P1-7 Ta'sir doirasi (P0-3 dan keyin)
  P1-6 Texnik xizmat oynasi
  P1-10 3D va 10 000 qurilma o'lchovi ──► P2-4 Glassy shell (PHASE 2–3)
3-bosqich (tarmoq va qurilma chuqurligi, real switch bilan)
  P1-2 Port tarixi ──► P1-3 Trafik ──► P2-8 Beqaror portlar
  P1-4 PoE ──► sabab aniqlash kengayadi
  P1-5 RTSP/ONVIF ──► P2-7 NVR ──► P3-6
  P1-8 UPS va printer
4-bosqich (operatsion)
  P2-1 Eskalatsiya (P1-6 dan keyin), P2-2 SLA, P2-3 Qamrov, P2-5 EN, P2-9 Retention, P2-10 Inventar
  P2-6 LDAP, P2-11 Agent (alohida xavfsizlik tahlili bilan)
```

**Har bir band uchun majburiy tartib** (`phase-delivery` skill):
1. `docs/specs/evolution/<ID>.md`
2. Kod.
3. Go unit va E2E testlar. Simulyator kengaytiriladi.
4. Baseline bilan solishtirish: test soni kamaymaydi; poll/s, navbat va RAM o'lchanadi.
5. `security-gate` tekshiruvi.
6. STATUS.md va README.md yangilanadi.

## Foydalanuvchidan kerak bo'ladigan ma'lumot

Bu ma'lumotsiz P1-3, P1-4, P1-5, P2-7 va P3-1 real uskunada tasdiqlanmaydi:
- switch modellari va firmware versiyalari (PoE, HC counter, LLDP farqlari uchun);
- kamera va NVR vendorlari, ONVIF yoqilganmi;
- Zabbix versiyasi;
- Wi-Fi controller turi;
- UPS va printer modellari;
- AD bormi.
