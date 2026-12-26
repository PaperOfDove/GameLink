package main

// app_extensions.go：Wails 绑定层对官方扩展管理与虚拟局域网动作的导出方法（window.go.main.App.<Method>）。
// 扩展操作（下载/安装/启用/卸载）可能耗时或触发 UAC，不持有 App.mu，避免阻塞 GetBootstrap 轮询与其他网络操作；
// 状态变化由后端事件循环通过 state-changed（含最新 Bootstrap.Extensions）推送。

import (
	"context"
	"errors"
	"time"
)

// extensionController 是 LiveBackend 实现的扩展管理可选能力（测试夹具无需实现）。
type extensionController interface {
	ExtensionCenterSnapshot() ExtensionCenter
	RefreshExtensions(ctx context.Context) (ExtensionCenter, error)
	InstallExtension(ctx context.Context) (ExtensionCenter, error)
	UpdateExtension(ctx context.Context) (ExtensionCenter, error)
	EnableExtension(ctx context.Context) (ExtensionCenter, error)
	DisableExtension(ctx context.Context) (ExtensionCenter, error)
	UninstallExtension(ctx context.Context) (ExtensionCenter, error)
	CancelExtensionOperation() bool
	ClearExtensionLogs() ExtensionCenter
}

// vlanController 是 LiveBackend 实现的虚拟局域网房间/租约可选能力。
type vlanController interface {
	RefreshVLAN(ctx context.Context, input RefreshVLANInput) (Network, error)
	CreateVLANRoom(ctx context.Context, input SaveVLANRoomInput) (Network, error)
	UpdateVLANRoom(ctx context.Context, input SaveVLANRoomInput) (Network, error)
	DeleteVLANRoom(ctx context.Context, input DeleteVLANRoomInput) (Network, error)
	JoinVLAN(ctx context.Context, input VLANLeaseActionInput) (Network, error)
	RequestVLANLease(ctx context.Context, input VLANLeaseActionInput) (Network, error)
	LeaveVLAN(ctx context.Context, input LeaveVLANInput) (Network, error)
}

const (
	extEnableTimeout    = 5 * time.Minute
	extUninstallTimeout = 5 * time.Minute
	extDisableTimeout   = 30 * time.Second
)

func (a *App) extensionBackend() (extensionController, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return nil, err
	}
	ctrl, ok := a.backend.(extensionController)
	if !ok {
		return nil, errors.New("当前后端不支持扩展管理。")
	}
	return ctrl, nil
}

// GetExtensionCenter 返回扩展中心最新快照（不触网）。
func (a *App) GetExtensionCenter() (ExtensionCenter, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return ExtensionCenter{}, err
	}
	return ctrl.ExtensionCenterSnapshot(), nil
}

// RefreshExtensions 在线获取并验签官方清单（用户打开扩展页或点击刷新时调用）。
func (a *App) RefreshExtensions() (ExtensionCenter, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return ExtensionCenter{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), extRefreshTimeout)
	defer cancel()
	return ctrl.RefreshExtensions(ctx)
}

func (a *App) InstallExtension() (ExtensionCenter, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return ExtensionCenter{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), extInstallTimeout)
	defer cancel()
	return ctrl.InstallExtension(ctx)
}

func (a *App) UpdateExtension() (ExtensionCenter, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return ExtensionCenter{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), extInstallTimeout)
	defer cancel()
	return ctrl.UpdateExtension(ctx)
}

func (a *App) EnableExtension() (ExtensionCenter, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return ExtensionCenter{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), extEnableTimeout)
	defer cancel()
	return ctrl.EnableExtension(ctx)
}

func (a *App) DisableExtension() (ExtensionCenter, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return ExtensionCenter{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), extDisableTimeout)
	defer cancel()
	return ctrl.DisableExtension(ctx)
}

func (a *App) UninstallExtension() (ExtensionCenter, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return ExtensionCenter{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), extUninstallTimeout)
	defer cancel()
	return ctrl.UninstallExtension(ctx)
}

// CancelExtensionOperation 取消正在进行的下载/安装/更新（如用户点击取消）；返回是否取消了活动操作。
func (a *App) CancelExtensionOperation() (bool, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return false, err
	}
	return ctrl.CancelExtensionOperation(), nil
}

func (a *App) ClearExtensionLogs() (ExtensionCenter, error) {
	ctrl, err := a.extensionBackend()
	if err != nil {
		return ExtensionCenter{}, err
	}
	return ctrl.ClearExtensionLogs(), nil
}

/* ------------------------------ 虚拟局域网 ------------------------------ */

func (a *App) withVLAN(fn func(ctx context.Context, ctrl vlanController) (Network, error)) (Network, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return Network{}, err
	}
	ctrl, ok := a.backend.(vlanController)
	if !ok {
		return Network{}, errors.New("当前后端不支持虚拟局域网。")
	}
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	return fn(ctx, ctrl)
}

func (a *App) RefreshVLAN(input RefreshVLANInput) (Network, error) {
	return a.withVLAN(func(ctx context.Context, ctrl vlanController) (Network, error) {
		return ctrl.RefreshVLAN(ctx, input)
	})
}

func (a *App) CreateVLANRoom(input SaveVLANRoomInput) (Network, error) {
	return a.withVLAN(func(ctx context.Context, ctrl vlanController) (Network, error) {
		return ctrl.CreateVLANRoom(ctx, input)
	})
}

func (a *App) UpdateVLANRoom(input SaveVLANRoomInput) (Network, error) {
	return a.withVLAN(func(ctx context.Context, ctrl vlanController) (Network, error) {
		return ctrl.UpdateVLANRoom(ctx, input)
	})
}

func (a *App) DeleteVLANRoom(input DeleteVLANRoomInput) (Network, error) {
	return a.withVLAN(func(ctx context.Context, ctrl vlanController) (Network, error) {
		return ctrl.DeleteVLANRoom(ctx, input)
	})
}

func (a *App) JoinVLAN(input VLANLeaseActionInput) (Network, error) {
	return a.withVLAN(func(ctx context.Context, ctrl vlanController) (Network, error) {
		return ctrl.JoinVLAN(ctx, input)
	})
}

func (a *App) RequestVLANLease(input VLANLeaseActionInput) (Network, error) {
	return a.withVLAN(func(ctx context.Context, ctrl vlanController) (Network, error) {
		return ctrl.RequestVLANLease(ctx, input)
	})
}

func (a *App) LeaveVLAN(input LeaveVLANInput) (Network, error) {
	return a.withVLAN(func(ctx context.Context, ctrl vlanController) (Network, error) {
		return ctrl.LeaveVLAN(ctx, input)
	})
}
