//go:build !windows

package main

// 非 Windows 平台（仅开发/测试编译）：不创建系统托盘，保留相同接口以便主包在其它平台也能构建。
func startPlatformTray(_ *trayController) {}

func stopPlatformTray(_ *trayController) {}
