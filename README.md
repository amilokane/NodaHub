# NodaHub

NodaHub 是面向小圈子的自托管代理节点与订阅管理平台。同一个 `nodahub` 二进制有两个入口：`hub` 运行嵌入式 Web 控制台、管理 API、SQLite 与订阅服务；`agent` 在节点上下载、配置和监管代理内核。客户端流量走节点，不经过管理面。

- **反向连接**：Agent 持节点令牌主动连接 Hub 的 `/ws/agent`，节点无需向公网开放管理端口；代理入站仍需按协议放行 TCP 或 UDP。
- **多内核与计量**：统一适配 sing-box 和 Xray。Agent 通过本机 Clash API 或 Xray StatsService 采集流量，不依赖 root 抓包。建议非特权用户运行内核并选用高位端口。
- **ACME 证书中心**：集中申请、续期并向节点分发证书。HTTP-01 需要公网 80 端口的 `/.well-known/acme-challenge/` 可达 Hub；DNS-01 可使用 Cloudflare、AliDNS 或 DNSPod。
- **自助订阅**：管理员分配额度、到期日和访问策略。成员用专属订阅链接查看可用节点与用量，或按客户端导出 Mihomo YAML、sing-box JSON、URI 列表及 Base64。订阅 URL 本身就是凭证，泄露后请重置令牌。

### 协议矩阵

| 节点入站 | sing-box 内核 | Xray 内核 |
| --- | --- | --- |
| VLESS、VMess、Trojan、Shadowsocks | 支持 | 支持 |
| Hysteria2、TUIC、AnyTLS | 支持 | — |

节点内核与订阅格式分别选择。XHTTP 是 Xray 专属传输：sing-box 订阅跳过这类节点，Mihomo、URI 和 Base64 保留；实际连接需客户端版本支持相应协议与传输。

### Docker Compose 部署

在有 Docker Compose v2 的 Linux 主机上，从项目根目录运行。先启动 Hub（以下为 Bash）：

```bash
read -rsp '初始管理员密码: ' NODAHUB_ADMIN_PASS; echo
export NODAHUB_ADMIN_PASS
docker compose -f deploy/docker-compose.hub.yml up -d --build
curl -f http://127.0.0.1:8080/healthz
```

Hub 默认仅发布至宿主机回环地址。用反向代理提供 HTTPS，转发 WebSocket Upgrade 并保留 `/ws/agent` 路径。用 `admin` 和初始密码登录，设置 `hub_public_url` 为外部 HTTPS 基址，然后创建节点、复制节点令牌。在节点主机上的项目根目录运行：

```bash
export NODAHUB_HUB_URL=https://hub.example.org
read -rsp '节点令牌: ' NODAHUB_NODE_TOKEN; echo
export NODAHUB_NODE_TOKEN
docker compose -f deploy/docker-compose.agent.yml up -d --build
```

Agent 默认使用宿主网络，不需要逐个映射入站端口。确认控制台显示节点在线后，配置内核和入站，创建用户并分发订阅链接。Agent 需能出站访问 Hub 和内核下载源。两个 Compose 项目分别使用命名卷 `/data` 与 `/agent-data`；升级时保留卷，勿执行 `down -v`。请停服或使用一致性快照备份数据，尤其是 Hub 的数据库、证书和 `config.yaml`，并限制备份的访问权限。

### 二进制与 systemd

使用与操作系统和架构匹配、来源可信的 `nodahub`。在 Hub 主机用专用账户运行（数据目录需可写）：

```bash
./nodahub hub --host 127.0.0.1 --port 8080 --data-dir ./data
```

首次启动未设管理员密码时，会在日志中打印随机密码，请及时修改并保护日志。前台验证 Agent 可运行 `./nodahub agent --hub-url "$NODAHUB_HUB_URL" --node-token "$NODAHUB_NODE_TOKEN"`；不要和 systemd 实例同时连接同一节点。

Linux 节点长期运行可用安装脚本（需 Bash、systemd、root 安装权限）：

```bash
sudo bash deploy/install-agent.sh --bin ./nodahub --hub-url "$NODAHUB_HUB_URL" \
  --node-token "$NODAHUB_NODE_TOKEN" --data-dir /var/lib/nodahub-agent
journalctl -u nodahub-agent -f
sudo bash deploy/install-agent.sh --bin ./nodahub.new   # 升级，沿用原配置
sudo bash deploy/install-agent.sh --uninstall          # 移除服务、凭证及程序，保留数据
```

不指定 `--bin` 时，脚本按架构使用脚本同目录下的 `nodahub-linux-amd64` 或 `nodahub-linux-arm64`，不下载可执行文件。服务以 `nodahub-agent` 用户运行；节点令牌保存在仅 root 可读的 `/etc/nodahub-agent.env`。

### 常用设置

优先级：命令行参数 > 环境变量 > 数据目录下 `config.yaml` > 默认值。

| 环境变量 | 作用 / 默认值 |
| --- | --- |
| `NODAHUB_DATA_DIR` | 二进制默认 `./data`（Hub）、`./agent-data`（Agent） |
| `NODAHUB_HOST`、`NODAHUB_PORT` | Hub 监听地址和端口，默认 `0.0.0.0`、`8080` |
| `NODAHUB_ADMIN_USER`、`NODAHUB_ADMIN_PASS` | 仅初始化管理员时使用，用户名默认 `admin` |
| `NODAHUB_JWT_SECRET` | Hub 签名密钥；未指定时自动生成并写入配置文件 |
| `NODAHUB_TRUST_PROXY` | 默认 `false`；仅在 Hub 只能由可信代理访问且代理覆盖转发头时启用 |
| `NODAHUB_HUB_URL`、`NODAHUB_NODE_TOKEN` | Agent 必填：Hub 基址（不含 `/ws/agent`）与本节点令牌 |
| `NODAHUB_HEARTBEAT_INTERVAL`、`NODAHUB_TRAFFIC_INTERVAL` | 心跳与流量上报间隔，均默认 `10s` |

### 本地开发与校验

使用本机 Go 1.27、Node.js 24 和 pnpm。全新检出需先构建前端：`web/dist` 通过 `go:embed` 打入程序。以下为 PowerShell；已有 dist 且只改后端时跳过两条 pnpm 命令。

```powershell
$env:CGO_ENABLED = '0'
$env:GOTOOLCHAIN = 'local'
pnpm --dir web install --frozen-lockfile
pnpm --dir web build
go build -o bin/nodahub.exe ./cmd/nodahub
gofmt -l cmd internal
go vet ./...
go test -v ./...
```

前端热更新使用 `pnpm --dir web dev`，开发代理指向 `127.0.0.1:8080`。有 GNU Make 的环境也可用 `make build` 完成前后端构建。
