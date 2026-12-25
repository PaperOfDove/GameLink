# Game Link（鸽链）发布清单与发布说明（v0.2.3）

> **当前版本**：`0.2.3`（客户端 UDP 重连恢复修复 + 测试稳定性强化；协议 `gamelink/2`；服务端 `0.2.3`、桌面 `0.2.3`、客户端核心/CLI `2.0.3`）　**发布日期**：2026-12-25（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是 v0.2.3 的发布清单与发布说明：列出补丁主题与修复、版本一致性与交付物范围、预构建 exe 校验值位置、构建/使用命令、已执行验证证据、**未实跑边界**、已知限制和发布检查表。简版发布与升级指南见 [`release-v0.2.3.md`](release-v0.2.3.md)；Linux 多轮 `-race`、Docker/systemd 实机与兼容升级复测任务书见 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)；独立 QA 复验见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §11（§0–§10 为 v0.2.2 及更早历史原文，v0.2.2 全文归档 [`tests/QA-REPORT-v0.2.2.md`](../tests/QA-REPORT-v0.2.2.md)）；最终集成验收报告见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)（`t6/release-v023` 已产出：结论 PASS（Windows 可执行范围 + 本机 WSL2 Linux 真实 `-race` 证据范围）；captain 已冻结发布）。使用、部署与安全细节以 [README](../README.md)、[`deploy-docker.md`](deploy-docker.md)、[`deploy-systemd.md`](deploy-systemd.md)、[`security.md`](security.md)、[`faq.md`](faq.md) 为准。文中所有地址、域名、密钥、指纹、邀请码均为占位符或合成数据。
>
> **历史版本**：v0.2.2 的简版发布说明、最终验收报告与复测任务书原文归档于 [`release-v0.2.2.md`](release-v0.2.2.md)、[`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)、[`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)（顶部均已加历史注记）；v0.2.1 对应文档归档于 [`release-v0.2.1.md`](release-v0.2.1.md)、[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)；v0.2.0 对应文档归档于 [`release-v0.2.0.md`](release-v0.2.0.md)、[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)；独立 QA 旧报告归档于 [`tests/QA-REPORT-v0.2.2.md`](../tests/QA-REPORT-v0.2.2.md)（143,779 字节，SHA-256 `1AF74788265662D460389739D080A77FA7DA228F5792300F65DEC6A83C371896`，与 v0.2.2 报告逐字节一致）、[`tests/QA-REPORT-v0.2.1.md`](../tests/QA-REPORT-v0.2.1.md)、[`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)、[`tests/QA-REPORT-v0.1.1.md`](../tests/QA-REPORT-v0.1.1.md)。v0.1.1/v0.1.0 历史见 [`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.0.md`](release-v0.1.0.md)、[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)、[`final-acceptance.md`](final-acceptance.md)、[`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)、[`server-test-agent-brief.md`](server-test-agent-brief.md)。这些历史文档中的版本号、哈希、验证结论与（v0.1.x 的）端口/邀请码/流程**不适用于 v0.2.3**。
>
> **发布状态（已由 captain 冻结）**：`t1`–`t5` 的客户端修复/测试强化/服务端审计/桌面重建/独立 QA/文档与 `t6/release-v023` 最终集成、最终快照复跑、`dist/` 清理与本报告回填均已完成。captain 已在最终发布提交上创建 annotated `v0.2.3` 标签，生成并冻结 `dist/game-link-v0.2.3-source.tar.gz`/`.zip`、新版 `dist/SHA256SUMS`（含 `GameLink.exe` 与两份归档三行实际 SHA-256）、`dist/RETEST-HANDOFF-v0.2.3.md`，以及 `dist/compat/game-link-v0.2.0-source.tar.gz` 与 `COMPAT-SHA256SUMS`（仅作 B4/C-upgrade 兼容测试输入，不进入 v0.2.3 发布校验清单）。归档自身哈希只写入随附校验文件/交接说明，不内嵌于会被归档的文档。真实外部独立/高配 Linux 多轮完整 `-race`、UDP 长稳、Docker/systemd 0.2.3 实机、v0.2.0/v0.2.1/v0.2.2→v0.2.3 保数据升级与公网/NAT、Windows 人工复核仍未执行（见 §5）；本发布状态不表示这些项目已通过。仓库未配置远端，推送与 GitHub Release 上传由维护者执行。

## 1. 发布摘要

### 1.1 补丁范围

v0.2.3 是 **v0.2.2 的客户端 UDP 重连恢复修复与测试稳定性强化版本**：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLFILE2` 测试回退、`GLDPAPI2` 生产密文、角色权限/数据平面/限额/安全模型与端口方案（Docker **8443/udp**、systemd **443/udp**）均未变化；不新增命令或 UI 功能。**服务端产品代码未改**（仅版本常量/注释/测试）；客户端运行时修复位于 `client/relay_session.go`（包内测试钩子与 `ClientVersion` 在 `member.go`/`client.go`）；其余为测试同步/稳定性强化、版本元数据与文档。

| 编号 | 类型 | 根因 | v0.2.3 处理 | 验证与边界 |
|---|---|---|---|---|
| **LN-R022-01** | **客户端运行时竞态修复**（`client/relay_session.go`）+ 测试同步强化 | 服务端在 `MEMBER_RESUME`/`NETWORK_OPEN` 绑定新连接后即可把隧道标 online、广播快照并把请求者的 DATAGRAM/入站 TCP 流转发到所有者新连接；而客户端新 `relayConn` 的 `nets`/`own` 映射要等认证响应 → `applySnapshot` → `syncNetwork` 才登记。旧 `handleDatagram` 在 `rn==nil` 时直接丢弃首个数据报，旧 `handleOwnerTCPStream` 以 `SERVICE_NOT_FOUND` 重置首个入站流——请求者一看到隧道 online 就发送时可能丢首包/首连 | `relayConn` 新增 `syncCh`、`signalSyncedLocked`（`syncNetwork` 完成登记时持锁关闭并替换）、`relayOwnerSyncWait=2s` 兜底与 `droppedNets`；`handleDatagram`/`handleOwnerTCPStream` 在视图未登记时短暂等待（登记即唤醒；`close`/`stopCh` 或 2s 上限后按原语义丢弃/重置）；`dropNetwork` 显式移除的网络由 `droppedNets` 立即丢弃、不阻塞其它网络。不改协议/API/schema/语义，不涉及认证、加密、权限或存储。`member.go` 仅在 `applySnapshot` 前调用包内测试钩子 `beforeRelaySync`（生产 `testHooks==nil`，无行为影响）。测试侧：`waitTunnelsReady` 要求同所有者全部指定隧道 `Enabled&&Online` 且在线无 `ListenErrors`（超时打印 state/rev/relay_errors/各隧道标志），`udpEchoThroughDiag` 失败附 attempts 与状态诊断（**6s/300ms/60ms 超时未放宽**）；`relay_integration_test.go`/`lifecycle_restart_test.go` 全部重启/离线后回显点补齐同步；新增 `client/relay_owner_ready_test.go` 确定性回归 `TestOwnerRelayDeliversDuringAuthSnapshotWindow`（测试钩子精确停在认证成功→快照应用之间）与 `server/udp_lifecycle_test.go` 4 个服务端 UDP 路由生命周期定向/并发压测。 | 负向对照（临时副本换回 v0.2.2 旧 `relay_session.go`，SHA-256 `d8f22be7…9227`）新回归**确定性 FAIL 4.21s**；修复后（`a2baa7ad…15fa`）Windows 非 `-race` `-count=100` **100/100**、WSL2 Linux 真实 `-race -count=100` **100/100**；`TestMultiOwnerTCPAndUDP` Windows 非 `-race` `-count=200` **200/200**、WSL2 `-race -count=100` **100/100**；client 全包 Windows `-count=5 -shuffle=on` **135/135**、WSL2 `-race -count=5 -shuffle=on` **135/135**；全部 WSL 日志 0 DATA RACE / 0 panic。**外部高配云主机/独立 Linux 的连续多轮完整 `-race`、UDP 长稳与公网/NAT 复测 NOT RUN，是最终外部关闭依据** |
| **测试稳定性审计**（独立 QA，仅 `tests/`） | 测试侧 | 8 处固定 sleep 用于等待正向异步事件；9 个长测试共享“测试起始时刻”的 10–15s deadline，在 `-race`/高负载下可与产品无关地超时假失败；1 处成员操作后立即读另一客户端快照 | 8 处同步用途 sleep 替换/删除为事件/真实流量/真实 RPC 屏障（`qa_locks_quota_test.go` 150ms→pt2 真实 TCP 回显后断言 pt1 仍未绕过；`qa_profile_tray_test.go` 200ms→a1 真实回显后断言 a2 仍锁；`qa_persistence_test.go` 700ms/500ms→新宿主接管/回显/映射撤销后断言旧房主仍 REPLACED、120ms/150ms→真实流/正向 RPC 屏障；`qa_relay_test.go` 2×150ms 删除并保留 1.3s `udpExpectNoReply`+后端命中计数）。新增 `qaOpCtx(t)`：9 个测试、7 个文件、110 处公开 API 操作改为每次操作新鲜计时（单次上限仍 10s）。`qa_locks_quota_test.go` 房主快照改 `qaWaitStatus` 带超时等待。新增 `tests/qa_v023_udp_recovery_test.go`：`TestQA05_V023MemberReconnectUDPRecovery`（房主 + Bob 玩家 UDP/TCP + Charlie 访客；Bob 3 轮真实 `Manager.Close`/同目录重开 + 一次服务端优雅重启，只以请求者 Charlie 快照就绪为同步点立即 UDP 回显 + 后续包 + TCP）。剩余固定 sleep 全部为跨秒时间戳构造、负向观察窗口或有界轮询/重试节拍；**未删除/弱化负向断言，未放大 UDP 回显超时** | WSL2 Linux `-race -count=50` **50/50**（250 次回显尝试中 249 次首包成功，1 次同轮第 2 次发送成功）；Windows 全量 `-count=2 -shuffle=on` 每次 PASS；`QA04 -count=100` 500 PASS、最终代码 `-count=50` 250 PASS、raw 接管 `-count=20 -shuffle=on` 20 PASS；详见 QA 报告 §11.2/§11.4 |

**继承自 v0.2.2 与 v0.2.1 的修复（包含在本版中，不再重复修复）：**

| 编号 | 类型 | 原修复（本版继承） | v0.2.3 复验/边界 |
|---|---|---|---|
| **LN-R021-01** | 测试同步（v0.2.2，不改产品运行时） | `client/lifecycle_restart_test.go` 在跨客户端 `LockTunnel` 前用 `waitForTunnelInSnapshot(host.mgr, …)` 轮询公开快照，直到含 `AliceLocked`（admin-owned/enabled/unlocked/Alice admin/`MyRole=host`），5s 超时 `t.Fatalf` 并打印诊断，10ms 仅采样间隔；`testenv_test.go` 两个快照等待助手与 `roles_invites_test.go`、`tray_test.go`、`tunnels_test.go`、`cluster.join`/`setRole` 同类同步 | 非测试 Go 源码在当时仅版本字符串/注释/帮助横幅；v0.2.3 的客户端修复保留了这些等待与后续断言。本机 WSL2 Linux `-race` 的 `TestServerRestartAndClientRestartRecovery -race -count=30 -shuffle=on`（在 `UDP\|Relay\|Restart` 组中）PASS、client 全包 `-race -count=5 -shuffle=on` 135/135 PASS；外部独立主机多轮完整 `-race` 由任务书 A3 覆盖 |
| **LN-001** | 测试/文档同步（v0.2.1） | 非 Windows 测试回退文件密钥存储实现为 `GLFILE2`（`secrets.json`，0600，后端 `file-test-fallback`，**仅测试回退**）；QA 断言/扫描正则/日志与文档统一并新增 `TestQA09_SecretStoreMagicSync` 静态防漂移；Windows 生产始终 `GLDPAPI2`/`secrets.dat` 未放宽 | v0.2.3 未改 `client/secret_*.go`；QA 静态核对 `GLFILE2` 与 Windows 运行期 DPAPI 严格断言 PASS（`secrets.dat` 真实 DPAPI 密文 ≥64 字节、无明文/`glhost_`/`GLI2-`、无 `secrets.json`）。**外部 Linux `GLFILE2` 运行分支（0600/魔数/日志）NOT RUN**，由任务书 A2/A3/A4 覆盖 |
| **LN-002** | 客户端产品修复（v0.2.1） | 初始 `INVITE_LIST` 在 `WaitReady`/上线前同步并应用（重试、事件代次保护、关闭分类、角色变化主动重拉）；`Status.Invites` 读取时按当前角色二次过滤；`RefreshNetwork` 不静默吞错；CLI `invite list` 主动同步刷新 | 客户端/CLI `2.0.3` 沿用同一修复；QA 回归：LN-002 进程内 + 真实一次性 CLI 子进程（`gamelink-client 2.0.3`）各 `-count=2 -shuffle=on` PASS、Windows 最终全量中再次 PASS；Linux 裸二进制一次性 CLI 由任务书 A4.4/A4.6 覆盖 |
| **LN-003** | 测试夹具竞态（v0.2.1） | QA04 重启测试 `restartWithClients` 确定性屏障（等所有重连客户端进入重连且旧在线态作废后才启动新服务端）与 `Revision` 严格递增断言；产品数据面未改 | QA04 `-run 'TestQA04_' -count=100` **500 PASS/0 FAIL**（222.344s）；最终代码 `-run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50` **250 PASS/0 FAIL**（93.577s）；最终 raw 接管 `-count=20 -shuffle=on` **20 PASS/0 FAIL**；外部 Linux `-count=20/50/200` 由任务书 A5 覆盖 |

### 1.2 组件版本字符串（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.3 版本标识 | 说明 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.2.3 (protocol v2)` | `cmd/gamelink-server/main.go` `defaultVersion="0.2.3"`，`-X main.version` 覆盖保留；`server/` 产品代码未改，新增 `server/udp_lifecycle_test.go`；`deploy/Dockerfile` 默认 `ARG VERSION=0.2.3`，`EXPOSE 8443/udp`、非 root、无 capability 语义未动；CI `docker` 作业 `--build-arg VERSION=0.2.3` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)` | `client.ClientVersion="2.0.3"`；`--json version` 报 `version=2.0.3`、`protocol=2`、`alpn=gamelink/2`；`--help` 首行 `gamelink-client 2.0.3 — Game Link（鸽链）v0.2.3 客户端核心命令行（gamelink/2）`；HELLO 上报协议 `2`、客户端版本 `2.0.3`；协议常量仍 `ProtocolVersion=2`/ALPN `gamelink/2`/`DatagramVersion=2` |
| `GameLink.exe` | PE `ProductVersion`/`FileVersion=0.2.3`，固定版本 `0.2.3.0`，`ProductName=Game Link（鸽链）`，`FileDescription=Game Link（鸽链）桌面客户端` | `desktop/wails.json` `productVersion=0.2.3`、`desktop/build/windows/info.json` 固定 `0.2.3.0`/`0804`/`0409` 均 `0.2.3`、`desktop/backend.go` `appVersion="0.2.3"`、前端 `package.json`/`package-lock.json` `0.2.3`；Wails v2.17.4 构建，未签名；经本地 `replace ../` 编入 client 2.0.3（含 LN-R022-01）源码并重建 |

### 1.3 升级兼容性

- **v0.2.0/v0.2.1/v0.2.2→v0.2.3 兼容（保数据补丁升级）**：服务端（Docker 镜像或 systemd 二进制）与所有客户端（`GameLink.exe`、CLI 2.0.3）一起替换到 0.2.3，**保留** v2 配置、证书/私钥、`state_file` 与客户端数据（`GLDPAPI2`/v2 不变；Linux 测试回退 `GLFILE2` 不变）。无需重新 `init`、清空数据、轮换证书/建房密钥或重新分发仍有效的邀请码；沿用原证书则指纹不变。Docker 默认仍 8443/udp、systemd 仍 443/udp。**客户端必须升级**：LN-R022-01 的修复在客户端核心并编入桌面 exe 与 CLI，仅升级服务端不获得该修复；服务端本身仅版本号变化，建议一并替换以保持版本一致。详见 [`release-v0.2.3.md`](release-v0.2.3.md) §2.1、[`deploy-docker.md`](deploy-docker.md) 第 10.3 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.3 节。**注意：上述为代码/格式审计结论；真实 Linux 上的 v0.2.0/v0.2.1/v0.2.2→v0.2.3 保数据升级路径尚未实跑，是任务书 B4（Docker）与 C-upgrade（systemd）的必测项。**
- **v0.1.x 不兼容（同 v0.2.0 起的要求）**：协议、邀请码、配置/状态与密钥容器自 v0.2.0 起已更换；旧 v1 数据/`GLI1`/旧密钥与证书不迁移，必须备份归档 → 用 v0.2.3 **全新 `init`** → 清空旧客户端数据 → 重新固定新指纹/建网/分发 `GLI2` 邀请码。详见 [`release-v0.2.3.md`](release-v0.2.3.md) §2.2、[README「从 v0.1.x 升级」](../README.md#从-v01x-升级到-v023不兼容全新初始化) 与历史 [`release-v0.2.0.md`](release-v0.2.0.md) 兼容矩阵。

## 2. 交付物清单

### 2.1 源码（版本库内）

- 根 Go 模块 `github.com/game-link/game-link`：
  - `client/relay_session.go`（LN-R022-01 运行时修复：`syncCh`/`signalSyncedLocked`/`relayOwnerSyncWait=2s`/`droppedNets`；`handleDatagram`/`handleOwnerTCPStream` 等待视图登记）、`client/member.go`（仅包内测试钩子 `beforeRelaySync`）、`client/client.go`（`ClientVersion="2.0.3"`、注释、包内 `testHooks` 字段扩展）；**协议/API/schema/权限/存储/加密零改动**；
  - `client/testenv_test.go`、`client/relay_integration_test.go`、`client/lifecycle_restart_test.go`（`waitTunnelsReady`、`udpEchoThroughDiag` 与全部重启/离线后回显点同步）、新增 `client/relay_owner_ready_test.go`（确定性回归 `TestOwnerRelayDeliversDuringAuthSnapshotWindow`）；
  - `cmd/gamelink-client/main.go`（帮助横幅/版本 `2.0.3`）、`cmd/gamelink-client/main_test.go`（版本/标题期望）；
  - `server/`：产品代码未改；`cmd/gamelink-server/main.go` 版本常量 `0.2.3` + `cmd/gamelink-server/main_test.go` 版本期望；新增 `server/udp_lifecycle_test.go`（4 个 UDP 路由生命周期定向/并发压测回归，审计结论：未发现导致 LN-R022-01 的服务端缺陷）；`server/deploy_test.go` 版本断言；`pkg/*` 零改动；
  - `deploy/Dockerfile`（默认 `ARG VERSION=0.2.3` + 版本注释；其余加固/多阶段/静态构建未动）、`.github/workflows/ci.yml`（docker 作业 `--build-arg VERSION=0.2.3`）；
  - `tests/`（QA `t4` 维护，非文档任务改动）：`qa_v023_udp_recovery_test.go`（新增）、`qa_harness_test.go`（`qaOpCtx(t)`、raw HELLO `2.0.3`）、`qa_repo_review_test.go`（`version_metadata_v023`、Dockerfile/CI `VERSION=0.2.3`、`allowedSpecialIPs += 0.2.3.0`、自扫描例外加 `QA-REPORT-v0.2.2.md`；`GLFILE2`/`GLDPAPI2` 未放宽）、`qa_general_test.go`（`ClientVersion=2.0.3`）、`qa_ln002_invite_sync_test.go`（版本期望 `2.0.3`）、`doc.go`（`tests/doc.go` 包说明/测试地图更新为 v0.2.3）、`qa_locks_quota_test.go`、`qa_profile_tray_test.go`、`qa_persistence_test.go`、`qa_relay_test.go`、`qa_fingerprint_test.go`、`qa_invites_test.go`、`qa_permissions_test.go`（测试稳定性审计，见 §1.1）；新增归档 `tests/QA-REPORT-v0.2.2.md`；`tests/QA-REPORT.md` 标题/指引升 v0.2.3 并追加 §11。
- 独立 module `desktop/`（`t3/desktop-v023`，16 个受控文件）：`desktop/README.md`、`backend.go`、`wails.json`、`build/windows/info.json`、`frontend/package.json`、`frontend/package-lock.json`（仅版本行）、`frontend/src/api/mock/bridge.test.ts`、`bridge.ts`、`seed.ts`、`frontend/src/api/types.ts`、`frontend/src/features/networks/ImportInviteModal.tsx`、`frontend/src/styles/v2.css`、`frontend/src/test/app.test.tsx`、`invite_sync_ln002_test.go`、`live_backend.go`、`tray_app_test.go`；版本字面量/元数据/文案与版本文案测试期望升至 `0.2.3`，经本地 `replace ../` 编入 client 2.0.3 重建 `GameLink.exe`；未改 `go.mod`/`go.sum`/依赖/协议/DTO/前端业务逻辑/Wails 绑定。`desktop/README.md` 由 gui-dev 更新（§1.9 记录 v0.2.3 产物/测试/边界），`t5` 未改桌面文件。
- 根文档（`t5/docs-v023` 交付，`t6/release-v023` 收尾回填）：[`README.md`](../README.md)、[`SECURITY.md`](../SECURITY.md)、[`docs/architecture.md`](architecture.md)、[`docs/development.md`](development.md)、[`docs/security.md`](security.md)、[`docs/faq.md`](faq.md)、[`docs/deploy-docker.md`](deploy-docker.md)、[`docs/deploy-systemd.md`](deploy-systemd.md)、本文件 [`docs/release.md`](release.md)（重写为 v0.2.3 发布候选清单）、新增 [`docs/release-v0.2.3.md`](release-v0.2.3.md)、新增 [`docs/server-retest-v0.2.3.md`](server-retest-v0.2.3.md)；历史归档 [`docs/release-v0.2.2.md`](release-v0.2.2.md)、[`docs/final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)、[`docs/server-retest-v0.2.2.md`](server-retest-v0.2.2.md) 顶部加历史注记并保留原文；[`docs/release-v0.2.1.md`](release-v0.2.1.md)、[`docs/final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`docs/server-retest-v0.2.1.md`](server-retest-v0.2.1.md)、[`docs/release-v0.2.0.md`](release-v0.2.0.md)、[`docs/final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`docs/server-retest-v0.2.0.md`](server-retest-v0.2.0.md) 及 v0.1.x 历史文档仅刷新顶部注记中的“当前版本/链接”，正文原文不动。**`docs/final-acceptance-v0.2.3.md` 由 `t6/release-v023` 新增**（见 §4.3）；`t6` 在 `t5` 基础上仅做文档收尾（本文件状态/§4.3/检查表、`README.md` 索引/目录树/验证摘要、`docs/development.md` 文档树/边界、`docs/release-v0.2.3.md` 状态/链接、`docs/server-retest-v0.2.3.md` 文末交付状态、`docs/final-acceptance-v0.2.2.md` 注记补本报告链接），并在 `README.md` 增加已归档 v0.2.1/v0.2.2 发布说明所引用的历史兼容锚点（`#从-v01x-升级到-v022不兼容全新初始化`），不改归档正文。
- 未由文档任务改动：`docs/protocol.md`（契约未变）、`docs/protocol-v2-notes.md`、`docs/client-v2-api.md`（client-dev 维护，已在 t1 新增 §18 记录 LN-R022-01 修复与复测命令）、`desktop/README.md`（gui-dev 维护）、`tests/QA-REPORT.md` 与 `tests/*.go`（QA 维护）、实现/部署文件、`dist/`（t3/captain/t6 维护）。历史归档与 `tests/QA-REPORT-v0.2.2.md` 等保留原文。

### 2.2 预构建 Windows 客户端（发布资产，不在 git 内）

| 项 | v0.2.3 值 |
|---|---|
| 发布候选 | `dist/GameLink.exe`（= `desktop/build/bin/GameLink.exe`，字节一致、同 mtime `2026-12-25 17:19:31 +08:00`）；`t3/desktop-v023` 用 `desktop/scripts/build.ps1` 重建并覆盖；`t4` 与 `t6` 只读复核一致（均未重建/未启动）；`t6` 复核 `go version -m`、PE 资源、签名与内嵌前端/原始字节版本提示（见 `final-acceptance-v0.2.3.md` §3.1） |
| 大小 / SHA-256（候选） | **15,796,736 字节 / 约 15.06 MB**；SHA-256 **`d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`** |
| 版本资源 | `FileVersion`/`ProductVersion=0.2.3`（固定 `0.2.3.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`；`desktop/wails.json`/`info.json`/`backend.go`/`package.json`/`package-lock.json` 均为 `0.2.3`；客户端核心 `2.0.3` 编入；未签名；`go version -m` 显示 Go 1.27.5、`github.com/game-link/game-link/desktop`、根模块 `replace => ../ (devel)`；内嵌前端含「不兼容 v0.2.3」、不含 0.2.2/演示标记 |
| 前端/测试证据 | `desktop/scripts/check.ps1` exit 0：`tsc --noEmit`、vitest **7 文件 67/67**、vite 生产构建（`index-CizvdTGN.js` 361.58 kB / gzip 112.13 kB，CSS 92.02 kB）、Go gofmt/vet/test；桌面无缓存 Go 测试 **22 顶层 PASS/0 FAIL**（`desktop` 9：6 单测 + 3 个真实集成测试 `TestDesktopIntegrationV2FullFlow`、`TestDesktopIntegrationV2CloseReleaseAndRestart`、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline`，集成自构建真实 `gamelink-server 0.2.3` 子进程 + `client.Manager 2.0.3`；`desktop/shell` 13；`Boot.About.Version=="0.2.3"`）；单文件内嵌前端与图标，无安装器/DLL/资源目录 |
| 校验值位置 | ① **最终权威**：`dist/SHA256SUMS`（含 `GameLink.exe` 与两份 v0.2.3 源码归档的实际 SHA-256，三行已逐一校验一致）；② 本节与 [`release-v0.2.3.md`](release-v0.2.3.md) §3、[`README.md`](../README.md)、[`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md) §3.1 的发布值；③ [`docs/development.md`](development.md) §6 与 `desktop/README.md` 记录同一值；④ 实际文件 `Get-FileHash`/`sha256sum`。`dist/compat/COMPAT-SHA256SUMS` 仅用于 v0.2.0 兼容测试归档，不属于 v0.2.3 发布校验清单 |
| 历史哈希（**不适用 v0.2.3**） | v0.2.2：15,794,176 字节 / `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`（PE `0.2.2`/`0.2.2.0`；**字节数与哈希均与 v0.2.3 不同**）；v0.2.1：15,794,176 字节 / `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`（PE `0.2.1`/`0.2.1.0`）；v0.2.0：15,782,400 字节 / `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`（PE `0.2.0`/`0.2.0.0`）；v0.1.1：15,242,752 字节 / `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`；v0.1.0：15,242,752 字节 / `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`。仅历史记录 |

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# v0.2.3 发布候选值：d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc
(Get-Item .\dist\GameLink.exe).Length
# v0.2.3 发布候选值：15796736
(Get-Item .\dist\GameLink.exe).VersionInfo | Format-List FileVersion,ProductVersion,ProductName,FileDescription
# 期望 FileVersion/ProductVersion=0.2.3；ProductName=Game Link（鸽链）；FileDescription=Game Link（鸽链）桌面客户端
```

> 若发布流程或维护者重新执行 `wails build`，产物未必逐字节可复现；以新实际产物与随附 `SHA256SUMS` 为准，并同步更新 `README.md`、`docs/development.md`、`docs/release-v0.2.3.md`、本文件与 `desktop/README.md`。**不要**将 v0.2.2 旧哈希（`c321aa3e…2e71b`）或 v0.2.1 旧哈希（`e2ba25a3…7434`）用于校验 v0.2.3 exe：v0.2.3 字节数（15,796,736）与哈希均已变化。

### 2.3 服务端、客户端 CLI 与容器镜像（从源码构建；仓库不随附预编译二进制）

```bash
# Linux/macOS：服务端（静态、去符号、去构建机路径）与客户端 CLI
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.3" -o bin/gamelink-server ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version     # 期望：gamelink-server 0.2.3 (protocol v2)
./bin/gamelink-client --version   # 期望：gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)
```

```powershell
# Windows：交叉编译 Linux/amd64 服务端与客户端 CLI（scripts/go.ps1 设置隔离工具链与缓存）
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.2.3" -o .tools/bin/gamelink-server-linux-amd64 ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client-linux-amd64 ./cmd/gamelink-client
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED
```

- **容器镜像**（Linux 实机未跑，仅静态审查与 CI 配置）：`docker build --build-arg VERSION=0.2.3 -f deploy/Dockerfile -t gamelink-server:0.2.3 .`（Dockerfile 默认 `ARG VERSION=0.2.3`，compose build 无需额外参数；模板仍默认 host 网络、只读根、非 root `65532:65532`、`cap_drop: [ALL]`、无 `cap_add`、`8443/udp`）；`docker run --rm gamelink-server:0.2.3 version` 期望 `gamelink-server 0.2.3 (protocol v2)`。`t2`/`t4` 未本地实跑 Docker/镜像（QA10 记录 `DOCKER-UNAVAILABLE`）；由 Linux 复测 B1–B3 确认，B4 另用随复测包附带的 v0.2.0 兼容输入构建 `gamelink-server:0.2.0-old`。
- CI：`.github/workflows/ci.yml` 的 `docker` 作业使用 `--build-arg VERSION=0.2.3`；本地仅 YAML/静态断言，未在 GitHub Actions 实跑。

### 2.4 源码归档、exe 附件、`SHA256SUMS` 与 v0.2.0 兼容测试输入（已由 captain 冻结）

- **v0.2.3 发布校验（以冻结后随附 `SHA256SUMS` 为准）**：冻结后 `dist/` 应含 v0.2.3 源码归档 `game-link-v0.2.3-source.tar.gz`（及可选 `.zip`，拟名，顶层目录与受控文件数以实际交付/冻结后归档清单为准）、`GameLink.exe`、新版 `SHA256SUMS`（至少含 exe 与 v0.2.3 源码归档的实际 SHA-256）与复测交接说明 `RETEST-HANDOFF-v0.2.3.md`。`GameLink.exe` 作为 Release 附件单独上传。**本文件与其它会被打进源码归档的文档不内嵌归档自身的 SHA-256**（避免自引用）：归档哈希只存在于随附 `SHA256SUMS` 与 Release 页面，Linux 测试方按复测任务书用 `sha256sum -c SHA256SUMS` 校验。源码归档由最终发布提交的 `git archive` 生成，不含 `.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、`dist/`、构建产物/缓存、真实配置/证书/密钥/状态/日志。`tests/QA-REPORT-v0.2.2.md`（新增归档）、更新后的 `tests/QA-REPORT.md` 与 `tests/qa_*.go`、`docs/release-v0.2.3.md`、`docs/server-retest-v0.2.3.md`、`docs/final-acceptance-v0.2.3.md`（t6 产出）及本批文档改动应纳入最终归档。
- **v0.2.0 兼容升级测试输入（不是 v0.2.3 发布附件）**：captain 已在 `dist/compat/` 生成 `game-link-v0.2.0-source.tar.gz`（由不可变 `v0.2.0` 标签归档）及对应 `COMPAT-SHA256SUMS`。它**只用于** [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) 的 **B4（Docker）与 C-upgrade（systemd）** 构建真实 v0.2.0 旧镜像/旧二进制（旧版应输出 `gamelink-server 0.2.0 (protocol v2)` / `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`），从而补测 v0.2.0→v0.2.3 保数据升级。**它不进入 `dist/SHA256SUMS` 的 v0.2.3 发布校验清单，不随 v0.2.3 源码归档分发，也不得与 v0.2.3 产物混列**；其校验值见 `dist/compat/COMPAT-SHA256SUMS` 与交接说明。若交接未附带该兼容输入，任务书 B4/C-upgrade 记 `BLOCKED`。
- **最终候选 `dist/` 实际状态（`t6` 清理并复核后）**：`dist/` **仅含** `GameLink.exe` —— `t3` 重建、`t4`/`t6` 只读复核的 v0.2.3 候选（15,796,736 字节 / `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc` / PE `0.2.3`/`0.2.3.0` / mtime `2026-12-25 17:19:31 +08:00`，与 `desktop/build/bin/GameLink.exe` 字节一致）。`t6` 已删除旧 v0.2.2 冻结产物 `game-link-v0.2.2-source.tar.gz`（4,653,896 字节 / `38b43b49…a69ba24d`）、`game-link-v0.2.2-source.zip`（4,858,030 字节 / `56e1c242…fff50e4`）、旧 `SHA256SUMS`（270 字节 / `126cf5a0…7ff85e25`，列出旧 exe `c321aa3e…` 与旧归档）、`RETEST-HANDOFF-v0.2.2.md`（9,005 字节 / `37d34a7a…738a840ae`）及旧 `compat/`（`COMPAT-SHA256SUMS` 97 字节 / `bb895cdf…91fa9c`、`game-link-v0.2.0-source.tar.gz` 4,379,343 字节 / `156462dc…3006b2c`）；完整清理记录见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md) §3.2。**当前 `dist/` 无 `compat/`、无 `SHA256SUMS`、无源码归档、无交接说明**；新文件全部由 captain 冻结时生成，旧哈希仅历史记录、**不得当作 v0.2.3 校验值**。

### 2.5 不进入发布包的内容

`.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、根 `bin/`、旧 exe、真实配置/证书/私钥/状态/`secrets.*`/日志、实际运行数据卷、编辑器/OS 缓存；`dist/` 本身被忽略（exe 作为 Release 附件单独上传，归档由 `git archive` 生成），`dist/compat/` 的 v0.2.0 兼容输入同理不属于 v0.2.3 源码归档。

## 3. 构建、测试与运行命令

### 3.1 从干净检出复现（Windows 开发机）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1   # 幂等；Go 1.27.5 到 .tools/go
pwsh -NoProfile -File scripts/check.ps1          # gofmt + vet + test + build；含 tests/
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on   # QA：37 个顶层测试两轮乱序
pwsh -NoProfile -File desktop/scripts/check.ps1  # 前端 typecheck/vitest/vite build + 桌面 Go
pwsh -NoProfile -File desktop/scripts/build.ps1  # 可选：重建单 exe（产物哈希未必逐字节一致）
```

Linux/macOS 或 CI 环境直接使用 Go 1.27.5 执行同名 `go build`/`go vet`/`go test ./...`；真实 `-race` 需 `CGO_ENABLED=1` 与 gcc（见任务书 A3）。

### 3.2 使用命令（详见对应文档）

- 部署与初始化：`gamelink-server init`（Docker 必须带 `--listen 0.0.0.0:8443`；systemd `--listen 0.0.0.0:443`）→ `run` / `healthcheck` / `version`；Docker 见 [`deploy-docker.md`](deploy-docker.md)，systemd 见 [`deploy-systemd.md`](deploy-systemd.md)。
- 客户端 CLI：`gamelink-client --version`、`gamelink-client --json version`、`gamelink-client --help`、`invite list --json` 等见 [`docs/development.md`](development.md) §5.3 与 [`faq.md`](faq.md) E9。
- 桌面端：运行 `dist/GameLink.exe`；从源码重建见 `desktop/scripts/build.ps1` 与 [`desktop/README.md`](../desktop/README.md)。

### 3.3 已执行的验证证据（v0.2.3；命令/耗时/日志详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §11.4）

**独立 QA 结论**：**PASS（Windows 本机可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围）**；未发现阻断/高/中等级缺陷。以下为 QA 报告 §11.4 记录的实跑结果（`scripts/go.ps1`/`go test` 等价）：

| 项目 | 命令要点 | 结果 |
|---|---|---|
| 根质量门 | `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**：gofmt、`go vet ./...`、`go test ./...`（client 5.628s、cmd/gamelink-client 1.022s、cmd/gamelink-server 0.669s、pkg/config 3.161s、server 25.333s、tests 79.028s 等）、`go build ./...` |
| 桌面质量门 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **exit 0**：tsc --noEmit；vitest **7 文件 67/67**；vite 生产构建 `index-CizvdTGN.js` 361.58 kB / gzip 112.13 kB；Go gofmt/vet/test（脚本 Go 步骤命中缓存，另跑无缓存） |
| 桌面无缓存 Go 集成 | `desktop/` 下 `go test ./... -count=1 -v` | **exit 0，22 PASS / 0 FAIL**：`desktop` 9 顶层（`TestDesktopIntegrationV2FullFlow` 1.90s、`TestDesktopIntegrationV2CloseReleaseAndRestart` 0.29s、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline` 0.27s + 6 单测）+ `desktop/shell` 13；集成自构建 `gamelink-server` 0.2.3 子进程 + `client.Manager` 2.0.3 |
| 客户端目标压力（Windows 原生，**非 `-race`**） | `go test ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=200 -v` | **200 PASS / 0 FAIL**（46.902s） |
| 客户端全包（Windows 原生，非 `-race`） | `go test ./client/ -count=5 -shuffle=on -v` | **135 PASS / 0 FAIL**（27 顶层×5，25.902s，seed `1798191459094713700`） |
| UDP/Relay/Restart（Windows 原生，非 `-race`） | `go test ./client/ -run 'UDP\|Relay\|Restart' -count=30 -shuffle=on -v` | **90 PASS / 0 FAIL**（`TestMultiOwnerTCPAndUDP`×30、`TestOwnerRelayDeliversDuringAuthSnapshotWindow`×30、`TestServerRestartAndClientRestartRecovery`×30，21.644s，seed `1798191459186734600`） |
| Owner-ready 确定性回归（Windows 原生，非 `-race`） | `go test ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100 -v` | **100 PASS / 0 FAIL**（15.822s） |
| 修复前负向对照（WSL2 Linux，临时无 `.git` 副本 `/root/qa-v023-negctl`，未改工作区） | 把 `client/relay_session.go` 换回 git `HEAD`/v0.2.2 blob 后 `go test ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=1 -v -timeout 90s` | **确定性 FAIL（exit 1，4.21s）**：`relay_owner_ready_test.go:154: early owner-side UDP datagram never reached the waiting relay path while snapshot sync was held` |
| **WSL2 Linux 真实 `-race`**（Ubuntu 24.04.5 LTS，Linux 6.18 系列内核（WSL2，microsoft-standard-WSL2）x86_64，20 vCPU，Go 1.27.5 linux/amd64，gcc 13.3.0，`CGO_ENABLED=1`；全新无 `.git` tar 副本 `/root/qa-v023-race`） | `go build ./...`；`go vet ./...`；`go test ./client/ -race -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v`；`-run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100`；`-run 'UDP\|Relay\|Restart' -count=30 -shuffle=on`；`go test ./client/ -race -count=5 -shuffle=on`；`go test ./tests/ -race -run '^TestQA05_V023MemberReconnectUDPRecovery$' -count=50`；`go test ./server/ ./pkg/... -race -count=1`；`go test ./cmd/... -race -count=1` | **全部 exit 0**：build/vet；MultiOwner **100/100**（30.672s）；owner-ready **100/100**（18.046s）；UDP\|Relay\|Restart **90/90**（24.503s，seed `1798191713080590694`）；client 全包 **135/135**（28.754s，seed `1798191738053708921`）；QA 新回归 **50/50**（22.414s）；server 30.821s、pkg/config 1.037s、invite 1.014s、protocol 1.082s、transport 1.069s、zbase32 1.011s、cmd/gamelink-client 2.018s、cmd/gamelink-server 1.560s 均 ok；**全部日志 0 DATA RACE / 0 panic**。**这是真实 Linux race detector 结果，但仍是本机 WSL2 虚拟化环境，不是外部独立主机** |
| 独立 QA 全量（最终 `tests`） | `go test ./tests/ -count=2 -shuffle=on -v` | **74 PASS / 0 FAIL**（37 顶层×2，133.144s，seed `1798191804187673800`）；含新增 `TestQA05_V023MemberReconnectUDPRecovery`×2、`TestQA09_SourceCopyWithoutGit`×2（36.14s/32.86s）、`TestQA09_RepositoryHygieneAndSecretScan`×2、`TestQA10_DeployStaticReview/version_metadata_v023`×2；Linux 上真实 `-race -count=50` 的新回归另见上 |
| QA04 压力 | `go test ./tests/ -run 'TestQA04_' -count=100 -v`（最后一处 raw 接管测试屏障改造前）；最终代码 `-run 'TestQA04_' -count=50 -v`；最终 `-run '^TestQA04_HostTakeoverAndOpenValidationServer$' -count=20 -shuffle=on` | **500 PASS / 0 FAIL**（222.344s）；最终 **250 PASS / 0 FAIL**（93.577s）；最终 raw 接管 **20 PASS / 0 FAIL**（4.416s，seed `1798191791777416400`） |
| LN-002 / QA09 / QA10 / SecretStoreMagicSync | `go test ./tests/ -run 'TestQA09_RepositoryHygieneAndSecretScan\|TestQA09_RuntimeArtifactsContainNoKeys\|TestQA09_SecretStoreMagicSync\|TestQA09_OldVersionIncompatible\|TestQA10_DeployStaticReview\|TestQA02_LN002' -count=2 -shuffle=on -v` | **14 PASS / 0 FAIL**（9.115s，seed `1798191709468677500`）：LN-002 进程内+真实一次性 CLI 子进程各 2 次 PASS（CLI version 2.0.3 gamelink/2）；QA09 卫生/敏感扫描（当时 `candidates=262 textScanned=248 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=35`；最终文档后的本次复跑见 §4.2）；SecretStoreMagicSync 核对 `GLFILE2` 与 Windows `GLDPAPI2`；QA10 全部子测试 PASS |
| 无 `.git` 源码副本完整 QA | QA 新建 `.tools/tmp/qa-023-nogit`（候选 262 文件副本，无 `.git`、无 `.tools` 可执行）后 `go build ./...` + `go test ./tests/ -count=1 -v` | **exit 0**：`go build ./...` 通过；完整 `./tests/` **36 PASS + 1 SKIP / 0 FAIL**（33.875s，唯一 SKIP 为副本内 `TestQA09_SourceCopyWithoutGit` 按设计跳过递归）；卫生扫描在缺 `.git` 时回退文件遍历仍 PASS |
| Linux 交叉（仅编译/静态，不执行） | Windows Go 1.27.5：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...`、`go vet ./...`、对 10 个根模块包 `go test -c`；`GOOS=linux GOARCH=arm64 go build ./...` | **全部 exit 0**：amd64 build/vet/test -c 10 包（client、cmd/gamelink-client、cmd/gamelink-server、pkg/config、pkg/invite、pkg/protocol、pkg/transport、pkg/zbase32、server、tests）；arm64 build 通过（仅编译，不等于 Linux 实机运行） |
| 运行时版本核对（QA 临时构建二进制） | `gamelink-server version` / `version --json`；`gamelink-client version` / `--json version` / `help` | `gamelink-server 0.2.3 (protocol v2)`；`gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`；JSON `{"alpn":"gamelink/2","name":"gamelink-client","protocol":2,"version":"2.0.3"}`；help 首行 `gamelink-client 2.0.3 — Game Link（鸽链）v0.2.3 客户端核心命令行（gamelink/2）` |
| 发布产物只读核对 | `Get-Item`/`Get-FileHash`/`VersionInfo`/`go version -m` 比对 `dist/GameLink.exe`、`desktop/build/bin/GameLink.exe` 与 `desktop/README.md` §1.9 | 两文件均 **15,796,736 字节 / 15.06 MB**、mtime **2026-12-25 17:19:31 +08:00**、SHA-256 `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`；PE `0.2.3`/`0.2.3.0`、ProductName/FileDescription/CompanyName/OriginalFilename/Comments 与 v0.2.2 口径一致；**未启动 exe** |

**`t6/release-v023` 最终快照实跑（Windows 原生，均非 `-race`；完整命令/日志/边界见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md) §4）**：根 `scripts/check.ps1` **exit 0**（墙钟 68.2s：gofmt/vet/test/build；`client 4.382s`、`server 23.139s`、`tests 63.304s` 等）；`desktop/scripts/check.ps1` **exit 0**（13.1s：tsc、vitest 7 文件 **67/67**、vite 生产构建 `index-CizvdTGN.js` 361.58 kB/gzip 112.13 kB、Go 质量门）；桌面无缓存 Go `go test ./... -count=1 -v` **exit 0，22 PASS / 0 FAIL**（`desktop` 9 含 3 个真实集成 + `desktop/shell` 13）；`tests -count=2 -shuffle=on` **exit 0，74 PASS / 0 FAIL / 0 SKIP**（37 顶层×2，seed `1798193828271589500`，`ok …/tests 126.936s`）；client 定向 `TestMultiOwnerTCPAndUDP`、`TestOwnerRelayDeliversDuringAuthSnapshotWindow`、`TestServerRestartAndClientRestartRecovery` 各 `-count=100` **300 PASS / 0 FAIL**（`ok …/client 53.598s`）；client 全包 `-count=5 -shuffle=on` **135 PASS / 0 FAIL**（seed `1798193799585900300`，21.003s）；`TestQA04_` 全组 `-count=100` **500 PASS / 0 FAIL**（169.900s）；`TestQA05_V023MemberReconnectUDPRecovery` 与 `TestQA05_MultiOwnerUDP` 各 `-count=20 -shuffle=on` **40 PASS / 0 FAIL**（seed `1798194147456842300`，93.059s）；临时构建实测 `gamelink-server 0.2.3 (protocol v2)`（`-X main.version=9.9.9` 覆盖生效）、`gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`；exe 只读复核一致（§2.2）；Linux 交叉 `GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 的 `build ./...`、`vet ./...`、10 包 `test -c` 与 `GOARCH=arm64 build ./...` 全 **exit 0**（仅编译，14.7s，产物已清理）；Windows `-race` 尝试 **exit 2**（无 gcc，`-race requires cgo`，如实记录），真实 `-race` 证据来自 QA 本机 WSL2（§3.3 上表）；最终文档后 QA09/QA10、文档自检与无 `.git` 副本结果见 §4.3 与 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md) §4.6。

### 3.4 交付与组件任务摘要

- `t1/client-udp-fix`：LN-R022-01 客户端定位/修复/测试强化、Client 2.0.3；改动 `client/relay_session.go`、`client/member.go`、`client/client.go`、`client/testenv_test.go`、`client/relay_integration_test.go`、`client/lifecycle_restart_test.go`、新增 `client/relay_owner_ready_test.go`、`cmd/gamelink-client/main.go`+`main_test.go`、`docs/client-v2-api.md`。
- `t2/server-udp-audit`：服务端多所有者 UDP 路由/flow 生命周期审计（未发现导致 LN-R022-01 的服务端缺陷，产品代码未改）；新增 `server/udp_lifecycle_test.go`；版本 `0.2.3`；Windows 全测/重复压力/vet/实际 `version`/Linux amd64+arm64 交叉构建通过；真实 `-race` 与 Linux/Docker 运行随后由 QA WSL2 `-race`（server/pkg/cmd ok）补充，Docker 仍未实跑。
- `t3/desktop-v023`：桌面 0.2.3 升版、质量门、无缓存真实集成与单 exe 重建（`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节一致）。
- `t4/qa-verify-023`：独立复验、测试稳定性审计与 QA 报告 §11（新增 `tests/qa_v023_udp_recovery_test.go`、归档 `tests/QA-REPORT-v0.2.2.md`）。
- `t5/docs-v023`：本文更新/归档/任务书与文档自检（§4.2）。
- `t6/release-v023`：最终集成、差异/运行时审计、最终快照复跑、`dist/` 清理、忽略临时残留清理、`docs/final-acceptance-v0.2.3.md` 与文档回填（**已完成**；提交信息 `release: Game Link 0.2.3 (LN-R022-01 client UDP reconnect fix, test stability audit, version metadata, desktop rebuild, docs, QA and final acceptance)`，最终 commit 见 `git log -1`）。

## 4. 发布审计核对记录

### 4.1 发布文件与历史归档

- `t5` 改动仅限：`README.md`、`SECURITY.md`、`docs/architecture.md`、`docs/development.md`、`docs/security.md`、`docs/faq.md`、`docs/deploy-docker.md`、`docs/deploy-systemd.md`、`docs/release.md`（重写），新增 `docs/release-v0.2.3.md`、`docs/server-retest-v0.2.3.md`，以及历史归档文档顶部注记：`docs/release-v0.2.2.md`、`docs/final-acceptance-v0.2.2.md`、`docs/server-retest-v0.2.2.md`、`docs/release-v0.2.1.md`、`docs/final-acceptance-v0.2.1.md`、`docs/server-retest-v0.2.1.md`、`docs/release-v0.2.0.md`、`docs/final-acceptance-v0.2.0.md`、`docs/server-retest-v0.2.0.md`、`docs/release-v0.1.1.md`、`docs/release-v0.1.1-checklist.md`、`docs/release-v0.1.0.md`、`docs/final-acceptance.md`、`docs/final-acceptance-v0.1.1.md`、`docs/server-retest-v0.1.1.md`、`docs/server-test-agent-brief.md`。未改任何代码/测试/部署/`desktop/README.md`/`client-v2-api.md`/`protocol.md`/`tests/QA-REPORT.md`/`dist/` 既有文件。
- 历史归档“正文原文不动、仅顶部注记更新/新增”原则沿用 v0.2.2 发布：v0.2.2 三份文档新增历史存档注记（v0.2.3 为当前，给出 `release-v0.2.3.md`/`release.md`/`server-retest-v0.2.3.md`/`QA-REPORT.md` §11 链接）；v0.2.1/v0.2.0/v0.1.x 文档刷新注记中的“当前版本/链接”；旧哈希（v0.2.2 exe `c321aa3e…2e71b` 等）仅在历史语境保留，不作为 v0.2.3 校验值。
- **冻结后的 `dist/` 实际状态**：`t6` 已清理旧 v0.2.2 归档/旧 `SHA256SUMS`/旧交接/旧 `compat/`；captain 已生成 `dist/game-link-v0.2.3-source.tar.gz`、`.zip`（265 个受控文件）、新版 `dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.3.md` 与 `dist/compat/{game-link-v0.2.0-source.tar.gz,COMPAT-SHA256SUMS}`，并在最终发布提交上创建 annotated 标签 `v0.2.3`。`dist/GameLink.exe` 为 v0.2.3 发布资产（15,796,736 字节 / `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc` / PE `0.2.3`/`0.2.3.0`，与 `desktop/build/bin/GameLink.exe` 字节一致）。

### 4.2 文档自检与 QA09/QA10 复跑（`t5` 定稿时）

> 本节由 `t5/docs-v023` 在文档定稿后实际运行并回填；若与 §3.3（QA 在其测试快照上的数值）略有差异，以本节为准反映“文档更新后”的候选集。

- **文档自检（`t5/docs-v023`，2026-12-25 定稿时实跑；只读检查，日志/脚本仅写被忽略的 `.tools/tmp/` 或未落盘）**：检查对象为本任务改动/新增的 27 个文档（`README.md`、`SECURITY.md`、8 个既有 docs 当前文档、`docs/release.md` 与新增 `docs/release-v0.2.3.md`、`docs/server-retest-v0.2.3.md`，以及 16 份历史文档的顶部注记）。结果：① **代码围栏**：27 个文件 ``` 标记全部成对（0 个不平衡）；② **表格**：本次编辑/新增的当前文档与新文档共 121 张表逐行按未转义 `|` 计数与表头列数一致（过程中修正了 `docs/release.md` §1.1 一处表格列数/表内代码管道符的转义问题；`docs/server-retest-v0.2.3.md` 表内模式管道符均写作 `\|`）；历史归档文档只改/加顶部注记、正文保持原文，其中 `docs/final-acceptance-v0.2.1.md`（3 处）与 `docs/final-acceptance-v0.2.0.md`（3 处）的归档正文表格存在既有未转义管道符（如 `TestLN002|TestCLIEndToEnd` 写在代码样式单元格内），属 v0.2.1/v0.2.0 冻结原文的内容，本次未改其正文；③ **链接**：相对路径链接全部可解析，唯一未落盘目标是 `docs/final-acceptance-v0.2.3.md`（由 `t6/release-v023` 产出，文档中已明确标注“待产出/待回填”，非死链疏忽）；4 处 `#` 锚点链接全部命中目标标题；④ **敏感/占位符**：无真实服务器/域名/公钥/邀请码/本机路径写入；版本号、exe SHA-256/大小/mtime、测试计数均取自 `t1`–`t4`/`t6` 交接与 QA 报告 §11，未编造；⑤ 初次 QA09 扫描发现 3 处文档把 WSL2 内核版本写作四点分形式被扫描器判为“非示例公网 IPv4”，已改为“Linux 6.18 系列内核（WSL2，microsoft-standard-WSL2）”后通过（未修改/放宽任何测试或扫描规则）。
- **QA09/QA10 复跑（文档定稿后；命令在仓库根，日志 `.tools/tmp/docs-v023-qa09-qa10-final.log`，被 `.gitignore` 忽略）**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA09_RepositoryHygieneAndSecretScan|TestQA09_RuntimeArtifactsContainNoKeys|TestQA09_SecretStoreMagicSync|TestQA09_OldVersionIncompatible|TestQA10_DeployStaticReview)$' -count=1 -v`→ **exit 0，`ok github.com/game-link/game-link/tests 0.679s`**（末次复跑实测；本轮文档修正后的几次复跑为 0.647s–0.686s，测试耗时随负载略变；最终日志 `docs-v023-qa09-qa10-final.log`）。逐项：`TestQA09_RepositoryHygieneAndSecretScan` PASS（末次 0.49s；`repo hygiene scan: candidates=264 textScanned=250 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=35 (all loopback/RFC1918/RFC5737/doc-example/version-placeholder)`——覆盖全部文档与源码，未放宽真实密钥/本机路径/公网 IPv4 检查；仅精确放行既有合成向量）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS（0.05s，Windows 运行分支：`backend=dpapi`/`secrets.dat`，server debug 日志 756 字节无密钥/载荷/指纹/PEM/DPAPI 标记，Windows `GLDPAPI2` 严格断言未放宽）；`TestQA09_SecretStoreMagicSync` PASS（`GLFILE2` 测试回退静态核对）；`TestQA09_OldVersionIncompatible` PASS（0.06s）；`TestQA10_DeployStaticReview` PASS（0.01s，子测试 `dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v023` 全部 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`——仅静态审查，真实 Docker/systemd 仍为外部复测项）。首次扫描仅因上述文档内核版本书写触发 3 条非产品告警，修正文档后复跑全绿；`tests/` 与产品/部署文件未因本任务改动。**该复跑只说明文档更新后的 QA09/QA10 与版本断言通过，不替代 `t6` 的最终全量快照复跑（§4.3）。**

### 4.3 `t6` 最终快照复跑与回填（已完成；captain 冻结待执行）

`t6/release-v023` 在 `t5` 文档定稿后的最终候选上完成实跑，完整差异审查、运行时逐项审计、版本/产物核对、`dist/` 清理记录、最终文档后的无 `.git` 副本/QA09/QA10/文档自检结果与 captain 冻结交接清单见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)；结论 **PASS（Windows 可执行范围 + 本机 WSL2 Linux 真实 `-race` 证据范围）**，captain 已完成本地发布冻结。关键实跑结果（Windows 原生均非 `-race`）：

- 根 `scripts/check.ps1` **exit 0**（墙钟 68.2s）；`desktop/scripts/check.ps1` **exit 0**（13.1s，tsc、vitest 7 文件 67/67、vite 生产构建、Go）；桌面无缓存 Go `go test ./... -count=1 -v` **exit 0，22 PASS / 0 FAIL**。
- `tests -count=2 -shuffle=on` **exit 0，74 PASS / 0 FAIL / 0 SKIP**（37 顶层×2，seed `1798193828271589500`，`ok …/tests 126.936s`）。
- client 定向 `TestMultiOwnerTCPAndUDP`、`TestOwnerRelayDeliversDuringAuthSnapshotWindow`、`TestServerRestartAndClientRestartRecovery` 各 `-count=100` **300 PASS / 0 FAIL**（`ok …/client 53.598s`）；client 全包 `-count=5 -shuffle=on` **135 PASS / 0 FAIL**（seed `1798193799585900300`，21.003s）。
- `TestQA04_` 全组 `-count=100` **500 PASS / 0 FAIL**（169.900s）；`TestQA05_V023MemberReconnectUDPRecovery` 与 `TestQA05_MultiOwnerUDP` 各 `-count=20 -shuffle=on` **40 PASS / 0 FAIL**（seed `1798194147456842300`，93.059s）。
- Linux 交叉（`GOOS=linux GOARCH=amd64 CGO_ENABLED=0`）`build ./...`、`vet ./...`、10 包 `test -c` 与 arm64 `build ./...` 全 **exit 0**（仅编译，14.7s，产物已清理）；Windows `-race` 尝试 **exit 2**（无 gcc，`-race requires cgo`），真实 `-race` 证据为 QA 在本机 WSL2 的实跑（§3.3；`client/relay_session.go` `a2baa7ad…15fa` 与 `tests/qa_v023_udp_recovery_test.go` `2385a990…` 哈希与当前一致），**外部多轮完整 `-race` 未执行**（§5）。
- `dist/` 旧 v0.2.2 归档/旧 `SHA256SUMS`/旧交接/旧 `compat/` 与 `.tools/tmp/` 临时二进制/副本已由 `t6` 删除；captain 已生成并冻结 v0.2.3 源码归档、新版 `SHA256SUMS`、`RETEST-HANDOFF-v0.2.3.md` 与 `dist/compat/` 的 v0.2.0 兼容输入（见 §2.4、§7 与最终验收报告 §3.2）。
- 最终文档后的 QA09/QA10、文档自检与无 `.git` 受控副本结果：QA09/QA10/SecretStoreMagicSync 定向 **exit 0**（墙钟约 2s，`ok …/tests` 约 0.6–0.7s，**5 PASS / 0 FAIL**：QA09 约 0.5s，`candidates=265 textScanned=251 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=35`；RuntimeArtifacts 约 0.05s；OldVersion 约 0.05s；QA10 0.01s 全子测试 PASS、`DOCKER-UNAVAILABLE` 仅静态；SecretStoreMagicSync 0.00s）；文档自检 **exit 0**（37 个 Markdown、34 个目标文档：链接 1004/锚点 33/表格 211 全过，围栏/敏感/占位/过期口径 0 违规；`selfcheck-result.json`）；无 `.git` 265 文件受控副本 `go build ./...` exit 0（1.3s）+ 完整 `tests` **exit 0，36 PASS + 1 SKIP / 0 FAIL**（墙钟 34.8s、`ok …/tests 33.990s`，唯一 SKIP 为防递归的 `TestQA09_SourceCopyWithoutGit`；副本 QA09 扫描 `candidates=265 textScanned=251 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=35`），副本已删除。日志 `t6-qa09-qa10-final.log`、`t6-docs-selfcheck.log`、`t6-nogit-*.log`（忽略目录 `.tools/tmp/release-v023/`）。

## 5. 未实跑边界（如实披露，不宣称通过）

1. **外部高配云主机/独立 Linux 主机连续多轮完整 `-race`（最高优先，LN-R022-01 最终外部关闭依据）**：`CGO_ENABLED=1 go test -race -count=1 ./...` **连续至少 5 轮（建议更多）**全部 exit 0、0 DATA RACE、0 FAIL；`go test -race ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v`；`TestOwnerRelayDeliversDuringAuthSnapshotWindow -race` 与 `TestServerRestartAndClientRestartRecovery -race` 多轮（建议 `-count=50`）；同步审计 3 测试 `-race -count=20`；client 全包 `-race -count=3 -shuffle=on`；QA04 `-race` 可选；UDP `-race` 长稳浸泡。**NOT RUN（外部）**。本机 WSL2 已完成上列定向矩阵且 0 DATA RACE（§3.3），但仍是同一开发机上的虚拟化 Linux，不能替代外部独立主机；此前完整 `-race` 下曾偶发 UDP 回显超时，**最终关闭以本轮外部连续全绿为准**，报告交回前不得写成已由外部实测关闭。设备建议：4 vCPU Ubuntu 虚拟机可用于功能/复现；最终稳定性门禁推荐空载、资源更充足的专用云主机/runner（如 8 vCPU/8 GB 或同等规格），避免并行其它负载；VM 并非根因，资源更充足只是减少噪声，仍需代码/测试的确定性。
2. **外部 Linux 上的 `GLFILE2`/`file-test-fallback` 运行分支与 Unix 属主保留测试**：`secrets.json` 0600、`GLFILE2` 魔数断言/日志、`server/init_owner_unix_test.go`（root 与普通用户）、外部 Linux 全量 `tests` 多轮与 `tests -race` —— **NOT RUN（外部）**；WSL2 未跑全量 `tests -race`。由任务书 A2/A3/A5 覆盖。
3. **真实 Linux Docker 8443/udp（v0.2.3）**：`docker build`/镜像版本、compose 非 root `65532` + host 网络 + 只读根 + 无 capability、`init --listen 0.0.0.0:8443`、`healthy`、`ss -lunp` 仅 UDP 8443、`state_file` v2 落盘/重启恢复、CLI 握手/建房/角色/邀请冒烟、Docker 上 LN-002 一次性 CLI。本机无 Docker CLI（QA10 记录 `DOCKER-UNAVAILABLE`），仅静态审查通过；外部由任务书 B1–B3 覆盖。
4. **真实 Linux systemd 443/udp（v0.2.3）**：非 root `gamelink` + `CAP_NET_BIND_SERVICE`、`ProtectSystem=strict`/`StateDirectory`/`ReadWritePaths`、`healthcheck`、SIGTERM 优雅停机/重启恢复、CLI 冒烟。本机无 systemd；外部由任务书 C1–C3 覆盖。
5. **v0.2.0/v0.2.1/v0.2.2→v0.2.3 保数据升级（B4 Docker / C-upgrade systemd）**：用冻结后随复测包附带的 `game-link-v0.2.0-source.tar.gz`（不可变 `v0.2.0` 标签）构建真实 v0.2.0 旧镜像/二进制，`init` 并创建网络/成员/角色/邀请/隧道后保留卷/配置/证书/私钥/`state.json` 替换为 v0.2.3（不重新 `init`），核对版本 `0.2.3`、端口、原数据、旧有效邀请码仍可导入、状态 v2、无数据丢失。**NOT RUN**。若已有 v0.2.2/v0.2.1 实机环境，可直接做替换作为补充，但不能替代 B4/C-upgrade。
6. **真实 Windows 桌面交互（v0.2.3 exe）**：未启动 release exe；WebView2 渲染/交互、通知区图标/真实点击/右键动态菜单、关闭询问弹窗、最小化到托盘、OS 关机/注销、SmartScreen/签名/杀软、真实多所有者 UDP 重连人工联机均未实跑。由任务书阶段 W 与 `desktop/README.md` 第 7 节人工复核。
7. **真实硬件设备指纹与 DPAPI 跨环境**：真实 `MachineGuid`+SMBIOS UUID/卷序列号读取、换硬件/重装后变化、跨用户/跨机器密文不可解 —— 自动化只用合成指纹。
8. **公网/WAN、跨 NAT、真实多台设备、丢包/路径 MTU 与 UDP 长稳浸泡**：自动化端到端均在回环/本机 WSL2；推荐真实云测试机 + 第二台外网主机按任务书阶段 D 验证；不具备条件如实 `NOT RUN`。
9. **GitHub Actions 实际运行、`wails build` 可复现性、代码签名、第三方依赖/供应链审计**：工作流仅本地 YAML/静态检查；重建 exe 未必逐字节复现；exe 未签名；不做供应链审计。
10. **发布冻结动作（captain）**：已完成本地冻结——annotated `v0.2.3` 标签、`game-link-v0.2.3-source.tar.gz`/`.zip`、新版 `dist/SHA256SUMS`、`RETEST-HANDOFF-v0.2.3.md`、`dist/compat/game-link-v0.2.0-source.tar.gz` 与 `COMPAT-SHA256SUMS` 均已生成；归档自身哈希只写入校验文件/交接说明。仓库未配置远端，推送与 GitHub Release 上传由维护者执行。

## 6. 已知限制与缺陷状态

- **缺陷状态**：LN-001（v0.2.1，测试/文档同步）已修复并继承；LN-002（v0.2.1，客户端邀请列表初始同步）已修复并继承；LN-003（v0.2.1，QA04 夹具竞态）已修复并继承；LN-R021-01（v0.2.2，测试同步）已修复并继承；**LN-R022-01（v0.2.3，客户端 UDP/TCP 重连恢复）已修复**（真实运行时竞态修复 + 测试同步强化；负向对照确定性失败、Windows 压力与 WSL2 Linux `-race` 矩阵通过）。**外部高配云主机/独立 Linux 多轮完整 `-race`、UDP 长稳与公网/NAT 结果待任务书 A3/D 交回后最终判定**；未发现需阻断本版的其他缺陷。v0.2.3 QA 观察（低风险、非阻断）：异常服务端对从未进入快照的未知网络投递可使该所有者连接其它网络的数据报读循环最多等待 `relayOwnerSyncWait=2s`；合法服务端不触发，显式 `dropNetwork` 立即丢弃，入站 TCP 为独立 goroutine。
- **协议/安全/数据模型限制**：服务端可见明文中继内容（不是端到端加密/VPN）；设备指纹是客户端自算哈希，可伪造/复制；单房主主体、无 2FA/多房主/加入审批/按成员或服务的 ACL；邀请码持有即凭证但仅访客、过期不撤销既有成员；网络内所有已绑定成员都可访问非自有在线隧道；管理员不是第二房主。纯内存模式重启丢失全部状态；`state_file`/`secrets.dat` 丢失不可从服务端恢复。UDP 分片丢一片整条丢弃；仅 IPv4 回环映射；图形客户端仅 Windows 且未签名；Docker 默认 8443/udp、systemd 默认 443/udp；v0.2.x（当前 v0.2.3）与 v0.1.x 不兼容、不迁移。
- **验证边界摘要**：开发机为 Windows；真实 Linux `-race` 证据来自本机 WSL2（20 vCPU）；外部独立主机多轮完整 `-race`、Docker/systemd 实机与保数据升级、公网/NAT、真实桌面人工复核均未执行，**不得写成已通过**。

## 7. 发布前检查表

**已完成（`t1`–`t6`）**：

- [x] LN-R022-01 客户端运行时修复与测试同步强化（`client/`、`cmd/gamelink-client/`，Client 2.0.3）；确定性回归与负向对照；服务端审计（无产品缺陷，仅版本与新增测试）。
- [x] 独立 QA 审计测试稳定性、复验版本/部署断言与运行时版本、只读核对 exe 候选（PASS：Windows 本机 + 本机 WSL2 Linux 真实 `-race`；未实跑边界如实列明）。
- [x] 桌面 0.2.3 元数据/文案/测试期望升级、质量门与无缓存真实集成、重建单 exe（`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 一致）。
- [x] 文档：README、SECURITY、architecture、development、security、faq、deploy-docker、deploy-systemd 升至 v0.2.3/2.0.3；历史归档注记；新增 `release-v0.2.3.md`；本文重写为候选清单；新增 `server-retest-v0.2.3.md`（A1/A2/A3 多轮完整 `-race`/定向压力/属主、A4/A5、B/C/D/W、报告格式）。
- [x] 文档自检与 QA09/QA10 复跑（见 §4.2）。
- [x] 未改代码/测试/部署/`desktop/README.md`/`client-v2-api.md`/`protocol.md`/`tests/QA-REPORT.md`/`dist/` 既有文件。
- [x] `t6` 最终集成：差异与运行时逐项审计；`dist/` 清理（删除旧 v0.2.2 归档/旧 `SHA256SUMS`/旧 `RETEST-HANDOFF-v0.2.2.md`/旧 `compat/`，仅保留 `GameLink.exe` 候选）；忽略临时残留清理；最终快照复跑（根/桌面质量门、桌面无缓存 Go、`tests -count=2 -shuffle=on`、client 三用例各 `-count=100`、client 全包 `-count=5 -shuffle=on`、QA04 `-count=100`、QA UDP 回归、Linux 交叉、`-race` 边界尝试）；最终文档后无 `.git` 副本、QA09/QA10、文档自检；新增 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md) 并回填本文 §4.3、索引与状态（见 §4.3 与最终验收报告）。

**待执行（外部测试方与维护者）**：

- [x] captain 最终冻结（2026-12-25 已完成）：annotated `v0.2.3` 标签；`git archive` 生成 `game-link-v0.2.3-source.tar.gz`/`.zip`（265 个受控文件，不含 `.git/`、`.tools/`、`.agent-teams/`、`dist/`、凭据/状态/日志）；新版 `dist/SHA256SUMS`（覆盖 `GameLink.exe` `d08f2316…a5c9fc` 与 v0.2.3 源码归档实际哈希，三行校验一致）；`RETEST-HANDOFF-v0.2.3.md`；`dist/compat/game-link-v0.2.0-source.tar.gz` 与 `dist/compat/COMPAT-SHA256SUMS`（仅 B4/C-upgrade，不进入 v0.2.3 发布校验清单）。
- [ ] 外部测试方按 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) 执行并交回脱敏 `retest-report-v0.2.3.md`：A1/A2/A3（连续至少 5 轮完整 `-race` + 定向 UDP/owner-ready/restart 压力 + 属主）/A4/A5；B1–B3 + B4；C1–C3 + C-upgrade；D/W 条件项如实 `NOT RUN`。
- [ ] 维护者：推送/发布附件与 Release 页面（仓库未配置远端）；人工复核清单（真实 Windows 桌面与多所有者 UDP 重连联机）。

---

*本文档已按 v0.2.3 冻结后状态更新：测试同步/运行时修复、版本元数据、桌面重建、独立 QA、文档更新、最终集成与本地发布冻结（annotated `v0.2.3` 标签、v0.2.3 源码归档、`SHA256SUMS`、交接说明、`dist/compat/` v0.2.0 兼容输入与 `COMPAT-SHA256SUMS`）均已完成。真实外部独立/高配 Linux 多轮完整 `-race`、Docker/systemd 0.2.3 实机、保数据升级、公网/NAT 与真实 Windows 桌面人工复核仍待外部完成，不得写成已通过；归档自身哈希不内嵌，以随附 `SHA256SUMS`/`COMPAT-SHA256SUMS` 与实际交付文件为准。仓库未配置远端，推送/Release 由维护者执行。*
