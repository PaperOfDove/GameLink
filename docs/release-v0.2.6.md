# Game Link（鸽链）v0.2.6 发布说明与升级指南

> **版本**：`0.2.6`（**稳定性补丁版本**：修复 GitHub Actions Windows 桌面集成测试临时路径缺陷 CI-01、client 测试端口分配器复用 LN-R025-01、失败错误帧交付加固 LN-R025-02、高负载 VLAN 重连数据面超时 LN-R025-03、CLI VLAN 文档修正 LN-R025-04、交付资产与 Docker 复测建议 LN-R025-05/06；协议仍为 `gamelink/2`；服务端 `0.2.6`、桌面 `0.2.6`（PE 固定 `0.2.6.0`）、客户端核心/CLI `2.0.6`；官方扩展 `virtual-lan 1.0.0` **保持不变**）　**日期**：2026-12-27（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是面向用户、部署者与升级者的 v0.2.6 发布说明与升级指南。完整发布清单/冻结核对记录见 [`release.md`](release.md)；Linux 复测任务书见 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)；独立 QA 复验见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14（§0–§13 为 v0.2.5 及更早历史原文，v0.2.5 报告逐字节归档于 [`tests/QA-REPORT-v0.2.5.md`](../tests/QA-REPORT-v0.2.5.md)）；客户端域补丁说明见 [`client-v2-api.md`](client-v2-api.md) §21；桌面端构建与产物见 [`desktop/README.md`](../desktop/README.md)；协议见 [`protocol.md`](protocol.md)；扩展与虚拟局域网见 [`extensions-vlan-guide.md`](extensions-vlan-guide.md)、[`extensions.md`](extensions.md)、[`virtual-lan.md`](virtual-lan.md)。
>
> **发布状态（已由 captain 冻结并发布）**：实现 `t1`–`t5`、独立 QA `t6`/`t4`、文档 `t7`、最终集成 `t8` 均已完成；`t8` 完成了差异/安全审计、最终快照串行复跑、旧 `dist/` 清理、[`final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md) 与本组文档回填（并经 captain 授权仅修正 `server/failframe_test.go` 丢包夹具误报，产品行为正确）。captain 已完成冻结与真实发布：推送 `main` 后 GitHub Actions `ci.yml` 运行 **`52121835126`**（代码提交 `eefacc0`）**success**，Linux Go checks/tests/build、Linux Race detector（真实 `-race` 覆盖修正后的 `failframe_test.go`）、Windows desktop（真实 runner 未设 `GOTMPDIR` 下 3 个真实集成通过，Wails 重建并上传 artifact）与 Docker image build（0.2.6）四个 job 全过；Windows CI 重建的 exe artifact 为 16,536,576 B / PE `0.2.6`/`0.2.6.0` / SHA-256 `9c9dab0b84928e601231a74456fad1e4d3b860a7b0438ab862f895ddd9036401`，与本地冻结候选 `b3f507c2…b24e24` 同大小/同版本，仅 61 字节构建元数据差异（Wails 重建非字节确定）；主 Release 发布经 QA/README 核对的本地冻结候选。captain 已创建 annotated `v0.2.6` 标签，生成并冻结 v0.2.6 源码归档、新版 `dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.6.md`，创建主程序 GitHub Release `v0.2.6` 上传 `GameLink.exe`、两份源码归档、`SHA256SUMS`、交接说明并在线下载核对哈希一致；独立 Release `ext-vlan-v1.0.0`、已签清单与扩展 zip 保持不变、已在线核对，v0.2.6 不重发扩展。**仍为 NOT RUN**：v0.2.6 外部独立 Linux/云主机完整多轮 `-race` 与 A1–A5/B/C/D/W、Docker/systemd 0.2.6 实机与 v0.2.5→v0.2.6 升级、真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2 人工交互、Windows 原生 `-race`；外部复测报告待交回前不宣称外部通过、不正式关闭 LN-R025-01/02/03、LN-R024-01、LN-R023-01。本文正文中关于“待 captain / 尚未发布 / CI NOT RUN”的句子为 `t8` 交付时快照，以本状态、[`final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md) 顶部注记与 GitHub 实际记录为准；源码归档自身哈希只写入随附 `dist/SHA256SUMS` 与交接说明，不内嵌文档。
>
> **脱敏声明**：文中地址、域名、密钥、指纹、邀请码、扩展包摘要均为占位符、公开值或本次发布产物实测值；**不要在真实部署中照抄任何示例密钥/邀请码**；不写私钥真实路径/内容。

## 1. 本版要点

v0.2.6 是 v0.2.5 之后的**稳定性与测试可靠性补丁**：协议仍是 `gamelink/2`（`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`）、`GLI2` 邀请码、配置/状态 `version: 2`（`state_file` 可选 `vlan` 字段不变）、`GLFILE2` 测试回退容器、`GLDPAPI2` Windows 生产密文、既有角色/权限/邀请/隧道/锁/配额语义、VLAN 控制面/数据面与部署默认端口（Docker **8443/udp**、systemd **443/udp**）全部保持。**未新增协议消息/错误码取值/公开 API 签名/配置字段/依赖**；官方扩展清单、扩展包与签名均未改动。

| 编号/主题 | 根因与修复 | 影响范围 | 验证范围与边界 |
|---|---|---|---|
| **CI-01：Windows desktop 集成测试找不到 `gamelink-server.exe`** | `desktop/integration_v2_test.go` 的 `buildServerBinary` 在 `GOTMPDIR` 未设置时把构建临时根设为相对路径 `"."`；测试进程 cwd 为 `desktop/`，而 `go build` 子进程 `cmd.Dir=".."` 为仓库根，产物写到仓库根 `gamelink-desktop-it-server-*/`，测试却按 `desktop/` 下相对路径查找。修复：`goBin`、仓库根（`cmd.Dir`）、构建临时根、`MkdirTemp` 结果、产物 `bin` 全部绝对化；`GOTMPDIR` 为空改用 `os.TempDir()`（不再用 `"."`），非空保留 `filepath.Abs(GOTMPDIR)`；构建后 `os.Stat` 校验产物存在且非目录，失败立即 `os.RemoveAll(dir)` 并清空登记；`TestMain` 清理已登记绝对目录 | 仅桌面集成**测试代码**；产品运行时不改 | 本机模拟 CI 条件（显式移除非空 `GOTMPDIR`，`TEMP`/`TMP` 指向工作区内绝对临时目录）：桌面无缓存 `go test ./... -count=1 -v` **28 顶层 PASS/0 FAIL**，三个真实 `gamelink-server 0.2.6` 子进程集成 PASS（1.41s/0.24s/0.26s），无 `gamelink-desktop-it-server-*` 残留。**真实 GitHub Actions Windows runner 结果待 captain 实跑核验，不在本文预填** |
| **LN-R025-01：client 测试 `freePort` 临时端口复用**（外部 A3.1 第 2 轮 `TestMultiOwnerTCPAndUDP` `PORT_CONFLICT`） | 旧 `freePort` 用 `127.0.0.1:0` bind-close 取 OS 临时端口且不去重；Linux 内核立即复用刚释放的临时端口，使同一次 `CreateTunnel` 的两条隧道取到同名外部端口。v0.2.6 新增仅测试文件 `client/testports_test.go`：`clientTestPorts` 按顶层测试作用域隔离（父/子测试共享、`t.Cleanup` 引用归零释放）、TCP/UDP 统一已用集合、候选限定非临时范围 `[20000,29999]`、真实 `127.0.0.1` bind 探测跳过忙/wildcard、耗尽 1024 次明确 `t.Fatalf`、不长期占位；`freePort` 全部 30 TCP + 10 UDP 调用点自动覆盖；`newTestServerWithOptions` 的测试服务端 UDP 监听端口也经同一分配器预留。未弱化 `PORT_CONFLICT`/回显/配额断言 | 仅 `client/` **测试代码**；产品运行时逻辑未改 | 新增 7 个 `TestClientPortAllocator*` 顶层回归；Windows `-count=5` 35 PASS；WSL2 Linux `-race -count=5` 35 PASS/0 DATA RACE；`TestMultiOwnerTCPAndUDP` Windows `-count=100` 100 PASS、WSL2 `-race -count=100` 100 PASS/0 DATA RACE；QA04 `-count=300/500` 0 `PORT_CONFLICT`。详见 QA 报告 §14.2/§14.6 |
| **LN-R025-02：权威失败错误帧未送达时退化为 `UNAUTHORIZED`** | quic-go v0.67 `CloseWithError` → `closeLocal` 后 `sendQueue.Close()` 会丢弃尚未发出的包；旧 `server/conn.go` 在写出权威失败响应帧后只等固定 `FlushDelay`（测试夹具被压到 5ms）即关闭，失败 STREAM 帧未及时发出/丢包时不再重传，客户端只收到关闭码 `0x1002` 而按旧逻辑退化为通用 `UNAUTHORIZED`。**服务端加固**：失败响应帧写出后保持连接等待对端确认（生产 client 读完 `APIError` 即 `closeQuietly`）或 `DefaultFailCloseGrace=1s`（`Options.FailCloseGrace` 可调，`Shutdown`/`srv.ctx` 可提前唤醒），等待期间 QUIC 正常重传；关闭 reason 追加 `; code=<API错误码>` 作旧客户端兜底，**不改变关闭码、原消息或帧内 API 错误码**；事件关闭路径（`EVENT_KICKED`/`EVENT_NETWORK_DELETED`/`EVENT_GOING_AWAY` 等）仍按 `DefaultFlushDelay=75ms` 冲刷且不追加后缀。**客户端兜底**：新增 `client/failframe.go`，仅在未取得 `*protocol.APIError` 失败帧时解析 remote close reason 中最后一个 `; code=` 后缀（1..64 位仅 `[A-Z0-9_]`，无白名单前向兼容），还原等价 API 错误并走与失败帧相同的分类；有帧时始终以帧内 `message`/`retry_after_ms` 为准；旧服务端无后缀/非法后缀保持旧回退；`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 仍为非终态 | 服务端 `server/conn.go` 等失败关闭路径、`client/failframe.go` 及客户端错误分类入口、测试夹具/回归；**协议/既有错误码语义不变**（`protocol.md` §4.5/§8.2 仅补充 reason 说明） | 共享 QA 夹具恢复生产默认 `FlushDelay=75ms`/`FailCloseGrace=1s`（不再 5ms）；新增 `server/failframe_test.go` 10 个顶层回归（丢包/150ms 黑障/短 flush/并发/宽限/Shutdown 唤醒/事件 reason 不变）、`client/failframe_test.go` 5 个顶层回归、`tests/qa_v026_failframe_test.go` 6 个 `TestQA14_V026_*` 黑盒回归。WSL2 `-race`：QA02/QA03 client `-count=50` 100 PASS/0 FAIL/0 DATA RACE；QA14 `-count=10` 60 PASS/0 FAIL/0 DATA RACE；`server -race` 全量 105 PASS/0 DATA RACE。Windows QA02/03 c50 100 PASS、QA14 c5 30 PASS。详见 QA 报告 §14.3 |
| **LN-R025-03：高负载 VLAN 重连 8s 数据面超时**（外部 A3.1 第 8 轮 4 vCPU 高负载 `TestVLANPersistenceServerRestartAndMemberReconnect`） | 两类根因：① **测试就绪屏障缺陷（主因）**：`env.restart()` 后旧连接残留 `online/Active` 仍满足等待条件，测试把单包发往正在关闭的旧连接；QUIC DATAGRAM 不重传即丢失；② **客户端运行时窗口**：`refreshVLANRelay` 先发布 `vlanActiveGen`（`Active=true` 可见、`SendVLANPacket` 放行）并释放 `m.mu`，之后才 `relay.setVLANLease` 武装数据面；高负载抢占窗口内到达的首包被对端 `handleVLANDatagram` 静默丢弃。修复：`client/vlan_state.go` 拆出 `vlanActiveLeaseForLocked`，新增 `armVLANDataPlane` 在同一 `m.mu` 临界区内完成“计算/发布活动租约代次 + `relay.setVLANLease` 武装收发”，`refreshVLANRelay` 统一走它；`setVLANLease` 返回是否生效（relay 已关闭不发布 `Active`）；锁序已审计。测试侧重启后先等 `session.connEpoch` 前进再等 online+Active；新增 `sendVLANPacketUntilDelivered` 仅用于正向送达断言（UDP 语义 200ms 重试，`vlanTestTimeout=8s` 不放大；离线负向断言仍单次发送）。新增确定性回归 `TestVLANActiveVisibilityNotAheadOfRelayReady`；`Options.testHooks.beforeRelayArm` 仅包内测试用、生产为 nil | 客户端 VLAN 数据面就绪顺序（`client/vlan_state.go`、`vlan_data.go`）与 `client/vlan_lifecycle_integration_test.go` 测试同步；公开 API/状态字段/事件语义不变 | 修复前 WSL2 Linux 真实 `-race` + `taskset -c 0-3` + 16 干扰进程 `-count=100`：**60 PASS/40 FAIL**（38 次 `admin receives data after restart` 超时 + 2 次 `host VLAN status wrong`）；修复后同负载 **100 PASS/0 FAIL/0 DATA RACE/0 panic**。独立 QA：WSL2 `-race` 常规 20 vCPU 与 4 核+16 干扰各 `-count=100` 均 100 PASS/0 DATA RACE；`TestVLANActiveVisibilityNotAheadOfRelayReady -race -count=20` 20 PASS；`client -race -run VLAN -count=2` 54 PASS；`server -race` 105 PASS。Windows restart/VLAN 目标 `-count=10` 30 PASS。详见 QA 报告 §14.4 |
| **LN-R025-04：CLI VLAN 文档修正** | v0.2.5 周期部分现行文档误称“CLI 未新增 VLAN 子命令”。实际 `gamelink-client 2.0.5` 与 `2.0.6` **已含 `vlan` 子命令**并由真实服务端端到端测试覆盖。v0.2.6 现行文档（[`development.md`](development.md) §5.2、[`faq.md`](faq.md) E9、本文 §4.3）准确列出 `vlan capabilities/status/refresh/rooms/room/create/update/delete/join/leave/lease/stats/listen` 及旗标；v0.2.5 及更早归档原文不重写（仅在受影响的 v0.2.5 归档顶部加历史注记说明该处表述有误） | 仅当前文档与历史注记；代码/测试未改 | 逐项对照 `cmd/gamelink-client/main.go` 帮助与 `cmd/gamelink-client/main_test.go`（`TestCLIVLANCommandsEndToEnd` 等）及实测 `--help` |
| **LN-R025-05/06：交付资产与 Docker 复测建议** | v0.2.5 外部测试机只收到 `tar.gz`，导致 `GameLink.exe`、`source.zip`、扩展 zip 的校验未执行；且 B Docker 因测试机出口无法访问 `gcr.io`/`proxy.golang.org` 而 BLOCKED。v0.2.6 在 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 与 [`release.md`](release.md) 列出完整主 Release 资产清单、扩展独立 Release 资产与 SHA-256、必测/可选核对口径；B 阶段要求主机可访问外网或预加载镜像/依赖缓存，否则如实记录 `BLOCKED`；v0.2.5 已 PASS 的 A/C 项可聚焦回归，A3.1 仍必须完整多轮 | 文档/复测任务书；不代替外部结论 | 任务书自包含；外部复测报告 `retest-report-v0.2.6.md` 待交回 |
| **版本元数据与发布流水线** | 服务端 `0.2.6`、客户端核心/CLI `2.0.6`、桌面 `0.2.6`、`deploy/Dockerfile ARG VERSION=0.2.6`、`.github/workflows/ci.yml` Docker 作业 `--build-arg VERSION=0.2.6`；QA10 `version_metadata_v026` | 版本号/文档/产物；依赖、协议、业务逻辑、DTO 未变 | 版本与部署静态断言 PASS（QA 报告 §14.1）；CI 真实运行已由 captain 实跑通过（`ci.yml` run `52121835126` 四 job success） |

### 1.1 错误码与失败关闭语义（LN-R025-02）

- **API 错误码取值与含义不变**（`protocol.md` §8.1）：本次涉及的权威失败包括 `INVITE_INVALID`、`INVITE_EXPIRED`、`DEVICE_BANNED`、`FINGERPRINT_IN_USE`、`MEMBER_LIMIT`、`FINGERPRINT_MISMATCH`、`UNAUTHORIZED`、`RATE_LIMITED`、`UNSUPPORTED_VERSION` 等；`APIError.code` 仍为客户端分支依据，不解析 `message`。
- **连接级关闭码不变**（`protocol.md` §8.2）：`0x1001 PROTOCOL_ERROR`、`0x1002 AUTH_FAILED`、`0x1004 KICKED`、`0x1005 GOING_AWAY`、`0x1006 NETWORK_DELETED`、`0x1007 SERVER_BUSY`、`0x1008 RATE_LIMITED`。权威失败响应后仍按既有关闭码（如 `AUTH_FAILED`）关闭，关闭码、原消息与帧内错误码均未被改写。
- **reason 兜底后缀（v0.2.6 新增，向后兼容）**：权威失败响应后的 `CONNECTION_CLOSE` reason 形如 `<短说明>; code=<API错误码>`（例 `auth failed; code=INVITE_INVALID`、`auth failed; code=DEVICE_BANNED`）。它只在客户端**未收到失败响应帧**时作为分类兜底；收到帧时始终以帧内 `code/message/retry_after_ms` 为准。旧客户端忽略后缀、仍按关闭码回退；旧服务端无后缀，新客户端保持旧回退（`AUTH_FAILED` → 通用 `UNAUTHORIZED`）。事件关闭（`KICKED`/`NETWORK_DELETED`/`GOING_AWAY` 等）reason 不含该后缀。
- **非终态分类不变**：`RATE_LIMITED`、`INTERNAL`、`SERVER_BUSY` 为非终态可重试；其余认证/邀请/指纹类失败按既有规则为终态（`FINGERPRINT_MISMATCH` 在客户端仍映射为 `FINGERPRINT_CHANGED`）。完整表以 `protocol.md` §8 与 `client-v2-api.md` §21.2 为准。
- **有界等待**：对端静默不读不关时，服务端每次权威失败最多等待约 `FailCloseGrace=1s`（可配置）后关闭；真实客户端读完 `APIError` 即确认并提前结束。这是交付语义的有界等待，不是超时放宽。

### 1.2 版本标识（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.6 版本标识 | 说明 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.2.6 (protocol v2)` | `cmd/gamelink-server` `defaultVersion="0.2.6"`；`deploy/Dockerfile` `ARG VERSION=0.2.6`；CI Docker 作业 `--build-arg VERSION=0.2.6` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)` | `client.ClientVersion="2.0.6"`；`--help` 首行 `gamelink-client 2.0.6 — Game Link（鸽链）v0.2.6 客户端核心命令行（gamelink/2）`；HELLO 上报协议 `2`、客户端版本 `2.0.6`、`capabilities:["vlan"]`；`--json version` 报 `version=2.0.6`/`protocol=2`/`alpn=gamelink/2` |
| `GameLink.exe` | PE `FileVersion`/`ProductVersion=0.2.6`（`FileVersionRaw`/`ProductVersionRaw=0.2.6.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`OriginalFilename=GameLink.exe` | `desktop/wails.json` `productVersion=0.2.6`、`desktop/build/windows/info.json` 固定 `0.2.6.0` 与 `0804`/`0409` 资源 `0.2.6`、`desktop/backend.go` `appVersion="0.2.6"`、前端 `package.json`/`package-lock.json` 顶层与根包 `0.2.6`；未签名；未启动真实 exe |
| 扩展 `virtual-lan` | `1.0.0`（**不变**）；helper `1.0.0`；服务 `GameLinkVlanHelper`；适配器 `GameLink VLAN`；`wintun.dll` 官方 Wintun 0.14.1 | 独立 Release `ext-vlan-v1.0.0` 与已签 `extensions/manifest.json` 保持；`min_client_version`/`min_server_version=0.2.5/0.2.5`（0.2.6 兼容，不抬高下限）；**不重发扩展 Release**；仅 `windows` |
| 协议/数据格式 | `ProtocolVersion=2`、`ALPN=gamelink/2`、`DatagramVersion=2`、`ConfigVersion=StateVersion=2`、`GLI2`、`GLFILE2`、`GLDPAPI2`、`state_file` 可选 `vlan` | QA09 `SecretStoreMagicSync`/`OldVersionIncompatible`、QA10 断言未放宽 |
| 文档/发布元数据 | README、SECURITY、`docs/` 现行文档统一 `v0.2.6`/`0.2.6`/`2.0.6`；`v0.2.5` 三份归档加历史注记 | 更早归档原文保持不变 |

### 1.3 升级兼容性

- **v0.2.0/v0.2.1/v0.2.2/v0.2.3/v0.2.4/v0.2.5 → v0.2.6 兼容（保数据升级）**：服务端（Docker 镜像或 systemd 二进制）与所有客户端（`GameLink.exe`、桌面、CLI `2.0.6`）一起替换到 `0.2.6`，**保留** v2 配置、证书/私钥、`state_file`（含可选 `vlan`）与客户端数据（`GLDPAPI2` 生产密文、`GLFILE2` 测试回退不变）。无需重新 `init`、清空数据、轮换证书/建房密钥或重新分发仍有效的邀请码；沿用原证书则指纹不变。Docker 默认仍 8443/udp、systemd 仍 443/udp；不新增监听端口或必填配置字段。
- **官方扩展无需重装/重发**：`virtual-lan 1.0.0` 清单、zip 与签名均未变；独立 Release `ext-vlan-v1.0.0` 保持在线可下载；`0.2.6` 桌面满足 `min_client_version=0.2.5`，继续使用已安装扩展即可，不必卸载重装或更新服务。启用虚拟局域网仍要求服务端与桌面都支持 VLAN（≥ `0.2.5`；`0.2.6` 均支持）。
- **回退/降级警告**：回退到 v0.2.5 数据格式兼容（同 v2），但不再包含本版 CI/失败帧/VLAN 就绪顺序/端口夹具修复；回退到 v0.2.4 或更旧服务端时，旧版读取含 `vlan` 的状态文件会在其下次保存时丢弃 VLAN 房间/租约——回退前必须停服务、备份 `state_file` 并接受该丢失。
- **v0.1.x 仍不兼容**：协议、邀请码、v2 配置/状态与密钥容器自 v0.2.0 起已更换；v1 数据/`GLI1`/旧密钥与证书不迁移，必须备份归档 → 用 v0.2.6 **全新 `init`** → 清空旧客户端数据 → 重新固定新指纹/建网/分发 `GLI2` 邀请码。详见 [`deploy-docker.md`](deploy-docker.md) 第 10.4 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.4 节与 [`faq.md`](faq.md) A6/A7/D16。

## 2. 产物、校验值与获取方式

> 预构建产物不在 git 内（`dist/`、`*.exe`、`*.zip` 被 `.gitignore` 忽略）。下表 exe 与扩展 zip/清单为已实测值并经 `t5`/`t6`/`t8`/captain 核对；**`t8` 已清理 `dist/` 旧 v0.2.5 归档/旧 `SHA256SUMS`/旧交接说明；captain 已在最终发布提交上生成并冻结 v0.2.6 源码归档、新版 `dist/SHA256SUMS` 与 `dist/RETEST-HANDOFF-v0.2.6.md` 并随主 Release 上传**（源码归档自身哈希只写入随附校验文件/交接说明，不内嵌文档）。主程序 Release `v0.2.6` 的完整资产清单见 §2.1；扩展 zip 属独立 Release `ext-vlan-v1.0.0`（不重发、已在线核对），并随复测包一并交付以便离线核对。

| 产物 | 位置 | 大小（字节） | SHA-256 | 状态 |
|---|---|---|---|---|
| Windows 桌面客户端 | `dist/GameLink.exe`（与 `desktop/build/bin/GameLink.exe` 字节一致，mtime `2026-12-27 20:14:30 +08:00`） | **16,536,576**（约 15.77 MB） | `b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24` | 已冻结并作为主程序 GitHub Release `v0.2.6` 资产发布；`t5` 重建、独立 QA 与 `t8` 只读复核一致（PE `0.2.6`/`0.2.6.0`）；真实 CI（run `52121835126`）重建 artifact 同大小/同版本但 SHA 为 `9c9dab0b…36401`（仅 61 字节构建元数据差异），发布采用本行本地冻结候选；**未启动 exe、未签名** |
| 官方扩展包 `virtual-lan 1.0.0`（**不变**） | `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip` 或独立 Release `ext-vlan-v1.0.0` 资产（不提交） | **1,998,714** | `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3` | 与 v0.2.5 相同的确定性包；已由真实 GitHub Actions 发布并验签；**v0.2.6 不重发**；作为复测包资产一并提供以完成 zip 核对 |
| 官方签名清单 | `extensions/manifest.json`（仓库 `main` 已签名，未改） | **819 B** | 文件 SHA-256 `54cdf96a3f5bae099d7ef58068fb6006f20a910f3fa5db5afc06ccaef3bfb8a3`；签名 `fb70f2c5…cca03`；生产公钥 `5badfdb4c935ba3ce9dab8a367248d816db691e796635cad44ef255d1931ddaa` | `VerifyOfficial` 通过；独立 Release `ext-vlan-v1.0.0` 另有 `extensions-manifest.json`（819 B）资产，与仓库清单一致 |
| 源码归档与 `SHA256SUMS` | `dist/game-link-v0.2.6-source.tar.gz`、`dist/game-link-v0.2.6-source.zip`、`dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.6.md` | 见 `dist/SHA256SUMS`/交接说明 | **以 `dist/SHA256SUMS` 与实际文件为准**（主清单三行：exe + 两份源码归档；归档哈希不内嵌本文） | `t8` 已清理旧 v0.2.5 归档/旧清单/旧交接；captain 已在最终发布提交上生成并冻结 v0.2.6 源码归档（顶层 `game-link-0.2.6/`）/新版 `SHA256SUMS`/交接说明并随主 Release `v0.2.6` 上传，在线下载哈希核对一致；扩展 zip 属独立 Release，不列入主 `SHA256SUMS` |
| 最终验收报告 | [`docs/final-acceptance-v0.2.6.md`](final-acceptance-v0.2.6.md)（已产出并追加 captain 发布注记） | 见报告 | — | `t8/release-v026` 已产出：结论 **PASS（Windows 本机可执行范围 + 继承 WSL2/QA 证据 + 离线/本地发布物一致性）**；集成期经授权修正新增回归夹具误报（仅 `server/failframe_test.go`）；GitHub CI/Release 已由 captain 实跑通过，外部复测/真实 Windows 等仍 NOT RUN |
| Linux 复测交接 | [`docs/server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 与 `dist/RETEST-HANDOFF-v0.2.6.md`（待 `release-v026`/captain 生成最终版） | — | 见交接说明 | 任务书已产出；最终交付以随附校验文件与交接说明为准 |

### 2.1 完整交付资产清单（主 Release `v0.2.6` 与复测包）

**主程序 GitHub Release `v0.2.6`（已由 captain 发布并在线下载核对；随附本清单）：**

| 资产 | 用途 | 大小/SHA-256 核对 |
|---|---|---|
| `GameLink.exe` | Windows 桌面客户端 `0.2.6` | 16,536,576 B / `b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`（PE `0.2.6`/固定 `0.2.6.0`；以随附 `SHA256SUMS` 为准） |
| `game-link-v0.2.6-source.tar.gz` | 源码归档（Linux 测试主机**必测**；顶层目录 `game-link-0.2.6/`，无 `.git`/`.tools`/`dist`/产物/密钥/日志） | 哈希只以随附 `SHA256SUMS` 为准 |
| `game-link-v0.2.6-source.zip` | 同一最终提交的 zip 源码归档（Windows/人工按需；**不再出现只交 tar.gz 导致 zip 无法核对**） | 哈希只以随附 `SHA256SUMS` 为准 |
| `SHA256SUMS` | 主资产校验清单（三行：exe + 两份源码归档） | 在资产所在目录 `sha256sum -c SHA256SUMS` |
| `RETEST-HANDOFF-v0.2.6.md` | 复测交付/交接说明（最终提交、资产清单、校验方法、外部复测指引） | 只读参考 |

**随复测包一并交付的扩展资产（来自既有的独立 Release `ext-vlan-v1.0.0`，v0.2.6 不重发，不列入主 `SHA256SUMS`）：**

| 资产 | 来源 | 校验 |
|---|---|---|
| `gamelink-ext-virtual-lan-1.0.0.zip` | 独立 Release `ext-vlan-v1.0.0` 资产或仓库 `dist/extensions/` 候选（同一确定性包） | **1,998,714 B / SHA-256 `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`**；用仓库 `extensions/manifest.json` 离线验签/包校验 |
| `extensions/manifest.json` | 仓库 `main` 已签名清单（819 B / SHA-256 `54cdf96a…bfb8a3`）；也可取独立 Release 的 `extensions-manifest.json`（819 B） | 生产公钥 `VerifyOfficial` 验签通过；条目 `version=1.0.0`、`min_client_version/min_server_version=0.2.5`、`asset_name=gamelink-ext-virtual-lan-1.0.0.zip`、`platforms=[windows]` |

> **交付口径（修复 LN-R025-05/06 的教训）**：v0.2.5 外部 Linux 测试机仅收到 `tar.gz`，导致 `GameLink.exe`、`source.zip` 与扩展 zip 三项校验无法在本机执行而记 `NOT RUN`。v0.2.6 复测包应同时提供上表主 Release 资产与扩展 zip/清单副本（可放在源码副本之外的 `artifacts/`）；**Linux 主机必测 `tar.gz`；`source.zip`、`GameLink.exe`、扩展 zip 为可选/按需核对（收到即核对并逐项记录；未收到则如实记 `NOT RUN（未随包提供）` 并说明，不得伪称通过）**。若复测包仍只含 `tar.gz`，请记录交付缺口并要求交付方补齐，不得用旧版归档或自制文件冒充。

校验示例（Linux，在资产所在目录）：

```bash
sha256sum -c SHA256SUMS
sha256sum GameLink.exe gamelink-ext-virtual-lan-1.0.0.zip extensions-manifest.json
# 期望：exe  b3f507c2…b24e24 / 16536576
# 期望：zip  cdb3cd3d…ff2b3 / 1998714
# 期望：清单 54cdf96a…bfb8a3 / 819（若随包附带的是 Release 的 extensions-manifest.json）
```

## 3. 构建、使用与升级指南

### 3.1 从源码构建与核对（Windows 开发机）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File scripts/check.ps1                 # 根模块：gofmt/vet/go test ./.../go build
pwsh -NoProfile -File desktop/scripts/check.ps1         # 桌面：tsc/vitest/vite + Go gofmt/vet/test
pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall   # 重建单 exe（复制到 dist/GameLink.exe）
Get-FileHash dist\GameLink.exe,dist\extensions\gamelink-ext-virtual-lan-1.0.0.zip -Algorithm SHA256
(Get-Item dist\GameLink.exe).Length; (Get-Item dist\extensions\gamelink-ext-virtual-lan-1.0.0.zip).Length
# 扩展离线验签（不访问 GitHub；生产私钥不参与）
pwsh -NoProfile -File scripts/go.ps1 run ./cmd/gamelink-extsign verify -in extensions/manifest.json -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json
```

- 扩展 zip 与清单在 v0.2.6 **不重建、不重签、不重发**；如上命令只用于本地离线核对既有资产。不要手工修改 `extensions/manifest.json`，不要提交 zip/私钥。
- 服务端/客户端 CLI 交叉构建见 [`development.md`](development.md) §3 与 [`deploy-docker.md`](deploy-docker.md)、[`deploy-systemd.md`](deploy-systemd.md)。

### 3.2 升级步骤（v0.2.0–v0.2.5 → v0.2.6）

1. **备份**：按部署文档第 9 节备份服务端 v2 配置、证书/私钥与 `state_file`（含 `vlan` 字段时一并保留）；离线保存的建房密钥不需更换。客户端备份 `%APPDATA%\GameLink`。
2. **升级服务端**：Docker 按 [`deploy-docker.md`](deploy-docker.md) 第 10.3 节重建/替换镜像（`ARG VERSION=0.2.6`，默认仍 8443/udp）；systemd 按 [`deploy-systemd.md`](deploy-systemd.md) 第 10.3 节替换二进制（默认仍 443/udp）。保留 `server.json`/`certs/`/`state.json`，不要重新 `init`、不要清空卷、不要执行 `docker compose down -v`。
3. **核对服务端**：`gamelink-server version` 输出 `gamelink-server 0.2.6 (protocol v2)`；`healthcheck` exit 0；仅原 UDP 端口在监听；沿用原证书则指纹不变。
4. **升级桌面与 CLI**：用校验通过的 `GameLink.exe` 替换旧 exe（保留 `%APPDATA%\GameLink`，无需重装扩展）；CLI 替换为 `2.0.6`。桌面「关于」应显示 `0.2.6`；CLI `--version` 输出 `gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)`。
5. **核对数据**：原网络/成员/角色/邀请历史/隧道/锁/配额应延续；已创建的 VLAN 房间/租约在 0.2.6 重启后恢复；既有 `vlan` 状态由 0.2.6 正常加载；仍有效的 `GLI2` 邀请码可继续使用。
6. **Docker 0.2.6 实机冒烟**：v0.2.5 外部测试机因出口阻断未完成 Docker 0.2.5；v0.2.6 需在可访问基础镜像/Go 模块代理（或已预加载镜像/依赖缓存）的主机执行，步骤与判定见 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 阶段 B；v0.2.5 阶段 C systemd 已在外部实机 PASS，v0.2.6 的版本变化可抽检，步骤见阶段 C。

### 3.3 CLI 的 `vlan` 子命令（LN-R025-04 更正）

`gamelink-client 2.0.5` 与 `2.0.6` 的 `vlan` 子命令**已存在且可用**（全局旗标 `--data-dir DIR`、`--json`、`--timeout 秒` 写在子命令前；完整帮助以 `gamelink-client --help` 为准）。旧文档“CLI 未新增 VLAN 子命令”的表述有误；v0.2.5 归档原文保留但在顶部标注该更正。

| 子命令 | 用法 | 说明 |
|---|---|---|
| `vlan capabilities --network ID` | 发送 `CAPABILITY_QUERY` 查询服务端扩展能力 | 旧服务端回退 `HELLO`，`vlan_supported=false`，不崩溃 |
| `vlan status --network ID` | 显示 VLAN 状态：服务端能力/限额、同步/数据面是否可用、房间与租约、自身租约、数据通道计数 | `--json` 输出 `vlan` + `data_stats` |
| `vlan refresh --network ID` | 发送 `VLAN_ROOM_LIST` 拉取最新房间/租约全量快照 | 安全刷新权威快照 |
| `vlan rooms --network ID` / `vlan room --network ID --room ID` | 列出房间 / 查看房间租约详情 | 只读 |
| `vlan create --network ID --name N --subnet CIDR --pool-start IP --pool-end IP [--static-start IP --static-end IP]` | 房主/管理员创建房间 | 子网须 RFC1918 `/16../29`；自动池与可选静态范围合法且不重叠 |
| `vlan update --network ID --room ID --name N --subnet CIDR --pool-start IP --pool-end IP [--static-start IP --static-end IP]` | 房主/管理员全量更新房间 | 不再合法的既有租约由服务端校正 |
| `vlan delete --network ID --room ID` | 房主/管理员删除房间及全部租约 | 不可逆操作（CLI 直接执行，注意核对） |
| `vlan join --network ID --room ID [--mode auto\|static] [--ip IP]` | 房主/管理员/玩家加入房间 | `auto` 自动池（默认）；`static` 必填 `--ip`；访客 `FORBIDDEN`；全局单房间 |
| `vlan leave --network ID --room ID` | 释放自己在房间内的租约 | 任意已绑定角色，幂等 |
| `vlan lease --network ID --room ID --mode auto\|static [--ip IP]` | 已加入者变更租约 | 切回自动池或更换静态 IP；不改变房间 |
| `vlan stats --network ID` | 显示覆盖层数据通道计数 | 发送/接收/丢弃/队列 |
| `vlan listen --network ID [--seconds N]` | 注册接收回调并打印收到的完整 IPv4 覆盖层包 | JSON 行或十六进制；到时退出；仅本机测试/诊断用途 |

- 扩展（安装/更新/启用/停用/卸载）仍由桌面扩展页与 `client.Manager` API 提供，没有对应的 CLI 子命令；CLI 提供的是上表 VLAN 能力/房间/租约/数据面诊断子命令。
- 这些子命令由 `cmd/gamelink-client/main_test.go` 的 `TestCLIVLANCommandsEndToEnd`（真实服务端）与帮助断言覆盖；`v0.2.6` 只更正文档口径，未改 CLI 行为。详见 [`development.md`](development.md) §5.2 与 [`client-v2-api.md`](client-v2-api.md) §20/§21。

## 4. 验证结果与未实跑边界（如实披露）

### 4.1 v0.2.5 外部复测事实（历史；来源：外部 `retest-report-v0.2.5.md`，仓库外交付）

- **已取得外部实跑结果**：**A1/A2/A4/A5/C 为 0.2.5 系统级 PASS**——包括 A1 版本/离线扩展验签核对、A2 全量/乱序、A4 功能与兼容冒烟、A5 长压（QA06 `-count=200/300`、QA04 `-count=300/500` 0 冲突）、C systemd 实机冒烟，以及真实 v0.2.0 互通冒烟。
- **A3.1 未全绿**：外部真实 `-race` 完整多轮 **8 轮中 5 PASS / 3 FAIL**，分别暴露 **LN-R025-01**（第 2 轮 `TestMultiOwnerTCPAndUDP` 临时端口复用导致 `PORT_CONFLICT`）、**LN-R025-02**（高负载下权威失败帧未送达，QA02 期望 `INVITE_INVALID` 实得 `UNAUTHORIZED`、QA03 期望 `DEVICE_BANNED` 实得 `UNAUTHORIZED`）、**LN-R025-03**（第 8 轮 4 vCPU 高负载下 `TestVLANPersistenceServerRestartAndMemberReconnect` 重连后数据面 8s 超时）。三者均在 v0.2.6 修复（见 §1 与 QA 报告 §14）。
- **B Docker BLOCKED**：v0.2.5 外部测试机出口被拒，无法访问 `gcr.io`/`proxy.golang.org` 拉取基础镜像/依赖，Docker 0.2.5 冒烟未完成（非产品失败，但不得写成通过）。D/W 为 **NOT RUN**。
- **关闭状态**：**LN-R024-01 与 LN-R023-01 因 A3.1 未全绿而未正式关闭**（v0.2.5 外部 A5 已通过，但关闭判定要求完整多轮 `-race` 全绿）。LN-R025-01/02/03 连同 LN-R024-01/LN-R023-01 的正式关闭，**均需 v0.2.6 在外部独立 Linux 上重跑完整多轮 `-race` 全绿**；本机/WSL2 证据与实现方自述不能替代外部结论。**不得写成外部已通过。**
- **资产核对缺口**：v0.2.5 外部机只收到 `tar.gz`，`GameLink.exe`、`source.zip`、扩展 zip 的校验记为未执行/NOT RUN；v0.2.6 复测任务书已列全资产（§2.1），但仍待外部按 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 交回报告。

### 4.2 v0.2.6 本机与独立 QA 实跑（来源：`tests/QA-REPORT.md` §14，`t6/qa-v026`，结论 PASS：Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围）

| 验证项 | 实测结果（摘要） |
|---|---|
| 版本/部署/产物 | server `0.2.6`、client `2.0.6`、CLI 文本/JSON/`--help`、desktop `wails.json`/`info.json`/`package*.json`/`appVersion` 全部 `0.2.6`/`0.2.6.0`；Dockerfile/CI `ARG VERSION=0.2.6`；QA10 `version_metadata_v026` PASS；协议/GLFILE2/DPAPI 严格断言未放宽；扩展清单生产公钥验签 PASS（819 B / SHA-256 `54cdf96a…bfb8a3`）；候选 zip 1,998,714 B / `cdb3…ff2b3` 与签名清单一致、篡改/恶意包拒绝 PASS |
| 桌面 exe | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 相同：16,536,576 B、mtime `2026-12-27 20:14:30.837`、SHA-256 `b3f507c2…b24e24`、PE `0.2.6`/固定 `0.2.6.0`；内嵌生产前端 `index-BJth67fc.js`/`index-B8WyJglK.css`；`desktop/README.md` 与其一致；未签名、未启动 |
| 质量门 | 根 `scripts/check.ps1` exit 0（gofmt/vet/go test/go build；tests 107.607s）；`desktop/scripts/check.ps1` exit 0（tsc、vitest **8 文件/73 用例**、vite build、Go gofmt/vet/test） |
| CI 桌面路径本地模拟 | 显式清空 `GOTMPDIR`（`GOTMPDIR_set=False`），`TEMP`/`TMP` 指向工作区内绝对目录；桌面无缓存 `go test ./... -count=1 -v` **28 顶层 PASS/0 FAIL**（desktop 2.260s、shell 0.071s），三个真实 `gamelink-server 0.2.6` 集成 PASS（1.41s/0.24s/0.26s），测试后仓库与临时目录 0 个 `gamelink-desktop-it-server-*` 残留。**这是对本机 GitHub Actions Windows 路径语义的模拟，不等于真实 CI 已运行** |
| Windows 全量与压力 | `tests -count=2 -shuffle=on`：**114 顶层 PASS/0 FAIL/0 SKIP**（`ok tests 216.308s`）；QA06 `-count=200` **200/200 PASS**（51.903s）；QA04 `-count=300` **300/300 PASS**（121.644s）、`-count=500` **500/500 PASS**（208.836s），日志 `PORT_CONFLICT`/`timed out waiting`/`udp echo timed out` 命中均为 0 |
| LN-R025-01 独立复验 | `TestClientPortAllocator*`：Windows `-count=5` 35 PASS、WSL2 `-race -count=5` 35 PASS/0 race；`TestMultiOwnerTCPAndUDP` Windows `-count=100` 100 PASS、WSL2 `-race -count=100` 100 PASS/0 race；Windows restart/VLAN 目标 `-count=10` 30 PASS；跨协议统一已用集/范围/耗尽/不长期占位审查通过；无断言弱化 |
| LN-R025-02 独立复验 | `TestQA14_*`：Windows `-count=5` 30 PASS、WSL2 `-race -count=10` 60 PASS/0 race；QA02/QA03 client：Windows `-count=50` 100 PASS（21.655s）、WSL2 `-race -count=50` 100 PASS/0 FAIL/0 race（包内 29.685s）；既有 fail-close 用例 18 PASS（WSL `-race -count=3`，52s）；夹具默认 75ms/1s 且共享路径零覆盖守卫；实测静默原始对端约 1.0004–1.0013s 后关闭且 reason 带 `; code=UNAUTHORIZED`；帧内错误码/关闭码/事件 reason 未变 |
| LN-R025-03 独立复验 | WSL2 `-race TestVLANPersistenceServerRestartAndMemberReconnect -count=100` 常规 **100 PASS/0 FAIL/0 DATA RACE**（53.279s）；4 核+16 干扰进程同命令 **100 PASS/0 FAIL/0 DATA RACE**（95.366s）；`TestVLANActiveVisibilityNotAheadOfRelayReady -race -count=20` 20 PASS；`client -race -run VLAN -count=2` 54 PASS；Windows restart/VLAN 目标 30 PASS |
| WSL2 全量真实 `-race` | 最终无 `.git` 快照 `go test -race ./tests/ -count=2 -shuffle=on -v -timeout 60m`：**exit 0；112 顶层 PASS/0 FAIL/2 设计 SKIP；0 `WARNING: DATA RACE`/0 `panic:`**（`ok tests 120.240s`）；`server -race` 全量 105 PASS/0 DATA RACE（56.144s） |
| 无 `.git` 源码副本 | Windows 副本（379 个受控文件，无 `.git`/`dist`/`.tools`）完整 `go test ./tests -count=1 -v`：**56 顶层 PASS/0 FAIL/1 设计 SKIP**（`SourceCopyWithoutGit` 缺工具链按设计跳过；QA11 真实候选 zip 因无 `dist` 按设计 log 跳过）；WSL 快照无 `.git` 承载上述全量/race |
| Linux 交叉（仅编译/静态） | Windows Go 1.27.5：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 的 `go build ./...`/`go vet ./...` 与逐包 `go test -c` 全部 exit 0（14 个 ELF 测试二进制）；`GOARCH=arm64` 的 build/vet exit 0；仅证明可构建，不等同运行 |
| QA 报告与归档 | `tests/QA-REPORT-v0.2.5.md` 254,793 B / SHA-256 `2725944b727e6f66e4e0375085cd79e46cda1ff625349a7366cbaa8ae44e3ae8`，与修改前报告逐字节一致；当前 `tests/QA-REPORT.md` 287,997 B（标题/阅读指引 + 新增 §14，§0–§13 正文未改）；证据日志见 QA 报告 §14.7（均在被忽略目录，不入库） |
| `t8` 最终快照复跑（最终树，串行；日志 `.tools/tmp/release-v026/`） | 根 `scripts/check.ps1` **exit 0**（`root-check-rerun1.log`；client 20.191s、server 55.438s、tests 115.785s）；桌面 `desktop/scripts/check.ps1` exit 0（tsc、vitest 8 文件 73 用例）；GOTMPDIR 清空桌面无缓存 `go test -count=1 ./... -v` **28 PASS/0 FAIL**（3 真实集成 2.48s/0.38s/0.39s，残留 0）；`tests -count=2 -shuffle=on -v`（修正夹具后）**114 顶层 PASS/0 FAIL/0 SKIP**（`ok tests 233.257s`）；`server -count=1` **102 顶层 PASS/0 FAIL**；QA06 `-count=200` **200 PASS**（`ok 78.394s`）；QA04 `-count=300` exit 0（`ok 159.394s`）、`-count=500` **500 PASS/0 FAIL**（`ok 252.896s`，0 冲突/超时）；定向端口 35+70+100 PASS、VLAN 重连 20 PASS、QA14 30 PASS、QA02/03 client 100 PASS；Linux amd64/arm64 build/vet exit 0（14 ELF 测试二进制）；见 `final-acceptance-v0.2.6.md` §4.1 |
| 新增回归测试夹具修正（`t8`，经 captain 授权，仅 `server/failframe_test.go`） | 集成期发现 `TestFailCloseTokenFallbackWhenFrameUndelivered` 使用无差别 `armDrop(1)` 时 QUIC 可能先发 ACK-only 小包（24–26 B）被误丢、失败帧（109–117 B）反而送达，约 **1.7%（5/300）误报**；产品行为正确，非产品缺陷/回归。修正为 `armDropLarge(n, 80)` 按长度阈值只丢失败帧数据报（CONNECTION_CLOSE 54–55 B 与小包放行且不耗配额），并把同文件 8 处 `armDrop(2)` 同步收紧以保证失败帧真的丢失过；`FlushDelay=-1、FailCloseGrace=2ms` 意图与断言保留。修正后 TokenFallback `-count=300 -v` **300 PASS/0 FAIL（600 子测试）**、`-run '^TestFailClose' -count=20` **180 顶层 PASS/0 FAIL**、`server` 全量 102 PASS、`tests` 全量 114 PASS。详见 `final-acceptance-v0.2.6.md` §4.3 |

> 说明：`t1`/`t2`/`t3` 实现方自述的修复前复现（CI 路径 3 个集成全部报错；`TestMultiOwner`/失败帧/`VLAN` 重连预修复 60 PASS/40 FAIL、丢首包 3/3 等）属于实现侧定位证据；独立 QA 的修复后多轮、高负载、慢环境、并发与确定性回归 PASS 才是本节的独立复验结论。负向对照边界见 QA 报告 §14.9 第 8 项。

### 4.3 v0.2.6 外部/未实跑边界（t8 交付时；GitHub CI/Release 已由 captain 实跑关闭）

1. **真实 GitHub Actions CI 全部 job 与 v0.2.6 Release**：**已由 captain 发布阶段实跑并核验通过**（`t8` 交付时 NOT RUN 已关闭）。代码提交 `eefacc0` 的 `ci.yml` run **`52121835126`** 结论 **success**：`Go checks, tests and builds (Linux)`、`Race detector (Linux)`（真实 `-race` 覆盖修正后的 `server/failframe_test.go`）、`Windows desktop (test and single exe)`（真实 runner `GOTMPDIR` 未设下 3 个真实集成通过；Wails 重建并上传 artifact，16,536,576 B / PE 0.2.6 / SHA-256 `9c9dab0b…36401`，与本地冻结候选 `b3f507c2…b24e24` 仅 61 字节元数据差异）、`Server container image build (no push)`（`--build-arg VERSION=0.2.6`）全过。captain 已推送 `main`/annotated `v0.2.6` 标签、创建主程序 GitHub Release `v0.2.6` 并上传/下载核对全部资产；独立 Release `ext-vlan-v1.0.0` 在线资产（zip 1,998,714 B / `cdb3…ff2b3`、清单 819 B / `54cdf96a…bfb8a3`）保持不变并已在线核对。最终发布提交仅文档状态更新；其 CI 记录见 GitHub Actions。真实 Docker/systemd 实机运行与外部复测仍见下项。
2. **v0.2.6 外部独立 Linux/云主机/公网/WAN/NAT 复测**：A3.1 完整多轮 `-race`、定向压力、A4/A5 与 B/C 外部实机均 **NOT RUN**（v0.2.5 外部结果见 §4.1，不等同 v0.2.6）；WSL2 为同一开发机虚拟化 Linux，**Windows 原生 `-race` 未执行**（工具链 `CGO_ENABLED=0`）。
3. **v0.2.6 Docker/systemd 实机**：本机无 `docker` CLI/systemd（QA10 记 `DOCKER-UNAVAILABLE`）；v0.2.5 外部 C systemd PASS 与 B BLOCKED 仅历史；v0.2.6 的 0.2.6 镜像/服务实机、B4/C-upgrade 保数据升级待外部按 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md) 执行。
4. **真实 Windows 内核/系统行为**：Wintun 驱动加载、`GameLink VLAN` 适配器/IPv4/MTU 生效、`GameLinkVlanHelper` 真实 SCM 安装/启动/停止/卸载、UAC、防火墙/网络位置实际生效、真实命名管道服务 ACL、休眠/唤醒、真实双机 LAN 发现/广播/组播/游戏——**全部 NOT RUN**，仅 provider fake/命令生成/进程内真实命名管道与人工清单覆盖；扩展 `virtual-lan 1.0.0` 未改不降低该边界。
5. **真实桌面 exe/WebView2/UI**：未启动 `dist/GameLink.exe`，未做真实窗口目视、托盘、扩展页、UAC 对话框、SmartScreen；exe 未签名；前端 vitest 8 文件 73 用例为 jsdom+Mock；真实集成测试为测试进程内构建/启动真实 `gamelink-server` 0.2.6 子进程 + 真实 `client.Manager`，并非 exe GUI 或真实 helper 联调。
6. **既有非阻断问题 ImportInvite 恢复分支**：见 §5.1，不在本版修复范围，不得写成已修复。
7. **`t8` 修正后的 `server/failframe_test.go` 的真实 CI 验证**：**已由 captain 实跑关闭**（`t8` 交付时 NOT RUN）——`ci.yml` run `52121835126` 的 `Race detector (Linux)` 在修正后的文件上执行 `go test -race -count=1 ./...` 全绿（0 DATA RACE），`Windows desktop` job 亦通过；WSL2/外部独立 Linux 的额外多轮 `-race` 与 v0.2.6 外部复测仍待外部测试方交回（不预填）。

## 5. 已知限制、错误码与 backlog

### 5.1 已知非阻断 backlog（不属 v0.2.6 修复范围）

- **ImportInvite 既有身份恢复分支值拷贝未写回**（`client/manager_ops.go:917-944`）：`ImportInvite` 的既有身份恢复分支对值拷贝设置 `Enabled=true` 未写回；对同一网络先 `StopNetwork` 再用**同一枚仍有效邀请码**调用 `ImportInvite` 时可能等待恢复超时。该问题为本版之前既有实现行为（非 v0.2.6 回归），**不影响常规首次加入、`ConnectNetwork` 与自动重连**；本版未修复，QA 报告 §14.8 已记为 backlog，建议后续版本（v0.2.7）修复。
- **规避/使用建议（workaround）**：恢复已有本地身份请用 `network start --network ID`（CLI）或桌面重连/自动重连（`ConnectNetwork`/`StartEnabled`），**不要**先 `StopNetwork` 再用同一有效邀请码 `ImportInvite`；确需重新加入时使用未被拉黑的设备指纹与有效邀请码，并注意被移出的设备指纹在该网络永久拉黑。本文档、`release.md`、`faq.md` 与 README 摘要均按此如实记录，不宣称该边界在 v0.2.6 已修复。
- **既有 server 内部测试夹具 `FlushDelay=5ms` 的负载时序敏感性**（非 v0.2.6 回归，本版未改）：`server/harness_test.go` 的既有内部夹具对事件关闭仍用 `5ms`（远小于生产默认 75ms）；CPU 争用下 `TestTCPRelayReclamationOnMembershipAndNetwork/network_delete` 可能在事件帧被对端消费前关闭而报 `connection closed while waiting for event EVENT_NETWORK_DELETED`。`t8` 受控对照：同负载当前代码 49/50、`git archive HEAD` v0.2.5 基线 48/50（失败行相同），单独 50/50 PASS、无并发根质量门 exit 0。**不属 v0.2.6 修复范围、不影响生产默认 75ms 与 QA 共享夹具**；建议 v0.2.7 将 server 内部夹具事件 `FlushDelay` 提到生产默认 75ms 或加事件确认屏障。详见 `final-acceptance-v0.2.6.md` §5.2 与 `release.md` §5.2。
- **LN-R023-02 低风险产品边界（v0.2.4 记录，运行时未改）**：Linux 上 `external_port` 落在 OS 临时端口范围时，所有者重连新建的 QUIC wildcard socket 可能抢占请求者回环监听端口（`bind: address already in use`）；测试夹具（`tests/` 与 v0.2.6 的 `client/`）已只选非临时范围 `[20000,29999]`，但产品运行时未修复。建议 `external_port` 避开临时范围（推荐 `8443`/`443` 或 `20000–29999`）；排障见 [`faq.md`](faq.md) G4、[`security.md`](security.md) §7 第 14 条。

### 5.2 已知限制（沿用 v0.2.5，摘要；完整见安全说明、FAQ 与用户手册）

1. **核心仍不是 VPN/端到端加密**：中继服务端能看到中转流量（含可选 VLAN IPv4 明文），只用于信任的自建/可信服务端。
2. **虚拟局域网仅 IPv4 RFC1918 `/16../29` 私网 L3、仅 Windows 官方扩展 `virtual-lan 1.0.0`、仅同房间在线持租约者**：无 IPv6/ARP/L2/DHCP/DNS/默认网关/出口/NAT/ICMP 代答/公网转发；全局单房间；访客只读不可加入；租约无过期、离线保留占容量；每网络 ≤4 房间、每房间 ≤64 租约；数据面 QUIC DATAGRAM 不可靠，分片丢一片整包丢弃；默认入向限速（每连接 1000 包/s、4 MiB/s；每房间 5000 包/s、32 MiB/s）。
3. **官方扩展仅 `virtual-lan 1.0.0`**：只从已签名官方清单指定的 GitHub Releases 在线下载，手动安装/更新/启用/停用/卸载，不后台自动更新/不降级、不支持离线第三方源/镜像；扩展清单/包签名不替代代码审计；helper/扩展包/exe 未做 Authenticode 代码签名（`wintun.dll` 为官方 Wintun 0.14.1 签名 `WireGuard LLC`；主 exe 未签名可能触发 SmartScreen）。`GameLinkVlanHelper` 自动启动 `LocalSystem`，停用保留服务与文件，卸载不可逆。
4. **v0.2.x 数据兼容**：v0.2.0–v0.2.5→v0.2.6 保数据升级；v0.1.x 不兼容、不迁移；回退 v0.2.4 或更旧服务端前备份并接受含 `vlan` 状态丢失 VLAN 数据。
5. **既有产品边界**：指纹是客户端自算可伪造，不是硬件认证；邀请码持有即凭证（仅访客）；被移出 = 每网络指纹永久拉黑（换码不解除、换新设备可重新加入）；单房主主体、无 2FA/多房主/加入审批/按成员 ACL；纯内存 `--no-state` 重启丢全部状态。

## 6. 相关文档与索引

- 用户：[README](../README.md)　[常见问题](faq.md)　[安全说明](security.md)　[扩展与虚拟局域网用户手册](extensions-vlan-guide.md)
- 部署：[Docker 部署](deploy-docker.md)　[systemd 部署](deploy-systemd.md)
- 契约与实现：[protocol.md](protocol.md)（§4.5、§8.2 reason 兜底说明）　[client-v2-api.md](client-v2-api.md)（§21 补丁说明）　[desktop/README.md](../desktop/README.md)　[extensions.md](extensions.md)　[virtual-lan.md](virtual-lan.md)
- 开发与发布：[development.md](development.md)　[architecture.md](architecture.md)　[release.md](release.md)（v0.2.6 发布清单）　[server-retest-v0.2.6.md](server-retest-v0.2.6.md)　[final-acceptance-v0.2.6.md](final-acceptance-v0.2.6.md)（最终集体验收报告 + captain 发布注记）　[QA 报告 §14](../tests/QA-REPORT.md)
- 历史归档（顶部已加 v0.2.6 历史注记，原文不重写，不适用于 v0.2.6）：[release-v0.2.5.md](release-v0.2.5.md)　[final-acceptance-v0.2.5.md](final-acceptance-v0.2.5.md)　[server-retest-v0.2.5.md](server-retest-v0.2.5.md)　[QA-REPORT-v0.2.5.md](../tests/QA-REPORT-v0.2.5.md)
- 更早历史：[release-v0.2.4.md](release-v0.2.4.md)　[release-v0.2.3.md](release-v0.2.3.md)　[release-v0.2.2.md](release-v0.2.2.md)　[release-v0.2.1.md](release-v0.2.1.md)　[release-v0.2.0.md](release-v0.2.0.md)　[QA-REPORT-v0.2.4.md](../tests/QA-REPORT-v0.2.4.md) 等
