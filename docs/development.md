# Game Link（鸽链）开发与测试指南

> 面向贡献者与想从源码构建、运行测试的人。用户使用说明见 [README.md](../README.md)，协议契约见 [protocol.md](protocol.md)。
> 本文所有命令都在仓库根目录执行；示例只使用占位符，不包含任何真实的服务器地址、域名、密钥或个人路径。

## 1. 环境要求

| 用途 | 要求 |
|---|---|
| 根模块（服务端、客户端核心、共享包） | Go **1.27.5**（版本固定在 `go.mod` 与 `scripts/bootstrap-go.ps1`）；Windows 下可用 PowerShell 7（`pwsh`）与自带解压能力 |
| Windows 图形客户端（`desktop/`） | 见 `desktop/` 内的 README/脚本或下文「图形客户端」小节；需要 Node.js 与 Wails v2 工具链，具体版本以 `desktop/` 内声明为准 |
| 服务端容器镜像（可选） | Docker 20.10+ 与 Compose v2（仅部署/构建镜像时需要） |
| 运行测试 | 不需要外网或真实服务器：单元测试使用回环地址与合成测试向量 |

模块路径：`github.com/game-link/game-link`；协议版本 `1`，ALPN `gamelink/1`；固定依赖 `github.com/quic-go/quic-go v0.67.0`。**不要擅自升级 quic-go 或 Go 版本**，除非全队协调并重跑传输实测。

## 2. 工具链与包装脚本（Windows）

系统 PATH 不要求有 Go。仓库自带脚本把固定版本工具链装到被 `.gitignore` 忽略的 `.tools/`，并把模块缓存、构建缓存、临时目录也隔离在工作区内：

| 脚本 | 作用 |
|---|---|
| `scripts/bootstrap-go.ps1` | 下载 `go1.27.5.windows-amd64.zip`，校验官方 SHA-256 后解压到 `.tools/go`；幂等，`-Force` 强制重装 |
| `scripts/go.ps1 <args>` | 用 `.tools/go` 执行任意 `go` 命令；设置 `GOROOT`、`GOTOOLCHAIN=local`、`GOPATH=.tools/gopath`、`GOCACHE=.tools/gocache`、`GOTMPDIR=.tools/tmp`、`GOTELEMETRY=off`、`GOSUMDB=sum.golang.google.cn`（若环境已有 `GOSUMDB` 则尊重之） |
| `scripts/check.ps1` | 本地质量门：`gofmt -l`（仅根模块包目录）+ `go vet ./...` + `go test ./...` + `go build ./...` |

首次准备（或 `.tools/` 被清理后）：

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File scripts/go.ps1 version      # 期望输出 go version go1.27.5 windows/amd64
```

日常命令：

```powershell
pwsh -NoProfile -File scripts/go.ps1 test ./...                 # 根模块全部测试
pwsh -NoProfile -File scripts/go.ps1 test -count=1 ./pkg/...    # 跳过测试缓存重跑共享包
pwsh -NoProfile -File scripts/go.ps1 vet ./...                  # 静态检查
pwsh -NoProfile -File scripts/go.ps1 build ./...                # 构建根模块全部包与命令
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -o .tools/bin/gamelink-server.exe ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -o .tools/bin/gamelink-client.exe ./cmd/gamelink-client
pwsh -NoProfile -File scripts/check.ps1                         # 一键质量门（exit 0 为通过）
```

说明：

- `scripts/go.ps1` 可在任意当前目录调用（例如在 `desktop/` 内调用 `../scripts/go.ps1`），脚本内部会定位仓库根。
- `.tools/` 永远不提交；二进制产物请输出到被忽略的目录（如 `.tools/bin/`、`bin/`、`dist/`），不要提交带本机路径的构建产物。
- `GOSUMDB=sum.golang.google.cn` 是官方校验和数据库镜像（`sum.golang.org` 在部分网络不可达）。如你的网络访问不了它，可在当前 shell 设置 `$env:GOSUMDB = 'sum.golang.org'`、`$env:GOPROXY = '<你的模块代理>'` 后重新运行 `go.ps1`；脚本不会覆盖已设置的 `GOSUMDB`。
- **对外分发/发布构建一律加 `-trimpath`**（服务端、客户端 CLI 与桌面 Wails 构建统一使用；CI 同样如此），避免把构建机绝对路径、用户目录或模块缓存路径等字符串写进二进制。本地临时构建产物也只放到被忽略的目录（如 `.tools/bin/`、`bin/`、`dist/`），**不要落在仓库根目录**；发布包只收录发布清单明确列出的交付物，不打包被忽略的临时二进制、缓存或工具链。

## 3. Linux / macOS / CI

安装 Go 1.27.5 后，在仓库根直接使用同名命令即可，效果等价：

```bash
go version
go test ./...
go vet ./...
go build ./...
go build -trimpath -ldflags "-s -w" -o bin/gamelink-server ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
```

GitHub Actions 工作流位于 [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)，包含四个作业：

| 作业 | 运行器 | 内容 |
|---|---|---|
| `go` | `ubuntu-latest` | `actions/setup-go`（`go-version-file: go.mod`）→ `gofmt -l`（根模块全部包目录）→ `go vet ./...` → `go test -count=1 ./...` → 以 `-trimpath -ldflags "-s -w"` 构建 `bin/gamelink-server` 与 `bin/gamelink-client` 并打印版本 |
| `race` | `ubuntu-latest` | `go test -race -count=1 ./...`（Linux 具备 C 工具链；补足本机 Windows 无法运行竞态检测的缺口） |
| `desktop` | `windows-latest` | Node 22 + Go（`desktop/go.mod`）→ `go install .../wails@v2.17.4` → 前端 `npm ci`/`npm test`/`npm run build` → 桌面 `gofmt`/`go vet`/`go test` → `wails build -clean -platform windows/amd64 -o GameLink.exe -s -skipbindings -trimpath -v 1` → 复制到 `dist/GameLink.exe` 并上传未签名 CI 产物（保留 7 天） |
| `docker` | `ubuntu-latest` | `docker build --build-arg VERSION=0.1.1 -f deploy/Dockerfile -t gamelink-server:ci .` 并 `docker run --rm gamelink-server:ci version`（期望 `gamelink-server 0.1.1 (protocol v1)`；只构建验证，不推送。Dockerfile 默认 `ARG VERSION=0.1.1`，模板默认监听 `8443/udp`，见 [`deploy-docker.md`](deploy-docker.md)） |

工作流文件已在本地做 YAML 解析检查；**本机无法运行 GitHub Actions，首次实际运行结果以 GitHub Actions 为准**。Linux 作业同时会编译并运行仅 Unix 的属主保留测试（`server/init_owner_unix_test.go`）；`desktop/` 是独立 module，根模块的 `go test ./...`、`go build ./...` 不覆盖它。

## 4. 仓库结构与职责边界

```text
.
├── go.mod / go.sum                 根模块（基础架构师维护，依赖变更需协调）
├── README.md                       中文总览
├── docs/                           中文文档（protocol.md 为协议契约，其余由文档与发布工程师维护）
│   ├── protocol.md                 协议与共享基础规范 v1（权威）
│   ├── architecture.md             架构说明
│   ├── deploy-docker.md            Docker / Compose 部署（当前默认 8443/udp，无 cap_add）
│   ├── deploy-systemd.md           systemd 部署（原生仍默认 443/udp）
│   ├── security.md                 安全说明与加固清单
│   ├── development.md              本文件
│   ├── release.md                  发布清单与发布说明（当前 v0.1.1：版本、产物、校验值、验证边界）
│   ├── release-v0.1.1.md           v0.1.1 简版发布说明
│   ├── release-v0.1.0.md           v0.1.0 发布清单与说明（历史存档）
│   ├── final-acceptance.md         v0.1.0 最终集成验收报告（历史记录，不适用于 v0.1.1）
│   ├── final-acceptance-v0.1.1.md  v0.1.1 最终集成验收报告（当前；提交/验证/发布交接）
│   ├── server-test-agent-brief.md  v0.1.0 Linux 实机测试任务书（历史；顶部指向 v0.1.1 复测任务书）
│   ├── server-retest-v0.1.1.md     v0.1.1 Linux 聚焦复测任务书（A1/A2、D3、D4、B1–B8 默认 8443、C/E）
│   └── faq.md                      常见问题
├── pkg/
│   ├── zbase32/                    z-base-32 编解码
│   ├── protocol/                   帧、消息、ID、错误码、密钥签名、限额、数据报与重组器
│   ├── invite/                     邀请码编解码、校验和、有效期
│   ├── config/                     ServerConfig、ClientConfig、ClientSecrets、RateLimits
│   └── transport/                  自签证书、固定指纹 TLS、TOFU、QUIC 参数
├── server/                         服务端实现包
├── cmd/gamelink-server/            服务端入口（init / run 等子命令）
├── client/                         客户端核心实现包（CLI 与 GUI 共用）
├── cmd/gamelink-client/            客户端核心测试 CLI
├── desktop/                        Windows 图形客户端（Wails v2.17.4，独立 Go module desktop/go.mod；前端在 desktop/frontend）
├── deploy/                         Dockerfile、Dockerfile.dockerignore、docker-compose.yml、gamelink-server.service、server.example.json、data/（运行期卷，忽略生成物）
├── tests/                          端到端 / 安全测试（QA）与 QA-REPORT.md
├── scripts/                        bootstrap-go.ps1、go.ps1、check.ps1
├── .github/workflows/ci.yml        CI（Linux Go 测试/构建/race、Windows 桌面构建、Docker 镜像构建）
├── LICENSE / SECURITY.md           MIT 许可证与安全披露策略
├── .tools/                         本地工具链与缓存（被忽略，不提交）
└── .agent-teams/                   协作状态（被忽略，不提交）
```

只修改自己负责的目录：

- `pkg/*` 是共享契约，导出 API 变更必须向后兼容并同步 `docs/protocol.md` 与测试；需要新增导出能力时先与维护者协调。
- 服务端实现（`server/`、`cmd/gamelink-server/`、`deploy/`）与客户端核心（`client/`、`cmd/gamelink-client/`）分离；GUI 只调用客户端核心，不复制协议逻辑。
- 行为、状态机、错误语义以 [`protocol.md`](protocol.md) 为准；发现实现与协议不一致时报告并修复对应测试，不各自私改共享包。
- 文档中的命令必须能在当前仓库复现；无法实跑验证的内容（例如本机没有 Docker）要明确标注「未实跑」。

## 5. 测试

### 5.1 测试分层

| 层 | 位置 | 覆盖 |
|---|---|---|
| 共享包单元测试 | `pkg/*` | z-base-32、帧编码/上限、消息 JSON、密钥派生与签名向量、邀请码已知答案向量与校验和、配置默认值/校验、证书指纹固定与 TOFU、回环 QUIC 控制流与数据报 |
| 服务端测试 | `server/*_test.go` | 认证、房间/服务/邀请码/成员/踢人状态机、权限矩阵、TCP/UDP 中继、限流、恶意输入不崩溃、状态持久化与恢复 |
| 客户端核心测试 | `client/*_test.go` | 配置与密钥存储、邀请码导入、回环监听边界、多网络隔离、TCP/UDP 本地转发、重连与房主离线 |
| 端到端 / 安全测试 | `tests/`、各包集成测试 | 未授权建房、错误/过期/已更换邀请码、成员越权、跨房间、同机多网络同端口并行、踢人/吊销、重启恢复、资源上限；模拟游戏回显 |
| 桌面端 | `desktop/` | 前端构建、绑定层、单 exe 启动；详见 `desktop/` 内说明 |

运行全部根模块测试并禁用测试缓存：

```powershell
pwsh -NoProfile -File scripts/go.ps1 test -count=1 ./...
```

只跑某包或某测试（示例）：

```powershell
pwsh -NoProfile -File scripts/go.ps1 test ./pkg/invite/... -v
pwsh -NoProfile -File scripts/go.ps1 test ./server/... -run TestName -v
```

### 5.2 命令行速查与本地联调

> 下表是两个可执行文件的**命令面约定**（由服务端/客户端核心实现提供）。发布审计阶段会用实际二进制逐一核对 `--help` 与行为并补全示例输出；若与你的构建不一致，以 `--help` 为准并反馈文档问题。服务端生产部署请使用 [deploy-systemd.md](deploy-systemd.md) 或 [deploy-docker.md](deploy-docker.md)。

**`gamelink-server`**（子命令：`init`、`run`、`healthcheck`、`version`、`help`）

| 子命令 | 主要旗标 | 说明 |
|---|---|---|
| `init` | `--config`（默认 `server.json`）、`--cert`（`certs/server.crt.pem`）、`--key`（`certs/server.key.pem`）、`--state`（`data/state.json`）、`--no-state`、`--listen`（二进制默认 `0.0.0.0:443`；Docker 流程必须显式 `--listen 0.0.0.0:8443`，见 [`deploy-docker.md`](deploy-docker.md)）、`--server-name`（`Game Link Relay`）、`--force`、`--rotate-host-key` | 生成建房密钥、派生公钥、自签 Ed25519 证书与配置；stdout 打印指纹、`host_key_id` 与建房密钥（仅此一次），不落盘建房密钥；首次 `init` 写出配置 `0644`、证书 `0644`、私钥 `0600`，自动创建 `certs/` 目录，不写状态文件；新建文件属主/属组为执行者。路径相对进程工作目录（可用绝对路径）。目标已存在时默认拒绝：`--force` 重写配置/证书/私钥（不动状态文件，自定义 limits/rate_limits 重置）；`--rotate-host-key --config <配置>` 只更新 `host_public_key`（不动证书/私钥/状态）。覆盖写已有文件时**保留原权限位**（读不到时回退 `0644`）；Unix 上若能保留属主（root，或执行者为原文件属主并可保留原属组）则一并保留原属主/属组，否则 **fail-closed：报错退出（退出码 1）、清理临时文件且不替换原文件**（`--rotate-host-key` 前缀 `init: rotate-host-key: update config:`；`--force` 逐文件原子，配置步失败时证书/私钥可能已先被替换）；Windows 不保留 POSIX 属主。`--force` 的证书/私钥按 `0644`/`0600` 重写（属主可保留时保持原样）。`--rotate-host-key` 与 `--force` 及其他显式旗标互斥（用法错误退出码 2）。`--no-state` 为纯内存模式 |
| `run` | `--config`（默认 `server.json`）、`--listen`、`--log-level`（`debug`/`info`/`warn`/`error`） | 前台运行服务端；`SIGINT`/`SIGTERM` 优雅停机（通知已认证会话、落盘状态后退出码 0）。日志走 stderr |
| `healthcheck` | `--config`、`--addr`（默认由 `listen` 推导回环地址+同端口）、`--timeout`（默认 `5s`） | 用配置证书指纹固定 TLS 连本机 QUIC 做 `HELLO`+`PING`，成功退出 0，否则 1；供容器 `HEALTHCHECK` 与运维使用 |
| `version` | — | 输出版本 |

**`gamelink-client`**（以下按当前二进制帮助输出核对；全局旗标 `--data-dir DIR` 必须写在子命令前，`--json` 输出机器可读结果；退出码：`0` 成功、`1` 失败、`2` 用法错误、`3` 指纹待确认）

| 子命令 | 用法（约定） | 说明 |
|---|---|---|
| `version` | `gamelink-client version` | 输出版本 |
| `host add` | `host add --server ADDR --host-key glhost_... [--fingerprint <64hex> \| --yes]` | 登记服务器与建房密钥（存入 DPAPI）；首次连接只取指纹，不发凭据；`--fingerprint` 必须与实测一致才固定，`--yes` 为交互确认；未确认时退出码 3 并打印待确认指纹 |
| `host trust` | `host trust --server ADDR [--fingerprint <64hex> \| --yes]` | 核对并固定首次指纹 |
| `host create` | `host create --server ADDR --name NAME` | 新建房主网络（随机 `network_id`、分配 `127.77.x.y`） |
| `service add` / `service rm` | `service add --network ID --name NAME --protocol tcp\|udp --local-port P --external-port P [--service-id ID]`；`service rm --network ID --service-id ID` | 添加/更新或删除服务声明；房主离线时仅改本地，连接后对账 |
| `invite new` / `invite show` | `invite new --network ID --ttl 1d\|3d\|7d\|never`；`invite show --network ID` | 生成/更换邀请码并登记哈希与有效期，打印 `GLI1-...`；`invite show` 重新编码当前邀请码并提示是否过期 |
| `members list` / `member kick` | `members list --network ID`；`member kick --network ID --member-id ID` | 列出成员 / 踢出成员（输出包含「踢人只吊销该设备，不吊销邀请码；如需阻断旧邀请码请尽快更换邀请码」提示） |
| `room close` | `room close --network ID` | 删除服务端房间，作废当前邀请码与墓碑；本地档案保留，重新 `run` 会重建房间，但需重新 `invite new` |
| `network rm` | `network rm --network ID` | 停止并删除本地网络档案与对应密钥（不影响服务端房间本身；房主侧删除服务端房间用 `room close`） |
| `member import` | `member import --device-name NAME [--network-name NAME] --code CODE`，或把邀请码作为位置参数直接给出 | 解码→预检（过期仅提示）→固定指纹拨号→成员加入/恢复→保存→在 `127.77.x.y` 建立回环监听；失败不改本地 |
| `run` | `run [--network ID ...] [--timeout 15s]` | 前台运行映射：缺省运行全部 `enabled` 且未被本地标记失效（被踢/需新邀请码/房间关闭）的网络；`--network` 可重复，只运行指定网络。保持端口映射并打印状态/事件（房主离线、被踢等）；`Ctrl+C` 退出并释放监听。加 `--json` 时先输出一行启动摘要 JSON，随后按行输出事件（NDJSON） |
| `status` | `status`（可配 `--json`） | **离线**查看本地保存的服务器、网络、回环 IP 与失效标志（不发连接，也不代表当前在线/监听状态；确认在线或监听情况请用 `run` 输出或 API `Status`）。`--json` 输出 `{data_dir, secret_store, hosts[], networks[]}` |

客户端数据目录（`--data-dir`）默认值：Windows `%APPDATA%\GameLink`；Linux `$XDG_CONFIG_HOME/game-link`（未设置时为 `~/.config/game-link`）。目录内：`config.json`（非敏感 `ClientConfig`）、`secrets.dat`（Windows 下经 DPAPI 加密的 `ClientSecrets`，实测密文以 `GLDPAPI1` 开头、不含明文密钥；非 Windows 仅测试回退为 0600 的 `secrets.json`）、`state.json`（客户端本地标志：被移出/需新邀请码/房间关闭，非敏感）。文档不给出任何真实用户路径。

**客户端核心 Go API（供 GUI 与自动化调用，CLI 与桌面绑定层共用同一 `Manager`）**

- 构造与生命周期：`client.NewManager(client.Options{DataDir: ...}) (*Manager, error)`；`Options` 还支持 `InviteInvalidGrace`（默认 15 秒；显式负值禁用）与测试用 `Now` 时钟注入——仅当**已有历史成员身份**的自动恢复中 `MEMBER_RESUME` 未命中并回退 `MEMBER_JOIN` 得到 `INVITE_INVALID` 时，在该宽限内按可重试瞬态继续重试，宽限耗尽后的下一次 `INVITE_INVALID` 才进入终态；首次导入/首次加入仍立即终态（详见 [architecture.md](architecture.md) 第 5.3 节）。还有 `Close()`、`DataDir()`、`SecretStoreName()`。
- 服务器档案（房主视角）：`AddHostServer(rawAddress, hostKey)`、`RenameHostServer(rawAddress, remarkName)`、`RemoveHostServer(rawAddress)`（仅未被任何房主网络引用；被引用返回 `HOST_IN_USE`，不存在 `HOST_NOT_FOUND`；同时清除加密存储中的建房密钥与待确认指纹）、`ChangeHostServerAddress(oldRaw, newRaw)`（仅未被引用；迁移已固定指纹、备注名与建房密钥，旧待确认指纹作废、需重新核对；错误码 `HOST_IN_USE` / `HOST_EXISTS` / `HOST_NOT_FOUND` / `INVALID_ARGUMENT`）、`HostInfo(rawAddress)` / `HostInfos()`、`ProbeHostFingerprint` / `PendingHostFingerprint` / `ConfirmHostFingerprint`。相关常量 `client.ErrCodeHostInUse = "HOST_IN_USE"`、`client.ErrCodeHostExists = "HOST_EXISTS"`。
- 网络与服务：`CreateHostNetwork`、`SetService`、`DeleteService`、`RemoveNetwork`、`StartNetwork`、`ConnectNetwork`、`WaitReady`、`StopNetwork`、`StartEnabled`。
- 邀请与成员：`GenerateInvite`、`CurrentInvite`、`PreviewInvite`、`ImportInvite`、`Members`、`KickMember`、`RefreshRoom`、`CloseRoom`。
- 状态与订阅：`Status(networkID)`、`Statuses()`、`Subscribe()`、`Unsubscribe(ch)`。

> 房主管理命令（`host`/`service`/`invite`/`member`/`members`/`room`）是「一次性连接—执行—退出」。当某个网络的房主 `run` 正在运行时，不要对同一服务器再执行其他房主管理命令，否则新会话会按协议接管并顶掉正在运行的房主会话。

**本地联调示例（思路；临时数据只放在被忽略的目录，密钥用完即弃）**

1. 构建两个二进制到 `.tools/bin/`（见第 2 节命令）；准备两个临时客户端数据目录（例如 `.tools/tmp/host-data` 与 `.tools/tmp/member-data`）和一个临时服务端目录 `.tools/tmp/relay`。
2. 在 `.tools/tmp/relay` 中执行 `gamelink-server init --listen 127.0.0.1:18443 --state state.json`（高位临时端口，避免 443 特权与端口冲突），记下 stdout 的建房密钥与指纹；启动 `gamelink-server run --config server.json`。
3. 房主侧：`gamelink-client --data-dir .tools/tmp/host-data host add --server 127.0.0.1:18443 --host-key <建房密钥> --fingerprint <init 输出的指纹>` → `host create --server 127.0.0.1:18443 --name 测试网络` → 记下网络 ID → `service add --network <网络ID> --name EchoTCP --protocol tcp --local-port <本机测试回声端口> --external-port 25565`（UDP 同理再加一条）→ `invite new --network <网络ID> --ttl 1d`，记下 `GLI1-...`。
4. 成员侧：`gamelink-client --data-dir .tools/tmp/member-data member import --device-name 测试成员 --code "<邀请码>"`；双方 `run` 后连接 `127.77.x.y:25565` 验证 TCP/UDP 回显（回环地址以 `status` 或导入输出为准；`status` 只读本地档案，在线/监听情况看 `run` 输出）。
5. 测试结束停止进程并删除 `.tools/tmp/` 下的临时数据；不要把临时密钥、配置或日志留在被追踪的文件里。

**同机模拟「多网络 / 多成员」的注意事项**：

- 要模拟「同一个成员加入两个网络」，请把两张邀请码都导入**同一个 `--data-dir`**（同一个 Manager）：客户端会为两个网络分别分配 `127.77.0.1`、`127.77.0.2`，相同对外端口可在不同回环 IP 上并行监听（这正是同机多网络同端口隔离的场景）。
- 若改用第三个数据目录，它会被视为**另一台设备**，同样默认取 `127.77.0.1`；若它与第一个成员在同一对外端口上监听，会发生端口冲突：客户端不会因此离线，但该服务的 `listen_errors` 会显示端口占用、`Listening=false`，本机无法同时监听同一回环 IP 的同一端口。用第三个数据目录模拟「第二个新成员」时，请让它加入使用**不同对外端口**的网络/服务，或先停掉第一个成员的 `run`。真实的不同电脑之间（各自 `127.77.0.1` 在不同主机上）不存在此限制。

自动化集成测试不依赖手工步骤：它们用 `pkg/transport` 与 `client`/`server` 包在回环地址上直接拉起服务端与客户端，利用系统分配的临时端口避免冲突。

### 5.3 复现质量门

提交前至少运行：

```powershell
pwsh -NoProfile -File scripts/check.ps1
```

`check.ps1` 只覆盖根模块（`gofmt`、`go vet`、`go test`、`go build`）。若修改了 `desktop/`，还需按其说明单独构建与测试。CI 会运行同样的检查。

**当前验证边界（v0.1.1，如实披露）**：

- `deploy/` 下的 Dockerfile、`docker-compose.yml` 与 systemd unit 是在 Windows 开发环境中编写的部署模板。v0.1.0 的真实 Linux 实机测试暴露了 **D1**：Docker 在非 root + host 网络下用 `cap_add: [NET_BIND_SERVICE]` 无法绑定 443/udp。**v0.1.1 的 Docker 默认模板已改为 `8443/udp`、移除 `cap_add`、由 `init --listen 0.0.0.0:8443` 写入配置**；该修订在 Windows 上通过 `gofmt`/`vet`、`./cmd/gamelink-server/... ./server/...` 测试、QA10/负向变异与 PyYAML 静态断言，但**尚未在真实 Linux Docker 主机上构建/启动实跑**（本机无 Docker CLI/WSL 发行版）。systemd unit 与二进制 `init` 默认 `0.0.0.0:443` 未变，也未在本机真实 systemd 实跑。Linux 测试机按 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md) 复测 B1–B8（默认 8443）与 C 抽检；首次部署请按部署文档逐项验证。
- 覆盖写文件的属主保留逻辑：平台无关的决策与失败原子性测试（`server/owner_test.go`）已在 Windows 通过；仅 Unix 的真实文件系统属主测试（`server/init_owner_unix_test.go`：root 分支、普通用户分支、失败中止）v0.1.1 未改动，当前 Windows 开发环境不编译/不执行，只做了 Linux 交叉编译与 `go vet`；由复测任务书 A5 建议回归（`go test ./server/ -run 'TestInit|TestPreserveOwner' -count=1`，root 与普通用户各一次）。
- `go test -race` 需要 CGO/GCC，当前 Windows 开发环境没有可用的 C 工具链（`CGO_ENABLED=0` 时 `go: -race requires cgo`），**未运行竞态检测**；v0.1.1 在无 `-race` 条件下修复了 D4 的测试同步竞态，并在 Windows 上以 `-count=20` 多轮通过两个重连测试；Linux 上的 `go test -race -count=1 ./...` 与 D4 多轮仍由复测任务书 A2/A4 执行。
- 客户端核心的非 Windows 密钥存储回退（`file-test-fallback` 的 `secrets.json`，0600、`GLFILE1` 魔数）只用于自动化测试，不提供 DPAPI 保护。v0.1.1 的 D3 测试修复按平台区分：Windows 继续严格断言 DPAPI 的 `secrets.dat`；Linux 分支（测试回退 `secrets.json`）在 Windows 无法运行，只做了 Linux 交叉编译/vet/文件集检查，需 Linux 复测 A3 实际通过。
- 桌面端（v0.1.1）：自动化证据为真实 `server` 进程 + 真实 `client.Manager` 经 `App` 绑定方法的 Go 集成测试（v0.1.0 建立），以及 exe 重建后的版本资源（`0.1.1` / `0.1.1.0`）、图标、大小与 SHA-256 核对；`desktop/scripts/check.ps1` 与 `-SkipInstall` 重建 exit 0。**真实 WebView2 桌面窗口的自动启动与点击流程仍未完成验证**（未绕过 SmartScreen），需人工复核。`desktop/screenshots/mock-preview/` 是浏览器 TS Mock 预览，不是真实运行截图。
- CI 工作流（[`.github/workflows/ci.yml`](../.github/workflows/ci.yml)）：本地仅做 YAML/静态检查，**未实际运行 GitHub Actions**；其中的 `go test -race`、Linux 属主断言、Docker 镜像构建（`--build-arg VERSION=0.1.1`）与 Windows 桌面 CI 打包均为首次推送后由 GitHub 运行。
- **v0.1.1 最终独立回归与集成**由 QA 的 `verify-v011` 与集成阶段在最终代码上执行并分别记录于 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12 与 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)；本文件只记录各修复任务在 Windows 开发机已实际执行的证据。

## 6. 图形客户端（`desktop/`）

`desktop/` 是独立的 Wails v2.17.4 工程（独立 Go module `github.com/game-link/game-link/desktop`，通过 `replace github.com/game-link/game-link => ../` 引用根模块的 `client` 包；`desktop/wails.json` 的 `name`/`outputfilename` 为 `GameLink`；前端位于 `desktop/frontend`，Vite + React），负责：

> 界面功能、命令、截图与真实模式细节以 [`desktop/README.md`](../desktop/README.md) 为准；本节为开发文档视角的摘要。

- 暗色中文界面：侧边栏「网络 / 隧道、日志、设置、关于」；网络页右上角「导入邀请码」「创建网络」；网络卡片内的状态开关、「添加服务」、邀请码有效期「1 日 / 3 日 / 7 日 / 长期」、「复制邀请码」「更换」、成员列表「移出」及踢人提示、可点击复制的回环连接地址（`127.77.x.y:对外端口`）。
- 设置页分区：「中继服务器与建房密钥」（添加/编辑/删除服务器，`glhost_••••<末4位>` 掩码；未固定指纹的服务器有「验证指纹」→「确认服务器指纹」对话框展示完整 SHA-256 →「确认并固定指纹」；被房主网络引用的服务器不可改址/删除）、「本机与启动」（设备名称、启动时自动连接已启用的网络、回环映射网段 `127.77.0.0/16`）、「数据与安全」（凭据存储/日志/回环/版本说明；真实模式无「重置演示数据」）。日志页：级别/范围/关键词筛选、复制当前视图、清空（二次确认）。关于页：版本/运行时/存储说明、「复制诊断信息」。
- 真实后端：`desktop/live_backend.go` 直接调用 `client.Manager` 与真实 `server` 的 QUIC/TLS 会话；原 Go Mock 后端已删除，exe 运行路径没有演示数据、演示横幅或「重置演示数据」。敏感字段交给 Windows DPAPI（`secrets.dat`）。浏览器 `npm run dev` 仍回退前端 TS Mock，仅作界面设计预览（带「演示模式」字样），不代表真实核心行为。
- 构建产物：Wails 原始输出 `desktop/build/bin/GameLink.exe`，构建脚本复制到仓库根 `dist/GameLink.exe`。当前 **v0.1.1**：15,242,752 字节 / 约 14.54 MB，SHA-256 `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`（版本资源升级为 `0.1.1` 后由桌面工程师以 `desktop/scripts/build.ps1 -SkipInstall` 重建，`dist` 与 `desktop/build/bin` 两处实测字节一致；最终发布校验值以 Release 附件 `SHA256SUMS` 为准），版本资源 `ProductName=Game Link（鸽链）`、`ProductVersion=0.1.1`（固定版本 `0.1.1.0`）；单文件内嵌前端与图标，无安装器。v0.1.0 历史最终产物同为 15,242,752 字节、SHA-256 `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`（提交 `4f7a922` 的干净工作区两次重建一致），仅作历史记录，见 [`release-v0.1.0.md`](release-v0.1.0.md) 与 [`final-acceptance.md`](final-acceptance.md)。`desktop/screenshots/mock-preview/` 的 6 张图是浏览器 TS Mock 界面设计预览（带演示模式字样与虚构数据），不是真实 exe 运行截图。

**构建与运行要求**

- 需 Node 22+ 与 npm；先在仓库根准备 `.tools` 工具链。缺少 Wails CLI 时 `desktop/scripts/build.ps1` 会自动 `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4` 到 `.tools/bin`；网络受限时可用 `GOPROXY` 环境变量覆盖脚本默认值。
- 构建单 exe（`npm ci` → 前端 `tsc --noEmit && vite build` → `wails build -platform windows/amd64` production → 复制到 `dist/`）：

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File desktop/scripts/build.ps1                 # 可选：-SkipInstall / -SkipFrontend / -NoDistCopy
```

- 前端独立构建 / 预览 / 测试：

```powershell
cd desktop/frontend
npm ci
npm run build      # tsc --noEmit && vite build
npm run dev        # http://127.0.0.1:5173，浏览器预览自动使用 TS Mock 数据
npm test           # vitest run（6 个文件 50 项：单元 + 界面交互 + live 分支渲染）
```

- 桌面开发热重载：`pwsh -NoProfile -File desktop/scripts/dev.ps1`（`wails dev`，需要可用的桌面会话）。
- 桌面质量门：`pwsh -NoProfile -File desktop/scripts/check.ps1`（前端 typecheck + test + build；Go `gofmt` + `vet` + `test`），与根模块的 `scripts/check.ps1` 相互独立。
- 运行要求：Windows 10 2004 (19041) 及以上或 Windows 11 x64；需要 Microsoft Edge WebView2 Runtime（Windows 11 通常自带）；普通用户权限即可，无需管理员。exe 未做代码签名，首次运行可能触发 Windows SmartScreen「未知发布者」提示，不要承诺无警告。
- **数据目录与文件（t5 完成后已确定）**：默认 `%APPDATA%\GameLink`（`client.DefaultDataDir()`；首次启动按需创建），可用环境变量 `GAMELINK_DATA_DIR` 覆盖（隔离测试/便携运行；指向不受信任目录时请自行确保权限，核心以 `0700` 创建）。目录内：`secrets.dat`（建房密钥/邀请密钥/设备种子；`GLDPAPI1` 前缀 + DPAPI `CryptProtectData` 当前用户作用域 + 应用固定 entropy 的密文，无明文）、`config.json`（非敏感档案：服务器地址、已固定指纹、备注、网络/服务、邀请摘要、成员记录等）、`state.json`（本地运行标志）、`desktop.json`（界面偏好：`deviceName`、`autoConnect`、邀请码档位/版次）。桌面日志仅在内存环形缓冲（最多 500 条，重启清空，不落盘、不上传）；桌面后端不读写明文密钥，只显示核心返回的掩码。Go 集成测试断言 `secrets.dat` 以 `GLDPAPI1` 开头且不含 `glhost_` 明文，`config.json`/`desktop.json`/快照同样不含明文，并在同一数据目录重开后成功解密取回同一邀请码。
- **当前验证状态（v0.1.1）**：`desktop/scripts/check.ps1` exit 0（前端 typecheck + 6 个文件 50 项 vitest + vite build；Go gofmt + vet + test）；`desktop/scripts/build.ps1 -SkipInstall` 重建成功，版本资源/大小/SHA-256 已核对（见上条）。`desktop/live_backend_test.go` 以真实 `server` 进程 + 真实 `client.Manager` 经 App 绑定方法走通 TOFU 探测/确认、创建网络、TCP/UDP 映射、邀请码轮换、第二客户端导入、经 `127.77.x.y` 的真实 TCP 回显中继（约 24 KB）、踢人、DPAPI 重启恢复与自动连接（v0.1.0 建立，v0.1.1 未改运行时逻辑）。**真实 WebView2 桌面窗口的启动、渲染与鼠标点击流程未完成自动化验证**（未绕过 SmartScreen）；请在有桌面交互的环境人工启动 `dist\GameLink.exe` 复核，详见 `desktop/README.md` 第 5 节。若后续变更构建脚本、产物路径或界面入口，发布审计阶段同步更新 README 与本文件。

`desktop/` 是独立 module，根模块的 `go build ./...`、`go test ./...` 与 `scripts/check.ps1` **不覆盖**桌面端，必须在 `desktop/` 内单独构建与测试；桌面端的 Go 文件也需保持 `gofmt` 合规。

注意事项：

- 不要在 `desktop/` 源码、前端资源或截图中写入真实服务器地址、建房密钥、邀请码或本机用户名/路径。
- 前端构建产物（`desktop/frontend/dist/`）、`node_modules/`、`dist/`、`build/bin/`、`*.exe` 等都在 `.gitignore` 中，不要提交；`desktop/.gitignore` 另忽略 Wails 生成的 `frontend/wailsjs/`、`frontend/package.json.md5` 与 `*.syso`。根 `.gitignore` 的 `build/` 规则会误忽略 `desktop/build/` 下需要跟踪的图标/manifest 资源，发布阶段（t8）将把根规则收紧为 `/build/`、`/dist/` 或保留强制跟踪。
- 根模块的 `scripts/check.ps1` 不覆盖 `desktop/`；改动绑定层时请同时运行 `desktop/` 自己的构建与根模块检查。

## 7. 编码约定

- **格式**：`gofmt` 必须无差异；导出标识符写清文档注释（中文即可，与现有代码风格一致）。
- **错误语义**：控制响应只依赖 `error.code`（`protocol.Code*`），不要依赖 `message` 文本；连接关闭用 `protocol.ConnErr*`；中继流用 `protocol.RelayErr*`。新增错误码先改协议文档与 `pkg/protocol`。
- **并发写**：同一控制流上的并发写入必须经 `protocol.FrameWriter` 串行化；每个连接/协程要有 recover 或等价边界，写操作有截止时间。
- **长度上限**：读帧前不得按未校验的 `length` 预分配；数据报/前导/控制帧都按上下文上限校验。
- **日志**：禁止输出建房密钥、邀请密钥/邀请码、签名、设备种子、中继负载、完整数据报；只记录错误码、计数、截断 ID 等。客户端日志同样脱敏。
- **随机数**：密钥、nonce、ID、令牌只用 `crypto/rand`；不要用 `math/rand`。
- **时限与清理**：断线、退出、被踢、房间关闭、服务变更时关闭本地套接字/流/路由并释放计数，避免 goroutine 泄漏。
- **依赖**：根模块只保留 `quic-go` 与间接依赖；引入新第三方依赖需先评估并协调，`go.sum` 一并提交。
- **兼容性**：协议变更遵循 [`protocol.md`](protocol.md) 第 14 节；新增可选 JSON 字段属于兼容变更，破坏性变更必须升版本并通知全队。

## 8. 安全开发规则

1. 测试与文档只用**占位符或合成数据**：文档域名用 `example.com` / `relay.example.com`，IP 用文档保留段或占位符 `<YOUR_SERVER_IP>`；密钥、ID、签名只用测试夹具中的合成字节或 `crypto/rand` 现场生成。
2. 不把真实服务器地址、真实域名、真实 IP、真实证书/私钥、真实建房密钥/邀请码、设备种子、抓包、日志或本机绝对路径写进源码、测试夹具、注释、文档、截图或提交信息。
3. 不提交 `.tools/`、`dist/`、`node_modules/`、二进制产物、真实配置（`server.json`、`*.local.json` 等）、`certs/`、`data/`、`*.pem`、`*.key`、`*.log`。`.gitignore` 已覆盖这些路径；如发现遗漏请补规则而不是提交文件。
4. 测试只能在回环地址上启动监听（`127.0.0.1`、`127.77.0.0/16`），不得绑定公网接口或向外部主机发起真实连接。
5. 复现问题时对日志脱敏：替换真实地址、成员名、邀请码与密钥；优先用合成环境复现。

### 提交前自查

```powershell
git status --short                       # 确认没有误加证书、配置、状态、日志、工具链、产物
git status --ignored --short             # 复核被忽略文件：仓库根不应遗留 *.exe 等临时构建产物
git diff --cached --stat                 # 复核将提交的文件清单
git grep -nI -e '-----BEGIN' -- ':!docs' # 仓库中不应出现任何真实 PEM 私钥/证书块（文档仅以文字描述格式）
```

另外请人工检查所有包含 `glhost_`、`GLI1-`、`127.77.` 以外真实地址的命中：格式说明与已知答案向量可以保留（合成数据），任何看起来像真实凭据或真实主机的内容都必须移除并视为已泄露、尽快轮换。发现真实密钥曾进入 git 历史时，仅删除文件不够——必须轮换该密钥/证书/邀请码，并评估是否重写历史。被 `.gitignore` 忽略的二进制（如误落在仓库根的 `gamelink-client.exe`）不会出现在 `git status` 常规输出中，发布前请结合 `git status --ignored` 与目录清单确认它们已被删除，且从未被打进发布压缩包；对已分发过的未 `-trimpath` 构建，应使用 `-trimpath` 重新构建后再发布。

## 9. 文档约定

- 语言：简体中文；术语与 [`protocol.md`](protocol.md) 一致（中继服务端、房主、成员、房间/网络、服务、建房密钥、设备身份、邀请码、映射回环地址）。
- 占位符：`<YOUR_SERVER_IP>`、`relay.example.com`、`/opt/gamelink`、`<建房密钥>`、`<邀请码>` 等；绝不放真实值。
- 命令：以实际二进制 `--help` 与脚本为准；每处改动后运行文档中可执行的检查。无法在当前环境执行的（如无 Docker 守护进程）要明确标注「未实跑」，不得宣称已验证。
- 链接：文档间使用相对链接；提及仓库文件时链接到对应路径。
- 安全措辞：如实说明「服务端可见明文」「踢人不重置邀请码」「过期不撤销既有成员」「无 `state_file` 时重启丢失墓碑」「无 2FA/多房主」等限制，不做过度承诺。

文档索引：[README](../README.md) · [architecture.md](architecture.md) · [protocol.md](protocol.md) · [security.md](security.md) · [deploy-docker.md](deploy-docker.md) · [deploy-systemd.md](deploy-systemd.md) · [faq.md](faq.md) · [release.md](release.md) · [release-v0.1.1.md](release-v0.1.1.md) · [release-v0.1.0.md](release-v0.1.0.md) · [final-acceptance-v0.1.1.md](final-acceptance-v0.1.1.md) · [server-retest-v0.1.1.md](server-retest-v0.1.1.md) · [server-test-agent-brief.md](server-test-agent-brief.md) · [SECURITY.md](../SECURITY.md) · [LICENSE](../LICENSE) · [tests/QA-REPORT.md](../tests/QA-REPORT.md)

## 10. 常见开发问题

| 现象 | 处理 |
|---|---|
| `go.ps1` 报「未找到 `.tools/go`」 | 先运行 `pwsh -NoProfile -File scripts/bootstrap-go.ps1` |
| `bootstrap-go.ps1` 下载慢或超时 | 检查网络/代理；脚本用 `curl.exe` 支持重试；下载的压缩包会做 SHA-256 校验，失败会删除重下。不要绕过校验使用来源不明的 Go 包 |
| 依赖校验超时（`sum.golang.google.cn` 不可达） | 在 shell 设置 `$env:GOSUMDB = 'sum.golang.org'` 或你的环境可用的校验和数据库/代理后重跑 `go.ps1` |
| 想彻底重来 | 删除 `.tools/`（被忽略的本地目录）后重新 bootstrap；不会影响源码与已提交内容 |
| 测试偶发失败或缓存干扰 | 使用 `test -count=1 ./...`；涉及端口/时序的测试确保使用临时端口与足够超时 |
| `gofmt` 报告差异 | 用 `.tools/go/bin/gofmt.exe -w 文件路径` 或在配置好 Go 的环境中 `gofmt -w 文件路径` 格式化后重跑 `check.ps1` |
| 文档与实际命令不一致 | 以二进制 `--help` 与实现为准，更新文档并在提交说明中注明 |
| 在 Linux 上跑 Windows 专用代码 | DPAPI 密钥存储仅在 Windows 可用；非 Windows 的文件回退仅用于自动化测试 |

## 11. 发布流程（贡献者视角）

1. 功能分支完成实现与测试，`scripts/check.ps1` 通过；若改动桌面端，同时完成桌面端构建。
2. 更新相关文档（命令、配置、默认值、已知限制），新增错误码/字段同步 `protocol.md`。
3. 提交前按第 8 节自查；提交信息使用中性身份，不包含个人路径或真实服务器信息。
4. 发布审计（`release-audit`）核对 README/文档与实现一致、敏感信息扫描通过、LICENSE/SECURITY/CI 就绪，并在 [`release.md`](release.md) 汇总源码、二进制位置、校验值、验证边界与已知限制（v0.1.1 另有简版 [`release-v0.1.1.md`](release-v0.1.1.md)；Linux 实机结论以外部测试报告为准，不预填）。
5. QA 的端到端/安全报告（[`tests/QA-REPORT.md`](../tests/QA-REPORT.md)）与最终集成验收通过后发布；未解决缺陷与未实跑项列为已知限制/验证边界，不隐瞒。
