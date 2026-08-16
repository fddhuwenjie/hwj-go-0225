#!/usr/bin/env bash
set -euo pipefail

IMAGE_NAME="${1:-hwj-go-0225-benzhi:local}"
PLATFORM="${2:-linux/amd64}"
BUILDER="${BUILDER:-default}"

docker buildx build \
  --builder "${BUILDER}" \
  --platform "${PLATFORM}" \
  --network none \
  --load \
  -f benzhi.Dockerfile \
  --tag "${IMAGE_NAME}" \
  .
