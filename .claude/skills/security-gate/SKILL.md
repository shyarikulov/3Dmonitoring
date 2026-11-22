---
name: security-gate
description: Har bir feature, API endpoint, adapter yoki faza "tayyor" deb belgilanishidan oldin ishlat. Platformaning majburiy xavfsizlik talablari (MASTER_PROMPT §16) bo'yicha tekshiruv ro'yxati.
---

# Xavfsizlik tekshiruvi

Har bir punktni kod yoki test orqali tasdiqla. "Ehtimol bajarilgan" deb o'tkazib yuborish mumkin emas.

## Auth va kirish huquqi
- [ ] Yangi endpoint auth middleware'dan o'tadi. RBAC ruxsati aniq belgilangan (least privilege).
- [ ] Obyekt darajasidagi tekshiruv mavjud (IDOR yo'q).
- [ ] Sessiya cookie `HttpOnly`, `Secure` va `SameSite` bilan o'rnatiladi. Holat o'zgartiruvchi so'rovlarda CSRF himoyasi bor.
- [ ] WebSocket ulanishi auth qilinadi va Origin tekshiriladi. Obuna faqat ruxsat etilgan ma'lumotga beriladi.
- [ ] Login va API'da rate limit bor. MFA chetlab o'tilmaydi.

## Kiruvchi ma'lumot
- [ ] Barcha kiruvchi ma'lumot validatsiya qilinadi (tur, uzunlik, format: IP, MAC, CIDR).
- [ ] SQL faqat parametrlangan so'rovlar orqali bajariladi.
- [ ] Frontend'da `dangerouslySetInnerHTML` ishlatilmaydi (yoki sanitize qilinadi). Syslog va trap matnlari escape qilib ko'rsatiladi.
- [ ] Tashqi manzilga so'rov yuboradigan funksiyalar (discovery, REST adapter, SMTP test) ruxsat ro'yxati bilan cheklangan (SSRF).
- [ ] GLB va fayl yuklashda hajm, MIME va kengaytma tekshiriladi.

## Sirlar va loglar
- [ ] Credential, community string, token va parollar API javobida, frontend'da va loglarda ko'rinmaydi.
- [ ] Sirlar `.env` yoki Docker secrets orqali beriladi. Repoda faqat `.env.example` bo'ladi.
- [ ] Parollar argon2id yoki bcrypt bilan hash qilinadi.
- [ ] Muhim amallar audit logga yoziladi: login, ruxsatlar, qurilma o'zgarishlari, eksport.

## Infratuzilma
- [ ] Konteyner non-root user bilan ishlaydi, `read_only` fayl tizimi iloji boricha yoqiladi, capability'lar minimal (`cap_drop: [ALL]`).
- [ ] Faqat Nginx portlari tashqariga ochiladi. DB va Redis ichki tarmoqda qoladi.
- [ ] Image va dependency skaneri (trivy, `govulncheck`, `npm audit`) konteyner ichida o'tadi.
- [ ] Qurilmaga yozuvchi buyruq (SNMP SET, config) alohida ruxsat va tasdiqlash oqimi orqali yuboriladi.

## Natija
Tekshiruv natijasini `docs/STATUS.md` ga yoz: nima tekshirildi, qanday buyruq bilan va qanday natija chiqdi. Topilgan muammolarni yashirma.
