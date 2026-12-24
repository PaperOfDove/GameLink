# Game Link（鸽链）· Windows 桌面客户端（v0.2.0 / gamelink/2）

Wails v2 + React 19 的 Windows 桌面客户端。v0.2.0 按已冻结的 gamelink/2 协议重做了界面数据契约与交互：
持久化网络、四级角色（JSON 整数 1..4：房主 / 管理员 / 玩家 / 访客）、每成员独立邀请码、设备指纹绑定、
多所有者隧道、昵称 + 只读设备名双层显示、Windows 原生托盘与关闭偏好。

> **t5 集成状态（0.2.0 发布候选）**：`live_backend.go` 已接入真实客户端核心 `client.Manager` v2
> （`gamelink/2`，与 `cmd/gamelink-server` v2 真实进程联调通过）。桌面端不再包含“尚未接入”占位或 Mock 后端：
> 生产构建的 `frontend/dist` 经 `__GAMELINK_ALLOW_MOCK__=false` 编译期裁剪 TS Mock 与演示种子数据，exe 内嵌资源中
> 不含演示数据/演示存储键；所有网络、角色、邀请、隧道、中继、托盘批量开关、关闭退出均走真实核心。

## 1. v0.2.0 功能一览

### 1.1 昵称 / 设备名双层显示
- **全局昵称**（设置 → 个人资料）：`trim` 首尾空白、显示宽度最多 **16 列**（中文/全角/emoji 每字 2 列、ASCII 每字 1 列；
  组合记号/ZWJ 簇/肤色修饰符/VS16/国旗按协议规则计宽）、UTF-8 ≤ 128 字节、允许重名、**可清空**。
  前端 `src/lib/nickname.ts` 预检与 `pkg/protocol/nickname.go` 对齐；真实模式最终由 `client.Manager.SetNickname` 校验
  （非法 → `INVALID_NICKNAME` 中文提示，不修改旧值）并同步到所有在线网络身份（离线网络重连时自动补齐）。
- **设备名**由客户端核心自动提供（`Manager.DeviceName()`：Windows 计算机名，失败回退 `Windows-PC-xxxx`），界面**只读展示**。
- **展示规则**：任何成员 / 隧道所有者 / 邀请创建者 / 房主自身 —— 有昵称：主显示昵称，下方小字显示只读设备名；
  无昵称：仅主显示设备名。`Identity` 组件统一实现；`primaryName()` 用于 toast / 确认弹窗 / 无障碍名称。

### 1.2 角色与成员管理
- 角色徽标：房主 / 管理员 / 玩家 / 访客；成员列表房主置顶，其余按加入时间排列；显示在线/离线、加入时间、最近在线。
- 权限与 `pkg/protocol/roles.go` 一一对应（`src/lib/permissions.ts` 预检；`client.Manager` 预检 + 服务端最终强制）：
  - **房主**：可把任意非房主成员改为 管理员 / 玩家 / 访客（不提供“房主”选项）；可移出任意成员。
  - **管理员**：仅可对当前为玩家/访客的成员在 **玩家 ↔ 访客** 间切换；可移出玩家/访客；
    对管理员（含自己）/房主**不渲染任何角色选择或移出按钮**；选项里绝不出现“管理员”。
  - **玩家 / 访客**：成员页只读，无下拉框与移出入口；越权调用返回中文错误（集成测试覆盖）。
- 角色变更确认弹窗说明后果：其当前有效邀请码立即失效；降为玩家按配额重算（仅最新 2 条有效，其余配额禁用离线）；
  降为访客全部隧道转“访客保留”（强制停用、仅可删除）；访客升玩家不自动恢复启用；升管理员的能力与限制。
  角色变更实时经快照/事件生效（`EVENT_NETWORK_STATE` → `EventNetwork/EventStatus` → 状态轮询与桌面事件刷新）。
- 移出确认弹窗逐条说明：**永久拉黑设备指纹**、**删除其全部隧道**、作废其作为邀请者的所有有效邀请码、立即断开连接、不可撤销。
  被踢客户端收到 `EventKicked`/关闭码 `KICKED`：进入终态、清除本地身份/种子/邀请明文/隧道登记并停止重连，界面 toast + 日志提示；
  之后用新邀请码再加入 → `DEVICE_BANNED`（中文提示，本地不建档案）。
- 指纹变化（`FINGERPRINT_CHANGED`）等终态由客户端核心持久化：主界面网络卡片显示“异常 + 原因”，托盘/标题行为不自动重连；
  事件循环写错误日志并 toast 提示。

### 1.3 邀请码
- 每身份一张 active 邀请码：可创建/更换（自动替换旧码）/撤销/复制明文；明文（完整 `GLI2-…`）只在本机由客户端核心生成并展示给自己。
- **房主 / 管理员**：可选 `1 日(86400) / 3 日(259200) / 7 日(604800) / 长期(0)`。
- **玩家**：固定 **10 分钟（600 秒）**，界面**没有任何时长选择控件**，只提供生成 / 更换 / 撤销；核心对其它时长返回 `INVITE_TTL_INVALID`。
- **访客**：无邀请入口（仅能看到自己的历史记录，通常为空）。
- 邀请记录表：创建者（按创建者当前资料双层显示 + 创建时角色）、创建时间、过期时间、时长、状态（有效 / 已替换 / 已撤销 / 已过期 / 已失效 + 原因），
  仅对派生后仍为 `active` 且在可撤销范围内的记录提供撤销；过期状态由核心按服务端时间偏移派生。
- 可见范围：房主全部；管理员 = 自己 + 当前玩家/访客成员创建的记录（看不到房主/其他管理员/已离开成员）；玩家/访客仅自己创建的记录。
- 导入 `GLI2-…`：旧版 `GLI1-…` → `INVITE_VERSION_UNSUPPORTED`（提示不兼容需新码）；格式/校验失败 → 中文错误不建档案；加入一律为访客。

### 1.4 隧道
- 所有者显示：昵称 + 只读设备名、角色徽标、`我创建` 标记；状态标签：在线 / 管理员锁定 / 房主锁定 / 配额禁用 / 访客保留 / 所有者停用 / 所有者离线，
  并注明锁定者（“由房主锁定”/“由管理员「阿哲」锁定”）。
- 配额与上限提示：`网络隧道总上限 N / 32 条`、`玩家配额：每人最多 2 条`（玩家额外显示“你当前自有 N / 2 条”）；满额时添加按钮置灰并提示原因。
- 操作按权限严格区分（`tunnelActions()` 预检 + 核心/服务端强制）：
  - 所有者（房主/管理员/玩家）：编辑参数、启用/停用、删除自己的；**访客保留**时仅可删除（无开关/编辑/锁定）。
  - 被锁定或配额禁用的自有隧道：开关在停用一侧仍可用，启用一侧禁用并显示原因；核心返回 `TUNNEL_LOCKED`/`QUOTA_EXCEEDED`/`TUNNEL_RETAINED` 中文提示，前端不会绕过。
  - 管理员：对玩家隧道可 锁定（admin 级）/解锁 admin 锁/删除；**没有参数编辑与启停入口**；管理员/房主隧道完全只读。
  - 房主：对管理员/玩家隧道可锁定（host 级；已有 admin 锁可“升级为房主锁定”）/解锁任意级别/删除；访客保留隧道仅删除；房主隧道只读。
- 创建/编辑表单预检：名称、协议、端口 1–65535、同网络内 `(协议, 对外端口)` 唯一（TCP 与 UDP 可共用）、网络总上限、玩家 2 条配额；
  核心返回的端口冲突/配额/锁定错误以中文直接展示。锁/配额/访客保留状态始终以快照为准。
- 房主可永久删除网络（`DeleteHostNetwork` → `NETWORK_DELETE`；确认弹窗说明后果）；断开网络连接（`SetNetworkEnabled=false` → `StopNetwork`）只是离线，
  不删除远端网络；成员离线/房主离线只令对应隧道离线，成员自有隧道在房主离线时继续可用。

### 1.5 Windows 系统托盘（原生通知区图标，单 exe）
- 实现：`github.com/energye/systray v1.0.3`（Windows 上为纯 Go syscall 的 Win32 通知区实现，不依赖 cgo / GTK / 额外运行时；
  随 Wails 单 exe 编译；应用图标内嵌自 `build/windows/icon.ico`）。库按其实现把图标字节按内容哈希缓存到系统临时目录供 `LoadImage` 读取。
- 左键单击 / 双击图标：恢复主窗口（必要时先取消最小化再显示）。
- 右键菜单：**显示主窗口** / 动态 **开启所有隧道 / 关闭所有隧道** /（分隔线）/ **退出 Game Link**。
  - 动态项直接由 `client.Manager.TunnelSwitchState()` 驱动（`TrayMenuState` 供菜单文案/置灰）：只统计已连接且在线网络中的**自有非保留隧道**；
    任一此类隧道 `enabled==true` → “关闭所有隧道”（被锁定的也允许停用）；否则 “开启所有隧道”，仅对无锁、非配额禁用、非访客保留且角色允许者启用；
    没有可操作目标（无自有隧道，或全部被锁/配额禁用）→ `CanToggle=false`，菜单项**置灰**。
  - 点击调用 `client.Manager.ToggleAllTunnels(ctx)`（逐隧道结果）：部分失败如实统计并 toast 错误（`failed` 计数 > 0）；跳过项（`TUNNEL_LOCKED`/`QUOTA_EXCEEDED`/`TUNNEL_RETAINED`/`ALREADY_*`）不伪造成成功；
    操作后携最新快照经 `gamelink:event` 推送前端刷新。绝不绕过锁/配额/访客保留。
  - **退出 Game Link**：直接真实退出，不二次确认（状态机置位显式退出 → `runtime.Quit` → `OnBeforeClose` 放行 → `OnShutdown` → `Manager.Close`）。
- 窗口隐藏到托盘时**不调用任何 Manager 方法**：进程、QUIC 连接、回环监听与中继隧道继续运行。

### 1.6 关闭主窗口行为与启动偏好
- 设置 → “关闭主窗口时”：**每次询问（默认） / 最小化到托盘 / 直接退出**；以及“启动时自动连接已启用的网络”（默认开启）。
  两项桌面壳层偏好与后端无关部分一起原子持久化于数据目录 `desktop.json`（`version`、`closeBehavior`、可选 `autoConnect`；0600；兼容读取旧版 v1 文件）。
  （全局昵称、设备名、各网络 Enabled 状态由客户端核心管理，不写入 `desktop.json`。）
- Wails v2 `OnBeforeClose(ctx) (prevent bool)` 钩子实现 X / Alt+F4 / 任务栏关闭拦截（`desktop/shell/close.go` 状态机）：
  - 每次询问：阻止关闭并向 WebView 发送 `gamelink:event`（`{type:"close-requested"}`）；前端弹出可访问询问框
    （`role="alertdialog"`、焦点圈闭、Esc = 最小化到托盘、**默认焦点“最小化到托盘”**），按钮“最小化到托盘”“关闭客户端”
    + 复选框“不再询问，记住我的选择”；未勾选则偏好不变、下次继续询问；勾选则把本次选择保存为偏好并刷新设置页。
  - 最小化到托盘：`runtime.WindowHide` 并阻止关闭；后台继续运行。
  - 直接退出 / 关闭客户端 / 托盘退出：先置位显式退出，`OnBeforeClose` 放行 → Wails 销毁窗口并退出 → `OnShutdown` 调 `Manager.Close()`
    （幂等/并发安全；释放连接、回环监听、本机 TCP/UDP 桥接与 goroutine；绝不发送 `NETWORK_DELETE`）。
- OS 关机/注销：`shutdown_windows.go` 以隐藏顶层窗口监听 `WM_QUERYENDSESSION` / `WM_ENDSESSION`，置位后 `OnBeforeClose` 一律放行。
- 任务栏最小化按钮不受影响（仍是普通最小化）。
- 启动自动连接：`NewManager` 使用 `AutoStart=false`；`App.startup` 在 `AutoConnect=true` 时调用 `Manager.StartEnabled()`
  （只启动 Enabled 且非终态的网络；被踢/指纹变化/网络删除等终态不会自动重连）；`AutoConnect=false` 时保持 stopped，用户可手动开启网络。

## 2. 快速开始（PowerShell，仓库根目录执行）

```powershell
# 0) 首次：准备隔离 Go 工具链与前端依赖
pwsh -NoProfile -File scripts/bootstrap-go.ps1
Push-Location desktop/frontend; npm ci; Pop-Location

# 1) 构建发布候选单 exe（npm ci → 前端生产构建 → wails build production → 复制到 dist/GameLink.exe）
pwsh -NoProfile -File desktop/scripts/build.ps1

# 2) 运行（默认数据目录 %APPDATA%\GameLink；隔离/便携测试可用 GAMELINK_DATA_DIR 指向临时目录）
$env:GAMELINK_DATA_DIR = Join-Path $env:TEMP 'gamelink-portable'; .\dist\GameLink.exe

# 3) 前端独立开发 / 浏览器界面预览（npm run dev；Vite 开发服务器启用 TS Mock，不发起真实连接）
Push-Location desktop/frontend; npm run dev; Pop-Location   # http://127.0.0.1:5173

# 4) 桌面端质量门（前端 typecheck / vitest / 生产构建 + Go gofmt / vet / test，含真实 server/client 集成测试）
pwsh -NoProfile -File desktop/scripts/check.ps1

# 5) 仅 Go：状态机单元测试 + 真实 server v2 子进程 + 真实 client v2 集成测试（无需 WebView2 窗口/托盘）
Push-Location desktop
pwsh -NoProfile -File ..\scripts\go.ps1 test ./... -count=1
pwsh -NoProfile -File ..\scripts\go.ps1 vet ./...
Pop-Location
```

- **生产构建不含 Mock**：`npm run build`（production）时 `vite.config.ts` 把 `__GAMELINK_ALLOW_MOCK__` 设为 `false`，
  `api/index.ts` 中的 TS Mock 分支与 `mock/seed.ts` 演示数据被打包器裁剪（`dist/assets/index-*.js` 约 361.6 kB，gzip 112.1 kB；
  较 t4 含 Mock 的 398.8 kB 更小，资源中不存在 `gamelink.desktop.mock.v2`/`GLI2-demo-host`/`DESKTOP-7K3Q9M2` 等演示标记）。
  若缺失 Wails 绑定（例如直接用浏览器打开生产 dist）会显示明确错误而不是回退演示。独立静态演示可显式
  `$env:VITE_GAMELINK_ALLOW_MOCK='1'; npm run build`。
- **发布候选产物（本次实建）**：`dist/GameLink.exe`（与 `desktop/build/bin/GameLink.exe` 同一文件），
  **15,782,400 字节 / 15.05 MB**，SHA-256 `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`；
  PE `FileVersion`/`ProductVersion` = `0.2.0`，`FileDescription` = “Game Link（鸽链）桌面客户端”。
  `dist/GameLink.exe` 与 `desktop/build/bin/` 均被仓库 `.gitignore` 忽略，由 release 流程统一归档/校验。
  运行要求：Windows 10 2004+ / Windows 11，已安装 Microsoft Edge WebView2 Runtime；普通用户权限即可。
- **旧版数据不兼容**：客户端核心 v0.2 拒绝 v1 配置/密文（`client.NewManager` 返回明确错误，启动页显示）；需清空旧数据目录或用新的
  `GAMELINK_DATA_DIR` 重新配置服务器/建房密钥（重新 `init` 服务端并导入新的 `GLI2` 邀请码）。

## 3. 目录结构

```text
desktop/
  main.go                 Wails 选项（OnStartup / OnShutdown / OnBeforeClose）
  app.go                  App：Wails 绑定方法、关闭拦截、托盘回调、客户端事件桥、desktop.json 偏好叠加
  backend.go              Backend 接口与 v2 DTO（与 frontend/src/api/types.ts 一一对应）
  live_backend.go         真实后端：client.Manager v2 映射（快照/动作/事件/托盘/服务器管理/真退出）
  tray.go / tray_windows.go / tray_other.go     托盘控制层 + energye/systray 原生实现（TunnelSwitchState 驱动）
  shutdown_windows.go / shutdown_other.go       OS 关机/注销放行监听
  shell/                  平台无关纯 Go：CloseController、TrayMenu 状态模型、DesktopPrefs 原子读写 + 单测
  tray_app_test.go        托盘状态映射、控制器缓存/应用顺序、App 托盘/关闭/autoConnect 桥接、真实核心基础测试
  integration_v2_test.go  真实 gamelink-server v2 子进程 + 真实 client.Manager v2 的 App 绑定级集成测试
  frontend/
    index.html / vite.config.ts                __GAMELINK_ALLOW_MOCK__ 编译期开关（生产构建裁剪 Mock）
    src/api/types.ts      DesktopBridge v2 契约（角色/成员/邀请/隧道/托盘/关闭偏好）
    src/api/index.ts      桥接选择：Wails → （仅测试/dev/显式开关）TS Mock → 生产缺失绑定时明确报错
    src/api/mock/         TS Mock（仅测试/浏览器开发预览；v2 语义与权限规则夹具；不进入生产构建）
    src/api/wails/        Wails 绑定适配 + gamelink:event 事件规范化
    src/lib/              permissions.ts / nickname.ts / tray.ts / validators.ts / format.ts + 单测
    src/features/networks/ NetworkCard、TunnelsPanel、MembersPanel、InvitesPanel、TunnelFormModal、创建/导入弹窗
    src/components/       Identity（双层显示）、RoleBadge、CloseBehaviorDialog、Modal、ConfirmDialog 等
    src/pages/            NetworksPage / SettingsPage / LogsPage / AboutPage
    src/styles/v2.css     v0.2 新增界面样式（沿用暗色 + 樱花粉/紫罗兰令牌）
    src/test/app.test.tsx 19 组界面测试（昵称、权限矩阵、邀请时长、隧道、关闭弹窗、托盘菜单状态等）
```

## 4. 事件桥接（真实后端）

- Go 侧 `LiveBackend` 订阅 `client.Manager.Subscribe()`：事件循环把 `EventStatus/EventNetwork/EventInvite/EventProfile/EventTray/EventKicked/EventNetworkDeleted/EventNetworkRemoved/EventHostPresence/EventNotice`
  转换为：① 内存运行日志（连接/重连/终态/角色变化/房主上下线/踢出/删除/托盘批量开关等，最多 500 条）；② `DesktopEvent` →
  `runtime.EventsEmit(ctx, "gamelink:event", ...)`：
  - `state-changed`：携带最新 `Bootstrap`（`LiveBackend.handleClientEvent` 在事件到达时用 `Manager.Statuses()` 构建）→ 前端立即刷新；
  - `toast`：被踢、网络被删除、其它终态错误（如指纹变化）、角色变更通知、房主对账失败等提示；
  - `close-requested`：偏好“每次询问”时由 `App.OnBeforeClose` 发出。
- `App.handleBackendEvent` 收到 `state-changed` 时先用 `Manager.TunnelSwitchState()` 同步托盘菜单，再叠加本机关闭/autoConnect 偏好并推送给前端。
- 前端 `window.runtime.EventsOn("gamelink:event", cb)`（`src/api/wails/bridge.ts`）：`App.tsx` 订阅 → 应用新 Boot / 刷新 / 弹关闭询问框 / toast。
- 轮询兜底：真实模式每 1.5 秒 `GetBootstrap()`（窗口获得焦点立即刷新）；`GetBootstrap` 同时同步托盘状态。TS Mock 以同一 `DesktopEvent` 类型驱动界面测试。

## 5. 测试与验证

| 命令（工作目录） | 内容 | 结果 |
|---|---|---|
| `npm run typecheck`（desktop/frontend） | tsc --noEmit（含测试文件） | 通过 |
| `npm test`（desktop/frontend） | vitest：nickname / validators / permissions / tray / mock bridge / wails bridge / app UI 共 7 文件 **67 用例** | 全部通过 |
| `npm run build`（desktop/frontend） | 生产构建 → `dist/`（Mock 与演示种子被裁剪；JS 361.58 kB / gzip 112.13 kB） | 通过 |
| `..\scripts\go.ps1 test ./... -count=1`（desktop） | `desktop/shell`（关闭/托盘/偏好 13 用例）+ `desktop`：托盘/App 桥接/真实核心基础单元测试 + **2 个真实集成测试**（`TestDesktopIntegrationV2FullFlow`、`TestDesktopIntegrationV2CloseReleaseAndRestart`，自构建并启动真实 `gamelink-server` v2 子进程 + 真实 `client.Manager` v2） | 全部通过（可重复运行） |
| `..\scripts\go.ps1 vet ./...`（desktop） | Go vet | 通过 |
| `pwsh -NoProfile -File desktop/scripts/check.ps1` | 上述前端 + Go 全套质量门 | 通过 |
| `pwsh -NoProfile -File desktop/scripts/build.ps1` | npm ci → 生产前端构建 → Wails production 单 exe → 复制到 `dist/GameLink.exe` | 通过（15.05 MB，SHA-256 见 §2） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./client/... ./server/... -count=1`（仓库根） | 根模块客户端/服务端核心回归（t2/t3 交付） | 通过（见 t5 报告） |

**真实集成测试覆盖（App 绑定层，注入合成指纹/设备名/独立回环段，真实 server v2 子进程仅监听 127.0.0.1 临时端口）**：
- 服务器管理：`SaveServer` 新增/重复拒绝/非法建房密钥拒绝（掩码不含明文）；`ProbeServerFingerprint`（仅握手 TOFU）→ `Pending`；
  不一致/非法格式指纹拒绝；`ConfirmServerFingerprint` 固定；`SaveServer` 编辑备注保留密钥。
- 建房与邀请：`CreateNetwork`（非法时长/未固定指纹拒绝）→ 在线；首枚邀请码；`CreateInvite` 3 日/长期替换旧码（旧记录 `replaced`）；
  `RevokeInvite` 撤销后本地明文清除、重复撤销拒绝；重新生成 7 日邀请码。
- 成员与角色：`ImportInvite` 访客加入（旧 GLI1/畸形码/被拉黑拒绝）；成员/房主昵称双向实时同步；
  访客创建邀请/隧道/改角色/踢人被拒；房主把成员 访客→玩家（固定 600 秒邀请码，非法时长拒绝）→管理员（原邀请 `invalid/role_changed`、本地明文清除、管理员可创建邀请）；
  玩家→管理员隧道状态与权限实时生效。
- 隧道：玩家创建 2 条（TCP+UDP）成功、第 3 条配额拒绝；外部端口冲突提示；房主隧道创建/改参数/停用/启用；
  管理员锁定玩家隧道（admin 级）→ 玩家启用被拒（中文错误）、仍可改参数/停用/删除、解锁后需所有者重新启用；
  房主把 admin 锁升级为 host 锁、管理员解锁 host 锁被拒、房主解锁；房主锁玩家另一条隧道后玩家仍可删除并释放配额；
  管理员隧道仅所有者可改/启停，房主可锁定（host 级）；玩家对房主/他人隧道的一切越权操作被拒。
- 托盘：房主 `ToggleAllTunnels` 关闭全部（1 条）→ 菜单变“开启所有隧道”→ 再开启；管理员唯一自有隧道被房主锁定且启用 → 停用后无可启用 → `TunnelSwitchState.CanToggle=false/Label=""` → 托盘菜单置灰、再次切换 `none` 不绕过锁；
  玩家 2 条自有（其中 1 条被管理员锁定）→ 关闭 2 条 → 再开启：启用 1、**跳过 1**（锁保持、仍停用）→ 摘要含“跳过 1 条”；托盘控制器状态与 `TunnelSwitchState` 一致。
- 踢出/删除：`KickMember` 移除成员、删除其全部隧道、作废其 active 邀请；被踢客户端终态 `KICKED`、清除邀请明文、日志含“移出网络/拉黑”，重试开启无效，用新房主邀请码再加入被拒（`DEVICE_BANNED` 中文）；
  `DeleteNetwork` 仅房主可用；房主本地移除；在线管理员终态 `NETWORK_DELETED`、日志“房主已永久删除网络”、本地明文作废。
- 真实退出与重启：`App.shutdown` → `Manager.Close()` 后房主离线，成员保持在线且成员自有隧道继续在线；重复 `Close` 幂等；
  新 `LiveBackend` 打开同一数据目录恢复服务器/固定指纹/建房密钥/网络档案（未启动时 offline/已启用）；
  `StartAutoConnect()`（与 `App.startup` 相同调用）后房主自动恢复在线、成员仍在线且成员隧道自动恢复、房主持久化邀请明文恢复。
  （`client_test` 的 CLI/核心回归另见根模块 `go test ./client/...`。）

**已知无法自动验证 / 边界（如实记录）：**
- **未在本次自动验证中启动真实 exe 的 WebView2 窗口**：CUA 能力探测结果为 `platform=windows, accessibility=true, screenRecording=true, systemInput=false, sessionLocked=false`；
  由于 `systemInput=false`，无法用系统鼠标操作通知区托盘图标/右键菜单；同时从子代理环境启动 release exe 会用默认 `%APPDATA%\GameLink` 或需要交互式环境变量、
  可能干扰用户桌面，因此**未启动 exe**。真实 WebView2 界面渲染、托盘图标显示、左键/双击恢复窗口、右键菜单文案/置灰实时刷新、
  `OnBeforeClose`/`runtime.WindowHide`/`runtime.Quit` 窗口行为、`WM_QUERYENDSESSION` 关机放行、任务栏普通最小化与托盘隐藏差异均需人工在桌面会话复核（§7 清单）。
- **真实硬件设备指纹/Windows DPAPI**：集成测试注入合成指纹（不读取真实 MachineGuid/SMBIOS、不写真实密钥）；Windows 真实 DPAPI 与指纹采集路径沿用 `client` 包自带测试与 t3 交付，
  本次桌面集成测试仍走 Windows 上的 DPAPI 加密存储（临时数据目录），但设备指纹为合成值。
- **托盘菜单 `SetTitle/Enable/Disable` 运行时更新**：逻辑与状态同步已由 Go 单测/集成测试验证；energye/systray 在真实通知区的视觉更新需人工确认。
- **SmartScreen/代码签名**：未签名、未触发/绕过 SmartScreen；发布签名由 release 流程处理。
- 根 `dist/`/`build/bin/` 产物被 `.gitignore` 忽略，未提交；未 commit/tag/push。

## 6. 真实客户端核心接入映射（t5 已完成）

`App` 绑定方法 → `Backend`（`LiveBackend`）→ `client.Manager` v2 / 桌面壳层：
- `GetBootstrap` ← `Manager.Statuses()` + `Nickname()`/`DeviceName()`/`HostInfos()` + 内存日志；`NetworkStatus.State`（`stopped`→`offline`）→ UI `status`；
  `Snapshot`（Host/Members/Tunnels/Lock/QuotaDisabled/GuestRetained/Online）→ DTO；`Invites`；`OwnInvite`（仅未过期且有明文时映射）；`ListenErrors` 转中文提示。
- `UpdateProfile` ← `SetNickname(raw)`（无 ctx）；`UpdatePreferences`/`SetCloseBehavior`/`ResolveClose` ← App 状态机 + `desktop.json`（`autoConnect` 亦持久化于此）。
- `SaveServer/DeleteServer/ProbeServerFingerprint/ConfirmServerFingerprint` ← `HostInfo*/AddHostServer/RenameHostServer/RemoveHostServer/ChangeHostServerAddress/ProbeHostFingerprint/ConfirmHostFingerprint`；
  `ServerProfile.ID` = 规范化服务器地址；`Fingerprint` 已固定→`ServerFingerprint`，待确认→`PendingFingerprint`。
- `CreateNetwork` ← `CreateHostNetwork`（等待在线/终态）+ `GenerateInvite(ttl)`；`DeleteNetwork` ← `DeleteHostNetwork`；`SetNetworkEnabled` ← `SetNetworkEnabled`（Start/Stop 语义）；
  `ImportInvite` ← `ImportInvite(ctx, code, ImportOptions{})`。
- `SetMemberRole` ← `SetMemberRole(ctx,nid,mid,protocol.Role)`；`KickMember` ← `KickMember`。
- `CreateInvite` ← `GenerateInvite(ctx,nid,ttl)`；`RevokeInvite` ← `RevokeInvite(ctx,nid,inviteID)`；返回后用 `Status(nid)` 组装最新 Network。
- `CreateTunnel/UpdateTunnel/SetTunnelEnabled/DeleteTunnel/LockTunnel/UnlockTunnel` ← 同名 `Manager` 方法（`client.TunnelInput`），返回更新后的 `NetworkStatus`。
- `ToggleAllTunnels` ← `Manager.ToggleAllTunnels(ctx)` → `{Action, Changed=SucceededCount, Skipped=SkippedCount, Failed=FailedCount, Message}`；托盘 `TrayMenuState` ← `Manager.TunnelSwitchState()`。
- 事件：`Subscribe()` 事件循环 → 日志 + `toast`/`state-changed`（见 §4）；`Close()` ← `Manager.Close()`（幂等；隐藏托盘不调用）。
- 错误：`errors.As(*client.Error)` 取 `Message`（中文，直接展示；剥去 `CODE:` 前缀）；`context.DeadlineExceeded` 等归一中文；操作失败写入对应网络日志（warn/error）。
- 自动连接：`client.Options.AutoStart=false`；`App.startup` 在 `autoConnect` 为 true 时调用 `StartAutoConnect()` → `Manager.StartEnabled()`。
- 版本：桌面 `appVersion=0.2.0`；客户端核心 `client.ClientVersion=2.0.0`（协议 `gamelink/2`）。

## 7. 人工验证清单（真实桌面会话，release exe）

1. 以隔离数据目录启动 `dist/GameLink.exe`（`$env:GAMELINK_DATA_DIR=<临时目录>`）：出现 WebView2 主窗口；无网络时显示真实模式空态与侧栏“客户端已就绪”；通知区出现 Game Link 图标。
2. 托盘：左键单击/双击图标恢复主窗口；右键出现 显示主窗口 / 开启所有隧道（无自有隧道时置灰）/ 退出 Game Link。
3. 设置 → 关闭主窗口时 = 每次询问：点 X → 弹询问框，默认焦点“最小化到托盘”；Esc → 隐藏到托盘、进程/连接仍在；再次 X 仍弹窗；勾选“不再询问”+“关闭客户端”→ 进程退出、托盘图标消失；偏好变“直接退出”；重启后仍生效。
4. 分别设置“最小化到托盘”“直接退出”后点 X：前者隐藏不退出、后者直接退出不弹窗；托盘“退出 Game Link”始终直退不确认。
5. 自动连接：设置关闭“启动时自动连接已启用的网络”→ 重启后已启用网络保持未连接，手动开启后恢复；再打开该偏好重启 → 自动上线（终态网络除外）。
6. 真实联机：按 README 使用 `gamelink-server` 初始化 → 客户端添加服务器/探测并核对证书指纹（与服务器输出一致）→ 建网 → 其他客户端导入 GLI2 邀请码为访客 → 设置角色 → 建隧道/锁定/托盘切换 → 踢出/删除网络；核对界面提示与日志。
7. 偏好为“每次询问/最小化到托盘”时执行 Windows 关机或注销：应用直接退出，不弹询问框、不阻止关机。
8. 任务栏最小化按钮：普通最小化（任务栏保留窗口按钮），与“隐藏到托盘”不同。

## 8. 相关文档

- 协议规范：[docs/protocol.md](../docs/protocol.md)、[docs/protocol-v2-notes.md](../docs/protocol-v2-notes.md)
- 客户端核心稳定 API：[docs/client-v2-api.md](../docs/client-v2-api.md)
- 权限矩阵实现对照：[pkg/protocol/roles.go](../pkg/protocol/roles.go) ↔ [src/lib/permissions.ts](frontend/src/lib/permissions.ts)
- 昵称宽度算法对照：[pkg/protocol/nickname.go](../pkg/protocol/nickname.go) ↔ [src/lib/nickname.ts](frontend/src/lib/nickname.ts)
- 托盘批量开关语义：协议 §5.9.13 ↔ [live_backend.go](live_backend.go)、[shell/tray.go](shell/tray.go)、[src/lib/tray.ts](frontend/src/lib/tray.ts)
