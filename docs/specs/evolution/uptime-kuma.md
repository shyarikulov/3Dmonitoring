# Uptime Kuma integratsiyasi, 3D eksport va yengillashtirish

Sana: 2026-11-22.

## 1. Uptime Kuma (faqat o'qish)

**Ulanish.**
- Kuma'ning Prometheus `/metrics` endpointi o'qiladi (Uptime Kuma 1.21+).
- Autentifikatsiya: API kalit basic-auth paroli sifatida yuboriladi.
- Kuma'ga hech narsa yozilmaydi (loyiha qoidasi 5).
- Kalit AES-GCM bilan shifrlangan holda saqlanadi, API va UI'ga qaytarilmaydi. Smoke test buni tekshiradi.
- Redirect'lar kuzatilmaydi, shuning uchun kalit boshqa hostga ketib qolmaydi.

**Sozlash:** Boshqaruv → Integratsiyalar → Qo'shish → Tizim: **Uptime Kuma**. URL (`http://kuma:3001`) va API kalitni kiriting (Kuma → Settings → API Keys). Integratsiyalar ro'yxatida "Sinov" tugmasi bor.

**Saqlash** (`005_uptime_kuma.sql`):

| Jadval | Mazmuni |
|---|---|
| `kuma_monitors` | Joriy holat: 0 ishlamayapti, 1 ishlayapti, 2 kutilmoqda, 3 texnik xizmat. Javob vaqti, sertifikat muddati. Manzil IP bo'lsa, inventardagi qurilmaga bog'lanadi |
| `kuma_samples` | Hypertable, 30 kun saqlanadi. Undan 24 soat va 7 kunlik uptime hamda grafiklar hisoblanadi |

Uptime formulasi: ishlagan / (ishlagan + ishlamagan). "Kutilmoqda" va "texnik xizmat" holatlari hisobga olinmaydi.

**Hodisalar:**
- `kuma_down` (high): monitor ishlamay qolsa ochiladi, qayta ishlasa avtomatik yopiladi.
- `kuma_cert` (medium): sertifikat muddati 14 kundan kam qolsa ochiladi.
- Pending va maintenance holatlari alertga ta'sir qilmaydi.
- Xabarlar mavjud bildirishnoma qoidalari orqali yuboriladi.

**Eskirgan ma'lumot.** Oxirgi muvaffaqiyatli o'qish 3 sinxronlash intervalidan eski bo'lsa, holat "eskirgan" deb kulrang ko'rsatiladi va ogohlantirish chiqadi. Eskirgan holat hozirgi holat sifatida berilmaydi.

**Arxitektura.**
- Sinxronlash worker'da ishlaydi (`kuma.Syncer`).
- API monitoring tarmog'iga ataylab ulanmagan, shuning uchun "Sinov" ham worker'da bajariladi va natija Redis orqali qaytadi.

**Sahifa (Monitoring → Uptime Kuma):**
- integratsiya holati;
- 8 ta ko'rsatkich: jami, ishlayapti, ishlamayapti, kutilmoqda, texnik xizmat, 24 soatlik uptime, o'rtacha javob vaqti, muddati tugayotgan sertifikatlar;
- holat filtri va qidiruv;
- jadval: javob vaqti, uptime 24 soat / 7 kun, sertifikat, bog'langan qurilma;
- monitor bosilganda panel: 1 soat, 24 soat, 7 kun va 30 kunlik grafik (o'rtacha va maksimal javob vaqti, uptime ustunlari).

**Simulyatsiya laboratoriyasi.**
- `snmpsim` konteyneri `:3001/metrics` da 14 ta simulyatsiya monitori beradi: ERP, sayt, pochta, DNS, VPN, NVR va boshqalar.
- Holatlar vaqtga qarab deterministik o'zgaradi: biri vaqti-vaqti bilan yiqiladi, biri texnik xizmatda, birining sertifikati 9 kunda tugaydi.
- Simulyatorni ro'yxatdan o'tkazish: `docker compose --profile tools run --rm seed-sim seed-sim --kuma-only`.
- Hammasi SIMULYATSIYA deb belgilanadi.

## 2. 3D: to'liq ekran, PNG va PDF

3D sahnaning o'ng pastki burchagida tugmalar paneli bor:

| Tugma | Natija |
|---|---|
| To'liq ekran | Overlay'lar saqlanadi, chiqish Esc bilan |
| PNG | Joriy ko'rinishning rasmi |
| PDF | A4 landshaft: tashkilot logotipi va nomi, bino va qavat, 3D rasm, holat statistikasi, muammoli qurilmalar ro'yxati (40 tagacha), SIMULYATSIYA belgisi |

- PDF serverda yaratiladi: `POST /api/floors/{id}/snapshot.pdf`, tanasi xom PNG.
- Brauzerdan faqat rasm olinadi, hujjatdagi barcha raqamlar bazadan o'qiladi.
- PNG tekshiriladi (format va o'lcham 16–8192 px). Har bir eksport audit jurnaliga yoziladi.
- Rasm olish: bitta kadr sinxron chiziladi (`advance`) va o'sha zahoti o'qiladi. Shu sababli doimiy `preserveDrawingBuffer` kerak emas.

## 3. Yengillashtirish

- 3D standart holatda **yengil** rejimda ochiladi. "Yuqori grafika" ixtiyoriy.
- Kadr faqat o'zgarish bo'lganda chiziladi. Yurish rejimi ham harakat bo'lganda chiziladi, turganda GPU ishlamaydi.
- Kamera harakatida piksel zichligi vaqtincha pasayadi (`AdaptiveDpr`, `regress`).
- Yuqori sifat yengillashtirildi: soya xaritasi 2048², AO 8 namuna, effektlar 1x piksel zichlikda.

| Sinov | Natija |
|---|---|
| Go: `kuma` (parser, alert qarori, noto'g'ri kalit, simulyator, URL, IP), `api` | ✅ |
| Vitest | ✅ 28/28 |
| API smoke | ✅ **114/114**: Kuma (9 ta), snapshot PDF (3 ta) |
| UI E2E | ✅ 4/4: PNG/PDF yuklab olish (`%PDF` sarlavhasi), Uptime Kuma sahifasi |
