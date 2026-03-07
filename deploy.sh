#!/bin/bash
#
# OpenCloud Portal - Deploy Script
# Deploys the portal service to cloud.brandis.eu
#
# Usage:
#   ./deploy.sh           # Full deploy (sync + build + restart)
#   ./deploy.sh sync      # Only sync code
#   ./deploy.sh build     # Only build container
#   ./deploy.sh restart   # Only restart container
#   ./deploy.sh logs      # Show container logs
#   ./deploy.sh status    # Show container status
#

set -e

# Configuration
REMOTE_HOST="root@cloud.brandis.eu"
LOCAL_DIR="$(cd "$(dirname "$0")" && pwd)"
REMOTE_DIR="/data/opencloud_httpd"
REMOTE_COMPOSE_DIR="/data/opencloud_full"
CONTAINER_NAME="opencloud-portal"
SERVICE_URL="https://intranet.brandis.eu"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }
log_step() { echo -e "\n${BLUE}=== $1 ===${NC}"; }

# Sync code to remote server
sync_code() {
    log_step "Syncing Code"
    log_info "Syncing code to ${REMOTE_HOST}..."
    rsync -avz --delete \
        "${LOCAL_DIR}/" \
        "${REMOTE_HOST}:${REMOTE_DIR}/" \
        --exclude '.git' \
        --exclude 'bin/' \
        --exclude '.claude/'
    log_info "Code synced successfully"
}

# Setup remote (first time)
setup_remote() {
    log_step "Setting up Remote"

    # Copy portal.yml to compose dir
    ssh "${REMOTE_HOST}" "cp ${REMOTE_DIR}/portal.yml ${REMOTE_COMPOSE_DIR}/portal.yml"

    # Check if PORTAL is in .env
    if ! ssh "${REMOTE_HOST}" "grep -q '^PORTAL=' ${REMOTE_COMPOSE_DIR}/.env 2>/dev/null"; then
        log_info "Adding PORTAL to .env..."
        ssh "${REMOTE_HOST}" "echo 'PORTAL=:portal.yml' >> ${REMOTE_COMPOSE_DIR}/.env"
        ssh "${REMOTE_HOST}" "echo 'PORTAL_DOMAIN=intranet.brandis.eu' >> ${REMOTE_COMPOSE_DIR}/.env"
    fi

    log_info "Remote setup complete"
}

# Build container on remote
build_container() {
    log_step "Building Container"
    log_info "Building container on ${REMOTE_HOST}..."
    ssh "${REMOTE_HOST}" "cd ${REMOTE_COMPOSE_DIR} && docker compose build portal"
    log_info "Container built successfully"
}

# Restart container on remote
restart_container() {
    log_step "Restarting Container"
    log_info "Restarting container on ${REMOTE_HOST}..."
    ssh "${REMOTE_HOST}" "cd ${REMOTE_COMPOSE_DIR} && docker compose up -d portal"
    log_info "Container restarted"

    # Wait and show logs
    sleep 3
    log_info "Recent logs:"
    ssh "${REMOTE_HOST}" "docker logs ${CONTAINER_NAME} --tail 10" 2>/dev/null || true
}

# Show container logs
show_logs() {
    ssh "${REMOTE_HOST}" "docker logs ${CONTAINER_NAME} --tail 50 -f"
}

# Show container status
show_status() {
    log_step "Container Status"
    ssh "${REMOTE_HOST}" "docker ps --filter name=${CONTAINER_NAME} --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'" || true

    echo ""
    log_info "Health check:"
    curl -s "${SERVICE_URL}/_health" 2>/dev/null && echo "" || echo "Not reachable"

    echo ""
    log_info "Page check:"
    curl -s -o /dev/null -w "HTTP %{http_code}" "${SERVICE_URL}/" 2>/dev/null && echo "" || echo "Not reachable"
}

# Full deploy
full_deploy() {
    log_step "Starting Full Deployment"

    sync_code
    setup_remote
    build_container
    restart_container

    echo ""
    show_status

    log_step "Deployment Complete!"
    echo ""
    echo "URL: ${SERVICE_URL}"
    echo "Logs: ./deploy.sh logs"
}

# Show usage
show_usage() {
    echo "Usage: $0 [command]"
    echo ""
    echo "Commands:"
    echo "  deploy    Full deployment (sync + build + restart) [default]"
    echo "  sync      Only sync code to server"
    echo "  setup     Setup remote (copy config, update .env)"
    echo "  build     Only build container"
    echo "  restart   Only restart container"
    echo "  logs      Show container logs (follow)"
    echo "  status    Show container status and health"
    echo ""
}

# Main
case "${1:-deploy}" in
    sync)
        sync_code
        ;;
    setup)
        setup_remote
        ;;
    build)
        build_container
        ;;
    restart)
        restart_container
        ;;
    logs)
        show_logs
        ;;
    status)
        show_status
        ;;
    deploy|"")
        full_deploy
        ;;
    -h|--help|help)
        show_usage
        ;;
    *)
        log_error "Unknown command: $1"
        show_usage
        exit 1
        ;;
esac
