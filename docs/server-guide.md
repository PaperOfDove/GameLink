# Game Link（鸽链）服务端部署指南

Game Link 的中继服务端 `gamelink-server` 只需要一个 **UDP** 端口。本文介绍两种常用部署方式：Docker Compose（推荐）和 Linux systemd 原生部署。普通用户使用客户端不需要自己部署服务器；本文面向自建中继的房主或服务器管理员。

## 1. 准备

- 一台有公网 IP 的 Linux 主机（云服务器或家里有公网 IP 的机器）。
- 一个开放的 **UDP** 端口：Docker 模板默认 `8443/udp`，systemd 模板默认 `443/udp`。
- **不需要**域名、公网 CA 证书或 Web 服务器。服务端会在初始化时生成自签证书；客户端首次连接时通过你提供的证书指纹进行核对。
- 需要开放 SSH 用于管理。请只开放必需的 UDP 中继端口和受限来源的 SSH。
- 当前版本 **v0.2.6**（协议 `gamelink/2`）。

> **重要**：`init` 输出的**建房密钥 `glhost_...`** 和**证书指纹**只应保存在你自己的安全位置。`init` 明文只显示一次，服务器不会保存明文建房密钥。不要把建房密钥、邀请码或私钥发到群聊、公开仓库或工单中。

---

## 2. Docker Compose 部署

### 2.1 构建并初始化

以下命令在仓库根目录执行（需要已安装 Docker 和 Docker Compose 插件，并具有外网访问 `docker.io`、`gcr.io` 与 Go 模块源的能力）：

```bash
git clone https://github.com/PaperOfDove/GameLink.git
cd GameLink

mkdir -p deploy/data
sudo chown -R 65532:65532 deploy/data
sudo chmod 700 deploy/data

docker compose -f deploy/docker-compose.yml build
docker compose -f deploy/docker-compose.yml run --rm gamelink-server init --listen 0.0.0.0:8443
```

> `--listen 0.0.0.0:8443` 不能省略。容器以非 root 用户 `65532` 运行，如果配置成默认的 443 端口，将无法在容器中绑定低端口。

`init` 执行完成后：

1. **立即离线保存**终端显示的 `glhost_...` 建房密钥（它不会写入任何文件，也无法找回；丢失后只能重新生成/轮换）。
2. **记下证书指纹**（64 位字母数字）。房主第一次连接时需要在客户端核对并固定这个指纹。
3. 确认 `deploy/data/server.json` 中的 `"listen"` 为 `"0.0.0.0:8443"`。

> 如果网络无法访问 `gcr.io`、Docker Hub 或 Go 模块代理，请先配置可用的镜像源/代理或使用预先准备好的构建环境；不要用来历不明的基础镜像。

### 2.2 启动与检查

```bash
docker compose -f deploy/docker-compose.yml up -d
docker compose -f deploy/docker-compose.yml ps
docker compose -f deploy/docker-compose.yml logs --tail=50
docker run --rm gamelink-server:local version    # 应显示 gamelink-server 0.2.6 (protocol v2)
```

`docker compose ps` 显示 `Up` 且健康状态为 `healthy` 即启动成功。也可以执行：

```bash
docker compose -f deploy/docker-compose.yml exec gamelink-server \
  /usr/local/bin/gamelink-server healthcheck
sudo ss -lunp | grep -F ':8443'    # 应只看到预期 UDP 监听
```

### 2.3 防火墙与安全组

Docker 模板使用 host 网络，服务端监听宿主机的 UDP `8443`。请在 UFW/防火墙和云服务商安全组中放行 UDP `8443`，**不要**放行 TCP `8443`：

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp comment 'SSH（建议限制来源）'
sudo ufw allow 8443/udp comment 'Game Link relay'
sudo ufw enable
sudo ufw status verbose
```

不需要在 `deploy/docker-compose.yml` 中增加 `ports:`；使用 host 网络同时也能让服务端看到真实客户端 IP。请从另一台外网机器验证 UDP `8443` 可达；客户端里填写的服务器地址应是 `你的服务器地址:8443`。

### 2.4 备份与恢复

需要备份的文件都在 `deploy/data/` 中：

- `server.json`（服务端配置）
- `certs/server.crt.pem`、`certs/server.key.pem`（证书和私钥）
- 状态文件（默认 `deploy/data/data/state.json`，保存网络、成员、邀请、隧道与虚拟局域网房间/地址）

推荐先优雅停机再打包备份；建房密钥另行离线保存，不要与服务器备份放在同一处：

```bash
docker compose -f deploy/docker-compose.yml stop
sudo tar -C deploy -czf /tmp/gamelink-data-backup.tar.gz data
docker compose -f deploy/docker-compose.yml start
# 将备份移到安全位置并加密/限制权限（0600）
```

备份包含服务端私钥与成员数据，请加密保存，不要上传到公共网盘或代码仓库。恢复时在相同路径还原 `deploy/data`，保持目录属主为 `65532:65532`、权限为 `700`，然后重新启动容器。恢复原证书后，客户端固定的指纹保持不变。

### 2.5 升级

**从 v0.2.x（v0.2.0–v0.2.5）升级到 v0.2.6**：保留原配置、证书、数据即可，无需重新初始化。建议先备份 `deploy/data`：

```bash
# 在仓库根目录执行
git pull
docker compose -f deploy/docker-compose.yml build
docker run --rm gamelink-server:local version    # gamelink-server 0.2.6 (protocol v2)
docker compose -f deploy/docker-compose.yml stop
docker compose -f deploy/docker-compose.yml up -d
docker compose -f deploy/docker-compose.yml ps
```

升级后原证书指纹不变，网络、成员、角色、隧道和邀请继续有效；升级完成后让所有客户端一起更新到同一版本线。**从 v0.1.x 升级到 v0.2.x 不兼容**：旧配置、建房密钥、证书、邀请码和状态都不能沿用，必须备份旧数据后使用空的数据目录重新初始化和重新邀请成员（端口仍可用 8443/udp）。

### 2.6 Docker 常见问题

| 现象 | 处理 |
|---|---|
| 启动后提示 `permission denied` | `deploy/data` 属主不是 `65532`：执行 `sudo chown -R 65532:65532 deploy/data && sudo chmod 700 deploy/data` |
| 提示无法绑定 443 端口 | `init` 时漏写了 `--listen 0.0.0.0:8443`，或卷中残留了旧配置；检查 `deploy/data/server.json` 的 `listen` |
| 外网连不上但容器是 healthy | 检查云安全组和 UFW 是否放行 UDP `8443`，不要放行 TCP；确认客户端填写了 `地址:8443` |
| 构建时无法拉取镜像/依赖 | 配置 Docker 镜像源/代理，或换用能访问 Docker Hub、`gcr.io` 与 Go 模块源的环境 |
| 状态一直是 unhealthy | 查看 `logs`；确认配置和证书在 `deploy/data` 中且容器用户可读，监听端口为 8443 |
| 仍显示旧版本 | 重新构建镜像 `docker compose -f deploy/docker-compose.yml build --pull --no-cache`，再用新镜像启动 |
| 升级后成员和数据不见了 | 确认使用的是原来的 `deploy/data` 且配置和状态是 v0.2.x 格式；从 v0.1.x 升级需要按上文全新初始化，旧数据不会被迁移 |

---

## 3. systemd 原生部署

### 3.1 编译并安装二进制

需要 Go **1.27.5**。在仓库根目录执行：

```bash
go build -trimpath -ldflags "-s -w -X main.version=0.2.6" -o bin/gamelink-server ./cmd/gamelink-server
sudo install -m 0755 bin/gamelink-server /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version    # gamelink-server 0.2.6 (protocol v2)
```

如果本地没有 Go 环境，也可以在有 Go 的电脑上交叉编译 Linux 二进制后上传到服务器。

### 3.2 创建专用用户与目录

```bash
sudo useradd --system --home-dir /var/lib/gamelink --shell /usr/sbin/nologin gamelink
sudo install -d -o gamelink -g gamelink -m 0700 /var/lib/gamelink
sudo install -d -o root -g gamelink -m 0750 /etc/gamelink /etc/gamelink/certs
```

### 3.3 初始化服务器

使用 root 执行一次初始化：

```bash
sudo /usr/local/bin/gamelink-server init \
  --config /etc/gamelink/server.json \
  --cert /etc/gamelink/certs/server.crt.pem \
  --key /etc/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json \
  --listen 0.0.0.0:443 \
  --server-name "Game Link Relay"
```

1. **立即离线保存**终端输出的 `glhost_...` 建房密钥（只显示一次、不会写入文件）。
2. **记下证书指纹**，房主客户端首次连接时核对。
3. 执行一次权限收尾：

```bash
sudo chown gamelink:gamelink /etc/gamelink/certs/server.key.pem
sudo chmod 0600 /etc/gamelink/certs/server.key.pem
sudo chown root:gamelink /etc/gamelink/server.json /etc/gamelink/certs/server.crt.pem
sudo chmod 0640 /etc/gamelink/server.json
```

### 3.4 安装并启动 systemd 服务

```bash
sudo install -m 0644 deploy/gamelink-server.service /etc/systemd/system/gamelink-server.service
sudo systemctl daemon-reload
sudo systemctl enable --now gamelink-server
sudo systemctl status gamelink-server --no-pager
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json
echo "exit=$?"    # 应为 0
sudo journalctl -u gamelink-server -n 50 --no-pager
sudo ss -lunp | grep -F ':443'    # 应只看到 UDP 监听
```

服务以非 root 的 `gamelink` 用户运行，只授予绑定 443 端口所需的 `CAP_NET_BIND_SERVICE` 能力，并启用了只读系统目录、私有 `/tmp`、禁止提权等保护。默认监听 **443/udp**；若改为 `8443` 等高端口，请同步修改 `server.json` 的 `listen`、systemd 单元以及防火墙规则。

### 3.5 防火墙

只需放行 **UDP 443**（或你修改后的端口）与管理用 SSH：

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp comment 'SSH（建议限制来源）'
sudo ufw allow 443/udp comment 'Game Link relay'
sudo ufw enable
sudo ufw status verbose
```

同时检查云服务商安全组。请从另一台外网机器确认该 UDP 端口可达；不要在客户端地址中写成 TCP 或错误端口。

### 3.6 备份与恢复

需要备份：

- `/etc/gamelink/server.json`
- `/etc/gamelink/certs/server.crt.pem` 和 `server.key.pem`
- `/var/lib/gamelink/state.json`（保存网络、成员、邀请、隧道与虚拟局域网房间/地址）

建议先停服务再备份，然后重新启动：

```bash
sudo systemctl stop gamelink-server
sudo tar -C / -czf /tmp/gamelink-config-backup.tar.gz etc/gamelink
sudo tar -C / -czf /tmp/gamelink-state-backup.tar.gz var/lib/gamelink
sudo systemctl start gamelink-server
```

备份包含私钥和成员数据，请设置 `0600` 并加密保存。建房密钥另行离线保管。恢复时把同一 v0.2.x 版本的备份还原到原路径并修正属主/权限，然后启动服务；保留原证书则指纹不变。

### 3.7 升级

从 **v0.2.x（v0.2.0–v0.2.5）升级到 v0.2.6** 可以直接保留原有配置与数据：

```bash
sudo systemctl stop gamelink-server
sudo cp -a /usr/local/bin/gamelink-server /usr/local/bin/gamelink-server.bak
sudo install -m 0755 bin/gamelink-server /usr/local/bin/gamelink-server
/usr/local/bin/gamelink-server version    # gamelink-server 0.2.6 (protocol v2)
sudo systemctl start gamelink-server
sudo systemctl is-active gamelink-server
sudo -u gamelink -- /usr/local/bin/gamelink-server healthcheck --config /etc/gamelink/server.json
```

升级前请备份；升级时保留 `/etc/gamelink`（配置、证书、私钥）和 `/var/lib/gamelink/state.json`。升级后请把所有客户端更新到一致版本。

**从 v0.1.x 升级到 v0.2.x 不兼容**：v0.1.x 的配置、建房密钥、证书、`GLI1` 邀请码和状态都不能继续使用。请备份旧数据，停服务并移走旧配置/状态，然后按上文重新 `init`、保存新的建房密钥和指纹，并让所有成员重新导入新的 `GLI2` 邀请码。

### 3.8 常见问题

| 现象 | 处理 |
|---|---|
| `systemctl status` 显示权限错误或无法启动 | 检查 `/etc/gamelink` 权限：私钥 `gamelink:gamelink 0600`、配置 `root:gamelink 0640`、证书 `root:gamelink 0644`；`/var/lib/gamelink` 属主为 `gamelink` |
| 提示无法绑定 443 | 检查 systemd 单元中的 `AmbientCapabilities` 和 `CapabilityBoundingSet` 是否保留；或把 `--listen` 改为 `8443` 并同步修改单元、防火墙与客户端地址 |
| 客户端提示证书指纹不匹配 | 确认没有误删/覆盖证书；核对 `init` 记录的指纹与服务器当前证书一致 |
| 忘记建房密钥 | 无法找回；需要重新生成新的建房密钥，然后让房主使用新密钥重新连接 |
| 升级后启动失败并提示状态/配置版本不支持 | 旧版 v0.1.x 数据不兼容 v0.2.x；备份并移走旧数据后重新 `init`。若是 v0.2.x 状态文件损坏，从备份恢复 |
| 日志在哪里看 | `sudo journalctl -u gamelink-server -n 100 --no-pager` |

---

## 4. 安全建议与更多帮助

- 只开放必需的 UDP 端口和受限来源的 SSH；不要把服务端改成 root 运行，也不要开放额外管理端口。
- 私钥、配置、状态备份与建房密钥都要加密保存并限制访问；不要提交到公开仓库。
- Game Link 的中继流量没有端到端加密，服务端可以看到中转内容（包括虚拟局域网的 IPv4 流量）；请只在信任的小圈子里使用。
- 用户侧操作见 [客户端使用指南](client-guide.md)、[扩展与虚拟局域网使用指南](extensions-vlan-guide.md) 与 [常见问题](faq.md)。
