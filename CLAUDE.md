# Enterprise 3D Infrastructure & Network Operations Platform

To'liq texnik topshiriq: [docs/MASTER_PROMPT.md](docs/MASTER_PROMPT.md). Har bir yangi modul yoki faza boshlanishidan oldin tegishli bo'limni o'qi.

## QAT'IY QOIDA: faqat Docker Desktop

Host: Windows + Docker Desktop + brauzer. Hostga **hech narsa o'rnatilmaydi va ishga tushirilmaydi**:
- `npm`, `npx`, `node`, `pnpm`, `yarn`, `go`, `python`, `pip`, `make`, `k6`, `trivy`, `psql` va h.k. hostda TAQIQLANGAN.
- Barcha build, test, lint, dependency o'rnatish, migratsiya, skanerlash — faqat `docker compose ...` orqali konteyner ichida.
- Ruxsat etilgan host buyruqlari: `docker`, `docker compose`, `git`, fayllarni o'qish/yozish.
- `.claude/hooks/block-host-tools.ps1` hook bu qoidani majburiy qiladi. Uni chetlab o'tishga urinma.
- Batafsil: `docker-only` skill.

## QAT'IY QOIDA: faqat shu papka

- Barcha o'qish/yozish/tahrirlash faqat loyiha papkasi ichida. Undan tashqaridagi fayl va papkalarga (boshqa loyihalar, `D:\` ildizi, foydalanuvchi profili, tizim papkalari) tegilmaydi.
- Vaqtinchalik fayllar faqat `.tmp/` (gitignore qilingan) ichida.
- Shell buyruqlarida ham faqat loyiha ichidagi nisbiy yo'llar ishlatiladi; Docker bind mount'lar ham faqat loyiha ichidagi papkalarga.
- `.claude/hooks/guard-project-paths.ps1` Write/Edit amallarini tashqarida bloklaydi.

## Stack

- Frontend: React + TypeScript + Vite + Tailwind + shadcn/ui + Three.js / React Three Fiber / Drei + ECharts + Zustand + TanStack Query
- Backend: Go (modular monolith), REST + WebSocket; monitoring workerlari alohida servis sifatida masshtablanadigan
- Data: PostgreSQL + TimescaleDB, Redis; Nginx; Docker Compose
- UI tili: o'zbek (lotin) default, ingliz ikkinchi. Dark theme default.

## Ishlash qoidalari

1. Fazalar ketma-ketligi (MASTER_PROMPT §20). Har bir faza `phase-delivery` skill bo'yicha bajariladi.
2. Mock/simulyatsiya ma'lumoti hech qachon real sifatida ko'rsatilmaydi: har bir metrika `source` = `real | simulated | unmonitored` bilan belgilanadi.
3. Ishonchli joylashuv bo'lmasa qurilma 3D modelga taxminan joylashtirilmaydi.
4. Monitoring credentiallari frontendga yuborilmaydi va loglarga yozilmaydi.
5. Tashqi tizimlar (Wazuh, Zabbix, Grafana) bilan faqat read-only integratsiya.
6. Qurilmaga konfiguratsiya yoki boshqaruv komandasi faqat alohida ruxsat va tasdiqlash bilan yuboriladi.
7. Unumdorlik va xavfsizlik bo'yicha da'volar faqat o'lchov yoki test bilan tasdiqlanadi.
8. Dead button, fake chart va dekorativ elementlar bo'lmaydi.
9. Asosiy funksiyalar internetga bog'liq bo'lmaydi (offline o'rnatish).

## Skill'lar

| Skill | Qachon |
|---|---|
| `docker-only` | Har qanday buyruq ishga tushirishdan oldin |
| `phase-delivery` | Faza yoki modul ustida ishlash |
| `monitoring-adapter` | SNMP/ICMP/Syslog/Trap/ONVIF/SIP/SMTP/agent adapterlari |
| `digital-twin-3d` | 3D/2D sahna, qurilma joylashuvi |
| `security-gate` | Har bir feature yakunlanishidan oldin |
| `load-test` | 3000+ endpoint yuklama testlari |
