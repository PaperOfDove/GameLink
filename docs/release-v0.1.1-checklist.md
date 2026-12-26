# Game Link（鸽链）发布清单与发布说明（v0.1.1 · 历史存档）

> **历史文档（v0.1.1；v0.2.2 时更新链接，v0.2.3、v0.2.4 再更新）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文件是 Game Link v0.1.1 发布时的完整发布清单与发布说明原文（原 `docs/release.md`），仅作历史记录保留。文中的版本号、产物哈希、测试计数、Docker 默认流程、`GLI1` 邀请码、v1 配置/状态与“当前版本”措辞都是 **v0.1.1 当时的事实，不适用于 v0.2.4**。v0.2.3 的发布清单、简版发布说明、任务书与验收报告归档于 [`release-v0.2.3.md`](release-v0.2.3.md)、[`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)、[`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)；**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 文中指向 `release.md`、`README.md`、`docs/development.md` 等的链接现指向当前（v0.2.4）文档；v0.1.1 当时的简版说明见 [`release-v0.1.1.md`](release-v0.1.1.md)。
>
> 以下为原文：

> **当前版本**：`0.1.1`（协议版本 `1`，ALPN `gamelink/1`）　**发布日期**：2026-12-23　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是 v0.1.1 的发布清单与发布说明：列出本版修复、源码范围、预构建二进制的校验值、构建/使用命令、已执行的验证证据、**未实跑边界**和发布检查表。简版发布说明见 [`release-v0.1.1.md`](release-v0.1.1.md)。使用、部署与安全细节以 [README](../README.md)、[`deploy-docker.md`](deploy-docker.md)、[`deploy-systemd.md`](deploy-systemd.md)、[`security.md`](security.md) 为准。文中所有地址、域名、密钥、指纹均为占位符或合成数据。
>
> **历史版本**：v0.1.0 的完整发布清单与说明原文保留在 [`release-v0.1.0.md`](release-v0.1.0.md)，v0.1.0 最终集成验收报告保留在 [`final-acceptance.md`](final-acceptance.md)（含当时 exe 哈希、测试计数与未实跑边界）。两者是历史记录，不适用于 v0.1.1。v0.1.0 的 Linux 实机测试报告（由外部测试 Agent 执行）促成了本版的 D1–D4 修复与[复测任务书](server-retest-v0.1.1.md)。

## 1. 发布摘要

- **本版主题**：依据 v0.1.0 真实 Linux 实机测试报告修复 **D1–D4**，把 Docker 默认部署改为非 root 可直接使用的 `8443/udp` 高位端口，并同步服务端与桌面端版本资源为 `0.1.1`、更新部署断言与文档、发布 v0.1.1 Linux 复测任务书。**协议版本、线上线协议、客户端核心与桌面运行时行为均未改变**（服务端仅版本字符串、Docker 默认部署与相关模板/断言变化；D2–D4 为测试代码修复，无产品运行时改动）。
- **交付形态**：Go 模块 `github.com/game-link/game-link`（QUIC/UDP 单端口中继服务端 `gamelink-server`、回环端口映射客户端核心 `client` 与测试 CLI `gamelink-client`、共享协议包 `pkg/*`）＋ 独立 Go 模块的 Windows 单 exe 图形客户端 `desktop/`（Wails v2.17.4，内嵌 React/Vite 前端）＋ Docker / systemd 部署模板与中文文档。
- **修复项总览**：

| 编号 | 类别 | 问题（v0.1.0） | v0.1.1 修复 | 改动落点 |
|---|---|---|---|---|
| **D1** | Docker 默认部署（默认路径失败） | 模板以非 root `65532:65532` + `network_mode: host` 运行，用 `cap_add: [NET_BIND_SERVICE]` 试图绑定 443/udp；真实 Linux 实机测试中 Docker 未把该 capability 授予非 root 容器进程的有效集合，绑定低端口失败，默认路径无法启动 | Docker 默认改为高位 **8443/udp**：删除 `cap_add` / `NET_BIND_SERVICE`，`init` 必须带 `--listen 0.0.0.0:8443` 写入 `server.json`，`run` 与 `healthcheck`（探测 `127.0.0.1:8443`）读取同一配置；保留 host 网络、非 root、只读根文件系统、`cap_drop: [ALL]`、`no-new-privileges` 等全部加固；服务端版本升至 `0.1.1` | `deploy/Dockerfile`、`deploy/docker-compose.yml`、`cmd/gamelink-server/main.go`、`.github/workflows/ci.yml`、`server/deploy_test.go`、`tests/deploy_review_test.go`（断言同步） |
| **D2** | QA 测试可移植性（源码归档） | `TestQA10_DeployManifestsStaticReview` 直接对源码根执行 `git -C root check-ignore`；从发布源码归档（无 `.git`）运行时以 128 `not a git repository` 误报失败 | 始终在隔离的临时 git 仓库中复制同一份 `deploy/data/.gitignore` 验证真实忽略语义（6 个应忽略路径、`!.gitignore` 例外、不误伤 `deploy/Dockerfile`）；源码根自身是 git 工作树时额外复核，无 `.git` 的归档副本只跳过该复核并记录日志 | 仅 `tests/deploy_review_test.go`（测试修复，无产品改动） |
| **D3** | QA 测试可移植性（非 Windows 密钥存储） | `TestQA09_RuntimeArtifactsContainNoKeys` 只按 Windows DPAPI 的 `secrets.dat` 判定；Linux 上客户端核心按设计使用测试专用回退 `secrets.json`（`file-test-fallback`、0600、`GLFILE1` 魔数），被误报为产品明文泄漏 | 按 `runtime.GOOS` 与 `Manager.SecretStoreName()` 分支：Windows 保持严格 DPAPI 断言（`secrets.dat`、前缀、长度、无明文、禁止 `secrets.json`）；非 Windows 断言测试回退后端、`secrets.json` 存在且 0600、`GLFILE1` 魔数、无 `secrets.dat`，其它配置/状态/日志仍禁止明文；仓库禁用文件名加入 `secrets.json`，版本资源固定号 `0.1.1.0` 作为非 IP 特例放行 | 仅 `tests/repo_security_test.go`（测试修复，无产品改动） |
| **D4** | 客户端重连回归测试（旧状态同步竞态） | 两个有状态重启测试在 `server.Shutdown` 返回后立即重启/拨号，但返回只保证服务端退出，客户端可能尚未处理停机事件，仍显示旧的 online 状态，导致偶发 `connection refused`/EOF 假失败 | 测试同步修复：新增 `waitLeftOldSessionAfterShutdown`，先确认房主与成员都进入 `StateReconnecting && !Connected && !HostOnline`（已离开旧在线会话）再重启；恢复断言保留 online + `Connected` + `HostOnline` + 原 `member_id`，并新增 `Revision` 严格大于停机前及房主 `HostOnline` 校验 | 仅 `client/statemode_regression_test.go`（测试修复，无产品改动） |
| 桌面端 | 版本资源 | 桌面端仍为 0.1.0 | 版本资源、`about.version`、前端包版本升级为 `0.1.1`（固定版本 `0.1.1.0`），重建单 exe；`ProductName` 与数据格式不变 | `desktop/wails.json`、`desktop/build/windows/info.json`、`desktop/backend.go`、`desktop/frontend/package.json`、`desktop/frontend/package-lock.json`、前端预览/夹具版本字面量、`desktop/README.md`（由桌面工程师维护） |

- **发布状态（冻结后）**：D1–D4 修复、桌面端 0.1.1 重建、文档同步、独立 QA 最终回归（[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12，结论 **PASS**，Windows 可执行范围）与最终集成验收（[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)）均已完成；最终集成改动与发布元数据已提交到 `main`。captain 已在最终发布提交上创建 annotated 标签 **`v0.1.1`**，生成并冻结 `dist/game-link-v0.1.1-source.tar.gz`、`dist/game-link-v0.1.1-source.zip` 与包含实际 SHA-256 的 `dist/SHA256SUMS`，旧 v0.1.0 源码归档已移出交付目录（仍可由 `v0.1.0` 标签重建）。源码归档的哈希不写入会被打入同一归档的文档，而是见随附 `SHA256SUMS`。仓库未配置远端，推送与 GitHub Release 上传由维护者执行；`dist/` 被 `.gitignore` 忽略，**预构建 exe 作为 Release 附件单独上传，不提交进 git**。真实 Linux 复测仍待外部测试机完成，发布状态不表示该项已通过。

组件版本字符串（以各自 `version`/`--help` 输出与产物版本资源为准）：

| 组件 | v0.1.1 版本标识 | 说明 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.1.1 (protocol v1)` | 版本默认值 `0.1.1`（`cmd/gamelink-server/main.go`），仍可由 `-ldflags "-X main.version=..."` 覆盖；`deploy/Dockerfile` 默认 `ARG VERSION=0.1.1`；CI `docker` 作业 `--build-arg VERSION=0.1.1` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 1.0.0 (协议版本 1)` | 未变；客户端核心命令行版本字符串不与 `gamelink-server` 同步 |
| `GameLink.exe` | `ProductVersion`/`FileVersion 0.1.1`，固定版本 `0.1.1.0`，`ProductName=Game Link（鸽链）` | Wails v2.17.4 构建；未签名 |
| 协议 | `ProtocolVersion=1`，`ALPN=gamelink/1` | 未变，见 [`protocol.md`](protocol.md) |

## 2. 交付物清单

### 2.1 源码（版本库内）

- 根 Go 模块 `github.com/game-link/game-link`：`pkg/{zbase32,protocol,invite,config,transport}`、`server/`、`cmd/gamelink-server/`、`client/`、`cmd/gamelink-client/`、`tests/`、`scripts/`、`deploy/`、`docs/`、`README.md`、`LICENSE`、`SECURITY.md`、`.github/workflows/ci.yml`、`.gitignore`、`.gitattributes`、`go.mod`、`go.sum`。
- 独立 module `desktop/`：`desktop/go.mod`、`desktop/go.sum`、`desktop/*.go`、`desktop/wails.json`、`desktop/scripts/*.ps1`、`desktop/frontend/`（`package.json`/`package-lock.json` 固定在仓库中，版本 0.1.1，未改依赖版本）、`desktop/build/`（图标与 Windows 版本资源；固定版本 0.1.1.0）、`desktop/README.md`、`desktop/.gitignore`、`desktop/screenshots/mock-preview/`（6 张界面设计预览图，**非真实运行截图**）。
- 文档：除既有文档外，本版新增/保留了 [`release-v0.1.1.md`](release-v0.1.1.md)（v0.1.1 简版发布说明）、[`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)（v0.1.1 Linux 聚焦复测任务书）、[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)（v0.1.1 最终集成验收报告）、[`release-v0.1.0.md`](release-v0.1.0.md)（v0.1.0 发布说明历史存档）；[`final-acceptance.md`](final-acceptance.md) 与 [`server-test-agent-brief.md`](server-test-agent-brief.md) 保留为 v0.1.0 历史记录并加注指向当前文档。
- 依赖固定：Go `1.27.5`、`github.com/quic-go/quic-go v0.67.0`；Wails CLI `v2.17.4`；前端依赖由 `desktop/frontend/package-lock.json` 锁定；容器基础镜像 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`。
- 不入库：任何构建产物、工具链、依赖目录、真实配置/证书/密钥/日志/运行数据（见 2.4）。

### 2.2 预构建 Windows 客户端（发布资产，不在 git 内）

| 项 | v0.1.1 值 |
|---|---|
| 发布资产 | `dist/GameLink.exe`（Windows x64 单文件；内嵌前端、字体与自定义图标；无安装器、无需随附 DLL 或资源目录） |
| Wails 原始输出 | `desktop/build/bin/GameLink.exe`（与 `dist/GameLink.exe` 内容一致；被 `.gitignore` 忽略） |
| 大小 | **15,242,752 字节**（约 14.54 MiB；与 v0.1.0 最终产物字节数巧合相同，但哈希不同） |
| SHA-256 | `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`（v0.1.1 升级版本资源后执行 `pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall` 重建；`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 实测字节一致。t7 最终集成复核：两处仍字节一致、PE `FileVersion`/`ProductVersion=0.1.1`（数值 `0.1.1.0`）、大小与哈希同上；桌面源码自 t3 重建后未再改动，故未重复构建。**最终发布校验值以 Release 附件中的 `SHA256SUMS` 为准**：若后续重新构建得到不同哈希，会同步更新到 README、`docs/development.md`、`desktop/README.md` 与本文） |
| 版本资源 | `ProductName=Game Link（鸽链）`（不变）、`ProductVersion=0.1.1`、`FileVersion=0.1.1`、固定版本 `0.1.1.0`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`（不变）；PE `VersionInfo` 已用 Windows 字段核对 |
| 历史哈希 | v0.1.0 最终产物为 15,242,752 字节 / `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`（提交 `4f7a922` 干净工作区两次重建一致）；更早的 `3ad51344…`、`78701030…` 等历史值见 [`release-v0.1.0.md`](release-v0.1.0.md) §2.2、§4.3 与 [`final-acceptance.md`](final-acceptance.md)。旧值**不再**作为 v0.1.1 校验值 |
| 签名 | **未签名**；首次运行可能触发 Windows SmartScreen「未知发布者」，请核对来源与上面的 SHA-256 后自行决定是否运行；公开发布前建议代码签名 |
| 运行要求 | Windows 10 2004 (build 19041) 及以上或 Windows 11 x64；Microsoft Edge WebView2 Runtime（Windows 11 通常自带）；普通用户权限，无需管理员 |
| 构建方式 | `pwsh -NoProfile -File desktop/scripts/build.ps1`（`wails build ... -trimpath`，Wails v2.17.4、Go 1.27.5、Node 22+）；v0.1.1 重建由桌面工程师执行 `-SkipInstall` 变体（依赖已就绪），见 `desktop/README.md` |
| 数据位置 | 默认 `%APPDATA%\GameLink`（`client.DefaultDataDir()`；可用 `GAMELINK_DATA_DIR` 覆盖）；`secrets.dat`（DPAPI 密文）、`config.json`、`state.json`、`desktop.json`；日志仅内存（≤500 条）。v0.1.1 未改变数据目录或文件格式 |

校验命令：

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# v0.1.1 重建候选值（t3 实测）：a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748
(Get-Item .\dist\GameLink.exe).Length
# v0.1.1 重建候选值：15242752
```

```bash
sha256sum GameLink.exe
```

> 若你从源码重新构建 exe，Wails/Go 构建未必逐字节可复现：请以实际产物的 SHA-256 为准，并以发布说明/Release 页面与随附校验文件为准。v0.1.1 仅版本资源与预览夹具版本字面量变化，未重新验证真实 WebView2 窗口（见第 5 节）。

### 2.3 服务端与客户端 CLI（从源码构建；不随仓库分发预编译二进制）

仓库与 Release 附件默认**不包含**预编译的 `gamelink-server` / `gamelink-client` 二进制。请从 v0.1.1 源码以 **`-trimpath`** 构建：

```bash
# Linux/macOS：服务端（静态、去符号、去构建机路径）
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.1.1" -o bin/gamelink-server ./cmd/gamelink-server
# 客户端测试 CLI（版本仍为 1.0.0）
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version    # 期望：gamelink-server 0.1.1 (protocol v1)
./bin/gamelink-client version    # 期望：gamelink-client 1.0.0 (协议版本 1)
```

```powershell
# Windows：服务端交叉编译 Linux/amd64 与客户端 CLI（仓库脚本 scripts/go.ps1 会设置隔离工具链与缓存）
$env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.1.1" -o .tools/bin/gamelink-server-linux-amd64 ./cmd/gamelink-server
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client.exe ./cmd/gamelink-client
```

- **容器镜像**（Linux；v0.1.1 的 8443 默认路径本机未实跑，见第 5 节）：

  ```bash
  docker build --build-arg VERSION=0.1.1 -f deploy/Dockerfile -t gamelink-server:0.1.1 .
  ```

  Dockerfile 默认 `ARG VERSION=0.1.1`，`docker compose build` 无需额外参数；镜像不推送公共 registry；按 [`deploy-docker.md`](deploy-docker.md) 用 compose 初始化与启动（**必须先** `docker compose run --rm gamelink-server init --listen 0.0.0.0:8443`）。CI 的 `docker` 作业只做构建验证（未在 GitHub 实跑）。

- **构建卫生要求**：对外分发的 CLI 与服务端二进制一律加 `-trimpath`（服务端 Dockerfile、CI 的 `go` 作业、`desktop/scripts/build.ps1` 均已使用）。请勿把本机临时构建产物打入发布包。

### 2.4 不进入发布包的内容

- 工具链与缓存：`.tools/`（Go、Wails CLI、模块/构建缓存、临时目录）、`.gocache/`、`.gopath/`。
- 依赖与前端产物：`node_modules/`、`desktop/frontend/dist/`、`desktop/frontend/wailsjs/`、`desktop/frontend/package.json.md5`、`desktop/build/bin/`、根 `dist/`（exe 另作 Release 附件上传）、`bin/`、`/build/`、`/release/`、`*.exe`、`*.syso` 等。
- 真实配置、证书、私钥、运行数据与日志：`server.json`、`client.json`、`config.json`、`state.json`、`desktop.json`、`secrets.dat`、`secrets.json`（非 Windows 测试回退）、`certs/`、`deploy/data/` 下生成物、`*.pem`、`*.key`、`*.crt`、`*.log`、`*.local.json`、`.env*` 等。
- 协作状态与本地环境：`.agent-teams/`、`.idea/`、`.vscode/`。
- 这些路径均由收紧后的 [`.gitignore`](../.gitignore) 与 [`desktop/.gitignore`](../desktop/.gitignore) 覆盖；`desktop/build/` 下需跟踪的 4 个打包资源（`appicon.png`、`windows/icon.ico`、`windows/info.json`、`windows/wails.exe.manifest`）不受忽略规则影响。

## 3. 构建、测试与运行命令

### 3.1 从干净检出复现（Windows）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1     # 固定 Go 1.27.5 到 .tools/go（SHA-256 校验）
pwsh -NoProfile -File scripts/check.ps1            # 根模块质量门：gofmt + vet + test + build
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-server.exe ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client.exe ./cmd/gamelink-client
pwsh -NoProfile -File desktop/scripts/check.ps1    # 桌面质量门：前端 typecheck + 50 项 vitest + vite build；Go gofmt + vet + test
pwsh -NoProfile -File desktop/scripts/build.ps1    # 重新构建 dist/GameLink.exe（会覆盖现有产物；哈希可能变化）
```

（未带 `-X main.version` 的根模块构建，服务端默认即输出 `0.1.1`。）

### 3.2 使用命令（详见对应文档）

- **Windows 客户端**：运行 `dist\GameLink.exe`（v0.1.1；可选隔离数据目录：`$env:GAMELINK_DATA_DIR = "$env:TEMP\GameLink-smoke"`）。房主/成员流程与界面入口见 [README「Windows 单 exe 使用流程」](../README.md#windows-单-exe-使用流程) 与 [`desktop/README.md`](../desktop/README.md)。
- **服务端部署（Docker / Compose，v0.1.1 默认 8443/udp）**：见 [`deploy-docker.md`](deploy-docker.md)：`cd deploy && docker compose build` → `docker compose run --rm gamelink-server init --listen 0.0.0.0:8443` → `docker compose up -d`；防火墙/云安全组放行 **8443/udp**；客户端服务器地址与邀请码使用 `宿主地址:8443`。从 v0.1.0 的 443 配置升级按 [`deploy-docker.md`](deploy-docker.md) 第 10.3 节迁移（只改 `listen`，不要 `init --force`）。
- **服务端部署（原生 / systemd，仍默认 443/udp）**：见 [`deploy-systemd.md`](deploy-systemd.md)：`gamelink-server init ... --listen 0.0.0.0:443` → 安装 systemd 单元（`AmbientCapabilities=CAP_NET_BIND_SERVICE`）→ 防火墙只放行 UDP 端口 → `healthcheck`。D1 的修订未改变原生/systemd 默认路径。
- **客户端 CLI**：`gamelink-client --data-dir <目录> status|run|host add|host trust|host create|service add|invite new|member import|members list|member kick|room close|network rm ...`，完整命令、退出码与核心 Go API 见 [`development.md`](development.md) 第 5 节。
- **本地完整测试**：

```powershell
pwsh -NoProfile -File scripts/check.ps1
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v
```

### 3.3 验证结果（v0.1.1）

**各修复任务已实际执行并汇报的证据（Windows 11 开发机、Go 1.27.5、仓库脚本）**：

| 范围 | 实际执行结果 |
|---|---|
| D1 / 服务端 0.1.1（`t1`） | `gofmt -l cmd/gamelink-server server/deploy_test.go` 无输出；`scripts/go.ps1 vet ./cmd/gamelink-server/... ./server/...` exit 0；`scripts/go.ps1 test ./cmd/gamelink-server/... ./server/... -count=1` exit 0（`cmd/gamelink-server` ok、`server` ok；`TestDeployArtifactsContainHardeningDirectives -v` PASS）。默认构建 `version` → `gamelink-server 0.1.1 (protocol v1)`；`-X main.version=9.9.9-override` 覆盖有效；`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 -trimpath` 交叉构建成功。PyYAML 6.0.3 解析 compose 成功、Dockerfile/compose 加固与 8443 静态断言 22/22 通过。**未在真实 Docker 实跑**（本机无 Docker CLI）。 |
| D4 / 重连测试（`t2`） | `TestMemberHostOnlineNotStaleAfterStatefulRestart` `-count=20` → 20/20 PASS（60/60 子轮，约 99.9 s）；同类 `TestAutoReconnectAfterStatefulServerRestart` `-count=20` → 20/20 PASS（约 32.8 s）；`./client/... ./cmd/gamelink-client/... -count=1` 通过；`gofmt -l client` 无输出、`git diff --check` 干净。根因诊断：停机返回时成员仍可能在约 76–78 ms 内显示旧 online 状态（10 轮中 5 轮），等待两端进入重连后约 1.59 s 恢复，房主/成员 `Revision` 4→6、`member_id` 不变。**未运行 `-race`**（Windows 本机 `CGO_ENABLED=0`，`go: -race requires cgo`）。 |
| 桌面端 0.1.1（`t3`） | `pwsh -NoProfile -File desktop/scripts/check.ps1` exit 0（前端 6 个文件 50 项 vitest 通过、`tsc --noEmit`、`vite build`；Go `gofmt`/`vet`/`test` 通过）；`pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall` exit 0；`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 一致：15,242,752 字节、SHA-256 `a456476f…2bb748`；PE `VersionInfo`：`FileVersion=0.1.1`、`ProductVersion=0.1.1`、固定版本 `0.1.1.0`、`ProductName` 等不变。**未启动或截图真实 WebView2 窗口**。 |
| D2 / D3 测试修复（`t4`） | `gofmt -l` 两测试文件无输出；`scripts/go.ps1 vet ./tests/` exit 0；`scripts/go.ps1 test ./tests/ -run 'TestQA09\|TestQA10' -count=1 -v` exit 0 全 PASS（QA10 6/6 子测试、QA09 两项），`-count=2` 重复通过。按 `git ls-files` 复制 204 个已跟踪文件的无 `.git` 导出副本中：旧的 `git -C copy check-ignore` 复现 exit 128 `fatal: not a git repository`；修复后副本 QA10 exit 0 全 PASS（日志显示仅临时仓库验证），副本 QA09 也 PASS。`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c ./tests/` 交叉编译 exit 0（ELF64）、`go vet ./tests/`（Linux 交叉）exit 0。负向变异（仅临时副本）：ARG 回退 0.1.0、EXPOSE 回退 443/udp、compose 加回 `cap_add`、command 带 `--listen 0.0.0.0:443` 均按预期 FAIL。**D3 的非 Windows 分支只能在 Linux 运行，Windows 上未实际执行**。 |

**最终独立回归与集成（已执行，实测结果）**：

- 独立 QA 的 v0.1.1 最终回归（根 `scripts/check.ps1`、`tests -count=2 -shuffle=on`、D4 10 轮、桌面质量门与产物核对、无 `.git` 副本 QA09/QA10、敏感/部署静态审查）**结论 PASS**，记录于 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（Windows 可执行范围；真实 Linux 与 `-race` 边界见该节 §12.5）。
- 最终集成（版本一致性、根/桌面质量门复跑、D4 10 轮、无 `.git` 候选副本全量 `tests`、exe 大小/SHA-256/PE 资源核对、敏感/链接/版本一致性核对、提交到 `main`）由 `architect` 在 `t7` 执行并记录于 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)（含最终候选文件数、提交面与发布交接）；captain 已创建 annotated `v0.1.1` 标签，并生成、冻结 v0.1.1 源码归档与新版 `SHA256SUMS`（归档哈希见随附校验文件）。
- **真实 Linux 复测**（8443 默认路径 Docker B1–B8、`-race`、D3 Linux 分支、D4 多轮、systemd 抽检、外部主机 E）仍由外部测试机按 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md) 执行，结果由其报告交付；在此之前不得把 v0.1.1 的 Docker 8443 路径或 Linux 专属测试写成实机已通过。

## 4. 发布审计（v0.1.1 变更面）核对记录

### 4.1 发布文件

| 文件 | 状态 |
|---|---|
| [`LICENSE`](../LICENSE) | MIT License（Copyright (c) 2026 Game Link contributors）——未变 |
| [`SECURITY.md`](../SECURITY.md) | 支持版本（`0.1.x` / `main`）、GitHub 私密漏洞报告、范围内外、安全模型要点、处理流程——未变 |
| [`.gitignore`](../.gitignore) | 覆盖工具链、依赖、构建产物、真实配置/证书/密钥/日志；`desktop/build/` 打包资源可被跟踪——未变 |
| [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) | 四个作业结构未变：`go`（Linux gofmt/vet/test + `-trimpath` 默认 0.1.1 构建）、`race`（Linux `go test -race ./...`）、`desktop`（Windows 前端测试/构建 + 桌面 Go 检查 + `wails build -trimpath` + 上传未签名 CI 产物）、`docker`（`--build-arg VERSION=0.1.1` 仅构建镜像并运行 `version`，不推送；D1 修订）；顶层 `permissions: contents: read`。本地仅 YAML 解析/静态检查，**未在 GitHub 实跑** |
| [`docs/release.md`](release.md) / [`docs/release-v0.1.1.md`](release-v0.1.1.md) | 本文件（v0.1.1 发布清单与说明）与 v0.1.1 简版发布说明 |
| [`docs/release-v0.1.0.md`](release-v0.1.0.md) | v0.1.0 发布清单与说明原文（顶部加历史存档说明），与 [`docs/final-acceptance.md`](final-acceptance.md) 一并保留历史 |
| [`docs/server-retest-v0.1.1.md`](server-retest-v0.1.1.md) | v0.1.1 Linux 聚焦复测任务书（本次新增）；[`docs/server-test-agent-brief.md`](server-test-agent-brief.md) 顶部标注为 v0.1.0 历史任务书并指向新任务书 |
| 文档同步 | README（版本 0.1.1、新 exe 校验值、Docker 8443 默认与原生 443 区分、文档索引、验证边界）、`docs/deploy-docker.md`（8443/udp 全流程、D1 历史、移除 `cap_add`、防火墙/地址/健康检查/升级迁移/排障）、`docs/deploy-systemd.md`（服务端版本示例 0.1.1；默认 443 不变）、`docs/development.md`（CI 版本、树、exe 校验值、复测任务书与发布流程）、`docs/security.md`（capability 指导、Docker 8443 防火墙与风险示例）、`docs/faq.md`（Docker 8443 vs 原生 443、新 FAQ）、`docs/architecture.md`（部署形态注明 Docker 模板默认 8443） |

### 4.2 部署示例占位符与静态审查

- QA10 静态审查（`tests/deploy_review_test.go`）v0.1.1 对齐并通过：Dockerfile 2 阶段、最终阶段 `EXPOSE` 恰为 `[8443/udp]`、生效 `ARG VERSION` 恰为 `[0.1.1]`、生效指令不引用低端口 443、文档含 `init --listen 0.0.0.0:8443` 与 `127.0.0.1:8443`；compose YAML（PyYAML 解析）保留 `network_mode: host`、`user: "65532:65532"`、`read_only: true`、`cap_drop: [ALL]`、`no-new-privileges`、`tmpfs /tmp`、唯一卷 `./data:/var/lib/gamelink`、`command: ["run"]`、exec 健康检查，禁止 `cap_add` / `NET_BIND_SERVICE`，解析后的生效服务不含低端口 443 或 `--listen`；`deploy/data/.gitignore` 忽略语义在隔离临时 git 仓库验证；systemd 单元「原生 443 + `CAP_NET_BIND_SERVICE`」断言保持原样；`server.example.json` 可加载性、`Dockerfile.dockerignore` 白名单断言保持。
- `server/deploy_test.go` 同步断言：Dockerfile 含 `EXPOSE 8443/udp`、`ARG VERSION=0.1.1`、`init --listen 0.0.0.0:8443`；compose 含 `cap_drop:` 且不含 `cap_add` / `NET_BIND_SERVICE`；其余加固断言保留。
- 部署模板与新增/更新文档中无真实服务器地址、域名、密钥、证书、日志或个人路径；全部为占位符（`<YOUR_SERVER_IP>`、`relay.example.com`、`/var/lib/gamelink`、`65532` 等）。

## 5. 未实跑边界（如实披露）

以下项目**没有**在当前 Windows 开发环境中实际执行；相关文档均已标注，不得把它们当作已验证通过：

1. **v0.1.1 的真实 Linux Docker 8443 实机路径**：本机无 Docker/Podman CLI、WSL 无已安装发行版，未执行 `docker build`、`docker compose run ... init --listen 0.0.0.0:8443`、`docker compose up -d`、容器健康检查、`ss -lunp` 8443 监听、`docker inspect` 加固字段、优雅停止与 E2E。v0.1.1 的 8443 设计依据 v0.1.0 真实 Linux 测试暴露的 D1 失败结论；修订本身只通过静态断言、PyYAML 解析、Go 单元测试与 QA10 负向变异验证。**必须由外部 Linux 测试机按 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md) 的 B1–B8 实测确认**。首次部署请按 [`deploy-docker.md`](deploy-docker.md) 逐项验证。
2. **真实 Linux 下的整套 Go 测试与 `go test -race`**：Windows 开发机没有可用的 C 工具链（`CGO_ENABLED=0` 时 `-race` 报 `go: -race requires cgo`），未在本机运行竞态检测；v0.1.0 的 Linux 报告曾暴露 D4 类测试同步竞态，v0.1.1 已修复并在 Windows 上以 `-count=20` 多轮通过，但 Linux 上的 `-race` 与多轮复跑仍需测试机按复测任务书 A2/A4 执行。CI 的 `race` 作业已配置，未在 GitHub Actions 实跑。
3. **Linux 专属属主保留测试**：`server/init_owner_unix_test.go` 在 Windows 上不编译，v0.1.1 未改动相关实现；仅在 t4 做了 Linux 交叉编译/vet 与文件集检查，真实执行仍靠 Linux 复测（复测任务书 A5 建议回归）。
4. **D3 的非 Windows 分支**：`tests/repo_security_test.go` 的 Linux 断言（`file-test-fallback`、`secrets.json` 0600、`GLFILE1` 魔数、无 `secrets.dat`）无法在 Windows 实际运行，只做了 Linux 交叉编译、vet 与 `go list` 文件集核对；需测试机按复测任务书 A3 在 Linux 上实际通过。Windows 的 DPAPI 断言保持严格并已在 t4 实测通过。
5. **systemd 实机部署**：`deploy/gamelink-server.service` 在 v0.1.1 未改动，本机无 systemd；v0.1.1 复测任务书把 C 阶段列为抽检/按可选（需专用一次性测试机）。首次部署按 [`deploy-systemd.md`](deploy-systemd.md) 逐项验证。
6. **真实 WebView2 桌面窗口**：`dist/GameLink.exe`（v0.1.1）已重建并核对 PE 版本资源、大小与 SHA-256，真实 `server` 进程 + 真实 `client.Manager` 的 App 绑定级 Go 集成测试已在 v0.1.0 建立；但真实窗口启动、渲染与点击流程仍未完成自动化验证（未绕过 SmartScreen），需人工在有桌面交互的环境按 `desktop/README.md` 复核。`desktop/screenshots/mock-preview/` 是浏览器 TS Mock 预览，不是真实 exe 截图。
7. **GitHub Actions 实际运行**与**代码签名**：CI 仅在本地做 YAML/静态检查；`GameLink.exe` 未做 Authenticode 签名。
8. **外部主机可达性与防火墙**：Docker 8443/udp 从公网外机的可达性、其他端口不可达，取决于复测方是否具备第二台外网主机与防火墙控制权限；否则标 `NOT RUN`，不得宣称已验证。

## 6. 已知限制与缺陷状态

- **D1–D4**：D1 的部署模板/版本/断言与文档修复已完成，真实 Linux 8443 复测待外部测试机执行（上节第 1 条）；D2、D3、D4 为测试代码修复（无产品运行时改动），分别在 Windows 归档副本、Windows 分支、多轮重连测试上验证，Linux 分支待复测。最终 QA 结论以 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) 的 v0.1.1 章节为准。
- **v0.1.0 已修复缺陷保持**：F1（更正建房密钥后旧终态 `UNAUTHORIZED` 残留）、F2（无状态重启对账窗口内成员被误判邀请码被更换）与成员运行态 `host_online` 竞态在 v0.1.0 已修复并回归；v0.1.1 未改动 `client/` 运行时代码（仅 `client/statemode_regression_test.go`），协议与核心行为不变。
- **产品与设计限制**（完整列表见 [README「已知限制」](../README.md#已知限制) 与 [`security.md`](security.md) §7）：中继服务端可见明文中继内容（非 VPN/端到端加密）；单房主主体、无 2FA/多房主/成员加入审批/按成员服务 ACL；邀请码持有即凭证、过期不撤销既有成员；踢人只吊销设备、不重置邀请码，纯内存模式重启丢失墓碑，更换邀请码清空墓碑；UDP 不可靠（约 1160 字节以上分片，丢一片即整条丢弃）；仅 IPv4 回环映射；图形客户端仅 Windows；界面暂不提供关闭房间/删除网络/成员主动退出/编辑已有服务；桌面日志仅内存（≤500 条）；exe 未签名；无移动端、无自动更新器、无预编译 CLI 二进制。
- **v0.1.1 的 Docker 部署限制**：Docker 默认路径只监听高位 `8443/udp`，**不**默认提供 443/udp；对外 443 需要自行在宿主机做保留源 IP 的 UDP 重定向（未实现、未验证）或改用原生 systemd 默认 443。非 root 容器不能通过 `cap_add: [NET_BIND_SERVICE]` 绑定低端口（D1）。客户端、邀请码与防火墙都必须使用 8443；从 v0.1.0 升级需要迁移 `listen` 并重新生成邀请码。
- **客户端宽限语义**：`Options.InviteInvalidGrace`（默认 15 秒，显式负值禁用）只作用于已有历史成员身份在无状态服务端重启后的自动恢复回退路径，不改变首次导入/首次加入、`INVITE_EXPIRED`、`DEVICE_REVOKED`、被踢或房间关闭的即时语义；默认启用 `state_file` 的部署不受影响。详见 [`architecture.md`](architecture.md) §5.3 与 [`faq.md`](faq.md) D3。

## 7. 发布前检查表

| 检查项 | 结果 |
|---|---|
| 许可证（MIT）与版权行 | ✅ `LICENSE`（未变） |
| 安全策略与私密报告渠道 | ✅ `SECURITY.md`（GitHub 私密报告；无真实联系方式） |
| `.gitignore` 覆盖工具链、依赖、构建产物、真实配置/证书/密钥/日志 | ✅ 未变；v0.1.1 文档与测试新增文件均不落入需忽略的真实数据 |
| CI 工作流：Go 测试/vet、`-trimpath` 构建、Windows 桌面构建；Docker 构建带 `VERSION=0.1.1` | ✅ `.github/workflows/ci.yml`（D1 修订；本地仅 YAML/静态检查，未在 GitHub 实跑） |
| 服务端版本与桌面版本一致为 0.1.1 | ✅ `cmd/gamelink-server/main.go` 默认 `0.1.1`、Dockerfile `ARG VERSION=0.1.1`、CI `docker` 作业 `VERSION=0.1.1`；桌面 PE `0.1.1` / `0.1.1.0`、`wails.json`、`backend.go`、前端包版本与 Mock/夹具字面量均为 `0.1.1`；`gamelink-client` 保持 `1.0.0` |
| 部署示例占位符核对与静态审查 | ✅ QA10 / `server/deploy_test.go` / PyYAML 在 Windows 实际通过；**真实 Linux Docker 8443 待外部测试机复测**（第 5 节） |
| README/docs 与实际命令、路径、端口、产物一致 | ✅ 已按 v0.1.1 实际模板/版本更新：Docker 默认 8443/udp 无 `cap_add`、原生/systemd 仍默认 443；旧 exe 哈希仅作历史保留；历史 v0.1.0 文档存档并加注说明 |
| 独立 QA 最终回归（v0.1.1 最终代码） | ✅ `verify-v011` 已实际执行并追加到 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12：**PASS**（Windows 可执行范围）；t7 集成阶段在最终文档快照上复跑 QA09/QA10、根/桌面质量门与无 `.git` 副本测试，见 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md) |
| 敏感信息审计：无真实服务器 IP/域名、建房密钥、邀请码、证书/私钥、日志、本机用户名/绝对路径 | ✅ t4/t6/t7 的 QA09（Windows 分支）通过；t6 对 207 个候选文件扫描通过，t7 写入最终验收报告与文档同步后对最终候选（208 个文件）复跑 QA09 通过（计数与结论见最终验收报告 §9）；相对链接检查、`git diff --check` 干净 |
| 发布清单（源码、二进制位置、校验值、使用命令） | ✅ 本文第 2、3 节与 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)；exe 候选值 15,242,752 字节 / `a456476f…2bb748`（PE `0.1.1`/`0.1.1.0`），最终以 Release 附件 `SHA256SUMS` 为准 |
| 最终代码提交、`v0.1.1` 标签、源码归档（tar.gz/zip）与 `SHA256SUMS` | ✅ 最终集成改动与发布元数据已提交到 `main`（提交哈希见 `git log`）；captain 已创建 annotated `v0.1.1` 标签，在 `dist/` 生成并冻结 v0.1.1 源码归档（`tar.gz`/`zip`，包含本文、[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md) 与 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)）和 `SHA256SUMS`（含 `GameLink.exe`、`game-link-v0.1.1-source.zip`、`game-link-v0.1.1-source.tar.gz` 三行实际哈希）；旧 v0.1.0 归档已移出 `dist/`；推送与 GitHub Release 上传由维护者执行（仓库未配置远端） |

> 发布打包规则（本次已执行）：在最终 v0.1.1 提交上 `git archive` 生成源码包（顶层目录 `game-link-0.1.1/`，不含 `.git/`、`.tools/`、`node_modules/`、`desktop/build/bin/`、`desktop/frontend/dist/`、`dist/` 目录本身、日志、真实配置/证书/密钥/状态或 `.agent-teams/`）；把本次核对过 SHA-256 的 `dist/GameLink.exe` 作为 Release 附件单独上传，并附 `SHA256SUMS`。**不要**把归档哈希写进会被打进同一归档的文档后再期待其保持不变（自引用问题）：`docs/server-retest-v0.1.1.md` 因此不内嵌归档哈希，而是要求测试方以交付的 `SHA256SUMS` 校验。若最终提交后重新构建了 exe，请把新的实际大小与 SHA-256 同步到 `README.md`、`docs/development.md`、`desktop/README.md` 与本文件。
