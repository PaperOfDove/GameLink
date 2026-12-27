// Package tests 是 Game Link（鸽链）v0.2.6（gamelink/2）的独立 QA 验证与安全审查测试包。
//
// 本包只通过各模块的公开 API 验证实现：server.New / server.Server（进程内真实 QUIC 服务端）、
// client.NewManager（公开 API 的客户端核心）、pkg/protocol / pkg/invite / pkg/config /
// pkg/transport。测试不引用任何实现内部符号，也不修改实现代码；发现缺陷报告给实现负责人。
//
// 测试与验收项的对应关系（详见 tests/QA-REPORT.md v0.2.6；v0.2.5 全文归档于 tests/QA-REPORT-v0.2.5.md，
// v0.2.4 全文归档于 tests/QA-REPORT-v0.2.4.md，
// v0.2.3 全文归档于 tests/QA-REPORT-v0.2.3.md，
// v0.2.2 全文归档于 tests/QA-REPORT-v0.2.2.md，
// v0.2.1 全文归档于 tests/QA-REPORT-v0.2.1.md，v0.2.0 基线原文归档于 tests/QA-REPORT-v0.2.0.md）：
//
//	qa_harness_test.go            公共夹具：真实服务端环境/假时钟/日志缓冲、原始协议控制客户端（独立于 client 包）、
//	                              公开 API 客户端驱动、TCP/UDP 回显后端、等待辅助；v0.2.1 起含真实 Manager
//	                              自动重连场景的确定性服务端重启屏障 restartWithClients（LN-003）。
//	qa_port_allocator_test.go     v0.2.4 LN-R023-01：按顶层测试作用域保证 TCP/UDP（统一数值集合）端口互不重复的
//	                              夹具端口分配器及回归（父测试与子测试共享、t.Cleanup 引用计数释放、不长期占位）；
//	                              LN-R023-02：候选限定在非 OS 临时端口范围 20000–29999 并真实 bind 验证空闲，
//	                              避免 QUIC wildcard 临时 socket 抢占夹具端口；freeTCPPort/freeUDPPort/
//	                              freeUDPPortNotIn/reserveUDPAddr 全部经它分配，UDP/重启回显前使用 qaWaitTunnelsReady 屏障。
//	qa_permissions_test.go        (1) 服务端权限矩阵（原始协议绕过客户端预检）：四级角色逐项允许/拒绝、管理员边界、
//	                              房主唯一不可变、成员不能建网/跨网、失败无副作用；客户端侧预检也拒绝。
//	qa_invites_test.go            (2) 邀请码：每人一张 active、替换/撤销/失效/过期、TTL 策略（玩家固定 600）、全部加入访客、
//	                              列表作用域与撤销权限、响应/事件不泄漏密钥、历史上限 128。
//	qa_ln002_invite_sync_test.go  (2) v0.2.1 LN-002 独立回归：真实 server + client.Manager 在 WaitReady 返回后立即
//	                              Status().Invites 完整（管理员/玩家，replaced/invalid/active 历史与可见范围）；
//	                              真实 CLI 一次性 OS 子进程 invite list --json / invite show --json / version。
//	qa_fingerprint_test.go        (3) 设备指纹：哈希格式与已知向量、同网络唯一、多网络独立、踢出永久拉黑并跨重启保留、
//	                              恢复会话需指纹+签名；客户端指纹变化作废本地凭据、旧记录留待踢出、旧指纹拉黑。
//	qa_persistence_test.go        (4) 持久化与房主离线：服务端重启恢复网络/成员/角色/邀请哈希/隧道/锁/配额/封禁；
//	                              房主断开只其隧道离线、成员隧道 TCP/UDP 仍可用、重连恢复；仅显式删除才销毁。
//	qa_relay_test.go              (5) 多所有者 TCP/UDP 中继：host/admin/player 隧道被 guest/其他成员访问；大包/多包/分片；
//	                              所有者离线失败、跨网络隔离、只拨号 127.0.0.1、锁定/配额/访客保留不可路由、恶意伪造拒绝。
//	qa_locks_quota_test.go        (6) 管理员/房主锁定、解锁规则、配额降级/恢复、访客保留、管理员可删访客保留；托盘不绕过。
//	qa_profile_tray_test.go       (7)(8) 昵称宽度/trim/重复/清空/全局同步/实时同步/设备名回退/邀请者资料展示；
//	                              托盘批量开关语义、Close/Stop 语义与释放、隐藏=不调用 Manager；关闭偏好由 desktop 测试与静态审查覆盖。
//	qa_general_test.go            (9) 旧版（GLI1/v1 配置/状态/ALPN/HELLO 版本）不兼容明确拒绝、畸形/未知请求、无 .git 源码副本测试。
//	qa_repo_review_test.go        (9)(10) QA09 仓库卫生/敏感扫描（更新到 v0.2 新文档/新向量，未放宽真实密钥检查）、
//	                              v0.2.5 放行 5 个只读官方扩展 JSON；组播/保留特殊范围与按文件精确测试向量白名单；
//	                              QA10 部署清单静态审查（Dockerfile/compose/systemd/示例配置 v2、0.2.6 版本元数据：
//	                              server 0.2.6 / client·CLI 2.0.6 / desktop 0.2.6（固定 0.2.6.0）/ Dockerfile·CI ARG 0.2.6）；
//	                              v0.2.1 LN-001：非 Windows 测试回退容器断言/扫描正则/日志同步为 GLFILE2，
//	                              并以 TestQA09_SecretStoreMagicSync 静态核对实现魔数防止再次漂移。
//	qa_v025_extension_test.go     v0.2.5 QA11：生产公钥验签官方清单、篡改 payload/signature/额外字段/错误公钥拒绝、
//	                              候选 zip size/SHA-256/结构与同长度篡改/截断/恶意 zip 拒绝、自动签名发布流水线静态审计。
//	qa_v025_vlan_test.go          v0.2.5 QA12：真实 server+client VLAN 独立集成（能力/房间权限与校验/自动与静态租约/
//	                              全局单房间；单播/分片/广播/mDNS+SSDP 组播房间内扇出/隔离/无出口/源过滤；重启持久化、
//	                              成员重开、角色保留/降级/踢出/删网络清理）。
//	qa_v025_helper_test.go        v0.2.5 QA13：helper 导出策略/IPC 独立核对（IPC 帧编解码边界、防火墙规则清单、
//	                              无网关/无 DHCP/无 DNS 静态 IPv4 命令、SID 个人账户校验）；真实 Wintun/UAC/SCM/休眠 NOT RUN。
//	qa_v026_failframe_test.go     v0.2.6 QA14：LN-R025-02 失败错误帧交付黑盒回归——共享夹具恢复生产默认时序
//	                              （FlushDelay=75ms / FailCloseGrace=1s），原始协议权威失败帧/关闭码/reason 兜底、
//	                              原始与真实 client 并发高负载失败码、慢读对端、显式最短事件冲刷专项下仍交付。
//
// 运行：pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=2 -shuffle=on -v
package tests
