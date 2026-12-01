# fnos-frpc

飞牛 NAS（fnOS）上用的 **frpc 管理面板**：一个 Docker 容器，自带 Web 控制台，管理多个 frps 节点、多个 frpc 实例和它们的代理规则。

- 移动端优先的界面，手机浏览器可完整操作；PC 端自适应侧栏布局
- 每个 frps 节点对应一个独立 frpc 进程，可同时运行，也可逐个启停
- 代理（TCP / UDP / HTTP / HTTPS）可视化管理，改完自动热重载，不中断其它代理
- 实时日志（SSE 流式）、在线状态、连接数、今日流量（需填 frps 面板地址）
- 代理健康检查（frp 原生 tcp / http）、单代理限速、连接数上限（提醒或自动停用）
- 一键扫描 NAS 本机监听端口，识别网页标题 / 证书 / 服务类型，直接生成代理
- 配置历史快照 / 一键恢复 / 导入导出
- 进程看门狗、自动重启退避、日志保留天数与轮转、IP 白名单、登录限流
- 面板内检查并升级 frpc 本体（支持 GitHub 加速前缀 + 手动指定版本）
- 全部数据落在 `./data`，升级只换镜像，不动配置

## 快速开始

### 1. Docker Compose（推荐）

```bash
mkdir -p /vol1/1000/frpc && cd /vol1/1000/frpc
curl -fsSLO https://raw.githubusercontent.com/ikun5200/fnos-frpc/main/docker-compose.yml
mkdir -p data
docker compose up -d
```

打开 `http://<NAS_IP>:7400`，账号 `admin`。

初始密码二选一：
- 在 `docker-compose.yml` 同目录放一个 `.env`，写 `PANEL_PASSWORD=你的密码`，重新 `docker compose up -d`；
- 不写的话首次启动会自动生成，密码打印在 `docker logs fnos-frpc`，同时保存在 `data/initial-password.txt`（登录后改密码会删掉这个文件）。

### 2. 安装脚本

```bash
curl -fsSL https://raw.githubusercontent.com/ikun5200/fnos-frpc/main/scripts/install.sh | bash
```

可用环境变量：`FRPC_DIR`（默认 `/vol1/1000/frpc`）、`PANEL_PORT`（默认 `7400`）、`PANEL_PASSWORD`。

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PANEL_PORT` | `7400` | 面板监听端口（host 网络，直接占用 NAS 端口） |
| `FRPC_DATA` | `/data` | 数据目录（容器内），建议挂载到 `./data` |
| `PANEL_PASSWORD` | 空 | **仅首次启动**、还没有 `state.json` 时用于初始化密码；留空则随机生成 |

## 容器为什么用 host 网络

frpc 要能把 NAS 本机或局域网服务（如飞牛管理页 `127.0.0.1:5666`、SSH `22`）映射出去。桥接网络下容器里的 `127.0.0.1` 是容器自己，所以这里用 `network_mode: host`，面板也直接监听宿主机 7400。

## frps 服务端最小配置

```toml
# frps.toml
bindPort = 7000
auth.method = "token"
auth.token = "换成你的 token"

# 需要 HTTP/HTTPS 代理时再加：
vhostHTTPPort = 80
vhostHTTPSPort = 443

# 想在面板里看今日流量 / 连接数时再加：
webServer.addr = "0.0.0.0"
webServer.port = 7500
webServer.user = "admin"
webServer.password = "换成你的密码"
```

在面板「添加节点」里填写 frps 地址、端口、认证信息：

- 自建 frps 用 `auth.token`：认证方式选 **Token**，填 Token。
- 部分服务商把凭证放在 `user = "..."`：认证方式选 **无认证**，把值填到 **用户 user**，Token 留空。
- 服务商配置里如果还有 `transport.useEncryption` / `useCompression`，在代理的「加密与压缩」里对应打开。
- 要做 HTTP 代理时，再填 frps 面板地址（如 `http://1.2.3.4:7500`）和账号密码。

## 面板功能

| 页面 | 内容 |
| --- | --- |
| 概览 | 节点/代理在线数、今日流量、连接数、NAS CPU/内存/磁盘/网速、最近事件 |
| 节点 | 节点卡片，启停；进入详情可管理代理、看生成的 `frpc.toml`、实时日志、节点参数 |
| 代理 | 名称、类型、本地地址端口、远程端口或域名、启用开关、健康状态、流量、限速/限连标记；内置「扫描本机」 |
| 日志 | 按节点/级别过滤、搜索、自动滚动、下载、清空 |
| 设置 | 站点名/主题、会话时长、登录限流、IP 白名单、日志保留天数与级别/轮转、轮询间隔、看门狗与退避、自动启动、历史保留、管理端口基数、加速前缀、frpc 升级、配置历史、导入导出、改密码 |

### 日志保留

设置 → 日志 → **日志保留天数**（1–365 天，默认 7）。面板每 6 小时清理一次：删除超期的事件日志、轮转文件和配置历史，也可以在设置里点「立即清理过期日志」。单个 frpc 日志超过「轮转大小」会滚成 `.log.1`。

### 代理健康检查与限速

- **健康检查**：TCP / UDP 代理可启用 frp 原生的 `healthCheck`（tcp 端口或 http 路径），设置间隔、超时、连续失败次数；本地服务异常时 frpc 会把代理摘掉并写入错误信息。
- **带宽限制**：按代理设置 `transport.bandwidthLimit`（如 `2MB`、`500KB`、`1GB`），可选择在客户端或服务端生效（服务端模式需要 frps 支持）。
- **连接数上限**：frp 本身没有「每代理最大连接数」的硬限制，面板用 frps 面板的连接数做监控：超限时只记一条告警，或直接停用该代理（`启用 → 自动停用`）。没有配置 frps 面板地址时拿不到连接数，这一项不生效。

### 扫描本机服务

节点详情 → 代理 → **扫描本机**。面板读取 NAS 本机监听中的端口（host 网络下即宿主机），逐个识别：

- HTTP / HTTPS 网站标题、Server 头、证书 CN 与到期天数
- SSH / SMTP 等会主动发 banner 的服务
- 常见端口映射（飞牛 5666、Jellyfin/Emby 8096、qBittorrent、AList、Redis、MySQL…）

识别到服务后点「添加」会预填代理名称、本地端口和远程端口建议（本地端口 +10000），确认即可。已配置过的端口会标记「已配置」。

### 状态与流量的来源

- **在线状态 / 代理状态 / 错误**：面板给每个 frpc 起一个本地 admin API（`127.0.0.1:7410+`，随机口令），轮询 `/api/status`。
- **今日流量 / 连接数**：frpc 客户端侧不统计字节数，需要填节点的「frps 面板地址」，面板从 frps 的 `/api/proxy/*` 读取。没填就显示 0。
- **连接是否正常**：有代理在运行时直接判定已连接；日志级别较高时也能通过 `connect to server error` 识别断线。

## 数据目录

```
/vol1/1000/frpc/
├── docker-compose.yml
├── scripts/                 # install / upgrade / prune-images
└── data/
    ├── state.json           # 节点、设置、密码哈希（0600）
    ├── initial-password.txt # 首次自动生成密码时才有，改密码后删除
    ├── configs/<node>/frpc.toml
    ├── logs/<node>.log      # 轮转 .log.1
    ├── events/YYYY-MM-DD.jsonl
    ├── history/*.json       # 配置快照
    └── bin/frpc             # 面板内升级后的 frpc（可选）
```

## 升级与清理

```bash
cd /vol1/1000/frpc
docker compose pull && docker compose up -d
./scripts/prune-images.sh    # 删除旧镜像，只保留当前运行版本
```

`scripts/upgrade.sh` 一步完成上面两步，并保留 `data/` 不变。

## 安全建议

- 面板默认只建议在内网访问；不要直接把 7400 暴露到公网。
- 如果必须外网访问，走反代 + HTTPS，并在设置里配置 IP 白名单。
- 登录失败会按 IP 限流（默认 5 次 / 锁 10 分钟），可在设置里调整。
- 密码用容器内 PBKDF2-SHA256（12 万次迭代）保存，不用明文。

## 本地开发

```bash
go build -o /tmp/fnos-frpc .
FRPC_DATA=./data PANEL_PORT=7400 /tmp/fnos-frpc
```

`data/bin/frpc` 存在时优先使用，否则用 `PATH` 里的 `frpc`。前端是 `web/` 下的原生 HTML/CSS/JS，通过 `go:embed` 打进二进制，没有 node 构建步骤。

## 说明

- frpc 版本固定随镜像构建（默认 0.72.0），可在面板里升级；升级只影响数据目录下的 `bin/frpc`。
- STCP / XTCP / TCPMUX / 插件等暂未做进界面；需要的话可以手动写进生成的配置，但下次面板改写配置会被覆盖。
- 连接数上限是面板层的软限制（监控 + 熔断），不是 frp 数据面的硬限速；要硬性限制并发需要 frps 侧支持或额外网关。
- 健康检查只支持 TCP / UDP 代理（frp 的限制），HTTP / HTTPS 代理不显示该项。
