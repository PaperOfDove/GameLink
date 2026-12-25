# Game Link（鸽链）开发与测试指南

> 适用于 **v0.2.4（协议 `gamelink/2`）**。面向贡献者与想从源码构建、运行测试的人。用户使用说明见 [README.md](../README.md)，协议契约见 [protocol.md](protocol.md)，客户端核心 API 见 [client-v2-api.md](client-v2-api.md)，实现要点见 [protocol-v2-notes.md](protocol-v2-notes.md)，发布与验证边界见 [release.md](release.md) 与 [`release-v0.2.4.md`](release-v0.2.4.md)。
> **v0.2.4 是 v0.2.3 的测试可靠性补丁**：协议/数据契约、角色权限、加密、端口方案与客户端/桌面功能与 v0.2.3 相同，服务端 `0.2.4`（`server/` 产品代码零改动，仅版本字符串/注释）、客户端核心/CLI `2.0.4`（仅版本元数据/注释）、桌面 `0.2.4`（仅版本元数据/文案/测试期望并重建 exe）。**唯一缺陷修复 LN-R023-01 在 `tests/`**：v0.2.3 外部 Linux 复测中 `TestQA04_ClientHostOfflineRestartAndDelete -count=200` 出现 1/200 次 `PORT_CONFLICT`，根因是旧夹具 `freeTCPPort`/`freeUDPPort` 连续 bind-close 后 OS 复用同一端口使同测试的外部端口重名（服务端按 `(协议, 外部端口)` 唯一规则正确拒绝）；v0.2.4 新增按**顶层测试作用域**隔离的 `qaTestPorts`（`tests/qa_port_allocator_test.go`：父/子测试共享、`t.Cleanup` 引用计数释放、TCP/UDP/排除项统一已用集合、命中已用/排除即重试、耗尽 `qaPortAllocMaxAttempts=1024` 明确报错、不长期占位；候选端口取自非临时范围 `[20000, 29999]`，随机起点顺序探测并逐个真实 `bind 127.0.0.1:<port>` 验证空闲、跳过忙/wildcard 候选），`freeTCPPort`/`freeUDPPort`/`freeUDPPortNotIn`/`reserveUDPAddr` 全部经分配器（保留签名；既有 28 行调用点 / 40 次语法调用自动覆盖），新增 **7 个 `TestPortAllocator*` 顶层回归（9 个子测试）**；**未弱化 `PORT_CONFLICT` 断言、未删除/跳过测试、未减少轮次、未新增固定 sleep、未放宽回显超时**。独立 QA 在 `tests/` 同步强化：`qaWaitTunnelsReady`/`qaTunnelStatusText`/`qaTunnelDiag`；QA04 四端各自快照全部 5 条隧道 `Enabled&&Online` 且无 `ListenErrors`、`admin StopNetwork→StartNetwork` 后 admin+guest 的 TCP+UDP 两项就绪；`QA05_MultiOwnerUDP` 四请求者各等 3 条 UDP 隧道；`udpEchoVia` 保持 8s/350ms/60ms 仅加 attempts/诊断；`udpRoundTripVia` 改为 `err != nil` 或 `!ok` 均 fatal（严格化）。**LN-R023-02（v0.2.4 记录的低风险产品边界/已知限制，非阻断、运行时未改）**：Linux 上若 `external_port` 落在 OS 临时端口范围，所有者重连新建的 QUIC wildcard socket 可能抢占刚释放的端口，使请求者回环监听 `bind: address already in use`；Windows 未复现；建议 `external_port` 避开临时范围（见 `release-v0.2.4.md` §6、`faq.md` G4）。**继承与外部关闭证据**：v0.2.3 的客户端运行时修复 LN-R022-01（`client/relay_session.go` 所有者侧重连就绪等待，`syncCh`/`signalSyncedLocked`/`relayOwnerSyncWait=2s`/`droppedNets`，6s/300ms/60ms 未放宽）已由外部独立 Linux 真实 `-race` 关闭（完整 `-race ./...` **8/8**、定向压力全过，详见 `release-v0.2.4.md` §1.1）；v0.2.4 未改 `client/` 运行时逻辑，继承该修复与 v0.2.2 的 LN-R021-01（测试同步，保持关闭）、v0.2.1 的 LN-001（`GLFILE2` 测试/文档同步）、LN-002（邀请列表初始同步）、LN-003（QA04 测试夹具屏障）（三项 v0.2.3 外部复测均 PASS）。未改 `gamelink/2`、`GLI2`、v2 配置/状态、`GLFILE2` 或 `GLDPAPI2` 格式。v0.2.0/v0.2.1/v0.2.2/v0.2.3 可与 `0.2.4` 保数据原地替换（v0.2.3 外部 B4/C-upgrade v0.2.0→v0.2.3 已 PASS），建议服务端与客户端一起升级；v0.1.x 仍不兼容。完整发布说明见 [`release-v0.2.4.md`](release-v0.2.4.md)，v0.2.3/v0.2.2/v0.2.1/v0.2.0 基线归档见 [`release-v0.2.3.md`](release-v0.2.3.md)、[`release-v0.2.2.md`](release-v0.2.2.md)、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)。
> 本文所有命令都在仓库根目录执行；示例只使用占位符、回环地址与合成数据，不包含任何真实的服务器地址、域名、密钥或个人路径。

## 1. 环境要求

| 用途 | 要求 |
|---|---|
| 根模块（服务端、客户端核心、共享包、QA 测试） | Go **1.27.5**（版本固定在 `go.mod` 与 `scripts/bootstrap-go.ps1`）；Windows 下可用 PowerShell 7（`pwsh`）与自带解压能力；`tests/` 的独立 QA 测试也在根模块 |
| Windows 图形客户端（`desktop/`） | 独立 module `desktop/go.mod`；Go 1.27.5、Node.js 22+ 与 npm、Wails CLI `v2.17.4`（构建脚本自动安装到 `.tools/bin`）；真实运行需 WebView2 Runtime 与 Windows 10 2004+/11 x64 |
| 服务端容器镜像（可选） | Docker Engine 20.10+ 与 Compose v2（仅部署/构建镜像时需要；本仓库 Windows 开发机没有 Docker CLI，未本地实跑） |
| 竞态检测（可选） | `go test -race` 需要 CGO 与 C 编译器（gcc/clang）；Windows 开发机没有可用 C 工具链，`-race` 未在本地运行 |
| 运行测试 | 不需要外网或真实服务器：单元/集成/QA 测试使用回环地址（`127.0.0.1`、`127.77.x.y`）与合成测试向量 |

模块路径：`github.com/game-link/game-link`；协议版本 `2`，ALPN `gamelink/2`；固定依赖 `github.com/quic-go/quic-go v0.67.0`；`golang.org/x/sys` 由间接依赖改为直接依赖（版本未变）。**不要擅自升级 quic-go、Go 或 x/sys 版本**，除非全队协调并重跑传输/指纹/DPAPI 实测。`desktop/` 额外直接依赖 `github.com/energye/systray v1.0.3`（纯 Go Win32 通知区实现）。

## 2. 工具链与包装脚本（Windows）

系统 PATH 不要求有 Go。仓库自带脚本把固定版本工具链装到被 `.gitignore` 忽略的 `.tools/`，并把模块缓存、构建缓存、临时目录也隔离在工作区内：

| 脚本 | 作用 |
|---|---|
| `scripts/bootstrap-go.ps1` | 下载 `go1.27.5.windows-amd64.zip`，校验官方 SHA-256 后解压到 `.tools/go`；幂等，`-Force` 强制重装 |
| `scripts/go.ps1 <args>` | 用 `.tools/go` 执行任意 `go` 命令；设置 `GOROOT`、`GOTOOLCHAIN=local`、`GOPATH=.tools/gopath`、`GOCACHE=.tools/gocache`、`GOTMPDIR=.tools/tmp`、`GOTELEMETRY=off`、`GOSUMDB=sum.golang.google.cn`（若环境已有 `GOSUMDB` 则尊重之） |
| `scripts/check.ps1` | 根模块本地质量门：`gofmt -l`（仅根模块包目录）+ `go vet ./...` + `go test ./...` + `go build ./...` |

首次准备（或 `.tools/` 被清理后）：

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File scripts/go.ps1 version      # 期望输出 go version go1.27.5 windows/amd64
```

日常命令：

```powershell
pwsh -NoProfile -File scripts/go.ps1 test ./...                 # 根模块全部测试（pkg/server/client/cmd/tests）
pwsh -NoProfile -File scripts/go.ps1 test -count=1 ./pkg/...    # 跳过测试缓存重跑共享包
pwsh -NoProfile -File scripts/go.ps1 vet ./...                  # 静态检查
pwsh -NoProfile -File scripts/go.ps1 build ./...                # 构建根模块全部包与命令
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -o .tools/bin/gamelink-server.exe ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -o .tools/bin/gamelink-client.exe ./cmd/gamelink-client
pwsh -NoProfile -File scripts/check.ps1                         # 一键质量门（exit 0 为通过）
```

说明：

- `scripts/go.ps1` 可在任意当前目录调用（例如在 `desktop/` 内调用 `../scripts/go.ps1`），脚本内部会定位仓库根。
- `.tools/` 永远不提交；二进制产物请输出到被忽略的目录（如 `.tools/bin/`、`bin/`、`dist/`），不要提交带本机路径的构建产物，也不要遗留在仓库根（例如 `.tools/tmp/` 下用完即清理）。本机若历史遗留了未跟踪的根目录 `*.exe`，发布前应删除，不要带入归档。
- `GOSUMDB=sum.golang.google.cn` 是官方校验和数据库镜像（`sum.golang.org` 在部分网络不可达）。如你的网络访问不了它，可在当前 shell 设置 `$env:GOSUMDB = 'sum.golang.org'`、`$env:GOPROXY = '<你的模块代理>'` 后重新运行 `go.ps1`；脚本不会覆盖已设置的 `GOSUMDB`。
- **对外分发/发布构建一律加 `-trimpath`**（服务端、客户端 CLI 与桌面 Wails 构建统一使用；CI 同样如此），避免把构建机绝对路径、用户目录或模块缓存路径写进二进制。发布包只收录发布清单明确列出的交付物，不打包被忽略的临时二进制、缓存或工具链。

## 3. Linux / macOS / CI

安装 Go 1.27.5 后，在仓库根直接使用同名命令即可，效果等价：

```bash
go version
go test -count=1 ./...
go test -race -count=1 ./...          # 需要 CGO 与 C 编译器
go vet ./...
go build ./...
go build -trimpath -ldflags "-s -w" -o bin/gamelink-server ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version         # gamelink-server 0.2.4 (protocol v2)
./bin/gamelink-client --version       # gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)
```

服务端版本可由 `-X main.version=...` 覆盖；默认 `0.2.4`。Linux 上 `client/fingerprint_other.go` 提供仅测试用的确定性合成指纹（平台 + 主机名），`client/secret_other.go` 的 `secrets.json`（0600、`GLFILE2`）仅为测试回退；Linux 构建可运行 `client`/`cmd/gamelink-client` 做协议与功能测试，但不是正式图形产品，也不具备 Windows DPAPI/硬件指纹语义。`server/init_owner_unix_test.go` 的属主保留测试只在 Unix 编译运行；Windows 上以平台无关测试覆盖决策/失败原子性。

GitHub Actions 工作流位于 [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)，包含四个作业：

| 作业 | 运行器 | 内容 |
|---|---|---|
| `go` | `ubuntu-latest` | `actions/setup-go`（`go-version-file: go.mod`）→ `gofmt -l`（根模块全部包目录）→ `go vet ./...` → `go test -count=1 ./...` → 以 `-trimpath -ldflags "-s -w"` 构建 `bin/gamelink-server` 与 `bin/gamelink-client` 并打印版本 |
| `race` | `ubuntu-latest` | `go test -race -count=1 ./...`（补足 Windows 开发机无法运行竞态检测的缺口） |
| `desktop` | `windows-latest` | Node 22 + Go（`desktop/go.mod`）→ `go install .../wails@v2.17.4` → 前端 `npm ci`/`npm test`/`npm run build` → 桌面 `gofmt`/`go vet`/`go test` → `wails build -clean -platform windows/amd64 -o GameLink.exe -s -skipbindings -trimpath -v 1` → 复制到 `dist/GameLink.exe` 并上传未签名 CI 产物（保留 7 天） |
| `docker` | `ubuntu-latest` | `docker build --build-arg VERSION=0.2.4 -f deploy/Dockerfile -t gamelink-server:ci .` 并 `docker run --rm gamelink-server:ci version`（期望 `gamelink-server 0.2.4 (protocol v2)`；只构建验证，不推送。Dockerfile 默认 `ARG VERSION=0.2.4`，模板默认监听 `8443/udp`，见 [`deploy-docker.md`](deploy-docker.md)） |

工作流文件仅在本地做 YAML/静态检查；**本机无法运行 GitHub Actions，首次实际运行结果以 GitHub Actions 为准**。`desktop/` 是独立 module，根模块的 `go test ./...`、`go build ./...` 不覆盖它。

## 4. 仓库结构与职责边界

```text
.
├── go.mod / go.sum                 根模块（基础架构师维护，依赖变更需协调；quic-go 固定，x/sys 直接依赖）
├── README.md                       中文总览（v0.2.4）
├── docs/                           中文文档
│   ├── protocol.md                 gamelink/2 协议与共享基础规范 v0.2（权威契约，architect 维护）
│   ├── protocol-v2-notes.md        契约冻结点与实现要点速查
│   ├── client-v2-api.md            客户端核心 v2 稳定 API 契约（client-dev 维护）
│   ├── architecture.md             架构说明（持久化网络/角色/邀请/指纹/锁配额/多所有者）
│   ├── deploy-docker.md            Docker / Compose 部署（默认 8443/udp，无 cap_add；含 v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 保数据升级、v0.1.x 全新初始化与 `external_port` 避开临时范围建议）
│   ├── deploy-systemd.md           systemd 部署（默认 443/udp；含 v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 保数据升级、v0.1.x 全新初始化与 `external_port` 避开临时范围建议）
│   ├── security.md                 安全说明、指纹隐私/可伪造边界与加固清单
│   ├── development.md              本文件
│   ├── faq.md                      常见问题（v0.2.4 语义与错误码）
│   ├── release.md                  发布清单与发布说明（当前 v0.2.4 最终集成候选；`t7/release-v024` 已回填最终证据，captain 冻结待执行）
│   ├── release-v0.2.4.md           v0.2.4 简版发布说明与升级指南（当前，最终集成候选，captain 冻结待执行）
│   ├── release-v0.2.3.md           v0.2.3 简版发布说明与升级指南（历史归档）
│   ├── final-acceptance-v0.2.4.md  v0.2.4 最终集成验收报告（`t7/release-v024` 已产出，当前）
│   ├── final-acceptance-v0.2.3.md  v0.2.3 最终集成验收报告（历史归档；v0.2.3 已冻结）
│   ├── release-v0.2.2.md           v0.2.2 简版发布说明与升级指南（历史归档）
│   ├── final-acceptance-v0.2.2.md  v0.2.2 最终集成验收报告（历史归档）
│   ├── release-v0.2.1.md           v0.2.1 简版发布说明与升级指南（历史归档）
│   ├── server-retest-v0.2.2.md     v0.2.2 Linux 多轮 -race 与兼容升级复测任务书（历史归档）
│   ├── release-v0.2.0.md           v0.2.0 简版发布说明与升级指南（历史基线，顶部加注）
│   ├── server-retest-v0.2.4.md     v0.2.4 Linux 多轮 -race 与兼容升级复测任务书（当前）
│   ├── server-retest-v0.2.1.md     v0.2.1 Linux 聚焦复测任务书（历史归档）
│   ├── server-retest-v0.2.0.md     v0.2.0 Linux 复测任务书（历史基线）
│   ├── release-v0.1.1.md           v0.1.1 简版发布说明（历史存档）
│   ├── release-v0.1.1-checklist.md v0.1.1 完整发布清单原文（历史存档）
│   ├── release-v0.1.0.md           v0.1.0 发布清单与说明（历史存档）
│   ├── final-acceptance-v0.2.1.md  v0.2.1 最终集成验收报告（历史归档）
│   ├── final-acceptance-v0.2.0.md  v0.2.0 最终集成验收报告（历史存档）
│   ├── final-acceptance.md         v0.1.0 最终集成验收报告（历史）
│   ├── final-acceptance-v0.1.1.md  v0.1.1 最终集成验收报告（历史）
│   ├── server-test-agent-brief.md  v0.1.0 Linux 实机测试任务书（历史）
│   └── server-retest-v0.1.1.md     v0.1.1 Linux 聚焦复测任务书（历史）
├── pkg/
│   ├── zbase32/                    z-base-32 编解码
│   ├── protocol/                   帧、消息、ID、错误码、角色权限辅助（roles.go）、昵称宽度（nickname.go）、密钥签名/指纹哈希、限额、数据报与重组器
│   ├── invite/                     GLI2 邀请码编解码、校验和、有效期（GLI1 → ErrUnsupportedVersion）
│   ├── config/                     ServerConfig v2、ClientConfig v2、ClientSecrets、RateLimits、ServerState v2（state.go）与原子读写
│   └── transport/                  自签证书、固定指纹 TLS、TOFU、QUIC 参数（ALPN gamelink/2）
├── server/                         服务端实现（conn/init/invite/limits/member/model/network/owner_*/relay/server/state/tunnel/udp 等）
├── cmd/gamelink-server/            服务端入口（init / run / healthcheck / version）
├── client/                         客户端核心 v2（client/fingerprint*/host/manager*/member/relay*/secret*/session/status*/store）
├── cmd/gamelink-client/            客户端核心测试 CLI（2.0.4）
├── desktop/                        Windows 图形客户端（Wails v2.17.4，独立 Go module desktop/go.mod；前端在 desktop/frontend）
├── deploy/                         Dockerfile（ARG VERSION=0.2.4）、Dockerfile.dockerignore、docker-compose.yml、gamelink-server.service、server.example.json（v2 占位）、data/（运行期卷，忽略生成物）
├── tests/                          v0.2.4 独立 QA 测试与报告：既有 qa_harness_test.go、qa_ln002_invite_sync_test.go、qa_permissions_test.go、qa_invites_test.go、qa_fingerprint_test.go、qa_persistence_test.go、qa_relay_test.go、qa_locks_quota_test.go、qa_profile_tray_test.go、qa_general_test.go、qa_repo_review_test.go、qa_v023_udp_recovery_test.go（v0.2.3）+ 新增 qa_port_allocator_test.go（v0.2.4 端口分配器与 7 个回归）；QA-REPORT.md（§12 为 v0.2.4；QA-REPORT-v0.2.3.md、QA-REPORT-v0.2.2.md、QA-REPORT-v0.2.1.md、QA-REPORT-v0.2.0.md 与 QA-REPORT-v0.1.1.md 归档）
├── scripts/                        bootstrap-go.ps1、go.ps1、check.ps1
├── .github/workflows/ci.yml        四个作业（Linux go / race、Windows desktop、Docker build VERSION=0.2.4）
├── LICENSE / SECURITY.md           MIT 许可证与安全披露策略（0.2.x 支持线）
├── .tools/                         本地工具链与缓存（被忽略，不提交）
└── .agent-teams/                   协作状态（被忽略，不提交）
```

只修改自己负责的目录：

- `pkg/*` 是共享契约；本轮 v2 的冻结约定见 [`protocol-v2-notes.md`](protocol-v2-notes.md)。导出 API/字段/默认值/错误码/权限辅助变更必须同步 `docs/protocol.md`、`pkg` 测试与下游（server/client/desktop/tests），不要各自私改。
- 服务端实现（`server/`、`cmd/gamelink-server/`、`deploy/`）与客户端核心（`client/`、`cmd/gamelink-client/`）分离；GUI 只调用客户端核心，不复制协议逻辑（界面预检与 `pkg/protocol` 对齐）。
- 行为、状态机、错误语义以 [`protocol.md`](protocol.md) 为准；发现实现与协议不一致时报告并修复对应测试。
- 文档中的命令必须能在当前仓库复现；无法实跑验证的内容（例如本机没有 Docker、没有 gcc）要明确标注「未实跑」。

## 5. 测试

### 5.1 测试分层

| 层 | 位置 | 覆盖（v0.2.4） |
|---|---|---|
| 共享包单元测试 | `pkg/*` | z-base-32；帧编码/上限（控制帧默认 131072、硬上限 1 MiB）；消息 JSON golden；v2 域分离的密钥派生/签名与指纹哈希向量；`GLI2` 已知答案、GLI1 拒绝、TTL 策略；角色枚举/权限矩阵全组合；昵称宽度（CJK/全角/emoji/ZWJ/VS16/组合/控制字符/字节上限）；配置默认值/校验与 v1 拒绝；`ServerState` v2 校验/排序/拒绝/原子读写/配额不变量；证书指纹固定与 TOFU；回环 QUIC ALPN `gamelink/2` 与错误 ALPN 拒绝 |
| 服务端测试 | `server/*_test.go` | 72 个测试函数（t2 交付）：持久化网络/房主离线/接管/显式删除；state v2 重启恢复、v1/损坏拒绝且不覆盖；四级角色权限矩阵与校验顺序；每成员邀请生命周期/TTL/可见性/历史 128/明文边界；指纹绑定/唯一/永久拉黑/踢人；访客保留；管理员/房主锁与解锁；玩家配额降级与恢复；多所有者 TCP/UDP 中继（route/flow 改写与隔离、重置码、限流/限额/空闲回收）；事件广播/过滤；资源上限；部署静态断言（`deploy_test.go`） |
| 客户端核心测试 | `client/*_test.go` | 配置/DPAPI v2 与旧版拒绝；设备指纹绑定/变化作废/拉黑终态；昵称/设备名；角色/成员/权限辅助；邀请生成/刷新/撤销/失效/明文清理；**LN-002 回归**（`invite_sync_ln002_test.go`：初始 `INVITE_LIST` 在 `WaitReady`/上线前同步应用、重试/事件代次/角色变化重拉、`Status.Invites` 按当前角色二次过滤、`RefreshNetwork` 错误不静默）；**v0.2.2 LN-R021-01 测试同步**（`lifecycle_restart_test.go` 在 `LockTunnel` 前经 `waitForTunnelInSnapshot` 等待房主公开快照含 `AliceLocked` 且所有权/角色/启用/未锁就绪；`testenv_test.go` 快照等待助手与 `roles_invites_test.go`、`tray_test.go`、`tunnels_test.go` 的跨客户端操作前同类等待）；**v0.2.3 LN-R022-01 客户端 UDP/TCP 重连恢复**（`relay_session.go` 所有者侧等待首个网络视图登记；`relay_owner_ready_test.go` 确定性钩子回归 `TestOwnerRelayDeliversDuringAuthSnapshotWindow`；`relay_integration_test.go`/`lifecycle_restart_test.go` 多所有者 UDP/重启回显点改用 `waitTunnelsReady`/`udpEchoThroughDiag`，6s/300ms/60ms 未放宽；server 新增 `udp_lifecycle_test.go` 4 个 UDP 路由生命周期定向/并发压测）；自建隧道 CRUD/启停/锁/配额/保留；多所有者 TCP/UDP 回环映射与错误码；房主离线成员隧道；托盘 `TunnelSwitchState`/`ToggleAllTunnels`；真实退出/重启恢复；真实 server v2 联调；**v0.2.4 未改 `client/` 运行时逻辑**；LN-R022-01 已由 v0.2.3 外部独立 Linux 真实 `-race` 关闭（8/8 完整轮、定向压力全过），v0.2.4 继承；v0.2.4 自身按 `server-retest-v0.2.4.md` A3 回归。 |
| 客户端 CLI 测试 | `cmd/gamelink-client/*_test.go` | 命令/帮助/`--json`/退出码、TOFU 退出码 3、真实 server E2E；`invite list` 同步 `RefreshNetwork` 并返回完整可见历史（一次性进程回归见 QA）；真实二进制流程亦可按 `server-retest-v0.2.4.md` 手工复跑 |
| 服务端入口测试 | `cmd/gamelink-server/*_test.go` | 版本输出、init/run/healthcheck/rotate 行为与 v1 拒绝 |
| 独立 QA | `tests/`（`qa_*_test.go`） | **44 个顶层测试**（v0.2.4：既有 37 个 + 新增 7 个 `TestPortAllocator*`，9 个子测试）：原始协议客户端 + 真实 `client.Manager` 双驱动 + 仓库/部署静态审查。验收域：权限矩阵、邀请码、指纹、持久化/房主离线/接管、多所有者中继 TCP/UDP、锁/配额/访客保留、昵称/设备名、托盘/关闭后端、旧版不兼容/畸形/上限限流/无 `.git` 副本/敏感扫描、QA10 部署静态审查；v0.2.1 引入 `TestQA09_SecretStoreMagicSync`（`GLFILE2` 防漂移）与 `TestQA02_LN002...`（真实 Manager 32 轮 + 真实 CLI 一次性子进程回归），QA04 使用确定性重启屏障；v0.2.3 新增公开 API 回归 `TestQA05_V023MemberReconnectUDPRecovery`（Bob 成员 3 轮真实关闭/同目录重开 + 服务端重启后立即 UDP/TCP 回显），并完成测试稳定性审计（8 处同步用途 sleep 改为事件/真实流量屏障、长测试共享起始 deadline 改为逐操作 `qaOpCtx(t)`、9 个测试 110 处操作改为单次操作 10s 上限；UDP 回显超时与负向断言未放宽）；**v0.2.4**：`qa_port_allocator_test.go` 按顶层测试作用域分配 TCP/UDP 端口（统一已用集合、真实 bind 探测、非临时范围 `20000–29999`、不长期占位、耗尽明确报错），`freeTCPPort`/`freeUDPPort`/`freeUDPPortNotIn`/`reserveUDPAddr` 全部经分配器（保留签名；28 行调用点/40 次语法调用）；`qa_harness_test.go` 新增 `qaWaitTunnelsReady`/`qaTunnelStatusText`/`qaTunnelDiag`，QA04 四端全部 5 条隧道与 `QA05_MultiOwnerUDP` 四请求者屏障、`udpRoundTripVia` 严格 `err != nil` 或 `!ok`（未放宽回显超时/负向断言）；版本断言为 server `0.2.4`/client `2.0.4`/desktop `0.2.4`（`version_metadata_v024`、`allowedSpecialIPs += 0.2.4.0`），未放宽 `GLFILE2`/`GLDPAPI2` 断言。详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（§11 为 v0.2.3 历史原文，归档于 `tests/QA-REPORT-v0.2.3.md`） |
| 桌面端 | `desktop/` | 前端 vitest 7 文件 67 用例（昵称/校验/权限/托盘/Mock 桥/Wails 桥/界面）；Go `desktop/shell`（关闭状态机、托盘菜单模型、偏好读写）与 `desktop`（托盘/App 桥/关闭偏好/自动连接、**3 个真实 server/client 集成测试**：`FullFlow`、`CloseReleaseAndRestart` 与 v0.2.1 引入、v0.2.2/v0.2.3/v0.2.4 沿用的 `MemberInviteHistoryAtOnline`/LN-002 回归（集成自构建真实 `gamelink-server 0.2.4` 子进程 + `client.Manager 2.0.4`））；详见 [`desktop/README.md`](../desktop/README.md) |

运行全部根模块测试（含 QA）并禁用测试缓存：

```powershell
pwsh -NoProfile -File scripts/go.ps1 test -count=1 ./...
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on   # QA 推荐：两轮随机顺序
```

只跑某包或某测试（示例）：

```powershell
pwsh -NoProfile -File scripts/go.ps1 test ./pkg/invite/... -v
pwsh -NoProfile -File scripts/go.ps1 test ./server/... -run TestName -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA03_' -count=1 -v   # 按验收域（见 QA 报告 §7）
```

QA 测试使用 `t.TempDir()` 生成合成证书/密钥/配置/状态，不读写真实用户数据目录、不使用真实凭据；同机多客户端实例用 `client.Options.LoopbackBase` 分配独立 `127.77.<n>.0/24` 段；`TestQA09_SourceCopyWithoutGit` 会复制候选源文件到临时目录并运行 `pkg/server/client/cmd` 测试（约 25–35 秒，无 `.tools/go` 时跳过）；`TestQA09_RuntimeArtifactsContainNoKeys` 在 Windows 上严格断言 DPAPI `GLDPAPI2`/`secrets.dat`，非 Windows 测试回退断言 `secrets.json` 为 0600 且魔数 **`GLFILE2`**（LN-001 已同步；`TestQA09_SecretStoreMagicSync` 静态防漂移，且这些非 Windows 断言仅在真实 Linux 运行才实跑，Windows 上只做静态/交叉编译核对）；`TestQA09_RepositoryHygieneAndSecretScan` 只精确放行协议文档/测试中的合成向量（详见 QA 报告 §3.9 与 §9）。

### 5.2 命令行速查与本地联调

> 下表已按当前二进制 `--help` 与源码核对；若与你的构建不一致，以 `--help` 为准并反馈文档问题。服务端生产部署请使用 [deploy-systemd.md](deploy-systemd.md) 或 [deploy-docker.md](deploy-docker.md)。

**`gamelink-server`**（子命令：`init`、`run`、`healthcheck`、`version`、`help`）

| 子命令 | 主要旗标 | 说明 |
|---|---|---|
| `init` | `--config`（默认 `server.json`）、`--cert`（`certs/server.crt.pem`）、`--key`（`certs/server.key.pem`）、`--state`（`data/state.json`）、`--no-state`、`--listen`（二进制默认 `0.0.0.0:443`；Docker 流程必须显式 `--listen 0.0.0.0:8443`）、`--server-name`（`Game Link Relay`）、`--force`、`--rotate-host-key` | 生成建房密钥、v2 派生公钥、自签 Ed25519 证书与 **`version: 2`** 配置；stdout 打印指纹、`host_key_id` 与建房密钥（仅此一次），不落盘建房密钥；首次 `init` 写出配置 `0644`、证书 `0644`、私钥 `0600`，自动创建 `certs/` 目录，不写状态文件；新建文件属主/属组为执行者。路径相对进程工作目录（可用绝对路径）。目标已存在时默认拒绝：`--force` 重写配置/证书/私钥（**不动状态文件**，自定义 limits/rate_limits 重置）；`--rotate-host-key --config <配置>` 只更新 `host_public_key`（不动证书/私钥/状态；与 `--force` 及其他显式旗标互斥；现有配置必须是合法 v2，v1 会被拒绝）。覆盖写已有文件时**保留原权限位**（读不到时回退 `0644`）；Unix 上若能保留属主/属组则保留，否则 **fail-closed：报错退出（退出码 1）、清理临时文件且不替换原文件**；Windows 不保留 POSIX 属主。`--no-state` 为纯内存模式（v0.2 下重启丢全部网络/成员/邀请/封禁，仅测试/临时用途） |
| `run` | `--config`（默认 `server.json`）、`--listen`、`--log-level`（`debug`/`info`/`warn`/`error`） | 前台运行服务端；加载 v2 配置与 `state_file`（v1/损坏明确拒绝启动且不覆盖）；`SIGINT`/`SIGTERM` 优雅停机（通知已认证会话 `EVENT_GOING_AWAY{reason:"server shutdown"}`、落盘 v2 状态后退出码 0）。日志走 stderr |
| `healthcheck` | `--config`、`--addr`（默认由 `listen` 推导回环地址+同端口）、`--timeout`（默认 `5s`） | 用配置证书指纹固定 TLS 连本机 QUIC 做 `HELLO(protocol=2)`+`PING`，成功退出 0，否则非 0；供容器 `HEALTHCHECK` 与运维使用 |
| `version` | — | 输出 `gamelink-server 0.2.4 (protocol v2)`（`-X main.version` 可覆盖前半版本） |

**`gamelink-client` 2.0.4**（全局旗标 `--data-dir DIR`、`--json`、`--timeout 秒` 必须写在子命令前；退出码：`0` 成功、`1` 失败、`2` 用法错误、`3` 指纹待确认。完整帮助以 `gamelink-client --help` 为准）

| 命令 | 用法与要点 |
|---|---|
| `version` / `help` | `gamelink-client --version` → `gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)` |
| `profile show` / `profile nickname` | 查看全局昵称、只读设备名、当前设备指纹哈希（仅哈希）；`profile nickname <昵称>` 设置并同步所有在线身份，`--clear` 清空 |
| `host list` / `host rename` / `host rm` | 列出服务器概览（固定状态、掩码、关联网络）；`--server ADDR --name 备注`；`--server ADDR` 移除未被房主网络引用的服务器 |
| `host add` | `host add --server ADDR --host-key <建房密钥>`：添加/更新服务器与建房密钥（仅加密保存、仅显示掩码；**不接受 `--fingerprint`**）；返回后若未固定会提示执行 `host trust` |
| `host trust` | `host trust --server ADDR [--fingerprint <64hex>] [--yes]`：TOFU。无 `--yes` 只探测并打印观察到的指纹、退出码 3；带 `--fingerprint` 与 `--yes` 时要求观察值等于期望值才固定；不带 `--fingerprint` 而带 `--yes` 会固定探测到的值（仅限你已通过其它可信渠道核对） |
| `host create` / `host networks` | `host create --server ADDR --name 网络名`：`NETWORK_CREATE` 并上线，输出新建网络（含 `network_id`、`loopback_ip`、快照等）；命令退出后房主离线、网络持久保留。`host networks --server ADDR` 列出该服务器房主网络 |
| `network list` / `network show` | 列出全部网络状态（`--json` 输出数组；离线状态 `state: stopped` 或终态 `state: error`）；`network show --network ID` 显示单个网络详情（离线查询不带实时快照） |
| `network start` / `stop` / `enable` / `disable` | `start`：清除终态、启用并连接/等待上线（`--json` 输出状态）；`stop`：仅停止本地连接（`Enabled=false`，不删远端）；`enable`/`disable`：仅改本机启用意图 |
| `network refresh` | `network refresh --network ID`：主动 `NETWORK_GET` + `INVITE_LIST` 刷新快照与可见邀请列表 |
| `network delete` / `network remove` | `delete`：仅房主，显式永久删除服务端网络（`NETWORK_DELETE`；成员/邀请/隧道/封禁清除，在线成员终态）；`remove`：仅从本机移除档案与本地密钥（成员“忘记网络”；不向服务端发送删除） |
| `member list` / `member role` / `member kick` | `member list --network ID`（成员数组：`member_id/role/device_name/nickname/online/joined_at/last_seen_at`）；`member role --network ID --member ID --role admin\|player\|guest`；`member kick --network ID --member ID`（拉黑指纹、删隧道、作废邀请、断开） |
| `invite new` / `invite refresh` / `invite show` / `invite list` / `invite revoke` | `invite new --network ID [--ttl 1d\|3d\|7d\|never\|600\|600s]`（房主/管理员 1d/3d/7d/never；玩家只能 600；`--json` 返回 `code`/`invite_id`/`ttl_seconds`/`inviter_role`/`expires_at` 等；`code` 为仅自己的完整 `GLI2-...`）；`invite refresh --network ID`（玩家固定 600；房主/管理员沿用当前 TTL，默认 1d）；`invite show --network ID` 显示自己当前可分享的明文；`invite list --network ID` 先同步刷新 `RefreshNetwork` 再列出可见记录元数据（v0.2.1 引入、v0.2.2/v0.2.3/v0.2.4 沿用的 LN-002：一次性 CLI 进程也会立即得到完整可见历史，不会因初始 `INVITE_LIST` 未到而返回空/遗漏；同步失败不再静默，取消/超时按 CANCELED/TIMEOUT 报告）；`invite revoke --network ID --invite ID` |
| `tunnel list` / `tunnel create` / `tunnel update` | `tunnel list --network ID`；`tunnel create --network ID --name N --protocol tcp\|udp --local-port P --external-port P [--service-id ID]`；`tunnel update --network ID --service ID --name N --protocol tcp\|udp --local-port P --external-port P` |
| `tunnel enable` / `disable` / `delete` / `lock` / `unlock` | `--network ID --service ID`：所有者启停/删除自己的；`lock`/`unlock` 按角色与锁级别（管理员仅锁玩家 `admin` 级/仅解 `admin` 级；房主可锁管理员/玩家为 `host` 级、可解任意级别） |
| `tunnel toggle` / `tunnel check-port` | `tunnel toggle`：托盘语义跨所有在线网络切换自有非保留隧道，逐项打印 ok/skipped/failed；`tunnel check-port --network ID --protocol tcp\|udp --external-port P [--exclude-service ID]` 预检端口占用 |
| `preview <GLI2>` / `import <GLI2> [--name 显示名]` | `preview` 解码预览（不触网，旧码/畸形报错）；`import` 导入并加入（首次恒为访客；成功后等待在线并输出状态；旧 `GLI1` 拒绝；已有有效本地身份则恢复）；`--name` 仅本机显示名 |
| `run [--network ID] [--seconds N]` | 前台事件循环：缺省启动全部 `Enabled` 且非终态网络（`StartEnabled`）；`--network` 只启动/连接该网络；打印状态/事件/托盘摘要；`Ctrl+C`/`SIGTERM`/到时正常退出（真实 `Close`，不删除远端）。`--json` 时输出事件行 |

客户端数据目录（`--data-dir` 或 `GAMELINK_DATA_DIR`；默认 Windows `%APPDATA%\GameLink`，非 Windows 测试回退为 `~/.config/game-link`）内的 `config.json`（v2 非敏感档案，含指纹哈希）、`secrets.dat`（Windows DPAPI `GLDPAPI2` 密文，无明文；非 Windows 仅测试回退 `secrets.json` 0600/`GLFILE2`）、`state.json`（v2 客户端私有终态与回退设备名）、桌面另有 `desktop.json`。旧 v1 `config.json` 被 `NewManager` 拒绝并提示不兼容。

**一个数据目录同一时刻只能有一个活动客户端进程（非常重要）**：后台运行 `gamelink-client --data-dir D run ...` 时，若再用同一 `D` 执行其它一次性命令（如 `invite new`、`member role`、`tunnel create`、`member list`、房主下的 `network show` 等），新会话会以同一身份接管，让正在运行的 `run` 收到 `REPLACED` 并把终态写入 `D/state.json`；之后一次性命令也可能读到该终态而报 `REPLACED`。正确做法：**先正常停止 `run`（Ctrl+C 或 `--seconds`）→ 执行一次性管理命令 → 再重新 `run`**；若已误操作出现 `REPLACED`，先结束该目录的所有进程，再 `network start --network ID`（或重新打开客户端）清除终态。不同成员/管理员/房主各自使用独立 `--data-dir`，它们之间的会话互不干扰（管理员一次性操作不会顶掉房主或玩家的 `run`）。

**客户端核心 Go API（供 GUI 与自动化调用，CLI 与桌面绑定层共用同一 `Manager`）**

稳定 API 以 [`client-v2-api.md`](client-v2-api.md) 为准，摘要：

- 构造/生命周期：`client.NewManager(client.Options{DataDir, AutoStart, ...}) (*Manager, error)`；`Close()`（真实退出、幂等并发安全、不删远端）、`DataDir()`、`SecretStoreName()`、`StartEnabled()`、`WaitReady(ctx,id)`、`StartNetwork/StopNetwork/ConnectNetwork/RemoveNetwork/RefreshNetwork/SetNetworkEnabled`。测试可注入 `Options.FingerprintFunc/DeviceNameFunc/LoopbackBase`（合成指纹/设备名/回环段）与 `Now` 等；正式单实例多网络自动分配唯一回环地址。
- 服务器档案（房主）：`AddHostServer`、`RenameHostServer`、`RemoveHostServer`、`ChangeHostServerAddress`、`HostInfo/HostInfos`、`ProbeHostFingerprint`、`PendingHostFingerprint`、`ConfirmHostFingerprint`、`CreateHostNetwork`、`DeleteHostNetwork`。
- 资料/指纹：`DeviceName()`、`Nickname()`、`SetNickname(raw)`、`FingerprintHash()`。
- 成员/角色/邀请：`Members`、`SetMemberRole`、`KickMember`、`GenerateInvite`、`RefreshInvite`、`CurrentInvite`、`Invites`、`RevokeInvite`、`PreviewInvite`、`ImportInvite`。v0.2.1 引入、v0.2.2/v0.2.3/v0.2.4 沿用（LN-002）：`WaitReady` 返回/网络进入在线时初始 `INVITE_LIST` 已同步并应用，`Status().Invites` 立即包含当前角色可见的完整历史（含 `replaced`/`invalid` 等终态记录）；读取时按当前角色二次过滤，角色变化主动重拉。`RefreshNetwork` 不再静默吞邀请同步错误。完整契约见 [`client-v2-api.md`](client-v2-api.md)。
- 自建隧道：`Tunnels/OwnTunnels`、`CreateTunnel/UpdateTunnel/SetTunnelEnabled/DeleteTunnel`、`LockTunnel/UnlockTunnel`、`CheckExternalPort`。
- 托盘/状态/事件：`Status(id)`、`Statuses()`、`TunnelSwitchState()`、`ToggleAllTunnels(ctx)`、`Subscribe()/Unsubscribe(ch)`。

**本地联调示例（思路；临时数据只放在被忽略的 `.tools/tmp/`，密钥用完即弃；所有命令在仓库根执行）**

1. 构建两个二进制到 `.tools/tmp/`（或 `.tools/bin/`）：
   ```powershell
   pwsh -NoProfile -File scripts/go.ps1 build -o .tools/tmp/gamelink-server.exe ./cmd/gamelink-server
   pwsh -NoProfile -File scripts/go.ps1 build -o .tools/tmp/gamelink-client.exe ./cmd/gamelink-client
   ```
2. 新建 `.tools/tmp/relay`，初始化并启动服务端（高位临时端口，避免 443 特权/冲突）：
   ```powershell
   .tools/tmp/gamelink-server.exe init --config .tools/tmp/relay/server.json --cert .tools/tmp/relay/certs/server.crt.pem --key .tools/tmp/relay/certs/server.key.pem --state .tools/tmp/relay/state.json --listen 127.0.0.1:18443 --server-name "Game Link Relay"
   # 记下 stdout 的 <建房密钥>（glhost_...）与 <证书指纹>（64 hex）；启动（另开终端或后台）：
   .tools/tmp/gamelink-server.exe run --config .tools/tmp/relay/server.json
   ```
3. 准备房主数据目录 `.tools/tmp/host-data` 并固定指纹（先 add，再显式 trust）：
   ```powershell
   $C = '.tools/tmp/gamelink-client.exe'
   & $C --data-dir .tools/tmp/host-data host add --server 127.0.0.1:18443 --host-key '<建房密钥>'
   & $C --data-dir .tools/tmp/host-data host trust --server 127.0.0.1:18443 --fingerprint '<证书指纹>' --yes
   & $C --data-dir .tools/tmp/host-data --json host create --server 127.0.0.1:18443 --name '本地测试网络'
   # 从上一条 JSON 记下 network_id（<NID>）。此时房主命令已退出：网络已持久化、房主离线。
   & $C --data-dir .tools/tmp/host-data --json invite new --network '<NID>' --ttl 1d
   # 从上条 JSON 的 code 字段记下 <邀请码>（GLI2-...，仅本地输出，用完即弃）；不要留在仓库文件里。
   ```
4. 成员数据目录 `.tools/tmp/member-data` 导入（加入为访客并等待在线；命令退出后成员离线但身份已保存）：
   ```powershell
   & $C --data-dir .tools/tmp/member-data --json import '<邀请码>'
   # 输出中的 my_member_id 即 <成员ID>、my_role=4、loopback_ip=127.77.0.1
   ```
5. 在启动任何后台 `run` **之前**完成需要一次性命令的管理操作（角色/邀请/隧道）。例如把成员升为玩家、让玩家建一条自有隧道并生成 600 秒邀请码；同时让**房主**建一条自有隧道用于单成员回显验证：
   ```powershell
   & $C --data-dir .tools/tmp/host-data member role --network '<NID>' --member '<成员ID>' --role player
   & $C --data-dir .tools/tmp/member-data tunnel create --network '<NID>' --name PlayerTCP --protocol tcp --local-port 25565 --external-port 25565
   & $C --data-dir .tools/tmp/member-data invite new --network '<NID>' --ttl 600   # 玩家固定 600 秒
   & $C --data-dir .tools/tmp/host-data tunnel create --network '<NID>' --name HostEcho --protocol tcp --local-port 25566 --external-port 25566
   ```
   > 自有隧道不会在该客户端本机映射给自己：`PlayerTCP` 只能被**另一位**成员客户端映射（需要第二个不同指纹的成员，见下方注意事项），`HostEcho` 会被成员客户端（请求者）映射。单成员 CLI 联调请用 `HostEcho` 做回显；多所有者数据面（玩家/管理员所有者隧道被其他成员请求）由 `tests/`、`client/` 与 `desktop/integration_v2_test.go` 用合成指纹 + `LoopbackBase` 自动验证。
6. 启动参与者（各自独立进程、独立数据目录；**先停再改**：启动后不要再对同一数据目录执行一次性命令）：
   ```powershell
   # 后台或另开终端：成员 run 保持在线（成员作请求者映射房主及其他成员的非自有在线隧道）：
   & $C --data-dir .tools/tmp/member-data run --network '<NID>'
   # 房主上线（宿主在线后 HostEcho 才可路由；成员已有在线会话无需重启）：
   & $C --data-dir .tools/tmp/host-data run --network '<NID>'
   ```
7. 启动任意 TCP 回显后端监听 `127.0.0.1:25566`（所有者的 `local_port`，本机联调就是本机回环）。成员客户端是请求者，会在自己的回环地址（配置/输出中的 `loopback_ip`，首个网络通常 `127.77.0.1`）的 `25566` 上监听；用 `Test-NetConnection`/任意 TCP 客户端连接 `127.77.0.1:25566` 并收发数据应得到回显（例如 `nc 127.77.0.1 25566`，Windows 可用 PowerShell `TcpClient` 或 `.tools` 中的测试 CLI 配套工具）。停止房主 `run`（Ctrl+C/关闭其窗口）后成员仍在线，但 `127.77.0.1:25566` 的连接失败（房主自有隧道离线，映射撤销）；重新启动房主 `run --network '<NID>'` 后回显恢复、成员无需重新加入。服务端重启（停 `gamelink-server run` 再启动，同一 `state.json`）后两端自动重连恢复。玩家自有隧道 `PlayerTCP` 在单成员场景下不会出现在该成员自己的映射里（正确行为）；真实多台设备上由另一成员客户端映射。
8. 需要再做房主一次性操作（例如 `tunnel lock`、`member kick`、`invite new`）时：**先停止** `.tools/tmp/host-data` 的 `run`（Ctrl+C/关闭窗口），执行命令后再启动 `run`；成员的一次性操作同理先停该成员目录的 `run`。管理员的一次性操作（如 `tunnel lock` 玩家隧道）用管理员自己的数据目录即可，不会顶掉正在运行的房主/玩家会话（但若管理员自己也在该目录后台 `run`，仍需先停）。测试结束停止全部进程并删除 `.tools/tmp/` 下临时数据；不要在仓库留下临时密钥、配置或日志。

**同机模拟「多网络 / 多成员」的注意事项**：

- 要模拟「同一个成员加入两个网络」，请把两张邀请码都导入**同一个 `--data-dir`**（同一个 Manager）：客户端会为两个网络分别分配 `127.77.0.1`、`127.77.0.2`，相同对外端口可在不同回环 IP 上并行监听（这正是同机多网络同端口隔离的场景）。
- 若改用另一个数据目录，它会被视为**另一台设备**：Linux/Windows 命令行在同一主机上的合成/真实指纹相同，因此**同一网络**内用第二个数据目录导入会被 `FINGERPRINT_IN_USE` 拒绝；要模拟不同成员，请使用不同的真实设备/虚拟机（不同硬件指纹），或在 Go 测试中通过 `Options.FingerprintFunc` 注入合成指纹；同一网络内每个成员可拥有不同的 `external_port`，但在同一主机上不同数据目录的客户端默认都取 `127.77.0.1`，不同成员映射同一 `external_port` 时会本机回环端口冲突（真实不同主机无此问题）。同机多成员联调优先使用 Go 测试的 `LoopbackBase` 机制（见 `desktop/integration_v2_test.go`、`tests/qa_harness_test.go`）。
- 同机「多网络同端口」与「多成员」是两件事：前者同一数据目录会自动分配不同回环 IP；后者需要不同设备/合成指纹与不冲突的端口。

自动化集成测试不依赖手工步骤：`tests/`、`client/`、`desktop/integration_v2_test.go` 用回环地址、临时端口与合成证书/密钥/指纹直接拉起服务端与客户端。

### 5.3 复现质量门

提交前至少运行：

```powershell
pwsh -NoProfile -File scripts/check.ps1
```

`check.ps1` 只覆盖根模块（`gofmt`、`go vet`、`go test ./...`、`go build ./...`），其中 `go test ./...` 包含 `tests/` 的独立 QA 套件（较慢，Windows 约 60–130 秒）。若修改了 `desktop/`，还需单独运行 `desktop/scripts/check.ps1`。CI 会运行同样的检查（根模块在 Linux，桌面在 Windows）。

**当前验证边界（v0.2.4，如实披露）**：

- **已在 Windows 开发机与本机 WSL2 Linux 实际执行（v0.2.4，独立 QA `t5/qa-verify-024`；详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12）**：根 `scripts/check.ps1` exit 0（72.4s：gofmt、vet、`go test ./...`、build）；`desktop/scripts/check.ps1` exit 0（`tsc --noEmit`、vitest 7 文件 67 用例、vite 生产构建 `index-ChNllan4.js` 361.58 kB / gzip 112.13 kB、Go gofmt/vet/test）；桌面 Go 无缓存 `go test ./... -count=1 -v` exit 0（`desktop` 含 `FullFlow`、`CloseReleaseAndRestart`、`MemberInviteHistoryAtOnline` 三个真实 `gamelink-server 0.2.4` + `client.Manager 2.0.4` 集成测试 + 6 个单测；`desktop/shell` 13 用例；**22 顶层 PASS + 3 子测试 PASS / 0 FAIL**，`Boot.About.Version=="0.2.4"`）；`dist/GameLink.exe` 发布候选 **15,796,736 字节（约 15.06 MB）/ SHA-256 `f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`、PE `0.2.4`/`0.2.4.0`、mtime `2026-12-25 19:57:47 +08:00`**（`t4/desktop-v024` 重建，`t5` 只读复核一致且与 `desktop/README.md` 相符，未启动）。**Windows 原生（非 `-race`）**：QA04 `-count=300` **PASS 114.508s**、`-count=500` **PASS 199.691s**（0 FAIL / 0 PORT_CONFLICT）；`TestPortAllocator* -count=1` PASS 0.313s、`-count=50` PASS 13.049s；端口密集子集 `-run 'TestQA04|TestPort|TestQA05|TestQA06|TestQA07|TestQA08|TestQA01|TestQA03' -count=10` **PASS 191.826s**；`tests -count=2 -shuffle=on` **PASS 128.423s**（44 顶层×2）；Windows 无 `.git` 副本（270 文件、无 `.tools`）`go test ./tests/ -count=1 -v` **43 顶层 PASS + 1 SKIP / 0 FAIL，子测试 70 PASS**（唯一 SKIP 为按设计不递归的 `TestQA09_SourceCopyWithoutGit`）；QA09/QA10/SecretStoreMagicSync/OldVersionIncompatible/LN-002 全 PASS（`version_metadata_v024`；`candidates=267 textScanned=252 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=37`）。**本机 WSL2 Ubuntu 24.04.5（Linux 6.18 系列内核（WSL2，microsoft-standard-WSL2），20 vCPU，Go 1.27.5，gcc 可用，`CGO_ENABLED=1`，最终工作树无 `.git` 副本 270 文件，单进程顺序）真实 Linux `-race`/Linux 运行**：QA04 `-count=500` 连续 **3/3 PASS**（131.481s / 136.753s / 133.169s；0 FAIL、0 PORT_CONFLICT、0 bind 错误、0 8s 超时）；`TestPortAllocator* -count=1` PASS 0.033s（Linux 上 wildcard 忙候选子断言实际执行通过）、`-race -count=3` PASS、定向 `-race -run '^TestPortAllocator|^TestQA04_ClientHostOfflineRestartAndDelete$' -count=10` PASS 7.002s；全量 `tests -count=2 -shuffle=on` PASS 57.226s；全量 `go test -race ./tests/ -count=1` **PASS 37.738s**（exit 0，0 FAIL，0 DATA RACE/panic）。**注意**：WSL2 的 `-race` 仅覆盖 `tests` 包，且 WSL2 是同一开发机上的虚拟化 Linux；**Windows 原生未启用 `-race`，不得称 Windows `-race` 通过**。负向对照/诊断（非最终代码）：旧分配序列 500,000 次回放 TCP 重名 232/UDP 重名 14；旧临时范围 `syncfix_a` 在 `qa_persistence_test.go:549` 捕获 guest `admin-udp` listener `bind: address already in use`（LN-R023-02 根因），最终夹具下不再出现。**历史外部证据（v0.2.3，继承）**：外部独立 Linux 完整 `-race ./...` 8/8、定向压力全过、LN-R022-01 closed，B1–B4/C1–C4 实机 PASS（含 B4/C-upgrade v0.2.0→v0.2.3）。**v0.2.4 自身的完整 `-race ./...` 多轮、外部 A5 与 Docker/systemd 0.2.4 实机仍待外部复测**；最终数字与命令证据见 QA 报告 §12、[`release.md`](release.md) 与 [`release-v0.2.4.md`](release-v0.2.4.md)。**`t7/release-v024` 最终集成复跑（2026-12-25，Windows 原生非 `-race`；日志 `.tools/tmp/release-v024/`，详见 [`final-acceptance-v0.2.4.md`](final-acceptance-v0.2.4.md) §4）**：根 `scripts/check.ps1` exit 0（73.4s）；`desktop/scripts/check.ps1` exit 0（13.6s，vitest 7 文件 67/67、`index-ChNllan4.js` 361.58 kB）；桌面无缓存 Go **22 顶层 + 3 子测试 PASS / 0 FAIL**（3.9s）；`tests -count=2 -shuffle=on -v` **88 PASS / 0 FAIL / 0 SKIP**（135.5s，44 顶层×2，seed `1798206589113774200`）；`TestPortAllocator* -count=50` **350 顶层 + 200 命名子测试 PASS / 0 FAIL**；QA04 `-count=300` **300/300 PASS**（94.212s）、`-count=500` **500/500 PASS**（171.734s），共 800 PASS / 0 FAIL / 0 PORT_CONFLICT / 0 bind 错误 / 0 超时；最终文档后 QA09/QA10 exit 0（QA09 `candidates=270 textScanned=255 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=37`，QA10 全子测试 PASS）、文档自检 exit 0（41 Markdown / 37 目标 / 1220 链接 / 248 表格 / 0 违规）；无 `.git` 副本 270 文件（`hasGitDir=False`）`go build` exit 0（1.3s）+ 完整 `tests` **43 顶层 PASS + 1 SKIP / 0 FAIL，子测试 70 PASS**（墙钟 32.4s、`ok …/tests 31.669s`；唯一 SKIP 为按设计不递归的 `TestQA09_SourceCopyWithoutGit`）；Linux 交叉 build/vet/10 包 `test -c`/arm64 build 全 exit 0（16.0s，仅编译）；Windows `-race` 尝试因无 gcc 构建失败（exit 1）。`t7` 已清理旧 v0.2.3 `dist/` 文件与临时残留，当前 `dist/` 仅 `GameLink.exe` 候选。
- **未在外部真实环境执行（需外部按 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md) 复测）**：**v0.2.4 自身的外部独立 Linux 主机 A5（最高优先）**——QA04 `-count=200`、`-count=300`（建议 `-count=500`）全部 PASS/0 FAIL/0 PORT_CONFLICT（关闭 LN-R023-01 的直接依据）、`TestPortAllocator*` 回归、其它端口密集/restart 多轮与整体 `tests`；**A3 多轮完整 `CGO_ENABLED=1 go test -race -count=1 ./...` 连续至少 5 轮（建议 8 轮）**全部 exit 0/0 DATA RACE/0 FAIL + `client -race -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v`、owner-ready `-race -count=100`、restart `-race -count=20/50`、同步 3 测试 `-race -count=20`、client 全包 `-race -count=3 -shuffle=on`、`TestQA05_V023MemberReconnectUDPRecovery -race -count=50`、`TestPortAllocator* -race`、Unix 属主回归（v0.2.3 已 8/8 PASS，v0.2.4 改了 `tests/` 端口分配器须重新回归）；A2/A4.4/A4.6。**v0.2.4 自身的 Docker 8443/udp 与 systemd 443/udp 0.2.4 实机冒烟**（本机 Docker 不可用、QA10 仅静态审查并记录 `DOCKER-UNAVAILABLE`；v0.2.3 外部 B1–B4/C1–C4 已 PASS，但 0.2.4 版本字符串须自行冒烟；可选 B4/C-upgrade v0.2.0→v0.2.4 仅附带 compat 时，已无必跑升级缺口）。**LN-R023-02 产品运行时未修复**（仅测试侧规避与文档指引；Windows 未复现）。**历史外部证据**：v0.2.3 外部独立 Linux 已完成完整 `-race` 8/8、定向压力全过（LN-R022-01 closed）与 B1–B4/C1–C4 实机 PASS（含 B4/C-upgrade v0.2.0→v0.2.3）；这些不替代 v0.2.4 自身复验。
- **其它未实跑**：Windows 开发机原生 `-race` 未运行（本机 `CGO_ENABLED=0` 无 gcc；真实 `-race` 证据来自 WSL2 Linux，且 WSL2 不是外部独立主机）；真实硬件（`MachineGuid`+SMBIOS UUID）指纹采集与“换硬件后变化”未在真实硬件上验证（测试经 `Options.FingerprintFunc` 注入合成哈希）；真实公网/WAN、跨 NAT、路径 MTU（阶段 D 需真实云测试机 + 第二台外网主机；4 vCPU VM 足以做功能/正确性验证但不能替代公网第二主机）；真实 Windows 通知区托盘点击/动态菜单刷新、WebView2 窗口隐藏/恢复、关闭询问弹窗、`WM_QUERYENDSESSION` 关机放行、任务栏最小化与托盘隐藏差异、SmartScreen/代码签名（需交互式桌面人工按 `desktop/README.md` 第 7 节复核；`t4`/`t5` 未启动 v0.2.4 release exe）；真实 Windows 人工复核按 `server-retest-v0.2.4.md` 阶段 W 如实标 `NOT RUN`，直到有人在实际桌面会话完成；GitHub Actions 实际运行、第三方供应链审计未做；**captain 冻结尚未执行**：v0.2.4 源码归档、新版 `dist/SHA256SUMS`、`RETEST-HANDOFF-v0.2.4.md`、可选 `dist/compat/` 兼容输入与 annotated `v0.2.4` 标签待 captain 在最终提交上生成；`t7/release-v024` 已完成最终集成并产出 [`final-acceptance-v0.2.4.md`](final-acceptance-v0.2.4.md)，已清理旧 v0.2.3 `dist/` 文件，当前 `dist/` 仅含 `GameLink.exe` 候选（无 v0.2.4 归档或校验文件）。
- 根模块与桌面模块的既有 v1 测试已按 v2 语义重写；旧报告 [`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md) 与 [`tests/QA-REPORT-v0.1.1.md`](../tests/QA-REPORT-v0.1.1.md) 仅作历史。

## 6. 图形客户端（`desktop/`）

`desktop/` 是独立的 Wails v2.17.4 工程（独立 Go module `github.com/game-link/game-link/desktop`，通过 `replace github.com/game-link/game-link => ../` 引用根模块的 `client` 包；`desktop/wails.json` 的 `name`/`outputfilename` 为 `GameLink`，`productVersion=0.2.4`；前端位于 `desktop/frontend`，Vite + React 19），负责：

> 界面功能、命令、截图与真实模式细节以 [`desktop/README.md`](../desktop/README.md) 为准；本节为开发文档视角的摘要。

- **界面**：暗色中文，侧边栏「网络 / 隧道、日志、设置、关于」；网络页筛选「我创建的 / 我加入的」、右上角「导入邀请码」「创建网络」；网络卡片含状态开关、**隧道面板**（添加隧道/编辑/启停/锁定/解锁/删除，所有者双层显示、角色徽标、状态标签与锁定者说明、上限/配额提示）、**成员面板**（角色徽标、昵称/设备名双层显示、在线/离线、加入时间、最近在线、角色调整/移出）、**邀请码面板**（「我的邀请码」生成/更换/撤销/复制、时长选项：房主/管理员 1 日/3 日/7 日/长期、玩家固定 600 秒无时长控件；可见记录表与撤销）；「删除网络」为房主显式永久删除。
- **设置页**：「个人资料」（全局昵称 + 只读设备名）；「启动时自动连接已启用的网络」；「关闭主窗口时」（每次询问/最小化到托盘/直接退出）；「中继服务器与建房密钥」（添加/编辑/删除，掩码 `glhost_••••<末4位>`；未固定指纹的服务器有「验证指纹」→「确认服务器指纹」对话框展示完整 SHA-256 →「确认并固定指纹」；被房主网络引用的服务器不可改址/删除）；「数据与安全」（凭据存储 DPAPI `secrets.dat`、内存日志、回环、版本说明）。日志页：级别/范围/关键词筛选、复制、清空（二次确认）。关于页：版本/运行时/存储说明、「复制诊断信息」。
- **真实后端**：`desktop/live_backend.go` 把 `Backend` 接口映射到真实 `client.Manager` v2（`Statuses/Status` → DTO，`CreateHostNetwork+GenerateInvite`、`DeleteHostNetwork`、`ImportInvite`、`SetMemberRole/KickMember`、`GenerateInvite/RevokeInvite`、隧道 CRUD/启停/锁/解锁、`ToggleAllTunnels`、`HostInfo*/Add/Rename/Remove/ChangeAddress/Probe/Confirm`、`Close`、`Subscribe` 事件循环）；`App` 维护关闭状态机、托盘控制器（`TunnelSwitchState` 驱动菜单）、`autoConnect` 与 `desktop.json` 偏好叠加、`gamelink:event` 事件桥（`state-changed`/`toast`/`close-requested`）。错误经 `*client.Error.Message` 本地化为中文。原 Go Mock 后端已删除；生产前端构建（`__GAMELINK_ALLOW_MOCK__=false`）裁剪 TS Mock 与演示种子，exe 内不含演示存储键/邀请码/演示设备名；浏览器 `npm run dev` 与 vitest 仍用 Mock/测试夹具，仅供界面预览与前端测试，不代表真实核心（缺失 Wails 绑定的生产 dist 会明确报错而不是回退演示）。
- **托盘**：`desktop/tray.go`/`tray_windows.go`（`github.com/energye/systray v1.0.3`，纯 Go Win32 通知区，无 cgo、无额外运行时；应用图标内嵌）；`desktop/shell/tray.go` 为平台无关菜单状态模型（文案/置灰/动态更新）。左键单击/双击显示窗口；右键「显示主窗口 / 动态 开启或关闭所有隧道 / 退出 Game Link」；退出直退。隐藏窗口不调用任何 `Manager` 方法。
- **关闭偏好**：`desktop/shell/close.go` 三态 `ask/tray/quit`（未知/空归一为 `ask`）；`OnBeforeClose` 对 Ask 阻止关闭并发 `close-requested`（前端 `CloseBehaviorDialog`：默认焦点「最小化到托盘」、Esc=最小化、未勾选不保存、勾选才记住），对 Tray 仅 `runtime.WindowHide` 并阻止关闭，对 Quit/显式退出放行；`OnShutdown` 才停止托盘/关机监听并 `backend.Close()`（`Manager.Close` 幂等并发安全）；`shutdown_windows.go` 监听 `WM_QUERYENDSESSION`/`WM_ENDSESSION` 后一律放行。`desktop.json` 原子写入（`version`、`closeBehavior`、可选 `autoConnect`；0600；兼容读取旧版 v1 文件）。
- **真实集成测试**：`desktop/integration_v2_test.go` 自构建并启动真实 `gamelink-server` v2 子进程（合成证书/密钥/`127.0.0.1` 临时端口）+ 真实 `client.Manager` v2，经 App 绑定层覆盖服务器 TOFU/编辑、建房/邀请替换撤销、访客入网/GLI1 拒绝、昵称双向同步、访客→玩家→管理员及越权拒绝、玩家配额/端口冲突/管理员锁/房主锁升级/解锁/删除恢复、房主与管理员的隧道边界、托盘 toggle（房主关闭/开启；锁定管理员置灰不绕过；玩家启用 1 跳过 1 摘要）、踢出（终态 `KICKED`/拉黑/日志）、删除网络（`NETWORK_DELETED`）、真实退出释放（房主离线成员与成员隧道仍在线）、幂等 `Close`、同数据目录重启恢复与 `StartAutoConnect` 自动上线。v0.2.1 引入、v0.2.2/v0.2.3/v0.2.4 沿用的 `desktop/invite_sync_ln002_test.go`（`TestDesktopIntegrationV2MemberInviteHistoryAtOnline`）：真实 server 0.2.4 子进程 + 真实 client.Manager 2.0.4，管理员生成/替换邀请码后桌面快照含 replaced+active 完整历史且不含房主；真实退出 + 同数据目录重启后 `WaitReady` 返回立即 `GetBootstrap`（无 sleep/轮询）及首份 `online` 的 `state-changed` 推送都含完整历史与恢复的当前 GLI2 明文；降为玩家后仅自己历史且明文清除。
- **构建产物**：Wails 原始输出 `desktop/build/bin/GameLink.exe`，`desktop/scripts/build.ps1` 复制到仓库根 `dist/GameLink.exe`。**v0.2.4 发布候选**：**15,796,736 字节 / 约 15.06 MB**，SHA-256 **`f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`**（`t4/desktop-v024` 重建并覆盖 `dist/GameLink.exe`；`dist` 与 `desktop/build/bin` 字节一致、同哈希、同 mtime `2026-12-25 19:57:47`（+08:00）；独立 QA `t5` 只读复核一致、未启动；最终以冻结后 Release 附件随附 `SHA256SUMS` 与实际文件为准），PE `FileVersion`/`ProductVersion=0.2.4`（固定版本 `0.2.4.0`）、`FileDescription=Game Link（鸽链）桌面客户端`、`ProductName=Game Link（鸽链）`；`go version -m` 含 dep `github.com/game-link/game-link => ../ (devel)`；exe 字节扫描含「旧版 GLI1 邀请码不兼容 v0.2.4」、不含 v0.2.3/v0.2.2 及演示标记；单文件内嵌前端与图标，无安装器。v0.2.4 桌面仅版本元数据、版本相关文案/测试期望与重建，未改依赖/协议/DTO/前端业务逻辑。**历史 v0.2.3 产物**：15,796,736 字节 / `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`（PE `0.2.3`/`0.2.3.0`），仅作历史记录，**不是 v0.2.4 的校验值**（与 v0.2.4 字节数相同但哈希不同，必须用新 SHA-256 校验）。**历史 v0.2.2 产物**：15,794,176 字节 / `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`（PE `0.2.2`/`0.2.2.0`）。**历史 v0.2.1 产物**：15,794,176 字节 / `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`（PE `0.2.1`/`0.2.1.0`）。**历史 v0.2.0 产物**：15,782,400 字节 / `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`（PE `0.2.0`/`0.2.0.0`）；v0.1.1（15,242,752 字节 / `a456476f…2bb748`）与 v0.1.0（`e7cef248…ebdf90`）亦仅作历史，见归档的 [`release-v0.2.3.md`](release-v0.2.3.md)、[`release-v0.2.2.md`](release-v0.2.2.md)、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.0.md`](release-v0.1.0.md)。`desktop/screenshots/mock-preview/` 若存在，是浏览器 TS Mock 界面设计预览（带演示模式字样与虚构数据），不是真实 exe 运行截图。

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
npm run build      # tsc --noEmit && vite build（生产构建，__GAMELINK_ALLOW_MOCK__=false，裁剪 Mock 与演示种子）
npm run dev        # http://127.0.0.1:5173，仅开发预览使用 TS Mock 数据
npm test           # vitest run：7 个文件 67 项（nickname/validators/permissions/tray/mock bridge/wails bridge/app UI）
```

- 桌面开发热重载：`pwsh -NoProfile -File desktop/scripts/dev.ps1`（`wails dev`，需要可用的桌面会话）。
- 桌面质量门：`pwsh -NoProfile -File desktop/scripts/check.ps1`（前端 typecheck + test + build；Go `gofmt` + `vet` + `test`，含真实集成），与根模块的 `scripts/check.ps1` 相互独立。仅 Go：`cd desktop; pwsh -NoProfile -File ..\scripts\go.ps1 test ./... -count=1`。
- 运行要求：Windows 10 2004 (19041) 及以上或 Windows 11 x64；需要 Microsoft Edge WebView2 Runtime（Windows 11 通常自带）；普通用户权限即可，无需管理员。exe 未做代码签名，首次运行可能触发 Windows SmartScreen「未知发布者」提示，不要承诺无警告。
- **数据目录与文件（v0.2.4）**：默认 `%APPDATA%\GameLink`（`client.DefaultDataDir()`；首次启动按需创建），可用环境变量 `GAMELINK_DATA_DIR` 覆盖（隔离测试/便携运行；核心以 `0700` 创建）。目录内：`secrets.dat`（建房密钥/自己的邀请密钥明文/设备种子；`GLDPAPI2` 前缀 + DPAPI `CryptProtectData` 当前用户作用域 + v2 entropy 的密文，无明文；旧 `GLDPAPI1` 不兼容）、`config.json`（`version: 2` 非敏感档案：全局昵称、服务器、网络档案含成员 ID/当前角色/指纹哈希/设备名/自建隧道登记/自己的邀请摘要）、`state.json`（v2 客户端终态/回退设备名）、`desktop.json`（`closeBehavior`、`autoConnect`）。桌面日志仅在内存环形缓冲（最多 500 条，重启清空，不落盘、不上传）；桌面后端不读写明文密钥，只显示核心返回的掩码。集成/QA 断言 `secrets.dat` 以 `GLDPAPI2` 开头且不含 `glhost_`/`GLI2-`/邀请哈希/载荷明文；`config.json`/`state.json`/`desktop.json`/日志同样不含明文密钥，重启同目录后成功解密取回同一邀请码。
- **旧版数据不兼容**：v0.2.4 的 `client.NewManager` 遇到 v1 `config.json` 返回明确版本错误（启动页/CLI 显示）；需清空旧数据目录或改用新目录，重新配置服务器/建房密钥（来自 v0.2.4 `init`）并导入新的 `GLI2` 邀请码。
- **注意事项**：不要在 `desktop/` 源码、前端资源或截图中写入真实服务器地址、建房密钥、邀请码、真实指纹或本机用户名/路径；测试只注入合成指纹/设备名。前端构建产物（`desktop/frontend/dist/`）、`node_modules/`、`dist/`、`build/bin/`、`*.exe` 等都在 `.gitignore` 中，不要提交；`desktop/build/` 下需跟踪的图标/manifest/版本资源不忽略，发布/归档以当前仓库实际文件为准。根模块的 `scripts/check.ps1` 不覆盖 `desktop/`；改动绑定层时请同时运行 `desktop/` 自己的检查与根模块检查。

## 7. 编码约定（v0.2.4）

- **格式**：`gofmt` 必须无差异；导出标识符写清文档注释（中文即可，与现有代码风格一致）。
- **错误语义**：控制响应只依赖 `error.code`（`protocol.Code*`），不要依赖 `message` 文本；连接关闭用 `protocol.ConnErr*`（含 `ConnErrNetworkDeleted`）；中继流用 `protocol.RelayErr*`（`0x2001–0x200C`，含 `OWNER_OFFLINE/TUNNEL_DISABLED/TUNNEL_LOCKED/QUOTA_DISABLED/GUEST_RETAINED`）。客户端自有错误码见 `client.ErrCode*` 与 [client-v2-api.md](client-v2-api.md) §2。新增/修改错误码先改协议文档与 `pkg/protocol`。
- **角色与权限**：角色是 `uint8` 枚举 1..4，JSON 中为整数；服务端每次请求读成员当前角色并用 `pkg/protocol/roles.go` 的 `Can*` 辅助强制；客户端/界面用同一套规则预检，不复制出第二套矩阵。任何权限检查都以服务端为准。
- **指纹与隐私**：原始硬件标识只允许出现在平台采集函数局部变量；跨函数/跨层只传 `protocol.DeviceFingerprintHash`。日志、错误信息、`message`、事件、快照、`state_file` 元数据中**禁止**出现原始分量、邀请密钥明文、建房密钥、设备种子、签名、中继负载；`state_file` 仅保存哈希与元数据。非 Windows 的合成指纹/文件密钥存储必须保持“仅测试”语义，不放宽 Windows 断言；当前 `client/secret_other.go` 的测试回退容器魔数是 **`GLFILE2`**（`secrets.json`，0600，`file-test-fallback`），v0.2.1 的 LN-001 已让测试/文档与实现同步，v0.2.3 与 v0.2.4 均未改动 `client/secret_*.go`；不要改回旧魔数或写成生产格式。Windows 生产始终是 `GLDPAPI2`/`secrets.dat`。
- **状态/持久化**：v2 状态变更遵循协议不变量（锁 actor 约定、玩家配额/访客保留标记、active 邀请唯一/角色一致/邀请者有效、`key_hash` 全记录唯一、`expires_at=created_at+ttl`、历史上限 128、隧道 `online` 不持久化）。每次成功变更先原子落盘再回成功；失败不得半应用。启动拒绝 v1/损坏状态且不覆盖旧文件。`ServerState.Validate` 过严先报告 architect，不要绕过。
- **并发写**：同一控制流上的并发写入必须经 `protocol.FrameWriter` 串行化；每个连接/协程要有 recover 或等价边界，写操作有截止时间。客户端本地快照与邀请事件应用已有串行化保护（`applyMu`/`inviteMu`），新增并发路径需说明锁顺序；`Manager.Close` 幂等/并发安全，重新退出需等待清理完成。
- **长度上限**：读帧前不得按未校验的 `length` 预分配；控制帧按通告的 `max_control_payload`（默认 128 KiB、硬上限 1 MiB），认证前 ≤4096，流前导 ≤1024，数据报按协商/配置上限。
- **随机数**：密钥、nonce、ID、令牌只用 `crypto/rand`；不要用 `math/rand`。
- **时限与清理**：断线、退出、被移出、角色变更、锁定、隧道删除、网络删除、服务端停机时关闭本地套接字/流/路由并释放计数，避免 goroutine 泄漏或跨测试端口残留。`LoopbackBase` 仅供测试注入独立回环段，正式客户端自动唯一分配。
- **依赖**：根模块只保留 `quic-go` 与必要的 `golang.org/x/sys`（直接依赖，用于 Windows 注册表/系统 API）；`desktop/` 新增 `energye/systray v1.0.3`；引入其它第三方依赖需先评估并协调，`go.sum` 一并提交。
- **兼容性**：协议变更遵循 [`protocol.md`](protocol.md)；v2 的固定标签（`gamelink/v2/*`）、角色整数、TTL、错误码、状态版本不可静默改动。破坏性变更必须升协议版本并通知全队；v0.1.x 数据不迁移是 v0.2.0 的明确决定，v0.2.1、v0.2.2、v0.2.3 与 v0.2.4 沿用且不改变协议/状态格式（v0.2.3 的客户端修复不涉及协议/状态；v0.2.4 仅改 `tests/` 与版本元数据，也不涉及协议/状态）。

## 8. 安全开发规则

1. 测试与文档只用**占位符或合成数据**：文档域名用 `example.com` / `relay.example.com`，IP 用回环/文档保留段/私有段或 `<YOUR_SERVER_IP>`；密钥、邀请码、ID、签名只用测试夹具中的合成字节或 `crypto/rand` 现场生成；真实格式的 `glhost_` 密钥/`GLI2-` 明文码/证书/DPAPI 密文不得写入文档或测试向量以外的文件。
2. 不把真实服务器地址、真实域名、真实公网 IP、真实证书/私钥、真实建房密钥/邀请码、设备种子、原始设备指纹标识、抓包、日志或本机绝对路径写进源码、测试夹具、注释、文档、截图或提交信息。文档中的 Windows 路径用 `%APPDATA%\GameLink` 等环境占位符，不写用户名。
3. 不提交 `.tools/`、`dist/`、`node_modules/`、二进制产物、真实配置（`server.json`、`*.local.json` 等）、`certs/`、`data/`、`*.pem`、`*.key`、`*.log`、`secrets.dat`。`.gitignore` 已覆盖这些路径；如发现遗漏请补规则而不是提交文件。
4. 测试只能在回环地址上启动监听（`127.0.0.1`、`127.77.0.0/16`），不得绑定公网接口或向外部主机发起真实连接。指纹测试只用合成分量或 `Options.FingerprintFunc`，不读取真实 `MachineGuid`/SMBIOS 写进夹具。
5. 复现问题时对日志脱敏：替换真实地址、成员名、设备名、指纹哈希、邀请码与密钥；优先用合成环境复现。不要对真实 `%APPDATA%\GameLink` 跑本地联调（CLI 默认会读它；始终显式 `--data-dir` 指向隔离临时目录）。
6. 真实密钥一旦曾进入 git 历史或公开渠道，仅删除文件不够：必须轮换该密钥/证书/邀请码，并评估是否重写历史。

### 提交前自查

```powershell
git status --short                       # 确认没有误加证书、配置、状态、日志、工具链、产物
git status --ignored --short             # 复核被忽略文件：仓库根不应遗留 *.exe 等临时构建产物
git diff --cached --stat                 # 复核将提交的文件清单
git diff --check                         # 空白/冲突标记
git grep -nI -e '-----BEGIN' -- ':!docs' -- ':!tests/QA-REPORT*'   # 仓库中不应出现真实 PEM 私钥/证书块
```

另外请人工检查所有包含 `glhost_`、`GLI1-`、`GLI2-` 的命中：协议文档与测试中的**合成已知答案向量**可以保留（独立 QA 的扫描器只精确放行这些向量），任何看起来像真实凭据或真实主机的内容都必须移除并视为已泄露、尽快轮换。文档中的邀请码一律写 `GLI2-...`/`GLI2-…` 占位；完整 216 字符的合成向量只允许出现在 `docs/protocol.md`、`pkg/invite/invite_test.go` 与 QA 测试的精确放行处。被 `.gitignore` 忽略的二进制（如误落在仓库根的 `gamelink-client.exe`）不会出现在 `git status` 常规输出中，发布前请结合 `git status --ignored` 与目录清单确认它们已被删除，且从未被打进发布压缩包或源码归档。独立 QA 的 `TestQA09_RepositoryHygieneAndSecretScan` 会扫描候选文本/图像并精确计数合成向量命中；文档/配置改动后请重跑它。

## 9. 文档约定

- 语言：简体中文；术语与 [`protocol.md`](protocol.md) 一致：**网络**（不再用“房间”指代持久化 Network；历史文档保留原词）、房主、管理员、玩家、访客、成员、隧道（不再用“服务”指代端口映射；历史归档保留原词）、所有者、请求者、建房密钥、设备指纹哈希、邀请码、回环映射、`state_file`。
- 版本标注：当前文档统一写 **v0.2.4 / 协议 `gamelink/2`**（服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）；v0.1.0/v0.1.1、v0.2.0、v0.2.1、v0.2.2 与 v0.2.3 的发布/验收/复测文档只作历史存档并在顶部注明，不适用于当前 v0.2.4。当前测试回退容器魔数为 `GLFILE2`；不要在新文档中保留 `gamelink/1`、`GLI1`（旧码被拒绝的说明除外）、`ROOM_*`、`DEVICE_REVOKED`、`ROOM_CLOSED`、`InviteInvalidGrace`、`GLDPAPI1`（作为 v1 旧格式说明除外）或旧回退魔数（仅历史归档原文除外）作为当前行为。
- 占位符：`<YOUR_SERVER_IP>`、`relay.example.com`、`/var/lib/gamelink`、`/etc/gamelink`、`<建房密钥>`、`<邀请码>`、`<64hex>`、`<BACKUP_DIR>`、`%APPDATA%\GameLink` 等；绝不放真实值或本机用户名/绝对路径。
- 命令：以实际二进制 `--help` 与脚本为准；每处改动后可运行文档中可执行的检查（链接/围栏/表格/敏感扫描/QA09/QA10）。无法在当前环境执行的（Docker、systemd、真实桌面托盘、`-race` 等）要明确标注「未实跑」，不得宣称已验证。归档校验值以随交付的 `SHA256SUMS` 为准，不把归档自身哈希写进会被打进同一归档的文档。
- 链接：文档间使用相对链接；提及仓库文件时链接到对应路径（根 README 指向 `docs/...`，`docs/` 内指向同目录或 `../tests/QA-REPORT.md`）。归档文件的链接语义已在顶部注明。
- 安全措辞：如实说明「服务端可见明文」「邀请码是持有即凭证但仅访客」「管理员不是房主/不能管理管理员或房主」「被移出是每网络指纹永久拉黑、换码不解除、换设备可重新加入」「指纹是客户端自算可伪造，不是硬件认证」「纯内存模式重启丢全部状态」「v0.2.x（当前 v0.2.4，自 v0.2.0 起）与 v0.1.x 不兼容、不迁移」「LN-R023-02 为低风险产品边界（`external_port` 避开系统临时端口范围；运行时未改、非 v0.2.4 阻断）」等限制，不做过度承诺。

文档索引：[README](../README.md) · [architecture.md](architecture.md) · [protocol.md](protocol.md) · [protocol-v2-notes.md](protocol-v2-notes.md) · [client-v2-api.md](client-v2-api.md) · [security.md](security.md) · [deploy-docker.md](deploy-docker.md) · [deploy-systemd.md](deploy-systemd.md) · [faq.md](faq.md) · [release.md](release.md) · [release-v0.2.4.md](release-v0.2.4.md) · [server-retest-v0.2.4.md](server-retest-v0.2.4.md)（当前；最终验收报告 [`final-acceptance-v0.2.4.md`](final-acceptance-v0.2.4.md)） · [release-v0.2.3.md](release-v0.2.3.md) · [server-retest-v0.2.3.md](server-retest-v0.2.3.md) · [final-acceptance-v0.2.3.md](final-acceptance-v0.2.3.md)（历史） · [release-v0.2.2.md](release-v0.2.2.md)（历史） · [release-v0.2.1.md](release-v0.2.1.md)（历史） · [server-retest-v0.2.1.md](server-retest-v0.2.1.md)（历史） · [final-acceptance-v0.2.1.md](final-acceptance-v0.2.1.md)（历史） · [release-v0.2.0.md](release-v0.2.0.md)（历史） · [server-retest-v0.2.0.md](server-retest-v0.2.0.md)（历史） · [final-acceptance-v0.2.0.md](final-acceptance-v0.2.0.md)（历史） · [release-v0.1.1.md](release-v0.1.1.md) · [release-v0.1.1-checklist.md](release-v0.1.1-checklist.md) · [release-v0.1.0.md](release-v0.1.0.md) · [final-acceptance-v0.1.1.md](final-acceptance-v0.1.1.md) · [final-acceptance.md](final-acceptance.md) · [server-retest-v0.1.1.md](server-retest-v0.1.1.md) · [server-test-agent-brief.md](server-test-agent-brief.md) · [SECURITY.md](../SECURITY.md) · [LICENSE](../LICENSE) · [tests/QA-REPORT.md](../tests/QA-REPORT.md) · [tests/QA-REPORT-v0.2.3.md](../tests/QA-REPORT-v0.2.3.md) · [tests/QA-REPORT-v0.2.1.md](../tests/QA-REPORT-v0.2.1.md) · [tests/QA-REPORT-v0.2.0.md](../tests/QA-REPORT-v0.2.0.md)

## 10. 常见开发问题

| 现象 | 处理 |
|---|---|
| `go.ps1` 报「未找到 `.tools/go`」 | 先运行 `pwsh -NoProfile -File scripts/bootstrap-go.ps1` |
| `bootstrap-go.ps1` 下载慢或超时 | 检查网络/代理；脚本用 `curl.exe` 支持重试；下载的压缩包会做 SHA-256 校验，失败会删除重下。不要绕过校验使用来源不明的 Go 包 |
| 依赖校验超时（`sum.golang.google.cn` 不可达） | 在 shell 设置 `$env:GOSUMDB = 'sum.golang.org'` 或你的环境可用的校验和数据库/代理后重跑 `go.ps1` |
| `go test` 报 `unsupported client config version 1` 或服务端报配置/状态版本错误 | 客户端目录/服务端目录残留了 v0.1.x 的 `config.json`/`server.json`/`state.json`。v0.2.x（当前 v0.2.4）不迁移 v1 数据：给 CLI 显式 `--data-dir` 指向新临时目录（不要对真实 `%APPDATA%\GameLink` 跑联调）；服务端备份归档旧文件后按部署文档全新 `init` 与空状态 |
| CLI 联调中后台 `run` 突然报 `REPLACED`，之后同一目录的命令也报 `REPLACED` | 同一 `--data-dir` 同时运行了 `run` 与另一条一次性命令（或另一个进程）。结束该目录全部进程；一次性命令要等 `run` 停止后再执行；必要时 `network start --network ID` 清除终态后再 `run`。详见 5.2「一个数据目录同一时刻只能有一个活动客户端进程」 |
| 成员导入返回 `FINGERPRINT_IN_USE` | 同网络已有成员绑定该设备指纹（含离线记录）：同一设备用原数据目录恢复，不要用新数据目录重复加入。模拟多成员请用合成指纹/不同设备 |
| 同机多成员端口冲突 / `PORT_CONFLICT` | `PORT_CONFLICT` 是网络内 `(协议, external_port)` 跨所有者全局唯一；同机不同数据目录默认都监听 `127.77.0.1`，不同成员的 `external_port` 不能相同，或使用测试 `LoopbackBase`/不同主机 |
| 测试偶发失败或缓存干扰 | 使用 `test -count=1 ./...` 或 QA 的 `-count=2 -shuffle=on`；涉及端口/时序的测试确保使用临时端口与足够超时；真实 MS 服务端重启后的自动重连可能需要数秒（重连退避），测试应等待状态而不是固定 sleep 过短 |
| `gofmt` 报告差异 | 用 `.tools/go/bin/gofmt.exe -w 文件路径` 或在配置好 Go 的环境中 `gofmt -w 文件路径` 格式化后重跑 `check.ps1` |
| `-race` 报 requires cgo / 找不到 gcc | 本机无 C 工具链；竞态检测由 Linux 复测/CI 补跑（见 5.3 边界）。不要为绕过而改测试逻辑 |
| 文档与实际命令不一致 | 以二进制 `--help` 与实现为准，更新文档并在提交说明中注明 |
| 在 Linux 上跑 Windows 专用代码 | DPAPI 密钥存储/真实设备指纹仅在 Windows 可用；非 Windows 的文件回退与合成指纹仅用于自动化测试；Linux 复测以协议/CLI/服务端行为为准，不验证 Windows 桌面功能 |
| `TestQA09_RepositoryHygieneAndSecretScan` 失败 | 新文档/测试可能含真实格式的密钥/邀请码/DPAPI 密文、禁用 JSON/可执行文件、本机路径或公网 IP。按报告移除或改用占位符；合成向量只能保留在精确放行处，不要扩大白名单 |

## 11. 发布流程（贡献者视角）

1. 功能分支完成实现与测试，`scripts/check.ps1` 与（如改动桌面）`desktop/scripts/check.ps1` 通过；协议/字段/错误码/默认值变更同步 `docs/protocol.md`、`pkg` 与下游实现。
2. 更新相关文档（命令、配置、默认值、升级/兼容性、已知限制、验证边界），保持当前文档为 v0.2.4 口径、旧版本只留在归档。
3. 提交前按第 8 节自查；提交信息使用中性身份，不包含个人路径或真实服务器信息。
4. 文档与发布审计（v0.2.4 职责：`docs-v024`/`release-v024`）核对 README/文档与实现一致、敏感信息扫描通过、LICENSE/SECURITY/CI 就绪，并在 [`release.md`](release.md) 汇总源码、二进制位置、校验值、验证边界与已知限制（v0.2.4 另有 [`release-v0.2.4.md`](release-v0.2.4.md) 与 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)；v0.2.4 最终集成验收报告 [`final-acceptance-v0.2.4.md`](final-acceptance-v0.2.4.md) 已由 `t7/release-v024` 产出并回填；v0.2.3 的 `docs-v023`/`release-v023` 与对应文档、以及更早的 `docs-v022`/`release-v022`、`docs-v021`/`release-v021`、`docs-v2`/`release-v2` 只作历史）；Linux 实机结论以外部测试报告为准，不预填。最终冻结（标签/源码归档/新版 `SHA256SUMS`/可选兼容输入）由 captain 在最终提交上执行。
5. 独立 QA（[`tests/QA-REPORT.md`](../tests/QA-REPORT.md)）与最终集成/发布候选通过后发布；未解决缺陷与未实跑项列为已知限制/验证边界，不隐瞒。归档使用最终提交的 `git archive`（不含 `.git/`、`.tools/`、`node_modules/`、产物/缓存/真实数据/协作状态），把核对过 SHA-256 的 `dist/GameLink.exe` 作为 Release 附件单独上传并随附 `SHA256SUMS`；不把归档自身哈希写进会被打进同一归档的文档。可选 v0.2.0 兼容测试输入 `game-link-v0.2.0-source.tar.gz` 由不可变 `v0.2.0` 标签生成，仅作为可选 B4/C-upgrade 输入，不混入 v0.2.4 发布校验清单（哈希见随附 `COMPAT-SHA256SUMS`/交付说明）；v0.2.4 已无必跑升级缺口。构建机重建 exe 后应把实际大小/SHA-256 同步到 [`release.md`](release.md)、[`release-v0.2.4.md`](release-v0.2.4.md)、[README](../README.md) 与 `desktop/README.md`（由桌面维护者/发布流程协调）；v0.2.4 候选由 `t4` 实测并已由 `t5` 与 `t7` 只读复核，发布整合若重建须按新产物更新全部记录。
