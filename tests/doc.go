// Package tests 是 Game Link（鸽链）的独立安全审查与端到端验证测试包（qa-verification 维护）。
//
// 本包只依赖各模块的公开 API（server.New / client.NewManager / pkg/protocol / pkg/invite /
// pkg/transport），不引用任何实现内部符号，也不修改实现代码。测试与验收项的对应关系：
//
//	sec_auth_invite_test.go         (1) 建房密钥伪造/弱密钥/重放/错密钥不能建房；(2) 邀请码错误/过期/更换/踢人/墓碑/换码重入
//	sec_isolation_test.go           (3) 成员不能管理房间/声明服务/跨房间（TCP 流与 UDP 数据报）；成员管理 API 一律 NOT_HOST
//	member_listen_test.go           (4) 成员只在 127.77.0.0/16 的独占地址监听；篡改 loopback_ip 被拒绝
//	host_target_test.go             (4) 恶意中继伪造 STREAM_HELLO 时，房主只连本机登记的 127.0.0.1:local_port（无任意目标转发）
//	e2e_relay_test.go               (5) 真实 TCP/UDP 转发（大载荷/分片/零长/半关闭）；(2) 客户端邀请码与踢人全生命周期
//	e2e_isolation_test.go           (6) 同一电脑两个网络使用相同对外端口的并行隔离（TCP+UDP 并发）
//	e2e_resilience_test.go          (7) 多成员并发；房主离线/重连/应用重启；带 state_file 的服务端重启自动恢复
//	sec_limits_test.go              (8) 控制/认证/加入/连接/握手限流，连接/帧/房间/服务/成员/流/UDP flow 上限，畸形输入不崩溃
//	repo_security_test.go           (9) 仓库（已跟踪+未忽略新文件）不含真实密钥/邀请码/私钥/日志/本机路径/用户名；运行产物不泄密
//	deploy_review_test.go           (10) Dockerfile / compose / systemd / 示例配置的静态语法与安全基线审查（本机无 Docker 未实跑）
//	reconnect_regression_qa_test.go 回归 F1/F2/F2b：房主更正密钥后重连；--no-state 重启对账窗口 INVITE_INVALID 有界重试与恢复
//
// 辅助文件：harness_test.go（真实中继服务端 + 原始协议客户端 + 模拟游戏回显/金丝雀）、
// client_harness_test.go（client.Manager 测试驱动）、host_target_test.go 内的 rogueRelay（恶意中继替身）。
// QA 结论与缺陷记录见 tests/QA-REPORT.md。运行：pwsh -NoProfile -File scripts/go.ps1 test ./tests/ -count=1 -v
package tests
