<div align="center">

# NodaHub

**轻量、单二进制、控制面与数据面分离的自托管代理节点与订阅管理平台**

[![Version](https://img.shields.io/badge/version-1.0.7-2563eb?style=flat-square)](internal/version/version.go)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![Frontend](https://img.shields.io/badge/React_19-TypeScript-3178C6?style=flat-square&logo=react&logoColor=white)](web/package.json)
[![Database](https://img.shields.io/badge/SQLite-WAL-003B57?style=flat-square&logo=sqlite&logoColor=white)](internal/db)
[![CI](https://img.shields.io/github/actions/workflow/status/amilokane/NodaHub/ci.yml?branch=main&style=flat-square&label=CI)](.github/workflows/ci.yml)

<p>
  <a href="#核心能力">核心能力</a> •
  <a href="#系统架构">系统架构</a> •
  <a href="#协议与内核支持">协议矩阵</a> •
  <a href="#快速部署">快速部署</a> •
  <a href="#https反代与安全实践">安全与反代</a> •
  <a href="#升级与备份">升级备份</a> •
  <a href="#环境变量参考">环境变量</a> •
  <a href="#本地开发">本地开发</a>
</p>

</div>

---

**NodaHub** 采用极简的单二进制设计，将 **Hub 管理端**（内嵌 React/Vite 控制台与管理 API）与 **Node Agent** 整合在同一个可执行文件中。Hub 仅负责配置编排、状态监控、证书分发与流量计量；**所有代理数据流量直接由用户终端与代理节点通信，不经过 Hub**。

## 核心能力

| 模块 | 特性说明 |
| --- | --- |
| **集中编排** | 统一管理多台主机、`sing-box` 与 `Xray` 双内核、入站模板、中转链路、落地解锁、用户配额与访问策略 |
| **反向隧道** | Agent 携带节点 Bearer Token 通过 WebSocket 主动连接 Hub，**节点管理面无需暴露任何入站管理端口** |
| **全链路观测** | 实时监控节点在线状态、CPU/内存/磁盘、实时速率、多目标 TCP 延迟与 ICMP 回程路由探测 |
| **多端订阅** | 原生渲染 **Mihomo / sing-box / Egern / Surge / Loon / URI / Base64** 订阅，附带用户订阅门户与拉取审计 |
| **自动证书** | 集成 ACME（HTTP-01 / DNS-01，支持 Cloudflare、AliDNS、DNSPod）自动申请、续期并加密下发到节点 |
| **可靠计量** | 基于内核原生统计/常驻 gRPC 精准采集逐用户流量，支持月度自动重置、幂等去重与离线 SQLite 补报 |
| **安全加固** | 登录防爆破与限流、bcrypt + 改密自动失效旧 JWT、全参数化 SQL、内核下载直连官方 SHA-256 校验与自动回滚 |
| **告警通知** | 支持 Telegram 告警（节点离线/恢复、高延迟与丢包、流量配额预警、节点/用户/证书到期提醒）与冷却防抖 |

---

## 系统架构

```mermaid
flowchart LR
    Admin["管理员浏览器"] -->|HTTPS / Web Console| Proxy["Caddy / 反向代理"]
    Client["代理客户端<br/>(Mihomo / sing-box / Surge...)"] -->|HTTPS 拉取订阅| Proxy
    Proxy -->|HTTP / WSS| Hub["NodaHub Hub<br/>(API + SPA + SQLite + ACME)"]

    Agent1["节点 A · NodaHub Agent"] -.->|"WSS 主动反向连接<br/>(配置下发 / 监控 / 流量上报)"| Proxy
    Agent2["节点 B · NodaHub Agent"] -.->|"WSS 主动反向连接"| Proxy

    Agent1 -->|进程监管 & gRPC 计量| Kernel1["sing-box / Xray"]
    Agent2 -->|进程监管 & gRPC 计量| Kernel2["sing-box / Xray"]

    Client ==>|"代理数据流量直连<br/>(不经过 Hub)"| Kernel1
    Client ==>|"代理数据流量直连"| Kernel2
```

---

## 协议与内核支持

| 协议 / 传输特性 | `sing-box` | `Xray` | 说明 |
| --- | :---: | :---: | --- |
| **VLESS**（含 Reality / Vision） | ✅ | ✅ | 支持 TLS、Reality、TCP / WS / gRPC 等传输 |
| **VMess** | ✅ | ✅ | 自动同步用户 UUID 与传输配置 |
| **Trojan** | ✅ | ✅ | 支持 TLS 与标准密码认证 |
| **Shadowsocks 2022** | ✅ | ✅ | 按用户独立密钥，支持多用户精准计量 |
| **Hysteria2 / TUIC / AnyTLS** | ✅ | — | 由 sing-box 内核原生支持 |
| **XHTTP** | — | ✅ | Xray 专属传输方式，导出 sing-box 订阅时自动跳过 |

> [!TIP]
> 内核版本建议：`sing-box >= 1.12`、`Xray >= v24.11`。安装或升级内核时，Agent 会自动执行预检与启动观察，异常时回滚至上一个可用版本。

---

## 快速部署

### 1. Linux 一键安装 Hub（推荐）

适用于准备作为公网入口的 Linux 服务器。开始前请准备一个已解析到本机公网 IP 的域名，并确保防火墙已放行 **TCP 80、443**（以及 **UDP 443** 用于 HTTP/3）。

**前置依赖**：`Docker`、`Docker Compose v2`、`curl`、`tar`、`openssl`、`sha256sum`

将下方 `hub.example.com` 替换为你的域名后运行：

```bash
curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install.sh \
  | sudo bash -s -- hub.example.com
```

安装完成后：
- 脚本会自动创建 Hub 与 Caddy 容器、持久化数据卷，并由 Caddy 自动申请 HTTPS 证书；
- Hub 仅监听本机 `127.0.0.1:8080`，外部流量全部经由 Caddy HTTPS 反代进入；
- 保存终端输出的初始管理员密码，访问 `https://hub.example.com` 以 `admin` 登录并尽快修改密码。

<details>
<summary>自定义安装目录或指定版本分支 / Tag</summary>

安装器默认部署在 `/opt/nodahub` 且仅在全新目录执行；如需指定目录或固定版本：

```bash
curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install.sh \
  | sudo env NODAHUB_INSTALL_DIR=/srv/nodahub NODAHUB_REF=v1.0.7 bash -s -- hub.example.com
```

</details>

---

### 2. 安装节点 Agent

登录 Hub 控制台 → **主机** → 新建节点并复制完整节点令牌。

#### 方式 A：Docker 一键安装（推荐）

在已安装 Docker 与 Compose v2 的 Linux 节点上运行：

```bash
curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install-agent-docker.sh \
  | sudo bash -s -- https://hub.example.com
```

脚本会通过终端隐藏输入提示读取节点令牌（不留命令历史），使用 `network_mode: host` 并授予回程探测所需的 `NET_RAW` 能力。在控制台创建并启动入站后，按所选协议放行对应 TCP/UDP 端口即可。

#### 方式 B：Linux systemd 一键安装（零 Docker，最省内存）

<details>
<summary>展开查看 systemd 一键安装、离线安装、升级与卸载步骤</summary>

在任意 Linux `amd64` / `arm64` 节点上直接运行，脚本会自动从 GitHub Releases 下载对应架构二进制并校验 `SHA256SUMS.txt`：

```bash
curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install-agent.sh \
  | sudo bash -s -- \
    --hub-url https://hub.example.com \
    --node-token '粘贴完整节点令牌'
```

- 离线安装或指定本地二进制可附加 `--bin ./nodahub`，指定版本可附加 `--version v1.0.7`；
- Agent 以专用非 root 系统用户 `nodahub-agent` 运行，仅授予回程探测所需的 `CAP_NET_RAW` 能力；
- 配置文件位于 `/etc/nodahub-agent.env`（权限 `0600`），数据目录默认位于 `/var/lib/nodahub-agent`；
- 升级时重新运行脚本即可保留原配置和数据；卸载运行 `curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install-agent.sh | sudo bash -s -- --uninstall`。

</details>

---

### 3. 自建 Docker Compose 部署 Hub（配合已有反代）

<details>
<summary>展开查看手动 Docker Compose 部署方式</summary>

```bash
git clone https://github.com/amilokane/NodaHub.git
cd NodaHub
read -rsp '初始管理员密码 (8-72字节): ' NODAHUB_ADMIN_PASS; echo
export NODAHUB_ADMIN_PASS
docker compose -f deploy/docker-compose.hub.yml up -d --build
```

部署完成后使用 Nginx / Caddy / Traefik 提供 HTTPS，并正确转发 WebSocket Upgrade，同时在控制台设置 `hub_public_url` 为外部 HTTPS 地址。

</details>

---

### 4. 可选：Linux 主机网络调优服务

<details>
<summary>展开查看主机拥塞控制（BBR）与队列调优安装说明</summary>

如需通过控制台安全管理节点拥塞算法（如 BBR）与队列调度，请在 Linux 宿主机安装 `iproute2` 后部署独立的最小权限调优守护服务：

```bash
sudo bash deploy/install-tuning.sh
```

- 调优服务仅持有 `CAP_NET_ADMIN` 且受 systemd `ProtectSystem=strict` 与允许列表约束；
- Docker 版 Agent 需加入调优服务用户组，并挂载 `/run/nodahub-tuning` 套接字目录；
- 所有变更前均会原子记录原始配置，若未收到 Hub 确认将在 90 秒内自动回滚，避免失联。

</details>

---

## HTTPS、反代与安全实践

- **反向代理与子路径**：
  - 自行配置反代时，必须转发 WebSocket Upgrade，并在控制台将 `hub_public_url` 设为完整外部 HTTPS 基址；
  - 支持部署在子路径（如 `https://example.org/tools/hub/`），反代既可保留前缀也可剥离前缀，需确保 `/ws/agent` 同样正确转发；
  - 开启 `NODAHUB_TRUST_PROXY=true` 时，**务必仅把 Hub 监听在 `127.0.0.1:8080` 或内网**，并建议配合 `NODAHUB_TRUSTED_PROXIES` 限定可信代理网段（如 `127.0.0.1/32,172.16.0.0/12`），避免客户端伪造 `X-Forwarded-*` 头。
- **ACME 自动证书**：
  - **DNS-01（推荐）**：支持通配符证书且不依赖 Hub 80 端口，适用于多节点域名签发；
  - **HTTP-01**：要求 `/.well-known/acme-challenge/` 经由 80 端口到达 Hub（注意：一键安装自带的 Caddyfile 仅代理 Hub 自身域名，若需给其他节点域名签发证书请优先使用 DNS-01）。
- **凭据与安全防护**：
  - 登录接口内置按 IP 限流与连续失败指数退避锁定，公开订阅与 WS 握手同样受限流保护；
  - `.env`、`config.yaml`、`nodahub.db` 与导出的 JSON 备份均包含私钥、令牌等敏感信息，请严格限制文件权限（`0600`）与备份存储访问范围。

---

## 升级与备份

> [!IMPORTANT]
> 升级顺序建议：**先备份 Hub 数据 → 更新 Hub → 最后更新 Agent**。
> **切勿运行 `docker compose down -v`**，该命令会删除 `hub-data`、`caddy-data` 等命名卷中的数据库与证书！

- **通过 Git 源码 Compose 部署升级**：
  ```bash
  git pull
  docker compose -f deploy/docker-compose.hub.yml up -d --build
  ```
- **通过一键安装脚本部署升级**：
  快速安装目录保存的是源码快照（无 `.git`）。升级时先备份 `/opt/nodahub/.env` 与 `hub-data` 数据卷，再下载新版本源码包替换源码文件后重建：
  ```bash
  cd /opt/nodahub
  docker compose --env-file .env -f deploy/docker-compose.quickstart.yml up -d --build
  ```
- **升级兼容性提示**：旧的共享密码 Shadowsocks 入站升级时会自动转为 SS2022 并轮换服务器密钥，升级后请提醒用户刷新订阅。

---

## 环境变量参考

配置加载优先级：**命令行参数 > 环境变量 > 数据目录 `config.yaml` > 程序默认值**。

| 变量 | 用途 | 默认值 |
| --- | --- | --- |
| `NODAHUB_DATA_DIR` | Hub 或 Agent 数据目录 | Hub `./data`，Agent `./agent-data` |
| `NODAHUB_HOST` / `NODAHUB_PORT` | Hub 监听地址与端口 | `0.0.0.0` / `8080` |
| `NODAHUB_ADMIN_USER` / `NODAHUB_ADMIN_PASS` | 首次初始化管理员账号与密码（8–72 字节） | `admin` / 随机 128-bit 密码 |
| `NODAHUB_JWT_SECRET` | JWT 签名密钥（手动配置需至少 32 字符） | 首次自动生成并写入 `config.yaml` |
| `NODAHUB_TRUST_PROXY` | 是否信任反向代理转发头 | `false` |
| `NODAHUB_TRUSTED_PROXIES` | 可信代理 IP/CIDR 白名单（逗号分隔） | 空（`TRUST_PROXY=true` 时信任直连反代） |
| `NODAHUB_CORS_ORIGINS` | 允许跨域的 Origin 白名单（逗号分隔） | 空（同源） |
| `NODAHUB_HUB_URL` / `NODAHUB_NODE_TOKEN` | Agent 连接的 Hub 基址与节点令牌 | Agent 必填 |
| `NODAHUB_HEARTBEAT_INTERVAL` | Agent 心跳上报间隔 | `10s` |
| `NODAHUB_TRAFFIC_INTERVAL` | Agent 流量上报间隔 | `10s` |

> 月度流量重置按 UTC 日历计算。重置日为 `0` 表示关闭；设为 `29`、`30` 或 `31` 时，短月份自动按当月最后一天处理。

---

## 本地开发

**环境要求**：`Go 1.27+`、`Node.js 24+`、`pnpm`

Hub 通过 `go:embed` 将 `web/dist` 内嵌进二进制，首次检出请先构建前端：

```bash
pnpm --dir web install --frozen-lockfile
pnpm --dir web build
go build -o bin/nodahub ./cmd/nodahub
```

前端开发热更新（Vite 自动将 API 与 WebSocket 代理到 `127.0.0.1:8080`）：

```bash
pnpm --dir web dev
```

<details>
<summary>代码检查与测试命令（Linux / macOS & Windows PowerShell）</summary>

**Linux / macOS**：

```bash
pnpm --dir web check
pnpm --dir web check:locales
CGO_ENABLED=0 GOTOOLCHAIN=local gofmt -l cmd internal
CGO_ENABLED=0 GOTOOLCHAIN=local go vet ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test -v ./...
```

**Windows (PowerShell)**：

```powershell
$env:CGO_ENABLED = '0'
$env:GOTOOLCHAIN = 'local'
gofmt -l cmd internal
go vet ./...
go test -v ./...
go build -o bin/nodahub.exe ./cmd/nodahub
```

</details>
