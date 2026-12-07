#!/usr/bin/env bash
# Remote deployment script, executed on the Azure VM over SSH by GitHub Actions.
# Inputs (uploaded to /tmp by the workflow):
#   /tmp/joon-image.tar.gz   - docker-saved image (gzip)
#   /tmp/joon.deploy.env     - runtime environment (incl. Telegram secrets)
# Env:
#   IMAGE_TAG                - the image tag that was loaded
#   APP_DOMAIN               - public domain for automatic HTTPS (Caddy + Let's Encrypt)
set -euo pipefail

: "${IMAGE_TAG:?IMAGE_TAG is required}"
: "${APP_DOMAIN:?APP_DOMAIN is required}"

if ! command -v curl >/dev/null 2>&1; then
  sudo apt-get update -y
  sudo apt-get install -y curl
fi

if ! command -v docker >/dev/null 2>&1; then
  echo "Installing Docker..."
  curl -fsSL https://get.docker.com | sudo sh
fi
sudo systemctl enable --now docker >/dev/null 2>&1 || true

for _ in $(seq 1 15); do
  if sudo docker info >/dev/null 2>&1; then
    break
  fi
  sleep 2
done

sudo install -m 600 /tmp/joon.deploy.env /opt/joon.env
gzip -dc /tmp/joon-image.tar.gz | sudo docker load

# The app listens on loopback only; Caddy terminates TLS and proxies to it.
# The named volume for SQLite persists across deploys.
sudo docker rm -f joon-todo >/dev/null 2>&1 || true
sudo docker run -d --name joon-todo --restart unless-stopped \
  -p 127.0.0.1:8080:8080 \
  --env-file /opt/joon.env \
  -v joon-data:/data \
  "joon-app:${IMAGE_TAG}"

# Caddy obtains and renews a Let's Encrypt certificate automatically.
sudo mkdir -p /opt/joon
sudo tee /opt/joon/Caddyfile >/dev/null <<CADDY
${APP_DOMAIN} {
    encode zstd gzip
    header Strict-Transport-Security "max-age=31536000; includeSubDomains"
    reverse_proxy 127.0.0.1:8080
}
CADDY

sudo docker pull caddy:2 >/dev/null
sudo docker rm -f caddy >/dev/null 2>&1 || true
# host network: Caddy binds 80/443 and can reach the app on 127.0.0.1:8080.
# caddy_data persists the ACME account and issued certificates.
sudo docker run -d --name caddy --restart unless-stopped \
  --network host \
  -v /opt/joon/Caddyfile:/etc/caddy/Caddyfile:ro \
  -v caddy_data:/data \
  -v caddy_config:/config \
  caddy:2

rm -f /tmp/joon-image.tar.gz /tmp/joon.deploy.env
sudo docker image prune -f >/dev/null 2>&1 || true

# 1) the app itself must be up (direct, loopback)
app_ok=0
for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:8080/healthz >/dev/null 2>&1; then
    app_ok=1
    break
  fi
  sleep 2
done
if [ "$app_ok" -ne 1 ]; then
  echo "App health check failed"
  sudo docker logs --tail 50 joon-todo || true
  exit 1
fi

# 2) HTTPS through Caddy (certificate issuance may take a bit on first run).
# --resolve avoids relying on Azure NAT hairpin: connect to local Caddy with the
# real SNI/Host while still validating the Let's Encrypt certificate.
for _ in $(seq 1 60); do
  if curl -fsS --resolve "${APP_DOMAIN}:443:127.0.0.1" "https://${APP_DOMAIN}/healthz" >/dev/null 2>&1; then
    echo "Deployment healthy on https://${APP_DOMAIN}/"
    exit 0
  fi
  sleep 2
done

echo "HTTPS health check failed (certificate or proxy issue)"
sudo docker logs --tail 80 caddy || true
sudo docker logs --tail 30 joon-todo || true
exit 1
