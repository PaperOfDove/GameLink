# Game Link（鸽链）· Windows 桌面客户端（v0.2.6 / gamelink/2）

Wails v2 + React 19 的 Windows 桌面客户端。v0.2.6 是稳定性补丁版本，在完整保留 v0.2.5 交付能力的基础上完成以下修复与版本升级：

- **CI 桌面集成测试路径修复（ci-desktop-it-path）**：`desktop/integration_v2_test.go` 的 `buildServerBinary()` 在 `GOTMPDIR` 未设置（GitHub Actions 直接运行普通 `go test`）时曾退回 `base := "."`。测试进程 cwd 是 `desktop/`，而 `go build` 子进程的 `cmd.Dir` 是仓库根，相对 `-o` 产物实际写到仓库根、测试却在 `desktop/` 下执行相对路径，导致 3 个真实集成测试均报 `fork/exec gamelink-desktop-it-server-*\gamelink-server.exe: The system cannot find the file specified.` 并残留仓库根目录。现 `goBin`、构建临时目录、`-o` 产物、`cmd.Dir` 全部使用绝对路径；`GOTMPDIR` 为空时改用 `os.TempDir()`；构建后 `os.Stat(bin)` 校验产物存在且非目录；构建/校验失败立即清理本次目录；`TestMain` 清理实际绝对目录。仅测试辅助代码变化，不涉生产业务逻辑。
- **客户端核心 2.0.6（通过 `go.mod` 本地 `replace ../` 编入）**：
  - **LN-R025-02 失败错误帧交付**：服务端 0.2.6 在写出失败响应帧后保持连接等待对端确认（或 1s 宽限）以便 QUIC 重传，并在关闭原因追加 `; code=<API错误码>` 兜底；客户端 2.0.6 在错误帧仍未到达时可从关闭原因还原具体 `*protocol.APIError` 错误码，不再只回退到通用 `UNAUTHORIZED`。桌面 `LiveBackend` 原样本地化客户端错误，无需修改 DTO/业务逻辑；邀请无效/设备拉黑/指纹不符/未授权/邀请过期/成员上限/不支持的版本等错误更可靠地显示真实原因。
  - **LN-R025-03 VLAN 重连数据面**：客户端核心把“计算并发布 VLAN Active 代次”与“武装 relay 收发（`setVLANLease`）”合并进同一 `m.mu` 临界区，避免高负载重连时 `Active=true` 已可见但数据面尚未就绪而丢弃首包；新增确定性就绪回归，重启后测试先等连接代次更新。桌面经 `client.Manager` 自动受益，VLAN 编排/DTO 不变。
  - **LN-R025-01 端口夹具**：仅修复 `client/` 测试侧 `freePort` 临时端口复用（统一分配器、非临时端口段、真实 bind 探测），不影响桌面运行时。
- **服务端 0.2.6 兼容**：桌面 0.2.6 与 server 0.2.6 配合工作；桌面真实集成测试自行构建工作区 `cmd/gamelink-server` 0.2.6 子进程并全部通过。协议仍为 `gamelink/2`，`go.mod`/`go.sum` 依赖版本、客户端/桌面对外 API 与 DTO、扩展清单均未改变；官方扩展 `virtual-lan 1.0.0` 保持不变，其 `min_client_version`/`min_server_version` 仍为 `0.2.5`（VLAN 自 server 0.2.5 引入，兼容下限不随补丁版本上移）。
- **版本**：桌面 `0.2.6`（PE 固定 `0.2.6.0`）、内置 `client.ClientVersion=2.0.6`、服务端 `0.2.6`，协议 `gamelink/2`。v0.2.5 的官方扩展中心/虚拟局域网（virtual-lan 1.0.0）、v0.2.4 的 LN-R023-01 测试端口分配器修复与 v0.2.3 的客户端 UDP/TCP 重连修复继续包含在本版本中。

> 桌面前端生产构建（`frontend/dist`）通过 `__GAMELINK_ALLOW_MOCK__=false` 在编译期裁剪 TS Mock 与演示种子；exe 内嵌资源
> 不含演示存储键/演示邀请码/演示设备名。浏览器预览与前端测试使用 TS Mock 模拟扩展中心与虚拟局域网房间/租约。

## 1. 发布候选产物（v0.2.6 本次实建）

| 项 | 值 |
|---|---|
| 产物 | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe`（同一文件，相同 SHA-256 与 mtime） |
| 大小 | **16,536,576 字节 / 15.77 MB**（较 v0.2.5 的 16,531,968 字节 +4,608 字节） |
| SHA-256 | **`b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`** |
| mtime | `2026-12-27 20:14:30.837 +08:00`（UTC `2026-12-27 12:14:30.837Z`） |
| PE 版本 | `FileVersion`/`ProductVersion = 0.2.6`（原始数值/固定版本 `0.2.6.0`）；`0804`/`0409` 两份资源 `FileVersion`/`ProductVersion` 均为 `0.2.6`（UTF-16 资源扫描 4 处 `0.2.6`，无 `0.2.5`/`0.2.4`）；`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`OriginalFilename=GameLink.exe`、`CompanyName=Game Link` 保持不变（`0409` 对应 `Game Link` / `Game Link desktop client` 不变） |
| 构建 | `pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall` → exit 0（Wails CLI v2.17.4，`windows/amd64` production，`-skipbindings -trimpath`，Go 1.27.5；经本地 replace 编入工作区 `client` 2.0.6） |
| 内嵌前端 | `index-BJth67fc.js` 390.88 kB / gzip 119.26 kB、`index-B8WyJglK.css` 98.30 kB；exe 字节扫描：`旧版 GLI1 邀请码不兼容 v0.2.6`=1、`2.0.6`=1（client.ClientVersion）、`index-BJth67fc.js`/`index-B8WyJglK.css` 各 2、`extension-update-badge`=1、`server-upgrade-notice`=2、`ext-log-list`=2；`v0.2.4`=0，`Game Link v0.2.6 已启动`/`Game Link v0.2.5 已启动` 演示日志与 Mock 标记（`旧版邀请码（GLI1）不兼容 v0.2.6`/`v0.2.5`、`GLI2-demo`、`gamelink.desktop.mock.v2`、`DESKTOP-7K3Q9M2`、`已启动（演示模式`）均为 0。`v0.2.5` 仅保留 3 处**兼容性下限提示**：client 核心“请将服务端升级到 v0.2.5 或更高版本”1 处 + 扩展页“需要升级服务端”提示 2 处（VLAN 自 server 0.2.5 引入，属实且必须保留）。 |
| 签名/边界 | 未签名（`Get-AuthenticodeSignature` = `NotSigned`），首次运行可能触发 SmartScreen；**未启动真实 exe、未绕过 SmartScreen**，真实 WebView2 渲染、托盘与 UAC 交互未做人工目视验证 |

**历史产物（仅作历史核对，非本次交付）**：v0.2.5 `dist/GameLink.exe` 为 16,531,968 字节，SHA-256 `e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3`；已被上表 v0.2.6 产物取代，不得与本次哈希混用。

## 2. 构建与质量门

```powershell
# 前端单独检查（在 desktop/frontend）
npm run typecheck        # tsc --noEmit
npm test                 # vitest run：8 个测试文件 / 73 用例
npm run build            # tsc --noEmit && vite build → frontend/dist（被 .gitignore 忽略，由 Wails 内嵌）

# 桌面质量门（前端 typecheck/vitest/build + Go gofmt/vet/test）
pwsh -NoProfile -File desktop/scripts/check.ps1

# 无缓存 Go 全量（desktop 独立 module，使用工作区隔离 Go 与绝对 GOTMPDIR）
..\scripts\go.ps1 test ./... -count=1 -v

# CI 等价：在 desktop 目录清空 GOTMPDIR（不设置），普通 go test 自行回退 os.TempDir()
go test -count=1 -v ./...

# 重建单 exe（复制到仓库根 dist/GameLink.exe）
pwsh -NoProfile -File desktop/scripts/build.ps1 -SkipInstall
```

本次实跑证据（v0.2.6 工作树，日志留存于本地忽略目录 `.tools/tmp/gui-dev-v026-t5-*.log`）：

- **前端**：`npm run typecheck` exit 0；`npm test` **Test Files 8 passed，Tests 73 passed**（v0.2.5 为 8 文件 72 用例；新增 app.test 关于页/侧边栏版本断言，bridge.test 校验 Mock 启动日志、当前 clientVersion `0.2.6` 与官方清单最低版本 `0.2.5`，extensions.test 校验扩展卡片显示当前客户端 `v0.2.6` 与 ≥ `v0.2.5`/`v0.2.5` 并继续期望升级提示 `v0.2.5`）；`npm run build` exit 0（`index-BJth67fc.js` 390.88 kB）。
- **桌面质量门**：`desktop/scripts/check.ps1` exit 0：`[1/5]` tsc 通过、`[2/5]` vitest 8/73 通过、`[3/5]` vite build 成功、`[4/5]` `gofmt -l` 无输出、`go vet ./...` exit 0、`go test ./...` 通过（`desktop` ok 5.688s、`desktop/shell` ok）、`[5/5]` 全绿。
- **无缓存 Go 全量**：`..\scripts\go.ps1 test ./... -count=1 -v` exit 0：`desktop` ok 2.250s、`desktop/shell` ok 0.074s；全部 PASS，含 3 个真实 `gamelink-server` 0.2.6 子进程集成测试：`TestDesktopIntegrationV2FullFlow` 1.41s、`TestDesktopIntegrationV2CloseReleaseAndRestart` 0.26s、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline` 0.23s，以及扩展/helper fake、托盘/关闭偏好等全部单测；`tray_app_test.go` 关于版本断言 `0.2.6`，`ext_manager_test.go` 以当前 `ClientVersion=0.2.6` 验证其满足清单最低 `0.2.5`。
- **CI 等价（GOTMPDIR 清空）**：本机 DSH 沙箱下 Go 子进程直接写真实系统 `%TEMP%` 被拒（`go: creating work dir ... Access is denied`），因此保持 `GOTMPDIR` **确实未设置**，仅把 `TEMP`/`TMP` 指向工作区内绝对临时目录以等价模拟 Actions 可写临时目录。`go test -count=1 -v ./...` exit 0：`desktop` ok 2.269s、`desktop/shell` ok 0.066s；3 个真实集成测试 1.44s / 0.22s / 0.25s 全部 PASS。修复前在同一环境复现过 `fork/exec gamelink-desktop-it-server-1092800332\gamelink-server.exe: The system cannot find the file specified.` 三连失败及仓库根残留同名产物目录（含 12,636,160 字节 `gamelink-server.exe`，已核对清理）；修复后递归扫描仓库（含 ignored）与临时目录，`gamelink-desktop-it-server-*` 残留均为 0。
- **重建单 exe**：`desktop/scripts/build.ps1 -SkipInstall` exit 0（Wails CLI v2.17.4，Wails 编译 2.925s）；产物见 §1，`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 的 SHA-256、字节数、mtime 一致；PE 版本、内嵌前端资源名与版本标记见 §1 的独立扫描结果。
- 本次桌面任务的源码与交付物仅改 `desktop/` 与 `dist/GameLink.exe`（另在忽略目录生成构建日志/扫描脚本/前端 `dist` 中间产物）；未修改 `server/`、`client/`、`cmd/`、`pkg/`、`extensions/`、根 `docs/`、根 `tests/`、`go.mod/go.sum`、依赖版本或协议常量，仅消费其他任务已落地的 client 2.0.6 / server 0.2.6。

## 3. 后端结构（desktop 独立 module）

| 文件 | 职责 |
|---|---|
| `backend.go` | Backend 接口与 DTO；v0.2.5 新增 `Network.VLAN`、`Bootstrap.Extensions`（v0.2.6 沿用）；`appVersion=0.2.6` |
| `ext_types.go` | 扩展中心（`ExtensionsCenter` 对应前端 `ExtensionCenter`）、helper 状态、扩展日志、VLAN 房间/租约/状态 DTO 与输入类型（v0.2.5 引入，v0.2.6 不变） |
| `ext_manager.go` | 官方清单位验签拉取、官方资产下载（进度/取消/超时）、包校验、安全解压、原子安装/更新/回滚/卸载文件部分、状态持久化、扩展日志（v0.2.5 引入，v0.2.6 沿用） |
| `ext_manager_test.go`、`ext_testutil_test.go` | 合成 Ed25519 密钥/签名清单/测试 zip、伪 HTTP 传输、fake helper 运行时 + 内存管道 fake helper 服务端（复用共享 IPC 编解码）；测试客户端版本 0.2.6，合成清单最低版本保持官方值 0.2.5 |
| `vlan_ipc.go` | 命名管道 IPC 客户端（HELLO/HELLO_ACK、请求 ID 匹配、事件、数据帧非阻塞队列、断开通知） |
| `vlan_runtime_windows.go` / `vlan_runtime_other.go` | Windows：注册表登记读取、当前用户 SID、`ShellExecuteExW` UAC runas 等待退出码、overlapped 命名管道；非 Windows 仅编译 stub |
| `vlan_orchestrator.go` | 用户显式启用/停用/卸载、按客户端 VLAN 状态对齐 helper、自动重连、数据帧双向转发、退出清理 |
| `live_extensions.go`、`app_extensions.go` | LiveBackend 绑定实现与 Wails `App` 导出方法（不持 `App.mu` 做长耗时扩展操作，不阻塞轮询/网络操作） |
| `tray_app_test.go` 等 | 既有测试版本断言升至 `0.2.6`（fake 后端无需实现可选扩展接口） |

### 3.1 官方扩展管理（`ext_manager.go`）

- **清单来源固定**：`GET https://raw.githubusercontent.com/PaperOfDove/GameLink/main/extensions/manifest.json`，每次刷新/安装/更新/下载均在线获取；
  默认 HTTP 客户端超时 90s、最多 5 次重定向、仅允许 `https` 的 `raw.githubusercontent.com` / `github.com` /
  `objects.githubusercontent.com` / `release-assets.githubusercontent.com`，并禁止清单与资产用途交叉跳转；响应 URL 再次校验。
  失败清除上次清单结果（不可展示可安装状态），无离线/镜像/第三方源/缓存回退。
- **验签**：只用 `pkg/extmanifest.VerifyOfficial`（内嵌生产公钥 `OfficialPublicKeyHex=5badfdb4c5…1931ddaa`）；
  校验信封 schema/algorithm/signature、Ed25519 签名、规范 payload、字段与大小上限。选取 `id=virtual-lan` 条目。
- **安装（用户点击）**：在线重新验签清单 → 平台 `windows` → 客户端版本（当前 `0.2.6`）`≥ min_client_version`（官方清单 `0.2.5`）→ 下载唯一官方 `download_url`
  （`entry.DownloadURL`，HTTPS，`io.LimitReader(entry.Size+1)` 防超限）→ `extmanifest.VerifyVLANPackage`
  （大小、SHA-256、zip 仅根级白名单普通文件、无目录/链接/加密/重名/路径穿越、`extension.json` 与已签名条目一致）→
  再次按白名单安全解压到 `%APPDATA%\GameLink\extensions\virtual-lan\.staging-*`（逐文件再校验名称、大小、CRC/实际读取字节数）→
  旧目标目录先备份、`os.Rename` 原子切换到 `…\virtual-lan\<version>`。成功后才写入状态并清理 `.staging-*`/`.backup-*`；
  任一步失败不切换版本、清理临时目录、保留旧版本与状态并记录错误日志。
- **更新（用户点击）**：仅当 `installedVersion < 清单 version` 且未启用/未占用（无 IPC 连接、helper 未启用）；先下载校验并切换新用户目录；
  若系统服务已安装则读取当前用户 SID，经 UAC 运行新版本 helper `install --user-sid <SID>` 更新服务；失败回滚用户目录并尝试用旧 helper `install` 恢复旧服务，
  错误包含原版本号；成功后清理旧版本目录与备份。不降级（清单更低或相同均拒绝）、不自动后台更新。
- **状态持久化**：`%APPDATA%\GameLink\extensions-state.json`（`version/enabled/installedVersion/installedAt/helperSha256/packageSha256`，原子写）；
  启动加载时校验已安装目录必需文件与 helper SHA-256（防缺失/篡改，异常则视为未安装并停用）。
- **卸载（明确不可逆确认）**：先 IPC `disable` 并关闭会话 → 若系统服务已安装，以受管 helper 路径经 UAC `uninstall` → 成功后删除
  `…\extensions\virtual-lan\` 与安装状态。任何一步失败都会报告未完成项并保留本机文件/安装状态供重试，不谎报卸载；不删除受管目录外文件。
- **日志**：`extension-center.logs` 保留扩展管理与 helper 事件的原始消息（最多 300 条，不截断、不改写），扩展页原样展示；不记录载荷/密钥。

### 3.2 `GameLinkVlanHelper` 交互与数据面（`vlan_orchestrator.go` / `vlan_ipc.go`）

- **期望状态**：仅当用户启用偏好为真且存在活动租约（`client.VLANStatus.Active && MyLease != nil && MyRoom != nil && Supported && Connected && Synced`）时，
  用服务端权威快照构造 `protocol.IPCLeaseConfig{NetworkID, RoomID, IP, PrefixLen, Subnet, MTU(能力通告)}` 并下发 `enable`/`update_lease`。
  同房间仅 IP/租约变化 → `update_lease`；网络或房间变化或首次启用 → `enable`；无活动租约/离开/断线/被降级为访客/房间删除 → `disable`。
- **启用（用户点击）**：校验已安装用户 helper 存在且摘要与记录一致、Windows 运行时可用；若所有已连接网络均明确不支持 VLAN → 直接报
  “当前中继服务器不支持虚拟局域网，请先升级服务端。”并拒绝启用；服务未安装或版本不一致 → UAC 调起 `helper install --user-sid <SID>`；
  成功后持久化启用偏好、连接命名管道（HELLO 5s 超时、首帧必须 HELLO_ACK）、按需 `enable`；失败恢复停用偏好并断开，保留已验证文件/服务。
- **停用（用户点击）**：仅 IPC `disable` 并关闭当前会话（helper 在管道断开时也会清理适配器 IPv4/规则/转发），**保留服务与用户文件，不发 UAC**。
- **自动恢复**：已持久化启用且服务版本匹配时，在客户端事件（重连/租约恢复/角色变化/事件）触发下自动连接并 `enable`/`update_lease`；
  服务未安装或版本不匹配时只报告错误提示，**不额外触发 UAC**（需用户到扩展页点击启用/重试）。helper 重启/管道意外断开时自动重连并重新下发 `enable`。
  v0.2.6 的客户端核心 2.0.6 保证 `VLANStatus.Active=true` 时 relay 数据面已在同一临界区就绪，桌面编排无需额外等待或重试。
- **退出**：`LiveBackend.Close` 先 `markClosed`，再由 `Shutdown` 发送 `disable`（8s 超时）并关闭 IPC，最后 `Manager.Close()`；不卸载服务、不删除文件。
- **数据面**：
  - 客户端核心 `SetVLANPacketHandler` 回调 → `HandleInboundPacket` → 校验当前启用会话/网络/房间 → `helperIPC.SendData`（有界 64 队列，满则丢新，不阻塞回调）→ 命名管道 `IPCFrameData` → helper 再次强制目的/来源规则后写入 Wintun。
  - helper `IPCFrameData` → 客户端核心回调 → `SendVLANPacket(networkID, fullIPv4Packet)`（客户端核心校验租约代次/源/长度并分片为 QUIC DATAGRAM kind=2）。
  - 数据帧不额外分片/重组（IPC 两侧只交换完整 IPv4 包）；所有语义违规由 helper/客户端核心丢弃计数，不在桌面层改写载荷。
- **helper 事件**：`state` 更新服务/适配器/规则/包计数与状态（休眠恢复后的 enabled 状态会再次触发对齐）；`log` 原样进入扩展日志；`error` 记录 `CODE: message` 原始错误并展示；`IPCResponse.ok=false` 的 `IPCError` 以 `CODE: message` 保留并显示在扩展页/日志。
- **Windows 真实运行时**（`vlan_runtime_windows.go`）：读取 `HKLM\SOFTWARE\GameLink\VlanHelper` 的 `InstalledVersion`/`InstallDir`；
  `windows.OpenCurrentProcessToken().GetTokenUser()` 获取当前用户 SID；`ShellExecuteExW(runas, SEE_MASK_NOCLOSEPROCESS)` 等待提权 helper 退出码，
  用户取消（ERROR_CANCELLED）映射为明确错误；命名管道以 `FILE_FLAG_OVERLAPPED` + 事件等待读写，`Close` 通过 `CancelIoEx` 取消阻塞 I/O。
  **真实 UAC 弹窗、SCM 服务、Wintun 驱动、防火墙生效仍未在本任务自动化中实跑（NOT RUN）**；本任务以 fake runtime + 内存命名管道 fake helper 验证编排与协议往返。

### 3.3 虚拟局域网房间/租约（`LiveBackend` + Wails `App`）

- 直接复用 `client.Manager` v2.0.6 API：`RefreshVLAN`、`CreateVLANRoom`、`UpdateVLANRoom`、`DeleteVLANRoom`、`JoinVLAN`、
  `RequestVLANLease`、`LeaveVLAN`；成功返回最新 `Network` DTO（含 `vlan` 快照）；错误经 `localizeClientError` 保留客户端/服务端中文原文并写网络运行日志。
- `Bootstrap.Networks[].vlan` 来自 `client.NetworkStatus.VLAN`：能力、同步、活动租约、房间、租约、`canManageRooms`/`canJoin` 均由客户端核心按服务端快照计算；
  桌面 UI 的按钮可见性只是体验，**权限/隔离/限速/转发仍由客户端核心预检与服务端强制**。
- 每次 VLAN 动作/客户端事件后触发编排器对齐；`EventVLAN`/断线/角色变更/踢出等最终以全量 `VLANStatus` 呈现。未改任何协议/权限/存储代码。
- v0.2.6 的 LN-R025-02 错误码还原与 LN-R025-03 数据面就绪加固均位于客户端核心 2.0.6，桌面 DTO/编排代码未改；桌面仅通过重新编译携带修复。

### 3.4 Wails 绑定与前端桥接

`App` 新增导出方法（`window.go.main.App.*`，前端 `src/api/wails/bridge.ts` 与 `src/api/types.ts` 同步）：

- 扩展：`GetExtensionCenter`、`RefreshExtensions`、`InstallExtension`、`UpdateExtension`、`EnableExtension`、`DisableExtension`、
  `UninstallExtension`、`CancelExtensionOperation`、`ClearExtensionLogs`。
- 虚拟局域网：`RefreshVLAN`、`CreateVLANRoom`、`UpdateVLANRoom`、`DeleteVLANRoom`、`JoinVLAN`、`RequestVLANLease`、`LeaveVLAN`（输入为 camelCase 结构）。
- 扩展/helper 状态变化通过现有 `gamelink:event` 的 `state-changed` 事件携带最新 `Bootstrap`（含 `extensions`）推送；下载进度事件按时间/大小节流刷新。
  长耗时扩展操作不持有 `App.mu`，`GetBootstrap` 1.5s 轮询仍可更新进度/状态。

## 4. 前端界面（`desktop/frontend/src`）

- `components/Sidebar.tsx`：新增「扩展」入口（`Puzzle` 图标；存在可更新版本时显示“更新”徽标）；底部版本号读取 `boot.about.version`（v0.2.6 显示 `v0.2.6`）。
- `pages/AboutPage.tsx`：关于页版本徽标与诊断信息读取 `about.version`，真实模式由 Go `appVersion=0.2.6` 注入、浏览器预览由 Mock `browserAbout().version='0.2.6'` 注入。
- `pages/ExtensionsPage.tsx`：
  - **扩展卡片**：名称/简介（以已签名清单为准）、版本、大小、客户端/最低版本信息；状态徽标（未安装/可安装/已安装/可更新/已启用/已运行/已停用/需要升级服务端等）；
    打开页面自动在线刷新清单一次，右上角“刷新清单”可手动重试；清单错误原样展示。卡片显示当前客户端 `v0.2.6` 与清单最低要求 `≥ v0.2.5 / v0.2.5`。
  - 按钮：安装（仅清单合法且平台/客户端版本满足）、更新（仅允许停用时）、启用（旧服务端/不支持的服务器上禁用并提示）、停用、卸载（二次确认，明确不可撤销与移除范围）；
    操作期间展示阶段消息、下载进度条（字节/百分比）与取消按钮（下载/校验/安装阶段）；错误原样显示并记录扩展日志。
  - 服务与虚拟网卡状态：系统服务/版本、helper 连接、适配器 `GameLink VLAN · IP/前缀`、子网/MTU、防火墙规则数、收/发/丢弃计数、helper 最近错误（原样）。
  - 扩展日志：原样展示客户端扩展管理与 helper 日志（时间/级别/来源/原始消息），支持清空。
  - **虚拟局域网房间**：网络选择（全部网络 + 角色 + 在线状态 + 能力限额）；不支持 VLAN 时显示“需要升级服务端”并展示原 `unsupportedReason`；离线提示；
    本机租约卡（IP/房间/自动或静态/是否可收发/扩展未启用或未运行提示）；房间列表（名称、子网、自动池、静态范围、当前房间标记、成员租约表 IP/成员/分配方式/本机标记）；
    房主/管理员：新建/编辑/删除房间（删除二次确认，说明释放全部租约且不可撤销）；房主/管理员/玩家：自动或静态加入房间、变更自己的租约（自动/静态 IP）、离开房间；
    全局单房间提示；“访客不能加入房间或更改租约”只读提示且不渲染管理/加入/租约编辑入口。
  - 旧服务端/VLAN 不支持提示仍写“请将服务端升级到 v0.2.5 或更高版本”（VLAN 自 server 0.2.5 引入的兼容下限，v0.2.6 不抬高门槛）。
- `features/extensions/VLANRoomModal.tsx` + `lib/vlan.ts`：房间名称/子网 CIDR（RFC1918、规范网络地址、/16–/29）/自动池/可选静态范围（同时填写或留空、不得重叠）本地预检，
  与服务端/客户端规则一致；后端错误原样显示在表单错误区。
- `api/types.ts`、`api/wails/bridge.ts`、`api/mock/{bridge.ts,seed.ts}`：契约/桥接/Mock 完整同步。Mock 种子为四个角色网络预置示例房间与租约
  （房主网络 2 个房间；管理员/玩家网络含自己的租约；访客只读）；Mock 模拟清单刷新、安装/更新/启用/停用/卸载、日志、房间 CRUD、加入/静态变更/离开；不触网、不提权。
  Mock 当前版本字面量（About、启动日志、扩展中心 `clientVersion`、GLI1 错误）为 `0.2.6`；清单最低版本仍为官方值 `0.2.5`。
- 静态文案风格沿用 `ui-copy-v025` 精简结果（日志/错误原文不改写）。
- 既有网络/邀请/隧道/设置/日志/关于页行为保持不变；版本字面量与 Mock 调试错误升至 `0.2.6`，新增关于页/侧边栏/扩展卡片版本回归断言。

## 5. 版本元数据变更（v0.2.5 → v0.2.6）

- 元数据：`desktop/backend.go`（`appVersion="0.2.6"`）、`desktop/wails.json`（`productVersion="0.2.6"`）、`desktop/build/windows/info.json`（固定 `0.2.6.0`、`0804`/`0409` 的 `FileVersion`/`ProductVersion="0.2.6"`）、`desktop/frontend/package.json` 与 `desktop/frontend/package-lock.json`（顶层/根包 `0.2.6`）。
- 前端版本字面量/测试：`frontend/src/api/mock/bridge.ts`（Mock About `version`、扩展中心 `clientVersion`、旧版 GLI1 错误提示升 `0.2.6`；同时修正旧版 GLI1 `throw` 行缩进）、`frontend/src/api/mock/seed.ts`（启动日志 `Game Link v0.2.6 已启动`）、`frontend/src/features/networks/ImportInviteModal.tsx`（旧版 GLI1 提示 `v0.2.6`）、`frontend/src/api/mock/bridge.test.ts`（`boot.about.version='0.2.6'`、启动日志、当前 `clientVersion='0.2.6'` 与清单最低 `0.2.5`）、`frontend/src/test/app.test.tsx`（GLI1 错误 `v0.2.6`、新增关于页/侧边栏 `v0.2.6` 用例）、`frontend/src/test/extensions.test.tsx`（标题与扩展卡片当前客户端 `v0.2.6` 断言；升级提示兼容下限 `v0.2.5` 保持不变）。
- 文档注释：`desktop/frontend/src/api/types.ts` 顶部契约版本、`desktop/frontend/src/styles/v2.css` 沿用版本列表、`desktop/frontend/src/styles/extensions.css` 标注“v0.2.5 引入、v0.2.6 沿用”；`desktop/live_backend.go`、`desktop/invite_sync_ln002_test.go` 更新客户端核心/测试服务端版本说明。
- Go 测试：`desktop/tray_app_test.go` 关于版本断言 `0.2.6`；`desktop/ext_manager_test.go` 5 处 `ExtManagerOptions.ClientVersion` 升 `0.2.6`（验证当前客户端满足官方清单最低 `0.2.5`，断言 `MinClientVersion=="0.2.5"` 保持不变）；`desktop/ext_testutil_test.go` 合成官方清单 `min_client_version/min_server_version="0.2.5"`（与已签 `extensions/manifest.json` 一致，不改）；`desktop/integration_v2_test.go` 路径修复见上，真实集成测试自构建工作区 server 0.2.6。
- **有意保留的 `0.2.5`（兼容性下限/历史标识，非当前版本）**：`extensions/manifest.json` 的 `min_client_version/min_server_version=0.2.5` 及对应 Mock `MOCK_EXTENSION_INFO`、Mock `VLAN_ERR.unsupported` 与 client 核心对应错误原文（`client/client.go`，非桌面任务可改）、`ExtensionsPage.tsx` 两处升级服务端提示（`v0.2.5 或更高版本`）、`ext_types.go`/`ext_manager.go`/`backend.go`/`seed.ts`/`bridge.ts`/`types.ts` 中标注 v0.2.5 引入的代码注释。`LiveBackend` 通过本地 `replace ../` 编入工作区 `client` 2.0.6；`go.mod`/`go.sum` 未改。

## 6. 验证边界与未实跑（如实披露）

**已在本次 Windows 工作树实际执行并通过**：前端 `tsc --noEmit`、vitest（8 文件 73 用例，含新增关于页/侧边栏 `v0.2.6`、Mock 启动日志/扩展中心 `clientVersion`、扩展卡片当前客户端与最低版本断言，以及扩展页安装/启用/停用/卸载确认/日志、房间 CRUD/校验/加入/静态变更/离开、角色 UI、旧服务端升级提示、原始错误/日志展示）、vite 生产构建；Go `gofmt`/`go vet`/`go test ./... -count=1 -v`（含扩展/helper fake 测试与 3 个真实 `gamelink-server` 0.2.6 子进程集成测试），`desktop/scripts/check.ps1` 全绿，GOTMPDIR 清空 CI 等价环境复跑全绿且无 `gamelink-desktop-it-server-*` 残留；Wails 单 exe 重建与哈希/PE/内嵌资源标记核对。**未启动真实 exe**。

**NOT RUN（须在真实环境/发布阶段验证，不得据本文件宣称通过）**：

1. **真实 GitHub Actions/外部 Windows runner**：本任务只在当前 Windows 工作树以隔离 Go 工具链和 GOTMPDIR 清空方式等价验证；未亲自触发远端 GitHub Actions job，也未在外部独立 Windows runner 复测（由 captain/QA 核验 CI 与 Release）。
2. **真实 GitHub 在线清单/下载**：本任务测试使用合成的 Ed25519 测试密钥/合成清单/合成 zip 经可注入校验器验证安装/更新/回滚路径；生产 `VerifyOfficial` 与已签 `extensions/manifest.json` 验证由 `pkg/extmanifest` 测试/发布任务覆盖，但桌面端未实际请求 `raw.githubusercontent.com` 或从 GitHub Releases 下载 zip；未在真实网络验证官方资产当前可下载性、速率或证书链。
3. **真实 UAC 提权 / SCM 服务**：`install --user-sid` / `uninstall` 的实际 UAC 弹窗、用户取消交互、受保护目录写入、服务创建/启动/停止/升级/卸载未实跑；`vlan_runtime_windows.go` 仅编译通过并编码实现，无真实管理员会话自动化。
4. **真实 Wintun / helper 服务 / 防火墙 / 休眠恢复 / 双机联机**：虚拟适配器 `GameLink VLAN`、`wintun.dll` 加载、IPv4/MTU/跃点/禁用 IPv6、Private 网络位置与防火墙规则生效、mDNS/SSDP/广播/组播双机发现、休眠后适配器恢复、真实命名管道 DACL 跨用户隔离均未在本任务运行；真实 Wintun/UAC/WebView2/托盘人工仍未验证；分别属于 `extensions/virtual-lan` 的人工 NOT RUN 清单 `extensions/virtual-lan/docs/MANUAL_VERIFICATION.md` 与独立 QA/复测范围。
5. **真实 WebView2 渲染/人工交互**：未启动 `dist\GameLink.exe`，关于页/扩展页/布局/滚动/按钮/UAC 对话框仅经 jsdom + Mock 自动化测试、类型检查与生产构建验证，未做真实窗口目视检查；未绕过 SmartScreen，exe 未签名（`NotSigned`）；真实托盘交互未人工验证。
6. **真实官方扩展启用/安装/更新端到端**：本机自动化以 fake helper 运行时 + 内存管道 fake helper 服务端验证 IPC `HELLO/HELLO_ACK`、`enable/update_lease/disable`、事件/日志、数据帧双向转发、重连与退出清理；未让真实 `gamelink-vlan-helper.exe` 服务与真实桌面后端一起运行。
7. **真实客户端核心 VLAN 双机/真实驱动端到端**：桌面 VLAN 动作直接复用 `client.Manager` 2.0.6 API，`client` 包自身的真实服务端集成/旧服务端/`-race` 证据由客户端任务交付（LN-R025-03 为 WSL2 Linux `-race` 高负载复测）；桌面既有真实服务端集成测试覆盖网络/邀请/隧道/托盘等既有路径，扩展/helper 路径仅用 fake helper 运行时与内存管道验证，真实 Wintun 承载的 VLAN 联机未在本桌面任务人工实跑；桌面也未重复运行根模块 `client`/`server`/`tests/` 全套。
8. **Linux/macOS 桌面构建**：`vlan_runtime_other.go` 仅提供非 Windows 拒绝 stub；本任务只在 Windows amd64 构建/测试。

## 7. 目录摘要（v0.2.6 变更/主要文件）

```text
desktop/
  backend.go / live_backend.go                  DTO + v0.2.5 VLAN/Extensions 接线（appVersion 0.2.6；编入 client 2.0.6）
  integration_v2_test.go                        buildServerBinary 绝对路径/绝对 -o/绝对清理（GOTMPDIR 为空走 os.TempDir）
  invite_sync_ln002_test.go                     复用 startITServer/buildServerBinary，注释升 server/client 0.2.6
  ext_types.go  ext_manager.go  ext_manager_test.go  ext_testutil_test.go   v0.2.5 扩展中心/helper；测试客户端版本 0.2.6、清单最低 0.2.5
  vlan_ipc.go  vlan_orchestrator.go  vlan_runtime_windows.go  vlan_runtime_other.go     v0.2.5 虚拟局域网编排
  live_extensions.go  app_extensions.go
  tray_app_test.go                              About 版本断言 0.2.6
  wails.json                                    productVersion 0.2.6
  build/windows/info.json                       fixed 0.2.6.0 / 0804・0409 FileVersion・ProductVersion 0.2.6
  frontend/package.json / package-lock.json     0.2.6
  frontend/src/api/types.ts                     契约版本 v0.2.6（v0.2.5 新增 VLAN/ExtensionCenter 类型）
  frontend/src/api/wails/bridge.ts              新绑定映射（未改）
  frontend/src/api/mock/bridge.ts / seed.ts     版本 0.2.6 + 扩展中心与虚拟局域网 Mock；清单最低版本 0.2.5
  frontend/src/features/networks/ImportInviteModal.tsx   GLI1 提示 v0.2.6
  frontend/src/pages/AboutPage.tsx / components/Sidebar.tsx   关于页/侧栏读取 about.version（显示 v0.2.6）
  frontend/src/pages/ExtensionsPage.tsx         扩展页；升级服务端提示保留兼容下限 v0.2.5
  frontend/src/lib/vlan.ts                      房间表单本地预检与 IPv4/CIDR 工具
  frontend/src/features/extensions/VLANRoomModal.tsx
  frontend/src/styles/extensions.css / index.css / v2.css
  frontend/src/test/app.test.tsx                version/GLI1 断言升 0.2.6 + 关于页/侧栏版本用例
  frontend/src/test/extensions.test.tsx         当前客户端 v0.2.6 断言；升级提示 v0.2.5 兼容下限
  frontend/src/api/mock/bridge.test.ts          About/启动日志/扩展中心 clientVersion 0.2.6、清单最低 0.2.5
  README.md                                     本文件（v0.2.6 产物/证据/边界）
dist/GameLink.exe                               v0.2.6 未签名单 exe（16,536,576 字节，SHA-256 见 §1；与 desktop/build/bin 同一文件）
```

相关契约文档（根 `docs/`，由对应任务维护）：[`docs/extensions.md`](../docs/extensions.md)（扩展清单/包/安装行为）、
[`docs/virtual-lan.md`](../docs/virtual-lan.md)（VLAN 协议/权限/数据面/helper IPC）、[`docs/client-v2-api.md`](../docs/client-v2-api.md)（客户端核心 API 与 §21 v0.2.6 说明）。
