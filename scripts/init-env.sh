#!/bin/sh
# Generates .env with strong random secrets.
#   developer PC (inside a container): docker run --rm -v "${PWD}:/w" alpine:3.20 sh /w/scripts/init-env.sh
#   Linux server (deploy/install.sh):  OUT=./.env TLS_SAN=IP:10.0.0.5 sh scripts/init-env.sh
set -eu
OUT=${OUT:-/w/.env}
if [ -f "$OUT" ]; then
  echo ".env already exists — not overwriting"; exit 0
fi
rnd() { head -c "$1" /dev/urandom | base64 | tr -d '\n/+=' | head -c "$2"; }
ADMIN_PW="Adm-$(rnd 24 16)-9x"
umask 077
cat > "$OUT" <<EOF
POSTGRES_PASSWORD=$(rnd 32 32)
REDIS_PASSWORD=$(rnd 32 32)
SECRET_KEY=$(head -c 32 /dev/urandom | base64 | tr -d '\n')
ADMIN_INITIAL_PASSWORD=$ADMIN_PW
SIM_COMMUNITY=sim$(rnd 16 12)
SIM_MODE=factory
SIM_COUNT=3000
HTTPS_PORT=${HTTPS_PORT:-9443}
HTTP_PORT=${HTTP_PORT:-9080}
TRAP_PORT=1162
SYSLOG_PORT=1514
TRAP_COMMUNITY=
MONITOR_WORKERS=128
TZ=Asia/Tashkent
# extra names for the self-signed certificate, e.g. IP:10.0.0.5,DNS:noc.zavod.uz
TLS_SAN=${TLS_SAN:-}
EOF
chmod 600 "$OUT"
echo ".env created. Initial admin password is stored in .env (ADMIN_INITIAL_PASSWORD)."
