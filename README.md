# Game Link（鸽链）

> 给朋友开的联机端口映射小工具：**你建房，朋友拿邀请码连上你的回环地址。**
> 房主不用把自家端口暴露到公网，成员不用改路由或装虚拟网卡——游戏只认本机地址，剩下的交给 Game Link。

Game Link 是一套面向小圈子自建的游戏联机端口映射工具，由四部分组成：

- **Go QUIC 中继服务端** `gamelink-server`：单个 UDP 端口接入（原生/systemd 默认 443，Docker Compose 模板默认 **8443/udp**），TLS 1.3 + 自签证书指纹固定；房间内 TCP 流与 UDP 数据报中继；Docker / systemd 部署。
- **回环端口映射客户端核心** `client`：成员本机在 `127.77.x.y` 独立回环地址上映射房主声明的服务，同一电脑多网络同端口并行隔离。
- **Windows 单 exe 图形客户端** `desktop/`：暗色中文界面（Wails v2），普通用户只需双击运行。
- **共享协议包** `pkg/*`：帧/消息/密钥签名/限额、邀请码 `GLI1-...`、配置模型、证书指纹固定与 QUIC 参数。

协议与接口契约见 [`docs/protocol.md`](docs/protocol.md)（协议版本 `1`，ALPN `gamelink/1`）。部署、安全、开发文档见下方[文档索引](#文档索引)。

> 发布版本：**0.1.1**（协议 v1，ALPN `gamelink/1`）。许可证 [MIT](LICENSE)；漏洞报告与支持范围见 [`SECURITY.md`](SECURITY.md)；发布清单、校验值与验证边界见 [`docs/release.md`](docs/release.md)（简版发布说明 [`docs/release-v0.1.1.md`](docs/release-v0.1.1.md)；最终集成验收报告 [`docs/final-acceptance-v0.1.1.md`](docs/final-acceptance-v0.1.1.md)）。命令、产物名与界面以对应实现和 `--help` 输出为准。本文档只使用占位符（如 `example.com`、`relay.example.com`、`<YOUR_SERVER_IP>`、`<建房密钥>`、`<邀请码>`），不包含任何真实服务器、域名、密钥或本机路径。

## 它解决什么问题

很多联机游戏只让你输入一个「服务器地址」或走局域网直连，但房主的电脑通常在路由器 NAT 后面：没有公网 IP，也不想为了一个游戏把家用电脑的端口直接映射到公网。

Game Link 的做法是：

1. 房主在一台有公网 UDP 端口的小服务器上部署中继服务端（也可以用别人的，但请只信任你信任的运营者）。
2. 房主的图形客户端用**建房密钥**认证上线，声明要开放的游戏服务（例如「TCP，本机 `127.0.0.1:25565`，对外端口 `25565`」），生成一个**邀请码**发给朋友。
3. 朋友运行图形客户端，粘贴邀请码；客户端在本机回环地址 `127.77.x.y:25565` 上建好映射。游戏里填 `127.77.x.y:25565`，流量经 QUIC 到中继，再经房主的 QUIC 连接送到房主电脑的 `127.0.0.1:25565`。

房主的游戏服务留在本机（Game Link 只从 `127.0.0.1` 访问它），无需对公网开放；房主与成员都只**主动出站**连接中继，两边都不需要开放任何入站端口。

## 核心特性

- **房主零入站暴露**：房主电脑不开放任何公网/局域网入站端口；服务端也从不到访玩家网络或拨号游戏端口，只在两条已认证的 QUIC 连接之间转发。
- **邀请码即房间凭证**：`GLI1-...` 长字符串内含服务端地址、证书指纹、网络标识、256 bit 邀请密钥、有效期与校验和；复制粘贴容错（大小写、空白、换行、连字符分组）。有效期可选 1 天 / 3 天 / 7 天 / 长期。
- **成员零网络配置**：每个导入的网络独占一个 `127.77.x.y` 回环地址；同一电脑多个网络可同时监听相同端口而互不干扰，不装驱动、不改路由表、不需要管理员权限。
- **只开放声明的服务**：成员只能访问所在房间中房主声明的 `(协议, service_id)`；协议中没有「任意目标主机/端口」字段；房主只拨号 `127.0.0.1` + 自己本地登记的 `local_port`。
- **TCP 与 UDP 都支持**：TCP 每条连接一条 QUIC 双向流并传播半关闭；UDP 走 QUIC DATAGRAM，40 字节数据报头、分片与重组，支持同一对外端口同时声明 TCP 与 UDP。
- **设备身份与吊销**：成员首次加入后凭本机设备密钥恢复会话，不依赖邀请码是否过期；被踢设备写入吊销墓碑，立即失效。
- **不依赖域名和公网证书**：自签名 Ed25519 服务端证书 + SHA-256 指纹固定；房主首次连接时人工核对指纹（TOFU）。
- **单二进制、易自建**：服务端是单个 Go 可执行文件，一个 UDP 端口，可选状态文件；提供非 root、只读根文件系统的 Docker 镜像与 systemd 单元。
- **资源上限与限速内建**：全局连接数、房间/服务/成员数、每连接流与 UDP flow、帧/数据报长度、单 IP 与单房间速率均有限制（见 [protocol.md](docs/protocol.md) 第 11 节）。
- **密钥不落服务端**：服务端只保存建房密钥派生的公钥与邀请密钥哈希，不保存建房密钥/邀请密钥明文，不记录负载；客户端敏感字段存 Windows DPAPI。

## 与 port-forward 的区别

这里的「port-forward」泛指传统端口映射：路由器上的端口转发（DNAT）、或者把公网端口直接转发到某台主机的通用端口转发工具。

| 维度 | 传统端口映射 / 通用 port-forward | Game Link（鸽链） |
|---|---|---|
| 谁暴露在公网 | 房主的服务端口或公网服务器上的转发端口对任何可达来源开放 | 只有中继服务端的一个 UDP 端口；房主的游戏端口不暴露 |
| 房主需要公网 IP 吗 | 路由器端口转发需要；用公网中转则需把端口交给公网服务器 | 不需要；房主只出站连接中继 |
| 成员怎么连 | 直连房主公网地址:端口，或公共中转地址:端口 | 连自己电脑上的回环映射 `127.77.x.y:external_port`，由客户端转发 |
| 访问控制 | 通常依赖 IP 白名单/防火墙/端口敲门，或根本没有 | 加入房间需要有效邀请码；成员只能访问该房间房主声明的服务；成员不能声明服务，也不能访问其他网络 |
| 谁能声明端口 | 能改转发规则的人 | 只有持有建房密钥的房主；每台服务端只有一个房主主体 |
| 任意目标转发 | 常见（例如把任意本地/远端端口映射出去） | 不存在任意目标地址字段；房主目标固定为本机登记端口，成员目标固定为房间内 `service_id` |
| 同机多目标同端口 | 需要多 IP 或端口重映射 | 每个网络独占 `127.77.x.y`，同端口可在不同回环 IP 并行监听 |
| 吊销与过期 | 通常靠删规则/改密码 | 邀请码有有效期与更换；被踢设备写入墓碑；但**过期不撤销既有成员、踢人不重置邀请码**（见安全文档） |
| 加密边界 | 取决于具体工具；公共中转常为明文或仅到中转的 TLS | 两段 QUIC/TLS 1.3 + 固定指纹；**中继服务端可见明文，不是端到端加密、不是 VPN** |
| 典型部署 | 配路由器、开防火墙、管理证书或域名 | 一台 Linux 小主机 + 一个 UDP 端口；客户端是 Windows 单 exe |

如果只是想让公网直接访问你家的 NAS/网站，或者需要端到端加密的虚拟专网，Game Link 不是合适的选择；它专为「只让拿到邀请码的朋友玩到房主声明的几个游戏端口」而设计。

## 架构图

```text
┌──────────────── 房主电脑 ───────────────────┐            ┌────────────── 中继服务端（公网）──────────────┐
│  游戏服务（只监听 127.0.0.1:local_port）      │            │  单个 UDP 端口（原生 443 / Docker 8443）      │
│                     ▲                       │            │  QUIC + TLS 1.3 + DATAGRAM（ALPN gamelink/1） │
│                     │ 127.0.0.1:local_port  │            │                                               │
│       ┌─────────────┴─────────────┐         │  一条 QUIC  │   ┌──────────────┐      ┌──────────────┐    │
│       │ 房主客户端（Windows exe）  │◀════════╪════════════╪══▶│  房主会话     │ 按房间/服务 │  成员会话(s)  │    │
│       └───────────────────────────┘         │ （控制流+   │   │  （建房密钥） │◀── 路由 ───▶│（设备身份）   │    │
│   [可选] 本地测试服务 / 其他游戏端口          │  中继流+    │   └──────────────┘      └──────────────┘    │
└─────────────────────────────────────────────┘  数据报）    └───────────────────────▲───────────────────────┘
                                                                                      │ 一条 QUIC（每个成员一条）
┌──────────────── 成员电脑（每人一台）──────────┐                                      │
│  游戏 ──▶ 127.77.x.y:external_port（成员客户端）◀══════════════════════════════════════╝
│           ▲ 回环映射，仅本机可达                │
└─────────────────────────────────────────────┘
```

- **控制流**（客户端打开的第一条 QUIC 双向流）承载 JSON 控制帧：认证、房间、服务、邀请码、踢人、在线状态事件。
- **TCP 中继**：成员本地连入回环监听 → 新开一条 QUIC 双向流，首帧 `STREAM_HELLO{network_id, service_id, protocol:"tcp"}`，之后是原始字节；服务端在房主连接上开一条流并桥接；房主拨号 `127.0.0.1:local_port`。
- **UDP 中继**：成员按本地来源维护 flow → 分片成 QUIC DATAGRAM；服务端校验后把 `flow_id` 改写为房主连接内唯一的 `route_id` 并逐包转发（不重组）；房主重组后发往 `127.0.0.1:local_port`，回复沿原路由返回。

更详细的组件职责、房间状态机、接管/恢复语义与已知取舍见 [`docs/architecture.md`](docs/architecture.md)。

## 快速开始

### 第 1 步：部署中继服务端（房主或组织者）

准备一台有公网 IP 的 Linux 小主机（VPS 或家里的独立小主机均可），开放一个 **UDP** 端口（原生/systemd 默认 443；Docker Compose 模板默认 **8443/udp**；不需要 TCP、不需要域名或证书）。然后二选一：

- **Docker / Compose**：[`docs/deploy-docker.md`](docs/deploy-docker.md)（v0.1.1 默认 **8443/udp** 高位端口、非 root 且不保留任何 capability；`init` 必须带 `--listen 0.0.0.0:8443`；Linux 推荐 `network_mode: host`，避免端口发布绕过宿主防火墙与丢失真实客户端 IP）。
- **systemd 二进制安装**：[`docs/deploy-systemd.md`](docs/deploy-systemd.md)（默认仍为 **443/udp**，由 systemd 的 `CAP_NET_BIND_SERVICE` ambient capability 绑定；非 root 专用用户、只读系统目录、仅数据目录可写）。

> 部署模板与验证边界（如实说明）：`deploy/` 下的 Dockerfile、compose、systemd unit 随仓库提供并通过了仓库内的静态断言与 QA 静态审查。v0.1.0 的真实 Linux 实机测试暴露了 D1（Docker 在非 root + host 网络下用 `cap_add: [NET_BIND_SERVICE]` 绑定 443/udp 失败）；**v0.1.1 的 Docker 默认模板已改为 8443/udp 并移除 `cap_add`**，但该修订与本版 `-race`、Linux 专属测试、systemd 实机启动一样，**截至本文更新尚未在真实 Linux 主机上重新实跑**，将由外部测试机按 [`docs/server-retest-v0.1.1.md`](docs/server-retest-v0.1.1.md) 复测；systemd/原生路径仍默认 443/udp，同样需按 [`docs/deploy-systemd.md`](docs/deploy-systemd.md) 逐项验证。首次部署请按对应文档逐步验证：`healthcheck`/健康状态、`ss -lunp` 只看到预期的 UDP 监听（Docker 默认 8443）、从外网测试该 UDP 端口可达。

两种方式的第一步都是执行 `gamelink-server init`：生成建房密钥（形如 `glhost_...`，**明文只在终端输出一次**）、自签名服务端证书与服务端配置。请立即把建房密钥离线保存，并记下 `init` 打印的**证书指纹**（64 位十六进制）。服务端配置只保存派生公钥，之后无法从服务端找回建房密钥。

### 第 2 步：房主创建网络并生成邀请码

1. 运行 `GameLink.exe`，打开侧边栏「设置」→「中继服务器与建房密钥」→「添加服务器」：填写**服务器地址**（原生/systemd 默认 443，例如 `relay.example.com:443`；Docker Compose 模板默认 8443，例如 `relay.example.com:8443` 或 `<YOUR_SERVER_IP>:8443`；省略端口时默认 443，所以 Docker 部署必须写明 `:8443`）与**建房密钥**（`glhost_...` 59 字符；保存后界面只显示掩码 `glhost_••••<末4位>`）。建房密钥经 Windows DPAPI 加密保存到 `secrets.dat`，不进入普通配置或日志。
2. 新添加的服务器显示「尚未固定指纹」。在设置页点「验证指纹」——客户端只做 TLS 握手探测、不发送任何凭据；弹出「确认服务器指纹」对话框显示完整 SHA-256（32 组冒号分隔 hex）。与 `gamelink-server init` 输出核对一致后点「确认并固定指纹」；不一致请取消并检查。未固定指纹的服务器不能用于创建网络。
3. 在「网络 / 隧道」页右上角点「创建网络」并命名（如「樱花联机」），选择已固定指纹的服务器；客户端分配独立 `127.77.x.y` 回环地址、真实连接中继，并按所选有效期生成首枚邀请码（首次连接失败会回滚，不留孤儿网络）。
4. 在网络卡片中点「添加服务」：名称、协议（TCP/UDP）、本地目标端口 `local_port`、对外端口 `external_port`。同一个游戏若同时需要 TCP 与 UDP，请添加两条服务（可共用同一对外端口）。在线时立即下发；离线时只保存本地、上线后自动对账。
5. 网络在线时在邀请码区域选择有效期「1 日 / 3 日 / 7 日 / 长期」→「复制邀请码」私聊发给朋友；点「更换」并确认后会生成新密钥，旧码立即失效。网络未在线时有效期选项与「更换」禁用，但仍可复制当前邀请码。
6. 朋友加入后出现在成员列表（在线/离线、设备名）；必要时点「移出」（即踢出成员）——界面会提示：**踢人只吊销该设备、不重置邀请码**。成员被移出或房间关闭后，需由房主更换邀请码并分发新码才能重新加入。
7. 卡片上的状态开关用于启停该网络；「设置」→「本机与启动」可设置设备名称、启动时自动连接已启用的网络、查看回环映射网段 `127.77.0.0/16`；「日志」页展示真实连接/重连/成员上下线/踢人/邀请码/映射/服务器操作，可按级别/范围/关键词筛选、复制、清空；「关于」页显示版本/运行时与存储说明，并可「复制诊断信息」。

### 第 3 步：成员导入邀请码并联机

1. 运行 `GameLink.exe`，在「网络 / 隧道」页右上角点「导入邀请码」，粘贴房主发来的 `GLI1-...` 长字符串（换行、空格、大小写不敏感）。
2. 客户端解码校验后按邀请码内的地址与证书指纹固定拨号，生成本机设备身份并加入/恢复成员会话，在 `127.77.x.y` 上为每个服务建立回环监听（设备种子存 DPAPI）。
3. 网络卡片显示可点击复制的回环连接地址 `127.77.x.y:external_port`（每个已声明服务一条）与状态（连接中 / 在线 / 房主离线 / 异常等）；房主离线时状态胶囊显示「房主离线」并提示；部分端口监听失败会告警并自动重试。
4. 在游戏里以直连/添加服务器的方式填写该地址与端口。不需要管理员权限，不需要改路由器或防火墙入站规则；邀请码过期不会断开已加入的设备。

> 服务端与客户端核心的命令行参数以 `gamelink-server --help`、`gamelink-client --help` 为准；核对后的命令见 [deploy-systemd.md](docs/deploy-systemd.md)、[deploy-docker.md](docs/deploy-docker.md) 与 [development.md](docs/development.md)。

## Windows 单 exe 使用流程

图形客户端是单个可执行文件 `GameLink.exe`：仓库根 `dist/GameLink.exe`（Wails 原始输出 `desktop/build/bin/GameLink.exe`，两者内容一致）。**v0.1.1** 产物为 15,242,752 字节（约 14.54 MB），SHA-256 `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`（版本资源升级后由桌面工程师以 `desktop/scripts/build.ps1 -SkipInstall` 重建，实测两处一致；最终发布校验值以 Release 附件中的 `SHA256SUMS` 为准），版本资源 `ProductName=Game Link（鸽链）`、`ProductVersion=0.1.1`（固定版本 `0.1.1.0`）。历史 v0.1.0 最终产物同为 15,242,752 字节、SHA-256 `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`，仅作历史记录，见 [`docs/release-v0.1.0.md`](docs/release-v0.1.0.md) 与 v0.1.0 最终验收报告 [`docs/final-acceptance.md`](docs/final-acceptance.md)（v0.1.1 验收见 [`docs/final-acceptance-v0.1.1.md`](docs/final-acceptance-v0.1.1.md)）。单个 exe 内嵌前端与图标，不需要随附 DLL/资源目录，也没有安装器；不安装驱动、不创建虚拟网卡、不写路由表，普通用户权限即可，不需要管理员。

**运行要求**：Windows 10 2004 (19041) 及以上，或 Windows 11 x64；需要 Microsoft Edge WebView2 Runtime（Windows 11 通常自带；旧版 Windows 10 若缺失，请从 Microsoft 官方渠道安装）。exe 未做代码签名，首次运行可能触发 Windows SmartScreen「未知发布者」提示——本文不承诺无安全警告，请核对来源与发布页的 SHA-256 校验值后自行决定是否运行。

**从源码构建**（需要 Node 22+ 与 npm；先在仓库根准备 `.tools` 工具链）：

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1
pwsh -NoProfile -File desktop/scripts/build.ps1
```

脚本会在缺少 Wails CLI 时自动把 `wails@v2.17.4` 安装到 `.tools/bin`，然后执行 `npm ci` → 前端 `tsc --noEmit && vite build` → `wails build windows/amd64 production` → 复制产物到 `dist/GameLink.exe`；可用 `-SkipInstall`、`-SkipFrontend`、`-NoDistCopy` 跳过相应步骤。前端独立构建/预览、`wails dev` 热重载与桌面质量门见 [development.md](docs/development.md) 第 6 节；界面功能、截图与交接细节见 [`desktop/README.md`](desktop/README.md)。

**真实模式与数据（t5 接入完成后）**

- 桌面后端已替换为真实实现（`desktop/live_backend.go`），通过 `client.Manager` 与 `server` 的真实 QUIC/TLS 会话工作；原 Go Mock 后端已删除。exe 运行路径没有演示数据、演示横幅或「重置演示数据」。
- 浏览器 `npm run dev` 仍自动使用前端 TS Mock 适配器（带「演示模式」字样），仅用于界面设计预览与前端测试，不代表真实核心行为；`desktop/screenshots/mock-preview/` 的 6 张图即此类浏览器预览，**不是真实 exe 运行截图**。
- 数据目录默认 `%APPDATA%\GameLink`（`client.DefaultDataDir()`，当前用户 Roaming 配置目录下的 `GameLink`；首次启动按需创建），可用环境变量 `GAMELINK_DATA_DIR` 覆盖（隔离测试/便携运行；指向不受信任目录时请自行确保权限，核心以 `0700` 创建）。目录内：`secrets.dat`（建房密钥、邀请密钥、设备种子；Windows 下为 `GLDPAPI1` 前缀 + DPAPI `CryptProtectData` 当前用户作用域 + 应用固定 entropy 的密文，无明文）、`config.json`（非敏感：服务器地址、已固定指纹、备注、网络/服务、邀请摘要、成员记录等）、`state.json`（本地运行标志）、`desktop.json`（界面偏好：设备名称、自动连接、邀请码档位/版次）。日志仅保存在桌面后端内存（最多 500 条，重启清空，不落盘、不上传）。
- **验证状态（如实说明）**：自动化证据为真实核心的 App 绑定级 Go 集成测试（真实 `server` 进程 + 真实 `client.Manager`：TOFU 探测/确认、创建网络、TCP/UDP 映射、邀请码轮换、第二客户端导入、经 `127.77.x.y` 的真实 TCP 回显中继约 24 KB、踢人、DPAPI 重启恢复与自动连接）以及 exe 构建/版本资源/图标/SHA-256 核对；**真实桌面窗口的启动与人工点击流程未完成自动化验证**（委派会话 CUA 应用审批不可用/读取超时，未绕过 SmartScreen）——请在可交互的桌面环境人工复核，详见 [`desktop/README.md`](desktop/README.md) 第 5 节。

```text
运行 GameLink.exe ─┬─ 房主：设置 → 添加服务器（地址 + 建房密钥）→ 验证指纹 → 确认并固定指纹 → 创建网络
                   │                                                          ├─ 添加服务（TCP/UDP、local_port、external_port）
                   │                                                          └─ 在线时选有效期生成/更换邀请码 → 复制邀请码发给朋友
                   └─ 成员：导入邀请码 → 自动配置回环监听 → 点选/复制连接地址 127.77.x.y:external_port → 游戏里直连该地址
```

**房主界面走查**

1. 打开客户端，在「设置」→「中继服务器与建房密钥」中点「添加服务器」，填写服务器地址与建房密钥（`glhost_` 开头共 59 字符，允许带空白/连字符）。保存后只显示核心返回的掩码 `glhost_••••<末4位>`；建房密钥经 Windows DPAPI 加密进入 `secrets.dat`，不写入普通配置、日志或快照。
2. 新服务器状态为「尚未固定指纹」。点「验证指纹」→ 弹出「确认服务器指纹」对话框展示完整 SHA-256 → 与 `gamelink-server init` 输出核对一致后点「确认并固定指纹」。取消则保留「待确认指纹」（仅核心内存，重启后需重新验证）。**在确认之前客户端不会发送建房密钥。** 已固定的指纹持久化在配置中；指纹变化会报错而不会静默接受。
3. 在「网络 / 隧道」页右上角点「创建网络」并命名：必须选择已固定指纹的服务器（否则弹窗提示并可点「前往设置验证指纹」，提交被内联错误拦截）；成功后核心分配独立 `127.77.x.y`、真实连接中继并生成所选有效期的首枚邀请码。任一步失败会回滚，不留孤儿网络。
4. 在网络卡片中点「添加服务」：名称（≤ 96 字节 UTF-8）、协议（TCP 或 UDP）、本地目标端口 `local_port`（房主本机 `127.0.0.1` 上的游戏端口，1–65535）、对外端口 `external_port`（成员侧回环监听端口）。同一房间内同协议的对外端口不能重复；不同协议可以同号。在线时立即下发；离线时保存在本机、上线后由核心对账同步；删除映射需二次确认。
5. 网络在线时在邀请码区域选择有效期「1 日 / 3 日 / 7 日 / 长期」、复制或点「更换」：切换有效期或更换都会先确认，确认后核心生成新密钥与新有效期，旧码立即失效；点「复制邀请码」发给朋友。网络未在线（已停止/重连中）时有效期选项与「更换」禁用并说明原因，但仍可复制当前邀请码。
6. 成员加入后出现在成员列表（设备名、在线/离线、加入时间、上次在线时间、短 ID）；点「移出」并确认会立即吊销该设备并断开其连接（即踢出成员），确认框写明：**只吊销该设备、邀请码不会因此失效；若要阻断旧邀请码请使用「更换」邀请码**。
7. 房主客户端关闭或断网后房间保留、成员看到「房主离线」；重新打开并连上后房间与服务自动恢复，成员无需重新加入。界面目前不提供「关闭房间 / 删除网络 / 成员主动退出 / 编辑已有服务」入口（核心 API 具备；可删除映射后重新添加；命令行对应 `room close`、`network rm`）。
8. 其他页面：「设置」→「本机与启动」可设设备名称（下次导入邀请码时作为设备名上报）、启动时自动连接已启用的网络、查看只读回环网段 `127.77.0.0/16`；「数据与安全」显示凭据存储/日志（仅内存、最多 500 条）/回环/版本说明，真实模式没有「重置演示数据」；「日志」页支持级别/范围/关键词筛选、复制当前日志、清空（二次确认）；「关于」页显示 Wails v2.17.4、Go 运行时版本、`Windows DPAPI（secrets.dat） · 数据目录 %APPDATA%\GameLink`，可「复制诊断信息」。

**成员界面走查**

1. 打开客户端，在「网络 / 隧道」页右上角点「导入邀请码」并粘贴房主发来的 `GLI1-...`；校验和错误、版本不支持、已过期或邀请无效等错误由核心以中文说明内联展示，不会继续加入。
2. 导入成功后核心按邀请码内地址与证书指纹固定拨号，生成/复用设备种子并存入 DPAPI，完成成员加入/恢复；随后在 `127.77.x.y` 上为每个服务建立 TCP/UDP 回环监听。界面每 1.5 秒轮询刷新状态与服务；房主自己的房主网络邀请码会被核心拒绝。
3. 网络卡片展示可点击复制的连接地址 `127.77.x.y:external_port`（每个已声明服务一条）与状态（连接中 / 在线 / 房主离线 / 异常等）。房主离线时状态胶囊变为「房主离线」并提示；部分回环端口监听失败会在面板告警并写入日志（核心后台每秒重试）；停止网络时回环转发暂停。
4. 在游戏中添加服务器/直连：地址填 `127.77.x.y`，端口填 `external_port`。若游戏同时需要 TCP 与 UDP，确认房主已分别声明两条服务。
5. 被房主「移出」、房间关闭或邀请码更换后，客户端会提示并进入终态、停止自动重连；房主更换邀请码后重新导入新码可恢复（由核心处理）。普通断线会自动退避重连；邀请码过期不影响已加入设备继续使用。若服务端以纯内存模式（`--no-state`）重启且房主尚未重新登记同一邀请码：**已加入成员**的自动恢复在有限宽限（`client.Options.InviteInvalidGrace`，默认 15 秒）内按可重试瞬态继续重试，不立即判为「邀请码已被更换」；宽限耗尽后的下一次 `INVITE_INVALID` 才进入终态并提示索取新邀请码。首次导入的 `INVITE_INVALID` 仍立即失败。

> 界面具体文案以 [`desktop/README.md`](desktop/README.md) 与发布说明为准；上文描述的是当前实现的操作流程与行为语义。

## 安全提示（使用前请读）

Game Link 的设计目标是「受信任的小圈子自建中继」，请如实理解它的边界（完整内容见 [`docs/security.md`](docs/security.md)）：

- **中继服务端能看到明文中继内容。** TLS 1.3 只保护「客户端 ↔ 服务端」两段链路，并用证书指纹固定抵御路径上的窃听与中间人；房主与成员之间没有端到端加密，服务端不是透明管道。只在你自己或信任的人部署的服务端上使用；不要中继你不愿让运营者看到的内容。
- **邀请码是持有即凭证。** 谁拿到它，谁就能在有效期内、成员上限内以新设备加入并访问房间内房主声明的全部服务。请走私聊/当面渠道，不要发公开群、截图或仓库。
- **邀请码过期不会移除已加入成员。** 过期只阻止新设备加入；已加入设备凭设备身份继续，直到被踢、房间关闭或设备被吊销。
- **踢人不重置邀请码。** 踢出只吊销被踢的那台设备；泄露的旧邀请码仍可被其他新设备使用。怀疑邀请码泄露时请「踢出可疑设备 + 更换邀请码」，并确认服务端启用了 `state_file`（纯内存模式重启会丢失吊销记录）。更换邀请码会清空吊销墓碑：被踢设备若拿到新邀请码可重新加入，所以新码同样只发给信任的人。
- **建房密钥是房主的最高权限凭证。** `gamelink-server init` 只显示一次，服务端只保存派生公钥，丢失不可找回；泄露即等于把该服务端上全部房间的房主能力交给对方。请离线妥善保管；泄露后轮换房主公钥，必要时重新生成服务端证书并重新分发邀请码。
- **没有 2FA、多房主或加入审批。** 每台服务端只有一个房主主体；房间内所有成员都能访问房主声明的所有服务。不要用 Game Link 承载需要更强身份治理的业务。
- **按最小权限运行服务端。** 非 root、只读根文件系统、仅开放 UDP 端口、保护配置/证书/状态文件、不在日志中记录密钥或负载；使用 Docker 时注意端口发布可能绕过 UFW，详见 [security.md](docs/security.md) 第 6 节。

## 文档索引

| 文档 | 内容 |
|---|---|
| [`docs/protocol.md`](docs/protocol.md) | 协议与共享基础规范 v1（权威契约）：传输层、帧格式、全部消息、权限矩阵、房间状态机、TCP/UDP 中继、错误码、安全要求、邀请码与密钥格式、配置默认值、测试向量 |
| [`docs/architecture.md`](docs/architecture.md) | 架构说明：组件与职责、拓扑与数据流、认证、房间模型、寻址约束、TCP/UDP 数据平面、资源上限、密钥与数据分布、已知限制 |
| [`docs/deploy-docker.md`](docs/deploy-docker.md) | 用 Docker / Docker Compose 部署服务端：v0.1.1 默认 8443/udp（非 root、无任何 capability，`init --listen 0.0.0.0:8443`）、D1 历史、init、目录与挂载、host 网络、防火墙、备份、从 v0.1.0 的 443 升级迁移、轮换、排障 |
| [`docs/deploy-systemd.md`](docs/deploy-systemd.md) | 用 systemd 在 Linux 主机上部署服务端（默认仍 443/udp，由 ambient capability 绑定）：专用用户、安装、加固单元、防火墙、备份、升级、轮换、恢复 |
| [`docs/security.md`](docs/security.md) | 威胁模型、链路加密边界、邀请码泄露与吊销语义、建房密钥保管与轮换、服务端加固清单、Docker + UFW 风险、已知限制 |
| [`docs/development.md`](docs/development.md) | 开发与测试：工具链脚本、构建/测试命令、仓库结构、测试分层、本地联调、编码与文档约定、提交前自查 |
| [`docs/faq.md`](docs/faq.md) | 常见问题：与 port-forward/VPN 的区别、游戏连接、邀请码与踢人、部署运维、错误码与排障 |
| [`docs/release.md`](docs/release.md) | 发布清单与发布说明（当前 **v0.1.1**）：D1–D4 修复与桌面 0.1.1、源码与二进制位置、校验值、构建/使用命令、已执行验证证据、未实跑边界、发布检查表；v0.1.0 历史见下 |
| [`docs/release-v0.1.1.md`](docs/release-v0.1.1.md) | v0.1.1 简版发布说明：D1–D4 修复要点、产物校验值、升级提醒（Docker 8443、原生 443）、验证与未实跑边界 |
| [`docs/release-v0.1.0.md`](docs/release-v0.1.0.md) | v0.1.0 发布清单与发布说明（历史存档，不适用于 v0.1.1） |
| [`docs/final-acceptance.md`](docs/final-acceptance.md) | v0.1.0 最终集成验收报告（历史记录，**不适用于 v0.1.1**）：当时复跑命令与实测结果、v0.1.0 产物大小/SHA-256、协议与安全边界核对、真实二进制冒烟、集成清理项与未实跑边界 |
| [`docs/final-acceptance-v0.1.1.md`](docs/final-acceptance-v0.1.1.md) | **v0.1.1 最终集成验收报告（当前）**：提交与 31 个文件变更面、版本一致性、根/桌面质量门与 D4/QA09/QA10 实测、exe 大小/SHA-256/PE 资源、D1–D4 状态、仍待 Linux 实机复测的边界与 captain 发布交接清单 |
| [`docs/server-retest-v0.1.1.md`](docs/server-retest-v0.1.1.md) | v0.1.1 Linux 聚焦复测任务书：无 `.git` 归档整套测试、`-race`、D3 Linux 分支、D4 多轮稳定、新默认 Compose 8443/udp 的 B1–B8 全流程、systemd 抽检与外部可达性条件项、安全规则与报告格式 |
| [`docs/server-test-agent-brief.md`](docs/server-test-agent-brief.md) | v0.1.0 Linux 实机测试任务书（历史存档；顶部指向 v0.1.1 复测任务书） |
| [`SECURITY.md`](SECURITY.md) | 漏洞报告流程、支持版本、处理范围、安全模型要点与披露约定 |
| [`LICENSE`](LICENSE) | MIT 许可证 |
| [`tests/QA-REPORT.md`](tests/QA-REPORT.md) | 独立安全审查与端到端验证报告（QA；含 v0.1.0 的 F1/F2 缺陷记录、复验与未实跑项，v0.1.1 最终回归见其 v0.1.1 章节） |

## 仓库结构

```text
.
├── README.md                 本文件
├── docs/                     中文文档（protocol.md 为协议契约，其余见上表）
├── pkg/
│   ├── zbase32/              z-base-32 编解码
│   ├── protocol/             帧/消息/ID/错误码/密钥签名/限额/UDP 数据报与重组器
│   ├── invite/               邀请码 GLI1-... 编解码、校验和、有效期
│   ├── config/               服务端/客户端/限速配置模型
│   └── transport/            自签证书、指纹固定 TLS、TOFU、QUIC 参数
├── server/  cmd/gamelink-server/    中继服务端实现与入口（init / run）
├── client/  cmd/gamelink-client/    客户端核心（回环映射）与测试 CLI
├── desktop/                 Windows 单 exe 图形客户端（Wails v2）
├── deploy/                  Dockerfile、docker-compose.yml、systemd unit 与示例配置
├── tests/                   端到端 / 安全测试与 QA-REPORT.md
├── scripts/                 bootstrap-go.ps1、go.ps1、check.ps1
├── .github/workflows/ci.yml CI：Linux Go 检查/测试/构建、Linux 竞态检测、Windows 桌面测试与单 exe、Docker 镜像构建
├── docs/release.md          发布清单与发布说明（当前 v0.1.1）
├── docs/release-v0.1.1.md   v0.1.1 简版发布说明
├── docs/server-retest-v0.1.1.md  v0.1.1 Linux 聚焦复测任务书
├── LICENSE                  MIT 许可证
├── SECURITY.md              漏洞报告与安全策略
├── go.mod / go.sum          根模块 github.com/game-link/game-link（Go 1.27.5，quic-go v0.67.0 固定）
└── .gitignore               忽略工具链、缓存、产物、真实密钥/证书/配置/日志
```

## 构建与测试

根模块（服务端、客户端核心、共享包）只需 Go 1.27.5。Windows 下系统 PATH 不要求装 Go，仓库脚本会把固定版本工具链与缓存隔离安装到被忽略的 `.tools/`：

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1   # 下载并校验 go1.27.5 到 .tools/go（幂等）
pwsh -NoProfile -File scripts/go.ps1 test ./...  # 运行全部测试
pwsh -NoProfile -File scripts/go.ps1 vet ./...   # 静态检查
pwsh -NoProfile -File scripts/go.ps1 build ./... # 构建全部包与命令
pwsh -NoProfile -File scripts/check.ps1          # gofmt + vet + test + build 一键质量门
```

Linux / macOS / CI 安装 Go 1.27.5 后直接运行同名 `go test ./...`、`go vet ./...`、`go build ./...`；对外分发的服务端与客户端 CLI 二进制一律加 `-trimpath` 构建（如 `go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client`），避免把构建机绝对路径写进二进制；桌面端构建脚本同样使用 `-trimpath`。临时构建产物只放在被忽略的目录（`.tools/bin/`、`dist/` 等），不要遗留在仓库根或带入发布包。`desktop/` 是独立工程，按 [`docs/development.md`](docs/development.md) 与 `desktop/README.md` 单独构建。完整说明（工具链细节、本地联调、测试分层、提交前自查）见 [`docs/development.md`](docs/development.md)。

**持续集成**：[`.github/workflows/ci.yml`](.github/workflows/ci.yml) 定义了四个作业——Linux 上的 `gofmt`/`go vet`/`go test` 与 `-trimpath` 构建服务端和客户端 CLI；Linux 上的 `go test -race`；Windows 上的前端测试与构建、桌面 Go 检查、`-trimpath` 打包 `GameLink.exe`（未签名 CI 产物）；以及仅构建不推送的 Docker 镜像构建。工作流文件已通过本地 YAML 解析检查，但本地环境无法运行 GitHub Actions，首次运行结果以 GitHub Actions 为准。

## 已知限制

- 不是 VPN / 端到端加密工具；中继服务端可见明文，并能看到客户端 IP 与流量元数据。
- 每台服务端只有一个房主主体（无多租户、无 2FA）；同一房间第二个房主会话会接管第一个，建议每个网络只运行一个房主实例。
- 邀请码过期不撤销既有成员；踢人只吊销设备、不重置邀请码，且纯内存模式重启会丢失吊销墓碑；更换邀请码会清空墓碑。
- 房间内无按成员的服务级 ACL：房主声明的服务对该房间所有成员可用。
- 成员加入无人工审核（持有有效邀请码即可，直到成员上限）。
- UDP 不可靠：超过约 1160 字节（默认配置）的 UDP 消息被分片，丢一片即整条丢弃；不转发局域网广播/组播发现。
- 成员映射地址仅 IPv4 回环 `127.77.0.0/16`；图形客户端仅 Windows，无移动端；非 Windows 的客户端密钥文件回退仅供测试。
- 限速默认值面向小圈子，NAT 后共享出口 IP 或 Docker 桥接代理可能造成误伤或共享限速桶，可按需调整并使用 host 网络模式。
- **Docker 部署默认端口为 8443/udp，不是 443**：v0.1.1 起 compose 模板以非 root + 无任何 capability 运行，`init` 必须带 `--listen 0.0.0.0:8443`；防火墙、云安全组、客户端服务器地址与邀请码都使用 8443。原生/systemd 仍默认 443/udp。对外 443 需自行在宿主机做保留真实源 IP 的 UDP 重定向（v0.1.1 未实现、未验证）或改用 systemd；详见 [`docs/deploy-docker.md`](docs/deploy-docker.md)。
- 图形客户端 exe 未签名，首次运行可能出现 Windows SmartScreen 提示；真实桌面窗口的自动启动/点击验证尚未完成，需人工复核；界面暂不提供关闭房间、删除网络、成员主动退出、编辑已有服务（可删映射后重加）；桌面日志仅内存（最多 500 条，重启清空）；完整清单见 [`desktop/README.md`](desktop/README.md) 第 7 节。
- **验证边界（如实披露）**：开发环境为 Windows。v0.1.0 的真实 Linux 实机测试暴露了 D1–D4；v0.1.1 已修复并有 Windows 开发机的单元/多轮/静态验证证据（D1 默认改 8443 且无 `cap_add`；D2 无 `.git` 归档副本的 QA10 通过；D3 非 Windows 测试回退断言已改，但 Linux 分支未在 Windows 执行；D4 两个重连测试各 20 轮通过；桌面端 0.1.1 重建），但本机仍未实跑 **v0.1.1 的真实 Linux Docker 8443 构建/启动/健康/E2E**、`go test -race`、Linux 专属属主保留测试（`server/init_owner_unix_test.go`）、D3 的 Linux 分支、D4 的 Linux 多轮、真实 systemd 启动与外部主机可达性；CI 工作流已配置 Linux 作业但未在 GitHub Actions 实跑。上述 Linux 项由外部测试机按 [`docs/server-retest-v0.1.1.md`](docs/server-retest-v0.1.1.md) 复测，结果交回前不得写成实机通过；Docker/systemd 首次部署请按 [`docs/deploy-docker.md`](docs/deploy-docker.md) / [`docs/deploy-systemd.md`](docs/deploy-systemd.md) 逐项验证。最终 QA 回归见 [`tests/QA-REPORT.md`](tests/QA-REPORT.md) 的 v0.1.1 章节；最终集成验收、提交面与发布交接见 [`docs/final-acceptance-v0.1.1.md`](docs/final-acceptance-v0.1.1.md)，详情与历史见 [`docs/release.md`](docs/release.md)。

更多问答见 [`docs/faq.md`](docs/faq.md)，设计与取舍见 [`docs/architecture.md`](docs/architecture.md) 与 [`docs/protocol.md`](docs/protocol.md) 第 13 节。

## 许可证

本项目以 [MIT License](LICENSE) 发布，版权归 Game Link contributors 所有。第三方依赖（如 `github.com/quic-go/quic-go`、Wails、React 等）遵循各自许可证，详见 `go.mod`、`desktop/go.mod`、`desktop/frontend/package.json` 与对应依赖仓库。安全问题的私密报告方式见 [`SECURITY.md`](SECURITY.md)。
