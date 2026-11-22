---
name: load-test
description: Unumdorlik, yuklama, stress yoki recovery testlarini (3000+ virtual qurilma, 500 concurrent UI user, WebSocket latency) tayyorlash, ishga tushirish va hisobot qilishda ishlat.
---

# Yuklama testlari

Unumdorlik bo'yicha har bir da'vo o'lchov bilan tasdiqlanadi. Taxminiy raqamlar yozilmaydi.

## Muhit (hammasi Docker ichida)
- `snmpsim` konteyneri 3000+ virtual SNMP agent beradi (har xil turdagi switch, printer va UPS profillari). Bir nechta konteyner yoki IP alias ishlatiladi.
- ICMP uchun alohida docker tarmog'ida yengil "responder" konteynerlar yoki simulyator ishlatiladi.
- Trap va syslog generatori soniyasiga N ta hodisa yuboradi.
- `k6` konteyneri REST va WebSocket uchun 500 virtual user simulyatsiya qiladi.
- Barcha simulyatsiya ma'lumoti `Source=Simulated` bilan belgilanadi va real ma'lumot bilan aralashtirilmaydi.

## O'lchanadigan ko'rsatkichlar
| Ko'rsatkich | Manba |
|---|---|
| Poll intervali va kechikishi, o'tkazib yuborilgan polllar | worker metrikalari |
| Event rate (trap va syslog/s) | receiver metrikalari |
| Hodisadan UI'gacha latency (maqsad 2 soniyadan kam) | WebSocket'da timestamp farqi |
| Servislar bo'yicha CPU va RAM | `docker stats` |
| DB: insert rate, so'rov latency, hajm | `pg_stat_statements`, Timescale |
| Tarmoq bandwidth | `docker stats` yoki cAdvisor |
| API p50/p95/p99 | k6 |

## Ssenariylar
1. **Baseline**: 3000 qurilma, odatiy intervallar, 30 daqiqa.
2. **Scale**: 10 000 qurilma (arxitektura chegarasini aniqlash uchun).
3. **Stress**: trap bo'roni (masalan, 1 000/s), 500 UI user, ommaviy offline (30% qurilma javob bermaydi). Circuit breaker va bounded queue ishlashini tekshir.
4. **Recovery**: Postgres, Redis yoki worker konteyneri qayta ishga tushiriladi. Ma'lumot yo'qolmasligi va avtomatik tiklanish tekshiriladi.

## Hisobot
`docs/performance/<sana>-<ssenariy>.md`:
- apparat konfiguratsiyasi (CPU, RAM, Docker Desktop resurs limitlari, WSL2);
- commit hash, konfiguratsiya va qurilmalar soni;
- jadval: ko'rsatkich, maqsad, o'lchangan qiymat, o'tdi yoki o'tmadi;
- topilgan to'siqlar va keyingi qadamlar.
Maqsadga yetilmagan bo'lsa, buni ochiq yoz.
