# 用 systemd 在 Linux 主机上部署 Game Link 服务端

> 本文把 `gamelink-server` 安装为受加固的 systemd 服务。所有地址、路径、指纹、密钥均为占位符。
> 部署完成后请继续阅读 [security.md](security.md) 第 5 节的加固清单；Docker 部署见 [deploy-docker.md](deploy-docker.md)。
>
> **模板状态（如实说明）**：本文适用于 **Game Link v0.2.4（服务端 `0.2.4`，协议 `gamelink/2`，配置与状态 `version: 2`）**。**v0.2.4 是 v0.2.3 的测试可靠性补丁**：协议、systemd 单元加固项、服务端数据面逻辑与端口方案均未变，仅服务端版本元数据升到 `0.2.4`；systemd 仍默认 `443/udp`，`server/` 产品代码零改动。**唯一缺陷修复 LN-R023-01 在 `tests/`**（按顶层测试作用域隔离的 TCP/UDP 端口分配器：真实 bind 探测、非临时范围 `20000–29999`、不长期占位、耗尽明确报错；取代旧 `freeTCPPort` 连续 bind-close 的端口复用；新增 7 个 `TestPortAllocator*` 回归；独立 QA 同步强化数据面同步屏障与严格 `ok` 判定），**不在服务端二进制内，也不改变产品行为**。**v0.2.3 的客户端运行时修复 LN-R022-01**（所有者侧重连后等待首个网络视图登记再处理提前到达的 UDP 数据报/入站 TCP 流）位于 `client/relay_session.go`，已由 v0.2.3 外部独立 Linux 真实 `-race` 关闭，v0.2.4 原样继承；v0.2.2 的 LN-R021-01（测试同步）及 v0.2.1 的 LN-001（`GLFILE2` 测试/文档同步）、LN-002（客户端邀请列表初始同步，自 client/CLI 2.0.1 起）、LN-003（QA04 测试夹具屏障）在 v0.2.3 外部复测均 PASS，全部包含在本版中。替换 v0.2.4 服务端后请同时把客户端升级到 `2.0.4` / CLI `2.0.4` / 桌面 `0.2.4`。`deploy/gamelink-server.service` 是经过静态断言与独立 QA 静态审查的加固单元模板，编写与开发环境为 Windows；**原生/systemd 路径仍默认 `443/udp`、由 systemd 的 `CAP_NET_BIND_SERVICE` ambient capability 绑定**（`deploy/server.example.json` 为 v2 systemd 路径占位示例：`/etc/gamelink/server.json`、`/etc/gamelink/certs/*.pem`、`/var/lib/gamelink/state.json`）。**验证状态**：v0.2.3 外部 Linux 复测已在真实 systemd 主机上完成 **C1–C4 全部 PASS**（0.2.3 二进制、`init --listen 0.0.0.0:443`、权限收尾、`active`、`healthcheck`、仅 UDP 443、非 root `gamelink` + 仅 `CAP_NET_BIND_SERVICE` + `ProtectSystem=strict`、CLI 2.0.3 冒烟/LN-002/`systemctl restart` 持久化，以及 **C-upgrade v0.2.0→v0.2.3 仅替换二进制保数据升级 PASS**）；QA10 静态审查在本机 PASS（`version_metadata_v024`），但仓库开发机无 systemd 环境，**v0.2.4 自身的 0.2.4 实机冒烟尚未执行**，请按 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md) 阶段 C 复测（C-upgrade v0.2.4 为可选，v0.2.3 已 PASS）。首次部署请按本文步骤逐项执行，并用 `systemctl status`、`journalctl`、`healthcheck`、`ss -lunp` 与外部 UDP 可达性验证结果。**`external_port` 建议**：为已映射隧道选择外部端口时避开 OS 临时端口范围（见下文第 10.3 节提示与 [`release-v0.2.4.md`](release-v0.2.4.md) §6、[`faq.md`](faq.md) G4）。
>
> **v0.2.x（当前 v0.2.4）与 v0.1.x 不兼容；v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 兼容**：v0.2.x 会明确拒绝 `version: 1` 的 `server.json` 与 v1 `state_file`（不迁移、不覆盖旧文件），旧建房密钥/证书/`GLI1` 邀请码/成员与封禁记录均不沿用（该边界自 v0.2.0 起，v0.2.1、v0.2.2、v0.2.3 与 v0.2.4 未改）。从 v0.1.x 升级必须**备份并归档旧数据 → 全新 `init` → 空状态启动 → 重新固定新指纹、重建网络与分发 `GLI2` 邀请码**；从 v0.2.0、v0.2.1、v0.2.2 或 v0.2.3 升级则按第 10.3 节仅替换二进制并保留 v2 配置/证书/`state.json`（v0.2.4 服务端与 v0.2.3 相同、仅版本号变化；v0.2.3 的 LN-R022-01 修复在客户端并已由外部 `-race` 关闭，v0.2.4 客户端/CLI/桌面升到 `2.0.4`/`2.0.4`/`0.2.4` 沿用；**v0.2.3 外部 Linux 实测已完成 C1–C4，含 C-upgrade v0.2.0→v0.2.3 保数据升级 PASS**）。详见第 10.3/10.4 节与 [`release-v0.2.4.md`](release-v0.2.4.md)。历史 v0.2.3 说明见 [`release-v0.2.3.md`](release-v0.2.3.md)、v0.2.2 见 [`release-v0.2.2.md`](release-v0.2.2.md)、v0.2.1 见 [`release-v0.2.1.md`](release-v0.2.1.md)；v0.1.1 的历史迁移说明见归档的 [`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)。

## 1. 前提

- 一台有公网 IP 的 Linux 主机（x86-64 或 arm64），带 systemd；UDP 端口默认 **443**（不需要 TCP、域名或公网 CA 证书）。
- 一个可登录并执行 `sudo` 的管理员账户；对公网只开放 SSH 与 Game Link 的 UDP 端口。
- `gamelink-server` 二进制（从源码构建或使用发布产物），版本与本仓库一致。
- 服务器时间同步正常（`timedatectl` 显示 NTP 已同步）；邀请码有效期、时间戳依赖服务端时钟。

下文路径约定（与仓库 `deploy/gamelink-server.service`、`deploy/server.example.json` 一致）：

| 项目 | 路径 / 值 |
|---|---|
| 可执行文件 | `/usr/local/bin/gamelink-server` |
| 运行用户 / 组 | `gamelink` / `gamelink`（系统用户，无登录 shell） |
| 配置文件 | `/etc/gamelink/server.json`（`init` 生成） |
| 服务端证书 | `/etc/gamelink/certs/server.crt.pem`（`init` 生成） |
| 服务端私钥 | `/etc/gamelink/certs/server.key.pem`（`init` 生成，敏感） |
| 状态文件 | `/var/lib/gamelink/state.json`（`state_file`，运行期写入） |
| systemd 单元 | `/etc/systemd/system/gamelink-server.service`（来自 `deploy/gamelink-server.service`） |

> 配置里的 `cert_file`/`key_file`/`state_file` 若为相对路径，相对于服务端进程的当前工作目录解析。systemd 安装一律在 `init` 时写**绝对路径**，避免歧义。

## 2. 获取并安装二进制

从源码构建（在仓库根目录，Go 1.27.5；v0.2.4 版本默认值即 `0.2.4`，也可显式注入）：

```bash
go build -trimpath -ldflags "-s -w -X main.version=0.2.4" -o bin/gamelink-server ./cmd/gamelink-server
```

在 Windows 上交叉编译 Linux 二进制（用仓库脚本调用 Go）：

```powershell
$env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.2.4" -o .tools/bin/gamelink-server-linux-amd64 ./cmd/gamelink-server
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
```

把二进制复制到服务器并安装（下例中 `bin/gamelink-server` 是上传后的本地文件名）：

```bash
sudo install -m 0755 bin/gamelink-server /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version      # 期望：gamelink-server 0.2.4 (protocol v2)
/usr/local/bin/gamelink-server help         # 查看全部子命令与旗标
```

发布页若提供校验值，请核对下载/上传后的 SHA-256 再安装；从源码构建请使用同一 v0.2.4 源码归档（以随附 `SHA256SUMS` 校验）。Linux 上交叉/本机构建与多轮 `-race` 测试由 [server-retest-v0.2.4.md](server-retest-v0.2.4.md) 覆盖。

## 3. 创建专用用户与目录

```bash
sudo useradd --system --home-dir /var/lib/gamelink --shell /usr/sbin/nologin gamelink
sudo install -d -o gamelink -g gamelink -m 0700 /var/lib/gamelink
sudo install -d -o root -g gamelink -m 0750 /etc/gamelink /etc/gamelink/certs
```

说明（与 `deploy/gamelink-server.service` 头部注释一致）：`/etc/gamelink` 放配置与证书/私钥，归 `root:gamelink`，服务用户只读；`/var/lib/gamelink` 是唯一需要在运行期可写的目录（`StateDirectory` 与 `state_file`）。部分发行版没有 `useradd --system --home-dir ...` 的默认组行为时，可先 `sudo groupadd --system gamelink` 再 `sudo useradd --system --gid gamelink --home-dir /var/lib/gamelink --shell /usr/sbin/nologin gamelink`。

## 4. 初始化：生成建房密钥、证书与配置

`/etc/gamelink` 默认不对 `gamelink` 可写，因此以 **root 执行一次** `init`（它生成建房密钥、派生房主公钥、自签 Ed25519 证书并写出配置；随后按下方命令把文件权限收紧给服务用户）：

```bash
sudo /usr/local/bin/gamelink-server init \
  --config /etc/gamelink/server.json \
  --cert /etc/gamelink/certs/server.crt.pem \
  --key /etc/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json \
  --listen 0.0.0.0:443 \
  --server-name "Game Link Relay"
```

> 替代方式：若你更愿意以最小权限执行 `init`，可预先 `sudo chown -R gamelink:gamelink /etc/gamelink`，再执行 `sudo -u gamelink -- /usr/local/bin/gamelink-server init ...`（同样的旗标）；此后 `/etc/gamelink` 归 `gamelink` 所有。两种方式都可行，本文其余部分按上面的 root 方式继续。

`init` 的行为（与 v0.2.4 实现一致）：

- **stdout**：证书指纹（64 位小写 hex）、`host_key_id`（展示用）与**建房密钥** `glhost_...`（**明文只在这里输出一次**）。stderr 是进度日志。这是 v0.2.4 新生成的密钥与证书（旧 v0.1.x 的密钥/证书不沿用，新指纹不同于旧指纹）。
- **不把建房密钥写入任何文件**：配置（`"version": 2`）里只有由 v2 域分离派生出的房主公钥 `host_public_key`。
- 生成文件的默认权限：配置 `0644`、证书 `0644`、私钥 `0600`；自动创建 `certs/` 目录；不写入状态文件（`state_file` v2 在运行期首次状态变更时才以 `0600` 原子创建，首次启动尚无网络时可能还看不到它；父目录自动创建）。**新建文件的属主/属组为执行者**：以 root 执行时文件归 root，因此首次 `init` 后需要下方「权限收尾」，让服务用户能读私钥/配置（也可以直接以 `gamelink` 用户执行 `init`，见上）。
- 目标文件任一已存在时默认报错退出、不覆盖；确实要重新初始化时加 `--force`（全量重建配置/证书/私钥，**不会触碰 `state_file`**；若 `state_file` 仍是 v1 或损坏文件，v0.2.4 启动时会拒绝加载且不覆盖它，需按第 10 节备份并移走），或只轮换房主公钥用 `--rotate-host-key`（仅接受合法 v2 配置；见第 10 节，后果重大）。
- `--no-state` 可关闭持久化（纯内存模式）；v0.2.4 生产**必须**保留 `state_file`（v2），否则重启丢失全部网络、角色、邀请与封禁。
- 其他旗标：`--listen`（默认 `0.0.0.0:443`）、`--server-name`（默认 `Game Link Relay`）；各路径旗标的默认值是当前目录下的 `server.json`、`certs/server.crt.pem`、`certs/server.key.pem`、`data/state.json`。

**立刻做两件事：**

1. 把 stdout 中的 `glhost_...` 建房密钥离线保存到密码管理器或纸质备份，然后清理不该保留的终端记录/临时文件。不要把它写进仓库、聊天群、工单或云笔记。丢失后无法从服务器找回，只能轮换（第 10 节）。
2. 记下 stdout 中的**证书指纹**；房主客户端首次连接时要与你核对它一致（TOFU）。

**权限收尾（首次 `init` 后做一次；或直接以 `gamelink` 用户执行 `init`）**：私钥交给服务用户且仅其可读（`0600`）；配置归 `root:gamelink`、`0640`（分组只读为可选加固；配置为 `0644` 时服务用户也可读）；证书公开可读。之后以 root 再执行 `--force` / `--rotate-host-key` 时，覆盖写已有文件采用 **fail-closed 的属主保留**：能保留则属主/属组/权限位原样保留，**无需再次手工 `chown`**；保留失败则命令报错退出、不替换原文件：

- **覆盖已有普通文件（Unix）**：写入临时文件 → `fchown` 为原文件属主/属组 → `chmod` 到最终权限位（配置文件保留原权限位；`--force` 的证书 `0644`、私钥 `0600`）→ 原子替换。可保留的情形：以 root 执行；或执行者就是原文件属主且能把属组设为原属组（或属组本就相同）。成功则 `root:gamelink 0640` 配置仍为 `root:gamelink 0640`，`gamelink:gamelink` 私钥/证书仍归 `gamelink`。
- **无法保留属主时**（例如以既非 root 又非原文件属主的身份执行，或原文件属主/属组本身不正确导致执行者无权设为该属主）：`init` **报错退出（退出码 1），临时文件被清理，原文件逐字节不变**。错误形如 `cannot preserve owner <uid>:<gid> of "<path>" on replacement file: operation not permitted (run as root or as the file owner, or fix ownership first; original file left unchanged)`。先 `chown` 修正属主/属组，再以 root 或文件属主身份重试。`--rotate-host-key` 的错误前缀为 `init: rotate-host-key: update config:`；`--force` 为 `init: write cert/key/config:`。注意 `--force` 逐文件原子：若在配置步失败，配置保持原样，但按顺序排在它之前处理的证书/私钥可能已被替换。
- **新建文件**（首次 `init` 或目标不存在）：不做 `chown`，属主/属组为执行者。**Windows**：不保留 POSIX 属主/属组（`preserveOwner` 为空操作），权限位仅只读位语义。
- **属主保留只保证与原文件一致，不会把原本错误的属主改正**：若首次 `init` 后从未收尾（例如配置仍是 `root:root`），root 再执行轮换/`--force` 会保留该错误属主而不报错，服务用户仍可能读不到。因此首次 `init` 后的下面一次性收尾不能省略（或直接以 `gamelink` 用户初始化）：

```bash
sudo chown gamelink:gamelink /etc/gamelink/certs/server.key.pem
sudo chmod 0600 /etc/gamelink/certs/server.key.pem
sudo chown root:gamelink /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem
sudo chmod 0640 /etc/gamelink/server.json
sudo ls -l /etc/gamelink /etc/gamelink/certs
```

## 5. 安装并启动 systemd 单元

仓库的 `deploy/gamelink-server.service` 已按非 root、只读系统目录、仅状态目录可写设计，关键加固项包括：

- `Type=exec`、`User=gamelink`、`Group=gamelink`、`ExecStart=/usr/local/bin/gamelink-server run --config /etc/gamelink/server.json`、`Restart=on-failure`、`RestartSec=3`、`TimeoutStopSec=15`、`KillSignal=SIGTERM`；
- `AmbientCapabilities=CAP_NET_BIND_SERVICE`、`CapabilityBoundingSet=CAP_NET_BIND_SERVICE`（非 root 绑定 443/udp 所必需；若改用高位端口如 8443，可去掉这两项，单元内有对应注释）；
- `NoNewPrivileges=true`、`UMask=0077`、`LimitNOFILE=65536`；
- `StateDirectory=gamelink`、`StateDirectoryMode=0700`、`ReadWritePaths=/var/lib/gamelink`（仅状态目录可写，对应 `/var/lib/gamelink`）；
- `ProtectSystem=strict`、`ProtectHome=true`、`PrivateTmp=true`、`PrivateDevices=true`、`ProtectKernelTunables=true`、`ProtectKernelModules=true`、`ProtectControlGroups=true`；
- `RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK`、`RestrictNamespaces=true`、`RestrictRealtime=true`、`RestrictSUIDSGID=true`、`LockPersonality=true`、`MemoryDenyWriteExecute=true`。

以仓库中的实际单元文件为准：

```bash
sudo install -m 0644 deploy/gamelink-server.service /etc/systemd/system/gamelink-server.service
sudo systemctl daemon-reload
sudo systemctl enable --now gamelink-server
systemctl status gamelink-server --no-pager
```

> **关于绑定 443 端口**：服务以非 root 的 `gamelink` 用户运行。单元通过 `AmbientCapabilities=CAP_NET_BIND_SERVICE` 与 `CapabilityBoundingSet=CAP_NET_BIND_SERVICE` 只授予绑定低端口这一项能力（`NoNewPrivileges=true` 下 ambient 能力仍生效）。若你想去掉该能力，可改用 `--listen 0.0.0.0:8443` 监听高位端口并做端口重定向（会改变网络路径，需同步防火墙/客户端），或设置 `net.ipv4.ip_unprivileged_port_start`（影响整机，不推荐仅为服务改动）。若服务启动报 `permission denied`/`bind: permission denied`，先检查单元里的这两项与 `listen` 端口。
>
> **与 Docker 默认值的区别（v0.2.1、v0.2.2、v0.2.3 与 v0.2.4 均保持不变）**：Docker 的 `cap_add` 在非 root 容器 + host 网络下无法让进程绑定 443（v0.1.0 Linux 实机 D1），所以 Docker 模板默认使用 `8443/udp`、不保留任何 capability；**原生/systemd 是另一条路径，默认仍为 443/udp，v0.2.1、v0.2.2、v0.2.3 与 v0.2.4 均未改端口方案**。不要因为 Docker 的默认值而把本单元改成 8443；反之也不要因为本单元能用 443 就在 Docker compose 里加回 `cap_add`。两条路径的磁盘布局不同（本文 `/etc/gamelink` + `/var/lib/gamelink/state.json`；Docker 卷内 `server.json`、`certs/`、`data/state.json`），备份/升级/防火墙/客户端地址按各自文档处理：Docker 见 [`deploy-docker.md`](deploy-docker.md)，本文适用于原生/systemd。

检查运行状态与健康检查（`healthcheck` 用配置里的证书指纹固定 TLS 连接本机 QUIC，`HELLO`+`PING` 成功退出 0）：

```bash
sudo systemctl is-active gamelink-server
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json
echo "exit=$?"                       # 期望 0
sudo journalctl -u gamelink-server -n 50 --no-pager
sudo ss -lunp | grep -F ':443'       # 只应看到 gamelink-server 的 UDP 监听；确认无 TCP 监听
```

`healthcheck` 可用 `--addr` 指定目标地址（默认由配置的 `listen` 推导出的回环地址加同一端口），`--timeout` 设置超时（默认 5 秒）；失败时退出码非 0。

## 6. 防火墙与云安全组

只需放行一个 **UDP** 端口（默认 443）以及受限来源的管理用 SSH。以 UFW 为例：

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp comment 'SSH (建议限制来源)'
sudo ufw allow 443/udp comment 'Game Link relay (QUIC)'
sudo ufw enable
sudo ufw status verbose
```

同时检查云服务商的安全组/网络 ACL（入站仅 UDP 443 + 管理 SSH；IPv6 若启用也需核对）。**不要**放行 TCP 443 或任何管理/调试端口（Game Link 不提供）；若改了 `--listen` 端口，防火墙同步修改。

从**另一台位于外网的机器**验证 UDP 端口可达、其他端口不可达；不要只在服务器本机测试。

## 7. 配置调整

编辑 `/etc/gamelink/server.json`（`version: 2`；建议保持 `root:gamelink`、`0640`；若归 `gamelink` 所有则用 `0600`）。完整字段与默认值见 [`protocol.md`](protocol.md) 第 11 节；`deploy/server.example.json` 是 **v0.2 systemd 布局**的字段与路径**占位示例**——其中 `_comment` 字段会被配置加载器忽略，`host_public_key` 占位符故意非法，**不能直接拿来运行**，真实配置请用 `init` 生成。最常用的字段有：

| 字段 | 默认 | 说明 |
|---|---|---|
| `version` | `2`（`init` 写入；示例亦为 2） | 必须为 2；`version: 1` 的 v0.1.x 配置被明确拒绝，不迁移 |
| `listen` | `0.0.0.0:443` | QUIC/UDP 监听地址；改端口需同步防火墙与云安全组 |
| `server_name` | `Game Link Relay` | 展示名（写入 `SERVER_HELLO.server_name`） |
| `max_connections` | `256` | 全局并发连接（1..10000），超出以 `SERVER_BUSY`/`ConnErrServerBusy` 拒绝 |
| `limits.*` | 见下表与协议 11.2 | 网络/隧道/成员/中继流/UDP flow/UDP 路由/控制帧/数据报/空闲超时，均在协议硬上限内；越界被拒绝 |
| `rate_limits.*` | 见下表与协议 11.3 | 单 IP 连接与认证/加入限速、单连接/每网络速率；全部须为正数。v2 字段为 `datagrams_per_second_per_network`、`relay_bytes_per_second_per_network`（v1 旧字段名不再接受） |
| `state_file` | `data/state.json`（绝对路径按 `init` 旗标；部署模板为 `/var/lib/gamelink/state.json`） | **v2 持久化状态**：保存网络/成员角色与资料/隧道参数与锁/配额/保留标记/邀请记录/封禁指纹/宿主资料（`online` 不持久化；不含明文密钥/负载/原始指纹分量）。置空 = 纯内存模式（重启**丢失全部网络/成员/邀请/封禁**；不推荐生产）。启动遇到 `version: 1` 或损坏文件会明确报错并**拒绝启动、不覆盖旧文件**。运行期每次状态变更在回成功响应前以 `0600` 原子写入：首次保存属主为执行者、`0600`，后续保存保留属主/属组与 `0600`；若无法保留则本次落盘失败（记录错误日志，不替换旧状态文件；服务以 `gamelink` 运行时通常不会发生） |
| `log_level` | `info` | `debug`/`info`/`warn`/`error`；默认保持 `info`，不要长期开 `debug` |

常用 `limits` 默认值（括号为硬上限/范围；完整见 [protocol.md](protocol.md) 第 11 节与 `deploy/server.example.json`）：`max_networks=16`（64）、`max_tunnels_per_network=32`（128）、`max_members_per_network=32`（256）、`max_relay_streams_per_conn=128`（1024）、`max_relay_streams_per_owner=1024`（4096）、`max_udp_flows_per_conn=64`（1024）、`max_udp_routes_per_owner=2048`（8192）、`max_control_payload=131072`（范围 65536..1048576，硬上限 1 MiB）、`max_datagram_size=1200`（576..1200）、`udp_flow_idle_seconds=60`（5..600）。玩家自有隧道配额 2、每网络邀请历史 128、昵称 16 列/128 字节、名称 96 字节为协议常量，不在 `limits` 内。

常用 `rate_limits` 默认值：`max_connections_per_ip=32`、`connection_attempts_per_second_per_ip=20`、`auth_failures_per_minute_per_ip=10`、`join_attempts_per_minute_per_ip=20`、`control_requests_per_second_per_conn=50`、`relay_opens_per_second_per_conn=50`、`datagrams_per_second_per_conn=1000`、`datagrams_per_second_per_network=5000`、`relay_bytes_per_second_per_network=33554432`（32 MiB/s，TCP+UDP 合计）。

修改后：

```bash
sudo systemctl restart gamelink-server
sudo systemctl status gamelink-server --no-pager
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json
```

`run` 也支持 `--listen` 与 `--log-level` 临时覆盖配置；systemd 单元使用 `--config`，如需临时覆盖请用 `systemctl edit gamelink-server` 增加 drop-in，而不是直接改仓库里的单元文件。

## 8. 日志、监控与停机

```bash
sudo journalctl -u gamelink-server -f                 # 跟随日志（stderr 文本）
sudo journalctl -u gamelink-server --since today --no-pager
sudo systemctl stop gamelink-server                   # 发送 SIGTERM：优雅停机
```

- 日志级别、内容遵循协议：只含时间、连接/网络/隧道计数、错误码等，不含建房密钥、邀请码、邀请密钥/哈希、签名、设备种子、设备指纹原始分量或中继负载。若你发现日志里出现上述内容，请保留脱敏证据并按 `SECURITY.md` 私密报告。
- 启动日志会包含监听地址、`host_key_id` 与证书指纹（均为非敏感公开值）；这些可以出现在日志中，证书私钥、建房密钥与邀请密钥则绝不允许出现。
- `SIGTERM`/`SIGINT` 或 `systemctl stop` 会触发优雅停机：停止接受新连接/流，向已认证会话发送「服务端停机，请稍后重连」事件后关闭，落盘 `state_file` 再以退出码 0 退出；再次收到信号则强制退出。
- 限制日志访问（`journalctl` 权限、日志轮转），防止磁盘被填满。

## 9. 备份、恢复与迁移

**需要备份的内容**（全部为敏感治理元数据，请加密保存并限制访问）：

- `/etc/gamelink/server.json`（`version: 2`）、`/etc/gamelink/certs/server.crt.pem`、`/etc/gamelink/certs/server.key.pem`
- `/var/lib/gamelink/state.json`（`state_file` v2；保存全部网络/成员角色/隧道参数与锁/配额/保留标记/邀请记录哈希/封禁指纹；启用持久化时务必定期备份）
- **建房密钥单独离线备份**，不要和服务端备份放在一起

```bash
# 示例：先优雅停机保证状态一致，再打包备份（请替换 <BACKUP_DIR>）
sudo systemctl stop gamelink-server
sudo tar -C / -czf /tmp/gamelink-config-backup.tar.gz etc/gamelink
sudo tar -C / -czf /tmp/gamelink-state-backup.tar.gz var/lib/gamelink
sudo mv /tmp/gamelink-*-backup.tar.gz <BACKUP_DIR>/
sudo systemctl start gamelink-server
```

备份文件含服务端私钥、成员设备名/昵称、设备指纹哈希、邀请哈希与封禁记录，请 `chmod 0600` 并加密（如 `age`/`gpg`）后存放到可信位置；不要提交到仓库或同步到公共云盘。不要依赖“重建后重新加好友”代替备份：纯内存模式或丢失 `state_file` 会丢失全部网络与封禁。

**恢复 / 迁移到新机**（保留原证书则指纹不变）：

1. 在新机按第 2–3 节安装二进制、创建 `gamelink` 用户与目录。
2. 只还原**同一版本线（v0.2.x）**的备份到相同路径并恢复权限：`/etc/gamelink` 与 `/etc/gamelink/certs` 为 `root:gamelink`、`0750`；私钥 `gamelink:gamelink`、`0600`；配置 `root:gamelink`、`0640`（`version: 2`）；证书 `0644`。把 v2 `state.json` 还原到 `/var/lib/gamelink/state.json`，属主 `gamelink:gamelink`、权限 `0600`（目录 `0700`）。**v1 的 `/etc/gamelink/server.json` 或 v1 `state.json` 备份不能还原给 v0.2.4 使用**（服务端会拒绝启动）；v0.1.x 备份只配合旧版二进制回滚。
3. 安装单元并启动；核对 `healthcheck`、`journalctl`、`ss -lunp`；从外网确认 UDP 端口可达。
4. 因沿用同一 v0.2.4 证书，旧客户端固定指纹仍然匹配；确认 `init` 记录的指纹与当前服务端一致（不一致说明证书被换过，成员必须导入含新指纹的新 `GLI2` 邀请码）。
5. `state_file` v2 恢复后各网络的全部成员记录/角色/隧道/邀请/封禁回到备份时刻（在线状态归零）：房主重连 `NETWORK_OPEN` 后按快照对账自有隧道，成员自动 `MEMBER_RESUME` 恢复；房主离线时成员自有隧道仍可用。若换了公网地址，请参见 [faq.md](faq.md) D5。

## 10. 轮换、重新初始化与应急

> 行动前先读 [security.md](security.md) 第 4 节。**轮换会改变靠什么登录房主/邀请码是否有效，顺序错了会让成员无法连接。**

### 10.1 重新生成建房密钥与证书（完整轮换，推荐用于密钥泄露或服务器失守）

`init --force` 会在同一路径重新生成并覆盖 `--config`、`--cert`、`--key` 三个文件（**新的 v0.2 建房密钥、新自签证书/私钥、`"version": 2` 新配置**；原配置里自定义的 `limits`/`rate_limits` 会重置为本次生成的值）。证书指纹与 `host_key_id` 随之改变，所有旧 `GLI2` 邀请码（内嵌旧指纹）和旧房主档案里的指纹立即失效。**`--force` 不会触碰 `state_file`**，是否保留由你决定：若 `/var/lib/gamelink/state.json` 仍是 v1（例如从 v0.1.x 升上来未清理），v0.2.4 会拒绝启动且不覆盖它，必须先备份并移走；若保留的是可信 v2 状态，网络/角色/成员/邀请哈希/封禁会延续，但新证书使旧邀请全部失效、旧成员记录仍占名额，成员必须清旧档案后用含新指纹的码重新加入（必要时删除网络重建）：

```bash
sudo systemctl stop gamelink-server
# 先做第 9 节的备份，确认备份可用
# 若首次 init 后尚未做过第 4 节的一次性权限收尾，请先做（属主/属组正确后 --force 才能保留它们）：
sudo chown gamelink:gamelink /etc/gamelink/certs/server.key.pem && sudo chmod 0600 /etc/gamelink/certs/server.key.pem
sudo chown root:gamelink /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem && sudo chmod 0640 /etc/gamelink/server.json
sudo /usr/local/bin/gamelink-server init --force \
  --config /etc/gamelink/server.json \
  --cert /etc/gamelink/certs/server.crt.pem \
  --key /etc/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json \
  --listen 0.0.0.0:443 --server-name "Game Link Relay"
# 属主/属组已正确且以 root 执行时：上述三文件的属主/属组与权限位（配置原权限位、证书 0644、私钥 0600）均保留，无需再 chown。
# 若报错 cannot preserve owner：命令退出码 1、未替换出问题的文件；先修正属主/属组后再重试。
```

1. 保存新输出的建房密钥与新指纹；旧建房密钥立即作废。`--force` 会把 `limits`/`rate_limits` 等自定义项重置为默认生成值，之前的配置调整需要重新应用。
2. 若怀疑服务器/状态已被污染，或 `/var/lib/gamelink/state.json` 是 v1/损坏文件：先完成第 9 节备份，再**移走**（不要原地改写）该文件，以全新空状态启动。只有确认是可信的 **v2** 状态时才保留它：网络/角色/邀请哈希/封禁会延续，但新证书指纹使所有旧 `GLI2` 邀请码失效，成员必须清掉旧网络档案后用含新指纹的新邀请码重新加入；旧成员记录仍占名额，必要时删除网络后重建。
3. `sudo systemctl start gamelink-server`，核对健康检查与日志。
4. 房主客户端重新填写服务器地址与**新建房密钥**，核对并固定**新指纹**；为各网络重新生成邀请码（`invite new` / 界面「更换/生成邀请码」）。成员删除旧网络档案，导入含新地址/新指纹的新邀请码。
5. 通知所有成员旧邀请码作废；如果怀疑房主电脑也被入侵，按 [security.md](security.md) 第 5.5 节处理。

### 10.2 仅怀疑建房密钥泄露（保留证书与指纹）：`init --rotate-host-key`

若你确认服务器与证书私钥未失守，只想让旧建房密钥失效，使用**只轮换房主公钥**模式：

```bash
sudo systemctl stop gamelink-server
sudo /usr/local/bin/gamelink-server init --rotate-host-key --config /etc/gamelink/server.json
# 配置已按第 4 节设置属主/权限（如 root:gamelink 0640）且以 root 执行时：属主/属组/权限位原样保留，无需再 chown。
sudo systemctl start gamelink-server
```

- 读取已有且合法的 **v2** `--config`，生成新的 v2 建房密钥、派生新公钥并原子写回 `host_public_key`，**保留其余配置字段**；**不改动证书、私钥与 `state_file`**，证书指纹不变。该模式只需指定 `--config`；与 `--force` 及任何其他显式旗标互斥，同时指定会报用法错误（退出码 2）。若配置仍是 v1，加载会被拒绝（不迁移），请按第 10.4 节全新初始化。
- `--rotate-host-key` 只改动配置这一个文件（证书、私钥、`state_file` 字节不变），保留原配置权限位；以 root 执行（或执行者即文件属主且可保留原属组）时属主/属组一并保留，所以已做过第 4 节收尾的 `root:gamelink 0640` 配置轮换后保持不变，无需再次 `chown`。
- 若无法保留属主，`init --rotate-host-key` 报错退出（退出码 1，前缀 `init: rotate-host-key: update config:`），原配置文件逐字节不变；先 `chown` 修正属主/属组，或以 root/文件属主身份重试。`--force` 同理（证书 `0644`、私钥 `0600`、配置保留原权限位，属主/属组在可保留时保持原样）；它以单文件为单位原子替换，若在配置步失败，证书/私钥可能已被新内容替换。
- **原属主/权限本身错误时不会自动修正**：例如首次 `init` 后没做收尾、配置仍是 `root:root`，root 再执行轮换/`--force` 会顺利保留这个错误属主；若权限还是 `0640`，`gamelink` 仍不可读。请先按第 4 节完成一次性收尾（或直接以 `gamelink` 用户初始化）。
- stdout 只在此次输出**新**建房密钥 `glhost_...` 与 `host_key_id`；立即离线保存新密钥，旧建房密钥随即失效。
- 重启服务后新公钥生效：旧建房密钥无法再通过 `HOST_AUTH`；v2 `state_file` 中的网络、角色、成员记录、隧道与锁/配额/保留标记、邀请哈希与封禁指纹全部保留，证书指纹未变，成员无需更换邀请码。房主客户端把建房密钥更新为新值即可（若 v2 状态缺失/损坏则服务端拒绝启动，先按第 9 节恢复或按第 10.4 节重建）。
- 若服务在轮换前未停止，配置在磁盘上已更新但进程内仍是旧公钥，务必在轮换后重启（上面的顺序已包含停机）。

### 10.3 升级（0.2.x 小版本内）

v0.2.x 的小版本/补丁升级可以原地替换二进制并保留 v2 数据。**v0.2.4 就是这种补丁升级**（从 v0.2.0、v0.2.1、v0.2.2 或 v0.2.3 升级）：协议仍 `gamelink/2`，服务端二进制内产品代码与 v0.2.3 相同（`server/` 零改动），仅版本元数据更新到 `0.2.4`；不需要重新 `init`、不轮换证书/建房密钥、不重新分发仍有效的邀请码，并保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`。**v0.2.4 的改动是测试可靠性补丁 LN-R023-01**（`tests/` 端口分配器修复，非二进制内容）与版本元数据；v0.2.3 的 LN-R022-01 是客户端运行时修复（`client/relay_session.go`：所有者重连后等待首个网络视图登记再处理提前到达的 UDP 数据报/入站 TCP 流；已由 v0.2.3 外部独立 Linux 真实 `-race` 关闭，v0.2.4 `client/` 零改动、原样继承），v0.2.2 的 LN-R021-01 是测试同步修复、v0.2.1 的 LN-002 是客户端邀请列表初始同步修复；Windows 桌面/CLI/客户端核心请一并升级到 **`0.2.4` / CLI `2.0.4` / 桌面 `0.2.4`**（v0.2.3 客户端已含 UDP 重连恢复修复）；仍建议服务端与所有客户端一起升级到同一版本。**v0.2.3 外部 Linux 复测已实测 C-upgrade v0.2.0→v0.2.3 保数据升级 PASS**（真实 v0.2.0 旧二进制/旧数据、仅替换 `/usr/local/bin/gamelink-server`、配置/证书/私钥哈希不变、原网络/成员/角色/邀请历史/隧道保留、旧有效邀请码以独立指纹导入成功、state v2 无明文）；v0.2.4 服务端产品代码与数据格式相同，继承该兼容性。**v0.2.4 自身的 0.2.4 实机冒烟按 [`server-retest-v0.2.4.md`](server-retest-v0.2.4.md) 阶段 C 执行；C-upgrade v0.2.0→v0.2.4 为可选抽检（若随包附带 v0.2.0 兼容输入），已无必跑升级缺口。**

> **`external_port` 提示（LN-R023-02，低风险已知产品边界，v0.2.4 运行时未改）**：若隧道的 `external_port` 落在 OS 临时端口范围（Linux 默认 `32768–60999`、Windows 默认 `49152–65535`），Linux 上所有者重连/重启新建的 QUIC 客户端 UDP socket（wildcard `0.0.0.0:<临时端口>`）可能抢占刚释放的同一端口，与请求者回环监听 `127.77.x.y:<port>` 互斥，表现为 `bind: address already in use` 直到该 socket 关闭（Windows 探针允许共存、未复现）。建议 `external_port` 优先使用 `8443`/`443` 等固定低位端口或 `20000–29999` 等非临时范围；若已出现且请求者 `ListenErrors` 含 `address already in use`，可重启请求者客户端释放冲突 socket 或更换 `external_port`。详见 [`release-v0.2.4.md`](release-v0.2.4.md) §6、[`faq.md`](faq.md) G4 与 [`security.md`](security.md) §7 第 14 条。

```bash
sudo systemctl stop gamelink-server           # 优雅停机并落盘
sudo cp -a /usr/local/bin/gamelink-server /usr/local/bin/gamelink-server.bak
sudo install -m 0755 bin/gamelink-server /usr/local/bin/gamelink-server
sudo systemctl start gamelink-server
```

- 只替换二进制，**保留** `/etc/gamelink`（`version: 2` 配置、证书、私钥）与 `/var/lib/gamelink/state.json`（v2）；这样指纹不变、网络/角色/隧道/邀请/封禁延续（加载时在线状态归零，客户端自动重连后恢复）。
- 升级前备份；升级后核对 `/usr/local/bin/gamelink-server version` 为 `gamelink-server 0.2.x (protocol v2)`、`systemctl status`、`healthcheck`、`journalctl`、`ss -lunp`，观察客户端重连；异常时换回 `gamelink-server.bak` 并用备份状态回滚（保持版本与状态格式一致）。

### 10.4 从 v0.1.x 升级到 v0.2.4（不兼容，全新初始化）

**不要**只替换二进制后直接 `systemctl start`：v0.2.4 遇到 v1 `/etc/gamelink/server.json` 或 v1 `/var/lib/gamelink/state.json` 会明确报错并拒绝启动（且不覆盖旧文件）。v0.2.4 不提供 v1→v2 迁移；旧建房密钥、证书/指纹、`GLI1` 邀请码、成员/邀请/封禁记录均不沿用。原生/systemd 默认端口仍是 **443/udp**，防火墙规则与 systemd 单元无需改变。

1. **停止并备份**：`sudo systemctl stop gamelink-server`；按第 9 节备份 `/etc/gamelink` 与 `/var/lib/gamelink`（v1 `server.json`、证书/私钥、v1 `state.json`），确认旧建房密钥的离线备份可用。备份加密保存，只用于审计或回滚到 v0.1.x，**不能**还原给 v0.2.4。
2. **归档旧运行文件**：把旧 `/etc/gamelink/server.json`、`/etc/gamelink/certs/server.crt.pem`、`/etc/gamelink/certs/server.key.pem` 与旧 `/var/lib/gamelink/state.json` 移出运行路径（例如移到受保护的归档目录）；保留 `/etc/gamelink` 与 `/etc/gamelink/certs` 目录本身（`root:gamelink`、`0750`）与 `/var/lib/gamelink`（`gamelink:gamelink`、`0700`），并确认运行时路径已不存在旧文件（旧 `server.json` 存在会让 `init` 拒绝覆盖；旧 v1 `state.json` 存在会让 v0.2.4 拒绝启动）。
3. **安装并核对 v0.2.4 二进制**（见第 2 节）：

   ```bash
   sudo install -m 0755 bin/gamelink-server /usr/local/bin/gamelink-server
   /usr/local/bin/gamelink-server version       # 期望：gamelink-server 0.2.4 (protocol v2)
   ```

4. **全新 `init`（v2 路径，默认 443）**：

   ```bash
   sudo /usr/local/bin/gamelink-server init \
     --config /etc/gamelink/server.json \
     --cert /etc/gamelink/certs/server.crt.pem \
     --key /etc/gamelink/certs/server.key.pem \
     --state /var/lib/gamelink/state.json \
     --listen 0.0.0.0:443 \
     --server-name "Game Link Relay"
   ```

   stdout 输出**新**证书指纹、新 `host_key_id` 与**新**建房密钥（`glhost_...`，仅显示一次）；立即离线保存建房密钥并记下新指纹。生成的配置为 `"version": 2`、`host_public_key` 是新派生公钥、`listen` 为 `0.0.0.0:443`、`state_file` 为 `/var/lib/gamelink/state.json`。旧的 v0.1.x 建房密钥不能用（v2 派生规则不同），旧证书不被沿用，**新指纹必然与旧指纹不同**。
5. **权限收尾**（按第 4 节一次性执行）：`sudo chown gamelink:gamelink /etc/gamelink/certs/server.key.pem && sudo chmod 0600 ...`；`sudo chown root:gamelink /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem`；`sudo chmod 0640 /etc/gamelink/server.json`。`/var/lib/gamelink` 属主 `gamelink:gamelink`、`0700`；`state.json` 将在首次状态变更时以 `gamelink` 属主、`0600` 创建。
6. **启动并验证 v2**：`sudo systemctl start gamelink-server`（单元文件与之前相同，必要时按第 5 节重新安装/`daemon-reload`）；核对 `systemctl is-active`、`journalctl -u gamelink-server -n 50`（无版本/状态错误，监听 `0.0.0.0:443`）、`sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json` 退出 0、`sudo ss -lunp | grep -F ':443'` 只看到 `gamelink-server` 的 UDP 监听；`sudo grep -n '"version"' /etc/gamelink/server.json` 应为 `2`。`/var/lib/gamelink/state.json` 会在首次状态变更后生成（v2，0600）。防火墙/云安全组继续放行 443/udp。
7. **重建网络与分发新邀请码**：房主客户端必须是 v0.2.4 并使用**新的空数据目录**（旧 `%APPDATA%\GameLink` 数据不兼容，见 [release-v0.2.4.md](release-v0.2.4.md)）→ 重新添加服务器（`宿主地址:443` 或你的实际端口）与**新建房密钥** → 核对 `init` 输出的新指纹并 TOFU 固定 → 创建新网络/隧道 → 生成新的 `GLI2` 邀请码。成员清空旧客户端数据目录后重新导入 `GLI2` 码（先为访客）。旧 `GLI1` 码全部失效；旧成员/邀请/封禁/证书都不复存在（全新状态）。
8. **回滚**：若要回到 v0.1.x，需同时恢复旧二进制（含单元如有差异）、旧 `/etc/gamelink` 与旧 `/var/lib/gamelink/state.json` 备份、旧版客户端；v0.2.4 期间新建的网络/成员/邀请不会出现在 v0.1.x 中。历史 v0.1.1 的升级/端口说明见归档的 [release-v0.1.1-checklist.md](release-v0.1.1-checklist.md)。

### 10.5 卸载

```bash
sudo systemctl disable --now gamelink-server
sudo rm /etc/systemd/system/gamelink-server.service /usr/local/bin/gamelink-server
sudo systemctl daemon-reload
# 如需彻底清除数据（会删除证书私钥与状态）：
# sudo rm -r /etc/gamelink /var/lib/gamelink
sudo userdel gamelink
```

## 11. 排障

| 现象 | 可能原因与处理 |
|---|---|
| 服务启动即退出，日志 `bind: permission denied` | 非 root 绑定 `<1024` 端口需要单元中的 `CAP_NET_BIND_SERVICE`（ambient）或改高位端口；见第 5 节 |
| 日志 `address already in use` | 443/udp 被其他进程占用：`sudo ss -lunp \| grep ':443'`；停止冲突服务或改 `--listen` |
| 日志提示无法读取证书/私钥或配置校验失败 | 路径错误（相对路径相对工作目录）或权限不足（文件属主应为 `gamelink`、可读；私钥 0600 归 `gamelink`）；若提示 `version` 不兼容，说明 `/etc/gamelink/server.json` 仍是 v1，按第 10.4 节备份归档后全新初始化，不要只改版本号；用 `run --config /etc/gamelink/server.json` 手动前台运行观察（先停服务） |
| 日志提示状态文件写入失败 | `/var/lib/gamelink` 不可写或磁盘满；确认属主 `gamelink`、目录 0700、`df -h`；若不需要持久化可显式 `--no-state`（不推荐生产） |
| `healthcheck` 返回 1 | 服务未运行、`listen` 与实际端口不符、防火墙拦了回环（少见）、或证书/配置不匹配；看 `journalctl` 与 `ss -lunp` |
| 外网连不上但本机健康检查正常 | 云安全组/UFW 未放行 UDP 端口；只测了 TCP；从外网机器用 UDP 工具复测；确认客户端地址端口填写正确 |
| 成员报 `INVITE_INVALID` / `INVITE_EXPIRED` / 证书指纹不匹配 | 服务器是否重新 `init` 过（证书/指纹变了则旧 `GLI2` 邀请码全部失效，旧 `GLI1` 码则不兼容）；该码是否已被替换/撤销/因角色变更或邀请者被移出而失效；用邀请者自己的 `invite show`/界面确认当前码；核对系统时间；确认客户端为 v0.2.4（CLI 2.0.4） |
| 客户端报 `UNAUTHORIZED` / 房主建房失败 | 建房密钥与 `host_public_key` 不匹配：确认使用的是 v0.2.4 `init` 输出的新密钥（旧 v0.1.x 密钥派生不同，不能用），轮换后是否重启了服务端，是否误用了其它服务器的密钥 |
| 成员报 `DEVICE_BANNED` / `FINGERPRINT_IN_USE` / `FINGERPRINT_CHANGED` | `DEVICE_BANNED`：该设备指纹在本网络被移出后永久拉黑（换码/重启不解除；需新设备+新码，或房主删除并重建网络）；`FINGERPRINT_IN_USE`：同网络已有成员（含离线）绑定该指纹，用原数据目录恢复而不是重复加入；`FINGERPRINT_CHANGED`：客户端本机指纹变化，旧本地身份作废，需新邀请码并请管理员移出旧记录 |
| 重启后成员/网络/角色/封禁丢失，或纯内存重启后旧成员可重新加入 | `state_file` 未启用（`--no-state`/`state_file` 置空）或服务用户不可写；确认 `/var/lib/gamelink/state.json`（v2）已生成且属主 `gamelink:gamelink`、0600。纯内存模式重启丢失全部网络/成员/邀请/封禁（被移出设备可重新加入），生产必须启用持久化并备份 |
| 启动失败，日志提示 `unsupported state version` / `parse state file` / `invalid character` | v0.2.4 明确拒绝 v1 或损坏的状态且不覆盖旧文件：先备份保留现场。若 `/var/lib/gamelink/state.json` 是旧版升上来的 v1 数据，按第 10.4 节备份并移走旧配置/证书/v1 状态后全新初始化；若本应是 v2 备份而损坏，从可信的同版本 v2 备份恢复（核对配置 `version: 2`）；确认要丢弃全部状态时才移走该文件后重启（重建全新空状态，旧网络/成员/邀请/封禁全部失效） |
| 旧版 `GLI1` 邀请码或旧客户端连不上 | v0.2.4 与 v0.1.x 不兼容：服务端/所有客户端一起升级到 v0.2.4，旧客户端清空数据目录、房主重新固定新指纹并重建网络，成员导入新的 `GLI2` 码。仅替换服务端二进制或仅升级客户端都不行 |
| `init --force` / `init --rotate-host-key` 报错 `cannot preserve owner ... operation not permitted`（退出码 1） | 覆盖写无法保留原文件属主/属组，出问题的文件未被替换：以 root 或原文件属主身份重试，或先把属主/属组修正为 `root:gamelink`（配置/证书）、`gamelink:gamelink`（私钥）再重试（`--force` 时证书/私钥可能已先被替换，修正后重跑即可） |
| 磁盘/日志占满 | 查看 `journalctl --disk-usage` 与日志轮转；限制日志保留；服务自身日志量很小 |

更多客户端/运营问题见 [faq.md](faq.md)。安全加固与泄露处置见 [security.md](security.md)。
