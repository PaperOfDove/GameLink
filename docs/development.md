# Game Link（鸽链）开发与测试指南

> 适用于 **v0.2.6（协议 `gamelink/2`；稳定性与测试可靠性补丁：CI 桌面集成测试临时路径 CI-01、client 测试端口分配器 LN-R025-01、失败错误帧交付加固 LN-R025-02、高负载 VLAN 重连数据面就绪顺序 LN-R025-03、CLI VLAN 文档更正 LN-R025-04、完整交付资产与 Docker 复测建议 LN-R025-05/06；服务端 `0.2.6`、客户端核心/CLI `2.0.6`、桌面 `0.2.6`、官方扩展 `virtual-lan 1.0.0` 保持不变）**。面向贡献者与想从源码构建、运行测试的人。用户使用说明见 [README.md](../README.md) 与[扩展与虚拟局域网用户手册](extensions-vlan-guide.md)，协议契约见 [protocol.md](protocol.md)，客户端核心 API 见 [client-v2-api.md](client-v2-api.md)，实现要点见 [protocol-v2-notes.md](protocol-v2-notes.md)，扩展/VLAN 技术契约见 [extensions.md](extensions.md) 与 [virtual-lan.md](virtual-lan.md)，发布与验证边界见 [release.md](release.md) 与 [`release-v0.2.6.md`](release-v0.2.6.md)。
> **v0.2.6 相对 v0.2.5 的变化（稳定性补丁）**：协议仍为 `gamelink/2`（`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`），`GLI2`、v2 配置/状态（含可选 `vlan`）、`GLFILE2`/`GLDPAPI2`、既有端口映射/TCP/UDP 中继/角色/邀请/锁定/配额/VLAN 语义、Docker `8443/udp` 与 systemd `443/udp` 默认端口均保持；未新增依赖/公开 API/协议消息/错误码取值；官方扩展 `virtual-lan 1.0.0`、清单、zip、签名与独立 Release `ext-vlan-v1.0.0` 未改、不重发。变更：① `desktop/integration_v2_test.go` 构建临时目录/产物/`cmd.Dir` 全部绝对化（`GOTMPDIR` 为空改用 `os.TempDir()`、`os.Stat` 校验、失败清理、`TestMain` 清理），修复 GitHub Actions 未设 `GOTMPDIR` 时相对路径找不到 `gamelink-server.exe`（CI-01）；② 客户端测试新增 `client/testports_test.go`（`clientTestPorts`，非临时 `[20000,29999]`、按顶层测试作用域唯一、TCP/UDP 统一集合、真实 bind 探测、Cleanup 释放；`freePort` 全部 30 TCP + 10 UDP 调用点与测试服务端监听端口统一分配；7 个 `TestClientPortAllocator*`）；③ 失败帧交付加固（LN-R025-02）：`server/conn.go` 等失败响应后等对端确认或 `DefaultFailCloseGrace=1s`（`Options.FailCloseGrace` 可调、`Shutdown` 唤醒）并允许重传，关闭 reason 追加 `; code=<API错误码>` 兜底（不改关闭码/消息/帧内错误码；事件关闭仍 `DefaultFlushDelay=75ms` 无后缀）；客户端新增 `client/failframe.go`（仅无 `*protocol.APIError` 帧时解析最后一个 `; code=`，1..64 位 `[A-Z0-9_]`，同 API 错误分类、`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 非终态；有帧优先；旧服务端/非法后缀旧回退）；`client/testenv_test.go`、`cmd/gamelink-client/main_test.go`、`tests/qa_harness_test.go` 夹具恢复生产默认 `FlushDelay=75ms`/`FailCloseGrace=1s`（不再 5ms），新增 `server/failframe_test.go`、`client/failframe_test.go`、`tests/qa_v026_failframe_test.go`（6 个 `TestQA14_V026_*`）；`docs/protocol.md` §4.5/§8.2 仅补充 reason 兜底说明；④ 高负载 VLAN 重连（LN-R025-03）：`client/vlan_state.go` 新增 `armVLANDataPlane` 在同一 `m.mu` 临界区内发布活动租约代次 + `relay.setVLANLease` 武装收发（`setVLANLease` 返回是否生效，relay 已关闭不发布 `Active`），`refreshVLANRelay` 统一走它；测试重启后先等 `session.connEpoch` 前进再等 online+Active，新增 `sendVLANPacketUntilDelivered` 仅对正向送达按 UDP 语义 200ms 重试（8s 上限不变；离线负向断言仍单次）；新增 `client/vlan_ready_regression_test.go` 的 `TestVLANActiveVisibilityNotAheadOfRelayReady`；⑤ CLI VLAN 文档更正（LN-R025-04）：`gamelink-client 2.0.5` 与 `2.0.6` 实际已含 `vlan` 子命令（本文件 §5.2 已准确列出）；⑥ 版本：服务端 `0.2.6`、客户端核心/CLI `2.0.6`、桌面 `0.2.6`（PE `0.2.6`/`0.2.6.0`）、`deploy/Dockerfile ARG VERSION=0.2.6`、CI Docker `--build-arg VERSION=0.2.6`。**验证边界**：本机/WSL2 证据见 [tests/QA-REPORT.md](../tests/QA-REPORT.md) §14（Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围 PASS）；**v0.2.5 外部复测**为 A1/A2/A4/A5/C 系统级 PASS、A3.1 8 轮中 5 PASS/3 FAIL（LN-R025-01/02/03，已在 v0.2.6 修复）、B Docker 因出口受限 BLOCKED、D/W NOT RUN；**v0.2.6 的 GitHub Actions 全部 job/Release（待 captain 实跑回填）、外部 Linux 完整多轮 `-race`、Docker/systemd 0.2.6 实机、真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2、Windows 原生 `-race` 均 NOT RUN**（见 [release.md](release.md) §5 与 [server-retest-v0.2.6.md](server-retest-v0.2.6.md)）。v0.2.0–v0.2.5 可与 `0.2.6` 保数据原地替换；回退到 v0.2.4 或更旧服务端前注意含 `vlan` 状态可能丢弃 VLAN 数据；v0.1.x 仍不兼容。历史发布说明见 [`release-v0.2.5.md`](release-v0.2.5.md)（归档，顶部 v0.2.6 历史注记）及更早归档。
> 本文所有命令都在仓库根目录执行；示例只使用占位符、回环地址与合成数据，不包含任何真实的服务器地址、域名、密钥或个人路径。

## 1. 环境要求

| 用途 | 要求 |
|---|---|
| 根模块（服务端、客户端核心、共享包、QA 测试） | Go **1.27.5**（版本固定在 `go.mod` 与 `scripts/bootstrap-go.ps1`）；Windows 下可用 PowerShell 7（`pwsh`）与自带解压能力；`tests/` 的独立 QA 测试也在根模块 |
| Windows 图形客户端（`desktop/`） | 独立 module `desktop/go.mod`；Go 1.27.5、Node.js 22+ 与 npm、Wails CLI `v2.17.4`（构建脚本自动安装到 `.tools/bin`）；真实运行需 WebView2 Runtime 与 Windows 10 2004+/11 x64 |
| 服务端容器镜像（可选） | Docker Engine 20.10+ 与 Compose v2（仅部署/构建镜像时需要；本仓库 Windows 开发机没有 Docker CLI，未本地实跑） |
| 竞态检测（可选） | `go test -race` 需要 CGO 与 C 编译器（gcc/clang）；Windows 开发机没有可用 C 工具链，Windows 原生 `-race` 未在本地运行；本机 WSL2 Linux 真实 `-race` 证据见 [tests/QA-REPORT.md](../tests/QA-REPORT.md) §14 |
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
./bin/gamelink-server version         # gamelink-server 0.2.6 (protocol v2)
./bin/gamelink-client --version       # gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)
```

服务端版本可由 `-X main.version=...` 覆盖；默认 `0.2.6`。Linux 上 `client/fingerprint_other.go` 提供仅测试用的确定性合成指纹（平台 + 主机名），`client/secret_other.go` 的 `secrets.json`（0600、`GLFILE2`）仅为测试回退；Linux 构建可运行 `client`/`cmd/gamelink-client` 做协议与功能测试，但不是正式图形产品，也不具备 Windows DPAPI/硬件指纹语义。`server/init_owner_unix_test.go` 的属主保留测试只在 Unix 编译运行；Windows 上以平台无关测试覆盖决策/失败原子性。

GitHub Actions 工作流位于 [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)，包含四个作业：

| 作业 | 运行器 | 内容 |
|---|---|---|
| `go` | `ubuntu-latest` | `actions/setup-go`（`go-version-file: go.mod`）→ `gofmt -l`（根模块全部包目录）→ `go vet ./...` → `go test -count=1 ./...` → 以 `-trimpath -ldflags "-s -w"` 构建 `bin/gamelink-server` 与 `bin/gamelink-client` 并打印版本 |
| `race` | `ubuntu-latest` | `go test -race -count=1 ./...`（补足 Windows 开发机无法运行竞态检测的缺口） |
| `desktop` | `windows-latest` | Node 22 + Go（`desktop/go.mod`）→ `go install .../wails@v2.17.4` → 前端 `npm ci`/`npm test`/`npm run build` → 桌面 `gofmt`/`go vet`/`go test` → `wails build -clean -platform windows/amd64 -o GameLink.exe -s -skipbindings -trimpath -v 1` → 复制到 `dist/GameLink.exe` 并上传未签名 CI 产物（保留 7 天） |
| `docker` | `ubuntu-latest` | `docker build --build-arg VERSION=0.2.6 -f deploy/Dockerfile -t gamelink-server:ci .` 并 `docker run --rm gamelink-server:ci version`（期望 `gamelink-server 0.2.6 (protocol v2)`；只构建验证，不推送。Dockerfile 默认 `ARG VERSION=0.2.6`，模板默认监听 `8443/udp`，见 [`deploy-docker.md`](deploy-docker.md)） |

工作流文件仅在本地做 YAML/静态检查；**真实运行结果以 GitHub Actions 为准**。v0.2.5 的扩展发布流水线（`extension-release.yml` 与独立 Release `ext-vlan-v1.0.0`）已由 captain 实跑并通过，仅属 v0.2.5 历史。**v0.2.6 的 `ci.yml` 已由 captain 推送后真实触发并实跑通过**：run **`52121835126`**（head `eefacc0`）四个 job（`Go checks, tests and builds (Linux)`、`Race detector (Linux)`、`Windows desktop (test and single exe)`、`Server container image build (no push)`，0.2.6）全部 **success**；Windows desktop 在真实 runner 未设 `GOTMPDIR` 下 3 个真实集成测试通过、Wails 重建并上传 `GameLink-windows-x64-unsigned` artifact（16,536,576 B / PE 0.2.6 / SHA `9c9dab0b…36401`，与本地冻结候选 `b3f507c2…b24e24` 同大小/版本、仅 61 字节构建元数据差异，发布采用本地候选）。最终发布提交仅追加文档状态，其 CI 记录见 GitHub Actions。`desktop/` 是独立 module，根模块的 `go test ./...`、`go build ./...` 不覆盖它。

## 4. 仓库结构与职责边界

```text
.
├── go.mod / go.sum                 根模块（quic-go 固定；v0.2.5 与 v0.2.6 均未新增外部依赖）
├── README.md                       中文总览（v0.2.6，保持简洁；修复摘要/入口链接到 docs）
├── SECURITY.md                     支持版本/漏洞报告/安全模型要点（v0.2.6）
├── docs/                           中文文档
│   ├── protocol.md                 gamelink/2 协议与共享基础规范（v0.2.5 增补 VLAN；v0.2.6 仅 §4.5/§8.2 失败关闭 reason 兜底说明与顶部注记；architect 维护）
│   ├── protocol-v2-notes.md        契约冻结点与实现要点速查（§12 v0.2.5 增补）
│   ├── client-v2-api.md            客户端核心 v2 稳定 API 契约（§20 v0.2.5 VLAN/扩展 API；§21 v0.2.6 补丁说明；client-dev 维护）
│   ├── extensions.md               官方扩展框架/签名/包校验/安装行为/发布流水线技术契约（architect 维护）
│   ├── virtual-lan.md              虚拟局域网协议/权限/租约/数据面/helper IPC 技术契约（architect 维护）
│   ├── extensions-vlan-guide.md    官方扩展与虚拟局域网用户手册/故障排查/人工验证摘要（v0.2.6 现行口径；扩展 1.0.0 不变）
│   ├── architecture.md             架构说明（v0.2.6；§14 扩展信任链与 VLAN 数据面）
│   ├── deploy-docker.md            Docker / Compose 部署（默认 8443/udp，无 cap_add；v0.2.6 稳定性补丁升级与 v0.1.x 全新初始化）
│   ├── deploy-systemd.md           systemd 部署（默认 443/udp；v0.2.6 稳定性补丁升级与 v0.1.x 全新初始化）
│   ├── security.md                 安全说明、威胁模型、扩展/VLAN 安全边界与加固清单（v0.2.6）
│   ├── development.md              本文件
│   ├── faq.md                      常见问题（v0.2.6 语义、错误码/失败原因兜底、扩展/VLAN、CLI VLAN 与升级问答）
│   ├── release-v0.2.5.md           v0.2.5 简版发布说明与升级指南（历史归档；顶部 v0.2.6 历史注记）
│   ├── release.md                  发布清单与冻结核对记录（当前 v0.2.6 发布清单；t8 最终集成已回填；captain 已冻结发布，CI run 52121835126 四 job success）
│   ├── server-retest-v0.2.5.md     v0.2.5 Linux 聚焦复测任务书（历史归档；顶部 v0.2.6 历史注记）
│   ├── release-v0.2.6.md           v0.2.6 简版发布说明与升级指南（已由 captain 冻结并发布到 GitHub Release v0.2.6；真实 CI 已通过）
│   ├── server-retest-v0.2.6.md     v0.2.6 外部 Linux 复测任务书（当前；含完整资产核对与 Windows 人工清单）
│   ├── final-acceptance-v0.2.5.md  v0.2.5 最终集成验收报告（历史归档；顶部 v0.2.6 历史注记）
│   ├── final-acceptance-v0.2.6.md  v0.2.6 最终集成验收报告（t8/release-v026 产出 + captain 发布注记：PASS 本机可执行范围 + 继承 WSL2/QA 证据；GitHub CI/Release 已实跑通过，外部复测/真实 Windows 等仍 NOT RUN）
│   ├── release-v0.2.4.md           v0.2.4 简版发布说明与升级指南（历史归档，顶部既有 v0.2.5 注记）
│   ├── final-acceptance-v0.2.4.md  v0.2.4 最终集成验收报告（历史归档）
│   ├── server-retest-v0.2.4.md     v0.2.4 Linux 复测任务书（历史归档）
│   ├── release-v0.2.3.md / final-acceptance-v0.2.3.md / server-retest-v0.2.3.md   历史归档（顶部历史注记）
│   ├── release-v0.2.2.md / final-acceptance-v0.2.2.md / server-retest-v0.2.2.md   历史归档（顶部历史注记）
│   ├── release-v0.2.1.md / final-acceptance-v0.2.1.md / server-retest-v0.2.1.md   历史归档（顶部历史注记）
│   ├── release-v0.2.0.md / final-acceptance-v0.2.0.md / server-retest-v0.2.0.md   历史归档（顶部历史注记）
│   ├── release-v0.1.1.md / release-v0.1.1-checklist.md / release-v0.1.0.md        历史存档
│   ├── final-acceptance-v0.1.1.md / final-acceptance.md / server-test-agent-brief.md / server-retest-v0.1.1.md  历史
│   ├── final-acceptance-v0.2.4.md  v0.2.4 最终集成验收报告（历史归档）
│   ├── server-retest-v0.2.4.md     v0.2.4 Linux 复测任务书（历史归档）
│   ├── release-v0.2.2.md / final-acceptance-v0.2.2.md / server-retest-v0.2.2.md   历史归档
│   ├── release-v0.2.1.md / final-acceptance-v0.2.1.md / server-retest-v0.2.1.md   历史归档
│   ├── release-v0.2.0.md / final-acceptance-v0.2.0.md / server-retest-v0.2.0.md   历史归档
├── pkg/
│   ├── zbase32/                    z-base-32 编解码
│   ├── protocol/                   帧、消息、ID、错误码、角色权限辅助、昵称宽度、密钥签名/指纹哈希、限额、数据报与重组器；v0.2.5 起 vlan*.go（能力/房间/租约消息、VLAN 数据报头/分片/重组、IPv4 解析/分类、IPC 帧与 JSON）；v0.2.6 未改 pkg/
│   ├── invite/                     GLI2 邀请码编解码、校验和、有效期（GLI1 → ErrUnsupportedVersion）
│   ├── config/                     ServerConfig v2、ClientConfig v2、ClientSecrets、RateLimits、ServerState v2（state.go + 可选 PersistedVLAN）与原子读写
│   ├── extmanifest/                v0.2.5 官方扩展清单 Ed25519 验签/规范 JSON/包校验/生产公钥常量（official_key.go）与测试向量
│   └── transport/                  自签证书、固定指纹 TLS、TOFU、QUIC 参数（ALPN gamelink/2）
├── server/                         服务端实现（conn/init/invite/limits/member/model/network/relay/server/state/tunnel/udp + v0.2.5 vlan.go/vlan_control.go/vlan_datapath.go 及 vlan*_test.go；v0.2.6 conn/server/member 失败帧交付加固 + failframe_test.go）
├── cmd/gamelink-server/            服务端入口（init / run / healthcheck / version；默认版本 0.2.6）
├── cmd/gamelink-client/            客户端核心测试 CLI（2.0.6；含 v0.2.5 起已有的 `vlan` 子命令；帮助 banner v0.2.6）
├── cmd/gamelink-extsign/           v0.2.5 离线扩展签名/验签/密钥生成 CLI（keygen/sign/verify；从不打印密钥）
├── client/                         客户端核心（host/manager*/member/relay*/secret*/session/status* + v0.2.5 起 vlan*.go：能力/状态/房间租约 API/覆盖层数据通道及测试；v0.2.6 failframe.go reason 兜底、vlan_state/vlan_data 原子就绪、testports_test.go 端口分配器、vlan_ready_regression_test.go）
├── desktop/                        Windows 图形客户端（Wails v2.17.4，独立 module；v0.2.5 起扩展管理器/编排器/运行时/live_extensions/app_extensions、扩展页与 VLANRoomModal、Mock/测试同步；v0.2.6 版本/文案 0.2.6、exe 重建与 integration_v2_test.go CI 路径修复）
├── extensions/                     官方扩展目录（README.md、manifest.json、schema/×3、virtual-lan/：helper/service/IPC/Wintun/netconfig/firewall/install/src、cmd/vlan-pack、scripts/build-package.ps1、scripts/manual-verify.ps1、docs/MANUAL_VERIFICATION.md、third_party/）
├── deploy/                         Dockerfile（ARG VERSION=0.2.6）、Dockerfile.dockerignore、docker-compose.yml、gamelink-server.service、server.example.json（v2 占位）、data/（运行期卷，忽略生成物）；v0.2.5 功能模板沿用，v0.2.6 仅版本号变化，加固项未改
├── tests/                          v0.2.6 独立 QA 与回归：既有 QA 套件 + 新增 qa_v026_failframe_test.go（QA14 6 顶层）+ qa_harness_test.go 共享夹具恢复生产默认 75ms/1s + 版本断言同步（2.0.6/version_metadata_v026）；QA-REPORT.md §14（v0.2.6；§0–§13 为 v0.2.5 及更早历史原文）+ QA-REPORT-v0.2.5.md（归档）等
├── scripts/                        bootstrap-go.ps1、go.ps1、check.ps1、extension-release-local.ps1（v0.2.5 起本地等价期间扩展发布演练；v0.2.6 未改脚本）
├── .github/workflows/              ci.yml（Linux go/race、Windows desktop、Docker build VERSION=0.2.6）与 extension-release.yml（v0.2.5 手动触发官方扩展自动签名/发布；v0.2.6 不重发扩展）
├── LICENSE / SECURITY.md           MIT 许可证与安全披露策略（0.2.x 支持线；v0.2.6）
├── .tools/                         本地工具链/缓存（被忽略，不提交；扩展签名私钥只在被忽略的本地目录与 GitHub Secret 中，本文不写真实路径/内容）
└── .agent-teams/                   协作状态（被忽略，不提交）
```

> 说明：v0.2.6 未改扩展目录 `extensions/**`、官方签名清单/zip 与 `docs/extensions.md`、`docs/virtual-lan.md` 等契约原文；`docs/client-v2-api.md` 仅由 client-dev 追加 §21。

只修改自己负责的目录：

- `pkg/*` 是共享契约；本轮 v2 的冻结约定见 [`protocol-v2-notes.md`](protocol-v2-notes.md)。导出 API/字段/默认值/错误码/权限辅助变更必须同步 `docs/protocol.md`、`pkg` 测试与下游（server/client/desktop/tests），不要各自私改。
- 服务端实现（`server/`、`cmd/gamelink-server/`、`deploy/`）与客户端核心（`client/`、`cmd/gamelink-client/`）分离；GUI 只调用客户端核心，不复制协议逻辑（界面预检与 `pkg/protocol` 对齐）。
- 行为、状态机、错误语义以 [`protocol.md`](protocol.md) 为准；发现实现与协议不一致时报告并修复对应测试。
- 文档中的命令必须能在当前仓库复现；无法实跑验证的内容（例如本机没有 Docker、没有 gcc）要明确标注「未实跑」。

## 5. 测试

### 5.1 测试分层

| 层 | 位置 | 覆盖（v0.2.5 基线 + v0.2.6 增补） |
|---|---|---|
| 共享包单元测试 | `pkg/*` | z-base-32；帧编码/上限；消息 JSON golden；v2 域分离密钥派生/签名/指纹哈希；`GLI2` 已知答案与 GLI1 拒绝；角色枚举/权限矩阵；昵称宽度；v2 配置与 v1 拒绝；`ServerState` v2 校验/排序/拒绝/原子读写/配额不变量；证书指纹固定/TOFU；QUIC ALPN。**v0.2.5**：`pkg/protocol/vlan*_test.go`（能力默认值/校验、房间规划/子网/池/静态范围、消息编解码、VLAN 数据报头/分片/重组、IPv4 校验/分类、IPC 帧）、`pkg/config/state_vlan_test.go`（持久化/规范化/不变量/旧状态无 `vlan` 兼容）、`pkg/extmanifest/*_test.go`（规范 JSON 向量、信封/验签/篡改/错误密钥、包校验/恶意 zip、生产公钥与 `TestOfficialManifestFile`）+ `cmd/gamelink-extsign/*_test.go`。**v0.2.6 未改 `pkg/`** |
| 服务端测试 | `server/*_test.go` | 既有 72 个测试函数（持久化网络/接管/删除、state v2 恢复/v1 拒绝、四角色权限/校验顺序、每成员邀请/TTL/可见性/历史、指纹绑定/拉黑/踢出、访客保留、锁/配额、多所有者 TCP/UDP 中继、事件、资源上限、部署静态断言）。**v0.2.5** 新增 `vlan_test.go`/`vlan_datapath_test.go`/`vlan_lifecycle_test.go`/`vlan_control_test.go`：默认能力通告/`CAPABILITY_QUERY`、房间 CRUD 权限与校验/冲突/上限、自动最小空闲/静态冲突/幂等、全局单房间、租约生命周期（离线保留/降级访客/踢出/删房校正/删网）、持久化重启恢复/加载不变量、数据面 kind=2 重组/单播/子网广播/受限广播/组播/无出口/伪造源/限速/隔离；`server -run VLAN -count=5` 已 PASS（WSL2 `-race` 亦 PASS）。**v0.2.6**：新增 `server/failframe_test.go` 10 个顶层（reason 格式、宽限选项/有界与资源释放/对端确认提前结束/Shutdown 唤醒、丢包存活与无帧兜底、150ms 黑障重传、事件关闭 reason 不变、24 并发丢 1/3 压力）；`server -race -count=1` 全量 105 顶层 PASS/0 DATA RACE（QA §14.4） |
| 客户端核心测试 | `client/*_test.go` | 既有测试（配置/DPAPI v2/GLFILE2、指纹绑定/变化/拉黑、昵称/设备名、角色/权限、邀请生命周期、LN-002 邀请初始同步、LN-R021-01 测试同步、LN-R022-01 所有者侧重连就绪、自建隧道/多所有者 TCP/UDP 回环、房主离线、托盘、真实退出/重启、真实 server 联调）。**v0.2.5** 新增 `vlan_unit_test.go`（版本常量/错误码映射/快照请求映射/输入校验/租约选项）、`vlan_integration_test.go`（能力/访客状态、房间 CRUD 权限/校验/冲突、加入/自动静态租约/全局单房间、跨网络房主单房间、能力覆盖/分片协商）、`vlan_lifecycle_integration_test.go`（重启/成员重连恢复、降级/踢出/重加清理、房间更新校正/删除、成员删网清理、并发创建、`Close` 竞态）、`vlan_data_integration_test.go`（真实服务端单播/广播/组播/过滤/无出口/隔离、1400B 两片重组、伪造源/坏校验和拒绝）、`vlan_oldserver_test.go`（旧服务端 `VLAN_UNSUPPORTED`/`UNSUPPORTED_MESSAGE` 非终态、HELLO 能力保留、`Source=hello`、不发 VLAN 请求）。`client -run VLAN -count=5`、WSL2 `-race` 已 PASS。**v0.2.6**：新增 `client/testports_test.go`（`clientTestPorts` + 7 个 `TestClientPortAllocator*`，端口 `[20000,29999]` 按顶层测试作用域唯一、TCP/UDP 统一集合、真实 bind 探测、Cleanup 释放；`freePort` 全部调用点与测试服务端监听端口统一分配）、`client/failframe_test.go`（5 顶层：reason 解析 41 表项、兜底分类、join/resume/host 端到端）、`client/vlan_ready_regression_test.go`（`TestVLANActiveVisibilityNotAheadOfRelayReady`）；`client/testenv_test.go`、`vlan_integration_test.go`、`vlan_lifecycle_integration_test.go`、`vlan_test_helpers_test.go`、`vlan_unit_test.go`、`vlan_oldserver_test.go` 同步夹具恢复生产默认、连接代次等待、正向重试、版本断言；`client -race` 全量/VLAN 定向 PASS（QA §14.2/§14.4） |
| 客户端 CLI 测试 | `cmd/gamelink-client/*_test.go` | 命令/帮助/`--json`/退出码、TOFU 退出码 3、真实 server E2E、`invite list` 同步 `RefreshNetwork` 与完整可见历史（LN-002 一次性回归）；**v0.2.5 起 CLI 已含 `vlan` 子命令**（`capabilities/status/refresh/rooms/room/create/update/delete/join/leave/lease/stats/listen`，见 §5.2），`TestCLIVLANCommandsEndToEnd` 用真实服务端覆盖能力/房间/租约/数据面监听；v0.2.6 版本/help/JSON 断言升 `2.0.6`，CLI 端到端夹具恢复 `server.Options{}` 生产默认（`FlushDelay=75ms`/`FailCloseGrace=1s`）；CLI 行为未新增/改动（LN-R025-04 仅更正文档） |
| 服务端入口测试 | `cmd/gamelink-server/*_test.go` | 版本输出 `0.2.6`、init/run/healthcheck/rotate 行为、v1 拒绝、部署断言同步；VLAN 不新增命令行参数/监听端口 |
| 独立 QA | `tests/`（`qa_*_test.go`） | **v0.2.6**：QA10 子测试升 `version_metadata_v026`、QA09 扫描器自文件白名单加入归档 `tests/QA-REPORT-v0.2.5.md`、原始协议自报版本同步 `2.0.6`；共享夹具 `tests/qa_harness_test.go` 恢复生产默认 `FlushDelay=75ms`/`FailCloseGrace=1s` 并加零覆盖守卫（`serverOpts` 仅显式专项）；新增 `tests/qa_v026_failframe_test.go` 6 个 `TestQA14_V026_*`；独立复验 LN-R025-01/02/03、CI GOTMPDIR 清空模拟、Windows 全量乱序 114 顶层 PASS、QA06 200、QA04 300/500、WSL2 最终无 `.git` 快照全量 `-race -count=2 -shuffle=on` 112 PASS/2 设计 SKIP/0 DATA RACE/0 panic、定向 `-race` 全绿、Windows 无 `.git` 副本 56 PASS+1 设计 SKIP、Linux 交叉仅编译；归档 v0.2.5 报告并追加 §14。详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14（§0–§13 为 v0.2.5 及更早历史原文，含 §13 的 v0.2.5 QA11/12/13 与更早历史） |
| 桌面端 | `desktop/` | 前端 **vitest 8 文件 73 用例**（v0.2.5 新增 `test/extensions.test.tsx` 5 用例；v0.2.6 同步版本/Mock/About 断言并新增/更新用例）；Go `desktop`/`desktop/shell` 无缓存 `go test ./... -count=1 -v` 共 **28 顶层 PASS**（含 v0.2.5 `ext_manager_test.go` 扩展 fake 流程；v0.2.6 集成测试 `FullFlow`、`CloseReleaseAndRestart`、`MemberInviteHistoryAtOnline` 在 GOTMPDIR 清空模拟下用真实 `gamelink-server 0.2.6` + `client.Manager 2.0.6` 全 PASS；`integration_v2_test.go` 构建路径全部绝对化、产物校验与失败清理）；真实 exe/WebView2/真实 helper 服务联调未实跑（NOT RUN） |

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

QA 测试使用 `t.TempDir()` 生成合成证书/密钥/配置/状态，不读写真实用户数据目录、不使用真实凭据；同机多客户端实例用 `client.Options.LoopbackBase` 分配独立 `127.77.<n>.0/24` 段；`TestQA09_SourceCopyWithoutGit` 会复制候选源文件到临时目录并运行 `pkg/server/client/cmd` 测试（约 25–35 秒，无 `.tools/go` 时跳过）；`TestQA09_RuntimeArtifactsContainNoKeys` 在 Windows 上严格断言 DPAPI `GLDPAPI2`/`secrets.dat`，非 Windows 测试回退断言 `secrets.json` 为 0600 且魔数 **`GLFILE2`**（`TestQA09_SecretStoreMagicSync` 静态防漂移）；`TestQA09_RepositoryHygieneAndSecretScan` 只精确放行协议/测试中的合成向量与 v0.2.5 起的 5 个只读扩展 JSON、组播/保留特殊范围及 10 个指定文件的 29 次测试向量（v0.2.6 仅把归档 `tests/QA-REPORT-v0.2.5.md` 加入扫描器自文件白名单，未放宽；详见 QA 报告 §14.6/§14.7）。运行测试时**日志/诊断写到源码副本之外**，否则副本内新增 `*.log`/运行态会被 QA09 判为禁止产物（非产品失败）。`TestQA11_ExtensionPackageIntegrityAndTamperRejection` 的真实候选 zip 校验优先读 `GAMELINK_TEST_EXT_ZIP`，否则读 `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`；在无 `dist` 的归档副本中该真实候选部分按设计跳过（合成恶意包/清单检查仍执行）。

### 5.2 命令行速查与本地联调

> 下表已按当前二进制 `--help` 与源码核对；若与你的构建不一致，以 `--help` 为准并反馈文档问题。服务端生产部署请使用 [deploy-systemd.md](deploy-systemd.md) 或 [deploy-docker.md](deploy-docker.md)。

**`gamelink-server`**（子命令：`init`、`run`、`healthcheck`、`version`、`help`）

| 子命令 | 主要旗标 | 说明 |
|---|---|---|
| `init` | `--config`（默认 `server.json`）、`--cert`（`certs/server.crt.pem`）、`--key`（`certs/server.key.pem`）、`--state`（`data/state.json`）、`--no-state`、`--listen`（二进制默认 `0.0.0.0:443`；Docker 流程必须显式 `--listen 0.0.0.0:8443`）、`--server-name`（`Game Link Relay`）、`--force`、`--rotate-host-key` | 生成建房密钥、v2 派生公钥、自签 Ed25519 证书与 **`version: 2`** 配置；stdout 打印指纹、`host_key_id` 与建房密钥（仅此一次），不落盘建房密钥；首次 `init` 写出配置 `0644`、证书 `0644`、私钥 `0600`，自动创建 `certs/` 目录，不写状态文件；新建文件属主/属组为执行者。路径相对进程工作目录（可用绝对路径）。目标已存在时默认拒绝：`--force` 重写配置/证书/私钥（**不动状态文件**，自定义 limits/rate_limits 重置）；`--rotate-host-key --config <配置>` 只更新 `host_public_key`（不动证书/私钥/状态；与 `--force` 及其他显式旗标互斥；现有配置必须是合法 v2，v1 会被拒绝）。覆盖写已有文件时**保留原权限位**（读不到时回退 `0644`）；Unix 上若能保留属主/属组则保留，否则 **fail-closed：报错退出（退出码 1）、清理临时文件且不替换原文件**；Windows 不保留 POSIX 属主。`--no-state` 为纯内存模式（v0.2 下重启丢全部网络/成员/邀请/封禁，仅测试/临时用途） |
| `run` | `--config`（默认 `server.json`）、`--listen`、`--log-level`（`debug`/`info`/`warn`/`error`） | 前台运行服务端；加载 v2 配置与 `state_file`（v1/损坏明确拒绝启动且不覆盖）；`SIGINT`/`SIGTERM` 优雅停机（通知已认证会话 `EVENT_GOING_AWAY{reason:"server shutdown"}`、落盘 v2 状态后退出码 0）。日志走 stderr |
| `healthcheck` | `--config`、`--addr`（默认由 `listen` 推导回环地址+同端口）、`--timeout`（默认 `5s`） | 用配置证书指纹固定 TLS 连本机 QUIC 做 `HELLO(protocol=2)`+`PING`，成功退出 0，否则非 0；供容器 `HEALTHCHECK` 与运维使用 |
| `version` | — | 输出 `gamelink-server 0.2.6 (protocol v2)`（`-X main.version` 可覆盖前半版本） |

**`gamelink-client` 2.0.6**（全局旗标 `--data-dir DIR`、`--json`、`--timeout 秒` 必须写在子命令前；退出码：`0` 成功、`1` 失败、`2` 用法错误、`3` 指纹待确认。完整帮助以 `gamelink-client --help` 为准）

| 命令 | 用法与要点 |
|---|---|
| `version` / `help` | `gamelink-client --version` → `gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)`（`--help` 首行 `gamelink-client 2.0.6 — Game Link（鸽链）v0.2.6 客户端核心命令行（gamelink/2）`；`--json version` 报 `version=2.0.6`/`protocol=2`/`alpn=gamelink/2`/`capabilities=["vlan"]`） |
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
| `invite new` / `invite refresh` / `invite show` / `invite list` / `invite revoke` | `invite new --network ID [--ttl 1d\|3d\|7d\|never\|600\|600s]`（房主/管理员 1d/3d/7d/never；玩家只能 600；`--json` 返回 `code`/`invite_id`/`ttl_seconds`/`inviter_role`/`expires_at` 等；`code` 为仅自己的完整 `GLI2-...`）；`invite refresh --network ID`（玩家固定 600；房主/管理员沿用当前 TTL，默认 1d）；`invite show --network ID` 显示自己当前可分享的明文；`invite list --network ID` 先同步刷新 `RefreshNetwork` 再列出可见记录元数据（v0.2.1 引入、v0.2.2–v0.2.6 沿用的 LN-002：一次性 CLI 进程也会立即得到完整可见历史，不会因初始 `INVITE_LIST` 未到而返回空/遗漏；同步失败不再静默，取消/超时按 CANCELED/TIMEOUT 报告）；`invite revoke --network ID --invite ID` |
| `tunnel list` / `tunnel create` / `tunnel update` | `tunnel list --network ID`；`tunnel create --network ID --name N --protocol tcp\|udp --local-port P --external-port P [--service-id ID]`；`tunnel update --network ID --service ID --name N --protocol tcp\|udp --local-port P --external-port P` |
| `tunnel enable` / `disable` / `delete` / `lock` / `unlock` | `--network ID --service ID`：所有者启停/删除自己的；`lock`/`unlock` 按角色与锁级别（管理员仅锁玩家 `admin` 级/仅解 `admin` 级；房主可锁管理员/玩家为 `host` 级、可解任意级别） |
| `tunnel toggle` / `tunnel check-port` | `tunnel toggle`：托盘语义跨所有在线网络切换自有非保留隧道，逐项打印 ok/skipped/failed；`tunnel check-port --network ID --protocol tcp\|udp --external-port P [--exclude-service ID]` 预检端口占用 |
| `preview <GLI2>` / `import <GLI2> [--name 显示名]` | `preview` 解码预览（不触网，旧码/畸形报错）；`import` 导入并加入（首次恒为访客；成功后等待在线并输出状态；旧 `GLI1` 拒绝；已有有效本地身份则恢复）；`--name` 仅本机显示名 |
| `run [--network ID] [--seconds N]` | 前台事件循环：缺省启动全部 `Enabled` 且非终态网络（`StartEnabled`）；`--network` 只启动/连接该网络；打印状态/事件/托盘摘要；`Ctrl+C`/`SIGTERM`/到时正常退出（真实 `Close`，不删除远端）。`--json` 时输出事件行 |

客户端数据目录（`--data-dir` 或 `GAMELINK_DATA_DIR`；默认 Windows `%APPDATA%\GameLink`，非 Windows 测试回退为 `~/.config/game-link`）内的 `config.json`（v2 非敏感档案，含指纹哈希）、`secrets.dat`（Windows DPAPI `GLDPAPI2` 密文，无明文；非 Windows 仅测试回退 `secrets.json` 0600/`GLFILE2`）、`state.json`（v2 客户端私有终态与回退设备名）、桌面另有 `desktop.json`。旧 v1 `config.json` 被 `NewManager` 拒绝并提示不兼容。

**`gamelink-client` 的 VLAN 子命令（`2.0.5` 与 `2.0.6` 均已提供；LN-R025-04 更正）**

> v0.2.5 周期部分文档误称“CLI 未新增 VLAN 子命令”；实际实现与 `cmd/gamelink-client/main_test.go` 的 `TestCLIVLANCommandsEndToEnd` 一直包含以下子命令。v0.2.6 现行文档已更正，v0.2.5 历史归档原文保留并在顶部注明。

| 子命令 | 用法与要点 |
|---|---|
| `vlan capabilities` | `vlan capabilities --network ID`：发送 `CAPABILITY_QUERY` 查询服务端扩展能力；旧服务端回退 `HELLO`，`vlan_supported=false`，不崩溃 |
| `vlan status` | `vlan status --network ID`：服务端能力/限额、同步/数据面是否可用、房间与租约、自身租约、数据通道计数；`--json` 输出 `vlan` + `data_stats` |
| `vlan refresh` | `vlan refresh --network ID`：`VLAN_ROOM_LIST` 拉取最新房间/租约全量快照 |
| `vlan rooms` / `vlan room` | `vlan rooms --network ID`；`vlan room --network ID --room ID`：房间列表/房间租约详情（只读） |
| `vlan create` / `vlan update` | `vlan create --network ID --name N --subnet CIDR --pool-start IP --pool-end IP [--static-start IP --static-end IP]`；`vlan update --network ID --room ID ...`（房主/管理员；全量更新，服务端校正不再合法的既有租约） |
| `vlan delete` | `vlan delete --network ID --room ID`：房主/管理员删除房间及全部租约 |
| `vlan join` / `vlan leave` | `vlan join --network ID --room ID [--mode auto\|static] [--ip IP]`（房主/管理员/玩家；`auto` 自动池默认，`static` 必填 `--ip`；访客 `FORBIDDEN`；全局单房间）；`vlan leave --network ID --room ID`（释放自己的租约，任意已绑定角色，幂等） |
| `vlan lease` | `vlan lease --network ID --room ID --mode auto\|static [--ip IP]`：已加入者变更租约（切回自动池或更换静态 IP，不改变房间） |
| `vlan stats` | `vlan stats --network ID`：覆盖层数据通道计数（发送/接收/丢弃/队列） |
| `vlan listen` | `vlan listen --network ID [--seconds N]`：注册接收回调，打印收到的完整 IPv4 覆盖层包（JSON 行或十六进制），到时退出 |

- 全局旗标 `--data-dir DIR`、`--json`、`--timeout 秒` 写在 `vlan` 之前；`--seconds` 仅 `listen`。未知子命令/缺 `--network` 为用法错误。扩展**安装/更新/启用/停用/卸载**仍只有桌面扩展页与 `client.Manager` API，没有对应 CLI 子命令。
- 上述子命令在 `v0.2.5` 与 `v0.2.6` 中均存在；`docs/release-v0.2.5.md`、`docs/server-retest-v0.2.5.md` 等历史归档中“CLI 未新增/无 VLAN 子命令”的说法有误、原文不重写，以本节与 [`release-v0.2.6.md`](release-v0.2.6.md) §3.3 为准。

**一个数据目录同一时刻只能有一个活动客户端进程（非常重要）**：后台运行 `gamelink-client --data-dir D run ...` 时，若再用同一 `D` 执行其它一次性命令（如 `invite new`、`member role`、`tunnel create`、`member list`、房主下的 `network show` 等），新会话会以同一身份接管，让正在运行的 `run` 收到 `REPLACED` 并把终态写入 `D/state.json`；之后一次性命令也可能读到该终态而报 `REPLACED`。正确做法：**先正常停止 `run`（Ctrl+C 或 `--seconds`）→ 执行一次性管理命令 → 再重新 `run`**；若已误操作出现 `REPLACED`，先结束该目录的所有进程，再 `network start --network ID`（或重新打开客户端）清除终态。不同成员/管理员/房主各自使用独立 `--data-dir`，它们之间的会话互不干扰（管理员一次性操作不会顶掉房主或玩家的 `run`）。

**客户端核心 Go API（供 GUI 与自动化调用，CLI 与桌面绑定层共用同一 `Manager`）**

稳定 API 以 [`client-v2-api.md`](client-v2-api.md) 为准，摘要：

- 构造/生命周期：`client.NewManager(client.Options{DataDir, AutoStart, ...}) (*Manager, error)`；`Close()`（真实退出、幂等并发安全、不删远端）、`DataDir()`、`SecretStoreName()`、`StartEnabled()`、`WaitReady(ctx,id)`、`StartNetwork/StopNetwork/ConnectNetwork/RemoveNetwork/RefreshNetwork/SetNetworkEnabled`。测试可注入 `Options.FingerprintFunc/DeviceNameFunc/LoopbackBase`（合成指纹/设备名/回环段）与 `Now` 等；正式单实例多网络自动分配唯一回环地址。
- 服务器档案（房主）：`AddHostServer`、`RenameHostServer`、`RemoveHostServer`、`ChangeHostServerAddress`、`HostInfo/HostInfos`、`ProbeHostFingerprint`、`PendingHostFingerprint`、`ConfirmHostFingerprint`、`CreateHostNetwork`、`DeleteHostNetwork`。
- 资料/指纹：`DeviceName()`、`Nickname()`、`SetNickname(raw)`、`FingerprintHash()`。
- 成员/角色/邀请：`Members`、`SetMemberRole`、`KickMember`、`GenerateInvite`、`RefreshInvite`、`CurrentInvite`、`Invites`、`RevokeInvite`、`PreviewInvite`、`ImportInvite`。v0.2.1 引入、v0.2.2–v0.2.6 沿用（LN-002）：`WaitReady` 返回/网络进入在线时初始 `INVITE_LIST` 已同步并应用，`Status().Invites` 立即包含当前角色可见的完整历史（含 `replaced`/`invalid` 等终态记录）；读取时按当前角色二次过滤，角色变化主动重拉。`RefreshNetwork` 不再静默吞邀请同步错误。完整契约见 [`client-v2-api.md`](client-v2-api.md)。
- 自建隧道：`Tunnels/OwnTunnels`、`CreateTunnel/UpdateTunnel/SetTunnelEnabled/DeleteTunnel`、`LockTunnel/UnlockTunnel`、`CheckExternalPort`。
- 托盘/状态/事件：`Status(id)`、`Statuses()`、`TunnelSwitchState()`、`ToggleAllTunnels(ctx)`、`Subscribe()/Unsubscribe(ch)`。
- **v0.2.5 起 VLAN/扩展 API（client-v2-api.md §20；v0.2.6 见 §21）**：能力 `QueryCapabilities(ctx,nid)`（`ServerCapabilities{Capabilities,VLANSupported,VLAN,Source:"query"|"hello",UnsupportedReason}`；旧服务端回退 HELLO、`VLANSupported=false`）；状态 `VLANStatus(nid)`、`NetworkStatus.VLAN`、`Permissions.CanManageVLANRooms/CanJoinVLAN`、`Event.Type=EventVLAN`；房间/租约 `RefreshVLAN`、`CreateVLANRoom`、`UpdateVLANRoom`、`DeleteVLANRoom`、`JoinVLAN`（+`JoinVLANAuto/JoinVLANStatic`）、`LeaveVLAN`、`RequestVLANLease`（+Auto/Static）、只读 `VLANRooms/VLANRoomDetail`、`VLANRoomInput.Validate()`；数据面 `SetVLANPacketHandler(func(VLANPacket))`、`SendVLANPacket(nid,ipPacket)`（源=租约 IP、≤`min(1500,cap.MaxPacketSize)`、按 `min(1200,cap.MaxDatagramSize,limits.MaxDatagramSize)` 分片，非阻塞/有界/UDP 语义）。全部业务方法成功返回最新 `(VLANStatus,error)`；超时/取消 `TIMEOUT/CANCELED`、关闭 `CLOSED`、旧服务端/未启用非终态 `VLAN_UNSUPPORTED`；13 个 VLAN 错误码 `ErrorText` 已映射中文。**CLI 自 v0.2.5 起已提供 `vlan` 子命令（见下方专节；v0.2.5 周期部分文档误称“仅 Manager API/CLI 未新增子命令”已由 LN-R025-04 更正）；扩展的安装/更新/启用/停用/卸载仍只有桌面扩展页与 Manager API，无 CLI 子命令。** **v0.2.6**：无公开 API 签名/字段/事件语义变化；`CONNECTION_CLOSE` reason 的 `; code=<API错误码>` 兜底分类（仅无 `*protocol.APIError` 失败帧时解析最后一个后缀、同 API 错误分类、非终态规则不变；有帧优先；旧服务端/非法后缀旧回退，见 `client-v2-api.md` §21.2）；VLAN 数据面由 `armVLANDataPlane` 在同一 `m.mu` 临界区内发布 `Active` 并武装 relay 收发（`Active=true` 严格蕴含当前连接可收发；公开 API 不变，见 §21.3）。VLAN 数据面不修改既有 TCP/UDP 中继语义。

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

**当前验证边界（v0.2.6，如实披露；证据详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14 与 [`release.md`](release.md) §3.3/§5）**：

- **已在 Windows 开发机与本机 WSL2 Linux 实际执行（v0.2.6，`t6/qa-v026` + `t4/qa-fixtures-v026`）**：根 `scripts/check.ps1` exit 0（gofmt/vet/`go test ./...`/build；tests 107.607s）；`desktop/scripts/check.ps1` exit 0（`tsc --noEmit`、vitest **8 文件 73 用例**、vite 生产构建）；GOTMPDIR 清空模拟下桌面无缓存 Go **28 顶层 PASS / 0 FAIL**（3 个真实 `gamelink-server 0.2.6` 集成）；Windows `tests -count=2 -shuffle=on` **114 顶层 PASS/0 FAIL**（216.308s）；QA06 `-count=200` **200 PASS**；QA04 `-count=300/500` 全 PASS、0 `PORT_CONFLICT`/0 超时；WSL2 最终无 `.git` 快照全量 `-race -count=2 -shuffle=on` **112 PASS/0 FAIL/2 设计 SKIP/0 DATA RACE/0 panic**（120.240s）；`server -race` 105 PASS；`client -race` 全量、MultiOwner c100、VLAN 重连 c100（常规与 4 核+16 干扰）、VLANReady c20、VLAN c2、端口分配器 c5 均 PASS/0 race；`tests -race` QA02/03 client 各 c50 合计 100、QA14 c10 60、既有 fail-close c3 18 均 PASS/0 race；无 `.git` Windows 副本（379 文件）56 顶层 PASS+1 设计 SKIP；Linux 交叉 amd64/arm64 build/vet 与 amd64 14 个 `test -c` 仅编译通过。产物：exe **16,536,576 B / `b3f507c2…b24e24`**（PE `0.2.6`/`0.2.6.0`，未启动、未签名）、扩展 zip **1,998,714 B / `cdb3…ff2b3`**（不变）、清单 819 B / `54cdf96a…bfb8a3`。详见 QA 报告 §14.1–§14.6。**`t8/release-v026` 最终快照串行复跑（见 [`final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md) §4）**：根 `scripts/check.ps1` exit 0（tests 115.785s）、`desktop/scripts/check.ps1` exit 0、GOTMPDIR 清空桌面无缓存 `go test -count=1 ./...` **28 PASS/0 FAIL**（3 真实集成 PASS、残留 0）；集成期新发现并（经 captain 授权）修正新增回归测试 `server/failframe_test.go` 自身的丢包夹具误报（仅测试代码，产品行为正确），修正后 `TestFailClose* -count=20` **180 PASS/0 FAIL**、`tests -count=2 -shuffle=on` **114 顶层 PASS/0 FAIL**（233.257s）、`server -count=1` **102 PASS**、QA06 200 PASS、QA04 `-count=300` exit 0（159.394s）/`-count=500` **500 PASS**（252.896s，0 冲突/超时）、定向多轮全绿；`dist/` 旧 v0.2.5 归档/旧清单/旧交接已清理（保留新 exe 与扩展 zip，v0.2.6 归档由 captain 生成）。
- **尚未执行/待回填的外部与实机项（NOT RUN，不得写成已通过）**：**v0.2.6 的 GitHub Actions `ci.yml`（run `52121835126`，代码提交 `eefacc0`）四个 job 已全部实跑 success，主 Release `v0.2.6` 已发布并在线核对、扩展独立 Release `ext-vlan-v1.0.0`/清单/zip 未变并已核对**；以下仍为 NOT RUN：**v0.2.6 外部独立 Linux/云主机完整多轮 `-race`、LN-R025-01/02/03 定向压力、A4/A5、Docker/systemd 0.2.6 实机与 v0.2.5→v0.2.6 实机升级**（v0.2.5 外部 A1/A2/A4/A5/C 系统级 PASS、A3.1 5/8、B 因出口受限 BLOCKED、D/W NOT RUN 仅历史）；真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2、Windows 原生 `-race`（工具链默认 `CGO_ENABLED=0`）。**未执行项前不得写成已通过**；外部按 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 与人工清单复核。`t7/docs-v026`、`t8/release-v026` 与 captain 冻结发布（GitHub Release `v0.2.6`、annotated `v0.2.6`、源码归档/校验/交接）已完成；真实 CI 重建 artifact 与本地冻结 exe 的 61 字节元数据差异已在发布文档披露。
- **历史证据**：v0.2.3 外部完整 `-race` 8/8、B1–B4/C1–C4 与 v0.2.0→v0.2.3 保数据升级仅历史；v0.2.4 的 LN-R023-01 分配器仍保留并扩展至 `client/`，LN-R023-02 产品运行时未改（见 [`faq.md`](faq.md) G4）；v0.2.5 的独立 QA/WSL2 证据与扩展 Release 已实测属 v0.2.5 历史，不替代 v0.2.6 自身回归。`-race` 仅 Linux（本机 WSL2/外部主机）；Windows 原生 race 未跑。

## 6. 图形客户端（`desktop/`）

`desktop/` 是独立的 Wails v2.17.4 工程（独立 Go module `github.com/game-link/game-link/desktop`，通过 `replace github.com/game-link/game-link => ../` 引用根模块的 `client` 包；`desktop/wails.json` 的 `name`/`outputfilename` 为 `GameLink`，`productVersion=0.2.6`；前端位于 `desktop/frontend`，Vite + React 19），负责：

> 界面功能、命令、截图与真实模式细节以 [`desktop/README.md`](../desktop/README.md) 为准；本节为开发文档视角的摘要。

- **界面**：暗色中文，侧边栏「网络 / 隧道、扩展、日志、设置、关于」（v0.2.5 起新增「扩展」入口，可在有更新版本时显示「更新」徽标；扩展页含官方扩展卡片/系统服务与虚拟网卡状态/扩展日志/虚拟局域网房间与租约/加入与变更/离开；`VLANRoomModal` 本地预检房间名称/子网/池/静态范围，后端错误原样显示；访客只读不渲染管理/加入/编辑入口；既有页面静态文案精简，日志/错误/诊断与安全确认不变）；网络页筛选「我创建的 / 我加入的」、右上角「导入邀请码」「创建网络」；网络卡片含状态开关、**隧道面板**（添加隧道/编辑/启停/锁定/解锁/删除，所有者双层显示、角色徽标、状态标签与锁定者说明、上限/配额提示）、**成员面板**（角色徽标、昵称/设备名双层显示、在线/离线、加入时间、最近在线、角色调整/移出）、**邀请码面板**（「我的邀请码」生成/更换/撤销/复制、时长选项：房主/管理员 1 日/3 日/7 日/长期、玩家固定 600 秒无时长控件；可见记录表与撤销）；「删除网络」为房主显式永久删除。
- **设置页**：「个人资料」（全局昵称 + 只读设备名）；「启动时自动连接已启用的网络」；「关闭主窗口时」（每次询问/最小化到托盘/直接退出）；「中继服务器与建房密钥」（添加/编辑/删除，掩码 `glhost_••••<末4位>`；未固定指纹的服务器有「验证指纹」→「确认服务器指纹」对话框展示完整 SHA-256 →「确认并固定指纹」；被房主网络引用的服务器不可改址/删除）；「数据与安全」（凭据存储 DPAPI `secrets.dat`、内存日志、回环、版本说明）。日志页：级别/范围/关键词筛选、复制、清空（二次确认）。关于页：版本/运行时/存储说明、「复制诊断信息」。
- **真实后端**：`desktop/live_backend.go` 把 `Backend` 接口映射到真实 `client.Manager` v2（`Statuses/Status` → DTO，`CreateHostNetwork+GenerateInvite`、`DeleteHostNetwork`、`ImportInvite`、`SetMemberRole/KickMember`、`GenerateInvite/RevokeInvite`、隧道 CRUD/启停/锁/解锁、`ToggleAllTunnels`、`HostInfo*/Add/Rename/Remove/ChangeAddress/Probe/Confirm`、`Close`、`Subscribe` 事件循环；v0.2.5 起新增 `ext_manager.go` 官方清单验签/下载校验/原子安装/更新回滚/卸载/状态与日志、`vlan_orchestrator.go` 按权威租约对齐 helper `enable/update_lease/disable` 与双向数据帧、`vlan_ipc.go`/`vlan_runtime_windows.go` + 非 Windows stub、`live_extensions.go`/`app_extensions.go` 导出扩展与 VLAN 方法；长耗时扩展操作不持 `App.mu`；`Close` 先 `Shutdown` helper 再 `Manager.Close`）；`App` 维护关闭状态机、托盘控制器（`TunnelSwitchState` 驱动菜单）、`autoConnect` 与 `desktop.json` 偏好叠加、`gamelink:event` 事件桥（`state-changed`/`toast`/`close-requested`）。错误经 `*client.Error.Message` 本地化为中文。原 Go Mock 后端已删除；生产前端构建（`__GAMELINK_ALLOW_MOCK__=false`）裁剪 TS Mock 与演示种子，exe 内不含演示存储键/邀请码/演示设备名；浏览器 `npm run dev` 与 vitest 仍用 Mock/测试夹具，仅供界面预览与前端测试，不代表真实核心（缺失 Wails 绑定的生产 dist 会明确报错而不是回退演示）。
- **托盘**：`desktop/tray.go`/`tray_windows.go`（`github.com/energye/systray v1.0.3`，纯 Go Win32 通知区，无 cgo、无额外运行时；应用图标内嵌）；`desktop/shell/tray.go` 为平台无关菜单状态模型（文案/置灰/动态更新）。左键单击/双击显示窗口；右键「显示主窗口 / 动态 开启或关闭所有隧道 / 退出 Game Link」；退出直退。隐藏窗口不调用任何 `Manager` 方法。
- **关闭偏好**：`desktop/shell/close.go` 三态 `ask/tray/quit`（未知/空归一为 `ask`）；`OnBeforeClose` 对 Ask 阻止关闭并发 `close-requested`（前端 `CloseBehaviorDialog`：默认焦点「最小化到托盘」、Esc=最小化、未勾选不保存、勾选才记住），对 Tray 仅 `runtime.WindowHide` 并阻止关闭，对 Quit/显式退出放行；`OnShutdown` 才停止托盘/关机监听并 `backend.Close()`（`Manager.Close` 幂等并发安全）；`shutdown_windows.go` 监听 `WM_QUERYENDSESSION`/`WM_ENDSESSION` 后一律放行。`desktop.json` 原子写入（`version`、`closeBehavior`、可选 `autoConnect`；0600；兼容读取旧版 v1 文件）。
- **真实集成测试**：`desktop/integration_v2_test.go` 自构建并启动真实 `gamelink-server` v2 子进程（合成证书/密钥/`127.0.0.1` 临时端口）+ 真实 `client.Manager` v2，经 App 绑定层覆盖服务器 TOFU/编辑、建房/邀请替换撤销、访客入网/GLI1 拒绝、昵称双向同步、访客→玩家→管理员及越权拒绝、玩家配额/端口冲突/管理员锁/房主锁升级/解锁/删除恢复、房主与管理员的隧道边界、托盘 toggle（房主关闭/开启；锁定管理员置灰不绕过；玩家启用 1 跳过 1 摘要）、踢出（终态 `KICKED`/拉黑/日志）、删除网络（`NETWORK_DELETED`）、真实退出释放（房主离线成员与成员隧道仍在线）、幂等 `Close`、同数据目录重启恢复与 `StartAutoConnect` 自动上线。v0.2.1 引入、v0.2.2/v0.2.3/v0.2.4 沿用的 `desktop/invite_sync_ln002_test.go`（`TestDesktopIntegrationV2MemberInviteHistoryAtOnline`）：真实 server 0.2.6 子进程 + 真实 client.Manager 2.0.6，管理员生成/替换邀请码后桌面快照含 replaced+active 完整历史且不含房主；真实退出 + 同数据目录重启后 `WaitReady` 返回立即 `GetBootstrap`（无 sleep/轮询）及首份 `online` 的 `state-changed` 推送都含完整历史与恢复的当前 GLI2 明文；降为玩家后仅自己历史且明文清除。
- **构建产物**：Wails 原始输出 `desktop/build/bin/GameLink.exe`，`desktop/scripts/build.ps1` 复制到仓库根 `dist/GameLink.exe`。**v0.2.6 发布候选**：**16,536,576 字节 / 约 15.77 MB**，SHA-256 **`b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`**（`t5/desktop-v026` 重建并复制到 `dist/GameLink.exe`；`dist` 与 `desktop/build/bin` 字节一致、同哈希、同 mtime `2026-12-27 20:14:30`（+08:00）；独立 QA `t6` 只读复核一致、未启动；最终以冻结后 Release 附件随附 `SHA256SUMS` 与实际文件为准），PE `FileVersion`/`ProductVersion=0.2.6`（固定版本 `0.2.6.0`）、`FileDescription=Game Link（鸽链）桌面客户端`、`ProductName=Game Link（鸽链）`、`OriginalFilename=GameLink.exe`；`go version -m` 含 dep `github.com/game-link/game-link => ../ (devel)`；内嵌生产前端 `index-BJth67fc.js` 390.88 kB / gzip 119.26 kB、`index-B8WyJglK.css` 98.30 kB；exe 字节扫描含「旧版 GLI1 邀请码不兼容 v0.2.6」、`2.0.6`（client.ClientVersion）、`extension-update-badge`、`server-upgrade-notice`、`ext-log-list` 等标记，不含 `v0.2.4`/旧演示存储键/演示邀请码/演示设备名；`v0.2.5` 全文件仅 3 处兼容下限提示（client 核心既有错误原文 1 + ExtensionsPage 2）；单文件内嵌前端与图标，无安装器。**v0.2.5 桌面真实改动**：扩展管理/编排/运行时/UI 与版本元数据；**v0.2.6 桌面改动**：版本元数据/文案升 `0.2.6`、Mock/测试断言同步与 `integration_v2_test.go` CI 路径修复，未改依赖/协议/业务逻辑/DTO。**历史 v0.2.5 产物**：16,531,968 字节 / `e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3`（PE `0.2.5`/`0.2.5.0`），仅历史，不是 v0.2.6 校验值。**历史 v0.2.4 产物**：15,796,736 字节 / `f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`（PE `0.2.4`/`0.2.4.0`）；更早 v0.2.3/v0.2.2/v0.2.1/v0.2.0/v0.1.x 仅作历史，见归档的 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release-v0.2.4.md`](release-v0.2.4.md)、[`release-v0.2.3.md`](release-v0.2.3.md)、[`release-v0.2.2.md`](release-v0.2.2.md)、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.0.md`](release-v0.1.0.md)。`desktop/screenshots/mock-preview/` 若存在，是浏览器 TS Mock 界面设计预览（带演示模式字样与虚构数据），不代表真实核心或真实 helper。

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
npm test           # vitest run：8 个文件 73 项（既有 nickname/validators/permissions/tray/mock bridge/wails bridge/app UI + v0.2.5 起 extensions 扩展页/VLAN UI + v0.2.6 版本/Mock/关于页断言）
```

- 桌面开发热重载：`pwsh -NoProfile -File desktop/scripts/dev.ps1`（`wails dev`，需要可用的桌面会话）。
- 桌面质量门：`pwsh -NoProfile -File desktop/scripts/check.ps1`（前端 typecheck + test + build；Go `gofmt` + `vet` + `test`，含真实集成），与根模块的 `scripts/check.ps1` 相互独立。仅 Go：`cd desktop; pwsh -NoProfile -File ..\scripts\go.ps1 test ./... -count=1`。
- 运行要求：Windows 10 2004 (19041) 及以上或 Windows 11 x64；需要 Microsoft Edge WebView2 Runtime（Windows 11 通常自带）；普通用户权限即可，无需管理员。exe 未做代码签名，首次运行可能触发 Windows SmartScreen「未知发布者」提示，不要承诺无警告。
- **数据目录与文件（v0.2.6；格式与 v0.2.5 相同）**：默认 `%APPDATA%\GameLink`（`client.DefaultDataDir()`；首次启动按需创建），可用环境变量 `GAMELINK_DATA_DIR` 覆盖（隔离测试/便携运行；核心以 `0700` 创建）。目录内：`secrets.dat`（建房密钥/自己的邀请密钥明文/设备种子；`GLDPAPI2` 前缀 + DPAPI `CryptProtectData` 当前用户作用域 + v2 entropy 的密文，无明文；旧 `GLDPAPI1` 不兼容）、`config.json`（`version: 2` 非敏感档案：全局昵称、服务器、网络档案含成员 ID/当前角色/指纹哈希/设备名/自建隧道登记/自己的邀请摘要）、`state.json`（v2 客户端终态/回退设备名）、`desktop.json`（`closeBehavior`、`autoConnect`）。**v0.2.5 扩展新增**：`%APPDATA%\GameLink\extensions\virtual-lan\<version>\`（经验证解压的官方扩展文件）、`%APPDATA%\GameLink\extensions-state.json`（启用偏好/安装版本/摘要），以及经 UAC 安装的 `%ProgramFiles%\GameLink\Extensions\virtual-lan\<version>\`、`GameLinkVlanHelper` 服务与 `HKLM\SOFTWARE\GameLink\VlanHelper`。桌面日志仅在内存环形缓冲（最多 500 条，重启清空，不落盘、不上传）；扩展管理日志 `extension-center.logs` 保留最近 300 条原始消息（含 helper 事件，原文不改写），供扩展页展示。桌面后端不读写明文密钥，只显示核心返回的掩码。集成/QA 断言 `secrets.dat` 以 `GLDPAPI2` 开头且不含 `glhost_`/`GLI2-`/邀请哈希/载荷明文；`config.json`/`state.json`/`desktop.json`/日志同样不含明文密钥，重启同目录后成功解密取回同一邀请码。
- **旧版数据不兼容**：v0.2.x（当前 v0.2.6，与 v0.2.0–v0.2.5 相同）的 `client.NewManager` 遇到 v1 `config.json` 返回明确版本错误（启动页/CLI 显示）；需清空旧数据目录或改用新目录，重新配置服务器/建房密钥（来自 v0.2.6 `init`）并导入新的 `GLI2` 邀请码。
- **注意事项**：不要在 `desktop/` 源码、前端资源或截图中写入真实服务器地址、建房密钥、邀请码、真实指纹或本机用户名/路径；测试只注入合成指纹/设备名。前端构建产物（`desktop/frontend/dist/`）、`node_modules/`、`dist/`、`build/bin/`、`*.exe` 等都在 `.gitignore` 中，不要提交；`desktop/build/` 下需跟踪的图标/manifest/版本资源不忽略，发布/归档以当前仓库实际文件为准。根模块的 `scripts/check.ps1` 不覆盖 `desktop/`；改动绑定层时请同时运行 `desktop/` 自己的检查与根模块检查。

## 7. 编码约定（v0.2.6）

- **格式**：`gofmt` 必须无差异；导出标识符写清文档注释（中文即可，与现有代码风格一致）。
- **错误语义**：控制响应只依赖 `error.code`（`protocol.Code*`），不要依赖 `message` 文本；连接关闭用 `protocol.ConnErr*`（含 `ConnErrNetworkDeleted`）；中继流用 `protocol.RelayErr*`（`0x2001–0x200C`，含 `OWNER_OFFLINE/TUNNEL_DISABLED/TUNNEL_LOCKED/QUOTA_DISABLED/GUEST_RETAINED`）。客户端自有错误码见 `client.ErrCode*` 与 [client-v2-api.md](client-v2-api.md) §2。新增/修改错误码先改协议文档与 `pkg/protocol`。
- **角色与权限**：角色是 `uint8` 枚举 1..4，JSON 中为整数；服务端每次请求读成员当前角色并用 `pkg/protocol/roles.go` 的 `Can*` 辅助强制；客户端/界面用同一套规则预检，不复制出第二套矩阵。任何权限检查都以服务端为准。
- **指纹与隐私**：原始硬件标识只允许出现在平台采集函数局部变量；跨函数/跨层只传 `protocol.DeviceFingerprintHash`。日志、错误信息、`message`、事件、快照、`state_file` 元数据中**禁止**出现原始分量、邀请密钥明文、建房密钥、设备种子、签名、中继负载；`state_file` 仅保存哈希与元数据。非 Windows 的合成指纹/文件密钥存储必须保持“仅测试”语义，不放宽 Windows 断言；当前 `client/secret_other.go` 的测试回退容器魔数是 **`GLFILE2`**（`secrets.json`，0600，`file-test-fallback`），v0.2.1 的 LN-001 已让测试/文档与实现同步，v0.2.3–v0.2.6 均未改动 `client/secret_*.go`（v0.2.5 新增 VLAN、v0.2.6 稳定性补丁均不改密钥存储）；不要改回旧魔数或写成生产格式。Windows 生产始终是 `GLDPAPI2`/`secrets.dat`。日志/错误事件新增限制：不得记录 VLAN IPv4 载荷、扩展下载内容、helper 凭据；`extension-center.logs` 只原样保留既有错误/日志文本。
- **状态/持久化**：v2 状态变更遵循协议不变量（锁 actor 约定、玩家配额/访客保留标记、active 邀请唯一/角色一致/邀请者有效、`key_hash` 全记录唯一、`expires_at=created_at+ttl`、历史上限 128、隧道 `online` 不持久化）。每次成功变更先原子落盘再回成功；失败不得半应用。启动拒绝 v1/损坏状态且不覆盖旧文件。**v0.2.5 VLAN 不变量**（`protocol.VLANRoom`/`VLANLease`/`PersistedVLAN`/`ServerState.Validate`）：`vlan` 可选，无房间且无租约时省略；房间/租约规范排序；子网 RFC1918 `/16../29`、自动池/静态范围合法且不重叠、同网络名称唯一/子网不重叠；租约指向本网络现有房间、IP 符合模式/房间规划、同房间 IP 唯一、同房间参与者唯一、成员租约角色不得为访客、`owner_type=host` 时 `owner_id` 全零、**全局单房间**（跨网络参与者键唯一）；违反 `ErrInvalidState` 拒绝启动且不覆盖旧文件。新增字段/默认值/错误码先改 `pkg/protocol` 与 `docs/virtual-lan.md`/`docs/extensions.md`（技术契约由 architect 维护，其他角色发现偏差先报告，不要私改契约）。
- **并发写**：同一控制流上的并发写入必须经 `protocol.FrameWriter` 串行化；每个连接/协程要有 recover 或等价边界，写操作有截止时间。客户端本地快照与邀请事件应用已有串行化保护（`applyMu`/`inviteMu`），新增并发路径需说明锁顺序；`Manager.Close` 幂等/并发安全，重新退出需等待清理完成。
- **长度上限**：读帧前不得按未校验的 `length` 预分配；控制帧按通告的 `max_control_payload`（默认 128 KiB、硬上限 1 MiB），认证前 ≤4096，流前导 ≤1024，数据报按协商/配置上限。
- **随机数**：密钥、nonce、ID、令牌只用 `crypto/rand`；不要用 `math/rand`。
- **时限与清理**：断线、退出、被移出、角色变更、锁定、隧道删除、网络删除、服务端停机时关闭本地套接字/流/路由并释放计数，避免 goroutine 泄漏或跨测试端口残留。`LoopbackBase` 仅供测试注入独立回环段，正式客户端自动唯一分配。
- **依赖**：根模块只保留 `quic-go` 与必要的 `golang.org/x/sys`（直接依赖，用于 Windows 注册表/系统 API）；`desktop/` 新增 `energye/systray v1.0.3`；引入其它第三方依赖需先评估并协调，`go.sum` 一并提交。
- **兼容性**：协议变更遵循 [`protocol.md`](protocol.md)；v2 的固定标签（`gamelink/v2/*`）、角色整数、TTL、错误码、状态版本不可静默改动。破坏性变更必须升协议版本并通知全队；v0.1.x 数据不迁移是 v0.2.0 的明确决定，v0.2.1–v0.2.6 沿用。**v0.2.5 只在 `gamelink/2` 内新增可选能力 `"vlan"` 与向后可读的可选 `state_file.vlan` 字段**；**v0.2.6 未改协议/ALPN/数据报版本/能力/字段/错误码取值，仅补充失败关闭 reason 的兜底说明**，不放宽 `GLFILE2`/`GLDPAPI2`/v2 配置/权限断言；旧客户端/旧服务端与新端互操作按 `docs/virtual-lan.md` §2（新客户端把旧服务端 `UNSUPPORTED_MESSAGE` 视为不支持 VLAN 的非终态）。**新增第三方依赖需先评估并协调**：v0.2.5 与 v0.2.6 均未新增根/桌面 Go 依赖（helper 仅用已有 `golang.org/x/sys` 与 Windows 标准库、动态加载官方 Wintun DLL；`go.mod`/`go.sum` 未变）。

## 8. 安全开发规则

1. 测试与文档只用**占位符或合成数据**：文档域名用 `example.com` / `relay.example.com`，IP 用回环/文档保留段/私有段或 `<YOUR_SERVER_IP>`；密钥、邀请码、ID、签名只用测试夹具中的合成字节或 `crypto/rand` 现场生成；真实格式的 `glhost_` 密钥/`GLI2-` 明文码/证书/DPAPI 密文不得写入文档或测试向量以外的文件。
2. 不把真实服务器地址、真实域名、真实公网 IP、真实证书/私钥、真实建房密钥/邀请码、设备种子、原始设备指纹标识、抓包、日志或本机绝对路径写进源码、测试夹具、注释、文档、截图或提交信息。文档中的 Windows 路径用 `%APPDATA%\GameLink` 等环境占位符，不写用户名。
3. 不提交 `.tools/`、`dist/`、`node_modules/`、二进制产物、真实配置（`server.json`、`*.local.json` 等）、`certs/`、`data/`、`*.pem`、`*.key`、`*.log`、`secrets.dat`。`.gitignore` 已覆盖这些路径；如发现遗漏请补规则而不是提交文件。
4. 测试只能在回环地址上启动监听（`127.0.0.1`、`127.77.0.0/16`），不得绑定公网接口或向外部主机发起真实连接。指纹测试只用合成分量或 `Options.FingerprintFunc`，不读取真实 `MachineGuid`/SMBIOS 写进夹具。
5. 复现问题时对日志脱敏：替换真实地址、成员名、设备名、指纹哈希、邀请码与密钥；优先用合成环境复现。不要对真实 `%APPDATA%\GameLink` 跑本地联调（CLI 默认会读它；始终显式 `--data-dir` 指向隔离临时目录）。
6. 真实密钥一旦曾进入 git 历史或公开渠道，仅删除文件不够：必须轮换该密钥/证书/邀请码，并评估是否重写历史。
7. **v0.2.5 扩展/VLAN 专项**：生产扩展私钥只允许存在被忽略的 `.tools/keys/`（本机）与 GitHub Actions Secret `EXT_VLAN_SIGNING_KEY`；不得在日志/报告/聊天/文档/测试输出中打印种子、私钥或 Secret，不得通过命令行参数传递私钥；`cmd/gamelink-extsign` 只读 `-key-file`/`-key-env`。仓库内测试只用固定合成种子与合成清单/zip；不要手工编辑已签名 `extensions/manifest.json`（必须由签名工具重签）。扩展包/`wintun.dll`/`*.exe` 不入库（`dist/` 被忽略）；不要从非官方来源下载/替换 `wintun.dll` 或 helper。VLAN 新增测试/文档中的 IP 仅用回环、RFC1918 私网（VLAN 示例）、RFC5737 文档段或组播/保留示例；不要在日志/错误事件/测试夹具中写入真实载荷、真实设备名或本机绝对路径。Wintun/SCM/UAC/防火墙的真实行为只能由人工清单在真实 Windows 环境验证，自动化 fake/命令生成不得写成真实通过。v0.2.6 的失败关闭 reason 后缀只含公开 API 错误码（不含密钥/载荷/指纹）；新增文档/回归不得写入真实私钥路径或内容。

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
- 版本标注：当前文档统一写 **v0.2.6 / 协议 `gamelink/2`**（服务端 `0.2.6`、客户端核心/CLI `2.0.6`、桌面 `0.2.6`、官方扩展 `virtual-lan 1.0.0` 不变）；v0.1.0/v0.1.1、v0.2.0–v0.2.5 的发布/验收/复测文档只作历史存档并在顶部注明，不适用于当前 v0.2.6。当前测试回退容器魔数为 `GLFILE2`、Windows 生产密文为 `GLDPAPI2`；不要在新文档中保留 `gamelink/1`、`GLI1`（旧码被拒绝的说明除外）、`ROOM_*`、`DEVICE_REVOKED`、`ROOM_CLOSED`、`InviteInvalidGrace`、`GLDPAPI1`（作为 v1 旧格式说明除外）或旧回退魔数作为当前行为。
- 占位符：`<YOUR_SERVER_IP>`、`relay.example.com`、`/var/lib/gamelink`、`/etc/gamelink`、`<建房密钥>`、`<邀请码>`、`<64hex>`、`<BACKUP_DIR>`、`%APPDATA%\GameLink` 等；绝不放真实值或本机用户名/绝对路径。
- 命令：以实际二进制 `--help` 与脚本为准；每处改动后可运行文档中可执行的检查（链接/围栏/表格/敏感扫描/QA09/QA10）。无法在当前环境执行的（Docker、systemd、真实桌面托盘、`-race` 等）要明确标注「未实跑」，不得宣称已验证。归档校验值以随交付的 `SHA256SUMS` 为准，不把归档自身哈希写进会被打进同一归档的文档。
- 链接：文档间使用相对链接；提及仓库文件时链接到对应路径（根 README 指向 `docs/...`，`docs/` 内指向同目录或 `../tests/QA-REPORT.md`）。归档文件的链接语义已在顶部注明。
- 安全措辞：如实说明「服务端可见明文（含可选 VLAN IPv4 流量）」「邀请码是持有即凭证但仅访客」「管理员不是房主/不能管理管理员或房主」「被移出是每网络指纹永久拉黑、换码不解除、换设备可重新加入」「指纹是客户端自算可伪造，不是硬件认证」「纯内存模式重启丢全部状态」「v0.2.x（当前 v0.2.6，自 v0.2.0 起）与 v0.1.x 不兼容、不迁移」「LN-R023-02 为低风险产品边界（`external_port` 避开系统临时端口范围；运行时未改、非 v0.2.6 阻断）」「失败关闭 reason 后缀只含公开 API 错误码、不改变关闭码/错误码语义」「ImportInvite 既有恢复分支为已知非阻断 backlog、未修复（恢复已有身份请用 `network start`/重连）」「官方扩展只从已签清单指定的官方 GitHub Releases 在线下载、手动操作、不自动更新/不降级；签名不替代代码审计；`virtual-lan 1.0.0` 与清单/zip/签名不变、不重发」「虚拟局域网仅 IPv4 私网 L3、无 IPv6/出口网关、仅同房间在线持租约者、全局单房间、访客不可加入、租约无过期；真实 Wintun/SCM/UAC/防火墙/双机/休眠仍 NOT RUN；v0.2.5 外部 A1/A2/A4/A5/C 系统级 PASS、A3.1 5/8（LN-R025-01/02/03 已修）、B BLOCKED、D/W NOT RUN；v0.2.6 外部复测/GitHub Actions 全 job 与 Release 待完成/核验，不预填」等限制，不做过度承诺。

文档索引：[README](../README.md) · [extensions-vlan-guide.md](extensions-vlan-guide.md) · [architecture.md](architecture.md) · [protocol.md](protocol.md) · [protocol-v2-notes.md](protocol-v2-notes.md) · [client-v2-api.md](client-v2-api.md) · [extensions.md](extensions.md) · [virtual-lan.md](virtual-lan.md) · [security.md](security.md) · [deploy-docker.md](deploy-docker.md) · [deploy-systemd.md](deploy-systemd.md) · [faq.md](faq.md) · [release.md](release.md)（v0.2.6 候选清单） · [release-v0.2.6.md](release-v0.2.6.md) · [server-retest-v0.2.6.md](server-retest-v0.2.6.md)（当前；最终验收报告 `final-acceptance-v0.2.6.md` 待 `t8/release-v026` 产出） · [extensions/README.md](../extensions/README.md) · [extensions/virtual-lan/README.md](../extensions/virtual-lan/README.md) · [extensions/virtual-lan/docs/MANUAL_VERIFICATION.md](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md) · [desktop/README.md](../desktop/README.md) · [release-v0.2.5.md](release-v0.2.5.md) · [server-retest-v0.2.5.md](server-retest-v0.2.5.md) · [final-acceptance-v0.2.5.md](final-acceptance-v0.2.5.md)（历史归档） · [release-v0.2.4.md](release-v0.2.4.md) · [server-retest-v0.2.4.md](server-retest-v0.2.4.md) · [final-acceptance-v0.2.4.md](final-acceptance-v0.2.4.md)（历史） · [release-v0.2.3.md](release-v0.2.3.md) · [release-v0.2.2.md](release-v0.2.2.md) · [release-v0.2.1.md](release-v0.2.1.md) · [release-v0.2.0.md](release-v0.2.0.md)（历史） · [release-v0.1.1.md](release-v0.1.1.md) · [release-v0.1.1-checklist.md](release-v0.1.1-checklist.md) · [release-v0.1.0.md](release-v0.1.0.md) · [SECURITY.md](../SECURITY.md) · [LICENSE](../LICENSE) · [tests/QA-REPORT.md](../tests/QA-REPORT.md)（§14 v0.2.6；§0–§13 历史） · [tests/QA-REPORT-v0.2.5.md](../tests/QA-REPORT-v0.2.5.md) · [tests/QA-REPORT-v0.2.4.md](../tests/QA-REPORT-v0.2.4.md)

## 10. 常见开发问题

| 现象 | 处理 |
|---|---|
| `go.ps1` 报「未找到 `.tools/go`」 | 先运行 `pwsh -NoProfile -File scripts/bootstrap-go.ps1` |
| `bootstrap-go.ps1` 下载慢或超时 | 检查网络/代理；脚本用 `curl.exe` 支持重试；下载的压缩包会做 SHA-256 校验，失败会删除重下。不要绕过校验使用来源不明的 Go 包 |
| 依赖校验超时（`sum.golang.google.cn` 不可达） | 在 shell 设置 `$env:GOSUMDB = 'sum.golang.org'` 或你的环境可用的校验和数据库/代理后重跑 `go.ps1` |
| `go test` 报 `unsupported client config version 1` 或服务端报配置/状态版本错误 | 客户端目录/服务端目录残留了 v0.1.x 的 `config.json`/`server.json`/`state.json`。v0.2.x（当前 v0.2.6）不迁移 v1 数据：给 CLI 显式 `--data-dir` 指向新临时目录（不要对真实 `%APPDATA%\GameLink` 跑联调）；服务端备份归档旧文件后按部署文档全新 `init` 与空状态。若报含 `vlan` 的状态文件错误/校验失败，检查该文件是否被手工改坏、或含访客持有租约/跨房间重复参与者等违反不变量内容；v0.2.5/0.2.6 会拒绝启动且不覆盖原文件，请从备份恢复或用 0.2.6 重新生成，不要用旧版写入含 `vlan` 的状态。 |
| CLI 联调中后台 `run` 突然报 `REPLACED`，之后同一目录的命令也报 `REPLACED` | 同一 `--data-dir` 同时运行了 `run` 与另一条一次性命令（或另一个进程）。结束该目录全部进程；一次性命令要等 `run` 停止后再执行；必要时 `network start --network ID` 清除终态后再 `run`。详见 5.2「一个数据目录同一时刻只能有一个活动客户端进程」 |
| 成员导入返回 `FINGERPRINT_IN_USE` | 同网络已有成员绑定该设备指纹（含离线记录）：同一设备用原数据目录恢复，不要用新数据目录重复加入。模拟多成员请用合成指纹/不同设备 |
| 同机多成员端口冲突 / `PORT_CONFLICT` | `PORT_CONFLICT` 是网络内 `(协议, external_port)` 跨所有者全局唯一；同机不同数据目录默认都监听 `127.77.0.1`，不同成员的 `external_port` 不能相同，或使用测试 `LoopbackBase`/不同主机 |
| 测试偶发失败或缓存干扰 | 使用 `test -count=1 ./...` 或 QA 的 `-count=2 -shuffle=on`；涉及端口/时序的测试确保使用临时端口与足够超时；真实 MS 服务端重启后的自动重连可能需要数秒（重连退避），测试应等待状态而不是固定 sleep 过短 |
| `gofmt` 报告差异 | 用 `.tools/go/bin/gofmt.exe -w 文件路径` 或在配置好 Go 的环境中 `gofmt -w 文件路径` 格式化后重跑 `check.ps1` |
| `-race` 报 requires cgo / 找不到 gcc | 本机无 C 工具链；竞态检测由 Linux 复测/CI 补跑（见 5.3 边界）。不要为绕过而改测试逻辑 |
| 文档与实际命令不一致 | 以二进制 `--help` 与实现为准，更新文档并在提交说明中注明 |
| 在 Linux 上跑 Windows 专用代码 | DPAPI 密钥存储/真实设备指纹仅在 Windows 可用；非 Windows 的文件回退与合成指纹仅用于自动化测试；Linux 复测以协议/CLI/服务端行为为准，不验证 Windows 桌面功能 |
| `TestQA09_RepositoryHygieneAndSecretScan` 失败 | 新文档/测试可能含真实格式的密钥/邀请码/DPAPI 密文、禁用 JSON/可执行文件、本机路径或公网 IP。按报告移除或改用占位符；合成向量只能保留在精确放行处，不要扩大白名单 |
| 扩展页一直提示「需要升级服务端」/ 启用置灰 | 服务端不支持 VLAN 或未通告 `"vlan"` 能力（VLAN 自 `0.2.5` 起提供，旧服务端如 0.2.4 不支持）。请把服务端升级到 `0.2.6`（或 ≥ `0.2.5`）并重启连接；既有端口映射仍可用。若所有已连接网络都不支持 VLAN，桌面按设计拒绝启用。真实旧服务端由 `client/vlan_oldserver_test.go` 仿制覆盖；真实旧服务端互通/降级见复测任务书 A4 与 `release-v0.2.6.md` §4.1。 |
| 扩展安装/更新报 `ErrInvalidSignature`、`ErrPackageHashMismatch`、`ErrPackageSizeMismatch`、`ErrInvalidPackage` 等 | 清单被篡改/非官方来源、网络中间人或资产不匹配：客户端按设计拒绝并保留旧版本。点击「刷新清单」重试；不要改用其他来源/手工解压。开发调试时检查 `extensions/manifest.json` 是否由 `cmd/gamelink-extsign` 重签、`size`/`sha256` 是否来自同一最终 zip；v0.2.5 扩展在线发布（独立 Release `ext-vlan-v1.0.0`）已由 captain 实测通过，**v0.2.6 不重发扩展、不重签清单**，离线核对用 `gamelink-extsign verify`（见 QA 报告 §14.1） |
| helper/扩展测试在本机通过但真实环境失败（`ADAPTER_ERROR`/`FIREWALL_ERROR`） | 自动化只用 fake 执行器/命令生成与 Windows 测试进程内真实命名管道；真实 Wintun 驱动/SCM/UAC/防火墙生效/休眠恢复/双机发现尚未实跑。请按 `extensions/virtual-lan/docs/MANUAL_VERIFICATION.md` 在真实 Windows 收集证据（只读 `scripts/manual-verify.ps1`），保留原始错误与日志，不要据此宣称自动化已验证真实驱动 |
| `TestQA11_...` 的真实候选 zip 子项被跳过 | 在无 `dist` 的源码归档副本中按设计跳过（合成恶意包/清单验签仍执行）。把 zip 放到副本外并设置 `GAMELINK_TEST_EXT_ZIP=<路径>`，或运行 `pkg/extmanifest -run TestOfficialManifestFile` 并设置同名环境变量，即可离线校验真实候选 zip；**不要**把 zip 拷进源码副本（QA09 会把 `.zip` 判为禁止产物） |
| 在源码副本里跑测试后 QA09 报 forbidden artifact | 日志/临时状态/诊断写到了副本内（如 `logs/`、`*.log`）。把日志移到副本外并清理副本内生成物后重跑；非产品问题。QA 在 WSL 曾遇到并如此处理（QA 报告 §13.0/§13.6） |

## 11. 发布流程（贡献者视角）

1. 功能分支完成实现与测试，`scripts/check.ps1` 与（如改动桌面）`desktop/scripts/check.ps1` 通过；协议/字段/错误码/默认值变更同步 `docs/protocol.md`、`pkg` 与下游实现。
2. 更新相关文档（命令、配置、默认值、升级/兼容性、已知限制、验证边界），保持当前文档为 v0.2.6 口径、旧版本只留在归档。
3. 提交前按第 8 节自查；提交信息使用中性身份，不包含个人路径或真实服务器信息。
4. 文档与发布审计（v0.2.6 职责：`docs-v026`/`release-v026`）核对 README/文档与实现一致、敏感信息扫描（QA09）与部署静态审查（QA10）通过、LICENSE/SECURITY/CI 就绪，并在 [`release.md`](release.md) 汇总源码、二进制位置、校验值、验证边界与已知限制（v0.2.6 另有 [`release-v0.2.6.md`](release-v0.2.6.md) 与 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)；`docs-v026` 只更新根文档/新增发布说明与任务书并更正 CLI VLAN 口径；`t8/release-v026` 已产出 [`final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md) 并回填，集成期经 captain 授权仅修正 `server/failframe_test.go` 丢包夹具误报，不改产品；v0.2.5 及更早的 `docs-v025`/`release-v025` 等只作历史）。Linux 实机结论以外部测试报告为准，不预填；真实 Wintun/SCM/UAC/防火墙/双机/休眠由人工清单验证，不预填；**v0.2.6 的 GitHub Actions 全部 job 已由 captain 实跑通过（`ci.yml` run `52121835126` 四 job success）并回填，主 Release `v0.2.6` 已发布**；最终冻结（v0.2.6 annotated 标签/源码归档/新版 `SHA256SUMS`/交接）已由 captain 在最终提交上完成。
5. 独立 QA（[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14 为 v0.2.6；§0–§13 为 v0.2.5 及更早历史原文）与最终集成交付后由 captain 冻结发布；未解决缺陷与未实跑项列为已知限制/验证边界，不隐瞒。归档使用最终提交的 `git archive`（不含 `.git/`、`.tools/`、`node_modules/`、产物/缓存/真实数据/协作状态），把核对过 SHA-256 的 `dist/GameLink.exe` 作为主 Release 附件单独上传并随附 `SHA256SUMS` 与交接说明；v0.2.6 官方扩展 zip（1,998,714 B / `cdb3…ff2b3`）与已签清单（819 B / `54cdf96a…bfb8a3`）保持不变、**不重发独立 Release `ext-vlan-v1.0.0`**，并随复测包附 zip 副本以完成离线核对（LN-R025-05/06）。主 Release 发布采用本地 QA/README 核验的冻结候选 exe `b3f507c2…b24e24`；真实 CI 重建 artifact `9c9dab0b…36401` 同大小/版本、仅 61 字节元数据差异，已在发布文档披露。不把归档自身哈希写进会被打进同一归档的文档。

## 12. 扩展/VLAN（v0.2.5 起）与 v0.2.6 稳定性补丁开发与验证速查
### 12.1 关键目录与职责

| 目录/文件 | 维护方（v0.2.5 任务） | 说明 |
|---|---|---|
| `pkg/protocol/vlan*.go`、`pkg/config/state.go`（`PersistedVLAN`）、`docs/protocol.md`、`docs/virtual-lan.md`、`docs/extensions.md`、`docs/protocol-v2-notes.md` §12 | architect（t1）/ 各实现方只读契约 | 共享编解码/校验/不变量；改动先改契约与 `pkg` 测试，再协调 server/client/desktop/helper/tests |
| `pkg/extmanifest/`、`cmd/gamelink-extsign/`、`extensions/manifest.json`、`extensions/schema/*.json`、`.github/workflows/extension-release.yml`、`scripts/extension-release-local.ps1`、`extensions/README.md` | architect（t2，发布阶段由 captain 触发真实 workflow） | 官方公钥常量与签名/包校验；**生产私钥不入库/不打印**；本地只写副本 `manifest.signed.json`，不创建 Release/不推送 |
| `server/vlan*.go`、`server/*` 接线、`cmd/gamelink-server` | server-dev（t3） | 能力通告、房间/租约、持久化、数据面转发/隔离/限速；不新增端口/配置字段 |
| `client/vlan*.go`、`client/*` 接线、`cmd/gamelink-client`、`docs/client-v2-api.md` §20 | client-dev（t4） | 能力/状态/API/数据通道/旧服务端回退；既有中继语义不变 |
| `extensions/virtual-lan/**`（helper/服务、打包、人工清单、只读收集脚本） | ext-dev（t5） | 只编译为 Windows helper + Linux stub；不修改 desktop/server/client/pkg 契约；`wintun.dll` 固定官方 0.14.1 并校验哈希/Authenticode；真实驱动/UAC/防火墙/双机/休眠待人工 |
| `desktop/`（ext_manager/vlan_orchestrator/vlan_ipc/vlan_runtime*/live_extensions/app_extensions、前端 ExtensionsPage/VLANRoomModal/lib/vlan、Mock/测试、exe 重建、`desktop/README.md`） | gui-dev（t6 文案 + t7 桌面） | 桌面是扩展/VLAN 的用户入口与 helper 编排者；仍只调用 `client.Manager`，不复制协议/权限逻辑；长耗时操作不持 `App.mu` |
| `desktop/frontend/src` 16 个既有 UI 文件 + `test/app.test.tsx`（7 处非错误 toast 断言） | gui-dev（t6） | 仅静态说明/非错误 toast；日志/错误/诊断/确认原样；不改桥接/类型/通用组件 |
| `tests/qa_v025_*.go`、`tests/*` 回归、`tests/QA-REPORT.md` §13、`tests/QA-REPORT-v0.2.4.md` | qa（t8/t9） | LN-R024-01 同步修复与独立 QA；只改 `tests/`；真实外部项不预填 |
| `README.md`、`SECURITY.md`、`docs/{architecture,development,security,faq,deploy-docker,deploy-systemd,extensions-vlan-guide,release}.md`、`docs/release-v0.2.6.md`、`docs/server-retest-v0.2.6.md`、v0.2.5 三份归档注记、`docs/protocol.md` §4.5/§8.2（按授权） | docs-dev（t7） | v0.2.6 文档：当前口径升 `0.2.6`/`2.0.6`、LN-R025-04 CLI VLAN 更正、完整资产清单与复测任务书；未改代码/测试/部署/desktop README/`client-v2-api.md`/扩展与 VLAN 技术契约/`tests/QA-REPORT*` |
| 最终集成、`dist/` 清理/重生成、`final-acceptance-v0.2.6.md`、发布冻结 | architect/release（t8，已交付）+ captain（已复核冻结并发布） | `t8`：最终差异/安全审计、最终快照串行复跑、`dist/` 清理旧 v0.2.5 归档（保留新 exe 与扩展 zip）、验收报告、回填、提交；经 captain 授权仅修正 `server/failframe_test.go` 丢包夹具误报（测试代码）。captain：复核、最终文档状态提交、推送 `main` 与 annotated `v0.2.6`、生成冻结源码归档/`SHA256SUMS`/`RETEST-HANDOFF-v0.2.6.md`、GitHub Actions `ci.yml` run `52121835126` 四个 job 全 success、主 Release `v0.2.6` 发布与资产下载核对。v0.2.5 最终集成/发布（t11/captain，含扩展 Release `ext-vlan-v1.0.0`）仅历史 |

### 12.2 常用命令（统一在仓库根；日志/临时产物写 `.tools/tmp/` 或仓库外，不入库）

```powershell
# 根模块与桌面质量门（Windows）
pwsh -NoProfile -File scripts/check.ps1
pwsh -NoProfile -File desktop/scripts/check.ps1

# 扩展清单/验签/包校验与签名工具
pwsh -NoProfile -File scripts/go.ps1 test ./pkg/extmanifest/... ./cmd/gamelink-extsign/... -count=20
pwsh -NoProfile -File scripts/go.ps1 test ./pkg/extmanifest/ -run TestOfficialManifestFile -count=1 -v   # 如需真实候选 zip：设 $env:GAMELINK_TEST_EXT_ZIP='<zip绝对/外部路径>'
pwsh -NoProfile -File scripts/go.ps1 run ./cmd/gamelink-extsign verify -in extensions/manifest.json -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json
pwsh -NoProfile -File scripts/extension-release-local.ps1 -SkipBuild   # 本地等价 build+sign+verify；不发布/不推送/不改官方 manifest

# 扩展 helper/vlan-pack 构建与测试（确定性 zip 输出到 dist/extensions，不提交）
pwsh -NoProfile -File extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0 -OutFile dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip
pwsh -NoProfile -File scripts/go.ps1 test ./extensions/virtual-lan/... -count=5

# 客户端/服务端 VLAN 与 QA
pwsh -NoProfile -File scripts/go.ps1 test ./client -run VLAN -count=5
pwsh -NoProfile -File scripts/go.ps1 test ./server -run VLAN -count=5
pwsh -NoProfile -File scripts/go.ps1 test ./tests -run '^TestQA1[123]_' -count=10 -shuffle=on
pwsh -NoProfile -File scripts/go.ps1 test ./tests -run '^TestQA09_|^TestQA10_' -count=1 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests -count=2 -shuffle=on

# v0.2.6 稳定性补丁定向（Windows 非 race；Linux/WSL2 加 CGO_ENABLED=1 -race）
pwsh -NoProfile -File scripts/go.ps1 test ./tests -run '^TestQA14_' -count=5 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests -run '^TestQA02_ClientInvites$|^TestQA03_ClientFingerprintBindingChange$' -count=50 -v
pwsh -NoProfile -File scripts/go.ps1 test ./server -run '^TestFailClose' -count=3 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client -run '^TestFailClose|^TestClientPortAllocator|^TestVLANActiveVisibilityNotAheadOfRelayReady$' -count=5 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client -run '^TestVLANPersistenceServerRestartAndMemberReconnect$' -count=30 -v
pwsh -NoProfile -File scripts/go.ps1 test ./cmd/gamelink-client -run '^TestCLIVLANCommandsEndToEnd$' -count=1 -v
```

Linux / WSL2（`-race` 需 `CGO_ENABLED=1` 与 gcc/clang；外部 Linux 步骤见 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)）：

```bash
CGO_ENABLED=1 go test -race -count=1 ./...
CGO_ENABLED=1 go test -race ./tests -run '^TestQA1[123]_' -count=3 -v
CGO_ENABLED=1 go test -race ./extensions/virtual-lan/... -count=2
CGO_ENABLED=1 go test -race ./client -run VLAN -count=2
CGO_ENABLED=1 go test -race ./server -run VLAN -count=2
# v0.2.6（外部关闭依据见 server-retest-v0.2.6.md §2 A3）
CGO_ENABLED=1 go test -race -count=1 ./...                          # A3.1 连续至少 5 轮（建议 8 轮）
CGO_ENABLED=1 go test -race ./tests -run '^TestQA14_' -count=10 -v
CGO_ENABLED=1 go test -race ./tests -run '^TestQA02_ClientInvites$|^TestQA03_ClientFingerprintBindingChange$' -count=50 -v
CGO_ENABLED=1 go test -race ./client -run '^TestClientPortAllocator' -count=5 -v
CGO_ENABLED=1 go test -race ./client -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v
CGO_ENABLED=1 go test -race ./client -run '^TestVLANPersistenceServerRestartAndMemberReconnect$' -count=100 -v
CGO_ENABLED=1 go test -race ./client -run '^TestVLANActiveVisibilityNotAheadOfRelayReady$' -count=20 -v
CGO_ENABLED=1 go test -race ./server -count=1 -v
```

### 12.3 开发注意事项（v0.2.5 起；v0.2.6 补充见下）

- **扩展安全**：客户端只允许 `pkg/extmanifest.VerifyOfficial` + 官方常量 URL/公钥；不得新增离线安装/自定义清单 URL/跳过 SHA-256/后台自动更新/降级路径；解压必须自行防御路径穿越/符号链接/重复条目并限额；UAC 仅调起已验签并位于 `%ProgramFiles%\GameLink\Extensions\virtual-lan\<version>\` 的受管 helper；原始错误/日志文本不得被界面文案精简改写或截断（日志保留上限 300 条）。测试只用合成密钥/清单/zip；真实生产私钥绝不读取/打印。
- **VLAN 服务端/客户端**：权限/隔离/转发/限速/持久化以服务端为准，客户端 UI 隐藏按钮只是体验；不得把未验证的包/权限状态当成权威；`state_file` 不变量失败必须拒绝启动且不覆盖原文件；新字段/错误码/能力默认值不得改变既有 `gamelink/2` 语义与端口映射；VLAN 数据面始终有界、非阻塞、违规静默丢弃并计数，绝不记录 IPv4 载荷。
- **helper**：仅 Windows 真实装配，非 Windows 只编译 stub 拒绝特权操作；`wintun.dll` 只能来自官方 0.14.1（哈希/Authenticode 校验）；防火墙只允许 `GameLink-VLAN-*` 且仅 Private+适配器+房间子网；停用/断开/卸载必须清理本扩展规则/地址，不留半配置；服务以 `LocalSystem` 自动启动但仅受保护本地管道。
- **桌面/前端**：扩展/VLAN 长耗时操作不持 `App.mu`；失败不谎报成功、回滚/保留旧版本；前端 Mock 仅用于预览/测试，生产构建裁剪 Mock；文案精简不得动错误/日志/诊断/确认；helper 日志/错误事件原样进入扩展日志。
- **验证边界**：真实 Wintun/SCM/UAC/防火墙生效/双机广播 mDNS SSDP/休眠恢复、真实 exe/WebView2 仍 **NOT RUN**；v0.2.5 的 GitHub Actions/Release 在线发布/下载已由 captain 实测通过仅属 v0.2.5 历史（扩展不重发）；**v0.2.6 的 GitHub Actions 全部 job/Release、外部完整多轮 `-race`、Docker/systemd 0.2.6 实机与 Windows 人工仍 NOT RUN/待回填**；自动化的 fake/命令生成/进程内多实例/真实命名管道测试不替代它们。见 QA 报告 §14.9 与人工清单 M1–M8。

- **v0.2.6 稳定性补丁（LN-R025-01/02/03、CI-01）**：测试端口分配器只允许非临时 `[20000,29999]`、按顶层测试作用域隔离、不长期占位；失败关闭 reason 后缀 `; code=<API错误码>` 只用于无失败帧时兜底，有帧优先，不得改写关闭码/错误码/事件 reason；客户端 `Active` 只能在 `armVLANDataPlane` 同一 `m.mu` 临界区内与 relay 武装一起发布，测试正向重试保持 8s 上限、离线负向断言保持单次；桌面集成测试构建临时路径必须绝对（`GOTMPDIR` 为空用 `os.TempDir()`），产物 `os.Stat` 校验失败即清理；共享 QA/client 夹具不得再覆盖短 `FlushDelay`（生产默认 75ms/1s 或显式 `FlushDelay=-1` 专项）。真实 GitHub Actions 全 job 与 v0.2.6 Release 由 captain 发布阶段实跑回填；外部完整多轮 `-race` 与 LN-R025-01/02/03、LN-R024-01、LN-R023-01 关闭以 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 交回报告为准。

### 12.4 v0.2.6 稳定性补丁任务与产物速查

| 任务（实际 ID） | 改动范围（摘要） | 主要验证 |
|---|---|---|
| `t1/ci-desktop-it-path`（gui-dev） | 仅 `desktop/integration_v2_test.go`：`buildServerBinary` 绝对路径、`os.TempDir()` 回退、产物校验、失败/TestMain 清理 | `desktop/scripts/check.ps1` exit 0；GOTMPDIR 清空无缓存 Go 28 顶层 PASS（3 真实集成）；无残留目录 |
| `t2/client-tests-vlan-v026`（client-dev） | `client/testports_test.go`、`failframe.go/.go_test`、`vlan_ready_regression_test.go`、`vlan_state.go`/`vlan_data.go` 就绪顺序、夹具恢复生产默认、`ClientVersion=2.0.6`、CLI 版本断言、`docs/client-v2-api.md` §21 | 端口 7 回归、failframe 5 顶层、VLANReady、MultiOwner/VLAN 重连 `-race c100`、QA 独立复验 QA §14 |
| `t3/server-failframe-v026`（server-dev） | `server/conn.go`/`server.go`/`member.go` 失败帧等确认/重传、`DefaultFailCloseGrace=1s`、`; code=` reason、`server/failframe_test.go`；server/Docker/CI `0.2.6` | `server/failframe_test.go` 10 顶层；`server -race` 105 PASS；QA14 原始协议/并发/慢读/短冲刷 |
| `t4/qa-fixtures-v026`（qa） | `tests/qa_harness_test.go` 共享夹具恢复 75ms/1s + 零覆盖守卫；新增 `tests/qa_v026_failframe_test.go` 6 个 QA14 | QA14 5 轮 30 PASS（Windows）/`-race c10` 60 PASS（WSL2）；既有 fail-close 用例多轮 |
| `t5/desktop-v026`（gui-dev） | 桌面版本元数据/文案 `0.2.6`、Mock/测试/`desktop/README.md`、重建单 exe；扩展仍 `1.0.0` 不变 | `desktop/scripts/check.ps1` exit 0；vitest 8 文件 73 用例；Go 真实集成 PASS；exe 16,536,576 B/`b3f507c2…b24e24`/PE `0.2.6`/`0.2.6.0` |
| `t6/qa-v026`（qa） | `tests/` 版本断言 `version_metadata_v026`、归档 `QA-REPORT-v0.2.5.md`、追加 §14；不改产品/docs | Windows 全量乱序 114 PASS；QA06 200；QA04 300/500；WSL2 全量 `-race c2 shuffle` 112 PASS/2 SKIP/0 race；无 `.git` 副本；Linux 交叉仅编译 |
| `t7/docs-v026`（docs-dev） | `README.md`、`SECURITY.md`、`docs/{architecture,development,faq,security,deploy-docker,deploy-systemd,extensions-vlan-guide,release}.md`、`docs/release-v0.2.6.md`、`docs/server-retest-v0.2.6.md`、v0.2.5 三份归档注记、`docs/protocol.md` §4.5/§8.2+顶部注记（按授权）；不改代码/测试/部署/desktop README/`client-v2-api.md`/扩展与 VLAN 技术契约/`tests/QA-REPORT*` | Markdown 自检 + QA09/QA10 复跑（结果回填 [`release.md`](release.md) §4.2） |
| `t8/release-v026`（architect，已交付；captain 已复核冻结并发布） | 最终集成/审计/快照复跑、`dist/` 清理旧 v0.2.5 归档（保留新 exe 与扩展 zip）、`final-acceptance-v0.2.6.md`、回填；经授权仅修正 `server/failframe_test.go` 丢包夹具误报（测试代码）；captain 已完成源码归档/`SHA256SUMS`/`RETEST-HANDOFF-v0.2.6.md` 生成冻结、真实 CI（run `52121835126` 四 job success）与主 Release `v0.2.6` 发布核验 | 见 [`release.md`](release.md) §4.3/§4.4 与 [`final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md) §4/§8/§9 及顶部发布注记 |

- **v0.2.6 验证边界**：真实 GitHub Actions 全部 job（含 Windows desktop CI-01）与 v0.2.6 Release 由 captain 发布阶段实跑回填；外部独立 Linux 完整多轮 `-race`/Docker/systemd 0.2.6 与真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2 仍 **NOT RUN**；自动化的 fake/命令生成/进程内多实例/真实命名管道测试不替代它们。见 QA 报告 §14.9、[`release.md`](release.md) §5 与 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)。
