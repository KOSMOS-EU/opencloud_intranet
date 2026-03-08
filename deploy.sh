#!/bin/bash
#
# OpenCloud Classes - Deploy Script
#
# Two deployment modes via CLI:
#   - devel (default): rsync + remote build
#   - prod:            local push + remote pull
#
# Usage:
#   ./deploy.sh              # Devel mode (sync + build + restart)
#   ./deploy.sh prod         # Production mode (push + pull + restart)
#   ./deploy.sh sync         # Only sync code
#   ./deploy.sh build        # Only build on remote
#   ./deploy.sh push         # Build and push images
#   ./deploy.sh pull         # Pull images on remote
#   ./deploy.sh restart      # Restart container
#   ./deploy.sh logs         # Show container logs
#   ./deploy.sh status       # Show container status

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DIST_FILE="${SCRIPT_DIR}/DIST"

# Services (loaded from DIST)
SERVICES=()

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
# Configuration Loading
#=============================================================================

load_config() {
    # Load DIST
    if [[ -f "${DIST_FILE}" ]]; then
        while IFS='=' read -r key value; do
            [[ "$key" =~ ^#.*$ ]] && continue
            [[ -z "$key" ]] && continue
            value=$(echo "$value" | sed 's/^["'\'']//' | sed 's/["'\'']$//')
            case "$key" in
                HOST) HOST="${value}" ;;
                APP) APP="${value}" ;;
                DOCKER_REGISTRY) DOCKER_REGISTRY="${value}" ;;
                DOCKER_NS) DOCKER_NAMESPACE="${value}" ;;
                IMAGE) IMAGE_NAME="${value}" ;;
                SERVICES) IFS=',' read -ra SERVICES <<< "${value}" ;;
                INSTANCE) INSTANCE="${value}" ;;
            esac
        done < "${DIST_FILE}"
    else
        log_error "DIST file not found: ${DIST_FILE}"
        exit 1
    fi

    # Validate required config
    local missing=()
    [[ -z "${HOST:-}" ]] && missing+=("HOST")
    [[ -z "${DOCKER_REGISTRY:-}" ]] && missing+=("DOCKER_REGISTRY")
    [[ -z "${DOCKER_NAMESPACE:-}" ]] && missing+=("DOCKER_NS")
    [[ -z "${IMAGE_NAME:-}" ]] && missing+=("IMAGE")
    [[ ${#SERVICES[@]} -eq 0 ]] && missing+=("SERVICES")

    if [[ ${#missing[@]} -gt 0 ]]; then
        log_error "Missing in DIST:"
        for m in "${missing[@]}"; do
            log_error "  - $m"
        done
        exit 1
    fi

    # Derived values
    REMOTE_HOST="root@${HOST}"
    REMOTE_COMPOSE_DIR="/data/opencloud_full"
    SERVICE_URL="https://${HOST}"

    # Version info
    BUILD_TIME=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
    VERSION=$(git rev-parse --short HEAD 2>/dev/null || echo "dev")
}

get_image_name() {
    local service="$1"
    if [[ "${service}" == "." ]]; then
        echo "${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}"
    else
        echo "${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}-${service}"
    fi
}

show_config() {
    log_info "Host: ${HOST}"
    log_info "Registry: ${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}"
}

#=============================================================================
# Devel Mode Functions (rsync + remote build)
#=============================================================================

sync_code() {
    log_step "Syncing Code"
    log_info "Syncing to ${REMOTE_HOST}..."
    rsync -avz --delete \
        "${LOCAL_CLASSES_DIR}/" \
        "${REMOTE_HOST}:${REMOTE_CLASSES_DIR}/" \
        --exclude 'portal/node_modules' \
        --exclude 'portal/dist' \
        --exclude '*.db' \
        --exclude 'bin/'
    log_info "Code synced"
}

build_remote() {
    log_step "Building on Remote"
    ssh "${REMOTE_HOST}" "cd ${REMOTE_COMPOSE_DIR} && \
        docker compose build --no-cache \
            --build-arg BUILD_TIME=${BUILD_TIME} \
            --build-arg VERSION=${VERSION} \
            classes classes-extension-init"
    log_info "Build complete"
}

deploy_devel() {
    log_step "Devel Deployment (rsync + remote build)"
    show_config
    sync_code
    build_remote
    restart_container
    show_result
}

#=============================================================================
# Production Mode Functions (push + pull)
#=============================================================================

push_images() {
    log_step "Pushing Images"
    "${SCRIPT_DIR}/push.sh" --tag "${DEPLOY_TAG:-${VERSION}}"
}

pull_images() {
    log_step "Pulling Images on Remote"
    local TAG="${DEPLOY_TAG:-${VERSION}}"

    for service in "${SERVICES[@]}"; do
        local IMAGE=$(get_image_name "${service}")
        log_info "Pulling ${IMAGE}:${TAG}"
        ssh "${REMOTE_HOST}" "docker pull ${IMAGE}:${TAG}"
    done

    log_info "Images pulled"
}

deploy_prod() {
    log_step "Production Deployment (push + pull)"
    show_config
    push_images
    pull_images
    restart_container
    show_result
}

#=============================================================================
# Common Functions
#=============================================================================

restart_container() {
    log_step "Restarting Container"
    ssh "${REMOTE_HOST}" "cd ${REMOTE_COMPOSE_DIR} && docker compose up -d classes"

    sleep 3
    log_info "Recent logs:"
    ssh "${REMOTE_HOST}" "docker logs ${CONTAINER_NAME} --tail 10"
}

show_logs() {
    ssh "${REMOTE_HOST}" "docker logs ${CONTAINER_NAME} --tail 50 -f"
}

show_status() {
    log_step "Container Status"
    ssh "${REMOTE_HOST}" "docker ps --filter name=${CONTAINER_NAME} --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'"

    echo ""
    log_info "Health check:"
    curl -s "${SERVICE_URL}/healthz" && echo ""

    echo ""
    log_info "Portal:"
    curl -s "${SERVICE_URL}/portal/" | head -1
}

show_result() {
    echo ""
    show_status

    log_step "Deployment Complete!"
    echo ""
    echo "URLs:"
    echo "  Portal:  ${SERVICE_URL}/portal/"
    echo "  Admin:   ${SERVICE_URL}/portal/admin/"
    echo "  Health:  ${SERVICE_URL}/healthz"
}

run_tests() {
    log_step "Running Tests"
    cd "${LOCAL_CLASSES_DIR}"
    go build ./...
    go test ./...
    log_info "Tests passed"
}

#=============================================================================
# Help
#=============================================================================

show_help() {
    cat << EOF
Usage: $(basename "$0") [command] [options]

Deployment Modes:
  (default)     Devel mode: sync + remote build + restart
  prod          Production mode: push + pull + restart

Commands:
  Devel Mode:
    sync        Only sync code to server
    build       Only build container on remote

  Production Mode:
    push        Build and push images to registry
    pull        Pull images on remote server

  Common:
    restart     Restart container
    logs        Show container logs
    status      Show container status
    test        Run tests locally

Options:
  --tag TAG     Image tag for push/pull

Configuration (from DIST):
  HOST:     ${HOST:-not set}
  REGISTRY: ${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}

EOF
}

#=============================================================================
# Main
#=============================================================================

cd "${SCRIPT_DIR}"
load_config

# Parse options
while [[ "${1:-}" == --* ]]; do
    case "$1" in
        --tag)
            DEPLOY_TAG="$2"
            shift 2
            ;;
        *)
            break
            ;;
    esac
done

case "${1:-}" in
    # Devel mode commands
    sync)
        sync_code
        ;;
    build)
        build_remote
        ;;
    # Production mode commands
    push)
        push_images
        ;;
    pull)
        pull_images
        ;;
    prod|production)
        deploy_prod
        ;;
    # Common commands
    restart)
        restart_container
        ;;
    logs)
        show_logs
        ;;
    status)
        show_status
        ;;
    test)
        run_tests
        ;;
    -h|--help|help)
        show_help
        ;;
    ""|devel|dev)
        deploy_devel
        ;;
    *)
        log_error "Unknown command: $1"
        show_help
        exit 1
        ;;
esac
