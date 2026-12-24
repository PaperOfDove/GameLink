//go:build !windows

package main

// 非 Windows 平台的空实现（仅保持跨平台可编译；OS 退出由平台/框架自行处理）。
type osShutdownGuard struct{}

func startOSShutdownGuard(_ func()) *osShutdownGuard { return &osShutdownGuard{} }

func (g *osShutdownGuard) Stop() {}
