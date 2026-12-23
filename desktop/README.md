# Game Link（鸽链）· Windows 桌面客户端

> 目录：`desktop/`（独立 Go module `github.com/game-link/game-link/desktop`，通过 `replace` 引用仓库根模块的 `client`、`pkg/*`）  
> 状态：**t5 `desktop-integration` 完成** —— Wails v2 桌面外壳已接入真实客户端核心（`client.Manager`），移除 Go Mock 后端；敏感凭据由 Windows DPAPI 加密保存；产出真实模式单 exe `dist/GameLink.exe`。
> 当前版本：**v0.1.1** —— 桌面端产品版本由 0.1.0 升级到 0.1.1（PE 版本资源 `0.1.1` / 固定版本 `0.1.1.0`、`about.version`、前端包版本同步；`ProductName` 不变），并重建单 exe。历史 v0.1.0 的产物哈希仍在下表保留说明。

| 界面设计预览（浏览器 TS Mock，非真实运行截图） | |
| --- | --- |
| ![网络与隧道概览](screenshots/mock-preview/01-networks-overview.png) | ![邀请码与成员](screenshots/mock-preview/02-invite-and-members.png) |
| ![运行日志](screenshots/mock-preview/03-logs.png) | ![设置与服务器指纹状态](screenshots/mock-preview/04-settings.png) |
| ![确认服务器指纹（TOFU）](screenshots/mock-preview/06-fingerprint-confirm.png) | ![关于](screenshots/mock-preview/05-about.png) |

> **关于截图**：`screenshots/mock-preview/` 是界面设计阶段的浏览器预览图（在浏览器中自动回退到前端 TS Mock 适配器，故带「演示模式」字样与虚构示例数据）。真实 exe 运行时使用 Go `LiveBackend` + 真实 `client.Manager`，**不带演示横幅与重置演示数据入口**。  
> **真实桌面窗口未完成自动化启动验证**：委派会话的 CUA 应用审批不可用（`APP_APPROVAL_UNAVAILABLE`），root 侧对 exe 的 CUA 读取亦超时（`APP_ACCESS_TIMED_OUT`）；通过 shell 启动未签名 exe 会触发 Windows SmartScreen，按安全规则未绕过。真实核心的验证证据见下文「测试与验证」。

---

## 1. 真实模式功能

侧边栏：**网络 / 隧道、日志、设置、关于**。真实模式下 `Bootstrap.mode = "live"`，界面自动隐藏所有演示模式横幅、演示邀请与「重置演示数据」。

### 1.1 网络 / 隧道
- 首次启动为空状态：概览为 0，主区域引导「创建网络 / 导入邀请码」；无服务器时创建网络弹窗引导前往设置添加中继服务器。
- 网络卡片：名称、房主/成员标签、服务器地址与备注、状态胶囊（运行中 / 已停止 / 连接中 / 重连中 / 异常）、状态开关。
- **房主网络**：
  - 端口映射列表（协议 TCP/UDP、`本地 127.0.0.1:端口 → 对外 :端口`）；**添加服务**（校验与核心一致：名称 1–96 字节、端口 1–65535、`(协议, 对外端口)` 唯一、32 条上限）；**删除映射**确认。在线时核心立即下发；离线时保存在本机、上线后由核心对账同步。
  - 邀请成员面板：有效期 **1 日 / 3 日 / 7 日 / 长期**、到期时间与剩余时长、版本号（`第 N 版`，由桌面端记录并持久化）、完整邀请码、**复制邀请码**、**更换**。切换有效期或更换都会弹出确认框，确认后调用 `client.Manager.GenerateInvite(networkID, ttl)` 生成**新密钥 + 新有效期**，旧邀请码立即失效。**网络未在线时（已停止/重连中）有效期选项与「更换」被禁用并说明原因，仍可复制当前邀请码**（核心要求在线才能向服务端登记新邀请码）。
  - 成员列表：设备名、在线/离线、加入时间、上次在线时间、成员短 ID、**移出**（确认框写明只吊销该设备、不吊销邀请码；核心同时返回 `KickNotice` 写入日志）。
- **成员网络**：
  - 连接地址面板：每个服务展示 `回环地址:对外端口`（如 `127.77.10.3:7777`，可点击复制）。核心导入后即绑定回环监听；界面 1.5 秒轮询自动获取最新服务与监听状态。
  - **房主离线**：成员网络仍在线时状态胶囊变为琥珀色「房主离线」，面板提示等待房主重新上线。
  - 部分回环端口监听失败：面板内告警并写入日志（核心后台每秒重试）。
  - 停止网络：核心停止本地监听与重连，面板提示回环转发暂停。
- 状态开关：开启调用 `StartNetwork` 并最多等待 8 秒进入在线（若仍在连接/重连则返回当前状态，提示「已开启…正在连接中继服务器…」，之后由轮询更新）；终态错误会 Toast 并刷新卡片为「异常」。关闭调用 `StopNetwork`。操作后立即刷新，真实模式下另每 1.5 秒轮询 `GetBootstrap`（窗口重新聚焦时立即刷新），成员上下线、重连与日志会自动出现。

### 1.2 中继服务器、建房密钥与 TOFU 指纹（设置页）
- **添加服务器**：地址（规范化、默认端口 443、IPv6 方括号）、备注名（可选）、建房密钥（`glhost_` + 52 位 z-base-32，拒绝非法字符/长度/全零）。后端调用 `client.AddHostServer`，密钥经 **Windows DPAPI** 进入 `secrets.dat`；界面/日志/快照只显示核心返回的掩码（`glhost_••••<末 4 位>`）。
- **编辑服务器**：可改备注（`RenameHostServer`）、更换建房密钥（`AddHostServer` 更新）；未被任何房主网络引用时可改地址（`ChangeHostServerAddress`：已固定指纹随档案迁移，未固定的待确认指纹作废）；被引用时核心以 `HOST_IN_USE` 拒绝改址与删除，界面锁定地址并禁用删除。
- **删除服务器**：仅未引用可删（`RemoveHostServer`，同时清除配置、加密密钥与待确认指纹）。
- **服务器指纹（TOFU）**：
  - 三种状态：`已固定指纹 <前缀>`（绿色）、`待确认指纹 <前缀>`（琥珀色，核心内存中已有探测结果）、`尚未固定指纹 · 首次连接前需核对`。
  - 未固定服务器提供 **验证指纹** 按钮：调用 `ProbeServerFingerprint`（核心 `ProbeHostFingerprint`，仅 TLS 握手、不发送任何帧或凭据）→ 弹出 **确认服务器指纹** 对话框展示完整 32 组十六进制 SHA-256 指纹与核对说明 → 用户点击「确认并固定指纹」后调用 `ConfirmServerFingerprint`（`ConfirmHostFingerprint`）；取消则保留「待确认指纹」状态，再次点击直接打开核对弹窗。
  - 待确认指纹仅保存在核心内存中，重启后需重新探测；已固定指纹持久化在 `config.json` 中。
  - **创建网络必须先有已固定指纹**：`CreateNetworkModal` 选中未固定服务器时显示安全提示与「前往设置验证指纹」按钮，提交被内联错误拦截；后端同样拒绝。
- **本机与启动**：设备名称（下次导入邀请码时作为 `ImportOptions.DeviceName` 上报，首次加入时的设备名写入服务端成员记录）；「启动时自动连接已启用的网络」开关（控制启动时是否调用 `StartEnabled`）；回环映射网段只读 `127.77.0.0/16`。
- **数据与安全**：凭据存储说明、日志（仅内存、最多 500 条、重启清空）、回环地址、版本。真实模式不显示「重置演示数据」。

### 1.3 创建网络、导入邀请码
- **创建网络**：校验名称 → 服务器必须已固定指纹 → `CreateHostNetwork`（核心分配随机 `network_id` 与唯一 `127.77.x.y`）→ `ConnectNetwork`（最长 25 秒等待在线）→ `GenerateInvite(ttl)` 生成首枚邀请码并保存档位/版次 → 返回网络卡片。任一步失败会回滚（`StopNetwork` + `RemoveNetwork`），不留孤儿档案。
- **导入邀请码**：`ImportInvite(code, ImportOptions{DeviceName})`。核心按邀请码内指纹固定拨号、生成/复用设备种子并保存到 DPAPI，完成 `MEMBER_JOIN`/`MEMBER_RESUME` 后在 `127.77.x.y` 为每个服务建立 TCP/UDP 回环监听；界面随即展示连接地址。格式/校验和/过期/无效邀请码等错误直接以核心的中文说明内联展示。房主端导入自己的房主网络邀请码会被核心拒绝并提示。成员被踢/房间关闭后重新导入房主更换的新邀请码可恢复（由核心处理，TS Mock 预览的重复规则仅用于界面演示）。
- 默认网络显示名为核心生成的「网络 xxxxxxxx」。

### 1.4 日志
- 真实模式日志保存在桌面后端内存环形缓冲（最多 500 条，重启清空），不落盘、不上传，不含任何密钥/邀请码明文。
- 来源：`client.Manager.Subscribe()` 事件循环 + 后端操作记录。覆盖：连接中/在线/重连中/已停止/异常状态迁移、成员加入/上线/下线/离开、踢人与被踢提示、房间关闭、服务端 GoingAway、房主离线/重新上线、回环监听失败、邀请码生成/更换、映射增删、服务器增删改与指纹固定、邀请码导入后的回环转发就绪等。
- 日志页继续支持级别/范围/关键词筛选、复制当前视图（真实运行文本）、清空（清空后端内存日志）。

### 1.5 关于
- 版本与运行环境来自真实后端：运行外壳 `Wails v2.17.4`、`Go` 运行时版本、`React 19 · Vite · TypeScript`、存储说明（`Windows DPAPI（secrets.dat） · 数据目录 %APPDATA%\GameLink`）。「复制诊断信息」包含版本/运行时/模式/网络与服务器数量。
- 关于页底部在真实模式显示「感谢每一位把朋友连进同一局游戏的房主。」；演示提示仅在 TS Mock 浏览器预览出现。

---

## 2. 快速开始

### 2.1 前置条件

| 依赖 | 版本 / 说明 |
| --- | --- |
| Windows | Windows 10 2004 (build 19041) 及以上，或 Windows 11（x64） |
| WebView2 Runtime | Microsoft Edge WebView2 Runtime（Windows 11 通常内置） |
| Go | 仓库根 `.tools/go` 的 **go1.27.5**（`pwsh -NoProfile -File scripts/bootstrap-go.ps1`） |
| Wails CLI | **v2.17.4**，固定在 `.tools/bin/wails.exe`（`build.ps1` 缺失时自动 `go install`） |
| Node.js / npm | Node 22+（验证环境 v22.23.4 / npm 10.9.9） |
| 权限 | 运行客户端**无需管理员**；构建只需普通用户 |

### 2.2 命令（PowerShell，仓库根目录执行）

```powershell
# 0) 首次：准备隔离 Go 工具链
pwsh -NoProfile -File scripts/bootstrap-go.ps1

# 1) 构建单 exe（npm ci → 前端构建 → Wails 编译 → 复制到 dist/GameLink.exe）
pwsh -NoProfile -File desktop/scripts/build.ps1

# 2) 运行真实客户端（默认数据目录 %APPDATA%\GameLink）
.\dist\GameLink.exe

#    隔离测试/便携运行：用独立数据目录（不触碰真实配置）
$env:GAMELINK_DATA_DIR = "$env:TEMP\GameLink-smoke"
.\dist\GameLink.exe

# 3) 前端独立开发 / 预览（浏览器，自动使用 TS Mock，仅界面设计预览）
cd desktop/frontend
npm ci
npm run dev        # http://127.0.0.1:5173
npm test           # vitest：单元 + 界面交互 + live 分支渲染（共 50 项）
npm run build      # tsc --noEmit && vite build → frontend/dist
cd ../..

# 4) 桌面开发模式（wails dev：Vite 热更新 + Go 实时重编；需可用桌面会话）
pwsh -NoProfile -File desktop/scripts/dev.ps1

# 5) 桌面端质量门（前端 typecheck/test/build + Go gofmt/vet/test）
pwsh -NoProfile -File desktop/scripts/check.ps1

# 6) 仅跑桌面 Go 测试（真实 server 进程内联调 + 真实 client.Manager + DPAPI）
cd desktop
pwsh -NoProfile -File ../scripts/go.ps1 test -count=1 -v ./...
pwsh -NoProfile -File ../scripts/go.ps1 vet ./...
```

`build.ps1` 开关：`-SkipInstall`（跳过 `npm ci`）、`-SkipFrontend`（跳过前端安装与构建，要求 `frontend/dist` 已存在）、`-NoDistCopy`（只输出 `desktop/build/bin/GameLink.exe`）。

### 2.3 最终产物

| 项 | 值 |
| --- | --- |
| 发布产物 | 仓库根 `dist/GameLink.exe`（Wails 原始输出 `desktop/build/bin/GameLink.exe`，两者内容一致） |
| 大小 | **15,242,752 字节（14.54 MB）**（v0.1.1 重建产物实测；与 v0.1.0 最终产物字节数相同，但哈希不同） |
| SHA-256 | `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`（v0.1.1：桌面端版本资源升级后在当前工作区执行 `pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall` 重建；`dist/GameLink.exe` 与 Wails 原始输出 `desktop/build/bin/GameLink.exe` 字节一致。**历史哈希说明**：v0.1.0 最终发布产物为 `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`，同为 15,242,752 字节，由 t9 最终集成在提交 `4f7a922` 的干净工作区连续两次 `desktop/scripts/build.ps1` 重建一致；更早的构建哈希见 [`../docs/release.md`](../docs/release.md) 与 [`../docs/final-acceptance.md`](../docs/final-acceptance.md)） |
| 形态 | 单个 exe，内嵌前端 JS/CSS/字体与图标；无安装器、无需随附 DLL 或资源目录 |
| 版本资源 | `ProductName=Game Link（鸽链）`（不变）、`ProductVersion=0.1.1`、`FileVersion=0.1.1`、固定版本 `0.1.1.0`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、版权与说明；自定义品牌图标（16–256 多尺寸 ICO）已从 exe 提取核对。v0.1.1 重建产物已用 Windows `VersionInfo` 核对 |
| 签名 | **未签名**；首次运行可能触发 Windows SmartScreen「未知发布者」，由用户自行确认。公开发布前建议代码签名 |
| 运行数据 | 默认 `%APPDATA%\GameLink`（见下节）；可用 `GAMELINK_DATA_DIR` 覆盖（隔离测试/便携运行） |

### 2.4 数据目录与敏感信息

默认：`client.DefaultDataDir()` → `os.UserConfigDir()/GameLink` = **`%APPDATA%\GameLink`**（当前用户的 Roaming 配置目录下的 `GameLink`）。首次启动按需创建。

| 文件 | 内容 | 敏感 |
| --- | --- | --- |
| `secrets.dat` | 客户端核心的加密密钥库：建房密钥、邀请密钥、设备种子。Windows 下为 `GLDPAPI1` 前缀 + **DPAPI（`CryptProtectData`，当前用户作用域 + 应用固定 entropy，禁止 UI）密文**；每次读取由 `CryptUnprotectData` 解密 | **是**（仅 DPAPI 密文落盘，无明文） |
| `config.json` | 客户端核心的非敏感档案：服务器地址、已固定证书指纹、备注名、网络/服务声明、回环地址、邀请码有效期摘要、成员记录等 | 否 |
| `state.json` | 本地运行标志：被移出 / 需邀请码 / 房间关闭等终态标记 | 否 |
| `desktop.json` | 桌面界面偏好：`deviceName`、`autoConnect`、邀请码档位 `inviteTtl` 与版次 `inviteVersion`（按网络 ID） | 否 |

- 桌面后端 `live_backend.go` **从不读写明文密钥**：保存时把用户输入交给 `client.Manager`，展示时只读取 `HostInfo.HostKeyHint` 掩码；日志/快照/DTO 中不含明文密钥。
- 日志仅保存在桌面后端内存（最多 500 条），重启清空。
- 自动化证据：Go 测试在 Windows 上断言 `secrets.dat` 以 `GLDPAPI1` 开头且不包含明文建房密钥 / `glhost_`，`config.json`、`desktop.json` 与快照 JSON 同样不含明文；关闭后在同一数据目录重开可成功解密并取回同一邀请码（DPAPI 往返）。

---

## 3. 目录结构

```text
desktop/
├─ go.mod / go.sum              # 独立 module；require 根模块 client 与 Wails v2.17.4
├─ main.go                      # wails.Run：1320×880（最小 1080×720）、暗色标题栏、embed frontend/dist
├─ app.go                       # Wails 绑定对象 App：15 个导出方法 + startup/shutdown（关闭核心）
├─ backend.go                   # Backend 接口 + DTO（与 frontend/src/api/types.ts 对应）
├─ live_backend.go              # 唯一后端：client.Manager → 界面 DTO；日志环形缓冲；desktop.json 偏好；错误本地化
├─ live_backend_test.go         # 真实 server + client + DPAPI 集成测试与辅助单测（5 项）
├─ wails.json                   # 输出名 GameLink / 版本元信息
├─ build/                       # appicon.png、windows/{icon.ico, info.json, wails.exe.manifest}
├─ scripts/{build,dev,check}.ps1
├─ screenshots/mock-preview/    # 界面设计预览（浏览器 TS Mock；非真实运行截图）
└─ frontend/
   ├─ package.json / package-lock.json / tsconfig.json / vite.config.ts / index.html / public/favicon.svg
   └─ src/
      ├─ main.tsx / App.tsx     # 根组件：载入、live 模式 1.5s 轮询、页面切换、Toast、时钟
      ├─ api/{types.ts,index.ts,wails/bridge.ts,mock/*}
      ├─ app/context.tsx
      ├─ components/            # Button、Switch、StatusPill（支持 warning 色调）、Modal、ConfirmDialog、Toast、Logo、Sidebar…
      ├─ features/networks/     # NetworkCard、HostSections、MemberSections、Create/AddService/ImportInvite 弹窗
      ├─ features/settings/     # ServerFormModal、FingerprintConfirmModal
      ├─ pages/                 # NetworksPage、LogsPage、SettingsPage、AboutPage
      ├─ hooks/useCopy.ts、lib/{validators,format,clipboard,errors}.ts
      ├─ styles/                # tokens/base/shell/components/networks/pages
      └─ test/                  # app.test.tsx（9 项界面交互）、live-ui.test.tsx（2 项真实模式分支渲染）
```

**已移除**：桌面 Go Mock 后端（原 `mock_backend.go` / `mock_backend_test.go`）。浏览器预览仍保留前端 TS Mock（`src/api/mock/`，仅在无 `window.go.main.App` 时使用，绝不参与 exe 运行路径）。

> `desktop/.gitignore` 忽略 Wails CLI 生成的 `frontend/wailsjs/`、`frontend/package.json.md5` 与 `build/bin/`、`*.syso`。根 `.gitignore` 的 `build/` 规则会匹配 `desktop/build/`；其中 4 个打包资源已强制暂存跟踪（docs-dev 在 t8 处理根规则）。

---

## 4. 架构与绑定契约

```text
React 页面 / 弹窗 ── DesktopBridge（src/api/types.ts）
      ├─ window.go.main.App 存在 → wails/bridge.ts → Wails IPC(JSON) → App 方法（app.go，互斥锁）
      │                                                     ↓
      │                                             Backend 接口（backend.go）
      │                                                     ↓ 唯一实现 LiveBackend（live_backend.go）
      │                                             client.Manager（QUIC 控制流、TCP/UDP 回环中继、邀请码、DPAPI 存储）
      │                                                     ↓ 真实 QUIC/TLS 1.3
      │                                             中继服务器（server 包）
      └─ 仅浏览器/测试无 window.go → mock/bridge.ts（TS Mock，仅界面预览与前端测试）
```

### 4.1 绑定方法（App）

`GetBootstrap`、`CreateNetwork`、`AddService`、`RemoveService`、`SetNetworkEnabled`、`GenerateInvite`、`KickMember`、`ImportInvite`、`SaveServer`、`DeleteServer`、`ProbeServerFingerprint`、`ConfirmServerFingerprint`、`UpdatePreferences`、`ClearLogs`、`ResetDemoData`（真实后端返回「真实模式不支持重置演示数据」，界面 live 模式不显示入口）。另有 `startup(ctx)` 保存上下文、`shutdown(ctx)` 调用 `backend.Close()` 停止全部会话与本地监听。

### 4.2 Backend → client.Manager 映射

| 绑定方法 | client.Manager 调用（均经 `localizeError` 转为中文展示文案） |
| --- | --- |
| `GetBootstrap` | `HostInfos()` + `Statuses()` + 对可用的房主邀请码 `CurrentInvite(nid)`；映射状态胶囊、服务、成员、设备名、房主离线、监听错误；合并后端日志/偏好/About |
| `SaveServer` | 新增/改密钥/改备注：`AddHostServer`、`RenameHostServer`；未引用改址：`ChangeHostServerAddress`；被引用改址由核心 `HOST_IN_USE` 拒绝 |
| `DeleteServer` | `RemoveHostServer`（核心拒绝被引用服务器并清除密钥/待确认指纹） |
| `ProbeServerFingerprint` | `ProbeHostFingerprint(ctx, addr)`（超时 15s；仅握手）→ `{serverId,address,fingerprint}` |
| `ConfirmServerFingerprint` | `ParseFingerprint` 校验格式 → `ConfirmHostFingerprint(addr, fp)` → 返回更新后的服务器 DTO |
| `CreateNetwork` | `CreateHostNetwork` → `ConnectNetwork(ctx,25s)` → `GenerateInvite(ttl)`；失败 `StopNetwork`+`RemoveNetwork` 回滚 |
| `AddService` / `RemoveService` | `SetService(nid, ServiceInput{Name,Protocol,LocalPort,ExternalPort})` / `DeleteService(nid, sid)` |
| `SetNetworkEnabled` | 开启：`StartNetwork` + `WaitReady(ctx,8s)`（超时返回当前 connecting/reconnecting 状态；终态/明确错误返回本地化错误）；关闭：`StopNetwork` |
| `GenerateInvite` | 校验 `StateOnline` → `GenerateInvite(nid, ttl)`（新密钥，旧码失效）；更新并持久化档位/版次 |
| `KickMember` | `KickMember(nid, mid)` → 记录成员名日志与 `KickResult.Notice` |
| `ImportInvite` | `ImportInvite(ctx, code, ImportOptions{DeviceName})` → 读取新网络状态生成 DTO 与回环地址日志 |
| `UpdatePreferences` | 校验并写入 `desktop.json`（`deviceName`、`autoConnect`） |
| `ClearLogs` / `ResetDemoData` | 清空内存日志 / 返回不支持错误 |
| `Close` | `Manager.Close()` 并等待事件循环退出 |

### 4.3 桌面后端附加职责

- **事件日志**：`Manager.Subscribe()` 事件循环写入内存日志（状态迁移、成员变化、踢人/房间关闭/GoingAway、房主离线/上线、监听失败、成员服务更新）。`EventInvite` 不重复记录（`GenerateInvite` 已显式记录）。
- **邀请码档位/版次**：核心 `InviteStatus.UpdatedAt = 服务端 INVITE_SET 生效时间`，`ExpiresAt = server_time + ttl`，故 `ExpiresAt - UpdatedAt ≈ ttl`；桌面端在 `GenerateInvite` 成功时记录所选档位并递增版次到 `desktop.json`，重启后优先用持久化档位，缺失时按 `inferTTL` 就近归档。
- **偏好**：`desktop.json` 由后端原子写入（临时文件 + rename，0600）；`autoConnect=true` 时在打开核心后调用 `StartEnabled()`，否则保持停止；`deviceName` 在导入时传给 `ImportOptions.DeviceName`（已加入成员的设备名以首次加入时为准，重新导入可更新）。
- **错误**：`localizeError` 取 `*client.Error.Message`（中文）或 `*protocol.APIError.Message`，不回传“CODE: ”前缀；前端 `errorMessage` 直接展示 Toast 或内联错误。

---

## 5. 测试与验证

| 范围 | 命令 | 结果与覆盖 |
| --- | --- | --- |
| 前端测试（6 文件 / **50 项**） | `cd desktop/frontend; npm test` | `validators`、`invite-codec`（含 Go 已知答案向量）、`mock/bridge`（TOFU 流程 + 全部操作）、`wails/bridge`（15 个方法映射、拒绝规范化）、`app.test.tsx`（9 项界面交互：首屏/创建/映射校验/有效期与更换确认/复制/踢人/导入/启停+离线邀请码限制/设置含指纹核对与重置/未固定指纹引导/日志）、`live-ui.test.tsx`（2 项 live 模式渲染：无演示入口、房主离线、离线房间限制、指纹三态、真实 Wails/DPAPI 信息、首次启动空状态引导） |
| 桌面 Go 测试（**5 项**） | `cd desktop; pwsh -NoProfile -File ../scripts/go.ps1 test -count=1 -v ./...` | 全部 PASS（约 2.4s）：见下 |
| 质量门 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | exit 0：前端 typecheck → vitest → vite build；Go gofmt → vet → test |
| 完整构建（v0.1.1 重建） | `pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall` | exit 0：依赖已就绪，跳过 npm ci → 前端 `tsc --noEmit && vite build` → Wails 编译（production，windows/amd64）→ 复制到 `dist/GameLink.exe`；产物大小/SHA-256/PE 版本资源（0.1.1、`ProductName` 不变）已核对 |

**Go 集成测试（`live_backend_test.go`）详情**：

1. `TestLiveBackendHostMemberFlowViaBindings` —— 在 127.0.0.1 临时 UDP 端口启动真实 `server.Server`（与生产同一实现），通过 `App` 绑定方法（与 GUI 同一路径）走通：真实模式空启动 → 服务器校验/添加（DPAPI 加密落盘、密文前缀 `GLDPAPI1`、无明文密钥）→ 未固定指纹拒绝建网 → 探测得服务端真实指纹（待确认）→ 错误指纹拒绝 → 确认固定 → `CreateNetwork` 真实 QUIC 连接并生成 7 日邀请码（可被 `pkg/invite` 解码且指纹/网络 ID 一致）→ 添加 TCP/UDP/临时映射、冲突与非法校验、删除、在线下发日志 → 轮换 1 日（version 2、新密钥）/ 3 日（version 3、delta 正确）→ 停止后离线保护（不能更换但可取回邀请码）与重新上线 → 第二 `App`（成员端数据目录）导入邀请码（容忍空白；格式/校验和错误被本地化）→ 自动配置回环地址与服务 → **成员经 `127.77.x.y:端口` 与真实中继把约 24 KB 数据回显到房主 `127.0.0.1` 的本地 TCP 服务** → 房主成员列表在线 → 踢人后房主列表移除/成员端进入终态错误并提示 → 关停重开（同一数据目录）自动连接、DPAPI 解密恢复同一邀请码/档位/版次/服务/服务器指纹 → 偏好校验/引用保护的删除与改址拒绝/备注与密钥编辑同步/未引用服务器探测失败与改址清除待确认指纹/删除/ResetDemoData 不支持/ClearLogs 返回 `[]`。
2. `TestLiveBackendPreferencesAndStartupModes` —— `autoConnect=false` 重启不自动连接且偏好持久化，手动开启可用；改回 `true` 后重启自动上线。
3. `TestNewAppUsesEnvDataDirAndReportsInitErrors` —— `GAMELINK_DATA_DIR` 生效、`NewApp()` 走真实后端；无效数据目录返回初始化错误并由绑定透传。
4. `TestDesktopPrefsCorruptFallsBackToDefaults` —— 损坏的 `desktop.json` 回退默认值。
5. `TestHelpersTTLInferenceValidationAndErrorMapping` —— TTL 档位推断、地址/密钥/名称/端口校验、错误本地化、指纹展示格式。

**未能自动化的验证（如实记录）**：真实桌面窗口的启动与人工操作截图。原因：本委派会话 CUA 应用审批不可用（`APP_APPROVAL_UNAVAILABLE`），root 侧 CUA 读取 `dist/GameLink.exe` 超时（`APP_ACCESS_TIMED_OUT`）；shell 启动未签名 exe 曾触发 Windows SmartScreen，按规则未绕过。因此**未验证**：真实 WebView2 窗口渲染、鼠标点击驱动的端到端界面流程、Wails 运行期 IPC 实机调用（绑定签名与调用路径已通过 `App` 级 Go 测试与前端 `wails/bridge` 适配器测试覆盖；构建产物已核对版本资源、图标与内嵌前端）。推荐人工在有桌面会话的环境按第 2.2 节启动 `dist\GameLink.exe` 复核。

---

## 6. 安全说明

- 传输与身份验证由客户端核心实现：TLS 1.3 证书指纹固定（TOFU 需用户确认后固定）、建房密钥 Ed25519 签名认证、成员设备种子签名恢复、邀请码 256 bit 密钥；中继仅转发已声明服务。
- 桌面端只显示核心返回的 `HostKeyHint` 掩码；密钥明文只在用户提交表单时经内存传给 `client.Manager`，随后由 DPAPI 加密落盘。
- UI 不在日志、Toast、确认框中输出密钥、邀请码（复制除外）或设备种子。
- `GAMELINK_DATA_DIR` 仅用于隔离测试/便携运行；指向不受信任目录时请自行确保目录权限（核心以 0700 创建数据目录）。
- exe 未签名；发布前应代码签名并校验 SHA-256。

---

## 7. 已知限制

- **真实窗口未自动化验证**（见第 5 节），需人工/root 在有 CUA 审批或桌面交互的环境复核；`screenshots/mock-preview/` 仅为界面设计预览，不是真实运行证据。
- **未签名 exe**：首次运行可能触发 Windows SmartScreen。
- **无延迟显示**：真实模式不测量往返延迟（`latencyMs=null`，卡片隐藏延迟）。
- **日志仅内存**：重启客户端后清空；最多 500 条。
- **邀请码档位/版次由桌面端持久化推断**：核心不提供档位字段；`inferTTL` 依据 `ExpiresAt - UpdatedAt` 就近归档，极端时钟偏差下仅影响分段控件高亮。
- **待确认指纹仅核心内存**：重启后需重新点击「验证指纹」；已固定指纹持久化。
- **成员设备名**：以首次加入时的名称为准；之后修改本机偏好只影响新导入/重新导入的网络。
- **创建网络回滚**：若首次连接中继或生成邀请码失败，桌面后端会回滚删除刚创建的网络档案并返回错误（不会留下无邀请码的房主网络）。若需要离线先建房的流程需后续调整。
- **管理范围**：界面不提供删除网络/成员主动退出/关闭房间/编辑已有服务（核心 API 已具备，后续可按需扩展）；删除映射与重新添加可替代编辑。
- **浏览器预览与真实模式差异**：TS Mock 仍有演示横幅/一键演示邀请/重置演示数据与更强的重复导入拒绝；真实模式由核心决定（被移出/房间关闭后重新导入新邀请码可恢复）。`npm run dev` 仅用于界面预览与前端测试，不代表真实核心行为。
- **构建网络依赖**：首次构建需下载 Go 模块、Wails CLI 与 npm 依赖（默认 `GOPROXY=https://goproxy.cn,direct`）。

---

## 8. 相关文档

- 协议与共享包契约：[docs/protocol.md](../docs/protocol.md)（architect）
- 客户端核心 API 与实现：`client/`、`cmd/gamelink-client/`（client-dev；`RemoveHostServer`、`ChangeHostServerAddress`、`hostadmin_test.go` 为 t5 协同新增）
- 服务端实现：`server/`、`cmd/gamelink-server/`（server-dev）
- 项目总览、部署与发布说明：根 `README.md`、`docs/`（docs-dev）
