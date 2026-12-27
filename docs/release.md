# Game Link（鸽链）发布清单与发布说明（v0.2.6）

> **当前版本**：`0.2.6`（**稳定性与测试可靠性补丁**：CI 桌面集成测试临时路径 CI-01、client 测试端口分配器 LN-R025-01、失败错误帧交付加固 LN-R025-02、高负载 VLAN 重连数据面就绪顺序 LN-R025-03、CLI VLAN 文档更正 LN-R025-04、完整交付资产与 Docker 复测建议 LN-R025-05/06；协议仍为 `gamelink/2`；服务端 `0.2.6`、桌面 `0.2.6`、客户端核心/CLI `2.0.6`；官方扩展 `virtual-lan 1.0.0` 保持不变）　**日期**：2026-12-27（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是 **v0.2.6 发布清单**：汇总本版范围、交付物与校验值位置、构建/使用命令、已执行 QA/文档自检证据、未实跑边界、已知限制与发布检查表。简版发布与升级指南见 [`release-v0.2.6.md`](release-v0.2.6.md)；Linux 复测任务书见 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)；客户端域补丁说明见 [`client-v2-api.md`](client-v2-api.md) §21；独立 QA 报告见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14（§0–§13 为 v0.2.5 及更早历史原文，v0.2.5 报告逐字节归档于 [`tests/QA-REPORT-v0.2.5.md`](../tests/QA-REPORT-v0.2.5.md)）。
>
> **交付状态（已由 captain 冻结并发布）**：实现 `t1`–`t5`、独立 QA `t6`（含 `t4` 夹具/回归）、文档 `t7` 与最终集成 `t8/release-v026` 均已交付；`t8` 完成差异/安全审计、最终快照串行复跑、旧 `dist/` 清理、[`final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md) 产出与回填，并经 captain 授权仅修正 `server/failframe_test.go` 的丢包夹具误报（测试代码，产品行为正确）。captain 已完成冻结与真实发布：推送 `main` 后 GitHub Actions `ci.yml` 运行 **`52121835126`**（代码提交 `eefacc0`）结论 **success**，`Go checks, tests and builds (Linux)`、`Race detector (Linux)`、`Windows desktop (test and single exe)`（CI-01 真实回归通过，Wails 重建并上传 artifact）、`Server container image build (no push)`（0.2.6）四个 job 全过；CI 重建 exe artifact 16,536,576 B / PE 0.2.6 / SHA-256 `9c9dab0b84928e601231a74456fad1e4d3b860a7b0438ab862f895ddd9036401`，与本地冻结候选 `b3f507c2…b24e24` 同大小/同版本，仅 61 字节构建元数据差异（Wails 重建非字节确定），主 Release 发布本地 QA/README 核对候选。captain 已创建 annotated `v0.2.6` 标签，生成并冻结 `dist/game-link-v0.2.6-source.tar.gz`/`.zip`、新版 `dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.6.md`，创建主程序 GitHub Release `v0.2.6` 上传 `GameLink.exe`、两份源码归档、`SHA256SUMS`、交接说明并在线下载核对哈希一致；独立 Release `ext-vlan-v1.0.0`/清单/zip 不变、已在线核对，v0.2.6 不重发。**仍为 NOT RUN**：v0.2.6 外部独立 Linux/云主机完整多轮 `-race` 与 A1–A5/B/C/D/W、Docker/systemd 0.2.6 实机与 v0.2.5→v0.2.6 升级、真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2 人工交互、Windows 原生 `-race`；外部复测交回前不宣称外部通过，不正式关闭 LN-R025-01/02/03、LN-R024-01、LN-R023-01。本文正文中“待 captain/尚未发布/CI NOT RUN”的句子为 `t8` 交付时快照，以本状态与 [`final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md) 顶部注记为准。
>
> **归档自身哈希不内嵌**：captain 已在最终发布提交上生成并冻结 v0.2.6 源码归档、`dist/SHA256SUMS` 与 `dist/RETEST-HANDOFF-v0.2.6.md`，并随主程序 GitHub Release `v0.2.6` 上传；归档自身哈希只写入随附校验文件/交接说明，不写入会被打进同一归档的本文档或其它当前文档。已实测并冻结的产物：`dist/GameLink.exe`（16,536,576 B / `b3f507c2…b24e24`，与 CI 重建 artifact `9c9dab0b…36401` 同大小/版本、仅 61 字节元数据差异）、扩展 zip（1,998,714 B / `cdb3…ff2b3`，未变）与扩展清单（819 B / `54cdf96a…bfb8a3`，未变）；`dist/` 仅含新 exe、v0.2.6 源码归档/校验/交接及 `dist/extensions/` 扩展候选 zip，无旧 v0.2.5 归档残留；扩展 zip 由独立 Release `ext-vlan-v1.0.0` 固定并随复测包交付。
>
> **历史版本**：v0.2.5 的发布说明、最终验收报告与复测任务书原文归档于 [`release-v0.2.5.md`](release-v0.2.5.md)、[`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)（顶部均已加 v0.2.6 历史注记，原文不重写）；v0.2.4 及更早的发布/验收/复测文档保留原文与既有历史注记，其版本号、哈希、结论与验证数字**不适用于 v0.2.6**。v0.2.5 外部 Linux 复测结果（A1/A2/A4/A5/C PASS、A3.1 8 轮中 5 PASS/3 FAIL、B BLOCKED、D/W NOT RUN）见 §1.2 与 [`release-v0.2.6.md`](release-v0.2.6.md) §4.1。独立 QA 旧报告归档：`tests/QA-REPORT-v0.2.5.md`（254,793 B / SHA-256 `2725944b727e6f66e4e0375085cd79e46cda1ff625349a7366cbaa8ae44e3ae8`，与归档前当前报告逐字节一致）及更早的 `QA-REPORT-v0.2.4.md` 等。

## 1. 发布摘要

### 1.1 本版范围与交付方

v0.2.6 是 v0.2.5 之后的**稳定性与测试可靠性补丁**；协议常量保持 `gamelink/2`（`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`），`GLI2` 邀请码、配置/状态 `version: 2`（可选 `vlan` 字段形状不变）、`GLFILE2` 测试回退容器、`GLDPAPI2` Windows 生产密文、既有端口映射/角色/邀请/隧道/锁/配额/VLAN 语义、Docker `8443/udp` 与 systemd `443/udp` 默认端口均不变；未新增外部依赖、公开 API、协议消息或错误码取值；官方扩展 `virtual-lan 1.0.0`、清单、zip、签名与独立 Release `ext-vlan-v1.0.0` 均未改动、不重发。

| 交付 | 任务（实际 ID） | 摘要 |
|---|---|---|
| CI 桌面集成路径修复 | `t1/ci-desktop-it-path`（gui-dev） | 仅改 `desktop/integration_v2_test.go`：`buildServerBinary` 的 `goBin`、仓库根（`cmd.Dir`）、构建临时根、`MkdirTemp` 结果、产物 `bin` 全部绝对化；`GOTMPDIR` 为空改用 `os.TempDir()`，非空 `filepath.Abs`；`os.Stat` 校验产物、失败清理、`TestMain` 清理绝对目录。修复 GitHub Actions 未设 `GOTMPDIR` 时测试按 `desktop/` 相对路径找不到仓库根下 `gamelink-server.exe` 的问题。回归：修复前 3 个真实集成全部复现，修复后 `go test -count=1 ./...` PASS、`desktop/scripts/check.ps1` 全绿、无残留 |
| 客户端域 LN-R025-01/02/03 + 2.0.6 | `t2/client-tests-vlan-v026`（client-dev） | 仅 `client/`、`cmd/gamelink-client/`、`docs/client-v2-api.md` §21：新增 `client/testports_test.go`（`clientTestPorts`，30 TCP + 10 UDP 调用点与服务端监听端口统一分配、7 回归）；新增 `client/failframe.go`（无失败帧时 `; code=` 兜底分类、失败分类入口调整、`client/failframe_test.go`）、夹具恢复生产默认 `FlushDelay=75ms`/`FailCloseGrace=1s`；`client/vlan_state.go`/`vlan_data.go` 新增 `armVLANDataPlane` 原子发布 Active+武装 relay、`setVLANLease` 返回生效、`client/vlan_ready_regression_test.go` 确定性回归、`vlan_lifecycle_integration_test.go` 等测试同步；`ClientVersion=2.0.6`、CLI 版本/帮助断言同步 |
| 服务端失败帧交付加固 + 0.2.6 | `t3/server-failframe-v026`（server-dev） | `server/conn.go`、`server.go`、`member.go` 等：失败响应帧写出后保持连接等对端确认或 `DefaultFailCloseGrace=1s`（`Options.FailCloseGrace` 可调，`Shutdown`/srv 上下文唤醒），期间 QUIC 重传；关闭 reason 追加 `; code=<API错误码>` 兜底（不改关闭码/原消息/帧内错误码）；事件关闭仍 `DefaultFlushDelay=75ms` 且无后缀；新增 `server/failframe_test.go` 10 个顶层回归；`cmd/gamelink-server` `defaultVersion=0.2.6`、`deploy/Dockerfile`/`.github/workflows/ci.yml` `VERSION=0.2.6`、`server/deploy_test.go` 同步 |
| QA 夹具恢复 + QA14 回归 | `t4/qa-fixtures-v026`（qa） | 仅 `tests/`：`tests/qa_harness_test.go` 移除共享 `FlushDelay=5ms` 覆盖，恢复生产默认（事件 75ms / 权威失败宽限 1s）并加共享路径零覆盖守卫；新增 `tests/qa_v026_failframe_test.go` 6 个 `TestQA14_V026_*` 黑盒回归（默认夹具实测约 1.0004–1.0013s 宽限且 reason 带 `; code=UNAUTHORIZED`、原始协议 6 类权威失败帧码、并发 96 次失败帧、真实 client 并发 72 次、慢读 150/250/400ms、短事件冲刷独立性）；未弱化错误码期望/超时 |
| 桌面 0.2.6 + exe 重建 | `t5/desktop-v026`（gui-dev） | 版本元数据与文案升 `0.2.6`（`wails.json`、`info.json` 固定 `0.2.6.0`/`0804`/`0409`、`backend.go appVersion`、前端 `package.json`/`package-lock.json`、Mock About/clientVersion/旧版 GLI1 错误、seed 日志、`ImportInviteModal`、托盘测试断言）；新增/同步前端与 Go 断言（vitest 8 文件 73 用例）；`desktop/README.md` 同步；重建 `dist/GameLink.exe`（16,536,576 B / `b3f507c2…b24e24`，与 `desktop/build/bin/GameLink.exe` 一致，PE `0.2.6`/`0.2.6.0`）；仅保留下限/历史文案 `0.2.5`（清单最低版本、核心既有错误原文、扩展页升级提示） |
| 独立 QA | `t6/qa-v026`（qa） | 仅 `tests/`：QA10 子测试升 `version_metadata_v026`、QA09 白名单加入归档 `QA-REPORT-v0.2.5.md`、版本断言/客户端自报同步 `2.0.6`；归档 v0.2.5 报告并追加 §14；独立复验 LN-R025-01/02/03、CI GOTMPDIR 清空模拟、Windows 全量乱序 114 PASS、QA06 200、QA04 300/500、WSL2 全量 `-race -count=2 -shuffle=on` 112 PASS/2 设计 SKIP/0 DATA RACE、定向 `-race` 全绿、无 `.git` 副本、Linux 交叉仅编译、候选 zip/清单/生产公钥验签；结论 PASS（Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围）；未发现本轮实现范围内新的阻断缺陷；既有 ImportInvite 恢复分支 backlog 记入 §14.8 |
| 文档 | `t7/docs-v026`（docs-dev，本任务） | 当前文档升 `v0.2.6`/`0.2.6`/`2.0.6`；更正 LN-R025-04（CLI 2.0.5/2.0.6 已有 `vlan` 子命令与用法）；`docs/protocol.md` 按 captain 授权仅补充 §4.5/§8.2 失败 reason 兜底说明及顶部 v0.2.6 注记；新增 [`release-v0.2.6.md`](release-v0.2.6.md)、[`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)；重写本文件为 v0.2.6 候选清单；v0.2.5 三份归档加历史注记（原文不重写）；自检 + QA09/QA10 复跑。未改产品/测试/部署/桌面 README/`client-v2-api.md`/扩展与 VLAN 技术契约；未改 `tests/QA-REPORT*` |
| 最终集成与发布 | `t8/release-v026`（architect，**已交付并由 captain 复核冻结发布**） | 最终差异/安全审计（75 文件按域 + `git diff --check` + 敏感/绝对路径扫描）、最终快照**串行**复跑（根/桌面质量门、GOTMPDIR 清空桌面 28 PASS、tests 乱序 114 PASS、QA06 200、QA04 300/500、定向多轮、Linux 交叉、无 `.git` 副本、QA09/10/文档自检）、`dist/` 旧 v0.2.5 归档/旧 `SHA256SUMS`/旧交接清理（保留新 exe 与扩展 zip）、[`docs/final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md) 产出、本文件/`release-v0.2.6.md`/`server-retest-v0.2.6.md`/`README.md`/`development.md`/`QA-REPORT.md`（末尾追加）回填与最终提交；经 captain 授权仅修正 `server/failframe_test.go` 丢包夹具误报（测试代码，§4.3.1）。captain 已完成复核、最终文档状态提交、annotated `v0.2.6` 标签、源码归档/`SHA256SUMS`/`RETEST-HANDOFF-v0.2.6.md` 生成冻结、推送 `main` 与标签、真实 GitHub Actions `ci.yml` run `52121835126` 四 job 全 success、主 Release `v0.2.6` 发布与资产下载核对（§4.4）。 |

### 1.2 缺陷/修复、外部复测与继承状态

| 编号 | 性质 | v0.2.6 状态 |
|---|---|---|
| **CI-01**（GitHub Actions Windows desktop 集成测试相对临时路径） | 测试代码缺陷（`desktop/integration_v2_test.go`） | **已修复并实跑验证**：本机 `GOTMPDIR` 清空 + `TEMP`/`TMP` 工作区绝对目录，桌面无缓存 `go test ./... -count=1 -v` 28 顶层 PASS、3 个真实 `gamelink-server 0.2.6` 子进程集成 PASS、无残留；真实 GitHub Actions `ci.yml` run `52121835126` 的 Windows desktop job **success**（真实 runner 未设 `GOTMPDIR` 下集成通过、Wails 重建上传 artifact、无残留） |
| **LN-R025-01** | client 测试端口夹具复用（仅测试代码；外部 A3.1 第 2 轮） | **已修复（本机/WSL2 独立 QA PASS）**：`clientTestPorts` 按测试作用域唯一、非临时 `[20000,29999]`、TCP/UDP 统一集合、真实 bind 探测/清理；7 回归；`TestMultiOwnerTCPAndUDP -race -count=100` 100 PASS/0 `PORT_CONFLICT`/0 race；QA04 300/500 0 冲突。**外部关闭待 v0.2.6 A3.2/A3.1 全绿** |
| **LN-R025-02** | 权威失败错误帧未送达退化（服务端运行时 + 客户端兜底 + 夹具；外部 A3.1 高负载 QA02/QA03） | **已修复（本机/WSL2 独立 QA PASS）**：服务端等确认/1s 宽限/重传/`; code=` 兜底；客户端仅无帧时解析后缀分类；夹具恢复 75ms/1s；QA14 6 回归 + server/client 新回归；QA02/QA03 client 各 50 轮合计 100 PASS/0 race、QA14 `-race -count=10` 60 PASS。**协议/错误码/关闭码未改；外部关闭待 v0.2.6 A3.3/A3.1 全绿** |
| **LN-R025-03** | 高负载 VLAN 重连数据面就绪顺序（客户端运行时 + 测试同步；外部 A3.1 第 8 轮） | **已修复（本机/WSL2 独立 QA PASS）**：`armVLANDataPlane` 原子发布 Active+武装 relay、`setVLANLease` 生效语义；确定性回归 `TestVLANActiveVisibilityNotAheadOfRelayReady`；测试 `connEpoch` 前进等待 + 正向送达按 UDP 语义重试（8s 不放大）；WSL2 常规与 4 核+16 干扰 `-count=100` 均 100 PASS/0 race。**外部关闭待 v0.2.6 A3.4/A3.1 全绿** |
| **LN-R025-04** | 文档错误：现行文档误称 CLI 无 VLAN 子命令 | **已在 v0.2.6 当前文档更正**：CLI 2.0.5/2.0.6 实际含 `vlan capabilities/status/refresh/rooms/room/create/update/delete/join/leave/lease/stats/listen`（`TestCLIVLANCommandsEndToEnd` 真实服务端覆盖）；v0.2.5 及更早归档原文不重写，v0.2.5 三份归档顶部加历史注记说明。代码/测试未改 |
| **LN-R025-05/06** | 交付资产不完整、Docker 复测环境建议 | **已在 v0.2.6 任务书修复文档侧**：[`release-v0.2.6.md`](release-v0.2.6.md) §2.1 与 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) §1.1 列全主 Release 资产与扩展独立 Release 资产/哈希，区分必测/可选/收到即核对，未收到如实记 `NOT RUN（未随包提供）` 并列交付缺口；B 阶段需可访问 `gcr.io`/模块代理或预加载镜像/缓存，否则如实 `BLOCKED`；v0.2.5 已 PASS 的 A1/A2/A4/A5/C 可聚焦回归但仍须 A3.1 完整多轮。外部结论待交回 |
| **v0.2.5 外部 Linux 复测（历史基线，仓库外 `retest-report-v0.2.5.md`）** | 外部独立主机结果 | **A1/A2/A4/A5/C 系统级 PASS**（A5 QA06 `-count=200/300`、QA04 `-count=300/500` 0 冲突、C systemd 实机、真实 v0.2.0 互通）；**A3.1 8 轮中 5 PASS/3 FAIL**（第 2 轮 LN-R025-01 `PORT_CONFLICT`、LN-R025-02 失败码退化、第 8 轮 LN-R025-03 VLAN 重连超时；均已在 v0.2.6 修复）；**B Docker BLOCKED**（测试机出口拒绝 `gcr.io`/`proxy.golang.org`，非产品失败）；**D/W NOT RUN**；v0.2.5 外部机仅收到 `tar.gz`，exe/`source.zip`/扩展 zip 校验 NOT RUN；v0.2.5 外部未整体全绿。**不得写成 v0.2.5 外部整体 PASS 或 v0.2.6 外部已通过** |
| **LN-R024-01** | 测试同步缺陷（v0.2.5 修复，`tests/`） | v0.2.6 继承未回退；v0.2.5 外部 A5 已 PASS；**因 A3.1 未全绿尚未正式关闭**。关闭条件：v0.2.6 外部 A5.1 QA06 `-count=200` 200 PASS + A3.5 QA06/QA04 `-race -count=10` 各 10/10 + A3.1 完整多轮全绿 |
| **LN-R023-01** | 测试夹具端口分配缺陷（v0.2.4 修复，`tests/`） | v0.2.6 继承 `qaTestPorts` 分配器与同步屏障，并把同类端口分配器移植到 `client/` 测试（LN-R025-01）；v0.2.5 外部 A5 QA04 300/500 PASS；**因 A3.1 未全绿尚未正式关闭**。关闭条件：v0.2.6 外部 A5.2 QA04 `-count=300`/`-count=500` 全 PASS、0 冲突/0 超时 + A3.1 全轮清洁 |
| **LN-R023-02** | 低风险产品边界（v0.2.4 记录，运行时未改） | **继承未修复**：Linux 上 `external_port` 落在 OS 临时端口范围时，所有者重连新建的 QUIC wildcard socket 可能抢占请求者回环监听端口（`address already in use`）；Windows 未复现。`tests/` 与 v0.2.6 的 `client/` 测试夹具已限定非临时 `[20000,29999]`，产品运行时未改。建议 `external_port` 避开临时范围；详见 [`faq.md`](faq.md) G4、[`security.md`](security.md) §7 第 14 条 |
| **LN-R022-01 / LN-R021-01 / LN-001 / LN-002 / LN-003** | 既有客户端/测试修复 | v0.2.6 未回退；`client/` 既有中继/重连语义未改（仅失败关闭分类与 VLAN 就绪顺序）；v0.2.3 外部关闭证据仅历史，v0.2.6 回归由本机范围与外部任务书覆盖 |
| **ImportInvite 既有恢复分支（backlog，非 v0.2.6 回归）** | 既有客户端缺陷（`client/manager_ops.go:917-944`） | **未修复，记为已知非阻断 backlog（建议 v0.2.7）**：同一网络 `StopNetwork` 后再用**同一枚仍有效邀请码** `ImportInvite` 可能等待恢复超时（既有身份恢复分支对值拷贝设置 `Enabled=true` 未写回）；不影响常规首次加入、`ConnectNetwork` 与自动重连。规避：恢复已有本地身份用 `network start --network ID`/重连；不要先 `StopNetwork` 再对同一有效邀请码 `ImportInvite`。详见 QA 报告 §14.8 |

### 1.3 版本字符串

| 组件 | v0.2.6 值 | 核对位置 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.2.6 (protocol v2)` | `cmd/gamelink-server/main.go` `defaultVersion="0.2.6"`；`deploy/Dockerfile ARG VERSION=0.2.6`；`.github/workflows/ci.yml --build-arg VERSION=0.2.6`；QA10 `version_metadata_v026` |
| `gamelink-client`（核心/CLI） | `2.0.6`、`gamelink/2`、ALPN `gamelink/2`；HELLO 客户端版本 `2.0.6` 并发送 `capabilities:["vlan"]` | `client.ClientVersion`；CLI 文本/JSON/`--help` banner `gamelink-client 2.0.6 — Game Link（鸽链）v0.2.6 ...`；`docs/client-v2-api.md` §21 |
| `GameLink.exe` | PE `FileVersion`/`ProductVersion=0.2.6`、固定 `0.2.6.0`；`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端` | `desktop/backend.go appVersion`、`wails.json productVersion`、`build/windows/info.json`、`frontend/package.json`/`package-lock.json`、`desktop/README.md` |
| 扩展 `virtual-lan` | `1.0.0`（不变）；helper `1.0.0`；服务 `GameLinkVlanHelper`；适配器 `GameLink VLAN`；独立 Release `ext-vlan-v1.0.0`；资产 `gamelink-ext-virtual-lan-1.0.0.zip` | `extensions/virtual-lan/extension.json`、`extensions/manifest.json`、`extensions/README.md`（均未改） |
| 协议/数据格式 | `ProtocolVersion=2`、`ALPN=gamelink/2`、`DatagramVersion=2`、`ConfigVersion=StateVersion=2`、`GLI2`、`GLFILE2`、`GLDPAPI2`、`state_file` 可选 `vlan` | QA09 `SecretStoreMagicSync`/`OldVersionIncompatible`、QA10 断言、`protocol.md` |

### 1.4 升级兼容性

- **v0.2.0/v0.2.1/v0.2.2/v0.2.3/v0.2.4/v0.2.5 → v0.2.6：兼容的保数据升级**。保留 v2 配置、证书/私钥、`state_file`（含可选 `vlan`）、客户端数据（`config.json`/`state.json`/`secrets.dat`/`desktop.json`）；无需重新 `init`、清空数据、轮换证书/建房密钥或重新分发仍有效的邀请码；沿用原证书则指纹不变。服务端与客户端一起替换到 `0.2.6`/`2.0.6`/`0.2.6`；Docker/systemd 单元与端口不变。
- **扩展无需重装/重发**：`virtual-lan 1.0.0` 清单/zip/签名/Release `ext-vlan-v1.0.0` 不变；`min_client_version/min_server_version=0.2.5`，`0.2.6` 兼容；已安装扩展继续可用；启用 VLAN 仍要求服务端与桌面均 ≥ `0.2.5`（`0.2.6` 均满足）。
- **回退警告**：回退到 v0.2.5 数据兼容但失去本版修复；回退到 v0.2.4 或更旧服务端会忽略并在下次保存时丢弃新状态中的 `vlan` 房间/租约——先停服务、备份 `state_file` 并接受该丢失。协议/旧端口映射/邀请/角色/锁/配额不受影响。
- **v0.1.x 仍不兼容**：必须备份归档旧数据 → 用 v0.2.6 全新 `init` → 清空旧客户端数据 → 重建网络与 `GLI2` 邀请码；详见 [`deploy-docker.md`](deploy-docker.md) 第 10.4 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.4 节与 [`release-v0.2.6.md`](release-v0.2.6.md) §1.3。
- **外部保数据升级实测**：v0.2.0→v0.2.3 B4/C-upgrade 与 v0.2.5 外部真实 v0.2.0 互通仅历史；v0.2.5→v0.2.6 实机升级（B4/C-upgrade 按条件）与 v0.2.6 外部复测**尚未执行（NOT RUN，见 §5 与复测任务书）**；本机自动化以状态加载/重启/恢复测试覆盖格式兼容。

## 2. 交付物清单

### 2.1 源码（版本库内；按 `git status` 范围概览；`t8` 已提交到 `main`，差异审查见 `final-acceptance-v0.2.6.md` §2）

- **CI/部署/入口**：`.github/workflows/ci.yml`（Docker `--build-arg VERSION=0.2.6`；Windows desktop job 未改，修复在测试代码）；`deploy/Dockerfile`（`ARG VERSION=0.2.6`）；`cmd/gamelink-server/main.go`、`main_test.go`（`0.2.6`）；`cmd/gamelink-client/main.go`、`main_test.go`（`2.0.6` 版本/帮助/JSON 断言，VLAN CLI 行为未改）。
- **服务端**：`server/conn.go`、`server/server.go`、`server/member.go`（失败响应帧等确认/宽限/重传、`; code=` reason 兜底、事件关闭保持 75ms 与无后缀）；`server/failframe_test.go`（新增，10 个顶层）；`server/harness_test.go`、`server/deploy_test.go`（夹具/版本断言同步）。
- **客户端核心**：`client/failframe.go`（新增，reason 兜底解析与分类）、`client/failframe_test.go`（新增）、`client/client.go`、`control.go`、`host.go`、`member.go`、`manager_ops.go`（失败关闭分类入口；`ClientVersion=2.0.6`）；`client/vlan_state.go`、`vlan_data.go`（`armVLANDataPlane`/`setVLANLease`）；测试：`client/testports_test.go`（新增）、`client/vlan_ready_regression_test.go`（新增）、`client/testenv_test.go`、`vlan_integration_test.go`、`vlan_lifecycle_integration_test.go`、`vlan_oldserver_test.go`、`vlan_test_helpers_test.go`、`vlan_unit_test.go`（夹具恢复生产默认、连接代次等待、UDP 语义正向重试、版本同步）。
- **桌面**：`desktop/integration_v2_test.go`（CI 绝对路径/清理修复）；版本元数据与文案：`desktop/backend.go`、`wails.json`、`build/windows/info.json`、`frontend/package.json`、`package-lock.json`、`frontend/src/api/mock/bridge.ts`、`seed.ts`、`api/types.ts`、`features/networks/ImportInviteModal.tsx`、`styles/{v2,extensions}.css`、`test/app.test.tsx`、`test/extensions.test.tsx`、`api/mock/bridge.test.ts`；Go 测试/注释：`desktop/ext_manager_test.go`、`tray_app_test.go`、`invite_sync_ln002_test.go`、`live_backend.go`；`desktop/README.md`（gui-dev 维护，docs-v026 未改）。未改依赖/协议/业务逻辑/DTO、`desktop/go.mod`/`go.sum`。
- **文档**：`docs/client-v2-api.md` §21（client-dev）；`docs/protocol.md` §4.5/§8.2 及顶部 v0.2.5→v0.2.6 注记（docs-dev，按 captain 授权）；`README.md`、`SECURITY.md`、`docs/{architecture,development,faq,security,deploy-docker,deploy-systemd,extensions-vlan-guide,release}.md` 与新增 `docs/release-v0.2.6.md`、`docs/server-retest-v0.2.6.md`、v0.2.5 三份归档注记（docs-dev）；`tests/QA-REPORT.md`/`QA-REPORT-v0.2.5.md`（qa，docs-v026 未改）。
- **测试/QA**：`tests/qa_v026_failframe_test.go`（新增 6 个 QA14）；`tests/qa_harness_test.go`（共享夹具恢复 75ms/1s + 零覆盖守卫 + 原始协议自报 2.0.6）；`tests/qa_general_test.go`、`qa_ln002_invite_sync_test.go`、`qa_repo_review_test.go`（`version_metadata_v026`、历史版本占位保留、归档白名单）、`doc.go`；`tests/QA-REPORT-v0.2.5.md`（新增逐字节归档）、`tests/QA-REPORT.md`（标题/指引 + §14）。

### 2.2 候选产物与校验值位置

| 产物 | 位置 | 大小（字节） | SHA-256（实测/期望） | 冻结/发布状态 |
|---|---|---|---|---|
| Windows 桌面客户端 | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe`（字节一致，mtime `2026-12-27 20:14:30 +08:00`） | **16,536,576**（约 15.77 MB） | `b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24` | `t5` 重建、独立 QA 与 `t8` 最终集成只读复核一致（PE `0.2.6`/`0.2.6.0`、`desktop/README.md` 一致）；**已冻结并作为主 Release `v0.2.6` 资产发布**；真实 CI 重建 artifact SHA `9c9dab0b…36401`（同大小/同版本、仅 61 字节构建元数据差异，发布采用本地冻结候选，已披露）；未启动 exe、未签名 |
| 官方扩展包（不变） | `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（不提交） | **1,998,714** | `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3` | v0.2.5 已由真实 GitHub Actions 构建/签名/上传独立 Release `ext-vlan-v1.0.0`；**v0.2.6 不重发**；复测包应附副本以完成 zip 核对 |
| 已签名清单（不变） | `extensions/manifest.json` | **819 B** | 文件 SHA-256 `54cdf96a3f5bae099d7ef58068fb6006f20a910f3fa5db5afc06ccaef3bfb8a3`；签名 `fb70f2c5…cca03`；生产公钥 `5badfdb4c935ba3ce9dab8a367248d816db691e796635cad44ef255d1931ddaa` | `VerifyOfficial` 通过；`version=1.0.0`、`min_client_version/min_server_version=0.2.5`；独立 Release 资产 `extensions-manifest.json` 819 B |
| 源码归档/`SHA256SUMS`/交接说明 | `dist/game-link-v0.2.6-source.tar.gz`、`.zip`、`dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.6.md` | **以实际文件与 `dist/SHA256SUMS` 为准（本文不内嵌归档哈希）** | 主清单三行：`GameLink.exe` + 两份源码归档；扩展 zip 属独立 Release、不列入主清单 | **尚未生成/冻结**：`t8` 已清理 `dist/` 旧 v0.2.5 归档/旧 `SHA256SUMS`/旧交接（保留新 exe 与 `dist/extensions/` 候选 zip，§3.3），v0.2.6 源码归档/新 `SHA256SUMS`/`RETEST-HANDOFF-v0.2.6.md` 由 captain 在最终提交生成并随之冻结、随主 Release `v0.2.6` 上传 |
| 最终验收报告 | [`docs/final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md)（已产出并追加 captain 发布注记） | 见报告 | — | `t8/release-v026` 产出：结论 **PASS（Windows 本机可执行范围 + 继承 WSL2/QA 证据 + 离线/本地发布物一致性）**；集成期修正新增回归测试夹具误报（仅 `server/failframe_test.go`）；GitHub CI/Release 已由 captain 实跑通过并回填；v0.2.6 外部独立 Linux 复测/真实 Wintun/UAC/双机/休眠/真实 exe 等仍 NOT RUN |
| Linux 复测交接 | [`docs/server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 与 `dist/RETEST-HANDOFF-v0.2.6.md`（最终版已随主 Release 上传） | — | 见交接说明 | 任务书已产出；captain 已生成最终 `RETEST-HANDOFF-v0.2.6.md` 并随主 Release `v0.2.6` 交付；扩展 zip 副本随复测包交付；外部报告 `retest-report-v0.2.6.md` 待交回 |

校验命令（Windows PowerShell，当前候选值）：

```powershell
Get-FileHash dist\GameLink.exe,dist\extensions\gamelink-ext-virtual-lan-1.0.0.zip -Algorithm SHA256
(Get-Item dist\GameLink.exe).Length; (Get-Item dist\extensions\gamelink-ext-virtual-lan-1.0.0.zip).Length
# exe 期望 b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24 / 16536576
# zip 期望 cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3 / 1998714
```

### 2.3 服务端/CLI 构建（仓库不随附预编译 Linux 二进制）

```bash
# Linux/macOS（Go 1.27.5）
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/gamelink-server ./cmd/gamelink-server
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version     # 期望 gamelink-server 0.2.6 (protocol v2)
./bin/gamelink-client version     # 期望 gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)
./bin/gamelink-client --help | grep -n 'vlan '   # v0.2.6 已含 vlan 子命令（LN-R025-04）
```

> Docker 镜像构建见 [`deploy-docker.md`](deploy-docker.md)（`ARG VERSION=0.2.6`）；systemd 安装见 [`deploy-systemd.md`](deploy-systemd.md)。桌面重建见 [`desktop/README.md`](../desktop/README.md)：`pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall`（重建后须同步大小/SHA-256 到当前文档；v0.2.6 扩展 zip 不重建）。

## 3. 构建、测试与运行命令

### 3.1 质量门与测试（Windows 开发机，仓库根）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File scripts/check.ps1                  # 根：gofmt / go vet / go test ./... / go build
pwsh -NoProfile -File desktop/scripts/check.ps1          # 桌面：tsc / vitest / vite build / Go gofmt+vet+test
cd desktop; pwsh -NoProfile -File ..\scripts\go.ps1 test ./... -count=1 -v; cd ..   # 无缓存；GOTMPDIR 清空模拟 CI 见 QA §14.5
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA02_ClientInvites$|^TestQA03_ClientFingerprintBindingChange$' -count=50 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA14_' -count=5 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client -run '^TestClientPortAllocator' -count=5 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client -run '^(TestVLANPersistenceServerRestartAndMemberReconnect|TestVLANActiveVisibilityNotAheadOfRelayReady)$' -count=10 -v
pwsh -NoProfile -File scripts/go.ps1 test ./server -run '^TestFailClose' -count=3 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA06_AdminAndHostLockRulesClient$' -count=200 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on
```

Linux/WSL2 真实 `-race`（完整命令与轮次见 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) §2 A3）：

```bash
CGO_ENABLED=1 go test -race -count=1 ./...        # A3.1 连续至少 5 轮（建议 8 轮），每轮 0 FAIL/0 DATA RACE/0 panic
CGO_ENABLED=1 go test -race ./tests -run '^TestQA14_' -count=10 -v
CGO_ENABLED=1 go test -race ./client -run '^TestVLANPersistenceServerRestartAndMemberReconnect$' -count=100 -v
CGO_ENABLED=1 go test -race ./server -count=1 -v
```

### 3.2 使用入口（详见用户/部署文档）

- 服务端升级：Docker/systemd 保留 v2 数据替换到 `0.2.6`（[`deploy-docker.md`](deploy-docker.md) §10.3、[`deploy-systemd.md`](deploy-systemd.md) §10.3、[`release-v0.2.6.md`](release-v0.2.6.md) §3.2）。
- 桌面/CLI：替换为校验通过的 `GameLink.exe` 0.2.6 与 CLI 2.0.6，保留 `%APPDATA%\GameLink`；扩展 `virtual-lan 1.0.0` 无需重装/更新。
- 扩展/VLAN 用户手册：[`extensions-vlan-guide.md`](extensions-vlan-guide.md)；真实环境人工步骤见 [`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)。
- CLI VLAN：`vlan capabilities|status|refresh|rooms|room|create|update|delete|join|leave|lease|stats|listen`，用法见 [`release-v0.2.6.md`](release-v0.2.6.md) §3.3、[`development.md`](development.md) §5.2 与 [`faq.md`](faq.md) E9。
- 扩展离线核对（不重签、不重发）：`pwsh -NoProfile -File scripts/go.ps1 run ./cmd/gamelink-extsign verify -in extensions/manifest.json -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json`。

### 3.3 已执行的验证证据（v0.2.6；来源 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14）

| 项目 | 结果（实跑） |
|---|---|
| 版本/部署/产物 | server `0.2.6`、client `2.0.6`、desktop `0.2.6`（PE `0.2.6`/固定 `0.2.6.0`）、Dockerfile/CI `ARG VERSION=0.2.6`、CLI banner v0.2.6；QA10 `version_metadata_v026` + `dockerfile`/`compose`/`systemd_unit`/`server_example_config_v2` PASS；`ProtocolVersion=2`/ALPN/`DatagramVersion=2`/`ConfigVersion=StateVersion=2`/GLFILE2/GLDPAPI2 严格断言未放宽；扩展清单 819 B / `54cdf96a…bfb8a3` 生产公钥验签 PASS、条目 `1.0.0`/`min 0.2.5`/`release_tag=ext-vlan-v1.0.0` 未改；候选 zip 1,998,714 B / `cdb3…ff2b3` 与清单一致、`VerifyVLANPackage` 篡改/截断/错误摘要/缺文件/路径穿越/额外文件/重复条目/符号链接/元数据不匹配全部拒绝 |
| 根/桌面质量门 | 根 `scripts/check.ps1` exit 0（gofmt/vet/go test/go build；client 18.624s、server 52.018s、tests 107.607s；日志 `qa-v026-t6/root-check-pre-report.log`）；桌面 `desktop/scripts/check.ps1` exit 0（tsc、vitest **8 文件/73 用例**、vite build `index-BJth67fc.js` 390.88kB/gzip119.26kB、`index-B8WyJglK.css` 98.30kB、Go gofmt/vet/test） |
| CI 桌面路径本地模拟 | Windows 显式清空 `GOTMPDIR`（`GOTMPDIR_set=False`），`TEMP`/`TMP` 为工作区内绝对目录；`desktop/` 无缓存 `go test ./... -count=1 -v` **exit 0，28 顶层 PASS/0 FAIL**（desktop 2.260s + shell 0.071s）；3 个真实 `gamelink-server 0.2.6` 子进程集成 PASS（FullFlow 1.41s、CloseReleaseAndRestart 0.24s、MemberInviteHistoryAtOnline 0.26s）；无 `gamelink-desktop-it-server-*` 残留。**真实 GitHub Actions 待 captain 实跑回填** |
| Windows 全量/压力 | `tests -count=2 -shuffle=on`：**exit 0；114 顶层 PASS/0 FAIL/0 SKIP**（`ok tests 216.308s`）；QA06 `-count=200` **200 PASS/0 FAIL**（`ok 51.903s`）；QA04 `-count=300` **300/300 PASS**（121.644s）、`-count=500` **500/500 PASS**（208.836s），两份日志 `PORT_CONFLICT`/`timed out waiting`/`udp echo timed out` 命中均 0 |
| 桌面 exe | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 相同：**16,536,576 B**、mtime `2026-12-27 20:14:30.837`、SHA-256 `b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`、PE `FileVersion`/`ProductVersion=0.2.6`、Raw `0.2.6.0`；内嵌 `旧版 GLI1 邀请码不兼容 v0.2.6`=1、`2.0.6`=1（`client.ClientVersion`）、`extension-update-badge`/`server-upgrade-notice` 等标记；`v0.2.4`=0、旧演示标记=0；`v0.2.5` 仅 3 处兼容下限提示（client 核心 1 + ExtensionsPage 2）；未签名、未启动 |
| LN-R025-01 独立复验 | `TestClientPortAllocator*`：Windows `-count=5` **35 PASS/0 FAIL**（0.968s）、WSL2 `-race -count=5` **35 PASS/0 race**（1.208s）；`TestMultiOwnerTCPAndUDP` Windows `-count=100` **100 PASS**（23.430s）、WSL2 `-race -count=100` **100 PASS/0 race**（31.347s）；Windows restart/VLAN 目标 `-count=10` 30 PASS；WSL2 `-race ./client -run VLAN -count=2` 54 PASS/0 race；WSL2 `-race ./tests -run '^TestPortAllocator' -count=10` 70 PASS/0 race；分配器审查（顶层作用域/统一集合/范围/bind 探测/耗尽/不长期占位/断言未弱化）通过 |
| LN-R025-02 独立复验 | `TestQA14_*`：Windows `-count=5` **30 PASS/0 FAIL**（22.819s）、WSL2 `-race -count=10` **60 PASS/0 FAIL/0 DATA RACE**（50s）；QA02/QA03 client：Windows `-count=50` **100 PASS/0 FAIL**（21.655s）、WSL2 `-race -count=50` **100 PASS/0 FAIL/0 race**（包内 29.685s）；既有 fail-close 用例 `-count=3`：Windows 18 PASS（47.032s）、WSL2 `-race` 18 PASS/0 race（52s）；`server -race` 含 `server/failframe_test.go` 105 PASS/0 race；夹具默认 75ms/1s + 公共路径零覆盖守卫；实测静默默认对端约 1.0004–1.0013s 后关且 reason 带 `; code=UNAUTHORIZED` |
| LN-R025-03 独立复验 | WSL2 `-race TestVLANPersistenceServerRestartAndMemberReconnect -count=100`：常规 20 vCPU **100 PASS/0 FAIL/0 DATA RACE**（53.279s）；4 核+16 干扰进程 **100 PASS/0 FAIL/0 DATA RACE**（95.366s）；`TestVLANActiveVisibilityNotAheadOfRelayReady -race -count=20` **20 PASS/0 race**（8.452s）；`client -race -run VLAN -count=2` 54 PASS/0 race；Windows restart/VLAN 目标 30 PASS |
| WSL2 全量真实 `-race` | 最终无 `.git` 快照：`go test -race ./tests/ -count=2 -shuffle=on -v -timeout 60m` **exit 0；112 顶层 PASS/0 FAIL/2 设计 SKIP；0 `WARNING: DATA RACE`/0 `panic:`**（`ok tests 120.240s`；每轮 56 顶层实跑；`TestQA09_SourceCopyWithoutGit` 在无 `.tools` 快照按设计跳过，其余含 QA14×6、QA09、QA10 `version_metadata_v026`、QA11 真实候选 zip/签名、LN-002 CLI 子进程执行）；`server -race -count=1` **105 PASS/0 FAIL/0 DATA RACE**（56.144s）；WSL 卫生扫描 PASS；全部 WSL 日志 `WARNING: DATA RACE`/`^panic:` 0 命中 |
| 无 `.git` 源码副本 | Windows 副本（从最终工作树可入库文件复制 **379** 个，无 `.git`/`dist`/`.tools`）完整 `go test ./tests/ -count=1 -v` **exit 0：56 顶层 PASS/0 FAIL/1 设计 SKIP**（`ok tests 47.176s`；唯一 SKIP 为 `TestQA09_SourceCopyWithoutGit` 缺工具链按设计跳过；QA11 真实候选 zip 因副本无 `dist` 按设计 log 跳过，合成恶意包拒绝检查全 PASS）；WSL 无 `.git` 快照承载全量/race |
| Linux 交叉（仅编译/静态） | Windows Go 1.27.5：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 下 `go build ./...`/`go vet ./...`/逐包 `go test -c` 全部 exit 0（15 个根模块包中 14 个生成 ELF 测试二进制；helper 无测试文件按设计不产）；`GOARCH=arm64` 下 build/vet exit 0；仅证明可构建 |
| QA 报告/归档 | `tests/QA-REPORT-v0.2.5.md` **254,793 B / SHA-256 `2725944b727e6f66e4e0375085cd79e46cda1ff625349a7366cbaa8ae44e3ae8`** 与归档前当前报告逐字节一致；当前 `tests/QA-REPORT.md` 287,997 B（标题/阅读指引 + §14，§0–§13 正文未改） |
| `t8` 最终快照复跑（最终树，串行；日志 `.tools/tmp/release-v026/`） | 根 `scripts/check.ps1` **exit 0**（`root-check-rerun1.log`；gofmt/vet/build 全绿，client 20.191s、server 55.438s、tests 115.785s）；桌面 `desktop/scripts/check.ps1` exit 0（tsc、vitest **8 文件/73 用例**、vite build；Go 包 ok）；**GOTMPDIR 清空桌面无缓存 `go test -count=1 ./... -v` 28 顶层 PASS/0 FAIL/0 SKIP**（`ok desktop 3.744s`、`shell 0.103s`；3 真实集成 FullFlow 2.48s、CloseReleaseAndRestart 0.38s、MemberInviteHistoryAtOnline 0.39s；残留 0）；修正夹具后 `tests -count=2 -shuffle=on -v` **114 顶层 PASS/0 FAIL/0 SKIP**（`ok tests 233.257s`）；`server -count=1` **102 顶层 PASS/0 FAIL**（`ok 51.204s`）；QA06 `-count=200` **200 PASS**（`ok 78.394s`）；QA04 `-count=300` exit 0（`ok 159.394s`）、`-count=500` **500 PASS/0 FAIL**（`ok 252.896s`），均 0 `PORT_CONFLICT`/0 超时；定向 client 分配器 35、tests 分配器 70、MultiOwner 100、VLAN 重连 20、QA14 30、QA02/03 client 100 全 PASS；Linux amd64/arm64 build/vet exit 0、amd64 14 个 ELF 测试二进制；无 `.git` 副本、文档自检与 QA09/10 结果见 §4.3 与 `final-acceptance-v0.2.6.md` §4.5/§4.6 |
| 新增回归测试夹具修正（`t8`，经 captain 授权；仅 `server/failframe_test.go`） | 集成期发现 `t3` 新增 `TestFailCloseTokenFallbackWhenFrameUndelivered` 的无差别 `armDrop(1)` 在 QUIC 先发 ACK-only 小包（24–26 B）时会误丢 ACK、失败帧（109–117 B）反而送达 → 约 **1.7%（5/300）误报**；产品行为正确，非产品缺陷/回归。修正为 `armDropLarge(n, 80)` 按长度阈值只丢失败帧数据报（CONNECTION_CLOSE 54–55 B 与 ACK-only 放行且不耗配额），并把同文件 8 处 `armDrop(2)` 同步收紧以保证失败帧真的丢失过；`FlushDelay=-1、FailCloseGrace=2ms` 意图、`droppedCount()>0`、错误码/关闭码断言保留并追加 trace。修正后 TokenFallback `-count=300 -v` **300 PASS/0 FAIL（600 子测试）**、`-run '^TestFailClose' -count=20 -v` **180 顶层 PASS/0 FAIL**；`server` 全量 102 PASS、`tests` 全量 114 顶层 PASS；`gofmt -l server` 空、`go vet ./server` exit 0。详见 `final-acceptance-v0.2.6.md` §4.3 |

### 3.4 QA 报告与证据位置

- 当前 QA 报告 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14（§0–§13 为 v0.2.5 及更早历史原文）；归档 `tests/QA-REPORT-v0.2.5.md`（254,793 B / `2725944b…e3ae8`）。
- 证据目录（均被忽略，不进入版本库或源码归档）：Windows `.tools/tmp/qa-v026-t6/`（`win-full-c2-shuffle.log`、`win-qa06-c200.log`、`win-qa04-c300.log`、`win-qa04-c500.log`、`win-qa0203-c50.log`、`win-failclose-c3.log`、`win-qa14-c5.log`、`win-client-*.log`、`desktop-gotmpdir-cleared.log`、`desktop-check.log`、`root-check-pre-report.log`、`linux-cross-*.log`、`post-report-qa09-10-11.log`、`wsl-*.sh` 等）；**`t8` 最终集成 `.tools/tmp/release-v026/`**（`root-check.log`、`root-check-rerun1.log`、`desktop-check.log`、`desktop-ci-sim.log`、`tests-full-c2-shuffle.log`、`tests-full-c2-shuffle-rerun.log`、`server-failframe-token-c300.log`、`server-failframe-token-fixed-c300.log`、`server-failclose-fixed-c20.log`、`server-full-c1.log`、`qa06-c200.log`、`qa04-c300.log`、`qa04-c500.log`、`client-*.log`、`tests-portallocator-c10.log`、`tests-qa14-c5.log`、`tests-qa0203-client-c50.log`、`server-network-delete-*.log`、`cross/`（仅日志；ELF 测试二进制在记录后清理）等；v0.2.5 基线对照导出 `baseline-head/`、误报诊断副本 `diag-server/`、无 `.git` 副本 `nogit-copy/` 等大副本在记录后已清理，日志保留）；`t4` 的 `.tools/tmp/qa-v026-t4/`；实现方 `.tools/tmp/gui-dev-v026-*`、`.tools/tmp/client-v026/`、`.tools/tmp/server-v026/`；WSL 侧位于仓库外的 QA 日志目录（`t6`、`t4`）与无 `.git` 快照（具体路径见 QA 报告 §14.7，均不入库、不随交付）；`t7` 自检 `.tools/tmp/docs-v026/`。

## 4. 发布审计核对记录

### 4.1 文档自检与归档（`t7/docs-v026`）

- **当前文档升版**：`README.md`（保持简洁：版本/修复摘要/文档入口/边界提示）、`SECURITY.md`、`docs/architecture.md`、`docs/development.md`（LN-R025-04 更正：CLI 2.0.5/2.0.6 已含 `vlan` 子命令与用法）、`docs/faq.md`（含 E9 更正）、`docs/security.md`、`docs/deploy-docker.md`、`docs/deploy-systemd.md`、`docs/extensions-vlan-guide.md`、`docs/release.md`（重写为 v0.2.6 候选清单）、`docs/protocol.md`（仅 §4.5/§8.2 reason 兜底说明与顶部注记，按 captain 授权）；新增 `docs/release-v0.2.6.md`、`docs/server-retest-v0.2.6.md`。
- **历史归档注记**：`docs/release-v0.2.5.md`、`docs/final-acceptance-v0.2.5.md`、`docs/server-retest-v0.2.5.md` 顶部新增 v0.2.6 历史注记并指向当前文档，**原文不重写**（其中“CLI 未新增 VLAN 子命令”等 v0.2.5 错误表述保留为历史原文，由注记说明以当前文档为准）；更早归档文档保持原有历史注记不变。`docs/extensions.md`、`docs/virtual-lan.md`、`docs/protocol-v2-notes.md`、`docs/client-v2-api.md`（client-dev 维护，已含 §21）、`desktop/README.md`、`extensions/README.md`、`extensions/virtual-lan/**` 未被 `t7` 修改。
- **未改范围**：`t7` 仅编辑 `README.md`、`SECURITY.md`、`docs/` 下文档；未改代码、测试、部署模板、工作流、脚本、桌面 README、产品/客户端 API、扩展/VLAN 技术契约、`tests/QA-REPORT*` 与发布产物。
- **脱敏**：新增/改写文档只含占位符、公开值（生产公钥/清单摘要/产物实测哈希）与合成示例；不写私钥真实路径/内容、不写本机绝对路径、不写真实建房密钥/邀请码/DPAPI 密文。`docs/protocol.md`/`docs/protocol-v2-notes.md` 既有合成已知答案向量为 QA09 精确放行的历史内容，未新增/改动。

### 4.2 文档自检与 QA09/QA10 复跑（`t7/docs-v026` 定稿时实跑）

> 以下结果在文档定稿后由 `t7` 实际运行并回填；脚本与日志位于被忽略的 `.tools/tmp/docs-v026/`，不进入版本库或源码归档。

- **Markdown 文档自检**（`.tools/tmp/docs-v026/selfcheck.py`，日志 `selfcheck.log`）：见下方“实跑回填”。
- **`TestQA09_RepositoryHygieneAndSecretScan` + `TestQA10_DeployStaticReview`（真实运行）**：命令 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA09_RepositoryHygieneAndSecretScan$|^TestQA10_DeployStaticReview$' -count=1 -v`；结果见下方“实跑回填”。
- **边界**：`t7` 只改根文档，未改代码/测试/部署/工作流/桌面 README/技术契约；QA09/QA10 只证明仓库卫生、敏感扫描与部署/版本静态一致性，不代表真实 GitHub Actions/Docker/systemd/Windows 驱动/在线 Release 已运行。

**实跑回填（t7，2026-12-27，Asia/Shanghai）**：

- **Markdown 文档自检**（`python -X utf8 .tools/tmp/docs-v026/selfcheck.py`，日志 `.tools/tmp/docs-v026/selfcheck.log`）：**exit 0**，扫描 `README.md`、`SECURITY.md` 与 `docs/*.md` 共 **42 个 Markdown**；代码围栏配对 **0 问题**、表格列数一致 **0 问题**、相对链接目标存在与页内锚点 **0 问题**、敏感模式扫描 **0 问题**（无本机绝对路径、真实格式 `glhost_` 密钥/邀请码/DPAPI 密文/私钥 PEM；新增/改写文档不写私钥真实路径/内容）。`docs/protocol.md` 与 `docs/protocol-v2-notes.md` 中 3 处既有合成已知答案向量为 QA09 精确放行的历史内容，未新增/改动。`docs/final-acceptance-v0.2.6.md` 尚未产出，文中一律以代码字面量引用，不制造失效链接。
- **`TestQA09_RepositoryHygieneAndSecretScan`（真实运行）**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA09_RepositoryHygieneAndSecretScan$|^TestQA10_DeployStaticReview$' -count=1 -v`（日志 `.tools/tmp/docs-v026/qa09-qa10.log`）→ **PASS**（`1.28s`，文档定稿后最终复跑）：`repo hygiene scan: candidates=381 textScanned=364 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=261`（全部为回环/RFC1918/RFC5737/文档示例/版本占位/多播/保留特殊地址/指定测试向量）。候选数相比 QA `t6` 的 379 增加 2 个 `t7` 新增 Markdown（`release-v0.2.6.md`、`server-retest-v0.2.6.md`）；原 v0.2.5 三份归档只在顶部追加注记，未放宽任何白名单/公网地址/GLFILE2/DPAPI/协议断言。
- **`TestQA10_DeployStaticReview`（真实运行）**：**PASS**（`0.02s`；包 `ok tests 1.388s`）；子测试 `dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v026` 全 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`（本机无 docker CLI，设计行为；Docker/systemd 0.2.6 实机仍为 NOT RUN）。
- **边界**：`t7` 只改根文档，未改代码/测试/部署/工作流/桌面 README/`client-v2-api.md`/扩展与 VLAN 技术契约/`tests/QA-REPORT*`；QA09/QA10 结果只证明仓库卫生、敏感扫描与部署/版本静态一致性，不代表真实 GitHub Actions/Docker/systemd/Windows 驱动/在线 Release 已运行。

### 4.3 `t8/release-v026` 最终集成与回填（已执行；结果回填如下）

- [x] **最终差异/安全审计**：相对基线 `e8b42d7` 全量 75 个文件（修改 65 + 新增 10，含本报告）按域审查，范围仅 CI/部署/入口版本元数据、server 失败关闭宽限与测试、client 端口分配器/失败帧兜底/VLAN 就绪与测试、desktop CI 路径/版本/文案/README、QA 夹具/报告/归档、文档回填。`pkg/**`、`extensions/**`（含 `extensions/manifest.json`）、`go.mod`/`go.sum`、`desktop/go.mod`/`go.sum`、`scripts/**`、`extension-release.yml`、compose 等零 diff；`git diff --check` exit 0；敏感/本机绝对路径扫描无新增命中（仅历史 QA 报告既有 WSL 说明与扫描器正则/合成向量，均既有白名单范围）；无真实私钥、凭据、Secret 入库。详见 `final-acceptance-v0.2.6.md` §2。
- [x] **最终快照复跑（Windows 可执行范围，串行）**：根 `scripts/check.ps1` **exit 0**（126s，无并发重负载）；`desktop/scripts/check.ps1` exit 0；GOTMPDIR 清空桌面无缓存 `go test -count=1 ./... -v` **28 PASS/0 FAIL**（3 真实集成 PASS，残留 0）；修正 `server/failframe_test.go` 丢包夹具误报后 `tests -count=2 -shuffle=on -v` **114 顶层 PASS/0 FAIL/0 SKIP**（`ok tests 233.257s`，含副本 `TestQA09_SourceCopyWithoutGit`）；`server -count=1` 102 PASS；QA06 200 PASS；QA04 300 exit 0 / 500 PASS（0 冲突/超时）；端口 35+70+100、VLAN 重连 20、QA14 30、QA02/03 client 100 全 PASS；Linux amd64/arm64 build/vet exit 0（仅编译）；无 `.git` 副本完整 tests 与最终文档自检/QA09/10 实际结果见 `final-acceptance-v0.2.6.md` §4.5/§4.6 与本文件 §4.3 上方证据表。WSL2 `-race` 证据继承自 `t6`/`t4`/`t3`/`t2` 并标注来源（非 `t8` 重跑）。日志集中在 `.tools/tmp/release-v026/`。
- [x] **`dist/` 清理（旧 v0.2.5 产物）**：删除 `dist/game-link-v0.2.5-source.tar.gz`（5,643,051 B）、`dist/game-link-v0.2.5-source.zip`（5,945,716 B）、旧 `dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.5.md`（15,350 B）；保留 `dist/GameLink.exe`（16,536,576 B / `b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`）与 `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（1,998,714 B / `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`），未删除 `dist/extensions/`。**v0.2.6 源码归档（顶层 `game-link-0.2.6/`，仅受控文件，无 `.git`/`.tools`/`dist`/`node_modules`/密钥/日志/产物）、新 `dist/SHA256SUMS`（三行主资产，扩展 zip 不列入）与 `dist/RETEST-HANDOFF-v0.2.6.md` 留 captain 在最终发布提交上生成并冻结**；归档自身哈希只写入校验文件/交接说明，不内嵌于文档。仓库根/`desktop/`/CI 模拟 TEMP 中 `gamelink-desktop-it-server-*` 残留 0。
- [x] **最终验收报告与文档回填**：已产出并提交 [`docs/final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md)（本机最终快照证据 + 继承 WSL2/QA 证据来源 + 离线/本地发布物一致性 + 集成期测试夹具修正 + NOT RUN 边界 + captain 冻结/发布清单）；已回填本文件、[`release-v0.2.6.md`](release-v0.2.6.md)、[`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)（链接）、[`development.md`](development.md)、[`README.md`](../README.md) 与 `tests/QA-REPORT.md` 末尾 §14.11 追加；最终文档定稿后复跑文档自检与 QA09/QA10 并记录（§4.3 上方/最终验收报告 §4.5）；`t8` 提交受控改动到 `main`，未 tag/push/写 Secret/触发 workflow/创建 Release。

#### 4.3.1 集成期新发现并修复：`server/failframe_test.go` 丢包夹具误报（仅测试代码）

- **发现与根因**：`t8` 首次串行全量乱序时唯一失败为 `TestQA09_SourceCopyWithoutGit`（副本内 `server` 包 `TestFailCloseTokenFallbackWhenFrameUndelivered/invite_invalid` 报 `failure frame unexpectedly delivered despite forced loss`）；单独复现 `-count=300` 为 **295 PASS/5 FAIL（约 1.7%）**。这是 `t3` 新增测试的无差别 `armDrop(1)` 假定首个出站数据报必为失败帧，而 QUIC 可能先单独发 ACK-only 小包（24–26 B）被误丢、真正的失败响应帧（109–117 B）随后送达；**该次产品返回的是权威 `INVITE_INVALID`/`DEVICE_BANNED` 错误码，产品行为正确，非产品缺陷/回归**。
- **修正（经 captain 授权，`t8` 直接做最小测试夹具修复）**：`dropOutboundPacketConn` 新增 `minDropLen`/`armDropLarge(n, minLen)`，仅丢弃长度 ≥80 B 的数据报（失败帧数据报实测 109–117 B；ACK-only 24–26 B 与 CONNECTION_CLOSE 54–55 B 放行且不消耗配额）；`TestFailCloseTokenFallbackWhenFrameUndelivered` 2 个子用例改用 `armDropLarge(1, failFrameDropMinLen)`；同文件 8 处 `armDrop(2)`（`TestFailCloseFailureFrameSurvivesPacketLoss` 全部子用例）改用 `armDropLarge(2, failFrameDropMinLen)` 以保证失败帧真的丢失过；`armBlackout`/`armEvery` 保持不变。断言、最短宽限意图、错误码/关闭码期望未弱化；产品代码与其其它测试零改动。
- **修正后实测**：TokenFallback `-count=300 -v` **300 PASS/0 FAIL（600 子测试）**（wall 22.9s，丢弃尺寸分布全为 109–117 B）；`TestFailClose* -count=20 -v` **180 顶层 PASS/0 FAIL**（wall 221.1s）；`server` 全量 `-count=1` **102 顶层 PASS/0 FAIL**；`tests -count=2 -shuffle=on -v` **114 顶层 PASS/0 FAIL**（含副本嵌套 `go test`）；`gofmt -l server` 空、`go vet ./server` exit 0。**边界**：`t6` 的 WSL2 `server -race` 105 PASS 为修正前文件；`t8` 未在 WSL2/外部 Linux 重跑修正后文件（Windows 原生无 `-race`），最终 Linux `-race` 与真实 GitHub runner 结果由 captain 触发 `ci.yml` 后回填；不预填通过。详见 `final-acceptance-v0.2.6.md` §4.3。

### 4.4 captain 发布阶段（已完成；CI run `52121835126` 四 job success、Release `v0.2.6` 已发布并在线核对）

- [x] 已推送 `main` 与 annotated `v0.2.6` 标签；已创建主 Release `v0.2.6` 上传 `GameLink.exe`、两份源码归档、`SHA256SUMS`、`RETEST-HANDOFF-v0.2.6.md`；在线下载核对资产 size/SHA-256 与 `dist/SHA256SUMS` 一致；归档由最终发布提交 `git archive` 生成，顶层 `game-link-0.2.6/`、受控文件完整、无密钥/日志/产物/本机路径。
- [x] **真实 GitHub Actions 全部 job 已实跑通过并回填**：`ci.yml` run **`52121835126`**（head `eefacc0`）结论 **success**——`ubuntu-latest` `Go checks, tests and builds (Linux)`、`Race detector (Linux)`（真实 `-race` 覆盖修正后的 `server/failframe_test.go`）、`Server container image build (no push)`（`--build-arg VERSION=0.2.6`）与 `windows-latest` `Windows desktop (test and single exe)`（**CI-01 真实回归：未设 `GOTMPDIR` 下 3 个真实集成通过、无残留；Wails 重建 artifact 16,536,576 B / PE 0.2.6 / SHA `9c9dab0b…36401`，与本地候选 `b3f507c2…b24e24` 仅 61 字节构建元数据差异，不替换发布资产**）全过。最终发布提交仅追加文档状态注记，其 CI 记录见 GitHub Actions。
- [x] 已在线核对独立 Release `ext-vlan-v1.0.0` 资产与已签 `extensions/manifest.json` 一致（zip 1,998,714 B/`cdb3…ff2b3`、清单 819 B/`54cdf96a…bfb8a3`、`min 0.2.5`）；v0.2.6 未重发扩展、未重签清单；扩展 zip 副本随复测包交付。
- [x] 已回填真实 CI 与 Release 结果到本文件/最终验收报告/发布说明/交接说明；外部 Linux 复测报告 `retest-report-v0.2.6.md` 与 Windows 人工清单仍待交回，交回前不宣称外部通过。

## 5. 未实跑边界（NOT RUN，不得写成已通过）

1. **真实 GitHub Actions 全部 job 与 GitHub Release `v0.2.6`**：**已由 captain 发布阶段实跑并核验通过**（`t8` 交付时未执行的 NOT RUN 已关闭）。`ci.yml` run **`52121835126`**（head `eefacc0`）四个 job 全 success：Linux Go checks/tests/build、Linux Race detector（真实 `-race` 覆盖修正后的文件）、Windows desktop（真实 runner `GOTMPDIR` 未设下桌面集成通过、Wails 重建并上传 artifact）、Docker image build（0.2.6）；主 Release `v0.2.6` 已发布并在线下载核对全部资产；独立 Release `ext-vlan-v1.0.0` 未变并已在线核对。CI 重建 exe artifact SHA `9c9dab0b…36401` 与本地冻结候选 `b3f507c2…b24e24` 同大小/版本但字节不同（仅 61 字节元数据差异），发布使用本地冻结候选并在最终验收报告披露。真实 Docker 容器运行/systemd 服务实机（区别于 CI 仅构建镜像）仍见下项。
2. **v0.2.6 外部独立 Linux/高配云主机/公网/WAN/NAT**：v0.2.6 的 A3.1 完整多轮 `-race`、LN-R025-01/02/03 定向压力、A4/A5、B/C 均**未由外部主机执行（NOT RUN）**；应得结论来自 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 交回的外部报告。WSL2 是同一开发机上的虚拟化 Linux（真实内核与 race detector），不能替代外部独立主机；**Windows 原生 `-race` 未执行**（工具链 `CGO_ENABLED=0`）。v0.2.5 外部结果（A1/A2/A4/A5/C PASS、A3.1 5/8、B BLOCKED、D/W NOT RUN）仅历史基线，不构成 v0.2.6 通过。
3. **Docker/systemd 0.2.6 实机**：本机无 `docker` CLI（QA10 记 `DOCKER-UNAVAILABLE`）与 systemd；未构建/运行 0.2.6 镜像、未验证容器健康检查/加固/卷持久化、未运行 0.2.6 systemd 服务、未做 v0.2.5→v0.2.6 保数据升级（B4/C-upgrade 按条件）；Linux 交叉仅证明可构建。v0.2.5 外部 C systemd PASS、B BLOCKED（出口受限）仅历史；v0.2.6 B 需可访问 `gcr.io`/模块代理或预加载镜像/缓存的主机。
4. **真实 Windows 内核/系统行为**：Wintun 0.14.1 驱动加载、`GameLink VLAN` 适配器/MTU/IPv4 生效、`GameLinkVlanHelper` 真实 SCM 安装/启动/停止/升级/卸载、UAC 弹窗/拒绝/取消、防火墙 `New-NetFirewallRule`/网络位置 Private 实际生效/清理、服务上下文管道 ACL 跨用户隔离、休眠/唤醒恢复、桌面崩溃清理/重连——**全部 NOT RUN**；仅 provider fake/命令生成/Windows 测试进程内真实命名管道与人工清单覆盖。扩展未改不降低该边界。
5. **真实双机**：两台 Windows 经中继的 IPv4 单播/子网广播/受限广播/mDNS(5353)/SSDP(1900)/实际游戏局域网发现、真实隔离与慢目标——**NOT RUN**（本机仅真实 server+client 进程内多实例覆盖协议/数据面）。
6. **真实桌面 exe / WebView2 / 人工 UI**：未启动 `dist/GameLink.exe`（0.2.6），未做真实窗口目视、托盘/关闭弹窗、扩展页/UAC 对话框/SmartScreen、真实 helper 与桌面端到端；exe 未签名；前端 vitest 8 文件 73 用例为 jsdom+Mock；真实集成测试为测试进程内构建/启动真实 server 子进程 + 真实 `client.Manager`，不是 exe GUI。
7. **外部生产私钥治理审计**：`EXT_VLAN_SIGNING_KEY` 与独立 Release 为 v0.2.5 历史已配置/已核验；v0.2.6 不重发扩展、不新增 Secret 操作；仓库分支保护/环境审批/外部泄露扫描/runner 日志脱敏的外部审计未另行执行（NOT RUN）；生产私钥内容未写入本文档/仓库/日志。
8. **最终冻结与发布**：**已完成**——`t8/release-v026` 最终集成、验收报告与文档回填已提交；captain 已复核、提交最终文档状态更新、创建 annotated `v0.2.6` 标签、生成并冻结 v0.2.6 源码归档/`dist/SHA256SUMS`/`dist/RETEST-HANDOFF-v0.2.6.md`、推送 `main`/标签、触发并核验 GitHub Actions `ci.yml` 四个 job 全 success、创建主 Release `v0.2.6` 上传完整主资产并下载核对哈希一致；扩展独立 Release 未变、已在线核对。
9. **`t8` 测试夹具修正后的 Linux `-race`/外部复测**：修正后的 `server/failframe_test.go` 已由真实 GitHub Actions `Race detector (Linux)`（run `52121835126`，`go test -race -count=1 ./...`）验证通过（0 DATA RACE）；WSL2/外部独立 Linux 的额外多轮 `-race` 与 v0.2.6 外部 A1–A5/B/C/D/W 仍需外部测试方按任务书执行并交回报告（NOT RUN），不预填通过。

## 6. 已知限制与缺陷状态

- **核心定位不变**：Game Link 不是 VPN/端到端加密；中继服务端可见明文中继内容（含 VLAN IPv4 覆盖层），只用于信任的自建/可信服务端。
- **虚拟局域网是可选 IPv4 私网 L3 覆盖（`virtual-lan 1.0.0` 未改）**：仅 Windows 官方扩展；仅同房间在线持租约者；无 IPv6/ARP/L2/DHCP/DNS/默认网关/出口/NAT/ICMP 代答；房间子网仅 RFC1918 `/16../29`；全局单房间；访客不可加入；每网络 ≤4 房间、每房间 ≤64 租约（含离线保留、无过期）；数据面 QUIC DATAGRAM 不可靠；默认入向限速见契约；`GameLinkVlanHelper` 自动启动 `LocalSystem`，停用保留服务与文件，卸载不可逆；helper/扩展包/exe 未做 Authenticode 代码签名（`wintun.dll` 为官方 Wintun 0.14.1 签名 `WireGuard LLC`）。
- **扩展边界**：仅从已签名官方清单指定的官方 GitHub Releases 在线下载，手动安装/更新/启用/停用/卸载，不后台自动更新/不降级、不支持离线第三方源/镜像；扩展签名不替代代码审计；exe 未签名可能触发 SmartScreen。
- **CI-01 / LN-R025-01 / LN-R025-02 / LN-R025-03**：已在本机/WSL2 独立 QA 范围与真实 GitHub Actions CI（`ci.yml` run `52121835126`，四 job 全过，含 Windows desktop CI-01 真实回归与 Linux `-race`）验证修复；v0.2.6 外部独立 Linux 复测（A3.1 多轮完整 `-race`、定向压力）仍是正式关闭 LN-R025-01/02/03、LN-R024-01、LN-R023-01 的外部依据（§4.3/§4.4、复测任务书）。
- **`server/failframe_test.go` 集成期夹具修正（v0.2.6 新增回归测试自身，`t8` 经授权修正；非产品缺陷/回归）**：原 `TestFailCloseTokenFallbackWhenFrameUndelivered` 的无差别 `armDrop(1/2)` 在 QUIC 先发 ACK-only 小包时误丢 ACK，约 1.7%（5/300）误报“失败帧意外送达”（实测该次产品已返回权威 `INVITE_INVALID`/`DEVICE_BANNED`）；已改为 `armDropLarge(n, 80)` 只丢失败帧数据报，修正后 300/300 与 `TestFailClose* -count=20` 180/180 PASS（§4.3.1）。该修正属测试代码，不改变任何产品行为；修正后文件的 Linux `-race` 由真实 CI/外部复测覆盖（§5 第 9 项）。
- **server 内部既有夹具 `FlushDelay=5ms` 的负载时序敏感性（既有测试问题，非 v0.2.6 回归，本版未改）**：`server/harness_test.go` 既有内部夹具对事件关闭仍用 5ms；`t8` 首次将根质量门与桌面 CI 模拟并发时触发一次 `TestTCPRelayReclamationOnMembershipAndNetwork/network_delete` → `relay_test.go:856: connection closed while waiting for event EVENT_NETWORK_DELETED`。受控对照（同一 12 进程 CPU 负载）：当前代码 49/50、`git archive HEAD` v0.2.5 基线 48/50（失败行相同）；单独 `-count=50` 50/50 PASS、无并发根 `scripts/check.ps1` exit 0。属 HEAD 同样存在的夹具时序敏感性，不影响生产默认 75ms 与 QA 共享夹具（已恢复生产默认）；建议 v0.2.7 将 server 内部夹具事件 `FlushDelay` 提到 75ms 或加事件确认屏障。若真实 CI 高负载 runner 偶发此既有失败，按既有夹具问题定位/重跑，不误判为 v0.2.6 产品回归。详见 `final-acceptance-v0.2.6.md` §5.2。
- **LN-R025-04**：当前文档更正在 v0.2.6 落地；v0.2.5 及更早归档原文保留为历史（包括错误表述），以顶部历史注记与当前文档为准。
- **LN-R024-01 / LN-R023-01**：本机/WSL2 范围通过；因 v0.2.5 外部 A3.1 未全绿尚未正式关闭，待 v0.2.6 外部完整 `-race` 多轮全绿（任务书 §2 A3.6）。
- **LN-R023-02**：低风险产品边界未修复（运行时未改）；`external_port` 避开临时端口范围；详见 [`faq.md`](faq.md) G4、[`security.md`](security.md) §7 第 14 条。
- **ImportInvite 既有恢复分支（backlog）**：见 §1.2、[`release-v0.2.6.md`](release-v0.2.6.md) §5.1 与 QA 报告 §14.8；非 v0.2.6 回归、未修复，建议后续版本处理；规避为用 `network start`/重连续接既有身份。
- 其余既有边界（指纹可伪造、邀请码持有即凭证、被移出指纹永久拉黑、服务端可见明文、无 2FA/多房主、单房主主体等）见 [`security.md`](security.md) §7、[`faq.md`](faq.md) 与 [`release-v0.2.6.md`](release-v0.2.6.md) §5.2。

## 7. 发布前检查表

| 项 | 状态 |
|---|---|
| 实现任务 `t1`–`t5` 完成并交付摘要 | ✅ 已完成（见 §1.1） |
| 独立 QA `t6`（版本/部署/资产、LN-R025-01/02/03 复验、CI 桌面模拟、全量/压力/WSL `-race`/无 `.git`/Linux 交叉、归档） | ✅ PASS（Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围；QA 报告 §14；无新阻断缺陷） |
| 文档 `t7`：当前文档升 `0.2.6`/`2.0.6`、CLI VLAN 更正、历史注记、发布说明/清单、复测任务书、自检、QA09/QA10 | ✅ 已交付（本文件；自检/QA 结果见 §4.2） |
| `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 一致、大小/SHA-256/PE 已记录 | ✅ 已冻结发布：16,536,576 B / `b3f507c2…b24e24` / PE `0.2.6`/`0.2.6.0`（未启动 exe、未签名；真实 CI 重建 artifact SHA `9c9dab0b…36401` 同大小/版本仅 61 字节元数据差异，已披露、不替换发布资产） |
| 扩展 `virtual-lan 1.0.0` 清单/zip/签名/Release 不变、离线验签与恶意包拒绝 | ✅ 清单 819 B / `54cdf96a…bfb8a3`、zip 1,998,714 B / `cdb3cd3d…ff2b3`；生产公钥验签/包校验 PASS；v0.2.6 不重发 `ext-vlan-v1.0.0`；复测包应附 zip 副本 |
| `t8/release-v026`：最终集成、差异/安全审计、最终复跑、`dist/` 旧 v0.2.5 产物清理、`final-acceptance-v0.2.6.md`、回填与提交 | ✅ 已交付（§4.3）：根/桌面质量门 exit 0、GOTMPDIR 清空桌面 28 PASS、tests 乱序 114 PASS、QA06 200、QA04 300/500、定向多轮、Linux 交叉、无 `.git` 副本、QA09/10/自检；`dist/` 旧归档/旧清单/旧交接已清理；经授权仅修正 `server/failframe_test.go` 丢包夹具误报（§4.3.1）；已提交 `main` 并经 captain 复核冻结发布 |
| `v0.2.6` 源码归档/`dist/SHA256SUMS`/`dist/RETEST-HANDOFF-v0.2.6.md` 生成与冻结 | ✅ captain 已在最终发布提交上生成并冻结，随主 Release `v0.2.6` 上传；在线下载校验通过（归档哈希只写入 `dist/SHA256SUMS` 与交接说明，不内嵌文档） |
| captain：推送、GitHub Actions 全部 job 实跑核验（含 Windows desktop CI-01）、annotated `v0.2.6`、主 Release `v0.2.6` 上传与回填 | ✅ 已完成：`main` 与 annotated `v0.2.6` 已推送；`ci.yml` run `52121835126` 四个 job 全 success；主 Release `v0.2.6` 已发布并在线下载核对全部资产（exe + 两份源码归档 + `SHA256SUMS` + `RETEST-HANDOFF-v0.2.6.md`）；扩展 Release `ext-vlan-v1.0.0` 未变并已在线核对 |
| 外部 Linux 复测报告 `retest-report-v0.2.6.md`（A1–A5、B、C、D、W；`server-retest-v0.2.6.md`） | ⏳ 待外部测试方交回；**LN-R025-01/02/03、LN-R024-01、LN-R023-01 关闭与 v0.2.6 放行外部依据待回填**；不宣称外部通过 |
| Windows 人工验证（Wintun/SCM/UAC/防火墙/双机发现/休眠、真实 exe/WebView2；M1–M8/桌面） | ⏳ NOT RUN，按人工清单执行并记录 |
| 真实 Docker/systemd 0.2.6、公网/WAN、Windows 原生 `-race`、v0.2.5→v0.2.6 实机升级 | ⏳ NOT RUN（如实披露；Docker 需出口/缓存） |
