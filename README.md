# Game Link（鸽链）

> 给朋友开的联机端口映射小工具：**你建房，朋友拿邀请码连上你的回环地址。**
> 房主不用把自家端口暴露到公网，成员不用改路由或装虚拟网卡——游戏只认本机地址，剩下的交给 Game Link。

Game Link 是一套面向小圈子自建的游戏联机端口映射工具，由四部分组成：

- **Go QUIC 中继服务端** `gamelink-server`：单个 UDP 端口接入（原生/systemd 默认 443，Docker Compose 模板默认 **8443/udp**），TLS 1.3 + 自签证书指纹固定；**持久化网络**（`state_file` v2，重启恢复）内中继 TCP 流与 UDP 数据报；Docker / systemd 部署。
- **回环端口映射客户端核心** `client`：成员本机在 `127.77.x.y` 独立回环地址上映射网络内其他所有者声明的隧道，同一电脑多网络同端口并行隔离；支持自建隧道、角色/邀请/成员管理、设备指纹绑定、托盘批量开关。
- **Windows 单 exe 图形客户端** `desktop/`：暗色中文界面（Wails v2），普通用户只需双击运行；原生托盘图标与关闭偏好。
- **共享协议包** `pkg/*`：帧/消息/密钥签名/限额、邀请码 `GLI2-...`、配置模型、证书指纹固定与 QUIC 参数。

协议与接口契约见 [`docs/protocol.md`](docs/protocol.md)（协议版本 `2`，ALPN `gamelink/2`，`gamelink/v2/*` 域分离标签）。部署、安全、开发文档见下方[文档索引](#文档索引)。

> 发布版本：**0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用；协议仍为 v2，ALPN `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）。许可证 [MIT](LICENSE)；漏洞报告与支持范围见 [`SECURITY.md`](SECURITY.md)；发布清单、校验值与验证边界见 [`docs/release.md`](docs/release.md)（简版发布说明 [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md)；聚焦 Linux A5 长压、多轮完整 `-race` 回归与 0.2.4 实机冒烟复测任务书 [`docs/server-retest-v0.2.4.md`](docs/server-retest-v0.2.4.md)；独立 QA 报告 [`tests/QA-REPORT.md`](tests/QA-REPORT.md) §12）。v0.2.3 及更早的发布/验收/复测文档仅作历史归档。命令、产物名与界面以对应实现和 `--help` 输出为准。本文档只使用占位符（如 `example.com`、`relay.example.com`、`<YOUR_SERVER_IP>`、`<建房密钥>`、`<邀请码>`），不包含任何真实服务器、域名、密钥或本机路径。

> **升级提示（先读）**：**v0.2.4 是 v0.2.3 的测试可靠性补丁，不是协议/功能版本，也没有产品运行时改动**：协议 `gamelink/2`、`GLI2` 邀请码、配置/状态 `version: 2`、`GLDPAPI2`（Windows 生产）/`GLFILE2`（非 Windows 测试回退）、端口方案、权限、数据平面、安全模型与桌面/客户端功能相对 v0.2.3 **均未变化**（服务端与客户端仅版本字符串/注释；桌面仅版本元数据/文案/测试期望并重建 exe）。**唯一修复 LN-R023-01（在 `tests/`）**：v0.2.3 外部 Linux 复测中 `TestQA04_ClientHostOfflineRestartAndDelete -count=200` 出现 1/200 次测试夹具端口复用（旧 `freeTCPPort` 连续 bind-close 让同一测试的外部端口重名，服务端正确返回 `PORT_CONFLICT`）；v0.2.4 新增按顶层测试作用域隔离的 TCP/UDP 端口分配器（统一已用集合、真实 bind 探测、非临时范围 `20000–29999`、不长期占位、耗尽明确报错），全部 `free*` 调用点与 `reserveUDPAddr` 自动覆盖，新增 7 个 `TestPortAllocator*` 回归；未弱化 `PORT_CONFLICT` 断言、未删减轮次、未放宽超时。独立 QA 同时强化了数据面同步屏障与严格 `ok` 判定（仅 `tests/`）；并记录一处**低风险产品边界/已知限制 LN-R023-02**（`external_port` 避开系统临时端口范围，见「已知限制」）。**v0.2.3 外部 Linux 真实 `-race` 已关闭其 LN-R022-01（客户端 UDP/TCP 重连恢复）**：连续 8/8 轮完整 `-race ./...` exit 0/0 DATA RACE/0 FAIL，MultiOwner/owner-ready 各 `-race -count=100` 100/100，restart 20/20、50/50，同步 3 测试 60/60，`QA05_V023 -race -count=50` 50/50（attempts 全 1）；B4/C-upgrade v0.2.0→v0.2.3 保数据升级 PASS；唯一阻断即已在本版修复的 LN-R023-01。v0.2.4 未改 `client/` 运行时逻辑，继承该修复；**v0.2.4 自身的 tests 改动仍须外部按新任务书复验**（详见 [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md)）。**v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 兼容**：请把服务端、桌面客户端与 CLI **一起升级到 0.2.4 / CLI 2.0.4 / 桌面 0.2.4**，保留 v2 配置、证书/私钥、`state_file` 与客户端数据，无需重新 `init`、清空数据或重新分发仍有效的邀请码。**v0.1.x 仍与 v0.2.x 不兼容**：协议、邀请码、配置、状态与客户端密钥容器自 v0.2.0 起已全部更换；旧 v0.1.x 的 `server.json`、`state_file`、`config.json`、`secrets.dat` 不被读取/迁移，旧 `GLI1-` 邀请码与旧房主建房密钥不再可用。请先备份、停止旧服务、清空旧数据后**重新 `gamelink-server init`**、重新添加服务器与建房密钥、重新分发 `GLI2-` 邀请码；完整步骤见[从 v0.1.x 升级](#从-v01x-升级到-v024不兼容全新初始化)与 [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md)（v0.2.3 历史说明见 [`docs/release-v0.2.3.md`](docs/release-v0.2.3.md)，v0.2.2 见 [`docs/release-v0.2.2.md`](docs/release-v0.2.2.md)，v0.2.1 见 [`docs/release-v0.2.1.md`](docs/release-v0.2.1.md)，v0.2.0 兼容矩阵见 [`docs/release-v0.2.0.md`](docs/release-v0.2.0.md)）。

## 它解决什么问题

很多联机游戏只让你输入一个「服务器地址」或走局域网直连，但房主的电脑通常在路由器 NAT 后面：没有公网 IP，也不想为了一个游戏把家用电脑的端口直接映射到公网。

Game Link 的做法是：

1. 房主在一台有公网 UDP 端口的小服务器上部署中继服务端（也可以用别人的，但请只信任你信任的运营者）。
2. 房主的图形客户端用**建房密钥**认证上线，**创建持久化网络**并声明自己本机要开放的隧道（例如「TCP，本机 `127.0.0.1:25565`，对外端口 `25565`」），生成一张**自己的邀请码**发给朋友。
3. 朋友运行图形客户端，粘贴 `GLI2-...` 邀请码，先以**访客**身份加入；客户端在本机回环地址 `127.77.x.y:25565` 上建好映射。游戏里填 `127.77.x.y:25565`，流量经 QUIC 到中继，再经隧道所有者的 QUIC 连接送到所有者电脑的 `127.0.0.1:25565`。
4. 房主或管理员可以按需把成员设为**玩家**或**管理员**：玩家也能自建最多 2 条隧道并分享一张 10 分钟邀请码；管理员可以协助管理玩家/访客与锁定玩家隧道。

所有者的游戏服务留在本机（Game Link 只从 `127.0.0.1` 访问它），无需对公网开放；房主与成员都只**主动出站**连接中继，两边都不需要开放任何入站端口。**房主离线时网络仍在**，成员自建的隧道继续可用；只有房主显式「删除网络」才会永久清除。

## 核心特性（v0.2.4；功能集沿用 v0.2.0，相对 v0.2.3 无功能变化）

- **持久化网络与房主离线**：网络、成员、隧道、邀请哈希与封禁指纹由服务端 `state_file`（v2）原子落盘，每次状态变更在回成功响应前写入。房主关闭客户端/断网只是离线（`host.online=false`），网络保留；房主重连自动恢复，第二个房主会话会接管（旧会话 `REPLACED`）。不再有"房主关房间"：只有房主显式删除网络（`NETWORK_DELETE`）才删除全部成员/隧道/邀请/封禁记录。
- **四级角色与服务端强制权限**：房主（1）/ 管理员（2）/ 玩家（3）/ 访客（4），JSON 中为整数。访客默认加入、只能访问在线隧道；玩家可自建最多 2 条隧道并分享固定 600 秒邀请码；管理员可管理玩家/访客、锁定/删除玩家隧道、解除管理员级锁，**不能管理其他管理员/房主，不能授予管理员**；房主拥有网络与全部权限。完整矩阵见[角色与权限](#角色与权限服务端强制)。
- **每人一张独立邀请码**：每个身份（房主/管理员/玩家）同一时刻至多一张 `active` 邀请码；再次生成即替换旧码。房主/管理员可选 1 日 / 3 日 / 7 日 / 长期；玩家固定 600 秒（10 分钟）。邀请记录只含元数据，**服务端只保存密钥哈希**，明文只在本机由自己生成；可见范围按角色过滤（房主全部；管理员=自己+当前玩家/访客成员；玩家/访客仅自己）。任何角色变更使该成员自己的有效邀请码立即失效；被移出成员创建的邀请码同步失效。**所有邀请码加入一律为访客**。
- **设备指纹绑定与永久拉黑**：Windows 客户端由本机硬件/系统标识（`MachineGuid` + SMBIOS UUID，均不可读时回退系统卷序列号）派生**不可逆哈希**，只上送哈希、不落盘/不上送原始标识。加入后该指纹绑定唯一成员；同指纹再次加入同网络（含离线成员占位）得到 `FINGERPRINT_IN_USE`。被移出（踢出）的指纹在网络内**永久拉黑**（`DEVICE_BANNED`），更换/重新生成邀请码不会解除；只有删除网络才清除。本机指纹变化（重装系统/换主板等）会立即作废本地旧身份并进入终态 `FINGERPRINT_CHANGED`，旧服务端记录留给房主移出；新指纹需新邀请码重新加入。
- **多所有者隧道与中继**：房主、管理员、玩家都可以拥有自己的隧道。任何已绑定成员都可访问**非自有且在线**的隧道；所有者只拨号 `127.0.0.1:<自己登记的 local_port>`，每位成员只在自己的 `127.77.x.y:external_port` 上映射他人拥有的在线隧道。所有者的隧道在其离线时离线，**其他成员的隧道不受房主离线影响**。TCP/UDP 均按 `(network_id, service_id)` 路由；服务器的 UDP 逐跳改写 `flow_id ↔ route_id`，不同所有者互相隔离。
- **锁定、玩家配额与访客保留**：管理员可锁定玩家隧道（`admin` 级），房主可锁定管理员/玩家隧道（`host` 级；可把管理员锁升级为房主锁）。解锁：房主任意级别、管理员仅 `admin` 级。被锁隧道保持离线、进行中的连接被回收，所有者不能启用但可停用/删除自己的隧道；锁不改变 `enabled`。管理员/玩家降为玩家后，按 `(created_at DESC, service_id DESC)` 保留最新 2 条免配额（原本启用的继续在线），更早的超额隧道 `quota_disabled=true` 强制离线但保留 `enabled` 原值；自有隧道总数降回 ≤2 时自动恢复。任何成员降为访客后，其全部隧道变为**访客保留**（强制 `enabled=false`、不可启用/改参数、仅可删除），升回玩家不会自动启用。
- **昵称与只读设备名**：全局昵称（trim 首尾空白、显示宽度 ≤ **16 列**、UTF-8 ≤ 128 字节、允许重名、可清空；中文/全角/emoji 计 2 列，ASCII 计 1 列，组合记号/ZWJ 簇/VS16/国旗按协议规则计宽）自动同步到所有在线网络身份，离线网络重连时补齐。设备名由客户端自动采集（Windows 计算机名，失败回退 `Windows-PC-xxxx`）并只读。界面/列表双层显示：有昵称时主显示昵称、下方小字显示设备名；无昵称只显示设备名。所有成员、隧道所有者与邀请创建者都按此规则展示。
- **Windows 原生托盘与关闭偏好**：单 exe 内嵌纯 Go 通知区实现。左键单击/双击恢复窗口；右键菜单 **显示主窗口 / 开启所有隧道 或 关闭所有隧道（动态）/ 退出 Game Link**。批量项只作用于已在线网络中的自有非保留隧道：任一启用 → 全部停用（被锁的也可停用）；否则仅启用有资格者，被锁/配额禁用/访客保留一律跳过并如实报告，**绝不绕过**。关闭主窗口偏好三态：**每次询问（默认）/ 最小化到托盘 / 直接退出**，持久化于 `desktop.json`；询问弹窗默认焦点「最小化到托盘」、Esc 同样最小化、可勾选「不再询问，记住我的选择」。最小化到托盘只隐藏窗口，进程/连接/隧道继续运行；退出会真实释放且**绝不删除远端网络**；Windows 关机/注销直接放行。
- **不再依赖域名和公网证书**：自签名 Ed25519 服务端证书 + SHA-256 指纹固定；房主首次连接时人工核对指纹（TOFU），确认前不发送建房密钥。
- **单二进制、易自建**：服务端单个 Go 可执行文件，一个 UDP 端口，`state_file` v2 持久化；提供非 root、只读根文件系统、无任何 capability 的 Docker 模板（默认 8443/udp）与 systemd 单元（默认 443/udp）。
- **资源上限与限速内建**：全局连接、网络/隧道/成员数、每连接与每所有者中继流/UDP flow/路由、控制帧（默认 128 KiB）、数据报长度、单 IP 与单网络速率均有限制（见 [protocol.md](docs/protocol.md) 第 11 节）。
- **密钥不落服务端明文**：服务端只保存建房密钥派生公钥、邀请密钥哈希、设备指纹哈希与设备公钥；不保存建房密钥/邀请密钥明文，不记录负载。客户端敏感字段（建房密钥、自己的邀请密钥明文、设备种子）存 Windows DPAPI（`GLDPAPI2` 容器）。

## 与 port-forward 的区别

这里的「port-forward」泛指传统端口映射：路由器上的端口转发（DNAT）、或者把公网端口直接转发到某台主机的通用端口转发工具。

| 维度 | 传统端口映射 / 通用 port-forward | Game Link（鸽链） |
|---|---|---|
| 谁暴露在公网 | 房主的服务端口或公网服务器上的转发端口对任何可达来源开放 | 只有中继服务端的一个 UDP 端口；房主的游戏端口不暴露 |
| 房主需要公网 IP 吗 | 路由器端口转发需要；用公网中转则需把端口交给公网服务器 | 不需要；房主只出站连接中继 |
| 成员怎么连 | 直连房主公网地址:端口，或公共中转地址:端口 | 连自己电脑上的回环映射 `127.77.x.y:external_port`，由客户端转发 |
| 访问控制 | 通常依赖 IP 白名单/防火墙/端口敲门，或根本没有 | 加入网络需要有效 `GLI2` 邀请码（一律先为访客）；角色由房主/管理员授予并在服务端强制；成员只能访问该网络内在线隧道声明的 `(协议, service_id)` |
| 谁能声明端口 | 能改转发规则的人 | 房主、管理员、玩家都可以声明**自己的**隧道（玩家最多 2 条）；访客不能。每台服务端一个房主主体 |
| 任意目标转发 | 常见（例如把任意本地/远端端口映射出去） | 不存在任意目标地址字段；每个所有者只拨号 `127.0.0.1:<自己登记的 local_port>`，请求者只映射网络内在线隧道的 `external_port` |
| 同机多目标同端口 | 需要多 IP 或端口重映射 | 每个网络独占 `127.77.x.y`，同端口可在不同回环 IP 并行监听；同一网络内 `(协议, 对外端口)` 全局唯一 |
| 吊销与过期 | 通常靠删规则/改密码 | 邀请码有有效期，每人独立、可替换/撤销；角色变更/移出使相应邀请失效；被移出设备指纹在该网络永久拉黑；**邀请码过期不撤销既有成员** |
| 加密边界 | 取决于具体工具；公共中转常为明文或仅到中转的 TLS | 两段 QUIC/TLS 1.3 + 固定指纹；**中继服务端可见明文，不是端到端加密、不是 VPN** |
| 典型部署 | 配路由器、开防火墙、管理证书或域名 | 一台 Linux 小主机 + 一个 UDP 端口；客户端是 Windows 单 exe |

如果只是想让公网直接访问你家的 NAS/网站，或者需要端到端加密的虚拟专网，Game Link 不是合适的选择；它专为「只让拿到邀请码的朋友玩到网络里声明的几个游戏端口」而设计。

## 架构图

```text
┌──────────── 房主电脑 ────────────┐            ┌────────────── 中继服务端（公网）──────────────┐
│ 游戏服务（只监听 127.0.0.1:port）  │            │ 单个 UDP 端口（原生 443 / Docker 8443）       │
│               ▲                  │            │ QUIC + TLS 1.3 + DATAGRAM（ALPN gamelink/2）  │
│               │ 127.0.0.1:port    │            │ 持久化网络（state_file v2）+ 房主/成员角色     │
│     ┌─────────┴─────────┐        │  一条 QUIC │                                              │
│     │ 房主客户端（exe）   │◀═══════╪═══════════╪═▶ 房主会话（建房密钥，宿主=1）                │
│     └───────────────────┘        │            │      ▲                                         │
└──────────────────────────────────┘            │      │ 按 (network_id, service_id) 路由        │
┌──────── 成员电脑（每人一台）──────┐            │      │                                         │
│ 游戏 ─▶ 127.77.x.y:external_port │            │  ┌───┴──────────────┐   ┌───────────────────┐  │
│        （仅映射他人拥有的在线隧道）│◀═══════════╪══│ 管理员/玩家会话   │◀─▶│ 管理员/玩家会话…  │  │
│        成员客户端（exe）          │  每人一条  │  │ 自有隧道=所有者   │   │ 自有隧道=所有者   │  │
└──────────────────────────────────┘  QUIC      │  └──────────────────┘   └───────────────────┘  │
                                                 └───────────────────────────────────────────────┘
```

- **控制流**（客户端打开的第一条 QUIC 双向流）承载 JSON 控制帧：认证、网络创建/打开/删除、资料、成员角色、邀请码、隧道 CRUD/启停/锁定/解锁、事件。
- **TCP 中继**：请求者本地连入回环监听 → 在自有 QUIC 连接上新开双向流，首帧 `STREAM_HELLO{network_id, service_id, protocol:"tcp"}`，之后是原始字节；服务端在**隧道所有者**的 QUIC 连接上开一条流（同格式前导）并桥接；所有者拨号 `127.0.0.1:<本地登记 local_port>`。流重置错误码（`0x2001–0x200C`）逐跳传播（如 `TUNNEL_LOCKED`、`QUOTA_DISABLED`、`GUEST_RETAINED`、`OWNER_OFFLINE`、`LOCAL_CONNECT_FAILED`）。
- **UDP 中继**：每个请求者本地来源维护 flow → 分片成 QUIC DATAGRAM（头 40 字节，版本 2）；服务端校验后把 `flow_id` 改写为所有者连接内唯一的 `route_id`（不同所有者互不相通）并逐包转发（不重组）；所有者重组后发往 `127.0.0.1:<local_port>`，回复沿原 `route_id` 返回，服务端再改回请求者的 `flow_id`；不可路由/伪造/超限的数据报静默丢弃。

更详细的组件职责、持久化网络状态机、角色/邀请/指纹/锁定语义、多所有者中继与已知取舍见 [`docs/architecture.md`](docs/architecture.md) 与 [`docs/protocol.md`](docs/protocol.md)。

## 快速开始

### 第 1 步：部署中继服务端（房主或组织者）

准备一台有公网 IP 的 Linux 小主机（VPS 或家里的独立小主机均可），开放一个 **UDP** 端口（原生/systemd 默认 443；Docker Compose 模板默认 **8443/udp**；不需要 TCP、不需要域名或证书）。然后二选一：

- **Docker / Compose**：[`docs/deploy-docker.md`](docs/deploy-docker.md)（默认 **8443/udp** 高位端口、非 root 且不保留任何 capability；`init` 必须带 `--listen 0.0.0.0:8443`；Linux 推荐 `network_mode: host`，避免端口发布绕过宿主防火墙与丢失真实客户端 IP）。v0.2.4 保持该方案不变，Dockerfile 默认 `ARG VERSION=0.2.4`。
- **systemd 二进制安装**：[`docs/deploy-systemd.md`](docs/deploy-systemd.md)（默认仍为 **443/udp**，由 systemd 的 `CAP_NET_BIND_SERVICE` ambient capability 绑定；非 root 专用用户、只读系统目录、仅数据目录可写）。

> 部署模板与验证边界（如实说明）：`deploy/` 下的 Dockerfile（`ARG VERSION=0.2.4`）、compose、systemd unit 与 `deploy/server.example.json`（v2）随仓库提供，并在 Windows 开发机上通过仓库静态断言与 QA 静态审查（`tests/` 的 `TestQA10_DeployStaticReview`、`server/deploy_test.go`）。v0.2.4 仅升级版本元数据（服务端/Dockerfile/CI `0.2.4`、客户端/CLI `2.0.4`、桌面 `0.2.4` 并重建编入 client `2.0.4` 的 exe），**服务端产品代码、客户端/桌面运行逻辑、协议与加固模板均未变**；`tests/` 的端口分配器与同步屏障强化见下文验证摘要。**外部 v0.2.3 复测已交回**：A3 完整 `-race` 8/8、定向压力全过、LN-R022-01 closed；B1–B4/C1–C4 实机 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；唯一阻断为 LN-R023-01（QA04 `-count=200` 1 次夹具端口冲突），已在本版修复。**v0.2.4 自身的外部独立 Linux A5 长压、完整 `-race` 回归与 Docker/systemd 0.2.4 冒烟尚未执行**；本机独立 QA（`t5`）在 Windows 原生（非 `-race`）与 WSL2 Ubuntu 24.04（20 vCPU）真实 Linux `-race` 范围内 PASS：Windows QA04 `-count=300/500` PASS、`TestPortAllocator*` 回归 PASS；WSL2 最终无 `.git` 副本单进程顺序 3× QA04 `-count=500` 全 PASS（0 FAIL / 0 PORT_CONFLICT / 0 bind 错误 / 0 8s 超时）、全量 `tests -count=2 -shuffle=on` 与全量 `-race ./tests/ -count=1`（0 DATA RACE）PASS。这些是本机/WSL2 证据，不能替代外部独立主机；请按 [`docs/server-retest-v0.2.4.md`](docs/server-retest-v0.2.4.md) 复测（A5 最高优先、A3 多轮完整 `-race` 回归、B/C 0.2.4 冒烟；D 公网可达性仍需真实云测试机+第二台外网主机）。首次部署请按对应文档逐步验证：`healthcheck`、`ss -lunp` 只看到预期的 UDP 监听（Docker 默认 8443）、从外网测试该 UDP 端口可达。

两种方式的第一步都是执行 `gamelink-server init`：生成建房密钥（形如 `glhost_...`，**明文只在终端输出一次**）、自签名服务端证书与服务端配置（`version: 2`）。请立即把建房密钥离线保存，并记下 `init` 打印的**证书指纹**（64 位十六进制）。服务端配置只保存派生公钥，之后无法从服务端找回建房密钥。

- **从 v0.1.x 升级不是原地兼容**：v0.2.x（自 v0.2.0 起，当前 v0.2.4）服务端会明确拒绝 `version: 1` 的配置与 `state_file`（不迁移、不覆盖旧文件）。请备份旧配置/证书/状态后归档，使用上方全新 `init`（Docker 带 `--listen 0.0.0.0:8443`）生成新的建房密钥、证书与公钥，清空/移走旧 `state.json` 后启动全新空状态。旧建房密钥、旧证书、旧网络/成员/邀请/封禁记录均不保留。详见[从 v0.1.x 升级](#从-v01x-升级到-v024不兼容全新初始化)。**已在 v0.2.0、v0.2.1、v0.2.2 或 v0.2.3 的用户不需要这一步**：v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 是保数据的补丁升级。

### 第 2 步：房主创建网络并生成邀请码

1. 运行 `GameLink.exe`，打开侧边栏「设置」→「中继服务器与建房密钥」→ 添加服务器：填写**服务器地址**（原生/systemd 默认 443，例如 `relay.example.com:443`；Docker Compose 模板默认 8443，例如 `relay.example.com:8443` 或 `<YOUR_SERVER_IP>:8443`；省略端口时默认 443，所以 Docker 部署必须写明 `:8443`）与**建房密钥**（`glhost_...` 共 59 字符；保存后界面只显示掩码 `glhost_••••<末4位>`）。建房密钥经 Windows DPAPI 加密保存到 `secrets.dat`，不进入普通配置或日志。
2. 新添加的服务器显示「尚未固定指纹」。点「验证指纹」——客户端只做 TLS 握手探测、不发送任何凭据；弹出「确认服务器指纹」对话框显示完整 SHA-256。与 `gamelink-server init` 输出（或当前 v0.2.4 新建的服务器）核对一致后点「确认并固定指纹」；不一致请取消并检查。未固定指纹的服务器不能用于创建网络。
3. 在「网络 / 隧道」页右上角点「创建网络」并命名，选择已固定指纹的服务器与**首枚邀请码时长**（1 日 / 3 日 / 7 日 / 长期）。客户端分配独立 `127.77.x.y` 回环地址、在服务端创建**持久化网络**（`NETWORK_CREATE`）并生成你自己的首张邀请码；任一步失败会回滚，不留孤儿网络。网络创建后即持久存在，关闭客户端只是离线。
4. 在网络卡片的「隧道」区域点「添加隧道」：名称、协议（TCP/UDP）、本地目标端口 `local_port`、对外端口 `external_port`。同一网络内 `(协议, external_port)` 对所有所有者全局唯一（TCP 与 UDP 可共用同号）；`local_port` 只在所有者本机有意义。**建议 `external_port` 避开操作系统临时端口范围**（Linux 默认 `32768–60999`、Windows 默认 `49152–65535`），优先使用 `8443`/`443` 等固定低位端口或 `20000–29999` 等非临时范围（原因与处置见「[已知限制](#已知限制)」中的 LN-R023-02）。在线时立即下发；离线时只保存本地、下次上线对账。删除隧道需二次确认。
5. 在「邀请码」区域（「我的邀请码」）：房主/管理员选择时长「1 日 / 3 日 / 7 日 / 长期」→ 生成/更换 →「复制邀请码」私聊发给朋友。**每个身份同一时刻只有一张有效邀请码**，再次生成会立即替换并作废旧码；也可以「撤销」自己的当前邀请码。网络离线时不能生成/更换邀请码，但仍可复制当前邀请码。页面下方的邀请记录表只显示元数据（创建者、时长、创建/过期时间、状态：有效/已替换/已撤销/已过期/已失效 + 原因），按角色可见范围过滤，**任何人的邀请密钥明文/哈希都不会显示给他人**。
6. 朋友导入后先成为**访客**并出现在成员列表（昵称/设备名双层显示、角色徽标、在线/离线、加入时间、最近在线）。在成员列表可以按自己的权限调整角色或点「移出」：
   - 房主可把任意成员设为管理员/玩家/访客；管理员只能把玩家改为访客或把访客改为玩家；不能授予管理员，也不能管理管理员/房主。
   - 角色变更会立即让该成员自己的有效邀请码失效（`invalid/role_changed`）；降为玩家/访客的隧道后果见上文核心特性与确认弹窗。
   - 「移出」即踢出：**永久拉黑该设备指纹**、删除其全部隧道、作废其创建的全部有效邀请码、立即断开连接，不可撤销；被移出成员用任何新邀请码再加入都会得到 `DEVICE_BANNED`（旧记录不占用成员名额，但拉黑保留到删除网络）。确认弹窗会逐条说明后果。
7. 对成员/他人的隧道，按权限显示状态与操作：在线 / 管理员锁定 / 房主锁定 / 配额禁用 / 访客保留 / 所有者停用 / 所有者离线。所有者可编辑/启停/删除自己的非保留隧道；管理员可锁定/解锁（仅 admin 级）/删除玩家隧道；房主可锁定任意管理员/玩家隧道（可把 admin 锁升级为 host 锁）、解锁任意级别、删除任意隧道；**管理员对他人隧道没有参数编辑或启停入口**。被锁定/配额禁用的自有隧道仍可停用、改参数或删除，但启用一侧被禁用并说明原因。
8. 「设置」→「个人资料」可设置全局昵称（≤16 列）并查看只读设备名；「启动时自动连接已启用的网络」与「关闭主窗口时」（每次询问 / 最小化到托盘 / 直接退出）在本机 `desktop.json` 持久化；「数据与安全」显示凭据存储/内存日志/回环/版本说明；「日志」页展示真实连接/重连/角色/邀请/锁定/踢出/删除/托盘切换等事件（内存最多 500 条，可按级别/范围/关键词筛选、复制、清空）；「关于」页显示版本/运行时/存储说明，可复制诊断信息。
9. 房主可以在网络卡片显式「删除网络」（永久删除）：所有在线成员立即断开并进入终态 `NETWORK_DELETED`，全部隧道、邀请记录与指纹封禁一并清除，端口与配额释放。**关闭客户端/点网络开关停止只是离线，不会删除远端网络。**

### 第 3 步：成员导入邀请码并联机

1. 运行 `GameLink.exe`，在「网络 / 隧道」页右上角点「导入邀请码」，粘贴房主/管理员/玩家发来的 `GLI2-...` 长字符串（换行、空格、大小写不敏感）。旧版 `GLI1-...` 会被明确拒绝（不兼容，请向对方索取新的 `GLI2` 码）。
2. 客户端解码校验后按邀请码内的地址与证书指纹固定拨号，生成本机设备种子并上报**本机设备指纹哈希**、只读设备名与当前昵称，以**访客**身份加入网络（或在已有有效身份时恢复）；随后在 `127.77.x.y` 上为网络内**他人拥有的在线隧道**建立回环监听（房主、管理员、玩家拥有的都映射；自己拥有的隧道不在本机映射）。
3. 网络卡片显示可点击复制的回环连接地址 `127.77.x.y:external_port` 与状态；房主离线时状态显示「房主离线」，房主隧道不可用，但管理员/玩家自建的在线隧道仍可访问。部分端口监听失败会告警并自动重试。若所有者重连/重启后某条映射持续不可用且客户端 `ListenErrors` 含 `address already in use`，请检查 `external_port` 是否落在系统临时端口范围（LN-R023-02），可按「已知限制」处置：重启请求者客户端释放端口或更换 `external_port`。
4. 在游戏里以直连/添加服务器方式填写该地址与端口。不需要管理员权限，不需要改路由器或防火墙入站规则；邀请码过期不会断开已加入的设备身份。房主/管理员调整你的角色后权限实时生效（访客→玩家可自建隧道并生成自己的 10 分钟邀请码；管理员有更多管理入口）。
5. 被移出、网络被删除或指纹变化后会进入终态并停止自动重连（界面 toast + 日志说明原因）；普通断线/服务端重启会自动退避重连并恢复身份、角色与隧道。

> 服务端与客户端核心的命令行参数以 `gamelink-server --help`、`gamelink-client --help` 为准；核对后的命令见 [deploy-systemd.md](docs/deploy-systemd.md)、[deploy-docker.md](docs/deploy-docker.md) 与 [development.md](docs/development.md)。

## 角色与权限（服务端强制）

角色为协议整数 `1..4`；房主不是成员记录（在快照 `host` 中），任何成员都不能被设为房主。所有权限在服务端校验，客户端/界面预检只用于提前提示；好处是即使修改客户端也无法越权。完整规范见 [`docs/protocol.md`](docs/protocol.md)。

| 能力 | 房主（1） | 管理员（2） | 玩家（3） | 访客（4） |
|---|---|---|---|---|
| 创建/打开/显式删除网络 | ✅ 本房主网络 | ❌ | ❌ | ❌ |
| 修改自己的昵称/资料 | ✅ | ✅ | ✅ | ✅ |
| 创建/替换自己的邀请码 | ✅ 1日/3日/7日/长期 | ✅ 1日/3日/7日/长期 | ✅ **固定 600 秒** | ❌ |
| 查看邀请记录 | 全部 | 自己 + 当前玩家/访客成员的记录 | 仅自己 | 仅自己（通常为空） |
| 撤销邀请码 | 任意可见且 active | 可见范围内且 active | 仅自己的且 active | ❌ |
| 修改成员角色 | 任意成员 → 管理员/玩家/访客 | 仅玩家 ↔ 访客 | ❌ | ❌ |
| 移出（踢出）成员 | 任意成员 | 仅玩家/访客 | ❌ | ❌ |
| 创建自己的隧道 | ✅ | ✅ | ✅ 最多 2 条（配额） | ❌ |
| 编辑参数/启停自己的隧道 | ✅（访客保留除外） | ✅（同左） | ✅（同左） | ❌（访客保留仅可删除） |
| 删除隧道 | 任意 | 自己的 + 玩家/访客的 | 仅自己的 | 仅自己保留的（若有） |
| 锁定隧道 | 管理员/玩家拥有的（`host` 级，可升级 admin 锁） | 仅玩家拥有的（`admin` 级） | ❌ | ❌ |
| 解锁 | 任意级别 | 仅 `admin` 级 | ❌ | ❌ |
| 作为请求者访问非自有在线隧道 | ✅ | ✅ | ✅ | ✅ |

补充规则：

- **被锁定/配额禁用的隧道**：所有者仍可停用（`enabled=false`）、修改参数或删除；启用会被拒（`TUNNEL_LOCKED` 优先于 `QUOTA_EXCEEDED`）。锁不改变 `enabled`；解锁不会自动恢复之前被回收的连接，若 `enabled=true`、无配额禁用且所有者在线则隧道重新上线。
- **玩家配额**：自有隧道按创建时间倒序（同秒按 `service_id` 字符串倒序）取最新 2 条免配额；更早的标记 `quota_disabled=true` 强制离线。管理员被降为玩家时原本启用的最新 2 条保持在线；超额者保留原 `enabled` 但离线；启用超额者或创建超额隧道返回 `QUOTA_EXCEEDED`；删除隧道使自有总数 ≤2 后自动重算，满足条件者恢复上线。
- **访客保留**：成员降为访客 → 其全部自有隧道 `guest_retained=true`、强制 `enabled=false`、`quota_disabled=false`，锁保留；一切启停/改参数请求（含停用）均返回 `TUNNEL_RETAINED`，只能删除；访客可删除自己保留的隧道；房主/管理员可删除访客保留隧道但不能锁它。访客升回玩家后不自动启用，需本人重新启用。
- **邀请失效**：任何实际角色变更使目标自己的 active 邀请码 `invalid/role_changed`；被移出成员创建的全部 active 邀请码 `invalid/inviter_removed`。已经通过这些邀请码加入的成员不受影响。同角色 no-op 不失效、不递增 `revision`。每网络邀请历史最多 128 条，超出仅淘汰最旧的终态记录（active 永不淘汰）。

<a name="从-v01x-升级到-v022不兼容全新初始化"></a>
<a name="从-v01x-升级到-v023不兼容全新初始化"></a>
<a name="从-v01x-升级到-v024不兼容全新初始化"></a>

## 从 v0.1.x 升级到 v0.2.4（不兼容，全新初始化）

**已在 v0.2.0、v0.2.1、v0.2.2 或 v0.2.3 的用户：不要按下面的全新初始化步骤操作。** v0.2.4 是测试可靠性补丁：协议、数据格式、端口与证书/建房密钥均不变，服务端产品代码与 v0.2.3 相同（仅版本字符串），客户端与桌面仅版本元数据/文案变化。先备份，然后把服务端（Docker 镜像或 systemd 二进制）与所有客户端（Windows `GameLink.exe`、CLI `gamelink-client` 2.0.4）一起换成 0.2.4 / CLI 2.0.4 / 桌面 0.2.4，保留原 v2 配置、证书/私钥、`state_file` 与客户端数据；沿用原证书则指纹不变，网络/角色/隧道/邀请/封禁延续，无需重新分发仍有效的邀请码。Docker 按 [`docs/deploy-docker.md`](docs/deploy-docker.md) 第 10.3 节原地替换并保留卷；systemd 按 [`docs/deploy-systemd.md`](docs/deploy-systemd.md) 第 10.3 节替换二进制并保留 `/etc/gamelink` 与 `/var/lib/gamelink/state.json`。完整说明见 [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md)。**保数据升级的外部实测依据**：v0.2.3 外部 Linux 复测已完成 **B4 Docker v0.2.0→v0.2.3** 与 **C-upgrade systemd v0.2.0→v0.2.3**（真实旧镜像/旧二进制生成旧数据后保留卷或 `/etc/gamelink` 与 `state.json` 替换，不重新 `init`；原网络/成员/角色/邀请历史/隧道保留、旧有效邀请码以独立指纹导入为访客、state v2 无明文，全部 PASS）。v0.2.4 服务端产品代码与 v0.2.3 相同、数据格式未变，继承该兼容性；v0.2.4 自身的 B4/C-upgrade v0.2.0→v0.2.4 为可选抽检（若随包附带 v0.2.0 兼容输入），已无必跑升级缺口。

**从 v0.1.x 升级不是热升级**：`gamelink/2` 的 ALPN、域分离标签、邀请码格式（`GLI2`）、配置 `version: 2`、状态 `version: 2`、DPAPI 容器（`GLDPAPI2`）全部与 v0.1.x 不同（该兼容边界自 v0.2.0 引入，v0.2.1、v0.2.2、v0.2.3 与 v0.2.4 沿用）。**服务端与所有客户端必须一起升级**；混合版本无法握手或会被拒绝版本。以下步骤用当前 v0.2.4 二进制执行，与 v0.2.3/v0.2.2/v0.2.1/v0.2.0 的全新初始化要求相同。

**服务端（Docker 与 systemd 相同原则）**

1. 停止旧服务并**完整备份**旧数据：`server.json`、证书/私钥、`state_file`（v1）以及旧建房密钥的离线备份。旧数据只用于审计/回滚到 v0.1.x，v0.2.x 不读取它。
2. 归档并移走旧的 `server.json`、`certs/` 与 `state_file`（或把旧 `state_file` 改名保留，但不要把路径继续指向 v1 文件）。v0.2.x 启动时若遇到 v1 配置/状态会明确报错并**拒绝启动且不覆盖旧文件**；`init` 遇到已存在目标也默认拒绝（除非 `--force`，它只重建配置/证书/私钥，**不清理旧 `state_file`**）。
3. 使用 v0.2.4 二进制**全新 `init`**（不要用旧配置/旧证书）：Docker 必须 `init --listen 0.0.0.0:8443`；systemd 用 `--listen 0.0.0.0:443` 与原生 v2 路径。保存**新**建房密钥（`glhost_...`，仅显示一次）与新证书指纹。旧建房密钥/证书**不保留**：v2 派生规则不同，旧密钥无法认证新服务端，旧证书也不会被沿用。
4. 启动并验证 `version` 输出 `gamelink-server 0.2.4 (protocol v2)`、`healthcheck` 成功、只监听预期的 UDP 端口、`state_file` 为 v2（首次状态变更后生成）。
5. 旧网络/成员/邀请/封禁记录**不迁移**：当前 v0.2.4 以全新空状态开始，需要房主重新创建网络、重新添加隧道、重新生成 `GLI2` 邀请码。Docker 默认端口仍是 8443/udp、systemd 仍默认 443/udp（v0.1.1 的端口方案不变，v0.2.2、v0.2.3 与 v0.2.4 亦未改动）。

**Windows 客户端**

1. 备份后**清空旧数据目录**（默认 `%APPDATA%\GameLink`，或你设置的 `GAMELINK_DATA_DIR`），或改用新的隔离数据目录。v0.2.x 会明确拒绝 v1 `config.json` 与旧 `GLDPAPI1` 密文，不迁移旧服务器、旧网络、旧设备种子或旧邀请码。
2. 用 v0.2.4 的 `GameLink.exe` 重新添加服务器（新地址/端口、**新**建房密钥）→ 验证并固定**新**指纹 → 创建网络/添加隧道 → 生成 `GLI2` 邀请码分发。成员重新导入 `GLI2` 邀请码（一律先为访客），由房主/管理员按需调整角色；旧 `GLI1` 码无效。
3. 旧设备身份（v1 设备种子/成员 ID）、旧 `state.json` 与旧邀请码明文不沿用；被移出/拉黑记录也随旧状态作废。升级前如需保留 v0.1.x 的占位/备份，请离线归档，不要放回 v0.2.4 数据目录。

更详细的兼容性矩阵、产物与验证证据见 [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md) 与 [`docs/release.md`](docs/release.md)；v0.2.3、v0.2.2、v0.2.1 与 v0.2.0 的发布说明作为历史归档于 [`docs/release-v0.2.3.md`](docs/release-v0.2.3.md)、[`docs/release-v0.2.2.md`](docs/release-v0.2.2.md)、[`docs/release-v0.2.1.md`](docs/release-v0.2.1.md)、[`docs/release-v0.2.0.md`](docs/release-v0.2.0.md)。升级后核对服务端 `gamelink-server 0.2.4 (protocol v2)`、CLI `gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)`、桌面「关于」`0.2.4`。

## Windows 单 exe 使用流程

图形客户端是单个可执行文件 `GameLink.exe`：仓库根 `dist/GameLink.exe`（Wails 原始输出 `desktop/build/bin/GameLink.exe`，两者内容一致），两者均被 `.gitignore` 忽略，作为 Release 附件/发布归档单独分发。**v0.2.4 发布候选**由 `desktop/scripts/build.ps1` 实测构建（`t4/desktop-v024`，版本元数据升到 `0.2.4`，经本地 `replace ../` 编入 client `2.0.4`；桌面仅版本元数据/文案/测试期望变化，功能行为与 v0.2.3 相同）：**15,796,736 字节（约 15.06 MB）**，SHA-256 **`f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`**，PE `FileVersion`/`ProductVersion=0.2.4`（固定版本 `0.2.4.0`）、`FileDescription=Game Link（鸽链）桌面客户端`、`ProductName=Game Link（鸽链）`；`dist` 与 `desktop/build/bin` 同哈希同 mtime `2026-12-25 19:57:47`（+08:00）。独立 QA（`t5`）与 `t7/release-v024` 只读复核了大小、哈希与 PE 版本（两处一致、未重建/未启动 exe），`t7` 已清理 `dist/` 旧 v0.2.3 文件，当前 `dist/` 仅此候选；最终校验值以冻结后 Release 附件随附的 `SHA256SUMS` 与实际文件为准（captain 尚未冻结归档/校验）。**历史 v0.2.3 产物**为 15,796,736 字节 / SHA-256 `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`（PE `0.2.3`/`0.2.3.0`），仅作历史记录，**不是 v0.2.4 校验值**（v0.2.3 与 v0.2.4 大小相同但哈希不同，必须用新 SHA-256 校验）；**历史 v0.2.2 产物**为 15,794,176 字节 / SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`（PE `0.2.2`/`0.2.2.0`）；**历史 v0.2.1 产物**为 15,794,176 字节 / SHA-256 `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`（PE `0.2.1`/`0.2.1.0`）；**历史 v0.2.0 产物**为 15,782,400 字节 / SHA-256 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`（PE `0.2.0`/`0.2.0.0`）；v0.1.1（15,242,752 字节，`a456476f…2bb748`）与 v0.1.0（`e7cef248…ebdf90`）同样仅作历史，见 [`docs/release-v0.2.3.md`](docs/release-v0.2.3.md)、[`docs/release-v0.2.2.md`](docs/release-v0.2.2.md)、[`docs/release-v0.2.1.md`](docs/release-v0.2.1.md)、[`docs/release-v0.2.0.md`](docs/release-v0.2.0.md)、[`docs/release-v0.1.1.md`](docs/release-v0.1.1.md)、[`docs/release-v0.1.0.md`](docs/release-v0.1.0.md)。单个 exe 内嵌前端与图标，不需要随附 DLL/资源目录，也没有安装器；不安装驱动、不创建虚拟网卡、不写路由表，普通用户权限即可，不需要管理员。

**运行要求**：Windows 10 2004 (19041) 及以上，或 Windows 11 x64；需要 Microsoft Edge WebView2 Runtime（Windows 11 通常自带；旧版 Windows 10 若缺失，请从 Microsoft 官方渠道安装）。exe 未做代码签名，首次运行可能触发 Windows SmartScreen「未知发布者」提示——本文不承诺无安全警告，请核对来源与发布页的 SHA-256 校验值后自行决定是否运行。

**从源码构建**（需要 Node 22+ 与 npm；先在仓库根准备 `.tools` 工具链）：

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File desktop/scripts/build.ps1
```

脚本会在缺少 Wails CLI 时自动把 `wails@v2.17.4` 安装到 `.tools/bin`，然后执行 `npm ci` → 前端 `tsc --noEmit && vite build` → `wails build windows/amd64 production` → 复制产物到 `dist/GameLink.exe`；可用 `-SkipInstall`、`-SkipFrontend`、`-NoDistCopy` 跳过相应步骤。前端独立构建/预览、`wails dev` 热重载与桌面质量门见 [development.md](docs/development.md) 第 6 节；界面功能、截图与交接细节见 [`desktop/README.md`](desktop/README.md)（由桌面工程师维护）。

**真实模式与数据（v0.2.4）**

- 桌面后端 `desktop/live_backend.go` 已接入真实 `client.Manager` v2（`gamelink/2`）：服务器管理、建房/自建隧道/多所有者中继、角色/成员/邀请、昵称同步、托盘批量开关、真实退出与重启恢复全部走真实核心；exe 运行路径没有演示数据、演示横幅或「重置演示数据」。生产前端构建经编译期开关裁剪了 TS Mock 与演示种子；浏览器 `npm run dev` 仍会使用前端 TS Mock（界面设计预览/前端测试，不代表真实核心行为）。
- 数据目录默认 `%APPDATA%\GameLink`（`client.DefaultDataDir()`，当前用户 Roaming 配置目录下的 `GameLink`；首次启动按需创建），可用环境变量 `GAMELINK_DATA_DIR` 覆盖（隔离测试/便携运行；指向不受信任目录时请自行确保权限，核心以 `0700` 创建）。目录内：
  - `secrets.dat`：建房密钥、自己的邀请密钥明文、各网络设备种子；Windows 下为 `GLDPAPI2` 前缀 + DPAPI `CryptProtectData`（当前用户作用域 + 应用固定 entropy）密文，无明文；v1 的 `GLDPAPI1` 密文不兼容。
  - `config.json`（`version: 2`，非敏感）：全局昵称、服务器地址/已固定指纹/备注、网络档案（角色、成员 ID/当前角色、本机设备指纹**哈希**、只读设备名、回环地址、自建隧道登记、自己的邀请摘要）。不含密钥明文，但含设备指纹哈希与元数据，请限制为本机用户可读。
  - `state.json`（`version: 2`，客户端私有）：终态标记（如 `KICKED`/`FINGERPRINT_CHANGED`/`NETWORK_DELETED`/`REPLACED`）与采集失败时的回退设备名；该文件损坏时按实现容忍为空默认（服务端 `state_file` 则是严格拒绝损坏/v1 文件）。
  - `desktop.json`：桌面壳层偏好（`closeBehavior`=ask/tray/quit、`autoConnect`），原子写入；不含昵称/设备名/密钥。
  - 日志仅保存在桌面后端内存（最多 500 条，重启清空，不落盘、不上传）。
- **验证状态（如实说明）**：v0.2.4 为测试可靠性补丁，桌面/客户端功能行为相对 v0.2.3 无变化（仅版本元数据/文案/测试期望与重建 exe）。自动化证据为真实核心的 App 绑定级 Go 集成测试（`desktop/integration_v2_test.go`：自构建并启动真实 `gamelink-server` v2 子进程 + 真实 `client.Manager` v2，经 App 绑定层覆盖服务器 TOFU、建房、邀请替换/撤销、访客/玩家/管理员/房主角色矩阵与越权拒绝、玩家配额/端口冲突、管理员锁/房主锁升级/解锁/删除恢复、多所有者中继、托盘批量开关不绕过、昵称同步、踢出拉黑、网络删除、真实退出释放与同目录重启恢复自动上线；`desktop/invite_sync_ln002_test.go`（v0.2.1 引入）：管理员生成/替换邀请码并真实退出重启后，`WaitReady` 返回立即读取桌面快照即含 replaced+active 完整历史、不含房主记录、当前 GLI2 明文恢复；首份 online `state-changed` 推送同样完整；降为玩家后仅自己历史且明文清除）以及 `desktop/scripts/check.ps1`（前端 typecheck、vitest 7 文件 67 用例、生产构建 `index-ChNllan4.js` 361.58 kB、Go gofmt/vet/test；桌面 Go 无缓存测试 **22 个顶层 + 3 个子测试 PASS**，含 3 个真实 `gamelink-server 0.2.4` 子进程 + `client.Manager 2.0.4` 集成与 shell 13 用例，`Boot.About.Version=="0.2.4"`）；独立 QA 报告为 [`tests/QA-REPORT.md`](tests/QA-REPORT.md) §12（v0.2.4 范围 PASS：Windows 本机可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围；`tests` 44 个顶层测试，Windows `tests -count=2 -shuffle=on` PASS 128.423s，WSL2 全量 `go test -race ./tests/ -count=1` PASS 37.738s、0 DATA RACE；QA04 Windows `-count=300` PASS 114.508s、`-count=500` PASS 199.691s；WSL2 最终无 `.git` 副本单进程顺序 3×`-count=500` 全 PASS；详见 QA 报告 §12.4）。**真实桌面窗口（WebView2 渲染、通知区图标与真实鼠标点击/右键菜单、关闭询问弹窗、最小化到托盘、OS 关机/注销）未完成自动化验证**，需在可交互的桌面会话人工按 [`desktop/README.md`](desktop/README.md) 第 7 节复核；本章「人工复核清单」与 [`docs/server-retest-v0.2.4.md`](docs/server-retest-v0.2.4.md) 阶段 W 也列出要点（v0.2.4 exe 未启动）。

```text
运行 GameLink.exe ─┬─ 房主：设置 → 添加服务器（地址 + 建房密钥）→ 验证指纹 → 确认并固定 → 创建网络（选首枚邀请时长）
                   │                                            ├─ 添加隧道（TCP/UDP、local_port、external_port）
                   │                                            ├─ 我的邀请码：生成/更换 → 复制 GLI2 邀请码发给朋友
                   │                                            └─ 成员：设管理员/玩家/访客或移出；隧道：锁定/解锁/删除
                   └─ 成员：导入 GLI2 邀请码（先为访客）→ 自动映射他人拥有的在线隧道 → 复制 127.77.x.y:external_port 进游戏直连
                            被设为玩家后可「添加隧道」（≤2 条）并生成自己的 600 秒邀请码；管理员可管理玩家/访客并锁定玩家隧道
```

**Windows 人工复核清单（发布候选 exe，建议在可交互桌面会话执行）**

1. 以隔离数据目录启动 `dist/GameLink.exe`（例如 `$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-portable'`）：出现 WebView2 主窗口、无网络时显示真实空态；通知区出现 Game Link 图标。
2. 托盘：左键单击/双击恢复/显示主窗口；右键出现「显示主窗口 / 开启所有隧道 或 关闭所有隧道（无自有可操作隧道时置灰）/ 退出 Game Link」；在真实联机中验证动态文案、置灰与「部分跳过/失败」摘要，确认锁/配额/访客保留不会被托盘绕过。
3. 关闭行为「每次询问」：点 X 弹询问框，默认焦点「最小化到托盘」；Esc 或点「最小化到托盘」隐藏窗口，进程/连接/隧道仍运行；再次点 X 仍弹窗；勾选「不再询问，记住我的选择」+「关闭客户端」后进程退出、托盘图标消失，偏好变为「直接退出」，重启后仍生效。
4. 分别设为「最小化到托盘」「直接退出」后点 X：前者隐藏不退出，后者直接退出不弹窗；托盘「退出 Game Link」始终直退不二次确认；「启动时自动连接已启用的网络」关闭/开启后重启行为符合预期（终态网络不自动连）。
5. 真实联机：`gamelink-server` 0.2.4 init → 客户端添加服务器/探测并核对指纹（与管理端输出一致）→ 创建网络 → 第二客户端导入 `GLI2` 为访客 → 设置角色 → 各自建隧道/锁定/配额/托盘切换 → 移出/删除网络；核对界面提示、toast 与日志，以及被移出客户端进入终态且无法用新码重新加入。添加隧道时建议 `external_port` 避开系统临时端口范围（如用 `20000–29999` 或 `8443`/`443` 等固定端口，见「已知限制」LN-R023-02）。重点复核继承自 v0.2.3 的 UDP 重连恢复（LN-R022-01）：玩家/管理员自建 UDP 隧道，所有者真实退出并用同一数据目录重开客户端后，请求者一旦看到隧道恢复在线就立即发送 UDP，应正常回显且后续包与 TCP 同样可用；若所有者重连后映射持续不可用，查看客户端 `ListenErrors` 是否含 `address already in use`，可重启请求者或更换 `external_port`。另复核 LN-002（v0.2.1 修复）：管理员/玩家在生成/替换邀请码、真实退出并用同一数据目录重启后，首屏「邀请码」记录立即含完整历史（`replaced`/`invalid/role_changed`/`active`），无需等待刷新；管理员不含房主记录，玩家仅自己历史，降为玩家后旧码明文清除。
6. 偏好为「每次询问/最小化到托盘」时执行 Windows 关机或注销：应用直接退出，不弹询问框、不阻止关机；任务栏最小化按钮仍是普通最小化（与隐藏到托盘不同）。
7. 核对「关于」页版本为 `0.2.4`、`gamelink/2`，以及 exe 的 SHA-256 与发布页/随附 `SHA256SUMS` 一致（v0.2.4 候选：15,796,736 字节 / `f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca` / PE `0.2.4` 固定 `0.2.4.0`）。

## 安全提示（使用前请读）

Game Link 的设计目标是「受信任的小圈子自建中继」，请如实理解它的边界（完整内容见 [`docs/security.md`](docs/security.md)）：

- **中继服务端能看到明文中继内容。** TLS 1.3 只保护「客户端 ↔ 服务端」两段链路，并用证书指纹固定抵御路径上的窃听与中间人；所有者与请求者之间没有端到端加密，服务端不是透明管道。只在你自己或信任的人部署的服务端上使用；不要中继你不愿让运营者看到的内容。
- **邀请码是持有即凭证，但每人独立、可撤销。** 拿到某张有效邀请码的人，在有效期内、成员上限内可以以新设备加入为**访客**并访问网络内他人拥有的在线隧道；仅凭邀请码不能建隧道、不能分享邀请码、不能管理成员，需要房主/管理员事后授予角色。请走私聊/当面渠道，不要发公开群、截图或仓库。
- **邀请码过期不会移除已加入成员。** 过期只阻止新设备加入；已加入设备凭设备身份继续使用。过期也不影响该邀请者重新生成新码。
- **被移出 = 该设备指纹在该网络永久拉黑。** 立即断开、删除其全部隧道、作废其创建的有效邀请码；被拉黑指纹无法再用任何邀请码加入或恢复该网络，**重新生成/更换其他邀请码不会解除拉黑**；只有房主删除网络才清除。被移出者若换一台新设备（新指纹）并拿到有效邀请码仍可加入为访客，因此不要把新码发给不受欢迎的人。设备指纹由客户端自行计算并上报，**不是硬件认证**：修改过的客户端或复制/伪造指纹可以绕过拉黑（见安全文档）。
- **旧邀请码泄露的处置**：撤销或替换泄露的那张邀请码即可使其对新加入失效，其他成员的邀请不受影响；不需要重置所有邀请码。若怀疑某台设备不怀好意，移出它以拉黑其指纹；若怀疑房主电脑/建房密钥泄露，轮换建房密钥并视情况 `init --force` 重签证书（新指纹、重新分发邀请码）。
- **建房密钥是房主的最高权限凭证。** `gamelink-server init` 只显示一次，服务端只保存派生公钥，丢失不可找回；泄露即等于把该服务端上全部网络的房主能力交给对方。请离线妥善保管；泄露后用 `init --rotate-host-key --config <配置>` 只轮换房主公钥（保留证书/指纹、网络/成员/邀请/隧道与拉黑记录），或怀疑服务器整体失守时 `init --force` 后清空状态重新开始。
- **管理员不是第二房主。** 管理员只能管理玩家/访客、锁定/删除玩家隧道、解除管理员级锁，不能管理管理员/房主、不能授予管理员、不能删除网络；所有限制由服务端强制。没有 2FA、多房主或加入审批；每台服务端只有一个房主主体。
- **设备指纹隐私**：客户端只上送/保存/显示不可逆哈希，原始 `MachineGuid`/SMBIOS UUID/卷序列号不落盘、不写日志、不上送；哈希本身会出现在客户端 `config.json` 与服务端成员/封禁记录中。指纹用于区分设备/执行拉黑，不是匿名机制，也不证明“这台设备由谁使用”。
- **按最小权限运行服务端。** 非 root、只读根文件系统、仅开放 UDP 端口、保护配置/证书/私钥/状态文件、不在日志中记录密钥或负载；使用 Docker 时注意端口发布可能绕过 UFW，详见 [security.md](docs/security.md) 第 6 节。

## 文档索引

| 文档 | 内容 |
|---|---|
| [`docs/protocol.md`](docs/protocol.md) | 协议与共享基础规范 v0.2（`gamelink/2`，权威契约）：传输层、帧格式、全部消息、角色权限矩阵、持久化网络状态机、每成员邀请码、设备指纹与拉黑、多所有者 TCP/UDP 中继、事件、错误码、安全要求、`GLI2` 与密钥格式、`state_file` v2、配置默认值、测试向量 |
| [`docs/protocol-v2-notes.md`](docs/protocol-v2-notes.md) | gamelink/2 契约冻结点与实现要点速查（开发/审查用） |
| [`docs/client-v2-api.md`](docs/client-v2-api.md) | 客户端核心 `client` v2 稳定 API 契约（CLI/GUI 共用；错误模型、事件、状态、托盘、角色/邀请/隧道方法） |
| [`docs/architecture.md`](docs/architecture.md) | 架构说明：组件与职责、拓扑与数据流、认证、持久化网络、角色与邀请、指纹与拉黑、锁定/配额、多所有者 TCP/UDP 数据平面、资源上限、密钥与数据分布、已知限制 |
| [`docs/deploy-docker.md`](docs/deploy-docker.md) | 用 Docker / Docker Compose 部署 v0.2.4 服务端：默认 8443/udp（非 root、无任何 capability，`init --listen 0.0.0.0:8443`）、D1 历史、init、目录与挂载、host 网络、防火墙、备份、**v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 保数据原地升级**、**v0.1.x → v0.2.4 全新初始化**、`external_port` 避开系统临时端口范围建议（LN-R023-02）、轮换、排障 |
| [`docs/deploy-systemd.md`](docs/deploy-systemd.md) | 用 systemd 在 Linux 主机上部署 v0.2.4 服务端（默认仍 443/udp，由 ambient capability 绑定）：专用用户、安装、加固单元、防火墙、备份、**v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 保数据原地升级**、**v0.1.x → v0.2.4 全新初始化**、`external_port` 避开系统临时端口范围建议（LN-R023-02）、轮换、恢复 |
| [`docs/security.md`](docs/security.md) | 威胁模型、链路加密边界、邀请码/角色/拉黑语义、设备指纹隐私与可伪造边界、建房密钥保管与轮换、服务端加固清单、Docker + UFW 风险、已知限制（含 LN-R023-02 低风险产品边界与 `external_port` 建议） |
| [`docs/faq.md`](docs/faq.md) | 常见问题：与 port-forward/VPN 的区别、游戏连接、邀请码/角色/拉黑/指纹、托盘与关闭偏好、部署运维、错误码与排障（含 LN-R023-01/LN-R023-02、`external_port` 避开临时范围、v0.2.3 外部关闭证据） |
| [`docs/development.md`](docs/development.md) | 开发与测试：工具链脚本、构建/测试命令、仓库结构、测试分层、CLI 命令速查与本地联调、图形客户端、编码与文档约定、提交前自查、发布流程 |
| [`docs/release.md`](docs/release.md) | 发布清单与发布说明（当前 **v0.2.4**，**最终集成候选，captain 尚未冻结**）：测试可靠性补丁 LN-R023-01（tests 端口分配器）+ LN-R023-02 已知限制 + 数据面同步屏障强化；记录 v0.2.3 外部复测关闭证据（`-race 8/8`、LN-R022-01 closed、B4/C-upgrade PASS）与唯一阻断 LN-R023-01；继承 v0.2.2/v0.2.1 修复、版本与协议、产物位置与校验值（新 exe 候选）、构建/使用命令、`t7` 最终集成实跑证据、未实跑边界、兼容性升级、发布检查表（最终验收报告 [`docs/final-acceptance-v0.2.4.md`](docs/final-acceptance-v0.2.4.md) 已产出；最终冻结由 captain 执行） |
| [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md) | **v0.2.4 简版发布说明与升级指南（当前，最终集成候选，captain 冻结待执行）**：测试可靠性补丁范围（LN-R023-01 夹具修复、LN-R023-02 已知限制与 `external_port` 建议）、v0.2.3 外部复测关闭证据摘要、v0.2.0–v0.2.3→v0.2.4 保数据升级、v0.1.x 仍不兼容、产物校验值位置、`t7` 最终集成结果、验证与未实跑边界 |
| [`docs/release-v0.2.3.md`](docs/release-v0.2.3.md) | v0.2.3 简版发布说明与升级指南（历史归档；LN-R022-01 客户端 UDP 重连恢复修复、当时校验值 `d08f2316…a5c9fc` 与边界，不适用于 v0.2.4 当前交付） |
| [`docs/server-retest-v0.2.4.md`](docs/server-retest-v0.2.4.md) | **v0.2.4 Linux 聚焦复测任务书（当前）**：自包含安全规则/交付校验/报告格式；**A5 最高优先**（QA04 `-count=200/300` 必跑、建议 `500`，全部 PASS/0 FAIL/0 PORT_CONFLICT 为关闭 LN-R023-01 的直接依据；`TestPortAllocator*`、其余端口密集/restart 多轮）、**A3 多轮完整 `-race` 回归**（完整 `./...` 连续至少 5 轮、建议 8 轮；MultiOwner/owner-ready -race 100、restart -race 20/50、同步 60、QA05_V023 -race 50、`TestPortAllocator -race`、Unix 属主）、A1/A2 版本与无 `.git` 全量/乱序两轮、A4.4/A4.6 一次性 CLI；B Docker 8443 / C systemd 443 的 0.2.4 冒烟（B4/C-upgrade v0.2.0→v0.2.4 可选，仅附带 compat 时；v0.2.3 已 PASS）；D/W 条件项如实 `NOT RUN`；测试主机说明（4 vCPU VMware 足够、空载顺序；D 需云测试机+第二外网主机） |
| [`docs/server-retest-v0.2.3.md`](docs/server-retest-v0.2.3.md) | v0.2.3 Linux 聚焦复测任务书（历史归档；v0.2.3 已由外部实测：LN-R022-01 closed、B4/C-upgrade PASS、唯一阻断 LN-R023-01；不适用于 v0.2.4 当前交付） |
| [`docs/server-retest-v0.2.2.md`](docs/server-retest-v0.2.2.md) | v0.2.2 Linux 聚焦复测任务书（历史归档；多轮 `-race` 与 v0.2.0→v0.2.2 保数据升级，不适用于 v0.2.4 当前交付） |
| [`docs/server-retest-v0.2.1.md`](docs/server-retest-v0.2.1.md) | v0.2.1 Linux 聚焦复测任务书（历史归档；v0.2.1 的 LN-001/002/003 回归记录，不适用于 v0.2.4 当前交付） |
| [`docs/final-acceptance-v0.2.4.md`](docs/final-acceptance-v0.2.4.md) | **v0.2.4 最终集成验收报告（`t7/release-v024` 已产出，当前）**：结论 **PASS（仅限 Windows 开发机可执行范围 + 本机 WSL2 Linux 真实 `-race` 证据范围）**；记录 `v0.2.3..HEAD` 差异审计（61 修改 + 5 新增 = 66 受控变更，受控文件 270；仅 tests 端口分配器/同步断言、版本元数据、QA、文档，产品运行逻辑/协议/权限/状态格式零功能差异）、LN-R023-01 修复与 LN-R023-02 已知边界、版本/产物（exe 候选 15,796,736 字节 / `f182ae30…f00bf3ca` / PE `0.2.4`/`0.2.4.0`）、`t7` 最终实跑证据、`dist/` 清理记录、未实跑边界（**v0.2.4 外部 A5/完整 `-race` 尚未执行，v0.2.3 外部证据仅历史**）与 captain 冻结交接清单；captain 冻结待执行 |
| [`docs/final-acceptance-v0.2.3.md`](docs/final-acceptance-v0.2.3.md) | v0.2.3 最终集成验收报告（`t6/release-v023`；历史归档，仅记录 v0.2.3 的版本/产物/证据/边界；captain 已冻结 v0.2.3，不适用于 v0.2.4） |
| [`docs/final-acceptance-v0.2.2.md`](docs/final-acceptance-v0.2.2.md) | v0.2.2 最终集成验收报告（`t6/release-v022`；历史归档，仅记录 v0.2.2 的版本/产物/证据/边界，不适用于 v0.2.4） |
| [`docs/final-acceptance-v0.2.1.md`](docs/final-acceptance-v0.2.1.md) | v0.2.1 最终集成验收报告（release-v021；历史归档，不适用于 v0.2.4 的版本/校验值/证据） |
| [`docs/final-acceptance-v0.2.0.md`](docs/final-acceptance-v0.2.0.md) | v0.2.0 最终集成验收报告（release-v2；历史归档，不适用于 v0.2.4 的版本/校验值/证据） |
| [`docs/release-v0.2.2.md`](docs/release-v0.2.2.md) | v0.2.2 简版发布说明与升级指南（历史归档；测试稳定性补丁 LN-R021-01、v0.2.0/v0.2.1→v0.2.2 升级步骤与当时校验值，不是 v0.2.4 校验值来源） |
| [`docs/release-v0.2.1.md`](docs/release-v0.2.1.md) | v0.2.1 简版发布说明（历史归档） |
| [`docs/release-v0.2.0.md`](docs/release-v0.2.0.md) | v0.2.0 简版发布说明与升级指南（历史基线；保留不兼容矩阵与旧产物哈希，不是 v0.2.4 校验值来源） |
| [`docs/release-v0.1.1.md`](docs/release-v0.1.1.md) | v0.1.1 简版发布说明（历史存档，不适用于 v0.2.x） |
| [`docs/release-v0.1.1-checklist.md`](docs/release-v0.1.1-checklist.md) | v0.1.1 完整发布清单与发布说明原文（历史存档） |
| [`docs/release-v0.1.0.md`](docs/release-v0.1.0.md) | v0.1.0 发布清单与发布说明（历史存档） |
| [`docs/final-acceptance.md`](docs/final-acceptance.md) | v0.1.0 最终集成验收报告（历史存档） |
| [`docs/final-acceptance-v0.1.1.md`](docs/final-acceptance-v0.1.1.md) | v0.1.1 最终集成验收报告（历史存档） |
| [`docs/server-retest-v0.1.1.md`](docs/server-retest-v0.1.1.md) | v0.1.1 Linux 聚焦复测任务书（历史存档；当前 v0.2.4 复测见上） |
| [`docs/server-test-agent-brief.md`](docs/server-test-agent-brief.md) | v0.1.0 Linux 实机测试任务书（历史存档） |
| [`SECURITY.md`](SECURITY.md) | 漏洞报告流程、支持版本、处理范围、安全模型要点与披露约定 |
| [`LICENSE`](LICENSE) | MIT 许可证 |
| [`tests/QA-REPORT.md`](tests/QA-REPORT.md) | 独立 QA 报告：**§12 为 v0.2.4 独立复验**（Windows 本机可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围 PASS；LN-R023-01 根因/分配器设计与全量审计、LN-R023-02 低风险产品边界与测试侧规避、数据面同步屏障强化与严格 `ok` 判定、44 个顶层测试、QA04 长压/WSL2 3×500/全量 `-race ./tests/`、版本/产物核对、未实跑边界）；§11 为 v0.2.3 历史原文（全文归档于 [`tests/QA-REPORT-v0.2.3.md`](tests/QA-REPORT-v0.2.3.md)）；§0–§10 为 v0.2.2 及更早历史原文（v0.2.2 全文归档于 [`tests/QA-REPORT-v0.2.2.md`](tests/QA-REPORT-v0.2.2.md)，更早 [`tests/QA-REPORT-v0.2.1.md`](tests/QA-REPORT-v0.2.1.md)、[`tests/QA-REPORT-v0.2.0.md`](tests/QA-REPORT-v0.2.0.md)、[`tests/QA-REPORT-v0.1.1.md`](tests/QA-REPORT-v0.1.1.md)） |

## 仓库结构

```text
.
├── README.md                 本文件
├── docs/                     中文文档（protocol.md 为协议契约；client-v2-api.md 为客户端 API 契约；其余见上表）
├── pkg/
│   ├── zbase32/              z-base-32 编解码
│   ├── protocol/             帧/消息/ID/错误码/角色权限/昵称宽度/密钥签名/限额/UDP 数据报与重组器
│   ├── invite/               邀请码 GLI2-... 编解码、校验和、有效期（GLI1 拒绝）
│   ├── config/               服务端/客户端/限速配置模型、ServerState v2 与原子读写
│   └── transport/            自签证书、指纹固定 TLS、TOFU、QUIC 参数
├── server/  cmd/gamelink-server/    中继服务端实现（持久化网络/角色/邀请/指纹/多所有者中继）与入口（init / run / healthcheck / version）
├── client/  cmd/gamelink-client/    客户端核心 v2（指纹、自建隧道、多所有者中继、托盘语义；v0.2.1 LN-002 邀请列表同步修复，v0.2.2 含 LN-R021-01 测试同步修复，v0.2.3 含 LN-R022-01 UDP 重连恢复修复并经外部 Linux `-race` 关闭，v0.2.4 仅版本元数据升为 2.0.4）与测试 CLI（2.0.4）
├── desktop/                 Windows 单 exe 图形客户端（Wails v2，独立 module；真实 client v2 后端 + 托盘 + 关闭偏好）
├── deploy/                  Dockerfile（ARG VERSION=0.2.4）、docker-compose.yml、gamelink-server.service、server.example.json（v2 占位）
├── tests/                   v0.2.4 独立 QA 测试（44 个顶层测试：既有 37 个权限/邀请/指纹/持久化/中继/锁配额/资料托盘/通用/仓库与部署审查/LN-002 一次性 CLI 回归/v0.2.3 UDP 重连恢复回归 + 新增 7 个 `TestPortAllocator*` 端口分配器回归；v0.2.4 端口夹具按顶层测试作用域分配、非临时范围真实 bind 探测，QA04/QA05 数据面同步屏障与严格 `ok` 判定强化）与 QA-REPORT.md（§12 为 v0.2.4；v0.2.3/v0.2.2/v0.2.1/v0.2.0/v0.1.1 报告归档）
├── scripts/                 bootstrap-go.ps1、go.ps1、check.ps1
├── .github/workflows/ci.yml CI：Linux Go 检查/测试/构建、Linux 竞态检测、Windows 桌面测试与单 exe、Docker 镜像构建（VERSION=0.2.4）
├── docs/release.md          发布清单与发布说明（v0.2.4 最终集成候选；`t7` 最终证据已回填，captain 冻结待执行；不内嵌归档自引用哈希）
├── docs/release-v0.2.4.md   v0.2.4 简版发布说明与升级指南（当前，最终集成候选，captain 冻结待执行；v0.2.3 及更早同名文档为历史归档）
├── docs/release-v0.2.3.md   v0.2.3 简版发布说明与升级指南（历史归档）
├── docs/server-retest-v0.2.4.md  v0.2.4 Linux 聚焦复测任务书（A5 长压最高优先、A3 多轮完整 `-race` 回归、0.2.4 冒烟；`t7` 已回填交付状态，外部复测待执行；v0.2.3 及更早任务书为历史）
├── docs/server-retest-v0.2.3.md  v0.2.3 复测任务书（历史归档）
├── docs/final-acceptance-v0.2.4.md  v0.2.4 最终集成验收报告（`t7/release-v024` 已产出，当前）
├── docs/final-acceptance-v0.2.3.md  v0.2.3 最终集成验收报告（历史归档；v0.2.3 已冻结）
├── docs/release-v0.2.2.md   v0.2.2 简版发布说明（历史归档）
├── docs/server-retest-v0.2.2.md  v0.2.2 复测任务书（历史归档）
├── docs/final-acceptance-v0.2.2.md  v0.2.2 最终集成验收报告（历史归档）
├── LICENSE                  MIT 许可证
├── SECURITY.md              漏洞报告与安全策略
├── go.mod / go.sum          根模块 github.com/game-link/game-link（Go 1.27.5，quic-go v0.67.0 固定；golang.org/x/sys 直接依赖）
└── .gitignore               忽略工具链、缓存、产物、真实密钥/证书/配置/日志
```

## 构建与测试

根模块（服务端、客户端核心、共享包、独立 QA 测试）只需 Go 1.27.5。Windows 下系统 PATH 不要求装 Go，仓库脚本会把固定版本工具链与缓存隔离安装到被忽略的 `.tools/`：

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1   # 下载并校验 go1.27.5 到 .tools/go（幂等）
pwsh -NoProfile -File scripts/go.ps1 test ./...  # 运行全部测试（pkg/server/client/cmd/tests）
pwsh -NoProfile -File scripts/go.ps1 vet ./...   # 静态检查
pwsh -NoProfile -File scripts/go.ps1 build ./... # 构建全部包与命令
pwsh -NoProfile -File scripts/check.ps1          # gofmt + vet + test + build 一键质量门
```

Linux / macOS / CI 安装 Go 1.27.5 后直接运行同名 `go test ./...`、`go vet ./...`、`go build ./...`；对外分发的服务端与客户端 CLI 二进制一律加 `-trimpath` 构建（如 `go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client`），避免把构建机绝对路径写进二进制；桌面端构建脚本同样使用 `-trimpath`。临时构建产物只放在被忽略的目录（`.tools/bin/`、`dist/` 等），不要遗留在仓库根或带入发布包。`desktop/` 是独立工程，按 [`docs/development.md`](docs/development.md) 与 `desktop/README.md` 单独构建。

**当前 Windows / 本机 WSL2 已执行的验证（v0.2.4，详见 [`tests/QA-REPORT.md`](tests/QA-REPORT.md) §12、[`docs/release.md`](docs/release.md) §3 与 [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md) §4）**：独立 QA（`t5/qa-verify-024`）结论 **PASS（Windows 本机可执行范围 + 本机 WSL2 Linux 真实 `-race` 范围）**，未发现阻断发布的新增产品实现缺陷；**LN-R023-01 夹具端口分配缺陷修复成立**，**LN-R023-02 记为低风险产品边界/已知限制**（测试侧规避、产品运行时未改）。v0.2.4 改动范围：`tests/qa_port_allocator_test.go`（新增按顶层测试作用域分配器 + 7 个回归）、`tests/qa_harness_test.go`（`free*`/`reserveUDPAddr` 经分配器；新增 `qaWaitTunnelsReady`/`qaTunnelStatusText`/`qaTunnelDiag`；`udpEchoVia` 仅加 attempts/诊断，8s/350ms/60ms 未放宽）、`tests/qa_persistence_test.go`（QA04 四端全部 5 隧道/无 `ListenErrors` 屏障与四端诊断；`udpRoundTripVia` 严格 `err != nil` 或 `!ok`）、`tests/qa_relay_test.go`（`QA05_MultiOwnerUDP` 四请求者屏障与诊断）、`tests/qa_repo_review_test.go`（`version_metadata_v024`、`allowedSpecialIPs += 0.2.4.0`、自扫描例外加 `QA-REPORT-v0.2.3.md`、Dockerfile/CI `ARG VERSION=0.2.4`）、版本期望/注释同步（`tests/qa_general_test.go`、`tests/qa_ln002_invite_sync_test.go`、`tests/doc.go`）；产品侧仅 `client/client.go`（`ClientVersion="2.0.4"`）、`cmd/gamelink-client/main.go`+`main_test.go`、`cmd/gamelink-server/main.go`+`main_test.go`、`server/deploy_test.go`、`deploy/Dockerfile`、`.github/workflows/ci.yml`、`desktop/` 版本元数据/文案/测试期望与重建 exe、`docs/client-v2-api.md`（§19 版本说明）与文档。**实跑（Windows 原生均为非 `-race`）**：`TestQA04_ClientHostOfflineRestartAndDelete -count=300` **PASS 114.508s**、`-count=500` **PASS 199.691s**（0 FAIL / 0 PORT_CONFLICT）；`TestPortAllocator* -count=1` PASS 0.313s、`-count=50` PASS 13.049s；端口密集子集 `-count=10` PASS 191.826s；`tests -count=2 -shuffle=on` **PASS 128.423s**（44 顶层×2）；根 `scripts/check.ps1` exit 0（72.4s）；`desktop/scripts/check.ps1` exit 0（tsc、vitest 7 文件 67/67、vite 生产构建 `index-ChNllan4.js` 361.58 kB、Go）；桌面无缓存 Go 测试 **22 顶层 + 3 子测试 PASS / 0 FAIL**（含 3 个真实 `gamelink-server 0.2.4` + `client.Manager 2.0.4` 集成）；Windows 无 `.git` 副本（270 文件、无 `.tools`）完整 `tests` **43 顶层 PASS + 1 SKIP / 0 FAIL，子测试 70 PASS**（唯一 SKIP 为按设计不递归的 `TestQA09_SourceCopyWithoutGit`）；QA09/QA10/SecretStoreMagicSync/OldVersionIncompatible/LN-002 全 PASS（`version_metadata_v024`；`candidates=267 textScanned=252 binaryScanned=8 distinctIPv4Seen=37`）。**本机 WSL2 Ubuntu 24.04.5 LTS（20 vCPU，Go 1.27.5，gcc 可用，`CGO_ENABLED=1`，最终无 `.git` 副本 270 文件，单进程顺序）真实 Linux `-race`**：`TestQA04_ClientHostOfflineRestartAndDelete -count=500` 连续 **3/3 PASS**（131.481s / 136.753s / 133.169s；0 FAIL、0 PORT_CONFLICT、0 bind 错误、0 8s 超时）；`TestPortAllocator* -count=1` PASS 0.033s、`-race -count=3` PASS、定向 `-race -run '^TestPortAllocator|^TestQA04_ClientHostOfflineRestartAndDelete$' -count=10` PASS 7.002s；全量 `tests -count=2 -shuffle=on` PASS 57.226s；全量 `go test -race ./tests/ -count=1` **PASS 37.738s**（exit 0，0 FAIL，0 DATA RACE/panic）。**注意**：WSL2 的 `-race` 仅覆盖 `tests` 包，且 WSL2 是同一开发机上的虚拟化 Linux；**v0.2.4 自身的完整 `-race ./...` 多轮、外部独立 Linux 的 A5 长压与 Docker/systemd 0.2.4 实机仍待外部按 [`docs/server-retest-v0.2.4.md`](docs/server-retest-v0.2.4.md) 复测**。**版本/部署/产物核对**：临时构建实测 `gamelink-server 0.2.4 (protocol v2)`、`gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)`、`--json version`=`{"alpn":"gamelink/2","name":"gamelink-client","protocol":2,"version":"2.0.4"}`、`--help` 首行含 `Game Link（鸽链）v0.2.4 客户端核心命令行（gamelink/2）`；`deploy/Dockerfile` 默认与 CI `ARG VERSION=0.2.4`；协议仍 `gamelink/2`、`GLFILE2`/`GLDPAPI2` 断言未放宽。发布候选 `dist/GameLink.exe`：**15,796,736 字节 / 15.06 MB**、mtime **2026-12-25 19:57:47 +08:00**、SHA-256 **`f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`**、PE `0.2.4`/`0.2.4.0`、`ProductName=Game Link（鸽链）`；与 `desktop/build/bin/GameLink.exe` 字节一致且匹配 `desktop/README.md`；`t4` 重建、`t5` 与 `t7` 只读复核，均未启动 exe。**Linux 交叉**：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 的 `go build ./...`、`go vet ./...`、10 包 `go test -c` 与 `GOARCH=arm64 go build ./...` 全 exit 0（仅编译）。**v0.2.3 外部 Linux 复测已交回（历史关闭证据）**：完整 `-race ./...` 8/8 轮 exit 0/0 DATA RACE/0 FAIL；MultiOwner/owner-ready 各 `-race -count=100` 100/100；restart `-race` 20/20、50/50；同步 3 测试 `-race -count=20` 60/60；client 全包 `-race -count=3 -shuffle=on` 81/81；`QA05_V023 -race -count=50` 50/50（250 条 `attempts=1`）；QA04 `-race -count=20` 20/20；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4/C1–C4（Docker 8443/udp、systemd 443/udp、B4/C-upgrade v0.2.0→v0.2.3）全部 PASS；唯一阻断 LN-R023-01 已在本版修复；D/W `NOT RUN`。**4 vCPU VMware 已跑出 8/8 `-race`，说明虚拟机不是根因，证明正确性无需高配云主机**。**`t7/release-v024` 最终集成实跑（2026-12-25，Windows 原生非 `-race`，日志 `.tools/tmp/release-v024/`，详见 [`docs/final-acceptance-v0.2.4.md`](docs/final-acceptance-v0.2.4.md) §4）**：根 `scripts/check.ps1` exit 0（73.4s）；`desktop/scripts/check.ps1` exit 0（13.6s，vitest 67/67、`index-ChNllan4.js` 361.58 kB）；桌面无缓存 Go **22 顶层 + 3 子测试 PASS / 0 FAIL**（3.9s）；`tests -count=2 -shuffle=on -v` 44 顶层×2 = **88 PASS / 0 FAIL / 0 SKIP**（135.5s，seed `1798206589113774200`）；`TestPortAllocator* -count=50` **350 顶层 + 200 命名子测试 PASS / 0 FAIL**（13.2s）；QA04 `-count=300` **PASS 94.212s（300/300）**、`-count=500` **PASS 171.734s（500/500）**（0 FAIL / 0 PORT_CONFLICT / 0 bind 错误 / 0 超时；`t5` 另在 WSL2 最终代码 3×500 全 PASS）；最终文档后 QA09/QA10 exit 0（QA09 `candidates=270 textScanned=255 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=37`，QA10 全子测试 PASS）与文档自检 exit 0（41 Markdown / 37 目标 / 1220 链接 / 248 表格 / 0 违规）；无 `.git` 副本 270 文件 `go build` exit 0 + 完整 `tests` **43 顶层 PASS + 1 SKIP / 0 FAIL，子测试 70 PASS**（32.4s，`ok …/tests 31.669s`；唯一 SKIP 为按设计不递归的 `TestQA09_SourceCopyWithoutGit`）；Linux 交叉 build/vet/10 包 `test -c`/arm64 build 全 exit 0（16.0s，仅编译）；Windows `-race` 尝试因无 gcc 构建失败（exit 1）。**`dist/` 已清理为仅 `dist/GameLink.exe` 候选**；外部 v0.2.4 A5/完整 `-race`/Docker/systemd 实机/公网/真实桌面人工仍 NOT RUN。

**未在外部真实环境执行、不得写成已通过的边界（v0.2.4）**：① **v0.2.4 自身的外部独立 Linux 主机聚焦复验**——A5 `TestQA04_ClientHostOfflineRestartAndDelete -count=200`、`-count=300`（建议 `500`）全部 PASS 与 0 `PORT_CONFLICT`（关闭 LN-R023-01 的直接依据）；A3 完整 `CGO_ENABLED=1 go test -race -count=1 ./...` 连续至少 5 轮（建议 8 轮）与定向压力/`TestPortAllocator -race`/Unix 属主回归；A2/A4.4/A4.6；**NOT RUN（外部独立主机）**。本机 WSL2 的 `tests -race`、3×500 与 Windows 非 `-race` 长压不能替代外部报告。② **v0.2.4 的 Docker 8443/udp 与 systemd 443/udp 实机冒烟**——`t5` 未在本机实跑（无 Docker/systemd；QA10 仅静态审查、记录 `DOCKER-UNAVAILABLE`）；v0.2.3 外部 B1–B4/C1–C4 已全部 PASS，但 v0.2.4 版本字符串不同，仍须按任务书 B/C 做 0.2.4 冒烟并记录；B4/C-upgrade v0.2.0→v0.2.4 为可选（若附带 v0.2.0 兼容输入；v0.2.0→v0.2.3 已 PASS 且 v0.2.4 服务端产品代码与 v0.2.3 相同，已无必跑升级缺口）。③ **LN-R023-02 产品运行时未修复**：Linux 上 `external_port` 落在 OS 临时范围时，所有者重连新建的 QUIC wildcard socket 可能抢占刚释放端口，使请求者回环监听 `bind: address already in use`；测试夹具已移出临时范围并长压通过，Windows 探针允许 wildcard 与特定地址共存、该失败在 Windows 未复现；详见「已知限制」。④ 真实 Windows 桌面人工交互（WebView2 渲染、通知区托盘点击/动态菜单、关闭询问弹窗、最小化到托盘、OS 关机/注销、真实硬件指纹、多所有者 UDP 重连人工联机、LN-002 视觉复核、SmartScreen/签名/杀软）——各轮均未启动 v0.2.4 release exe。⑤ 公网/WAN、跨 NAT、多台真实外网设备、丢包/路径 MTU 与 UDP 长稳浸泡（阶段 D 需真实云测试机 + 第二台外网主机 + 可控安全组；高配主机不能替代）——`NOT RUN`。⑥ GitHub Actions 实际运行、`wails build` 可复现性、代码签名、第三方供应链审计——未执行/未承诺。⑦ **captain 冻结尚未执行**：`t7/release-v024` 已完成最终集成并产出 [`docs/final-acceptance-v0.2.4.md`](docs/final-acceptance-v0.2.4.md)，已清理 `dist/` 旧 v0.2.3 归档/旧 `SHA256SUMS`/旧 `RETEST-HANDOFF-v0.2.3.md`/旧 `compat/`，**当前 `dist/` 仅含 `GameLink.exe` v0.2.4 候选**（无 v0.2.4 归档或校验文件）；v0.2.4 源码归档、新版 `dist/SHA256SUMS`、`RETEST-HANDOFF-v0.2.4.md`、annotated `v0.2.4` 标签与可选兼容输入待 captain 在最终提交上生成。最终校验值以随附 `SHA256SUMS` 为准；旧 v0.2.3 校验值（`d08f2316…a5c9fc`）仅历史，不可用于 v0.2.4。上述未实跑项不得写成已通过；v0.2.4 tests 改动由外部按 [`docs/server-retest-v0.2.4.md`](docs/server-retest-v0.2.4.md) 复测后判定。

**持续集成**：[`.github/workflows/ci.yml`](.github/workflows/ci.yml) 定义了四个作业——Linux 上的 `gofmt`/`go vet`/`go test -count=1 ./...` 与 `-trimpath` 构建服务端和客户端 CLI（打印版本）；Linux 上的 `go test -race -count=1 ./...`；Windows 上的前端测试与构建、桌面 Go 检查、`-trimpath` 打包 `GameLink.exe`（未签名 CI 产物）；以及仅构建不推送的 Docker 镜像构建（`--build-arg VERSION=0.2.4`，并运行 `version`）。工作流文件已做本地 YAML/静态检查，但本地环境无法运行 GitHub Actions，首次运行结果以 GitHub Actions 为准。

## 已知限制

- 不是 VPN / 端到端加密工具；中继服务端可见明文，并能看到客户端 IP、流量大小/时间与网络/成员/隧道元数据。
- 每台服务端只有一个房主主体（无多租户、无 2FA）；房主不是可授予的成员角色。同一网络第二个房主会话会接管第一个（旧客户端 `REPLACED`），建议每个网络只运行一个房主实例。
- 网络内无按成员/按服务的 ACL：任何已绑定成员（含访客）都可访问非自有且在线的隧道；隧道所有者可以是房主、管理员或玩家，所有者只能控制自己的隧道；请只声明确实愿意让网络内所有成员访问的端口。
- 成员加入无人工审核：任何持有有效邀请码的新设备指纹都能加入为访客，直到成员上限（默认 32，含离线成员）。被移出后是**指纹级永久拉黑**（仅该网络、直到删除网络）；换设备/改指纹可重新加入，所以邀请码仍只发给信任的人。
- 设备指纹是客户端自采哈希，不是硬件证明：可被修改过的客户端伪造/复制；重装系统/换主板等会改变指纹导致本地旧身份作废（需新邀请码，旧记录留给房主移出）；非 Windows 仅测试合成回退。
- 锁定/配额/访客保留是服务端强制；UI/托盘只会如实跳过或报告失败，不会绕过。被移出成员的隧道被删除、其邀请作废；离线成员仍占用成员名额与（若为玩家）配额。
- UDP 不可靠：超过约 1160 字节（默认 `max_datagram_size=1200` 减 40 字节头）的 UDP 消息被分片，丢一片即整条丢弃；不转发局域网广播/组播发现。大包最多 65507 字节、默认配置约 57 片。
- 成员映射地址仅 IPv4 回环 `127.77.0.0/16`；图形客户端仅 Windows，无移动端、无自动更新器；非 Windows 客户端密钥文件回退仅供自动化测试，非 Windows 设备指纹为测试合成回退。
- 限速默认值面向小圈子，NAT 后共享出口 IP 或 Docker 桥接代理可能造成误伤或共享限速桶，可按需调整并使用 host 网络模式。
- **Docker 部署默认端口为 8443/udp，不是 443**：compose 模板以非 root + 无任何 capability 运行，`init` 必须带 `--listen 0.0.0.0:8443`；防火墙、云安全组、客户端服务器地址与邀请码都使用 8443。原生/systemd 仍默认 443/udp。对外 443 需自行在宿主机做保留真实源 IP 的 UDP 重定向（未实现、未验证）或改用 systemd；详见 [`docs/deploy-docker.md`](docs/deploy-docker.md)。
- **v0.2.x（当前 v0.2.4）不兼容 v0.1.x**：该边界自 v0.2.0 引入，v0.2.1、v0.2.2、v0.2.3 与 v0.2.4 沿用；旧 `server.json`/v1 `state_file` 被拒绝且不迁移、不覆盖；旧 `GLI1` 邀请码、旧建房密钥/证书、旧客户端配置与 `GLDPAPI1` 密文均不沿用；需全新 `init`、清空客户端数据并重新分发 `GLI2` 码。**v0.2.0/v0.2.1/v0.2.2/v0.2.3→v0.2.4 则兼容**，保留 v2 数据与证书，一起升级即可。
- 图形客户端 exe 未签名，首次运行可能出现 Windows SmartScreen 提示；真实桌面窗口/托盘/关闭弹窗/OS 关机需人工复核；桌面日志仅内存（最多 500 条，重启清空）；完整清单见 [`desktop/README.md`](desktop/README.md) 第 7 节。
- **LN-R023-02（v0.2.4 记录的已知产品边界，低风险、非阻断、运行时未改）**：Linux 上若请求者映射的 `external_port` 落在 OS 临时端口范围，所有者重连/重启新建的 QUIC 客户端 UDP socket（wildcard `0.0.0.0:<临时端口>`）可能恰好选中刚被释放的同一端口；wildcard `0.0.0.0:P` 与特定地址 `127.77.x.y:P` 在 Linux 上绑定互斥，请求者的回环监听会持续 `bind: address already in use` 直到该 socket 关闭（QA 实测 >10s 不恢复；`127.0.0.1:P` 与 `127.77.x.y:P` 可共存）。Windows 探针允许 wildcard 与 `127.0.0.1`/`127.77.54.1` 共存，该失败在 Windows 未复现。**这不是 v0.2.4 已修复的产品运行时缺陷，也不是 Windows 已复现的问题**；v0.2.4 仅在 `tests/` 侧把夹具候选端口移出临时范围并强化同步屏障/严格 `ok` 判定。**规避建议**：`external_port` 避开 Linux 默认临时范围 `32768–60999`、Windows 默认 `49152–65535`；优先使用 `8443`/`443` 等固定低位端口或 `20000–29999` 等非临时范围。若所有者重连/重启后某条映射持续不可用，检查客户端 `ListenErrors`/`listen_errors` 是否含 `address already in use`，可重启请求者客户端释放冲突 socket 或更换 `external_port`。后续版本可评估运行时避让（如监听冲突重试/端口选择策略），不属 v0.2.4 范围。详见 [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md) §6、[`docs/faq.md`](docs/faq.md) 与 [`docs/security.md`](docs/security.md) §7。
- **验证边界（如实披露）**：开发环境为 Windows；独立 QA（`t5/qa-verify-024`）于 2026-12-25 在 Windows 本机可执行范围与本机 WSL2 Ubuntu 24.04.5（20 vCPU）真实 Linux `-race` 范围给出 PASS；**WSL2 仍是本机虚拟化 Linux（其 `-race` 仅覆盖 `tests` 包），不是外部独立主机**。外部 v0.2.3 复测已取得：完整 `-race` 8/8、定向压力全过、LN-R022-01 closed、B1–B4/C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3），但那些是 **v0.2.3 的历史关闭证据**。**v0.2.4 自身的外部独立 Linux A5 `-count=200/300/500`、完整 `-race ./...` 多轮回归、Docker/systemd 0.2.4 实机冒烟、可选升级抽检 NOT RUN**；真实 Windows 桌面人工交互、真实硬件指纹变化、公网/WAN/NAT、SmartScreen/签名、GitHub Actions 亦未执行。上述外部项由测试方按 [`docs/server-retest-v0.2.4.md`](docs/server-retest-v0.2.4.md) 复测，结果交回前不得写成 v0.2.4 已由外部实测通过；Docker/systemd 首次部署请按 [`docs/deploy-docker.md`](docs/deploy-docker.md) / [`docs/deploy-systemd.md`](docs/deploy-systemd.md) 逐项验证。独立 QA 详见 [`tests/QA-REPORT.md`](tests/QA-REPORT.md) §12（§12.5 未实跑边界）；发布与升级见 [`docs/release-v0.2.4.md`](docs/release-v0.2.4.md)、[`docs/release.md`](docs/release.md)（v0.2.3 及更早历史文档仅作基线）。

更多问答见 [`docs/faq.md`](docs/faq.md)，设计与取舍见 [`docs/architecture.md`](docs/architecture.md) 与 [`docs/protocol.md`](docs/protocol.md)。

## 许可证

本项目以 [MIT License](LICENSE) 发布，版权归 Game Link contributors 所有。第三方依赖（如 `github.com/quic-go/quic-go`、`github.com/energye/systray`、Wails、React 等）遵循各自许可证，详见 `go.mod`、`desktop/go.mod`、`desktop/frontend/package.json` 与对应依赖仓库。安全问题的私密报告方式见 [`SECURITY.md`](SECURITY.md)。
