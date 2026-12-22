package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
)

// App 是 Wails 绑定的暴露对象：window.go.main.App.<Method> 与下面的导出方法一一对应。
//
// 每个方法只做参数透传与互斥保护；实际行为由 LiveBackend 提供（调用 client.Manager）。
// Wails 会把返回的 error 作为 Promise 拒绝原因传给前端；返回的 DTO 以 JSON（camelCase）传给前端。
type App struct {
	ctx     context.Context
	mu      sync.Mutex
	backend Backend
	initErr error
}

// NewApp 创建桌面应用对象并打开客户端核心（真实模式，无 Mock）。
// 数据目录默认 %APPDATA%\GameLink（由 client.DefaultDataDir 决定），可用 GAMELINK_DATA_DIR 覆盖。
func NewApp() *App {
	backend, err := NewLiveBackend(LiveOptions{DataDir: strings.TrimSpace(os.Getenv(dataDirEnvVar))})
	return &App{backend: backend, initErr: err}
}

// NewAppWithBackend 使用指定后端创建应用对象（测试时注入已配置的 LiveBackend）。
func NewAppWithBackend(backend Backend) *App {
	return &App{backend: backend}
}

// startup 在 Wails 启动时被调用，保存运行时上下文供后续扩展使用。
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// shutdown 在应用退出时被调用：关闭客户端核心，停止全部会话与本地回环监听。
func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.backend != nil {
		_ = a.backend.Close()
	}
}

func (a *App) ready() error {
	if a.initErr != nil {
		return fmt.Errorf("客户端初始化失败：%v", a.initErr)
	}
	if a.backend == nil {
		return errors.New("客户端后端未初始化")
	}
	return nil
}

// GetBootstrap 返回界面启动/刷新所需的完整状态快照。
func (a *App) GetBootstrap() (Bootstrap, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Bootstrap{}, err
	}
	return a.backend.GetBootstrap()
}

// CreateNetwork 使用已保存且已固定指纹的中继服务器创建房主网络：连接中继并生成首枚邀请码。
func (a *App) CreateNetwork(input CreateNetworkInput) (Network, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Network{}, err
	}
	return a.backend.CreateNetwork(input)
}

// AddService 为房主网络添加一条端口映射（在线时立即下发，离线时保存在本地、上线后对账）。
func (a *App) AddService(input AddServiceInput) (Service, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Service{}, err
	}
	return a.backend.AddService(input)
}

// RemoveService 删除房主网络的一条端口映射。
func (a *App) RemoveService(input RemoveServiceInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	return a.backend.RemoveService(input)
}

// SetNetworkEnabled 开启或停止网络；返回更新后的网络快照。
func (a *App) SetNetworkEnabled(input SetNetworkEnabledInput) (Network, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Network{}, err
	}
	return a.backend.SetNetworkEnabled(input)
}

// GenerateInvite 生成新邀请码（新密钥 + 指定有效期），旧邀请码立即失效；要求网络在线。
func (a *App) GenerateInvite(input GenerateInviteInput) (Network, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Network{}, err
	}
	return a.backend.GenerateInvite(input)
}

// KickMember 将指定成员移出房主网络（只吊销该设备，不吊销邀请码）。
func (a *App) KickMember(input KickMemberInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	return a.backend.KickMember(input)
}

// ImportInvite 校验并导入邀请码，由客户端核心完成加入并在 127.77.x.y 建立回环监听。
func (a *App) ImportInvite(input ImportInviteInput) (Network, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Network{}, err
	}
	return a.backend.ImportInvite(input)
}

// SaveServer 新增或编辑中继服务器（地址、备注、建房密钥）；仅返回掩码与指纹状态。
func (a *App) SaveServer(input SaveServerInput) (ServerProfile, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return ServerProfile{}, err
	}
	return a.backend.SaveServer(input)
}

// DeleteServer 删除未被任何房主网络使用的中继服务器配置（同时清除其加密保存的建房密钥）。
func (a *App) DeleteServer(input DeleteServerInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	return a.backend.DeleteServer(input)
}

// ProbeServerFingerprint 对指定服务器执行仅握手的 TOFU 指纹探测（不发送任何凭据）。
func (a *App) ProbeServerFingerprint(input ProbeServerFingerprintInput) (FingerprintResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return FingerprintResult{}, err
	}
	return a.backend.ProbeServerFingerprint(input)
}

// ConfirmServerFingerprint 在用户核对后固定服务器证书指纹（之后指纹变化将被拒绝）。
func (a *App) ConfirmServerFingerprint(input ConfirmServerFingerprintInput) (ServerProfile, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return ServerProfile{}, err
	}
	return a.backend.ConfirmServerFingerprint(input)
}

// UpdatePreferences 更新本机偏好（设备名称、启动时自动连接）。
func (a *App) UpdatePreferences(input UpdatePreferencesInput) (Preferences, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Preferences{}, err
	}
	return a.backend.UpdatePreferences(input)
}

// ClearLogs 清空本机内存运行日志。
func (a *App) ClearLogs() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return err
	}
	return a.backend.ClearLogs()
}

// ResetDemoData 仅用于浏览器预览的 TS Mock；真实模式返回不支持错误。
func (a *App) ResetDemoData() (Bootstrap, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Bootstrap{}, err
	}
	return a.backend.ResetDemoData()
}
