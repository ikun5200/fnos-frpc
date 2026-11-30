#!/usr/bin/env bash
# 拉取最新镜像、重建容器，并删除旧镜像；数据目录（./data）原样保留。
set -euo pipefail

DIR="${FRPC_DIR:-/vol1/1000/frpc}"
cd "$DIR"

OLD_IMAGE=$(docker inspect -f '{{.Image}}' fnos-frpc 2>/dev/null || true)

docker compose pull
docker compose up -d

NEW_IMAGE=$(docker inspect -f '{{.Image}}' fnos-frpc 2>/dev/null || true)

if [ -n "$OLD_IMAGE" ] && [ "$OLD_IMAGE" != "$NEW_IMAGE" ]; then
  echo "删除旧镜像: $OLD_IMAGE"
  docker image rm -f "$OLD_IMAGE" >/dev/null 2>&1 || true
fi

"$(dirname "$0")/prune-images.sh" || true

echo
echo "✅ 已升级到最新版本"
docker compose ps
