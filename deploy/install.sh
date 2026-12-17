#!/usr/bin/env bash
# Pasang atau perbarui waha-leads di VPS Ubuntu.
#
# Jalankan dari folder repo:
#   DOMAIN=leads.siapdigital.id bash deploy/install.sh
#
# Aman dijalankan ulang: .env dan data yang sudah ada tidak ditimpa,
# kode diperbarui dari GitHub, lalu container dibangun ulang.
set -euo pipefail

cd "$(dirname "$0")/.."
REPO_DIR=$(pwd)
DOMAIN=${DOMAIN:-}
SERVER_NAME=${SERVER_NAME:-vps-yt}
COMPOSE="docker compose -f docker-compose.prod.yml"

say()  { printf '\n\033[1;32m==> %s\033[0m\n' "$*"; }
warn() { printf '\033[1;33m!! %s\033[0m\n' "$*"; }
die()  { printf '\033[1;31mXX %s\033[0m\n' "$*" >&2; exit 1; }

SUDO=""
if [ "$(id -u)" -ne 0 ]; then
  command -v sudo >/dev/null || die "butuh sudo"
  SUDO="sudo"
fi

# ---- 1. Docker ----
if ! command -v docker >/dev/null; then
  say "Memasang Docker"
  curl -fsSL https://get.docker.com | $SUDO sh
fi
if ! docker info >/dev/null 2>&1; then
  if $SUDO docker info >/dev/null 2>&1; then
    COMPOSE="$SUDO $COMPOSE"
    if [ -n "$SUDO" ] && ! id -nG "$USER" | grep -qw docker; then
      $SUDO usermod -aG docker "$USER" || true
      warn "User $USER ditambahkan ke grup docker; berlaku setelah login ulang. Untuk sekarang pakai sudo."
    fi
  else
    die "Docker belum jalan. Coba: $SUDO systemctl start docker"
  fi
fi

# ---- 2. Kode terbaru ----
if [ -d .git ]; then
  say "Memperbarui kode dari GitHub"
  git pull --ff-only || warn "git pull gagal; lanjut dengan kode yang ada"
fi

# ---- 3. .env (dibuat sekali, tidak pernah ditimpa) ----
rand() { openssl rand -hex "${1:-32}"; }
if [ ! -f .env ]; then
  [ -n "$DOMAIN" ] || read -rp "Domain untuk backend (contoh leads.siapdigital.id): " DOMAIN
  [ -n "$DOMAIN" ] || die "domain wajib diisi"
  say "Membuat .env dengan rahasia acak"
  umask 077
  cat > .env <<EOF
# Dibuat oleh deploy/install.sh pada $(date -Iseconds). Jangan di-commit.
DOMAIN=$DOMAIN
PUBLIC_URL=https://$DOMAIN
MCP_TOKEN=$(rand 32)
MCP_ADMIN_TOKEN=$(rand 32)
ADMIN_USERNAME=admin
ADMIN_PASSWORD_HASH=
WEBHOOK_SECRET=$(rand 32)
ENCRYPTION_KEY=$(rand 32)
WAHA_API_KEY=$(rand 24)
EOF
fi
# shellcheck disable=SC1091
DOMAIN=$(grep -E '^DOMAIN=' .env | cut -d= -f2-)
[ -n "$DOMAIN" ] || die ".env belum berisi DOMAIN"

# ---- 4. config.yaml: server WAHA lokal didaftarkan otomatis ----
if [ ! -f config.yaml ]; then
  say "Membuat config.yaml (server WAHA: $SERVER_NAME)"
  cat > config.yaml <<EOF
# Server WAHA di docker-compose ini, didaftarkan otomatis saat pertama jalan.
# Server lain ditambah dari aplikasi desktop, menu Server WAHA.
servers:
  - name: $SERVER_NAME
    url: http://waha:3000
    api_key_env: WAHA_API_KEY

cold_send_interval: 1h
unreplied_after: 24h
admin_session_ttl: 8h
EOF
fi

# ---- 5. Build ----
say "Membangun container (beberapa menit saat pertama)"
$COMPOSE build app

# ---- 6. Password admin ----
if grep -qE "^ADMIN_PASSWORD_HASH=$" .env; then
  say "Buat password admin untuk aplikasi desktop (minimal 10 karakter)"
  while true; do
    read -rsp "Password admin: " PW1; echo
    read -rsp "Ulangi password: " PW2; echo
    [ "$PW1" = "$PW2" ] && [ ${#PW1} -ge 10 ] && break
    warn "Password tidak sama atau kurang dari 10 karakter, coba lagi."
  done
  HASH=$(printf '%s\n' "$PW1" | $COMPOSE run --rm --no-deps -T --entrypoint /app/server app -hash-password)
  unset PW1 PW2
  [[ "$HASH" == \$2* ]] || die "gagal membuat hash password"
  # Kutip satu: hash bcrypt berisi tanda $.
  sed -i "s|^ADMIN_PASSWORD_HASH=.*|ADMIN_PASSWORD_HASH='$HASH'|" .env
fi

# ---- 7. Firewall ----
if command -v ufw >/dev/null; then
  say "Firewall: buka SSH, 80, 443"
  $SUDO ufw allow OpenSSH >/dev/null
  $SUDO ufw allow 80/tcp >/dev/null
  $SUDO ufw allow 443/tcp >/dev/null
  $SUDO ufw allow 443/udp >/dev/null
  $SUDO ufw --force enable >/dev/null
fi

# ---- 8. Jalankan ----
say "Menjalankan WAHA, backend, dan Caddy"
$COMPOSE up -d

say "Menunggu HTTPS di https://$DOMAIN (sertifikat diambil otomatis)"
ok=""
for _ in $(seq 1 30); do
  if curl -fsS -m 5 "https://$DOMAIN/healthz" >/dev/null 2>&1; then ok=1; break; fi
  sleep 5
done
if [ -z "$ok" ]; then
  warn "https://$DOMAIN belum menjawab. Cek: DNS $DOMAIN sudah mengarah ke IP VPS ini,"
  warn "port 80 dan 443 terbuka di firewall penyedia VPS, lalu lihat log:"
  warn "  $COMPOSE logs --tail=50 caddy app"
else
  say "Selesai. https://$DOMAIN sudah jalan."
fi

cat <<EOF

------------------------------------------------------------------
Aplikasi desktop   : alamat server https://$DOMAIN, username admin
Connector Claude   : https://$DOMAIN/mcp
                     header Authorization: Bearer <MCP_TOKEN>
Token & rahasia    : grep -E 'MCP_TOKEN|MCP_ADMIN_TOKEN' $REPO_DIR/.env
Server WAHA        : '$SERVER_NAME' sudah terdaftar; tambah nomor dari
                     aplikasi desktop, menu Nomor WhatsApp
Log                : $COMPOSE logs -f app
Perbarui nanti     : cd $REPO_DIR && bash deploy/install.sh
------------------------------------------------------------------
EOF
