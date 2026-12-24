# Game Link（鸽链）v0.2.0（`gamelink/2`）独立 QA 验证报告

> 角色：独立测试与验证工程师（`qa`，任务 `t6 / qa-v2`）。
> 验证日期：2026-12-24 23:25 – 2026-12-25 00:30（Asia/Shanghai）。
> 范围：仅重写 `tests/`（测试与报告）；**未修改任何实现代码、共享包、桌面端、部署文件或文档**（`tests/QA-REPORT-v0.1.1.md` 为旧报告归档副本）。
> 基线：`docs/protocol.md` v0.2（`gamelink/2`，t1 冻结契约）、`docs/client-v2-api.md`（t3 公开 API）、`docs/protocol-v2-notes.md`、server-v2 / client-v2 / gui-v2-integrate / t9 的交付说明；实现以 `pkg/` + `server/` + `client/` + `desktop/` 当前代码为准。

## 0. 结论

**PASS（Windows 本机可执行范围）**：v0.2.0 的 9 个验收领域全部通过独立 QA 验证；未发现阻断、高或中等级别的实现缺陷。已实跑的边界与未实跑边界在 §5、§6 明确列出，不把未实跑项写成已通过。

- 独立测试套件：**33 个顶层测试**（另有 28 处 `t.Run` 子测试与表驱动用例），全部通过。
- 新 `tests/` 只通过公开 API 验证：`server.New` / `*server.Server`、`client.NewManager` / `*client.Manager`、`pkg/protocol`、`pkg/invite`、`pkg/config`、`pkg/transport`、`cmd/gamelink-client`（由根 `go test ./...` 覆盖）；**不引用实现内部符号、不修改实现**。
- 两类独立客户端驱动：
  1. **原始协议客户端**（`tests/qa_harness_test.go` 内独立实现，基于 `pkg/protocol` 帧/消息与 `quic-go`）——绕过 `client` 包本地预检，直接验证服务端权限/校验顺序/中继流重置码/UDP 逐跳改写；
  2. **真实 `client.Manager` 客户端**（公开 API；经 `Options.FingerprintFunc/DeviceNameFunc/LoopbackBase` 注入合成指纹、设备名与独立回环段）——验证客户端核心、回环映射、TCP/UDP 真实数据面、事件/托盘/关闭后端。
- 质量门：`scripts/check.ps1`（最终代码）exit 0；`tests/ -count=2 -shuffle=on` exit 0；`desktop/scripts/check.ps1` exit 0；桌面 Go 集成测试无缓存复跑通过。

## 1. 交付物

| 文件 | 内容 |
|---|---|
| `tests/doc.go` | 包说明（v0.2 测试地图） |
| `tests/qa_harness_test.go` | 公共夹具：进程内真实 v0.2 服务端环境（临时证书/临时 UDP 端口/可选假时钟/日志缓冲/同状态文件重启）、原始协议控制客户端 + 中继流/UDP 数据报辅助、公开 API 客户端驱动、TCP/UDP 回显/标签后端、等待与错误断言辅助 |
| `tests/qa_permissions_test.go` | 验收 (1) 权限矩阵：服务端强制（原始协议）+ 客户端预检 |
| `tests/qa_invites_test.go` | 验收 (2) 邀请码生命周期/作用域/明文边界/历史上限（原始协议 + 客户端） |
| `tests/qa_fingerprint_test.go` | 验收 (3) 指纹哈希/绑定/唯一/拉黑/跨重启/客户端指纹变化（启动与重连） |
| `tests/qa_persistence_test.go` | 验收 (4) state_file v2 全量持久化/重启恢复/房主离线/接管/仅显式删除（原始协议 + 客户端 + 房主接管 REPLACED） |
| `tests/qa_relay_test.go` | 验收 (5) 多所有者 TCP/UDP 数据面、原始中继拒绝码、原始 UDP 线协议（flow/route 改写、防伪造、锁定静默丢弃、分片透传）、127.0.0.1-only、中继流/UDP flow 上限 |
| `tests/qa_locks_quota_test.go` | 验收 (6) 管理员/房主锁、解锁规则、配额降级/删除恢复、访客保留、托盘不绕过（客户端 + 真实数据面） |
| `tests/qa_profile_tray_test.go` | 验收 (7)(8) 昵称规则/同步/展示、设备名清洗与回退、原始 PROFILE_UPDATE、托盘动态语义/EventTray、`Manager.Close` 幂等并发与释放 |
| `tests/qa_general_test.go` | 验收 (9) 旧版（GLI1/v1 配置/状态/ALPN/HELLO 版本/数据报版本）不兼容、畸形/未知/越界请求、资源上限与限流、无 `.git` 源码副本构建测试 |
| `tests/qa_repo_review_test.go` | 验收 (9)(10) QA09 仓库卫生/敏感扫描/运行期产物防泄漏；QA10 Dockerfile/compose/systemd/示例配置 v2 静态审查与版本元数据一致性 |
| `tests/QA-REPORT-v0.1.1.md` | 旧版报告归档（未修改内容） |
| `tests/QA-REPORT.md` | 本报告 |

旧 v1 测试文件（`harness_test.go`、`client_harness_test.go`、`e2e_*.go`、`sec_*.go`、`repo_security_test.go`、`deploy_review_test.go`、`doc.go` 等）针对已删除的 `Room/Service` 模型，已全部由上述 v2 测试替代。

## 2. 验收结论总览

| # | 验收领域 | 结论 | 主要测试（`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '<名>' -count=1 -v`） |
|---|---|---|---|
| 1 | 权限矩阵（四级角色、管理员边界、房主唯一、成员不能建网、客户端越权拒绝） | **PASS** | `TestQA01_PermissionMatrixServerEnforced`、`TestQA01_ClientSidePrecheckRejects` |
| 2 | 邀请码（每人一张 active、替换/撤销/失效/过期、TTL、全访客、作用域、明文边界、上限 128） | **PASS** | `TestQA02_InviteLifecycleServer`、`TestQA02_ClientInvites` |
| 3 | 设备指纹（哈希/唯一/多网络/永久拉黑跨重启、客户端凭据作废、旧记录留待踢出） | **PASS** | `TestQA03_FingerprintHashFormat`、`TestQA03_FingerprintBindingServer`、`TestQA03_ClientFingerprintBindingChange`、`TestQA03_FingerprintChangedDetectedOnReconnect` |
| 4 | 持久化与房主离线（重启恢复、成员隧道保持、房主重连、接管、仅显式删除） | **PASS** | `TestQA04_PersistenceServer`、`TestQA04_HostDisconnectKeepsNetworkServer`、`TestQA04_ClientHostOfflineRestartAndDelete`、`TestQA04_HostTakeoverAndOpenValidationServer`、`TestQA04_ClientHostTakeoverReplaced` |
| 5 | 多所有者中继（TCP/UDP、大包/分片、所有者离线、跨网络、端口协议唯一、127.0.0.1-only、不可路由、恶意伪造、上限/限流） | **PASS** | `TestQA05_MultiOwnerTCP`、`TestQA05_MultiOwnerUDP`、`TestQA05_RawRelayRejections`、`TestQA05_RawUDPWire`、`TestQA05_LocalTargetOnlyLoopback`、`TestQA05_RelayResourceLimits`、`TestQA09_LimitsResourcesAndRateLimits` |
| 6 | 管理员锁定/配额（锁规则、升级/解锁、配额降级保留最新 2、删除恢复、访客保留、管理员删访客保留、托盘不绕过） | **PASS** | `TestQA06_AdminAndHostLockRulesClient`、`TestQA06_PlayerQuotaDemotionDeletionRecoveryClient`、`TestQA08_TrayToggleAndCloseBackend` |
| 7 | 昵称/设备名（宽度 16、trim、重复、清空回退、全局与实时同步、离线重连同步、设备名清洗/回退、展示规则、邀请者资料） | **PASS** | `TestQA07_NicknameRules`、`TestQA07_NicknameSyncAndDisplay`、`TestQA07_RawProfileUpdate`、`TestQA07_DeviceNameFallbackAndPersistence` |
| 8 | 托盘/关闭后端（动态开关语义、锁定/配额不绕过、EventTray、Close 幂等并发/释放/只读查询、停止/移除仅本地、隐藏不调 Manager；关闭偏好三态/记住/未勾选重复弹窗） | **PASS（后端/逻辑）**；真实托盘/WebView2/OS 关机为人工边界 | `TestQA08_TrayToggleAndCloseBackend`、`TestQA06_*`、`TestQA04_ClientHostOfflineRestartAndDelete`；桌面端 `desktop/scripts/check.ps1` 的 Go/前端逻辑测试 + 静态审查（§4、§6） |
| 9 | 通用质量（根质量门、稳定性 `-count=2 -shuffle=on`、桌面质量门、无 `.git` 副本、QA09/敏感扫描、旧版不兼容、边界/畸形、限流） | **PASS（实跑范围）**；race 不可跑如实标注 | `TestQA09_*`、`TestQA10_DeployStaticReview`、`scripts/check.ps1`、`desktop/scripts/check.ps1` |

## 3. 分项验证记录（断言要点与实测结果）

### 3.1 权限矩阵（验收 1）

**服务端强制（原始协议绕过客户端预检）** —— `TestQA01_PermissionMatrixServerEnforced`（子测试：`guest_denied_everything_privileged`、`player_denied_management_and_others_tunnels`、`admin_boundaries`、`host_authority_and_roles`、`members_cannot_touch_other_networks`）：

- 访客：`TUNNEL_CREATE` / `INVITE_CREATE` / `MEMBER_SET_ROLE`（含改自己）/ `MEMBER_KICK` / `TUNNEL_LOCK` / `TUNNEL_UNLOCK` / 他人隧道的 `TUNNEL_UPDATE` / `TUNNEL_SET_ENABLED` / `TUNNEL_DELETE` / `INVITE_REVOKE`（房主记录）/ `NETWORK_CREATE` / `NETWORK_OPEN` / `NETWORK_DELETE` 全部 `FORBIDDEN`；拒绝后共享快照与 `revision` 逐字段不变（`reflect.DeepEqual`）。访客 `INVITE_LIST` 仅返回自己的记录（当前为空）。
- 玩家：不能管理/踢出成员、不能锁/解锁/启停/改参数/删除他人隧道、不能撤销房主/管理员邀请；同样验证拒绝后快照与 `revision` 不变；玩家可更新自己的资料且仅自己变化。
- 管理员：不能把其他管理员降级/改为访客、不能改自己、不能把玩家/访客提升为管理员、不能设为房主（`BAD_REQUEST`）或角色 0；不能踢其他管理员/自己；`TUNNEL_LOCK` 仅对**玩家**隧道成功（`level=admin`、`actor_role=2`、`actor_id=该管理员`、`enabled` 不变、`online=false`、`locked_at>0`）；不能锁管理员/房主/自己的隧道；不能对他人隧道 `SET_ENABLED`/`UPDATE`/`DELETE`；可删自己的/玩家/访客（保留）隧道；任意管理员可解除 admin 级锁；对 host 级锁的 `LOCK`（覆盖/升级）、`UNLOCK`、`SET_ENABLED(true)` 均被拒（`FORBIDDEN`/`TUNNEL_LOCKED`）；被锁的自有隧道仍可 `UPDATE`/停用/删除；管理员 `INVITE_LIST` 仅含自己 + 当前玩家/访客创建者记录，看不到房主/其他管理员/被踢成员历史；不能撤销范围外记录；可撤销当前玩家记录。
- 房主：可把任意成员在 2/3/4 间调整；角色 1/9、零成员 ID → `BAD_REQUEST`；不存在成员 → `MEMBER_NOT_FOUND`；同角色 no-op 不递增 `revision`；成员列表永不含角色 1/0；成员把自己设为房主 → `BAD_REQUEST`；房主可锁管理员隧道（`level=host`、`actor_role=1`、`actor_id` 全零）；不能锁访客保留隧道（`FORBIDDEN`）、不能启停/改他人隧道（`FORBIDDEN`）；可删任意隧道（含访客保留/管理员）；可解 host 级锁；非房主隧道仍由所有者管理。
- 跨网络/未认证：net1 成员对 net2 的 `NETWORK_GET`/`PROFILE_UPDATE`/`INVITE_LIST`/`INVITE_CREATE`/`TUNNEL_CREATE`/`TUNNEL_SET_ENABLED`/`TUNNEL_DELETE`/`MEMBER_KICK` 全部 `FORBIDDEN`，net2 状态未被修改；房主未绑定 net2 → `NETWORK_NOT_FOUND`；`HELLO` 后未认证的业务请求 → `NOT_AUTHENTICATED`，`PING` 认证前可用。

**客户端侧预检** —— `TestQA01_ClientSidePrecheckRejects`：访客/玩家/管理员经 `client.Manager` 发起越权操作全部被拒且错误码符合协议（`FORBIDDEN` / `NOT_HOST` / `INVITE_TTL_INVALID`），操作后快照与 `revision` 不变；`Permissions` 能力快照逐字段符合角色（访客全 false；玩家仅邀请（TTL `[600]`）/建隧道；管理员无 `CanDeleteNetwork`、TTL 四项；房主含 `CanDeleteNetwork`）；`NetworkStatus` 细粒度辅助（`CanManageMember/CanKickMember/CanLockTunnel` 等）与服务端规则一致。

### 3.2 邀请码（验收 2）

**服务端（原始协议）** —— `TestQA02_InviteLifecycleServer`：

- 房主首次创建：`inviter_type=host`、零 `inviter_id`、`inviter_role=1`、TTL 0 → `expires_at=0`；替换后旧记录 `replaced/replaced/invalidated_at>0`，旧密钥加入 `INVITE_INVALID`，新密钥加入为**访客**；同一邀请者 host 的 active 恒为 1。
- TTL：房主 `{600,1,3600,86399,172800,-1}` 全部 `INVITE_TTL_INVALID`；零 `key_hash` → `BAD_REQUEST`；重复使用**任何已有记录**（含终态）的 `key_hash` → `INVITE_CONFLICT`。管理员 `0/86400/259200/604800` 均成功且 `expires_at=created_at+ttl`，`600` → `INVITE_TTL_INVALID`；管理员邀请加入为访客。玩家仅 `600` 成功，`0/1/601/86400/259200/604800/-5` 全部 `INVITE_TTL_INVALID`；玩家邀请加入为访客。访客 `INVITE_CREATE` → `FORBIDDEN`（即使缺字段）。
- 角色变更：管理员降玩家 → 其长期码 `invalid/role_changed`，旧码加入 `INVITE_INVALID`；降级后以玩家身份创建 600 秒码成功（`inviter_role=3`），再升管理员 → 再次 `invalid/role_changed`；同角色 no-op 不失效；玩家降访客 → `invalid/role_changed`，降访客后创建邀请 `FORBIDDEN`。
- 踢出：被踢者所有 active 码 → `invalid/inviter_removed`，旧码加入 `INVITE_INVALID`；经其邀请码已加入的成员不受影响且仍为访客；被踢者的连接收 `EVENT_KICKED`（在指纹测试中同时断言事件字段与关闭码 `ConnErrKicked`）。
- 列表/撤销作用域：房主看到全部（含被踢历史）；管理员 A 只看到自己（含 replaced 历史）+ 当前玩家/访客成员记录；管理员 B 看不到 A；玩家只看到自己的所有状态记录；访客为空；排序 `(created_at ASC, invite_id ASC)` 逐项核对。拒绝越权撤销（管理员撤房主/其他管理员/被踢历史 → `FORBIDDEN`；玩家/访客撤他人 → `FORBIDDEN`）；本人撤销成功 → `revoked`，再次撤销 `INVITE_NOT_ACTIVE`；管理员撤销当前玩家记录成功；房主撤销管理员记录成功；未知 invite → `INVITE_NOT_FOUND`，零 ID → `BAD_REQUEST`；玩家降访客后其历史对管理员仍可见、被踢后管理员不可见而房主仍可见。
- 明文边界：所有服务端→客户端控制帧（响应 + `EVENT_INVITE_STATE` + 历史，按客户端累计记录）中不含任何邀请密钥明文（大小写）或 `key_hash`；`state_file` 只含 `key_hash`、不含明文密钥。
- 过期（假时钟）：`created_at+ttl` 计算正确；到期后派生 `expired/expired/invalidated_at=expires_at`；加入 → `INVITE_EXPIRED`；过期但存储 active 的记录被新码替换 → `replaced`（旧码 `INVITE_INVALID`）；过期存储 active 记录可撤销 → `revoked`，再撤销 `INVITE_NOT_ACTIVE`；玩家 600 秒码到期同样派生 `expired`。
- 历史 128：连续创建 133 条 → 列表与持久化状态均为 128 条，active 恒为 1 且最新 active 保留，被淘汰的 5 条均为终态；再创建仍 128。混合邀请者：管理员/玩家各持 active 后房主再连续创建 → 128 条中 **3 张 active 全部保留**，只淘汰终态（永不淘汰 active）。

**客户端（`client.Manager`）** —— `TestQA02_ClientInvites`：

- 房主 `GenerateInvite`：`GLI2-` 文本、`TTL=0`、`NeverExpires`、`ExpiresAt=0`、`InviteID/InviterType/InviterRole` 正确；解码后 `NetworkID/ServerAddress/CertFingerprint/ExpiresAt` 与服务器一致；`CurrentInvite`/`Status.OwnInvite` 同步。
- 替换：新码 `Code/InviteID` 不同、`ExpiresAt=CreatedAt+86400` 且与解码一致；旧码导入 → `INVITE_INVALID` 且不在本地创建档案；房主 `Invites` 缓存出现 `replaced` + `active`，`CurrentInvite` 指向新码；新码加入 → 访客、无 `OwnInvite`。
- 访客 `GenerateInvite`/`RefreshInvite` → `FORBIDDEN`，无 `CurrentInvite`。
- 撤销：`RevokeInvite` 返回 `revoked/revoked`；`CurrentInvite` 变 false、`Status.OwnInvite` 清除；旧码导入 `INVITE_INVALID`；重复撤销 `INVITE_NOT_ACTIVE`。
- 管理员：7 日码成功、600 → `INVITE_TTL_INVALID`；邀请加入为访客；可见缓存无房主记录；可撤销当前玩家记录；降玩家后原长期码 `invalid/role_changed`、本地 `OwnInvite/CurrentInvite` 清除、旧码 `INVITE_INVALID`；降玩家后创建 600 码成功且邀请加入为访客。
- 玩家：`0/86400/259200/604800/601` 全部客户端预检 `INVITE_TTL_INVALID`；600 码结果字段正确；`RefreshInvite` 生成新码且仍 600；`Invites` 缓存仅含自己；撤销他人记录 `FORBIDDEN`。
- 踢出：目标客户端终态 `KICKED`，`CurrentInvite` 清除；旧码导入 `INVITE_INVALID`；房主缓存出现 `invalid/inviter_removed` 历史。
- 明文边界（Windows 实测）：房主/管理员/玩家/访客数据目录中 `config.json`、`state.json` 逐字节不含任何邀请码/密钥/哈希/字段名；`secrets.dat` 均为 `GLDPAPI2` 前缀密文且不含明文。非 Windows 测试回退容器按设计跳过（规则见 QA09 说明）。

### 3.3 设备指纹（验收 3）

- `TestQA03_FingerprintHashFormat`：`HashDeviceFingerprint("gamelink-test/machine-guid","00112233-4455-6677-8899-aabbccddeeff")` = 协议 §10.6 已知向量 `1751e6f2…ff5db`；输出 64 位小写 hex；不含原始分量子串；分量顺序/数量不同 → 不同哈希；`client.FingerprintHash()` 只返回哈希；客户端 `config.json` 不含原始分量。
- `TestQA03_FingerprintBindingServer`（原始协议）：同网络同指纹（新邀请码 + 新设备种子）→ `FINGERPRINT_IN_USE`；离线成员仍占用指纹（断开后仍 `FINGERPRINT_IN_USE`）；不同指纹同一有效邀请码可加入；同指纹在**另一网络**可独立加入（成员 ID 不同）；`MEMBER_RESUME`：指纹不符 → `FINGERPRINT_MISMATCH`、签名错误 → `UNAUTHORIZED`、成员不存在 → `MEMBER_NOT_FOUND`、网络不存在 → `NETWORK_NOT_FOUND`；新连接接管在线成员 → 旧连接收 `EVENT_GOING_AWAY{reason:"replaced"}` 并 `ConnErrGoingAway`，成员保持在线、旧连接关闭后不置离线、跨秒后 `revision` 递增；房主收到的所有控制帧不含成员指纹哈希/设备公钥/私有字段名；踢出在线成员 → `EVENT_KICKED` 字段正确 + `ConnErrKicked`，成员移除；被踢指纹用**新邀请码/新种子**加入 → `DEVICE_BANNED`，无效邀请密钥也先报 `DEVICE_BANNED`，`MEMBER_RESUME` 旧成员 → `DEVICE_BANNED`；另一新指纹用同一邀请码可加入；持久化 ban 记录含 `fingerprint_hash/former_member_id/reason=kicked/banned_at`；`state_file` 不含原始指纹来源分量；**服务端重启后**被拉黑指纹仍 `DEVICE_BANNED`（加入与恢复均拒），未拉黑成员可凭原指纹+签名恢复，被拉黑指纹在另一网络仍可加入（按网络隔离）。
- `TestQA03_ClientFingerprintBindingChange`（真实 `Manager`）：`config.json` 缓存绑定指纹哈希与成员 ID、不含原始分量；同网络同指纹第二实例导入新码 → `FINGERPRINT_IN_USE` 且不创建本地档案/不持久化网络；不同指纹可加入；同一客户端加入第二网络 → 独立成员 ID/独立回环 IP；仅从 net1 踢出 → 该客户端 net1 终态 `KICKED`、本地身份（`MyRole/MyMemberID/OwnInvite`）作废，net2 仍在线；被踢指纹在 net1 新码 → `DEVICE_BANNED`，不同指纹可加入；客户端重启（同指纹、同数据目录）→ `MEMBER_RESUME` 恢复同一成员 ID/角色，net1 的 `KICKED` 终态持久化且 `StartNetwork` → `NEEDS_INVITE`；**指纹变化 + 重启** → 启动即终态 `FINGERPRINT_CHANGED`、`MyRole=0/MyMemberID=""`、`Connected=false`、`StartNetwork` 与 `ConnectNetwork` 均 `NEEDS_INVITE`；本地 `config.json` 清除旧成员 ID 与旧指纹哈希；旧服务端记录保留并离线；房主踢出旧记录后，新指纹 + 新邀请码由同一客户端重新加入 → 新成员 ID、在线；旧指纹用同一新码从另一实例加入 → `DEVICE_BANNED`；数据目录任何文件不含原始指纹分量。
- `TestQA03_FingerprintChangedDetectedOnReconnect`：运行中成员 `StopNetwork` 后本机指纹变化（进程不重启）→ `StartNetwork` 立即进入终态 `FINGERPRINT_CHANGED`，身份作废，旧服务端记录离线保留；把指纹改回原值也不会恢复旧身份（`NEEDS_INVITE`）；房主踢出旧记录后新指纹可重新加入。

### 3.4 持久化与房主离线（验收 4）

- `TestQA04_PersistenceServer`（原始协议 + 真实 `state_file`）：构造 房主 1 条 + 管理员 2 条（TCP/UDP）+ 玩家 3 条（管理员阶段创建后降玩家：最新 2 条在线且 `quota_disabled=false`，最早 1 条 `quota_disabled=true`、`enabled=true`、离线）+ 房主锁玩家 1 条（`host` 级）+ 访客保留 1 条（先玩家建隧道再降访客：`guest_retained=true/enabled=false/quota_disabled=false/offline`）+ 邀请（房主 active、管理员 replaced+active、玩家 600 active、被踢成员 `invalid/inviter_removed`）+ 房主昵称；逐项断言 `ServerState` v2 持久化内容：`version=2`、`revision`、宿主资料/昵称、成员角色、封禁指纹、邀请 ID 集合；持久化隧道 `online` 均为 false；锁/配额/访客标记保留；状态文件含 `key_hash`、无明文邀请密钥/原始指纹分量。`env.restart()`（同一状态文件/端口/证书）后：房主 `HOST_AUTH+NETWORK_OPEN` → 宿主资料/昵称/成员角色/成员离线恢复，房主隧道恢复在线，成员隧道离线，锁/配额/访客标记原样；管理员/玩家/访客以原种子+指纹 `MEMBER_RESUME` → 各自隧道可路由状态与重启前一致；邀请：被替换码/被踢码 → `INVITE_INVALID`，被拉黑指纹 → `DEVICE_BANNED`，房主/管理员/玩家三张 active 码仍可加入为访客；`NETWORK_DELETE` 后状态文件无该网络，同一 `network_id` 可重建全新网络（`revision=1`、空成员/隧道/邀请），旧被拉黑指纹在新网络中可正常加入（封禁随网络删除清除）。
- `TestQA04_HostDisconnectKeepsNetworkServer`：房主连接断开 → 成员视角 `host.online=false`、房主隧道离线、管理员/玩家自有隧道仍在线、`revision` 增长；状态文件仍含网络与 3 条隧道、2 名成员、宿主资料；房主离线期间成员创建的邀请仍可加入（新访客看到 `host.online=false`）；房主新连接 `NETWORK_OPEN` → 宿主在线、房主隧道恢复，3 名成员全部保留且在线，成员连接无需重连。
- `TestQA04_ClientHostOfflineRestartAndDelete`（真实客户端 + TCP/UDP 回显）：房主/管理员（TCP+UDP）/玩家（TCP+UDP）共 5 条隧道，基线访客与房主作为请求者访问；**房主真实 `Close()`** → 访客/管理员/玩家保持 `online` 且 `HostOnline=false`；房主隧道映射撤销、连接失败、不触达房主本机回显后端；管理员/玩家隧道 TCP 与 UDP（含分片）仍可用；房主同目录重启并 `StartNetwork` → 在线、成员无需重新加入、房主隧道恢复并回显；**服务端 `env.restart()`** → 4 个客户端全部自动重连（房主 `NETWORK_OPEN` + 对账本地登记、成员 `MEMBER_RESUME`），角色保持，5 条隧道（含 UDP）全部恢复在线且数据面回显正确，房主快照无重复/丢失隧道；管理员 `StopNetwork` → 仅其记录离线（保留）、隧道离线且 `enabled` 保留、访客映射撤销；`StartNetwork` 后以同一 MemberID 恢复、TCP+UDP 回显恢复；新成员 `RemoveNetwork` → 仅本地档案移除，远端成员记录保留离线、网络/隧道不受影响（房主再踢出后移除）；房主 `DeleteHostNetwork` → 管理员/玩家/访客三者均终态 `NETWORK_DELETED`、房主本地状态移除、状态文件无该网络 ID、访客再次 `StartNetwork` 需新邀请（`NEEDS_INVITE`/`NETWORK_NOT_FOUND`）。
- `TestQA04_HostTakeoverAndOpenValidationServer`：第二房主连接 `NETWORK_OPEN` 同一网络 → 改名/新宿主资料生效、`host.online` 保持 true、成员保持在线、房主隧道在线；旧连接收 `EVENT_GOING_AWAY{replaced}` 并 `ConnErrGoingAway`，旧连接上活动请求者流以 `RelayErrOwnerOffline` 重置；新请求流由新宿主接受并收发；未重新 `OPEN` 的房主连接访问该网络 → `NETWORK_NOT_FOUND`；`NETWORK_OPEN` 非法设备名/名称/昵称/零网络 ID → `BAD_REQUEST`，不存在网络 → `NETWORK_NOT_FOUND`，失败不改状态。多网络接管：旧房主同一连接管理 A、B，第二房主仅接管 A → 旧连接**不关闭、不收 GOING_AWAY**，仍可管理 B 并接受 B 的新流；对 A 的 `NETWORK_GET/DELETE` → `NETWORK_NOT_FOUND`；新宿主仅管理 A，对 B → `NETWORK_NOT_FOUND`；成员视角 A 的宿主资料更新、B 不变。
- `TestQA04_ClientHostTakeoverReplaced`（真实客户端接管）：第二实例使用复制的房主数据目录（配置 + DPAPI 密钥 + 本地状态，同建房密钥/网络档案）`StartNetwork` 同一网络 → 以新设备名成为在线房主；原房主客户端进入终态 `REPLACED`（`Terminal=true, State=error, Connected=false`），700ms 观察窗口内不自动重连/抢回；访客保持在线并看到新宿主设备名、`host.online=true`；新宿主接管房主自有隧道后访客仍可回显；新宿主 `StopNetwork` → 访客见房主离线，原房主仍保持 `REPLACED`；新宿主重新 `StartNetwork` 后恢复在线与回显，证明停止/隐藏不删除网络。

### 3.5 多所有者中继（验收 5）

- `TestQA05_MultiOwnerTCP`（真实客户端）：host/admin/player 各自 TCP 隧道可被访客访问；管理员/玩家/房主各自作为请求者访问非自有隧道（房主→管理员/玩家，管理员→房主/玩家，玩家→房主/管理员）逐条回显并校验绑定 banner；三方所有者对**自有**隧道均未建立回环映射（连接失败）；访客到管理员隧道同一连接多轮往返 + 64 KiB + 200 KiB 载荷逐字节回显；`CloseWrite` 半关闭后请求者读到 EOF（FIN 传播）；管理员隧道本机目标缺失 → 请求者写入/读取失败且 `RelayErrors` 记录 `LOCAL_CONNECT_FAILED`（`protocol.RelayErrLocalConnectFailed`），删除后映射撤销；管理员停用自有隧道 → 访客映射撤销/不可连接，重新启用恢复；管理员真实退出 → 映射撤销、房主/玩家隧道不受影响，重启恢复在线与回显。
- `TestQA05_MultiOwnerUDP`（真实客户端）：host/admin/player 的 UDP 隧道被访客及房主/管理员/玩家互访（回包带各自后端前缀，证明路由到正确所有者后端）；同一本地 UDP flow 连续 3 条消息 + 两个并发 flow 交错收发；3000 字节与 5000 字节载荷双向分片/重组并逐字节校验（管理员与玩家后端），4000 字节经房主后端；管理员停用 UDP 隧道 → 映射撤销、无回复、管理员本机回显后端命中数不增，启用后恢复；管理员离线 → 无回复且后端不触达、玩家/房主 UDP 隧道仍可用、重启恢复；同一房主客户端加入第二网络后，net1 访客快照不含 net2 隧道，向 `net1Loopback:ext2` 发送无回复且 net2 后端命中数不增；访客加入 net2 后经 net2 的回环地址访问该隧道成功。
- `TestQA05_RawRelayRejections`（原始协议直接打开中继流，验证服务端重置码）：访客/玩家/管理员→房主隧道、访客/管理员→玩家隧道、房主→玩家隧道的正常双向交换；自有隧道 → `FORBIDDEN`（且对自有 UDP 隧道用 tcp 前导 → `SERVICE_NOT_FOUND`，验证顺序 3 先于 4）；非法 JSON/协议 "udp"/非 `STREAM_HELLO` 帧/超长前导 → `PROTOCOL_ERROR`；未知 service、tcp 请求 UDP 隧道 → `SERVICE_NOT_FOUND`；跨网络（不存在网络与真实存在的 net2 隧道）→ `FORBIDDEN`，net2 所有者未收到流、net2 状态不变；所有者停用 → `TUNNEL_DISABLED`；管理员锁 → `TUNNEL_LOCKED`（锁 + 停用时仍 `TUNNEL_LOCKED`，协议不符仍先 `SERVICE_NOT_FOUND`）；房主解 admin 级锁后停用 → `TUNNEL_DISABLED`，启用后可交换；管理员阶段 3 条降玩家后 `quota_disabled` 者 → `QUOTA_DISABLED`，免配额在线者正常；访客保留隧道 → `GUEST_RETAINED`（访客请求自有保留隧道先 `FORBIDDEN`）；所有者离线 → `OWNER_OFFLINE`；房主离线 → 房主隧道 `OWNER_OFFLINE`，玩家恢复后成员间隧道仍可交换。各拒绝场景均断言目标所有者未收到服务端发起的流。
- `TestQA05_RawUDPWire`（原始协议直接发送/接收 QUIC DATAGRAM）：成员 A（flow 101/msg 1）与成员 B（flow 202/msg 5）分别向房主 UDP 隧道发送 → 房主收到的 `flow_id` 为服务器分配的非零 route（A/B 不同且均 ≠ 原 flow）；房主按 route 回复 → A 收到原 flow 101、B 收到原 flow 202（逐跳改写正确）。伪造 B 的 route：A 发送 `flow_id=routeB` → 服务端按请求者处理改写为新 route（≠routeA/routeB），不会冒充 B；房主回复 routeB 只到 B，A 收不到。B 向自有 UDP 隧道发送 → 服务端静默丢弃（B 收不到）。A 用另一 `network_id` 发送 → 静默丢弃（房主收不到）。管理员锁 B 的 UDP 隧道 → A 作为请求者发送被静默丢弃（B 收不到）；解锁后 A→B、B→A 路由与回程改写正常。3000 字节载荷由 A 分片发送 → 房主收到全部 3 片，`msg_id=7`、`frag_count=3`、`frag_index` 0..2、三片同一新 route（≠505），按片重组等于原文。
- `TestQA05_LocalTargetOnlyLoopback`：在 `127.0.0.2` 上启动 TCP 金丝雀；管理员隧道 `local_port` 指向该端口；访客经中继连接失败、`RelayErrors` 记录 `LOCAL_CONNECT_FAILED`、金丝雀命中数为 0 → 所有者只拨号 `127.0.0.1:<local_port>`。
- 端口协议唯一与网络总上限：`TestQA01_PermissionMatrixServerEnforced` 中同端口不同协议可共存；`TestQA09_LimitsResourcesAndRateLimits/advertised_limits_and_resource_caps` 中同 `(tcp,外端口)` → `PORT_CONFLICT`，`(udp,同外端口)` 允许，`local_port` 可重复；`service_id` 重复 → `TUNNEL_EXISTS`（先于上限/配额）；资源上限与中继并发/flow 上限见 §3.9。
- 限流/大小：控制请求令牌桶（2 req/s）在连续 40 次 PING 内触发 `RATE_LIMITED`（带 `retry_after_ms`）并在持续滥用后以 `ConnErrRateLimited` 关闭；认证前载荷 > 4096、认证后 > 131072 → `ConnErrProtocolError`；数据报头 v1/flags/kind/flow_id=0/超长 chunk → `ErrInvalidDatagram`；`FragmentUDP` 拒绝 > 65507 字节载荷与非法 `max_datagram_size`，1160 字节分片在 1200 上限下恰为 1 个 1200 字节包；`TestQA05_RelayResourceLimits`：`max_relay_streams_per_conn=2` 时同一请求者第 3 条流 → `TOO_MANY_STREAMS` 且所有者不收到流；`max_relay_streams_per_owner=3` 时另一请求者第 2 条（总第 4 条）→ `TOO_MANY_STREAMS`，既有流仍可传输，取消释放后容量可复用；`max_udp_flows_per_conn=1` 时第二条本地 flow 被静默丢弃，已有 flow 仍可继续收发。

### 3.6 管理员锁定/配额（验收 6）

- `TestQA06_AdminAndHostLockRulesClient`（真实客户端 + 数据面）：管理员锁玩家隧道 → 玩家客户端快照 `lock.level=admin, actor_id=管理员, enabled=true, online=false`；访客映射撤销、连接失败；所有者 `SetTunnelEnabled(true)` 两次均 `TUNNEL_LOCKED`；所有者可在锁下停用（`enabled=false`、锁保留、离线）；管理员对他人隧道 `SET_ENABLED` → `FORBIDDEN`；另一管理员解锁成功且 `enabled=false` 不自动恢复；所有者重新启用后在线并恢复回显。管理员锁另一管理员/房主/自己的隧道均 `FORBIDDEN`。房主锁管理员隧道 → `lock.level=host, actor_role=1, actor_id` 零、`enabled=true, online=false`；映射撤销；管理员所有者启用 → `TUNNEL_LOCKED`，管理员（含另一管理员）解锁/再次锁定 → `FORBIDDEN`；管理员可在锁下停用自己的隧道；房主解锁后 `enabled=false` 保持离线，管理员启用后在线回显。访客保留：访客提升玩家建隧道（管理员作为请求者可访问），降回访客 → `guest_retained=true/enabled=false/online=false/quota_disabled=false`，请求者映射撤销；访客 `SetTunnelEnabled(true/false)`、`UpdateTunnel` 均 `TUNNEL_RETAINED`；访客托盘状态 `CanToggle=false/Action=none/OwnTunnelCount=1`，`ToggleAllTunnels` 为 no-op 且不发送请求；房主/管理员不能锁访客保留隧道（`FORBIDDEN`）；管理员可删除访客保留隧道并即时从双方快照消失；访客也可删除自有保留隧道。
- `TestQA06_PlayerQuotaDemotionDeletionRecoveryClient`（真实客户端，跨秒创建保证排序确定）：管理员阶段 3 条隧道全部在线且无配额禁用；降玩家后：最旧 `quota_disabled=true, enabled=true, online=false`，最新 2 条在线且无配额标记；访客到最旧隧道映射撤销、到最新 2 条仍可回显；玩家启用超额隧道 → `QUOTA_EXCEEDED`，创建第 4 条 → `QUOTA_EXCEEDED`。托盘：初始 `EnabledCount=3/OwnTunnelCount=3/WillDisable=true/Action=disable/Label=关闭所有隧道`；一次切换对 3 条 `enabled=true` 的非保留自有隧道（含配额禁用但 enabled=true 的旧超额者）全部停用成功（`Succeeded=3`）；随后 `EnabledCount=0/EligibleCount=2`，再切换 → 最新 2 条启用 `ok`，超额隧道 `skipped/QUOTA_EXCEEDED`（绝不被启用，`enabled=false` 保持）；管理员锁定一条免配额隧道 → 离线但 `quota_disabled=false`，旧超额者仍 `quota_disabled=true`，玩家启用超额者仍 `QUOTA_EXCEEDED`；删除最新第 3 条 → 剩余 2 条，旧超额者 `quota_disabled` 清除（因托盘已将其 `enabled=false`，保持停用，需所有者显式启用）；所有者重新启用成功、在线并可回显；管理员解锁被锁隧道 → `enabled=true` 自动恢复在线与回显；最后再现“管理员建 3 条（全 enabled）→ 降玩家（最旧超额、`enabled` 保留 true）→ 删除最新一条 → 最旧者自动恢复 `quota_disabled=false/online=true` 并回显”，同时验证所有者未变。
- 访客保留与托盘不绕过的额外场景见 3.8。

### 3.7 昵称/设备名（验收 7）

- `TestQA07_NicknameRules`：`NormalizeNickname` 裁剪首尾 Unicode 空白（空格/Tab/全角空格/NBSP/换行）；宽度：ASCII 3、CJK 4、全角 4、emoji 4、`👨‍👩‍👧‍👦=2`、`👩‍💻=2`、`❤️=2`、`1️⃣=2`、`🇨🇳=2`、`🇨🇳🇺🇸=4`、`e+组合=1`、混合 `AB汉字😀😀 = 2+4+4`。合法：空、16 ASCII、8 汉字、8 全角、8 emoji、混合 16 列、家庭 emoji×2、`©️`、`1️⃣2️⃣`、1 列 + 63 组合符（127 字节）；非法：17 ASCII、9 汉字/全角/emoji、混合 17 列、NUL/BEL/换行、零宽空格/BOM 格式字符、1 列 + 64 组合符（129 字节超限）、非法 UTF-8。
- `TestQA07_NicknameSyncAndDisplay`：初始无昵称、设备名为注入的只读设备名并出现在快照；房主 `SetNickname("  房主大大  ")` 返回规范化值并保存，设备名不变；房主快照及管理员/玩家/访客快照 `host.nickname` 实时更新、`host.device_name` 保持；5 种非法昵称 → `INVALID_NICKNAME`（带中文消息），旧值不变、快照与 `revision` 不变；管理员使用与房主相同昵称成功（重复允许）并同步到房主快照；8 个 emoji 合法；玩家设 CJK 同步后清空 → 快照 `nickname=""`、`device_name` 只读不变，展示回退设备名（`primary=device_name, secondary=""`）；房主昵称为主时 `primary=昵称, secondary=device_name`；清空房主昵称 → 所有客户端回退设备名；成员加入第二网络后一次 `SetNickname("访客昵称")` → 房主在 net1 与 net2 的快照中该成员两个不同 MemberID 的昵称均为“访客昵称”；管理员 `StopNetwork` 后离线改名 → 服务端快照暂不更新，重连后自动同步新昵称且 `online=true`；邀请者展示（房主视角）：管理员邀请 `InviterProfile` 返回 `(device_name=AdminDevPC, nickname=离线改名, exists=true)`，房主邀请返回当前 `(HostPC-QA, 房主大大, true)`；访客 `Invites` 不泄漏房主/管理员记录；管理员被踢后其历史记录仍对房主可见但 `InviterProfile` 的 `exists=false` 且资料为空；隧道所有者：房主隧道 `TunnelOwnerRole=host` 显示房主昵称/设备名，玩家隧道 `TunnelOwnerRole=player` 且空昵称回退设备名 `PlayerDevPC`；`config.json` 持久化全局昵称；房主同目录重启后 `Nickname()/DeviceName()` 恢复，重新上线后成员快照恢复宿主昵称。
- `TestQA07_RawProfileUpdate`：房主 `PROFILE_UPDATE` 规范化昵称；非空 `device_name` 更新宿主展示字段、空串保持；无变化 no-op 不递增 `revision`；非法昵称（17 ASCII、零宽空格）/非法设备名（控制字符/仅空白）→ `BAD_REQUEST` 且 `revision`/资料不变；清空昵称；成员资料同样规范化、空 `device_name` 保持、显式更新设备名、非法值 `BAD_REQUEST`、清空昵称；成员更新不影响房主资料；仅 `HOST_AUTH` 未 `OPEN` 的房主 `PROFILE_UPDATE` → `NETWORK_NOT_FOUND`。
- `TestQA07_DeviceNameFallbackAndPersistence`：`DeviceNameFunc` 返回仅控制字符/空白 → 回退 `Windows-PC-<4 hex>`（合法名称）；重启后仍采集失败 → 同一回退名（持久化稳定）；采集返回带控制字符与首尾空白的名称 → 清洗为 `MyGame PC`；超长 180 字节中文名 → 截断到 ≤96 字节的合法 UTF-8；非 UTF-8 输入 → 回退 `Windows-PC-xxxx`。

### 3.8 托盘/关闭后端（验收 8）

- `TestQA08_TrayToggleAndCloseBackend`（真实客户端）：
  - 房主在 net1 建 2 条 + net2 建 1 条 TCP 隧道 → `TunnelSwitchState` 跨网络聚合 `OwnTunnelCount=3, EnabledCount=3, Action=disable, Label=关闭所有隧道, CanToggle=true`；`ToggleAllTunnels` → `Action=disabled, Succeeded=3, Failed=0, Skipped=0`，逐项 `ok/disabled` 并覆盖两个网络；停用后 `res.Tray.Action=enable, EligibleCount=3, Label=开启所有隧道`；订阅通道收到 `EventTray`（`Tray.Action=enable, WillDisable=false, EnabledCount=0, EligibleCount=3`）；三条隧道 `enabled=false/offline`，访客到 net1 两条映射撤销、无监听；再次切换 → `enabled`、3 条 `ok`、`res.Tray` 恢复 disable 文案；收到 `EventTray`（`Action=disable, WillDisable=true`）；访客回显恢复、net2 隧道在线。
  - 管理员（2 条自有隧道，其中 a2 被房主 host 级锁定）：`EnabledCount=2, OwnTunnelCount=2`（不计房主隧道）→ 切换停用：`Succeeded=2`（被锁的也可停用，锁保留）；停用后 `EligibleCount=1`；再切换 → a1 `ok/enabled` 在线回显，a2 `skipped/TUNNEL_LOCKED`（带消息，动作标 enabled 但未发送请求），等待后 a2 仍 `enabled=false, online=false, lock!=nil`；收到 `EventTray`（`WillDisable=true, EnabledCount=1`）；房主再锁 a1 并切换停用 a1 → `Succeeded=1, Skipped=1`；随后两条均“停用+被锁” → `CanToggle=false, Action=none, EligibleCount=0, Label=""`，`ToggleAllTunnels` 为 no-op（0 项）；房主 3 条仍启用在线、房主托盘只统计自己的 3 条。
  - `Manager.Close`：3 个 goroutine 并发调用 + 再次调用均返回 nil（幂等/并发安全）；Close 后 `Statuses/TunnelSwitchState/DeviceName/Nickname` 仍可调用；`StartNetwork/GenerateInvite/ToggleAllTunnels/CreateTunnel` 均返回 `CLOSED`；访客的回环监听全部关闭（连接失败）；远端成员记录保留（离线）、房主/管理员隧道状态不变（`h1/h2` 仍启用在线，被管理员停用+锁定的 a1 保持原样）。
- `Stop/Remove/Delete` 语义见 §3.4（`TestQA04_ClientHostOfflineRestartAndDelete`）：`StopNetwork`/`RemoveNetwork`/`Close` 仅本地；只有 `DeleteHostNetwork` 发送 `NETWORK_DELETE` 并使成员终态 `NETWORK_DELETED`。
- 桌面关闭偏好/托盘逻辑（由 `desktop/scripts/check.ps1` 实跑 + 独立静态审查确认，非 QA 自写测试）：
  - `desktop/shell/close.go`：三态 `ask/tray/quit`，未知/空值归一为 `ask`；`HandleWindowClose`：显式退出或 OS 关机 → 放行；`ask→Ask`、`tray→HideTray`、`quit→置位真实退出并 AllowClose`；`ResolveAsk(action, remember)` 仅 `remember=true` 时改写偏好；`OnOSShutdown` 后一律放行。
  - `desktop/app.go`：`OnBeforeClose` 对 `Ask` 仅发前端事件并阻止关闭（不退出、不关闭 backend），`HideTray` 只 `runtime.WindowHide` 并阻止关闭（不调用 `Manager.Close`），其余放行；`shutdown` 才停止托盘/关机监听并 `backend.Close()`；`SetCloseBehavior` 先 `SaveDesktopPrefs` 再更新状态机；`ResolveClose` 在 `Remember=true` 时先持久化选择，再隐藏或 `runtime.Quit`；`SetCloseBehavior` 校验仅 `ask/tray/quit`。
  - `desktop/frontend/src/components/CloseBehaviorDialog.tsx`：默认焦点“最小化到托盘”（`data-autofocus` primary 按钮）、Esc/关闭映射为 `choose('tray')`（安全最小化）、每次关闭请求重置 `remember=false`（`requestKey` effect），未勾选传 `remember=false`、勾选才持久化记住；前端测试 `app.test.tsx` 覆盖“默认未勾选/Esc=最小化/第二次仍弹窗/勾选记住为直接退出或托盘”。
  - 实跑证据：`desktop/scripts/check.ps1` 中 vitest 7 文件 67 用例通过（含上述关闭行为与托盘菜单用例）；无缓存复跑 Go 测试 `desktop`（`TestDesktopIntegrationV2FullFlow` 1.49s、`TestDesktopIntegrationV2CloseReleaseAndRestart` 0.26s、`TestTrayStateFromBootstrap`、`TestTrayControllerAppliesLatestStateWhenReady`、`TestAppTrayToggleBridge`、`TestAppCloseBehaviorPersistenceAndBootstrapOverlay`、`TestAppAutoConnectPreferencePersistence` 等全部 PASS）与 `desktop/shell`（`TestCloseController*`、`TestDesktopPrefs*`、`TestTrayMenu*` 等）全部 PASS。

### 3.9 通用质量（验收 9）与部署静态审查（验收 10）

- **旧版不兼容** —— `TestQA09_OldVersionIncompatible`：协议版本常量 `ProtocolVersion=2/ALPN=gamelink/2/DatagramVersion=2`、`ConfigVersion=2/StateVersion=2`、`client.ClientVersion=2.0.0`；GLI1 合成旧码 → `ErrUnsupportedVersion`，其它非 GLI2 文本 → unsupported/malformed，合法 GLI2 向量可解码、篡改校验和 → 错误；`ParseServerState` v1 → `ErrUnsupportedStateVersion`；截断/非法 ID/version 3/非 JSON/数组 → 错误；`server.New` 遇 v1 状态 → 包装 `ErrUnsupportedStateVersion` 且**原文件 SHA-256 不变**，遇损坏 v2 状态 → 错误且文件不变；`LoadServer`/`LoadClient` v1 → 含 version 的明确错误；`client.NewManager` 遇 v1 `config.json` → 含 version 的明确错误；`HELLO{protocol:1}` → `UNSUPPORTED_VERSION` 后 `ConnErrProtocolError` 关闭；旧 ALPN `gamelink/1` 握手失败；UDP v1 头 `EncodeDatagram` → `ErrInvalidDatagram`。
- **畸形/未知/越界请求** —— `TestQA09_MalformedAndUnknownRequests`：未知类型 `0x3F` 与未分配 `0x15` → `UNSUPPORTED_MESSAGE` 且回显 id；JSON 类型错误 → `BAD_REQUEST` 回显 id=5；`id=0` → `BAD_REQUEST`；合法 PING 仍成功；第 3 次畸形（非法 hex 网络 ID）→ `BAD_REQUEST` 后 `ConnErrProtocolError` 关闭；新连接累计 3 次畸形 → 同关闭；首帧非 HELLO → 关闭；重复 HELLO → 关闭；控制流发送事件/响应/`STREAM_HELLO` 帧 → 关闭；认证前 >4096、认证后 >131072 载荷帧 → 关闭；帧头 flags 非零 → 关闭。
- **资源上限/限流** —— `TestQA09_LimitsResourcesAndRateLimits`：
  - `MaxNetworks=1, MaxTunnelsPerNetwork=3, MaxMembersPerNetwork=3, MaxControlPayload=65536`：`SERVER_HELLO.limits` 等于期望值（其余默认：流 128/1024、UDP flow 64/route 2048、datagram 1200、idle 60）；同 ID 重建网络 → `NETWORK_EXISTS`，新 ID → `NETWORK_LIMIT`；8 类非法隧道参数（空名、大写协议、未知协议、端口 0/65536、超长名、零 service_id）→ `BAD_REQUEST`；重复 `service_id` → `TUNNEL_EXISTS`（先于上限）；端口冲突 `PORT_CONFLICT`；UDP 同端口 + 复用 local_port 允许；达 3 条后新隧道 `TUNNEL_LIMIT`、重复 ID 仍 `TUNNEL_EXISTS`；第 4 个成员加入 → `MEMBER_LIMIT`（邀请有效）。
  - 玩家配额顺序：前 2 条成功；第 3 条（即使端口冲突）→ `QUOTA_EXCEEDED`；重复 `service_id` → `TUNNEL_EXISTS`（先于配额）；访客创建 → `FORBIDDEN`。
  - 控制限流（2 req/s）：40 次连续 PING 内出现 `RATE_LIMITED`（`retry_after_ms>=0`），并最终以 `ConnErrRateLimited` 关闭。
  - 数据报/分片硬上限（详见 §3.5 末段）。
- **无 `.git` 源码副本** —— `TestQA09_SourceCopyWithoutGit`：从候选文件复制（排除 `.git`/`.tools`/构建产物/可执行文件）到临时目录（断言无 `.git`，复制 ≥80 文件；实际约 240 个候选源文件），以工作区 Go 工具链在副本中执行：`go build ./...`、`go test -count=1 ./pkg/... ./server/... ./client/... ./cmd/...`（全部通过）、`go test -count=1 ./tests/ -run 'TestQA01_ClientSidePrecheckRejects|TestQA02_InviteLifecycleServer|TestQA03_FingerprintHashFormat'`（通过）、`go test -count=1 ./tests/ -run 'TestQA09_RepositoryHygieneAndSecretScan'`（通过；副本无 `.git` 时扫描器回退文件遍历）。该项包含在每次完整 `tests` 运行中。
- **QA09 仓库卫生/敏感扫描** —— `TestQA09_RepositoryHygieneAndSecretScan`：
  - 候选集 = `git ls-files -co --exclude-standard` 中存在的工作区文件（243+ 个；排除已删除未 `git add` 的跟踪路径）；禁止可执行/归档/日志/数据库/密钥/证书/DPAPI 密文/运行态数据/非示例 JSON；仅允许 6 个已知配置/元数据 JSON。
  - 文本扫描：本机路径/用户名模式、真实格式建房密钥 `glhost_…`、`GLDPAPI[0-9]` 密文、私钥 PEM、`GLI1/GLI2-` 邀请码、测试回退密钥容器魔数、非示例公网 IPv4（仅 loopback/私网/RFC5737 文档段/版本占位放行）。
  - **仅精确放行**合成已知向量：`GLI2-yekzr-…-f9c13-y`（同时自检与 `pkg/invite/invite_test.go` 的 `knownAnswer` 一致；docs/protocol.md 与测试合计 ≥3 处前缀命中）与合成 host key `glhost_yrbygb…6dhoy`（docs/protocol.md 与 docs/protocol-v2-notes.md 恰好 2 处）；其它任何真实格式密钥/邀请码均失败。**未放宽**真实密钥检查；旧 `GLI1` 合成向量仅出现在 `qa_general_test.go` 的“旧码被拒绝”断言中，并按精确前缀放行。
  - 图像二进制（PNG/ICO）扫描嵌入的本机路径/密钥标记（UTF-16LE 亦查）；`.gitignore` 必备规则核对；被忽略的构建/运行产物未被 git 跟踪。
  - 扫描历史报告 `tests/QA-REPORT.md`、`tests/QA-REPORT-v0.1.1.md` 与扫描器自身作为非扫描文件（报告必然含脱敏摘录/模式说明）；所有源码、文档、配置、脚本、桌面前端资源均在扫描范围。
- **运行期产物防泄漏** —— `TestQA09_RuntimeArtifactsContainNoKeys`（Windows 实测）：捕获服务端 debug 级日志（756 字节）不含建房密钥/密钥材料/邀请密钥 hex/邀请码/回显载荷/私钥或证书 PEM/DPAPI 标记/指纹哈希/邀请哈希；`state_file` 含邀请哈希但不含明文密钥/码/载荷/原始指纹分量；房主与访客数据目录：密钥后端均为 `dpapi`，`secrets.dat` 为 `GLDPAPI2` 前缀真实 DPAPI 密文（≥64 字节）且逐字节不含明文密钥/邀请码/载荷/邀请密钥哈希/`glhost_`/`GLI2-`，不存在 `secrets.json`；其它文件（`config.json`/`state.json`）不含明文密钥/邀请码/载荷/邀请密钥哈希；仓库根未出现运行期 `secrets.*`/`state.json`/`server.json` 等。非 Windows 分支仅接受测试专用 `secrets.json`（0600、`GLFILE1` 魔数）并记录日志，不放宽 Windows 产品断言。
  - 说明：设备指纹哈希按设计保存在客户端 `config.json`（绑定校验所需）与服务端成员记录中，是不可逆哈希、非秘密，故不在“禁止出现在普通数据文件”的清单内；原始指纹分量仍严格禁止。
  - 说明：v2 DPAPI 容器魔数为 `GLDPAPI2`（新 entropy；v1 的 `GLDPAPI1` 密文不兼容），QA 断言使用 `GLDPAPI2`，不放宽加密要求。
- **QA10 部署清单静态审查** —— `TestQA10_DeployStaticReview`（全部子测试 PASS）：
  - Dockerfile：多阶段（`golang:1.27.5-alpine AS build` → `gcr.io/distroless/static-debian12:nonroot`）、`ARG VERSION=0.2.0`、`CGO_ENABLED=0 GOOS=linux`、`-trimpath -s -w -X main.version=${VERSION}`、仅复制 `go.mod/go.sum/pkg/server/cmd/gamelink-server`、`USER 65532:65532`、`WORKDIR /var/lib/gamelink`、`EXPOSE 8443/udp`、`VOLUME`、`ENTRYPOINT/CMD`、exec 形式 `HEALTHCHECK … healthcheck`；无 `USER root`、无整仓 `COPY .`、无密钥/私钥/邀请码/GLDPAPI 字面量。
  - compose：`network_mode: host`、`read_only: true`、`user 65532:65532`、`cap_drop: [ALL]`、`no-new-privileges:true`、`tmpfs /tmp`、卷 `./data:/var/lib/gamelink`、`command: ["run"]`、healthcheck、`restart: unless-stopped`；无 `ports:`（host 网络）、无 `privileged`/`cap_add:`、无 Docker socket、无真实密钥。
  - systemd：`Type=exec`、`User/Group=gamelink`、`ExecStart … run --config /etc/gamelink/server.json`、`Restart=on-failure`、`TimeoutStopSec=15`、`KillSignal=SIGTERM`、最小 `CAP_NET_BIND_SERVICE`（ambient + bounding）、`NoNewPrivileges/UMask=0077/StateDirectory(0700)/ReadWritePaths/ProtectSystem=strict/ProtectHome/PrivateTmp/PrivateDevices/ProtectKernel*/RestrictAddressFamilies/RestrictNamespaces/RestrictRealtime/RestrictSUIDSGID/LockPersonality/MemoryDenyWriteExecute/LimitNOFILE`；init 示例使用 v0.2 的 `--state /var/lib/gamelink/state.json --listen 0.0.0.0:443`；无 `User=root`/多余 capability。
  - `deploy/server.example.json`：`version=2`；占位公钥不是合法 `PublicKey`、直接 `config.LoadServer` 失败；无 `glhost_`/私钥；用 init 风格派生公钥替换后 `LoadServer` 通过，`listen/max_connections/log_level/server_name`、`limits`、`rate_limits` 均为默认值（16/32/32、流 128/1024、UDP 64/2048、control 131072、datagram 1200、idle 60；限速 32/20/10/20/50/50/1000/5000/33554432）；路径为 `/etc/gamelink/certs/*.pem`、`/var/lib/gamelink/state.json`；`_comment` 含 `gamelink/2/v0.2/version=1/state_file/不兼容/init/443/8443`。
  - 版本元数据：`desktop/wails.json` `productVersion=0.2.0`；`desktop/build/windows/info.json` `fixed.file_version/product_version=0.2.0.0`、`0804/0409` 的 `FileVersion/ProductVersion=0.2.0`；`desktop/frontend/package.json` `version=0.2.0`。
  - `docker_runtime_availability`：本机 `docker` CLI 不存在 → 记录 `DOCKER-UNAVAILABLE`，不把镜像构建/运行写成已验证（见 §6）。

## 4. 实跑命令与证据

| 命令 | 结果 | 证据/备注 |
|---|---|---|
| `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` | **PASS**，`ok github.com/game-link/game-link/tests 126.132s`，exit 0 | 最终代码（含新增接管/重连/上限用例），33 个顶层测试在随机顺序下 × 2 轮全过；日志 `.tools/tmp/qa-tests-count2-shuffle-final.log` |
| `pwsh -NoProfile -File scripts/check.ps1`（最终） | **PASS**，exit 0：`[ok] gofmt`、`[ok] go vet`、`[ok] go test`、`[ok] go build` | 各包：`client 2.532s`、`cmd/gamelink-client 0.269s`、`cmd/gamelink-server 0.614s`、`pkg/config 0.083s`、`pkg/invite`/`pkg/protocol`/`pkg/transport`/`pkg/zbase32`（cached，此前同轮已通过）、`server 22.517s`、`tests 60.824s`；日志 `.tools/tmp/qa-check-root-final.log` |
| `pwsh -NoProfile -File desktop/scripts/check.ps1` | **PASS**，exit 0：`[5/5] [ok] 桌面端质量门全部通过` | `tsc --noEmit` 通过；vitest `7 passed (7)` / `67 passed (67)`（7.31s）；vite 生产构建 `dist/assets/index-CrVAY951.js 361.58 kB / gzip 112.13 kB`；Go gofmt/vet/test（`desktop`、`desktop/shell`）通过；日志 `.tools/tmp/qa-check-desktop.log` |
| 桌面 Go 测试无缓存复跑：`go test ./... -count=1`（desktop 模块） | **PASS**：`desktop 1.791s`、`desktop/shell 0.067s` | 另以 `-v -run 'TestDesktopIntegrationV2|...'` 确认两个真实集成测试实际执行：`TestDesktopIntegrationV2FullFlow 1.49s`、`TestDesktopIntegrationV2CloseReleaseAndRestart 0.26s` 及托盘/关闭偏好/自动连接测试全部 PASS |
| `pwsh -NoProfile -File scripts/go.ps1 test -race ./pkg/protocol/ -run TestNonexistent -count=1` | **不可跑**（exit 2）：`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1` | 设 `CGO_ENABLED=1` 再试：`cgo: C compiler "gcc" not found: exec: "gcc": executable file not found in %PATH%`（exit 1）；本机无 gcc/clang/cc，竞态检测未执行 |
| 桌面发布候选核对（只读）：`Get-FileHash dist/GameLink.exe -Algorithm SHA256` | 文件存在：`15,782,400` 字节；SHA-256 `AB228E5B2A6CFE3BE38D721F4B411796E642AE258803D6AE6F63A15EE74DA6A2` | 与 t5 交付说明一致；QA **未重新构建** exe，也未启动 release exe（见 §6） |
| 旧版报告归档 | `tests/QA-REPORT-v0.1.1.md`（原 `tests/QA-REPORT.md` 副本，74,105 字节，内容未改） | v0.1.1 结论保留可追溯 |

其它实跑记录（迭代期间，最终代码上由上述命令复验）：

- `scripts/go.ps1 test ./tests/ -count=1` → `ok … 64.080s`（新增用例前的完整套件；最终套件在 `scripts/check.ps1` 内 `60.824s` 通过）。
- `scripts/go.ps1 test ./tests/ -run 'TestQA01_…' …` 等单项调试/回归运行全部通过（无失败遗留）。
- `scripts/go.ps1 vet ./tests/` 干净；`.tools/go/bin/gofmt.exe -l tests` 为空。

## 5. 缺陷与观察

**缺陷**：无阻断/高/中等级别缺陷；未发现需要实现方修复的失败用例。所有独立测试在最终代码上通过（含 `-count=2 -shuffle=on`）。

**观察/非缺陷（记录以便发布与文档）**：

1. **根 README 与通用文档仍是 v0.1.1 口径（发布阻断项，属 `docs-v2`/`release-v2` 待办，不属 `tests/` 范围）**：`README.md` 仍写“协议版本 1 / ALPN gamelink/1 / 发布版本 0.1.1”；`docs/release.md`、`docs/architecture.md`、`docs/security.md`、`docs/faq.md`、`docs/development.md` 中仍有大量 `gamelink/1`/`GLI1`/旧版描述（分别 43/5/7/5/21 处旧版关键词命中）。`docs-v2` 任务依赖本任务，尚未开始；**release-v2 前必须完成文档升级并核对 `deploy/` 路径说明**。`tests/doc.go` 与 QA 测试已按 v0.2 新文档/新数据编写；QA10 只对代码/部署/版本元数据作硬断言，不把旧文档作为 v0.2 已交付证据。
2. `deploy/docker-compose.yml` 注释仍用旧术语“房间/成员状态”（第 12 行）与“首次需要保存房间/成员状态”；仅注释措辞，不影响配置/运行，建议 `docs-dev` 顺手改为“网络/成员状态”。Docker 布局（卷 `/var/lib/gamelink` 内 `server.json`、`certs/`、`data/state.json`）与 systemd 示例（`/etc/gamelink/server.json`、`/var/lib/gamelink/state.json`）各自与对应部署方式一致，但发布文档需明确区分两套路径，避免运维混淆。
3. 协议允许的“同秒且可见字段未变不递增 `revision`”：成员接管/房主接管在**同一秒**且 `last_seen_at`/资料/名称均未变时可不递增（协议 §4.5.2 明示）；跨秒后接管必须递增。QA 初测按“接管必增”假设在同秒场景失败，核对协议原文后改为跨秒断言并通过（`TestQA03_FingerprintBindingServer` sleep 1.1s 后断言 `revision` 增长；`TestQA04_HostTakeoverAndOpenValidationServer` 不强制同秒接管递增）。属测试假设校正，非实现缺陷。
4. 客户端私有 `state.json`（终态/回退设备名）损坏时按实现容忍为空默认（`client/store.go` `loadState`），与**服务端** `state_file` v1/损坏严格拒绝（已测：拒绝启动、旧文件 SHA-256 不变）不同。该文件是本机私有缓存、非共享协议状态，不构成安全或兼容缺陷；已从“旧状态必须拒绝”的断言范围排除并在测试注释中说明。
5. v2 密钥容器魔数为 `GLDPAPI2`（新 entropy），与 v1 `GLDPAPI1` 不兼容；QA09 运行期测试已按 `GLDPAPI2` 严格断言，未放宽为仅检查前缀或跳过。旧 v1 报告里的 `GLDPAPI1` 描述仅属历史。

## 6. 未实跑边界（如实声明，不得写成已通过）

以下项目未在本次独立 QA 中执行；由后续测试机/人工或集成阶段覆盖：

1. **真实 Linux 主机上的 Docker 构建/运行、compose、healthcheck、只读根文件系统、host 网络、UDP 8443 可达性**：本机无 `docker` CLI（`DOCKER-UNAVAILABLE`），也未在 Linux 上执行；仅完成静态审查（§3.9）。
2. **真实 Linux systemd 部署**（非 root + `CAP_NET_BIND_SERVICE` 绑定 443/udp、`ProtectSystem=strict`、SIGTERM 优雅停机、重启恢复）：仅静态审查 unit 与示例配置；未在 Linux 实跑 systemd。
3. **公网/WAN、跨 NAT/防火墙、真实多台设备、真实公网 QUIC 抗丢包/路径 MTU**：所有端到端测试均在 127.0.0.1（回环 `127.77.x.y`）进程内完成；未验证公网环境。
4. **真实硬件指纹采集路径的“变化”**：测试经 `Options.FingerprintFunc` 注入合成哈希（Windows 构建走真实 `dpapi` 密钥存储；非 Windows 的合成回退未在本机原生运行）。Windows `MachineGuid`+SMBIOS UUID/卷序列号真实读取与换硬件后哈希变化未在真实硬件上验证；协议本身无法验证硬件真实性，指纹可伪造属于披露边界。
5. **真实 Windows 通知区托盘点击/动态菜单刷新、WebView2 窗口隐藏/恢复、通知气泡、OS 关机/注销 `WM_QUERYENDSESSION` 端到端**：需要交互式桌面会话；QA 未启动 `dist/GameLink.exe`，也未进行真实鼠标/关机操作（CUA `systemInput=false` 的边界见 t5 记录与 `desktop/README.md §7` 人工清单）。已覆盖的是纯 Go 状态机/后端（`desktop/shell`、`app.go`、`live_backend.go` 经前端/Go 测试）与 `client.Manager` 的托盘/关闭后端语义，以及静态审查。
6. **独立进程的真实 `gamelink-server` 可执行文件重启（跨 OS 进程）**：QA 的 `state_file` 持久化测试用同一进程内 `server.New` → `Shutdown` → 新 `New`（同状态文件/端口/证书）模拟重启；真实二进制子进程的集成（含真实 `client.Manager`）由 `desktop` 包的 `TestDesktopIntegrationV2FullFlow`/`CloseReleaseAndRestart` 覆盖并在本次无缓存复跑通过；`cmd/gamelink-server` 与 `cmd/gamelink-client` 测试由根 `go test ./...` 复跑通过。QA 未另行用 `os/exec` 启动服务端二进制做独立重启脚本。
7. **Go race detector**：本机无 C 编译器（`gcc` 不存在，`-race` 需 cgo），未运行；并发正确性仅由并发 Close 测试、`-count=2 -shuffle=on` 稳定性和代码审查间接覆盖。
8. **`wails build` 重新打包**：QA 未重建 `dist/GameLink.exe`（只核对 t5 产物的 SHA-256/大小）；发布候选重建由 `release-v2` 负责。
9. **第三方依赖/供应链审计、Windows SmartScreen 签名、杀毒软件误报**：不在本次 QA 范围。

## 7. 复现方式

```powershell
# 1) 独立 QA 全量（推荐先跑）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on

# 2) 按验收领域单项（-v 可看子测试与日志）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA01_' -count=1 -v    # 权限
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA02_' -count=1 -v    # 邀请
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA03_' -count=1 -v    # 指纹
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA04_' -count=1 -v    # 持久化/离线/接管
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA05_' -count=1 -v    # 多所有者中继/限制
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA06_' -count=1 -v    # 锁/配额
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA07_' -count=1 -v    # 昵称/设备名
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA08_' -count=1 -v    # 托盘/关闭后端
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_|TestQA10_' -count=1 -v  # 旧版/畸形/上限/无.git/扫描/部署

# 3) 根质量门与桌面质量门
pwsh -NoProfile -File scripts/check.ps1
pwsh -NoProfile -File desktop/scripts/check.ps1
```

复现注意：

- `tests/` 所有测试使用 `t.TempDir()`/系统临时目录生成合成证书、密钥、配置、状态；不读写真实用户数据目录，不使用真实凭据/邀请码/指纹；不修改实现与部署文件。
- 同机多客户端实例通过 `client.Options.LoopbackBase` 分配独立 `127.77.<n>.0/24` 回环段；端口用临时空闲端口分配并存在极小竞争窗口，重跑如遇端口偶发冲突可重试（本次多轮未出现抖动）。
- `TestQA09_SourceCopyWithoutGit` 会复制候选源码到临时目录并用工作区 `.tools/go` 运行 `pkg/server/client/cmd` 全套测试，耗时约 25–35s；无 `.tools/go` 或非 Windows 时自动跳过并记录原因。
- `TestQA09_RuntimeArtifactsContainNoKeys` 在 Windows 上断言 `secrets.dat`（`GLDPAPI2`）；在非 Windows 上按 `client/secret_other.go` 的测试回退语义只核对受限文件（0600/`GLFILE1`）并按设计不把其明文误报为产品泄漏。

## 8. 对后续任务（`docs-v2` / `release-v2`）的输入

- **可用作 v0.2.0 已通过证据的范围**：§2 表内 9 个领域在 Windows 本机可执行范围内的独立验证；根 `scripts/check.ps1`、`desktop/scripts/check.ps1`、`tests/ -count=2 -shuffle=on`、桌面 Go 集成无缓存复跑；未实跑边界严格按 §6 写入发布说明，不得改写为已通过。
- **必须补齐的发布前置**：
  - `docs-v2`：根 `README.md`、`docs/release.md`、`docs/architecture.md`、`docs/security.md`、`docs/faq.md`、`docs/development.md` 等仍是 v0.1.1/`gamelink/1` 文案；应与 `docs/protocol.md` v0.2、`docs/client-v2-api.md`、`deploy/server.example.json` v2、桌面 0.2.0、发布候选哈希 `ab228e5b…da6a2` 对齐；`docs/release-v0.2.0.md`/升级说明应写明 v0.1.x 配置/状态/邀请码不兼容、需重新 `init`/导入 `GLI2` 码、旧 DPAPI 密文不沿用、Docker/systemd 两套路径布局区别。
  - `release-v2`：最终集成时复跑根/桌面质量门；重新 `wails build` 后核对 `dist/GameLink.exe` 哈希/大小/版本资源；如启用 `-race` 需在装有 C 编译器的环境补跑；Linux Docker/systemd/公网/真实托盘人工清单按 §6 列入待外部验证项，不算已完成。
- **QA 文件状态**：新 `tests/` 文件在撰写时尚未 `git add`（`git status` 显示旧测试文件为 `D`、新文件为 `??`、归档报告为 `??`），由 `release-v2` 统一暂存/提交；旧 `tests/QA-REPORT-v0.1.1.md` 建议保留在仓库以便追溯 v0.1.1 结论，若发布归档不收录历史报告需同步更新 `docs/*` 中对旧报告章节的引用。
- **产品测试覆盖提示**：`pkg/...`、`server/...`、`client/...`、`cmd/...`、`desktop/...` 的包内测试在根/桌面质量门中全部通过；本次独立 QA 的 33 个顶层测试与这些包内测试互补（原始协议绕过客户端 + 真实 `client.Manager` 端到端 + 仓库/部署静态审查）。

---

*报告结束。本报告与 `tests/` 测试为 t6（qa-v2）独立产出；缺陷/观察已同步 captain。*
