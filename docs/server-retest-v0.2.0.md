# Game Link（鸽链）v0.2.0 服务端 Linux 复测任务书（含 Windows 人工复核清单）

> **历史存档注记（v0.2.1 时添加，v0.2.2/v0.2.3/v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本任务书针对 **v0.2.0**（服务端 `0.2.0`、客户端/CLI `2.0.0`），现仅作历史基线及完整 v0.2 语义/脚本参考。v0.2.1/v0.2.2/v0.2.3 的任务书归档于 [`server-retest-v0.2.1.md`](server-retest-v0.2.1.md)、[`server-retest-v0.2.2.md`](server-retest-v0.2.2.md)、[`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)（v0.2.3 已由外部执行并交回 `retest-report-v0.2.3.md`）。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（当前任务书；A5 长压最高优先、A3 多轮完整 `-race` 回归、0.2.4 冒烟）与 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 下文正文保留 v0.2.0 原文。

> **交付对象**：能够登录/操作一台（或两台）Linux 测试机的测试 Agent 或工程师。
> **被测版本**：Game Link（鸽链）**`0.2.0`**（协议 `gamelink/2`；服务端 `0.2.0`、客户端核心/CLI `2.0.0`、桌面 `0.2.0`；配置与状态 `version: 2`）。
> **任务书日期**：2026-12-25。
> **前置历史**：v0.1.0 实机测试任务书 [`server-test-agent-brief.md`](server-test-agent-brief.md) 与 v0.1.1 复测任务书 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md) 均已归档为历史；其 `gamelink/1`、`GLI1` 邀请码、`ROOM_*`/房间/墓碑语义、v1 配置/状态**不适用于 v0.2.0**。本任务书可独立使用，不需要阅读先前对话；归档、命令、验收标准与报告格式均在下文给出。
>
> **为什么需要 Linux 复测（如实声明）**：v0.2.0 的开发与独立 QA 均在 Windows 开发机完成（Windows 可执行范围结论 PASS，见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) 与 [`release.md`](release.md)）。真实 Linux 上的 Docker 8443/udp、systemd 443/udp、`go test -race`、Unix 属主保留测试、非 Windows 客户端测试回退分支以及 Linux 上的全量测试套件**尚未实跑**。在外部 Linux 测试报告交回并复核前，任何文档/发布说明都不得把这些项写成实机已通过。本任务书要求逐项记录 **PASS / FAIL / NOT RUN** 与证据，不得预填结论。

---

## 1. 任务目标与范围

在真实 Linux 主机上验证 v0.2.0 的：

1. **源码构建与全量测试在 Linux 可运行**：`gofmt`/`vet`/`go test ./...`、`go test -race`、`server` 的 Unix 属主保留测试、非 Windows `client` 测试回退分支、渲染路径与平台无关。
2. **v0.2.0 新语义**：持久化网络与服务端重启恢复、房主离线/重连/接管、显式删除网络；四级角色与服务端强制（原始协议 + 客户端）；每成员独立邀请码（替换/撤销/失效/过期/可见性/明文边界/历史上限 128/TTL：房主与管理员 1/3/7 日/长期、玩家固定 600 秒）；设备指纹绑定唯一/永久拉黑（换码不解除）/重启保留/跨网络隔离/客户端指纹变化终态；多所有者 TCP/UDP 中继（房主/管理员/玩家 tunn​el、任一成员作请求者、`route_id`/`flow_id` 逐跳改写与隔离、锁定/配额/离线重置码）；管理员锁/房主锁/解锁规则；玩家 2 条配额（降级保留最新 2 条、删除后恢复）；访客保留；昵称/设备名；托盘批量开关不绕过；旧版不兼容（`GLI1`、v1 配置/状态、旧 ALPN/HELLO/数据报）。
3. **部署实机路径**：Docker/Compose 默认 **8443/udp**（非 root、只读、host 网络、无任何 capability、`init --listen 0.0.0.0:8443`、`healthcheck`、`state_file` v2 落盘/重启、优雅停机、备份恢复、v0.1.x→v0.2.0 全新初始化升级）与原生/systemd 默认 **443/udp**（`CAP_NET_BIND_SERVICE` ambient、`ProtectSystem=strict`、`StateDirectory`、`healthcheck`、持久化/重启、全新初始化升级）。
4. **条件项**：从另一台外网主机验证 UDP 端口可达/其他端口不可达（无第二台外网主机则 `NOT RUN`）。
5. **附：Windows 人工复核清单**（若测试方同时能访问可交互 Windows 桌面会话，按 §9 复核真实 WebView2/托盘/关闭弹窗/OS 关机；纯 Linux 测试方可标 `NOT RUN（无 Windows 桌面）`，但需在报告中原样列出未做项）。

**不在本任务范围**：修改产品源码/测试/部署模板以“让测试通过”（发现缺陷只记录与报告，不私改实现；可在临时副本做诊断）；真实生产服务器/真实用户数据/真实硬件指纹标识；代码签名、SmartScreen 绕过、第三方供应链审计。

---

## 2. 测试对象、版本与完整性校验

### 2.1 固定版本

- 版本：`v0.2.0`；协议 `gamelink/2`。
- 期望版本字符串：`gamelink-server version` → `gamelink-server 0.2.0 (protocol v2)`；`gamelink-client --version` → `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`；桌面 PE `0.2.0`/`0.2.0.0`。
- 关键源码落点（用于定位问题，不需要修改）：`pkg/protocol/{roles,nickname,errors,keys,limits,messages,datagram}.go`、`pkg/config/state.go`、`pkg/invite/invite.go`、`server/{network,member,invite,tunnel,state,relay,udp,owner,deploy_test}.go`、`client/{fingerprint_windows,fingerprint_other,manager_ops,manager_tunnels,relay,relay_session,store}.go`、`cmd/gamelink-client/main.go`、`cmd/gamelink-server/main.go`、`deploy/{Dockerfile,docker-compose.yml,gamelink-server.service,server.example.json}`、`desktop/{live_backend,tray_windows,shutdown_windows,shell/close}.go`、`tests/qa_*_test.go`。

### 2.2 源码归档与校验（以交付的 `SHA256SUMS` 为准）

- 被测对象是随 Release 附件交付的源码归档（`game-link-v0.2.0-source.tar.gz` 与/或 `.zip`，实际文件名以交付为准；顶层目录 `game-link-0.2.0/`）与同批交付的 `SHA256SUMS`。**归档自身的 SHA-256 不内嵌在文档中**，一律以 `SHA256SUMS` 为准；若两者不一致，立即停止测试并报告交付方，不要自行“忽略校验”继续。
- 在测试机上把交付物放入受保护的 `$WORK`（建议 `umask 022` 解压得到普通用户可读源码；**凭据另放 `$SECRETS`，权限 700**）：

```bash
set -euo pipefail
WORK="${WORK:-$HOME/gl-retest-v020}"        # 测试工作区（自定，勿写进交付文档）
SECRETS="$WORK/secrets"
mkdir -p "$WORK" "$SECRETS"; chmod 700 "$SECRETS"
# 把交付的源码归档与 SHA256SUMS 放到 $WORK 后：
cd "$WORK"
sha256sum -c SHA256SUMS 2>&1 | tee "$WORK/sha256sums-check.log"
# 以上必须全部 OK（GameLink.exe 若不在本机可只核对交付给 Linux 的源码归档行；不要伪造缺失文件）
tar -xzf game-link-v0.2.0-source.tar.gz      # 或解压 .zip 到 $WORK；应得到 $WORK/game-link-0.2.0
ls -la "$WORK/game-link-0.2.0"
```

- 摘要核对：归档解压后确认存在 `go.mod`、`pkg/`、`server/`、`client/`、`cmd/`、`tests/`、`deploy/`、`desktop/`、`docs/protocol.md`、`docs/release-v0.2.0.md`、`docs/server-retest-v0.2.0.md`；无 `.git/`、`.tools/`、`node_modules/`、`dist/*.exe`、真实配置/证书/密钥/状态（`server.json` 仅 `deploy/server.example.json`，`secrets.*` 不应存在）。记录 `find "$WORK/game-link-0.2.0" -name .git -o -name '*.pem' -o -name 'secrets.*' -o -name 'state.json'` 的输出（应为空或仅文档示例）。
- 记录测试环境：`uname -a`、`cat /etc/os-release`、`go version`、`gcc --version`（若有）、`docker version`/`docker compose version`、`systemctl --version`、`ip -V`/`ss -V`、是否 root/sudo、是否具备第二台外网主机。写进报告 §2。

### 2.3 安全规则与操作边界（必须遵守）

1. **只用合成数据**：测试用 `init` 现场生成的建房密钥、证书、`GLI2` 邀请码、设备指纹与回显载荷全部属于临时测试凭据；**不要**使用任何真实服务器地址、真实密钥、生产邀请码、真实用户数据或真实硬件序列号。本任务书中的地址全部是回环（`127.0.0.1`、`127.77.x.y`）或 `<...>` 占位符。
2. **凭据隔离**：`$SECRETS` 权限 `700`，其中所有输出文件以 `umask 077` 创建（`init.out`、邀请 JSON、host key 等）；不要把这些文件 `cat` 到公开日志、聊天群或最终报告。报告只记录**脱敏**的命令/退出码/错误码/断言结果/状态文件字段名（可记录哈希前缀或“存在且为 64 位 hex”）。
3. **只读源码**：在 `$WORK/game-link-0.2.0` 上构建与测试，不修改其中的产品/测试/部署文件。需要诊断变异时复制到临时目录（`$WORK/tmp/`）并在报告中注明；不得把临时修改当作交付物。
4. **清理**：测试结束停止自己启动的所有进程/容器/服务，删除 `$SECRETS` 中的临时密钥与邀请码、删除 `$WORK/run` 数据；保留脱敏日志与报告。不要在测试机上留下可公网访问的服务或 `ulimit`/防火墙永久放宽；Docker 测试后 `docker compose down`，systemd 测试后 `systemctl disable --now`（如为一次性测试机可按 §8 清理）。
5. **不要用 `gamelink-client` 的默认数据目录做联调**：所有 CLI 调用都显式 `--data-dir` 指向 `$WORK/run/...`；CLI 不会读取真实 `%APPDATA%`（Linux 默认 `~/.config/game-link`），但显式隔离可避免残留与歧义。
6. **单进程约束**：同一个 `--data-dir` 同一时刻只能有一个活动客户端进程。后台运行 `gamelink-client --data-dir D run ...` 时，不要再用同一个 `D` 执行任何一次性命令（`invite new`、`member role`、`tunnel ...`、`member list` 等）——那会以同一身份新建会话、接管并使运行中的会话进入 `REPLACED` 终态（并持久化到 `D/state.json`）。正确顺序：**先正常停止该目录的 `run` → 执行一次性命令 → 再启动 `run`**。不同数据目录（房主、成员、管理员）之间互不干扰；但 **Linux 单机所有 CLI 数据目录默认共享同一合成设备指纹（平台 + 主机名）**，因此同一网络内不能在同一主机上用多个 CLI 数据目录模拟不同成员（第二个导入会正确得到 `FINGERPRINT_IN_USE`）。详见 §5 的测试设计说明。

---

## 3. 环境要求与建议

| 用途 | 要求 |
|---|---|
| 阶段 A（源码/测试/CLI） | Linux x86_64 或 arm64；Go **1.27.5**（以归档 `go.mod` 为准，勿擅自升级）；`gcc`/libc 开发头（仅 `-race` 需要）；`python3`、`nc`（或 `socat`）、`jq`（推荐，用于解析 `--json`；没有可改用 `python3 -c` 或人工读取） |
| 阶段 B（Docker） | Docker Engine 20.10+ 与 Compose v2，可拉取 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`（或已配置可信镜像代理）；非 rootless 的常规 Docker 最佳；可 `sudo` 调整 `deploy/data` 属主/防火墙（测试机本地） |
| 阶段 C（systemd） | 带 systemd 的 Linux 主机、root/sudo、可用 `ss`、`ufw` 或 `nft`/`iptables`（本机验证不要求改公网防火墙）；可与阶段 B 同一测试机，但**先停 Docker 容器再测 systemd**（两者端口 8443/443 不冲突，但避免同时占用资源/混淆进程） |
| 阶段 D（外部可达性，条件） | 第二台位于外网的主机 + 测试机防火墙/云安全组控制权限；无则 `NOT RUN` |
| 阶段 W（Windows 人工，条件） | 可交互 Windows 10 2004+/11 桌面会话 + WebView2 Runtime；用于托盘/关闭弹窗等人工复核 |

> 资源/时间：完整 `go test ./...`（含 `tests/`，Windows 约 2 分钟；Linux 可能更久）、`-race` 约数分钟、`tests/ -count=2 -shuffle=on` 约数分钟；CLI E2E 含多次 1.1 秒间隔与重启等待，约 5–10 分钟；Docker/systemd 各约 15–30 分钟。请预留充足时间，不要以缩短等待代替断言（用轮询/超时）。

---

## 4. 阶段 A：源码构建、全量测试、竞态检测与 Unix 专项

工作目录 `$ROOT=$WORK/game-link-0.2.0`。所有命令请保存退出码与关键输出到 `$WORK/run/logs/`（脱敏）。

### A1. 版本与构建（P0）

```bash
cd "$ROOT"
go version                                   # 期望 go1.27.5
gofmt -l $(go list -f '{{.Dir}}' ./...)      # 期望无输出
go vet ./...                                 # 期望 exit 0
mkdir -p "$WORK/bin"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$WORK/bin/gamelink-server" ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o "$WORK/bin/gamelink-client" ./cmd/gamelink-client
"$WORK/bin/gamelink-server" version          # 期望：gamelink-server 0.2.0 (protocol v2)
"$WORK/bin/gamelink-client" --version        # 期望：gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)
"$WORK/bin/gamelink-server" --help | head -n 20
"$WORK/bin/gamelink-client" --help | head -n 30
```

记录：构建是否成功、版本字符串是否精确、帮助中的命令列表是否包含 `init/run/healthcheck/version` 与 `profile/host/network/member/invite/tunnel/preview/import/run`。可选：`strings "$WORK/bin/gamelink-server" | grep -F "$WORK"` 应无构建机路径残留（`-trimpath` 效应）。

### A2. 全量测试与独立 QA 套件（P0）

```bash
cd "$ROOT"
go test -count=1 ./... 2>&1 | tee "$WORK/run/logs/go-test-all.log"            # 期望 exit 0（pkg/server/client/cmd/tests 全部 ok）
go test -count=1 ./tests/ -v 2>&1 | tee "$WORK/run/logs/qa-tests-v.log"       # 记录 33 个顶层测试名与结果
go test ./tests/ -count=2 -shuffle=on 2>&1 | tee "$WORK/run/logs/qa-tests-shuffle.log"   # 期望 exit 0
```

> 说明：`tests/QA09_SourceCopyWithoutGit` 在无 `.tools/go` 的 Linux 环境可能按设计跳过并记录原因（Windows 专用 Go 包装脚本）；若跳过，请在报告注明，并用本任务书“归档本身无 `.git` 的干净解压副本上全量测试通过”作为替代证据。任何 FAIL 请保留完整失败输出（含测试名/子测试/时间）与复现命令；不要修改测试来消除失败。

### A3. 竞态检测与 Unix 属主保留测试（P0，需要 gcc/cgo）

```bash
cd "$ROOT"
sudo apt-get install -y gcc libc6-dev 2>/dev/null || true   # 按发行版；仅缺 C 工具链时
CGO_ENABLED=1 go test -race -count=1 ./... 2>&1 | tee "$WORK/run/logs/go-test-race.log"   # 期望 exit 0
# Unix 专属属主保留测试（root 与普通用户身份各跑一次；测试名以实际文件为准）：
sudo -E env "PATH=$PATH" go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-root.log"
go test ./server/ -run 'TestInit|TestPreserveOwner|TestOwner' -count=1 -v 2>&1 | tee "$WORK/run/logs/owner-tests-user.log"
```

记录：`-race` 是否有 DATA RACE/WARNING（任何 race 都是 P0 缺陷）；属主保留测试在 root 与普通用户下的通过/跳过/失败（若测试名不完全匹配，先 `go test ./server/ -list 'Init|Preserve|Owner'` 查看再运行；不得因未运行而写成通过）。若容器内无 systemd/无法 `sudo -E`，改用 `sudo env PATH="$(command -v go):$PATH" GOROOT="$(go env GOROOT)" GOPATH="$(go env GOPATH)" GOCACHE="$(go env GOCACHE)" go test ...`。

### A4. 真实二进制 CLI E2E（裸二进制，回环高位端口；P0）

> **测试设计（重要）**：Linux 上 `client` 的设备指纹是**仅测试用合成回退**（`gamelink/OS:平台 + 主机名`），同一主机上所有 CLI 数据目录得到**相同**指纹。房主不需要指纹，因此本阶段用“**房主数据目录 `host` + 单个成员数据目录 `member`**”即可在单机真实进程上验证：认证/TOFU、建房、邀请码替换/撤销/角色变更失效、访客拒绝、访客→管理员→玩家→访客、多隧道创建、房主锁、玩家配额（管理员建 3 条后降玩家）、访客保留、`FINGERPRINT_IN_USE`、踢出永久拉黑、持久化/服务端重启、房主离线/重连、真实退出不删网络、删除网络与拉黑清除。**多成员场景**（管理员锁玩家隧道、管理员不能管理管理员/房主、多所有者中继的“另一位成员作为请求者”、管理员的 1/3/7 日邀请与可见范围等）由 A2 中 Linux 上运行的 `tests/`（使用 `Options.FingerprintFunc` 注入互不相同的合成指纹与 `LoopbackBase` 独立回环段）与 `client/` 包测试覆盖——这是同一套产品代码在 Linux 上的真实执行。若测试环境允许为每个成员提供不同主机名（独立 UTS 命名空间/容器/多台机器），可按 A4 步骤复制多个成员目录并设置不同 hostname（例如 root 下用 `unshare --uts --fork bash -c 'hostname member-b; exec ...'`，每次调用设置同一 hostname；不可用则不做此项并注明），或直接用 `tests/` 覆盖结果。

**A4.0 环境与初始化**

```bash
ROOT="$WORK/game-link-0.2.0"; BIN="$WORK/bin"; BARE="$WORK/run/bare"
S="127.0.0.1:18443"
mkdir -p "$BARE/logs" "$BARE/relay" "$SECRETS/bare"; chmod 700 "$SECRETS/bare"
# 初始化（凭据只写入 $SECRETS/bare，umask 077）
( umask 077; cd "$BARE/relay"; "$BIN/gamelink-server" init \
    --config "$BARE/relay/server.json" --cert "$BARE/relay/certs/server.crt.pem" --key "$BARE/relay/certs/server.key.pem" \
    --state "$BARE/relay/state.json" --listen "$S" --server-name "Game Link Relay" \
    > "$SECRETS/bare/init.out" 2> "$BARE/logs/init.err" )
HOST_KEY=$(grep -oE 'glhost_[a-z0-9]+' "$SECRETS/bare/init.out" | head -n1)
FP=$(grep -oE '[0-9a-f]{64}' "$SECRETS/bare/init.out" | head -n1)
test "${#HOST_KEY}" -ge 59 && test "${#FP}" -eq 64 && echo "init secrets captured (not printed)"
# server.json 应含 "version": 2；记录字段名而不打印 host_public_key/私钥
jq '{version,listen,state_file,limits,rate_limits}' "$BARE/relay/server.json"
ls -l "$BARE/relay/certs"     # 私钥 0600、证书 0644（umask 影响下以实际为准，记录）
```

启动服务端（后台；stderr 日志脱敏保存）：

```bash
"$BIN/gamelink-server" run --config "$BARE/relay/server.json" --log-level info \
  > "$BARE/logs/relay.out" 2> "$BARE/logs/relay.err" &
echo $! > "$BARE/relay.pid"
sleep 1
"$BIN/gamelink-server" healthcheck --config "$BARE/relay/server.json"     # 期望 ok + exit 0
```

**A4.1 房主：TOFU、固定指纹、建房**

```bash
C="$BIN/gamelink-client"; H="$BARE/host"; M="$BARE/member"
"$C" --data-dir "$H" host add --server "$S" --host-key "$HOST_KEY" >/dev/null     # 期望 exit 0；仅掩码提示
"$C" --data-dir "$H" host trust --server "$S"          # 期望打印观察值并 exit 3（未发送任何凭据）
WRONG_FP=$(printf '0%.0s' {1..64})
"$C" --data-dir "$H" host trust --server "$S" --fingerprint "$WRONG_FP" --yes ; echo "wrong-fp exit=$?"   # 期望非 0、未固定
"$C" --data-dir "$H" --json host trust --server "$S" --fingerprint "$FP" --yes > "$BARE/logs/trust.json"   # 期望 confirmed=true, exit 0
"$C" --data-dir "$H" --json host create --server "$S" --name "Linux Retest" > "$BARE/host-create.json"
NID=$(jq -r .network_id "$BARE/host-create.json"); test "${#NID}" -eq 32
jq '{network_id,name,role,my_role,state,enabled,connected,host_online,loopback_ip}' "$BARE/host-create.json"
# 期望 role=host, my_role=1, state=online（命令期间）；命令退出后房主离线但网络已持久化。
"$C" --data-dir "$H" --json host networks --server "$S" | jq 'length'    # 期望 1
```

**A4.2 房主邀请码：每身份一张 active、TTL 限制、替换/撤销、明文只在本地**

```bash
"$C" --data-dir "$H" --json invite new --network "$NID" --ttl 1d > "$SECRETS/bare/h-inv-1.json"
CODE1=$(jq -r .code < "$SECRETS/bare/h-inv-1.json"); IID1=$(jq -r .invite_id < "$SECRETS/bare/h-inv-1.json")
jq '{inviter_role,inviter_type,ttl_seconds,expires_at,never_expires,status}' "$SECRETS/bare/h-inv-1.json"   # role=1, ttl=86400
# 房主不允许 600 秒档：
"$C" --data-dir "$H" invite new --network "$NID" --ttl 600 >/dev/null 2>"$BARE/logs/host-ttl600.err"; echo "host-ttl600 exit=$?"   # 期望非 0（INVITE_TTL_INVALID）；旧码仍有效
# 替换：新 3 日码使旧码 replaced（旧码对新加入 INVITE_INVALID）
"$C" --data-dir "$H" --json invite new --network "$NID" --ttl 3d > "$SECRETS/bare/h-inv-2.json"; CODE2=$(jq -r .code < "$SECRETS/bare/h-inv-2.json"); IID2=$(jq -r .invite_id < "$SECRETS/bare/h-inv-2.json")
"$C" --data-dir "$H" --json invite list --network "$NID" > "$BARE/logs/h-inv-list1.json"
jq '[.[]? | {inviter_type,inviter_role,ttl_seconds,status}]' "$BARE/logs/h-inv-list1.json"
# 期望：IID1 为 replaced、IID2 为 active；记录中应永不含 code/密钥/key_hash 字段（在原始 JSON 文本中 grep -Ei 'key_hash|"code"|key"' 应无命中）
grep -Eic 'key_hash|"code"|"key"' "$BARE/logs/h-inv-list1.json" || true   # 期望 0
"$C" --data-dir "$H" --json invite revoke --network "$NID" --invite "$IID2" > "$BARE/logs/h-revoke.json"; jq '{status,invalid_reason}' "$BARE/logs/h-revoke.json"   # revoked/revoked
"$C" --data-dir "$H" --json invite new --network "$NID" --ttl 1d > "$SECRETS/bare/h-inv-3.json"; CODE3=$(jq -r .code < "$SECRETS/bare/h-inv-3.json"); IID3=$(jq -r .invite_id < "$SECRETS/bare/h-inv-3.json")
```

**A4.3 成员导入：一律访客、旧 `GLI1` 拒绝、访客无权限**

```bash
"$C" --data-dir "$M" --json import "$CODE1" >/dev/null 2>"$BARE/logs/old-code.err"; echo "old-code exit=$?"   # 期望非 0；错误 INVITE_INVALID（已被替换）
"$C" --data-dir "$M" --json import "$CODE2" >/dev/null 2>"$BARE/logs/revoked-code.err"; echo "revoked exit=$?"  # 期望非 0；INVITE_INVALID
"$C" --data-dir "$M" --json import "$CODE3" > "$SECRETS/bare/member-import.json"; MID=$(jq -r .my_member_id < "$SECRETS/bare/member-import.json")
jq '{role,my_role,my_member_id,loopback_ip,state,connected,host_online}' "$SECRETS/bare/member-import.json"    # member, 4, 已分配回环 IP
# 旧 GLI1 码（运行时合成，仅用于验证版本拒绝）：
OLD_CODE="GLI1-$(printf 'aaaaa-%.0s' {1..10})aaaaa"
"$C" --data-dir "$BARE/no-such" --json import "$OLD_CODE" >/dev/null 2>"$BARE/logs/gli1.err"; echo "gli1 exit=$?"   # 期望非 0；INVITE_VERSION_UNSUPPORTED；不创建档案
# 访客拒绝矩阵（都在不启动 run 的前提下由客户端预检/服务端拒绝）：
"$C" --data-dir "$M" --json invite new --network "$NID" --ttl 600 >/dev/null 2>"$BARE/logs/g-inv.err"; echo "guest-invite exit=$?"      # 期望 FORBIDDEN
"$C" --data-dir "$M" --json tunnel create --network "$NID" --service-id a000000000000001 --name G-TCP --protocol tcp --local-port 39001 --external-port 39001 >/dev/null 2>"$BARE/logs/g-tun.err"; echo "guest-tunnel exit=$?"   # 期望 FORBIDDEN
"$C" --data-dir "$M" member role --network "$NID" --member "$MID" --role admin >/dev/null 2>"$BARE/logs/g-role.err"; echo "guest-role exit=$?"   # 期望 FORBIDDEN
"$C" --data-dir "$M" --json invite list --network "$NID" > "$BARE/logs/g-inv-list.json"; cat "$BARE/logs/g-inv-list.json"   # 期望空列表（访客仅自己的记录，当前为空）
```

> 若 `import` 的错误文本/退出码与预期不同，请记录完整 `stderr` 与 `code`（`--json` 时 `error.code`）。期望错误码见 [FAQ C11](faq.md) 与 [protocol.md](protocol.md) 第 8 节。

**A4.4 访客 → 管理员：管理员可生成长期码；成员自己的邀请码替换/撤销与同指纹唯一**

```bash
# 以下 M 即成员数据目录（提升为管理员后仍用同一目录；不另建管理员目录）
"$C" --data-dir "$H" --json member role --network "$NID" --member "$MID" --role admin > "$BARE/logs/promote-admin.json"
jq '.snapshot.members[] | select(.member_id=="'"$MID"'") | {role,online}' "$BARE/logs/promote-admin.json"    # role=2
"$C" --data-dir "$M" --json invite new --network "$NID" --ttl 7d > "$SECRETS/bare/m-inv-a.json"; MCODE_A=$(jq -r .code < "$SECRETS/bare/m-inv-a.json"); jq '{inviter_role,ttl_seconds}' "$SECRETS/bare/m-inv-a.json"   # inviter_role=2, 604800
"$C" --data-dir "$M" --json invite new --network "$NID" --ttl 1d > "$SECRETS/bare/m-inv-b.json"; MCODE_B=$(jq -r .code < "$SECRETS/bare/m-inv-b.json"); MIID_B=$(jq -r .invite_id < "$SECRETS/bare/m-inv-b.json")
# 管理员不能用 600 秒档：
"$C" --data-dir "$M" invite new --network "$NID" --ttl 600 >/dev/null 2>"$BARE/logs/a-ttl600.err"; echo "admin-ttl600 exit=$?"   # 期望非 0 INVITE_TTL_INVALID
# 旧码 A 被替换 → 用受限的第二个数据目录 M2 导入应得到 INVITE_INVALID（先于指纹检查）；B 有效但同主机同指纹 → FINGERPRINT_IN_USE
M2="$BARE/member-second"
"$C" --data-dir "$M2" --json import "$MCODE_A" >/dev/null 2>"$BARE/logs/m2-old.err"; echo "replaced exit=$?"   # 期望 INVITE_INVALID
"$C" --data-dir "$M2" --json import "$MCODE_B" >/dev/null 2>"$BARE/logs/m2-inuse.err"; echo "inuse exit=$?"     # 期望 FINGERPRINT_IN_USE；M2 不应创建网络档案
test ! -f "$M2/config.json" || jq '.networks | length' "$M2/config.json"   # 期望 0 或文件不存在
"$C" --data-dir "$M" --json invite list --network "$NID" > "$BARE/logs/m-inv-list.json"; jq '[.[]? | {inviter_type,inviter_role,ttl_seconds,status,invalid_reason}]' "$BARE/logs/m-inv-list.json"   # 看到自己的全部历史：A replaced、B active
"$C" --data-dir "$M" --json invite revoke --network "$NID" --invite "$MIID_B" > "$BARE/logs/m-revoke.json"; jq '{status,invalid_reason}' "$BARE/logs/m-revoke.json"   # revoked/revoked
"$C" --data-dir "$M2" --json import "$MCODE_B" >/dev/null 2>"$BARE/logs/m2-revoked.err"; echo "revoked2 exit=$?"   # 期望 INVITE_INVALID
"$C" --data-dir "$M" --json invite new --network "$NID" --ttl 7d > "$SECRETS/bare/m-inv-c.json"; MCODE_C=$(jq -r .code < "$SECRETS/bare/m-inv-c.json")
```

> 记录：`invite list` 的原始 JSON/明文输出中**不得出现** `code`/`key_hash`/密钥字段；只有 `invite new`/`invite show` 返回持有人自己的 `code`。`status` 取值 `active/replaced/revoked/expired/invalid`；`invalid_reason` 为 `replaced/revoked/expired/role_changed/inviter_removed`（active 时省略）。

**A4.5 管理员自建隧道、房主锁（host 级）与管理员不能解除房主锁**

```bash
# 管理员建 3 条隧道（跨秒，保证配额排序确定）；外端口 39021/39022/39023，本地回显后端同端口（见 A4.6）
for i in 1 2 3; do
  sleep 1.1
  "$C" --data-dir "$M" --json tunnel create --network "$NID" --service-id "c00000000000000$i" --name "M-TCP-$i" --protocol tcp --local-port "3902$i" --external-port "3902$i" > "$BARE/logs/m-create-$i.json"
done
"$C" --data-dir "$H" --json tunnel list --network "$NID" > "$BARE/logs/tunnels-admin.json"
jq '[.[]? | {service_id,owner_type,owner_id,enabled,online,quota_disabled,guest_retained,lock}]' "$BARE/logs/tunnels-admin.json"
# 期望 3 条 owner_type=member、owner_id=MID、enabled=true、quota_disabled=false/guest_retained=false；online 取决于所有者是否在线（此时 M 无 run，应为 false）
# 房主锁管理员的一条（host 级）：
"$C" --data-dir "$H" --json tunnel lock --network "$NID" --service c000000000000001 > "$BARE/logs/host-lock1.json"
jq '.snapshot.tunnels[] | select(.service_id=="c000000000000001") | {enabled,online,lock}' "$BARE/logs/host-lock1.json"    # lock.level=host, actor_role=1；enabled 仍 true；online=false
# 管理员所有者尝试启用被房主锁的隧道：TUNNEL_LOCKED；尝试解锁：FORBIDDEN；停用允许（锁仍在）：
"$C" --data-dir "$M" tunnel enable --network "$NID" --service c000000000000001 >/dev/null 2>"$BARE/logs/m-enable-locked.err"; echo "enable-locked exit=$?"     # 期望 TUNNEL_LOCKED
"$C" --data-dir "$M" tunnel unlock --network "$NID" --service c000000000000001 >/dev/null 2>"$BARE/logs/m-unlock-hostlock.err"; echo "unlock-hostlock exit=$?"   # 期望 FORBIDDEN
"$C" --data-dir "$M" --json tunnel disable --network "$NID" --service c000000000000001 > "$BARE/logs/m-disable-locked.json"; jq '.snapshot.tunnels[] | select(.service_id=="c000000000000001") | {enabled,lock}' "$BARE/logs/m-disable-locked.json"   # enabled=false, lock.level=host
"$C" --data-dir "$M" tunnel enable --network "$NID" --service c000000000000001 >/dev/null 2>"$BARE/logs/m-enable-locked2.err"; echo "enable-locked2 exit=$?"   # 仍 TUNNEL_LOCKED
"$C" --data-dir "$H" --json tunnel unlock --network "$NID" --service c000000000000001 > "$BARE/logs/host-unlock1.json"; jq '.snapshot.tunnels[] | select(.service_id=="c000000000000001") | {enabled,lock,online}' "$BARE/logs/host-unlock1.json"   # lock=null, enabled=false（不自动恢复）
"$C" --data-dir "$M" --json tunnel enable --network "$NID" --service c000000000000001 > "$BARE/logs/m-reenable1.json"; jq '.snapshot.tunnels[] | select(.service_id=="c000000000000001") | {enabled,lock,online}' "$BARE/logs/m-reenable1.json"   # enabled=true, lock=null, online 取决于所有者在线
```

**A4.6 降级为玩家：配额保留最新 2 条、超额强制离线但保留 enabled、删除后恢复；角色变更使自己的邀请失效；玩家固定 600 秒**

```bash
# 先做：管理员降为玩家（host 一次性命令；此时 M 没有后台 run，安全）
"$C" --data-dir "$H" --json member role --network "$NID" --member "$MID" --role player > "$BARE/logs/demote-player.json"
"$C" --data-dir "$H" --json tunnel list --network "$NID" > "$BARE/logs/tunnels-player.json"
jq -r 'sort_by(.service_id) | .[]? | [.service_id, (if .quota_disabled then "quota_disabled" else "ok" end), (.enabled|tostring), (.online|tostring)] | @tsv' "$BARE/logs/tunnels-player.json"
# 期望（按 16 进制 service_id 排序）：c...001（最早创建）quota_disabled=true 且 enabled=true；c...002、c...003 无配额禁用且 enabled=true；M 未在线故 online=false。
# 玩家自己的邀请码已变 invalid/role_changed；本地明文清除；可新建 600 秒码；不能再建 7 日码：
"$C" --data-dir "$M" --json invite list --network "$NID" > "$BARE/logs/m-inv-list2.json"; jq '[.[]? | {ttl_seconds,status,invalid_reason}]' "$BARE/logs/m-inv-list2.json"   # C: invalid + role_changed；A/B: replaced/revoked（终态）
"$C" --data-dir "$M" invite new --network "$NID" --ttl 7d >/dev/null 2>"$BARE/logs/m-7d-after-demote.err"; echo "player-7d exit=$?"        # 期望 INVITE_TTL_INVALID
"$C" --data-dir "$M" --json invite new --network "$NID" --ttl 600 > "$SECRETS/bare/m-inv-600.json"; jq '{inviter_role,ttl_seconds,status}' "$SECRETS/bare/m-inv-600.json"   # inviter_role=3, ttl_seconds=600
"$C" --data-dir "$M" invite new --network "$NID" --ttl 0 >/dev/null 2>"$BARE/logs/m-never.err"; echo "player-never exit=$?"              # 期望 INVITE_TTL_INVALID（never 仅房主/管理员）
# 启用超额者 / 创建第 4 条：QUOTA_EXCEEDED
"$C" --data-dir "$M" tunnel enable --network "$NID" --service c000000000000001 >/dev/null 2>"$BARE/logs/m-enable-quota.err"; echo "enable-quota exit=$?"   # QUOTA_EXCEEDED
"$C" --data-dir "$M" --json tunnel create --network "$NID" --service-id c000000000000004 --name M-TCP-4 --protocol tcp --local-port 39024 --external-port 39024 >/dev/null 2>"$BARE/logs/m-create-4.err"; echo "create-4 exit=$?"   # QUOTA_EXCEEDED
# 删除最新的一条（c...003）→ 剩余 2 条：旧超额者 c...001 的 quota_disabled 清除（仍 enabled=true，上线后应可路由）
"$C" --data-dir "$M" --json tunnel delete --network "$NID" --service c000000000000003 > "$BARE/logs/m-delete-3.json"
"$C" --data-dir "$H" --json tunnel list --network "$NID" > "$BARE/logs/tunnels-after-delete.json"; jq '.[]? | select(.service_id=="c000000000000001" or .service_id=="c000000000000002") | {service_id,enabled,quota_disabled,online,lock}' "$BARE/logs/tunnels-after-delete.json"   # 两条均 quota_disabled=false, enabled=true
# 至此网络内只剩玩家 M 的两条隧道（c...001、c...002）；房主自有隧道 H-TCP 将在 A4.8 创建。管理员锁玩家隧道、管理员不能管理管理员/房主等跨成员边界由 Linux 上运行的 tests/（A2：qa_locks_quota_test.go、qa_permissions_test.go）验证。
```

**A4.7 访客保留：降为访客后强制停用、仅可删除、一切启停/改参数 `TUNNEL_RETAINED`、房主不能锁保留隧道**

```bash
"$C" --data-dir "$H" --json member role --network "$NID" --member "$MID" --role guest > "$BARE/logs/demote-guest.json"
"$C" --data-dir "$H" --json tunnel list --network "$NID" > "$BARE/logs/tunnels-guest.json"; jq '.[]? | {service_id,enabled,online,quota_disabled,guest_retained,lock}' "$BARE/logs/tunnels-guest.json"   # c...001 与 c...002：guest_retained=true, enabled=false, online=false, quota_disabled=false
"$C" --data-dir "$M" tunnel enable --network "$NID" --service c000000000000002 >/dev/null 2>"$BARE/logs/g-enable.err"; echo "guest-enable exit=$?"     # TUNNEL_RETAINED
"$C" --data-dir "$M" tunnel disable --network "$NID" --service c000000000000002 >/dev/null 2>"$BARE/logs/g-disable.err"; echo "guest-disable exit=$?"   # TUNNEL_RETAINED（停用也拒）
"$C" --data-dir "$M" tunnel update --network "$NID" --service c000000000000002 --name Change --protocol tcp --local-port 39022 --external-port 39022 >/dev/null 2>"$BARE/logs/g-update.err"; echo "guest-update exit=$?"   # TUNNEL_RETAINED
"$C" --data-dir "$H" tunnel lock --network "$NID" --service c000000000000002 >/dev/null 2>"$BARE/logs/h-lock-retained.err"; echo "host-lock-retained exit=$?"   # FORBIDDEN（访客保留隧道不能锁）
"$C" --data-dir "$M" --json tunnel delete --network "$NID" --service c000000000000002 > "$BARE/logs/m-delete-retained.json"    # 访客可删自己保留的
"$C" --data-dir "$H" --json tunnel delete --network "$NID" --service c000000000000001 > "$BARE/logs/h-delete-retained.json"    # 房主/管理员可删访客保留的
"$C" --data-dir "$H" --json tunnel list --network "$NID" | jq 'length'    # 0 条（若输出为对象则看 .tunnels|length）
"$C" --data-dir "$H" --json member role --network "$NID" --member "$MID" --role admin > "$BARE/logs/restore-admin.json"   # 升回管理员（不自动恢复隧道；已全部删除）
```

> 说明：房主把管理员降为访客后，该成员即使升回管理员，旧隧道不会自动恢复启用（本步骤已删除则无需断言）；升回后管理员可重新创建隧道。完整“升回玩家不自动启用”的场景由 `tests/qa_locks_quota_test.go` 在 Linux 运行覆盖。

**A4.8 房主自有隧道、房主离线/重连、真实退出不删网络、服务端重启恢复（真实回环数据面）**

```bash
# 1) 房主建一条自有 TCP 隧道（本地回显后端 127.0.0.1:39050）；成员此时为管理员（可作请求者）
"$C" --data-dir "$H" --json tunnel create --network "$NID" --service-id d000000000000001 --name H-TCP --protocol tcp --local-port 39050 --external-port 39050 > "$BARE/logs/h-create.json"
"$C" --data-dir "$H" --json invite new --network "$NID" --ttl 7d > "$SECRETS/bare/h-inv-final.json"; CODE_FINAL=$(jq -r .code < "$SECRETS/bare/h-inv-final.json")
# 2) 启动一个只绑定回环的 TCP 回显后端（python3 简版；若已有 socat/ncat 可替换），监听 127.0.0.1:39050：
python3 - <<'PY' > "$BARE/logs/echo-tcp.log" 2>&1 &
import socket,threading
s=socket.socket(); s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1); s.bind(("127.0.0.1",39050)); s.listen(16)
def h(c):
    try:
        while True:
            d=c.recv(65536)
            if not d: break
            c.sendall(d)
    finally: c.close()
while True:
    c,_=s.accept(); threading.Thread(target=h,args=(c,),daemon=True).start()
PY
echo $! > "$BARE/echo-tcp.pid"
# 3) 成员 run（管理员身份；成员数据目录 M）与房主 run 各在自己的数据目录，先后启动：
"$C" --data-dir "$M" run --network "$NID" > "$BARE/logs/member-run.log" 2>&1 & echo $! > "$BARE/member-run.pid"
sleep 2
"$C" --data-dir "$H" run --network "$NID" > "$BARE/logs/host-run.log" 2>&1 & echo $! > "$BARE/host-run.pid"
sleep 3
# 4) 经成员本机回环映射访问房主隧道（成员客户端是请求者）：期望回显
printf 'hello-v020\n' | timeout 5 nc 127.77.0.1 39050 > "$BARE/logs/echo-before.txt"; cat "$BARE/logs/echo-before.txt"   # 期望 hello-v020
# 5) 房主离线：正常停止房主 run（SIGINT）；成员继续保持在线且自有/他人隧道规则不变
kill -INT "$(cat "$BARE/host-run.pid")"; wait "$(cat "$BARE/host-run.pid")" 2>/dev/null || true
sleep 2
if printf 'x\n' | timeout 3 nc 127.77.0.1 39050 >/dev/null 2>&1; then echo "UNEXPECTED: echo reachable while host offline"; else echo "OK: host tunnel unreachable while host offline"; fi
grep -E '房主(离线|已离线)|host.*offline|host_online' "$BARE/logs/member-run.log" | tail -n 5 || tail -n 15 "$BARE/logs/member-run.log"
# 期望成员状态仍在线、出现“房主离线：成员自有隧道仍可用”类提示；成员进程未退出、未 REPLACED/KICKED/NETWORK_DELETED
test -d "/proc/$(cat "$BARE/member-run.pid")" && echo "member still running"
# 6) 房主重连（重新 run 同一网络；成员无需重启/重新加入）：
"$C" --data-dir "$H" run --network "$NID" > "$BARE/logs/host-run2.log" 2>&1 & echo $! > "$BARE/host-run2.pid"
sleep 4
printf 'hello-again\n' | timeout 5 nc 127.77.0.1 39050 > "$BARE/logs/echo-after.txt"; cat "$BARE/logs/echo-after.txt"   # 期望 hello-again
# 7) 服务端重启：优雅 SIGTERM → 检查 v2 状态文件与退出码；重启后客户端自动重连恢复，无需重新导入
kill -TERM "$(cat "$BARE/relay.pid")"; for i in $(seq 1 20); do kill -0 "$(cat "$BARE/relay.pid")" 2>/dev/null || break; sleep 0.5; done
wait "$(cat "$BARE/relay.pid")" 2>/dev/null; echo "relay exit=$?"   # 期望 0（或记录实际退出码；非 0 为失败）
ls -l "$BARE/relay/state.json"                                      # 期望存在、权限 600、属主为运行用户
jq '{version, networks: (.networks | map({network_id, name, host_profile: (.host_profile|{device_name, nickname}), members: (.members | map({member_id, role, device_name, has_fp: (.fingerprint_hash|length>0), has_pub: (.device_public_key|length>0), has_nick: has("nickname")})), tunnels: (.tunnels | map({service_id, owner_type, enabled, has_lock: has("lock"), quota_disabled: (.quota_disabled // false), guest_retained: (.guest_retained // false)})), invites: (.invites | map({inviter_type, inviter_role, ttl_seconds, status, invalid_reason, has_hash: (.key_hash|length>0)})), bans: (.banned_fingerprints|length)}))}' "$BARE/relay/state.json" | tee "$BARE/logs/state-summary.json"
# 断言：version=2；networks 长度为 1（NID）；members 中 MID role=2（管理员）、has_fp=true、has_pub=true、has_nick 视昵称设置；tunnel 持久化的 online 字段不出现（或为 false）；invites 每条 has_hash=true；
# 明文边界：state.json 原文中不得出现完整邀请码（"GLI2-" 前缀）或任何 house 密钥（"glhost_"）或 "PRIVATE KEY" 或测试载荷 "hello-v020"/"hello-again"：
grep -Eac 'GLI2-[a-z0-9]{5}|glhost_[a-z0-9]|PRIVATE KEY|hello-v020|hello-again' "$BARE/relay/state.json" || true   # 期望 0
sha256sum "$BARE/relay/state.json" > "$BARE/logs/state.sha"
# 8) 重启服务端（同一状态文件/端口/证书），等待客户端自动重连（最多 ~20 秒轮询回显）：
"$BIN/gamelink-server" run --config "$BARE/relay/server.json" --log-level info > "$BARE/logs/relay2.out" 2> "$BARE/logs/relay2.err" & echo $! > "$BARE/relay.pid"
for i in $(seq 1 30); do if printf 'after-restart\n' | timeout 2 nc 127.77.0.1 39050 2>/dev/null | grep -q after-restart; then echo "echo after restart OK at try $i"; break; fi; sleep 1; done | tee "$BARE/logs/after-restart.txt"
grep -q 'echo after restart OK' "$BARE/logs/after-restart.txt"   # 期望成功
grep -Ei 'error|REPLACED|KICKED|NETWORK_DELETED|terminal' "$BARE/logs/member-run.log" "$BARE/logs/host-run2.log" | tail -n 10 || true   # 期望无终态/无致命 error（正常重连提示不算失败）
# 9) 停止各 run（正常 SIGINT），之后再做一次性检查；成员数据目录与房主数据目录各自无并发进程：
kill -INT "$(cat "$BARE/host-run2.pid")" "$(cat "$BARE/member-run.pid")" 2>/dev/null || true; sleep 1
"$C" --data-dir "$H" --json member list --network "$NID" > "$BARE/logs/members-after-restart.json"; jq '.[]? | {member_id,role,online}' "$BARE/logs/members-after-restart.json"   # MID role=2；offline 取决于 M run 已停
"$C" --data-dir "$H" --json tunnel list --network "$NID" > "$BARE/logs/tunnels-after-restart.json"; jq '.[]? | {service_id,owner_type,enabled,lock,quota_disabled,guest_retained}' "$BARE/logs/tunnels-after-restart.json"   # H-TCP 仍在；锁/配额/保留标记与重启前一致
```

> 若 `nc` 不可用，可用 `python3 -c 'import socket; s=socket.create_connection(("127.77.0.1",39050),timeout=5); s.sendall(b"hello\n"); print(s.recv(100))'`。UDP 数据面在 A2 的 `tests/qa_relay_test.go`/`qa_locks_quota_test.go` 中于 Linux 覆盖；若环境允许且想用 CLI 额外验证 UDP，需要至少两个成员数据目录（见 §4 末尾说明）与 UDP 回显后端，非必需。

**A4.9 踢出（移出）：指纹永久拉黑、换码不解除、重启后仍拒绝、删除网络清除封禁**

```bash
# 成员当前为管理员（A4.7 末已升回 admin），且无后台 run。先让成员持有一张 active 的管理员邀请码（用于验证被踢后 invalid/inviter_removed）：
"$C" --data-dir "$M" --json invite new --network "$NID" --ttl 7d > "$SECRETS/bare/m-inv-prekick.json"; jq '{inviter_role,ttl_seconds,status}' "$SECRETS/bare/m-inv-prekick.json"   # inviter_role=2, 604800, active
# 房主生成一张新码（替换上一张房主码；用于对照：被踢后换新码仍不能解除拉黑）：
"$C" --data-dir "$H" --json invite new --network "$NID" --ttl 7d > "$SECRETS/bare/h-inv-pre-kick.json"; jq '{status,ttl_seconds}' "$SECRETS/bare/h-inv-pre-kick.json"   # active 7d
"$C" --data-dir "$H" --json member kick --network "$NID" --member "$MID" > "$BARE/logs/kick.json"
jq '{members: (.snapshot.members | map({member_id,role})), tunnel_ids: (.snapshot.tunnels | map(.service_id))}' "$BARE/logs/kick.json"
# 期望：MID 不在 members；其全部自有隧道已删除（隧道仅剩房主 H-TCP）；其作为邀请者的 active 码失效（由房主视角 invite list 验证）
"$C" --data-dir "$H" --json invite list --network "$NID" > "$BARE/logs/h-inv-list-kick.json"; jq '[.[]? | {inviter_type,inviter_role,ttl_seconds,status,invalid_reason}]' "$BARE/logs/h-inv-list-kick.json"   # 管理员刚才的 7d 码应 invalid/inviter_removed；其余为其之前已 revoked/invalid 的历史；房主码 active/replaced 等
# 被踢设备（同数据目录 M）用新的有效房主码重新导入 → DEVICE_BANNED（不应进入网络）
"$C" --data-dir "$H" --json invite new --network "$NID" --ttl 7d > "$SECRETS/bare/h-inv-after-kick.json"; CODE_AFTER_KICK=$(jq -r .code < "$SECRETS/bare/h-inv-after-kick.json")
"$C" --data-dir "$M" --json import "$CODE_AFTER_KICK" >/dev/null 2>"$BARE/logs/m-banned2.err"; echo "banned-after-new-code exit=$?"   # 期望非 0、错误码 DEVICE_BANNED（若该旧数据目录先报本地终态 KICKED/NEEDS_INVITE，记录实际错误码，并以随后的 M3 新目录结果为准）
# 重启服务端（SIGTERM → run），确认拉黑持久；新数据目录 M3（同主机同指纹）用当前有效房主码仍被拒：
kill -TERM "$(cat "$BARE/relay.pid")"; sleep 2
jq '{version, bans: (.networks[] | select(.network_id=="'"$NID"'") | .banned_fingerprints | map({has_fp:(.fingerprint_hash|length>0), reason, former_member_id, banned_at}))}' "$BARE/relay/state.json"   # 期望 1 条指纹封禁记录，reason=kicked，former_member_id 为旧 MID；原始分量不存在
"$BIN/gamelink-server" run --config "$BARE/relay/server.json" --log-level info > "$BARE/logs/relay3.out" 2> "$BARE/logs/relay3.err" & echo $! > "$BARE/relay.pid"; sleep 1
"$BIN/gamelink-server" healthcheck --config "$BARE/relay/server.json"   # exit 0
M3="$BARE/member-third"
"$C" --data-dir "$M3" --json import "$CODE_AFTER_KICK" >/dev/null 2>"$BARE/logs/m3-banned.err"; echo "banned-after-restart exit=$?"   # 期望 DEVICE_BANNED（重启后拉黑仍在；新数据目录同指纹也被拉黑）
"$C" --data-dir "$M3" --json invite list --network "$NID" >/dev/null 2>&1 || true   # 新目录无成员身份，无记录
```

> 注：被踢设备的本地旧状态应为 `KICKED`（可查看 `$M/state.json` 的 `terminals` 字段；不含密钥）；`import` 新码时报 `DEVICE_BANNED`（旧成员记录已删，且 `CODE_AFTER_KICK` 是房主随后生成的有效码）。若测试环境有独立主机名/容器，可用**不同指纹**的新成员 + 同一张 `CODE_AFTER_KICK` 成功加入为访客，证明拉黑按指纹而非邀请码；单机可用 `tests/qa_fingerprint_test.go` 的 Linux 运行结果作为等价证据。记 `RESTART` 后拉黑仍在；`banned_fingerprints` 中只有哈希，不含原始分量。


**A4.10 删除网络：显式永久删除、成员终态、封禁清除、全新网络可重新加入**

```bash
"$C" --data-dir "$H" --json invite new --network "$NID" --ttl 1d > "$SECRETS/bare/h-inv-before-delete.json"   # 确保有一张有效房主码（用于删除后对照；删除后它应失效）
"$C" --data-dir "$H" --json network delete --network "$NID" > "$BARE/logs/net-delete.json"; echo "delete exit=$?"   # 期望 0
jq '{version, networks: (.networks | map(.network_id))}' "$BARE/relay/state.json"   # 期望 NID 不再存在（或 networks=[]）
# 删除后旧码/新目录加入旧网络：网络不存在（NETWORK_NOT_FOUND 或 INVITE_INVALID，按服务端先查网络存在性；记录实际错误码）
"$C" --data-dir "$M" --json import "$(jq -r .code < "$SECRETS/bare/h-inv-before-delete.json")" >/dev/null 2>"$BARE/logs/m-after-delete.err"; echo "import-after-delete exit=$?"; cat "$BARE/logs/m-after-delete.err"
# 同一房主重新创建新网络（新 NID；全新成员/邀请/封禁）；被拉黑指纹（同数据目录 M 或 M3）用新码可作为访客重新加入：封禁随旧网络删除已清除
"$C" --data-dir "$H" --json host create --server "$S" --name "Linux Retest 2" > "$BARE/host-create2.json"; NID2=$(jq -r .network_id < "$BARE/host-create2.json"); jq '{network_id,name,revision,members:(.snapshot.members|length),tunnels:(.snapshot.tunnels|length)}' "$BARE/host-create2.json"   # revision=1, members=0, tunnels=0
"$C" --data-dir "$H" --json invite new --network "$NID2" --ttl 1d > "$SECRETS/bare/h2-inv.json"; CODE_N2=$(jq -r .code < "$SECRETS/bare/h2-inv.json")
"$C" --data-dir "$M3" --json import "$CODE_N2" > "$BARE/logs/m3-import-new.json"; echo "rejoin-new-network exit=$?"   # 期望 0；role=4（访客）；同主机同指纹但旧网络封禁已随删除清除
jq '{role,my_role,my_member_id,network_id}' "$BARE/logs/m3-import-new.json"
```

**A4.11 旧版拒绝：v1 `state_file` 与 v1 配置（独立临时目录，不污染主流程）**

```bash
V1="$BARE/v1"; mkdir -p "$V1/relay" "$SECRETS/bare/v1"; chmod 700 "$SECRETS/bare/v1"
( umask 077; cd "$V1/relay"; "$BIN/gamelink-server" init --config "$V1/relay/server.json" --cert "$V1/relay/certs/server.crt.pem" --key "$V1/relay/certs/server.key.pem" --state "$V1/relay/state.json" --listen 127.0.0.1:18444 --server-name "v1-refuse" > "$SECRETS/bare/v1/init.out" 2> "$V1/init.err" )
printf '{"version":1,"rooms":[]}\n' > "$V1/relay/state.json"; H_BEFORE=$(sha256sum "$V1/relay/state.json" | awk '{print $1}')
"$BIN/gamelink-server" run --config "$V1/relay/server.json" > "$V1/run-v1-state.out" 2> "$V1/run-v1-state.err"; echo "v1-state exit=$?"   # 期望非 0；stderr 含 version/state 相关明确错误
H_AFTER=$(sha256sum "$V1/relay/state.json" | awk '{print $1}'); test "$H_BEFORE" = "$H_AFTER" && echo "OK: v1 state file left unchanged"   # 不得被覆盖
# v1 配置：
sed 's/"version": 2/"version": 1/' "$V1/relay/server.json" > "$V1/relay/server-v1.json"
"$BIN/gamelink-server" run --config "$V1/relay/server-v1.json" > "$V1/run-v1-config.out" 2> "$V1/run-v1-config.err"; echo "v1-config exit=$?"   # 期望非 0；错误明确 version 不兼容
grep -Ei 'version|协议|unsupported|invalid' "$V1/run-v1-state.err" "$V1/run-v1-config.err" | head -n 10
```

> 同时可记录：旧 `GLI1` 码在 A4.3 已被拒绝；`host add` 对不合法 `glhost_` 占位符报错但不落明文。完成后清理 A4 后台进程（`relay`、echo 等）。

---

## 5. 阶段 B：Docker / Docker Compose 8443/udp 实机（P0）

在仓库（`$ROOT`）的 `deploy/` 目录执行构建/启动；**不要把测试生成的密钥/配置提交回源码树**。可复制 `$ROOT` 到 `$WORK/docker-src` 作为一次性部署副本，测试后删除（推荐，避免污染归档提取目录）。Docker 默认仍是 8443/udp（v0.1.1 起的方案，v0.2.0 保持）。

```bash
cp -a "$ROOT" "$WORK/docker-src"; cd "$WORK/docker-src/deploy"
docker compose build 2>&1 | tee "$WORK/run/logs/docker-build.log"        # Dockerfile 默认 ARG VERSION=0.2.0
docker run --rm gamelink-server:local version | tee "$WORK/run/logs/docker-version.txt"   # 期望 gamelink-server 0.2.0 (protocol v2)
```

### B1. 全新数据卷与初始化（P0）

```bash
mkdir -p data
sudo chown -R 65532:65532 data && sudo chmod 700 data
( umask 077; docker compose run --rm gamelink-server init --listen 0.0.0.0:8443 \
    > "$SECRETS/docker-init.out" 2> "$WORK/run/logs/docker-init.err" )     # stdout 含建房密钥明文：只写 $SECRETS（700）
DOCKER_HOST_KEY=$(grep -oE 'glhost_[a-z0-9]+' "$SECRETS/docker-init.out" | head -n1)
DOCKER_FP=$(grep -oE '[0-9a-f]{64}' "$SECRETS/docker-init.out" | head -n1)
test "${#DOCKER_HOST_KEY}" -ge 59 && test "${#DOCKER_FP}" -eq 64 && echo "docker init secrets captured (not printed)"
```

> 安全提示：`init` 的 stdout 含**建房密钥明文**，只可写入 `$SECRETS`（权限 700 / umask 077）；绝不 `tee` 到普通日志或贴到报告/聊天。若已误写入普通日志，请在报告中注明并删除该日志（凭据为一次性临时测试值，仍按泄露处置）。`docker compose run` 的输出前缀（如容器名）不影响 `grep` 提取。

```bash
DC="$WORK/docker-src/deploy"
sudo grep -nE '"version"|"listen"|"state_file"|host_public_key' "$DC/data/server.json" | sed -E 's/("host_public_key": ")[0-9a-f]+/\1<redacted>/'   # version 2、listen 0.0.0.0:8443、state_file data/state.json；公钥存在（已脱敏）
sudo ls -laR "$DC/data" | sed -n '1,30p'      # 属主 65532；私钥 0600；配置/证书；尚无 state.json（或首次变更后生成）
```

### B2. 启动、健康、加固与监听（P0）

```bash
docker compose up -d && sleep 8
docker compose ps                              # 期望 Up (healthy)；若仍 starting 再等并记录
docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' gamelink-server   # 期望 running healthy（以实际 compose 容器名为准）
docker compose exec gamelink-server /usr/local/bin/gamelink-server healthcheck; echo "health exit=$?"   # 期望 0（读取 /var/lib/gamelink/server.json，探测 127.0.0.1:8443）
sudo ss -lunp | grep -F ':8443'                # 期望仅 gamelink-server（容器进程以 host 网络监听 0.0.0.0:8443 UDP）
sudo ss -lunpt | grep -F ':8443' || true       # 不应有 gamelink-server TCP 监听
docker inspect gamelink-server --format 'user={{.Config.User}} readonly={{.HostConfig.ReadonlyRootfs}} network={{.HostConfig.NetworkMode}} caps={{json .HostConfig.CapDrop}} capadd={{json .HostConfig.CapAdd}} sec={{json .HostConfig.SecurityOpt}}' | tee "$WORK/run/logs/docker-inspect.txt"
# 期望 user=65532:65532、readonly=true、network=host、CapDrop 仅 ALL、CapAdd []/null、SecurityOpt 含 no-new-privileges:true
docker compose logs --tail=40 2>&1 | tee "$WORK/run/logs/docker-logs.txt"   # 应含监听 0.0.0.0:8443、版本 0.2.0；不应含 glhost_ 明文、GLI2- 或 PRIVATE KEY（grep 验证，记录命中数 0）
```

> 若 `docker compose ps` 不显示 healthy：记录 `docker inspect` 健康检查日志与 `docker compose logs`；常见原因：init 漏 `--listen 0.0.0.0:8443`、卷属主不对、旧 v1 文件残留。按 [deploy-docker.md](deploy-docker.md) 排查并在报告记录为 FAIL（若配置/环境原因非产品缺陷请注明依据）。

### B3. Docker 版真实 CLI E2E 关键子集（P0）

复用 §4 的 CLI 方法，但服务器地址改为 `S=127.0.0.1:8443`、数据目录放 `$WORK/run/docker/{host,member}`，并使用 B1 解析的 `DOCKER_HOST_KEY`/`DOCKER_FP`（`host add --host-key "$DOCKER_HOST_KEY"`、`host trust --fingerprint "$DOCKER_FP" --yes`）。**`--network host` 下容器监听宿主机 8443/udp，宿主机上的 CLI 可直接访问 `127.0.0.1:8443`。** 至少执行并记录：

1. `host add` → `host trust`（先无 `--yes` 期望退出码 3，再 `--fingerprint "$FP" --yes` confirmed）→ `host create`（记 `NID`、`network_id`）→ `invite new --ttl 1d`（记 code）。
2. 成员目录 `import` → 访客（`my_role=4`）；尝试 `invite new`/`tunnel create` → 被拒（`FORBIDDEN`）；房主 `member role … --role admin` → 成员 `invite new --ttl 7d` 成功、`tunnel create` 成功（记 `SID`）。
3. 房主 `tunnel create --name Host-Echo --protocol tcp --local-port 39150 --external-port 39150`；启动宿主机 TCP 回显（127.0.0.1:39150）；成员 `run --network "$NID"`（后台）与房主 `run`（后台）；从宿主机 `nc 127.77.0.1 39150` 回显成功。
4. 停房主 run（SIGINT）→ 成员仍在线、回显失败；重启房主 run → 回显恢复；成员未重导。
5. `docker compose restart`（整容器重启）→ 等待 `healthy`；客户端自动重连（轮询回显最多 ~30 秒）；`$DC/data/data/state.json` 为 v2、权限 0600、属主 65532，`networks[0].members` 含 `MID`（角色 admin）、`invites` 含哈希；`sudo grep -E 'GLI2-|glhost_|PRIVATE KEY' "$DC/data/data/state.json"` 应为 0 命中。成员 `role` 在重启后按预期保持。注意：整容器重启会中断所有连接；客户端应自动退避重连恢复，不需要重新导入。
6. **先正常停止房主 run 与成员 run**（同一数据目录不能与一次性命令并发），随后：房主 `member kick --network "$NID" --member "$MID"` → 房主 `invite new --ttl 7d` 生成新有效码 → 用**新数据目录**（同主机同指纹）`import` 该新码 → `DEVICE_BANNED`；`docker compose restart` 后再用另一新数据目录/同数据目录尝试 → 仍 `DEVICE_BANNED`；`state.json` 中 `banned_fingerprints` 有该哈希（不打印原始分量），成员已从 `members` 移除、其隧道已删除。
7. 房主 `network delete --network "$NID"` → `state.json` 该网络消失；旧码不可用；重新 `host create` 新网络 + 新房主邀请 → 同目录成员重新导入可作为访客（封禁随旧网络清除）。记录各退出码与断言。
8. `docker compose stop`（SIGTERM 优雅停机）→ 退出码/状态记录；`docker compose start`/`up -d` → 再次 `healthy`，v2 状态仍在（新网络），客户端/新 CLI 恢复。`docker compose logs` 不应含密钥/载荷/原始指纹。

### B4. Docker：v1 状态/配置拒绝与 v0.1.x→v0.2.0 全新初始化升级（P0，使用一次性测试副本/新卷）

> 该步骤会丢弃当前测试数据；请先停容器并备份/移走 `$DC/data`（或另建 `$WORK/docker-upgrade/deploy` 副本）。保留 v2 日志与证据后执行。

1. 构造旧版遗留（仅用于验证拒绝，不是真正 v1 运行）：停容器；备份当前 v2 `$DC/data`；写入 `$DC/data/data/state.json` 为合成 v1（`{"version":1,"rooms":[]}`，属主 65532，0600），并/或把 `$DC/data/server.json` 改为 `version: 1` 的旧形态（建议分别测试两种情形）。`docker compose up -d`/`logs` 应显示明确版本/状态错误并退出/重启循环；**原 v1 文件字节不被覆盖**（记录启动前后 `sha256sum`）；不得静默当作空状态启动。
2. 按 [deploy-docker.md](deploy-docker.md) 第 10.4 节执行升级：停止并备份旧 `deploy/data` → 把旧 `server.json`、`certs/`、`data/state.json` 移出运行卷（或改用全新空卷）→ `chown -R 65532:65532 data && chmod 700 data` → `docker compose run --rm gamelink-server init --listen 0.0.0.0:8443`（stdout 只入 `$SECRETS`）→ `docker compose up -d` → `healthy`、`ss` 8443、`logs` 正常；`data/server.json` `"version": 2`；新证书指纹/新房主密钥与旧（若有）不同；旧 v1 配置/旧建房密钥/旧证书无法认证/不被加载；新密钥可 `host add/trust --fingerprint <新FP> --yes/host create` 成功，新 `GLI2` 码可加入；旧 `GLI1` 码被客户端拒绝。
3. 备份/恢复（可选但强烈建议）：`docker compose stop` → 备份 `data/` → 删除/重建空 `data/` 后按第 9 节恢复 v2 备份 → `up -d` → `healthy` 且网络/成员/邀请/封禁恢复（客户端自动重连或 CLI `member list`/`tunnel list` 核对）。记录命令与结果。

### B5. Docker 常见失败判定提示

- 镜像内 `version` 不是 `0.2.0 (protocol v2)`：构建上下文/缓存问题（`docker compose build --pull --no-cache`）；记录为 FAIL。
- `healthy` 一直 `starting/unhealthy`：取 `docker inspect --format '{{json .State.Health}}'`；核对 `server.json` 监听为 `0.0.0.0:8443`、证书存在且属主 65532、容器非 root、无旧 v1 文件。若因测试环境拉镜像/网络失败，标 `BLOCKED/NOT RUN（环境）` 而非产品 PASS。
- 容器启动报 `bind: permission denied`：核对 `listen`（漏 `--listen` 或旧 443 配置）；不要加 `cap_add`/`privileged`/root 来“修好”。
- 权限错误写状态：`data` 属主/权限（`65532:65532`、`700`）；首次 `state.json` 是 65532、0600。

---

## 6. 阶段 C：systemd 原生 443/udp 实机（P0；若环境无 systemd 则如实 `NOT RUN` 并说明）

> 在一台带 systemd 的一次性 Linux 测试机/VM 上执行；不要在生产主机上做。若与阶段 B 同机，先 `docker compose down`。所有 `init` 输出只写入 `$SECRETS/systemd/`。

### C1. 构建、安装与初始化（P0）

```bash
cd "$ROOT"
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.0" -o "$WORK/bin/gamelink-server-linux" ./cmd/gamelink-server
sudo install -m 0755 "$WORK/bin/gamelink-server-linux" /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version          # 期望 gamelink-server 0.2.0 (protocol v2)
sudo useradd --system --home-dir /var/lib/gamelink --shell /usr/sbin/nologin gamelink 2>/dev/null || true
sudo install -d -o gamelink -g gamelink -m 0700 /var/lib/gamelink
sudo install -d -o root -g gamelink -m 0750 /etc/gamelink /etc/gamelink/certs
sudo /usr/local/bin/gamelink-server init \
  --config /etc/gamelink/server.json --cert /etc/gamelink/certs/server.crt.pem --key /etc/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay" \
  > "$SECRETS/systemd-init.out" 2> "$WORK/run/logs/systemd-init.err"     # 请先 sudo mkdir -p "$SECRETS" 并 chown 当前测试用户；或改用 sudo tee 到受保护文件
# 权限收尾（按 deploy-systemd.md 第 4 节）：
sudo chown gamelink:gamelink /etc/gamelink/certs/server.key.pem && sudo chmod 0600 /etc/gamelink/certs/server.key.pem
sudo chown root:gamelink /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem && sudo chmod 0640 /etc/gamelink/server.json
sudo chmod 0644 /etc/gamelink/certs/server.crt.pem
sudo grep -nE '"version"|"listen"|"state_file"' /etc/gamelink/server.json   # version=2, listen 0.0.0.0:443, state_file=/var/lib/gamelink/state.json
```

> `--state /var/lib/gamelink/state.json` 必须是绝对路径；`certs/` 自动创建。若 `$SECRETS` 在测试用户 home 而 init 以 root 运行，重定向可能在 root shell 内创建 root 属主文件：请先 `sudo mkdir -p /root/gl-secrets` 之类受保护目录（或 `sudo -E` 前设置好 `$SECRETS` 的属主）并确保最终报告不引用其内容。测试用临时密钥，测试后删除。

### C2. 安装单元、启动、健康与监听（P0）

```bash
sudo install -m 0644 "$ROOT/deploy/gamelink-server.service" /etc/systemd/system/gamelink-server.service
sudo systemctl daemon-reload && sudo systemctl enable --now gamelink-server
sleep 3; systemctl is-active gamelink-server         # 期望 active
sudo systemctl status gamelink-server --no-pager | sed -n '1,25p'
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json; echo "health exit=$?"   # 期望 0
sudo journalctl -u gamelink-server -n 60 --no-pager | tee "$WORK/run/logs/systemd-journal.txt"   # 应含监听 0.0.0.0:443/版本 0.2.0；无密钥/明文载荷/PRIVATE KEY
sudo ss -lunp | grep -F ':443'                       # 期望仅 gamelink-server 的 UDP 443 监听（以实际进程名为准）
sudo ss -lunpt | grep -E 'gamelink-server.*:443' || true   # 不应有 TCP 443 监听
systemctl show gamelink-server -p User -p Group -p AmbientCapabilities -p CapabilityBoundingSet -p NoNewPrivileges -p ProtectSystem -p StateDirectory -p ReadWritePaths --no-pager
# 期望 User/Group=gamelink、AmbientCapabilities/CapabilityBoundingSet 仅 CAP_NET_BIND_SERVICE、NoNewPrivileges=yes、ProtectSystem=strict、StateDirectory=gamelink、ReadWritePaths=/var/lib/gamelink
```

### C3. systemd 版真实 CLI E2E（P0）

- 服务器地址 `S=127.0.0.1:443`；回环高位端口/数据目录用 `$WORK/run/systemd/{host,member}`；复用 §4 A4 的关键子集：TOFU/`host create`、成员 `import`→访客、房主提升管理员、成员 `invite new --ttl 7d`、成员自建隧道（管理员无配额；如用例需要配额则房主降玩家保留最新 2 条）、房主锁管理员隧道（host 级）→管理员启用 `TUNNEL_LOCKED`/解锁 `FORBIDDEN`→房主解锁；房主自有隧道 `Host-Echo`（本地回显 127.0.0.1:39160）→成员 `run` + 房主 `run` → `nc 127.77.0.1 39160` 回显 → 停房主 run（离线：回显失败、成员仍在线）→重启房主 run（恢复）→ `sudo systemctl restart gamelink-server`（服务端重启：等待回显自动恢复；检查 `/var/lib/gamelink/state.json` v2/0600/`gamelink` 属主，含网络/成员/角色/邀请哈希/隧道锁标记，无明文密钥/载荷/原始指纹）→ 停 run 后通过 CLI `member list`/`tunnel list` 核对持久化 → 踢出→`DEVICE_BANNED`→`systemctl restart` 后再试仍 `DEVICE_BANNED` → `network delete` → 重建新网络可用。
- 若时间有限，P0 最低集：C2 健康/加固/监听 + host/TOFU/create + 成员 import 访客 + 管理员邀请/建房 + 房主锁→管理员启用失败/解锁被拒→房主解锁 + 回显（成员请求房主隧道）+ 房主离线/恢复 + `systemctl restart` 后回显恢复/state v2/成员角色保留 + 踢出后重启仍 `DEVICE_BANNED` + 删除网络。其余语义由阶段 A（裸二进制）与 `tests/` 的 Linux 运行覆盖，并在报告注明哪些在 C3 实跑、哪些引用 A2。

### C4. systemd：v1 拒绝与 v0.1.x→v0.2.0 全新初始化升级（P0）

1. 备份并停服务；把合成 v1 `state.json` 放到 `/var/lib/gamelink/state.json`（属主 `gamelink:gamelink`、0600；`{"version":1,"rooms":[]}`）；`sudo systemctl start gamelink-server` 应失败（`systemctl is-active` 非 active 或 `journalctl` 含 version/state 错误），文件 SHA-256 启动前后不变；把 v2 `state.json` 恢复后再启动正常。再用 v1 配置形态（临时改写 `/etc/gamelink/server.json` 的 `"version": 2`→`1`，备份原文件）验证启动被拒（记录错误；恢复原文件）。
2. 全新初始化升级路径（一次性测试机）：停服务→备份并移走旧配置/证书/旧状态（归档加密）→重新 `init`（同 C1 路径/监听 443；stdout 只入受保护文件）→权限收尾→`systemctl start`→健康检查/监听/日志（无旧数据残留；新 v2 配置与 `state.json`）→旧配置/旧建房密钥/旧 `GLI1` 码不可用→新密钥可 `host add/trust` 固定新指纹并建房、新 `GLI2` 码可加入。记录新旧指纹不同（仅记录“不同”，不贴完整新指纹到公开报告，可记录前后 8 位或“changed=true”）。

---

## 7. 阶段 D：外部可达性与防火墙（条件项）

- 若测试机具备公网 UDP 端口与**第二台位于外网的主机**：对 Docker 默认 8443/udp（或 systemd 443/udp）从第二台主机验证 UDP 可达（例如小工具发送 QUIC 初始包观察响应，或使用 `gamelink-client --data-dir … preview`/`host trust` 经公网地址探测证书指纹并核对，需确保不发送真实凭据）；从第二台主机确认其他端口（含 TCP 443/8443）不可达；确认防火墙/云安全组仅放行该 UDP 端口与受限 SSH；确认 `ss -lunp` 只看到预期进程。记录公网地址仅用占位符/脱敏（如 `<PUBLIC_IP>:8443`），不写进交付文档。
- 无第二台外网主机或无法控制云安全组：该项标 `NOT RUN（条件不具备）`，不得推断通过；回环/本机健康检查通过不等价于公网可达。

---

## 8. 阶段 W：Windows 人工复核清单（条件项；真实桌面会话）

> 以下项目无法用自动化替代（t5/QA 的 CUA `systemInput=false`，未启动 release exe）。若测试方有可交互 Windows 10 2004+/11 桌面与 WebView2 Runtime，请用**隔离数据目录**（`$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-retest-v020'`）与发布候选/Release 的 `GameLink.exe` 逐项复核并记录 PASS/FAIL；无 Windows 桌面则在报告中列 `NOT RUN（无 Windows 桌面）`。不要绕过 SmartScreen 或使用来源不明 exe；先核对 exe 的 SHA-256 与 `SHA256SUMS`。

1. **启动**：运行 exe → 出现 WebView2 主窗口，无网络时显示真实模式空态/侧栏客户端就绪；通知区出现 Game Link 图标；「关于」显示桌面 `0.2.0` / `gamelink/2`。
2. **托盘基本交互**：左键单击/双击图标恢复/显示主窗口（最小化后）；右键菜单出现「显示主窗口」「开启所有隧道 或 关闭所有隧道」（无自有可操作隧道时该项置灰）「退出 Game Link」。
3. **关闭询问（每次询问）**：设置 →「关闭主窗口时」= 每次询问；点 X → 弹询问框，默认焦点在「最小化到托盘」；按 Esc → 窗口隐藏到托盘、进程/托盘图标/连接仍在；再次点 X 仍弹窗（未勾选「不再询问」不记住）；勾选「不再询问，记住我的选择」+「最小化到托盘」→ 隐藏且偏好变为最小化到托盘，重启后仍生效；或勾选 +「关闭客户端」→ 进程退出、托盘图标消失、偏好变为直接退出、重启后点 X 直接退出不弹窗。
4. **关闭偏好「直接退出」与托盘退出**：设直接退出后点 X 直接退出不弹窗；无论偏好为何，托盘右键「退出 Game Link」都直接退出不二次确认；退出后再次启动同目录，服务器/固定指纹/建房密钥/网络档案恢复（启用且非终态的网络在 autoConnect 开启时自动上线）。
5. **最小化到托盘/普通最小化/OS 关机**：隐藏到托盘期间连接与隧道继续（另一台设备/本机回环仍能访问）；任务栏最小化按钮是普通最小化（保留任务栏按钮），与托盘隐藏不同；偏好为每次询问/最小化到托盘时执行 Windows 关机或注销 → 应用直接退出、不弹询问框、不阻止关机。
6. **真实联机**：按 README/FAQ 用 v0.2.0 服务端（Linux 或本地）→ 客户端添加服务器/TOFU 核对/创建网络/添加隧道/生成 `GLI2` 邀请码 → 第二台设备（不同硬件/VM）导入为访客 → 房主/管理员在成员列表设置角色、管理员锁定/房主升级锁定/解锁、玩家配额（管理员建 3 条后降玩家）与访客保留在界面上的显示/禁用/确认说明/错误提示 → 托盘批量开关摘要（部分跳过/失败如实提示、被锁不绕过）→ 移出成员（被移出端 toast/日志/终态，新码加入被拒）→ 房主删除网络（成员端终态 `NETWORK_DELETED` 与日志）→ 房主离线时成员自有隧道仍可访问。核对界面/日志与上文语义一致，记录任何不一致（界面文案、状态标签、操作是否被误禁用/误允许等）。
7. **真实硬件指纹**（可选，需可重置的测试机）：记录加入后 `config.json` 只有 `fingerprint_hash`（不含原始分量）；更改主机名/重装/更换硬件（或在允许的测试环境改变 `MachineGuid`/SMBIOS 不现实时用 Go 测试夹具的合成指纹覆盖）后启动客户端 → 网络卡片显示终态 `FINGERPRINT_CHANGED`、`MyRole` 清空、旧身份作废、不再自动重连；新邀请码可重新加入；旧记录由房主移出后旧指纹拉黑。若无法实际改硬件，请在报告注明“真实硬件变化未实跑，仅依赖 `tests/` 合成注入证据”。

---

## 9. 判定规则与验收标准

### 9.1 必过项（P0；任何一项 FAIL 则整体不得判通过）

- **A1/A2/A3**：Linux 上 `gofmt`/`vet` 干净；`go test -count=1 ./...` exit 0；`tests/ -count=2 -shuffle=on` exit 0；`go test -race -count=1 ./...` exit 0（无 DATA RACE）；root 与普通用户下 Unix 属主保留测试通过（不能以“未找到测试”当作通过）。
- **A4（裸二进制 CLI，房主 + 单成员）**：TOFU 探测退出码 3/错误指纹不固定；建房持久化；房主邀请 TTL 约束/替换/撤销/记录不含密钥或哈希；成员导入一律访客/旧 `GLI1` 拒绝/访客拒绝建隧道与邀请；管理员邀请 7 日/1 日可生成、600 秒拒绝、自己的码替换与撤销后旧码 `INVITE_INVALID`、同指纹第二数据目录 `FINGERPRINT_IN_USE`；管理员自建 3 条隧道；房主锁（host 级）后管理员启用 `TUNNEL_LOCKED`、解锁 `FORBIDDEN`、可停用但锁保留、房主解锁后不自动启用、所有者重新启用；降玩家后最新 2 条免配额、最旧 `quota_disabled=true` 且 `enabled=true`、启用超额/创建第 4 条 `QUOTA_EXCEEDED`、删除最新一条后旧超额者 `quota_disabled` 清除；角色变更使自己的邀请 `invalid/role_changed`、降玩家后仅 600 秒码；降访客后 `guest_retained=true/enabled=false/quota_disabled=false`、启停/改参数 `TUNNEL_RETAINED`、房主不能锁保留隧道、可删保留隧道；房主自有隧道经成员回环映射真实 TCP 回显；房主正常退出（离线）后回显不可达而成员仍在线；房主重连恢复且成员未重新加入；服务端 `SIGTERM` 优雅退出、`state.json` 为 v2/0600/含角色/锁/配额/保留/邀请哈希/封禁且不含明文密钥/邀请码/载荷；重启服务端后客户端自动重连、回显恢复、成员角色/状态保留；踢出后成员旧隧道删除/其创建的码 `invalid/inviter_removed`、被踢指纹用新码 `DEVICE_BANNED`、重启后仍 `DEVICE_BANNED`（新数据目录同指纹亦拒）；`network delete` 永久删除并清除封禁、重建新网络后同指纹可作为新访客；v1 状态/配置明确拒绝且旧文件不被覆盖。
- **B（Docker）**：镜像版本 `0.2.0 (protocol v2)`；全新卷 `init --listen 0.0.0.0:8443` 成功；`up -d` 后 `healthy`、非 root 65532、只读根、host 网络、`CapDrop=[ALL]` 且无 `CapAdd`、`no-new-privileges`；宿主 `ss` 仅 UDP 8443；`healthcheck` exit 0；B3 关键 E2E 通过（回显、房主离线/恢复、`restart` 后自动重连与 state v2 持久化、踢出拉黑跨重启、删除网络/重建）；B4 v1 拒绝与全新初始化升级通过（新配置/新指纹/新密钥、旧配置/旧 `GLI1` 不可用、新 `GLI2` 可加入）；备份/恢复（若执行）通过。
- **C（systemd）**：二进制版本正确；`init`（绝对路径、`--listen 0.0.0.0:443`）与权限收尾正确；`systemctl start` active、`healthcheck` exit 0、`ss` 仅 UDP 443、非 root+仅 `CAP_NET_BIND_SERVICE`+`ProtectSystem=strict` 等；C3 最低集通过（TOFU/建房/访客/管理员邀请与建房/房主锁与解锁边界/回显/房主离线恢复/`restart` 后恢复与 state v2/踢出后重启仍拉黑/删除网络）；C4 v1 拒绝（不覆盖）通过；全新初始化升级通过（若执行，P0）。
- **归档**：`SHA256SUMS` 校验全部 OK；归档内无真实密钥/证书/状态/构建产物。

### 9.2 非 P0 / 环境项（如实报告，不阻塞时须注明）

- D 外部可达性（无第二台外网主机/云控制权限 → `NOT RUN`）；E 真实物理硬件指纹变化；Windows 人工清单（无桌面 → `NOT RUN`）；`wails build` 重建（发布流程职责）；完整管理员锁玩家隧道/管理员间越权/多所有者双向 UDP 的 **CLI 多成员**演练（单机指纹限制；由 A2 的 `tests/` Linux 运行覆盖，若用 UTS/多机补测则记录）。
- 若某项因环境不具备而 `NOT RUN`，必须写明缺失条件与已获得的替代证据（例如“多成员管理员锁：由 `tests/TestQA06_*` 在 Linux `go test` 通过替代，非 CLI 实机”）；**不得把替代证据写成 CLI 已通过**。

### 9.3 结论判定

- 全部 P0 项 PASS → **PASS（Linux 实机范围）**，注明哪些为非 P0 `NOT RUN` 与替代证据；任何 P0 FAIL → 整体 **FAIL**，按 §10 记录缺陷并给出最小复现；P0 因环境阻塞无法执行（如无 Docker/无 systemd 权限）→ 对应阶段标 `BLOCKED/NOT RUN`，整体结论不得写成完整 PASS，应写“已完成 X/Y 阶段，Z 阶段因环境未执行”。失败/缺陷请区分：产品实现缺陷、测试代码缺陷、部署模板缺陷、文档与实现不一致、测试环境问题（给出依据）。

---

## 10. 缺陷记录与报告格式

### 10.1 缺陷条目（每个 FAIL/异常一条）

```text
ID：LN-001
严重级别：blocker / high / medium / low / 环境阻塞
所属阶段与步骤：A4.5 / B2 / C3 …
组件与版本：gamelink-server 0.2.0 / client 2.0.0 / desktop 0.2.0 / deploy / docs
环境：OS、内核、Go、Docker/Compose 或 systemd 版本、root/普通用户
复现命令（脱敏）：……
期望结果：……（引用协议/文档章节）
实际结果：……（错误码/退出码/关键日志；不含真实密钥/邀请码/公网地址/本机用户名）
最小复现/频率：……
证据文件：$WORK/run/logs/…（说明是否脱敏；不附原始凭据）
```

### 10.2 报告结构（交付 `retest-report-v0.2.0.md` 或等价文件）

1. **结论摘要**：总体 PASS/FAIL/部分（列明 P0 通过/失败/未执行数量）、是否可上线建议、未实跑边界。
2. **环境与归档校验**：环境表；`SHA256SUMS` 核对结果（可记录各文件校验行 OK/FAIL，不贴归档内文）；解压路径与无 `.git`/无密钥核对；被测版本字符串。
3. **逐阶段结果表**：A1/A2/A3/A4（按 A4.1–A4.11 子项）、B1–B4、C1–C4、D、W；每项 `PASS/FAIL/NOT RUN/BLOCKED` + 证据文件/关键断言（脱敏）。
4. **缺陷列表**：按 §10.1 格式；含观察/建议（非缺陷单列）。
5. **未运行项与替代证据**：逐项说明原因与是否影响结论。
6. **清理确认**：已停止的进程/容器/服务、已删除的临时凭据/数据；测试机无残留监听。
7. **附件清单**：脱敏日志（`go-test-*.log`、`qa-tests-*.log`、`docker-*.txt`、`systemd-*.txt`、`owner-tests-*.log`、`state-summary.json` 等；**不要附 `$SECRETS` 中的原始 init/邀请文件**）。

### 10.3 报告脱敏要求

- 不写真实公网 IP/域名、真实服务器地址、真实用户名/家目录绝对路径、真实硬件标识；用 `<PUBLIC_IP>`、`$WORK` 等占位。
- 不贴完整建房密钥（`glhost_...`）、完整邀请码（`GLI2-...` 216 字符）、私钥/证书 PEM、DPAPI 密文、原始指纹分量；需要说明时写“已生成且仅存于受保护临时文件，已删除”或只写长度/错误码。
- 可以记录 `state.json` 的**字段名/结构摘要**、哈希前缀（如 `ab228e5b…`）、测试名、退出码与错误码；不得附 `$SECRETS` 原文或未脱敏的 `tee` 日志。

---

## 11. 快速执行顺序（给执行 Agent）

1. 报告 §2 环境 + 归档 `SHA256SUMS` 校验 → `$WORK/game-link-0.2.0`（无 `.git`）。
2. 阶段 A：A1 构建/版本 → A2 `go test ./...` / `tests/ -v` / `-count=2 -shuffle=on` → A3 `-race` + Unix 属主测试 → A4（A4.0–A4.11，按脚本；每步记录退出码/错误码/断言）→ 清理裸二进制进程。
3. 阶段 B：复制源码到 `$WORK/docker-src` → B1 build/version/空卷 init（凭据只入 `$SECRETS`）→ B2 加固/healthy/ss/healthcheck → B3 CLI 关键 E2E → B4 v1 拒绝 + 全新初始化升级（+ 备份恢复）→ `docker compose down`。
4. 阶段 C（有 systemd）：C1 构建/安装/init/权限 → C2 单元/active/healthcheck/ss/加固属性 → C3 CLI 最低集 → C4 v1 拒绝 + 全新初始化升级 → 停服务/清理。
5. 阶段 D（条件）：外网 UDP 可达性；否则 `NOT RUN`。
6. 阶段 W（若有 Windows 桌面）：§8 人工清单；否则 `NOT RUN`。
7. 清理临时凭据/数据；撰写脱敏报告并交付（结论按 §9）。

## 12. 编写任务书时的仓库内已知结果（Windows 开发机；不代表 Linux 已实机验证）

- Windows 上独立 QA 结论 **PASS（Windows 可执行范围）**：33 个顶层测试；`tests/ -count=2 -shuffle=on` 通过（约 126 秒）；根 `scripts/check.ps1` 与 `desktop/scripts/check.ps1` 通过；发布候选 `dist/GameLink.exe` 15,782,400 字节 / SHA-256 `ab228e5b…da6a2`、PE `0.2.0`/`0.2.0.0`（t5 构建，t6/QA 只读核对；最终以 Release `SHA256SUMS` 为准）。详见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md)、[`release.md`](release.md)、[`release-v0.2.0.md`](release-v0.2.0.md)。
- **Windows 上未实跑、本任务书要求 Linux 实机确认的项**：Docker 8443 全流程、systemd 443、`go test -race`、Unix 属主保留测试、非 Windows 客户端测试回退分支、真实硬件指纹变化、公网可达性、真实桌面托盘/WebView2/关闭弹窗/OS 关机。不得把 Windows 结果外推为 Linux 实机通过。
- 测试中若发现与协议/文档不一致，先核对当前 [`docs/protocol.md`](protocol.md)（契约）与 [`docs/client-v2-api.md`](client-v2-api.md)；仍不一致的按 §10 记录并要求实现方/文档方处理，不要私自修改共享契约或测试来迎合实现。

---

*任务书结束。请在报告中逐项给出 PASS / FAIL / NOT RUN / BLOCKED 与可复核证据；感谢你的独立复测。*
