# Game Link（鸽链）v0.2.2 最终集成验收报告

> **历史存档注记（v0.2.3 时添加，v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本报告是 **v0.2.2** 最终集成验收原文（`t6/release-v022`），仅作历史记录。文中的结论、版本号、exe 大小/SHA-256/PE（15,794,176 字节 / `c321aa3e…2e71b`）、质量门与独立 QA 数字、未实跑边界及发布交接**均对应 v0.2.2，不适用于 v0.2.4**；其中引用的 `release.md` 现已更新为 v0.2.4 发布候选清单。v0.2.3 的最终验收、外部复测与发布说明归档于 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)、[`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)、[`release-v0.2.3.md`](release-v0.2.3.md)。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 下文正文保留 v0.2.2 原文。


> **当前版本：v0.2.2（发布候选，测试稳定性补丁）**　**协议：`gamelink/2`（ProtocolVersion=2、ALPN `gamelink/2`，未改）**　**验收日期：2026-12-25（Asia/Shanghai）**　**任务：`t6 [release-v022]`**（Timeline `tree-0b8f3adf064335ba`）　**执行：`architect`（集成架构师）**
>
> **适用范围**：本报告针对 **v0.2.2 / `gamelink/2`**，汇总最终集成阶段相对 `v0.2.1`（基线提交 `a93303f`）的差异审查、LN-R021-01 修复性质核对、版本/产物一致性、Windows 开发机上实际复跑的最终快照质量门与回归、无 `.git` 受控源码副本测试、Linux 交叉编译/静态检查、`dist/` 清理记录、未实跑边界与 captain 冻结交接清单。发布说明与升级指南见 [`release-v0.2.2.md`](release-v0.2.2.md)，完整发布清单见 [`release.md`](release.md)，独立 QA 报告见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md)（§10 为 v0.2.2 复验），Linux 聚焦复测任务书见 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)，协议契约见 [`protocol.md`](protocol.md)，桌面端说明见 [`desktop/README.md`](../desktop/README.md)。
>
> **历史版本**：v0.2.1 的最终验收原文归档于 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)（顶部已加历史注记，仅作基线）；v0.2.0 及更早的发布/验收/复测文档保持历史存档（[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)、[`final-acceptance.md`](final-acceptance.md) 等）。历史文档中的版本号、哈希、结论与流程**均不适用于 v0.2.2**。
>
> **脱敏声明**：本报告仅使用仓库相对路径、占位符、回环地址与合成测试数据，不包含真实服务器、域名、密钥、邀请码、证书、个人数据或本机绝对路径。文中的 `0.2.2.0`、`0.2.1.0` 等点分数字是 Windows 版本资源固定版本号，不是 IPv4 地址。命令日志位于被忽略目录 `.tools/tmp/release-v022/`，不进入源码归档或发布包。
>
> **发布冻结注记（captain，2026-12-25）**：captain 已在本报告所在的最终发布提交上创建 annotated `v0.2.2` 标签，生成并冻结 v0.2.2 源码归档（`game-link-v0.2.2-source.tar.gz`/`.zip`，258 个受控文件）、新版 `dist/SHA256SUMS`（exe 与两份归档三行实际 SHA-256）与交付说明 `RETEST-HANDOFF-v0.2.2.md`；并按任务书在 `dist/compat/` 附带由不可变 `v0.2.0` 标签生成的 `game-link-v0.2.0-source.tar.gz` 与 `COMPAT-SHA256SUMS`（仅作 B4/C-upgrade 兼容测试输入，不进入 v0.2.2 发布校验清单）。本报告正文中关于“t6 交付时 / 待 captain 冻结 / v0.2.2 归档与兼容输入尚未生成 / dist 仅 exe”等表述为 **t6 交付时的历史快照**，不适用于冻结后的交付状态；当前状态以 git 标签 `v0.2.2`、[`docs/release.md`](release.md) 与 `dist/` 随附校验文件为准。仓库未配置远端，推送与 GitHub Release 上传由维护者执行。真实 Linux 多轮 `-race`、Docker/systemd 0.2.2 实机、v0.2.0→v0.2.2 保数据升级、真实 Windows 桌面人工复核仍未完成，本报告不宣称这些项目已通过。

**最终集成结论：PASS（仅限本 Windows 开发机可执行范围）；v0.2.2 发布候选就绪，可交 captain 冻结（annotated 标签、v0.2.2 源码归档、新版 `SHA256SUMS`、复测交接说明、v0.2.0 兼容测试输入）并交外部 Linux 测试机与 Windows 人工复测。**

- **修复性质符合范围**：相对 `v0.2.1` 的受控变更全部属于 LN-R021-01 及同类测试同步（仅 `_test.go` 内等待/断言增强）、版本元数据与版本字符串（server `0.2.2`、client/CLI `2.0.2`、desktop `0.2.2`/固定 `0.2.2.0`、Dockerfile/CI `VERSION=0.2.2`）、测试版本断言、QA 报告与文档。**非测试 Go 源码只改版本常量、帮助横幅与说明文字**；`pkg/` 全部、`docs/protocol.md`、`docs/protocol-v2-notes.md`、`client/secret_*.go`、`client/fingerprint_*.go`、`desktop/go.mod`/`go.sum`、`go.mod`/`go.sum`、`deploy/docker-compose.yml`、`deploy/gamelink-server.service`、`deploy/server.example.json` 相对 `v0.2.1` 零差异；`server/` 仅 `deploy_test.go` 的版本断言变化。**未发现产品运行逻辑、协议、权限、状态格式、加密存储或部署加固语义改动，也未发现产品实现缺陷。**
- **版本/部署一致**：`t6` 临时构建实测 `gamelink-server version` → `gamelink-server 0.2.2 (protocol v2)`，`-X main.version=9.9.9` 覆盖输出 `gamelink-server 9.9.9 (protocol v2)`；`gamelink-client --version`/`version` → `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`，`--json version` 字段 `version=2.0.2`、`protocol=2`、`alpn=gamelink/2`，`--help` 首行含 `Game Link（鸽链）v0.2.2 客户端核心命令行`；桌面元数据与 PE `0.2.2`/`0.2.2.0` 一致；Dockerfile/CI `ARG VERSION=0.2.2`；协议常量仍 `gamelink/2`，`GLFILE2`/`GLDPAPI2` 断言未放宽。
- **exe 候选只读复核一致**：`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节一致（同 SHA-256、同大小、同 mtime `2026-12-25 11:39:37 +08:00`），**15,794,176 字节 / 约 15.06 MB**，SHA-256 **`c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`**，PE `FileVersion`/`ProductVersion=0.2.2`、原始 `0.2.2.0`、`ProductName=Game Link（鸽链）`、`NotSigned`；`go version -m` 确认 Go 1.27.5、经本地 `replace ../` 编入根模块 client 2.0.2。`t6` **未重建、未启动** release exe。
- **最终快照质量门全绿（Windows 可执行范围）**：根 `scripts/check.ps1` exit 0（墙钟 73.6s）；`tests -count=2 -shuffle=on` **72 PASS/0 FAIL/0 SKIP**（seed `1798173443153536000`，`ok …/tests 149.484s`）；LN-R021-01 定向 `-count=100` **100 PASS/0 FAIL**；client 全包 `-count=5 -shuffle=on` **130 PASS/0 FAIL/0 SKIP**；同步审计 3 测试各 `-count=50` **150 PASS/0 FAIL**；QA04 `-count=100` **100 PASS/0 FAIL**；LN-002 回归 tests 6、client 50、桌面 5 全 PASS；`desktop/scripts/check.ps1` exit 0（墙钟 22.1s，vitest 7 文件 67/67）；桌面无缓存 Go **22 PASS/0 FAIL**；Linux 交叉 `build`/`vet`/10 包 `test -c` 全 exit 0（仅编译）；无 `.git` 258 文件受控副本完整 `tests` **35 PASS + 1 SKIP/0 FAIL**；最终文档后文档自检与 `QA09`/`QA10` 通过（详见 §4）。
- **清理与边界**：`dist/` 旧 v0.2.1 源码归档、旧 `SHA256SUMS`、旧 `RETEST-HANDOFF-v0.2.1.md` 已由 `t6` 删除，**当前 `dist/` 仅保留 `GameLink.exe` 候选**；`dist/compat/` 当前不存在，v0.2.2 源码归档/新版 `SHA256SUMS`/交接说明/兼容输入由 captain 冻结时生成。忽略目录中的临时验证二进制/交叉编译测试文件已清理，仓库根无遗留 exe/归档。**真实 Linux 多轮 `-race`、Linux `GLFILE2` 运行分支/属主与全量 `tests`、Docker 8443/udp 与 systemd 443/udp 的 0.2.2 实机、v0.2.0→v0.2.2 保数据升级、真实 Windows 桌面人工交互均 NOT RUN，不得视为通过**（§5）。**LN-R021-01 的最终 `-race` 关闭依据仍待外部 Linux 复测；本机非 `-race` 压力与代码审计通过不等于 `-race` 通过。**

## 1. 任务范围、方法与边界

| 项 | 内容 |
|---|---|
| 任务 | `t6 [release-v022]`：v0.2.2 最终集成、质量门与发布候选；Timeline `tree-0b8f3adf064335ba`；执行 `architect` |
| 输入 | `t1/client-test-lnr021`、`t2/server-version-022`、`t3/desktop-v022`、`t4/qa-verify-022`、`t5/docs-v022` 交付与 captain 交接事实 |
| `t6` 实际动作 | ① 只读审查 `v0.2.1`→最终候选；② 只读核对版本、exe、文档与校验说明；③ 清理 `dist/` 旧 v0.2.1 文件及忽略临时残留；④ 实跑最终快照质量门/回归/无 `.git` 副本/Linux 交叉；⑤ 编写本报告并回填 `release.md`/`release-v0.2.2.md`/README/`development.md`/`server-retest-v0.2.2.md`/历史验收注记；⑥ 提交 `main` |
| `t6` 未做的事 | **未修改任何 Go/TS 实现、测试、部署、Dockerfile/CI、QA 报告、`desktop/README.md`、`docs/client-v2-api.md`、`docs/protocol.md`**；未改 exe、未启动 release exe、未重建（`desktop/scripts/check.ps1` 仅重建被忽略的前端 `dist` 并验证其与 exe 内嵌版本一致）；未修改 git 历史；**未 tag、未推送、未生成 v0.2.2 归档/新版 `SHA256SUMS`/交接说明/兼容归档** |
| 方法 | 以 `v0.2.1`（`a93303f`）为基线审查工作树全部受控改动；在 Windows 开发机上用仓库固定 Go 1.27.5 工具链与隔离缓存实跑；交叉编译只证明可编译，不代表 Linux 运行；日志留在 `.tools/tmp/release-v022/`（忽略、不入库/归档） |

`t5` 交付之后 `t6` 仅追加文档收尾与 `dist/` 清理；因此 `t1`–`t5` 的测试数字（QA 报告 §10、`release.md` §3.3/§4.2）作为上游输入保留，`t6` 的独立复跑数字见本报告 §4 与 `release.md` §4.3。

## 2. 差异审查（`v0.2.1` → 最终候选）

### 2.1 总览

相对 `v0.2.1`（`a93303f`）最终候选变更面为 **62 个受控文件（58 修改、4 新增；不含被忽略产物）**。新增 4 个为 `docs/release-v0.2.2.md`、`docs/server-retest-v0.2.2.md`、`docs/final-acceptance-v0.2.2.md`（本报告）与 `tests/QA-REPORT-v0.2.1.md`（v0.2.1 QA 原文逐字节归档）。所有变更按来源/性质归类如下：

| 域 | 变更文件（相对 `v0.2.1`） | 性质核对 |
|---|---|---|
| 服务端版本元数据（`t2`） | `cmd/gamelink-server/main.go`（`defaultVersion "0.2.1"→"0.2.2"`、顶部注释）、`cmd/gamelink-server/main_test.go`（精确版本输出/错误文案）、`server/deploy_test.go`（仅 `ARG VERSION=0.2.2` 断言） | 仅版本常量/注释/测试断言；`server/` 其余 Go 文件零差异，无服务端功能逻辑改动；`-X main.version` 覆盖保留 |
| 部署与 CI（`t2`） | `deploy/Dockerfile`（默认 `ARG VERSION=0.2.2` 与版本注释）、`.github/workflows/ci.yml`（docker 作业 `--build-arg VERSION=0.2.2`） | 仅版本参数/注释；`EXPOSE 8443/udp`、多阶段静态构建、非 root `65532:65532` 等加固指令未动；compose/systemd/示例配置零差异 |
| 客户端测试同步与版本（`t1`） | `client/lifecycle_restart_test.go`（+12/-0）、`client/testenv_test.go`（+67/-0，两个等待助手）、`client/roles_invites_test.go`（+21/-1）、`client/tray_test.go`（+18/-0）、`client/tunnels_test.go`（+44/-4）、`client/client.go`（注释 + `ClientVersion="2.0.2"`）、`cmd/gamelink-client/main.go`（注释 + 帮助横幅 `v0.2.2`）、`cmd/gamelink-client/main_test.go`（版本期望）、`docs/client-v2-api.md`（2.0.2/LN-R021-01 §17，§16 保留 v0.2.1 历史说明） | `client/` 5 个改动均为 `_test.go`；唯一删除行是 `setRole` 目标参数 `nil→charlie` 与旧 `waitTunnel` 被更严格 `waitForTunnelInSnapshot` 替换（无删除断言）；非测试 Go 源码仅版本字符串/注释/帮助横幅；API/协议/运行逻辑无变化 |
| 桌面端（`t3`） | `desktop/backend.go`（`appVersion="0.2.2"`）、`desktop/wails.json`、`desktop/build/windows/info.json`（固定 `0.2.2.0`、`0804`/`0409`）、`desktop/frontend/package.json`、`package-lock.json`（顶层/根包 `0.2.2`）、`desktop/tray_app_test.go`（关于版本期望）、`desktop/invite_sync_ln002_test.go`（注释版本）、`desktop/live_backend.go`/`desktop/frontend/src/api/types.ts`/`styles/v2.css`（注释）、`desktop/frontend/src/features/networks/ImportInviteModal.tsx`（旧码提示 `v0.2.2`）、`desktop/frontend/src/api/mock/{bridge.ts,bridge.test.ts,seed.ts}` 与 `desktop/frontend/src/test/app.test.tsx`（Mock/测试版本字符串）、`desktop/README.md` | 桌面生产逻辑、依赖版本、协议未改；仅元数据/版本文案/注释与测试期望；经 `desktop/go.mod` 本地 `replace ../` 编入 client 2.0.2 源码后由 `t3` 重建 exe；`go.mod`/`go.sum` 零差异；生产前端构建与 exe 核对见 §3 |
| 独立 QA 测试与报告（`t4`） | `tests/qa_repo_review_test.go`（`ARG VERSION=0.2.2`、`version_metadata_v022` 含 `appVersion`/帮助横幅断言、`allowedSpecialIPs` 加当前 `0.2.2.0` 保留历史、自扫描例外加 `tests/QA-REPORT-v0.2.1.md`；`GLFILE2`/`GLDPAPI2`/协议常量断言未放宽）、`tests/qa_general_test.go`（`ClientVersion=2.0.2`）、`tests/qa_harness_test.go`（raw HELLO 自报 `2.0.2`）、`tests/qa_ln002_invite_sync_test.go`（CLI 文本/JSON 期望 `2.0.2` 与注释/日志）、`tests/doc.go`（包注释/测试地图）、`tests/QA-REPORT.md`（标题/指引 + 追加 §10）、`tests/QA-REPORT-v0.2.1.md`（新增归档） | `tests/` 仅测试断言/文档与报告；无产品代码；邀请历史、权限、持久化、回退魔数与加密断言未弱化；归档报告 101,708 字节、SHA-256 `F79910D6765C990C56CD5D1D7E7B6B668B20426577FC02F0185FE4B846FA95B3` 与 `v0.2.1` 标签内 `tests/QA-REPORT.md` 逐字节一致 |
| 文档（`t5` + `t6` 收尾） | `README.md`、`SECURITY.md`、`docs/architecture.md`、`docs/development.md`、`docs/security.md`、`docs/faq.md`、`docs/deploy-docker.md`、`docs/deploy-systemd.md`、`docs/client-v2-api.md`（t1 维护）、`docs/release.md`、`docs/release-v0.2.2.md`（新）、`docs/server-retest-v0.2.2.md`（新）、`docs/final-acceptance-v0.2.2.md`（新）、历史文档 `docs/release-v0.2.1.md`/`final-acceptance-v0.2.1.md`/`server-retest-v0.2.1.md`（顶部历史注记，`t6` 仅更新 v0.2.2 验收链接）、`docs/release-v0.2.0.md`/`final-acceptance-v0.2.0.md`/`server-retest-v0.2.0.md`（顶部注记更新）、v0.1.x 历史文档（仅刷新顶部“当前版本/链接”） | 当前文档统一为 v0.2.2 / server `0.2.2` / client·CLI `2.0.2` / `GLFILE2`；历史正文保留并加注；`t6` 文档修改仅限验收链接、状态回填、索引、冻结交接与 `dist/` 实际状态；未改协议语义 |

### 2.2 LN-R021-01 修复与同类测试同步审计（仅测试）

- **缺陷现象与根因**：v0.2.1 Linux `-race` 复测报告 LN-R021-01：`TestServerRestartAndClientRestartRecovery` 偶发 `host lock alice tunnel: TUNNEL_NOT_FOUND`。旧测试在 Alice `CreateTunnel("AliceLocked")` 返回后立即调用 `host.mgr.LockTunnel(...)`；而 `Manager.LockTunnel` 发请求前按**调用方（房主）本机快照**预检隧道存在性/所有者/锁级别。服务端广播的新隧道事件在 `-race` 并发负载下可能尚未应用到房主缓存，本地预检随即返回 `TUNNEL_NOT_FOUND`（请求未到达服务端），**不是产品权限/预检逻辑缺陷，也不是数据丢失**。
- **修复**（`client/lifecycle_restart_test.go`，`+12/-0`）：在 `host.mgr.LockTunnel` 前新增 `waitForTunnelInSnapshot(t, host.mgr, nid, lockedSID, 5*time.Second, …)`，轮询公开 API `host.mgr.Status(nid)`，仅当快照存在、包含 `AliceLocked` 且满足 `Name=="AliceLocked"`、`OwnerType=member`、`OwnerID=aliceID`、`Enabled && Lock==nil`，同一快照中 Alice 为 `admin`、`st.MyRole==host` 才继续。超时 5s 由 `t.Fatalf` 报出快照诊断（`snapshot/found/name/enabled/online/retained/lock/ownerRole/myRole/rev`）；10ms 只是采样间隔，不是固定 sleep 替代同步；`LockTunnel` 调用与后续锁持久化/重启恢复/回环断言原样保留（未删改、未弱化）。
- **审计助手**（`client/testenv_test.go`，`+67/-0`）：新增 `waitForTunnelInSnapshot(t, m, nid, sid, timeout, what, cond)` 与 `waitForMemberInSnapshot(t, m, nid, mid, timeout, what, cond)`；`cluster.join` 在 `importInvite` 返回后等房主快照含新成员；`cluster.setRole` 在 `SetMemberRole` 前等房主快照含目标成员（原等待目标客户端角色/房主快照的逻辑保留）。
- **同类测试审计修复**（只改测试同步点）：`roles_invites_test.go`（Charlie 晋升改用 `setRole(t, charlie, …)` 并等 Alice/Bob 各自快照反映目标成员角色后断言 `FORBIDDEN`；Alice 锁/删/启停 Charlie 隧道前等 Alice 快照含该管理员隧道；Alice 提升 Bob 前等 Alice 快照看到 Bob 为访客）；`tray_test.go`（房主锁 Alice `A1` 前等房主快照含 A1 且 Alice 为管理员/启用无锁；Alice 锁 Bob `B2` 前等 Alice 快照含 B2 且 Bob 为其快照中的玩家/启用无锁）；`tunnels_test.go`（房主对 Bob 隧道 `SetTunnelEnabled`、锁 Bob TCP、升级 host 锁、锁 Alice 管理员隧道、Alice/房主锁 Charlie 访客保留隧道、Alice 删 Bob UDP、房主删 Alice 管理员与 Bob 剩余隧道等跨客户端操作前，分别等待操作方自己的快照包含目标且所有者角色/锁/保留状态就绪）。`invite_sync_ln002_test.go` 的 `TestLN002KickDuringInitialInviteSync` 经 `c.join`/`setRole` 的共享等待自然覆盖，门闩与终态断言未改。
- **删除行核对**：`client/*_test.go` 相对 `v0.2.1` 仅 5 行删除——`c.setRole(t, nil, charlieID, …)` 改为 `charlie`（更真实的同步），以及 4 处旧 `waitTunnel(...)` 替换为条件更严格的 `waitForTunnelInSnapshot(...)`；**无删除断言、无弱化超时/条件、无跳过测试**。
- **非测试 Go 源码核对**：`git diff v0.2.1 -- '*.go'` 的非 `_test.go` 文件仅 `client/client.go`（注释 + `ClientVersion`）、`cmd/gamelink-client/main.go`（注释 + 帮助横幅）、`cmd/gamelink-server/main.go`（注释 + `defaultVersion`）、`desktop/backend.go`（`appVersion`）、`desktop/live_backend.go`（注释）、`tests/doc.go`（包注释）；无函数、控制流、锁、权限、协议、存储或加密逻辑差异。`tests/` 版本断言变化见 §2.1。
- **边界**：上述证明 LN-R021-01 是测试同步修复且等待条件正确、非 `-race` 下稳定；`t4` 负向对照（临时副本删去新增等待）在非 `-race` 下仍 100/100 通过，说明本机无 gcc/CGO 环境无法复现原 `-race` 竞态。**真实 Linux 多轮 `-race`（至少 3 轮、建议 5 轮，含 `client -race -count=100` 定向与同类测试/QA04）尚未执行，是最终关闭依据，见 §5/§4.4。**

### 2.3 版本一致性核对

| 组件 | v0.2.2 标识/来源 | `t6` 核对证据 |
|---|---|---|
| 服务端 `gamelink-server` | `defaultVersion="0.2.2"`；`gamelink-server 0.2.2 (protocol v2)` | §4.1 #12 临时构建实测；`-X main.version=9.9.9` 覆盖输出 `gamelink-server 9.9.9 (protocol v2)`；`cmd/gamelink-server` 包测试经根 `scripts/check.ps1` PASS |
| 客户端核心/CLI | `client.ClientVersion="2.0.2"`；`gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`；`--json version` `version=2.0.2`、`protocol=2`、`alpn=gamelink/2`；HELLO 上报同版本 | §4.1 #12 临时构建实测；`cmd/gamelink-client`/`client` 测试 PASS；CLI 帮助首行含 `Game Link（鸽链）v0.2.2 客户端核心命令行（gamelink/2）` |
| 桌面 `GameLink.exe` / 元数据 | `appVersion="0.2.2"`；`wails.json` `productVersion=0.2.2`；`info.json` 固定 `0.2.2.0`、`0804`/`0409` 均 `0.2.2`；`package.json`/`package-lock.json` `0.2.2`；PE `FileVersion`/`ProductVersion=0.2.2`、原始 `0.2.2.0` | §3.1 只读核对；`QA10 version_metadata_v022` 与 `desktop/tray_app_test.go`、前端 Mock 测试在根质量门/桌面质量门 PASS |
| Docker / CI | `deploy/Dockerfile` 默认 `ARG VERSION=0.2.2`；`.github/workflows/ci.yml` `--build-arg VERSION=0.2.2` | QA10 `dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2` 子测试 PASS；Docker 未实跑（§5） |
| 协议/数据 | `ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2`、配置/状态 `version: 2`、`GLFILE2` 测试回退、`GLDPAPI2` 生产密文 | `pkg/` 零差异；`tests/qa_*` 断言未放宽；QA09/QA10 最终文档后 PASS（§4.1、§4.2） |

### 2.4 历史材料与文档一致性

- **历史文档**：`docs/release-v0.2.1.md`、`docs/final-acceptance-v0.2.1.md`、`docs/server-retest-v0.2.1.md`、`docs/release-v0.2.0.md`、`docs/final-acceptance-v0.2.0.md`、`docs/server-retest-v0.2.0.md` 与 v0.1.x 历史文档均保留原文；顶部历史注记由 `t5` 添加/更新，`t6` 将 v0.2.1/v0.2.0 验收注记中的 v0.2.2 验收链接指向本报告（未改原文正文）。
- **QA 归档**：`tests/QA-REPORT-v0.2.1.md` 101,708 字节 / SHA-256 `F79910D6765C990C56CD5D1D7E7B6B668B20426577FC02F0185FE4B846FA95B3`，与 `v0.2.1` 标签的 `tests/QA-REPORT.md` 逐字节一致；当前 `tests/QA-REPORT.md` §0–§9 为历史保留、§10 为 v0.2.2 复验。QA 报告 §10.6 中“`dist/SHA256SUMS` 仍是旧列表”是 **QA 交付时快照**；`t6` 已按任务清理旧文件（§3.4），当前状态以本报告与 `release.md` 为准。QA 报告未由 `t6` 修改。
- **文档口径**：当前 12 个活跃文档（README、SECURITY、architecture、development、security、faq、deploy-docker、deploy-systemd、release、release-v0.2.2、server-retest-v0.2.2、final-acceptance-v0.2.2）统一 v0.2.2 / `2.0.2` / `GLFILE2` 口径；`docs/client-v2-api.md` §16 中 `2.0.1` 是 v0.2.1 历史补丁说明（顶部与 §17 已明确当前为 2.0.2）；`desktop/README.md` §1.7 中 `0.2.1`/`2.0.1` 是 v0.2.1 历史证据，当前 §1.8 为 v0.2.2 候选。`docs/protocol.md` 未改动（协议正文与历史 TOC 锚点均保持基线，唯一已知预存问题见 §6）。

## 3. 产物核对与清理

### 3.1 `GameLink.exe` 候选只读核对

| 项 | `t6` 实测/核对值 |
|---|---|
| 来源 | `t3/desktop-v022` 以 `desktop/scripts/build.ps1` 重建（Wails v2.17.4、Go 1.27.5、生产前端、本地 `replace ../` 编入 client 2.0.2 源码）；`t4` 与 `t6` 只读复核；`t6` **未重建、未启动** |
| 路径与字节一致性 | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 大小/mtime/SHA-256 完全相同 |
| 大小 / mtime | **15,794,176 字节 / 约 15.06 MB**；**2026-12-25 11:39:37 +08:00**（两处相同） |
| SHA-256 | **`c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`** |
| PE 资源 | `FileVersion=0.2.2`、`ProductVersion=0.2.2`、`FileVersionRaw=0.2.2.0`、`ProductVersionRaw=0.2.2.0`、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`、`LegalCopyright=Copyright © 2026 Game Link contributors` |
| 签名 | `Get-AuthenticodeSignature` → `NotSigned` |
| Go 构建信息（`go version -m`） | `go1.27.5`；`path github.com/game-link/game-link/desktop`；`dep github.com/game-link/game-link v0.0.0-00010101000000-000000000000 => ../ (devel)`；`-buildmode=exe`、`CGO_ENABLED=0`、`GOOS=windows`、`GOARCH=amd64`、`-trimpath=true`、tags 含 `desktop,wv2runtime.download,production` |
| 前端/版本提示 | `t6` 复跑 `desktop/scripts/check.ps1` 重建被忽略的 `desktop/frontend/dist`：`assets/index-C1sX66mO.js` 361,582 字节（gzip 112.13 kB）与 `t3`/`t4` 记录同名同大小，`index-P2BV8vfw.css` 92,024 字节；该 JS 含「不兼容 v0.2.2」1 处、无「不兼容 v0.2.1」、无 Mock 标记「演示模式，不发起真实连接」；`desktop/frontend/dist` 被 `.gitignore` 忽略，未入 git，也不在 `dist/` 发布候选内 |
| 是否在 `t6` 重建 | **否**。核对：exe mtime `11:39:37` 晚于全部嵌入源码/前端/Go module 输入（受控文件更新者仅 `desktop/README.md` `11:41:19` 与根 `docs/`、`tests/QA-REPORT.md` 等不嵌入 exe 的文档/QA 文件）；`desktop/README.md` 明确记录同值；生产前端重建输出与构建时一致。Wails/Go 重建未必逐字节可复现，源码/版本输入未变时保留已核对候选 |
| 文档哈希一致性 | README、`docs/development.md` §6、`docs/faq.md`、`docs/release.md`、`docs/release-v0.2.2.md`、`docs/server-retest-v0.2.2.md`、`docs/final-acceptance-v0.2.2.md` 与本报告的候选大小/SHA-256/PE 一致；旧 v0.2.1 `e2ba25a3…7434` 仅历史对照（与 v0.2.2 同为 15,794,176 字节但哈希不同，**不得混用**） |
| 重建规则 | 若 captain/维护者之后重新打包并得到不同哈希：必须用实际产物重算大小/SHA-256/PE，并同步 `README.md`、`desktop/README.md`、`docs/development.md`、`docs/faq.md`、`docs/release.md`、`docs/release-v0.2.2.md`、`docs/server-retest-v0.2.2.md` 与本报告注记，再生成匹配的 `SHA256SUMS`；否则以本候选值为准 |

### 3.2 `dist/` 清理记录

| 文件（清理前） | 大小 / 旧 SHA-256 | 处理 |
|---|---|---|
| `dist/game-link-v0.2.1-source.tar.gz` | 4,517,057 字节 / `eaac2f12bd1d6c5ee91ae3939d149acd600fae47275206c45e3db6ec9c5e9d8b` | **已删除**（旧 v0.2.1 源码归档，不可用于 v0.2.2 校验） |
| `dist/game-link-v0.2.1-source.zip` | 4,711,126 字节 / `1ecf398cdcee51b841450a709e047d051cd05e492c572d6c03fa0dd058b2518b` | **已删除** |
| `dist/RETEST-HANDOFF-v0.2.1.md` | 6,933 字节 / `a12a2300b9005d3e3f46ed2bcc152128fec2fa45787b38eabe641faccec0728d` | **已删除**（旧交接说明，仅作历史） |
| `dist/SHA256SUMS`（旧） | 270 字节 / `e324fc5143b0f3ce596e808d07f2b0da4b2b2861c234524aac81ac9339b5c8e2`（内容为旧 exe `e2ba25a3…7434` 与旧归档两行，**不含任何 v0.2.2 校验值**） | **已删除** |
| `dist/GameLink.exe` | 保留：15,794,176 字节 / `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b` / mtime `2026-12-25 11:39:37 +08:00` | **保留为 v0.2.2 发布候选 exe**（`dist/` 清理后仅此一个文件） |

- **清理后 `dist/` 实际清单**：仅 `GameLink.exe`（15,794,176 字节，mtime `2026-12-25 11:39:37`）；无源码归档、无 `SHA256SUMS`、无交接说明；`dist/compat/` 当前不存在。旧 v0.2.1 文件的 SHA-256 仅记录在本报告，不用于 v0.2.2 校验。
- **忽略/临时残留清理**：`t6` 验证用临时二进制 `.tools/tmp/release-v022/bin/`（`gamelink-server.exe`、`gamelink-client.exe`、`gamelink-server-999.exe`）在运行后删除；Linux 交叉测试二进制目录 `.tools/tmp/release-v022/linux-cross/` 与步骤日志在记录后删除；递归检查 `.tools/tmp` 无遗留 `.exe`/`.dll`/`.test`/`.out`/`.zip`/`.tar.gz`/`.a`；仓库根无被忽略的遗留 exe/归档；`desktop/build/bin/GameLink.exe` 作为桌面构建输出保留并仅用于与 `dist/GameLink.exe` 对哈希；`.tools/bin/wails.exe` 为既有构建工具，不是遗留产物。日志 `.tools/tmp/release-v022/t6-*.log` 留在忽略目录作为证据，不进入源码归档或发布包。
- **未由 `t6` 生成的文件**：v0.2.2 源码归档（tar.gz/zip）、新版 `dist/SHA256SUMS`、`RETEST-HANDOFF-v0.2.2.md`、`dist/compat/` 下的 v0.2.0 兼容输入与 `COMPAT-SHA256SUMS`——全部留待 captain 在最终提交上冻结（§7）。归档/兼容输入自身哈希不写入会被打进同一归档的文档；最终以随附校验文件为准。

## 4. 最终快照实跑证据（`t6`；Windows 开发机）

工具链：`.tools/go/bin/go.exe`（Go 1.27.5、Windows amd64、`CGO_ENABLED=0`，无 gcc/cc/clang，无 docker CLI、无 systemd）。日志均在 `.tools/tmp/release-v022/`（忽略目录，不进入归档）。

### 4.1 实跑矩阵

| # | 命令/动作 | 退出码 | 结果与耗时（墙钟；包内耗时） | 证据日志 |
|---|---|---|---|---|
| 1 | 仓库根 `pwsh -NoProfile -File scripts/check.ps1`（gofmt + vet + test + build） | **0** | 墙钟 **73.6s**；`[ok] gofmt`、`[ok] go vet`、`[ok] go test`、`[ok] go build`；`client 4.021s`、`cmd/gamelink-client 0.480s`、`cmd/gamelink-server 0.605s`、`pkg/config 0.073s`、`server 22.700s`、`tests 67.414s`（其余 `pkg/*` 命中同轮缓存 ok） | `t6-check-root.log` |
| 2 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v` | **0** | 墙钟 **150.6s**；`ok …/tests 149.484s`；shuffle seed **`1798173443153536000`**；36 顶层×2 = **72 PASS / 0 FAIL / 0 SKIP** | `t6-tests-count2-shuffle.log` |
| 3 | `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=100 -v` | **0** | 墙钟 **37.1s**；`ok …/client 34.557s`；**100 PASS / 0 FAIL**（LN-R021-01 定向） | `t6-client-restart-count100.log` |
| 4 | `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -count=5 -shuffle=on -v` | **0** | 墙钟 **32.8s**；`ok …/client 30.396s`；shuffle seed **`1798173652641961300`**；**130 PASS / 0 FAIL / 0 SKIP**（26 顶层×5） | `t6-client-full-count5-shuffle.log` |
| 5 | `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^(TestInviteAndRoleLifecycle\|TestTrayToggleSemantics\|TestTunnelLockQuotaRetained)$' -count=50 -v` | **0** | 墙钟 **110.4s**；`ok …/client 108.031s`；**150 PASS / 0 FAIL**（3 个同步审计测试各 50 轮；`TestLN002KickDuringInitialInviteSync` 另在 #9 中 ×10 PASS） | `t6-client-synced-count50.log` |
| 6 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=100 -v` | **0** | 墙钟 **46.2s**；`ok …/tests 43.992s`；**100 PASS / 0 FAIL**（LN-003 重启夹具回归） | `t6-qa04-count100.log` |
| 7 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA02_LN002' -count=3 -v` | **0** | 墙钟 **16.3s**；`ok …/tests 14.213s`；**6 PASS / 0 FAIL**（`…AtReady` ×3、真实一次性 CLI 子进程 `…CLIInviteListSubprocess` ×3，CLI 版本 2.0.2） | `t6-ln002-tests-count3.log` |
| 8 | `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^TestLN002' -count=10 -v` | **0** | 墙钟 **19.5s**；`ok …/client 17.474s`；**50 PASS / 0 FAIL**（5 个 `TestLN002*` 各 ×10，含 `TestLN002KickDuringInitialInviteSync`） | `t6-ln002-client-count10.log` |
| 9 | 桌面 LN-002 真实集成：cwd `desktop`，`.tools/go/bin/go.exe test . -run '^TestDesktopIntegrationV2MemberInviteHistoryAtOnline$' -count=5 -v` | **0** | 墙钟 **4.7s**；`ok …/desktop 3.500s`；**5 PASS / 0 FAIL**（真实 `gamelink-server` 0.2.2 子进程 + 真实 `client.Manager` 2.0.2） | `t6-desktop-ln002-count5.log` |
| 10 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **0** | 墙钟 **22.1s**；`tsc --noEmit` 通过；vitest **7 文件 67/67 passed**；vite 生产构建 `✓ built in 747ms`（`index-C1sX66mO.js` 361.58 kB / gzip 112.13 kB、`index-P2BV8vfw.css` 92.02 kB）；gofmt/vet/test 通过；`[5/5] [ok] 桌面端质量门全部通过` | `t6-check-desktop.log` |
| 11 | 桌面 Go 无缓存：cwd `desktop`，`.tools/go/bin/go.exe test ./... -count=1 -v` | **0** | 墙钟 **5.6s**；`ok …/desktop 3.334s`、`ok …/desktop/shell 0.088s`；**22 PASS / 0 FAIL / 0 SKIP**（桌面 9 + shell 13，含 3 个真实 server/client 集成测试，`Boot.About.Version=="0.2.2"`） | `t6-desktop-go-nocache.log` |
| 12 | 临时构建实测版本：`scripts/go.ps1 build -trimpath -ldflags '-s -w' -o .tools/tmp/release-v022/bin/{gamelink-server,gamelink-client}.exe`（及 server `-X main.version=9.9.9`）后运行 `version`/`--version`/`--json version`/`--help` | **0** | server `gamelink-server 0.2.2 (protocol v2)`；`-X` 覆盖 `gamelink-server 9.9.9 (protocol v2)`；client `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`（`--version`/`version` 一致）；`--json version` 字段 `alpn=gamelink/2`、`name=gamelink-client`、`protocol=2`、`version=2.0.2`；`--help` 首行 `gamelink-client 2.0.2 — Game Link（鸽链）v0.2.2 客户端核心命令行（gamelink/2）`；二进制已在记录后清理 | `t6-version-runtime.log` |
| 13 | exe 只读核对（Get-FileHash/Get-Item/VersionInfo/Get-AuthenticodeSignature/`go version -m`/内嵌前端字符串计数） | — | 与 `desktop/build/bin` 同哈希同大小同 mtime；15,794,176 字节 / `c321aa3e…2e71b` / PE `0.2.2`/`0.2.2.0` / `NotSigned`；详见 §3.1 | `t6-exe-readonly.log` |
| 14 | Linux 交叉（`GOOS=linux GOARCH=amd64 CGO_ENABLED=0`）：`scripts/go.ps1 build ./...`、`vet ./...`、`test -c -o … ./<pkg>`（10 包）、`go list` 检查 `./client` | build **0**、vet **0**、10 个 `test -c` 全 **0** | 墙钟 **23.5s**；10 个测试二进制均为 ELF（魔数 `7F 45 4C 46`）；`go list ./client` 显示 Linux `GoFiles` 含 `fingerprint_other.go`、`secret_other.go`，`IgnoredGoFiles=[fingerprint_windows.go secret_windows.go]`；二进制已在记录后清理；**仅交叉编译/静态检查，未在 Linux 运行** | `t6-linux-cross.log` |
| 15 | `-race` 尝试：`pwsh -NoProfile -File scripts/go.ps1 test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=1` | **2** | `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`；`Get-Command gcc,cc,clang` 无结果；**真实 `-race` NOT RUN**（见 §4.6） | `t6-race-attempt.log` |
| 16 | 无 `.git` 受控源码副本完整 `tests`（`-count=1 -v -timeout 15m`，`GAMELINK_QA_COPY_CHILD=1`；258 受控文件，`hasGitDir=False`） | **0** | 墙钟 **约 40–50s**；`ok …/tests 约 40–46s`；**35 PASS / 0 FAIL / 1 SKIP**（仅防递归 `TestQA09_SourceCopyWithoutGit`）；副本内 QA09 扫描 `candidates=258 textScanned=245 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33` 通过；副本随后删除 | `t6-nogit-tests.log`、`t6-nogit-manifest.txt`、`t6-nogit-run.log` |
| 17 | 最终文档后 QA09/QA10/SecretStoreMagicSync 定向 + 文档自检 | **0 / 0** | QA 定向：墙钟 **约 3–4s**；`ok …/tests 约 1–2s`；**5 PASS / 0 FAIL**；QA09 `candidates=258 textScanned=245 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33`；`DOCKER-UNAVAILABLE` 仅静态；文档自检：33 个 Markdown/28 个目标文档，链接 867/锚点 31/表格 180 全过，0 违规 | `t6-qa09-qa10-final.log`、`t6-docs-selfcheck.log`、`selfcheck-result.json` |

### 4.2 最终文档后的 QA09/QA10 与文档自检

`t6` 在全部文档收尾（含本报告与 `dist/` 清理）后于最终候选上复跑 QA09/QA10 与文档自检；结果在提交前填入：

- **QA09/QA10/SecretStoreMagicSync 定向**：命令 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA09_RepositoryHygieneAndSecretScan|TestQA09_RuntimeArtifactsContainNoKeys|TestQA09_SecretStoreMagicSync|TestQA09_OldVersionIncompatible|TestQA10_DeployStaticReview)$' -count=1 -v`；结果：**exit 0，墙钟 约 3–4s，`ok …/tests 约 1–2s`，5 个顶层测试全 PASS / 0 FAIL**，QA09 扫描统计见 §4.6。
- **文档自检**：**exit 0**，33 个 Markdown/28 个目标文档全过（链接/锚点/围栏/表格/敏感/占位 0 违规；详见 §4.6）。

### 4.3 无 `.git` 副本与 Linux 交叉说明

- **无 `.git` 受控源码副本**：以 `git ls-files -co --exclude-standard` 的 258 个受控文件（含最终文档/报告，排除 `.git`、`.tools`、`.agent-teams`、`node_modules`、构建产物、`dist` 与所有忽略项）复制到 `.tools/tmp/release-v022/nogit/`，`hasGitDir=False`；按 `desktop` 模块编译测试需要复制被忽略的生产前端 `desktop/frontend/dist`（不属受控源码，不计入 258）。在副本 cwd 运行 `.tools/go/bin/go.exe test ./tests/ -count=1 -v -timeout 15m`（`GAMELINK_QA_COPY_CHILD=1`，`GOROOT/GOPATH/GOCACHE/GOTMPDIR` 指向工作区 `.tools`）。最终文档后复跑结果见 §4.6；副本在记录后删除。
- **Linux 交叉（仅编译）**：`build ./...`、`vet ./...` 与 10 个包 `test -c` 全部 exit 0；生成的 ELF 大小（字节）为：`pkg/zbase32` 4,729,626、`pkg/protocol` 6,593,103、`pkg/invite` 5,029,100、`pkg/config` 6,442,178、`pkg/transport` 12,664,970、`server` 14,308,245、`client` 15,148,356、`cmd/gamelink-client` 14,808,248、`cmd/gamelink-server` 13,557,765、`tests` 15,776,151。`go list` 确认 Linux 选用 `secret_other.go`/`fingerprint_other.go`（即 `GLFILE2` 测试回退与该分支的合成指纹），忽略 Windows 专用文件。**交叉编译和 ELF 产物不等于 Linux 上运行通过**；本机未执行任何 Linux 二进制。

### 4.4 `-race` 尝试与边界

- `t6` 实跑 `go test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=1` → **exit 2**，`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`；本机 `Get-Command gcc,cc,clang` 无结果，`CGO_ENABLED` 为空（默认 0）。`t4` 报告同样因无 gcc/CGO 得到 exit 2。
- `t4` 负向对照（临时副本删去新增等待）在非 `-race` 下亦 100/100 通过；结合 `t6` 非 `-race` 定向 100/100、client 全包 130/130、同步同类 150/150，说明本机可证明测试稳定与等待逻辑正确，但**不能证明 `-race` 下原竞态已消除或引入新竞态**。
- **真实 Linux 多轮 `-race` 必须由外部按 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) A3 执行**（至少 3 轮、建议 5 轮 `CGO_ENABLED=1 go test -race -count=1 ./...` 全 exit 0、0 DATA RACE；`client -race -count=100` 定向 restart 与同类同步测试/QA04）。交回前本报告与任何发布文档不得写成 `-race` 已通过或 LN-R021-01 已由 `-race` 实测关闭。

### 4.5 日志与复现

所有证据日志在 `.tools/tmp/release-v022/`（被 `.gitignore` 忽略，不在提交/归档/发布包内）：`t6-check-root.log`、`t6-check-desktop.log`、`t6-tests-count2-shuffle.log`、`t6-client-restart-count100.log`、`t6-client-full-count5-shuffle.log`、`t6-client-synced-count50.log`、`t6-qa04-count100.log`、`t6-ln002-tests-count3.log`、`t6-ln002-client-count10.log`、`t6-desktop-go-nocache.log`、`t6-desktop-ln002-count5.log`、`t6-version-runtime.log`、`t6-exe-readonly.log`、`t6-linux-cross.log`、`t6-race-attempt.log`、`t6-nogit-*.log`、`t6-qa09-qa10-final.log`、`selfcheck-result.json`。复现命令与 §4.1 各行一致；`tests/QA-REPORT.md` §10.5 另有 QA 轮次复现命令（其 `tests` 字段为 QA 当时数值）。

### 4.6 最终定稿实跑记录（QA09/QA10、文档自检、无 `.git` 副本）

以下为全部文档（含本报告）定稿后、最终提交前在最终候选上复跑的结果（被忽略日志目录 `.tools/tmp/release-v022/`）：

- **QA09/QA10/SecretStoreMagicSync 定向**（命令见 §4.2）：**exit 0，墙钟 约 3–4s，`ok …/tests 约 1–2s`，5 个顶层测试全 PASS / 0 FAIL**：
  - `TestQA09_RepositoryHygieneAndSecretScan` PASS（0.81s）：`repo hygiene scan: candidates=258 textScanned=245 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33`（合成向量精确放行、无新增违规；新增本报告被纳入扫描且未放宽真实密钥/本机路径/公网 IP 检查；`.gitignore` 与忽略产物未跟踪检查通过）。
  - `TestQA09_RuntimeArtifactsContainNoKeys` PASS（0.11s，Windows 运行分支 `GLDPAPI2`/`secrets.dat` 无明文）；`TestQA09_SecretStoreMagicSync` PASS（静态核对非 Windows `GLFILE2`/`file-test-fallback`/0600 与 Windows `GLDPAPI2` 均未放宽）；`TestQA09_OldVersionIncompatible` PASS（0.12s，2.0.2 期望 + 协议 v2 常量/旧版拒绝）；`TestQA10_DeployStaticReview` PASS（0.03s，`dockerfile`/`compose`/`systemd_unit`/`server_example_config_v2`/`version_metadata_v022` 全 PASS；`DOCKER-UNAVAILABLE` 仅记录静态审查）。
- **文档自检**（`python -X utf8 .tools/tmp/release-v022/selfcheck.py`，扫描全部 33 个 Markdown、28 个当前/历史目标文档）：**exit 0**；`links_checked=867` 失效 0；`anchors_checked=31` 失效 0（仅 `docs/protocol.md:28` 预存 TOC 锚点作为未改契约文件的已知注记，不计失效）；代码围栏错误 0；`tables_checked=180` 列数错误 0；敏感/占位命中 0；当前文档旧回退魔数字面量 0；未替换模板占位 0；当前活跃文档口径一致。结果文件 `.tools/tmp/release-v022/selfcheck-result.json`，日志 `t6-docs-selfcheck.log`。
- **无 `.git` 受控源码副本**（`nogit.ps1`）：`git ls-files -co --exclude-standard` 共 **258** 个受控文件复制到 `.tools/tmp/release-v022/nogit/`；`hasGitDir=False`；`testsFiles=16`；额外复制被忽略的生产前端 `desktop/frontend/dist`（16 个文件，仅用于桌面模块嵌入编译，不属受控源码/归档）；副本内 `.tools/go/bin/go.exe test ./tests/ -count=1 -v -timeout 15m`（`GAMELINK_QA_COPY_CHILD=1`）：**exit 0，多次最终复跑墙钟 约 40–50s，`ok …/tests` 约 40–46s，35 PASS + 1 SKIP / 0 FAIL**（唯一 SKIP 为防递归的 `TestQA09_SourceCopyWithoutGit`）；副本内 QA09 扫描 `candidates=258 textScanned=245 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33` 通过；清单与日志：`t6-nogit-manifest.txt`、`t6-nogit-tests.log`、`t6-nogit-summary.txt`；副本随后删除（`copy removed: True`）。
- **最终提交后**：`t6` 提交全部受控改动到 `main`；提交不改变测试/QA09 结果（内容与本次复跑一致）。最终 commit 与提交后 `git status`/`git tag`/`git remote`/`dist/` 核对见提交后给 captain 的报告与 §8。

## 5. 未实跑边界（NOT RUN，不得写成已通过）

1. **真实 Linux 多轮 `-race`（最高优先；LN-R021-01 最终关闭依据）**：至少连续 3 轮（建议 5 轮）`CGO_ENABLED=1 go test -race -count=1 -timeout 30m ./...` 全部 exit 0 且无 DATA RACE；`client -race -run '^TestServerRestartAndClientRestartRecovery$' -count=100`（或任务书要求的多批并行）与同步审计同类测试 `-race`；`-race` 下 QA04/`tests`。**NOT RUN**（本机无 gcc/CGO，尝试 exit 2；负向对照非 `-race` 无法复现原竞态）。由任务书 A3 覆盖；报告交回前不得写成 `-race` 已通过或 LN-R021-01 已完成 `-race` 实测关闭。
2. **真实 Linux 上的 `GLFILE2`/`file-test-fallback` 运行分支与全量测试**：`secrets.json` 0600 权限、`GLFILE2` 魔数断言/日志、Linux 全量 `tests`、Unix 属主保留测试（root 与普通用户）、Linux 上 QA04 压力多轮——**NOT RUN**；本机仅 `TestQA09_SecretStoreMagicSync` 静态核对 + Linux 交叉 `build`/`vet`/`test -c`（仅编译）。由任务书 A2/A3/A5 覆盖。
3. **真实 Linux Docker 8443/udp（v0.2.2）**：`docker build`/镜像版本、compose 以非 root `65532` + host 网络 + 只读根 + 无 capability 运行、`init --listen 0.0.0.0:8443`、`healthy`、`ss -lunp` 仅 UDP 8443、`state_file` v2 落盘/重启恢复、CLI 握手/建房/角色/邀请冒烟、Docker 上 LN-002 一次性 CLI。本机无 docker CLI（QA10 记录 `DOCKER-UNAVAILABLE`），仅静态审查通过；**NOT RUN**。由任务书 B1–B3 覆盖。
4. **真实 Linux systemd 443/udp（v0.2.2）**：非 root `gamelink` + `CAP_NET_BIND_SERVICE` 绑定、`ProtectSystem=strict`/`StateDirectory`/`ReadWritePaths`、`healthcheck`、SIGTERM 优雅停机/重启恢复、CLI 冒烟。本机无 systemd；**NOT RUN**。由任务书 C1–C3 覆盖。
5. **v0.2.0→v0.2.2 保数据升级（及 v0.2.1→v0.2.2 实机路径）**：用随复测包附带的 `game-link-v0.2.0-source.tar.gz`（计划由不可变 `v0.2.0` 标签生成，放在 `dist/compat/`，由 captain 冻结时产出）构建真实 v0.2.0 旧镜像/旧二进制，创建旧网络/成员/角色/邀请/隧道后保留卷/配置/证书/私钥/`state.json` 替换为 v0.2.2 启动（不重新 `init`），核对版本、端口、原数据/邀请码、state v2、无数据丢失。**NOT RUN**：兼容输入尚未生成，需由 captain 随复测包交付后按任务书 B4（Docker）与 C-upgrade（systemd）实跑；若缺输入/校验失败记录 `BLOCKED/NOT RUN`。协议/数据格式未变只是代码审计结论，不等于升级已验证。
6. **真实 Windows 桌面交互（v0.2.2 exe）**：`t3` 重建、`t4` 与 `t6` 只读核对均**未启动 release exe**；未做 WebView2 窗口渲染/交互、通知区托盘/真实鼠标点击/右键动态菜单/置灰、关闭询问弹窗（默认焦点/Esc/记住选择）、最小化到托盘、OS 关机/注销、任务栏差异、SmartScreen/签名/杀软。由任务书阶段 W 与 `desktop/README.md` 第 7 节人工复核；本报告不宣称桌面人工验证通过。
7. **真实硬件设备指纹与 DPAPI 跨环境**：真实 `MachineGuid`+SMBIOS UUID/卷序列号读取、换主板/重装后哈希变化、跨用户/跨机器密文不可解；自动化只用合成指纹；Windows 临时目录真实 DPAPI 已验证但不代表真实硬件变化。**NOT RUN**。
8. **公网/WAN、跨 NAT、真实多台设备、丢包/路径 MTU**：自动化端到端均在回环（`127.0.0.1`、`127.77.x.y`）完成；外部可达性（任务书 D）为条件项，无可控第二台外网主机/防火墙时如实 `NOT RUN`。
9. **GitHub Actions 实际运行、`wails build` 逐字节可复现性、代码签名、第三方依赖/供应链审计**：工作流仅本地 YAML/静态检查；重建 exe 未必逐字节复现；exe 未签名；不做供应链审计。**NOT RUN**。
10. **发布冻结动作（captain）**：annotated `v0.2.2` 标签、`game-link-v0.2.2-source.tar.gz`/`.zip`、新版 `dist/SHA256SUMS`、`RETEST-HANDOFF-v0.2.2.md`（拟名）、`dist/compat/game-link-v0.2.0-source.tar.gz` 与 `COMPAT-SHA256SUMS`、推送与 Release 附件尚未完成（`t6` 已清理旧 v0.2.1 文件并提交 `main`）。归档自身哈希不写入会被打进同一归档的文档，以冻结后 `SHA256SUMS` 为准；仓库未配置远端时推送与 GitHub Release 上传由维护者执行。

## 6. 缺陷状态与已知观察

- **无新产品缺陷**：`t4` 独立 QA 与 `t6` 差异审查/最终快照复跑均未发现需要实现方返工的产品缺陷；无已知阻断/高/中未决产品缺陷。既有安全/功能边界不变（服务端可见明文、指纹客户端自算可伪造、单房主无 2FA/ACL、非 E2E、UDP 分片可丢等），详见 [`security.md`](security.md) 与 [`faq.md`](faq.md)。
- **LN-R021-01 状态**：纯测试同步修复已完成并有 Windows 非 `-race` 压力与代码审计证据；**真实 Linux 多轮 `-race` NOT RUN → 尚不能写成 `-race` 实测关闭**，最终关闭依据由外部复测报告给出。LN-001 静态防漂移 + Windows DPAPI 严格断言 PASS（Linux 运行待复测）；LN-002 产品修复（client 2.0.1 引入，2.0.2 沿用）有 QA 独立回归；LN-003 测试夹具修复并 QA04×100 稳定。
- **QA 报告与当前状态的差异说明**：`tests/QA-REPORT.md` §10.5/§10.6 记录的是 QA 交回时（`t5` 之前）的 `dist/` 状态（仍有旧 v0.2.1 文件、旧 `SHA256SUMS`）；`t6` 已按任务清理由此产生的旧文件，QA 报告本身未改，当前状态以本报告 §3.2 与 `release.md` §4.3 为准。
- **已知预存文档小问题（低，非阻断，未修改契约文件）**：`docs/protocol.md` 自带目录第 7 条锚点 `#7-udp-中继quic-datagram` 与章标题“UDP 中继（QUIC DATAGRAM，多所有者）”的 GitHub 锚点不一致（应为后者含“多所有者”）；该问题在 `v0.2.1` 基线即存在、`t5` 已记录；为保持协议契约文件零差异，`t6` **仅记录不修改**（不改协议语义），外部阅读请直接定位 §7 标题。其余文档相对链接与锚点在 `t6` 最终文档自检中全部有效（§4.6）。
- **候选哈希时效**：exe 候选值冻结于 `t3` 重建/`t4`、`t6` 只读复核（15,794,176 字节 / `c321aa3e…2e71b` / PE `0.2.2`/`0.2.2.0`）；若维护者之后重建并得到不同哈希，须按 §3.1 重建规则同步全部文档并生成匹配的 `SHA256SUMS`。旧 v0.2.1 `e2ba25a3…7434` 仅历史，**不得混用**。

## 7. captain 冻结交接清单

1. **确认提交与工作区**：`git log -1` 为 `t6` 最终发布候选提交（提交信息见 §8），`git status --short` 为空；`git tag -l` 仅 `v0.1.0`、`v0.1.1`、`v0.2.0`、`v0.2.1`（无 `v0.2.2`）；`git remote` 为空、未推送。受控文件总数 **258**（提交前后一致）。
2. **确认 `dist/` 候选**：当前应仅含 `dist/GameLink.exe`（15,794,176 字节 / mtime `2026-12-25 11:39:37 +08:00` / SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b` / PE `0.2.2`/`0.2.2.0` / NotSigned）；冻结前用 `Get-FileHash` 再确认未变、与 `desktop/build/bin/GameLink.exe` 同哈希。若决定重新构建 exe，按 §3.1 更新全部文档/哈希后再冻结。
3. **创建 annotated `v0.2.2` 标签**：在最终发布候选提交上创建并注释（如 `git tag -a v0.2.2 -m "Game Link v0.2.2"`）；保留历史标签不动。
4. **生成 v0.2.2 源码归档（由 captain 执行，`t6` 未生成）**：在最终提交上用 `git archive` 生成 `dist/game-link-v0.2.2-source.tar.gz` 与 `dist/game-link-v0.2.2-source.zip`（拟名、以实际交付为准；建议顶层 `game-link-0.2.2/`），仅含受控文件 **258 个**；核对不含 `.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、`dist/`、真实配置/证书/密钥/状态/日志。核对归档清单包含本报告、`docs/release-v0.2.2.md`、`docs/server-retest-v0.2.2.md`、`tests/QA-REPORT-v0.2.1.md`、更新后的 `tests/QA-REPORT.md` 与全部 `tests/qa_*.go`。
5. **生成新版 `dist/SHA256SUMS`**：包含实际测得的 SHA-256——`GameLink.exe`（候选 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`）与 v0.2.2 源码归档（tar.gz/zip 实际哈希；归档哈希不写入会被打进同一归档的文档）；生成后建议 `sha256sum -c SHA256SUMS`/`Get-FileHash` 自检。
6. **生成复测交接说明**：建议 `dist/RETEST-HANDOFF-v0.2.2.md`（拟名），汇总交付物清单与校验值、[`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) 最高优先项（多轮 `-race`、`client -race -count=100` 定向、B4/C-upgrade）、当前未实跑边界、兼容输入位置/校验方式与报告回传要求。
7. **生成 v0.2.0 兼容测试输入（仅随复测包附带）**：在 `dist/compat/` 下生成 `game-link-v0.2.0-source.tar.gz`（从不可变 `v0.2.0` 标签用 `git archive`，拟名/实际以交接为准）与 `COMPAT-SHA256SUMS`。它只用于任务书 B4（Docker）与 C-upgrade（systemd）构建真实 v0.2.0 旧镜像/旧二进制（旧版应为 `gamelink-server 0.2.0 (protocol v2)` / `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`），**不进入 `dist/SHA256SUMS` 的 v0.2.2 发布校验清单、不随 v0.2.2 源码归档分发、不与 v0.2.2 产物混列**；若最终未附带或校验失败，任务书要求 B4/C-upgrade 记 `BLOCKED`，不得用伪造/改写版本常量的旧版替代。
8. **冻结后终检**：核对 `dist/` 实际文件与清单（`GameLink.exe`、`game-link-v0.2.2-source.tar.gz`/`.zip`、`SHA256SUMS`、交接说明、可选 `compat/`）、归档文件数 258 且无 `.git/`/工具链/真实凭据；确认本报告未内嵌归档自身哈希；`git status` 干净。可再跑 `scripts/check.ps1` 与 `QA09/QA10` 但归档/标签冻结后不要改动受控文件。
9. **交付/发布**：`GameLink.exe`（未签名）、v0.2.2 源码归档、`SHA256SUMS`、`RETEST-HANDOFF-v0.2.2.md`、本报告、`tests/QA-REPORT.md`、[`release-v0.2.2.md`](release-v0.2.2.md)、[`release.md`](release.md)、[`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)，以及仅随复测包附带的 v0.2.0 兼容输入/`COMPAT-SHA256SUMS`。推送、GitHub Release 附件与外部测试机分发由维护者/captain 执行（仓库未配置远端）。
10. **外部复测跟进**：Linux 测试方按任务书 A1–A5、B1–B4、C1–C4（含 C-upgrade）、D/W 逐项给出 `PASS/FAIL/BLOCKED/NOT RUN`；重点以 A3 多轮 `-race` 与 B4/C-upgrade 保数据升级回填 LN-R021-01 最终关闭依据与升级验证。`t6`/本报告不预填外部结论。Windows 人工复核按任务书阶段 W 或如实 `NOT RUN`。

## 8. `t6` 提交记录与验收对照

- **最终受控改动**：相对 `v0.2.1` 共 **62 个受控文件（58 修改 + 4 新增；含新增文件共 +2,733/-469 行；不含忽略产物）**；`t6` 在 `t1`–`t5` 改动之上仅新增本报告、回填文档收尾/索引/历史注记、清理 `dist/` 旧 v0.2.1 文件与忽略临时二进制。全部最终改动由 `t6` 提交到 `main`，提交信息：`release: Game Link 0.2.2 (LN-R021-01 test sync, version metadata, desktop rebuild, docs, QA and final acceptance)`。**本报告不内嵌自身所在提交哈希**；最终 commit 哈希见 `git log -1` / `git rev-parse HEAD` 与 t6 给 captain 的报告。
- **提交后核对**（`t6` 在提交后执行）：`git status --short` 为空（工作区干净）；`git tag -l` 仍仅 `v0.1.0`、`v0.1.1`、`v0.2.0`、`v0.2.1`（无 `v0.2.2`）；`git remote` 为空、未推送；`dist/` 仅 `dist/GameLink.exe`（15,794,176 字节 / SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`），无源码归档、无 `SHA256SUMS`、无交接说明、无 `compat/`。
- **验收项对照**：

| 任务要求 | 状态 | 证据 |
|---|---|---|
| (1) 审查 `v0.2.1..HEAD`：LN-R021-01 为测试同步修复；产品运行逻辑/协议/权限/状态不变；版本一致；测试/QA/文档一致；历史文档保留并加注 | ✅ | §2；`pkg/`、`docs/protocol.md`、`client/secret_*.go`、`client/fingerprint_*.go`、compose/systemd/示例配置、`go.mod`/`go.sum`、`desktop/go.mod`/`go.sum` 零差异；`server/` 仅 `deploy_test.go`；非测试 Go 源码仅版本字符串/注释/帮助横幅；QA10/QA09 版本/扫描断言 PASS；历史验收/QA 归档与注记见 §2.4 |
| (2) 产物核对；`dist/` 与 `desktop/build/bin` 一致并记录新值/PE；清理旧 v0.2.1 归档/校验/交接（保留新 exe；不生成归档/新版校验/兼容归档；保留 `compat` 若存在）；清理根/忽略临时残留 | ✅ | §3；`dist` 与 `desktop/build/bin` 15,794,176 字节 / `c321aa3e…2e71b` / mtime `2026-12-25 11:39:37` / PE `0.2.2`/`0.2.2.0` / `NotSigned` 完全一致；未重建/未启动；`dist/` 清理后仅 `GameLink.exe`，`compat` 不存在（未创建/未删除）；临时二进制已清理，根无残留 |
| (3) 实跑确认：根/桌面 check、桌面无缓存 Go、tests 两轮乱序、client restart ×100、LN-002/QA04 回归、最终文档后 QA09/QA10、无 `.git` 副本、Linux 交叉 | ✅（Windows/仅编译范围） | §4；根 check exit 0（73.6s）、tests 72 PASS/0 FAIL、restart 100/100、client 全包 130/130、同类 150/150、QA04 100/100、LN-002 tests 6/client 50/桌面 5、桌面无缓存 22 PASS、desktop check exit 0（67/67）、无 `.git` 258 文件副本 35 PASS+1 SKIP、Linux cross build/vet/10 test-c exit 0、最终 QA09/QA10 与文档自检 PASS（§4.6）；未实跑项如 §5 如实列明 |
| (4) 编写 `docs/final-acceptance-v0.2.2.md`（结论/修复说明/差异/版本/证据/exe/边界/冻结交接）；保留 v0.2.0/v0.2.1 验收历史并加注/链接；README/docs 索引更新 | ✅ | 本报告；历史验收注记链接本报告；README 文档索引/目录树、`docs/development.md` 索引/目录树/流程、`docs/release.md`、`docs/release-v0.2.2.md`、`docs/server-retest-v0.2.2.md` 均已更新 |
| (5) 全部最终改动提交 `main`，工作区干净；不 tag/推送/生成最终归档/兼容归档；报告最终 commit、exe 大小/SHA、测试结果、待外部项与冻结清单 | ✅ | §7/§8 与给 captain 的最终报告；提交后核对见 §8；未 tag/未推送/未生成归档、新版 `SHA256SUMS` 或兼容归档（由 captain 冻结） |

---

*报告结束。本报告为 `t6/release-v022` 的最终集成验收交付，结论仅覆盖 Windows 开发机可执行范围；真实 Linux 多轮 `-race`、Docker/systemd 实机、v0.2.0→v0.2.2 保数据升级与真实 Windows 桌面人工复核均为外部未实跑项，不得据本报告写成已通过。*
