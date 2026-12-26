# Game Link（鸽链）v0.2.1 服务端 Linux 聚焦复测任务书（含 Windows 人工复核清单）

> **历史存档注记（v0.2.2 时添加，v0.2.3/v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本任务书针对 **v0.2.1**（服务端 `0.2.1`、客户端核心/CLI `2.0.1`、桌面 `0.2.1`），仅作历史记录与 v0.2.1 的 LN-001/002/003 回归步骤参考。v0.2.2 与 v0.2.3 的任务书归档于 [`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)、[`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)（v0.2.3 已由外部执行并交回 `retest-report-v0.2.3.md`）；**当前（v0.2.4）聚焦复测请使用 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)**：A5 最高优先（QA04 `-count=200/300` 必跑、建议 `500`，全部 PASS/0 FAIL/0 `PORT_CONFLICT`）、A3 多轮完整 `-race` 回归（至少 5 轮、建议 8 轮）、A2/A4、0.2.4 版本 B/C 冒烟（B4/C-upgrade v0.2.4 可选，仅附带 compat 时）；4 vCPU 虚拟机足够做 A3/A5（建议空载顺序），D 公网仍需真实云测试机+第二外网主机。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 本文中的版本期望（`0.2.1`/`2.0.1`）、exe 候选哈希、升级范围与判定规则不适用于 v0.2.4。下文正文保留 v0.2.1 原文。

> **交付对象**：能够登录/操作一台（或两台）Linux 测试机的测试 Agent 或工程师；以及可访问可交互 Windows 桌面会话的复核人员。
> **被测版本**：Game Link（鸽链）**`v0.2.1`**（补丁版本；协议 **`gamelink/2`**；服务端 `0.2.1`、客户端核心/CLI `2.0.1`、桌面 `0.2.1`；配置与状态 `version: 2`）。
> **任务书日期**：2026-12-25（Asia/Shanghai）。**报告交付**：`retest-report-v0.2.1.md`（或等价命名）。
> **任务性质**：v0.2.1 是 v0.2.0 的**补丁版本**，不是协议/功能大版本。协议 `gamelink/2`、`GLI2` 邀请码、v2 配置/状态、`GLDPAPI2`、权限/中继/配额语义、Docker `8443/udp` 与 systemd `443/udp` 均沿用 v0.2.0。本轮是**聚焦复测**：验证 v0.2.1 在真实 Linux 上可构建、全量测试/竞态/属主测试真实通过，重点回归 **LN-002 一次性 CLI 邀请列表完整性**、**LN-003 QA04 重启压力**、**LN-001 `GLFILE2` 非 Windows 测试回退分支**，并对 Docker/systemd 做 0.2.1 版本与 v2 持久化/握手的实机冒烟确认。v0.2.0 的完整角色/邀请/拉黑/多所有者中继/锁定配额/房主离线矩阵脚本保存在历史 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)，本轮**不要求**从头全量重演，但若在 0.2.1 上执行相关用例，期望语义与历史任务书一致。

> **为什么需要 Linux 复测（如实声明）**：v0.2.1 的开发与独立 QA 全部在 Windows 开发机完成。Windows 可执行范围结论 **PASS**（见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §9 与 [`release.md`](release.md) §3.3），但真实 Linux 上的 `go test -race`、Unix 属主保留测试、**`GLFILE2`/`secrets.json` 非 Windows 运行分支**、全量 `tests`、Docker 8443 与 systemd 443 实机路径**尚未实跑**；Windows 上 QA04 的修复前后压力对照在 Linux 上的表现也需实测。**在外部 Linux 报告交回前，任何文档/发布说明都不得把这些项写成实机已通过。** 请逐项记录 **PASS / FAIL / NOT RUN / BLOCKED** 与可复核证据；不得预填结论，不得因某一项无法执行而整体写成通过。

---

## 1. 范围与已知修复（先读）

### 1.1 三项修复

| 编号 | 范围 | 复测关注点 |
|---|---|---|
| **LN-001** | 测试/文档与实现同步，非产品运行时故障 | `client/secret_other.go`（`!windows` build）的测试回退文件密钥存储：`secrets.json`、0600、`file-test-fallback`、魔数 **`GLFILE2\n`**；Windows 生产仍 `GLDPAPI2`/`secrets.dat`。v0.2.0 的 QA 误写旧魔数，Linux 上运行 `TestQA09_RuntimeArtifactsContainNoKeys` 会失败；v0.2.1 已同步断言/扫描正则/日志并新增 `TestQA09_SecretStoreMagicSync` 静态防漂移。**Windows 无法执行 `!windows` 运行分支，必须由真实 Linux 覆盖（A2/A3/A4）**；Windows 的 `GLDPAPI2` 严格断言未放宽。 |
| **LN-002** | 客户端修复（产品行为；本轮最高优先级回归） | 成员/管理员初始 `INVITE_LIST` 原先在 `WaitReady`/上线后异步补齐，重新打开或一次性 CLI 查询 `invite list` 可能得到空/不完整历史。v0.2.1 客户端在进入在线状态前同步并应用（重试、事件代次保护、关闭分类、角色变化主动重拉）；`Status.Invites` 按当前角色二次过滤；`RefreshNetwork` 不再静默吞同步错误（取消→`CANCELED`、超时→`TIMEOUT`）；CLI `invite list` 同步 `RefreshNetwork`；客户端/CLI 升到 `2.0.1`，桌面 exe 已编入。**必须用真实一次性 CLI 进程分别验证管理员 A4.4 与玩家 A4.6：每次命令一启动就返回完整历史，不能靠循环重试/额外刷新/固定 sleep 才补齐**（命令本身内部等待属正常；不允许在命令之间手动 `network refresh` 后再查询才算通过）。 |
| **LN-003** | QA04 测试夹具竞态，产品数据面未改 | 原 `env.restart()` 停机后立即启动，等待条件可被旧在线态立即满足导致偶发回显 EOF；修复后 `restartWithClients` 等待所有重连客户端进入重连且旧在线态作废后才启动新服务端，并加强快照/`Revision` 严格递增断言。Windows 上修复前 `-count=200` 复现 35 FAIL、修复后 50/50 与 200/200 全过。Linux 上需实际跑 QA04 压力（如 `-count=20`/`-count=50`，可加 `-count=200`）并报告每轮计数/耗时；任何 FAIL 保留测试名、时间戳、完整失败输出与复现命令。 |

### 1.2 必测重点（P0）与条件项

- **A1** 服务端/客户端版本与构建：`gamelink-server 0.2.1 (protocol v2)`、`gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`；`gofmt`/`vet`/`-trimpath` 构建通过。
- **A2** 无 `.git` 归档的干净副本上 `go test -count=1 ./...` 全绿；`tests/ -count=1 -v` 记录 36 个顶层测试全过；`tests/ -count=2 -shuffle=on` 全过（72 PASS / 0 FAIL 期望）；重点确认 `TestQA09_SecretStoreMagicSync`、`TestQA09_RuntimeArtifactsContainNoKeys`（Linux `GLFILE2`/0600/日志断言实际执行，不得 Skip）、`TestQA02_LN002...` 两项、`TestQA04_ClientHostOfflineRestartAndDelete` 实际 PASS。
- **A3** `CGO_ENABLED=1 go test -race -count=1 ./...` 全绿（无 DATA RACE/WARNING）；Unix 属主保留测试在 root 与普通用户身份均实际运行并通过（不能以“未找到测试/跳过”写成通过）。
- **A4.4 / A4.6** 真实裸二进制一次性 CLI 邀请列表回归：管理员视角与（降级后的）玩家视角每次全新进程立即完整、可见范围精确；另核对房主视角含全部历史。
- **A5** QA04 重启压力（建议 P0：`-count=20` 至少；若环境允许跑 `-count=50` 与 `-count=200`）与整体 `tests` 稳定性；设置 `-timeout` 合理，不缩短内置等待。
- **B** Docker/Compose 8443/udp 实机抽检：镜像版本 `0.2.1 (protocol v2)`、新卷 `init --listen 0.0.0.0:8443`、`healthy`、非 root/只读/host/无 capability、`healthcheck`、`ss` 仅 UDP 8443、v2 持久化/重启、真实 CLI 握手/建房/角色/邀请冒烟。
- **C** systemd 原生 443/udp 实机抽检：0.2.1 二进制、权限收尾、active、`healthcheck`、仅 UDP 443、非 root+仅 `CAP_NET_BIND_SERVICE`、v2 持久化/`systemctl restart` 恢复、真实 CLI 握手/建房/角色/邀请冒烟。若环境无 systemd/无权限/非一次性主机：如实 `NOT RUN`/`BLOCKED` 并说明，整体结论不得写成完整 PASS。
- **D** 外部可达性/防火墙：条件项；有第二台外网主机且可控制防火墙时执行，否则 `NOT RUN（条件不具备）`。
- **W** Windows 人工复核：条件项；可访问可交互 Windows 10 2004+/11 + WebView2 会话时按 §6 复核 v0.2.1 exe（重点 LN-002 首屏/重启邀请历史），否则如实 `NOT RUN（无 Windows 桌面）`。**不得绕过或触发 SmartScreen；先核对 exe 与随附 `SHA256SUMS`。**
- **v0.2.0→v0.2.1 保数据升级抽检（条件加分项，环境具备时执行）**：若能取得 v0.2.0 镜像/二进制与 v2 数据卷/配置，按 [release-v0.2.1.md](release-v0.2.1.md) §2.1 原地升级，确认版本变 0.2.1、原证书指纹不变、v2 状态数据延续；无旧产物/旧环境则标 `NOT RUN（条件不具备）`，不得伪造旧版。**v0.1.x 全新初始化/拒绝矩阵**的完整脚本见历史 v0.2.0 任务书；若本轮有旧 v0.1 artifact，可作为额外非阻塞抽检执行并如实记录，不计入本轮必过项。

**不在本任务范围**：修改产品源码/测试/部署模板以“让测试通过”（发现缺陷只记录，不私改；诊断可在临时副本并把修改与原始结果分开标注）；真实生产服务器/真实用户数据/真实硬件序列号；代码签名/SmartScreen 绕过；第三方供应链审计；重新设计协议或 v2 语义。

---

## 2. 测试对象、版本与完整性校验

### 2.1 固定版本字符串

- 服务端：`gamelink-server version` → 精确 `gamelink-server 0.2.1 (protocol v2)`；默认常量 `0.2.1`；`init` 的 `server.json` 为 `"version": 2`。
- 客户端/CLI：`gamelink-client --version` → 精确 `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`；`version --json` 应含 `version=2.0.1`、`alpn=gamelink/2`、`protocol=2`。
- 桌面候选（供 W/QA 对照）：PE `FileVersion`/`ProductVersion=0.2.1`（固定 `0.2.1.0`）、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`；候选 SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`（15,794,176 字节），**最终以随附 `SHA256SUMS`/实际交付为准**。
- 协议/数据必须保持：`ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLDPAPI2`（Windows；Linux 测试回退 `GLFILE2`）。**若版本号不是 0.2.1/2.0.1 或协议常量/状态版本被改，按 P0 缺陷记录并先核对交付物。**

### 2.2 源码归档与校验（以随附 `SHA256SUMS` 为准）

- 被测对象是随交付的源码归档（`game-link-v0.2.1-source.tar.gz` 与/或 `.zip`，实际文件名/顶层目录以交付为准）与同批 `SHA256SUMS`。**归档自身的 SHA-256 不内嵌在本任务书或任何会被打进同一归档的文档中**；一律以随附 `SHA256SUMS` 为准。清单应至少包含 `GameLink.exe` 与交付给 Linux 的源码归档；若某文件不在本机（如 Windows exe 未传到 Linux），只核对**实际收到**的归档行并记录“exe 未在本机核对”，不要伪造缺失文件，也不要忽略校验失败。**任何 `SHA256SUMS` 行 FAIL/文件名不符/归档缺失 → 立即停止测试并报告交付方，不要自行“忽略校验”继续。**
- 在测试机上把交付物放入受保护的 `$WORK`（`$SECRETS` 另置，权限 700，输出文件 `umask 077`）：

```bash
set -euo pipefail
umask 022
WORK="${WORK:-$HOME/gl-retest-v021}"        # 自定工作区；报告中用 $WORK 占位，不写家目录/用户名
SECRETS="$WORK/secrets"
mkdir -p "$WORK" "$SECRETS"; chmod 700 "$SECRETS"
# 将交付的源码归档与 SHA256SUMS 放到 $WORK 后：
cd "$WORK"
sha256sum -c SHA256SUMS 2>&1 | tee "$WORK/sha256sums-check.log"
# 以上已收到文件的每一行必须 OK；记录是否含 GameLink.exe 及核对情况
tar -xzf game-link-v0.2.1-source.tar.gz     # 或解压 .zip；得到 $WORK/game-link-0.2.1（以实际为准）
ROOT="$(find "$WORK" -maxdepth 1 -type d -name 'game-link-0.2.*' | head -n1)"
echo "ROOT=$ROOT"; ls -la "$ROOT"
```

- **交付物完整性核对**：`$ROOT` 应含 `go.mod`、`go.sum`、`pkg/`、`server/`、`client/`、`cmd/`、`tests/`、`deploy/`、`desktop/`、`docs/protocol.md`、`docs/release-v0.2.1.md`、`docs/release.md`、`docs/server-retest-v0.2.1.md`、`docs/final-acceptance-v0.2.1.md`（当前最终集成验收报告）、`docs/release-v0.2.0.md`（历史）、`docs/final-acceptance-v0.2.0.md`（历史）、`tests/QA-REPORT.md`、`tests/QA-REPORT-v0.2.0.md`；不含 `.git/`、`.tools/`、`node_modules/`、`dist/*.exe`、真实配置/证书/密钥/状态/日志（`deploy/server.example.json` 是占位示例；不应存在真实 `server.json`、`secrets.*`、`*.pem`、`state.json` 交付文件）。记录：

```bash
cd "$ROOT"
test ! -e .git && echo "hasGitDir=False"
find . \( -name .git -o -name .tools -o -name node_modules -o -name '*.pem' -o -name 'secrets.*' -o -name 'server.json' -o -name 'state.json' \) -print
# 期望空；如仅有占位示例被误命名请如实注明
```

- **环境记录**（报告 §2）：`uname -a`、`cat /etc/os-release`、`go version`、`gcc --version`、`docker version`/`docker compose version`、`systemctl --version`、`ss -V`、当前用户与 `sudo -n true`/权限、是否有第二台外网主机、是否可访问 Windows 桌面。**本任务书不假设任何真实主机名/IP/路径；报告用占位符。**

### 2.3 安全规则与操作边界（必须遵守）

1. **只用合成数据**：测试用 `init` 现场生成的建房密钥、证书、`GLI2` 邀请码、设备指纹与回显载荷均为临时测试凭据。**不要**使用任何真实服务器地址、真实域名/公网 IP、真实密钥、生产邀请码、真实用户数据或真实硬件序列号。本文地址全部是回环（`127.0.0.1`、`127.77.x.y`）或 `<...>` 占位符。
2. **凭据隔离**：`$SECRETS` 权限 `700`，所有密钥/邀请码/init/邀请 new 输出用 `umask 077` 写入其中；**不要**把这些原文 `cat`/`tee` 到公开日志、终端截屏、聊天群或最终报告。报告只记录脱敏的命令/退出码/错误码/断言结果/字段名与非敏感计数（可写“已生成且仅存于受保护临时文件，已清理”）。`init` stdout 含 `glhost_...` 明文，`invite new`/`invite show` 含完整 `GLI2-...`，只允许进 `$SECRETS` 或内存变量比较，不写普通日志。
3. **只读源码**：在解压的 `$ROOT` 上构建与测试，不修改其产品/测试/部署/文档文件。需要诊断变异时复制到 `$WORK/tmp/` 并在报告中注明；不得把临时修改当作交付物或修改测试来消除 FAIL。
4. **最小权限与清理**：测试结束停止自己启动的全部进程/容器/服务；删除 `$SECRETS` 临时密钥/邀请码数据、`$WORK/run` 与临时备份（报告/脱敏日志保留）；不在测试机留下可公网访问的服务或永久放宽防火墙/`ulimit`。Docker 用一次性副本，结束 `docker compose down`（不要误删他人卷）；systemd 测试主机为一次性，结束停用/清理测试单元与 `/etc/gamelink`、`/var/lib/gamelink`（若曾在本机安装）。
5. **不要用默认数据目录做联调**：所有 CLI 显式 `--data-dir "$WORK/run/..."`；不要对真实用户目录/`~/.config/game-link`/`%APPDATA%` 跑测试。
6. **同一数据目录单进程**：同一 `--data-dir` 同一时刻只能有一个活动客户端进程。后台 `run` 时不可再用同目录执行 `invite new`/`invite list`/`member role`/`member ...` 等一次性命令（新会话会接管并让旧 `run` 进入 `REPLACED` 终态并持久化）。**先正常停止该目录的 `run` → 执行一次性命令 → 再按需启动 `run`**。一次性命令彼此是独立进程，正是 LN-002 回归所需的“真实一次性 CLI 语义”，每条命令必须启动新 OS 进程（正常 shell 循环已满足）。
7. **Linux 同机合成指纹**：Linux 上 CLI 设备指纹是仅测试用合成回退（平台 + 主机名），同一主机所有 CLI 数据目录得到**相同**指纹；同一网络内只能有一个成员数据目录（第二个导入会正确得到 `FINGERPRINT_IN_USE`）。A4 用「房主目录 `host` + 单成员目录 `member`」；多成员场景（管理员锁玩家、管理员间越权、多所有者双向中继等）由 A2 的 `tests/` 以合成指纹/独立回环段在 Linux 真实执行覆盖，不得把 A4 写成多成员 CLI 实机通过。
8. **不连接外部目标**：所有服务/回显只绑定回环与测试机；不使用真实公网服务器。阶段 D 仅从第二台受控外网主机探测；仅记录占位地址。
9. **凭据一旦误入普通日志**：立即删除该日志并在报告注明“临时测试凭据误入已清理日志”；测试凭据均为一次性，测试后全部销毁。

### 2.4 环境要求与建议

| 用途 | 要求 |
|---|---|
| A 源码/测试/CLI | Linux x86_64 或 arm64；Go **1.27.5**（以归档 `go.mod` 为准，不擅自升级）；`gcc`/libc 开发头（A3 `-race` 必须）；`python3`、`nc`/`socat`、`jq`（或 `python3 -c` 解析 JSON）；建议 ≥4 CPU、≥8 GB 内存、≥10 GB 磁盘 |
| B Docker | Docker Engine 20.10+ 与 Compose v2；可拉取 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`（或可信镜像代理）；可 `sudo chown` `deploy/data`；常规（非 rootless 或有等价权限）Docker；端口 8443 空闲 |
| C systemd | 带 systemd 的一次性 Linux 主机/VM、root/sudo、`ss`、`curl`/`nc`；无 systemd 或不允许安装单元/占 443 时如实 `NOT RUN`/`BLOCKED`；与 B 同机时先停 Docker 释放资源 |
| D 外部可达性 | 第二台外网主机 + 可控防火墙/云安全组；缺失则 `NOT RUN` |
| W Windows 人工 | 可交互 Windows 10 2004+/11 x64 + WebView2 Runtime + 实际桌面会话；用于托盘/关闭弹窗/LN-002 视觉复核 |

时间预算：A1–A3 约数分钟至十几分钟（`-race` 较久）；A4.4/A4.6 约 1–2 分钟（首次构建）；A5 QA04 `-count=50` Linux 预计数十秒至一分钟级、`-count=200` 数分钟；整体 `tests` 数分钟；B/C 各约 10–20 分钟。不要用固定 sleep 代替断言；等待用轮询/超时。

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
# 期望精确：gamelink-server 0.2.1 (protocol v2)
"$BIN/gamelink-client" --version 2>&1 | tee "$WORK/run/logs/client-version.txt"
# 期望精确：gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)
"$BIN/gamelink-server" --help | head -n 20
"$BIN/gamelink-client" --help | head -n 30
```

记录：构建成功、版本字符串精确（0.2.1 / 2.0.1，协议仍 v2）、`--help` 含 `init/run/healthcheck/version` 与 `profile/host/network/member/invite/tunnel/preview/import/run`。可选：`strings "$BIN/gamelink-server" | grep -F "$WORK"` 应无构建机路径残留（`-trimpath`）。若版本字符串不符：先核对归档 `SHA256SUMS` 与 `go.mod`/`cmd/gamelink-server/main.go` 默认常量（只读），记为 P0 FAIL 并停止被污染的后续结论。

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
go test ./tests/ -run 'TestQA09_SecretStoreMagicSync|TestQA09_RuntimeArtifactsContainNoKeys|TestQA02_LN002|TestQA09_RepositoryHygieneAndSecretScan|TestQA10_DeployStaticReview' -count=1 -v 2>&1 | tee "$WORK/run/logs/qa-focus-021.log"
```

### A3. 竞态检测与 Unix 属主保留测试（P0，需要 gcc/cgo）

```bash
cd "$ROOT"
# 如缺 C 工具链，按发行版安装 gcc/libc6-dev（仅测试机临时安装；不要改源码）：
# sudo apt-get install -y gcc libc6-dev   # 或 sudo dnf install -y gcc glibc-devel
CGO_ENABLED=1 go test -race -count=1 ./... 2>&1 | tee "$WORK/run/logs/go-test-race.log"   # 期望 exit 0，无 DATA RACE/WARNING
# Unix 专属属主保留测试：先用 -list 确认实际测试名再各跑一次：
go test ./server/ -list 'Init|Preserve|Owner' 2>&1 | tee "$WORK/run/logs/owner-tests-list.txt"
sudo env PATH="$PATH" GOROOT="$(go env GOROOT)" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" \
  go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-root.log"
go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-user.log"
```

记录：`-race` 是否 exit 0、有无 DATA RACE/WARNING（任何 race/编译失败均 P0；不要以“没有 gcc”写成通过——缺 gcc 应标 `BLOCKED` 并说明环境）；属主测试在 root 与普通用户下实际 PASS 的测试名/数量，不能以“未找到测试/跳过”写成通过；若测试名不完全匹配，先按 `owner-tests-list.txt` 选取实际名称。若 sudo 环境受限，改用 `sudo env PATH="$(command -v go):$PATH" ... go test ...` 并保留输出。`go test -race ./tests/` 中 QA04 的并发重启也属于本项；如出现 race 请保留完整栈。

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
"$C" --data-dir "$H" --json host create --server "$S" --name "Linux Retest 021" > "$BARE/host-create.json"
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
# LN-003 重点：修复后同一屏障用例应稳定全过（先 20，再 50；时间允许加 200 作为更强对照）：
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=20 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-count20.log"   # 期望 20 PASS / 0 FAIL
go test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50 -v 2>&1 | tee "$WORK/run/logs/qa04-fenced-count50.log"   # 期望 50 PASS / 0 FAIL
# 可选更强：-count=200 -v（预计数分钟；失败时保留首个/全部失败轮次与日志）
# 其余 raw-only 重启测试复苏抽查（各 10 轮）：
go test ./tests/ -run '^(TestQA04_PersistenceServer|TestQA03_FingerprintBindingServer)$' -count=10 -v 2>&1 | tee "$WORK/run/logs/restart-raw-count10.log"
# 整体两次以上重复（如 A2 已跑 -count=2 -shuffle=on；可再跑 -count=1 ./tests/ 或 -count=3 观察稳定性；不要用缓存，确保 -count 显式）：
go test ./tests/ -count=1 2>&1 | tee "$WORK/run/logs/qa-tests-again.log"
```

记录每项退出码、`ok` 行与耗时、PASS/FAIL 数量（`grep -c '^--- PASS'` 或 `go test -json` 摘要）、失败时**全部** `--- FAIL` 行（含测试名/子测试/时间戳/错误输出）与复现命令。任何 QA04 失败（尤其 `qa_persistence_test.go` 回显 EOF/强制关闭）按 P0 缺陷记录，写明 `-count`、是否 `-race`、内核/CPU、负载；不要用增加 sleep/降低并发/修改断言来“修复”测试。raw restart 两测试各 10 轮若部分 FAIL，同样记录具体测试名与轮次。已知风险提示：在 Linux 低配/高负载/`-race` 下运行时长可能显著长于 Windows 基线；按实际报告，不可用 Windows 数字预填 PASS。

---

## 4. 阶段 B：Docker / Compose 8443/udp 实机抽检（P0）

> 目的：确认 v0.2.1 镜像版本元数据与 v2 持久化/握手/基本角色邀请冒烟在真实 Linux Docker 上正常；**不要求**重演 v0.2.0 历史任务书全部 E2E 矩阵。若 Docker/拉取镜像/权限不具备：如实 `NOT RUN`/`BLOCKED（环境）` 并说明，整体不得写完整 PASS。推荐复制源码到一次性 `$WORK/docker-src` 以免污染 `$ROOT`；**不要把测试生成的密钥/配置写回源码树**。

### B1. 构建镜像与版本（P0）

```bash
mkdir -p "$WORK/docker-src" "$WORK/run/logs"; chmod 700 "$SECRETS"
SRC="$WORK/docker-src/src"; cp -a "$ROOT" "$SRC"          # 一次性副本；$ROOT 保持只读
cd "$SRC/deploy"
docker compose build 2>&1 | tee "$WORK/run/logs/docker-build.log"     # Dockerfile 默认 ARG VERSION=0.2.1
docker run --rm gamelink-server:local version 2>&1 | tee "$WORK/run/logs/docker-version.txt"
# 期望精确：gamelink-server 0.2.1 (protocol v2)
```

记录镜像 ID、`docker compose build` 的 `VERSION/ARG` 证据（Dockerfile 默认 `0.2.1`）、镜像内 `/usr/local/bin/gamelink-server version`。若仍显示 `0.1.x`/`0.2.0`：检查是否复用了旧标签/缓存（`docker compose build --pull --no-cache` 后重试），仍不对按 P0 缺陷记录。构建/启动失败若因测试机无法拉取基础镜像/无网络/无 Docker 权限，按 `BLOCKED（环境）` 记录而非产品 FAIL；若 `Dockerfile` 本身构建错误/版本不对/健康检查失败，则按缺陷记录。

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
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/docker-logs.txt" || true)"; done   # 期望 0；另确认日志显示版本 0.2.1、监听 0.0.0.0:8443
```

若 `healthy` 一直不健康/`bind: permission denied`：记录 `docker inspect --format '{{json .State.Health}}'`、日志和配置；常见原因是 `init` 漏 `--listen 0.0.0.0:8443`、数据目录属主不对或旧 v1 残留。**不要**加 `cap_add`/`privileged`/root/`ports:` 来“修好”；环境问题标 `BLOCKED`，产品/模板问题按缺陷记录。

### B3. 真实 CLI 握手、建房、角色/邀请与 v2 持久化冒烟（P0）

在宿主机用 `$BIN/gamelink-client`（2.0.1）与独立一次性数据目录 `$WORK/run/docker/{host,member}`；host 网络下容器监听宿主 `127.0.0.1:8443`。所有 `invite new/show` 明文只写 `$SECRETS/docker/`（先 `mkdir -p "$SECRETS/docker"; chmod 700 "$SECRETS/docker"`）。以下命令沿用 B1/B2 同一 shell 会话中的 `DC`（若分开执行请重新设置 `DC="$WORK/docker-src/src/deploy"`；`BIN`/`WORK`/`SECRETS` 同前）。

```bash
S="127.0.0.1:8443"; C="$BIN/gamelink-client"; DH="$WORK/run/docker/host"; DM="$WORK/run/docker/member"
mkdir -p "$WORK/run/docker/logs" "$SECRETS/docker"
"$C" --data-dir "$DH" host add --server "$S" --host-key "$DOCKER_HOST_KEY" >/dev/null
"$C" --data-dir "$DH" --json host trust --server "$S" --fingerprint "$DOCKER_FP" --yes > "$WORK/run/docker/trust.json"   # confirmed=true, exit 0
"$C" --data-dir "$DH" --json host create --server "$S" --name "Docker Smoke 021" > "$WORK/run/docker/host-create.json"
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

### B4. 条件抽检：v0.2.0→v0.2.1 保数据原地升级（环境具备时执行；否则 `NOT RUN（条件不具备）`）

若测试环境已有可用的 v0.2.0 镜像/二进制与 v2 数据（或可从外部取得 v0.2.0 交付物；**无 `.git` 归档不含旧版本，不得伪造**）：先在 v0.2.0 上建房/邀请并完成一次状态落盘，备份 `deploy/data` 与记录证书指纹/网络/成员/邀请摘要；按 [`release-v0.2.1.md`](release-v0.2.1.md) §2.1 与 `deploy-docker.md` 第 10.3 节重建/替换为 0.2.1 镜像，保留卷/证书/`server.json`，核对 `version`=0.2.1、`healthy`、`healthcheck`、`ss` 仍 8443、证书指纹不变、网络/角色/邀请记录延续、旧有效邀请码仍可用、客户端自动重连或一次性 CLI 可读。不要执行 `down -v`/删除卷/重新 `init`。若出现状态丢失或版本/配置不兼容，保留日志/`state.json` 元数据并记缺陷（先排除挂载/证书路径误操作）。**该条件项不能替代 B1–B3 的 P0 冒烟。**

---

## 5. 阶段 C：systemd 原生 443/udp 实机抽检（P0；无 systemd/权限则如实 `NOT RUN`/`BLOCKED`）

> 在一次性带 systemd 的 Linux 测试机/VM 上执行；**不要在生产主机上做**。若与 B 同机，先 `docker compose down`。所有 `init` 输出只写 `$SECRETS/systemd/`（700；`sudo` 重定向时先建好受保护目录并确认属主，避免 root shell 把明文写进普通日志）。

### C1. 构建/安装 0.2.1、初始化与权限收尾（P0）

```bash
cd "$ROOT"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.1" -o "$BIN/gamelink-server-linux" ./cmd/gamelink-server
sudo install -m 0755 "$BIN/gamelink-server-linux" /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version 2>&1 | tee "$WORK/run/logs/systemd-version.txt"     # 期望精确 gamelink-server 0.2.1 (protocol v2)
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
sudo journalctl -u gamelink-server -n 80 --no-pager 2>&1 | tee "$WORK/run/logs/systemd-journal.txt"   # 应含版本 0.2.1/监听 0.0.0.0:443；不含密钥/明文载荷/PRIVATE KEY
for pat in 'glhost_' 'GLI2-' 'PRIVATE KEY'; do echo "$pat hits=$(grep -Fc "$pat" "$WORK/run/logs/systemd-journal.txt" || true)"; done    # 期望 0
sudo ss -lunp | grep -F ':443' | tee "$WORK/run/logs/systemd-ss-udp.txt"    # 期望仅 gamelink-server UDP 0.0.0.0:443
sudo ss -lunpt | grep -E 'gamelink-server.*:443' || true                    # 不应有 TCP 443 监听
systemctl show gamelink-server -p User -p Group -p AmbientCapabilities -p CapabilityBoundingSet -p NoNewPrivileges -p ProtectSystem -p StateDirectory -p ReadWritePaths --no-pager | tee "$WORK/run/logs/systemd-show.txt"
# 期望 User/Group=gamelink、AmbientCapabilities/CapabilityBoundingSet 仅 CAP_NET_BIND_SERVICE、NoNewPrivileges=yes、ProtectSystem=strict、StateDirectory=gamelink、ReadWritePaths=/var/lib/gamelink
```

若 active 失败：保留 `systemctl status --no-pager -l`、`journalctl -u gamelink-server -n 100 --no-pager` 与 `ss` 输出；常见原因：443 被占用、单元路径/权限不符、init 漏 `--listen 0.0.0.0:443`。按环境/产品/模板原因区分并如实记录。**不要**改单元为 root/CAP 放宽来通过。

### C3. systemd 版真实 CLI 冒烟：握手/建房/角色/邀请 + 重启持久化（P0）

在宿主机用 `$BIN/gamelink-client`（2.0.1）；`S=127.0.0.1:443`；数据目录 `$WORK/run/systemd/{host,member}`；凭据输出只进 `$SECRETS/systemd/`。最低集：

```bash
S="127.0.0.1:443"; C="$BIN/gamelink-client"; SH="$WORK/run/systemd/host"; SM="$WORK/run/systemd/member"
mkdir -p "$WORK/run/systemd/logs" "$SECRETS/systemd"; chmod 700 "$SECRETS/systemd"
"$C" --data-dir "$SH" host add --server "$S" --host-key "$HOST_KEY" >/dev/null
"$C" --data-dir "$SH" --json host trust --server "$S" --fingerprint "$FP" --yes > "$WORK/run/systemd/trust.json"     # confirmed=true
"$C" --data-dir "$SH" --json host create --server "$S" --name "Systemd Smoke 021" > "$WORK/run/systemd/host-create.json"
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

记录每个退出码/断言；若 `systemctl restart` 后不健康/状态丢失/角色未持久/邀请历史缺失 → P0；若状态/日志出现明文密钥/邀请码 → 高优先级安全缺陷。可选/条件：若本机或交付中有可用 v0.2.0 二进制与已有 v2 数据，可先备份再仅替换二进制（保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`），核对版本 0.2.1、指纹不变、数据延续；无旧版则标 `NOT RUN（条件不具备）`。测试结束（一次性机）：`sudo systemctl disable --now gamelink-server`；删除临时 `/etc/systemd/system/gamelink-server.service` 并 `daemon-reload`；清理 `/etc/gamelink`、`/var/lib/gamelink` 与 `$SECRETS/systemd`、`$WORK/run/systemd` 临时凭据/数据（仅在一次性和确认不再需要后）。

---

## 6. 条件阶段 D：外部可达性与防火墙

- 具备公网 UDP 端口与**第二台位于外网的主机**且可控制测试机防火墙/云安全组时：对 Docker 默认 8443/udp（或 systemd 443/udp）从第二台主机验证 UDP 可达（如发送 QUIC 初始包观察响应，或用 `gamelink-client --data-dir <临时空目录> preview/host trust` 经公网地址探测证书指纹并核对；不发送真实凭据）；确认其它端口（含 TCP 443/8443 及无关 UDP）不可达；确认仅放行该 UDP 端口与受限 SSH；确认 `ss -lunp` 只见预期进程。记录地址仅用 `<PUBLIC_IP>:8443` 占位。
- 无第二台外网主机/无法控制云安全组：`NOT RUN（条件不具备）`。回环/本机健康检查/外网端口扫描猜测不等于公网可达，不得推断通过。

---

## 7. 条件阶段 W：Windows 人工复核清单（v0.2.1 候选 exe）

> 若测试方同时可访问可交互 Windows 10 2004+/11 桌面 + WebView2 Runtime：用**隔离数据目录**（如 `$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-retest-v021'`）与随附/候选 `GameLink.exe` 逐项复核并记录 PASS/FAIL；无 Windows 桌面则报告中列 `NOT RUN（无 Windows 桌面，v0.2.1 exe 未启动）`，不得以 Linux/前端/Go 测试替代。**先核对 exe 实际 SHA-256/SHA256SUMS 与 PE 版本 0.2.1；不要绕过 SmartScreen 或使用来源不明 exe。**

1. **启动与版本**：exe 启动出现 WebView2 主窗口，无网络时真实空态、侧栏就绪；通知区出现 Game Link 图标；「关于」显示桌面 `0.2.1` / `gamelink/2`。若 SmartScreen 提示，不绕过；记录提示现象并停止该项或由维护者签名后另测。
2. **托盘基本交互**：左键单击/双击恢复/显示主窗口；右键菜单「显示主窗口 / 开启所有隧道 或 关闭所有隧道（无自有可操作隧道时置灰）/ 退出 Game Link」；真实联机中验证动态文案与「部分跳过/失败」摘要，确认锁/配额/访客保留不被绕过。
3. **关闭询问三态与记住选择**：「每次询问」点 X 弹询问框，默认焦点「最小化到托盘」；Esc 或点「最小化到托盘」隐藏，进程/连接/隧道继续；再次点 X 仍弹；勾选「不再询问，记住我的选择」+「最小化到托盘」→偏好变为最小化到托盘并重启后生效；或勾选 +「关闭客户端」→进程退出、托盘图标消失、偏好变为直接退出、重启后点 X 直接退出不弹窗。分别设「最小化到托盘」「直接退出」后验证；托盘「退出 Game Link」始终直退不二次确认。
4. **自动连接/重启恢复**：退出后同目录重启，服务器/固定指纹/建房密钥/网络档案恢复（启用且非终态网络在 autoConnect 开启时自动上线；终态不自动连）；任务栏最小化按钮是普通最小化，与托盘隐藏不同；偏好为每次询问/最小化到托盘时执行 Windows 关机或注销 → 应用直接退出、不弹询问框、不阻止关机。
5. **真实联机 + LN-002 重点**：用 v0.2.1 服务端（Linux 或本地）→ 添加服务器/TOFU 核对/建网/添加隧道/生成 `GLI2` → 第二台设备（不同硬件/VM）导入为访客 → 房主/管理员设角色、管理员锁定/房主升级锁定/解锁、玩家配额与访客保留、托盘批量切换、移出终态/新码被拒、房主删除网络终态 `NETWORK_DELETED`、房主离线成员隧道可用等界面/日志核对（完整语义见历史 v0.2.0 阶段 W 与 README）。**v0.2.1 额外必做**：管理员（或玩家）生成并替换多张邀请码，确认自己的邀请记录含 `replaced` 与 `active`；**真实退出客户端并用同一数据目录重启**后，首屏「邀请码」记录立即完整（无须手动刷新/等待），管理员看到当前玩家/访客的可见记录且不含房主/同级管理员，玩家仅自己历史；角色降为玩家后旧码变为 `invalid/role_changed` 且旧码明文清除，玩家可生成 600 秒码；界面「关于」0.2.1。核对 UI 提示、toast、日志与上述语义一致，记录任何不一致（文案、状态标签、误禁用/误允许）。
6. **真实硬件指纹（可选）**：若可重置测试机，记录加入后 `config.json` 只有指纹哈希（不含原始分量）；改变硬件/重装后启动 → `FINGERPRINT_CHANGED` 终态、旧身份作废、不自动重连；新码可重新加入为访客；旧记录由房主移出后旧指纹拉黑。无法实际改硬件则注明“真实硬件变化未实跑，仅依赖 `tests/` 合成注入证据”。
7. **清理**：退出测试客户端/服务端，删除隔离数据目录与临时邀请码；测试凭据均一次性。

---

## 8. 判定规则、缺陷记录与报告格式

### 8.1 必过项（P0）与结论

- **A1/A2/A3**：Linux 上构建/版本精确 `0.2.1`/`2.0.1`、`gofmt`/`vet` 干净；无 `.git` 归档副本 `go test -count=1 ./...` exit 0；`tests/ -count=1 -v` 36 顶层全过且 LN-001 `GLFILE2` 运行分支实际 PASS、LN-002 两项实际 PASS、`TestQA04_ClientHostOfflineRestartAndDelete` 实际 PASS；`tests/ -count=2 -shuffle=on` exit 0（72 PASS/0 FAIL）；`-race` exit 0 无 DATA RACE；root 与普通用户下 Unix 属主测试实际 PASS。
- **A4.4/A4.6**：管理员 5/5 一次性 `invite list` 立即 2 条（A replaced/replaced、B active，不含房主）；降玩家后 6/6 立即 3 条（A replaced、B invalid/role_changed、C active/player/600s，仅自己）；房主 4 条全含；`invite show` 匹配当前码；原始列表无密钥字段；无重试/额外刷新/sleep 才补齐。
- **A5**：QA04 压力 `-count=20`（建议 `-count=50`）全 PASS；raw restart 各 10 轮 PASS；整体 `tests` 稳定；任何 FAIL 未关闭 → 不得整体 PASS。
- **B**：镜像/运行时 `version`=`gamelink-server 0.2.1 (protocol v2)`；全新卷 `init --listen 0.0.0.0:8443`、`healthy`、`65532`/只读/host/`CapDrop=ALL`/无 `CapAdd`/`no-new-privileges`、`healthcheck` exit 0、`ss` 仅 UDP 8443；B3 握手/建房/角色/邀请冒烟、重启后角色/邀请仍持久且 `state.json` v2/0600/`65532`、无明文密钥/邀请码/载荷/原始指纹；日志无敏感且显示 0.2.1。
- **C**：0.2.1 二进制、`init`/权限收尾、`active`、`healthcheck` exit 0、仅 UDP 443、`gamelink` 非 root + 仅 `CAP_NET_BIND_SERVICE` + `ProtectSystem=strict` 等；C3 握手/建房/角色/邀请冒烟、`systemctl restart` 后健康/角色/邀请持久、`state.json` v2/0600/`gamelink` 属主、无明文敏感；日志无敏感且显示 0.2.1。如果环境无 systemd/无法安装，C 标 `NOT RUN`/`BLOCKED` 并写明原因，整体不得写完整 PASS。
- **归档**：`SHA256SUMS` 已收到文件全部 OK；无 `.git`/无真实密钥/证书/状态/构建产物；完整性说明清楚。

### 8.2 非阻塞/条件项（如实报告）

- D 外部可达性（无条件 → `NOT RUN`）；W Windows 人工（无桌面 → `NOT RUN`）；B4/C 的 v0.2.0→0.2.1 升级抽检（无旧产物/旧环境 → `NOT RUN（条件不具备）`）；真实硬件指纹变化；`wails build` 重建（发布流程职责）；完整旧 v0.2 语义/多成员 CLI 实机演练（单机指纹限制；由 A2 的 `tests/` Linux 运行与桌面/Windows 集成覆盖，若额外用 UTS/多机补测则记录）。

### 8.3 结论判定

- 全部 P0 项 PASS → **PASS（Linux 聚焦复测范围）**，注明非 P0 `NOT RUN` 与替代证据（如“多成员管理员锁由 `tests/` 在 Linux 通过，非 CLI 实机”）。任何 P0 FAIL → 整体 **FAIL**，按 §8.4 记缺陷并给最小复现。P0 因环境阻塞无法执行（无 Docker/无 systemd/无 gcc/无法 sudo）→ 对应阶段 `BLOCKED/NOT RUN`，整体只能写“已完成 X/Y 阶段，Z 因环境未执行”，不得写成完整 PASS。缺陷分类：产品实现缺陷、测试代码/夹具缺陷、部署模板缺陷、文档与实现不一致、测试环境问题（给依据）。

### 8.4 缺陷条目（每个 FAIL/异常一条；新缺陷不要复用已关闭的 LN-001/002/003）

```text
ID：LN-R021-01
严重级别：blocker / high / medium / low / 环境阻塞
所属阶段与步骤：A2 / A4.4 / A4.6 / A5(07) / B2 / C3 …
组件与版本：gamelink-server 0.2.1 / client 2.0.1 / desktop 0.2.1 / deploy / docs
环境：OS、内核、Go、Docker/Compose 或 systemd 版本、root/普通用户、CPU/内存
复现命令（脱敏）：……
期望结果：……（引用协议/文档章节或本任务书）
实际结果：……（错误码/退出码/关键日志；不含真实密钥/邀请码/公网地址/本机用户名）
最小复现/频率：……（如 -count=50 中 n 次；出现轮次/时间戳）
证据文件：$WORK/run/logs/…（脱敏；不附原始凭据）
```

### 8.5 报告结构（交付 `retest-report-v0.2.1.md` 或等价文件）

1. **结论摘要**：总体 PASS/FAIL/部分（列明 P0 通过/失败/未执行数量）、是否建议放行、未实跑边界；突出 LN-001/002/003 各自结论。
2. **环境与归档校验**：环境表；`SHA256SUMS` 核对结果（各文件 OK/FAIL，是否含 exe 未在本机）；解压路径/无 `.git`/无密钥核对；被测版本字符串（0.2.1/2.0.1）。
3. **逐阶段结果表**：A1、A2、A3、A4.4、A4.6、A5（QA04 每档 `-count` 的 PASS/FAIL 计数与耗时、`-race` 是否跑 QA04）、B1–B3（B4 条件）、C1–C3（升级条件）、D、W；每项 `PASS/FAIL/NOT RUN/BLOCKED` + 证据文件/关键断言（脱敏）。
4. **缺陷列表**：按 §8.4；观察/建议（非缺陷）单列。
5. **未运行项与替代证据**：逐项说明原因与是否影响结论；不得把替代证据写成 CLI/实机已通过。
6. **清理确认**：已停止的进程/容器/服务、已删除的临时凭据/数据；测试机无残留监听。
7. **附件清单**：脱敏日志（`server-version.txt`、`client-version.txt`、`go-test-all.log`、`qa-tests-v.log`、`qa-tests-shuffle.log`、`go-test-race.log`、`owner-tests-*.log`、`qa04-fenced-count*.log`、`restart-raw-count10.log`、`ln002-admin-*.json`、`ln002-player-*.json`、`ln002-host-list.json`、`docker-*.txt`、`systemd-*.txt`、`state-summary.json` 等）；**不要附 `$SECRETS` 中的 init/邀请明文文件或未脱敏日志**。

### 8.6 脱敏要求

- 不写真实公网 IP/域名、真实服务器地址、真实用户名/家目录绝对路径、真实硬件标识；用 `<PUBLIC_IP>`、`$WORK`、`$ROOT` 等占位。
- 不贴完整建房密钥（`glhost_...`）、完整邀请码（`GLI2-...` 216 字符）、私钥/证书 PEM、DPAPI 密文、原始指纹分量；需要说明时写“已生成且仅存于受保护临时文件，已删除”或只写长度/错误码。
- 可记录 `state.json` 字段名/结构摘要、哈希前缀、测试名、退出码与错误码、PASS/FAIL 计数；不得附 `$SECRETS` 原文、原始 `invite new` JSON 或未脱敏 `tee` 日志。阶段 W 不写本机用户名/绝对路径/真实截图中的敏感信息。

---

## 9. 快速执行顺序与已知基线

1. 准备 `$WORK`/`$SECRETS`（700）→ 校验随附 `SHA256SUMS` → 解压无 `.git` `$ROOT` → 记录环境/完整性。
2. 阶段 A：A1 构建/版本 → A2 `go test -count=1 ./...` / `tests -count=1 -v` / `tests -count=2 -shuffle=on` 并核对 LN-001/002 运行分支 → A3 `-race` + root/普通用户属主 → A4.0 初始化/建房/成员访客/提升管理员 → A4.4 管理员一次性 `invite list`×5 → A4.6 降玩家/玩家一次性 `invite list`×6 + 房主视角 → 停裸服务端并清理 → A5 QA04 `-count=20`/`50`（可选 200）+ raw restart 10 + 整体 `tests` 复跑。
3. 阶段 B（Docker）：复制源码到一次性目录 → B1 构建/版本 → B2 全卷 init/healthy/加固/healthcheck/ss/日志 → B3 CLI 冒烟 + LN-002 管理员一次性 + `docker compose restart` 持久化 → B4 条件升级 → `docker compose down` 清理。
4. 阶段 C（有 systemd）：C1 构建安装/初始化/权限 → C2 active/health/443/加固属性 → C3 CLI 冒烟 + LN-002 + `systemctl restart` 持久化 → 条件升级 → 停用清理。
5. 阶段 D（条件）：外网 UDP 可达/其它端口不可达；否则 `NOT RUN`。
6. 阶段 W（若有 Windows 桌面）：按 §7 复核 v0.2.1 exe；否则 `NOT RUN`。
7. 清理临时凭据/数据；按 §8 撰写脱敏 `retest-report-v0.2.1.md` 并交付。

**编写任务书时的仓库内已知结果（Windows 开发机；不代表 Linux 已实机验证）**：

- Windows 独立 QA 结论 **PASS（Windows 本机可执行范围）**：36 个顶层测试；`tests -count=2 -shuffle=on` 72 PASS/0 FAIL（`ok … 131.734s`）；根 `scripts/check.ps1` exit 0；`desktop/scripts/check.ps1` exit 0；桌面 Go 无缓存通过（3 个真实 server/client 集成测试含 LN-002 `MemberInviteHistoryAtOnline`）；QA04 修复前 baseline `-count=200` 35 FAIL、修复后 50/50 与 200/200 PASS；LN-002 Manager 32 轮 + CLI OS 子进程 PASS；Linux 交叉 `build/vet/test -c` 仅编译通过。详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §9、[`release-v0.2.1.md`](release-v0.2.1.md)、[`release.md`](release.md)。
- v0.2.1 exe 候选：15,794,176 字节 / SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434` / PE `0.2.1`（固定 `0.2.1.0`）；最终以随附 `SHA256SUMS` 为准。旧 v0.2.0 exe 哈希 `ab228e5b…da6a2` 仅历史。
- **Windows 上未实跑、本任务书要求 Linux 实机确认的项**：真实 Linux Docker 8443 全流程/抽检、systemd 443、`go test -race`、Unix 属主保留测试、`GLFILE2` 非 Windows 运行分支、全量 `tests` 在 Linux、Linux QA04 压力、真实硬件指纹变化、公网可达性、真实桌面托盘/WebView2/关闭弹窗/OS 关机。不得把 Windows 结果或 Linux 交叉编译外推为 Linux 实机通过。
- 测试中若发现与协议/文档不一致，先核对当前 [`docs/protocol.md`](protocol.md)（契约，v0.2.1 未改）与 [`docs/client-v2-api.md`](client-v2-api.md)（客户端 owner 维护）；仍不一致的按 §8 记录并要求实现方/文档方处理，**不要私自修改共享契约、实现或测试来迎合**。

---

*任务书结束。请在报告中逐项给出 PASS / FAIL / NOT RUN / BLOCKED 与可复核证据；感谢你的独立复测。*
