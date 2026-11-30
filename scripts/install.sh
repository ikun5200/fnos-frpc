#!/usr/bin/env bash
# 安装 / 首次部署 fnos-frpc 到飞牛 NAS 本地目录。
set -euo pipefail

DIR="${FRPC_DIR:-/vol1/1000/frpc}"
IMAGE="${FRPC_IMAGE:-ghcr.io/ikun5200/fnos-frpc:latest}"
PORT="${PANEL_PORT:-7400}"
PASSWORD="${PANEL_PASSWORD:-}"

if [ "$(id -u)" -ne 0 ] && ! id -nG | grep -qw docker; then
  echo "当前用户不在 docker 组，请用 sudo 或把用户加入 docker 组" >&2
  exit 1
fi

mkdir -p "$DIR/data"

cat > "$DIR/docker-compose.yml" <<YAML
services:
  fnos-frpc:
    image: ${IMAGE}
    container_name: fnos-frpc
    network_mode: host
    restart: unless-stopped
    environment:
      TZ: Asia/Shanghai
      PANEL_PORT: "${PORT}"
      FRPC_DATA: /data
      PANEL_PASSWORD: "${PASSWORD}"
    volumes:
      - ./data:/data
    security_opt:
      - no-new-privileges:true
    healthcheck:
      test: ["CMD-SHELL", "wget -qO- http://127.0.0.1:${PORT}/api/health >/dev/null 2>&1 || exit 1"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 15s
YAML

# 清掉可能存在的旧容器（同名）
docker rm -f fnos-frpc >/dev/null 2>&1 || true

cd "$DIR"
docker compose pull
docker compose up -d

# 只保留当前镜像，删除同仓库的旧镜像
"$(dirname "$0")/prune-images.sh" >/dev/null 2>&1 || true

sleep 2
IP=$(hostname -I 2>/dev/null | awk '{print $1}')
echo
echo "✅ 部署完成"
echo "   面板: http://${IP:-NAS_IP}:${PORT}"
echo "   目录: ${DIR}"
if [ -z "$PASSWORD" ]; then
  echo "   初始密码: 见 ${DIR}/data/initial-password.txt（或 docker logs fnos-frpc）"
fi
docker compose ps
