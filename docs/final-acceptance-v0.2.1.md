# Game Link（鸽链）v0.2.1 最终集成验收报告

> **历史存档注记（v0.2.2 时添加，v0.2.3/v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本报告是 **v0.2.1** 最终集成验收原文（`t6/release-v021`），仅作历史记录。文中的结论、版本号、exe 大小/SHA-256/PE、质量门与独立 QA 数字、未实跑边界及发布交接**均对应 v0.2.1，不适用于 v0.2.4**；其中引用的 `release.md` 现已更新为 v0.2.4 发布候选清单。v0.2.2 与 v0.2.3 的发布说明、最终验收与任务书归档于 [`release-v0.2.2.md`](release-v0.2.2.md)、[`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)、[`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)、[`release-v0.2.3.md`](release-v0.2.3.md)、[`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)、[`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 v0.2.4 最终验收报告 `docs/final-acceptance-v0.2.4.md` 待 `t7/release-v024` 产出。下文正文保留 v0.2.1 原文。

> **当前版本：v0.2.1（发布候选）**　**协议：`gamelink/2`（ProtocolVersion=2、ALPN `gamelink/2`，未改）**　**验收日期：2026-12-25（Asia/Shanghai）**　**任务：`t6 [release-v021]`**（Timeline `tree-1055292125c66eab`）　**执行：`architect`（集成架构师）**
>
> **适用范围**：本报告针对 **v0.2.1 / `gamelink/2`**，汇总最终集成阶段相对 v0.2.0 的差异审查、版本/产物核对、Windows 开发机上实际复跑的质量门与回归、无 `.git` 受控源码副本测试、Linux 交叉编译/静态检查、Windows 单 exe 候选只读复核、`dist/` 清理记录、未实跑边界与 captain 冻结交接清单。发布说明与升级指南见 [`release-v0.2.1.md`](release-v0.2.1.md)，完整发布清单见 [`release.md`](release.md)，独立 QA 报告见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md)（§9 为 v0.2.1 复验），Linux 聚焦复测任务书见 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)，协议契约见 [`protocol.md`](protocol.md)，桌面端说明见 [`desktop/README.md`](../desktop/README.md)。
>
> **历史版本**：v0.2.0 的最终验收原文归档于 [`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)（顶部已加历史注记，仅作基线）；其发布说明与复测任务书归档于 [`release-v0.2.0.md`](release-v0.2.0.md)、[`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)；v0.2.0 的独立 QA 原文逐字节归档于 [`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)。更早的 v0.1.1/v0.1.0 验收与发布文档保持历史存档（[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)、[`final-acceptance.md`](final-acceptance.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.0.md`](release-v0.1.0.md)）。历史文档中的版本号、哈希、结论与流程**均不适用于 v0.2.1**。
>
> **脱敏声明**：本报告仅使用仓库相对路径、占位符、回环地址与合成测试数据，不包含真实服务器、域名、密钥、邀请码、证书、个人数据或本机绝对路径。文中的 `0.2.1.0`、`0.2.0.0` 等点分数字是 Windows 版本资源固定版本号，不是 IPv4 地址；合成协议测试向量只存在于协议文档与测试源码中，本报告不内嵌完整向量。
>
> **发布冻结注记（captain，2026-12-25）**：captain 已在本报告所在的最终发布提交上创建 annotated `v0.2.1` 标签，并在本地 `dist/` 生成、冻结 v0.2.1 源码归档（`game-link-v0.2.1-source.tar.gz` / `.zip`，254 个受控文件）、新版 `SHA256SUMS`（exe 与两份归档三行实际哈希）及交付说明 `RETEST-HANDOFF-v0.2.1.md`。本报告正文中关于“t6 交付时（冻结前）/尚未创建标签、归档或校验文件 / dist 仅 exe”等表述是 **t6 交付时的历史快照**，不适用于冻结后的交付状态；当前交付状态以 git 标签 `v0.2.1`、[`docs/release.md`](release.md) 与随附 `SHA256SUMS` 为准。仓库未配置远端，推送与 GitHub Release 上传由维护者执行。真实 Linux 复测、`-race` 与真实 Windows 桌面人工复核仍未完成，本报告不宣称这些项目已通过。

## 1. 结论

**最终集成结论：PASS（仅限本 Windows 开发机可执行范围）；v0.2.1 发布候选就绪，可交 captain 冻结、打标签、归档并交外部 Linux 测试机与 Windows 人工复测。**

- **补丁范围与差异符合预期**：相对 `v0.2.0`（提交 `cccb684`），最终变更面为 **57 个受控文件（50 修改、7 新增；不含忽略产物）**，全部属于 LN-001（测试/文档/QA 报告的 `GLFILE2` 同步与静态防漂移）、LN-002（客户端 2.0.1 邀请同步修复及回归）、LN-003（QA04 重启确定性屏障）、版本元数据（server 0.2.1、client/CLI 2.0.1、桌面 0.2.1/PE `0.2.1.0`、Dockerfile/CI `VERSION=0.2.1`）、测试/QA 报告同步与文档更新（含 v0.2.0 归档加注、v0.2.1 发布/复测/验收文档）。**`pkg/` 全部、`docs/protocol.md`、`docs/protocol-v2-notes.md`、`client/secret_*.go`、`deploy/docker-compose.yml`、`deploy/gamelink-server.service`、`deploy/server.example.json` 相对 `v0.2.0` 均无差异**；服务端仅版本常量/测试断言变化，**无服务端功能逻辑改动**；桌面生产逻辑未变（编入修复后的 client 2.0.1，版本字符串与元数据同步）。
- **协议未变（补丁版本）**：`ProtocolVersion=2`、`ALPN="gamelink/2"`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLDPAPI2` 客户端密文均保持；未新增/删改协议消息、错误码语义、角色权限、数据平面或部署端口（Docker 8443/udp、systemd 443/udp）。版本字符串升级不代表协议升级。
- **版本/部署一致**：临时构建实测 `gamelink-server version` → `gamelink-server 0.2.1 (protocol v2)`，`-X main.version=9.9.9` 覆盖仍生效（输出 `gamelink-server 9.9.9 (protocol v2)`）；`gamelink-client --version` → `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`，`--json version` → `{"name":"gamelink-client","version":"2.0.1","protocol":2,"alpn":"gamelink/2"}`。`cmd/gamelink-server/main.go` `defaultVersion="0.2.1"`；`deploy/Dockerfile` 默认 `ARG VERSION=0.2.1`（`EXPOSE 8443/udp`、非 root `65532:65532`、无 capability 语义未动）；`.github/workflows/ci.yml` docker 作业 `--build-arg VERSION=0.2.1`；`server/deploy_test.go` 与 QA10 `version_metadata_v021` 断言一致；`desktop/wails.json`、`info.json`、`package.json`、`package-lock.json`、`desktop/backend.go` 均为 `0.2.1`（固定版本 `0.2.1.0`）。**未发现旧版本字符串或旧回退魔数残留于当前受控内容**（历史归档/历史 QA 基线原文除外，见 §2.5）。
- **质量门全部通过（最终快照实测）**：根 `scripts/check.ps1`（gofmt/vet/test/build）exit 0（墙钟 **69.7s**：`[ok] gofmt`、`[ok] go vet`；`go test ./...`：`client` 4.171s、`cmd/gamelink-client` 0.539s、`cmd/gamelink-server` 0.613s、`pkg/config` 0.077s、`pkg/invite`/`pkg/protocol`/`pkg/transport`/`pkg/zbase32` cached（此前同轮通过）、`server` 22.474s、`tests` 63.710s（全量 36 顶层测试与最终文档候选集 QA09/QA10 扫描）；`[ok] go test`、`[ok] go build`。日志 `.tools/tmp/t6-final-check-root.log`）；`desktop/scripts/check.ps1` exit 0（`tsc --noEmit`、vitest 7 文件 67 用例、vite 生产构建 JS `index-C1s5QWEs.js` 361.58 kB/gzip 112.13 kB、Go gofmt/vet/test）；桌面 Go 无缓存 `go test ./... -count=1 -v` exit 0（`desktop` 2.230s：3 个真实 server/client 集成测试 + 6 单测；`desktop/shell` 0.077s：13 用例）；`tests/ -count=2 -shuffle=on -v` exit 0（shuffle seed `1798141731027079200`，36 个顶层测试 ×2 = **72 PASS / 0 FAIL**，`ok … 128.762s`，墙钟 130.0s）；无 `.git` 受控源码副本内 `go vet ./...` 与 `go test ./... -count=1 -v`（根模块全部包，含完整 `tests`）与桌面模块 `go test ./... -count=1` 全部 exit 0（254 个受控文件复制到 `hasGit=False` 的 `.tools/tmp/t6-nogit/`（另复制被忽略的生成物 `desktop/frontend/dist/` 16 文件用于桌面 `//go:embed` 编译）；`gofmt`/`go vet`/`go build`、根模块 `go test ./... -count=1 -timeout 15m -v`（10 个包全部 ok，顶层 **216 PASS / 0 FAIL / 1 SKIP**——仅防递归的 `TestQA09_SourceCopyWithoutGit`，`tests` ok 46.417s）与桌面模块 `go vet`/`go test ./... -count=1 -v`（`desktop` ok 5.735s、`desktop/shell` ok 1.633s，**22 PASS / 0 FAIL**）全部通过）；Linux 交叉 `build ./...`、`vet ./...`、9 个包 `test -c` 全部 exit 0（仅编译/静态检查，不宣称 Linux 运行）。
- **三项修复经独立复跑确认**：LN-001 `TestQA09_SecretStoreMagicSync` 静态防漂移与 Windows 运行期产物断言 PASS（真实 DPAPI 分支 `dpapi`/`secrets.dat`，严格断言未放宽）；LN-002 客户端包内 5 个回归 ×5 轮、真实 CLI 端到端 ×5 轮、QA 真实 Manager + 真实 CLI 一次性 OS 子进程各 ×5 轮、桌面真实 server 子进程 + 真实 client 回归 ×10 轮全部 PASS；LN-003 QA04 `-count=100` → **100 PASS / 0 FAIL**（`ok … 27.439s`，墙钟 28.4s），两处 raw-only restart 各 `-count=5` 全过（10 PASS，`ok … 12.880s`）。未发现新的阻断/高/中产品缺陷。
- **exe 候选只读复核一致且为最新源码构建**：`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节一致（同 SHA-256、同大小、同 mtime `2026-12-25 02:48:18`），**15,794,176 字节 / 约 15.06 MB**，SHA-256 **`e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`**，PE `FileVersion=ProductVersion=0.2.1`、`FileVersionRaw=ProductVersionRaw=0.2.1.0`、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`、`LegalCopyright=Copyright © 2026 Game Link contributors`，**未签名**（`NotSigned`）。exe 修改时间晚于全部 Go/TS/版本资源输入；之后唯一更新的源码树文件是文档性 `desktop/README.md`，`desktop/scripts/check.ps1` 的生产前端重建输出与 exe 构建时记录的 `index-C1s5QWEs.js`（361,582 字节）一致，**故 t6 未重建 exe**，也未启动 release exe。
- **清理与边界**：`dist/` 中旧 `game-link-v0.2.0-source.tar.gz`、`game-link-v0.2.0-source.zip`、`RETEST-HANDOFF-v0.2.0.md`、旧 `SHA256SUMS` 已删除，**当前 `dist/` 仅保留 v0.2.1 `GameLink.exe` 候选**；被忽略的 `.tools/tmp/` 遗留二进制/旧验证目录（`gamelink-client.exe`、`gamelink-server.exe`、`t1-verify/`、`release-check/`、两个 `TestV2CoreFlow*` 临时目录等）已清理，仓库根无被忽略的遗留 exe/归档。**t6 未创建** v0.2.1 源码归档或新版 `SHA256SUMS`，未 tag、未推送、未生成最终交接文件，全部留给 captain 冻结（第 6 节）。真实 Linux 上的 `GLFILE2`/非 Windows 回退分支、`-race`、Docker 8443、systemd 443、Linux 属主保留测试、真实 Windows 桌面交互（WebView2/托盘/关闭弹窗/OS 关机/SmartScreen）、真实硬件指纹变化、公网/WAN、GitHub Actions 实际运行与代码签名**均未在本机实跑，不得视为通过**（第 4 节）。

## 2. 提交、变更面与交付物

### 2.1 最终集成提交

| 项 | 内容 |
|---|---|
| 集成分支 | `main` |
| 基线 | `v0.2.0` 标签 → 提交 `cccb684`（`docs: finalize v0.2.0 release metadata`）；既有 `v0.1.0`/`v0.1.1`/`v0.2.0` 历史标签保持不变 |
| 最终集成提交 | 本报告所在的 `main` 提交（基线之后的下一次提交；哈希以 `git log -1`、`git rev-parse HEAD` 与 captain 收到的 t6 集成报告为准；本报告不内嵌自身哈希） |
| 工作区 | 提交后 `git status --short` 为空（干净）；被忽略的 `dist/`（仅 `GameLink.exe` 候选）、`.tools/`、`desktop/build/bin/`、`desktop/frontend/dist/`、`desktop/frontend/node_modules/`、`desktop/frontend/wailsjs/`、`.agent-teams/` 不入库 |
| 标签/推送/归档 | **未创建 `v0.2.1` 标签、未生成 v0.2.1 源码归档或新版 `SHA256SUMS`、未推送、未生成发布交接文件**；由 captain 在最终提交上冻结（第 6 节） |
| 受控候选文件数 | **254 个**（`git ls-files -co --exclude-standard`：v0.2.0 的 247 个 + v0.2.1 新增 7 个；排除被忽略的本地工具/构建产物/协作状态） |
| 相对 `v0.2.0` 变更面 | **57 个文件：50 修改、+7 新增、0 删除**（`git diff --name-status v0.2.0` 含新增后：`57 files changed, 4,408 insertions(+), 572 deletions(-)；A 新增 7、M 修改 50、D 删除 0；按顶层分布：`client` 9、`cmd` 4、`server` 1、`deploy` 1、`.github` 1、`desktop` 16、`tests` 9、`docs` 14、`README.md` 1、`SECURITY.md` 1`） |
| 新增文件（7） | `client/invite_sync_ln002_test.go`、`desktop/invite_sync_ln002_test.go`、`tests/qa_ln002_invite_sync_test.go`、`tests/QA-REPORT-v0.2.0.md`、`docs/release-v0.2.1.md`、`docs/server-retest-v0.2.1.md`、`docs/final-acceptance-v0.2.1.md`（本报告） |

### 2.2 变更面摘要（相对 `v0.2.0` / `cccb684`）

| 领域 | 变更文件（相对仓库根） | 审查结论 |
|---|---|---|
| 协议与共享包 | **无** | `git diff --numstat v0.2.0 -- pkg` 为空；`docs/protocol.md`、`docs/protocol-v2-notes.md` 无差异；`ProtocolVersion=2`/`ALPN=gamelink/2`/`DatagramVersion=2`/`GLI2`/v2/`GLDPAPI2` 全部保持；无协议破坏或版本变化 |
| 服务端版本元数据 | `cmd/gamelink-server/main.go`（`defaultVersion` 0.2.0→0.2.1、顶部注释）、`cmd/gamelink-server/main_test.go`（期望改为精确输出 `gamelink-server 0.2.1 (protocol v2)\n`）、`server/deploy_test.go`（断言 `ARG VERSION=0.2.1`） | **仅版本/断言/注释**；`server/` 其余文件无差异（`git diff --numstat v0.2.0 -- server` 仅 `deploy_test.go`），无服务端功能逻辑改动；`-X main.version` 覆盖保留 |
| 部署与 CI | `deploy/Dockerfile`（默认 `ARG VERSION=0.2.1` 与注释）、`.github/workflows/ci.yml`（docker 作业 `--build-arg VERSION=0.2.1`） | 仅版本参数 0.2.0→0.2.1；`EXPOSE 8443/udp`、多阶段构建、非 root `65532:65532`、`-trimpath`/`-s -w` 未动；`deploy/docker-compose.yml`、`deploy/gamelink-server.service`、`deploy/server.example.json` 无差异 |
| 客户端核心与 CLI（LN-002） | `client/client.go`（版本 2.0.1、注释/提示 v0.2.x、未导出 `testHooks`）、`client/control.go`（`isClosed`）、`client/host.go`（房主邀请同步改用共用助手、仍先于在线）、`client/manager_ops.go`（读取时可见范围二次过滤、`RefreshNetwork` 同步/重试/错误透传）、`client/member.go`（初始邀请同步前置于 `onNetworkOnline`、关闭/错误分类、角色变化重拉循环）、`client/session.go`（事件代次、串行应用、重试、`inviteSyncAttempts=3`）、`client/status_impl.go`（`Status.Invites` 二次过滤）、`client/testenv_test.go`（测试注入钩子）、`cmd/gamelink-client/main.go`（版本/帮助/`invite list` 同步 `RefreshNetwork`）、`cmd/gamelink-client/main_test.go`（版本断言 2.0.1、新增真实 server+双数据目录一次性 CLI 端到端回归）、`client/invite_sync_ln002_test.go`（新增 5 个回归） | 修复范围与 LN-002 根因一一对应：成员每次连接在 `onNetworkOnline`/唤醒 `WaitReady` 之前同步并应用初始 `INVITE_LIST`；暂时性失败重试、连接关闭分类、事件代次保护旧响应不覆盖新事件、角色变化主动重拉、读取时按当前角色过滤；`RefreshNetwork` 不再静默吞错；`invite list` 先同步刷新。`Options.testHooks` 未导出且生产恒 `nil`；测试服务端限流放宽仅在测试夹具 `startCLITestServerWith`/包内测试中，**产品默认限流与生产 server 未改**。`client/secret_*.go`、`client` 其他文件无差异 |
| 桌面端（0.2.1 重建） | `desktop/backend.go`（`appVersion="0.2.1"`）、`desktop/wails.json`、`desktop/build/windows/info.json`、`desktop/frontend/package.json`、`desktop/frontend/package-lock.json`、`desktop/tray_app_test.go`（关于版本期望）、`desktop/README.md`（0.2.1 版本/大小/SHA/PE、LN-002 说明与边界）、`desktop/invite_sync_ln002_test.go`（新增）；版本文案同步：`desktop/frontend/src/features/networks/ImportInviteModal.tsx`（旧版邀请码不兼容 v0.2.1 提示）、`desktop/frontend/src/api/types.ts`/`styles/v2.css`/`desktop/live_backend.go`（注释）、`desktop/frontend/src/api/mock/{bridge.ts,bridge.test.ts,seed.ts}` 与 `desktop/frontend/src/test/app.test.tsx`（Mock/测试版本字符串） | 桌面生产逻辑、依赖版本、协议未改；仅元数据/版本提示与新增回归，并经本地 `replace` 编入修复后的 client 2.0.1 后重建 exe（§2.4）；生产前端已裁剪 Mock/演示数据，内嵌前端版本提示为 v0.2.1 |
| QA 测试（LN-001/LN-003/版本断言） | `tests/qa_repo_review_test.go`（`GLFILE2` 常量/断言/正则/日志、`TestQA09_SecretStoreMagicSync`、`allowedSpecialIPs` 加 `0.2.1.0`、自扫描名单加归档报告、`ARG VERSION=0.2.1`、`version_metadata_v021`、协议/client/server/CI/CLI 版本断言）、`tests/qa_harness_test.go`（`shutdownServer`/`startServerAfterRestart`/`restartWithClients`/`waitClientsObservedDisconnect`、raw HELLO 2.0.1）、`tests/qa_persistence_test.go`（QA04 使用屏障、重启前在线/快照校验、重启后 `Revision >= 重启前+1`、raw 审计注释）、`tests/qa_fingerprint_test.go`（raw 审计注释）、`tests/qa_general_test.go`（ClientVersion 2.0.1）、`tests/doc.go`（测试地图）、`tests/qa_ln002_invite_sync_test.go`（新增 LN-002 独立回归）、`tests/QA-REPORT-v0.2.0.md`（新增，逐字节归档）、`tests/QA-REPORT.md`（当前报告两处旧回退魔数同步为 `GLFILE2`、追加 §9） | LN-001 仅测试/报告同步并新增防漂移；Windows GLDPAPI2 严格断言未放宽，非 Windows 0600/魔数/隔离断言保留；LN-003 修复只改测试夹具且加强断言（未用固定 sleep 掩盖）；LN-002 回归不依赖实现内部符号或测试钩子；版本/部署断言与 0.2.1 同步；`tests/` 未改产品代码。归档报告 SHA-256 `6A950B163DD287AD070C6B2D839DAFF0D529AC2D1493B7DFE751A03BF04A0B2A` 与 `v0.2.0` 标签中的 `tests/QA-REPORT.md` 逐字节一致（63,126 字节） |
| 文档（`t5` + `t6` 收尾） | `README.md`、`SECURITY.md`、`docs/architecture.md`、`docs/development.md`、`docs/security.md`、`docs/faq.md`、`docs/deploy-docker.md`、`docs/deploy-systemd.md`、`docs/release.md`（重写为 v0.2.1 清单，t6 更新为候选就绪/证据/交接）、`docs/release-v0.2.1.md`（新增）、`docs/server-retest-v0.2.1.md`（新增）、`docs/client-v2-api.md`（client owner 更新 2.0.1/LN-002 契约与 §16）、`docs/release-v0.2.0.md`/`docs/final-acceptance-v0.2.0.md`/`docs/server-retest-v0.2.0.md`（顶部历史注记，各 +2 行、正文原文保留）、`docs/final-acceptance-v0.2.1.md`（本报告） | 当前文档统一为 v0.2.1 / server 0.2.1 / client·CLI 2.0.1 / 协议 `gamelink/2` / `GLFILE2`；历史 v0.2.0 文档仅新增历史注记并保留原文；`docs/protocol.md`、`docs/protocol-v2-notes.md` 未改；**t6 未修改任何 Go/TS 实现、测试或部署文件**，只更新文档并清理被忽略的本地旧产物 |

### 2.3 版本、协议与部署一致性核对

| 组件 / 项 | 实测或核对值 | 证据位置 |
|---|---|---|
| 协议常量 | `ProtocolVersion=2`、`ALPN="gamelink/2"`、`DatagramVersion=2`；`pkg/*` 相对 `v0.2.0` 无差异 | `pkg/protocol/version.go` 等；`git diff v0.2.0`；QA10 `version_metadata_v021` PASS |
| `gamelink-server` | 默认 `0.2.1`；临时构建运行 `version` → `gamelink-server 0.2.1 (protocol v2)`；`-X main.version=9.9.9` 构建运行 → `gamelink-server 9.9.9 (protocol v2)`；`version` 退出码 0 | `cmd/gamelink-server/main.go`；t6 临时构建（`.tools/tmp/t6-verify/`，已删除，不入库） |
| `gamelink-client`（核心与 CLI） | `ClientVersion="2.0.1"`；`--version` → `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`；`--json version` → `name=gamelink-client, version=2.0.1, protocol=2, alpn=gamelink/2` | `client/client.go`、`cmd/gamelink-client/main.go`、`cmd/gamelink-client/main_test.go`；t6 临时构建实测 |
| `GameLink.exe` | PE `FileVersion=ProductVersion=0.2.1`、原始 `0.2.1.0`、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`、`LegalCopyright=Copyright © 2026 Game Link contributors`；未签名 | `desktop/build/windows/info.json`、`desktop/wails.json`；t6 只读核对 PE（§2.4） |
| 桌面/前端包元数据 | `wails.json` `productVersion=0.2.1`；`info.json` 固定 `0.2.1.0`、`0804`/`0409` 均 `0.2.1`；`package.json` 与 `package-lock.json` 顶层及根包 `0.2.1`；`desktop/backend.go` `appVersion="0.2.1"` | QA10 `version_metadata_v021` PASS；t6 核对 |
| Docker 模板 | 默认 `ARG VERSION=0.2.1`；`EXPOSE 8443/udp`；`USER 65532:65532`；`ENTRYPOINT ["/usr/local/bin/gamelink-server"]`、`CMD ["run"]`；多阶段/静态构建参数未动；compose 无差异（host 网络、只读根、非 root、`cap_drop: [ALL]`、无 `cap_add`） | `deploy/Dockerfile`；`server/deploy_test.go`；QA10 `dockerfile`/`compose` 子测试 PASS；未实跑 Docker |
| CI | `.github/workflows/ci.yml` docker 作业 `--build-arg VERSION=0.2.1`；其余作业/步骤未改 | QA10 断言 PASS；未实跑 GitHub Actions |
| systemd 与示例配置 | 无差异（443/udp、`CAP_NET_BIND_SERVICE`、`ProtectSystem=strict` 等）；示例配置保持 v2 占位 | QA10 `systemd_unit`/`server_example_config_v2` PASS；未实跑 systemd |
| 当前文档一致性 | README/SECURITY/architecture/development/security/faq/deploy-docker/deploy-systemd/client-v2-api/desktop README/release-v0.2.1/release.md/server-retest-v0.2.1/final-acceptance-v0.2.1 均为 v0.2.1/2.0.1/`GLFILE2` 口径；当前更新文档中旧回退魔数字面量 0 处（历史归档与历史 QA 基线原文除外；本报告仅以“旧回退魔数”指代，不复述旧字面量） | t5 自检与 t6 最终自检（§3.3）；QA09 最终快照 PASS（§3.2） |

### 2.4 Windows 单 exe 候选只读复核与 `dist/` 状态

| 项 | v0.2.1 实测 / 核对值 |
|---|---|
| 路径 | 仓库根 `dist/GameLink.exe`；Wails 原始输出 `desktop/build/bin/GameLink.exe`（两者字节一致、SHA-256 相同、大小相同、mtime 相同） |
| 大小 | **15,794,176 字节**（约 15.06 MB / 15.06 MiB） |
| SHA-256 | **`e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`**（两处实测相同） |
| mtime | `2026-12-25 02:48:18`（`dist` 与 `desktop/build/bin` 一致） |
| 来源 | 桌面工程师（`t3 [desktop-v021]`）以 `pwsh -NoProfile -File desktop/scripts/build.ps1` 重建并覆盖（Wails v2.17.4、Go 1.27.5、生产前端，本地 `replace` 编入修复 LN-002 的 client 2.0.1）；`t4` 只读复核一致；`t6` 再次只读核对一致 |
| PE 资源（t6 独立复核） | `FileVersion=0.2.1`、`ProductVersion=0.2.1`、`FileVersionRaw=0.2.1.0`、`ProductVersionRaw=0.2.1.0`；`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`、`LegalCopyright=Copyright © 2026 Game Link contributors` |
| 签名 | **未签名**（`Get-AuthenticodeSignature` 状态 `NotSigned`）；未启动 release exe、未触发/绕过 SmartScreen |
| 是否在 t6 重新构建 | **否**。核对：`dist/GameLink.exe` 的 mtime `02:48:18` 晚于全部构建输入（`desktop/*.go`、`desktop/frontend/src/**`、`package*.json`、`wails.json`、`info.json`、`client/**`、`go.mod`、`go.sum`、`desktop/build/windows/icon.ico` 等）；其后唯一较新的源码树文件是文档性 `desktop/README.md`（`02:50:47`）。`t3` 记录的构建后生产前端 `desktop/frontend/dist/assets/index-C1s5QWEs.js` 361,582 字节与 t6 复跑 `desktop/scripts/check.ps1` 的 vite 重建输出同名同大小（gzip 112.13 kB，CSS `index-P2BV8vfw.css` 92.02 kB / 92,024 字节）；该 JS 含「不兼容 v0.2.1」1 处、无「不兼容 v0.2.0」、无 mock 演示标记（`演示模式，不发起真实连接` 0 处）。Wails/Go 桌面构建非跨环境逐字节可复现，源码未变时保留已核对候选 |
| 文档哈希一致性 | `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.2.1.md`、`docs/server-retest-v0.2.1.md` 与本报告中的候选大小 `15,794,176` / SHA-256 `e2ba25a3…7434` / PE `0.2.1`（固定 `0.2.1.0`）一致；v0.2.0 旧值 `15,782,400` / `ab228e5b…da6a2` 仅作历史对照 |
| 重新构建规则 | 若 captain/维护者之后用 `desktop/scripts/build.ps1` 重新打包并得到不同哈希：必须把实际大小/SHA-256/PE 同步到 `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.2.1.md`、`docs/server-retest-v0.2.1.md`（如其记录）与本报告注记，并生成包含新 exe 哈希的 `SHA256SUMS`；否则以本候选值为准 |

**`dist/` 与仓库被忽略产物的清理记录（t6，均被 `.gitignore` 忽略、不随 git 提交）**：

| 路径 | 处理 | 说明 |
|---|---|---|
| `dist/game-link-v0.2.0-source.tar.gz`、`dist/game-link-v0.2.0-source.zip`、`dist/RETEST-HANDOFF-v0.2.0.md`、旧 `dist/SHA256SUMS` | **已删除** | 旧 v0.2.0 源码归档/交接/校验清单（旧清单首行是 v0.2.0 exe 哈希、不反映新 exe），不得作为 v0.2.1 交付物；v0.2.0 历史仍可由 `v0.2.0` 标签重建 |
| `dist/GameLink.exe`、`desktop/build/bin/GameLink.exe` | 保留 | v0.2.1 候选 exe，两者字节一致；`dist/GameLink.exe` 作为 Release 附件由 captain/维护者单独上传 |
| `.tools/tmp/gamelink-client.exe`、`.tools/tmp/gamelink-server.exe` | **已删除** | 早期本地验证遗留的未裁剪/版本未定二进制（2026-12-25 00:26），不属于交付物 |
| `.tools/tmp/t1-verify/`（含默认/覆盖版服务端 exe 与 Linux 交叉二进制）、`.tools/tmp/release-check/`（v0.2.0 归档/源码副本等验证目录） | **已删除** | 旧验证临时目录（含旧版本/含合成密钥数据的测试副本），不属于交付物；释放磁盘并避免旧产物混淆 |
| `.tools/tmp/TestV2CoreFlow*` 两个残留临时目录（含测试用合成证书/状态文件）、`.tools/tmp/t6-verify/` 与 `.tools/tmp/t6-linux/` | **已清理** | 测试/临时构建产物；t6 验证结束后删除（`.tools/tmp/` 仅保留被忽略的文本日志与自检脚本作为证据） |
| 仓库根 `*.exe`/`*.test`/`*.zip`/`*.tar.gz` | 无残留 | `Get-ChildItem -Force -File` 核对仅源文件/配置文件；仓库不随附预编译服务端/CLI 二进制 |
| `.tools/go/`、`.tools/gocache/`、`.tools/gopath/`、`.tools/bin/wails.exe`、`desktop/frontend/node_modules/`、`desktop/frontend/dist/`、`desktop/frontend/wailsjs/`、`.agent-teams/` | 保留（忽略） | 工具链/依赖缓存/构建输出/协作状态，不进入归档；`git archive` 仅打包提交内文件 |

> **v0.2.1 源码归档（tar.gz/zip）与新版 `SHA256SUMS` 在 t6 交付时尚未生成**，由 captain 在最终提交上生成并冻结（第 6 节）。本报告、`docs/release.md`、`docs/release-v0.2.1.md`、`docs/server-retest-v0.2.1.md` 均不内嵌归档哈希，避免自引用；exe 候选哈希可内嵌（exe 不进入源码归档）。

### 2.5 文档一致性与 t6 集成收尾说明

- **文档自检（最终文档定稿后，t6 复跑）**：目标/全部文档相对链接、锚点、围栏、表格与敏感扫描结果见 §3.3（扫描 **15 个目标文档 / 25 个全部 Markdown 文档**：相对链接 **723 个，失效 0**；带锚点链接核对 **29 个，失效 0**；代码围栏 **0 错误**；目标文档表格 **65 张，列数/分隔行错误 0**；敏感扫描命中 **1 处**——仅为 `docs/security.md` 原有的 Docker 网桥默认网关 RFC1918 私有保留示例地址（RFC1918 私有地址，非真实主机信息，未改原文，本报告复述时已脱敏）；当前 15 个目标文档中旧回退魔数字面量 **0 处**；历史归档/历史 QA 基线原文保留不计入当前口径。扫描脚本/日志仅位于被忽略的 `.tools/tmp/`（`docs-selfcheck-t6.py`、`t6-docs-selfcheck.log`），不进入归档）。`docs/protocol.md` 未改；`docs/client-v2-api.md`、`desktop/README.md`、`tests/QA-REPORT.md` 由其 owner 更新，t6 仅核对一致。
- **历史归档**：`docs/release-v0.2.0.md`、`docs/final-acceptance-v0.2.0.md`、`docs/server-retest-v0.2.0.md` 相对 `v0.2.0` 各仅新增顶部历史注记（+2 行），正文原文保留；`tests/QA-REPORT-v0.2.0.md` 与 `v0.2.0` 标签中的 `tests/QA-REPORT.md` 逐字节一致；`tests/QA-REPORT-v0.1.1.md`、v0.1.x 文档未动。
- **t6 对文档的收尾修改**：在 `docs/release.md` 写入 t6 最终证据（§3 表格、§4.3 最终快照复跑、§2.4 `dist/` 实际状态、§5/§7 状态改为“候选就绪、captain 冻结”）；在 `docs/release-v0.2.1.md` 更新发布状态/产物表/未实跑边界/验证摘要；在 `README.md` 与 `docs/development.md` 的文档索引加入本报告；在 `docs/release-v0.2.0.md`、`docs/final-acceptance-v0.2.0.md` 的历史注记中补本报告链接；新增本报告。**t6 未改任何 Go/TS 源码、测试、部署、QA 报告或 `desktop/README.md` 正文**。
- **`t1`–`t5` 跨范围待同步项全部闭环**：`tests/qa_general_test.go` 的 `ClientVersion` 已为 `2.0.1`；`tests/qa_repo_review_test.go` 的 `ARG VERSION=0.2.1`、`version_metadata_v021`（wails/info 固定 `0.2.1.0` 与 `0804`/`0409`、package/lock）、`allowedSpecialIPs` 加 `0.2.1.0` 均已由 `t4` 完成并在 t6 复跑 PASS；README/通用 docs 的旧版本文案与旧回退魔数已由 `t5` 同步并经 QA09 最终快照扫描通过。

### 2.6 代码审查记录（t6 复核，未发现阻断问题）

| 审查点 | 结论 |
|---|---|
| 成员就绪顺序（LN-002） | `serveMemberConn`：`setConnected` → 占位/`setAuthRole` → 应用认证快照 → `NETWORK_GET` 补拉 → `syncInvitesFromConn`（初始全量，重试/事件代次）→ 确认未停止 → `onNetworkOnline` → best-effort `PROFILE_UPDATE` → 事件循环。`WaitReady`/`ConnectNetwork`/`ImportInvite` 返回时成员 `Status().Invites` 已按当前角色过滤且完整；初始同步最终失败时不进入 `online`，存活连接返回非终态错误由 `runMember` 退避重连重新同步，终态/停止/被踢/被删/被接管按既有分类结束 |
| 事件与旧响应竞态 | 事件处理器与同步助手在同一 `inviteSyncMu` 内“递增/检查代次 → 应用全量”；等待网络响应期间不持锁，不阻塞读循环事件分发，无互等死锁；旧 `INVITE_LIST` 响应被更新事件抢先时丢弃并重拉（最多 3 次），耗尽仍以已应用事件全量为准。`TestLN002InviteListResponseDoesNotOverrideNewerEvent` 与 `TestLN002KickDuringInitialInviteSync` 覆盖 |
| 读取时可见范围 | `Status.Invites` 经 `visibleInvitesForStatusLocked` 按本地当前角色/最新快照 `CanSeeInvite` 二次过滤；降权立即隐藏原可见的他人记录；角色变化通过 `inviteWakeCh`（容量 1、非阻塞合并）主动重拉，补齐“晋升管理员但无自己 active 邀请 → 服务端不广播邀请事件”的场景；自己的历史对本人始终可见，房主见全部；服务端可见范围逻辑未改 |
| `RefreshNetwork` 语义变化 | 邀请同步带重试与代次保护；最终失败返回错误（ctx 取消→`CANCELED`、超时→`TIMEOUT`、API 错误→对应码），快照可能已应用；`manager_tunnels.go` 的预检重评估仅在 `rerr == nil` 时继续（既有逻辑），行为已在 `docs/client-v2-api.md` 与发布说明中记录；CLI `invite list` 失败非 0 退出。属补丁的有意收紧，不是回归 |
| 房主路径 | `afterNetworkOpened` 仍为 快照 → 邀请同步（`attempts=1`，best-effort，失败不阻塞上线）→ `onNetworkOnline` → 对账；改用共用助手获得事件代次保护与超时控制；房主一次性 CLI `invite list` 由 `RefreshNetwork` 保证同步。与成员确定性路径的区别已在契约文档 §16 说明 |
| 测试钩子与测试夹具 | `Options.testHooks` 未导出、生产恒 `nil`；仅包内 `client` 测试注入；CLI 端到端测试的 `startCLITestServerWith` 放宽的是测试服务端 `RateLimits.JoinAttemptsPerMinutePerIP=2000`、`ConnectionAttemptsPerSecondPerIP=500`，产品默认限流与生产 server 未改；QA 独立回归不引用钩子/内部符号 |
| 服务端/协议 | `server/` 除 `deploy_test.go` 外无差异；`cmd/gamelink-server` 仅版本常量/注释/测试；`pkg/`、`docs/protocol.md` 无差异；无旧 v1 兼容分支新增 |
| QA 扫描范围 | `qaScannerSelfFiles` 仅新增 `tests/QA-REPORT-v0.2.0.md`（归档报告含合成向量/模式说明，与既有自扫描文件同例）；`allowedSpecialIPs` 仅新增固定版本号 `0.2.1.0`；候选集仍覆盖全部源码/配置/脚本/文档/前端资源，合成命中精确放行数不变（host key 2 处、邀请向量 3 处），未放宽真实密钥检查 |
| 测试强度 | LN-003 未以固定 sleep 覆盖竞态：屏障等待可判定状态（`reconnecting/connecting` 且 `Connected=false`、`HostOnline=false`）后才启动新服务端，并新增重启前在线/快照断言与重启后 `Revision >= 重启前+1`；`-count=100` 与 `-count=2 -shuffle=on` 全过。`tests/qa_repo_review_test.go` 的 Windows `GLDPAPI2` 严格断言未放宽 |

## 3. 实际执行的最终质量门与验证命令

环境：Windows 开发机（x64）、PowerShell 7、仓库隔离 Go 工具链 `go1.27.5 windows/amd64`（`scripts/go.ps1`/`desktop/scripts/check.ps1` 设置 `GOROOT`/`GOCACHE`/`GOPATH`/`GOTMPDIR` 到 `.tools/`）、`desktop/frontend/node_modules` 已就绪。本机**没有** Docker CLI、gcc/clang/cgo、systemd 或 Linux 运行环境，无法执行真实容器/系统服务/竞态检测；相关边界见第 4 节。以下命令除注明外均由 `architect` 在 2026-12-25（Asia/Shanghai）最终文档/代码状态上实际执行，日志保存在被忽略的 `.tools/tmp/t6-*.log` 与 `.tools/tmp/t6-*.txt`（不进入版本库或归档）。

### 3.1 质量门与测试结果总表

| # | 命令 | 实测结果 |
|---|---|---|
| 1 | `pwsh -NoProfile -File scripts/check.ps1`（最终文档定稿后复跑） | **exit 0**，墙钟 **69.7s**：`[ok] gofmt`、`[ok] go vet`；`go test ./...`：`client` 4.171s、`cmd/gamelink-client` 0.539s、`cmd/gamelink-server` 0.613s、`pkg/config` 0.077s、`pkg/invite`/`pkg/protocol`/`pkg/transport`/`pkg/zbase32` cached（此前同轮通过）、`server` 22.474s、`tests` 63.710s（全量 36 顶层测试与最终文档候选集 QA09/QA10 扫描）；`[ok] go test`、`[ok] go build`。日志 `.tools/tmp/t6-final-check-root.log` |
| 2 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **exit 0**：`[1/5]` `tsc --noEmit` 通过；`[2/5]` vitest `Test Files 7 passed (7)` / `Tests 67 passed (67)`；`[3/5]` vite v8.4.5 生产构建成功（`✓ built in 397ms`，`dist/assets/index-C1s5QWEs.js` 361.58 kB / gzip 112.13 kB，`index-P2BV8vfw.css` 92.02 kB）；`[4/5]` 桌面 Go gofmt（无输出）/vet/test 通过（`desktop` cached、`desktop/shell` cached）；`[5/5]` 桌面端质量门全部通过。日志 `.tools/tmp/t6-check-desktop.log` |
| 3 | 桌面 Go 无缓存：cwd `desktop`，隔离工具链 `.tools/go/bin/go.exe test ./... -count=1 -v` | **exit 0**，墙钟 3.6s：`desktop` ok **2.230s**（`TestDesktopIntegrationV2FullFlow` 1.60s、`TestDesktopIntegrationV2CloseReleaseAndRestart` 0.26s、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline` 0.26s，以及 `TestTrayStateFromBootstrap`、`TestTrayControllerAppliesLatestStateWhenReady`、`TestAppTrayToggleBridge`、`TestAppCloseBehaviorPersistenceAndBootstrapOverlay`、`TestLiveBackendRealCoreBasics`、`TestAppAutoConnectPreferencePersistence` 6 个单测全 PASS）；`desktop/shell` ok **0.084s**（关闭偏好/询问流程/托盘菜单/偏好持久化 13 用例全 PASS）；无缓存编译。日志 `.tools/tmp/t6-desktop-go-nocache.log` |
| 4 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v` | **exit 0**，墙钟 130.0s，`ok github.com/game-link/game-link/tests 128.762s`；shuffle seed **`1798141731027079200`**；36 个顶层测试 ×2 = **72 PASS / 0 FAIL**（两轮均含 QA01–QA10、LN-002 Manager 32 轮 + 真实 CLI 一次性 OS 子进程、QA04 屏障重启、QA09 卫生扫描与无 `.git` 副本、QA10 部署静态审查）。日志 `.tools/tmp/t6-tests-count2-shuffle.log` |
| 5 | LN-002 客户端/CLI 回归：`pwsh -NoProfile -File scripts/go.ps1 test ./client/ ./cmd/gamelink-client/ -run 'TestLN002|TestCLIEndToEndMemberInviteListAfterRoleChange' -count=5 -v` | **exit 0**，墙钟 8.6s：`client` ok 7.449s——5 个回归各 5 轮 = **25 PASS / 0 FAIL**（`TestLN002MemberInitialInviteListBeforeReady`、`TestLN002KickDuringInitialInviteSync`、`TestLN002OneShotInviteListRepeated`、`TestLN002RoleVisibilityAndRoleChangeResync`、`TestLN002InviteListResponseDoesNotOverrideNewerEvent`）；`cmd/gamelink-client` ok 1.564s——`TestCLIEndToEndMemberInviteListAfterRoleChange` ×5 = **5 PASS / 0 FAIL**。日志 `.tools/tmp/t6-ln002-client-cli-count5.log` |
| 6 | LN-002 QA 独立回归：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA02_LN002' -count=5 -v` | **exit 0**，墙钟 16.7s，`ok … tests 15.652s`：`TestQA02_LN002MemberInviteHistoryImmediateAtReady` ×5（每轮 32 个 Manager 视角，共 160 次 WaitReady 后立即读取精确完整）；`TestQA02_LN002OneShotCLIInviteListSubprocess` ×5（真实一次性子进程：管理员 `invite list --json`×5、玩家×6、房主×1、`invite show`×2、`version`×2；管理员 A(replaced)+B(active) 2 条不含房主 H，玩家 A(replaced)+B(invalid/role_changed)+C(active) 3 条，房主见全部 4 条，原始 JSON 无 `code`/`key_hash`/`key` 字段）；**无 SKIP/FAIL**。日志 `.tools/tmp/t6-ln002-qa-count5.log` |
| 7 | LN-002 桌面回归：cwd `desktop`，`.tools/go/bin/go.exe test . -run '^TestDesktopIntegrationV2MemberInviteHistoryAtOnline$' -count=10 -v` | **exit 0**，墙钟 4.4s，`ok …/desktop 3.719s`：**10 PASS / 0 FAIL**（每轮真实 `gamelink-server` 0.2.1 子进程 + 真实 `client.Manager` 2.0.1；管理员生成/替换邀请码 → 真实退出 + 同数据目录重启 → `WaitReady` 返回立即 `GetBootstrap` 为 online + replaced/active 完整历史 + 恢复的当前 GLI2 明文，首份 online `state-changed` 推送同样完整；降为玩家后仅自己历史 replaced+invalid/role_changed 且明文清除，不含房主记录）。日志 `.tools/tmp/t6-ln002-desktop-count10.log` |
| 8 | LN-003 QA04 压力：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=100 -v` | **exit 0**，墙钟 28.4s，`ok … tests 27.439s`；**100 PASS / 0 FAIL**（每轮 4 个真实 `client.Manager` 经 `restartWithClients` 屏障重启并校验新会话、`Revision >= 重启前+1`、角色/隧道/TCP+UDP 回显恢复）。与 `t4` 的修复前基线 `-count=200` 35 FAIL / 修复后 `-count=50` 50 PASS、`-count=200` 200 PASS 相互印证。日志 `.tools/tmp/t6-qa04-count100.log` |
| 9 | raw-only restart 多轮：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA04_PersistenceServer|TestQA03_FingerprintBindingServer)$' -count=5 -v` | **exit 0**，墙钟 14.0s，`ok … tests 12.880s`：`TestQA04_PersistenceServer` ×5 + `TestQA03_FingerprintBindingServer` ×5 = **10 PASS / 0 FAIL**（两处仅原始协议客户端的 `env.restart()` 保持安全用法）。日志 `.tools/tmp/t6-restart-raw-count5.log` |
| 10 | 最终文档快照 QA09/QA10：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_|TestQA10_' -count=1 -v` | **exit 0**，`ok github.com/game-link/game-link/tests 38.868s`：8 个顶层测试全部 PASS、0 FAIL、0 SKIP（`TestQA09_RepositoryHygieneAndSecretScan`、`TestQA09_RuntimeArtifactsContainNoKeys`、`TestQA09_SecretStoreMagicSync`、`TestQA10_DeployStaticReview`，以及 `-run` 前缀同时匹配的 `TestQA09_OldVersionIncompatible`、`TestQA09_MalformedAndUnknownRequests`、`TestQA09_LimitsResourcesAndRateLimits`、`TestQA09_SourceCopyWithoutGit`）；QA09 卫生/敏感扫描最终受控候选集 `candidates=254 textScanned=242 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32`（合成向量精确放行，无违规）；QA10 子测试 `dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v021`、`docker_runtime_availability` 全 PASS（后者记录 `DOCKER-UNAVAILABLE`，仅静态审查，未实跑 Docker） |
| 11 | 无 `.git` 受控源码副本（最终快照） | **exit 0**：254 个受控文件复制到 `hasGit=False` 的 `.tools/tmp/t6-nogit/`（另复制被忽略的生成物 `desktop/frontend/dist/` 16 文件用于桌面 `//go:embed` 编译）；`gofmt`/`go vet`/`go build`、根模块 `go test ./... -count=1 -timeout 15m -v`（10 个包全部 ok，顶层 **216 PASS / 0 FAIL / 1 SKIP**——仅防递归的 `TestQA09_SourceCopyWithoutGit`，`tests` ok 46.417s）与桌面模块 `go vet`/`go test ./... -count=1 -v`（`desktop` ok 5.735s、`desktop/shell` ok 1.633s，**22 PASS / 0 FAIL**）全部通过 |
| 12 | Linux 交叉（`GOOS=linux GOARCH=amd64 CGO_ENABLED=0`）：`scripts/go.ps1 build ./...`、`vet ./...`、9 个包 `test -c -o .tools/tmp/t6-linux/<pkg>.test ./<pkg>`、`go list` 核对 `client` 的 Linux 文件选择 | **全部 exit 0**（§3.5，仅编译/静态检查，不表示 Linux 运行通过） |
| 13 | 版本输出与 exe 只读复核 | 见 §2.3/§2.4 与 §3.6；exe 两处 SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`、15,794,176 字节、PE `0.2.1`/`0.2.1.0`、`NotSigned`；临时二进制均在忽略目录并在验证后清理，不入库/不交付 |
| 14 | `git diff --check`、`gofmt -l` 覆盖检查、`git status` | `git diff --check` 无输出（无空白错误）；t6 未改 Go/TS 源码/测试，gofmt 状态与根/桌面质量门一致；提交后 `git status --short` 为空（§8） |

### 3.2 QA09 / QA10 静态审查结论（最终快照）

**命令与结果**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_|TestQA10_' -count=1 -v` → **exit 0**，`ok github.com/game-link/game-link/tests 38.868s`；8 个顶层测试全部 PASS、0 FAIL、0 SKIP（`-run` 前缀同时匹配了既有通用测试 `TestQA09_OldVersionIncompatible` 0.06s、`TestQA09_MalformedAndUnknownRequests` 8.04s、`TestQA09_LimitsResourcesAndRateLimits` 0.10s，均 PASS）。本次候选集为最终文档定稿后的受控文件集（含本报告与更新后的 README/发布/索引文档）：

| 测试 | 结果与关键证据 |
|---|---|
| `TestQA09_RepositoryHygieneAndSecretScan` | **PASS**（0.49s）：`candidates=254 textScanned=242 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32 (all loopback/RFC1918/RFC5737/doc-example/version-placeholder)`；合成 host key/邀请码向量仅精确放行既有 2/3 处，无新增违规；PNG/ICO 二进制扫描、`.gitignore` 忽略产物未跟踪、无运行期密钥/证书/状态文件；当前文件中旧回退魔数容器零命中 |
| `TestQA09_RuntimeArtifactsContainNoKeys` | **PASS**（0.05s，Windows 运行分支）：host 数据目录 `backend=dpapi secret store=secrets.dat`，其它文件 1 个逐字节无明文密钥/邀请码/载荷；guest 同样 `dpapi`/`secrets.dat`，其它文件 2 个无明文；服务端 debug 日志无敏感材料。`GLDPAPI2` 前缀/长度 ≥64 严格断言未放宽，未退回 `secrets.json` |
| `TestQA09_SecretStoreMagicSync` | **PASS**（0.00s）：日志 `secret store magic sync verified statically: non-Windows test fallback="GLFILE2" (file-test-fallback/secrets.json, 0600 assertion); Windows DPAPI="GLDPAPI2" (dpapi/secrets.dat, unchanged strict runtime assertion)`；扫描正则自检可命中当前魔数容器且不误伤实现源码 |
| `TestQA10_DeployStaticReview` | **PASS**（0.01s）：子测试 `dockerfile`（含 `ARG VERSION=0.2.1`）、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v021`（wails/info 固定 `0.2.1.0`/`0804`/`0409`/package/lock `0.2.1`、server `0.2.1`、CI `VERSION=0.2.1`、协议 `2`/`gamelink/2`/datagram `2`、client `2.0.1`）全部 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE: docker CLI not found on this host; image build/run, compose up, healthcheck and Linux runtime behavior are NOT executed here`（仅静态审查，不因此宣称 Docker/Linux 通过） |
| `TestQA09_SourceCopyWithoutGit` | **PASS**（30.04s）：测试自身把受控源文件复制到临时无 `.git` 目录并执行构建/测试/关键 QA 与卫生扫描，作为本报告 §3.3 显式副本的交叉印证 |

**范围**：以上均为 Windows 可执行范围。真实 Linux 上 `TestQA09_RuntimeArtifactsContainNoKeys` 的非 Windows `GLFILE2`/`secrets.json`/0600/日志与合成指纹分支、Linux 全量 `tests`、`-race` 均 **NOT RUN**（见 §4）；`DOCKER-UNAVAILABLE` 为环境事实，不是产品失败。最终报告文本中未内嵌任何真实密钥、邀请码、私钥或非占位地址。

### 3.3 无 `.git` 受控源码副本测试（最终快照）

**副本构建**：`git -c core.quotepath=false ls-files -co --exclude-standard` 列出最终工作树受控文件 **254** 个，逐个复制到被忽略的 `.tools/tmp/t6-nogit/`（实测 `hasGit=False`，无 `.git` 目录）；另复制被忽略的生成物 `desktop/frontend/dist/`（16 个文件，vite 生产构建输出）仅用于满足桌面 Go `//go:embed all:frontend/dist` 编译，不属受控源码。未复制 `.tools/`、`node_modules/`、`.agent-teams/`、`dist/` 或任何真实运行数据/配置。

环境：隔离工具链 `.tools/go`（Go 1.27.5），`GOROOT`/`GOPATH`/`GOCACHE`/`GOTMPDIR` 指向仓库 `.tools/`；`GAMELINK_QA_COPY_CHILD=1` 仅用于防止 `TestQA09_SourceCopyWithoutGit` 在副本内递归再复制（该用例在副本中 0.00s SKIP；同一用例在仓库工作区实际运行并通过，见 §3.2/§3.4）。

| 步骤（cwd=副本根，除注明外） | 退出码 / 墙钟 | 结果 |
|---|---|---|
| `gofmt -l .` | 0 / 0.1s | 无输出（干净） |
| `go vet ./...` | 0 / 1.6s | 通过 |
| `go build ./...` | 0 / 1.2s | 通过 |
| `go test ./... -count=1 -timeout 15m -v` | **0 / 48.9s** | 根模块 10 个包全部 `ok`：`client` 17.570s、`cmd/gamelink-client` 11.038s、`cmd/gamelink-server` 7.867s、`pkg/config` 3.169s、`pkg/invite` 1.556s、`pkg/protocol` 8.241s、`pkg/transport` 5.142s、`pkg/zbase32` 1.531s、`server` 32.459s、`tests` 46.417s；顶层 **216 PASS / 0 FAIL / 1 SKIP**（仅防递归 `TestQA09_SourceCopyWithoutGit`）；副本内 `TestQA09_RepositoryHygieneAndSecretScan` PASS，`candidates=254 textScanned=242 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32`；QA04、LN-002（Manager + 真实 CLI 子进程）、`tests -count=1` 全部在无 `.git` 副本中通过 |
| cwd `desktop`：`gofmt -l .` | 0 / 0.0s | 无输出（干净） |
| cwd `desktop`：`go vet ./...` | 0 / 0.6s | 通过 |
| cwd `desktop`：`go test ./... -count=1 -v` | **0 / 6.9s** | `desktop` ok **5.735s**（`FullFlow` 3.18s、`CloseReleaseAndRestart` 0.26s、`MemberInviteHistoryAtOnline` 0.24s + 6 单测）；`desktop/shell` ok **1.633s**（13 用例）；顶层 **22 PASS / 0 FAIL** |

**结论**：最终受控文件集可在无 `.git` 环境下从零完成 gofmt、vet、build、根模块全部包测试与桌面模块 vet/test（含真实 `gamelink-server` 子进程 + 真实 `client.Manager` 集成与 LN-002 回归），不依赖 git 元数据或仓库外的受控文件；日志在 `.tools/tmp/t6-nogit-*.log` 与 `t6-nogit-summary.txt`（忽略目录）。验证后副本目录已删除，不进入仓库/归档。

### 3.4 关键修复回归与审查备注

- **LN-001**：`TestQA09_SecretStoreMagicSync` 在 Windows 上也实际执行，静态核对 `client/secret_other.go`（`!windows`、`GLFILE2\n`、`file-test-fallback`/`secrets.json`）与 `client/secret_windows.go`（`GLDPAPI2`、`dpapi`/`secrets.dat`），并自检扫描正则能命中当前魔数容器且不误伤实现源码。Windows 运行期产物断言保持严格：host/guest `backend=dpapi`、`secrets.dat` 以 `GLDPAPI2` 开头、长度 ≥64、逐字节无明文密钥/邀请码/载荷；未出现 `secrets.json`。**真实 Linux 上非 Windows 分支的 `GLFILE2` 魔数、0600 权限、无 `secrets.dat`、日志文本与隔离运行仍未执行**（Windows 无法运行 `!windows` 分支）。
- **LN-002**：QA 的 32 轮/次语义与管理端/玩家/另一管理员/访客四种视角在本轮 ×5 中重复通过；管理员 m 精确 8 条（自己 4 + 当前玩家 p 4，不含房主 H/另一管理员 X），玩家 p 仅自己 4 条，另一管理员 n 自己 X + 玩家 p 4 = 5 条，访客 g 0 条；`CurrentInvite`/`OwnInvite` 与 active 记录匹配；JSON 无密钥字段。真实 CLI 子进程路径覆盖 `invite list`/`invite show`/`version` 的一次性进程语义（每次重新打开 Manager，无 sleep/无长驻 `run`）。桌面回归覆盖 App 绑定层与首份 `state-changed` 推送。**未发现产品缺陷**。
- **LN-003**：t6 复跑 `-count=100` 全过；与 `t4` 记录的修复前基线（`-count=200` 时 35 FAIL，全部 `qa_persistence_test.go:484` EOF/强制关闭）及修复后 `-count=50`/`-count=200` 全过形成对照。屏障只等待客户端公开状态、无固定 sleep 掩盖；产品数据面未改。
- **稳定性**：`tests -count=2 -shuffle=on` 两轮乱序 72 PASS / 0 FAIL；`TestQA09_SourceCopyWithoutGit` 两轮分别在 30.23s/31.61s 内通过（其内部在临时无 `.git` 目录执行构建/测试/QA09 卫生扫描），与 §3.3 的显式无 `.git` 副本互相印证。

### 3.5 Linux 交叉编译与静态检查（仅编译）

命令环境：`GOOS=linux`、`GOARCH=amd64`、`CGO_ENABLED=0`；`scripts/go.ps1` 使用隔离工具链。产物写入被忽略的 `.tools/tmp/t6-linux/`，验证后已删除，不入库、不交付。

| 检查 | 结果 |
|---|---|
| `scripts/go.ps1 build ./...` | exit 0 |
| `scripts/go.ps1 vet ./...` | exit 0 |
| `test -c`（ELF 魔数 `7F454C46`） | `tests.test` 15,776,831 字节；`client.test` 15,118,465；`cmd-gamelink-client.test` 14,808,248；`cmd-gamelink-server.test` 13,557,765；`server.test` 14,308,245；`pkg-config.test` 6,442,178；`pkg-invite.test` 5,029,100；`pkg-protocol.test` 6,593,103；`pkg-transport.test` 12,664,970；9 个全部 exit 0 |
| `go list` 核对 `./client`（Linux 目标） | `GoFiles` 含 `secret_other.go`、`fingerprint_other.go`；`IgnoredGoFiles` 为 `fingerprint_windows.go`、`secret_windows.go`，即 Linux 目标确实编入 `GLFILE2` 测试回退实现而非 DPAPI 实现；Linux 交叉编译不执行任何 Linux 测试 |

### 3.6 版本输出实测（临时构建，已清理）

| 二进制/命令 | 输出 |
|---|---|
| 服务端默认构建 `gamelink-server.exe version`（`-trimpath -ldflags "-s -w"`） | `gamelink-server 0.2.1 (protocol v2)` |
| 服务端覆盖构建 `gamelink-server-9.9.9.exe version`（`-ldflags "-s -w -X main.version=9.9.9"`） | `gamelink-server 9.9.9 (protocol v2)`（ldflags 覆盖保留） |
| 客户端 `gamelink-client.exe --version` | `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)` |
| 客户端 `gamelink-client.exe --json version` | `{"alpn":"gamelink/2","name":"gamelink-client","protocol":2,"version":"2.0.1"}`（格式化 JSON 输出；字段值一致） |
| exe 只读核对 | 见 §2.4；`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节一致、SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`、15,794,176 字节、`FileVersion/ProductVersion=0.2.1`、原始 `0.2.1.0`、`NotSigned` |

## 4. 未实跑边界（如实披露，不宣称通过）

1. **真实 Linux 运行**：Docker 8443/udp 的 0.2.1 镜像构建/版本/启动/健康检查/只读根/host 网络/持久化/重启、v0.2.0→v0.2.1 保数据升级与 v0.1.x 全新初始化抽检；systemd 443/udp 的非 root + `CAP_NET_BIND_SERVICE`、`ProtectSystem=strict`、`StateDirectory`/`ReadWritePaths`、`healthcheck`、SIGTERM 优雅停机/重启恢复与升级抽检；Linux 上 `go test -race -count=1 ./...`；Linux 上 `TestQA09_RuntimeArtifactsContainNoKeys` 的 `GLFILE2` 魔数/0600 权限/日志断言、`file-test-fallback`/`secrets.json` 与合成指纹分支、全量 `tests` 与 `-count=2 -shuffle=on`；`server/init_owner_unix_test.go` 的 Unix 属主保留测试；Linux 上 QA04 压力多轮与 LN-002 一次性 CLI 子进程（真实 Linux 指纹/OS 语义）。本机无 Docker CLI（`TestQA10` 记录 `DOCKER-UNAVAILABLE`）、无 systemd、无 gcc/cgo；交叉编译/静态检查通过不等于 Linux 运行通过。由 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 阶段 A/B/C 覆盖，报告交回前不得写成实机通过。
2. **真实 Windows 桌面人工交互（v0.2.1 exe）**：`dist/GameLink.exe` 的启动、WebView2 窗口渲染/交互、通知区托盘左键/双击/右键动态菜单/置灰刷新与通知气泡、关闭询问三态与「记住选择」、最小化到托盘、`WM_QUERYENDSESSION` 关机/注销、任务栏最小化差异、真正首屏与真实退出重启后界面邀请记录展示（LN-002 在真实 WebView2 中的呈现）、SmartScreen/代码签名/杀软。t3/t4/t6 **均未启动 release exe**；仅 App 绑定级真实 server/client Go 集成测试与前端 vitest/vite 构建通过，不能替代真实桌面会话。按 [`desktop/README.md`](../desktop/README.md) 第 7 节与 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 阶段 W 人工复核或如实标 `NOT RUN`。
3. **真实硬件设备指纹与真实 DPAPI 跨环境**：`MachineGuid`+SMBIOS UUID/卷序列号真实读取、换主板/重装/克隆后哈希变化；自动化测试使用合成指纹；Windows 临时目录真实 DPAPI 存储已由运行期测试覆盖，但跨用户/跨机器与真实硬件变化未验证。
4. **公网/WAN、跨 NAT/防火墙、真实多台设备、QUIC 抗丢包/路径 MTU**：全部自动化端到端在回环（`127.0.0.1`、`127.77.x.y`）完成；外部可达性（复测阶段 D）为条件项，无可控第二台外网主机时如实标 `NOT RUN`。
5. **Docker/GitHub Actions/代码签名/供应链**：真实 Docker 构建/运行/compose/healthcheck 仅静态审查（`DOCKER-UNAVAILABLE`）；GitHub Actions 仅本地 YAML/静态断言，未在 GitHub 实跑；exe 未签名，可能触发 SmartScreen，t6 不触发/不绕过；未做第三方依赖/供应链审计；未实际拉取镜像或验证容器内二进制版本（仅源码构建与服务端默认版本实测）。
6. **Wails 构建可复现性**：`wails build`/Go 桌面构建非跨环境逐字节可复现；候选来自 t3 一次本地构建并经 t4/t6 只读核对一致，t6 未重建；若维护者重建得到不同哈希，必须按 §2.4 规则同步全部文档并生成匹配的 `SHA256SUMS`。
7. **独立进程的真实服务端重启与真实 CLI 子进程**：QA 的 LN-002 真实 CLI OS 子进程已实跑；桌面集成使用真实 `gamelink-server` 子进程由 t3 覆盖；QA 的服务端持久化重启仍为进程内真实 `server.New → Shutdown → New`（同状态文件/端口/证书），t6 未新增独立 OS 进程的服务端重启脚本（真实 Linux 上可按复测任务书抽检）。真实 Linux 上的 CLI 子进程未运行。
8. **发布冻结动作**：annotated `v0.2.1` 标签、`dist/` 源码归档（tar.gz/zip）、新版 `SHA256SUMS`、发布交接说明、推送与 GitHub Release 附件**未由 t6 执行**，留给 captain（第 6 节）；仓库未配置远端。

## 5. 已确认的非阻断遗留与后续注意事项

- **无阻断/高/中未决产品缺陷**：`t4` 独立 QA 与 t6 复核均未发现需要实现方返工的新产品缺陷；三项复测问题（LN-001/002/003）均已在对应范围修复并通过 Windows 可执行范围内的独立回归。Linux 真实运行项按第 4 节留待外部复测。
- **LN-002 语义边界（既有设计，非缺陷）**：修复保证“当前角色可见的邀请历史在就绪时完整、同步失败不静默”；不改变可见范围/历史 128 条淘汰/角色变更使邀请失效/服务端仅在特定变化广播 `EVENT_INVITE_STATE` 等协议语义。晋升管理员且无自己 active 邀请时由客户端在检测到角色变化后主动重拉（一次 RTT 内完成）；读取时二次过滤保证降权在同一快照生效时刻即隐藏越权记录；邀请列表反映服务端在请求处理/事件生成时刻的状态，随后并发变化由后续事件补齐。离线时仍不能生成/更换邀请码（`RefreshNetwork` 需要在线会话）。
- **测试回退非生产**：非 Windows `secrets.json`（`GLFILE2`，0600，`file-test-fallback`）与合成指纹仅用于自动化/协议验证，不提供 DPAPI 或真实硬件指纹语义；Windows 生产始终 `GLDPAPI2`/`secrets.dat`。`t2` 的测试夹具限流放宽仅作用于测试服务端，产品默认值（`join_attempts_per_minute_per_ip=20` 等）未变。
- **质量门记录存档位置**：t6 证据日志位于被忽略的 `.tools/tmp/t6-*.log` 与 `t6-gates-summary.txt`（不进入 git 或归档）；`tests/QA-REPORT.md` §9 的 `.tools/tmp/qa-021-*.log` 为 t4 本地证据，同样不入库；验收数字以本报告与 QA 报告正文为准。
- **归档/校验边界**：v0.2.1 源码归档与新版 `SHA256SUMS` 由 captain 在最终提交上生成；本报告与其它会被打进归档的文档均不内嵌归档哈希；exe 候选哈希 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434` 已记录在本报告与多份文档中，`SHA256SUMS` 生成后请核对一致。

## 6. 发布交接清单（captain 负责）

1. **确认最终提交与工作区**：以本报告所在的 `main` 提交为发布候选提交（`git log -1`、`git status --short` 为空）；不修改实现/测试/文档内容，除非发现归档/校验问题需要补提交并相应更新本报告证据。
2. **创建 annotated 标签**：在最终提交上创建并签名/注释 `v0.2.1`（如 `git tag -a v0.2.1 -m "Game Link v0.2.1"`）；保留历史 `v0.1.0`/`v0.1.1`/`v0.2.0` 标签不动。
3. **生成 v0.2.1 源码归档（由 captain 执行，t6 未生成）**：在最终提交上生成本地 `dist/game-link-v0.2.1-source.tar.gz` 与 `dist/game-link-v0.2.1-source.zip`（建议顶层目录 `game-link-0.2.1/`，用 `git archive` 仅打包提交内受控文件；确认不含 `.git/`、`.tools/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、`dist/`、真实配置/证书/密钥/状态/日志、`.agent-teams/`）。核对归档清单包含 254 个受控文件（含本报告、`docs/release-v0.2.1.md`、`docs/server-retest-v0.2.1.md`、`client/invite_sync_ln002_test.go`、`desktop/invite_sync_ln002_test.go`、`tests/qa_ln002_invite_sync_test.go`、`tests/QA-REPORT-v0.2.0.md`、`tests/QA-REPORT.md` 等）。
4. **生成新版 `dist/SHA256SUMS`**：包含三行实际 SHA-256——`GameLink.exe`（候选值应为 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`，15,794,176 字节，生成前用 `Get-FileHash`/`sha256sum` 实测确认未变）、`game-link-v0.2.1-source.tar.gz`、`game-link-v0.2.1-source.zip`（归档哈希不写入会被打入归档的文档，只存在于随附 `SHA256SUMS`/Release 页面）。旧 v0.2.0 归档与旧 `SHA256SUMS` 已由 t6 清理，无需再处理。
5. **可选复测交接文件**：如需 `dist/RETEST-HANDOFF-v0.2.1.md`，由 captain 基于 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)、本报告 §4 与随附 `SHA256SUMS` 生成；t6 未生成任何最终交接文件。Linux 测试方按复测任务书第 2 节用 `sha256sum -c SHA256SUMS` 校验归档，Windows 附件 `GameLink.exe` 单独校验。
6. **交付/发布**：将 `GameLink.exe`（未签名）、v0.2.1 源码归档、`SHA256SUMS`、本报告、`tests/QA-REPORT.md`、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release.md`](release.md)、[`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 作为发布候选与复测材料交付；推送、GitHub Release 上传与外部测试机分发由维护者/captain 执行（仓库未配置远端）。
7. **冻结后注记**：captain 完成标签/归档/校验后，可参照 v0.2.0/v0.1.1 的做法在本报告顶部追加“发布冻结注记”，说明冻结后的实际交付状态；本报告正文中“t6 交付时（冻结前）”的表述属历史快照。若归档时发现受控文件清单或哈希与冻结时不一致，应以实际冻结产物为准并在注记/校验文件与相关文档（如记录 exe 哈希的文件）中同步修正。
8. **若重新构建 exe**：必须按 §2.4“重新构建规则”同步全部记录候选大小/SHA-256/PE 的文档，并生成匹配的新 `SHA256SUMS`；这不属于本次候选值，除非 captain 有意重建。

## 7. 验收对照表（t6 / release-v021）

| 要求 | 状态 | 证据 |
|---|---|---|
| (1) 审查 `v0.2.0..HEAD`：LN-001/002/003 修复符合范围；协议仍 `gamelink/2`；服务端无意外功能改动；客户端/CLI 2.0.1 修复；桌面 0.2.1 重建；tests/QA/当前 docs 一致；历史 v0.2.0 文档加注 | ✅ | §2.1–§2.6；`pkg/`、`docs/protocol.md`、`client/secret_*.go`、compose/systemd/示例配置零差异；`server/` 仅 `deploy_test.go`；新增/修改文件均属补丁范围；历史文档仅 +2 行注记、QA 基线逐字节归档 |
| (2) 版本/产物核对；exe 与 `desktop/build/bin` 一致并记录大小/SHA；gui 产物为最新；必要时重建；清理 `dist/` 旧 v0.2.0 归档/旧 `SHA256SUMS`/旧交接并保留 v0.2.1 exe；清理仓库/忽略临时遗留二进制 | ✅ | §2.3–§2.4；server 0.2.1、client 2.0.1、PE 0.2.1/0.2.1.0、Dockerfile/CI 0.2.1；exe 15,794,176 字节/SHA `e2ba25a3…7434` 两处字节一致、mtime 晚于全部构建输入、未重建；`dist/` 仅剩 `GameLink.exe`；旧验证二进制/目录已清理；仓库根无遗留 |
| (3) 实跑确认：根/桌面质量门、无缓存桌面 Go、`tests -count=2 -shuffle=on`、关键 LN-002 回归、QA04 重启压力多轮、QA09/QA10（最终文档后）、无 `.git` 副本、Linux 交叉 build/vet/test -c；如实列明未实跑项 | ✅（Windows 可执行范围/仅编译范围） | §3.1–§3.6；根/桌面质量门 exit 0、desktop Go 无缓存 exit 0、72 PASS/0 FAIL、LN-002 各包 ×5/桌面 ×10、QA04 100/100、raw 10/10、QA09/QA10 PASS、无 `.git` 副本全量通过、Linux 交叉全 0；未实跑边界见 §4 |
| (4) 编写 `docs/final-acceptance-v0.2.1.md`（结论/变更面/证据/exe/边界/交接清单）；保留 `final-acceptance-v0.2.0.md` 历史并加注；确保 README/docs 索引链接 | ✅ | 本报告；`docs/final-acceptance-v0.2.0.md` 顶部历史注记 +2 行并链接本报告；`README.md` 文档索引、`docs/development.md` 文档索引/目录树、`docs/release.md`、`docs/release-v0.2.1.md`、`docs/release-v0.2.0.md` 注记均链接本报告 |
| (5) 全部最终改动提交 `main`，工作区干净；不 tag/不推送/不生成最终归档；报告最终 commit、exe 大小/SHA、测试结果、待外部项与冻结清单 | ✅ | §2.1、§8；提交后 `git status --short` 为空；`git tag -l` 仍为 `v0.1.0`/`v0.1.1`/`v0.2.0`（无 `v0.2.1`）；`git remote` 为空、未推送；`dist/` 仅 `GameLink.exe`（无归档/`SHA256SUMS`）；最终 commit 见 `git log -1` 与提交后给 captain 的报告 |

## 8. 最终快照收尾与提交记录

- **最终受控改动提交**：全部 **57 个文件（50 修改 + 7 新增、0 删除；4,408 插入 / 572 删除行）**已提交到 `main`，提交信息为 `release: Game Link 0.2.1 (LN-001/002/003 fixes, invite sync client 2.0.1, docs, QA and final acceptance)`。本报告所在的最终提交哈希见 `git log -1`、`git rev-parse HEAD` 与提交后给 captain 的 t6 集成报告（本报告不内嵌自身哈希）。提交后核对：`git status --short` 为空（工作区干净）；`git tag -l` 仍只列出 `v0.1.0`、`v0.1.1`、`v0.2.0`（无 `v0.2.1`）；`git remote` 为空、未推送；`dist/` 仅 `dist/GameLink.exe`（15,794,176 字节 / SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`，无源码归档、无 `SHA256SUMS`、无交接文件）。
- **最终快照复跑（写入本记录后、提交前在同一工作树最终字节上）**：
  - 根质量门 `pwsh -NoProfile -File scripts/check.ps1`：**exit 0**，墙钟 **69.7s**（`[ok] gofmt`、`[ok] go vet`、`[ok] go test`、`[ok] go build`；`tests` 63.710s，含最终受控候选集 QA09/QA10 扫描）；日志 `.tools/tmp/t6-final-check-root.log`。
  - QA09/QA10 聚焦（最终文档字节）：**exit 0**，`ok github.com/game-link/game-link/tests 0.623s`；`TestQA09_RepositoryHygieneAndSecretScan` PASS（`candidates=254 textScanned=242 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32`）、`TestQA09_RuntimeArtifactsContainNoKeys` PASS（host/guest `dpapi`/`secrets.dat`）、`TestQA09_SecretStoreMagicSync` PASS、`TestQA10_DeployStaticReview` PASS（`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`）；含无 git 自检与通用测试的全量 `TestQA09_|TestQA10_` 聚焦为 exit 0、`ok … 38.868s`；日志 `.tools/tmp/t6-final-qa-focus.log`、`.tools/tmp/t6-final-qa09-qa10.log`。
  - 文档自检（最终文档字节）：**exit 0**；15 个目标文档 / 25 个全部文档；`file_links=723 broken_links=0`、`anchor_links_checked=29 broken_anchors=0`、`bad_fences=0`、`tables=65 bad_tables=0`、`sensitive_hits=1`（仅原有 `docs/security.md` 的 Docker 网桥私有保留示例地址，本报告复述时已脱敏，不在新文档中写入该字面量）、目标文档旧回退魔数字面量 0 处；日志 `.tools/tmp/t6-docs-selfcheck.log`。
  - 无 `.git` 副本：完整结果见 §3.3（254 个受控文件，`hasGit=False`；根模块 10 包全量 216 PASS/0 FAIL/1 SKIP 防递归、`tests` 46.417s，桌面模块 22 PASS/0 FAIL；`gofmt`/`vet`/`build` 全部 exit 0）；写定最终文档后把更新后的文档同步进副本，在无 `.git` 目录中复跑 QA09 卫生/敏感扫描与魔数同步聚焦，结果与工作区一致（`candidates=254` 等），随后删除副本目录。
- **清理收尾**：`.tools/tmp/t6-verify/`（临时版本二进制）、`.tools/tmp/t6-linux/`（Linux 交叉测试二进制）、`.tools/tmp/t6-nogit/`（无 `.git` 副本）均已删除；`.tools/tmp/` 仅保留被忽略的文本日志与自检脚本，不进入版本库或归档。`dist/` 仅 `GameLink.exe`；被忽略的 `desktop/build/bin/GameLink.exe`（与 `dist` 字节一致）与 `desktop/frontend/dist/`（vite 重建输出 16 个文件）保留为构建产物。
- **交接**：captain 按第 6 节在最终提交上创建 annotated `v0.2.1` 标签、生成 v0.2.1 源码归档（tar.gz/zip）与含实际哈希的 `dist/SHA256SUMS`（可附 `RETEST-HANDOFF-v0.2.1.md`），并执行/安排推送与 GitHub Release；`t6` 不执行这些冻结动作。真实 Linux 复测与真实 Windows 桌面人工复核结果由外部测试方/captain 后续补充，不改变本报告对 Windows 可执行范围与未实跑边界的区分。

---

*报告结束。本报告由 `architect`（`t6 [release-v021]`）在最终集成提交上编写；实现/测试/桌面重建/QA/文档分别来自 `t1`–`t5` 并经本报告复核。后续发布冻结与外部复测结果由 captain/维护者与测试方补充，不改变本报告对 Windows 可执行范围与未实跑边界的区分。*
