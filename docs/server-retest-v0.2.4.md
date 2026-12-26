# Game Link（鸽链）v0.2.4 服务端 Linux 聚焦复测任务书（A5 端口夹具长压、多轮完整 `-race` 回归与 0.2.4 实机冒烟；含 Windows 人工复核清单）
> **历史存档注记（v0.2.5 时添加，2026-12-27）**：本任务书针对 **v0.2.4**（服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`），仅作历史记录与 v0.2.4 的复测步骤参考；归档时 v0.2.4 自身的外部 A5/完整 `-race` 尚未见外部结果。**当前（v0.2.5）聚焦复测请使用 [`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)**：覆盖 v0.2.5 的 0.2.5 版本/旧协议兼容、离线扩展清单/签名/包校验（不依赖 GitHub 在线）、VLAN 房间/租约/广播组播转发/隔离/无出口、旧端口映射与 0.2.4 回归、LN-R024-01（QA06 `-count=200`）与 QA04 `-count=300/500` 长压、A3 多轮完整 `-race`（含扩展/VLAN 定向）、Docker/systemd 0.2.5 冒烟、扩展在线发布的 NOT RUN 边界；Windows 真实 Wintun/双机/UAC/防火墙/休眠归人工清单（M1–M8），仍为 NOT RUN。当前发布说明与证据见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本文中的版本期望（`0.2.4`/`2.0.4`）、exe 候选哈希、升级范围与判定规则不适用于 v0.2.5；v0.2.5 交付以随附 `SHA256SUMS` 与实际版本为准。下文正文保留 v0.2.4 原文。

> **交付对象**：能够登录/操作一台（或两台）Linux 测试机的测试 Agent 或工程师；以及可访问可交互 Windows 桌面会话的复核人员。本任务书自包含，不需要阅读先前对话；交付归档、校验方法、命令、验收标准与报告格式均在本文。
> **被测版本**：Game Link（鸽链）**`v0.2.4`**（**测试可靠性补丁**；协议 **`gamelink/2`**；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`；配置与状态 `version: 2`）。
> **任务书日期**：2026-12-25（Asia/Shanghai）。**报告交付**：`retest-report-v0.2.4.md`（或等价命名）。
> **任务性质**：v0.2.4 是 v0.2.3 的**测试可靠性补丁**，不是协议/功能版本，也**没有产品运行时改动**。相对 v0.2.3：服务端与客户端仅版本字符串/注释变化（`server/` 产品代码零改动）；桌面仅版本元数据、版本相关文案/测试期望与重建的 `exe`；功能改动集中在 `tests/`。协议 `gamelink/2`、`GLI2` 邀请码、v2 配置/状态、`GLFILE2` 测试回退、`GLDPAPI2` 生产密文、角色权限/中继/配额/安全语义、Docker `8443/udp` 与 systemd `443/udp` 全部沿用。
> **本版唯一产品级缺陷修复（实际在测试夹具）——LN-R023-01**：v0.2.3 外部 Linux 复测在 `TestQA04_ClientHostOfflineRestartAndDelete -count=200` 出现 1/200 失败 `CreateTunnel(player-tcp): PORT_CONFLICT`（旧 `freeTCPPort` 每次 `bind 127.0.0.1:0` 后立即 `Close()`，同一测试连续分配时 OS 复用同一端口，使 host 与 player 的外部端口重名；服务端按 `(协议, 外部端口)` 唯一规则正确拒绝）。v0.2.4 在 `tests/qa_port_allocator_test.go` 新增按**顶层测试作用域**隔离的 `qaTestPorts` 分配器：父/子测试共享、`t.Cleanup` 引用计数释放、TCP/UDP/排除项统一已用集合、命中已用/排除项即重试、耗尽明确报错、不长期占位；`freeTCPPort`/`freeUDPPort`/`freeUDPPortNotIn`/`reserveUDPAddr` 全部经分配器（保留原签名，既有 28 行调用点 / 40 次语法调用自动覆盖）；候选端口最终取自**非系统临时范围 `[20000, 29999]`**（随机起点、顺序探测、逐个真实 `bind 127.0.0.1` 验证空闲并跳过忙/wildcard 候选）。新增 7 个 `TestPortAllocator*` 顶层回归。**未弱化 `PORT_CONFLICT` 断言、未删除/跳过测试、未减少轮次、未新增固定 sleep、未放大回显超时。**
> **LN-R023-02（低风险产品边界/已知限制，非 v0.2.4 阻断；v0.2.4 不改产品运行时）**：Linux 上若请求者映射的 `external_port` 落在 OS 临时端口范围，所有者重连/`StartNetwork` 时新建的 QUIC 客户端 UDP socket（内核分配 wildcard `0.0.0.0:<临时端口>`）可能恰好选中刚被释放的同一端口；wildcard `0.0.0.0:P` 与特定地址 `127.77.x.y:P` 在 Linux 上互斥，导致请求者对 `127.77.x.y:P` 的重新监听持续 `bind: address already in use` 直到该 QUIC socket 关闭（QA 实测 >10s 不恢复；`127.0.0.1:P` 与 `127.77.x.y:P` 可共存）。Windows 探针显示 wildcard 与 `127.0.0.1:P`/`127.77.54.1:P` 可共存，**该失败在 Windows 未复现**。v0.2.4 仅在 `tests/` 侧规避（夹具端口移出临时范围）+ 文档引导：`external_port` 避开 Linux 默认临时范围 `32768–60999` 与 Windows 默认临时范围 `49152–65535`，优先 `8443`/`443` 等固定低位端口或 `20000–29999` 等非临时范围；若所有者重连后请求者映射持续不可用，检查客户端 `ListenErrors`/`listen_errors` 含 `address already in use` 时可重启请求者客户端释放冲突 socket 或更换 `external_port`。**请勿把 LN-R023-02 写成 Windows 已复现或产品运行时已修复；它不阻断本版，但若 0.2.4 外部测试在新夹具下仍复现 `PORT_CONFLICT` 或 `ListenErrors` 导致回显失败，按 §8 记新缺陷/重开并保留完整诊断。**
> **独立 QA 在 `tests/` 同步强化（v0.2.4 的一部分，测试代码）**：`qaWaitTunnelsReady`/`qaTunnelDiag`（公开快照：所需隧道全部 `Enabled&&Online` 且 `len(ListenErrors)==0`，超时输出完整诊断）；QA04 在服务端重启后等待四端各自快照的全部 5 条隧道就绪、`admin StopNetwork→StartNetwork` 后等待 admin 自身与 guest 快照的 admin TCP+UDP 两项 online 且无 `ListenErrors`；`TestQA05_MultiOwnerUDP` 四位请求者分别等待其快照中全部 3 条 UDP 隧道就绪；`udpEchoVia` 保持 8s/350ms/60ms 仅增加 attempts 与诊断；`udpRoundTripVia` 原只检查 `err`（超时返回 `ok=false, err=nil` 会被静默放过），现改为 `err != nil` 或 `!ok` 均 fatal。**复测中任何 `ListenErrors`（如 `bind: address already in use`）、UDP 回显超时、`attempts` 超限、`PORT_CONFLICT` 异常或 `DATA RACE` 都须保留完整诊断并按 P0 缺陷记录；不得通过增加 sleep、放大超时、降低并发或修改测试来“消除”。**
> **已取得的历史关闭证据（来自外部测试方交回的 `retest-report-v0.2.3.md`，2026-12-25 18:55–19:28 CST；不替代 v0.2.4 自身复验）**：v0.2.3 的 **LN-R022-01（客户端 UDP/TCP 重连恢复竞态）已由外部 Linux 真实 `-race` 关闭**——完整 `CGO_ENABLED=1 go test -race -count=1 ./...` 连续 **8/8 轮** exit 0、0 FAIL、0 DATA RACE（4 vCPU VMware 虚拟机、约 3.8 GiB 内存，每轮 49–88s）；`TestMultiOwnerTCPAndUDP -race -count=100` **100/100**；`TestOwnerRelayDeliversDuringAuthSnapshotWindow -race -count=100` **100/100**；`TestServerRestartAndClientRestartRecovery -race -count=20/50` **20/20、50/50**；同步审计 3 测试 `-race -count=20` **60/60**；client 全包 `-race -count=3 -shuffle=on` **81/81**；`TestQA05_V023MemberReconnectUDPRecovery -race -count=50` **50/50**（250 条 `attempts=1`）；QA04 `-race -count=20` **20/20**。`LN-R021-01` 保持关闭；`LN-001/002/003` 继承验证 PASS；Docker 8443/udp 与 systemd 443/udp 的 0.2.3 实机 B1–B4/C1–C4 **全部 PASS**，含 **B4/C-upgrade v0.2.0→v0.2.3 保数据升级**；**唯一阻断为 LN-R023-01**（A5 QA04 `-count=200` 199 PASS / 1 FAIL，测试夹具端口冲突；A5 其余与 A1/A2/A3/A4/B/C 均 PASS）；D/W `NOT RUN`。**4 vCPU VMware 已能 8/8 `-race` 全绿，虚拟机不是根因，不需要为证明代码正确性换高配云主机**；高配空载主机仅作为可选最终稳定性门禁建议（§2.4）。
> **为什么 v0.2.4 仍需外部复测**：v0.2.4 修改了 `tests/` 的端口分配与数据面同步屏障/严格判定，这些测试代码只在开发机 Windows 与本机 WSL2 Linux 上验证过（见 §9 已知基线）；**外部独立 Linux 主机上的 v0.2.4 A5 长压与多轮完整 `-race` 回归尚未执行**，是 LN-R023-01 关闭与 v0.2.4 放行的直接依据。请逐项记录 **PASS / FAIL / NOT RUN / BLOCKED** 与可复核证据；不得预填结论，不得因某一项无法执行而整体写成通过。

---

## 1. 范围与已知状态（先读）

### 1.1 本版改动与继承项

| 编号 | 范围 | 外部复测关注点 |
|---|---|---|
| **LN-R023-01**（v0.2.4 修复；**本轮最高优先，A5 直接判定**） | **测试夹具端口分配缺陷修复**（`tests/`）；服务端/客户端产品代码未改 | 旧夹具 `freeTCPPort`/`freeUDPPort` 连续独立 bind-close 会让同测试多个外部端口重名，服务端正确返回 `PORT_CONFLICT`。v0.2.4：`qaTestPorts` 按顶层测试作用域统一登记 TCP/UDP/排除项；`t.Cleanup` 引用计数释放；重复即重试、耗尽 `qaPortAllocMaxAttempts=1024` 后明确 `t.Fatalf`；真实探针只在非临时范围 `[20000, 29999]` 内以随机起点顺序探测，逐个 `bind 127.0.0.1:<port>` 成功后立即 Close（不占位）。**请用 A5 的 QA04 `-count=200`、`-count=300`（建议 `-count=500`）全 PASS / 0 FAIL / 0 `PORT_CONFLICT` 实测关闭；`-count=20/50` 不能替代。** 另请跑 `TestPortAllocator*` 回归（含 `-race`）与其它端口密集/restart 测试多轮。若在**最终归档**的 `tests/` 中发现 `PORT_CONFLICT`、端口重名、断言被弱化或轮次被删减，按 P0 测试缺陷记录并对比 `tests/qa_port_allocator_test.go`、`tests/qa_harness_test.go`、`tests/qa_persistence_test.go`、`tests/qa_relay_test.go` |
| **LN-R023-02**（低风险产品边界/已知限制；仅测试侧规避） | 产品运行时**未改**；`tests/` 规避 + 文档指引 | Linux 上 wildcard `0.0.0.0:P` 与特定地址 `127.77.x.y:P` 互斥；若 `external_port` 取自 OS 临时范围，所有者重连新建的 QUIC wildcard socket 可能抢占刚释放的端口，使请求者回环监听 `address already in use`。**复测关注**：最终夹具端口应位于 `20000–29999`（观察 `TestPortAllocator*` 断言/日志）；A5 长压不应出现 `listen_errors` 含 `bind: address already in use`、8s 回显超时或 `PORT_CONFLICT`；如出现，保留四端诊断（`qaTunnelDiag`/`listen_errors`/`relay_errors`/`attempts`/`rev`）并按 P0 记缺陷（若确认为产品边界，明确标注触发端口是否在 OS 临时范围）。不要修改产品运行时来“规避”；若测试方自行做 `external_port` 位于临时范围的对照探针，只作观察/建议，不计入 P0 通过项 |
| **数据面同步屏障与严格判定强化**（v0.2.4 独立 QA，仅 `tests/`） | 测试同步缺口 | `qaWaitTunnelsReady`/`qaTunnelDiag`、QA04 四端全部 5 条隧道 online 且无 `ListenErrors`、admin 重启用后 admin+guest 两项、`QA05_MultiOwnerUDP` 四请求者各 3 条 UDP 隧道、`udpEchoVia` attempts/诊断（8s/350ms/60ms 未放宽）、`udpRoundTripVia` 严格 `ok`。**复测关注**：`-race` 多轮与 A5 长压中这些屏障是否稳定；若报 `timed out waiting for ... tunnels online/no ListenErrors` 或 `udp echo ... timed out`，保留完整诊断（含 `listen_errors`/`relay_errors`/`attempts`/`rev`），按 P0 记录，不归咎于机器慢 |
| **LN-R022-01**（v0.2.3 客户端运行时修复，v0.2.4 继承、`client/` 零改动） | 客户端运行时（`client/relay_session.go` 等） | **已由外部 Linux 真实 `-race` 关闭**（8/8 完整 `-race`、定向全过，见顶部与 `release-v0.2.4.md` §1.1）。v0.2.4 未改 `client/` 运行时逻辑；请按 A3 在 v0.2.4 上**回归**多轮完整 `-race` 与 MultiOwner/owner-ready/restart/QA05_V023 定向 `-race`，确认继承修复与新增 tests 屏障共同稳定。若再复现 UDP 回显超时/`TUNNEL_NOT_FOUND`/失败，按 §8.4 作为 **LN-R022-01 重新打开（reopened）的 P0** 记录完整栈/轮次/负载，不得淡化 |
| **LN-R021-01**（v0.2.2 测试同步，继承） | 测试同步，不改产品运行时 | `TestServerRestartAndClientRestartRecovery` 在 `LockTunnel` 前等房主公开快照含 `AliceLocked`；同类等待保留在 `testenv_test.go`、`roles_invites_test.go`、`tray_test.go`、`tunnels_test.go`。v0.2.3 外部复测中未再复现 `TUNNEL_NOT_FOUND`、保持关闭；A3 的 restart `-race -count=20/50` 回归覆盖 |
| **LN-001**（v0.2.1，继承 PASS） | 测试/文档与实现同步 | 非 Windows 测试回退 `client/secret_other.go`：`secrets.json`、0600、`file-test-fallback`、魔数 `GLFILE2`；Windows 生产仍 `GLDPAPI2`/`secrets.dat`。v0.2.4 未改 `client/secret_*.go`。**真实 Linux 必须实际执行 `TestQA09_SecretStoreMagicSync` 与 `TestQA09_RuntimeArtifactsContainNoKeys`（非 Skip）**（A2） |
| **LN-002**（v0.2.1 客户端产品修复，继承 PASS；A4 冒烟） | 客户端邀请列表初始同步 | 初始 `INVITE_LIST` 在 `WaitReady`/上线前同步并应用；`Status.Invites` 按当前角色二次过滤；`RefreshNetwork` 不静默吞错；CLI `invite list` 主动同步刷新；版本 `2.0.4` 沿用。**A4.4/A4.6 用真实一次性 OS 子进程验证：管理员 5/5 轮立即精确 2 条、降玩家后玩家 6/6 轮立即精确 3 条、房主 4 条、`invite show` 匹配、无敏感字段**；不得在查询前手动 refresh、循环重试或 sleep |
| **LN-003**（v0.2.1 QA04 夹具竞态屏障，继承） | QA04 测试夹具 | `restartWithClients` 确定性屏障与 `Revision` 严格递增断言保留；A5 以 QA04 `-count=200/300/500` 验证稳定。注意 v0.2.3 外部 `-count=200` 的 1 次失败根因是 LN-R023-01 端口夹具，不是 LN-003 屏障失效，两类失败请按诊断区分（`PORT_CONFLICT` 对 `CreateTunnel` vs 回显超时/竞态） |

### 1.2 必测重点（P0）与条件项（按优先级）

- **A5（最高优先；关闭 LN-R023-01 的直接依据）**：`TestQA04_ClientHostOfflineRestartAndDelete -count=200` 与 `-count=300` **全部 PASS、0 FAIL、0 `PORT_CONFLICT`**；建议追加 `-count=500`（耗时约 2–3 分钟/次，以实际主机为准；WSL2 与 Windows 参考值见 §9）。再跑其它端口密集/restart 测试各 10 轮、`TestPortAllocator* -count=50`（可选 `-race`）、`TestQA05_V023MemberReconnectUDPRecovery -count=20`、整体 `tests -count=1`；失败保留全部 `--- FAIL` 行与诊断，不改测试、不降轮次。
- **A3（P0；继承回归 + v0.2.4 tests 改动在真实 `-race` 下的稳定性）**：`CGO_ENABLED=1 go test -race -count=1 ./...` **连续至少 5 轮（建议 8 轮）**，每轮 exit 0、0 `DATA RACE`、0 FAIL；定向 `MultiOwnerTCPAndUDP -race -count=100`、`OwnerRelayDeliversDuringAuthSnapshotWindow -race -count=100`、`TestServerRestartAndClientRestartRecovery -race -count=20`（建议 50）、同步 3 测试 `-race -count=20`、client 全包 `-race -count=3 -shuffle=on`、`TestQA05_V023MemberReconnectUDPRecovery -race -count=50`（建议必跑）、`TestQA04_ClientHostOfflineRestartAndDelete -race -count=10`（可选 `-count=20`）；Unix 属主保留测试 root 与普通用户身份均实际运行 PASS（v0.2.3 已 8/8 通过；v0.2.4 改了 `tests/` 端口分配器，须重新回归）。
- **A1/A2（P0）**：版本精确 `0.2.4`/`2.0.4`；`gofmt`/`go vet`/`-trimpath` 构建；无 `.git` 归档上 `go test -count=1 ./...`、`go test -count=1 ./tests/ -v`（编写时 44 个顶层：37 个既有 + 7 个 `TestPortAllocator*`；以实际归档为准并记录实际数量）、`go test ./tests/ -count=2 -shuffle=on`（约 88 PASS / 0 FAIL；记录实际计数、seed、耗时）；`TestQA10_DeployStaticReview` 应包含 `version_metadata_v024` 并通过。
- **A4.4 / A4.6（P0 冒烟）**：真实裸二进制一次性 CLI 邀请列表回归（LN-002）；同时验证 `gamelink-client` 2.0.4 文本/JSON 版本与帮助横幅 `v0.2.4`。
- **B（P0 冒烟，条件于 Docker 环境）**：B1–B3 在真实 Linux Docker 上验证 0.2.4 镜像 `gamelink-server 0.2.4 (protocol v2)`、新卷 `init --listen 0.0.0.0:8443`、`healthy`、非 root `65532`/只读/host/无 capability、`healthcheck`、`ss` 仅 UDP 8443、v2 持久化/重启、真实 CLI 2.0.4 握手/建房/角色/邀请冒烟（含一次性 `invite list`）。**B4（v0.2.0→v0.2.4 保数据升级）为可选**：仅当复测包附带 v0.2.0 兼容输入（`COMPAT-SHA256SUMS`）时建议执行并向本任务书 §4.4 记录；v0.2.3 外部 B4 v0.2.0→v0.2.3 已 PASS 且 v0.2.4 服务端产品代码相同，**没有必跑升级缺口**；未附带 compat 时记 `NOT RUN（未附带兼容输入）`，不阻断。
- **C（P0 冒烟，条件于 systemd/一次性主机）**：C1–C3 验证 0.2.4 二进制、权限收尾、`active`、`healthcheck`、仅 UDP 443、非 root `gamelink` + 仅 `CAP_NET_BIND_SERVICE` + `ProtectSystem=strict`、v2 持久化/`systemctl restart` 恢复、真实 CLI 2.0.4 冒烟。**C-upgrade（v0.2.0→v0.2.4）与 B4 同属可选**（仅附带 compat 时）；v0.2.3 外部 C-upgrade 已 PASS。无 systemd/无权限/非一次性主机则如实 `NOT RUN`/`BLOCKED` 并说明，**不得写成完整 PASS**，但应写明“已完成 X/Y 阶段，C 因环境未执行”。
- **D（条件项，非 A5 替代）**：公网可达性需**真实云测试机（一次性、非生产）+ 第二台外网主机 + 可控安全组**；不具备则 `NOT RUN（条件不具备）`。4 vCPU VM 不能替代公网第二主机；本文不把 D 当作代码正确性门禁。
- **W（条件项）**：在可交互 Windows 10 2004+/11 + WebView2 会话按 §7 复核 v0.2.4 候选 exe（「关于」`0.2.4`、托盘/关闭弹窗/OS 关机/真实硬件指纹/多所有者 UDP 重连人工联机/LN-002 邀请历史），否则如实 `NOT RUN（无 Windows 桌面，v0.2.4 exe 未启动）`。
- **关于“服务端产品代码与 v0.2.3 相同”的说明**：v0.2.4 相对 v0.2.3 在服务端/客户端产品代码、协议、权限、数据格式上零功能差异，因此 B/C 只做 0.2.4 版本冒烟与必要回归（握手/建房/角色/邀请/持久化/一次性 CLI），不要求重演 v0.2.0 全部语义矩阵；若在最终归档中发现与本文描述不符的产品功能改动，应做完整对应回归并记录。**A5 与 A3 仍是核心**：它们验证的是 v0.2.4 真正改动的 `tests/` 代码在外部真实 Linux 内核与 race detector 下的正确性。

**不在本任务范围**：修改产品源码/测试/部署模板以“让测试通过”（发现缺陷只记录，不私改；诊断可在临时副本并把修改与原始结果分开标注）；修改产品运行时规避 LN-R023-02；真实生产服务器/真实用户数据/真实硬件序列号；代码签名/SmartScreen 绕过；第三方供应链审计；重新设计协议或 v2 语义。

---

## 2. 测试对象、版本与完整性校验

### 2.1 固定版本字符串

- 服务端：`gamelink-server version` → 精确 `gamelink-server 0.2.4 (protocol v2)`；默认常量 `0.2.4`；`init` 的 `server.json` 为 `"version": 2`。
- 客户端/CLI：`gamelink-client --version` → 精确 `gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)`；`--json version` 应含 `version=2.0.4`、`alpn=gamelink/2`、`protocol=2`；`--help` 首行含 `gamelink-client 2.0.4 — Game Link（鸽链）v0.2.4 客户端核心命令行（gamelink/2）`。
- 桌面候选（供 W 与只读核对）：PE `FileVersion`/`ProductVersion=0.2.4`（固定 `0.2.4.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`；候选 SHA-256 **`f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`**（**15,796,736 字节**，约 15.06 MB，mtime `2026-12-25 19:57:47 +08:00`），**最终以冻结后随附 `SHA256SUMS`/实际交付为准**；历史 v0.2.3 `d08f2316…a5c9fc`、v0.2.2 `c321aa3e…2e71b`（15,794,176 字节）与 v0.2.1 `e2ba25a3…7434` 仅历史，不作为 v0.2.4 校验值。
- 协议/数据必须保持：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLDPAPI2`（Windows 生产）、`GLFILE2`（非 Windows 测试回退）。**若版本号不是 0.2.4/2.0.4 或协议常量/状态版本被改，按 P0 缺陷记录并先核对交付物。**

### 2.2 源码归档、可选兼容输入与校验（两套独立清单，不得混用）

**① v0.2.4 发布校验（主交付）**：被测对象是随交付的 v0.2.4 源码归档（拟名 `game-link-v0.2.4-source.tar.gz` 与/或 `.zip`，实际文件名/顶层目录以交接说明与交付为准）与同批 `SHA256SUMS`。**归档自身的 SHA-256 不内嵌在本任务书或任何会被打进同一归档的文档中**；一律以随附 `SHA256SUMS` 为准。清单应至少包含 `GameLink.exe` 与交付给 Linux 的 v0.2.4 源码归档；若某文件不在本机（如 Windows exe 未传到 Linux），只核对**实际收到**的归档行并记录“exe 未在本机核对”，不要伪造缺失文件，也不要忽略校验失败。**任何 `SHA256SUMS` 行 FAIL/文件名不符/归档缺失 → 立即停止测试并报告交付方，不要自行“忽略校验”继续。** 注意：若交付包仍只带 v0.2.3 的 `SHA256SUMS`/`game-link-v0.2.3-source.*`（候选阶段旧文件；`t7/release-v024` 已清理 `dist/` 旧文件，captain 冻结后的交付不应再含旧 v0.2.3 文件），说明交接未完成，记 `BLOCKED（交付未冻结）` 并通知交付方；**不得用旧 v0.2.3 归档/清单冒充 v0.2.4**。

**② v0.2.0 兼容升级测试输入（可选，仅 B4/C-upgrade）**：若复测包另行附带由不可变 `v0.2.0` 标签生成的 `game-link-v0.2.0-source.tar.gz`（拟位于 `dist/compat/`，实际以交接说明为准）及对应 `COMPAT-SHA256SUMS`，它**不是 v0.2.4 发布附件，不进入也不得被加入 v0.2.4 的 `SHA256SUMS`/发布校验清单**；其哈希只以 `COMPAT-SHA256SUMS`/交接说明为准。它**只用于**可选 B4 与 C-upgrade 构建 v0.2.0 旧镜像/旧二进制（旧版输出应为 `gamelink-server 0.2.0 (protocol v2)`、`gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`），在真实旧版上生成 v0.2.0 数据后再升级到 v0.2.4。**若未附带：B4/C-upgrade 记 `NOT RUN（未附带兼容输入）`，不阻断（v0.2.3 外部已完成同型升级）；若附带但校验失败：记 `BLOCKED（兼容输入校验失败）`，不得用 v0.2.4 二进制伪装旧版或伪造旧数据，也不得把该项写成通过。**

在测试机上把交付物放入受保护的 `$WORK`（`$SECRETS` 另置，权限 700；凭据输出 `umask 077`；`$COMPAT` 独立存放兼容输入）：

```bash
set -euo pipefail
umask 022
WORK="${WORK:-$HOME/gl-retest-v024}"        # 自定工作区；报告中用 $WORK 占位，不写家目录/用户名
SECRETS="$WORK/secrets"
COMPAT="$WORK/compat"
mkdir -p "$WORK" "$SECRETS" "$COMPAT" "$WORK/run/logs"; chmod 700 "$SECRETS" "$COMPAT"
# 将交付的 v0.2.4 源码归档与 SHA256SUMS 放到 $WORK 后：
cd "$WORK"
sha256sum -c SHA256SUMS 2>&1 | tee "$WORK/sha256sums-check.log"
# 以上已收到文件的每一行必须 OK；记录是否含 GameLink.exe 及核对情况；若清单/归档仍是 v0.2.3 旧文件 → BLOCKED（交付未冻结）
tar -xzf game-link-v0.2.4-source.tar.gz     # 或解压 .zip；得到 $WORK/game-link-0.2.4（以实际为准）
ROOT="$(find "$WORK" -maxdepth 1 -type d -name 'game-link-0.2.4*' | head -n1)"
echo "ROOT=$ROOT"; ls -la "$ROOT"
# 兼容输入（仅当随复测包附带）：放入 $WORK/compat 后单独校验、单独解压；不得与上面的发布清单混用
if [ -f "$COMPAT/COMPAT-SHA256SUMS" ]; then
  ( cd "$COMPAT" && sha256sum -c COMPAT-SHA256SUMS 2>&1 | tee "$WORK/run/logs/compat-sha256sums-check.log" )
  # 以上已收到的兼容输入行必须 OK；若有 FAIL 不得继续 B4/C-upgrade
  tar -xzf "$COMPAT/game-link-v0.2.0-source.tar.gz" -C "$COMPAT"   # 得到 $COMPAT/game-link-0.2.0（以实际顶层目录为准）
  OLDROOT="$(find "$COMPAT" -maxdepth 1 -type d -name 'game-link-0.2.0*' | head -n1)"
  echo "OLDROOT=$OLDROOT"; ls -la "$OLDROOT"
else
  echo "COMPAT not bundled -> B4/C-upgrade optional NOT RUN"
fi
```

> 若交付说明使用的文件名/校验文件名不同，以交接说明为准并在报告中记录实际名称。兼容输入是否附带由交接说明决定；未附带不是 v0.2.4 阻断项，但报告须如实记录。

- **v0.2.4 交付物完整性核对**：`$ROOT` 应含 `go.mod`、`go.sum`、`pkg/`、`server/`、`client/`、`cmd/`、`tests/`（含 `qa_port_allocator_test.go`、`QA-REPORT.md` 与 `QA-REPORT-v0.2.3.md` 历史归档）、`deploy/`、`desktop/`、`docs/protocol.md`、`docs/release-v0.2.4.md`、`docs/release.md`、`docs/server-retest-v0.2.4.md`、`docs/release-v0.2.3.md`（历史）、`docs/server-retest-v0.2.3.md`（历史）等（实际以归档清单为准；`docs/final-acceptance-v0.2.4.md` 由 `t7/release-v024` 在冻结前产出，若归档已含则一并核对）。`$ROOT` 不含 `.git/`、`.tools/`、`node_modules/`、`dist/*.exe`、真实配置/证书/密钥/状态/日志（`deploy/server.example.json` 是占位示例；不应存在真实 `server.json`、`secrets.*`、`*.pem`、`state.json` 交付文件）。记录：

```bash
cd "$ROOT"
test ! -e .git && echo "hasGitDir=False"
find . \( -name .git -o -name .tools -o -name node_modules -o -name '*.pem' -o -name 'secrets.*' -o -name 'server.json' -o -name 'state.json' \) -print
# 期望空；如仅有占位示例被误命名请如实注明
grep -n 'const ClientVersion' client/client.go          # 期望 2.0.4
grep -n 'defaultVersion' cmd/gamelink-server/main.go     # 期望 0.2.4
grep -n 'ARG VERSION' deploy/Dockerfile                  # 期望 0.2.4
grep -n 'ClientVersion\|version_metadata' tests/qa_repo_review_test.go | head -n 20   # 期望 version_metadata_v024
```

- **可选兼容输入来源核对（只读，不修改）**：若附带，记录 `$OLDROOT` 存在且无 `.git`；`grep -n 'defaultVersion' "$OLDROOT/cmd/gamelink-server/main.go"` 期望 `0.2.0`，`grep -n 'const ClientVersion' "$OLDROOT/client/client.go"` 期望 `2.0.0`，`grep -n 'ARG VERSION' "$OLDROOT/deploy/Dockerfile"` 期望旧版 `0.2.0`。不得把 `$OLDROOT` 的文件复制进 `$ROOT`，也不得把旧版版本常量改写成 v0.2.4 来冒充；旧版只能放在 `$WORK/upgrade/` 或独立构建副本中。
- **环境记录**（报告 §2）：`uname -a`、`cat /etc/os-release`、`nproc`、`free -h`、`go version`、`gcc --version`、`docker version`/`docker compose version`、`systemctl --version`、`ss -V`、当前用户与 `sudo -n true`/权限、是否可 `unshare -u`、是否有第二台外网主机、是否可访问 Windows 桌面、系统临时端口范围（`sysctl net.ipv4.ip_local_port_range` 或 `cat /proc/sys/net/ipv4/ip_local_port_range`，用于 LN-R023-02 诊断；期望与夹具 `20000–29999` 不重叠）、运行时是否有其它并行负载。**本任务书不假设任何真实主机名/IP/路径；报告用占位符。**

### 2.3 安全规则与操作边界（必须遵守）

1. **只用合成数据**：测试用 `init` 现场生成的建房密钥、证书、`GLI2` 邀请码、设备指纹与回显载荷均为临时测试凭据。**不要**使用任何真实服务器地址、真实域名/公网 IP、真实密钥、生产邀请码、真实用户数据或真实硬件序列号。本文地址全部是回环（`127.0.0.1`、`127.77.x.y`）或 `<...>` 占位符。
2. **凭据隔离**：`$SECRETS` 权限 `700`，所有密钥/邀请码/`init`/`invite new` 输出用 `umask 077` 写入其中；**不要**把这些原文 `cat`/`tee` 到公开日志、终端截屏、聊天群或最终报告。报告只记录脱敏的命令/退出码/错误码/断言结果/字段名与非敏感计数（可写“已生成且仅存于受保护临时文件，已清理”）。`init` stdout 含 `glhost_...` 明文，`invite new`/`invite show` 含完整 `GLI2-...`，只允许进 `$SECRETS` 或内存变量比较，不写普通日志。
3. **只读源码**：在解压的 `$ROOT` 与 `$OLDROOT` 的独立副本上构建与测试，不修改其产品/测试/部署/文档文件。需要诊断变异时复制到 `$WORK/tmp/` 并在报告中注明；不得把临时修改当作交付物或修改测试来消除 FAIL。
4. **最小权限与清理**：测试结束停止自己启动的全部进程/容器/服务；删除 `$SECRETS` 临时密钥/邀请码数据、`$WORK/run`、`$WORK/upgrade`（含旧数据备份，可能含明文凭据）与临时归档副本（脱敏报告/日志保留）；不在测试机留下可公网访问的服务或永久放宽防火墙/`ulimit`。Docker 用一次性容器/数据目录，结束 `docker rm -f` 自己创建的容器（不要误删他人容器/卷）；systemd 测试主机为一次性，结束停用/清理测试单元与 `/etc/gamelink`、`/var/lib/gamelink`（若曾在本机安装）。
5. **不要用默认数据目录做联调**：所有 CLI 显式 `--data-dir "$WORK/run/..."` 或 `$WORK/upgrade/...`；不要对真实用户目录/`~/.config/game-link`/`%APPDATA%` 跑测试。
6. **同一数据目录单进程**：同一 `--data-dir` 同一时刻只能有一个活动客户端进程。后台 `run` 时不可再用同目录执行 `invite new`/`invite list`/`member role`/`tunnel create` 等一次性命令（新会话会接管并让旧 `run` 进入 `REPLACED` 终态并持久化）。**先正常停止该目录的 `run` → 执行一次性命令 → 再按需启动 `run`**。一次性命令彼此是独立进程，正是 LN-002 回归所需的“真实一次性 CLI 语义”。
7. **Linux 同机合成指纹**：Linux 上 CLI 设备指纹是仅测试用合成回退（平台 + 主机名），同一主机所有普通 CLI 数据目录得到**相同**指纹；同一网络内只能有一个已绑定成员数据目录（第二个导入会正确得到 `FINGERPRINT_IN_USE`）。A4 常规操作使用「房主目录 `host` + 单成员目录 `member`」；多成员场景由 A2/A3 的 `client` 与 `tests/` 在 Linux 真实执行覆盖。可选 B4/C-upgrade 验证“旧邀请码仍可导入”需要一个与已绑定成员不同的合成指纹：可在 `sudo unshare -u`（仅改变命名空间内主机名）或一次性 Docker 容器 `--hostname` 中运行全新数据目录的 v0.2.4 CLI；若都不可用，该子项记 `BLOCKED/NOT RUN` 并说明，不能把 `FINGERPRINT_IN_USE` 写成导入成功。
8. **不连接外部目标**：所有服务/回显只绑定回环与测试机；不使用真实公网服务器。阶段 D 仅从第二台受控外网主机探测；仅记录占位地址。
9. **凭据一旦误入普通日志**：立即删除该日志并在报告注明“临时测试凭据误入已清理日志”；测试凭据均为一次性，测试后全部销毁。
10. **兼容输入隔离**：`$OLDROOT` 与其构建/运行产物只作为可选 B4/C-upgrade 的旧版输入，不得混入 `$ROOT`、v0.2.4 源码归档或 v0.2.4 发布校验清单；旧版数据备份位于 `$WORK/upgrade/`（700），测试后删除，不附原始 `state.json`/`server.json` 到报告。
11. **测试隔离（A5 重要）**：QA04/QA05 等 `tests` 多进程并行会共享 `127.77.0.0/16` 回环命名空间并相互干扰端口/监听；A5 与 `tests` 压力请**单进程顺序执行**（不要同时开多个 `go test ./tests/` 或并行其它重负载），并保留完整日志。`-p 1` 只限制包并行，不含同包 `-count` 内的用例；不要用 `t.Parallel` 或自写循环并发启动。

### 2.4 环境要求与测试主机建议

| 用途 | 要求 |
|---|---|
| A 源码/测试/CLI | Linux x86_64 或 arm64；Go **1.27.5**（以归档 `go.mod` 为准，不擅自升级）；`gcc`/libc 开发头（A3 `-race` 必须）；`python3`、`nc`/`socat`、`jq`（或 `python3 -c` 解析 JSON）；建议 ≥4 CPU、≥8 GB 内存（QA 在 WSL2 20 vCPU 上运行；外部 v0.2.3 已在 4 vCPU/3.8 GiB VMware 完成 8/8 `-race`）、≥10 GB 磁盘 |
| B Docker | Docker Engine 20.10+ 与 Compose v2；可拉取 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`（或可信镜像代理）；可 `sudo chown` `deploy/data`；常规（非 rootless 或有等价权限）Docker；端口 8443 空闲；**可选 B4 另需 v0.2.0 兼容输入与可构建旧镜像的资源/时间** |
| C systemd | 带 systemd 的一次性 Linux 主机/VM、root/sudo、`ss`、`curl`/`nc`；无 systemd 或不允许安装单元/占 `443` 时如实 `NOT RUN`/`BLOCKED`；与 B 同机时先停 Docker 释放资源；**可选 C-upgrade 另需 v0.2.0 兼容输入与独立指纹方式之一** |
| D 外部可达性 | **真实云测试机（一次性、非生产）+ 第二台外网主机 + 可控防火墙/云安全组**；缺失则 `NOT RUN` |
| W Windows 人工 | 可交互 Windows 10 2004+/11 x64 + WebView2 Runtime + 实际桌面会话；用于托盘/关闭弹窗/UDP 重连人工联机/LN-002 视觉复核 |

**测试主机建议（基于已取得的外部证据）**：

- **已有 4 vCPU VMware 虚拟机（v0.2.3 外部实测环境：4 vCPU、约 3.8 GiB 内存、VMware VM）完全可以承担 v0.2.4 的 A3 多轮完整 `-race` 与 A5 长压**：该环境在 v0.2.3 已跑出完整 `-race` **8/8** 全绿、定向 100 轮压力全过、restart `-race` 20/50 全过，证明**虚拟机不是根因**，**不需要为了证明代码正确性而更换高配云主机**。建议在**空载、单进程顺序**下运行（`-race` 时不要并行构建/容器/其它测试；A3 与 A5 不要同时跑），并记录实际 `nproc`、内存、内核、是否虚拟化、临时端口范围与并行负载。
- **更高规格的专用云主机/runner（如 8 vCPU/8 GB 或同等规格及以上、空载）仅作为可选最终稳定性门禁建议**：资源更充足只是减少调度噪声与偶发超时，不改变判据；不应把“没有高配主机”作为 A3/A5 未执行的借口，也不应把高配机器结果当作必须条件。
- **D 公网可达性不能由高配/4 vCPU VM 替代**：需要真实云测试机（一次性）+ 第二台外网主机 + 可控安全组/防火墙；不具备条件如实 `NOT RUN`，不修改生产主机/防火墙。

时间预算：A1–A3 约数分钟至数十分钟（**多轮完整 `-race` 与定向压力较久，4 vCPU VM 上完整 8 轮参考约 7–9 分钟纯测试 + 构建/缓存开销；建议预留 ≥30–60 分钟**）；A4.4/A4.6 约 1–2 分钟（首次构建）；A5 `-count=200/300/500` 参考耗时见 §9（单次约 1–3 分钟量级，视主机与是否 `-v`）；整体 `tests` 数分钟；B1–B3、C1–C3 各约 10–20 分钟；可选 B4/C-upgrade 各另需约 10–20 分钟。不要用固定 sleep 代替断言；等待用轮询/超时。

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
# 期望精确：gamelink-server 0.2.4 (protocol v2)
"$BIN/gamelink-client" --version 2>&1 | tee "$WORK/run/logs/client-version.txt"
# 期望精确：gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)
"$BIN/gamelink-client" --json version 2>&1 | tee "$WORK/run/logs/client-version-json.txt"
# 期望含 "version": "2.0.4"、"protocol": 2、"alpn": "gamelink/2"
"$BIN/gamelink-server" --help | head -n 20
"$BIN/gamelink-client" --help | head -n 30
# 帮助首行应含：gamelink-client 2.0.4 — Game Link（鸽链）v0.2.4 客户端核心命令行（gamelink/2）
```

记录：构建成功、版本字符串精确（`0.2.4`/`2.0.4`，协议仍 v2）、`--help` 含 `init/run/healthcheck/version` 与 `profile/host/network/member/invite/tunnel/preview/import/run`。可选：`strings "$BIN/gamelink-server" | grep -F "$WORK"` 应无构建机路径残留（`-trimpath`）。若版本字符串不符：先核对归档 `SHA256SUMS` 与 `cmd/gamelink-server/main.go` 默认常量（只读），记为 P0 FAIL 并停止被污染的后续结论。

### A2. 无 `.git` 归档的全量测试与独立 QA（P0）

> 本阶段在 §2.2 解压得到的 `$ROOT`（本身无 `.git/`）上运行。**不要**在带 `.git` 的其它工作树混跑后却声称“无 `.git` 已测”；报告中记录 `hasGitDir=False` 与 `$ROOT` 验证。

```bash
cd "$ROOT"
go test -count=1 ./... 2>&1 | tee "$WORK/run/logs/go-test-all.log"            # 期望 exit 0：pkg/server/client/cmd/tests 全部 ok
go test -count=1 ./tests/ -v 2>&1 | tee "$WORK/run/logs/qa-tests-v.log"       # 期望 exit 0；记录顶层测试数（本任务书编写时 44）与 PASS/FAIL/SKIP
go test ./tests/ -count=2 -shuffle=on 2>&1 | tee "$WORK/run/logs/qa-tests-shuffle.log"   # 期望 exit 0；约 88 PASS（44×2）/0 FAIL，记录随机 seed 与耗时
```

重点核对（在 `qa-tests-v.log` / `qa-tests-shuffle.log` 中实际出现 PASS，而不是只看包级 ok）：

- **LN-R023-01**：7 个 `TestPortAllocator*` 顶层（`RealSockets`、`ProbeSkipsBusyCandidates`、`SimulatedRecyclingKernel`、`ExclusionAndCleanup`、`SubtestScopeShared`、`Concurrent`、`ReserveRelayListen`；以实际归档为准）全部实际 PASS，无 Skip（`ProbeSkipsBusyCandidates` 在 Linux 上 wildcard 子断言应实际执行并通过；如某平台允许 wildcard 与特定地址共存而记录了跳过该子断言，请记录平台与日志，不视为失败）；`TestQA04_ClientHostOfflineRestartAndDelete` 在 `-v` 与两轮 shuffle 中 PASS；压力另见 A5。**检查 `tests/` 未被弱化**（只读审计建议）：`git` 不可用时可 `grep -n 'PORT_CONFLICT' tests/qa_persistence_test.go tests/qa_general_test.go`（断言仍在）；`grep -n 'qaWaitTunnelsReady\|qaTunnelDiag' tests/qa_harness_test.go tests/qa_persistence_test.go tests/qa_relay_test.go`；`grep -n 'qaNonEphemeralProbe\|20000\|29999\|qaPortAllocMaxAttempts' tests/qa_port_allocator_test.go`。
- **LN-001**：`TestQA09_SecretStoreMagicSync` PASS；`TestQA09_RuntimeArtifactsContainNoKeys` 在 Linux 上**实际执行并 PASS**（非 Skip/未运行）——应验证非 Windows 回退 `secrets.json` 权限 0600、魔数 `GLFILE2\n`、无 `secrets.dat`、日志/其它文件无明文密钥/邀请码/载荷/邀请哈希；如失败，保留完整输出与断言提示，按 P0 记录。
- **LN-002**：`TestQA02_LN002...AtReady` 与 `TestQA02_LN002...CLIInviteListSubprocess` 均 PASS（`-run '^TestQA02_LN002' -count=1 -v` 可单独聚焦；其 Linux 子进程走 `GLFILE2` 回退，同时覆盖 LN-001 的 Linux 运行分支）。
- **LN-R022-01 相关回归**：`TestQA05_V023MemberReconnectUDPRecovery` 在 `-v` 与两轮 shuffle 中实际 PASS 且未被 Skip；`client` 包的 `TestOwnerRelayDeliversDuringAuthSnapshotWindow` 在 `go test ./...` 中 PASS；`server/udp_lifecycle_test.go` 的 UDP 路由生命周期测试在 `go test ./...` 中 PASS。
- **QA09/QA10 其它**：`TestQA09_SourceCopyWithoutGit` 在 Linux 归档环境可能按设计 Skip（无 `.tools/go`）；若 Skip 请如实记录并用“本 §2.2 无 `.git` 归档副本上 `go test ./...` / `tests` 全绿”作为替代证据。`TestQA10_DeployStaticReview` 全子测试 PASS（记录 `docker` 可用性或 `DOCKER-UNAVAILABLE`；静态审查不等于 B 实跑）；应含 `version_metadata_v024`（断言 wails/info/backend/package/package-lock/server/client/CLI banner/Dockerfile/CI `0.2.4`/`2.0.4`/`0.2.4.0`，协议 v2 未变）。

任何 FAIL：保留完整输出（测试名/子测试/时间/错误码）、复现命令与 `-v` 日志，不要改测试来消除失败；按 §8 记缺陷。

```bash
# 可选聚焦复跑（结果与 A2 一致时同样计入证据）：
go test ./tests/ -run '^TestPortAllocator|TestQA09_SecretStoreMagicSync|TestQA09_RuntimeArtifactsContainNoKeys|TestQA02_LN002|TestQA05_V023MemberReconnectUDPRecovery|TestQA10_DeployStaticReview' -count=1 -v 2>&1 | tee "$WORK/run/logs/qa-focus-024.log"
```

### A3. 竞态检测、定向 UDP/重连压力与 Unix 属主保留测试（P0；需要 gcc/cgo）

> **A3 是 v0.2.4 的第二优先项（仅次于 A5）**：v0.2.3 已在外部真实 `-race` 下关闭 LN-R022-01（8/8 完整轮 + 定向全过）；v0.2.4 未改 `client/`/`server/` 运行时逻辑，但改了 `tests/` 端口分配器与数据面同步屏障/严格判定，**必须用真实 Linux `-race` 回归多轮完整 `./...` 与定向压力**，证明继承修复与新增测试代码共同稳定。必须在真实 Linux 上用 `CGO_ENABLED=1` 与可用的 C 编译器运行；无 gcc/无法启用 cgo 时本阶段记 `BLOCKED（环境：无 C 工具链）`，整体不得写成 PASS，更不能以 Windows 非 `-race` 结果或交叉编译替代。若缺 C 工具链，可按发行版在一次性测试机上临时安装（如 `sudo apt-get install -y gcc libc6-dev` 或 `sudo dnf install -y gcc glibc-devel`），不要改源码。**建议在空载下顺序运行；现有 4 vCPU 虚拟机可做，更高规格主机为可选。**

```bash
cd "$ROOT"
go env CGO_ENABLED CC GOOS GOARCH
gcc --version | head -n1 || true        # 必须存在可用 C 编译器；否则 A3 记 BLOCKED
# 如默认 CGO_ENABLED=0，下面每条均显式前缀 CGO_ENABLED=1
```

**A3.1 全量 `-race` 连续多轮（至少 5 轮，建议 8 轮）**

```bash
ROUNDS="${ROUNDS:-5}"            # 最低 5；时间允许建议 8；不得低于 5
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

期望：`round=1..N`（N≥5）每行 **exit=0、data_race_markers=0、fail_markers=0**，摘要无 `NOT CLEAN` 行，包级输出均为 `ok`（含 `tests`、`client`、`server`、`cmd/...`）。记录每轮耗时、`nproc`、内存、内核、是否虚拟化、临时端口范围、是否与其他负载并行。

**A3.2 定向 `-race` 压力（继承回归 + v0.2.4 tests 改动稳定性）**

```bash
# 多所有者 UDP/TCP 回显（LN-R022-01 核心回归）：-count=100 必跑
CGO_ENABLED=1 go test -race ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v > "$WORK/run/logs/race-client-multiowner-udp-count100.log" 2>&1; echo "exit=$?"
grep -c '^--- PASS: TestMultiOwnerTCPAndUDP' "$WORK/run/logs/race-client-multiowner-udp-count100.log" || true     # 期望 100
grep -Ec 'DATA RACE|WARNING: DATA RACE' "$WORK/run/logs/race-client-multiowner-udp-count100.log" || true              # 期望 0
grep -E '^--- FAIL|^FAIL' "$WORK/run/logs/race-client-multiowner-udp-count100.log" || true                            # 期望无输出

# 确定性 owner-ready 回归（认证→快照窗口）：-count=100 必跑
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

# 建议必跑：QA 公开 API UDP 重连回归（继承修复）
CGO_ENABLED=1 go test -race ./tests/ -run '^TestQA05_V023MemberReconnectUDPRecovery$' -count=50 -v > "$WORK/run/logs/race-qa-v023-udp-count50.log" 2>&1; echo "exit=$?"
# v0.2.4 新增：端口分配器回归在 -race 下的多轮（建议至少 -count=3；与 QA04 定向 -race）
CGO_ENABLED=1 go test -race ./tests/ -run '^TestPortAllocator' -count=3 -v > "$WORK/run/logs/race-port-allocator-count3.log" 2>&1; echo "exit=$?"
# 可选（A3/A5 证据）：UDP/Relay/Restart 组乱序 30 轮（含 MultiOwner、owner-ready、restart 各 30）
CGO_ENABLED=1 go test -race ./client/ -run 'UDP|Relay|Restart' -count=30 -shuffle=on > "$WORK/run/logs/race-client-udp-relay-restart-count30.log" 2>&1; echo "exit=$?"
# 可选（A3/A5 证据）：QA04 重启在新同步屏障与严格判定下 -race 多轮（建议 10，时间允许 20）
CGO_ENABLED=1 go test -race ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=10 -v > "$WORK/run/logs/race-qa04-count10.log" 2>&1; echo "exit=$?"
```

对每个日志核对：`--- PASS` 计数达到期望、`--- FAIL`/`^FAIL` 无输出、`DATA RACE|WARNING: DATA RACE` 计数为 0、无 `panic:`、exit 0。**期望**：MultiOwner **100/100**、owner-ready **100/100**、restart **20/20**（或 50/50）、同步 3 测试 **60/60**、client 全包 **≥81 PASS（27 顶层×3）/0 FAIL**、0 DATA RACE；`TestQA05_V023MemberReconnectUDPRecovery` **50/50**（建议必跑；250 次回显应全部 `attempts=1`，若 PASS 但个别 `attempts=2` 如实记为观察，不单独判 FAIL；FAIL 或超过重试上限为 P0）；`TestPortAllocator* -race -count=3` exit 0、0 race（**7 顶层 ×3 = 21 PASS / 0 FAIL**，记录实际计数）；可选 QA04 `-race` 如实记录档位与结果。**任何一轮出现 UDP 回显超时（如 `udp echo … timeout`/`attempts=` 失败）、等待隧道屏障超时（含 `listen_errors` 诊断）、`TUNNEL_NOT_FOUND`、`PORT_CONFLICT` 异常、其它 FAIL、race 或 panic → 保留完整日志/失败轮次/`-race` 栈，按 P0 缺陷记录；不要以增加 sleep/延长超时/改测试来掩盖。** 注意：`udpEchoVia` 维持 8s/350ms/60ms；client 内部 `udpEchoThroughDiag` 为 6s/300ms/60ms（v0.2.3 起未放宽）。

**A3.3 Unix 属主保留测试（root 与普通用户身份均实际运行；v0.2.4 改了 `tests/` 端口分配器须重新回归）**

```bash
cd "$ROOT"
go test ./server/ -list 'Init|Preserve|Owner' 2>&1 | tee "$WORK/run/logs/owner-tests-list.txt"
sudo env PATH="$PATH" GOROOT="$(go env GOROOT)" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" \
  go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-root.log"
go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-user.log"
```

记录：属主测试在 root 与普通用户下实际 PASS 的测试名/数量（v0.2.3 外部实测 root 与非 root 用户各 8 项 PASS、0 skip；v0.2.4 以实际归档为准），不能以“未找到测试/跳过”写成通过；若测试名不完全匹配，先按 `owner-tests-list.txt` 选取实际名称（并记录实际 `-run` 表达式）。若 sudo 环境受限，改用 `sudo env PATH="$(command -v go):$PATH" … go test …` 并保留输出。属主测试不要用 `-race` 代替 A3.1/A3.2 证据；分开记录。

**A3 结论记录表（报告必须包含）**

| 项 | 命令要点 | 退出码 | PASS/FAIL 计数 | DATA RACE 计数 | 耗时 | 结论（PASS/FAIL/BLOCKED） |
|---|---|---|---|---|---|---|
| A3.1 全量 `-race` 第 1..N 轮 | `CGO_ENABLED=1 go test -race -count=1 ./...` | 每轮 0 | 每轮 0 FAIL | 每轮 0 | 每轮记录 | 仅 N≥5 且全部轮清洁才 PASS |
| A3.2a MultiOwner UDP 定向 | `./client/ -run '^TestMultiOwnerTCPAndUDP$' -race -count=100` | 0 | 100 PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS |
| A3.2b owner-ready 定向 | `./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -race -count=100` | 0 | 100 PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS |
| A3.2c restart 定向 | `./client/ -run '^TestServerRestartAndClientRestartRecovery$' -race -count=20`（建议 50） | 0 | 20（或 50）PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS；记录实际档位 |
| A3.2d 同步 3 测试 | `TestInviteAndRoleLifecycle`/`TestTrayToggleSemantics`/`TestTunnelLockQuotaRetained` 各 `-race -count=20` | 0 | 60 PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS |
| A3.2e client 全包乱序 | `./client/ -race -count=3 -shuffle=on` | 0 | ≥81 PASS / 0 FAIL | 0 | 记录 | 记录 seed |
| A3.2f QA05_V023 UDP 回归（建议必跑） | `./tests/ -run '^TestQA05_V023MemberReconnectUDPRecovery$' -race -count=50` | 0 | 50 PASS / 0 FAIL | 0 | 记录 | 记录 attempts 分布；若未执行记 NOT RUN 并说明 |
| A3.2g `TestPortAllocator*`（v0.2.4 新增） | `./tests/ -run '^TestPortAllocator' -race -count=3` | 0 | 期望 21 PASS / 0 FAIL | 0 | 记录 | 记录实际测试数与档位；0 skip 除平台已说明子断言 |
| A3.2h（可选）QA04 `-race` | `./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -race -count=10`（或 20） | 记录 | 记录 | 记录 | 记录 | 如实记录档位与结果 |
| A3.3 root 属主测试 | `sudo … go test ./server/ -run …` | 记录 | 实际 PASS 测试名/数 | — | 记录 | 未找到/跳过不算 PASS |
| A3.3 普通用户属主测试 | `go test ./server/ -run …` | 记录 | 实际 PASS 测试名/数 | — | 记录 | 同上 |

**判定**：A3.1 至少 5 轮全部 exit 0 且 0 DATA RACE / 0 FAIL；A3.2a **100/100**、A3.2b **100/100**、A3.2c 至少 20 轮全 PASS、A3.2d 全 PASS、A3.2e exit 0 且 0 race、A3.2g 全过；A3.3 root 与普通用户均实际 PASS → A3 PASS。任一 P0 失败 → FAIL 并记缺陷；缺 C 工具链/无法 sudo 属主测试 → 对应项 `BLOCKED`，整体不得写完整 PASS。**LN-R022-01 已于 v0.2.3 由外部真实 `-race` 关闭；v0.2.4 的 A3 结果作为继承修复与新增 tests 屏障在 `-race` 下的回归证据；若复现失败按 §8.4 以 LN-R022-01 reopened 记录。**

### A4. 真实二进制一次性 CLI 回归（裸二进制，回环高位端口；P0 冒烟）

> 设计：房主数据目录 `$H` + 单个成员数据目录 `$M`；Linux 同机指纹相同，不模拟第二成员（多成员由 A2/A3 的 `client`/`tests/` 覆盖）。所有 `invite new`/`invite show` 输出只进 `$SECRETS/bare/`；所有查询 JSON 日志脱敏且不得含密钥字段。**每个 `"$C" --data-dir ...` 都是一条独立的一次性 OS 进程命令**，符合 LN-002 的实际使用方式。v0.2.4 版本为 CLI `2.0.4` / 服务端 `0.2.4`。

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
"$C" --data-dir "$H" --json host create --server "$S" --name "Linux Retest 024" > "$BARE/host-create.json"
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

### A5. QA04 重启压力、端口分配器回归、raw restart 与整体稳定性（P0，**最高优先**）

> **A5 是 v0.2.4 最重要的阶段、关闭 LN-R023-01 的直接依据。** 在无 `.git` 的 `$ROOT` 上**单进程顺序**执行（不要并行其它 `tests`/重负载；`-count` 内用例串行运行）。`-v` 日志较大，可按时间与磁盘选择；无论是否 `-v` 都保留完整输出到日志。失败时保留**全部** `--- FAIL` 行（测试名/子测试/时间戳/错误输出/诊断字段）与复现命令。

```bash
cd "$ROOT"
# 1) 端口分配器回归（v0.2.4 新增；非 race 多轮 + -v 记录 7 顶层/9 子测试）
go test ./tests/ -run '^TestPortAllocator' -count=1 -v 2>&1 | tee "$WORK/run/logs/port-allocator-v.log"     # 期望 PASS；记录顶层/子测试数与平台说明
go test ./tests/ -run '^TestPortAllocator' -count=50 2>&1 | tee "$WORK/run/logs/port-allocator-count50.log"  # 期望 PASS（350 个顶层执行 / 0 FAIL）
# 2) LN-R023-01 直接关闭依据：QA04 长压（-count=200、-count=300 必跑；-count=500 强烈建议）
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=200 2>&1 | tee "$WORK/run/logs/qa04-fenced-count200.log"   # 期望 PASS / 0 FAIL / 0 PORT_CONFLICT
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300 2>&1 | tee "$WORK/run/logs/qa04-fenced-count300.log"   # 期望 PASS / 0 FAIL / 0 PORT_CONFLICT
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=500 2>&1 | tee "$WORK/run/logs/qa04-fenced-count500.log"   # 强烈建议；期望 PASS / 0 FAIL / 0 PORT_CONFLICT
# 可选基线档（如时间极紧可先跑，但不能替代 200/300）：-count=20、-count=50
# 3) 其它端口密集 / restart / 接管 / 断线相关测试抽查（各 10 轮；至少跑 raw-only 两项，建议全部 6 个）
go test ./tests/ -run '^(TestQA04_PersistenceServer|TestQA03_FingerprintBindingServer|TestQA04_HostDisconnectKeepsNetworkServer|TestQA04_ClientHostTakeoverReplaced|TestQA04_HostTakeoverAndOpenValidationServer|TestQA03_FingerprintChangedDetectedOnReconnect)$' -count=10 -v 2>&1 | tee "$WORK/run/logs/restart-other-count10.log"
# 4) 端口/并发密集测试组多轮（所有者/邀请/锁定/托盘/持久化/权限/分配器；各 10 轮；Windows 参考 191.826s）
go test ./tests/ -run 'TestQA04|TestPort|TestQA05|TestQA06|TestQA07|TestQA08|TestQA01|TestQA03' -count=10 2>&1 | tee "$WORK/run/logs/portdense-count10.log"
# 5) 继承 QA UDP 重连回归在真实 Linux 上多轮（非 race；-race 见 A3.2）
go test ./tests/ -run '^TestQA05_V023MemberReconnectUDPRecovery$' -count=20 -v 2>&1 | tee "$WORK/run/logs/qa-v023-udp-count20.log"
# 6) 整体全量再跑（A2 已跑 -count=2 -shuffle=on；此处再 -count=2 -shuffle=on 以覆盖最新负载状态，或 -count=1；显式 -count 禁缓存）
go test ./tests/ -count=2 -shuffle=on 2>&1 | tee "$WORK/run/logs/qa-tests-shuffle-again.log"
go test ./tests/ -count=1 2>&1 | tee "$WORK/run/logs/qa-tests-again.log"
```

记录每项退出码、`ok` 行与耗时、PASS/FAIL 数量（`grep -c '^--- PASS'` 或 `go test -json` 摘要）、`PORT_CONFLICT` 命中数（期望 0；注意测试输出中 `PORT_CONFLICT` 可能作为其它负向断言的期望文本出现，只看 `--- FAIL` 与失败断言上下文）、`timed out waiting for`/`udp echo` 失败数（期望 0）、`DATA RACE`（非 race 运行应无）。`-count=500` 因环境时间确实不足未跑时记 `NOT RUN（时间不足）` 与已完成档位（`-count=200/300` 不得以时间不足为由跳过；本项为最高优先，请优先安排），不得虚报。任何 QA04 失败（尤其 `PORT_CONFLICT`、`listen_errors` 含 `address already in use`、回显 EOF/强制关闭/超时）按 P0 缺陷记录，写明 `-count`、是否 `-race`、内核/CPU/内存/是否虚拟化/临时端口范围/是否并行负载，并附完整诊断；**不要用增加 sleep/降低并发/修改断言来“修复”测试**。若失败是 `CreateTunnel(...): PORT_CONFLICT`，请额外记录是否同一测试内端口重复、分配器实际返回值（若 `-v` 日志含诊断）与是否稳定复现，按 **LN-R023-01 未关闭/重新打开**记录；若失败是 `udp echo ... timed out` / 等待隧道屏障超时且诊断显示 `listen_errors` 中 `bind: address already in use` 且该端口位于 OS 临时范围或测试夹具范围之外，请如实记录为 LN-R023-02 相关测试/产品边界并仍按 P0 缺陷流程报告（不得静默放过或改测试掩盖）。

---

## 4. 阶段 B：Docker / Compose 8443/udp 实机（P0 冒烟；无 Docker/权限则如实 `NOT RUN`/`BLOCKED`）

> 目的：确认 **v0.2.4** 镜像版本元数据（服务端运行时逻辑与 v0.2.3 相同）与 v2 持久化/握手/角色邀请冒烟在真实 Linux Docker 上正常。**不要求**重演 v0.2.0 历史任务书的全部 E2E 矩阵。推荐复制源码到一次性 `$WORK/docker-src` 以免污染 `$ROOT`；**不要把测试生成的密钥/配置写回源码树**。以下命令沿用 `$WORK/$SECRETS/$COMPAT/$ROOT/$OLDROOT/$BIN`。历史 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) §4 的 B1–B4 含同型命令与 v0.2.3 已实测通过记录，可作详细参考（把版本期望改为 `0.2.4`/`2.0.4`；旧版仍为 `0.2.0`）；下述为 v0.2.4 要点。

### B1. 构建镜像与版本（P0）

```bash
mkdir -p "$WORK/docker-src" "$WORK/run/logs"; chmod 700 "$SECRETS"
SRC="$WORK/docker-src/src"; cp -a "$ROOT" "$SRC"          # 一次性副本；$ROOT 保持只读
cd "$SRC/deploy"
docker compose build 2>&1 | tee "$WORK/run/logs/docker-build.log"     # Dockerfile 默认 ARG VERSION=0.2.4
docker run --rm gamelink-server:local version 2>&1 | tee "$WORK/run/logs/docker-version.txt"
# 期望精确：gamelink-server 0.2.4 (protocol v2)
```

记录镜像 ID、`docker compose build` 的 `VERSION/ARG` 证据（Dockerfile 默认 `0.2.4`）、镜像内 `/usr/local/bin/gamelink-server version`。若仍显示旧版本：检查是否复用了旧标签/缓存（`docker compose build --pull --no-cache` 后重试），仍不对按 P0 缺陷记录。无法拉取基础镜像/无网络/无 Docker 权限 → `BLOCKED（环境）`。若在环境变通上使用临时 `build.extra_hosts`/镜像代理/`/etc/hosts` 映射，须在报告如实记录并在清理时恢复，不改源码/模板。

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
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/docker-logs.txt" || true)"; done   # 期望 0；另确认日志显示版本 0.2.4、监听 0.0.0.0:8443
```

若 `healthy` 一直不健康/`bind: permission denied`：记录 `docker inspect --format '{{json .State.Health}}'`、日志和配置；常见原因是 `init` 漏 `--listen 0.0.0.0:8443`、数据目录属主不对或旧 v1 残留。**不要**加 `cap_add`/`privileged`/root/`ports:` 来“修好”；环境问题标 `BLOCKED`，产品/模板问题按缺陷记录。

### B3. 真实 CLI 2.0.4 握手、建房、角色/邀请与 v2 持久化冒烟（P0）

宿主机用 `$BIN/gamelink-client`（`2.0.4`）与独立一次性数据目录 `$WORK/run/docker/{host,member}`；host 网络下容器监听宿主 `127.0.0.1:8443`。所有 `invite new/show` 明文只写 `$SECRETS/docker/`（`mkdir -p "$SECRETS/docker"; chmod 700 "$SECRETS/docker"`）。若新 shell：`DC="$WORK/docker-src/src/deploy"`、`C="$BIN/gamelink-client"`、`S="127.0.0.1:8443"`、`DH="$WORK/run/docker/host"`、`DM="$WORK/run/docker/member"`。

```bash
mkdir -p "$WORK/run/docker/logs" "$SECRETS/docker"
"$C" --data-dir "$DH" host add --server "$S" --host-key "$DOCKER_HOST_KEY" >/dev/null
"$C" --data-dir "$DH" --json host trust --server "$S" --fingerprint "$DOCKER_FP" --yes > "$WORK/run/docker/trust.json"   # confirmed=true
"$C" --data-dir "$DH" --json host create --server "$S" --name "Docker Smoke 024" > "$WORK/run/docker/host-create.json"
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

### B4（可选）. v0.2.0→v0.2.4 保数据升级抽检（Docker 8443/udp；仅当随包附带 v0.2.0 兼容输入）

> **定位**：v0.2.3 外部 B4 v0.2.0→v0.2.3 已 PASS；v0.2.4 服务端产品代码与 v0.2.3 相同、仅版本字符串变化；因此 **v0.2.4 的 B4 属可选抽检，不是必跑项**。若交接附带 `dist/compat/game-link-v0.2.0-source.tar.gz` + `COMPAT-SHA256SUMS`（校验 OK），建议执行；未附带记 `NOT RUN（未附带兼容输入）`，不阻断。**不得用 v0.2.4 二进制冒充旧版，也不得用伪造的旧 `state.json` 代替真实 v0.2.0 写出的数据。** 详细脱敏步骤与断言可参考历史 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) §4 B4（把目标版本改为 `0.2.4`/`2.0.4`；旧版仍 `0.2.0`/`2.0.0`），要点：
>
> 1. 用 `$OLDROOT` 在 `$WORK/upgrade/old-src` 构建 `gamelink-server:0.2.0-old`（`version` 精确 `gamelink-server 0.2.0 (protocol v2)`）与旧 CLI `gamelink-client-0.2.0`（`2.0.0 (gamelink/2, ALPN gamelink/2)`）；独立数据目录（`chown 65532:65532`、0700）用旧镜像 `init --listen 0.0.0.0:8443`，旧 CLI 建房 → 成员访客 → 提升管理员 → 管理员 A(7d)/B(1d) → 房主建 TCP 隧道（回环外端口如 `39021`，避开临时范围）；记录脱敏基线元数据。
> 2. 正常停旧容器（SIGTERM，备份数据目录）→ 从 `$ROOT/deploy` 构建 `gamelink-server:0.2.4-new`（`--build-arg VERSION=0.2.4`）→ 同一数据目录、不重新 `init`、不删数据，以同加固参数启动；核对运行/镜像 `version`=`gamelink-server 0.2.4 (protocol v2)`、`healthy`、`healthcheck` exit 0、加固属性同 B2、`ss` 仅 UDP 8443。
> 3. 数据保持：`server.json`/证书/私钥哈希不变（`state.json` 因正常落盘可能变化，以内容元数据为准）；state `version=2`、原网络/成员（role=admin）/邀请（A replaced、B active）/隧道仍在；无明文密钥/邀请码/载荷。
> 4. 旧码仍可导入：用全新 v0.2.4 CLI 数据目录 + **不同合成指纹**（`sudo unshare -u` 改主机名，或一次性容器 `--hostname`，或第二台测试机）导入旧的仍有效邀请码 B → 成功作为**访客**加入；若三种方式都不可用，该子项记 `BLOCKED/NOT RUN`，不写成成功。
> 5. 清理：删除自己创建的升级容器/临时镜像/旧数据备份与 `$WORK/upgrade`；不附原始数据/凭据。
>
> **判定（仅当执行时）**：`COMPAT-SHA256SUMS` 收到行全部 OK；旧镜像/旧数据确由 v0.2.0 生成；未重新 `init`；v0.2.4 版本/健康/加固/仅 UDP 8443；原数据保留；旧有效邀请码独立指纹导入成功；state v2、无明文、无丢失。若执行中任何不符按 P0 兼容缺陷记录（即使 B4 可选，执行了就必须如实判定）。

---

## 5. 阶段 C：systemd 原生 443/udp 实机（P0 冒烟；无 systemd/权限/一次性主机则如实 `NOT RUN`/`BLOCKED`）

> 仅在**一次性测试机/非生产主机**执行；已有生产数据的机器不做。版本期望改为 `0.2.4`/`2.0.4`；详细脱敏脚本参考历史 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) §5（旧版仍 `0.2.0`）。以下为 v0.2.4 要点命令。

### C1. 构建/安装 0.2.4、初始化与权限收尾（P0）

```bash
cd "$ROOT"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.4" -o "$BIN/gamelink-server-linux" ./cmd/gamelink-server
sudo install -m 0755 "$BIN/gamelink-server-linux" /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version 2>&1 | tee "$WORK/run/logs/systemd-version.txt"     # 期望精确 gamelink-server 0.2.4 (protocol v2)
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
sudo journalctl -u gamelink-server -n 80 --no-pager 2>&1 | tee "$WORK/run/logs/systemd-journal.txt"   # 应含版本 0.2.4/监听 0.0.0.0:443；不含密钥/明文载荷/PRIVATE KEY
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/systemd-journal.txt" || true)"; done    # 期望 0
sudo ss -lunp | grep -F ':443' | tee "$WORK/run/logs/systemd-ss-udp.txt"    # 期望仅 gamelink-server UDP 0.0.0.0:443
sudo ss -lunpt | grep -E 'gamelink-server.*:443' || true                    # 不应有 TCP 443 监听
systemctl show gamelink-server -p User -p Group -p AmbientCapabilities -p CapabilityBoundingSet -p NoNewPrivileges -p ProtectSystem -p StateDirectory -p ReadWritePaths --no-pager | tee "$WORK/run/logs/systemd-show.txt"
# 期望 User/Group=gamelink、AmbientCapabilities/CapabilityBoundingSet 仅 CAP_NET_BIND_SERVICE、NoNewPrivileges=yes、ProtectSystem=strict、StateDirectory=gamelink、ReadWritePaths=/var/lib/gamelink
```

若 active 失败：保留 `systemctl status --no-pager -l`、`journalctl -u gamelink-server -n 100 --no-pager` 与 `ss` 输出；常见原因：443 被占用、单元路径/权限不符、`init` 漏 `--listen 0.0.0.0:443`。按环境/产品/模板原因区分并如实记录。**不要**改单元为 root/CAP 放宽来通过。

### C3. systemd 版真实 CLI 2.0.4 冒烟：握手/建房/角色/邀请 + 重启持久化（P0）

宿主机用 `$BIN/gamelink-client`（`2.0.4`）；`S=127.0.0.1:443`；数据目录 `$WORK/run/systemd/{host,member}`；凭据只进 `$SECRETS/systemd/`（`SH="$WORK/run/systemd/host"`、`SM="$WORK/run/systemd/member"`、`C="$BIN/gamelink-client"`）。

```bash
mkdir -p "$WORK/run/systemd/logs" "$SECRETS/systemd"; chmod 700 "$SECRETS/systemd"
"$C" --data-dir "$SH" host add --server "$S" --host-key "$HOST_KEY" >/dev/null
"$C" --data-dir "$SH" --json host trust --server "$S" --fingerprint "$FP" --yes > "$WORK/run/systemd/trust.json"     # confirmed=true
"$C" --data-dir "$SH" --json host create --server "$S" --name "Systemd Smoke 024" > "$WORK/run/systemd/host-create.json"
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

记录每个退出码/断言；若 `systemctl restart` 后不健康/状态丢失/角色未持久/邀请历史缺失 → P0；若状态/日志出现明文密钥/邀请码 → 高优先级安全缺陷。C1–C3 结束（一次性机）先 `sudo systemctl disable --now gamelink-server`，清理测试单元与 `/etc/gamelink`、`/var/lib/gamelink`、`$SECRETS/systemd`、`$WORK/run/systemd` 临时数据。

### C4（可选）. C-upgrade：systemd 原生 v0.2.0→v0.2.4 保数据升级抽检（仅当附带 v0.2.0 兼容输入）

> **定位与 B4 相同**：v0.2.3 外部 C-upgrade v0.2.0→v0.2.3 已 PASS；v0.2.4 服务端产品代码相同、仅版本字符串变化；**C-upgrade 为可选抽检，不是必跑项**。未附带兼容输入记 `NOT RUN（未附带兼容输入）`，不阻断。无 systemd/无权限/无一次性主机则 `NOT RUN`/`BLOCKED`。**不得对已有生产数据的主机执行。** 详细步骤参考历史 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) §5 C4（版本期望改为 `0.2.4`/`2.0.4`；旧版仍 `0.2.0`/`2.0.0`），要点：
>
> 1. 从 `$OLDROOT` 构建旧二进制 `gamelink-server-0.2.0`（`gamelink-server 0.2.0 (protocol v2)`）与旧 CLI `2.0.0`；安装旧二进制、清理后全新 `init --listen 0.0.0.0:443`、权限收尾、安装 `$ROOT/deploy/gamelink-server.service`、启动并确认 active/health/仅 UDP 443/加固属性。
> 2. 用旧 CLI 创建：房主建房 → 成员访客 → 提升管理员 → 管理员 A(7d)/B(1d)（A replaced、B active）→ 房主建一条 TCP 隧道；记录脱敏基线（state v2、网络数、成员 role、邀请状态、隧道参数、配置/证书/私钥哈希）。
> 3. 正常停旧服务（SIGTERM）；**不删除 `/etc/gamelink`、`/var/lib/gamelink/state.json`，不执行 `init`**；从 `$ROOT` 构建 v0.2.4 二进制（`-X main.version=0.2.4`，默认也是 `0.2.4`）仅替换 `/usr/local/bin/gamelink-server`；`version` 期望 `gamelink-server 0.2.4 (protocol v2)`；`systemctl start gamelink-server`。
> 4. 核对 active、`healthcheck` exit 0、仅 UDP 443、`systemctl show` 加固属性、配置/证书/私钥哈希不变（指纹不变）、state 属主 `gamelink:gamelink` 0600 且 `version=2`、原网络/成员（role=admin）/邀请/隧道仍在、无明文泄漏。
> 5. **旧码仍可导入**：用 v0.2.4 CLI 全新数据目录 + 独立合成指纹（`sudo unshare -u` 改变命名空间内主机名，或第二台测试机）导入旧有效邀请码 B → 成功作为访客加入；无法获得独立指纹则该子项记 `BLOCKED/NOT RUN`；示例：`sudo unshare -u sh -c 'hostname gl-upgrade-guest024; exec "$1" --data-dir "$2" --json import "$3"' sh "$C" "$GSD" "$B_CODE"`（输出重定向到 `$SECRETS`，`sudo chown -R "$(id -u):$(id -g)" "$GSD"` 交还属主；不打印邀请码明文）。
> 6. 清理：停止/禁用测试单元、`daemon-reload`、移除测试单元与 `/etc/gamelink`、`/var/lib/gamelink` 测试数据、删除 `$WORK/upgrade`；确认无残留监听。
>
> **判定（仅当执行时）**：与 B4 同型；任何不符按 P0 兼容缺陷记录；仅环境/未附带 compat 才 `NOT RUN`/`BLOCKED`（不阻断 v0.2.4 整体）。

---

## 6. 条件阶段 D：公网可达性与防火墙（需真实云测试机 + 第二台外网主机；不修改生产主机）

- **推荐方式**：在一台**一次性真实云测试机**（非生产；优先空载）上部署 v0.2.4（Docker host 网络 8443/udp 或 systemd 443/udp），放行云安全组/防火墙仅所需 UDP 端口（如 `8443/udp` 或 `443/udp`）与受限 SSH；从**第二台外网主机**验证：UDP 端口可达（如发送 QUIC 初始包观察响应，或用 `gamelink-client --data-dir <临时空目录> preview/host trust --server <PUBLIC_IP>:8443 --fingerprint <已核对指纹>` 经公网探测并核对证书指纹；仅探测、不发送真实凭据）；确认其它端口（含 TCP 443/8443 及无关 UDP）不可达；确认 `ss -lunp` 只见预期 UDP 监听。
- 若条件允许，可作额外观察（非 P0）：经公网/真实 NAT 用两台不同外网主机运行 v0.2.4 客户端与回显目标，覆盖一次多所有者 UDP/TCP 重连恢复（玩家 UDP 隧道真实退出后同目录重开，请求者立即发送应回显），并确认 `external_port` 选在非临时范围；记录公网 RTT/丢包环境，不把单次观察夸大为“长稳”。
- 无第二台外网主机、无法控制云安全组或不允许部署测试机：`NOT RUN（条件不具备）`。**不得在未获授权的生产主机/生产防火墙上做任何修改或探测**；回环/本机健康检查/端口扫描猜测不等于公网可达，不得推断通过。地址仅用 `<PUBLIC_IP>:8443` 占位；报告不写真实公网 IP/域名。**高配主机不能替代第二台外网主机；D 不是代码正确性的前置门禁。**

---

## 7. 条件阶段 W：Windows 人工复核清单（v0.2.4 候选 exe）

> 若测试方同时可访问可交互 Windows 10 2004+/11 桌面 + WebView2 Runtime：用**隔离数据目录**（如 `$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-retest-v024'`）与随附/候选 `GameLink.exe` 逐项复核并记录 PASS/FAIL；无 Windows 桌面则报告中列 `NOT RUN（无 Windows 桌面，v0.2.4 exe 未启动）`，不得以 Linux/前端/Go 测试替代。**先核对 exe 实际 SHA-256/SHA256SUMS 与 PE 版本 0.2.4（固定 0.2.4.0）；不要绕过 SmartScreen 或使用来源不明 exe。** 候选 SHA-256 `f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`（15,796,736 字节，约 15.06 MB，mtime `2026-12-25 19:57:47 +08:00`），最终以随附 `SHA256SUMS` 为准；历史 v0.2.3 `d08f2316…a5c9fc`、v0.2.2 `c321aa3e…2e71b` 与 v0.2.1 `e2ba25a3…7434` 仅历史。

1. **启动与版本**：exe 启动出现 WebView2 主窗口，无网络时真实空态、侧栏就绪；通知区出现 Game Link 图标；「关于」显示桌面 `0.2.4` / `gamelink/2`。若 SmartScreen 提示，不绕过；记录提示现象并停止该项或由维护者签名后另测。
2. **托盘基本交互**：左键单击/双击恢复/显示主窗口；右键菜单「显示主窗口 / 开启所有隧道 或 关闭所有隧道（无自有可操作隧道时置灰）/ 退出 Game Link」；真实联机中验证动态文案与「部分跳过/失败」摘要，确认锁/配额/访客保留不被绕过。
3. **关闭询问三态与记住选择**：「每次询问」点 X 弹询问框，默认焦点「最小化到托盘」；Esc 或点「最小化到托盘」隐藏，进程/连接/隧道继续；再次点 X 仍弹；勾选「不再询问，记住我的选择」+「最小化到托盘」→ 偏好变为最小化到托盘并重启后生效；或勾选 +「关闭客户端」→ 进程退出、托盘图标消失、偏好变为直接退出、重启后点 X 直接退出不弹窗。分别设「最小化到托盘」「直接退出」后验证；托盘「退出 Game Link」始终直退不二次确认。
4. **自动连接/重启恢复**：退出后同目录重启，服务器/固定指纹/建房密钥/网络档案恢复（启用且非终态网络在 autoConnect 开启时自动上线；终态不自动连）；任务栏最小化按钮是普通最小化，与托盘隐藏不同；偏好为每次询问/最小化到托盘时执行 Windows 关机或注销 → 应用直接退出、不弹询问框、不阻止关机。
5. **真实联机 + 多所有者 UDP 重连人工复核（继承 v0.2.3 修复，建议必做）**：用 v0.2.4 服务端（Linux 或本地）→ 添加服务器/TOFU 核对/建网 → 管理员或玩家添加 UDP 隧道（以及一条 TCP 隧道作对照），**`external_port` 选非临时范围（如 20000–29999）或固定低位端口**；本机回显目标可用任意临时 UDP/TCP 测试服务（合成本机端口）；第二台设备/VM 以不同硬件/合成环境导入为访客作请求者。**场景**：所有者（玩家/管理员）真实「退出 Game Link」或停止网络 → 请求者看到该 UDP/TCP 隧道离线 → 所有者用同一数据目录重开客户端并重新上线 → **请求者一旦看到隧道恢复 online 就立即发送 UDP（多次、含可选大包分片）**，应正常回显；随后再次发送 UDP 与 TCP 连接也应成功；重复 3 次以上并记录任何偶发失败/延迟。同时在所有者离线期间确认无回复、所有者重开后角色/成员 ID 保持。**LN-R023-02 人工观察（可选）**：若刻意把 `external_port` 选在临时端口范围并重复重连出现回显持续失败/客户端 `ListenErrors` 含 `address already in use`，记录为已知产品边界证据（不要求复现；不要据此改产品运行时）；换用非临时范围端口应正常。补充核对：UDP 大包（>约 1160 字节）分片、离线无回复、锁定/配额/访客保留不被托盘绕过、踢出终态/新码被拒、房主删除网络终态 `NETWORK_DELETED`、房主离线成员隧道仍可用等界面/日志语义。**LN-002 沿用**：管理员/玩家生成并替换多张邀请码，确认自己的邀请记录含 `replaced` 与 `active`；真实退出客户端并用同一数据目录重启后首屏「邀请码」记录立即完整（无须手动刷新/等待），管理员看到当前玩家/访客的可见记录且不含房主/同级管理员，玩家仅自己历史；角色降为玩家后旧码变为 `invalid/role_changed` 且旧码明文清除，玩家可生成 600 秒码。核对 UI 提示、toast、日志与上述语义一致，记录任何不一致。
6. **真实硬件指纹（可选）**：若可重置测试机，记录加入后 `config.json` 只有指纹哈希（不含原始分量）；改变硬件/重装后启动 → `FINGERPRINT_CHANGED` 终态、旧身份作废、不自动重连；新码可重新加入为访客；旧记录由房主移出后旧指纹拉黑。无法实际改硬件则注明“真实硬件变化未实跑，仅依赖 `tests/` 合成注入证据”。
7. **升级保留（可选人工抽检）**：若本机已有 v0.2.3/v0.2.2/v0.2.1/v0.2.0 的旧数据目录，替换为 v0.2.4 exe 后同目录启动，核对服务器/固定指纹/建房密钥/网络档案/邀请历史/隧道恢复，无需重新导入。该项不能替代 Linux B/C 的实机升级验证。
8. **清理**：退出测试客户端/服务端，删除隔离数据目录与临时邀请码；测试凭据均一次性。

---

## 8. 判定规则、缺陷记录与报告格式

### 8.1 必过项（P0）与结论

- **A1/A2**：Linux 上构建/版本精确 `0.2.4`/`2.0.4`、`gofmt`/`vet` 干净；无 `.git` v0.2.4 归档副本 `go test -count=1 ./...` exit 0；`tests/ -count=1 -v` 全部顶层通过（编写时 44 个：37 个既有 + 7 个 `TestPortAllocator*`）且 LN-001 `GLFILE2` 运行分支实际 PASS、LN-002 两项实际 PASS、`TestQA05_V023MemberReconnectUDPRecovery` 实际 PASS、`TestQA04_ClientHostOfflineRestartAndDelete` 实际 PASS、`TestPortAllocator*` 全 PASS；`tests/ -count=2 -shuffle=on` exit 0（编写时期望约 88 PASS / 0 FAIL）；`QA10` 的 `version_metadata_v024` PASS。
- **A3（P0，第二优先）**：`CGO_ENABLED=1 go test -race -count=1 ./...` **连续至少 5 轮（建议 8 轮）每轮** exit 0、0 `DATA RACE`/`WARNING`、0 FAIL；`client -race -run '^TestMultiOwnerTCPAndUDP$' -count=100` **100/100**；owner-ready `-race -count=100` **100/100**；`TestServerRestartAndClientRestartRecovery -race -count=20`（建议 50）全 PASS；同步 3 测试 `-race -count=20` 全 PASS；client 全包 `-race -count=3 -shuffle=on` exit 0、0 race；`TestPortAllocator* -race -count=3` 全 PASS、0 race；建议项（`TestQA05_V023MemberReconnectUDPRecovery -race -count=50`、QA04 `-race`）如实记录实际档位；root 与普通用户下 Unix 属主测试实际 PASS。缺 gcc/cgo → A3 `BLOCKED`，整体不得写 PASS。
- **A4.4/A4.6**：管理员 5/5 一次性 `invite list` 立即 2 条（A replaced/replaced、B active，不含房主）；降玩家后 6/6 立即 3 条（A replaced、B invalid/role_changed、C active/player/600s，仅自己）；房主 4 条全含；`invite show` 匹配当前码；原始列表无密钥字段；无重试/额外刷新/sleep 才补齐。
- **A5（最高优先，关闭 LN-R023-01 的直接依据）**：`TestPortAllocator* -count=1`（及 `-count=50`）PASS；**QA04 `-count=200` 与 `-count=300` 全部 PASS、0 FAIL、0 `PORT_CONFLICT`**（`-count=500` 建议执行并全部 PASS；确因时间不足未跑 `-count=500` 须记 `NOT RUN` 并说明，不得虚报；`-count=200` 与 `-count=300` 任一失败或未跑均不得关闭 LN-R023-01）；其它 restart/接管/断线抽检各 10 轮 PASS；`TestQA05_V023MemberReconnectUDPRecovery -count=20` PASS；端口密集组 `-count=10` PASS；整体 `tests` 再跑稳定；任何 FAIL 未关闭 → 不得整体 PASS。
- **B1–B3（环境可用时）**：镜像/运行时 `version`=`gamelink-server 0.2.4 (protocol v2)`；全新卷 `init --listen 0.0.0.0:8443`、`healthy`、`65532`/只读/host/`CapDrop=ALL`/无 `CapAdd`/`no-new-privileges`、`healthcheck` exit 0、`ss` 仅 UDP 8443；B3 握手/建房/角色/邀请冒烟（CLI 2.0.4）、一次性 `invite list`、重启后角色/邀请仍持久且 `state.json` v2/0600/`65532`、无明文密钥/邀请码/载荷/原始指纹；日志无敏感且显示 0.2.4。环境无 Docker/权限 → B `NOT RUN`/`BLOCKED` 并说明，整体不得写完整 PASS。
- **B4（可选，仅附带 compat 且执行时）**：同历史 B4 判据（旧镜像/旧数据由 v0.2.0 生成；未重新 `init`；0.2.4 版本/健康/加固/仅 UDP 8443；原数据保留；旧有效邀请码独立指纹导入成功；state v2 无明文无丢失）。未附带 compat → `NOT RUN（未附带兼容输入）`，**不阻断**。
- **C1–C3（环境可用时）**：0.2.4 二进制、`init`/权限收尾、`active`、`healthcheck` exit 0、仅 UDP 443、`gamelink` 非 root + 仅 `CAP_NET_BIND_SERVICE` + `ProtectSystem=strict` 等；C3 握手/建房/角色/邀请冒烟（CLI 2.0.4）、`systemctl restart` 后健康/角色/邀请持久、`state.json` v2/0600/`gamelink` 属主、无明文敏感；日志无敏感且显示 0.2.4。环境无 systemd/无法安装 → C `NOT RUN`/`BLOCKED` 并写明原因，整体不得写完整 PASS。
- **C-upgrade（可选，仅附带 compat 且执行时）**：与 B4 同型判据；未附带 compat → `NOT RUN（未附带兼容输入）`，不阻断。
- **归档**：v0.2.4 `SHA256SUMS` 已收到文件全部 OK；v0.2.4 归档含 `tests/qa_port_allocator_test.go`、`docs/release-v0.2.4.md`、`docs/server-retest-v0.2.4.md`、`tests/QA-REPORT.md` §12 且无 `.git`/无真实密钥/证书/状态/构建产物；兼容输入（若附带）校验只走 `COMPAT-SHA256SUMS` 且未混入 v0.2.4 发布清单；完整性说明清楚。

### 8.2 非阻塞/条件项（如实报告）

- D 外部可达性（无条件/无授权测试机 → `NOT RUN`）；W Windows 人工（无桌面 → `NOT RUN`）；可选 B4/C-upgrade（未附带 compat → `NOT RUN（未附带兼容输入）`，不阻断）；`v0.2.3→v0.2.4` 实机替换抽检（有旧产物/环境时可选）；真实硬件指纹变化；`wails build` 重建（发布流程职责）；完整旧 v0.2 语义/多成员 CLI 实机演练（单机指纹限制；由 A2/A3 的 `tests/`、`client` Linux 运行与桌面/Windows 集成覆盖）。**B1–B3/C1–C3 本身仍是 0.2.4 的 P0 冒烟项**：有 Docker/systemd 环境时应执行；因环境缺失无法执行时如实 `BLOCKED/NOT RUN`，不得默认视为通过或省略而不写原因。

### 8.3 结论判定

- **全部 P0 项 PASS** → **PASS（Linux 聚焦复测范围；A5 + A3 为核心）**，注明非 P0 `NOT RUN` 与替代证据（如“多成员 UDP 重连由 `client`/`tests` 在 Linux `-race` 通过，非 CLI 实机”）。任何 P0 FAIL → 整体 **FAIL**，按 §8.4 记缺陷并给最小复现。P0 因环境阻塞无法执行（无 Docker/无 systemd/无 gcc/无法 sudo/交付未冻结）→ 对应阶段 `BLOCKED/NOT RUN`，整体只能写“已完成 X/Y 阶段，Z 因环境/交付未执行”，不得写成完整 PASS。
- **LN-R023-01 外部关闭判定**：仅当 **A5 的 QA04 `-count=200` 与 `-count=300`（建议档 `-count=500` 若执行）全部 PASS、0 FAIL、0 `PORT_CONFLICT`**、`TestPortAllocator*` 回归 PASS、其它 restart/端口密集/整体 tests 稳定，且 A2/A3 中无与端口分配器相关的失败时，才可写 `LN-R023-01 closed（外部 Linux 实测：QA04 -count=200/-count=300 全 PASS，0 FAIL，0 PORT_CONFLICT）`；若仅完成了 `-count=20/50` 或只跑了 Windows/WSL2，只能写 `LN-R023-01 待外部 A5 复测`，不得写已关闭。
- **LN-R022-01 继承状态**：已由 v0.2.3 外部 `-race` 关闭；若本轮 A3 出现该修复相关失败（MultiOwner/owner-ready/restart/QA05 UDP 回显超时、`TUNNEL_NOT_FOUND`、失败或 race），按 §8.4 记为 `LN-R022-01 reopened` 的 P0 缺陷并给完整栈/轮次/负载/复现；若 A3 未执行/被阻塞，写“LN-R022-01 继承证据仍为 v0.2.3 外部关闭；v0.2.4 回归未执行”。
- **缺陷分类**：产品实现缺陷（客户端运行时/服务端/共享包）、测试代码/夹具缺陷、部署模板缺陷、升级兼容缺陷、文档与实现不一致、测试环境/交付问题（给依据）；另注明“已知产品边界 LN-R023-02”不要误归为新增产品实现回归，但若其在最终夹具/外部环境中导致测试失败仍须按 P0 记录。

### 8.4 缺陷条目（每个 FAIL/异常一条；新缺陷不要复用已关闭的 LN-001/002/003/LN-R021-01、LN-R022-01；LN-R023-01 若复现按 reopened 记录；若 `-race` 复现 UDP 回显超时/`TUNNEL_NOT_FOUND`，作为 **LN-R022-01 重新打开的 P0 缺陷**记录完整栈/轮次/日志/耗时/主机负载，不得另起无关编号淡化；若为其它测试不稳定，按测试缺陷记录）

```text
ID：LN-R024-xx（若为 LN-R023-01 复现注明 LN-R023-01 reopened；若为 LN-R022-01 复现注明 LN-R022-01 reopened）
严重级别：blocker / high / medium / low / 环境阻塞
所属阶段与步骤：A1/A2/A3.1/A3.2/A3.3/A4.4/A4.6/A5（注明 -count 与是否 -race）/B1/B2/B3/B4/C1/C2/C3/C4/D/W …
组件与版本：gamelink-server 0.2.4 / client 2.0.4 / desktop 0.2.4 / tests 端口分配器或同步屏障 / deploy / docs / 可选 v0.2.0 兼容输入（旧版 0.2.0/2.0.0）
环境：OS、内核、nproc、内存、是否虚拟化、Go、gcc、Docker/Compose 或 systemd 版本、root/普通用户、CGO_ENABLED、OS 临时端口范围、是否空载/并行负载
复现命令（脱敏）：……
期望结果：……（引用协议/文档章节或本任务书）
实际结果：……（错误码/退出码/关键日志/是否 DATA RACE/PORT_CONFLICT/ListenErrors/attempts 诊断；不含真实密钥/邀请码/公网地址/本机用户名）
最小复现/频率：……（如 -count=300 中 n 次 / -race 完整第几轮/定向压力第几轮；出现轮次/时间戳/是否可重复）
证据文件：$WORK/run/logs/…（脱敏；不附原始凭据）
```

### 8.5 报告结构（交付 `retest-report-v0.2.4.md` 或等价文件）

1. **结论摘要**：总体 PASS/FAIL/部分（列明 P0 通过/失败/未执行数量）、是否建议放行、未实跑边界；**单独突出 A5：QA04 `-count=200/300/500` 的 PASS/FAIL 计数、耗时、`PORT_CONFLICT` 数、`ListenErrors`/回显失败数与 **LN-R023-01 外部关闭判定**；其次 A3：连续多轮完整 `-race` 每轮 exit/计数/耗时/DATA RACE 数、定向 MultiOwner/owner-ready/restart/QA05_V023/TestPortAllocator 结果**；B1–B3/C1–C3 与（可选）B4/C-upgrade、D/W 结果；明确 A3/A5 是否在空载下顺序执行。
2. **环境与归档校验**：环境表（含是否虚拟化、是否空载、资源规格、OS 临时端口范围，说明测试主机建议的落实：4 vCPU VM 是否足够/是否使用更高规格）；v0.2.4 `SHA256SUMS` 核对结果（各文件 OK/FAIL，是否含 exe 未在本机）；可选兼容输入 `COMPAT-SHA256SUMS` 核对结果与旧版来源核对（`0.2.0`/`2.0.0`/Dockerfile `0.2.0`）或未附带说明；解压路径/无 `.git`/无密钥核对；被测版本字符串（`0.2.4`/`2.0.4`）；归档内确认 `tests/qa_port_allocator_test.go` 存在；明确两套清单未混用。
3. **逐阶段结果表**：A1、A2、A3.1（**逐轮一行**：轮次/退出码/FAIL 标记/DATA RACE 标记/耗时/结果）、A3.2a/b/c/d/e/f/g/h、A3.3、A4.4、A4.6、**A5（QA04 各 `-count` 的 PASS/FAIL、耗时、`PORT_CONFLICT`、`ListenErrors`/超时诊断数；`TestPortAllocator` 各档；restart 抽查；QA05_V023；整体 tests）**、B1–B3、B4（可选）、C1–C3、C-upgrade（可选）、D、W；每项 `PASS/FAIL/NOT RUN/BLOCKED` + 证据文件/关键断言（脱敏）。
4. **缺陷列表**：按 §8.4；观察/建议（非缺陷，如 QA05_V023 日志中出现个别 `attempts=2` 但同轮成功、或测试方自做的 `external_port` 位于临时范围的对照观察）单列。
5. **未运行项与替代证据**：逐项说明原因与是否影响结论；不得把替代证据写成 CLI/实机/外部 `-race`/A5 已通过。
6. **清理确认**：已停止/删除的进程、容器、服务、旧版镜像/二进制副本、旧数据备份、临时凭据/数据；测试机无残留监听。
7. **附件清单**：脱敏日志（`server-version.txt`、`client-version.txt`、`client-version-json.txt`、`go-test-all.log`、`qa-tests-v.log`、`qa-tests-shuffle.log`、`port-allocator-v.log`、`port-allocator-count50.log`、`qa04-fenced-count200/300/500.log`、`restart-other-count10.log`、`portdense-count10.log`、`qa-v023-udp-count20.log`、`qa-tests-shuffle-again.log`、`qa-tests-again.log`、`race-all-round-*.log`、`race-all-summary.txt`、`race-client-multiowner-udp-count100.log`、`race-client-owner-ready-count100.log`、`race-client-restart-count20.log`、`race-client-synced-count20.log`、`race-client-all-count3-shuffle.log`、`race-qa-v023-udp-count50.log`、`race-port-allocator-count3.log`、`race-qa04-count10.log`（若跑）、`owner-tests-*.log`、`ln002-admin-*.json`、`ln002-player-*.json`、`ln002-host-list.json`、`docker-*.log/txt`、`upgrade-*`、`systemd-*.txt` 等）；**不要附 `$SECRETS` 中的 init/邀请明文文件、原始 `state.json`、旧数据备份或未脱敏日志**。

### 8.6 脱敏要求

- 不写真实公网 IP/域名、真实服务器地址、真实用户名/家目录绝对路径、真实硬件标识；用 `<PUBLIC_IP>`、`$WORK`、`$ROOT` 等占位。
- 不贴完整建房密钥（`glhost_...`）、完整邀请码（`GLI2-...`）、私钥/证书 PEM、DPAPI 密文、原始指纹分量；需要说明时写“已生成且仅存于受保护临时文件，已删除”或只写长度/错误码。
- 可记录 `state.json` 字段名/结构摘要、哈希前缀、测试名、退出码与错误码、PASS/FAIL 计数、`-race` 轮次与 DATA RACE 计数、UDP 诊断中不含密钥的 `attempts`/`rev`/`listen_errors`/`relay_errors`/隧道状态字段、端口号（测试合成回环端口可以记录）；不得附 `$SECRETS` 原文、原始 `invite new` JSON、旧数据备份或未脱敏 `tee` 日志。阶段 W 不写本机用户名/绝对路径/真实截图中的敏感信息。

---

## 9. 快速执行顺序与已知基线

1. 准备 `$WORK`/`$SECRETS`/`$COMPAT`（700）→ 先校验 v0.2.4 `SHA256SUMS` 并解压无 `.git` `$ROOT`（若清单/归档仍为 v0.2.3 旧文件 → `BLOCKED（交付未冻结）`）→ 若附带兼容输入则单独校验 `COMPAT-SHA256SUMS` 并解压 `$OLDROOT`（仅兼容输入；未附带则 B4/C-upgrade 可选记 `NOT RUN`）→ 记录环境/完整性/是否空载/临时端口范围。两套清单不得混用。
2. 阶段 A：A1 构建/版本（`0.2.4`/`2.0.4`）→ A2 `go test -count=1 ./...` / `tests -count=1 -v`（44 顶层）/ `tests -count=2 -shuffle=on` 并核对 LN-001/002、LN-R022-01 回归、`TestPortAllocator*`、`version_metadata_v024` → **A5 最高优先：`TestPortAllocator* -count=1 -v`、`-count=50` → QA04 `-count=200`、`-count=300`（强烈建议 `-count=500`）全部 PASS/0 FAIL/0 PORT_CONFLICT → 其它 restart 抽查 10 轮、端口密集组 `-count=10`、QA05_V023 `-count=20`、整体 `tests -count=2 -shuffle=on` 与 `-count=1`** → **A3 第二优先：连续至少 5 轮（建议 8 轮）完整 `-race ./...` + `client -race -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v` + owner-ready `-race -count=100` + restart `-race -count=20/50` + 同步 3 测试 `-race -count=20` + client 全包 `-race -count=3 -shuffle=on` + `TestQA05_V023MemberReconnectUDPRecovery -race -count=50` + `TestPortAllocator* -race -count=3` +（可选）QA04 `-race` + root/普通用户属主** → A4.0 初始化/建房/成员访客/提升管理员 → A4.4 管理员一次性 `invite list`×5 → A4.6 降玩家/玩家一次性 `invite list`×6 + 房主视角 → 停裸服务端并清理。
3. 阶段 B（若 Docker 可用）：B1–B3 从 `$ROOT` 复制到一次性目录构建 v0.2.4 镜像 → 全新卷 init/healthy/加固/healthcheck/ss/日志 → CLI 2.0.4 冒烟 + LN-002 管理员一次性 + `docker compose restart` 持久化 → 清理；可选 B4 仅在附带 compat 时按 §4.4 抽检 v0.2.0→v0.2.4 并清理。
4. 阶段 C（若一次性 systemd 主机可用）：C1–C3 从 `$ROOT` 构建 0.2.4 → 安装/初始化/权限/active/health/443/加固属性 → CLI 2.0.4 冒烟 + LN-002 + `systemctl restart` 持久化 → 清理；可选 C-upgrade 仅在附带 compat 时按 §5 C4 抽检并清理。
5. 阶段 D（条件，需真实云测试机 + 第二台外网主机）：UDP 可达/其它端口不可达/可选公网重连观察；否则 `NOT RUN`。不修改生产主机。
6. 阶段 W（若有 Windows 桌面）：按 §7 复核 v0.2.4 候选 exe（`f182ae30…f00bf3ca` / 15,796,736 字节 / PE `0.2.4`/`0.2.4.0`），含多所有者 UDP 重连人工联机与 `external_port` 非临时范围建议；否则 `NOT RUN`。
7. 清理临时凭据/数据/旧版副本/旧数据备份；按 §8 撰写脱敏 `retest-report-v0.2.4.md` 并交付。

**编写任务书时的仓库内已知结果（仅供参考；不代表外部 Linux 已实机验证）**：

- **独立 QA（`t5/qa-verify-024`）结论 PASS（Windows 本机可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围）**，详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12。**Windows 原生（非 `-race`）**：QA04 `-count=300` PASS 114.508s、`-count=500` PASS 199.691s（0 FAIL / 0 PORT_CONFLICT）；`TestPortAllocator* -count=1` PASS 0.313s、`-count=50` PASS 13.049s；端口密集子集 `-count=10` PASS 191.826s；`tests -count=2 -shuffle=on` PASS 128.423s（44 顶层×2）；根 `scripts/check.ps1` exit 0（72.4s）；`desktop/scripts/check.ps1` exit 0（tsc；vitest 7 文件 67/67；vite 生产 `index-ChNllan4.js` 361.58 kB/gzip 112.13 kB；Go）；桌面无缓存 Go **22 顶层 PASS + 3 子测试 PASS / 0 FAIL**（3 个真实 `gamelink-server 0.2.4` 子进程 + `client.Manager 2.0.4` 集成）；Windows 无 `.git` 副本（270 文件、无 `.tools`）`tests` **43 顶层 PASS + 1 SKIP / 0 FAIL，子测试 70 PASS**（唯一 SKIP 为按设计不递归的 `TestQA09_SourceCopyWithoutGit`）；QA09/QA10/SecretStoreMagicSync/OldVersionIncompatible/LN-002 全 PASS（`version_metadata_v024`；`candidates=267 textScanned=252 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=37`）。**Windows 原生未启用 `-race`，不得写成 Windows `-race` 通过。**
- **本机 WSL2 Ubuntu 24.04.5 LTS（Linux 6.18 系列内核（WSL2，microsoft-standard-WSL2）x86_64，20 vCPU，Go 1.27.5 linux/amd64，gcc 可用，`CGO_ENABLED=1`；最终工作树无 `.git` 副本 270 文件，单进程顺序）**：QA04 单进程顺序 **3/3×`-count=500` PASS**（131.481s / 136.753s / 133.169s；0 FAIL、0 PORT_CONFLICT、0 bind 错误、0 8s 超时）；`TestPortAllocator* -count=1` PASS 0.033s（Linux 上 wildcard 忙候选子断言实际执行通过）、`-race -count=3` PASS、定向 `-race -run '^TestPortAllocator|^TestQA04_ClientHostOfflineRestartAndDelete$' -count=10` PASS 7.002s；全量 `tests -count=2 -shuffle=on` PASS 57.226s；全量 `go test -race ./tests/ -count=1` PASS 37.738s（exit 0，0 FAIL，0 DATA RACE/panic）。**WSL2 是同一开发机的虚拟化 Linux，不是外部独立主机；上述 WSL2 `-race` 仅覆盖 `tests` 包，v0.2.4 的完整 `-race ./...` 多轮、外部 A5 与真实 Docker/systemd 0.2.4 必须由本任务书给出。**
- **对照实验（诊断用，不是最终代码失败）**：旧分配序列回放 500,000 次 → TCP 重名 232、UDP 重名 14；旧临时范围 `syncfix_a` 在 WSL2 `-count=500` 于 `qa_persistence_test.go:549` 失败：guest `admin-udp` listener `127.77.54.1:54055 … bind: address already in use`（`rev=19`、两隧道 online、`relay_errors=[]`、>10s 不恢复），`syncfix_b/c` PASS；pristine v0.2.3 基线 `-count=300` PASS、`-count=500` 2 次中 1 次 FAIL line510 `udp echo … timed out`（payload31、`PORT_CONFLICT=0`）。最终屏障/非临时范围下未再出现。
- **Linux 交叉（仅编译/静态，Windows Go）**：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 的 `go build ./...`、`go vet ./...`、10 包 `go test -c` 与 `GOARCH=arm64 go build ./...` 全 exit 0（仅编译，不等于运行时通过）。
- **v0.2.4 exe 候选**：15,796,736 字节 / SHA-256 `f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca` / PE `0.2.4`（固定 `0.2.4.0`）、mtime `2026-12-25 19:57:47 +08:00`；`t4` 重建、`t5` 与 `t7` 只读复核未启动；最终以冻结后随附 `SHA256SUMS` 为准。历史 v0.2.3 `d08f2316…a5c9fc`、v0.2.2 `c321aa3e…2e71b` 与 v0.2.1 `e2ba25a3…7434` 仅历史。
- **v0.2.3 外部复测历史结果（来自 `retest-report-v0.2.3.md`，供对照基线）**：总体 FAIL 仅 LN-R023-01；A3 完整 `-race` 8/8、定向全过、0 DATA RACE（4 vCPU VMware，每轮 49–88s）；A1/A2/A3.3/A4.4/A4.6 PASS；A5 QA04 `-count=20` 20/20、`-count=50` 50/50、`-count=200` 199/200（1 次 `PORT_CONFLICT` TCP 38635，夹具端口复用）；B1–B3/C1–C3 PASS；B4/C-upgrade v0.2.0→v0.2.3 PASS；D/W `NOT RUN`；LN-R022-01 closed、LN-R021-01 保持关闭、LN-001/002/003 继承 PASS。
- **交付/冻结状态（`t7/release-v024` 交付时）**：`t7` 已完成最终集成、差异审计、最终快照复跑、`dist/` 旧 v0.2.3 文件清理，并产出 [`final-acceptance-v0.2.4.md`](final-acceptance-v0.2.4.md)；当前 `dist/` 仅含 `GameLink.exe` 候选，无旧 v0.2.3 归档/旧 `SHA256SUMS`/旧交接/旧 `compat/`。**captain 尚未冻结** annotated `v0.2.4` 标签、v0.2.4 源码归档、新版 `SHA256SUMS`、`RETEST-HANDOFF-v0.2.4.md` 与可选兼容输入。若你收到的交付缺少 v0.2.4 归档/新版 `SHA256SUMS`/交接说明（或仍只含 v0.2.3 旧文件/旧清单）：记 `BLOCKED（交付未冻结）`，不得用 v0.2.3 归档/旧清单冒充 v0.2.4。实际交付以随附校验文件与交接说明为准；v0.2.4 的正式发布状态、最终校验值与回填以 [`release.md`](release.md) 与 [`final-acceptance-v0.2.4.md`](final-acceptance-v0.2.4.md) 为准。
