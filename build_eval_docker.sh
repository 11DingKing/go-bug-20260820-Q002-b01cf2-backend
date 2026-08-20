#!/usr/bin/env bash
set -e

IMAGE_NAME="${1:?usage: $0 <image-name> [platform]}"
DOCKER_PLATFORM="${2:-linux/amd64}"

docker build --network host --platform "$DOCKER_PLATFORM" -f eval.Dockerfile -t "$IMAGE_NAME" .
docker run --rm --platform "$DOCKER_PLATFORM" "$IMAGE_NAME" go build ./...
docker run --rm --platform "$DOCKER_PLATFORM" "$IMAGE_NAME" go test -timeout=300s -count=1 ./...
