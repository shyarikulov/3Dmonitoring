# Glassy dizayn tizimi (PHASE 2–3, birinchi qism)

Sana: 2026-11-22. Yondashuv qo'shimcha: sahifalar qayta yozilmadi. Dizayn umumiy tokenlar va asosiy komponentlar orqali butun tizimga tarqaldi.

## Tokenlar (`src/index.css`)

| Token | Qorong'i (standart) | MASTER PROMPT |
|---|---|---|
| `--bg` / `--bg2` | #0B0E14 / #111722 | ✅ |
| `--panel` + `--panel-a` | oq, 0.055 | glass rgba(255,255,255,0.055) ✅ |
| `--border` + `--border-a` | oq, 0.12 | rgba(255,255,255,0.12) ✅ |
| `--accent` / `--accent2` | #8B9CFF / #64D8FF | ✅ |
| `--ok` / `--warn` / `--bad` | #42D6A0 / #FFB454 / #FF5D62 | ✅ |

`bg-panel`, `bg-panel2` va `border-line` endi tokenning o'z shaffofligi bilan ishlaydi. Shu sababli bu klasslarni ishlatgan barcha sahifalar o'zgartirishsiz shisha ko'rinishga o'tdi. Yorug' mavzu ham shisha uslubida: oq shisha ochiq kulrang-ko'k fon ustida.

## Komponentlar

Asosiy klasslar:
- `.glass-card`: kartalar, sidebar va header uchun;
- `.glass-strong`: modal, drawer, popover va toast uchun; u blur bilan ishlaydi, chunki kontent ustida turadi.

`ui.tsx` dagi o'zgarishlar:
- Card: `rounded-2xl`;
- Stat: rangli yorug'lik halqasi va hover'da ko'tarilish;
- Button primary: gradient va soya;
- Tabs: pill segment ko'rinishi;
- Badge: yumaloq;
- Notice va ErrorBox: token ranglari.

**Layout:**
- suzuvchi shisha sidebar, 64 px gacha ixchamlashtiriladi; tanlov brauzerda eslab qolinadi;
- faol menyu bandida yorug' chiziq bor;
- header'da avatar va pill tugmalar.

**Grafiklar:** yagona palitra va shisha tooltip. Holat va daraja ranglari (`format.ts`) yangi palitraga o'tdi.

## O'lchov bilan qabul qilingan qarorlar

- **Kartalarda `backdrop-filter` yo'q.**
  - Sabab: kartalar orqasida statik gradient fon bor, ya'ni blur ko'rinishni o'zgartirmaydi.
  - Uzun jadvalli kartada blur to'liq o'lchamli GPU qatlam yaratadi.
- **`background-attachment: fixed` olib tashlandi.** Body skroll qilinmaydi, faqat `main` skroll bo'ladi, shuning uchun u keraksiz edi.
- **Test brauzeridagi plitka artefaktlari.**
  - Headless Chromium'da WebGL uchun SwiftShader GPU yoqilganda shaffof sirtlarda oq plitkalar paydo bo'ldi.
  - Xuddi shu CSS statik sahifada va `--disable-gpu` rejimida toza chiqdi. Demak bu test muhitining xususiyati.
  - Real GPU'li brauzerda tekshirish kerak.
- `prefers-reduced-transparency: reduce` rejimida shisha sirtlar o'rniga to'liq rangli sirtlar ishlatiladi.

## Sinovlar

| Sinov | Natija |
|---|---|
| Vitest + typecheck + build | ✅ 16/16 |
| UI E2E (`ui.spec`) | ✅ 17 sahifa, 3D va 2D, JS xatosiz |
| Vizual test (`glass.spec`) | ✅ 6 sahifa, qorong'i va yorug' mavzu, ixcham sidebar. Skrinshotlar `e2e/screens/glass/` |

## Qolganlar (keyingi qism)

Quyidagilar MASTER PROMPT'dagi P2-4 ning keyingi bosqichi:
- Inter shriftini lokal qo'shish (F5);
- global qidiruv (Ctrl+K);
- bildirishnomalar markazi;
- mobil layout;
- 3D sahna overlay panellarini shisha uslubiga moslash;
- Overview'ga "so'nggi hodisalar" va "eng muammoli qurilmalar" bloklarini qo'shish.
