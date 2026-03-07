#!/bin/bash
# Deploy site assets (templates, CSS, JS) without rebuilding the image
# Usage: ./deploy_site.sh

set -e

REMOTE_HOST="root@cloud.brandis.eu"
REMOTE_DIR="/data/opencloud_httpd"
COMPOSE_DIR="/data/opencloud_full"

echo -e "\033[0;34m=== Syncing Site Assets ===\033[0m"

# Sync templates, static, and sites folders
rsync -avz --delete \
    templates/ \
    static/ \
    sites/ \
    sites.yaml \
    "${REMOTE_HOST}:${REMOTE_DIR}/"

echo -e "\033[0;32m[OK]\033[0m Files synced"

echo -e "\033[0;34m=== Restarting Container ===\033[0m"

ssh "${REMOTE_HOST}" "cd ${COMPOSE_DIR} && docker compose restart portal"

echo -e "\033[0;32m[OK]\033[0m Container restarted"

echo -e "\033[0;34m=== Done ===\033[0m"
echo "URL: https://intranet.brandis.eu"
