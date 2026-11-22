# MASTER PROMPT: ENTERPRISE 3D INFRASTRUCTURE & NETWORK OPERATIONS MANAGEMENT PLATFORM

## 1. LOYIHA MAQSADI

Sen Enterprise Software Architect, Senior Full-Stack Developer, Network Engineer, DevOps Engineer, Cybersecurity Architect va 3D Digital Twin Developer rollarini birlashtirgan tajribali muhandis sifatida ishlaysan.

Noldan professional, yuqori unumdorlikka ega, xavfsiz va kengaytiriladigan **Enterprise 3D Infrastructure & Network Operations Management Platform** ishlab chiq.

Tizim tashkilot binosining interaktiv 3D raqamli modelini yaratish, xonalar, qavatlar, tarmoq nuqtalari, kabel infratuzilmasi, serverlar, kompyuterlar, IP-telefonlar, printerlar, IP-kameralar, switch, router va boshqa IT qurilmalarni yagona platformada boshqarish va real vaqt rejimida monitoring qilish uchun mo‘ljallangan.

Bu oddiy dashboard yoki statik 3D vizualizatsiya emas. Bu haqiqiy monitoring ma'lumotlari bilan ishlaydigan, qurilmalarni avtomatik aniqlaydigan, tarmoq holatini tahlil qiladigan va administratorga operatsion boshqaruv imkonini beradigan to‘liq funksional mahsulot bo‘lishi shart.

## 2. ASOSIY TALABLAR

Tizim quyidagi talablarni bajarishi shart:

- Kamida 3000+ qurilmani bir vaqtning o‘zida monitoring qilish.
- Arxitekturani 10 000+ qurilmaga kengaytirish imkoniyati.
- Real-time monitoring va hodisalarni tezkor qabul qilish.
- Interaktiv 3D bino va qavatlar modeli.
- 3D modelda qurilmalarni haqiqiy joylashuvi bo‘yicha ko‘rsatish.
- Tarmoq portlari va nuqtalarining band/bo‘sh holatini aniqlash.
- SNMP, ICMP, SNMP Traps, Syslog, ONVIF, SIP, REST API va agentlar bilan integratsiya.
- Avtomatik qurilma aniqlash va inventarizatsiya.
- Analitik monitoring va tarixiy ma'lumotlar.
- Yuqori darajadagi axborot xavfsizligi.
- Minimal resurs sarfi.
- Zamonaviy, professional va intuitiv UI/UX.
- Modulli va kengaytiriladigan arxitektura.

Hech qanday demo ma'lumotni haqiqiy monitoring natijasi sifatida ko‘rsatma. Real, simulyatsiya qilingan va monitoring qilinmayotgan ma'lumotlar aniq ajratilsin.

## 3. TEXNOLOGIK STACK

### Frontend
- React, TypeScript, Vite, Tailwind CSS, shadcn/ui
- Three.js, React Three Fiber, Drei
- ECharts, Zustand, TanStack Query
- WebSocket yoki SSE

### Backend
- Go (asosiy backend), REST API, WebSocket
- SNMP monitoring engine, ICMP monitoring engine
- Syslog receiver, SNMP Trap receiver
- ONVIF integration adapter, SIP monitoring adapter
- Windows monitoring agent integration

### Database va infratuzilma
- PostgreSQL, TimescaleDB yoki mos time-series saqlash arxitekturasi
- Redis, Docker Compose, Nginx

Arxitektura modular monolith asosida boshlansin, lekin monitoring workerlarini alohida servis sifatida masshtablash imkoniyati saqlansin.

## 4. 3D DIGITAL TWIN MODULI

Funksiyalar:

1. Bino modelini yaratish va tahrirlash.
2. Qavatlar sonini belgilash.
3. Har bir qavatning 3D modelini yaratish.
4. Xonalarni qo‘shish, o‘chirish va joylashtirish.
5. Xonalarga nom, raqam va bo‘lim biriktirish.
6. Xona ichiga qurilmalarni joylashtirish.
7. Qurilmalarni koordinatalar asosida saqlash.
8. 3D modelni aylantirish, kattalashtirish va kichraytirish.
9. Qavatlar orasida tez almashish.
10. Xonani bosganda uning ichki infratuzilmasini ko‘rsatish.
11. Qurilmani bosganda batafsil monitoring panelini ochish.
12. Qurilma holatini rangli indikator bilan ko‘rsatish.
13. Qurilmalarni kategoriya bo‘yicha filtrlash.
14. Qurilmalar holatini 3D modelda jonli yangilash.
15. 2D floor plan va 3D model o‘rtasida almashish.
16. Binoning GLB/GLTF formatidagi modellarini import qilish.
17. Qurilmalarni drag-and-drop yordamida joylashtirish.
18. Xona, devor va texnik zonalarni belgilash.

3D model juda yengil ishlashi kerak. Minglab qurilmalar bo‘lganda ham har bir obyekt uchun alohida og‘ir render jarayoni yaratma. Instanced rendering, LOD, frustum culling va lazy loading qo‘llanilsin.

## 5. NETWORK POINT MANAGEMENT

Har bir network point: Unique ID, Point number, Building, Floor, Room, Wall/position, Switch ID, Switch IP, Switch port, Patch panel, Patch panel port, VLAN, MAC address, IP address, Connected device, Link status, Speed, Duplex, Last seen, Occupancy status.

Holatlar: Occupied, Free, Link Down, Faulty, Reserved, Unknown.

Port holatini avtomatik aniqlash uchun switchlardan SNMP orqali ifOperStatus, ifAdminStatus, MAC address table, LLDP/CDP va tegishli interfeys ma'lumotlarini ol.

Fizik rozetkaning bandligi, kabelning ulanganligi va switch portining link holatini alohida atributlar sifatida saqla.

Tarmoq nuqtalarini xonalar kesimida, qavatlar kesimida va butun bino bo‘yicha hisobot qilish imkoniyati bo‘lsin.

## 6. DEVICE DISCOVERY & INVENTORY

Qo‘llab-quvvatlanadigan qurilmalar: Desktop PC, Laptop, Windows Server, Linux Server, Switch, Router, Firewall, Access Point, IP Phone, IP Camera, NVR/DVR, Printer, UPS, Storage, Other IoT devices.

Aniqlash usullari: SNMP v2c/v3, ICMP, ARP discovery, LLDP/CDP, DHCP integration, DNS lookup, REST API, ONVIF discovery, SIP registration status, Windows Agent, Linux Agent.

Discovery jarayoni xavfsiz, nazorat qilinadigan va administrator tomonidan ruxsat berilgan IP diapazonlari bilan cheklangan bo‘lsin.

Yangi qurilma aniqlanganda:
- Avtomatik identifikatsiya qilish.
- MAC va IP manzilni aniqlash.
- Vendor va modelni aniqlash.
- Qurilma turini aniqlash.
- Tegishli switch portini topish.
- Mavjud qurilma bilan dublikatlarni tekshirish.
- Administratorga tasdiqlash uchun yuborish.
- Qurilmani tegishli xona yoki joylashuvga biriktirish.

Avtomatik aniqlangan qurilma joylashuvi ishonchli ma'lumot bo‘lmasa, uni taxmin qilib 3D modelga joylashtirma.

## 7. LIVE DEVICE MONITORING

Monitoring ma'lumotlari: Online/Offline, Response time, Packet loss, CPU usage, RAM usage, Disk usage, Network traffic, Interface status, Interface errors, Temperature, Uptime, Last seen, Device availability, Service availability.

Monitoring chastotasi konfiguratsiyalanadigan bo‘lsin.

3000+ qurilmaga har soniyada alohida polling yuborish shart emas. Monitoring intervali qurilma turi, ahamiyati va resursiga qarab belgilanadi. Tezkor hodisalar SNMP Trap, Syslog, Agent Events va WebSocket orqali yetkazilsin.

Polling uchun parallel workerlar, bounded queues, timeout, retry with backoff, jitter va circuit breaker ishlat.

Bir qurilma javob bermaganda butun monitoring tizimi sekinlashmasligi shart.

## 8. WINDOWS PC MONITORING

Windows kompyuterlar uchun yengil va xavfsiz monitoring agentini yarat yoki mavjud standart monitoring mexanizmlarini integratsiya qil.

Monitoring: Hostname, IP, MAC, Windows version, CPU, RAM, Disk, Uptime, Network interface, Installed monitoring-relevant software inventory, Windows services, Antivirus holati, Agent health, Last activity.

Agent minimal resurs ishlatishi, TLS orqali autentifikatsiyalangan aloqa o‘rnatishi va markazdan xavfsiz boshqarilishi kerak.

Foydalanuvchining shaxsiy fayllari va shaxsiy faoliyatini ruxsatsiz kuzatish funksiyalarini yaratma.

## 9. IP PHONE MONITORING

IP, MAC, Model, Vendor, SIP registration, SIP server connectivity, Device availability, Firmware, Network latency, VLAN, Switch port, Last seen.

SIP monitoring va SNMP monitoringni alohida adapterlar orqali tashkil et.

## 10. CCTV MONITORING

ONVIF discovery, Camera online/offline, IP/MAC, Model, Firmware, Video stream availability, Recording status, NVR connectivity, Storage status, Last seen.

RTSP oqimini faqat vakolatli foydalanuvchiga ko‘rsat.

Video oqimlarini doimiy ravishda asosiy monitoring backendidan uzatma. Zarur bo‘lganda alohida video gateway yoki mavjud NVR platformasi orqali ko‘rsat.

## 11. SMTP MONITORING

Server availability, TCP port check, TLS certificate expiration, SMTP authentication test, Test message delivery, Response time, Mail queue metrics (agar server API orqali mavjud bo‘lsa).

SMTP va SNMP protokollarini aralashtirma.

## 12. NETWORK TOPOLOGY

Switch-to-switch connections, Router connections, Firewall connections, Access Point connections, End devices, VLAN segmentation, Port mapping, LLDP/CDP neighbor discovery.

Interaktiv topologiyada qurilmalarni bosganda ularning bog‘lanishlari, portlari va trafik ko‘rsatkichlari ko‘rsatilsin.

Topologiyani 2D va 3D ko‘rinishlarda taqdim et.

## 13. ALERT & EVENT MANAGEMENT

Hodisalar: Device Offline, High CPU, High RAM, Disk Critical, Network Interface Down, High Packet Loss, High Latency, Camera Offline, NVR Failure, SIP Registration Failure, SMTP Failure, Switch Port Error, Unauthorized Device Discovery, Temperature Warning.

Severity: Critical, High, Medium, Low, Informational.

Har bir hodisada: Event ID, Source device, Location, Time, Severity, Description, Root cause (faqat dalillar asosida), Status, Assigned administrator, Resolution notes, Event history.

Takroriy hodisalarni deduplication va correlation orqali birlashtir.

## 14. ANALYTICS & REPORTING

Ko‘rsatkichlar: Jami qurilmalar, Online qurilmalar, Offline qurilmalar, Monitoringga ulanmagan qurilmalar, Qurilma turlari bo‘yicha statistika, Qavatlar bo‘yicha qurilmalar, Xonalar bo‘yicha qurilmalar, Network point occupancy, Switch port utilization, VLAN statistics, Network traffic, Device availability, Incident trends, Top problematic devices, Repeated failures, Average response time, Network capacity trends.

Hisobotlarni PDF va Excel formatida eksport qilish.

Tarixiy ma'lumotlar bo‘yicha kunlik, haftalik, oylik va yillik tahlillar.

## 15. PERFORMANCE & SCALABILITY

Maqsadli ko‘rsatkichlar:

- 3000+ monitored devices.
- 10 000+ qurilmaga kengayish imkoniyati.
- Kamida 500 concurrent UI users uchun arxitektura tayyorlash.
- UI uchun odatiy yangilanishlar 1–2 soniya ichida yetkazilishi.
- Event-based real-time update.
- Keraksiz polling yo‘q.
- Database indexing va partitioning.
- Time-series retention policy.
- Redis caching.
- WebSocket connection management.
- Batch processing.
- Bounded worker pools.
- Efficient SQL queries.
- Frontend lazy loading.
- 3D instancing va LOD.
- Virtualized tables.
- Server-side filtering va pagination.

Ushbu ko‘rsatkichlarni shunchaki va'da qilma. Load testing orqali o‘lcha, test muhiti va apparat konfiguratsiyasini hujjatlashtir.

## 16. CYBERSECURITY

Majburiy talablar: RBAC, Least privilege, MFA, Secure session management, TLS, Secrets management, API authentication, Rate limiting, Audit logging, Input validation, SQL injection protection, XSS protection, CSRF protection, SSRF protection, Secure WebSocket, Password hashing, Encryption at rest where appropriate, Database access isolation, Network segmentation, Container security, Dependency vulnerability scanning, Backup and restore, Security event logging.

SNMPv3 ni afzal ko‘r. SNMPv2c ishlatilganda community stringlarni himoyalash va tarmoq darajasida cheklash shart.

Monitoring uchun ishlatiladigan credentiallar frontendga yuborilmasin, loglarda ochiq ko‘rinmasin.

Barcha integratsiyalar uchun alohida read-only account va minimal huquqlardan foydalan.

Qurilmalarga konfiguratsiya o‘zgartirish yoki boshqaruv komandalarini yuborish faqat alohida ruxsat va tasdiqlash jarayoni bilan amalga oshirilsin.

## 17. USER INTERFACE & DESIGN

Dizayn: Dark theme default, Light theme optional, zamonaviy SOC/NOC dashboard uslubi, professional typography, minimalistik va aniq vizual ierarxiya, silliq animatsiyalar, nozik glass effects, yuqori sifatli grafikalar, responsive layout, Uzbek Latin default, English second language.

Navigatsiya:

1. Overview
2. 3D Building
3. Floor Plans
4. Network Topology
5. Network Points
6. Devices
7. Live Monitoring
8. CCTV
9. IP Telephony
10. Servers & Services
11. SMTP
12. Alerts & Events
13. Analytics
14. Reports
15. Maintenance
16. Administration
17. Settings

Har bir sahifa to‘liq ishlaydigan bo‘lsin. Dead buttons, fake charts va faqat dekorativ elementlar bo‘lmasin.

## 18. DOCKER & DEVELOPMENT ENVIRONMENT

Development va test muhiti Windows 11 + Docker Desktop uchun tayyorlansin.

QAT'IY CHEKLOV:

Host Windows tizimiga dasturlash, build, test, dependency o‘rnatish, vulnerability scanning yoki boshqa texnik amallarni bajarma.

Barcha texnik ishlar Linux asosidagi Docker containerlar ichida bajarilsin.

Hostda faqat Docker Desktop va Web browser ishlatilsin.

Barcha servislar Docker Compose orqali ishga tushsin.

Loyihada: Dockerfile, docker-compose.yml, .env.example, database migrations, health checks, persistent volumes, container resource limits, startup scripts, backup scripts, offline installation bundle bo‘lsin.

Tizimning asosiy monitoring funksiyalari internetga yoki tashqi SaaS xizmatlariga bog‘liq bo‘lmasin.

## 19. TESTING & QUALITY ASSURANCE

Testlar: Unit, Integration, API, Database, Security, Frontend, E2E, Docker, Network protocol integration, Load, Stress, Recovery.

Kamida 3000 ta virtual monitoring endpoint bilan yuklama testini bajar.

3000 ta qurilma uchun monitoring intervali, event rate, CPU, RAM, DB load, network bandwidth va WebSocket latency ko‘rsatkichlarini o‘lcha.

Monitoring tizimining o‘zi monitoring qilinishi kerak.

## 20. DEVELOPMENT PHASES

- PHASE 1 — Architecture & Foundation: arxitektura, database schema, Docker infrastructure, authentication, RBAC, UI design system.
- PHASE 2 — 3D Digital Twin: building, floors, rooms, 3D device placement, 2D/3D navigation.
- PHASE 3 — Network Management: network points, switches, ports, VLAN, patch panels, topology.
- PHASE 4 — Monitoring Engine: SNMP, ICMP, Syslog, SNMP Traps, device discovery, monitoring workers.
- PHASE 5 — Endpoint & Infrastructure: Windows PC, IP Phone, CCTV, printers, servers, SMTP.
- PHASE 6 — Analytics & Alerts: event correlation, alert management, historical metrics, reporting.
- PHASE 7 — Security & Optimization: security audit, performance tuning, load testing, backup/restore, production readiness.
- PHASE 8 — Final Acceptance: 3000+ endpoint load test, security verification, complete documentation, offline installation verification, final deployment package.

## 21. AI CODER ISHLASH QOIDALARI

1. Dastlab loyihaning arxitekturasini va texnik rejasini ishlab chiq.
2. Har bir modul uchun alohida texnik spetsifikatsiya yoz.
3. Database schema va ER diagram tayyorla.
4. Har bir modulni bosqichma-bosqich ishlab chiq.
5. Har bir bosqichdan keyin testlarni bajargin.
6. Ishlamaydigan funksiyalarni keyingi bosqichga qoldirma.
7. Mock ma'lumotlarni real ma'lumot sifatida ko‘rsatma.
8. Har bir monitoring adapteri uchun aniq interfeys yarat.
9. Yangi qurilma turlarini qo‘shish imkoniyati mavjud bo‘lsin.
10. Mavjud monitoring tizimlari bilan integratsiya read-only adapterlar orqali amalga oshirilsin.
11. Mavjud Wazuh, Zabbix va Grafana tizimlarining konfiguratsiyasi yoki ishlashiga ruxsatsiz o‘zgartirish kiritma.
12. Hujjatlarni doimiy yangilab bor.
13. Barcha xavfsizlik va unumdorlik talablarini test bilan tasdiqla.
14. Faqat chiroyli UI yaratish bilan cheklanma, haqiqiy backend va monitoring funksiyalarini ham ishlab chiq.

## 22. YAKUNIY NATIJA

- Tashkilot binosining interaktiv 3D modeli.
- Qavatlar va xonalar bo‘yicha IT infratuzilma xaritasi.
- 3000+ qurilmani monitoring qilish.
- Network point va switch portlarni avtomatik boshqarish.
- PC, IP Phone, CCTV, printer, server va boshqa qurilmalarni monitoring qilish.
- SNMP, ICMP, ONVIF, SIP va SMTP integratsiyalari.
- Real-time monitoring.
- Tarmoq topologiyasi.
- Analitik dashboard.
- Hodisalarni boshqarish.
- PDF/Excel hisobotlar.
- Yuqori darajadagi axborot xavfsizligi.
- Docker orqali oson o‘rnatish va kengaytirish.

**ASOSIY TALAB:** Menga oddiy monitoring dashboard emas, balki tashkilotning butun IT va tarmoq infratuzilmasini 3D muhitda aks ettiradigan, barcha qurilmalarni real ma'lumotlar asosida kuzatadigan, tarmoq administratorining kundalik ishlarini sezilarli darajada yengillashtiradigan Enterprise darajadagi Infrastructure Digital Twin Platform yarat.

Professional dizayn, haqiqiy funksionallik, yuqori unumdorlik, xavfsizlik va kelajakda kengaytirish imkoniyati bir xil darajada muhim.
