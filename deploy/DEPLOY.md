# Infra3D: serverga o'rnatish

Paket internetsiz o'rnatiladi. Barcha image'lar `images.tar` ichida, serverda hech narsa yuklab olinmaydi va build qilinmaydi.

## 1. Server talablari

| | 500 tagacha qurilma | 3 000 tagacha qurilma |
|---|---|---|
| CPU | 2 vCPU | 4 vCPU |
| RAM | 4 GB | 8 GB |
| Disk (SSD) | 50 GB | 200 GB |

Dasturiy ta'minot:
- Linux: Ubuntu 22.04/24.04, Debian 12, RHEL/Rocky 9 yoki boshqa;
- **Docker Engine 24+** va **docker compose plugin**: `docker compose version` ishlashi kerak.

Disk asosan metrikalarga ketadi. 3 000 qurilmada siqilmagan ma'lumot kuniga taxminan 2,3 GB. 7 kundan eski ma'lumot siqiladi, metrikalar 1 yil saqlanadi. Zaxira nusxalar uchun alohida joy qoldiring.

**Tarmoq:**

| Yo'nalish | Port | Nima uchun |
|---|---|---|
| Foydalanuvchilar → server | 9443/TCP (HTTPS), 9080/TCP (HTTPS'ga yo'naltiradi) | Veb interfeys |
| Qurilmalar → server | 1162/UDP | SNMP trap (ixtiyoriy) |
| Qurilmalar → server | 1514/UDP | Syslog (ixtiyoriy) |
| Server → qurilmalar | ICMP, 161/UDP (SNMP), tekshiriladigan TCP portlar | Monitoring |
| Server → tashqi tizimlar | Zabbix va Uptime Kuma HTTP(S), ATS 5060/UDP + RTP | Integratsiyalar, qo'ng'iroq |

Portlarni `.env` faylida o'zgartirish mumkin, masalan `HTTPS_PORT=443`.

## 2. O'rnatish va yangilash (`deploy.sh`)

Bitta skript bilan bajariladi. Fayllar quyidagi joylarda bo'ladi:

| Papka | Nima turadi |
|---|---|
| `/home/user/3Ddeploy` | Siz yuklaydigan fayllar: `infra3d-<versiya>.tar.gz`, `infra3d-<versiya>.tar.gz.sha256`, `deploy.sh` |
| `/opt/3D-monitoring` | O'rnatilgan tizim: `.env`, `data/`, `backups/`. Skript bularga tegmaydi |

```sh
# 1) uchta faylni /home/user/3Ddeploy ga yuklang (scp, WinSCP, USB ...)
# 2) ishga tushiring:
sudo sh /home/user/3Ddeploy/deploy.sh
```

Skript har safar shu tartibda ishlaydi:
1. Yuklash papkasidagi **eng yangi** paketni tanlaydi. Aniq paket ham berish mumkin: `sudo sh deploy.sh infra3d-1.0.1.tar.gz`.
2. Paketni SHA256 bo'yicha tekshiradi. To'liq yuklanmagan yoki buzilgan paket rad etiladi.
3. Image'larni yuklaydi va fayllarni `/opt/3D-monitoring` ga ko'chiradi.
4. Birinchi marta bo'lsa **o'rnatadi**. `.env` mavjud bo'lsa, **zaxira oladi va yangilaydi**.
5. Natijani `/opt/3D-monitoring/deploy-history.log` ga yozadi.

Boshqa papkalar kerak bo'lsa: `sudo SRC_DIR=/boshqa/yuklash DEST_DIR=/boshqa/tizim sh deploy.sh`.

**Birinchi o'rnatishda** skript kirish manzili va birinchi parolni chiqaradi. Parol `/opt/3D-monitoring/.env` faylida ham bor (`ADMIN_INITIAL_PASSWORD`).
- Login: `admin`, manzil: `https://<server-ip>:9443`.
- Birinchi kirishda parolni almashtirish majburiy.
- Keyin **Sozlamalar → MFA** ni yoqing.
- **Boshqaruv → Brending** bo'limida tizim nomi va logotipni o'rnating.

Skriptni qayta ishga tushirish xavfsiz: `.env`, `data/` va `backups/` o'zgartirilmaydi.

## 2a. Demo rejim (taqdimot uchun)

**Boshqaruv → Demo rejim → Demoni yoqish** virtual qandolat zavodini yuklaydi. Unda:
- 3D bino;
- ≈1 500 qurilma;
- topologiya, jonli metrikalar va hodisalar;
- Uptime Kuma monitorlari.

Belgilanishi va xavfsizligi:
- Hamma demo ma'lumot **SIMULYATSIYA** deb belgilanadi, yuqori panelda **DEMO** belgisi turadi.
- Demo hodisalari bo'yicha bildirishnoma va qo'ng'iroq yuborilmaydi.
- **Demoni o'chirish** faqat demo ma'lumotlarni o'chiradi, real qurilma va sozlamalarga tegilmaydi.

Demo ma'lumotni ichki simulyator (`snmpsim` konteyneri) beradi. U faqat ichki Docker tarmog'ida ishlaydi, tashqariga port ochmaydi va taxminan 70 MB RAM oladi.

## 3. TLS sertifikat

Birinchi ishga tushishda o'z-o'zidan imzolangan sertifikat yaratiladi. U server IP manzilini ham qamrab oladi (`.env` → `TLS_SAN`).

Tashkilot sertifikatini qo'yish:

```sh
sudo cp noc.crt /opt/3D-monitoring/data/certs/server.crt    # zanjiri bilan (server + intermediate)
sudo cp noc.key /opt/3D-monitoring/data/certs/server.key
sudo chmod 600 /opt/3D-monitoring/data/certs/server.key
cd /opt/3D-monitoring && sudo docker compose restart web
```

## 4. Kundalik amallar

Barcha buyruqlar `/opt/3D-monitoring` papkasida bajariladi.

```sh
docker compose ps                                   # holat
docker compose logs -f --tail 100 worker            # monitoring loglari
docker compose --profile tools run --rm backup      # zaxira nusxa → backups/ (oxirgi 14 tasi saqlanadi)
docker compose restart                              # qayta ishga tushirish
docker compose down                                 # to'xtatish (ma'lumot saqlanadi)
```

Kunlik zaxira nusxa uchun `sudo crontab -e` ga quyidagini qo'shing:

```
0 2 * * * cd /opt/3D-monitoring && docker compose --profile tools run --rm backup >/dev/null 2>&1
```

**Zaxirani boshqa joyga ham saqlang.** `backups/` serverning o'zida turadi, disk ishdan chiqsa yo'qoladi. Ikkita fayl kerak:
- `backups/*.dump`;
- `.env`: unda `SECRET_KEY` bor, usiz shifrlangan parollar (SNMP, Zabbix, Kuma, SIP) ochilmaydi.

## 5. Yangilash

Yangi paket va uning `.sha256` faylini `/home/user/3Ddeploy` ga yuklang, so'ng:

```sh
sudo sh /home/user/3Ddeploy/deploy.sh
```

Skript quyidagilarni bajaradi:
1. Avval baza zaxirasini oladi (`backups/*.dump`). Zaxira olinmasa, yangilash to'xtaydi.
2. Oldingi versiya fayllarini `backups/release-<sana>/` ga saqlaydi.
3. Yangi image'larni yuklaydi va servislarni qayta ishga tushiradi.
4. Baza migratsiyalari avtomatik qo'llanadi.

## 6. Tiklash (restore)

```sh
cd /opt/3D-monitoring
docker compose stop api worker
docker compose --profile tools run --rm backup restore infra3d-YYYYMMDD-HHMMSS.dump
docker compose start api worker
```

Oldingi versiyaga qaytish kerak bo'lsa:
1. Oldingi paketni o'rnating: `sudo sh /home/user/3Ddeploy/deploy.sh infra3d-<oldingi>.tar.gz`.
2. Yangilashdan oldin olingan zaxiradan bazani tiklang (yuqoridagi buyruqlar). Yangi versiya bazani o'zgartirgan bo'lishi mumkin, shuning uchun tiklash shart.

## 7. Xavfsizlik

- **Ruxsat etilmagan servislar:** PostgreSQL va Redis tashqaridan yopiq (ichki Docker tarmog'i). Faqat 9443/9080 (va kerak bo'lsa 1162/1514 UDP) ochiladi.
- **Konteynerlar** read-only fayl tizimida, minimal Linux huquqlari bilan ishlaydi.
- **Firewall'da** veb portni faqat ish tarmog'iga oching.
- **`.env`** faylini hech kimga bermang va git'ga qo'shmang.
- **Demo simulyatori** faqat ichki tarmoqda ishlaydi, porti tashqariga ochilmaydi. Yuklama testi uchun mo'ljallangan servislar (`--profile lab`, `tools`) serverda ishga tushirilmaydi.
