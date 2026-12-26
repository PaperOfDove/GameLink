# Game Link（鸽链）v0.2.2 服务端 Linux 聚焦复测任务书（多轮 -race 与 v0.2.0→v0.2.2 保数据升级；含 Windows 人工复核清单）

> **历史存档注记（v0.2.3 时添加，v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本任务书针对 **v0.2.2**（服务端 `0.2.2`、客户端核心/CLI `2.0.2`、桌面 `0.2.2`），仅作历史记录与 v0.2.2 的 LN-R021-01 测试同步/多轮 `-race` 回归步骤参考。v0.2.3 的复测任务书归档于 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)（已由外部执行并交回 `retest-report-v0.2.3.md`）；**当前（v0.2.4）聚焦复测请使用 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)**：A5 最高优先（QA04 `-count=200/300` 必跑、建议 `500`，全部 PASS/0 FAIL/0 `PORT_CONFLICT`）、A3 多轮完整 `-race` 回归（至少 5 轮、建议 8 轮）、A2/A4、0.2.4 版本 B/C 冒烟（B4/C-upgrade v0.2.4 可选，仅附带 compat 时）；4 vCPU 虚拟机足够做 A3/A5（建议空载顺序），D 公网仍需真实云测试机+第二外网主机。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 本文中的版本期望（`0.2.2`/`2.0.2`）、exe 候选哈希、升级范围与判定规则不适用于 v0.2.4；v0.2.4 交付以随附 `SHA256SUMS` 与实际版本为准。下文正文保留 v0.2.2 原文。


> **交付对象**：能够登录/操作一台（或两台）Linux 测试机的测试 Agent 或工程师；以及可访问可交互 Windows 桌面会话的复核人员。
> **被测版本**：Game Link（鸽链）**`v0.2.2`**（测试稳定性补丁；协议 **`gamelink/2`**；服务端 `0.2.2`、客户端核心/CLI `2.0.2`、桌面 `0.2.2`；配置与状态 `version: 2`）。
> **任务书日期**：2026-12-25（Asia/Shanghai）。**报告交付**：`retest-report-v0.2.2.md`（或等价命名）。
> **任务性质**：v0.2.2 是 v0.2.1 的**测试稳定性补丁**，不是协议/功能版本。协议 `gamelink/2`、`GLI2` 邀请码、v2 配置/状态、`GLFILE2` 测试回退、`GLDPAPI2` 生产密文、权限/中继/配额语义、Docker `8443/udp` 与 systemd `443/udp` 全部沿用。**本版核心修复 LN-R021-01 是测试同步修复（不改产品运行逻辑）**：`client/lifecycle_restart_test.go` 在跨客户端 `LockTunnel` 前等待 host 公开快照包含新隧道，消除 `-race` 高负载下的偶发 `TUNNEL_NOT_FOUND`。v0.2.1 已修复的 LN-001（`GLFILE2` 测试/文档同步）、LN-002（管理员/玩家一次性 `invite list` 立即完整）、LN-003（QA04 重启测试夹具屏障）全部继承在本版中。本轮是**聚焦复测**：A1/A2 真实 Linux 构建与全量测试；**A3 多轮 `go test -race`（至少 3 轮、建议 5 轮）与 `client -race -count=20` 定向 restart 测试是本轮最高优先级，也是 LN-R021-01 最终关闭的唯一放行依据**；A4.4/A4.6 一次性 CLI 邀请列表（LN-002）；A5 QA04 压力 `-count=20/50/200`；B Docker 8443 与 C systemd 443 的 v0.2.2 冒烟；**B4 与 C-upgrade 必须使用随复测包附带的 v0.2.0 兼容输入构建真实旧版，补测 v0.2.0→v0.2.2 保数据升级**。v0.2.0 的完整角色/邀请/拉黑/多所有者中继/锁定配额/房主离线矩阵脚本保存在历史 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)；v0.2.1 的复测任务书归档于 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)。本轮不要求从头全量重演 v0.2.0 矩阵，但若在 0.2.2 上执行相关用例，期望语义与历史任务书一致。

> **为什么需要 Linux 复测（如实声明）**：v0.2.2 的开发与独立 QA 全部在 Windows 开发机完成。Windows 可执行范围结论 **PASS**（见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §10 与 [`release.md`](release.md)），但真实 Linux 上的多轮 `go test -race`、Unix 属主保留测试、**`GLFILE2`/`secrets.json` 非 Windows 运行分支**、全量 `tests`、Docker 8443 与 systemd 443 实机路径、**v0.2.0→v0.2.2 保数据升级**均**尚未实跑**。尤其 LN-R021-01：Windows 本机无 gcc/cgo，`-race` 尝试 exit 2 `requires cgo`；负向对照在临时副本删去等待后**非 `-race`** 也 100/100 通过，说明本机非 race 环境无法复现原竞态——**LN-R021-01 是否在真实 `-race` 多轮下彻底消失，只能由本任务书的 A3 实跑判定。** **在外部 Linux 报告交回前，任何文档/发布说明都不得把这些项写成实机已通过。** 请逐项记录 **PASS / FAIL / NOT RUN / BLOCKED** 与可复核证据；不得预填结论，不得因某一项无法执行而整体写成通过。

---

## 1. 范围与已知修复（先读）

### 1.1 本版修复与继承项

| 编号 | 范围 | 复测关注点 |
|---|---|---|
| **LN-R021-01**（v0.2.2 修复；**本轮最高优先级**） | 测试同步修复，不改产品运行时 | 旧 `client/lifecycle_restart_test.go` 的 `TestServerRestartAndClientRestartRecovery` 在 Alice `CreateTunnel("AliceLocked")` 返回后立即 `host.mgr.LockTunnel`；`LockTunnel` 按房主本机快照预检，而服务端广播事件在 `-race` 并发下可能尚未应用到 host 缓存，导致本地预检偶发 `TUNNEL_NOT_FOUND`。v0.2.2 在锁定前用 `waitForTunnelInSnapshot(host.mgr, …)` 轮询**公开快照**直到含 `AliceLocked` 且 admin-owned/enabled/unlocked/Alice admin/`MyRole=host`（5s 超时 `t.Fatalf`，10ms 仅采样，非固定 sleep，后续断言未弱化）；同类审计为 `testenv_test.go` 增加两个快照等待助手，并在 `cluster.join`/`setRole`、`roles_invites_test.go`、`tray_test.go`、`tunnels_test.go` 的跨客户端操作前补同类等待。**必须用 A3 的真实 `-race` 多轮与定向 `-count=20`+ 实测关闭；Windows 非 race 的 100/100 与负向对照不能替代。** |
| **LN-001**（v0.2.1 已修复，v0.2.2 继承） | 测试/文档与实现同步，非产品运行时故障 | `client/secret_other.go`（`!windows` build）的测试回退文件密钥存储：`secrets.json`、0600、`file-test-fallback`、魔数 **`GLFILE2\n`**；Windows 生产仍 `GLDPAPI2`/`secrets.dat`。v0.2.1 已同步断言/扫描正则/日志并新增 `TestQA09_SecretStoreMagicSync` 静态防漂移；v0.2.2 未改动 `client/secret_*.go`。**Windows 无法执行 `!windows` 运行分支，必须由真实 Linux 覆盖（A2/A3/A4）**；Windows 的 `GLDPAPI2` 严格断言未放宽。 |
| **LN-002**（v0.2.1 已修复，v0.2.2 继承；P0 回归） | 客户端产品修复 | 成员/管理员初始 `INVITE_LIST` 在 `WaitReady`/上线前同步并应用（重试、事件代次保护、关闭分类、角色变化主动重拉）；`Status.Invites` 按当前角色二次过滤；`RefreshNetwork` 不再静默吞同步错误（取消→`CANCELED`、超时→`TIMEOUT`）；CLI `invite list` 同步 `RefreshNetwork`；客户端/CLI 自 v0.2.1 起为 `2.0.1`，本版为 `2.0.2` 并沿用同一修复。**必须用真实一次性 CLI 进程分别验证管理员 A4.4 与玩家 A4.6：每次命令一启动就返回完整历史，不能靠循环重试/额外刷新/固定 sleep 才补齐**（命令本身内部等待属正常；不允许在命令之间手动 `network refresh` 后再查询才算通过）。 |
| **LN-003**（v0.2.1 已修复，v0.2.2 继承） | QA04 测试夹具竞态，产品数据面未改 | 修复后 `restartWithClients` 等待所有重连客户端进入重连且旧在线态作废后才启动新服务端，并加强快照/`Revision` 严格递增断言。Windows 上修复前 `-count=200` 复现 35 FAIL、修复后 50/50 与 200/200 全过。Linux 上需实际跑 QA04 压力（`-count=20`、`-count=50`、`-count=200`，见 A5）并报告每轮计数/耗时；任何 FAIL 保留测试名、时间戳、完整失败输出与复现命令。 |

### 1.2 必测重点（P0）与条件项

- **A1** 服务端/客户端版本与构建：`gamelink-server 0.2.2 (protocol v2)`、`gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`；`gofmt`/`vet`/`-trimpath` 构建通过。
- **A2** 无 `.git` v0.2.2 归档的干净副本上 `go test -count=1 ./...` 全绿；`tests/ -count=1 -v` 记录 36 个顶层测试全过；`tests/ -count=2 -shuffle=on` 全过（期望 72 PASS / 0 FAIL）；重点确认 `TestQA09_SecretStoreMagicSync`、`TestQA09_RuntimeArtifactsContainNoKeys`（Linux `GLFILE2`/0600/日志断言实际执行，不得 Skip）、`TestQA02_LN002...` 两项、`TestQA04_ClientHostOfflineRestartAndDelete` 实际 PASS；`TestQA10_DeployStaticReview` 应包含 `version_metadata_v022` 并通过。
- **A3（最高优先）** `CGO_ENABLED=1 go test -race -count=1 ./...` **连续至少 3 轮（建议 5 轮）**全部 exit 0、全部 0 `DATA RACE`/`WARNING`；`client -race -count=20`（或更高）定向 `TestServerRestartAndClientRestartRecovery`（建议同时覆盖同步审计涉及的 3 个测试）全部 PASS、0 `DATA RACE`；Unix 属主保留测试在 root 与普通用户身份均实际运行并通过（不能以“未找到测试/跳过”写成通过）。
- **A4.4 / A4.6** 真实裸二进制一次性 CLI 邀请列表回归：管理员视角与（降级后的）玩家视角每次全新进程立即完整、可见范围精确；另核对房主视角含全部历史。
- **A5** QA04 重启压力：`-count=20` 与 `-count=50` 必跑，`-count=200` 在时间允许时必跑（因环境资源确实不足而未跑须记 `NOT RUN` 并说明）；raw restart 各 10 轮；整体 `tests` 稳定性；设置 `-timeout` 合理，不缩短内置等待。建议附加 `-race` 下 QA04 `-count=20`（见 A3/A5）。
- **B** Docker/Compose 8443/udp 实机：B1–B3 验证 v0.2.2 镜像版本、新卷 `init --listen 0.0.0.0:8443`、`healthy`、非 root/只读/host/无 capability、`healthcheck`、`ss` 仅 UDP 8443、v2 持久化/重启、真实 CLI 握手/建房/角色/邀请冒烟；**B4（必测补测项）** 使用随复测包附带的 v0.2.0 兼容输入构建真实 v0.2.0 旧镜像，完成 `init` 并创建 v0.2.0 网络/成员/邀请/隧道后，保留卷/配置/证书/私钥/`state.json` 替换为 v0.2.2 镜像启动（**不重新 `init`**），验证版本 `0.2.2`、只监听预期端口、原网络/成员/角色/邀请仍有效、旧邀请码仍可导入、状态仍为 v2、无数据丢失。
- **C** systemd 原生 443/udp 实机：C1–C3 验证 v0.2.2 二进制、权限收尾、active、`healthcheck`、仅 UDP 443、非 root+仅 `CAP_NET_BIND_SERVICE`、v2 持久化/`systemctl restart` 恢复、真实 CLI 冒烟；**C-upgrade（必测补测项）** 使用同一 v0.2.0 兼容输入构建旧二进制，全新 `init` 并创建 v0.2.0 数据后，保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json` 仅替换为 v0.2.2 二进制启动（不重新 `init`），验证同 B4 的版本/监听/原数据/旧码可导入/状态 v2/无丢失。若环境无 systemd/无权限/非一次性主机：C 与 C-upgrade 如实 `NOT RUN`/`BLOCKED` 并说明，整体结论不得写成完整 PASS。
- **D** 外部可达性/防火墙：条件项；有第二台外网主机且可控制防火墙时执行，否则 `NOT RUN（条件不具备）`。
- **W** Windows 人工复核：条件项；可访问可交互 Windows 10 2004+/11 + WebView2 会话时按 §7 复核 v0.2.2 候选 exe（重点核对「关于」0.2.2 与 LN-002 邀请历史），否则如实 `NOT RUN（无 Windows 桌面）`。**不得绕过或触发 SmartScreen；先核对 exe 与随附 `SHA256SUMS`。**
- **v0.2.1→v0.2.2 实机替换（可选补充）**：若环境已有可用 v0.2.1 镜像/二进制与 v2 数据，可按同样原则替换为 v0.2.2 并确认数据延续；它不能替代使用 v0.2.0 兼容输入的 B4/C-upgrade。**v0.1.x 全新初始化/拒绝矩阵**的完整脚本见历史 v0.2.0 任务书；若本轮有旧 v0.1 artifact，可作为额外非阻塞抽检执行并如实记录，不计入本轮必过项。

**不在本任务范围**：修改产品源码/测试/部署模板以“让测试通过”（发现缺陷只记录，不私改；诊断可在临时副本并把修改与原始结果分开标注）；真实生产服务器/真实用户数据/真实硬件序列号；代码签名/SmartScreen 绕过；第三方供应链审计；重新设计协议或 v2 语义。

---

## 2. 测试对象、版本与完整性校验

### 2.1 固定版本字符串

- 服务端：`gamelink-server version` → 精确 `gamelink-server 0.2.2 (protocol v2)`；默认常量 `0.2.2`；`init` 的 `server.json` 为 `"version": 2`。
- 客户端/CLI：`gamelink-client --version` → 精确 `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`；`--json version` 应含 `version=2.0.2`、`alpn=gamelink/2`、`protocol=2`；`help` 首行含 `Game Link（鸽链）v0.2.2 客户端核心命令行（gamelink/2）`。
- 桌面候选（供 W/QA 对照）：PE `FileVersion`/`ProductVersion=0.2.2`（固定 `0.2.2.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`；候选 SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`（15,794,176 字节，mtime `2026-12-25 11:39:37 +08:00`），**最终以随附 `SHA256SUMS`/实际交付为准**；旧 v0.2.1 哈希 `e2ba25a3…7434` 字节数相同但哈希不同，仅历史。
- 协议/数据必须保持：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLDPAPI2`（Windows 生产；Linux 测试回退 `GLFILE2`）。**若版本号不是 0.2.2/2.0.2 或协议常量/状态版本被改，按 P0 缺陷记录并先核对交付物。**

### 2.2 源码归档、兼容输入与校验（两套独立清单，不得混用）

**① v0.2.2 发布校验（主交付）**：被测对象是随交付的 v0.2.2 源码归档（拟名 `game-link-v0.2.2-source.tar.gz` 与/或 `.zip`，实际文件名/顶层目录以交接说明与交付为准）与同批 `SHA256SUMS`。**归档自身的 SHA-256 不内嵌在本任务书或任何会被打进同一归档的文档中**；一律以随附 `SHA256SUMS` 为准。清单应至少包含 `GameLink.exe` 与交付给 Linux 的 v0.2.2 源码归档；若某文件不在本机（如 Windows exe 未传到 Linux），只核对**实际收到**的归档行并记录“exe 未在本机核对”，不要伪造缺失文件，也不要忽略校验失败。**任何 `SHA256SUMS` 行 FAIL/文件名不符/归档缺失 → 立即停止测试并报告交付方，不要自行“忽略校验”继续。**

**② v0.2.0 兼容升级测试输入（仅 B4/C-upgrade）**：随复测包另行附带由不可变 `v0.2.0` 标签生成的 `game-link-v0.2.0-source.tar.gz`（计划位于 `dist/compat/`，实际文件名/位置以交接说明为准），以及对应的 `COMPAT-SHA256SUMS`。它**不是 v0.2.2 发布附件，不进入也不得被加入 v0.2.2 的 `SHA256SUMS`/发布校验清单**；其哈希只以 `COMPAT-SHA256SUMS`/交接说明为准。它**只用于** B4 与 C-upgrade 构建 v0.2.0 旧镜像/旧二进制（旧版输出应为 `gamelink-server 0.2.0 (protocol v2)`、`gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`），在真实旧版上生成 v0.2.0 数据后再升级到 v0.2.2。**若兼容输入缺失或 `COMPAT-SHA256SUMS` 校验失败：B4/C-upgrade 记 `BLOCKED（兼容输入缺失/校验失败）`，不得用 v0.2.2 二进制伪装旧版，不得伪造旧数据，也不得把升级验证写成通过。**

在测试机上把交付物放入受保护的 `$WORK`（`$SECRETS` 另置，权限 700；凭据输出 `umask 077`；`$COMPAT` 独立存放兼容输入）：

```bash
set -euo pipefail
umask 022
WORK="${WORK:-$HOME/gl-retest-v022}"        # 自定工作区；报告中用 $WORK 占位，不写家目录/用户名
SECRETS="$WORK/secrets"
COMPAT="$WORK/compat"
mkdir -p "$WORK" "$SECRETS" "$COMPAT" "$WORK/run/logs"; chmod 700 "$SECRETS" "$COMPAT"
# 将交付的 v0.2.2 源码归档与 SHA256SUMS 放到 $WORK 后：
cd "$WORK"
sha256sum -c SHA256SUMS 2>&1 | tee "$WORK/sha256sums-check.log"
# 以上已收到文件的每一行必须 OK；记录是否含 GameLink.exe 及核对情况
tar -xzf game-link-v0.2.2-source.tar.gz     # 或解压 .zip；得到 $WORK/game-link-0.2.2（以实际为准）
ROOT="$(find "$WORK" -maxdepth 1 -type d -name 'game-link-0.2.2*' | head -n1)"
echo "ROOT=$ROOT"; ls -la "$ROOT"
# 兼容输入（若随复测包附带）：放入 $WORK/compat 后单独校验、单独解压；不得与上面的发布清单混用
cd "$COMPAT"
sha256sum -c COMPAT-SHA256SUMS 2>&1 | tee "$WORK/run/logs/compat-sha256sums-check.log"
# 以上已收到的兼容输入行必须 OK；记录文件名与校验结果；若有 FAIL 不得继续 B4/C-upgrade
tar -xzf game-link-v0.2.0-source.tar.gz     # 得到 $COMPAT/game-link-0.2.0（以实际顶层目录为准）
OLDROOT="$(find "$COMPAT" -maxdepth 1 -type d -name 'game-link-0.2.0*' | head -n1)"
echo "OLDROOT=$OLDROOT"; ls -la "$OLDROOT"
```

> 若交付说明使用的文件名/校验文件名不同，以交接说明为准并在报告中记录实际名称。若复测包未附带兼容输入或 `sha256sum -c COMPAT-SHA256SUMS` 有任一 FAIL：**不要**继续 B4/C-upgrade，记录 `BLOCKED（兼容输入缺失/校验失败）` 并通知交付方；其余 A/B1–B3/C1–C3 仍按本任务书执行，但整体不得写完整 PASS。

- **v0.2.2 交付物完整性核对**：`$ROOT` 应含 `go.mod`、`go.sum`、`pkg/`、`server/`、`client/`、`cmd/`、`tests/`、`deploy/`、`desktop/`、`docs/protocol.md`、`docs/release-v0.2.2.md`、`docs/release.md`、`docs/server-retest-v0.2.2.md`、`docs/final-acceptance-v0.2.2.md`（`t6/release-v022` 已产出）、`docs/release-v0.2.1.md`（历史）、`docs/release-v0.2.0.md`（历史）、`tests/QA-REPORT.md`、`tests/QA-REPORT-v0.2.1.md`（历史）、`tests/QA-REPORT-v0.2.0.md`（历史）（实际以归档清单为准）。`$ROOT` 不含 `.git/`、`.tools/`、`node_modules/`、`dist/*.exe`、真实配置/证书/密钥/状态/日志（`deploy/server.example.json` 是占位示例；不应存在真实 `server.json`、`secrets.*`、`*.pem`、`state.json` 交付文件）。记录：

```bash
cd "$ROOT"
test ! -e .git && echo "hasGitDir=False"
find . \( -name .git -o -name .tools -o -name node_modules -o -name '*.pem' -o -name 'secrets.*' -o -name 'server.json' -o -name 'state.json' \) -print
# 期望空；如仅有占位示例被误命名请如实注明
```

- **兼容输入来源核对（只读，不修改）**：记录 `$OLDROOT` 存在且无 `.git`；`grep -n 'defaultVersion' "$OLDROOT/cmd/gamelink-server/main.go"` 期望 `0.2.0`，`grep -n 'const ClientVersion' "$OLDROOT/client/client.go"` 期望 `2.0.0`；`grep -n 'ARG VERSION' "$OLDROOT/deploy/Dockerfile"` 期望旧版 `0.2.0`。不得把 `$OLDROOT` 的文件复制进 `$ROOT`，也不得把旧版版本常量改写成 v0.2.2 来冒充；旧版只能放在 `$WORK/upgrade/` 或独立构建副本中。
- **环境记录**（报告 §2）：`uname -a`、`cat /etc/os-release`、`nproc`、`go version`、`gcc --version`、`docker version`/`docker compose version`、`systemctl --version`、`ss -V`、当前用户与 `sudo -n true`/权限、是否可 `unshare -u`（B4/C-upgrade 的旧邀请码独立指纹导入可能用到）、是否有第二台外网主机、是否可访问 Windows 桌面。**本任务书不假设任何真实主机名/IP/路径；报告用占位符。**

### 2.3 安全规则与操作边界（必须遵守）

1. **只用合成数据**：测试用 `init` 现场生成的建房密钥、证书、`GLI2` 邀请码、设备指纹与回显载荷均为临时测试凭据。**不要**使用任何真实服务器地址、真实域名/公网 IP、真实密钥、生产邀请码、真实用户数据或真实硬件序列号。本文地址全部是回环（`127.0.0.1`、`127.77.x.y`）或 `<...>` 占位符。
2. **凭据隔离**：`$SECRETS` 权限 `700`，所有密钥/邀请码/init/邀请 new 输出用 `umask 077` 写入其中；**不要**把这些原文 `cat`/`tee` 到公开日志、终端截屏、聊天群或最终报告。报告只记录脱敏的命令/退出码/错误码/断言结果/字段名与非敏感计数（可写“已生成且仅存于受保护临时文件，已清理”）。`init` stdout 含 `glhost_...` 明文，`invite new`/`invite show` 含完整 `GLI2-...`，只允许进 `$SECRETS` 或内存变量比较，不写普通日志。
3. **只读源码**：在解压的 `$ROOT` 上与 `$OLDROOT` 的独立副本上构建与测试，不修改其产品/测试/部署/文档文件。需要诊断变异时复制到 `$WORK/tmp/` 并在报告中注明；不得把临时修改当作交付物或修改测试来消除 FAIL。
4. **最小权限与清理**：测试结束停止自己启动的全部进程/容器/服务；删除 `$SECRETS` 临时密钥/邀请码数据、`$WORK/run`、`$WORK/upgrade`（含旧数据备份，可能含明文凭据）与临时归档副本（脱敏报告/日志保留）；不在测试机留下可公网访问的服务或永久放宽防火墙/`ulimit`。Docker 用一次性容器/数据目录，结束 `docker rm -f` 自己创建的容器（不要误删他人容器/卷）；systemd 测试主机为一次性，结束停用/清理测试单元与 `/etc/gamelink`、`/var/lib/gamelink`（若曾在本机安装）。
5. **不要用默认数据目录做联调**：所有 CLI 显式 `--data-dir "$WORK/run/..."` 或 `$WORK/upgrade/...`；不要对真实用户目录/`~/.config/game-link`/`%APPDATA%` 跑测试。
6. **同一数据目录单进程**：同一 `--data-dir` 同一时刻只能有一个活动客户端进程。后台 `run` 时不可再用同目录执行 `invite new`/`invite list`/`member role`/`tunnel create` 等一次性命令（新会话会接管并让旧 `run` 进入 `REPLACED` 终态并持久化）。**先正常停止该目录的 `run` → 执行一次性命令 → 再按需启动 `run`**。一次性命令彼此是独立进程，正是 LN-002 回归所需的“真实一次性 CLI 语义”，每条命令必须启动新 OS 进程（正常 shell 循环已满足）。
7. **Linux 同机合成指纹**：Linux 上 CLI 设备指纹是仅测试用合成回退（平台 + 主机名），同一主机所有普通 CLI 数据目录得到**相同**指纹；同一网络内只能有一个已绑定成员数据目录（第二个导入会正确得到 `FINGERPRINT_IN_USE`）。A4 与 B4/C-upgrade 的常规操作使用「房主目录 `host` + 单成员目录 `member`」；多成员场景（管理员锁玩家、管理员间越权、多所有者双向中继等）由 A2 的 `tests/` 以合成指纹/独立回环段在 Linux 真实执行覆盖。**B4/C-upgrade 验证“旧邀请码仍可导入”需要一个与已绑定成员不同的合成指纹**：可在 `sudo unshare -u`（仅改变命名空间内主机名）或一次性的 Docker 容器 `--hostname`（B 阶段）中运行全新数据目录的 v0.2.2 CLI，也可使用第二台测试机；若三种方式都不可用，该子项记 `BLOCKED/NOT RUN` 并说明，不能把同目录/同指纹的 `FINGERPRINT_IN_USE` 写成导入成功。
8. **不连接外部目标**：所有服务/回显只绑定回环与测试机；不使用真实公网服务器。阶段 D 仅从第二台受控外网主机探测；仅记录占位地址。
9. **凭据一旦误入普通日志**：立即删除该日志并在报告注明“临时测试凭据误入已清理日志”；测试凭据均为一次性，测试后全部销毁。
10. **兼容输入隔离**：`$OLDROOT` 与其构建/运行产物只作为 B4/C-upgrade 的旧版输入，不得混入 `$ROOT`、v0.2.2 源码归档或 v0.2.2 发布校验清单；旧版数据备份位于 `$WORK/upgrade/`（700），测试后删除，不附原始 `state.json`/`server.json` 到报告。

### 2.4 环境要求与建议

| 用途 | 要求 |
|---|---|
| A 源码/测试/CLI | Linux x86_64 或 arm64；Go **1.27.5**（以归档 `go.mod` 为准，不擅自升级）；`gcc`/libc 开发头（A3 `-race` 必须）；`python3`、`nc`/`socat`、`jq`（或 `python3 -c` 解析 JSON）；建议 ≥4 CPU、≥8 GB 内存、≥10 GB 磁盘 |
| B Docker | Docker Engine 20.10+ 与 Compose v2；可拉取 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`（或可信镜像代理）；可 `sudo chown` `deploy/data`；常规（非 rootless 或有等价权限）Docker；端口 8443 空闲；**B4 另需随附的 v0.2.0 兼容输入与可构建 v0.2.0 旧镜像的资源/时间** |
| C systemd | 带 systemd 的一次性 Linux 主机/VM、root/sudo、`ss`、`curl`/`nc`；无 systemd 或不允许安装单元/占 443 时如实 `NOT RUN`/`BLOCKED`；与 B 同机时先停 Docker 释放资源；**C-upgrade 另需 v0.2.0 兼容输入；旧邀请码导入需 `unshare -u`、Docker `--hostname` 或第二台测试机之一** |
| D 外部可达性 | 第二台外网主机 + 可控防火墙/云安全组；缺失则 `NOT RUN` |
| W Windows 人工 | 可交互 Windows 10 2004+/11 x64 + WebView2 Runtime + 实际桌面会话；用于托盘/关闭弹窗/LN-002 视觉复核 |

时间预算：A1–A3 约数分钟至数十分钟（**`-race` 多轮与定向压力较久，建议预留 ≥30 分钟**）；A4.4/A4.6 约 1–2 分钟（首次构建）；A5 QA04 `-count=50` Linux 预计数十秒至一分钟级、`-count=200` 数分钟；整体 `tests` 数分钟；B1–B3、C1–C3 各约 10–20 分钟；**B4 与 C-upgrade 各另需约 10–20 分钟（含旧版构建/旧数据创建/升级验证）**。不要用固定 sleep 代替断言；等待用轮询/超时。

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
# 期望精确：gamelink-server 0.2.2 (protocol v2)
"$BIN/gamelink-client" --version 2>&1 | tee "$WORK/run/logs/client-version.txt"
# 期望精确：gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)
"$BIN/gamelink-server" --help | head -n 20
"$BIN/gamelink-client" --help | head -n 30
```

记录：构建成功、版本字符串精确（0.2.2 / 2.0.2，协议仍 v2）、`--help` 含 `init/run/healthcheck/version` 与 `profile/host/network/member/invite/tunnel/preview/import/run`。可选：`strings "$BIN/gamelink-server" | grep -F "$WORK"` 应无构建机路径残留（`-trimpath`）。若版本字符串不符：先核对归档 `SHA256SUMS` 与 `go.mod`/`cmd/gamelink-server/main.go` 默认常量（只读），记为 P0 FAIL 并停止被污染的后续结论。

### A2. 无 `.git` 归档的全量测试与独立 QA（P0）

> 本阶段在 §2.2 解压得到的 `$ROOT`（本身无 `.git/`）上运行。**不要**在带 `.git` 的其它工作树混跑后却声称“无 `.git` 已测”；报告中记录 `hasGitDir=False` 与 `$ROOT` 验证。

```bash
cd "$ROOT"
go test -count=1 ./... 2>&1 | tee "$WORK/run/logs/go-test-all.log"            # 期望 exit 0：pkg/server/client/cmd/tests 全部 ok
go test -count=1 ./tests/ -v 2>&1 | tee "$WORK/run/logs/qa-tests-v.log"       # 期望 exit 0；记录 36 个顶层测试名与 PASS/FAIL/SKIP
go test ./tests/ -count=2 -shuffle=on 2>&1 | tee "$WORK/run/logs/qa-tests-shuffle.log"   # 期望 exit 0；约 72 PASS（36×2）/0 FAIL，记录随机 seed 与耗时
```

重点核对（在 `qa-tests-v.log` / `qa-tests-shuffle.log` 中实际出现 PASS，而不是只看包级 ok）：

- **LN-001**：`TestQA09_SecretStoreMagicSync` PASS；`TestQA09_RuntimeArtifactsContainNoKeys` 在 Linux 上**实际执行并 PASS**（非 Skip/未运行）——应验证非 Windows 回退 `secrets.json` 权限 0600、魔数 `GLFILE2\n`、无 `secrets.dat`、日志/其它文件无明文密钥/邀请码/载荷/邀请哈希；如失败，保留完整输出与断言提示，按 P0 记录。
- **LN-002**：`TestQA02_LN002...AtReady`（真实 Manager 32 轮）与 `TestQA02_LN002...CLIInviteListSubprocess`（真实 OS 子进程）均 PASS（`-run '^TestQA02_LN002' -count=1 -v` 可单独聚焦；其 Linux 子进程走 `GLFILE2` 回退，正好同时覆盖 LN-001 的 Linux 运行分支）。
- **LN-003**：`TestQA04_ClientHostOfflineRestartAndDelete` 在 `qa-tests-v.log` 与两轮 shuffle 中 PASS；压力另见 A5。
- 其它 QA09/QA10：`TestQA09_SourceCopyWithoutGit` 在 Linux 归档环境可能按设计 Skip（无 `.tools/go`）；若 Skip 请如实记录并用“本 §2.2 无 `.git` 归档副本上 `go test ./...` / `tests` 全绿”作为替代证据。`TestQA10_DeployStaticReview` 全子测试 PASS（记录 `docker` 可用性或 `DOCKER-UNAVAILABLE`；静态审查不等于 B 实跑）。

任何 FAIL：保留完整输出（测试名/子测试/时间/错误码）、复现命令与 `-v` 日志，不要改测试来消除失败；按 §8 记缺陷。

```bash
# 可选聚焦复跑（结果与 A2 一致时同样计入证据）：
go test ./tests/ -run 'TestQA09_SecretStoreMagicSync|TestQA09_RuntimeArtifactsContainNoKeys|TestQA02_LN002|TestQA09_RepositoryHygieneAndSecretScan|TestQA10_DeployStaticReview' -count=1 -v 2>&1 | tee "$WORK/run/logs/qa-focus-022.log"
```

### A3. 竞态检测与 Unix 属主保留测试（P0，需要 gcc/cgo；LN-R021-01 关闭依据）

> **A3 是本版最关键、也是最终放行的决定性阶段。** 必须在真实 Linux 上用 `CGO_ENABLED=1` 与可用的 C 编译器运行；无 gcc/无法启用 cgo 时本阶段记 `BLOCKED（环境：无 C 工具链）`，整体不得写成 PASS，更不能以 Windows 非 `-race` 结果或交叉编译替代。若缺 C 工具链，可按发行版在一次性测试机上临时安装（如 `sudo apt-get install -y gcc libc6-dev` 或 `sudo dnf install -y gcc glibc-devel`），不要改源码。

```bash
cd "$ROOT"
go env CGO_ENABLED CC GOOS GOARCH
gcc --version | head -n1 || true        # 必须存在可用 C 编译器；否则 A3 记 BLOCKED
# 如默认 CGO_ENABLED=0，下面每条均显式前缀 CGO_ENABLED=1
```

**A3.1 全量 `-race` 连续多轮（至少 3 轮，建议 5 轮）**

```bash
ROUNDS="${ROUNDS:-5}"            # 最低 3；建议 5；不得低于 3
test "$ROUNDS" -ge 3 || { echo "ROUNDS must be >= 3"; exit 1; }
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
（`-timeout` 默认 10 分钟/包；若低配/高负载测试机确需放宽，可在不改语义前提下加 `-timeout 20m` 并在报告记录实际命令；不得降低并发、不得跳过 `tests` 包或 `client` 包。）

期望：`round=1..N` 每行 **exit=0、data_race_markers=0、fail_markers=0**，摘要中无 `NOT CLEAN` 行，包级输出均为 `ok`。任何一轮出现 exit≠0、`DATA RACE`、`WARNING: DATA RACE`、构建/cgo 失败或超时 → 保留该轮完整日志与栈，按 **P0 缺陷**记录；不得只重跑通过的那一轮当作全过，也不得删减测试/改断言来消除。记录每轮耗时、`nproc`、是否与其他负载并行、内核版本。

**A3.2 定向 restart 竞态压力（LN-R021-01 直接验证）**

```bash
# 主目标：至少 -count=20；时间允许建议 -count=50（或更高）；必须为真实 -race
CGO_ENABLED=1 go test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=20 -v > "$WORK/run/logs/race-client-restart-count20.log" 2>&1; echo "exit=$?"
grep -c '^--- PASS: TestServerRestartAndClientRestartRecovery' "$WORK/run/logs/race-client-restart-count20.log" || true   # 期望 20
grep -Ec 'DATA RACE|WARNING: DATA RACE' "$WORK/run/logs/race-client-restart-count20.log" || true                          # 期望 0
grep -E '^--- FAIL|^FAIL' "$WORK/run/logs/race-client-restart-count20.log" || true                                        # 期望无输出
# 时间允许的更高压力（可选，同一 P0 口径）：
# CGO_ENABLED=1 go test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=50 -v > "$WORK/run/logs/race-client-restart-count50.log" 2>&1; echo "exit=$?"
# 同步审计涉及的同类测试（强烈建议执行；至少覆盖 3 个测试）：
CGO_ENABLED=1 go test -race ./client/ -run '^(TestInviteAndRoleLifecycle|TestTrayToggleSemantics|TestTunnelLockQuotaRetained)$' -count=20 -v > "$WORK/run/logs/race-client-synced-count20.log" 2>&1; echo "exit=$?"
grep -c '^--- PASS' "$WORK/run/logs/race-client-synced-count20.log" || true    # 期望 60（3×20）
grep -Ec 'DATA RACE|WARNING: DATA RACE' "$WORK/run/logs/race-client-synced-count20.log" || true   # 期望 0
```
（主目标 `-count=20` 不得减少。若机器非常慢，同类测试可在时间不足时只跑 `-count=10` 并在报告写明实际档位，但主目标不能降。强烈建议的附加观察：`CGO_ENABLED=1 go test -race ./client/ -count=3 -shuffle=on` 覆盖全包乱序；`CGO_ENABLED=1 go test -race ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=20 -v` 覆盖 `-race` 下 QA04 并发重启；均记为 A3 证据。）

期望：`-race` 定向 `TestServerRestartAndClientRestartRecovery` **20/20 PASS**（若跑了 50 则 50/50），**0 DATA RACE**，无 `TUNNEL_NOT_FOUND`、无 `WARNING: DATA RACE`；同类测试各轮通过、0 race。**这是判定 LN-R021-01 是否真正关闭的直接证据。** 任何一轮出现 `TUNNEL_NOT_FOUND`、其它 FAIL、race 或超时 → 保留完整日志/失败轮次/`-race` 栈，按 P0 记录；不要以增加 sleep/延长超时/改测试来掩盖。

**A3.3 Unix 属主保留测试（root 与普通用户身份均实际运行）**

```bash
cd "$ROOT"
go test ./server/ -list 'Init|Preserve|Owner' 2>&1 | tee "$WORK/run/logs/owner-tests-list.txt"
sudo env PATH="$PATH" GOROOT="$(go env GOROOT)" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" \
  go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-root.log"
go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-user.log"
```
记录：属主测试在 root 与普通用户下实际 PASS 的测试名/数量，不能以“未找到测试/跳过”写成通过；若测试名不完全匹配，先按 `owner-tests-list.txt` 选取实际名称（并记录实际 `-run` 表达式）。若 sudo 环境受限，改用 `sudo env PATH="$(command -v go):$PATH" ... go test ...` 并保留输出。属主测试不要用 `-race` 代替 A3.1/A3.2 证据；分开记录。

**A3 结论记录表（报告必须包含）**

| 项 | 命令要点 | 退出码 | PASS/FAIL 计数 | DATA RACE 计数 | 耗时 | 结论（PASS/FAIL/BLOCKED） |
|---|---|---|---|---|---|---|
| A3.1 全量 `-race` 第 1..N 轮 | `CGO_ENABLED=1 go test -race -count=1 ./...` | 每轮 0 | 每轮 0 FAIL | 每轮 0 | 每轮记录 | 仅全部轮清洁才 PASS |
| A3.2a restart 定向 `-race -count=20` | `./client/ -run '^TestServerRestartAndClientRestartRecovery$'` | 0 | 20 PASS / 0 FAIL | 0 | 记录 | 仅全过才 PASS |
| A3.2b 同类测试 `-race`（如执行） | 3 个同步测试 | 0 | 期望 60 PASS | 0 | 记录 | 记录实际 `-count` |
| A3.3 root 属主测试 | `sudo … go test ./server/ -run …` | 记录 | 实际 PASS 测试名/数 | — | 记录 | 未找到/跳过不算 PASS |
| A3.3 普通用户属主测试 | `go test ./server/ -run …` | 记录 | 实际 PASS 测试名/数 | — | 记录 | 同上 |

**判定**：A3.1 所有轮次 exit 0 且 0 DATA RACE；A3.2a 至少 20 轮全 PASS 且 0 DATA RACE；A3.3 root 与普通用户均实际 PASS → A3 PASS。任一 P0 失败 → FAIL 并记缺陷；缺 C 工具链/无法 sudo 属主测试 → 对应项 `BLOCKED`，整体不得写完整 PASS。**再次强调：LN-R021-01 的关闭结论只能来自本阶段真实 `-race` 多轮证据；Windows 非 `-race` 100/100 与负向对照不构成 `-race` 通过。**

### A4. 真实二进制一次性 CLI 回归（裸二进制，回环高位端口；P0）

> 设计：房主数据目录 `$H` + 单个成员数据目录 `$M`；Linux 同机指纹相同，不模拟第二成员（多成员由 A2 的 `tests/` 覆盖）。所有 `invite new`/`invite show` 输出只进 `$SECRETS/bare/`；所有查询 JSON 日志脱敏且不得含密钥字段。**每个 `"$C" --data-dir ...` 都是一条独立的一次性 OS 进程命令**，符合 LN-002 的实际使用方式。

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
"$C" --data-dir "$H" --json host create --server "$S" --name "Linux Retest 022" > "$BARE/host-create.json"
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
A_IID=$(jq -r .invite_id "$SECRETS/bare/m-inv-a.json"); A_CODE=$(jq -r .code "$SECRETS/bare/m-inv-a.json")
( umask 077; "$C" --data-dir "$M" --json invite new --network "$NID" --ttl 1d > "$SECRETS/bare/m-inv-b.json" )
B_IID=$(jq -r .invite_id "$SECRETS/bare/m-inv-b.json"); B_CODE=$(jq -r .code "$SECRETS/bare/m-inv-b.json")
# 5 条全新的 OS 子进程，每条单独启动客户端并立即查询；不得在查询前手动 refresh、循环重试或 sleep：
for i in 1 2 3 4 5; do
  "$C" --data-dir "$M" --json invite list --network "$NID" > "$BARE/logs/ln002-admin-$i.json"
  jq -e 'length == 2' "$BARE/logs/ln002-admin-$i.json" >/dev/null || { echo "FAIL admin round $i: not exactly 2 records"; }
  jq -e '[.[] | select(.invite_id=="'"$A_IID"'" and .status=="replaced" and .invalid_reason=="replaced")] | length == 1' "$BARE/logs/ln002-admin-$i.json" >/dev/null || echo "FAIL admin round $i: A not replaced/replaced"
  jq -e '[.[] | select(.invite_id=="'"$B_IID"'" and .status=="active")] | length == 1' "$BARE/logs/ln002-admin-$i.json" >/dev/null || echo "FAIL admin round $i: B not active"
  jq -e '[.[] | select(.inviter_role == 1)] | length == 0' "$BARE/logs/ln002-admin-$i.json" >/dev/null || echo "FAIL admin round $i: host record leaked"
  echo "admin round $i processed (see JSON assertions above)"
done | tee "$BARE/logs/ln002-admin-summary.txt"
# 记录每次原始 JSON 的脱敏元数据（不打印 code/密钥）：
jq '[.[] | {invite_id,inviter_role,status,invalid_reason,ttl_seconds}]' "$BARE/logs/ln002-admin-1.json"
# 原始 invite list JSON 不得含密钥字段（期望计数 0）：
for i in 1 2 3 4 5; do grep -Eic 'key_hash|"code"|"key"' "$BARE/logs/ln002-admin-$i.json" || true; done
# 当前码：invite show 返回 active B（只在内存比较，不把原文打印到普通日志）：
B_SHOW=$("$C" --data-dir "$M" --json invite show --network "$NID" | jq -r .code)
[ "$B_SHOW" = "$B_CODE" ] && echo "admin invite show == B active" || echo "FAIL admin invite show != B"
```

期望：5/5 轮管理员 `invite list` 精确 **2 条**（只有自己的 A/B，**不含房主 H 的记录**、不含其它管理员/访客），A `replaced/replaced`、B `active`、`inviter_role=2`（管理员）；原始 JSON 无 `code`/`key_hash`/`key`。**若出现空/仅 1 条/时好时坏，记录轮次、原始（脱敏）JSON、是否首次进在线即返回、完整 stderr/退出码，按 LN-002 回归失败 P0 记录**（不要靠自动重试或改成先 `network refresh` 再查来“掩盖”）。

**A4.6 降为玩家：角色变更使旧码失效；一次性玩家 `invite list` 立即完整（LN-002 回归，P0）**

```bash
# 房主把管理员降为玩家（此时成员无后台 run，一次性命令安全）；B 应变为 invalid/role_changed，A 保持 replaced
"$C" --data-dir "$H" --json member role --network "$NID" --member "$MID" --role player > "$BARE/logs/demote-player.json"
jq -e '.snapshot.members[] | select(.member_id=="'"$MID"'") | .role == 3' "$BARE/logs/demote-player.json" >/dev/null && echo "member demoted to player"
# 玩家生成固定 600 秒新码 C（active，inviter_role=3）；房主/管理员不允许的 600 秒档此前可由管理员或房主单独核对（可选）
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

期望汇总：管理员 5/5 轮 2 条（A replaced/replaced、B active；不含房主/同级管理员）；降玩家后玩家 6/6 轮 3 条（A replaced/replaced/admin 7d、B invalid/role_changed/admin 1d、C active/player/600s；仅自己历史）；房主 1 次 4 条（H active/host、A、B、C）；`invite show` 在升级后分别等于 B/C 当前 active 码；原始列表 JSON 永不出现 `code`/`key_hash`/`key`。`inviter_role` 等字段名以实际 `--json` 输出为准；若某字段命名不同但语义等价，请在报告中列实际字段并做等价断言，不要硬套导致误判。**若任何一次性调用（不经重试）出现空/遗漏/旧码错误状态 → LN-002 回归失败 P0。** 退出码非 0 或 `FAIL ...` 行任一出现即不得判通过。

### A5. QA04 重启压力、raw restart 与整体稳定性（P0）

```bash
cd "$ROOT"
# LN-003 继承项：修复后的同一屏障用例必须稳定全过（20、50 必跑；200 时间允许必跑）：
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=20 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-count20.log"   # 期望 20 PASS / 0 FAIL
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-count50.log"   # 期望 50 PASS / 0 FAIL
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=200 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-count200.log" # 期望 200 PASS / 0 FAIL；预计数分钟
# 其余 restart/接管/断线相关测试复苏抽查（各 10 轮；至少跑 raw-only 两项，建议全部 6 个）：
go test ./tests/ -run '^(TestQA04_PersistenceServer|TestQA03_FingerprintBindingServer)$' -count=10 -v 2>&1 | tee "$WORK/run/logs/restart-raw-count10.log"
go test ./tests/ -run '^(TestQA04_PersistenceServer|TestQA03_FingerprintBindingServer|TestQA04_HostDisconnectKeepsNetworkServer|TestQA04_ClientHostTakeoverReplaced|TestQA04_HostTakeoverAndOpenValidationServer|TestQA03_FingerprintChangedDetectedOnReconnect)$' -count=10 -v 2>&1 | tee "$WORK/run/logs/restart-other-count10.log"
# 整体再跑（A2 已跑 -count=2 -shuffle=on；可再 -count=1 或 -count=3；显式 -count 禁缓存）：
go test ./tests/ -count=1 2>&1 | tee "$WORK/run/logs/qa-tests-again.log"
```
可选加强（强烈建议，若 A3 尚未覆盖）：`CGO_ENABLED=1 go test -race ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=20 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-race-count20.log"`（期望 20 PASS / 0 FAIL、0 DATA RACE；记入 A5/A3 证据）。

记录每项退出码、`ok` 行与耗时、PASS/FAIL 数量（`grep -c '^--- PASS'` 或 `go test -json` 摘要）；`-count=200` 因环境时间确实不足未跑时记 `NOT RUN（时间不足）` 与已完成档位，不得虚报。失败时保留**全部** `--- FAIL` 行（测试名/子测试/时间戳/错误输出）与复现命令。任何 QA04 失败（尤其 `qa_persistence_test.go` 回显 EOF/强制关闭）按 P0 缺陷记录，写明 `-count`、是否 `-race`、内核/CPU/负载；不要用增加 sleep/降低并发/修改断言来“修复”测试。已知风险提示：Linux 低配/高负载/`-race` 下时长可能显著长于 Windows 基线；按实际报告，不可用 Windows 数字预填 PASS。

---

## 4. 阶段 B：Docker / Compose 8443/udp 实机抽检（P0）

> 目的：确认 v0.2.2 镜像版本元数据与 v2 持久化/握手/基本角色邀请冒烟在真实 Linux Docker 上正常；**不要求**重演 v0.2.0 历史任务书全部 E2E 矩阵。若 Docker/拉取镜像/权限不具备：如实 `NOT RUN`/`BLOCKED（环境）` 并说明，整体不得写完整 PASS。推荐复制源码到一次性 `$WORK/docker-src` 以免污染 `$ROOT`；**不要把测试生成的密钥/配置写回源码树**。

### B1. 构建镜像与版本（P0）

```bash
mkdir -p "$WORK/docker-src" "$WORK/run/logs"; chmod 700 "$SECRETS"
SRC="$WORK/docker-src/src"; cp -a "$ROOT" "$SRC"          # 一次性副本；$ROOT 保持只读
cd "$SRC/deploy"
docker compose build 2>&1 | tee "$WORK/run/logs/docker-build.log"     # Dockerfile 默认 ARG VERSION=0.2.2
docker run --rm gamelink-server:local version 2>&1 | tee "$WORK/run/logs/docker-version.txt"
# 期望精确：gamelink-server 0.2.2 (protocol v2)
```

记录镜像 ID、`docker compose build` 的 `VERSION/ARG` 证据（Dockerfile 默认 `0.2.2`）、镜像内 `/usr/local/bin/gamelink-server version`。若仍显示 `0.1.x`/`0.2.0`：检查是否复用了旧标签/缓存（`docker compose build --pull --no-cache` 后重试），仍不对按 P0 缺陷记录。构建/启动失败若因测试机无法拉取基础镜像/无网络/无 Docker 权限，按 `BLOCKED（环境）` 记录而非产品 FAIL；若 `Dockerfile` 本身构建错误/版本不对/健康检查失败，则按缺陷记录。

### B2. 全新数据卷初始化、启动、健康、加固与监听（P0）

```bash
DC="$SRC/deploy"
mkdir -p "$DC/data"; sudo chown -R 65532:65532 "$DC/data"; sudo chmod 700 "$DC/data"
( umask 077; cd "$DC"; docker compose run --rm gamelink-server init --listen 0.0.0.0:8443 > "$SECRETS/docker-init.out" 2> "$WORK/run/logs/docker-init.err" )
DOCKER_HOST_KEY=$(grep -oE 'glhost_[a-z0-9]+' "$SECRETS/docker-init.out" | head -n1)
DOCKER_FP=$(grep -oE '[0-9a-f]{64}' "$SECRETS/docker-init.out" | head -n1)
test "${#DOCKER_HOST_KEY}" -ge 59 && test "${#DOCKER_FP}" -eq 64 && echo "docker init secrets captured (not printed)"
# 注意：{ umask 077; cd ...; } 在同一子 shell；若上面 cd 未生效/路径不同，改用绝对 -f 路径，凭据始终仅写 $SECRETS。
sudo jq '{version,listen,state_file}' "$DC/data/server.json"      # 期望 version=2, listen=0.0.0.0:8443, state_file=data/state.json（路径以实际配置为准）
sudo ls -laR "$DC/data" | sed -n '1,30p'                           # 属主 65532；私钥 0600；配置/证书；此时可尚无 state.json
( cd "$DC"; docker compose up -d ); sleep 8
( cd "$DC"; docker compose ps )                                    # 期望 Up (healthy)（若仍 starting 再等并记录；仍不 healthy 记 FAIL）
docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' gamelink-server 2>&1 | tee "$WORK/run/logs/docker-health.txt"   # 容器名以实际 compose 为准
( cd "$DC"; docker compose exec gamelink-server /usr/local/bin/gamelink-server healthcheck ); echo "health exit=$?"   # 期望 exit 0
sudo ss -lunp | grep -F ':8443' | tee "$WORK/run/logs/docker-ss-udp.txt"     # 期望仅 gamelink-server 的 UDP 0.0.0.0:8443 监听
sudo ss -lunpt | grep -F ':8443' || true                                     # 不应有 gamelink-server TCP 监听
docker inspect gamelink-server --format 'user={{.Config.User}} readonly={{.HostConfig.ReadonlyRootfs}} network={{.HostConfig.NetworkMode}} capdrop={{json .HostConfig.CapDrop}} capadd={{json .HostConfig.CapAdd}} sec={{json .HostConfig.SecurityOpt}}' | tee "$WORK/run/logs/docker-inspect.txt"
# 期望 user=65532:65532、readonly=true、network=host、CapDrop [ALL]、CapAdd []/null、SecurityOpt 含 no-new-privileges:true
( cd "$DC"; docker compose logs --tail=60 ) 2>&1 | tee "$WORK/run/logs/docker-logs.txt"
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/docker-logs.txt" || true)"; done   # 期望 0；另确认日志显示版本 0.2.2、监听 0.0.0.0:8443
```

若 `healthy` 一直不健康/`bind: permission denied`：记录 `docker inspect --format '{{json .State.Health}}'`、日志和配置；常见原因是 `init` 漏 `--listen 0.0.0.0:8443`、数据目录属主不对或旧 v1 残留。**不要**加 `cap_add`/`privileged`/root/`ports:` 来“修好”；环境问题标 `BLOCKED`，产品/模板问题按缺陷记录。

### B3. 真实 CLI 握手、建房、角色/邀请与 v2 持久化冒烟（P0）

在宿主机用 `$BIN/gamelink-client`（2.0.2）与独立一次性数据目录 `$WORK/run/docker/{host,member}`；host 网络下容器监听宿主 `127.0.0.1:8443`。所有 `invite new/show` 明文只写 `$SECRETS/docker/`（先 `mkdir -p "$SECRETS/docker"; chmod 700 "$SECRETS/docker"`）。以下命令沿用 B1/B2 同一 shell 会话中的 `DC`（若分开执行请重新设置 `DC="$WORK/docker-src/src/deploy"`；`BIN`/`WORK`/`SECRETS` 同前）。

```bash
S="127.0.0.1:8443"; C="$BIN/gamelink-client"; DH="$WORK/run/docker/host"; DM="$WORK/run/docker/member"
mkdir -p "$WORK/run/docker/logs" "$SECRETS/docker"
"$C" --data-dir "$DH" host add --server "$S" --host-key "$DOCKER_HOST_KEY" >/dev/null
"$C" --data-dir "$DH" --json host trust --server "$S" --fingerprint "$DOCKER_FP" --yes > "$WORK/run/docker/trust.json"   # confirmed=true, exit 0
"$C" --data-dir "$DH" --json host create --server "$S" --name "Docker Smoke 022" > "$WORK/run/docker/host-create.json"
DNID=$(jq -r .network_id "$WORK/run/docker/host-create.json"); test "${#DNID}" -eq 32 && echo "docker NID captured"
( umask 077; "$C" --data-dir "$DH" --json invite new --network "$DNID" --ttl 1d > "$SECRETS/docker/h-inv.json" )
DH_CODE=$(jq -r .code "$SECRETS/docker/h-inv.json"); DH_IID=$(jq -r .invite_id "$SECRETS/docker/h-inv.json")
# 成员一次性导入 => 访客；提升管理员；管理员生成 A/B 两张码（A 被 B 替换）；一次性 invite list 立即完整（LN-002 在 Docker 服务端上的额外冒烟）
"$C" --data-dir "$DM" --json import "$DH_CODE" > "$SECRETS/docker/member-import.json"
DMID=$(jq -r .my_member_id "$SECRETS/docker/member-import.json"); jq -e '.my_role == 4' "$SECRETS/docker/member-import.json" >/dev/null && echo "docker guest joined"
"$C" --data-dir "$DH" --json member role --network "$DNID" --member "$DMID" --role admin > "$WORK/run/docker/promote-admin.json"
( umask 077; "$C" --data-dir "$DM" --json invite new --network "$DNID" --ttl 7d > "$SECRETS/docker/m-inv-a.json" )
DA_IID=$(jq -r .invite_id "$SECRETS/docker/m-inv-a.json")
( umask 077; "$C" --data-dir "$DM" --json invite new --network "$DNID" --ttl 1d > "$SECRETS/docker/m-inv-b.json" )
DB_IID=$(jq -r .invite_id "$SECRETS/docker/m-inv-b.json")
"$C" --data-dir "$DM" --json invite list --network "$DNID" > "$WORK/run/docker/ln002-admin.json"
jq -e 'length == 2' "$WORK/run/docker/ln002-admin.json" >/dev/null && jq '[.[] | {status,invalid_reason,inviter_role}]' "$WORK/run/docker/ln002-admin.json"
# 期望 2 条：A replaced/replaced、B active/inviter_role=2；不含房主记录；原始 JSON 无 code/key_hash/key
grep -Eic 'key_hash|"code"|"key"' "$WORK/run/docker/ln002-admin.json" || true
# 持久化：优雅重启容器，等待 healthy（最多 ~30 秒轮询），一次性 CLI 读取持久化的角色/邀请元数据（不需要重新导入）
( cd "$DC"; docker compose restart ); sleep 5
for i in $(seq 1 30); do st=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{end}}' gamelink-server 2>/dev/null || true); [ "$st" = healthy ] && break; sleep 1; done; echo "after restart health=$st"
"$C" --data-dir "$DM" --json member list --network "$DNID" > "$WORK/run/docker/member-list-after.json"
jq -e '.[] | select(.member_id=="'"$DMID"'") | .role == 2' "$WORK/run/docker/member-list-after.json" >/dev/null && echo "role admin persisted after restart"
"$C" --data-dir "$DM" --json invite list --network "$DNID" > "$WORK/run/docker/ln002-admin-after.json"
jq -e 'length == 2' "$WORK/run/docker/ln002-admin-after.json" >/dev/null && echo "invite history persisted after restart"
# v2 状态文件检查（路径以 compose 挂载为准，常见 $DC/data/data/state.json 或 $DC/data/state.json；先 find）：
sudo find "$DC/data" -maxdepth 3 -name state.json -print
STATE_DOCKER=$(sudo find "$DC/data" -maxdepth 3 -name state.json | head -n1)
sudo stat -c '%U:%G %a %s %n' "$STATE_DOCKER"      # 期望 65532:65532、600
sudo jq '{version, networks: (.networks|length), members: [.networks[].members[]|{role}], invites: [.networks[].invites[]|{status, has_hash: (.key_hash != null)}]}' "$STATE_DOCKER" | head -n 40
# 期望 version=2；网络仍在；成员 role=2；邀请记录仍在且含哈希标记（不打印 key_hash 值）
sudo grep -E 'GLI2-|glhost_|PRIVATE KEY|"code"' "$STATE_DOCKER" >/dev/null 2>&1; echo "plaintext-in-state grep exit=$?"   # 期望非 0（无命中）
```

记录所有退出码与断言结果；若 `docker compose restart` 后不健康/状态丢失/角色未持久化/邀请历史缺失，按 P0 记录（先确认 compose 卷挂载与 `state_file` 路径正确，排除测试命令问题）。若日志/状态出现明文密钥或邀请码，按高优先级安全缺陷记录。正常结束测试：停止宿主侧启动的 CLI 进程；`(cd "$DC"; docker compose down)`；确认无遗留容器监听 8443；删除 `$SECRETS/docker` 与 `$WORK/run/docker` 临时凭据/数据（保留脱敏日志/JSON 元数据）。

### B4. 必测补测项：v0.2.0→v0.2.2 保数据升级（Docker 8443/udp；使用随附 `game-link-v0.2.0-source.tar.gz` 兼容输入）

> **目标**：用**真实 v0.2.0 旧镜像**在全新数据目录上初始化并创建 v0.2.0 的网络/成员/角色/邀请/隧道，保留 `server.json`、`certs/`（证书与私钥）、`state.json`，**不重新 `init`**、不删除数据目录，直接替换为 v0.2.2 镜像启动，验证版本、监听、原数据、旧邀请码可导入、state v2 与无数据丢失。**B4 是必测项，不再是“条件加分项”**；只有兼容输入缺失/校验失败、或 Docker 环境不可用才记 `BLOCKED`/`NOT RUN` 并说明原因，且整体不得写成完整 PASS。**不得用 v0.2.2 二进制冒充旧版，也不得用伪造的旧 `state.json` 代替真实 v0.2.0 写出的数据。** 建议用独立数据目录与独立容器名（`gamelink-upgrade` / `gamelink-upgrade-v022`），不要复用 B2/B3 的容器或卷；结束清理自己创建的容器与数据目录。

**B4.0 校验兼容输入、确认来源（只读）**

`$COMPAT`/`$OLDROOT` 已按 §2.2 用 `COMPAT-SHA256SUMS` 单独校验并解压；若未附带、校验失败或 `$OLDROOT` 不是 v0.2.0 源码 → B4 记 `BLOCKED（兼容输入缺失/校验失败/来源不符）`，停止 B4。确认：

```bash
ls -la "$COMPAT"; echo "OLDROOT=$OLDROOT"
test -d "$OLDROOT" && test ! -e "$OLDROOT/.git" && echo "compat source present (no .git)"
grep -n 'defaultVersion' "$OLDROOT/cmd/gamelink-server/main.go" | head -n2     # 期望包含 0.2.0
grep -n 'ClientVersion' "$OLDROOT/client/client.go" | head -n2               # 期望 2.0.0
grep -n 'ARG VERSION' "$OLDROOT/deploy/Dockerfile" | head -n2               # 期望 0.2.0
grep -F 'game-link-v0.2.0-source' "$COMPAT/COMPAT-SHA256SUMS" || echo "compat checksum line naming differs; record actual file (do not add it to v0.2.2 SHA256SUMS)"
# 明确记录：兼容输入哈希只在 COMPAT-SHA256SUMS/交接说明中，不属于 v0.2.2 发布校验清单。
```

**B4.1 从 v0.2.0 兼容输入构建旧镜像与旧 CLI（只读使用 `$OLDROOT`）**

```bash
BIN="$WORK/bin"; mkdir -p "$WORK/upgrade" "$WORK/run/logs" "$BIN"; chmod 700 "$WORK/upgrade"
OLD_SRC="$WORK/upgrade/docker-old-src"; rm -rf "$OLD_SRC"; cp -a "$OLDROOT" "$OLD_SRC"
# 旧服务端镜像（由 v0.2.0 源码真实构建；不要用新版源码或把 VERSION 改成 0.2.2）
docker build --build-arg VERSION=0.2.0 -f "$OLD_SRC/deploy/Dockerfile" -t gamelink-server:0.2.0-old "$OLD_SRC" 2>&1 | tee "$WORK/run/logs/upgrade-build-old-image.log"
docker run --rm gamelink-server:0.2.0-old version 2>&1 | tee "$WORK/run/logs/upgrade-old-version.txt"
# 期望精确：gamelink-server 0.2.0 (protocol v2)（不是 0.2.2）
# 旧客户端 CLI（同一 v0.2.0 源码，用于在旧版上建房/邀请/建隧道；Linux 测试回退 GLFILE2）
( cd "$OLDROOT" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$BIN/gamelink-client-0.2.0" ./cmd/gamelink-client )
"$BIN/gamelink-client-0.2.0" --version 2>&1 | tee "$WORK/run/logs/upgrade-old-client-version.txt"
# 期望精确：gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)
```
若旧镜像构建失败属于构建环境/拉取基础镜像问题 → 记 `BLOCKED（环境）`；若旧源码版本不是 `0.2.0`/`2.0.0` → 停止 B4，记录兼容输入交付问题。

**B4.2 在 v0.2.0 旧镜像上全新初始化并创建真实旧数据**

```bash
UD="$WORK/upgrade/docker-data"; rm -rf "$UD"; mkdir -p "$UD"; sudo chown -R 65532:65532 "$UD"; sudo chmod 700 "$UD"
mkdir -p "$SECRETS/upgrade/docker"; chmod 700 "$SECRETS/upgrade/docker"
# 全新 v0.2.0 init（只写 $UD；不触碰 $ROOT；凭据只入 $SECRETS）
( umask 077; docker run --rm -v "$UD:/var/lib/gamelink" gamelink-server:0.2.0-old init --listen 0.0.0.0:8443 > "$SECRETS/upgrade/docker/old-init.out" 2> "$WORK/run/logs/upgrade-old-init.err" )
OLD_HOST_KEY=$(grep -oE 'glhost_[a-z0-9]+' "$SECRETS/upgrade/docker/old-init.out" | head -n1)
OLD_FP=$(grep -oE '[0-9a-f]{64}' "$SECRETS/upgrade/docker/old-init.out" | head -n1)
test "${#OLD_HOST_KEY}" -ge 59 && test "${#OLD_FP}" -eq 64 && echo "old init secrets captured (not printed)"
sudo find "$UD" -maxdepth 3 -type f -printf '%u:%g %m %p\n' | sed -n '1,20p'     # 期望属主 65532；私钥 0600 等（路径以实际为准）
# 启动旧版容器（与 B2 相同的加固参数；显式绑定 $UD，后续升级复用同一数据目录）
docker rm -f gamelink-upgrade >/dev/null 2>&1 || true
docker run -d --name gamelink-upgrade --network host --read-only --user 65532:65532 --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /tmp:size=1m,mode=1777 -v "$UD:/var/lib/gamelink" gamelink-server:0.2.0-old run >/dev/null
for i in $(seq 1 30); do st=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{end}}' gamelink-upgrade 2>/dev/null || true); [ "$st" = healthy ] && break; sleep 1; done; echo "old container health=$st"
docker exec gamelink-upgrade /usr/local/bin/gamelink-server version        # 期望 gamelink-server 0.2.0 (protocol v2)
docker exec gamelink-upgrade /usr/local/bin/gamelink-server healthcheck; echo "old healthcheck exit=$?"    # 期望 0
sudo ss -lunp | grep -F ':8443'                                            # 期望仅 gamelink-server 旧版监听 0.0.0.0:8443 UDP
```
接着用旧 CLI（`$BIN/gamelink-client-0.2.0`，2.0.0）在独立数据目录创建旧数据（每步均为一次性进程，互不并发；邀请码只入 `$SECRETS/upgrade/docker`）：

```bash
CO="$BIN/gamelink-client-0.2.0"; OU="$WORK/upgrade/cli"; UH="$OU/host"; UM="$OU/member"; S="127.0.0.1:8443"
mkdir -p "$OU/logs" "$SECRETS/upgrade/docker"; chmod 700 "$OU" "$SECRETS/upgrade/docker"
"$CO" --data-dir "$UH" host add --server "$S" --host-key "$OLD_HOST_KEY" >/dev/null
"$CO" --data-dir "$UH" --json host trust --server "$S" --fingerprint "$OLD_FP" --yes > "$OU/logs/old-trust.json"
jq -e '.confirmed == true' "$OU/logs/old-trust.json" >/dev/null && echo "old TOFU confirmed"
"$CO" --data-dir "$UH" --json host create --server "$S" --name "Upgrade 020 Network" > "$OU/logs/old-host-create.json"
UNID=$(jq -r .network_id "$OU/logs/old-host-create.json"); test "${#UNID}" -eq 32 && echo "old NID captured"
# 房主 7 日邀请码 H（只入 $SECRETS）；成员一次性导入 => 访客，再由房主提升为管理员
( umask 077; "$CO" --data-dir "$UH" --json invite new --network "$UNID" --ttl 7d > "$SECRETS/upgrade/docker/old-h-inv.json" )
U_H_CODE=$(jq -r .code "$SECRETS/upgrade/docker/old-h-inv.json"); U_H_IID=$(jq -r .invite_id "$SECRETS/upgrade/docker/old-h-inv.json")
"$CO" --data-dir "$UM" --json import "$U_H_CODE" > "$SECRETS/upgrade/docker/old-member-import.json"
UMID=$(jq -r .my_member_id "$SECRETS/upgrade/docker/old-member-import.json"); test "${#UMID}" -gt 0 && echo "old MID captured"
jq -e '.my_role == 4' "$SECRETS/upgrade/docker/old-member-import.json" >/dev/null && echo "old guest joined"
"$CO" --data-dir "$UH" --json member role --network "$UNID" --member "$UMID" --role admin > "$OU/logs/old-promote-admin.json"
jq -e '.snapshot.members[] | select(.member_id=="'"$UMID"'") | .role == 2' "$OU/logs/old-promote-admin.json" >/dev/null && echo "old member promoted admin"
# 管理员生成 A(7d) 再 B(1d)：A 被替换为 replaced，B active（升级后应保留该历史）
( umask 077; "$CO" --data-dir "$UM" --json invite new --network "$UNID" --ttl 7d > "$SECRETS/upgrade/docker/old-m-inv-a.json" )
U_A_IID=$(jq -r .invite_id "$SECRETS/upgrade/docker/old-m-inv-a.json")
( umask 077; "$CO" --data-dir "$UM" --json invite new --network "$UNID" --ttl 1d > "$SECRETS/upgrade/docker/old-m-inv-b.json" )
U_B_IID=$(jq -r .invite_id "$SECRETS/upgrade/docker/old-m-inv-b.json")
# 创建 v0.2.0 隧道（房主自有 TCP，外端口示例 39021；先确认测试机该端口/网络内未被占用）
"$CO" --data-dir "$UH" --json tunnel create --network "$UNID" --name "UpgradeTCP" --protocol tcp --local-port 39021 --external-port 39021 > "$OU/logs/old-tunnel-create.json"
jq -e '.snapshot.tunnels[] | select(.name=="UpgradeTCP" and .protocol=="tcp" and .external_port==39021)' "$OU/logs/old-tunnel-create.json" >/dev/null && echo "old tunnel created in v0.2.0 snapshot"
"$CO" --data-dir "$UH" --json tunnel list --network "$UNID" > "$OU/logs/old-tunnel-list.json"
jq -e '.[] | select(.name=="UpgradeTCP" and .protocol=="tcp" and .external_port==39021)' "$OU/logs/old-tunnel-list.json" >/dev/null && echo "old tunnel persisted in v0.2.0"
# 记录旧版数据基线（脱敏元数据只存于 $WORK/upgrade，不进报告原文）
U_STATE=$(sudo find "$UD" -maxdepth 3 -name state.json | head -n1); echo "old state path relative to UD: ${U_STATE#"$UD"/}"
U_CFG=$(sudo find "$UD" -maxdepth 2 -name server.json | head -n1)
U_CERT=$(sudo find "$UD" -maxdepth 3 -name server.crt.pem | head -n1)
U_KEY=$(sudo find "$UD" -maxdepth 3 -name server.key.pem | head -n1)
sudo stat -c '%U:%G %a %s' "$U_STATE"; sudo jq '{version, networks:(.networks|length), members:[.networks[].members[]|{role}], invites:[.networks[].invites[]|{status,inviter_role,has_hash:(.key_hash!=null)}]}' "$U_STATE" > "$WORK/upgrade/state-before-meta.json"
sudo sha256sum "$U_CFG" "$U_CERT" "$U_KEY" "$U_STATE" | tee "$WORK/upgrade/files-before.sha256" >/dev/null
sudo grep -E 'GLI2-|glhost_|PRIVATE KEY|"code"' "$U_STATE" >/dev/null 2>&1; echo "old plaintext-in-state grep exit=$?"   # 期望非 0
```
字段名/输出结构以旧 CLI 实际 `--json` 为准：`tunnel create --json` 输出的是 NetworkStatus（含 `.snapshot.tunnels[]`）；`tunnel list --json` 输出隧道数组（`service_id`/`name`/`protocol`/`local_port`/`external_port` 等）。若某字段命名不同但语义等价，记录实际字段并做等价断言。**不要**在此阶段打印任何邀请码/密钥原文。`U_STATE` 的路径和文件名以实际 `init` 默认值为准，后续升级验证沿用同一变量/路径。

**B4.3 保留数据目录，替换为 v0.2.2 镜像启动（不重新 init、不删卷）**

```bash
# 1) 正常停止旧容器（SIGTERM），然后备份旧数据目录（留在 $WORK/upgrade，700；测试后删除；不得带出凭据）
docker stop -t 15 gamelink-upgrade
sudo cp -a "$UD" "$WORK/upgrade/docker-data-backup-v020"; sudo chown -R "$(id -u):$(id -g)" "$WORK/upgrade/docker-data-backup-v020"; chmod -R go-rwx "$WORK/upgrade/docker-data-backup-v020"
docker rm gamelink-upgrade
# 2) 从 v0.2.2 主源码 $ROOT 构建新镜像（独立 tag；不覆盖旧镜像，便于对照）
docker build --build-arg VERSION=0.2.2 -f "$ROOT/deploy/Dockerfile" -t gamelink-server:0.2.2-new "$ROOT" 2>&1 | tee "$WORK/run/logs/upgrade-build-new-image.log"
docker run --rm gamelink-server:0.2.2-new version 2>&1 | tee "$WORK/run/logs/upgrade-new-version.txt"   # 期望 gamelink-server 0.2.2 (protocol v2)
# 3) 用同一 $UD（原配置/证书/私钥/state）启动 v0.2.2；与 compose/旧容器相同的加固参数；绝不重新 init
docker run -d --name gamelink-upgrade-v022 --network host --read-only --user 65532:65532 --cap-drop ALL --security-opt no-new-privileges:true --tmpfs /tmp:size=1m,mode=1777 -v "$UD:/var/lib/gamelink" gamelink-server:0.2.2-new run >/dev/null
for i in $(seq 1 30); do st=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{end}}' gamelink-upgrade-v022 2>/dev/null || true); [ "$st" = healthy ] && break; sleep 1; done; echo "after upgrade health=$st"    # 期望 healthy
docker exec gamelink-upgrade-v022 /usr/local/bin/gamelink-server healthcheck; echo "new healthcheck exit=$?"    # 期望 0
docker exec gamelink-upgrade-v022 /usr/local/bin/gamelink-server version 2>&1 | tee "$WORK/run/logs/upgrade-running-version.txt"   # 期望 gamelink-server 0.2.2 (protocol v2)
docker inspect gamelink-upgrade-v022 --format 'user={{.Config.User}} readonly={{.HostConfig.ReadonlyRootfs}} network={{.HostConfig.NetworkMode}} capdrop={{json .HostConfig.CapDrop}} capadd={{json .HostConfig.CapAdd}} sec={{json .HostConfig.SecurityOpt}}' | tee "$WORK/run/logs/upgrade-docker-inspect.txt"
# 4) 监听：只应有 v0.2.2 gamelink-server 的预期 UDP 端口（本容器为 host 网络 8443/udp）
sudo ss -lunp | grep -E ':8443|gamelink-server' | tee "$WORK/run/logs/upgrade-ss-udp.txt"     # 期望仅新容器 gamelink-server UDP 0.0.0.0:8443
sudo ss -lunpt | grep -E 'gamelink-server.*:(8443|443)' || true                               # 期望无输出（无 TCP 监听）
# 5) 原配置/证书/私钥未被 init 重写（同哈希；state.json 可能因正常启动/落盘变化，不能只凭其哈希判定丢失）
sudo sha256sum "$U_CFG" "$U_CERT" "$U_KEY" "$U_STATE" | tee "$WORK/upgrade/files-after.sha256" >/dev/null
diff -u "$WORK/upgrade/files-before.sha256" "$WORK/upgrade/files-after.sha256" || true   # server.json/cert/key 期望无差异；record whether state.json changed and why
sudo ls -laR "$UD" | sed -n '1,30p'                                                       # 属主仍 65532；私钥仍 0600
```
`state.json` 可能在启动/重连时正常更新，**不能只凭 `state.json` 哈希变化判定数据丢失**；以运行中的 v0.2.2 CLI 读取结果与 `state` 元数据（`version=2`、网络/成员/角色/邀请/隧道）为准，并在报告中解释哈希差异。`server.json`、`certs/server.crt.pem`、`certs/server.key.pem` 不应被改写（同哈希＝证书/私钥未重生成、指纹不变）。

**B4.4 升级后验证：版本/监听/原网络/成员/角色/邀请/隧道/旧邀请码仍可导入/state v2/无丢失**

用 **v0.2.2 CLI**（`$BIN/gamelink-client`，2.0.2）与旧版留下的同一数据目录 `$OU/host`、`$OU/member`（读取 v0.2.0 写下的 v2 `config.json` 与 `GLFILE2` `secrets.json`，同时验证客户端数据兼容）；所有 `invite list/show` 输出只写脱敏 JSON，不得打印 `code`：

```bash
C="$BIN/gamelink-client"; S="127.0.0.1:8443"
"$C" --data-dir "$UH" --json member list --network "$UNID" > "$OU/logs/new-member-list.json"
jq -e '.[] | select(.member_id=="'"$UMID"'") | .role == 2' "$OU/logs/new-member-list.json" >/dev/null && echo "after upgrade: member role admin preserved"
"$C" --data-dir "$UH" --json invite list --network "$UNID" > "$OU/logs/new-host-invite-list.json"
jq -e '[.[] | select(.invite_id=="'"$U_H_IID"'" and .status=="active" and .inviter_role==1)] | length == 1' "$OU/logs/new-host-invite-list.json" >/dev/null && echo "old host invite still active"
jq -e '[.[] | select(.invite_id=="'"$U_A_IID"'" and .status=="replaced" and .inviter_role==2)] | length == 1' "$OU/logs/new-host-invite-list.json" >/dev/null && echo "old admin invite A replaced history preserved"
jq -e '[.[] | select(.invite_id=="'"$U_B_IID"'" and .status=="active" and .inviter_role==2)] | length == 1' "$OU/logs/new-host-invite-list.json" >/dev/null && echo "old admin invite B still active"
"$C" --data-dir "$UM" --json invite list --network "$UNID" > "$OU/logs/new-admin-invite-list.json"
jq -e 'length == 2' "$OU/logs/new-admin-invite-list.json" >/dev/null && echo "after upgrade: admin sees own 2 records (LN-002 view)"
jq '[.[] | {invite_id,inviter_role,status,invalid_reason,ttl_seconds}]' "$OU/logs/new-admin-invite-list.json"
for f in "$OU/logs/new-host-invite-list.json" "$OU/logs/new-admin-invite-list.json"; do echo "secret-field hits in $(basename "$f") = $(grep -Eic 'key_hash|"code"|"key"' "$f" || true)"; done   # 期望全 0
"$C" --data-dir "$UH" --json tunnel list --network "$UNID" > "$OU/logs/new-tunnel-list.json"
jq -e '.[] | select(.name=="UpgradeTCP" and .protocol=="tcp" and .external_port==39021)' "$OU/logs/new-tunnel-list.json" >/dev/null && echo "old tunnel preserved after upgrade"
N_STATE=$(sudo find "$UD" -maxdepth 3 -name state.json | head -n1)
sudo jq '{version, networks:(.networks|length), members:[.networks[].members[]|{role}], invites:[.networks[].invites[]|{status,inviter_role,has_hash:(.key_hash!=null)}]}' "$N_STATE" > "$WORK/upgrade/state-after-meta.json"
echo '--- before ---'; cat "$WORK/upgrade/state-before-meta.json"; echo '--- after ---'; cat "$WORK/upgrade/state-after-meta.json"
jq -e '.version==2 and .networks>=1' "$WORK/upgrade/state-after-meta.json" >/dev/null && echo "state v2 with network preserved"
sudo grep -E 'GLI2-|glhost_|PRIVATE KEY|"code"' "$N_STATE" >/dev/null 2>&1; echo "new plaintext-in-state grep exit=$?"   # 期望非 0
```
（`member list --json` 输出成员数组，字段含 `member_id`/`role`；`invite list --json` 为顶层数组；`tunnel list --json` 为隧道数组；若实际字段名不同请记录并做等价断言。）

**旧邀请码仍可导入（用与已绑定成员不同的合成指纹，避免同主机 `FINGERPRINT_IN_USE`）**：使用旧房主仍在有效期内的邀请码 `$U_H_CODE`（v0.2.0 生成、升级后 `invite list` 仍为 `active`），在全新数据目录 `$WORK/upgrade/cli/guest022` 上用 **v0.2.2 CLI** 执行一次性 `import`。Linux 合成指纹 = 平台 + 主机名，必须让新进程位于不同主机名（三选一，记录实际方法；同机可优先试方法 2，其次本阶段已有 Docker 的方法 1，或第二台测试机的方法 3）：
1. 一次性 Docker 容器 `--hostname`（本阶段已有 Docker；挂载静态 CLI 运行）：`docker run --rm --network host --hostname gl-upgrade-guest022 --user 0:0 -v "$BIN/gamelink-client:/cli:ro" -v "$WORK/upgrade/cli/guest022:/data" gcr.io/distroless/static-debian12:nonroot /cli --data-dir /data --json import "$U_H_CODE" > "$OU/logs/new-guest-import.json"`（数据目录先在宿主建好；因 `--user 0:0`，生成的宿主文件归 root，必要时 `sudo chown -R "$(id -u):$(id -g)" "$WORK/upgrade/cli/guest022"`；若本地无 distroless 镜像，可换任意能运行静态 CLI 的临时镜像并记录）。
2. `sudo unshare -u sh -c 'hostname gl-upgrade-guest022; exec "$1" --data-dir "$2" --json import "$3"' sh "$C" "$WORK/upgrade/cli/guest022" "$U_H_CODE" > "$OU/logs/new-guest-import.json"`（仅改变命名空间内主机名；若 sudo 生成 root 属主文件，导入后 `sudo chown -R "$(id -u):$(id -g)" "$WORK/upgrade/cli/guest022"` 以便后续命令；若无权限/不支持 UTS 命名空间则换方法 1 或 3）。
3. 第二台测试机（指纹自然不同）用同一 v0.2.2 CLI 与全新数据目录导入 `$U_H_CODE`，把脱敏结果拷回 `$OU/logs/new-guest-import.json`。

```bash
mkdir -p "$WORK/upgrade/cli/guest022"
# ……按上面任一方法运行 import，输出到 $OU/logs/new-guest-import.json（邀请码只在内存/参数中，不写日志）
jq '{role,my_role,my_member_id,state,connected,host_online}' "$OU/logs/new-guest-import.json"   # 期望 my_role=4（访客），新 member_id 非空
NEW_GUEST_MID=$(jq -r .my_member_id "$OU/logs/new-guest-import.json")
"$C" --data-dir "$UH" --json member list --network "$UNID" > "$OU/logs/new-member-list-after-guest.json"
jq -e '[.[] | select(.member_id=="'"$NEW_GUEST_MID"'")] | length == 1' "$OU/logs/new-member-list-after-guest.json" >/dev/null && echo "old invite code imported as new guest after upgrade"
```
期望：**导入成功**为访客（`my_role=4`），且房主 `member list` 能看到新成员；旧成员 `$UMID` 仍为管理员。若导入返回 `INVITE_INVALID`/`INVITE_EXPIRED` → 升级兼容缺陷（P0）；若返回 `FINGERPRINT_IN_USE` 说明仍用了同一合成指纹（方法无效），应改用不同主机名方法重测，**不能把该错误写成成功**；若三种方法均不可用，该子项记 `BLOCKED` 并说明（不得默认通过）。

**B4 清理**：`docker rm -f gamelink-upgrade-v022`；`docker rmi gamelink-server:0.2.0-old gamelink-server:0.2.2-new`（可选，仅自己创建的标签）；删除 `$WORK/upgrade`（含旧数据备份与旧凭据）、`$SECRETS/upgrade/docker` 与兼容输入解压副本（保留脱敏日志/元数据）；确认无残留容器监听 8443。**B4 判据**：旧镜像确由 v0.2.0 兼容输入构建且版本 `0.2.0`；旧数据确在 v0.2.0 上生成；升级前后未重新 `init`、未删数据目录；v0.2.2 版本/健康/加固/仅 UDP 8443 正确；原网络/成员 admin 角色/邀请历史/隧道全部保留；旧邀请码用独立指纹成功导入为访客；state `version=2` 且网络/成员/邀请元数据一致、无明文泄漏；无数据丢失。任一不满足按 P0/相应级别记录；仅当兼容输入缺失/校验失败或 Docker 环境不可用才记 `BLOCKED`/`NOT RUN`。

---

## 5. 阶段 C：systemd 原生 443/udp 实机抽检（P0；无 systemd/权限则如实 `NOT RUN`/`BLOCKED`）

> 在一次性带 systemd 的 Linux 测试机/VM 上执行；**不要在生产主机上做**。若与 B 同机，先 `docker compose down`。所有 `init` 输出只写 `$SECRETS/systemd/`（700；`sudo` 重定向时先建好受保护目录并确认属主，避免 root shell 把明文写进普通日志）。

### C1. 构建/安装 0.2.2、初始化与权限收尾（P0）

```bash
cd "$ROOT"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.2" -o "$BIN/gamelink-server-linux" ./cmd/gamelink-server
sudo install -m 0755 "$BIN/gamelink-server-linux" /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version 2>&1 | tee "$WORK/run/logs/systemd-version.txt"     # 期望精确 gamelink-server 0.2.2 (protocol v2)
sudo useradd --system --home-dir /var/lib/gamelink --shell /usr/sbin/nologin gamelink 2>/dev/null || true
sudo install -d -o gamelink -g gamelink -m 0700 /var/lib/gamelink
sudo install -d -o root -g gamelink -m 0750 /etc/gamelink /etc/gamelink/certs
mkdir -p "$SECRETS/systemd"; chmod 700 "$SECRETS/systemd"
# 一次性测试机若 /etc/gamelink 已有旧测试配置/状态，先备份移走以免 init/启动冲突（不要对生产主机执行）。全新初始化：
sudo /usr/local/bin/gamelink-server init \
  --config /etc/gamelink/server.json --cert /etc/gamelink/certs/server.crt.pem --key /etc/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay" \
  > "$SECRETS/systemd/init.out" 2> "$WORK/run/logs/systemd-init.err"
sudo chown root:root "$SECRETS/systemd/init.out"; sudo chmod 600 "$SECRETS/systemd/init.out"   # 仅 root 可读；报告不引用其原文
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
sudo journalctl -u gamelink-server -n 80 --no-pager 2>&1 | tee "$WORK/run/logs/systemd-journal.txt"   # 应含版本 0.2.2/监听 0.0.0.0:443；不含密钥/明文载荷/PRIVATE KEY
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/systemd-journal.txt" || true)"; done    # 期望 0
sudo ss -lunp | grep -F ':443' | tee "$WORK/run/logs/systemd-ss-udp.txt"    # 期望仅 gamelink-server UDP 0.0.0.0:443
sudo ss -lunpt | grep -E 'gamelink-server.*:443' || true                    # 不应有 TCP 443 监听
systemctl show gamelink-server -p User -p Group -p AmbientCapabilities -p CapabilityBoundingSet -p NoNewPrivileges -p ProtectSystem -p StateDirectory -p ReadWritePaths --no-pager | tee "$WORK/run/logs/systemd-show.txt"
# 期望 User/Group=gamelink、AmbientCapabilities/CapabilityBoundingSet 仅 CAP_NET_BIND_SERVICE、NoNewPrivileges=yes、ProtectSystem=strict、StateDirectory=gamelink、ReadWritePaths=/var/lib/gamelink
```

若 active 失败：保留 `systemctl status --no-pager -l`、`journalctl -u gamelink-server -n 100 --no-pager` 与 `ss` 输出；常见原因：443 被占用、单元路径/权限不符、init 漏 `--listen 0.0.0.0:443`。按环境/产品/模板原因区分并如实记录。**不要**改单元为 root/CAP 放宽来通过。

### C3. systemd 版真实 CLI 冒烟：握手/建房/角色/邀请 + 重启持久化（P0）

在宿主机用 `$BIN/gamelink-client`（2.0.2）；`S=127.0.0.1:443`；数据目录 `$WORK/run/systemd/{host,member}`；凭据输出只进 `$SECRETS/systemd/`。最低集：

```bash
S="127.0.0.1:443"; C="$BIN/gamelink-client"; SH="$WORK/run/systemd/host"; SM="$WORK/run/systemd/member"
mkdir -p "$WORK/run/systemd/logs" "$SECRETS/systemd"; chmod 700 "$SECRETS/systemd"
"$C" --data-dir "$SH" host add --server "$S" --host-key "$HOST_KEY" >/dev/null
"$C" --data-dir "$SH" --json host trust --server "$S" --fingerprint "$FP" --yes > "$WORK/run/systemd/trust.json"     # confirmed=true
"$C" --data-dir "$SH" --json host create --server "$S" --name "Systemd Smoke 022" > "$WORK/run/systemd/host-create.json"
SNID=$(jq -r .network_id "$WORK/run/systemd/host-create.json"); test "${#SNID}" -eq 32 && echo "systemd NID captured"
( umask 077; "$C" --data-dir "$SH" --json invite new --network "$SNID" --ttl 1d > "$SECRETS/systemd/h-inv.json" )
SH_CODE=$(jq -r .code "$SECRETS/systemd/h-inv.json")
"$C" --data-dir "$SM" --json import "$SH_CODE" > "$SECRETS/systemd/member-import.json"
SMID=$(jq -r .my_member_id "$SECRETS/systemd/member-import.json"); jq -e '.my_role == 4' "$SECRETS/systemd/member-import.json" >/dev/null && echo "systemd guest joined"
"$C" --data-dir "$SH" --json member role --network "$SNID" --member "$SMID" --role admin > "$WORK/run/systemd/promote-admin.json"
( umask 077; "$C" --data-dir "$SM" --json invite new --network "$SNID" --ttl 7d > "$SECRETS/systemd/m-inv-a.json" )
SA_IID=$(jq -r .invite_id "$SECRETS/systemd/m-inv-a.json")
( umask 077; "$C" --data-dir "$SM" --json invite new --network "$SNID" --ttl 1d > "$SECRETS/systemd/m-inv-b.json" )
SB_IID=$(jq -r .invite_id "$SECRETS/systemd/m-inv-b.json")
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

记录每个退出码/断言；若 `systemctl restart` 后不健康/状态丢失/角色未持久/邀请历史缺失 → P0；若状态/日志出现明文密钥/邀请码 → 高优先级安全缺陷。C1–C3 的可选/条件升级抽检自本版起改为**必测项 C-upgrade（见 §C4）**：C1–C3 结束时（一次性机）先 `sudo systemctl disable --now gamelink-server`，删除测试单元并 `daemon-reload`；确认/清理 `/etc/gamelink`、`/var/lib/gamelink` 与 `$SECRETS/systemd`、`$WORK/run/systemd` 的 C1–C3 临时数据后再开始 C-upgrade（C-upgrade 会用同一 systemd 单元但全新的 v0.2.0 数据）。

### C4（C-upgrade）. 必测补测项：systemd 原生 v0.2.0→v0.2.2 保数据升级（使用同一 v0.2.0 兼容输入）

> **目标**：在一次性 systemd 测试机上用随附兼容输入真实构建 v0.2.0 旧二进制，全新 `init` 并创建旧数据（网络/成员/管理员角色/邀请/隧道），保留 `/etc/gamelink`（`server.json`、`certs/server.crt.pem`、`certs/server.key.pem`）与 `/var/lib/gamelink/state.json`，**仅替换 `/usr/local/bin/gamelink-server` 为 v0.2.2** 后 `systemctl start`（不重新 `init`、不删除状态），验证与 B4 同型的版本/监听/数据/旧邀请码导入/state v2/无丢失。**C-upgrade 是必测项**；无 systemd/无权限/无一次性主机/兼容输入缺失或校验失败 → `NOT RUN`/`BLOCKED` 并写明原因，整体不得写成完整 PASS。**不得对已有生产数据的主机执行**；若 C1–C3 已在同机生成 v0.2.2 测试数据，先按上述清理（仅一次性机）再开始 C-upgrade。

**C4.1 从兼容输入构建 v0.2.0 旧服务端/旧 CLI（只读 `$OLDROOT`）**

```bash
BIN="$WORK/bin"; mkdir -p "$BIN" "$WORK/upgrade/systemd" "$WORK/run/logs"; chmod 700 "$WORK/upgrade/systemd"
( cd "$OLDROOT" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$BIN/gamelink-server-0.2.0" ./cmd/gamelink-server )
( cd "$OLDROOT" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$BIN/gamelink-client-0.2.0" ./cmd/gamelink-client )
"$BIN/gamelink-server-0.2.0" version 2>&1 | tee "$WORK/run/logs/systemd-old-version.txt"    # 期望 gamelink-server 0.2.0 (protocol v2)
"$BIN/gamelink-client-0.2.0" --version 2>&1 | tee "$WORK/run/logs/systemd-old-client-version.txt"   # 期望 gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)
```
若旧二进制版本不符 → 停止并记录兼容输入交付问题；缺 Go/编译环境 → BLOCKED。

**C4.2 在 v0.2.0 上全新初始化、启动并创建旧数据（一次性测试机）**

确认 `/etc/gamelink`、`/var/lib/gamelink` 无生产/需保留数据；凭据只写 `$SECRETS/systemd-upgrade/`（700）；`init` stdout 用 `sudo` 重定向后 `chown root:root` 0600，报告不引用其原文。

```bash
mkdir -p "$SECRETS/systemd-upgrade"; chmod 700 "$SECRETS/systemd-upgrade"
sudo systemctl disable --now gamelink-server 2>/dev/null || true
sudo rm -rf /etc/gamelink /var/lib/gamelink      # 仅一次性测试机！先确认无生产/需保留数据
sudo useradd --system --home-dir /var/lib/gamelink --shell /usr/sbin/nologin gamelink 2>/dev/null || true
sudo install -d -o gamelink -g gamelink -m 0700 /var/lib/gamelink
sudo install -d -o root -g gamelink -m 0750 /etc/gamelink /etc/gamelink/certs
sudo install -m 0755 "$BIN/gamelink-server-0.2.0" /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version    # 期望 gamelink-server 0.2.0 (protocol v2)
sudo /usr/local/bin/gamelink-server init \
  --config /etc/gamelink/server.json --cert /etc/gamelink/certs/server.crt.pem --key /etc/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay" \
  > "$SECRETS/systemd-upgrade/old-init.out" 2> "$WORK/run/logs/systemd-upgrade-old-init.err"
sudo chown root:root "$SECRETS/systemd-upgrade/old-init.out"; sudo chmod 600 "$SECRETS/systemd-upgrade/old-init.out"
sudo chown gamelink:gamelink /etc/gamelink/certs/server.key.pem && sudo chmod 0600 /etc/gamelink/certs/server.key.pem
sudo chown root:gamelink /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem && sudo chmod 0640 /etc/gamelink/server.json && sudo chmod 0644 /etc/gamelink/certs/server.crt.pem
sudo grep -nE '"version"|"listen"|"state_file"' /etc/gamelink/server.json   # 期望 version=2, listen=0.0.0.0:443
OLD_HOST_KEY=$(sudo grep -oE 'glhost_[a-z0-9]+' "$SECRETS/systemd-upgrade/old-init.out" | head -n1)
OLD_FP=$(sudo grep -oE '[0-9a-f]{64}' "$SECRETS/systemd-upgrade/old-init.out" | head -n1)
sudo test "${#OLD_HOST_KEY}" -ge 59 && sudo test "${#OLD_FP}" -eq 64 && echo "old systemd init secrets captured (not printed)"
sudo install -m 0644 "$ROOT/deploy/gamelink-server.service" /etc/systemd/system/gamelink-server.service
sudo systemctl daemon-reload && sudo systemctl enable --now gamelink-server; sleep 3
systemctl is-active gamelink-server      # 期望 active
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json; echo "old health exit=$?"   # 期望 0
sudo ss -lunp | grep -F ':443' | tee "$WORK/run/logs/systemd-upgrade-old-ss-udp.txt"   # 期望仅旧 gamelink-server UDP 0.0.0.0:443
sudo sha256sum /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem /etc/gamelink/certs/server.key.pem | tee "$WORK/upgrade/systemd-files-before.sha256" >/dev/null
```
（`OLD_HOST_KEY`/`OLD_FP` 在同一 shell 会话中捕获；若改用受保护文件保存，测试后删除。）

用旧 CLI（2.0.0）创建旧数据（与 B4.2 同型；`S=127.0.0.1:443`，数据目录 `$WORK/upgrade/cli-sd/{host,member}`，凭据 `$SECRETS/systemd-upgrade/`，网络名 `Upgrade 020 Systemd`，隧道名 `UpgradeTCP-SD`、外端口示例 39022）：

```bash
CO="$BIN/gamelink-client-0.2.0"; OU="$WORK/upgrade/cli-sd"; SH="$OU/host"; SM="$OU/member"; S="127.0.0.1:443"
mkdir -p "$OU/logs" "$SECRETS/systemd-upgrade"; chmod 700 "$OU" "$SECRETS/systemd-upgrade"
"$CO" --data-dir "$SH" host add --server "$S" --host-key "$OLD_HOST_KEY" >/dev/null
"$CO" --data-dir "$SH" --json host trust --server "$S" --fingerprint "$OLD_FP" --yes > "$OU/logs/old-trust.json"
jq -e '.confirmed == true' "$OU/logs/old-trust.json" >/dev/null && echo "old systemd TOFU confirmed"
"$CO" --data-dir "$SH" --json host create --server "$S" --name "Upgrade 020 Systemd" > "$OU/logs/old-host-create.json"
SNID=$(jq -r .network_id "$OU/logs/old-host-create.json"); test "${#SNID}" -eq 32 && echo "old systemd NID captured"
( umask 077; "$CO" --data-dir "$SH" --json invite new --network "$SNID" --ttl 7d > "$SECRETS/systemd-upgrade/old-h-inv.json" )
S_H_CODE=$(jq -r .code "$SECRETS/systemd-upgrade/old-h-inv.json"); S_H_IID=$(jq -r .invite_id "$SECRETS/systemd-upgrade/old-h-inv.json")
"$CO" --data-dir "$SM" --json import "$S_H_CODE" > "$SECRETS/systemd-upgrade/old-member-import.json"
SMID=$(jq -r .my_member_id "$SECRETS/systemd-upgrade/old-member-import.json"); test "${#SMID}" -gt 0 && echo "old systemd MID captured"
jq -e '.my_role == 4' "$SECRETS/systemd-upgrade/old-member-import.json" >/dev/null && echo "old systemd guest joined"
"$CO" --data-dir "$SH" --json member role --network "$SNID" --member "$SMID" --role admin > "$OU/logs/old-promote-admin.json"
jq -e '.snapshot.members[] | select(.member_id=="'"$SMID"'") | .role == 2' "$OU/logs/old-promote-admin.json" >/dev/null && echo "old systemd member promoted admin"
( umask 077; "$CO" --data-dir "$SM" --json invite new --network "$SNID" --ttl 7d > "$SECRETS/systemd-upgrade/old-m-inv-a.json" ); S_A_IID=$(jq -r .invite_id "$SECRETS/systemd-upgrade/old-m-inv-a.json")
( umask 077; "$CO" --data-dir "$SM" --json invite new --network "$SNID" --ttl 1d > "$SECRETS/systemd-upgrade/old-m-inv-b.json" ); S_B_IID=$(jq -r .invite_id "$SECRETS/systemd-upgrade/old-m-inv-b.json")
"$CO" --data-dir "$SH" --json tunnel create --network "$SNID" --name "UpgradeTCP-SD" --protocol tcp --local-port 39022 --external-port 39022 > "$OU/logs/old-tunnel-create.json"
jq -e '.snapshot.tunnels[] | select(.name=="UpgradeTCP-SD" and .protocol=="tcp" and .external_port==39022)' "$OU/logs/old-tunnel-create.json" >/dev/null && echo "old systemd tunnel created"
"$CO" --data-dir "$SH" --json tunnel list --network "$SNID" > "$OU/logs/old-tunnel-list.json"
jq -e '.[] | select(.name=="UpgradeTCP-SD" and .protocol=="tcp" and .external_port==39022)' "$OU/logs/old-tunnel-list.json" >/dev/null && echo "old systemd tunnel persisted in v0.2.0"
sudo jq '{version, networks:(.networks|length), members:[.networks[].members[]|{role}], invites:[.networks[].invites[]|{status,inviter_role,has_hash:(.key_hash!=null)}]}' /var/lib/gamelink/state.json > "$WORK/upgrade/systemd-state-before-meta.json"
sudo stat -c '%U:%G %a %s %n' /var/lib/gamelink/state.json /etc/gamelink/server.json /etc/gamelink/certs/server.key.pem | tee "$OU/logs/old-stat.txt"   # 期望 gamelink:gamelink 600；root:gamelink 640/600 等
sudo grep -E 'GLI2-|glhost_|PRIVATE KEY|"code"' /var/lib/gamelink/state.json >/dev/null 2>&1; echo "old systemd plaintext-in-state grep exit=$?"   # 期望非 0
```

**C4.3 保留配置/证书/私钥/state，仅替换为 v0.2.2 二进制启动（不重新 init）**

```bash
# 正常停止旧服务（SIGTERM）；不删除 /etc/gamelink、/var/lib/gamelink/state.json，不执行 init
sudo systemctl stop gamelink-server; systemctl is-active gamelink-server || true
# 从 v0.2.2 主源码 $ROOT 构建新二进制（-X main.version=0.2.2；默认也为 0.2.2）
( cd "$ROOT" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.2" -o "$BIN/gamelink-server-0.2.2-sd" ./cmd/gamelink-server )
"$BIN/gamelink-server-0.2.2-sd" version   # 期望 gamelink-server 0.2.2 (protocol v2)
sudo install -m 0755 "$BIN/gamelink-server-0.2.2-sd" /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version    # 期望 gamelink-server 0.2.2 (protocol v2)
sudo systemctl start gamelink-server; sleep 3
systemctl is-active gamelink-server       # 期望 active
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json; echo "new health exit=$?"   # 期望 0
sudo journalctl -u gamelink-server -n 80 --no-pager 2>&1 | tee "$WORK/run/logs/systemd-upgrade-journal.txt"   # 应显示 0.2.2；不含密钥/GLI2-/PRIVATE KEY
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/systemd-upgrade-journal.txt" || true)"; done   # 期望 0
sudo ss -lunp | grep -E ':443|gamelink-server' | tee "$WORK/run/logs/systemd-upgrade-ss-udp.txt"    # 期望仅新 gamelink-server UDP 0.0.0.0:443
sudo ss -lunpt | grep -E 'gamelink-server.*:(443|8443)' || true                                    # 期望无输出（无 TCP 监听）
systemctl show gamelink-server -p User -p Group -p AmbientCapabilities -p CapabilityBoundingSet -p NoNewPrivileges -p ProtectSystem -p StateDirectory -p ReadWritePaths --no-pager | tee "$WORK/run/logs/systemd-upgrade-show.txt"
# 配置/证书/私钥未被改写（同哈希＝指纹不变）；state.json 可能正常更新，以内容元数据为准
sudo sha256sum /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem /etc/gamelink/certs/server.key.pem | tee "$WORK/upgrade/systemd-files-after.sha256" >/dev/null
diff -u "$WORK/upgrade/systemd-files-before.sha256" "$WORK/upgrade/systemd-files-after.sha256" || true   # 期望无差异
```

**C4.4 升级后验证（使用 v0.2.2 CLI 2.0.2 与旧数据目录 `$SH`/`$SM`）**

```bash
C="$BIN/gamelink-client"; S="127.0.0.1:443"
"$C" --data-dir "$SH" --json member list --network "$SNID" > "$OU/logs/new-member-list.json"
jq -e '.[] | select(.member_id=="'"$SMID"'") | .role == 2' "$OU/logs/new-member-list.json" >/dev/null && echo "after upgrade: systemd member role admin preserved"
"$C" --data-dir "$SH" --json invite list --network "$SNID" > "$OU/logs/new-host-invite-list.json"
jq -e '[.[] | select(.invite_id=="'"$S_H_IID"'" and .status=="active" and .inviter_role==1)] | length == 1' "$OU/logs/new-host-invite-list.json" >/dev/null && echo "old systemd host invite still active"
jq -e '[.[] | select(.invite_id=="'"$S_A_IID"'" and .status=="replaced" and .inviter_role==2)] | length == 1' "$OU/logs/new-host-invite-list.json" >/dev/null && echo "old systemd admin invite A replaced history preserved"
jq -e '[.[] | select(.invite_id=="'"$S_B_IID"'" and .status=="active" and .inviter_role==2)] | length == 1' "$OU/logs/new-host-invite-list.json" >/dev/null && echo "old systemd admin invite B still active"
"$C" --data-dir "$SM" --json invite list --network "$SNID" > "$OU/logs/new-admin-invite-list.json"
jq -e 'length == 2' "$OU/logs/new-admin-invite-list.json" >/dev/null && echo "after upgrade: admin sees own 2 records"
for f in "$OU/logs/new-host-invite-list.json" "$OU/logs/new-admin-invite-list.json"; do echo "secret-field hits in $(basename "$f") = $(grep -Eic 'key_hash|"code"|"key"' "$f" || true)"; done   # 期望全 0
"$C" --data-dir "$SH" --json tunnel list --network "$SNID" > "$OU/logs/new-tunnel-list.json"
jq -e '.[] | select(.name=="UpgradeTCP-SD" and .protocol=="tcp" and .external_port==39022)' "$OU/logs/new-tunnel-list.json" >/dev/null && echo "old systemd tunnel preserved after upgrade"
sudo jq '{version, networks:(.networks|length), members:[.networks[].members[]|{role}], invites:[.networks[].invites[]|{status,inviter_role,has_hash:(.key_hash!=null)}]}' /var/lib/gamelink/state.json > "$WORK/upgrade/systemd-state-after-meta.json"
echo '--- before ---'; cat "$WORK/upgrade/systemd-state-before-meta.json"; echo '--- after ---'; cat "$WORK/upgrade/systemd-state-after-meta.json"
jq -e '.version==2 and .networks>=1' "$WORK/upgrade/systemd-state-after-meta.json" >/dev/null && echo "state v2 with network preserved"
sudo grep -E 'GLI2-|glhost_|PRIVATE KEY|"code"' /var/lib/gamelink/state.json >/dev/null 2>&1; echo "new plaintext-in-state grep exit=$?"   # 期望非 0
sudo stat -c '%U:%G %a %s %n' /var/lib/gamelink/state.json /etc/gamelink/certs/server.key.pem | tee "$OU/logs/new-stat.txt"
```

**旧邀请码仍可导入**：与 B4.4 同法，使用旧房主仍 active 的 `$S_H_CODE` 在全新数据目录 `$WORK/upgrade/cli-sd/guest022` 用 v0.2.2 CLI 导入。systemd 主机未必有 Docker，优先 `sudo unshare -u` 方法（仅改变命名空间内主机名；注意 root 属主文件归属），或用第二台测试机；本机若已有 Docker 也可临时用容器 `--hostname` 方法。期望 `my_role=4`（访客）且房主 `member list` 能看到新成员；返回 `FINGERPRINT_IN_USE` 说明指纹未变（方法无效，重测），返回 `INVITE_INVALID`/`INVITE_EXPIRED` 为 P0 兼容缺陷；全部不同指纹方法不可用则子项 `BLOCKED`。

```bash
GSD="$WORK/upgrade/cli-sd/guest022"; mkdir -p "$GSD"
# 方法示例（sudo unshare -u 可用时；否则改用第二台测试机，或本机 Docker 的 --hostname 方法）：
# sudo unshare -u sh -c 'hostname gl-upgrade-guest022; exec "$1" --data-dir "$2" --json import "$3"' sh "$C" "$GSD" "$S_H_CODE" > "$OU/logs/new-guest-import.json"
# sudo chown -R "$(id -u):$(id -g)" "$GSD"     # 若以 root 生成数据文件，交还当前用户
jq '{role,my_role,my_member_id,state,connected,host_online}' "$OU/logs/new-guest-import.json"   # 期望 my_role=4
NEW_GUEST_MID=$(jq -r .my_member_id "$OU/logs/new-guest-import.json")
"$C" --data-dir "$SH" --json member list --network "$SNID" > "$OU/logs/new-member-list-after-guest.json"
jq -e '[.[] | select(.member_id=="'"$NEW_GUEST_MID"'")] | length == 1' "$OU/logs/new-member-list-after-guest.json" >/dev/null && echo "old systemd invite code imported as new guest after upgrade"
```

**C-upgrade 清理（一次性机）**：`sudo systemctl disable --now gamelink-server`；删除测试单元（`/etc/systemd/system/gamelink-server.service`，`daemon-reload`）与 `/etc/gamelink`、`/var/lib/gamelink`（仅确认一次性/无需保留后）；删除 `$SECRETS/systemd-upgrade`、`$OU`、`$WORK/upgrade/systemd*`、`$WORK/upgrade/cli-sd` 临时凭据/数据（保留脱敏日志/元数据）。**C-upgrade 判据**：同 B4——旧二进制确由 v0.2.0 兼容输入构建且版本 `0.2.0`；旧数据确在 v0.2.0 上生成；升级未重新 `init`、未删配置/证书/私钥/state；v0.2.2 版本/active/health/仅 UDP 443/加固属性正确；原网络/成员 admin/邀请历史/隧道保留；旧邀请码用独立指纹成功导入为访客；state v2 且无明文/无数据丢失。任何失败按 P0（产品/升级兼容）或相应环境类别记录；无 systemd/无权限/兼容输入缺失才记 BLOCKED/NOT RUN。

---

## 6. 条件阶段 D：外部可达性与防火墙

- 具备公网 UDP 端口与**第二台位于外网的主机**且可控制测试机防火墙/云安全组时：对 Docker 默认 8443/udp（或 systemd 443/udp）从第二台主机验证 UDP 可达（如发送 QUIC 初始包观察响应，或用 `gamelink-client --data-dir <临时空目录> preview/host trust` 经公网地址探测证书指纹并核对；不发送真实凭据）；确认其它端口（含 TCP 443/8443 及无关 UDP）不可达；确认仅放行该 UDP 端口与受限 SSH；确认 `ss -lunp` 只见预期进程。记录地址仅用 `<PUBLIC_IP>:8443` 占位。
- 无第二台外网主机/无法控制云安全组：`NOT RUN（条件不具备）`。回环/本机健康检查/外网端口扫描猜测不等于公网可达，不得推断通过。

---

## 7. 条件阶段 W：Windows 人工复核清单（v0.2.2 候选 exe）

> 若测试方同时可访问可交互 Windows 10 2004+/11 桌面 + WebView2 Runtime：用**隔离数据目录**（如 `$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-retest-v022'`）与随附/候选 `GameLink.exe` 逐项复核并记录 PASS/FAIL；无 Windows 桌面则报告中列 `NOT RUN（无 Windows 桌面，v0.2.2 exe 未启动）`，不得以 Linux/前端/Go 测试替代。**先核对 exe 实际 SHA-256/SHA256SUMS 与 PE 版本 0.2.2（固定 0.2.2.0）；不要绕过 SmartScreen 或使用来源不明 exe。** 候选 SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`（15,794,176 字节，约 15.06 MB），最终以随附 `SHA256SUMS` 为准；旧 v0.2.1 `e2ba25a3…7434` 字节数相同但哈希不同，仅历史。

1. **启动与版本**：exe 启动出现 WebView2 主窗口，无网络时真实空态、侧栏就绪；通知区出现 Game Link 图标；「关于」显示桌面 `0.2.2` / `gamelink/2`。若 SmartScreen 提示，不绕过；记录提示现象并停止该项或由维护者签名后另测。
2. **托盘基本交互**：左键单击/双击恢复/显示主窗口；右键菜单「显示主窗口 / 开启所有隧道 或 关闭所有隧道（无自有可操作隧道时置灰）/ 退出 Game Link」；真实联机中验证动态文案与「部分跳过/失败」摘要，确认锁/配额/访客保留不被绕过。
3. **关闭询问三态与记住选择**：「每次询问」点 X 弹询问框，默认焦点「最小化到托盘」；Esc 或点「最小化到托盘」隐藏，进程/连接/隧道继续；再次点 X 仍弹；勾选「不再询问，记住我的选择」+「最小化到托盘」→偏好变为最小化到托盘并重启后生效；或勾选 +「关闭客户端」→进程退出、托盘图标消失、偏好变为直接退出、重启后点 X 直接退出不弹窗。分别设「最小化到托盘」「直接退出」后验证；托盘「退出 Game Link」始终直退不二次确认。
4. **自动连接/重启恢复**：退出后同目录重启，服务器/固定指纹/建房密钥/网络档案恢复（启用且非终态网络在 autoConnect 开启时自动上线；终态不自动连）；任务栏最小化按钮是普通最小化，与托盘隐藏不同；偏好为每次询问/最小化到托盘时执行 Windows 关机或注销 → 应用直接退出、不弹询问框、不阻止关机。
5. **真实联机 + LN-002 沿用重点**：用 v0.2.2 服务端（Linux 或本地）→ 添加服务器/TOFU 核对/建网/添加隧道/生成 `GLI2` → 第二台设备（不同硬件/VM）导入为访客 → 房主/管理员设角色、管理员锁定/房主升级锁定/解锁、玩家配额与访客保留、托盘批量切换、移出终态/新码被拒、房主删除网络终态 `NETWORK_DELETED`、房主离线成员隧道可用等界面/日志核对（完整语义见历史 v0.2.0 阶段 W 与 README）。**v0.2.2 沿用必做**：管理员（或玩家）生成并替换多张邀请码，确认自己的邀请记录含 `replaced` 与 `active`；**真实退出客户端并用同一数据目录重启**后，首屏「邀请码」记录立即完整（无须手动刷新/等待），管理员看到当前玩家/访客的可见记录且不含房主/同级管理员，玩家仅自己历史；角色降为玩家后旧码变为 `invalid/role_changed` 且旧码明文清除，玩家可生成 600 秒码；界面「关于」`0.2.2`。核对 UI 提示、toast、日志与上述语义一致，记录任何不一致（文案、状态标签、误禁用/误允许）。LN-R021-01 为测试侧修复，不要求做人工专项。
6. **真实硬件指纹（可选）**：若可重置测试机，记录加入后 `config.json` 只有指纹哈希（不含原始分量）；改变硬件/重装后启动 → `FINGERPRINT_CHANGED` 终态、旧身份作废、不自动重连；新码可重新加入为访客；旧记录由房主移出后旧指纹拉黑。无法实际改硬件则注明“真实硬件变化未实跑，仅依赖 `tests/` 合成注入证据”。
7. **升级保留（可选人工抽检）**：若本机已有 v0.2.1 或 v0.2.0 的旧数据目录，替换为 v0.2.2 exe 后同目录启动，核对服务器/固定指纹/建房密钥/网络档案/邀请历史/隧道恢复，无需重新导入。该项不能替代 Linux B4/C-upgrade 的实机升级验证。
8. **清理**：退出测试客户端/服务端，删除隔离数据目录与临时邀请码；测试凭据均一次性。

---

## 8. 判定规则、缺陷记录与报告格式

### 8.1 必过项（P0）与结论

- **A1/A2**：Linux 上构建/版本精确 `0.2.2`/`2.0.2`、`gofmt`/`vet` 干净；无 `.git` v0.2.2 归档副本 `go test -count=1 ./...` exit 0；`tests/ -count=1 -v` 36 顶层全过且 LN-001 `GLFILE2` 运行分支实际 PASS、LN-002 两项实际 PASS、`TestQA04_ClientHostOfflineRestartAndDelete` 实际 PASS；`tests/ -count=2 -shuffle=on` exit 0（72 PASS/0 FAIL）；`QA10` 的 `version_metadata_v022` PASS。
- **A3（最高优先，LN-R021-01 放行依据）**：`CGO_ENABLED=1 go test -race -count=1 ./...` 连续至少 3 轮（建议 5 轮）**每轮** exit 0、0 `DATA RACE`/`WARNING`、0 FAIL；`client -race -run '^TestServerRestartAndClientRestartRecovery$' -count=20`（或更高）全部 PASS、0 `DATA RACE`；同类测试 `-race`（如执行）全过；root 与普通用户下 Unix 属主测试实际 PASS。缺 gcc/cgo → A3 `BLOCKED`，整体不得写 PASS。
- **A4.4/A4.6**：管理员 5/5 一次性 `invite list` 立即 2 条（A replaced/replaced、B active，不含房主）；降玩家后 6/6 立即 3 条（A replaced、B invalid/role_changed、C active/player/600s，仅自己）；房主 4 条全含；`invite show` 匹配当前码；原始列表无密钥字段；无重试/额外刷新/sleep 才补齐。
- **A5**：QA04 压力 `-count=20` 与 `-count=50` 全 PASS，`-count=200` 全 PASS（确因时间/资源未跑须记 `NOT RUN` 并说明，不可虚报）；raw restart 各 10 轮 PASS（建议 6 个测试全跑）；整体 `tests` 稳定；任何 FAIL 未关闭 → 不得整体 PASS。
- **B1–B3**：镜像/运行时 `version`=`gamelink-server 0.2.2 (protocol v2)`；全新卷 `init --listen 0.0.0.0:8443`、`healthy`、`65532`/只读/host/`CapDrop=ALL`/无 `CapAdd`/`no-new-privileges`、`healthcheck` exit 0、`ss` 仅 UDP 8443；B3 握手/建房/角色/邀请冒烟、重启后角色/邀请仍持久且 `state.json` v2/0600/`65532`、无明文密钥/邀请码/载荷/原始指纹；日志无敏感且显示 0.2.2。
- **B4（v0.2.0→v0.2.2 保数据升级）**：兼容输入 `COMPAT-SHA256SUMS` 实际收到行全部 OK；旧镜像由 v0.2.0 兼容输入构建且版本 `0.2.0`；旧数据确由 v0.2.0 生成（含网络/成员 admin/邀请/隧道）；未重新 `init`、未删数据目录；v0.2.2 版本/健康/加固/仅 UDP 8443；原网络/成员/角色/邀请历史/隧道保留；**旧邀请码用不同合成指纹成功导入为访客**；state `version=2` 且元数据一致、无明文泄漏、无数据丢失。仅环境/兼容输入缺失才 `BLOCKED/NOT RUN`（整体不得完整 PASS），否则任何不满足为 P0 兼容缺陷。
- **C1–C3**：0.2.2 二进制、`init`/权限收尾、`active`、`healthcheck` exit 0、仅 UDP 443、`gamelink` 非 root + 仅 `CAP_NET_BIND_SERVICE` + `ProtectSystem=strict` 等；C3 握手/建房/角色/邀请冒烟、`systemctl restart` 后健康/角色/邀请持久、`state.json` v2/0600/`gamelink` 属主、无明文敏感；日志无敏感且显示 0.2.2。如果环境无 systemd/无法安装，C 标 `NOT RUN`/`BLOCKED` 并写明原因，整体不得写完整 PASS。
- **C-upgrade（v0.2.0→v0.2.2 保数据升级）**：与 B4 同型判据（旧二进制由 v0.2.0 兼容输入构建且版本 `0.2.0`；旧数据确由 v0.2.0 生成；未重新 `init`、保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`；v0.2.2 版本/active/health/仅 UDP 443/加固属性；原网络/成员/角色/邀请/隧道保留；旧邀请码用独立指纹导入为访客；state v2、无明文、无丢失）。无 systemd/权限/兼容输入 → `BLOCKED/NOT RUN`，整体不得写完整 PASS。
- **归档**：v0.2.2 `SHA256SUMS` 已收到文件全部 OK；v0.2.2 归档无 `.git`/无真实密钥/证书/状态/构建产物；兼容输入校验只走 `COMPAT-SHA256SUMS` 且未混入 v0.2.2 发布清单；完整性说明清楚。

### 8.2 非阻塞/条件项（如实报告）

- D 外部可达性（无条件 → `NOT RUN`）；W Windows 人工（无桌面 → `NOT RUN`）；v0.2.1→v0.2.2 实机替换抽检（无旧产物/环境 → 不做）；真实硬件指纹变化；`wails build` 重建（发布流程职责）；完整旧 v0.2 语义/多成员 CLI 实机演练（单机指纹限制；由 A2 的 `tests/` Linux 运行与桌面/Windows 集成覆盖，若额外用 UTS/多机补测则记录）。**B4 与 C-upgrade 不是条件加分项**：在有 Docker/systemd 且兼容输入可用的前提下必须执行；因环境或输入缺失而无法执行时如实记 `BLOCKED/NOT RUN`，不得默认视为通过或省略。

### 8.3 结论判定

- 全部 P0 项 PASS → **PASS（Linux 聚焦复测范围）**，注明非 P0 `NOT RUN` 与替代证据（如“多成员管理员锁由 `tests/` 在 Linux 通过，非 CLI 实机”）。任何 P0 FAIL → 整体 **FAIL**，按 §8.4 记缺陷并给最小复现。P0 因环境阻塞无法执行（无 Docker/无 systemd/无 gcc/无法 sudo/兼容输入缺失）→ 对应阶段 `BLOCKED/NOT RUN`，整体只能写“已完成 X/Y 阶段，Z 因环境未执行”，不得写成完整 PASS。**LN-R021-01 关闭判定**：仅当 A3.1 所有轮次与 A3.2 定向 `-race` 均 exit 0、0 DATA RACE、无 `TUNNEL_NOT_FOUND`/FAIL 时才可写 `LN-R021-01 closed（Linux -race 实测）`；A3 未执行或被阻塞时只能写 `LN-R021-01 待 -race 复测`，不得写已关闭或“-race 已验证”。缺陷分类：产品实现缺陷、测试代码/夹具缺陷、部署模板缺陷、升级兼容缺陷、文档与实现不一致、测试环境问题（给依据）。

### 8.4 缺陷条目（每个 FAIL/异常一条；新缺陷不要复用已关闭的 LN-001/002/003；若 `-race` 仍复现 `TUNNEL_NOT_FOUND`，作为 **LN-R021-01 重新打开的 P0 缺陷**记录完整栈、轮次与日志，不得另起无关编号淡化）

```text
ID：LN-R022-xx（若为 LN-R021-01 复现则注明 LN-R021-01 reopened）
严重级别：blocker / high / medium / low / 环境阻塞
所属阶段与步骤：A1/A2/A3.1/A3.2/A3.3/A4.4/A4.6/A5/B1/B2/B3/B4/C1/C2/C3/C4/D/W …
组件与版本：gamelink-server 0.2.2 / client 2.0.2 / desktop 0.2.2 / deploy / docs / v0.2.0 兼容输入（旧版 0.2.0/2.0.0）
环境：OS、内核、nproc、Go、gcc、Docker/Compose 或 systemd 版本、root/普通用户、CGO_ENABLED、是否并行负载
复现命令（脱敏）：……
期望结果：……（引用协议/文档章节或本任务书）
实际结果：……（错误码/退出码/关键日志/是否 DATA RACE/TUNNEL_NOT_FOUND；不含真实密钥/邀请码/公网地址/本机用户名）
最小复现/频率：……（如 -count=50 中 n 次/-race 第几轮；出现轮次/时间戳）
证据文件：$WORK/run/logs/…（脱敏；不附原始凭据）
```

### 8.5 报告结构（交付 `retest-report-v0.2.2.md` 或等价文件）

1. **结论摘要**：总体 PASS/FAIL/部分（列明 P0 通过/失败/未执行数量）、是否建议放行、未实跑边界；**单独突出 A3 多轮 `-race` 与 LN-R021-01 的关闭判定**，以及 B4/C-upgrade 结果。
2. **环境与归档校验**：环境表；v0.2.2 `SHA256SUMS` 核对结果（各文件 OK/FAIL，是否含 exe 未在本机）；兼容输入 `COMPAT-SHA256SUMS` 核对结果与旧版来源核对（`0.2.0`/`2.0.0`）；解压路径/无 `.git`/无密钥核对；被测版本字符串（0.2.2/2.0.2）；明确说明两套清单未混用、兼容输入不在 v0.2.2 发布清单中。
3. **逐阶段结果表**：A1、A2、A3.1（逐轮）、A3.2、A3.3、A4.4、A4.6、A5（QA04 各 `-count` 的 PASS/FAIL、耗时、是否 `-race`）、B1–B3、B4、C1–C3、C-upgrade、D、W；每项 `PASS/FAIL/NOT RUN/BLOCKED` + 证据文件/关键断言（脱敏）。
4. **缺陷列表**：按 §8.4；观察/建议（非缺陷）单列。
5. **未运行项与替代证据**：逐项说明原因与是否影响结论；不得把替代证据写成 CLI/实机已通过。
6. **清理确认**：已停止/删除的进程、容器、服务、旧版镜像/二进制副本、旧数据备份、临时凭据/数据；测试机无残留监听。
7. **附件清单**：脱敏日志（`server-version.txt`、`client-version.txt`、`go-test-all.log`、`qa-tests-v.log`、`qa-tests-shuffle.log`、`race-all-round-*.log`、`race-all-summary.txt`、`race-client-restart-count20.log`、`race-client-synced-count20.log`、`owner-tests-*.log`、`qa04-fenced-count*.log`、`restart-raw-count10.log`、`ln002-admin-*.json`、`ln002-player-*.json`、`ln002-host-list.json`、`upgrade-build-old-image.log`、`upgrade-build-new-image.log`、`upgrade-old-version.txt`、`upgrade-new-version.txt`、`upgrade-running-version.txt`、`upgrade-ss-udp.txt`、`upgrade-docker-inspect.txt`、`state-before-meta.json`、`state-after-meta.json`、`systemd-*.txt`、`systemd-state-*.json` 等）；**不要附 `$SECRETS` 中的 init/邀请明文文件、原始 `state.json`、旧数据备份或未脱敏日志**。

### 8.6 脱敏要求

- 不写真实公网 IP/域名、真实服务器地址、真实用户名/家目录绝对路径、真实硬件标识；用 `<PUBLIC_IP>`、`$WORK`、`$ROOT` 等占位。
- 不贴完整建房密钥（`glhost_...`）、完整邀请码（`GLI2-...` 216 字符）、私钥/证书 PEM、DPAPI 密文、原始指纹分量；需要说明时写“已生成且仅存于受保护临时文件，已删除”或只写长度/错误码。
- 可记录 `state.json` 字段名/结构摘要、哈希前缀、测试名、退出码与错误码、PASS/FAIL 计数、`-race` 轮次与 DATA RACE 计数；不得附 `$SECRETS` 原文、原始 `invite new` JSON、旧数据备份或未脱敏 `tee` 日志。阶段 W 不写本机用户名/绝对路径/真实截图中的敏感信息。

---

## 9. 快速执行顺序与已知基线

1. 准备 `$WORK`/`$SECRETS`/`$COMPAT`（700）→ 先校验 v0.2.2 `SHA256SUMS` 并解压无 `.git` `$ROOT` → 再单独校验 `COMPAT-SHA256SUMS` 并解压 `$OLDROOT`（仅兼容输入）→ 记录环境/完整性。两套清单不得混用。
2. 阶段 A：A1 构建/版本 → A2 `go test -count=1 ./...` / `tests -count=1 -v` / `tests -count=2 -shuffle=on` 并核对 LN-001/002 运行分支与 `version_metadata_v022` → **A3 多轮 `-race`（≥3 轮，建议 5 轮）+ client `-race -count=20` 定向 restart + 同类测试 + root/普通用户属主（最重要的放行证据，尽早安排）** → A4.0 初始化/建房/成员访客/提升管理员 → A4.4 管理员一次性 `invite list`×5 → A4.6 降玩家/玩家一次性 `invite list`×6 + 房主视角 → 停裸服务端并清理 → A5 QA04 `-count=20`/`50`/`200` + raw restart 10 + 整体 `tests` 复跑（可选 `-race` QA04 ×20）。
3. 阶段 B（Docker）：B1–B3 从 `$ROOT` 复制到一次性目录构建 v0.2.2 镜像 → 全卷 init/healthy/加固/healthcheck/ss/日志 → CLI 冒烟 + LN-002 管理员一次性 + `docker compose restart` 持久化 → 清理或保留到 B4 结束；**B4** 单独用 `$OLDROOT` 构建 `gamelink-server:0.2.0-old` 镜像与 0.2.0 CLI，在独立数据目录 `$UD` 上初始化/创建旧数据 → 停旧容器（不删卷/不 init）→ 构建 `gamelink-server:0.2.2-new` 并用同一 `$UD` 启动 → 核对 0.2.2/健康/加固/仅 UDP 8443/文件与元数据/旧邀请码独立指纹导入 → 清理自己创建的容器与 `$WORK/upgrade`。
4. 阶段 C（有 systemd）：C1–C3 从 `$ROOT` 构建 0.2.2 → 安装/初始化/权限/active/health/443/加固属性 → CLI 冒烟 + LN-002 + `systemctl restart` 持久化；**C-upgrade** 在一次性机上先清理 C 的测试数据 → 从 `$OLDROOT` 构建 0.2.0 旧二进制并全新 init/启动 → 用旧 CLI 创建旧数据 → 停服务，仅替换 `/usr/local/bin/gamelink-server` 为 0.2.2（不重新 init、保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`）→ 核对版本/active/health/仅 UDP 443/加固/文件哈希/旧数据/旧邀请码独立指纹导入 → 停用清理。
5. 阶段 D（条件）：外网 UDP 可达/其它端口不可达；否则 `NOT RUN`。
6. 阶段 W（若有 Windows 桌面）：按 §7 复核 v0.2.2 候选 exe（`c321aa3e…2e71b` / 15,794,176 字节 / PE 0.2.2/0.2.2.0）；否则 `NOT RUN`。
7. 清理临时凭据/数据/旧版副本/旧数据备份；按 §8 撰写脱敏 `retest-report-v0.2.2.md` 并交付。

**编写任务书时的仓库内已知结果（Windows 开发机；不代表 Linux 已实机验证）**：

- Windows 独立 QA 结论 **PASS（Windows 本机可执行范围）**，未发现新的产品实现缺陷（详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §10）：36 个顶层测试；`tests -count=2 -shuffle=on` 72 PASS/0 FAIL（seed `1798170701351905500`，`ok … 127.802s`）；根 `scripts/check.ps1` exit 0（墙钟 91.2s）；`desktop/scripts/check.ps1` exit 0（vitest 67/67 等）；桌面无缓存 Go 22 顶层 PASS/0 FAIL（含 3 个真实 server/client 集成测试，`Boot.About.Version=="0.2.2"`）；LN-R021-01 定向 `-count=100` 100 PASS/0 FAIL、client 全包 `-count=5 -shuffle=on` 130 PASS/0 FAIL、同步审计 3 个测试各 `-count=50` 合计 150 PASS/0 FAIL；QA04 `-count=100` 100 PASS/0 FAIL；其余 6 个 restart/接管/断线/指纹测试各 `-count=10` 合计 60 PASS/0 FAIL；LN-002 既有回归 tests 6 PASS、client 50 PASS、桌面 5 PASS；无 `.git` 255 文件副本 `tests` 35 PASS + 1 SKIP/0 FAIL；Linux 交叉 `build/vet/test -c` 9 包仅编译通过（exit 0，**不等于 Linux 运行通过**）。
- **真实 `-race` 在 Windows 开发机 NOT RUN**：Go `go1.27.5`、`CGO_ENABLED=0`，`gcc`/`cc`/`clang` 不存在；`go test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=1` 尝试 exit 2 `go: -race requires cgo`。负向对照（仅临时副本）删去新增 12 行等待后**非 `-race`** 也 100/100 通过，说明本机非 race 环境无法复现原竞态；**因此 `-race` 多轮结果完全未知，必须由本任务书 A3 给出，不得把 Windows 结果或交叉编译外推为 `-race` 通过。**
- v0.2.2 exe 候选：15,794,176 字节 / SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b` / PE `0.2.2`（固定 `0.2.2.0`）、mtime `2026-12-25 11:39:37 +08:00`；最终以随附 `SHA256SUMS` 为准。旧 v0.2.1 exe 哈希 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434` 仅历史（字节数相同，必须用新哈希）；v0.2.0 exe 哈希 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2` 仅历史。
- **Windows 上未实跑、本任务书要求 Linux 实机确认的项**：真实 Linux 多轮 `go test -race` 与 `client -race -count=20`（最高优先）、Docker 8443 v0.2.2 全流程、systemd 443 v0.2.2、**v0.2.0→v0.2.2 保数据升级（B4/C-upgrade）**、Unix 属主保留测试、`GLFILE2` 非 Windows 运行分支、全量 `tests` 在 Linux、Linux QA04 压力、真实硬件指纹变化、公网可达性、真实桌面托盘/WebView2/关闭弹窗/OS 关机。不得把 Windows 结果或 Linux 交叉编译外推为 Linux 实机通过。
- **发布冻结边界（`t6/release-v022` 交接后）**：`t6` 已清理旧 v0.2.1 归档/旧 `SHA256SUMS`/旧 `RETEST-HANDOFF-v0.2.1.md`，当前 `dist/` 仅保留 `GameLink.exe` 候选（15,794,176 字节 / `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b` / PE `0.2.2`/`0.2.2.0`）；v0.2.2 源码归档、新版 `SHA256SUMS`、交接说明与 `dist/compat/` 的 v0.2.0 兼容输入由 captain 在冻结阶段生成；实际交付以随附校验文件与交接说明为准。若交付包未随附兼容输入或 `COMPAT-SHA256SUMS` 校验失败，B4/C-upgrade 记 `BLOCKED（兼容输入缺失/校验失败）`。兼容输入只用于 B4/C-upgrade，不进入 v0.2.2 发布校验清单。
- 测试中若发现与协议/文档不一致，先核对当前 [`docs/protocol.md`](protocol.md)（契约，v0.2.2 未改）与 [`docs/client-v2-api.md`](client-v2-api.md)（客户端 owner 维护）；仍不一致的按 §8 记录并要求实现方/文档方处理，**不要私自修改共享契约、实现或测试来迎合**。

---

*任务书结束。请在报告中逐项给出 PASS / FAIL / NOT RUN / BLOCKED 与可复核证据，并明确区分 v0.2.2 发布校验与 v0.2.0 兼容输入；感谢你的独立复测。*
