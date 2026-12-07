#!/usr/bin/env bash
# Remote deployment script, executed on the Azure VM over SSH by GitHub Actions.
# Inputs (uploaded to /tmp by the workflow):
#   /tmp/joon-image.tar.gz   - docker-saved image (gzip)
#   /tmp/joon.deploy.env     - runtime environment (incl. Telegram secrets)
# Env:
#   IMAGE_TAG                - the image tag that was loaded
set -euo pipefail

: "${IMAGE_TAG:?IMAGE_TAG is required}"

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

# Keep the named volume (data persists across deploys); replace the container.
sudo docker rm -f joon-todo >/dev/null 2>&1 || true
sudo docker run -d --name joon-todo --restart unless-stopped \
  -p 80:8080 \
  --env-file /opt/joon.env \
  -v joon-data:/data \
  "joon-app:${IMAGE_TAG}"

rm -f /tmp/joon-image.tar.gz /tmp/joon.deploy.env
sudo docker image prune -f >/dev/null 2>&1 || true

for _ in $(seq 1 30); do
  if curl -fsS http://127.0.0.1/healthz >/dev/null 2>&1; then
    echo "Deployment healthy"
    exit 0
  fi
  sleep 2
done

echo "Health check failed"
sudo docker logs --tail 50 joon-todo || true
exit 1
