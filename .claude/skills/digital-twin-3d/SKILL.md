---
name: digital-twin-3d
description: 3D bino, qavat, xona, qurilma joylashuvi, 2D floor plan, topologiyaning 3D ko'rinishi yoki React Three Fiber / Three.js kodi ustida ishlashda ishlat. Minglab qurilmada yengil ishlash qoidalarini belgilaydi.
---

# 3D Digital Twin (React Three Fiber)

## Unumdorlik qoidalari (majburiy)
- Har bir qurilma uchun alohida `<mesh>` ishlatilmaydi. Har bir qurilma turi uchun bitta `InstancedMesh` ishlatiladi (Drei `<Instances>` yoki to'g'ridan-to'g'ri `instancedMesh`).
- Holat rangi `instanceColor` buffer orqali yangilanadi. Yangilanishdan keyin `needsUpdate` qo'yiladi va qayta render qilinmaydi.
- Holat yangilanishlari Zustand store'ga `subscribe` orqali tushadi va `useFrame` ichida yoki transient update sifatida qo'llanadi. 3000 qurilma bo'lsa ham React re-render bo'lmasligi kerak.
- Faqat joriy qavat render qilinadi. Boshqa qavatlar lazy load bo'ladi yoki soddalashtirilgan LOD ko'rinishida qoladi.
- LOD: uzoqda oddiy box yoki nuqta, yaqinda batafsil model (`<Detailed>`).
- Frustum culling yoqilgan bo'ladi. Instanced mesh uchun bounding sphere to'g'ri hisoblanadi.
- `frameloop="demand"`: o'zgarish yoki kamera harakati bo'lmasa, sahna qayta chizilmaydi.
- GLB/GLTF importida Draco yoki Meshopt siqish ishlatiladi. Decoder fayllari lokal saqlanadi (offline).
- Geometriya va materiallar qayta ishlatiladi va unmount bo'lganda `dispose` qilinadi.
- Picking uchun instance raycasting ishlatiladi (`instanceId`). Hover throttle qilinadi.

## Ma'lumot modeli
- Koordinatalar qavatga nisbatan metrda saqlanadi: `x`, `y`, `z`, `rotation`, `floor_id`, `room_id`.
- Koordinatasi yo'q qurilma 3D'da ko'rsatilmaydi. U "joylashtirilmagan" ro'yxatida turadi va admin uni drag-and-drop bilan joylashtiradi.
- 2D floor plan ham xuddi shu ma'lumotdan chiziladi (ortografik kamera yoki SVG/canvas). 2D va 3D o'rtasida almashganda tanlov va filtr saqlanadi.

## UI xulq-atvori
- Xona bosilganda kamera xonaga yaqinlashadi va xona infratuzilmasi paneli ochiladi.
- Qurilma bosilganda monitoring paneli ochiladi (real API orqali). Metrikaning manbasi (`real`, `simulated` yoki `unmonitored`) vizual ajratiladi.
- Holat ranglari dizayn tokenlaridan olinadi. Rangdan tashqari ikon yoki shakl ham ishlatiladi (accessibility).
- Kategoriya filtri instance'larni yashiradi (scale 0 yoki alohida buffer orqali). Mesh qayta yaratilmaydi.

## O'lchash
- `r3f-perf` yoki `stats` faqat dev rejimida ishlatiladi.
- Maqsad: 3000+ qurilmali qavatda o'rta darajadagi noutbukda kamida 50 FPS va 300 tadan kam draw call. Natija `docs/STATUS.md` ga yoziladi.
- E2E (Playwright konteynerida): sahna yuklanadi, qurilma bosilganda panel ochiladi, qavat almashadi.
