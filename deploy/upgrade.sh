#!/bin/sh
# Infra3D — yangi versiyaga o'tish.
# Odatda deploy.sh chaqiradi. Qo'lda ishlatish:
#   1) yangi paketni o'rnatilgan papka ustiga oching (.env va data/ paketda yo'q, saqlanadi):
#        tar xzf infra3d-<versiya>.tar.gz -C /opt/3D-monitoring --strip-components=1
#   2) cd /opt/3D-monitoring && sudo ./upgrade.sh
# Avval zaxira nusxa olinadi; ma'lumotlar bazasi migratsiyalari api ishga tushganda avtomatik qo'llanadi.
set -eu
cd "$(dirname "$0")"

say()  { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mXATO:\033[0m %s\n' "$*" >&2; exit 1; }

[ -f .env ] || die ".env topilmadi: bu papkada tizim o'rnatilmagan. Avval ./install.sh"
if [ "${SKIP_IMAGE_LOAD:-}" != 1 ]; then
  if [ -f SHA256SUMS ]; then
    sha256sum -c SHA256SUMS >/dev/null || die "Fayllar buzilgan yoki to'liq ko'chirilmagan (SHA256 mos emas)."
  fi
  [ -f images.tar ] || die "images.tar topilmadi"
fi

say "Yangi versiya: $(head -1 VERSION 2>/dev/null || echo '?')"
if docker compose ps -q postgres 2>/dev/null | grep -q .; then
  say "Zaxira nusxa olinmoqda (backups/)"
  docker compose --profile tools run --rm backup || die "Zaxira nusxa olinmadi — yangilash to'xtatildi."
fi

if [ "${SKIP_IMAGE_LOAD:-}" != 1 ]; then
  say "Yangi image'lar yuklanmoqda"
  docker load -i images.tar
fi
say "Servislar yangilanmoqda"
docker compose up -d --no-build --remove-orphans

i=0
while :; do
  ok=1
  for s in postgres redis api worker web; do
    id=$(docker compose ps -q "$s")
    st=$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$id" 2>/dev/null || echo missing)
    [ "$st" = "healthy" ] || ok=0
  done
  [ $ok = 1 ] && break
  i=$((i + 5))
  if [ $i -ge 180 ]; then
    docker compose ps
    die "Servislar tayyor bo'lmadi. Loglar: docker compose logs --tail 100 api. Orqaga qaytish: DEPLOY.md, 6-bo'lim."
  fi
  sleep 5
done
docker compose ps --format 'table {{.Service}}\t{{.Status}}'
say "Yangilandi: $(head -1 VERSION 2>/dev/null || echo '?')"
