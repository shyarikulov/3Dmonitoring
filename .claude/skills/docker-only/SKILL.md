---
name: docker-only
description: Bu loyihada har qanday build, test, lint, dependency o'rnatish, migratsiya, skanerlash yoki kod ishga tushirish buyrug'idan OLDIN ishlat. Hostda (Windows) hech narsa o'rnatilmaydi — hamma ish Docker Compose konteynerlari ichida bajariladi.
---

# Docker-only ish tartibi

Host faqat Docker Desktop va brauzerga ega. Go, Node, Python va boshqa toolchainlar hostda YO'Q va o'rnatilmaydi.

## Qoidalar

1. Har bir buyruq `docker compose` orqali ishlaydi. Hostda `npm`, `go`, `node`, `python` va shu kabilarni chaqirma: hook ularni bloklaydi.
2. Toolchain image versiyalari `docker-compose.yml` va `Dockerfile`larda aniq pin qilinadi (`latest` taqiqlangan).
3. Dev uchun alohida `tools` profili ishlatiladi, shunda production image toza qoladi.
4. Barcha ma'lumot va cache loyiha papkasida bind mount: tizim ma'lumoti `./data/` (postgres, redis, models, certs), tool cache'lar `./.cache/` (gomod, gocache, node_modules, e2e_modules). Ikkalasi ham gitignore'da. Named volume ishlatilmaydi (C: diskka yozilmasin). Hostning `frontend/node_modules` papkasiga yozilmaydi.
5. Konteynerlar yaratgan fayllar hostda root egaligida qolmasligi kerak. Dev servislarda `user:` ni sozla.
6. Har bir servisda `healthcheck`, resurs limitlari (`deploy.resources.limits`) va `restart` siyosati bo'ladi.
7. Offline o'rnatish: `scripts/bundle-offline.sh` (konteyner ichida) barcha imagelarni `docker save` qiladi.

## Kutilgan compose tuzilmasi

```yaml
services:
  postgres:        # timescale/timescaledb (pinned)
  redis:
  backend:         # Go API + WebSocket
  monitor-worker:  # polling/trap/syslog workerlari, alohida scale qilinadi
  frontend:        # build qilingan statik fayllar Nginx orqali
  nginx:
  # --- profile: tools ---
  go-dev:          # golang image, /src mount, ./.cache/gomod + ./.cache/gocache
  web-dev:         # node image, /app mount, ./.cache/node_modules
  migrate:         # migratsiya vositasi
  k6:              # yuklama testi
  trivy:           # vulnerability scan
  snmpsim:         # virtual SNMP qurilmalar (test)
```

## Buyruq namunalari

| Vazifa | Buyruq |
|---|---|
| Butun stackni ishga tushirish | `docker compose up -d --build` |
| Go testlari | `docker compose --profile tools run --rm go-dev go test ./...` |
| Go lint | `docker compose --profile tools run --rm go-dev golangci-lint run` |
| Frontend dependency | `docker compose --profile tools run --rm web-dev npm ci` |
| Frontend test | `docker compose --profile tools run --rm web-dev npm test -- --run` |
| Typecheck | `docker compose --profile tools run --rm web-dev npx tsc --noEmit` |
| Migratsiya | `docker compose --profile tools run --rm migrate up` |
| DB shell | `docker compose exec postgres psql -U app` |
| Xavfsizlik skaneri | `docker compose --profile tools run --rm trivy fs /src` |
| Loglar | `docker compose logs -f backend` |

## Agar kerakli vosita konteynerda bo'lmasa

Hostga o'rnatma. Tegishli dev Dockerfile'ga qo'sh (`docker/dev/go.Dockerfile`, `docker/dev/web.Dockerfile`), versiyani pin qil va image'ni qayta build qil.

## Windows xususiyatlari

- Ma'lumot/cache faqat `./data/` va `./.cache/` ichida (loyiha D: diskda). Docker image'lar Docker Desktop disk image joyida qoladi.
- Vite HMR uchun `server.watch.usePolling: true` kerak bo'lishi mumkin.
- Skriptlar LF line-ending bilan saqlanadi (`.gitattributes`: `*.sh text eol=lf`).
