// Package client 是 Game Link（鸽链）客户端核心的实现包，由 client-core 任务负责填充，
// 供 cmd/gamelink-client 与 desktop/ 图形界面（经 Wails 绑定）共同调用。
//
// 基础架构阶段仅提供编译占位。客户端核心必须实现 docs/protocol.md 中定义的全部行为：
// 配置与敏感字段存储（Windows DPAPI）、服务器指纹固定、房主/成员会话、邀请码管理、
// 127.77.0.0/16 回环映射与多网络隔离、TCP/UDP 本地转发与断线重连。
//
// 共享协议与辅助包：pkg/protocol、pkg/invite、pkg/config、pkg/transport。
package client
