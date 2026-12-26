# Game Link（鸽链）v0.1.0 服务端 Linux 实机测试任务书

> **历史文档（v0.1.0 任务书；v0.2.2 时更新链接，v0.2.3、v0.2.4 再更新）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文件是 v0.1.0 的 Linux 实机测试任务书，仅作历史记录保留；其中的 Docker 默认 `443/udp` 流程、`cap_add: [NET_BIND_SERVICE]` 步骤、归档哈希、源码/版本引用与验收项均为 v0.1.0 当时的要求，**不适用于 v0.1.1，更不适用于 v0.2.4**。v0.1.0 实机测试暴露的 D1–D4 已在 v0.1.1 修复；v0.1.1 的复测任务书作为历史保留于 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)；v0.2.3 的任务书见 [`server-retest-v0.2.3.md`](server-retest-v0.2.3.md)（已由外部执行并交回报告）；**当前 v0.2.4 复测请使用 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)**（Docker 默认仍 `8443/udp`、systemd 默认 `443/udp`，归档校验以交付的 `SHA256SUMS` 为准；A5 长压最高优先、A3 多轮完整 `-race` 回归、0.2.4 冒烟）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 v0.1.0 发布与验收历史见 [`release-v0.1.0.md`](release-v0.1.0.md) 与 [`final-acceptance.md`](final-acceptance.md)。

> **交付对象**：能够登录/操作 Linux 测试机的测试 Agent 或工程师  
> **被测版本**：Game Link（鸽链）`v0.1.0`（协议 `gamelink/1`）  
> **任务书日期**：2026-12-23  
> **本任务书可独立使用**：不需要阅读先前对话；被测源码、命令、验收标准和报告格式均在下文给出。

---

## 1. 任务目标

在**真实 Linux 测试机**上完成 Game Link 服务端的实机验证，补齐 Windows 开发机无法验证的部分：

1. Linux 上 Go `gofmt` / `vet` / 普通测试 / **`-race` 竞态检测** / 交叉构建。
2. `server/init_owner_unix_test.go` 的 **Unix 真实属主保留与 fail-closed** 测试，分别以 root 和非 root 用户执行。
3. **Docker / Docker Compose** 实际构建镜像、`init`、启动、健康检查、非 root 绑定 UDP 端口、优雅停止、持久化恢复与清理。
4. **systemd** 实际安装并启动加固单元，验证运行用户、能力、只读目录、健康检查、日志、权限与 `--rotate-host-key` 属主保留。
5. 在真实部署的服务端上，用真实客户端 CLI 做 **TCP + UDP 端到端转发**、成员加入、踢人、服务重启后恢复。
6. 检查服务端安全边界：只监听预期 UDP 端口、不暴露无关 TCP 端口、配置/日志/状态文件不含明文密钥或中继负载。
7. 如具备第二台外网主机且允许，验证公网 UDP 可达与其他端口不可达；否则明确标为 `NOT RUN`，不得猜测为通过。

本任务**只做测试、取证与报告，不修复代码、不提交 git、不推送、不发布**。发现缺陷时提供最小复现和证据，由开发方修复后重新安排回归。

---

## 2. 测试对象与完整性校验

### 2.1 固定版本

- Git 标签：`v0.1.0`（annotated tag）
- 标签指向的发布提交：`1216d3e933ee18a930feaf0faf58fb07b88eb60a`
- 代码基线：根模块 `github.com/game-link/game-link`，Go `1.27.5`（见 `go.mod`）
- 正式测试对象应为交付方提供的发布源码归档（与 `v0.1.0` 标签一致），**不要测试正在编辑中的工作区**。

### 2.2 源码归档校验值

由交付方把以下任一归档放到测试机可读取的位置（归档本身不随 git 提交）：

| 归档 | SHA-256 |
|---|---|
| `game-link-v0.1.0-source.tar.gz` | `bd9e55ff01af3156af012decd1b0d16047d99df55f49ef027d7d601816519965` |
| `game-link-v0.1.0-source.zip` | `6b93a0ee90eb3dd512c634a61e14151a8178df81fcf706f9887189baf38fcae6` |

- 如果标签 `v0.1.0` 之后的 `main` 仅多出一份测试任务书文档（[`docs/server-test-agent-brief.md`](server-test-agent-brief.md)），服务端源码与 `v0.1.0` 相同，可使用该归档测试。
- 解压后的顶层目录名为 `game-link-0.1.0/`；归档共 203 个受控文件、244 个归档条目（含目录），不包含 `.tools/`、`node_modules/`、`dist/`、构建产物、真实证书/密钥或运行日志。
- 如果归档与上表哈希不一致，停止测试并报告，不要继续。

### 2.3 关键源码位置

- 服务端实现：`server/`、`cmd/gamelink-server/`
- 客户端核心与测试 CLI：`client/`、`cmd/gamelink-client/`
- 共享协议/邀请码/配置/传输：`pkg/`
- 端到端与安全测试：`tests/`（报告 `tests/QA-REPORT.md`）
- 服务端部署模板：`deploy/`
- 协议与安全说明：`docs/protocol.md`、`docs/security.md`
- 已有验收与限制：`docs/final-acceptance.md`、`docs/release.md`
- Docker/systemd 详细步骤：`docs/deploy-docker.md`、`docs/deploy-systemd.md`

---

## 3. 安全规则与操作边界（必须遵守）

1. **只在明确授权的专用测试 Linux 主机/一次性虚拟机上操作**。不得使用用户真实的公网生产服务器、含真实数据的主机或你自己的生产环境。若提供的“测试机”实际承载生产服务，停止并回报。
2. 优先使用非默认高位端口（例如 `18443/udp`）做探索验证；最终还需验证 D/C 阶段的文档默认部署路径。不得终止或覆盖测试机上与本任务无关的既有进程、容器、端口、用户、目录。
3. 需要 root 的 systemd 安装、用户/目录创建操作，只在**专用一次性测试机**上进行；如测试机是共享环境，禁止执行 C 阶段系统级修改并标为 `BLOCKED`，不得用临时容器冒充宿主 systemd 通过。
4. **不要修改被测源码**、提交 git、推送或创建 Release。所有临时副本、脚本、日志、密钥放在 `/tmp/game-link-server-test/` 下；测试结束后删除临时密钥和运行数据。
5. 测试生成的建房密钥、邀请码、私钥、`secrets.dat` 等只作为临时测试凭据，不能出现在最终报告、聊天回复、git、公开日志或工单中。报告中的命令使用变量名或 `<REDACTED>`。
6. 不要绕过任何安全提示（包括本机 SmartScreen，本任务通常不涉及）。不要使用来源不明的镜像/二进制；如外部镜像拉取失败，记录错误并标 `BLOCKED`，不得换用不可信来源。
7. 修改防火墙前必须确认当前 SSH 来源与端口已放行并具备云控制台/带外恢复手段。没有把握时不要开启可能断开连接的防火墙操作；记录现状并标 `BLOCKED`/`NOT RUN`。
8. 任一 `PASS` 必须有实际命令、退出码或可核验输出；未执行的检查只能标 `NOT RUN`/`BLOCKED`，不得把“模板存在”“静态检查通过”写成实机通过。

---

## 4. 环境要求与前置记录

### 4.1 建议环境

- 架构：`x86_64`（arm64 可附加测试，但本任务书以 amd64 为主）
- 发行版：Ubuntu 22.04/24.04 或 Debian 12 等带 systemd 的 Linux
- root 或可 `sudo` 的管理员账号；有控制台或 ssh 访问
- Go **1.27.5** 精确版本（`go version` 确认）
- GCC / libc 开发工具（供 `go test -race` 使用；Debian/Ubuntu 可安装 `build-essential`）
- Docker Engine 20.10+ 与 Docker Compose v2；Docker 守护进程可访问并可拉取 Docker Hub 与 `gcr.io` 镜像
- systemd 为 PID 1（`systemctl is-system-running` 可用）
- `tar`、`sha256sum`、`ss`、`python3`（用于回显替身）等基础工具
- 测试机有足够空闲磁盘（Docker 镜像与 Go 构建缓存）；时间同步正常（`timedatectl`）

若缺少 Go/GCC/Docker 且测试机所有者授权且为一次性主机，可安装；否则在报告中说明并标 `BLOCKED`，不得伪称通过。

### 4.2 前置记录（报告第 1 节）

采集并脱敏记录：

```bash
uname -a
cat /etc/os-release
go version
gcc --version | head -n 1
docker --version
docker compose version
systemctl is-system-running
timedatectl status | sed -n '1,8p'
id
sudo -n true; echo "sudo_exit=$?"
ss -lunp | grep -E ':(443|18443)\b' || true
ss -lntp | grep -E ':(443|18443)\b' || true
docker ps -a --format '{{.Names}} {{.Status}}'
```

记录：主机名/公网地址可只写“已脱敏/测试机”而非真实值；确认 443/udp 是否被占用，是否已有 `gamelink-server` 容器、`gamelink` 用户、`/etc/gamelink`、`/var/lib/gamelink`、systemd 单元。若存在未知既有部署，不要覆盖，报告冲突并改用专用主机/端口说明。

### 4.3 工作目录与隔离

```bash
export BASE=/tmp/game-link-server-test
export WORK="$BASE/work"
export SECRETS="$BASE/secrets"
mkdir -p "$WORK" "$SECRETS" "$BASE/logs"
chmod 755 "$BASE" "$WORK" "$BASE/logs"
chmod 700 "$SECRETS"
# 以普通（非 077）umask 解压归档，得到 $WORK/game-link-0.1.0，确保阶段 A4 的普通用户可读源码；
# 只把测试凭据放在 $SECRETS（700），捕获 init/stdout 时在子 shell 中 `umask 077` 或写入后 `chmod 600`。
```

建议把命令输出同时保存到 `$BASE/logs/<测试ID>.log`；包含密钥的输出只保存在 `$SECRETS/`，最终报告不得粘贴。

---

## 5. 测试任务与验收标准

状态只能使用：`PASS`、`FAIL`、`BLOCKED`、`NOT RUN`。  
`BLOCKED`/`NOT RUN` 需写原因；`FAIL` 需写最小复现、预期/实际、严重度。

### 阶段 A：源码构建、竞态检测与 Unix 属主测试（Linux 原生）

在 `$WORK/game-link-0.1.0` 执行。

| ID | 任务 | 命令要点 | 通过标准 |
|---|---|---|---|
| **A0** | 归档与源码确认 | `sha256sum` 核对第 2.2 节；`ls` 确认 `go.mod`、`server/`、`deploy/` | 哈希完全一致；目录完整 |
| **A1** | Linux 格式/vet/测试/构建 | 见下方命令块 | `gofmt` 无输出；`go vet ./...` exit 0；`go test -count=1 ./...` 全包 ok；`go build ./...` exit 0；server/client CLI 构建成功且 `version` 正确 |
| **A2** | 竞态检测 | `go test -race -count=1 ./...`（确保 `CGO_ENABLED=1`、可找到 gcc） | exit 0；无 `WARNING: DATA RACE`；记录各包耗时。**不可用 `-race=false` 或跳过** |
| **A3** | Unix 属主保留（root 分支） | `sudo env ... go test ./server/ -run 'TestInit\|TestPreserveOwner' -count=1 -v` | exit 0；verbose 输出确有 `TestInitRotateAndForcePreserveOwnerOnUnix` 且 `PASS`；无 skipped 冒充通过 |
| **A4** | Unix 属主保留（非 root 分支） | 用普通非特权账号运行同一测试（独立可写 `HOME`/`GOCACHE`/`GOPATH`） | exit 0；测试实际执行且 `PASS`；覆盖非 root/临时文件属主回退场景 |

A1 命令：

```bash
cd "$WORK/game-link-0.1.0"
go version
gofmt -l $(go list -f '{{.Dir}}' ./...)
go vet ./...
go test -count=1 ./...
go build ./...
mkdir -p bin
go build -trimpath -ldflags "-s -w -X main.version=0.1.0" -o bin/gamelink-server ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version    # 期望 gamelink-server 0.1.0 (protocol v1)
./bin/gamelink-client version    # 期望 gamelink-client 1.0.0 (协议版本 1)
sha256sum bin/gamelink-server bin/gamelink-client
```

A2 命令：

```bash
cd "$WORK/game-link-0.1.0"
gcc --version | head -n 1
CGO_ENABLED=1 go test -race -count=1 ./...
```

说明：测试套件 `tests/` 使用真实回环 QUIC、真实 TCP/UDP 转发、并发/重连/限流场景，`-race` 下可能耗时数分钟，需等待完整结束。若有偶发失败，请保留完整失败输出，对同一命令重跑至少 2 次并在报告记录每次结果，不要直接忽略。

A3 示例（root）：

```bash
ROOT_CACHE=/tmp/game-link-server-test/gocache-root
sudo env GOCACHE="$ROOT_CACHE" GOPATH=/tmp/game-link-server-test/gopath-root \
  bash -c 'cd /tmp/game-link-server-test/work/game-link-0.1.0 && go test ./server/ -run "TestInit|TestPreserveOwner" -count=1 -v'
```

A4 示例（替换 `<TEST_USER>` 为测试机已有普通用户，或由管理员在一次性测试机创建临时用户；缓存目录需对该用户可写）：

```bash
NONROOT_HOME=/tmp/game-link-server-test/home-nonroot
NONROOT_CACHE=/tmp/game-link-server-test/gocache-nonroot
sudo install -d -o <TEST_USER> -g <TEST_USER> -m 700 "$NONROOT_HOME" "$NONROOT_CACHE" /tmp/game-link-server-test/gopath-nonroot
sudo -u <TEST_USER> env HOME="$NONROOT_HOME" GOCACHE="$NONROOT_CACHE" GOPATH=/tmp/game-link-server-test/gopath-nonroot \
  bash -c 'cd /tmp/game-link-server-test/work/game-link-0.1.0 && go test ./server/ -run "TestInit|TestPreserveOwner" -count=1 -v'
```

> 源码归档若由 root 解压为不可读权限，请先确保 `<TEST_USER>` 对源码目录可读（仅测试副本，不改原归档）。测试输出需包含实际运行而非 `[no tests to run]`。

---

### 阶段 B：Docker / Docker Compose 实机部署

**前提**：使用第 2.2 节归档解压出的**独立测试副本**（例如复制为 `$WORK/docker-copy`），避免污染原始源码；确认 443/udp 空闲或使用专用测试机。Docker Compose 文件固定容器名 `gamelink-server`、host 网络和默认 `443/udp`，不要在已有生产容器的宿主机上直接运行。

| ID | 任务 | 命令/检查要点 | 通过标准 |
|---|---|---|---|
| **B1** | 镜像构建与内容 | `docker build --build-arg VERSION=0.1.0 -f deploy/Dockerfile -t gamelink-server:local .`；`docker run --rm gamelink-server:local version`；`docker image inspect` | 构建 exit 0；版本输出正确；镜像运行用户 `65532:65532`、无 shell 的 distroless 运行层；构建过程只用固定基础镜像，无密钥进入镜像 |
| **B2** | Compose 配置解析 | `cd deploy && docker compose config`、`docker compose build` | 配置有效；`network_mode: host`、`read_only: true`、`cap_drop: [ALL]`、`cap_add: [NET_BIND_SERVICE]`、`no-new-privileges`、`./data:/var/lib/gamelink` 与仓库模板一致；无 `ports:` |
| **B3** | 初始化与文件权限 | `mkdir -p deploy/data && sudo chown -R 65532:65532 deploy/data && sudo chmod 700 deploy/data`；`docker compose run --rm gamelink-server init` | init exit 0；stdout 含一次性建房密钥与证书指纹（仅存 `$SECRETS`，不进报告）；`deploy/data/server.json`、`certs/` 存在且 owner/group=65532，私钥 `0600`、配置/证书 `0644`；配置中**无建房密钥明文**；建房密钥不在任何持久文件中 |
| **B4** | 启动、健康检查与端口 | `docker compose up -d`；等待 `healthy`；`docker compose ps`；`docker inspect --format ... gamelink-server`；`docker compose logs --no-color --tail=100`；`sudo ss -lunp`、`sudo ss -lntp` | 容器 `running` 且 health=`healthy`（给足 `start_period` 与 30s 间隔，建议等待至多 90s）；内置 `healthcheck` 以 exec 方式成功（可在宿主直接执行 healthcheck 命令或看 Health.Log）；宿主只见预期 `gamelink-server` UDP 监听（默认 443/udp），无 TCP 监听、无意外端口；日志无 panic/权限错误/重启循环 |
| **B5** | 容器加固实况 | `docker inspect` 逐项读取；`docker top gamelink-server` | 进程 UID/GID 为 65532（非 root）；`ReadonlyRootfs=true`；`CapDrop=[ALL]` 且 `CapAdd=[NET_BIND_SERVICE]`；`SecurityOpt` 含 `no-new-privileges`；唯一 bind 卷为 `deploy/data:/var/lib/gamelink`；`/tmp` 为 tmpfs；容器健康检查存在 |
| **B6** | 真实服务端 TCP+UDP 端到端 | 见下方「E2E 场景」；使用宿主上构建的 `bin/gamelink-client` 连接 `127.0.0.1:443` | 房主建房、声明一条 TCP 与一条 UDP 服务、生成邀请码、第二成员 CLI 导入成功；经成员回环地址 `127.77.0.x` 的 TCP 回显与 UDP 回显内容一致；`members list` 显示成员在线；踢人后该成员进入终态 `KICKED`/`removed=true`、监听释放、房主成员列表清空；服务端日志不含明文载荷/密钥 |
| **B7** | 优雅停止、状态持久化与恢复 | `docker compose stop`；查看 `docker inspect gamelink-server --format '{{.State.ExitCode}}'`；检查 `deploy/data/data/state.json`（仅元数据、0600、owner 65532）；`docker compose start`；等待 healthy；让房主/成员 CLI 自动重连并再次验证 TCP/UDP 回显 | stop 后容器退出码 0（若被 SIGKILL 或非 0 判 FAIL，保留 `docker inspect` 与日志）；state 文件生成、权限正确、无明文建房密钥/邀请密钥/载荷；start 后 healthy；重连成功且同一房间/邀请/成员关系保留（成员恢复、回显再次通过） |
| **B8** | 密钥/日志/配置泄漏检查与清理 | 检查 `deploy/data` 树、镜像层、容器 env/logs（`glhost_`、`GLI1-`、`BEGIN PRIVATE KEY`、`secrets.dat` 等）；`docker compose down`；清理测试副本/密钥 | 持久文件与日志中无建房密钥明文、无邀请码明文、无私钥材料、无测试载荷；测试后容器/网络已移除，无残留监听；清理确认写入报告。若留下镜像供复查需注明 |

B4/B5 可参考：

```bash
cd "$WORK/docker-copy/deploy"
docker compose ps
docker inspect --format '{{.State.Status}} health={{if .State.Health}}{{.State.Health.Status}}{{end}} exit={{.State.ExitCode}}' gamelink-server
docker inspect --format 'User={{.Config.User}} Readonly={{.HostConfig.ReadonlyRootfs}} Network={{.HostConfig.NetworkMode}} CapDrop={{.HostConfig.CapDrop}} CapAdd={{.HostConfig.CapAdd}} Security={{.HostConfig.SecurityOpt}} Mounts={{range .Mounts}}{{.Source}}:{{.Destination}} {{end}}' gamelink-server
docker top gamelink-server
docker compose exec gamelink-server /usr/local/bin/gamelink-server healthcheck
sudo ss -lunp | grep -E ':(443|18443)\b' || true
sudo ss -lntp | grep -E ':(443|18443)\b' || true
```

> 若默认 `443/udp` 在专用测试机不可用/被占用：不要杀未知进程。记录冲突；可在干净副本/临时配置中用文档给出的高位端口替代方案做功能验证，但 **B1 的镜像构建、B2 模板、B5 加固检查仍须测试**；默认 `443/udp` 实机启动检查应标 `BLOCKED` 或 `FAIL`（看原因），不能把高位端口结果写成默认路径通过。若出现非 root `65532` 在 host 网络绑定 443 失败，保留完整 `docker logs`/`docker inspect` 和 `CapAdd/CapDrop` 值，作为部署兼容性缺陷报告。

B8 检查注意：不要把真实密钥写进报告；用命令 grep 并仅记录“命中 0 次”或脱敏摘要。`deploy/data/data/state.json` 允许包含房间/成员**公钥**、邀请哈希等元数据，但不允许明文密钥。

---

### 阶段 C：systemd 实机部署

**前提与风险**：需要 root 修改测试机系统。仅在**专用一次性测试机**执行；开始前确认没有既有 `gamelink-server` unit/用户/目录。若为共享主机，标 `BLOCKED`，不得覆盖。先确认阶段 B 容器已停止，443/udp 空闲。使用阶段 A 构建的 `bin/gamelink-server`（从 `v0.1.0` 源码 `/tmp/.../game-link-0.1.0` 构建）。

| ID | 任务 | 命令/检查要点 | 通过标准 |
|---|---|---|---|
| **C1** | 安装二进制与创建用户/目录 | 按 `docs/deploy-systemd.md` §2–§3：安装 `bin/gamelink-server` 到 `/usr/local/bin`，`version` 正确；创建系统用户 `gamelink`、`/var/lib/gamelink`（0700）、`/etc/gamelink` 与 `certs/`（`root:gamelink 0750`） | 安装成功；二进制权限 0755；目录属主/权限符合文档；`gamelink` 无登录 shell |
| **C2** | root 初始化与权限收尾 | `sudo /usr/local/bin/gamelink-server init --config /etc/gamelink/server.json --cert /etc/gamelink/certs/server.crt.pem --key /etc/gamelink/certs/server.key.pem --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay"`；按文档一次性 `chown/chmod` 收尾 | init exit 0；stdout 仅出现一次建房密钥（保存到 `$SECRETS`，报告打码）；配置无建房密钥明文；收尾后 config/cert `root:gamelink 0640/0644`、key `gamelink:gamelink 0600`、state 目录/父目录 `gamelink` 可写；记录证书指纹供后续核对 |
| **C3** | 安装、启动与运行身份 | `sudo install -m 0644 deploy/gamelink-server.service /etc/systemd/system/gamelink-server.service`；`sudo systemctl daemon-reload`；`sudo systemctl enable --now gamelink-server`；`systemctl status`；`ps -eo user,group,pid,comm,args \| grep gamelink-server`；`systemctl show gamelink-server -p User -p Group -p MainPID -p AmbientCapabilities -p NoNewPrivileges -p ProtectSystem -p ReadWritePaths -p StateDirectory` | 服务 `active (running)`，`MainPID` 对应用户 `gamelink`（非 root）；仅具备 `CAP_NET_BIND_SERVICE`；`NoNewPrivileges=true`、`ProtectSystem=strict`、`ReadWritePaths`/`StateDirectory` 生效；无启动失败/重启循环 |
| **C4** | 健康检查、监听与日志 | `sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json`；`sudo ss -lunp`/`sudo ss -lntp`；`sudo journalctl -u gamelink-server -n 100 --no-pager` | healthcheck 输出 `ok ...` 且 exit 0；仅 gamelink-server 的预期 UDP 监听（默认 443），无 TCP 监听；journal 无建房密钥/邀请码/私钥/测试载荷；无 panic/权限拒绝/反复重启 |
| **C5** | `--rotate-host-key` 属主保留与生效 | 见下方详细步骤 | 原 config 保持 `root:gamelink 0640`、私钥保持 `gamelink:gamelink 0600`、证书哈希/指纹不变、state 文件不被改写；rotate exit 0；重启服务后 active/healthy；**旧建房密钥被拒绝，新建房密钥可认证** |
| **C6** | 服务重启、持久化与真实 E2E | 在 systemd 服务上执行同 B6/B7 的客户端 CLI E2E；`sudo systemctl restart gamelink-server` 后再次验证；`sudo systemctl stop gamelink-server` 检查退出状态/日志；最终按专用测试机清理 | TCP+UDP 回显成功、成员在线/踢人语义正确；restart 后 `active`、healthcheck 通过、同一房间/成员自动恢复并再次回显；stop 正常退出（`ExecMainStatus=0`），状态文件保留且无明文密钥；测试后无残留进程/监听 |
| **C7**（建议） | 非特权 `--rotate-host-key` fail-closed 实机验证 | 在一份临时副本上用 root:gamelink 属主配置，尝试以非属主普通用户运行 rotate；见下方步骤 | 预期 exit 非 0、错误明确包含无法保留属主；原配置哈希/权限/属主逐字节不变；无 `.gamelink-tmp-*` 残留。若不安全或时间不足可标 `NOT RUN` 并说明，A3/A4 单元测试仍必须完成 |

C5 详细步骤（将建房密钥保存到 `$SECRETS/`，不要输出到报告）：

```bash
# 轮换前记录（只记哈希/权限/属主，不打印密钥）
sudo stat -c '%U:%G %a %n' /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem /etc/gamelink/certs/server.key.pem
sudo stat -c '%U:%G %a %n' /var/lib/gamelink/state.json 2>/dev/null || true
sudo sha256sum /etc/gamelink/certs/server.crt.pem /etc/gamelink/certs/server.key.pem
sudo cp -a /etc/gamelink/server.json "$SECRETS/server.json.before"
# 执行轮换（root；耗时短）；输出含新 glhost_ 密钥，写入受限临时文件
sudo /usr/local/bin/gamelink-server init --rotate-host-key --config /etc/gamelink/server.json > "$SECRETS/rotate.out" 2> "$SECRETS/rotate.err"; echo "rotate_exit=$?"
sudo stat -c '%U:%G %a %n' /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem /etc/gamelink/certs/server.key.pem
sudo sha256sum /etc/gamelink/certs/server.crt.pem /etc/gamelink/certs/server.key.pem
sudo systemctl restart gamelink-server
sleep 2
sudo systemctl is-active gamelink-server
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json; echo "health_exit=$?"
```

随后用 `gamelink-client` 做两次认证验证：分别用旧建房密钥和新建房密钥 `host add`/`host create`（临时数据目录、服务地址 `127.0.0.1:443`、证书指纹不变）。旧密钥应在认证阶段被 `UNAUTHORIZED` 拒绝；新密钥应成功创建/连接。若 CLI 的 `host add` 仅保存凭据而不连接，请继续执行真正触发连接的 `host create`/`run` 并确认失败原因；报告要给出实际命令与脱敏错误码。不要输出新密钥。

C7 详细步骤（可选，在测试机 `/tmp` 下做，勿改 `/etc/gamelink` 原配置）：

```bash
T=/tmp/game-link-server-test/rotate-nonroot
sudo rm -rf "$T"; sudo mkdir -p "$T"; sudo cp -a /etc/gamelink/server.json "$T/server.json"
sudo chown root:gamelink "$T/server.json"; sudo chmod 640 "$T/server.json"; sudo chown root:gamelink "$T"; sudo chmod 1770 "$T"
BEFORE=$(sudo sha256sum "$T/server.json" | awk '{print $1}')
sudo -u gamelink -- /usr/local/bin/gamelink-server init --rotate-host-key --config "$T/server.json" > "$T/out" 2> "$T/err"; echo "nonroot_rotate_exit=$?"
AFTER=$(sudo sha256sum "$T/server.json" | awk '{print $1}')
[ "$BEFORE" = "$AFTER" ] && echo unchanged || echo CHANGED
sudo cat "$T/err" | sed -E 's/glhost_[A-Za-z0-9]+/<REDACTED>/g'
sudo find "$T" -maxdepth 1 -name '.gamelink-tmp-*' -print
```

> 预期行为：非 root 的 `gamelink` 无法把临时文件 chown 为 `root:gamelink`，应 fail-closed 报错且原文件保持；不能因目录权限提前失败而误判为验证了“保留属主逻辑”，若错误是目录不可写/权限问题而非属主保留失败，请记录实际错误并改在可控临时布局下重做或标 `NOT RUN`。

C6 清理（仅在专用测试机且确认由本次测试创建；不要删除非本任务创建的既有资源）：

```bash
sudo systemctl disable --now gamelink-server
sudo rm -f /etc/systemd/system/gamelink-server.service
sudo systemctl daemon-reload
# 记录并删除本次安装的二进制、配置、证书、状态与临时 gamelink 用户（若确实由本次测试创建）
# 不要在没有确认来源时删除已有资源。
```

---

## 6. E2E 功能测试细节（B6/C6 共用）

目标：不依赖 Go 内部测试，直接运行**真实编译的 Linux `gamelink-server`（Docker 或 systemd 部署）+ 真实 `gamelink-client` CLI**，验证部署后的实际行为。

### 6.1 准备本地回显目标

在测试机 `127.0.0.1` 上启动两个回显服务（高度建议使用 Python 临时脚本或 `socat`/`nc` 等测试替身，只监听回环）：

- TCP 回显：`127.0.0.1:39001`（收到什么原样返回）
- UDP 回显：`127.0.0.1:39002`（收到什么原样返回；若用 `ECHO:` 前缀需在客户端断言对应内容）

不要将回显端口绑定到 `0.0.0.0`，测试结束停止这些进程并将临时脚本放进 `/tmp/game-link-server-test/`。

### 6.2 房主 CLI 操作（示例，具体输出以 `gamelink-client help` 为准）

服务端地址：Docker 或 systemd 部署在测试机宿主上，CLI 本机用 `127.0.0.1:443`（如果使用高位端口则替换端口；不要默认写错）。`HOST_KEY` 为 `init` 打印的 `glhost_...`，`FINGERPRINT` 为 init 的证书指纹；均从 `$SECRETS` 读取，不写死在报告。

```bash
cd "$WORK/game-link-0.1.0"
CLIENT=./bin/gamelink-client
HDATA=/tmp/game-link-server-test/host-data
MDATA=/tmp/game-link-server-test/member-data
# 1) 添加房主服务器并固定指纹（可能需先 host add 再 host trust --server ... --fingerprint，按实际命令输出处理）
#    参考：$CLIENT --data-dir "$HDATA" host add --server 127.0.0.1:443 --host-key "$HOST_KEY" --fingerprint "$FINGERPRINT"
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

> CLI 的 `run` 是前台进程，需要由测试脚本在后台运行并保存 PID 以便清理；等待约 2–5 秒直到成员回环监听出现。输出格式请以实际 `--help` 为准，这里只列关键命令与参数。所有密钥/邀请码只存入 `$SECRETS`（`chmod 700` 目录、文件 `600`），命令日志若包含敏感值，报告必须打码。

### 6.3 必须验证的断言

1. **TCP 转发**：连接成员客户端本地映射地址 `127.77.0.x:39001`（以 `status`/导入输出为准），发送一段包含唯一测试标记的数据（如 `GAMELINK_TEST_TCP_<随机>`），收到完全相同字节/字符串；换用另一段数据再做一次也可。
2. **UDP 转发**：向 `127.77.0.x:39002` 发送唯一标记（建议 ≤1KB），收到正确回显；建议再测一个大包（如 2–5KB）观察分片/重组是否正常，记录结果（UDP 分片丢片即丢弃是文档已知边界，不要求弱网）。至少小包必须通过。
3. **成员与房间状态**：房主 CLI `members list --network "$NID"` 显示成员在线；若房主 `run` 正在运行时用另一 CLI 进程执行管理命令，可能按协议触发**房主会话接管**（新连接成为该房间唯一房主会话、旧 run 自动重连）。这是已记录行为，不是缺陷；等待原 `run` 重连或调整操作顺序，不要误判。不得因接管失败而重复生成邀请码，除非测试明确要验证轮换。
4. **踢人**：通过房主 CLI `member kick --network "$NID" --member-id <ID>` 踢出测试成员（若需要先使用 `members list` 取得 ID；注意同上接管提示）。预期成员 `status` 出现终态 `state=error, error_code=KICKED, removed=true`，成员监听关闭；`members list` 返回空；对 `127.77.0.x:39001` 的 TCP 连接失败（`Connection refused`）。房主提示应说明“只吊销设备、不吊销邀请码；如需阻断旧邀请码请更换邀请码”。
5. **邀请码轮换（可选但建议）**：`invite new` 重新生成邀请码；旧邀请码对新加入失败（`INVITE_INVALID`）；已加入成员不受影响，直到被踢。若时间有限可仅执行自动化测试并标 `NOT RUN`。
6. **重启恢复**：在 B7/C6 的部署服务重启后，确认房主 `run`、成员 `run` 自动重连；同一成员身份恢复；再次通过 `127.77.0.x:39001/39002` 回显成功；房主成员列表仍显示该成员在线（或在短时间后在线）。记录重启期间日志中的重连/接管提示，不能出现永久 `NeedsInvite`/错误终态。
7. **资源清理**：结束所有后台 `run` 进程与回显替身，确认没有遗留 `gamelink-client` 进程；删除 `$BASE` 前先保存脱敏后的报告证据，然后按权限要求 `rm -rf /tmp/game-link-server-test` 或至少 `shred -u` 测试密钥并删除目录。

> 说明：UDP 服务端不保证可靠传输，但本机回环/正常网络下小包应回显一致；若失败先确认回显替身绑定正确、服务声明 `--protocol udp` 且外部端口正确、客户端成员监听地址正确。

---

## 7. 外部可达性与防火墙（条件执行）

**仅当测试执行方另有一台可发起 UDP/TCP 的真实外部主机，且云安全组/测试防火墙规则可控时执行。**

- **E1 防火墙状态**：记录测试机当前防火墙（`ufw status verbose` / `nft list ruleset` / 云安全组截图或描述）。若测试机是专用一次性测试机且允许调整，确认 SSH 已放行后只放行测试用 UDP 端口与受限来源的 SSH；**不要**开放 TCP 443 或调试端口。若非专用主机或可能断开自身 SSH，则不要改动，标 `NOT RUN`/`BLOCKED` 并记录当前状态。
- **E2 外部 UDP 可达**：从外部主机用同版本 `gamelink-client`（或具备 QUIC 能力的测试工具）与邀请码连接测试机的公网地址；预期 UDP 端口可达、健康检查/连接成功。若仅能测试本机回环/内网，明确写“仅本机验证，公网可达性未验证”。
- **E3 非预期端口不可达**：从外部主机探测测试机 TCP 443、其他未声明 TCP/UDP 端口应被拒绝/超时；SSH 只对允许来源开放。不要扫描第三方主机。
- 记住：Docker/UFW 风险见 `docs/security.md` 第 6 节；不要在 Docker 桥接模式下用 `-p` 发布端口并期望 UFW 阻断，也不要为了测试修改生产安全组。

---

## 8. 总体验收判定

### 8.1 必须全部满足（P0，否则不得判服务端可交付）

- A0–A4 全 `PASS`（包括 root 与非 root 各一次 Unix 属主测试真实执行、`go test -race` 无数据竞争）。
- B1–B8 全 `PASS`（若测试机无 Docker/无法拉取必要固定镜像/443 被既有服务占用属环境原因，则对应项 `BLOCKED`，不能算通过；应报告并安排具备条件的主机复测）。
- C1–C6 全 `PASS`（无 systemd 的容器化测试环境不可冒充 systemd 主机；标 `BLOCKED`）。
- E1–E3：有第二外部主机及安全规则控制权限时执行；否则 `NOT RUN` 并说明，最终的“公网可达”只能由后续执行方补充，不得宣称已验证。
- 无遗留 `FAIL` 级安全/功能缺陷；无敏感信息进入报告或公开产物。

### 8.2 判定规则

- **服务端实机验收 PASS**：A0–A4、B1–B8、C1–C6 全部 `PASS`，无未解释的 `FAIL`；E 项若未执行需注明不阻断本地实机验收但阻断公网可达性声明。
- **FAIL**：任何必须项实际失败（包括健康检查失败、容器/systemd 启动失败、属性不符、E2E 不通、状态丢失、明文密钥泄漏、竞态检测报告 DATA RACE、属主测试失败）。
- **BLOCKED**：环境缺少必需条件（无 Docker/systemd/Go 1.27.5、无权限、镜像或模块网络不可达、端口被未知服务占用）。需写清阻塞原因和已完成的替代验证，不能把 BLOCKED 写成 PASS。

---

## 9. 报告格式与交付要求

请输出一份中文 Markdown 报告（建议文件 `game-link-v0.1.0-server-linux-test-report.md`），至少包含以下章节：

1. **结论摘要**：总体 `PASS/FAIL/BLOCKED`、各阶段通过/失败/阻塞数量、明确列出未测试项。
2. **环境信息**：脱敏后的 OS/内核/架构、Go/GCC/Docker/Compose/systemd 版本、云主机类型可选、测试起止时间（标注时区）。
3. **被测对象**：源码归档文件名与 SHA-256 核对结果、tag/commit（如可得）、构建的 CLI/server SHA-256（可提供哈希不以附件形式发送）。
4. **逐项结果表**：`ID | 任务 | 状态（PASS/FAIL/BLOCKED/NOT RUN）| 命令/证据摘要 | 退出码`，覆盖 A0–A4、B1–B8、C1–C7、E1–E3。
5. **关键原始输出摘录**：每项附脱敏后的关键输出（如版本、健康状态、`stat`、`ss` 摘要、`docker inspect` 关键字段、测试通过行、退出码）；长日志可放证据文件名，不要粘贴密钥/邀请码/私钥/完整运行数据。
6. **缺陷清单**（如有）：编号、严重度（blocker/high/medium/low）、复现步骤、预期/实际、原始错误（脱敏）、是否阻断。不要在本任务中直接修代码。
7. **未实跑/阻塞说明**：逐条解释原因与建议补测环境。
8. **清理确认**：容器/网络/测试进程/临时用户/临时目录/密钥文件是否已移除，测试机是否恢复原状；若保留任何测试资源需列明路径与原因。
9. **测试员/Agent 声明**：确认未修改源代码、未推送、未操作生产环境；报告已脱敏。

**报告禁止内容**：真实 `glhost_...` 建房密钥、完整 `GLI1-...` 邀请码、服务器私钥 PEM、`secrets.dat`、用户真实公网 IP/域名/登录用户名/SSH 密钥、测试机真实敏感日志。需要展示时统一写 `<REDACTED>` 或仅给前缀/长度。测试证书指纹属于测试用公开值，可保留或打码。

**建议随报告提供的非敏感证据**：`go version`/`docker version`/`systemctl --version` 输出、`gofmt` 空输出、`go test` 摘要、`-race` 退出码、`stat` 权限、`ss` 摘要、Docker inspect 加固字段、健康检查输出、E2E 回显长度/结果、状态文件权限、清理确认。原始未脱敏日志不要交回。

---

## 10. 快速执行顺序（给执行 Agent）

1. 阅读第 3 节安全规则与第 1 节目标；确认测试机为授权专用机。
2. 获取源码归档并按第 2.2 节校验；在 `/tmp/game-link-server-test` 解压，保护密钥目录权限。
3. 采集第 4 节环境信息并记录。
4. 执行阶段 A（A0→A4），先得到 Linux、`-race`、Unix 属主测试结果。
5. 如 Docker 可用：执行阶段 B（B1→B8），完成后停止/清理容器。
6. 如 systemd 可用且为专用机：执行阶段 C（C1→C7），完成后清理。
7. 如具备第二外部主机与防火墙权限：执行阶段 E；否则标 `NOT RUN`。
8. 清理临时密钥/进程/容器/临时用户/目录，撰写脱敏报告，按第 8 节给出结论并交回。

---

### 附：本次 Windows 环境已知结果（供测试员参考，不代表 Linux 已验证）

在 Windows 11 开发机上已实际通过：根模块 `scripts/check.ps1`、桌面质量门、`go test ./tests/ -count=2 -shuffle=on`、真实 Windows CLI 冒烟（init → run → healthcheck → 房主建房 → TCP/UDP 回显 → 踢人）、Docker/systemd 仅静态检查/YAML 解析。**明确未在真实 Linux 上执行**：`go test -race ./...`、`server/init_owner_unix_test.go`、真实 Docker build/compose、真实 systemd、Linux 上真实二进制 E2E、外部主机公网可达性。这些正是本任务书要求测试机补做的重点。
