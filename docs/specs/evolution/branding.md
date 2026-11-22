# Tashkilot logotipi (brending)

Sana: 2026-11-22. Admin **Boshqaruv → Brending (logotip)** bo'limida tashkilot logotipini va nomini o'rnatadi. Ular sidebar'da va kirish sahifasida chiqadi.

## API

| Metod | Yo'l | Ruxsat | Ma'nosi |
|---|---|---|---|
| GET | `/api/branding` | ochiq | `{org_name, has_logo, effect, updated_at}`. Kirish sahifasi uni login'dan oldin o'qiydi |
| GET | `/api/branding/logo` | ochiq | Rasm, `Cache-Control: public, max-age=86400`. Klient `?v=<updated_at>` bilan keshni yangilaydi |
| PUT | `/api/branding` | admin | `{org_name ≤ 80, effect: shine \| glow \| none}` |
| POST | `/api/branding/logo` | admin | Xom bayt, ≤ 1 MB, PNG/JPEG/WebP (magic bytes bilan tekshiriladi) |
| DELETE | `/api/branding/logo` | admin | Standart belgiga qaytarish |

**Saqlash.** Logotip `branding` jadvalida (`004_branding.sql`) bitta qatorda `bytea` sifatida turadi. Sabablari:
- backup uni avtomatik o'z ichiga oladi;
- read-only konteynerlarga yoziladigan papka kerak bo'lmaydi.

Har bir o'zgarish audit jurnaliga yoziladi.

**Xavfsizlik.** SVG ataylab qabul qilinmaydi, chunki uning ichida skript bo'lishi mumkin. Bu unit test va smoke testda tekshiriladi.

## Ko'rinish (`components/BrandLogo.tsx`)

Logotip shisha ramkada ko'rsatiladi, effekti tanlanadi:
- **Yaltiroq (blesk):** logotip ustidan yorug'lik chizig'i o'tadi. Chiziq logotipning o'zi bilan maskalangan (CSS mask), shuning uchun shaffof fonli PNG'da faqat logotip shakli yaltiraydi. Ramkaning o'zida ham xira chiziq o'tadi.
- **Nur:** accent ranglarida yumshoq, pulsli `drop-shadow`.
- **Oddiy:** statik.

`prefers-reduced-motion` yoqilgan bo'lsa, animatsiya o'chadi.

Admin formada:
- qorong'i va yorug' fonda jonli oldindan ko'rish;
- uchta effektni yonma-yon solishtirish.

## Sinovlar

| Sinov | Natija |
|---|---|
| Go unit `TestSniffLogo` (PNG/JPEG/WebP qabul qilinadi; SVG, HTML va WAV rad etiladi) | ✅ |
| API smoke (8 tekshiruv): ochiq o'qish, anonim yuklash rad etiladi, SVG rad etiladi, PNG yuklanadi, bayt mos, nosniff, noto'g'ri effekt 400, nom va effekt saqlanadi, o'chirish. Test oxirida avvalgi holat tiklanadi | ✅ |
| UI (`glass.spec` → branding): yuklash, sidebar'da nom va effekt, login sahifasida (kirilmagan holda) logotip | ✅ Skrinshotlar `e2e/screens/glass/branding-*.png` |
