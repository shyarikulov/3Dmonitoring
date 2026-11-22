#!/bin/sh
# Infra3D: paketni yuklash papkasidan o'rnatish papkasiga o'rnatadi yoki yangilaydi.
#
#   Paketlar yuklanadigan joy:  /home/user/3Ddeploy   (infra3d-<versiya>.tar.gz + .sha256)
#   Tizim o'rnatiladigan joy:   /opt/3D-monitoring
#
#   sudo sh /home/user/3Ddeploy/deploy.sh                       # eng yangi paket
#   sudo sh /home/user/3Ddeploy/deploy.sh infra3d-1.0.1.tar.gz  # aniq paket
#
# Birinchi marta: o'rnatadi (install.sh). Keyingi safar: zaxira oladi va yangilaydi (upgrade.sh).
# /opt/3D-monitoring dagi .env, data/ va backups/ hech qachon o'chirilmaydi.
# Papkalarni o'zgartirish: SRC_DIR=/boshqa/joy DEST_DIR=/boshqa/joy sh deploy.sh
set -eu

SRC=${SRC_DIR:-/home/user/3Ddeploy}
DEST=${DEST_DIR:-/opt/3D-monitoring}

say()  { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m[!]\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mXATO:\033[0m %s\n' "$*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || die "root huquqi kerak: sudo sh $0"
command -v docker >/dev/null 2>&1 || die "Docker o'rnatilmagan"
[ -d "$SRC" ] || die "Yuklash papkasi topilmadi: $SRC"

# ---------- 1. Paketni tanlash ----------
if [ $# -ge 1 ]; then
  case "$1" in
    /*) PKG=$1 ;;
    *)  PKG=$SRC/$1 ;;
  esac
else
  PKG=$(ls -1 "$SRC"/infra3d-*.tar.gz 2>/dev/null | sort -V | tail -1 || true)
fi
[ -n "$PKG" ] && [ -f "$PKG" ] || die "$SRC da infra3d-*.tar.gz paketi topilmadi"
NAME=$(basename "$PKG")
say "Paket: $PKG"

# ---------- 2. Butunlikni tekshirish ----------
if [ -f "$PKG.sha256" ]; then
  (cd "$(dirname "$PKG")" && sha256sum -c "$NAME.sha256" >/dev/null) || die "Paket buzilgan yoki to'liq yuklanmagan ($NAME.sha256 mos emas). Qayta yuklang."
  say "SHA256 mos"
else
  warn "$NAME.sha256 topilmadi: paket butunligi tekshirilmadi"
fi

# ---------- 3. Vaqtinchalik papkaga ochish ----------
mkdir -p "$DEST"
STAGE=$(mktemp -d "$DEST/.staging.XXXXXX")
trap 'rm -rf "$STAGE"' EXIT INT TERM
say "Ochilmoqda"
tar xzf "$PKG" -C "$STAGE" --strip-components=1
for f in install.sh upgrade.sh docker-compose.yml images.tar SHA256SUMS VERSION; do
  [ -f "$STAGE/$f" ] || die "Paketda $f yo'q: bu Infra3D paketi emas yoki buzilgan"
done
(cd "$STAGE" && sha256sum -c SHA256SUMS >/dev/null) || die "Paket ichidagi fayllar buzilgan (SHA256SUMS mos emas)"
NEW=$(head -1 "$STAGE/VERSION")

FIRST=1
[ -f "$DEST/.env" ] && FIRST=0
if [ $FIRST = 0 ]; then
  OLD=$(head -1 "$DEST/VERSION" 2>/dev/null || echo "?")
  say "Mavjud o'rnatish: $OLD  →  yangi: $NEW"
  # previous release files, for a manual rollback (data is covered by upgrade.sh's backup)
  PREV="$DEST/backups/release-$(date +%Y%m%d-%H%M%S)"
  mkdir -p "$PREV"
  for f in docker-compose.yml VERSION install.sh upgrade.sh; do
    [ -f "$DEST/$f" ] && cp -p "$DEST/$f" "$PREV/"
  done
  [ -d "$DEST/scripts" ] && cp -rp "$DEST/scripts" "$PREV/"
else
  say "Yangi o'rnatish: $NEW → $DEST"
fi

# ---------- 4. Image'lar (to'g'ridan-to'g'ri vaqtinchalik papkadan, nusxa ko'chirilmaydi) ----------
say "Image'lar yuklanmoqda (bir necha daqiqa)"
docker load -i "$STAGE/images.tar"

# ---------- 5. Fayllarni o'rnatish papkasiga ko'chirish (.env, data/, backups/ tegilmaydi) ----------
for f in "$STAGE"/* "$STAGE"/.env.example; do
  b=$(basename "$f")
  case "$b" in
    images.tar|SHA256SUMS) continue ;;
  esac
  rm -rf "${DEST:?}/$b"
  cp -rp "$f" "$DEST/$b"
done
rm -f "$DEST/images.tar" "$DEST/SHA256SUMS"   # loaded already; install/upgrade skip loading
chmod 755 "$DEST"/*.sh "$DEST"/scripts/*.sh

# ---------- 6. O'rnatish yoki yangilash ----------
cd "$DEST"
if [ $FIRST = 1 ]; then
  SKIP_IMAGE_LOAD=1 ./install.sh
else
  SKIP_IMAGE_LOAD=1 ./upgrade.sh
fi

echo "$(date '+%Y-%m-%d %H:%M:%S')  $NEW  $NAME  $([ $FIRST = 1 ] && echo install || echo upgrade)" >> "$DEST/deploy-history.log"
say "Bajarildi. Tarix: $DEST/deploy-history.log"
