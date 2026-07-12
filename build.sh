#!/bin/bash
set -euo pipefail

IMAGE="${IMAGE:-codeberg.org/kosmos-eu/opencloud_intranet}"
TAG="${TAG:-$(date +%Y%m%d-%H%M)}"

echo "=== Build: ${IMAGE}:${TAG} ==="

if command -v buildah &>/dev/null; then
    buildah bud --no-cache --network=host --security-opt label=disable -t "${IMAGE}:${TAG}" .
else
    podman build --no-cache --network=host --security-opt label=disable -t "${IMAGE}:${TAG}" .
fi

if [ -n "${PUSH_TOKEN:-}" ]; then
    echo "[push] ${IMAGE}:${TAG}"
    podman push --creds="token:${PUSH_TOKEN}" "${IMAGE}:${TAG}"
fi

echo "=== Built: ${IMAGE}:${TAG} ==="
