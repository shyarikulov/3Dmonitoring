---
name: phase-delivery
description: Platformaning fazasi yoki modulini (Architecture, 3D Digital Twin, Network Management, Monitoring Engine, Endpoints, Analytics/Alerts, Security/Optimization, Final Acceptance) ishlab chiqishda ishlat. Spec → kod → test → hujjat → qabul tartibini belgilaydi.
---

# Faza / modulni yetkazib berish

Manba: `docs/MASTER_PROMPT.md` (§20 fazalar, §21 AI coder qoidalari).

## 1. Tayyorgarlik
- MASTER_PROMPT'dan tegishli bo'limlarni o'qi.
- `docs/STATUS.md` ni o'qi: qaysi fazalar tugagan va qaysi funksiyalar ochiq qolgan.
- Kattaroq ishda avval plan mode'da reja tuz.

## 2. Spetsifikatsiya (koddan oldin)
`docs/specs/<module>.md` faylini yarat:
- maqsad va MASTER_PROMPT bo'limiga havola;
- domen modeli, DB jadvallari va indekslar (ER diagram `docs/architecture/er.md` da Mermaid ko'rinishida);
- API endpointlar (OpenAPI `api/openapi.yaml`), WebSocket event turlari;
- qabul mezonlari: har biri tekshiriladigan bo'lishi kerak;
- xavfsizlik va unumdorlik talablari.

## 3. Amalga oshirish
- Backend: `internal/<module>/` (domain, repository, service, http handler). Modullar bir-biriga faqat interfeys orqali bog'lanadi.
- DB o'zgarishlari faqat versiyalangan migratsiya orqali kiritiladi (up va down).
- Frontend: `src/features/<module>/`. Server state TanStack Query'da, UI state Zustand'da. Jadvallar virtualizatsiya qilinadi, filtr va pagination server tomonida bajariladi.
- i18n: har bir matn `uz` va `en` kalitlarida bo'ladi. Hardcode qilingan matn ishlatilmaydi.
- Har bir tugma va grafik real API'ga ulangan bo'ladi. Ma'lumot yo'q bo'lsa, aniq empty yoki "monitoring qilinmayapti" holati ko'rsatiladi.

## 4. Tekshirish (faqat Docker ichida, `docker-only` skill)
- Unit va integration testlar, API testlari, frontend testlari.
- Linter va typecheck.
- `security-gate` skill checklisti.
- UI o'zgargan bo'lsa, stackni ishga tushirib sahifani brauzerda tekshir.

## 5. Yakunlash
- `docs/STATUS.md` ni yangila: nima tayyor bo'ldi, qanday tekshirildi (buyruq va natija) va qanday cheklovlar qoldi.
- Ishlamaydigan funksiya "tayyor" deb belgilanmaydi. Ochiq ishlar ro'yxatda aniq ko'rsatiladi.
- Foydalanuvchiga hisobot ber: o'tgan va o'tmagan testlar, o'lchangan raqamlar.

## Faza qabul mezonlari (qisqa)
| Faza | Asosiy tekshiruv |
|---|---|
| 1 | `docker compose up` toza ishga tushadi, auth + RBAC + MFA testlari o'tadi |
| 2 | Bino/qavat/xona CRUD, 3D/2D almashinuvi, joylashuv saqlanadi |
| 3 | Network point holatlari snmpsim'dagi switch ma'lumotidan aniqlanadi |
| 4 | Worker pool timeout/backoff/circuit breaker testlari, trap va syslog qabul qilinadi |
| 5 | Har bir adapter (agent, SIP, ONVIF, SMTP) uchun integration test |
| 6 | Dedup va correlation testlari, PDF/Excel eksport |
| 7 | Trivy toza, backup/restore sinovi, load test hisoboti |
| 8 | 3000+ endpoint hisoboti, offline o'rnatish toza mashinada tekshirilgan |
