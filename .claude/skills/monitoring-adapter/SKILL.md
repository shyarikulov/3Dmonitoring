---
name: monitoring-adapter
description: Go'da monitoring adapteri yoki workerini (SNMP, ICMP, SNMP Trap, Syslog, ONVIF, SIP, SMTP, REST, Windows/Linux agent, discovery) yozish yoki o'zgartirishda ishlat. Interfeys, concurrency, xatoga bardoshlilik, ma'lumot manbasi va credential qoidalarini belgilaydi.
---

# Monitoring adapterlari

## Yagona interfeys

```go
type Adapter interface {
    Name() string                      // "snmp", "icmp", "onvif", "sip", "smtp" ...
    Supports(d Device) bool
    Poll(ctx context.Context, d Device) (Result, error) // ctx har doim timeout bilan
}

type EventSource interface {           // trap, syslog, agent eventlari
    Run(ctx context.Context, out chan<- Event) error
}

type Result struct {
    DeviceID  string
    At        time.Time
    Source    DataSource // Real | Simulated | Unmonitored
    Metrics   []Metric
    Err       *PollError // timeout / auth / unreachable / protocol
}
```

Yangi qurilma turi yoki protokol faqat yangi adapterni registry'ga qo'shish orqali ulanadi. Yadro kodiga o'zgartirish kiritish shart bo'lmasligi kerak.

## Scheduler va worker pool
- Polling intervali qurilma turi va muhimligiga qarab belgilanadi va DB'da konfiguratsiya qilinadi. "Hamma narsani har soniyada poll qilish" taqiqlanadi.
- Jitter qo'llaniladi, shunda 3000 qurilma bir vaqtda poll qilinmaydi.
- Worker soni cheklangan, navbatlar bounded. Navbat to'lsa, poll o'tkazib yuboriladi va metrikaga yoziladi. Bloklanish bo'lmaydi.
- Har bir pollda `context.WithTimeout` ishlatiladi. Retry exponential backoff va jitter bilan bajariladi.
- Circuit breaker har bir qurilma uchun alohida ishlaydi. Javob bermayotgan qurilma boshqalarni sekinlashtirmaydi.
- Natijalar batch qilib yoziladi: TimescaleDB'ga `COPY` yoki multi-row insert. Holat o'zgarishlari Redis pub/sub orqali WebSocket'ga uzatiladi.
- Tezkor hodisalar trap, syslog va agent orqali keladi. Polling ularning zaxira mexanizmi hisoblanadi.

## Protokol eslatmalari
- **SNMP**: v3 (authPriv) afzal. Bulk walk ishlatiladi. Kerakli OIDlar: `ifOperStatus`, `ifAdminStatus`, `ifHCInOctets/OutOctets`, `ifInErrors`, BRIDGE-MIB/Q-BRIDGE (MAC jadvali), LLDP-MIB, CDP. Rozetka bandligi, kabel ulanganligi va port link holati alohida atributlar sifatida saqlanadi.
- **ICMP**: raw socket uchun konteynerga faqat `NET_RAW` capability beriladi. Privileged rejim ishlatilmaydi.
- **Trap/Syslog**: UDP qabul qiluvchilar alohida goroutine'da ishlaydi. Parse qilish xatosi qabul qiluvchini to'xtatmaydi. Rate limit qo'llaniladi.
- **ONVIF**: WS-Discovery orqali aniqlanadi. RTSP oqimi backend orqali uzatilmaydi, faqat mavjudligi tekshiriladi.
- **SIP**: registration holati SNMP'dan alohida adapterda tekshiriladi.
- **SMTP**: TCP, TLS sertifikat muddati, auth va test xabar tekshiriladi. SNMP bilan aralashtirilmaydi.
- **Discovery**: faqat administrator ruxsat bergan CIDR'lar skanerlanadi. Yangi qurilma "pending approval" holatiga tushadi. MAC va serial bo'yicha dublikat tekshiriladi. Joylashuv taxmin qilinmaydi.

## Xavfsizlik
- Credentiallar shifrlangan holda saqlanadi va faqat worker ichida ochiladi. Loglar, API javoblari va xato matnlarida ko'rinmaydi.
- Adapterlar faqat read-only ishlaydi. Yozuvchi operatsiyalar (SNMP SET, config) alohida, tasdiqlanadigan oqim orqali bajariladi.
- Discovery maqsadlari ruxsat etilgan diapazon bilan tekshiriladi (SSRF himoyasi).

## Testlar
- Unit: fake transport bilan timeout, retry va circuit breaker testlari.
- Integration: `snmpsim` va boshqa simulyator konteynerlariga qarshi. Test ma'lumoti `Source=Simulated` bilan belgilanadi.
- Worker'ning o'zi ham metrikalar chiqaradi: navbat uzunligi, poll latency, xatolar va o'tkazib yuborilgan polllar.
