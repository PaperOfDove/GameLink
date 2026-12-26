# Game Link（鸽链）v0.2.2 发布说明与升级指南

> **历史存档注记（v0.2.3 时添加，v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文是 **v0.2.2** 发布时的原文（v0.2.2 已冻结），仅作历史记录与 v0.2.2 的 LN-R021-01 测试同步修复参考。文中版本号（`0.2.2`/`2.0.2`）、exe 大小/SHA-256/PE（15,794,176 字节 / `c321aa3e…2e71b`）、源码归档、验证数字与发布状态**均针对 v0.2.2，不是 v0.2.4 的校验值或当前状态**。v0.2.3（客户端运行时修复 LN-R022-01 + 测试稳定性强化）已冻结并完成外部 Linux 复测，历史说明归档于 [`release-v0.2.3.md`](release-v0.2.3.md)；**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 v0.2.3 与 v0.2.4 均与 v0.2.2 数据兼容。下文正文保留 v0.2.2 原文（含当时“未外部关闭”等历史表述，不再改写）。


> **版本**：`0.2.2`（测试稳定性补丁；协议仍为 `gamelink/2`；服务端 `0.2.2`、桌面 `0.2.2`、客户端核心/CLI `2.0.2`）　**日期**：2026-12-25（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是面向用户、部署者与升级者的 v0.2.2 简版发布说明；完整发布清单、交付物位置、已执行证据、未实跑边界与检查表见 [`release.md`](release.md)，最终集成验收报告见 [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)。协议契约见 [`protocol.md`](protocol.md)（v0.2，`gamelink/2`，本补丁未改协议正文），安全边界见 [`security.md`](security.md)，独立 QA 复验见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §10，Linux 多轮 `-race` 与 v0.2.0→v0.2.2 保数据升级复测任务书见 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)。v0.2.1、v0.2.0 与 v0.1.x 的发布说明仅作历史归档：[`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.0.md`](release-v0.1.0.md)。
>
> 文中所有地址、域名、密钥、指纹、邀请码均为占位符或合成示例；**不要在真实部署中照抄任何示例密钥/邀请码**。
>
> **发布状态（冻结后）**：`t1`–`t4` 测试修复/版本升级/桌面重建/独立 QA、`t5` 文档更新/归档/任务书与 `t6` 最终集成/候选复跑/清理/提交均已完成，`t6` 结论 **PASS（Windows 可执行范围）**，见 [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)。captain 已在最终发布提交上创建 annotated `v0.2.2` 标签，并生成、冻结 v0.2.2 源码归档、新版 `dist/SHA256SUMS`、复测交接说明与 `dist/compat/` 的 v0.2.0 兼容测试输入/`COMPAT-SHA256SUMS`。旧 v0.2.1 归档/旧 `SHA256SUMS`/旧交接已由 `t6` 清理；兼容输入仅用于 B4/C-upgrade，不进入 v0.2.2 发布校验清单。最终校验值以随附 `SHA256SUMS`/`COMPAT-SHA256SUMS` 与实际文件为准。真实 Linux 多轮 `-race`、Docker/systemd 0.2.2 实机与 v0.2.0→v0.2.2 保数据升级仍未执行，本文不宣称这些项目已通过。仓库未配置远端，推送/Release 由维护者执行。

## 1. 本版要点

v0.2.2 是 **v0.2.1 的测试稳定性补丁**，不是协议/功能版本：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、非 Windows 测试回退容器 `GLFILE2`、Windows 生产密文 `GLDPAPI2`、权限模型、数据平面与部署端口（Docker **8443/udp**、systemd **443/udp**）全部保持不变。**产品运行逻辑无变化**：非测试 Go 源码只改了版本常量、帮助横幅与注释；测试侧仅修复测试同步并审计同类测试。

| 编号 | 范围 | 问题根因 | v0.2.2 处理 | 用户可见影响 |
|---|---|---|---|---|
| **LN-R021-01** | 仅测试同步（不改产品运行时） | 旧 `client/lifecycle_restart_test.go` 的 `TestServerRestartAndClientRestartRecovery` 在 Alice `CreateTunnel("AliceLocked")` 返回后立即调用 `host.mgr.LockTunnel`。`LockTunnel` 发请求前按**房主本机快照**预检隧道存在性/所有者/锁级别；而服务端广播的新隧道事件在 `-race` 高并发负载下可能尚未应用到 host 缓存，导致本地预检直接返回 `TUNNEL_NOT_FOUND`（请求未到服务端，产品权限/预检语义正确） | `LockTunnel` 前新增 `waitForTunnelInSnapshot(t, host.mgr, nid, lockedSID, 5*time.Second, …)`：轮询**公开 API** `host.mgr.Status(nid)`，仅当快照存在且含 `AliceLocked`（`OwnerType=member`、`OwnerID=alice`、`Enabled`、`Lock==nil`、Alice 为 `admin`、`MyRole=host`）才发起锁定；超时 `t.Fatalf` 并打印诊断，10ms 仅为采样间隔而非固定 sleep，后续断言未弱化。同类审计：`client/testenv_test.go` 新增 `waitForMemberInSnapshot`/`waitForTunnelInSnapshot` 助手，`cluster.join`/`setRole` 与 `roles_invites_test.go`、`tray_test.go`、`tunnels_test.go` 的跨客户端操作前补同类等待 | 无运行时行为变化；不改变协议、权限、状态格式或 API。修复后的测试在 Windows 上 `-count=100` 100 PASS / 0 FAIL、client 全包 5 轮乱序 130 PASS / 0 FAIL；**真实 Linux 多轮 `-race` 是否彻底消除该偶发失败仍待外部复测（见 §4）** |

**v0.2.1 已修复并包含在本版中的问题（不再重复修复，仅继承）：**

- **LN-001（测试/文档同步）**：非 Windows 测试回退文件密钥存储实现为 `GLFILE2`（`secrets.json`，0600，后端 `file-test-fallback`，**仅测试回退**）；v0.2.1 已把 QA 断言、扫描正则、日志与文档统一为 `GLFILE2` 并新增 `TestQA09_SecretStoreMagicSync` 静态防漂移。Windows 生产始终是 `GLDPAPI2`/`secrets.dat`，未放宽。**真实 Linux 上 `GLFILE2` 运行分支仍待复测**。
- **LN-002（客户端产品修复）**：成员/管理员在 `WaitReady`/上线前同步并应用初始 `INVITE_LIST`；`Status.Invites` 按当前角色二次过滤；`RefreshNetwork` 不再静默吞邀请同步错误；CLI `invite list` 主动同步刷新。管理员/玩家一次性 CLI 或桌面首屏立即得到完整可见历史。自 v0.2.1 起客户端/CLI 版本 `2.0.1`（本版 `2.0.2` 沿用），桌面 exe 编入修复后的 client。
- **LN-003（测试夹具竞态）**：QA04 重启测试使用 `restartWithClients` 确定性屏障（等所有重连客户端进入重连且旧在线态作废后才启动新服务端），并加强重启前快照与重启后 `Revision` 严格递增断言；产品数据面未改。Windows 修复后 `-count=50`=50/50、`-count=200`=200/200 PASS；Linux 上仍须按本版任务书 A5 实跑。

### 1.1 版本标识（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.2 标识 |
|---|---|
| `gamelink-server` | `gamelink-server 0.2.2 (protocol v2)`；`defaultVersion="0.2.2"`，`-ldflags "-X main.version=..."` 覆盖保留；`deploy/Dockerfile` 默认 `ARG VERSION=0.2.2`；CI `docker` 作业 `--build-arg VERSION=0.2.2` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`；`client.ClientVersion="2.0.2"`；`--json version` 报 `version=2.0.2`、`protocol=2`、`alpn=gamelink/2`；HELLO 上报协议 `2`、客户端版本 `2.0.2`；`--help` 首行含 `Game Link（鸽链）v0.2.2 客户端核心命令行（gamelink/2）` |
| `GameLink.exe` | PE `ProductVersion`/`FileVersion=0.2.2`，固定版本 `0.2.2.0`，`ProductName=Game Link（鸽链）`，`FileDescription=Game Link（鸽链）桌面客户端`；`desktop/wails.json` `productVersion=0.2.2`、`desktop/build/windows/info.json` 固定 `0.2.2.0`/`0804`/`0409` 均 `0.2.2`、`desktop/backend.go` `appVersion="0.2.2"`、前端 `package.json`/`package-lock.json` `0.2.2`；经本地 `replace ../` 编入 client 2.0.2 源码；未签名 |
| 协议/数据 | `ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLFILE2`（非 Windows 测试回退）、`GLDPAPI2`（Windows 生产，均未变） |

版本字符串升级不代表协议升级：v0.2.2 与 v0.2.1、v0.2.0 的线路格式、状态/配置校验和、错误码语义与数据格式相同。

## 2. 升级须知（先读）

### 2.1 从 v0.2.0 或 v0.2.1 升级：兼容的保数据补丁升级

**不需要重新初始化、不需要清空数据、不需要轮换证书/建房密钥，也不需要重新分发仍然有效的 `GLI2` 邀请码。** 建议先备份，然后把服务端与**所有**客户端一起升级到 0.2.2 / CLI 2.0.2，保持版本一致：

- **Docker**：按 [`deploy-docker.md`](deploy-docker.md) 第 10.3 节，备份 `deploy/data` → `docker compose build`（默认 `VERSION=0.2.2`）→ `docker run --rm gamelink-server:local version` 核对 `gamelink-server 0.2.2 (protocol v2)` → `docker compose stop`（优雅停机）→ `up -d` 保留原卷、原 `server.json`、原证书/私钥与原 `state.json`。**不要**执行 `down -v` 或删除数据卷、不要重新 `init`；首次启动仍只监听 **8443/udp**，既有加固模板（非 root `65532`、只读根、host 网络、无任何 capability）未变。从 v0.2.0 直接跨到 v0.2.2 时，数据格式同为 v2，但**该真实升级路径属于未实跑项**，见 §4 与任务书 B4。
- **systemd（原生二进制）**：按 [`deploy-systemd.md`](deploy-systemd.md) 第 10.3 节，备份 `/etc/gamelink` 与 `/var/lib/gamelink/state.json` → 停服务 → 备份并替换 `/usr/local/bin/gamelink-server` 为 0.2.2（`gamelink-server version` 核对）→ 启动。保留 `version: 2` 的配置、证书/私钥与原 `state.json`；沿用原证书则客户端固定指纹不变，网络/角色/隧道/邀请/封禁延续。默认仍 **443/udp** + `CAP_NET_BIND_SERVICE`。从 v0.2.0 跨到 v0.2.2 的真实路径同样属于未实跑项，见任务书 C-upgrade。
- **Windows 桌面客户端**：退出旧客户端，备份并替换为 v0.2.2 的 `GameLink.exe`（核对 §3 候选大小/SHA-256/PE，最终以随附 `SHA256SUMS` 为准）；**保留原数据目录**（`%APPDATA%\GameLink` 或你的 `GAMELINK_DATA_DIR`）。`config.json`/`state.json`（v2）与 `secrets.dat`（`GLDPAPI2`）格式未变，重启后恢复服务器、固定指纹、网络与当前邀请码；「关于」应显示 `0.2.2`、`gamelink/2`。v0.2.1 引入的邀请历史首屏/重启完整性（LN-002）继续有效。
- **CLI/客户端核心**：替换为用当前源码构建的 `gamelink-client` 2.0.2（`--version` 核对 `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`）；数据目录不变，`invite list` 行为与 2.0.1 相同（立即完整可见历史）。`invite list` 的 Linux 真实一次性进程回归见任务书 A4.4/A4.6。

**回滚**：保留旧二进制/镜像（v0.2.1 或 v0.2.0）与升级前备份即可回退（数据格式同为 v2）；若升级后写入的新状态旧版本无法解释，应同时恢复升级前 `state_file`/数据目录备份。不要长期混用旧版客户端/服务端；遇到问题先统一版本再定位。

### 2.2 从 v0.1.x 升级：仍不兼容，全新初始化

该边界自 v0.2.0 起、v0.2.1 与 v0.2.2 沿用：旧 `GLI1` 邀请码、v1 `server.json`/`state_file`、客户端 v1 `config.json` 与旧密钥密文均被拒绝且不迁移。必须备份并归档旧数据 → 用 v0.2.2 **全新 `gamelink-server init`**（Docker 必须 `--listen 0.0.0.0:8443`；systemd `--listen 0.0.0.0:443` 与原生 v2 路径）→ 空状态启动 → 客户端清空旧数据目录并用 v0.2.2 exe 重新添加服务器/固定新指纹/重建网络 → 重新分发 `GLI2` 邀请码。完整步骤见 [README「从 v0.1.x 升级」](../README.md#从-v01x-升级到-v022不兼容全新初始化)、[`deploy-docker.md`](deploy-docker.md) 第 10.4 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.4 节；原兼容性矩阵与旧产物记录见历史 [`release-v0.2.0.md`](release-v0.2.0.md)、[`release-v0.2.1.md`](release-v0.2.1.md) 第 2 节。旧 exe/源码归档哈希仅作历史，**不要**拿旧哈希校验 v0.2.2 产物。

## 3. 产物、校验值与获取方式

> 仓库与源码归档不随附预编译的 `gamelink-server`/`gamelink-client`；`GameLink.exe` 作为 Release 附件单独上传（被 `.gitignore` 忽略，不提交进 git）。**最终校验值以随附 `SHA256SUMS` 与实际交付文件为准**；v0.2.2 源码归档哈希只写在随附 `SHA256SUMS`，不内嵌在会被打进同一归档的文档中。**v0.2.0 兼容输入归档不属于 v0.2.2 发布附件，也不进入 v0.2.2 发布校验清单。**

| 产物 | 位置 / 构建方式 | 校验信息 |
|---|---|---|
| `GameLink.exe`（Windows x64 单文件，未签名） | 发布附件；仓库构建输出 `dist/GameLink.exe`（= `desktop/build/bin/GameLink.exe`），由 `pwsh -NoProfile -File desktop/scripts/build.ps1` 重建（`t3/desktop-v022`，版本元数据 `0.2.2`，经本地 `replace ../` 编入 client 2.0.2） | **v0.2.2 发布候选（`t3` 实测、`t4` 与 `t6` 只读复核）**：**15,794,176 字节 / 约 15.06 MB**；SHA-256 **`c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`**；mtime **2026-12-25 11:39:37 +08:00**；PE `FileVersion`/`ProductVersion=0.2.2`（固定 `0.2.2.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`OriginalFilename=GameLink.exe`；未签名（`NotSigned`）。`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 同哈希、同大小、同 mtime；独立 QA 与 `t6` 只读复核一致（未重建/未启动 exe；`t6` 另核对 `go version -m` 为 Go 1.27.5、经本地 `replace ../` 编入根模块，exe 内嵌前端版本提示与 `desktop/scripts/check.ps1` 重建产物一致）；最终以随附 `SHA256SUMS` 为准。若维护者之后重建得到不同哈希，以新实际产物与随附 `SHA256SUMS` 为准，并同步更新文档 |
| 历史 `GameLink.exe`（v0.2.1） | 仅历史归档记录 | 15,794,176 字节 / SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434` / PE `0.2.1`（固定 `0.2.1.0`）。**字节数与 v0.2.2 相同但哈希不同，不是 v0.2.2 的校验值**，不要混用 |
| 历史 `GameLink.exe`（v0.2.0） | 仅历史归档记录 | 15,782,400 字节 / SHA-256 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2` / PE `0.2.0`（固定 `0.2.0.0`）。不是 v0.2.2 校验值 |
| v0.2.2 源码归档 `game-link-v0.2.2-source.tar.gz` / `.zip` | captain 已在最终发布提交上 `git archive` 生成并冻结；顶层 `game-link-0.2.2/`，仅含 258 个受控文件，不含 `.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、构建产物/缓存、真实配置/证书/密钥/状态/日志 | SHA-256 **见随附 `dist/SHA256SUMS`**（不内嵌自引用哈希）；Linux 测试方按 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) 第 2 节校验。`dist/` 还含 `SHA256SUMS`、`RETEST-HANDOFF-v0.2.2.md` 与 `compat/`（v0.2.0 兼容测试输入与 `COMPAT-SHA256SUMS`）；旧 v0.2.1 归档已清理 |
| **兼容升级测试输入** `game-link-v0.2.0-source.tar.gz` | **仅随复测包附带、由不可变 `v0.2.0` 标签生成的 v0.2.0 源码归档**（计划放在 `dist/compat/`，实际文件名/位置以交接说明为准）；**只用于任务书 B4（Docker）与 C-upgrade（systemd）构建旧版 v0.2.0 镜像/二进制**，用来生成真实的 v0.2.0 数据后补测保数据升级 | **不是 v0.2.2 发布附件，不混入 v0.2.2 的 `SHA256SUMS`/发布校验清单**；其校验值以随附 `COMPAT-SHA256SUMS`（与交接说明）为准。若缺失或校验失败，B4/C-upgrade 标 `BLOCKED`/`NOT RUN（兼容输入缺失）`，不得用伪造的旧版替代，也不得把该项写成通过 |
| `gamelink-server`（从源码构建） | `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.2" -o bin/gamelink-server ./cmd/gamelink-server`；容器 `docker build --build-arg VERSION=0.2.2 -f deploy/Dockerfile -t gamelink-server:local .`（Dockerfile 默认即 `0.2.2`） | 默认 `version` → `gamelink-server 0.2.2 (protocol v2)`；`-X main.version` 覆盖保留（`t2` 实测 `9.9.9` 生效） |
| `gamelink-client`（客户端核心/测试 CLI，从源码构建） | `go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client` | `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`；`--json version` 的 `version=2.0.2`、`protocol=2`、`alpn=gamelink/2` |
| 独立 QA 报告 | [`tests/QA-REPORT.md`](../tests/QA-REPORT.md)（§10 为 v0.2.2 复验；§0–§9 为 v0.2.1/v0.2.0 历史原文；v0.2.1 全文归档 [`tests/QA-REPORT-v0.2.1.md`](../tests/QA-REPORT-v0.2.1.md)，更早 [`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)、[`tests/QA-REPORT-v0.1.1.md`](../tests/QA-REPORT-v0.1.1.md)） | 结论 **PASS（Windows 本机可执行范围）**；未实跑边界见 §4 与 QA 报告 §10.4 |

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# v0.2.2 发布候选值：c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b
(Get-Item .\dist\GameLink.exe).Length
# v0.2.2 发布候选值：15794176
```

```powershell
# 仅用于核对随复测包附带的 v0.2.0 兼容测试输入（不是 v0.2.2 发布校验）：
# Get-FileHash .\dist\compat\game-link-v0.2.0-source.tar.gz -Algorithm SHA256
# 与随附 COMPAT-SHA256SUMS 对照；具体文件名/位置以实际交接为准。
```

```bash
sha256sum GameLink.exe     # 以 Release 随附 SHA256SUMS 为准
```

自行从源码重建的 exe 未必逐字节可复现；以随附 `SHA256SUMS` 为准。exe 未做代码签名，首次运行可能触发 Windows SmartScreen；本文不承诺无警告，也不绕过 SmartScreen。

## 4. 验证结果与未实跑边界（如实披露）

**已在 Windows 开发机实际执行并通过的证据**（完整命令/耗时/日志见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §10 与 [`release.md`](release.md) §3；全部使用合成证书/密钥/指纹/回环地址）：

- **独立 QA（`t4/qa-verify-022`，PASS，Windows 本机可执行范围）**：未发现新的产品实现缺陷，未发现阻断/高/中等级缺陷。**LN-R021-01 为纯测试同步修复**：非测试 Go 源码 diff 只有版本字符串/注释/帮助横幅（`client/client.go` 注释 + `ClientVersion 2.0.2`、`cmd/gamelink-client/main.go` 注释 + 帮助横幅 `v0.2.2`、`cmd/gamelink-server/main.go` 注释 + `defaultVersion 0.2.2`、`desktop/backend.go` `appVersion 0.2.2`、`desktop/live_backend.go` 注释）；无函数/控制流/锁/权限/协议/secret store 变更。
- **LN-R021-01 定向压力（Windows 非 `-race`）**：`TestServerRestartAndClientRestartRecovery` `-count=100` → **100 PASS / 0 FAIL**（`ok …/client 29.517s`）；client 全包 `-count=5 -shuffle=on` → **130 PASS / 0 FAIL / 0 SKIP**（26 顶层×5）；同步审计涉及的 `TestInviteAndRoleLifecycle`、`TestTrayToggleSemantics`、`TestTunnelLockQuotaRetained` 各 `-count=50` → **150 PASS / 0 FAIL**。**真实 `-race` 尝试**：本机 `CGO_ENABLED=0`、无 gcc/cc/clang，`go test -race …` exit 2 `go: -race requires cgo`。**负向对照（仅临时副本）**：删去新增等待后非 `-race` 也 100/100 通过，说明本机非 race 环境无法复现原竞态；因此上述结果证明测试稳定与等待条件正确，但**不等于真实 `-race` 已通过**。
- **版本/部署断言与发布候选只读核对**：server `gamelink-server 0.2.2 (protocol v2)`、client/CLI `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)` 与 `--json version` 实测精确；desktop `0.2.2`/固定 `0.2.2.0`、Dockerfile 与 CI `VERSION=0.2.2`、wails/info/package/lock `0.2.2`、`defaultVersion=0.2.2`、`ClientVersion=2.0.2` 一致；QA10 `version_metadata_v022` PASS；协议常量仍 `gamelink/2`；`GLFILE2`/`GLDPAPI2` 断言未放宽（`TestQA09_SecretStoreMagicSync` PASS、Windows 运行期 DPAPI 严格断言 PASS）。`dist/GameLink.exe` 15,794,176 字节 / SHA-256 `c321aa3e…2e71b` / PE `0.2.2`/`0.2.2.0`，与 `desktop/build/bin/GameLink.exe` 同哈希；QA 与 `t6` 只读核对一致、未启动 exe（`t6` 另核对 PE `FileVersion`/`ProductVersion=0.2.2`、原始 `0.2.2.0`、`NotSigned`、同 mtime `2026-12-25 11:39:37 +08:00`）。
- **回归矩阵**：根 `scripts/check.ps1` exit 0（墙钟 91.2s；gofmt/vet/test/build）；`tests/ -count=2 -shuffle=on -v` → **72 PASS / 0 FAIL / 0 SKIP**（36 顶层×2，seed `1798170701351905500`，`ok …/tests 127.802s`）；QA04 `-count=100` → **100 PASS / 0 FAIL**；其余 6 个 restart/接管/断线/指纹恢复测试各 `-count=10` → **60 PASS / 0 FAIL**；LN-002 既有回归：tests `-run '^TestQA02_LN002' -count=3` **6 PASS**、client `-run '^TestLN002' -count=10` **50 PASS**、桌面 `TestDesktopIntegrationV2MemberInviteHistoryAtOnline` `-count=5` **5 PASS**；QA09/QA10/SecretStoreMagicSync PASS；无 `.git` 的 255 文件受控源码副本完整 `tests` → **35 PASS + 1 SKIP / 0 FAIL**（仅防递归的 `TestQA09_SourceCopyWithoutGit`）；Linux 交叉 `build`/`vet`/9 个包 `test -c` 全部 exit 0（仅编译，ELF，`go list ./client` 确认 Linux 用 `secret_other.go`/`fingerprint_other.go`）。
- **桌面端（`t3/desktop-v022`）**：桌面元数据/版本字面量升至 `0.2.2`，经本地 `replace ../` 编入 client 2.0.2（`ClientVersion=2.0.2`）重建 `dist/GameLink.exe`；`desktop/scripts/check.ps1` exit 0（墙钟 14.1s：`tsc --noEmit`、vitest 7 文件 **67/67**、vite 生产构建、Go gofmt/vet/test）；桌面无缓存 `go test ./... -count=1 -v` exit 0（`desktop` 9 + `desktop/shell` 13 = **22 顶层 PASS / 0 FAIL**，含 3 个真实 server/client 集成测试；`TestLiveBackendRealCoreBasics` 断言 `Boot.About.Version=="0.2.2"` PASS）。`desktop/README.md` 已由 gui-dev 更新（含新哈希/PE/边界）；`t5` 未改该文件。
- **文档（`t5/docs-v022`）**：README、SECURITY、architecture、development、security、faq、deploy-docker、deploy-systemd 更新为 v0.2.2 / 2.0.2；v0.2.0/v0.2.1 发布/验收/复测文档顶部加历史注记并保留原文；新增本文、[`release.md`](release.md)（v0.2.2 发布清单）与 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)；文档自检与 QA09/QA10 复跑结果见 [`release.md`](release.md) §4。
- **最终集成（`t6/release-v022`，PASS，Windows 可执行范围）**：最终快照复跑根 `scripts/check.ps1` exit 0（墙钟 73.6s）、`tests -count=2 -shuffle=on` 72 PASS/0 FAIL/0 SKIP（seed `1798173443153536000`，149.484s）、client restart `-count=100` 100 PASS/0 FAIL、client 全包 `-count=5 -shuffle=on` 130 PASS/0 FAIL、同步审计 3 测试各 50 轮 150 PASS/0 FAIL、QA04 `-count=100` 100 PASS/0 FAIL、LN-002 tests 6/client 50/桌面 5、`desktop/scripts/check.ps1` exit 0（墙钟 22.1s，vitest 67/67）、桌面无缓存 Go 22 PASS/0 FAIL、Linux 交叉 `build`/`vet`/10 包 `test -c` 仅编译 exit 0、无 `.git` 258 文件副本完整 `tests` 35 PASS + 1 SKIP/0 FAIL、最终文档后文档自检/QA09/QA10 通过；exe 只读复核一致（未重建/未启动）；`dist/` 旧 v0.2.1 文件已清理，仅保留 `GameLink.exe` 候选；未 tag/未推送/未生成归档或新版 `SHA256SUMS`。完整差异审查、证据、边界与冻结交接见 [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md) 与 [`release.md`](release.md) §4.3。

**未在真实环境执行、不得写成已通过的边界**：

1. **真实 Linux 多轮 `-race`（最高优先，LN-R021-01 最终关闭依据）**：至少连续 3 轮（建议 5 轮）`CGO_ENABLED=1 go test -race -count=1 ./...` 全部 exit 0、0 DATA RACE；`client -race -count=20`（建议更高）定向 `TestServerRestartAndClientRestartRecovery` 与相关同步测试；`-race` 下的 `tests`/QA04。Windows 本机 `CGO_ENABLED=0` 无 gcc，`-race` 根本未运行；负向对照在非 `-race` 下无法触发原竞态。**必须由外部 Linux 测试机按 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) 阶段 A3 执行后判定，报告交回前不得写成 `-race` 已通过。**
2. **真实 Linux 上的 `GLFILE2`/`file-test-fallback` 运行分支与全量测试**：`secrets.json` 0600 权限、`GLFILE2` 魔数断言/日志、Linux 全量 `tests`、Unix 属主保留测试（`server/init_owner_unix_test.go`，root 与普通用户）、Linux 上 QA04 压力多轮——**NOT RUN**；本机仅静态核对 + 交叉编译。由任务书阶段 A2/A3/A5 覆盖。
3. **真实 Linux Docker 8443/udp（v0.2.2）**：`docker build`/镜像版本、compose 以非 root `65532` + host 网络 + 只读根 + 无 capability 运行、`init --listen 0.0.0.0:8443`、`healthy`、`ss -lunp` 仅 UDP 8443、`state_file` v2 落盘/重启恢复、CLI 握手/建房/角色/邀请冒烟、Docker 上 LN-002 一次性 CLI。本机无 Docker CLI（QA10 记录 `DOCKER-UNAVAILABLE`），仅静态审查通过。由任务书阶段 B1–B3 覆盖。
4. **真实 Linux systemd 443/udp（v0.2.2）**：非 root `gamelink` + `CAP_NET_BIND_SERVICE` 绑定、`ProtectSystem=strict`/`StateDirectory`/`ReadWritePaths`、`healthcheck`、SIGTERM 优雅停机/重启恢复、CLI 冒烟。本机无 systemd；由任务书阶段 C1–C3 覆盖。
5. **v0.2.0→v0.2.2 保数据升级（以及 v0.2.1→v0.2.2 实机路径）**：使用随复测包附带的 `game-link-v0.2.0-source.tar.gz`（由不可变 `v0.2.0` 标签生成）构建真实 v0.2.0 旧镜像/二进制，完成 `init` 并创建网络/成员/角色/邀请/隧道后，保留卷/配置/证书/私钥/`state.json` 替换为 v0.2.2（不重新 `init`），核对版本 `0.2.2`、只监听预期端口、原网络/成员/角色/邀请仍有效、旧有效邀请码仍可导入、状态仍为 v2、无数据丢失。**NOT RUN**；这是本版新增的必测补测项（任务书 B4 与 C-upgrade）。协议/数据格式未变只是代码审计结论，不等于升级路径已验证。
6. **真实 Windows 桌面交互（v0.2.2 exe）**：`t3` 重建、`t4` 只读核对哈希/PE/构建信息，均**未启动 release exe**；未做 WebView2 窗口渲染/交互、通知区图标/真实鼠标点击/右键动态菜单/置灰、关闭询问弹窗（默认焦点/Esc/记住选择）、最小化到托盘、OS 关机/注销、任务栏最小化差异、SmartScreen/签名/杀软。由任务书阶段 W 与 `desktop/README.md` 第 7 节人工复核。
7. **真实硬件设备指纹与 DPAPI 跨环境**：`MachineGuid`+SMBIOS UUID/卷序列号真实读取、换主板/重装后哈希变化、跨用户/跨机器密文不可解；自动化只用合成指纹，Windows 临时目录真实 DPAPI 已验证但不代表真实硬件变化。
8. **公网/WAN、跨 NAT、真实多台设备、丢包/路径 MTU**：自动化端到端均在回环完成；任务书阶段 D 为条件项，无第二台外网主机/不可控防火墙时如实 `NOT RUN`。
9. **GitHub Actions 实际运行、`wails build` 可复现性、代码签名、第三方依赖/供应链审计**：工作流仅本地 YAML/静态检查；重建 exe 未必逐字节复现；exe 未签名；不做供应链审计。
10. **发布冻结动作（captain）**：已完成本地冻结——annotated `v0.2.2` 标签、`game-link-v0.2.2-source.tar.gz`/`.zip`、新版 `dist/SHA256SUMS`、`RETEST-HANDOFF-v0.2.2.md`、`dist/compat/` v0.2.0 兼容输入与 `COMPAT-SHA256SUMS` 均已生成；归档自身哈希只写入校验文件/交接说明。仓库未配置远端，推送与 GitHub Release 上传由维护者执行。

## 5. 发布后人工复核与外部复测

- **Linux 聚焦复测（必须）**：按 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) 执行：A1 版本/构建/gofmt/vet；A2 无 `.git` 归档 `go test ./...` 与 `tests -count=2 -shuffle=on`；A3 **多轮 `-race`（至少 3 轮、建议 5 轮）** + `client -race -count=20` 定向 restart 测试 + Unix 属主；A4.4/A4.6 管理员/玩家一次性 CLI `invite list`（LN-002）；A5 QA04 `-count=20/50/200` 与 `tests`；B Docker 8443 v0.2.2 冒烟 + **B4 v0.2.0→v0.2.2 保数据升级**；C systemd 443 冒烟 + **C-upgrade v0.2.0→v0.2.2 保数据升级**；D 外部可达性与 W Windows 人工为条件项，不具备条件如实 `NOT RUN`。报告须逐项给出 `PASS/FAIL/BLOCKED/NOT RUN` 与脱敏证据。
- **Windows 人工复核**：见 [README「Windows 人工复核清单」](../README.md#windows-单-exe-使用流程) 与任务书阶段 W；重点核对「关于」显示 `0.2.2`、`gamelink/2`、exe SHA-256/PE 与随附 `SHA256SUMS` 一致，以及 LN-002 邀请记录首屏/重启完整性仍正常。

## 6. 已知限制（摘要，完整见安全文档与 FAQ）

- 服务端可见明文中继内容（两段 TLS 1.3，不是端到端加密/VPN）；设备指纹是客户端自算哈希，可伪造/复制，不是硬件认证或匿名化；被移出后同指纹无法在本网络重新加入，但换新设备+有效邀请码可作为访客加入。
- 单房主主体、无 2FA/多房主/加入审批/按成员或服务的 ACL；邀请码是持有即凭证但加入仅访客；过期不撤销既有成员；网络内所有已绑定成员都可访问非自有在线隧道。管理员不是第二房主，不能管理管理员/房主。
- 指纹变化/重装/换硬件会使旧本地身份作废（需新码）；纯内存模式（`--no-state`）重启丢失全部网络/角色/邀请/封禁；`state_file` 或客户端 `secrets.dat` 丢失不可从服务端/对方恢复。`state_file` 含成员资料与哈希元数据，须 0600 并加密备份。
- UDP 分片丢一片整条丢弃；仅 IPv4 回环映射；图形客户端仅 Windows 且未签名；Docker 默认 8443/udp、systemd 默认 443/udp；v0.2.x（当前 v0.2.2）与 v0.1.x 不兼容、不迁移。
- 桌面日志仅内存（≤500 条，重启清空）；浏览器 `npm run dev`/vitest 的 TS Mock 仅用于界面预览/测试，不代表真实核心；生产 exe 已裁剪 Mock 与演示数据。非 Windows 的 `secrets.json`（`GLFILE2`）与合成指纹仅为测试回退，不提供生产安全语义。

## 7. 相关文档

- [`README.md`](../README.md)：总览、功能、角色权限矩阵、从 v0.1.x 全新初始化与 v0.2.0/v0.2.1→v0.2.2 升级提示、Windows 人工复核清单、安全提示、已知限制与验证边界
- [`release.md`](release.md)：v0.2.2 完整发布清单（交付物、校验值位置、构建/使用命令、已执行证据、未实跑边界、发布检查表；t6 已回填最终证据，captain 已完成本地冻结）
- [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)：v0.2.2 最终集成验收报告（PASS/Windows 可执行范围；差异审查、LN-R021-01、版本/产物核对、质量门与回归证据、`dist/` 清理、未实跑边界与 captain 冻结交接清单）
- [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)：Linux 多轮 `-race`、Docker/systemd 8443/443 冒烟与 v0.2.0→v0.2.2 保数据升级复测任务书（安全规则/交付校验/验收/报告格式自包含）
- [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §10：v0.2.2 独立 QA 复验；[`tests/QA-REPORT-v0.2.1.md`](../tests/QA-REPORT-v0.2.1.md)：v0.2.1 QA 原文归档；[`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)：v0.2.0 QA 原文归档
- [`protocol.md`](protocol.md) / [`protocol-v2-notes.md`](protocol-v2-notes.md) / [`client-v2-api.md`](client-v2-api.md)：协议契约（未变）、实现速查、客户端 API（client-dev 维护）
- [`architecture.md`](architecture.md) / [`security.md`](security.md) / [`faq.md`](faq.md)：架构与状态语义、威胁模型与指纹/邀请/拉黑边界、常见问题（含 A7 v0.2.2 变更）
- [`deploy-docker.md`](deploy-docker.md) / [`deploy-systemd.md`](deploy-systemd.md)：部署、持久化备份、轮换与升级（第 10.3 节 v0.2.0/v0.2.1→v0.2.2；第 10.4 节 v0.1.x 全新初始化）
- 历史基线：[`release-v0.2.1.md`](release-v0.2.1.md)、[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)、[`release-v0.2.0.md`](release-v0.2.0.md)、[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)（均仅作历史记录，版本/哈希/结论不适用于 v0.2.2）

---

*本文档已按 v0.2.2 冻结后状态更新：测试修复、版本升级、桌面重建、独立 QA、文档更新、最终集成与本地发布冻结（标签、源码归档、新版 `SHA256SUMS`、交接说明、兼容输入）均已完成；真实 Linux 多轮 `-race`、Docker/systemd 0.2.2 实机、v0.2.0→v0.2.2 保数据升级与真实 Windows 桌面人工复核仍待外部完成；最终校验值以随附 `SHA256SUMS`/`COMPAT-SHA256SUMS` 与实际交付文件为准。仓库未配置远端，推送/Release 由维护者执行。*
