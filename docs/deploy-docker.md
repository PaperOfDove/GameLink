# 用 Docker / Docker Compose 部署 Game Link 服务端

> 本文把 `gamelink-server` 作为容器运行。Linux + Docker Engine 是推荐组合；所有地址、路径、指纹、密钥均为占位符。
> 读完本文请继续阅读 [security.md](security.md) 第 5、6 节（加固清单与 Docker + UFW 风险）。非容器部署见 [deploy-systemd.md](deploy-systemd.md)。
>
> **v0.2.4 默认端口与模板状态（如实说明）**：本文适用于 **Game Link v0.2.4（服务端 `0.2.4`，协议 `gamelink/2`，配置与状态 `version: 2`）**。**v0.2.4 是 v0.2.3 的测试可靠性补丁**：协议、镜像内服务端运行时语义、数据面逻辑、权限与 Docker 加固模板均未变，仅服务端版本元数据升到 `0.2.4`（Dockerfile `ARG VERSION=0.2.4`）；`server/` 产品代码零改动。**唯一缺陷修复 LN-R023-01 在 `tests/`**：按顶层测试作用域隔离的 TCP/UDP 端口分配器（真实 bind 探测、非临时范围 `20000–29999`、不长期占位、耗尽报错）取代旧 `freeTCPPort` 连续 bind-close 的端口复用，并新增 7 个 `TestPortAllocator*` 回归；独立 QA 同步强化数据面同步屏障与严格 `ok` 判定。这些改动**不在服务端镜像内**，也不改变产品行为。**v0.2.3 的客户端运行时修复 LN-R022-01**（所有者重连后等待首个网络视图登记再处理提前到达的 UDP 数据报/入站 TCP 流）仍包含在客户端/CLI/桌面中，并已由 v0.2.3 外部独立 Linux 真实 `-race` 关闭；v0.2.2 的 LN-R021-01（测试同步）及 v0.2.1 的 LN-001（`GLFILE2` 测试/文档同步）、LN-002（客户端邀请列表初始同步，自 client/CLI 2.0.1 起）、LN-003（QA04 测试夹具屏障）在 v0.2.3 外部复测均 PASS，全部包含在本版中。部署 v0.2.4 镜像后请把客户端一起升级到 `2.0.4`、桌面 `0.2.4`（v0.2.4 无产品运行时修复，统一版本便于核对）。Docker Compose 模板默认监听 **8443/udp**（v0.1.1 起的方案保持不变）——容器以非 root `65532:65532` 运行、`cap_drop: [ALL]`，**不保留任何 capability，也不再有 `cap_add`**。历史 D1：v0.1.0 的 Docker 默认用 443/udp + `cap_add: [NET_BIND_SERVICE]` 让非 root 进程绑定低端口，在真实 Linux 实机测试中失败（非 root 容器加该 capability 仍不能绑定 443），自 v0.1.1 起改为默认 8443/udp；因此模板中不提供 `cap_add`，也不建议用 `--cap-add` 方式让容器监听低端口（需要 443/udp 请用原生/systemd 部署）。**验证状态**：v0.2.3 外部 Linux 复测已完成 B1–B4（0.2.3 镜像构建/版本、全新卷 init 8443、healthy/加固/healthcheck/仅 UDP 8443、CLI 2.0.3 冒烟/LN-002/restart 持久化、B4 v0.2.0→v0.2.3 保数据升级 PASS）；本机 QA 仅有 Dockerfile/compose 静态审查（`DOCKER-UNAVAILABLE`）。**v0.2.4 自身的 0.2.4 镜像实机冒烟尚未执行**，请按 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md) 阶段 B 复测（B4/C-upgrade v0.2.4 为可选，v0.2.3 已 PASS）。**`external_port` 建议**：为已映射隧道选择外部端口时避开 OS 临时端口范围（见下文第 10.3 节提示与 [`release-v0.2.4.md`](release-v0.2.4.md) §6、[`faq.md`](faq.md) G4）。
>
> **v0.2.x（当前 v0.2.4）与 v0.1.x 不兼容；v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 兼容**：v0.2.x 会明确拒绝 `version: 1` 的配置与 `state_file`（不迁移、不覆盖旧文件），旧建房密钥/证书/`GLI1` 邀请码/成员与封禁记录均不沿用（该边界自 v0.2.0 起，v0.2.1、v0.2.2、v0.2.3 与 v0.2.4 未改）。从 v0.1.x 升级不是替换镜像原地启动，而是**备份并归档旧数据 → 全新 `init`（必须带 `--listen 0.0.0.0:8443`）→ 空状态启动 → 房主重新固定新指纹、重建网络与 `GLI2` 邀请码**；从 v0.2.0、v0.2.1、v0.2.2 或 v0.2.3 升级则按第 10.3 节原地替换镜像并**保留** v2 配置/证书/`state_file`。v0.2.4 的 `tests/` 改动不影响服务端镜像；仍请把客户端/CLI/桌面同步升级到 `2.0.4`/`2.0.4`/`0.2.4`，服务端镜像一并替换到 `gamelink-server 0.2.4 (protocol v2)` 以保持版本一致。**v0.2.3 外部 Linux 实测已完成 B1–B4（含 B4 v0.2.0→v0.2.3 保数据升级 PASS）**；v0.2.4 自身的 0.2.4 镜像实机冒烟与可选 B4 v0.2.0→v0.2.4 见 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)。详见第 10.3/10.4 节与 [`release-v0.2.4.md`](release-v0.2.4.md)。历史 v0.2.3 说明见 [`release-v0.2.3.md`](release-v0.2.3.md)、v0.2.2 见 [`release-v0.2.2.md`](release-v0.2.2.md)、v0.2.1 见 [`release-v0.2.1.md`](release-v0.2.1.md)；历史 v0.1.1 迁移说明见归档的 [`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)。

## 1. 前提与适用性

- **Linux** 主机，已安装 Docker Engine 20.10+ 与 Compose v2（`docker compose version`）；仅构建镜像时需要 Docker 能拉取基础镜像（`golang:1.27.5-alpine`、`gcr.io/distroless/static-debian12:nonroot`）。
- 一个公网可达的 **UDP** 端口可用；Docker Compose 模板默认 **8443/udp**，不需要域名、TCP 端口或公网证书。
- **原生/systemd 与 Docker 的默认端口不同**：`gamelink-server init` 二进制自身的默认监听仍是 `0.0.0.0:443`，systemd 单元模板也仍以 443/udp 为默认（由 systemd 的 ambient capability 绑定，见 [deploy-systemd.md](deploy-systemd.md)）。**在 Docker 里初始化必须显式写 `--listen 0.0.0.0:8443`**（见第 4 节），否则配置会写成 443，非 root 的容器随后会因权限不足启动失败。
- 仓库的 `deploy/` 目录：`Dockerfile`（`ARG VERSION=0.2.4`）、`Dockerfile.dockerignore`、`docker-compose.yml`、`server.example.json`（v0.2 systemd 布局占位示例）、`gamelink-server.service`（systemd 用）。`deploy/data/` 是运行期数据目录（被 `.gitignore` 忽略，**绝不提交**）。
- 服务器时间同步正常（NTP）；邀请码有效期依赖服务端时钟。

> **Docker Desktop（Windows/macOS）或云托管容器不是公网生产中继的首选**：宿主网络模式在 Docker Desktop 上不可用或行为不同；桥接端口发布经虚拟机/代理后通常无法把真实客户端 IP 传给服务端，且会绕过 UFW。若只有 Windows 电脑，建议使用一台 Linux 小主机/VM 原生部署（二进制 + systemd，或 Linux 上的 Docker host 网络）。

## 2. 镜像内容与约定

`deploy/Dockerfile` 是多阶段构建：

| 项 | 约定 |
|---|---|
| 构建阶段 | `golang:1.27.5-alpine`，`CGO_ENABLED=0`，`-trimpath -ldflags "-s -w -X main.version=${VERSION}"` 构建静态二进制 |
| 版本 | `ARG VERSION=0.2.4`（默认值）；`version` 输出 `gamelink-server 0.2.4 (protocol v2)`；可用 `--build-arg VERSION=...` 覆盖 |
| 运行阶段 | `gcr.io/distroless/static-debian12:nonroot`（无 shell、最小攻击面） |
| 运行用户 | `65532:65532`（nonroot），非 root |
| 入口 | `ENTRYPOINT ["/usr/local/bin/gamelink-server"]`，默认 `CMD ["run"]` |
| 工作目录 | `/var/lib/gamelink` |
| 声明端口 / 卷 | `EXPOSE 8443/udp`、`VOLUME /var/lib/gamelink` |
| 默认监听 | `0.0.0.0:8443/udp`——由 `init --listen 0.0.0.0:8443` 写入 `server.json`，`run` 按配置监听，`healthcheck` 读取同一份配置 |
| 健康检查 | `HEALTHCHECK` 以 exec 形式调用 `gamelink-server healthcheck`（distroless 无 shell）；`healthcheck` 读取工作目录下的 `server.json`，用配置里的证书指纹固定 TLS 探测由 `listen` 推导出的本机地址（Docker 默认 `0.0.0.0:8443` → `127.0.0.1:8443`），`HELLO`+`PING` 成功退出 0；间隔 30s、超时 5s、启动宽限 5s、重试 3 次 |

构建上下文由 `deploy/Dockerfile.dockerignore` 收窄：`.tools/`、`.git/`、`.agent-teams/`、`desktop/`、`client/`、`docs/`、`tests/`、`scripts/`、`deploy/data/`、`*.pem`、`*.key` 等不会进入构建上下文（也不会被打进镜像）。

容器内的默认路径（`init` 以默认旗标在工作目录 `/var/lib/gamelink` 生成）：

| 用途 | 容器内路径 | 宿主卷 `deploy/data/` 下对应路径 |
|---|---|---|
| 配置 | `/var/lib/gamelink/server.json` | `deploy/data/server.json` |
| 证书 | `/var/lib/gamelink/certs/server.crt.pem` | `deploy/data/certs/server.crt.pem` |
| 私钥（敏感） | `/var/lib/gamelink/certs/server.key.pem` | `deploy/data/certs/server.key.pem` |
| 状态（运行期写入，`state_file` v2，运行期首次状态变更才创建） | `/var/lib/gamelink/data/state.json` | `deploy/data/data/state.json` |

`deploy/docker-compose.yml` 的关键配置（以实际文件为准）：服务名 `gamelink-server`，容器名 `gamelink-server`，镜像 `gamelink-server:local`，`build` 上下文为仓库根、Dockerfile 为 `deploy/Dockerfile`；`network_mode: host`（Linux 推荐：不经过 docker-proxy/NAT，保留真实客户端 IP，并让宿主 UFW/nftables 生效；因此**不映射 `ports`**）；`read_only: true`；`user: "65532:65532"`；`cap_drop: [ALL]`，**没有 `cap_add`（不保留任何 capability，也不授权 `NET_BIND_SERVICE`）**；`security_opt: ["no-new-privileges:true"]`；`tmpfs: ["/tmp:size=1m,mode=1777"]`；`restart: unless-stopped`；唯一卷 `./data:/var/lib/gamelink`；`command: ["run"]`（按 `server.json` 的 `listen` 监听，不在命令行覆盖端口）；`healthcheck` 以 exec 形式调用 `/usr/local/bin/gamelink-server healthcheck`。compose 文件的生效配置不含低端口 443、`cap_add` 或 `--listen`；注释中说明了 Docker 默认 `8443/udp` 的原因，以及对外 443 的可选替代路径（宿主层 UDP 重定向需自行实机验证；或改用原生 systemd 默认 443）。

## 3. 构建镜像

在 `deploy/` 目录执行（推荐，与 compose 文件头部注释一致；Dockerfile 默认 `VERSION=0.2.4`，无需额外构建参数）：

```bash
cd deploy
docker compose build
```

等价的替代方式（在仓库根目录执行；`build.context` 为仓库根的上一级 `..`，即仓库根）：

```bash
docker compose -f deploy/docker-compose.yml build
docker build --build-arg VERSION=0.2.4 -f deploy/Dockerfile -t gamelink-server:local .
docker images gamelink-server:local          # 确认镜像存在
docker run --rm gamelink-server:local version  # 期望：gamelink-server 0.2.4 (protocol v2)
```

构建会拉取 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`；若你的网络无法访问这些仓库，请配置镜像加速或代理，不要改用来源不明的镜像。不要升级构建阶段中的 Go 版本（应与 `go.mod` 的 1.27.5 一致）。

## 4. 准备数据卷并初始化

容器以 UID/GID `65532` 运行且根文件系统只读，因此宿主机卷目录必须让 `65532` 可写，且**只有** `deploy/data/` 被挂载为可写：

```bash
mkdir -p deploy/data
sudo chown -R 65532:65532 deploy/data
sudo chmod 700 deploy/data
```

> 若使用 rootless Docker，容器内 UID 映射到宿主的普通用户，`chown` 规则不同；请按 rootless 的卷权限方式处理，并注意 rootless 端口发布经代理可能丢失真实源 IP（改用 host 网络或无根模式外的方案）。

执行一次初始化。**必须带 `--listen 0.0.0.0:8443`**，把 Docker 默认监听地址写入卷内 `server.json`；之后的 `run` 与 `healthcheck` 都读取这份配置。**推荐用 compose（与文件头部注释一致；`run` 会按服务配置以 `65532:65532` 运行并挂载 `./data`，`--rm` 用完即删）：**

```bash
cd deploy
docker compose run --rm gamelink-server init --listen 0.0.0.0:8443
```

等价的纯 `docker run` 写法（在仓库根目录执行）：

```bash
docker run --rm --user 65532:65532 -v "$PWD/deploy/data:/var/lib/gamelink" gamelink-server:local init --listen 0.0.0.0:8443
```

> **为什么不能省略 `--listen 0.0.0.0:8443`**：二进制自身的 `init` 默认值是 `0.0.0.0:443`（原生/systemd 路径默认仍为 443）。若在容器里省略该旗标，配置会写成 `0.0.0.0:443`；随后 `docker compose up -d` 的 `run` 以非 root `65532` 在 host 网络下读取这份配置，无法绑定低端口，会以 `permission denied` 启动失败。`init` 本身以非 root 写出配置文件不需要绑定端口，所以省略旗标时 `init` 看起来成功，问题会在启动时才暴露。

`init` 的行为：

- **stdout**：证书指纹（64 位小写 hex）、`host_key_id`（展示用）与**建房密钥** `glhost_...`（开头为 `glhost_`，共 59 字符）。**明文只在这一次输出**，不写入任何文件或日志。
- **stderr**：进度日志。
- 在 `/var/lib/gamelink` 写出 `server.json`（`"version": 2`，默认权限 `0644`，其中 `listen` 为本次 `--listen` 指定的 `0.0.0.0:8443`）、`certs/server.crt.pem`（`0644`）、`certs/server.key.pem`（`0600`），并自动创建 `certs/` 目录；配置里只有 v2 派生公钥 `host_public_key`。默认 `state_file` 为 `data/state.json`（相对工作目录），该文件在运行期首次状态变更时才创建（首次启动尚无网络时可能还看不到它；其父目录会自动创建）；写入时以 `0600` 原子落盘并保留属主。以 `65532:65532` 运行时文件归属该 UID，容器可读、卷可写。
- 目标文件任一已存在时默认报错退出、不覆盖；确需重新初始化时加 `--force`（**同样必须带 `--listen 0.0.0.0:8443`**；全量重建配置/证书/私钥，**不会触碰 `state_file`**），或只轮换房主公钥用 `--rotate-host-key`（见第 10 节）。`--force` 后 `state_file` 若仍是旧的 v1 文件，v0.2.4 启动会拒绝加载它且不覆盖——必须先按第 10.4 节把它备份并移走，让服务以全新 v2 状态启动。`--rotate-host-key` 只接受已有且合法的 **v2** 配置；v1 配置会被拒绝。

**立刻做两件事：**

1. 把 stdout 中的 `glhost_...` 建房密钥离线保存到密码管理器或纸质备份，清理不该保留的终端记录/临时文件。不要写进仓库、聊天群、工单或云笔记。丢失后无法从服务器找回，只能轮换。这是 **v0.2.4 新生成**的密钥（旧 v0.1.x 的建房密钥不能沿用）。
2. 记下 stdout 中的**证书指纹**，房主客户端首次连接时用它核对（TOFU）。v0.2.4 全新 `init` 生成的证书与指纹**不同于**旧 v0.1.x；旧邀请码内嵌旧指纹与旧地址，全部作废。

也可以显式指定容器内路径，例如把状态文件放在卷根下（生成后的宿主机路径随之改变；相应调整 `healthcheck` 读取的配置路径或用默认工作目录配置；`--listen` 仍必须为 `0.0.0.0:8443`）：

```bash
docker run --rm --user 65532:65532 \
  -v "$PWD/deploy/data:/var/lib/gamelink" \
  gamelink-server:local init \
  --config /var/lib/gamelink/server.json \
  --cert /var/lib/gamelink/certs/server.crt.pem \
  --key /var/lib/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json \
  --listen 0.0.0.0:8443 --server-name "Game Link Relay"
```

检查生成结果（应看到 `server.json` 与 `certs/`，属主为 `65532`；私钥/配置为 0600 更好；并确认配置里的监听地址是 8443）：

```bash
sudo ls -laR deploy/data | sed -n '1,40p'
sudo grep -n '"listen"' deploy/data/server.json     # 期望："listen": "0.0.0.0:8443"
```

> 配置文件里的 `cert_file`/`key_file`/`state_file` 是**容器内路径**（如 `certs/server.crt.pem`），不是宿主机路径；卷挂载点必须保持 `/var/lib/gamelink`。不要把它改成宿主机的绝对路径。

## 5. 启动、查看状态与健康检查

```bash
cd deploy
docker compose up -d
docker compose ps
docker compose logs -f --tail=50
```

> 在仓库根目录等价写法为 `docker compose -f deploy/docker-compose.yml up -d` 等（相对路径按 compose 文件所在目录解析）。

`docker compose ps` 中应看到 `gamelink-server` 为 `Up` 且健康状态变为 `healthy`（取决于启动等待与 `start_period`）。其它检查方式：

```bash
# 查看容器健康状态（把 <container> 换成 docker compose ps 显示的容器名）
docker inspect --format '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' <container>

# 在运行中的容器里执行健康检查（distroless 无 shell，但可直接 exec 二进制）
# 读取 /var/lib/gamelink/server.json，探测由 listen 推导出的 127.0.0.1:8443
docker compose -f deploy/docker-compose.yml exec gamelink-server \
  /usr/local/bin/gamelink-server healthcheck

# 宿主上确认只有预期的 UDP 监听（Docker 默认 8443/udp）
sudo ss -lunp | grep -F ':8443'

# 期望：gamelink-server 监听 0.0.0.0:8443（UDP）；不应再有 gamelink-server 对 443/udp 的监听
```

`docker compose stop` 向主进程发送 `SIGTERM`：服务端停止接受新连接/流，向已认证会话发送「服务端停机，请稍后重连」事件（连接关闭前默认等待约 75ms 冲刷事件）后关闭，落盘 `state_file` 并以退出码 0 退出（可在 compose 配置 `stop_grace_period` 留足时间）；若超时 Docker 会 `SIGKILL`。容器带有 `restart: unless-stopped`，单次崩溃会被自动拉起。

### 5.1 为什么 Docker 默认是 8443/udp，而不是 443

**D1 历史（v0.1.0 Linux 实机测试）**：v0.1.0 的 compose 模板让容器以非 root `65532:65532`、`network_mode: host`、`read_only: true` 与 `cap_drop: [ALL]` 运行，并试图用 `cap_add: [NET_BIND_SERVICE]` 补回绑定低端口的能力去监听 443/udp。真实 Linux Docker 主机上的结果显示：Docker 不会把这项额外 capability 授予非 root 容器进程的 effective/ambient 集合，进程在 host 网络下绑定 443/udp 仍然权限不足，服务无法按默认路径启动。这不是可以通过 `privileged: true` 或改回 root 来"修好"的问题——那会放弃最小权限。**v0.1.1 起 compose 模板不再包含 `cap_add` / `NET_BIND_SERVICE`，默认改为非特权高位端口 `8443/udp`**：由第 4 节的 `init --listen 0.0.0.0:8443` 写入 `server.json`，`run` 按配置监听，`healthcheck` 读取同一配置并探测 `127.0.0.1:8443`。

**原生/systemd 仍然默认 443**：`gamelink-server init` 的二进制默认值仍是 `0.0.0.0:443`，`deploy/gamelink-server.service` 未随本次 Docker 修订改动，仍通过 systemd 的 `AmbientCapabilities=CAP_NET_BIND_SERVICE` 与 `CapabilityBoundingSet=CAP_NET_BIND_SERVICE` 让非 root 的 `gamelink` 用户绑定 443/udp（systemd 与 Docker 的能力授予机制不同；该路径的首次部署仍请按 [deploy-systemd.md](deploy-systemd.md) 逐项验证）。原生部署不需要、也不应套用 Docker 的 8443 默认值；反过来 Docker 默认流程也不需要任何 capability。

**如果你确实要让 Docker 部署对外提供 443/udp（可选替代方案，需自行实机验证）**：保持容器按默认监听 8443、非 root、只读、不加任何 capability，在**宿主机网络层**把 443/udp 重定向到本机的 8443/udp（例如 nftables 的 redirect/TPROXY 等机制，必须保留真实客户端源 IP；不要 DNAT 到非本机或网桥地址，否则按 IP 限速与日志会失真，返回路径也必须正确）。该重定向**不是仓库默认配置，v0.1.1 未实现、未在实机验证**；上线前必须在目标 Linux 实机上验证监听、重定向、源 IP 保留与完整 TCP/UDP 往返。另一种可选做法是改用原生 systemd 部署（默认 443/udp）。

**不要这样做**：

- 不要把 `cap_add: [NET_BIND_SERVICE]`、`privileged: true` 或 `user: root` 加回 compose 去换 443——D1 已证明前者的默认路径在真实 Linux 上失败，后者破坏加固前提。
- 不要在 compose 的 `command` 里覆盖监听端口（例如 `["run", "--listen", "0.0.0.0:8443"]`）：`healthcheck` 读取的是 `server.json` 里的 `listen`，配置与命令行不一致时探针会探测错误端口而一直 `unhealthy`。**监听端口只通过 `init --listen 0.0.0.0:8443` 写入配置**。
- 不要仅为容器降低 `net.ipv4.ip_unprivileged_port_start`（会放宽整机非特权进程绑定低端口，通常不推荐）。

若日志出现 `bind: permission denied` 或 `listen udp ...: permission denied`，请先核对 `deploy/data/server.json` 的 `listen` 是否为 `0.0.0.0:8443`（常见原因是 init 时漏写 `--listen`，或卷里残留了旧版生成的 443 配置；v0.2.4 还会因 `version: 1` 配置直接拒绝启动，见第 10.4 节）。

## 6. 防火墙、云安全组与 host 网络

`network_mode: host` 下容器与宿主共享网络栈：服务端在宿主所有接口上监听 `server.json` 中的 UDP 端口（Docker 默认 **8443/udp**），**UFW/nftables/云安全组真正生效**，且服务端能看到真实客户端 IP。只需放行该 UDP 端口与受限来源的 SSH：

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp comment 'SSH (建议限制来源)'
sudo ufw allow 8443/udp comment 'Game Link relay (QUIC)'
sudo ufw enable
sudo ufw status verbose
```

同时检查云安全组/网络 ACL（入站仅 UDP 8443 + 管理 SSH；IPv6 若启用也需核对）。Docker 部署从 v0.1.x 升级到 v0.2.4 后端口方案不变（仍是 8443/udp），沿用现有防火墙规则即可；旧规则不要遗留未使用的端口。**不要**在 compose 里添加 `ports:`；若必须用桥接网络发布端口，请先读 [security.md](security.md) 第 6 节：Docker 的 `-p`/`ports:` 会绕过 UFW，且可能经 docker-proxy 把源 IP 变成网桥网关（所有成员共享同一按 IP 限速桶）。

从**另一台位于外网的机器**验证 UDP **8443** 可达、其他端口不可达。客户端、房主设置与邀请码中的服务器地址都要写成 `宿主地址:8443`（例如 `relay.example.com:8443` 或 `<YOUR_SERVER_IP>:8443`）。

## 7. 配置调整

编辑 `deploy/data/server.json`（宿主机上；对应容器内 `/var/lib/gamelink/server.json`）。它是 `init` 生成的真实配置；`deploy/server.example.json` 只是字段与路径布局的**占位示例**（`_comment` 字段被忽略，`host_public_key` 占位符故意非法，**不能直接运行**）。修改后重启：

```bash
docker compose -f deploy/docker-compose.yml restart gamelink-server
```

完整字段与默认值见 [`protocol.md`](protocol.md) 第 11 节与 `deploy/server.example.json`；常用项：

| 字段 | 默认 | 说明 |
|---|---|---|
| `listen` | Docker 流程为 `0.0.0.0:8443`（由 `init --listen 0.0.0.0:8443` 写入）；二进制自身 `init` 的默认值为 `0.0.0.0:443` | QUIC/UDP 监听地址；host 网络下即宿主端口。容器以非 root 运行，只能取 `>= 1024` 的非特权端口；改端口需同步防火墙、云安全组、客户端地址与邀请码 |
| `version` | `2`（`init` 写入；示例亦为 2） | 必须为 2；`version: 1` 的 v0.1.x 配置被明确拒绝，不迁移 |
| `server_name` | `Game Link Relay` | `SERVER_HELLO.server_name` 展示名 |
| `max_connections` | `256` | 全局并发连接上限（1..10000） |
| `limits.*` | 见下表与协议 11.2 | 网络/隧道/成员/中继流/UDP flow/UDP 路由/控制帧/数据报/空闲超时；越界或越过协议硬上限被拒绝 |
| `rate_limits.*` | 见下表与协议 11.3 | 单 IP、单连接与每网络中继速率；全部须为正数。v2 字段为 `datagrams_per_second_per_network`、`relay_bytes_per_second_per_network`（v1 旧字段名不再接受） |
| `state_file` | 默认容器内 `data/state.json`（相对工作目录；绝对路径按 `init` 旗标） | **v2 持久化状态**：保存网络/成员角色与资料/隧道参数与锁/配额/访客保留标记/邀请记录/封禁指纹/宿主资料（`online` 不持久化；不含明文密钥/负载/原始指纹分量）。置空（`init --no-state`）= 纯内存模式（重启**丢失全部网络/成员/邀请/封禁**；不推荐生产）。启动遇到 `version: 1` 或损坏文件会明确报错并**拒绝启动、不覆盖旧文件**。每次状态变更在回成功响应前以 `0600` 原子写入：首次保存归执行者（容器内 `65532`），后续保存保留属主/属组与 `0600`，无法保留则本次落盘失败（不替换旧状态） |
| `log_level` | `info` | 保持 `info`/`warn`；不要长期开 `debug` |

常用 `limits` 默认值（括号为协议硬上限/范围；完整见 [protocol.md](protocol.md) 第 11 节与 `deploy/server.example.json`）：`max_networks=16`（64）、`max_tunnels_per_network=32`（128）、`max_members_per_network=32`（256）、`max_relay_streams_per_conn=128`（1024）、`max_relay_streams_per_owner=1024`（4096）、`max_udp_flows_per_conn=64`（1024）、`max_udp_routes_per_owner=2048`（8192）、`max_control_payload=131072`（范围 65536..1048576，硬上限 1 MiB）、`max_datagram_size=1200`（576..1200）、`udp_flow_idle_seconds=60`（5..600）。玩家自有隧道配额 2、每网络邀请历史 128 与昵称宽度 16 列是协议常量，不在 `limits` 中。

常用 `rate_limits` 默认值：`max_connections_per_ip=32`、`connection_attempts_per_second_per_ip=20`、`auth_failures_per_minute_per_ip=10`、`join_attempts_per_minute_per_ip=20`、`control_requests_per_second_per_conn=50`、`relay_opens_per_second_per_conn=50`、`datagrams_per_second_per_conn=1000`、`datagrams_per_second_per_network=5000`、`relay_bytes_per_second_per_network=33554432`（32 MiB/s，TCP+UDP 合计）。

修改后可用 `docker compose logs` 与 `healthcheck` 验证。`healthcheck` 每次运行时读取当前 `server.json` 并重新推导探测地址（`0.0.0.0:8443` → `127.0.0.1:8443`），所以只改 `listen` 并重启即可同时改变监听与探针；如果改动了 `listen` 端口，记得把 `deploy/data/server.json` 的属主保持为 `65532`、UFW/云安全组放行新 UDP 端口并废弃旧端口，并让各邀请者重新生成含新 `host:port` 的 `GLI2` 邀请码。

## 8. 日志、监控与重启策略

- `docker compose logs -f --tail=100 gamelink-server` 查看 stderr 文本日志；日志只含时间、连接/网络/隧道计数、错误码等，不含建房密钥、邀请码、邀请密钥/哈希、签名、设备种子、设备指纹原始分量或中继负载。若发现敏感内容，请保留脱敏证据并按 `SECURITY.md` 私密报告。
- 启动日志会包含监听地址（Docker 默认 `0.0.0.0:8443`）、`host_key_id` 与证书指纹（均为非敏感公开值）；这些可以出现在日志中，证书私钥、建房密钥与邀请密钥则绝不允许出现。
- 配置 Docker 日志轮转（`/etc/docker/daemon.json` 的 `log-driver`/`log-opts` 或 compose 的 `logging`），防止日志占满宿主磁盘；限制可读取日志的用户。
- compose 已设置 `restart: unless-stopped`；单次崩溃由重启策略拉起，健康检查只报告状态，不会因 unhealthy 自动重启容器。资源紧张时可按 compose 注释追加 `pids_limit`/`mem_limit`。
- 容器为 distroless，无 shell、无包管理器；这是有意的最小化。排障依靠 `logs`、`inspect`、`healthcheck` 与从宿主检查卷文件/端口，不要试图在镜像里装工具。
- 不要挂载 `/var/run/docker.sock`、不要把 Docker daemon 暴露到 TCP；不要把其他服务混进同一个 `network_mode: host` 的 compose 项目。

## 9. 备份、恢复与迁移

**需要备份的内容**（全部为敏感治理元数据，加密保存并限制访问）：

- `deploy/data/server.json`（`version: 2`）、`deploy/data/certs/server.crt.pem`、`deploy/data/certs/server.key.pem`
- `deploy/data/data/state.json`（`state_file` v2；或你通过 `--state`/`--no-state` 决定的路径。启用持久化时它保存全部网络/成员角色/隧道参数与锁/配额/保留标记/邀请记录哈希/封禁指纹；建议每次变更后或停机时备份）
- **建房密钥单独离线备份**，不与服务器备份放在同一处

```bash
# 示例：优雅停机后备份整个数据卷（请替换 <BACKUP_DIR>）
docker compose -f deploy/docker-compose.yml stop
sudo tar -C deploy -czf /tmp/gamelink-data-backup.tar.gz data
docker compose -f deploy/docker-compose.yml start
sudo mv /tmp/gamelink-data-backup.tar.gz <BACKUP_DIR>/
```

备份包含服务端私钥、成员设备名/昵称、设备指纹哈希、邀请哈希与封禁记录：`chmod 0600` 并加密后保存，不要提交仓库或同步到公共网盘。不要依赖“重建后重新加好友”来代替备份：纯内存模式或丢失 `state_file` 会丢失全部网络与封禁。

**恢复 / 迁移到新机**（保留原证书则指纹不变）：

1. 新机安装 Docker、构建/获取同一镜像；克隆仓库得到 `deploy/`。
2. 把**同一版本线（v0.2.x）**的备份解压还原到 `deploy/data`，保持目录结构与文件名；`sudo chown -R 65532:65532 deploy/data && sudo chmod 700 deploy/data`，配置与私钥 `0600`。确认 `server.json` 为 `version: 2` 且 `listen` 是非特权端口（应为 `0.0.0.0:8443`），`state_file` 指向 `data/state.json`。**v1 的 `server.json`/`state.json` 备份不能用于还原到 v0.2.4**（服务端会拒绝启动）；v0.1.x 备份只能配合旧版二进制回滚。
3. `docker compose -f deploy/docker-compose.yml up -d`，确认 `healthy`、日志正常、`ss -lunp` 只有预期 UDP 监听（默认 8443）；从外网验证该 UDP 端口可达、云安全组与 UFW 已放行 8443/udp。
4. 沿用同一 v0.2.4 证书时旧指纹仍然匹配；`state_file` v2 恢复后各网络的全部成员记录/角色/隧道/邀请/封禁回到备份时刻（在线状态归零）：房主重连 `NETWORK_OPEN` 后按快照对账自有隧道，成员自动 `MEMBER_RESUME` 恢复；房主离线时成员自有隧道仍可用。换了公网地址或端口见 [faq.md](faq.md) D5；邀请码内嵌 `host:port`，端口变化后需由各邀请者重新生成并分发 `GLI2` 邀请码。

## 10. 轮换、重新初始化与升级

> 先读 [security.md](security.md) 第 4 节。轮换改变房主凭证/证书指纹，顺序错了成员会连不上。

### 10.1 重新生成建房密钥与证书（完整轮换；用于密钥泄露或服务器失守）

`init --force` 在同一位置重新生成并覆盖**配置、证书、私钥**（新的 v0.2 建房密钥、新自签证书、`"version": 2` 新配置；覆盖已有文件时保留原权限位，并在可保留时保留原属主/属组；原配置里自定义的 `limits`/`rate_limits` 会重置为本次生成值）：证书指纹与 `host_key_id` 改变，旧 `GLI2` 邀请码（内嵌旧指纹）与旧房主档案立即失效。**`--force` 不会触碰 `state_file`**，是否保留由你决定：若卷内残留 v1 `state_file`，v0.2.4 会拒绝启动且不覆盖它，必须先备份并移走；若保留 v2 `state_file`，网络/成员/邀请/封禁记录仍在，但因证书指纹已变，旧邀请无效、成员必须重新导入含新指纹的新码（旧成员记录仍占名额，建议在全新/清空的状态上重建网络）。**在 Docker 流程中执行 `--force` 同样必须带 `--listen 0.0.0.0:8443`**，否则新配置会被写成默认的 `0.0.0.0:443`，随后非 root 的 `run` 将无法绑定端口。

```bash
docker compose -f deploy/docker-compose.yml stop
# 先完成第 9 节备份并确认可用
# 若卷内文件属主已不是 65532（曾手工改过）：先 sudo chown -R 65532:65532 deploy/data，否则 --force 会因无法保留属主而报错中止
docker run --rm --user 65532:65532 \
  -v "$PWD/deploy/data:/var/lib/gamelink" \
  gamelink-server:local init --force --listen 0.0.0.0:8443
# 等价的 compose 写法（在 deploy/ 目录）：docker compose run --rm gamelink-server init --force --listen 0.0.0.0:8443
# 属主本来就是 65532 时：三文件的属主/属组与权限位（配置原权限位、证书 0644、私钥 0600）均保留，无需再 chown。
# 若报错 cannot preserve owner：退出码 1，出问题的文件未被替换；先 chown -R 65532:65532 deploy/data 再重试。
```

1. 保存新输出的建房密钥与新指纹；旧建房密钥作废。
2. 若怀疑服务器/状态被污染，或卷里残留 v1/损坏的 `state.json`：先完成第 9 节备份，再 **移走**（不要原地改写）`deploy/data/data/state.json`（确认路径）让服务端以全新空状态启动。只有确认保留的是可信的 **v2** 状态时才能保留它：网络/角色/邀请哈希/封禁会延续，但新证书指纹改变了所有旧 `GLI2` 邀请码的有效性，成员仍须清掉旧网络档案并用含新指纹的新邀请码重新接入；旧成员记录会占用名额，必要时删除网络后重建。
3. `docker compose -f deploy/docker-compose.yml up -d`，检查 `healthy`、`sudo grep -n '"listen"' deploy/data/server.json` 为 `0.0.0.0:8443` 与日志正常。
4. 房主客户端重新填写地址（`宿主地址:8443`）与**新建房密钥**，核对并固定**新指纹**；重新生成各网络邀请码。成员删除旧网络档案并导入新邀请码。
5. 告知成员旧邀请码全部失效；若怀疑房主电脑也被入侵，按 [security.md](security.md) 第 5.5 节处理。

### 10.2 仅怀疑建房密钥泄露（保留证书与指纹）：`init --rotate-host-key`

若你确认服务器与证书私钥未失守，只想让旧建房密钥失效，使用**只轮换房主公钥**模式：

```bash
docker compose -f deploy/docker-compose.yml stop
docker run --rm --user 65532:65532 \
  -v "$PWD/deploy/data:/var/lib/gamelink" \
  gamelink-server:local init --rotate-host-key --config /var/lib/gamelink/server.json
# 配置已归 65532 且权限正确时：属主/属组/权限位原样保留，无需再 chown。
docker compose -f deploy/docker-compose.yml up -d
```

- 读取已有且合法的 **v2** `--config`，生成新的 v2 建房密钥、派生新公钥并原子写回 `host_public_key`，**保留其余配置字段**（包括你原有的 `listen`，Docker 默认即 `0.0.0.0:8443`，所以本模式不需要、也不接受 `--listen`）；**不改动证书、私钥与 `state_file`**，证书指纹不变。该模式只需指定 `--config`；与 `--force` 及任何其他显式旗标互斥，同时指定会报用法错误（退出码 2）。若配置仍是 v1，加载会被拒绝（不迁移），请按第 10.4 节全新初始化。
- stdout 只在此次输出**新**建房密钥 `glhost_...` 与 `host_key_id`；立即离线保存新密钥，旧建房密钥随即失效。
- 重新启动容器后新公钥生效：旧建房密钥无法再通过 `HOST_AUTH`；v2 `state_file` 中的网络、角色、成员记录、隧道与锁/配额/保留标记、邀请哈希与封禁指纹全部保留，证书指纹未变，成员无需更换邀请码。房主客户端把建房密钥更新为新值即可（服务器地址仍为 `宿主地址:8443`；若 v2 状态缺失/损坏则服务端拒绝启动，先按第 9、10.4 节恢复或重建）。
- 必须重启服务使新公钥生效（运行中的进程仍持有旧公钥）；上面的顺序已包含停机。
- 覆盖写已有文件时保留原权限位（首次 `init` 默认 `0644`），并在 Unix 上**可保留时**一并保留原属主/属组（执行者为 root，或执行者本身是原文件属主且能保留原属组）。容器内以 `--user 65532:65532` 执行时：新建文件归 `65532`；卷内原本归 `65532` 的文件在 `--rotate-host-key` / `--force` 后仍归 `65532`（配置保留原权限位，`--force` 的新证书 `0644`、新私钥 `0600`），**无需再次 `chown`**。
- **无法保留属主时 fail-closed**：例如卷内文件属主不是 `65532`、容器内进程既非 root 又非原属主，`init` 报错退出（退出码 1，错误含 `cannot preserve owner ... operation not permitted`），临时文件被清理，出问题的原文件逐字节不变。先 `sudo chown -R 65532:65532 deploy/data` 并确认权限，再重试。注意 `--force` 逐文件原子：若在配置步失败，按顺序先处理的证书/私钥可能已被替换。
- `--rotate-host-key` 只改配置文件（证书、私钥、`state_file` 字节不变），配置的属主/属组/权限位在可保留时保持不变；`--force` 则按 `0644`/`0600` 重新生成证书与私钥（属主/属组可保留时保留）。**属主保留只保证与原文件一致，不会修正原本错误的属主**：若首次以错误属主创建了文件（如手工 `sudo init` 得到 root 属主），容器内 `65532` 再轮换可能直接报错，以 root 操作则可能安静地保留错误属主；请确保首次 `init` 就用 `--user 65532:65532`，或事后 `chown -R 65532:65532 deploy/data`。

### 10.3 升级（0.2.x 小版本内）

v0.2.x 的小版本/补丁升级可以原地替换镜像并保留 v2 数据。**v0.2.4 就是这种补丁升级**（从 v0.2.0、v0.2.1、v0.2.2 或 v0.2.3 升级）：协议仍 `gamelink/2`，服务端镜像内产品代码与 v0.2.3 相同（`server/` 零改动），仅版本元数据更新到 `0.2.4`；不需要重新 `init`、不需要清空卷、不轮换证书/建房密钥，也不要重新分发仍有效的邀请码（除非你主动轮换）。**v0.2.4 的改动是测试可靠性补丁 LN-R023-01**（`tests/` 端口分配器修复，非镜像内容）与版本元数据；v0.2.3 的 LN-R022-01 是客户端运行时修复（已由 v0.2.3 外部独立 Linux 真实 `-race` 关闭，v0.2.4 `client/` 零改动、原样继承），v0.2.2 的 LN-R021-01 是测试同步修复、v0.2.1 的 LN-002 是客户端邀请列表初始同步修复，因此 Docker 服务端镜像仅是版本号变化。**v0.2.3 外部 Linux 复测已实测 B4 v0.2.0→v0.2.3 保数据升级 PASS**（真实 v0.2.0 旧镜像/旧数据、同卷不重新 `init`、配置/证书/私钥哈希不变、原网络/成员/角色/邀请历史/隧道保留、旧有效邀请码以独立指纹导入成功、state v2 无明文）；v0.2.4 服务端产品代码与数据格式相同，继承该兼容性。仍建议服务端与所有客户端一起升级到 **`0.2.4` / CLI `2.0.4` / 桌面 `0.2.4`**。**v0.2.4 自身的 0.2.4 镜像实机冒烟按 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md) 阶段 B 执行；B4/C-upgrade v0.2.0→v0.2.4 为可选抽检（若随包附带 v0.2.0 兼容输入），已无必跑升级缺口。** 另：若你的客户端把某个隧道的 `external_port` 选在 OS 临时端口范围（Linux 默认 `32768–60999`、Windows 默认 `49152–65535`），Linux 上所有者重连/重启时可能遇到已知低风险产品边界 LN-R023-02（请求者回环监听 `bind: address already in use`，直到冲突的 QUIC wildcard socket 关闭）；这不是 v0.2.4 的运行时修复，建议改用 `8443`/`443` 等固定低位端口或 `20000–29999` 等非临时范围（详见 [`release-v0.2.4.md`](release-v0.2.4.md) §6、[`faq.md`](faq.md) G4 与下表排障行）。先备份（第 9 节），再升级代码与镜像：

```bash
# 以下命令在仓库根目录执行
git pull                                                  # 或同步新版本 deploy/ 与源码
docker compose -f deploy/docker-compose.yml build         # v0.2.x 镜像：默认 VERSION=0.2.4
docker run --rm gamelink-server:local version             # 期望：gamelink-server 0.2.4 (protocol v2)
docker compose -f deploy/docker-compose.yml stop          # 优雅停机，状态落盘
grep -n '"listen"' deploy/data/server.json                # 核对当前监听地址
```

确认 `server.json` 中 `"version": 2`、沿用原证书/私钥，`deploy/data` 保持不变，然后 `docker compose -f deploy/docker-compose.yml up -d`；检查 `healthy`、日志、端口、`sudo ss -lunp | grep -F ':8443'` 与客户端自动重连。只替换镜像/容器并保留 v2 数据时，原证书指纹不变、网络/成员/角色/隧道/邀请/封禁延续（`state_file` v2 在加载时在线状态归零，客户端重连后恢复），端口与防火墙规则不变。`up -d` 会重建使用新镜像的容器；`docker compose stop` 的优雅停机保证状态落盘。若 `docker compose build` 后 `version` 仍显示旧版本，确认没有复用旧镜像标签（必要时 `docker compose build --pull --no-cache`，或删除本地 `gamelink-server:local` 后重建）。不要执行 `docker compose down -v` 或删除 `deploy/data`，除非你明确要丢弃状态。

### 10.4 从 v0.1.x 升级到 v0.2.4（不兼容，全新初始化）

**不要**把旧镜像替换成 v0.2.4 后直接 `up -d`：v0.2.4 遇到 v1 `server.json` 或 v1 `state_file` 会明确报错并拒绝启动（且不覆盖旧文件）。v0.2.4 不提供 v1→v2 数据迁移；旧建房密钥、证书、`GLI1` 邀请码、成员/邀请/封禁记录均不沿用。Docker 默认端口仍是 **8443/udp**，防火墙规则无需改变。

1. **停止并备份旧数据**：`docker compose -f deploy/docker-compose.yml stop`；按第 9 节把整个 `deploy/data` 备份到受保护的位置（含旧 `server.json`、`certs/`、`data/state.json`（v1）），并确认旧建房密钥离线备份可用。把备份加密保存；它只用于审计或回滚到 v0.1.x，**不能**还原给 v0.2.4 使用。
2. **清空运行卷使其可全新初始化**：把旧的 `deploy/data/server.json`、`certs/` 与 `data/state.json` 移出/归档（或改用全新的空卷）。推荐停容器后对空目录 `sudo chown -R 65532:65532 deploy/data && sudo chmod 700 deploy/data`；若沿用旧目录，务必确认其中已无 `server.json`/`certs/server.*.pem`/`data/state.json` 等生成物（旧 `server.json` 存在时 `init` 会拒绝覆盖；旧 v1 状态存在时服务端会拒绝启动）。
3. **构建并核对 v0.2.4 镜像**：

   ```bash
   cd deploy
   docker compose build
   docker run --rm gamelink-server:local version     # 期望：gamelink-server 0.2.4 (protocol v2)
   ```

4. **全新 `init`（必须带 `--listen 0.0.0.0:8443`）**：

   ```bash
   docker compose run --rm gamelink-server init --listen 0.0.0.0:8443
   ```

   stdout 输出**新**证书指纹、新 `host_key_id` 与**新**建房密钥（`glhost_...`，仅显示一次）；立即离线保存建房密钥并记下新指纹。生成的 `deploy/data/server.json` 为 `"version": 2`，`host_public_key` 是新派生公钥。旧的 v0.1.x 建房密钥不能用（v2 派生规则不同）；旧证书不被沿用，**新指纹必然与旧指纹不同**。
5. **启动并验证 v2**：`docker compose up -d`；确认 `healthy`、`docker compose logs` 显示监听 `0.0.0.0:8443` 且无版本/状态错误、`sudo ss -lunp | grep -F ':8443'` 只看到 `gamelink-server` 的 UDP 监听。`deploy/data/data/state.json` 会在首次状态变更后以 v2 生成；`sudo grep -n '"version"' deploy/data/server.json` 应为 `2`。防火墙/云安全组继续放行 8443/udp。
6. **重建网络与分发新邀请码**：房主客户端必须是 v0.2.4 并且使用**新的空数据目录**（旧的 `%APPDATA%\GameLink` 数据不兼容，见 [release-v0.2.4.md](release-v0.2.4.md)）→ 重新添加服务器（`宿主地址:8443`）与**新建房密钥** → 核对 `init` 输出的新指纹并 TOFU 固定 → 创建新网络、添加隧道 → 生成新的 `GLI2` 邀请码。成员同样清空旧客户端数据目录后重新导入 `GLI2` 码（一律先为访客）。旧 `GLI1` 码全部失效；旧成员记录、旧封禁、旧证书都不复存在（全新状态）。
7. **旧数据处置**：确认新服务端运行正常并已备份新配置后，按数据保留策略处置旧 v1 备份（加密归档或安全销毁）。不要同时把 v1 文件放回运行目录。
8. **回滚**：若要回到 v0.1.x，需同时恢复旧版镜像/仓库版本与备份的旧 `deploy/data`（旧配置/证书/v1 状态）和防火墙规则；v0.2.4 期间新建的网络/成员/邀请不会出现在 v0.1.x 中。v0.1.0 的 Docker 443 路径在 Linux 实机已失败，历史 v0.1.1 的迁移细节见归档的 [release-v0.1.1-checklist.md](release-v0.1.1-checklist.md) 与 [server-retest-v0.1.1.md](server-retest-v0.1.1.md)，不建议回滚到没有 `state_file`/旧端口策略的版本。

### 10.5 卸载

```bash
docker compose -f deploy/docker-compose.yml down
docker image rm gamelink-server:local
# 数据（含证书私钥与状态）在 deploy/data；确认不再需要后再手动删除
```

## 11. 排障

| 现象 | 可能原因与处理 |
|---|---|
| 容器反复重启，日志 `permission denied`（写文件/创建状态） | `deploy/data` 属主不是 `65532`：`sudo chown -R 65532:65532 deploy/data`、`chmod 700 deploy/data`；确认卷挂载点为 `/var/lib/gamelink` |
| 日志 `bind: permission denied` / `listen udp ...: permission denied`（容器启动失败或反复重启） | 配置里的 `listen` 是低端口：最常见是 `init` 时漏了 `--listen 0.0.0.0:8443`，或卷里残留了 v0.1.x 生成的 443 配置。用 `sudo grep -n '"listen"' deploy/data/server.json` 核对：全新 v0.2.4 部署按第 4 节带 `--listen 0.0.0.0:8443` 重新初始化；从 v0.1.x 升级按第 10.4 节全新初始化（不能只改 v1 配置的 `listen`，v2 会拒绝 v1 配置）。**不要**通过加回 `cap_add: [NET_BIND_SERVICE]`、`privileged: true` 或 `user: root` 解决（D1：非 root 容器在 host 网络下 `cap_add` 无效，且违背最小权限） |
| 日志 `address already in use` | 宿主 `8443/udp` 被其他进程占用：`sudo ss -lunp \| grep ':8443'`；停止冲突进程或通过配置改端口（并同步防火墙、云安全组、客户端地址与邀请码） |
| 构建镜像失败（拉取基础镜像/网络超时） | 配置 Docker 镜像源/代理后重试；不要换用来历不明的基础镜像 |
| 状态一直是 `starting` 或 `unhealthy` | 查看 `logs` 与 `inspect` 的健康检查输出；确认 `server.json` 及证书文件存在、路径为容器内路径、`listen` 与实际端口一致（Docker 默认 `0.0.0.0:8443`，探针探测 `127.0.0.1:8443`）、容器以非 root 运行且端口不是低端口；是否因配置与命令行端口不一致导致探针打错端口 |
| `docker compose ps` 显示 `exited`，日志提示找不到配置/证书 | `init` 未成功或卷路径不对；确认 `deploy/data/server.json` 存在且 `docker compose` 是在 `deploy/` 或仓库根以 `-f deploy/docker-compose.yml` 运行（相对路径按 compose 文件解析） |
| 外网连不上但容器健康 | UFW/云安全组未放行 UDP **8443**；从另一台外网机器复测；确认客户端服务器地址与邀请码写的是 `宿主地址:8443`；确认 `listen` 为 `0.0.0.0:8443` 且 `sudo ss -lunp` 可见该监听；确认客户端/服务端版本均为 v0.2.4（CLI 2.0.4）且客户端使用的是新 `GLI2` 邀请码 |
| 所有者重连/重启后请求者某条映射一直不可用，客户端 `ListenErrors` 报 `address already in use` | 可能该隧道的 `external_port` 落在 OS 临时端口范围（Linux 默认 `32768–60999`、Windows 默认 `49152–65535`）：Linux 上所有者重连/`StartNetwork` 新建的 QUIC 客户端 wildcard socket 可能抢占刚释放的同一端口，与请求者回环监听 `127.77.x.y:<port>` 互斥（已知低风险产品边界 LN-R023-02，Windows 未复现，**v0.2.4 未改产品运行时**）。处置：隧道所有者把 `external_port` 改为非临时范围（如 `20000–29999` 或 `8443`/`443` 等固定低位端口）并在请求者重新映射；或重启请求者客户端释放冲突 socket。详见 [`faq.md`](faq.md) G4 与 [`release-v0.2.4.md`](release-v0.2.4.md) §6 |
| 升级后 `version` 仍显示 `0.1.x` 或容器行为像旧版本 | `gamelink-server:local` 未按新上下文重建或复用了旧镜像：`cd deploy && docker compose build --pull --no-cache` 后 `docker run --rm gamelink-server:local version`（应为 `gamelink-server 0.2.4 (protocol v2)`），再 `docker compose up -d --force-recreate` |
| 所有客户端看起来来自同一个 IP、限速互相拖累 | 不是 host 网络，或用了 `ports:` 发布经 docker-proxy；改用 `network_mode: host` 并移除 `ports`（见 [security.md](security.md) 第 6 节） |
| UFW 显示拒绝但端口仍可从外网访问 | 使用了 `ports:` 发布端口，绕过 UFW；移除发布端口，改 host 网络 + UFW 显式放行 |
| 重启后成员/网络/角色/禁止记录丢失，或纯内存重启后旧状态不存在 | `state_file` 未启用（`--no-state`/`state_file` 为空）或卷不是持久化路径；确认配置中 `state_file` 指向挂载卷内（默认 `data/state.json` → 宿主 `deploy/data/data/state.json`）且容器用户可写。注意 `init` 不写状态文件，需至少一次状态变更（如创建网络/首次启动后）才生成；纯内存模式重启会丢全部网络/成员/邀请/封禁（被拉黑指纹可重新加入），生产必须启用持久化 |
| 启动失败，日志提示 `unsupported state version` / `parse state file` / `invalid character` / `version` 相关错误 | v0.2.4 明确拒绝 v1 或损坏的状态/配置且不覆盖旧文件。先备份并保留现场：若卷里是旧版升上来的 v1 数据，按第 10.4 节把旧配置/证书/v1 状态移出后全新 `init` 与空状态启动；若本应是 v2 备份却损坏，从可信的同版本 v2 备份恢复 `data/state.json`（并核对 `server.json` 为 `version: 2`）；确认要丢弃全部状态时才可移走该文件后重启（重建全新空状态，旧网络/成员/邀请/封禁全部失效） |
| `init --force` / `init --rotate-host-key`（或运行期状态落盘）报错 `cannot preserve owner ... operation not permitted` | 覆盖写无法保留原文件属主/属组（出问题的文件未被替换）：先 `sudo chown -R 65532:65532 deploy/data` 并确认权限，再重试；首次 `init` 请始终用 `--user 65532:65532`（或 compose run），避免产生 root 属主的文件 |
| 升级后客户端报证书指纹不匹配 / 旧邀请码连不上 | 从 v0.1.x 升级到 v0.2.4 必须全新 `init`，生成的是**新证书/新指纹**，旧 `GLI1` 邀请码与旧固定指纹全部作废：按第 10.4 节让房主客户端重新固定新指纹、创建网络并生成新的 `GLI2` 码，成员清空旧数据后导入新码。若在 v0.2.x 小版本升级中出现指纹变化，通常是证书被误覆盖/丢失（恢复原证书备份）或误用了 `init --force`（按第 10.1 节重新分发新码） |
| 客户端报 `UNAUTHORIZED` / 房主无法认证 | 建房密钥与控制端 `host_public_key` 不匹配：确认使用 v0.2.4 `init` 输出的新密钥（旧 v0.1.x 密钥派生规则不同，不能用）；轮换后需重启服务端；若在轮换前启动的旧进程仍持旧公钥，重启即可 |
| 客户端加入报 `INVITE_VERSION_UNSUPPORTED` / `INVITE_INVALID` | 客户端使用的是旧 `GLI1` 码或已被替换/撤销/失效的码；v0.2.4 只接受新 `GLI2` 码。由当前邀请者重新生成并分发。另请确认客户端也是 v0.2.4（CLI 2.0.4） |
| 容器里没有 shell，无法排查 | 预期行为（distroless）；用 `logs`、`inspect`、`exec ... healthcheck`、宿主 `ss`/卷文件排障 |

更多问题见 [faq.md](faq.md)；加固与泄露处置见 [security.md](security.md)。
