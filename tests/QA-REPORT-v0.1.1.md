# Game Link（鸽链）安全审查与端到端验证报告

- 任务：`t6 [qa-verification]`（Timeline `tree-450b6df078e8bf34`）
- 执行：`qa`（安全与验证工程师）；attempt `b2f03434-5eec-4cfe-9afe-502ae00a843c`
- 时间：2026-12-23（Asia/Shanghai）
- 环境：Windows 11（`Microsoft Windows NT 10.0.22631.0`）· PowerShell 7.7.1 · `go1.27.5 windows/amd64`（`scripts/go.ps1` 包装）· 本机**没有** Docker / Podman / WSL 发行版 / systemd
- 被测对象：根模块 `github.com/game-link/game-link`（`server/`、`client/`、`cmd/`、`pkg/`、`deploy/`、`docs/`、`README.md`、`desktop/` 仅做静态/卫生扫描）以及队友提交时的工作区（t1–t5、t10、t11 的改动均已在工作区）

## 1. 结论

**总结论：PASS（通过）** —— 验收项 (1)～(10) 全部通过；独立审查发现 **2 个客户端核心缺陷（F1、F2）**，均已由 `t11（client-qa-fixes）` 修复，并由转为常规回归的 QA 测试复验通过；没有遗留阻断性缺陷。

| # | 验收项 | 结论 | 对应测试（`tests/`） |
|---|--------|------|----------------------|
| 1 | 未授权/弱建房密钥不能建房 | **PASS** | `TestQA01_HostAuthRejectsUnauthorizedAndWeakKeys`、`TestQA01_InitAndServerConfigDoNotStoreOrAcceptWeakHostKeys`、`TestQA01_ClientRefusesWrongOrWeakHostKey`、`TestFindingF1_HostConnectAfterFixingKeySucceeds` |
| 2 | 错误/过期/已更换邀请码拒绝；踢人后旧成员失效并提示更换 | **PASS** | `TestQA02_WrongExpiredRotatedInvitesRejected`、`TestQA02_KickTombstoneAndInviteRotation`、`TestQA02_ClientInviteKickLifecycle` |
| 3 | 成员不能声明服务、不能访问其他网络 | **PASS** | `TestQA03_MemberCannotAdministerOrCrossRooms`（含 5 个子场景）、`TestQA03_ClientMemberCannotAdminister` |
| 4 | 客户端只监听 127/8；房主只连 127.0.0.1 声明端口，无任意目标转发 | **PASS** | `TestQA04_MemberListensOnlyOnScopedLoopback`、`TestQA04_TamperedLoopbackProfileRejected`、`TestQA04_HostDialsOnlyDeclaredLoopbackPort`（恶意中继替身 `rogueRelay`） |
| 5 | TCP 与 UDP 各至少一种真实转发 | **PASS** | `TestQA05_RealTCPAndUDPForwarding`（真实 TCP 128 KiB+半关闭；UDP 小包/5000B 分片/零长/65500B） |
| 6 | 同一电脑两个网络使用相同端口的并行隔离 | **PASS** | `TestQA06_SameMachineTwoNetworksSamePortIsolated`（TCP/UDP 各 25 轮并发 + 计数核对） |
| 7 | 多成员并发、房主离线/重连、服务器重启后房主恢复 | **PASS** | `TestQA07_MultiMemberConcurrentRelay`（6 成员并发）、`TestQA07_HostOfflineReconnectAppRestartAndServerRestart`、`TestFindingF2_*`/`F2b_*` |
| 8 | 限流、连接/帧上限与恶意输入不崩溃 | **PASS** | `TestQA08_*`（8 个测试函数，含 20+ 子场景） |
| 9 | 仓库不含真实服务器地址、密钥、日志、本机绝对路径或用户名 | **PASS** | `TestQA09_RepositoryHygieneAndSecretScan`（198+ 候选文件）、`TestQA09_RuntimeArtifactsContainNoKeys` |
| 10 | Dockerfile/compose 语法审查（无 Docker 时明确标注未实跑） | **PASS（仅静态审查，未实跑）** | `TestQA10_DeployManifestsStaticReview`（Dockerfile 逻辑指令/JSON 数组校验、PyYAML 解析 compose、systemd unit 解析、example 配置校验） |

另：`tests/` 中所有测试只使用公开 API（`server.New`、`client.NewManager`、`pkg/*`、`transport`），不引用实现内部符号，**未修改任何实现代码**；新增文件全部位于 `tests/` 下（截至本报告完成时尚未提交 git，等待 captain 统一提交）。

## 2. 实际执行的命令与结果

| 命令 | 结果 |
|------|------|
| `pwsh -NoProfile -File scripts/check.ps1`（最终一次，见 §6 复跑记录） | **exit 0**：`[ok] gofmt` / `[ok] go vet` / `client`、`cmd/gamelink-client`、`cmd/gamelink-server`、`pkg/config`、`pkg/invite`、`pkg/protocol`、`pkg/transport`、`pkg/zbase32`、`server`、`tests` 全部 `ok` / `[ok] go build` |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=1 -v` | **exit 0**，`ok github.com/game-link/game-link/tests`（约 23.5 s；28 个顶层测试函数全部 PASS） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` | **exit 0**（43.7 s，约 21.8 s/轮；随机顺序两轮全部 PASS） |
| `pwsh -NoProfile -File scripts/go.ps1 vet ./tests/...` | **exit 0** |
| `pwsh -NoProfile -File scripts/go.ps1 test -tags qa_findings ./tests/ -run TestFinding -count=1 -v`（修复前复现 / 修复后验证；现该 tag 已移除，测试成为常规回归） | 修复前：F1 FAIL（`ConnectNetwork err=UNAUTHORIZED`）、F2 FAIL（成员停在 `StateError+NeedsInvite`）；修复后：**3/3 PASS**（F1、F2、F2b） |
| `pwsh -NoProfile -File desktop/scripts/check.ps1` | 未由 qa 重跑；t5/docs-dev 报告 exit 0（typecheck + vitest 50 项 + vite build + Go 测试）。qa 仅静态核对真实模式无演示横幅/重置入口（`SettingsPage.tsx`、`NetworksPage.tsx` 的 `boot.mode === 'mock'` 门控；`desktop/live_backend.go` 的 `ResetDemoData` 直接返回错误） |
| Docker 实跑 | **未执行**：`Get-Command docker,podman` 无结果；`docker --version` 报“无法识别”。因此镜像构建/容器启动/healthcheck/systemd 运行均**未实跑**，QA10 仅做静态语法与结构审查 + PyYAML 6.0.3 解析 |

## 3. 验收项逐项证据

### (1) 未授权/弱建房密钥不能建房
- 原始协议层（真实服务端 `server.New` + QUIC/TLS 固定指纹）：零签名、随机错误建房密钥、仅 1 bit 置位的低熵弱密钥、成员设备密钥冒充房主，全部返回 `UNAUTHORIZED` 并以 `ConnErrAuthFailed (0x1002)` 关闭；未认证 `ROOM_OPEN` 返回 `NOT_AUTHENTICATED` 且不产生任何房间状态（随后合法房主打开同一 `network_id` 仍为 `revision=1`、名称未被污染）。
- 重放：连接 A 的合法签名在连接 B（不同 nonce）上被拒绝；同一签名在原本绑定的连接 A 上仍有效（证明 nonce 绑定正确而非签名损坏）；`HOST_AUTH` 先于 `HELLO`、重复 `HELLO` 均以 `ConnErrProtocolError (0x1001)` 关闭。
- `init`：`server.Init` 生成的建房密钥仅在返回值/stdout；配置文件不含 `glhost_` 明文，只含 64 位 hex 派生公钥；两次 init 的密钥不同；全零原始材料被 `protocol.ParseHostKey` 以 `ErrInvalidHostKey` 拒绝；配置 `host_public_key` 为零值时 `server.New` 拒绝启动。
- 客户端：空串/非 `glhost_` 前缀/过短/全零/超长等均被 `AddHostServer` 本地拒绝（`INVALID_HOST_KEY`），不写档案；格式合法但错误的密钥可完成 TOFU 与建网，但 `ConnectNetwork` 返回终态 `UNAUTHORIZED`，错误信息不含任何密钥材料；服务端未被写入任何房间（原始房主查询同一 `network_id` 为全新 `revision=1`）。

### (2) 错误/过期/已更换邀请码拒绝；踢人后旧成员失效并提示更换
- 服务端：错误邀请密钥 → `INVITE_INVALID`+关闭；错误 `network_id` → `ROOM_NOT_FOUND`；更换邀请码后旧码对新建连接立即 `INVITE_INVALID`，新码可加入，既有在线成员仍可 `ROOM_GET`；假时钟推进过期后新加入 → `INVITE_EXPIRED`，已加入成员 `MEMBER_RESUME` 仍成功；房主登记已过期/负数有效期 → `INVITE_EXPIRY_INVALID` / 负值 `BAD_REQUEST`；成员视角的认证响应、`EVENT_ROOM_STATE` 事件与 `ROOM_GET` 均不含 `invite`/`key_hash` 字段（房主视角才可见）。
- 踢人（原始协议）：被踢连接收到 `EVENT_KICKED`（网络 ID 匹配）后以 `ConnErrKicked (0x1004)` 关闭；旧成员 ID `MEMBER_RESUME` → `DEVICE_REVOKED`；同一设备公钥凭当前仍有效的邀请码 `MEMBER_JOIN` → `DEVICE_REVOKED`；全新设备仍可用当前邀请码加入（踢人不吊销邀请码，协议设计）；踢人后更换邀请码清空墓碑：旧码 `INVITE_INVALID`，被踢设备用新码成功重新加入且获得新 `member_id`，既有成员 B 不受换码影响。
- 客户端全链路（真实 server + 真实 host/member Manager，两个成员 Manager 用独立回环地址模拟不同设备）：校验和篡改（`INVITE_CHECKSUM`）、版本错误（`INVITE_VERSION_UNSUPPORTED`）、格式错误（`INVITE_MALFORMED`）、校验和合法但邀请密钥错误（服务端 `INVITE_INVALID`，提示“新的邀请码”）、校验和合法但 `network_id` 伪造（不可加入且不残留档案）、校验和合法但证书指纹被换（TLS 阶段 `FINGERPRINT_MISMATCH`，未加入、服务端成员数不变）、旧码在轮换后导入（`INVITE_INVALID`，提示“已被房主更换/新的邀请码”）、1 秒有效期邀请码过期后导入（`INVITE_EXPIRED`，提示“已过期/新的邀请码”）；失败导入不残留本地网络档案、错误文案不回显邀请码载荷。
- 踢人（客户端）：`KickMember` 返回的 `Notice` 含“更换邀请码”；成员状态进入 `StateError + Removed=true + ErrorCode=KICKED`，文案含“移出/重新导入/新的邀请码”，回环监听关闭（拨号被拒）；被踢设备用当前有效邀请码重新导入 → 终态 `DEVICE_REVOKED`、提示“更换邀请码/重新导入”，保持 `Removed` 且不误置 `NeedsInvite`；房主换码（长期）后：旧码对新设备 `INVITE_INVALID`，被踢设备用新码重新加入成功（新 `member_id`、`StateOnline`、回显恢复）；既有成员 B、A 在换码及邀请码过期后持续在线且回显正常；房主 `InviteStatus.Expired=true` 且仍可 `CurrentInvite` 复制旧码（仅提示过期）。

### (3) 成员不能声明服务、不能访问其他网络
- 原始成员连接对 `SERVICE_SET`（本房间与另一房间）、`SERVICE_DELETE`、`INVITE_SET`、`MEMBER_KICK`（自己房间成员与他房间成员）、`ROOM_CLOSE`、`ROOM_OPEN`（已有/新建）一律 `FORBIDDEN`；房主前后快照对比 `revision` 不变、服务仍为 2 个、成员仍 1 个、名称未变；成员多次越权后会话未被误杀（`ROOM_GET` 仍可用），已认证成员再发 `HOST_AUTH`/`MEMBER_JOIN` → `ALREADY_AUTHENTICATED`。
- 成员 A `ROOM_GET` 房间 B 或随机网络 → `FORBIDDEN`；成员 B 读房间 A → `FORBIDDEN`；房主 H1 对房间 B 的 `ROOM_GET/SERVICE_SET/SERVICE_DELETE/INVITE_SET/MEMBER_KICK/ROOM_CLOSE` 全部 `ROOM_NOT_FOUND` 且房间 B 完好。
- TCP：成员 A 用房间 B `network_id`+服务开流 → 流重置 `FORBIDDEN (0x2004)`；用自己 `network_id`+房间 B 服务 → `SERVICE_NOT_FOUND (0x2002)`；用 UDP 服务走 TCP 流 → `SERVICE_NOT_FOUND`；房主 H2 均未收到任何流。合法流仅 H1 收到，`STREAM_HELLO` 严格为 `network_id/service_id/protocol` 三字段（JSON 序列化核对），双向中继数据正确。房主连接主动开流、未认证连接开流 → `FORBIDDEN`；首帧非 `STREAM_HELLO`、非法 JSON、前导声明 >1024 字节 → `PROTOCOL_ERROR`。
- UDP：成员 A 冒用房间 B `nid/sid`、用本房间 `nid`+房间 B 服务、用 TCP 服务 ID 发 UDP 数据报，全部被静默丢弃（H1/H2 均无数据报）；成员 B 合法数据报只到 H2；成员 A 合法数据报到 H1 时 `flow_id` 被改写为服务端 `route_id`（非原值、非零），房主回程后成员 A 收到原始 `flow_id=4242`，成员 B 无泄漏；房主伪造错配 `network_id/service_id` 的回程包被丢弃；非法版本/kind/flags/reserved/零 `flow_id`/`frag_index≥frag_count`/`frag_count=0`/分片计数超上限/短包全部丢弃且连接与后续合法数据报仍正常。
- 客户端：成员 Manager 的 `SetService/DeleteService/GenerateInvite/CurrentInvite/Members/KickMember/CloseRoom` 一律 `NOT_HOST`；`RefreshRoom` 只读返回本房间快照且 `Invite=nil`；房主房间仍为原 1 服务 1 成员且回显正常；成员 `config.json` 不含 `"services"`/`"invite"` 及邀请码明文。

### (4) 只监听 127/8（映射网段），房主只连 127.0.0.1 声明端口
- 成员绑定：测试用端口在 `127.77.0.1` 与 `127.0.0.1` 上均预先确认空闲；成员（回环 `127.77.0.x`）监听后：
  - 状态 `ListenAddress = 127.77.0.x:external_port`，`Listening=true`；
  - `127.77.0.x:extTCP` TCP 回显正常、UDP 回显正常；
  - `127.0.0.1:extTCP` 拨号被拒；`127.77.250.250:extTCP`（非本网络映射地址）被拒；本机局域网 IPv4 `:extTCP` 被拒；UDP 发往 `127.0.0.1:extUDP` 与局域网 IPv4 `:extUDP` 均无回显；
  - **OS 级佐证**（Windows）：`Get-NetTCPConnection -State Listen -LocalPort <extTCP>` 仅返回 `127.77.0.1`；`Get-NetUDPEndpoint -LocalPort <extUDP>` 仅返回 `127.77.0.1`（测试日志实际记录）；
  - 房主删除服务后，成员 TCP/UDP 监听在 5 秒内关闭（不可达）。
- 回环档案防篡改：把 `config.json` 的 `loopback_ip` 改为 `0.0.0.0`、`127.0.0.1`、`127.0.0.2`、`192.168.1.10`、`::1`、`127.77.999.1`、空串、`127.78.0.1` 时 `client.NewManager` 均拒绝加载；未修改副本可正常加载且未启动时不监听任何端口。说明：`127.77.0.0` 属于 `127.77.0.0/16` 内合法回环地址（协议按 /16 判定），不违反边界。
- 房主目标限制（恶意中继替身 `rogueRelay`）：替身完成 TOFU/HELLO/HOST_AUTH/ROOM_OPEN 并接受房主客户端真实连接（房主已固定该替身指纹），随后任意向房主连接发起流：
  - 未登记 `service_id` → 流重置 `SERVICE_NOT_FOUND`，真实回显、TCP 金丝雀、UDP 金丝雀均 0 命中；
  - 随机 `network_id`+已登记服务、本机存在但离线/未托管的第二网络+已登记服务、错误网络+UDP 服务 → 均重置 `SERVICE_NOT_FOUND`，无任何本地拨号；
  - 已登记 UDP 服务用于 TCP 中继 → `SERVICE_NOT_FOUND`；已登记 TCP 服务但 `protocol="udp"` → `PROTOCOL_ERROR`，均无拨号；
  - 合法服务但 `STREAM_HELLO` 注入 `host/port/local_port/target/LocalPort/remote_address/address` 等额外字段指向金丝雀端口 → 房主仍只拨本地登记的 `127.0.0.1:<local_port>`（收到声明回显的 `REAL` banner 并正确回显，声明回显命中 1 次、金丝雀 0 次）；随后再次伪造未知服务仍被重置。
- 代码级核对（只读审查）：`client/host.go` 的 `handleRelayStream` 目标端口只取 `lookupHostTCPService → m.localServiceByID → svc.LocalPort`；`client/host_udp.go` 目标固定 `net.DialUDP("udp4", 127.0.0.1:localPort)`；`STREAM_HELLO` 与 `DatagramHeader` 中不存在任何地址/端口字段；`client/member.go` 仅用 `127.77/16` 的独占地址绑定。

### (5) 真实 TCP 与 UDP 转发
- TCP：经理成员回环 `127.77.0.1:extTCP` → 中继 → 房主 `127.0.0.1:<echo>`：banner 正确；128 KiB 载荷逐字节一致；`CloseWrite` 半关闭后仍完整读到回显再收到 FIN；房主本地回显命中 2 次以上且字节计数 ≥ 发送量。
- UDP：小包 `ping-udp`、5000 字节（跨分片重组）、零长数据报、65500 字节（回程含 4 字节前缀共 65504 字节，仅 1 字节余量）全部逐字节一致；游戏侧看到的回复源地址为成员独占监听 `127.77.0.1:extUDP`；不同本地源地址（不同 flow）各自回显。

### (6) 同一电脑两个网络同端口并行隔离
- 同一房主 Manager 托管两个网络（共享一条房主连接），两个房间各自声明**完全相同的对外端口** `extTCP`/`extUDP`（本地目标为两个不同回显服务：`NET-ONE`/`NET-TWO`、`ONE:`/`TWO:`）；
- 同一成员 Manager 导入两张邀请码 → 两个成员网络分别占用 `127.77.0.1` 与 `127.77.0.2`，状态均 `Listening=true`，监听地址分别为各自回环+相同端口；
- 串行基线 4 个端点全部命中正确目标；随后 4 个 worker（net1-tcp/net2-tcp/net1-udp/net2-udp）各 25 轮并发（TCP 1.5 KB、UDP 2.5 KB 分片），全部正确；计数核对：每个本地回显服务恰好 26 次（1 基线 + 25），无泄漏/缺失；`127.0.0.1:extTCP` 拒绝连接；
- 两个房间快照互不串联（各 2 服务、各 1 成员、名称/ID 正确）；成员 `config.json` 两个网络档案均为 `role=member`、无 `services/invite`、回环地址互异；删除网络 1 的 TCP 服务后，网络 2 同端口回显仍正常。

### (7) 多成员并发、房主离线/重连、服务器重启后恢复
- 多成员并发：6 个成员 Manager（占位离线档案使各自独占 `127.77.0.1..6`）同时在线；6 成员 × (8 次 TCP 回显 + 8 次 UDP 回显) 并发全部正确；房主本地回显命中 ≥ 48（每协议）；结束后所有成员 `online/Connected/HostOnline`，房主快照 6 名成员在线。
- 房主离线：`StopNetwork(host)` 后成员仍 `online+Connected` 但 `HostOnline=false`；房主离线期间拨入成员回环：中继快速失败（无数据回显），本地回显计数不增加；房主 `StateStopped`。
- 房主重新上线：`ConnectNetwork` → 成员 `HostOnline=true` → 回显恢复；房主快照修订号严格递增，成员 ID 与在线状态保持。
- 房主应用重启：`Close` 原房主 Manager（成员观察到离线）→ 用**同一数据目录**重开 Manager：`HostInfos` 中 `HasHostKey=true/FingerprintPinned=true`、`CurrentInvite` 与原邀请码完全相同；`ConnectNetwork` 在线；成员无需重新导入即恢复 `HostOnline=true`、回显恢复；修订号继续递增、服务声明保留。
- 服务端重启（带 `state_file`、固定同一地址）：`env.restart()` 关闭并重启真实服务端；先确认房主与成员都观察到断开（非误判旧 online），随后收到 `GOING_AWAY` 的客户端自动重连：房主 online、成员自动 `MEMBER_RESUME` 成功且 `HostOnline=true`、监听重新就绪、回显恢复；成员 `member_id` 不变、无 `Removed/NeedsInvite/RoomClosed` 标志；房主快照修订号较重启前继续递增，服务（本地/对外端口）、成员（ID/设备名/在线）、当前邀请码全部保持；新成员在重启后仍可凭原邀请码加入并回显；`state_file` 含邀请哈希但不含建房密钥/邀请密钥明文/邀请码/回显载荷。
- 无状态（`--no-state`）重启：见缺陷 F2 及回归测试 `TestFindingF2_*`/`F2b_*`。

### (8) 限流、连接/帧上限与恶意输入不崩溃
- 控制请求洪泛（每连接 5/s，初始桶 5）：HELLO+HOST_AUTH 消耗 2 → 3 次 `PING` OK → 16 次 `RATE_LIMITED`（均带 `retry_after_ms>0`）→ 连接以 `ConnErrRateLimited (0x1008)` 关闭；新连接可正常认证与 `PING`。
- 认证失败窗口（IP 每分钟 3 次）：0 签名 1 次 + 错密钥 2 次均 `UNAUTHORIZED`+关闭；第 4 次即使携带正确房主签名也 `RATE_LIMITED`（带 `retry_after_ms`）+`ConnErrAuthFailed` 关闭；同 IP 的 `MEMBER_JOIN` 也被同一窗口拦截；既有已认证房主连接不受影响。
- 加入尝试窗口（IP 每分钟 3 次）：3 次错误邀请码 → `INVITE_INVALID`+关闭；第 4 次即使邀请码正确 → `RATE_LIMITED`（带 `retry_after_ms`）+关闭；房间成员数保持 0。
- 全局连接上限（`max_connections=3`，单 IP 上限 50）：3 条已认证持有连接后，第 4 条拨号被 `ConnErrServerBusy (0x1007)` 拒绝；释放 1 条后新连接可被接纳并完成 `HELLO/PING`。
- 单 IP 并发上限（`max_connections_per_ip=2`）：2 条连接后第 3 条被 `0x1007` 拒绝；释放后新连接可用。
- 握手尝试速率（单 IP 2/s）：连续 8 次拨号 `admitted=2, rate_limited=6`（`0x1008`）。
- 认证超时（`Options.AuthTimeout=350ms`）：只发 `HELLO` 不认证的连接在超时后以 `ConnErrAuthFailed (0x1002)` 关闭；关闭后再发 `HOST_AUTH` 不能成功。
- 资源上限（`max_rooms=1, max_services_per_room=2, max_members_per_room=2, max_control_payload=1024`）：第 2 房间 `ROOM_LIMIT`；同协议同对外端口不同服务 `PORT_CONFLICT`；不同协议可复用同对外端口；第 3 个服务 `SERVICE_LIMIT`；同 ID 同内容幂等不占名额；非法服务（对外端口 0/本地端口 65536/协议 `icmp`/零服务 ID/名称 97 字节/带前导空格）全部 `BAD_REQUEST` 且连接保持；删除后可新增；成员 1/2 加入成功，第 3 名 `MEMBER_LIMIT`+关闭；认证后 2000+ 字节 `PING` 帧（>1024）→ `ConnErrProtocolError (0x1001)`；认证前仅写帧头声明 5000 字节（>4096）→ 服务端不等待载荷立即以 `0x1001` 关闭；随后新连接认证与 `PING` 正常。
- 畸形帧：`flags` 非零、`reserved` 非零、载荷长度 `0xFFFFFFFF`、随机垃圾字节、声明 16 字节但只发 2 字节后关闭写端（截断），全部 `0x1001` 关闭；控制流上发送 `EVENT_GOING_AWAY`、`EVENT_ROOM_STATE`、响应帧、`STREAM_HELLO` 等非请求帧 → `0x1001`；携带合法 `id` 但字段类型错误的请求 → 第 1、2 次 `BAD_REQUEST`（id 原样回显）且连接仍可 `PING`，第 3 次 `BAD_REQUEST` 后 `0x1001` 关闭；`id=0` 请求同样 3 次后关闭；未知请求类型 `0x3E` → `UNSUPPORTED_MESSAGE` 且连接保持；全部攻击后服务端仍可正常建房（`revision=1`、`HostOnline=true`）。
- 加入字段校验：空设备名、97 字节、前导/尾随空格、换行、NUL、Tab 均 `BAD_REQUEST`，不计入认证失败、不关闭连接，也不创建成员记录；同一连接随后用合法设备名加入成功。
- TCP 流上限：`max_relay_streams_per_conn=2` 时第 3 条并发流 `TOO_MANY_STREAMS (0x2005)` 且房主无新流，已建立的 2 条互不影响；两端关闭一条后额度恢复、新流被房主收到；`max_relay_streams_per_host=1` 时成员 B 的新流被 `0x2005` 拒绝，释放后 B 可建立中继。
- UDP 上限：`max_udp_flows_per_conn=2` 时同一成员 flow 41/42 正常投递、第 43 个被静默丢弃，已有 flow 41 继续可用；`max_udp_routes_per_host=1` 时仅首个路由投递，后续同成员新 flow 与另一成员 flow 均被丢弃，已有路由可继续发送。

### (9) 仓库卫生与敏感信息扫描
- 扫描口径：`git ls-files -co --exclude-standard`（已跟踪 + 未忽略的新文件，即“会进入版本库”的全部内容）。最终一次：**198 个候选文件** = 188 个 UTF-8 文本 + 8 个 PNG/ICO 二进制 + 2 个自引用豁免文件（`tests/QA-REPORT.md` 与本报告扫描器 `tests/repo_security_test.go`）；扫描器对 `tests/` 其余测试文件照常扫描。
- 文件类型：无 `.exe/.dll/.so/.zip/.log/.db/.sqlite/.pem/.key/.crt/.p12/.pfx/.dat/.prof/.out/.env`、无 `secrets.dat/state.json/server.json/client.json/desktop.json/config.json`；JSON 仅白名单（`desktop/build/windows/info.json`、`package.json`、`package-lock.json`、`tsconfig.json`、`wails.json`、`deploy/server.example.json`）。
- 本机路径/用户名（模式：`C:\Users\`、`C:/Users/`、`Desktop\Work`、用户名、`agentwork`、`/home/<user>/`、`/Users/<user>/`）：**0 命中**（`%APPDATA%\GameLink` 作为环境变量占位说明出现，不算本机路径）。
- 密钥/凭据：`glhost_<≥16 位 z-base-32>` 真实格式建房密钥 **0**；`GLDPAPI1` 后跟密文的 DPAPI 载荷 **0**；`-----BEGIN … PRIVATE KEY-----` **0**；`GLI1-…` 邀请码仅 **3 处命中**，全部是公开的**合成已知答案测试向量**：
  1. `docs/protocol.md:885`（标注“合成测试数据”）与 `pkg/invite/invite_test.go:30`（`knownVector`，`invite_key=0x40..0x5f`、`network_id=0xa0..`）；
  2. `desktop/frontend/src/api/mock/invite-codec.test.ts:24`（`PROTOCOL_VECTOR`，`relay.example.com:443`、`invite_key=0x30..`、`network_id=0x20..`）。
  扫描器自检这两个常量与各自测试文件完全一致，除这两个精确向量外任何邀请码命中都会失败。
- IPv4：共 33 个不同字面量，全部属于回环 `127.0.0.0/8`、未指定 `0.0.0.0`、RFC1918 私网示例（`10.0.0.1`、`192.168.1.1`、`172.17.0.1` 文档示例）、RFC5737 文档地址（`192.0.2.0/24`、`198.51.100.0/24`、`203.0.113.0/24`）、测试占位 `1.2.3.4` 或 Windows 版本资源版本号（`0.1.0.0`、`6.0.0.0`）；**无真实公网服务器地址**。无真实服务器域名（示例均为 `example.com`/`relay.example.com` 等）。
- 二进制（6 张 Mock 预览截图 + `desktop/build/appicon.png` + `desktop/build/windows/icon.ico`）：ASCII 与 UTF-16LE 均未嵌入 `C:\Users`、用户名、`agentwork`、`Desktop\Work`、`AppData\Roaming`、`glhost_`、`GLDPAPI1`、`PRIVATE KEY` 等标记。
- `.gitignore` 含 `.tools/`、`.agent-teams/`、`dist/`、`*.exe`、`node_modules/`、`*.log`、`*.pem`、`*.key`、`*.local.json`、`desktop/frontend/dist/`；`git ls-files gamelink-client.exe dist desktop/build/bin desktop/frontend/node_modules .tools .agent-teams` 为空（忽略产物均未被跟踪）；仓库根与工作树内无运行期生成的 `secrets.dat/state.json/server.json/client.json/desktop.json/*.pem`。
- 运行产物：`TestQA09_RuntimeArtifactsContainNoKeys` 以真实服务端/客户端跑一轮建房+邀请+中继回显，捕获 debug 级服务端日志（749 字节）与 `state_file`、客户端数据目录：不含建房密钥、建房密钥原始材料、邀请密钥 hex、邀请码、回显载荷明文、`PRIVATE KEY`；`state_file` 含邀请哈希元数据；Windows 上 `secrets.dat` 为 `GLDPAPI1` 前缀密文且不含上述明文；仓库根未出现运行期文件。

### (10) Dockerfile / compose / systemd 静态审查（未实跑）
- Dockerfile（2 阶段，19 条逻辑指令）：`FROM golang:1.27.5-alpine AS build` → `FROM gcr.io/distroless/static-debian12:nonroot`；构建参数 `ARG VERSION=0.1.0`、`ENV CGO_ENABLED=0 GOOS=linux`、`go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/gamelink-server ./cmd/gamelink-server`；`COPY` 恰为最小白名单 5 条（`go.mod go.sum ./`、`pkg ./pkg`、`server ./server`、`cmd/gamelink-server ./cmd/gamelink-server`、`--from=build /out/gamelink-server /usr/local/bin/gamelink-server`），无 `COPY .`/`ADD`；最终阶段 `USER 65532:65532`、`WORKDIR /var/lib/gamelink`、`EXPOSE 443/udp`、`VOLUME ["/var/lib/gamelink"]`、`ENTRYPOINT ["/usr/local/bin/gamelink-server"]`、`CMD ["run"]`（均为合法 JSON 数组 exec 形式，distroless 无 shell 依赖）；`HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/usr/local/bin/gamelink-server","healthcheck"]`；无 `--privileged`/`chmod 777`/`curl | sh`/`USER root` 等危险模式。未知指令检查通过。
- `deploy/Dockerfile.dockerignore` 排除 `.tools/.git/.agent-teams/desktop/client/cmd/gamelink-client/docs/tests/deploy/data/**/*.pem/**/*.key/**/*.log/**/*.exe`；`deploy/data/.gitignore` 为 `*` + `!.gitignore`，且 `git check-ignore` 实测忽略 `deploy/data/{server.json,certs/server.key.pem,data/state.json,anything.txt}`、不忽略其自身。
- `deploy/docker-compose.yml`：**PyYAML 6.0.3 `safe_load` 解析成功**；唯一服务 `gamelink-server`：`network_mode: host`、`read_only: true`、`user: "65532:65532"`、`cap_drop: [ALL]`、`cap_add: [NET_BIND_SERVICE]`、`security_opt: ["no-new-privileges:true"]`、`tmpfs: /tmp:size=1m,mode=1777`、`volumes: ["./data:/var/lib/gamelink"]`、`command: ["run"]`、`image: gamelink-server:local`、`restart: unless-stopped`、`build.context: ..`、`build.dockerfile: deploy/Dockerfile`、`healthcheck.test: ["CMD","/usr/local/bin/gamelink-server","healthcheck"]`；无 `ports:`、无 `privileged: true`、无 `network_mode: bridge`、无 `docker.sock`、无 `pid/ipc: host`。
- `deploy/gamelink-server.service`：段落 `[Unit]/[Service]/[Install]` 完整、无段外内容、每行 `Key=Value`；`Type=exec`、`User=gamelink`、`Group=gamelink`、`ExecStart=/usr/local/bin/gamelink-server run --config /etc/gamelink/server.json`、`Restart=on-failure`、`AmbientCapabilities=CAP_NET_BIND_SERVICE`、`CapabilityBoundingSet=CAP_NET_BIND_SERVICE`、`NoNewPrivileges=true`、`UMask=0077`、`StateDirectory=gamelink`、`StateDirectoryMode=0700`、`ReadWritePaths=/var/lib/gamelink`、`ProtectSystem=strict`、`ProtectHome=true`、`PrivateTmp/PrivateDevices/ProtectKernel*/ProtectControlGroups/RestrictNamespaces/RestrictRealtime/RestrictSUIDSGID/LockPersonality/MemoryDenyWriteExecute=true`、`RestrictAddressFamilies` 含 `AF_INET AF_INET6`、`WantedBy=multi-user.target`、`After=network-online.target`；非 root。
- `deploy/server.example.json`：合法 JSON、版本 1、`host_public_key` 为中文占位符、不含 `glhost_`/`private_key`；`config.LoadServer` **拒绝**直接加载（`public_key must be exactly 64 hex characters, got 99`，即不会误当可运行配置）；把占位符替换为随机生成的合法公钥后 `config.LoadServer` 与 `Validate` 均通过（其余字段有效：`listen=0.0.0.0:443`、`max_connections=256`、`state_file=/var/lib/gamelink/state.json`）。
- **未实跑项（明确标注）**：本机无 Docker/Podman/WSL 发行版/systemd，故未执行 `docker build`、`docker compose up`、容器 `HEALTHCHECK`/`init/run/healthcheck`、systemd 启动与 Unix 属主保留测试。特别是「非 root 65532 + 仅 `NET_BIND_SERVICE` 能力在 host 网络下绑定 443/udp」依赖 Docker 对非 root 容器 ambient capability 的实现版本，**必须在真实 Docker 宿主机上验证**（compose 注释已给出高位端口替代方案）。基础镜像 `golang:1.27.5-alpine` 与 `gcr.io/distroless/static-debian12:nonroot` 的拉取与可构建性未验证。

## 4. 缺陷记录

### F1（中低 · 已修复）：房主更正建房密钥后再次连接返回过期的终态 UNAUTHORIZED
- 现象：房主错误建房密钥 → 终态 `UNAUTHORIZED`；在设置中更正为正确密钥后调用 `ConnectNetwork`：后台会话立即重连成功并进入 `online`，但 `ConnectNetwork/WaitReady` 返回旧的终态 `UNAUTHORIZED：房主认证失败：建房密钥与该服务器不匹配`（有时观测到此时状态已是 `connecting` 或 `online`）。影响：界面在“更正密钥后重新连接”时误报认证失败。
- 根因：`client/manager.go` `StartNetwork` 房主分支未清除 `m.runtime[nid]` 残留的 `StateError/errCode/errCause`；`WaitReady` 立即读到旧终态返回；`hostSession.addNetwork/runLoop` 才异步改为 `connecting`。
- 修复（t11，`client/host.go`/`client/manager.go`）：`hostSession.addNetwork` 在启动/唤醒循环前同步 `resetRuntimeForConnect`（置 `StateConnecting`、清空 `errCode/errMsg/errCause/connected/online/hostOnline/listening/listenErr`），在线幂等路径不受影响；成员新建会话路径同步重置。
- 复现/回归测试：`tests/reconnect_regression_qa_test.go::TestFindingF1_HostConnectAfterFixingKeySucceeds`（修复前 FAIL，修复后 PASS：`ConnectNetwork err=<nil>; state=online`，且原始房主查询确认房间已真实建立）。

### F2（中 · 已修复）：`--no-state` 服务端重启对账窗口内，自动重连成员被误判“邀请码已被更换”并永久停止重连
- 现象：服务端以纯内存模式（无 `state_file` / `--no-state`）重启、房主重连对账进行到「`ROOM_OPEN` + 服务已登记、`INVITE_SET` 尚未发出」的窗口时，已加入成员自动重连：`MEMBER_RESUME → MEMBER_NOT_FOUND`（状态丢失）→ 客户端回退 `MEMBER_JOIN` → 服务端因房间存在但邀请码尚未重新登记返回 `INVITE_INVALID` → 客户端把 `INVITE_INVALID` 当终态：`StateError` + `NeedsInvite=true`，提示“邀请码无效或已被房主更换，请向房主索取新的邀请码”，停止自动重连。约 1 RTT 后房主用**同一把邀请密钥**完成 `INVITE_SET`，成员仍永久停在终态（2.5 s 后复核仍为 error），而全新导入同一张邀请码可立即加入。默认带 `state_file` 的部署不受影响；仅 `--no-state` 部署在房主与成员同时自动重连时有概率触发。
- 根因：`server/room.go` `handleMemberJoin` 对 `!r.inviteConfigured` 返回 `INVITE_INVALID`；`client/manager.go` `mapMemberJoinAPIError` 将 `INVITE_INVALID` 一律映射为终态，未区分“已有历史成员身份的自动恢复路径”与“首次导入/轮换后旧码”。
- 修复（t11，方案 a）：新增 `client.Options.InviteInvalidGrace`（默认 15 s；负值禁用；可用 `Options.Now` 注入时钟）；仅当“已有历史成员身份 → `MEMBER_RESUME` 返回 `MEMBER_NOT_FOUND`/`ROOM_NOT_FOUND` → 回退 `MEMBER_JOIN` → `INVITE_INVALID`”时，内部标记 `fromResumeFallback`，在宽限内按瞬态重试（`StateReconnecting` + `ErrorCode=INVITE_INVALID` + `NeedsInvite=false` + 文案“邀请码尚未由房主重新登记（可能正在等待房主重连恢复），将自动重试”）；宽限耗尽后的下一次 `INVITE_INVALID` 才进入原终态（`StateError+NeedsInvite=true`+原终态文案）并停止重连；认证成功清除宽限。首次 `ImportInvite`/首次加入的 `INVITE_INVALID` 仍立即终态；`INVITE_EXPIRED`/`DEVICE_REVOKED`/被踢/房间关闭语义不变。
- 复现/回归测试（`tests/reconnect_regression_qa_test.go`）：
  - `TestFindingF2_StatelessRestartReconnectRecoversWithinGrace`：原始房主按真实对账顺序执行 `ROOM_OPEN` → `SERVICE_SET`（暂不 `INVITE_SET`）→ 成员落入瞬态（`state=reconnecting code=INVITE_INVALID needsInvite=false`）→ 对同一 `key_hash/expires_at` 执行 `INVITE_SET` → 成员自动恢复 `online/HostOnline/NeedsInvite=false`、监听重新就绪，并经替身房主完成“成员回环 → 中继流 → 房主替身 → 回程”的真实往返。修复前 FAIL（成员永久停在终态），修复后 PASS。
  - `TestFindingF2b_InviteInvalidGraceIsBounded`：`InviteInvalidGrace=250ms` 且房主始终不登记邀请码 → 约 1.8 s 后（包含约 1.5 s `GOING_AWAY` 重连提示等待 + 250 ms 宽限）进入终态 `StateError/NeedsInvite=true/INVITE_INVALID` + 原终态文案；此后房主再登记也不再自动恢复；显式重新导入同一邀请码可恢复在线与监听。修复后 PASS。

### 已确认非缺陷 / 已知边界
- `client/member_test.go:339` 的 `TestKickRevokesDeviceUntilInviteRotated` 曾在一次全量并行 `scripts/check.ps1` 中偶发失败（“member did not emit EventKicked”），单独复跑 35 次全过；属于测试断言时序竞态（状态终态可见后立刻断言事件收集 goroutine 已收到事件）。client-dev 已改为 `waitFor` 等待 `log1.has(EventKicked, mnid1)`。修复后全量 `scripts/check.ps1` exit 0（见 §6）。
- 同机模拟多成员的限制：不同成员 Manager 默认都分配 `127.77.0.1`；真实多设备各自独立不存在冲突。QA 测试用「离线占位房主网络」占用前序回环地址来模拟多台设备；同机多网络并行隔离用**同一个**成员 Manager 导入两张邀请码（分配 `.1/.2`），与产品文档一致。

## 5. 非阻断观察与发布前建议
1. **遗留构建产物（仅本地、未跟踪）**：仓库根存在被 `.gitignore`（`*.exe`）忽略的 `gamelink-client.exe`（11,741,184 字节）。它不在 git 跟踪列表/候选集合内，但作为发布目录里的本地文件，其二进制内嵌了本机构建路径与用户名（ASCII 扫描命中用户目录下的本机构建路径片段与用户名；具体本机路径不在报告中转录）。`dist/GameLink.exe`、`desktop/build/bin/GameLink.exe` 经同样扫描未见本机路径/用户名。**建议**：发布/打包前删除根目录该忽略产物，并用 `-trimpath` 重新构建 CLI；若对外分发 CLI，发布构建统一加 `-trimpath`。
2. **桌面端真实窗口**：qa 未启动真实 `dist/GameLink.exe` 窗口（与 t5 披露一致：本会话 CUA 审批/桌面自动化不可用、未绕过 SmartScreen）；已验证代码路径中演示横幅/“重置演示数据”仅在 `boot.mode === 'mock'` 时渲染、`live_backend.go` 的 `ResetDemoData` 返回错误、exe 内无本机路径字符串；真实 WebView2 启动/点击/截图仍需人工在有交互桌面上复核。
3. **Docker/systemd 实跑**：见 (10)。建议在有 Docker 的 Linux 宿主上至少验证：`docker build -f deploy/Dockerfile -t gamelink-server:local .`、`docker compose run --rm gamelink-server init`、`docker compose up -d`（重点确认非 root 65532 + `cap_add: [NET_BIND_SERVICE]` 在 `network_mode: host` 下能绑定 443/udp，以及 `healthcheck` 在 distroless 内返回 ok）；systemd 下验证 `systemctl start`、`StateDirectory` 属主、`AmbientCapabilities` 绑定 443/udp 与 SIGTERM 优雅停机落盘。Linux 上补跑 `go test ./server/ -run 'TestInit|TestPreserveOwner' -count=1`（含 `init_owner_unix_test.go` 的 Unix 属主断言；Windows 不编译该文件）。
4. **未运行 `go test -race`**：本机只有 windows/amd64 工具链且未安装 gcc/cgo 工具链，`-race` 不可用；并发安全目前依赖设计审查、真实并发端到端压测（6 成员并发、同机同端口 TCP/UDP 并发、控制洪泛、限流并发）与既有单测。建议在具备 gcc 的 Linux CI 补 `go test -race ./...`。
5. 扫描器豁免说明：`tests/QA-REPORT.md` 与 `tests/repo_security_test.go`、`tests/scan-repo.ps1`（若未来存在）不参与文本扫描（自引用模式/报告摘录）；其余 `tests/` 文件照常扫描。`tests/QA-REPORT.md` 含少量扫描模式字面量，不参与打包/运行。
6. `docs/` 与 `README.md` 在 qa 扫描时已被覆盖（扫描结果见 §3(9)）；若 docs-dev 在 t8 新增 `LICENSE`/`SECURITY.md`/CI 文件，建议在最终提交前再跑一次 `go test ./tests/ -run TestQA09_RepositoryHygieneAndSecretScan -count=1`（时间 <1 s），确认新文件不带本机路径/真实地址/密钥。

## 6. 最终复跑记录（提交结论前最后执行）
- 命令：`pwsh -NoProfile -File scripts/check.ps1`
  - 结果：**exit 0** — `[ok] gofmt`、`[ok] go vet`、`client` ok（25.6 s）、`cmd/gamelink-client` ok（0.4 s）、`cmd/gamelink-server` ok（0.6 s）、`pkg/config`、`pkg/invite`、`pkg/protocol`、`pkg/transport`、`pkg/zbase32` 全部 ok、`server` ok（16.7 s）、`tests` ok（22.2 s）、`[ok] go test`、`[ok] go build`。
  - 该次运行已包含 `client/reconnect_regression_test.go`、`client/statemode_regression_test.go`（t11 新增常规回归）与 `client/member_test.go` 的 `waitFor(log1.has(EventKicked, mnid1))` 时序修正。
- 命令：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on`
  - 结果：**exit 0**（43.7 s；随机顺序两轮全部 PASS）。
- 命令：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v`
  - 结果：**exit 0**（约 1 s；`TestQA10` 全部子项 PASS，`TestQA09_RepositoryHygieneAndSecretScan` `candidates=198 textScanned=188 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33`，`TestQA09_RuntimeArtifactsContainNoKeys` 捕获 debug 日志 749 字节无泄漏；报告文件本身不参与文本扫描）。

## 7. 如何运行 QA 套件
```powershell
# 先确保 Go 工具链就绪（已 bootstrap 可跳过）
pwsh -NoProfile -File scripts/bootstrap-go.ps1
# 全部 QA 安全/端到端测试（约 22–24 s）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=1 -v
# 仅 F1/F2/F2b 回归
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run TestFinding -count=1 -v
# 仓库敏感信息/路径扫描 + 部署静态审查
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v
# 根质量门（gofmt + vet + 全包测试 + build；tests 包已包含在 ./... 中）
pwsh -NoProfile -File scripts/check.ps1
```
说明：`tests/member_listen_test.go` 的 OS 监听表佐证使用 Windows `Get-NetTCPConnection`/`Get-NetUDPEndpoint`，非 Windows 或 cmdlet 不可用时自动跳过该子佐证并记录日志（仍保留拨号探测）；`tests/deploy_review_test.go` 的 PyYAML 解析在缺少 python/PyYAML 时自动跳过并记录日志；Docker CLI 不存在时只记录“未实跑”而不失败。

## 8. qa 新增/变更文件（全部在 `tests/` 内，未改实现）
| 文件 | 说明 |
|------|------|
| `tests/doc.go` | 包说明与验收项→测试映射 |
| `tests/harness_test.go` | 真实服务端测试环境（固定端口/无状态/假时钟/限速注入/重启）、原始协议客户端（帧/流/事件/数据报/限流探测）、TCP/UDP 回显与金丝雀、端口与轮询辅助 |
| `tests/client_harness_test.go` | `client.Manager` 测试驱动（TOFU/建网/邀请/导入/多设备回环槽位/状态等待/回环拨号） |
| `tests/sec_auth_invite_test.go` | QA01/QA02：建房密钥、邀请码、踢人/墓碑/换码的原始协议与客户端测试 |
| `tests/sec_isolation_test.go` | QA03：成员越权、跨房间 TCP/UDP、预导帧畸形、端口/路由改写、客户端 NOT_HOST |
| `tests/member_listen_test.go` | QA04：成员监听范围、OS 监听表、篡改 loopback 档案 |
| `tests/host_target_test.go` | QA04：恶意中继替身与房主目标限制（金丝雀） |
| `tests/e2e_relay_test.go` | QA05 真实转发；QA02 客户端邀请/踢人全生命周期 |
| `tests/e2e_isolation_test.go` | QA06 同机两网络同端口 TCP/UDP 并行隔离 |
| `tests/e2e_resilience_test.go` | QA07 多成员并发、房主离线/重连/应用重启、服务端重启恢复 |
| `tests/sec_limits_test.go` | QA08：限流、连接/帧/资源/流/UDP 上限、畸形帧、字段校验 |
| `tests/repo_security_test.go` | QA09：仓库/二进制/运行产物敏感与卫生扫描 |
| `tests/deploy_review_test.go` | QA10：Dockerfile/compose/systemd/example 静态审查 |
| `tests/reconnect_regression_qa_test.go` | F1/F2/F2b 回归测试（原 `qa_findings` build tag 已移除，现为常规测试） |
| `tests/QA-REPORT.md` | 本报告 |

## 9. t11 完成后的最终代码复测补记（append-only，不改变结论：PASS）

`t11（client-qa-fixes）` 在初版报告完成后又修复了一处由 QA07 间歇失败暴露的**真实客户端竞态**并做测试稳定性收尾；以下为在 t11 最终代码状态上重新执行的结果（2026-12-23，同一 Windows 环境）。

### 9.1 t11 最终变更（仅 `client/`，由 client-dev 实施；qa 仅复核未改实现）
- **成员自动重连运行态覆盖竞态（真实缺陷，已修复）**：`client/member.go` `serve` 此前先 `setHandlers` 回放认证响应后暂存的 `EVENT_ROOM_STATE`（房主快速重连时该事件可能是更高 revision、`host_online=true`），随后才写入基于认证快照（较低 revision、`host_online=false`）的运行态基线，导致会话内部已是「rev=8/HostOnline=true」而 `Manager.Status` 永久停在「rev=7/HostOnline=false」（表现为 QA07 step 4 间歇超时）。修复：运行态基线（`connected/snapshot/appliedRevision/hostOnline`）在安装回调/回放暂存事件**之前**写入，`memberApplyRoom` 只接受高于基线的 revision。qa 已只读核对 `client/member.go:332-370` 的新顺序正确。
- 测试稳定性（不改变产品断言）：`client/member_test.go` 的 `TestKickRevokesDeviceUntilInviteRotated`、`TestMemberHostOfflineAndResume` 改为 `waitFor(2s)` 等待事件收集；`client/control_test.go` 的 `TestProbeSendsOnlyHandshake` 允许最多 8 次探测并断言被 Accept 的连接无流/无数据报/无凭据。新增常规回归：`client/reconnect_regression_test.go`（F1/F2/F2b 及宽限语义）、`client/statemode_regression_test.go`（`TestAutoReconnectAfterStatefulServerRestart`、`TestMemberHostOnlineNotStaleAfterStatefulRestart`）。

### 9.2 最终代码上的复测命令与结果
| 命令 | 结果 |
|------|------|
| `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**：`[ok] gofmt` / `[ok] go vet` / `client` ok（25.9 s）、`cmd/gamelink-client` ok（0.4 s）、`cmd/gamelink-server` ok（0.6 s）、`pkg/*` 全部 ok、`server` ok（16.8 s）、`tests` ok（22.7 s）/ `[ok] go test` / `[ok] go build` |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` | **exit 0**：`ok tests 44.8 s`（28 个顶层测试函数 × 2 轮随机顺序全部 PASS，含 QA01–QA10、F1/F2/F2b） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./client/... ./cmd/gamelink-client/... -count=1` | **exit 0**：`client` ok（25.8 s，含 t11 新增回归 45 个顶层测试）、`cmd/gamelink-client` ok（0.4 s） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA07' -count=5` | **exit 0**（10.8 s；修复前 QA07 约 50% 间歇失败，修复后 5/5 轮通过） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09\|TestQA10' -count=1 -v` | **exit 0**：`TestQA10` 全子项 PASS；`TestQA09_RepositoryHygieneAndSecretScan` `candidates=201 textScanned=191 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33`（新增候选为 client 回归测试等，均洁净）；`TestQA09_RuntimeArtifactsContainNoKeys` 捕获 debug 日志 749 字节无泄漏 |

### 9.3 结论
- 验收项 (1)–(10) 在 t11 最终代码上**仍全部 PASS**；F1/F2/F2b 回归与全部 QA 测试在 `-count=2 -shuffle=on` 下稳定通过；t11 修复的成员运行态竞态为 QA07 先前间歇失败的真实根因，现已消除。
- 此前 §5 的未实跑/限制项不变（Docker/systemd 未实跑、真实 WebView2 窗口未自动化、`-race` 未运行、遗留忽略产物 `gamelink-client.exe` 建议发布前清理并 `-trimpath` 重建）。若 t8 再新增文件，仍建议提交前复跑一次 `TestQA09_RepositoryHygieneAndSecretScan`。

## 10. t12（qa-final-regression）最终状态独立回归复验记录

- 任务：`t12 [qa-final-regression]`（Timeline `tree-450b6df078e8bf34`）；执行 `qa`，attempt `5018d15c-eab0-4418-b32a-93dcde066ff8`；时间 2026-12-23 04:00–04:06（Asia/Shanghai）。
- 被验证的最终代码状态：Go/测试/脚本自 t11 完成后未再改动（最近修改：`client/member.go` 03:51:15；`client/member_test.go` 03:53:15；`client/reconnect_regression_test.go` 03:57:10；`client/statemode_regression_test.go` 03:52:37；`client/control_test.go` 03:52:18）。t8（docs-dev）在 04:02:48–04:05:12 新增/更新了发布文件：`LICENSE`、`SECURITY.md`、`.github/workflows/ci.yml`、收紧后的 `.gitignore` / `desktop/.gitignore`、`README.md` 与 `docs/*`（最新为 `docs/security.md` 04:05:12、`docs/faq.md` 04:05:07）。这些非 Go 文件不影响 `scripts/check.ps1` 的 Go 门禁；仓库扫描已于 04:06 在这些文件全部写入后重跑并覆盖。

### 10.1 复验命令与实测结果（最终状态）
| 命令 | 结果 |
|------|------|
| `pwsh -NoProfile -File scripts/check.ps1`（t11 最终 Go 代码；根质量门） | **exit 0**：`[ok] gofmt` / `[ok] go vet` / `client` ok（25.876 s）、`cmd/gamelink-client` ok（0.402 s）、`cmd/gamelink-server` ok（0.619 s）、`pkg/config`、`pkg/invite`、`pkg/protocol`、`pkg/transport`、`pkg/zbase32` 全部 ok、`server` ok（16.793 s）、`tests` ok（22.664 s）/ `[ok] go test` / `[ok] go build` |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` | **exit 0**：`ok tests 44.814 s`；28 个顶层测试函数 × 2 轮随机顺序全部 PASS |
| `pwsh -NoProfile -File scripts/go.ps1 test ./client/... ./cmd/gamelink-client/... -count=1` | **exit 0**：`client` ok（25.797 s，含 t11 新增回归，共 45 个顶层测试函数）、`cmd/gamelink-client` ok（0.384 s，5 个顶层测试函数） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA07' -count=5` | **exit 0**（10.824 s，5/5 轮 PASS） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestFinding' -count=2 -v` | **exit 0**（10.049 s）：`TestFindingF1_HostConnectAfterFixingKeySucceeds`、`TestFindingF2_StatelessRestartReconnectRecoversWithinGrace`、`TestFindingF2b_InviteInvalidGraceIsBounded` 各 2 次全部 PASS（6/6） |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA02' -count=1` | **exit 0**（2.969 s）：邀请码错误/过期/轮换、踢人墓碑/换码重入、客户端邀请/踢人全生命周期全部通过 |
| `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run 'TestKickRevokesDeviceUntilInviteRotated\|TestMemberInviteErrorsAndRotation\|TestInviteExpiryOnlyBlocksNewJoin\|TestRoomCloseReopenAndInviteInvalidation\|TestHostCorrectedKeyReconnectAfterUnauthorized\|TestStatelessRestart\|TestInviteInvalidGraceOptionSemantics\|TestMemberHostOnlineNotStale\|TestAutoReconnectAfterStatefulServerRestart' -count=1 -v` | **exit 0**（13.232 s，10/10 PASS）：含 `TestKickRevokesDeviceUntilInviteRotated`、`TestMemberInviteErrorsAndRotation`、`TestInviteExpiryOnlyBlocksNewJoin`、`TestRoomCloseReopenAndInviteInvalidation`、`TestHostCorrectedKeyReconnectAfterUnauthorized`、`TestStatelessRestartInviteInvalidBoundedRetryRecovers`、`TestStatelessRestartInviteInvalidGraceExhaustedBecomesTerminal`、`TestInviteInvalidGraceOptionSemantics`、`TestAutoReconnectAfterStatefulServerRestart`、`TestMemberHostOnlineNotStaleAfterStatefulRestart` |
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09' -count=1 -v`（t8 发布文件与最新文档写入后的最终扫描，04:06） | **exit 0**：`TestQA09_RepositoryHygieneAndSecretScan` `candidates=201 textScanned=191 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33`（含 `LICENSE`、`SECURITY.md`、`.github/workflows/ci.yml`、收紧后的 `.gitignore` 与最新 `README.md`/`docs/*`；无真实密钥/私钥/DPAPI 密文/日志/本机路径/用户名/非示例公网 IPv4）；`TestQA09_RuntimeArtifactsContainNoKeys` 捕获 debug 日志 749 字节无密钥/载荷泄漏 |
| `Get-FileHash dist/GameLink.exe, desktop/build/bin/GameLink.exe -Algorithm SHA256`（产物一致性核对） | 两者均 **15,238,656 字节**、SHA-256 `3ad513446e2bade10393d7db783c0f29254e7716e4dde384b3313b5c09d16e30`，与 `README.md:120`、`docs/development.md:218` 声明一致；`desktop/README.md` 与 t5 交付一致 |

- 测试计数核对（`go test -list '^Test'`，不执行）：`tests` 28 个顶层测试函数；`client` 45 个；`cmd/gamelink-client` 5 个；与 §9.2 报告一致。
- `.gitignore` 收紧后复核：根 `/dist/`、`/build/`、`/bin/`、`*.exe`、`desktop/build/bin/`、`desktop/frontend/wailsjs/`、`*.syso`、`.env*`、`/secrets.dat` 等规则生效；`TestQA09` 的忽略规则断言与 `git ls-files` 未跟踪检查仍通过；`desktop/build/` 打包资源（appicon.png、icon.ico、info.json、manifest）保持被跟踪。

### 10.2 最终结论与边界
- **结论：PASS**。验收项 (1)–(10) 在 t11 最终 Go 代码上全部通过；F1/F2/F2b 及 t11 新增的成员运行态竞态修复均经独立复验有效；踢人/邀请码过期/轮换/首次导入语义未被 t11 改动破坏；最终仓库（含 t8 发布文件）扫描洁净；发布产物大小与 SHA-256 与文档一致。
- 已知未实跑边界（同 §5，不因本次复验改变）：`go test -race` 未运行（本机无 Linux/cgo 工具链）；真实 Docker 构建/容器与 systemd 未实跑（仅静态审查 + PyYAML 解析 compose；非 root 65532 在 host 网络绑 443/udp 需真实 Docker 宿主机验证）；Unix 属主测试（`server/init_owner_unix_test.go`）未在 Linux 执行；真实 WebView2 窗口启动/点击/截图未自动化（与 t5 披露一致）。
- 发布前建议：删除仓库根被忽略的遗留 `gamelink-client.exe`（未跟踪，内嵌本机路径/用户名；`dist/GameLink.exe`/`desktop/build/bin/GameLink.exe` 无此问题）并用 `-trimpath` 重建 CLI；docs-dev 若在本记录之后继续改文档，提交前再跑一次 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09' -count=1`（<1 s）。

## 11. t9 最终集成复验与备注（append-only，不改变结论：PASS）

- 执行：`architect`（`t9 final-integration`，2026-12-23）。以下为针对最终交付树的独立复验与集成备注，不替代 §1–§10 的 QA 结论。
- 复验命令与结果（均实际执行）：
  - 根 `pwsh -NoProfile -File scripts/check.ps1` → **exit 0**（约 29.8 s；gofmt/vet clean；`client` 25.571 s、`cmd/gamelink-client` 0.387 s、`cmd/gamelink-server` 0.610 s、`pkg/*` 全部 ok、`server` 16.562 s、`tests` 21.303 s；`[ok] go test`、`[ok] go build`）。
  - `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` → **exit 0**（43.4 s；28 个顶层测试函数两轮随机顺序全部 PASS）。
  - `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v` → **exit 0**（加入本备注与 `docs/final-acceptance.md` 后：`candidates=203 textScanned=193 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33`；`TestQA10` 全子项 PASS；`TestQA09_RuntimeArtifactsContainNoKeys` PASS）。
  - `pwsh -NoProfile -File desktop/scripts/check.ps1` → **exit 0**（前端 6 文件 50 项 vitest + 类型检查 + 生产构建；桌面 Go gofmt/vet/test）；`go test ./desktop/... -count=1` → `ok`（0.445 s）。
  - 真实二进制黑盒冒烟（t9 从当前源码 `-trimpath` 构建的 `gamelink-server`/`gamelink-client` 可执行文件 + 临时本地回显）：`init → run → healthcheck`、房主建房、`invite new`、成员 `member import`/`run`、经 `127.77.0.1` 的 TCP（23 字节）与 UDP（28 字节）回显、`members list` 在线、`member kick` 后成员 `KICKED`/`Removed` 且回环监听释放（拨号 `ECONNREFUSED`）全部通过；临时进程与临时密钥/邀请码数据已删除。
  - Windows 单 exe：在提交 `4f7a922` 的干净工作区执行 `desktop/scripts/build.ps1` 连续两次，均得到 **15,242,752 字节 / SHA-256 `e7cef24817b3ca8da0c5bfe58ea9381c5cc237ad1e16ef466aa8fb98c5ebdf90`**（详见 `docs/release.md` §2.2 与 `docs/final-acceptance.md`）。
- **产物哈希历史值说明**：§10.1 记录的 15,238,656 字节 / `3ad51344…16e30` 是 t12 时对 t5 旧产物的核对值；t9 从同一源码树重建后旧产物已被替换，**最终发布校验值为 `e7cef248…f90`**。§1–§10 的测试结论来自同一源码状态，不受产物重建影响。
- **文本更正（t9 集成）**：§5 观察 1 中原本的具体本机目录结构片段已改为泛化描述（“用户目录下的本机构建路径片段与用户名；具体本机路径不在报告中转录”）；仅文本脱敏，事实与结论不变。§3(9)、§10.1 的扫描计数为当时快照，加入本备注与最终验收报告后的计数见本节。
- **非行为性源码清理（t9 集成）**：`desktop/main.go`、`desktop/backend.go` 与 `desktop/frontend/src/api/{types.ts,wails/bridge.ts,mock/bridge.ts}` 中过期的“Go Mock / 演示后端 / t4/t5”注释已更新为真实 `LiveBackend` 说明；未改运行逻辑，桌面质量门复跑通过。
- 结论：t9 独立复验后维持 **PASS**；已修复缺陷无回归，未发现新的阻断性缺陷；未实跑边界与 §10.2 相同（真实 WebView2 窗口、Linux 专属属主测试、Docker/systemd 实跑、GitHub Actions、`go test -race`、代码签名）。

## 12. v0.1.1 独立复验记录（t6 `verify-v011`，append-only；v0.1.0 结论见 §1–§11）

- 执行：`qa`；任务 `t6 [verify-v011]`（Timeline `tree-cf0e116a19f0d05a`，attempt `9e7015ae-983b-435e-ac67-2d53ab9eddcf`）；时间 2026-12-23 23:36–23:44（Asia/Shanghai）。
- 环境：Windows 11（`Microsoft Windows NT 10.0.22631.0`）· PowerShell 7.7.1 · `go1.27.5 windows/amd64`（经 `scripts/go.ps1` 包装）· Python 3.14.7 + PyYAML 6.0.3 · git 2.56.0.windows.4。本机**没有** Docker CLI、**没有** WSL 已安装发行版、**没有** gcc（cgo/`-race` 不可用）。
- 被测对象（v0.1.1 工作区快照）：根质量门开始于 23:36:50；至本章写入前工作区文件未再变化（最新文档 mtime 23:34:42，最新 Go 测试代码 mtime 23:17:12）。快照包含：D1 的 `deploy/Dockerfile`、`deploy/docker-compose.yml`、`cmd/gamelink-server/main.go`、`.github/workflows/ci.yml`、`server/deploy_test.go`；D4 的 `client/statemode_regression_test.go`；D2/D3 的 `tests/deploy_review_test.go`、`tests/repo_security_test.go`；桌面端 0.1.1 版本文件与重建 exe（`dist/GameLink.exe`、`desktop/build/bin/GameLink.exe`）；`README.md`、`docs/*.md` 的更新与新增 `docs/release-v0.1.0.md`、`docs/release-v0.1.1.md`、`docs/server-retest-v0.1.1.md`。仓库候选文件 207 个（已跟踪 + 未忽略新文件）。
- 版本实测：`go run ./cmd/gamelink-server version` → `gamelink-server 0.1.1 (protocol v1)`（exit 0）；`go run ./cmd/gamelink-client version` → `gamelink-client 1.0.0 (协议版本 1)`（exit 0）；Dockerfile `ARG VERSION=0.1.1`、CI docker 作业 `--build-arg VERSION=0.1.1`；桌面 `package.json` 为 `gamelink-desktop-frontend@0.1.1`，`wails.json`/`desktop/build/windows/info.json`/`desktop/backend.go` 均为 0.1.1；客户端核心 `ClientVersion=1.0.0`、协议版本仍为 1（未随发布版本 0.1.1 改变）。

### 12.1 v0.1.1 复验结论

**复验结论：PASS**（Windows 本机可执行范围内）。§12.2 中本机可执行的全部验证——根质量门、`tests` 两轮随机顺序、D4 重连回归 10 轮、桌面质量门与 PE/哈希核对、无 `.git` 源码副本的 QA09/QA10 及全量 `tests`、工作区最终 QA09/QA10 敏感与部署静态审查、Linux 交叉编译/vet 静态检查——均已实际执行并通过，**未发现阻断性缺陷**。D1–D4 在本机可验证范围内的状态见 §12.3；真实 Linux 实跑边界见 §12.5，**不宣称已通过**，须交回外部 Linux 测试机按 `docs/server-retest-v0.1.1.md` 复测。

### 12.2 实际执行的命令与结果（v0.1.1 工作区快照）

| # | 命令 | 结果 |
|---|------|------|
| 1 | `pwsh -NoProfile -File scripts/check.ps1`（根质量门；23:36:50 开始） | **exit 0**（33.900 s）：`[ok] gofmt`、`[ok] go vet`、`client` ok 26.694 s、`cmd/gamelink-client` ok 0.430 s、`cmd/gamelink-server` ok 0.697 s、`pkg/config` ok 2.858 s、`pkg/invite`/`pkg/protocol`/`pkg/transport`/`pkg/zbase32` ok（缓存）、`server` ok 17.899 s、`tests` ok 26.059 s、`[ok] go test`、`[ok] go build` |
| 2 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on`（23:37:33 开始） | **exit 0**：`ok github.com/game-link/game-link/tests 51.419 s`（总耗时 53.001 s）；`tests` 28 个顶层测试函数 × 2 轮随机顺序（56 次顶层执行）全部 PASS，0 FAIL |
| 3 | `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run 'TestMemberHostOnlineNotStaleAfterStatefulRestart\|TestAutoReconnectAfterStatefulServerRestart' -count=10 -v`（D4 回归；23:38:34 开始） | **exit 0**：`ok github.com/game-link/game-link/client 67.500 s`（总耗时 69.093 s）；`TestAutoReconnectAfterStatefulServerRestart` 10/10 PASS（单轮约 1.65–1.71 s）；`TestMemberHostOnlineNotStaleAfterStatefulRestart` 10/10 PASS（每轮含 round-1/2/3，共 30/30 子轮 PASS，单轮约 5.06–5.10 s）；顶层 PASS 20 行、FAIL 0 行，**原始失败本轮未复现** |
| 4 | `pwsh -NoProfile -File desktop/scripts/check.ps1`；另在 `desktop/` 独立无缓存复跑 `go test ./... -count=1 -v` | **exit 0**（20.592 s）：`tsc --noEmit` 通过；`vitest run` 6 个测试文件 **50/50** 通过（含 `live-ui.test.tsx` 2 项）；`vite build` 成功（2276 modules，703 ms）；桌面 Go `gofmt`/`vet`/`test` 通过（check 内 Go test 为缓存命中，故另行无缓存复跑：`ok desktop 0.805 s`，5/5 顶层测试 PASS，含 `TestLiveBackendHostMemberFlowViaBindings` 等） |
| 5 | 产物核对：`Get-FileHash`/`Get-Item`/`[System.Diagnostics.FileVersionInfo]::GetVersionInfo` 对 `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` | 两者一致：**15,242,752 字节**，SHA-256 `a456476fbd2caee7b140c0f94535b51de4435c1d9bd81e1ab1032e79662bb748`（mtime 2026-12-23 23:08:55）；PE VersionInfo：`FileVersion=0.1.1`、`ProductVersion=0.1.1`、数值版本 `0.1.1.0`、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`。新哈希与 `README.md`、`desktop/README.md`、`docs/release.md`、`docs/release-v0.1.1.md` 的 v0.1.1 声明一致 |
| 6 | 无 `.git` 源码副本（按 `git ls-files -co --exclude-standard` 复制 207 个候选文件的工作树内容至系统临时目录；无 `.git`/`.tools`/`dist`/`desktop/build/bin`/`node_modules`）。副本内对照：`git -C <copy> rev-parse --is-inside-work-tree`、`git -C <copy> check-ignore -q deploy/data/server.json` | 两个旧式 git 命令均 **exit 128**（`fatal: not a git repository (or any of the parent directories): .git`），复现 D2 原始失败模式；副本包含 3 个新增文档、新模板与新测试 |
| 6a | 副本工作目录内：`pwsh -NoProfile -File <workspace>/scripts/go.ps1 test ./tests/ -run 'TestQA09\|TestQA10' -count=1 -v`（23:40:57 开始） | **exit 0**：`ok tests 5.164 s`；`TestQA10` 6/6 子测试 PASS（`dockerfile`、`dockerignore_and_data_dir`、`compose_yaml`、`systemd_unit`、`server_example_config_is_placeholder_not_runnable`、`docker_runtime_availability`）；`dockerignore_and_data_dir` 日志明确：`verified with git check-ignore in an isolated temporary repo; source tree is not its own git work tree (source archive/export without .git), real-work-tree cross-check skipped by design`；`TestQA09_RepositoryHygieneAndSecretScan` PASS（`candidates=207 textScanned=197 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33`）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS（debug 日志 749 字节；host/member 均 `backend=dpapi secret store=secrets.dat`，其它文件无明文） |
| 6b | 副本工作目录内：`pwsh -NoProfile -File <workspace>/scripts/go.ps1 test ./tests/ -count=1` | **exit 0**：`ok github.com/game-link/game-link/tests 23.834 s`（总耗时 25.432 s）；全部 `tests` 测试（QA01–QA10、F1/F2/F2b 等 28 个顶层测试函数）在无 `.git` 副本中 PASS |
| 7 | 工作区最终 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09\|TestQA10' -count=1 -v`（23:42:03） | **exit 0**：`ok tests 2.609 s`；`TestQA10` 6/6 子测试 PASS（含真实 git 工作树复核日志 `verified with git check-ignore in an isolated temporary repo and in the source git work tree`）；`TestQA09_RepositoryHygieneAndSecretScan` PASS（`candidates=207 textScanned=197 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33 (all loopback/RFC1918/RFC5737/doc-example/placeholder)`）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS（服务端 debug 日志 749 字节无建房/邀请密钥、载荷、私钥标记；state 仅含邀请哈希元数据；host/member 均 `backend=dpapi secret store=secrets.dat`，分别 1/2 个其它文件无明文；仓库根未出现运行期秘密文件） |
| 8 | Linux 静态/交叉检查：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 下 `scripts/go.ps1 test -c -o .tools/tmp/qa-cross-v011-t6/tests-linux-amd64.test ./tests/`、`scripts/go.ps1 vet ./...`、`scripts/go.ps1 list ... ./client/` | `go test -c` **exit 0**（1.839 s），产出 **14,835,679 字节 ELF64 x86-64**（magic `7F454C46`、class 2、e_machine `0x003E`）测试二进制；`go vet ./...` **exit 0**；`go list ./client`（linux）显示 `GoFiles` 含 `secret_other.go`、`IgnoredGoFiles=[secret_windows.go]`，Windows 下相反（含 `secret_windows.go`、忽略 `secret_other.go`）。临时二进制已清理；**仅证明可编译/通过 vet，未在 Linux 上运行** |
| 9 | `scripts/go.ps1 test -race ./tests/ -run '^$' -count=1`（可用性探测） | **exit 2**：`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`；本机无 gcc/cgo，`-race` 未运行（非测试失败，属环境边界） |

### 12.3 D1–D4 修复状态与本次独立复验

| 缺陷 | 修复要点（由对应任务实施；qa 仅验证/更新测试与报告） | 本次独立复验证据 | 状态 |
|------|------------------------------------------------------------|------------------|------|
| **D1** Docker 默认 443 在非 root + `cap_drop ALL` + host 网络下无法绑定（Linux 实机报告） | `deploy/Dockerfile` 改为 `EXPOSE 8443/udp`、`ARG VERSION=0.1.1`，注释/流程要求 `init --listen 0.0.0.0:8443`（run 与 healthcheck 均读配置，探测 `127.0.0.1:8443`）；`deploy/docker-compose.yml` 删除 `cap_add`/`NET_BIND_SERVICE`，保留 host、user 65532、read_only、cap_drop ALL、no-new-privileges、tmpfs、唯一卷、exec healthcheck、`command ["run"]`；服务端默认版本 0.1.1、CI docker 版本 0.1.1；原生/systemd 仍默认 443 且 `AmbientCapabilities=CAP_NET_BIND_SERVICE` 未改 | `cmd/gamelink-server version` 输出 `0.1.1`；根质量门 `server`/`cmd/gamelink-server` 测试通过；QA10 静态断言全 PASS（见 §12.4）；无 `.git` 副本与工作区 QA09/QA10 均 PASS | **PASS（静态/本机范围）**；真实 Linux Docker 构建/启动、8443/udp 连通与 healthcheck **NOT RUN**，待外部测试机复测 |
| **D2** QA10 在无 `.git` 源码归档中因 `git check-ignore` 返回 128 失败 | `tests/deploy_review_test.go`：不再直接对源码根执行 `check-ignore`；改为在隔离临时 git 仓库复制同一份 `deploy/data/.gitignore` 后验证 6 个应忽略路径、`!.gitignore` 例外及不误伤 `deploy/Dockerfile`；退出码 0/1 区分忽略/未忽略，其它退出码 FAIL；源码根为 git 顶层时额外复核真实工作树 | 无 `.git` 副本 QA10 PASS（仅临时仓库日志）；工作区 QA10 PASS（临时仓库 + 真实工作树日志）；副本中旧式直接 `git check-ignore` 复现 exit 128；工作区先做的 mutation 检查（t4 报告：ARG→0.1.0、EXPOSE→443/udp、cap_add 回加、command 带 `--listen 443` 均 FAIL）证明断言非空转 | **PASS** |
| **D3** QA09 运行期测试在非 Windows 上将测试专用回退 `secrets.json` 误报为明文泄漏 | `tests/repo_security_test.go`：按 `runtime.GOOS` + `Manager.SecretStoreName()` 判定存储后端；Windows 要求 `dpapi` + 必须存在 `secrets.dat`（`GLDPAPI1` 前缀、长度 ≥64、无明文）且禁止 `secrets.json`；非 Windows 要求 `file-test-fallback` + 必须存在 `secrets.json`（0600、`GLFILE1` 魔数、禁止 `secrets.dat`），将其作为测试专用回退容器放行其设计内明文；其它 config/state 文件仍禁止明文与建房密钥前缀；`secrets.json` 纳入仓库禁用文件名/根运行期产物 | Windows 分支实测 PASS：host/member 均 `backend=dpapi`、`secret store=secrets.dat`、其它文件无明文，仓库根无运行期秘密文件；Linux 分支仅代码审查 + `GOOS=linux` 交叉编译 `go test -c`/`go vet ./...` 通过，`go list` 确认 linux 使用 `secret_other.go` | **PASS（Windows 分支）**；Linux 运行分支 **NOT RUN**，待外部测试机按任务书 A3 验证 |
| **D4** 重连回归测试在服务端 Shutdown 返回后仍读旧 `StateOnline/Connected/HostOnline`，立即拨号撞旧会话（测试同步竞态，无产品代码改动） | `client/statemode_regression_test.go` 新增 `waitLeftOldSessionAfterShutdown`：Shutdown 后先等房主与成员进入 `StateReconnecting && !Connected && !HostOnline` 再重启；恢复断言保留 online+Connected+HostOnline+原 `member_id`，并新增 `Revision` 严格大于停机前及房主在线校验 | `-count=10 -v`：20/20 顶层 PASS（10×2 目标测试），Member 3 子轮 ×10 = 30/30 子轮 PASS，0 FAIL；`tests` 包 `-count=2 -shuffle=on` 与根质量门 `client` 包全量均通过；本次未复现原始失败 | **PASS（Windows 本机 10 轮）**；Linux 与 `-race` 下多轮待外部复测 |

### 12.4 敏感信息/仓库卫生与部署静态审查结论（v0.1.1）

- **QA09 仓库卫生与敏感扫描**（工作区 23:42 与无 `.git` 副本 23:40 结果一致）：候选 207 个（194→现 197 个文本 + 8 个二进制 + 2 个扫描器自身/报告文件），覆盖 `README.md`、`docs/*.md`（含新增 `docs/release-v0.1.0.md`、`docs/release-v0.1.1.md`、`docs/server-retest-v0.1.1.md`）、`deploy/Dockerfile`、`deploy/docker-compose.yml`、`.github/workflows/ci.yml`、全部测试与桌面源码/资源。未发现真实格式建房密钥 `glhost_…`、DPAPI 密文、私钥 PEM、真实邀请码（仅允许的文档/测试合成向量恰好 3 处命中）、非示例公网 IPv4（33 个不同 IPv4 均为回环/私网/文档示例/版本号占位）、本机路径或用户名标记；无禁用扩展名/运行态 JSON；8 个 PNG/ICO 二进制未嵌入本机路径或密钥标记。结论：**新文档与新 Docker 8443 模板不含真实服务器、密钥或本机路径，扫描 PASS**。
- **QA09 运行产物**：捕获的服务端 debug 日志 749 字节，不含建房密钥/原始材料/邀请密钥 hex/邀请码/回显载荷/`PRIVATE KEY`/DPAPI/证书标记；state_file 仅含邀请哈希元数据；host/member 数据目录均通过平台化密钥存储断言（Windows DPAPI）；仓库根未出现 `secrets.dat`/`secrets.json`/`state.json`/`server.json` 等运行期文件。
- **QA10 部署静态审查**（PyYAML 6.0.3 实际解析 compose）：Dockerfile 两阶段、19 条逻辑指令、最终 `USER 65532:65532`、`WORKDIR /var/lib/gamelink`、`EXPOSE` 恰为 `8443/udp`、`ARG VERSION` 恰为 `0.1.1`、`VOLUME ["/var/lib/gamelink"]`、exec 形式 ENTRYPOINT/CMD `["run"]`/HEALTHCHECK、生效指令无低端口 443、文档含 `init --listen 0.0.0.0:8443` 与 `127.0.0.1:8443`；compose 单服务，`network_mode: host`、`read_only: true`、`user: 65532:65532`、`cap_drop: [ALL]`、无 `cap_add`/`NET_BIND_SERVICE`（全文与解析后生效 JSON 均禁止）、`security_opt: no-new-privileges:true`、`tmpfs: /tmp:size=1m,mode=1777`、唯一卷 `./data:/var/lib/gamelink`、`command: ["run"]`、healthcheck exec、无 `ports`/`entrypoint`/特权设置、去掉注释的生效指令无 `--listen`/低端口 443；systemd 单元保持原生 443 与 `CAP_NET_BIND_SERVICE` 断言；`deploy/server.example.json` 占位密钥被拒绝、替换为合法公钥后配置可加载且字段正确。Docker CLI 不在本机 PATH，**未构建镜像/未启动容器/未跑 systemd**，以上仅为静态与 PyYAML 解析结论。

### 12.5 未实跑边界与交回外部测试机复测事项（不宣称通过）

- **真实 Linux Docker 8443 启动**：镜像构建、非 root 65532 + `cap_drop ALL` + host 网络下绑定 `8443/udp`、`init --listen 0.0.0.0:8443`、`run` 与 healthcheck 探测 `127.0.0.1:8443`、外部客户端经 8443 连通及可选宿主层 443 重定向（保留源 IP）——**NOT RUN**（本机无 Docker CLI/无 Linux 内核环境），须由外部 Linux 测试机按 `docs/server-retest-v0.1.1.md` 复测；本报告不宣称已通过。
- **Linux 专属测试实际执行**：`server/init_owner_unix_test.go` 等属主/权限测试、D3 的非 Windows `file-test-fallback` 运行分支（`secrets.json` 0600、`GLFILE1`、无 `secrets.dat`）、D4 在 Linux 上的多轮与 `-race` 验证——**NOT RUN**；本机仅做 `GOOS=linux` 交叉编译、`go vet ./...` 与 `go list` 文件集检查（见 §12.2 #8）。
- **`go test -race`**：本机 `-race` 探测 exit 2（`requires cgo`），无 gcc/cgo，**NOT RUN**；须在具备 cgo 工具链的 Linux 测试机运行（任务书 A2）。
- **外部主机 E2E**：真实公网/跨主机客户端互连、NAT/防火墙/云安全组、真实 WebView2 窗口启动/点击/截图、GitHub Actions、代码签名——**NOT RUN**，维持 §10.2/§11 边界。
- 发布集成备注（非 QA 测试失败，供 captain/集成阶段处理）：截至本次快照（23:43），`dist/SHA256SUMS` 仍为 v0.1.0 旧内容（`GameLink.exe` 旧哈希 `e7ce…df90`、`game-link-v0.1.0-source.zip/.tar.gz`），而 `dist/GameLink.exe` 已是与 `desktop/build/bin/GameLink.exe` 一致的新候选（`a456…bb748`）。`docs/release.md` 已说明根 `dist/` 历史归档与旧 `SHA256SUMS` 由集成/冻结阶段替换为 v0.1.1 版本；**在替换并冻结 v0.1.1 源码归档、更新 `SHA256SUMS` 与标签前，不得对外发布源码归档**；冻结后若再有文档/扫描相关文件变化，提交前复跑一次 `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1`（<3 s）。

### 12.6 qa t6 变更与最终复跑说明

- 本次 `t6` 仅追加本节到 `tests/QA-REPORT.md`，**未修改任何实现、部署模板或测试代码**；任务期间工作区已包含 t1–t5 与 t4 的改动（t4 仅改 `tests/deploy_review_test.go`、`tests/repo_security_test.go`，已记录于 §12.2–§12.4）。
- 本节写入后，对最终工作区与最终无 `.git` 副本（更新 QA-REPORT 后）各再次运行 `scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1`，结果见下方最终复跑记录；临时副本、日志与交叉编译产物均存放于仓库外临时目录或 `.tools/tmp`（已清理），未写入仓库。
- **最终复跑记录（23:44:42 开始，本章写入后）**：
  - 无 `.git` 副本（已同步更新后的 `tests/QA-REPORT.md`；仍无 `.git`/`.tools`）：`scripts/go.ps1 test ./tests/ -run 'TestQA09|TestQA10' -count=1 -v` → **exit 0**（`ok tests 2.075 s`，总耗时 3.904 s）：`TestQA10` 全子测试 PASS（`dockerignore_and_data_dir` 为 `isolated temporary repo` 日志）；`TestQA09_RepositoryHygieneAndSecretScan` PASS（`candidates=207 textScanned=197 binaryScanned=8 syntheticInviteVectorHits=3 distinctIPv4Seen=33`）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS（host/member 均 `backend=dpapi secret store=secrets.dat`）。
  - 工作区最终：同命令 → **exit 0**（`ok tests 2.583 s`，总耗时 4.133 s）：`TestQA10` 全子测试 PASS（`dockerignore_and_data_dir` 同时含临时仓库与真实工作树复核日志）；`TestQA09_RepositoryHygieneAndSecretScan` PASS（计数同上：207/197/8/3/33，无任何敏感/路径发现）；`TestQA09_RuntimeArtifactsContainNoKeys` PASS。
