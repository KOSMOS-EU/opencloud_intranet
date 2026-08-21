#!/bin/bash
set -euo pipefail

# Push the built intranet image to the container registry.
# All config via ENV (from DIST → job.py → worker): PUSH_REGISTRY, PUSH_NS, APP, PUSH_USER, PUSH_TOKEN.

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
[ -f "$SCRIPT_DIR/DIST" ] && . "$SCRIPT_DIR/DIST"

# Accept both UPPER and lower case env vars (DIST uses UPPER, worker passes UPPER)
TAG="${TAG:?TAG required}"
REGISTRY="${PUSH_REGISTRY:-${push_registry:?PUSH_REGISTRY required}}"
NS="${PUSH_NS:-${push_ns:?PUSH_NS required}}"
APP="${APP:-${app:-opencloud_intranet}}"
PUSH_TOKEN="${PUSH_TOKEN:-${push_token:?PUSH_TOKEN required}}"
PUSH_USER="${PUSH_USER:-${push_user:-flash7777}}"

IMAGE="${REGISTRY}/${NS}/${APP}"

PUSH="podman push"
LOGIN="podman login"
TAG_CMD="podman tag"
if ! command -v podman &>/dev/null; then
    PUSH="buildah push"
    LOGIN="buildah login"
    TAG_CMD="buildah tag"
fi

# Login to registry
echo "[push] registry=${REGISTRY} user=${PUSH_USER} token_len=${#PUSH_TOKEN} token_sha=$(printf '%s' "${PUSH_TOKEN}" | sha256sum | cut -d' ' -f1)"
printf '%s' "${PUSH_TOKEN}" | $LOGIN -u "${PUSH_USER}" --password-stdin "${REGISTRY}"

echo "=== Push ${IMAGE}:${TAG} ==="
$PUSH "${IMAGE}:${TAG}"
$TAG_CMD "${IMAGE}:${TAG}" "${IMAGE}:latest"
$PUSH "${IMAGE}:latest"
echo "=== Pushed ${IMAGE}:${TAG} + latest ==="
