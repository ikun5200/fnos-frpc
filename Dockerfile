# syntax=docker/dockerfile:1.7

# ---------- panel (Go, embedded web UI) ----------
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS builder
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod ./
COPY . .
RUN set -eux; \
    arch="${TARGETARCH:-}"; \
    if [ -z "$arch" ]; then \
      case "$(uname -m)" in \
        x86_64|amd64) arch=amd64 ;; \
        aarch64|arm64) arch=arm64 ;; \
        *) arch="$(uname -m)" ;; \
      esac; \
    fi; \
    echo "building panel for linux/${arch}"; \
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
      go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/fnos-frpc .

# ---------- frpc binary ----------
FROM --platform=$BUILDPLATFORM alpine:3.20 AS frp
ARG TARGETARCH
ARG FRP_VERSION=0.72.0
ARG FRP_MIRROR=""
RUN set -eux; \
    apk add --no-cache curl tar; \
    mkdir -p /out; \
    arch="${TARGETARCH:-}"; \
    if [ -z "$arch" ]; then \
      case "$(uname -m)" in \
        x86_64|amd64) arch=amd64 ;; \
        aarch64|arm64) arch=arm64 ;; \
        *) echo "unsupported machine $(uname -m)" >&2; exit 1 ;; \
      esac; \
    fi; \
    case "$arch" in \
      amd64|arm64) : ;; \
      *) echo "unsupported arch ${arch}" >&2; exit 1 ;; \
    esac; \
    URL="${FRP_MIRROR}https://github.com/fatedier/frp/releases/download/v${FRP_VERSION}/frp_${FRP_VERSION}_linux_${arch}.tar.gz"; \
    curl -fsSL --retry 3 --retry-delay 2 "${URL}" -o /tmp/frp.tgz; \
    tar -xzf /tmp/frp.tgz -C /tmp; \
    install -m 0755 "/tmp/frp_${FRP_VERSION}_linux_${arch}/frpc" /out/frpc; \
    /out/frpc -v

# ---------- runtime ----------
FROM alpine:3.20
ARG VERSION=dev
LABEL org.opencontainers.image.title="fnos-frpc" \
      org.opencontainers.image.description="飞牛 NAS 的 frpc 管理面板" \
      org.opencontainers.image.source="https://github.com/ikun5200/fnos-frpc" \
      org.opencontainers.image.version="${VERSION}"

RUN apk add --no-cache ca-certificates tzdata wget \
 && mkdir -p /data /app \
 && chown 1000:1001 /data

COPY --from=builder /out/fnos-frpc /app/fnos-frpc
COPY --from=frp /out/frpc /usr/local/bin/frpc

ENV TZ=Asia/Shanghai \
    FRPC_DATA=/data \
    PANEL_PORT=7400 \
    TMPDIR=/tmp \
    HOME=/tmp

WORKDIR /app
VOLUME ["/data"]
EXPOSE 7400

# The NAS user is uid 1000 / gid 1001 (飞牛 admin). Data files stay owned by
# that user on the bind mount instead of root.
USER 1000:1001

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PANEL_PORT}/api/health" >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/app/fnos-frpc"]
