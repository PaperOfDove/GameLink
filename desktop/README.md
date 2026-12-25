# Game Link（鸽链）· Windows 桌面客户端（v0.2.4 / gamelink/2）

Wails v2 + React 19 的 Windows 桌面客户端。**v0.2.4 是测试端口夹具可靠性补丁（基于 v0.2.3）**：协议仍为 `gamelink/2`，桌面界面、数据契约、依赖与客户端/桌面功能行为均不变；
桌面侧仅升级自身版本元数据（桌面 `0.2.4`、PE 固定 `0.2.4.0`）及对应版本字面量，并经本地 replace 编入 `client` 2.0.4 重建单 exe
（`client` 2.0.4 本身亦仅版本元数据；v0.2.4 修复的 LN-R023-01 位于 `tests/` 的测试端口分配器与调用点迁移，测试代码不进入 exe，独立 QA 证据见根 `docs/` 的 v0.2.4 发布/QA 文档，详见 §1.10）。
历史说明：v0.2.3 是多所有者 UDP 重连恢复补丁（LN-R022-01 客户端运行时竞态修复，内置 client 2.0.3，见 §1.9；其外部 Linux 复测结论记录于 §1.10）；
v0.2.2 是测试稳定性补丁（LN-R021-01，内置 client 2.0.2，见 §1.8）；v0.2.1 是 v0.2.0 的补丁版本（LN-002：成员初始可见邀请列表同步时序，内置 client 2.0.1，见 §1.7）。
v0.2.0 曾按已冻结的 gamelink/2 协议重做了界面数据契约与交互：持久化网络、四级角色（JSON 整数 1..4：房主 / 管理员 / 玩家 / 访客）、
每成员独立邀请码、设备指纹绑定、多所有者隧道、昵称 + 只读设备名双层显示、Windows 原生托盘与关闭偏好。

> **桌面 0.2.4 发布候选状态**：`live_backend.go` 已接入真实客户端核心 `client.Manager` v2（本次内置 `client.ClientVersion=2.0.4`，
> 协议 `gamelink/2`；与 `cmd/gamelink-server` 0.2.4 真实进程联调通过）。桌面端不包含“尚未接入”占位或 Mock 后端：
> 生产构建的 `frontend/dist` 经 `__GAMELINK_ALLOW_MOCK__=false` 编译期裁剪 TS Mock 与演示种子数据，exe 内嵌资源中
> 不含演示数据/演示存储键；所有网络、角色、邀请、隧道、中继、托盘批量开关、关闭退出均走真实核心。

## 1. v0.2 功能一览（v0.2.1 / v0.2.2 / v0.2.3 / v0.2.4 沿用）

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

### 1.7 v0.2.1 补丁说明（LN-002：成员初始可见邀请列表同步）

> 历史说明：本节记录 v0.2.1 的 LN-002 修复与当时（client 2.0.1 / server 0.2.1）的验证证据；v0.2.2 / v0.2.3 / v0.2.4 沿用该行为，并在 client 2.0.2 / 2.0.3 / 2.0.4 中继续携带（见 §1.8、§1.9、§1.10）。

- **版本关系**：桌面 `appVersion=0.2.1`（PE `FileVersion`/`ProductVersion=0.2.1`，原始数值/固定版本 `0.2.1.0`）；内置客户端核心
  `client.ClientVersion=2.0.1`（HELLO 与 `gamelink-client` 版本 2.0.1）；协议仍为 `gamelink/2`（ALPN、消息类型、端口/部署语义不变）。
  桌面 0.2.1 仅通过 `desktop/go.mod` 的本地 `replace github.com/game-link/game-link => ../` 编入修复后的 `client`，
  桌面 DTO、界面与事件契约未改；依赖版本未改。v0.2.0 与 0.2.1 在 `gamelink/2` 协议层互通，但发布时建议服务端/客户端/桌面统一到 0.2.1。
- **LN-002 根因与修复（在 `client` 2.0.1 中完成，本仓库桌面代码未改 client 核心）**：成员会话（管理员/玩家/访客）此前在初始
  `INVITE_LIST` 响应尚未应用时就先置为 online 并唤醒 `WaitReady`，一次性读取（以及首次在线快照）可能只看到空/过期邀请记录。
  2.0.1 调整为：认证快照 → 补拉 `NETWORK_GET` → 初始 `INVITE_LIST` 同步并应用（暂时性失败重试、事件代次保护、关闭/终态分类；
  持续失败不进入 online，由退避重连重试）→ `onNetworkOnline`；角色实际变化时主动重拉；`Status.Invites` 读取时按当前角色二次过滤；
  `RefreshNetwork` 不再静默吞掉邀请同步错误（取消 → `CANCELED`，超时 → `TIMEOUT`）。
- **对 GUI 的影响**：`LiveBackend` 不单独缓存或二次拉取邀请——`GetBootstrap`/`Status` 直接映射 `Manager.Statuses()`/`Status()` 的
  `Invites`/`OwnInvite`，邀请面板（`InvitesPanel`）只渲染 `network.invites`，没有独立的异步拉取。修复后：
  - `ImportInvite`（核心 `waitImportReady` 等在线）返回的 `Network`，以及重启自动连接/手动开启后**首次进入 online 的快照**，
    即携带当前角色可见的完整邀请历史（管理员 = 自己 + 当前玩家/访客创建的记录；玩家/访客 = 仅自己创建的记录；房主 = 全部），
    不会出现“已在线但邀请记录为空/只有当前邀请码、稍后才补齐”的中间态，也无需靠后续事件或 1.5 秒轮询补救。
  - 管理员/玩家的 `replaced`/`revoked`/`invalid`（如 `role_changed`）历史记录可直接在邀请记录表中看到；降权时读取时过滤立即隐藏
    不再可见的他人记录，不会短暂越权展示。
  - 启动、重连、立即打开邀请面板读取的是同一个 `GetBootstrap` 快照，桌面侧不需要也不存在显式 sleep、轮询等待或对 client 核心的改动。
  - 桌面端原有的事件推送 `state-changed`（事件到达时重新读取 `Statuses()` 构建快照）与 1.5 秒轮询兜底保留，二者只负责刷新，
    不再承担“补齐邀请”的职责。
- **桌面级验证（v0.2.1 新增）**：`TestDesktopIntegrationV2MemberInviteHistoryAtOnline`（`desktop/invite_sync_ln002_test.go`）以真实
  `gamelink-server` 0.2.1 子进程 + 真实 `client.Manager` 2.0.1 经 `App`/`LiveBackend` 验证：成员由访客提升为管理员 → 生成 1 日邀请码 A →
  替换为 3 日邀请码 B（历史 A `replaced/replaced` + B `active`，仅自己的记录，不含房主记录）→ `App.shutdown` 真实退出 → 同一数据目录
  重启 → `StartAutoConnect()`（与 `App.startup` 自动连接等价）→ `Manager.WaitReady` 返回后**不做任何 sleep/轮询**立即 `GetBootstrap()`，
  快照即为 online + 完整历史 + 恢复的当前 `GLI2` 明文；同时断言后端推送给前端的首份 `status=online` 的 `state-changed` 载荷已完整；
  再降为玩家后仅保留自己的历史（A `replaced` + B `invalid/role_changed`）且当前邀请明文清除。该测试连续 10 轮通过。
  （旧顺序的确定性复现依赖 `client` 包未导出的测试钩子，见 `client/invite_sync_ln002_test.go`；桌面测试本身是修复后行为的回归护栏，
  不模拟旧顺序；本地未运行 `-race`。）

### 1.8 v0.2.2 补丁说明（测试稳定性：LN-R021-01 测试同步修复随 client 2.0.2 编入）

> 历史说明：本节记录 v0.2.2 的补丁内容与当时（client 2.0.2 / server 0.2.2）的验证证据；v0.2.3 / v0.2.4 沿用该测试同步修复并在 client 2.0.3 / 2.0.4 中继续携带（见 §1.9、§1.10）。

- **版本关系**：桌面 `appVersion=0.2.2`（PE `FileVersion`/`ProductVersion=0.2.2`，原始数值/固定版本 `0.2.2.0`）；内置客户端核心
  `client.ClientVersion=2.0.2`（HELLO 与 `gamelink-client` 版本 2.0.2）；协议仍为 `gamelink/2`（ALPN、消息类型、端口/部署语义不变）。
  桌面仍仅通过 `desktop/go.mod` 的本地 `replace github.com/game-link/game-link => ../` 编入同一工作树的 `client` 源码；
  依赖版本、桌面 DTO、界面、事件契约与业务逻辑均未改。v0.2.0 / v0.2.1 / v0.2.2 在 `gamelink/2` 协议层互通，发布时建议服务端/客户端/桌面统一到 0.2.2。
- **补丁性质（无客户端功能行为变化）**：v0.2.2 是**测试稳定性补丁**——除版本字符串与说明/注释文字外，客户端核心没有产品运行逻辑变化。
  LN-R021-01 是 `client` 重启恢复测试的同步缺陷：在 `-race` 并发下，测试未等待 host 快照包含新隧道就调用 `LockTunnel`，偶发 `TUNNEL_NOT_FOUND`；
  修复仅调整测试等待并完成同类测试同步审计（不改产品逻辑），详见仓库根 `docs/`（§17）与 v0.2.2 QA/复测任务书。
- **桌面侧改动范围**：仅版本元数据与对应字面量——`wails.json` `productVersion`、`build/windows/info.json`（固定 `0.2.2.0`，0804/0409
  `FileVersion`/`ProductVersion`=`0.2.2`）、`backend.go` `appVersion`、`frontend/package.json` 与 `frontend/package-lock.json` 顶层/根包 `version`、
  TS Mock / 演示种子 / 夹具 / 测试断言（含旧版 GLI1 提示与导入提示中的版本号）、类型契约与样式文件头注释及本 README；
  `live_backend.go`、`invite_sync_ln002_test.go` 仅更新说明性注释。未改依赖、协议、DTO、前端业务逻辑、Wails 绑定或托盘行为。
- **桌面级验证（v0.2.2 本次实跑）**：`desktop/scripts/check.ps1` 通过（tsc --noEmit；vitest 7 文件 67 用例全部通过；生产前端构建成功；
  gofmt / go vet / go test 通过）。无缓存 `go test ./... -count=1 -v` 全部通过：`desktop/shell` 13 用例 + `desktop` 6 个基础单元测试 +
  **3 个真实集成测试**（`TestDesktopIntegrationV2FullFlow`、`TestDesktopIntegrationV2CloseReleaseAndRestart` 与 v0.2.1 引入、v0.2.2 沿用的
  `TestDesktopIntegrationV2MemberInviteHistoryAtOnline`），均以自构建并启动的真实 `gamelink-server` 0.2.2 子进程 + 真实 `client.Manager` 2.0.2
  经 `App`/`LiveBackend` 验证，LN-002 回归仍通过。`tray_app_test.go` 对 `Boot.About.Version` 的断言与 TS Mock `about.version` 断言均为 `0.2.2`。
- **-race 边界**：LN-R021-01 只在 `-race` 并发下偶发，Windows 本机无 gcc/CGO（`CGO_ENABLED=0`），本次桌面质量门/集成测试未启用 `-race`；
  修复的真实 `-race` 多轮复测需在具备 C 工具链的 Linux 环境按复测任务书执行，不在桌面工程师范围（桌面侧也未重跑根模块测试）。
- **产物**：`desktop/scripts/build.ps1` 重新执行 `npm ci` → 生产前端构建 → Wails production 单 exe，并覆盖 `dist/GameLink.exe`；
  新产物 15,794,176 字节 / 15.06 MB，SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`，
  PE `FileVersion`/`ProductVersion=0.2.2`（固定 `0.2.2.0`），明细见 §2。

### 1.9 v0.2.3 补丁说明（多所有者 UDP 重连恢复：LN-R022-01 运行时竞态修复 + 测试同步强化随 client 2.0.3 编入）

> 历史说明：本节记录 v0.2.3 的补丁内容与交付时的证据边界（含“当时未宣称 LN-R022-01 已由外部 Linux `-race` 实测关闭”的历史表述）；v0.2.4 沿用该修复（client 2.0.4），外部 Linux `-race` 8/8、LN-R022-01 closed、B4/C-upgrade PASS 的关闭记录见 §1.10。

- **版本关系**：桌面 `appVersion=0.2.3`（PE `FileVersion`/`ProductVersion=0.2.3`，原始数值/固定版本 `0.2.3.0`）；内置客户端核心
  `client.ClientVersion=2.0.3`（HELLO 与 `gamelink-client` 版本 2.0.3）；服务端 `gamelink-server` 0.2.3；协议仍为 `gamelink/2`
  （ALPN、消息类型、数据报格式、端口/部署语义不变）。桌面仍仅通过 `desktop/go.mod` 的本地 `replace github.com/game-link/game-link => ../`
  编入同一工作树的 `client` 源码；`desktop/go.mod`/`go.sum`、桌面依赖版本、DTO、界面、事件契约与 Wails 绑定均未改。
  v0.2.0 / v0.2.1 / v0.2.2 / v0.2.3 在 `gamelink/2` 协议层互通，发布时建议服务端/客户端/桌面统一到 0.2.3。
- **补丁性质（含客户端核心真实运行时修复；桌面 GUI 无功能行为变化）**：与 v0.2.2 纯测试同步补丁不同，v0.2.3 编入的 `client` 2.0.3
  包含 LN-R022-01 的**真实客户端运行时竞态修复**（`client/relay_session.go`、`client/member.go`）：服务端在成员重连
  `MEMBER_RESUME`/`NETWORK_OPEN` 绑定新连接后即广播隧道 online 并转发请求者的 DATAGRAM / 入站 TCP 流，而新客户端
  `relayConn` 的 `nets`/`own` 视图要等认证响应 → `applySnapshot` → `syncNetwork` 才登记；旧实现 `handleDatagram` 在 `rn==nil` 时直接丢包、
  `handleOwnerTCPStream` 以 `SERVICE_NOT_FOUND` 重置流。修复为增加 `syncCh`/`signalSyncedLocked` 与 `relayOwnerSyncWait=2s` 兜底：
  所有者侧提前到达的数据报/入站流短暂等待视图登记后再处理；`droppedNets` 保证 `dropNetwork` 显式移除网络的迟到交付仍立即丢弃、
  不阻塞其他网络。不改协议/API/schema/业务语义，正常路径与桌面调用面不变；**桌面自身没有客户端功能行为变化**。
- **随客户端工作树交付的测试同步强化与审计（测试代码，不进入 exe）**：新增 `waitTunnelsReady`（要求指定隧道全部 `Enabled && Online`、
  在线无 `ListenErrors`，超时打印 state/rev/listen_errors/relay_errors/各隧道标志）与 `udpEchoThroughDiag`（保持 6s/300ms/60ms 不变，
  失败附 attempts 与状态诊断），不靠 sleep/加大超时掩盖；`relay_integration_test.go`、`lifecycle_restart_test.go` 的重启/离线后
  UDP/TCP 回显点补齐等待；新增 `client/relay_owner_ready_test.go`（`TestOwnerRelayDeliversDuringAuthSnapshotWindow`）确定性回归，
  负向对照（新测试/钩子 + 旧 `relay_session.go`）确定性 FAIL（首包未进入等待登记路径）；同类审计确认 client 中仅这两文件做 UDP 中继回显，其余 UDP 测试仅配置/状态断言。
- **服务端审计（server 0.2.3）**：服务端工程师审计了多所有者 UDP 路由/flow 在所有者断线、重连、清理时的生命周期与事件时序，
  未发现导致 LN-R022-01 的服务端缺陷；`server` 产品代码未改，仅将版本元数据升至 0.2.3 并新增 `server/udp_lifecycle_test.go`
  4 个 UDP 路由生命周期定向/并发压测回归。真实 `-race` 与 Linux/Docker 运行由外部复测覆盖。
- **证据与边界（以修复方交付为准）**：修复方报告确定性负向对照（新测试/钩子 + 旧 `relay_session.go` 在 Linux `-race` 下首包未进入
  等待登记路径而 FAIL）；修复后 owner-ready 回归 `-race -count=100` 100/100 PASS，三用例（`TestMultiOwnerTCPAndUDP`、`TestServerRestartAndClientRestartRecovery`、`TestOwnerRelayDeliversDuringAuthSnapshotWindow`）
  各 `-count=50` 共 150 轮 PASS；Windows 普通/race 与 WSL2 Linux `-race` 累计 300+ 轮全 PASS、0 DATA RACE。但外部报告的 6.35s
  UDP 回显超时**未在本地复现**，因此本补丁同时修复已证实窗口并强化测试/诊断，**不宣称 LN-R022-01 已由外部 Linux `-race` 实测关闭**，
  仍需按 v0.2.3 QA/复测任务书做多轮 `-race` 与高配云主机/公网复测。详见仓库根 `docs/client-v2-api.md` §18 与 v0.2.3 QA/复测任务书；
  桌面工程师本次只运行 desktop 模块质量门/集成测试与只读版本探针，未重跑根模块全套或 `-race`（桌面质量门/构建脚本不启用 `-race`）。
- **桌面侧改动范围**：仅版本元数据与对应字面量——`wails.json` `productVersion`、`build/windows/info.json`（固定 `0.2.3.0`，0804/0409
  `FileVersion`/`ProductVersion`=`0.2.3`）、`backend.go` `appVersion`、`frontend/package.json` 与 `frontend/package-lock.json` 顶层/根包 `version`、
  TS Mock `about.version` / 演示种子启动日志 / 夹具与界面测试断言（含旧版 GLI1 提示与导入提示中的版本号）、类型契约与样式文件头注释及本 README；
  `live_backend.go`、`invite_sync_ln002_test.go` 仅更新说明性注释。未改 `go.mod`/`go.sum`、依赖、协议、DTO、前端业务逻辑、Wails 绑定或托盘行为。
- **桌面级验证（v0.2.3 本次实跑）**：`desktop/scripts/check.ps1` 通过（tsc --noEmit；vitest 7 文件 67 用例全部通过；生产前端构建成功；
  gofmt / go vet / go test 通过）。另以隔离 Go 工具链无缓存运行 `go test ./... -count=1 -v` 全部通过：`desktop/shell` 13 用例 + `desktop`
  9 个顶层测试（6 个基础单元 + **3 个真实集成测试** `TestDesktopIntegrationV2FullFlow`、`TestDesktopIntegrationV2CloseReleaseAndRestart`、
  `TestDesktopIntegrationV2MemberInviteHistoryAtOnline`），共 22 个顶层测试全部 PASS。集成测试在运行时自构建并启动真实 `gamelink-server` 0.2.3 子进程
  （由 `desktop/go.mod` 本地 replace 指向同一工作树）+ 真实 `client.Manager` 2.0.3，经 `App`/`LiveBackend` 验证；绑定层测试断言
  （`Boot.About.Version == "0.2.3"`）与 TS Mock `about.version == "0.2.3"` 同步通过。只读探针：`gamelink-client version` 输出 2.0.3、
  `gamelink-server version` 输出 0.2.3、`go version -m dist/GameLink.exe` 含 `dep github.com/game-link/game-link => ../ (devel)`；
  exe 内嵌前端含 `不兼容 v0.2.3`（不含 `不兼容 v0.2.2`、`GLI2-demo-host`、`gamelink.desktop.mock.v2` 等旧版本/演示标记）。
- **产物**：`desktop/scripts/build.ps1` 重新执行 `npm ci` → 生产前端构建（`index-CizvdTGN.js` 361.58 kB / gzip 112.13 kB）→ Wails production 单 exe，
  并覆盖 `dist/GameLink.exe`；新产物 **15,796,736 字节 / 15.06 MB**，SHA-256
  `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`，本地构建时间 2026-12-25 17:19:31 +08:00，
  PE `FileVersion`/`ProductVersion=0.2.3`（原始数值/固定 `0.2.3.0`），`ProductName`/`FileDescription` 不变，明细见 §2。

### 1.10 v0.2.4 补丁说明（测试端口夹具可靠性：LN-R023-01 在 tests/ 修复；桌面/客户端仅版本元数据）

- **版本关系**：桌面 `appVersion=0.2.4`（PE `FileVersion`/`ProductVersion=0.2.4`，原始数值/固定版本 `0.2.4.0`）；内置客户端核心
  `client.ClientVersion=2.0.4`（HELLO 与 `gamelink-client` 版本 2.0.4）；服务端 `gamelink-server` 0.2.4；协议仍为 `gamelink/2`
  （ALPN、消息类型、数据报格式、端口/部署语义不变）。桌面仍仅通过 `desktop/go.mod` 的本地 `replace github.com/game-link/game-link => ../`
  编入同一工作树的 `client` 源码；`desktop/go.mod`/`go.sum`、桌面依赖版本、DTO、界面、事件契约、Wails 绑定与托盘行为均未改。
  v0.2.0 / v0.2.1 / v0.2.2 / v0.2.3 / v0.2.4 在 `gamelink/2` 协议层互通，发布时建议服务端/客户端/桌面统一到 0.2.4。
- **补丁性质（无桌面/客户端功能行为变化）**：v0.2.4 是**测试可靠性补丁**——修复 v0.2.3 外部 Linux 复测的唯一阻断 LN-R023-01：
  QA04 `-count=200` 中 1 次失败源于测试夹具 `freeTCPPort` 连续 bind-close 后端口复用导致 `PORT_CONFLICT`。修复位于 `tests/`
  （按测试作用域保证互不重复的 TCP/UDP 端口分配器与全量调用点迁移、同类夹具审计；测试代码不进入 exe），不在桌面或 `client` 产品代码内；
  产品运行逻辑、协议、公开 API 与客户端功能行为均不变。桌面侧与 `client` 2.0.4 均只同步版本元数据与版本字面量；服务端 0.2.4 亦仅版本元数据。
  LN-R023-01 的修复细节、独立复验与压力复测证据以根 `docs/` 的 v0.2.4 发布/QA 文档为准（由 tests/QA 工程师交付，不在桌面工程师范围）。
- **历史缺陷状态（v0.2.4 发布记录）**：v0.2.3 的外部 Linux 复测 `-race` 8/8 全通过，**LN-R022-01 closed**，**B4/C-upgrade PASS**（记录于根发布文档）；
  v0.2.4 未改动 `client` 运行时逻辑，v0.2.3 的所有者侧重连快照登记修复（§1.9）继续由 client 2.0.4 携带。更早的 LN-R021-01（§1.8）、LN-002（§1.7）继续继承。
- **桌面侧改动范围**：仅版本元数据与对应字面量——`wails.json` `productVersion`、`build/windows/info.json`（固定 `0.2.4.0`，0804/0409
  `FileVersion`/`ProductVersion`=`0.2.4`）、`backend.go` `appVersion`、`frontend/package.json` 与 `frontend/package-lock.json` 顶层/根包 `version`、
  TS Mock `about.version` / 演示种子启动日志 / 夹具与界面测试断言（含旧版 GLI1 提示与导入提示中的版本号）、类型契约与样式文件头注释及本 README；
  `tray_app_test.go` 绑定层版本断言同步为 `0.2.4`，`live_backend.go`、`invite_sync_ln002_test.go` 仅更新说明性注释。
  未改 `go.mod`/`go.sum`、依赖、协议、DTO、前端业务逻辑、Wails 绑定或托盘行为；未改 `server/`、`tests/`、根 `docs/` 或 `dist/` 旧归档。
- **桌面级验证（v0.2.4 本次实跑）**：`desktop/scripts/check.ps1` 通过（tsc --noEmit；vitest 7 文件 67 用例全部通过；生产前端构建成功；
  gofmt / go vet / go test 通过）。另以隔离 Go 工具链无缓存运行 `go test ./... -count=1 -v` 全部通过：`desktop/shell` 13 用例 + `desktop`
  9 个顶层测试（6 个基础单元 + **3 个真实集成测试** `TestDesktopIntegrationV2FullFlow`、`TestDesktopIntegrationV2CloseReleaseAndRestart`、
  `TestDesktopIntegrationV2MemberInviteHistoryAtOnline`），共 22 个顶层测试全部 PASS。集成测试在运行时自构建并启动真实 `gamelink-server` 0.2.4 子进程
  （由 `desktop/go.mod` 本地 replace 指向同一工作树）+ 真实 `client.Manager` 2.0.4，经 `App`/`LiveBackend` 验证；绑定层测试断言
  （`Boot.About.Version == "0.2.4"`）与 TS Mock `about.version == "0.2.4"` 同步通过。只读探针：`gamelink-client version` 输出 2.0.4、
  `gamelink-server version` 输出 0.2.4、`go version -m dist/GameLink.exe` 含 `dep github.com/game-link/game-link => ../ (devel)`；
  exe 内嵌前端含 `旧版 GLI1 邀请码不兼容 v0.2.4`（字节级扫描确认不含 `v0.2.3`/`v0.2.2` 及 `GLI2-demo-host`、`gamelink.desktop.mock.v2`、`DESKTOP-7K3Q9M2` 等旧版本/演示标记；
  含 `2.0.3` 的 14 处均为间接依赖 `go-toast/v2 v2.0.3` 的构建信息，与桌面/客户端版本无关）。
- **产物**：`desktop/scripts/build.ps1` 重新执行 `npm ci` → 生产前端构建（`index-ChNllan4.js` 361.58 kB / gzip 112.13 kB、`index-P2BV8vfw.css` 92.02 kB）→ Wails production 单 exe，
  并覆盖 `dist/GameLink.exe`；新产物 **15,796,736 字节 / 15.06 MB**，SHA-256
  `f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`，本地构建时间 2026-12-25 19:57:47 +08:00，
  PE `FileVersion`/`ProductVersion=0.2.4`（原始数值/固定 `0.2.4.0`），`ProductName`/`FileDescription` 不变，明细见 §2。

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
- **发布候选产物（v0.2.4 本次实建，已覆盖旧 0.2.3 的 `dist/GameLink.exe`）**：`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 为同一文件
  （字节数、构建时间与 SHA-256 一致），**15,796,736 字节 / 15.06 MB**（与 v0.2.3 字节数相同但内容不同），SHA-256
  `f182ae3069c13be3d8b3e0edebee3c404069c6458f391ba274bed411e00bf3ca`（本地构建时间 2026-12-25 19:57:47 +08:00）。
  PE `FileVersion`/`ProductVersion` = `0.2.4`（`FileVersionRaw`/`ProductVersionRaw` = `0.2.4.0`，对应 `info.json` 固定版本 `0.2.4.0`），
  `FileDescription` = “Game Link（鸽链）桌面客户端”，`ProductName` = “Game Link（鸽链）”（与 0.2.3 一致，CompanyName=`Game Link`、
  OriginalFilename=`GameLink.exe` 均未变）。
  `dist/GameLink.exe` 与 `desktop/build/bin/` 均被仓库 `.gitignore` 忽略，由 release 流程统一归档/校验。
- **v0.2.3 历史产物（已被 v0.2.4 取代，哈希仅作历史存档，勿用于 0.2.4 校验）**：15,796,736 字节 / 15.06 MB，SHA-256
  `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`（本地构建时间 2026-12-25 17:19:31 +08:00），
  PE `FileVersion`/`ProductVersion` = `0.2.3`（固定 `0.2.3.0`）。
- **v0.2.2 历史产物（已被 v0.2.3、v0.2.4 取代，哈希仅作历史存档，勿用于 0.2.4 校验）**：15,794,176 字节 / 15.06 MB，SHA-256
  `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`（本地构建时间 2026-12-25 11:39:37 +08:00），
  PE `FileVersion`/`ProductVersion` = `0.2.2`（固定 `0.2.2.0`）。
- **v0.2.1 历史产物（已被 v0.2.2、v0.2.3、v0.2.4 取代，哈希仅作历史存档，勿用于 0.2.4 校验）**：15,794,176 字节 / 15.06 MB，SHA-256
  `e2ba25a36b740e3d4f4bbfac99ca8c0887b5bb18cf3f3e6b771cc6d660bd7434`（本地构建时间 2026-12-25 02:48:18 +08:00），
  PE `FileVersion`/`ProductVersion` = `0.2.1`（固定 `0.2.1.0`）。
- **v0.2.0 历史产物（已被 v0.2.1、v0.2.2、v0.2.3、v0.2.4 取代，仅存档，勿用于 0.2.4 校验）**：15,782,400 字节 / 15.05 MB，SHA-256
  `ab228e5b2a6cfe3be38d721f4b411796e642ae258803d6ae6f63a15ee74da6a2`，PE `FileVersion`/`ProductVersion` = `0.2.0`（固定 `0.2.0.0`）。
- **dist 旧归档**：`dist/` 下 `game-link-v0.2.3-source.tar.gz`、`game-link-v0.2.3-source.zip`、`SHA256SUMS`（仍登记旧 v0.2.3 `GameLink.exe` 哈希 `d08f2316…a5c9fc`）与
  `RETEST-HANDOFF-v0.2.3.md` 仍为 v0.2.3 发布归档，`compat/` 为随附兼容归档；本次桌面补丁只覆盖 `dist/GameLink.exe`，未改动这些旧归档（由 release-v024 流程统一清理/重建）。
- 运行要求：Windows 10 2004+ / Windows 11，已安装 Microsoft Edge WebView2 Runtime；普通用户权限即可。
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
  integration_v2_test.go  真实 gamelink-server 0.2.4 子进程 + 真实 client.Manager 2.0.4 的 App 绑定级集成测试（全流程 / 退出释放与重启）
  invite_sync_ln002_test.go  v0.2.1 引入、v0.2.2/v0.2.3/v0.2.4 沿用的 LN-002 桌面回归：成员邀请历史在首次在线快照与 state-changed 推送中完整（真实 server + client）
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
    src/styles/v2.css     v0.2 新增界面样式（v0.2.1/v0.2.2/v0.2.3/v0.2.4 沿用；沿用暗色 + 樱花粉/紫罗兰令牌）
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
| `..\scripts\go.ps1 test ./... -count=1 -v`（desktop） | `desktop/shell`（关闭/托盘/偏好 13 用例）+ `desktop`：托盘/App 桥接/真实核心基础单元测试（6 个）+ **3 个真实集成测试**（`TestDesktopIntegrationV2FullFlow`、`TestDesktopIntegrationV2CloseReleaseAndRestart` 与 v0.2.1 引入、v0.2.2/v0.2.3/v0.2.4 沿用的 `TestDesktopIntegrationV2MemberInviteHistoryAtOnline`；自构建并启动真实 `gamelink-server` 0.2.4 子进程 + 真实 `client.Manager` 2.0.4） | 全部通过（v0.2.4 本次实跑无缓存 `-count=1 -v`，22 个顶层测试全部 PASS） |
| `..\scripts\go.ps1 vet ./...`（desktop） | Go vet | 通过（由 check.ps1 执行） |
| `pwsh -NoProfile -File desktop/scripts/check.ps1` | 上述前端 + Go 全套质量门 | 通过（v0.2.4 本次实跑：tsc / vitest 67 用例 / 生产构建 / gofmt / vet / go test） |
| `pwsh -NoProfile -File desktop/scripts/build.ps1` | npm ci → 生产前端构建 → Wails production 单 exe → 复制到 `dist/GameLink.exe` | 通过（v0.2.4 本次实跑：15,796,736 字节 / 15.06 MB，SHA-256 `f182ae30…e00bf3ca` 见 §2；PE 0.2.4 / 0.2.4.0） |
| `..\scripts\go.ps1 run ./cmd/gamelink-client version` / `./cmd/gamelink-server version`（仓库根，只读版本探针） | 根模块 CLI/服务端版本输出（v0.2.4 版本元数据由客户端/服务端工程师交付；桌面工程师本次只运行 desktop 模块质量门/集成测试与此只读探针，未重跑根模块测试、`tests/` 压力或 `-race`） | `gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)`；`gamelink-server 0.2.4 (protocol v2)`；v0.2.3 外部 Linux `-race` 8/8、LN-R022-01 closed、B4/C-upgrade PASS 为历史关闭记录（见 §1.10 与根 `docs/`） |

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
- **v0.2.1 LN-002 邀请同步（新增，详见 §1.7）**：管理员生成 1 日邀请码并替换为 3 日邀请码后，`GetBootstrap` 快照立即含自己的完整历史
  （旧码 `replaced/replaced` + 新码 `active`），且不含房主记录；真实退出并以同一数据目录重启、`StartAutoConnect()` 后 `WaitReady` 返回
  立即 `GetBootstrap()`（无 sleep/轮询）即为 online + 完整历史 + 恢复的当前 `GLI2` 明文；首份 `online` 的 `state-changed` 推送载荷同样完整；
  降为玩家后仅保留自己的历史（旧码 `replaced` + 新码 `invalid/role_changed`）且当前邀请明文清除。

**已知无法自动验证 / 边界（如实记录）：**
- **未在本次自动验证中启动真实 exe 的 WebView2 窗口/托盘（v0.2.4 重建后同样未启动 exe）**：v0.2.4 仅重建单 exe 并校验 PE 版本/大小/SHA-256 与内嵌前端版本标记；
  未启动 `dist/GameLink.exe`、未触发或绕过 SmartScreen。真实 WebView2 界面渲染、关于页/设置页/侧栏“版本 v0.2.4”的实际显示（版本字面量仅由 Go 单测/集成断言与前端 jsdom 测试覆盖，未做真实 exe 目视）、邀请面板真实视觉与即时刷新、
  托盘图标显示、左键/双击恢复窗口、右键菜单文案/置灰实时刷新、`OnBeforeClose`/`runtime.WindowHide`/`runtime.Quit` 窗口行为、
  `WM_QUERYENDSESSION` 关机放行、任务栏普通最小化与托盘隐藏差异均需人工在桌面会话复核（§7 清单）。自动化证据仅覆盖 Go 后端/绑定/托盘状态机逻辑与前端 jsdom 测试。
- **v0.2.4 补丁证据边界**：v0.2.4 是测试端口夹具可靠性补丁，LN-R023-01 的修复位于 `tests/`（测试代码不进入 exe），桌面与客户端自身无功能行为变化；本次桌面质量门与 3 个真实集成测试（真实 `gamelink-server` 0.2.4 子进程 + 真实 `client.Manager` 2.0.4）
  无缓存 `-count=1 -v` 全部通过，v0.2.1 引入的 LN-002 回归测试同样通过（v0.2.1/v0.2.2/v0.2.3 当时的 `-count=10`/`-race`/外部复测证据为历史记录，见 §1.7/§1.8/§1.9；本次未重跑）。
  LN-R023-01 的端口分配器修复、同类夹具审计与独立 QA 压力复测（如 QA04 `-count=300/500`）由 tests/QA 工程师交付，结论以根 `docs/` 的 v0.2.4 QA/发布文档为准；桌面工程师本次未重跑 `tests/` 或根模块测试全套。
  v0.2.3 的 LN-R022-01 已按外部 Linux 复测关闭（`-race` 8/8、B4/C-upgrade PASS，历史关闭记录见 §1.10）；桌面质量门/构建脚本不启用 `-race`，桌面工程师本次未运行 `-race`。
  真实 Linux 多轮 `-race`、高配云主机/公网复测、Docker/systemd 部署验证不在桌面工程师范围，按 v0.2.4 复测任务书执行。
- **真实硬件设备指纹/Windows DPAPI**：集成测试注入合成指纹（不读取真实 MachineGuid/SMBIOS、不写真实密钥）；Windows 真实 DPAPI 与指纹采集路径沿用 `client` 包自带测试与此前 v0.2.0 桌面接入（t5/t3）交付，
  本次桌面集成测试仍走 Windows 上的 DPAPI 加密存储（临时数据目录），但设备指纹为合成值。
- **托盘菜单 `SetTitle/Enable/Disable` 运行时更新**：逻辑与状态同步已由 Go 单测/集成测试验证；energye/systray 在真实通知区的视觉更新需人工确认。
- **SmartScreen/代码签名**：未签名、未触发/绕过 SmartScreen；发布签名由 release 流程处理。
- 根 `dist/`/`build/bin/` 产物被 `.gitignore` 忽略，未提交；未 commit/tag/push。

## 6. 真实客户端核心接入映射（t5 已完成，v0.2.1 / v0.2.2 / v0.2.3 / v0.2.4 沿用）

`App` 绑定方法 → `Backend`（`LiveBackend`）→ `client.Manager` v2 / 桌面壳层：
- `GetBootstrap` ← `Manager.Statuses()` + `Nickname()`/`DeviceName()`/`HostInfos()` + 内存日志；`NetworkStatus.State`（`stopped`→`offline`）→ UI `status`；
  `Snapshot`（Host/Members/Tunnels/Lock/QuotaDisabled/GuestRetained/Online）→ DTO；`Invites`（随 client 2.0.1 修复，v0.2.2 经 client 2.0.2、v0.2.3 经 client 2.0.3、v0.2.4 经 client 2.0.4 继续携带；首次 online 即完整可见历史）；
  `OwnInvite`（仅未过期且有明文时映射）；`ListenErrors` 转中文提示。
- `UpdateProfile` ← `SetNickname(raw)`（无 ctx）；`UpdatePreferences`/`SetCloseBehavior`/`ResolveClose` ← App 状态机 + `desktop.json`（`autoConnect` 亦持久化于此）。
- `SaveServer/DeleteServer/ProbeServerFingerprint/ConfirmServerFingerprint` ← `HostInfo*/AddHostServer/RenameHostServer/RemoveHostServer/ChangeHostServerAddress/ProbeHostFingerprint/ConfirmHostFingerprint`；
  `ServerProfile.ID` = 规范化服务器地址；`Fingerprint` 已固定→`ServerFingerprint`，待确认→`PendingFingerprint`。
- `CreateNetwork` ← `CreateHostNetwork`（等待在线/终态）+ `GenerateInvite(ttl)`；`DeleteNetwork` ← `DeleteHostNetwork`；`SetNetworkEnabled` ← `SetNetworkEnabled`（Start/Stop 语义）；
  `ImportInvite` ← `ImportInvite(ctx, code, ImportOptions{})`（核心 `waitImportReady` 等在线；LN-002 修复后返回时初始可见邀请已同步应用，v0.2.2 / v0.2.3 / v0.2.4 沿用）。
- `SetMemberRole` ← `SetMemberRole(ctx,nid,mid,protocol.Role)`；`KickMember` ← `KickMember`。
- `CreateInvite` ← `GenerateInvite(ctx,nid,ttl)`；`RevokeInvite` ← `RevokeInvite(ctx,nid,inviteID)`；返回后用 `Status(nid)` 组装最新 Network。
- `CreateTunnel/UpdateTunnel/SetTunnelEnabled/DeleteTunnel/LockTunnel/UnlockTunnel` ← 同名 `Manager` 方法（`client.TunnelInput`），返回更新后的 `NetworkStatus`。
- `ToggleAllTunnels` ← `Manager.ToggleAllTunnels(ctx)` → `{Action, Changed=SucceededCount, Skipped=SkippedCount, Failed=FailedCount, Message}`；托盘 `TrayMenuState` ← `Manager.TunnelSwitchState()`。
- 事件：`Subscribe()` 事件循环 → 日志 + `toast`/`state-changed`（见 §4）；`Close()` ← `Manager.Close()`（幂等；隐藏托盘不调用）。
- 错误：`errors.As(*client.Error)` 取 `Message`（中文，直接展示；剥去 `CODE:` 前缀）；`context.DeadlineExceeded` 等归一中文；操作失败写入对应网络日志（warn/error）。
- 自动连接：`client.Options.AutoStart=false`；`App.startup` 在 `autoConnect` 为 true 时调用 `StartAutoConnect()` → `Manager.StartEnabled()`。
- 版本：桌面 `appVersion=0.2.4`（PE `0.2.4` / 固定 `0.2.4.0`）；客户端核心 `client.ClientVersion=2.0.4`（协议仍 `gamelink/2`）；服务端默认版本 `0.2.4`。LN-R022-01 的多所有者 UDP 重连恢复修复位于 `client` 核心内部（见 §1.9），v0.2.4 的测试端口夹具修复位于 `tests/`（见 §1.10），桌面调用面与 DTO 未变。

## 7. 人工验证清单（真实桌面会话，release exe）

1. 以隔离数据目录启动 `dist/GameLink.exe`（`$env:GAMELINK_DATA_DIR=<临时目录>`）：出现 WebView2 主窗口；无网络时显示真实模式空态与侧栏“客户端已就绪”；通知区出现 Game Link 图标。
2. 托盘：左键单击/双击图标恢复主窗口；右键出现 显示主窗口 / 开启所有隧道（无自有隧道时置灰）/ 退出 Game Link。
3. 设置 → 关闭主窗口时 = 每次询问：点 X → 弹询问框，默认焦点“最小化到托盘”；Esc → 隐藏到托盘、进程/连接仍在；再次 X 仍弹窗；勾选“不再询问”+“关闭客户端”→ 进程退出、托盘图标消失；偏好变“直接退出”；重启后仍生效。
4. 分别设置“最小化到托盘”“直接退出”后点 X：前者隐藏不退出、后者直接退出不弹窗；托盘“退出 Game Link”始终直退不确认。
5. 自动连接：设置关闭“启动时自动连接已启用的网络”→ 重启后已启用网络保持未连接，手动开启后恢复；再打开该偏好重启 → 自动上线（终态网络除外）。
6. 真实联机：按 README 使用 `gamelink-server` 初始化 → 客户端添加服务器/探测并核对证书指纹（与服务器输出一致）→ 建网 → 其他客户端导入 GLI2 邀请码为访客 → 设置角色 → 建隧道/锁定/托盘切换 → 踢出/删除网络；核对界面提示与日志。
7. 偏好为“每次询问/最小化到托盘”时执行 Windows 关机或注销：应用直接退出，不弹询问框、不阻止关机。
8. 任务栏最小化按钮：普通最小化（任务栏保留窗口按钮），与“隐藏到托盘”不同。
9. **v0.2.1 LN-002（人工，v0.2.2/v0.2.3/v0.2.4 沿用）**：房主把某成员提升为管理员 → 该成员在真实 exe 中生成 1 日邀请码再更换为 3 日邀请码，邀请记录表立即含旧码“已替换”与新码“有效”；关闭并重新打开 exe（自动连接）后，进入邀请面板即可看到完整历史与当前邀请码明文；房主再将其降为玩家后，界面只保留其自己的记录（原管理员码“已失效/角色变更”）且当前邀请码明文消失。该项与第 3、7 项一样**尚未在真实桌面会话自动验证**，需人工复核；自动化仅覆盖后端/绑定层（§1.7、§1.8、§1.9、§1.10、§5）。
10. **v0.2.4 版本显示（人工）**：真实 exe 的侧栏版本徽标、设置页页脚、关于页版本徽章均显示 `v0.2.4`，关于页“复制诊断信息”含 `版本: v0.2.4`，真实模式启动日志含 `Game Link v0.2.4 已启动`；该项**尚未在真实桌面会话自动验证**（自动化仅覆盖 Go 绑定版本断言 `Boot.About.Version == "0.2.4"` 与前端 jsdom/Mock 版本断言 `about.version == "0.2.4"`），需人工复核。
11. **v0.2.3 多所有者 UDP 重连恢复（历史缺陷 LN-R022-01：已由外部 Linux 复测关闭，v0.2.4 沿用）**：v0.2.3 的外部 Linux 复测 `-race` 8/8 全通过、LN-R022-01 closed、B4/C-upgrade PASS（记录于根发布文档）；v0.2.4 未改客户端运行逻辑，仍建议按根 README 真实联机步骤在真实桌面会话中复核成员重连/重启后其他成员经其 UDP/TCP 隧道回显恢复。该项为外部复测/人工范围，v0.2.4 未新增自动验证。
12. **v0.2.4 LN-R023-01 测试端口夹具可靠性（QA/复测，非桌面功能）**：在 Linux 等具备完整工具链的环境复跑 QA04 `-count=200`（及 v0.2.4 QA 报告建议的更高轮次）确认无 `PORT_CONFLICT`；该项**不在桌面工程师范围**，独立 QA 结论见根 `docs/` 的 v0.2.4 QA/发布文档。

## 8. 相关文档

- 协议规范：[docs/protocol.md](../docs/protocol.md)、[docs/protocol-v2-notes.md](../docs/protocol-v2-notes.md)
- 客户端核心稳定 API：[docs/client-v2-api.md](../docs/client-v2-api.md)
- 权限矩阵实现对照：[pkg/protocol/roles.go](../pkg/protocol/roles.go) ↔ [src/lib/permissions.ts](frontend/src/lib/permissions.ts)
- 昵称宽度算法对照：[pkg/protocol/nickname.go](../pkg/protocol/nickname.go) ↔ [src/lib/nickname.ts](frontend/src/lib/nickname.ts)
- 托盘批量开关语义：协议 §5.9.13 ↔ [live_backend.go](live_backend.go)、[shell/tray.go](shell/tray.go)、[src/lib/tray.ts](frontend/src/lib/tray.ts)
