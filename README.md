# Game Link（鸽链）

> 给朋友开联机房间的小工具：**房主把游戏服务留在自己电脑上，朋友在本机填一个回环地址就能连进来。** 不需要公网 IP，不用改路由器，也不用装虚拟网卡（v0.2.5 起可选的虚拟局域网扩展会按需安装 Wintun 虚拟网卡，仅用于房间内 IPv4 私网联机）。

Game Link 是一套面向小圈子自建的游戏联机端口映射工具。房主的电脑通常在路由器 NAT 后面，不想也不应该把游戏端口直接暴露到公网；Game Link 让房主只需**主动连接**一台有公网 UDP 端口的中继服务器，朋友就能通过中继访问房主（或管理员/玩家）在自己电脑上声明的端口。

- **中继服务端** `gamelink-server`：单个 UDP 端口，支持 Docker（默认 `8443/udp`）或 systemd（默认 `443/udp`）部署。
- **Windows 客户端** `GameLink.exe`：单文件图形界面（Wails/WebView2），带原生托盘；另有供自动化与开发使用的 CLI `gamelink-client`。

> 当前版本 **v0.2.6**，协议 `gamelink/2`（服务端 `0.2.6`、桌面 `0.2.6`、客户端核心/CLI `2.0.6`；官方扩展 `virtual-lan 1.0.0` 保持不变）。
>
> **v0.2.6 是稳定性与测试可靠性补丁**：修复 GitHub Actions Windows 桌面集成测试临时路径缺陷（CI-01，`GOTMPDIR` 未设时找不到自构建的 `gamelink-server.exe`）；修复 client 测试端口分配器复用（LN-R025-01，改用按测试唯一的非临时端口）；加固失败错误帧交付（LN-R025-02：服务端失败响应后等确认/重传并附带 `; code=` 关闭原因兜底，客户端无帧时按同一错误码分类，测试夹具恢复生产默认 `FlushDelay=75ms`）；修复高负载下 VLAN 重连数据面就绪顺序（LN-R025-03）；并更正 CLI VLAN 文档（LN-R025-04）、补齐交付资产与 Docker 复测建议（LN-R025-05/06）。协议、配置/状态、`GLFILE2`/`GLDPAPI2`、错误码取值与扩展 `virtual-lan 1.0.0` 均未改变。详见 [v0.2.6 发布说明](docs/release-v0.2.6.md) 与 [扩展与虚拟局域网用户手册](docs/extensions-vlan-guide.md)；v0.2.5 功能版本（官方扩展、虚拟局域网、可选 VLAN）见[归档说明](docs/release-v0.2.5.md)。
>
> Game Link 核心仍不是 VPN，也没有端到端加密：中继服务端能看到中转流量（含可选的虚拟局域网 IPv4 流量），请只在自己或可信的人部署的服务端上使用。详见[安全说明](docs/security.md)。

## 它是怎么工作的

1. 房主在一台有公网 IP 的 Linux 主机上部署 `gamelink-server`，只需开放一个 **UDP** 端口，不需要域名或公网证书。
2. 房主在客户端里用**建房密钥**认证中继，**创建网络**并添加要开放的**隧道**（例如把本机 `127.0.0.1:25565` 映射为对外端口），生成一张 `GLI2-...` 邀请码发给朋友。
3. 朋友导入邀请码，先以**访客**身份加入；客户端会在本机创建回环地址 `127.77.x.y` 的映射。在游戏里填写 `127.77.x.y:external_port`，流量经中继到达隧道所有者的 `127.0.0.1:local_port`。
4. 房主或管理员可以把成员设为**管理员**或**玩家**：玩家可自建最多 2 条隧道并分享一张 10 分钟邀请码；管理员可协助管理玩家/访客并锁定玩家隧道。

所有者的游戏服务始终只在本机 `127.0.0.1` 上监听；房主与成员都只**主动出站**连接中继。房主离线时网络仍然保留，成员自建的隧道继续可用；只有房主显式删除网络才会清除全部成员、隧道与邀请。

## 服务端配置

**准备**：一台有公网 IP 的 Linux 主机，开放一个 **UDP** 端口（Docker Compose 默认 `8443/udp`；systemd 默认 `443/udp`）。不需要开放 TCP，不需要域名或公网证书。

### 方式一：Docker Compose（推荐）

```bash
cd deploy
mkdir -p data
sudo chown -R 65532:65532 data
sudo chmod 700 data
docker compose build
docker compose run --rm gamelink-server init --listen 0.0.0.0:8443
docker compose up -d
```

- `init` 会输出**建房密钥** `glhost_...` 和**证书指纹**（64 位十六进制），请立即离线保存。建房密钥只显示一次，服务端只保存派生公钥，丢失无法找回。
- `docker compose ps` 看到 `gamelink-server` 为 `Up (healthy)` 即启动成功。
- 在宿主机防火墙/云安全组放行 `8443/udp`（只需 UDP，不需要 TCP）。Linux 推荐 `network_mode: host`（仓库的 Compose 模板已配置），客户端与邀请码里的服务器地址写 `服务器地址:8443`。

完整步骤、权限、备份与故障排查见 [Docker 部署文档](docs/deploy-docker.md)。

### 方式二：systemd 原生部署

准备专用用户 `gamelink` 与目录（`/etc/gamelink`、`/var/lib/gamelink`），将编译好的 `gamelink-server` 安装到 `/usr/local/bin/`，然后初始化：

```bash
sudo /usr/local/bin/gamelink-server init \
  --config /etc/gamelink/server.json \
  --cert /etc/gamelink/certs/server.crt.pem \
  --key /etc/gamelink/certs/server.key.pem \
  --state /var/lib/gamelink/state.json \
  --listen 0.0.0.0:443 --server-name "Game Link Relay"
sudo install -m 0644 deploy/gamelink-server.service /etc/systemd/system/gamelink-server.service
sudo systemctl daemon-reload
sudo systemctl enable --now gamelink-server
```

初始化后按 [systemd 部署文档](docs/deploy-systemd.md) 做一次文件属主/权限收尾，并放行 `443/udp`。该文档还包含创建用户/目录、加固说明、备份恢复与升级步骤。

> **升级提示**：v0.2.0–v0.2.5 升级到 v0.2.6 兼容（保数据），请保留原 v2 配置、证书/私钥与 `state_file`（含可选 `vlan`），服务端、桌面与 CLI 一起升级到 `0.2.6`/`2.0.6` 即可；**无需重新安装或重发官方扩展 `virtual-lan 1.0.0`**。启用虚拟局域网需服务端与桌面都 ≥ `0.2.5`（旧服务端下扩展页会提示「需要升级服务端」）；回退到 v0.2.4 或更旧服务端前注意含 `vlan` 的状态可能被旧版丢弃（先备份）。**v0.1.x 与 v0.2.x 不兼容**，需要按[v0.2.6 发布说明](docs/release-v0.2.6.md)全新初始化。

## 客户端介绍

**Windows 单文件客户端**：`GameLink.exe`，支持 Windows 10 2004+ / Windows 11 x64，需要 Microsoft Edge WebView2 Runtime（Windows 11 通常自带）。从发布附件获取，或按 [开发文档](docs/development.md) 用 `desktop/scripts/build.ps1` 从源码构建。exe 未签名，首次运行可能出现 SmartScreen 提示，请核对来源与校验值后运行。

**房主**

1. 打开 `GameLink.exe` →「设置」→ 添加中继服务器：填写服务器地址（例如 `relay.example.com:8443`；systemd 默认端口 443 可省略）和建房密钥 `glhost_...`。点「验证指纹」，与 `init` 输出的证书指纹核对一致后固定。
2. 在「网络 / 隧道」点「创建网络」并命名，选择服务器与首枚邀请码的有效期（1 日 / 3 日 / 7 日 / 长期）。
3. 在网络的「隧道」区域点「添加隧道」：填写名称、协议（TCP/UDP）、本地目标端口 `local_port`、对外端口 `external_port`。
4. 在「我的邀请码」生成并复制 `GLI2-...` 邀请码，私聊发给朋友。

> `external_port` 在同一网络内不能重复（TCP 与 UDP 可以同号）。建议避开系统临时端口范围（Linux 默认 `32768–60999`、Windows 默认 `49152–65535`），优先使用 `8443`/`443` 等固定端口或 `20000–29999` 等非临时范围。

**成员**

1. 打开 `GameLink.exe` →「网络 / 隧道」→「导入邀请码」，粘贴 `GLI2-...` 邀请码，先以**访客**身份加入。
2. 加入后客户端会为网络内他人拥有的在线隧道创建本机回环映射。在网络卡片复制 `127.77.x.y:external_port`，填进游戏即可联机。
3. 被房主/管理员设为**玩家**后，可自建最多 2 条隧道并生成自己的 10 分钟邀请码；设为**管理员**后，可管理玩家/访客、锁定或删除玩家隧道。

**权限与角色**：房主可管理所有成员与隧道；管理员只能管理玩家/访客（可设为玩家或访客，不能授予管理员）；玩家可建最多 2 条隧道；访客只能访问在线隧道。被移出的设备指纹在当前网络内永久拉黑。关闭窗口、最小化到托盘或退出客户端都不会删除远端网络；托盘图标可快速开关自己的隧道，关闭窗口行为可在设置中选择（每次询问 / 最小化到托盘 / 直接退出）。

更多界面说明与人工复核见 [桌面端说明](desktop/README.md)，客户端核心 API 见 [client-v2-api.md](docs/client-v2-api.md)。

## 官方扩展与虚拟局域网（可选，仅 Windows）

v0.2.5 起，侧边栏新增「**扩展**」页。官方扩展只从仓库 `main` 的已签名清单（Ed25519）与清单指定的官方 GitHub Releases 资产在线获取；安装/更新/启用/停用/卸载都由你手动点击，不后台自动更新，也不支持离线包或第三方源。完整步骤、UAC/服务说明、故障排查与真实 Windows 人工验证清单见 [扩展与虚拟局域网用户手册](docs/extensions-vlan-guide.md)；技术契约见 [扩展框架](docs/extensions.md) 与 [虚拟局域网](docs/virtual-lan.md)。

- **首次使用**：升级中继服务端与桌面到 `0.2.6`（或 ≥ `0.2.5` 的兼容版本）→ 打开扩展页「刷新清单」→「安装」→「启用」（会弹 UAC 安装 `GameLinkVlanHelper` 服务）→ 房主/管理员在扩展页的「虚拟局域网」区新建房间（如子网 `10.42.0.0/24`、自动池 `.10–.99`、可选静态范围 `.100–.200`）→ 房主/管理员/玩家选择「自动」或「静态 IP」加入。已安装的 `virtual-lan 1.0.0` 在升级到 0.2.6 后继续可用，无需重装。
- **角色**：房主/管理员可建/改/删房间；房主/管理员/玩家可加入与变更自己的租约；**访客只读、不可加入**；同一参与者全局同一时刻只能在一个房间。
- **边界**：仅承载 IPv4 RFC1918 私网 L3（`/16`–`/29`），**没有 IPv6、ARP、DHCP、DNS、默认网关/出口、NAT 或公网转发**；广播/组播（含 mDNS/SSDP）只在同房间其他在线持租约成员间转发。真实 Wintun/驱动、SCM 服务、UAC、防火墙生效、双机发现与休眠恢复需在真实 Windows 环境按[人工验证清单](extensions/virtual-lan/docs/MANUAL_VERIFICATION.md)复核（当前 **NOT RUN**）。

## 注意事项

- **只适合信任的小圈子**：中继服务端可见中转流量、客户端 IP 与网络/成员/隧道元数据；不是端到端加密，核心也不是 VPN。可选的虚拟局域网扩展只是同房间 IPv4 私网 L3 覆盖，中继服务端同样可见其 IPv4 明文流量。
- **邀请码是持有即凭证**：拿到有效邀请码的设备可以以访客身份加入并访问网络内他人拥有的在线隧道；请私聊发送，泄露后撤销或更换自己的邀请码。
- **建房密钥最高权限**：`glhost_...` 只显示一次，丢失不可找回，泄露后请按部署文档轮换。
- **已知限制**：服务端可见明文；单房主主体，无 2FA / 多房主 / 加入审批 / 按成员 ACL；设备指纹可被伪造，不是硬件认证；UDP 超过约 1160 字节会分片，丢一片整条丢弃；映射地址仅为 IPv4 回环 `127.77.0.0/16`；图形客户端仅 Windows；真实 Windows 桌面交互与公网可达性仍需按文档人工/实机复核。虚拟局域网仅 Windows 官方扩展、仅 IPv4 私网、仅同房间在线持租约者、全局单房间、无出口网关；扩展在线发布/下载与验签已由 captain 实测通过；真实 Wintun/双机/UAC/防火墙/休眠等尚未实跑（NOT RUN）。**v0.2.5 外部 Linux 复测**：A1/A2/A4/A5/C 系统级 PASS，A3.1 8 轮中 5 PASS/3 FAIL（LN-R025-01/02/03，已在 v0.2.6 修复），B Docker 因测试机出口受限 BLOCKED，D/W NOT RUN；**v0.2.5 外部未整体全绿，v0.2.6 自身的完整多轮 `-race`/Docker/systemd/Windows 人工与 GitHub Actions 全 job、Release 仍待外部/captain 实跑回填，不写成已通过**。已知非阻断 backlog：`ImportInvite` 既有身份恢复分支在 `StopNetwork` 后用同一有效邀请码重复导入可能超时（非 v0.2.6 回归、未修复；恢复已有身份请用 `network start`/重连）。完整清单与取舍见 [常见问题](docs/faq.md)、[安全说明](docs/security.md)、[架构说明](docs/architecture.md) 与 [v0.2.6 发布说明](docs/release-v0.2.6.md) §5。

## 更多文档

- [发布说明 v0.2.6](docs/release-v0.2.6.md)：本版修复/升级/错误码兜底/校验值/未实跑边界与完整交付资产清单（已冻结并发布到 GitHub Release `v0.2.6`；扩展 `ext-vlan-v1.0.0` 不变）。
- [最终验收报告 v0.2.6](docs/final-acceptance-v0.2.6.md)：最终集成差异/安全审查、最终快照实跑证据、CI 桌面路径本地模拟、集成期回归测试夹具修正、产物摘要与 NOT RUN 边界（本机/WSL2/QA 范围 PASS；GitHub Actions `ci.yml` 四个 job 已实跑通过；v0.2.6 外部独立 Linux 复测、真实 Wintun/UAC/防火墙/双机/休眠/真实 exe 人工交互等仍 **NOT RUN**）。
- [最终验收报告 v0.2.5（历史归档）](docs/final-acceptance-v0.2.5.md)：v0.2.5 功能版本的最终差异/安全审查、最终快照证据、产物候选值与未实跑边界（仅历史，不适用于 v0.2.6）。
- [扩展与虚拟局域网用户手册](docs/extensions-vlan-guide.md)：扩展页安装/更新/卸载、UAC 与服务、房间/租约、排障与人工验证清单。
- [架构说明](docs/architecture.md)：组件、数据流、角色与邀请、设备指纹、锁定/配额、多所有者 TCP/UDP 中继、官方扩展与 VLAN 数据面。
- [协议规范](docs/protocol.md)：`gamelink/2` 完整契约；扩展/虚拟局域网契约见 [extensions.md](docs/extensions.md) 与 [virtual-lan.md](docs/virtual-lan.md)。
- [Docker 部署](docs/deploy-docker.md) · [systemd 部署](docs/deploy-systemd.md)
- [常见问题](docs/faq.md) · [安全说明](docs/security.md) · [开发与测试](docs/development.md)
- [发布说明 v0.2.6](docs/release-v0.2.6.md) · [发布清单 v0.2.6](docs/release.md) · [最终验收报告 v0.2.6](docs/final-acceptance-v0.2.6.md) · [Linux 复测任务书 v0.2.6](docs/server-retest-v0.2.6.md) · [客户端核心 API](docs/client-v2-api.md) · [桌面端说明](desktop/README.md) · [QA 报告 §14](tests/QA-REPORT.md)

## 许可证

本项目以 [MIT License](LICENSE) 发布。第三方依赖遵循各自许可证，详见 `go.mod`、`desktop/go.mod`、`desktop/frontend/package.json` 与对应依赖仓库。安全问题请按 [`SECURITY.md`](SECURITY.md) 私密报告。

<a name="windows-单-exe-使用流程"></a>
<a name="已知限制"></a>
<a name="从-v01x-升级到-v022不兼容全新初始化"></a>
<a name="从-v01x-升级到-v023不兼容全新初始化"></a>
<a name="从-v01x-升级到-v024不兼容全新初始化"></a>
<a name="从-v01x-升级到-v025不兼容全新初始化"></a>
<a name="从-v01x-升级到-v026不兼容全新初始化"></a>
