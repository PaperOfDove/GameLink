# Game Link（鸽链）v0.2.3 服务端 Linux 聚焦复测任务书（多轮完整 -race、多所有者 UDP 定向压力与 v0.2.0→v0.2.3 保数据升级；含 Windows 人工复核清单）
> **历史存档注记（v0.2.4 时添加，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本任务书针对 **v0.2.3**（服务端 `0.2.3`、客户端核心/CLI `2.0.3`、桌面 `0.2.3`），仅作历史记录与 v0.2.3 的复测步骤参考。**v0.2.3 已由外部按本任务书完成复测**（`retest-report-v0.2.3.md`，2026-12-25 18:55–19:28 CST，4 vCPU VMware 虚拟机 3.8 GiB）：总体 FAIL 仅 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突）；LN-R022-01 已由外部真实 `-race` 关闭（完整 `-race ./...` 8/8、定向压力全过）；A1/A2/A3.3/A4.4/A4.6 PASS；B1–B4/C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3）；D/W `NOT RUN`。**当前（v0.2.4）聚焦复测请使用 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)**：v0.2.4 是测试可靠性补丁，修复 LN-R023-01（`tests/` 端口分配器、非临时范围 `20000–29999`、7 个 `TestPortAllocator*` 回归）、记录 LN-R023-02 已知限制并强化数据面同步屏障/严格 `ok` 判定；新任务书要求 **A5 最高优先（QA04 `-count=200/300` 必跑、建议 `500`，全部 PASS/0 FAIL/0 `PORT_CONFLICT`）**、**A3 多轮完整 `-race` 回归（至少 5 轮、建议 8 轮）**、A2/A4 与 **0.2.4 版本 B/C 冒烟**（B4/C-upgrade v0.2.4 可选，仅附带 compat 时）；4 vCPU 虚拟机足以做 A3/A5（建议空载顺序），D 公网仍需真实云测试机+第二外网主机。当前发布说明与证据见 [`release-v0.2.4.md`](release-v0.2.4.md)、[`release.md`](release.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12。本文中的版本期望（`0.2.3`/`2.0.3`）、exe 候选哈希（`d08f2316…a5c9fc`）、升级范围与判定规则不适用于 v0.2.4；v0.2.4 交付以随附 `SHA256SUMS` 与实际版本为准。下文正文保留 v0.2.3 原文。
> **交付对象**：能够登录/操作一台（或两台）Linux 测试机的测试 Agent 或工程师；以及可访问可交互 Windows 桌面会话的复核人员。本任务书自包含，不需要阅读先前对话；交付归档、校验方法、命令、验收标准与报告格式均在本文。
> **被测版本**：Game Link（鸽链）**`v0.2.3`**（客户端 UDP 重连恢复修复 + 测试稳定性强化；协议 **`gamelink/2`**；服务端 `0.2.3`、客户端核心/CLI `2.0.3`、桌面 `0.2.3`；配置与状态 `version: 2`）。
> **任务书日期**：2026-12-25（Asia/Shanghai）。**报告交付**：`retest-report-v0.2.3.md`（或等价命名）。
> **任务性质**：v0.2.3 是 v0.2.2 的**客户端 UDP 重连恢复修复与测试稳定性强化**版本，不是协议/功能版本。协议 `gamelink/2`、`GLI2` 邀请码、v2 配置/状态、`GLFILE2` 测试回退、`GLDPAPI2` 生产密文、权限/中继/配额语义、Docker `8443/udp` 与 systemd `443/udp` 全部沿用。**核心修复 LN-R022-01**：①**真实客户端运行时竞态**——服务端在 `MEMBER_RESUME`/`NETWORK_OPEN` 绑定新连接后即可广播隧道 online 并把请求者 DATAGRAM/入站 TCP 流转发到所有者新连接，而客户端新 `relayConn` 的 `nets`/`own` 映射要等认证响应→`applySnapshot`→`syncNetwork` 才登记；旧 `handleDatagram` 在 `rn==nil` 时直接丢弃首包、旧 `handleOwnerTCPStream` 以 `SERVICE_NOT_FOUND` 重置首个入站流。v0.2.3 在 `client/relay_session.go` 增加 `syncCh`/`signalSyncedLocked`/`relayOwnerSyncWait=2s`/`droppedNets`，所有者侧短暂等待首个网络视图登记后再处理（显式 `dropNetwork` 的网络立即丢弃）。②测试同步强化：`waitTunnelsReady`/`udpEchoThroughDiag`（6s/300ms/60ms 未放宽，仅加诊断）与确定性回归 `TestOwnerRelayDeliversDuringAuthSnapshotWindow`；独立 QA 把 `tests/` 8 处同步用途固定 sleep 改为事件/真实流量屏障、9 个长测试共享起始 deadline 改为逐操作 `qaOpCtx(t)`。**服务端产品代码未改**（仅版本 `0.2.3` 与新增 `server/udp_lifecycle_test.go` 审计/压测测试）。v0.2.2 的 LN-R021-01（仅测试同步）与 v0.2.1 的 LN-001/002/003 全部继承在本版中。
> **为什么需要外部 Linux 复测（如实声明）**：v0.2.3 的独立 QA 结论为 **PASS（Windows 本机可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围）**，见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §11。QA 在本机 WSL2 Ubuntu 24.04（20 vCPU，gcc 13.3，Go 1.27.5）真实 `-race` 下实跑：`TestMultiOwnerTCPAndUDP -race -count=100` 100/100、owner-ready `-race -count=100` 100/100、`UDP|Relay|Restart -race -count=30 -shuffle` 90/90、client 全包 `-race -count=5 -shuffle=on` 135/135、`TestQA05_V023MemberReconnectUDPRecovery -race -count=50` 50/50、server/pkg/cmd `-race` 全部 ok、0 DATA RACE；负向对照（临时副本换回 v0.2.2 旧 `relay_session.go`）确定性 FAIL 4.21s。**但 WSL2 仍是同一开发机上的虚拟化 Linux，且尚未执行外部连续多轮完整 `go test -race -count=1 ./...`、外部独立 Linux 全量 `tests`、Docker/systemd 0.2.3 实机与保数据升级、公网/NAT 复测；此前完整 `-race` 下曾偶发 `TestMultiOwnerTCPAndUDP` UDP 回显超时（外部约 6.35s，本地 Windows/WSL2 未复现）。最终关闭以本轮外部连续全绿为准。** **在外部报告交回前，任何文档/发布说明都不得把这些项写成外部实机已通过。** 请逐项记录 **PASS / FAIL / NOT RUN / BLOCKED** 与可复核证据；不得预填结论，不得因某一项无法执行而整体写成通过。

---

## 1. 范围与已知修复（先读）

### 1.1 本版修复与继承项

| 编号 | 范围 | 复测关注点 |
|---|---|---|
| **LN-R022-01**（v0.2.3 修复；**本轮最高优先级**） | **客户端运行时竞态修复** + 测试同步强化；服务端产品代码未改 | 所有者（成员 `MEMBER_RESUME` 或房主 `NETWORK_OPEN`）重连后，在客户端 `relayConn` 视图登记前到达的请求者 UDP 数据报/入站 TCP 流旧实现会丢弃/重置。v0.2.3：`syncCh` 在 `syncNetwork` 完成登记时持锁关闭并替换；`handleDatagram`/`handleOwnerTCPStream` 在 `rn==nil` 时等待 `syncCh`/`stopCh`/最长 2s，再按 `own`/`flow` 处理；`droppedNets` 对显式移除的网络立即丢弃。`relay_integration_test.go`/`lifecycle_restart_test.go` 重启/离线后回显点改用 `waitTunnelsReady`（同所有者全部指定隧道 `Enabled&&Online`、在线无 `ListenErrors`）与 `udpEchoThroughDiag`（6s/300ms/60ms 不变）。新增包内确定性回归 `TestOwnerRelayDeliversDuringAuthSnapshotWindow`（测试钩子 `beforeRelaySync` 仅测试使用）与 QA 公开 API 回归 `TestQA05_V023MemberReconnectUDPRecovery`（Bob 成员 3 轮真实关闭/同目录重开 + 服务端重启后立即 UDP/TCP 回显）。**必须用 A3 的外部真实 `-race` 连续多轮完整 `./...` 与定向 `client -race -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v` 等实测关闭；WSL2 结果与 Windows 非 `-race` 结果不能替代外部独立主机。** 任何 `TestMultiOwnerTCPAndUDP`/owner-ready/UDP 回显超时或失败都按 P0 记录，不得用增加 sleep、放大 6s/300ms/60ms 超时或修改断言来消除 |
| **测试稳定性审计**（v0.2.3，仅 `tests/`） | 测试侧 | 固定 sleep 改为事件/真实流量屏障（8 处）；长测试共享起始 deadline 改为逐操作 `qaOpCtx(t)`（9 个测试 110 处操作，单次上限仍 10s）；1 处跨客户端快照改为带超时等待。复测关注：`tests -count=2 -shuffle=on`、QA04 `-count=20/50/200`、`-race` 下 tests/QA04 稳定性；任何测试不稳定按测试缺陷记录（附测试名/轮次/负载/是否 `-race`），不得私改测试 |
| **LN-R021-01**（v0.2.2 修复，v0.2.3 继承） | 测试同步，不改产品运行时 | `TestServerRestartAndClientRestartRecovery` 在 `LockTunnel` 前等待房主公开快照含 `AliceLocked`（admin-owned/enabled/unlocked/Alice admin/`MyRole=host`）；同类等待在 `testenv_test.go`、`roles_invites_test.go`、`tray_test.go`、`tunnels_test.go`。v0.2.3 保留全部等待与后续断言；A3 的 `UDP\|Relay\|Restart -race -count=30 -shuffle` 含此用例 30 轮 |
| **LN-001**（v0.2.1 修复，继承） | 测试/文档与实现同步，非产品运行时故障 | `client/secret_other.go`（`!windows`）测试回退文件密钥存储：`secrets.json`、0600、`file-test-fallback`、魔数 **`GLFILE2\n`**；Windows 生产仍 `GLDPAPI2`/`secrets.dat`。v0.2.3 未改 `client/secret_*.go`。**Windows 无法执行 `!windows` 运行分支，必须由真实 Linux 覆盖（A2/A3/A4）**；Windows 的 `GLDPAPI2` 严格断言未放宽 |
| **LN-002**（v0.2.1 修复，继承；P0 回归） | 客户端产品修复 | 初始 `INVITE_LIST` 在 `WaitReady`/上线前同步并应用；`Status.Invites` 按当前角色二次过滤；`RefreshNetwork` 不静默吞错；CLI `invite list` 同步刷新；客户端/CLI `2.0.3` 沿用。**必须用真实一次性 CLI 进程验证管理员 A4.4 与玩家 A4.6：每次命令一启动即返回完整历史，不能靠循环重试/额外刷新/固定 sleep 才补齐**（命令内部等待属正常；不允许在命令之间手动 `network refresh` 后再查） |
| **LN-003**（v0.2.1 修复，继承） | QA04 测试夹具竞态，产品数据面未改 | `restartWithClients` 确定性屏障与 `Revision` 严格递增断言；Linux 上实际跑 QA04 `-count=20/50/200`（A5），并建议 `-race` 下 `-count=20`；任何 FAIL 保留测试名、时间戳、完整失败输出与复现命令 |

### 1.2 必测重点（P0）与条件项

- **A1** 版本与构建：`gamelink-server 0.2.3 (protocol v2)`、`gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`、`--json version` 的 `version=2.0.3`/`protocol=2`/`alpn=gamelink/2`；`gofmt`/`go vet`/`-trimpath` 构建通过。
- **A2** 无 `.git` v0.2.3 归档的干净副本上 `go test -count=1 ./...` 全绿；`tests/ -count=1 -v` 记录全部顶层测试（本任务书编写时 37 个；以实际归档为准并记录实际数量）通过；`tests/ -count=2 -shuffle=on` 全过（按 37 个顶层期望约 74 PASS / 0 FAIL；记录实际计数、seed、耗时）。重点确认 `TestQA09_SecretStoreMagicSync`、`TestQA09_RuntimeArtifactsContainNoKeys`（Linux `GLFILE2`/0600/日志断言实际执行，不得 Skip）、`TestQA02_LN002...` 两项、`TestQA05_V023MemberReconnectUDPRecovery`、`TestQA04_ClientHostOfflineRestartAndDelete` 实际 PASS；`TestQA10_DeployStaticReview` 应包含 `version_metadata_v023` 并通过。
- **A3（最高优先，最终放行决定性阶段）** `CGO_ENABLED=1 go test -race -count=1 ./...` **连续至少 5 轮（建议更多，如 8–10 轮）**，每轮 exit 0、0 `DATA RACE`/`WARNING: DATA RACE`、0 FAIL；另加定向：`go test -race ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v`；`go test -race ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100 -v`；`go test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=20 -v`（时间允许建议 `-count=50`）；`go test -race ./client/ -run '^(TestInviteAndRoleLifecycle|TestTrayToggleSemantics|TestTunnelLockQuotaRetained)$' -count=20 -v`（同步审计 3 测试）；`go test -race ./client/ -count=3 -shuffle=on`（全包乱序）；建议 `go test -race ./tests/ -run '^TestQA05_V023MemberReconnectUDPRecovery$' -count=50 -v` 与可选 `go test -race ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=20 -v`；Unix 属主保留测试在 root 与普通用户身份均实际运行通过（不能以“未找到测试/跳过”写成通过）。
- **A4.4 / A4.6** 真实裸二进制一次性 CLI 邀请列表回归：管理员视角与（降级后的）玩家视角每次全新进程立即完整、可见范围精确；另核对房主视角含全部历史。
- **A5** QA04 重启压力：`-count=20` 与 `-count=50` 必跑，`-count=200` 在时间允许时必跑（因环境资源确实不足而未跑须记 `NOT RUN` 并说明）；raw restart 各 10 轮；整体 `tests` 稳定性；设置 `-timeout` 合理，不缩短内置等待。
- **B** Docker/Compose 8443/udp 实机：B1–B3 验证 v0.2.3 镜像版本（`gamelink-server 0.2.3 (protocol v2)`）、新卷 `init --listen 0.0.0.0:8443`、`healthy`、非 root/只读/host/无 capability、`healthcheck`、`ss` 仅 UDP 8443、v2 持久化/重启、真实 CLI 2.0.3 握手/建房/角色/邀请冒烟；**B4** 使用随复测包附带的 v0.2.0 兼容输入构建真实 v0.2.0 旧镜像，完成 `init` 并创建 v0.2.0 网络/成员/邀请/隧道后，保留卷/配置/证书/私钥/`state.json` 替换为 v0.2.3 镜像启动（**不重新 `init`**），验证版本 `0.2.3`、只监听预期端口、原网络/成员/角色/邀请仍有效、旧有效邀请码仍可导入、状态仍为 v2、无数据丢失。
- **C** systemd 原生 443/udp 实机：C1–C3 验证 v0.2.3 二进制、权限收尾、`active`、`healthcheck`、仅 UDP 443、非 root + 仅 `CAP_NET_BIND_SERVICE`、v2 持久化/`systemctl restart` 恢复、真实 CLI 2.0.3 冒烟；**C-upgrade** 使用同一 v0.2.0 兼容输入构建旧二进制，全新 `init` 并创建 v0.2.0 数据后，保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json` 仅替换为 v0.2.3 二进制启动（不重新 `init`），验证同 B4 的版本/监听/原数据/旧码可导入/状态 v2/无丢失。若环境无 systemd/无权限/非一次性主机：C 与 C-upgrade 如实 `NOT RUN`/`BLOCKED` 并说明，整体结论不得写成完整 PASS。
- **D** 外部可达性（公网/NAT）：条件项。**推荐在真实云测试机上部署 v0.2.3（一次性测试机/非生产），放行 `8443/udp` 或 `443/udp`，从第二台外网主机验证**；不修改任何生产主机/生产防火墙。无条件则 `NOT RUN（条件不具备）`。
- **W** Windows 人工复核：条件项；在可交互 Windows 10 2004+/11 + WebView2 会话按 §7 复核 v0.2.3 候选 exe（重点：「关于」0.2.3、多所有者 UDP 重连人工联机、LN-002 邀请历史），否则如实 `NOT RUN（无 Windows 桌面）`。**不得绕过或触发 SmartScreen；先核对 exe 与随附 `SHA256SUMS`。**
- **关于“若仅版本/测试层改动”的说明**：v0.2.3 的服务端产品代码相对 v0.2.2 **确实只有版本号与新增测试**，但**客户端有真实运行时修复 LN-R022-01**。因此服务端 B1–B3/C1–C3 可做冒烟与必要回归（握手/建房/角色/邀请/持久化/一次性 CLI），不必重演 v0.2.0 全部语义矩阵；但 **B4/C-upgrade 保数据升级仍属必测项**，且 **A3 的客户端多所有者 UDP/TCP 定向 `-race` 与多轮完整 `-race` 是最高优先**。若测试方在最终归档中发现服务端/配置有功能修复（与本文描述不符），则应做完整的对应回归并记录。

**不在本任务范围**：修改产品源码/测试/部署模板以“让测试通过”（发现缺陷只记录，不私改；诊断可在临时副本并把修改与原始结果分开标注）；真实生产服务器/真实用户数据/真实硬件序列号；代码签名/SmartScreen 绕过；第三方供应链审计；重新设计协议或 v2 语义。

---

## 2. 测试对象、版本与完整性校验

### 2.1 固定版本字符串

- 服务端：`gamelink-server version` → 精确 `gamelink-server 0.2.3 (protocol v2)`（`version --json` 同）；默认常量 `0.2.3`；`init` 的 `server.json` 为 `"version": 2`。
- 客户端/CLI：`gamelink-client --version` → 精确 `gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`；`--json version` 应含 `version=2.0.3`、`alpn=gamelink/2`、`protocol=2`；`help` 首行含 `Game Link（鸽链）v0.2.3 客户端核心命令行（gamelink/2）`。
- 桌面候选（供 W/QA 对照）：PE `FileVersion`/`ProductVersion=0.2.3`（固定 `0.2.3.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`；候选 SHA-256 **`d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`**（**15,796,736 字节**，约 15.06 MB，mtime `2026-12-25 17:19:31 +08:00`），**最终以冻结后随附 `SHA256SUMS`/实际交付为准**；旧 v0.2.2 `c321aa3e…2e71b`（15,794,176 字节）与 v0.2.1 `e2ba25a3…7434` 仅历史，字节数/哈希均不同。
- 协议/数据必须保持：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLDPAPI2`（Windows 生产）、`GLFILE2`（非 Windows 测试回退）。**若版本号不是 0.2.3/2.0.3 或协议常量/状态版本被改，按 P0 缺陷记录并先核对交付物。**

### 2.2 源码归档、兼容输入与校验（两套独立清单，不得混用）

**① v0.2.3 发布校验（主交付）**：被测对象是随交付的 v0.2.3 源码归档（拟名 `game-link-v0.2.3-source.tar.gz` 与/或 `.zip`，实际文件名/顶层目录以交接说明与交付为准）与同批 `SHA256SUMS`。**归档自身的 SHA-256 不内嵌在本任务书或任何会被打进同一归档的文档中**；一律以随附 `SHA256SUMS` 为准。清单应至少包含 `GameLink.exe` 与交付给 Linux 的 v0.2.3 源码归档；若某文件不在本机（如 Windows exe 未传到 Linux），只核对**实际收到**的归档行并记录“exe 未在本机核对”，不要伪造缺失文件，也不要忽略校验失败。**任何 `SHA256SUMS` 行 FAIL/文件名不符/归档缺失 → 立即停止测试并报告交付方，不要自行“忽略校验”继续。** 注意：若交付包仍只带 v0.2.2 的 `SHA256SUMS`/归档（候选阶段旧文件），说明交接未完成，记 `BLOCKED（交付未冻结）` 并通知交付方。

**② v0.2.0 兼容升级测试输入（仅 B4/C-upgrade）**：随复测包另行附带由不可变 `v0.2.0` 标签生成的 `game-link-v0.2.0-source.tar.gz`（拟位于 `dist/compat/`，实际文件名/位置以交接说明为准），以及对应的 `COMPAT-SHA256SUMS`。它**不是 v0.2.3 发布附件，不进入也不得被加入 v0.2.3 的 `SHA256SUMS`/发布校验清单**；其哈希只以 `COMPAT-SHA256SUMS`/交接说明为准。它**只用于** B4 与 C-upgrade 构建 v0.2.0 旧镜像/旧二进制（旧版输出应为 `gamelink-server 0.2.0 (protocol v2)`、`gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`），在真实旧版上生成 v0.2.0 数据后再升级到 v0.2.3。**若兼容输入缺失或 `COMPAT-SHA256SUMS` 校验失败：B4/C-upgrade 记 `BLOCKED（兼容输入缺失/校验失败）`，不得用 v0.2.3 二进制伪装旧版，不得伪造旧数据，也不得把升级验证写成通过。**

在测试机上把交付物放入受保护的 `$WORK`（`$SECRETS` 另置，权限 700；凭据输出 `umask 077`；`$COMPAT` 独立存放兼容输入）：

```bash
set -euo pipefail
umask 022
WORK="${WORK:-$HOME/gl-retest-v023}"        # 自定工作区；报告中用 $WORK 占位，不写家目录/用户名
SECRETS="$WORK/secrets"
COMPAT="$WORK/compat"
mkdir -p "$WORK" "$SECRETS" "$COMPAT" "$WORK/run/logs"; chmod 700 "$SECRETS" "$COMPAT"
# 将交付的 v0.2.3 源码归档与 SHA256SUMS 放到 $WORK 后：
cd "$WORK"
sha256sum -c SHA256SUMS 2>&1 | tee "$WORK/sha256sums-check.log"
# 以上已收到文件的每一行必须 OK；记录是否含 GameLink.exe 及核对情况；若清单仍为 v0.2.2 旧文件 → BLOCKED（交付未冻结）
tar -xzf game-link-v0.2.3-source.tar.gz     # 或解压 .zip；得到 $WORK/game-link-0.2.3（以实际为准）
ROOT="$(find "$WORK" -maxdepth 1 -type d -name 'game-link-0.2.3*' | head -n1)"
echo "ROOT=$ROOT"; ls -la "$ROOT"
# 兼容输入（若随复测包附带）：放入 $WORK/compat 后单独校验、单独解压；不得与上面的发布清单混用
cd "$COMPAT"
sha256sum -c COMPAT-SHA256SUMS 2>&1 | tee "$WORK/run/logs/compat-sha256sums-check.log"
# 以上已收到的兼容输入行必须 OK；记录文件名与校验结果；若有 FAIL 不得继续 B4/C-upgrade
tar -xzf game-link-v0.2.0-source.tar.gz     # 得到 $COMPAT/game-link-0.2.0（以实际顶层目录为准）
OLDROOT="$(find "$COMPAT" -maxdepth 1 -type d -name 'game-link-0.2.0*' | head -n1)"
echo "OLDROOT=$OLDROOT"; ls -la "$OLDROOT"
```

> 若交付说明使用的文件名/校验文件名不同，以交接说明为准并在报告中记录实际名称。若复测包未附带兼容输入或 `sha256sum -c COMPAT-SHA256SUMS` 有任一 FAIL：**不要**继续 B4/C-upgrade，记录 `BLOCKED（兼容输入缺失/校验失败）` 并通知交付方；其余 A/B1–B3/C1–C3 仍按本任务书执行，但整体不得写完整 PASS。

- **v0.2.3 交付物完整性核对**：`$ROOT` 应含 `go.mod`、`go.sum`、`pkg/`、`server/`、`client/`、`cmd/`、`tests/`、`deploy/`、`desktop/`、`docs/protocol.md`、`docs/release-v0.2.3.md`、`docs/release.md`、`docs/server-retest-v0.2.3.md`、`tests/QA-REPORT.md`、`tests/QA-REPORT-v0.2.2.md`（历史归档）、`docs/release-v0.2.2.md`（历史）等（实际以归档清单为准；`docs/final-acceptance-v0.2.3.md` 由 `t6` 在冻结前产出，若归档已含则一并核对）。`$ROOT` 不含 `.git/`、`.tools/`、`node_modules/`、`dist/*.exe`、真实配置/证书/密钥/状态/日志（`deploy/server.example.json` 是占位示例；不应存在真实 `server.json`、`secrets.*`、`*.pem`、`state.json` 交付文件）。记录：

```bash
cd "$ROOT"
test ! -e .git && echo "hasGitDir=False"
find . \( -name .git -o -name .tools -o -name node_modules -o -name '*.pem' -o -name 'secrets.*' -o -name 'server.json' -o -name 'state.json' \) -print
# 期望空；如仅有占位示例被误命名请如实注明
```

- **兼容输入来源核对（只读，不修改）**：记录 `$OLDROOT` 存在且无 `.git`；`grep -n 'defaultVersion' "$OLDROOT/cmd/gamelink-server/main.go"` 期望 `0.2.0`，`grep -n 'const ClientVersion' "$OLDROOT/client/client.go"` 期望 `2.0.0`，`grep -n 'ARG VERSION' "$OLDROOT/deploy/Dockerfile"` 期望旧版 `0.2.0`。不得把 `$OLDROOT` 的文件复制进 `$ROOT`，也不得把旧版版本常量改写成 v0.2.3 来冒充；旧版只能放在 `$WORK/upgrade/` 或独立构建副本中。
- **环境记录**（报告 §2）：`uname -a`、`cat /etc/os-release`、`nproc`、`free -h`、`go version`、`gcc --version`、`docker version`/`docker compose version`、`systemctl --version`、`ss -V`、当前用户与 `sudo -n true`/权限、是否可 `unshare -u`（B4/C-upgrade 的旧邀请码独立指纹导入可能用到）、是否有第二台外网主机、是否可访问 Windows 桌面、运行时是否有其它并行负载。**本任务书不假设任何真实主机名/IP/路径；报告用占位符。**

### 2.3 安全规则与操作边界（必须遵守）

1. **只用合成数据**：测试用 `init` 现场生成的建房密钥、证书、`GLI2` 邀请码、设备指纹与回显载荷均为临时测试凭据。**不要**使用任何真实服务器地址、真实域名/公网 IP、真实密钥、生产邀请码、真实用户数据或真实硬件序列号。本文地址全部是回环（`127.0.0.1`、`127.77.x.y`）或 `<...>` 占位符。
2. **凭据隔离**：`$SECRETS` 权限 `700`，所有密钥/邀请码/`init`/`invite new` 输出用 `umask 077` 写入其中；**不要**把这些原文 `cat`/`tee` 到公开日志、终端截屏、聊天群或最终报告。报告只记录脱敏的命令/退出码/错误码/断言结果/字段名与非敏感计数（可写“已生成且仅存于受保护临时文件，已清理”）。`init` stdout 含 `glhost_...` 明文，`invite new`/`invite show` 含完整 `GLI2-...`，只允许进 `$SECRETS` 或内存变量比较，不写普通日志。
3. **只读源码**：在解压的 `$ROOT` 与 `$OLDROOT` 的独立副本上构建与测试，不修改其产品/测试/部署/文档文件。需要诊断变异时复制到 `$WORK/tmp/` 并在报告中注明；不得把临时修改当作交付物或修改测试来消除 FAIL。
4. **最小权限与清理**：测试结束停止自己启动的全部进程/容器/服务；删除 `$SECRETS` 临时密钥/邀请码数据、`$WORK/run`、`$WORK/upgrade`（含旧数据备份，可能含明文凭据）与临时归档副本（脱敏报告/日志保留）；不在测试机留下可公网访问的服务或永久放宽防火墙/`ulimit`。Docker 用一次性容器/数据目录，结束 `docker rm -f` 自己创建的容器（不要误删他人容器/卷）；systemd 测试主机为一次性，结束停用/清理测试单元与 `/etc/gamelink`、`/var/lib/gamelink`（若曾在本机安装）。
5. **不要用默认数据目录做联调**：所有 CLI 显式 `--data-dir "$WORK/run/..."` 或 `$WORK/upgrade/...`；不要对真实用户目录/`~/.config/game-link`/`%APPDATA%` 跑测试。
6. **同一数据目录单进程**：同一 `--data-dir` 同一时刻只能有一个活动客户端进程。后台 `run` 时不可再用同目录执行 `invite new`/`invite list`/`member role`/`tunnel create` 等一次性命令（新会话会接管并让旧 `run` 进入 `REPLACED` 终态并持久化）。**先正常停止该目录的 `run` → 执行一次性命令 → 再按需启动 `run`**。一次性命令彼此是独立进程，正是 LN-002 回归所需的“真实一次性 CLI 语义”，每条命令必须启动新 OS 进程（正常 shell 循环已满足）。
7. **Linux 同机合成指纹**：Linux 上 CLI 设备指纹是仅测试用合成回退（平台 + 主机名），同一主机所有普通 CLI 数据目录得到**相同**指纹；同一网络内只能有一个已绑定成员数据目录（第二个导入会正确得到 `FINGERPRINT_IN_USE`）。A4 与 B4/C-upgrade 的常规操作使用「房主目录 `host` + 单成员目录 `member`」；多成员场景（管理员锁玩家、多所有者双向中继、Bob 成员 UDP/TCP 重连等）由 A2/A3 的 `client` 与 `tests/` 以合成指纹/独立回环段在 Linux 真实执行覆盖。**B4/C-upgrade 验证“旧邀请码仍可导入”需要一个与已绑定成员不同的合成指纹**：可在 `sudo unshare -u`（仅改变命名空间内主机名）或一次性的 Docker 容器 `--hostname`（B 阶段）中运行全新数据目录的 v0.2.3 CLI，也可使用第二台测试机；若三种方式都不可用，该子项记 `BLOCKED/NOT RUN` 并说明，不能把同目录/同指纹的 `FINGERPRINT_IN_USE` 写成导入成功。
8. **不连接外部目标**：所有服务/回显只绑定回环与测试机；不使用真实公网服务器。阶段 D 仅从第二台受控外网主机探测；仅记录占位地址。
9. **凭据一旦误入普通日志**：立即删除该日志并在报告注明“临时测试凭据误入已清理日志”；测试凭据均为一次性，测试后全部销毁。
10. **兼容输入隔离**：`$OLDROOT` 与其构建/运行产物只作为 B4/C-upgrade 的旧版输入，不得混入 `$ROOT`、v0.2.3 源码归档或 v0.2.3 发布校验清单；旧版数据备份位于 `$WORK/upgrade/`（700），测试后删除，不附原始 `state.json`/`server.json` 到报告。

### 2.4 环境要求与测试主机建议

| 用途 | 要求 |
|---|---|
| A 源码/测试/CLI | Linux x86_64 或 arm64；Go **1.27.5**（以归档 `go.mod` 为准，不擅自升级）；`gcc`/libc 开发头（A3 `-race` 必须）；`python3`、`nc`/`socat`、`jq`（或 `python3 -c` 解析 JSON）；建议 ≥4 CPU、≥8 GB 内存、≥10 GB 磁盘 |
| B Docker | Docker Engine 20.10+ 与 Compose v2；可拉取 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`（或可信镜像代理）；可 `sudo chown` `deploy/data`；常规（非 rootless 或有等价权限）Docker；端口 8443 空闲；**B4 另需随附的 v0.2.0 兼容输入与可构建 v0.2.0 旧镜像的资源/时间** |
| C systemd | 带 systemd 的一次性 Linux 主机/VM、root/sudo、`ss`、`curl`/`nc`；无 systemd 或不允许安装单元/占 `443` 时如实 `NOT RUN`/`BLOCKED`；与 B 同机时先停 Docker 释放资源；**C-upgrade 另需 v0.2.0 兼容输入；旧邀请码导入需 `unshare -u`、Docker `--hostname` 或第二台测试机之一** |
| D 外部可达性 | **推荐真实云测试机（一次性、非生产）+ 第二台外网主机 + 可控防火墙/云安全组**；缺失则 `NOT RUN` |
| W Windows 人工 | 可交互 Windows 10 2004+/11 x64 + WebView2 Runtime + 实际桌面会话；用于托盘/关闭弹窗/UDP 重连人工联机/LN-002 视觉复核 |

**测试主机建议（重要）**：当前项目验证所用的 4 vCPU Ubuntu 虚拟机**可以**用于功能验证、定向复现与一般 `-race`；但为**最终稳定性门禁**（A3 的连续多轮完整 `-race`、`-count=100` 定向 UDP 压力与长稳浸泡），**建议在空载、资源更充足的专用云主机/runner（如 8 vCPU / 8 GB 内存或同等规格及以上）上运行，并避免与其它构建/测试/容器并行负载**。**VM 或虚拟化本身并非根因**——LN-R022-01 已证实为真实客户端运行时竞态并有确定性回归；更充足的资源只是减少调度噪声与假失败，最终仍须依靠代码/测试的确定性。报告须记录实际 `nproc`、内存、内核、是否虚拟化、是否空载与并行任务。

时间预算：A1–A3 约数分钟至数十分钟（**多轮完整 `-race` 与定向压力较久，建议预留 ≥45–90 分钟，视主机而定**）；A4.4/A4.6 约 1–2 分钟（首次构建）；A5 QA04 `-count=50` 预计数十秒至数分钟、`-count=200` 数分钟；整体 `tests` 数分钟；B1–B3、C1–C3 各约 10–20 分钟；**B4 与 C-upgrade 各另需约 10–20 分钟（含旧版构建/旧数据创建/升级验证）**。不要用固定 sleep 代替断言；等待用轮询/超时。

---

## 3. 阶段 A：源码构建、全量测试、竞态/属主与聚焦回归

后续命令使用 `ROOT`/`WORK`/`SECRETS`（§2.2 已设置），`BIN="$WORK/bin"`，日志放 `$WORK/run/logs/`（新建并确保不含凭据）。**先 `mkdir -p "$WORK/run/logs" "$BIN"`。**

### A1. 版本与构建（P0）

```bash
cd "$ROOT"
go version                                   # 期望 go1.27.5（以 go.mod 为准）
gofmt -l $(go list -f '{{.Dir}}' ./...)      # 期望无输出
go vet ./...                                 # 期望 exit 0
mkdir -p "$BIN" "$WORK/run/logs"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$BIN/gamelink-server" ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o "$BIN/gamelink-client" ./cmd/gamelink-client
"$BIN/gamelink-server" version 2>&1 | tee "$WORK/run/logs/server-version.txt"
# 期望精确：gamelink-server 0.2.3 (protocol v2)
"$BIN/gamelink-client" --version 2>&1 | tee "$WORK/run/logs/client-version.txt"
# 期望精确：gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)
"$BIN/gamelink-client" --json version 2>&1 | tee "$WORK/run/logs/client-version-json.txt"
# 期望含 "version": "2.0.3"、"protocol": 2、"alpn": "gamelink/2"
"$BIN/gamelink-server" --help | head -n 20
"$BIN/gamelink-client" --help | head -n 30
```

记录：构建成功、版本字符串精确（0.2.3 / 2.0.3，协议仍 v2）、`--help` 含 `init/run/healthcheck/version` 与 `profile/host/network/member/invite/tunnel/preview/import/run`。可选：`strings "$BIN/gamelink-server" | grep -F "$WORK"` 应无构建机路径残留（`-trimpath`）。若版本字符串不符：先核对归档 `SHA256SUMS` 与 `cmd/gamelink-server/main.go` 默认常量（只读），记为 P0 FAIL 并停止被污染的后续结论。

### A2. 无 `.git` 归档的全量测试与独立 QA（P0）

> 本阶段在 §2.2 解压得到的 `$ROOT`（本身无 `.git/`）上运行。**不要**在带 `.git` 的其它工作树混跑后却声称“无 `.git` 已测”；报告中记录 `hasGitDir=False` 与 `$ROOT` 验证。

```bash
cd "$ROOT"
go test -count=1 ./... 2>&1 | tee "$WORK/run/logs/go-test-all.log"            # 期望 exit 0：pkg/server/client/cmd/tests 全部 ok
go test -count=1 ./tests/ -v 2>&1 | tee "$WORK/run/logs/qa-tests-v.log"       # 期望 exit 0；记录顶层测试数（编写时 37）与 PASS/FAIL/SKIP
go test ./tests/ -count=2 -shuffle=on 2>&1 | tee "$WORK/run/logs/qa-tests-shuffle.log"   # 期望 exit 0；约 74 PASS（37×2）/0 FAIL，记录随机 seed 与耗时
```

重点核对（在 `qa-tests-v.log` / `qa-tests-shuffle.log` 中实际出现 PASS，而不是只看包级 ok）：

- **LN-001**：`TestQA09_SecretStoreMagicSync` PASS；`TestQA09_RuntimeArtifactsContainNoKeys` 在 Linux 上**实际执行并 PASS**（非 Skip/未运行）——应验证非 Windows 回退 `secrets.json` 权限 0600、魔数 `GLFILE2\n`、无 `secrets.dat`、日志/其它文件无明文密钥/邀请码/载荷/邀请哈希；如失败，保留完整输出与断言提示，按 P0 记录。
- **LN-002**：`TestQA02_LN002...AtReady` 与 `TestQA02_LN002...CLIInviteListSubprocess` 均 PASS（`-run '^TestQA02_LN002' -count=1 -v` 可单独聚焦；其 Linux 子进程走 `GLFILE2` 回退，同时覆盖 LN-001 的 Linux 运行分支）。
- **LN-R022-01 相关**：`TestQA05_V023MemberReconnectUDPRecovery` 在三次运行（`-v`、两轮 shuffle）中实际 PASS 且未被 Skip；`client` 包的 `TestOwnerRelayDeliversDuringAuthSnapshotWindow` 在 `go test ./...` 中 PASS；`server/udp_lifecycle_test.go` 的新增 UDP 路由生命周期测试在 `go test ./...` 中 PASS。
- **LN-003**：`TestQA04_ClientHostOfflineRestartAndDelete` 在 `qa-tests-v.log` 与两轮 shuffle 中 PASS；压力另见 A5。
- 其它 QA09/QA10：`TestQA09_SourceCopyWithoutGit` 在 Linux 归档环境可能按设计 Skip（无 `.tools/go`）；若 Skip 请如实记录并用“本 §2.2 无 `.git` 归档副本上 `go test ./...` / `tests` 全绿”作为替代证据。`TestQA10_DeployStaticReview` 全子测试 PASS（记录 `docker` 可用性或 `DOCKER-UNAVAILABLE`；静态审查不等于 B 实跑）；应含 `version_metadata_v023`。

任何 FAIL：保留完整输出（测试名/子测试/时间/错误码）、复现命令与 `-v` 日志，不要改测试来消除失败；按 §8 记缺陷。

```bash
# 可选聚焦复跑（结果与 A2 一致时同样计入证据）：
go test ./tests/ -run 'TestQA09_SecretStoreMagicSync|TestQA09_RuntimeArtifactsContainNoKeys|TestQA02_LN002|TestQA05_V023MemberReconnectUDPRecovery|TestQA10_DeployStaticReview' -count=1 -v 2>&1 | tee "$WORK/run/logs/qa-focus-023.log"
```

### A3. 竞态检测、定向 UDP/重连压力与 Unix 属主保留测试（P0，最高优先；需要 gcc/cgo）

> **A3 是本版最关键、也是最终放行的决定性阶段。** 必须在真实 Linux 上用 `CGO_ENABLED=1` 与可用的 C 编译器运行；无 gcc/无法启用 cgo 时本阶段记 `BLOCKED（环境：无 C 工具链）`，整体不得写成 PASS，更不能以 Windows 非 `-race` 结果或交叉编译替代。若缺 C 工具链，可按发行版在一次性测试机上临时安装（如 `sudo apt-get install -y gcc libc6-dev` 或 `sudo dnf install -y gcc glibc-devel`），不要改源码。**建议在空载、资源充足的专用云主机/runner（如 8 vCPU/8 GB+）上运行；不要在跑 `-race` 时并行其它重负载。**

```bash
cd "$ROOT"
go env CGO_ENABLED CC GOOS GOARCH
gcc --version | head -n1 || true        # 必须存在可用 C 编译器；否则 A3 记 BLOCKED
# 如默认 CGO_ENABLED=0，下面每条均显式前缀 CGO_ENABLED=1
```

**A3.1 全量 `-race` 连续多轮（至少 5 轮，建议更多如 8–10 轮）**

```bash
ROUNDS="${ROUNDS:-5}"            # 最低 5；时间允许建议 8–10；不得低于 5
test "$ROUNDS" -ge 5 || { echo "ROUNDS must be >= 5"; exit 1; }
mkdir -p "$WORK/run/logs"
: > "$WORK/run/logs/race-all-summary.txt"
for r in $(seq 1 "$ROUNDS"); do
  log="$WORK/run/logs/race-all-round-$r.log"
  start=$(date +%s)
  CGO_ENABLED=1 go test -race -count=1 ./... >"$log" 2>&1; rc=$?
  end=$(date +%s)
  races=$(grep -Ec 'DATA RACE|WARNING: DATA RACE' "$log" || true)
  fails=$(grep -Ec '^--- FAIL|^FAIL' "$log" || true)
  echo "round=$r exit=$rc data_race_markers=$races fail_markers=$fails seconds=$((end-start)) log=$log" | tee -a "$WORK/run/logs/race-all-summary.txt"
  if [ "$rc" -ne 0 ] || [ "$races" -ne 0 ]; then
    echo "A3.1 NOT CLEAN at round $r (keep log; record as P0)" | tee -a "$WORK/run/logs/race-all-summary.txt"
  fi
done
cat "$WORK/run/logs/race-all-summary.txt"
```

（`-timeout` 默认 10 分钟/包；若低配/高负载测试机确需放宽，可在不改语义前提下加 `-timeout 20m` 并在报告记录实际命令；不得降低并发、不得跳过 `tests` 包或 `client` 包。若某轮不清洁：保留完整日志/栈，**不得只重跑通过的那一轮当作全过**；可继续完成剩余轮次以统计频率，但结论为 P0 FAIL。）

期望：`round=1..N`（N≥5）每行 **exit=0、data_race_markers=0、fail_markers=0**，摘要无 `NOT CLEAN` 行，包级输出均为 `ok`（含 `tests`、`client`、`server`、`cmd/...`）。记录每轮耗时、`nproc`、内存、内核、是否虚拟化、是否与其他负载并行。

**A3.2 定向 `-race` 压力（LN-R022-01 直接验证）**

```bash
# 多所有者 UDP/TCP 回显（本轮核心目标）：-count=100 必跑
CGO_ENABLED=1 go test -race ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v > "$WORK/run/logs/race-client-multiowner-udp-count100.log" 2>&1; echo "exit=$?"
grep -c '^--- PASS: TestMultiOwnerTCPAndUDP' "$WORK/run/logs/race-client-multiowner-udp-count100.log" || true     # 期望 100
grep -Ec 'DATA RACE|WARNING: DATA RACE' "$WORK/run/logs/race-client-multiowner-udp-count100.log" || true              # 期望 0
grep -E '^--- FAIL|^FAIL' "$WORK/run/logs/race-client-multiowner-udp-count100.log" || true                            # 期望无输出

# 确定性 owner-ready 回归（认证→快照窗口）
CGO_ENABLED=1 go test -race ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100 -v > "$WORK/run/logs/race-client-owner-ready-count100.log" 2>&1; echo "exit=$?"
grep -c '^--- PASS: TestOwnerRelayDeliversDuringAuthSnapshotWindow' "$WORK/run/logs/race-client-owner-ready-count100.log" || true   # 期望 100

# restart 定向：至少 -count=20；时间允许建议 -count=50（或更高）；必须为真实 -race
CGO_ENABLED=1 go test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=20 -v > "$WORK/run/logs/race-client-restart-count20.log" 2>&1; echo "exit=$?"
grep -c '^--- PASS: TestServerRestartAndClientRestartRecovery' "$WORK/run/logs/race-client-restart-count20.log" || true   # 期望 20
# CGO_ENABLED=1 go test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=50 -v > "$WORK/run/logs/race-client-restart-count50.log" 2>&1; echo "exit=$?"

# LN-R021-01/v0.2.2 同步审计涉及的 3 个测试：-race -count=20
CGO_ENABLED=1 go test -race ./client/ -run '^(TestInviteAndRoleLifecycle|TestTrayToggleSemantics|TestTunnelLockQuotaRetained)$' -count=20 -v > "$WORK/run/logs/race-client-synced-count20.log" 2>&1; echo "exit=$?"
grep -c '^--- PASS' "$WORK/run/logs/race-client-synced-count20.log" || true    # 期望 60（3×20）

# client 全包 `-race` 乱序多轮：-count=3 必跑
CGO_ENABLED=1 go test -race ./client/ -count=3 -shuffle=on > "$WORK/run/logs/race-client-all-count3-shuffle.log" 2>&1; echo "exit=$?"
grep -E '^-test.shuffle' "$WORK/run/logs/race-client-all-count3-shuffle.log" || true   # 不同 Go 版本字段名可能不同；记录日志中的实际 seed

# 建议（强烈建议执行，计入 A3 证据）：新 QA 公开 API UDP 重连回归
CGO_ENABLED=1 go test -race ./tests/ -run '^TestQA05_V023MemberReconnectUDPRecovery$' -count=50 -v > "$WORK/run/logs/race-qa-v023-udp-count50.log" 2>&1; echo "exit=$?"
# 可选：UDP/Relay/Restart 组乱序 30 轮（含 MultiOwner、owner-ready、restart 各 30）
CGO_ENABLED=1 go test -race ./client/ -run 'UDP|Relay|Restart' -count=30 -shuffle=on > "$WORK/run/logs/race-client-udp-relay-restart-count30.log" 2>&1; echo "exit=$?"
# 可选（A3/A5 证据）：QA04 重启在 -race 下 20 轮
CGO_ENABLED=1 go test -race ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=20 -v > "$WORK/run/logs/race-qa04-count20.log" 2>&1; echo "exit=$?"
```

对每个日志核对：`--- PASS` 计数达到期望、`--- FAIL`/`^FAIL` 无输出、`DATA RACE|WARNING: DATA RACE` 计数为 0、无 `panic:`、exit 0。**期望**：MultiOwner **100/100**、owner-ready **100/100**、restart **20/20**（或 50/50）、同步 3 测试 **60/60**、client 全包 **≥81 PASS（27 顶层×3）/0 FAIL**、0 DATA RACE；新 QA 回归 **50/50**（若执行）。**任何一轮出现 UDP 回显超时（如 `udp echo … timeout`/`attempts=` 失败）、`TUNNEL_NOT_FOUND`、其它 FAIL、race 或超时 → 保留完整日志/失败轮次/`-race` 栈，按 P0 缺陷记录；不要以增加 sleep/延长超时/改测试来掩盖。** 注意：v0.2.3 的 `udpEchoThroughDiag` 维持 6s/300ms/60ms；QA 新回归 `udpEchoVia` 为 8s/350ms/60ms 有界重试。若 `TestQA05_V023MemberReconnectUDPRecovery` 在 `-race` 下某轮 PASS 但日志出现 `attempts=2`（同一有界循环内首次发送后重试成功），如实记录为观察（QA 的 WSL2 `-count=50` 曾见 1 次）；若测试 FAIL 或超过重试上限，则为 P0。**这是判定 LN-R022-01 是否在外部真实 `-race` 下关闭的直接证据；此前完整 `-race` 偶发 UDP 超时，最终以本轮连续全绿为准。**

**A3.3 Unix 属主保留测试（root 与普通用户身份均实际运行）**

```bash
cd "$ROOT"
go test ./server/ -list 'Init|Preserve|Owner' 2>&1 | tee "$WORK/run/logs/owner-tests-list.txt"
sudo env PATH="$PATH" GOROOT="$(go env GOROOT)" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" \
  go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-root.log"
go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-user.log"
```

记录：属主测试在 root 与普通用户下实际 PASS 的测试名/数量，不能以“未找到测试/跳过”写成通过；若测试名不完全匹配，先按 `owner-tests-list.txt` 选取实际名称（并记录实际 `-run` 表达式）。若 sudo 环境受限，改用 `sudo env PATH="$(command -v go):$PATH" … go test …` 并保留输出。属主测试不要用 `-race` 代替 A3.1/A3.2 证据；分开记录。

**A3 结论记录表（报告必须包含）**

| 项 | 命令要点 | 退出码 | PASS/FAIL 计数 | DATA RACE 计数 | 耗时 | 结论（PASS/FAIL/BLOCKED） |
|---|---|---|---|---|---|---|
| A3.1 全量 `-race` 第 1..N 轮 | `CGO_ENABLED=1 go test -race -count=1 ./...` | 每轮 0 | 每轮 0 FAIL | 每轮 0 | 每轮记录 | 仅 N≥5 且全部轮清洁才 PASS |
| A3.2a MultiOwner UDP 定向 | `./client/ -run '^TestMultiOwnerTCPAndUDP$' -race -count=100` | 0 | 100 PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS |
| A3.2b owner-ready 定向 | `./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -race -count=100` | 0 | 100 PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS |
| A3.2c restart 定向 | `./client/ -run '^TestServerRestartAndClientRestartRecovery$' -race -count=20`（建议 50） | 0 | 20（或 50）PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS；记录实际档位 |
| A3.2d 同步 3 测试 | `TestInviteAndRoleLifecycle\|TestTrayToggleSemantics\|TestTunnelLockQuotaRetained` | 0 | 60 PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS |
| A3.2e client 全包乱序 | `./client/ -race -count=3 -shuffle=on` | 0 | ≥81 PASS / 0 FAIL | 0 | 记录 | 记录 seed |
| A3.2f 新 QA UDP 回归（建议） | `./tests/ -run '^TestQA05_V023MemberReconnectUDPRecovery$' -race -count=50` | 记录 | 50 PASS / 0 FAIL | 0 | 记录 | 若未执行记 NOT RUN 并说明 |
| A3.3 root 属主测试 | `sudo … go test ./server/ -run …` | 记录 | 实际 PASS 测试名/数 | — | 记录 | 未找到/跳过不算 PASS |
| A3.3 普通用户属主测试 | `go test ./server/ -run …` | 记录 | 实际 PASS 测试名/数 | — | 记录 | 同上 |

**判定**：A3.1 至少 5 轮全部 exit 0 且 0 DATA RACE / 0 FAIL；A3.2a **100/100**、A3.2b **100/100**、A3.2c 至少 20 轮全 PASS、A3.2d 全 PASS、A3.2e exit 0 且 0 race；A3.3 root 与普通用户均实际 PASS → A3 PASS。任一 P0 失败 → FAIL 并记缺陷；缺 C 工具链/无法 sudo 属主测试 → 对应项 `BLOCKED`，整体不得写完整 PASS。**LN-R022-01 的外部关闭结论只能来自本阶段真实 `-race` 证据；Windows 非 `-race` 压力、WSL2 本机结果与负向对照不构成外部独立主机 `-race` 通过。**

### A4. 真实二进制一次性 CLI 回归（裸二进制，回环高位端口；P0）

> 设计：房主数据目录 `$H` + 单个成员数据目录 `$M`；Linux 同机指纹相同，不模拟第二成员（多成员由 A2/A3 的 `client`/`tests/` 覆盖）。所有 `invite new`/`invite show` 输出只进 `$SECRETS/bare/`；所有查询 JSON 日志脱敏且不得含密钥字段。**每个 `"$C" --data-dir ...` 都是一条独立的一次性 OS 进程命令**，符合 LN-002 的实际使用方式。

**A4.0 启动裸服务端、房主建房与成员加入为访客（准备）**

```bash
BIN="$WORK/bin"; C="$BIN/gamelink-client"; BARE="$WORK/run/bare"; mkdir -p "$BARE/logs" "$BARE/relay" "$BARE/host" "$BARE/member" "$SECRETS/bare"; chmod 700 "$SECRETS/bare"
S="127.0.0.1:18443"                         # 回环高位端口；若被占用换一个
( umask 077; cd "$BARE/relay"; "$BIN/gamelink-server" init \
    --config "$BARE/relay/server.json" --cert "$BARE/relay/certs/server.crt.pem" --key "$BARE/relay/certs/server.key.pem" \
    --state "$BARE/relay/state.json" --listen "$S" --server-name "Game Link Relay" \
    > "$SECRETS/bare/init.out" 2> "$BARE/logs/init.err" )
HOST_KEY=$(grep -oE 'glhost_[a-z0-9]+' "$SECRETS/bare/init.out" | head -n1)
FP=$(grep -oE '[0-9a-f]{64}' "$SECRETS/bare/init.out" | head -n1)
test "${#HOST_KEY}" -ge 59 && test "${#FP}" -eq 64 && echo "init secrets captured (not printed)"
jq '{version,listen,state_file}' "$BARE/relay/server.json"       # 期望 version=2, listen=127.0.0.1:18443
"$BIN/gamelink-server" run --config "$BARE/relay/server.json" --log-level info > "$BARE/logs/relay.out" 2> "$BARE/logs/relay.err" &
echo $! > "$BARE/relay.pid"; sleep 1
"$BIN/gamelink-server" healthcheck --config "$BARE/relay/server.json"    # 期望 exit 0
H="$BARE/host"; M="$BARE/member"
"$C" --data-dir "$H" host add --server "$S" --host-key "$HOST_KEY" >/dev/null
"$C" --data-dir "$H" --json host trust --server "$S" --fingerprint "$FP" --yes > "$BARE/logs/trust.json"
jq -e '.confirmed == true' "$BARE/logs/trust.json" >/dev/null && echo "TOFU confirmed"
"$C" --data-dir "$H" --json host create --server "$S" --name "Linux Retest 023" > "$BARE/host-create.json"
NID=$(jq -r .network_id "$BARE/host-create.json"); test "${#NID}" -eq 32 && echo "NID captured"
# 房主首枚邀请码（明文只入 $SECRETS）：
( umask 077; "$C" --data-dir "$H" --json invite new --network "$NID" --ttl 1d > "$SECRETS/bare/h-inv.json" )
H_CODE=$(jq -r .code "$SECRETS/bare/h-inv.json"); H_IID=$(jq -r .invite_id "$SECRETS/bare/h-inv.json")
"$C" --data-dir "$M" --json import "$H_CODE" > "$SECRETS/bare/member-import.json"
MID=$(jq -r .my_member_id "$SECRETS/bare/member-import.json"); test "${#MID}" -gt 0 && echo "MID captured"
jq '{role,my_role,my_member_id,loopback_ip,state,connected,host_online}' "$SECRETS/bare/member-import.json"   # 期望 my_role=4（访客）
# 房主把成员提升为管理员：
"$C" --data-dir "$H" --json member role --network "$NID" --member "$MID" --role admin > "$BARE/logs/promote-admin.json"
jq -e '.snapshot.members[] | select(.member_id=="'"$MID"'") | .role == 2' "$BARE/logs/promote-admin.json" >/dev/null && echo "member promoted to admin"
```

**A4.4 管理员视角：一次性 `invite list` 必须立即完整（LN-002 回归，P0）**

```bash
# 管理员连续生成两张自己的邀请码：A(7日) 被 B(1日) 替换 => A replaced/replaced，B active
( umask 077; "$C" --data-dir "$M" --json invite new --network "$NID" --ttl 7d > "$SECRETS/bare/m-inv-a.json" )
A_IID=$(jq -r .invite_id "$SECRETS/bare/m-inv-a.json")
( umask 077; "$C" --data-dir "$M" --json invite new --network "$NID" --ttl 1d > "$SECRETS/bare/m-inv-b.json" )
B_IID=$(jq -r .invite_id "$SECRETS/bare/m-inv-b.json"); B_CODE=$(jq -r .code "$SECRETS/bare/m-inv-b.json")
# 5 条全新的 OS 子进程，每条单独启动客户端并立即查询；不得在查询前手动 refresh、循环重试或 sleep：
for i in 1 2 3 4 5; do
  "$C" --data-dir "$M" --json invite list --network "$NID" > "$BARE/logs/ln002-admin-$i.json"
  jq -e 'length == 2' "$BARE/logs/ln002-admin-$i.json" >/dev/null || echo "FAIL admin round $i: not exactly 2 records"
  jq -e '[.[] | select(.invite_id=="'"$A_IID"'" and .status=="replaced" and .invalid_reason=="replaced")] | length == 1' "$BARE/logs/ln002-admin-$i.json" >/dev/null || echo "FAIL admin round $i: A not replaced/replaced"
  jq -e '[.[] | select(.invite_id=="'"$B_IID"'" and .status=="active")] | length == 1' "$BARE/logs/ln002-admin-$i.json" >/dev/null || echo "FAIL admin round $i: B not active"
  jq -e '[.[] | select(.inviter_role == 1)] | length == 0' "$BARE/logs/ln002-admin-$i.json" >/dev/null || echo "FAIL admin round $i: host record leaked"
  echo "admin round $i processed (see JSON assertions above)"
done | tee "$BARE/logs/ln002-admin-summary.txt"
jq '[.[] | {invite_id,inviter_role,status,invalid_reason,ttl_seconds}]' "$BARE/logs/ln002-admin-1.json"
for i in 1 2 3 4 5; do grep -Eic 'key_hash|"code"|"key"' "$BARE/logs/ln002-admin-$i.json" || true; done   # 期望全 0
B_SHOW=$("$C" --data-dir "$M" --json invite show --network "$NID" | jq -r .code)
[ "$B_SHOW" = "$B_CODE" ] && echo "admin invite show == B active" || echo "FAIL admin invite show != B"
```

期望：5/5 轮管理员 `invite list` 精确 **2 条**（只有自己的 A/B，**不含房主 H 的记录**、不含其它管理员/访客），A `replaced/replaced`、B `active`、`inviter_role=2`（管理员）；原始 JSON 无 `code`/`key_hash`/`key`。**若出现空/仅 1 条/时好时坏，记录轮次、原始（脱敏）JSON、是否首次进在线即返回、完整 stderr/退出码，按 LN-002 回归失败 P0 记录**（不要靠自动重试或改成先 `network refresh` 再查来“掩盖”）。

**A4.6 降为玩家：角色变更使旧码失效；一次性玩家 `invite list` 立即完整（LN-002 回归，P0）**

```bash
# 房主把管理员降为玩家（此时成员无后台 run，一次性命令安全）；B 应变为 invalid/role_changed，A 保持 replaced
"$C" --data-dir "$H" --json member role --network "$NID" --member "$MID" --role player > "$BARE/logs/demote-player.json"
jq -e '.snapshot.members[] | select(.member_id=="'"$MID"'") | .role == 3' "$BARE/logs/demote-player.json" >/dev/null && echo "member demoted to player"
# 玩家生成固定 600 秒新码 C（active，inviter_role=3）
( umask 077; "$C" --data-dir "$M" --json invite new --network "$NID" --ttl 600 > "$SECRETS/bare/m-inv-c.json" )
C_IID=$(jq -r .invite_id "$SECRETS/bare/m-inv-c.json"); C_CODE=$(jq -r .code "$SECRETS/bare/m-inv-c.json")
# 6 条全新一次性玩家进程；每次立即查询，不得先 refresh/重试/sleep：
for i in 1 2 3 4 5 6; do
  "$C" --data-dir "$M" --json invite list --network "$NID" > "$BARE/logs/ln002-player-$i.json"
  jq -e 'length == 3' "$BARE/logs/ln002-player-$i.json" >/dev/null || echo "FAIL player round $i: not exactly 3 records"
  jq -e '[.[] | select(.invite_id=="'"$A_IID"'" and .status=="replaced" and .invalid_reason=="replaced" and .inviter_role==2)] | length == 1' "$BARE/logs/ln002-player-$i.json" >/dev/null || echo "FAIL player round $i: A mismatch"
  jq -e '[.[] | select(.invite_id=="'"$B_IID"'" and .status=="invalid" and .invalid_reason=="role_changed" and .inviter_role==2)] | length == 1' "$BARE/logs/ln002-player-$i.json" >/dev/null || echo "FAIL player round $i: B mismatch"
  jq -e '[.[] | select(.invite_id=="'"$C_IID"'" and .status=="active" and .inviter_role==3 and .ttl_seconds==600)] | length == 1' "$BARE/logs/ln002-player-$i.json" >/dev/null || echo "FAIL player round $i: C mismatch"
  echo "player round $i processed (see JSON assertions above)"
done | tee "$BARE/logs/ln002-player-summary.txt"
jq '[.[] | {invite_id,inviter_role,status,invalid_reason,ttl_seconds}]' "$BARE/logs/ln002-player-1.json"
for i in 1 2 3 4 5 6; do grep -Eic 'key_hash|"code"|"key"' "$BARE/logs/ln002-player-$i.json" || true; done   # 期望全 0
C_SHOW=$("$C" --data-dir "$M" --json invite show --network "$NID" | jq -r .code)
[ "$C_SHOW" = "$C_CODE" ] && echo "player invite show == C active" || echo "FAIL player invite show != C"
# 房主视角应看到全部 4 条：H active(host) + A replaced + B invalid/role_changed + C active(player)
"$C" --data-dir "$H" --json invite list --network "$NID" > "$BARE/logs/ln002-host-list.json"
jq -e 'length == 4' "$BARE/logs/ln002-host-list.json" >/dev/null || echo "FAIL host view: not 4 records"
jq -e '[.[] | select(.invite_id=="'"$H_IID"'" and .status=="active" and .inviter_role==1)] | length == 1' "$BARE/logs/ln002-host-list.json" >/dev/null || echo "FAIL host view: H missing"
jq -e '[.[] | select(.invite_id=="'"$A_IID"'" and .status=="replaced" and .inviter_role==2)] | length == 1' "$BARE/logs/ln002-host-list.json" >/dev/null || echo "FAIL host view: A mismatch"
jq -e '[.[] | select(.invite_id=="'"$B_IID"'" and .status=="invalid" and .invalid_reason=="role_changed" and .inviter_role==2)] | length == 1' "$BARE/logs/ln002-host-list.json" >/dev/null || echo "FAIL host view: B mismatch"
jq -e '[.[] | select(.invite_id=="'"$C_IID"'" and .status=="active" and .inviter_role==3 and .ttl_seconds==600)] | length == 1' "$BARE/logs/ln002-host-list.json" >/dev/null || echo "FAIL host view: C mismatch"
jq '[.[] | {invite_id,inviter_role,status,invalid_reason,ttl_seconds}]' "$BARE/logs/ln002-host-list.json"
# 收尾：正常停止裸服务端；删除 $SECRETS/bare 与 $BARE 临时凭据/数据（保留脱敏日志时先确认无密钥）：
kill -TERM "$(cat "$BARE/relay.pid")"; wait "$(cat "$BARE/relay.pid")" 2>/dev/null || true
```

期望汇总：管理员 5/5 轮 2 条（A replaced/replaced、B active；不含房主/同级管理员）；降玩家后玩家 6/6 轮 3 条（A replaced/replaced/admin 7d、B invalid/role_changed/admin 1d、C active/player/600s；仅自己历史）；房主 1 次 4 条（H active/host、A、B、C）；`invite show` 分别等于 B/C 当前 active 码；原始列表 JSON 永不出现 `code`/`key_hash`/`key`。`inviter_role` 等字段名以实际 `--json` 输出为准；若某字段命名不同但语义等价，请在报告中列实际字段并做等价断言。**若任何一次性调用（不经重试）出现空/遗漏/旧码错误状态 → LN-002 回归失败 P0。** 退出码非 0 或 `FAIL ...` 行任一出现即不得判通过。

### A5. QA04 重启压力、raw restart 与整体稳定性（P0）

```bash
cd "$ROOT"
# LN-003 继承项：修复后的同一屏障用例必须稳定全过（20、50 必跑；200 时间允许必跑）：
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=20 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-count20.log"   # 期望 20 PASS / 0 FAIL
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-count50.log"   # 期望 50 PASS / 0 FAIL
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=200 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-count200.log" # 期望 200 PASS / 0 FAIL；预计数分钟
# 其余 restart/接管/断线相关测试抽查（各 10 轮；至少跑 raw-only 两项，建议全部 6 个）：
go test ./tests/ -run '^(TestQA04_PersistenceServer|TestQA03_FingerprintBindingServer|TestQA04_HostDisconnectKeepsNetworkServer|TestQA04_ClientHostTakeoverReplaced|TestQA04_HostTakeoverAndOpenValidationServer|TestQA03_FingerprintChangedDetectedOnReconnect)$' -count=10 -v 2>&1 | tee "$WORK/run/logs/restart-other-count10.log"
# v0.2.3 新增 QA UDP 重连回归在真实 Linux 上多轮（非 race；-race 版本见 A3.2）：
go test ./tests/ -run '^TestQA05_V023MemberReconnectUDPRecovery$' -count=20 -v 2>&1 | tee "$WORK/run/logs/qa-v023-udp-count20.log"
# 整体再跑（A2 已跑 -count=2 -shuffle=on；可再 -count=1 或 -count=3；显式 -count 禁缓存）：
go test ./tests/ -count=1 2>&1 | tee "$WORK/run/logs/qa-tests-again.log"
```

记录每项退出码、`ok` 行与耗时、PASS/FAIL 数量（`grep -c '^--- PASS'` 或 `go test -json` 摘要）；`-count=200` 因环境时间确实不足未跑时记 `NOT RUN（时间不足）` 与已完成档位，不得虚报。失败时保留**全部** `--- FAIL` 行（测试名/子测试/时间戳/错误输出）与复现命令。任何 QA04 失败（尤其回显 EOF/强制关闭/超时）按 P0 缺陷记录，写明 `-count`、是否 `-race`、内核/CPU/负载；不要用增加 sleep/降低并发/修改断言来“修复”测试。v0.2.3 的 `tests/` 已审计固定 sleep 与共享 deadline，若仍出现与负载相关的超时，按测试缺陷记录并附完整诊断，不要归咎于“机器慢”。

---

## 4. 阶段 B：Docker / Compose 8443/udp 实机（P0；无 Docker/权限则如实 `NOT RUN`/`BLOCKED`）

> 目的：确认 v0.2.3 镜像版本元数据、服务端产品行为（与 v0.2.2 相同的服务端逻辑）与 v2 持久化/握手/角色邀请冒烟在真实 Linux Docker 上正常，并补测 v0.2.0→v0.2.3 保数据升级。**不要求**重演 v0.2.0 历史任务书的全部 E2E 矩阵。推荐复制源码到一次性 `$WORK/docker-src` 以免污染 `$ROOT`；**不要把测试生成的密钥/配置写回源码树**。以下命令沿用 `$WORK/$SECRETS/$COMPAT/$ROOT/$OLDROOT/$BIN`。Docker 完整逐条脚本与脱敏细节可参考历史 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) §4 的 B1–B4（把版本期望改为 `0.2.3`/`2.0.3`、旧版仍为 `0.2.0`；本文命令为 v0.2.3 要点）。

### B1. 构建镜像与版本（P0）

```bash
mkdir -p "$WORK/docker-src" "$WORK/run/logs"; chmod 700 "$SECRETS"
SRC="$WORK/docker-src/src"; cp -a "$ROOT" "$SRC"          # 一次性副本；$ROOT 保持只读
cd "$SRC/deploy"
docker compose build 2>&1 | tee "$WORK/run/logs/docker-build.log"     # Dockerfile 默认 ARG VERSION=0.2.3
docker run --rm gamelink-server:local version 2>&1 | tee "$WORK/run/logs/docker-version.txt"
# 期望精确：gamelink-server 0.2.3 (protocol v2)
```

记录镜像 ID、`docker compose build` 的 `VERSION/ARG` 证据（Dockerfile 默认 `0.2.3`）、镜像内 `/usr/local/bin/gamelink-server version`。若仍显示旧版本：检查是否复用了旧标签/缓存（`docker compose build --pull --no-cache` 后重试），仍不对按 P0 缺陷记录。无法拉取基础镜像/无网络/无 Docker 权限 → `BLOCKED（环境）`；若 `Dockerfile` 本身构建错误/版本不对/健康检查失败 → 按缺陷记录。

### B2. 全新数据卷初始化、启动、健康、加固与监听（P0）

```bash
DC="$SRC/deploy"
mkdir -p "$DC/data"; sudo chown -R 65532:65532 "$DC/data"; sudo chmod 700 "$DC/data"
( umask 077; cd "$DC"; docker compose run --rm gamelink-server init --listen 0.0.0.0:8443 > "$SECRETS/docker-init.out" 2> "$WORK/run/logs/docker-init.err" )
DOCKER_HOST_KEY=$(grep -oE 'glhost_[a-z0-9]+' "$SECRETS/docker-init.out" | head -n1)
DOCKER_FP=$(grep -oE '[0-9a-f]{64}' "$SECRETS/docker-init.out" | head -n1)
test "${#DOCKER_HOST_KEY}" -ge 59 && test "${#DOCKER_FP}" -eq 64 && echo "docker init secrets captured (not printed)"
sudo jq '{version,listen,state_file}' "$DC/data/server.json"      # 期望 version=2, listen=0.0.0.0:8443, state_file=data/state.json（路径以实际配置为准）
( cd "$DC"; docker compose up -d ); sleep 8
( cd "$DC"; docker compose ps )                                    # 期望 Up (healthy)；仍 starting 再等并记录；仍不 healthy 记 FAIL
( cd "$DC"; docker compose exec gamelink-server /usr/local/bin/gamelink-server healthcheck ); echo "health exit=$?"   # 期望 exit 0
sudo ss -lunp | grep -F ':8443' | tee "$WORK/run/logs/docker-ss-udp.txt"     # 期望仅 gamelink-server 的 UDP *:8443 监听
sudo ss -lunpt | grep -F ':8443' || true                                     # 不应有 gamelink-server TCP 监听
docker inspect gamelink-server --format 'user={{.Config.User}} readonly={{.HostConfig.ReadonlyRootfs}} network={{.HostConfig.NetworkMode}} capdrop={{json .HostConfig.CapDrop}} capadd={{json .HostConfig.CapAdd}} sec={{json .HostConfig.SecurityOpt}}' | tee "$WORK/run/logs/docker-inspect.txt"
# 期望 user=65532:65532、readonly=true、network=host、CapDrop [ALL]、CapAdd []/null、SecurityOpt 含 no-new-privileges:true（容器名以实际 compose 为准）
( cd "$DC"; docker compose logs --tail=60 ) 2>&1 | tee "$WORK/run/logs/docker-logs.txt"
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/docker-logs.txt" || true)"; done   # 期望 0；另确认日志显示版本 0.2.3、监听 0.0.0.0:8443
```

若 `healthy` 一直不健康/`bind: permission denied`：记录 `docker inspect --format '{{json .State.Health}}'`、日志和配置；常见原因是 `init` 漏 `--listen 0.0.0.0:8443`、数据目录属主不对或旧 v1 残留。**不要**加 `cap_add`/`privileged`/root/`ports:` 来“修好”；环境问题标 `BLOCKED`，产品/模板问题按缺陷记录。

### B3. 真实 CLI 2.0.3 握手、建房、角色/邀请与 v2 持久化冒烟（P0）

宿主机用 `$BIN/gamelink-client`（2.0.3）与独立一次性数据目录 `$WORK/run/docker/{host,member}`；host 网络下容器监听宿主 `127.0.0.1:8443`。所有 `invite new/show` 明文只写 `$SECRETS/docker/`（`mkdir -p "$SECRETS/docker"; chmod 700 "$SECRETS/docker"`）。若新 shell：`DC="$WORK/docker-src/src/deploy"`、`C="$BIN/gamelink-client"`、`S="127.0.0.1:8443"`、`DH="$WORK/run/docker/host"`、`DM="$WORK/run/docker/member"`。

```bash
mkdir -p "$WORK/run/docker/logs" "$SECRETS/docker"
"$C" --data-dir "$DH" host add --server "$S" --host-key "$DOCKER_HOST_KEY" >/dev/null
"$C" --data-dir "$DH" --json host trust --server "$S" --fingerprint "$DOCKER_FP" --yes > "$WORK/run/docker/trust.json"   # confirmed=true
"$C" --data-dir "$DH" --json host create --server "$S" --name "Docker Smoke 023" > "$WORK/run/docker/host-create.json"
DNID=$(jq -r .network_id "$WORK/run/docker/host-create.json"); test "${#DNID}" -eq 32 && echo "docker NID captured"
( umask 077; "$C" --data-dir "$DH" --json invite new --network "$DNID" --ttl 1d > "$SECRETS/docker/h-inv.json" )
DH_CODE=$(jq -r .code "$SECRETS/docker/h-inv.json")
"$C" --data-dir "$DM" --json import "$DH_CODE" > "$SECRETS/docker/member-import.json"
DMID=$(jq -r .my_member_id "$SECRETS/docker/member-import.json"); jq -e '.my_role == 4' "$SECRETS/docker/member-import.json" >/dev/null && echo "docker guest joined"
"$C" --data-dir "$DH" --json member role --network "$DNID" --member "$DMID" --role admin > "$WORK/run/docker/promote-admin.json"
( umask 077; "$C" --data-dir "$DM" --json invite new --network "$DNID" --ttl 7d > "$SECRETS/docker/m-inv-a.json" )
DA_IID=$(jq -r .invite_id "$SECRETS/docker/m-inv-a.json")
( umask 077; "$C" --data-dir "$DM" --json invite new --network "$DNID" --ttl 1d > "$SECRETS/docker/m-inv-b.json" )
DB_IID=$(jq -r .invite_id "$SECRETS/docker/m-inv-b.json")
# LN-002 额外冒烟：管理员 A(7d) 被 B(1d) 替换；一次性 invite list 立即完整
"$C" --data-dir "$DM" --json invite list --network "$DNID" > "$WORK/run/docker/ln002-admin.json"
jq -e 'length == 2' "$WORK/run/docker/ln002-admin.json" >/dev/null && jq '[.[] | {invite_id,status,invalid_reason,inviter_role}]' "$WORK/run/docker/ln002-admin.json"
grep -Eic 'key_hash|"code"|"key"' "$WORK/run/docker/ln002-admin.json" || true   # 期望 0；且不含房主记录
( cd "$DC"; docker compose restart ); sleep 5
for i in $(seq 1 30); do st=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{end}}' gamelink-server 2>/dev/null || true); [ "$st" = healthy ] && break; sleep 1; done; echo "after restart health=$st"
"$C" --data-dir "$DM" --json member list --network "$DNID" > "$WORK/run/docker/member-list-after.json"
jq -e '.[] | select(.member_id=="'"$DMID"'") | .role == 2' "$WORK/run/docker/member-list-after.json" >/dev/null && echo "role admin persisted after restart"
"$C" --data-dir "$DM" --json invite list --network "$DNID" > "$WORK/run/docker/ln002-admin-after.json"
jq -e 'length == 2' "$WORK/run/docker/ln002-admin-after.json" >/dev/null && echo "invite history persisted after restart"
STATE_DOCKER=$(sudo find "$DC/data" -maxdepth 3 -name state.json | head -n1)
sudo stat -c '%U:%G %a %s %n' "$STATE_DOCKER"      # 期望 65532:65532、600
sudo jq '{version, networks: (.networks|length), members: [.networks[].members[]|{role}], invites: [.networks[].invites[]|{status, has_hash: (.key_hash != null)}]}' "$STATE_DOCKER" | head -n 40
# 期望 version=2；网络仍在；成员 role=2；邀请记录仍在且含哈希标记（不打印 key_hash 值）
sudo grep -E 'GLI2-|glhost_|PRIVATE KEY|"code"' "$STATE_DOCKER" >/dev/null 2>&1; echo "plaintext-in-state grep exit=$?"   # 期望非 0（无命中）
```

记录所有退出码与断言；若 `docker compose restart` 后不健康/状态丢失/角色未持久化/邀请历史缺失，按 P0 记录（先确认 compose 卷挂载与 `state_file` 路径正确）。若日志/状态出现明文密钥或邀请码，按高优先级安全缺陷记录。正常结束：`(cd "$DC"; docker compose down)`；确认无遗留容器监听 8443；删除 `$SECRETS/docker` 与 `$WORK/run/docker` 临时凭据/数据。

### B4. 必测项：v0.2.0→v0.2.3 保数据升级（Docker 8443/udp；使用随附 v0.2.0 兼容输入）

> **目标**：用**真实 v0.2.0 旧镜像**在全新数据目录上初始化并创建 v0.2.0 的网络/成员/角色/邀请/隧道，保留 `server.json`、`certs/`（证书与私钥）、`state.json`，**不重新 `init`**、不删除数据目录，直接替换为 v0.2.3 镜像启动，验证版本、监听、原数据、旧邀请码可导入、state v2 与无数据丢失。**B4 是必测项**；只有兼容输入缺失/校验失败、或 Docker 环境不可用才记 `BLOCKED`/`NOT RUN` 并说明原因，且整体不得写成完整 PASS。**不得用 v0.2.3 二进制冒充旧版，也不得用伪造的旧 `state.json` 代替真实 v0.2.0 写出的数据。** 使用独立数据目录与独立容器名（如 `gamelink-upgrade-v020`/`gamelink-upgrade-v023`），不要复用 B2/B3 的容器或卷；结束清理自己创建的容器与数据目录。

**步骤要点**：

1. **旧版构建**：在 `$WORK/upgrade/old-src` 复制 `$OLDROOT`（只读来源，不改版本常量）；`cd old-src/deploy && docker compose -f docker-compose.yml build -t gamelink-server:0.2.0-old`（或 `docker build --build-arg VERSION=0.2.0 -f deploy/Dockerfile -t gamelink-server:0.2.0-old .`）；`docker run --rm gamelink-server:0.2.0-old version` **期望精确 `gamelink-server 0.2.0 (protocol v2)`**。另从 `$OLDROOT` 构建旧 CLI 到 `$WORK/upgrade/bin/gamelink-client-0.2.0`，`--version` 期望 `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`。
2. **旧数据生成**：用一次性数据目录 `$UD="$WORK/upgrade/docker-data"`（`chown 65532:65532`、`chmod 700`），用旧镜像以与 B2 相同的加固参数（host 网络、只读根、非 root、`cap_drop: [ALL]`、无 `cap_add`、挂载 `$UD` 为数据目录、同一 8443/udp）`init --listen 0.0.0.0:8443`；用旧 CLI 创建房主 + 访客入网 → 提升管理员 → 管理员生成 A(7d) 再 B(1d)（A `replaced/replaced`，B `active`）→ 房主创建自有 TCP 隧道（回环外端口如 39021）；记录脱敏基线元数据（`version`、网络数、成员角色、邀请状态、隧道参数，不打印哈希/明文）。
3. **替换启动**：正常停止旧容器（SIGTERM，先备份 `$UD` 到 `$WORK/upgrade/docker-data-backup`，700）→ 从 `$ROOT` 的 `deploy/` 构建 `gamelink-server:0.2.3-new`（`--build-arg VERSION=0.2.3`，不覆盖旧镜像）→ **用同一 `$UD`**、相同的配置/证书/私钥/状态启动新镜像（不重新 `init`、不删除数据）→ `docker run --rm gamelink-server:0.2.3-new version` 期望 `gamelink-server 0.2.3 (protocol v2)`；运行中容器 `version` 同；`healthy`、`healthcheck` exit 0、加固属性与 B2 相同、`ss` 仅 UDP 8443。
4. **数据保持核对**：`server.json`/证书/私钥哈希与升级前一致（未重新 `init`；`state.json` 可能因正常落盘变化，以内容元数据为准）；`state.json` `version=2`、原网络/成员（role=admin）/邀请历史（A replaced、B active）/隧道仍在；日志/状态无明文密钥/邀请码/载荷。
5. **旧码仍可导入**：用全新 v0.2.3 CLI 数据目录与**不同合成指纹**（`sudo unshare -u` 改变命名空间内主机名，或一次性 Docker 容器 `--hostname`，或第二台测试机）导入旧的仍有效邀请码 B（或房主另发的一张旧有效码）→ 期望成功作为**访客**加入升级后的网络（不是 `FINGERPRINT_IN_USE`/`INVITE_INVALID`）；若三种独立指纹方式都不可用，该子项记 `BLOCKED/NOT RUN` 并说明，不写成导入成功。
6. **可选但推荐**：升级后由房主/管理员以真实 CLI 新建或启用一条 UDP 隧道，在宿主回环用两个不同合成指纹/或 QA 的 `TestQA05_V023MemberReconnectUDPRecovery`（已覆盖真实客户端重连 UDP）对照；本项目“CLI 一次性命令不能保持双端在线联机”，UDP 重连数据面主要由 A2/A3 的 `tests`/`client` 在 Linux 上覆盖，报告如实说明分工。若时间允许，可用两份独立数据目录（不同 DNS namespace 主机名产生不同合成指纹）分别 `run` 客户端（不同目录可同时运行）做房主/成员 UDP 回显冒烟，但不列为 P0。
7. **清理**：停止/删除自己创建的升级容器与临时镜像（保留需回传的脱敏日志）；删除 `$WORK/upgrade`（含旧数据备份、旧 CLI 凭据数据）；不把旧数据/凭据附入报告。

**B4 判定**：兼容输入 `COMPAT-SHA256SUMS` 实际收到行全部 OK；旧镜像由 v0.2.0 兼容输入构建且版本 `0.2.0`；旧数据确由 v0.2.0 生成（含网络/成员 admin/邀请/隧道）；未重新 `init`、未删数据目录；v0.2.3 版本/健康/加固/仅 UDP 8443；原网络/成员/角色/邀请历史/隧道保留；旧有效邀请码以不同合成指纹成功导入为访客；state `version=2`、元数据一致、无明文泄漏、无数据丢失。仅环境/兼容输入缺失才 `BLOCKED/NOT RUN`（整体不得完整 PASS），否则任何不满足为 P0 兼容缺陷。

---

## 5. 阶段 C：systemd 原生 443/udp 实机（P0；无 systemd/权限/一次性主机则如实 `NOT RUN`/`BLOCKED`）

> 仅在**一次性测试机/非生产主机**执行；已有生产数据的机器不做。详细脱敏脚本可参考历史 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) §5（版本期望改为 `0.2.3`/`2.0.3`，旧版仍 `0.2.0`）。以下为 v0.2.3 要点命令。

### C1. 构建/安装 0.2.3、初始化与权限收尾（P0）

```bash
cd "$ROOT"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.3" -o "$BIN/gamelink-server-linux" ./cmd/gamelink-server
sudo install -m 0755 "$BIN/gamelink-server-linux" /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version 2>&1 | tee "$WORK/run/logs/systemd-version.txt"     # 期望精确 gamelink-server 0.2.3 (protocol v2)
sudo useradd --system --home-dir /var/lib/gamelink --shell /usr/sbin/nologin gamelink 2>/dev/null || true
sudo install -d -o gamelink -g gamelink -m 0700 /var/lib/gamelink
sudo install -d -o root -g gamelink -m 0750 /etc/gamelink /etc/gamelink/certs
mkdir -p "$SECRETS/systemd"; chmod 700 "$SECRETS/systemd"
# 全新初始化（若 /etc/gamelink 已有旧测试配置/状态，先备份移走；不要对生产主机执行）：
sudo /usr/local/bin/gamelink-server init \
  --config /etc/gamelink/server.json --cert /etc/gamelink/certs/server.crt.pem --key /etc/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay" \
  > "$SECRETS/systemd/init.out" 2> "$WORK/run/logs/systemd-init.err"
sudo chown root:root "$SECRETS/systemd/init.out"; sudo chmod 600 "$SECRETS/systemd/init.out"   # 仅 root 可读；报告不引用原文
sudo chown gamelink:gamelink /etc/gamelink/certs/server.key.pem && sudo chmod 0600 /etc/gamelink/certs/server.key.pem
sudo chown root:gamelink /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem && sudo chmod 0640 /etc/gamelink/server.json
sudo chmod 0644 /etc/gamelink/certs/server.crt.pem
sudo grep -nE '"version"|"listen"|"state_file"' /etc/gamelink/server.json     # 期望 version=2, listen=0.0.0.0:443, state_file=/var/lib/gamelink/state.json
HOST_KEY=$(sudo grep -oE 'glhost_[a-z0-9]+' "$SECRETS/systemd/init.out" | head -n1)
FP=$(sudo grep -oE '[0-9a-f]{64}' "$SECRETS/systemd/init.out" | head -n1)
sudo test "${#HOST_KEY}" -ge 59 && sudo test "${#FP}" -eq 64 && echo "systemd init secrets captured (not printed)"
```

> 若初始化输出无法安全以 root 重定向到受保护文件，可用 `sudo -E` 调整 `$SECRETS/systemd` 属主后以当前用户接收，或写入仅 root 可读目录；**绝不可 tee 到普通日志**。测试结束删除临时 init 输出。

### C2. 单元安装、启动、健康、加固属性与监听（P0）

```bash
sudo install -m 0644 "$ROOT/deploy/gamelink-server.service" /etc/systemd/system/gamelink-server.service
sudo systemctl daemon-reload && sudo systemctl enable --now gamelink-server
sleep 3; systemctl is-active gamelink-server | tee "$WORK/run/logs/systemd-active.txt"    # 期望 active
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json; echo "health exit=$?"   # 期望 0
sudo journalctl -u gamelink-server -n 80 --no-pager 2>&1 | tee "$WORK/run/logs/systemd-journal.txt"   # 应含版本 0.2.3/监听 0.0.0.0:443；不含密钥/明文载荷/PRIVATE KEY
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/systemd-journal.txt" || true)"; done    # 期望 0
sudo ss -lunp | grep -F ':443' | tee "$WORK/run/logs/systemd-ss-udp.txt"    # 期望仅 gamelink-server UDP 0.0.0.0:443
sudo ss -lunpt | grep -E 'gamelink-server.*:443' || true                    # 不应有 TCP 443 监听
systemctl show gamelink-server -p User -p Group -p AmbientCapabilities -p CapabilityBoundingSet -p NoNewPrivileges -p ProtectSystem -p StateDirectory -p ReadWritePaths --no-pager | tee "$WORK/run/logs/systemd-show.txt"
# 期望 User/Group=gamelink、AmbientCapabilities/CapabilityBoundingSet 仅 CAP_NET_BIND_SERVICE、NoNewPrivileges=yes、ProtectSystem=strict、StateDirectory=gamelink、ReadWritePaths=/var/lib/gamelink
```

若 active 失败：保留 `systemctl status --no-pager -l`、`journalctl -u gamelink-server -n 100 --no-pager` 与 `ss` 输出；常见原因：443 被占用、单元路径/权限不符、`init` 漏 `--listen 0.0.0.0:443`。按环境/产品/模板原因区分并如实记录。**不要**改单元为 root/CAP 放宽来通过。

### C3. systemd 版真实 CLI 2.0.3 冒烟：握手/建房/角色/邀请 + 重启持久化（P0）

宿主机用 `$BIN/gamelink-client`（2.0.3）；`S=127.0.0.1:443`；数据目录 `$WORK/run/systemd/{host,member}`；凭据只进 `$SECRETS/systemd/`（`SH="$WORK/run/systemd/host"`、`SM="$WORK/run/systemd/member"`、`C="$BIN/gamelink-client"`）。

```bash
mkdir -p "$WORK/run/systemd/logs" "$SECRETS/systemd"; chmod 700 "$SECRETS/systemd"
"$C" --data-dir "$SH" host add --server "$S" --host-key "$HOST_KEY" >/dev/null
"$C" --data-dir "$SH" --json host trust --server "$S" --fingerprint "$FP" --yes > "$WORK/run/systemd/trust.json"     # confirmed=true
"$C" --data-dir "$SH" --json host create --server "$S" --name "Systemd Smoke 023" > "$WORK/run/systemd/host-create.json"
SNID=$(jq -r .network_id "$WORK/run/systemd/host-create.json"); test "${#SNID}" -eq 32 && echo "systemd NID captured"
( umask 077; "$C" --data-dir "$SH" --json invite new --network "$SNID" --ttl 1d > "$SECRETS/systemd/h-inv.json" )
SH_CODE=$(jq -r .code "$SECRETS/systemd/h-inv.json")
"$C" --data-dir "$SM" --json import "$SH_CODE" > "$SECRETS/systemd/member-import.json"
SMID=$(jq -r .my_member_id "$SECRETS/systemd/member-import.json"); jq -e '.my_role == 4' "$SECRETS/systemd/member-import.json" >/dev/null && echo "systemd guest joined"
"$C" --data-dir "$SH" --json member role --network "$SNID" --member "$SMID" --role admin > "$WORK/run/systemd/promote-admin.json"
( umask 077; "$C" --data-dir "$SM" --json invite new --network "$SNID" --ttl 7d > "$SECRETS/systemd/m-inv-a.json" )
( umask 077; "$C" --data-dir "$SM" --json invite new --network "$SNID" --ttl 1d > "$SECRETS/systemd/m-inv-b.json" )
"$C" --data-dir "$SM" --json invite list --network "$SNID" > "$WORK/run/systemd/ln002-admin.json"
jq -e 'length == 2' "$WORK/run/systemd/ln002-admin.json" >/dev/null && jq '[.[] | {status,invalid_reason,inviter_role}]' "$WORK/run/systemd/ln002-admin.json"
grep -Eic 'key_hash|"code"|"key"' "$WORK/run/systemd/ln002-admin.json" || true   # 期望 0
sudo systemctl restart gamelink-server; sleep 3; systemctl is-active gamelink-server
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json; echo "post-restart health exit=$?"
"$C" --data-dir "$SM" --json member list --network "$SNID" > "$WORK/run/systemd/member-list-after.json"
jq -e '.[] | select(.member_id=="'"$SMID"'") | .role == 2' "$WORK/run/systemd/member-list-after.json" >/dev/null && echo "role persisted after systemctl restart"
"$C" --data-dir "$SM" --json invite list --network "$SNID" > "$WORK/run/systemd/ln002-admin-after.json"
jq -e 'length == 2' "$WORK/run/systemd/ln002-admin-after.json" >/dev/null && echo "invite history persisted after systemctl restart"
sudo stat -c '%U:%G %a %s %n' /var/lib/gamelink/state.json       # 期望 gamelink:gamelink 600；/var/lib/gamelink 700
sudo jq '{version, networks: (.networks|length), members: [.networks[].members[]|{role}], invites: [.networks[].invites[]|{status, has_hash: (.key_hash != null)}]}' /var/lib/gamelink/state.json | head -n 40
# 期望 version=2、网络/成员 role=2/邀请仍在；state.json 原文不得含 GLI2-/glhost_/PRIVATE KEY/"code"（grep 期望非 0）：
sudo grep -E 'GLI2-|glhost_|PRIVATE KEY|"code"' /var/lib/gamelink/state.json >/dev/null 2>&1; echo "plaintext-in-state grep exit=$?"
```

记录每个退出码/断言；若 `systemctl restart` 后不健康/状态丢失/角色未持久/邀请历史缺失 → P0；若状态/日志出现明文密钥/邀请码 → 高优先级安全缺陷。C1–C3 结束（一次性机）先 `sudo systemctl disable --now gamelink-server`，清理测试单元与 `/etc/gamelink`、`/var/lib/gamelink`、`$SECRETS/systemd`、`$WORK/run/systemd` 临时数据，再开始 C-upgrade。

### C4（C-upgrade）. 必测项：systemd 原生 v0.2.0→v0.2.3 保数据升级（使用同一 v0.2.0 兼容输入）

> **目标**：在一次性 systemd 测试机上用随附兼容输入真实构建 v0.2.0 旧二进制，全新 `init` 并创建旧数据（网络/成员/管理员角色/邀请/隧道），保留 `/etc/gamelink`（`server.json`、`certs/server.crt.pem`、`certs/server.key.pem`）与 `/var/lib/gamelink/state.json`，**仅替换 `/usr/local/bin/gamelink-server` 为 v0.2.3** 后 `systemctl start`（不重新 `init`、不删除状态），验证与 B4 同型的版本/监听/数据/旧邀请码导入/state v2/无丢失。**C-upgrade 是必测项**；无 systemd/无权限/无一次性主机/兼容输入缺失或校验失败 → `NOT RUN`/`BLOCKED` 并写明原因，整体不得写成完整 PASS。**不得对已有生产数据的主机执行。**

**步骤要点**（脱敏细节同历史任务书 §5 C4）：

1. 从 `$OLDROOT` 构建旧二进制到 `$WORK/upgrade/bin/gamelink-server-0.2.0`（`-X main.version=0.2.0` 或默认，期望 `gamelink-server 0.2.0 (protocol v2)`）与旧客户端 `gamelink-client-0.2.0`（期望 `2.0.0 (gamelink/2, ALPN gamelink/2)`）。
2. 安装旧二进制到 `/usr/local/bin/gamelink-server`，清理后全新 `init`（同 C1 路径与 `--listen 0.0.0.0:443`），做权限收尾、安装 `deploy/gamelink-server.service`、`daemon-reload`、启动并确认 active/health/仅 UDP 443/加固属性（旧版单元为当前仓库单元；旧版二进制应与当前单元兼容，若因旧版差异失败先核对是否误用新版二进制/路径，再如实记录）。
3. 用旧 CLI（2.0.0）创建：房主建房 → 成员入网访客 → 提升管理员 → 管理员生成 A(7d)/B(1d)（A replaced、B active）→ 房主建一条 TCP 隧道；记录脱敏基线（state `version=2`、网络数、成员 role、邀请状态、隧道参数、配置/证书/私钥哈希）。
4. 正常停止旧服务（SIGTERM）；**不删除 `/etc/gamelink`、`/var/lib/gamelink/state.json`，不执行 `init`**；从 `$ROOT` 构建 v0.2.3 二进制（`-X main.version=0.2.3`，默认也是 `0.2.3`），`sudo install -m 0755 … /usr/local/bin/gamelink-server`；`/usr/local/bin/gamelink-server version` 期望 `gamelink-server 0.2.3 (protocol v2)`；`systemctl start gamelink-server`（若单元内容与旧版一致无需重装；否则在核对基线后仅按 `$ROOT/deploy/gamelink-server.service` 更新单元并记录）。
5. 核对：active、`healthcheck` exit 0、仅 UDP 443、`systemctl show` 加固属性、`/etc/gamelink` 配置/证书/私钥哈希未变（指纹不变）、`state.json` 属主 `gamelink:gamelink` 0600 且 `version=2`、原网络/成员（role=admin）/邀请（A replaced、B active）/隧道仍在、无明文泄漏。
6. **旧码仍可导入**：用 v0.2.3 CLI 全新数据目录 + 独立合成指纹（`sudo unshare -u` 改变命名空间内主机名，或第二台测试机；不要用已有成员目录/同指纹）导入旧有效邀请码 B → 成功作为访客加入升级后网络；若无法获得独立指纹，该子项记 `BLOCKED/NOT RUN` 并说明。若 bash 需在修改主机名命名空间内运行完整 CLI，可参考：`sudo unshare -u sh -c 'hostname gl-upgrade-guest023; exec "$1" --data-dir "$2" --json import "$3"' sh "$C" "$GSD" "$B_CODE"`（输出重定向到 `$SECRETS`，`sudo chown -R "$(id -u):$(id -g)" "$GSD"` 交还数据文件属主；不要打印邀请码明文）。
7. **清理**：停止/禁用测试单元、`daemon-reload`、移除测试单元与 `/etc/gamelink`、`/var/lib/gamelink` 测试数据、删除 `$WORK/upgrade`（含旧数据备份与凭据）；确认无残留监听。

**C-upgrade 判定**：与 B4 同型（旧二进制由 v0.2.0 兼容输入构建且版本 `0.2.0`；旧数据确由 v0.2.0 生成；未重新 `init`、保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`；v0.2.3 版本/active/health/仅 UDP 443/加固属性；原网络/成员/角色/邀请/隧道保留；旧有效邀请码以独立指纹成功导入为访客；state v2、无明文、无丢失）。无 systemd/权限/兼容输入 → `BLOCKED/NOT RUN`，整体不得写完整 PASS。

---

## 6. 条件阶段 D：公网可达性与防火墙（推荐在真实云测试机执行；不修改生产主机）

- **推荐方式**：在一台**一次性真实云测试机**（非生产；优先空载、资源充足规格，见 §2.4）上部署 v0.2.3（Docker host 网络 8443/udp 或 systemd 443/udp），放行云安全组/防火墙仅所需 UDP 端口（如 `8443/udp` 或 `443/udp`）与受限 SSH；从**第二台外网主机**验证：UDP 端口可达（如发送 QUIC 初始包观察响应，或用 `gamelink-client --data-dir <临时空目录> preview/host trust --server <PUBLIC_IP>:8443 --fingerprint <已核对指纹>` 经公网探测并核对证书指纹；仅探测、不发送真实凭据）；确认其它端口（含 TCP 443/8443 及无关 UDP）不可达；确认 `ss -lunp` 只见预期 UDP 监听。
- 若同机条件允许，可作为额外观察（非 P0）：经公网/真实 NAT 用两台不同外网主机/vCPU 云主机运行 v0.2.3 客户端与回显目标，覆盖一次**多所有者 UDP/TCP 重连恢复**（玩家 UDP 隧道真实退出后同目录重开，请求者立即发送应回显）与初步弱网/丢包观察；记录公网 RTT/丢包环境，不把单次公网观察夸大为“长稳”。
- 无第二台外网主机、无法控制云安全组或不允许部署测试机：`NOT RUN（条件不具备）`。**不得在未获授权的生产主机/生产防火墙上做任何修改或探测**；回环/本机健康检查/端口扫描猜测不等于公网可达，不得推断通过。地址仅用 `<PUBLIC_IP>:8443` 占位；报告不写真实公网 IP/域名。

---

## 7. 条件阶段 W：Windows 人工复核清单（v0.2.3 候选 exe）

> 若测试方同时可访问可交互 Windows 10 2004+/11 桌面 + WebView2 Runtime：用**隔离数据目录**（如 `$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-retest-v023'`）与随附/候选 `GameLink.exe` 逐项复核并记录 PASS/FAIL；无 Windows 桌面则报告中列 `NOT RUN（无 Windows 桌面，v0.2.3 exe 未启动）`，不得以 Linux/前端/Go 测试替代。**先核对 exe 实际 SHA-256/SHA256SUMS 与 PE 版本 0.2.3（固定 0.2.3.0）；不要绕过 SmartScreen 或使用来源不明 exe。** 候选 SHA-256 `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`（15,796,736 字节，约 15.06 MB，mtime `2026-12-25 17:19:31 +08:00`），最终以随附 `SHA256SUMS` 为准；旧 v0.2.2 `c321aa3e…2e71b` 与 v0.2.1 `e2ba25a3…7434` 仅历史。

1. **启动与版本**：exe 启动出现 WebView2 主窗口，无网络时真实空态、侧栏就绪；通知区出现 Game Link 图标；「关于」显示桌面 `0.2.3` / `gamelink/2`。若 SmartScreen 提示，不绕过；记录提示现象并停止该项或由维护者签名后另测。
2. **托盘基本交互**：左键单击/双击恢复/显示主窗口；右键菜单「显示主窗口 / 开启所有隧道 或 关闭所有隧道（无自有可操作隧道时置灰）/ 退出 Game Link」；真实联机中验证动态文案与「部分跳过/失败」摘要，确认锁/配额/访客保留不被绕过。
3. **关闭询问三态与记住选择**：「每次询问」点 X 弹询问框，默认焦点「最小化到托盘」；Esc 或点「最小化到托盘」隐藏，进程/连接/隧道继续；再次点 X 仍弹；勾选「不再询问，记住我的选择」+「最小化到托盘」→偏好变为最小化到托盘并重启后生效；或勾选 +「关闭客户端」→进程退出、托盘图标消失、偏好变为直接退出、重启后点 X 直接退出不弹窗。分别设「最小化到托盘」「直接退出」后验证；托盘「退出 Game Link」始终直退不二次确认。
4. **自动连接/重启恢复**：退出后同目录重启，服务器/固定指纹/建房密钥/网络档案恢复（启用且非终态网络在 autoConnect 开启时自动上线；终态不自动连）；任务栏最小化按钮是普通最小化，与托盘隐藏不同；偏好为每次询问/最小化到托盘时执行 Windows 关机或注销 → 应用直接退出、不弹询问框、不阻止关机。
5. **真实联机 + v0.2.3 UDP 重连恢复人工复核（必做）**：用 v0.2.3 服务端（Linux 或本地）→ 添加服务器/TOFU 核对/建网 → 管理员或玩家添加 UDP 隧道（以及一条 TCP 隧道作对照），本机回显目标可用任意临时 UDP/TCP 测试服务（合成本机端口）；第二台设备/VM 以不同硬件/合成环境导入为访客作请求者。**场景**：所有者（玩家/管理员）真实「退出 Game Link」或停止网络 → 请求者看到该 UDP/TCP 隧道离线 → 所有者用同一数据目录重开客户端并重新上线 → **请求者一旦看到隧道恢复 online 就立即发送 UDP（多次、含可选大包分片）**，应正常回显；随后再次发送 UDP 与 TCP 连接也应成功；重复 3 次以上并记录任何偶发失败/延迟。同时在所有者离线期间确认无回复、所有者重开后角色/成员 ID 保持。补充核对：UDP 大包（>约 1160 字节）分片、离线无回复、锁定/配额/访客保留不被托盘绕过、踢出终态/新码被拒、房主删除网络终态 `NETWORK_DELETED`、房主离线成员隧道仍可用等界面/日志语义（完整语义见历史 v0.2.0 阶段 W 与 README）。**LN-002 沿用**：管理员/玩家生成并替换多张邀请码，确认自己的邀请记录含 `replaced` 与 `active`；**真实退出客户端并用同一数据目录重启**后首屏「邀请码」记录立即完整（无须手动刷新/等待），管理员看到当前玩家/访客的可见记录且不含房主/同级管理员，玩家仅自己历史；角色降为玩家后旧码变为 `invalid/role_changed` 且旧码明文清除，玩家可生成 600 秒码。核对 UI 提示、toast、日志与上述语义一致，记录任何不一致（文案、状态标签、误禁用/误允许）。
6. **真实硬件指纹（可选）**：若可重置测试机，记录加入后 `config.json` 只有指纹哈希（不含原始分量）；改变硬件/重装后启动 → `FINGERPRINT_CHANGED` 终态、旧身份作废、不自动重连；新码可重新加入为访客；旧记录由房主移出后旧指纹拉黑。无法实际改硬件则注明“真实硬件变化未实跑，仅依赖 `tests/` 合成注入证据”。
7. **升级保留（可选人工抽检）**：若本机已有 v0.2.2/v0.2.1/v0.2.0 的旧数据目录，替换为 v0.2.3 exe 后同目录启动，核对服务器/固定指纹/建房密钥/网络档案/邀请历史/隧道恢复，无需重新导入。该项不能替代 Linux B4/C-upgrade 的实机升级验证。
8. **清理**：退出测试客户端/服务端，删除隔离数据目录与临时邀请码；测试凭据均一次性。

---

## 8. 判定规则、缺陷记录与报告格式

### 8.1 必过项（P0）与结论

- **A1/A2**：Linux 上构建/版本精确 `0.2.3`/`2.0.3`、`gofmt`/`vet` 干净；无 `.git` v0.2.3 归档副本 `go test -count=1 ./...` exit 0；`tests/ -count=1 -v` 全部顶层通过（编写时 37 个）且 LN-001 `GLFILE2` 运行分支实际 PASS、LN-002 两项实际 PASS、`TestQA05_V023MemberReconnectUDPRecovery` 实际 PASS、`TestQA04_ClientHostOfflineRestartAndDelete` 实际 PASS；`tests/ -count=2 -shuffle=on` exit 0（编写时期望约 74 PASS/0 FAIL）；`QA10` 的 `version_metadata_v023` PASS。
- **A3（最高优先，外部关闭依据）**：`CGO_ENABLED=1 go test -race -count=1 ./...` **连续至少 5 轮（建议更多）每轮** exit 0、0 `DATA RACE`/`WARNING`、0 FAIL；`client -race -run '^TestMultiOwnerTCPAndUDP$' -count=100` **100/100**；owner-ready `-race -count=100` **100/100**；`TestServerRestartAndClientRestartRecovery -race -count=20`（或 50）全 PASS；同步 3 测试 `-race -count=20` 全 PASS；client 全包 `-race -count=3 -shuffle=on` exit 0、0 race；建议项（新 QA 回归 `-race -count=50`、QA04 `-race`）如实记录实际档位；root 与普通用户下 Unix 属主测试实际 PASS。缺 gcc/cgo → A3 `BLOCKED`，整体不得写 PASS。
- **A4.4/A4.6**：管理员 5/5 一次性 `invite list` 立即 2 条（A replaced/replaced、B active，不含房主）；降玩家后 6/6 立即 3 条（A replaced、B invalid/role_changed、C active/player/600s，仅自己）；房主 4 条全含；`invite show` 匹配当前码；原始列表无密钥字段；无重试/额外刷新/sleep 才补齐。
- **A5**：QA04 压力 `-count=20` 与 `-count=50` 全 PASS，`-count=200` 全 PASS（确因时间/资源未跑须记 `NOT RUN` 并说明，不可虚报）；raw/接管/断线/指纹恢复抽查各 10 轮 PASS；新 QA UDP 回归 `-count=20` PASS（若执行）；整体 `tests` 稳定；任何 FAIL 未关闭 → 不得整体 PASS。
- **B1–B3**：镜像/运行时 `version`=`gamelink-server 0.2.3 (protocol v2)`；全新卷 `init --listen 0.0.0.0:8443`、`healthy`、`65532`/只读/host/`CapDrop=ALL`/无 `CapAdd`/`no-new-privileges`、`healthcheck` exit 0、`ss` 仅 UDP 8443；B3 握手/建房/角色/邀请冒烟、一次性 `invite list`、重启后角色/邀请仍持久且 `state.json` v2/0600/`65532`、无明文密钥/邀请码/载荷/原始指纹；日志无敏感且显示 0.2.3。
- **B4（v0.2.0→v0.2.3 保数据升级）**：兼容输入 `COMPAT-SHA256SUMS` 实际收到行全部 OK；旧镜像由 v0.2.0 兼容输入构建且版本 `0.2.0`；旧数据确由 v0.2.0 生成；未重新 `init`、未删数据目录；v0.2.3 版本/健康/加固/仅 UDP 8443；原网络/成员/角色/邀请历史/隧道保留；**旧有效邀请码用不同合成指纹成功导入为访客**；state `version=2` 且元数据一致、无明文泄漏、无数据丢失。仅环境/兼容输入缺失才 `BLOCKED/NOT RUN`（整体不得完整 PASS），否则任何不满足为 P0 兼容缺陷。
- **C1–C3**：0.2.3 二进制、`init`/权限收尾、`active`、`healthcheck` exit 0、仅 UDP 443、`gamelink` 非 root + 仅 `CAP_NET_BIND_SERVICE` + `ProtectSystem=strict` 等；C3 握手/建房/角色/邀请冒烟、`systemctl restart` 后健康/角色/邀请持久、`state.json` v2/0600/`gamelink` 属主、无明文敏感；日志无敏感且显示 0.2.3。环境无 systemd/无法安装 → C 标 `NOT RUN`/`BLOCKED` 并写明原因，整体不得写完整 PASS。
- **C-upgrade（v0.2.0→v0.2.3 保数据升级）**：与 B4 同型判据。无 systemd/权限/兼容输入 → `BLOCKED/NOT RUN`，整体不得写完整 PASS。
- **归档**：v0.2.3 `SHA256SUMS` 已收到文件全部 OK；v0.2.3 归档无 `.git`/无真实密钥/证书/状态/构建产物；兼容输入校验只走 `COMPAT-SHA256SUMS` 且未混入 v0.2.3 发布清单；完整性说明清楚。

### 8.2 非阻塞/条件项（如实报告）

- D 外部可达性（无条件/无授权测试机 → `NOT RUN`）；W Windows 人工（无桌面 → `NOT RUN`）；v0.2.2→v0.2.3 或 v0.2.1→v0.2.3 实机替换抽检（有旧产物/环境时可选；不能替代 B4/C-upgrade）；真实硬件指纹变化；`wails build` 重建（发布流程职责）；完整旧 v0.2 语义/多成员 CLI 实机演练（单机指纹限制；由 A2/A3 的 `tests/`、`client` Linux 运行与桌面/Windows 集成覆盖，若额外用 UTS/多机补测则记录）。**B4 与 C-upgrade 不是条件加分项**：在有 Docker/systemd 且兼容输入可用的前提下必须执行；因环境或输入缺失而无法执行时如实记 `BLOCKED/NOT RUN`，不得默认视为通过或省略。

### 8.3 结论判定

- 全部 P0 项 PASS → **PASS（Linux 聚焦复测范围）**，注明非 P0 `NOT RUN` 与替代证据（如“多成员 UDP 重连由 `client`/`tests` 在 Linux `-race` 通过，非 CLI 实机”）。任何 P0 FAIL → 整体 **FAIL**，按 §8.4 记缺陷并给最小复现。P0 因环境阻塞无法执行（无 Docker/无 systemd/无 gcc/无法 sudo/兼容输入缺失/交付未冻结）→ 对应阶段 `BLOCKED/NOT RUN`，整体只能写“已完成 X/Y 阶段，Z 因环境/交付未执行”，不得写成完整 PASS。
- **LN-R022-01 外部关闭判定**：仅当 A3.1 **至少 5 轮**连续全部 exit 0、0 DATA RACE、0 FAIL，且 A3.2a MultiOwner `-race -count=100` 100/100、A3.2b owner-ready `-race -count=100` 100/100、A3.2c restart `-race` 至少 20 轮全过、A3.2d/e 全过时，才可写 `LN-R022-01 closed（外部 Linux -race 实测）`；A3 未执行或被阻塞时只能写 `LN-R022-01 待外部 -race 复测`，不得写已由外部关闭或“外部 `-race` 已验证”。WSL2 本机结果、Windows 非 `-race` 结果与负向对照只作背景证据。
- **缺陷分类**：产品实现缺陷（客户端运行时/服务端/共享包）、测试代码/夹具缺陷、部署模板缺陷、升级兼容缺陷、文档与实现不一致、测试环境/交付问题（给依据）。

### 8.4 缺陷条目（每个 FAIL/异常一条；新缺陷不要复用已关闭的 LN-001/002/003/LN-R021-01；若 `-race` 仍复现 `TestMultiOwnerTCPAndUDP` UDP 回显超时，作为 **LN-R022-01 重新打开的 P0 缺陷**记录完整栈/轮次/日志/耗时/主机负载，不得另起无关编号淡化；若为其它测试不稳定，按测试缺陷记录）

```text
ID：LN-R023-xx（若为 LN-R022-01 复现则注明 LN-R022-01 reopened）
严重级别：blocker / high / medium / low / 环境阻塞
所属阶段与步骤：A1/A2/A3.1/A3.2/A3.3/A4.4/A4.6/A5/B1/B2/B3/B4/C1/C2/C3/C4/D/W …
组件与版本：gamelink-server 0.2.3 / client 2.0.3 / desktop 0.2.3 / deploy / docs / v0.2.0 兼容输入（旧版 0.2.0/2.0.0）
环境：OS、内核、nproc、内存、Go、gcc、Docker/Compose 或 systemd 版本、root/普通用户、CGO_ENABLED、是否虚拟化、是否并行负载
复现命令（脱敏）：……
期望结果：……（引用协议/文档章节或本任务书）
实际结果：……（错误码/退出码/关键日志/是否 DATA RACE/UDP 超时/attempts 诊断；不含真实密钥/邀请码/公网地址/本机用户名）
最小复现/频率：……（如 -count=100 中 n 次 / -race 完整第几轮/定向压力第几轮；出现轮次/时间戳/是否可重复）
证据文件：$WORK/run/logs/…（脱敏；不附原始凭据）
```

### 8.5 报告结构（交付 `retest-report-v0.2.3.md` 或等价文件）

1. **结论摘要**：总体 PASS/FAIL/部分（列明 P0 通过/失败/未执行数量）、是否建议放行、未实跑边界；**单独突出 A3：连续多轮完整 `-race` 每轮 exit/计数/耗时/DATA RACE 数，定向 MultiOwner/owner-ready/restart 结果，以及 LN-R022-01 外部关闭判定**；B4/C-upgrade 与 D/W 结果。
2. **环境与归档校验**：环境表（含是否虚拟化、是否空载、资源规格，说明测试主机建议的落实）；v0.2.3 `SHA256SUMS` 核对结果（各文件 OK/FAIL，是否含 exe 未在本机）；兼容输入 `COMPAT-SHA256SUMS` 核对结果与旧版来源核对（`0.2.0`/`2.0.0`/Dockerfile `0.2.0`）；解压路径/无 `.git`/无密钥核对；被测版本字符串（0.2.3/2.0.3）；明确说明两套清单未混用、兼容输入不在 v0.2.3 发布清单中。
3. **逐阶段结果表**：A1、A2、A3.1（**逐轮一行**）、A3.2a/b/c/d/e/f、A3.3、A4.4、A4.6、A5（QA04 各 `-count` 的 PASS/FAIL、耗时、是否 `-race`；新 QA UDP 回归各档）、B1–B3、B4、C1–C3、C-upgrade、D、W；每项 `PASS/FAIL/NOT RUN/BLOCKED` + 证据文件/关键断言（脱敏）。
4. **缺陷列表**：按 §8.4；观察/建议（非缺陷，如 QA 新回归日志中出现 `attempts=2` 但同轮成功）单列。
5. **未运行项与替代证据**：逐项说明原因与是否影响结论；不得把替代证据写成 CLI/实机/外部 `-race` 已通过。
6. **清理确认**：已停止/删除的进程、容器、服务、旧版镜像/二进制副本、旧数据备份、临时凭据/数据；测试机无残留监听。
7. **附件清单**：脱敏日志（`server-version.txt`、`client-version.txt`、`client-version-json.txt`、`go-test-all.log`、`qa-tests-v.log`、`qa-tests-shuffle.log`、`race-all-round-*.log`、`race-all-summary.txt`、`race-client-multiowner-udp-count100.log`、`race-client-owner-ready-count100.log`、`race-client-restart-count20.log`、`race-client-synced-count20.log`、`race-client-all-count3-shuffle.log`、`race-qa-v023-udp-count50.log`（若跑）、`owner-tests-*.log`、`qa04-fenced-count*.log`、`qa-v023-udp-count20.log`、`restart-other-count10.log`、`ln002-admin-*.json`、`ln002-player-*.json`、`ln002-host-list.json`、`docker-*.log/txt`、`upgrade-*`、`systemd-*.txt` 等）；**不要附 `$SECRETS` 中的 init/邀请明文文件、原始 `state.json`、旧数据备份或未脱敏日志**。

### 8.6 脱敏要求

- 不写真实公网 IP/域名、真实服务器地址、真实用户名/家目录绝对路径、真实硬件标识；用 `<PUBLIC_IP>`、`$WORK`、`$ROOT` 等占位。
- 不贴完整建房密钥（`glhost_...`）、完整邀请码（`GLI2-...`）、私钥/证书 PEM、DPAPI 密文、原始指纹分量；需要说明时写“已生成且仅存于受保护临时文件，已删除”或只写长度/错误码。
- 可记录 `state.json` 字段名/结构摘要、哈希前缀、测试名、退出码与错误码、PASS/FAIL 计数、`-race` 轮次与 DATA RACE 计数、UDP 诊断中不含密钥的 `attempts`/状态字段；不得附 `$SECRETS` 原文、原始 `invite new` JSON、旧数据备份或未脱敏 `tee` 日志。阶段 W 不写本机用户名/绝对路径/真实截图中的敏感信息。

---

## 9. 快速执行顺序与已知基线

1. 准备 `$WORK`/`$SECRETS`/`$COMPAT`（700）→ 先校验 v0.2.3 `SHA256SUMS` 并解压无 `.git` `$ROOT`（若清单仍为 v0.2.2 旧文件 → `BLOCKED（交付未冻结）`）→ 再单独校验 `COMPAT-SHA256SUMS` 并解压 `$OLDROOT`（仅兼容输入）→ 记录环境/完整性/是否空载与资源。两套清单不得混用。
2. 阶段 A：A1 构建/版本 → A2 `go test -count=1 ./...` / `tests -count=1 -v` / `tests -count=2 -shuffle=on` 并核对 LN-001/002、LN-R022-01 回归、`version_metadata_v023` → **A3 最高优先：连续至少 5 轮（建议 8–10 轮）完整 `-race ./...` + `client -race -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v` + owner-ready `-race -count=100` + restart `-race -count=20/50` + 同步 3 测试 `-race -count=20` + client 全包 `-race -count=3 -shuffle=on` +（建议）新 QA 回归 `-race -count=50` + root/普通用户属主（建议在空载资源充足的专用主机/runner 上尽早安排）** → A4.0 初始化/建房/成员访客/提升管理员 → A4.4 管理员一次性 `invite list`×5 → A4.6 降玩家/玩家一次性 `invite list`×6 + 房主视角 → 停裸服务端并清理 → A5 QA04 `-count=20`/`50`/`200` + 其他 restart 抽查 10 轮 + 新 QA UDP 回归 20 轮 + 整体 `tests` 复跑（可选 `-race` QA04 ×20）。
3. 阶段 B（Docker）：B1–B3 从 `$ROOT` 复制到一次性目录构建 v0.2.3 镜像 → 全卷 init/healthy/加固/healthcheck/ss/日志 → CLI 2.0.3 冒烟 + LN-002 管理员一次性 + `docker compose restart` 持久化 → 清理或保留到 B4 结束；**B4** 单独用 `$OLDROOT` 构建 `gamelink-server:0.2.0-old` 镜像与 0.2.0 CLI，在独立数据目录 `$UD` 上初始化/创建旧数据 → 停旧容器（不删卷/不 init）→ 构建 `gamelink-server:0.2.3-new` 并用同一 `$UD` 启动 → 核对 0.2.3/健康/加固/仅 UDP 8443/文件与元数据/旧有效邀请码独立指纹导入 → 清理自己创建的容器与 `$WORK/upgrade`。
4. 阶段 C（有 systemd）：C1–C3 从 `$ROOT` 构建 0.2.3 → 安装/初始化/权限/active/health/443/加固属性 → CLI 2.0.3 冒烟 + LN-002 + `systemctl restart` 持久化；**C-upgrade** 在一次性机上先清理 C 的测试数据 → 从 `$OLDROOT` 构建 0.2.0 旧二进制并全新 init/启动 → 用旧 CLI 创建旧数据 → 停服务，仅替换 `/usr/local/bin/gamelink-server` 为 0.2.3（不重新 init、保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`）→ 核对版本/active/health/仅 UDP 443/加固/文件哈希/旧数据/旧有效邀请码独立指纹导入 → 停用清理。
5. 阶段 D（条件，推荐真实云测试机 + 第二台外网主机）：UDP 可达/其它端口不可达/可选公网 UDP 重连观察；否则 `NOT RUN`。不修改生产主机。
6. 阶段 W（若有 Windows 桌面）：按 §7 复核 v0.2.3 候选 exe（`d08f2316…a5c9fc` / 15,796,736 字节 / PE 0.2.3/0.2.3.0），含多所有者 UDP 重连人工联机；否则 `NOT RUN`。
7. 清理临时凭据/数据/旧版副本/旧数据备份；按 §8 撰写脱敏 `retest-report-v0.2.3.md` 并交付。

**编写任务书时的仓库内已知结果（仅供参考；不代表外部 Linux 已实机验证）**：

- **独立 QA（`t4/qa-verify-023`）结论 PASS（Windows 本机可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围）**，详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §11。**WSL2 真实 `-race`**：`TestMultiOwnerTCPAndUDP -race -count=100` **100/100**（30.672s）；owner-ready `-race -count=100` **100/100**（18.046s）；`UDP|Relay|Restart -race -count=30 -shuffle` **90/90**；client 全包 `-race -count=5 -shuffle=on` **135/135**；`TestQA05_V023MemberReconnectUDPRecovery -race -count=50` **50/50**（250 次回显尝试 249 次首包、1 次同轮第 2 次发送成功）；server/pkg/cmd `-race` 全 ok；0 DATA RACE。负向对照：旧 `relay_session.go`（`d8f22be7…9227`）→ 新回归确定性 FAIL 4.21s；当前修复（`a2baa7ad…15fa`）通过。**WSL2 是同一开发机的虚拟化 Linux（20 vCPU），不是外部独立主机；本任务书要求的完整 `./...` 连续多轮 `-race` 在 WSL2 上未执行，且外部结果未知，必须由 A3 给出。**
- **Windows 原生（非 `-race`）**：`TestMultiOwnerTCPAndUDP -count=200` 200/200；owner-ready `-count=100` 100/100；`UDP|Relay|Restart -count=30 -shuffle` 90/90；client 全包 `-count=5 -shuffle=on` 135/135；根 `scripts/check.ps1` exit 0；`tests -count=2 -shuffle=on` **74 PASS/0 FAIL**（37 顶层×2，seed `1798191804187673800`，133.144s）；QA04 `-count=100` 500/500、最终代码 `-count=50` 250/250、raw 接管 `-count=20` 20/20；LN-002/QA09/QA10 PASS；桌面质量门 + 无缓存 Go 22 顶层 PASS（3 真实集成）；无 `.git` 262 文件副本 `tests` 36 PASS + 1 SKIP。**Windows 原生未启用 `-race`，不得写成 Windows `-race` 通过。**
- **`t6/release-v023` 最终快照复跑（Windows 原生，均非 `-race`；详见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md) §4）**：根 `scripts/check.ps1` exit 0（68.2s）；`desktop/scripts/check.ps1` exit 0（13.1s，vitest 7 文件 67/67）；桌面无缓存 Go **22 PASS/0 FAIL**；`tests -count=2 -shuffle=on` **74 PASS/0 FAIL**（37 顶层×2，seed `1798193828271589500`，126.936s）；client 定向 `TestMultiOwnerTCPAndUDP`/`TestOwnerRelayDeliversDuringAuthSnapshotWindow`/`TestServerRestartAndClientRestartRecovery` 各 `-count=100` **300 PASS/0 FAIL**（53.598s）；client 全包 `-count=5 -shuffle=on` **135 PASS/0 FAIL**（seed `1798193799585900300`）；QA04 全组 `-count=100` **500 PASS/0 FAIL**；`TestQA05_V023MemberReconnectUDPRecovery` 与 `TestQA05_MultiOwnerUDP` 各 `-count=20 -shuffle=on` **40 PASS/0 FAIL**；Linux 交叉 `build`/`vet`/10 包 `test -c`/arm64 `build` 全 exit 0（仅编译）；Windows `-race` 尝试 exit 2（无 gcc，如实记录）；最终文档后无 `.git` 副本、QA09/QA10 与文档自检见最终验收报告 §4.6。**这些 Windows 数字同样不得写成 `-race` 或外部 Linux 实机通过。**
- **v0.2.3 exe 候选**：15,796,736 字节 / SHA-256 `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc` / PE `0.2.3`（固定 `0.2.3.0`）、mtime `2026-12-25 17:19:31 +08:00`；`t3` 重建、`t4` 只读复核未启动；最终以冻结后随附 `SHA256SUMS` 为准。旧 v0.2.2 `c321aa3e…2e71b`（15,794,176 字节）与 v0.2.1 `e2ba25a3…7434` 仅历史。
- **交付/冻结状态**：`t6/release-v023` 已完成最终集成、最终快照复跑与清理（结论 PASS（Windows 可执行范围 + 本机 WSL2 Linux 真实 `-race` 证据范围），见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)）；`dist/` 现仅保留 `GameLink.exe` 候选，旧 v0.2.2 归档/旧 `SHA256SUMS`/旧交接/旧 `compat/` 已清理。v0.2.3 源码归档、新版 `SHA256SUMS`、`RETEST-HANDOFF-v0.2.3.md`、`dist/compat/` v0.2.0 兼容输入与 `COMPAT-SHA256SUMS` 由 captain 在冻结时生成。若你收到的交付仍缺 v0.2.3 归档/清单或兼容输入校验失败：分别记 `BLOCKED（交付未冻结）` 或 `BLOCKED（兼容输入缺失/校验失败）`，不得用 v0.2.2 归档/旧清单冒充 v0.2.3。实际交付以随附校验文件与交接说明为准。
- **外部未实跑、本任务书要求实机确认的项**：外部连续多轮完整 `-race` 与定向 UDP/owner-ready/restart `-race`（最高优先）、外部独立 Linux 全量 `tests` 与 `-race`、Docker 8443 v0.2.3、systemd 443 v0.2.3、**v0.2.0→v0.2.3 保数据升级（B4/C-upgrade）**、Unix 属主保留测试、`GLFILE2` 非 Windows 运行分支、真实硬件指纹变化、公网/WAN/NAT、真实桌面托盘/WebView2/关闭弹窗/OS 关机与 UDP 重连人工联机。不得把 Windows 结果、WSL2 本机结果或 Linux 交叉编译外推为外部实机/外部 `-race` 通过。
- 测试中若发现与协议/文档不一致，先核对当前 [`docs/protocol.md`](protocol.md)（契约，v0.2.3 未改）与 [`docs/client-v2-api.md`](client-v2-api.md)（§18 记录 LN-R022-01 修复）；仍不一致的按 §8 记录并要求实现方/文档方处理，**不要私自修改共享契约、实现或测试来迎合**。

---

*任务书结束。请在报告中逐项给出 PASS / FAIL / NOT RUN / BLOCKED 与可复核证据，并明确区分 v0.2.3 发布校验与 v0.2.0 兼容输入；感谢你的独立复测。*
