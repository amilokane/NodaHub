# NodaHub

**自托管代理节点与订阅管理平台。** Hub 负责管理、配置和计量，Agent 由节点主动连接 Hub；订阅用户的数据流量不经过 Hub。

### 功能概览

- **集中管理**：节点、sing-box 与 Xray 内核、入站、证书、用户、额度和访问策略。
- **节点监控**：在线状态、系统资源、流量、延迟、连通性检查和回程路由。
- **订阅分发**：Mihomo、sing-box、Egern、Surge、Loon、URI 和 Base64。
- **自动证书**：使用 ACME HTTP-01 或 DNS-01 申请和续期，并向节点分发。
- **可靠计量**：逐用户流量采集、周期重置、重复上报去重和离线补报。
- **反向连接**：Agent 使用 Bearer 令牌主动连接 Hub 的 WebSocket。管理面无需对节点开放入站端口。

协议支持随内核而异。VLESS、VMess、Trojan 和 Shadowsocks 支持 sing-box 与 Xray。Hysteria2、TUIC 和 AnyTLS 支持 sing-box。XHTTP 是 Xray 专属传输，sing-box 格式会跳过这类节点。

## Linux 一键安装 Hub

适用于准备作为公网入口的 Linux 服务器。开始前准备一个指向服务器的域名，并确认 TCP 80、443 入站可达。服务器需安装 Docker、Docker Compose v2、curl、tar 和 openssl。安装脚本会从 GitHub 下载源码、本地构建 Hub 和控制台，并用 Caddy 自动申请 HTTPS 证书。

将 `hub.example.com` 换成你的域名，复制运行：

~~~bash
curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install.sh | sudo bash -s -- hub.example.com
~~~

脚本会创建 Hub、Caddy 容器和持久化数据卷，并生成初始管理员密码。保存终端打印的密码，然后访问脚本输出的 HTTPS 地址，以 `admin` 登录。安装目录默认是 `/opt/nodahub`，Hub 仅绑定本机 8080 端口。

脚本只在全新安装目录中安装。若该路径已存在，安装器会拒绝继续。换位置可指定安装目录：

~~~bash
curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install.sh \
  | sudo env NODAHUB_INSTALL_DIR=/srv/nodahub bash -s -- hub.example.com
~~~

`.env` 和 Docker 命名卷中保存了凭据、数据库和证书。限制这些文件及备份的访问。

## 安装节点 Agent

登录 Hub 控制台，创建节点并复制完整令牌。在已安装 Docker 和 Compose v2 的 Linux 节点上运行：

~~~bash
curl -fsSL https://raw.githubusercontent.com/amilokane/NodaHub/main/deploy/install-agent-docker.sh \
  | sudo bash -s -- https://hub.example.com
~~~

脚本会在终端隐藏提示输入令牌。Agent 安装器从源码构建容器并使用宿主网络，通常无需单独映射代理端口。创建或启动入站后，按所选协议开放节点防火墙的 TCP 或 UDP 端口。安装完成后，回到控制台确认节点在线。

也可通过 Linux systemd 安装 Agent 二进制。准备 Linux amd64 或 arm64 的 `nodahub` 可执行文件后运行：

~~~bash
sudo bash deploy/install-agent.sh \
  --bin ./nodahub \
  --hub-url https://hub.example.com \
  --node-token '粘贴完整节点令牌'
~~~

Agent 以专用非 root 用户运行。systemd 仅授予 traceroute 所需的 `CAP_NET_RAW` 能力。配置保存在 `/etc/nodahub-agent.env`，数据放在 `/var/lib/nodahub-agent`。升级时向同一脚本提供新二进制并保留数据目录。卸载时运行 `sudo bash deploy/install-agent.sh --uninstall`。

## HTTPS、代理和订阅路径

快速安装方式通过 Caddy 自动提供 HTTPS，要求域名解析正确且 TCP 80、443 从公网可达。

自行配置反向代理时，代理需要支持 WebSocket Upgrade。将 `hub_public_url` 设为外部 HTTPS 基址。控制台可部署在子路径，例如 `https://example.org/tools/hub/`。代理可保留 `/tools/hub` 前缀，也可剥离前缀再转发给 Hub。发布子路径时，要将该路径下的所有请求转发，包括 `/tools/hub/ws/agent`。

HTTP-01 证书验证需要 `/.well-known/acme-challenge/` 到达 Hub，DNS-01 则需要填写对应服务商的凭据。旧的共享密码 Shadowsocks 入站升级时会转换为 SS2022 并轮换服务器密钥，用户须刷新订阅并确认客户端支持该加密方式。

## 更新与备份

先备份 Hub 数据，再更新 Hub，最后更新 Agent。升级现有 Shadowsocks 入站时，通知用户重新导入订阅。

用 Docker Compose 部署时，在仓库目录更新源码后运行：

~~~bash
docker compose -f deploy/docker-compose.hub.yml up -d --build
~~~

快速安装器保存的是发布源码快照，没有 Git 元数据。升级时先备份 `/opt/nodahub/.env` 和 Hub 数据卷，再到对应版本中重新下载发布包并替换源码文件。替换后重新构建和启动：

~~~bash
cd /opt/nodahub
docker compose --env-file .env -f deploy/docker-compose.quickstart.yml up -d --build
~~~

仅重复执行上述 Compose 命令不会下载新版本源码，因此不能代替发布包替换。数据卷会保留，升级前仍应完成备份。

请保留 `hub-data`、`agent-data`、Hub 数据目录和配置文件。**不要运行 `docker compose down -v`**，它会删除命名卷中的数据。Hub 数据含 SQLite 数据库、证书、订阅密钥和配置，应使用权限受控的备份。

自建 Docker Compose Hub 可运行：

~~~bash
git clone https://github.com/amilokane/NodaHub.git
cd NodaHub
read -rsp '初始管理员密码: ' NODAHUB_ADMIN_PASS; echo
export NODAHUB_ADMIN_PASS
docker compose -f deploy/docker-compose.hub.yml up -d --build
~~~

使用可信反向代理提供 HTTPS 并转发 WebSocket Upgrade。设置 `hub_public_url` 为公开的 Hub 基址。节点 Compose 需设置 `NODAHUB_HUB_URL` 和 `NODAHUB_NODE_TOKEN`。

## 可选 Linux 主机调优

如需控制拥塞算法和网络队列，Agent 所在的 Linux 宿主机需安装 iproute2 并运行独立的调优服务：

~~~bash
sudo bash deploy/install-tuning.sh
~~~

该脚本默认使用 systemd Agent 安装器创建的账户组和主机二进制。Docker Agent 还需加入调优服务专用组，并只读挂载 `/run/nodahub-tuning` 套接字。变更前的主机设置会保留为恢复记录，未获得 Hub 确认的变更会自动回滚。

## 常用环境变量

优先级为命令行参数、环境变量、数据目录下 `config.yaml`、程序默认值。

| 变量 | 用途 | 默认值 |
| --- | --- | --- |
| `NODAHUB_DATA_DIR` | Hub 或 Agent 数据目录 | Hub 为 `./data`，Agent 为 `./agent-data` |
| `NODAHUB_HOST`、`NODAHUB_PORT` | Hub 监听地址与端口 | `0.0.0.0:8080` |
| `NODAHUB_ADMIN_USER`、`NODAHUB_ADMIN_PASS` | 首次初始化管理员 | `admin`、随机密码 |
| `NODAHUB_JWT_SECRET` | JWT 签名密钥 | 自动生成并保存 |
| `NODAHUB_TRUST_PROXY` | 是否信任反向代理转发头 | `false` |
| `NODAHUB_HUB_URL`、`NODAHUB_NODE_TOKEN` | Agent 的 Hub 基址和令牌 | 必填 |
| `NODAHUB_HEARTBEAT_INTERVAL` | Agent 心跳间隔 | `10s` |
| `NODAHUB_TRAFFIC_INTERVAL` | Agent 流量上报间隔 | `10s` |

月度重置按 UTC 日历周期计算。重置日为 `0` 时关闭；设为 29、30 或 31 时，短月份按月底处理。

## 本地开发

需要 Go 1.27、Node.js 24 和 pnpm。Hub 使用 `go:embed` 内嵌 `web/dist`，全新检出时先构建前端资源：

~~~bash
pnpm --dir web install --frozen-lockfile
pnpm --dir web build
go build -o bin/nodahub ./cmd/nodahub
go vet ./...
go test ./...
~~~

开发前端可运行 `pnpm --dir web dev`，Vite 将 API 和 WebSocket 请求代理到 `127.0.0.1:8080`。已有 `web/dist` 且只修改后端时，可跳过前端安装和构建。
