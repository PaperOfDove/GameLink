# Game Link（鸽链）v0.2.3 发布说明与升级指南
> **历史存档注记（v0.2.4 时添加，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文是 **v0.2.3** 发布时的原文（v0.2.3 已由 captain 冻结发布并完成外部 Linux 复测），仅作历史记录与 v0.2.3 的 LN-R022-01 客户端 UDP 重连恢复修复参考。文中版本号（`0.2.3`/`2.0.3`/`0.2.3.0`）、exe 大小/SHA-256（15,796,736 字节 / `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`）、源码归档、验证数字与发布状态**均针对 v0.2.3，不是 v0.2.4 的校验值或当前状态**；文中「外部多轮 `-race`/Docker/systemd/保数据升级未执行、LN-R022-01 待外部关闭」等表述是 v0.2.3 发布当时的历史边界，已被 2026-12-25 外部 Linux 复测更新：**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 **当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。下文正文保留 v0.2.3 原文。
> **版本**：`0.2.3`（客户端 UDP 重连恢复修复 + 测试稳定性强化；协议仍为 `gamelink/2`；服务端 `0.2.3`、桌面 `0.2.3`、客户端核心/CLI `2.0.3`）　**日期**：2026-12-25（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是面向用户、部署者与升级者的 v0.2.3 简版发布说明；完整发布清单、交付物位置、已执行证据、未实跑边界与检查表见 [`release.md`](release.md)，最终集成验收报告见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)（`t6/release-v023` 已产出并回填：结论 PASS（Windows 可执行范围 + 本机 WSL2 Linux 真实 `-race` 证据范围）；captain 已冻结发布）。协议契约见 [`protocol.md`](protocol.md)（v0.2，`gamelink/2`，本版未改协议正文），安全边界见 [`security.md`](security.md)，客户端 API 见 [`client-v2-api.md`](client-v2-api.md)（新增 §18 记录本版修复），独立 QA 复验见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §11，Linux 多轮 `-race`、Docker/systemd 实机与兼容升级复测任务书见 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)。v0.2.2、v0.2.1、v0.2.0 与 v0.1.x 的发布说明仅作历史归档：[`release-v0.2.2.md`](release-v0.2.2.md)、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.0.md`](release-v0.1.0.md)。
>
> 文中所有地址、域名、密钥、指纹、邀请码均为占位符或合成示例；**不要在真实部署中照抄任何示例密钥/邀请码**。
>
> **发布状态（已由 captain 冻结）**：`t1`–`t6` 全部工作均已完成（客户端修复/测试强化、服务端审计、桌面重建、独立 QA、文档、最终集成/清理/最终验收报告回填）。captain 已在最终发布提交上创建 annotated `v0.2.3` 标签，并生成、冻结 `dist/game-link-v0.2.3-source.tar.gz`/`.zip`（265 个受控文件）、新版 `dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.3.md` 与 `dist/compat/game-link-v0.2.0-source.tar.gz` + `COMPAT-SHA256SUMS`（仅 B4/C-upgrade，不进入发布校验清单）。旧 v0.2.2 归档/旧 `SHA256SUMS`/旧交接/旧 `compat/` 已由 `t6` 清理；最终校验值以随附校验文件与实际交付文件为准。**外部独立/高配 Linux 多轮完整 `-race`、UDP 长稳、Docker/systemd 0.2.3 实机、保数据升级、公网/NAT 与 Windows 人工复核均未执行**，本文不宣称这些项目已通过。仓库未配置远端，推送/Release 由维护者执行。

## 1. 本版要点

v0.2.3 是 **v0.2.2 的客户端 UDP 重连恢复修复与测试稳定性强化版本**，不是协议/功能版本：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、非 Windows 测试回退容器 `GLFILE2`、Windows 生产密文 `GLDPAPI2`、权限模型、数据平面语义与部署端口（Docker **8443/udp**、systemd **443/udp**）全部保持不变；不新增命令或 UI 功能，**产品安全模型与权限边界无变化**。**服务端产品代码未改**（仅版本常量升 `0.2.3` 与新增 `server/udp_lifecycle_test.go`）；客户端运行时有一处真实竞态修复；其余改动为测试同步/稳定性强化、版本元数据与文档。

| 编号 | 范围 | 问题根因 | v0.2.3 处理 | 验证与边界 |
|---|---|---|---|---|
| **LN-R022-01** | **客户端运行时竞态修复**（`client/relay_session.go`）+ 测试同步强化 | 服务端在 `MEMBER_RESUME`/`NETWORK_OPEN` 绑定新连接后即可把隧道标 online、广播快照，并把请求者的 DATAGRAM/入站 TCP 流转发到所有者新连接；而客户端新 `relayConn` 的 `nets`/`own` 映射要等认证响应 → `applySnapshot` → `syncNetwork` 才登记。旧 `handleDatagram` 在 `rn==nil` 时直接丢弃首个数据报，旧 `handleOwnerTCPStream` 以 `SERVICE_NOT_FOUND` 重置首个入站流——请求者刚看到隧道 online 就发送时可能丢失首包/首连 | `relayConn` 新增 `syncCh`/`syncNetwork` 完成时 `signalSyncedLocked` 唤醒、`relayOwnerSyncWait=2s` 兜底与 `droppedNets`；`handleDatagram`/`handleOwnerTCPStream` 在视图未登记时短暂等待（`syncNetwork` 登记即放行；`close`/`stopCh` 或 2s 上限后按原语义丢弃/重置）；显式 `dropNetwork` 的网络由 `droppedNets` 立即丢弃、不阻塞其它网络。不改协议/API/schema/语义，不涉及认证、加密或权限。`member.go` 仅新增包内测试钩子 `beforeRelaySync`（生产 `testHooks==nil` 无行为影响）。测试侧：`waitTunnelsReady` 要求同所有者全部指定隧道 `Enabled&&Online` 且在线无 `ListenErrors`，`udpEchoThroughDiag` 失败附 attempts 与状态诊断（**6s/300ms/60ms 超时未放宽**）；`relay_integration_test.go`、`lifecycle_restart_test.go` 全部重启/离线后回显点补齐同步；新增确定性回归 `TestOwnerRelayDeliversDuringAuthSnapshotWindow` | 负向对照：临时副本把 `client/relay_session.go` 换回 v0.2.2 旧 blob 后该回归**确定性 FAIL（4.21s）**；修复后在 Windows 非 `-race` `-count=100` **100/100**、本机 WSL2 Linux 真实 `-race -count=100` **100/100**、`TestMultiOwnerTCPAndUDP -race -count=100` **100/100**、client 全包 `-race -count=5 -shuffle=on` **135/135**、0 DATA RACE。**外部高配云主机/独立 Linux 的连续多轮完整 `-race` 与公网复测仍是最终关闭依据（§4）**；外部报告的 6.35s 超时本地 Windows/WSL2 均未复现，不把它唯一归因于已证实缺陷 |
| **测试稳定性审计**（独立 QA `tests/`，不含产品代码） | 测试侧 | 部分测试用固定 `time.Sleep` 等待异步正向事件；9 个长测试共享“测试起始时刻”的 10–15s deadline，在 `-race`/高负载下可与产品行为无关地超时假失败 | 8 处同步用途固定 sleep 替换/删除为事件/真实流量/真实 RPC 屏障（locks 150ms→pt2 真实回显；tray 200ms→a1 真实回显；persistence 700ms/500ms/120ms/150ms→接管/回显/映射撤销/真实流；relay 2×150ms 删除并保留 1.3s `udpExpectNoReply`+后端命中计数）；新增 `qaOpCtx(t)`，9 个测试 110 处公开 API 操作改为每次操作新鲜计时（单次上限仍 10s）；1 处“成员操作后立即读另一客户端快照”改为带超时等待。剩余 sleep 仅时间戳跨秒构造、负向观察窗口、有界轮询节拍。新增公开 API 回归 `TestQA05_V023MemberReconnectUDPRecovery`（Bob 成员 3 轮真实关闭/同目录重开 + 服务端重启后立即 UDP/TCP 回显） | 全部负向断言保留，未放宽 UDP 回显超时或失败判定；QA 新增回归在 WSL2 Linux `-race -count=50` **50/50**；`tests -count=2 -shuffle=on` Windows **74 PASS/0 FAIL**（37 顶层×2）；详见 QA 报告 §11.2 |

**继承自 v0.2.2 与 v0.2.1 的修复（包含在本版中，不再重复修复）：**

- **LN-R021-01（v0.2.2，仅测试同步）**：`client/lifecycle_restart_test.go` 在跨客户端 `LockTunnel` 前经 `waitForTunnelInSnapshot` 轮询房主公开快照，直到包含 `AliceLocked`（admin-owned、enabled、unlocked、Alice admin、`MyRole=host`）；`testenv_test.go`、`roles_invites_test.go`、`tray_test.go`、`tunnels_test.go` 同类同步。**产品运行逻辑无变化。**
- **LN-001（v0.2.1，测试/文档同步）**：非 Windows 测试回退文件密钥存储实现为 `GLFILE2`（`secrets.json`，0600，后端 `file-test-fallback`，**仅测试回退**）；QA 断言/扫描正则/日志/文档统一并新增 `TestQA09_SecretStoreMagicSync` 静态防漂移。Windows 生产仍为 `GLDPAPI2`/`secrets.dat`，未放宽。`v0.2.3` 未改 `client/secret_*.go`。
- **LN-002（v0.2.1，客户端产品修复）**：初始 `INVITE_LIST` 在 `WaitReady`/上线前同步并应用；`Status.Invites` 按当前角色二次过滤；`RefreshNetwork` 不静默吞错；CLI `invite list` 主动同步刷新。客户端/CLI 自 v0.2.1 起 `2.0.1`，本版 `2.0.3` 沿用同一修复。
- **LN-003（v0.2.1，测试夹具竞态）**：QA04 重启测试使用 `restartWithClients` 确定性屏障与 `Revision` 严格递增断言；产品数据面未改。

### 1.1 版本标识（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.3 标识 |
|---|---|
| `gamelink-server` | `gamelink-server 0.2.3 (protocol v2)`；`defaultVersion="0.2.3"`，`-ldflags "-X main.version=..."` 覆盖保留；`deploy/Dockerfile` 默认 `ARG VERSION=0.2.3`；CI `docker` 作业 `--build-arg VERSION=0.2.3` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`；`client.ClientVersion="2.0.3"`；`--json version` 报 `version=2.0.3`、`protocol=2`、`alpn=gamelink/2`；HELLO 上报协议 `2`、客户端版本 `2.0.3`；`--help` 首行含 `Game Link（鸽链）v0.2.3 客户端核心命令行（gamelink/2）` |
| `GameLink.exe` | PE `ProductVersion`/`FileVersion=0.2.3`，固定版本 `0.2.3.0`，`ProductName=Game Link（鸽链）`，`FileDescription=Game Link（鸽链）桌面客户端`；`desktop/wails.json` `productVersion=0.2.3`、`desktop/build/windows/info.json` 固定 `0.2.3.0`/`0804`/`0409` 均 `0.2.3`、`desktop/backend.go` `appVersion="0.2.3"`、前端 `package.json`/`package-lock.json` `0.2.3`；经本地 `replace ../` 编入含 LN-R022-01 修复的 client 2.0.3 源码并重建；未签名 |
| 协议/数据 | `ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLFILE2`（非 Windows 测试回退）、`GLDPAPI2`（Windows 生产）——**全部未变** |

版本字符串升级不代表协议升级：v0.2.3 与 v0.2.2、v0.2.1、v0.2.0 的线路格式、状态/配置校验和、错误码语义与数据格式相同。

## 2. 升级须知（先读）

### 2.1 从 v0.2.0、v0.2.1 或 v0.2.2 升级：兼容的保数据补丁升级

**不需要重新初始化、不需要清空数据、不需要轮换证书/建房密钥，也不需要重新分发仍然有效的 `GLI2` 邀请码。** 建议先备份，然后把服务端与**所有**客户端一起升级到 0.2.3 / CLI 2.0.3 / 桌面 0.2.3，保持版本一致——**尤其客户端必须升级**：LN-R022-01 的实际修复位于客户端核心（并编入桌面 exe 与 CLI），只升级服务端不会获得该修复：

- **Docker**：按 [`deploy-docker.md`](deploy-docker.md) 第 10.3 节，备份 `deploy/data` → `docker compose build`（默认 `VERSION=0.2.3`）→ `docker run --rm gamelink-server:local version` 核对 `gamelink-server 0.2.3 (protocol v2)` → `docker compose stop`（优雅停机）→ `up -d` 保留原卷、原 `server.json`、原证书/私钥与原 `state.json`。**不要**执行 `down -v` 或删除数据卷、不要重新 `init`；首次启动仍只监听 **8443/udp**，加固模板未变。v0.2.3 服务端镜像内产品代码未变（仅版本号），但为保持版本一致建议一并替换；真实 Linux 上的保数据升级路径属外部复测项，见 §4 与任务书 B4。
- **systemd（原生二进制）**：按 [`deploy-systemd.md`](deploy-systemd.md) 第 10.3 节，备份 `/etc/gamelink` 与 `/var/lib/gamelink/state.json` → 停服务 → 备份并替换 `/usr/local/bin/gamelink-server` 为 0.2.3（`gamelink-server version` 核对）→ 启动。保留 `version: 2` 的配置、证书/私钥与原 `state.json`；沿用原证书则客户端固定指纹不变，网络/角色/隧道/邀请/封禁延续。默认仍 **443/udp** + `CAP_NET_BIND_SERVICE`。真实路径属于外部复测项，见任务书 C-upgrade。
- **Windows 桌面客户端**：退出旧客户端，备份并替换为 v0.2.3 的 `GameLink.exe`（核对 §3 候选大小/SHA-256/PE，最终以随附 `SHA256SUMS` 为准）；**保留原数据目录**（`%APPDATA%\GameLink` 或你的 `GAMELINK_DATA_DIR`）。`config.json`/`state.json`（v2）与 `secrets.dat`（`GLDPAPI2`）格式未变，重启后恢复服务器、固定指纹、网络与当前邀请码；「关于」应显示 `0.2.3`、`gamelink/2`。多所有者 UDP 重连恢复修复仅包含在 v0.2.3 客户端中。
- **CLI/客户端核心**：替换为用当前源码构建的 `gamelink-client` 2.0.3（`--version` 核对 `gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`）；数据目录不变，`invite list` 行为与 2.0.1/2.0.2 相同（立即完整可见历史）。`invite list` 的 Linux 真实一次性进程回归见任务书 A4.4/A4.6。

**回滚**：保留旧二进制/镜像（v0.2.2、v0.2.1 或 v0.2.0）与升级前备份即可回退（数据格式同为 v2）；若升级后写入的新状态旧版本无法解释，应同时恢复升级前 `state_file`/数据目录备份。不要长期混用旧版客户端/服务端；遇到问题先统一版本再定位（回退到 v0.2.2 客户端会重新暴露 LN-R022-01 的所有者侧重连窗口）。

### 2.2 从 v0.1.x 升级：仍不兼容，全新初始化

该边界自 v0.2.0 起、v0.2.1/v0.2.2/v0.2.3 沿用：旧 `GLI1` 邀请码、v1 `server.json`/`state_file`、客户端 v1 `config.json` 与旧密钥密文均被拒绝且不迁移。必须备份并归档旧数据 → 用 v0.2.3 **全新 `gamelink-server init`**（Docker 必须 `--listen 0.0.0.0:8443`；systemd `--listen 0.0.0.0:443` 与原生 v2 路径）→ 空状态启动 → 客户端清空旧数据目录并用 v0.2.3 exe 重新添加服务器/固定新指纹/重建网络 → 重新分发 `GLI2` 邀请码。完整步骤见 [README「从 v0.1.x 升级」](../README.md#从-v01x-升级到-v023不兼容全新初始化)、[`deploy-docker.md`](deploy-docker.md) 第 10.4 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.4 节；原兼容性矩阵与旧产物记录见历史 [`release-v0.2.2.md`](release-v0.2.2.md)、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)。旧 exe/源码归档哈希仅作历史，**不要**拿旧哈希校验 v0.2.3 产物。

## 3. 产物、校验值与获取方式

> 仓库与源码归档不随附预编译的 `gamelink-server`/`gamelink-client`；`GameLink.exe` 作为 Release 附件单独上传（被 `.gitignore` 忽略，不提交进 git）。**最终校验值以随附 `SHA256SUMS` 与实际交付文件为准**；v0.2.3 源码归档哈希只写在随附 `SHA256SUMS`，不内嵌在会被打进同一归档的文档中。**v0.2.0 兼容输入归档不属于 v0.2.3 发布附件，也不进入 v0.2.3 发布校验清单。**

| 产物 | 位置 / 构建方式 | 校验信息 |
|---|---|---|
| `GameLink.exe`（Windows x64 单文件，未签名） | 发布附件；仓库构建输出 `dist/GameLink.exe`（= `desktop/build/bin/GameLink.exe`），由 `pwsh -NoProfile -File desktop/scripts/build.ps1` 重建（`t3/desktop-v023`，版本元数据 `0.2.3`，经本地 `replace ../` 编入含 LN-R022-01 修复的 client 2.0.3） | **v0.2.3 发布候选（`t3` 实测、`t4` 只读复核）**：**15,796,736 字节 / 约 15.06 MB**；SHA-256 **`d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`**；mtime **2026-12-25 17:19:31 +08:00**；PE `FileVersion`/`ProductVersion=0.2.3`（固定 `0.2.3.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`OriginalFilename=GameLink.exe`、`CompanyName=Game Link`；未签名。`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节一致、同 mtime；内嵌前端含「不兼容 v0.2.3」版本提示、不含 0.2.2/演示标记；`go version -m` 显示 Go 1.27.5 并经本地 `replace ../` 编入根模块。独立 QA 只读复核一致（未重建/未启动 exe）；最终以冻结后随附 `SHA256SUMS` 为准。若维护者之后重建得到不同哈希，以新实际产物与随附 `SHA256SUMS` 为准，并同步更新文档 |
| 历史 `GameLink.exe`（v0.2.2） | 仅历史归档记录 | 15,794,176 字节 / SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b` / PE `0.2.2`（固定 `0.2.2.0`）。**字节数与哈希均与 v0.2.3 不同，不是 v0.2.3 的校验值** |
| 历史 `GameLink.exe`（v0.2.1） | 仅历史归档记录 | 15,794,176 字节 / SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434` / PE `0.2.1`（固定 `0.2.1.0`）。不是 v0.2.3 校验值 |
| 历史 `GameLink.exe`（v0.2.0） | 仅历史归档记录 | 15,782,400 字节 / SHA-256 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2` / PE `0.2.0`（固定 `0.2.0.0`）。不是 v0.2.3 校验值 |
| v0.2.3 源码归档 `game-link-v0.2.3-source.tar.gz` / `.zip` | captain 已在最终发布提交上 `git archive` 生成并冻结；顶层 `game-link-0.2.3/`，含 265 个受控文件；不含 `.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、`dist/`、真实配置/证书/密钥/状态/日志 | SHA-256 **见随附 `dist/SHA256SUMS`**（不内嵌自引用哈希）；Linux 测试方按 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) 第 2 节校验。`dist/` 还含 `SHA256SUMS`、`RETEST-HANDOFF-v0.2.3.md` 与 `compat/`（v0.2.0 兼容测试输入与 `COMPAT-SHA256SUMS`，仅作 B4/C-upgrade 输入，不进入发布校验清单）；旧 v0.2.2 文件已清理 |
| **兼容升级测试输入** `game-link-v0.2.0-source.tar.gz` | **计划随复测包附带、由不可变 `v0.2.0` 标签生成的 v0.2.0 源码归档**（拟放 `dist/compat/`，实际文件名/位置以冻结后的交接说明为准）；**只用于任务书 B4（Docker）与 C-upgrade（systemd）构建旧版 v0.2.0 镜像/二进制**，用来生成真实的 v0.2.0 数据后补测保数据升级 | **不是 v0.2.3 发布附件，不混入 v0.2.3 的 `SHA256SUMS`/发布校验清单**；其校验值以随附 `COMPAT-SHA256SUMS`（与交接说明）为准。若缺失或校验失败，B4/C-upgrade 标 `BLOCKED`/`NOT RUN（兼容输入缺失）`，不得用伪造的旧版替代，也不得把该项写成通过 |
| `gamelink-server`（从源码构建） | `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.3" -o bin/gamelink-server ./cmd/gamelink-server`；容器 `docker build --build-arg VERSION=0.2.3 -f deploy/Dockerfile -t gamelink-server:local .`（Dockerfile 默认即 `0.2.3`） | 默认 `version` → `gamelink-server 0.2.3 (protocol v2)`；`-X main.version` 覆盖保留（v0.2.2 时实测 `9.9.9` 生效，本版沿用同一代码路径）；QA 临时构建实测 `version`/`--json version` 输出一致 |
| `gamelink-client`（客户端核心/测试 CLI，从源码构建） | `go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client` | `gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`；`--json version` 的 `version=2.0.3`、`protocol=2`、`alpn=gamelink/2` |
| 独立 QA 报告 | [`tests/QA-REPORT.md`](../tests/QA-REPORT.md)（§11 为 v0.2.3 复验；§0–§10 为 v0.2.2 及更早历史原文；v0.2.2 全文归档 [`tests/QA-REPORT-v0.2.2.md`](../tests/QA-REPORT-v0.2.2.md)，更早 [`tests/QA-REPORT-v0.2.1.md`](../tests/QA-REPORT-v0.2.1.md)、[`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)、[`tests/QA-REPORT-v0.1.1.md`](../tests/QA-REPORT-v0.1.1.md)） | 结论 **PASS（Windows 本机可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围）**；未实跑边界见 §4 与 QA 报告 §11.5 |

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# v0.2.3 发布候选值：d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc
(Get-Item .\dist\GameLink.exe).Length
# v0.2.3 发布候选值：15796736
```

```powershell
# 仅用于核对随复测包附带的 v0.2.0 兼容测试输入（不是 v0.2.3 发布校验；冻结后才存在）：
# Get-FileHash .\dist\compat\game-link-v0.2.0-source.tar.gz -Algorithm SHA256
# 与随附 COMPAT-SHA256SUMS 对照；具体文件名/位置以实际交接为准。
```

```bash
sha256sum GameLink.exe     # 以冻结后 Release 随附 SHA256SUMS 为准
```

自行从源码重建的 exe 未必逐字节可复现；以随附 `SHA256SUMS` 为准。exe 未做代码签名，首次运行可能触发 Windows SmartScreen；本文不承诺无警告，也不绕过 SmartScreen。

## 4. 验证结果与未实跑边界（如实披露）

**已在 Windows 开发机与本机 WSL2 Linux 实际执行并通过的证据**（完整命令/耗时/日志见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §11 与 [`release.md`](release.md) §3；全部使用合成证书/密钥/指纹/回环地址）：

- **独立 QA（`t4/qa-verify-023`，PASS：Windows 可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围）**：未发现阻断/高/中等级缺陷。**LN-R022-01 的真实运行时竞态修复经独立负向对照、代码审查、Windows 压力与 WSL2 真实 `-race` 验证**；服务端审计未发现导致该现象的服务端缺陷，`server/` 产品代码未改。
- **Windows 原生（非 `-race`，不得称为 Windows `-race` 通过）**：`TestMultiOwnerTCPAndUDP -count=200` → **200 PASS / 0 FAIL**（46.902s）；owner-ready 回归 `-count=100` → **100 PASS / 0 FAIL**；`-run 'UDP|Relay|Restart' -count=30 -shuffle=on` → **90 PASS / 0 FAIL**（3 用例×30）；client 全包 `-count=5 -shuffle=on` → **135 PASS / 0 FAIL**（27 顶层×5）；根 `scripts/check.ps1` exit 0；`tests -count=2 -shuffle=on` → **74 PASS / 0 FAIL**（37 顶层×2，seed `1798191804187673800`，`ok …/tests 133.144s`）；QA04 `-run 'TestQA04_' -count=100` **500 PASS / 0 FAIL**、最终代码 `-run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50` **250/250**、raw 接管 `-count=20 -shuffle=on` **20/20**；LN-002/QA09/QA10/SecretStoreMagicSync 全 PASS。
- **本机 WSL2 Ubuntu 24.04.5 LTS 真实 Linux `-race`**（Linux 6.18 系列内核（WSL2，microsoft-standard-WSL2）x86_64，20 vCPU，Go 1.27.5 linux/amd64，gcc 13.3.0，`CGO_ENABLED=1`；全新无 `.git` tar 副本）：`TestMultiOwnerTCPAndUDP -race -count=100` → **100/100**（30.672s）；`TestOwnerRelayDeliversDuringAuthSnapshotWindow -race -count=100` → **100/100**（18.046s）；`UDP|Relay|Restart -race -count=30 -shuffle=on` → **90/90**；client 全包 `-race -count=5 -shuffle=on` → **135/135**（seed `1798191738053708921`）；新 QA 回归 `TestQA05_V023MemberReconnectUDPRecovery -race -count=50` → **50/50**；`server/`+`pkg/...`、`cmd/...` `-race` 全部 `ok`；全部日志 **0 `WARNING: DATA RACE` / 0 `panic:`**。
- **负向对照（临时无 `.git` 副本，不改工作区）**：`client/relay_session.go` 换回 git `HEAD`（v0.2.2）blob（SHA-256 `d8f22be7…9227`）后，`TestOwnerRelayDeliversDuringAuthSnapshotWindow` **确定性 FAIL（4.21s）**，断言提示首包未进入等待登记路径；当前修复（SHA-256 `a2baa7ad…15fa`）下通过。
- **版本/部署断言与发布候选只读核对**：运行时实测 server `gamelink-server 0.2.3 (protocol v2)`（`version --json` 同）、client/CLI `gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`、`--json version` 为 `{"alpn":"gamelink/2","name":"gamelink-client","protocol":2,"version":"2.0.3"}`、help 首行含 `Game Link（鸽链）v0.2.3`；desktop `0.2.3`/固定 `0.2.3.0`、Dockerfile 与 CI `VERSION=0.2.3`；QA10 `version_metadata_v023` PASS；协议常量仍 `gamelink/2`；`GLFILE2`/`GLDPAPI2` 断言未放宽（`TestQA09_SecretStoreMagicSync` PASS、Windows 运行期 DPAPI 严格断言 PASS）。`dist/GameLink.exe` 15,796,736 字节 / SHA-256 `d08f2316…a5c9fc` / PE `0.2.3`/`0.2.3.0`，与 `desktop/build/bin/GameLink.exe` 字节一致；QA 只读核对、未启动 exe；`t6` 只读复核一致（另核对 `go version -m`、`NotSigned`、内嵌前端/原始字节版本提示），未重建、未启动。
- **桌面端（`t3/desktop-v023`）**：元数据/版本字面量升至 `0.2.3`，经本地 `replace ../` 编入 client 2.0.3 并重建 exe；`desktop/scripts/check.ps1` exit 0（`tsc --noEmit`、vitest 7 文件 **67/67**、vite 生产构建 `index-CizvdTGN.js` 361.58 kB / gzip 112.13 kB、Go gofmt/vet/test）；桌面无缓存 `go test ./... -count=1 -v` exit 0：`desktop` 9 顶层（6 单测 + 3 个真实集成测试，自构建真实 `gamelink-server` 0.2.3 子进程 + `client.Manager` 2.0.3，`Boot.About.Version=="0.2.3"`）+ `desktop/shell` 13 = **22 顶层 PASS / 0 FAIL**。
- **文档（`t5/docs-v023`）**：README、SECURITY、architecture、development、security、faq、deploy-docker、deploy-systemd 更新为 v0.2.3 / 2.0.3；v0.2.2 与更早发布/验收/复测文档顶部加历史注记并保留原文；新增本文、[`release.md`](release.md)（v0.2.3 发布候选清单）与 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)；文档自检与 QA09/QA10 复跑结果见 [`release.md`](release.md) §4。`t5` 未改代码/测试/部署/`desktop/README.md`/`client-v2-api.md`/`protocol.md`/`tests/QA-REPORT.md`。
- **最终集成（`t6/release-v023`，已完成）**：结论 **PASS（Windows 可执行范围 + 本机 WSL2 Linux 真实 `-race` 证据范围）**，报告见 [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)。`t6` 实跑（Windows 原生，均非 `-race`）：根 `scripts/check.ps1` exit 0（68.2s）；`desktop/scripts/check.ps1` exit 0（13.1s，vitest 67/67）；桌面无缓存 Go **22 PASS/0 FAIL**；`tests -count=2 -shuffle=on` **74 PASS/0 FAIL**（seed `1798193828271589500`，126.936s）；client 定向 `TestMultiOwnerTCPAndUDP`/`TestOwnerRelayDeliversDuringAuthSnapshotWindow`/`TestServerRestartAndClientRestartRecovery` 各 `-count=100` **300 PASS/0 FAIL**（53.598s）；client 全包 `-count=5 -shuffle=on` **135 PASS/0 FAIL**（seed `1798193799585900300`）；QA04 全组 `-count=100` **500 PASS/0 FAIL**；QA 新回归与 `TestQA05_MultiOwnerUDP` 各 `-count=20 -shuffle=on` **40 PASS/0 FAIL**；Linux 交叉 `build`/`vet`/10 包 `test -c`/arm64 `build` 全 exit 0（仅编译）；Windows `-race` 尝试 exit 2（无 gcc，如实记录），真实 `-race` 证据仍为 QA 本机 WSL2 实跑（上）；`dist/` 清理后仅保留 `GameLink.exe`；最终文档后 QA09/QA10、文档自检与无 `.git` 副本结果见 [`release.md`](release.md) §4.3 与最终验收报告 §4.6。captain 随后执行最终冻结。

**未在外部真实环境执行、不得写成已通过的边界**：

1. **外部高配云主机/独立 Linux 主机多轮完整 `-race`（最高优先，LN-R022-01 最终外部关闭依据）**：`CGO_ENABLED=1 go test -race -count=1 ./...` **连续至少 5 轮（建议更多）**全部 exit 0、0 DATA RACE、0 FAIL；`go test -race ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v`；`TestOwnerRelayDeliversDuringAuthSnapshotWindow -race` 多轮；`TestServerRestartAndClientRestartRecovery -race -count=20`（建议 50）；同步审计涉及的 3 个测试 `-race -count=20`；client 全包 `-race -count=3 -shuffle=on`；QA04 `-race` 可选。本机 WSL2 已通过上列定向矩阵且 0 DATA RACE，但仍是同一开发机上的虚拟化 Linux，**不能替代外部独立主机**；此前完整 `-race` 下曾偶发 UDP 回显超时，最终关闭以本轮外部连续全绿为准。**必须由外部按 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) 阶段 A3 执行后判定，报告交回前不得写成已由外部 Linux `-race` 关闭。**
2. **真实 Linux 上的 `GLFILE2`/`file-test-fallback` 运行分支、Unix 属主保留测试与外部全量 `tests`**：`secrets.json` 0600、`GLFILE2` 魔数断言/日志、`server/init_owner_unix_test.go`（root 与普通用户）、Linux 全量 `tests` 多轮与 `tests -race` —— 外部 **NOT RUN**（WSL2 仅覆盖 client/server/pkg/cmd `-race` 与新 QA 回归 `-race`，未跑全量 `tests -race`）；由任务书 A2/A3/A5 覆盖。
3. **外部 Linux Docker 8443/udp（v0.2.3）**：`docker build`/镜像版本、compose 以非 root `65532` + host 网络 + 只读根 + 无 capability 运行、`init --listen 0.0.0.0:8443`、`healthy`、`ss -lunp` 仅 UDP 8443、`state_file` v2 落盘/重启恢复、CLI 握手/建房/角色/邀请冒烟、Docker 上 LN-002 一次性 CLI。本机无 Docker CLI（QA10 记录 `DOCKER-UNAVAILABLE`），仅静态审查通过；由任务书阶段 B1–B3 覆盖。
4. **外部 Linux systemd 443/udp（v0.2.3）**：非 root `gamelink` + `CAP_NET_BIND_SERVICE` 绑定、`ProtectSystem=strict`/`StateDirectory`/`ReadWritePaths`、`healthcheck`、SIGTERM 优雅停机/重启恢复、CLI 冒烟。本机无 systemd；由任务书阶段 C1–C3 覆盖。
5. **v0.2.0/v0.2.1/v0.2.2→v0.2.3 保数据升级（B4 Docker / C-upgrade systemd）**：使用冻结后随复测包附带的 `game-link-v0.2.0-source.tar.gz`（由不可变 `v0.2.0` 标签生成）构建真实 v0.2.0 旧镜像/二进制，完成 `init` 并创建网络/成员/角色/邀请/隧道后，保留卷/配置/证书/私钥/`state.json` 替换为 v0.2.3（不重新 `init`），核对版本 `0.2.3`、只监听预期端口、原网络/成员/角色/邀请/隧道仍有效、旧有效邀请码仍可导入、状态仍为 v2、无数据丢失。**NOT RUN**。协议/数据格式与 v0.2.3 服务端产品代码未变只是代码审计结论，不等于升级路径已验证。若已有 v0.2.2 实机环境，可直接做 v0.2.2→v0.2.3 替换作为补充，但不能替代 B4/C-upgrade。
6. **真实 Windows 桌面交互（v0.2.3 exe）**：`t3` 重建、`t4` 只读核对哈希/PE/构建信息，均**未启动 release exe**；未做 WebView2 窗口渲染/交互、通知区图标/真实鼠标点击/右键动态菜单/置灰、关闭询问弹窗（默认焦点/Esc/记住选择）、最小化到托盘、OS 关机/注销、SmartScreen/签名/杀软，以及真实多所有者 UDP 重连的人工联机复核。由任务书阶段 W 与 `desktop/README.md` 第 7 节人工复核。
7. **真实硬件设备指纹与 DPAPI 跨环境**：`MachineGuid`+SMBIOS UUID/卷序列号真实读取、换主板/重装后哈希变化、跨用户/跨机器密文不可解；自动化只用合成指纹。
8. **公网/WAN、跨 NAT、真实多台设备、丢包/路径 MTU 与 UDP `-race` 长稳浸泡**：自动化端到端均在回环/本机 WSL2 完成；推荐在真实云测试机与第二台外网主机上按任务书阶段 D 验证；不具备条件时如实 `NOT RUN`。
9. **GitHub Actions 实际运行、`wails build` 可复现性、代码签名、第三方依赖/供应链审计**：工作流仅本地 YAML/静态检查；重建 exe 未必逐字节复现；exe 未签名；不做供应链审计。
10. **发布冻结动作（captain）**：已完成本地冻结——annotated `v0.2.3` 标签、`game-link-v0.2.3-source.tar.gz`/`.zip`、新版 `dist/SHA256SUMS`、`RETEST-HANDOFF-v0.2.3.md`、`dist/compat/game-link-v0.2.0-source.tar.gz` 与 `COMPAT-SHA256SUMS` 均已生成；归档自身哈希只写入校验文件/交接说明。仓库未配置远端，推送与 GitHub Release 上传由维护者执行。

## 5. 发布后人工复核与外部复测

- **Linux 外部复测（必须，最高优先 A3）**：按 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md) 执行：A1 版本/构建/gofmt/vet；A2 无 `.git` 归档 `go test ./...` 与 `tests -count=2 -shuffle=on`；**A3 连续多轮完整 `go test -race -count=1 ./...`（至少 5 轮、建议更多）** + `client -race -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v` + owner-ready/restart 定向 `-race` 多轮 + 同步审计 3 测试 `-race -count=20` + client 全包 `-race -count=3 -shuffle=on` + Unix 属主；A4.4/A4.6 管理员/玩家一次性 CLI `invite list`（LN-002）；A5 QA04 `-count=20/50/200` 与 `tests`；B Docker 8443 与 C systemd 443 的 0.2.3 冒烟 + **B4/C-upgrade v0.2.0→v0.2.3 保数据升级**（若服务端仅版本变化可先按任务书抽检，但 B4/C-upgrade 属于必测项）；D 外部可达性与 W Windows 人工为条件项，不具备条件如实 `NOT RUN`。报告须逐项给出 `PASS/FAIL/BLOCKED/NOT RUN` 与脱敏证据。**测试主机建议**：4 vCPU Ubuntu 虚拟机可用于功能/复现；最终稳定性门禁推荐在空载、资源更充足的专用云主机/runner（如 8 vCPU/8 GB 或同等规格）运行多轮 `-race`，避免并行其它负载；VM 并非根因，资源更充足只是减少噪声，最终仍依赖代码/测试的确定性。
- **Windows 人工复核**：见 [README「Windows 人工复核清单」](../README.md#windows-单-exe-使用流程) 与任务书阶段 W；重点核对「关于」显示 `0.2.3`、`gamelink/2`、exe SHA-256/PE 与随附 `SHA256SUMS` 一致；并做多所有者 UDP 重连人工联机（玩家/管理员 UDP 隧道，所有者退出后同目录重开，请求者看到隧道恢复在线即发送 UDP 应正常回显，后续包与 TCP 同样可用），以及 LN-002 邀请记录首屏/重启完整性。

## 6. 已知限制（摘要，完整见安全文档与 FAQ）

- 服务端可见明文中继内容（两段 TLS 1.3，不是端到端加密/VPN）；设备指纹是客户端自算哈希，可伪造/复制，不是硬件认证或匿名化；被移出后同指纹无法在本网络重新加入，但换新设备+有效邀请码可作为访客加入。
- 单房主主体、无 2FA/多房主/加入审批/按成员或服务的 ACL；邀请码是持有即凭证但加入仅访客；过期不撤销既有成员；网络内所有已绑定成员都可访问非自有在线隧道。管理员不是第二房主，不能管理管理员/房主。
- 指纹变化/重装/换硬件会使旧本地身份作废（需新码）；纯内存模式（`--no-state`）重启丢失全部网络/角色/邀请/封禁；`state_file` 或客户端 `secrets.dat` 丢失不可从服务端/对方恢复。`state_file` 含成员资料与哈希元数据，须 0600 并加密备份。
- UDP 不可靠：大包分片丢一片整条丢弃；仅 IPv4 回环映射；图形客户端仅 Windows 且未签名；Docker 默认 8443/udp、systemd 默认 443/udp；v0.2.x（当前 v0.2.3）与 v0.1.x 不兼容、不迁移。
- **v0.2.3 新增观察（低风险，非阻断）**：异常/恶意服务端若对从未出现在快照中的未知网络持续投递数据报，可使该所有者连接其它网络的数据报交付最多延后 `relayOwnerSyncWait=2s`；合法服务端只为已绑定会话所属网络转发，首个快照登记在毫秒级完成；显式 `dropNetwork` 的网络立即丢弃，入站 TCP 流为独立 goroutine 不受数据报等待影响。协议错误码未变，本轮测试未触发异常延迟。
- 桌面日志仅内存（≤500 条，重启清空）；浏览器 `npm run dev`/vitest 的 TS Mock 仅用于界面预览/测试，不代表真实核心；生产 exe 已裁剪 Mock 与演示数据。非 Windows 的 `secrets.json`（`GLFILE2`）与合成指纹仅为测试回退，不提供生产安全语义。

## 7. 相关文档

- [`README.md`](../README.md)：总览、功能、角色权限矩阵、从 v0.1.x 全新初始化与 v0.2.0/v0.2.1/v0.2.2→v0.2.3 升级提示、Windows 人工复核清单、安全提示、已知限制与验证边界
- [`release.md`](release.md)：v0.2.3 完整发布清单（交付物、校验值位置、构建/使用命令、已执行证据、未实跑边界、发布检查表；`t6` 已回填最终证据，captain 已完成发布冻结）
- [`final-acceptance-v0.2.3.md`](final-acceptance-v0.2.3.md)（`t6/release-v023` 已产出并回填）：v0.2.3 最终集成验收报告（差异/运行时审计、版本/产物、实跑证据、未实跑边界、captain 冻结清单）；历史 [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)
- [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)：Linux 多轮 `-race`、Docker/systemd 实机与 v0.2.0→v0.2.3 保数据升级复测任务书（安全规则/交付校验/验收/报告格式自包含）
- [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §11：v0.2.3 独立 QA 复验；[`tests/QA-REPORT-v0.2.2.md`](../tests/QA-REPORT-v0.2.2.md)：v0.2.2 QA 原文归档；[`tests/QA-REPORT-v0.2.1.md`](../tests/QA-REPORT-v0.2.1.md)、[`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)：更早 QA 原文归档
- [`protocol.md`](protocol.md) / [`protocol-v2-notes.md`](protocol-v2-notes.md) / [`client-v2-api.md`](client-v2-api.md)：协议契约（未变）、实现速查、客户端 API（client-dev 维护，§18 记录 LN-R022-01 修复）
- [`architecture.md`](architecture.md) / [`security.md`](security.md) / [`faq.md`](faq.md)：架构与状态语义（§8 新增所有者侧重连就绪说明）、威胁模型与指纹/邀请/拉黑边界、常见问题（含 A7 v0.2.3 变更）
- [`deploy-docker.md`](deploy-docker.md) / [`deploy-systemd.md`](deploy-systemd.md)：部署、持久化备份、轮换与升级（第 10.3 节 v0.2.0/v0.2.1/v0.2.2→v0.2.3；第 10.4 节 v0.1.x 全新初始化）
- 历史基线：[`release-v0.2.2.md`](release-v0.2.2.md)、[`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)、[`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)、[`release-v0.2.1.md`](release-v0.2.1.md)、[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)、[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)（均仅作历史记录，版本/哈希/结论不适用于 v0.2.3）

---

*本文档已按 v0.2.3 冻结后状态更新：`t1`–`t6` 已完成，本地发布冻结（标签、v0.2.3 源码归档、新版 `SHA256SUMS`、交接说明、兼容输入）已执行；真实外部独立/高配 Linux 多轮完整 `-race`、Docker/systemd 0.2.3 实机、保数据升级、公网/NAT 与真实 Windows 桌面人工复核仍待外部完成；最终校验值以随附 `SHA256SUMS`/`COMPAT-SHA256SUMS` 与实际交付文件为准。仓库未配置远端，推送/Release 由维护者执行。*
