# ATS orqali qo'ng'iroq bilan ogohlantirish (Grandstream UCM va boshqalar)

Sana: 2026-11-22.

## Maqsad

Qurilma o'chsa yoki Zabbix / Uptime Kuma / ichki monitoring hodisa ochsa, tizim korxona ATS'i orqali mas'ul xodimga qo'ng'iroq qiladi. Xodim telefonda **1** ni bossa, hodisa tizimda tasdiqlanadi va boshqa xodimlarga qo'ng'iroq qilinmaydi.

## Qanday ishlaydi

- Tizim ATS'ga **alohida SIP extension** bilan, xuddi oddiy IP telefon kabi ulanadi.
- Ishlatiladigan protokollar: SIP/UDP, digest autentifikatsiya, G.711 (PCMU/PCMA) audio.
- Qo'ng'iroqni ATS o'zi yo'naltiradi: ichki raqam bo'lsa to'g'ridan-to'g'ri, mobil yoki shahar raqami bo'lsa chiquvchi trunk orqali. Raqam stol telefonidan qanday terilsa, shunday yoziladi.
- Grandstream, Asterisk yoki FreePBX'ning maxsus API'si talab qilinmaydi. AMI yoki CDR ham ishlatilmaydi.

**Tasdiqlash (1 tugmasi)** ikki usulda qabul qilinadi:
- RFC 4733 telephone-event;
- SIP INFO (`application/dtmf-relay`).

**Eshittiriladigan xabar:**
- Admin WAV yozuv yuklaydi: PCM, 8–96 kHz, mono yoki stereo, 60 soniyagacha. Masalan: "Diqqat! Monitoring tizimida nosozlik. Tasdiqlash uchun 1 ni bosing."
- Yozuv 8 kHz'ga o'giriladi va bazada saqlanadi.
- Yozuv bo'lmasa, uch tonli signal chalinadi. Bu nutq emas, shunchaki signal.
- Hodisa tafsilotlari ovozda aytilmaydi. Ular Telegram yoki e-mail kanali orqali boradi, shuning uchun qo'ng'iroq kanali shular bilan birga ishlatilishi tavsiya qilinadi.

## Eskalatsiya

Qo'ng'iroq kanali sozlamalari: raqamlar ro'yxati (1–10 ta), jiringlash vaqti (10–90 s), ro'yxat necha marta aylanishi (1–5) va "1 bosilishi shart" belgisi.

| Holat | Natija |
|---|---|
| Xodim 1 ni bosdi | Hodisa tasdiqlanadi. Tarixga `telefon <raqam>` yoziladi. Qo'ng'iroqlar to'xtaydi |
| Javob berdi, lekin 1 ni bosmadi | "1 bosilishi shart" yoqilgan bo'lsa, keyingi raqamga o'tiladi. O'chiq bo'lsa, javob yetarli hisoblanadi |
| Band, rad etdi yoki javob bermadi | Keyingi raqamga o'tiladi |
| Hodisa tizimda boshqa yo'l bilan tasdiqlandi yoki yopildi | Navbatdagi qo'ng'iroqlar qilinmaydi |
| Ro'yxat oxiri | 30 s kutib, keyingi aylana boshlanadi. Hammasi tugagach, jurnalga "Hech kim tasdiqlamadi" yoziladi |

- **Qo'ng'iroqlar navbati.** Qo'ng'iroqlar worker'dagi alohida navbatda, bittadan bajariladi. Telegram va e-mail xabarlari ularni kutmaydi.
- **Bir nechta hodisa.** Bir vaqtda ochilgan hodisalar uchun **bitta** qo'ng'iroq qilinadi. Switch o'chganda unga ulangan qurilmalar uchun ham bitta qo'ng'iroq bo'ladi (P0-3 guruhlash).
- **Tiklanish** uchun qo'ng'iroq qilinmaydi.
- **Eslatma.** Qoidada eslatma yoqilgan bo'lsa va hodisa hali tasdiqlanmagan bo'lsa, qo'ng'iroq takrorlanadi.
- **Jurnal.** Har bir urinish (vaqt, raqam, natija) "Yuborilgan xabarlar jurnali"da ko'rinadi.

## Grandstream UCM sozlash

1. **Extension/Trunk → Extensions → Add**, turi SIP. Masalan 6099, "Infra3D".
2. SIP parolni o'rnating. **NAT**: yoqilgan. **DTMF Mode**: RFC4733. Kodek: PCMU va/yoki PCMA.
3. Mobil yoki shahar raqamlariga qo'ng'iroq kerak bo'lsa, extension'ga mos **chiquvchi yo'nalish huquqini** bering (Permission: Local / National).
4. Tizimda: **Boshqaruv → Bildirishnomalar → Kanal → Qo'ng'iroq (ATS)**. ATS IP, port 5060, extension, parol va xodim raqamlarini kiriting.
5. **Sinov** tugmasi birinchi raqamga qo'ng'iroq qilib, xabarni bir marta eshittiradi.
6. **Qoidalar** bo'limida qo'ng'iroq qaysi hodisalarda bo'lishini belgilang, masalan faqat "Kritik".

**NAT haqida.** Tizim Docker konteynerida ishlaydi, uning SDP'dagi ichki IP manzili ATS'dan ko'rinmaydi. ATS'da **NAT** yoqilgan bo'lsa, u audio va DTMF'ni paket kelgan manzilga qaytaradi (symmetric RTP). Tizim qo'ng'iroq ulanishi bilan audio yuborishni boshlaydi, shuning uchun bu ishlaydi. NAT o'chiq bo'lsa, xabar eshitiladi, lekin 1 tugmasi tizimga yetib kelmasligi mumkin.

## Xavfsizlik

- SIP parol AES-GCM bilan shifrlangan. U API va UI'ga qaytarilmaydi, loglarga yozilmaydi; smoke test buni tekshiradi.
- Raqamlarda faqat `+`, raqamlar, `*` va `#` bo'lishi mumkin. `101@evil.host` kabi SIP-injeksiya rad etiladi.
- Host va extension qat'iy formatda tekshiriladi.
- Kanalni faqat admin boshqaradi. Har bir o'zgarish va yozuv yuklash audit jurnaliga yoziladi.
- Tizim ATS konfiguratsiyasini o'zgartirmaydi. U ATS'dan faqat oddiy abonent sifatida foydalanadi.

## Cheklovlar

- Faqat UDP transport qo'llanadi (TCP/TLS va SRTP yo'q). Kodeklar G.711 PCMU/PCMA; G.729-only extension ishlamaydi.
- Bitta kanal bir vaqtda bitta qo'ng'iroq qiladi.
- Worker qayta ishga tushsa, navbatdagi qo'ng'iroqlar yo'qoladi. Bildirishnomalar "ko'pi bilan bir marta" tamoyili bo'yicha ishlaydi.
- **Real Grandstream UCM bilan sinalmagan.** SIP oqimi standart (RFC 3261, 2617, 4733) bo'yicha yozilgan va simulyatsiya ATS bilan sinalgan.

## Sinovlar

| Sinov | Natija |
|---|---|
| Go `sipcall`: SIP parser, RFC 2617 digest vektori, G.711, WAV va resample, SDP. Simulyatorga qarshi: RFC 4733 va SIP INFO orqali 1, javob berdi lekin bosmadi, band, CANCEL (javob yo'q), 404, noto'g'ri parol, ATS jim | ✅ |
| Go `notify`: konfiguratsiya validatsiyasi, parolni saqlash, birlashtirish | ✅ |
| API smoke: kanal, noto'g'ri parol, sinov qo'ng'irog'i, WAV yuklash/eshitish/o'chirish, SIP-injeksiya, **real eskalatsiya** (band → keyingi xodim 1 bosdi → hodisa tasdiqlandi) | ✅ 126/126 |

**Laboratoriya.** `snmpsim` konteyneri UDP 5060'da simulyatsiya ATS'ni ishga tushiradi. Extension: 6099. Raqamlar:

| Raqam | Xatti-harakat |
|---|---|
| 100 | 1 bosadi (RTP) |
| 101 | 1 bosadi (SIP INFO) |
| 200 | Javob beradi, lekin bosmaydi |
| 486 | Band |
| 408 | Javob bermaydi |
