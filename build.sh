#!/bin/bash
set -euo pipefail

# Build only — Push laeuft in push.sh (Build und Push getrennt).
# Alle Config via ENV (DIST → job.py → Worker): PUSH_REGISTRY, PUSH_NS, APP, TAG.

IMAGE="${PUSH_REGISTRY:-ghcr.io}/${PUSH_NS:-kosmos-eu}/${APP:-opencloud_intranet}"
TAG="${TAG:-$(date +%Y%m%d-%H%M)}"

echo "=== Build: ${IMAGE}:${TAG} ==="

if command -v buildah &>/dev/null; then
    buildah bud --no-cache --network=host --security-opt label=disable -t "${IMAGE}:${TAG}" .
else
    podman build --no-cache --network=host --security-opt label=disable -t "${IMAGE}:${TAG}" .
fi

echo "=== Built: ${IMAGE}:${TAG} ==="
