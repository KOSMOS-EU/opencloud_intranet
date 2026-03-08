#!/bin/bash
#
# OpenCloud Classes - Docker Push Script
#
# Builds and pushes container images to a Docker registry.
# Configuration is loaded from DIST and DOCKER_REG files.
#
# Usage:
#   ./push.sh                    # Build and push all services
#   ./push.sh classes            # Build and push specific service
#   ./push.sh --build-only       # Build without pushing
#   ./push.sh --tag v1.2.3       # Use specific version tag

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
                DOCKER_REGISTRY) DOCKER_REGISTRY="${value}" ;;
                DOCKER_NS) DOCKER_NAMESPACE="${value}" ;;
                IMAGE) IMAGE_NAME="${value}" ;;
                SERVICES) IFS=',' read -ra SERVICES <<< "${value}" ;;
            esac
        done < "${DIST_FILE}"
    fi

    # Validate required config
    local missing=()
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

    log_info "Registry: ${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}"
    log_info "Image: ${IMAGE_NAME}"
}

get_version_info() {
    GIT_HASH=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
    GIT_TAG=$(git describe --tags --exact-match 2>/dev/null || echo "")
    GIT_BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "unknown")
    BUILD_TIME=$(date -u +"%Y-%m-%dT%H:%M:%SZ")

    if [[ -n "${VERSION_OVERRIDE:-}" ]]; then
        VERSION="${VERSION_OVERRIDE}"
    elif [[ -n "${GIT_TAG}" ]]; then
        VERSION="${GIT_TAG}"
    else
        VERSION="${GIT_BRANCH}-${GIT_HASH}"
    fi

    log_info "Version: ${VERSION}"
    log_info "Git Hash: ${GIT_HASH}"
}

#=============================================================================
# Docker Functions
#=============================================================================

check_docker() {
    if ! command -v docker &> /dev/null; then
        log_error "Docker is not installed"
        exit 1
    fi
    if ! docker info &> /dev/null; then
        log_error "Docker daemon is not running"
        exit 1
    fi
}

check_registry_auth() {
    if [[ "${PUSH_ENABLED}" != "true" ]]; then
        return 0
    fi

    log_step "Checking Registry Authentication"

    # Check auth file exists (works for both docker and podman)
    local auth_file="${XDG_RUNTIME_DIR}/containers/auth.json"
    [[ ! -f "${auth_file}" ]] && auth_file="${HOME}/.docker/config.json"

    if [[ -f "${auth_file}" ]] && grep -q "${DOCKER_REGISTRY}" "${auth_file}" 2>/dev/null; then
        log_info "Registry authentication OK"
    else
        log_warn "Auth status unclear - will try push anyway"
    fi
}

build_service() {
    local service="$1"
    local context_dir
    local IMAGE

    # "." means root directory, single image without suffix
    if [[ "${service}" == "." ]]; then
        context_dir="${SCRIPT_DIR}"
        IMAGE="${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}"
    else
        context_dir="${SCRIPT_DIR}/services/${service}"
        IMAGE="${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}-${service}"
    fi

    if [[ ! -f "${context_dir}/Dockerfile" ]]; then
        log_error "Dockerfile not found: ${context_dir}/Dockerfile"
        return 1
    fi

    log_step "Building ${service}"

    # Build arguments
    local build_args=(
        "--build-arg" "BUILD_TIME=${BUILD_TIME}"
        "--build-arg" "VERSION=${VERSION}"
    )

    if [[ "${NO_CACHE}" == "true" ]]; then
        build_args+=("--no-cache")
    fi

    # Tags
    local tag_args=(
        "-t" "${IMAGE}:${VERSION}"
        "-t" "${IMAGE}:${GIT_HASH}"
    )

    if [[ "${GIT_BRANCH}" == "main" || "${GIT_BRANCH}" == "master" ]]; then
        tag_args+=("-t" "${IMAGE}:latest")
    fi

    docker build \
        "${build_args[@]}" \
        "${tag_args[@]}" \
        "${context_dir}"

    log_info "Built: ${IMAGE}:${VERSION}"

    # Store for summary
    BUILT_IMAGES+=("${IMAGE}:${VERSION}")
}

push_service() {
    local service="$1"
    local IMAGE

    if [[ "${service}" == "." ]]; then
        IMAGE="${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}"
    else
        IMAGE="${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}-${service}"
    fi

    log_step "Pushing ${service}"

    docker push "${IMAGE}:${VERSION}"
    docker push "${IMAGE}:${GIT_HASH}"

    if [[ "${GIT_BRANCH}" == "main" || "${GIT_BRANCH}" == "master" ]]; then
        docker push "${IMAGE}:latest"
    fi

    log_info "Pushed: ${IMAGE}:${VERSION}"
}

#=============================================================================
# Main Functions
#=============================================================================

declare -a BUILT_IMAGES

build_all() {
    local services_to_build=("$@")

    if [[ ${#services_to_build[@]} -eq 0 ]]; then
        services_to_build=("${SERVICES[@]}")
    fi

    for service in "${services_to_build[@]}"; do
        build_service "${service}"
    done
}

push_all() {
    local services_to_push=("$@")

    if [[ ${#services_to_push[@]} -eq 0 ]]; then
        services_to_push=("${SERVICES[@]}")
    fi

    for service in "${services_to_push[@]}"; do
        push_service "${service}"
    done
}

print_summary() {
    log_step "Summary"
    echo ""
    echo "Images:"
    for img in "${BUILT_IMAGES[@]}"; do
        echo "  ${img}"
    done
    echo ""
    if [[ "${PUSH_ENABLED}" == "true" ]]; then
        echo "Pull commands:"
        for img in "${BUILT_IMAGES[@]}"; do
            echo "  docker pull ${img}"
        done
    fi
}

show_help() {
    cat << EOF
Usage: $(basename "$0") [OPTIONS] [SERVICES...]

Build and push Docker images to registry.

Services:
  classes          Main service (Go backend + Vue portal)
  web-extension    OpenCloud web extension

Options:
  -t, --tag TAG       Use specific version tag
  --build-only        Build without pushing
  --no-cache          Disable Docker build cache
  -h, --help          Show this help

Configuration:
  DOCKER_REG file:    ${DOCKER_REG_FILE}

Examples:
  $(basename "$0")                      # Build and push all
  $(basename "$0") classes              # Build and push classes only
  $(basename "$0") --build-only         # Build only, no push
  $(basename "$0") --tag v1.0.0         # Use specific version

EOF
}

#=============================================================================
# Argument Parsing
#=============================================================================

SERVICES_ARGS=()
PUSH_ENABLED=true
NO_CACHE=false
VERSION_OVERRIDE=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        -t|--tag)
            VERSION_OVERRIDE="$2"
            shift 2
            ;;
        --build-only)
            PUSH_ENABLED=false
            shift
            ;;
        --no-cache)
            NO_CACHE=true
            shift
            ;;
        -h|--help)
            show_help
            exit 0
            ;;
        -*)
            log_error "Unknown option: $1"
            show_help
            exit 1
            ;;
        *)
            SERVICES_ARGS+=("$1")
            shift
            ;;
    esac
done

#=============================================================================
# Entry Point
#=============================================================================

cd "${SCRIPT_DIR}"

load_config
check_docker
get_version_info
check_registry_auth

build_all "${SERVICES_ARGS[@]}"

if [[ "${PUSH_ENABLED}" == "true" ]]; then
    push_all "${SERVICES_ARGS[@]}"
fi

print_summary
log_step "Done!"
