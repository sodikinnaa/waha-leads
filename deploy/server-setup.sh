#!/usr/bin/env bash
# Persiapan SATU KALI di VPS (tanpa Docker/Go). Jalankan sebagai user deploy:
#   scp server deploy/waha-leads.service deploy/server-setup.sh ubuntu@HOST:/tmp/
#   ssh ubuntu@HOST 'DOMAIN=leads.siapdigital.id bash /tmp/server-setup.sh'
# Aman dijalankan ulang: .env yang sudah ada tidak ditimpa.
set -euo pipefail

DOMAIN="${DOMAIN:?isi DOMAIN, contoh: DOMAIN=leads.siapdigital.id}"
APP_DIR=/opt/waha-leads
SRC="$(cd "$(dirname "$0")" && pwd)"

sudo install -d -o "$USER" -g "$USER" -m 755 "$APP_DIR" "$APP_DIR/data"

# Binary pertama (dari /tmp/server) kalau belum ada.
if [ ! -x "$APP_DIR/server" ]; then
  [ -f "$SRC/server" ] || { echo "taruh binary 'server' di $SRC dulu" >&2; exit 1; }
  install -m 755 "$SRC/server" "$APP_DIR/server"
fi

if [ ! -f "$APP_DIR/.env" ]; then
  read -r -s -p "Password admin aplikasi desktop: " PW; echo
  [ -n "$PW" ] || { echo "password kosong" >&2; exit 1; }
  HASH="$(printf '%s' "$PW" | "$APP_DIR/server" -hash-password)"
  rnd() { openssl rand -hex 32; }
  umask 077
  cat > "$APP_DIR/.env" <<EOF
PUBLIC_URL=https://$DOMAIN
LISTEN_ADDR=127.0.0.1:8080
DB_PATH=$APP_DIR/data/waha-leads.db
MCP_TOKEN=$(rnd)
MCP_ADMIN_TOKEN=$(rnd)
ADMIN_USERNAME=admin
ADMIN_PASSWORD_HASH='$HASH'
WEBHOOK_SECRET=$(rnd)
ENCRYPTION_KEY=$(rnd)
EOF
  echo ".env dibuat di $APP_DIR/.env (token MCP ada di dalamnya)."
else
  echo ".env sudah ada, tidak diubah."
fi

sudo install -m 644 "$SRC/waha-leads.service" /etc/systemd/system/waha-leads.service
sudo systemctl daemon-reload
sudo systemctl enable --now waha-leads
sleep 2
systemctl is-active waha-leads
