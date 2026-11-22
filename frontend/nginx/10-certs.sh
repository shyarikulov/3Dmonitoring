#!/bin/sh
# Generates a self-signed TLS certificate on first start (persisted in the certs volume).
# Replace server.crt/server.key in the volume with an organization-issued certificate for production.
# PUBLIC_TLS_SAN (from .env TLS_SAN) adds the server's own names, e.g. "IP:10.0.0.5,DNS:noc.zavod.uz".
set -e
D=/etc/nginx/certs
mkdir -p "$D"
if [ ! -s "$D/server.crt" ] || [ ! -s "$D/server.key" ]; then
  SAN="DNS:localhost,DNS:infra3d.local,IP:127.0.0.1"
  if [ -n "${PUBLIC_TLS_SAN:-}" ]; then
    case "$PUBLIC_TLS_SAN" in
      *[!A-Za-z0-9.:,_-]*) echo "certs: TLS_SAN ignored (allowed: IP:x.x.x.x,DNS:name)";;
      *) SAN="$PUBLIC_TLS_SAN,$SAN";;
    esac
  fi
  echo "certs: generating self-signed certificate ($SAN)"
  openssl req -x509 -newkey rsa:2048 -nodes -days 825 -sha256 \
    -subj "/CN=infra3d.local/O=Infra3D" \
    -addext "subjectAltName=$SAN" \
    -keyout "$D/server.key" -out "$D/server.crt" 2>/dev/null
  chmod 600 "$D/server.key"
fi
