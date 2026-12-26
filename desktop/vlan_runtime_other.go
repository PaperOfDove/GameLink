//go:build !windows

package main

// vlan_runtime_other.go：非 Windows 平台不提供虚拟局域网 helper 服务/UAC/命名管道（仅编译占位，拒绝特权操作）。

func newPlatformHelperRuntime() helperRuntime { return unsupportedHelperRuntime{} }
