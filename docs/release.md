# Game Link（鸽链）发布清单与发布说明（v0.2.5）

> **当前版本**：`0.2.5`（**功能版本**：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍为 `gamelink/2`；服务端 `0.2.5`、桌面 `0.2.5`、客户端核心/CLI `2.0.5`）　**日期**：2026-12-27（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是 v0.2.5 的**发布清单**：汇总本版范围、交付物与校验值位置、构建/使用/发布命令、已执行 QA/自检证据、未实跑边界、已知限制与发布检查表。简版发布与升级指南见 [`release-v0.2.5.md`](release-v0.2.5.md)；用户手册见 [`extensions-vlan-guide.md`](extensions-vlan-guide.md)；Linux 聚焦复测任务书见 [`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)；技术契约见 [`extensions.md`](extensions.md)、[`virtual-lan.md`](virtual-lan.md)、[`protocol.md`](protocol.md)、[`client-v2-api.md`](client-v2-api.md) §20；独立 QA 报告见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13（§0–§12 为 v0.2.4 及更早历史原文，完整归档 [`tests/QA-REPORT-v0.2.4.md`](../tests/QA-REPORT-v0.2.4.md)）。
>
> **最终验收与发布状态**：`t11/release-v025` 最终集成已完成，[`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md) 给出 PASS（本 Windows 开发机可执行范围 + 继承的 WSL2 Linux 真实 `-race`/独立 QA 范围 + 离线/本地发布物一致性）。captain 已完成本地冻结与真实 GitHub 发布：annotated `v0.2.5` 标签、`main`/标签推送、主程序 GitHub Release `v0.2.5` 上传、源码归档/新版 `dist/SHA256SUMS`/`dist/RETEST-HANDOFF-v0.2.5.md` 冻结；`EXT_VLAN_SIGNING_KEY` Secret 已配置，`extension-release.yml` 的 dry-run（run `51997185065`）与正式运行（run `51997467696`）均 **success**，独立 Release `ext-vlan-v1.0.0` 已发布（`gamelink-ext-virtual-lan-1.0.0.zip` 1,998,714 B / `cdb3cd3d…ff2b3` 与 `extensions-manifest.json` 819 B），`github-actions[bot]` 已将重签的 `extensions/manifest.json` 提交到 `main`（`9e9f5ab`，签名 `fb70f2c5…cca03`）；captain 在线拉取 raw `main` 清单（SHA-256 `54cdf96a…bfb8a3`）并下载 Release 资产，以内嵌生产公钥验签/包校验通过。**仍为 NOT RUN**：真实 Wintun/SCM/UAC/防火墙/网络位置生效/双机发现/休眠、真实 exe/WebView2 人工交互、外部独立 Linux/云主机/Docker/systemd 实机与 v0.2.4→v0.2.5 升级、Windows 原生 `-race`、外部 LN-R024-01 复测。本文与最终验收报告不把这些未实跑项写成已通过。
>
> **归档自身哈希不内嵌**：`dist/game-link-v0.2.5-source.tar.gz`/`.zip`、新版 `dist/SHA256SUMS` 与 `dist/RETEST-HANDOFF-v0.2.5.md` 已由 captain 在最终发布提交上重新生成并冻结（t11 交付候选之后的最终发布版本）；归档自身哈希只写入 `dist/SHA256SUMS` 与交接说明，不写入会被打进同一归档的本文档或其它当前文档。`dist/SHA256SUMS` 已是冻结的 v0.2.5 发布值（三行：`GameLink.exe` + 两份源码归档；扩展 zip 由受签名清单 `extensions/manifest.json` 固定，属独立 Release `ext-vlan-v1.0.0`，不列入主校验清单），**不再含 v0.2.4 旧值**；实际哈希/受控文件数/最终提交见 `dist/SHA256SUMS` 与 `dist/RETEST-HANDOFF-v0.2.5.md`（本文件不内嵌）。
>
> **历史版本**：v0.2.4 的发布说明、最终验收报告与复测任务书原文归档于 [`release-v0.2.4.md`](release-v0.2.4.md)、[`final-acceptance-v0.2.4.md`](final-acceptance-v0.2.4.md)、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（顶部均已加 v0.2.5 历史注记）；v0.2.3/v0.2.2/v0.2.1/v0.2.0/v0.1.x 的发布、验收与复测文档保留原文并带历史注记，其版本号、哈希、结论与验证数字**不适用于 v0.2.5**。独立 QA 旧报告归档于 `tests/QA-REPORT-v0.2.4.md`（222,607 字节，SHA-256 `A356927408B27F28825E90B7B880773B708A6E13C7C1AE686B5B003C879821B1`，与修改前当前报告逐字节一致）及更早的 `QA-REPORT-v0.2.3.md` 等。

## 1. 发布摘要

### 1.1 本版范围与交付方

v0.2.5 是 v0.2.4 之后的**功能版本**；协议常量保持 `gamelink/2`（`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`），`GLI2` 邀请码、配置/状态 `version: 2`、`GLFILE2` 测试回退容器、`GLDPAPI2` Windows 生产密文、Docker `8443/udp` 与 systemd `443/udp` 默认端口均不变。

| 交付 | 任务 | 摘要 |
|---|---|---|
| 协议/共享契约 | `t1/vlan-protocol-contract` | 可选能力 `"vlan"`；`CAPABILITY_QUERY 0x20`、VLAN 消息 `0x21..0x27`（响应 `0xA1..0xA7`）、`EVENT_VLAN_STATE 0x48`；VLAN 数据报 kind=2（40 字节头/分片/重组）、IPv4 解析/分类、`state_file` v2 可选 `vlan`、IPC 帧与 JSON、`pkg/extmanifest` 清单/包校验。契约：[`protocol.md`](protocol.md)、[`protocol-v2-notes.md`](protocol-v2-notes.md) §12、[`extensions.md`](extensions.md)、[`virtual-lan.md`](virtual-lan.md) |
| 官方扩展签名/发布流水线 | `t2/extension-release-pipeline` | 生产 Ed25519 密钥对；公钥写入 `pkg/extmanifest/official_key.go`（`OfficialPublicKeyHex=5badfdb4…31ddaa`）；私钥仅存被忽略的 `.tools/keys/` 与 GitHub Secret；`cmd/gamelink-extsign`（keygen/sign/verify，从不打印密钥）；已签 `extensions/manifest.json`、3 份 schema、`extensions/README.md`；`.github/workflows/extension-release.yml`（`workflow_dispatch`）；`scripts/extension-release-local.ps1` |
| 服务端 VLAN | `t3/server-vlan-v025` | 服务端 `0.2.5`；默认启用可选 VLAN；房间/租约控制面/权限/校验/全局单房间；`state_file` v2 可选 `vlan` 持久化与不变量；IPv4 单播/子网广播/受限广播/组播房间内转发、隔离、入向限速、有界重组；旧端口映射/邀请/角色/锁/配额不变 |
| 客户端核心 VLAN/扩展 API | `t4/client-vlan-core-v025` | 客户端核心/CLI `2.0.5`；能力查询/旧服务端非致命回退；VLAN 状态/事件与房间/租约 API；QUIC DATAGRAM 覆盖层发送/重组/回调；13 个 VLAN 错误码中文映射；`docs/client-v2-api.md` §20 |
| Windows helper/服务 | `t5/vlan-helper-windows-v025` | `extensions/virtual-lan/`（35 个新增文件）：`gamelink-vlan-helper.exe`（`GameLinkVlanHelper`）、受限命名管道、Wintun L3 TUN、静态 IPv4/MTU/跃点/gateway=none、禁 IPv6 绑定、Private 网络位置 + `GameLink-VLAN-*` 规则、UAC 安装/更新/回滚/卸载、休眠/健康恢复、孤儿清理、确定性打包、人工清单 M1–M8 与只读收集脚本 |
| 静态界面文案精简 | `t6/ui-copy-v025` | 16 个既有 UI 源文件精简说明文案与非错误 toast；日志/错误/诊断原文与全部安全/不可逆确认保留；同步 7 处非错误 toast 前端测试期望 |
| 桌面扩展管理/扩展页/helper 集成 | `t7/desktop-extension-v025` | 扩展管理器（官方清单验签、下载校验、原子安装/更新/回滚/卸载、状态、原样日志）、helper 编排器/Windows 运行时、扩展页与 VLAN UI、Wails/TS/Mock 同步、`0.2.5` 重建单 exe、`desktop/README.md` |
| LN-R024-01 测试同步修复 | `t8/lnr02401-test-sync` | 仅改 `tests/`：交叉客户端测试在锁/启停、加入/改角色/预检/踢出后等待 actor 自己的公开快照满足完整条件再断言；修复 QA05 TCP 回环监听就绪窗口；未改产品/客户端运行时、未弱化断言 |
| 独立 QA | `t9/qa-v025` | 仅改 `tests/`：同步 QA09/QA10/版本断言；新增 QA11（扩展安全/流水线静态审计）、QA12（真实 server+client VLAN）、QA13（helper 导出策略/IPC/命令/防火墙/安装核对）；归档 v0.2.4 报告并追加 §13；结论 PASS（本机可执行范围 + WSL2 Linux 真实 race + 离线/本地发布物一致性），无阻断产品缺陷 |
| 文档 | `t10/docs-v025` | 当前文档升至 v0.2.5/2.0.5；新增用户手册、本发布说明/清单、Linux 复测任务书；v0.2.4 及更早历史注记；自检 + QA09/QA10 复跑；不改代码/测试/部署/desktop README/技术契约 |
| 最终集成与发布候选 | `t11/release-v025`（**已完成**，见 §4.3 与 [`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md)） | 差异/安全审计、最终快照复跑、`dist/` 清理与候选生成（源码归档、`SHA256SUMS`、交接说明）、`final-acceptance-v0.2.5.md`、回填本文档与最终提交；captain 冻结/发布（未执行） |

### 1.2 缺陷/修复与继承状态

| 编号 | 性质 | v0.2.5 状态 |
|---|---|---|
| **LN-R024-01** | 测试同步缺陷（`tests/`；非产品缺陷） | **候选修复**：QA06 等交叉客户端测试等待 actor 自己的公开快照（完整锁级别/actor/enabled/offline；解锁后 `lock=nil && disabled && offline`）再断言；新增 `qaWaitTunnelAdminLock`/`qaWaitTunnelHostLock`/`qaWaitTunnelUnlockedDisabled`/`qaWaitSnapshotView`/`qaDialTCPReady` 等，并补齐 joinWith/setRole、QA08、QA01 预检、QA03 KickMember、QA05 TCP 监听就绪窗口。Windows QA06 `-count=200` **200/200 PASS**、QA04 `-count=300/500` PASS；WSL2 Linux QA06 200/200、QA04 50/50、全量 race/race+shuffle PASS、0 DATA RACE；独立 QA 在集成树复跑一致。**外部独立主机复测仍是最终关闭依据**（[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md) A5/A3） |
| **LN-R023-02** | 低风险产品边界/已知限制（v0.2.4 记录，运行时未改） | **继承未修复**：Linux 上 `external_port` 落在 OS 临时端口范围时，所有者重连新建的 QUIC wildcard socket 可能抢占请求者回环监听端口（`address already in use`）；Windows 未复现。v0.2.5 未改旧端口映射数据面；建议 `external_port` 避开临时范围。详见 [`faq.md`](faq.md) G4、[`security.md`](security.md) §7、[`release-v0.2.4.md`](release-v0.2.4.md) §6 |
| **LN-R023-01** | 测试夹具端口分配缺陷（v0.2.4 修复，`tests/`） | v0.2.5 继承 `qaTestPorts` 分配器与同步屏障；集成树 QA04 `-count=300/500`、WSL2 `-race` 全过；外部复测仍按新任务书 |
| **LN-R022-01 / LN-R021-01 / LN-001 / LN-002 / LN-003** | 既有客户端/测试修复 | v0.2.5 未回退；`client/` 既有中继/重连语义未改（新增 VLAN 通道与 API）。v0.2.3 外部关闭证据仅历史；v0.2.5 完整 `-race`/压力回归由本机范围与外部任务书覆盖 |

### 1.3 版本字符串

| 组件 | v0.2.5 值 | 核对位置 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.2.5 (protocol v2)` | `cmd/gamelink-server/main.go` `defaultVersion="0.2.5"`；`deploy/Dockerfile ARG VERSION=0.2.5`；`.github/workflows/ci.yml --build-arg VERSION=0.2.5`；QA10 `version_metadata_v025` |
| `gamelink-client`（核心/CLI） | `2.0.5`、`gamelink/2`、ALPN `gamelink/2`；HELLO 客户端版本 `2.0.5` 并发送 `capabilities:["vlan"]` | `client.ClientVersion`；CLI 文本/JSON/`--help` banner `v0.2.5`；`client-v2-api.md` §20 |
| `GameLink.exe` | PE `FileVersion`/`ProductVersion=0.2.5`、固定 `0.2.5.0`；`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端` | `desktop/backend.go appVersion`、`wails.json productVersion`、`build/windows/info.json`、`frontend/package.json`/`package-lock.json`、`desktop/README.md` §1/§5 |
| 扩展 `virtual-lan` | `1.0.0`；helper `1.0.0`；服务 `GameLinkVlanHelper`；适配器 `GameLink VLAN`；Release `ext-vlan-v1.0.0`；资产 `gamelink-ext-virtual-lan-1.0.0.zip` | `extensions/virtual-lan/extension.json`、`extensions/manifest.json`、`extensions/README.md` |
| 协议/数据格式 | `ProtocolVersion=2`、`ALPN=gamelink/2`、`DatagramVersion=2`、`ConfigVersion=StateVersion=2`、`GLI2`、`GLFILE2`、`GLDPAPI2` | QA09 `SecretStoreMagicSync`、QA10 断言、`protocol.md` |

### 1.4 升级兼容性

- **v0.2.0/v0.2.1/v0.2.2/v0.2.3/v0.2.4 → v0.2.5：兼容的保数据升级**。保留 v2 配置、证书/私钥、`state_file`、客户端数据（`config.json`/`state.json`/`secrets.dat`/`desktop.json`）；无需重新 `init`、清空数据、轮换证书/建房密钥或重新分发仍有效的邀请码；沿用原证书则指纹不变。v0.2.4 状态文件（无 `vlan`）被 v0.2.5 正常加载为无 VLAN 数据；创建房间/租约后才写入可选 `vlan`。服务端/客户端一起替换到 `0.2.5`/`2.0.5`/`0.2.5`。
- **启用 VLAN 需两端 ≥0.2.5**：旧服务端不支持时扩展页提示「需要升级服务端」并拒绝启用，既有端口映射继续可用；旧客户端连新服务端行为不变。扩展启用还要求桌面 `≥ min_client_version=0.2.5`、平台 `windows`。
- **降级警告**：v0.2.4 及更旧服务端读取含 `vlan` 的新状态文件会忽略未知字段并在下次保存时丢弃 VLAN 房间/租约；回退前备份并接受 VLAN 数据丢失。协议/旧端口映射/邀请/角色/锁/配额不受影响。
- **v0.1.x 仍不兼容**：必须备份归档旧数据 → 用 v0.2.5 全新 `init` → 清空旧客户端数据 → 重建网络与 `GLI2` 邀请码；详见 [`deploy-docker.md`](deploy-docker.md) 第 10.4 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.4 节与 [`release-v0.2.5.md`](release-v0.2.5.md) §1.3。
- **外部保数据升级实测**：v0.2.0→v0.2.3 的 B4/C-upgrade 仅历史证据；v0.2.4→v0.2.5 实机升级冒烟/外部复测尚未执行（见 §5 与复测任务书 A4/B/C）；本机自动化以状态加载/重启/恢复测试覆盖兼容性。

## 2. 交付物清单

### 2.1 源码（版本库内；按 `git status` 范围概览）

- **共享/工具**：`pkg/protocol/vlan*.go`（`vlan.go`、`vlan_messages.go`、`vlan_datagram.go`、`vlan_ipv4.go`、`vlan_ipc.go` 及测试）；`pkg/extmanifest/`（清单/签名/规范化/包校验/生产公钥常量/测试）；`pkg/config/state.go`（`PersistedVLAN`/`VLAN *PersistedVLAN`）与 `state_vlan_test.go`；`cmd/gamelink-extsign/`。
- **服务端**：`server/vlan.go`、`server/vlan_control.go`、`server/vlan_datapath.go` 及 `vlan*_test.go`；`server/conn.go`、`server.go`、`state.go`、`model.go`、`network.go`、`member.go`、`udp.go` 等接线；`cmd/gamelink-server` 版本 `0.2.5`；`deploy/Dockerfile ARG VERSION=0.2.5`、`.github/workflows/ci.yml`。
- **客户端核心/CLI**：`client/vlan*.go`（`vlan.go`、`vlan_state.go`、`vlan_data.go` 与单元/真实服务端集成/旧服务端仿制/CLI 端到端测试）；`client` 状态/会话/控制/成员/中继接线与 `ClientVersion=2.0.5`；`cmd/gamelink-client` 版本/帮助/JSON `2.0.5`；`docs/client-v2-api.md` §20（client-dev 维护，docs-v025 未改）。
- **扩展（`extensions/virtual-lan/`）**：`cmd/gamelink-vlan-helper/`、`helper/`（`engine.go`、`ipc.go`、`pipe_windows.go`、`wintun_windows.go`、`netconfig.go`、`firewall.go`、`install.go`、`installenv_windows.go`、`platform_windows.go`/`platform_other.go`、`svc_windows.go`、`exec_windows.go` 及测试）、`cmd/vlan-pack/`、`scripts/build-package.ps1`、`scripts/manual-verify.ps1`、`extension.json`、`packaging/README.txt`、`third_party/`、`README.md`、`docs/MANUAL_VERIFICATION.md`。
- **官方扩展目录/发布**：`extensions/README.md`、`extensions/manifest.json`（已签名）、`extensions/schema/*.json`（3 份）、`.github/workflows/extension-release.yml`、`scripts/extension-release-local.ps1`。
- **桌面（`desktop/`）**：`ext_types.go`、`ext_manager.go`（+测试/测试工具）、`vlan_ipc.go`、`vlan_orchestrator.go`、`vlan_runtime_windows.go`/`vlan_runtime_other.go`、`live_extensions.go`、`app_extensions.go`、`backend.go`/`live_backend.go` 接线；前端 `pages/ExtensionsPage.tsx`、`features/extensions/VLANRoomModal.tsx`、`lib/vlan.ts`、`styles/extensions.css`、`styles/index.css`、`Sidebar.tsx`、`App.tsx`、`api/types.ts`、`api/wails/bridge.ts`、`api/mock/{bridge,seed}.ts`、`test/extensions.test.tsx`、`test/app.test.tsx`、16 个 UI 文案文件；版本元数据 `wails.json`、`build/windows/info.json`、`package.json`/`package-lock.json`、`backend.go`；`desktop/README.md`（desktop 维护）。
- **测试/QA**：`tests/qa_v025_extension_test.go`、`tests/qa_v025_vlan_test.go`、`tests/qa_v025_helper_test.go`；QA09/QA10/版本/通用断言同步；t8 的 LN-R024-01 同步修改（`qa_locks_quota_test.go`、`qa_profile_tray_test.go`、`qa_permissions_test.go`、`qa_fingerprint_test.go`、`qa_relay_test.go`、`qa_harness_test.go`）；`tests/QA-REPORT.md`（仅标题/指引更新并追加 §13）与归档 `tests/QA-REPORT-v0.2.4.md`（222,607 B）。
- **文档（`t10/docs-v025`）**：`README.md`、`SECURITY.md`、`docs/architecture.md`、`docs/development.md`、`docs/security.md`、`docs/faq.md`、`docs/deploy-docker.md`、`docs/deploy-systemd.md` 升至 v0.2.5；新增 `docs/extensions-vlan-guide.md`、`docs/release-v0.2.5.md`、`docs/server-retest-v0.2.5.md`；重写 `docs/release.md`（本文件）；为 `docs/release-v0.2.4.md`、`docs/final-acceptance-v0.2.4.md`、`docs/server-retest-v0.2.4.md` 及更早相关文档补充/更新历史注记。详见 §4。

### 2.2 候选产物与校验值位置

| 产物 | 位置 | 大小（字节） | SHA-256（实测） | 冻结/发布状态 |
|---|---|---|---|---|
| Windows 桌面客户端 | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe`（字节一致，mtime `2026-12-27 01:43:30 +08:00`） | **16,531,968**（15.77 MB） | `e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3` | 已冻结并作为主程序 GitHub Release `v0.2.5` 资产发布；`t7` 重建、QA 只读复核；**未启动 exe、未签名** |
| 官方扩展包 | `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（不提交） | **1,998,714** | `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3` | 已由真实 GitHub Actions 正式运行构建/签名/上传独立 Release `ext-vlan-v1.0.0`；captain 在线下载核对大小/SHA-256 一致并验签通过；与本地确定性候选一致 |
| 已签名清单 | `extensions/manifest.json`（仓库 `main` 已签名） | 819 B | 签名 `fb70f2c5…cca03`；生产公钥 `5badfdb4c935ba3ce9dab8a367248d816db691e796635cad44ef255d1931ddaa` | `github-actions[bot]` 已提交到 `main`（`9e9f5ab`）；`VerifyOfficial` 通过；captain 在线获取 raw `main` 清单（SHA-256 `54cdf96a…bfb8a3`）并用内嵌生产公钥验签/包校验通过 |
| 源码归档/`SHA256SUMS` | `dist/game-link-v0.2.5-source.tar.gz`、`.zip`、`dist/SHA256SUMS` | 见 `dist/SHA256SUMS`/`RETEST-HANDOFF-v0.2.5.md`（归档哈希不内嵌文档） | 三行：exe + 两份归档；**以实际文件与 `dist/SHA256SUMS` 为准** | captain 已在最终发布提交上重新生成并冻结 v0.2.5 源码归档/新版 `SHA256SUMS`/交接说明（顶层 `game-link-0.2.5/`），随主程序 GitHub Release `v0.2.5` 上传；扩展 zip 独立由已签名清单固定、属 `ext-vlan-v1.0.0`，不列入主校验 |
| 最终验收报告 | [`docs/final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md) | — | — | **`t11` 已产出，captain 已追加冻结/GitHub 实跑注记**：PASS（本机 + 继承 WSL2/QA + 离线/本地范围）；真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2、外部 Linux/公网、Docker/systemd 实机、Windows 原生 `-race` 仍 NOT RUN |
| Linux 复测交接 | `server-retest-v0.2.5.md` 与 `dist/RETEST-HANDOFF-v0.2.5.md` | — | 见交接说明 | 任务书已产出；captain 已生成最终 `RETEST-HANDOFF-v0.2.5.md` 并随主程序 Release 交付外部测试；外部复测报告待交回 |

校验命令（Windows PowerShell）：

```powershell
Get-FileHash dist\GameLink.exe,dist\extensions\gamelink-ext-virtual-lan-1.0.0.zip -Algorithm SHA256
(Get-Item dist\GameLink.exe).Length; (Get-Item dist\extensions\gamelink-ext-virtual-lan-1.0.0.zip).Length
# exe 期望 e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3 / 16531968
# zip 期望 cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3 / 1998714
```

### 2.3 服务端/CLI 构建（仓库不随附预编译 Linux 二进制）

```bash
# Linux/macOS（Go 1.27.5）
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/gamelink-server ./cmd/gamelink-server
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version     # gamelink-server 0.2.5 (protocol v2)
./bin/gamelink-client version     # gamelink-client 2.0.5 (gamelink/2, ALPN gamelink/2)

# 扩展 helper/候选包（Windows；确定性打包，输出 OUT_SIZE/OUT_SHA256）
pwsh -NoProfile -File extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0 -OutFile dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip
```

> Docker 镜像构建见 [`deploy-docker.md`](deploy-docker.md)（`ARG VERSION=0.2.5`）；systemd 安装见 [`deploy-systemd.md`](deploy-systemd.md)。桌面重建见 [`desktop/README.md`](../desktop/README.md) §2：`pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall`（重建后须同步大小/SHA-256 到当前文档）。

## 3. 构建、测试与运行命令

### 3.1 质量门与测试（Windows 开发机，仓库根）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File scripts/check.ps1                  # 根：gofmt / go vet / go test ./... / go build
pwsh -NoProfile -File desktop/scripts/check.ps1          # 桌面：tsc / vitest / vite build / Go gofmt+vet+test
cd desktop; pwsh -NoProfile -File ..\scripts\go.ps1 test ./... -count=1 -v; cd ..
pwsh -NoProfile -File scripts/go.ps1 test ./pkg/extmanifest/... ./cmd/gamelink-extsign/... -count=1
pwsh -NoProfile -File scripts/go.ps1 test ./extensions/virtual-lan/... -count=1
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA09_|^TestQA10_' -count=1 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA1[123]_' -count=10 -shuffle=on
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on
```

### 3.2 使用入口（详见用户/部署文档）

- 服务端升级：Docker/systemd 保留 v2 数据替换到 `0.2.5`（[`deploy-docker.md`](deploy-docker.md) §10.3、[`deploy-systemd.md`](deploy-systemd.md) §10.3）。
- 桌面/扩展/VLAN：先读 [`extensions-vlan-guide.md`](extensions-vlan-guide.md)；真实环境人工步骤见 [`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)。
- 扩展发布/离线验签：`pwsh -NoProfile -File scripts/extension-release-local.ps1 -SkipBuild`、`cmd/gamelink-extsign verify -in extensions/manifest.json -asset dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip -json`；CI 真实运行由 captain 触发（[`extensions/README.md`](../extensions/README.md)）。

### 3.3 已执行的验证证据（v0.2.5；来源 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13）

| 项目 | 结果（实跑） |
|---|---|
| 根 `scripts/check.ps1`（最终树） | **exit 0**：gofmt ok、vet ok、`go test ./...` ok（tests 96.815s）、go build ok；墙钟 105.39s |
| 桌面 `desktop/scripts/check.ps1` + 无缓存 Go | **exit 0 / 0 FAIL**：tsc、vitest **8 文件 / 72 用例**（含 `extensions.test.tsx` 5 用例）、vite production build；Go **28 顶层 PASS**（`TestExtensionRefreshManifestVerifiesOfficialSignature`、`TestExtensionInstallRejectsBadPackages`、`TestExtensionInstallEnableDisableLifecycle`、`TestExtensionUpdateSuccessAndRollback`、`TestOrchestratorHelperReconnectAndShutdownCleanup`、`TestUninstallFailureReportsIncompleteAndKeepsFiles` 及既有集成/托盘/偏好回归） |
| provider 压力 | extmanifest+extsign `-count=20` PASS；helper+vlan-pack `-count=5` PASS（含 Windows 真实命名管道往返/超时/取消）；client VLAN `-count=5` PASS（53.567s）；server VLAN `-count=5` PASS（78.845s） |
| LN-R024-01 / QA06 / QA04（Windows 集成树） | QA06 `-count=200`：**200 PASS / 0 FAIL**（`ok tests 73.002s`）；QA04 `-count=300` **PASS**（`141.221s`）、`-count=500` **PASS**（`242.941s`），0 FAIL |
| 新增 QA11/12/13 | `-run '^TestQA1[123]_' -count=10 -shuffle=on`：**70 PASS / 0 FAIL**（QA11 30、QA12 30、QA13 10；`ok tests 34.629s`） |
| Windows 全量 `tests -count=2 -shuffle=on` 最终树 | 轮1 seed `1798308931500987400`：**102 顶层 PASS / 0 FAIL / 0 SKIP**（`ok 209.801s`）；轮2 seed `1798309154732865600`：**102 PASS / 0 FAIL / 0 SKIP**（`ok 209.487s`） |
| Windows 无 `.git` 源码副本 | 完整 `go test ./tests -count=1 -v` exit 0：**50 PASS / 0 FAIL / 1 设计 SKIP**（`SourceCopyWithoutGit` 缺 `.tools` 按设计跳过；QA09 卫生扫描 candidates=368 PASS；QA11 真实候选 zip 在本副本按设计跳过） |
| WSL2 Linux 真实 `-race`（Ubuntu base，Linux 6.18 WSL2，20 vCPU，Go 1.27.5） | 全量 `tests -count=2 -shuffle=on`：**100 PASS / 0 FAIL / 2 设计 SKIP**（`69.328s`）；`-race ./tests -count=1`：**50 PASS / 0 FAIL / 1 设计 SKIP / 0 DATA RACE / 0 panic**（`55.569s`）；QA11/12/13 `-race -count=3`：**21 PASS / 0 FAIL / 0 DATA RACE**；extmanifest/extsign、`extensions/virtual-lan/...`、client/server VLAN、QA06/QA04 定向 `-race`（各 10）**全 PASS**；全部 WSL 日志 `WARNING: DATA RACE`/`^panic:` **0 命中** |
| Linux 交叉（仅编译） | `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`：`go build ./...`/`go vet ./...` exit 0、15 包 `test -c` 全部 exit 0（14 ELF，tests.test 16,924,185 B 等）；`GOARCH=arm64 go build ./...` exit 0 |
| 产物与摘要 | exe 两处字节一致：**16,531,968 B / `e9573813…36da3` / PE `0.2.5`/`0.2.5.0`**，内嵌标记含 `旧版 GLI1 邀请码不兼容 v0.2.5`、`extension-update-badge`、`server-upgrade-notice`、`ext-log-list`，不含 `v0.2.4`/旧演示标记；扩展 zip 重建 **1,998,714 B / `cdb3cd3d…ff2b3`** 与 `dist/extensions/`、签名清单、生产公钥验签一致；`wintun.dll` Authenticode `Valid (WireGuard LLC)` |
| 扩展安全（QA11 + provider） | 生产公钥验签成功；篡改 payload、翻转签名、追加未签名信封字段、错误公钥/合成密钥重签全部拒绝；候选 zip 篡改/截断/错误清单 size/hash 拒绝；6 类合成恶意 zip（缺 helper、路径穿越、额外文件、重复条目、符号链接、`extension.json` 不一致）拒绝；release workflow 静态审计通过（仅 `workflow_dispatch`、最小权限、Secret 仅签名步骤 env、不打印、先上传资产后推清单） |
| VLAN 独立 QA（QA12） | 能力/权限（访客不可管理/加入/持租约）；房间字段/子网/池/静态/冲突校验；自动=最小空闲 `.10`/`.11` 幂等；静态冲突/范围外拒绝；全局单房间 `VLAN_ALREADY_JOINED`；单播/子网广播/受限广播/组播 mDNS+SSDP 仅同房间其他在线持租约者收到、跨房间/访客/发送者隔离；无出口（公网/网络地址/广播/`240/4`/链路本地丢弃）；伪造源地址/坏校验和拒绝；持久化/重启/离线恢复/降级访客清理/踢出/删网清理 |
| helper 自动化（QA13 + provider） | `PrefixMask`、IPv4 配置命令（禁/复核 IPv6 绑定、静态 IP/掩码、`gateway=none`、MTU 1400/metric 4270、无 DHCP/DNS/默认路由、清除只删地址）、防火墙规则 4/2 条仅 Private+适配器+子网、SID 校验拒绝宽泛内置主体、IPC 帧编解码/错误码往返；provider 57 个 helper 测试函数含真实 Windows 命名管道 |
| 文案精简（QA 对比） | 16 个 UI 源文件仅静态文案/非错误 toast 变化；错误/日志/诊断 token 无删改；确认/不可逆确认全文或语义保留；测试期望仅 7 处非错误 toast；`tsc`/vitest 8/72/vite PASS |
| 文档自检与 QA09/QA10（`t10/docs-v025`） | 见 §4.2（本文档定稿时实跑并记录） |

### 3.4 QA 报告与证据位置

- 当前 QA 报告 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13（§0–§12 为 v0.2.4 及更早历史原文；归档 `tests/QA-REPORT-v0.2.4.md` 222,607 B / SHA-256 `A3569274…9821B1`）。
- 证据目录（均被忽略，不进入版本库）：Windows `.tools/tmp/t9-logs/`；WSL `/root/qa-v025-t9-logs/`（summary.txt + 8 个日志）；交叉 `.tools/tmp/t9-cross/`；隔离副本 `.tools/tmp/t9-nogit` 与 `/root/qa-v025-t9-final`；`t8` 验证 `.tools/tmp/t8-validation`、`/root/qa-v025-t8-final`；`t10` 自检日志 `.tools/tmp/docs-v025/`。

## 4. 发布审计核对记录

### 4.1 文档自检与归档（`t10/docs-v025`）

- **当前文档升版**：`README.md`（保持简洁：版本/新增入口/升级提示/已知限制摘要/文档索引）、`SECURITY.md`、`docs/architecture.md`、`docs/development.md`、`docs/security.md`、`docs/faq.md`、`docs/deploy-docker.md`、`docs/deploy-systemd.md` 提升至 v0.2.5/2.0.5/0.2.5；新增 [`extensions-vlan-guide.md`](extensions-vlan-guide.md)、[`release-v0.2.5.md`](release-v0.2.5.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)；重写本文件为 v0.2.5 候选清单。
- **历史归档注记**：`release-v0.2.4.md`、`final-acceptance-v0.2.4.md`、`server-retest-v0.2.4.md` 顶部新增 v0.2.5 历史存档注记并指向当前文档（原文正文保留）；更早归档文档原有历史注记补充 v0.2.5 当前指针，旧版本哈希/版本号/结论仅历史。`extensions.md`、`virtual-lan.md`、`protocol.md`、`protocol-v2-notes.md`、`client-v2-api.md`、`desktop/README.md`、`extensions/README.md`、`extensions/virtual-lan/**` 由对应技术任务维护，`t10` 未修改。
- **未改范围**：`t10` 仅编辑 `README.md`、`SECURITY.md`、`docs/` 下文档；未改代码、测试、部署模板、工作流、脚本、桌面 README、技术契约与产物。
- **文档自检（`t10` 定稿时实跑）**：记录于 §4.2。

### 4.2 文档自检与 QA09/QA10 复跑（`t10/docs-v025` 定稿时实跑）

以下由 `t10/docs-v025` 在文档定稿时实际运行（2026-12-27，Asia/Shanghai）；脚本与日志位于被忽略的 `.tools/tmp/docs-v025/`，不进入版本库或源码归档。

- **Markdown 文档自检**（`python -X utf8 .tools/tmp/docs-v025/selfcheck.py`，日志 `selfcheck.log`）：**exit 0**。扫描 `README.md`、`SECURITY.md` 与 `docs/*.md` 共 **39 个 Markdown**：代码围栏配对 **0 问题**；表格列数一致 **0 问题**；相对链接目标存在与页内锚点 **0 问题**（含 README 保留的旧锚点、`docs/` 内新文档互链、归档注记链接；`final-acceptance-v0.2.5.md` 待 `t11` 产出，文中以代码字面量引用而非失效链接）；敏感模式扫描 **0 问题**（新增/修改文档无本机绝对路径、真实格式 `glhost_` 密钥/邀请码/DPAPI 密文/私钥 PEM）；`docs/protocol.md` 与 `docs/protocol-v2-notes.md` 中 3 处既有合成已知答案向量为 QA09 精确放行的历史内容，未改动。自检还确认新增/重写文档无异常字符替换（发布说明与发布清单已逐项核对并排除该风险）。
- **`TestQA09_RepositoryHygieneAndSecretScan`（真实运行）**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA09_RepositoryHygieneAndSecretScan$|^TestQA10_DeployStaticReview$' -count=1 -v`（日志 `qa09-qa10.log`）→ **PASS**（`1.03s`）：`repo hygiene scan: candidates=371 textScanned=355 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=260`（全部为回环/RFC1918/RFC5737/文档示例/版本占位/多播/保留特殊地址/指定测试向量；相比 QA t9 的 candidates=368 增加 3 个 `t10` 新增 Markdown）。
- **`TestQA10_DeployStaticReview`（真实运行）**：**PASS**（`0.01s`）；子测试 `dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v025` 全 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`（本机无 docker CLI，设计行为；Docker/systemd 0.2.5 实机仍为 NOT RUN）。
- **边界**：`t10` 只改根文档，未改代码/测试/部署/工作流/桌面 README/技术契约；QA09/QA10 结果仅证明仓库卫生、敏感扫描与部署/版本静态一致性，不代表真实 Docker/systemd/Windows 驱动/在线发布已运行。

### 4.3 `t11/release-v025` 最终集成与回填（已完成；日志 `.tools/tmp/t11/`，详见 [`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md)）

- [x] **最终差异/安全审计**（相对基线 `182f436`）：修改 110 个已跟踪文件（含集成期修复的 `.gitattributes`）、新增 102 个受控文件（含最终验收报告）、最终受控文件 372 个；按域核对协议/服务端/客户端/扩展/桌面/文案/测试/文档；未混入本机绝对路径、临时产物、真实凭据或生产私钥；QA09 仓库卫生扫描通过；`tests/QA-REPORT-v0.2.4.md` 归档 blob 与 `HEAD:tests/QA-REPORT.md` 修改前一致（222,607 B / `A3569274…9821B1`）；静态文案 diff 错误/日志/诊断 token 删除/新增命中均为 0；集成期修复 `.gitattributes` 保留两份第三方许可证打包输入的原始 CRLF 字节（否则 CI 检出 LF 会使确定性 zip 偏离本地候选 `cdb3…ff2b3`；修复后 staged blob 与工作树一致、`git diff --cached --check` exit 0；真实 runner 仍以实跑为准）；详见最终验收报告 §2。
- [x] **最终快照实跑（Windows 本机；继承标注 WSL2/QA 证据）**：根 `scripts/check.ps1` **exit 0**（tests 85.798s）；`desktop/scripts/check.ps1` **exit 0**（tsc、vitest 8 文件 72 用例 8.41s、vite 512ms）；桌面无缓存 `go test ./... -count=1` **exit 0**（desktop 2.313s、shell 0.066s）；`tests -count=2 -shuffle=on` **exit 0**（`ok tests 167.876s`）；QA06 `-count=200` **exit 0**（57.133s）；QA04 `-count=300` **exit 0**（115.903s）；QA11/12/13 `-count=10 -shuffle=on` **exit 0**（34.055s）；extmanifest/extsign `-count=20`、helper/vlan-pack `-count=5`（5.844s/1.132s）、client VLAN `-count=5`（55.368s）、server VLAN `-count=5`（79.969s）全 **exit 0**；Linux 交叉 amd64 build/vet + 14 个含测试包 `test -c`（14 ELF）+ arm64 build 全 exit 0；本地扩展演练重建 zip 为 1,998,714 B/`cdb3…ff2b3` 并与生产公钥验签/包校验一致；exe 两处一致 16,531,968 B/`e957…f36da3`/PE `0.2.5`/`0.2.5.0`；QA t9 的 WSL2 Linux 真实 `-race`/全量乱序/无 `.git` 副本 50 PASS/1 设计 SKIP 等证据继承引用并标注来源；详见最终验收报告 §4。
- [x] **`dist/` 清理与候选生成**：已删除旧 v0.2.4 源码归档（tar.gz 5,037,625 B/`7f0d…2865`、zip 5,264,305 B/`0e17…265b`）、旧 `RETEST-HANDOFF-v0.2.4.md`、旧 `SHA256SUMS` 与 `dist/compat/`（含 v0.2.0 兼容归档）；保留新 `dist/GameLink.exe` 与 `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip`（1,998,714 B/`cdb3…ff2b3`）；在最终提交上 `git archive` 生成 `dist/game-link-v0.2.5-source.tar.gz`/`.zip`（顶层 `game-link-0.2.5/`，只含受控文件，无 `.git`/`.tools`/`dist`/`node_modules`/密钥/日志/产物）、`dist/SHA256SUMS`（三行主资产；**扩展 zip 不列入主 SHA256SUMS**，由已签名清单固定且属独立 Release）与 `dist/RETEST-HANDOFF-v0.2.5.md`；仓库根临时 `gamelink-client.exe`（12,473,856 B，被忽略）与 `.tools/tmp` 临时二进制/副本/构建目录已清理（保留 `.tools/keys`、工具链与 `.tools/tmp/t11`/QA 日志）；详见最终验收报告 §3。
- [x] **最终验收报告与文档回填**：已产出 [`final-acceptance-v0.2.5.md`](final-acceptance-v0.2.5.md)；回填本文件 §1.1/§2.2/§4.3/§5/§7、[`release-v0.2.5.md`](release-v0.2.5.md)（发布状态/产物表/边界/链接）、[`README.md`](../README.md)（最终验收入口）、[`development.md`](development.md)/[`architecture.md`](architecture.md)/[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md) 的当前状态措辞；最终文档定稿后复跑 QA09/QA10 与 Markdown 自检结果见最终验收报告 §4.4；全部受控改动已提交到 `main`，工作区干净、未 tag/push/Secret/workflow/Release（提交/归档哈希见 `dist/RETEST-HANDOFF-v0.2.5.md`，不内嵌本文）。
- [x] **captain（已完成）**：已创建 annotated `v0.2.5` 标签并推送 `main`/标签；创建主程序 GitHub Release `v0.2.5` 上传 `GameLink.exe`、`SHA256SUMS`、两份源码归档、`RETEST-HANDOFF-v0.2.5.md`；写入 Actions Secret `EXT_VLAN_SIGNING_KEY`；真实触发 `extension-release.yml`：dry-run（run `51997185065`）与正式运行（run `51997467696`）均 success，独立 Release `ext-vlan-v1.0.0` 已创建（Release ID `498781316`，target `d4a25a0`；资产 zip 1,998,714 B / `cdb3cd3d…ff2b3` 与 `extensions-manifest.json` 819 B），`github-actions[bot]` 已提交重签后的 `extensions/manifest.json` 到 `main`（`9e9f5ab`）；captain 已在线获取 raw `main` 清单（SHA-256 `54cdf96a…bfb8a3`）并下载 Release 资产，以内嵌生产公钥 `verify -in … -asset …` 通过（`manifest_ok/asset_verified/package_layout_checked=true`）；实际发布提交与冻结产物哈希见 `dist/SHA256SUMS`/`RETEST-HANDOFF-v0.2.5.md`。

## 5. 未实跑边界（NOT RUN，不得写成已通过）

1. **真实 GitHub Actions / Release / 在线下载**：**已由 captain 发布阶段实跑并核验通过**（t11 交付时的 NOT RUN 已关闭）。Secret `EXT_VLAN_SIGNING_KEY` 已在 GitHub 配置，`dry_run=true`（run `51997185065`）与正式运行（run `51997467696`）在 `windows-latest` 均 **success**：自动构建扩展 zip（1,998,714 B / `cdb3cd3d…ff2b3`）、以 Secret 重签清单并用内嵌生产公钥验签、创建独立 Release `ext-vlan-v1.0.0`（Release ID `498781316`，target `d4a25a0`）并上传 zip 与 `extensions-manifest.json`（819 B）、提交重签清单到 `main`（`9e9f5ab`，签名 `fb70f2c5…cca03`）；captain 在线拉取 raw `main` 清单（SHA-256 `54cdf96a…bfb8a3`）并下载 Release 资产（1,998,714 B / `cdb3cd3d…ff2b3`），生产公钥验签/包校验通过。GitHub 分支保护/环境审批/外部泄露扫描等治理审计未另行执行（NOT RUN）；私钥未打印/未入库。
2. **真实 Windows 内核/系统行为**：Wintun 0.14.1 驱动签名/加载、`GameLink VLAN` 适配器/MTU/IPv4 配置实际生效、`GameLinkVlanHelper` 真实 SCM 安装/启动/停止/升级/卸载、UAC 弹窗/拒绝/取消、防火墙 `New-NetFirewallRule`/网络位置切换实际生效/清理、服务上下文中管道 ACL 跨用户隔离、休眠/唤醒与网络变化、桌面崩溃自动清理/重连——**全部 NOT RUN**；仅 provider fake/命令生成/Windows 测试进程内真实命名管道与人工清单覆盖。
3. **真实双机**：两台 Windows 经中继的 IPv4 单播/子网广播/受限广播/mDNS(5353)/SSDP(1900)/实际游戏局域网发现、真实隔离与慢目标——**NOT RUN**（本机仅真实 server+client 进程内多实例覆盖协议/数据面）。
4. **真实桌面 exe / WebView2 / 人工 UI**：未启动 `dist/GameLink.exe`，未做真实窗口目视、托盘/关闭弹窗/扩展页滚动/UAC 对话框/SmartScreen/真实 helper 与桌面端到端；exe 未签名。前端 jsdom+Mock 72 用例不等同真实 UI。
5. **外部独立 Linux / 高配云主机 / 公网 / WAN / NAT**：WSL2 是同一开发机上的虚拟化 Linux（真实内核+真实 race detector），不能替代外部独立主机多轮完整 `-race`、长稳/公网/NAT/弱网复测；**Windows 原生 `-race` 未执行**（工具链默认 `CGO_ENABLED=0`）。
6. **Docker / systemd 实机**：本机无 `docker` CLI（QA10 记 `DOCKER-UNAVAILABLE`）；未构建/运行 0.2.5 镜像、未验证容器健康检查、systemd 0.2.5 服务实机运行、v0.2.4→v0.2.5 保数据升级与含 `vlan` 状态文件升级；Linux 交叉仅证明可构建。请按 [`server-retest-v0.2.5.md`](server-retest-v0.2.5.md) B/C 与 A3/A4/A5 外部复测。
7. **外部生产私钥治理审计（部分 NOT RUN）**：Actions Secret `EXT_VLAN_SIGNING_KEY` 已配置并在真实 workflow 中成功使用，生产私钥未打印/未入库/未写入构建产物或日志；仓库分支保护/环境审批/外部泄露扫描/runner 日志脱敏的外部审计未另行执行（NOT RUN）。
8. **最终发布冻结（captain）**：**已完成**——annotated `v0.2.5` 标签、`main`/标签推送、主程序 GitHub Release `v0.2.5` 上传、源码归档/新版 `SHA256SUMS`/`RETEST-HANDOFF-v0.2.5.md` 冻结、`EXT_VLAN_SIGNING_KEY` 写入、`extension-release.yml` 真实触发与独立 Release `ext-vlan-v1.0.0`/在线资产/签名清单核验均已完成（结果见 §2.2、§4.3、§7 与本页状态）；外部 Linux 复测交付与 Windows 人工 M1–M8 仍待完成。

## 6. 已知限制与缺陷状态

- **核心定位不变**：Game Link 不是 VPN/端到端加密；中继服务端可见明文中继内容（含 VLAN IPv4 覆盖层），只用于信任的自建/可信服务端。
- **虚拟局域网是可选 IPv4 私网 L3 覆盖**：仅 Windows 官方扩展 `virtual-lan 1.0.0`；仅同房间在线持租约者；无 IPv6/ARP/L2/DHCP/DNS/默认网关/出口/NAT/ICMP 代答；房间子网仅 RFC1918 `/16../29`；全局单房间；访客不可加入；每网络 ≤4 房间、每房间 ≤64 租约（含离线保留）；租约无过期；数据面 QUIC DATAGRAM 不可靠；默认入向限速见契约；离线租约占容量；`GameLinkVlanHelper` 自动启动 `LocalSystem`，停用保留服务与文件，卸载不可逆。
- **扩展边界**：仅官方来源在线下载（GitHub Releases）、手动安装/更新/启用/停用/卸载、不后台自动更新/不降级、不执行未验签的包；真实 GitHub Release 在线发布与下载已由 captain 实测验证；helper/exe/扩展包未做 Authenticode 代码签名（`wintun.dll` 为官方 Wintun 0.14.1 签名 `WireGuard LLC`）；exe 未签名可能触发 SmartScreen。
- **文案精简**：仅静态说明与非错误 toast；错误/日志/诊断/确认原样（QA 报告 §13.4）。
- **LN-R024-01** 测试同步修复已在本机/WSL2 范围验证，外部独立主机复测仍是最终关闭依据（复测任务书 A5/A3）。
- **LN-R023-02** 低风险产品边界未修复（运行时未改）；`external_port` 避开临时端口范围；详见 [`faq.md`](faq.md) G4、[`security.md`](security.md) §7、[`release-v0.2.4.md`](release-v0.2.4.md) §6。
- 其余既有边界（指纹可伪造、邀请码持有即凭证、服务端可见明文、无 2FA/多租户、单房主主体等）见 [`security.md`](security.md) §7、[`faq.md`](faq.md) 与 [`release-v0.2.5.md`](release-v0.2.5.md) §6。

## 7. 发布前检查表

| 项 | 状态 |
|---|---|
| 实现任务 t1–t8 完成并交付摘要 | ✅ 已完成（见 §1.1） |
| 独立 QA t9（QA09/10/11/12/13、全量/压力/WSL race、产物/zip/清单一致性） | ✅ PASS（本机可执行范围 + WSL2 Linux 真实 `-race` + 离线/本地发布物一致性；见 QA 报告 §13） |
| 文档 t10：当前文档升 v0.2.5、用户手册、发布说明/清单、复测任务书、历史注记、自检、QA09/QA10 | ✅ 已交付（本文件；自检结果见 §4.2） |
| `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 一致、大小/SHA-256/PE 已记录 | ✅ 16,531,968 B / `e9573813…36da3` / PE `0.2.5`/`0.2.5.0`（未启动 exe、未签名） |
| 扩展 zip 与签名清单/生产公钥一致、恶意包拒绝、真实 GitHub Release 在线发布/下载 | ✅ 1,998,714 B / `cdb3cd3d…ff2b3`；GitHub Actions dry-run 与正式运行均 success，独立 Release `ext-vlan-v1.0.0` 已发布，captain 在线拉取 raw 清单（SHA-256 `54cdf96a…bfb8a3`）与下载资产并验签通过 |
| `t11/release-v025` 最终集成、差异/安全审计、最终复跑、`dist/` 清理与候选源码归档/`SHA256SUMS`/交接说明、`final-acceptance-v0.2.5.md`、文档回填与提交 | ✅ 已完成（本机可执行范围 + 继承 WSL2/QA 证据；最终验收报告 §4/§8；最终提交/归档哈希见 `dist/RETEST-HANDOFF-v0.2.5.md`） |
| captain：annotated `v0.2.5` 标签、推送、GitHub Release `v0.2.5` 上传、Secret `EXT_VLAN_SIGNING_KEY` 配置、`extension-release.yml` 真实运行与 `ext-vlan-v1.0.0`/在线资产/签名清单核验与回填 | ✅ 已完成（本地冻结 + 真实 GitHub Actions/Release 在线发布/下载核验；详情见本页状态与 §4.3/§5 第 1 项） |
| 外部 Linux 复测报告（`server-retest-v0.2.5.md` A/B/C/D） | ⏳ 待外部测试方交回；未交回前不宣称外部通过 |
| Windows 人工验证（Wintun/SCM/UAC/防火墙/双机发现/休眠、真实 exe/WebView2；M1–M8） | ⏳ NOT RUN，按人工清单执行并记录 |
| 外部独立 Linux/公网/WAN、Windows 原生 `-race`、Docker/systemd 实机、真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2 人工交互 | ⏳ NOT RUN（如实披露） |
