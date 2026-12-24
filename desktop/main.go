// Command GameLink 是 Game Link（鸽链）的 Windows 桌面外壳（Wails v2）。
//
// 同一份源码同时承载：
//   - 内嵌的前端静态资源（frontend/dist，由 Vite + React 构建）
//   - Go 绑定层（app.go → Backend 接口）与真实后端 LiveBackend（live_backend.go）
//
// 唯一的生产后端是 LiveBackend：它调用 client.Manager 连接真实中继服务端，敏感凭据经
// Windows DPAPI 加密保存。浏览器 `npm run dev` 预览使用的 TS Mock 适配器仅位于前端开发侧，
// 不参与本 exe 的运行路径。
//
// 桌面壳层（v0.2）：
//   - OnBeforeClose 拦截主窗口关闭并按“关闭主窗口时”偏好处理：每次询问（弹询问框）/ 最小化到托盘（隐藏窗口，
//     后台保持运行）/ 直接退出（放行关闭并触发 OnShutdown → Manager.Close）；OS 关机/注销通知一律放行；
//   - 原生 Windows 系统托盘见 tray_windows.go（energye/systray，纯 Go Win32 实现，随单 exe 分发，无额外运行时）。
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     "Game Link · 鸽链",
		Width:     1320,
		Height:    880,
		MinWidth:  1080,
		MinHeight: 720,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		// 与前端 --bg-1 一致的深紫黑底色，避免窗口显示时闪白。
		BackgroundColour:         &options.RGBA{R: 12, G: 9, B: 20, A: 255},
		OnStartup:                app.startup,
		OnShutdown:               app.shutdown,
		OnBeforeClose:            app.OnBeforeClose,
		Bind:                     []interface{}{app},
		EnableDefaultContextMenu: false,
		Windows: &windows.Options{
			Theme:                windows.Dark,
			DisablePinchZoom:     true,
			IsZoomControlEnabled: false,
			CustomTheme: &windows.ThemeSettings{
				DarkModeTitleBar:           rgb(19, 15, 30),
				DarkModeTitleBarInactive:   rgb(14, 11, 23),
				DarkModeTitleText:          rgb(247, 243, 251),
				DarkModeTitleTextInactive:  rgb(157, 146, 179),
				DarkModeBorder:             rgb(40, 32, 59),
				DarkModeBorderInactive:     rgb(24, 19, 36),
				LightModeTitleBar:          rgb(19, 15, 30),
				LightModeTitleBarInactive:  rgb(14, 11, 23),
				LightModeTitleText:         rgb(247, 243, 251),
				LightModeTitleTextInactive: rgb(157, 146, 179),
				LightModeBorder:            rgb(40, 32, 59),
				LightModeBorderInactive:    rgb(24, 19, 36),
			},
		},
	})
	if err != nil {
		log.Fatalf("Game Link 启动失败：%v", err)
	}
}

// rgb 返回 Windows 主题 API 使用的 0x00BBGGRR 颜色值。
func rgb(r, g, b uint8) int32 {
	return int32(r) | int32(g)<<8 | int32(b)<<16
}
