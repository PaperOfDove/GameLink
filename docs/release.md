# Game Link（鸽链）发布清单与发布说明（v0.2.2）

> **当前版本**：`0.2.2`（测试稳定性补丁；协议 `gamelink/2`；服务端 `0.2.2`、桌面 `0.2.2`、客户端核心/CLI `2.0.2`）　**发布日期**：2026-12-25（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是 v0.2.2 的发布清单与发布说明：列出补丁主题与修复、版本一致性与交付物范围、预构建 exe 校验值位置、构建/使用命令、已执行验证证据、**未实跑边界**、已知限制和发布前检查表。简版发布与升级指南见 [`release-v0.2.2.md`](release-v0.2.2.md)；Linux 聚焦复测任务书见 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)；独立 QA 复验见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §10；最终集成验收报告见 [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)（`t6/release-v022` 产出）。使用、部署与安全细节以 [README](../README.md)、[`deploy-docker.md`](deploy-docker.md)、[`deploy-systemd.md`](deploy-systemd.md)、[`security.md`](security.md)、[`faq.md`](faq.md) 为准。文中所有地址、域名、密钥、指纹、邀请码均为占位符或合成数据。
>
> **历史版本**：v0.2.1 的简版发布说明、最终验收报告与复测任务书原文归档于 [`release-v0.2.1.md`](release-v0.2.1.md)、[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)（顶部均已加历史注记）；v0.2.0 对应文档归档于 [`release-v0.2.0.md`](release-v0.2.0.md)、[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)；独立 QA 旧报告归档于 [`tests/QA-REPORT-v0.2.1.md`](../tests/QA-REPORT-v0.2.1.md)（101,708 字节，SHA-256 `F79910D6765C990C56CD5D1D7E7B6B668B20426577FC02F0185FE4B846FA95B3`，与 v0.2.1 当前报告逐字节一致）、[`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)、[`tests/QA-REPORT-v0.1.1.md`](../tests/QA-REPORT-v0.1.1.md)。v0.1.1/v0.1.0 历史见 [`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.0.md`](release-v0.1.0.md)、[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)、[`final-acceptance.md`](final-acceptance.md)、[`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)、[`server-test-agent-brief.md`](server-test-agent-brief.md)。这些历史文档中的版本号、哈希、验证结论与（v0.1.x 的）端口/邀请码/流程**不适用于 v0.2.2**。
>
> **发布状态（候选就绪，待 captain 冻结）**：`t1`–`t4` 的实现/测试同步/桌面重建/独立 QA、`t5/docs-v022` 的文档更新/历史归档/复测任务书与 `t6/release-v022` 的最终集成验收/候选复跑/`dist/` 旧文件清理/提交均已完成（`t6` 结论 **PASS（Windows 可执行范围）**，见 [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md)）；captain 负责在最终提交上打 annotated `v0.2.2` 标签、生成并冻结 `dist/game-link-v0.2.2-source.tar.gz`/`.zip`、含实际 SHA-256 的 `dist/SHA256SUMS`、复测交接说明，以及 `dist/compat/` 下的 v0.2.0 兼容测试输入与 `COMPAT-SHA256SUMS`。**截至 `t6` 提交，`dist/` 仅保留 v0.2.2 `GameLink.exe` 候选（旧 v0.2.1 归档/旧 `SHA256SUMS`/旧 `RETEST-HANDOFF-v0.2.1.md` 已由 `t6` 清理）；v0.2.2 归档、新版校验、交接说明与 `dist/compat/` 兼容输入尚未生成，均由 captain 冻结时产出。** 仓库未配置远端，推送与 GitHub Release 上传由维护者执行。真实 Linux 多轮 `-race`、Docker/systemd 实机与 v0.2.0→v0.2.2 保数据升级仍未执行（见 §5）；本发布状态不表示这些项目已通过。

## 1. 发布摘要

### 1.1 补丁范围（协议、产品运行逻辑与功能集不变）

v0.2.2 是 **v0.2.1 的测试稳定性补丁**：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLFILE2` 测试回退、`GLDPAPI2` 生产密文、角色权限/数据平面/限额与端口方案（Docker **8443/udp**、systemd **443/udp**）均未变化；不新增命令或 UI 功能。非测试 Go 源码只改版本常量、帮助横幅与注释；测试侧仅修复测试同步并审计同类测试。

| 编号 | 类型 | 根因 | v0.2.2 处理与验证 |
|---|---|---|---|
| **LN-R021-01** | 测试同步修复（不改产品运行时） | 旧 `client/lifecycle_restart_test.go` 的 `TestServerRestartAndClientRestartRecovery` 在 Alice `CreateTunnel("AliceLocked")` 返回后立即调用 `host.mgr.LockTunnel`。`LockTunnel` 发请求前按**房主本机快照**预检隧道存在性/所有者/锁级别；服务端广播的新隧道事件在 `-race` 并发负载下可能尚未应用到 host 缓存，导致本地预检直接返回 `TUNNEL_NOT_FOUND`（请求未到服务端，产品权限/预检语义正确） | 在 `LockTunnel` 前新增 `waitForTunnelInSnapshot(t, host.mgr, nid, lockedSID, 5*time.Second, …)`：通过公开 API `host.mgr.Status(nid)` 轮询，仅当 `HasSnapshot` 且命中隧道且 `Name=="AliceLocked"`、`OwnerType=member`、`OwnerID=aliceID`、`Enabled && Lock==nil`、`Alice=admin`、`st.MyRole=host` 全部成立才返回；5s 超时 `t.Fatalf` 并打印快照诊断，10ms 只是采样间隔（非固定 sleep 替代同步），`LockTunnel` 失败分支与后续重启/恢复/回环断言原样保留（`+12/-0`）。同类审计：`client/testenv_test.go` 新增 `waitForTunnelInSnapshot`/`waitForMemberInSnapshot`（`+67/-0`），`cluster.join` 等房主快照含新成员、`cluster.setRole` 在 `SetMemberRole` 前等房主快照含目标成员；`roles_invites_test.go`（`+21/-1`，唯一删除行是把 `setRole` 参数由 `nil` 改为 `charlie`）、`tray_test.go`（`+18/-0`）、`tunnels_test.go`（`+44/-4`，旧 `waitTunnel` 替换为更严格的所有者/角色/锁状态条件）在跨客户端操作前补同类等待。**验证（Windows 非 `-race`）**：定向 `-count=100` **100 PASS/0 FAIL**（`ok …/client 29.517s`）；client 全包 `-count=5 -shuffle=on` **130 PASS/0 FAIL**；同步涉及 3 个测试各 `-count=50` **150 PASS/0 FAIL**。**真实 Linux 多轮 `-race` 仍 NOT RUN（最终关闭依据）** |

**v0.2.1 已修复并包含在本版中的问题（继承，不再重复修复）：**

| 编号 | 类型 | v0.2.1 修复（v0.2.2 继承） | v0.2.2 复验/边界 |
|---|---|---|---|
| **LN-001** | 测试/文档同步（非产品运行时） | 非 Windows 测试回退文件密钥存储实现为 `GLFILE2`（`secrets.json`，0600，后端 `file-test-fallback`，**仅测试回退**）；v0.2.1 把 QA 断言/扫描正则/日志与文档统一为 `GLFILE2` 并新增 `TestQA09_SecretStoreMagicSync` 静态防漂移；Windows 生产始终 `GLDPAPI2`/`secrets.dat` 未放宽 | QA 静态核对 + Windows 运行期 DPAPI 严格断言 PASS；`client/secret_*.go` 未改动。**真实 Linux 上 `GLFILE2`/0600/日志运行分支仍 NOT RUN**，由任务书 A2/A3/A4 覆盖 |
| **LN-002** | 客户端产品修复 | 初始 `INVITE_LIST` 在 `WaitReady`/上线前同步并应用（重试、事件代次保护、关闭分类、角色变化主动重拉）；`Status.Invites` 读取时按当前角色二次过滤；`RefreshNetwork` 不静默吞错（取消→`CANCELED`/超时→`TIMEOUT`）；CLI `invite list` 主动同步刷新；客户端/CLI 2.0.1，桌面 exe 编入修复后的 client | 客户端/CLI 版本 `2.0.2`（2.0.1 修复代码沿用）；LN-002 既有回归：tests `-run '^TestQA02_LN002' -count=3` **6 PASS**、client `-run '^TestLN002' -count=10` **50 PASS**、桌面 `TestDesktopIntegrationV2MemberInviteHistoryAtOnline` `-count=5` **5 PASS**；Linux 真实一次性 CLI 由任务书 A4.4/A4.6 覆盖 |
| **LN-003** | 测试夹具竞态（不改产品） | QA04 重启测试新增 `restartWithClients` 确定性屏障（等所有重连客户端进入重连且旧在线态作废后才启动新服务端），加强重启前快照与重启后 `Revision` 严格递增断言；Windows 修复前 `-count=200` 复现 35 FAIL，修复后 `-count=50`=50/50、`-count=200`=200/200 PASS | QA04 `-count=100` **100 PASS/0 FAIL**；其余 6 个 restart/接管/断线/指纹恢复测试各 `-count=10` **60 PASS/0 FAIL**；Linux `-count=20/50/200` 由任务书 A5 实跑 |

### 1.2 组件版本字符串（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.2 版本标识 | 说明 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.2.2 (protocol v2)` | `cmd/gamelink-server/main.go` `defaultVersion="0.2.2"`，`-X main.version` 覆盖保留（`t2` 实测 `-X main.version=9.9.9` 输出 `gamelink-server 9.9.9 (protocol v2)`）；`deploy/Dockerfile` 默认 `ARG VERSION=0.2.2`，`EXPOSE 8443/udp`、非 root、无 capability 语义未动；CI `docker` 作业 `--build-arg VERSION=0.2.2`；`server/deploy_test.go` 断言 `ARG VERSION=0.2.2` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)` | `client.ClientVersion="2.0.2"`；`--json version` 报 `version=2.0.2`、`protocol=2`、`alpn=gamelink/2`；`--help` 首行含 `Game Link（鸽链）v0.2.2 客户端核心命令行（gamelink/2）`；HELLO 上报协议 `2`、客户端版本 `2.0.2`；协议常量仍 `ProtocolVersion=2`/ALPN `gamelink/2`/`DatagramVersion=2` |
| `GameLink.exe` | PE `ProductVersion`/`FileVersion=0.2.2`，固定版本 `0.2.2.0`，`ProductName=Game Link（鸽链）`，`FileDescription=Game Link（鸽链）桌面客户端` | `desktop/wails.json` `productVersion=0.2.2`、`desktop/build/windows/info.json` 固定 `0.2.2.0`/`0804`/`0409` 均 `0.2.2`、`desktop/backend.go` `appVersion="0.2.2"`、前端 `package.json`/`package-lock.json` `0.2.2`；Wails v2.17.4 构建，未签名；桌面生产逻辑未改，经本地 `replace ../` 编入 client 2.0.2 源码并重建 |

### 1.3 升级兼容性

- **v0.2.0/v0.2.1→v0.2.2 兼容（保数据补丁升级）**：服务端（Docker 镜像或 systemd 二进制）与所有客户端（`GameLink.exe`、CLI 2.0.2）一起替换到 0.2.2，**保留** v2 配置、证书/私钥、`state_file` 与客户端数据（`GLDPAPI2`/v2 不变；Linux 测试回退 `GLFILE2` 不变）。无需重新 `init`、清空数据、轮换证书/建房密钥或重新分发仍有效的邀请码；沿用原证书则指纹不变。Docker 默认仍 8443/udp、systemd 仍 443/udp。详见 [`release-v0.2.2.md`](release-v0.2.2.md) §2.1、[`deploy-docker.md`](deploy-docker.md) 第 10.3 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.3 节。**注意：上述为代码/格式审计结论；真实 Linux 上的 v0.2.0→v0.2.2 保数据升级路径尚未实跑，是任务书 B4（Docker）与 C-upgrade（systemd）的必测补测项。**
- **v0.1.x 不兼容（同 v0.2.0 起的要求）**：协议、邀请码、配置/状态与密钥容器自 v0.2.0 起已更换；旧 v1 数据/`GLI1`/旧密钥与证书不迁移，必须备份归档 → 用 v0.2.2 **全新 `init`** → 清空旧客户端数据 → 重新固定新指纹/建网/分发 `GLI2` 邀请码。详见 [`release-v0.2.2.md`](release-v0.2.2.md) §2.2、[README「从 v0.1.x 升级」](../README.md#从-v01x-升级到-v022不兼容全新初始化) 与历史 [`release-v0.2.0.md`](release-v0.2.0.md) 兼容矩阵。

## 2. 交付物清单

### 2.1 源码（版本库内）

- 根 Go 模块 `github.com/game-link/game-link`：
  - `cmd/gamelink-server/main.go`（`defaultVersion "0.2.2"`，补丁注释）、`cmd/gamelink-server/main_test.go`（精确期望 `gamelink-server 0.2.2 (protocol v2)` 与版本报错文案）；
  - `cmd/gamelink-client/main.go`（注释 + 帮助横幅 `v0.2.2`）、`cmd/gamelink-client/main_test.go`（版本期望）、`client/client.go`（注释 + `ClientVersion="2.0.2"`）；
  - `client/lifecycle_restart_test.go`（LN-R021-01，`+12/-0`）、`client/testenv_test.go`（两个快照等待助手，`+67/-0`）、`client/roles_invites_test.go`、`client/tray_test.go`、`client/tunnels_test.go`（同类测试同步）；**非测试 Go 源码仅版本字符串/注释/帮助横幅，无运行逻辑改动**；
  - `server/` 仅 `deploy_test.go` 的 `ARG VERSION=0.2.2` 断言；`pkg/*` 零改动；
  - `deploy/Dockerfile`（默认 `ARG VERSION=0.2.2` + 版本注释；其余加固/多阶段/静态构建未动）、`.github/workflows/ci.yml`（docker 作业 `--build-arg VERSION=0.2.2`）；
  - `tests/`（QA `t4` 维护，非文档任务改动）：`qa_repo_review_test.go`（`allowedSpecialIPs` 加 `0.2.2.0`、归档自扫描例外、Dockerfile 断言、`version_metadata_v022` 含 `appVersion`/帮助横幅断言；`GLFILE2`/`GLDPAPI2` 未放宽）、`qa_general_test.go`、`qa_harness_test.go`、`qa_ln002_invite_sync_test.go`、`doc.go`（版本期望 2.0.2/0.2.2/0.2.2）与 `QA-REPORT.md`（§10）；新增归档 `tests/QA-REPORT-v0.2.1.md`（101,708 字节，SHA-256 `F79910D6765C990C56CD5D1D7E7B6B668B20426577FC02F0185FE4B846FA95B3`）。
- 独立 module `desktop/`：`desktop/wails.json`、`desktop/build/windows/info.json`、`desktop/frontend/package.json`、`package-lock.json`、`desktop/backend.go` 版本字面量/元数据升至 `0.2.2`（含与版本文案/测试期望同步的前端改动），经本地 `replace ../` 编入 client 2.0.2 重建 `GameLink.exe`；`desktop/README.md` 由 gui-dev 更新（§1.8/产物/测试/边界与新哈希/PE，v0.2.1 哈希仅历史）。`t5` 未改桌面文件。
- 根文档（`t5/docs-v022` 交付）：[`README.md`](../README.md)、[`SECURITY.md`](../SECURITY.md)、[`docs/architecture.md`](architecture.md)、[`docs/development.md`](development.md)、[`docs/security.md`](security.md)、[`docs/faq.md`](faq.md)、[`docs/deploy-docker.md`](deploy-docker.md)、[`docs/deploy-systemd.md`](deploy-systemd.md)、本文件 [`docs/release.md`](release.md)（重写为 v0.2.2 清单）、新增 [`docs/release-v0.2.2.md`](release-v0.2.2.md)、新增 [`docs/server-retest-v0.2.2.md`](server-retest-v0.2.2.md)；历史归档 [`docs/release-v0.2.1.md`](release-v0.2.1.md)、[`docs/final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`docs/server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 顶部加历史注记并保留原文；[`docs/release-v0.2.0.md`](release-v0.2.0.md)、[`docs/final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`docs/server-retest-v0.2.0.md`](server-retest-v0.2.0.md) 顶部注记更新为指向 v0.2.2 并保留原文；v0.1.x 历史文档仅刷新顶部注记中的“当前版本/链接”（正文原文不动）。`docs/final-acceptance-v0.2.2.md` 由 `t6/release-v022` 新增（见 §4.3）。
- 未由文档任务改动：`docs/protocol.md`（契约未变）、`docs/protocol-v2-notes.md`、`docs/client-v2-api.md`（client-dev 维护，已在 t1 更新版本说明）、`desktop/README.md`（gui-dev 维护）、`tests/QA-REPORT.md`/`tests/`（QA 维护）、实现/部署文件、`dist/`（captain/t6 维护）。历史 v0.1.x 归档与 `tests/QA-REPORT-v0.2.1.md`/`QA-REPORT-v0.2.0.md` 保留原文。

### 2.2 预构建 Windows 客户端（发布资产，不在 git 内）

| 项 | v0.2.2 值 |
|---|---|
| 发布候选 | `dist/GameLink.exe`（= `desktop/build/bin/GameLink.exe`，同哈希同 mtime `2026-12-25 11:39:37`）；`t3/desktop-v022` 用 `desktop/scripts/build.ps1` 重建并覆盖；`t4` 只读复核一致（未重建/未启动）；`t6` 只读复核一致（未重建/未启动） |
| 大小 / SHA-256（候选） | **15,794,176 字节 / 约 15.06 MB**；SHA-256 **`c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`** |
| 版本资源 | `FileVersion`/`ProductVersion=0.2.2`（固定 `0.2.2.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`OriginalFilename=GameLink.exe`；`desktop/wails.json`/`info.json`/`backend.go`/`package.json`/`package-lock.json` 均为 `0.2.2`；客户端核心 `2.0.2` 编入；未签名（`NotSigned`） |
| 前端/测试证据 | `desktop/scripts/check.ps1` exit 0：`tsc --noEmit`、vitest **7 文件 67/67**、vite 生产构建（JS 361.58 kB / gzip 112.13 kB，CSS 92.02 kB，墙钟 14.1s 含 Go）；桌面 Go 无缓存 22 顶层 PASS/0 FAIL（含 3 个真实 server/client 集成测试，`Boot.About.Version=="0.2.2"`）；单文件内嵌前端与图标，无安装器/DLL/资源目录 |
| 校验值位置 | ① **最终权威**：Release 随附的 `SHA256SUMS`（冻结后应同时含 `GameLink.exe` 与 v0.2.2 源码归档）；② 本节与 [`release-v0.2.2.md`](release-v0.2.2.md) §3、[`README.md`](../README.md) 的发布候选值；③ [`docs/development.md`](development.md) §6 与 `desktop/README.md` 记录同一候选值；④ 实际文件 `Get-FileHash`/`sha256sum`。**`t6` 已清理旧 `dist/SHA256SUMS`（v0.2.1 旧列表，270 字节）与旧归档；当前 `dist/` 仅含 `GameLink.exe` 候选，尚无新版 `dist/SHA256SUMS`（由 captain 冻结时生成，含 exe 与 v0.2.2 源码归档的实际哈希）** |
| 历史哈希（**不适用 v0.2.2**） | v0.2.1：15,794,176 字节 / `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`（PE `0.2.1`/`0.2.1.0`；**字节数与 v0.2.2 相同但哈希不同**）；v0.2.0：15,782,400 字节 / `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`（PE `0.2.0`/`0.2.0.0`）；v0.1.1：15,242,752 字节 / `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`；v0.1.0：15,242,752 字节 / `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`。仅历史记录 |

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# v0.2.2 发布候选值：c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b
(Get-Item .\dist\GameLink.exe).Length
# v0.2.2 发布候选值：15794176
(Get-Item .\dist\GameLink.exe).VersionInfo | Format-List FileVersion,ProductVersion,ProductName,FileDescription
# 期望 FileVersion/ProductVersion=0.2.2；ProductName=Game Link（鸽链）；FileDescription=Game Link（鸽链）桌面客户端
```

> 若发布流程或维护者重新执行 `wails build`，产物未必逐字节可复现；以新实际产物与随附 `SHA256SUMS` 为准，并同步更新 `README.md`、`docs/development.md`、`docs/release-v0.2.2.md`、本文件与 `desktop/README.md`。**不要**将 v0.2.1 旧哈希（`e2ba25a3…7434`）用于校验 v0.2.2 exe：两者字节数同为 15,794,176，但 SHA-256 不同。

### 2.3 服务端、客户端 CLI 与容器镜像（从源码构建；仓库不随附预编译二进制）

```bash
# Linux/macOS：服务端（静态、去符号、去构建机路径）与客户端 CLI
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.2" -o bin/gamelink-server ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version     # 期望：gamelink-server 0.2.2 (protocol v2)
./bin/gamelink-client --version   # 期望：gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)
```

```powershell
# Windows：交叉编译 Linux/amd64 服务端与客户端 CLI（scripts/go.ps1 设置隔离工具链与缓存）
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.2.2" -o .tools/bin/gamelink-server-linux-amd64 ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client-linux-amd64 ./cmd/gamelink-client
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED
```

- **容器镜像**（Linux 实机未跑，仅静态审查与 CI 配置）：`docker build --build-arg VERSION=0.2.2 -f deploy/Dockerfile -t gamelink-server:0.2.2 .`（Dockerfile 默认 `ARG VERSION=0.2.2`，compose build 无需额外参数；模板仍默认 host 网络、只读根、非 root `65532:65532`、`cap_drop: [ALL]`、无 `cap_add`、`8443/udp`）；`docker run --rm gamelink-server:0.2.2 version` 期望 `gamelink-server 0.2.2 (protocol v2)`。`t2` 未本地实跑 Docker/镜像，`t4` QA10 记录 `DOCKER-UNAVAILABLE`；由 Linux 复测 B1–B3 确认，B4 另用随附的 v0.2.0 兼容输入构建 `gamelink-server:0.2.0-old`。
- CI：`.github/workflows/ci.yml` 的 `docker` 作业使用 `--build-arg VERSION=0.2.2`；本地仅 YAML/静态断言，未在 GitHub Actions 实跑。

### 2.4 源码归档、exe 附件、`SHA256SUMS` 与 v0.2.0 兼容测试输入（冻结由 captain 执行）

- **v0.2.2 发布校验（以随附 `SHA256SUMS` 为准）**：冻结后 `dist/` 应含 v0.2.2 源码归档 `game-link-v0.2.2-source.tar.gz`（及可选 `.zip`，拟名，顶层 `game-link-0.2.2/`，实际以交付为准）、`GameLink.exe`、新版 `SHA256SUMS`（至少含 exe 与 v0.2.2 源码归档的实际 SHA-256）与复测交接说明。`GameLink.exe` 作为 Release 附件单独上传。**本文件与其它会被打进源码归档的文档不内嵌归档自身的 SHA-256**（避免自引用）：归档哈希只存在于随附 `SHA256SUMS` 与 Release 页面，Linux 测试方按复测任务书用 `sha256sum -c SHA256SUMS` 校验。源码归档由最终提交的 `git archive` 生成，不含 `.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、`dist/`、构建产物/缓存、真实配置/证书/密钥/状态/日志；受控文件数以冻结后归档清单为准。`tests/QA-REPORT-v0.2.1.md`（新增归档）、更新后的 `tests/QA-REPORT.md` 与 `tests/qa_*.go`、`docs/release-v0.2.2.md`、`docs/server-retest-v0.2.2.md` 及本批文档改动应纳入最终归档。
- **v0.2.0 兼容升级测试输入（不是 v0.2.2 发布附件）**：captain 将在 `dist/compat/` 下生成 `game-link-v0.2.0-source.tar.gz`（从**不可变 `v0.2.0` 标签**归档，拟名，实际文件名/位置以交接说明为准）及对应 `COMPAT-SHA256SUMS`。它**只用于** `server-retest-v0.2.2.md` 的 **B4（Docker）与 C-upgrade（systemd）** 构建真实 v0.2.0 旧镜像/旧二进制（旧版应输出 `gamelink-server 0.2.0 (protocol v2)` / `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`），从而补测 v0.2.0→v0.2.2 保数据升级。**它不进入 `dist/SHA256SUMS` 的 v0.2.2 发布校验清单，不随 v0.2.2 源码归档分发，也不得在发布说明中与 v0.2.2 产物混列**；其校验值只写在 `COMPAT-SHA256SUMS`/交接说明，本文与其它文档不内嵌未知哈希。若最终交接未附带该兼容输入，任务书 B4/C-upgrade 记 `BLOCKED`，不得用伪造旧版替代。
- **`t6` 清理后的 `dist/` 实际状态**：`dist/GameLink.exe` 已是 `t3` 重建的 v0.2.2 候选（15,794,176 字节 / `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b` / PE `0.2.2`/`0.2.2.0` / mtime `2026-12-25 11:39:37 +08:00`），与 `desktop/build/bin/GameLink.exe` 字节一致（`t6` 只读复核一致，未重建/未启动）。`t6` 已删除旧 v0.2.1 `game-link-v0.2.1-source.tar.gz`（4,517,057 字节）、`game-link-v0.2.1-source.zip`（4,711,126 字节）、`RETEST-HANDOFF-v0.2.1.md`（6,933 字节）与旧 `SHA256SUMS`（270 字节，原指向旧 exe `e2ba25a3…7434` 与旧归档）。**清理后 `dist/` 仅含 `dist/GameLink.exe` 一个文件**；`dist/compat/` 当前不存在。v0.2.2 源码归档、新版 `SHA256SUMS`、交接说明、`dist/compat/` 兼容输入与标签由 captain 在冻结阶段生成。

### 2.5 不进入发布包的内容

`.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、`desktop/frontend/dist/`、`desktop/build/bin/`、根 `bin/`、旧 exe、真实配置/证书/私钥/状态/`secrets.*`/日志、实际运行数据卷、编辑器/OS 缓存；`dist/` 本身被忽略（exe 作为 Release 附件单独上传，归档由 `git archive` 生成），`dist/compat/` 的 v0.2.0 兼容输入同理不属于 v0.2.2 源码归档。

## 3. 构建、测试与运行命令

### 3.1 从干净检出复现（Windows 开发机）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1   # 幂等；Go 1.27.5 到 .tools/go
pwsh -NoProfile -File scripts/check.ps1          # gofmt + vet + test + build；含 tests/
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on   # QA：36 顶层测试两轮乱序
pwsh -NoProfile -File desktop/scripts/check.ps1  # 前端 typecheck/vitest/vite build + 桌面 Go
pwsh -NoProfile -File desktop/scripts/build.ps1  # 可选：重建单 exe（产物哈希未必逐字节一致）
```

Linux 上的聚焦复测（多轮 `-race`、无 `.git` 归档测试、一次性 CLI、Docker/systemd 与 v0.2.0→v0.2.2 升级）见 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)；本机 Windows 开发机没有 gcc/cgo（`-race` 尝试 exit 2 `requires cgo`），该任务书是 `-race` 与实机升级结论的唯一来源。

### 3.2 使用命令（详见对应文档）

- **Linux 复测/源码验证**：按 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) A1–A5、B1–B4、C1–C4（C-upgrade）；v0.2.1 的任务书归档于 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)，旧 v0.2.0 的完整语义脚本见历史 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)。注意单机 Linux 的 CLI 合成指纹相同：同一网络内一个成员数据目录，多成员场景由 `tests/` 的合成注入覆盖；验证“旧邀请码仍可导入”需按任务书用不同主机名/第二台测试机获得不同合成指纹。
- **Docker 部署/升级**：见 [`deploy-docker.md`](deploy-docker.md)（v0.2.0/v0.2.1→v0.2.2 第 10.3 节；v0.1.x 全新初始化第 10.4 节）；端口 8443/udp，非 root/只读/无 capability；v0.2.0→v0.2.2 真实升级补测见任务书 B4。
- **systemd 部署/升级**：见 [`deploy-systemd.md`](deploy-systemd.md)（第 10.3/10.4 节）；端口 443/udp，专用 `gamelink` 用户 + `CAP_NET_BIND_SERVICE`；v0.2.0→v0.2.2 真实升级补测见任务书 C-upgrade。
- **Windows 客户端**：运行 `dist\GameLink.exe`（v0.2.2；建议隔离数据目录 `$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-portable'` 做人工复核）；首次/重启后核对「关于」`0.2.2` 与 LN-002 邀请记录完整性。使用流程与人工清单见 [README](../README.md) 与 [`desktop/README.md`](../desktop/README.md)。
- **从 v0.1.x 升级**：读 [`release-v0.2.2.md`](release-v0.2.2.md) §2.2；备份归档旧数据 → 用 v0.2.2 全新 `init` → 空状态启动 → 客户端清旧数据并重新加入 `GLI2` 码。**从 v0.2.0 或 v0.2.1 升级不要这样做**，见 §1.3。
- **客户端 CLI（2.0.2）**：命令集与 2.0.1 相同（`profile`/`host`/`network`/`member`/`invite`/`tunnel`/`preview`/`import`/`run` 等）；`invite list` 先同步刷新并返回完整可见历史（LN-002，2.0.1 引入），同步失败按 `CANCELED`/`TIMEOUT` 等错误报告。完整用法见 [`development.md`](development.md) §5.2 与 `gamelink-client --help`。

### 3.3 已执行的验证证据（v0.2.2；Windows 开发机；命令/耗时/日志详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §10）

| 来源 | 已执行并汇报的证据 | 边界/备注 |
|---|---|---|
| 服务端/部署版本（`t2/server-version-022`） | `gofmt -l` 对改动 Go 文件零输出；`scripts/go.ps1 vet ./server/... ./cmd/gamelink-server/...` exit 0；`scripts/go.ps1 test ./server/... ./cmd/gamelink-server/... -count=1` exit 0（server 24.502s、cmd 2.755s）；定向 `TestCLIUsageVersionHelp`/`TestDeployArtifactsContainHardeningDirectives` PASS；临时构建 `version` 精确输出 `gamelink-server 0.2.2 (protocol v2)`，`-X main.version=9.9.9` 输出 `gamelink-server 9.9.9 (protocol v2)`；`git diff --check` exit 0 | 未本地实跑 Docker 镜像/容器或 GitHub Actions；未改 server 逻辑/协议/加固模板 |
| 客户端测试同步与版本（`t1/client-test-lnr021`） | `client/lifecycle_restart_test.go` 在 `LockTunnel` 前等待 host 快照（`+12/-0`）；`testenv_test.go` 新增两个等待助手（`+67/-0`）；`roles_invites_test.go`、`tray_test.go`、`tunnels_test.go` 同类同步；非测试 Go 源码仅版本字符串/注释/帮助横幅；`client.ClientVersion="2.0.2"`；Windows 普通构建验证与 Linux 交叉编译通过 | 本地无 gcc/CGO 未跑真实 `-race`；真实 Linux 多轮 `-race` 属任务书 A3 |
| 桌面端（`t3/desktop-v022`） | 元数据/版本字面量 `0.2.2`、本地 `replace` 编入 client 2.0.2（`ClientVersion=2.0.2`）；重建 `dist/GameLink.exe` **15,794,176 字节 / SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b` / PE `FileVersion=ProductVersion=0.2.2`（Raw `0.2.2.0`）/ `ProductName=Game Link（鸽链）`**，mtime `2026-12-25 11:39:37 +08:00`，`desktop/build/bin/GameLink.exe` 同哈希；`desktop/scripts/check.ps1` exit 0（tsc、vitest 7 文件 67/67、vite build、Go）；无缓存 `go test ./... -count=1 -v` exit 0（`desktop` 9 + `desktop/shell` 13 = 22 PASS，含 3 真实集成测试与 `Boot.About.Version=="0.2.2"`）；`desktop/README.md` 已更新 | 未启动真实 release exe、未绕过 SmartScreen、未做真实 WebView2/托盘视觉与人工交互；本机无 `-race`；`t3` 未改 server/client/tests/根 docs/`dist` 旧归档，未 commit/tag/push |
| 独立 QA（`t4/qa-verify-022`，最终结论 **PASS，Windows 本机可执行范围**） | **LN-R021-01 审计与压力**：修复为纯测试同步，非测试 Go 源码只改版本字符串/注释/帮助横幅；定向 `TestServerRestartAndClientRestartRecovery -count=100` **100 PASS/0 FAIL**（`ok …/client 29.517s`）；client 全包 `-count=5 -shuffle=on` **130 PASS/0 FAIL/0 SKIP**；同步涉及 3 个测试各 `-count=50` **150 PASS/0 FAIL**；负向对照（临时副本删等待）非 `-race` 也 100/100 PASS。**版本/部署**：server `gamelink-server 0.2.2 (protocol v2)`、client `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`、`--json version` `version=2.0.2/protocol=2/alpn=gamelink/2`、帮助首行含 `v0.2.2`（临时构建实测）；QA10 `version_metadata_v022` 与 dockerfile/compose/systemd/示例配置全 PASS；`GLFILE2` 静态防漂移 + Windows `GLDPAPI2` 运行期严格断言 PASS（未放宽）。**回归**：根 `scripts/check.ps1` exit 0（墙钟 91.2s）；`tests/ -count=2 -shuffle=on -v` **72 PASS/0 FAIL/0 SKIP**（seed `1798170701351905500`，`ok …/tests 127.802s`）；QA04 `-count=100` **100 PASS/0 FAIL**；其余 6 个 restart/接管/断线/指纹测试各 `-count=10` **60 PASS/0 FAIL**；LN-002 既有回归 tests 6 PASS、client 50 PASS、桌面 5 PASS；`desktop/scripts/check.ps1` exit 0（墙钟 14.1s，vitest 67/67，vite 生产构建 JS 361.58 kB/gzip 112.13 kB、CSS 92.02 kB）；桌面无缓存 Go **22 顶层 PASS/0 FAIL**；无 `.git` 255 文件受控源码副本完整 `tests` **35 PASS + 1 SKIP/0 FAIL**；Linux 交叉 `build/vet/test -c` 9 包全 exit 0（仅编译，ELF）。**QA 报告**：`tests/QA-REPORT-v0.2.1.md` 归档（101,708 字节，SHA-256 `F79910D6…A95B3`）；`tests/QA-REPORT.md` 标题/指引更新并追加 §10 | 真实 `-race` 尝试 exit 2 `requires cgo`（本机 `CGO_ENABLED=0` 无 gcc），**NOT RUN**；Linux `GLFILE2` 运行分支、Docker/systemd、v0.2.0→v0.2.2 升级、真实 WebView2/托盘/硬件指纹/WAN 均 **NOT RUN**；QA 未启动 exe、未改 `dist/`、未 commit/tag/push；详见 §5 与 QA 报告 §10.4 |
| 文档（`t5/docs-v022`） | 当前文档更新到 v0.2.2/2.0.2/`GLFILE2`；v0.2.1 与 v0.2.0 发布/验收/复测文档顶部加/更新历史注记并保留原文；新增 `release-v0.2.2.md`、`server-retest-v0.2.2.md`，重写本文；文档自检与 QA09/QA10 复跑结果见 §4.2 | 不修改代码/测试/部署/desktop README/`client-v2-api`/`protocol`/QA 报告/dist；不声称 Linux 实机或 `-race` 通过 |
| 最终集成（`t6/release-v022`，**PASS，Windows 可执行范围**） | 差异审查：相对 `v0.2.1` 仅测试同步/版本元数据与断言/QA 报告/文档；`pkg/`、`docs/protocol.md`、`client/secret_*.go`、`client/fingerprint_*.go`、compose/systemd/示例配置与 `go.mod`/`go.sum` 零差异，`server/` 仅 `deploy_test.go` 断言，非测试 Go 源码仅版本字符串/注释/帮助横幅。最终快照实跑：根 `scripts/check.ps1` exit 0（墙钟 **73.6s**）；`tests -count=2 -shuffle=on -v` **72 PASS/0 FAIL/0 SKIP**（seed `1798173443153536000`，`ok …/tests 149.484s`）；client restart `-count=100` **100 PASS/0 FAIL**（`ok …/client 34.557s`）；client 全包 `-count=5 -shuffle=on` **130 PASS/0 FAIL/0 SKIP**（seed `1798173652641961300`，`ok … 30.396s`）；同步审计 3 测试各 `-count=50` **150 PASS/0 FAIL**（`ok … 108.031s`）；QA04 `-count=100` **100 PASS/0 FAIL**（`ok …/tests 43.992s`）；LN-002 tests 6、client 50、桌面 5 全 PASS；`desktop/scripts/check.ps1` exit 0（墙钟 22.1s；tsc、vitest 7 文件 67/67、vite build JS 361.58 kB/CSS 92.02 kB、Go）；桌面无缓存 `go test ./... -count=1 -v` **22 PASS/0 FAIL**（`desktop 3.334s` + `shell 0.088s`，含 3 真实集成，`Boot.About.Version=="0.2.2"`）；临时构建实测 server/client 版本与 `-X` 覆盖；exe 只读复核与候选一致（未重建/未启动）；Linux 交叉 `build`/`vet`/10 包 `test -c` 全 exit 0（仅编译，ELF）；无 `.git` 258 文件副本完整 `tests` 与最终文档后文档自检/QA09/QA10 见 §4.3 | 真实 `-race`（本机 exit 2 `requires cgo`）、Linux 实机 `GLFILE2`/Docker/systemd/v0.2.0→v0.2.2 升级、Windows 桌面人工均 **NOT RUN**；`t6` 未 tag/未推送/未生成归档或新版 `SHA256SUMS`；详见 [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md) |

## 4. 发布审计核对记录

### 4.1 发布文件与历史归档

| 文件 | v0.2.2 处理 |
|---|---|
| [`docs/release.md`](release.md) | 本文件：`t5` 重写为 v0.2.2 发布清单（候选状态）；`t6` 已回填最终集成证据、`dist/` 清理/候选状态与最终检查表（冻结状态由 captain 收尾） |
| [`docs/release-v0.2.2.md`](release-v0.2.2.md) | 新增：v0.2.2 简版发布说明、LN-R021-01 与继承的 LN-001/002/003、升级指南、产物候选值、证据与边界 |
| [`docs/server-retest-v0.2.2.md`](server-retest-v0.2.2.md) | 新增：给 Linux 测试 Agent 的聚焦复测任务书（自包含安全规则/交付校验/报告格式；A1–A5，A3 多轮 `-race`，B1–B4 含 v0.2.0→v0.2.2 保数据升级，C1–C4 含 C-upgrade，D/W；v0.2.0 兼容输入与 v0.2.2 发布校验严格分离） |
| [`docs/release-v0.2.1.md`](release-v0.2.1.md)、[`docs/final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`docs/server-retest-v0.2.1.md`](server-retest-v0.2.1.md) | 保留原文；顶部加历史存档注记并链接 v0.2.2 当前文档（各仅新增顶部注记 1 行/段） |
| [`docs/release-v0.2.0.md`](release-v0.2.0.md)、[`docs/final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`docs/server-retest-v0.2.0.md`](server-retest-v0.2.0.md) | 保留原文；顶部历史注记由“v0.2.1 为当前”更新为指向 v0.2.2 当前文档与兼容输入用途；旧版本/哈希/结论仅作历史 |
| `docs/release-v0.1.1.md`、`release-v0.1.1-checklist.md`、`release-v0.1.0.md`、`final-acceptance-v0.1.1.md`、`final-acceptance.md`、`server-retest-v0.1.1.md`、`server-test-agent-brief.md` | 保留历史原文；仅刷新顶部历史注记中的“当前版本/链接”为 v0.2.2（文案/命令/哈希等正文未改） |
| [`docs/final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md) | 新增（`t6/release-v022`）：v0.2.2 最终集成验收报告（结论 PASS/Windows 可执行范围；差异审查、LN-R021-01 说明、版本/产物核对、最终快照质量门与回归、无 `.git` 副本、Linux 交叉编译、候选只读核对、`dist/` 清理、未实跑边界、captain 冻结交接清单） |
| [`tests/QA-REPORT-v0.2.1.md`](../tests/QA-REPORT-v0.2.1.md)、[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) | QA 负责归档/更新（`t4`），文档任务未改；QA-REPORT-v0.2.1.md 101,708 字节、SHA-256 `F79910D6…A95B3` |
| [`docs/protocol.md`](protocol.md)、[`docs/protocol-v2-notes.md`](protocol-v2-notes.md)、[`docs/client-v2-api.md`](client-v2-api.md)、[`desktop/README.md`](../desktop/README.md)、`dist/` | 协议正文未变；`client-v2-api.md`/`desktop/README.md` 由其 owner 更新（t1/t3），文档任务未改；`dist/` 由 captain/t6 维护 |

### 4.2 文档自检与 QA09/QA10 复跑（`t5` 定稿时）

以下为 `t5/docs-v022` 在全部文档编辑完成后（`docs/release.md` 定稿）的实际复跑结果（日志保留在忽略目录 `.tools/tmp/docs-v022/`：`t5-qa09-qa10-final.log`、`selfcheck-result.json`）：

- **QA09/QA10 聚焦实跑**：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA09_RepositoryHygieneAndSecretScan|TestQA09_RuntimeArtifactsContainNoKeys|TestQA09_SecretStoreMagicSync|TestQA09_OldVersionIncompatible|TestQA10_DeployStaticReview)$' -count=1 -v` → **exit 0，`ok github.com/game-link/game-link/tests 0.581s`**，5 个顶层测试全部 PASS：
  - `TestQA09_RepositoryHygieneAndSecretScan` PASS（0.42s）：最终含新增/更新文档的候选集 `candidates=257 textScanned=244 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33`（较 `t4` 结束时的 255 个候选增加 2 份新增发布/复测文档 `release-v0.2.2.md`、`server-retest-v0.2.2.md`；合成向量命中数不变，仅精确放行；无新增违规）。
  - `TestQA09_RuntimeArtifactsContainNoKeys` PASS（Windows 运行分支：host/guest `dpapi`/`secrets.dat`，无明文）；`TestQA09_SecretStoreMagicSync` PASS（静态核对非 Windows 回退 `GLFILE2`/`file-test-fallback`/`secrets.json` 0600 断言与 Windows `GLDPAPI2`/`dpapi`/`secrets.dat` 严格断言未放宽）。
  - `TestQA10_DeployStaticReview` PASS：`dockerfile`（含 `ARG VERSION=0.2.2`）、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v022` 全部 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`（本机无 docker CLI；真实 Docker 未执行，不因此宣称 Linux/Docker 通过）。
  - `TestQA09_OldVersionIncompatible` PASS（2.0.2 版本期望与协议 v2 常量/旧版拒绝断言）。
  - 上述为 Windows 可执行范围；Linux 上多轮 `-race`、`GLFILE2`/`secrets.json` 运行分支、全量 `tests`、Docker/systemd 与保数据升级仍 **NOT RUN**，由复测任务书覆盖。`tests/QA-REPORT.md` 未由文档任务修改。
- **文档自检脚本（仅扫描文档，不修改代码/测试/部署；剔除代码围栏与行内代码后解析 Markdown；脚本位于忽略目录 `.tools/tmp/docs-v022/selfcheck.py`）**：扫描 `32` 个仓库 Markdown 文件；对 `27` 个当前/历史目标文档（11 个当前文档 + 16 个归档/QA 历史文档）做表格/敏感扫描，并对全部 `32` 个文档做相对链接与锚点核对。结果：
  - **链接**：全部文档共检出 **830 个相对链接目标，失效 0**；带锚点链接核对 **31 个，失效 0**（README 新标题锚点 `#从-v01x-升级到-v022不兼容全新初始化` 在 README、FAQ、v0.2.2 发布说明/清单中一致；归档的 `release-v0.2.1.md` 内一处指向 README 的旧锚点同步到现标题）。未改协议正文；观测到 `docs/protocol.md` 自带目录有 1 处既有锚点与自身标题不一致（`#7-udp-中继quic-datagram` 与标题“UDP 中继（QUIC DATAGRAM，多所有者）”），属未改动的协议契约文档原有情况，不在本任务范围，按约定未改并如实记录。
  - **代码围栏**：32 个文档全部闭合，`bad_fences=0`。
  - **表格**：识别 **173 张表，列数/分隔行不一致 0**。
  - **敏感/占位扫描**：27 个目标文档无真实密钥、完整 `glhost_`/`GLI2-` 凭据、私钥 PEM、本机用户绝对路径或非示例公网 IPv4 命中；无未替换的模板标记或待办占位；当前 11 个文档中旧回退魔数字面量 **0 处**（已全部清零），现行测试回退魔数仅 `GLFILE2`（历史归档/QA 基线原文保留）。`docs/protocol.md` 与 `docs/protocol-v2-notes.md` 中的合成测试向量属协议契约原有内容（未改，不计入敏感违规）；`tests/QA-REPORT*.md` 为 QA 维护的报告/原文，不属本任务改动或敏感扫描目标。
  - **范围说明**：`t5` 仅改根文档、`docs/*.md` 与新增两份文档；`docs/protocol.md`、`docs/client-v2-api.md`（client-dev）、`desktop/README.md`（gui-dev）、`tests/`（QA）与 `dist/` 未由本任务修改。自检脚本/日志位于被忽略的 `.tools/tmp/`，不进入归档。

### 4.3 `t6` 最终快照复跑（已完成；PASS，Windows 可执行范围）

`t6/release-v022` 在全部文档与 `dist/` 清理定稿后、最终提交前于最终候选上复跑（`t5` 不预填；全部证据日志在 `.tools/tmp/release-v022/`，被忽略不入归档；原始数字/复现命令/未实跑边界见 [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md) §4–§5）：

- **根质量门**：`pwsh -NoProfile -File scripts/check.ps1` **exit 0，墙钟 73.6s**（`gofmt`/`vet`/`test`/`build` 全过；`client 4.021s`、`cmd/gamelink-client 0.480s`、`cmd/gamelink-server 0.605s`、`server 22.700s`、`tests 67.414s`、`pkg/config 0.073s`，其余 `pkg/*` 同轮缓存 ok；`t6-check-root.log`）。
- **全量 QA 两轮乱序**：`scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v` **exit 0，墙钟 150.6s，`ok …/tests 149.484s`**；seed **`1798173443153536000`**；**72 PASS / 0 FAIL / 0 SKIP**（`t6-tests-count2-shuffle.log`）。
- **LN-R021-01 定向与同步审计**：`client -run '^TestServerRestartAndClientRestartRecovery$' -count=100 -v` **exit 0，100 PASS / 0 FAIL**（`ok …/client 34.557s`，墙钟 37.1s）；`client -count=5 -shuffle=on -v` **exit 0，130 PASS / 0 FAIL / 0 SKIP**（seed `1798173652641961300`，`ok … 30.396s`，墙钟 32.8s）；同步涉及的 `TestInviteAndRoleLifecycle`、`TestTrayToggleSemantics`、`TestTunnelLockQuotaRetained` 各 `-count=50` **150 PASS / 0 FAIL**（`ok … 108.031s`，墙钟 110.4s）；均非 `-race`。
- **LN-001/002/003 继承回归**：QA04 `-count=100` **100 PASS / 0 FAIL**（`ok …/tests 43.992s`，墙钟 46.2s）；LN-002 tests `-count=3` **6 PASS**（`ok … 14.213s`）、client `-run '^TestLN002' -count=10` **50 PASS**（`ok … 17.474s`，含 `TestLN002KickDuringInitialInviteSync`）、桌面真实集成 `TestDesktopIntegrationV2MemberInviteHistoryAtOnline -count=5` **5 PASS**（`ok … 3.500s`）。
- **桌面质量门与无缓存 Go**：`desktop/scripts/check.ps1` **exit 0，墙钟 22.1s**（`tsc --noEmit` 通过；vitest 7 文件 **67/67 passed**；vite 生产构建 `✓ built in 747ms`，`index-C1sX66mO.js` 361.58 kB/gzip 112.13 kB、`index-P2BV8vfw.css` 92.02 kB；gofmt/vet/test 通过）；桌面 `.tools/go/bin/go.exe test ./... -count=1 -v` **exit 0，墙钟 5.6s，22 PASS / 0 FAIL / 0 SKIP**（`desktop` 3.334s + `desktop/shell` 0.088s，含 3 个真实 server/client 集成测试与 `Boot.About.Version=="0.2.2"`）。
- **版本/产物只读核对**：临时构建实测 server `gamelink-server 0.2.2 (protocol v2)`、`-X main.version=9.9.9` 输出 `gamelink-server 9.9.9 (protocol v2)`、client `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`、`--json version` `version=2.0.2/protocol=2/alpn=gamelink/2`；`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 同大小 15,794,176 字节、同 SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`、同 mtime `2026-12-25 11:39:37 +08:00`、PE `0.2.2`/`0.2.2.0`、`NotSigned`、`go version -m` 为 Go 1.27.5 + 本地 `replace ../`；`t6` 未重建/未启动 exe；临时二进制已清理。
- **Linux 交叉（仅编译）**：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 下 `build ./...`、`vet ./...` exit 0，10 个包 `test -c` 全 exit 0（10 个 ELF，墙钟 23.5s）；`go list ./client` 显示 Linux 用 `secret_other.go`/`fingerprint_other.go`；二进制随后清理；`t6-race-attempt.log` 记录 `-race` exit 2 `requires cgo`（本机无 gcc/cc/clang），**真实 `-race` 仍 NOT RUN**。
- **无 `.git` 受控源码副本**：258 个受控文件（含最终报告）复制到 `.tools/tmp/release-v022/nogit/`（`hasGitDir=False`、`testsFiles=16`；另复制被忽略的生产前端 `desktop/frontend/dist` 16 文件仅用于桌面嵌入编译），副本内 `go test ./tests/ -count=1 -v -timeout 15m`（`GAMELINK_QA_COPY_CHILD=1`）**exit 0，多次最终复跑墙钟 约 40–50s，`ok …/tests` 约 40–46s，35 PASS + 1 SKIP / 0 FAIL**（仅防递归的 `TestQA09_SourceCopyWithoutGit`）；副本内 QA09 统计 `candidates=258 textScanned=245 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33` 通过；副本随后删除。
- **最终文档后 QA09/QA10 与文档自检**：定向 `TestQA09_RepositoryHygieneAndSecretScan`/`TestQA09_RuntimeArtifactsContainNoKeys`/`TestQA09_SecretStoreMagicSync`/`TestQA09_OldVersionIncompatible`/`TestQA10_DeployStaticReview` **exit 0，墙钟 约 3–4s，`ok …/tests 约 1–2s`，5 PASS / 0 FAIL**；QA09 统计 `candidates=258 textScanned=245 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33`（合成向量精确放行、无新增违规；`DOCKER-UNAVAILABLE` 仅静态审查）；文档自检（33 个 Markdown、28 个目标文档）exit 0：`links_checked=867`/`anchors_checked=31`/`tables_checked=180` 全过（仅 `docs/protocol.md:28` 预存 TOC 锚点作为未改契约文件的已知注记）、围栏/敏感/占位/当前文档旧回退魔数均 0。
- **`dist/` 清理与提交**：清理后 `dist/` 仅 `GameLink.exe` 候选（旧 v0.2.1 归档/旧 `SHA256SUMS`/旧交接已删除，`dist/compat/` 当前不存在）；`t6` 未 tag/未推送/未生成 v0.2.2 归档、新版 `SHA256SUMS`、交接说明或兼容归档。真实 Linux 多轮 `-race`、Linux `GLFILE2` 运行分支/属主、Docker/systemd 实机、v0.2.0→v0.2.2 升级与 Windows 人工复核仍 **NOT RUN**，由外部按任务书复测。

## 5. 未实跑边界（如实披露，不宣称通过）

1. **真实 Linux 多轮 `-race`（最高优先；LN-R021-01 最终关闭依据）**：至少连续 3 轮（建议 5 轮）`CGO_ENABLED=1 go test -race -count=1 ./...` 全部 exit 0、0 DATA RACE；`client -race -run '^TestServerRestartAndClientRestartRecovery$' -count=20`（建议更高）与同步审计同类测试 `-race`；`-race` 下 `tests`/QA04。**NOT RUN**：Windows 本机 `CGO_ENABLED=0` 无 gcc，`-race` 尝试 exit 2 `requires cgo`；负向对照在非 `-race` 下删去等待仍 100/100 PASS，无法在本机复现原竞态。由 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) A3 覆盖，报告交回前不得写成 `-race` 已通过或 LN-R021-01 已关闭（-race 实测）。
2. **真实 Linux 上的 `GLFILE2`/`file-test-fallback` 运行分支与全量测试**：`secrets.json` 0600 权限、`GLFILE2` 魔数断言/日志、Linux 全量 `tests`、Unix 属主保留测试（root 与普通用户）、Linux 上 QA04 压力多轮——**NOT RUN**（本机仅 `TestQA09_SecretStoreMagicSync` 静态核对 + Linux 交叉 `build/vet/test -c`；交叉编译不等于 Linux 运行）。由任务书 A2/A3/A5 覆盖。
3. **真实 Linux Docker 8443/udp（v0.2.2）**：`docker build`/镜像版本、compose 以非 root `65532` + host 网络 + 只读根 + 无 capability 运行、`init --listen 0.0.0.0:8443`、`healthy`、`ss -lunp` 仅 UDP 8443、`state_file` v2 落盘/重启恢复、CLI 握手/建房/角色/邀请冒烟、Docker 上 LN-002 一次性 CLI。本机无 Docker CLI，仅静态审查通过（QA10 记录 `DOCKER-UNAVAILABLE`）。由任务书 B1–B3 覆盖。
4. **真实 Linux systemd 443/udp（v0.2.2）**：非 root `gamelink` + `CAP_NET_BIND_SERVICE` 绑定、`ProtectSystem=strict`/`StateDirectory`/`ReadWritePaths`、`healthcheck`、SIGTERM 优雅停机/重启恢复、CLI 冒烟。本机无 systemd；由任务书 C1–C3 覆盖。
5. **v0.2.0→v0.2.2 保数据升级（及 v0.2.1→v0.2.2 实机路径）**：用随复测包附带的 `game-link-v0.2.0-source.tar.gz`（不可变 `v0.2.0` 标签生成）构建真实 v0.2.0 旧镜像/二进制，创建旧网络/成员/角色/邀请/隧道后，保留卷/配置/证书/私钥/`state.json` 替换为 v0.2.2 启动（不重新 `init`），核对版本、只监听预期端口、原数据仍有效、旧邀请码仍可导入、state v2、无数据丢失。**NOT RUN**；是任务书 B4（Docker）与 C-upgrade（systemd）的必测补测项。协议/数据格式未变只是代码审计结论，不等于升级路径已验证。
6. **真实 Windows 桌面交互（v0.2.2 exe）**：`t3` 重建、`t4` 只读核对哈希/PE/构建信息，均**未启动 release exe**；未做 WebView2 窗口渲染/交互、通知区图标/真实鼠标点击/右键动态菜单/置灰、关闭询问弹窗（默认焦点/Esc/记住选择）、最小化到托盘、OS 关机/注销、任务栏最小化差异、SmartScreen/签名/杀软。由任务书阶段 W 与 [`desktop/README.md`](../desktop/README.md) 第 7 节人工复核。
7. **真实硬件设备指纹与 DPAPI 跨环境**：`MachineGuid`+SMBIOS UUID/卷序列号真实读取、换主板/重装后哈希变化、跨用户/跨机器密文不可解；自动化只用合成指纹，Windows 临时目录真实 DPAPI 已跑但不代表真实硬件变化。
8. **公网/WAN、跨 NAT、真实多台设备、丢包/路径 MTU**：自动化端到端均在回环（`127.0.0.1`、`127.77.x.y`）完成；外部可达性（任务书 D）为条件项，无可控第二台外网主机/防火墙时如实 `NOT RUN`。
9. **GitHub Actions 实际运行、`wails build` 可复现性、代码签名、第三方依赖/供应链审计**：工作流仅本地 YAML/静态检查；重建 exe 未必逐字节复现；exe 未签名；不做供应链审计。
10. **发布冻结动作（captain）**：annotated `v0.2.2` 标签、`game-link-v0.2.2-source.tar.gz`/`.zip`、新版 `dist/SHA256SUMS`、复测交接说明、`dist/compat/game-link-v0.2.0-source.tar.gz` 与 `COMPAT-SHA256SUMS`、推送与 Release 附件尚未完成（`t6` 已清理旧 v0.2.1 归档/旧 `SHA256SUMS`/旧交接并提交 `main`）；归档自身哈希不写入本文件，以冻结后 `SHA256SUMS` 为准。仓库未配置远端时推送与 GitHub Release 上传由维护者执行。

## 6. 已知限制与缺陷状态

- **缺陷状态**：LN-R021-01 为纯测试同步修复，Windows 本机非 `-race` 压力与代码审计通过（`t6` 最终快照复跑定向 100 轮、client 全包 130、同步同类 150 均 PASS），**真实 Linux `-race` 多轮仍待外部复测作为最终关闭依据**；LN-001（测试/文档与 `GLFILE2` 同步）已在 v0.2.1 修复，Linux 运行仍待复测；LN-002 已产品修复（client 2.0.1 引入，2.0.2 沿用）并有 QA 独立回归；LN-003 已在测试夹具侧修复并回归。`t4` 与 `t6` **均未发现新的需要实现方返工的产品缺陷**；无已知阻断/高/中未决产品缺陷。既有安全/功能边界（服务端可见明文、指纹自算可伪造、单房主无 2FA/ACL、无 E2E、UDP 分片可丢等）不变，详见 [`security.md`](security.md) 与 [`faq.md`](faq.md)。
- **测试回退非生产**：非 Windows `secrets.json`（`GLFILE2`，0600）与合成指纹仅用于自动化测试；Linux 构建可做协议/CLI/服务端验证，但不是正式图形产品，不提供 DPAPI/真实硬件指纹语义。Windows 生产始终 `GLDPAPI2`/`secrets.dat`。
- **LN-002 语义边界**：修复保证的是「当前角色可见的邀请历史在就绪时完整、同步失败不静默」；不改变可见范围/历史 128 条淘汰/角色变更使邀请失效等协议语义；离线时仍不能生成/更换邀请码（`RefreshNetwork` 需要网络在线会话）。
- **桌面端**：未签名；真实窗口/托盘/关闭弹窗/关机需人工复核；日志仅内存 ≤500 条；浏览器 `npm run dev`/vitest 的 TS Mock 不是真实 exe 行为；生产 exe 已裁剪演示数据。
- **发布候选数值时效**：exe 候选值冻结于 `t3` 重建/`t4` 与 `t6` 只读复核（15,794,176 字节 / `c321aa3e…2e71b` / PE `0.2.2`/`0.2.2.0`）；若最终发布阶段重建或重新打包，维护者必须按新实测值更新 `README.md`、`release-v0.2.2.md`、`development.md`、`desktop/README.md` 与本文件，并生成匹配的 `SHA256SUMS`。旧 v0.2.1 exe 哈希 `e2ba25a3…7434` 与 v0.2.2 字节数相同但哈希不同，**不得混用**。

## 7. 发布前检查表

| 项 | 状态 | 证据 / 说明 |
|---|---|---|
| 协议/数据格式/端口/产品运行逻辑不变（测试稳定性补丁而非协议升级） | ✅（代码/QA/`t6` 差异审计） | 协议 `2`/`gamelink/2`/datagram 2 未改；`GLI2`/v2/`GLFILE2`/`GLDPAPI2` 未改；Docker 8443、systemd 443 未改；非测试 Go 源码仅版本字符串/注释/帮助横幅；`tests/`/`pkg/` 断言未放宽；QA10/QA-REPORT §10.1 PASS；`t6` 核对 `pkg/`、`docs/protocol.md`、`client/secret_*.go`、`client/fingerprint_*.go`、`deploy/docker-compose.yml`、`deploy/gamelink-server.service`、`deploy/server.example.json`、`go.mod`/`go.sum` 相对 `v0.2.1` 零差异，`server/` 仅 `deploy_test.go` |
| 服务端/客户端/桌面/部署/CI 版本一致（0.2.2 / 2.0.2 / v2） | ✅ | `t1`/`t2`/`t3`/`t4`/`t6`：server 0.2.2（`defaultVersion` 实测 `-X` 覆盖）、client/CLI 2.0.2、desktop 0.2.2/固定 0.2.2.0、Dockerfile/CI `VERSION=0.2.2`、wails/info/backend/package/lock 0.2.2；`version_metadata_v022` PASS；`t6` 临时构建实测 `gamelink-server 0.2.2 (protocol v2)`、`-X main.version=9.9.9` 输出 `gamelink-server 9.9.9 (protocol v2)`、`gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`、`--json version` `version=2.0.2/protocol=2/alpn=gamelink/2` 与 exe 只读 PE `0.2.2`/`0.2.2.0` 一致 |
| LN-R021-01 修复与同类测试同步审计（仅测试） | ✅ Windows 非 `-race` 压力/审计；⏳ **真实 `-race` 待外部** | `t1` + `t4`：`+12/-0` 等待、`testenv_test.go` 两个助手、3 个测试文件同类同步；未删/未放宽断言；定向 `-count=100` 100/100、client 全包 `-count=5 -shuffle=on` 130/130、同类 3 测试各 50/50；负向对照非 `-race` 100/100（说明原竞态需真实 `-race` 复测）；`t6` 最终快照复跑同三项 **100/100、130/130、150/150** 全 PASS，仍非 `-race` |
| LN-001/002/003 继承项回归 | ✅（Windows 可执行范围） | LN-001 静态防漂移 + Windows DPAPI 严格断言 PASS；LN-002 tests 6 + client 50 + 桌面 5 PASS；LN-003 QA04 `-count=100` 100/100、其余 6 测试各 10 轮 60/60；`t6` 最终快照复跑 LN-002 tests 6、client 50、桌面 5 与 QA04 `-count=100` 100/100 全 PASS；Linux 运行待复测 |
| 独立 QA 结论 | ✅ PASS（Windows 本机可执行范围） | [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §10（`t4` 全量 exit 0，未发现新产品缺陷；明确 `-race`/Linux/Docker/systemd/升级 NOT RUN）；`t6` 最终集成复核结论一致（PASS，Windows 可执行范围） |
| 根/桌面质量门、全量测试、无 `.git` 副本、Linux 交叉编译（`t4` QA 轮次） | ✅（Windows/仅编译范围） | 根 `scripts/check.ps1` exit 0（墙钟 91.2s）；`tests -count=2 -shuffle=on` **72 PASS/0 FAIL**（seed `1798170701351905500`，`ok … 127.802s`）；`desktop/scripts/check.ps1` exit 0（14.1s，67 vitest 用例，vite build）；桌面 Go 无缓存 22 顶层 PASS；无 `.git` 255 文件副本 tests 35 PASS+1 SKIP/0 FAIL；Linux 交叉 `build`/`vet`/9 个 `test -c` exit 0（仅编译，不宣称 Linux 运行）；详见 §3.3 |
| **`t6` 最终快照复跑（根/桌面质量门、回归、无 `.git` 副本、Linux 交叉、文档自检/QA09/QA10）** | ✅（Windows/仅编译范围；真实 Linux/`-race` 仍 NOT RUN） | 根 `scripts/check.ps1` exit 0（墙钟 73.6s）；`tests -count=2 -shuffle=on -v` **72 PASS/0 FAIL/0 SKIP**（seed `1798173443153536000`，`ok …/tests 149.484s`）；client restart `-count=100` **100 PASS/0 FAIL**、client 全包 `-count=5 -shuffle=on` **130 PASS/0 FAIL/0 SKIP**、同步 3 测试各 50 轮 **150 PASS/0 FAIL**；QA04 `-count=100` **100 PASS/0 FAIL**；LN-002 tests 6、client 50、桌面 5 全 PASS；`desktop/scripts/check.ps1` exit 0（墙钟 22.1s；67/67）；桌面无缓存 Go **22 PASS/0 FAIL**；Linux 交叉 `build`/`vet`/10 包 `test -c` exit 0（仅编译）；无 `.git` 258 文件副本完整 `tests` **35 PASS + 1 SKIP/0 FAIL**；最终文档后文档自检与 QA09/QA10 在 258 候选通过（见 §4.3 与验收报告 §4） |
| 发布候选 `GameLink.exe` 重建与只读核对 | ✅ 候选完成；最终校验以冻结后 `SHA256SUMS` 为准 | `t3` 重建 `dist/GameLink.exe` **15,794,176 字节 / SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b` / PE `0.2.2`/`0.2.2.0` / mtime `2026-12-25 11:39:37 +08:00`**；`t4` 与 `t6` 只读实测一致（未重建/未启动，`desktop/build/bin` 同哈希同 mtime，PE `0.2.2`/`0.2.2.0`，`NotSigned`，`go version -m` 确认 Go 1.27.5、经本地 `replace ../` 编入根模块）；旧 `e2ba25a3…7434` 仅历史；`t5`/`t6` 未改 exe |
| 当前文档升级、历史归档注记、新增发布/复测/验收文档与索引 | ✅（`t5` 完成文档与 `t6` 完成验收收尾） | README/SECURITY/architecture/development/security/faq/deploy-docker/deploy-systemd 更新为 v0.2.2/2.0.2/`GLFILE2`；v0.2.1 三份文档加历史注记并保留原文；v0.2.0 三份文档注记更新；v0.1.x 归档仅刷新顶部链接；`t5` 新增 `release-v0.2.2.md`/`server-retest-v0.2.2.md`、重写 `release.md`；`t6` 新增 `final-acceptance-v0.2.2.md`，更新本文件/`release-v0.2.2.md`/`server-retest-v0.2.2.md`/README/development 索引与历史验收注记，清理 `dist/` 旧文件并提交 `main`；`t5`/`t6` 未改实现/测试/部署/QA 报告/`desktop/README.md`/`client-v2-api.md`/`protocol.md`（`t6` 仅记录其预存 TOC 锚点问题，未修改协议正文） |
| 文档自检（链接/围栏/表格/敏感）与 QA09/QA10 复跑 | ✅（`t5` 见 §4.2；`t6` 最终文档后见 §4.3） | `t5` 定稿结果见 §4.2；`t6` 最终文档后（258 候选）：QA09/QA10/SecretStoreMagicSync 定向 5 PASS/0 FAIL（`ok …/tests 约 1–2s`，墙钟 约 3–4s）；QA09 `candidates=258 textScanned=245 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33`（合成向量精确放行、无新增违规；`DOCKER-UNAVAILABLE` 仅静态审查）；文档自检 33 个 Markdown/28 个目标文档 exit 0：链接 867、锚点 31、表格 180 全过（仅 `docs/protocol.md:28` 预存 TOC 锚点注记），围栏/敏感/占位/当前文档旧回退魔数均 0 |
| **真实 Linux 多轮 `-race`（至少 3 轮建议 5 轮；client `-race -count=20`+）** | ⏳ **NOT RUN / 待外部（最高优先，放行关键）** | 按 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md) A3 执行；报告交回前不得写成 `-race` 已通过或 LN-R021-01 已关闭（-race 实测） |
| 真实 Linux 复测（无 `.git` 测试/`GLFILE2` 运行分支/属主、LN-002 一次性 CLI、QA04 压力、Docker 8443、systemd 443） | ⏳ **NOT RUN / 待外部** | 按任务书 A1–A5、B1–B3、C1–C3 执行；结论交回前不得写成实机通过 |
| **B4 / C-upgrade：v0.2.0→v0.2.2 保数据升级**（Docker 8443 / systemd 443，使用随附 `game-link-v0.2.0-source.tar.gz` 兼容输入） | ⏳ **NOT RUN / 待外部** | 按任务书 B4、C-upgrade 执行；兼容输入只作旧版构建/升级输入，不混入 v0.2.2 发布校验清单；环境/输入缺失记 `BLOCKED/NOT RUN`，不得默认通过 |
| 真实 Windows 桌面人工复核（v0.2.2 exe，含 LN-002 首屏/重启邀请历史） | ⏳ **NOT RUN / 待人工** | 按任务书阶段 W 与 `desktop/README.md` 第 7 节；未启动 release exe、未绕过/触发 SmartScreen；无 Windows 桌面则如实 `NOT RUN` |
| 外部可达性/防火墙（条件项） | ⏳ 条件执行 / 可如实 `NOT RUN` | 无第二台外网主机或无可控云安全网关时标 `NOT RUN（条件不具备）`，不得推断通过 |
| 最终发布冻结：annotated `v0.2.2` 标签、v0.2.2 源码归档（tar.gz/zip）、含 exe 与归档实际哈希的新 `dist/SHA256SUMS`、交接说明、`dist/compat/` 兼容输入与 `COMPAT-SHA256SUMS`、GitHub Release 附件/推送 | ⏳ **待 captain（`t6` 已清理旧文件并提交）** | `t6` 已删除旧 v0.2.1 归档/旧 `SHA256SUMS`/旧 `RETEST-HANDOFF-v0.2.1.md`，`dist/` 仅保留 `GameLink.exe` 候选；v0.2.2 源码归档、新版 `SHA256SUMS`、交接说明与 `dist/compat/` 兼容输入尚未生成（由 captain 在最终提交上冻结；拟名 `game-link-v0.2.2-source.tar.gz`/`.zip`、`SHA256SUMS`、`RETEST-HANDOFF-v0.2.2.md`、`dist/compat/game-link-v0.2.0-source.tar.gz` + `COMPAT-SHA256SUMS`）。归档与兼容输入哈希不内嵌在会被打进同一归档的文档中，一律以冻结后随附校验文件/交接说明为准。仓库未配置远端，推送与 GitHub Release 上传由维护者执行 |
| `t6` 最终集成验收/候选报告、最终快照复跑 | ✅ **已完成（`t6 [release-v022]`，PASS/Windows 可执行范围）** | [`final-acceptance-v0.2.2.md`](final-acceptance-v0.2.2.md) 已新增并提交 `main`；最终快照证据见 §3.3/§4.3；提交后工作区干净、`git tag -l` 无 `v0.2.2`、未推送、未生成 v0.2.2 归档/新版 `SHA256SUMS`/兼容归档 |

---

*本清单为 v0.2.2 发布候选状态（`t6/release-v022` 集成完成，待 captain 冻结）：测试同步修复、版本元数据、桌面重建、独立 QA、文档更新与最终集成验收/候选复跑/`dist/` 旧文件清理均已完成并提交 `main`；captain 的冻结动作（annotated `v0.2.2` 标签、v0.2.2 源码归档、新版 `SHA256SUMS`、交接说明、`dist/compat/` v0.2.0 兼容测试输入、推送/Release）尚未执行。最终交付以随附 `SHA256SUMS`、`COMPAT-SHA256SUMS`/交接说明与实际文件为准；真实 Linux 多轮 `-race`、Docker/systemd 实机、v0.2.0→v0.2.2 保数据升级与真实 Windows 桌面人工复核仍待外部完成。*
