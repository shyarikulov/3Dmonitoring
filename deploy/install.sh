#!/bin/sh
# Infra3D — serverga internetsiz o'rnatish (Linux + Docker Engine + compose plugin).
# Paket papkasida ishga tushiriladi:  sudo ./install.sh
# Takroriy ishga tushirish xavfsiz: mavjud .env va data/ o'zgartirilmaydi.
set -eu
cd "$(dirname "$0")"

say()  { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m[!]\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mXATO:\033[0m %s\n' "$*" >&2; exit 1; }

# ---------- 1. Docker ----------
command -v docker >/dev/null 2>&1 || die "Docker o'rnatilmagan (Docker Engine 24+ kerak)."
docker info >/dev/null 2>&1 || die "Docker daemon'ga ulanib bo'lmadi. sudo bilan ishga tushiring yoki foydalanuvchini 'docker' guruhiga qo'shing."
docker compose version >/dev/null 2>&1 || die "'docker compose' (v2 plugin) topilmadi: docker-compose-plugin paketini o'rnating."
say "Docker $(docker version --format '{{.Server.Version}}'), $(docker compose version --short 2>/dev/null || echo compose)"
if command -v systemctl >/dev/null 2>&1 && ! systemctl is-enabled docker >/dev/null 2>&1; then
  warn "Docker server qayta yonganda avtomatik ishga tushmaydi: sudo systemctl enable docker"
fi

# ---------- 2. Resurslar (ogohlantirish, to'xtatmaydi) ----------
cpus=$(nproc 2>/dev/null || echo 0)
mem_mb=$(awk '/MemTotal/ {print int($2/1024)}' /proc/meminfo 2>/dev/null || echo 0)
disk_gb=$(df -Pk . | awk 'NR==2 {print int($4/1048576)}')
say "Server: ${cpus} CPU, ${mem_mb} MB RAM, bo'sh disk ${disk_gb} GB"
[ "$cpus" -ge 2 ] || warn "Kamida 2 CPU tavsiya etiladi (3000 qurilma uchun 4)."
[ "$mem_mb" -ge 3500 ] || warn "Kamida 4 GB RAM tavsiya etiladi (3000 qurilma uchun 8 GB)."
[ "$disk_gb" -ge 40 ] || warn "Bo'sh disk 40 GB dan kam (3000 qurilma uchun ~200 GB tavsiya)."

# ---------- 3. Image'lar ----------
if [ "${SKIP_IMAGE_LOAD:-}" = 1 ]; then
  say "Image'lar deploy.sh tomonidan yuklangan"
else
if [ -f SHA256SUMS ]; then
  say "Paket butunligi tekshirilmoqda"
  sha256sum -c SHA256SUMS >/dev/null || die "Fayllar buzilgan yoki to'liq ko'chirilmagan (SHA256 mos emas)."
fi
[ -f images.tar ] || die "images.tar topilmadi: paket to'liq emas."
say "Image'lar yuklanmoqda (bir necha daqiqa)"
docker load -i images.tar
fi

# ---------- 4. Sozlamalar (.env) ----------
ip=$(hostname -I 2>/dev/null | awk '{print $1}')
if [ ! -f .env ]; then
  san=""
  [ -n "$ip" ] && san="IP:$ip"
  OUT=./.env TLS_SAN="$san" sh scripts/init-env.sh
  say ".env yaratildi (maxfiy qiymatlar tasodifiy, fayl faqat egasiga o'qiladi)"
else
  say ".env mavjud — o'zgartirilmadi"
fi
chmod 600 .env
mkdir -p data/postgres data/redis data/models data/certs backups

port=$(sed -n 's/^HTTPS_PORT=//p' .env | tail -1)
port=${port:-9443}
if command -v ss >/dev/null 2>&1 && ss -ltn 2>/dev/null | awk '{print $4}' | grep -q ":$port\$" && ! docker compose ps -q web 2>/dev/null | grep -q .; then
  die "Port $port band. .env faylida HTTPS_PORT ni o'zgartiring."
fi

# ---------- 5. Ishga tushirish ----------
say "Servislar ishga tushirilmoqda"
docker compose up -d --no-build

say "Tayyor bo'lishi kutilmoqda (3 daqiqagacha)"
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
    die "Servislar 3 daqiqada tayyor bo'lmadi. Loglar: docker compose logs --tail 100 api worker web"
  fi
  sleep 5
done

docker compose ps --format 'table {{.Service}}\t{{.Status}}'
admin_pw=$(sed -n 's/^ADMIN_INITIAL_PASSWORD=//p' .env)
echo
say "Infra3D ishlayapti:  https://${ip:-<server-ip>}:${port}"
echo "    Login: admin"
echo "    Birinchi parol: $admin_pw   (birinchi kirishda almashtirish majburiy; keyin MFA'ni yoqing)"
echo "    Sertifikat o'z-o'zidan imzolangan: tashkilot sertifikatini data/certs/server.crt va server.key ga qo'ying, so'ng: docker compose restart web"
echo "    Kunlik zaxira nusxa (cron): 0 2 * * * cd $(pwd) && docker compose --profile tools run --rm backup >/dev/null 2>&1"
