# Game Link（鸽链）v0.2.6（`gamelink/2`）独立 QA 复验报告（含 v0.2.5 及更早历史原文）

> **v0.2.6 阅读指引**：本文件 §0–§13 是 v0.2.5 QA 报告的**历史原文**（未改动的完整归档见 `tests/QA-REPORT-v0.2.5.md`，254,793 字节，SHA-256 `2725944B727E6F66E4E0375085CD79E46CDA1FF625349A7366CBAA8AE44E3AE8`，与本轮修改前的当前报告逐字节一致）；旧章节中的版本号/哈希/exe 大小/测试计数/缺陷编号均为 **v0.2.5 及更早的历史事实**，不代表 v0.2.6 当前值。**v0.2.6 的独立复验范围、当前版本/产物数值、LN-R025-01/02/03 根因与修复证据、CI 桌面路径模拟、实跑证据、已知 backlog、结论与未实跑边界见 §14。**
>
> v0.2.6 复验角色：独立测试工程师（`qa`，任务 `t6 / qa-v026`，attempt `7133ec83-4c48-4c5d-84bc-ea7295839dda`，时间 2026-12-27 20:19 起 Asia/Shanghai）。v0.2.6 QA 仅修改 `tests/`（测试代码、QA 报告与归档），未修改产品实现、共享包、服务端、客户端、CLI、桌面端、部署、脚本、文档或发布产物；t4（`qa-fixtures-v026`，attempt `c2195ff2-64fd-44ed-80e2-a8495a9434b6`）为同一 QA 先行完成的夹具/黑盒回归，其产出并入 §14。
>
> **以下为 v0.2.5 报告的历史阅读指引原文（保留用于追溯 §0–§13 的基线口径）**：
>
> **v0.2.5 阅读指引**：本文件 §0–§12 是 v0.2.4 QA 报告的**历史原文**（未改动的完整归档见 `tests/QA-REPORT-v0.2.4.md`，222,607 字节，SHA-256 `A356927408B27F28825E90B7B880773B708A6E13C7C1AE686B5B003C879821B1`，与本轮修改前的当前报告逐字节一致）；旧章节中的版本号/哈希/exe 大小/测试计数/缺陷编号均为 **v0.2.4 及更早的历史事实**，不代表 v0.2.5 当前值。**v0.2.5 的独立复验范围、当前版本/产物数值、官方扩展安全与 VLAN/helper、静态文案、实跑证据、结论与未实跑边界见 §13。**
>
> v0.2.5 复验角色：独立测试工程师（`qa`，任务 `t9 / qa-v025`，attempt `7e546658-3d62-4d76-95ee-e8472a08e7aa`）。v0.2.5 QA 仅修改 `tests/`（测试代码、QA 报告与归档），未修改产品实现、共享包、服务端、客户端、helper、桌面、部署、脚本、文档或发布产物。
>
> **以下为 v0.2.4 报告的历史角色/指引原文（保留用于追溯 §0–§12 的基线口径）**：
>
> v0.2.4 复验角色：独立测试工程师（`qa`，任务 `t1 / qa-port-allocator-fix` 与 `t5 / qa-verify-024`，t5 attempt `45f90f78-ca97-4460-a8d1-e982a6e01a39`，时间 2026-12-25 19:51 – 21:20 Asia/Shanghai）。v0.2.4 仅修改 `tests/`（测试代码、QA 报告与归档），未修改实现、共享包、服务端、客户端、CLI、桌面端、部署、根文档或发布产物。

> **以下为 v0.2.3 历史指引原文（保留用于追溯 §0–§11 的基线口径）**：

> **v0.2.3 阅读指引**：本文件 §0–§10 是 v0.2.2 QA 报告的**历史原文**（未改动的完整归档见 `tests/QA-REPORT-v0.2.2.md`，143,779 字节，SHA-256 `1AF74788265662D460389739D080A77FA7DA228F5792300F65DEC6A83C371896`，与本轮修改前的当前报告逐字节一致）；旧章节中的版本号/哈希/exe 大小/测试计数/缺陷编号均为 **v0.2.2 及更早的历史事实**，不代表 v0.2.3 当前值。**v0.2.3 的独立复验范围、当前版本/产物数值、实跑证据、结论与未实跑边界见 §11。**
>
> v0.2.3 复验角色：独立测试工程师（`qa`，任务 `t4 / qa-verify-023`，attempt `4fdc7533-ad4d-41e4-b5c2-b43aa5efdfac`，时间 2026-12-25 17:24 – 18:00 Asia/Shanghai）。v0.2.3 仅修改 `tests/`（测试代码、QA 报告与归档），未修改实现、共享包、服务端、客户端、CLI、桌面端、部署、根文档或发布产物。

> **以下为 v0.2.2 历史指引原文（保留用于追溯 §0–§10 的基线口径）**：

> **v0.2.2 阅读指引**：本文件 §0–§9 是 v0.2.1 QA 报告的**历史原文**（完整、未改动的归档见 `tests/QA-REPORT-v0.2.1.md`，101,708 字节，SHA-256 `F79910D6765C990C56CD5D1D7E7B6B668B20426577FC02F0185FE4B846FA95B3`，与本轮修改前的当前报告逐字节一致）；旧章节中的版本号/哈希/exe 大小/测试计数/缺陷编号均为 **v0.2.1 及更早的历史事实**，不代表 v0.2.2 当前值。**v0.2.2 的补救/复验范围、当前版本/产物数值、实跑证据、结论与未实跑边界见 §10。**
>
> v0.2.2 复验角色：独立测试工程师（`qa`，任务 `t4 / qa-verify-022`，attempt `d4300bbc-3ccd-4716-8e77-557fee741842`，时间 2026-12-25 11:42 – 12:03 Asia/Shanghai）。v0.2.2 仅修改 `tests/`（测试代码与 QA 报告），未修改实现、共享包、服务端、客户端、CLI、桌面端、部署、根文档或发布产物。

> **以下为 v0.2.1 历史指引原文（保留用于追溯 §0–§9 的基线口径）**：

> **v0.2.1 阅读指引**：本文件 §0–§8 是 v0.2.0 独立 QA 基线报告原文（未改动的完整归档见 `tests/QA-REPORT-v0.2.0.md`，63,126 字节，SHA-256 `6A950B163DD287AD070C6B2D839DAFF0D529AC2D1493B7DFE751A03BF04A0B2A`）；除按 LN-001 将当前报告内涉事的两处测试回退容器魔数表述由 `GLFILE1` 同步为当前的 `GLFILE2`（§3.9、§7）外，基线章节中的版本号/哈希/exe 大小/测试计数/旧缺陷编号均为 **v0.2.0 历史事实**，不代表 v0.2.1 当前值。**v0.2.1 的修复、当前版本/产物数值、实跑证据、结论与未实跑边界见 §9。**
>
> v0.2.1 复验角色：独立测试工程师（`qa`，任务 `t4 / qa-fix-verify-021`，时间 2026-12-25 02:51 – 03:20 Asia/Shanghai）。v0.2.1 仅修改 `tests/`（测试与报告），未修改实现、共享包、服务端、客户端、CLI、桌面端、部署、根文档或发布产物。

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
- **运行期产物防泄漏** —— `TestQA09_RuntimeArtifactsContainNoKeys`（Windows 实测）：捕获服务端 debug 级日志（756 字节）不含建房密钥/密钥材料/邀请密钥 hex/邀请码/回显载荷/私钥或证书 PEM/DPAPI 标记/指纹哈希/邀请哈希；`state_file` 含邀请哈希但不含明文密钥/码/载荷/原始指纹分量；房主与访客数据目录：密钥后端均为 `dpapi`，`secrets.dat` 为 `GLDPAPI2` 前缀真实 DPAPI 密文（≥64 字节）且逐字节不含明文密钥/邀请码/载荷/邀请密钥哈希/`glhost_`/`GLI2-`，不存在 `secrets.json`；其它文件（`config.json`/`state.json`）不含明文密钥/邀请码/载荷/邀请密钥哈希；仓库根未出现运行期 `secrets.*`/`state.json`/`server.json` 等。非 Windows 分支仅接受测试专用 `secrets.json`（0600、`GLFILE2` 魔数，v0.2.1 LN-001 已同步当前实现）并记录日志，不放宽 Windows 产品断言。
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
- `TestQA09_RuntimeArtifactsContainNoKeys` 在 Windows 上断言 `secrets.dat`（`GLDPAPI2`）；在非 Windows 上按 `client/secret_other.go` 的测试回退语义只核对受限文件（0600/`GLFILE2`，v0.2.1 LN-001 已同步当前实现）并按设计不把其明文误报为产品泄漏。

## 8. 对后续任务（`docs-v2` / `release-v2`）的输入

- **可用作 v0.2.0 已通过证据的范围**：§2 表内 9 个领域在 Windows 本机可执行范围内的独立验证；根 `scripts/check.ps1`、`desktop/scripts/check.ps1`、`tests/ -count=2 -shuffle=on`、桌面 Go 集成无缓存复跑；未实跑边界严格按 §6 写入发布说明，不得改写为已通过。
- **必须补齐的发布前置**：
  - `docs-v2`：根 `README.md`、`docs/release.md`、`docs/architecture.md`、`docs/security.md`、`docs/faq.md`、`docs/development.md` 等仍是 v0.1.1/`gamelink/1` 文案；应与 `docs/protocol.md` v0.2、`docs/client-v2-api.md`、`deploy/server.example.json` v2、桌面 0.2.0、发布候选哈希 `ab228e5b…da6a2` 对齐；`docs/release-v0.2.0.md`/升级说明应写明 v0.1.x 配置/状态/邀请码不兼容、需重新 `init`/导入 `GLI2` 码、旧 DPAPI 密文不沿用、Docker/systemd 两套路径布局区别。
  - `release-v2`：最终集成时复跑根/桌面质量门；重新 `wails build` 后核对 `dist/GameLink.exe` 哈希/大小/版本资源；如启用 `-race` 需在装有 C 编译器的环境补跑；Linux Docker/systemd/公网/真实托盘人工清单按 §6 列入待外部验证项，不算已完成。
- **QA 文件状态**：新 `tests/` 文件在撰写时尚未 `git add`（`git status` 显示旧测试文件为 `D`、新文件为 `??`、归档报告为 `??`），由 `release-v2` 统一暂存/提交；旧 `tests/QA-REPORT-v0.1.1.md` 建议保留在仓库以便追溯 v0.1.1 结论，若发布归档不收录历史报告需同步更新 `docs/*` 中对旧报告章节的引用。
- **产品测试覆盖提示**：`pkg/...`、`server/...`、`client/...`、`cmd/...`、`desktop/...` 的包内测试在根/桌面质量门中全部通过；本次独立 QA 的 33 个顶层测试与这些包内测试互补（原始协议绕过客户端 + 真实 `client.Manager` 端到端 + 仓库/部署静态审查）。

---

## 9. v0.2.1 修复与独立复验（2026-12-25）

> 角色：独立测试工程师（`qa`，任务 `t4 / qa-fix-verify-021`，attempt `5d9b2184-cb61-4f5f-bb4f-dd3d26629716`）。
> 验证时间：2026-12-25 02:51 – 03:20（Asia/Shanghai），Windows 11 x64 本机。
> 范围：**仅修改 `tests/`**（测试代码与 QA 报告）；未修改任何实现/共享包/服务端/客户端/CLI/桌面端/部署/根文档/发布产物。产品修复由上游完成：`t1/server-version-021`（server、Docker、CI 版本元数据 0.2.1）、`t2/client-fix-ln002`（LN-002 修复 + client/CLI 2.0.1）、`t3/desktop-v021`（桌面 0.2.1 + 重建单 exe）；本报告只记录 QA 独立验证到的行为与证据。

### 9.0 v0.2.1 结论

**PASS（Windows 本机可执行范围）**：v0.2.1 的 QA 测试侧修复（LN-001、LN-003）与独立回归（LN-002、版本/部署断言、全量/压力/无 `.git` 副本/Linux 交叉编译）全部通过；**未发现新的需要实现方返工的产品缺陷**，无需阻断下游 `docs/release` 文档与发布工作。

| 项 | 状态 | 结论与关键证据 |
|---|---|---|
| **LN-001** 测试回退容器 `GLFILE1→GLFILE2` 测试/当前报告同步 | **已修复（测试侧）** | `qa_repo_review_test.go` 的断言/扫描正则/日志改为当前实现 `GLFILE2`（0600、`file-test-fallback`、`secrets.json`、无 `secrets.dat`、其它文件禁明文等语义全部保留；Windows `GLDPAPI2` 严格断言未放宽）。新增 `TestQA09_SecretStoreMagicSync` 静态核对实现魔数，Windows 上实跑 PASS。当前 `tests/QA-REPORT.md` 两处 `GLFILE1` 已改 `GLFILE2`；`QA-REPORT-v0.1.1.md` 未动；v0.2.0 报告归档为 `QA-REPORT-v0.2.0.md`（逐字节副本）。真实 Linux 运行分支 **NOT RUN**（仅源码静态核对 + Linux 交叉编译/vet/test -c）。 |
| **LN-002** 成员初始邀请列表同步时序 | **产品修复已由 t2 完成；独立 QA 回归 PASS** | 新增 `tests/qa_ln002_invite_sync_test.go`：真实 server + 真实 `client.Manager` 在 `WaitReady` 返回后**立即**读取 `Status().Invites`，管理员/玩家/另一管理员/访客共 **32 轮**（12+12+4+4）全部完整且可见范围精确；真实 CLI **OS 子进程**（临时编译 `cmd/gamelink-client`，每条命令新进程）管理员 `invite list --json`×5、玩家×6、房主×1、`invite show --json`×2、`version`×2 全部 PASS。未发现产品缺陷。 |
| **LN-003** QA04 重启测试旧状态竞态 | **已修复（测试/夹具侧）并审计同类** | 根因：`env.restart()` 停机后立即启动，`qaWaitStatus` 可被停机前遗留的旧 `StateOnline/Connected/HostSnapshot` 立刻满足，随后数据面拨号撞上旧连接拆除/重连过渡而偶发 EOF。修复前本机 `-count=200` 复现 **35 FAIL（全部 `qa_persistence_test.go:484` EOF/连接被强制关闭）**；夹具新增确定性重启屏障（停机→等全部客户端离开旧在线会话进入重连→才启动新服务端），`-count=50` → **50 PASS/0 FAIL**，`-count=200` → **200 PASS/0 FAIL**；其余两处 `env.restart()` 审计为仅原始协议客户端安全用法；原始协议 restart 测试各 10 轮全过。未用固定 sleep 掩盖，未弱化断言（反而新增重启前状态与 revision 严格递增断言）。 |
| 版本/部署断言 | **已同步并 PASS** | QA 断言更新为 server `0.2.1`、desktop `0.2.1`（固定 `0.2.1.0`）、client/CLI `2.0.1`、协议仍 `gamelink/2`；Dockerfile `ARG VERSION=0.2.1`、CI `--build-arg VERSION=0.2.1`、`package-lock` 根/包版本 `0.2.1` 纳入断言；实际 `dist/GameLink.exe` 只读核对大小/SHA-256/PE 版本与 t3 报告一致（见 §9.4）。 |
| 全套验证 | **PASS（实跑范围）** | 根 `scripts/check.ps1`、`desktop/scripts/check.ps1`、桌面 Go 无缓存 `go test ./... -count=1 -v`、`tests -count=2 -shuffle=on`（36 顶层×2=72 PASS）、QA04 压力、raw restart 多轮、QA09/QA10、无 `.git` 副本完整 `tests`、Linux `build/vet/test -c` 全部 exit 0；详见 §9.5。 |

### 9.1 LN-001：测试回退容器断言/扫描正则/日志与当前实现 `GLFILE2` 同步

**实现现状（只读核对，未修改）**：`client/secret_other.go`（`//go:build !windows`）`const fileFallbackMagic = "GLFILE2\n"`，后端 `file-test-fallback`、文件 `secrets.json`；`client/secret_windows.go` `dpapiMagic = "GLDPAPI2"`，后端 `dpapi`、文件 `secrets.dat`。v0.2.0 测试仍断言/扫描旧魔数 `GLFILE1`（在 Linux 上运行非 Windows 分支必失败，属 LN-001）。

**测试侧修复（`tests/qa_repo_review_test.go`）**：

- 新增常量 `qaFallbackSecretMagic = "GLFILE2\n"`、`qaDPAPISecretMagic = "GLDPAPI2"` 作为断言/日志/扫描正则的单一来源。
- 敏感扫描正则：`GLFILE1\n\{` → `regexp.QuoteMeta(qaFallbackSecretMagic) + \{`（即匹配 `GLFILE2\n{`：测试回退容器若被误提交进仓库即命中）。
- 非 Windows 运行分支：`secrets.json` 必须 `0600`、魔数 `GLFILE2\n`、无 `secrets.dat`、其它普通数据文件逐字节不含明文密钥/邀请码/载荷/邀请密钥哈希、仓库根无运行期密钥文件；失败信息/日志显示 `GLFILE2`；隔离在 `t.TempDir()` 不变。
- **Windows 产品断言保持严格不放宽**：必须 `dpapi` + `secrets.dat` + `GLDPAPI2` 前缀、长度 ≥64、逐字节不含明文密钥/邀请码/载荷/`glhost_`/`GLI2-`，禁止 `secrets.json`。
- 新增防漂移回归 `TestQA09_SecretStoreMagicSync`（Windows 上实际执行）：静态核对 `client/secret_other.go` 的 `!windows` build tag、`GLFILE2\n`、`file-test-fallback`/`secrets.json`，以及 `client/secret_windows.go` 的 `GLDPAPI2`、`dpapi`/`secrets.dat`；并自检扫描正则能命中“当前魔数紧跟 `{`”的容器、不误伤实现源码。今后实现再升级魔数而 QA 未同步会立即失败。

**报告同步**：当前 `tests/QA-REPORT.md` 的 §3.9 运行期产物条目与 §7 复现注意两处 `GLFILE1` 已改为 `GLFILE2` 并标注 v0.2.1 LN-001 同步；完整 v0.2.0 原文归档为 `tests/QA-REPORT-v0.2.0.md`（63,126 字节，SHA-256 `6A950B16…A0B2A`，与本报告修改前逐字节一致）；历史 `tests/QA-REPORT-v0.1.1.md` 保持原样未动。

**实测证据**：

- Windows 运行分支：`TestQA09_RuntimeArtifactsContainNoKeys` PASS（host/guest `backend=dpapi secret store=secrets.dat`，host 1/guest 2 个其它文件无明文；服务端 debug 日志 756 字节无敏感标记）。
- 静态防漂移：`TestQA09_SecretStoreMagicSync` PASS（日志：`non-Windows test fallback="GLFILE2" (file-test-fallback/secrets.json, 0600 assertion); Windows DPAPI="GLDPAPI2" (dpapi/secrets.dat, unchanged strict runtime assertion)`）。
- Linux 交叉验证：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 下 `go build ./...` exit 0、`go vet ./...` exit 0、`go test -c -o …` 对 `./tests ./client ./server ./cmd/gamelink-client ./cmd/gamelink-server ./pkg/protocol ./pkg/invite ./pkg/config ./pkg/transport` 全部 exit 0，`tests.test` 为 ELF（`7F 45 4C 46`，15,775,216 字节）；`go list ./client` 显示 Linux `GoFiles` 含 `secret_other.go`、`fingerprint_other.go`，`IgnoredGoFiles` 为 `fingerprint_windows.go`、`secret_windows.go`（即 Linux 确用 `GLFILE2` 回退实现）。日志 `.tools/tmp/qa-021-linux-cross.log`；交叉产物已清理。
- **未实跑边界**：本机 Windows 不能执行 `!windows` 分支；真实 Linux 上 `TestQA09_RuntimeArtifactsContainNoKeys` 的 `GLFILE2` 断言/0600 权限/日志与全量 `tests` 运行仍为 **NOT RUN**，已交由聚焦 Linux 复测任务书覆盖；不得把交叉编译写成 Linux 运行通过。

### 9.2 LN-003：QA04 重启旧状态竞态的分析、确定性夹具屏障与同类审计

**根因（代码审计 + 本机复现）**：v0.2.0 的 `tests/qa_harness_test.go` `restart()` 在 `Shutdown` 返回后立即 `startServer()`。停机通知/连接关闭由各 `client.Manager` 读循环异步处理：在客户端尚未处理旧连接关闭前，`NetworkStatus` 仍保留停机前的 `StateOnline/Connected/HostSnapshot(Host.Online=true)`。QA04 紧接 `env.restart()` 的 `qaWaitStatus(...)` 条件可被这份**旧状态**立即满足，测试随即用 `loopbackAddr` 做 TCP 回显拨号；此时客户端正处于旧监听拆除→重连过渡，请求经旧会话/被拆除连接发出，命中 `qa_persistence_test.go:484`（`after-server-restart-host` 首个回显），表现为 `read banner via 127.77.x.1:PORT: EOF (got "")`（偶有 `wsarecv: An existing connection was forcibly closed by the remote host`）。属测试等待竞态，不是产品数据面错误。

**修复前基线复现（未改测试时，同一机器）**：

| 命令 | 结果 | 说明 |
|---|---|---|
| `scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=30 -v` | exit 0；30 PASS / 0 FAIL；`ok … 11.797s` | 竞态非必现，30 轮本机未触发（日志 `.tools/tmp/qa-021-baseline-qa04.log`） |
| 同上 `-count=200` | **exit 1；35 FAIL**（其余 165 轮通过但 go test 仅打印失败），`FAIL … tests 54.971s` | **35 条失败全部位于 `qa_persistence_test.go:484`**，均为回显 EOF/连接被强制关闭；日志 `.tools/tmp/qa-021-baseline-qa04-count200.log` 可复核 |

**夹具修复（仅 `tests/qa_harness_test.go` + `tests/qa_persistence_test.go`）**：

- 拆分 `shutdownServer()`（优雅停机，等待全部连接处理协程退出，`state_file` 已落盘）与 `startServerAfterRestart()`（同配置/同 `state_file`/同地址启动，端口释放重绑短暂重试，超时给出错误）。
- `restart()` 保留给仅使用原始协议客户端的用例，并在注释中明确限制其语义；**新增 `restartWithClients(targets ...qaReconnectClient)` 确定性屏障**：
  1. 优雅停机并等 `Shutdown` 返回（监听已关闭、旧连接已以 `GOING_AWAY` 关闭）；
  2. 轮询所有目标客户端的公开 `Status` 直到全部满足 `qaLeftOldOnlineSession`：`State ∈ {reconnecting, connecting}` 且 `Connected == false` 且 `HostOnline == false`（证明各客户端读循环/状态机已处理断线、旧在线状态已作废；超时 8s 失败并打印各目标最后状态；`time.Sleep(5ms)` 仅为状态采样间隔，**不是**用固定 sleep 延缓启动来掩盖竞态）；
  3. **全部离开旧在线会话之后才启动新服务端**。因此新监听存在前旧状态已被观察作废，此后任何 `StateOnline` 只能来自与新服务端的新会话（新认证、新快照、新 revision），不可能由停机前旧状态满足等待。
- QA04 重启段改为：先断言四个客户端重启前均 online/connected/有完整快照并记录 `Revision` → `env.restartWithClients(host, admin, player, guest)` → 每个客户端等待 `State==Online && Connected && HasSnapshot && Snapshot.Host.Online && Revision >= 重启前+1`（新会话打开/恢复在线必然递增服务端 revision，额外保证快照新鲜）。原有的角色保持、5 条隧道在线、房主对账无重复/丢失、TCP/UDP 回显、Stop/Remove/Delete 断言全部保留未弱化。

**审计全部 `env.restart()`（`tests/` 仅 3 处调用）**：

| 调用点 | 客户端类型 | 结论 |
|---|---|---|
| `qa_persistence_test.go` `TestQA04_PersistenceServer`（现约 :192） | 仅原始协议客户端（raw，不自动重连） | `Shutdown` 返回时旧连接均已关闭；之后全部 `rawOpenHost`/`rawResumeWith`/`env.dialRawHello` 新建连接与状态；无 `client.Manager` 旧 online 等待。**安全，不改语义**；已加审计注释，`-count=10` 通过。 |
| `qa_fingerprint_test.go` `TestQA03_FingerprintBindingServer`（现约 :229） | 仅原始协议客户端 | 重启后重新 `dialRaw`/`hostLogin`/`hostOpen`，旧 raw 连接不再使用；无 stale-online 等待。**安全，不改语义**；已加审计注释，`-count=10` 通过。 |
| `qa_persistence_test.go` `TestQA04_ClientHostOfflineRestartAndDelete`（现约 :485） | 4 个真实 `client.Manager` 自动重连 | 唯一存在旧在线状态竞态的调用点，**改为 `restartWithClients` 屏障 + revision 新鲜度断言**。 |

**类似 stale-online 等待审计（未发现其它需要修改的竞态）**：其余 `StopNetwork→StartNetwork` 等待（`qa_profile_tray_test.go:259-262`、`qa_persistence_test.go:500-511`、`qa_persistence_test.go:708-724`、`qa_fingerprint_test.go:381-389`）均先由 `StopNetwork` 同步把运行态置 `stopped/Connected=false`，或使用已关闭旧 Manager 后新建的 Manager（`qaClient.reopen` 重建实例，新运行态为 stopped/connecting），不存在旧 `StateOnline` 可满足的条件；`qa_relay_test.go:188-194/322-327`、`qa_profile_tray_test.go:378-385`、`qa_persistence_test.go:445-449` 均为 `close()/reopen()` 后的新 Manager 或新会话；`qa_fingerprint_test.go` 其它等待为角色/终态变化事件/终态条件，非重启恢复。以上均保持原断言，无需改动。

**修复后压力与稳定验证**：

| 命令 | 结果 | 关键证据 |
|---|---|---|
| `scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50 -v` | **exit 0；50 PASS / 0 FAIL**；`ok … 16.999s`（墙钟 18.7s） | 日志 `.tools/tmp/qa-021-fenced-qa04-count50.log` |
| 同上 `-count=200 -v` | **exit 0；200 PASS / 0 FAIL**；`ok … 59.379s`（墙钟 60.6s） | 与修复前同量级（基线 35/200 FAIL）直接对照；日志 `.tools/tmp/qa-021-fenced-qa04-count200.log` |
| `scripts/go.ps1 test ./tests/ -run '^(TestQA04_PersistenceServer\|TestQA03_FingerprintBindingServer)$' -count=10 -v` | **exit 0**；`TestQA04_PersistenceServer` 10 PASS、`TestQA03_FingerprintBindingServer` 10 PASS；`ok … 26.270s`（墙钟 27.7s） | 两处 raw 客户端 restart 各 10 轮全过；日志 `.tools/tmp/qa-021-restart-raw-count10.log` |
| `scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v` | **exit 0**；最终代码随机种子 `1798139820621137600`；36 个顶层测试 ×2 = **72 PASS / 0 FAIL**；`ok … 131.734s`（墙钟 133.6s） | QA04 两轮 0.29s/0.29s；最终日志 `.tools/tmp/qa-021-tests-count2-shuffle-final.log`；此前同套（仅少最后一处静态正则自检）seed `1798139230629349800` 也 72 PASS（`ok … 133.225s`，日志 `.tools/tmp/qa-021-tests-count2-shuffle.log`） |

### 9.3 LN-002：独立 QA 回归（真实 server + `client.Manager`，以及真实 CLI 一次性 OS 子进程）

上游 t2 已修复：成员初始 `INVITE_LIST` 在 `onNetworkOnline` 之前同步并应用、事件代次保护、角色变化主动重拉、`Status.Invites` 读取时按当前角色二次过滤、`RefreshNetwork` 不再静默吞邀请同步错误、CLI `invite list` 同步 `RefreshNetwork`、client/CLI `2.0.1`。QA 不引用实现内部符号/测试钩子，只在 `tests/` 新增独立回归（`tests/qa_ln002_invite_sync_test.go`）：

**A. `TestQA02_LN002MemberInviteHistoryImmediateAtReady`（真实进程内 server v2 + 真实 `client.Manager`，公共 API）**

场景：房主 H active(1d)；成员 m（管理员）、n（另一管理员）、p（玩家）、g（访客）通过同一有效邀请加入后由房主改角色。构造包含三种状态的真实历史：

- 管理员 m：A(7d admin) → 被 B(1d admin) 替换 → m 降玩家使 B `invalid/role_changed` → 玩家建 C(600 role player) → m 升回管理员使 C `invalid/role_changed` → 管理员建 D(3d admin active)。
- 玩家 p：P1(600 player) → 被 P2(600 player) 替换 → p 升管理员使 P2 `invalid/role_changed` → 管理员建 P3(7d admin) → p 降回玩家使 P3 `invalid/role_changed` → 玩家建 P4(600 player active)。
- 另一管理员 n：X(7d admin active)；访客 g 无记录。房主 H(1d host active)。

每轮以**一次性客户端**语义执行：`qaClient.reopen("")`（真实 `Close` 后对同一数据目录新建 Manager）→ `StartNetwork(nid)` → `WaitReady(ctx, nid)` 返回 → **同一调用栈立即读取一次 `Status(nid)`**（无 `sleep`、无轮询、无 `RefreshNetwork`、无测试钩子），同时核对 `Manager.Invites(nid)`、`CurrentInvite(nid)`/`Status.OwnInvite` 及 JSON 无 `code/key_hash/key` 字段：

| 视角 | 轮次 | 等待后立即期望的完整可见集合（精确状态/原因/邀请者/TTL） | 结果 |
|---|---|---|---|
| 管理员 m | 12 | 自己 4 条：A `replaced/replaced`(admin,7d)、B `invalid/role_changed`(admin,1d)、C `invalid/role_changed`(player,600)、D `active`(admin,3d)；加当前玩家 p 的 4 条 P1 replaced、P2 invalid/role_changed、P3 invalid/role_changed、P4 active，共 **8 条**；**不含**房主 H、另一管理员 X。`CurrentInvite`/`OwnInvite` = D active 码 | PASS |
| 玩家 p | 12 | 仅自己 4 条：P1 replaced(player)、P2 invalid/role_changed(player)、P3 invalid/role_changed(admin)、P4 active(player)；共 **4 条**；`CurrentInvite`/`OwnInvite` = P4 | PASS |
| 另一管理员 n | 4 | 自己 X active + 当前玩家 p 的 4 条 = **5 条**；不含同为管理员的 m 的任何记录与房主 H；`CurrentInvite`/`OwnInvite` = X | PASS |
| 访客 g | 4 | **0 条**；`CurrentInvite` 不存在、`OwnInvite=nil` | PASS |

共 **32 轮**全部在 `WaitReady` 返回后立即得到完整/正确的 `Status().Invites`；独立运行 `-count=1 -v` PASS（0.39s，编译+运行 4.2s，日志 `.tools/tmp/qa-021-ln002-manager.log`）；`-count=2 -shuffle=on` 最终两轮 0.34s/0.43s 均 PASS（此前一次 0.36s/0.44s 亦 PASS）。导入为访客的 `ImportInvite` 返回状态 `Invites` 也为空（不泄漏房主记录）。

**B. `TestQA02_LN002OneShotCLIInviteListSubprocess`（真实 `cmd/gamelink-client`OS 子进程）**

用当前源码把 `cmd/gamelink-client` `go build -trimpath` 到测试临时目录（不写仓库、不替换发布二进制），随后**每条命令都是一个全新 OS 进程**（真实 DPAPI/平台指纹，进程退出即真实 Close；`--json` 输出解析）：

- `version`（文本）精确 `gamelink-client 2.0.1 (gamelink/2, ALPN gamelink/2)`；`version --json` → `version=2.0.1, alpn=gamelink/2, protocol=2`。
- 房主子进程：`host add` → `host trust` 探测 exit 3 → `host trust --fingerprint … --yes` → `host create`（32 位 nid、online）→ `invite new --ttl 1d` 得 H。
- 成员子进程：`import H` 为访客（返回状态 `Invites=[]`）→ 房主子进程 `member role --role admin` → 成员两个子进程 `invite new --ttl 7d`=A、`--ttl 1d`=B（A 被替换）。
- **管理员视角**：5 个全新子进程 `invite list --network nid --json` 每次立即得到 `A(replaced/replaced, inviterRole=admin,7d) + B(active, admin,1d)`，共 2 条；**不含房主 H**；原始输出小写不含 `"code"`/`key_hash`/`"key"`。`invite show --json` 返回当前 active B。
- 房主子进程 `member role --role player`（B→`invalid/role_changed`）→ 成员子进程 `invite new --ttl 600`=C active（role player）。
- **玩家视角**：6 个全新子进程 `invite list --json` 每次立即得到自己的 `A(replaced/replaced, admin,7d) + B(invalid/role_changed, admin,1d) + C(active, player,600)`，共 3 条；`invite show --json` 返回当前 active C。
- 房主子进程 `invite list --json` 看到全部 4 条：H(active,host) + A(replaced) + B(invalid/role_changed) + C(active,player)。

结果 PASS（独立运行 5.13s，`ok … 5.205s`，日志 `.tools/tmp/qa-021-ln002-cli.log`；最终代码 `-count=2 -shuffle=on` 两轮 2.88s/3.15s PASS，此前一次 2.81s/2.73s 亦 PASS；无 `.git` 副本完整 tests 中也 PASS）。CLI 子进程使用平台真实指纹（同机只能一个成员身份），故以同一成员的角色变化覆盖管理员/玩家两视角；多成员可见范围由 A 的进程内多成员用例覆盖。**未发现产品缺陷**；未修改 `cmd/`、`client/`。

### 9.4 版本/部署断言与发布候选只读核对

**测试/文档断言更新（仅 `tests/`）**：

- `tests/qa_general_test.go`：`client.ClientVersion` 期望 `2.0.0 → 2.0.1`（协议常量仍 `ProtocolVersion=2`、`ALPN=gamelink/2`、`DatagramVersion=2`）。
- `tests/qa_harness_test.go`：原始协议驱动自报 `HELLO.ClientVersion` `2.0.0 → 2.0.1`（独立于 client 包）。
- `tests/qa_repo_review_test.go`：
  - Dockerfile 静态断言 `ARG VERSION=0.2.0 → 0.2.1`；其余 `EXPOSE 8443/udp`、非 root `USER 65532:65532`、`VOLUME/WORKDIR/HEALTHCHECK/ENTRYPOINT/CMD`、scoped COPY、compose/systemd/示例配置断言全部保持并通过。
  - 子测试 `version_metadata_v020` → `version_metadata_v021`：`desktop/wails.json info.productVersion=0.2.1`；`desktop/build/windows/info.json fixed.file_version/product_version=0.2.1.0`，`0804/0409` 的 `FileVersion/ProductVersion` 均 `0.2.1`；`desktop/frontend/package.json version=0.2.1`；新增 `desktop/frontend/package-lock.json` 顶层与 `packages[""].version` 均 `0.2.1`。
  - 新增版本一致性断言：协议 `2/gamelink/2/datagram2`；`client.ClientVersion=="2.0.1"`；`cmd/gamelink-server/main.go` 含 `const defaultVersion = "0.2.1"`；`.github/workflows/ci.yml` 含 `--build-arg VERSION=0.2.1`；`cmd/gamelink-client/main.go` 仍用 `client.ClientVersion` 与 `gamelink/%d` 输出版本。
  - `allowedSpecialIPs` 加入 `"0.2.1.0"`（保留 `"0.2.0.0"` 历史版本号特例与其它既有特例），避免 README/info.json 固定版本号被公网 IPv4 扫描误报。
  - `qaScannerSelfFiles` 加入归档 `tests/QA-REPORT-v0.2.0.md`（历史报告含模式说明/脱敏摘录，与现有 `QA-REPORT.md`/`QA-REPORT-v0.1.1.md` 同例；扫描范围未缩小，候选集仍含全部源码/文档/配置/脚本/前端资源）。
- `tests/doc.go`：更新为 v0.2.1 测试地图（列出新 LN-002 回归、`restartWithClients` 屏障、LN-001 静态同步）。
- 当前报告版本描述：标题/指引更新为 v0.2.1（v0.2.0 基线原文归档）；原文历史数值仅作基线保留。

**实际产物只读核对（QA 未重建 exe、未启动 exe、未改 `dist/`）**：

| 检查 | 实测值 | 结论 |
|---|---|---|
| `dist/GameLink.exe` 大小/时间/SHA-256 | 15,794,176 字节（15.06 MB）；mtime 2026-12-25 02:48:18；SHA-256 `E2BA25A36B740E3D4F4BBFAC99CA8C0887B5BB18CF3F3E6B771CC6D660BD7434` | 与 t3 交付一致 |
| `desktop/build/bin/GameLink.exe` | 大小/时间/SHA-256 与 `dist` 完全相同（15,794,176 / 2026-12-25 02:48:18 / `E2BA25A3…7434`） | 两处同哈希同 mtime |
| PE 版本资源（`Get-Item … .VersionInfo`） | `FileVersion=0.2.1`、`ProductVersion=0.2.1`、`FileVersionRaw=0.2.1.0`、`ProductVersionRaw=0.2.1.0`；`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端` | 与 `info.json` 断言及 t3 报告一致 |
| 旧 v0.2.0 发布物 | `dist/` 仍保留 `game-link-v0.2.0-source.tar.gz`/`.zip`、`RETEST-HANDOFF-v0.2.0.md`、`SHA256SUMS`（270 字节，旧列表），QA 未触碰 | v0.2.1 归档/校验和/任务书由后续 docs/release 产出；当前 `SHA256SUMS` **尚未**反映新 exe |
| `scripts/check.ps1` 内 `cmd/gamelink-server` 测试 | `ok …/cmd/gamelink-server 0.638s`（期望精确 `gamelink-server 0.2.1 (protocol v2)`） | server 版本行为测试通过 |
| Docker 实跑 | `TestQA10_DeployStaticReview/docker_runtime_availability`：`DOCKER-UNAVAILABLE`（本机无 docker CLI） | 仅静态断言通过；真实 Docker NOT RUN |

**观察（非产品缺陷、不属 `tests/` 范围）**：截至本轮 QA 复验时（03:12 左右）根 `README.md` 与通用 `docs/release.md`、`docs/architecture.md`、`docs/security.md`、`docs/faq.md`、`docs/development.md` 等仍是 v0.2.0/`GLFILE1` 口径（`README.md` 中旧版本字样 42 行、新版本 0 行；`docs/development.md` 38 行旧版本 + 2 处 `GLFILE1`；`docs/security.md` 19 行旧版本 + 1 处 `GLFILE1`）。这些属 `t5/docs-dev` 待办，QA 未修改；`tests/` 当前扫描在当时的候选集上通过。docs/release 同步时须改为 v0.2.1/server 0.2.1/client/CLI 2.0.1、`GLFILE2`、新 exe 大小/哈希/PE 并新增 v0.2.1 说明与聚焦 Linux 复测任务书。

### 9.5 v0.2.1 实跑命令与结果（证据日志均在忽略目录 `.tools/tmp/qa-021-*.log`）

| 命令（工作区根，除注明外） | 退出码 | 结果/耗时 | 证据摘要 |
|---|---|---|---|
| `pwsh -NoProfile -File scripts/check.ps1`（最终代码） | **0** | 墙钟 74.6s | `[ok] gofmt`、`[ok] go vet`、`[ok] go test`、`[ok] go build`；各包：`client 4.388s`、`cmd/gamelink-client 0.664s`、`cmd/gamelink-server 0.638s`、`pkg/config 0.097s`、`pkg/invite`/`pkg/protocol`/`pkg/transport`/`pkg/zbase32` cached（此前同轮通过）、`server 22.545s`、`tests 69.142s`；`.tools/tmp/qa-021-check-root-final.log`（自检增强前同套亦 exit 0：墙钟 71.6s，`.tools/tmp/qa-021-check-root.log`） |
| `pwsh -NoProfile -File desktop/scripts/check.ps1` | **0** | 墙钟 14.5s | `[5/5] [ok] 桌面端质量门全部通过`；`tsc --noEmit` 通过；vitest `Test Files 7 passed (7)` / `Tests 67 passed (67)`（Duration 8.65s）；vite build `✓ built in 366ms`：`dist/assets/index-C1s5QWEs.js 361.58 kB │ gzip 112.13 kB`、CSS 92.02 kB；Go gofmt/vet/test（desktop/shell 此步 cached）；`.tools/tmp/qa-021-check-desktop.log` |
| 桌面 Go 无缓存：cwd `desktop`，设置工作区 `GOROOT/GOPATH/GOCACHE/GOTMPDIR` 等后 `.tools/go/bin/go.exe test ./... -count=1 -v` | **0** | 墙钟 3.8s | `ok …/desktop 2.284s`：`TestDesktopIntegrationV2FullFlow 1.64s`、`…CloseReleaseAndRestart 0.27s`、`…MemberInviteHistoryAtOnline 0.27s` + 6 单测全 PASS；`ok …/desktop/shell 0.096s`：13 用例全 PASS；`.tools/tmp/qa-021-desktop-go-nocache.log` |
| `scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v`（最终代码） | **0** | 墙钟 133.6s；`ok …/tests 131.734s` | shuffle seed `1798139820621137600`；36 顶层 ×2 = **72 PASS / 0 FAIL**；`TestQA02_LN002…AtReady` 0.34s/0.43s、`…CLIInviteListSubprocess` 2.88s/3.15s、`TestQA04_ClientHostOfflineRestartAndDelete` 0.29s/0.29s、`TestQA09_SecretStoreMagicSync` 0.00s×2、`TestQA09_SourceCopyWithoutGit` 33.49s/30.83s 均 PASS；`.tools/tmp/qa-021-tests-count2-shuffle-final.log`（此前同套 seed `1798139230629349800`：72 PASS，`ok … 133.225s`，墙钟 134.5s，`.tools/tmp/qa-021-tests-count2-shuffle.log`） |
| 修复前基线 QA04：`… -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=30 -v` | 0 | `ok … 11.797s`；30 PASS/0 FAIL | 未触发；`.tools/tmp/qa-021-baseline-qa04.log` |
| 修复前基线 QA04：同上 `-count=200`（未加 `-v`） | **1** | `FAIL … 54.971s`；**35 FAIL** / 165 隐式通过 | 35 FAIL 全部 `qa_persistence_test.go:484` EOF/强制关闭；`.tools/tmp/qa-021-baseline-qa04-count200.log` |
| 修复后 QA04：`… -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50 -v` | **0** | `ok … 16.999s`；**50 PASS / 0 FAIL** | `.tools/tmp/qa-021-fenced-qa04-count50.log` |
| 修复后 QA04：同上 `-count=200 -v` | **0** | `ok … 59.379s`（墙钟 60.6s）；**200 PASS / 0 FAIL** | `.tools/tmp/qa-021-fenced-qa04-count200.log` |
| raw restart 多轮：`… -run '^(TestQA04_PersistenceServer\|TestQA03_FingerprintBindingServer)$' -count=10 -v` | **0** | `ok … 26.270s`（墙钟 27.7s） | 两个测试各 10 PASS / 0 FAIL；`.tools/tmp/qa-021-restart-raw-count10.log` |
| QA09/QA10/LN-002 聚焦（最终代码）：`… -run 'TestQA09_RepositoryHygieneAndSecretScan\|TestQA09_RuntimeArtifactsContainNoKeys\|TestQA09_SecretStoreMagicSync\|TestQA10_DeployStaticReview\|TestQA02_LN002' -count=1 -v` | **0** | `ok … 3.773s`（墙钟 4.9s） | 全部 7 个测试 PASS；`TestQA02_LN002…AtReady` 0.42s、`…CLIInviteListSubprocess` 2.77s；见下条明细；`.tools/tmp/qa-021-qa09-qa10-ln002-final.log`（自检增强前同套 `ok … 5.651s`，墙钟 7.4s，`.tools/tmp/qa-021-qa09-qa10-ln002.log`） |
| 其中 QA09 仓库卫生/敏感扫描（最终候选集） | PASS | 0.42s | `candidates=251 textScanned=239 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=32`；合成向量精确放行、真实密钥检查未放宽；PNG/ICO 二进制扫描、`.gitignore` 规则、忽略产物未跟踪均通过 |
| 其中 QA09 运行期产物（Windows） | PASS | 0.06s | server debug 日志 756 字节无敏感材料；host `backend=dpapi secret store=secrets.dat` 1 个其它文件无明文；guest 同后端 2 个其它文件无明文；仓库根无运行期文件 |
| 其中 `TestQA10_DeployStaticReview` | PASS | 0.01s | `dockerfile`（含 `ARG VERSION=0.2.1`）、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v021` 全 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE` |
| 其中 `TestQA09_SecretStoreMagicSync` | PASS | 0.00s | `GLFILE2`（`file-test-fallback/secrets.json` 0600 断言）与 `GLDPAPI2`（`dpapi/secrets.dat`）实现源码与 QA 断言一致 |
| Linux 交叉（`GOOS=linux GOARCH=amd64 CGO_ENABLED=0`）：`scripts/go.ps1 build ./...`、`vet ./...`、`test -c -o .tools/tmp/qa-021-linux/<name>.test ./<pkg>`（tests、client、server、cmd/gamelink-client、cmd/gamelink-server、pkg/protocol、pkg/invite、pkg/config、pkg/transport）、`go list ./client` | 全部 **0** | 14.5s | build/vet 通过；9 个 Linux 测试二进制生成（ELF `7F 45 4C 46`；`tests.test` 15,775,216 字节等）；`go list` Linux client GoFiles 含 `secret_other.go`/`fingerprint_other.go`、Ignored 含 `*_windows.go`；`.tools/tmp/qa-021-linux-cross.log`（二进制随后已清理） |
| 无 `.git` 源码副本：从 `git ls-files -co --exclude-standard` 复制 **251** 文件到 `.tools/tmp/qa-021-nogit-copy`（`hasGitDir=False`，含 15 个 `tests/` 文件），在该副本 cwd 下以 `GAMELINK_QA_COPY_CHILD=1` 运行 `.tools/go/bin/go.exe test ./tests/ -count=1 -v -timeout 15m` | **0** | `ok …/tests 35.990s`（墙钟 38s） | 35 PASS + 1 SKIP（仅 `TestQA09_SourceCopyWithoutGit` 因 child 防递归跳过），0 FAIL；包含完整 `tests/`（QA01–QA10、LN-002 Manager 32 轮与真实 CLI 子进程、QA04 屏障重启、QA09 无 git 文件遍历回退卫生扫描、QA10）；副本随后已删除；`.tools/tmp/qa-021-nogit-copy-tests.log` |
| 自动化 `TestQA09_SourceCopyWithoutGit`（在仓库 `tests` 套件及 `check.ps1` 中） | PASS | 独立 35.57s；`-count=2` 两轮最终 33.49s/30.83s（此前 33.92s/32.98s） | 测试自身复制候选源文件到临时无 `.git` 目录，运行 `go build ./...`、`go test ./pkg/... ./server/... ./client/... ./cmd/...`、关键 QA01/02/03 + QA09 卫生扫描全部通过 |
| `gofmt -l tests` / `scripts/go.ps1 vet ./tests/` | 0 / **0** | — | gofmt 无输出；`tests/`、`tests+desktop` 全部格式/静态检查干净 |
| 只读产物核对：PowerShell `Get-Item/Get-FileHash/VersionInfo`（见 §9.4） | — | — | SHA-256、大小、mtime、PE 四字段与 t3 报告一致 |

**环境限制确认**：本机无 `docker` CLI（QA10 记录 `DOCKER-UNAVAILABLE`）；无 `gcc`/`clang`/`cc`，Go `-race` 需 cgo 无法运行（与 v0.2.0 基线相同，未执行）；无 Linux 运行环境/WSL 可执行 Linux 测试二进制（仅交叉编译）。

### 9.6 v0.2.1 未实跑边界（不得写成已通过）

1. **真实 Linux 上的 `GLFILE2`/`file-test-fallback` 运行分支**：`secrets.json` 0600 权限、`GLFILE2` 魔数断言与日志、Linux 全套 `tests` 运行、Linux `-race` —— **NOT RUN**；本机仅源码静态核对、Linux `build/vet/test -c` 交叉编译通过。待聚焦 Linux 复测任务书在真实 Linux 主机验证。
2. **真实 Docker 构建/运行/compose/healthcheck/只读根文件系统/host 网络/8443udp**：`docker` 不可用，仅静态审查通过；**NOT RUN**。
3. **真实 systemd 部署**（非 root + `CAP_NET_BIND_SERVICE` 绑定 443/udp、`ProtectSystem=strict`、SIGTERM 重启恢复）：仅静态审查；**NOT RUN**。
4. **Go `-race`**：本机无 C 编译器；**NOT RUN**（并发正确性仅由压力多轮、`-count=2 -shuffle=on`、并发 Close 测试与代码审计间接覆盖）。
5. **真实 Windows 桌面交互**：真实 `dist/GameLink.exe` 启动、WebView2 窗口、通知区托盘点击/动态菜单、通知气泡、真实 OS 关机/注销 `WM_QUERYENDSESSION`、SmartScreen/签名/杀软 —— QA 未启动 exe（仅核对哈希/PE/静态+前端/Go 集成测试）；**NOT RUN**。
6. **公网/WAN、跨 NAT/防火墙、真实多台设备、公网 QUIC 抗丢包/路径 MTU**：所有端到端均在本机 127.0.0.1/回环段；**NOT RUN**。
7. **独立 OS 进程的真实 `gamelink-server` 重启与真实 CLI 子进程**：真实 CLI 子进程已由 QA 新增用例覆盖；服务端持久化重启仍为进程内真实 `server.New→Shutdown→New`（同状态文件/端口/证书），桌面端集成用真实子进程服务端由 t3 覆盖；QA 未另行 `os/exec` 启动服务端二进制。**QA 侧未新增真实 server 二进制重启脚本**。
8. **真实硬件指纹变化、第三方依赖/供应链审计**：测试用合成指纹；不在本轮范围。

### 9.7 v0.2.1 聚焦复现命令

```powershell
# LN-001 静态防漂移 + Windows 运行期产物 + 部署/版本静态审查
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA09_SecretStoreMagicSync$' -count=1 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_RuntimeArtifactsContainNoKeys|TestQA10_DeployStaticReview' -count=1 -v

# LN-002 独立回归（进程内 Manager + 真实 CLI 一次性 OS 子进程）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA02_LN002' -count=1 -v

# LN-003 压力与 raw 重启多轮（-count=50 为必跑；-count=200 为基线对照的更强压力）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=50 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA04_PersistenceServer|TestQA03_FingerprintBindingServer)$' -count=10 -v

# 稳定全量 + 质量门
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v
pwsh -NoProfile -File scripts/check.ps1
pwsh -NoProfile -File desktop/scripts/check.ps1

# Linux 交叉（只编译/静态检查，不执行）
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
pwsh -NoProfile -File scripts/go.ps1 build ./...
pwsh -NoProfile -File scripts/go.ps1 vet ./...
pwsh -NoProfile -File scripts/go.ps1 test -c -o .tools/tmp/qa-linux-tests.test ./tests/
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED
```

### 9.8 对后续任务（`t5/docs-dev` 与发布）的输入

- **文档同步（t5 待办，非 QA 修改范围）**：根 `README.md`、`docs/release.md`、`docs/architecture.md`、`docs/security.md`、`docs/faq.md`、`docs/development.md` 等仍是 v0.2.0 口径（含 `GLFILE1` 两处于 `docs/development.md`、一处于 `docs/security.md`），须更新为 v0.2.1 / server `0.2.1` / client·CLI `2.0.1` / 协议 `gamelink/2`、密钥回退魔数 `GLFILE2`、新 exe `15,794,176` 字节 / SHA-256 `e2ba25a3…7434` / PE `0.2.1`（固定 `0.2.1.0`）；新增 v0.2.1 发布说明/升级与复测任务书，并明确本报告 §9.6 未实跑边界。历史 v0.2.0 文档可作为归档保留并标注历史。
- **发布归档**：`dist/SHA256SUMS`、v0.2.1 源码归档、v0.2.0→v0.2.1 变更说明与聚焦 Linux 复测任务书尚未由 QA 生成（QA 不改 `dist/` 旧归档/旧校验和）。发布整合需纳入 `tests/QA-REPORT-v0.2.0.md` 与 `tests/QA-REPORT.md`、`tests/qa_ln002_invite_sync_test.go` 等新文件，并以最终文档状态再跑一次 `scripts/check.ps1` 与 `tests -run 'TestQA09_|TestQA10_'`（QA 已在此前候选集上通过，文档变动后请由 docs/release 复跑扫描）。
- **可引用的 v0.2.1 QA 结论范围**：§9.0–§9.5 的 Windows 本机实跑范围；LN-001 仅测试/报告同步与静态+交叉编译验证，LN-002/003 回归通过；不将 §9.6 未实跑项写成已通过。

### 9.9 v0.2.1 本次变更文件（仅 `tests/`）

| 文件 | 变更 |
|---|---|
| `tests/qa_repo_review_test.go` | LN-001 `GLFILE2` 断言/正则/日志与常量；新增 `TestQA09_SecretStoreMagicSync`；归档自扫描名单；`allowedSpecialIPs` 加 `0.2.1.0`；`ARG VERSION=0.2.1`；`version_metadata_v021`（wails/info/package/lock 0.2.1、server/client/CI 版本与协议断言） |
| `tests/qa_general_test.go` | `ClientVersion` 期望 `2.0.1` |
| `tests/qa_harness_test.go` | raw HELLO `2.0.1`；拆分 `shutdownServer`/`startServerAfterRestart`；新增 `qaReconnectClient`、`qaLeftOldOnlineSession`、`restartWithClients`、`waitClientsObservedDisconnect`，`restart()` 文档限定 raw 场景 |
| `tests/qa_persistence_test.go` | QA04 改用 `restartWithClients`；新增重启前在线/快照校验、重启后 `Revision >= 重启前+1` 新鲜度断言；raw-only `env.restart()` 审计注释 |
| `tests/qa_fingerprint_test.go` | raw-only `env.restart()` 审计注释（行为/断言未改） |
| `tests/doc.go` | v0.2.1 测试地图更新 |
| `tests/qa_ln002_invite_sync_test.go` | **新增**：LN-002 独立回归（Manager 32 轮 + 真实 CLI OS 子进程） |
| `tests/QA-REPORT-v0.2.0.md` | **新增**：v0.2.0 QA 报告逐字节归档（63,126 字节，SHA-256 `6A950B16…A0B2A`） |
| `tests/QA-REPORT.md` | 标题/指引更新 v0.2.1；两处 `GLFILE1→GLFILE2`；追加本章 §9（修复/证据/边界/命令/变更） |

---

## 10. v0.2.2 测试稳定性补丁：补救与独立复验（2026-12-25）

> 角色：独立测试工程师（`qa`，任务 `t4 / qa-verify-022`，attempt `d4300bbc-3ccd-4716-8e77-557fee741842`）。
> 验证时间：2026-12-25 11:42 – 12:03（Asia/Shanghai），Windows 11 x64 本机。
> 范围：**仅修改 `tests/`**（`tests/*.go` 测试/包说明与 QA 报告）；未修改任何实现/共享包/服务端/客户端/CLI/桌面端/部署/根文档/发布产物。上游交付：`t1/client-test-lnr021`（LN-R021-01 测试同步修复 + client/CLI 2.0.2）、`t2/server-version-022`（server/Docker/CI 版本元数据 0.2.2）、`t3/desktop-v022`（桌面 0.2.2 + 重建单 exe）；本报告只记录 QA 独立核对与实跑到的行为/证据。
> 报告归档：v0.2.1 QA 报告全文（101,708 字节，SHA-256 `F79910D6765C990C56CD5D1D7E7B6B668B20426577FC02F0185FE4B846FA95B3`）逐字节归档为 `tests/QA-REPORT-v0.2.1.md`；`tests/QA-REPORT-v0.2.0.md`（63,126 字节，`6A950B16…A0B2A`）与 `tests/QA-REPORT-v0.1.1.md`（74,105 字节，`4023FC22…4F52`）保持原样未动。

### 10.0 v0.2.2 结论

**PASS（Windows 本机可执行范围）**：v0.2.2 是**测试稳定性补丁**——LN-R021-01 仅修复 `client` 测试的跨客户端同步等待（同类测试同步审计一并完成），产品 runtime 除版本字符串/注释/帮助横幅外无任何改动；QA 版本/部署断言已同步到 server `0.2.2`、client/CLI `2.0.2`、desktop `0.2.2`（固定 `0.2.2.0`）、Dockerfile/CI `ARG VERSION=0.2.2`，协议仍为 `gamelink/2`（`ProtocolVersion=2/ALPN=gamelink/2/DatagramVersion=2`），`GLFILE2` 回退容器断言与 Windows `GLDPAPI2` 严格断言均未放宽。全套回归、压力、无 `.git` 副本与 Linux 交叉编译全部通过；**未发现新的需要实现方返工的产品缺陷**，无需阻断下游 `t5/docs-v022` 与 `t6/release-v022`。

**未实跑边界（不得写成已通过）**：真实 Linux 多轮 **`-race`**（本机无 gcc/`CGO_ENABLED=0`，`-race` 连启动都被拒绝）、真实 Linux 上 `GLFILE2`/`file-test-fallback` 运行分支、真实 Docker/systemd 部署、**v0.2.0→v0.2.2 数据保留升级路径**、真实 WebView2/托盘/OS 关机、真实硬件指纹、公网/WAN 均 **NOT RUN**，详见 §10.4。

| 项 | 状态 | 结论与关键证据 |
|---|---|---|
| **LN-R021-01** client 重启恢复测试在并发下未等 host 快照就 `LockTunnel` | **产品侧无需修复（纯测试同步）；t1 测试修复已交付；独立复验 PASS（非 race），真实 `-race` 仍待外部复测** | `client/lifecycle_restart_test.go` 在 `host.mgr.LockTunnel(ctx, nid, lockedSID)` 前调用 `waitForTunnelInSnapshot(t, host.mgr, nid, lockedSID, 5*time.Second, …)`：轮询**公开 `host.mgr.Status(nid)`**，仅当 `HasSnapshot && FindTunnel(lockedSID)` 且 `Name=="AliceLocked"`、`OwnerType=member`、`OwnerID=aliceID`、`Enabled && Lock==nil`、`Alice=admin`、`st.MyRole=host` 全部成立才返回；超时 5s 则 `t.Fatalf` 并打印快照诊断。非固定 sleep、非弱化断言（`git diff --numstat`：`+12/-0`，后续 `LockTunnel` 失败分支与重启/恢复/回环断言原样保留）。同类审计：`testenv_test.go` 新增两个快照等待助手，`cluster.join`/`setRole` 与 `roles_invites_test.go`、`tray_test.go`、`tunnels_test.go` 的跨客户端操作前均补同类等待，只增测试同步、未删/未放宽任何产品断言。修复文件实跑 `-count=100` → **100 PASS / 0 FAIL**；client 全包 `-count=5 -shuffle=on` → **130 PASS / 0 FAIL**；三处同类同步测试各 `-count=50` → **150 PASS / 0 FAIL**。**真实 Linux 多轮 `-race` NOT RUN**（§10.1、§10.4）。 |
| 产品 runtime 是否仅版本字符串变化 | **PASS（只读 diff 审计）** | `git diff -U0 -- '*.go' ':(exclude)*_test.go' ':(exclude)desktop/frontend/*'`（非测试 Go 源码）只有：`client/client.go` 注释 + `ClientVersion 2.0.1→2.0.2`；`cmd/gamelink-client/main.go` 注释 + 帮助横幅 `v0.2.1→v0.2.2`；`cmd/gamelink-server/main.go` 注释 + `defaultVersion 0.2.2`；`desktop/backend.go` `appVersion 0.2.2`；`desktop/live_backend.go` 注释。**无运行逻辑/依赖/协议/存储/加密改动**；证据 `.tools/tmp/qa-022-runtime-diff.txt`（§10.1）。 |
| 版本/部署断言与运行时版本 | **已同步并 PASS** | QA 断言更新为 server `0.2.2`、desktop `0.2.2`（固定 `0.2.2.0`）、client/CLI `2.0.2`、协议仍 `gamelink/2`；QA10 子测试重命名 `version_metadata_v021 → version_metadata_v022`，新增 `desktop/backend.go appVersion=="0.2.2"` 与 CLI 帮助横幅 `v0.2.2` 一致性断言；Dockerfile `ARG VERSION=0.2.1→0.2.2`、CI `--build-arg VERSION=0.2.2`、`package-lock` 根/包版本 `0.2.2`；`allowedSpecialIPs` 加 `0.2.2.0`（保留历史 `0.2.0.0`/`0.2.1.0`）；`GLFILE2`/`GLDPAPI2` 断言未放宽。临时构建实际运行：`gamelink-server 0.2.2 (protocol v2)`、`gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`、`--json version` `version=2.0.2/protocol=2/alpn=gamelink/2`、帮助横幅含 `v0.2.2`（§10.2）。 |
| 发布候选 `dist/GameLink.exe` | **只读核对一致（QA 未重建、未启动 exe）** | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 同为 **15,794,176 字节 / 15.06 MB**、mtime **2026-12-25 11:39:37**、SHA-256 `C321AA3E0B500514A18BA1EDB02650ED5DD49879C5016AE20A3A59767EF2E71B`；PE `FileVersion=ProductVersion=0.2.2`、`FileVersionRaw=ProductVersionRaw=0.2.2.0`、`ProductName=Game Link（鸽链）`；与 t3 交付说明及 `desktop/README.md` §1.8/§2 一致。旧 v0.2.1 归档/`SHA256SUMS`/`RETEST-HANDOFF-v0.2.1.md` 未被 QA 触碰（§10.2）。 |
| 全套验证 | **PASS（实跑范围）** | 根 `scripts/check.ps1` exit 0（墙钟 91.2s）；`desktop/scripts/check.ps1` exit 0（14.1s，tsc + vitest 67/67 + vite build + Go gofmt/vet/test）；桌面无缓存 Go `go test ./... -count=1 -v` exit 0（22 顶层 PASS/0 FAIL，含 3 个真实集成测试）；`tests -count=2 -shuffle=on` exit 0（seed `1798170701351905500`，36 顶层×2=**72 PASS/0 FAIL**）；QA04 压力 `-count=100` **100 PASS/0 FAIL**；其余 6 个 restart 相关测试各 `-count=10`（**60 PASS/0 FAIL**）；LN002 既有回归（tests 6 PASS、client 50 PASS、desktop 5 PASS）；QA09/QA10/SecretStoreMagicSync PASS；无 `.git` 副本完整 `tests`（35 PASS + 1 SKIP/0 FAIL）；Linux `build/vet/test -c` 9 包全部 exit 0。详见 §10.3。 |

### 10.1 LN-R021-01：独立审计测试同步修复（仅测试侧）

**缺陷回顾（t1 交付说明，QA 代码审计复核）**：旧版 `TestServerRestartAndClientRestartRecovery` 在 Alice `CreateTunnel("AliceLocked")` 返回后立即调用 `host.mgr.LockTunnel(ctx, nid, lockedSID)`。`LockTunnel` 发请求前会按**房主本机快照**预检隧道存在性、所有者角色与锁级别；而 Alice 的 `CreateTunnel` 返回只保证服务端已接受且 Alice 自己应用了响应快照，服务端广播的新隧道事件在 `-race` 并发负载下可能尚未应用到 host 缓存，导致本地预检直接返回 `TUNNEL_NOT_FOUND`（请求未到服务端）。结论：**产品权限/预检语义正确，问题在测试未等待跨客户端快照同步**。

**修复点逐项核对（`client/lifecycle_restart_test.go`，`git diff --numstat` = `12 0`）**：

- 位置：`lockedSID := aliceOwn[0].ServiceID.String()` 之后、`host.mgr.LockTunnel(ctx, nid, lockedSID)` 之前（现约 :229–:243）。此时 Alice 仅创建了 `AliceLocked` 一条隧道，`OwnTunnels` 首项即它，且等待条件按 `tt.Name == "AliceLocked"` 精确锁定。
- 调用：`waitForTunnelInSnapshot(t, host.mgr, nid, lockedSID, 5*time.Second, "host snapshot has AliceLocked (admin-owned, enabled, unlocked) before LockTunnel", cond)`。
- 助手实现（`client/testenv_test.go` 新增，`+67/-0`）：每轮读取**调用方公开 API** `m.Status(nid)`；仅当 `ok && st.HasSnapshot` 且 `st.FindTunnel(sid)` 命中时才求值 `cond`，满足即返回；否则以 `time.Sleep(10 * time.Millisecond)` 采样重试；到达 `timeout` 后 `t.Fatalf`，并在失败信息中输出 `snapshot/found/name/enabled/online/retained/lock/ownerRole/myRole/rev` 诊断。10ms 只是状态采样间隔，**不是**用固定 sleep 代替同步条件。
- 本例 `cond`：`tt.Name == "AliceLocked"`、`tt.OwnerType == protocol.OwnerTypeMember`、`tt.OwnerID==aliceID`、`tt.Enabled`、`tt.Lock == nil`，且 `st.FindMember(aliceID)` 存在、`Role==admin`、`st.MyRole==host`。即：只有房主本机快照**确实已包含** `AliceLocked` 且其所有权/角色/启用/未锁状态全部就绪，才会发起 `LockTunnel`——与 `LockTunnel` 本地预检所需前置条件一一对应，直接消除该竞态窗口。
- **未弱化断言**：`if _, err := host.mgr.LockTunnel(...); err != nil { t.Fatalf("host lock alice tunnel: %v", err) }` 及后续邀请/重启恢复/回环/中继回显/锁持久化断言全部原样保留；该文件 diff 只有新增 12 行（无删除、无改条件、无跳过）。

**同类测试同步审计（t1 已做，QA 逐文件复核；均为测试文件）**：

| 文件（diff 行数） | 新增的跨客户端同步等待（均以调用方本机公开快照满足条件为准，轮询 3–5s 超时，非固定 sleep） |
|---|---|
| `client/testenv_test.go`（+67/-0） | 新增 `waitForTunnelInSnapshot`、`waitForMemberInSnapshot` 两个通用快照等待助手；`cluster.join` 在返回前等房主快照包含新加入成员；`cluster.setRole` 在 `SetMemberRole` 前等房主快照包含目标成员（随后仍等目标客户端反映新角色）。 |
| `client/roles_invites_test.go`（+21/-1） | `c.setRole(t, nil, charlieID, admin)` 改为传入 `charlie`（先等 Charlie 自己看到新角色，避免其 `CreateTunnel` 本机预检 `FORBIDDEN`）；Alice 等自己快照看到 Charlie 为管理员后才做“管理员管理管理员 → FORBIDDEN”检查；Alice 等看到 Charlie 的 admin 隧道后才做锁/删/启停预检；Alice 等 Bob 为访客后才提升；Bob 等看到 Charlie 为管理员后才做玩家越权检查。唯一“删除 1 行”是 `setRole` 参数从 `nil` 改为 `charlie`，断言未改。 |
| `client/tray_test.go`（+18/-0） | host 等快照含 Alice 的 `A1`（admin-owned/enabled/unlocked/Alice admin/host 自身）后才 `LockTunnel`；Alice 等快照含 Bob 的 `B2`（player-owned/enabled/unlocked/Bob player/Alice admin）后才 `LockTunnel`。 |
| `client/tunnels_test.go`（+44/-4） | 等 host 快照含 Bob TCP 隧道（player-owned）后才做 `SetTunnelEnabled → FORBIDDEN` 检查；Alice 等看到 Bob 隧道 online 且 player-owned 后才 `LockTunnel`；host 等看到改名后 `BobTCP-renamed`（admin 锁、player-owned、offline）后才升级 host 锁；Alice 等看到 host 级锁后才做解锁/再锁 `FORBIDDEN` 检查；host 等看到 Alice 隧道 online（admin-owned/unlocked）后才锁；Alice+host 各自等看到 Charlie 的 `guest_retained` 隧道（Charlie guest）后才做“不可锁保留隧道 → FORBIDDEN”；Alice 等看到 Bob UDP 隧道（player-owned）后才删除；host 等看到 Alice admin 隧道后才删除；host 删除 Bob 剩余隧道前逐条等快照含该隧道（player-owned）。被替换的 4 行是旧 `waitTunnel(...)` 调用，替换后条件更严格（增加所有者/角色/锁状态），后续真实锁定/解锁/删除/配额/保留断言未弱化。 |

**产品 runtime 只读审计（证明“修复仅测试同步”）**：

- 非测试 Go 源码 `git diff -U0 -- '*.go' ':(exclude)*_test.go' ':(exclude)desktop/frontend/*'` 的**全部**增删行见 `.tools/tmp/qa-022-runtime-diff.txt`：仅 `client/client.go`（包注释、`ClientVersion` 常量）、`cmd/gamelink-client/main.go`（入口注释、帮助横幅版本字样）、`cmd/gamelink-server/main.go`（补丁注释、`defaultVersion`）、`desktop/backend.go`（`appVersion`）、`desktop/live_backend.go`（注释）——均为版本字符串/说明文字；另有 QA 自己的 `tests/doc.go` 包说明。无函数/控制流/锁/权限/协议/secret store 变更。
- t1 的 9 个文件为：`client/client.go`、`cmd/gamelink-client/main.go`、`cmd/gamelink-client/main_test.go`、`client/lifecycle_restart_test.go`、`client/roles_invites_test.go`、`client/testenv_test.go`、`client/tray_test.go`、`client/tunnels_test.go`、`docs/client-v2-api.md`；其中 `cmd/gamelink-client/main_test.go` 仅版本期望、`docs/client-v2-api.md` 为文档；桌面/服务端改动属 t3/t2 且同样仅版本元数据/注释/测试断言（见 §10.2）。

**独立实跑证据（Windows 本机，非 `-race`）**：

| 检查 | 命令（仓库根） | 结果 | 证据日志（`.tools/tmp/`） |
|---|---|---|---|
| 修复用例定向压力 | `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=100 -v` | **exit 0；100 PASS / 0 FAIL**；`ok …/client 29.517s`（墙钟 31.6s，单轮约 0.25s） | `qa-022-client-restart-count100.log` |
| client 全包多轮乱序 | `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -count=5 -shuffle=on -v` | **exit 0；130 PASS / 0 FAIL / 0 SKIP**（26 顶层×5，含 LN002 5 个用例与全部被同步的测试）；`ok …/client 27.806s`（墙钟 30.3s） | `qa-022-client-full-count5-shuffle.log` |
| 同步审计涉及的 3 个既有测试压力 | `pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^(TestInviteAndRoleLifecycle\|TestTrayToggleSemantics\|TestTunnelLockQuotaRetained)$' -count=50 -v` | **exit 0**；`TestInviteAndRoleLifecycle` **50 PASS/0 FAIL**、`TestTrayToggleSemantics` **50 PASS/0 FAIL**、`TestTunnelLockQuotaRetained` **50 PASS/0 FAIL**；`ok …/client 117.560s`（墙钟 120.5s） | `qa-022-client-synced-tests-count50.log` |
| 负向对照（**仅临时副本**，清理后不残留）：把无 `.git` 副本（`.tools/tmp/qa-022-nogit-copy`）的 `client/lifecycle_restart_test.go` 中新增的 12 行等待删掉后原样 `-count=100 -v` | 副本内 `.tools/go/bin/go.exe test ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=100 -v`（仓库工作区未改） | **exit 0；100 PASS / 0 FAIL**（`ok 23.826s`，墙钟 25.3s） | `qa-022-negctl-restart-count100.log` |
| 真实 `-race` 尝试 | `pwsh -NoProfile -File scripts/go.ps1 test -race ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=1 -v` | **exit 2：`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`**；本机 `CGO_ENABLED=0`，`gcc`/`cc`/`clang`/`x86_64-w64-mingw32-gcc` 均不存在 | `qa-022-race-attempt.log` |

**对负向对照的诚实解读**：在 Windows 非 `-race` 环境里，即使移除等待，原竞态在本机也无法触发（100/100 通过）；因此本机证据**不能**证明原始 `-race` 失败已被本机复现或已在本机证实消除。可以确认的是：① 修复代码确实以 `LockTunnel` 预检所需的同一组快照条件为等待门槛（代码审计）；② 修复后的用例在普通并发/压力下稳定 100/100、全包 5 轮乱序全绿；③ 等待没有以 sleep 替代同步，也没有弱化或跳过任何原有断言。**LN-R021-01 是否在真实 Linux `-race` 多轮下彻底消失，仍必须由外部 Linux 复测任务书执行后判定；本节不写成 `-race` 已通过。**

### 10.2 版本/部署断言同步、运行时版本核对与发布候选只读核对

**QA 测试/包说明同步（仅 `tests/`；diff 见 §10.7）**：

- `tests/qa_general_test.go`：`TestQA09_OldVersionIncompatible` 的 `client.ClientVersion` 期望 `2.0.1 → 2.0.2`；协议常量断言仍为 `ProtocolVersion=2/ALPN=gamelink/2/DatagramVersion=2`，`ConfigVersion/StateVersion=2` 不变。
- `tests/qa_harness_test.go`：原始协议驱动自报 `HELLO.ClientVersion` `2.0.1 → 2.0.2`（独立于 `client` 包；注释同步 v0.2.2）。
- `tests/qa_ln002_invite_sync_test.go`：真实 CLI 子进程版本期望 `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)`；`version --json` 期望 `version=2.0.2, alpn=gamelink/2, protocol=2`；注释/日志同步 2.0.2（LN-002 邀请历史断言本身未改）。
- `tests/qa_repo_review_test.go`：
  - `qaScannerSelfFiles` 加入归档 `tests/QA-REPORT-v0.2.1.md`（历史报告含模式说明/脱敏摘录，与 `QA-REPORT.md`/v0.2.0/v0.1.1 同例）；扫描范围未缩小，候选集仍含全部源码/文档/配置/脚本/前端资源。
  - `allowedSpecialIPs` 加入 `"0.2.2.0"`，保留历史 `"0.2.0.0"`、`"0.2.1.0"` 及其它既有特例（固定版本号/占位地址不是公网 IPv4，未放宽真实公网 IP 检查）。
  - QA10 `dockerfile` 子测试：`ARG VERSION=0.2.1 → 0.2.2`；其余 `EXPOSE 8443/udp`、`USER 65532:65532`、distroless nonroot、scoped COPY、健康检查、`compose`、`systemd_unit`、`server_example_config_v2` 断言全部保持并通过。
  - 子测试 `version_metadata_v021 → version_metadata_v022`：`desktop/wails.json info.productVersion=0.2.2`；`desktop/build/windows/info.json fixed.file_version/product_version=0.2.2.0`，`0804/0409` 的 `FileVersion/ProductVersion` 均 `0.2.2`；**新增** `desktop/backend.go` 正则断言 `appVersion\s*=\s*"0\.2\.2"`；`desktop/frontend/package.json version=0.2.2`；`desktop/frontend/package-lock.json` 顶层与 `packages[""].version` 均 `0.2.2`。
  - 版本一致性断言：协议 `2/gamelink/2/datagram2` 不变；`client.ClientVersion=="2.0.2"`；`cmd/gamelink-server/main.go` 含 `const defaultVersion = "0.2.2"`；`.github/workflows/ci.yml` 含 `--build-arg VERSION=0.2.2`；`cmd/gamelink-client/main.go` 仍用 `client.ClientVersion` 与 `gamelink/%d` 输出版本，**并新增**帮助横幅含 `Game Link（鸽链）v0.2.2 客户端核心命令行（gamelink/2）` 的断言。
  - `GLFILE2`/`GLDPAPI2`：本轮未改任何相关断言；`TestQA09_SecretStoreMagicSync` 与 Windows 运行期产物严格断言原样通过（见下文）。
- `tests/doc.go`：包说明更新为 v0.2.2 测试地图（归档清单、QA10 v0.2.2 版本元数据、LN-002 沿用 2.0.2 期望）。
- `tests/QA-REPORT-v0.2.1.md`：**新增**，v0.2.1 QA 报告逐字节归档（101,708 字节，SHA-256 `F79910D6765C990C56CD5D1D7E7B6B668B20426577FC02F0185FE4B846FA95B3`）；`tests/QA-REPORT.md`：标题/指引更新为 v0.2.2 并追加本章 §10。

**运行时版本独立实测（QA 临时构建到 `.tools/tmp/qa-022-bin`，运行后已清理；未替换发布二进制）**：

| 命令 | 退出码 | 实际输出 |
|---|---|---|
| `gamelink-server.exe version` | 0 | `gamelink-server 0.2.2 (protocol v2)` |
| `gamelink-client.exe version` | 0 | `gamelink-client 2.0.2 (gamelink/2, ALPN gamelink/2)` |
| `gamelink-client.exe --json version` | 0 | `{"alpn":"gamelink/2","name":"gamelink-client","protocol":2,"version":"2.0.2"}`（多行格式化输出） |
| `gamelink-client.exe help`（首行） | 0 | `gamelink-client 2.0.2 — Game Link（鸽链）v0.2.2 客户端核心命令行（gamelink/2）` |

日志 `.tools/tmp/qa-022-version-runtime.log`。Go 工具链实测 `go1.27.5`、`GOOS=windows`、`GOARCH=amd64`、`CGO_ENABLED=0`。

**QA09/QA10/SecretStoreMagicSync 定向执行**（`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA09_RepositoryHygieneAndSecretScan|TestQA09_RuntimeArtifactsContainNoKeys|TestQA09_SecretStoreMagicSync|TestQA09_OldVersionIncompatible|TestQA10_DeployStaticReview)$' -count=1 -v` → exit 0，`ok …/tests 0.647s`，墙钟 1.7s；日志 `.tools/tmp/qa-022-qa09-qa10-final.log`）：

- `TestQA09_RepositoryHygieneAndSecretScan` PASS：`repo hygiene scan: candidates=255 textScanned=242 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33`；合成向量精确放行、真实密钥/本机路径/公网 IP 检查未放宽；`.gitignore` 规则与忽略产物未跟踪检查通过；新增归档与更新后的报告均被正确分类/跳过。
- `TestQA09_RuntimeArtifactsContainNoKeys` PASS（Windows 运行分支）：host/guest 均 `backend=dpapi secret store=secrets.dat`，host 1 个、guest 2 个其它文件逐字节无明文；**Windows `GLDPAPI2` 严格断言（前缀、长度 ≥64、无明文/无 `glhost_`/无 `GLI2-`、禁止 `secrets.json`）保持未放宽**。
- `TestQA10_DeployStaticReview` PASS：子测试 `dockerfile`、`compose`、`systemd_unit`、`server_example_config_v2`、`version_metadata_v022` 全部 PASS；`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE: docker CLI not found on this host`（仅静态审查，真实 Docker NOT RUN）。
- `TestQA09_SecretStoreMagicSync` PASS：日志 `secret store magic sync verified statically: non-Windows test fallback="GLFILE2" (file-test-fallback/secrets.json, 0600 assertion); Windows DPAPI="GLDPAPI2" (dpapi/secrets.dat, unchanged strict runtime assertion)`；本轮未改 `client/secret_*.go`，`GLFILE2` 断言保持不变。
- `TestQA09_OldVersionIncompatible` PASS（含更新后的 `ClientVersion=2.0.2` 与协议 v2 常量/旧版拒绝断言）。

**发布候选只读核对（QA 未重建 exe、未启动 exe、未改 `dist/`）**：

| 检查 | 实测值 | 结论 |
|---|---|---|
| `dist/GameLink.exe` 大小/时间/SHA-256 | **15,794,176 字节（15.06 MB）**；mtime **2026-12-25 11:39:37 +08:00**；SHA-256 `C321AA3E0B500514A18BA1EDB02650ED5DD49879C5016AE20A3A59767EF2E71B` | 与 t3 交付说明及 `desktop/README.md` §1.8/§2 一致；与 v0.2.1 字节数相同但哈希不同（旧 `E2BA25A3…7434` 仅历史） |
| `desktop/build/bin/GameLink.exe` | 大小/mtime/SHA-256 与 `dist/GameLink.exe` 完全相同（15,794,176 / 2026-12-25 11:39:37 / `C321AA3E…2E71B`） | 两处同哈希同 mtime |
| PE 版本资源（`Get-Item … .VersionInfo`） | `FileVersion=0.2.2`、`ProductVersion=0.2.2`、`FileVersionRaw=0.2.2.0`、`ProductVersionRaw=0.2.2.0`；`ProductName=Game Link（鸽链）`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe` | 与 `info.json`（固定 `0.2.2.0`）断言及桌面 README 一致 |
| `go version -m dist/GameLink.exe` | `go1.27.5`；`path github.com/game-link/game-link/desktop`；`dep github.com/game-link/game-link v0.0.0-00010101000000-000000000000 => ../ (devel)` | 单 exe 确由本地 `replace ../` 编入根模块 client（即当前 client 2.0.2 源码）；`go version -m` 不显示替换目录内版本常量，client 2.0.2 的反汇编级核对未做（由源码+桌面集成测试 `Boot.About.Version=0.2.2`/根 client 版本测试佐证） |
| 旧 v0.2.1 发布归档 | `dist/` 仍有 `game-link-v0.2.1-source.tar.gz`（4,517,057 B）/`.zip`（4,711,126 B）、`RETEST-HANDOFF-v0.2.1.md`（6,933 B，mtime 04:12:25）、`SHA256SUMS`（270 B，mtime 04:12:00，仍为旧列表） | QA 未触碰；**`dist/SHA256SUMS` 尚未反映新 exe**，v0.2.2 归档/校验和/任务书由 `t5/docs-v022` 与 `t6/release-v022` 产出 |
| 实际 server 版本行为 | 根 `scripts/check.ps1` 中 `cmd/gamelink-server` 包测试通过（`ok …/cmd/gamelink-server 0.738s`，精确期望 `gamelink-server 0.2.2 (protocol v2)`）；QA 临时二进制实测同上 | server 版本行为与 QA 断言一致 |
| Docker 实跑 | `DOCKER-UNAVAILABLE`（本机无 `docker` CLI） | 仅静态断言通过；真实 Docker NOT RUN |

### 10.3 v0.2.2 回归矩阵实跑记录（证据日志均在忽略目录 `.tools/tmp/qa-022-*.log`）

| # | 命令（工作区根，除注明外） | 退出码 | 结果/耗时 | 证据摘要 |
|---|---|---|---|---|
| 1 | `pwsh -NoProfile -File scripts/check.ps1` | **0** | 墙钟 91.2s | `[ok] gofmt`、`[ok] go vet`、`[ok] go test`、`[ok] go build`；各包：`client 6.524s`、`cmd/gamelink-client 1.126s`、`cmd/gamelink-server 0.738s`、`pkg/config 0.167s`、`pkg/invite`/`pkg/protocol`/`pkg/transport`/`pkg/zbase32` cached（此前同轮已通过）、`server 30.311s`、`tests 82.933s`；`qa-022-check-root.log` |
| 2 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **0** | 墙钟 14.1s | `[5/5] [ok] 桌面端质量门全部通过`；`tsc --noEmit` 通过；vitest `Test Files 7 passed (7)` / `Tests 67 passed (67)`（Duration 8.33s）；vite build `✓ built in 458ms`：`dist/assets/index-C1sX66mO.js 361.58 kB │ gzip 112.13 kB`、CSS `92.02 kB`；Go gofmt/vet/test `desktop`、`desktop/shell` cached ok；`qa-022-check-desktop.log` |
| 3 | 桌面 Go 无缓存：cwd `desktop`，设置工作区 `GOROOT/GOPATH/GOCACHE/GOTMPDIR/GOTELEMETRY/GOSUMDB/GOPROXY` 后 `.tools/go/bin/go.exe test ./... -count=1 -v` | **0** | 墙钟 3.5s | `ok …/desktop 2.156s`：`TestDesktopIntegrationV2FullFlow 1.55s`、`TestDesktopIntegrationV2CloseReleaseAndRestart 0.25s`、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline 0.25s` + 6 个单测全部 PASS；`ok …/desktop/shell 0.081s`（13 用例 PASS）；**22 顶层 PASS / 0 FAIL**（桌面 9 + shell 13）；`TestLiveBackendRealCoreBasics` 断言 `Boot.About.Version=="0.2.2"` 通过；`qa-022-desktop-go-nocache.log` |
| 4 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v` | **0** | 墙钟 129s；`ok …/tests 127.802s` | shuffle seed `1798170701351905500`；36 个顶层测试×2 = **72 PASS / 0 FAIL / 0 SKIP**；`TestQA02_LN002MemberInviteHistoryImmediateAtReady` 0.37s/0.35s；`TestQA02_LN002OneShotCLIInviteListSubprocess` 2.94s/2.71s（真实 CLI 2.0.2 子进程）；`TestQA04_ClientHostOfflineRestartAndDelete` 0.28s/0.30s；`TestQA09_SourceCopyWithoutGit` 30.77s/30.29s；`qa-022-tests-count2-shuffle.log` |
| 5 | QA04 压力：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=100 -v` | **0** | 墙钟 28.4s；`ok …/tests 27.364s` | **100 PASS / 0 FAIL**（每轮约 0.27s）；v0.2.1 的 LN-003 重启屏障在本轮继续稳定；`qa-022-qa04-count100.log` |
| 6 | 其余 restart/接管/断线/指纹恢复类测试 10 轮：`pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA04_PersistenceServer\|TestQA03_FingerprintBindingServer\|TestQA04_HostDisconnectKeepsNetworkServer\|TestQA04_ClientHostTakeoverReplaced\|TestQA04_HostTakeoverAndOpenValidationServer\|TestQA03_FingerprintChangedDetectedOnReconnect)$' -count=10 -v` | **0** | 墙钟 44.4s；`ok …/tests 43.291s` | 6 个测试各 **10 PASS / 0 FAIL**（合计 60 PASS/0 FAIL）：raw-only restart 两处（PersistenceServer、FingerprintBindingServer）与其余四个真实 Manager 断线/接管/指纹变化测试全部稳定；`qa-022-restart-other-count10.log` |
| 7 | LN002 既有回归（tests）：`… test ./tests/ -run '^TestQA02_LN002' -count=3 -v` | **0** | 墙钟 11.2s；`ok …/tests 9.945s` | `…AtReady` ×3 PASS（0.45s/0.38s/0.38s）；`…CLIInviteListSubprocess` ×3 PASS（2.88s/2.86s/2.92s，真实 CLI version 2.0.2）；**6 PASS/0 FAIL**；`qa-022-ln002-tests-count3.log` |
| 8 | LN002 既有回归（client）：`… test ./client/ -run '^TestLN002' -count=10 -v` | **0** | 墙钟 15.6s；`ok …/client 14.525s` | 5 个 `TestLN002*` ×10 = **50 PASS / 0 FAIL**；`qa-022-client-ln002-count10.log` |
| 9 | LN002 既有回归（桌面真实集成）：cwd `desktop`，`.tools/go/bin/go.exe test . -run '^TestDesktopIntegrationV2MemberInviteHistoryAtOnline$' -count=5 -v` | **0** | 墙钟 3.3s；`ok …/desktop 2.472s` | **5 PASS / 0 FAIL**（1.36s/0.25s/0.26s/0.26s/0.27s；真实 `gamelink-server` 0.2.2 子进程 + 真实 `client.Manager` 2.0.2）；`qa-022-desktop-ln002-count5.log` |
| 10 | QA09/QA10/SecretStoreMagicSync 定向（见 §10.2） | **0** | 墙钟 1.7s；`ok …/tests 0.647s` | 5 个顶层测试（含 QA10 各子测试）全部 PASS；`qa-022-qa09-qa10-final.log` |
| 11 | 无 `.git` 源码副本完整 `tests`：从 `git ls-files -co --exclude-standard -z` 复制 **255** 文件到 `.tools/tmp/qa-022-nogit-copy`（`hasGitDir=False`，`tests/` 16 文件 = 12 源码 + 4 报告），副本 cwd 下以 `GAMELINK_QA_COPY_CHILD=1` 运行 `.tools/go/bin/go.exe test ./tests/ -count=1 -v -timeout 15m`（`GOROOT/GOPATH/GOCACHE/GOTMPDIR` 指向工作区 `.tools`，清单 `qa-022-nogit-copy-manifest.txt`） | **0** | 墙钟 37.1s；`ok …/tests 35.103s` | **35 PASS + 1 SKIP（仅 `TestQA09_SourceCopyWithoutGit` 因子进程防递归跳过） / 0 FAIL**；完整覆盖 QA01–QA10、LN-002 Manager 32 轮 + 真实 CLI 子进程、QA04 屏障重启、QA09 无 git 文件遍历回退卫生扫描（`candidates=255 textScanned=242 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=33`）与 QA10；`qa-022-nogit-copy-tests.log`；副本随后已删除 |
| 12 | 自动化 `TestQA09_SourceCopyWithoutGit`（在 #1、#4 中运行） | **0** | 30.77s / 30.29s（#4 两轮） | 测试自行复制候选源文件到临时无 `.git` 目录并执行 `go build ./...`、`go test ./pkg/... ./server/... ./client/... ./cmd/...` 与关键 QA 用例，全部 PASS；与 #11 互补（#11 主跑完整 `tests/`，自动用例主跑产品包构建/测试） |
| 13 | Linux 交叉（`GOOS=linux GOARCH=amd64 CGO_ENABLED=0`）：`scripts/go.ps1 build ./...`、`scripts/go.ps1 vet ./...`、`scripts/go.ps1 test -c -o .tools/tmp/qa-022-linux/<name>.test ./<pkg>`（9 包）、`scripts/go.ps1 list -f 'GoFiles={{.GoFiles}} IgnoredGoFiles={{.IgnoredGoFiles}}' ./client` | build **0**、vet **0**、9 个 `test -c` 全部 **0** | 墙钟 13.5s | `go build ./...`、`go vet ./...` 通过；生成 9 个 ELF（魔数 `7F 45 4C 46`）测试二进制：`tests` 15,776,151 B、`client` 15,148,356 B、`server` 14,308,245 B、`cmd/gamelink-client` 14,808,248 B、`cmd/gamelink-server` 13,557,765 B、`pkg/protocol` 6,593,103 B、`pkg/invite` 5,029,100 B、`pkg/config` 6,442,178 B、`pkg/transport` 12,664,970 B；`go list ./client`：Linux `GoFiles` 含 `fingerprint_other.go`、`secret_other.go`，`IgnoredGoFiles=[fingerprint_windows.go secret_windows.go]`（即 Linux 确用 `GLFILE2` 回退实现）；`qa-022-linux-cross.log`；交叉产物随后已清理 |
| 14 | 真实 `-race` 尝试（见 §10.1） | **2** | — | `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`；`qa-022-race-attempt.log`；**NOT RUN** |
| 15 | 静态/格式：`.tools/go/bin/gofmt.exe -l tests`；`scripts/go.ps1 vet ./tests/`；只读 `Get-FileHash`/`VersionInfo`/`go version -m` | 0 / 0 / — | — | gofmt 无输出；`vet ./tests/` exit 0（`qa-022-vet-tests.log`）；`tests/` 改动均 gofmt 干净；SHA/大小/mtime/PE 与桌面 README 一致 |

**环境限制确认**：Go `go1.27.5`，`CGO_ENABLED=0`，`gcc`/`cc`/`clang` 不存在 → `-race` 无法运行；无 `docker` CLI（QA10 记录 `DOCKER-UNAVAILABLE`）；无 Linux 运行环境/WSL 可执行 Linux 测试二进制（仅交叉编译/`-c`）。QA 未启动 `dist/GameLink.exe`，未做真实 WebView2/托盘/关机验证。

### 10.4 v0.2.2 未实跑边界（不得写成已通过）

1. **真实 Linux 多轮 `-race`（最高优先复测项）**：`client` 的 `TestServerRestartAndClientRestartRecovery`（建议 `-race -count=100` 或任务书要求的多轮/多批并行压力）、以及 `client`/`tests`/全质量门的 `-race` —— **NOT RUN**。本机只做了非 `-race` 的 100 轮定向压力、client 全包 5 轮乱序与静态审计；负向对照在非 `-race` 下无法触发原竞态。LN-R021-01 的最终 `-race` 关闭结论**必须**由外部 Linux 复测任务书（`t5/docs-v022` 产出）执行后给出。
2. **真实 Linux 上的 `GLFILE2`/`file-test-fallback` 运行分支**：`secrets.json` 0600 权限、`GLFILE2` 魔数断言/日志、真实 Linux 全套 `tests` 运行 —— **NOT RUN**；本机仅 `TestQA09_SecretStoreMagicSync` 静态核对 + Linux `build/vet/test -c` 交叉编译 + `go list` 确认 Linux 使用 `secret_other.go`/`fingerprint_other.go`。Windows `GLDPAPI2` 严格断言保持并在本机实跑通过。交叉编译不得写成 Linux 运行通过。
3. **真实 Docker 构建/运行/compose/healthcheck/只读根文件系统/host 网络/8443udp**：`docker` 不可用，仅 QA10 静态审查通过；**NOT RUN**。
4. **真实 systemd 部署**（非 root + `CAP_NET_BIND_SERVICE` 绑定 443/udp、`ProtectSystem=strict`、SIGTERM 重启恢复）：仅静态审查；**NOT RUN**。
5. **v0.2.0 → v0.2.2 数据保留升级路径**：使用真实 v0.2.0 数据目录/`state_file`/客户端 `config.json`/DPAPI 密文/邀请码升级到 0.2.2 后的保留与兼容 —— **NOT RUN**。v0.2.0 兼容测试输入与升级/复测任务书属 `t5/docs-v022` 交付；QA 未用真实 v0.2.0 运行产物实测。v0.2.2 为测试稳定性补丁、协议/数据格式/GLFILE2/DPAPI 未改，但这只是代码审计结论，不等于升级路径已验证。
6. **真实 Windows 桌面交互**：真实 `dist/GameLink.exe` 启动、WebView2 窗口渲染、关于页/设置/侧栏显示“v0.2.2”、通知区托盘点击/动态菜单/气泡、真实 OS 关机/注销、SmartScreen/签名/杀软 —— **NOT RUN**（QA 只读核对哈希/PE/构建信息 + 桌面前端/Go 逻辑与真实集成测试；未启动 exe、未绕过 SmartScreen）。
7. **真实硬件指纹/DPAPI 绑定/多台真实设备/公网 WAN、跨 NAT/防火墙、公网 QUIC 抗丢包/路径 MTU**：所有端到端仍在本机 127.0.0.1/回环段与合成指纹；**NOT RUN**。
8. **独立 OS 进程的真实 `gamelink-server` 重启与真实 server 二进制运行**：QA 的 `tests` 仍为进程内真实 `server.New→Shutdown→New`（同状态文件/端口/证书）；真实 `gamelink-server` 0.2.2 子进程由桌面集成测试覆盖（QA 已无缓存重跑通过）；QA 未另行 `os/exec` 启动服务端二进制做 OS 级重启脚本。**NOT RUN（QA 侧）**。
9. **桌面模块 `-race` / Linux 交叉**：桌面为 Windows/Wails 模块，未做 `-race` 或 Linux 交叉；**NOT RUN**。
10. **发布归档/文档最终态**：本轮 QA 结束时 `t5/docs-v022` 尚未执行，根 `README.md`/`SECURITY.md`/`docs/*` 仍可能保留 v0.2.1 文案，`dist/SHA256SUMS` 仍是旧列表；QA09/QA10 只对代码/部署/版本元数据作硬断言，不代表文档已更新；最终发布候选须在 docs/release 完成后复跑质量门与 QA09/QA10 扫描。

### 10.5 v0.2.2 聚焦复现命令

```powershell
# LN-R021-01 定向压力（Windows 非 race；真实 -race 需 Linux + gcc）
pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^TestServerRestartAndClientRestartRecovery$' -count=100 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client/ -count=5 -shuffle=on -v
pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^(TestInviteAndRoleLifecycle|TestTrayToggleSemantics|TestTunnelLockQuotaRetained)$' -count=50 -v

# 版本/部署断言与运行时版本
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA09_RepositoryHygieneAndSecretScan|TestQA09_RuntimeArtifactsContainNoKeys|TestQA09_SecretStoreMagicSync|TestQA09_OldVersionIncompatible|TestQA10_DeployStaticReview)$' -count=1 -v
pwsh -NoProfile -File scripts/go.ps1 build -o .tools/tmp/gamelink-server.exe ./cmd/gamelink-server
pwsh -NoProfile -File scripts/go.ps1 build -o .tools/tmp/gamelink-client.exe ./cmd/gamelink-client
.\.tools\tmp\gamelink-server.exe version
.\.tools\tmp\gamelink-client.exe version
& .\.tools\tmp\gamelink-client.exe --json version

# LN-002 既有回归
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA02_LN002' -count=3 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^TestLN002' -count=10 -v

# QA04 压力与其它 restart 测试多轮
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=100 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^(TestQA04_PersistenceServer|TestQA03_FingerprintBindingServer|TestQA04_HostDisconnectKeepsNetworkServer|TestQA04_ClientHostTakeoverReplaced|TestQA04_HostTakeoverAndOpenValidationServer|TestQA03_FingerprintChangedDetectedOnReconnect)$' -count=10 -v

# 完整回归与质量门
pwsh -NoProfile -File scripts/check.ps1
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v
pwsh -NoProfile -File desktop/scripts/check.ps1
# 桌面无缓存 Go 集成：在 desktop/ 下用 .tools/go/bin/go.exe test ./... -count=1 -v（GOROOT/GOPATH/GOCACHE/GOTMPDIR 指向工作区 .tools）

# Linux 交叉（只编译/静态检查，不执行；-race 需真实 Linux + C 编译器）
$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'
pwsh -NoProfile -File scripts/go.ps1 build ./...
pwsh -NoProfile -File scripts/go.ps1 vet ./...
pwsh -NoProfile -File scripts/go.ps1 test -c -o .tools/tmp/qa-linux-tests.test ./tests/
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED
```

### 10.6 对后续任务（`t5/docs-v022`、`t6/release-v022`）的输入

- **文档同步（t5 待办，非 QA 修改范围）**：根 `README.md`、`SECURITY.md`、`docs/*` 等应更新为 v0.2.2 口径：server `0.2.2 (protocol v2)`、client/CLI `2.0.2`、desktop `0.2.2`（PE 固定 `0.2.2.0`）、协议仍 `gamelink/2`、`GLFILE2`/`GLDPAPI2` 不变；新 exe `15,794,176` 字节 / SHA-256 `c321aa3e0b500514a18ba1edb02650ed5dd49879c5016ae20a3a59767ef2e71b`；明确 v0.2.2 为测试稳定性补丁（LN-R021-01 仅测试同步、runtime 仅版本字符串）；新增 v0.2.2 发布说明/升级与**多轮 `-race` 复测任务书**及 **v0.2.0 兼容测试输入/数据保留升级补测说明**；将本报告 §10.4 未实跑边界原样列为外部复测项。
- **发布归档（t6 待办）**：`dist/SHA256SUMS` 仍是旧 v0.2.1 列表（270 B），旧 `game-link-v0.2.1-source.*`、`RETEST-HANDOFF-v0.2.1.md` 未动；需由 docs/release 产出 v0.2.2 源码归档、`SHA256SUMS`、复测任务书与兼容升级输入，并把 `tests/QA-REPORT-v0.2.1.md`（新）、`tests/QA-REPORT.md`（更新）、`tests/qa_*.go` 改动纳入最终提交/归档。QA 未改 `dist/`、未 commit/tag/push。
- **最终候选需复跑**：本轮 QA 的 `tests -count=2 -shuffle=on` 与无 `.git` 副本扫描是在 `t5/docs-v022` 开始前、docs 仍为 v0.2.1 文案的候选集（255 文件）上执行；docs 更新/归档新增文件后，请由 release 复跑 `scripts/check.ps1`、`desktop/scripts/check.ps1` 与 `tests -run 'TestQA09_|TestQA10_'`（QA09 对各来源文本做敏感/公网 IP/本机路径扫描，QA 已把本归档与当前报告列入自扫描例外；如 docs 新增其它外部原文/日志摘录需自查）。
- **可引用的 v0.2.2 QA 结论范围**：仅 §10.0–§10.3 的 Windows 本机实跑范围（LN-R021-01 代码审计 + 非 `-race` 压力；版本/部署断言与运行时版本；桌面/根质量门；无 `.git` 副本；Linux 交叉编译）。**不得**把 §10.4 任何一项写成已通过，尤其不得写成“`-race` 已通过”“Linux 已实跑”“Docker 已实跑”“v0.2.0→0.2.2 升级已验证”。
- **观察（非缺陷）**：新 exe 与 v0.2.1 字节数同为 15,794,176 但 SHA-256 不同（旧 `E2BA25A3…7434` → 新 `C321AA3E…2E71B`），校验须用新哈希；PE 固定版本从 `0.2.1.0` 变为 `0.2.2.0`，故 `allowedSpecialIPs` 同时保留历史 `0.2.1.0` 与当前 `0.2.2.0`；`dist/SHA256SUMS` 尚未更新属下游 release 待办，不是产品缺陷。

### 10.7 v0.2.2 本次变更文件（仅 `tests/`）

| 文件 | 变更 |
|---|---|
| `tests/qa_repo_review_test.go`（+29/-23） | `qaScannerSelfFiles` 加 `tests/QA-REPORT-v0.2.1.md`；`allowedSpecialIPs` 加 `0.2.2.0`（保留历史 0.2.0.0/0.2.1.0）；Dockerfile `ARG VERSION=0.2.2`；`version_metadata_v021 → version_metadata_v022`（wails/info/package/lock 0.2.2、固定 0.2.2.0、新增 `desktop/backend.go appVersion` 与 CLI 帮助横幅 `v0.2.2` 断言；server `defaultVersion=0.2.2`、client `2.0.2`、CI `--build-arg VERSION=0.2.2`、协议常量不变）；`GLFILE2`/`GLDPAPI2` 断言未改 |
| `tests/qa_general_test.go`（+2/-2） | `ClientVersion` 期望 `2.0.2` |
| `tests/qa_harness_test.go`（+2/-2） | raw HELLO 自报 `ClientVersion=2.0.2`（注释同步 v0.2.2） |
| `tests/qa_ln002_invite_sync_test.go`（+8/-8） | 真实 CLI 文本/JSON 版本期望 `2.0.2` 及注释/日志同步（邀请历史断言与轮次未改） |
| `tests/doc.go`（+5/-3） | v0.2.2 测试地图/归档/QA10 版本元数据说明 |
| `tests/QA-REPORT-v0.2.1.md` | **新增**：v0.2.1 QA 报告逐字节归档（101,708 字节，SHA-256 `F79910D6765C990C56CD5D1D7E7B6B668B20426577FC02F0185FE4B846FA95B3`） |
| `tests/QA-REPORT.md` | 标题/v0.2.2 阅读指引；追加本章 §10（结论、LN-R021-01 审计、版本/产物核对、回归矩阵、未实跑边界、复现命令、下游输入、变更文件） |

（QA 未改动的上游改动：`client/` 5 个测试文件 + `client/client.go`/`cmd/gamelink-client/*`/`docs/client-v2-api.md`（t1）；`cmd/gamelink-server/*`、`deploy/Dockerfile`、`.github/workflows/ci.yml`、`server/deploy_test.go`（t2）；`desktop/*` 版本元数据/字面量/README 与 `dist/GameLink.exe`（t3）。）

---

*报告结束。§0–§8 与 `tests/QA-REPORT-v0.2.0.md` 为 t6（qa-v2）v0.2.0 基线产出；§9 为 t4（qa-fix-verify-021）v0.2.1 独立 QA 产出；§10 与本轮 `tests/` 版本同步为 t4（qa-verify-022）v0.2.2 独立 QA 产出，v0.2.1 全文归档于 `tests/QA-REPORT-v0.2.1.md`；缺陷/观察已同步 captain。*

---

## 11. v0.2.3 独立 QA 复验：LN-R022-01 UDP 重连修复、测试稳定性审计与发布候选核对（2026-12-25）

### 11.0 结论

**PASS（Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围）**。独立复验确认 v0.2.3 对 LN-R022-01 的修复是**真实客户端运行时竞态修复 + 测试同步强化**（不是纯测试改动）；未发现 v0.2.3 引入的实现回归、新阻断/高/中等级缺陷，也未发现需要回退该修复的问题。所有实跑证据与未实跑边界分列如下，不以未实跑项冒充通过。

- **LN-R022-01 独立复验成立**：
  - 旧版 `client/relay_session.go`（git `HEAD` / v0.2.2 blob，SHA-256 `d8f22be7fc9cbb8a46dd5f700b3afea3d857ac6718f084db4ce95acf63ed9227`）在新回归 `TestOwnerRelayDeliversDuringAuthSnapshotWindow` 下**确定性 FAIL（4.21s）**：`relay_owner_ready_test.go:154: early owner-side UDP datagram never reached the waiting relay path while snapshot sync was held`（首包在 `rn==nil` 时被丢弃，未进入等待登记路径）；同测试在当前修复（`a2baa7ad8a76b2e1fc7e2a912a56c3b52ffc5272861f50609d303b17c9d615fa`）下 **Windows 100/100 PASS、WSL2 Linux `-race` 100/100 PASS**。负向对照在临时副本 `/root/qa-v023-negctl`（无 `.git`）中执行，未修改工作区产品代码。
  - Windows 原生（未启用 `-race`）：`TestMultiOwnerTCPAndUDP -count=200` **200 PASS / 0 FAIL**（46.902s）；client 全包 `-count=5 -shuffle=on` **135 PASS / 0 FAIL**（27 顶层×5，25.902s，seed `1798191459094713700`）；`-run 'UDP\|Relay\|Restart' -count=30 -shuffle=on` **90 PASS / 0 FAIL**（3 用例×30，21.644s，seed `1798191459186734600`）。
  - **WSL2 Ubuntu 24.04.5 LTS 真实 Linux `-race`**（Linux 6.18.40.1-microsoft-standard-WSL2 x86_64，20 vCPU，Go 1.27.5 linux/amd64，gcc 13.3.0，`CGO_ENABLED=1`；全新无 `.git` tar 副本 `/root/qa-v023-race`，含 `client/relay_session.go` 与 `tests/qa_v023_udp_recovery_test.go` 当前哈希）：`TestMultiOwnerTCPAndUDP -race -count=100` **100 PASS / 0 FAIL**（30.672s）；`TestOwnerRelayDeliversDuringAuthSnapshotWindow -race -count=100` **100 PASS / 0 FAIL**（18.046s）；`-run 'UDP\|Relay\|Restart' -race -count=30 -shuffle=on` **90 PASS / 0 FAIL**（24.503s，seed `1798191713080590694`）；client 全包 `-race -count=5 -shuffle=on` **135 PASS / 0 FAIL**（28.754s，seed `1798191738053708921`）；新 QA 回归 `TestQA05_V023MemberReconnectUDPRecovery -race -count=50` **50 PASS / 0 FAIL**（22.414s）；`server/`+`pkg/...` `-race -count=1` 与 `cmd/...` `-race -count=1` 全部 `ok`；全部 WSL 日志 **0 个 `WARNING: DATA RACE` / `DATA RACE` / `panic:`**。
  - **口径边界**：本机 **Windows 原生未启用 `-race`**（Windows 本机工具链为 `CGO_ENABLED=0`，未用 mingw 强行跑 race），上文 Windows 数字均为非 `-race` 结果，**不得写成 Windows `-race` 通过**。WSL2 是真实 Linux 内核 + 真实 race detector 的独立验证，但仍是同一台开发机内的虚拟化环境；**发布关闭的最终外部依据仍是高配云主机/独立 Linux 主机按复测任务书执行的多轮完整 `-race`、UDP `-race` 长稳压力与公网/NAT 复测**（见 §11.5）。本报告只声明：本轮实际执行的 Windows + WSL2 Linux `-race` 矩阵全部通过，未再复现外部 6.35s 超时。
- **产品改动范围与合理性审查（仅审查，未改产品代码）**：
  - `client/relay_session.go`（+201/-…，实际 `git diff --stat`）：`relayConn` 新增 `droppedNets`、`syncCh` 与 `relayOwnerSyncWait = 2s`；`syncNetwork` 末尾在持锁状态下关闭并替换 `syncCh` 唤醒等待者；`dropNetwork` 标记 `droppedNets[nid]` 并立即唤醒等待者；`handleDatagram` / `handleOwnerTCPStream` 在 `rn==nil` 时等待 `syncCh` 关闭或 `stopCh`/2s 兜底，再按 `own`/`flow` 映射处理；`r.closed`、`droppedNets` 命中、超时仍按原语义丢弃/重置。`member.go` 仅在认证成功、`applySnapshot` 之前调用包内测试钩子 `beforeRelaySync`（生产 `testHooks==nil`，无行为影响）；`client.go` 仅版本常量 `2.0.3`、注释与包内 `testHooks` 字段扩展。未改协议、公开 API、状态/schema、DTO、依赖或 wire 语义。
  - 独立代码审查未发现死锁/泄漏/数据竞争路径：`syncCh` 只在持 `r.mu` 时关闭并替换；`stopCh` 由 `close()` 持锁关闭，等待 `select` 同时监听 `stopCh`；`droppedNets` 受 `r.mu` 保护、`syncNetwork` 重新登记时清除；`relayConn` 每连接新建（`host.go` / `manager_ops.go` / `member.go` 均 `newRelayConn`），不存在旧连接 `rn` 残留导致跳过等待的路径；`close` 后 `syncNetwork` 提前返回，不会向已关闭的 `syncCh` 重复关闭。
  - **非阻断观察（低风险，供后续硬化参考，不要求本版修改）**：所有者侧等待发生在单连接的中继数据报顺序读循环 / 入站流 accept 循环中，上限 2s；对合法服务端（只为已绑定会话所属网络转发）而言首个快照登记在毫秒级完成，但若异常/恶意服务端对从未出现在快照中的未知网络持续投递，该连接其它网络的数据报交付最多可能被延后 2s（TCP 入站流循环是独立 goroutine，不受数据报等待影响；显式 `dropNetwork` 的网络由 `droppedNets` 立即丢弃不等待）。这不改变协议错误码，也未在本轮任何测试中触发异常延迟；如未来要消除该理论阻塞，可把等待改为非阻塞队列/按网络等待或在读循环外延迟投递。
  - 服务端（t2 审计结论）：未发现导致 LN-R022-01 的服务端缺陷，`server/` 产品代码未改，仅 `cmd/gamelink-server/main.go` 版本常量升 `0.2.3` 与新增 `server/udp_lifecycle_test.go`；QA 复核 `server/`+`pkg/...` 真实 Linux `-race` 通过。
- **测试稳定性审计（`tests/` 全面）**：替换/移除了 8 处用于正向事件同步的固定 `time.Sleep`（改为状态/事件谓词或真实流量/真实 RPC 屏障），修复 9 个长测试共享“测试起始时刻 deadline”的隐性假失败模式（共 110 处公开 API 操作改为每次操作新鲜计时的 `qaOpCtx(t)`，单次操作仍 10s 上限），把 1 处“成员操作后立即读另一客户端快照”的断言改为带超时等待；未删除或弱化任何负向断言、未放大 UDP 回显 6s/300ms/60ms 或降级超时上限、未引入 sleep 掩盖。新增 QA 公共 API 回归 `TestQA05_V023MemberReconnectUDPRecovery`（Bob 成员 3 轮真实关闭/同目录重开 + 服务端重启，请求者快照就绪后立刻 UDP 回显 + 后续包 + TCP）。剩余 `time.Sleep` 全部为“时间戳跨秒构造 / 负向不得发生观察窗口 / 有界轮询与重试节拍”，逐项见 §11.2。
- **版本/部署与产物**：server `0.2.3 (protocol v2)`、client/CLI `2.0.3`、desktop `0.2.3`（PE 固定 `0.2.3.0`）、Dockerfile/CI `ARG VERSION=0.2.3`；协议仍 `gamelink/2`、`GLFILE2` 测试回退与 Windows `GLDPAPI2` 严格断言均未放宽；运行时二进制实测输出与 `QA10 version_metadata_v023` PASS 一致。`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节一致：**15,796,736 字节 / 15.06 MB**、mtime **2026-12-25 17:19:31 +08:00**、SHA-256 **`d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`**，PE `FileVersion`/`ProductVersion=0.2.3`、`FileVersionRaw`/`ProductVersionRaw=0.2.3.0`；QA 只读核对、**未启动该 exe**。
- **发布前文档观察（不属 QA 可改范围）**：`desktop/README.md` §1.9 的 v0.2.3 产物/版本描述与实测一致（旧 v0.2.2 段落保留为历史）；但**仓库根 `README.md` 与 `docs/release*.md` 在本轮 QA 复验时仍为 v0.2.2 文本**（如根 README 发布版本行/升级提示/单 exe 段仍写 0.2.2、`c321aa3e…`；`dist/` 中 `SHA256SUMS`、`RETEST-HANDOFF-v0.2.2.md` 与 v0.2.2 源码包仍是旧版）。这些由 docs/captain/发布负责人在冻结阶段更新并重新生成发布归档；QA 未改文档、未改 `dist/` 旧归档。若发布时根 README 仍保留旧版本指引，将属于文档缺陷而非实现缺陷。

### 11.1 LN-R022-01 根因、修复性质与独立证据

1. **根因（客户端真实运行时竞态，已确定性复现）**：服务端在 `MEMBER_RESUME`/`NETWORK_OPEN` 绑定新连接后立即把隧道标 online、广播快照并可把请求者发出的 DATAGRAM/入站 TCP 流转发到所有者新连接；而客户端 `relayConn` 的 `nets`/`own` 要等认证响应 → `applySnapshot` → `syncNetwork` 才登记。修复前 `handleDatagram` 在 `rn==nil` 时直接丢弃首包，`handleOwnerTCPStream` 以 `SERVICE_NOT_FOUND` 重置入站流；请求者看到隧道 online 即发送时可能丢失首包/首连。修复后所有者侧交付短暂等待首个网络视图同步完成（`syncCh` 唤醒，2s 兜底），显式 `dropNetwork` 的网络立即丢弃不等待，不改协议/API/语义。
2. **测试同步弱点（随修复一并强化，不改产品语义）**：旧测试在 Bob/房主重开后只等重开者 `waitOnline` + 请求者 `waitTunnel` 的 TCP 隧道 online 就做 UDP 回显，未确认同一所有者另一协议隧道也 online、未检查 `ListenErrors`，且 `Manager.Status` 快照先于 `relay.syncNetwork` 对账可见。新增 `waitTunnelsReady`（要求指定隧道全部 Enabled&&Online、网络在线且无 ListenErrors；超时打印 state/rev/listen_errors/relay_errors/各隧道标志）与 `udpEchoThroughDiag`（保持 6s/300ms/60ms 不变，失败附 attempts 与状态诊断），并在 `relay_integration_test.go`、`lifecycle_restart_test.go` 的全部重启/离线后回显点补齐同步；新增包内确定性回归 `TestOwnerRelayDeliversDuringAuthSnapshotWindow`（测试钩子精确停在认证成功→快照应用之间，要求在 `rn` 未登记时到达的 UDP 首包与 TCP 早期流在放行后成功回显）。
3. **独立负向对照（本轮 QA 新做）**：临时副本 `/root/qa-v023-negctl` 使用当前 `tests` 与 `client` 其它文件，但把 `client/relay_session.go` 换回 git `HEAD`（v0.2.2）blob；`go test ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=1 -v` 得到 **FAIL 4.21s**（首包未进入等待路径的断言）。同测试在修复后代码上 Windows 100/100、WSL2 `-race` 100/100 均 PASS。该对照独立验证了“修复代码路径必要性”与“回归测试能捕获旧实现”，不依赖作者自述。
4. **外部 6.35s 超时**：本轮 Windows 与 WSL2 Linux `-race` 矩阵均未复现；不把未复现等同于外部缺陷已关闭——修复+同步已独立验证，外部高配云主机/公网多轮 `-race` 仍是最终关闭依据（§11.5）。

### 11.2 测试稳定性审计与修正（仅 `tests/`）

审计范围：`tests/` 全部 13 个非报告文件（含新增 `qa_v023_udp_recovery_test.go`）的固定 `time.Sleep`、`qaWait*`/`qaNextEvent`、共享 `context` deadline、跨客户端操作后直接读另一客户端 `Status` 的模式，重点覆盖多所有者 UDP、重连/离线/服务端重启、房主接管、配额/托盘锁、指纹变化、邀请/CLI 一次性子进程、版本/部署静态审查。**不修改任何产品实现。**

**(a) 固定 `time.Sleep` 逐项处置**（修改前 29 处 → 修改后既有测试 21 处，其中 8 处同步用途已替换/删除；新增测试另含轮询/重试节拍 2 处，合计 23 处）：

| 位置（保留项为修改后行号；替换/删除项标原行号） | 处置 | 说明 |
|---|---|---|
| `qa_locks_quota_test.go:315` 原 `Sleep(150ms)` | **替换** | 改为事件驱动屏障：等 pt2/pt3 在线且访客经 pt2 真实 TCP 回显成功后，再断言 pt1 仍 `quota_disabled`/离线/未启用（若托盘绕过配额，a2/pt1 会在该屏障暴露）。 |
| `qa_profile_tray_test.go:652` 原 `Sleep(200ms)` | **替换** | 管理员看到 a1 在线后，再等访客看到 a1 在线并经 a1 真实 TCP 回显，再断言被房主锁定的 a2 仍 `Enabled=false/Online=false/Lock!=nil`。 |
| `qa_persistence_test.go:715` 原 `Sleep(700ms)`（旧房主 REPLACED 后不得重连） | **替换** | 改为事件屏障：新宿主接管成功、访客公开快照看到新宿主资料/新宿主隧道在线并真实回显成功后，再核对旧房主仍 REPLACED 终态/未 Connected/未抢回。 |
| `qa_persistence_test.go:736` 原 `Sleep(500ms)`（旧房主不得抢回） | **替换** | 改为事件屏障：访客看到房主离线 + 房主隧道离线 + 回环映射撤销（`tcpExpectNoListener` 4s）后再核对旧房主仍 REPLACED。 |
| `qa_persistence_test.go:804` 原 `Sleep(120ms)`（raw 接管后成员仍在线的负向窗口） | **替换** | 先经成员连接向新宿主完成一次真实中继流收发（`rawStreamExchange`）作为正向屏障，再读成员视角快照核对 host online/资料/成员在线；`-count=20 -shuffle=on` PASS。 |
| `qa_persistence_test.go:861` 原 `Sleep(150ms)`（raw 旧房主仍管理 B 的负向窗口） | **替换** | 先对旧房主做正向 `rawGet(B)` 与对 A 的 `NETWORK_NOT_FOUND` 断言，再检查事件队列无 `GOING_AWAY` 且连接未关闭；`-count=20 -shuffle=on` PASS。 |
| `qa_relay_test.go:300` 原 `Sleep(150ms)`（停用 UDP 后无回复） | **删除** | 负向由 `udpExpectNoReply` 完整 1.3s 观察循环 + 后端命中数不变保证；保留 sleep 只增加耗时。 |
| `qa_relay_test.go:314` 原 `Sleep(150ms)`（所有者离线后无回复） | **删除** | 在等待快照离线后立即采样后端命中数，再由 1.3s 负向循环后核对未增加（原 sleep 反而可能掩盖采样前到达的包）。 |
| `qa_persistence_test.go:55` `Sleep(1100ms)`；`qa_locks_quota_test.go:223/225/386` `Sleep(1050ms)`；`qa_relay_test.go:526` `Sleep(1100ms)` | **保留（非同步）** | 服务端 `created_at` 为秒级精度；这些 sleep 是**测试数据的时间戳构造**（制造跨秒的最旧/最新隧道，配合 `service_id` 决胜），不是等待异步事件；超时为固定测试时长，慢机不会因此失败。 |
| `qa_fingerprint_test.go:163` `Sleep(120ms)`；`qa_profile_tray_test.go:156/254` 各 `Sleep(150ms)`；`qa_relay_test.go:804` `Sleep(150ms)` | **保留（负向窗口）** | 分别验证：接管后旧连接关闭不得使成员离线；非法昵称不得改 revision/快照；离线改名不得到达服务端；`127.0.0.2` 金丝雀后端命中数必须为 0。均为“事件已按正向断言确认后，额外观察一段窗口确认没有发生禁止行为”；只会抓到真实缺陷，不会因机器慢而假失败。 |
| `qa_fingerprint_test.go:161` `Sleep(20ms)`；`qa_harness_test.go:266/341/583/601/656/677/1576/1610`；`qa_persistence_test.go:637`；`qa_relay_test.go:913`；`qa_v023_udp_recovery_test.go:54/88` | **保留（轮询/重试节拍）** | 分别是带超时 `qaWaitFor`/`qaWaitStatus`/`qaWaitMember`/`qaWaitTunnel` 的 10ms 采样间隔、UDP/TCP 有界重试间隔、`tcpExpectNoListener` 负向重探间隔、raw revision 等待轮询；均为带截止时间的循环，不是固定等待。UDP 回显超时（client 6s/300ms/60ms；QA `udpEchoVia` 8s/350ms/60ms）**未放宽**。 |

**(b) 共享“测试起始 deadline”隐性假失败（同类系统性修复）**：原 9 个长测试在开头 `ctx := qaCtx(t, 10–15s)` 并把同一 `ctx` 用到测试末尾（最长如 `TestQA01_ClientSidePrecheckRejects` 35 处、`TestQA06_AdminAndHostLockRulesClient` 26 处、`TestQA08_TrayToggleAndCloseBackend` 11 处操作）；一旦 `-race`/高负载/慢 CI 使测试总耗时逼近该 deadline，末尾操作会与产品行为无关地返回 `context deadline exceeded`。现新增 `qaOpCtx(t)`：每次公开 API 操作调用一次、从调用时刻起独立计时，单次操作上限仍 10s；共 9 个测试、7 个文件、110 处操作改为 `qaOpCtx(t)`（原共享声明删除并注明原因）：`qa_relay_test.go`、`qa_locks_quota_test.go`、`qa_persistence_test.go`、`qa_profile_tray_test.go`、`qa_fingerprint_test.go`、`qa_invites_test.go`、`qa_permissions_test.go`；`qa_invites_test.go` 内 `kctx` 也改为单次操作上下文。此前 `qa_harness_test.go` 的 `newQAClient`/`qaInvite` 等夹具已是每调用新建 8–12s 上下文，未改上限。

**(c) 跨客户端“事件未到即断言”审计**：`grep qaStatus`/`mustTunnel(qaStatus` 全量核对，重点修正 `qa_locks_quota_test.go:228` 在成员 `CreateTunnel` 返回后**立即**读房主快照断言三条隧道在线的竞态窗口——改为 `qaWaitStatus` 带超时等待房主公开快照三条均在线且免配额（6s，失败打印状态诊断）；`qa_persistence_test.go` 接管两处旧房主终态断言移到新宿主接管/流量/映射撤销等事件之后（见上表）；`qa_profile_tray_test.go` a2 锁断言移到 a1 真实回显之后；其余 `qaStatus` 调用逐项确认均在 `qaWait*`/`join`/`setRole` 已确认对应快照之后，或为同一客户端操作响应内快照（如 `LockTunnel` 返回的 `NetworkStatus`）检查。`qaNextEvent` 事件等待均带 5s 上限；无新增固定等待。

**(d) 新增 QA 回归 `tests/qa_v023_udp_recovery_test.go`（与 client 修复互补、仅公开 API）**：

- `qaV023TunnelsReady`：带超时等待公开快照同时满足在线/已连接/有快照/无 `ListenErrors` 且指定隧道全部 `Enabled&&Online`；超时输出 state/revision/listen_errors/relay_errors/各隧道标志。
- `qaV023UDPEcho`：与既有 `udpEchoVia` 相同的有界重试语义（8s/350ms/60ms 不放宽），返回成功前发送次数仅用于日志。
- `TestQA05_V023MemberReconnectUDPRecovery`：房主 + Bob（玩家，`BobUDP` + `BobTCP`）+ Charlie（访客请求者）。基线确认双方快照就绪并回显；随后 **3 轮** Bob `Manager.Close`（真实退出）→ Charlie 看到 `BobUDP`/`BobTCP` 离线 → Bob 以同一数据目录重开并 `StartNetwork`（`MEMBER_RESUME`）→ **只以请求者 Charlie 的公开快照就绪为同步点**（不先等 Bob 自己 online，尽量贴近“请求者看到 online 即发送，而所有者客户端可能仍在认证/快照窗口”的时序）→ 立刻经 Charlie 回环映射访问 BobUDP（8s 重试上限内必须回显）→ BobTCP 回显 → 同请求者后续 UDP 包再次回显 → 核对 Bob 恢复 online、成员 ID/角色保持、双方快照两条隧道在线且无监听错误。之后执行一次 `restartWithClients` 服务端优雅重启：host/Bob/Charlie 全部自动重连且 revision 严格增长，Charlie 快照就绪后 BobUDP/BobTCP 回显成功、Bob 自身快照恢复。
- 实跑：Windows 完整套件 `-count=2 -shuffle=on` 中每次 PASS；WSL2 Linux `-race -count=50` **50 PASS / 0 FAIL**。`-race -count=50` 的 250 条回显尝试日志中 249 条首包成功（`attempts=1`）；仅 1 条 cycle-2 主回显记录 `attempts=2`（同一 8s 循环内第 2 次发送成功，后续包 `attempts=1`，测试 PASS）——这与请求者侧监听对账/flow 建立的毫秒级窗口一致，说明重试语义保留合理，而首包窗口的确定性缺陷由 client 包 `TestOwnerRelayDeliversDuringAuthSnapshotWindow` 钩子回归严格覆盖；本次未把偶发首包重试当失败或放宽断言。

**(e) 未改动/未放宽**：client 包 UDP 回显的 6s 上限、300ms 读超时、60ms 间隔保持原值（`udpEchoThroughDiag` 只加诊断）；`waitTunnelsReady` 对在线/ListenErrors 的要求比旧 `waitTunnel(Online)` 更严格；所有离线后无回复、映射撤销、终态不自动重连、错误码/无副作用、限流上限断言全部保留；`GLFILE2`/`GLDPAPI2` 静态同步与 Windows DPAPI 严格运行时断言未放宽；协议版本 `gamelink/2`、`DatagramVersion=2` 断言未放宽。

### 11.3 版本/部署断言同步与运行时核对

- `tests/qa_repo_review_test.go`：`version_metadata_v022 → version_metadata_v023`（`desktop/wails.json productVersion=0.2.3`；`desktop/build/windows/info.json` 固定 `0.2.3.0`、0804/0409 `FileVersion`/`ProductVersion=0.2.3`；`desktop/backend.go appVersion="0.2.3"`；`desktop/frontend/package.json=0.2.3`；`package-lock.json` 顶层与根包 `0.2.3/0.2.3`；`client.ClientVersion="2.0.3"`；`cmd/gamelink-server/main.go defaultVersion="0.2.3"`；`cmd/gamelink-client/main.go` 版本/帮助横幅 `v0.2.3`；新增 `deploy/Dockerfile` `ARG VERSION=0.2.3` 断言，保留原 `ARG VERSION=0.2.3` 于 `mustContain` 列表；CI `--build-arg VERSION=0.2.3`）；协议常量仍断言 `ProtocolVersion=2/ALPN gamelink/2/DatagramVersion=2`。`qaScannerSelfFiles` 增加 `tests/QA-REPORT-v0.2.2.md`；`allowedSpecialIPs` 增加 `0.2.3.0` 并保留 `0.2.0.0/0.2.1.0/0.2.2.0` 历史版本号（只放行版本占位符，真实公网 IPv4 检查未放宽）；`qa_locks_quota_test.go` 等版本字面量未涉及。
- `tests/qa_general_test.go`：`client.ClientVersion` 期望 `2.0.3`（`TestQA09_OldVersionIncompatible` PASS）。
- `tests/qa_harness_test.go`：raw HELLO 自报 `ClientVersion="2.0.3"` 并同步注释；新增 `qaOpCtx(t)`。
- `tests/qa_ln002_invite_sync_test.go`：真实 CLI 文本/JSON 版本期望 `gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`、JSON `version=2.0.3/alpn=gamelink/2/protocol=2` 及注释/日志同步；邀请历史/子进程一次性断言未改。`tests/doc.go`：v0.2.3 测试地图、归档说明、QA10 版本元数据说明。
- 运行时实测（本轮构建 `.tools/tmp/qa-023-gamelink-server.exe` / `qa-023-gamelink-client.exe`，只运行 version/help，不触碰真实用户数据目录）：`gamelink-server version` 与 `version --json` 输出 `gamelink-server 0.2.3 (protocol v2)`；`gamelink-client version` 输出 `gamelink-client 2.0.3 (gamelink/2, ALPN gamelink/2)`；`--json version` 为 `{"alpn":"gamelink/2","name":"gamelink-client","protocol":2,"version":"2.0.3"}`；`help` 首行 `gamelink-client 2.0.3 — Game Link（鸽链）v0.2.3 客户端核心命令行（gamelink/2）`。`QA10 version_metadata_v023`、`QA09 SecretStoreMagicSync` 均 PASS（见 §11.4）。

### 11.4 回归矩阵实跑记录（证据日志均在忽略目录 `.tools/tmp/qa-023-*.log`）

| 项目 | 命令（根目录，`scripts/go.ps1`） | 结果 |
|---|---|---|
| 根质量门 | `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**：gofmt、`go vet ./...`、`go test ./...`（client 5.628s、cmd/gamelink-client 1.022s、cmd/gamelink-server 0.669s、pkg/config 3.161s、pkg/invite/protocol/transport/zbase32 cached、server 25.333s、tests 79.028s）、`go build ./...` 全部通过 |
| 桌面质量门 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **exit 0**：tsc --noEmit；vitest **7 文件 67/67**；vite 生产构建 `index-CizvdTGN.js 361.58 kB / gzip 112.13 kB`；Go vet/test 通过（该脚本 Go 步骤命中缓存，故另跑无缓存） |
| 桌面无缓存 Go 集成 | `desktop/` 下 `go test ./... -count=1 -v`（GOROOT/GOPATH/GOCACHE/GOTMPDIR 指向工作区 `.tools`） | **exit 0，22 PASS / 0 FAIL**：`desktop` 9 顶层（含 `TestDesktopIntegrationV2FullFlow` 1.90s、`TestDesktopIntegrationV2CloseReleaseAndRestart` 0.29s、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline` 0.27s）+ `desktop/shell` 13；真实集成自构建 `gamelink-server` 0.2.3 子进程 + `client.Manager` 2.0.3 |
| 客户端目标压力（Windows 非 race） | `go test ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=200 -v` | **200 PASS / 0 FAIL**（46.902s） |
| 客户端全包（Windows 非 race） | `go test ./client/ -count=5 -shuffle=on -v` | **135 PASS / 0 FAIL**（27 顶层×5，25.902s，seed `1798191459094713700`） |
| UDP/Relay/Restart（Windows 非 race） | `go test ./client/ -run 'UDP\|Relay\|Restart' -count=30 -shuffle=on -v` | **90 PASS / 0 FAIL**（`TestMultiOwnerTCPAndUDP`×30、`TestOwnerRelayDeliversDuringAuthSnapshotWindow`×30、`TestServerRestartAndClientRestartRecovery`×30，21.644s，seed `1798191459186734600`） |
| Owner-ready 回归（Windows 非 race） | `go test ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100 -v` | **100 PASS / 0 FAIL**（15.822s） |
| 修复前负向对照（WSL2 Linux） | 临时无 `.git` 副本替换为旧 `relay_session.go` blob 后 `go test ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=1 -v -timeout 90s` | **确定性 FAIL（exit 1，4.21s）**：`relay_owner_ready_test.go:154: early owner-side UDP datagram never reached the waiting relay path while snapshot sync was held` |
| **WSL2 Linux 真实 `-race`**（全新无 `.git` tar 副本 `/root/qa-v023-race`，18 项环境见 `qa-023-wsl-env.log`） | `go build ./...`；`go vet ./...`；`go test ./client/ -race -run '^TestMultiOwnerTCPAndUDP$' -count=100 -v`；`-run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100`；`-run 'UDP\|Relay\|Restart' -count=30 -shuffle=on`；`go test ./client/ -race -count=5 -shuffle=on`；`go test ./tests/ -race -run '^TestQA05_V023MemberReconnectUDPRecovery$' -count=50`；`go test ./server/ ./pkg/... -race -count=1`；`go test ./cmd/... -race -count=1` | **全部 exit 0**：build/vet；MultiOwner **100/100**（30.672s）；owner-ready **100/100**（18.046s）；UDP\|Relay\|Restart **90/90**（24.503s，seed `1798191713080590694`）；client 全包 **135/135**（28.754s，seed `1798191738053708921`）；QA 新回归 **50/50**（22.414s）；server 30.821s、pkg/config 1.037s、invite 1.014s、protocol 1.082s、transport 1.069s、zbase32 1.011s、cmd/gamelink-client 2.018s、cmd/gamelink-server 1.560s 均 ok；**全部日志 0 DATA RACE / 0 panic** |
| 独立 QA 全量（最终 tests） | `go test ./tests/ -count=2 -shuffle=on -v` | **74 PASS / 0 FAIL**（37 顶层×2，133.144s，seed `1798191804187673800`）；含新增 `TestQA05_V023MemberReconnectUDPRecovery`×2、`TestQA09_SourceCopyWithoutGit`×2（36.14s/32.86s）、`TestQA09_RepositoryHygieneAndSecretScan`×2、`TestQA10_DeployStaticReview/version_metadata_v023`×2 |
| QA04 压力 | `go test ./tests/ -run 'TestQA04_' -count=100 -v`（最后一处 raw 接管测试屏障改造前）；最终代码 `-run 'TestQA04_' -count=50 -v`；最终 `-run 'TestQA04_HostTakeoverAndOpenValidationServer' -count=20 -shuffle=on` | **500 PASS / 0 FAIL**（222.344s）；最终 **250 PASS / 0 FAIL**（93.577s）；最终 raw 接管 **20 PASS / 0 FAIL**（4.416s，seed `1798191791777416400`） |
| LN-002 / QA09 / QA10 / SecretStoreMagicSync | `go test ./tests/ -run 'TestQA09_RepositoryHygieneAndSecretScan\|TestQA09_RuntimeArtifactsContainNoKeys\|TestQA09_SecretStoreMagicSync\|TestQA09_OldVersionIncompatible\|TestQA10_DeployStaticReview\|TestQA02_LN002' -count=2 -shuffle=on -v` | **14 PASS / 0 FAIL**（9.115s，seed `1798191709468677500`）：LN-002 进程内+真实一次性 CLI 子进程各 2 次 PASS（CLI version 2.0.3 gamelink/2）；QA09 卫生/敏感扫描 `candidates=262 textScanned=248 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=35`；SecretStoreMagicSync 核对 `GLFILE2`（file-test-fallback/secrets.json 0600）与 Windows `GLDPAPI2`（dpapi/secrets.dat）；QA10 全部子测试 PASS；最终全量 `-count=2` 日志再次包含这些 PASS（卫生扫描数值一致） |
| 无 `.git` 源码副本完整 QA | 本轮新建 `.tools/tmp/qa-023-nogit`（`git ls-files -co --exclude-standard` 候选 262 文件副本，无 `.git`、无 `.tools` 可执行）后 `go build ./...` + `go test ./tests/ -count=1 -v` | **exit 0**：`go build ./...` 通过；完整 `./tests/` **36 PASS + 1 SKIP / 0 FAIL**（33.875s，日志 `qa-023-nogit-full-tests.log`）。唯一 SKIP 为副本内 `TestQA09_SourceCopyWithoutGit`（副本无 `.tools` 工具链，按设计跳过递归源码副本测试）；副本缺 `.git` 时卫生扫描回退为文件遍历，仍 **PASS**（`candidates=262 textScanned=248 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=35`） |
| Linux 交叉（仅编译/静态，不执行） | Windows Go 1.27.5：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...`、`go vet ./...`、对 10 个根模块包 `go test -c -o …`；`GOOS=linux GOARCH=arm64 go build ./...` | **全部 exit 0**：amd64 build/vet/test -c 10 包（client、cmd/gamelink-client、cmd/gamelink-server、pkg/config、pkg/invite、pkg/protocol、pkg/transport、pkg/zbase32、server、tests）；arm64 build 通过；日志 `qa-023-linux-cross.log` |
| 发布产物只读核对 | `Get-Item`/`Get-FileHash`/`VersionInfo` 比对 `dist/GameLink.exe`、`desktop/build/bin/GameLink.exe` 与 README | 两文件均 **15,796,736 字节 / 15.06 MB**、mtime **2026-12-25 17:19:31 +08:00**、SHA-256 `d08f2316a7c91aceb722e42ccc82bf98409f750151a74d8667363e2022a5c9fc`；PE `FileVersion=0.2.3`/`ProductVersion=0.2.3`/Raw `0.2.3.0`、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`CompanyName=Game Link`、`OriginalFilename=GameLink.exe`、`Comments=基于 QUIC 的游戏联机中继客户端（Windows 桌面版）`；`desktop/README.md` §1.9 数值一致；**未启动 exe** |
| 版本断言 | `go test ./tests/ -run 'TestQA10_DeployStaticReview/version_metadata_v023\|TestQA09_OldVersionIncompatible' -count=1 -v` | **PASS**（2.223s 整包编译运行） |

**无 `.git` 副本说明**：`TestQA09_SourceCopyWithoutGit` 在最终全量 `-count=2` 中两次 PASS（复制候选文件到临时无 `.git` 目录：`go build ./...` + 核心 `pkg/server/client/cmd` 测试 + 选取 QA 测试/仓库扫描）；另由 QA 独立创建无 `.git` 的 262 文件副本运行完整 `./tests/` 得到 **36 PASS + 1 SKIP / 0 FAIL**（见上表，SKIP 仅为副本内跳过递归复制）。WSL2 `-race` 亦在无 `.git` 的 tar 副本 `/root/qa-v023-race` 上完成（`/root/qa-v023-negctl` 同样无 `.git`），证明构建与测试不依赖仓库元数据。

### 11.5 未实跑边界（如实声明，不得写成已通过）

- **Windows 原生 `-race` 未实跑**：Windows 本机未用 mingw/GCC 启用 CGO，上述 Windows 数字全部是非 `-race` 结果。真实 `-race` 证据来自 WSL2 Linux（Ubuntu 24.04.5 LTS，Linux 6.18.40.1-microsoft-standard-WSL2，20 vCPU，Go 1.27.5，gcc 13.3.0，CGO_ENABLED=1），见 §11.4；不得表述为“Windows `-race` 通过”。
- **外部高配云主机/独立 Linux 主机的多轮完整 `-race`、UDP `-race` 长稳/浸泡压力、公网/WAN/NAT/弱网丢包复测未执行**：WSL2 属于同一开发机上的虚拟化 Linux，虽为真实 race detector，但不能替代外部独立主机的多内核/多轮长稳/云主机公网复测；这是 LN-R022-01 最终关闭与发布签署的外部依据，按 captain 准备的 `-race`/公网复测任务书执行并交回结果前，**不得写成已由外部 Linux/公网实测关闭**。本轮外部的 6.35s 超时也未在本地 Windows/WSL2 复现。
- **Docker/镜像、compose、healthcheck、systemd 443 实机未执行**：本机只做 QA10 静态审查与 Docker CLI 可用性探测；`gamelink/2` 的 `GLFILE2`/`file-test-fallback` Linux 运行分支、文件属主/权限保留等只在 Windows 测了严格路径/静态同步或 Linux 编译，未在真实 Linux 服务部署上实跑。
- **B4/C-upgrade 保数据升级未执行**：v0.2.0→v0.2.3、v0.2.2→v0.2.3 在真实 Linux 上保留 `server.json`/证书/`state_file`/客户端数据升级未实跑（本版协议与存储格式不变，仅版本元数据与客户端运行时修复；仍需按复测任务书在外部 Linux 验证）。
- **Windows 人工/GUI 边界未执行**：真实托盘图标、WebView2 交互、关闭弹窗/OS 关机人工流程、SmartScreen/代码签名、真实硬件指纹变化、真实桌面「关于」页面显示未由 QA 实跑；QA **未启动 release exe**/安装器，仅只读核对 PE/哈希/大小与文档；桌面真实集成由桌面工程师的 Go 测试覆盖。
- **GitHub Actions 实际运行、第三方供应链审计**未执行；`dist/` 的 v0.2.3 源码包/新版 `SHA256SUMS`/`RETEST-HANDOFF-v0.2.3.md` 尚未由发布阶段生成（QA 未改 `dist/`；当前仍为旧 v0.2.2 归档/校验文件）；根 `README.md` 与 `docs/release*.md` 仍是 v0.2.2 文本（见 §11.0 文档观察），须由 docs/captain 在冻结前更新。
- **本轮测试改动后的 WSL `-race` 覆盖边界**：WSL `-race` 副本构建于 2026-12-25 17:40:30 +08:00（`client/relay_session.go` SHA-256 `a2baa7ad…`、`tests/qa_v023_udp_recovery_test.go` SHA-256 `2385a990…`）；之后仅对 `tests/qa_persistence_test.go` 的 2 处 raw 固定 sleep 做了事件屏障替换（产品代码与 client 测试未再变），该文件改动在 Windows 最终 `-count=2 -shuffle=on`、QA04 `-count=50` 与 raw `-count=20` 中验证，未在 WSL `-race` 副本重新运行（不涉及 client 修复路径）。

### 11.6 聚焦复现命令

```powershell
# 1) 版本/部署断言
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA10_DeployStaticReview|TestQA09_OldVersionIncompatible|TestQA09_SecretStoreMagicSync' -count=1 -v
# 2) 新 QA 公共 API UDP 重连回归（Bob 3 轮重开 + 服务端重启）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA05_V023MemberReconnectUDPRecovery$' -count=10 -v
# 3) 独立 QA 全量（最终）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v
# 4) 客户端目标/回归（Windows 非 race；真实 -race 需 Linux + gcc，可用 WSL2 bash 运行同命令加 -race）
pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^TestMultiOwnerTCPAndUDP$' -count=200 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client/ -run '^TestOwnerRelayDeliversDuringAuthSnapshotWindow$' -count=100 -v
pwsh -NoProfile -File scripts/go.ps1 test ./client/ -count=5 -shuffle=on -v
# WSL2 Linux 真实 -race（示例；本轮实际脚本见 .tools/tmp/qa-wsl-race.sh，副本在 /root/qa-v023-race）
wsl -- bash -lc 'export PATH=/usr/local/go/bin:$PATH GOPATH=/root/gopath GOPROXY=off GOTOOLCHAIN=local; cd /root/qa-v023-race && go test ./client/ -race -run "^TestMultiOwnerTCPAndUDP$" -count=100 -v'
# 5) 负向对照（临时副本，不修改工作区）：把 client/relay_session.go 换成 git HEAD 旧 blob 后重跑 owner-ready 测试，应 FAIL
# 6) 根/桌面质量门 + 桌面无缓存集成
pwsh -NoProfile -File scripts/check.ps1
pwsh -NoProfile -File desktop/scripts/check.ps1
# 桌面无缓存：在 desktop/ 下运行 .tools\go\bin\go.exe test ./... -count=1 -v（GOROOT/GOPATH/GOCACHE/GOTMPDIR 指向工作区 .tools）
# 7) QA04 压力
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA04_' -count=50 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_HostTakeoverAndOpenValidationServer$' -count=20 -shuffle=on -v
# 8) Linux 交叉（仅编译/静态）：GOOS=linux GOARCH=amd64 CGO_ENABLED=0 下 go build ./...、go vet ./...、逐包 go test -c；GOARCH=arm64 go build ./...
```

### 11.7 对后续发布（captain / release-v0.2.3 / docs）的输入

1. **可发布证据**：LN-R022-01 客户端修复经独立负向对照+Windows 压力+WSL2 Linux 真实 `-race` 多轮验证；新 QA 回归与稳定性审计不弱化断言；根/桌面质量门、桌面 22 顶层无缓存（3 真实集成）、QA 全量 74、QA04 500+250+20、QA09/10/LN-002、无 `.git` 副本、Linux 交叉全通过。QA 未发现需阻断发布的产品实现缺陷。**外部云主机/公网多轮 `-race` 任务书结果仍是最终关闭依据**，发布说明须保留该边界与 §11.5 全部未实跑项。
2. **发布冻结前必须处理**：根 `README.md`/`docs/release.md`/`docs/release-v0.2.3.md`（若尚未创建）仍在讲 v0.2.2 与旧 SHA；`dist/SHA256SUMS` 仍为 v0.2.2；需生成 v0.2.3 源码归档、新版 `SHA256SUMS`（至少覆盖 `GameLink.exe` `d08f2316…`）与新版复测交接说明；`desktop/README.md` §1.9 的 v0.2.3 数据实测一致可保留（旧 v0.2.2 段落建议标明历史）。
3. **测试侧后续（可选）**：WSL `-race` 脚本与负向对照脚本位于 `.tools/tmp/qa-wsl-race.sh`、`qa-wsl-negctl.sh`（忽略目录，不随发布）；如发布阶段要求“最终代码的 WSL `-race` 重新全覆盖”，请在最终 `tests` 冻结后重跑 `qa-wsl-race.sh`（副本会重新 tar 当前工作区）。

### 11.8 v0.2.3 本次变更文件（QA 仅改 `tests/`）

| 文件 | 变更 |
|---|---|
| `tests/QA-REPORT-v0.2.2.md` | **新增**：v0.2.2 QA 报告逐字节归档（修改前 `tests/QA-REPORT.md`，143,779 字节，SHA-256 `1AF74788265662D460389739D080A77FA7DA228F5792300F65DEC6A83C371896`） |
| `tests/QA-REPORT.md` | 标题/阅读指引升 v0.2.3；§0–§10 保留历史原文；追加本章 §11 |
| `tests/qa_v023_udp_recovery_test.go` | **新增**（10,561 字节，SHA-256 `2385a990…`）：`qaV023TunnelsReady`、`qaV023UDPEcho`、`TestQA05_V023MemberReconnectUDPRecovery`（Bob 3 轮重连 + 服务端重启） |
| `tests/qa_harness_test.go`（13+/2-） | raw HELLO 版本 `2.0.3`；新增 `qaOpCtx(t)`（每次操作新鲜 10s 上限） |
| `tests/qa_repo_review_test.go`（31+/26-） | `version_metadata_v023`（desktop/CLI/server/Dockerfile/CI/协议断言）、Dockerfile `ARG VERSION=0.2.3`、CI `--build-arg VERSION=0.2.3`、`allowedSpecialIPs += 0.2.3.0`（保留历史）、扫描自文件加 `QA-REPORT-v0.2.2.md` |
| `tests/qa_general_test.go`（2+/2-） | `ClientVersion=2.0.3` |
| `tests/qa_ln002_invite_sync_test.go`（8+/8-） | 真实 CLI 版本文本/JSON 期望 `2.0.3` 与注释/日志同步 |
| `tests/doc.go`（5+/5-） | v0.2.3 测试地图、归档与 QA10 版本说明 |
| `tests/qa_locks_quota_test.go`（53+/44-） | `qaOpCtx` 逐操作上下文；房主快照改 `qaWaitStatus` 等待；pt1 未绕过断言改为 pt2 真实回显后事件屏障（去 150ms sleep） |
| `tests/qa_profile_tray_test.go`（18+/15-） | `qaOpCtx` 逐操作上下文；a2 被锁断言改为 a1 真实回显后事件屏障（去 200ms sleep） |
| `tests/qa_persistence_test.go`（23+/19-） | `qaOpCtx`；旧房主 REPLACED 两处负向断言改事件屏障（去 700ms/500ms sleep）；raw 接管两处负向窗口改真实流/RPC 屏障（去 120ms/150ms sleep） |
| `tests/qa_relay_test.go`（10+/9-） | `qaOpCtx`；删除停用/离线 UDP 负向断言前的两处 150ms sleep（保留 1.3s `udpExpectNoReply` 与后端命中数断言） |
| `tests/qa_fingerprint_test.go`（7+/7-）、`tests/qa_invites_test.go`（15+/16-）、`tests/qa_permissions_test.go`（36+/36-） | 仅将共享起始 deadline 的 `ctx` 改为 `qaOpCtx(t)` 逐操作上下文（含 invites `kctx`），断言未改 |

（QA 未改动上游产品/桌面/部署/文档改动：t1 的 `client/` 产品修复与测试、`cmd/gamelink-client/*`、`docs/client-v2-api.md`；t2 的 `cmd/gamelink-server/*`、`deploy/Dockerfile`、`.github/workflows/ci.yml`、`server/deploy_test.go`、`server/udp_lifecycle_test.go`；t3 的 `desktop/*` 与 `dist/GameLink.exe` 重建。QA 另在忽略目录 `.tools/tmp/` 产生验证日志、WSL 副本 `/root/qa-v023-race`、负向对照 `/root/qa-v023-negctl` 与 `.tools/tmp/qa-023-nogit` 无 `.git` 副本，均不进入版本库。）

---

## 12. v0.2.4 独立 QA 复验：LN-R023-01 端口分配器修复、LN-R023-02 产品边界与测试侧规避、数据面同步屏障强化、版本同步与全量回归（2026-12-25）

### 12.0 结论

**PASS（Windows 本机可执行范围 + 本机 WSL2 Linux 真实内核/真实 `-race` 范围）**。v0.2.4 是**测试可靠性补丁**：协议 `gamelink/2`、客户端/服务端/桌面运行逻辑、公开 API、依赖、配置/状态格式与部署语义均未变，改动限于 `tests/`（QA 报告与测试代码）与版本元数据（t2/t3/t4 已在各自范围完成）。独立 QA 确认：

- **LN-R023-01 修复成立**：`tests/` 引入按顶层测试作用域保证 TCP/UDP 端口互不重复的分配器；`freeTCPPort/freeUDPPort/freeUDPPortNotIn/reserveUDPAddr` 全部经它分配（保留原签名，自动覆盖既有 **28 行调用点 / 40 次语法调用**）；同测试内连续/复合/并发分配与 `freeUDPPortNotIn` 排除均唯一，不长期占位、耗尽明确失败；`PORT_CONFLICT` 断言、测试与轮次一条未删、未放宽、未加固定 sleep。
- **LN-R023-02（低风险产品边界/已知限制，非 v0.2.4 阻断）被发现并完成测试侧规避**：长压发现外部端口若取自 OS 临时端口范围，Linux 上新建 QUIC wildcard（`0.0.0.0`）UDP socket 可抢占刚释放的外部端口，导致请求者 `127.77.x.y:<external_port>` 回环监听在占用 socket 生命周期内 `bind: address already in use`；经 captain 决策授权方案 A，仅把夹具端口改为**非临时范围 20000–29999**（随机起点顺序探测、逐个真实 bind 验证空闲、仍走去重与 `t.Cleanup`），产品运行时不在本版修改。真实用户若把 `external_port` 选在 OS 临时端口范围也可能遇到同类低概率问题，部署/使用文档应引导避开（见 §12.2、§12.7）。
- **测试同步缺口已修复并保留/强化断言**：QA04 在服务端重启后仅等三条 TCP 隧道 online 即发 UDP 回显的假设，以及其它 `udpEchoVia` 站点只等单条/仅 TCP 的同类缺口，统一改为等待**所需全部隧道 Enabled&&Online 且无 `ListenErrors`** 的公开快照屏障；UDP 超时预算 **8s/350ms/60ms 未放宽**，失败附 attempts 与四端状态诊断；`udpRoundTripVia` 此前只检查 `err` 而忽略 `ok` 的漏洞已改为 `err != nil || !ok` 严格失败。WSL2 长压 QA04 `-count=500` 连续 3 次全部 PASS（0 FAIL / 0 PORT_CONFLICT / 无 bind 错误 / 无 8s 超时）。
- **版本/部署断言已同步**：server `0.2.4 (protocol v2)`、client/CLI `2.0.4`、desktop `0.2.4`（PE 固定 `0.2.4.0`）、Dockerfile/CI `ARG VERSION=0.2.4`、CLI 帮助横幅 `v0.2.4`；协议 v2、`GLFILE2`、`GLDPAPI2` 严格断言与真实密钥扫描未放宽。`dist/GameLink.exe` 大小/SHA-256/PE 与 desktop README 实测一致。
- **外部 v0.2.3 复测结论（历史关闭证据，QA 引用 captain 同步结果，未由本机重跑）**：外部独立 Linux 主机 `-race` **8/8**、**LN-R022-01 closed**、**B4/C-upgrade PASS**；v0.2.4 未改 `client/` 运行时逻辑与 `server/` 产品逻辑，继承该修复与兼容性。**v0.2.4 自身的外部 Linux A5 压力/完整 `-race`/Docker/systemd 实机/公网/Windows 人工未执行**，见 §12.5。

### 12.1 LN-R023-01 根因、最终分配器设计与全量审计

1. **外部复测阻断与根因**：v0.2.3 外部 Linux 复测 `QA04 TestQA04_ClientHostOfflineRestartAndDelete -count=200` 中 1/200 失败：`CreateTunnel(player-tcp): PORT_CONFLICT: 外部端口 TCP/38635 已被网络内隧道 host-tun 占用`。旧 `freeTCPPort/freeUDPPort` 每次 `bind 127.0.0.1:0` 后立即 Close；高频 `-count` 下 Linux 临时端口分配器可把刚释放的同一端口再次发给同测试的后续调用，使 host 与 player 的外部端口重名。服务端按 `(protocol, external_port)` 跨所有者校验并返回 `PORT_CONFLICT` 是**正确产品行为**，缺陷在测试夹具。
2. **本机 Linux 复现（修复前逻辑）**：在 WSL2 Linux 回放旧 QA04 分配顺序（行 383–387：`freeTCPPort`×3 与 `freeUDPPort`×2 交错）500,000 次：**TCP 外部端口重名 232 次**（首个 iteration 4151：`extHost=45281 extAdmin=38531 extPlayer=38531`），**UDP 重名 14 次**（首个 iteration 80128：`extAdminUDP=36635 extPlayerUDP=36635`）。纯 `127.0.0.1:0` bind-close 微探针 200,000 次：TCP 相邻重复 26 次、滑动三元组含重复 85/199998；UDP 相邻 7 次、三元组 15/199998；Windows 同探针 100,000 次仅整轮回绕后复用（distinct TCP 12,649 / UDP 14,934），故 Windows 原生复现概率极低，以 WSL2 真实 Linux 证据为准。
3. **最终分配器设计（`tests/qa_port_allocator_test.go`）**：
   - **作用域**：键为顶层测试名（`t.Name()` 取 `/` 前段）；父测试与全部子测试共享同一集合；每个参与分配的 `*testing.T` 只登记一次 `t.Cleanup`，引用计数归零删除作用域条目；`-count=N` 每次重复独立清理，不跨重复累积/泄漏。
   - **唯一性**：`used map[int]string` 统一登记 TCP、UDP、`reserveUDPAddr` 与调用方排除项（比各协议各自唯一更强）；命中已用/排除则重试，上限 `qaPortAllocMaxAttempts=1024`，耗尽返回明确错误并由 `free*` `t.Fatalf`，绝不静默返回重复端口；`freeUDPPortNotIn` 的 `used` 合法端口同时登记为已用，后续不再返回。
   - **端口范围（LN-R023-02 规避）**：真实探针 `qaNonEphemeralProbe` 只在 `[20000, 29999]` 内取候选（低于本机实测 Linux `ip_local_port_range=32768 60999` 与 Windows 动态端口：TCP `1024+13977`、UDP `49152+16384`），以时间/PID 派生的随机起点 + 全进程 TCP/UDP 共享原子计数器顺序轮转；每个候选显式 `bind 127.0.0.1:<port>` 成功并 Close 才返回（已被其它进程或 wildcard socket 占用的候选自动跳过），不保留任何监听/占位套接字，因此不影响真实 relay 在 `127.77.x.y:<port>` 的绑定；`reserveUDPAddr` 同样使用该范围。
   - **探针注入**：`qaPortAllocator.probe` 可注入；回归用确定性“立即复用恶劣内核”（每次新候选连续返回两次、有限池轮转）与常量探针证明唯一性不依赖 OS 偶然性。
4. **全量调用点审计（自动覆盖，无遗漏）**：

   | 文件 | 调用行 | 语法调用数 | 备注 |
   |---|---|---|---|
   | `qa_locks_quota_test.go` | 19, 148, 201, 218, 267, 388 | 11 | 含 4 连 TCP、3 连 TCP 与循环/子场景多次分配 |
   | `qa_relay_test.go` | 39, 138, 139, 210, 337, 780 | 10 | 3 连 TCP/UDP、`missingLocal/extMissing`、`freeUDPPortNotIn(t, extH, extA, extP)` |
   | `qa_profile_tray_test.go` | 113, 116, 520, 538, 604 | 7 | 同测试跨阶段多次 TCP |
   | `qa_persistence_test.go` | 383–387, 673 | 6 | **LN-R023-01 触发站点**（3 TCP + 2 UDP 交错） |
   | `qa_permissions_test.go` | 430, 446, 509 | 3 | 行 446 闭包在测试内被调用 3 次 |
   | `qa_v023_udp_recovery_test.go` | 103 | 2 | UDP+TCP 复合表达式 |
   | `qa_repo_review_test.go` | 353 | 1 | 单端口 |
   | **合计** | **28 行** | **40 次** | 全部因保留签名自动经 `qaTestPorts.alloc`；另 `reserveUDPAddr`（`qa_harness_test.go:169` 调用点）由手写 bind-close 迁入分配器 |

   其它端口模式审计：`startQATCPEcho/startQAUDPEcho` 在 `127.0.0.1:0` 绑定并持有至 `t.Cleanup`，同协议不会被 OS 重发（未改）；`qa_relay_test.go:756` 的 `127.0.0.2:0` 金丝雀监听是故意的非本机回环目标验证（未改）；`rawCreateTunnel` 字面量端口只在原始协议测试使用、同一网络内静态互异，不同协议同号是 `qa_general_test.go:396-402` 明确验证的产品语义（未改）；`DialUDP`/`udpRoundTripVia` 的临时源端口非夹具分配。**未改动任何 `PORT_CONFLICT` 断言**（`qa_general_test.go:397` 原样；`qa_persistence_test.go:389-395` 的 `mustCreateTunnel` 原样），未删除/跳过测试、未减少轮次、未新增任何固定 sleep（新增等待均为带超时公开状态谓词，10ms 采样）。
5. **新增回归 `TestPortAllocator*`（7 个顶层、9 个子测试）**：`RealSockets`（同测试 512 TCP + 512 UDP + 复合表达式 + `freeUDPPortNotIn` 共 1028 个端口唯一且逐个真实重绑，断言全部位于 20000–29999）；`ProbeSkipsBusyCandidates`（3/4 候选被 `127.0.0.1` 监听占用时只返回空闲者、全占则报错；Linux 上进一步验证 wildcard `0.0.0.0` 被占用候选被跳过，Windows 实测允许 wildcard 与特定地址共存时明确 `t.Log` 跳过该子断言）；`SimulatedRecyclingKernel`（旧策略对照必重复；新分配器 64 端口池全唯一、耗尽报 `after 1024 attempts` 且不再返回重复端口；探针错误/不支持协议原样上抛）；`ExclusionAndCleanup`（排除项跳过且被记住；常量复用探针第二次失败；子测试清理后 `liveScopeCount=0`）；`SubtestScopeShared`（父/子/兄弟共享，子清理不丢集合，`users=1/used=4`）；`Concurrent`（32 goroutine×8 全唯一且可重绑）；`ReserveRelayListen`（`reserveUDPAddr` 同测试不重复、真实服务端可启动、`free*` 不返回监听/预留端口、全部在非临时范围）。

### 12.2 LN-R023-02：长压发现、根因、范围决策与数据面同步强化

1. **最初观察（旧分配器）**：t1 在 WSL2 长压 QA04 `-count=500` 偶发 `qa_persistence_test.go:509/510 udp echo via ... timed out`（8s 预算耗尽，`PORT_CONFLICT=0`）；pristine v0.2.3 基线同命令 2 次中 1 次同型失败（`baseline_seq500_b`，line510 payload31），说明属 v0.2.3 既有现象，非端口唯一性修复引入。
2. **按 captain 指示先处理测试同步缺口**：
   - `qa_harness_test.go` 新增 `qaWaitTunnelsReady`（公开快照：在线/已连接/有快照、`len(ListenErrors)==0`、指定隧道全部 `Enabled&&Online`；超时输出 `qaTunnelStatusText` 完整诊断）、`qaTunnelDiag`；`udpEchoVia` 保持 8s/350ms/60ms，仅新增尝试次数计数与可选失败诊断。
   - `qa_persistence_test.go` QA04：基线、房主离线、服务端重启后均等待所需全部隧道（重启后为**四端各自快照的全部 5 条隧道**，含 `admin-udp/player-udp`）就绪后再回显；`admin StopNetwork→StartNetwork` 后同时等待 admin 自身与 guest 快照中 admin TCP+UDP 两项 online 且无 `ListenErrors`；所有正向往返 UDP 回显失败时附四端状态诊断。
   - `qa_persistence_test.go` 行 537 原 `if _, _, err := udpRoundTripVia(...); err != nil` 只看 `err`（该函数超时返回 `ok=false, err=nil`，会静默放过绑定失败/超时）；改为 **`err != nil || !ok` 才 fatal** 并附诊断（严格强化，保留 8s/350ms/60ms）。
   - `qa_relay_test.go` `TestQA05_MultiOwnerUDP`：基线为 guest/admin/player/host 四位请求者分别等待其快照中全部 3 条 UDP 隧道 online 且无 `ListenErrors`；`admin` 重新启用/离线期间/重开、第二网络加入后等站点均改为 `qaWaitTunnelsReady` 要求全部相关隧道（不再单条/TCP-only）并附请求者诊断。`qa_v023_udp_recovery_test.go` 既有 `qaV023TunnelsReady`（全部 BobUDP+BobTCP、无 `ListenErrors`）审计确认已满足同类同步要求，未放宽。
3. **新屏障捕获真实 bind 失败（`syncfix_a`，旧临时范围分配器，WSL2 单进程 `-count=500`）**：失败于 `qa_persistence_test.go:549`：`timed out waiting for guest snapshot sees admin TCP+UDP tunnels online/no ListenErrors after admin StartNetwork: state=online connected=true hasSnapshot=true hostOnline=true rev=19 listen_errors=[{udp 54055 127.77.54.1:54055 listen udp4 127.77.54.1:54055: bind: address already in use}] relay_errors=[] tunnels=[admin-tcp enabled=true online=true, admin-udp enabled=true online=true]`；重试持续 >10s（sweepLoop 每 80ms 重试仍失败）。同一批 `syncfix_b/syncfix_c` 分别 PASS（126.297s / 127.074s）；原 509/510 在 3 次中均未失败（a 已通过它们后才在 549 失败）。
4. **根因（高置信，已用内核探针证实）**：`54055` 是旧分配器从 OS 临时范围取的外部端口 `extAdminUDP`。admin `StopNetwork` 后 guest `syncNetwork` 关闭并删除 `127.77.54.1:54055` 的 UDP listener，端口释放；admin `StartNetwork` 新建 QUIC 客户端连接，其 UDP socket 由内核自动绑定 wildcard `0.0.0.0:<临时端口>`，可能选中刚释放的 `54055`；admin 恢复 online 后 guest 重新绑定 `127.77.54.1:54055`，在 Linux 上与持有 `0.0.0.0:54055` 的 QUIC socket 冲突直到该 socket 关闭（整个 admin 会话），故永久/长时间失败。WSL2 探针：`127.0.0.1:P` 与 `127.77.54.1:P` 可同时绑定；`0.0.0.0:P` 被占用时 `bind 127.0.0.1:P` / `127.77.54.1:P` 均 `address already in use`；`net.DialUDP(nil,...)` 本地为 `127.0.0.1:<临时>`，而 QUIC 监听 socket 为 wildcard。Windows 探针：TCP/UDP 的 `0.0.0.0:P` 与 `127.0.0.1:P`/`127.77.54.1:P` 可同时绑定（Windows 不强制该 wildcard 互斥），**故该 bind 失败在 Windows 未复现、主要风险在 Linux**；Windows TCP/UDP 临时范围实测亦不含 20000–29999。
5. **决策与最终验证**：QA 立即上报 captain；captain 判定 **LN-R023-02 为低风险产品边界/已知限制、非 v0.2.4 阻断**，授权方案 A（仅 tests 分配器改为非临时范围，保持产品运行逻辑不变，不在本版做运行时避让）。实施后 WSL2 最终副本（无 `.git`，270 文件，当前 0.2.4 产品 + 最终 tests）qa04 单进程顺序 3×`-count=500`：**131.481s / 136.753s / 133.169s 全 PASS，0 FAIL、0 PORT_CONFLICT、0 bind 错误、0 8s 超时**；全量 `-count=2 -shuffle=on`、全量 `-race`、定向 `-race -count=10` 全 PASS（§12.4）。Windows 最终 `-count=300/500` 全 PASS。**结论：LN-R023-01 夹具端口重名已消除；LN-R023-02 的测试侧 bind 失败已消除；产品侧已知限制仅记录与文档引导，不外推为运行时已修复。**
6. **产品侧建议（docs-v024/使用文档）**：`external_port` 避开 OS 临时端口范围（Linux 默认 32768–60999、Windows 默认 49152–65535；建议使用 8443/443 等固定低位端口或 20000–29999 等非临时范围）；如遇所有者重连后某 UDP/TCP 隧道映射持续 unavailable，可重启请求者客户端释放冲突 socket 或更换 `external_port`。未来版本可评估运行时避让（如监听冲突重试/端口选择策略），不属 v0.2.4 范围。

### 12.3 版本/部署断言同步与运行时核对

- `tests/qa_repo_review_test.go`：QA10 子测试 `version_metadata_v023 → version_metadata_v024`：`desktop/wails.json productVersion=0.2.4`；`desktop/build/windows/info.json` 固定 `0.2.4.0`、0804/0409 `FileVersion/ProductVersion=0.2.4`；`desktop/backend.go appVersion="0.2.4"`；`desktop/frontend/package.json=0.2.4`；`package-lock.json` 顶层与根包 `0.2.4/0.2.4`；`client.ClientVersion="2.0.4"`；`cmd/gamelink-server/main.go defaultVersion="0.2.4"`；`cmd/gamelink-client/main.go` 版本/帮助横幅 `Game Link（鸽链）v0.2.4 客户端核心命令行（gamelink/2）`；`deploy/Dockerfile` `ARG VERSION=0.2.4`（含 `mustContain` 列表）；CI `--build-arg VERSION=0.2.4`。协议常量仍断言 `ProtocolVersion=2/ALPN gamelink/2/DatagramVersion=2`。
- `qaScannerSelfFiles` 新增 `tests/QA-REPORT-v0.2.3.md`（历史归档不参与文本扫描）；`allowedSpecialIPs` 新增 `0.2.4.0` 并保留 `0.1.0.0–0.2.3.0/2.0.0.0/6.0.0.0/1.2.3.4` 历史版本/占位符（仅版本号，不放宽真实公网 IPv4、本机路径、真实格式密钥/邀请码检查）。
- `tests/qa_general_test.go` `ClientVersion=2.0.4`；`tests/qa_harness_test.go` raw HELLO 自报 `ClientVersion="2.0.4"` 与注释；`tests/qa_ln002_invite_sync_test.go` 真实 CLI 文本/JSON 期望 `gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)`、`version=2.0.4/alpn=gamelink/2/protocol=2` 及注释/日志；`tests/doc.go` 升 v0.2.4 测试地图、归档与 QA10 说明。`GLFILE2`/`GLDPAPI2` 静态同步与 Windows DPAPI 严格运行时断言未改。
- **运行时实测**（临时构建 `.tools/tmp/qa-024-bin/gamelink-server.exe`、`gamelink-client.exe`，只运行 version/help/`--json version`，不触碰真实用户数据目录，临时二进制不进入版本库）：`gamelink-server version` → `gamelink-server 0.2.4 (protocol v2)`；`gamelink-client version` → `gamelink-client 2.0.4 (gamelink/2, ALPN gamelink/2)`；`gamelink-client --json version` → `{"alpn":"gamelink/2","name":"gamelink-client","protocol":2,"version":"2.0.4"}`；`gamelink-client --help` 首行 → `gamelink-client 2.0.4 — Game Link（鸽链）v0.2.4 客户端核心命令行（gamelink/2）`。
- **发布产物只读核对**：`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 均为 **15,796,736 字节 / 15.06 MB**、mtime **2026-12-25 19:57:47 +08:00**、SHA-256 **`F182AE3069C13BE3D8B3E0EDEBEE3C404069C6458F391BA274BED411E00BF3CA`**；PE `FileVersion=ProductVersion=0.2.4`、Raw `0.2.4.0`、`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`；`desktop/README.md` 版本/大小/哈希/PE 与实测一致（旧 v0.2.3 `d08f2316…` 仅历史）。**QA 未启动该 exe**。根 `README.md` 与 `docs/release*.md` 在 QA 复验时仍为 v0.2.3 文本（QA 范围不改 docs，由 docs-v024/captain 冻结前更新）。

### 12.4 回归矩阵实跑记录

环境：Windows 11 家庭中文版 10.0.22631，Go 1.27.5 windows/amd64（`.tools/go`，`scripts/go.ps1`）；WSL2 Ubuntu 24.04.5 LTS，Linux 6.18.40.1-microsoft-standard-WSL2 x86_64，20 vCPU，Go 1.27.5 linux/amd64，gcc 可用。WSL 最终副本 `/root/qa-v024/final` 为当前工作树（0.2.4 产品/部署/desktop 元数据 + 最终 tests）无 `.git` 归档解包，共 **270 个文件**（不含 `.tools/.git/node_modules/dist/build/bin`），所有 WSL 运行均在该副本、单进程顺序执行（避免多进程共享 `127.77` 回环命名空间的串扰）。

| 项目 | 命令 / 范围 | 结果与证据 |
|---|---|---|
| 版本/部署静态与运行期断言 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_RepositoryHygieneAndSecretScan\|TestQA09_RuntimeArtifactsContainNoKeys\|TestQA09_SecretStoreMagicSync\|TestQA09_OldVersionIncompatible\|TestQA10_DeployStaticReview\|TestQA02_LN002' -count=1 -v` | **PASS**（exit 0，4.618s）：`TestQA10_DeployStaticReview` 全部子测试（dockerfile/compose/systemd_unit/server_example_config_v2/**version_metadata_v024**）PASS，`docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`（仅静态审查）；`TestQA09_OldVersionIncompatible` PASS（`ClientVersion=2.0.4`）；`TestQA09_SecretStoreMagicSync` PASS（`GLFILE2`/`GLDPAPI2` 未放宽）；`TestQA09_RepositoryHygieneAndSecretScan` PASS：`candidates=267 textScanned=252 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=37 (all loopback/RFC1918/RFC5737/doc-example/version-placeholder)`；`RuntimeArtifactsContainNoKeys` PASS（server debug 日志 756 字节无密钥/载荷/PEM/DPAPI；host/guest DPAPI `secrets.dat`）；LN-002 进程内 32 轮与真实一次性 CLI 子进程 PASS（CLI version 2.0.4）。 |
| 分配器回归（Windows） | `scripts/go.ps1 test ./tests/ -run '^TestPortAllocator' -count=1 -v`；`-count=50` | **PASS**：7 顶层/9 子测试（`ProbeSkipsBusyCandidates` 在 Windows 记录“内核允许 wildcard 与特定地址共存，跳过 wildcard 子断言”，其余全跑）；`-count=50` `ok ... 13.049s`（0 FAIL）。 |
| 分配器回归（WSL2 Linux） | final 副本 `go test ./tests/ -run '^TestPortAllocator' -count=1 -v`；`-race -count=3`；`-race -run '^TestPortAllocator\|^TestQA04_ClientHostOfflineRestartAndDelete$' -count=10` | **PASS**：`ok ... 0.033s`（Linux 上 `ProbeSkipsBusyCandidates` wildcard 子断言实际执行通过，无 skip 日志）；`-race` count3 PASS（0 DATA RACE）；定向 `-race` count10 PASS（7.002s）。 |
| QA04 压力（Windows 非 `-race`） | `scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300` / `-count=500`（最终范围与屏障） | **PASS**：`-count=300` `ok ... 114.508s`；`-count=500` `ok ... 199.691s`；0 FAIL / 0 PORT_CONFLICT。 |
| **QA04 长压（WSL2 Linux 最终代码）** | `/root/qa-v024/final` 单进程顺序 3 次 `-run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=500`（日志 `/root/qa-v024/qa04v2_500_{a,b,c}.log`） | **3/3 PASS**：`a` `ok ... 131.481s`、`b` `ok ... 136.753s`、`c` `ok ... 133.169s`；全部 0 FAIL、0 PORT_CONFLICT、0 bind 错误、0 8s 超时；新屏障（四端全部 5 隧道/no ListenErrors、admin StartNetwork 后两隧道/no ListenErrors）与行 537 严格 `ok` 断言均通过。 |
| 对照实验（修复前/旧范围，仅用于诊断，不作为最终代码失败） | 旧分配序列回放 500,000 次；旧临时范围 `syncfix_a/b/c`（更新后 tests，WSL2 各 `-count=500`）；pristine v0.2.3 基线 `-count=300/500` | 旧序列回放：TCP 重名 232、UDP 重名 14；旧临时范围 `syncfix_a` **FAIL line549**（guest `admin-udp` listener `127.77.54.1:54055 bind: address already in use`，`rev=19`、两隧道 online、`relay_errors=[]`；LN-R023-02 根因证据），`syncfix_b/c` PASS（126.297s/127.074s）；pristine 基线 `-count=300` PASS、`-count=500` 2 次中 1 次 FAIL line510 `udp echo ... timed out`（payload31，PORT_CONFLICT=0，LN-R022 类测试同步窗口的既有历史现象；最终屏障/范围下不再出现）。 |
| 端口密集多轮（Windows） | `scripts/go.ps1 test ./tests/ -run 'TestQA04\|TestPort\|TestQA05\|TestQA06\|TestQA07\|TestQA08\|TestQA01\|TestQA03' -count=10` | **PASS**：`ok ... 191.826s`，exit 0，0 FAIL（覆盖 TCP/UDP 多所有者、锁定配额、托盘、持久化/重启、权限、分配器；最终版本/范围/屏障）。 |
| 全量乱序（Windows） | `scripts/go.ps1 test ./tests/ -count=2 -shuffle=on` | **PASS**：`ok ... 128.423s`，exit 0，0 FAIL（44 个顶层测试×2，含 QA09 无 `.git` 源码副本、QA10、LN-002 真实 CLI、7 个分配器用例；seed 未在非 `-v` 摘要中记录）。 |
| 全量乱序（WSL2 Linux） | final 副本 `go test ./tests/ -count=2 -shuffle=on` | **PASS**：`ok ... 57.226s`，exit 0，FAIL=0，PORT_CONFLICT=0。 |
| 全量 `-race`（WSL2 Linux） | final 副本 `go test -race ./tests/ -count=1` | **PASS**：`ok ... 37.738s`，exit 0，FAIL=0，0 DATA RACE/panic（含 QA09 扫描/无 `.git` 副本/QA10、全量 QA 与分配器）。 |
| 根质量门 | `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**（72.4s）：gofmt、go vet、go test `./...`（client 4.440s、cmd/gamelink-client 0.553s、cmd/gamelink-server 0.629s、pkg/config 0.074s、pkg/invite/protocol/transport/zbase32 cached、server 23.906s、tests 67.378s）、go build 全过。 |
| 桌面质量门 | `pwsh -NoProfile -File desktop/scripts/check.ps1` | **exit 0**：tsc --noEmit；vitest **7 文件 67/67**；vite 生产构建 `index-ChNllan4.js 361.58 kB / gzip 112.13 kB`；Go gofmt/vet/test（cached）ok。 |
| 桌面无缓存 Go 集成 | `desktop/` 下 `.tools/go/bin/go.exe test ./... -count=1 -v`（GOROOT/GOPATH/GOCACHE/GOTMPDIR 指向工作区 `.tools`） | **exit 0**：**22 个顶层 PASS / 0 FAIL** + 3 个子测试 PASS（desktop 9 + shell 13；含 `TestDesktopIntegrationV2FullFlow` 1.67s、`TestDesktopIntegrationV2CloseReleaseAndRestart` 0.26s、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline` 0.27s 三个真实 server 0.2.4 子进程 + client.Manager 2.0.4 集成）。 |
| 无 `.git` 副本完整 tests（Windows 与 WSL2 Linux） | Windows `.tools/tmp/qa-024-nogit`（最终工作树 tar 解包，**270 文件、无 `.git`、无 `.tools`**）`go test ./tests/ -count=1 -v`；WSL2 `/root/qa-v024/final`（同一最终树，270 文件、无 `.git`）上表全部运行 | **Windows 副本 exit 0**：`ok ... 34.204s`，**43 顶层 PASS + 1 SKIP / 0 FAIL**，子测试 70 PASS；唯一 SKIP 为副本内 `TestQA09_SourceCopyWithoutGit`（副本无 `.tools` 工具链/PATH，不递归复制，属设计边界；非跳过产品断言）；其余含 QA09 卫生扫描 PASS（`candidates=267 textScanned=252 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 distinctIPv4Seen=37`）、QA10、7 个分配器用例、QA04 全 PASS。**WSL2 副本**无 `.git` 下 `-count=2 -shuffle=on`、`-race -count=1`、QA04 3×500 等全部通过（PATH 含 Linux Go，`TestQA09_SourceCopyWithoutGit` 在全量中 PASS）。 |
| Linux 交叉（仅编译/静态，Windows Go） | `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`：`go build ./...`、`go vet ./...`；`go test -c -o .tools/tmp/qa-024-cross/<pkg>.test` 覆盖 `client cmd/gamelink-client cmd/gamelink-server pkg/config pkg/invite pkg/protocol pkg/transport pkg/zbase32 server tests` 10 包；`GOARCH=arm64 go build ./...` | **全部 exit 0**：amd64 build/vet 0；10 个测试二进制均生成（client 15,206,632B、tests 15,908,766B 等，见 `.tools/tmp/qa-024-linux-cross.log`）；arm64 build 0。交叉编译只证明可构建，不等于运行；Linux 运行证据为上表 WSL2 实跑。 |
| 发布产物只读核对 | `Get-Item` / `Get-FileHash` / `VersionInfo` 比对 `dist/GameLink.exe`、`desktop/build/bin/GameLink.exe` 与 `desktop/README.md` | 两文件字节/SHA-256/mtime/PE 完全一致且与 desktop README 相符（数值见 §12.3）；**未启动 exe**。根 README/docs release 仍是 v0.2.3（待 docs-v024，不属于 QA 范围）。 |

证据日志（忽略目录，不进入版本库）：Windows `.tools/tmp/qa-024-*.log`（`root-check`、`desktop-check`、`desktop-nocache`、`win-qa04-300/500`、`win-full-shuffle2`、`win-portdense-10`、`win-qa0910`、`win-alloc-final`、`nogit-full-tests`、`linux-cross`）、临时二进制 `.tools/tmp/qa-024-bin/`、交叉测试二进制 `.tools/tmp/qa-024-cross/`、无 `.git` 副本 `.tools/tmp/qa-024-nogit/`；WSL `/root/qa-v024/*.log`（`qa04v2_500_a/b/c`、`final_full_shuffle2`、`final_race_full`、`final_race_target`、`final_alloc_race3`、`final_alloc_v`、`syncfix_a/b/c`、`alloc_linux_v`、`baseline_seq500_a/b`、`baseline_seq500_a` 等）与脚本 `.tools/tmp/wsl_*.sh`。

### 12.5 未实跑边界（如实声明，不得写成已通过）

- **v0.2.4 外部独立主机 A5 压力/完整 `-race` 未执行**：本轮压力与真实 `-race` 均在**同一开发机 WSL2**（虚拟化 Linux，20 vCPU）与 Windows 原生（无 `-race`）完成；WSL2 不能替代外部独立 Linux/高配云主机的多轮 A5、完整 `-race`、UDP 长稳与公网/NAT 复测。v0.2.4 发布候选仍需按更新后的外部复测任务书执行 A5 等项并交回结果；**不得写成 v0.2.4 已由外部 Linux 实测通过**。v0.2.3 外部 `-race` 8/8、LN-R022-01 closed、B4/C-upgrade PASS 是历史版本关闭证据（captain 同步），不是 v0.2.4 的外部运行证据。
- **LN-R023-02 仅测试侧规避 + 已知产品限制记录**：Linux 上 wildcard QUIC socket 抢占 OS 临时范围外部端口导致 `127.77.x.y:<port>` 回环监听 bind 失败的根因已由探针与失败诊断证实；测试夹具已移出临时范围并长压通过；**产品运行时避让不在 v0.2.4 范围、未修复**。Windows 探针显示 wildcard 与特定地址可同时绑定，该 bind 失败在 Windows 未复现；真实外部 Linux 内核/网络命名空间差异与生产环境固定 external_port 位于临时范围时的实际发生率未实测。真实用户应避开临时端口范围（§12.7）。
- **Docker/systemd 实机未执行**：本机 Docker CLI 不可用（QA10 `docker_runtime_availability` 记录 `DOCKER-UNAVAILABLE`）；Dockerfile/compose/systemd/示例配置仅静态审查 + `server/deploy_test.go` 等产品测试通过；v0.2.4 Docker 8443/udp 构建/启动/健康/只读/重启、systemd 443/udp 非 root/SIGTERM/持久化未在本轮执行。
- **B4/C-upgrade v0.2.4 未执行**：v0.2.4 仅版本元数据变化（协议/存储格式/GLFILE2/DPAPI 不变），历史 B4/C-upgrade PASS 为 v0.2.3 外部证据；v0.2.4 保数据升级需按外部任务书验证或由不受影响的代码审计说明，不写成 v0.2.4 已实跑。
- **公网/WAN/NAT/弱网、真实 GUI/WebView2/托盘人工、OS 关机弹窗、SmartScreen/代码签名、真实硬件指纹、安装器未执行**；QA **未启动 `dist/GameLink.exe`**，仅只读核对 PE/哈希/大小与 README；桌面真实集成由 `desktop` 无缓存 Go 测试覆盖，不等同人工 GUI 复核。
- **Windows 原生 `-race` 未执行**（Windows 工具链 `CGO_ENABLED=0`/未用 mingw 强跑）；真实 `-race` 证据仅 WSL2 Linux。Linux 交叉编译/`go test -c` 仅是静态构建证据。
- **根 README/`docs/release*.md`/`dist/SHA256SUMS`/v0.2.4 源码归档/复测交接说明尚未由 docs/release 阶段更新**（QA 复验时根 README 与 release 仍为 v0.2.3 文本；QA 未改 docs/dist）；doc-v024 需写入 LN-R023-02 external_port 建议与外部 A5 复测任务书；冻结前由 docs-v024/captain/release 处理并重新生成校验文件。
- **外部 v0.2.3 关闭证据的引用边界**：`-race 8/8 / LN-R022-01 closed / B4/C-upgrade PASS` 来自 captain 同步的外部复测结论，QA 未取得/未独立重跑外部原始报告与日志；引用仅作为 v0.2.3 历史关闭记录，详见 v0.2.4 发布/复测文档。

### 12.6 聚焦复现命令

```powershell
# 1) 版本/部署/QA09/QA10/SecretStoreMagicSync/OldVersionIncompatible/LN-002
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA09_RepositoryHygieneAndSecretScan|TestQA09_RuntimeArtifactsContainNoKeys|TestQA09_SecretStoreMagicSync|TestQA09_OldVersionIncompatible|TestQA10_DeployStaticReview|TestQA02_LN002' -count=1 -v
# 2) 端口分配器回归（Windows 无 -race；Linux 加 -race）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestPortAllocator' -count=1 -v
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestPortAllocator' -count=50
# 3) QA04 压力（Windows 非 -race）
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=500
# 4) 端口密集/全量乱序/质量门
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -run 'TestQA04|TestPort|TestQA05|TestQA06|TestQA07|TestQA08|TestQA01|TestQA03' -count=10
pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on
pwsh -NoProfile -File scripts/check.ps1
pwsh -NoProfile -File desktop/scripts/check.ps1
# 5) WSL2 Linux 最终无 .git 副本（示例；本轮实际脚本 .tools/tmp/wsl_run024.sh、wsl_stress024.sh、wsl_final_runs.sh）
wsl -d gamelink-diag -- bash -lc 'export PATH=/usr/local/go/bin:$PATH GOPATH=/root/gopath GOCACHE=/root/.cache/go-build-qa024 GOTOOLCHAIN=local; cd /root/qa-v024/final && go test ./tests/ -run "^TestPortAllocator" -count=1 -v && go test ./tests/ -run "^TestQA04_ClientHostOfflineRestartAndDelete$" -count=500 && go test ./tests/ -count=2 -shuffle=on && go test -race ./tests/ -count=1'
# 6) Linux 交叉（Windows）：GOOS=linux GOARCH=amd64 CGO_ENABLED=0 下 go build ./...、go vet ./...、逐包 go test -c；GOARCH=arm64 go build ./...
```

### 12.7 对后续发布（captain / docs-v024 / release-v0.2.4）的输入

1. **可发布证据**：LN-R023-01 经外部 1/200 复现依据 + 本机 Linux 旧序列回放 232/14 次重名 + 确定性恶劣内核对照 + 分配器 7 回归 + Windows QA04 300/500 + WSL2 3×500 + 全量/乱序/`-race` 验证；LN-R023-02 经真实失败诊断与探针定位，已按 captain 决策完成测试侧规避且长压 3×500 全绿；版本/部署/产物核对一致；无阻断发布的新增产品实现缺陷（LN-R023-02 为低风险产品边界/已知限制，非 v0.2.4 阻断）。**外部独立主机的 v0.2.4 A5/完整 `-race` 等仍是最终外部签署依据，发布说明须保留 §12.5 全部未实跑边界。**
2. **docs-v024 必须写入的 LN-R023-02 指引**：部署/使用/FAQ 说明 `external_port` 建议避开 OS 临时端口范围（Linux 默认 32768–60999、Windows 默认 49152–65535；可选固定低位端口如 8443/443 或 20000–29999 等非临时范围）；若所有者重连/重启后请求者映射持续不可用，检查客户端 `ListenErrors`/`listen_errors` 是否含 `address already in use`，可重启请求者客户端释放被 QUIC wildcard socket 占用的端口或更换 `external_port`；说明这是 Linux 内核 wildcard 与特定地址绑定互斥下的已知低风险边界，v0.2.4 运行时未改、后续版本可评估避让；Windows 探针允许共存，但建议跨平台统一避开临时范围。
3. **复测任务书 v0.2.4（外部）**：在 v0.2.3 A3/A5 基础上，A5 明确要求 QA04 `-count=300/500`（Linux 单进程顺序、避免多进程共享 127.77 命名空间并行）、`tests -count=2 -shuffle=on`、完整 `-race` 多轮、`TestPortAllocator -race` 与 `qa_persistence_test.go:549` 类 ListenErrors 诊断零出现；保留 `PORT_CONFLICT` 断言观察；Docker/systemd/B4/C-upgrade 可按本版仅元数据/测试改动做聚焦冒烟，但不得以历史 PASS 代替 v0.2.4 实机记录。
4. **发布冻结前**：docs-v024 更新根 README/docs release（当前仍 v0.2.3）、写入 LN-R023-02 指引、本报告 §12 与 v0.2.4 版本/产物；release/captain 生成新版 `dist/SHA256SUMS`（至少覆盖 `GameLink.exe` `f182ae30…f3ca` 与 v0.2.4 源码归档）、`RETEST-HANDOFF-v0.2.4.md`、必要时兼容输入与校验；QA 未改动这些文件。

### 12.8 v0.2.4 本次变更文件（QA 仅改 `tests/`）

| 文件 | 变更 |
|---|---|
| `tests/QA-REPORT-v0.2.3.md` | **新增**：v0.2.3 QA 报告逐字节归档（修改前 `tests/QA-REPORT.md`，184,423 字节，SHA-256 `71B8995F6F34C94A654647CD6A82A93B0B95B8BED6C25612906F012C81316980`） |
| `tests/QA-REPORT.md` | 标题/阅读指引升 v0.2.4（§0–§11 保留历史原文）；追加 §12 v0.2.4 独立复验、LN-R023-01/LN-R023-02、同步屏障、实跑矩阵、边界、复现命令与发布输入 |
| `tests/qa_port_allocator_test.go` | **新增**（约 31 KB）：按测试作用域分配器 `qaTestPorts/qaPortAllocator/qaPortScope`；非临时范围 `qaNonEphemeralProbe`（20000–29999、随机起点顺序探测、真实 bind 验证）；`freeTCPPort/freeUDPPort/freeUDPPortNotIn/reserveUDPAddr` 包装；7 个 `TestPortAllocator*` 回归（真实 1028 端口、忙候选/wildcard 探测、恶劣内核/IP 复用、排除/清理、父子作用域、并发、relay 监听预留） |
| `tests/qa_harness_test.go` | 原 `freeTCPPort/freeUDPPort/freeUDPPortNotIn` 手写 bind-close 与 `reserveUDPAddr` 改为经 `qaTestPorts`（保留签名）；新增 `qaWaitTunnelsReady/qaTunnelStatusText/qaTunnelDiag`；`udpEchoVia` 8s/350ms/60ms 不变，新增 attempts 与可选失败诊断；raw HELLO `ClientVersion=2.0.4` |
| `tests/qa_persistence_test.go` | QA04 增加基线/房主离线/服务端重启（四端全部 5 隧道 online 且无 ListenErrors）/admin Stop→Start（admin+guest 的 TCP+UDP 两项 online 且无 ListenErrors）数据面同步屏障与四端诊断；`udpRoundTripVia` 结果改为 `err != nil \|\| !ok` 严格判定；未放宽 8s/350ms/60ms |
| `tests/qa_relay_test.go` | `TestQA05_MultiOwnerUDP` 为 guest/admin/player/host 增加全部 3 条 UDP 隧道 online+无 ListenErrors 屏障；admin 重启用/离线/重开、第二网络加入等回显点补齐同址同步与请求者诊断；未改回显超时与负向断言 |
| `tests/qa_repo_review_test.go` | QA10 `version_metadata_v024`（wails/info/backend/package/lock/server/client/CLI banner/Dockerfile/CI 0.2.4/2.0.4/0.2.4.0）；`allowedSpecialIPs += 0.2.4.0`（保留历史）；`ARG VERSION=0.2.4`；`qaScannerSelfFiles += QA-REPORT-v0.2.3.md`；协议 v2 断言未动 |
| `tests/qa_general_test.go`、`tests/qa_ln002_invite_sync_test.go`、`tests/doc.go` | 版本期望/注释/日志同步 `2.0.4`（CLI 文本/JSON 与 banner `v0.2.4`）；`doc.go` v0.2.4 测试地图、归档与分配器/LN-R023-02 说明 |

（QA 未改动 t2/t3/t4 及 docs 的产品/桌面/部署/文档变更：`client/client.go`、`cmd/gamelink-client/*`、`docs/client-v2-api.md`、`cmd/gamelink-server/*`、`deploy/Dockerfile`、`.github/workflows/ci.yml`、`server/deploy_test.go`、`desktop/*`、`dist/GameLink.exe` 等；QA 在忽略目录 `.tools/tmp/` 与 WSL `/root/qa-v024` 的脚本、日志、临时二进制、交叉测试文件、无 `.git` 副本均不进入版本库。）

---

*报告结束。§0–§8 与 `tests/QA-REPORT-v0.2.0.md` 为 t6（qa-v2）v0.2.0 基线产出；§9 为 t4（qa-fix-verify-021）v0.2.1 独立 QA 产出；§10 为 t4（qa-verify-022）v0.2.2 独立 QA 产出（全文归档于 `tests/QA-REPORT-v0.2.2.md`）；§11 为 t4（qa-verify-023）v0.2.3 独立 QA 产出（全文归档于 `tests/QA-REPORT-v0.2.3.md`）；§12 为 qa 的 t1（qa-port-allocator-fix）/ t5（qa-verify-024）v0.2.4 独立 QA 产出（全文归档于 `tests/QA-REPORT-v0.2.4.md`）。§13 为 qa 的 t8（lnr02401-test-sync）与 t9（qa-v025）v0.2.5 独立 QA 产出。*

---

## 13. v0.2.5 独立 QA 复验：官方扩展安全/发布物、VLAN 协议与房间、helper 自动范围、静态文案、LN-R024-01 回归与质量门（2026-12-27）

### 13.0 结论与范围

**PASS（Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围 + 离线/本地发布物一致性）**。

- **未发现需要阻断 v0.2.5 实现的产品缺陷**。本轮 QA 发现并修正的失败均属于 **QA 测试自身**：① `tests` 的 v0.2.5 版本断言与 QA09 白名单尚未同步（预期失败，已更新）；② QA 新增 QA12/QA13 最初使用 `8.8.8.x` 公网向量触发自身 QA09 文本扫描（已改用 RFC5737 文档地址，未扩大产品文件白名单）；③ 无 `.git` 副本诊断中 QA 把日志目录放在源码副本内触发 QA09 forbidden artifact（把日志移到副本外后重跑通过，非产品问题）。
- **可发布证据范围**：版本/部署元数据、官方清单生产公钥验签与篡改/错误密钥拒绝、候选 zip 重建与摘要一致、恶意 zip 结构拒绝、桌面扩展安装/更新回滚/卸载与扩展页测试、VLAN 独立真实 server+client 集成、helper 导出策略/IPC/防火墙/安装自动化测试、静态文案与日志/错误/诊断保持、LN-R024-01 定向压力、QA04 压力、全量乱序、根/桌面质量门、Windows 无 `.git` 源码副本、WSL2 Linux 真实 race、Linux amd64/arm64 交叉编译、exe/zip 产物一致性。**真实 Wintun 驱动加载、实际 SCM/UAC/防火墙生效、双机发现/广播、休眠恢复、真实桌面 exe 交互、GitHub Actions 实际运行/Release 下载均为 NOT RUN**（§13.7）。
- v0.2.5 QA 只修改 `tests/`；所有会改动工作树或产物目录的操作均在隔离副本/忽略目录（`.tools/tmp/t9-*`、`/root/qa-v025-t9-final`、`/root/qa-v025-t9-logs`）执行或由产物构建方完成。QA 未读取/打印生产私钥内容（仅 `os.Stat` 确认其位于被忽略的 `.tools/keys/ext-vlan-signing-key.b64`；仓库受跟踪文件无 `.b64`/私钥/zip/exe 入库）。

### 13.1 版本、部署与质量门

1. **`TestQA10_DeployStaticReview/version_metadata_v025` PASS**：`server defaultVersion=0.2.5`、`gamelink-server 0.2.5 (protocol v2)`（provider 测试）、`client.ClientVersion=2.0.5`、CLI 文本/JSON `2.0.5` 与 `gamelink/2`、desktop `wails.json productVersion=0.2.5`、`backend.go appVersion=0.2.5`、`info.json fixed 0.2.5.0` / `0804`+`0409` `FileVersion/ProductVersion=0.2.5`、`package.json`/`package-lock.json 0.2.5`、`deploy/Dockerfile ARG VERSION=0.2.5`、`.github/workflows/ci.yml --build-arg VERSION=0.2.5`。`allowedSpecialIPs` 仅新增 `0.2.5.0` 版本占位并保留 0.1.x–0.2.4.0 历史；协议常量 `ProtocolVersion=2 / ALPN gamelink/2 / DatagramVersion=2 / ConfigVersion=StateVersion=2`、`GLFILE2`、`GLDPAPI2` 严格断言未放宽；`TestQA09_SecretStoreMagicSync`、`OldVersionIncompatible` PASS。
2. **根质量门**：`pwsh -NoProfile -File scripts/check.ps1` 最终树 **exit 0**（gofmt / go vet / `go test ./...` / go build 全部 ok；测试包 96.815s，墙钟 105.39s）。`TestQA09_RepositoryHygieneAndSecretScan` 最终 PASS：`candidates=368 textScanned=352 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=260`。
3. **桌面质量门**：`desktop/scripts/check.ps1` exit 0：`tsc --noEmit`、vitest **8 文件 / 72 用例全 PASS**（含 `extensions.test.tsx` 5 个扩展页/VLAN UI 用例，app 19 用例）、vite production build；随后**无缓存** `go test ./... -count=1 -v`（desktop 模块）：desktop + shell 共 **28 顶层 PASS / 0 FAIL**（`TestExtensionRefreshManifestVerifiesOfficialSignature`、`TestExtensionInstallRejectsBadPackages`、`TestExtensionInstallEnableDisableLifecycle`、`TestExtensionUpdateSuccessAndRollback`、`TestOrchestratorHelperReconnectAndShutdownCleanup`、`TestUninstallFailureReportsIncompleteAndKeepsFiles` 及桌面集成/托盘/偏好回归全 PASS）。真实 exe/WebView2 未启动（NOT RUN）。
4. **产物 exe**：`dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 字节相同（SHA-256 `e95738133452faa6f80c3bc635166672df286fa6de1a54902784813458f36da3`，大小 **16,531,968** 字节，mtime 均 `2026-12-27 01:43:30 +08:00`）；PE 为 MZ/PE（offset 128），`FileVersionInfo` 原始 `FileVersion/ProductVersion=0.2.5`（Major0 Minor2 Build5 Private0 → 固定 0.2.5.0），`ProductName=Game Link（鸽链）`、`FileDescription=Game Link（鸽链）桌面客户端`、`OriginalFilename=GameLink.exe`、`CompanyName=Game Link`，与 `desktop/README.md` §1 完全一致；exe 字节扫描含 `旧版 GLI1 邀请码不兼容 v0.2.5`、`extension-update-badge`、`server-upgrade-notice`、`ext-log-list`，不含 `v0.2.4`/`v0.2.3`/`GLI2-demo`/`gamelink.desktop.mock.v2`/`DESKTOP-7K3Q9M2`。**未启动 exe、未绕过 SmartScreen；exe 未签名。**
5. **Linux 交叉（仅编译/静态，Windows Go）**：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 下 `go build ./...` exit 0、`go vet ./...` exit 0、15 个包 `go test -c` 全部 exit 0（其中 14 个生成 ELF 二进制，tests.test 16,924,185 B、client.test 16,087,839 B、server.test 15,087,939 B、helper.test 6,922,337 B 等；`cmd/gamelink-vlan-helper` 为 `[no test files]` 不产二进制）；`GOARCH=arm64 go build ./...` exit 0。交叉编译只证明可构建，Linux 运行证据见 WSL2 实跑，不等同于外部实机。

### 13.2 官方扩展安全、发布物与本地签名/摘要一致性

1. **独立 QA11 扩展安全测试（新增 `tests/qa_v025_extension_test.go`）**：
   - `TestQA11_OfficialManifestProductionSignatureAndTamperRejection`：`OfficialPublicKey()` 解析 `5badfdb4…31ddaa` 32 字节 Ed25519 公钥；仓库 `extensions/manifest.json` 经 `VerifyOfficial` 验签成功；`ed25519.Verify(pub, SigningInput(canonical payload), signature)` 为真且 payload 规范；信封严格四字段；`virtual-lan 1.0.0` 的 `release_tag=ext-vlan-v1.0.0`、`asset_name=gamelink-ext-virtual-lan-1.0.0.zip`、`download_url=https://github.com/PaperOfDove/GameLink/releases/download/ext-vlan-v1.0.0/gamelink-ext-virtual-lan-1.0.0.zip`、`min_client/server=0.2.5`、仅 `windows`；`extensions/virtual-lan/extension.json` 与签名条目逐字段 `MatchesExtension` 匹配；三份 schema 均为合法 JSON Schema 对象。
   - 篡改拒绝：修改已签 payload 的版本号文本 → 拒绝；同长度翻转 signature 一字节 → `ErrInvalidSignature`；追加未签名 `install` 信封字段 → 严格解码拒绝；**合成**（固定 `0x5a` 种子，不使用真实私钥）公钥验证生产签名 → `ErrInvalidSignature`；用合成私钥重签同样 payload 在其合成公钥下可验签、但被生产公钥 `VerifyOfficial` 以 `ErrInvalidSignature` 拒绝；全部拒绝路径后原清单仍验签成功（纯函数无副作用）。
   - `TestQA11_ExtensionPackageIntegrityAndTamperRejection`：本地候选 `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip` 大小 **1,998,714**、SHA-256 `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3` 与签名清单一致；`VerifyVLANPackage` 通过且 `PackageMetadata` 匹配；同长度翻转中间字节 → `ErrPackageHashMismatch`；截断 → `ErrPackageSizeMismatch`；错误清单 size/hash → 对应错误；**合成恶意 zip**（先把自身 size/SHA-256 写入合成条目，确保不是被摘要检查提前拒绝）缺必选 helper、`../evil.exe` 路径穿越、额外 `notes.txt`、重复 `LICENSE`、`README.txt` 符号链接、`extension.json` 版本与清单不一致六类全部拒绝且不返回元数据；结构/元数据完整、摘要自洽的合成包通过纯校验（不执行/不落盘）。
   - `TestQA11_ExtensionReleasePipelineStaticAudit`：`.github/workflows/extension-release.yml` 触发段仅 `workflow_dispatch`（无 pull_request/push/workflow_call/repository_dispatch）；build job `contents: read`、release job 仅一处 `contents: write`；`EXT_VLAN_SIGNING_KEY: ${{ secrets.EXT_VLAN_SIGNING_KEY }}` 只作签名步骤 env 并由 `IsNullOrWhiteSpace` 检查，无打印/summary/artifact/命令行参数/`-key-file`；签名工具由 `cmd/gamelink-extsign` 构建并以参数数组调用；签名后用内嵌公钥 `verify -in extensions/manifest.json -asset ...` 验签再 `gh release create/upload --clobber`；`dry_run` 不发布不推提交。`scripts/extension-release-local.ps1` 静态核对只写副本 `manifest.signed.json`、不 `gh release`/`git push`、不输出私钥内容。
2. **候选包本地重建一致性**：QA 独立运行 `extensions/virtual-lan/scripts/build-package.ps1 -Version 1.0.0 -OutFile .tools/tmp/t9-ext-rebuild/out.zip` **exit 0**：脚本自跑 `go vet`/扩展 Go 测试通过、helper 构建 4,019,712 字节、`wintun.dll` Authenticode **Valid (WireGuard LLC)**、确定性打包 6 文件（LICENSE、README.txt、THIRD_PARTY_NOTICES.txt、extension.json、gamelink-vlan-helper.exe、wintun.dll）→ 重建 `size=1998714 sha256=cdb3cd3d…ff2b3` 与 `dist/extensions/` 候选及签名清单完全一致。设置 `GAMELINK_TEST_EXT_ZIP=<重建 zip>` 运行 provider `TestOfficialManifestFile` PASS（`ok pkg/extmanifest 0.089s`），即生产公钥验签+zip size/SHA-256/结构/元数据一致性通过；重建临时 zip 随后已清理，不进入仓库。
3. **provider 桌面扩展自动化证据（实际运行）**：`desktop/ext_manager_test.go` 覆盖官方 URL 固定/篡改清单与错误密钥拒绝/非官方重定向拒绝/HTTP 失败清可安装状态；7 类坏包装（SHA-256 不符、大小不符、错误密钥、路径穿越条目、缺失必需文件、下载 HTTP 错误、篡改清单）拒绝且不落版本目录/无 staging/不触发 UAC/helper；安装/启用/停用/卸载状态；成功更新替换并清理旧版、UAC 取消失败保留旧版并回滚新目录/恢复旧服务、已启用拒绝更新；helper 断开/重连/Shutdown 清理与日志原样；卸载部分失败保留文件报告未完成。前端 `extensions.test.tsx` 5 用例覆盖扩展安装/启用/停用/卸载确认与日志、房间创建校验/编辑/删除/自动静态加入/变更静态 IP/离开、角色权限与旧服务端“需要升级服务端”提示；`app.test.tsx` 等 72 用例全 PASS。
4. **实际 GitHub Actions / Release**：**NOT RUN**。QA 仅静态审计 workflow、离线验证生产公钥签名/候选包/重建 zip/合成密钥与恶意包；没有触发 workflow、创建 Release、上传资产或从 `raw.githubusercontent.com`/GitHub 下载真实扩展包；`scripts/extension-release-local.ps1` 未由 QA 用真实生产私钥端到端执行（私钥不读取/不打印）。

### 13.3 VLAN 服务端/客户端独立 QA 与 helper 自动范围

1. **新增独立 `tests/qa_v025_vlan_test.go`（仅公开 API/真实进程内 server，不复用实现包内部测试）**：
   - `TestQA12_VLANCapabilitiesRoomsPermissionsAndLeases`：HELLO/`QueryCapabilities` 默认 VLAN 能力/`source=query`/默认限额；访客 `CanManageRooms=false/CanJoin=false/Active=false` 与 `Permissions` 一致；房主创建 R1、管理员创建 R2，四端看到全量房间；玩家/访客创建/更新/删除均 `FORBIDDEN` 且状态不变；本地 `Validate` 与服务端房间字段/子网/池/静态范围/名称/冲突校验（主机位、公网 RFC5737 子网、/30、静态半截、静态与池重叠、池含网络地址、非法名、重名 `VLAN_ROOM_NAME_CONFLICT`、重叠子网 `VLAN_SUBNET_CONFLICT`）；自动租约固定池最低空闲 `.10` 房主、`.11` 玩家且重复加入幂等（同 IP/`assigned_at`）；访客加入/租约请求 `FORBIDDEN`；静态 `.100` 管理员成功、房主请求 `.100` `VLAN_IP_CONFLICT`、静态范围外/保留地址 `.50/.99/.111/.0/.255` `VLAN_IP_NOT_ALLOWED`、玩家静态迁移到 `.103` 成功、管理员再请求 `.103` 冲突；成员看到三租约更新；玩家已持 R1 时加入 R2 `VLAN_ALREADY_JOINED`，离开 R1 后加入 R2 得 `.10`；管理员离开 R1 重自动加入得最低空闲 `.11`；房主在第二网络建房后加入被全局单房间拒绝、R1 租约不变。
   - `TestQA12_VLANDataPlaneFanoutIsolationAndFiltering`：R1（10.42.0.0/24 host .10/admin .11/player .12）与 R2（10.43.0.0/24 other .10）真实回调交付；单播 host→admin `.11` 元数据/字节一致，同房间玩家/发送者/R2/访客均不收到；1400 B 大包两片重组完整；子网广播 `10.42.0.255` 仅 R1 其他两人收到，发送者/R2/访客不收到；受限广播 `255.255.255.255` 仅 R1 其他两人；组播 mDNS `224.0.0.251` 与 SSDP `239.255.255.250` 仅 R1 其他两人、不回发送者、不跨房间/无租约访客；无出口网关：`203.0.113.10`、`10.42.0.0`、`10.42.0.254`、`240.0.0.1`、`169.254.1.1` 由服务端丢弃且后续合法单播哨兵确定未交付；客户端伪造源地址与坏校验和 `INVALID_ARGUMENT`、`SendRejected` 增加且对端未收到；访客发送 `FORBIDDEN`；R2 成员 `PacketsReceived=0`。
   - `TestQA12_VLANPersistenceCleanupAndReconnect`：服务端优雅重启后四客户端新 revision 自动重连、VLAN 状态 resync、玩家 `.10`/管理员 `.100` 租约保持且 helper 数据面单播在重启后恢复；管理员→玩家→管理员角色变更租约保持 Active；玩家真实 `Manager.Close` 后同数据目录重开 `StartNetwork` 离线租约保留并恢复 Active/转发；降级访客租约删除并广播、Active=false、`SendVLANPacket` `FORBIDDEN`、管理员租约不受影响；重新提升玩家后可重新加入得 `.10`；新玩家加入得 `.11`，房主 `KickMember` 后终态 KICKED、租约删除、房间保留、其余两租约不变；仅 `DeleteHostNetwork` 后 admin/player/guest 终态 `NETWORK_DELETED`、host 状态/VLAN 状态消失、state 文件不含已删除网络/房间 ID。
2. **新增独立 `tests/qa_v025_helper_test.go`（Windows helper 可自动验证部分）**：`PrefixMask`（16/24/25/29/0/32 与非法）；`IPv4ConfigureCommands("GameLink VLAN", lease)` 4 条命令：PowerShell 禁用并复核 `ms_tcpip6`，`netsh interface ipv4 set address name=... source=static address=10.42.0.10 mask=255.255.255.0 gateway=none`，MTU `mtu=1400 store=active`、metric `metric=4270 store=active`；所有命令无 `dhcp`/`set dns`/`defaultgateway`/`gateway=0.0.0.0`/`route add`/`new-netroute`；`IPv4ClearCommands` 只 `delete address`（空 IP 无命令、不切回 DHCP）；公网/网络地址/广播地址/非法 MTU/不一致子网配置被拒；`ManagedFirewallRules(false)` 2 条 TCP/UDP Any、`true` 增加 mDNS UDP 5353 与 SSDP UDP 1900，全部 `GameLink-VLAN-*`；`ValidateSIDSyntax` 接受个人 SID `S-1-5-21-…-1001`，拒绝空/宽泛内置主体（Everyone、Authenticated Users、SYSTEM、Administrators、Users、Guests、INTERACTIVE 等）与畸形/越界 SID；`protocol.Encode/Decode/Read/WriteIPCFrame` 与 `ParseIPCRequest/Response/DecodeStatus` 往返，坏版本/保留位/长度不符/未知类型/截断/非 JSON/无效 DATA IPv4 全部 `ErrInvalidIPCFrame`，错误响应 `IPCError` 可提取。**真实系统调用不在本文件执行**：命令只核对生成参数，不运行 netsh/PowerShell/PowerShell 防火墙/Wintun。
3. **provider 自动化补充实跑**：根全量 `go test ./... -count=1` 全部包 ok；压力：`pkg/extmanifest` + `cmd/gamelink-extsign` `-count=20` PASS（0.229s/0.911s）；`extensions/virtual-lan/helper` + `cmd/vlan-pack` `-count=5` PASS（5.918s/0.955s，Windows 上包含真实命名管道传输/超时/取消与 fake 执行器安装/回滚/防火墙/IPC 状态机测试）；`client -run VLAN -count=5` PASS 53.567s；`server -run VLAN -count=5` PASS 78.845s。客户端旧服务端支持：provider `TestVLANOldServerUnsupportedExplicitAndNonFatal` 覆盖旧服务端 `VLAN_UNSUPPORTED`/`UNSUPPORTED_MESSAGE` 非终态、保留 HELLO 能力、`Source=hello`、不发送 VLAN 请求；桌面扩展页 `服务器不支持时提示需要升级服务端` 用例通过（真实旧服务端双机 NOT RUN）。
4. **helper 人工清单/脚本核对**：`extensions/virtual-lan/docs/MANUAL_VERIFICATION.md`（23,211 B）含 M1 扩展包与验签安装、M2 命名管道 ACL/握手、M3 Wintun 适配器/IPv4/无出口、M4 防火墙/网络位置/规则清理、M5 双机单播/广播/组播（mDNS/SSDP）、M6 休眠/唤醒与网络变化、M7 崩溃/断开清理与重连、M8 更新/回滚/卸载；`extensions/virtual-lan/scripts/manual-verify.ps1`（10,949 B）PowerShell AST 解析 **0 错误**，只读 `Get-Service/Get-NetAdapter/Get-NetIPAddress/Get-NetRoute/Get-NetConnectionProfile/Get-NetFirewall*` 收集证据（仅可选报告输出时创建父目录，不安装/启停服务或修改策略）。清单 M1–M8 **未在真实环境执行（NOT RUN）**。

### 13.4 静态文案精简核对（与 git HEAD 基线逐行对比）

- 既有 UI 源文件变更范围：`CloseBehaviorDialog/DemoBanner/Sidebar/CreateNetworkModal/ImportInviteModal/InvitesPanel/MembersPanel/NetworkCard/TunnelFormModal/TunnelsPanel/FingerprintConfirmModal/ServerFormModal/AboutPage/LogsPage/NetworksPage/SettingsPage` 共 16 个文案文件，另 `App.tsx +2/-0` 为 t7 扩展入口接线；`LogsPage` 仅页头/空状态/复制成功 toast，不触碰日志行/日志原文/复制格式/清空确认；`api/mock|wails`、`api/types`、`lib`、`hooks`、通用组件未纳入文案精简 diff。
- 严格 token 扫描（`toast('error'`/`setError`/`errorMessage`/`statusMessage`/`listenErrors`/`relayErrors`/`diagnostics`/`console.`/`ErrorCode`/`variant="error"` 等）**无任何删改**；唯一命中 `TunnelFormModal.tsx` 的 `error={errors.name ?? null}` 属性本身未变（仅同 line hint 文案缩短）。全部 toast diff 仅 `success`/`info`（创建网络、导入成功、邀请复制、撤销/锁定/改角色/更新隧道/复制日志/刷新网络/关闭偏好/重置演示数据），错误 toast 原样；`test/app.test.tsx` 仅同步 7 处非错误 toast 期望。
- 确认/不可逆语义保留：删除网络/撤销邀请/删除隧道/移出成员/更改角色确认弹窗结构与确认/取消/危险态 props 未删改，精简后仍明确“永久删除/立即断开/全部清除/不可撤销/永久拉黑设备指纹/作废邀请码/删除其隧道/端口与配额释放/已有连接中断/玩家隧道按配额重算”等后果；TOFU/指纹/密钥不回显/隐私/角色限制说明仍在。`tsc --noEmit`、vitest 8 文件 72 用例、vite production build 全 PASS。
- 后端日志/错误：本报告不把 UI 成功/信息 toast 精简等同于日志/错误改动；Go 侧 `error` 文案、客户端 `ErrorText`、诊断字段由 provider 单测与 QA 回归覆盖，t6/t7 报告未改既有错误码/错误文本（v0.2.5 只新增 VLAN/扩展错误码与文案）。

### 13.5 LN-R024-01、VLAN/扩展与全量实跑矩阵

环境：Windows 11，Go 1.27.5 windows/amd64，`CGO_ENABLED=0`；WSL2 Linux（Ubuntu base，Linux 6.18.40.1-microsoft-standard-WSL2 x86_64，20 vCPU，Go 1.27.5 linux/amd64，gcc/race 可用）。WSL 副本 `/root/qa-v025-t9-final` 为当前最终工作树（无 `.git`/`.tools`/`dist`/`node_modules`，12 MB），所有 WSL 命令在该副本单进程顺序执行，日志写 `/root/qa-v025-t9-logs`（副本外）。

| 实跑项 | 结果 |
|---|---|
| 集成树 QA06 定向压力 `TestQA06_AdminAndHostLockRulesClient -count=200 -v`（Windows，含 t8 修复） | **200 PASS / 0 FAIL**，`ok tests 73.002s` |
| 集成树 QA04 `TestQA04_ClientHostOfflineRestartAndDelete -count=300` / `-count=500`（Windows） | **PASS**：`ok 141.221s` / `ok 242.941s`，0 FAIL |
| 新增 QA11/12/13 `-run '^TestQA1[123]_' -count=10 -shuffle=on`（Windows） | **70 PASS / 0 FAIL**：QA11 30、QA12 30、QA13 10；`ok tests 34.629s` |
| 扩展/VLAN provider 压力（Windows） | extmanifest+extsign `-count=20` PASS；helper+vlan-pack `-count=5` PASS；client VLAN `-count=5` PASS（53.567s）；server VLAN `-count=5` PASS（78.845s） |
| Windows 全量 `tests -count=2 -shuffle=on` 最终树两轮 | 轮1 seed `1798308931500987400` **102 顶层 PASS / 0 FAIL / 0 SKIP**，`ok 209.801s`；轮2 seed `1798309154732865600` **102 PASS / 0 FAIL / 0 SKIP**，`ok 209.487s`（51 顶层×2，含 QA09/10/11/12/13、LN-002、所有旧回归） |
| Windows 无 `.git` 源码副本（`.tools/tmp/t9-nogit`，368 文件，无 `.git/.tools/.dist/node_modules`）完整 `go test ./tests -count=1 -v` | **exit 0**：`ok 43.021s`，**50 顶层 PASS / 0 FAIL / 1 设计 SKIP**（`TestQA09_SourceCopyWithoutGit` 因副本无 `.tools` Windows 工具链跳过；QA09 卫生扫描 candidates=368 PASS；QA11 合成恶意包/清单检查 PASS，仅真实 `dist` 候选 zip 在本副本不存在而按设计 log 跳过，候选 zip 已在工作区验证） |
| WSL2 最终副本 `go test ./tests -count=2 -shuffle=on -v` | **PASS**：100 PASS / 0 FAIL / 2 设计 SKIP（`SourceCopyWithoutGit` 非 Windows），seed `1798309435418881716`，`ok 69.328s` |
| WSL2 `go test -race ./tests -run '^TestQA1[123]_' -count=3 -v` | **21 PASS / 0 FAIL / 0 DATA RACE / 0 panic**：7 用例×3，`ok 12.392s` |
| WSL2 `go test -race ./pkg/extmanifest ./cmd/gamelink-extsign -count=3` | **PASS**：extmanifest `ok 1.559s`、extsign `ok 1.247s`，0 race |
| WSL2 `go test -race ./extensions/virtual-lan/... -count=2` | **PASS**：vlan-pack `ok 1.175s`、helper `ok 2.716s`，0 race |
| WSL2 `go test -race ./client -run VLAN -count=2` / `./server -run VLAN -count=2` | **PASS**：client `ok 25.137s`、server `ok 36.932s`，0 race |
| WSL2 `-race ./tests -run '^TestQA06_AdminAndHostLockRulesClient$|^TestQA04_ClientHostOfflineRestartAndDelete$' -count=10 -v` | **20 PASS / 0 FAIL / 0 DATA RACE**（各 10），`ok 11.022s` |
| WSL2 `go test -race ./tests -count=1 -v` | **PASS**：50 顶层 PASS / 0 FAIL / 1 设计 SKIP / **0 DATA RACE / 0 panic**，`ok 55.569s` |
| WSL2 日志全量 grep `WARNING: DATA RACE` / `^panic:` | **0 命中**（全部 WSL 日志） |
| 根 `scripts/check.ps1`（最终树） | **exit 0**：gofmt ok、vet ok、go test ./... ok（tests 96.815s）、go build ok；墙钟 105.39s |
| 桌面 `desktop/scripts/check.ps1` + 无缓存 Go `go test ./... -count=1 -v` | **exit 0 / 0 FAIL**：tsc、vitest 8/72、vite build、Go 28 顶层 PASS（uncached 2.995s + shell 0.085s） |
| Linux amd64/arm64 交叉（仅编译） | amd64 build/vet exit0、15 包 test -c exit0（14 ELF，含 tests 16,924,185 B）；arm64 build exit0 |
| exe 产物与 zip 重建 | exe 两处 SHA 相同 `e9573813…f36da3`、16,531,968 B、PE 0.2.5/0.2.5.0；重建 zip `size=1998714 sha256=cdb3cd3d…ff2b3` 与 dist/清单/官方验签一致 |

### 13.6 QA09/QA10/版本与新增测试改动清单

- `tests/qa_repo_review_test.go`：`allowedJSON` 精确放行 5 个只读官方扩展 JSON（`extensions/manifest.json`、`extensions/schema/manifest.schema.json`、`extensions/schema/payload.schema.json`、`extensions/schema/package-metadata.schema.json`、`extensions/virtual-lan/extension.json`）；`allowedSpecialIPs += "0.2.5.0"`（保留历史版本占位）；文本扫描把 `addr.IsMulticast()`（224/4 组播协议常量/示例）与 `qaIsDocRange` 扩展的 IANA 特殊非公网单播范围（100.64/10、169.254/16、240/4 含 255.255.255.255/子网掩码、0/8；保留既有 RFC5737/198.18/192.88.99）视为非主机地址；**未把任何普通公网单播加入全局放行**，改为对 10 个确需测试向量/人工命令示例的文件精确映射 29 次命中（pkg/protocol/vlan_test.go 的 RFC1918 边界 11.0.0.0/172.15.0.0/172.32.0.0/192.169.0.0；server/vlan_test.go、client/vlan_unit_test.go、client/vlan_integration_test.go、client/vlan_data_integration_test.go、cmd/gamelink-client/main_test.go、server/vlan_datapath_test.go、extensions/virtual-lan/helper/netconfig_test.go、dataplane_test.go、docs/MANUAL_VERIFICATION.md 的 8.8.8.x 精确字面量）；`/home/`、`/Users/` 路径正则加标识符边界，消除 `extensions/virtual-lan/README.md` 中“Authenticated Users/Administrators/Users/Guests”英文列表误报（真实绝对路径仍严格命中）；`qaScannerSelfFiles += tests/QA-REPORT-v0.2.4.md`。QA 新增测试全部改用 RFC5737 文档地址（`203.0.113.0/24`/`198.51.100.0/24`），未为自身新增白名单条目。
- `tests/qa_repo_review_test.go`：QA10 `version_metadata_v024` → `version_metadata_v025`，Dockerfile `ARG VERSION=0.2.5`、desktop `0.2.5`/`0.2.5.0`、client `2.0.5`、server `0.2.5`、CLI help banner `v0.2.5`；协议/ALPN/Datagram v2/GLFILE2/DPAPI 断言不动。
- 版本同步：`tests/qa_general_test.go`（ClientVersion 2.0.5）、`tests/qa_harness_test.go`（raw HELLO ClientVersion 2.0.5）、`tests/qa_ln002_invite_sync_test.go`（CLI 文本/JSON/日志 2.0.5）、`tests/doc.go`（v0.2.5 测试地图、归档/QA11/12/13 说明）。
- 新增独立回归：`tests/qa_v025_extension_test.go`（QA11 3 顶层）、`tests/qa_v025_vlan_test.go`（QA12 3 顶层）、`tests/qa_v025_helper_test.go`（QA13 1 顶层）；均只经公开 API/公开常量，不引入内部符号；QA11/12/13 已在 Windows 10 轮 shuffle 与 WSL `-race` 3 轮通过。
- t8 的 LN-R024-01 修复仍在同一工作树（`tests/qa_locks_quota_test.go`、`qa_profile_tray_test.go`、`qa_permissions_test.go`、`qa_fingerprint_test.go`、`qa_relay_test.go`、`qa_harness_test.go`）：新增 `qaWaitTunnelAdminLock/qaWaitTunnelHostLock/qaWaitTunnelUnlockedDisabled/qaWaitSnapshotView/qaDialTCPReady` 等；本轮集成 v0.2.5 再次 QA06 200/200、QA04 300+500、全量/race 全 PASS。
- 报告归档：`tests/QA-REPORT-v0.2.4.md` 为修改前 `tests/QA-REPORT.md` 逐字节副本（222,607 字节，SHA-256 `A356927408B27F28825E90B7B880773B708A6E13C7C1AE686B5B003C879821B1`）；当前报告仅更新标题/阅读指引并追加 §13，§0–§12 正文未改。
- 日志/证据：Windows `.tools/tmp/t9-logs/`（root-check-final、qa06_200_v025、qa04_300/500_v025、full_v025_r1/r2、nogit_win_full、客户端/服务端 VLAN 压力、official_manifest_with_zip、ext-rebuild 等）；WSL `/root/qa-v025-t9-logs/`（summary.txt + 8 个日志）；交叉 `.tools/tmp/t9-cross/amd64` 与 `cross-*.log`；隔离副本 `.tools/tmp/t9-nogit` 与 WSL `/root/qa-v025-t9-final`；均不进入版本库。

### 13.7 未实跑边界（NOT RUN，不得写成已通过）

1. **真实 Windows 内核/系统行为**：Wintun 0.14.1 驱动签名/加载、`GameLink VLAN` 适配器创建/MTU/IPv4 配置实际生效、`GameLinkVlanHelper` 作为 LocalSystem 服务的真实 SCM 安装/启动/停止/卸载、UAC 弹窗/拒绝/取消、防火墙 `New-NetFirewallRule` 实际生效/Profile 切换/规则清理、真实命名管道服务端 ACL 在服务上下文中的运行（仅 Windows provider 单测的真实命名管道传输在测试进程内跑过）、休眠/唤醒恢复与网络变化、桌面崩溃自动清理/重连服务真实场景——**全部 NOT RUN**，仅以 provider fake/策略测试、静态命令与人工清单覆盖。
2. **真实双机**：两台 Windows 经中继的 IPv4 单播/子网广播/受限广播/mDNS(5353)/SSDP(1900) 发现、实际游戏 LAN 发现、真实网络隔离与慢目标——**NOT RUN**（本机仅真实 server+client 进程内多实例覆盖协议/数据面）。
3. **真实桌面 exe/WebView2/UI**：未启动 `dist/GameLink.exe`，未做真实窗口目视检查、托盘/关闭行为人工交互、扩展页加载/滚动/UAC 对话框/SmartScreen；exe 未签名，真实 WebView2 GPU/渲染与 Windows 版本差异未测。前端 jsdom+Mock 72 用例不等同真实 UI。
4. **真实 GitHub Actions / Release / 在线下载**：workflow 实际触发、`EXT_VLAN_SIGNING_KEY` Secret 在 GitHub runner 注入、自动签名/验签/创建或更新独立 Release、上传 zip/清单副本、提交签名清单到 main、真实 `raw.githubusercontent.com` 固定 URL 下载与 GitHub Release 资产下载/重定向——**NOT RUN**（由 captain 发布阶段执行）；本机仅静态审计+离线公钥验签+本地重建 zip 一致性；`scripts/extension-release-local.ps1` 未用真实生产私钥端到端执行；QA 未读取/打印私钥内容。
5. **外部 Linux/高配云主机/公网/WAN/NAT**：WSL2 是同一开发机上的虚拟化 Linux（真实内核+真实 race detector），不能替代外部独立 Linux/云主机多轮完整 `-race`、长稳/公网/NAT/弱网复测；**Windows 原生 `-race` 未执行**（Windows 工具链默认 `CGO_ENABLED=0`，未用 mingw 强跑；真实 race 证据仅 WSL2 Linux）。
6. **Docker/systemd 实机**：本机无 `docker` CLI，QA10 记录 `DOCKER-UNAVAILABLE`；未构建/运行镜像、未验证容器健康检查、systemd 服务实机运行、部署升级路径。Linux 交叉仅证明可构建（14 ELF、arm64 build），不证明运行。
7. **文档/发布阶段边界（截至 QA t9 实跑时）**：`desktop/README.md` 已更新为 v0.2.5 且与 exe/zip 一致；根 `README.md`、`docs/release*.md`、`docs/final-acceptance*.md`、`dist/SHA256SUMS`/v0.2.5 源码归档/复测任务书由 docs-v025（t10）/release（t11）后续处理，QA 未改 docs/dist/desktop/deploy；QA 报告不把尚未更新的根发布说明宣称为已完成。
8. **真实生产私钥保密性外部审计**：QA 仅验证仓库受跟踪文件不含 `.b64`/私钥/zip/exe、`.tools/` 被 `.gitignore` 忽略、私钥文件只存在 `.tools/keys/` 且被忽略；GitHub Secret 的仓库级权限/分支保护/环境审批、runner 日志脱敏与外部泄露扫描需发布阶段在 GitHub 侧确认（NOT RUN）。
9. **无 `.git` 副本边界**：Windows 无 `.git` 副本缺 `.tools` 与 `dist`，`TestQA09_SourceCopyWithoutGit` 按设计 SKIP、QA11 真实候选 zip 部分按设计跳过（候选 zip 已在工作区独立验证并通过）；WSL 无 `.git` 副本不含 `dist`，QA11 候选 zip 真实部分同样 log 跳过，其余清单/合成恶意包/签名测试均执行通过。

### 13.8 对 captain / docs-v025 / release-v0.2.5 的输入

1. **可发布证据（本机范围）**：v0.2.5 版本/部署、`scripts/check.ps1` 与 `desktop/scripts/check.ps1`、无缓存桌面 Go 28 PASS、根全量最终两轮 shuffle 102 PASS×2、无 `.git` Windows 副本 50 PASS/1 设计 SKIP、WSL2 全量 shuffle 100 PASS/2 设计 SKIP + 全量 race 50 PASS/1 设计 SKIP + 新 QA race 21 PASS + provider VLAN/ext race 全 PASS（0 DATA RACE）、QA06 200/200、QA04 300/500、新 QA 70/70、provider 压力全 PASS、Linux amd64/arm64 交叉、exe/zip/清单/hash/PE 一致，**未发现本轮实现范围内的阻断缺陷**。
2. **必须在发布任务书/发布说明保留的边界**：§13.7 全部 NOT RUN，尤其真实 Wintun/双机/发现/防火墙/UAC/休眠、真实 exe/WebView2、GitHub Actions/Release 在线下载、外部 Linux/云主机/公网、Windows 原生 race、Docker/systemd；不得把本地 httptest/fake 执行器/合成密钥/进程内多实例当成真实驱动、UAC 或 GitHub Release 已通过。
3. **发布前最后步骤**：由 docs-v025 更新根 README/docs release/复测任务书并保持 archive `QA-REPORT-v0.2.4.md` 逐字节不变；由 captain/release 执行 t10/t11、生成 v0.2.5 源码归档与 `dist/SHA256SUMS`、真实 GitHub Actions 签名发布/Release 上传后在 GitHub 侧核验 `extensions/manifest.json` 签名与 Release 资产 size/SHA-256；发布冻结后如需补 QA 证据仅以 append-only evidence_note 追加，不改本报告历史结论。

---

*报告结束（v0.2.5 §13）。§0–§12 为历史原文归档口径；v0.2.5 §13 与新增 `qa_v025_extension_test.go`/`qa_v025_vlan_test.go`/`qa_v025_helper_test.go`、QA09/QA10/版本同步和 `tests/QA-REPORT-v0.2.4.md` 归档为 qa 的 t9（qa-v025）产出；LN-R024-01 测试同步为 qa 的 t8（lnr02401-test-sync）产出。*

---

## 14. v0.2.6 独立 QA 复验：LN-R025-01/02/03 修复、CI 桌面路径模拟、版本同步与全量回归（2026-12-27）

### 14.0 结论与范围

**PASS（Windows 本机可执行范围 + WSL2 Linux 真实 `-race` 范围）**。v0.2.6 是稳定性与测试可靠性补丁版本：协议仍 `gamelink/2`，依赖/API/DTO/扩展清单未变；本报告确认版本元数据、LN-R025-01/02/03 修复、CI 桌面集成路径修复、测试夹具恢复生产默认、全量/压力/乱序与 WSL2 真实 `-race` 均按本机实跑范围通过，未发现本轮实现范围内新的阻断缺陷。真实外部 Linux/高配云主机/公网、Docker/systemd、Windows 真实 Wintun/UAC/防火墙/双机/真实 exe UI、GitHub Actions/Release 在线行为仍为 **NOT RUN**（§14.9）；captain 交接的既有非阻断问题 ImportInvite 同一有效邀请码重启恢复分支超时记入 §14.8（不在 v0.2.6 修复范围，QA 未改实现）。

- **复验角色/时间**：独立测试工程师 `qa`，`t6 / qa-v026`（attempt `7133ec83-4c48-4c5d-84bc-ea7295839dda`，2026-12-27 20:19 起 Asia/Shanghai）；同一 QA 的 t4（`qa-fixtures-v026`，attempt `c2195ff2-64fd-44ed-80e2-a8495a9434b6`）先行完成夹具修正与 QA14 失败帧回归，本报告将其产出与证据并入。
- **范围**：仅修改 `tests/`（测试断言/夹具/报告/归档）；未修改产品、共享包、服务端、客户端、CLI、桌面端、部署、脚本、文档或发布产物。未弱化任何错误码/协议/安全断言或放宽超时；`tests` 夹具仅恢复生产默认并加专项回归。
- **本机环境**：Windows 11 家庭中文版 10.0.22631，Go 1.27.5 windows/amd64（工作区 `.tools/go`，`CGO_ENABLED=0`，Windows 原生未跑 `-race`）；WSL2 Ubuntu 24.04.5 LTS，Linux 6.18.40.1-microsoft-standard-WSL2 x86_64，20 vCPU，Go 1.27.5 linux/amd64，gcc 13.3.0，真实 `-race`/`CGO_ENABLED=1`。WSL 运行在无 `.git` 快照 `/root/qa-v026-t6-snap`（由当前最终测试/产品树解包，含 `dist` 用于 QA11 候选 zip 真实检查、含 `desktop/build/windows/info.json` 元数据用于 QA10 版本断言；不含 `.git`/`.tools`/`.agent-teams`/`node_modules`/`bin` 与桌面 exe），单进程顺序执行避免多进程共享回环段串扰。

### 14.1 版本、部署、产物与质量门

| 项目 | 实测/核对结果 |
|---|---|
| 协议/配置/状态/密钥存储 | `protocol.ProtocolVersion=2`、`ALPN=gamelink/2`、`DatagramVersion=2`；`ConfigVersion=2`、`StateVersion=2`；GLFILE2/DPAPI 严格检查未放宽（`TestQA09_OldVersionIncompatible`、`TestQA09_SecretStoreMagicSync` PASS）。 |
| server/CLI/desktop 版本 | 服务端默认 `0.2.6`（`cmd/gamelink-server/main.go`）；`client.ClientVersion=2.0.6`；CLI 真实子进程 `gamelink-client 2.0.6 (gamelink/2, ALPN gamelink/2)` 与 `--json` `version=2.0.6`（`TestQA02_LN002OneShotCLIInviteListSubprocess` PASS）；desktop `wails.json=0.2.6`、`backend.go appVersion=0.2.6`、`frontend/package.json`/`package-lock.json=0.2.6`；`desktop/build/windows/info.json` 固定 `FileVersion/ProductVersion=0.2.6.0`、`0804/0409` 资源 `0.2.6`。 |
| Dockerfile / CI | `deploy/Dockerfile` `ARG VERSION=0.2.6`、`.github/workflows/ci.yml` `--build-arg VERSION=0.2.6`；QA10 子测试 `version_metadata_v026` 与 `dockerfile` PASS。 |
| QA 断言同步 | `tests/qa_repo_review_test.go` 新增子测试 `version_metadata_v026`（原 `version_metadata_v025` 升版）；`allowedSpecialIPs` 加入 `0.2.6.0` 并保留 `0.2.5.0/0.2.4.0/...` 历史版本号占位，公共测试向量白名单与真实公网地址检查未放宽；`qa_general_test.go`、`qa_ln002_invite_sync_test.go`、`qa_harness_test.go` 原始协议自报版本同步为 2.0.6；`tests/doc.go` 同步 v0.2.6 与 QA14 说明。 |
| 扩展 `virtual-lan 1.0.0` | `extensions/manifest.json`（819 B，SHA-256 `54cdf96a3f5bae099d7ef58068fb6006f20a910f3fa5db5afc06ccaef3bfb8a3`）生产公钥验签/篡改/错误公钥拒绝全部 PASS；条目 `version=1.0.0`、`release_tag=ext-vlan-v1.0.0`、`asset_name=gamelink-ext-virtual-lan-1.0.0.zip`、`platforms=[windows]`、`min_client_version/min_server_version=0.2.5/0.2.5`（0.2.6 兼容，不抬高下限）；官方清单/扩展 zip/源码未改。 |
| 扩展候选 zip | `dist/extensions/gamelink-ext-virtual-lan-1.0.0.zip` **1,998,714 字节**，SHA-256 `cdb3cd3d4c5023e141564b971ef3f21dc9e9f420c484e865e1ba6492f2dff2b3`，与签名清单 size/SHA-256 一致；`VerifyVLANPackage` 同长度篡改/截断/错误摘要/缺文件/路径穿越/额外文件/重复条目/符号链接/元数据不匹配全部拒绝，合成结构有效包通过（`TestQA11_ExtensionPackageIntegrityAndTamperRejection` PASS，WSL 快照含 `dist` 同样执行真实候选检查）。 |
| 桌面 exe | `dist/GameLink.exe` 与 `desktop/build/bin/GameLink.exe` 相同：**16,536,576 字节**，mtime `2026-12-27 20:14:30.837`，SHA-256 `b3f507c2be18e438bf6f45eeb39d3ff25b4483b086a34096dd8bf76cc4b24e24`；PE `FileVersion/ProductVersion=0.2.6`、`FileVersionRaw/ProductVersionRaw=0.2.6.0`、`ProductName=Game Link（鸽链）`、`CompanyName=Game Link`；`desktop/README.md` 的产物大小/SHA/PE/内嵌前端/兼容下限与该交付一致（旧 v0.2.5 `e9573813…` 仅历史）。未签名；未启动真实 exe/WebView2/SmartScreen（NOT RUN）。 |
| 根/桌面质量门 | `pwsh -NoProfile -File scripts/check.ps1` exit 0（gofmt/vet/go test/go build 全绿；client 18.624s、server 52.018s、tests 107.607s；根报告追写前执行，追写后再跑 QA09 卫生与关键断言）；`desktop/scripts/check.ps1` exit 0（tsc、vitest **8 文件/73 用例**、vite build `index-BJth67fc.js` 390.88kB/gzip119.26kB、`index-B8WyJglK.css` 98.30kB、Go gofmt/vet/test），见 `.tools/tmp/qa-v026-t6/root-check-pre-report.log`、`desktop-check.log`。 |

### 14.2 LN-R025-01：client 端口夹具替换审查与独立复验

- **根因（client 测试代码）**：旧 `client/testenv_test.go` 的 `freePort` 用 `127.0.0.1:0` bind-close 从 OS 临时端口范围取端口且不去重；高频 `-count` 下 Linux 内核立即复用同一刚释放的临时端口，导致同测试不同隧道外部端口重名（`PORT_CONFLICT`）及与后续 QUIC wildcard 临时 socket 抢占。产品侧运行时逻辑未因该修复改变。
- **修复审查**：新增 `client/testports_test.go` 移植 tests 的 `qaTestPorts`：`clientTestPorts` 按顶层测试作用域（父/子测试共享、`t.Cleanup` 引用计数释放）统一登记 TCP/UDP 已用集合，候选限定非 OS 临时范围 `[20000,29999]`，以真实 `127.0.0.1:<port>` bind-close 探测跳过忙/wildcard 候选、耗尽 1024 次明确失败且不长期占位；`freePort` 全部调用点（30 tcp + 10 udp 调用点审计）自动改走分配器，原先 `:0` 的回显目标套接字保留；`newTestServerWithOptions` 测试服务端 UDP 监听端口改经同一分配器预留（避免与隧道外部端口/OS 临时端口冲突，`restart` 沿用同一 `cfg.Listen`）。新增 7 个 `TestClientPortAllocator*` 顶层回归（真实 socket 512+512、忙/wildcard、确定性立即复用恶劣内核、排除/清理、父子作用域、32 并发、范围边界/作用域释放）。审查确认 `PORT_CONFLICT`、回显、配额、重启与离线负向断言未放宽。
- **独立实跑**：Windows `TestClientPortAllocator* -count=5` **35 PASS/0 FAIL**（0.968s）；WSL2 `-race` 同组 **35 PASS/0 FAIL/0 DATA RACE**（1.208s）；Windows `TestMultiOwnerTCPAndUDP -count=100` **100 PASS**（23.430s）；WSL2 `-race TestMultiOwnerTCPAndUDP -count=100` **100 PASS/0 FAIL/0 DATA RACE**（31.347s）；Windows `TestServerRestartAndClientRestartRecovery`/`TestVLANPersistenceServerRestartAndMemberReconnect`/`TestVLANActiveVisibilityNotAheadOfRelayReady` 各 `-count=10` 共 **30 PASS/0 FAIL**（11.095s）；WSL2 `-race ./client -run 'VLAN' -count=2` **54 PASS/0 FAIL/0 DATA RACE**（25.713s）；tests 端口密集与 QA04 长压 0 `PORT_CONFLICT`（§14.6）。

### 14.3 LN-R025-02：失败错误帧交付加固、夹具恢复与高负载稳定性

- **根因**：quic-go v0.67 `CloseWithError` → `closeLocal` 后 `sendQueue.Close()` 会丢弃尚未发出的包；旧 `server/conn.go` 在写出权威失败响应帧（`MEMBER_JOIN` 的 `INVITE_INVALID`/`DEVICE_BANNED`/`FINGERPRINT_IN_USE`、`HOST_AUTH`/`MEMBER_RESUME` 的 `UNAUTHORIZED`、`HELLO` 的 `UNSUPPORTED_VERSION` 等）后只等待固定 `FlushDelay`（旧 QA 夹具被压到 5ms）就关闭连接，失败 STREAM 帧在未及时发出/丢包时不再重传，客户端仅收到关闭码 `0x1002` 而退化为通用 `UNAUTHORIZED`。
- **服务端修复（server 0.2.6）**：失败响应帧写出后保持连接等待对端确认（生产 client 读完 `APIError` 即 `closeQuietly`）或 `DefaultFailCloseGrace=1s`（`Options.FailCloseGrace` 可调，`Shutdown`/`srv.ctx` 提前唤醒），等待期间 QUIC 正常重传；关闭 reason 追加 `; code=<API错误码>` 作旧客户端兜底，**不改变关闭码、原消息或帧内 API 错误码**；事件/权威关闭码路径（`EVENT_KICKED`/`EVENT_NETWORK_DELETED`/`EVENT_GOING_AWAY` 等）仍按 `DefaultFlushDelay=75ms` 冲刷且不追加后缀。`server/failframe_test.go` 涵盖丢包/150ms 黑障/短 flush、token 兜底、24 并发丢 1/3 压力、1s 有界/对端确认/Shutdown 唤醒/连接协程清理与事件关闭 reason 不变。
- **客户端兜底（client 2.0.6）**：新增 `client/failframe.go`，仅在未取得 `*protocol.APIError` 失败帧时才从 remote `CONNECTION_CLOSE` reason 取最后一个 `; code=` 后缀（1..64 位仅 `[A-Z0-9_]`、无白名单前向兼容），还原等价 `*protocol.APIError` 走与原失败帧相同的分类；有帧时始终以帧内 message/retry_after_ms 为准，无后缀/非法 reason 返回 nil 走既有按关闭码回退；旧服务端行为不变。QA 未改实现。
- **QA 夹具修正（t4）**：`tests/qa_harness_test.go` 移除共享夹具 `FlushDelay=5ms` 覆盖，改用生产默认（事件冲刷 75ms / 权威失败宽限 1s），并加共享路径任何非零覆盖立即失败的守卫；新增可选 `qaEnvOpts.serverOpts` 仅供显式短/慢专项回归。审计确认 `tests/` 无其它 5ms/短 flush（仅新 QA14 专项显式 `FlushDelay=-1`）；`client/testenv_test.go` 亦恢复生产默认，`client/vlan_integration_test.go` 只覆盖 `VLANCapability` 不压缩关闭时序。未改任何错误码期望/超时。
- **新增黑盒回归（`tests/qa_v026_failframe_test.go`，6 个 `TestQA14_V026_*`）**：①夹具默认常量核对 + 默认 env 静默原始对端实测服务端约 `1.0004–1.0013s` 后关闭且 reason 带 `; code=UNAUTHORIZED`（非 5ms/75ms 立即关闭）；②原始协议（无 client 兜底）6 类权威失败帧码、既有权威关闭码与 reason 兜底后缀（`INVITE_INVALID`、`DEVICE_BANNED`、`FINGERPRINT_IN_USE`、`HOST_AUTH`/`MEMBER_RESUME` `UNAUTHORIZED`、`UNSUPPORTED_VERSION`）；③原始协议 12 worker×2 轮×4 类=96 次并发失败帧全部正确；④真实 `client.Manager` 12 worker×2 轮×3 类=72 次并发 `ImportInvite` 均返回权威 API 错误码且失败不创建本地档案；⑤慢读原始对端 150/250/400ms 不读控制流仍先读到 HELLO OK 与 `INVITE_INVALID` 失败帧，随后才收到有界关闭；⑥显式最短事件冲刷专项（`FlushDelay=-1`，仅该测试）下 4 个静默原始对端与 4 个真实 client 失败帧仍交付。另 `client/failframe_test.go` 为客户端兜底单测（实现方提供，QA 运行验证）。
- **独立实跑**：WSL2 `-race TestQA02_ClientInvites|TestQA03_ClientFingerprintBindingChange -count=50` **100 PASS/0 FAIL/0 DATA RACE**（43s 墙钟，包内 29.685s）；Windows 同组 `-count=50` **100 PASS/0 FAIL**（21.655s）；WSL2 `-race TestQA14_* -count=10` **60 PASS/0 FAIL/0 DATA RACE**（50s）；Windows `TestQA14_* -count=5` **30 PASS/0 FAIL**（22.819s）；WSL2 `-race` 既有 fail-close 用例（QA02 邀请码服务端、QA03 指纹服务端、QA04 持久化服务端、QA09 旧版本/畸形/限速）`-count=3` **18 PASS/0 FAIL/0 DATA RACE**（52s）；Windows 同组 `-count=3` **18 PASS/0 FAIL**（47.032s）。日志：WSL `/root/qa-v026-t6-logs/wsl-race-qa0203-c50.log`、`wsl-race-qa14-c10.log`、`wsl-race-failclose-c3.log`；Windows `.tools/tmp/qa-v026-t6/win-qa0203-c50.log`、`win-failclose-c3.log`、`win-qa14-c5.log`。真实 client 读完失败帧即确认，服务端提前结束；原始对端保持静默时每次权威失败最多等约 1s 宽限（如 QA09 畸形请求每轮约 10s）属新交付语义的有界等待，未放宽/缩短超时。

### 14.4 LN-R025-03：高负载 VLAN 重连数据面超时根因、修复与独立压力

- **根因（t2 定位，QA 复核修复与测试同步）**：① 测试在 `env.restart()` 后仅凭残留旧连接尚未收到关闭通知时的 `online`/`Active` 快照就发送单包，QUIC DATAGRAM 不重传，发往正在关闭的旧连接即丢失（主因）；② 客户端运行时 `refreshVLANRelay` 先发布 `vlanActiveGen`（`Active=true` 可见、`SendVLANPacket` 放行）释放 `m.mu` 后才 `relay.setVLANLease` 武装收发数据面，高负载抢占窗口内首包到达对端 `handleVLANDatagram` 时被静默丢弃。t2 报告修复前在 WSL2 Linux 真实 `-race` + 限 4 核 + 16 干扰进程下复现 60 PASS/40 FAIL（38 次 `admin receives data after restart` 8s 超时 + 2 次 host `active=false synced=false`），修复后同负载 100/100 PASS（实现方证据，QA 独立复测见下）。
- **修复审查**：`client/vlan_state.go` 拆出 `vlanActiveLeaseForLocked`，新增 `armVLANDataPlane` 在同一 `m.mu` 临界区内完成“按连接代次发布活动租约代次 + `relay.setVLANLease` 武装收发”，`refreshVLANRelay` 统一走它；`relay.setVLANLease` 返回是否生效，relay 已关闭时不发布 `Active`；锁序 `m.mu → r.mu` 已审计，relay 侧需 Manager 锁的操作均在释放 `r.mu` 后执行。新增确定性回归 `client/vlan_ready_regression_test.go` 的 `TestVLANActiveVisibilityNotAheadOfRelayReady`（`beforeRelayArm` 钩子在临界点停住：`Active` 不得提前可见且此刻房主单包必须送达、`ReceiveDropped=0`）；`Options.testHooks.beforeRelayArm` 仅包内测试钩子、生产为 nil。测试侧重启后先等 `session.connEpoch` 前进（`clientConnEpoch` 测试辅助）再等 online+Active；新增 `sendVLANPacketUntilDelivered` 仅用于正向送达断言，按 UDP 语义在**原有 `vlanTestTimeout=8s` 不放大**期限内 200ms 重试；离线包不补发/过滤/隔离/溢出等负向断言保持单次发送与既有计数断言。未弱化断言。
- **独立实跑**：WSL2 `-race TestVLANPersistenceServerRestartAndMemberReconnect -count=100`（常规 20 vCPU）**100 PASS/0 FAIL/0 DATA RACE**（53.279s）；**独立高负载复跑**：`taskset -c 0-3` 限 4 核 + 16 个 CPU 干扰进程 + `-race -count=100` **100 PASS/0 FAIL/0 DATA RACE**（95.366s）；WSL2 `-race TestVLANActiveVisibilityNotAheadOfRelayReady -count=20` **20 PASS/0 FAIL/0 DATA RACE**（8.452s）；`-race ./client -run 'VLAN' -count=2` **54 PASS/0 FAIL/0 DATA RACE**（25.713s）；Windows restart/VLAN 目标 `-count=10` 共 **30 PASS/0 FAIL**（§14.2）。WSL2 `-race ./server -count=1` **105 PASS/0 FAIL/0 DATA RACE/0 panic**（56.144s，含 server/failframe_test 与全部 VLAN 用例）。日志 `/root/qa-v026-t6-logs/wsl-client-race-vlanrestart-c100.log`、`wsl-client-race-vlanrestart-c100-loaded.log`、`wsl-client-race-vlanready-c20.log`、`wsl-server-race-c1.log`。

### 14.5 CI 桌面集成路径独立验证（GOTMPDIR 清空）

- **根因与修复复核**：`desktop/integration_v2_test.go` 的 `buildServerBinary` 旧代码在 `GOTMPDIR` 为空时把构建临时根设为相对路径 `"."`；测试进程 cwd 是包目录 `desktop/`，而 `go build` 子进程 `cmd.Dir=".."` 是仓库根，`-o` 相对产物被写到仓库根 `gamelink-desktop-it-server-*/gamelink-server.exe`，测试却按 `desktop/` 下相对路径查找，导致 GitHub Actions 未设 `GOTMPDIR` 时 `fork/exec gamelink-desktop-it-server-…\gamelink-server.exe: The system cannot find the file specified.` 并在仓库根残留目录。修复将 `goBin`、`repoRoot`（`cmd.Dir`）、`base`/`MkdirTemp` 结果 `dir`、产物 `bin` 全部绝对化；`GOTMPDIR` 为空改用 `os.TempDir()`（绝不使用 `"."`），非空保留 `filepath.Abs(GOTMPDIR)`；构建后 `os.Stat` 校验产物存在且非目录，构建失败/校验失败立即 `os.RemoveAll(dir)` 并清空登记；`TestMain` 清理绝对目录。
- **独立模拟 CI 条件**：Windows 下显式移除 `GOTMPDIR`（实测进程环境 `GOTMPDIR_set=False`），因本机 DSH 沙箱限制 `go` 子进程写真实系统临时目录，将 `TEMP`/`TMP` 指向工作区内绝对目录 `.tools/tmp/qa-v026-t6/desktop-temp`（`go build`/`os.TempDir()` 仍走系统临时目录 API 语义，且无 `GOTMPDIR`）；在 `desktop/` 以工作区 Go 1.27.5 执行无缓存 `go test ./... -count=1 -v`：**exit 0，28 顶层 PASS/0 FAIL**（desktop `2.260s` + desktop/shell `0.071s`）；三个真实 `gamelink-server` 0.2.6 子进程集成全部 PASS：`TestDesktopIntegrationV2FullFlow 1.41s`、`TestDesktopIntegrationV2CloseReleaseAndRestart 0.24s`、`TestDesktopIntegrationV2MemberInviteHistoryAtOnline 0.26s`；前端 tsc/vitest 8 文件 73 用例/vite build 质量门另由 `desktop/scripts/check.ps1` exit 0 复核。
- **残留核查**：测试后递归检查仓库与 `desktop-temp`，`gamelink-desktop-it-server-*` 目录 **0 个残留**，`desktop-temp` 为空；仓库根无临时构建目录。日志 `.tools/tmp/qa-v026-t6/desktop-gotmpdir-cleared.log`、`desktop-check.log`。本验证为本地对 GitHub Actions Windows runner 路径语义的模拟，**真实 GitHub Actions 触发/runner 结果仍 NOT RUN**（由 captain 发布阶段核验）。

### 14.6 全量、压力、WSL2 Linux 真实 `-race`、无 `.git` 副本与 Linux 交叉

| 验证项 | 实跑命令（cwd/环境） | 结果 |
|---|---|---|
| Windows 全量乱序 | `pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v -timeout 30m`（最终版本断言同步后，含 QA14） | **exit 0；114 顶层 PASS/0 FAIL/0 SKIP**，`ok tests 216.308s`；日志 `.tools/tmp/qa-v026-t6/win-full-c2-shuffle.log`。 |
| Windows 质量门 | `pwsh -NoProfile -File scripts/check.ps1` | **exit 0**：`[ok] gofmt`、`[ok] go vet`、`[ok] go test`（client 18.624s、cmd/gamelink-client 0.659s、cmd/gamelink-extsign 0.112s、cmd/gamelink-server 0.630s、virtual-lan/cmd/vlan-pack 0.245s、helper 1.185s、pkg/config 0.082s、pkg/extmanifest 0.073s、server 52.018s、tests 107.607s；其余 cached）、`[ok] go build`；日志 `root-check-pre-report.log`。 |
| 桌面质量门/无缓存 | `desktop/scripts/check.ps1`；GOTMPDIR 清空无缓存 `go test ./... -count=1 -v` | **exit 0**：tsc、vitest 8 文件/73 用例、vite build；无缓存 Go **28 顶层 PASS/0 FAIL**（§14.5）。 |
| QA06 压力 | Windows `tests -run '^TestQA06_AdminAndHostLockRulesClient$' -count=200 -v` | **200 PASS/0 FAIL**，`ok tests 51.903s`；日志 `win-qa06-c200.log`。 |
| QA04 压力 | Windows `tests -run '^TestQA04_ClientHostOfflineRestartAndDelete$' -count=300` 与 `-count=500` | **300/300 PASS**（`ok 121.644s`）与 **500/500 PASS**（`ok 208.836s`）；两份日志 `PORT_CONFLICT`/`timed out waiting`/`udp echo timed out` 匹配数均为 **0**；日志 `win-qa04-c300.log`、`win-qa04-c500.log`。 |
| 端口密集组 | Windows `tests -run '^TestClientPortAllocator' -count=5`；WSL `-race -run '^TestClientPortAllocator' -count=5`；WSL `-race ./tests -run '^TestPortAllocator' -count=10` | Windows client **35 PASS**；WSL client **35 PASS/0 race**；WSL tests 分配器 **70 PASS/0 race**（1.434s）。 |
| WSL2 `-race` QA 回归/全量 | 见 §14.3/§14.4；追加 `tests` 全量 `go test -race ./tests/ -count=2 -shuffle=on -v -timeout 60m`（最终报告/快照） | **exit 0；112 顶层 PASS/0 FAIL/2 设计 SKIP，0 `WARNING: DATA RACE`/0 `panic:`**，`ok tests 120.240s`（墙钟 121s）；每轮 56 顶层实跑（`TestQA09_SourceCopyWithoutGit` 在无 `.tools` 的快照中按设计跳过，其余含 QA14×6、QA09 OldVersion/卫生扫描、QA10 `version_metadata_v026`、QA11 真实候选 zip/签名/合成恶意包、LN-002 CLI 子进程全部执行）；WSL 卫生扫描 `candidates=379 textScanned=362 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=261` PASS；日志 `/root/qa-v026-t6-logs/wsl-full-race-c2-shuffle.log`。 |
| 无 `.git` 源码副本 | Windows 副本 `.tools/tmp/qa-v026-t6/nogit-copy`（从最终工作树可入库文件复制 **379** 个，无 `.git`、无 `dist`、无 `.tools`），以工作区 Go（GOROOT/GOPATH/GOCACHE/GOTMPDIR 指向工作区 `.tools`）运行完整 `go test ./tests/ -count=1 -v`；WSL 快照 `/root/qa-v026-t6-snap` 本身无 `.git` 且承载上述全量/race | Windows 副本 **exit 0：56 顶层 PASS/0 FAIL/1 设计 SKIP**，`ok tests 47.176s`；唯一 SKIP 为 `TestQA09_SourceCopyWithoutGit`（副本不含 `.tools` 工具链，按设计不递归）；QA09 卫生扫描 `candidates=379 textScanned=362 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=261` PASS；QA11 真实候选 zip 因副本无 `dist` 按设计 log 跳过（合成恶意包拒绝检查全部 PASS，候选 zip 已在工作区与 WSL 快照验证）；日志 `.tools/tmp/qa-v026-t6/nogit-full-tests.log`。 |
| Linux 交叉（仅编译/静态） | Windows Go 1.27.5：`GOOS=linux GOARCH=amd64 CGO_ENABLED=0` 下 `go build ./...`、`go vet ./...`、逐包 `go test -c -o .tools/tmp/qa-v026-t6/cross/amd64/<pkg>.test`；`GOARCH=arm64` 下 `go build ./...`、`go vet ./...` | **全部 exit 0**：amd64 build/vet 0；15 个根模块包中 14 个生成 ELF 测试二进制（client 16,285,794 B、tests 16,988,851 B、server 15,198,688 B、helper 6,922,337 B、cmd/gamelink-server 13,810,656 B、vlan-pack 6,277,775 B、cmd/gamelink-client 15,309,730 B、extsign 6,397,912 B、pkg/config 6,627,824 B、pkg/extmanifest 6,501,358 B、pkg/invite 5,029,611 B、pkg/protocol 7,137,607 B、pkg/transport 12,671,711 B、pkg/zbase32 4,729,626 B；`extensions/virtual-lan/cmd/gamelink-vlan-helper` 无测试文件按设计不产二进制）；arm64 build/vet 0；日志 `linux-cross-amd64.log`、`linux-cross-arm64.log`。交叉编译仅证明可构建，不等同运行。 |
| QA09/QA10/扩展/归档 | `tests -run '^TestQA09_OldVersionIncompatible$|^TestQA10_DeployStaticReview$|^TestQA02_LN002OneShotCLIInviteListSubprocess$|^TestQA09_SecretStoreMagicSync$|^TestQA09_RepositoryHygieneAndSecretScan$|^TestQA11_' -count=1 -v`（报告追写前）；报告追写后重跑 QA09 卫生扫描 | 全部 PASS（9.149s，含 QA10 全部子测试与 QA11 三项）；报告追写后重跑（`post-report-qa09-10-11.log`，exit 0，2.344s）卫生扫描 `candidates=379 textScanned=362 binaryScanned=8 syntheticHostKeyHits=2 syntheticInviteVectorHits=3 allowedPublicTestVectorHits=29 distinctIPv4Seen=261` 全部 PASS；归档 `tests/QA-REPORT-v0.2.5.md` 254,793 字节 SHA-256 `2725944b727e6f66e4e0375085cd79e46cda1ff625349a7366cbaa8ae44e3ae8` 与修改前报告逐字节一致。 |
| WSL2 定向 `-race` 汇总 | `tests` QA02/03 client c50=100、QA14 c10=60、failclose c3=18、PortAllocator c10=70、QA04/06 c10=20；`client` MultiOwner c100=100、VLANRestart c100（常规+4 核 16 干扰）各 100、VLANReady c20=20、PortAllocator c5=35、VLAN全量 c2=54；`server` 全量 105 | **全部 PASS，0 FAIL，0 `WARNING: DATA RACE`，0 `panic:`**；日志目录 `/root/qa-v026-t6-logs/`。 |

### 14.7 QA 测试改动、报告归档与证据位置

- **本次 QA 修改路径（均在 `tests/`）**：`tests/qa_general_test.go`（client 2.0.6 断言）、`tests/qa_harness_test.go`（原始协议自报 2.0.6；共享夹具恢复生产默认 75ms/1s 与零覆盖守卫、`serverOpts` 仅专项）、`tests/qa_ln002_invite_sync_test.go`（CLI 真实子进程文本/JSON 2.0.6 与注释）、`tests/qa_repo_review_test.go`（`version_metadata_v026`、0.2.6.0 版本占位白名单保留历史、Dockerfile/CI 0.2.6、server/client/desktop/CLI banner 0.2.6、QA09 扫描器自文件白名单加入归档 `tests/QA-REPORT-v0.2.5.md`）、`tests/doc.go`（v0.2.6 与 QA14 说明）、`tests/qa_v026_failframe_test.go`（新增 6 个 QA14 回归）、`tests/QA-REPORT-v0.2.5.md`（新增，v0.2.5 报告逐字节归档）、`tests/QA-REPORT.md`（标题/阅读指引更新并追加 §14；§0–§13 正文未改）。
- **归档校验**：修改前 `tests/QA-REPORT.md` 254,793 字节 SHA-256 `2725944B727E6F66E4E0375085CD79E46CDA1FF625349A7366CBAA8AE44E3AE8`；`tests/QA-REPORT-v0.2.5.md` 复制后大小/SHA-256 完全相同（逐字节副本，后续未改）；当前报告仅改标题/新增阅读指引并追加 §14。
- **证据目录（均不进入版本库）**：Windows `.tools/tmp/qa-v026-t6/`（含 `win-full-c2-shuffle.log`、`win-qa06-c200.log`、`win-qa04-c300.log`、`win-qa04-c500.log`、`win-qa0203-c50.log`、`win-failclose-c3.log`、`win-qa14-c5.log`、`win-client-*.log`、`win-version-ext-qa14.log`、`desktop-gotmpdir-cleared.log`、`desktop-check.log`、`root-check-pre-report.log`、`linux-cross-*.log`、`cross/amd64/`、`wsl-*.sh`）；WSL `/root/qa-v026-t6-logs/`（各 `wsl-*.log`）与 `/root/qa-v026-t6-snap`（无 `.git` 最终副本）。

### 14.8 已知非阻断问题 / backlog（如实记录，不属 v0.2.6 修复范围）

1. **ImportInvite 既有身份恢复分支值拷贝未写回（captain 交接，非 v0.2.6 回归）**：`client/manager_ops.go:917-944` 的 `ImportInvite` 既有身份恢复分支对值拷贝设置 `Enabled=true` 未写回；对同一网络 `StopNetwork` 后再用**同一枚仍有效邀请码**调用 `ImportInvite` 可能等待恢复超时。该问题为本版之前既有实现行为，不影响常规首次加入、`ConnectNetwork` 与自动重连，不在 v0.2.6 修复范围；QA 未修实现，按 captain 要求记入 backlog/后续版本处理，发布说明不应宣称该边界已修复。
2. **历史已知产品边界（沿用 v0.2.4/v0.2.5 声明）**：LN-R023-02（Linux wildcard 临时 socket 抢占特定绑定端口）属低风险产品边界/测试侧已规避，本轮 QA04 300+500 与 WSL `-race` 长压 0 `PORT_CONFLICT`/0 8s 超时，但不外推为运行时已修复；真实 Wintun/SCM/UAC/防火墙/双机等仍为 NOT RUN（§14.9）。

### 14.9 未实跑边界（NOT RUN，不得写成已通过）

1. **真实外部 Linux/高配云主机/公网/WAN/NAT**：本报告 `-race` 与压力全部在本机 WSL2（同一开发机上的虚拟化 Linux，真实内核+真实 race detector）与 Windows 原生（无 `-race`）完成；WSL2 不能替代外部独立 Linux/云主机的多轮完整 `-race`、长稳浸泡与公网/NAT/弱网复测，**Windows 原生 `-race` 未执行**（本机工具链 `CGO_ENABLED=0`，未用 mingw 强跑；真实 race 证据仅 WSL2 Linux）。外部复测仍是最终发布签署依据。
2. **真实 Docker / systemd**：本机无 `docker` CLI，QA10 记录 `DOCKER-UNAVAILABLE`；未构建/运行镜像、未验证容器健康检查、systemd 服务实机运行、部署升级路径；QA 仅静态审查 Dockerfile/compose/systemd/示例配置与 Linux 交叉编译。
3. **真实 GitHub Actions / Release / 在线下载**：workflow 实际触发、Windows runner 路径、`EXT_VLAN_SIGNING_KEY` Secret 注入、自动签名/验签/创建或更新 Release、上传 zip/清单副本、真实 `raw.githubusercontent.com`/Release 下载重定向均 **NOT RUN**；t1/本轮 GOTMPDIR 清空与桌面测试均为本机模拟，GitHub Actions 全部 job 与 v0.2.6 Release 由 captain 发布阶段触发核验。
4. **真实 Windows 内核/系统行为**：Wintun 驱动加载、GameLink VLAN 适配器创建/MTU/IPv4 配置实际生效、VLAN helper 作为 LocalSystem 服务安装/启动/停止/卸载、UAC 弹窗、`New-NetFirewallRule` 实际生效/清理、真实命名管道服务 ACL、休眠/唤醒、真实双机 LAN 发现/广播/组播/实际游戏——**全部 NOT RUN**，仅 provider 单测/策略测试/静态命令与人工清单覆盖。
5. **真实桌面 exe/WebView2/UI**：未启动 `dist/GameLink.exe`，未做真实窗口目视/托盘/扩展页/UAC 对话框/SmartScreen；exe 未签名；前端 vitest 8 文件 73 用例为 jsdom+Mock，不等同真实 WebView2 UI；真实集成测试为测试进程内构建并启动真实 `gamelink-server` 0.2.6 子进程 + 真实 `client.Manager`，并非 exe GUI。
6. **根 README / docs 发布说明 / 源码归档 / 最终 checksums**：`desktop/README.md` 已与 v0.2.6 exe 一致（§14.1）；根 `README.md`、根 `docs/` 发布/复测任务书、`dist` 的 v0.2.6 源码归档/`SHA256SUMS` 由 docs-v026（t7）/release（t8）后续处理，QA 未改 docs/dist 发布元数据；本报告不把尚未更新的根发布说明宣称为已完成。
7. **无 `.git` 副本边界**：Windows 无 `.git` 副本不含 `.tools`/`dist`，`TestQA09_SourceCopyWithoutGit` 因缺工具链按设计 SKIP、QA11 真实候选 zip 部分因无 `dist` 按设计 log 跳过（候选 zip 已在工作区与 WSL 快照验证通过）；WSL 无 `.git` 快照含 `dist`，全量/`-race` 实际执行，其余按本报告实跑范围。
8. **负向对照边界**：本轮 QA 未在临时副本回退旧 `server/conn.go`/旧 `client/vlan_state.go` 重跑历史负向对照；根因与预修复复现来自 t2/t3 实现方记录（t2 修复前 60 PASS/40 FAIL、t3 预修复丢首包 3/3），独立 QA 证据为修复后多轮/高负载/慢环境/并发与确定性回归全部通过及代码/测试审计；不将实现方自述等同于独立旧代码对照。

### 14.10 对 captain / docs-v026 / release-v0.2.6 的输入

1. **可发布证据（本机范围）**：版本/部署/桌面/CLI/协议断言同步通过；`scripts/check.ps1`、`desktop/scripts/check.ps1`、GOTMPDIR 清空桌面无缓存 28 PASS（3 真实 server 0.2.6 集成）、Windows 全量 `-count=2 -shuffle=on` 114 PASS、WSL2 全量 `-race` 多轮（§14.6）、QA06 200、QA04 300/500、端口密集组、QA14、QA02/03 fail-close、LN-R025-01/03 定向 `-race` 100 轮（含 4 核+16 干扰）全部通过、0 DATA RACE/0 panic；无 `.git` 副本、Linux amd64/arm64 交叉、exe 与扩展 zip/清单/签名/README（desktop）一致；**未发现本轮实现范围内新的阻断缺陷**。
2. **必须在发布说明/复测任务书保留的边界**：§14.9 全部 NOT RUN，尤其真实外部 Linux/云主机多轮 `-race`、Docker/systemd、GitHub Actions/Release 实跑、Windows 真实 Wintun/UAC/防火墙/双机、真实 exe/WebView2/SmartScreen、Windows 原生无 `-race`；§14.8 ImportInvite 既有恢复分支已知问题列为 backlog，不得写成已修复。
3. **发布前步骤（由 captain/docs-v026/release 执行，不属 QA）**：docs-v026 更新根 README/docs release/复测任务书并保持 `tests/QA-REPORT-v0.2.5.md` 逐字节不变；release 冻结并生成 v0.2.6 源码归档/SHA256SUMS、真实 GitHub Actions 全部 job 与 v0.2.6 Release 核验、扩展清单/Release 资产 size/SHA-256 核对；发布冻结后如需补 QA 证据仅以 append-only evidence_note 追加，不改本报告历史结论。

---

*报告结束（v0.2.6 §14）。§0–§13 为 v0.2.5 及更早历史原文归档口径；v0.2.6 §14、版本断言同步、LN-R025-01/02/03 独立复验、CI 桌面路径模拟、全量/压力/WSL `-race`/交叉/资产核对与 `tests/QA-REPORT-v0.2.5.md` 归档为 qa 的 t6（qa-v026）产出；`tests/qa_v026_failframe_test.go` 6 个 QA14 回归与夹具恢复为 qa 的 t4（qa-fixtures-v026）产出。*

---

### 14.11 t8/release-v026 最终集成补充（append-only；不改 QA 独立结论）

> 本节由最终集成方 architect（`t8/release-v026`，attempt `a3f3efd5-e274-4b45-a9f2-bb7a39e46323`）在 QA 报告末尾追加，仅记录集成期新发现、经 captain 授权的最小测试夹具修正与最终集成复跑摘要；不改 §14.0–§14.10 的任何 QA 结论、数据或归档，`tests/QA-REPORT-v0.2.5.md` 未改动。

1. **集成期新发现并修复：v0.2.6 新增回归测试 `server/failframe_test.go` 的丢包夹具误报（仅测试代码，非产品缺陷/回归）**：`t8` 首次串行 `tests -count=2 -shuffle=on` 的唯一失败为 `TestQA09_SourceCopyWithoutGit`（其副本内 `go test -count=1 ./pkg/... ./server/... ./client/... ./cmd/...` 的 `server` 包 `TestFailCloseTokenFallbackWhenFrameUndelivered/invite_invalid` 报 `failure frame unexpectedly delivered despite forced loss`）。单独复现 `-count=300`：**295 PASS/5 FAIL**（约 1.7%；`invite_invalid` 1 次、`device_banned` 4 次）；误报时产品实际已返回权威 API 错误码（`INVITE_INVALID`/`DEVICE_BANNED`），非失败码退化。根因：`t3` 新增测试用无差别 `armDrop(1)` 丢“首个出站数据报”，但 QUIC 可能先单独发送 ACK-only 小包（24–26 B）被误丢，失败响应帧（109–117 B）反而作为第二个数据报送达；通过时 trace 为 `drop len=114..117; send len=54..55`（丢失败帧、关闭包约 54–55 B），误报时为 `drop len=24..26; send len=109..111`（丢 ACK-only、失败帧送达）。
2. **修正（经 captain 授权，`t8` 仅改 `server/failframe_test.go`）**：`dropOutboundPacketConn` 增加 `minDropLen`/`armDropLarge(n, minLen)`，只丢长度 ≥80 B 的出站数据报（ACK-only/关闭小包放行且不耗配额）；`TestFailCloseTokenFallbackWhenFrameUndelivered` 2 个子用例改用 `armDropLarge(1, failFrameDropMinLen)`；同文件 8 处 `armDrop(2)`（`TestFailCloseFailureFrameSurvivesPacketLoss` 全部子用例）改为 `armDropLarge(2, failFrameDropMinLen)` 以保证失败帧真的丢失过；`armBlackout(150ms)`/`armEvery(3)` 不变。`FlushDelay=-1、FailCloseGrace=2ms` 最短失败路径、`droppedCount()>0`、API 错误码/关闭码 `0x1002` 断言未弱化，失败信息追加 trace。**产品代码零改动。**
3. **修正后 `t8` 实测（Windows 11，Go 1.27.5 windows/amd64；日志 `.tools/tmp/release-v026/`）**：TokenFallback `-count=300 -v` **300 PASS/0 FAIL，600 子测试 PASS**（wall 22.9s；丢弃尺寸分布 114/115/116/117/109/111 B 全部为失败帧数据报）；`-run '^TestFailClose' -count=20 -v` **180 顶层 PASS/0 FAIL**（wall 221.1s，`ok server 219.302s`）；`server -count=1` **102 顶层 PASS/0 FAIL**（`ok server 51.204s`）；`tests -count=2 -shuffle=on -v` **114 顶层 PASS/0 FAIL/0 SKIP**（`ok tests 233.257s`，含副本 `TestQA09_SourceCopyWithoutGit` 嵌套 go test 全绿）；`gofmt -l server` 空、`go vet ./server` exit 0。
4. **`t8` 最终快照其它复跑摘要**：根 `scripts/check.ps1` 无并发串行 **exit 0**（126s）；`desktop/scripts/check.ps1` exit 0（vitest 8 文件 73 用例）；GOTMPDIR 清空桌面无缓存 `go test -count=1 ./... -v` **28 顶层 PASS/0 FAIL**（3 真实 `gamelink-server 0.2.6` 集成 PASS，残留 0）；QA06 `-count=200` **200 PASS**；QA04 `-count=300` exit 0、`-count=500` **500 PASS/0 FAIL**（0 `PORT_CONFLICT`/0 超时）；端口密集 35+70+100、VLAN 重连 20、QA14 30、QA02/03 client 100 全 PASS；Linux 交叉 amd64/arm64 build/vet exit 0（仅编译）；无 `.git` 副本与最终文档自检/QA09/QA10 结果见 `docs/final-acceptance-v0.2.6.md` §4.5/§4.6。
5. **既有非回归边界（未改）**：`server` 内部既有夹具 `FlushDelay=5ms` 在自致 CPU 争用下 `TestTCPRelayReclamationOnMembershipAndNetwork/network_delete` 时序失败一次；受控对照当前 49/50 vs `git archive HEAD` v0.2.5 基线 48/50（同为 `relay_test.go:856`），单独 `-count=50` 50/50 PASS、无并发根质量门 exit 0；按 captain 决定不扩范围修改，建议 v0.2.7 提高该夹具事件 flush 或加确认屏障（`docs/final-acceptance-v0.2.6.md` §5.2）。
6. **不改变的结论与边界**：`t8` 的修正为测试代码，不改变 §14.0 对产品/独立 QA 的结论；`t6` 的 WSL2 `server -race` 105 PASS 为修正前文件，修正后文件的 Linux `-race` 与真实 GitHub Actions/Release 仍待 captain 发布阶段实跑并回填（NOT RUN）；外部独立 Linux 复测、Docker/systemd 0.2.6、真实 Wintun/SCM/UAC/防火墙/双机/休眠、真实 exe/WebView2 仍 NOT RUN。
