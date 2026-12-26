# Game Link（鸽链）v0.2.0 最终集成验收报告

> **历史存档注记（v0.2.1 时添加，v0.2.2/v0.2.3/v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本报告是 **v0.2.0** 最终集成验收原文（`t8/release-v2`），仅作历史记录。文中的结论、版本号、exe 大小/SHA-256/PE、质量门与独立 QA 数字、未实跑边界及发布交接**均对应 v0.2.0，不适用于 v0.2.4**；其中引用的 `release.md` 现已更新为 v0.2.4 发布候选清单。[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md) 与 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md) 均为历史归档；v0.2.4 最终验收报告 `docs/final-acceptance-v0.2.4.md` 待 `t7/release-v024` 产出。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 下文正文保留 v0.2.0 原文。

> **当前版本：v0.2.0（发布候选）**　**协议：`gamelink/2`（ProtocolVersion=2、ALPN `gamelink/2`）**　**验收日期：2026-12-25（Asia/Shanghai）**　**任务：`t8 [release-v2]`**（Timeline `tree-73d7a841228d648f`）　**执行：`architect`（协议架构师 / 集成工程师）**
>
> **适用范围**：本报告针对 **v0.2.0 / `gamelink/2`**，汇总最终集成阶段的差异/版本审查、在 Windows 开发机上实际复跑的质量门与独立 QA、无 `.git` 受控源码副本测试、Linux 交叉编译/静态检查、Windows 单 exe 只读复核、未实跑边界与发布交接。发布说明与升级指南见 [`release-v0.2.0.md`](release-v0.2.0.md)，完整发布清单见 [`release.md`](release.md)，独立 QA 报告见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md)，Linux 复测任务书见 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)，协议契约见 [`protocol.md`](protocol.md)。
>
> **历史版本**：v0.1.1 最终集成的历史记录见 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)，v0.1.0 见 [`final-acceptance.md`](final-acceptance.md)；旧发布/验收/复测文档均已标记为历史归档，其版本号、哈希、部署端口/能力、`GLI1` 邀请码与流程**不适用于 v0.2.0**，本报告不混用。
>
> **脱敏声明**：本报告仅使用仓库相对路径、占位符、回环/文档示例地址与合成测试数据，不包含真实服务器、域名、密钥、邀请码、证书、个人数据或本机绝对路径。文中的 `0.2.0.0` 等点分数字是 Windows 版本资源固定版本号，不是 IPv4 地址；合成协议测试向量只存在于协议文档与测试文件中，本报告不内嵌完整向量。
>
> **发布冻结注记（captain，2026-12-25）**：captain 已在本报告所在的最终发布提交上创建 annotated `v0.2.0` 标签，并在本地 `dist/` 生成、冻结 v0.2.0 源码归档（`game-link-v0.2.0-source.tar.gz` / `.zip`）与新版 `SHA256SUMS`（实际哈希见随附 `SHA256SUMS`，不内嵌进归档）。本报告正文中关于“尚未归档 / 未 tag / 未生成新版校验文件 / `dist/` 仅含 exe”等表述是 **t8 交付时（冻结前）的历史快照**，不适用于冻结后的交付状态；当前交付状态以 git 标签 `v0.2.0`、[`docs/release.md`](release.md) 与 `dist/SHA256SUMS` 为准。仓库未配置远端，推送与 GitHub Release 上传由维护者执行。真实 Linux 复测、`-race` 与真实 Windows 桌面（WebView2/托盘）的人工复核仍未完成，本报告不宣称这些项目已通过。

## 1. 结论

**最终集成结论：PASS（仅限本 Windows 开发机可执行范围）；v0.2.0 发布候选就绪，可交 captain 冻结、打标签、归档并交外部测试机复测。**

- **差异与版本一致**：协议 `ProtocolVersion=2` / ALPN `gamelink/2` / `DatagramVersion=2` / `FormatVersion=2` / `GLI2` / `ConfigVersion=2` / `StateVersion=2` 与共享包、服务端、客户端、桌面端、测试、部署模板、CI、当前文档全部对齐。`gamelink-server version` 实测 `gamelink-server 0.2.0 (protocol v2)`；`gamelink-client version` 实测 `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`；Dockerfile 默认 `ARG VERSION=0.2.0`、CI docker 作业 `--build-arg VERSION=0.2.0`；桌面元数据与 PE 版本资源为 `0.2.0` / `0.2.0.0`。未发现旧 v1 兼容逻辑混入（旧格式仅在明确拒绝/提示路径出现）；历史 v0.1.x 文档均保留并加历史说明。
- **部署模板未被破坏**：Docker Compose 仍为 host 网络 + 只读根 + 非 root `65532:65532` + `cap_drop: [ALL]` + 无 `cap_add` + 默认 `8443/udp`（`init --listen 0.0.0.0:8443`）；systemd 单元仍默认 `443/udp` 且仅 `CAP_NET_BIND_SERVICE`；示例配置为 v2 占位（直接加载必失败、替换为真实派生公钥后等于默认值）。release-v2 仅修正了 `deploy/docker-compose.yml` 与 `deploy/Dockerfile` 的过时注释措辞，不改任何部署语义。
- **质量门全通过（最终快照实测）**：根 `scripts/check.ps1`（gofmt/vet/test/build）exit 0；`desktop/scripts/check.ps1` exit 0（tsc、vitest 7 文件 67 用例、vite 生产构建、桌面 Go）；桌面 Go 测试无缓存复跑通过（含 2 个真实 `gamelink-server` v2 子进程 + 真实 `client.Manager` v2 集成测试）；`tests/ -count=2 -shuffle=on` exit 0（约 2 分钟，33 个顶层测试两轮乱序）；关键 v2 权限/持久化/多所有者 TCP+UDP/锁与配额/托盘与关闭测试显式复跑全部 PASS；QA09 仓库/敏感扫描与 QA10 部署静态审查 PASS；无 `.git` 受控源码副本内全量测试与 QA09/QA10 PASS；Linux 交叉编译（`GOOS=linux GOARCH=amd64 CGO_ENABLED=0`）与 Linux 目标 `go vet ./...` 通过（仅编译/静态检查，不宣称 Linux 实跑）。
- **exe 候选只读复核一致**：`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节一致（SHA-256 相同），**15,782,400 字节 / 约 15.05 MB**，SHA-256 **`ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`**，PE `FileVersion=ProductVersion=0.2.0`、固定版本 `0.2.0.0`、`FileDescription=Game Link（鸽链）桌面客户端`、`ProductName=Game Link（鸽链）`，**未签名**（`NotSigned`）。桌面 Go 源码/版本资源/生产前端自 t5 构建后未变（仅 `desktop/README.md` 更新），release-v2 **未重建**、未启动 release exe；文档（README、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.2.0.md`、`docs/server-retest-v0.2.0.md`）记录的候选大小/哈希与产物一致。若 captain/维护者后续重建得到不同哈希，必须同步上述文档并生成新的 `SHA256SUMS`（见第 6 节）。
- **清理与边界**：release-v2 已清理仓库根被忽略的遗留二进制 `gamelink-client.exe`、`desktop/desktop.exe` 及 `dist/` 中旧 v0.1.1 源码归档、旧 `RETEST-HANDOFF-v0.1.1.md`、旧 `SHA256SUMS`；当前 `dist/` 仅保留 v0.2.0 `GameLink.exe`。**未创建** v0.2.0 源码归档或新版 `SHA256SUMS`（留给 captain）。真实 Linux Docker 8443、systemd 443、`-race`、Linux 专属属主保留测试、真实硬件指纹变化、真实桌面 WebView2/托盘/关闭弹窗/OS 关机、公网/WAN、GitHub Actions 实际运行、exe 代码签名等**均未在本机实跑，不得视为通过**（详见第 4 节与 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)、[`desktop/README.md`](../desktop/README.md) 第 7 节人工清单）。

## 2. 提交、变更面与交付物

### 2.1 最终集成提交

| 项 | 内容 |
|---|---|
| 集成分支 | `main` |
| 基线提交 | `344cc4a`（`docs: finalize v0.1.1 release metadata`；既有 `v0.1.0`/`v0.1.1` 历史标签保持不变） |
| 最终集成提交 | 本报告所在的 `main` 提交（基线之后的下一次提交；哈希以 `git log -1`、`git rev-parse HEAD` 与 captain 收到的集成报告为准。本报告无法内嵌自身所在提交的哈希，避免自引用） |
| 工作区 | 提交后 `git status --short` 为空（干净）；被忽略的 `dist/`、`.tools/`、`desktop/build/bin/`、`desktop/frontend/dist/`、`desktop/frontend/node_modules/`、`desktop/frontend/wailsjs/`、`.agent-teams/` 不入库 |
| 标签/推送 | **未创建 `v0.2.0` 标签、未归档、未生成新版 `SHA256SUMS`、未推送**；由 captain 在最终提交上冻结（第 6 节） |
| 候选文件数 | **247 个**实际存在且进入版本库的文件（`git ls-files`：173 个保留的既有文件 + 74 个新增文件；`git ls-files -co --exclude-standard` 过滤工作区已删除的旧 v1 跟踪文件后同为 247） |
| 相对基线变更面 | **219 个文件**（`git diff --cached --name-status 344cc4a`：110 修改、35 删除、74 新增；`+49,818 / −29,495` 行） |

### 2.2 变更面摘要（相对 `344cc4a`）

v0.2.0 是协议与三端整体升级（非补丁式小改）：在基线工作树之上完成了 t1–t9 的全部交付并由 release-v2 集成。按领域归纳（精确文件清单以 `git diff --name-status 344cc4a` 为准）：

| 领域 | 主要路径（相对仓库根） | 摘要 |
|---|---|---|
| 协议与共享包 | `pkg/protocol/*`、`pkg/invite/*`、`pkg/config/*`、`pkg/transport/*`、`docs/protocol.md`、`docs/protocol-v2-notes.md` | v2 常量/角色权限辅助/昵称宽度/指纹哈希/全部消息与快照/新 Limits/RateLimits/GLI2/state_file v2 模型/域分离 v2；旧 v1 专用导出移除；共享包单测重写并新增 roles/nickname/state 测试 |
| 服务端 | `server/*`、`cmd/gamelink-server/*` | 持久化网络（v2 state 原子落盘/加载/拒绝 v1 与损坏）、房主离线/接管、显式删除、四级权限、每人一张邀请码、指纹唯一/永久拉黑、踢出、访客保留、管理员/房主锁、玩家配额降级与恢复、多所有者 TCP/UDP 中继、事件过滤与实时广播；版本 `0.2.0` |
| 客户端核心/CLI | `client/*`、`cmd/gamelink-client/*`、`go.mod`（`x/sys` 间接→直接）、`docs/client-v2-api.md` | Windows/测试回退设备指纹与变化失效、全局昵称/设备名同步、角色/成员/邀请 API、自建隧道 CRUD/锁/配额、多所有者 TCP/UDP 中继（房主/成员均可为所有者、仅回拨 `127.0.0.1:<本地登记端口>`、非自有在线隧道回环映射）、网络生命周期与重连、托盘 `ToggleAllTunnels`/状态事件；CLI 全命令与 `--json`，`ClientVersion=2.0.0` |
| 桌面端 | `desktop/*`（Wails 壳、`live_backend.go`、`tray*`/`shutdown*`/`shell/`、`integration_v2_test.go`、前端 `src/**`、`wails.json`、`build/windows/info.json`、`package*.json`、`README.md`） | 接入真实 `client.Manager` v2；昵称/设备名双层显示、角色权限与成员管理、按权限邀请记录/玩家固定 600s、隧道所有者与锁/配额/保留状态、Windows 原生托盘（`energye/systray v1.0.3` 纯 Go）、关闭偏好三态持久化与询问弹窗、生产构建裁剪 Mock/演示数据；版本 `0.2.0` |
| 独立 QA | `tests/*`（旧 v1 测试删除、新 `qa_*_test.go` 重写、`QA-REPORT.md` v0.2.0、`QA-REPORT-v0.1.1.md` 归档） | 33 个顶层测试：原始协议 + 真实 `client.Manager` 双驱动 + 无 `.git` 副本 + QA09 敏感/仓库扫描 + QA10 部署静态审查 |
| 部署/CI/示例 | `deploy/Dockerfile`、`deploy/docker-compose.yml`（仅注释）、`deploy/server.example.json`、`server/deploy_test.go`、`server/deploy_test.go`、`.github/workflows/ci.yml` | Dockerfile `ARG VERSION=0.2.0`/`EXPOSE 8443/udp`、非 root；compose 默认 8443/无 capability 保持；示例配置升 v2 占位并收紧断言；CI docker `VERSION=0.2.0`；release-v2 修正 compose/Dockerfile 旧术语注释 |
| 文档 | `README.md`、`SECURITY.md`、`docs/{architecture,deploy-docker,deploy-systemd,development,faq,release,release-v0.2.0,server-retest-v0.2.0,security}.md`、历史归档与加注（`docs/release-v0.1.1-checklist.md`、`tests/QA-REPORT-v0.1.1.md` 等）、本报告、文档索引同步 | 当前文档统一 v0.2.0 / `gamelink/2` 口径与升级说明；旧版本历史归档并在顶部加注；新增 v0.2.0 发布说明、Linux 复测任务书与最终验收报告；release-v2 同步了 checklist 状态与文档索引 |
| release-v2 集成收尾 | `deploy/docker-compose.yml`、`deploy/Dockerfile`（仅注释）、`docs/{final-acceptance-v0.2.0,release,release-v0.2.0,development}.md`、`README.md` | 修正旧术语注释、清理被忽略的根遗留二进制与 `dist/` 旧 v0.1.1 归档、记录最终质量门/无 `.git` 副本/exe 只读复核证据、更新发布检查表状态与交接边界。**未改任何 Go/TS 运行时实现、测试逻辑或共享包语义** |

### 2.3 版本、协议与部署一致性核对

| 组件 / 项 | 实测或核对值 | 证据位置 |
|---|---|---|
| 协议 | `ProtocolVersion=2`、`ALPN="gamelink/2"`、`DatagramVersion=2`、`FormatVersion=2`、`CodePrefix="GLI2"`、`ConfigVersion=2`、`StateVersion=2`；全部域标签 `gamelink/v2/*` | `pkg/protocol/version.go`、`pkg/invite/invite.go`、`pkg/config/*`、`docs/protocol.md`；单测冻结常量 |
| `gamelink-server` | 默认 `0.2.0`，`version` 输出 `gamelink-server 0.2.0 (protocol v2)` | `cmd/gamelink-server/main.go`；release-v2 临时构建实测输出 |
| `gamelink-client`（核心与 CLI） | `ClientVersion=2.0.0`，`version` 输出 `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)` | `client/client.go`、`cmd/gamelink-client/main.go`；单测与 release-v2 临时构建实测输出 |
| `GameLink.exe` | PE `FileVersion=ProductVersion=0.2.0`、固定 `0.2.0.0`、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`、`LegalCopyright=Copyright © 2026 Game Link contributors`；未签名 | `desktop/build/windows/info.json`、`desktop/wails.json`、`desktop/frontend/package.json`、`desktop/backend.go`；release-v2 只读核对 PE |
| 桌面/前端包元数据 | `wails.json productVersion=0.2.0`；`info.json` `FileVersion`/`ProductVersion` 固定 `0.2.0.0`、语言资源 `0.2.0`；`package.json`/`package-lock.json` `0.2.0` | `tests/qa_repo_review_test.go` QA10 `version_metadata_v020` PASS；release-v2 核对 |
| Docker 模板 | `ARG VERSION=0.2.0`；多阶段 `golang:1.27.5-alpine` → `distroless/static-debian12:nonroot`；`CGO_ENABLED=0 GOOS=linux`、`-trimpath`、`-s -w`；`USER 65532:65532`、`EXPOSE 8443/udp`、`VOLUME ["/var/lib/gamelink"]`、exec healthcheck；无 `USER root`/`cap_add` 语义 | `deploy/Dockerfile`；QA10 `dockerfile` 子测试 PASS；本报告 §3.2 静态审查 |
| Docker Compose 模板 | host 网络 + `read_only: true` + `user: "65532:65532"` + `cap_drop: [ALL]` + `no-new-privileges:true` + tmpfs `/tmp` + 单卷 `./data:/var/lib/gamelink` + `init --listen 0.0.0.0:8443` 流程；无 `cap_add`、无 `ports:`；release-v2 注释改为“网络/成员状态” | `deploy/docker-compose.yml`；QA10 `compose` 子测试 PASS |
| systemd 单元 | `User=gamelink`/`Group=gamelink`、`AmbientCapabilities=CAP_NET_BIND_SERVICE`、`NoNewPrivileges=true`、`StateDirectory=gamelink`、`ReadWritePaths=/var/lib/gamelink`、`ProtectSystem=strict` 等保持；示例 `init --state /var/lib/gamelink/state.json --listen 0.0.0.0:443`；默认原生 443/udp | `deploy/gamelink-server.service`；QA10 `systemd_unit` 子测试 PASS |
| v2 示例配置 | `deploy/server.example.json`：`version=2`、v2 limits/rate_limits 全默认、占位 `host_public_key` 非法且无建房密钥明文；直接 `LoadServer` 必失败、替换为真实派生公钥后加载校验通过且等于默认值；`_comment` 说明 v2/不兼容/8443 | `server/deploy_test.go` + QA10 `server_example_config_v2` PASS（t9 与 release-v2 复跑） |
| 旧 v1 隔离 | 旧 `GLI1` 邀请码 → `ErrUnsupportedVersion`；旧 `version=1` 服务端/客户端配置被拒绝；旧 `version=1` state → `ErrUnsupportedStateVersion`（不覆盖/不迁移）；旧 ALPN 无法握手；运行时仅保留明确的拒绝/提示文案，无兼容分支 | 共享包与 QA09 `TestQA09_OldVersionIncompatible`、`TestQA09_RepositoryHygieneAndSecretScan`；release-v2 检索确认 |
| 历史文档 | v0.1.0/v0.1.1 发布/验收/复测/QA 报告归档并在顶部注明历史；当前 README/SECURITY/docs 指向 v0.2.0；`docs/final-acceptance-v0.2.0.md` 为本报告 | 文档索引 `README.md`、`docs/development.md`、`docs/release.md`；QA09 扫描 |

### 2.4 Windows 单 exe 候选只读复核与 `dist/` 状态

| 项 | v0.2.0 实测 / 核对值 |
|---|---|
| 路径 | 仓库根 `dist/GameLink.exe`；Wails 原始输出 `desktop/build/bin/GameLink.exe`（两者字节一致，SHA-256 相同） |
| 大小 | **15,782,400 字节**（约 15.05 MB / 15.05 MiB） |
| SHA-256 | **`ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`** |
| 来源 | 桌面工程师（t5）以 `pwsh -NoProfile -File desktop/scripts/build.ps1` 构建（Wails v2.17.4、Go 1.27.5、`-trimpath`、production windows/amd64，内嵌生产前端）；t6/QA 只读核对；release-v2 再次只读核对一致 |
| PE 资源（release-v2 独立复核） | `FileVersion=0.2.0`、`ProductVersion=0.2.0`、`FileDescription=Game Link（鸽链）桌面客户端`、`ProductName=Game Link（鸽链）`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`、`LegalCopyright=Copyright © 2026 Game Link contributors` |
| 签名 | **未签名**（`Get-AuthenticodeSignature` 状态 `NotSigned`）；首次运行可能触发 Windows SmartScreen，由用户自行核对来源与校验值；本集成未启动 release exe，不绕过/不承诺无警告 |
| 是否在 release-v2 重新构建 | **否**。release-v2 核对：`dist/GameLink.exe` 时间戳（2026-12-24 23:22:00）之后，`pkg/`、`server/`、`client/`、`cmd/`、`desktop/`（Go/前端/元数据；`desktop/README.md` 除外）、`go.mod`/`go.sum`、`scripts/` 均无源码改动；唯一较新的源码树文件是文档性 `desktop/README.md`。`desktop/scripts/check.ps1` 的生产前端重建输出（`index-CrVAY951.js` 361.58 kB / gzip 112.13 kB 等）与 t5 记录一致但不影响已内嵌于 exe 的产物。Wails/Go 构建非跨环境逐字节可复现，故在无源码变化时保留已核对候选作为发布候选 |
| 文档哈希一致性 | `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.2.0.md`、`docs/server-retest-v0.2.0.md` 中的候选大小 `15,782,400` / 哈希 `ab228e5b…da6a2` 与本报告一致；历史 v0.1.1 哈希 `a456476f…2bb748` 仅作为历史对照出现，未当作本版校验值 |
| 重新构建规则 | 若 captain/维护者用 `desktop/scripts/build.ps1` 重新打包并得到不同哈希：必须把新的大小/SHA-256 同步到 `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.2.0.md`、`docs/server-retest-v0.2.0.md`（如其中记录了旧值）与本报告注记，并生成含新 exe 哈希的 `SHA256SUMS`；否则以本候选值为准 |

**`dist/` 与仓库根被忽略产物的清理记录（release-v2）**：

| 路径（均被 `.gitignore` 忽略，不随 git 提交） | 处理 | 说明 |
|---|---|---|
| `gamelink-client.exe`（仓库根） | **已删除** | 早期本地构建/测试遗留的 Windows 客户端二进制，不应留在交付工作区 |
| `desktop/desktop.exe` | **已删除** | Wails 开发/构建中间产物，不属于发布资产；保留 `desktop/build/bin/GameLink.exe` 与 `dist/GameLink.exe` |
| `dist/game-link-v0.1.1-source.tar.gz`、`dist/game-link-v0.1.1-source.zip`、`dist/RETEST-HANDOFF-v0.1.1.md`、旧 `dist/SHA256SUMS`（内容为 v0.1.1 哈希） | **已删除** | 旧版本归档/交接文件，不得作为 v0.2.0 源码或校验依据；captain 冻结时需在最终提交上重新生成 v0.2.0 源码归档与新版 `SHA256SUMS` |
| `dist/GameLink.exe`、`desktop/build/bin/GameLink.exe` | 保留 | v0.2.0 候选 exe；两者字节一致；作为 Release 附件由 captain/维护者单独上传 |
| `.tools/`、`desktop/frontend/node_modules/`、`desktop/frontend/dist/`、`desktop/frontend/wailsjs/`、`.agent-teams/` | 保留（忽略） | 工具链/构建缓存/协作状态，不进入归档；`git archive` 与 `qaCandidateFiles` 均排除 |

> **v0.2.0 源码归档（tar.gz/zip）与新版 `SHA256SUMS` 在 release-v2 交付时尚未生成**，由 captain 在最终提交上生成并冻结（第 6 节）。本报告、`docs/release.md`、`docs/release-v0.2.0.md`、`docs/server-retest-v0.2.0.md` 均不内嵌归档哈希，避免自引用。

### 2.5 文档一致性与 release-v2 小修说明

- **文档索引/链接**：`README.md` 与 `docs/development.md` 已加入本报告条目；`docs/release.md`、`docs/release-v0.2.0.md` 已加入本报告链接并同步发布候选只读复核状态。
- **旧术语注释修正（仅注释）**：`deploy/docker-compose.yml` 第 12 行“保存房间/成员状态” → “保存网络/成员状态”；`deploy/Dockerfile` 头部 `state.json` 说明“房间/成员/邀请哈希/墓碑元数据” → “网络/成员/角色/邀请记录哈希/隧道/封禁指纹元数据（v2，0600）”。未改任何配置项、指令、参数或运行行为；QA10 复跑通过。
- **QA 观察项处置**：t6 QA 报告 5 条观察中，文档口径已由 docs-v2 升级；compose/Dockerfile 注释已由 release-v2 修正；同秒接管 revision 不增、客户端私有 `state.json` 容错、`GLDPAPI2` 魔数均属协议/实现既定语义并已在文档说明。未发现阻断/高/中产品缺陷。
- **release-v2 未改运行时实现**：除上述仅注释的部署文件外，release-v2 只新增/更新文档（含本报告与索引）与清理被忽略的本地遗留产物；全部 Go/TS/测试/共享包内容来自 t1–t9 的交付并经本报告质量门复核。

## 3. 实际执行的最终质量门与验证命令

环境：Windows 11 开发机（x64）、PowerShell 7、仓库隔离 Go 工具链 `go1.27.5 windows/amd64`（`scripts/go.ps1` 自动设置 `GOROOT`/`GOCACHE`/`GOPATH`/`GOTMPDIR` 到 `.tools/`）、Node 依赖已就绪（`desktop/frontend/node_modules`）。本机**没有** Docker CLI、gcc/clang、systemd 或 Linux 运行环境，无法执行真实容器/系统服务/竞态检测；相关边界见第 4 节。以下命令均由 `architect`（release-v2）在最终文档/注释定稿后的工作树上实际执行（时间戳 2026-12-25，Asia/Shanghai）；日志保存在被忽略的 `.tools/tmp/release-check/`（不进入版本库）。

### 3.1 质量门与测试结果总表

| # | 命令 | 实测结果 |
|---|---|---|
| 1 | `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**，67.19 s。`[ok] gofmt`、`[ok] go vet`；`go test ./...`：`client` 2.620 s、`cmd/gamelink-client` 0.251 s、`cmd/gamelink-server` 0.608 s、`pkg/config` 0.071 s、`pkg/{invite,protocol,transport,zbase32}` ok、`server` 23.078 s、`tests` 60.945 s；`[ok] go test`、`[ok] go build` |
| 2 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **exit 0**，12.38 s：`[1/5]` `tsc --noEmit` 通过；`[2/5]` vitest `7 passed (7)` 文件、`67 passed (67)` 用例；`[3/5]` vite 生产构建成功（JS `index-CrVAY951.js` 361.58 kB / gzip 112.13 kB，CSS 92.02 kB）；`[4/5]` 桌面 Go gofmt/vet/test 通过（`desktop`、`desktop/shell`）；`[5/5]` 全部门通过 |
| 3 | 桌面 Go 无缓存复跑（`desktop/` 下 `gofmt -l .`、`go vet ./...`、`go test -count=1 -v ./...`，隔离工具链） | **exit 0**，合计 6.33 s：`desktop` ok 3.807 s（`TestDesktopIntegrationV2FullFlow` 1.59 s、`TestDesktopIntegrationV2CloseReleaseAndRestart` 0.26 s、`TestTrayStateFromBootstrap`、`TestTrayControllerAppliesLatestStateWhenReady`、`TestAppTrayToggleBridge`、`TestAppCloseBehaviorPersistenceAndBootstrapOverlay`、`TestLiveBackendRealCoreBasics`、`TestAppAutoConnectPreferencePersistence` 全 PASS）；`desktop/shell` ok 1.536 s（关闭偏好/询问流程/托盘菜单/偏好持久化等全 PASS）；`gofmt -l .` 空、`vet` exit 0 |
| 4 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` | **exit 0**，`ok github.com/game-link/game-link/tests 120.229s`（总 121.41 s；33 个顶层测试两轮乱序，含真实 server/Manager 端到端与 QA09/QA10；日志确认两轮测试名顺序不同） |
| 5 | 关键 v2 测试显式复跑：`scripts/go.ps1 test ./tests/ -run '^(TestQA01_PermissionMatrixServerEnforced|TestQA04_PersistenceServer|TestQA04_HostDisconnectKeepsNetworkServer|TestQA05_MultiOwnerTCP|TestQA05_MultiOwnerUDP|TestQA06_AdminAndHostLockRulesClient|TestQA06_PlayerQuotaDemotionDeletionRecoveryClient|TestQA08_TrayToggleAndCloseBackend)$' -count=1 -v` | **exit 0**，`ok … tests 10.525 s`（总 11.73 s）：权限矩阵（房主/管理员/玩家/访客各越权子用例、跨网络隔离）PASS；`TestQA04_PersistenceServer` 1.22 s、`TestQA04_HostDisconnectKeepsNetworkServer` 0.04 s PASS；`TestQA05_MultiOwnerTCP` 0.17 s、`TestQA05_MultiOwnerUDP` 4.67 s PASS；`TestQA06_AdminAndHostLockRulesClient` 0.23 s、`TestQA06_PlayerQuotaDemotionDeletionRecoveryClient` 3.47 s PASS；`TestQA08_TrayToggleAndCloseBackend` 0.32 s PASS |
| 6 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_|TestQA10_' -count=1 -v`（最终文档/报告定稿后复跑） | **exit 0**：`TestQA09_RepositoryHygieneAndSecretScan` PASS（candidates=247、textScanned=236、binaryScanned=8、syntheticHostKeyHits=2、syntheticInviteVectorHits=3、distinctIPv4Seen=31，均为回环/私网/文档示例/版本占位）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS；`TestQA10_DeployStaticReview` 子测试 `dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v020` 全 PASS，`docker` CLI 不存在记录 `DOCKER-UNAVAILABLE`（未实跑 Docker，仅静态审查） |
| 7 | 无 `.git` 受控源码副本全量检查（见 §3.3） | **`scripts/check.ps1` exit 0（77.27 s；含 `tests` 71.540 s）且 `tests -count=2 -shuffle=on` exit 0（`ok … 124.558s`，总 125.7 s）；副本内 QA09/QA10 PASS** |
| 8 | Linux 交叉编译/静态检查：`CGO_ENABLED=0 GOOS=linux GOARCH=amd64` 下 `scripts/go.ps1 build -trimpath -ldflags "-s -w" -o <.tools/tmp/release-check/linux/gamelink-server> ./cmd/gamelink-server`、同法构建 `./cmd/gamelink-client`、`build ./...`、`vet ./...` | **全部 exit 0**：Linux/amd64 服务端 8,224,928 字节、客户端 8,081,568 字节构建成功（写入被忽略的 `.tools/tmp/release-check/linux/`，不入库/不交付）；`go build ./...` exit 0；Linux 目标 `go vet ./...` exit 0。**仅表示交叉编译/静态检查通过，不表示在 Linux 上运行或测试通过** |
| 9 | Windows 临时构建与版本输出：`scripts/go.ps1 build -trimpath -ldflags "-s -w" -o <.tools/tmp/release-check/gamelink-server.exe> ./cmd/gamelink-server`、同法客户端；运行 `version` | 输出分别为 `gamelink-server 0.2.0 (protocol v2)` 与 `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`（临时二进制位于被忽略 `.tools/tmp/release-check/`，不进入交付；仓库不随附预编译服务端/客户端） |
| 10 | exe 只读复核：`Get-FileHash dist/GameLink.exe,desktop/build/bin/GameLink.exe -Algorithm SHA256`、`Get-Item … .Length/.VersionInfo`、`Get-AuthenticodeSignature`、源码 mtime 对照 | 两个 exe 哈希均为 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`；大小均 15,782,400 字节；PE 字段见 §2.4；`NotSigned`；无 Go/前端源码晚于 exe（仅 `desktop/README.md`）；release-v2 未重建、未启动 release exe |
| 11 | `-race` 探测（边界记录） | `scripts/go.ps1 test -race ./pkg/invite -count=1` → exit 2：`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`；`CGO_ENABLED=1` 重试 → exit 1：`cgo: C compiler "gcc" not found`。结论：本机无 gcc/race 运行条件，**`-race` 未实跑**（CI 的 Linux `race` 作业与 Linux 复测任务书阶段 A 覆盖） |

### 3.2 QA09 / QA10 静态审查结论（最终快照）

- `TestQA09_RepositoryHygieneAndSecretScan`：对候选文件（已跟踪 + 未忽略的新文件）执行类型卫生、本机路径/用户名、真实格式密钥/DPAPI 密文/私钥 PEM/真实邀请码模式/文件存储魔数、非示例公网 IPv4 扫描与 `.gitignore`/忽略产物未入库检查。最终结果：`candidates=247、textScanned=236、binaryScanned=8、syntheticHostKeyHits=2、syntheticInviteVectorHits=3、distinctIPv4Seen=31`（31 个不同 IPv4 字面量均为回环/私网/文档示例/版本占位）；无违规条目；合成向量命中数与精确放行范围一致（协议文档与 notes 中的合成 host key 向量 2 处、邀请码合成向量 3 处，均非真实凭据；本报告不内嵌完整向量）；未放宽任何真实密钥/本机路径检查。
- `TestQA09_RuntimeArtifactsContainNoKeys`：真实 server/client 联调后验证 debug 日志、`state_file`、客户端数据目录/DPAPI 容器与其他普通文件均不含明文密钥/邀请码/邀请密钥哈希/载荷/原始指纹分量；`state_file` 含邀请哈希元数据（期望）；客户端 DPAPI v2 `GLDPAPI2` 密文/测试回退语义与仓库根无运行态文件均通过。
- `TestQA10_DeployStaticReview`：`dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v020` 全 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`。仅静态审查，不构成 Linux 容器/服务实机通过。
- 无 `.git` 副本内 QA09 使用回退文件遍历（跳过已知忽略目录）同样通过（见 §3.3）。

### 3.3 无 `.git` 受控源码副本测试（含最终文档）

在最终文档（含本报告草稿）就绪后，release-v2 将工作区中所有会进入版本库的现有文件（`git ls-files -co --exclude-standard` 对应实际存在的 247 个文件，含新增文档/测试与修正后的 `deploy` 注释）复制到被忽略的 `.tools/tmp/release-check/source-copy` 受控副本；副本**不含 `.git`**（已断言 `Test-Path <.git>` 为假），也不含任何 `dist/`、`.tools` 工具链源码、`node_modules/`、构建产物、exe 或运行数据。为运行仓库既有脚本，副本的 `.tools/` 是仅用于引用隔离工具链/缓存的真实目录（其下 `go`/`gopath`/`gocache` 为指向仓库 `.tools` 的目录联接，副本候选扫描按 `.tools` 忽略目录跳过；`.tools` 不计入副本源码）。实际执行：

- 副本根 `pwsh -NoProfile -File scripts/check.ps1` → **exit 0**，77.27 s：`[ok] gofmt`、`[ok] go vet`；`client` 2.789 s、`cmd/gamelink-client` 0.327 s、`cmd/gamelink-server` 0.620 s、`pkg/config` 0.091 s、`pkg/{invite,protocol,transport,zbase32}` ok、`server` 23.253 s、`tests` 71.540 s；`[ok] go test`、`[ok] go build`。该 `tests` 运行包含 `TestQA09_SourceCopyWithoutGit`（在副本内再创建嵌套无 `.git` 临时副本并完成核心测试/QA 扫描），未出现 `.git` 或忽略产物依赖错误。
- 副本根 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` → **exit 0**，`ok github.com/game-link/game-link/tests 124.558s`（总 125.7 s；全量 33 个顶层测试两轮乱序，含真实 server/Manager 端到端、QA09/QA10）。
- 副本根 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA09_RepositoryHygieneAndSecretScan|TestQA09_RuntimeArtifactsContainNoKeys|TestQA10_DeployStaticReview)$' -count=1 -v` → **exit 0**：QA09 仓库扫描 `candidates=247、textScanned=236、binaryScanned=8、syntheticHostKeyHits=2、syntheticInviteVectorHits=3、distinctIPv4Seen=31`（回退文件遍历，无 git 也通过）；运行产物密钥扫描 PASS；QA10 六个子测试全 PASS（`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`）。
- 结论：构建、测试与 QA09/QA10 不依赖 `.git` 元数据或工作区运行产物；无 `.git` 兼容问题需上报/修复。后续最终报告文本回填仅更新本报告数字/记录，不改变代码/测试/部署文件；最终工作树上的 QA09/QA10、根质量门与 `tests -count=2 -shuffle=on` 再次通过（见 §8）。

### 3.4 关键功能覆盖与审查备注

- **独立 QA 套件（t6，本报告复跑）**：33 个顶层测试覆盖权限矩阵（原始协议绕过客户端仍被服务端拒绝）、每人一张邀请码/TTL/可见性与撤销/历史上限/响应事件不含他人明文或密钥哈希、指纹格式与绑定/唯一/拉黑跨重启/客户端指纹变化终态、v2 状态持久化与重启/房主离线/接管/显式删除/拒绝 v1 与损坏状态、多所有者 TCP/UDP（原始线协议、大包/多包、路由隔离、跨网络/伪造/自锁定/配额/保留拒绝、限流）、管理员/房主锁与解锁、玩家配额降级与删除恢复、访客保留、昵称宽度与同步/兜底设备名、托盘批量开关不绕过锁/配额/保留、关闭偏好与退出释放、旧版不兼容、畸形/未知请求、资源上限/限流、无 `.git` 副本、仓库敏感扫描、部署静态审查。
- **真实端到端**：QA 的 `TestQA*` 使用真实 `gamelink-server` v2 运行环境/真实 `client.Manager` v2；桌面 `TestDesktopIntegrationV2FullFlow` / `CloseReleaseAndRestart` 自构建并启动真实 `gamelink-server` v2 子进程 + 真实 `client.Manager` v2，覆盖服务器 TOFU/编辑、建房/邀请、访客入网/旧码拒绝、昵称同步、角色提升/越权拒绝、配额/端口冲突/管理员锁/房主锁升级与解锁/删除恢复、房主与管理员隧道边界、托盘 toggle（含锁定置灰/不绕过/逐项摘要）、踢出终态/拉黑、网络删除、真实退出释放后房主离线成员与成员隧道仍在线、同数据目录重启恢复与自动连接等。以上在 release-v2 的 `tests -count=2 -shuffle=on` 与桌面 Go 无缓存复跑中再次通过。
- **静态/版本审查**：确认 t2 反馈的 `deploy/server.example.json` v1 遗留已由 t9 升级并通过 `server/deploy_test.go`/QA10；确认无旧 `GLI1`/`version=1` 配置/状态兼容分支混入（仅明确拒绝与提示）；确认没有新增真实密钥/本机绝对路径/个人数据；确认无未解决冲突标记或临时二进制进入候选集。
- **release-v2 的实际改动面**：除文档与本报告外，仅修改 `deploy/docker-compose.yml`、`deploy/Dockerfile` 的两处注释；清理 `gamelink-client.exe`、`desktop/desktop.exe` 与 `dist/` 中旧 v0.1.1 归档/旧 `SHA256SUMS`。未改共享包、服务端、客户端、桌面运行时或测试逻辑。

## 4. 未实跑边界（如实披露，不宣称通过）

以下项目因主机环境或工具限制**未在 release-v2 实际执行**；相关代码/模板仅通过交叉编译、静态审查、自动化回环测试或交付方记录佐证。外部测试机应按 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md) 与 [`desktop/README.md`](../desktop/README.md) 第 7 节复测，报告结论交回前不得写成已通过：

1. **真实 Linux Docker 8443/udp 全流程**：本机无 `docker` CLI；未执行 `docker build`（镜像构建/版本注入）、compose 启动（非 root `65532` + host 网络 + 只读根 + `cap_drop: [ALL]` + 无 `cap_add` + `init --listen 0.0.0.0:8443`）、healthy 探针、`state_file` v2 持久化/重启恢复、优雅停机、v0.1.x→v0.2.0 全新初始化升级与完整 TCP/UDP E2E。仅做 QA10 静态审查（Dockerfile 含 `ARG VERSION=0.2.0`/`EXPOSE 8443/udp` 等断言）与模板注释修正。
2. **真实 Linux systemd 443/udp**：本机无 systemd/Linux；未验证 `gamelink` 用户 + `CAP_NET_BIND_SERVICE` 绑定、加固指令实际生效、healthcheck、SIGTERM 优雅停机、重启恢复与升级流程。仅做 QA10 静态审查。
3. **`go test -race -count=1 ./...` 与 Linux 专属测试**：本机默认 `CGO_ENABLED=0`，开启后无 gcc（实测见 §3.1 #11）；未运行 `-race`、Linux 属主保留测试、非 Windows `secrets.json` 回退/合成指纹运行分支。仅完成 Linux 目标交叉编译与 `go vet ./...`；CI `race` 作业未在本机/GitHub 实际运行。
4. **真实硬件设备指纹**：未在物理机上演练 Windows `MachineGuid`/SMBIOS UUID 真实读取、换主板/重装后哈希变化与真实 DPAPI 密文跨重启解密；自动化以合成指纹注入/回退与 Windows 真实 DPAPI 临时目录测试覆盖，真实硬件边界仍需人工复核。
5. **真实桌面会话与 Windows 人工复核**：未启动 `dist/GameLink.exe`；未自动验证 WebView2 窗口渲染/交互、通知区图标与真实鼠标点击/双击恢复、右键动态菜单与置灰刷新、关闭询问弹窗（默认焦点最小化到托盘/Esc/不再询问记住选择）、`WindowHide`/`Quit`、任务栏普通最小化与托盘隐藏差异、OS 关机/注销 `WM_QUERYENDSESSION`。t5/QA 的 CUA 能力探测 `systemInput=false`，无法系统鼠标操作通知区；请按 `desktop/README.md` 第 7 节与复测任务书「Windows 人工复核清单」在真实桌面会话执行。
6. **公网/WAN、跨 NAT、真实多台设备、丢包/路径 MTU**：全部自动化端到端在回环地址（`127.0.0.1` 与 `127.77.x.y` 映射段）与合成证书/密钥下完成；未验证真实公网、运营商 NAT、跨机延迟/丢包对多所有者 TCP/UDP 与锁/配额的影响。
7. **独立 OS 进程的服务端二进制跨进程重启**：QA 持久化测试使用同进程 `Shutdown → New` 同状态文件；桌面集成使用真实 `gamelink-server` v2 子进程并覆盖重启；未另行编写/执行独立服务端二进制的跨进程重启脚本（Linux 复测任务书阶段 A 覆盖）。
8. **`wails build` 重新打包**：release-v2 未重建 exe（保留并只读核对 t5 候选，理由见 §2.4）；新环境重建结果可能不同，须按第 6 节同步文档与校验值。
9. **GitHub Actions 实际运行、代码签名、第三方依赖/供应链审计、SmartScreen 行为**：CI 仅经本地编译/静态核对（YAML 作业与 Docker 版本参数），未在 GitHub Actions 实际触发；exe 未做代码签名，首次运行可能触发 SmartScreen；本集成不绕过审批/SmartScreen，不承诺无警告。
10. **真实 Linux/外部测试报告**：尚无外部测试机按 v0.2.0 复测任务书交回的结果；本报告与所有当前文档均不声称 Linux Docker/systemd/`-race`/真实托盘已通过。

## 5. 已确认的非阻断遗留与后续注意事项

- **候选 exe 未重建**：保持 t5 构建候选 `15,782,400` 字节 / `ab228e5b…da6a2`；captain/维护者若重建，须同步文档并生成新 `SHA256SUMS`。
- **归档与 `SHA256SUMS` 尚未生成**：release-v2 按契约未创建源码归档/新版校验文件/标签/推送；captain 冻结时请基于最终提交生成，且不要把归档哈希写入会被打进同一归档的文档（现有文档已按「见随附 `SHA256SUMS`」处理，本报告不内嵌归档哈希）。
- **`dist/` 旧归档已清理**：目前 `dist/` 只有 v0.2.0 `GameLink.exe`；captain 生成新源码归档与 `SHA256SUMS` 后请核对文件清单与哈希，避免再混入 v0.1.1 旧值。
- **旧发布线限制**：v0.1.x 不兼容/不迁移（协议、邀请码、配置、state、客户端密钥容器）；升级必须全新 `init` 并重新加入，详见 `docs/release-v0.2.0.md`。
- **QA 观察项**：均已闭环（文档口径、compose/Dockerfile 注释已修正；其余为协议/实现既定语义并已文档化）；未发现阻断/高/中产品缺陷。

## 6. 发布交接清单（captain 负责）

1. **核对最终提交**：在 `main` 上确认本报告所在最终集成提交（`git log -1`、`git status --short` 为空）；保持既有 `v0.1.0`/`v0.1.1` 历史标签不变。
2. **打标签（annotated，建议）**：在最终提交上创建 `v0.2.0` 标签；本集成未打标签。
3. **生成源码归档**：在最终提交上用 `git archive` 生成 `game-link-v0.2.0-source.tar.gz` 与 `.zip`（顶层目录 `game-link-0.2.0/`，排除 `.git/`、`.tools/`、`desktop/frontend/node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、`dist/`、`.agent-teams/` 等忽略目录；以 `git archive` 天然只含已跟踪文件为准）。不要把归档哈希写进会进入归档的文档。
4. **生成新版 `dist/SHA256SUMS`**：至少包含 v0.2.0 `GameLink.exe`（`ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`）与两个源码归档的实际 SHA-256；若重新构建 exe 或重新生成归档，以实际产物为准更新 `SHA256SUMS` 并同步相关文档中的大小/哈希。`server-retest-v0.2.0.md` 与发布文档按要求以随附 `SHA256SUMS` 为准，不内嵌归档哈希。
5. **推送与 Release 上传**：若仓库配置远端，推送 `main` 与 `v0.2.0` 标签；上传 `GameLink.exe`（未签名，注明 SmartScreen 风险）、源码归档与 `SHA256SUMS`；本集成未推送、未上传。
6. **交付外部 Linux 测试机**：附最终提交哈希、源码归档、`SHA256SUMS`、exe 候选大小/哈希，按 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md) 执行阶段 A（源码/全量测试/`-race`/CLI E2E/跨进程重启等）、阶段 B（Docker 8443 全流程与 v0.1.x 全新初始化升级）、阶段 C（systemd 443）、条件项 D（外部可达性），并回收报告；Windows 人工复核按 `desktop/README.md` 第 7 节/任务书阶段 W 执行并记录。报告交回前保持“Linux/真实桌面未实跑”的表述。
7. **若在冻结后重建 exe/修改文档**：重新执行相关质量门（至少根/桌面质量门、QA09/QA10、受影响的 QA 用例），并同步 `README.md`、`desktop/README.md`、`docs/development.md`、`docs/release.md`、`docs/release-v0.2.0.md`、`docs/server-retest-v0.2.0.md` 与本报告的候选值注记。
8. **交付附件清单**：最终集成提交哈希（见 `git log`）；exe 候选 `15,782,400` 字节 / `ab228e5b…da6a2`（未签名）；本报告；`tests/QA-REPORT.md`；`docs/release-v0.2.0.md`、`docs/release.md`、`docs/server-retest-v0.2.0.md`；新版 `SHA256SUMS` 与 v0.2.0 源码归档（由 captain 生成后加入）；外部测试机回执与 Windows 人工复核记录（后续补齐）。

## 7. 验收对照表（t8 / release-v2 任务要求）

| 要求 | 完成情况与证据 |
|---|---|
| (1) 审查最终差异：协议/共享包一致；server/client/desktop 版本、Dockerfile/CI、docs/README；旧版历史与当前区分；无 v1 兼容混入；部署模板 8443/无 `cap_add`、systemd 443 未破坏；源码无真实密钥/本机路径/个人数据 | ✅ 见 §2.2–§2.5、§3.2；各组件版本实测/元数据核对；QA10 子测试 + `server/deploy_test.go`；QA09 敏感扫描 0 违规；旧 v0.1.x 仅历史并加注；无 v1 运行时兼容分支；release-v2 仅修正注释并清理被忽略遗留 |
| (2) 实跑最终质量门：根 `scripts/check.ps1`、`desktop/scripts/check.ps1`、`tests -count=2 -shuffle=on`；关键 v2 权限/持久化/多所有者/托盘/关闭逻辑测试；无 `.git` 源码副本（含最终文档）复跑 QA09/QA10 与全量 tests；Linux 交叉编译/vet 成功（仅编译） | ✅ 见 §3.1–§3.3：根质量门 exit 0；桌面质量门 exit 0 + 桌面 Go 无缓存真实集成复跑；独立 QA 两轮乱序 exit 0；关键 v2 显式复跑全 PASS；无 `.git` 受控源码副本全量检查（含 QA09/QA10 与全量 tests）通过；Linux 交叉编译与 Linux 目标 vet exit 0（未宣称 Linux 实跑） |
| (3) 构建/核对 Windows 单 exe：复核 PE 版本/资源/哈希；若源码后续变化需重建并同步文档实际大小/哈希；旧 v0.1.1 归档/SHA256SUMS 不用于本版 | ✅ 见 §2.4：只读复核 `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 一致；大小/SHA-256/PE/签名状态/文档一致性核对；无 Go/前端源码变化，未重建；旧 v0.1.1 `dist` 归档与旧 `SHA256SUMS` 已清理不使用；根遗留二进制已清理 |
| (4) 编写 `docs/final-acceptance-v0.2.0.md`：范围、新增功能、实测命令结果、未实跑边界（Linux Docker/systemd、`-race`、真实托盘/WebView2、GitHub Actions、签名等），明确需外部按 `docs/server-retest-v0.2.0.md` 复测 | ✅ 本报告；§1–§8 覆盖范围、功能/差异、实测结果、未实跑边界、发布交接、对照表与收尾复跑记录 |
| (5) 全部最终改动提交到 `main`，工作区干净；不创建 tag/不推送；报告最终 commit、exe 大小/哈希、版本/协议、测试结果、待外部项、交付清单 | ✅ 见 §2.1/§2.4/§3/§6 与提交后的 captain 集成报告；提交后 `git status --short` 为空；未 tag/未归档/未推送；最终 commit 哈希以 `git log -1` 为准（不内嵌自引用） |

## 8. 最终快照收尾复跑记录

### 8.1 文本定稿后的最终工作树复跑（与本报告同字节）

下表为 release-v2 在本报告、`docs/release.md`、`docs/release-v0.2.0.md`、`docs/development.md`、`README.md` 与部署注释等全部文本定稿后（已 `git add -A` 暂存、提交前），在仓库根工作树实际执行的收尾复跑；命令与 §3.1 相同，日志位于被忽略的 `.tools/tmp/release-check/`。实际结果：

| 命令 | 最终复跑结果 |
|---|---|
| `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**，66.62 s：`[ok] gofmt`、`[ok] go vet`；`client` 2.743 s、`cmd/gamelink-client` 0.290 s、`cmd/gamelink-server` 0.618 s、`pkg/config` 0.089 s、`pkg/{invite,protocol,transport,zbase32}` ok、`server` 22.682 s、`tests` 60.046 s；`[ok] go test`、`[ok] go build` |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` | **exit 0**，`ok github.com/game-link/game-link/tests 120.239s`（总 121.25 s；全量 33 个顶层测试两轮乱序） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_|TestQA10_' -count=1 -v` | **exit 0**：`TestQA09_RepositoryHygieneAndSecretScan` PASS（candidates=247、textScanned=236、binaryScanned=8、syntheticHostKeyHits=2、syntheticInviteVectorHits=3、distinctIPv4Seen=31）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS；`TestQA10_DeployStaticReview` 全部子测试 PASS（`DOCKER-UNAVAILABLE` 记录） |
| `git diff --cached --check 344cc4a` | exit 0（无尾随空白/冲突标记/空白错误；先前 `docs/server-retest-v0.2.0.md` 顶部 3 行 Markdown 硬换行尾随空格已由 release-v2 清理为无尾随空白的同一内容） |
| `pwsh -NoProfile -File desktop/scripts/check.ps1` | exit 0，12.38 s（见 §3.1 #2；桌面 `README`/文件未受报告回填影响；桌面 Go 无缓存复跑 exit 0，见 §3.1 #3） |
| Linux 目标 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64` `go build`/`go vet` | 见 §3.1 #8：全部 exit 0（仅交叉编译/静态检查） |

### 8.2 最终字节与提交说明

- 本节回填后，release-v2 再次执行 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_|TestQA10_' -count=1 -v` 与 `pwsh -NoProfile -File scripts/check.ps1` 对最终暂存内容（与最终提交逐字节一致）确认通过；`git diff --cached --check 344cc4a` exit 0；随后创建最终集成提交，`git status --short` 为空。
- 最终提交后可用 `git archive HEAD` 导出无 `.git` 归档副本；受控副本（§3.3）已先行验证同一候选文件集（247 个文件）在无 `.git` 环境下的全量构建/测试/QA09/QA10。归档源码包与新版 `SHA256SUMS` 由 captain 冻结时生成（第 6 节），release-v2 不在本报告内嵌归档哈希或自身提交哈希。
- 被忽略产物的最终状态：`dist/` 仅含 v0.2.0 `GameLink.exe`（15,782,400 字节 / `ab228e5b…da6a2`，未签名）；根遗留 `gamelink-client.exe`、`desktop/desktop.exe` 与旧 v0.1.1 `dist` 归档/旧 `SHA256SUMS` 已清理；`.tools/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、`.agent-teams/` 不入库。
