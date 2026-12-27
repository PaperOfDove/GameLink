# Game Link（鸽链）v0.2.5 服务端 Linux 聚焦复测任务书（0.2.5/VLAN/扩展离线复验、LN-R024-01 长压、多轮完整 `-race`、Docker/systemd 0.2.5 冒烟；含 Windows 真实 Wintun/双机/UAC/防火墙人工清单）

> **历史归档注记（v0.2.6 时添加，2026-12-27）**：本文是 **v0.2.5 的 Linux 聚焦复测任务书原文**，仅作历史记录与 v0.2.5 步骤参考，**原文不重写、不适用于 v0.2.6**。v0.2.6 的外部复测请使用 [`server-retest-v0.2.6.md`](server-retest-v0.2.6.md)（完整交付资产核对、LN-R025-01/02/03 定向复验、A3.1 完整多轮 `-race` 关闭判定、Docker 0.2.5→0.2.6 与 systemd 抽检）。当前版本为 **v0.2.6**（稳定性与测试可靠性补丁：CI-01、LN-R025-01/02/03 修复、LN-R025-04 文档更正、LN-R025-05/06；协议仍 `gamelink/2`；服务端 `0.2.6`、客户端核心/CLI `2.0.6`、桌面 `0.2.6`；官方扩展 `virtual-lan 1.0.0` 不变、不重发）；当前文档见 [`release-v0.2.6.md`](release-v0.2.6.md)、[`release.md`](release.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §14。**v0.2.5 外部复测结果（仓库外 `retest-report-v0.2.5.md` 摘要）**：A1/A2/A4/A5/C 为 0.2.5 系统级 PASS；**A3.1 8 轮中 5 PASS/3 FAIL**，暴露 LN-R025-01（第 2 轮 `TestMultiOwnerTCPAndUDP` `PORT_CONFLICT`）、LN-R025-02（高负载权威失败码退化）、LN-R025-03（第 8 轮 4 vCPU 高负载 VLAN 重连 8s 超时），三者均已在 v0.2.6 修复；**B Docker BLOCKED**（测试机出口拒绝 `gcr.io`/`proxy.golang.org`）；**D/W NOT RUN**；外部机仅收到 `tar.gz`，exe/`source.zip`/扩展 zip 校验未执行；LN-R024-01 与 LN-R023-01 因 A3.1 未全绿未正式关闭，待 v0.2.6 外部完整多轮 `-race` 全绿；v0.2.5 外部未整体全绿、不得写成外部已通过。**原文已知错误（LN-R025-04）**：本文 §3 B3 中“CLI 无 VLAN 子命令”的括注不准确——实际 `gamelink-client 2.0.5` 与 `2.0.6` 已含 `vlan capabilities/status/refresh/rooms/room/create/update/delete/join/leave/lease/stats/listen` 子命令（见 [`release-v0.2.6.md`](release-v0.2.6.md) §3.3、[`development.md`](development.md) §5.2）；本文保留原样仅作历史。本文中“任务书日期/待外部/尚未执行”等表述为 v0.2.5 历史状态。**v0.2.6 的外部 Linux 完整多轮 `-race`、Docker/systemd 0.2.6 实机、GitHub Actions 全部 job 与 Release 尚未实跑，不预填通过。**

> **交付对象**：能够登录/操作一台（或两台）Linux 测试机的测试 Agent 或工程师；以及可访问两台真实 Windows 主机/可交互 Windows 桌面会话的复核人员。本任务书自包含，不需要阅读先前对话；交付归档、校验方法、命令、验收标准与报告格式均在本文。
> **被测版本**：Game Link（鸽链）**`v0.2.5`**（**功能版本**：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议 **`gamelink/2`**；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`；配置与状态 `version: 2`；扩展 `virtual-lan 1.0.0`）。
> **任务书日期**：2026-12-27（Asia/Shanghai）。**报告交付**：`retest-report-v0.2.5.md`（或等价命名，放在被测源码副本之外）。
> **任务书依据**：[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13、[`release.md`](release.md)、[`release-v0.2.5.md`](release-v0.2.5.md)、[`virtual-lan.md`](virtual-lan.md)、[`extensions.md`](extensions.md)。技术契约由仓库维护；本任务书只负责复测步骤、验收口径与报告格式，**不修改被测源码/测试/部署**。

> **本版仍需外部复测的原因**：v0.2.5 改动了服务端（VLAN 控制面/数据面/持久化/限速）、客户端核心（VLAN 通道/API/能力回退）、helper、桌面与大量测试；开发机只能提供 Windows 本机 + WSL2 Linux（同一主机虚拟化）证据，且真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2、Docker/systemd 实机均未实跑（**真实 GitHub Actions/Release 在线发布、raw `main` 清单与 Release 资产下载已由 captain 实测通过，不属本任务必跑项**）。外部独立 Linux 主机上的多轮完整 `-race`、旧端口映射/邀请/角色/锁/配额回归、QA04/QA06 长压、Docker/systemd 0.2.5 冒烟与离线扩展发布物校验是发布质量结论的外部依据；Windows 的真实驱动/系统行为必须由人工按清单复核。请逐项记录 **PASS / FAIL / NOT RUN / BLOCKED** 与可复核证据；**不得预填结论，不得因某一项无法执行而把整体写成通过**。

---

## 0. 范围、安全规则与已知基线

### 0.1 本版范围与继承项

| 编号 | 范围 | 外部复测关注点 |
|---|---|---|
| **LN-R024-01**（v0.2.5 修复；`tests/`，非产品缺陷） | 跨客户端测试快照同步缺口 | QA06 在房主/管理员改变锁或启停状态后，旧测试只等不完整快照就断言；v0.2.5 在 `tests/` 引入 `qaWaitTunnelAdminLock`/`qaWaitTunnelHostLock`/`qaWaitTunnelUnlockedDisabled`/`qaWaitSnapshotView`/`qaDialTCPReady` 等，等待 actor 自己的公开快照（完整锁级别/actor/enabled/offline；解锁后 `lock=nil && disabled && offline`）再断言，并补齐 joinWith/setRole、QA08、QA01 预检、QA03 KickMember、QA05 TCP 回环监听就绪窗口。**未改产品/client 运行时，未弱化断言**。本机：QA06 `-count=200` 200/200、QA04 `-count=300/500` PASS、全量乱序 102 PASS×2、WSL2 race/压力全过。**外部 A5 的 QA06 `-count=200` 与 QA04 `-count=300/500` 全 PASS 是关闭依据** |
| **v0.2.5 服务端可选 VLAN**（`server/vlan*.go`、`pkg/protocol/vlan*.go`、`pkg/config/state.go`） | 协议仍 `gamelink/2`；新增能力 `"vlan"`（默认启用；不新增端口/配置字段）与消息 `CAPABILITY_QUERY 0x20`、`VLAN_ROOM_LIST/CREATE/UPDATE/DELETE/JOIN/LEAVE/LEASE_REQUEST 0x21..0x27`（响应 `0xA1..0xA7`）、`EVENT_VLAN_STATE 0x48`；房间/租约持久化 `state_file` v2 可选 `vlan`；权限/隔离/限速；数据面 kind=2 QUIC DATAGRAM 分片/重组/IPv4 校验/单播/子网广播/受限广播/组播房间内转发；无出口 | 旧协议/旧端口映射/邀请/角色/锁/配额语义不变；新服务端对旧客户端兼容（旧客户端不发送 `"vlan"`、不收 VLAN 事件）；旧服务端对新客户端返回 `UNSUPPORTED_MESSAGE`，新客户端非致命降级（扩展不启用）；VLAN 状态持久化/重启恢复/降级踢出清理/删网清理/隔离/限速/恶意包丢弃；`state_file` 无 `vlan` 或 `vlan:null` 加载兼容；含 `vlan` 状态可被 0.2.5 重启恢复；**旧 0.2.4 服务端读取含 `vlan` 状态会忽略并在下次保存时丢弃 VLAN 数据（降级警告，观察项）** |
| **v0.2.5 官方扩展框架/发布物** | `pkg/extmanifest`（Ed25519 清单验签/规范 JSON/包校验）、`extensions/manifest.json`（已签名）、`cmd/gamelink-extsign`、`extensions/virtual-lan/`、`.github/workflows/extension-release.yml`、`scripts/extension-release-local.ps1`、桌面扩展管理/扩展页 | 生产公钥验签 + 清单/包篡改拒绝 + 恶意 zip 拒绝（**本地离线，不依赖 GitHub**）；候选 zip 与签名清单 size/SHA-256 一致；`pkg/extmanifest`/`extsign`/helper 单测与 QA11/QA13；**真实 GitHub Actions/Release 在线发布、raw `main` 清单与 Release 资产下载已由 captain 在 GitHub 侧实测通过（独立 Release `ext-vlan-v1.0.0`）；不属本任务 Linux 主机必跑项**；如测试方收到 Release 资产，可额外做只读在线核对并如实记录 |
| **v0.2.5 桌面/文案/真实 Windows 行为** | 桌面 `0.2.5` 扩展管理/编排/UI、16 文件静态文案、helper/服务 | 真实 exe/WebView2/托盘/扩展页人工 UI、真实 Wintun/SCM/UAC/防火墙/双机广播/mDNS/SSDP/休眠恢复 **全部 NOT RUN（W 阶段人工清单）**；Linux 主机不运行 Windows 桌面/驱动；前端 jsdom+Mock 72 用例与 provider fake 证据来自 QA 报告 §13，不替代人工 |
| **继承：LN-R023-02**（低风险产品边界，运行时未改） | Linux 上 `external_port` 落在 OS 临时端口范围时，所有者重连新建的 QUIC wildcard socket 可能抢占请求者回环监听端口（`bind: address already in use`）；Windows 未复现 | v0.2.5 未改旧端口映射运行时；测试夹具候选端口取非临时范围 `[20000,29999]`。若 A5/回归出现 `ListenErrors` 含 `address already in use`、UDP 回显超时或 `PORT_CONFLICT`：保留四端诊断；确认触发端口是否在 OS 临时范围；若在非临时范围则按新 P0 缺陷记录；**不要通过加 sleep/放宽超时/弱化断言“消除”** |
| **继承：LN-R023-01 / LN-R022-01 / LN-R021-01 / LN-001 / LN-002 / LN-003** | v0.2.4 端口分配器修复与数据面同步屏障；v0.2.3 客户端重连修复；更早测试同步/邀请同步修复 | v0.2.5 包含并扩展了 `tests/`；外部复测在 v0.2.5 最终树上重新回归多轮完整 `-race`、QA04/QA06/QA05、LN-002 一次性 `invite list` 等；v0.2.3 的外部关闭证据仅历史，**不替代 v0.2.5 自身复验** |

### 0.2 安全与执行规则（必须遵守）

1. **只在隔离副本中测试**：把收到的源码归档解包到独立目录（如 `/tmp/gl-retest-v025/game-link-0.2.5`），不要在共享工作区/真实部署目录直接跑测试；**日志、报告、临时状态/证书/密钥全部写到副本之外**（例如 `/tmp/gl-retest-v025/logs`）。不要把 `logs/`、`*.log`、`state.json`、`server.json`、`*.pem`、`*.exe`、`*.zip` 等放进源码副本或提交到任何地方（`TestQA09_RepositoryHygieneAndSecretScan` 会把副本内新增的禁止类型/运行产物判为 FAIL）。
2. **不读取/不打印生产私钥**：`.tools/keys/` 与 GitHub Secret `EXT_VLAN_SIGNING_KEY` 不属测试范围；归档不应包含 `.tools/`、私钥、`.exe`、`.dll`、`.zip`、`.git/`。若发现归档含私钥/真实凭据/本机路径，立即停止并作为 P0 泄露缺陷报告，不要复制或外传。
3. **只用合成/占位数据**：测试证书、密钥、邀请码、设备种子由临时目录现场生成或用 `t.TempDir()`；报告中服务器地址/IP 用回环地址、RFC5737 文档地址或占位符；不要粘贴真实服务器地址、真实建房密钥、邀请码、DPAPI 密文、真实证书/私钥、原始设备标识或本机用户名/绝对路径。文档/报告中的示例不要写真实公网 IP。
4. **不修改被测代码来通过测试**：保持副本只读；临时诊断脚本/日志写在副本外。发现失败保留完整输出、seed、轮次、栈与诊断；不得删除/跳过测试、减少轮次、增加固定 sleep、放宽超时或断言。若需对照，另建第二份副本并在报告注明。
5. **真实 `-race`**：`CGO_ENABLED=1 go test -race ...` 需要 gcc/clang 与 Go 1.27.5；无 C 工具链时如实 `BLOCKED/NOT RUN`，不要用 `CGO_ENABLED=0` 冒充 `-race`。Windows 原生 `-race` 不在本任务书范围（历史基线：Windows 工具链默认 `CGO_ENABLED=0`，未用 mingw 强跑；真实 race 证据来自 Linux）。
6. **不把本机自动化当外部结果**：QA 报告的 Windows/WSL2 数据仅为开发机基线；本任务书的结果以你实际执行的外部 Linux/Windows 主机为准，逐项记录命令、耗时、exit code、轮次、seed 与关键输出。

### 0.3 开发机已知基线（仅供参考，不替代外部复测）

来自 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13（Windows 开发机 + WSL2 Linux 20 vCPU，Go 1.27.5）：`scripts/check.ps1` 与 `desktop/scripts/check.ps1` exit 0；vitest 8 文件 72 用例；桌面 Go 28 顶层 PASS；QA06 `-count=200` 200/200；QA04 `-count=300/500` PASS；QA11/12/13 10 轮 shuffle 70/70；Windows 全量 `tests -count=2 -shuffle=on` 两轮各 102 PASS/0 FAIL；WSL2 全量 `tests -count=2 -shuffle=on` 100 PASS/2 SKIP，`-race ./tests -count=1` 50 PASS/1 SKIP/0 DATA RACE，QA11/12/13 `-race -count=3` 21 PASS，extmanifest/extsign、扩展、client/server VLAN、QA06/QA04 定向 `-race` 全 PASS；Linux 交叉编译 amd64/arm64 通过；exe `e957…36da3`/16,531,968 B；zip `cdb3…ff2b3`/1,998,714 B。**以下所有阶段仍需在外部主机执行并记录；不要把基线抄成结果。**

---

## 1. 交付物校验与环境准备

### 1.1 收到的交付物（以实际随附为准）

| 交付物 | 说明 | 校验 |
|---|---|---|
| `game-link-v0.2.5-source.tar.gz` 与/或 `.zip` | 最终提交的受控源码归档（不含 `.git`、`.tools`、`node_modules`、`dist`、产物/密钥/日志）；顶层目录 `game-link-0.2.5/` | 用随附 `SHA256SUMS` 核对大小/哈希；解包后统计文件数、确认无禁止文件；**不要**把归档自身哈希抄进报告以外的文档 |
| `SHA256SUMS` | 已由 `t11/release-v025` 在最终提交上生成候选（含 `GameLink.exe` 与两份源码归档三行实际值；扩展 zip 由已签名清单固定、属独立 Release，不在主校验清单） | `sha256sum -c SHA256SUMS`（在产物所在目录；按实际文件名/行；归档哈希以交付的 `SHA256SUMS`/交接说明为准） |
| `GameLink.exe`（Release 附件/可选） | 桌面 `0.2.5`，未签名；Linux 主机不需要运行它 | 可选只读核对大小/SHA-256 与发布说明（16,531,968 B / `e957…36da3`）；真实桌面复核归 W 阶段 |
| 扩展候选 zip（`dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip` 或 Release 附件） | 官方 `virtual-lan 1.0.0`；不提交入库 | 大小 1,998,714 B / SHA-256 `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`；用仓库 `extensions/manifest.json` 离线验签/校验（§2 A1） |
| 本任务书/报告模板 | `docs/server-retest-v0.2.5.md` | — |

> 若交付物中**缺少**源码归档、`SHA256SUMS` 仍为 v0.2.4 旧内容、或归档缺 `extensions/manifest.json`/`pkg/extmanifest/official_key.go`/`.github/workflows/extension-release.yml`/`extensions/virtual-lan/` 等 v0.2.5 文件：记 `BLOCKED` 并报告交付方（`t11/release-v025`/captain），不要用旧归档代替 v0.2.5。

### 1.2 解包与基线记录

```bash
# 示例：目录均为占位，可替换为受控临时目录；日志/报告务必放在源码副本之外
WORK=/tmp/gl-retest-v025
mkdir -p "$WORK/artifacts" "$WORK/logs"
# 把收到的 tar.gz/zip、SHA256SUMS、扩展 zip 放到 $WORK/artifacts
cd "$WORK/artifacts"
sha256sum -c SHA256SUMS 2>&1 | tee "$WORK/logs/00-sha256sums.log"
tar -xzf game-link-v0.2.5-source.tar.gz -C "$WORK"
cd "$WORK/game-link-0.2.5"
find . -type f | wc -l
find . \( -name '.git' -o -name '.tools' -o -name 'node_modules' -o -name 'dist' -o -name '*.exe' -o -name '*.dll' -o -name '*.zip' -o -name '*.log' -o -name 'state.json' -o -name '*.pem' -o -name '*.key' \) -print
# 期望：只读解包无上述禁止项（归档不应携带产物/密钥/日志/运行态）；若有，记录清单并按 §0.2 停止泄露项处理
go version                      # 期望 go1.27.5 linux/amd64（或 arm64）
gcc --version | head -1         # -race 需要；无则如实记录
docker --version; docker compose version; systemctl --version | head -1
uname -a; nproc; free -h; df -h "$WORK" | tail -1
```

- 建议先记录环境（发行版/内核/CPU/内存/Go/gcc/Docker/Compose/systemd/是否 root 或普通用户）到报告 §1。
- Linux 构建/测试不需要 `.tools`；在副本根目录直接使用 `go`（Go 1.27.5；`GOTOOLCHAIN=local` 或确保不自动升级）。如主机只有 PowerShell 7 也可用 `pwsh -File scripts/go.ps1`，但 Linux 复测推荐直接 `go`。
- 所有命令默认在副本根目录执行；`tee` 日志写到 `$WORK/logs/`（副本外）。若用 `-v`，日志较大属正常。

---

## 2. 阶段 A：Linux 服务端/核心聚焦复测

> 阶段 A 是核心必跑范围。每项记录 `PASS / FAIL / NOT RUN / BLOCKED`、命令、耗时、exit code、轮次/seed、关键日志摘录。

### A1. 构建、版本、静态核对与离线扩展发布物（不依赖 GitHub）

| 步骤 | 命令（在源码副本根目录；日志写副本外） | 验收标准 |
|---|---|---|
| A1.1 格式/vet/build | `gofmt -l . \| tee "$WORK/logs/a1-gofmt.log"`（期望无输出）；`go vet ./... 2>&1 \| tee "$WORK/logs/a1-vet.log"`；`CGO_ENABLED=0 go build ./... 2>&1 \| tee "$WORK/logs/a1-build.log"` | gofmt 无差异；vet/build exit 0 |
| A1.2 服务端/CLI 版本 | `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$WORK/bin/gamelink-server" ./cmd/gamelink-server`；`CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$WORK/bin/gamelink-client" ./cmd/gamelink-client`；`"$WORK/bin/gamelink-server" version`；`"$WORK/bin/gamelink-client" version`；`"$WORK/bin/gamelink-client" --help \| head -3` | 输出 `gamelink-server 0.2.5 (protocol v2)`；`gamelink-client 2.0.5 (gamelink/2, ALPN gamelink/2)`；banner 含 `2.0.5` 与 `v0.2.5`；`--json version` 报 `version=2.0.5`、`protocol=2`、`alpn=gamelink/2` |
| A1.3 部署/版本静态审查 | `go test ./tests -run '^TestQA10_DeployStaticReview$' -count=1 -v 2>&1 \| tee "$WORK/logs/a1-qa10.log"` | PASS；子测试 `version_metadata_v025`、`dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2` 全 PASS；无 `docker` 时 `docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`（设计行为，Docker 实机见阶段 B） |
| A1.4 扩展清单离线验签与生产公钥 | `go test ./pkg/extmanifest/... ./cmd/gamelink-extsign/... -count=1 -v 2>&1 \| tee "$WORK/logs/a1-extmanifest.log"`；`GAMELINK_TEST_EXT_ZIP="$WORK/artifacts/gamelink-ext-virtual-lan-1.0.0.zip" go test ./pkg/extmanifest/ -run 'TestOfficialManifestFile' -count=1 -v 2>&1 \| tee "$WORK/logs/a1-official-manifest.log"` | 全 PASS；`official_key.go` 内嵌生产公钥为 32 字节 Ed25519（`5badfdb4…31ddaa`）；`extensions/manifest.json` 验签成功；zip 大小/SHA-256/结构/`extension.json` 与清单一致；篡改/错误密钥/恶意包测试 PASS |
| A1.5 离线 API 验签（不触网） | 用 A1.2 的 Go 构建：`go run ./cmd/gamelink-extsign verify -in extensions/manifest.json -asset "$WORK/artifacts/gamelink-ext-virtual-lan-1.0.0.zip" -json 2>&1 \| tee "$WORK/logs/a1-extsign-verify.log"` | exit 0，输出验证成功与 `virtual-lan 1.0.0` 元数据（不得出现任何私钥/Secret）；**不访问 GitHub**；仅校验本地清单+zip |
| A1.6 扩展/helper 单测（Linux 上为 stub/纯逻辑范围） | `go test ./extensions/virtual-lan/... -count=1 -v 2>&1 \| tee "$WORK/logs/a1-vlan-helper.log"` | PASS（`helper` 引擎/IPC/防火墙命令生成/IPv4 命令/安装 fake/数据面策略；`vlan-pack` 确定性白名单；Linux 上 Windows 真实命名管道测试按构建约束不运行，属预期；真实 Windows 行为归 W） |
| A1.7 硬拒绝边界静态核对 | `go test ./tests -run '^TestQA09_SecretStoreMagicSync$|^TestQA09_OldVersionIncompatible$' -count=1 -v`（若测试名以实际为准，参见 `tests/qa_general_test.go`） | PASS：`ProtocolVersion=2`/ALPN `gamelink/2`/`DatagramVersion=2`/`ConfigVersion=StateVersion=2`/`GLDPAPI2` 未放宽；旧版本仍拒绝 |

> 说明：`GAMELINK_TEST_EXT_ZIP` 指向 `$WORK/artifacts` 下的 zip（副本外）；若未单独收到 zip，可记录 `NOT RUN/BLOCKED` 该子项并用本地重建 zip（若主机可运行 `scripts/build-package.ps1`，需要 Windows/Wintun 验证；Linux 主机无该条件时不要伪造）。真实 GitHub 清单/资产在线下载**不是 A1 的通过条件**：A1 只验证离线信任根与本地候选物；在线核验由 captain 在发布阶段执行。

### A2. 全量测试、随机顺序与常规回归

| 步骤 | 命令 | 验收标准 |
|---|---|---|
| A2.1 全量根模块 | `go test ./... -count=1 2>&1 \| tee "$WORK/logs/a2-all.log"` | 全部包 ok、exit 0；记录耗时与包数 |
| A2.2 独立 QA 随机顺序两轮 | `go test ./tests -count=2 -shuffle=on 2>&1 \| tee "$WORK/logs/a2-qa-shuffle.log"` | 全 PASS / 0 FAIL；记录两轮 seed 与顶层 PASS 数（开发机基线 51 顶层/轮，外部以最终归档为准；设计 SKIP 如 `SourceCopyWithoutGit` 在非 Windows 属预期，需逐条列出） |
| A2.3 新 QA 多轮 | `go test ./tests -run '^TestQA1[123]_' -count=10 -shuffle=on -v 2>&1 \| tee "$WORK/logs/a2-qa1x.log"` | 全 PASS（开发机基线 70/70：QA11 30、QA12 30、QA13 10） |
| A2.4 VLAN/provider 压力（非 race） | `go test ./pkg/extmanifest ./cmd/gamelink-extsign -count=20`；`go test ./extensions/virtual-lan/... -count=5`；`go test ./client -run VLAN -count=5`；`go test ./server -run VLAN -count=5`（各 `tee` 到 `$WORK/logs/`） | 全 PASS，0 FAIL；记录耗时；Linux 下 client/server VLAN 测试真实执行（含 TCP/UDP 旧路径不回归） |
| A2.5 旧功能定向 | `go test ./tests -run '^TestQA02_|^TestQA05_|^TestQA07_|^TestQA08_|^TestQA01_|^TestQA03_' -count=1 -v`（按实际顶层名调整 `-run`；至少覆盖 LN-002 一次性邀请同步、多所有者 TCP/UDP、锁/配额/权限、重启恢复） | 全 PASS；`invite list` 一次性进程/角色可见范围/LN-002 无回归 |

### A3. 真实 `-race` 多轮回归（核心必跑）

> `CGO_ENABLED=1`；每轮独立日志 `$WORK/logs/a3-race-N.log`；记录每轮耗时、exit code、`WARNING: DATA RACE` 数、`^panic:` 数。任一轮出现 DATA RACE/panic/FAIL 即按 P0 记录并保留完整栈。

1. **A3.1 完整 `-race` 至少 5 轮（建议 8 轮）**：
   ```bash
   for i in 1 2 3 4 5; do
     CGO_ENABLED=1 go test -race -count=1 ./... > "$WORK/logs/a3-race-$i.log" 2>&1
     echo "round=$i exit=$?"; grep -c 'WARNING: DATA RACE' "$WORK/logs/a3-race-$i.log"; grep -c '^panic:' "$WORK/logs/a3-race-$i.log"
   done
   ```
   验收：全部 exit 0、0 FAIL、0 DATA RACE、0 panic（`ok` 各包；时间以主机为准）。若主机较慢/资源紧张，不得减少轮次；记录硬件与负载，失败时保留日志。
2. **A3.2 新增 VLAN/扩展定向 `-race`**：
   ```bash
   CGO_ENABLED=1 go test -race ./tests -run '^TestQA1[123]_' -count=3 -v 2>&1 | tee "$WORK/logs/a3-qa1x-race.log"
   CGO_ENABLED=1 go test -race ./pkg/extmanifest ./cmd/gamelink-extsign -count=3 2>&1 | tee "$WORK/logs/a3-ext-race.log"
   CGO_ENABLED=1 go test -race ./extensions/virtual-lan/... -count=2 2>&1 | tee "$WORK/logs/a3-helper-race.log"
   CGO_ENABLED=1 go test -race ./client -run VLAN -count=2 2>&1 | tee "$WORK/logs/a3-client-vlan-race.log"
   CGO_ENABLED=1 go test -race ./server -run VLAN -count=2 2>&1 | tee "$WORK/logs/a3-server-vlan-race.log"
   ```
   验收：全 PASS、0 DATA RACE、0 panic。
3. **A3.3 继承项定向 `-race`（确认无回退）**：
   ```bash
   CGO_ENABLED=1 go test -race ./tests -run '^TestQA06_AdminAndHostLockRulesClient$|^TestQA04_ClientHostOfflineRestartAndDelete$' -count=10 -v 2>&1 | tee "$WORK/logs/a3-qa04-06-race.log"
   CGO_ENABLED=1 go test -race -count=1 ./tests -v > "$WORK/logs/a3-tests-race.log" 2>&1   # 全量 tests 单轮 race
   ```
   验收：QA06/QA04 各 10/10 PASS、全量 `tests -race` 0 FAIL / 0 DATA RACE / 0 panic（设计 SKIP 逐条列出）。可选（若时间允许，更接近 v0.2.3 外部历史）：`client -race -run '^TestMultiOwnerTCPAndUDP$' -count=100`、owner-ready/restart/同步定向 `-race`；不计入必跑，但结果如实记录。
4. **A3.4 日志全量检索**：`grep -R -n -E 'WARNING: DATA RACE|^panic:' "$WORK/logs"`，期望 0 命中（若某测试自身打印包含该字样的用例输出，逐一核对日志上下文确认非 race/panic 报告，不得简单忽略真实命中）。

### A4. 0.2.5 功能与兼容冒烟（真实二进制）

| 步骤 | 操作 | 验收 |
|---|---|---|
| A4.1 0.2.5 服务端 init/run 基础 | 用 `$WORK/rt025/server.json`、`certs/`、`state.json` 在回环高位端口（如 `127.0.0.1:18443`）执行 `gamelink-server init --config … --cert … --key … --state … --listen 127.0.0.1:18443 --server-name "Game Link Relay"`，记下合成/临时建房密钥与指纹（仅用于本次临时测试，结束删除）；前台/后台 `gamelink-server run --config …`；`gamelink-server healthcheck --config …` | init 生成 `"version": 2` 配置；run 监听 `127.0.0.1:18443/udp`（仅 UDP）；healthcheck exit 0；日志无密钥/载荷；版本 `0.2.5` |
| A4.2 CLI 2.0.5 旧端口映射端到端 | 用独立临时 `--data-dir`（`$WORK/rt025/host-data`、`$WORK/rt025/member-data`）：`host add --server 127.0.0.1:18443 --host-key '<临时建房密钥>'` → `host trust --server 127.0.0.1:18443 --fingerprint '<临时指纹>' --yes` → `host create --server 127.0.0.1:18443 --name '外部复测网络'` → `invite new` 拿临时邀请码 → 另一数据目录 `import '<临时邀请码>'`（访客）→ 房主 `tunnel create` 一条环回 TCP 回显隧道（如本地/外部端口高位）→ 成员 `run --network <NID>` 与房主 `run --network <NID>`（或按 0.2.4 联调流程）→ 用本机 TCP 回显验证经 `127.77.x.y:<外部端口>` 可达 → 停房主后连接失败、重启房主恢复；服务端重启后自动重连恢复 | 既有端口映射/邀请/角色/隧道/重连行为正常；无 `PORT_CONFLICT`、无 `address already in use`、无 8s 回显超时；临时数据结束清理 |
| A4.3 VLAN 真实集成（程序级） | `go test ./client -run VLAN -count=1 -v 2>&1 \| tee "$WORK/logs/a4-client-vlan.log"`；`go test ./server -run VLAN -count=1 -v 2>&1 \| tee "$WORK/logs/a4-server-vlan.log"`；`go test ./tests -run '^TestQA12_' -count=3 -shuffle=on -v 2>&1 \| tee "$WORK/logs/a4-qa12.log"` | 全 PASS：能力通告（默认 `vlan`）、房间 CRUD 权限/校验、自动最小空闲 IP、静态冲突/范围、全局单房间、单播/子网广播/受限广播/组播 mDNS+SSDP 房间内扇出且不泄漏、无出口丢弃、伪造源/坏校验和拒绝、限速/有界资源相关用例、重启/离线恢复/降级/踢出/删网清理。**Linux 上为真实 server+client 进程内多实例，不含真实 Wintun/隧道驱动/双机网卡**（W 阶段） |
| A4.4 旧服务端/未启用兼容（仿制） | `go test ./client -run 'VLANOldServer|OldServer|Unsupported' -count=1 -v`（以实际测试名为准；参见 `client/vlan_oldserver_test.go`）与 `go test ./tests -run '^TestQA12_' -count=1` 中权限/能力项 | 新客户端把旧服务端 `UNSUPPORTED_MESSAGE`/`VLAN_UNSUPPORTED` 视为不支持 VLAN 的非终态；不发送 VLAN 请求、不崩溃/不断开；HELLO 能力保留、`Source=hello`；旧服务端模拟器用例 PASS。若随交付附带旧版本兼容归档/镜像，可额外做真实旧服务端互通观察（非必跑；未附带则记录 NOT RUN 并说明仿制测试已覆盖） |
| A4.5 `state_file` 兼容/持久化 | 观察 A4.2/A4.3 产生的临时 `state.json`：无 VLAN 数据时无 `vlan` 字段或 `null`；有 VLAN 数据时含 `vlan.rooms[]/leases[]`（0600）；重启后恢复；`--no-state` 重启丢状态为设计行为。可选：用 v0.2.4 生成的合成状态（无 `vlan`）让 0.2.5 加载并操作，确认正常；**不要**用真实旧状态。若提供 v0.2.4 镜像/二进制，可做 0.2.4→0.2.5 保数据升级观察（版本/指纹/网络/邀请历史保留）；无则按 A4.1–A4.3 自动化/冒烟记录 | 旧 v2 状态正常加载；新状态含 `vlan` 时 0.2.5 正常恢复；v1 状态仍被拒绝且不覆盖；**降级警告**：旧 0.2.4 读取含 `vlan` 状态会丢 VLAN 数据，属已知边界，不要作为 0.2.5 P0 |
| A4.6 LN-R024-01 定向 | `go test ./tests -run '^TestQA06_AdminAndHostLockRulesClient$' -count=50 -v 2>&1 \| tee "$WORK/logs/a4-qa06-50.log"`；`go test ./tests -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50 -v 2>&1 \| tee "$WORK/logs/a4-qa04-50.log"` | 50/50 PASS（A5 另做更高轮次必跑）；关注锁/启停后断言前的快照屏障无 flaky；失败保留 actor 快照/锁级别/诊断 |

### A5. 聚焦长压（最高优先；关闭 LN-R024-01 / 继承 LN-R023-01 的直接依据）

| 步骤 | 命令（单进程顺序执行，避免并行抢占端口/CPU） | 验收标准 |
|---|---|---|
| **A5.1 QA06 锁规则长压（LN-R024-01 直接判定）** | `go test ./tests -run '^TestQA06_AdminAndHostLockRulesClient$' -count=200 -v 2>&1 \| tee "$WORK/logs/a5-qa06-200.log"`；建议追加 `-count=300`（或 500，时间允许） | **`-count=200` 必须 200 PASS / 0 FAIL**（记录 `ok` 耗时）；追加轮次同样全 PASS。任何失败保留日志/seed/栈，按 P0 测试同步缺陷记录，并对照最终归档的 `tests/qa_locks_quota_test.go`、`qa_profile_tray_test.go` 等确认修复代码存在；不得自行改测试重跑掩盖 |
| **A5.2 QA04 离线/重启/删除长压（继承 LN-R023-01）** | `go test ./tests -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300 -v 2>&1 \| tee "$WORK/logs/a5-qa04-300.log"`；`-count=500 -v \| tee "$WORK/logs/a5-qa04-500.log"`（v0.2.5 最终树建议 200/300/500 全做，其中 300 与 500 为必跑） | 全 PASS、0 FAIL、0 `PORT_CONFLICT`、0 `ListenErrors`（含 `bind: address already in use`）、0 8s 回显超时；夹具候选端口应在 `[20000,29999]` 非临时范围（可观察 `TestPortAllocator*` / 日志）。任何失败保留四端诊断（`qaTunnelDiag`/`listen_errors`/`relay_errors`/`attempts`/`rev`）、seed、轮次；按 §0.1 LN-R023-02 判断是已知边界还是新 P0 |
| **A5.3 端口/数据面密集组合** | `go test ./tests -run '^TestQA04_|^TestQA05_|^TestQA06_|^TestQA07_|^TestQA08_|^TestQA01_|^TestQA03_' -count=10 2>&1 \| tee "$WORK/logs/a5-portdense-10.log"` | 全 PASS / 0 FAIL；记录耗时；出现 flaky 按 P0 记录并保留诊断，不归咎于“机器慢” |
| **A5.4 多网络/多所有者兼容长压（可选加强）** | `go test ./tests -run '^TestQA05_MultiOwnerUDP$' -count=100 -v`；`go test ./tests -run '^TestQA05_MultiOwner(TCP|UDP)$' -count=20 -v`（若消耗过大可降低但如实记录） | 全 PASS；UDP/TCP 多所有者旧路径无回退；记录实际轮次 |

> **A5 完成后的整体树复验**：在长时间压力后再跑一次 `go test ./tests -count=1` 与 `go test ./tests -count=2 -shuffle=on`，确认长压未污染环境（端口耗尽/残留进程），并 `ss -lunp | grep gamelink` 确认无残留监听（若有测试残留进程请记录）。

---

## 3. 阶段 B：Docker 8443/udp 的 0.2.5 实机冒烟（如有 Docker 环境）

> 开发机无 `docker` CLI（`DOCKER-UNAVAILABLE`），阶段 B 尚未实跑；有 Docker Engine/Compose 的外部主机按此执行，无环境如实 `NOT RUN`。不要修改 `deploy/`；所有数据卷放 `/tmp/gl-retest-v025/docker-data` 等临时目录。

- **B1 构建与版本**：`docker build --build-arg VERSION=0.2.5 -f deploy/Dockerfile -t gamelink-server:v025-retest .`；`docker run --rm gamelink-server:v025-retest version` → `gamelink-server 0.2.5 (protocol v2)`；`docker image inspect` 确认 `User=65532:65532`、`ExposedPorts` 含 `8443/udp`（仅 UDP）、无 shell/额外工具镜像；记录镜像 ID/大小。
- **B2 全新卷 init/启动**：用临时数据目录（空、属主 `65532:65532`、0700）按 [`deploy-docker.md`](deploy-docker.md) 执行 `init --listen 0.0.0.0:8443`（记下临时建房密钥/指纹）、`up -d`；确认容器 `healthy`、`healthcheck` exit 0、`ss -lunp` 仅 `gamelink-server` 监听 `0.0.0.0:8443` UDP；检查 `read_only`、`cap_drop:[ALL]`、无 `cap_add`、`no-new-privileges`、卷挂载、日志无密钥/邀请明文/载荷；`server.json` 为 `"version": 2`；`state.json` 首次状态变更后生成（0600 属主 65532）。
- **B3 CLI 2.0.5 冒烟与持久化**：用 A1.2 构建的 `gamelink-client 2.0.5` 连接 `127.0.0.1:8443`（在 Docker host 网络环境下；若用桥接端口映射则按环境调整并注明，桥接真实 IP/限速差异属已知限制）：`host add/trust/create`、生成邀请码、第二数据目录 `import`、建一条隧道并验证既有端口映射（或至少验证在线/邀请历史/LN-002 一次性 `invite list`）；`docker compose restart`（或 stop/start）后重新连接，确认原网络/成员/角色/邀请历史/隧道保留、state v2 无明文；**VLAN 能力**可由 `go test ./client -run VLAN` 对照覆盖；真实 Docker 内 VLAN 数据面可由 QA12 进程内验证 + 可选连接容器内服务端做 `VLANCapability` 观察（CLI 无 VLAN 子命令；不做要求）。
- **B4 升级抽检（如提供 v0.2.4 兼容输入，可选但建议）**：用真实旧镜像/旧 v2 数据（如随交付提供）同卷不重新 `init` 升级到 `0.2.5`；确认 `server.json`/证书/私钥哈希不变、指纹不变、原网络/成员/角色/邀请历史/隧道保留、旧有效邀请码可用独立指纹导入；若旧数据含 VLAN 状态（仅 0.2.5 产生），先备份并观察降级警告，不把旧版丢弃 VLAN 数据当 0.2.5 缺陷。**无旧输入则记录 NOT RUN（可选）**，B1–B3 必跑（有 Docker 时）。
- 清理：`docker compose down`（不带 `-v` 前先备份/确认临时卷可丢）；删除临时镜像与临时卷；报告记录 Docker/Compose 版本与命令输出摘要。

## 4. 阶段 C：systemd 443/udp 的 0.2.5 实机冒烟（如有 systemd 主机）

> 开发机无 systemd 环境；阶段 C 尚未实跑。在真实 systemd 主机（建议与 B 不同或清理后）按 [`deploy-systemd.md`](deploy-systemd.md) 使用临时/受控路径执行；不要污染真实生产服务。若测试机已有 0.2.4 服务，可先备份后作为升级对象（注意标注）。

- **C1 安装与版本**：按文档准备专用用户 `gamelink` 与 `/etc/gamelink`、`/var/lib/gamelink`；安装 A1.2 的 `gamelink-server 0.2.5` 到 `/usr/local/bin/gamelink-server`；`/usr/local/bin/gamelink-server version` → `gamelink-server 0.2.5 (protocol v2)`；`deploy/gamelink-server.service` 单元文件与 v0.2.4 无差异（静态断言由 QA10 覆盖）。
- **C2 全新 `init` 与启动**：`init --config /etc/gamelink/server.json --cert … --key … --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay"`（记下临时建房密钥/指纹）；权限收尾（私钥 `gamelink:gamelink 0600`、配置 `root:gamelink 0640`、证书 `root:gamelink 0644`、`/var/lib/gamelink` `gamelink:gamelink 0700`）；`systemctl enable --now gamelink-server`；确认 `active`、`healthcheck` exit 0、`ss -lunp` 仅 UDP 443、`systemctl show`/`/proc/<pid>/status` 核对 `gamelink` 非 root、`CAP_NET_BIND_SERVICE` 是唯一有效 capability、`ProtectSystem=strict`/`NoNewPrivileges`/`PrivateTmp` 等生效、`journalctl` 无密钥/邀请明文/载荷。
- **C3 CLI 冒烟、重启持久化与 TLS 指纹**：同 B3，用 CLI 2.0.5 连接服务器 `127.0.0.1:443`；验证建房/邀请/成员/隧道/旧端口映射或在线状态与一次性 `invite list`；`systemctl restart gamelink-server` 后自动重连、状态/邀请历史保留、指纹不变；`state.json` 0600 v2。
- **C4 升级抽检（如提供 v0.2.0/v0.2.4 兼容输入，可选）**：仅替换 `/usr/local/bin/gamelink-server` 并保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`，重启/健康/加固/指纹/旧数据保留；含 `vlan` 状态时确认 0.2.5 恢复（若无旧输入记录 NOT RUN 可选；C1–C3 必跑有 systemd 时）。

## 5. 阶段 D：公网/WAN/NAT 可达性（如具备真实公网测试机与第二台外网主机）

- 用真实公有云/独立网络主机部署 0.2.5（Docker 8443 或 systemd 443），放行安全组 UDP；从第二台外网主机用 CLI 2.0.5 完成 host/trust/create/invite/import/旧端口映射回显或至少在线握手；记录公网地址可达性、延迟/丢包、NAT 行为；
- VLAN 覆盖层本身不提供公网出口；双机真实 Windows 经中继的 VLAN 测试归 W（M5）。无公网条件如实 `NOT RUN`；不得用本机回环结果代替。

## 6. 阶段 W：Windows 真实 Wintun/双机/UAC/防火墙人工清单（NOT RUN，交由人工复核）

> Linux 主机不执行；由可访问两台真实 Windows 10 2004+/11 x64 主机与可交互桌面会话的复核人员完成。完整步骤、命令、证据模板见 [`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)（M1–M8）与 [`desktop/README.md`](../desktop/README.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) §7。初始状态全部 **NOT RUN**；自动化 fake/内存管道/进程内测试与 jsdom 结果不得填成真实通过。

| 项目 | 复核内容 | 报告要求 |
|---|---|---|
| W-M1 扩展包与验签安装 | 真实官方来源（待 captain 发布后）/本地已校验 zip 作为候选；在桌面扩展页安装，核对签名/SHA-256/大小、UAC 提权、`%ProgramFiles%\GameLink\Extensions\virtual-lan\1.0.0\` 文件、`GameLinkVlanHelper` 服务登记为自动 `LocalSystem`、`HKLM\SOFTWARE\GameLink\VlanHelper` 三值 | 记录每一步输出/截图（脱敏）与是否 UAC 取消/失败回滚；若官方 Release 尚未上线，在线部分记 `NOT RUN`，本地离线验证不冒充在线 |
| W-M2 命名管道 ACL/握手 | 登记用户连接 `\\.\pipe\GameLinkVlanHelper` 成功；另一标准用户被拒；服务上下文 DACL（`SY`/`BA`/登记用户 SID）；首帧非 HELLO/超时/断开清理 | 记录工具/输出、失败时的错误码 |
| W-M3 Wintun/适配器/IPv4/无出口 | 驱动加载、适配器 `GameLink VLAN`、IPv4/掩码/MTU 1400/跃点 4270、`gateway=none`、无 DNS/DHCP、IPv6 绑定禁用、访问互联网不经过覆盖层、子网外单播丢弃 | 记录 `Get-Adapters`/`Get-NetIPAddress`/`Get-NetRoute`（无默认路由）输出 |
| W-M4 防火墙/网络位置/清理 | 网络位置 Private；4 条 `GameLink-VLAN-*` 规则仅 Private+适配器+房间子网；关闭发现规则 2 条；停用/断开/卸载/服务启动清理；失败回滚/`FIREWALL_ERROR` | 记录 `Get-NetFirewallRule`/`Get-NetConnectionProfile` 输出与清理前后对比 |
| W-M5 双机单播/广播/组播（mDNS/SSDP） | 两台 Windows 同网络同房间：单播互通；子网广播、`255.255.255.255`、mDNS 5353、SSDP 1900 扇出仅同房间其他在线持租约者、不回发送者；跨房间/跨网络/访客不泄漏；实际游戏局域网发现（能/不能均记录应用与网络原因）；无出口验证 | 记录抓包/应用/发现证据（脱敏），逐项 PASS/FAIL/NOT RUN；不能把“自动化进程内”当双机通过 |
| W-M6 休眠/唤醒与网络变化 | 唤醒后适配器/IP/规则恢复、状态事件、桌面重新对齐租约；失败进入可重试错误态 | 记录事件时间线与状态/错误原文 |
| W-M7 崩溃/断开清理、重连、服务重启 | 结束桌面进程/断开管道后 helper 立即停用并清理；重连自动恢复；服务重启恢复；不额外 UAC | 记录服务/适配器/规则/状态变化 |
| W-M8 更新/回滚/卸载 | 更新经 UAC 用新 helper 更新服务并清旧目录；UAC 取消保留旧版并恢复旧服务；卸载（不可逆确认）清服务/规则/适配器/受保护与用户目录，部分失败如实报告并保留 | 记录安装目录/服务/登记/规则前后对比 |
| W-桌面 | 真实 `dist/GameLink.exe`（核对 SHA-256）启动、WebView2 加载、扩展页各按钮/布局/滚动/进度/取消/错误/日志原文/卸载确认、既有网络/邀请/设置/托盘/关闭行为回归、SmartScreen（exe 未签名） | 逐项记录目视/交互结果；未执行记 NOT RUN；未绕过 SmartScreen |

只读辅助收集（不改系统）：在真实 Windows 仓库/副本中运行 `pwsh -NoProfile -File extensions/virtual-lan/scripts/manual-verify.ps1`（可选 `-ReportPath` 指向副本外受控文件）；它只读服务/适配器/IP/路由/网络位置/防火墙规则，不安装/不启停服务、不改策略。

## 7. 交付校验、缺陷分级与报告格式（自包含）

### 7.1 缺陷分级

- **P0（阻断发布/外部关闭失败）**：安全边界绕过（未验签安装/执行、哈希校验绕过、VLAN 跨房间/跨网络/访客泄漏、伪造源地址被转发、出口泄漏）；数据丢失/损坏（`state_file` 升级/重启丢网络/成员/角色/邀请/隧道/VLAN 合法数据，除非是文档声明的旧版降级丢 VLAN）；旧端口映射/邀请/角色/锁/配额回归破坏；真实 `-race` 的 DATA RACE/panic；A5 QA06 `-count=200` 或 QA04 `-count=300/500` 任一轮失败；外部 Linux 下非临时端口的 `ListenErrors`/回显超时；A1/A3/A4 必跑项失败；归档含私钥/真实凭据。
- **P1（重要但可带条件发布/需评估）**：真实 Windows 人工清单的某项失败且影响核心使用（如 Wintun 无法创建适配器、防火墙规则错误阻止同房间流量、UAC 安装失败、休眠无法恢复）；真实扩展在线发布/下载失败；Docker/systemd 0.2.5 冒烟失败（若属环境/未安装 Docker 应记 NOT RUN 而非失败）。
- **P2（低风险/文档/观察项）**：已知限制的再次确认（LN-R023-02 临时端口触发、旧 0.2.4 丢弃 VLAN 状态、文案/文档表述差异、可选抽检未执行、性能/耗时观察）。不得把 P0/P1 降级为 P2 以免影响通过结论。

### 7.2 报告格式（`retest-report-v0.2.5.md`，放在交付归档之外/独立提交）

请按以下结构提交（可加附录/日志附件；报告中不要写私钥、真实凭据、真实公网地址/用户名）：

1. **摘要**：总体结论 `PASS / FAIL / BLOCKED`（仅覆盖实际执行范围），一句话说明测试对象版本/归档哈希/测试日期/主机；列出阻断缺陷编号（P0/P1）与未实跑边界。
2. **环境**：发行版/内核/CPU/内存/Go/gcc/Docker/Compose/systemd/是否 root/云主机或本地 VM；源码归档名、SHA-256 核对结果、解包文件数、是否含禁止文件。
3. **逐阶段结果表**：A1（每子项）、A2、A3（每轮 exit code/耗时/DATA RACE/panic）、A4（A4.1–A4.6）、A5（QA06 200/追加、QA04 300/500、端口密集、多所有者、长压后复验）、B（B1–B4 或 NOT RUN）、C（C1–C4 或 NOT RUN）、D（或 NOT RUN）、W（M1–M8/桌面或 NOT RUN）。每行含 `项目 / 命令 / 结果 PASS|FAIL|NOT RUN|BLOCKED / 耗时或轮次 / 证据位置（日志文件名）`。
4. **LN-R024-01 关闭判定**：A5 QA06 `-count=200` 全 PASS + A3 QA06 race 10/10 + A3.1 完整 race 多轮全 PASS（以及是否观察到任何失败）。若未全部满足，不得写 closed；写明缺口与重开建议。
5. **继承 LN-R023-02 / LN-R023-01 观察**：是否出现 `PORT_CONFLICT`/`ListenErrors`/UDP 回显超时；触发端口是否在临时范围；如出现，保留完整诊断并判定性质（已知边界 vs 新 P0）。
6. **VLAN/扩展核验**：A4.3/A4.4 的 PASS 项、离线清单/候选 zip 验签/摘要结果、`state_file` 观察、旧服务端仿制结果；明确“未做真实 GitHub 在线下载/真实 Wintun/双机”等边界；若测试方收到 GitHub Release 资产并做了只读在线核对，另列实际 URL/资产大小/SHA-256 与清单签名核对结果（未做记 NOT RUN）。
7. **缺陷清单**：编号 `LN-R025-XX`、级别、现象/复现命令、期望/实际、日志摘录（脱敏）、是否阻断、建议修复/复测项。
8. **证据清单**：日志路径/大小/行数/seed、截图（脱敏）、产物哈希、临时数据已清理说明。
9. **结论与签署**：测试方/日期/时区；明确“本报告仅代表上述主机与执行范围”；不得替未执行项下结论，不得宣称官方 GitHub Release 已上线（除非实际核验并注明范围）。

### 7.3 交付前自检（测试方）

- [ ] 报告与日志位于被测副本之外；未把 `*.log`/`state.json`/`*.pem`/`*.exe`/`*.zip` 写入副本或提交到源码仓库。
- [ ] 报告中无生产私钥/Secret/真实建房密钥/邀请码/DPAPI 密文/真实公网地址/用户名/本机绝对路径；所有地址/ID 脱敏或为占位/合成。
- [ ] 逐项结果含命令、exit code、耗时/轮次/seed、日志位置；失败项保留完整诊断与原始输出，未删改/弱化测试。
- [ ] 已区分 PASS / FAIL / NOT RUN / BLOCKED（如无 Docker/systemd/Windows/公网，明确 NOT RUN）。
- [ ] 已确认源码归档与 `SHA256SUMS` 为 v0.2.5 最终版本；若发现交付物仍是旧 v0.2.4 或缺少 v0.2.5 文件，已记 BLOCKED 并说明。
- [ ] 未把本任务书 §0.3 的开发机基线当作你的结果；未把自动化进程内测试当作真实双机/驱动/UAC/防火墙通过。

---

## 8. 参考与相关文档

- 发布与升级：[`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`release-v0.2.4.md`](release-v0.2.4.md)（历史参考，仅 0.2.4 的基线/外部关闭证据）
- 契约：[`virtual-lan.md`](virtual-lan.md)、[`extensions.md`](extensions.md)、[`protocol.md`](protocol.md)、[`protocol-v2-notes.md`](protocol-v2-notes.md)、[`client-v2-api.md`](client-v2-api.md) §20
- 用户/人工：[`extensions-vlan-guide.md`](extensions-vlan-guide.md)、[`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`](../extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)、[`extensions/virtual-lan/README.md`](../extensions/virtual-lan/README.md)、[`extensions/README.md`](../extensions/README.md)、[`desktop/README.md`](../desktop/README.md)
- QA 证据：[`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13、[`tests/QA-REPORT-v0.2.4.md`](../tests/QA-REPORT-v0.2.4.md)（v0.2.4 原文归档）
- 上一版任务书（历史方法参考）：[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)
