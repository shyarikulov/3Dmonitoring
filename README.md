# Infra3D — Enterprise 3D Infrastructure & Network Operations Platform

Tashkilot binosining 3D raqamli egizagi: qavatlar, xonalar, network point’lar va IT qurilmalarni real monitoring ma’lumotlari bilan bitta platformada boshqarish.

Texnik topshiriq: [docs/MASTER_PROMPT.md](docs/MASTER_PROMPT.md) · Holat va sinov natijalari: [docs/STATUS.md](docs/STATUS.md) · Arxitektura: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)

## Talablar

Hostda **faqat Docker Desktop va brauzer**. Go, Node, Python va boshqa vositalar hostga o‘rnatilmaydi — hamma narsa konteynerlarda.

## Birinchi ishga tushirish

```powershell
# 1) Tasodifiy maxfiy qiymatlar bilan .env yaratish (konteyner ichida)
docker run --rm -v "${PWD}:/w" alpine:3.20 sh /w/scripts/init-env.sh

# 2) Yig‘ish va ishga tushirish
docker compose up -d --build

# 3) Brauzerda ochish
#    https://localhost:9443   (o‘z-o‘zidan imzolangan sertifikat — brauzer ogohlantirishini qabul qiling)
```

Login: `admin`, parol — `.env` faylidagi `ADMIN_INITIAL_PASSWORD`. Birinchi kirishda parolni almashtirish majburiy. Keyin **Sozlamalar → MFA** orqali ikki bosqichli autentifikatsiyani yoqing.

## Servislar

| Servis | Vazifasi | Tashqi port |
|---|---|---|
| `web` | Nginx: TLS, xavfsizlik sarlavhalari, rate limit, SPA, API/WebSocket proxy | 9443 (HTTPS), 9080 (→ HTTPS) |
| `api` | Go REST API + WebSocket, auth/RBAC/MFA, audit | — (ichki) |
| `worker` | Monitoring engine: ICMP/SNMP/TCP/SMTP polling, SNMP trap, syslog, discovery | 1162/udp (trap), 1514/udp (syslog) |
| `postgres` | PostgreSQL 16 + TimescaleDB | — (ichki tarmoq) |
| `redis` | Sessiyalar, pub/sub, rate limit | — (ichki tarmoq) |

Portlar `.env` dagi `HTTPS_PORT`, `HTTP_PORT`, `TRAP_PORT`, `SYSLOG_PORT` orqali o‘zgartiriladi. Qurilmalar standart 162/514 portlarga yuborsa, `TRAP_PORT=162`, `SYSLOG_PORT=514` qiling.

### Ma’lumot qayerda saqlanadi

Hammasi loyiha papkasi ichida (Docker named volume ishlatilmaydi, C: diskka yozilmaydi):

| Papka | Ichida | Eslatma |
|---|---|---|
| `data/postgres` | Baza (qurilmalar, metrikalar, hodisalar, foydalanuvchilar) | Zaxira uchun `backup` servisidan foydalaning; stek ishlab turganda papkani nusxalamang |
| `data/redis` | Sessiyalar, navbatlar | |
| `data/models` | Yuklangan GLB modellar | |
| `data/certs` | Self-signed TLS sertifikat | O‘chirilsa, qayta yaratiladi |
| `.cache/` | Go modullar/cache, `node_modules` | Istalgan payt o‘chirish mumkin (internet bilan qayta yuklanadi) |

Tizimni boshqa joyga ko‘chirish: `docker compose down`, so‘ng butun papkani (`.env` va `data/` bilan) ko‘chiring. Ma’lumotni butunlay tozalash: `docker compose down`, keyin `data/` papkasini o‘chiring.

## Real qurilmalarni ulash

1. **Boshqaruv → Credential profillar**: SNMPv3 (authPriv) read-only profil qo‘shing.
2. **Qurilmalar → Qurilma qo‘shish** yoki **Boshqaruv → Discovery**: ruxsat etilgan xususiy diapazonni skanerlang. Topilganlar tasdiqlanmaguncha monitoring qilinmaydi.
3. **3D bino**: bino → qavat → xona yarating, qurilmalarni joylashtiring (3D da bosish yoki 2D rejada sudrash).
4. **Network point’lar**: rozetkani switch porti bilan bog‘lang — holat SNMP orqali avtomatik aniqlanadi.

### Zavodni sozlash tartibi (tavsiya)

1. **Reja:** 2D reja → **Reja muharriri**. Arxitektura rejasini PNG/JPEG qilib yuklang, so‘ng **Masshtab** asbobi bilan ikki nuqta orasidagi haqiqiy masofani kiriting. Ustidan quyidagilarni chizing:
   - devorlar, sexlar (zona), ishlab chiqarish liniyalari, stellajlar, ustunlar va eshiklar;
   - **yuk qabul** va **yuk jo‘natish** darvozalari, **kirish**, **favqulodda chiqish** va **zinapoya**.

   Uskunaga nom bering (Mikser, Pech, Sovutish tunneli, Qadoqlash…): 3D model shu nomga qarab tanlanadi. Chizishda 0.5 m to‘rga yopishadi, Shift faqat to‘g‘ri burchak chizadi, Ctrl+Z bekor qiladi.
   - 3D binoda **Ichkariga kirish** tugmasi zavod ichida yurish rejimini ochadi.
   - Boshqaruv: W A S D, Shift — tez yurish, sichqoncha bilan qarash, Esc — chiqish.
2. **Qurilmalar:** discovery yoki Zabbix importi orqali qo‘shing. Rejaga sudrab joylashtiring. Kameralar uchun 2D rejada **Tahrirlash** rejimini yoqib, sariq tutqich bilan ko‘rish yo‘nalishini bering. Burchak, masofa va balandlik qurilma panelida (**Ulanish va joy**) kiritiladi.
3. **Ulanishlar:** switchlarni SNMP (v3 tavsiya) bilan kuzatishga qo‘ying va **Boshqaruv → Topologiya → Hozir tekshirish** ni bosing. Tizim LLDP, MAC jadvali va ARP orqali qaysi qurilma qaysi switch portiga, qaysi switch qayerga ulanganini o‘zi topadi; keyin bu tekshiruv har 15 daqiqada avtomatik takrorlanadi (`TOPOLOGY_MINUTES`). Qurilma MAC manzili inventarda yoki router/L3 switch ARP jadvalida bo‘lishi kerak. Qo‘lda kiritilgan ulanish ustun turadi; avtomatik natija unga zid bo‘lsa, “Ulanish mos kelmaydi” hodisasi ochiladi.
4. **Xabarlar:** **Boshqaruv → Bildirishnomalar**: kanal qo‘shing (Telegram guruhi, ichki SMTP yoki webhook), **Sinov** bilan tekshiring, so‘ng qoida yarating (daraja, qurilma turi, bino/qavat, tiklanish xabari, takroriy eslatma). Switch o‘chsa, unga bog‘liq qurilmalar **bitta** xabarga guruhlanadi. Xabarda joy, switch:port va dalilga asoslangan sabab bo‘ladi.
5. **Zabbix (ixtiyoriy):** **Boshqaruv → Integratsiyalar**: URL va API token (faqat o‘qish huquqli foydalanuvchi) kiriting. Hostlar IP bo‘yicha avtomatik bog‘lanadi. Qurilma formasida “Holat manbasi: Zabbix” tanlansa, holat Zabbix’dan olinadi. Eskirgan qiymat “noma’lum” deb ko‘rsatiladi.

### Uptime Kuma

1. Uptime Kuma'da kalit yarating: **Settings → API Keys → Generate**.
2. Infra3D'da integratsiyani qo'shing: **Boshqaruv → Integratsiyalar → Qo'shish**, so'ng:
   - **Tizim:** Uptime Kuma;
   - **URL:** `http://<kuma>:3001`;
   - **API kalit:** 1-qadamda yaratilgan kalit.
3. **Sinov** tugmasi bilan ulanishni tekshiring.

Natijalar **Monitoring → Uptime Kuma** bo'limida chiqadi: holat, uptime, javob vaqti va sertifikat muddati. Monitor ishlamay qolsa yoki sertifikat muddati 14 kundan kam qolsa, hodisa ochiladi. Integratsiya faqat o'qiydi.

### ATS orqali qo'ng'iroq (Grandstream UCM va boshqalar)

Hodisa ochilganda tizim ATS orqali mas'ul xodimga qo'ng'iroq qiladi. Xodim **1** ni bossa, hodisa tasdiqlanadi.

1. ATS'da tizim uchun SIP extension yarating (masalan 6099). Unda **NAT** va **DTMF: RFC4733** ni yoqing, kodekni PCMU/PCMA qiling. Mobil raqamlarga qo'ng'iroq kerak bo'lsa, chiquvchi yo'nalish huquqini bering.
2. **Boshqaruv → Bildirishnomalar → Kanal → Qo'ng'iroq (ATS)**:
   - ATS IP manzili, extension va parol;
   - mas'ul xodimlar raqamlari (navbat tartibida).
3. Kanalni tahrirlash oynasida ovozli xabarni WAV qilib yuklang. Yuklanmasa, signal ovozi chalinadi.
4. **Sinov** tugmasi bilan tekshiring, so'ng **Qoidalar**da qaysi hodisalarda qo'ng'iroq qilinishini belgilang.

Batafsil: [docs/specs/evolution/voice-calls.md](docs/specs/evolution/voice-calls.md).

### 3D: to'liq ekran va chop etish

3D bino sahifasining o'ng pastki burchagida uchta tugma bor:
- **to'liq ekran**;
- **PNG** — joriy ko'rinishning rasmi;
- **PDF** — A4, chop etish uchun. Unda logotip, 3D rasm, holat statistikasi va muammoli qurilmalar ro'yxati bo'ladi.

3D standart holatda yengil rejimda ochiladi. **Yuqori grafika** (soya, AO, yorug'lik) qatlamlar ro'yxatida yoqiladi.

### Tizim nomi va logotip

**Boshqaruv → Brending (nom va logotip)** bo'limida:
- **tizim nomi**: "Infra3D" o'rniga o'z nomingiz. U brauzer sarlavhasi, sidebar, kirish sahifasi, PDF hisobotlar, bildirishnomalar va MFA ilovasida chiqadi;
- logotipni yuklang: PNG, JPEG yoki WebP, 1 MB gacha. Shaffof fonli kvadrat PNG eng chiroyli chiqadi;
- tashkilot nomini kiriting;
- effektni tanlang: **yaltiroq (blesk)**, **nur** yoki **oddiy**.

Logotip sidebar'da va kirish sahifasida chiqadi. U bazada saqlanadi, shuning uchun backup'ga ham kiradi.

### Monitoringning o'zini kuzatish

- Worker sog'ligi rejalashtiruvchi va bildirishnoma sikllarining signali bo'yicha tekshiriladi. Sikl osilib qolsa, worker o'zini qayta ishga tushiradi.
- Signal 90 s dan ko'p kelmasa, **Hodisalar** ro'yxatida "Monitoring worker javob bermayapti" alerti ochiladi. Holatni **Texnik xizmat** sahifasida ham ko'rish mumkin.
- Worker to'liq to'xtasa, platformaning o'zi xabar yubora olmaydi. Buning uchun tashqi nazoratni (dead-man) yoqing: `.env` ga `HEARTBEAT_URL=<Zabbix HTTP agent yoki Uptime Kuma push URL>` yozing, ixtiyoriy ravishda `HEARTBEAT_MINUTES=5` ham. Worker sog'lom paytda shu URL'ga har N daqiqada so'rov yuboradi. So'rov to'xtasa, tashqi tizim alert beradi. URL logga yozilmaydi.

## Kundalik amallar (barchasi konteynerda)

```powershell
docker compose ps                                   # holat
docker compose logs -f worker                       # monitoring loglari
docker compose --profile tools run --rm backup      # zaxira nusxa -> ./backups
docker compose --profile tools run --rm backup restore <fayl.dump>
docker compose down                                 # to‘xtatish (ma’lumot saqlanadi)
```

## Testlar

```powershell
docker compose --profile tools run --rm go-dev go test ./...          # backend unit + integration
docker compose --profile tools run --rm web-dev npm test               # frontend unit
docker compose --profile tools run --rm web-dev npm run build          # typecheck + build
# end-to-end (ishlayotgan stackka qarshi) — docs/STATUS.md ga qarang
```

## Demo rejim va simulyatsiya laboratoriyasi

**Demo rejim (taqdimot uchun):** **Boshqaruv → Demo rejim** bo'limida bitta tugma bilan yoqiladi va o'chiriladi. Serverda ham ishlaydi.
- Yoqilganda virtual qandolat zavodi yuklanadi: 3D bino, ≈1 500 qurilma, topologiya, hodisalar va Uptime Kuma.
- O'chirilganda faqat demo ma'lumotlar o'chadi, real ma'lumotlarga tegilmaydi.
- Demo yoqilganda yuqori panelda **DEMO** belgisi turadi.
- Ma'lumotni `snmpsim` konteyneri beradi. U asosiy servislar bilan birga ishlaydi, faqat ichki tarmoqda, tashqariga port ochmaydi.

**Belgilanish.** Barcha simulyatsiya yozuvlari UI, hisobot va xabarlarda **SIMULYATSIYA** deb belgilanadi va real ma'lumot bilan aralashmaydi. Simulyatsiya hodisalari bo'yicha xabar faqat qoidada "Simulyatsiya hodisalari ham" yoqilgan bo'lsa yuboriladi.

`.env` dagi `SIM_MODE` qaysi laboratoriya yaratilishini belgilaydi:
- `SIM_MODE=factory` (standart): qandolat zavodi. 1000 kamera, 242 kompyuter, 56 printer, 120 Wi-Fi nuqta, 67 switch, sexlar, devorlar va liniyalar bor. Switchlar LLDP/FDB javob beradi, tasodifiy nosozliklar bo'ladi: kabel uzilishi, qurilma osilishi, switch o'chishi.
- `SIM_MODE=lab`: `SIM_COUNT` ta bir xil switch, yuklama testi uchun.

`mailpit` (faqat sinov uchun) — e-mail xabarlarni sinash uchun ichki SMTP "qopqon", xatni hech qayerga uzatmaydi. SMTP manzili `mailpit:1025`, xavfsizlik `none`.

```powershell
docker compose --profile lab up -d mailpit
# demo'ni buyruq orqali yuklash yoki olib tashlash (UI tugmasi bilan bir xil)
docker compose --profile tools run --rm seed-sim
docker compose --profile tools run --rm seed-sim seed-sim --remove
```

## Serverga o‘rnatish (offline paket)

1. Shu kompyuterda paketni yig‘ing. Faqat `docker` ishlatiladi:

   ```powershell
   powershell -ExecutionPolicy Bypass -File scripts/release.ps1
   # natija: release/infra3d-<versiya>.tar.gz, .tar.gz.sha256 va deploy.sh
   ```

2. Uchala faylni serverdagi `/home/user/3Ddeploy` ga yuklang va ishga tushiring: `sudo sh /home/user/3Ddeploy/deploy.sh`. Tizim `/opt/3D-monitoring` ga o‘rnatiladi. Keyingi versiyalar ham xuddi shu buyruq bilan yangilanadi. To‘liq qo‘llanma (talablar, TLS, zaxira, tiklash): [deploy/DEPLOY.md](deploy/DEPLOY.md).

Serverda hech narsa yuklab olinmaydi va build qilinmaydi. Platformaning asosiy funksiyalari internetga bog‘liq emas: shriftlar, 3D dekoderlar va grafik kutubxonalari lokal.
