# Zavodning real ko'rinishli 3D egizagi va yurish rejimi

Sana: 2026-11-22. Barcha 3D elementlar reja ma'lumotidan (zonalar + reja elementlari) quriladi. Rejada yo'q narsa sahnaga qo'shilmaydi. Real zavod Reja muharririda chizilsa, u ham xuddi shunday ko'rinadi.

## Reja: yangi element turlari (migratsiya `003_factory_access.sql`, qo'shimcha)

| Tur | Ma'nosi | 3D ko'rinishi |
|---|---|---|
| `dock_in` | Yuk qabul qilish darvozasi | Sariq rama, yarim ochiq roletli darvoza, moviy belgi. Ichkarida sariq-qora yuk tushirish maydoni, tashqarida leveler, bamperlar va beton maydon |
| `dock_out` | Yuk jo'natish darvozasi | Xuddi shunday, belgi binafsha rangda |
| `entrance` | Kirish | Shisha ikki tabaqali eshik, soyabon, gilamcha |
| `exit` | Favqulodda chiqish | Kulrang eshik, "panik" dastagi, yashil belgi va yashil pol chizig'i |
| `stairs` | Zinapoya | `h > 0` bo'lsa qadamlar va sariq panjara. `h = 0` bo'lsa (yuqori qavat) teshik atrofida to'siq |

Ularning hammasi Reja muharriri asboblar panelida bor. API noma'lum turni rad etadi (400), bu smoke test bilan tekshirilgan.

## Simulyatsiya zavodi (`snmpsim/factory_layout.go`)

- Tashqi devorda haqiqiy ochiqliklar bor:
  - xom ashyo omboriga 4 ta yuk qabul darvozasi (g'arb tomonda);
  - yuklash rampasida 4 ta yuk jo'natish darvozasi (sharqda);
  - 2 ta kirish: asosiy va xodimlar uchun;
  - 5 ta favqulodda chiqish.
- Darvozalar yonidagi 8 m maydon yuk tushirish uchun bo'sh qoldirildi, stellajlar undan keyin boshlanadi.
- Har bir uskunaning nomi bor: Mikser, Shakllantirish, Pech, Sovutish tunneli, Qadoqlash mashinasi, Tarozi, Etiketka va boshqalar. O'lchami turiga mos.
- 2-qavatga zinapoya qo'shildi.
- Go testlari:
  - devordagi ochiqliklar yig'indisi va devor uzunligi perimetrga teng;
  - darvozalar bir-birining ustiga chiqmaydi;
  - har bir uskunaning nomi bor va u sex ichida joylashgan.

## 3D sahna (`scene/factoryModels.ts`, `scene/walk.ts`)

**Zonalar va qurilish elementlari:**
- Har bir zona turi o'z poli bilan: epoksi, beton, kafel va hokazo.
- Devorlar qattiq, pastida plintus. Ustunlarda sariq-qora himoya halqasi.
- Ichki eshiklar tepasida devor bor, ostonasida sariq chiziq.

**Ishlab chiqarish:**
- Konveyer: lenta, yon relslar, har 2 m da oyoq, uchlarida barabanlar. Ikki yonida sariq yo'lak chiziqlari.
- Uskunalar nomiga qarab modellanadi: mikser (tank, motor), pech (mo'rilar, boshqaruv shkafi), sovutish tunneli, qadoqlash mashinasi (to'siq ramasi, ekran), tarozi, etiketka, quyish mashinasi.
- Stellajlar: ko'k ustunlar, to'q sariq to'sinlar, palletlar va yuklar. Yuk joylashuvi deterministik.

**Qurilmalar** real o'lchamda:

| Qurilma | Model |
|---|---|
| Kamera (6 m) | Kronshteynli bullet kamera |
| Kamera (≤3.5 m) | Dome kamera |
| Wi-Fi | Shipdagi disk |
| Kompyuter | Ish joyi: stol, monitor, tizim bloki, klaviatura |
| Printer | MFP |
| Switch, router | Tarmoq shkafi |
| Serverlar | 42U rack |

Holat LED'da va qurilma ustidagi belgida ko'rinadi (rangi jonli yangilanadi). Uzoqdan ko'rganda kichik qurilmalar "Belgilar o'lchami" bo'yicha kattalashtiriladi, mebel o'lchamidagilar esa yo'q.

**Yorug'lik:** RoomEnvironment lokal yaratiladi, internetdan HDR yuklanmaydi.

## Yurish rejimi ("Ichkariga kirish")

- **Boshlanish nuqtasi:** asosiy kirish ichkarisi, nigoh binoga qarab. Zona tanlangan bo'lsa, o'sha zonaning o'rtasi.
- **Boshqaruv:** W A S D yoki strelkalar bilan yurish, Shift bilan tez yurish. Sichqonchani bosib surib atrofga qaraladi, Q/E bilan buriladi, Esc bilan chiqiladi.
- **To'siqlar:** devor, uskuna, konveyer, stellaj, ustun va bino chegarasi o'tkazmaydi. To'siqqa urilganda uning bo'ylab sirpanib o'tiladi. Eshik va darvozalardan o'tish mumkin.
- **Ko'rinish:** devorlar to'liq balandlikda, ship, fermalar, LED yoritgichlar, tuman.
- **HUD:** hozir qaysi zonada ekanini ko'rsatadi. Qurilmani bosish mumkin: monitoring paneli ochiladi, sichqonchani surish bosish deb hisoblanmaydi.

## 2-bosqich: professional render (yangi dependency qo'shilmagan, faqat three.js'ning o'zi)

- **Materiallar** (`scene/materials.ts`). GPU'da dunyo koordinatalarida protsedural tafsilot hisoblanadi: tekstura fayli va UV kerak emas, offline ishlaydi.
  - Pol zona turiga qarab chiziladi:
    - epoksi: yaltiroq, kvarts donachalari bilan;
    - beton: 6 m plitalar, kesilgan choklar;
    - kafel: 0.6 m, choklari bilan;
    - laminat: taxtalar, yog'och tolasi bilan.
  - Choklar anti-alias bilan chiziladi va uzoqdan muar hosil qilmaydi.
  - Devor, metall va hovlida mayda notekislik bor.
- **Yorug'lik** (`scene/PostFX.tsx`):
  - quyoshdan butun qavatga bitta yumshoq soya xaritasi (4096²);
  - GTAO ambient occlusion: burchak va kontakt soyalari;
  - bloom faqat HDR manbalarda (LED, chiroq paneli);
  - MSAA HDR render target, ACES tonemapping.
- **Bino:**
  - bino asfalt hovlida turadi;
  - devorlarning pastki qismi bo'yalgan (1.2 m), baland devorlarda panel choklari bor.
- **Kamera:** orbitada inersiya (damping) bor.
- **Yurish rejimi:** mini-xarita (zonalar, devorlar, darvozalar, joylashuv va qarash konusi).
- **"Yuqori grafika (soya, AO, yorug'lik)"** sozlamasi: kuchsiz GPU'da o'chiriladi.

| O'lchov (1-qavat, 1175 qurilma) | Oddiy | Yuqori |
|---|---|---|
| Overview draw call | 59 | 144 (soya + AO pass bilan) |
| Yurish draw call | 42 | 129 |
| Chegara | 300 | 300 |

## O'lchovlar va sinovlar

| Sinov | Natija |
|---|---|
| Go: rejadagi ochiqliklar, uskuna nomlari | ✅ |
| Vitest: modellar (o'lcham, balandlik, darvoza yo'nalishi), yurish (to'siq, sirpanish, boshlanish, zona) | ✅ 26/26 |
| API smoke | ✅ darvoza, kirish, chiqish, zinapoya bor; noma'lum tur rad etiladi |
| UI E2E | ✅ yurish rejimi: kirish → yurish → zona nomi → qarash → Esc |
| Draw call (1-qavat, 1175 qurilma, 327 reja elementi) | **58** draw call, 329 ming uchburchak (yurishda 41). Chegara 300 |

FPS headless SwiftShader'da o'lchanmadi, chunki bu dasturiy GPU. Real GPU'li kompyuterda o'lchash keyingi bosqichda.
