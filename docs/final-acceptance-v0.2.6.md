# Game Link（鸽链）v0.2.6 最终集成验收报告

> **适用范围**：本报告是 `t8 [release-v026]` 的最终集成、差异/安全审查、最终快照质量门复跑、`dist/` 清理、最终验收与发布候选交付记录。基线为 v0.2.5 发布文档提交 `e8b42d7`（`docs: finalize v0.2.5 release metadata`）；v0.2.6 的全部实现/测试/文档改动相对该基线的范围见 §2，最终由 `t8` 提交到 `main`（提交哈希见 `git log` 与 captain 交付记录；本报告不内嵌自身提交哈希）。
>
> **脱敏声明**：本报告仅使用仓库相对路径、忽略目录相对路径、占位符、公开产物摘要与合成测试数据；不包含真实服务器/域名/证书、真实建房密钥/邀请码/DPAPI 密文、生产私钥内容或本机绝对路径。文中的 `0.2.6.0`、`0.2.5.0` 等点分数字是 Windows 版本资源或历史版本占位，不是 IPv4 主机地址。命令日志位于被忽略目录 `.tools/tmp/release-v026/`（及实现/QA 各自忽略目录），不进入版本库、源码归档或发布包。
>
> **最终结论**：**PASS（仅限本 Windows 开发机可执行范围 + 本机 Linux 交叉仅编译 + 继承 `t6`/`t4`/`t3`/`t2` 独立 QA 与实现方证据的 WSL2 Linux 真实 `-race` 范围 + 离线/本地发布物一致性）**。v0.2.6 是稳定性与测试可靠性补丁：CI-01、LN-R025-01、LN-R025-02、LN-R025-03 已修复并由本机最终快照复跑与独立 QA 证据覆盖；LN-R025-04 文档更正、LN-R025-05/06 交付资产与 Docker 复测建议已在文档落地。**t8 集成期新发现并（经 captain 授权）修复了 v0.2.6 新增回归测试 `server/failframe_test.go` 自身的丢包夹具误报（仅测试代码；产品行为正确，非产品缺陷/回归）**，修正后 `TestFailClose*` 多轮与全量乱序复跑全绿。未发现阻断 v0.2.6 发布的产品缺陷；发布候选可由 captain 复核后冻结。**真实 GitHub Actions 全部 job 与 GitHub Release `v0.2.6` 由 captain 在推送/发布阶段实际触发、核验并回填——截至本报告定稿尚未执行/核验（NOT RUN），本报告不预填 CI 或 Release 通过，不宣称已打标签、已冻结或已发布**；v0.2.6 外部独立 Linux/云主机完整多轮 `-race`、Docker/systemd 0.2.6 实机、真实 Wintun/UAC/防火墙/双机/休眠、真实 exe/WebView2 仍为 NOT RUN（§6）。
>
> **归档与自身哈希**：`t8` 已清理 `dist/` 旧 v0.2.5 源码归档/旧 `SHA256SUMS`/旧 `RETEST-HANDOFF-v0.2.5.md`（§3.3），保留新 `dist/GameLink.exe`（16,536,576 B / `b3f507c2…b24e24`）与扩展候选 zip（1,998,714 B / `cdb3…ff2b3`，未变）。`dist/game-link-v0.2.6-source.tar.gz`/`.zip`、`dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.6.md` 由 **captain 在最终发布提交上生成/冻结并随主 Release `v0.2.6` 上传**（`t8` 不预生成，避免与最终文档/提交不一致）；归档自身哈希只写入 `dist/SHA256SUMS` 与交接说明，不内嵌到会被打进同一归档的本文档或其它当前文档。
>
> **发布冻结与 GitHub 实跑注记（captain，2026-12-27）**：captain 已复核 t8 提交 `eefacc04e065c77abef99c0bddb93dd42da30474` 并推送到 GitHub `main`；真实 GitHub Actions `ci.yml` 运行 **`52121835126`**（head `eefacc0`）结论 **success**，四个 job 全部通过：`Go checks, tests and builds (Linux)`、`Race detector (Linux)`（真实 Linux `-race` 覆盖修正后的 `server/failframe_test.go`）、`Windows desktop (test and single exe)`（`GOTMPDIR` 未设置的真实 runner 上 3 个真实集成测试通过；Wails 重建并上传 `GameLink-windows-x64-unsigned` artifact）与 `Server container image build (no push)`（`--build-arg VERSION=0.2.6`）。GitHub CI 重建的 exe artifact 为 16,536,576 B、PE `0.2.6`/`0.2.6.0`、SHA-256 `9c9dab0b84928e601231a74456fad1e4d3b860a7b0438ab862f895ddd9036401`，与本地冻结候选 `b3f507c2…b24e24` 同大小/同版本，仅 61 字节构建元数据差异（Wails 重建非字节确定）；主 Release 上传并冻结的是经独立 QA 与桌面 README 核对的本地候选 `b3f507c2…b24e24`，CI artifact 仅作构建验证、不替换发布资产。captain 已在最终发布提交上创建 annotated `v0.2.6` 标签，重新生成并冻结 v0.2.6 源码归档、新版 `dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.6.md`，并创建主程序 GitHub Release `v0.2.6` 上传 `GameLink.exe`、两份源码归档、`SHA256SUMS`、交接说明，下载核对全部哈希一致；独立 Release `ext-vlan-v1.0.0` 与已签 `extensions/manifest.json`（819 B / `54cdf96a…bfb8a3`）及扩展 zip（1,998,714 B / `cdb3…ff2b3`）保持不变并已在线核对，v0.2.6 不重发扩展。最终发布提交仅追加文档状态注记、不改代码，其 GitHub Actions CI 记录见仓库 Actions 页面。
>
> **本报告正文中“GitHub Actions 全部 job / Release v0.2.6 尚未执行、待 captain 回填”等表述为 t8 交付时的历史快照**，不适用于冻结发布后的状态；当前交付状态以 `git` 标签 `v0.2.6`、GitHub Actions/Releases 实际记录与随附 `dist/SHA256SUMS`/`dist/RETEST-HANDOFF-v0.2.6.md` 为准。**仍为 NOT RUN**：v0.2.6 外部独立 Linux/云主机完整多轮 `-race`/A1–A5/B/C/D/W（仅 v0.2.5 历史外部结果）、Docker/systemd 0.2.6 实机与 v0.2.5→v0.2.6 实机升级、真实 Wintun 驱动/适配器/真实 SCM/UAC/防火墙/网络位置/休眠/双机 LAN、真实 `GameLink.exe`/WebView2 人工交互、Windows 原生 `-race`。本注记不把这些未实跑项写成已通过，也不据此外部关闭 LN-R025-01/02/03、LN-R024-01、LN-R023-01。

## 1. 任务范围、方法与边界

- **任务**：`t8 [release-v026]`（timeline `tree-77eb08bbdb797418`，attempt `a3f3efd5-e274-4b45-a9f2-bb7a39e46323`）——最终差异/安全审计、最终快照实跑复跑、`dist/` 旧产物清理、`docs/final-acceptance-v0.2.6.md`、发布文档回填、最终提交；**不创建标签、不推送、不写 Secret、不触发 workflow、不创建 Release**（由 captain 最终发布阶段执行并核验）。
- **输入**：`t1` CI 桌面集成路径修复（gui-dev）；`t2` 客户端域 LN-R025-01/02/03 + 2.0.6（client-dev）；`t3` 服务端失败帧交付加固 + 0.2.6（server-dev）；`t4` QA 夹具恢复 + QA14 黑盒回归（qa）；`t5` 桌面 0.2.6 + 单 exe 重建（gui-dev）；`t6` 独立 QA（qa，QA 报告 §14）；`t7` 文档（docs-dev）；captain 交接与审阅意见；仓库实际工作树/产物/日志。
- **方法**：`git diff`/`git status` 全量按域逐文件审查（含新增未跟踪文件）；关键安全/兼容路径源码核对（`server/conn.go` 失败关闭宽限与 reason 兜底、客户端 `failframe.go` 兜底解析与失败分类、`client/vlan_state.go`/`vlan_data.go` 锁序与数据面就绪、`client/testports_test.go` 端口分配器、`desktop/integration_v2_test.go` 绝对路径与清理）；敏感/绝对路径/密钥扫描与 `git diff --check`；核对 exe 双份字节/大小/SHA-256/PE 与 `desktop/README.md`、扩展 zip/清单/离线验签；Windows 开发机（Windows 11 家庭中文版 10.0.22631，Go 1.27.5 windows/amd64，`CGO_ENABLED=0`，无 docker CLI/systemd/Windows 原生 `-race`）**串行**实跑最终快照质量门、乱序全量、长压、定向多轮、CI 桌面路径本地模拟、Linux 交叉仅编译；无 `.git` 副本完整 tests；最终文档定稿后复跑 QA09/QA10/文档自检与根质量门并记录。
- **环境边界**：本机无法执行真实 GitHub Actions runner、外部独立 Linux 主机、真实 Docker 镜像构建/运行、systemd、Wintun 内核驱动、真实 SCM 服务/UAC/防火墙生效/双机发现/休眠、真实 exe/WebView2；Windows 工具链无 C 编译器，**Windows 原生 `-race` 未跑**。WSL2 Linux 真实 `-race`（同一开发机上的虚拟化 Linux，真实内核与 race detector）与独立 QA 结论来自 `t6`（`tests/QA-REPORT.md` §14）与 `t4`/`t3`/`t2` 记录，**由本报告继承引用并标注来源，不是 `t8` 重跑，也不等同于外部独立主机**。
- **执行纪律说明（自致争用）**：`t8` 首次并发执行根 `scripts/check.ps1` 与桌面 CI 模拟（`go test` 编译）时，出现一次既有 server 内部用例 `TestTCPRelayReclamationOnMembershipAndNetwork/network_delete` 时序失败（详见 §5.2，已用受控对照证明为 HEAD v0.2.5 同样存在的夹具 5ms 敏感性，非本版回归）。此后所有重负载验证**串行执行**，不在其运行期间并发其它重型检查；最终根 `scripts/check.ps1` 在无并发重负载下单独复跑 exit 0（§4.1）。

## 2. 差异审查（v0.2.5 `e8b42d7` → 最终候选）

### 2.1 变更总览

相对基线 `e8b42d7`：**修改 65 个已跟踪文件、新增 10 个受控文件（含本报告）**，合计 75 个文件；`dist/`、`.tools/`、构建产物、密钥、日志均不入库。`t8` 自身只修改：新增 `docs/final-acceptance-v0.2.6.md`；对 `server/failframe_test.go`（`t3` 新增的未跟踪测试文件）做经 captain 授权的测试夹具修正（§4.3）；回填 `docs/release.md`、`docs/release-v0.2.6.md`、`docs/server-retest-v0.2.6.md`、`docs/development.md`、`README.md` 与 `tests/QA-REPORT.md`（仅末尾追加 t8 补充）；清理忽略目录 `dist/` 旧产物。**未改任何产品代码、协议/契约、部署模板、工作流行为、依赖或扩展资产**。

| 区域 | 文件数 | 变更文件与审查结论 |
|---|---:|---|
| `.github/workflows/ci.yml`、`deploy/Dockerfile`、`cmd/gamelink-server`、`cmd/gamelink-client` | 1 + 1 + 2 + 2 | 仅版本元数据/注释：CI Docker 构建 `--build-arg VERSION=0.2.6`（workflow 的 job 结构、触发条件、Windows desktop 步骤未改）；Dockerfile `ARG VERSION=0.2.6` 与注释；`gamelink-server` `defaultVersion=0.2.6` + 注释、`main_test.go`；`gamelink-client` 帮助 banner `v0.2.6`/注释、`main_test.go` 版本断言。未改端口/加固/命令行为 |
| `server/`（产品：`conn.go`、`server.go`、`member.go`；测试：`harness_test.go`、`deploy_test.go`、新增 `failframe_test.go`） | 6 | LN-R025-02 服务端加固：`DefaultFailCloseGrace=1s`、`Options.FailCloseGrace`、`outReq.authoritative`、`awaitFailCloseConfirmation`（等对端确认/宽限/`srv.ctx` 唤醒）、`enqueueFailClose`/`enqueueCloseReq`、`failCloseReason` 追加 `; code=<API错误码>`；`sendFailClose`/`sendFailCloseRetry`、HELLO `UNSUPPORTED_VERSION`、控制限速持久超限、畸形请求过多改为权威失败关闭；事件关闭（`enqueueClose`）保持 `FlushDelay` 与无后缀。测试：`harness_test.go` 增加可包装 PacketConn 的 `newTestEnvWrapped` 并保留既有夹具 `FlushDelay=5ms` + 新增 `FailCloseGrace=10ms`；`deploy_test.go` 断言 Dockerfile/CI `0.2.6`；新增 `failframe_test.go` 10 个顶层回归：9 个 `TestFailClose*`（`TestFailCloseReasonFormat`、`TestFailCloseGraceOptions`、`TestFailCloseDefaultGraceBoundsWaitAndReleasesResources`、`TestFailClosePeerConfirmationEndsGraceEarly`、`TestFailCloseWaitWakesOnServerShutdown`、`TestFailCloseFailureFrameSurvivesPacketLoss`、`TestFailCloseTokenFallbackWhenFrameUndelivered`、`TestFailCloseFailureFrameRetransmittedAfterBlackout`、`TestFailCloseConcurrentStress`）+ `TestEventCloseReasonsRemainUnchanged`。**`t8` 仅改此测试文件的丢包夹具（§4.3）** |
| `client/`（产品：`client.go`、`control.go`、`host.go`、`manager_ops.go`、`member.go`、`vlan_data.go`、`vlan_state.go`、新增 `failframe.go`；测试：`failframe_test.go`、`testports_test.go`、`vlan_ready_regression_test.go` 新增，`testenv_test.go`、`vlan_integration_test.go`、`vlan_lifecycle_integration_test.go`、`vlan_oldserver_test.go`、`vlan_test_helpers_test.go`、`vlan_unit_test.go` 修改） | 17 | LN-R025-02 客户端兜底：`failframe.go` 仅当未取得 `*protocol.APIError` 时解析 remote `CONNECTION_CLOSE` reason 最后一个 `; code=`（1..64 位 `[A-Z0-9_]`）还原 `APIError{Code}` 并按原失败帧同一映射分类；`control.go` HELLO、`host.go` HOST_AUTH、`manager_ops.go` MEMBER_JOIN、`member.go` MEMBER_RESUME 接入；有帧时始终以帧为准，无后缀/非法 reason 走既有按关闭码回退。LN-R025-01：`testports_test.go` `clientTestPorts` 替换 `freePort`（30 TCP + 10 UDP 调用点审计）、测试服务端监听经同一分配器；LN-R025-03：`vlan_state.go` `vlanActiveLeaseForLocked`/`armVLANDataPlane`、`vlan_data.go` `setVLANLease` 返回 bool。测试：`failframe_test.go`/`vlan_ready_regression_test.go`/`testports_test.go` 新增；`testenv_test.go` 恢复生产默认关闭/冲刷时序（移除 5ms 覆盖）；`vlan_lifecycle_integration_test.go` 重启后等新连接代次、正向送达按 UDP 语义在 8s 上限内重试、新增 `connEpoch`/`beforeRelayArm` 仅测试辅助；版本断言 `2.0.6`。**未弱化负向/离线/超时断言** |
| `desktop/`（CI-01 测试修复 `integration_v2_test.go`；版本/文案/测试/README 共 20 个修改文件） | 20 | CI-01：`buildServerBinary` 全部绝对路径（`goBin`/`repoRoot`/`base`/`dir`/`bin`），`GOTMPDIR` 为空改用 `os.TempDir()`，`cmd.Dir` 为仓库根绝对路径，`os.Stat` 校验产物、失败清理、`TestMain` 清理绝对目录。其余：`backend.go appVersion=0.2.6`、`wails.json`、`build/windows/info.json`（固定 `0.2.6.0` 与 0804/0409 `0.2.6`）、`frontend/package.json`/`package-lock.json`、Mock `bridge.ts`/`seed.ts`/`types.ts`/`ImportInviteModal.tsx`/`styles/*.css`、`test/app.test.tsx`/`extensions.test.tsx`/`bridge.test.ts`、`ext_manager_test.go`/`tray_app_test.go`/`invite_sync_ln002_test.go` 断言/注释、`live_backend.go` 注释、`desktop/README.md`（gui-dev 维护）。未改依赖/协议/DTO/业务逻辑/`desktop/go.mod`/`go.sum` |
| `tests/`（QA 夹具/断言/报告：`qa_harness_test.go`、`qa_general_test.go`、`qa_ln002_invite_sync_test.go`、`qa_repo_review_test.go`、`doc.go`、`QA-REPORT.md`、新增 `qa_v026_failframe_test.go`、新增 `QA-REPORT-v0.2.5.md`） | 8 | `t4`：共享夹具移除 `FlushDelay=5ms` 改用生产默认（事件 75ms / 权威失败宽限 1s）并加共享路径非零覆盖即失败守卫，`serverOpts` 仅专项；新增 6 个 `TestQA14_V026_*` 黑盒回归（默认宽限实测、原始协议 6 类失败帧码/关闭码/reason、原始并发 96 次、真实 client 并发 72 次、慢读 150/250/400ms、显式 `FlushDelay=-1` 最短事件冲刷下失败帧仍交付）。`t6`：`version_metadata_v026`、版本断言/原始客户端自报 `2.0.6`、`allowedSpecialIPs` 加 `0.2.6.0` 并保留历史版本占位（未放宽公网/协议/GLFILE2/DPAPI 检查）、QA09 白名单加归档报告；`QA-REPORT-v0.2.5.md` 为归档前报告逐字节副本（254,793 B / `2725944b…e3ae8`）；当前 `QA-REPORT.md` 标题/指引 + §14（287,997 B / `22346c00…f531f7`），`t8` 仅在末尾追加 §14.11 交付补充（不改 QA 结论） |
| `docs/`、`README.md`、`SECURITY.md` | 18（15 修改 + 3 新增：`release-v0.2.6.md`、`server-retest-v0.2.6.md`、本报告） | `t7`：当前文档升 `v0.2.6`/`0.2.6`/`2.0.6`、LN-R025-04 CLI VLAN 更正、v0.2.5 三份归档顶部历史注记（原文不重写）、`docs/protocol.md` 仅按授权增补 §4.5/§8.2 reason 兜底与顶部注记；新增发布说明/复测任务书、重写 `release.md`。`t8`：本报告；回填 `release.md`/`release-v0.2.6.md`/`server-retest-v0.2.6.md`/`development.md`/`README.md` 的 t8 状态、结果与链接（§7） |

**未改动核对（`git diff --name-only` 为空）**：`pkg/**`（协议/邀请/配置/扩展清单验签/transport/zbase32）、`extensions/**`（含 `extensions/manifest.json`、`extensions/virtual-lan/**`）、`go.mod`、`go.sum`、`desktop/go.mod`、`desktop/go.sum`、`scripts/**`、`.github/workflows/extension-release.yml`、`deploy/docker-compose*.yml` 等均无变更。`git diff --check` exit 0（无尾随空白/冲突标记）。新增受控文件中：`client/failframe.go`、`client/failframe_test.go`、`client/testports_test.go`、`client/vlan_ready_regression_test.go`、`server/failframe_test.go`、`tests/qa_v026_failframe_test.go`、`tests/QA-REPORT-v0.2.5.md`、`docs/release-v0.2.6.md`、`docs/server-retest-v0.2.6.md`、`docs/final-acceptance-v0.2.6.md`。

### 2.2 协议兼容与安全边界审查

- **协议未升版本、无新契约**：`protocol.ProtocolVersion=2`、`ALPN="gamelink/2"`、`DatagramVersion=2`、`ConfigVersion=StateVersion=2`、`GLI2`、`GLFILE2`、`GLDPAPI2`、角色枚举 1..4、既有消息/字段/关闭码 `0x1001–0x1008`/API 错误码取值/默认 Limits/RateLimits/端口/中继与 VLAN 语义均未改动（`pkg/**` 零 diff；QA10/QA09 严格断言未放宽，§4.1）。v0.2.6 仅新增**向后兼容的关闭 reason 后缀** `<原短说明>; code=<API错误码>`（权威失败关闭路径），并在 `docs/protocol.md` §4.5/§8.2 澄清；旧客户端忽略后缀仍按关闭码回退；新客户端仅在未收到失败帧时解析该后缀，有帧时始终以帧内 `code/message/retry_after_ms` 为准；事件关闭（`EVENT_KICKED`/`EVENT_NETWORK_DELETED`/`EVENT_GOING_AWAY`/服务器停机）与无失败帧的立即关闭不追加后缀。
- **失败关闭宽限是有界的**：`sendFailClose`/`sendFailCloseRetry`/HELLO 版本拒绝/控制限速持久超限/畸形请求过多 → `enqueueFailClose` → 写循环写出失败帧后 `awaitFailCloseConfirmation`：`select` 定时器 `failCloseGrace`（默认 `1s`；`Options.FailCloseGrace` 可调，`<=0` 立即返回）与 `c.qc.Context().Done()`（对端确认/已关闭）、`c.srv.ctx.Done()`（停机唤醒）；返回后总执行 `closeImmediate(code, reason)`，关闭码与原消息不变、reason 追加 `; code=`。仅第一次关闭请求生效；队列满/已关闭时 `enqueueFailClose` 退回 `closeImmediate` 并仍携带后缀。不引入无限等待；`server/failframe_test.go` 覆盖 1s 有界、对端确认提前结束、Shutdown 唤醒、连接/协程清理（`serverConnCount` 回落）。事件/权威关闭码关闭路径的 `enqueueClose`（`authoritative=false`）在写循环中走原 `flushDelay` 分支（默认 75ms），行为与 HEAD 逐行等价。
- **客户端兜底不越权**：`failCloseAPICode` 只取最后一个 `; code=` 后缀，值严格要求 1..64 字符且仅 `[A-Z0-9_]`，否则视为无兜底；`failCloseAPIErrorFrom` 仅在 `appErrorOf(closedErr)` 识别为应用关闭错误时读取 reason；`errors.As(err, &apiErr)` 命中失败帧时完全不看兜底；`classifyHostAuthFailure`/`memberJoinAPIError`/`classifyMemberResumeFailure` 对 `RATE_LIMITED`/`INTERNAL`/`SERVER_BUSY` 的可重试语义、`DEVICE_BANNED`/`FINGERPRINT_MISMATCH`/`UNAUTHORIZED` 等终态语义与原实现一致；`failCloseAPIError` 对 nil 安全。兜底码来自公开错误码空间，不是用户输入文本；无白名单前向兼容但字符集/长度受限。
- **VLAN 数据面就绪顺序**：`armVLANDataPlane` 在同一 `m.mu` 临界区内完成“计算/发布 `vlanActiveGen` + `relay.setVLANLease` 武装收发”；`setVLANLease` 只触碰 `r.mu` 保护的 relay 自身状态（新返回 bool：relay 已关闭不做改动返回 false），不回调 Manager；relay 侧需 Manager 锁的操作均在释放 `r.mu` 后进行，锁序 `m.mu → r.mu` 无反转；`setVLANLease` 返回 false 时回滚刚发布的活动代次（`vlanActiveGen=0` 等），避免已关闭连接显示 Active。`refreshVLANRelay` 有当前连接统一走 `armVLANDataPlane`，无当前连接仅清理 Manager 侧状态。`vlanActiveLeaseFor`/`vlanActiveLeaseForLocked` 保留给单元测试与 epoch=0 清理；`beforeRelayArm` 为 `testHooks` 仅包内测试钩子、生产恒 nil。
- **测试可靠性改动不弱化断言**：`client/testports_test.go` 的 `clientTestPorts` 按顶层测试作用域（父/子共享、`t.Cleanup` 引用计数释放）、TCP/UDP 统一已用集合、候选限定非 OS 临时范围 `[20000,29999]`、真实 bind 探测跳过忙/wildcard、耗尽 1024 次明确 `t.Fatalf`、不长期占位；`freePort` 全部 30 TCP + 10 UDP 调用点审计，回显目标 `:0` 保留，`newTestServerWithOptions` 测试服务端 UDP 监听经同一分配器预留。`tests/` 共享夹具恢复生产默认并加零覆盖守卫；`vlan_lifecycle_integration_test.go` 重启后等 `connEpoch` 前进与 `online+Active`；新增 `sendVLANPacketUntilDelivered` 仅在原 8s 上限内对**正向送达**断言按 UDP 语义 200ms 重试，离线单发/负向断言保持单次；错误码/超时/配额/PORT_CONFLICT 断言未放宽。`server/failframe_test.go` 的 `t8` 修正只改变丢包夹具选择（丢大包而非误丢 ACK），不降低断言（仍要求 dropped>0、失败帧未送达、仅由 reason 还原 INVITE_INVALID/DEVICE_BANNED 与关闭码 0x1002；丢包存活与黑障测试仍要求失败帧确由 QUIC 重传送达）。
- **安全与脱敏扫描**：对 74 个改动/新增受控文件（本报告追加前）扫描本机绝对路径/用户名/工作区标识：仅命中历史 QA 报告/历史验收文档中既有的 WSL 说明性路径与 QA09 扫描器自身正则（均在既有白名单/自文件内），**新增产品/测试代码与新增文档无本机绝对路径**；密钥样式扫描仅命中既有合成测试向量与协议文档中关于 PEM 的说明文字（QA09 精确放行、未新增/未改动），**无真实私钥、真实建房密钥/邀请码、DPAPI 密文、GitHub token 或任何 Secret 入库**。依赖/`go.sum` 未变，无新增第三方代码。

### 2.3 实现域审查要点

- **CI 桌面集成路径（CI-01）**：`desktop/integration_v2_test.go` 的 `buildServerBinary` 修复前后语义：旧代码在 `GOTMPDIR` 为空时 `base="."`，`go build` 子进程 cwd 为仓库根而 `-o` 为相对路径，产物落在仓库根 `<相对目录>/gamelink-server.exe`，测试进程 cwd 为 `desktop/` 按相对路径找不到并残留仓库根目录；现 `goBin`/`repoRoot`/`base`/`dir`/`bin` 全为绝对路径，`GOTMPDIR` 为空用 `os.TempDir()`，`cmd.Dir=repoRoot`，`os.Stat` 确认产物为普通文件，失败/结束时清理真实绝对目录。审查确认仅测试代码变化，不改产品构建/CI workflow；独立 QA 与 `t8` 在 `GOTMPDIR` 清空下均复验通过（§4.4）。
- **桌面版本与文案**：`desktop/` 20 个修改文件均为版本元数据、Mock/seed/测试断言、注释与 `desktop/README.md`；`0.2.5` 仅保留为扩展清单最低兼容版本（`min_client_version`/`min_server_version=0.2.5`）、客户端核心既有错误原文（“升级到 v0.2.5 或更高版本”）与扩展页升级提示；`Desktop DTO`/桥接业务逻辑/依赖未改。`t5` 重建的 exe 与 `desktop/README.md` 的大小/SHA/PE/内嵌前端信息一致（§3.1）。
- **QA 同步**：`tests/qa_repo_review_test.go` 新增 `version_metadata_v026` 子测试并保留历史占位 `0.2.5.0`…`0.1.0.0`；`allowedPublicTestVectors`、真实公网单播、GLFILE2/GLAPI2 严格断言未放宽；QA09 自文件白名单只新增 `tests/QA-REPORT-v0.2.5.md`（归档原文逐字节保留）；QA10 对 Dockerfile/CI/桌面/客户端/CLI banner 的版本期望同步 `0.2.6`/`2.0.6`；`tests/qa_harness_test.go` 原始协议自报 `2.0.6`（仅版本字符串，协议仍 `gamelink/2`）。
- **文档一致性**：`docs/protocol.md` §4.5/§8.2 的 reason 兜底说明与 `server/conn.go`/`client/failframe.go` 实际实现一致（后缀分隔符 `; code=`、仅权威失败关闭、不追加于事件关闭、宽限默认 1s 可配）；`docs/development.md` §5.2 / `docs/faq.md` E9 / `docs/release-v0.2.6.md` §3.3 / `docs/server-retest-v0.2.6.md` 的 CLI VLAN 子命令列表（`vlan capabilities/status/refresh/rooms/room/create/update/delete/join/leave/lease/stats/listen`）与 CLI 2.0.5/2.0.6 实际命令一致（独立 QA `TestCLIVLANCommandsEndToEnd` 与 CLI 帮助覆盖）；复测任务书 §1.1 列全主 Release 资产与扩展独立 Release 资产/哈希、缺失资产 `NOT RUN（未随包提供）` 处理、B 阶段 Docker 出口/预加载镜像建议。`t8` 回填清单见 §7。

## 3. 产物核对、`dist/` 清理与候选

### 3.1 `GameLink.exe` 候选（只读核对，未启动）

| 项 | `t8` 实跑核对结果 |
|---|---|
| 位置 | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe`（两份字节一致） |
| 大小 | **16,536,576 字节**（约 15.77 MB） |
| mtime | `2026-12-27 20:14:30.837 +08:00`（两份一致） |
| SHA-256 | **`b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`**（两份 `Get-FileHash` 一致） |
| PE 版本资源 | `FileVersion=0.2.6`、`ProductVersion=0.2.6`、`FileVersionRaw=0.2.6.0`、`ProductVersionRaw=0.2.6.0`；`ProductName=Game Link（鸽链）`、`CompanyName=Game Link`、`FileDescription=Game Link（鸽链）桌面客户端` |
| `desktop/README.md` | 记录的大小 `16,536,576`、SHA-256 `b3f507c2…b24e24`、PE `0.2.6`/`0.2.6.0`、内嵌前端 `index-BJth67fc.js`/`index-B8WyJglK.css`、兼容下限 `0.2.5` 与实际一致；旧 v0.2.5 `e9573813…` 仅历史 |
| 状态边界 | 未签名；**未启动真实 exe/WebView2/SmartScreen**；候选待 captain 冻结并随主 Release `v0.2.6` 上传。历史 v0.2.5 exe（16,531,968 B / `e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3`）已被取代，不得混用 |

### 3.2 官方扩展候选与已签名清单（不变、不重发）

- **清单** `extensions/manifest.json`（已跟踪，零 diff）：**819 B**，SHA-256 `54cdf96a3f5bae099d7ef58068fb6006f20a910f3fa5db5afc06ccaef3bfb8a3`；条目 `virtual-lan 1.0.0`、`release_tag=ext-vlan-v1.0.0`、`asset_name=gamelink-ext-virtual-lan-1.0.0.zip`、`min_client_version=0.2.5`、`min_server_version=0.2.5`；独立 Release `ext-vlan-v1.0.0` 为 v0.2.5 已发布资产，**v0.2.6 不重签、不重发、不触发 `extension-release.yml`**。
- **候选 zip** `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（不提交，保留）：**1,998,714 B**，SHA-256 `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`，mtime `2026-12-27 03:13:34 +08:00`（未重建）。
- **`t8` 离线验签实跑**：`pwsh -NoProfile -File scripts/go.ps1 run ./cmd/gamelink-extsign verify -in extensions/manifest.json -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json` → `manifest_ok=true`、`asset_verified=true`、`package_layout_checked=true`、`extension_version=1.0.0`、`release_tag=ext-vlan-v1.0.0`、`size=1998714`、`sha256=cdb3cd3d…ff2b3`、`min_client_version=0.2.5`、`min_server_version=0.2.5`。篡改/截断/错误摘要/缺文件/路径穿越/额外文件/重复条目/符号链接/元数据不匹配拒绝与生产公钥验签由 QA11（`t6`，真实 zip）覆盖并继承；`t8` 未改扩展代码/资产。扩展 zip 属独立 Release，不列入主 `dist/SHA256SUMS`；建议随外部复测包附副本以便离线核对。

### 3.3 `dist/` 旧文件清理记录（`t8` 执行）

清理前 `dist/`：`extensions/`、`game-link-v0.2.5-source.tar.gz`（5,643,051 B）、`game-link-v0.2.5-source.zip`（5,945,716 B）、`GameLink.exe`（新 v0.2.6 候选）、`RETEST-HANDOFF-v0.2.5.md`（15,350 B）、`SHA256SUMS`（旧清单三行：旧 exe `e9573813…`、旧 source.zip `c4239d8578cbed5fcabe5a4efe1836f3e00b519d3e0fc7040644a7c638183490`、旧 source.tar.gz `aa78a498f2b9cd1814fb9563073d4a41771b9cb7a1b06870c289f156592a6d5e`）。

`t8` 已删除（每个目标先解析为 `dist/` 下绝对路径并核对前缀）：`dist/game-link-v0.2.5-source.tar.gz`、`dist/game-link-v0.2.5-source.zip`、`dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.5.md`。清理后 `dist/` 仅余：`GameLink.exe`（16,536,576 B）、`extensions/gamelink-ext-virtual-lan-1.0.0.zip`（1,998,714 B）与 `extensions/` 目录本身（未删除）。**`dist/game-link-v0.2.6-source.tar.gz`/`.zip`、新 `dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.6.md` 由 captain 在最终发布提交上生成/冻结**（建议顶层 `game-link-0.2.6/`，仅受控文件，无 `.git`/`.tools`/`dist`/`node_modules`/密钥/日志/产物；主清单三行：`GameLink.exe` + 两份源码归档）。仓库根/`desktop/`/CI 模拟 TEMP 中 `gamelink-desktop-it-server-*` 残留 **0**；忽略目录中无坏测试二进制残留进入受控树（交叉/诊断产物均在 `.tools/tmp/release-v026/`）。

### 3.4 版本一致性核对

| 组件 | 值 | 核对证据 |
|---|---|---|
| `gamelink-server` | `0.2.6`（`protocol v2`） | `cmd/gamelink-server/main.go defaultVersion="0.2.6"`；`deploy/Dockerfile ARG VERSION=0.2.6`；`.github/workflows/ci.yml --build-arg VERSION=0.2.6`；`server/deploy_test.go` 与 QA10 `version_metadata_v026` PASS；Linux/Windows 构建版本测试 |
| 客户端核心/CLI | `2.0.6` | `client.ClientVersion="2.0.6"`；CLI 文本/JSON/`--help` 断言 `2.0.6`/`v0.2.6`；独立 QA CLI 真实子进程（`t6`） |
| 桌面 | `0.2.6`（PE 固定 `0.2.6.0`） | `desktop/wails.json`、`backend.go appVersion`、`info.json`（固定+0804/0409）、`frontend/package.json`/`package-lock.json`；vitest 与 PE 读取（§3.1） |
| 协议/存储 | `gamelink/2`、`ProtocolVersion=2`、`DatagramVersion=2`、`ConfigVersion=StateVersion=2`、`GLFILE2`/`GLDPAPI2` | `pkg/**` 零 diff；QA09/QA10 严格断言（§4.1 最终复跑） |
| 扩展 | `virtual-lan 1.0.0`（不变） | `extensions/**` 零 diff；离线验签与 QA11（§3.2） |

## 4. 最终快照实跑证据

> 全部为 `t8` 在最终工作树（含 `server/failframe_test.go` 夹具修正与本报告之外的最终文档改动前/后按各处标注）上**串行**执行的真实命令；日志位于 `.tools/tmp/release-v026/`（忽略目录）。验证命令经 `scripts/go.ps1` 使用工作区 Go 1.27.5 与隔离缓存；GOTMPDIR 清空模拟为唯一例外（见 §4.4）。

### 4.1 `t8` Windows 最终快照复跑

| 项目 | 命令（仓库根，除注明外） | 结果 |
|---|---|---|
| 根质量门（最终串行复跑） | `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**（125.9s，无并发重负载）：`[ok] gofmt`、`[ok] go vet`、`[ok] go test`、`[ok] go build`；`client 20.191s`、`cmd/gamelink-client 1.053s`、`cmd/gamelink-extsign 0.149s`、`cmd/gamelink-server 0.667s`、`vlan-pack 0.351s`、`helper 1.392s`、`pkg/config 0.135s`、`server 55.438s`、`tests 115.785s`，其余 pkg `(cached)`；日志 `root-check-rerun1.log`。首次并发运行日志 `root-check.log` 的一次既有夹具时序失败见 §5.2 |
| 桌面质量门 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **exit 0**（27.7s）：`tsc --noEmit`、vitest **8 文件/73 用例**、`vite build`（`index-BJth67fc.js` 390.88 kB/gzip 119.26 kB、`index-B8WyJglK.css` 98.30 kB，built in 612ms）、Go gofmt/vet/`go test ./...`（desktop、desktop/shell ok）；日志 `desktop-check.log`。Go 无缓存结果以 §4.4 为准 |
| 桌面无缓存 Go + GOTMPDIR 清空 CI 模拟 | `pwsh -NoProfile -File .tools/tmp/release-v026/ci-sim.ps1`（`desktop/` 下 `go test -count=1 ./... -v`） | **exit 0**（6.483s）：`GOTMPDIR_set=False`、`TEMP=TMP=<工作区绝对目录>`；**28 顶层 PASS/0 FAIL/0 SKIP**（`ok desktop 3.744s`、`ok desktop/shell 0.103s`）；3 个真实 `gamelink-server 0.2.6` 子进程集成 PASS：`TestDesktopIntegrationV2FullFlow 2.48s`、`TestDesktopIntegrationV2CloseReleaseAndRestart 0.38s`、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline 0.39s`；残留 `residue-in-temp=0`、`residue-in-root=0`、`residue-in-desktop=0`；日志 `desktop-ci-sim.log` |
| `tests` 全量乱序 | `scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v -timeout 30m` | 修正 `server/failframe_test.go` 后**最终 exit 0：114 顶层 PASS/0 FAIL/0 SKIP**，`ok tests 233.257s`（shuffle seed `1798379264461822400`）；含 `TestQA14_*`、QA09/QA10/QA11、`TestQA09_SourceCopyWithoutGit` 副本嵌套 `go test ./pkg/... ./server/... ./client/... ./cmd/...` 全部通过；日志 `tests-full-c2-shuffle-rerun.log`。修正前首次运行 113 PASS/1 FAIL（仅 `TestQA09_SourceCopyWithoutGit` 因副本内 `TestFailCloseTokenFallbackWhenFrameUndelivered/invite_invalid` 误报失败，见 §4.3；日志 `tests-full-c2-shuffle.log`） |
| `server` 全量 | `scripts/go.ps1 test ./server -count=1 -v -timeout 20m` | **exit 0：102 顶层 PASS/0 FAIL/0 SKIP**，`ok server 51.204s`（wall 52.7s）；含全部 `TestFailClose*`、事件关闭 reason、并发压力与既有中继/VLAN 用例；日志 `server-full-c1.log` |
| QA06 长压 | `scripts/go.ps1 test ./tests/ -run '^TestQA06_AdminAndHostLockRulesClient$' -count=200 -v -timeout 20m` | **exit 0：200 PASS/0 FAIL**，`ok tests 78.394s`（wall 107.4s）；日志 `qa06-c200.log` |
| QA04 长压 300 | `scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300 -timeout 30m` | **exit 0**，`ok tests 159.394s`（`-count=300` 全部通过；非 `-v` 不逐条打印）；`PORT_CONFLICT=0`、`timed out waiting=0`、`udp echo timed out=0`；日志 `qa04-c300.log` |
| QA04 长压 500 | 同上 `-count=500 -v -timeout 40m` | **exit 0：500 PASS/0 FAIL**，`ok tests 252.896s`（wall 255s）；`PORT_CONFLICT=0`、`timed out waiting=0`、`udp echo timed out=0`；日志 `qa04-c500.log` |
| LN-R025-01 端口密集 | `client -run '^TestClientPortAllocator' -count=5 -v`；`tests -run '^TestPortAllocator' -count=10 -v`；`client -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v` | client 分配器 **35 PASS/0 FAIL**（`ok 13.660s`）；tests 分配器 **70 PASS/0 FAIL**（`ok 14.736s`）；多所有者 TCP/UDP **100 PASS/0 FAIL**（`ok 37.505s`）；日志 `client-portallocator-c5.log`、`tests-portallocator-c10.log`、`client-multiowner-c100.log` |
| LN-R025-03 VLAN 重连定向 | `client -run '^(TestVLANPersistenceServerRestartAndMemberReconnect|TestVLANActiveVisibilityNotAheadOfRelayReady)$' -count=10 -v` | **20 PASS/0 FAIL**（2 个用例 ×10；`ok 9.025s`）；日志 `client-restart-vlan-c10.log`；更重的 4 核+16 干扰 WSL2 `-race -count=100` 证据继承自 `t6`/`t2`（§4.2） |
| LN-R025-02 失败帧回归 | `tests -run '^TestQA14_' -count=5 -v`；`tests -run '^TestQA02_ClientInvites$|^TestQA03_ClientFingerprintBindingChange$' -count=50 -v` | QA14 **30 PASS/0 FAIL**（`ok 23.730s`）；QA02/QA03 真实 client 失败帧 **100 PASS/0 FAIL**（`ok 35.327s`）；日志 `tests-qa14-c5.log`、`tests-qa0203-client-c50.log` |
| 新增回归测试夹具修正验证 | 见 §4.3 | 修正后 TokenFallback `-count=300` **300 PASS/0 FAIL/600 子测试 PASS**；`TestFailClose* -count=20` **180 顶层 PASS/0 FAIL**；`server` 全量与 `tests` 全量见上 |
| Linux 交叉（仅编译/静态） | `GOOS=linux GOARCH=amd64/arm64 CGO_ENABLED=0`：`go build ./...`、`go vet ./...`；amd64 逐包 `go test -c` | **amd64 build/vet exit 0**；15 个根模块包中 14 个生成 ELF 测试二进制（校验 ELF 魔数 0 异常：`client.test` 16,285,794 B、`tests.test` 16,988,851 B、`server.test` 15,196,229 B、`cmd_gamelink-server.test` 13,810,656 B、`cmd_gamelink-client.test` 15,309,730 B、`helper.test` 6,922,337 B、`vlan-pack.test` 6,277,775 B、`cmd_gamelink-extsign.test` 6,397,912 B、`pkg_*` 6 个；`extensions/virtual-lan/cmd/gamelink-vlan-helper` 无测试文件按设计不产）；**arm64 build/vet exit 0**；日志 `.tools/tmp/release-v026/cross/`。仅证明可构建，不代表 Linux 运行/外部实机 |
| 产物/扩展/差异卫生 | §3.1/§3.2；`git diff --check`；`gofmt -l server`；`go vet ./server` | exe/zip/清单哈希与上表一致；扩展离线验签 `manifest_ok=true`/`asset_verified=true`/`package_layout_checked=true`；`git diff --check` exit 0；`gofmt -l server` 输出为空；`go vet ./server` exit 0 |
| 文档自检 / QA09 / QA10 / 归档 / 无 `.git` 副本 / 最终根质量门 | 见 §4.5、§4.6 | **全部通过**：文档自检 exit 0（43 Markdown，0 问题）；QA09/QA10/OldVersion/SecretStoreMagicSync/QA11/QA13 exit 0（8 顶层 PASS/0 FAIL，`ok tests 2.582s`）；归档 `QA-REPORT-v0.2.5.md` 254,793 B/`2725944b…e3ae8` 逐字节不变；无 `.git` 副本 382 文件完整 `go test ./tests/ -count=1 -v` exit 0（56 PASS/0 FAIL/1 设计 SKIP，`ok tests 56.297s`）；文档定稿后最终根 `scripts/check.ps1` 串行 **exit 0**（156.2s，`root-check-final.log`） |

### 4.2 继承引用的独立 QA 与 WSL2 Linux 真实 `-race` 证据（非 `t8` 重跑）

> 来源：`tests/QA-REPORT.md` §14（`t6/qa-v026`，含 `t4` 并入）、`t3`/`t2` 实现方记录（见各自任务交接与 QA 报告对应小节）；`t8` 未重跑 WSL2（本轮为最终集成与 Windows 可执行范围复核），以下为如实转引，不把 WSL2 等同于外部独立主机。

- **LN-R025-01**：`TestClientPortAllocator*` Windows `-count=5` 35 PASS、WSL2 `-race -count=5` 35 PASS/0 race；`TestMultiOwnerTCPAndUDP` Windows `-count=100` 100 PASS、WSL2 `-race -count=100` 100 PASS/0 race；`tests` 分配器 `-race -count=10` 70 PASS；QA04 300/500 0 冲突（QA 报告 §14.2/§14.6）。
- **LN-R025-02**：`TestQA14_*` Windows `-count=5` 30 PASS、WSL2 `-race -count=10` 60 PASS/0 race/0 FAIL；QA02/QA03 client Windows `-count=50` 100 PASS、WSL2 `-race -count=50` 100 PASS/0 race；既有 fail-close 用例 WSL2 `-race -count=3` 18 PASS；`server` 全量 `-race -count=1` 105 PASS/0 race（修订前计数见 QA 报告；`t8` 的测试夹具修正后 Windows `server -count=1` 102 顶层 PASS，Windows 与 Linux 测试集合不同，计数不可直接相减比较）；QA14 默认夹具静默对端实测约 1.0004–1.0013 s 后关闭且 reason 带 `; code=UNAUTHORIZED`（§14.3）。
- **LN-R025-03**：WSL2 `-race TestVLANPersistenceServerRestartAndMemberReconnect -count=100` 常规 20 vCPU **100 PASS/0 FAIL/0 DATA RACE**（`ok 53.279s`）、`taskset` 限 4 核 + 16 干扰进程 **100 PASS/0 FAIL/0 DATA RACE**（`ok 95.366s`）；`TestVLANActiveVisibilityNotAheadOfRelayReady -race -count=20` 20 PASS/0 race；`client -race -run VLAN -count=2` 54 PASS/0 race；修复前同负载 60 PASS/40 FAIL、修复后 100/100（`t2` 实现方，QA 独立复测见 §14.4）。`t8` Windows 定向 20 PASS（§4.1）。
- **WSL2 全量 `-race`（`t6`，无 `.git` 快照）**：`go test -race ./tests/ -count=2 -shuffle=on -v -timeout 60m` exit 0，**112 顶层 PASS/0 FAIL/2 设计 SKIP/0 DATA RACE/0 panic**（`ok tests 120.240s`）；`server -race -count=1` 105 PASS/0 race；WSL 环境 Ubuntu 24.04.5 LTS WSL2 x86_64、20 vCPU、Go 1.27.5 linux/amd64、gcc 13.3.0、`CGO_ENABLED=1`。
- **无 `.git` 副本（`t6`，WSL 快照与 Windows 副本）**：见 §14.6；`t8` 在最终树上另行复核 Windows 副本（§4.6）。
- **CI 桌面路径（`t6`/`t5`，GOTMPDIR 清空）**：`t6` 28 顶层 PASS/0 FAIL（FullFlow 1.41s、CloseReleaseAndRestart 0.24s、MemberInviteHistoryAtOnline 0.26s），无残留；`t8` 独立复验结果见 §4.4。
- **边界**：以上 `-race` 证据均为本机 WSL2 Linux；Windows 原生无 `-race`；外部独立 Linux/云主机完整多轮 `-race`、Docker/systemd、真实 Wintun/UAC/防火墙/双机/休眠仍 NOT RUN（§6）。

### 4.3 集成期新发现并修复：`server/failframe_test.go` 丢包夹具误报（仅测试代码，经 captain 授权）

- **现象**：`t8` 首次串行 `tests -count=2 -shuffle=on -v` 时唯一失败为 `TestQA09_SourceCopyWithoutGit`（其内部在无 `.git` 临时副本执行 `go test -count=1 ./pkg/... ./server/... ./client/... ./cmd/...`，副本内 `server` 包报 `--- FAIL: TestFailCloseTokenFallbackWhenFrameUndelivered/invite_invalid` → `server/failframe_test.go:580: failure frame unexpectedly delivered despite forced loss: resp=&{ID:2 OK:false Error:INVITE_INVALID: invalid invite Data:null}`，日志 `tests-full-c2-shuffle.log`）。单独复现当前工作树 `scripts/go.ps1 test ./server -run '^TestFailCloseTokenFallbackWhenFrameUndelivered$' -count=300 -v` → **295 PASS / 5 FAIL**（约 1.7%；`invite_invalid` 1 次、`device_banned` 4 次，`failframe_test.go:596: failure frame unexpectedly delivered … DEVICE_BANNED`；日志 `server-failframe-token-c300.log`）。**失败时产品行为是“失败帧已送达并返回权威错误码”，不是失败码退化；属新增测试自身断言误报，非产品缺陷/回归**。
- **根因（用忽略副本 `.tools/tmp/release-v026/diag-server` 加 trace 复跑 `-count=400`：395 PASS/5 FAIL，工作树诊断不保留）**：该用例设置 `FlushDelay=-1、FailCloseGrace=2ms`，`armDrop(1)` 假定 armed 后服务端首个出站数据报就是承载失败 STREAM 帧的数据报；实际 QUIC 可能先单独发送一个 ACK-only 小包，无差别的 `armDrop(1)` 把 ACK 丢掉而放行真正的失败帧。实测 trace：**通过时** `0ms drop len=114..117; 2ms send len=54..55`（丢的是失败帧数据报，宽限到期后 CONNECTION_CLOSE 送达）；**误报时** `0ms drop len=24..26; 0ms send len=109..111`（丢的是 ACK-only，失败 STREAM 帧作为第二个数据报被送达）。
- **修正（仅 `server/failframe_test.go`；captain 授权 `t8` 直接做最小测试夹具修复，不改产品/其它测试）**：`dropOutboundPacketConn` 新增 `minDropLen` 字段与 `armDropLarge(n, minLen)` 模式——仅丢弃长度 ≥ `minLen` 的出站数据报，小于阈值的小包照常发送、记入 trace 且不消耗丢弃配额；`armDrop`/`armEvery`/`armBlackout` 仍为无差别模式（各自重置 `minDropLen=0`）。新增 `const failFrameDropMinLen = 80`（实测：ACK-only 24–26 B、失败响应帧数据报 109–117 B、CONNECTION_CLOSE 54–55 B；80 B 对两侧保留 ≥25 B 余量，注释记录校准依据）。`TestFailCloseTokenFallbackWhenFrameUndelivered` 的 2 个子用例改 `armDropLarge(1, failFrameDropMinLen)`；保留 `FlushDelay=-1、FailCloseGrace=2ms` 最短失败路径意图、`droppedCount()>0` 检查、失败帧未送达/仅靠 close reason 还原错误码/关闭码 0x1002 断言，并在 `t.Fatalf` 中追加 packet trace 便于诊断。**审计同文件其余 `armDrop(2)`（8 处：`TestFailCloseFailureFrameSurvivesPacketLoss` 的 invite_invalid、device_banned_join、device_banned_resume、fingerprint_mismatch_resume、host_auth_unauthorized、invite_expired、member_limit、unsupported_version）**：它们断言最终收到精确 APIError 与 `droppedCount()>=2/1`，原不会误报，但若先丢的是 ACK-only 小包，`droppedCount` 会计入 ACK 而失败帧未必真的丢失过（覆盖弱化）；一并改为 `armDropLarge(2, failFrameDropMinLen)`，保证丢失的是失败响应帧数据报及首次 PTO 重传。`armBlackout(150ms)` 的 `TestFailCloseFailureFrameRetransmittedAfterBlackout` 与 `armEvery(3)` 的 `TestFailCloseConcurrentStress` 不依赖“首个出站包必为失败帧”，保持不变。
- **修正前后实测**：
  - 修正前（无差别 `armDrop`）：TokenFallback `-count=300 -v` **295 PASS/5 FAIL**（wall 20.3s）；`-run '^TestFailClose' -count=15` 135 顶层 PASS/0 FAIL（wall 165.1s，说明误报率低但确实存在）。
  - 修正后：`gofmt -l server` 输出为空、`go vet ./server` exit 0；`TestFailCloseTokenFallbackWhenFrameUndelivered -count=300 -v` → **exit 0：300 PASS/0 FAIL，子测试 600 PASS**（wall 22.9s，`ok server 21.120s`；日志 `server-failframe-token-fixed-c300.log`；fail-frame drop 尺寸分布 114 B×284、116 B×269、117 B×30、115 B×15、109 B×1、111 B×1，全部为失败帧数据报，不再出现 24–26 B 的 ACK-only 误丢）；`-run '^TestFailClose' -count=20 -v` → **exit 0：180 顶层 PASS/0 FAIL**（wall 221.1s，`ok server 219.302s`；日志 `server-failclose-fixed-c20.log`）；`server` 全量 `-count=1` **102 顶层 PASS/0 FAIL**；`tests -count=2 -shuffle=on -v` **114 顶层 PASS/0 FAIL**（含副本嵌套 `go test`）；均见 §4.1。
- **边界**：修正只涉及测试代码；产品 `server/conn.go` 等零改动。Windows 为原生无 `-race` 复跑；WSL2/外部 Linux 对修正后 `server/failframe_test.go` 的 `-race` 复跑未由 `t8` 执行（`t6` 的 `server -race` 105 PASS 为修正前文件），**真实 GitHub Actions 的 Linux `go`/`race` job 与 Windows `desktop` job 将以修正后的最终提交实跑**，由 captain 核验回填；本报告不预填 CI 结果。

### 4.4 CI 桌面集成路径本地模拟（`t8` 独立复跑）

- **模拟条件**：`ci-sim.ps1`（忽略目录）在 `desktop/` 下以工作区 Go 1.27.5 执行 `go test -count=1 ./... -v`；进程环境显式移除 `GOTMPDIR`（实测 `GOTMPDIR_set=False`），`TEMP`/`TMP` 指向工作区内绝对目录 `.tools/tmp/release-v026/ci-temp`（避免写入受限的系统临时目录，同时保持 `os.TempDir()` 语义）；`GOROOT/GOPATH/GOCACHE` 指向工作区 `.tools`（CI 使用 setup-go 的等价工具链/缓存角色）。
- **结果**：**exit 0（6.483s）**；`ok desktop 3.744s`、`ok desktop/shell 0.103s`；**28 顶层 PASS / 0 FAIL / 0 SKIP**；三个真实集成：`TestDesktopIntegrationV2FullFlow (2.48s)`、`TestDesktopIntegrationV2CloseReleaseAndRestart (0.38s)`、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline (0.39s)` 全 PASS（测试进程内 `go build` 工作区 `cmd/gamelink-server` 0.2.6 到绝对临时目录并启动真实 server 子进程，随后执行真实 `client.Manager` 流程）。
- **残留核查**：`residue-in-temp=0`、`residue-in-root=0`、`residue-in-desktop=0`（`gamelink-desktop-it-server-*` 零残留）；`ci-temp` 目录为空；日志 `desktop-ci-sim.log`。
- **边界**：本验证为对 `.github/workflows/ci.yml` `desktop` job 中 `Desktop Go checks`（`go test -count=1 ./...`、`GOTMPDIR` 未设）的本地路径语义模拟，不包含 `wails build -clean`、`npm ci` 干净安装或 `actions/upload-artifact`；**真实 GitHub Actions `windows-latest` runner 结果由 captain 触发后核验回填**（NOT RUN）。`t5` 的 `wails build` 重建 exe 证据见 §3.1/`desktop/README.md`。

### 4.5 文档自检、QA09/QA10/版本断言与归档（最终文档定稿后实跑）

- **Markdown 文档自检（最终文档定稿与占位回填后）**：`python -X utf8 .tools/tmp/docs-v026/selfcheck.py`（日志 `.tools/tmp/release-v026/docs-selfcheck-final.log`）→ **exit 0**，扫描 `README.md`、`SECURITY.md` 与 `docs/*.md` 共 **43 个 Markdown**（含本报告）：代码围栏配对 **0 问题**、表格列数一致 **0 问题**、相对链接目标存在与页内锚点 **0 问题**、敏感模式扫描 **0 问题**；仅 3 处既有合成已知答案向量（QA09 精确放行的历史内容，未新增/未改动）。
- **QA09/QA10/SecretStoreMagicSync/OldVersionIncompatible/QA11/QA13（最终文档与 `tests/QA-REPORT.md` 追加 §14.11 后实跑）**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA09_RepositoryHygieneAndSecretScan$|^TestQA10_DeployStaticReview$|^TestQA09_SecretStoreMagicSync$|^TestQA09_OldVersionIncompatible$|^TestQA11_|^TestQA13_' -count=1 -v` → **exit 0：8 顶层 PASS/0 FAIL**，`ok tests 2.582s`（日志 `.tools/tmp/release-v026/final-qa-static.log`）。其中：
  - `TestQA09_RepositoryHygieneAndSecretScan` **PASS**（1.34s）：`repo hygiene scan: candidates=382 textScanned=365 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=261`（全部为回环/RFC1918/RFC5737/文档示例/版本占位/多播/保留地址/指定测试向量；候选数较 `t7` 的 381 仅 +1 为本报告，未放宽任何公网地址/GLFILE2/DPAPI/协议断言）。
  - `TestQA10_DeployStaticReview` **PASS**（0.01s；含 `version_metadata_v026`、`dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2` 等全部子测试；`docker_runtime_availability` 记 `DOCKER-UNAVAILABLE`，设计行为，非失败）。
  - `TestQA09_OldVersionIncompatible` **PASS**（1.06s；`ClientVersion=2.0.6`、`gamelink/2`、GLFILE2/GLDPAPI2 等严格断言未放宽）；`TestQA09_SecretStoreMagicSync` **PASS**。
  - `TestQA11_OfficialManifestProductionSignatureAndTamperRejection`、`TestQA11_ExtensionPackageIntegrityAndTamperRejection`（真实候选 zip 1,998,714 B/`cdb3…ff2b3`）、`TestQA11_ExtensionReleasePipelineStaticAudit` 全 **PASS**；`TestQA13_VLANHelperPolicyAndIPCCodec` **PASS**。`t8` 离线 `gamelink-extsign verify` 结果另见 §3.2。
- **归档校验**：`tests/QA-REPORT-v0.2.5.md` 仍为 **254,793 B / SHA-256 `2725944b727e6f66e4e0375085cd79e46cda1ff625349a7366cbaa8ae44e3ae8`**（与归档前 QA 报告逐字节一致，`t8` 未改）；`tests/QA-REPORT.md` 由 `t6` 定稿的 287,997 B / `22346c0049d0c6d1d43e6aa3f8866f48da7d3bf454885f9603bc4180d3f531f7` 在末尾追加 §14.11 后为 **292,637 B / SHA-256 `477c4bb9dde080be48d4d5226020e8ee3636c1c1e2862067a0b67e4e4a1a4468`**（§0–§14.10 原文未改，仅追加 t8 补充，不改 QA 独立结论）。
- **最终根质量门（文档与报告定稿后、无并发重负载）**：`pwsh -NoProfile -File scripts/check.ps1` → **exit 0**（156.2s；日志 `.tools/tmp/release-v026/root-check-final.log`）：`[ok] gofmt`、`[ok] go vet`、`[ok] go test`、`[ok] go build`；`client 34.444s`、`cmd/gamelink-client 12.734s`、`cmd/gamelink-extsign 6.150s`、`cmd/gamelink-server 7.688s`、`vlan-pack 8.812s`、`helper 16.228s`、`pkg/config 3.406s`、`server 62.477s`、`tests 141.465s`，其余 pkg `(cached)`。占位回填后仅再次运行文档自检与 QA09/QA10 静态复跑（`final-qa-static-rerun.log`），不改变上述终态计数。
- **边界**：QA09/QA10/自检只证明仓库卫生、敏感扫描、文档链接/表格/围栏与部署/版本静态一致性；不代表真实 GitHub Actions、Docker/systemd、Windows 驱动或在线 Release 已运行（§6）。

### 4.6 无 `.git` 源码副本完整 tests（最终工作树）

- **副本构建**：在最终工作树（含本报告、回填与 QA §14.11 追加）上以 `git ls-files --cached --others --exclude-standard` 逐文件复制到忽略目录 `.tools/tmp/release-v026/nogit-copy`，共 **382 个受控文件**；核对 `hasGit=False`、`hasTools=False`、`hasDist=False`、`hasAgentTeams=False`（无 `.git`/`.tools`/`dist`/`.agent-teams`/`node_modules`/密钥/日志/产物）。
- **实跑**：在副本目录以工作区 Go 工具链（`scripts/go.ps1`，GOROOT/GOPATH/GOCACHE/GOTMPDIR 指向工作区 `.tools`）执行 `go test ./tests/ -count=1 -v -timeout 30m` → **exit 0（61.3s 墙钟）：56 顶层 PASS/0 FAIL/1 设计 SKIP**，`ok tests 56.297s`（日志 `.tools/tmp/release-v026/nogit-full-tests.log`）。唯一 SKIP 为 `TestQA09_SourceCopyWithoutGit`（副本不含 `.tools` 工具链，按设计不递归）；副本内 QA09 卫生扫描 PASS（`candidates=382 textScanned=365 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=261`）；QA11 真实候选 zip 子项因副本无 `dist` 按设计 log 跳过，合成恶意包拒绝检查全 PASS；其余含 QA14×6、QA10 `version_metadata_v026`、LN-002 CLI 子进程、QA12 VLAN、QA13 helper 等全部执行通过。带 `dist` 的 WSL2 无 `.git` 快照全量/`-race` 证据继承自 `t6`（§4.2）。
- **边界**：Windows 副本无 `-race`；`t6` 的 WSL2 无 `.git` 快照全量/`-race` 证据在 `t8` 修正 `server/failframe_test.go` 之前生成；修正后文件的 Linux `-race` 由 captain 触发真实 CI 与外部复测承担（§6 第 7 项）。

## 5. 已知非阻断问题与 backlog（如实记录）

### 5.1 ImportInvite 既有身份恢复分支值拷贝未写回（既有缺陷，非 v0.2.6 回归，未修）

`client/manager_ops.go` 的 `ImportInvite` 既有身份恢复分支对值拷贝设置 `Enabled=true` 未写回；同一网络 `StopNetwork` 后再用**同一枚仍有效邀请码**调用 `ImportInvite` 可能等待恢复超时。属本版之前既有实现行为，不影响常规首次加入、`ConnectNetwork` 与自动重连；不在 v0.2.6 修复范围（`t2`/`t6` 均未改实现），建议后续版本（v0.2.7）处理。规避：恢复已有本地身份用 `network start --network ID`/重连，不要先 `StopNetwork` 再对同一有效邀请码 `ImportInvite`。详见 `tests/QA-REPORT.md` §14.8 与 `docs/release-v0.2.6.md` §5.1。

### 5.2 server 内部测试夹具 `FlushDelay=5ms` 的既有负载时序敏感性（既有测试夹具问题，非 v0.2.6 回归，未改）

- **观察**：`t8` 首次根 `scripts/check.ps1` 与桌面 CI 模拟（`go test` 含编译）并发时，`server` 包内 `TestTCPRelayReclamationOnMembershipAndNetwork/network_delete` 失败一次：`relay_test.go:856: connection closed while waiting for event EVENT_NETWORK_DELETED`（`server` 包 FAIL；同次 `tests` 包 `ok 122.364s`、`client` ok；日志 `.tools/tmp/release-v026/root-check.log`）。
- **受控对照（证明为 HEAD v0.2.5 同样存在的夹具时序敏感性，不是 LN-R025-02 回归）**：① `git show HEAD:server/conn.go` 的事件关闭路径（`enqueueClose` → `authoritative=false` → 等 `flushDelay` → `closeImmediate`）与当前逐行等价，v0.2.6 仅新增 `authoritative` 分支；② 无并发单独运行 `scripts/check.ps1` → **exit 0**（`root-check-rerun1.log`）；`TestTCPRelayReclamationOnMembershipAndNetwork -count=50` 单独运行 → **50/50 PASS**（`ok server 18.406s`，日志 `server-network-delete-c50-alone.log`）；③ 同一 12 个 CPU 忙循环进程负载下（`loadtest.ps1`）：**当前代码 49 PASS/1 FAIL（61s）**，`git archive HEAD` 导出的 v0.2.5 基线副本 **48 PASS/2 FAIL（82.8s）**，失败行完全相同（`relay_test.go:856: connection closed while waiting for event EVENT_NETWORK_DELETED`）；日志 `server-network-delete-load-current.log`、`server-network-delete-load-baseline-v025.log`。
- **根因**：`server/harness_test.go` 的既有测试夹具 `FlushDelay: 5*time.Millisecond` 远小于生产默认 75ms；CPU 争用下事件帧写出后 5ms 内未被对端消费/确认即 `closeImmediate`，客户端只见关闭码未见 `EVENT_NETWORK_DELETED`（与 LN-R025-02 同类的“事件帧固定 flush 窗口”问题，仅发生在测试夹具参数下）。生产默认 75ms 与测试包 QA 共享夹具（`t4` 已恢复生产默认）不受此 5ms 夹具影响；本机/独立 QA 的 `tests` 全量与 WSL2 `-race` 未出现该失败。
- **处置**：按 captain 审阅决定**不扩范围修改 `server/` 测试或产品代码**；`t8` 仅在报告中记录。后续 backlog（建议 v0.2.7）：把 server 内部夹具事件关闭 `FlushDelay` 提到生产默认 75ms，或对事件帧增加确认屏障/等待事件送达；不建议在最终发布前临时改动既有 server 内部测试参数。
- **CI 提示**：真实 GitHub Actions `go`/`race` job 在高负载 runner 上运行 `server` 全量理论上仍可能触发该既有低概率时序失败（与 v0.2.5 相同风险）；若发生，按上述既有夹具问题定位、重跑确认，不得误判为 v0.2.6 产品回归；`t8` 不预填 CI 结果。

### 5.3 继承的低风险产品边界

- **LN-R023-02**：Linux 上 `external_port` 落在 OS 临时端口范围时，所有者重连新建的 QUIC wildcard socket 可能抢占请求者回环监听端口（`address already in use`）；Windows 未复现。v0.2.6 运行时未改；`tests/` 与 `client/` 测试夹具已限定非临时 `[20000,29999]`；建议 `external_port` 避开临时端口范围（`docs/faq.md` G4、`docs/security.md` §7）。

### 5.4 v0.2.5 外部 Linux 复测事实（历史基线，来源：外部 `retest-report-v0.2.5.md`，经 `t7` 记录）

- **A1/A2/A4/A5/C 系统级 PASS**（A5 QA06 `-count=200/300`、QA04 `-count=300/500` 0 冲突、C systemd 实机、真实 v0.2.0 互通）；**A3.1 8 轮中 5 PASS / 3 FAIL**：第 2 轮 LN-R025-01 `PORT_CONFLICT`、LN-R025-02 失败码退化、第 8 轮 LN-R025-03 VLAN 重连 8s 超时——三者均已在 v0.2.6 修复（本机/独立 QA 证据见 §4.1/§4.2）；**B Docker BLOCKED**（测试机出口拒绝 `gcr.io`/模块代理，非产品失败）；**D/W NOT RUN**；v0.2.5 外部机仅收到 `tar.gz`，exe/`source.zip`/扩展 zip 校验 NOT RUN；v0.2.5 外部未整体全绿。**不得写成 v0.2.5 外部整体 PASS 或 v0.2.6 外部已通过。**
- **LN-R024-01 / LN-R023-01**：v0.2.6 继承未回退；因 v0.2.5 外部 A3.1 未全绿**尚未正式关闭**。关闭条件：v0.2.6 外部 A3.1 完整多轮全绿 + A3.5 QA06/QA04 `-race -count=10` + A5.1/A5.2 定向长压（`docs/server-retest-v0.2.6.md` §2 A3.6、`docs/release.md` §1.2）。

## 6. 未实跑边界（NOT RUN，不得写成已通过）

1. **真实 GitHub Actions `ci.yml` 全部 4 个 job 与 GitHub Release `v0.2.6`**：workflow 实际触发、`ubuntu-latest` `go`（gofmt/vet/`go test -count=1 ./...` 含修正后的 `server/failframe_test.go`/构建并打印 0.2.6/2.0.6 版本）、`race`（`go test -race -count=1 ./...`）、`windows-latest` `desktop`（`npm ci`/`npm test`/`npm run build`/gofmt/vet/`go test -count=1 ./...` 即 CI-01 真实回归、`wails build` 重建 exe 并上传 artifact）、`docker`（`docker build --build-arg VERSION=0.2.6` 并运行 `version`）全部 **NOT RUN**；`v0.2.6` 标签/主 Release 创建/资产上传/在线下载、扩展清单与 `ext-vlan-v1.0.0` 在线资产一致性核对**均待 captain 发布阶段实跑并回填**。本地 GOTMPDIR 清空与桌面质量门仅证明测试代码路径与本地质量门；`extension-release.yml` 在 v0.2.6 不触发。
2. **v0.2.6 外部独立 Linux/高配云主机/公网/WAN/NAT 复测**：A1–A5、B、C、D、W 全部 **NOT RUN（外部）**；A3.1 完整多轮 `-race`（至少 5 轮、建议 8 轮）、LN-R025-01/02/03 定向、A4/A5、B/C 与 v0.2.5→v0.2.6 保数据升级须按 `docs/server-retest-v0.2.6.md` 交回外部报告；Windows 原生 `-race` 未执行；WSL2 为同一开发机虚拟化 Linux，不能替代外部主机。v0.2.5 外部结果仅历史（§5.4）。
3. **Docker/systemd 0.2.6 实机**：本机无 docker CLI（QA10 记 `DOCKER-UNAVAILABLE`）与 systemd；未构建/运行 0.2.6 镜像、未验证容器健康检查/加固/卷持久化、未运行 0.2.6 systemd 服务、未实测 v0.2.5→v0.2.6 保留数据升级（B4/C-upgrade）；Linux 交叉仅证明可构建；B 阶段需可访问 `gcr.io`/模块代理或预加载镜像/缓存的主机。
4. **真实 Windows 内核/系统行为**：Wintun 0.14.1 驱动加载、`GameLink VLAN` 适配器/MTU/IPv4 生效、`GameLinkVlanHelper` 真实 SCM 安装/启动/停止/升级/卸载、UAC 弹窗/拒绝/取消、防火墙规则/网络位置实际生效与清理、服务管道 ACL 跨用户隔离、休眠/唤醒、桌面崩溃清理——全部 NOT RUN；仅 provider fake/命令生成/进程内真实命名管道与人工清单覆盖；扩展未改不降低该边界。
5. **真实双机**：两台 Windows 经中继的 VLAN IPv4 单播/子网广播/受限广播/mDNS/SSDP、实际游戏局域网发现、真实隔离与慢目标——NOT RUN（本机仅真实 server+client 进程内多实例）。
6. **真实桌面 exe/WebView2/人工 UI**：未启动 `dist/GameLink.exe`（0.2.6），未做真实窗口目视/托盘/关闭弹窗/扩展页/UAC 对话框/SmartScreen/真实 helper 端到端；exe 未签名；前端 vitest 8 文件 73 用例为 jsdom+Mock；真实集成测试是测试进程内构建并启动真实 `gamelink-server 0.2.6` 子进程 + 真实 `client.Manager`，不是 exe GUI。
7. **WSL2 `-race` 对最终修正后测试文件的复跑**：`t6` 的 WSL2 `-race` 全量与 `server -race` 105 PASS 为 `t8` 修正 `server/failframe_test.go` 之前的文件；`t8` 未在 WSL2 重跑。该修正为纯测试夹具改动且 Windows 已实跑 300+180 轮，最终 Linux `-race` 证据由真实 GitHub Actions `race` job 与外部复测承担（待回填）。
8. **外部生产私钥治理审计**：`EXT_VLAN_SIGNING_KEY` 与独立 Release 为 v0.2.5 历史已配置/已核验；v0.2.6 不重发扩展、不新增 Secret 操作；仓库分支保护/环境审批/外部泄露扫描/runner 日志脱敏的外部审计未另行执行（NOT RUN）；生产私钥内容未写入本文档/仓库/日志。
9. **归档/清单/交接最终版**：v0.2.6 源码归档、`dist/SHA256SUMS`、`dist/RETEST-HANDOFF-v0.2.6.md` 与标签/Release 由 captain 生成与冻结；本报告只记录候选 exe/扩展、清理旧 `dist/` 与实际测试结果，不内嵌归档自身哈希。

## 7. `t8` 回填记录与发布文档状态

- **`docs/final-acceptance-v0.2.6.md`（本报告，新增）**：§1–§8 为 `t8` 最终集成交付记录。
- **`docs/release.md`**：标题/候选状态更新为「`t7` 文档 + `t8` 最终集成交付，待 captain 冻结与实跑 CI/Release」；§1.1 `t8` 行、§2.2 `dist/` 清理与候选状态、§3.3 补 `t8` 最终快照实跑证据、§4.3 标记 `t8` 已执行并记录结果、§5/§7 状态与链接回填；新增 §4.3.1 记录 `server/failframe_test.go` 丢包夹具修正与 §5.2 既有夹具敏感性说明。CI/Release 仍标 `⏳ 待 captain`，不预填。
- **`docs/release-v0.2.6.md`**：顶部发布状态、§2.1 产物表（exe 候选/`dist` 清理/归档由 captain 生成/本报告已产出）、§4.2 增加 `t8` 最终集成复跑与夹具修正、§4.3 边界、§6 链接修正与 `t7` 遗留重复「（待 `release-v026`）」清理。
- **`docs/server-retest-v0.2.6.md`**：§6 相关文档链接更新为本报告已产出（去掉待产出/重复占位）；任务书测试内容与资产清单未改。
- **`README.md`**：文档索引 `final-acceptance-v0.2.6.md` 链接与说明更新为已产出（候选/待 captain 冻结发布口径）。
- **`docs/development.md`**：文档树/职责/任务表/验证边界中 `t8` 状态回填为已交付，链接本报告与 `release.md` §4.3；仍标明 CI/Release/外部 NOT RUN。
- **`tests/QA-REPORT.md`**：仅末尾追加 `§14.11 t8/release-v026 最终集成补充（append-only；不改 QA 结论）`，记录集成期新发现并修复的 `server/failframe_test.go` 夹具误报与 `t8` 复跑摘要；`§14.0–§14.10` 与 `tests/QA-REPORT-v0.2.5.md` 逐字节不变。
- **`server/failframe_test.go`**：`t8` 唯一修改的测试文件（§4.3，经 captain 授权）。
- `t8` 未改：产品代码（`client/`、`server/`、`cmd/`、`desktop/`、`pkg/`、`extensions/` 的非测试源码）、部署模板、工作流、`go.mod/go.sum`、扩展清单/zip、`docs/protocol.md` 等 `t7` 已定稿技术文档（本报告不重写其内容）。

## 8. t8 提交记录与验收对照

- **提交范围**：`t8` 将 `t1`–`t7` 的 74 个工作树改动/新增文件 + 本报告 + `t8` 的 `server/failframe_test.go` 夹具修正 + 上述文档回填/QA 追加，一次性提交到 `main`（不 tag、不推送、不写 Secret、不触发 workflow、不创建 Release）；提交后工作树干净（`git status --short` 无受控改动/未跟踪受控文件；`.agent-teams/`、`.tools/`、`dist/` 为忽略目录）。最终 commit 哈希见交付报告/captain 记录。
- **验收对照**：

| 验收要求 | `t8` 结果 |
|---|---|
| 全量差异/安全审查 `v0.2.5..HEAD`：仅含 CI-01、LN-R025-01/02/03 修复、必要客户端兜底分类、QA 夹具/报告、版本元数据/断言、文档；无意外业务改动/无弱化/无私钥凭据/无本机绝对路径入库 | ✅ §2（75 文件按域审查；`pkg/**`/`extensions/**`/`go.mod`/`go.sum`/工作流行为零非预期改动；扫描无新增本机绝对路径/真实密钥） |
| 协议仍 `gamelink/2`、扩展 `virtual-lan 1.0.0` 及签名 manifest/Release 不变（819 B/`54cdf96a…bfb8a3`、zip 1,998,714 B/`cdb3…ff2b3`、不重发） | ✅ §2.2/§3.2（清单与 zip 哈希实测一致、离线验签通过、`extensions/**` 零 diff、不触发扩展发布） |
| 版本 server/desktop 0.2.6、client/CLI 2.0.6、Docker/CI ARG 0.2.6、历史归档/报告/CLI VLAN 文档/任务书完整资产与 Docker 建议 | ✅ §3.4、§2.1、§4.5（版本/部署断言与文档自检/QA10 通过；v0.2.5 归档注记与 `QA-REPORT-v0.2.5.md` 逐字节归档保留） |
| 根/桌面 `check.ps1`、桌面无缓存 Go、GOTMPDIR 清空桌面 `go test -count=1 ./...`（CI-01，无残留） | ✅ §4.1/§4.4（根 check 串行 exit 0；桌面 check exit 0；GOTMPDIR 清空桌面 28 PASS/0 FAIL，3 真实集成 PASS，残留 0） |
| `tests -count=2 -shuffle=on`、QA06 `-count=200`、QA04 `-count=300/500`、端口/VLAN/失败帧定向多轮、QA09/QA10/SecretStoreMagicSync/OldVersionIncompatible | ✅ §4.1/§4.5/§4.6（修正夹具后全量 114 PASS/0 FAIL；QA06 200 PASS；QA04 300/500 exit 0/500 PASS 0 冲突超时；定向全绿；QA09/QA10 等最终复跑结果见 §4.5） |
| 无 `.git` 副本完整 tests、Linux 交叉 build/vet/test -c、exe/README/zip/manifest 核对、无 `gamelink-desktop-it-server-*` 残留 | ✅ §4.6/§4.1/§3.1/§3.2（副本完整 tests 结果见 §4.6；Linux amd64/arm64 build/vet 0、14 ELF 测试二进制；残留 0） |
| 清理 `dist/` 旧 v0.2.5 源码归档/旧 SHA256SUMS/旧交接（保留新 exe 与 `dist/extensions`，不删 `dist/extensions`） | ✅ §3.3（旧 4 文件删除；保留 `GameLink.exe` 16,536,576 B/`b3f507c2…b24e24` 与扩展 zip 1,998,714 B/`cdb3…ff2b3`；v0.2.6 归档/SHA256SUMS/交接留 captain 生成） |
| `docs/final-acceptance-v0.2.6.md`、回填 release.md/release-v0.2.6.md/README/development/QA/任务书、自检/QA09/10 | ✅ 本报告；回填见 §7；最终文档定稿后自检/QA09/QA10 实际结果见 §4.5（均通过后提交） |
| 提交全部最终改动到 `main`，工作区干净；不 tag/不 push/不写 secret/不触发 workflow/不创建 Release | ✅ 见交付报告（commit、工作树状态）；CI/Release 由 captain 发布阶段执行并回填 |

## 9. captain 冻结与 GitHub 发布清单（交接，未预填通过）

1. **复核与冻结**：审阅 `t8` 最终提交（重点：`server/failframe_test.go` 的测试夹具修正 §4.3、本报告、`dist/` 清理结果、`docs/release.md` 等回填）；确认 `git status` 干净、`git diff e8b42d7..HEAD --name-only` 仅上述受控文件、`pkg/**`/`extensions/**`/依赖零变更；在最终提交上生成 `dist/game-link-v0.2.6-source.tar.gz`/`.zip`（顶层 `game-link-0.2.6/`，仅受控文件，无 `.git`/`.tools`/`dist`/`node_modules`/密钥/日志/产物）、`dist/SHA256SUMS`（三行主资产：`GameLink.exe` + 两源码归档；不列扩展 zip）、`dist/RETEST-HANDOFF-v0.2.6.md`；核对 `dist/GameLink.exe`=16,536,576 B/`b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`、`dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`=1,998,714 B/`cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`、`extensions/manifest.json`=819 B/`54cdf96a3f5bae099d7ef58068fb6006f20a910f3fa5db5afc06ccaef3bfb8a3`。
2. **真实 GitHub Actions 全部 job 实跑并核验**（注解标签 `v0.2.6` 推送 `main`/标签触发或 `workflow_dispatch`）：
   - `go`（ubuntu-latest）：gofmt、`go vet ./...`、`go test -count=1 ./...`（含修正后的 `TestFailCloseTokenFallbackWhenFrameUndelivered`/`TestFailClose*`，以及 `tests` 包 QA09/QA10/QA11/QA14；`TestQA09_SourceCopyWithoutGit` 在 runner 有工具链时应实际执行副本嵌套 `go test`）、`go build -trimpath`、`./bin/gamelink-server version`→`gamelink-server 0.2.6 (protocol v2)`、`./bin/gamelink-client version`→`gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)`。
   - `race`（ubuntu-latest）：`go test -race -count=1 ./...` 全绿、0 DATA RACE（Linux 真实 `-race` 对最终修正后文件的验证；若遇 §5.2 既有夹具低概率时序失败，按既有问题记录并重跑，不误判为产品回归）。
   - `desktop`（windows-latest）：`npm ci`、`npm test`（8 文件 73 用例）、`npm run build`；gofmt/vet/`go test -count=1 ./...`（**CI-01 真实回归重点：未设 `GOTMPDIR` 时 3 个真实集成找到自构建 `gamelink-server.exe` 并通过、无 `gamelink-desktop-it-server-*` 残留**）；`wails build -clean ...` 重建 exe、复制 `dist/GameLink.exe` 并上传 `GameLink-windows-x64-unsigned` artifact；记录 CI 重建 exe 的 SHA-256 并与本地候选 `b3f507c2…b24e24` 对照（如因 wails 非确定性导致差异，记录真实值并在发布说明披露，不无说明替换）。
   - `docker`（ubuntu-latest）：`docker build --build-arg VERSION=0.2.6 -f deploy/Dockerfile`、`docker run --rm gamelink-server:ci version`→`0.2.6`；如失败保留日志并修复/重跑。
   - 回填 CI run URL/run id/各 job 结论到本报告 §4.3/§4.5、`docs/release.md`、`docs/release-v0.2.6.md`；**不把未实际通过的 job 写成通过**。
3. **标签与主 Release**：创建 annotated `v0.2.6` 标签并推送；创建 GitHub Release `v0.2.6`（标题/说明含版本 `0.2.6`/`2.0.6`、协议 `gamelink/2`、修复摘要、校验值与 NOT RUN 边界），上传 `GameLink.exe`、`game-link-v0.2.6-source.tar.gz`、`game-link-v0.2.6-source.zip`、`SHA256SUMS`、`RETEST-HANDOFF-v0.2.6.md`；下载核对资产 size/SHA-256 与 `dist/SHA256SUMS` 一致、归档顶层/受控文件符合预期、无密钥/日志/本机路径。
4. **扩展资产**：核对独立 Release `ext-vlan-v1.0.0` 在线资产（zip 1,998,714 B/`cdb3…ff2b3`、`extensions-manifest.json` 819 B/`54cdf96a…bfb8a3`、`min 0.2.5`）与 `extensions/manifest.json` 一致；**v0.2.6 不重签、不重发、不触发 `extension-release.yml`**；复测包附扩展 zip 副本供离线核对。
5. **外部交付**：向外部测试方交付 `docs/server-retest-v0.2.6.md` + 主 Release 全部资产 + 扩展 zip 副本（可选附带 `retest-report-v0.2.5.md` 历史基线）；交回 `retest-report-v0.2.6.md` 前不宣称外部通过、不正式关闭 LN-R025-01/02/03、LN-R024-01、LN-R023-01；Windows 人工清单（Wintun/SCM/UAC/防火墙/双机/休眠/真实 exe）按 `extensions/virtual-lan/docs/MANUAL_VERIFICATION.md` 与任务书执行并记录。
6. **冻结后**：如需补记 CI/Release/外部结果，仅以追加证据方式回填（不改历史结论与已验证文件哈希）；最终交付状态以 `git` 标签 `v0.2.6`、GitHub Actions/Releases 实际记录与 `dist/SHA256SUMS` 为准。

---

*报告结束（v0.2.6，`t8/release-v026`，2026-12-27 Asia/Shanghai）。实现 `t1`–`t5`、独立 QA `t6`、文档 `t7` 的结论分别见各自交接与 `tests/QA-REPORT.md` §14、`docs/release-v0.2.6.md`；本报告为最终集成方 `t8` 的审查/复跑/回填记录；真实 GitHub Actions 与 Release `v0.2.6` 由 captain 发布阶段实跑核验并回填，截至本报告定稿为 NOT RUN。*
