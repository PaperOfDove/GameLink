# Game Link（鸽链）发布清单与发布说明（v0.2.0）

> **当前版本**：`0.2.0`（协议 `gamelink/2`；服务端 `0.2.0`、桌面 `0.2.0`、客户端核心/CLI `2.0.0`）　**发布候选日期**：2026-12-25（Asia/Shanghai）　**许可证**：[MIT](../LICENSE)　**安全披露**：[`SECURITY.md`](../SECURITY.md)
>
> 本文是 v0.2.0 的发布清单与发布说明：列出本版主题与不兼容性、源码与交付物范围、预构建 exe 的校验值位置、构建/使用命令、已执行的验证证据、**未实跑边界**、已知限制和发布前检查表。简版发布与升级指南见 [`release-v0.2.0.md`](release-v0.2.0.md)；使用、部署与安全细节以 [README](../README.md)、[`deploy-docker.md`](deploy-docker.md)、[`deploy-systemd.md`](deploy-systemd.md)、[`security.md`](security.md)、[`faq.md`](faq.md) 为准。文中所有地址、域名、密钥、指纹、邀请码均为占位符或合成数据。
>
> **历史版本**：v0.1.1 的简版发布说明归档于 [`release-v0.1.1.md`](release-v0.1.1.md)，完整发布清单与说明原文归档于 [`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md)；v0.1.1 最终验收报告为 [`final-acceptance-v0.1.1.md`](final-acceptance-v0.1.1.md)，Linux 复测任务书为 [`server-retest-v0.1.1.md`](server-retest-v0.1.1.md)；v0.1.0 历史见 [`release-v0.1.0.md`](release-v0.1.0.md)、[`final-acceptance.md`](final-acceptance.md)、[`server-test-agent-brief.md`](server-test-agent-brief.md)。这些历史文档中的版本号、哈希、默认端口/能力、`GLI1` 邀请码与流程**不适用于 v0.2.0**。

## 1. 发布摘要

- **本版主题**：按已冻结、已确认的权限/持久化/托盘方案升级协议到 **`gamelink/2`**，实现**持久化网络与四级角色**、**每成员独立邀请码**、**设备指纹绑定与永久拉黑**、**多所有者隧道**、**昵称/设备名双层显示**、**Windows 原生托盘与关闭偏好**，并完成 v2 服务端/客户端核心/桌面/CLI 重写、部署示例与测试套件升级、文档与发布候选。
- **交付形态**：Go 模块 `github.com/game-link/game-link`（QUIC/UDP 单端口中继服务端 v0.2.0、客户端核心 `client` 与测试 CLI `gamelink-client 2.0.0`、共享协议包 `pkg/*` v2、`tests/` 独立 QA 套件）＋ 独立 Go 模块的 Windows 单 exe 图形客户端 `desktop/`（Wails v2.17.4，版本 `0.2.0`，内嵌 React/Vite 前端，新增 `energye/systray v1.0.3`）＋ Docker / systemd 部署模板（`ARG VERSION=0.2.0`、v2 示例配置；Docker 默认 8443/udp、systemd 默认 443/udp 保持不变）＋ 中文文档。
- **发布状态（冻结后）**：captain 已在最终发布提交上创建 annotated 标签 **`v0.2.0`**，生成并冻结 `dist/game-link-v0.2.0-source.tar.gz`、`dist/game-link-v0.2.0-source.zip` 与包含实际 SHA-256 的 `dist/SHA256SUMS`；旧 v0.1.1 源码归档/旧校验文件已移出交付目录（仍可由历史标签重建）。源码归档哈希不写入会被打进同一归档的文档，而是见随附 `SHA256SUMS`。仓库未配置远端，推送与 GitHub Release 上传由维护者执行。**真实 Linux Docker/systemd 复测、`-race` 与真实 Windows 桌面人工复核仍未完成**，本发布状态不表示这些项目已通过。

### 1.1 功能与变更总览

| 领域 | v0.2.0 实际交付（以实现/协议为准） | 主要落点 |
|---|---|---|
| 协议 v2 | `ProtocolVersion=2`、ALPN `gamelink/2`、`DatagramVersion=2`、域分离标签全部 `gamelink/v2/*`（host-key-derive、host-key-id、invite-key、host-auth、member-resume、invite-checksum、device-fingerprint）；角色 JSON 整数 1..4；控制帧默认 131072、范围 65536..1048576、硬上限 1 MiB；每网络邀请历史 128；`GLI2` 邀请码；v1 码/配置/状态明确拒绝 | `docs/protocol.md`（v0.2，1565 行）、`docs/protocol-v2-notes.md`、`pkg/{protocol,invite,config,transport}` |
| 持久化网络 | `state_file` v2（网络/宿主资料/成员角色与资料/隧道参数与锁/配额/保留标记/邀请记录/封禁指纹；`online` 不持久化）原子落盘、成功响应前写入并校验不变量；启动加载全部离线，重启恢复；v1/损坏状态明确拒绝且不覆盖旧文件；房主离线只置离线，网络保留；重连恢复/接管（旧会话 `REPLACED`/`GOING_AWAY{replaced}`）；仅显式 `NETWORK_DELETE` 删除并清除封禁；无 `NETWORK_CLOSE`；纯内存模式 `--no-state` | `pkg/config/state.go`、`server/{state,network,conn,model}.go`、`client/{host,manager_hosts,store}.go` |
| 四级角色与权限 | 房主/管理员/玩家/访客；`pkg/protocol/roles.go` 权限辅助；服务端每请求按当前角色强制（原始协议绕过客户端同样被拒）；管理员仅玩家↔访客与移出玩家/访客、锁/解锁 admin 级玩家隧道、删除玩家/访客保留隧道；不能管理管理员/房主、不能授予管理员、不能编辑/启停他人隧道；房主锁/解锁/删除/改角色/移出/查看全部邀请；玩家自建 ≤2、600 秒邀请；访客仅访问与删保留隧道 | `pkg/protocol/{roles,errors,messages}.go`、`server/{member,invite,tunnel,network}.go`、`client/manager_ops.go`、`desktop/frontend/src/lib/permissions.ts` |
| 每成员邀请码 | 每人同一时刻一张 active；房主/管理员 TTL {0,86400,259200,604800}，玩家固定 600；`INVITE_CREATE` 替换自己的旧码、`INVITE_REVOKE` 撤销（可见范围）、`INVITE_LIST` 按角色过滤；`EVENT_INVITE_STATE` 全量替换；服务端只存 `key_hash`/元数据；明文仅本地 `DPAPI` 存储并只向本人展示；角色变更 `invalid/role_changed`、移出者所创建码 `invalid/inviter_removed`；超 128 只淘汰最旧终态；所有加入为访客；过期由服务端时间派生；替换/撤销/失效/过期清除本地明文 | `pkg/invite/invite.go`、`server/invite.go`、`client/{manager_ops,store}.go`、`cmd/gamelink-client`、`desktop/.../InvitesPanel.tsx` |
| 设备指纹 | Windows：`MachineGuid`（64 位视图）+ SMBIOS Type 1 UUID（`GetSystemFirmwareTable('RSMB')`），均不可得才回退系统卷序列号；`HashDeviceFingerprint` 仅哈希，原始分量不落盘/不日志/不上送；非 Windows 为仅测试合成回退；启动 + 每次连接前比对，变化即作废本地旧凭据/种子/邀请/隧道登记并持久化终态 `FINGERPRINT_CHANGED`；服务端绑定唯一（同网络同指纹含离线 `FINGERPRINT_IN_USE`）、`MEMBER_RESUME` 校验指纹与签名、移出即永久拉黑（`DEVICE_BANNED`，加入先于邀请校验，重启/换码不解除，按网络隔离，删除网络清除） | `client/{fingerprint_windows,fingerprint_other,fingerprint,member,manager}.go`、`server/{member,network,state}.go`、`pkg/protocol/keys.go` |
| 多所有者隧道/中继 | 房主/管理员/玩家自有隧道；任何已绑定会话（含访客）可作请求者访问非自有且在线隧道；自有不建请求者映射；所有者只拨 `127.0.0.1:<本地登记 local_port>`；请求者只映射自己的 `127.77.x.y:external_port`；`STREAM_HELLO` 同格式下发至所有者；半关闭传播、流错误码 `0x2001–0x200C` 逐跳传播（`OWNER_OFFLINE`/`TUNNEL_DISABLED`/`TUNNEL_LOCKED`/`QUOTA_DISABLED`/`GUEST_RETAINED`/`LOCAL_CONNECT_FAILED`/`NETWORK_DELETED` 等）；UDP 按发送连接判定方向，每所有者连接独立 `route_id`/每请求者 `flow_id` 逐跳改写、伪造/自有/跨网络/不可路由静默丢弃、分片重组只在两端；`max_relay_streams_per_conn/owner`、`max_udp_flows_per_conn`、`max_udp_routes_per_owner`、限速/空闲回收；房主离线时成员自有隧道可用 | `server/{relay,udp,owner,conn}.go`、`client/{relay,relay_session}.go`、`pkg/protocol/{datagram,errors,limits}.go`、`desktop/live_backend.go` |
| 锁定/配额/访客保留 | 管理员锁玩家隧道 → `admin` 级；房主锁管理员/玩家 → `host` 级（可升级 admin 锁）；解锁权限（房主任意/管理员仅 admin）；锁不改变 `enabled`、立即回收、所有者可停用/改参数/删除；配额按 `(created_at DESC, service_id DESC)` 最新 2 条免配额，超额 `quota_disabled=true` 强制离线但保留 `enabled`，降级时最新 2 条原本启用的继续在线，删除使总数 ≤2 时重算自动恢复（若仍启用）；访客保留 `guest_retained=true`/强制 `enabled=false`/`quota_disabled=false`，一切启停/改参数 `TUNNEL_RETAINED`，仅删除，升回不自动启用；所有规则服务端强制、客户端预检、托盘/界面不绕过 | `server/{tunnel,relay,udp}.go`、`pkg/protocol/{roles,messages}.go`、`client/{manager_tunnels,status_impl}.go`、`desktop/live_backend.go`、前端 `TunnelsPanel`/`lib/tray.ts` |
| 昵称/设备名 | `NormalizeNickname`/`ValidateNickname`/`NicknameWidth`（16 列；CJK/全角/emoji 2、ASCII 1；组合/ZWJ 簇/VS16/国旗/肤色修饰符按协议；UTF-8 ≤128 字节；NUL/BEL/换行/零宽/BOM/非法 UTF-8 拒绝；允许重名、可清空）；`SetNickname` 实时 `PROFILE_UPDATE` 同步所有在线身份、离线重连补齐；设备名只读（计算机名清洗失败回退持久化 `Windows-PC-xxxx`）；成员/宿主/隧道所有者/邀请创建者双层显示（主昵称、下方小字设备名；无昵称回退设备名）；房主/成员快照实时更新；邀请者资料按当前角色/成员存在性解析 | `pkg/protocol/nickname.go`、`client/{fingerprint*,profile*,manager*.go}`、`server/{network,member}.go`、`desktop/frontend/src/lib/nickname.ts`、`Identity` 组件 |
| 桌面/托盘/关闭偏好 | 真实 `client.Manager` v2 接入（`live_backend.go` 映射 Statuses/服务器管理/建房/邀请/成员/角色/隧道/托盘/Close/事件订阅）；生产构建裁剪 Mock 与演示种子；`energye/systray v1.0.3` 纯 Go Win32 通知区（左键单击/双击显示，右键 显示主窗口/动态 开启或关闭所有隧道/退出 Game Link 直退）；`TunnelSwitchState` 驱动文案/置灰/逐项 ok/skipped/failed 摘要；关闭偏好 `ask/tray/quit`（默认 ask）原子持久化 `desktop.json`；`OnBeforeClose` 拦截，询问框默认焦点最小化到托盘、Esc 最小化、不再询问复选框记住选择；OS 关机/注销放行；隐藏不调用 `Manager.Close`；真实退出幂等并发安全且不删远端；`autoConnect` 持久化并在启动时 `StartEnabled` | `desktop/{live_backend,app,main,tray*,shutdown*}.go`、`desktop/shell/*`、`desktop/frontend/src/**`、`client/{tray*,manager}.go` |
| 部署/CI | Dockerfile `ARG VERSION=0.2.0`、compose 仍 host + 只读 + 无 capability + 8443/udp；`deploy/server.example.json` 升级为 v2 systemd 布局占位示例（`version=2`、v2 limits/rate_limits 全默认、占位公钥故意非法）；systemd unit 仍默认 443/udp + `CAP_NET_BIND_SERVICE`；CI `docker --build-arg VERSION=0.2.0`；`server/deploy_test.go` 收紧为 v2 断言、移除旧 v1 放行 | `deploy/Dockerfile`、`deploy/server.example.json`、`.github/workflows/ci.yml`、`server/deploy_test.go`、`deploy/docker-compose.yml`、`deploy/gamelink-server.service` |
| 测试/QA | 服务端 72 测试函数/覆盖率 84.1%（t2）；客户端核心/CLI 重写并真实联调（t3）；桌面 vitest 7 文件 67 用例 + 2 个真实集成测试（t5）；独立 QA 重写 `tests/` 为 33 个顶层测试（原始协议 + 真实 Manager + 静态审查），旧报告归档 `tests/QA-REPORT-v0.1.1.md` | `server/*_test.go`、`client/*_test.go`、`cmd/*/*_test.go`、`desktop/*_test.go`、`desktop/frontend/src/**/*.test.*`、`tests/qa_*_test.go`、`tests/QA-REPORT.md` |
| 文档 | 当前面向用户文档全部升级到 v0.2.0：README、architecture、security、faq、development、deploy-docker、deploy-systemd、SECURITY、release（本文）、新增 release-v0.2.0 与 server-retest-v0.2.0；旧发布/验收/复测/验收报告归档并加历史说明；`docs/protocol.md` 由 architect 维护、`docs/client-v2-api.md` 由 client-dev 维护（均保留） | `README.md`、`SECURITY.md`、`docs/*` |

### 1.2 组件版本字符串（以各自 `version`/`--version`/`--help` 与产物版本资源为准）

| 组件 | v0.2.0 版本标识 | 说明 |
|---|---|---|
| `gamelink-server` | `gamelink-server 0.2.0 (protocol v2)` | 默认常量 `defaultVersion="0.2.0"`；可由 `-ldflags "-X main.version=..."` 覆盖；`deploy/Dockerfile` 默认 `ARG VERSION=0.2.0`；CI `docker` 作业 `--build-arg VERSION=0.2.0` |
| `gamelink-client`（核心与测试 CLI） | `gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)` | `client.ClientVersion="2.0.0"`；HELLO 上报 `protocol=2`；`--help` 标题为 `gamelink-client 2.0.0 — Game Link（鸽链）v0.2.0 客户端核心命令行（gamelink/2）` |
| `GameLink.exe` | PE `ProductVersion`/`FileVersion=0.2.0`，固定版本 `0.2.0.0`，`ProductName=Game Link（鸽链）`，`FileDescription=Game Link（鸽链）桌面客户端` | Wails v2.17.4 构建；未签名；`desktop/wails.json` `productVersion=0.2.0`、前端 `package.json` `0.2.0` |
| 协议 | `ProtocolVersion=2`、`ALPN=gamelink/2`、`DatagramVersion=2`、`FormatVersion=2`、`ConfigVersion=2`、`StateVersion=2`、`CodePrefix=GLI2` | 见 [`protocol.md`](protocol.md)；v1 全部拒绝 |

## 2. 交付物清单

### 2.1 源码（版本库内）

- 根 Go 模块 `github.com/game-link/game-link`：`pkg/{zbase32,protocol,invite,config,transport}`、`server/`、`cmd/gamelink-server/`、`client/`、`cmd/gamelink-client/`、`tests/`、`scripts/`、`deploy/`、`docs/`、`README.md`、`LICENSE`、`SECURITY.md`、`.github/workflows/ci.yml`、`.gitignore`、`.gitattributes`、`go.mod`、`go.sum`（`golang.org/x/sys` 间接→直接，版本不变）。
- 独立 module `desktop/`：`desktop/go.mod`、`desktop/go.sum`（新增 `energye/systray v1.0.3`）、`desktop/*.go`（`live_backend.go` 真实后端、`tray*`/`shutdown*`/`shell/`、`integration_v2_test.go` 等）、`desktop/wails.json`、`desktop/scripts/*.ps1`、`desktop/frontend/`（`package.json`/`package-lock.json` 版本 `0.2.0`）、`desktop/build/`（图标与 Windows 版本资源 `0.2.0.0`）、`desktop/README.md`（由桌面工程师维护）、`desktop/.gitignore`。
- 文档：当前文档（README、architecture、security、faq、development、deploy-docker、deploy-systemd、release、release-v0.2.0、server-retest-v0.2.0、protocol-v2-notes、client-v2-api、protocol、SECURITY）与历史归档（release-v0.1.1、release-v0.1.1-checklist、release-v0.1.0、final-acceptance-v0.1.1、final-acceptance、server-retest-v0.1.1、server-test-agent-brief；`tests/QA-REPORT-v0.1.1.md`）。
- 依赖固定：Go `1.27.5`、`github.com/quic-go/quic-go v0.67.0`、`golang.org/x/sys`（版本随 `go.mod` 锁定，直接依赖）、`github.com/energye/systray v1.0.3`（仅 desktop）；Wails CLI `v2.17.4`；前端依赖由 `desktop/frontend/package-lock.json` 锁定；容器基础镜像 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot`。
- 不入库：任何构建产物、工具链、依赖目录、真实配置/证书/密钥/日志/运行数据、`.agent-teams/`（见 2.4）。

### 2.2 预构建 Windows 客户端（发布资产，不在 git 内）

| 项 | v0.2.0 值 |
|---|---|
| 发布资产 | `GameLink.exe`（Release 附件；仓库构建输出 `dist/GameLink.exe`，与 Wails 原始输出 `desktop/build/bin/GameLink.exe` 为同一文件；均被 `.gitignore` 忽略）。Windows x64 单文件，内嵌前端与图标，无安装器、无需随附 DLL/资源目录 |
| 大小 / SHA-256（发布候选） | **15,782,400 字节 / 约 15.05 MB**；SHA-256 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`（t5 以 `desktop/scripts/build.ps1` 构建；t6/QA 与 release-v2 最终集成只读复核一致，release-v2 未重建；**若 captain/维护者重新执行 `wails build`，以新产物的实测值更新本节与 `README.md`、`release-v0.2.0.md`、`development.md`、`desktop/README.md`**） |
| 校验值位置 | ① Release 随附的 **`SHA256SUMS`**（最终权威；含 exe 与源码归档）；② 本节与 [`release-v0.2.0.md`](release-v0.2.0.md) §3 的发布候选值；③ `README.md`、`docs/development.md` 与 `desktop/README.md` 记录同一候选值 |
| 版本资源 | `ProductName=Game Link（鸽链）`、`ProductVersion=0.2.0`、`FileVersion=0.2.0`、固定版本 `0.2.0.0`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`；`desktop/wails.json` `productVersion=0.2.0`、`desktop/build/windows/info.json`、`package.json`/`package-lock.json` `version=0.2.0` |
| 历史哈希（不适用 v0.2.0） | v0.1.1：15,242,752 字节 / `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`；v0.1.0：15,242,752 字节 / `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`。仅作历史，见归档文档 |
| 签名 | **未签名**；首次运行可能触发 Windows SmartScreen「未知发布者」。请核对来源与 `SHA256SUMS` 后自行决定是否运行；本文不绕过/不承诺无警告；公开签名由 release/维护者另行处理 |
| 运行要求 | Windows 10 2004 (build 19041) 及以上或 Windows 11 x64；Microsoft Edge WebView2 Runtime（Windows 11 通常自带）；普通用户权限，无需管理员；仅使用回环与出站 UDP |
| 构建方式 | `pwsh -NoProfile -File desktop/scripts/build.ps1`（npm ci → 前端 `tsc --noEmit && vite build`（生产，裁剪 Mock）→ `wails build -platform windows/amd64 production` → 复制到 `dist/GameLink.exe`；Wails v2.17.4、Go 1.27.5、Node 22+）；`desktop/scripts/check.ps1` 为桌面质量门 |
| 数据位置 | 默认 `%APPDATA%\GameLink`（`client.DefaultDataDir()`；可用 `GAMELINK_DATA_DIR` 覆盖）。v0.2.0：`secrets.dat`（DPAPI `GLDPAPI2` 密文）、`config.json`（v2 非敏感档案，含指纹哈希与自有邀请摘要）、`state.json`（v2 客户端终态/回退设备名）、`desktop.json`（关闭/自动连接偏好）；日志仅内存（≤500 条）。**v1 数据不兼容、不迁移** |

校验命令：

```powershell
(Get-FileHash .\dist\GameLink.exe -Algorithm SHA256).Hash.ToLower()
# 发布候选值（t5 构建、t6 只读核对）：ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2
(Get-Item .\dist\GameLink.exe).Length
# 发布候选值：15782400
```

```bash
sha256sum GameLink.exe     # 与 Release 随附 SHA256SUMS 对照
```

> 若从源码重新构建 exe，Wails/Go 构建未必逐字节可复现；请以实际产物和 Release 随附 `SHA256SUMS` 为准。QA 与 release-v2 均只读核对了 t5 候选产物（未重建、未启动 release exe）；桌面端 Go 源码/版本资源/生产前端自 t5 构建后未变（仅 `desktop/README.md` 更新），故保留该候选。若 captain/维护者重建得到不同哈希，必须同步本节与 `README.md`、`release-v0.2.0.md`、`development.md`、`desktop/README.md`、`server-retest-v0.2.0.md` 并生成新 `SHA256SUMS`。

### 2.3 服务端、客户端 CLI 与容器镜像（从源码构建；仓库不随附预编译二进制）

```bash
# Linux/macOS：服务端（静态、去符号、去构建机路径）与客户端 CLI
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.2.0" -o bin/gamelink-server ./cmd/gamelink-server
go build -trimpath -ldflags "-s -w" -o bin/gamelink-client ./cmd/gamelink-client
./bin/gamelink-server version    # 期望：gamelink-server 0.2.0 (protocol v2)
./bin/gamelink-client --version  # 期望：gamelink-client 2.0.0 (gamelink/2, ALPN gamelink/2)
```

```powershell
# Windows：交叉编译 Linux/amd64 服务端与客户端 CLI（仓库脚本 scripts/go.ps1 设置隔离工具链与缓存）
$env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w -X main.version=0.2.0" -o .tools/bin/gamelink-server-linux-amd64 ./cmd/gamelink-server
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client.exe ./cmd/gamelink-client
```

- **容器镜像**（Linux；v0.2.0 的 Docker 8443 默认路径本机未实跑，见第 5 节）：

  ```bash
  docker build --build-arg VERSION=0.2.0 -f deploy/Dockerfile -t gamelink-server:0.2.0 .
  # 期望：gamelink-server 0.2.0 (protocol v2)；Dockerfile 默认 ARG VERSION=0.2.0，compose build 无需额外参数
  ```

  按 [`deploy-docker.md`](deploy-docker.md) 用 compose 全新初始化（**必须先** `docker compose run --rm gamelink-server init --listen 0.0.0.0:8443`），保持非 root、只读、无 capability、host 网络；从 v0.1.x 升级按该文第 10.4 节全新初始化。CI 的 `docker` 作业只构建并打印版本（未在 GitHub 实际运行）。

- **构建卫生要求**：对外分发的 CLI 与服务端二进制一律加 `-trimpath`（Dockerfile、CI 的 `go` 作业、`desktop/scripts/build.ps1` 均已使用）。不要构建到仓库根；临时产物只放被忽略目录并在归档前清理（本机 `.tools/tmp/` 为临时工作区）。

### 2.4 不进入发布包的内容

- 工具链与缓存：`.tools/`（Go、Wails CLI、模块/构建缓存、临时目录）、`.gocache/`、`.gopath/`。
- 依赖与前端产物：`node_modules/`、`desktop/frontend/dist/`、`desktop/frontend/wailsjs/`、`desktop/frontend/package.json.md5`、`desktop/build/bin/`、根 `dist/`（exe 另作 Release 附件上传）、`bin/`、`/build/`、`/release/`、`*.exe`、`*.syso` 等。
- 真实配置、证书、私钥、运行数据与日志：`server.json`、`client.json`、`config.json`、`state.json`、`desktop.json`、`secrets.dat`、`secrets.json`（非 Windows 测试回退）、`certs/`、`deploy/data/` 下生成物、`*.pem`、`*.key`、`*.crt`、`*.log`、`*.local.json`、`.env*` 等。
- 协作状态与本地环境：`.agent-teams/`、`.idea/`、`.vscode/`。
- 这些路径由 [`.gitignore`](../.gitignore) 与 [`desktop/.gitignore`](../desktop/.gitignore) 覆盖；`desktop/build/` 下需跟踪的打包资源（图标/manifest/版本资源）仍入库。**归档/发布前请以 `git status --ignored --short` 与目录清单核实仓库根没有被忽略遗留的构建产物（例如历史遗留的 `gamelink-client.exe`、`gamelink-server.exe`）**，它们不得进入源码归档或 Release（源码归档使用 `git archive`，天然排除被忽略与未跟踪文件；exe 使用核对过哈希的 `dist/GameLink.exe`）。

## 3. 构建、测试与运行命令

### 3.1 从干净检出复现（Windows）

```powershell
pwsh -NoProfile -File scripts/bootstrap-go.ps1     # 固定 Go 1.27.5 到 .tools/go（SHA-256 校验）
pwsh -NoProfile -File scripts/check.ps1            # 根模块质量门：gofmt + vet + test（含 tests/QA）+ build
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-server.exe ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -trimpath -ldflags "-s -w" -o .tools/bin/gamelink-client.exe ./cmd/gamelink-client
pwsh -NoProfile -File desktop/scripts/check.ps1    # 桌面质量门：前端 typecheck + 67 项 vitest + vite 生产构建；Go gofmt + vet + test（含真实集成）
pwsh -NoProfile -File desktop/scripts/build.ps1    # 重新构建 dist/GameLink.exe（会覆盖现有产物；哈希可能变化，需回填校验值）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on   # 独立 QA 两轮随机顺序
```

### 3.2 使用命令（详见对应文档）

- **Windows 客户端**：运行 `dist\GameLink.exe`（v0.2.0；建议隔离数据目录 `$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-portable'`）。房主/成员/管理员/玩家/访客流程、托盘、关闭偏好与人工复核清单见 [README「Windows 单 exe 使用流程」](../README.md#windows-单-exe-使用流程)、[`desktop/README.md`](../desktop/README.md)、[`faq.md`](faq.md) E 节。
- **从 v0.1.x 升级**：阅读 [`release-v0.2.0.md`](release-v0.2.0.md) §2、[`deploy-docker.md`](deploy-docker.md) 第 10.4 节、[`deploy-systemd.md`](deploy-systemd.md) 第 10.4 节。要点：备份归档旧数据 → 全新 `init` → 空状态启动（新证书/新指纹/新建房密钥）→ 客户端清旧数据并重新加入 `GLI2` 码；不迁移旧状态/邀请/密钥。
- **服务端部署（Docker / Compose，默认 8443/udp）**：`cd deploy && docker compose build` → `docker compose run --rm gamelink-server init --listen 0.0.0.0:8443` → `docker compose up -d`；防火墙放行 8443/udp；`deploy/data` 为唯一卷（配置、证书/私钥、`data/state.json` v2）。备份/恢复/轮换/升级见 [`deploy-docker.md`](deploy-docker.md)。
- **服务端部署（原生 / systemd，默认 443/udp）**：`gamelink-server init --config /etc/gamelink/server.json --cert /etc/gamelink/certs/server.crt.pem --key /etc/gamelink/certs/server.key.pem --state /var/lib/gamelink/state.json --listen 0.0.0.0:443 --server-name "Game Link Relay"` → 权限收尾 → 安装 `deploy/gamelink-server.service`（`CAP_NET_BIND_SERVICE` ambient）→ 防火墙放行 443/udp → `healthcheck`。备份/恢复/轮换/升级见 [`deploy-systemd.md`](deploy-systemd.md)。
- **客户端 CLI（2.0.0）**：`profile show|nickname`、`host add|trust|create|networks|list|rename|rm`、`network list|show|start|stop|enable|disable|refresh|delete|remove`、`member list|role|kick`、`invite new|refresh|show|list|revoke`、`tunnel list|create|update|enable|disable|delete|lock|unlock|toggle|check-port`、`preview`、`import`、`run [--network ID] [--seconds N]`。完整用法、退出码、数据目录与「一个数据目录同一时刻只能有一个活动客户端进程」见 [`development.md`](development.md) 第 5.2 节与 `gamelink-client --help`。
- **独立 QA 复跑**：

```powershell
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_|TestQA10_' -count=1 -v
```

### 3.3 验证结果（v0.2.0；Windows 开发机实际执行并汇报的证据）

| 范围 | 实际执行结果（来源：t1–t6/t9 交付记录与 QA 报告） |
|---|---|
| 共享包（t1） | `scripts/go.ps1 test ./pkg/... -count=1` 5 包全部 ok；`vet ./pkg/...` 干净；`gofmt -l pkg` 空；`build ./pkg/...` 通过。测试向量：`GLI2-yekzr-…-f9c13-y`、指纹哈希 `1751e6f2…ff5db`、InviteKey 哈希 `c469ab7d…b6986f`、合成 host key 派生向量（只写入协议文档与测试）。 |
| 服务端（t2） | 72 个测试函数；`test ./server/... ./cmd/gamelink-server/... -count=1`、`vet`、`gofmt -l`、`build ./cmd/gamelink-server` 全通过；server 覆盖率 84.1%；`version` → `gamelink-server 0.2.0 (protocol v2)`；`test ./client/...` 联调通过。未本地实跑 Docker/镜像与 `-race`。 |
| 客户端（t3） | `client/`、`cmd/gamelink-client/` 全部重写并通过真实 server v2 联调；`ClientVersion/CLI=2.0.0`；`GOOS=linux` 交叉构建通过；t2 反馈的 `TestTunnelLockQuotaRetained` 抖动（同秒排序假设 + 旧缓存预检）已修复，复测 `-count=12` 全过；t5 根 `test ./client/... ./server/...` 通过。 |
| 桌面端（t4→t5） | `desktop/scripts/check.ps1` 通过（`tsc --noEmit`、vitest 7 文件 67 用例、vite 生产构建、Go gofmt/vet/test）；`desktop/scripts/build.ps1` 成功产出单 exe：15,782,400 字节、SHA-256 `ab228e5b…da6a2`、PE `0.2.0`/`0.2.0.0`；真实集成测试（真实 `gamelink-server` v2 子进程 + 真实 `client.Manager` v2）全部通过、可重复。 |
| 部署示例/systemd 文档（t9） | `deploy/server.example.json` 升级为 v2 占位示例；`server/deploy_test.go` 收紧断言（raw `version==2`、占位公钥非法、`LoadServer` 必失败、替换真实 v2 派生公钥后通过且等于默认值、`_comment` 含 v0.2/不兼容/8443）；`test ./server/ -run TestDeploy -count=1` 2 项 PASS、`test ./server/ -count=1` 全绿、`vet`/`gofmt` 干净。 |
| 独立 QA（t6） | 33 个顶层测试；`scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` → `ok … 126.132s` exit 0；最终 `scripts/check.ps1` gofmt/vet/test/build 全 ok；`desktop/scripts/check.ps1` exit 0；无缓存复跑桌面 Go 集成（FullFlow 1.49s、CloseReleaseAndRestart 0.26s）通过；`dist/GameLink.exe` 15,782,400 字节 / `AB228E5B…74DA6A2` 与 t5 一致；QA09 扫描 candidates=243/textScanned=232/syntheticHostKeyHits=2/syntheticInviteVectorHits=3；QA10 全子测试 PASS（Dockerfile、compose、systemd、示例配置、版本元数据、`docker` CLI 不存在记录 `DOCKER-UNAVAILABLE`）。结论 **PASS（Windows 本机可执行范围）**，无阻断/高/中产品缺陷。 |
| 文档（t7） | 当前文档重写/更新到 v0.2.0 并保留历史。自检脚本（Windows Python，仅扫描文档，不修改代码/测试）：扫描 21 个 md 文件，192 个相对链接均指向存在的文件，101 张表格列数一致且分隔行齐全，代码围栏全部闭合；28 个带锚点链接中 docs-v2 负责文档的锚点均能匹配标题，自检仅对 architect 维护的 `docs/protocol.md` 报 2 处目录锚点（脚本简化 slug 的误报，目录未改）。敏感扫描：docs-v2 负责的 README/SECURITY/docs **0 命中**；脚本仅对 `docs/protocol.md`、`docs/protocol-v2-notes.md` 报 3 处合成已知答案向量（host key 2、邀请向量 1），均属 QA09 精确放行范围，未修改 architect 文档。**实际复跑**：`scripts/go.ps1 test ./tests/ -run 'TestQA09_RepositoryHygieneAndSecretScan|TestQA10_DeployStaticReview' -count=1 -v` → 两项 PASS（t7 当时 QA09：candidates=246、textScanned=235、binaryScanned=8、syntheticHostKeyHits=2、syntheticInviteVectorHits=3、distinctIPv4Seen=31；QA10 子测试 dockerfile/compose/systemd_unit/server_example_config_v2/version_metadata_v020 全 PASS，`docker` CLI 不存在记录 `DOCKER-UNAVAILABLE`）。最终快照上的复跑以 release-v2 记录为准（[`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)）。 |
| 最终集成（t8，release-v2） | 详见 [`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)。最终快照复跑：根 `scripts/check.ps1`、`desktop/scripts/check.ps1`、`tests/ -count=2 -shuffle=on`、关键 v2 权限/持久化/多所有者/锁配额/托盘关闭测试、无 `.git` 受控源码副本全量测试与 QA09/QA10，全部通过；Linux 交叉编译与 `go vet`（`GOOS=linux`）通过（仅编译，不代表 Linux 实跑）；exe 只读复核与 t5 构建一致（未重建/未启动）；`deploy/docker-compose.yml`、`deploy/Dockerfile` 注释旧术语已修正（不改部署语义）；清理根遗留 `gamelink-client.exe`、`desktop/desktop.exe` 与 `dist/` 旧 v0.1.1 归档/旧 `SHA256SUMS`。全部最终改动与发布元数据提交 `main`；captain 已创建 annotated `v0.2.0` 标签、生成并冻结 v0.2.0 源码归档与新版 `SHA256SUMS`（归档哈希见随附校验文件）；仓库未配置远端，推送由维护者执行。 |

**QA 观察项处置（5 条，来自 `tests/QA-REPORT.md` §5）**：

1. 根 README 与通用 docs 仍是 v0.1.1 口径 → **已由本任务（docs-v2）全部升级到 v0.2.0**：README、architecture、security、faq、development、deploy-docker、deploy-systemd、release、SECURITY 重写/更新，历史文档归档并加注。`docs/protocol.md`/`client-v2-api.md`/`protocol-v2-notes.md` 属 architect/client-dev，未改。
2. `deploy/docker-compose.yml` 注释仍用旧术语“房间/成员状态” → docs-v2 当时未改（不属其范围）；**release-v2 已修复**：`deploy/docker-compose.yml` 改为“网络/成员状态”，并同步修正 `deploy/Dockerfile` 头部对 v2 状态文件内容的过时注释；仅注释措辞，不改变任何部署配置/运行语义，QA10 复跑通过。
3. 同秒接管且可见字段未变不递增 `revision` → 协议允许（§4.5.2）；测试按跨秒断言；文档按协议说明。
4. 客户端私有 `state.json` 损坏时容忍为空默认 vs 服务端 `state_file` 严格拒绝 → 文档（architecture/security/faq）分别说明两者语义与原因。
5. v2 DPAPI 魔数为 `GLDPAPI2` → 文档全部使用 `GLDPAPI2`，旧 `GLDPAPI1` 仅作“不兼容的 v1 旧格式”说明；QA 断言保持严格。

> 说明：上表是各阶段在 Windows 开发机的实测/交付记录；最终 release-v2 若重新执行根/桌面质量门或重建 exe，应以其最终记录与本文件的实际回填为准。**任何未在真实环境执行的项不得据此表写成“已通过”**（见第 5 节）。

## 4. 发布审计核对记录

### 4.1 发布文件

| 文件 | 状态 |
|---|---|
| [`LICENSE`](../LICENSE) | MIT License（Copyright (c) 2026 Game Link contributors）——未变 |
| [`SECURITY.md`](../SECURITY.md) | 支持版本更新为 `0.2.x`（`gamelink/2`；`0.1.x` 停止支持）、处理范围纳入角色/锁/配额/指纹拉黑/原始指纹泄漏/多所有者 route 伪造，明确设备指纹可伪造等已知边界、加固与升级提示——已更新 |
| [`.gitignore`](../.gitignore) / [`desktop/.gitignore`](../desktop/.gitignore) | 覆盖工具链、依赖、构建产物、真实配置/证书/密钥/日志；`desktop/build/` 打包资源可跟踪——未由 docs-v2 修改 |
| [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) | 四个作业：`go`（Linux gofmt/vet/test + `-trimpath` 构建服务端/CLI）、`race`（Linux `go test -race ./...`）、`desktop`（Windows 前端测试/构建 + 桌面 Go → `wails build -trimpath` → `dist/GameLink.exe` 未签名 CI 产物）、`docker`（`--build-arg VERSION=0.2.0` 仅构建并运行 `version`）；本地仅 YAML/静态检查，未在 GitHub 实跑 |
| [`docs/release.md`](release.md) | 本文件（v0.2.0 完整发布清单）；旧 v0.1.1 原文归档为 [`release-v0.1.1-checklist.md`](release-v0.1.1-checklist.md) |
| [`docs/final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md) | v0.2.0 最终集成验收报告（release-v2）：实测命令/结果、无 `.git` 副本与 QA09/QA10、exe 只读复核、未实跑边界与 captain 交接清单 |
| [`docs/release-v0.2.0.md`](release-v0.2.0.md) | v0.2.0 简版发布说明与升级指南（本次新增） |
| [`docs/server-retest-v0.2.0.md`](server-retest-v0.2.0.md) | v0.2.0 Linux 复测任务书 + Windows 人工复核清单（本次新增） |
| 历史归档加注 | `release-v0.1.1.md`、`release-v0.1.1-checklist.md`、`release-v0.1.0.md`、`final-acceptance-v0.1.1.md`、`final-acceptance.md`、`server-retest-v0.1.1.md`、`server-test-agent-brief.md` 顶部加历史存档/不适用 v0.2.0 说明并指向当前文档；正文保留（链接按当前文档语义注明） |
| 当前文档升级 | `README.md`（全面重写：v0.2.0 功能、角色权限矩阵、升级、Windows 人工清单、安全、文档索引、仓库结构、构建测试、限制与边界）、`docs/architecture.md`（重写：持久化网络/角色/邀请/指纹/锁配额/多所有者数据平面/上限/密钥隐私/限制）、`docs/security.md`（重写：威胁模型、指纹隐私与可伪造边界、邀请/角色/拉黑、加固/升级/应急）、`docs/faq.md`（重写：v0.2 语义、错误码表、部署/升级、托盘/关闭偏好、CLI、排障）、`docs/development.md`（重写：v0.2 结构/测试分层/CLI 速查/单进程数据目录注意事项/质量门/验证边界/编码与文档约定/发布流程）、`docs/deploy-docker.md`/`docs/deploy-systemd.md`（版本/命令、v2 配置默认值与 v2 状态、持久化备份、轮换、0.2.x 小版本升级与 v0.1.x 全新初始化升级、排障） |
| 不属 docs-v2 范围、未修改 | `docs/protocol.md`、`docs/protocol-v2-notes.md`（architect）、`docs/client-v2-api.md`（client-dev）、`desktop/README.md`（gui-dev）、`tests/`（qa）、`server/`、`client/`、`cmd/`、`desktop/`、`deploy/`、`pkg/`、`scripts/`、`.github/` |

### 4.2 部署示例与静态审查

- `deploy/server.example.json`（t9，docs-v2 未改）：`version=2`；字段名与默认值与 `pkg/config.ServerConfig/Limits/RateLimits` 一致（`max_networks=16`、`max_tunnels_per_network=32`、`max_members_per_network=32`、`max_relay_streams_per_conn=128`、`max_relay_streams_per_owner=1024`、`max_udp_flows_per_conn=64`、`max_udp_routes_per_owner=2048`、`max_control_payload=131072`、`max_datagram_size=1200`、`udp_flow_idle_seconds=60`；限速 `max_connections_per_ip=32`、`connection_attempts_per_second_per_ip=20`、`auth_failures_per_minute_per_ip=10`、`join_attempts_per_minute_per_ip=20`、`control_requests_per_second_per_conn=50`、`relay_opens_per_second_per_conn=50`、`datagrams_per_second_per_conn=1000`、`datagrams_per_second_per_network=5000`、`relay_bytes_per_second_per_network=33554432`）；路径为 systemd 布局（`/etc/gamelink/certs`、`/etc/gamelink/server.json`、`/var/lib/gamelink/state.json`）；`host_public_key` 为故意非法占位符（不是 64 hex、无建房密钥明文），直接 `LoadServer` 被拒；`_comment` 说明 v0.2/`gamelink/2`/v1 不兼容/全新 init/443 与 Docker 8443 方案保持。Docker 卷布局仍为 `deploy/data` 内 `server.json`、`certs/`、`data/state.json`（与 systemd 不同，文档已区分）。
- `deploy/Dockerfile`（t2/t9）：`ARG VERSION=0.2.0`、两阶段、`CGO_ENABLED=0`、`-trimpath -s -w -X main.version=${VERSION}`、distroless nonroot 65532、`EXPOSE 8443/udp`、`VOLUME /var/lib/gamelink`、exec 健康检查；无 `cap_add`、无 root、无整仓 COPY。compose：host 网络、`read_only`、`user 65532:65532`、`cap_drop: [ALL]`、`no-new-privileges`、tmpfs、唯一卷、`command: ["run"]`、健康检查、`restart: unless-stopped`；无 `ports:`。systemd：`Type=exec`、`User/Group=gamelink`、`ExecStart … run --config /etc/gamelink/server.json`、`CAP_NET_BIND_SERVICE` ambient/bounding、`NoNewPrivileges`、`StateDirectoryMode=0700`、`ReadWritePaths=/var/lib/gamelink`、`ProtectSystem=strict` 等；默认 443。QA10 与 `server/deploy_test.go` 在 Windows 上断言通过；**真实 Linux 运行未验证**（见第 5 节）。
- 文档/示例/占位符：README、docs、SECURITY、deploy 示例中无真实服务器地址、真实公网 IP、密钥、证书/私钥、邀请码或本机路径；仅使用 `<YOUR_SERVER_IP>`、`relay.example.com`、回环/私有地址、`%APPDATA%\GameLink`、`/etc/gamelink`、`/var/lib/gamelink` 等占位或示例；协议/测试中的合成已知答案向量保持精确放行，未新增真实格式密钥/邀请码。docs-v2 自检与 QA09/QA10 复跑记录见第 3.3 节与 t7 交付说明。

## 5. 未实跑边界（如实披露）

以下项目**没有**在当前 Windows 开发环境中实际执行；相关文档均已标注，不得把它们当作已验证通过：

1. **真实 Linux Docker 8443/udp**：本机无 Docker/Podman CLI，未执行 v0.2.0 的 `docker build`（`VERSION=0.2.0`）、compose 以非 root+host+只读+无 capability 运行 `init --listen 0.0.0.0:8443`/`up -d`/`healthy`/`ss -lunp`、优雅停机与 `state_file` v2 重启恢复、Docker 实际运行 E2E、v0.1.x→v0.2.0 全新初始化升级与备份恢复。仅通过静态断言、Go 单元测试与 QA10 静态审查（以及 v0.1.0 实机 D1 的历史结论）。**必须由外部 Linux 测试机按 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md) 阶段 B 实测确认。**
2. **真实 Linux systemd 443/udp**：`deploy/gamelink-server.service` 与 `deploy/server.example.json` 在 v0.2.0 通过静态断言/QA10；本机无 systemd，未实跑非 root `gamelink` + `CAP_NET_BIND_SERVICE` 绑定、`ProtectSystem=strict`、`StateDirectory`、`healthcheck`、SIGTERM 优雅停机与重启恢复、v0.1.x→v0.2.0 全新初始化升级。按复测任务书阶段 C 执行。
3. **真实 Linux 下的整套 Go 测试、`go test -race` 与 Linux 专属测试**：Windows 开发机无可用 C 编译器（`-race` 需 cgo/gcc；`CGO_ENABLED=0` 时报 `go: -race requires cgo`），未运行竞态检测；`server/init_owner_unix_test.go` 属主保留测试、非 Windows `secrets.json`/合成指纹回退分支均未在 Windows 执行（仅交叉编译/vet/静态检查）；`client/fingerprint_other.go` 的合成指纹语义、`tests/QA09` 的非 Windows 分支需 Linux 复测（任务书阶段 A）。CI 的 `race` 作业已配置，未在 GitHub Actions 实跑。
4. **真实硬件设备指纹 / DPAPI 路径**：Windows 真实 `MachineGuid`+SMBIOS UUID（及卷序列号兜底）读取、换主板/重装后哈希变化、`GLDPAPI2` 密文跨重启解密取回同一邀请码的真实物理硬件演练。自动化测试用 `Options.FingerprintFunc` 注入合成指纹（Windows 的密钥存储仍走真实 DPAPI 临时数据目录）；本机真实指纹变化未验证。非 Windows 指纹为仅测试合成回退，不是产品能力。
5. **真实桌面窗口 / 托盘 / 关闭弹窗 / OS 关机**：`dist/GameLink.exe`（v0.2.0）已构建并核对 PE 资源/大小/哈希，真实 `gamelink-server` v2 子进程 + 真实 `client.Manager` v2 的 App 绑定级集成测试通过；但 t5/QA 的 CUA 能力探测 `systemInput=false`，未启动 release exe、未进行真实鼠标点击通知区/右键菜单视觉刷新/WebView2 渲染/关闭询问弹窗/最小化到托盘/`WM_QUERYENDSESSION` 关机放行。需人工在可交互桌面会话按 `desktop/README.md` 第 7 节与 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md)「Windows 人工复核清单」复核。浏览器预览/TS Mock 不是真实 exe 运行截图。
6. **公网/WAN、跨 NAT/防火墙、真实多台设备、丢包/路径 MTU、公网 UDP 可达性**：所有端到端测试都在回环（`127.0.0.1`、`127.77.x.y`）与进程内/子进程完成；外部主机 UDP 可达性是复测条件项（需第二台外网主机与防火墙控制权限），否则标 `NOT RUN`。
7. **独立 OS 进程的 `gamelink-server` 二进制重启**：桌面集成以真实 `gamelink-server` v2 子进程覆盖服务器退出/重启与客户端自动恢复；QA 的持久化用同进程 `Shutdown → New` 同状态文件；未另写跨进程二进制重启脚本（任务书阶段 A 包含）。
8. **`wails build` 重新打包**：QA/文档任务未重建 `dist/GameLink.exe`（只读核对 t5 候选哈希）；release 流程若重建，需同步实际大小/SHA-256 与 PE 资源。构建未必逐字节可复现。
9. **GitHub Actions 实际运行、代码签名、第三方依赖/供应链审计、杀毒误报**：不在本版 Windows 验证范围；CI 仅本地 YAML/静态检查；exe 未签名、不绕过 SmartScreen。

## 6. 已知限制与缺陷状态

- **产品缺陷**：独立 QA（Windows 可执行范围）未发现阻断/高/中产品缺陷；t2 记录的客户端测试抖动已由 t3 修复并复测（`-count=12` 全过）；t2 遗留的 `deploy/server.example.json` v1 已由 t9 升级为 v2 示例并通过 `server/deploy_test.go`。QA 5 条观察的处置见 §3.3。
- **已知设计边界与限制**（完整见 [README「已知限制」](../README.md#已知限制)、[`security.md`](security.md) §7、[`faq.md`](faq.md)）：
  - 中继服务端可见明文中继内容（两段 TLS 1.3，不是端到端加密/VPN）；服务端可见客户端 IP、流量元数据、设备指纹哈希与邀请哈希。
  - 单房主主体、无 2FA/多房主/加入审批/按成员或服务的 ACL；任何已绑定成员（含访客）都可访问非自有在线隧道；所有者应只声明愿意让全网络成员访问的 `127.0.0.1` 端口。
  - 邀请码是持有即凭证但仅访客；过期不撤销既有成员；撤销/替换仅阻断该码的新加入，已加入成员需移出；被移出 = 每网络指纹永久拉黑（换码/重启不解除、删除网络才清除）；换新设备/新指纹 + 有效邀请码仍可加入为访客；设备指纹是客户端自算哈希可伪造/复制，不是硬件认证或匿名化；重装/换硬件使旧本地身份作废，需新码。
  - 成员加入无人工审核，直至成员上限（默认 32，含离线成员）；离线成员仍占名额与（若为玩家）配额；被移出成员的隧道被删、其创建的邀请作废，但其邀请码加入的其他成员不受影响。
  - 管理员不是第二房主：不能管理管理员/房主、授予管理员、编辑/启停他人隧道、解除房主锁；房主锁只能房主解除；所有者不能启用被锁/配额禁用/访客保留的隧道，但可停用/改参数/删除自己的非保留隧道；访客保留仅可删除；访客升回玩家/管理员不自动启用旧隧道。
  - UDP 不可靠、分片丢一片整条丢弃、不可路由/超限静默丢弃；TCP 长连接无单流空闲超时；仅 IPv4 回环映射；图形客户端仅 Windows 且未签名、无移动端、无自动更新器、无预编译 CLI 二进制；桌面日志仅内存（≤500 条）。
  - 持久化依赖磁盘：纯内存模式（`--no-state`）重启丢失全部网络/角色/邀请/封禁；`state_file` 丢失/损坏（v0.2.0 拒绝启动）需从同版本 v2 备份恢复或全新初始化；v0.1.x 数据不迁移。`state_file` 含成员设备名/昵称/指纹哈希/邀请哈希/封禁等敏感治理元数据，须 0600 并加密备份。
  - 端口方案：Docker 默认 8443/udp（非 root、无 capability），不默认提供 443/udp；systemd 默认 443/udp；对外 443 的 Docker 宿主层 UDP 重定向未实现未验证。
  - 历史 QA 观察：`deploy/docker-compose.yml` 注释曾含旧术语“房间/成员状态”（仅注释、不影响配置/运行）；release-v2 已改为“网络/成员状态”，并同步修正 `deploy/Dockerfile` 头部状态文件注释为 v2 语义。
- **安全边界声明**：设备指纹可伪造、服务端可见明文、管理员权限边界等均已在 [security.md](security.md) 与 [SECURITY.md](../SECURITY.md) 如实披露，不作为未修复缺陷；若发现实现偏离（例如绕过服务端权限/锁/配额/拉黑、越权读取他人明文密钥或原始指纹分量），请走私密报告。

## 7. 发布前检查表

| 检查项 | 状态 |
|---|---|
| 许可证（MIT）与版权行 | ✅ `LICENSE`（未变） |
| 安全策略、支持版本（`0.2.x`）与私密报告渠道 | ✅ `SECURITY.md` 已更新；无真实联系方式 |
| `.gitignore` 覆盖工具链、依赖、构建产物、真实配置/证书/密钥/日志 | ✅ 规则在库；✅ release-v2 已清理根遗留 `gamelink-client.exe`、`desktop/desktop.exe` 与 `dist/` 中旧 v0.1.1 归档/旧 `SHA256SUMS`（`dist/` 仅保留 v0.2.0 `GameLink.exe`）；归档时仍应按 §2.4 排除 `desktop/build/bin/`、`desktop/frontend/dist/`、`.tools/`、`node_modules/`、`.agent-teams/` |
| 文档/示例无真实密钥、邀请码、证书、服务器、本机路径 | ✅ docs-v2 自检（链接/围栏/表格/敏感扫描）+ QA09 复跑（见 t7 交付说明/§3.3）；历史归档正文保持原样并加说明 |
| 当前文档全部为 v0.2.0 / `gamelink/2` 口径，旧版本只作历史归档 | ✅ README、architecture、security、faq、development、deploy-docker、deploy-systemd、release、release-v0.2.0、server-retest-v0.2.0、SECURITY；`protocol.md`/`protocol-v2-notes.md`/`client-v2-api.md` 由对应 owner 提供；旧文档顶部加历史说明 |
| 服务端/桌面/客户端/协议版本一致（0.2.0 / 2.0.0 / v2） | ✅ `cmd/gamelink-server` 默认 `0.2.0`、Dockerfile `ARG VERSION=0.2.0`、CI `VERSION=0.2.0`、`client.ClientVersion=2.0.0`、桌面 PE `0.2.0`/`0.2.0.0`、wails/package/info 元数据 `0.2.0`、协议常量 2 |
| 部署示例 v2 占位符与静态审查 | ✅ QA10 / `server/deploy_test.go` 在 Windows 通过；**真实 Linux Docker/systemd 待外部按任务书复测**（§5） |
| 根/桌面质量门、独立 QA | ✅ Windows 实际执行记录见 §3.3 与 [`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)；release-v2 已在最终快照复跑根 `scripts/check.ps1`、`desktop/scripts/check.ps1`、`tests/ -count=2 -shuffle=on`、关键 v2 测试、QA09/QA10 与无 `.git` 受控源码副本全量检查，全部通过 |
| 发布候选 `GameLink.exe` 校验 | ✅ 15,782,400 字节 / `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`、PE `0.2.0`/`0.2.0.0`（t5 构建、t6 只读核对）；若 release 重建则回填新值；**最终以 Release 随附 `SHA256SUMS` 为准** |
| 最终集成验收报告 | ✅ [`final-acceptance-v0.2.0.md`](final-acceptance-v0.2.0.md)（release-v2）：范围、最终质量门与无 `.git` 副本实测证据、exe 只读复核、变更面、未实跑边界与发布交接 |
| 源码归档（tar.gz/zip）与 `SHA256SUMS` | ✅ captain 已在最终发布提交上用 `git archive` 生成并冻结 `dist/game-link-v0.2.0-source.tar.gz` 与 `.zip`（顶层 `game-link-0.2.0/`，247 个受控文件，不含 `.git/`、`.tools/`、`node_modules/`、产物/缓存/真实数据/`.agent-teams/`）和新版 `dist/SHA256SUMS`（含 `GameLink.exe` 与两个归档实际 SHA-256，三行逐一校验一致）；归档哈希不写入会被打进同一归档的文档 |
| 最终提交/标签/推送 | ✅ 最终改动与发布元数据已提交/记录在 `main`（工作区干净），captain 已创建 annotated `v0.2.0` 标签；仓库未配置远端，推送与 GitHub Release 上传由维护者执行；未签名 exe 作为附件单独上传 |
| 真实 Linux 复测（Docker 8443、systemd 443、`-race`、属主保留、非 Windows 分支、阶段 A 的 v0.2 新语义 E2E） | ⏳ **未实跑**；由外部测试机按 [`server-retest-v0.2.0.md`](server-retest-v0.2.0.md) 执行，报告结论交回前不得写成已通过 |
| Windows 人工复核（真实 WebView2/托盘/关闭弹窗/OS 关机） | ⏳ 未自动化；按 [`desktop/README.md`](../desktop/README.md) 第 7 节与任务书「Windows 人工复核清单」执行并记录 |
| GitHub Actions 实际运行、代码签名 | ⏳ 未执行；CI 仅本地静态检查 |

> 状态图例：✅ 已完成并有记录；⏳ 待后续（release-v2/维护者/外部测试机/人工）完成。本文件不把 ⏳ 项写成已通过。
>
> **发布打包规则（本次已执行）**：在最终 v0.2.0 提交上 `git archive` 生成源码包（顶层 `game-link-0.2.0/`）；把核对过 SHA-256 的 `dist/GameLink.exe` 作为 Release 附件单独上传并随附 `SHA256SUMS`。**不要**把归档哈希写进会被打进同一归档的文档（自引用问题）；`server-retest-v0.2.0.md` 因此不内嵌归档哈希，而要求测试方以交付的 `SHA256SUMS` 校验。若最终提交后重新构建 exe，请把新的实际大小与 SHA-256 同步到 `README.md`、`docs/development.md`、`desktop/README.md`、`docs/release-v0.2.0.md` 与本文件。
