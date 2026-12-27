# Game Link（鸽链）v0.2.6 外部 Linux 复测任务书（LN-R025-01/02/03 定向复验与关闭判定、LN-R024-01/LN-R023-01 正式关闭、多轮完整 `-race`、完整交付资产核对、Docker 0.2.5→0.2.6 与 systemd 0.2.6 抽检；含 Windows 真实 Wintun/双机/UAC/防火墙人工清单）

> **交付对象**：能够登录/操作一台（或两台）Linux 测试机的测试 Agent 或工程师；以及可访问两台真实 Windows 主机/可交互 Windows 桌面会话的复核人员。本任务书自包含，不需要阅读先前对话或任何仓库外文件；交付资产、校验方法、命令、验收标准与报告格式均在本文。
>
> **被测版本**：Game Link（鸽链）**`v0.2.6`**（**稳定性与测试可靠性补丁**：CI 桌面集成测试绝对临时路径 CI-01、client 测试端口分配器 LN-R025-01、失败错误帧交付加固 LN-R025-02、高负载 VLAN 重连数据面就绪顺序 LN-R025-03、CLI VLAN 文档更正 LN-R025-04、完整交付资产与 Docker 复测建议 LN-R025-05/06；协议 **`gamelink/2`**；服务端 `0.2.6`、客户端核心/CLI `2.0.6`、桌面 `0.2.6`；配置与状态 `version: 2`；官方扩展 `virtual-lan 1.0.0` **保持不变、不重发**）。
>
> **任务书日期**：2026-12-27（Asia/Shanghai）。**报告交付**：`retest-report-v0.2.6.md`（或等价命名，放在被测源码副本之外/独立提交）。
>
> **任务书依据**：[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14（v0.2.6 独立 QA 本机/WSL2 范围）、[`release-v0.2.6.md`](release-v0.2.6.md)、[`release.md`](release.md)、[`client-v2-api.md`](client-v2-api.md) §21、[`virtual-lan.md`](virtual-lan.md)、[`extensions.md`](extensions.md)，以及仓库外交付的 v0.2.5 外部复测报告 `retest-report-v0.2.5.md` 摘要。技术契约由仓库维护；本任务书只负责复测步骤、验收口径与报告格式，**不修改被测源码/测试/部署**。

> **为什么要做 v0.2.6 外部复测（如实基线）**：v0.2.5 外部 Linux 复测的 **A1/A2/A4/A5/C 为系统级 PASS**（含 A5 QA06 `-count=200/300`、QA04 `-count=300/500` 0 冲突、C systemd 实机、真实 v0.2.0 互通），但 **A3.1 完整 `-race` 8 轮中 5 PASS / 3 FAIL**，暴露三个缺陷并均在 v0.2.6 修复：**LN-R025-01**（第 2 轮 `TestMultiOwnerTCPAndUDP` 临时端口复用导致 `PORT_CONFLICT`）、**LN-R025-02**（高负载下权威失败帧未送达，QA02 期望 `INVITE_INVALID` 实得 `UNAUTHORIZED`、QA03 期望 `DEVICE_BANNED` 实得 `UNAUTHORIZED`）、**LN-R025-03**（第 8 轮 4 vCPU 高负载下 `TestVLANPersistenceServerRestartAndMemberReconnect` 重连后数据面 8s 超时）。**B Docker 因外部测试机出口无法访问 `gcr.io`/`proxy.golang.org` 而 BLOCKED；D/W 为 NOT RUN。LN-R024-01 与 LN-R023-01 因 A3.1 未全绿而未正式关闭。** v0.2.6 修复的证据目前只来自 Windows 开发机与本机 WSL2 Linux（同一主机虚拟化，QA 报告 §14）；**v0.2.6 自身的完整多轮 `-race`、定向压力与 Docker/systemd 0.2.6 实机均尚未由外部独立主机执行**。请逐项记录 **PASS / FAIL / NOT RUN / BLOCKED** 与可复核证据；**不得预填结论，不得因某一项无法执行而把整体写成通过**。

---

## 0. 范围、安全规则与已知基线

### 0.1 本版范围、缺陷状态与继承项

| 编号/范围 | v0.2.6 状态与外部复测关注点 | 关闭/判定依据 |
|---|---|---|
| **LN-R025-01**（client 测试端口复用，仅测试代码） | 已修：`client/testports_test.go` 的 `clientTestPorts` 按顶层测试作用域隔离、TCP/UDP 统一已用集合、候选仅 `[20000,29999]`、真实 bind 探测跳过忙/wildcard、`Cleanup` 引用归零释放、耗尽 1024 次明确失败、不长期占位；`freePort` 全部 30 TCP + 10 UDP 调用点与 `newTestServerWithOptions` 测试服务端 UDP 监听端口均走该分配器；新增 7 个 `TestClientPortAllocator*`；未弱化断言。**产品运行时未改** | 外部 `-race` 下 A3.2 全绿（`TestClientPortAllocator* -count=5`、`TestMultiOwnerTCPAndUDP -count=100` 100/100、0 `PORT_CONFLICT`、0 DATA RACE）+ A3.1 全部轮次清洁 + A5 QA04 300/500 0 `PORT_CONFLICT` → 可写 **closed** |
| **LN-R025-02**（失败错误帧交付加固；服务端运行时 + 客户端分类兜底 + 测试夹具） | 已修：服务端 `server/conn.go` 等失败响应帧写出后保持连接等待对端确认（生产 client 读完 `APIError` 即 `closeQuietly`）或 `DefaultFailCloseGrace=1s`（`Options.FailCloseGrace` 可调、`Shutdown`/srv 上下文可唤醒），期间 QUIC 重传；关闭 reason 追加 `; code=<API错误码>`（不改关闭码/原消息/帧内错误码）；事件关闭仍 `FlushDelay=75ms` 且无后缀。客户端 `client/failframe.go` 仅在无 APIError 帧时解析最后一个 `; code=`（1..64 位 `[A-Z0-9_]`）并按同一 API 错误码分类（`RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 非终态；有帧优先；旧服务端/非法后缀旧回退）。共享 QA/client 夹具恢复生产默认 `FlushDelay=75ms`/`FailCloseGrace=1s`（不再 5ms）；新增 `server/failframe_test.go`、`client/failframe_test.go`、`tests/qa_v026_failframe_test.go`（6 个 `TestQA14_V026_*`）。**协议/错误码取值/关闭码未改；`docs/protocol.md` §4.5/§8.2 仅补充 reason 兜底说明** | 外部 `-race` 下 A3.3 全绿：QA02/QA03 client 各 50 轮合计 100 PASS/0 FAIL/0 DATA RACE；QA14 `-count=10` 60 PASS/0 race；原始协议失败帧码与真实 client 分类均权威正确（`INVITE_INVALID`、`DEVICE_BANNED` 等不再退化为通用 `UNAUTHORIZED`）；既有 fail-close 用例、server/client 新回归与 A3.1 全轮清洁 → **closed** |
| **LN-R025-03**（高负载 VLAN 重连数据面超时；客户端运行时 + 测试同步） | 已修：`client/vlan_state.go` 新增 `armVLANDataPlane`，在同一 `m.mu` 临界区内完成“发布活动租约代次 + `relay.setVLANLease` 武装收发”，`refreshVLANRelay` 统一走它；`setVLANLease` 返回是否生效（relay 已关闭不发布 `Active`）；锁序已审计。测试 `vlan_lifecycle_integration_test.go` 重启后先等 `session.connEpoch` 前进再等 online+Active；`sendVLANPacketUntilDelivered` 仅对正向送达断言按 UDP 语义 200ms 重试（`vlanTestTimeout=8s` **不放大**）；离线负向断言仍单次发送；新增确定性回归 `TestVLANActiveVisibilityNotAheadOfRelayReady`（`beforeRelayArm` 钩子仅包内测试、生产 nil）。公开 API/状态字段/事件语义未改 | 外部 `-race` 下 A3.4 全绿：`TestVLANPersistenceServerRestartAndMemberReconnect -count=100` 100/100、`TestVLANActiveVisibilityNotAheadOfRelayReady -count=20` 20/20、`client -run VLAN -count=2` 全 PASS；含受控 4 核负载复跑仍 0 FAIL/0 DATA RACE/0 panic；A3.1 全轮清洁 → **closed** |
| **LN-R024-01**（v0.2.5 测试同步修复，继承） | 未改产品运行时；`tests/` 同步修复仍在。v0.2.5 外部 A5 A5.1 QA06 `-count=200/300` PASS；因 A3.1 未全绿**尚未正式关闭** | A5.1 QA06 `-count=200` 200 PASS/0 FAIL + A3.5 QA06/QA04 `-race -count=10` 各 10/10 + A3.1 完整多轮全 PASS → **closed** |
| **LN-R023-01**（v0.2.4 `tests/` 端口分配器修复，继承） | 未回退；v0.2.5 外部 A5 A5.2 QA04 `-count=300/500` PASS、0 冲突。因 A3.1 未全绿**尚未正式关闭**；v0.2.6 另将同类分配器移植到 `client/` 测试（LN-R025-01） | A5.2 QA04 `-count=300` 与 `-count=500` 全 PASS、0 `PORT_CONFLICT`/0 `ListenErrors`/0 8s 回显超时 + A3.1 全轮清洁 → **closed** |
| **LN-R023-02**（v0.2.4 记录的低风险产品边界，运行时未改） | Linux 上 `external_port` 落在 OS 临时端口范围时，所有者重连新建的 QUIC wildcard socket 可能抢占请求者回环监听端口（`bind: address already in use`）；Windows 未复现。v0.2.6 未改旧端口映射运行时；夹具（`tests/` 与 `client/`）只取 `[20000,29999]`。若出现 `ListenErrors` 含 `address already in use`、UDP 回显超时或 `PORT_CONFLICT`：保留四端诊断，确认触发端口是否在 OS 临时范围；若在非临时范围按新 P0 缺陷记录；**不要通过加 sleep/放宽超时/弱化断言“消除”** | 观察项；仅在临时端口触发且符合已知描述时记 P2，不外推为运行时已修复 |
| **v0.2.5 功能面（继承，未改）** | 服务端 `gamelink/2` 可选 VLAN 能力、房间/租约/持久化/隔离/限速；客户端核心/CLI VLAN API 与数据面；官方扩展 `virtual-lan 1.0.0`（清单/zip/签名/Release `ext-vlan-v1.0.0` 全部不变）；`GLFILE2`/`GLDPAPI2`、v2 配置/状态、旧端口映射/邀请/角色/锁/配额语义不变。**CLI 2.0.5/2.0.6 实际已有 `vlan` 子命令**（详见 `docs/development.md` §5.2；旧文档“无 VLAN 子命令”的错误表述已更正，归档原文不改） | A4/A5 聚焦回归：VLAN 真实集成、旧映射、旧服务端降级、真实 v0.2.0 互通、`state_file` 兼容 |
| **ImportInvite 既有恢复分支（backlog，不属 v0.2.6 修复范围）** | `client/manager_ops.go:917-944` 既有身份恢复分支值拷贝未写回：同一网络 `StopNetwork` 后再用**同一枚仍有效邀请码** `ImportInvite` 可能等待恢复超时。非 v0.2.6 回归，不影响常规首次加入/`ConnectNetwork`/自动重连；本版未修复（计划后续版本）。若外部观察到，记录为已知 backlog 观察项并附诊断，不要求 v0.2.6 修复；恢复既有身份请用 `network start --network ID`/重连而非重复 `ImportInvite` | P2/观察项（已知、非阻断）；不要误记为 LN-R025-02 失败帧问题 |

### 0.2 安全与执行规则（必须遵守）

1. **只在隔离副本中测试**：把收到的源码归档解包到独立目录（如 `/tmp/gl-retest-v026/game-link-0.2.6`），不要在共享工作区/真实部署目录直接跑测试；**日志、报告、临时状态/证书/密钥全部写到副本之外**（例如 `/tmp/gl-retest-v026/logs`）。不要把 `logs/`、`*.log`、`state.json`、`server.json`、`*.pem`、`*.exe`、`*.zip` 等放进源码副本或提交到任何地方（`TestQA09_RepositoryHygieneAndSecretScan` 会把副本内新增的禁止类型/运行产物判为 FAIL）。
2. **不读取/不打印生产私钥**：`.tools/keys/` 与 GitHub Actions Secret `EXT_VLAN_SIGNING_KEY` 不属测试范围；归档不应包含 `.tools/`、私钥、`.exe`、`.dll`、`.zip`、`.git/`。若发现归档含私钥/真实凭据/本机路径，立即停止并作为 P0 泄露缺陷报告，不要复制或外传。本任务书不写私钥真实路径/内容。
3. **只用合成/占位数据**：测试证书、密钥、邀请码、设备种子由临时目录现场生成或用 `t.TempDir()`；报告中服务器地址/IP 用回环地址、RFC5737 文档地址或占位符；不要粘贴真实服务器地址、真实建房密钥、邀请码、DPAPI 密文、真实证书/私钥、原始设备标识或本机用户名/绝对路径。
4. **不修改被测代码来通过测试**：保持副本只读；临时诊断脚本/日志写在副本外。发现失败保留完整输出、seed、轮次、栈、负载与诊断；不得删除/跳过测试、减少轮次、增加固定 sleep、放宽超时或断言。若需对照，另建第二份副本并在报告注明。
5. **真实 `-race`**：`CGO_ENABLED=1 go test -race ...` 需要 gcc/clang 与 Go 1.27.5；无 C 工具链时如实 `BLOCKED/NOT RUN`，不要用 `CGO_ENABLED=0` 冒充 `-race`。Windows 原生 `-race` 不在本任务书范围（历史基线：Windows 工具链默认 `CGO_ENABLED=0`；真实 race 证据来自 Linux）。
6. **不把本机自动化当外部结果**：QA 报告的 Windows/WSL2 数据仅为开发机基线；本任务书的结果以你实际执行的外部 Linux/Windows 主机为准，逐项记录命令、耗时、exit code、轮次、seed、负载与关键输出。
7. **网络/出口**：A 阶段除 B 的镜像/依赖拉取外不依赖外网；B 阶段如主机出口受限，按 §3 如实记 `BLOCKED`，不要修改 `deploy/` 绕过。

### 0.3 开发机已知基线（仅供参考，不替代外部复测）

来自 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14（Windows 11 本机 + WSL2 Ubuntu 24.04.5 / Linux 6.18 WSL2 / 20 vCPU / Go 1.27.5 linux-amd64 / gcc 13.3，真实 `-race`，WSL 快照无 `.git`）：根 `scripts/check.ps1` exit 0（tests 107.607s）；`desktop/scripts/check.ps1` exit 0（tsc、vitest **8 文件/73 用例**、vite build）；GOTMPDIR 清空模拟下桌面无缓存 `go test ./... -count=1` **28 顶层 PASS/0 FAIL**；Windows `tests -count=2 -shuffle=on` **114 顶层 PASS/0 FAIL**（216.308s）；QA06 `-count=200` 200 PASS（51.903s）；QA04 `-count=300` 300 PASS（121.644s）、`-count=500` 500 PASS（208.836s），0 `PORT_CONFLICT`/0 超时；WSL `tests -race -count=2 -shuffle=on` **112 PASS/0 FAIL/2 设计 SKIP/0 DATA RACE/0 panic**（120.240s）；`server -race` 105 PASS/0 DATA RACE；`client -race`：`MultiOwner -count=100` 100 PASS、`VLAN 重连 -count=100` 常规与 4 核+16 干扰均 100 PASS、`VLANReady -count=20` 20 PASS、`VLAN -count=2` 54 PASS、`TestClientPortAllocator* -count=5` 35 PASS；`tests -race`：QA02/QA03 client 各 50 轮合计 100 PASS、QA14 `-count=10` 60 PASS、fail-close 既有 18 PASS；无 `.git` Windows 副本（379 文件）56 顶层 PASS+1 设计 SKIP；Linux 交叉仅编译 amd64 build/vet+14 个 `test -c`、arm64 build/vet exit 0。产物：exe 16,536,576 B / `b3f507c2…b24e24`；扩展 zip 1,998,714 B / `cdb3…ff2b3`；清单 819 B / `54cdf96a…bfb8a3`。**v0.2.6 的 GitHub Actions 真实运行、外部 Linux、Docker/systemd 0.2.6 实机、真实 Windows 行为均未实跑（NOT RUN）；以下所有阶段仍需在外部主机执行并记录，不要把基线抄成结果。**

---

## 1. 交付物校验与环境准备

### 1.1 完整交付资产清单与核对口径（修复 LN-R025-05/06）

v0.2.5 外部机仅收到 `tar.gz`，导致 `GameLink.exe`、`source.zip`、扩展 zip 三项校验未执行。v0.2.6 复测包应提供下表全部资产；**在源码副本之外的 `$WORK/artifacts/` 存放**：

| 资产 | 交付来源/说明 | 是否必测 | 期望大小 / SHA-256 / 核对方法 |
|---|---|---|---|
| `game-link-v0.2.6-source.tar.gz` | 主程序 GitHub Release `v0.2.6` 资产（或交付方随包提供）；最终提交源码归档，顶层 `game-link-0.2.6/`，不含 `.git`/`.tools`/`node_modules`/`dist`/产物/密钥/日志 | **必测（Linux 主机核心被测对象）** | 随附 `SHA256SUMS` 中该行；`sha256sum -c SHA256SUMS`（只核实际收到行）；解包统计文件数、确认无禁止文件。归档自身哈希只以随附 `SHA256SUMS`/交接说明为准，不内嵌任务书 |
| `game-link-v0.2.6-source.zip` | 主 Release 资产；与 tar.gz 同一最终提交的 zip 源码归档 | 收到即核对（可选/按需；v0.2.6 复测包应附） | `SHA256SUMS` 中该行；`sha256sum -c`。若未收到：记 `NOT RUN（未随包提供）` 并在交付缺口中列出，不得伪称通过 |
| `GameLink.exe` | 主 Release 资产；桌面 `0.2.6`，未签名；Linux 主机不运行它，仅只读核对 | 收到即核对（可选/按需；复测包应附） | **16,536,576 B / SHA-256 `b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`**（PE `0.2.6`/固定 `0.2.6.0`，`ProductName=Game Link（鸽链）`）；以 `SHA256SUMS` 实际行为准。未收到：记 `NOT RUN（未随包提供）` |
| `SHA256SUMS` | 主资产校验清单（三行：exe + 两份源码归档；扩展 zip 不在主清单） | **必测（存在性与实际收到行）** | `sha256sum -c SHA256SUMS`；记录哪些行在本机实际核对、哪些文件未在本机收到。**不得自行忽略校验失败** |
| `RETEST-HANDOFF-v0.2.6.md` | 复测交接说明（最终提交、资产清单、校验值位置、外部步骤指引） | 只读参考 | 实际文件名/内容以交付为准；若与任务书冲突记录并询问交付方 |
| `gamelink-ext-virtual-lan-1.0.0.zip` | **独立 Release `ext-vlan-v1.0.0`** 资产（v0.2.6 **不重发**；与仓库 `dist/extensions/` 候选及 v0.2.5 确定性包相同）；复测包应一并提供副本 | 收到即核对；A1 离线验签/包校验应执行（可选/按需，但复测包应附） | **1,998,714 B / SHA-256 `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`**；用仓库 `extensions/manifest.json` 离线验签 + 包校验（§2 A1.5）。未收到：记 `NOT RUN（未随包提供）` 并说明 A1 离线 zip 子项未能执行 |
| `extensions-manifest.json`（可选副本）或仓库 `extensions/manifest.json` | 独立 Release `ext-vlan-v1.0.0` 的签名清单资产（819 B）或归档内已签名清单；**v0.2.6 未改** | 验签输入 | 文件 **819 B / SHA-256 `54cdf96a3f5bae099d7ef58068fb6006f20a910f3fa5db5afc06ccaef3bfb8a3`**；签名 `fb70f2c5…cca03`；生产公钥 `5badfdb4c935ba3ce9dab8a367248d816db691e796635cad44ef255d1931ddaa`；`version=1.0.0`、`min_client_version/min_server_version=0.2.5`、`asset_name=gamelink-ext-virtual-lan-1.0.0.zip`、`platforms=[windows]` |
| 兼容旧版输入（可选，仅 B4/C-upgrade/A4.4 真实旧版对照） | 若交付方另附由不可变 `v0.2.0`/`v0.2.5` 标签生成的旧源码归档与 `COMPAT-SHA256SUMS`（非 v0.2.6 发布附件、不得混入主清单） | 按条件 | 只用 `COMPAT-SHA256SUMS` 校验；未附带则相关子项记 `NOT RUN（未附带兼容输入）`，**不得用 v0.2.6 二进制伪装旧版或伪造旧数据** |

> **交付缺口处理**：若复测包**只有 `tar.gz`、缺少 `SHA256SUMS` 或不含 `source.zip`/`GameLink.exe`/扩展 zip**：`tar.gz` 仍按本任务书完整测试；缺失资产逐项记 `NOT RUN（未随包提供）`，并在报告“交付缺口/资产核对”中列明通知交付方补发；**不得把未收到的资产写成已核对通过**。若归档/清单仍是 v0.2.5 旧文件、缺 `client/failframe.go`/`client/testports_test.go`/`client/vlan_ready_regression_test.go`/`server/failframe_test.go`/`tests/qa_v026_failframe_test.go` 等 v0.2.6 文件或版本仍为 `0.2.5`/`2.0.5`：记 `BLOCKED（交付未冻结/版本不符）` 并报告交付方（`release-v026`/captain），不要用旧归档代替 v0.2.6。

### 1.2 解包与基线记录

```bash
# 示例：目录均为占位，可替换为受控临时目录；日志/报告务必放在源码副本之外
WORK=/tmp/gl-retest-v026
mkdir -p "$WORK/artifacts" "$WORK/logs" "$WORK/bin"
# 把收到的 tar.gz/zip、GameLink.exe、SHA256SUMS、扩展 zip、交接说明放到 $WORK/artifacts
cd "$WORK/artifacts"
sha256sum -c SHA256SUMS 2>&1 | tee "$WORK/logs/00-sha256sums.log"
# 逐项核对实际收到的资产（未收到的也要在报告中标明）
sha256sum GameLink.exe game-link-v0.2.6-source.zip gamelink-ext-virtual-lan-1.0.0.zip 2>&1 | tee "$WORK/logs/00-assets.log"
ls -l GameLink.exe game-link-v0.2.6-source.* gamelink-ext-virtual-lan-1.0.0.zip 2>&1 | tee -a "$WORK/logs/00-assets.log"
tar -xzf game-link-v0.2.6-source.tar.gz -C "$WORK"
cd "$WORK/game-link-0.2.6"
find . -type f | wc -l
find . \( -name '.git' -o -name '.tools' -o -name 'node_modules' -o -name 'dist' -o -name '*.exe' -o -name '*.dll' -o -name '*.zip' -o -name '*.log' -o -name 'state.json' -o -name '*.pem' -o -name '*.key' \) -print
# 期望：只读解包无上述禁止项（归档不应携带产物/密钥/日志/运行态）；若有，记录清单并按 §0.2 停止泄露项处理
go version                      # 期望 go1.27.5 linux/amd64（或 arm64）
gcc --version | head -1         # -race 需要；无则如实记录
docker --version; docker compose version; systemctl --version | head -1
uname -a; nproc; free -h; df -h "$WORK" | tail -1; uptime; cat /proc/loadavg
```

- 建议先记录环境（发行版/内核/CPU/内存/Go/gcc/Docker/Compose/systemd/是否 root 或普通用户/是否空载/是否云主机或本地 VM）到报告 §2。
- Linux 构建/测试不需要 `.tools`；在副本根目录直接使用 `go`（Go 1.27.5；`GOTOOLCHAIN=local` 或确保不自动升级）。所有命令默认在副本根目录执行；`tee` 日志写到 `$WORK/logs/`（副本外）。
- **负载控制**：A3.1 建议在**负载可控的 4 vCPU 外部 Linux** 上运行（历史 v0.2.3 外部 4 vCPU VMware 已 8/8 全绿；v0.2.5 的 3 次失败是缺陷而非“机器慢”）。运行前关闭其它重进程（其它测试/编译/压测/日志采集），每轮前后记录 `uptime` 与 `cat /proc/loadavg`，并记录是否空载。若主机本身是高负载共享环境：**必须如实注明每轮 load**，但**验收阈值不放宽**（仍须 0 FAIL/0 DATA RACE/0 panic）；失败不得简单归咎于“机器慢”，应保留日志按 P0 记录并复跑整个要求轮次。

---

## 2. 阶段 A：Linux 服务端/核心复测（核心必跑）

> 阶段 A 是核心必跑范围。每项记录 `PASS / FAIL / NOT RUN / BLOCKED`、命令、耗时、exit code、轮次/seed、关键日志摘录。对 v0.2.5 外部已 PASS 的 A1/A2/A4/A5 可聚焦回归，但 **A3.1 完整多轮 `-race` 与 LN-R025-01/02/03 定向压力必须完整执行**。

### A1. 资产核对、构建、版本、离线扩展发布物（不依赖 GitHub 在线）

| 步骤 | 命令（在源码副本根目录；日志写副本外） | 验收标准 |
|---|---|---|
| A1.1 交付资产核对 | 见 §1.2：`sha256sum -c SHA256SUMS`；`sha256sum GameLink.exe game-link-v0.2.6-source.zip gamelink-ext-virtual-lan-1.0.0.zip`；`stat -c '%n %s' …` | `SHA256SUMS` 中实际收到的每一行 OK；`GameLink.exe`（如收到）16,536,576 B/`b3f507c2…b24e24`；zip（如收到）1,998,714 B/`cdb3cd3d…ff2b3`；扩展清单 819 B/`54cdf96a…bfb8a3`；未收到的资产逐项 `NOT RUN（未随包提供）` 并列入交付缺口；任何已收到文件 FAIL → 停止并报告 `BLOCKED`/缺陷 |
| A1.2 格式/vet/build | `gofmt -l . \| tee "$WORK/logs/a1-gofmt.log"`（期望无输出）；`go vet ./... 2>&1 \| tee "$WORK/logs/a1-vet.log"`；`CGO_ENABLED=0 go build ./... 2>&1 \| tee "$WORK/logs/a1-build.log"` | gofmt 无差异；vet/build exit 0 |
| A1.3 服务端/CLI 版本与 VLAN 帮助 | `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$WORK/bin/gamelink-server" ./cmd/gamelink-server`；`CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$WORK/bin/gamelink-client" ./cmd/gamelink-client`；`"$WORK/bin/gamelink-server" version`；`"$WORK/bin/gamelink-client" version`；`"$WORK/bin/gamelink-client" --version`；`"$WORK/bin/gamelink-client" --help > "$WORK/logs/a1-cli-help.txt"; grep -n 'v0.2.6\|虚拟局域网 VLAN 扩展\|vlan ' "$WORK/logs/a1-cli-help.txt"` | `gamelink-server 0.2.6 (protocol v2)`；`gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)`；`--json version` 报 `version=2.0.6`、`protocol=2`、`alpn=gamelink/2`、`capabilities=["vlan"]`；帮助 banner 含 `v0.2.6` 且列出 `vlan capabilities/status/.../listen`（LN-R025-04 核对） |
| A1.4 部署/版本静态审查 | `go test ./tests -run '^TestQA10_DeployStaticReview$' -count=1 -v 2>&1 \| tee "$WORK/logs/a1-qa10.log"` | PASS；子测试 `version_metadata_v026`、`dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2` 全 PASS；`ARG VERSION=0.2.6`/`--build-arg VERSION=0.2.6`；无 `docker` 时 `docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`（设计行为；Docker 实机见阶段 B） |
| A1.5 扩展清单离线验签与生产公钥 | `go test ./pkg/extmanifest/... ./cmd/gamelink-extsign/... -count=1 -v 2>&1 \| tee "$WORK/logs/a1-extmanifest.log"`；若收到 zip：`GAMELINK_TEST_EXT_ZIP="$WORK/artifacts/gamelink-ext-virtual-lan-1.0.0.zip" go test ./pkg/extmanifest/ -run 'TestOfficialManifestFile' -count=1 -v 2>&1 \| tee "$WORK/logs/a1-official-manifest.log"`；若随包有 `extensions-manifest.json` 副本：`cmp extensions/manifest.json "$WORK/artifacts/extensions-manifest.json"` 并 `sha256sum` | 全 PASS；`official_key.go` 内嵌生产公钥 `5badfdb4…31ddaa`；`extensions/manifest.json` 验签成功、819 B/`54cdf96a…bfb8a3`；zip 大小/SHA-256/结构/`extension.json` 与清单一致（1,998,714/`cdb3…ff2b3`、`version=1.0.0`、`min_client_version/min_server_version=0.2.5`）；篡改/错误密钥/恶意包测试 PASS；未收到 zip 时该子项 `NOT RUN（未随包提供）`，不得伪造 |
| A1.6 离线 API 验签（不触网） | 若收到 zip：`go run ./cmd/gamelink-extsign verify -in extensions/manifest.json -asset "$WORK/artifacts/gamelink-ext-virtual-lan-1.0.0.zip" -json 2>&1 \| tee "$WORK/logs/a1-extsign-verify.log"` | exit 0，输出验证成功与 `virtual-lan 1.0.0` 元数据（不得出现任何私钥/Secret）；不访问 GitHub；仅校验本地清单+zip。若随包清单副本与仓库清单不一致或验签失败 → 记录 P0/交付缺陷并通知交付方 |
| A1.7 扩展/helper 单测（Linux 上为 stub/纯逻辑范围） | `go test ./extensions/virtual-lan/... -count=1 -v 2>&1 \| tee "$WORK/logs/a1-vlan-helper.log"` | PASS（引擎/IPC/防火墙与 IPv4 命令生成/安装 fake/数据面策略/`vlan-pack` 确定性白名单；Linux 上 Windows 真实命名管道测试按构建约束不运行属预期；真实 Windows 行为归 W） |
| A1.8 硬拒绝边界与 CLI VLAN 端到端 | `go test ./tests -run '^TestQA09_SecretStoreMagicSync$|^TestQA09_OldVersionIncompatible$' -count=1 -v`；`go test ./cmd/gamelink-client -run '^TestCLIVLANCommandsEndToEnd$' -count=1 -v 2>&1 \| tee "$WORK/logs/a1-cli-vlan.log"` | 前者 PASS：`ProtocolVersion=2`/ALPN `gamelink/2`/`DatagramVersion=2`/`ConfigVersion=StateVersion=2`/`GLDPAPI2` 未放宽、旧版本仍拒绝；后者 PASS：真实服务端上 `vlan capabilities/status/create/rooms/room/join/lease/leave/delete/stats/listen` 等子命令正常（LN-R025-04 行为核对） |

> 说明：`GAMELINK_TEST_EXT_ZIP` 指向 `$WORK/artifacts` 下的 zip（副本外）；**真实 GitHub 在线清单/资产下载不是 A1 的通过条件**，A1 只验证离线信任根与本地交付物。若扩展 zip 未随包提供：A1.1 相应行、A1.5 的真实候选 zip 子项、A1.6 记 `NOT RUN（未随包提供）` 并在交付缺口中列出，其余 A1 子项照常执行。

### A2. 全量测试、随机顺序与常规回归

| 步骤 | 命令 | 验收标准 |
|---|---|---|
| A2.1 全量根模块 | `go test ./... -count=1 2>&1 \| tee "$WORK/logs/a2-all.log"` | 全部包 ok、exit 0；记录耗时与包数 |
| A2.2 独立 QA 随机顺序两轮 | `go test ./tests -count=2 -shuffle=on 2>&1 \| tee "$WORK/logs/a2-qa-shuffle.log"` | 全 PASS / 0 FAIL；记录两轮 seed 与顶层 PASS 数（开发机基线 Windows 114 顶层 PASS/0 FAIL；外部以最终归档为准；设计 SKIP 如 `SourceCopyWithoutGit` 在无 `.tools` 环境属预期，需逐条列出） |
| A2.3 新增回归多轮（非 race） | `go test ./tests -run '^TestQA14_' -count=5 -v`；`go test ./server -run '^TestFailClose' -count=3 -v`；`go test ./client -run '^(TestClientPortAllocator|TestFailClose|TestVLANActiveVisibilityNotAheadOfRelayReady)$' -count=5 -v`（各 `tee` 到 `$WORK/logs/`） | 全 PASS/0 FAIL；`TestQA14_*` 5 轮 30 PASS；`server/failframe_test.go` 10 个顶层与 `client/failframe_test.go` 5 个顶层、`TestClientPortAllocator*` 7 个顶层、`TestVLANActiveVisibilityNotAheadOfRelayReady` 均 PASS |
| A2.4 VLAN/provider 压力（非 race） | `go test ./client -run VLAN -count=5`；`go test ./server -run VLAN -count=5`；`go test ./client ./cmd/gamelink-client -count=5 -shuffle=on`（各 `tee`） | 全 PASS，0 FAIL；记录耗时；VLAN 与旧中继路径均无回归 |
| A2.5 旧功能定向 | `go test ./tests -run '^TestQA02_\|^TestQA05_\|^TestQA07_\|^TestQA08_\|^TestQA01_\|^TestQA03_' -count=1 -v`（按实际顶层名调整 `-run`；至少覆盖 LN-002 一次性邀请同步、多所有者 TCP/UDP、锁/配额/权限、重启恢复） | 全 PASS；`invite list` 一次性进程/角色可见范围/LN-002 无回归 |

### A3. 真实 `-race` 多轮与 LN-R025-01/02/03 定向压力（核心必跑、最高优先）

> `CGO_ENABLED=1`；每轮独立日志 `$WORK/logs/a3-*.log`；记录每轮耗时、exit code、`WARNING: DATA RACE` 数、`^panic:` 数、FAIL 标记。任一轮出现 DATA RACE/panic/FAIL 即按 P0 记录并保留完整栈与负载。v0.2.5 外部 A3.1 正是在此暴露 LN-R025-01/02/03；v0.2.6 的关闭依据只能来自本阶段的外部真实 `-race`。

**A3.1 完整 `-race` 连续多轮（至少 5 轮，建议 8 轮；必须全量 `./...`）**

在**负载可控的 4 vCPU 外部 Linux**、空载/无其它重进程时，在源码副本根目录执行（每轮开始/结束记录 `uptime` 与 `/proc/loadavg`）：

```bash
rounds=8   # 至少 5；建议 8
for i in $(seq 1 "$rounds"); do
  echo "round=$i start=$(date -Is) load=$(cat /proc/loadavg)" | tee -a "$WORK/logs/a3-race-summary.txt"
  /usr/bin/time -f 'elapsed=%e maxrss=%M' -o "$WORK/logs/a3-race-$i.time" \
    env CGO_ENABLED=1 go test -race -count=1 ./... > "$WORK/logs/a3-race-$i.log" 2>&1
  rc=$?
  race=$(grep -c 'WARNING: DATA RACE' "$WORK/logs/a3-race-$i.log" || true)
  panic=$(grep -c '^panic:' "$WORK/logs/a3-race-$i.log" || true)
  fail=$(grep -c -E '^(--- FAIL|FAIL[[:space:]])' "$WORK/logs/a3-race-$i.log" || true)
  echo "round=$i exit=$rc race=$race panic=$panic fail=$fail elapsed=$(cat "$WORK/logs/a3-race-$i.time" 2>/dev/null) end_load=$(cat /proc/loadavg)" | tee -a "$WORK/logs/a3-race-summary.txt"
done
```

- **验收**：每轮 exit 0、0 FAIL、0 `WARNING: DATA RACE`、0 `panic:`（所有包 `ok`；`-race` 真实启用，不接受 `CGO_ENABLED=0`/交叉编译/Windows 非 race 替代）。**少于 5 轮或任一轮不清洁 → A3.1 FAIL（P0），整体不得写 PASS**。若主机较慢，不得减少轮次或放宽判定；如实记录每轮负载与耗时。失败后若需复跑，应保留失败日志并从第 1 轮完整重跑同一要求轮次，报告中同时列出原失败与复跑结果，不得隐藏。
- 记录：总轮数、逐轮 exit/耗时/FAIL/DATA RACE/panic/load、是否空载、硬件规格；`grep -R -n -E 'WARNING: DATA RACE|^panic:' "$WORK/logs"` 最终 0 命中（若个别测试输出文本含该字样，逐条核对上下文确认非报告，不得忽略真实命中）。

**A3.2 LN-R025-01 定向 `-race`（端口分配器/多所有者）**

```bash
CGO_ENABLED=1 go test -race ./client -run '^TestClientPortAllocator' -count=5 -v 2>&1 | tee "$WORK/logs/a3-lnr02501-portalloc.log"
CGO_ENABLED=1 go test -race ./client -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v 2>&1 | tee "$WORK/logs/a3-lnr02501-multiowner.log"
CGO_ENABLED=1 go test -race ./tests -run '^TestPortAllocator' -count=10 -v 2>&1 | tee "$WORK/logs/a3-portalloc-tests.log"
```

- **验收**：`TestClientPortAllocator*` 5 轮全 PASS（35 PASS）0 race；`TestMultiOwnerTCPAndUDP` **100 PASS/0 FAIL/0 DATA RACE/0 `PORT_CONFLICT`**；`tests` 端口分配器 10 轮全 PASS/0 race。失败时保留完整日志与端口/诊断；若出现 `PORT_CONFLICT`/`address already in use` 按 P0（LN-R025-01 reopened）记录并检查触发端口是否来自非临时范围之外的分配缺陷。

**A3.3 LN-R025-02 定向 `-race`（失败错误帧交付与分类）**

```bash
CGO_ENABLED=1 go test -race ./tests -run '^TestQA02_ClientInvites$|^TestQA03_ClientFingerprintBindingChange$' -count=50 -v 2>&1 | tee "$WORK/logs/a3-lnr02502-qa0203-c50.log"
CGO_ENABLED=1 go test -race ./tests -run '^TestQA14_' -count=10 -v 2>&1 | tee "$WORK/logs/a3-lnr02502-qa14-c10.log"
CGO_ENABLED=1 go test -race ./tests -run '^TestQA02_InviteLifecycleServer$|^TestQA03_FingerprintBindingServer$|^TestQA04_PersistenceServer$|^TestQA09_OldVersionIncompatible$|^TestQA09_MalformedAndUnknownRequests$|^TestQA09_LimitsResourcesAndRateLimits$' -count=3 -v 2>&1 | tee "$WORK/logs/a3-lnr02502-failclose-c3.log"
CGO_ENABLED=1 go test -race ./server -run '^TestFailClose' -count=3 -v 2>&1 | tee "$WORK/logs/a3-server-failclose.log"
CGO_ENABLED=1 go test -race ./client -run '^TestFailClose' -count=3 -v 2>&1 | tee "$WORK/logs/a3-client-failclose.log"
```

- **验收**：QA02/QA03 client 合计 **100 PASS/0 FAIL/0 DATA RACE**（两用例各 50 轮；全部返回权威 API 错误码：QA02 相关期望 `INVITE_INVALID` 等、QA03 期望 `DEVICE_BANNED` 等，不得退化为通用 `UNAUTHORIZED`）；QA14 `-count=10` **60 PASS/0 FAIL/0 DATA RACE**（原始协议 6 类权威失败帧码、并发 96 次失败帧、真实 client 并发 72 次、慢读 150/250/400ms 仍先收失败帧再有界关闭、静默默认对端约 1s 宽限且 reason 带 `; code=`、短事件冲刷专项独立性）；既有 fail-close 6 用例 `-count=3` **18 PASS/0 FAIL/0 race**；`server`/`client` 新回归全 PASS/0 race。**不得把“重试后通过”或“偶发 `UNAUTHORIZED` 可接受”写成通过**；若复现旧症状按 P0（LN-R025-02 reopened）记录，附对端版本、失败码、reason、轮次与日志。

**A3.4 LN-R025-03 定向 `-race`（VLAN 重连数据面就绪顺序）**

```bash
CGO_ENABLED=1 go test -race ./client -run '^TestVLANPersistenceServerRestartAndMemberReconnect$' -count=100 -v 2>&1 | tee "$WORK/logs/a3-lnr02503-vlanrestart-c100.log"
CGO_ENABLED=1 go test -race ./client -run '^TestVLANActiveVisibilityNotAheadOfRelayReady$' -count=20 -v 2>&1 | tee "$WORK/logs/a3-lnr02503-vlanready-c20.log"
CGO_ENABLED=1 go test -race ./client -run VLAN -count=2 -v 2>&1 | tee "$WORK/logs/a3-lnr02503-client-vlan-c2.log"
# 受控 4 核定核复跑（若主机 ≥4 核；可选叠加 CPU 干扰进程，须记录数量）：
taskset -c 0-3 env CGO_ENABLED=1 go test -race ./client -run '^TestVLANPersistenceServerRestartAndMemberReconnect$' -count=100 -v 2>&1 | tee "$WORK/logs/a3-lnr02503-vlanrestart-c100-4cpu.log"
```

- **验收**：常规 `TestVLANPersistenceServerRestartAndMemberReconnect -count=100` **100 PASS/0 FAIL/0 DATA RACE/0 panic**；`-count=20` 确定性回归 20 PASS/0 race；`client -run VLAN -count=2` 全 PASS/0 race；**受控 4 核复跑（v0.2.5 外部失败场景对应条件）必须 100 PASS/0 FAIL/0 DATA RACE/0 panic**，记录是否叠加干扰进程、数量与 load。若出现 `admin receives data after restart/resume` 8s 超时、`host VLAN status wrong` 或 DATA RACE，按 P0（LN-R025-03 reopened）记录，保留完整栈/诊断，**不得**以“偶发/机器慢”放行；不得放大 8s 或弱化断言。

**A3.5 继承项与全包 `-race` 回归**

```bash
CGO_ENABLED=1 go test -race ./tests -run '^TestQA06_AdminAndHostLockRulesClient$|^TestQA04_ClientHostOfflineRestartAndDelete$' -count=10 -v 2>&1 | tee "$WORK/logs/a3-qa04-06-race.log"
CGO_ENABLED=1 go test -race ./server -count=1 -v 2>&1 | tee "$WORK/logs/a3-server-race.log"
CGO_ENABLED=1 go test -race ./client ./cmd/gamelink-client -count=1 2>&1 | tee "$WORK/logs/a3-client-cli-race.log"
CGO_ENABLED=1 go test -race -count=1 ./tests -v > "$WORK/logs/a3-tests-race.log" 2>&1
```

- **验收**：QA06/QA04 各 10/10 PASS/0 race；`server` 全量 `-race` 0 FAIL/0 DATA RACE/0 panic（开发机基线 105 顶层 PASS）；`client`/`cmd/gamelink-client` 全量 `-race` 0 FAIL/0 race；`tests` 全量单轮 `-race` 0 FAIL/0 race/0 panic（设计 SKIP 逐条列出）。可选（时间允许时如实记录，不计入必跑）：`client -race -run '^TestMultiOwnerTCPAndUDP$'` 已在上方；`go test -race -count=1 -shuffle=on ./tests` 作为额外乱序 race 证据。

**A3.6 关闭判定（必须逐条填写，不得只写“整体 PASS”）**

| 编号 | 关闭条件（全部满足才可写 `closed`） | 实际 | 判定 |
|---|---|---|---|
| LN-R025-01 | A3.2 全绿（100/100、0 `PORT_CONFLICT`、0 race）+ A3.1 全部轮次清洁 + A5.2 0 `PORT_CONFLICT` | 待填 | closed / 未关闭（缺口：…） |
| LN-R025-02 | A3.3 全绿（QA02/03 各 50、QA14 60、既有/新回归 0 race）+ A3.1 全轮清洁 | 待填 | closed / 未关闭（缺口：…） |
| LN-R025-03 | A3.4 全绿（常规 100/100、4 核受控 100/100、VLANReady 20/20、VLAN 全量）+ A3.1 全轮清洁 | 待填 | closed / 未关闭（缺口：…） |
| LN-R024-01 | A5.1 QA06 `-count=200` 200 PASS + A3.5 QA06/QA04 `-race -count=10` 各 10/10 + A3.1 完整多轮全 PASS | 待填 | closed / 未关闭（缺口：…） |
| LN-R023-01 | A5.2 QA04 `-count=300` 与 `-count=500` 全 PASS（0 冲突/0 超时）+ A3.1 完整多轮全 PASS | 待填 | closed / 未关闭（缺口：…） |

- 判定：A3.1 **至少 5 轮（建议 8 轮）全部 exit 0 且 0 FAIL/0 DATA RACE/0 panic** 是上述全部关闭的必要条件；缺轮、超时/资源不足导致未跑满、阻塞环境导致项未执行，都不得写 closed；任一 P0 失败 → 整体 FAIL 并记缺陷。**外部结论只能来自本任务书在外部独立主机上的实际结果。**

### A4. v0.2.6 功能与兼容冒烟（真实二进制）

| 步骤 | 操作 | 验收 |
|---|---|---|
| A4.1 0.2.6 服务端 init/run 基础 | 用 `$WORK/rt026/server.json`、`certs/`、`state.json` 在回环高位端口（如 `127.0.0.1:18443`）执行 `gamelink-server init --config … --cert … --key … --state … --listen 127.0.0.1:18443 --server-name "Game Link Relay"`（记下临时建房密钥/指纹，仅本次测试、结束删除）；前台/后台 `gamelink-server run --config …`；`gamelink-server healthcheck --config …` | init 生成 `"version": 2` 配置；run 仅监听 `127.0.0.1:18443/udp`；healthcheck exit 0；日志无密钥/载荷；版本 `0.2.6` |
| A4.2 CLI 2.0.6 旧端口映射端到端 | 用独立临时 `--data-dir`（`$WORK/rt026/host-data`、`member-data`）：`host add --server 127.0.0.1:18443 --host-key '<临时建房密钥>'` → `host trust --server 127.0.0.1:18443 --fingerprint '<临时指纹>' --yes` → `host create --server 127.0.0.1:18443 --name '外部复测网络'` → `invite new` 得临时邀请码 → 另一数据目录 `import '<临时邀请码>'`（访客）→ 房主 `tunnel create` 一条环回 TCP 回显隧道（高位端口）→ 成员/房主分别 `run --network <NID>` → 验证经 `127.77.x.y:<外部端口>` 回显可达 → 停房主后失败、重启房主恢复；服务端重启后自动重连恢复；一次性 `invite list` 可见完整历史（LN-002） | 旧端口映射/邀请/角色/隧道/重连/LN-002 行为正常；无 `PORT_CONFLICT`、无 `address already in use`、无 8s 回显超时；临时数据结束清理。**恢复既有本地身份用 `network start --network ID`（不要 `StopNetwork` 后对同一有效邀请码重复 `ImportInvite`，见 §0.1 backlog）** |
| A4.3 VLAN 真实集成（程序级 + CLI） | `go test ./client -run VLAN -count=1 -v 2>&1 \| tee "$WORK/logs/a4-client-vlan.log"`；`go test ./server -run VLAN -count=1 -v 2>&1 \| tee "$WORK/logs/a4-server-vlan.log"`；`go test ./tests -run '^TestQA12_' -count=3 -shuffle=on -v 2>&1 \| tee "$WORK/logs/a4-qa12.log"`；在 A4.1 临时服务端上可用 CLI 2.0.6 做 `vlan capabilities --network <NID>` / `vlan create …` / `vlan status` 只读/临时冒烟（使用 A4.2 临时数据，结束清理） | 全 PASS：能力通告（默认 `vlan`）、房间 CRUD 权限/校验、自动最小空闲 IP、静态冲突/范围、全局单房间、单播/子网广播/受限广播/组播 mDNS+SSDP 房间内扇出且不泄漏、无出口丢弃、伪造源/坏校验和拒绝、限速/有界资源、重启/离线恢复/降级/踢出/删网清理；`TestCLIVLANCommandsEndToEnd` PASS（A1.8）。**Linux 上为真实 server+client 进程内多实例，不含真实 Wintun/驱动/双机网卡**（W 阶段） |
| A4.4 旧服务端降级兼容（仿制） | `go test ./client -run 'VLANOldServer\|OldServer\|Unsupported' -count=1 -v`（以实际测试名为准，参见 `client/vlan_oldserver_test.go`）与 `go test ./tests -run '^TestQA12_' -count=1` 中权限/能力项 | 新客户端把旧服务端 `UNSUPPORTED_MESSAGE`/`VLAN_UNSUPPORTED` 视为不支持 VLAN 的非终态；不发送 VLAN 请求、不崩溃/不断开；HELLO 能力保留、`Source=hello`；既有端口映射照常；仿制对端用例 PASS |
| A4.5 真实 v0.2.0 互通与旧版兼容（按是否提供兼容输入） | 若复测包附有由不可变 `v0.2.0` 标签生成的旧源码归档与 `COMPAT-SHA256SUMS`（非主清单）：校验后另建 `$WORK/old020`，构建真实 `gamelink-server 0.2.0`/`gamelink-client 2.0.0`（输出应为 `gamelink-server 0.2.0 (protocol v2)` / `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`）。(i) **旧服务端 0.2.0 + 新客户端/CLI 2.0.6**：旧服务端回环端口 init/run，新 CLI 完成 `host add/trust/create`、`invite new`、另一数据目录 `import`（访客）与一条旧端口映射回显；`vlan capabilities`/状态应显示不支持或回退而不崩溃、既有映射可用。(ii) **新服务端 0.2.6 + 旧客户端/CLI 2.0.0**：旧 CLI 完成握手/建房/邀请/加入/旧端口映射（不发送 `vlan` 能力，不收 VLAN 事件），新服务端行为不变。(iii) 仅使用旧 CLI 实际存在的命令；对旧版不支持的子命令或组合不要臆测，在报告中注明实际执行范围 | (i)(ii) 握手/建房/邀请/加入/旧端口映射回显正常，无崩溃/无回归；新客户端对旧服务端 VLAN 非致命降级；旧客户端对新服务端行为不变。**若未附带 compat：记 `NOT RUN（未附带兼容输入）`，仅以 A4.4 仿制用例作回归证据，不宣称“真实 v0.2.0 互通已由 v0.2.6 外部通过”**（v0.2.5 外部真实 v0.2.0 互通 PASS 仅历史）。若随附 v0.2.5 旧源码可选择做 v0.2.5→v0.2.6 客户端/服务端混合互通观察（记录实际范围） |
| A4.6 `state_file` 兼容/持久化 | 观察 A4.2/A4.3 产生的临时 `state.json`：无 VLAN 数据时无 `vlan` 字段或 `null`；有 VLAN 数据时含 `vlan.rooms[]/leases[]`（0600）；重启后恢复；`--no-state` 重启丢状态为设计行为。若附旧 v0.2.5/兼容输入或合成旧状态（无 `vlan` 或含 `vlan`）：验证 0.2.6 加载/重启正常；**不要**用真实生产旧状态 | 旧 v2 状态（含 v0.2.4 无 `vlan`、v0.2.5 含 `vlan`）被 0.2.6 正常加载并保留合法 VLAN 数据；v1 状态仍被拒绝且不覆盖；**降级警告**：旧 0.2.4 读取含 `vlan` 状态会丢 VLAN 数据属已知边界，不作 0.2.6 P0 |
| A4.7 LN-R024-01 定向（非 race） | `go test ./tests -run '^TestQA06_AdminAndHostLockRulesClient$' -count=50 -v 2>&1 \| tee "$WORK/logs/a4-qa06-50.log"`；`go test ./tests -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50 -v 2>&1 \| tee "$WORK/logs/a4-qa04-50.log"` | 各 50/50 PASS；关注锁/启停/重启后断言前快照屏障无 flaky；失败保留 actor 快照/锁级别/诊断 |

### A5. 聚焦长压（QA06/QA04/端口密集；关闭 LN-R024-01 与 LN-R023-01 的直接依据）

> v0.2.5 外部 A5 已 PASS（QA06 `-count=200/300`、QA04 `-count=300/500` 0 冲突）；但 LN-R024-01/LN-R023-01 因 A3.1 未全绿尚未正式关闭，且 v0.2.6 修改了 `client/` 端口夹具与失败关闭夹具（`tests/qa_harness_test.go` 恢复生产默认 `FlushDelay=75ms`/`FailCloseGrace=1s`）。本版仍须完成以下 v0.2.6 长压；单进程顺序执行，避免并行抢占端口/CPU。

| 步骤 | 命令 | 验收标准 |
|---|---|---|
| **A5.1 QA06 锁规则长压** | `go test ./tests -run '^TestQA06_AdminAndHostLockRulesClient$' -count=200 -v 2>&1 \| tee "$WORK/logs/a5-qa06-200.log"`；建议追加 `-count=300`（时间允许） | **`-count=200` 必须 200 PASS / 0 FAIL**（记录 `ok` 耗时）；追加轮次同样全 PASS。任何失败保留日志/seed/栈，按 P0（LN-R024-01 reopened 或新缺陷）记录；不得自行改测试重跑掩盖 |
| **A5.2 QA04 离线/重启/删除长压** | `go test ./tests -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300 -v 2>&1 \| tee "$WORK/logs/a5-qa04-300.log"`；`go test ./tests -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=500 -v 2>&1 \| tee "$WORK/logs/a5-qa04-500.log"` | **300/300 与 500/500 均全 PASS/0 FAIL**；0 `PORT_CONFLICT`、0 `ListenErrors`（含 `bind: address already in use`）、0 8s 回显超时；夹具候选端口应在 `[20000,29999]` 非临时范围。任何失败保留四端诊断（`qaTunnelDiag`/`listen_errors`/`relay_errors`/`attempts`/`rev`）、seed、轮次；按 §0.1 LN-R023-02 判断已知边界还是新 P0 |
| **A5.3 端口/数据面密集组合** | `go test ./tests -run '^TestQA04_\|^TestQA05_\|^TestQA06_\|^TestQA07_\|^TestQA08_\|^TestQA01_\|^TestQA03_' -count=10 2>&1 \| tee "$WORK/logs/a5-portdense-10.log"` | 全 PASS / 0 FAIL；记录耗时；出现 flaky 按 P0 记录并保留诊断，不归咎于“机器慢” |
| **A5.4 多所有者/客户端定向长压（非 race 对照）** | `go test ./client -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v`；`go test ./client -run '^TestVLANPersistenceServerRestartAndMemberReconnect$' -count=30 -v`；`go test ./tests -run '^TestQA05_MultiOwner(TCP\|UDP)$' -count=20 -v`（各 `tee`） | 全 PASS/0 FAIL/0 `PORT_CONFLICT`/0 8s 超时；记录实际轮次与耗时；与 A3.2/A3.4 的 `-race` 版本互为对照 |

> **A5 完成后的整体树复验**：在长时间压力后再跑一次 `go test ./tests -count=1` 与 `go test ./tests -count=2 -shuffle=on`，确认长压未污染环境（端口耗尽/残留进程），并 `ss -lunp | grep gamelink` 确认无残留监听（若有测试残留进程如实记录）。

---

## 3. 阶段 B：Docker 8443/udp 的 0.2.5→0.2.6 冒烟（需可访问外网或预加载镜像/依赖缓存）

> **v0.2.5 外部基线（如实说明）**：外部测试机因出口策略被拒，无法访问 `gcr.io`（distroless 基础镜像）与 `proxy.golang.org`（Go 模块代理），Docker 0.2.5 冒烟未完成，记为 **BLOCKED（环境：出口受限）**——不是产品失败，也不得写成通过。开发机无 `docker` CLI（QA10 记 `DOCKER-UNAVAILABLE`）。**v0.2.6 阶段 B 必须在能访问 `gcr.io`（及镜像仓库/Go 模块代理）的主机上执行，或预先 `docker pull`/`docker save`/`docker load` 基础镜像并提供 Go 模块缓存/可用 `GOPROXY`（在报告中记录来源与镜像摘要）。** 若主机仍出口受限且无预加载/缓存：如实记 `BLOCKED（环境：出口受限）` 并写明已尝试命令与错误，整体不得写成完整 PASS（可写“已完成 X/Y 阶段，B 因环境未执行”）。不要修改 `deploy/`；所有数据卷放 `/tmp/gl-retest-v026/docker-data` 等临时目录；临时代理/镜像配置仅限环境层并如实记录、清理时恢复。

- **B1 构建与版本**：`docker build --build-arg VERSION=0.2.6 -f deploy/Dockerfile -t gamelink-server:v026-retest .`（若必须用预加载基础镜像，记录实际 `FROM` 镜像 ID/摘要与是否与 Dockerfile 默认引用一致；不要改 Dockerfile 提交）；`docker run --rm gamelink-server:v026-retest version` → `gamelink-server 0.2.6 (protocol v2)`；`docker image inspect` 确认 `User=65532:65532`、`ExposedPorts` 含 `8443/udp`（仅 UDP）、distroless 无 shell/额外工具；记录镜像 ID/大小与 `ARG VERSION=0.2.6` 证据。无法拉取基础镜像/模块 → `BLOCKED（环境：出口/缓存）` 并保留原始错误。
- **B2 全新卷 init/启动**：用临时数据目录（空、属主 `65532:65532`、0700）按 [`deploy-docker.md`](deploy-docker.md) 执行 `init --listen 0.0.0.0:8443`（记下临时建房密钥/指纹）、`up -d`；确认容器 `healthy`、`healthcheck` exit 0、`ss -lunp` 仅 `gamelink-server` 监听 `0.0.0.0:8443` UDP；检查 `read_only`、`cap_drop:[ALL]`、无 `cap_add`、`no-new-privileges`、卷挂载、日志无密钥/邀请明文/载荷；`server.json` 为 `"version": 2`；`state.json` 首次状态变更后生成（0600 属主 65532）。
- **B3 CLI 2.0.6 冒烟与持久化**：用 A1.3 构建的 `gamelink-client 2.0.6` 连接 `127.0.0.1:8443`（Docker host 网络环境下；若用桥接端口映射则按环境调整并注明，桥接真实 IP/限速差异属已知限制）：`host add/trust/create`、生成邀请码、第二数据目录 `import`、建一条隧道并验证旧端口映射（或至少验证在线/邀请历史/LN-002 一次性 `invite list`）；`docker compose restart`（或 stop/start）后重新连接，确认原网络/成员/角色/邀请历史/隧道保留、state v2 无明文；**VLAN 能力**可用 CLI `vlan capabilities --network <NID>`（v0.2.6 现行文档已更正，CLI 2.0.6 含该子命令）或 `go test ./client -run VLAN` 对照；真实 Docker 内 VLAN 数据面可由 QA12 进程内验证 + 可选连接容器内服务端做 `vlan` 能力/房间只读观察（不做数据面强制要求；真实 Windows 双机归 W）。
- **B4 v0.2.5→v0.2.6 保数据升级（按条件：随包提供旧 v0.2.5 镜像/旧源码输入时必做；未提供则记录 NOT RUN（未附带旧版输入））**：若随复测包附有由不可变 `v0.2.5` 标签生成的源码归档（`COMPAT-SHA256SUMS` 校验）或旧 v0.2.5 镜像：用真实旧版构建 `gamelink-server:0.2.5`（输出 `gamelink-server 0.2.5 (protocol v2)`），在新卷上 `init --listen 0.0.0.0:8443` 并创建旧数据（网络/成员/角色/邀请/隧道；若可，再创建 VLAN 房间与租约）；保留 `server.json`/`certs/`/`state.json` 卷（不重新 `init`、不删卷、不 `down -v`），仅把镜像替换为 0.2.6 启动。核对：`version` 为 `0.2.6`；`server.json`/证书/私钥文件哈希不变、指纹不变；原网络/成员/角色/邀请历史（含终态记录）/隧道/锁/配额保留；旧有效邀请码可用独立合成指纹（`unshare -u` 改主机名或一次性 `--hostname` 容器）导入为访客；若旧状态含 `vlan`，0.2.6 重启后房间/租约保留；`state.json` v2、0600、属主 65532、无明文密钥/载荷。**未附带旧版输入 → `NOT RUN（未附带兼容输入）`（按条件，不阻断 B1–B3，但不得写成已完成升级验证）；附带但校验失败 → `BLOCKED（兼容输入校验失败）`；升级后任何数据丢失/版本不符/指纹变化 → P0 兼容缺陷。** 不得用 v0.2.6 二进制冒充 0.2.5 或伪造旧数据；若仅有旧镜像而无源码，记录来源/摘要与校验。
- 清理：`docker compose down`（不带 `-v` 前先备份/确认临时卷可丢）；删除临时镜像与临时卷；报告记录 Docker/Compose 版本、基础镜像/代理获取方式与命令输出摘要。

## 4. 阶段 C：systemd 443/udp 的 0.2.6 冒烟（v0.2.5 外部已 PASS；0.2.6 版本变化可抽检）

> **v0.2.5 外部基线**：C 阶段 systemd 实机（C1–C4，含版本/权限/active/healthcheck/仅 UDP 443/非 root + 仅 `CAP_NET_BIND_SERVICE` + `ProtectSystem=strict` 等/CLI 冒烟/重启持久化/升级观察）已在外部实机 **PASS**。v0.2.6 相对 0.2.5 仅版本字符串与测试/客户端失败关闭就绪逻辑变化，服务端部署形态、单元模板与数据格式未变；因此 **有 systemd 主机时做聚焦抽检（建议 C1–C3；C-upgrade 按条件）**，无 systemd/无权限/非一次性主机如实 `NOT RUN`/`BLOCKED` 并说明。**v0.2.5 的 C PASS 仅属历史，不能写成 v0.2.6 已通过**；不要污染真实生产服务。

- **C1 安装与版本（抽检）**：按文档准备专用用户 `gamelink` 与 `/etc/gamelink`、`/var/lib/gamelink`；安装 A1.3 的 `gamelink-server 0.2.6` 到 `/usr/local/bin/gamelink-server`；`/usr/local/bin/gamelink-server version` → `gamelink-server 0.2.6 (protocol v2)`；核对单元文件与 v0.2.5 无差异（静态断言由 QA10 覆盖）。
- **C2 启动与加固（抽检）**：用临时/受控路径 `init --config /etc/gamelink/server.json --cert … --key … --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay"`（记下临时建房密钥/指纹）；权限收尾（私钥 `gamelink:gamelink 0600`、配置 `root:gamelink 0640`、证书 `root:gamelink 0644`、`/var/lib/gamelink` `gamelink:gamelink 0700`）；`systemctl enable --now gamelink-server`；确认 `active`、`healthcheck` exit 0、`ss -lunp` 仅 UDP 443、`gamelink` 非 root、`CAP_NET_BIND_SERVICE` 为唯一有效 capability、`ProtectSystem=strict`/`NoNewPrivileges`/`PrivateTmp` 等生效、`journalctl` 无密钥/邀请明文/载荷。
- **C3 CLI 2.0.6 冒烟与重启持久化**：同 B3，用 CLI 2.0.6 连接 `127.0.0.1:443`；验证建房/邀请/成员/隧道/旧端口映射或在线状态、一次性 `invite list`、可选 `vlan capabilities` 只读观察；`systemctl restart gamelink-server` 后自动重连、状态/邀请历史保留、指纹不变；`state.json` 0600 v2。
- **C4 升级抽检（按条件）**：若随包提供旧 v0.2.5（或旧 v0.2.0）源码/二进制输入：仅替换 `/usr/local/bin/gamelink-server` 并保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`，重启后核对版本 `0.2.6`、健康/加固/指纹/旧数据/（若含 `vlan`）VLAN 数据保留；旧有效邀请码以独立合成指纹导入为访客。无旧输入或环境 → `NOT RUN（未附带兼容输入/按条件）`，不阻断 C1–C3 抽检，但不得写成已完成升级验证。不得对已有生产数据的主机执行。

## 5. 阶段 D：公网/WAN/NAT 可达性（如具备真实公网测试机与第二台外网主机）

- 用真实公有云/独立网络主机部署 0.2.6（Docker 8443 或 systemd 443），放行安全组 UDP；从第二台外网主机用 CLI 2.0.6 完成 host/trust/create/invite/import/旧端口映射回显或至少在线握手；记录公网地址可达性、延迟/丢包、NAT 行为。
- VLAN 覆盖层本身不提供公网出口；双机真实 Windows 经中继的 VLAN 测试归 W（M5）。无公网条件如实 `NOT RUN`；不得用本机回环结果代替。v0.2.5 外部 D 为 NOT RUN；v0.2.6 未自动继承为通过。

## 6. 阶段 W：Windows 真实 Wintun/双机/UAC/防火墙人工清单（NOT RUN，交由人工复核）

> Linux 主机不执行；由可访问两台真实 Windows 10 2004+/11 x64 主机与可交互桌面会话的复核人员完成。完整步骤、命令、证据模板见 [`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)（M1–M8）与 [`desktop/README.md`](../desktop/README.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) §7。初始状态全部 **NOT RUN**；v0.2.5 外部 W 亦为 NOT RUN。扩展 `virtual-lan 1.0.0` 与清单/zip/签名在 v0.2.6 未改，但桌面 exe 升级到 0.2.6（`dist/GameLink.exe` 16,536,576 B / `b3f507c2…b24e24`，未签名），人工复核应使用校验通过的该 exe 并记录实际哈希。自动化 fake/内存管道/进程内测试与 jsdom 结果不得填成真实通过。

| 项目 | 复核内容 | 报告要求 |
|---|---|---|
| W-M1 扩展包与验签安装 | 官方来源（独立 Release `ext-vlan-v1.0.0` 仍有效，未重发）/本地已校验 zip 作为候选；在 0.2.6 桌面扩展页安装，核对签名/SHA-256/大小（1,998,714 B/`cdb3…ff2b3`）、UAC 提权、`%ProgramFiles%\GameLink\Extensions\virtual-lan\1.0.0\` 文件、`GameLinkVlanHelper` 服务登记为自动 `LocalSystem`、`HKLM\SOFTWARE\GameLink\VlanHelper` 三值 | 记录每一步输出/截图（脱敏）与是否 UAC 取消/失败回滚；在线部分不可用记 `NOT RUN`，本地离线验证不冒充在线 |
| W-M2 命名管道 ACL/握手 | 登记用户连接 `\\.\pipe\GameLinkVlanHelper` 成功；另一标准用户被拒；服务上下文 DACL（`SY`/`BA`/登记用户 SID）；首帧非 HELLO/超时/断开清理 | 记录工具/输出、失败时的错误码 |
| W-M3 Wintun/适配器/IPv4/无出口 | 驱动加载、适配器 `GameLink VLAN`、IPv4/掩码/MTU 1400/跃点 4270、`gateway=none`、无 DNS/DHCP、IPv6 绑定禁用、访问互联网不经过覆盖层、子网外单播丢弃 | 记录 `Get-Adapters`/`Get-NetIPAddress`/`Get-NetRoute`（无默认路由）输出 |
| W-M4 防火墙/网络位置/清理 | 网络位置 Private；4 条 `GameLink-VLAN-*` 规则仅 Private+适配器+房间子网；关闭发现规则 2 条；停用/断开/卸载/服务启动清理；失败回滚/`FIREWALL_ERROR` | 记录 `Get-NetFirewallRule`/`Get-NetConnectionProfile` 输出与清理前后对比 |
| W-M5 双机单播/广播/组播（mDNS/SSDP） | 两台 Windows 同网络同房间：单播互通；子网广播、`255.255.255.255`、mDNS 5353、SSDP 1900 扇出仅同房间其他在线持租约者、不回发送者；跨房间/跨网络/访客不泄漏；实际游戏局域网发现（能/不能均记录应用与网络原因）；无出口验证 | 记录抓包/应用/发现证据（脱敏），逐项 PASS/FAIL/NOT RUN；不能把“自动化进程内”当双机通过 |
| W-M6 休眠/唤醒与网络变化 | 唤醒后适配器/IP/规则恢复、状态事件、桌面重新对齐租约；失败进入可重试错误态 | 记录事件时间线与状态/错误原文 |
| W-M7 崩溃/断开清理、重连、服务重启 | 结束桌面进程/断开管道后 helper 立即停用并清理；重连自动恢复；服务重启恢复；不额外 UAC | 记录服务/适配器/规则/状态变化 |
| W-M8 更新/回滚/卸载 | 更新经 UAC 用新 helper 更新服务并清旧目录；UAC 取消保留旧版并恢复旧服务；卸载（不可逆确认）清服务/规则/适配器/受保护与用户目录，部分失败如实报告并保留 | 记录安装目录/服务/登记/规则前后对比 |
| W-桌面 | 真实 `dist/GameLink.exe`（核对 SHA-256 `b3f507c2…b24e24`、大小 16,536,576、PE `0.2.6`）启动、WebView2 加载、关于页显示 `0.2.6`、扩展页各按钮/布局/滚动/进度/取消/错误/日志原文/卸载确认、既有网络/邀请/设置/托盘/关闭行为回归、SmartScreen（exe 未签名）；CLI 2.0.6 的 `vlan` 子命令可选在 Windows 复核 | 逐项记录目视/交互结果；未执行记 NOT RUN；未绕过 SmartScreen |

只读辅助收集（不改系统）：在真实 Windows 仓库/副本中运行 `pwsh -NoProfile -File extensions/virtual-lan/scripts/manual-verify.ps1`（可选 `-ReportPath` 指向副本外受控文件）；它只读服务/适配器/IP/路由/网络位置/防火墙规则，不安装/不启停服务、不改策略。

> **GitHub Actions CI / Release 不属于本任务书的 Linux 主机必跑项**：v0.2.6 的 GitHub Actions `ci.yml`（run `52121835126`，head `eefacc0`）四个 job 已由 captain 实跑通过，主 Release `v0.2.6` 已发布并在线下载核对全部资产；若测试方收到 Release 资产，可在 A1.1 做只读大小/SHA-256 在线核对并如实记录，不把“在线可下载”当成本任务书 A3/A5 通过。

## 7. 交付校验、缺陷分级与报告格式（自包含）

### 7.1 缺陷分级

- **P0（阻断发布/外部关闭失败）**：A3.1 任一轮出现 DATA RACE/panic/FAIL/非零退出或未跑满要求轮数；LN-R025-01/02/03 任一在外部复现（`PORT_CONFLICT`、QA02/QA03 失败码退化为通用 `UNAUTHORIZED`、VLAN 重连 8s 超时/`host VLAN status wrong`）；A5 QA06 `-count=200` 或 QA04 `-count=300/500` 任一轮失败；外部 Linux 下非临时端口的 `ListenErrors`/回显超时；旧端口映射/邀请/角色/锁/配额回归破坏；升级数据丢失/损坏（`state_file` 丢网络/成员/角色/邀请/隧道或 v0.2.5 合法 `vlan` 数据，声明过的旧版降级丢 VLAN 除外）；安全边界绕过（未验签安装/执行、哈希校验绕过、VLAN 跨房间/跨网络/访客泄漏、伪造源地址被转发、出口泄漏）；归档含私钥/真实凭据；A1/A3/A4 必跑项失败。
- **P1（重要但可带条件发布/需评估）**：真实 Windows 人工清单某项失败且影响核心使用（如 Wintun 无法创建适配器、防火墙规则错误阻止同房间流量、UAC 安装失败、休眠无法恢复、0.2.6 exe 启动/WebView2 严重回归）；Docker/systemd 0.2.6 冒烟在环境具备时失败（若属环境/未安装 Docker/出口阻断应记 NOT RUN/BLOCKED 而非失败）；真实扩展在线发布/下载失败（v0.2.6 未重发，应仍可用）。
- **P2（低风险/文档/观察项）**：已知限制的再次确认（LN-R023-02 仅临时端口触发、旧 0.2.4 丢弃 VLAN 状态、已有 `vlan` 状态降级警告）；ImportInvite 既有恢复分支 backlog（§0.1）；文档表述差异；可选抽检未执行/未随包资产未核对（交付缺口另行通知）；性能/耗时观察。**不得把 P0/P1 降级为 P2 以免影响通过结论。**

### 7.2 报告格式（`retest-report-v0.2.6.md`，放在交付归档之外/独立提交）

请按以下结构提交（可加附录/日志附件；报告中不要写私钥、真实凭据、真实公网地址/用户名）：

1. **摘要**：总体结论 `PASS / FAIL / BLOCKED`（仅覆盖实际执行范围），一句话说明测试对象版本/归档 SHA-256/测试日期/主机；列出阻断缺陷编号（P0/P1）与未实跑边界；明确 A3.1 实际轮数。
2. **环境与负载**：发行版/内核/CPU/内存/Go/gcc/Docker/Compose/systemd/是否 root/云主机或本地 VM；是否空载、是否 4 vCPU、每轮或阶段负载记录方式；源码归档名、SHA-256 核对结果、解包文件数、是否含禁止文件。
3. **交付资产核对表**：逐行列出 `tar.gz`、`source.zip`、`GameLink.exe`、`SHA256SUMS`、`RETEST-HANDOFF-v0.2.6.md`、扩展 zip、扩展清单与（如收到）`extensions-manifest.json` 副本：是否收到 / 实际大小 / 期望大小 / 实际 SHA-256 / 期望 SHA-256 / 结论（PASS / FAIL / NOT RUN（未随包提供））；明确 `tar.gz` 必测、其余收到即核对；列出交付缺口与是否已通知交付方。任何已收到文件校验失败立即停测并报告 `BLOCKED`。
4. **逐阶段结果表**：A1（每子项）、A2、**A3.1（逐轮一行：轮次/退出码/FAIL 标记/DATA RACE 标记/panic 标记/耗时/load/结果）**、A3.2（LN-R025-01：每命令 PASS/FAIL 计数、`PORT_CONFLICT` 数、race 数）、A3.3（LN-R025-02：QA02/03 各轮、QA14、既有/新回归的 PASS/FAIL 与失败码）、A3.4（LN-R025-03：常规/4 核受控/Ready/VLAN 各项）、A3.5、A4（A4.1–A4.7）、A5（A5.1–A5.4、长压后复验）、B（B1–B4 或 NOT RUN/BLOCKED 及原因）、C（C1–C4 或 NOT RUN/BLOCKED 及原因）、D（或 NOT RUN；公网条件）、W（M1–M8/桌面或 NOT RUN）。每行含 `项目 / 命令 / 结果 PASS|FAIL|NOT RUN|BLOCKED / 耗时或轮次 / 证据位置（日志文件名）`。
5. **关闭判定（必须逐条）**：按 §2 A3.6 表填写 LN-R025-01、LN-R025-02、LN-R025-03、LN-R024-01、LN-R023-01 五项，各自列出满足/未满足的具体证据；未全部满足写“未关闭”与缺口/重开建议，不得只写整体 PASS 或笼统 closed。LN-R025-01/02/03 若复现，按对应编号 reopened 记录。
6. **继承观察**：LN-R023-02 是否出现 `PORT_CONFLICT`/`ListenErrors`/UDP 回显超时；触发端口是否在临时范围；保留完整诊断并判定已知边界 vs 新 P0。ImportInvite 既有恢复分支 backlog 是否遇到（遇到记 P2/观察，不影响 v0.2.6 判定，但需保留诊断与使用场景）。
7. **VLAN/扩展/资产与兼容核验**：A4.3/A4.4/A4.5 的 PASS 项与范围（是否真实 v0.2.0 互通、是否仅仿制）、离线清单/候选 zip 验签/摘要结果（含未收到时的 NOT RUN）、`state_file` 观察、CLI `vlan` 子命令核对结果；明确未做真实 GitHub 在线下载/真实 Wintun/双机等边界。若测试方收到 GitHub Release 资产并做了只读在线核对，另列实际资产大小/SHA-256 与清单签名核对结果（未做记 NOT RUN）。
8. **缺陷清单**：编号 `LN-R026-XX`（新缺陷）或 `reopened LN-R025-0X`/`LN-R024-01`/`LN-R023-01`；级别、现象/复现命令、期望/实际、日志摘录（脱敏）、负载/seed/轮次、是否阻断、建议修复/复测项。
9. **证据清单**：日志路径/大小/行数/seed、每轮 load 记录、截图（脱敏）、产物哈希、临时数据已清理说明（如 `ss -lunp` 无残留）。
10. **结论与签署**：测试方/日期/时区；明确“本报告仅代表上述主机与执行范围”；不得替未执行项下结论，不得宣称 v0.2.6 GitHub Release/Actions 已通过（除非实际核验并注明范围）。

### 7.3 交付前自检（测试方）

- [ ] 报告与日志位于被测副本之外；未把 `*.log`/`state.json`/`*.pem`/`*.exe`/`*.zip` 写入副本或提交到源码仓库。
- [ ] 报告中无生产私钥/Secret/真实建房密钥/邀请码/DPAPI 密文/真实公网地址/用户名/本机绝对路径；所有地址/ID 脱敏或为占位/合成。
- [ ] 逐项结果含命令、exit code、耗时/轮次/seed/负载、日志位置；失败项保留完整诊断与原始输出，未删改/弱化测试。
- [ ] 已区分 PASS / FAIL / NOT RUN / BLOCKED（如无 Docker/systemd/Windows/公网，明确 NOT RUN/BLOCKED 及原因，不写成完整 PASS）。
- [ ] 已确认源码归档与 `SHA256SUMS` 为 v0.2.6 最终版本（版本 `0.2.6`/`2.0.6`、含 v0.2.6 新文件）；若发现交付物仍是 v0.2.5 旧文件或缺少 v0.2.6 文件，已记 BLOCKED 并说明。
- [ ] 已逐项记录实际收到的资产（`tar.gz` 必测；`source.zip`/`GameLink.exe`/扩展 zip 收到即核对，未收到记 `NOT RUN（未随包提供）` 并列交付缺口），没有把未收到写成通过。
- [ ] A3.1 已实际连续运行至少 5 轮（建议 8 轮）完整 `./...` 真实 `-race` 并逐轮记录；未用 Windows 非 race/WSL2/交叉编译/Skip 代替。
- [ ] 关闭判定表已逐条填写且与证据一致；未把本任务书 §0.3 的开发机基线当作你的结果；未把自动化进程内测试当作真实双机/驱动/UAC/防火墙通过。

---

## 8. 参考与相关文档

- 当前发布与升级：[release-v0.2.6.md](release-v0.2.6.md)、[release.md](release.md)（v0.2.6 发布清单）、[final-acceptance-v0.2.6.md](final-acceptance-v0.2.6.md)（t8 最终集成验收报告 + captain 发布注记；GitHub CI/Release 已实跑通过，v0.2.6 外部复测结果待外部交回）
- 契约与补丁说明：[`protocol.md`](protocol.md)（§4.5/§8.2）、[`client-v2-api.md`](client-v2-api.md)（§20/§21）、[`virtual-lan.md`](virtual-lan.md)、[`extensions.md`](extensions.md)、[`protocol-v2-notes.md`](protocol-v2-notes.md)
- 开发/部署：[`development.md`](development.md)（§5.2 CLI VLAN 子命令；§12 速查）、[`deploy-docker.md`](deploy-docker.md)、[`deploy-systemd.md`](deploy-systemd.md)
- 用户/人工：[`extensions-vlan-guide.md`](extensions-vlan-guide.md)、[`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)、[`extensions/virtual-lan/README.md`](../extensions/virtual-lan/README.md)、[`extensions/README.md`](../extensions/README.md)、[`desktop/README.md`](../desktop/README.md)
- QA 证据：[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14（v0.2.6 本机/WSL2 范围）、[`tests/QA-REPORT-v0.2.5.md`](../tests/QA-REPORT-v0.2.5.md)（v0.2.5 报告归档）
- 历史发布与复测（不适用于 v0.2.6 结论，仅历史参考）：[`release-v0.2.5.md`](release-v0.2.5.md)、[`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`final-acceptance-v0.2.4.md`](final-acceptance-v0.2.4.md)、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)
