# OrbisHub 开发说明

- `cmd/orbishub` 是单二进制入口。Hub 提供管理 API 和嵌入的 React/Vite 控制台；Agent 通过 `/ws/agent` 携节点 Bearer token 主动连接 Hub。消息格式在 `internal/protocol`，运行指标在 Hub 内存，节点配置与最近上线信息在 SQLite（`internal/db`）。
- 目录分工：`internal/hub` 处理 API、调度和节点会话，`internal/agent` 监管进程并采集流量，`internal/kernel/{spec,singbox,xray}` 定义内核模型及适配器，`internal/acme` 管理证书，`internal/sub` 渲染订阅。`deploy/` 存放两端的 Dockerfile、Compose 文件与 Linux Agent systemd 安装脚本，运行示例见 `README.md`。
- 前端开发：`pnpm --dir web install --frozen-lockfile`、`pnpm --dir web dev`；Vite 代理到 `127.0.0.1:8080`。`make build` 先生成 `web/dist` 再构建 Hub/Agent 共用的可执行文件。已有 dist 时可直接 `go build -o bin/orbishub.exe ./cmd/orbishub`（Windows）。Go 编译、vet、test 均需 dist 存在。
- 管理 API 使用 Bearer JWT。`POST /api/nodes/{id}/reset-token` 断开旧连接并返回完整 Node，不是 token 包装对象。`GET/PUT /api/settings` 返回完整设置；PUT 可只提交变更字段，`traffic_retention_days` 是非负 JSON 整数，`version` 只读。订阅路径按段避开保留路由。安装信息优先使用 `hub_public_url`，未配置才按请求地址推导；只有启用 TrustProxy 才信任转发头。
- 版本号规则：默认版本号单一真源在 `internal/version/version.go`（`var Version = "x.y.z"`），每次代码/功能修改完成后末位版本号递增 1（末位 `0`–`9`，每满 10 次更新进位提升第二位版本号，如 `1.3.0` → `1.3.1` → … → `1.3.9` → `1.4.0`），并在重编二进制后生效。
- Windows 无 CGO 校验（PowerShell）：

  ```powershell
  $env:CGO_ENABLED = '0'
  $env:GOTOOLCHAIN = 'local'
  gofmt -l cmd internal
  go vet ./...
  go test -v ./...
  ```

  格式检查应无输出。使用已安装的 Go，不下载工具链，不启用竞态检测器。仅改后端时复用已有 dist，不重新构建前端。
