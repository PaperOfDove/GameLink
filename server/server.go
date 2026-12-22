// Package server 是 Game Link（鸽链）中继服务端的实现包，由 server-core 任务负责填充。
//
// 基础架构阶段仅提供编译占位。服务端必须实现 docs/protocol.md 中定义的全部行为：
// QUIC/TLS 1.3 单端口接入、房主认证、成员邀请码/设备身份、房间与服务生命周期、
// TCP 流中继、UDP 数据报中继、限流与资源上限，以及 init 配置生成（建房密钥/自签证书）。
//
// 共享协议与辅助包：pkg/protocol、pkg/invite、pkg/config、pkg/transport。
package server
