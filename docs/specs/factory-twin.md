# Spec: Zavod raqamli egizagi (factory digital twin)

Manba: MASTER_PROMPT §5 (3D), §7 (network), §8–9 (monitoring, endpoint), §11 (alertlar), §13 (integratsiya). Faza 2, 3, 4, 6 kengaytmasi.

## Maqsad

Qandolat mahsulotlari ishlab chiqaruvchi yirik zavod: ~1000 IP kamera, ishchi kompyuterlar, printerlar, switchlar, WiFi nuqtalar.

1. Zavod binosining rejasini chizish: devorlar, ustunlar, ishlab chiqarish liniyalari, stellajlar, zonalar. Fonga reja rasmini qo'yish mumkin.
2. Qurilmalarni 3D/2D da joylashtirish va holatini real vaqtda kuzatish.
3. Kamera qamrovini ko'rsatish: qaysi kamera qayerni ko'radi, offline kameralar qaysi joylarni ko'r qoldiradi.
4. Fizik ulanishni ko'rsatish: qurilma → switch:port → uplink → … → core. Ma'lumot SNMP LLDP va FDB dan avtomatik aniqlanadi, qo'lda ham kiritiladi.
5. Uzilishning aniq sababini dalil asosida aniqlash va avtomatik xabar yuborish (Telegram / email / webhook).
6. Zabbix'dan read-only ma'lumot olish. Eskirgan ma'lumot real deb ko'rsatilmaydi.

## Domen modeli (migratsiya 002)

| Jadval / ustun | Mazmuni |
|---|---|
| `rooms.kind` | Yangi turlar: `production`, `warehouse`, `cold_storage`, `packaging`, `loading`, `lab`, `canteen`, `office`, `server`, `technical`, `corridor`, `other`. |
| `floor_shapes` | Reja elementlari: `wall` (polilinya `points`), `column`, `machine`, `conveyor`, `rack`, `door`, `label` (to'rtburchak x,z,w,d,h,rotation). |
| `floors.plan_image`, `plan_x/z/w/d`, `plan_opacity` | Fon reja rasmi (PNG/JPEG, metrdagi to'rtburchakka joylashtiriladi). |
| `devices.mount_h`, `heading_deg`, `fov_deg`, `range_m`, `tilt_deg` | Kamera ko'rish sektori, AP qamrov radiusi (`range_m`). Faqat operator kiritadi. |
| `devices.monitor_source` | `native` (o'z poller), `zabbix`, `both`. |
| `devices.zabbix_hostid`, `mac_source` | Zabbix host bog'lanishi; MAC qayerdan olingan (`manual` / `arp` / `zabbix` / `discovery`). |
| `links` | Fizik ulanish: `a_device` (quyi) → `b_device:b_port` (yuqori), `a_port` (uplink porti). `source`: `manual` / `lldp` / `fdb`. `last_seen`, `confidence`. |
| `alerts.parent_alert_id`, `notified_at`, `resolved_notified_at` | Korrelyatsiya va xabar holati. |
| `notify_channels` | `telegram` / `email` / `webhook`. Konfiguratsiya AES-GCM bilan shifrlangan, API'ga hech qachon qaytarilmaydi. |
| `notify_rules` | Kanal, minimal daraja, qurilma turlari, bino/qavat, resolved xabari, takrorlash daqiqasi, simulyatsiyani qo'shish. |
| `notify_log` | Yuborilgan, xato bergan va bostirilgan xabarlar. |
| `integrations` | Zabbix: URL, shifrlangan token, `verify_tls`, interval, `last_sync_at`, `last_error`, versiya. |
| `zabbix_hosts` | Zabbix'dan olingan hostlar keshi (inventarizatsiyaga moslash va import uchun). |

## Ulanishni aniqlash (topology discovery)

Har bir SNMP switch 15 daqiqada bir marta tekshiriladi, admin istalgan payt qo'lda ham ishga tushira oladi.

- **LLDP-MIB** (`lldpRemSysName`, `lldpRemPortId`, `lldpRemPortDesc`, `lldpRemChassisId`): qo'shni ma'lum switch bo'lsa, `links(source=lldp)` yoziladi. Bu port **trunk** deb belgilanadi.
- **BRIDGE-MIB / Q-BRIDGE** (`dot1dTpFdbPort`, `dot1qTpFdbPort`, `dot1dBasePortIfIndex`): MAC → ifIndex.
- **IP-MIB** (`ipNetToMediaPhysAddress`): IP → MAC. Inventarda MAC'i yo'q qurilmalarga `mac_source=arp` bilan yoziladi.
- **Qoida:** trunk portlar va 4 tadan ortiq MAC ko'ringan portlar chetlatiladi. Inventardagi qurilma MAC'i bitta access portda ko'rinsa, `links(source=fdb)` yoziladi.
- **Qo'lda kiritilgan** (`manual`) ulanish ustun turadi. Avtomatik natija unga zid kelsa, `link_mismatch` alerti ochiladi (low).
- **Qurilma boshqa portga ko'chsa:** link yangilanadi va `events` ga `link_moved` yoziladi.

## Sabab aniqlash va korrelyatsiya

Qurilma offline bo'lganda yuqoriga qarab zanjir tekshiriladi:

1. Yuqoridagi switch offline: sabab "Switch X offline", alert ota alertga bog'lanadi (`parent_alert_id`).
2. Switch online, lekin port `oper=down`: sabab "Switch X port Y link down: kabel, PoE yoki qurilma quvvati".
3. Port `up`, qurilma javob bermayapti: sabab "Port faol, lekin qurilma javob bermayapti: IP, dasturiy ta'minot yoki qurilma osilib qolgan".
4. Ulanish noma'lum: sabab yozilmaydi (taxmin qilinmaydi).

Offline aniqlanganda switch darhol qayta tekshiriladi, shunda poll tartibi natijani buzmaydi.

## Bildirishnomalar

- Notifier worker ichida ishlaydi va DB holatiga tayanadi, shuning uchun restartdan keyin ham yo'qolmaydi.
- **Kutish oynasi:** yangi alert `hold_sec` (standart 60 s) kutadi, chunki shu vaqt ichida o'zi tiklanishi yoki ota alert ostiga tushishi mumkin.
- **Guruhlash:** ota alertga bog'langan bolalar alohida yuborilmaydi. Ota xabarida "N ta qurilma ta'sirlangan" yoziladi.
- Bitta kanalga bir siklda 10 dan ortiq xabar to'g'ri kelsa, ular bitta xulosa xabarga birlashtiriladi.
- **Xabar mazmuni:** qurilma, turi, IP, joylashuv (bino / qavat / zona), ulanish (switch:port), sabab, vaqt, havola.
- **Tiklanish xabari** va **takroriy eslatma** (alert tasdiqlanmagan bo'lsa, har N daqiqada) qoidada sozlanadi.
- Simulyatsiya alertlari standart holatda yuborilmaydi.

## Zabbix (read-only)

- JSON-RPC `api_jsonrpc.php`. Zabbix 6.4+ da `Authorization: Bearer`, eskiroq versiyada `auth` maydoni ishlatiladi.
- Ishlatiladigan metodlar: `apiinfo.version`, `host.get` (interfeys, inventar), `item.get` (`icmpping`), `trigger.get` (`only_true`, `selectHosts`).
- **Moslash:** avval `zabbix_hostid`, keyin asosiy interfeys IP'si. Moslanmagan hostlar ro'yxatda turadi va admin ularni import qilishi mumkin.
- **Holat** (`monitor_source` = `zabbix` / `both`):
  - `icmpping` = 1 bo'lsa online, 0 bo'lsa offline.
  - `icmpping` bo'lmasa, interfeysning `available` qiymati olinadi.
  - Faol trigger `priority` ≥ 4 bo'lsa, holat degraded.
  - Oxirgi qiymat 3 × interval (kamida 10 daqiqa)dan eski bo'lsa, holat `unknown`. Eskirgan ma'lumot real deb ko'rsatilmaydi.
- Zabbix triggerlari `zabbix_problem` alertlariga aylanadi va trigger yopilganda avtomatik yopiladi.
- Zabbix'ga hech narsa yozilmaydi. Token API'ga qaytarilmaydi va logga yozilmaydi.

## API

| Metod | Yo'l | Rol |
|---|---|---|
| GET/PUT | `/api/floors/{id}/shapes` (to'liq almashtirish, tranzaksiyada) | viewer / operator |
| POST/GET | `/api/floors/{id}/plan` (rasm yuklash, max 15 MB, PNG/JPEG magic tekshiruvi) | operator / viewer |
| PUT | `/api/floors/{id}/plan-geometry` | operator |
| PUT | `/api/devices/{id}/position` (+ `mount_h`, `heading_deg`, `fov_deg`, `range_m`, `tilt_deg`) | operator |
| GET | `/api/devices/{id}/path` (yuqoriga zanjir, har bir hop holati va port holati) | viewer |
| GET | `/api/devices/{id}/ports` (switch portlari + ulangan qurilma) | viewer |
| GET | `/api/links?floor_id=` | viewer |
| PUT/DELETE | `/api/devices/{id}/uplink` (qo'lda ulanish) | operator |
| POST | `/api/topology/discover` | admin |
| GET/POST/PUT/DELETE | `/api/notify/channels`, `/api/notify/rules`, POST `/api/notify/channels/{id}/test`, GET `/api/notify/log` | admin |
| GET/POST/PUT/DELETE | `/api/integrations`, POST `/api/integrations/{id}/test`, `/sync`; GET `/api/integrations/{id}/hosts`; POST `/api/integrations/{id}/hosts/{hostid}/import` | admin |

## Frontend

- **3D bino.** Ko'rinish rejimlari: Holat / Kamera qamrovi / Ulanishlar.
  - Sahnada: devorlar (merged geometry), ustun va mashinalar (instanced), zonalar va fon rasmi.
  - Offline qurilma ustida qizil "mayoq" turadi.
  - Kamera sektorlari bitta mesh bilan chiziladi, rang holatga qarab.
  - Tanlangan qurilma uchun switchgacha ulanish chizig'i ko'rsatiladi.
  - Qurilma qidiruvi: topilganda kamera unga uchib boradi va qavat almashadi.
  - Qavatdagi muammolar paneli.
  - "Bu nuqtani qaysi kameralar ko'radi" so'rovi.
- **Reja muharriri (2D).** Asboblar: devor, zona, ustun, mashina, konveyer, stellaj, eshik, yozuv.
  - Kiritish yordamlari: 0.5 m to'r, Shift bilan ortogonal chizish, tanlash, o'chirish, xususiyatlar paneli.
  - Fon rasmini yuklash, shaffofligini va o'lchamini sozlash.
  - Kamera yo'nalishini rejada tutqich bilan burish.
- **Qurilma paneli.** Ulanish zanjiri, kamera sektori parametrlari, switch uchun port paneli.
- **Boshqaruv.** "Bildirishnomalar" (kanallar, qoidalar, jurnal) va "Integratsiyalar" (Zabbix) tablari.

## Simulyatsiya (faqat sinov uchun, hammasi `is_simulated`)

`SIM_MODE=factory`: "SIMULYATSIYA: qandolat zavodi" binosi, ikki qavat, sexlar va omborlar. Qurilmalar:

| Qurilma | Soni |
|---|---|
| Kamera | 1000 |
| Kompyuter | 240 |
| Printer | 60 |
| WiFi AP | 120 |
| Switch | 72: core 1, distribution 4, access 67 × 24 port |

Simulyator xulqi:
- Switchlar LLDP va FDB javob qaytaradi. Ulanishlarni topology discovery o'zi topadi, seed ularni yozmaydi.
- End qurilma faqat butun yo'li ishlasa javob beradi: switch → port up → uplink.
- Port uzilishlari tasodifiy bo'ladi, vaqti-vaqti bilan access switch butunlay o'chadi. Bu korrelyatsiyani sinash uchun.

## Qabul mezonlari

1. Reja elementlari saqlanadi va qayta ochilganda 3D va 2D da bir xil ko'rinadi.
2. Kamera sektori 2D/3D da chiziladi. Offline kameraning sektori qizil bo'ladi. Nuqta so'rovi qamrab olgan kameralarni qaytaradi (unit test).
3. Factory simulyatsiyasida topology discovery switch bilan end-qurilma ulanishlarining kamida 95% ini topadi va trunk portlarga end qurilma bog'lamaydi (integration test, raqam STATUS.md da).
4. Port down bo'lganda alertda "port link down" sababi chiqadi. Switch o'chganda bolalar ota alertga bog'lanadi va **bitta** xabar ketadi (unit + E2E).
5. Telegram va webhook httptest bilan, email mailpit bilan sinaladi. Kanal sirlari API javobida yo'q.
6. Zabbix klienti httptest bilan sinaladi: versiya, auth, holat, eskirish, trigger → alert. Real Zabbix server bilan sinalmagan bo'lsa, bu STATUS.md da ochiq yoziladi.
7. 1500+ qurilmali qavatda 3D sahnaning draw call soni 300 dan kam bo'ladi.
