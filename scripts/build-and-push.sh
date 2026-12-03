#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMAGE="${GHCR_IMAGE:-ghcr.io/joepgruter/huistaak}"

if ! command -v docker >/dev/null 2>&1; then
  printf '%s\n' "docker is required" >&2
  exit 1
fi

if ! git -C "$ROOT_DIR" rev-parse --verify HEAD >/dev/null 2>&1; then
  printf '%s\n' "the repository must have at least one commit" >&2
  exit 1
fi

TAG="${IMAGE_TAG:-$(git -C "$ROOT_DIR" rev-parse --short=12 HEAD)}"
USERNAME="${GHCR_USERNAME:-joepgruter}"
TOKEN="${GHCR_TOKEN:-${GITHUB_TOKEN:-}}"

if [[ -z "$TOKEN" ]] && command -v gh >/dev/null 2>&1; then
  TOKEN="$(gh auth token 2>/dev/null || true)"
fi

if [[ -z "$TOKEN" ]]; then
  printf '%s\n' "Set GHCR_TOKEN or authenticate with: gh auth login" >&2
  exit 1
fi

printf '%s' "$TOKEN" | docker login ghcr.io --username "$USERNAME" --password-stdin

docker build \
  --tag "$IMAGE:latest" \
  --tag "$IMAGE:$TAG" \
  "$ROOT_DIR"

docker push "$IMAGE:latest"
docker push "$IMAGE:$TAG"

printf 'Pushed %s:latest and %s:%s\n' "$IMAGE" "$IMAGE" "$TAG"
