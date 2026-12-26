# Game Link（鸽链）v0.1.1 最终集成验收报告

> **历史文档（v0.1.1 最终验收；v0.2.2 时更新链接，v0.2.3、v0.2.4 再更新）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本报告仅记录 v0.1.1 的验收结果，不适用于 v0.2.4。v0.2.3（已冻结并完成外部 Linux 复测）的发布说明、验收与任务书归档于 [`release-v0.2.3.md`](release-v0.2.3.md)、[`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)、[`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)；v0.2.2/v0.2.1/v0.2.0 对应文档为历史归档（[`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)、[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)）。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。
>
> **当时版本：v0.1.1（发布候选）**　**验收日期：2026-12-23（Asia/Shanghai）**　**任务：`t7 [release-integrate]`**（Timeline `tree-cf0e116a19f0d05a`）　**执行：`architect`（集成架构师）**
>
> **适用范围**：本报告只针对 **v0.1.1**。v0.1.0 的 t9 最终集成验收报告原文保留在 [`final-acceptance.md`](final-acceptance.md)（历史文档；其中 exe 哈希 `e7cef248…df90`、Docker 默认 `443/udp` + `cap_add`、测试计数等均为 v0.1.0 当时的事实，**不适用于 v0.1.1**）。v0.1.1 发布清单与验证边界见 [`release.md`](release.md) 与 [`release-v0.1.1.md`](release-v0.1.1.md)，Linux 实机复测任务书见 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)。
>
> **脱敏声明**：本报告仅使用仓库相对路径、占位符与回环/示例地址，不包含真实服务器、密钥、邀请码或本机绝对路径。文中出现的 `0.1.1.0` / `0.1.0.0` 是 Windows 版本资源固定版本号（不是 IPv4 地址），`127.0.0.1:8443` 为回环探针地址。
>
> **发布冻结注记（captain，2026-12-24）**：captain 已在本报告所在的最终发布提交上创建 annotated `v0.1.1` 标签，并在本地 `dist/` 生成、冻结 v0.1.1 源码归档（`game-link-v0.1.1-source.tar.gz` / `.zip`）与新版 `SHA256SUMS`（实际哈希见随附 `SHA256SUMS`，不内嵌进归档）。本报告第 2.4 节与第 7 节中关于“集成结束时 `dist/` 仍为 v0.1.0 旧归档 / 尚未创建标签、归档与新版校验文件”的表述是 **t7 交付时（冻结前）的历史快照**，不适用于冻结后的交付状态；当前交付状态以 git 标签 `v0.1.1`、[`docs/release.md`](release.md) 与 `dist/SHA256SUMS` 为准。仓库未配置远端，推送与 GitHub Release 上传仍由维护者执行；真实 Linux 复测仍待外部测试机执行，本文不宣称该部分已通过。

## 1. 结论

**最终集成结论：PASS（仅限 Windows 开发机可执行范围；v0.1.1 发布候选就绪，可交 captain 冻结、打标签与交付外部 Linux 测试机复测）。**

- D1–D4 修复均已落地并与任务证据一致；D2–D4 为**测试代码修复**，无客户端/服务端运行逻辑改动；服务端仅版本字符串与 Docker 默认部署模板变化，协议（`1`）、ALPN（`gamelink/1`）与客户端核心（`1.0.0`）未变。
- 独立 QA 最终复验（[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12）结论 **PASS**（Windows 可执行范围）。集成阶段独立复跑根 `scripts/check.ps1`、`desktop/scripts/check.ps1`、D4 两个重连测试各 10 轮、`TestQA09|TestQA10`、无 `.git` 候选副本全量 `tests`、版本/PE/YAML/链接一致性检查，均通过，未发现阻断性缺陷。
- 版本号一致指向 `0.1.1`：`gamelink-server version` 实测 `gamelink-server 0.1.1 (protocol v1)`；Dockerfile `ARG VERSION=0.1.1`、`EXPOSE 8443/udp`；CI `docker` 作业 `--build-arg VERSION=0.1.1`；桌面 PE `FileVersion=0.1.1`、`ProductVersion=0.1.1`、固定版本 `0.1.1.0`；桌面前端包 `0.1.1`。`gamelink-client` 保持 `1.0.0`。历史 v0.1.0 文档均加历史说明并保留，不与当前版本混淆。
- Windows 单 exe 候选经独立复核：`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节一致，**15,242,752 字节**，SHA-256 **`a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`**，PE 版本资源为 `0.1.1`（数值 `0.1.1.0`）；未签名。该哈希与 `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.1.1.md` 一致。
- 部署与文档一致：`docs/deploy-docker.md` 的默认 `8443/udp`、`init --listen 0.0.0.0:8443`、无 `cap_add`、`run`/`healthcheck` 共读 `server.json` 与模板及代码行为相符；原生/systemd 仍默认 `443/udp` 且单元未改；`docs/server-retest-v0.1.1.md` 的命令/测试名/日志断言与实现一致，按设计不内嵌归档哈希。
- **未在真实 Linux 实机执行的项目不得视为通过**：真实 Docker `8443/udp` 构建/启动/健康/E2E、Linux 专属测试、`go test -race`、真实 systemd、外部公网可达性仍待外部测试机复测（见第 6 节）；本报告不宣称这些项目已通过，也不宣称 v0.1.1 已正式发布。
- **交付边界**：集成阶段只提交代码/文档到 `main`，**未创建 `v0.1.1` 标签、未推送、未生成 v0.1.1 源码归档与新版 `SHA256SUMS`**。这些由 captain 在最终提交上冻结（见第 7 节）；冻结前根 `dist/` 中仍是 v0.1.0 的旧源码归档与旧 `SHA256SUMS`，**不得对外当作 v0.1.1 校验文件**。

## 2. 提交、变更面与交付物

### 2.1 最终集成提交

| 项 | 内容 |
|---|---|
| 集成分支 | `main`（仓库未配置远端） |
| 基线提交 | `9ca29f0`（v0.1.0 发布收尾与历史测试任务书；既有标签 `v0.1.0` 保持不变） |
| 最终集成提交 | 本报告所在的 `main` 提交（即基线之后的下一次提交；哈希见 `git log -1` 与 captain 收到的集成报告）。本报告无法内嵌自身所在提交的哈希，避免自引用 |
| 工作区 | 提交后 `git status --short` 为空（干净）；被忽略的 `dist/`、`.tools/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/` 不入库 |
| 标签/推送 | **未创建 `v0.1.1` 标签、未推送**；由 captain 在最终提交上创建标签，推送与 Release 上传由维护者执行 |
| 候选文件数 | **208** 个（`git ls-files -co --exclude-standard`；204 个已跟踪文件 + 4 个新增文档：`release-v0.1.0.md`、`release-v0.1.1.md`、`server-retest-v0.1.1.md`、`final-acceptance-v0.1.1.md`） |
| 相对基线变更面 | **31 个文件**（27 个已跟踪文件修改 + 4 个新增文档）；均为 D1–D4 修复、桌面 0.1.1 版本升级、对应测试/文档/QA 报告与最终集成文档，无其他实现改动 |

### 2.2 变更清单（相对 `9ca29f0`）

| 范围 | 文件 | 摘要 |
|---|---|---|
| D1 Docker 默认部署与服务端版本 | `deploy/Dockerfile`、`deploy/docker-compose.yml`、`cmd/gamelink-server/main.go`、`.github/workflows/ci.yml`、`server/deploy_test.go` | `EXPOSE 8443/udp`、`ARG VERSION=0.1.1`；compose 删除 `cap_add`/`NET_BIND_SERVICE`，文档化 `init --listen 0.0.0.0:8443`，保留 host/非 root/只读/`cap_drop: [ALL]`/tmpfs/单卷/exec healthcheck；服务端默认版本 `0.1.1`；CI docker 版本 `0.1.1`；服务端断言同步 |
| D2 部署静态审查可移植性（测试） | `tests/deploy_review_test.go` | 忽略语义改在隔离临时 git 仓库验证；无 `.git` 源码树仅跳过额外工作树复核；同步 D1 的 8443/无 `cap_add` 断言与负向防回退 |
| D3 运行产物审查平台化（测试） | `tests/repo_security_test.go` | Windows 严格 DPAPI `secrets.dat`；非 Windows 验证测试专用回退 `secrets.json`（`file-test-fallback`、0600、`GLFILE1` 魔数、无 `secrets.dat`）；其它文件仍禁明文；`0.1.1.0` 作为版本号特例放行 |
| D4 重连测试同步竞态（测试） | `client/statemode_regression_test.go` | 新增 `waitLeftOldSessionAfterShutdown`；先观察两端离开旧在线会话再重启；恢复断言保留原 `member_id` 等并新增 `Revision` 严格大于停机前及房主在线校验 |
| 桌面端 0.1.1 | `desktop/wails.json`、`desktop/build/windows/info.json`、`desktop/backend.go`、`desktop/frontend/package.json`、`desktop/frontend/package-lock.json`、`desktop/frontend/src/api/mock/bridge.ts`、`desktop/frontend/src/test/live-ui.test.tsx`、`desktop/README.md` | 版本资源与前端/夹具字面量升至 `0.1.1`（固定版本 `0.1.1.0`），未改依赖版本与运行时逻辑；重建单 exe 并更新 README 校验值（旧 v0.1.0 哈希保留为历史） |
| 文档 | `README.md`、`docs/architecture.md`、`docs/deploy-docker.md`、`docs/deploy-systemd.md`、`docs/development.md`、`docs/faq.md`、`docs/final-acceptance.md`（历史标注）、`docs/release.md`、`docs/security.md`、`docs/server-test-agent-brief.md`（历史标注）、新增 `docs/release-v0.1.0.md`、`docs/release-v0.1.1.md`、`docs/server-retest-v0.1.1.md` | v0.1.1 默认 8443/原生 443 区分、迁移、产物校验值、验证边界、历史归档与复测任务书；t7 追加状态同步与本报告链接 |
| QA 报告 | `tests/QA-REPORT.md` | 仅由 `qa` 在 §12 追加 v0.1.1 独立复验记录（append-only；未改 §1–§11 结论） |
| 最终集成 | `docs/final-acceptance-v0.1.1.md`（本报告）及上述文档中的状态同步 | 仅文档；t7 未改动任何实现、模板、测试代码或 QA 报告结论 |

**未改动（`git diff 9ca29f0 -- <路径>` 为空）**：`pkg/*`、`scripts/*`、`go.mod`、`go.sum`、`docs/protocol.md`、`deploy/gamelink-server.service`、`deploy/server.example.json`、`deploy/Dockerfile.dockerignore`、`deploy/data/.gitignore`、`LICENSE`、`SECURITY.md`；`server/*.go` 运行时逻辑、`client/*.go` 运行时逻辑、`cmd/gamelink-client/*`、`desktop/live_backend.go` 等运行时文件均未变。服务端唯一 Go 运行时文件变更是 `cmd/gamelink-server/main.go` 的版本默认值字符串 `0.1.0 → 0.1.1`。

### 2.3 最终 Windows 客户端候选产物（发布资产，不在 git 内）

| 项 | v0.1.1 实测值 |
|---|---|
| 路径 | 仓库根 `dist/GameLink.exe`；Wails 原始输出 `desktop/build/bin/GameLink.exe`（两者字节一致） |
| 大小 | **15,242,752 字节**（约 14.54 MiB；与 v0.1.0 最终产物字节数相同但哈希不同） |
| SHA-256 | **`a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`** |
| 构建来源 | 桌面工程师（`t3`）在版本资源升级后以 `pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall` 重建（Wails v2.17.4、Go 1.27.5、`-trimpath`、production/windows-amd64）；本文件 mtime 为 2026-12-23 23:08:55 |
| PE 版本资源（t7 独立复核） | `FileVersion=0.1.1`、`ProductVersion=0.1.1`、数值版本 `0.1.1.0`（File/Product 均为 0.1.1.0）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、`InternalName=GameLink`、`OriginalFilename=GameLink.exe`、`LegalCopyright=Copyright © 2026 Game Link contributors` |
| 签名 | **未签名**（`Get-AuthenticodeSignature` 为 `NotSigned`）；首次运行可能触发 SmartScreen，公开发布前建议签名并同步校验值 |
| 是否在 t7 重新构建 | **否**。桌面端源码/版本资源自 `t3` 重建后未再改动；`t6` 与 `t7` 两次独立核对 `dist` 与 `desktop/build/bin` 字节一致、大小/SHA-256/PE 资源均为 v0.1.1；当前源码的桌面质量门（前端 typecheck/vitest/生产构建 + 桌面 Go）在 t7 复跑通过。Wails/Go 桌面构建并非跨环境逐字节可复现，无源码变化时保留已核对产物作为候选（若后续重建得到不同哈希，按下方注记同步文档与校验值） |
| 历史哈希（勿混淆） | v0.1.0 最终产物同为 15,242,752 字节、SHA-256 `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`，仅作历史记录，**不是** v0.1.1 校验值；更早历史值见 [`release-v0.1.0.md`](release-v0.1.0.md) |

> 若 captain 或维护者在集成提交之后重新构建 exe 并得到不同哈希，必须把新的实际大小/SHA-256 同步到 `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.1.1.md` 与 `SHA256SUMS`；否则以本报告候选值为准。

### 2.4 根 `dist/` 当前状态（发布冻结前必读）

`dist/` 被 `.gitignore` 忽略，不随 git 提交。集成结束时其中的状态为：

| `dist/` 文件 | 当前状态 | 说明 |
|---|---|---|
| `GameLink.exe` | **v0.1.1 候选**：15,242,752 字节 / `a456476f…2bb748` | 与 `desktop/build/bin/GameLink.exe` 一致 |
| `game-link-v0.1.0-source.zip`、`game-link-v0.1.0-source.tar.gz` | **旧 v0.1.0 归档** | 不是 v0.1.1 源码，不得交付给复测方 |
| `SHA256SUMS` | **旧 v0.1.0 内容**（`GameLink.exe` 旧哈希 `e7cef248…df90` + 两个 v0.1.0 归档哈希） | **不得**作为 v0.1.1 校验依据；必须在冻结时由 captain 重新生成/替换 |

**v0.1.1 的源码归档（tar.gz/zip）与包含最终哈希的 `SHA256SUMS` 尚未生成**，由 captain 在最终提交上生成并交付（见第 7 节）。

## 3. 实际执行的验证命令与结果

环境：Windows 11 开发机（x64）、PowerShell 7、仓库隔离工具链 `go1.27.5 windows/amd64`、Node/npm 依赖已就绪、Python 3.14.7 + PyYAML 6.0.3、git 2.56；本机**没有** Docker CLI、WSL 已安装发行版、gcc/C 工具链或 systemd。以下命令均由 `architect`（t7）实际执行，时间戳为 2026-12-23（Asia/Shanghai）。

### 3.1 文档定稿前基线复跑

| # | 命令 | 实际结果 |
|---|---|---|
| 1 | `pwsh -NoProfile -File scripts/check.ps1`（根质量门） | **exit 0**，37.065 s：`[ok] gofmt`、`[ok] go vet`；`client` ok 26.630 s、`cmd/gamelink-client` ok 0.435 s、`cmd/gamelink-server` ok 0.674 s、`pkg/config` ok 0.099 s、`pkg/{invite,protocol,transport,zbase32}` ok（缓存）、`server` ok 17.946 s、`tests` ok 24.972 s；`[ok] go test`、`[ok] go build` |
| 2 | `pwsh -NoProfile -File desktop/scripts/check.ps1`（桌面质量门） | **exit 0**，20.059 s：`tsc --noEmit` 通过；vitest **6 个文件 / 50 项全通过**（含 `live-ui.test.tsx` 2 项）；`vite build` 成功（2276 modules，729 ms）；桌面 Go `gofmt`/`vet`/`test` 通过（check 内 test 缓存命中） |
| 3 | 桌面 Go 无缓存独立测试：`go test ./... -count=1 -v`（`desktop/` 内，隔离工具链） | **exit 0**，`ok github.com/game-link/game-link/desktop 1.185 s`，5/5 顶层测试 PASS |
| 4 | D4 合并回归：`pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run 'TestMemberHostOnlineNotStaleAfterStatefulRestart\|TestAutoReconnectAfterStatefulServerRestart' -count=10 -v` | **exit 0**，69.813 s；`TestAutoReconnectAfterStatefulServerRestart` **10/10 PASS**；`TestMemberHostOnlineNotStaleAfterStatefulRestart` **10/10 PASS**；顶层 FAIL **0**；`ok client 68.053 s` |
| 5 | D4 子轮计数复核：`scripts/go.ps1 test ./client/ -run 'TestMemberHostOnlineNotStaleAfterStatefulRestart' -count=10 -v` | **exit 0**，51.207 s；顶层 **10/10 PASS**，子轮 `round-*` **30/30 PASS**，FAIL **0**；`ok client 49.947 s` |
| 6 | 版本实测：`scripts/go.ps1 run ./cmd/gamelink-server version`；`... ./cmd/gamelink-client version` | 均 **exit 0**：`gamelink-server 0.1.1 (protocol v1)`；`gamelink-client 1.0.0 (协议版本 1)` |
| 7 | Linux 交叉构建：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.1.1" -o <仓库内忽略临时目录>/gamelink-server-linux-amd64 ./cmd/gamelink-server` | **exit 0**；产物 8,044,704 字节，SHA-256 `38eb248fafe95432140f9c55f3b46bd7475230abe3ba94073f0ab1f923f4192c`；`go version -m` 确认 `go1.27.5`、`-trimpath=true`、`CGO_ENABLED=0`、`GOARCH=amd64`。**仅编译，未在 Linux 执行**（临时产物已清理） |
| 8 | Linux 静态检查：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 scripts/go.ps1 vet ./...`；同环境 `scripts/go.ps1 test -c -o <临时>/tests-linux-amd64.test ./tests/` | 均 **exit 0**；测试二进制 14,835,679 字节，ELF magic `7F454C46`；仅证明可编译/通过 vet，**未在 Linux 运行**（临时产物已清理） |
| 9 | 产物核对：`Get-FileHash` / `Get-Item` / `[System.Diagnostics.FileVersionInfo]::GetVersionInfo` / `Get-AuthenticodeSignature` 对 `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` | 两者均 15,242,752 字节、SHA-256 `a456476f…2bb748`、字节一致；PE 字段见 §2.3；`NotSigned` |
| 10 | 配置解析（PyYAML 6.0.3）：`yaml.safe_load` 读取 `.github/workflows/ci.yml` 与 `deploy/docker-compose.yml` | CI 解析成功，作业为 `desktop`、`docker`、`go`、`race`；compose 解析成功，单服务 `gamelink-server`、`cap_drop=['ALL']`、无 `cap_add`、`network_mode=host`、`user=65532:65532`、`read_only=True`、`command=['run']` |
| 11 | 共享/未改动范围核对：`git diff --stat 9ca29f0 -- pkg scripts go.mod go.sum docs/protocol.md deploy/gamelink-server.service deploy/server.example.json deploy/Dockerfile.dockerignore deploy/data/.gitignore SECURITY.md LICENSE` | **空输出（exit 0）**；systemd 单元仍含 `0.0.0.0:443` 与 `AmbientCapabilities=CAP_NET_BIND_SERVICE` |
| 12 | 文档链接检查（自写脚本：`README.md` + `docs/*.md` 的相对链接，剔除围栏/行内代码后解析） | 最终快照：15 个文档文件、320 个相对链接、失效 **0**（详见 §9）；`docs/protocol.md` 中 `protocol.DataAs[T](resp)` 为代码调用示例，不是 Markdown 链接 |

### 3.2 最终文档快照上的收尾复跑（写入本报告与文档状态同步后）

| # | 命令/检查 | 实际结果 |
|---|---|---|
| F1 | `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**，36.754 s（`[ok] gofmt`、`vet`、`test`、`build`；详见 §9） |
| F2 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **exit 0**，22.054 s（tsc 通过、vitest 6 文件 50/50、vite build 2276 modules、Go 检查通过；详见 §9） |
| F3 | `scripts/go.ps1 test ./tests/ -run 'TestQA09\|TestQA10' -count=1 -v`（工作区） | **exit 0**，4.797 s；QA09 两项 PASS、QA10 6/6 子测试 PASS；`candidates=208 textScanned=198 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=34` |
| F4 | 无 `.git` 候选副本（208 个文件）内运行 `TestQA09\|TestQA10 -v` 与全量 `tests` | QA **exit 0**（8.532 s）、全量 **exit 0**（26.465 s，28 个顶层测试全通过）；旧式 git 探测在副本中复现 exit 128；详见 §9 |
| F5 | 文档链接检查、`git diff --check`、`git status --short` | 15 个文件 / 320 个相对链接 / 失效 0；`git diff --check` 无输出（exit 0）；提交后工作区干净（详见 §9 与交付报告） |

**收尾复跑记录**：完整实测输出见本报告末尾 §9。

### 3.3 QA09/QA10 敏感与部署静态审查结论

- `TestQA09_RepositoryHygieneAndSecretScan` 扫描 `git ls-files -co --exclude-standard` 的最终候选文件：无真实格式建房密钥、DPAPI 密文、私钥 PEM、真实邀请码（仅允许的合成测试/文档向量命中）、真实公网 IPv4、本机路径/用户名标记；无禁用扩展名/运行态 JSON 被跟踪；8 个 PNG/ICO 二进制无本机路径或密钥标记。最终计数见 §9 收尾复跑记录（与 `tests/QA-REPORT.md` §12 的 207 文件快照相比，集成阶段仅新增本报告，候选为 208 个）。
- `TestQA09_RuntimeArtifactsContainNoKeys`（Windows 分支）：房主与成员数据目录均为 `backend=dpapi`、`secret store=secrets.dat`，`GLDPAPI1` 前缀、长度符合断言、无任何明文密钥/邀请码/载荷；仓库根未产生运行期密钥文件。
- `TestQA10_DeployManifestsStaticReview`（PyYAML 实际解析）：Dockerfile 两阶段、最终阶段 `EXPOSE` 恰为 `[8443/udp]`、`ARG VERSION` 默认值恰为 `[0.1.1]`、生效指令无低端口 443；compose 保留全部加固且全文/解析结构均无 `cap_add`/`NET_BIND_SERVICE`，生效指令无 `--listen`/低端口 443；`deploy/data/.gitignore` 忽略语义在隔离临时 git 仓库中用真实 `git check-ignore` 验证（6 个应忽略路径、`!.gitignore` 例外不忽略、不误伤 `deploy/Dockerfile`）；systemd 单元断言（原生 443 + `CAP_NET_BIND_SERVICE`）保持原样；示例配置占位密钥被拒绝。无 `.git` 副本中仅跳过额外工作树复核并按设计记录日志。**以上仅为静态与 PyYAML 解析结论，不代表容器已构建/启动。**

## 4. D1–D4 最终状态

| 缺陷 | 修复落点与性质 | 本轮（t7）核对/复验证据 | 最终状态与未验证边界 |
|---|---|---|---|
| **D1** Docker 默认 443 在非 root + host 网络下无法绑定 | 部署模板/版本：`deploy/Dockerfile`、`deploy/docker-compose.yml`、`cmd/gamelink-server/main.go`、`.github/workflows/ci.yml`、`server/deploy_test.go`、`tests/deploy_review_test.go` | QA10 静态断言全 PASS（PyYAML 解析）；PyYAML 独立解析核对 compose 字段；`gamelink-server version` 默认 `0.1.1`；`server`/`cmd/gamelink-server` 随根质量门通过；Linux `amd64` 交叉构建 exit 0；文档与模板逐项核对一致 | **PASS（静态/构建/本机范围）**；真实 Linux Docker `8443/udp` 的 B1–B8（构建、非 root 启动、`healthy`、`ss`、`CapAdd` 为空、E2E、优雅停止、恢复、清理）**NOT RUN**，须外部 Linux 测试机按复测任务书实测，当前不得宣称已通过 |
| **D2** QA10 在无 `.git` 源码归档中 `git check-ignore` 误报 | 仅测试：`tests/deploy_review_test.go` | 工作区 QA09/QA10 PASS（临时仓库 + 真实工作树复核）；无 `.git` 候选副本 QA09/QA10 PASS（仅临时仓库日志，无 `not a git repository`）；候选副本全量 `tests` 通过；t4 负向变异证明断言非空转 | **PASS（Windows 工作区与无 `.git` 副本均实测）**；Linux 上待随 A1/A3 复测确认（同一测试逻辑，预期一致） |
| **D3** QA09 非 Windows 测试专用 `secrets.json` 被误报明文泄漏 | 仅测试：`tests/repo_security_test.go` | Windows 分支实测 PASS（host/member 均 DPAPI `secrets.dat`，无明文）；Linux 交叉 `vet` 与测试二进制交叉编译通过，源码分支按 `runtime.GOOS`/`SecretStoreName()` 断言 | **PASS（Windows 分支）**；Linux 运行分支（`file-test-fallback`、`secrets.json` 0600、`GLFILE1`、无 `secrets.dat`）**NOT RUN**，须按任务书 A3/A2 在 Linux 实测 |
| **D4** 重连回归测试旧状态同步竞态 | 仅测试：`client/statemode_regression_test.go`（产品重连逻辑未改） | 合并 `-count=10 -v`：Auto 10/10、Member 10/10、0 FAIL（69.813 s）；Member 单测 `-count=10 -v`：顶层 10/10、子轮 30/30、0 FAIL（51.207 s）；根质量门 `client` 包全量通过 | **PASS（Windows 10 轮）**；Linux 上 `-count=20` 与 `-race` 下多轮稳定性 **NOT RUN**，须按任务书 A4/A2 实测 |

## 5. 版本与文档一致性核对

| 核对项 | 实际值/位置 | 结论 |
|---|---|---|
| 服务端默认版本 | `cmd/gamelink-server/main.go` `var version = "0.1.1"`；`version` 实测 `gamelink-server 0.1.1 (protocol v1)`；仍支持 `-ldflags -X main.version` 覆盖（t1 实测 `9.9.9-override` 有效） | 一致 |
| Docker 镜像版本与端口 | `deploy/Dockerfile` `ARG VERSION=0.1.1`、`EXPOSE 8443/udp`、`HEALTHCHECK` exec 调用 `healthcheck`；`.github/workflows/ci.yml` docker 作业 `--build-arg VERSION=0.1.1`（Go 作业不带 `-X` 时默认即 `0.1.1`） | 一致 |
| Docker 默认部署流程 | compose 文档化 `docker compose run --rm gamelink-server init --listen 0.0.0.0:8443`、`127.0.0.1:8443`；生效 `command: ["run"]`；`cap_drop: [ALL]`、无 `cap_add`/`NET_BIND_SERVICE`；`deriveProbeAddr`/`healthcheck` 由配置 `listen` 推导 `127.0.0.1:8443`（`cmd/gamelink-server/main.go` 与 `main_test.go` 覆盖 `0.0.0.0:8443 → 127.0.0.1:8443`） | 一致；`docs/deploy-docker.md` 的默认 8443/udp、防火墙 8443、迁移 10.3 与模板/代码相符 |
| 原生/systemd 路径 | `deploy/gamelink-server.service` 未改动（仍 `0.0.0.0:443` + `CAP_NET_BIND_SERVICE` ambient）；二进制 `init` 默认仍 `0.0.0.0:443`；`docs/deploy-systemd.md` 示例版本更新为 `0.1.1` 并注明与 Docker 默认值区别 | 一致；未实机验证 |
| 桌面端版本 | `wails.json` `productVersion=0.1.1`；`desktop/build/windows/info.json` 固定 `file_version/product_version=0.1.1.0`、`FileVersion/ProductVersion=0.1.1`；`desktop/backend.go` `appVersion="0.1.1"`；`package.json` 与 `package-lock.json` 根版本 `0.1.1`（依赖版本未改）；Mock 适配器默认 about 与 `live-ui` 夹具字面量 `0.1.1`；PE 版本资源实测 `0.1.1/0.1.1.0` | 一致 |
| 客户端核心与协议 | `gamelink-client 1.0.0 (协议版本 1)`；`ProtocolVersion=1`、ALPN `gamelink/1`；`client/` 运行时零改动 | 一致（不随服务端发布版本改变） |
| 根文档/发布文档 | `README.md` 发布版本 `0.1.1`、新 exe 校验值、Docker 8443/原生 443 区分、文档索引含本报告；`docs/release.md`/`docs/release-v0.1.1.md` 描述当前 v0.1.1；`docs/development.md`、`architecture.md`、`faq.md`、`security.md`、`deploy-docker.md`、`deploy-systemd.md` 已同步 | 一致 |
| 历史记录不混淆 | `docs/release-v0.1.0.md`、`docs/final-acceptance.md`、`docs/server-test-agent-brief.md` 顶部均有 v0.1.0 历史说明并指向当前文档；旧 exe 哈希 `e7cef248…df90` 仅作历史；旧 Docker 443 + `cap_add` 仅作 D1 历史/迁移说明；既有 `v0.1.0` 标签未改 | 一致 |
| Linux 复测任务书 | `docs/server-retest-v0.1.1.md`：A0–A5 的命令/测试名（`TestQA09*`、`TestInit\|TestPreserveOwner`、两个 D4 测试名）、B1–B8 的 8443 流程与 `docker inspect` 字段、C1–C6 原生 443、E1–E3 外部可达性均与实现/模板一致；不内嵌归档或 exe 哈希，以随附 `SHA256SUMS` 校验；附录标注为编写时快照并指向最终结果 | 一致；真实执行结果待测试机交回 |
| 敏感信息 | QA09 最终扫描通过；本报告及新文档未引入真实地址/密钥/邀请码/本机路径 | 一致 |

## 6. 仍待外部 Linux 测试机复测的边界与遗留风险（未实跑，不宣称通过）

以下项目**未**在当前 Windows 开发环境执行；在拿到外部测试报告之前不得写成已通过（与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12.5、[`docs/release.md`](release.md) §5 一致）：

1. **v0.1.1 默认 Docker `8443/udp` 实机全流程（最高优先级残留风险）**：本机无 Docker CLI/WSL 发行版，未执行 `docker build`/`docker compose build`、`docker compose run --rm gamelink-server init --listen 0.0.0.0:8443`、`docker compose up -d`、容器 `healthy`、`healthcheck`、`ss -lunp` 仅见 UDP 8443、`docker inspect`（`CapAdd` 为空、`CapDrop=[ALL]`、非 root、只读、host 网络）、`127.0.0.1:8443` 的真实 TCP+UDP E2E、`docker compose stop` 退出码 0 与状态落盘/恢复、泄漏检查与清理（任务书 B1–B8）。D1 修复的正确性目前仅由静态断言、PyYAML 解析、Go 测试与 Linux 交叉构建支持；**必须由真实 Linux 测试机验证后才可宣称默认部署可用**。若 `8443/udp` 被占用或测试机条件不足，按任务书标 `BLOCKED`/`NOT RUN`，不得以 443 变通冒充默认路径通过。
2. **Linux 专属测试与 `go test -race`**：`server/init_owner_unix_test.go`（root/普通用户/`fchown` 失败分支）在 Windows 不编译、未执行；`go test -race` 因本机无 CGO/GCC 不可运行（探测报 `go: -race requires cgo`）；D3 的 Linux `file-test-fallback` 分支与 D4 在 Linux/`-race` 下的多轮稳定性同样未在 Linux 运行。仅完成 `GOOS=linux` 的 `vet`、测试二进制交叉编译与源码/文件集核对。需按任务书 A1–A5 在 Linux 复测。
3. **systemd 原生 443 路径**：`deploy/gamelink-server.service` 在 v0.1.1 未改动，但本机无 systemd，未实跑 `systemctl start`、ambient capability 绑定 443、健康检查、优雅停机与外部可达性；任务书 C 阶段为抽检/按可选，结果如实报告。
4. **外部公网可达性与防火墙**：Docker 默认 UDP 8443 从第二台外网主机可达、其他端口不可达、UFW/云安全组规则，以及可选“宿主层 UDP 重定向对外 443 且保留源 IP”方案（**非默认、v0.1.1 未实现未验证**），均 **NOT RUN**；需任务书 E 阶段条件执行，未执行不得宣称公网验证通过。
5. **v0.1.0 → v0.1.1 Docker 升级迁移**：`docs/deploy-docker.md` §10.3 的迁移流程（停服务、仅改 `server.json` 的 `listen` 为 `0.0.0.0:8443` 并保持属主 `65532`、不要 `init --force`、防火墙/客户端/邀请码改用 8443）基于配置读取与 `healthcheck` 推导逻辑编写，**未在任何真实 Docker 主机上实际演练**（尤其旧卷文件属主与服务重启后的指纹/状态延续）；首次升级请先在测试机按该节演练，待外部复测或维护者实机确认。
6. **真实 WebView2 桌面窗口**：`dist/GameLink.exe`（v0.1.1 候选）已核对构建来源、PE 版本资源、大小与 SHA-256；`desktop/live_backend_test.go` 的真实 server + client App 绑定集成测试 5 项通过；但真实窗口启动、渲染、人工点击流程未自动化验证（未绕过 SmartScreen），`desktop/screenshots/mock-preview/` 为浏览器 TS Mock 预览而非真实运行截图。需人工在 Windows 10/11 桌面复核。exe 未签名，公开发布前建议 Authenticode 签名并更新校验值。
7. **GitHub Actions 实跑**：工作流仅本地 YAML 解析与静态检查通过；Linux `go`/`race`/`docker` 与 Windows `desktop` 作业的首次真实结果以推送后的 Actions 页面为准，未在本次集成中运行。
8. **构建可复现性**：Wails/Go 桌面构建不是跨环境逐字节可复现；本报告候选哈希来自 t3 构建并经 t6/t7 复核一致。任何重新构建都可能改变哈希，必须同步文档与 `SHA256SUMS`。CLI 不随仓库分发预编译二进制；Release 附件只需上传 exe、v0.1.1 源码归档与 `SHA256SUMS`。

产品与设计限制未变（完整清单见 [README「已知限制」](../README.md#已知限制)、[`docs/security.md`](security.md)、[`docs/release.md`](release.md) §6）：中继服务端可见明文中继内容（非 VPN/端到端加密）；单房主主体、无 2FA/多房主/加入审批/按成员 ACL；邀请码持有即凭证、过期不撤销既有成员；踢人只吊销设备、不重置邀请码；UDP 不可靠、大包分片丢片即丢弃；仅 IPv4 回环映射；图形客户端仅 Windows 且未签名；Docker 默认仅 `8443/udp` 不默认提供 443；非 Windows `secrets.json` 仅为测试回退。

## 7. 发布交接清单（captain 负责）

1. **确认最终提交与工作区**：以 `main` 上包含本报告的最终集成提交为发布候选（`git status` 应干净；候选 208 个文件）；核对最终提交哈希并写入交付说明/随附附件。
2. **生成 v0.1.1 源码归档**：从该最终提交用 `git archive` 生成 `game-link-v0.1.1-source.tar.gz` 与 `game-link-v0.1.1-source.zip`，顶层目录 `game-link-v0.1.1/`，**不含 `.git/`**、`.tools/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/frontend/wailsjs/`、`desktop/build/bin/`、`dist/`、`.agent-teams/`、日志、真实配置/证书/密钥/状态。归档应包含本报告与 `docs/server-retest-v0.1.1.md`、`tests/QA-REPORT.md`、全部修复。
3. **生成并替换 `dist/SHA256SUMS`**：以最终产物实际值生成，至少包含三行：`a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748  GameLink.exe`、两个 v0.1.1 源码归档的实际 SHA-256（文件名 `game-link-v0.1.1-source.zip` / `.tar.gz`）。**当前根 `dist/` 中仍是 v0.1.0 归档与旧 `SHA256SUMS`，必须先移除/替换旧文件或移到历史目录，避免新旧混淆**；`SHA256SUMS` 不得写入会被打进同一归档的源码内（避免自引用）。
4. **复测任务书附件**：把 v0.1.1 两个源码归档、`SHA256SUMS`、最终提交哈希、exe 的大小/SHA-256 与候选/最终状态作为交付附件交给 Linux 测试方。`docs/server-retest-v0.1.1.md` 按设计不内嵌归档哈希，以随附 `SHA256SUMS` 为准（归档哈希无法写进归档内文档后再保持不变）；若希望任务书正文出现哈希，只能作为独立附件/交付说明的侧车文件，不要为嵌入哈希而改动归档内文件后继续沿用旧哈希。
5. **标签与推送**：在最终提交上创建 annotated（或团队约定的）`v0.1.1` 标签；仓库未配置远端，推送标签/分支、上传 GitHub Release 附件由维护者执行（`GameLink.exe` 单独作为 Release 资产，不进 git）。保留既有 `v0.1.0` 标签与历史记录不动。
6. **若重新构建 exe**：使用最终提交的干净工作区执行 `desktop/scripts/build.ps1`，把实际大小/SHA-256/PE 版本资源核对结果同步到 `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.1.1.md` 与本报告候选值注记，并重生成 `SHA256SUMS`；随后复跑 `TestQA09|TestQA10`（QA09 会扫描文档中的 IPv4/敏感模式）并提交。
7. **交付与验收**：将归档 + `SHA256SUMS` 交付外部 Linux 测试机，按任务书阶段 A（A0–A4，A5 建议）与 B（B1–B8）执行；C/E 如实标注。在其报告交回并确认 A0–A4、B1–B8 全部 PASS 之前，发布说明与对外回复中不得写“Linux 实机已验证/D1 默认部署已确认可用”。

## 8. 验收对照表（t7 任务要求）

| 任务要求 | 完成情况与证据 |
|---|---|
| 核对全部 v0.1.1 变更并做最终集成 | §2 变更面（31 文件/4 新增、208 候选）；`git diff 9ca29f0` 核对；未改动共享/协议/systemd；t7 未改实现/模板/测试，只写集成文档并同步状态 |
| 检查 D1–D4 修复 | §4 状态表；QA10 静态断言、D2 无 `.git` 副本、D3 Windows DPAPI、D4 10 轮实测；无产品运行时逻辑意外改动 |
| 版本号一致性 | §5：server 默认 `0.1.1` 实测、Dockerfile ARG/CI `0.1.1`、桌面 PE/package/wails/backend `0.1.1`、根 README/docs 指向 `0.1.1`、历史 v0.1.0 保留标注 |
| docs/deploy-docker 与 deploy 实际配置一致 | §5；逐项核对 8443/无 `cap_add`/init `--listen`/healthcheck 推导/原生 443；PyYAML 解析与源码 `deriveProbeAddr` 佐证 |
| docs/server-retest-v0.1.1.md 与实际相符 | §5；命令/测试名/日志/端口与代码一致，不内嵌归档哈希，SHA256SUMS 附件规则明确 |
| 复跑根 `scripts/check.ps1` 与 `desktop/scripts/check.ps1` | §3.1 #1–#3 实际 exit 0；最终文档快照复跑见 §9 |
| 关键测试/敏感扫描 | §3.1 #4–#5 D4 实测；§3.2/§9 QA09/QA10 最终扫描；无 `.git` 副本全量 tests |
| 确认 `dist/GameLink.exe` 为 0.1.1 构建 | §2.3：两处字节一致、15,242,752 字节、SHA-256 `a456476f…2bb748`、PE `0.1.1`/`0.1.1.0`、未签名；t7 独立复核 |
| 编写最终验收文档并区分历史 | 本报告；`final-acceptance.md` 顶部保持 v0.1.0 历史说明并指向本报告；README/development 文档索引同步 |
| 全部改动提交到 `main`、工作区干净、不 tag/不推送 | §2.1；提交后 `git status` 干净；`v0.1.1` 标签/推送/归档/SHA256SUMS 留给 captain |
| 提醒 captain 生成归档、校验文件与复测附件 | §2.4、§7 与本报告提交后的集成报告 |

## 9. 最终快照收尾复跑记录

（集成阶段在写入本报告并完成文档状态同步后，对最终候选快照实际复跑的结果；本节为最终记录，不改变前文已执行基线证据。）

- **工作区根质量门**：`pwsh -NoProfile -File scripts/check.ps1` → **exit 0**，36.754 s；`[ok] gofmt`、`[ok] go vet`、`[ok] go test`、`[ok] go build`；包耗时：`client` ok 26.840 s、`cmd/gamelink-client` ok 0.455 s、`cmd/gamelink-server` ok 0.690 s、`pkg/config` ok 0.106 s、`pkg/{invite,protocol,transport,zbase32}` ok（缓存）、`server` ok 18.276 s、`tests` ok 26.052 s。
- **工作区桌面质量门**：`pwsh -NoProfile -File desktop/scripts/check.ps1` → **exit 0**，22.054 s：`tsc --noEmit` 通过、vitest 6 文件 **50/50** 通过、`vite build` 成功（2276 modules，714 ms）、桌面 Go `gofmt`/`vet`/`test` 通过（check 内 Go test 缓存命中；另在 §3.1 #3 已无缓存复跑 `go test ./... -count=1 -v`：exit 0，`ok desktop 1.185 s`，5/5 PASS）。
- **工作区 QA09/QA10**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v` → **exit 0**，4.797 s（`ok tests 2.648 s`）；`TestQA09_RepositoryHygieneAndSecretScan` **PASS**：`candidates=208 textScanned=198 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=34 (all loopback/RFC1918/RFC5737/doc-example/placeholder)`（34 个字面量均为回环/未指定/RFC1918/RFC5737/文档示例/版本号占位，无真实公网 IPv4）；`TestQA09_RuntimeArtifactsContainNoKeys` **PASS**：host/member 均 `backend=dpapi secret store=secrets.dat`，其它文件分别 1/2 个且无明文密钥/邀请码/载荷；`TestQA10_DeployManifestsStaticReview` **全部 6/6 子测试 PASS**（`dockerfile`、`dockerignore_and_data_dir`、`compose_yaml`、`systemd_unit`、`server_example_config_is_placeholder_not_runnable`、`docker_runtime_availability`），日志含临时 git 仓库 + 真实 git 工作树复核；`ARG VERSION=0.1.1`、`EXPOSE 8443/udp`、无 `cap_add`/低端口 443 等断言均通过。
- **无 `.git` 候选副本**：按 `git ls-files -co --exclude-standard` 复制 **208** 个工作树文件到仓库外系统临时目录（实测 `COPIED_FILES=208`、`HAS_GIT=False`；无 `.git`、`.tools`、`dist`、`desktop/build/bin`、`node_modules`、`frontend/dist`）。先在副本内复现旧式 `git -C <copy> rev-parse --is-inside-work-tree` → **exit 128** `fatal: not a git repository (or any of the parent directories): .git`（D2 原始触发条件）。副本内：
  - `pwsh -NoProfile -File <工作区>/scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v` → **exit 0**，8.532 s（`ok tests 5.043 s`）；`TestQA10` 6/6 子测试 PASS，`dockerignore_and_data_dir` 日志为 `deploy/data/.gitignore verified with git check-ignore in an isolated temporary repo; source tree is not its own git work tree (source archive/export without .git), real-work-tree cross-check skipped by design`；`TestQA09_RepositoryHygieneAndSecretScan` PASS（`candidates=208 textScanned=198 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=34`）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS（host/member 均 `backend=dpapi secret store=secrets.dat`）。
  - `pwsh -NoProfile -File <工作区>/scripts/go.ps1 test ./tests/ -count=1` → **exit 0**，26.465 s（`ok tests 24.821 s`）；全部 **28 个顶层测试函数**在无 `.git` 副本中通过（`go test ./tests/ -list '^Test'` 实测 28 个），含 D2 的 `TestQA10_*` 与 D3 的 `TestQA09_*`。临时副本已删除（`COPY_CLEANED=True`）。
- **最终文档一致性**：相对链接检查（剔除围栏/行内代码后解析）覆盖 `README.md` + `docs/*.md` 共 **15** 个文件、**320** 个相对链接，失效 **0**；`git diff --check` 无输出（exit 0）；§9 写入并完成快速 QA09/QA10 复跑后提交，提交后 `git status --short` 为空；`git log -1 --oneline` 为最终集成提交（哈希见交付报告）。收尾 QA09/QA10 复跑结果：见下方「最终文字定稿后快速复跑」。
- **最终文字定稿后快速复跑**：补全本节实测数字后再次执行 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v` → **exit 0**，4.585 s（`ok tests 2.431 s`）；`candidates=208 textScanned=198 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=34`；`TestQA10` **6/6 PASS**、`TestQA09_RepositoryHygieneAndSecretScan` PASS、`TestQA09_RuntimeArtifactsContainNoKeys` PASS（host/member 均 `backend=dpapi secret store=secrets.dat`）。补入本行实测数字后再次复跑 QA09/QA10 与文档链接/空白检查，结果记录于交付报告；随后提交。
- **说明**：本节写入后仅做 `TestQA09|TestQA10` 快速复跑与文档链接/空白检查，不再改动代码或测试；若任何数字与本节不一致，以最终一次复跑输出为准并已在交付报告中同步。
