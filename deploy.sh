#!/bin/bash
#
# OpenCloud Portal - Deploy Script
#
# Usage:
#   ./deploy.sh              # Build, push, pull, restart
#   ./deploy.sh push         # Only build and push image
#   ./deploy.sh pull         # Only pull image on remote
#   ./deploy.sh restart      # Only restart container
#   ./deploy.sh logs         # Show container logs
#   ./deploy.sh status       # Show container status

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DIST_FILE="${SCRIPT_DIR}/DIST"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info()  { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn()  { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }
log_step()  { echo -e "\n${BLUE}=== $1 ===${NC}"; }

#=============================================================================
# Configuration
#=============================================================================

load_config() {
    if [[ -f "${DIST_FILE}" ]]; then
        while IFS='=' read -r key value; do
            [[ "$key" =~ ^#.*$ ]] && continue
            [[ -z "$key" ]] && continue
            value=$(echo "$value" | sed 's/^["'\'']//' | sed 's/["'\'']$//')
            case "$key" in
                HOST) HOST="${value}" ;;
                DOCKER_REGISTRY) DOCKER_REGISTRY="${value}" ;;
                DOCKER_NS) DOCKER_NAMESPACE="${value}" ;;
                IMAGE) IMAGE_NAME="${value}" ;;
            esac
        done < "${DIST_FILE}"
    else
        log_error "DIST file not found: ${DIST_FILE}"
        exit 1
    fi

    REMOTE_HOST="root@${HOST}"
    REMOTE_DIR="/data/opencloud_full"
    CONTAINER_NAME="opencloud-portal"
    IMAGE="${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}"
    VERSION=$(git rev-parse --short HEAD 2>/dev/null || echo "latest")
}

#=============================================================================
# Commands
#=============================================================================

cmd_push() {
    log_step "Building and Pushing Image"
    "${SCRIPT_DIR}/push.sh"
}

cmd_pull() {
    log_step "Pulling Image on Remote"
    ssh "${REMOTE_HOST}" "docker pull ${IMAGE}:latest"
    log_info "Image pulled"
}

cmd_restart() {
    log_step "Restarting Portal"
    ssh "${REMOTE_HOST}" "cd ${REMOTE_DIR} && docker compose up -d portal"
    sleep 2
    log_info "Container restarted"
    ssh "${REMOTE_HOST}" "docker logs ${CONTAINER_NAME} --tail 10"
}

cmd_logs() {
    ssh "${REMOTE_HOST}" "docker logs ${CONTAINER_NAME} --tail 50 -f"
}

cmd_status() {
    log_step "Portal Status"
    ssh "${REMOTE_HOST}" "docker ps --filter name=${CONTAINER_NAME} --format 'table {{.Names}}\t{{.Status}}\t{{.Image}}'"
    echo ""
    log_info "Health check:"
    curl -s "https://${HOST}/_health" 2>/dev/null || echo "(nicht erreichbar)"
}

cmd_deploy() {
    log_step "Full Deployment"
    log_info "Host: ${HOST}"
    log_info "Image: ${IMAGE}"
    echo ""

    cmd_push
    cmd_pull
    cmd_restart

    log_step "Deployment Complete!"
    echo ""
    echo "URL: https://${HOST}/"
}

show_help() {
    cat << EOF
Usage: $(basename "$0") [command]

Commands:
  (default)   Full deploy: push + pull + restart
  push        Build and push image to registry
  pull        Pull image on remote server
  restart     Restart container on remote
  logs        Show container logs
  status      Show container status
  help        Show this help

Configuration (from DIST):
  HOST:  ${HOST:-not set}
  IMAGE: ${IMAGE:-not set}

EOF
}

#=============================================================================
# Main
#=============================================================================

cd "${SCRIPT_DIR}"
load_config

case "${1:-}" in
    push)     cmd_push ;;
    pull)     cmd_pull ;;
    restart)  cmd_restart ;;
    logs)     cmd_logs ;;
    status)   cmd_status ;;
    -h|--help|help) show_help ;;
    "")       cmd_deploy ;;
    *)
        log_error "Unknown command: $1"
        show_help
        exit 1
        ;;
esac
