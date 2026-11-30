#!/usr/bin/env bash
# 删除本项目的旧镜像，只保留当前容器正在使用的那一个。
set -euo pipefail

REPO="${FRPC_REPO:-ghcr.io/ikun5200/fnos-frpc}"
CUR=$(docker inspect -f '{{.Image}}' fnos-frpc 2>/dev/null || true)
CUR_ID="${CUR#sha256:}"
TOTAL=0

while read -r id tag size; do
  [ -z "${id:-}" ] && continue
  short="${id#sha256:}"
  if [ -n "$CUR_ID" ] && [ "${CUR_ID:0:12}" = "${short:0:12}" ]; then
    continue
  fi
  # 保留 latest 标签，避免误删刚拉取的新版本
  case "$tag" in
    *:latest) continue ;;
  esac
  echo "删除旧镜像 $tag ($size)"
  if docker image rm -f "$id" >/dev/null 2>&1; then
    TOTAL=$((TOTAL + 1))
  fi
done < <(docker images --no-trunc --format '{{.ID}} {{.Repository}}:{{.Tag}} {{.Size}}' | awk -v repo="$REPO" 'index($2, repo) == 1 {print $1, $2, $3}')

if [ "$TOTAL" -eq 0 ]; then
  echo "没有需要清理的旧镜像"
else
  echo "已清理 $TOTAL 个旧镜像"
fi
