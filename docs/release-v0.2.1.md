# Game Link（鸽链）v0.2.1 发布说明与升级指南

> **历史存档注记（v0.2.2 时添加，v0.2.3/v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文是 **v0.2.1** 发布时的原文，仅作历史基线与 v0.2.1 修复记录（LN-001/002/003）。文中版本号、exe 大小/SHA-256/PE、源码归档、验证数字与发布状态**均针对 v0.2.1，不是 v0.2.4 的校验值或当前发布状态**。v0.2.3（客户端运行时修复 LN-R022-01 + 测试稳定性强化）已冻结并完成外部 Linux 复测；v0.2.2（仅测试同步补丁 LN-R021-01）归档于 [`release-v0.2.2.md`](release-v0.2.2.md)，v0.2.3 归档于 [`release-v0.2.3.md`](release-v0.2.3.md)。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 LN-001/002/003 在 v0.2.3 外部复测中继承 PASS，v0.2.4 保持。v0.2.1 的最终集成验收与旧任务书同样仅作历史归档（[`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)、[`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)）。下文正文保留 v0.2.1 原文。

> **版本**：`0.2.1`（补丁版本；协议仍为 `gamelink/2`；服务端 `0.2.1`、桌面 `0.2.1`、客户端核心/CLI `2.0.1`）　**日期**：2026-12-25（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是面向用户、部署者与升级者的 v0.2.1 简版发布说明；完整发布清单、交付物位置、已执行证据、未实跑边界与检查表见 [`release.md`](release.md)。协议契约见 [`protocol.md`](protocol.md)（v0.2，`gamelink/2`，本补丁未改协议正文），安全边界见 [`security.md`](security.md)，独立 QA 复验见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §9，Linux 聚焦复测任务书见 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)。v0.2.0 与 v0.1.x 的发布说明仅作历史归档：[`release-v0.2.0.md`](release-v0.2.0.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.0.md`](release-v0.1.0.md)。
>
> 文中所有地址、域名、密钥、指纹、邀请码均为占位符或合成示例；**不要在真实部署中照抄任何示例密钥/邀请码**。
>
> **发布状态（冻结后）**：`t1`–`t6` 的实现/测试/桌面重建/独立 QA/文档更新/最终集成均已完成；Windows 单 exe 由桌面工程师以修复后的 client 2.0.1 重建，独立 QA 与最终集成只读复核一致（未重建、未启动）。captain 已在最终发布提交上创建 annotated `v0.2.1` 标签，并在本地 `dist/` 生成、冻结 `game-link-v0.2.1-source.tar.gz`、`game-link-v0.2.1-source.zip`、含实际 SHA-256 的 `SHA256SUMS` 与 `RETEST-HANDOFF-v0.2.1.md`；旧 v0.2.0 归档/校验/交接已清理。仓库未配置远端，推送与 GitHub Release 上传由维护者执行；最终交付物与校验值以随附 `SHA256SUMS` 与实际文件为准。真实 Linux 复测、`-race` 与真实 Windows 桌面人工复核仍未完成，本文不宣称这些项目已通过。

## 1. 本版要点

v0.2.1 是 **v0.2.0 的补丁版本**，不引入新协议/新功能：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLDPAPI2` 客户端密文、权限模型与部署端口（Docker **8443/udp**、systemd **443/udp**）全部保持不变。修复三项在 v0.2.0 Linux 复测中定位的问题：

| 编号 | 范围 | 问题根因 | v0.2.1 修复 | 用户可见影响 |
|---|---|---|---|---|
| **LN-001** | 测试/文档与实现不同步（非产品运行时故障） | 非 Windows 的测试回退文件密钥存储实现为 `GLFILE2`（`secrets.json`，0600，后端 `file-test-fallback`；**仅测试回退**），v0.2.0 的 QA 断言、扫描正则、日志与当前文档误写旧魔数，Linux 上运行 `TestQA09_RuntimeArtifactsContainNoKeys` 会失败 | QA 断言/正则/日志统一为 `GLFILE2`，新增 `TestQA09_SecretStoreMagicSync` 静态防漂移；当前 QA 报告与 `development.md`/`security.md` 同步；Windows 生产仍严格断言 `GLDPAPI2`/`secrets.dat`，未放宽 | 无运行时行为变化；Linux 上非 Windows 测试回退分支可正确验证。**真实 Linux 运行仍待复测**（Windows 仅静态核对/交叉编译） |
| **LN-002** | 客户端修复（产品行为） | 成员/管理员在 `WaitReady`/上线前，初始 `INVITE_LIST` 尚未同步应用；重新打开或一次性 CLI 查询 `invite list` 时可能拿到空/不完整历史，靠后续刷新才补齐 | 初始邀请列表在进入在线状态前同步并应用（带重试、事件代次保护、关闭分类、角色变化主动重拉）；`Status.Invites` 读取时按当前角色二次过滤；`RefreshNetwork` 不再静默吞邀请同步错误（取消→`CANCELED`、超时→`TIMEOUT`）；CLI `invite list` 同步 `RefreshNetwork`；客户端/CLI 版本升到 **`2.0.1`**，桌面 exe 编入修复后的 client 2.0.1 | 管理员/玩家重新打开桌面或一次性 CLI 查询时**立即**得到完整可见历史（自己的 `replaced`/`invalid/role_changed`/`active` 等，管理员另含当前玩家/访客记录；不含房主/同级管理员；访客仍为空）；可见范围、权限与邀请码格式不变 |
| **LN-003** | 测试夹具竞态（不改产品） | QA04 重启测试在服务端停机后立即重启，等待条件可被停机前遗留的旧在线状态提前满足，随后回显拨号撞上旧连接拆除/重连过渡而偶发 EOF；修复前本机 `-count=200` 可复现 35 FAIL | 夹具新增 `restartWithClients` 确定性屏障：停机→等所有重连客户端进入重连且旧在线态作废→才启动新服务端；加强重启前在线/快照校验与重启后 `Revision` 严格递增断言；其余两处 raw-only `restart()` 审计安全加注释 | 产品服务端/客户端数据面逻辑未改；QA04 修复后 `-count=50`=50/50、`-count=200`=200/200 PASS |

### 1.1 版本标识（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.1 标识 |
|---|---|
| `gamelink-server` | `gamelink-server 0.2.1 (protocol v2)`；`defaultVersion="0.2.1"`，`-ldflags "-X main.version=..."` 覆盖保留；`deploy/Dockerfile` 默认 `ARG VERSION=0.2.1`；CI `docker` 作业 `--build-arg VERSION=0.2.1` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`；`client.ClientVersion="2.0.1"`；HELLO 上报 `protocol=2`、客户端版本 `2.0.1` |
| `GameLink.exe` | PE `ProductVersion`/`FileVersion=0.2.1`，固定版本 `0.2.1.0`，`ProductName=Game Link（鸽链）`，`FileDescription=Game Link（鸽链）桌面客户端`；`desktop/wails.json` 与前端 `package.json`/`package-lock.json` 版本 `0.2.1`；未签名 |
| 协议/数据 | `ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2`、配置/状态 `version: 2`、`GLDPAPI2`（均未变） |

版本字符串升级不代表协议升级：v0.2.1 与 v0.2.0 的线路格式、状态/配置校验和错误码语义相同。

## 2. 升级须知（先读）

### 2.1 从 v0.2.0 升级：兼容的保数据补丁升级

**不需要重新初始化、不需要清空数据、不需要轮换证书/建房密钥，也不需要重新分发仍然有效的 `GLI2` 邀请码。** 建议先备份，然后把服务端与**所有**客户端一起升级到 0.2.1，保持版本一致：

- **Docker**：按 [`deploy-docker.md`](deploy-docker.md) 第 10.3 节，备份 `deploy/data` → `docker compose build`（默认 `VERSION=0.2.1`）→ `docker run --rm gamelink-server:local version` 核对 `gamelink-server 0.2.1 (protocol v2)` → `docker compose stop`（优雅停机）→ `up -d` 保留原卷/原证书。**不要**执行 `down -v` 或删除数据卷；首次启动仍只监听 **8443/udp**，既有加固模板（非 root `65532`、只读根、host 网络、无任何 capability）未变。
- **systemd（原生二进制）**：按 [`deploy-systemd.md`](deploy-systemd.md) 第 10.3 节，备份 `/etc/gamelink` 与 `/var/lib/gamelink/state.json` → 停服务 → 备份并替换 `/usr/local/bin/gamelink-server` 为 0.2.1 → 启动。保留 `version: 2` 的配置、证书/私钥与原 `state.json`；沿用原证书则客户端固定指纹不变，网络/角色/隧道/邀请/封禁延续。默认仍 **443/udp** + `CAP_NET_BIND_SERVICE`。
- **Windows 桌面客户端**：退出旧客户端，备份并替换为 v0.2.1 的 `GameLink.exe`（核对第 3 节候选大小/SHA-256/PE，最终以随附 `SHA256SUMS` 为准）；**保留原数据目录**（`%APPDATA%\GameLink` 或你的 `GAMELINK_DATA_DIR`）。`config.json`/`state.json`（v2）与 `secrets.dat`（`GLDPAPI2`）格式未变，重启后恢复服务器、固定指纹、网络与当前邀请码；「关于」应显示 `0.2.1`。管理员/玩家可在生成/替换邀请码并真实退出重启后核对首屏邀请记录立即完整（LN-002）。
- **CLI/客户端核心**：替换为用当前源码构建的 `gamelink-client` 2.0.1（`--version` 核对 `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`）；数据目录不变。`invite list` 会先同步刷新再输出，一次性进程也应立即得到完整可见历史；若同步被取消/超时，分别报告 `CANCELED`/`TIMEOUT`，不再静默返回不完整结果。

**回滚**：保留旧二进制/镜像与升级前备份即可回退到 v0.2.0（数据格式相同）；若曾用 v0.2.1 写入新状态而旧版本无法解释，应同时恢复升级前 `state_file`/数据目录备份。不要混用旧版客户端/服务端作为长期方案；遇到问题先统一版本再定位。

### 2.2 从 v0.1.x 升级：仍不兼容，全新初始化

该边界自 v0.2.0 起、v0.2.1 沿用：旧 `GLI1` 邀请码、v1 `server.json`/`state_file`、客户端 v1 `config.json` 与 `GLDPAPI1` 密文均被拒绝且不迁移。必须备份并归档旧数据 → 用 v0.2.1 **全新 `gamelink-server init`**（Docker 必须 `--listen 0.0.0.0:8443`；systemd `--listen 0.0.0.0:443` 与原生 v2 路径）→ 空状态启动 → 客户端清空旧数据目录并用 v0.2.1 exe 重新添加服务器/固定新指纹/重建网络 → 重新分发 `GLI2` 邀请码。完整步骤见 [README「从 v0.1.x 升级」](../README.md#从-v01x-升级到-v022不兼容全新初始化)、[`deploy-docker.md`](deploy-docker.md) 第 10.4 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.4 节；原兼容性矩阵与旧产物记录见历史 [`release-v0.2.0.md`](release-v0.2.0.md) 第 2 节。旧 v0.2.0 的 exe/源码归档哈希仅作历史，**不要**拿旧哈希校验 v0.2.1 产物。

## 3. 产物、校验值与获取方式

> 仓库与源码归档不随附预编译的 `gamelink-server`/`gamelink-client`；`GameLink.exe` 作为 Release 附件单独上传（被 `.gitignore` 忽略，不提交进 git）。**最终校验值以随附 `SHA256SUMS` 与实际交付文件为准**；源码归档哈希只写在随附 `SHA256SUMS`，不内嵌在会被打进同一归档的文档中。

| 产物 | 位置 / 构建方式 | 校验信息 |
|---|---|---|
| `GameLink.exe`（Windows x64 单文件，未签名） | 发布附件；仓库构建输出 `dist/GameLink.exe`（= `desktop/build/bin/GameLink.exe`），由 `pwsh -NoProfile -File desktop/scripts/build.ps1` 生成（`t3` 重建） | **v0.2.1 发布资产（冻结）**：**15,794,176 字节 / 约 15.06 MB**；SHA-256 **`e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`**；PE `FileVersion`/`ProductVersion=0.2.1`（固定 `0.2.1.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`；未签名（`NotSigned`）。`dist` 与 `desktop/build/bin` 同哈希同大小同 mtime `2026-12-25 02:48:18`。独立 QA 与 `t6` 只读复核一致（未重建/未启动）；若维护者之后重建得到不同哈希，以新实际产物与随附 `SHA256SUMS` 为准，并同步更新文档 |
| 历史 `GameLink.exe`（v0.2.0） | 仅历史归档记录 | 15,782,400 字节 / SHA-256 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2` / PE `0.2.0`（固定 `0.2.0.0`）。**不是 v0.2.1 的校验值**，不要混用 |
| 源码归档 `game-link-v0.2.1-source.tar.gz` / `.zip` | captain 已在最终发布提交上 `git archive` 生成并冻结；顶层 `game-link-0.2.1/`；仅含 254 个受控文件，不含 `.git/`、`.tools/`、`.agent-teams/`、`node_modules/`、构建产物/缓存、真实配置/证书/密钥/状态/日志 | SHA-256 **见随附 `SHA256SUMS`**（不内嵌自引用哈希）；Linux 测试方按 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 第 2 节校验。`dist/` 另含 `SHA256SUMS`（exe+两个归档三行）与 `RETEST-HANDOFF-v0.2.1.md`；旧 v0.2.0 归档/校验已清理 |
| `gamelink-server`（从源码构建） | `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.1" -o bin/gamelink-server ./cmd/gamelink-server`；容器 `docker build --build-arg VERSION=0.2.1 -f deploy/Dockerfile -t gamelink-server:local .`（Dockerfile 默认即 `0.2.1`） | 默认 `version` → `gamelink-server 0.2.1 (protocol v2)` |
| `gamelink-client`（客户端核心/测试 CLI，从源码构建） | `go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client` | `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)` |
| 独立 QA 报告 | [`tests/QA-REPORT.md`](../tests/QA-REPORT.md)（§9 为 v0.2.1 复验；§0–§8 为 v0.2.0 基线原文，独立归档 [`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)；更早 [`tests/QA-REPORT-v0.1.1.md`](../tests/QA-REPORT-v0.1.1.md)） | 结论 **PASS（Windows 本机可执行范围）**；未实跑边界见 §4 |

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# v0.2.1 候选值：e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434
(Get-Item .\dist\GameLink.exe).Length
# v0.2.1 候选值：15794176
```

```bash
sha256sum GameLink.exe     # 以 Release 随附 SHA256SUMS 为准
```

自行从源码重建的 exe 未必逐字节可复现；以随附 `SHA256SUMS` 为准。exe 未做代码签名，首次运行可能触发 Windows SmartScreen；本文不承诺无警告，也不绕过 SmartScreen。

## 4. 验证结果与未实跑边界（如实披露）

**已在 Windows 开发机实际执行并通过的证据**（完整命令/耗时/日志见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §9、[`release.md`](release.md) §3 与 [`release-v0.2.0.md`](release-v0.2.0.md) 历史基线；全部使用合成证书/密钥/指纹与回环地址）：

- **独立 QA（`t4`，PASS，Windows 本机可执行范围）**：36 个顶层测试；`tests/ -count=2 -shuffle=on` → 72 PASS / 0 FAIL（`ok … 131.734s`，墙钟约 133.6 秒）。根 `scripts/check.ps1` exit 0（gofmt/vet/test/build，墙钟约 74.6 秒）；`desktop/scripts/check.ps1` exit 0（`tsc --noEmit`、vitest 7 文件 67 用例、vite 生产构建 JS 361.58 kB/gzip 112.13 kB、Go gofmt/vet/test）；桌面 Go 无缓存 `go test ./... -count=1 -v` exit 0（`desktop`：`FullFlow`、`CloseReleaseAndRestart`、`MemberInviteHistoryAtOnline` 三个真实 server/client 集成测试 + 6 单测；`desktop/shell` 13 用例）。
- **LN-001 回归**：`TestQA09_RuntimeArtifactsContainNoKeys` Windows 运行分支 PASS（host/guest `dpapi`/`secrets.dat`，无明文）；`TestQA09_SecretStoreMagicSync` PASS（静态核对 `GLFILE2`/`GLDPAPI2`）；Linux 交叉 `build/vet/test -c` 通过（仅编译，`go list ./client` 确认 Linux 选 `secret_other.go`/`fingerprint_other.go`）。**Linux 上 `GLFILE2` 断言/0600/日志与全量 `tests` 的真实运行未执行。**
- **LN-002 回归**：`TestQA02_LN002...AtReady`（真实 server + 真实 `client.Manager`，管理员 m 12 轮/玩家 p 12 轮/另一管理员 n 4 轮/访客 g 4 轮共 32 轮）在 `WaitReady` 返回后立即读取 `Status().Invites` 均精确完整，角色可见范围正确，当前邀请码匹配，JSON 无密钥字段；`TestQA02_LN002...CLIInviteListSubprocess`（真实 `cmd/gamelink-client` OS 子进程，管理员 `invite list --json`×5、玩家×6、房主×1、`invite show`×2、`version`×2）全部 PASS；桌面 `MemberInviteHistoryAtOnline`（真实 server 0.2.1 子进程 + 真实 client 2.0.1，管理员/玩家/访客、退出重启、首份 `state-changed`）`-count=1` 与 `-count=10` 通过。客户端包内新增 5 个回归 + 1 个真实 server/CLI 端到端回归，`t2` 报告重复 20 轮、子进程冒烟 6+6 次全部完整。**未发现新缺陷。**
- **LN-003 回归**：修复前基线 QA04 `-count=200` → 35 FAIL（全部 `qa_persistence_test.go:484` EOF/强制关闭）；修复后 `-count=50` → 50 PASS / 0 FAIL，`-count=200` → 200 PASS / 0 FAIL；其余两处 raw-only restart 各 `-count=10` 全过（10+10 PASS，`ok … 26.270s`）。未用固定 sleep 掩盖、未弱化断言，产品数据面未改。
- **版本/部署断言与产物只读复核**：`t1` 构建运行 `version` 输出精确 `gamelink-server 0.2.1 (protocol v2)`、ldflags 覆盖有效；`t2` CLI `version`/`--version` 精确 `2.0.1`；QA10 `version_metadata_v021`（wails/info 固定 `0.2.1.0`/`0804`/`0409`/package/lock `0.2.1`、server `0.2.1`、CI/Dockerfile `VERSION=0.2.1`、协议 `2`/`gamelink/2`/`datagram2`）与 dockerfile/compose/systemd/示例配置全部 PASS；`dist/GameLink.exe` 15,794,176 字节、SHA-256 `E2BA…7434`、PE `0.2.1`/`0.2.1.0` 与 `desktop/build/bin` 同哈希同 mtime，和 `t3` 交付一致。QA09 在最终候选集通过（合成向量精确放行，无新增违规）；无 `.git` 受控源码副本 `tests` 完整通过（35 PASS + 1 SKIP 防递归，0 FAIL）。
- **文档（`t5/docs-v021`）**：README、SECURITY、architecture、development、security、faq、deploy-docker、deploy-systemd 更新为 v0.2.1 / 2.0.1 / `GLFILE2`，v0.2.0 发布/验收文档加历史注记并保留原文；新增本文、[`release.md`](release.md) v0.2.1 与 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)。文档自检与 QA09/QA10 复跑结果记录于 [`release.md`](release.md) §4；`tests/QA-REPORT.md`、`desktop/README.md`、`docs/client-v2-api.md`、`docs/protocol.md` 未由本任务改动。
- **最终集成（`t6/release-v021`，最终快照复跑）**：相对 `v0.2.0` 变更面 **57 文件（50 修改 + 7 新增）**，`pkg/`/`docs/protocol.md`/`client/secret_*.go` 零差异、`server/` 仅 `deploy_test.go` 随版本更新；`scripts/check.ps1` exit 0（墙钟 **69.7s**）；`desktop/scripts/check.ps1` exit 0（vitest 7 文件 67 用例、vite 生产构建 JS 361.58 kB/gzip 112.13 kB、Go 全过）；桌面 Go 无缓存 `desktop` 2.230s + `desktop/shell` 0.077s 全 PASS；`tests/ -count=2 -shuffle=on -v` **72 PASS/0 FAIL**（seed `1798141731027079200`，`ok … 128.762s`）；LN-002 回归客户端 5 用例 ×5 + CLI 端到端 ×5、QA 真实 Manager/真实 CLI ×5、桌面 ×10 全部 PASS；QA04 `-count=100`=**100 PASS/0 FAIL**（`ok … 27.439s`）；raw restart 各 ×5 全过；最终快照 QA09/QA10 PASS；无 `.git` 受控源码副本全量通过；Linux 交叉 `build`/`vet`/9 个 `test -c` 全 0（仅编译）；临时构建实测 server `gamelink-server 0.2.1 (protocol v2)`（`-X main.version=9.9.9` 覆盖生效）、client `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`；exe 只读核对与候选值一致（15,794,176 字节 / `e2ba25a3…7434` / PE `0.2.1`/`0.2.1.0` / `NotSigned`）；`dist/` 旧产物与 `.tools/tmp` 遗留临时二进制/目录已清理；受控改动已提交 `main`，**未 tag/未推送/未生成归档或新版 `SHA256SUMS`**。完整证据/边界/交接清单见 [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md) 与 [`release.md`](release.md) §4.3。

**未在真实环境执行、不得写成已通过的边界**：

1. **真实 Linux 运行**：Docker 8443/udp 的 0.2.1 构建/版本/启动/健康/只读/host/持久化/重启、v0.2.0→0.2.1 保数据升级与 v0.1.x 全新初始化抽检；systemd 443/udp 的非 root + `CAP_NET_BIND_SERVICE`、`ProtectSystem=strict`、`healthcheck`、SIGTERM 重启恢复与 0.2.0→0.2.1 升级抽检；Linux 上 `go test -race -count=1 ./...`；Linux 专属 `server/init_owner_unix_test.go` 属主保留测试；Linux 上 `TestQA09_RuntimeArtifactsContainNoKeys` 的 `GLFILE2`/0600/日志断言、`secrets.json` 回退与合成指纹分支、全量 `tests` 与乱序两轮；QA04 的 Linux 压力多轮。本机 Windows 无 Docker/systemd/gcc，`TestQA10` 记录 `DOCKER-UNAVAILABLE`，交叉编译不等于 Linux 运行。**交由外部测试机按 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 复测，报告交回前不得写成实机通过。**
2. **真实 Windows 桌面人工**：`dist/GameLink.exe`（v0.2.1）的启动、WebView2 窗口渲染/交互、通知区托盘左键/双击/右键动态菜单/置灰与通知气泡、关闭询问三态与「记住选择」、最小化到托盘、`WM_QUERYENDSESSION` 关机/注销、任务栏最小化差异、SmartScreen/代码签名/杀软。`t3` 仅构建并跑 App 绑定级 Go 集成与前端测试，`t4` 只读核对哈希/PE；**未启动 release exe**。按 [`desktop/README.md`](../desktop/README.md) 第 7 节与复测任务书阶段 W 在可交互桌面会话人工复核或如实标 `NOT RUN`。
3. **真实硬件设备指纹**（`MachineGuid`+SMBIOS UUID/卷序列号真实读取、换主板/重装后哈希变化、真实 DPAPI 跨用户/跨机器不可解）与真实多设备/公网 WAN/跨 NAT/丢包/路径 MTU：自动化只用合成指纹与回环地址；Windows 临时目录的真实 DPAPI 加密存储已由 QA 运行验证，但不代表真实硬件变化已实跑。
4. **GitHub Actions 实际运行**（本地仅 YAML/静态断言）、**代码签名**、第三方依赖/供应链审计；真实 Linux 上的 Docker 镜像拉取/构建环境、真实 systemd 主机。
5. **v0.2.1 的发布冻结**（annotated `v0.2.1` 标签、`dist/` 源码归档与新版 `SHA256SUMS`、复测交接文件、GitHub Release 附件与推送）：captain 已完成本地冻结——在最终发布提交上创建 annotated `v0.2.1` 标签，生成 `game-link-v0.2.1-source.tar.gz`/`.zip`、`SHA256SUMS`（三行实际校验值）与 `RETEST-HANDOFF-v0.2.1.md`；仓库未配置远端，**推送与 GitHub Release 附件上传仍由维护者执行**。

## 5. 发布后人工复核与外部复测

- **Linux 聚焦复测**：按 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 执行 A1 版本/构建、A2 无 `.git` 全量与 `-count=2 -shuffle=on`、A3 `-race`/Unix 属主、A4.4/A4.6 管理员/玩家一次性 CLI `invite list` 历史完整（LN-002 回归）、QA04 重启压力（如 `-count=20/50`）与整体 `tests`、B Docker 8443 与 C systemd 443 的 0.2.1 版本/持久化/升级抽检；D 外部可达性与 W Windows 人工为条件项，不具备条件如实标 `NOT RUN`。完整 v0.2.0 语义脚本仍可参考历史 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)（版本号替换为 0.2.1/2.0.1）。归档完整性以随附 `SHA256SUMS` 为准。
- **Windows 人工复核**：见 [README「Windows 人工复核清单」](../README.md#windows-单-exe-使用流程) 与 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md) 阶段 W，重点包含 LN-002 邀请记录首屏/重启完整性。

## 6. 已知限制（摘要，完整见安全文档与 FAQ）

- 服务端可见明文中继内容（两段 TLS 1.3，不是端到端加密/VPN）；设备指纹是客户端自算哈希，可伪造/复制，不是硬件认证或匿名化；移出后同指纹无法在本网络重新加入，但换新设备+有效邀请码可作为访客加入。
- 单房主主体、无 2FA/多房主/加入审批/按成员或服务的 ACL；邀请码是持有即凭证但仅访客；过期不撤销既有成员；网络内所有已绑定成员都可访问非自有在线隧道。管理员不是第二房主，不能管理管理员/房主。
- 指纹变化/重装/换硬件会使旧本地身份作废（需新码）；纯内存模式（`--no-state`）重启丢失全部网络/角色/邀请/封禁；`state_file` 或客户端 `secrets.dat` 丢失不可从服务端/对方恢复。`state_file` 含成员资料与哈希元数据，须 0600 并加密备份。
- UDP 分片丢一片整条丢弃；仅 IPv4 回环映射；图形客户端仅 Windows 且未签名；Docker 默认 8443/udp、systemd 默认 443/udp；v0.2.x（当前 v0.2.1）与 v0.1.x 不兼容、不迁移。
- 桌面日志仅内存（≤500 条，重启清空）；浏览器 `npm run dev`/vitest 的 TS Mock 仅用于界面预览/测试，不代表真实核心；生产 exe 已裁剪 Mock 与演示数据。非 Windows 的 `secrets.json`（`GLFILE2`）与合成指纹仅为测试回退，不提供生产安全语义。

## 7. 相关文档

- [`README.md`](../README.md)：总览、功能、角色权限矩阵、从 v0.1.x 全新初始化与 v0.2.0→v0.2.1 升级提示、Windows 人工复核清单、安全提示、已知限制与验证边界
- [`release.md`](release.md)：v0.2.1 完整发布清单（交付物、校验值位置、构建/使用命令、已执行证据、未实跑边界、发布检查表）
- [`final-acceptance-v0.2.1.md`](final-acceptance-v0.2.1.md)：v0.2.1 最终集成验收报告（PASS/Windows 可执行范围、差异/版本/产物核对、质量门与回归证据、`dist/` 清理记录、未实跑边界、captain 冻结交接清单）
- [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)：Linux 聚焦复测任务书（安全规则/交付校验/验收/报告格式自包含）
- [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §9：v0.2.1 独立 QA 复验；[`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)：v0.2.0 QA 原文归档
- [`protocol.md`](protocol.md) / [`protocol-v2-notes.md`](protocol-v2-notes.md) / [`client-v2-api.md`](client-v2-api.md)：协议契约（未变）、实现速查、客户端 API
- [`architecture.md`](architecture.md) / [`security.md`](security.md) / [`faq.md`](faq.md)：架构与状态语义、威胁模型与指纹/邀请/拉黑边界、常见问题（含 A7 v0.2.1 变更）
- [`deploy-docker.md`](deploy-docker.md) / [`deploy-systemd.md`](deploy-systemd.md)：部署、持久化备份、轮换与升级（第 10.3 节 v0.2.0→v0.2.1；第 10.4 节 v0.1.x 全新初始化）
- 历史基线：[`release-v0.2.0.md`](release-v0.2.0.md)、[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)、[`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)、[`tests/QA-REPORT-v0.2.0.md`](../tests/QA-REPORT-v0.2.0.md)（均仅作 v0.2.0 记录，版本/哈希/结论不适用于 v0.2.1）

---

*本文档已按 v0.2.1 冻结后状态更新：captain 已创建 annotated `v0.2.1` 标签并生成源码归档、新版 `SHA256SUMS` 与复测交接说明；仓库未配置远端，推送与 GitHub Release 上传由维护者执行；最终校验值以随附 `SHA256SUMS` 与实际交付文件为准。*
