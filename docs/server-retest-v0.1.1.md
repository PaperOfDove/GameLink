# Game Link（鸽链）v0.1.1 服务端 Linux 聚焦复测任务书（历史存档）

> **历史文档（v0.1.1 复测任务书；v0.2.2 时更新链接，v0.2.3、v0.2.4 再更新）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文是 v0.1.1 的 Linux 复测任务书原文，仅作历史记录保留；其中 `gamelink/1`、`GLI1` 邀请码、v0.1.1 的命令/状态语义与验收项**不适用于 v0.2.4**。v0.2.3 的任务书归档于 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)（已由外部执行并交回 `retest-report-v0.2.3.md`：LN-R022-01 closed、B4/C-upgrade PASS、唯一阻断 LN-R023-01 已由 v0.2.4 修复）；v0.2.2/v0.2.1/v0.2.0 任务书为历史归档。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。

> **交付对象**：能够登录/操作 Linux 测试机的测试 Agent 或工程师（与执行 v0.1.0 实机测试的是同一测试角色）  
> **被测版本**：Game Link（鸽链）`v0.1.1`（协议 `gamelink/1`，协议与客户端核心未变）  
> **任务书日期**：2026-12-23  
> **前置历史**：v0.1.0 Linux 实机测试任务书 [`server-test-agent-brief.md`](server-test-agent-brief.md) 与其测试报告（D1–D4 即由该轮实机测试暴露）；本文是修复后的**聚焦复测**任务书，可独立使用，不需要阅读先前对话：被测归档、命令、验收标准与报告格式均在下文给出。
>
> **本轮与 v0.1.0 任务书的区别**：① Docker 默认路径改为 **`8443/udp`**（不再用 443 验收默认部署）；② 重点复测 **D1–D4** 的修复；③ A 阶段保留完整测试与 `-race`，并点明 D3/D4 对应项；④ systemd 改为抽检/按可选；⑤ 归档校验**以内嵌不写的随附 `SHA256SUMS` 为准**（避免自引用哈希）。

---

## 1. 任务目标

v0.1.0 的真实 Linux 实机测试暴露了 D1–D4 四项问题，v0.1.1 已修复（D1 为部署模板与服务端版本，D2–D4 为测试代码修复，无产品运行时逻辑改动）。请在**真实 Linux 测试机**上从 v0.1.1 发布源码归档复测，重点补齐 Windows 开发机无法验证的部分：

1. **D2 验证**：在没有 `.git` 的 v0.1.1 源码归档内，`go test -count=1 ./...` 整套通过（特别是 `tests` 包的部署静态审查不再因 `git check-ignore` 报 `not a git repository`）。
2. **D3 验证**：Linux 上 `TestQA09_RuntimeArtifactsContainNoKeys` 按非 Windows 测试回退 `secrets.json` 的语义通过（不再误报产品明文泄漏），且其它文件仍无明文密钥/载荷。
3. **D4 验证**：两个有状态重启重连回归测试在 Linux 上多轮稳定通过（每个 `-count=20`，0 FAIL），并在 `-race` 下无数据竞争。
4. **D1 验证（核心）**：使用 v0.1.1 归档中的**新默认 Compose 模板**完整执行 Docker 阶段 **B1–B8**：默认监听 `8443/udp`，非 root `65532:65532`、只读根文件系统、`cap_drop: [ALL]`、**无 `cap_add`/无 `NET_BIND_SERVICE`**；`init --listen 0.0.0.0:8443` 写入配置，`run` 与 `healthcheck` 一致；真实 TCP+UDP 端到端、优雅停机、状态恢复、清理全部通过。**不再使用 443/udp 作为默认路径**。
5. **回归**：阶段 A 完整测试与 `go test -race -count=1 ./...`；Unix 属主保留测试（A5，建议回归）。
6. **systemd 抽检（按可选）**：原生/systemd 仍默认 `443/udp`；若 v0.1.0 报告已覆盖且测试机为专用一次性主机，可仅抽检 C1–C4；否则按完整 C 阶段或标 `NOT RUN`/`BLOCKED` 说明。
7. **外部可达性（条件执行）**：具备第二台外网主机与防火墙控制权限时，验证公网 **UDP 8443** 可达、其他端口不可达；否则明确标 `NOT RUN`，不得猜测为通过。

本任务**只做测试、取证与报告，不修复代码、不修改归档、不提交 git、不推送、不发布**。发现缺陷时提供最小复现和证据，由开发方修复后重新安排回归。

---

## 2. 测试对象与完整性校验

### 2.1 固定版本

- 版本：`v0.1.1`（captain 已在最终发布提交上创建 annotated `v0.1.1` 标签；归档无 `.git`，测试机以归档哈希与版本输出为固定对象，无需 git 历史）。
- 代码基线：根模块 `github.com/game-link/game-link`，Go `1.27.5`（见 `go.mod`）；协议 `1`，ALPN `gamelink/1`。
- 版本输出期望：
  - `gamelink-server version` → `gamelink-server 0.1.1 (protocol v1)`（二进制默认版本与 Dockerfile `ARG VERSION=0.1.1` 均已升至 `0.1.1`）。
  - `gamelink-client version` → `gamelink-client 1.0.0 (协议版本 1)`（未变）。
- 正式测试对象应为交付方提供的 v0.1.1 发布源码归档，**不要测试正在编辑中的工作区，也不要复用 v0.1.0 归档**。

### 2.2 源码归档与校验（以交付的 `SHA256SUMS` 为准）

交付方会把以下归档与校验文件放到测试机可读取的位置（归档不随 git 提交）：

| 归档（预期文件名） | 顶层目录 | SHA-256 |
|---|---|---|
| `game-link-v0.1.1-source.tar.gz` | `game-link-0.1.1/` | **见随归档交付的 `SHA256SUMS`** |
| `game-link-v0.1.1-source.zip` | `game-link-0.1.1/` | **见随归档交付的 `SHA256SUMS`** |

- **为什么本任务书不写死哈希**：本任务书本身会进入 v0.1.1 源码归档；若在文中内嵌归档或 exe 的哈希，会造成"文件内容决定自身哈希"的自引用矛盾。最终哈希已由 captain 在归档冻结后写入随附交付的 `SHA256SUMS` 附件（包含 `GameLink.exe`、`game-link-v0.1.1-source.zip`、`game-link-v0.1.1-source.tar.gz`；`GameLink.exe` 为 Windows 附件，Linux 测试机不必持有）。
- **校验方法**（把 `SHA256SUMS` 与两个归档放在同一目录，例如 `$BASE/delivery/`）：

  ```bash
  cd "$BASE/delivery"
  ls -l
  # 只核对两个源码归档（若 GameLink.exe 附件也在此目录，可改为直接 `sha256sum -c SHA256SUMS --ignore-missing` 并一并记录 exe 结果）
  grep -E '  game-link-v0\.1\.1-source\.(tar\.gz|zip)$' SHA256SUMS | sha256sum -c -
  echo "sha256sums_exit=$?"
  ```

- 预期两行均为 `OK`、`sha256sums_exit=0`。**如果归档实测哈希与交付的 `SHA256SUMS` 不一致，或 `SHA256SUMS` 缺失/未包含该归档，停止测试并报告，不要继续。**
- 归档应为**受控导出且不含 `.git/`**（这正是 D2 的复测场景）。解压后先确认：`[ ! -e "$WORK/game-link-0.1.1/.git" ] && echo no-git`。归档也不应包含 `.tools/`、`node_modules/`、`dist/`、构建产物、真实证书/密钥、运行日志或 `.agent-teams/`。受控文件数以归档内清单为准（v0.1.1 相比 v0.1.0 新增了本任务书、`release-v0.1.1.md`、`release-v0.1.0.md` 等文档）。
- 解压后的顶层目录名应为 `game-link-0.1.1/`；本任务书后续 `$WORK/game-link-0.1.1` 均指它。

### 2.3 关键源码位置与 v0.1.1 修复落点

- 服务端实现：`server/`、`cmd/gamelink-server/`（版本默认值 `0.1.1`）
- 客户端核心与测试 CLI：`client/`、`cmd/gamelink-client/`（运行时未变；`client/statemode_regression_test.go` 为 D4 修复）
- 端到端与安全测试：`tests/`（`tests/deploy_review_test.go` 为 D2 修复并同步 D1 断言；`tests/repo_security_test.go` 为 D3 修复；报告 `tests/QA-REPORT.md`）
- 服务端部署模板：`deploy/`（`Dockerfile`、`docker-compose.yml` 为 D1 修订；`gamelink-server.service` 原生 443 未变；`Dockerfile` 默认 `ARG VERSION=0.1.1`）
- 部署文档：[`deploy-docker.md`](deploy-docker.md)（v0.1.1 默认 8443/udp 全流程、D1 历史、升级迁移）、[`deploy-systemd.md`](deploy-systemd.md)（原生默认 443）、[`security.md`](security.md)
- 发布与历史：[`release.md`](release.md)、[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.0.md`](release-v0.1.0.md)、[`final-acceptance.md`](final-acceptance.md)、[`server-test-agent-brief.md`](server-test-agent-brief.md)（v0.1.0 历史任务书）

| 修复项 | 性质 | v0.1.1 修订摘要 | 本轮验证项 |
|---|---|---|---|
| D1 | 部署模板/版本 | Docker 默认 `443/udp` + `cap_add: [NET_BIND_SERVICE]` 在真实 Linux 失败 → 改为 `8443/udp`、无 `cap_add`、`init --listen 0.0.0.0:8443`、healthcheck 探测 `127.0.0.1:8443` | B1–B8 |
| D2 | 测试代码 | `TestQA10_DeployManifestsStaticReview` 不再直接对源码根 `git check-ignore`，改在隔离临时 git 仓库验证 `deploy/data/.gitignore` 的真实语义 | A0、A1、A3（QA10 部分） |
| D3 | 测试代码 | `TestQA09_RuntimeArtifactsContainNoKeys` 按 `runtime.GOOS` 区分：Windows 严格 DPAPI `secrets.dat`；非 Windows 验证测试回退 `secrets.json`（`file-test-fallback`、0600、`GLFILE1` 魔数、无 `secrets.dat`） | A1、A3 |
| D4 | 测试代码 | 新增 `waitLeftOldSessionAfterShutdown`：`server.Shutdown` 后先等房主与成员进入重连态（`StateReconnecting && !Connected && !HostOnline`）再重启；恢复断言新增 `Revision` 严格大于停机前等校验 | A1、A2、A4 |

---

## 3. 安全规则与操作边界（必须遵守）

1. **只在明确授权的专用测试 Linux 主机/一次性虚拟机上操作**。不得使用用户真实的公网生产服务器、含真实数据的主机或你自己的生产环境。若提供的"测试机"实际承载生产服务，停止并回报。
2. 本轮 Docker 默认路径为 **`8443/udp`**；探索性验证仍可使用其他高位端口（如 `18443/udp`），但 **B1–B8 必须使用新默认 Compose 8443 路径验收**，不得用临时 443 配置或 `cap_add` 变通把结果写成默认路径通过。若测试机 `8443/udp` 被未知服务占用，不要终止未知进程，记录冲突并将对应项标 `BLOCKED`。不得终止或覆盖测试机上与本任务无关的既有进程、容器、端口、用户、目录。
3. 需要 root 的 Docker/systemd 操作、用户/目录创建只在**专用一次性测试机**上进行；如测试机是共享环境，禁止执行系统级修改并标 `BLOCKED`，不得用临时容器冒充宿主 systemd 通过。
4. **不要修改被测源码或部署模板**、提交 git、推送或创建 Release。所有临时副本、脚本、日志、密钥放在 `/tmp/game-link-v011-retest/` 下；测试结束后删除临时密钥和运行数据。
5. 测试生成的建房密钥、邀请码、私钥、`secrets.dat`/`secrets.json` 等只作为临时测试凭据，不能出现在最终报告、聊天回复、git、公开日志或工单中。报告中的命令使用变量名或 `<REDACTED>`。
6. 不要绕过任何安全提示；不要使用来源不明的镜像/二进制；如外部镜像拉取失败，记录错误并标 `BLOCKED`，不得换用不可信来源。
7. 修改防火墙前必须确认当前 SSH 来源与端口已放行并具备云控制台/带外恢复手段。没有把握时不要开启可能断开连接的防火墙操作；记录现状并标 `BLOCKED`/`NOT RUN`。
8. 任一 `PASS` 必须有实际命令、退出码或可核验输出；未执行的检查只能标 `NOT RUN`/`BLOCKED`，不得把"模板存在""静态检查通过"写成实机通过。
9. **不要向默认部署加回 `cap_add: [NET_BIND_SERVICE]`、`privileged: true` 或 `user: root`** 来绕过问题；D1 已证明前者在非 root 容器 + host 网络下无效。如果测试中需要探索 443，只能作为**非默认**实验单独记录（或标 `NOT RUN`），不得影响默认路径结论；对外 443 的宿主层 UDP 重定向（需保留源 IP）是可选方案，本轮**不要求**验证。

---

## 4. 环境要求与前置记录

### 4.1 建议环境

- 架构：`x86_64`（arm64 可附加，本任务书以 amd64 为主）
- 发行版：Ubuntu 22.04/24.04、Debian 12 等带 systemd 的 Linux
- root 或可 `sudo` 的管理员账号；有控制台或 ssh 访问
- Go **1.27.5** 精确版本（`go version` 确认）
- GCC / libc 开发工具（供 `go test -race` 使用；Debian/Ubuntu 可安装 `build-essential`）
- Docker Engine 20.10+ 与 Docker Compose v2；Docker 守护进程可访问并可拉取 Docker Hub 与 `gcr.io` 镜像；CLI 含 `docker compose config` 子命令
- Git CLI（D2 的修复仍用临时 git 仓库验证忽略语义；仅交叉编译检查不需要 git 历史）；`tar`、`gzip`、`sha256sum`、`ss`、`python3`（回显替身）
- 测试机有足够空闲磁盘（Docker 镜像与 Go 构建缓存）；时间同步正常（`timedatectl`）

若缺少 Go/GCC/Docker 且测试机所有者授权且为一次性主机，可安装；否则在报告中说明并标 `BLOCKED`，不得伪称通过。

### 4.2 前置记录（报告第 2 节会用到的环境信息）

采集并脱敏记录：

```bash
uname -a
cat /etc/os-release
go version
gcc --version | head -n 1
git --version
docker --version
docker compose version
systemctl is-system-running
timedatectl status | sed -n '1,8p'
id
sudo -n true; echo "sudo_exit=$?"
sudo ss -lunp | grep -E ':(443|8443|18443)\b' || true
sudo ss -lntp | grep -E ':(443|8443|18443)\b' || true
docker ps -a --format '{{.Names}} {{.Status}}'
```

记录：主机名/公网地址可只写"已脱敏/测试机"而非真实值；确认 `8443/udp` 是否空闲（v0.1.0 测试可能留下旧容器/监听，先按其报告确认清理状态），是否已有 `gamelink-server` 容器、`gamelink` 用户、`/etc/gamelink`、`/var/lib/gamelink`、systemd 单元。若 `8443/udp` 被未知服务占用，不要覆盖，报告冲突并改用专用主机/端口说明（Docker 默认路径被占用时相关项标 `BLOCKED`/`FAIL`，见第 8 节）。

### 4.3 工作目录与隔离

```bash
export BASE=/tmp/game-link-v011-retest
export WORK="$BASE/work"
export SECRETS="$BASE/secrets"
mkdir -p "$WORK" "$SECRETS" "$BASE/logs" "$BASE/delivery"
chmod 755 "$BASE" "$WORK" "$BASE/logs"
chmod 700 "$SECRETS"
# 以普通（非 077）umask 解压归档，得到 $WORK/game-link-0.1.1，确保阶段 A5 的普通用户可读源码；
# 只把测试凭据放在 $SECRETS（700），捕获 init/stdout 时在子 shell 中 `umask 077` 或写入后 `chmod 600`。
tar -xzf "$BASE/delivery/game-link-v0.1.1-source.tar.gz" -C "$WORK"
ls -ld "$WORK/game-link-0.1.1"
[ ! -e "$WORK/game-link-0.1.1/.git" ] && echo no-git
```

建议把命令输出保存到 `$BASE/logs/<测试ID>.log`；包含密钥的输出只保存在 `$SECRETS/`，最终报告不得粘贴。

---

## 5. 测试任务与验收标准

状态只能使用：`PASS`、`FAIL`、`BLOCKED`、`NOT RUN`。  
`BLOCKED`/`NOT RUN` 需写原因；`FAIL` 需写最小复现、预期/实际、严重度。

### 阶段 A：源码构建、完整测试、竞态检测与 D3/D4 定点复测（Linux 原生）

在 `$WORK/game-link-0.1.1`（无 `.git` 的归档解压结果）执行。

| ID | 任务 | 命令要点 | 通过标准 |
|---|---|---|---|
| **A0** | 归档与源码确认 | 见第 2.2 节：`sha256sum -c` 核对交付的 `SHA256SUMS`；确认无 `.git`、顶层目录 `game-link-0.1.1/`、关键文件存在；核对 `deploy/Dockerfile` 的 `ARG VERSION=0.1.1`、`EXPOSE 8443/udp` 与 `deploy/docker-compose.yml` 含 `init --listen 0.0.0.0:8443`、无 `cap_add`/`NET_BIND_SERVICE` | 哈希与 `SHA256SUMS` 完全一致；`no-git`；目录与关键文件完整；模板关键行与 v0.1.1 一致 |
| **A1** | 归档内格式/vet/完整测试/构建（D2 核心） | 见下方 A1 命令块：`gofmt -l`、`go vet ./...`、**`go test -count=1 ./...`**、`go build ./...`、构建 server/CLI 并核对 `version` | `gofmt` 无输出；`go vet ./...` exit 0；**`go test -count=1 ./...` exit 0 且全部包 ok（包括 `tests` 包的 `TestQA09*` 与 `TestQA10*`，无 `not a git repository` 失败）**；`go build ./...` exit 0；server 构建输出 `gamelink-server 0.1.1 (protocol v1)`，client 输出 `gamelink-client 1.0.0 (协议版本 1)` |
| **A2** | 竞态检测 | 见下方 A2 命令块：`CGO_ENABLED=1 go test -race -count=1 ./...`（确保可找到 gcc） | exit 0；输出无 `WARNING: DATA RACE`；记录各包耗时。**不可用 `-race=false` 或跳过** |
| **A3** | **D3 定点**：Linux 上的 QA09 运行产物审查 | `go test ./tests/ -run 'TestQA09' -count=1 -v`；可另加 `-count=3` 多轮 | `TestQA09_RepositoryHygieneAndSecretScan` 与 `TestQA09_RuntimeArtifactsContainNoKeys` 均 PASS；运行产物日志显示 host/member 均 `backend=file-test-fallback`、`secret store=secrets.json`、`mode=0600`、`GLFILE1 magic`，无 `unexpected secret store file`/`secrets.dat` 误报；日志 `secrets.json: test-only file-test-fallback container on linux ...` 明确是测试专用回退。其它 `config.json`/`state.json` 等文件仍无明文密钥/邀请码/载荷 |
| **A4** | **D4 定点**：重连回归多轮稳定 | 见下方 A4 命令块：两个测试各 `-count=20 -v` | `TestMemberHostOnlineNotStaleAfterStatefulRestart`：**20/20 PASS**（每轮含 3 个子轮，共 60/60 子轮 PASS）；`TestAutoReconnectAfterStatefulServerRestart`：**20/20 PASS**；两者 exit 0、0 FAIL。若任一轮失败：保留完整失败输出，按说明重跑至少 2 次并记录每次结果，**判 FAIL**，不要当作偶发忽略 |
| **A5**（建议回归，非本次修复引入） | Unix 属主保留（root 与非 root） | 见下方 A5 命令块：root 与普通用户各跑 `TestInit\|TestPreserveOwner` | 两分支实际执行且 `PASS`（不是 `[no tests to run]` 或 skipped）；若 v0.1.0 报告已覆盖且时间有限，至少完成 root 分支并说明；未执行标 `NOT RUN` |

A1 命令：

```bash
cd "$WORK/game-link-0.1.1"
go version
gofmt -l $(go list -f '{{.Dir}}' ./...)
go vet ./...
go test -count=1 ./...
echo "go_test_exit=$?"
go build ./...
mkdir -p bin
go build -trimpath -ldflags "-s -w -X main.version=0.1.1" -o bin/gamelink-server ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version    # 期望 gamelink-server 0.1.1 (protocol v1)
./bin/gamelink-client version    # 期望 gamelink-client 1.0.0 (协议版本 1)
sha256sum bin/gamelink-server bin/gamelink-client
```

> 说明：`tests` 包含真实回环 QUIC、真实 TCP/UDP 转发、并发/重连/限流与仓库扫描，完整 `./...` 可能需要数分钟；请等待全部结束。预期输出中 `tests` 包会运行 `TestQA09*`（含 Linux 分支）与 `TestQA10*`（临时 git 仓库中验证忽略语义，日志会显示源码树本身不是 git 工作树、仅跳过额外复核），不应出现 `fatal: not a git repository`。若 `go test -count=1 ./...` 有失败，保留完整输出，再单独对失败包用 `-count=1 -v` 取证；要求 exit 0 才算 A1 PASS。

A2 命令：

```bash
cd "$WORK/game-link-0.1.1"
gcc --version | head -n 1
CGO_ENABLED=1 go test -race -count=1 ./...
echo "race_exit=$?"
```

> 说明：`-race` 下 `tests`/`client`/`server` 耗时可能明显变长（数分钟到十几分钟），需等待完整结束。若因环境缺少 gcc/CGO 失败，标 `BLOCKED` 并写明缺失项，不得写成 PASS。若有偶发失败，保留完整输出，对同一命令重跑至少 2 次并在报告记录每次结果。

A3 命令（D3）：

```bash
cd "$WORK/game-link-0.1.1"
go test ./tests/ -run 'TestQA09' -count=1 -v 2>&1 | tee "$BASE/logs/A3-d3-qa09.log"
echo "d3_exit=${PIPESTATUS[0]}"
grep -nE 'backend=|test-only file-test-fallback|secrets\.json|FAIL' "$BASE/logs/A3-d3-qa09.log" || true
```

> 预期关键日志（脱敏摘要）：两条 `client data dir verified: backend=file-test-fallback secret store=secrets.json, ... other file(s) free of plaintext secrets/payload`，以及 `secrets.json: test-only file-test-fallback container on linux (backend=file-test-fallback, mode=0600, GLFILE1 magic, ...)`。若测试仍报 `unexpected secret store file secrets.json`、找不到 `secrets.dat` 或把测试回退误报为产品泄漏，则 D3 未修好，判 FAIL 并附原始输出。**注意：Linux 上没有 DPAPI；`secrets.json` 是仅用于自动化测试的回退容器（0600、`GLFILE1` 魔数，内部为测试临时明文），不是产品密钥保护方案，不应复制到生产环境；Windows 的 DPAPI 断言仍保持严格，但只能在 Windows 上运行。**

A4 命令（D4，多轮）：

```bash
cd "$WORK/game-link-0.1.1"
go test ./client/ -run 'TestMemberHostOnlineNotStaleAfterStatefulRestart' -count=20 -v > "$BASE/logs/A4-d4-member.log" 2>&1
echo "member_count20_exit=$?"
grep -c '^--- PASS: TestMemberHostOnlineNotStaleAfterStatefulRestart' "$BASE/logs/A4-d4-member.log"
go test ./client/ -run 'TestAutoReconnectAfterStatefulServerRestart' -count=20 -v > "$BASE/logs/A4-d4-auto.log" 2>&1
echo "auto_count20_exit=$?"
grep -c '^--- PASS: TestAutoReconnectAfterStatefulServerRestart' "$BASE/logs/A4-d4-auto.log"
```

> 预期：`member_count20_exit=0`、PASS 行计数 `20`（子轮 `round=` 共 60 个 PASS），`auto_count20_exit=0`、PASS 行计数 `20`。耗时参考（Windows 开发机）：前者约 100 s，后者约 33 s；Linux 耗时可能不同。若时间充裕，可另在 A2 可用的环境下追加 `-race -count=5` 的同类稳定性抽检（不替代 A2）。

A5 命令（Unix 属主回归；root 分支）：

```bash
ROOT_BASE=/tmp/game-link-v011-retest
sudo env GOCACHE="$ROOT_BASE/gocache-root" GOPATH="$ROOT_BASE/gopath-root" GOTMPDIR="$ROOT_BASE/tmp-root" \
  bash -c 'mkdir -p "$GOTMPDIR" && cd /tmp/game-link-v011-retest/work/game-link-0.1.1 && go test ./server/ -run "TestInit|TestPreserveOwner" -count=1 -v'
```

A5 命令（非 root 分支；把 `<TEST_USER>` 换成测试机已有普通用户或由管理员在一次性测试机创建的临时用户）：

```bash
NONROOT_HOME=/tmp/game-link-v011-retest/home-nonroot
NONROOT_CACHE=/tmp/game-link-v011-retest/gocache-nonroot
sudo install -d -o <TEST_USER> -g <TEST_USER> -m 700 "$NONROOT_HOME" "$NONROOT_CACHE" /tmp/game-link-v011-retest/gopath-nonroot /tmp/game-link-v011-retest/tmp-nonroot
sudo -u <TEST_USER> env HOME="$NONROOT_HOME" GOCACHE="$NONROOT_CACHE" GOPATH=/tmp/game-link-v011-retest/gopath-nonroot GOTMPDIR=/tmp/game-link-v011-retest/tmp-nonroot \
  bash -c 'cd /tmp/game-link-v011-retest/work/game-link-0.1.1 && go test ./server/ -run "TestInit|TestPreserveOwner" -count=1 -v'
```

> 源码归档若由 root 解压为不可读权限，请先确保 `<TEST_USER>` 对源码目录可读（仅测试副本，不改原归档）。A5 的属主保留实现 v0.1.1 未改动，A2 的 `-race ./...` 也会运行平台无关与适用于当前用户的测试；A5 用于显式确认 root 与非 root 两个 Unix 分支都实际执行。

---

### 阶段 B：Docker / Docker Compose 新默认路径 8443/udp 实机部署（P0，D1 核心复测）

**前提**：使用第 2.2 节归档解压出的**独立测试副本**（例如 `cp -a "$WORK/game-link-0.1.1" "$WORK/docker-copy"`），避免污染原始源码；确认测试机 `8443/udp` 空闲（不要在已有生产容器的宿主机上直接运行；容器名固定为 `gamelink-server`）。**本轮默认路径是 `8443/udp`，不要再按 443 验收；不要加回 `cap_add`、`privileged` 或 root。**

| ID | 任务 | 命令/检查要点 | 通过标准 |
|---|---|---|---|
| **B1** | 镜像构建与内容（版本 0.1.1） | 见下方 B1 命令；`docker build --build-arg VERSION=0.1.1 -f deploy/Dockerfile -t gamelink-server:local .` 或 `cd deploy && docker compose build`；`docker run --rm gamelink-server:local version`；`docker image inspect` | 构建 exit 0；`version` 输出 `gamelink-server 0.1.1 (protocol v1)`；`docker compose build` 默认（不另传参数）产物同样为 0.1.1；镜像 `User=65532:65532`、`ExposedPorts` 仅 `8443/udp`（无 `443/udp`）、基于无 shell 的 distroless 运行层；构建过程只用固定基础镜像，无密钥进入镜像 |
| **B2** | Compose 配置解析 | `cd "$WORK/docker-copy/deploy"`；`docker compose config > "$BASE/logs/B2-compose-config.yaml"`；`docker compose config --images`；`docker compose build`；人工/脚本核对文本与解析结果 | 配置有效；`network_mode: host`、`read_only: true`、`user: "65532:65532"`、`cap_drop: [ALL]`、**无 `cap_add`（`NET_BIND_SERVICE` 不得出现）**、`no-new-privileges:true`、`tmpfs /tmp`、唯一卷 `./data:/var/lib/gamelink`、`command: ["run"]`（无 `--listen` 覆盖）、`healthcheck` 为 exec 形式、无 `ports:`；生效配置不含低端口 443/udp 默认；compose 注释/文档含 `init --listen 0.0.0.0:8443` 与 `127.0.0.1:8443` |
| **B3** | 初始化（`--listen 0.0.0.0:8443`）与文件权限 | 见下方 B3 命令：`mkdir -p deploy/data && sudo chown -R 65532:65532 deploy/data && sudo chmod 700 deploy/data`；`docker compose run --rm gamelink-server init --listen 0.0.0.0:8443` | init exit 0；stdout 含一次性建房密钥与证书指纹（仅存 `$SECRETS`，不进报告）；配置中 `"listen": "0.0.0.0:8443"`；`deploy/data/server.json`、`certs/` 存在且 owner/group=`65532:65532`，私钥 `0600`、配置/证书 `0644`；配置中**无建房密钥明文**（`glhost_` 命中 0）；建房密钥不在任何持久文件中 |
| **B4** | 启动、健康检查与端口（默认 8443/udp） | `docker compose up -d`；等待 `healthy`（给足 `start_period` 与 30s 间隔，最多约 90s）；`docker compose ps`；`docker inspect --format ... gamelink-server`；`docker compose logs --no-color --tail=100`；`docker compose exec gamelink-server /usr/local/bin/gamelink-server healthcheck`；`sudo ss -lunp`、`sudo ss -lntp` | 容器 `running` 且 health=`healthy`；内置 `healthcheck` exit 0（探测由 `listen` 推导的 `127.0.0.1:8443`；可用 `docker inspect` 的 Health.Log 或 `exec` 确认）；宿主只见 `gamelink-server` 对 **UDP 8443** 的监听（无 `gamelink-server` 对 `443/udp` 的监听），无 TCP 监听、无意外端口；日志含监听地址 `0.0.0.0:8443`，无 panic/`permission denied`/重启循环 |
| **B5** | 容器加固实况（无 cap_add） | `docker inspect` 逐项读取；`docker top gamelink-server` | 进程 UID/GID 为 65532（非 root）；`ReadonlyRootfs=true`；`NetworkMode=host`；`CapDrop=[ALL]` 且 **`CapAdd` 为空（不含 `NET_BIND_SERVICE`）**；`SecurityOpt` 含 `no-new-privileges`；唯一 bind 卷为 `deploy/data:/var/lib/gamelink`；`/tmp` 为 tmpfs；容器健康检查存在；未使用 privileged |
| **B6** | 真实服务端 TCP+UDP 端到端（8443） | 见下方「E2E 场景」；使用归档构建的 `bin/gamelink-client` 连接 **`127.0.0.1:8443`** | 房主 `host add` 登记 `127.0.0.1:8443` + 固定指纹；建房、声明一条 TCP 与一条 UDP 服务、生成邀请码、第二成员 CLI 导入成功；经成员回环地址 `127.77.0.x` 的 TCP 回显与 UDP 回显内容一致；`members list` 显示成员在线；踢人后该成员进入终态 `KICKED`/`removed=true`、监听释放、房主成员列表清空；服务端日志不含明文载荷/密钥 |
| **B7** | 优雅停止、状态持久化与恢复 | `docker compose stop`；`docker inspect --format '{{.State.ExitCode}}' gamelink-server`；检查 `deploy/data/data/state.json`（仅元数据、0600、owner 65532）；`docker compose start`；等待 healthy；让房主/成员 CLI 自动重连并再次验证 TCP/UDP 回显 | stop 后容器退出码 0（若被 SIGKILL 或非 0 判 FAIL，保留 `docker inspect` 与日志）；state 文件生成、权限正确、无明文建房密钥/邀请密钥/载荷；start 后 healthy；重连成功且同一房间/邀请/成员关系保留（成员恢复、回显再次通过；不得出现永久 `NeedsInvite`/错误终态） |
| **B8** | 密钥/日志/配置泄漏检查与清理 | 检查 `deploy/data` 树、镜像层/镜像历史、容器 env/logs（检索 `glhost_`、`GLI1-`、`BEGIN PRIVATE KEY`、`secrets.dat`、`secrets.json` 等）；`docker compose down`；清理测试副本/密钥/CLI 数据目录 | 服务端持久文件与日志中无建房密钥明文、无邀请码明文、无私钥材料、无测试载荷（仅记录"命中 0 次"或脱敏摘要）；测试后容器/网络已移除，无残留 `gamelink-server` 监听（`ss -lunp` 不再见 8443）；临时 CLI 数据目录与密钥已删除；清理确认写入报告。若留下镜像供复查需注明 |

B1 参考：

```bash
cd "$WORK/game-link-0.1.1"
docker build --build-arg VERSION=0.1.1 -f deploy/Dockerfile -t gamelink-server:local .
echo "docker_build_exit=$?"
docker run --rm gamelink-server:local version
docker image inspect gamelink-server:local --format 'User={{.Config.User}} ExposedPorts={{json .Config.ExposedPorts}}'
# 另验证 compose 默认构建也产出 0.1.1（B2 会再次执行 docker compose build）：
cd "$WORK/docker-copy/deploy" && docker compose build
docker run --rm gamelink-server:local version    # 期望仍为 gamelink-server 0.1.1 (protocol v1)
```

> 注意：两次构建使用同一 `gamelink-server:local` 标签；若先 `docker build` 后 `docker compose build`，镜像 ID 可能不同，建议记录 `docker image inspect --format '{{.Id}}'`，并确认两者 `version` 均为 0.1.1。不要在构建参数里省略 `VERSION` 后误把旧镜像当作结果。

B2 参考：

```bash
cd "$WORK/docker-copy/deploy"
docker compose config > "$BASE/logs/B2-compose-config.yaml"
echo "compose_config_exit=$?"
grep -nE 'init --listen 0\.0\.0\.0:8443|127\.0\.0\.1:8443' docker-compose.yml
# 生效配置核对（解析后）：确认没有 cap_add/NET_BIND_SERVICE、没有 ports、没有 443、command 为 run
grep -nE 'network_mode|read_only|user|cap_drop|cap_add|NET_BIND_SERVICE|no-new-privileges|tmpfs|command|healthcheck|published|ports' "$BASE/logs/B2-compose-config.yaml" || true
docker compose config --images
docker compose build
echo "compose_build_exit=$?"
```

> 若 `docker compose config` 对未设置的键输出空列表/省略，请以语义为准：`cap_add` 必须不存在或为空；`command` 必须是 `["run"]`/`run`（不含 `--listen`）；不得有 `published`/`ports`。不要只做文本 grep 就判通过：`docker compose config` 解析结果才是生效配置。

B3 参考：

```bash
cd "$WORK/docker-copy/deploy"
mkdir -p deploy/data
sudo chown -R 65532:65532 deploy/data
sudo chmod 700 deploy/data
( umask 077
  docker compose run --rm gamelink-server init --listen 0.0.0.0:8443 > "$SECRETS/B3-init.stdout" 2> "$BASE/logs/B3-init.stderr"
  echo "init_exit=$?" )
# 以下输出不含密钥，可保存到报告：
sudo stat -c '%u:%g %a %n' deploy/data/server.json deploy/data/certs/server.crt.pem deploy/data/certs/server.key.pem
grep -n '"listen"' deploy/data/server.json            # 必须为 "listen": "0.0.0.0:8443"
grep -c 'glhost_' deploy/data/server.json             # 必须为 0（不要打印密钥内容）
sudo ls -la deploy/data deploy/data/certs
```

> **常见错误要识别**：若 `init` 时漏写 `--listen 0.0.0.0:8443`，`init` 仍会 exit 0，但配置会写成默认 `"listen": "0.0.0.0:443"`，随后 `docker compose up -d` 会因非 root 绑定 443 `permission denied` 反复重启。这属于测试执行错误或旧配置残留，不要误判为 v0.1.1 新默认路径失败；清理该次生成的 `deploy/data`（仅本次测试新建的数据）后按正确命令重做，并在报告注明。真正的 D1 复测必须从 `init --listen 0.0.0.0:8443` 开始。

B4/B5 参考：

```bash
cd "$WORK/docker-copy/deploy"
docker compose ps
docker inspect --format '{{.State.Status}} health={{if .State.Health}}{{.State.Health.Status}}{{end}} exit={{.State.ExitCode}}' gamelink-server
docker inspect --format 'User={{.Config.User}} Readonly={{.HostConfig.ReadonlyRootfs}} Network={{.HostConfig.NetworkMode}} CapDrop={{.HostConfig.CapDrop}} CapAdd={{.HostConfig.CapAdd}} Security={{.HostConfig.SecurityOpt}} Tmpfs={{json .HostConfig.Tmpfs}} Mounts={{range .Mounts}}{{.Source}}:{{.Destination}}:{{.RW}} {{end}} Privileged={{.HostConfig.Privileged}}' gamelink-server
docker top gamelink-server
docker compose logs --no-color --tail=100 gamelink-server
docker compose exec gamelink-server /usr/local/bin/gamelink-server healthcheck; echo "health_exec_exit=$?"
docker inspect --format '{{json .State.Health.Log}}' gamelink-server
sudo ss -lunp | grep -E ':(443|8443|18443)\b' || true
sudo ss -lntp | grep -E ':(443|8443|18443)\b' || true
```

> 通过时应看到 `gamelink-server` 的 UDP 监听含 `8443`（典型为 `0.0.0.0:8443` 或 `*:8443`），且没有 `gamelink-server` 对 `443` 的监听；`CapAdd` 为空（`[]`、`null` 或 `<no value>`，绝不能是 `[NET_BIND_SERVICE]`）。若测试机本来就有其他服务占用 443，请记录该进程归属，不归因于 Game Link，也不要终止它。

**关于默认 8443 被占用**：若专用测试机上 `8443/udp` 被未知服务占用：不要杀未知进程。记录冲突；B1/B2 镜像与模板、B5 加固检查（在能启动时）仍需测试；默认 `8443/udp` 的启动/健康/E2E/恢复项按原因标 `BLOCKED`（环境原因）或 `FAIL`（若由 v0.1.1 模板/实现导致），**不能把改端口或 443 配置的结果写成默认路径通过**。

B8 检查注意：不要把真实密钥写进报告；用命令检索并仅记录"命中 0 次"或脱敏摘要。`deploy/data/data/state.json` 允许包含房间/成员**公钥**、邀请哈希等元数据，但不允许明文密钥。Linux 上 `gamelink-client` 的测试数据目录（`$HDATA`/`$MDATA`）按设计使用测试回退 `secrets.json`（0600、`GLFILE1` 魔数，仅自动化测试用），属于临时测试凭据，必须放在 `/tmp/game-link-v011-retest/` 下并在清理阶段删除，不能复制进仓库或当作产品输出。

---

### 阶段 C：systemd 原生 443 路径（抽检/按可选，非本轮 P0）

**说明**：D1 修订只改 Docker 默认部署与版本；`deploy/gamelink-server.service` 与二进制 `init` 默认 `0.0.0.0:443` 均未变。若 v0.1.0 测试报告已完成 C1–C6 且无未决问题，本轮**抽检 C1–C4** 即可；若未覆盖/有疑虑/时间允许，按原任务书 [`server-test-agent-brief.md`](server-test-agent-brief.md) 阶段 C 完整复测（把源码目录替换为 `$WORK/game-link-0.1.1`，构建版本 `0.1.1`）。仅限**专用一次性测试机**；共享主机或非 root 无权限时标 `BLOCKED`/`NOT RUN` 并说明，不阻断 Docker 结论。

**前提**：先确认阶段 B 容器已停止（`docker compose down`），443/udp 空闲，无既有 `gamelink-server` unit/用户/目录。使用阶段 A 构建的 `bin/gamelink-server`（版本 0.1.1）。

| ID | 任务 | 命令/检查要点 | 通过标准 |
|---|---|---|---|
| **C1** | 安装二进制与目录/用户 | 按 `deploy-systemd.md` §2–§3 安装 `$WORK/game-link-0.1.1/bin/gamelink-server` 到 `/usr/local/bin/gamelink-server`，创建 `gamelink` 系统用户、`/var/lib/gamelink` 0700、`/etc/gamelink` 与 `certs/` `root:gamelink 0750` | `version` 输出 `gamelink-server 0.1.1 (protocol v1)`；权限/属主符合文档；`gamelink` 无登录 shell |
| **C2** | root 初始化（原生默认 443）与权限收尾 | `sudo /usr/local/bin/gamelink-server init --config /etc/gamelink/server.json --cert /etc/gamelink/certs/server.crt.pem --key /etc/gamelink/certs/server.key.pem --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay"`；按文档一次性 `chown/chmod` 收尾 | init exit 0；stdout 仅出现一次建房密钥（保存到 `$SECRETS`，报告打码）；配置 `listen=0.0.0.0:443` 且无建房密钥明文；收尾后权限符合 `deploy-systemd.md`（config `root:gamelink 0640`、cert `0644`/`0640` 按文档、key `gamelink:gamelink 0600`）；记录证书指纹供核对 |
| **C3** | 单元安装、启动与运行身份 | `sudo install -m 0644 deploy/gamelink-server.service /etc/systemd/system/gamelink-server.service`；`sudo systemctl daemon-reload`；`sudo systemctl enable --now gamelink-server`；`systemctl status`；`ps -eo user,group,pid,comm,args \| grep gamelink-server`；`systemctl show gamelink-server -p User -p Group -p MainPID -p AmbientCapabilities -p NoNewPrivileges -p ProtectSystem -p ReadWritePaths -p StateDirectory` | 服务 `active (running)`，`MainPID` 对应用户 `gamelink`（非 root）；仅具备 `CAP_NET_BIND_SERVICE`（ambient）；`NoNewPrivileges=true`、`ProtectSystem=strict`、`ReadWritePaths`/`StateDirectory` 生效；无启动失败/重启循环 |
| **C4** | 健康检查、监听（443）与日志 | `sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json`；`sudo ss -lunp`/`sudo ss -lntp`；`sudo journalctl -u gamelink-server -n 100 --no-pager` | healthcheck 输出 `ok ...` 且 exit 0；仅 `gamelink-server` 的预期 UDP 监听（原生默认 `443`，仍可绑定）；无 TCP 监听；journal 无建房密钥/邀请码/私钥/测试载荷；无 panic/权限拒绝/反复重启 |
| **C5**（按可选） | `--rotate-host-key` 属主保留与生效 | 按原任务书 C5 步骤（客户端/认证地址用原生 `127.0.0.1:443`，不要套用 Docker 的 8443；密钥输出写入 `$SECRETS/rotate.out`） | 原 config/cert/key 属主与权限保持、证书哈希/指纹不变、state 不改写；rotate exit 0；重启后 active；旧建房密钥认证被 `UNAUTHORIZED` 拒绝、新密钥可认证 |
| **C6**（按可选） | systemd 上 E2E、重启恢复与清理 | 在 systemd 服务上执行与 B6/B7 相同的客户端 E2E（服务端地址为 `127.0.0.1:443`）；`sudo systemctl restart gamelink-server` 后再次验证；`sudo systemctl stop gamelink-server` 检查退出状态/日志；清理本次创建的资源 | TCP+UDP 回显成功、成员在线/踢人语义正确；restart 后 active、healthcheck 通过、同一房间/成员自动恢复并再次回显；stop 正常退出（`ExecMainStatus=0`），状态文件保留且无明文密钥；测试后无残留进程/监听 |

> C 阶段如未执行或部分执行：在报告中逐项写 `NOT RUN`/`BLOCKED` 及原因（如无 systemd、共享主机、时间不足），不得用临时容器冒充宿主 systemd。原生/systemd 默认仍为 443/udp 是设计事实；不要求 Docker 用户改用 443。

---

## 6. E2E 功能测试细节（B6/C6 共用）

目标：不依赖 Go 内部测试，直接运行**真实编译的 Linux `gamelink-server`（Docker 或 systemd 部署）+ 真实 `gamelink-client` CLI**，验证部署后的实际行为。

### 6.1 准备本地回显目标

在测试机 `127.0.0.1` 上启动两个回显服务（建议使用 Python 临时脚本或 `socat`/`nc` 等测试替身，只监听回环）：

- TCP 回显：`127.0.0.1:39001`（收到什么原样返回）
- UDP 回显：`127.0.0.1:39002`（收到什么原样返回；若用 `ECHO:` 前缀需在客户端断言对应内容）

不要将回显端口绑定到 `0.0.0.0`；测试结束停止这些进程，临时脚本放进 `/tmp/game-link-v011-retest/` 并在清理时删除。

### 6.2 房主 CLI 操作（示例，具体输出以 `gamelink-client --help`/`help` 为准）

- **Docker 默认路径（B6）**：服务端地址用 **`127.0.0.1:8443`**。
- **systemd 原生路径（C6）**：服务端地址用 `127.0.0.1:443`。
- `HOST_KEY` 为 `init` 打印的 `glhost_...`，`FINGERPRINT` 为 init 的证书指纹；均从 `$SECRETS` 读取，不写死在报告。

```bash
cd "$WORK/game-link-0.1.1"
CLIENT=./bin/gamelink-client
HDATA=/tmp/game-link-v011-retest/host-data
MDATA=/tmp/game-link-v011-retest/member-data
mkdir -p "$HDATA" "$MDATA" && chmod 700 "$HDATA" "$MDATA"
SERVER=127.0.0.1:8443        # Docker 默认路径；systemd 原生抽检时为 127.0.0.1:443
# 1) 添加房主服务器并固定指纹（可能需先 host add 再 host trust --server ... --fingerprint，按实际命令输出处理）
#    参考：$CLIENT --data-dir "$HDATA" host add --server "$SERVER" --host-key "$HOST_KEY" --fingerprint "$FINGERPRINT"
# 2) 创建网络（输出 network_id；也可 --json 便于解析）
# 3) 添加 TCP、UDP 两个服务：
#    service add --network "$NID" --name EchoTCP --protocol tcp --local-port 39001 --external-port 39001
#    service add --network "$NID" --name EchoUDP --protocol udp --local-port 39002 --external-port 39002
# 4) 生成邀请码（1d 或长期均可）：
#    invite new --network "$NID" --ttl 1d
# 5) 后台启动房主：$CLIENT --data-dir "$HDATA" run --network "$NID" > "$BASE/logs/host-run.log" 2>&1 &
```

成员 CLI（独立 `--data-dir`）：

```bash
# 导入邀请码（邀请码约 216 字符，存 $SECRETS；使用 --code 或位置参数）
# "$CLIENT" --data-dir "$MDATA" member import --device-name "Linux Test Member" --code "$INVITE" > "$BASE/logs/member-import.log" 2>&1
# 查看成员回环地址（如 127.77.0.1）；仅查看本地档案不带在线状态，以 run 日志/监听为准
# "$CLIENT" --data-dir "$MDATA" status
# 后台启动成员：$CLIENT --data-dir "$MDATA" run > "$BASE/logs/member-run.log" 2>&1 &
```

> CLI 的 `run` 是前台进程，需要由测试脚本在后台运行并保存 PID 以便清理；等待约 2–5 秒直到成员回环监听出现。输出格式请以实际 `help` 为准，这里只列关键命令与参数。所有密钥/邀请码只存入 `$SECRETS`（`chmod 700` 目录、文件 `600`），命令日志若包含敏感值，报告必须打码。Linux 上 CLI 数据目录中的 `secrets.json` 为测试回退容器（0600，仅自动化测试用），清理时一并删除。

### 6.3 必须验证的断言

1. **TCP 转发**：连接成员客户端本地映射地址 `127.77.0.x:39001`（以 `status`/导入输出为准），发送一段包含唯一测试标记的数据（如 `GAMELINK_TEST_TCP_<随机>`），收到完全相同字节/字符串；换用另一段数据再做一次也可。
2. **UDP 转发**：向 `127.77.0.x:39002` 发送唯一标记（建议 ≤1KB），收到正确回显；建议再测一个大包（如 2–5KB）观察分片/重组是否正常，记录结果（UDP 分片丢片即丢弃是文档已知边界，不要求弱网）。至少小包必须通过。
3. **成员与房间状态**：房主 CLI `members list --network "$NID"` 显示成员在线；若房主 `run` 正在运行时用另一 CLI 进程执行管理命令，可能按协议触发**房主会话接管**（新连接成为该房间唯一房主会话、旧 run 自动重连）。这是已记录行为，不是缺陷；等待原 `run` 重连或调整操作顺序，不要误判。不得因接管失败而重复生成邀请码，除非测试明确要验证轮换。
4. **踢人**：通过房主 CLI `member kick --network "$NID" --member-id <ID>` 踢出测试成员（若需要先使用 `members list` 取得 ID；注意同上接管提示）。预期成员 `status` 出现终态 `state=error, error_code=KICKED, removed=true`，成员监听关闭；`members list` 返回空；对 `127.77.0.x:39001` 的 TCP 连接失败（`Connection refused`）。房主提示应说明"只吊销设备、不吊销邀请码；如需阻断旧邀请码请更换邀请码"。
5. **邀请码轮换（可选但建议）**：`invite new` 重新生成邀请码；旧邀请码对新加入失败（`INVITE_INVALID`）；已加入成员不受影响，直到被踢。若时间有限可仅执行自动化测试并标 `NOT RUN`。
6. **重启恢复**：在 B7/C6 的部署服务重启后，确认房主 `run`、成员 `run` 自动重连；同一成员身份恢复；再次通过 `127.77.0.x:39001/39002` 回显成功；房主成员列表仍显示该成员在线（或在短时间后在线）。记录重启期间日志中的重连/接管提示，不能出现永久 `NeedsInvite`/错误终态。
7. **资源清理**：结束所有后台 `run` 进程与回显替身，确认没有遗留 `gamelink-client` 进程；删除 `$BASE` 前先保存脱敏后的报告证据，然后按权限要求 `rm -rf /tmp/game-link-v011-retest` 或至少 `shred -u` 测试密钥并删除目录。

> 说明：UDP 服务端不保证可靠传输，但本机回环/正常网络下小包应回显一致；若失败先确认回显替身绑定正确、服务声明 `--protocol udp` 且外部端口正确、客户端成员监听地址正确。Docker 默认路径下所有客户端/邀请码地址必须是 `宿主地址:8443`，不要混用 443。

---

## 7. 外部可达性与防火墙（条件执行）

**仅当测试执行方另有一台可发起 UDP/TCP 的真实外部主机，且云安全组/测试防火墙规则可控时执行。** 本轮默认端口为 **UDP 8443**。

- **E1 防火墙状态**：记录测试机当前防火墙（`ufw status verbose` / `nft list ruleset` / 云安全组描述）。若测试机是专用一次性测试机且允许调整，确认 SSH 已放行后只放行测试用 UDP 端口（Docker 默认 **8443/udp**；systemd 原生抽检为 443/udp，按实际执行的阶段）与受限来源的 SSH；**不要**开放 TCP 443、TCP 8443 或调试端口。若非专用主机或可能断开自身 SSH，则不要改动，标 `NOT RUN`/`BLOCKED` 并记录当前状态。
- **E2 外部 UDP 可达**：从外部主机用同版本 `gamelink-client`（或具备 QUIC 能力的测试工具）与邀请码连接测试机的公网地址 **`<TEST_HOST_PUBLIC_ADDRESS>:8443`**（Docker 默认路径）；预期 UDP 8443 可达、握手/健康探测成功、房主建房/成员加入与回显可经公网完成（至少验证可达与认证/建房，完整 E2E 若受限则说明）。若仅能测试本机回环/内网，明确写"仅本机验证，公网可达性未验证"。报告中用占位符，不写真实公网 IP/域名。
- **E3 非预期端口不可达**：从外部主机探测测试机 TCP 443、TCP 8443、其他未声明 TCP/UDP 端口应被拒绝/超时；若测试机未开放 UDP 443，确认 Game Link 默认不再依赖它；SSH 只对允许来源开放。不要扫描第三方主机。
- **可选（非 P0，不要求执行）**：若测试方要另行验证"对外 443 的宿主层 UDP 重定向到 8443"这一可选方案，必须单独记录为**非默认、需自行验证**的实验（检查重定向规则、保留真实客户端源 IP、返回路径与完整往返）；不得把它写成 v0.1.1 默认路径通过。未执行就标 `NOT RUN`。
- 记住：Docker/UFW 风险见 [security.md](security.md) 第 6 节；不要在 Docker 桥接模式下用 `-p` 发布端口并期望 UFW 阻断，也不要为了测试修改生产安全组。

---

## 8. 总体验收判定

### 8.1 本轮 P0（必须全部满足，否则不得判 v0.1.1 服务端 Linux 复测通过）

- **A0–A4 全 `PASS`**：
  - A0：归档哈希与交付的 `SHA256SUMS` 一致、归档无 `.git`、模板关键行符合 v0.1.1。
  - A1：在无 `.git` 归档内 `go test -count=1 ./...` exit 0，全部包 ok（含 D2 修复的 QA10 与 D3 修复的 QA09）；格式/vet/build 与版本输出正确。
  - A2：`CGO_ENABLED=1 go test -race -count=1 ./...` exit 0，无 `WARNING: DATA RACE`。
  - A3：Linux 上 `TestQA09*` 全部 PASS，日志明确显示 `file-test-fallback` + `secrets.json`（0600、`GLFILE1`）测试专用回退。
  - A4：两个 D4 重连测试各 `-count=20` 全部 PASS（TestMember 60/60 子轮、TestAutoReconnect 20/20，0 FAIL）。
- **B1–B8 全 `PASS`**，且必须是在 v0.1.1 归档的**新默认 Compose 模板 + `8443/udp`** 路径上取得：`init --listen 0.0.0.0:8443`、非 root `65532`、`CapDrop=[ALL]`、`CapAdd` 为空（无 `NET_BIND_SERVICE`）、`healthy`、`ss` 仅见 8443/udp、E2E TCP+UDP 经 `127.0.0.1:8443`、优雅停止 exit 0、状态持久化与恢复、清理完成。
- 无遗留 `FAIL` 级安全/功能缺陷；无敏感信息进入报告或公开产物。

### 8.2 非 P0 但仍须如实报告

- **A5**（Unix 属主保留回归）：建议执行并如实记录；未执行标 `NOT RUN` 并说明 v0.1.0 是否已覆盖。
- **C 阶段**（systemd 抽检/按可选）：按第 5 节执行能完成的项目；未执行/部分执行逐项标 `NOT RUN`/`BLOCKED` 与原因，不阻断本轮 Docker 聚焦复测结论，但不得把未抽检的 C 项写成 PASS。
- **E 阶段**（外部主机/防火墙）：有第二外部主机与权限时执行；否则 `NOT RUN` 并说明。E 未执行不阻断"本机实机验收"，但阻断"公网可达性"声明，不得宣称已验证公网。

### 8.3 判定规则

- **v0.1.1 聚焦复测 PASS**：A0–A4、B1–B8 全部 `PASS`，无未解释的 `FAIL`；A5/C/E 按上节如实报告。
- **FAIL**：任何 P0 项实际失败（包括归档内测试失败、任何 `DATA RACE`、D3 仍误报、D4 任一轮失败、Docker 镜像/版本不是 0.1.1、默认不是 8443/udp、出现 `cap_add`/`NET_BIND_SERVICE`、无法以非 root 绑定 8443、不健康、E2E 不通、状态丢失、明文密钥泄漏、退出码非 0 等）。
- **BLOCKED**：环境缺少必需条件（无 Go 1.27.5/GCC/Docker、无法拉取固定镜像或模块、无权限、`8443/udp` 被未知服务占用、共享主机禁止系统级修改等）。需写清阻塞原因和已完成的替代验证，**不能把 BLOCKED 写成 PASS**。
- 若 D2/D3/D4 中任一项在 Linux 上仍失败：保留原始输出并按缺陷报告，由开发方修复后重新安排回归。

---

## 9. 报告格式与交付要求

请输出一份中文 Markdown 报告（建议文件 `game-link-v0.1.1-server-linux-retest-report.md`），至少包含以下章节：

1. **结论摘要**：总体 `PASS/FAIL/BLOCKED`、各阶段通过/失败/阻塞/未执行数量、明确列出未测试项；明确写出"D1–D4 复测结果"与"默认路径为 8443/udp（修复后默认）"。
2. **环境信息**：脱敏后的 OS/内核/架构、Go/GCC/Git/Docker/Compose/systemd 版本、云主机类型可选、测试起止时间（标注时区）。
3. **被测对象**：归档文件名、交付的 `SHA256SUMS` 核对结果（逐行 OK 与 exit 0）、归档无 `.git` 确认、`gamelink-server version`/`gamelink-client version` 输出、构建的 server/CLI SHA-256（可提供哈希，不以附件形式发送）。
4. **逐项结果表**：`ID | 任务 | 状态（PASS/FAIL/BLOCKED/NOT RUN）| 命令/证据摘要 | 退出码`，覆盖 A0–A5、B1–B8、C1–C6、E1–E3；对 D1–D4 各自对应项加一句结论。
5. **关键原始输出摘录**：每项附脱敏后的关键输出（版本、健康状态、`docker inspect` 加固字段含 `CapDrop`/`CapAdd` 为空、`ss` 摘要、`stat`、A3 的 `file-test-fallback`/`secrets.json` 日志、A4 的 PASS 计数、`sha256sum -c` 结果、退出码）；长日志可放证据文件名，不要粘贴密钥/邀请码/私钥/完整运行数据。
6. **缺陷清单**（如有）：编号、严重度（blocker/high/medium/low）、复现步骤、预期/实际、原始错误（脱敏）、是否阻断、对应 D1–D4 哪项。不要在本任务中直接修代码。
7. **未实跑/阻塞说明**：逐项解释 C/E/A5 及任何 `BLOCKED`/`NOT RUN` 的原因与建议补测环境。
8. **清理确认**：容器/网络/测试进程/临时用户/临时目录/密钥文件是否已移除（含 `$HDATA`/`$MDATA` 的 `secrets.json`），测试机是否恢复原状；若保留任何测试资源需列明路径与原因。
9. **测试员/Agent 声明**：确认未修改源代码或部署模板、未推送、未操作生产环境；报告已脱敏；未把非默认 443/宿主机重定向结果写成默认路径通过。

**报告禁止内容**：真实 `glhost_...` 建房密钥、完整 `GLI1-` 邀请码、服务器私钥 PEM、`secrets.dat`/`secrets.json` 内容、用户真实公网 IP/域名/登录用户名/SSH 密钥、测试机真实敏感日志。需要展示时统一写 `<REDACTED>` 或仅给前缀/长度。测试证书指纹属于测试用公开值，可保留或打码。**注意**：Linux CLI 的测试数据目录 `secrets.json` 是测试专用回退容器，其内部明文密钥绝不可贴入报告。

**建议随报告提供的非敏感证据**：`sha256sum -c` 输出、`go version`/`gcc --version`/`git --version`/`docker version`/`docker compose version` 输出、`gofmt` 空输出、`go test -count=1 ./...` 摘要与 exit 0、`-race` 退出码（`race_exit=0`）、A3 的 `backend=file-test-fallback` 日志摘要、A4 的 PASS 计数（20/20、60/60、20/20）、B1 的 version 输出与镜像 ExposedPorts、B2 的 `docker compose config` 关键字段、B3 的 `listen` 行与 `stat`、B4 的 healthy/`health_exec_exit=0`/`ss` 8443、B5 的 `CapDrop=[ALL]`/`CapAdd` 为空、B6 的 E2E 回显长度/结果、B7 的退出码 0/state 权限/重连恢复、B8 的"命中 0 次"与清理确认、C/E 的实际证据或未执行说明。原始未脱敏日志不要交回。

---

## 10. 快速执行顺序（给执行 Agent）

1. 阅读第 3 节安全规则与第 1 节目标；确认测试机为授权的专用一次性 Linux 主机，记录环境与 443/8443 占用现状。
2. 把交付的归档与 `SHA256SUMS` 放入 `$BASE/delivery/`，按第 2.2 节校验；解压到 `$WORK`，确认无 `.git`、顶层目录 `game-link-0.1.1/`。
3. 执行阶段 A：A0（归档/模板）→ A1（无 `.git` 归档完整测试）→ A2（`-race`）→ A3（D3 Linux 分支）→ A4（D4 两个测试各 20 轮）→ A5（属主回归，建议）。
4. 制作独立副本 `$WORK/docker-copy`，执行阶段 B：B1（镜像/版本）→ B2（Compose 生效配置无 `cap_add`）→ B3（`init --listen 0.0.0.0:8443`）→ B4（healthy，`ss` 8443/udp）→ B5（`CapAdd` 为空）→ B6（`127.0.0.1:8443` E2E TCP+UDP）→ B7（优雅停止/恢复）→ B8（泄漏检查与清理）。
5. 如 systemd 可用且为专用机：按条件执行阶段 C 抽检 C1–C4（时间允许再 C5–C6），完成后清理。
6. 如具备第二台外部主机与防火墙权限：执行阶段 E（默认 UDP 8443）；否则标 `NOT RUN`。
7. 结束所有后台 `run` 进程与回显替身，`docker compose down`，清理临时密钥/数据/用户/目录，确认无残留监听（尤其 8443）。
8. 撰写脱敏报告，按第 8 节给出结论（P0、C/E 分列）并交回；**发现任何失败或阻塞，附带最小复现和证据**。

---

### 附：截至本任务书编写时的仓库内已知结果（Windows 开发机；不代表 Linux 已实机验证）

- **已实际执行**：服务端 0.1.1 默认版本/覆盖版本构建、`gofmt`/`vet`/`test ./cmd/gamelink-server/... ./server/...`、Dockerfile/compose 静态与 PyYAML 断言（22/22）；D4 两个重连测试在 Windows 上各 `-count=20` 全通过（20/20、60/60 子轮、20/20），全量 `client`/`cmd/gamelink-client` 通过；D2 修复后在无 `.git` 导出副本（204 个已跟踪文件）中 QA10 全 PASS、QA09 PASS；D3 的 Windows 分支通过；`GOOS=linux GOARCH=amd64 go test -c ./tests/` 与 linux `go vet` 交叉检查通过；桌面质量门与 v0.1.1 单 exe 重建通过。
- **明确未在真实 Linux 执行、正是本轮要补做的**：无 `.git` 归档内整套 `go test -count=1 ./...`（含 Linux 专属测试）；`go test -race -count=1 ./...`；D3 的非 Windows 运行分支；D4 在 Linux 上的多轮与竞态表现；真实 `docker build`/`docker compose build`/`init --listen 0.0.0.0:8443`/`up -d`/健康检查/`ss` 8443/`docker inspect`（`CapAdd` 为空）/E2E/优雅停止与恢复；真实 systemd 抽检；外部主机 UDP 8443 可达性。Windows 开发机无 Docker CLI、WSL 无已安装发行版、无可用 C 工具链（`-race` 不可运行），因此以上只能由 Linux 测试机补证。
- **后续最终快照（集成阶段补注）**：独立 QA 在 2026-12-23 23:36–23:44 的最终快照（207 个候选文件）上复跑根质量门、`tests -count=2 -shuffle=on`、D4 10 轮、无 `.git` 副本 QA09/QA10 全通过（见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12）；集成阶段加入 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md) 后对 208 个候选文件最终复跑，并核对 exe 为 15,242,752 字节 / `a456476f…2bb748` / PE `0.1.1`（详见该最终验收报告）。**v0.1.1 源码归档与新版 `SHA256SUMS` 已由 captain 在最终发布提交上生成并冻结**；本任务书仍不内嵌归档哈希，测试方以随归档交付的 `SHA256SUMS` 为准。
