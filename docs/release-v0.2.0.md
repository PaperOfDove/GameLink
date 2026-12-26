# Game Link（鸽链）v0.2.0 发布说明与升级指南

> **历史存档注记（v0.2.1 时添加，v0.2.2/v0.2.3/v0.2.4 更新，2026-12-25）**：**v0.2.5 更新（2026-12-27）**：当前版本为 **v0.2.5**（功能版本：官方扩展框架与扩展页、Windows 虚拟局域网扩展、服务端可选 VLAN 能力、测试同步修复 LN-R024-01、静态界面文案精简；协议仍 `gamelink/2`；服务端 `0.2.5`、客户端核心/CLI `2.0.5`、桌面 `0.2.5`）。当前文档见 [`release-v0.2.5.md`](release-v0.2.5.md)、[`release.md`](release.md)、[`server-retest-v0.2.5.md`](server-retest-v0.2.5.md)、[`extensions-vlan-guide.md`](extensions-vlan-guide.md) 与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §13。本注记下面的「当前 v0.2.4」「发布状态/未实跑」等表述是该注记添加时的历史状态，不适用于 v0.2.5；本文版本号、哈希、结论仅属历史。本文是 **v0.2.0** 发布时的原文，仅作历史基线与 v0.1.x→v0.2.x 不兼容/兼容矩阵参考。文中版本号、exe 大小/SHA-256/PE、源码归档、验证数字与发布状态**均针对 v0.2.0，不是 v0.2.4 的校验值或当前发布状态**。v0.2.1/v0.2.2/v0.2.3 的发布说明归档于 [`release-v0.2.1.md`](release-v0.2.1.md)、[`release-v0.2.2.md`](release-v0.2.2.md)、[`release-v0.2.3.md`](release-v0.2.3.md)（v0.2.3 已冻结并完成外部 Linux 复测）。**当前 v0.2.4**（测试可靠性补丁：修复 LN-R023-01 测试夹具端口复用、记录低风险已知限制 LN-R023-02；协议仍 `gamelink/2`；服务端 `0.2.4`、客户端核心/CLI `2.0.4`、桌面 `0.2.4`）见 [`release-v0.2.4.md`](release-v0.2.4.md)（简版发布说明与升级指南）、[`release.md`](release.md)（发布候选清单）、[`server-retest-v0.2.4.md`](server-retest-v0.2.4.md)（A5 长压最高优先、A3 多轮完整 `-race` 回归与 0.2.4 冒烟任务书）与 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §12（v0.2.4 独立复验）。**v0.2.3 外部 Linux 复测（2026-12-25 18:55–19:28 CST，外部测试方交回的 `retest-report-v0.2.3.md`）**：总体 FAIL 仅因 LN-R023-01（QA04 `-count=200` 1/200 夹具端口冲突，已由 v0.2.4 修复）；**LN-R022-01 已由外部真实 `-race` 关闭**（完整 `-race ./...` 8/8 轮、定向压力全过）；LN-R021-01 保持关闭；LN-001/002/003 继承 PASS；B1–B4 与 C1–C4 PASS（含 B4/C-upgrade v0.2.0→v0.2.3 保数据升级）；D/W `NOT RUN`。v0.2.4 与 v0.2.3 数据兼容；v0.2.0–v0.2.3→v0.2.4 保数据升级，v0.1.x 仍不兼容。 下文正文保留 v0.2.0 原文，其中指向 `release.md`/`server-retest-v0.2.0.md` 的链接语义以各文件顶部说明为准。

> **版本**：`0.2.0`（协议 `gamelink/2`；服务端 `0.2.0`、桌面 `0.2.0`、客户端核心/CLI `2.0.0`）　**发布日期**：2026-12-25（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是面向用户、部署者与升级者的简版发布说明；完整发布清单、交付物位置、执行证据、发布检查表见 [`release.md`](release.md)。协议规范见 [`protocol.md`](protocol.md)（v0.2，`gamelink/2`），安全边界见 [`security.md`](security.md)，Linux 外部复测见 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)。v0.1.1 与 v0.1.0 的说明只作历史存档：[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.0.md`](release-v0.1.0.md)。
>
> 文中所有地址、域名、密钥、指纹、邀请码均为占位符或合成示例；**不要在真实部署中照抄任何示例密钥/邀请码**。
>
> **发布状态（冻结后）**：captain 已在最终发布提交上创建 annotated `v0.2.0` 标签，并在本地 `dist/` 生成、冻结 v0.2.0 源码归档与含实际 SHA-256 的 `SHA256SUMS`（归档哈希见随附文件，不内嵌进归档）。仓库未配置远端，推送与 GitHub Release 上传由维护者执行；未签名 exe 作为附件单独上传。真实 Linux 复测与真实 Windows 桌面人工复核仍未完成，本文不宣称这些项目已通过。

## 1. 本版要点

v0.2.0 是协议与数据模型的大版本升级：在保留「房主零入站、成员回环映射、单 UDP 中继、自建小圈子」定位的同时，引入**持久化网络与角色治理**。v0.1.x 与 v0.2.0 **不兼容**——服务端与**所有**客户端必须一起升级，旧数据不迁移。

| 领域 | v0.2.0 变化 |
|---|---|
| 协议 | `ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、坐标系全部 `gamelink/v2/*`；控制帧默认 `max_control_payload=131072`（范围 65536..1048576，硬上限 1 MiB） |
| 持久化网络 | 网络由服务端 `state_file`（`version: 2`）持久化：网络/宿主资料/成员角色与资料/隧道参数与锁/配额/保留标记/邀请记录/封禁指纹；**房主关闭客户端/断网只离线**，成员保持在线、成员自有隧道继续可用；房主重连恢复、第二房主会话接管（旧会话 `REPLACED`）；只有房主显式 `NETWORK_DELETE`（界面「删除网络」/CLI `network delete`）才删除网络、成员、隧道、邀请与封禁；无 `NETWORK_CLOSE`。v1 配置/状态被明确拒绝且不覆盖旧文件 |
| 四级角色 | 房主（1）/管理员（2）/玩家（3）/访客（4），JSON 整数；服务端每次请求按当前角色强制。管理员仅管理玩家/访客（玩家↔访客）、锁定/解锁（仅 admin 级）/删除玩家隧道，不能管理管理员/房主、不能授予管理员、不能编辑/启停他人隧道；玩家自建至多 2 条自有隧道；访客不能建隧道/发邀请；任何邀请码加入一律先为访客 |
| 每成员独立邀请码 | 每个身份同一时刻一张 `active`；房主/管理员 1 日/3 日/7 日/长期，玩家固定 **600 秒**；再次生成替换自己的旧码、可撤销；记录只含元数据且按角色可见范围过滤，服务端只存密钥哈希，明文仅本地生成并只展示给本人；角色变更使该成员自己的码 `invalid/role_changed`，被移出使该成员创建的码 `invalid/inviter_removed`；每网络历史上限 128，active 永不淘汰 |
| 设备指纹绑定/永久拉黑 | Windows 由 `MachineGuid` + SMBIOS UUID（均不可得时卷序列号）派生不可逆哈希；原始标识不落盘/不上送/不进日志。同网络同指纹唯一（含离线记录）；移出成员 = 删除其隧道、作废其创建的邀请、立即断开并**在本网络永久拉黑其指纹**（`DEVICE_BANNED`，加入/恢复均拒）；**替换/撤销/新邀请码都不解除拉黑**，只有删除网络清除；重启服务端拉黑仍在（`state_file` v2）。客户端启动/每次连接前比对：本机指纹变化立即作废本地旧身份并进入终态 `FINGERPRINT_CHANGED`，旧服务端记录离线留待移出，新指纹需新邀请码 |
| 多所有者隧道与中继 | 房主、管理员、玩家都可拥有自己的隧道；任何已绑定成员（含访客）可访问**非自有且在线**的隧道；每位成员只在本机 `127.77.x.y` 映射他人的在线隧道，自己的不映射；所有者只拨号自己登记的 `127.0.0.1:local_port`；TCP 半关闭/错误码逐跳传播（`OWNER_OFFLINE`/`TUNNEL_DISABLED`/`TUNNEL_LOCKED`/`QUOTA_DISABLED`/`GUEST_RETAINED`/`LOCAL_CONNECT_FAILED` 等）；UDP 按所有者连接隔离 `route_id`、逐跳改写、防伪造、分片不重组，不可路由静默丢弃；**房主离线时成员自有隧道仍可用** |
| 锁定/配额/访客保留 | 管理员锁玩家隧道（`admin` 级）；房主锁管理员/玩家隧道（`host` 级，可升级 admin 锁）；解锁：房主任意级别、管理员仅 `admin` 级；锁不改变 `enabled`、立即回收活动流/路由，所有者仍可停用/改参数/删除；管理员/玩家降为玩家时按 `(created_at DESC, service_id DESC)` 保留最新 2 条免配额（原本启用的继续在线），超额者 `quota_disabled=true` 强制离线但保留 `enabled`，总数 ≤2 时重算自动恢复（若仍启用）；降为访客的全部自有隧道 `guest_retained=true`、强制 `enabled=false`、仅可删除（一切启停/改参数 `TUNNEL_RETAINED`），升回不自动启用 |
| 昵称/设备名 | 全局昵称 trim、显示宽度 ≤16 列（CJK/全角/emoji 2 列、ASCII 1 列；组合/ZWJ/VS16/国旗按协议计宽）、UTF-8 ≤128 字节、允许重名/可清空；实时同步所有在线身份、离线重连补齐；设备名自动采集且只读（失败回退 `Windows-PC-xxxx`）；有昵称主显示昵称+下方小字设备名，无昵称只显示设备名（成员、隧道所有者、邀请创建者统一） |
| Windows 托盘 | 单 exe 原生通知区（`energye/systray`，纯 Go Win32，无 cgo/额外运行时）：左键单击/双击显示窗口；右键「显示主窗口 / 开启动态 开启或关闭所有隧道 / 退出 Game Link（直退）」；批量项仅统计已在线网络的自有非保留隧道：任一启用→全部停用（被锁也可停用）；否则仅启用无锁/非配额/非保留且有资格者，跳过项如实报告（`TUNNEL_LOCKED`/`QUOTA_EXCEEDED`/`TUNNEL_RETAINED`），**绝不绕过**；无目标置灰；隐藏到托盘不调用核心 `Close` |
| 关闭偏好 | 「每次询问（默认）/最小化到托盘/直接退出」，原子持久化于 `desktop.json`；询问框默认焦点「最小化到托盘」、Esc 同样最小化、可勾选「不再询问，记住我的选择」（未勾选不保存、下次仍询问）；OS 关机/注销直接放行；退出真实释放连接/监听/goroutine 且不删除远端网络 |
| 客户端数据/密钥 | `config.json` `version: 2`；`secrets.dat` 新容器 `GLDPAPI2` + 新 entropy（旧 `GLDPAPI1` 不兼容）；`state.json` 客户端私有 `version: 2`（终态/回退设备名）；旧 v1 客户端配置/密文被拒绝 |
| 版本与产物 | `gamelink-server 0.2.0 (protocol v2)`；`gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)`；`GameLink.exe` PE `0.2.0`/`0.2.0.0`；Dockerfile `ARG VERSION=0.2.0`、CI `--build-arg VERSION=0.2.0`；新增 `docs/client-v2-api.md`、`docs/protocol-v2-notes.md`、`docs/release-v0.2.0.md`、`docs/server-retest-v0.2.0.md` |

## 2. 不兼容矩阵与升级须知（先读）

| 项目 | v0.1.x | v0.2.0 | 是否迁移/沿用 |
|---|---|---|---|
| 协议/ALPN/数据报版本 | 1 / `gamelink/1` / v1 头 | 2 / `gamelink/2` / v2 头 | ❌ 不互通；混合版本握手/HELLO 失败 |
| 签名域分离标签 | `gamelink/v1/*` | `gamelink/v2/*` | ❌ 旧密钥/签名派生不同 |
| 服务端配置 `server.json` | `version: 1`（`max_rooms` 等） | `version: 2`（`max_networks` 等新 limits/rate_limits 字段） | ❌ v1 被明确拒绝；不自动改写 |
| 服务端 `state_file` | `version: 1`（`rooms` 等） | `version: 2`（`networks`、成员角色、封禁指纹等） | ❌ v1 被拒绝启动且不覆盖；不迁移 |
| 邀请码 | `GLI1-...` | `GLI2-...` | ❌ 旧码 `INVITE_VERSION_UNSUPPORTED`；需新码 |
| 建房密钥/服务端证书 | v1 派生 + 旧证书 | v2 派生 + **新 `init` 证书** | ❌ 旧建房密钥不能认证 v0.2.0；旧证书不沿用、指纹变化 |
| 房主/成员/邀请/封禁记录 | v1 房间状态/墓碑 | v2 持久化网络/每成员邀请/指纹永久拉黑 | ❌ 全新空状态；旧记录不可导入 |
| 客户端 `config.json`/`secrets.dat` | v1 / `GLDPAPI1` | v2 / `GLDPAPI2` | ❌ 拒绝加载/不尝试解密；清空或换新数据目录 |
| 设备身份 | 设备种子+成员/吊销墓碑 | 每网络成员 ID/角色/设备种子 + 指纹哈希/拉黑 | ❌ 旧种子/成员 ID 不沿用 |
| 端口方案 | Docker 8443/udp、systemd 443/udp | **相同** | ✅ 保持（Docker `init --listen 0.0.0.0:8443`；systemd 默认 443 + ambient capability） |
| 客户端数据文件名 | `secrets.dat`/`config.json`/`state.json`/`desktop.json` | 同名但格式升级（`desktop.json` 仍兼容读取旧版偏好文件） | 仅 `desktop.json` 的关闭/自动连接偏好可被 v0.2.0 读取；其余清空/新建 |

**升级总原则**：先停旧服务、备份并归档旧数据（仅用于审计或回滚到 v0.1.x），再**全新初始化**；不要在旧文件上原地升级，不要只升级一端。具体命令见 [deploy-docker.md](deploy-docker.md) 第 10.4 节、[deploy-systemd.md](deploy-systemd.md) 第 10.4 节与 [faq.md](faq.md) D16。

### 2.1 服务端升级（Docker 默认 8443/udp 与 systemd 默认 443/udp 均保持）

1. 停止旧服务并备份旧数据：旧 `server.json`、`certs/`（证书/私钥）、旧 `state_file`（v1）、以及旧建房密钥的离线备份。Docker 为整个 `deploy/data` 卷；systemd 为 `/etc/gamelink` + `/var/lib/gamelink/state.json`。备份加密保存。
2. 把旧运行文件移出运行目录（或改用全新空卷/空目录），确认目标路径不再有旧 `server.json`、旧证书/私钥或旧 `state.json`；保持卷/目录属主权限（Docker `65532:65532`、`deploy/data` `0700`；systemd `/etc/gamelink` `root:gamelink 0750`、私钥 `gamelink:gamelink 0600`、`/var/lib/gamelink` `gamelink:gamelink 0700`）。
3. 构建/安装 v0.2.0（`gamelink-server version` → `gamelink-server 0.2.0 (protocol v2)`），执行**全新 `init`**：
   - Docker：`cd deploy && docker compose build` → `docker compose run --rm gamelink-server init --listen 0.0.0.0:8443` → `docker compose up -d`；防火墙继续放行 **8443/udp**。
   - systemd：root 执行 `gamelink-server init --config /etc/gamelink/server.json --cert /etc/gamelink/certs/server.crt.pem --key /etc/gamelink/certs/server.key.pem --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay"`，按文档做权限收尾 → `systemctl start gamelink-server`；防火墙继续放行 **443/udp**。
4. 记录并离线保存**新**建房密钥（明文只显示一次）与**新**证书指纹（必然与旧指纹不同）。
5. 验证：`healthcheck` 退出 0；`ss -lunp` 只看到预期的 UDP 监听（Docker 8443 / systemd 443）；日志显示 v2 服务启动、无版本/状态错误；`server.json` 为 `"version": 2`；`state_file` 在首次状态变更后以 v2 生成（0600）。v0.2.0 对旧 v1 状态/配置的拒绝行为、Docker 8443 与 systemd 443 的真实 Linux 验证待 [server-retest-v0.2.0.md](server-retest-v0.2.0.md) 复测，本文不宣称已实机通过。

### 2.2 客户端升级（Windows）

1. 退出旧版客户端；备份后**清空旧数据目录**（默认 `%APPDATA%\GameLink`；或使用新的 `GAMELINK_DATA_DIR`/新数据目录）。旧 `config.json`、`GLDPAPI1` 密文、旧 `state.json` 不会被 v0.2.0 读取；不要手工复制旧 `secrets.dat`。若旧 `desktop.json` 仍想保留关闭/自动连接偏好，可保留该文件（v0.2.0 兼容读取；它不含密钥）。
2. 使用 v0.2.0 `GameLink.exe`（核对下方产物校验值）：重新「添加服务器」（地址/端口 + **新建房密钥**）→ 只做握手探测并核对**新证书指纹** → 确认并固定 → 创建新网络 → 添加隧道 → 生成并分发新的 `GLI2` 邀请码。
3. 成员：清空旧数据目录后导入新的 `GLI2` 邀请码，一律先成为访客；房主/管理员按需在成员列表调整角色（管理员/玩家/访客）。旧 `GLI1` 码、旧设备种子/成员 ID、旧网络档案全部失效；被移出/拉黑记录也随旧状态作废。
4. 命令行用户：`gamelink-client` 升级到 `2.0.0`；旧命令已改名/替换（`host add` 不再带 `--fingerprint`，改为 `host trust --fingerprint <64hex> --yes`；`service ...` → `tunnel ...`；`member import` → `import <GLI2>`；`room close` → `network delete`；`members list` → `member list`；`tunnel list` 等）。完整命令见 [`development.md`](development.md) 第 5.2 节或 `gamelink-client --help`。所有命令只用隔离的 `--data-dir` 联调；同一数据目录同一时刻只运行一个客户端进程（见 FAQ E9）。

## 3. 产物、校验值与获取方式

> 仓库与源码归档不随附预编译的 `gamelink-server`/`gamelink-client`；`GameLink.exe` 作为 Release 附件单独上传（被 `.gitignore` 忽略，不提交进 git）。**最终校验值以 Release 页面与随附 `SHA256SUMS` 为准**；源码归档（tar.gz/zip）的哈希只写在随附 `SHA256SUMS`，不内嵌在会被打进同一归档的文档中。

| 产物 | 位置 / 构建方式 | 校验信息 |
|---|---|---|
| `GameLink.exe`（Windows x64 单文件，未签名） | 发布附件；仓库构建输出 `dist/GameLink.exe`（= `desktop/build/bin/GameLink.exe`），由 `pwsh -NoProfile -File desktop/scripts/build.ps1` 生成 | **发布资产（冻结；t5 构建；t6/QA 与 release-v2 只读复核一致，未重建）**：15,782,400 字节 / 约 15.05 MB；SHA-256 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`；PE `FileVersion`/`ProductVersion=0.2.0`（固定 `0.2.0.0`）、`FileDescription=Game Link（鸽链）桌面客户端`、`ProductName=Game Link（鸽链）`。若维护者重新执行 `wails build`，以新产物的实测哈希与 `SHA256SUMS` 为准（同步更新到 `release.md`、`README.md`、`development.md` 与 `desktop/README.md`） |
| 源码归档 `game-link-v0.2.0-source.tar.gz` / `.zip` | captain 已在最终发布提交上 `git archive` 生成并冻结；顶层目录 `game-link-0.2.0/`；不含 `.git/`、`.tools/`、`node_modules/`、构建产物/缓存、真实配置/证书/密钥/状态/日志、`.agent-teams/` | SHA-256 **见随附 `SHA256SUMS`**（不内嵌自引用哈希）；Linux 测试方按 [server-retest-v0.2.0.md](server-retest-v0.2.0.md) 第 2 节校验 |
| `gamelink-server`（从源码构建） | `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.0" -o bin/gamelink-server ./cmd/gamelink-server`；Docker 镜像 `--build-arg VERSION=0.2.0`（默认） | 默认 `version` → `gamelink-server 0.2.0 (protocol v2)` |
| `gamelink-client`（客户端核心/测试 CLI，从源码构建） | `go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client` | `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)` |
| 独立 QA 报告 | `tests/QA-REPORT.md`（旧 `tests/QA-REPORT-v0.1.1.md` 归档） | 结论 PASS（Windows 可执行范围），见下 |

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# 发布候选值（t5/t6 实测）：ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2
(Get-Item .\dist\GameLink.exe).Length
# 发布候选值：15782400
```

```bash
sha256sum GameLink.exe     # 以 Release 随附 SHA256SUMS 为准
```

自行从源码重建的 exe 未必逐字节可复现；以 Release 实际产物与 `SHA256SUMS` 为准。exe 未做代码签名，首次运行可能触发 Windows SmartScreen；本文不承诺无警告，也不绕过 SmartScreen。

## 4. 验证结果与未实跑边界（如实披露）

**已在 Windows 开发机实际执行并通过的证据**（细节见 [`tests/QA-REPORT.md`](../tests/QA-REPORT.md) §4、[`release.md`](release.md) 第 3 节；测试全部使用合成证书/密钥/指纹与回环地址）：

- 独立 QA 套件（t6 重写）：`tests/` 33 个顶层测试，覆盖权限矩阵、邀请码生命周期/可见性/历史上限/明文边界、设备指纹绑定/唯一/拉黑跨重启/客户端指纹变化、`state_file` v2 持久化/房主离线/接管/显式删除、多所有者 TCP/UDP 中继与原始线协议、锁/配额/访客保留/托盘不绕过、昵称/设备名、旧版不兼容/畸形请求/资源上限与限流、无 `.git` 副本、QA09 仓库/敏感扫描与 QA10 部署静态审查。`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` → 通过（约 126 秒）。
- 根质量门 `pwsh -NoProfile -File scripts/check.ps1`（gofmt/vet/test/build，包含 `tests`）通过；`desktop/scripts/check.ps1` 通过（`tsc --noEmit`、vitest 7 文件 67 用例、vite 生产构建、Go gofmt/vet/test，含 2 个真实 `gamelink-server` v2 子进程 + 真实 `client.Manager` v2 集成测试）；`desktop` Go 集成无缓存复跑通过（FullFlow 约 1.49 s、CloseReleaseAndRestart 约 0.26 s）；根 `test ./client/... ./server/...` 通过；t2 记录 server 包覆盖率 84.1%、72 个测试函数。
- 发布候选 `dist/GameLink.exe` 只读核对：15,782,400 字节、SHA-256 `ab228e5b…da6a2`（t5 构建值；t6 与 release-v2 均只读复核一致，未重建、未启动 release exe）；PE 版本资源 `0.2.0`/`0.2.0.0`、未签名。
- 独立 QA 扫描（t6 当时）：候选 243 文件、文本扫描 232；仅精确放行合成已知答案向量（host key 2 处、邀请向量 3 处）；QA10 对 Dockerfile/compose/systemd/示例配置 v2/版本元数据静态审查全部通过。docs-v2 完成后复跑 QA09/QA10：候选 246、文本 235、二进制 8（增量来自新增/归档文档），仍为 host key 2 处、邀请向量 3 处、无新增违规，两项 PASS（`docker` CLI 不存在仍记录 `DOCKER-UNAVAILABLE`）。QA 未发现阻断/高/中产品缺陷；5 条观察的处置：文档口径由 docs-v2 升级；`deploy/docker-compose.yml` 注释措辞属部署文件、未改并已报告；其余（同秒接管 revision 不增为协议允许、客户端私有 `state.json` 容错、DPAPI v2 魔数 `GLDPAPI2`）已在文档中如实说明。

**未在真实环境执行、不得写成已通过的边界**：

1. **真实 Linux Docker 8443/udp 全流程**：`docker build`/镜像版本、compose 以非 root `65532` + host 网络 + 只读根文件系统 + 无 capability 初始化（`init --listen 0.0.0.0:8443`）、`healthy`、`ss -lunp`、`state_file` v2 落盘/重启恢复、优雅停机、v0.1.x 全新初始化升级、备份恢复与完整 TCP/UDP E2E。本机无 Docker CLI，仅静态审查。
2. **真实 Linux systemd 443/udp**：非 root `gamelink` + `CAP_NET_BIND_SERVICE` 绑定、`ProtectSystem=strict`/`StateDirectory`/`ReadWritePaths`、`healthcheck`、SIGTERM 优雅停机与重启恢复、v0.1.x 全新初始化升级。本机无 systemd。
3. **`go test -race -count=1 ./...`** 与 Linux 专属 `server/init_owner_unix_test.go` 属主保留测试、非 Windows `secrets.json`/合成指纹回退测试分支的实际运行。Windows 无 gcc/cgo，`-race` 未运行；相关代码仅交叉编译/静态检查。
4. **真实硬件设备指纹**：Windows `MachineGuid` + SMBIOS UUID（及卷序列号兜底）真实读取、换主板/重装后哈希变化、真实 DPAPI `GLDPAPI2` 跨重启解密路径。自动化测试用 `Options.FingerprintFunc` 注入合成哈希；Windows 上密钥存储走真实 DPAPI（临时数据目录），但本机真实指纹变化未在物理硬件上演练。
5. **真实桌面会话**：`dist/GameLink.exe` 的 WebView2 窗口渲染/交互、通知区图标显示、左键/双击恢复窗口、右键动态菜单与置灰刷新、关闭询问弹窗（默认焦点/Esc/记住选择）、`runtime.WindowHide`/`Quit`、OS 关机/注销 `WM_QUERYENDSESSION`、任务栏普通最小化与托盘隐藏差异。t5/QA 的 CUA `systemInput=false` 且未启动 release exe；请按 `desktop/README.md` 第 7 节与本文 §5 人工复核。
6. **公网/WAN、跨 NAT、真实多台设备、丢包/路径 MTU**：全部自动化端到端在回环（`127.0.0.1`、`127.77.x.y`）完成；未验证真实公网与运营商环境。
7. **独立 OS 进程的 `gamelink-server` 重启**：桌面集成用真实 `gamelink-server` v2 子进程并重启服务器场景；QA 持久化用同进程 `Shutdown → New` 同状态文件；未另写跨进程二进制重启脚本（Linux 复测任务书包含）。
8. **`wails build` 重新打包**（由 release 流程执行；QA 仅核对 t5 候选产物）、**GitHub Actions 实际运行**（本地仅 YAML/静态检查）、**代码签名**、第三方依赖/供应链审计。

## 5. 发布后人工复核与外部复测

- **Windows 人工复核清单**（真实桌面会话，隔离数据目录 `$env:GAMELINK_DATA_DIR = <临时目录>`）：见 [README「Windows 人工复核清单」](../README.md#windows-单-exe-使用流程) 或 [server-retest-v0.2.0.md](server-retest-v0.2.0.md) 的「Windows 人工复核清单」。重点是托盘真实点击/动态菜单、关闭弹窗三态与记住选择、OS 关机放行、真实联机的邀请/角色/锁定/移出/删除流程与日志。
- **Linux 外部复测**：按 [server-retest-v0.2.0.md](server-retest-v0.2.0.md) 执行阶段 A（源码构建、完整测试、`-race`、CLI E2E：角色/邀请/指纹/拉黑/持久化/多所有者中继/锁定配额/房主离线/服务端重启）、阶段 B（Docker 8443 全流程与 v0.1.x 全新初始化升级）、阶段 C（systemd 443）、条件项外部可达性；报告结论交回前不得写成实机通过。归档完整性以交付的 `SHA256SUMS` 为准。

## 6. 已知限制（摘要，完整见安全文档与 FAQ）

- 服务端可见明文中继内容（两段 TLS 1.3，不是端到端加密/VPN）；设备指纹是客户端自算哈希，可伪造/复制，不是硬件认证或匿名化；移出后同指纹无法在本网络重新加入，但换新设备+有效邀请码可作为访客加入。
- 单房主主体、无 2FA/多房主/加入审批/按成员或服务的 ACL；邀请码是持有即凭证但仅访客；过期不撤销既有成员；网络内所有已绑定成员都可访问非自有在线隧道。
- 指纹变化/重装/换硬件会使旧本地身份作废（需新码）；纯内存模式（`--no-state`）重启丢失全部网络/角色/邀请/封禁；`state_file` 或客户端 `secrets.dat` 丢失不可从服务端/对方恢复。
- UDP 分片丢一片整条丢弃；仅 IPv4 回环映射；图形客户端仅 Windows 且未签名；Docker 默认 8443/udp、systemd 默认 443/udp；v0.2.0 与 v0.1.x 不兼容、不迁移。
- 桌面日志仅内存（≤500 条，重启清空）；浏览器 `npm run dev`/vitest 的 TS Mock 仅用于界面预览/测试，不代表真实核心；生产 exe 已裁剪 Mock 与演示数据。

## 7. 相关文档

- [`README.md`](../README.md)：总览、功能、角色权限矩阵、升级步骤、Windows 人工复核清单、安全提示、已知限制与验证边界
- [`release.md`](release.md)：v0.2.0 完整发布清单（交付物、校验值位置、构建/使用命令、执行证据、未实跑边界、发布检查表）
- [`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)：v0.2.0 最终集成验收报告（release-v2）
- [`protocol.md`](protocol.md) / [`protocol-v2-notes.md`](protocol-v2-notes.md) / [`client-v2-api.md`](client-v2-api.md)：协议契约、实现速查、客户端 API
- [`architecture.md`](architecture.md) / [`security.md`](security.md) / [`faq.md`](faq.md)：架构与状态语义、威胁模型与指纹/邀请/拉黑边界、常见问题
- [`deploy-docker.md`](deploy-docker.md) / [`deploy-systemd.md`](deploy-systemd.md)：部署、持久化备份、轮换与升级
- [`development.md`](development.md)：构建、测试、CLI 速查与本地联调
- [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)：Linux 复测任务书（含 Docker 8443、systemd 443、归档校验与 Windows 人工复核清单）
- [`tests/QA-REPORT.md`](../tests/QA-REPORT.md)：独立 QA 验证报告（v0.2.0）
- 历史：[`release-v0.1.1.md`](release-v0.1.1.md)、[`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)、[`release-v0.1.0.md`](release-v0.1.0.md)、[`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)、[`final-acceptance.md`](final-acceptance.md)、[`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)、[`server-test-agent-brief.md`](server-test-agent-brief.md)
