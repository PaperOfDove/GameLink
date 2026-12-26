package main

// live_extensions.go：LiveBackend 的官方扩展管理与虚拟局域网（房间/租约）绑定实现。
// 业务/权限/协议均由客户端核心与服务端强制；桌面只负责清单验签/下载/原子安装、helper 编排与 DTO 映射。

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/game-link/game-link/client"
	"github.com/game-link/game-link/pkg/extmanifest"
)

// ExtServiceOptions 允许测试/集成注入 HTTP 传输、清单验签公钥与 fake helper 运行时；生产 NewApp 使用默认零值。
type ExtServiceOptions struct {
	Runtime       helperRuntime
	HTTPClient    *http.Client
	Verify        func([]byte) (*extmanifest.VerifiedManifest, error)
	Now           func() time.Time
	ManifestURL   string // 仅测试注入；生产固定 extmanifest.OfficialManifestURL
	DownloadDelay func(context.Context) error
}

type extensionService struct {
	mgr  *extManager
	orch *vlanOrchestrator
}

// initExtensions 装配扩展管理器与 helper 编排（不主动访问网络、不触发 UAC）。
func (b *LiveBackend) initExtensions(opts *ExtServiceOptions) {
	if opts == nil {
		opts = &ExtServiceOptions{}
	}
	rt := opts.Runtime
	if rt == nil {
		rt = newPlatformHelperRuntime()
	}
	mopts := ExtManagerOptions{
		DataDir:       b.dataDir,
		ClientVersion: appVersion,
		HTTPClient:    opts.HTTPClient,
		Verify:        opts.Verify,
		Now:           opts.Now,
		manifestURL:   opts.ManifestURL,
		downloadDelay: opts.DownloadDelay,
		OnChange:      b.emitExtensionsChanged,
	}
	mgr := newExtManager(mopts, rt)
	orch := newVLANOrchestrator(mgr, rt, b.vlanStatuses, func(networkID string, packet []byte) error {
		return b.mgr.SendVLANPacket(networkID, packet)
	})
	mgr.orch = orch
	b.ext = &extensionService{mgr: mgr, orch: orch}
	if err := b.mgr.SetVLANPacketHandler(func(pkt client.VLANPacket) {
		orch.HandleInboundPacket(pkt)
	}); err != nil {
		mgr.addLog("warn", "client", "注册虚拟局域网接收回调失败："+err.Error())
	}
}

// vlanStatuses 返回客户端核心缓存的全部网络 VLAN 状态（只读，用于 helper 期望租约与扩展页服务端支持判断）。
func (b *LiveBackend) vlanStatuses() []client.VLANStatus {
	if b == nil || b.mgr == nil {
		return nil
	}
	statuses := b.mgr.Statuses()
	out := make([]client.VLANStatus, 0, len(statuses))
	for i := range statuses {
		if statuses[i].VLAN != nil {
			out = append(out, *statuses[i].VLAN)
		}
	}
	return out
}

// emitExtensionsChanged 在扩展/helper 状态变化时把最新 Bootstrap（含 extensions）以 state-changed 事件推送给前端。
// 注意：调用方不得持有 extManager/vlanOrchestrator 互斥锁，也不得持有 b.mu。
func (b *LiveBackend) emitExtensionsChanged() {
	if b == nil {
		return
	}
	b.mu.Lock()
	if b.closed || b.ext == nil {
		b.mu.Unlock()
		return
	}
	boot := b.snapshotLocked()
	sink := b.sink
	b.mu.Unlock()
	if sink != nil {
		sink(DesktopEvent{Type: stateEventType, Boot: &boot})
	}
}

func (b *LiveBackend) extCenter() ExtensionCenter {
	if b == nil || b.ext == nil {
		return ExtensionCenter{
			PlatformSupported: false,
			ManifestStatus:    "idle",
			ServerSupport:     "unknown",
			Stage:             "idle",
			Logs:              []ExtensionLog{},
			Helper:            HelperStatus{State: "unknown"},
		}
	}
	return b.ext.mgr.Center()
}

/* ------------------------------ 扩展管理（App 绑定） ------------------------------ */

func (b *LiveBackend) requireExt() (*extensionService, error) {
	if b == nil || b.ext == nil {
		return nil, errors.New("扩展管理未初始化")
	}
	return b.ext, nil
}

// ExtensionCenterSnapshot 返回当前扩展中心快照（不触网）。
func (b *LiveBackend) ExtensionCenterSnapshot() ExtensionCenter { return b.extCenter() }

// RefreshExtensions 仅在用户打开扩展页/点击刷新时在线获取并验签官方清单。
func (b *LiveBackend) RefreshExtensions(ctx context.Context) (ExtensionCenter, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ext, err := b.requireExt()
	if err != nil {
		return b.extCenter(), err
	}
	err = ext.mgr.RefreshExtensions(ctx)
	return ext.mgr.Center(), err
}

// InstallExtension 手动安装：在线验签清单 → 校验兼容 → 下载官方资产 → 校验哈希/zip → 原子安装到用户扩展目录。
func (b *LiveBackend) InstallExtension(ctx context.Context) (ExtensionCenter, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ext, err := b.requireExt()
	if err != nil {
		return b.extCenter(), err
	}
	err = ext.mgr.installOrUpdate(ctx, false)
	return ext.mgr.Center(), err
}

// UpdateExtension 手动更新（仅当清单版本更高且扩展未启用/未占用）。
func (b *LiveBackend) UpdateExtension(ctx context.Context) (ExtensionCenter, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ext, err := b.requireExt()
	if err != nil {
		return b.extCenter(), err
	}
	err = ext.mgr.installOrUpdate(ctx, true)
	return ext.mgr.Center(), err
}

func (b *LiveBackend) EnableExtension(ctx context.Context) (ExtensionCenter, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ext, err := b.requireExt()
	if err != nil {
		return b.extCenter(), err
	}
	err = ext.orch.EnableUser(ctx)
	return ext.mgr.Center(), err
}

func (b *LiveBackend) DisableExtension(ctx context.Context) (ExtensionCenter, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ext, err := b.requireExt()
	if err != nil {
		return b.extCenter(), err
	}
	err = ext.orch.DisableUser(ctx)
	return ext.mgr.Center(), err
}

func (b *LiveBackend) UninstallExtension(ctx context.Context) (ExtensionCenter, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ext, err := b.requireExt()
	if err != nil {
		return b.extCenter(), err
	}
	err = ext.orch.UninstallUser(ctx)
	return ext.mgr.Center(), err
}

func (b *LiveBackend) CancelExtensionOperation() bool {
	ext, err := b.requireExt()
	if err != nil {
		return false
	}
	return ext.mgr.CancelCurrentOperation()
}

func (b *LiveBackend) ClearExtensionLogs() ExtensionCenter {
	if ext, err := b.requireExt(); err == nil {
		ext.mgr.clearLogs()
		return ext.mgr.Center()
	}
	return b.extCenter()
}

/* ------------------------------ 虚拟局域网房间/租约（App 绑定） ------------------------------ */

func (b *LiveBackend) vlanActionDone(networkID, action string, err error) (Network, error) {
	if err != nil {
		localized := localizeClientError(err)
		b.addLog("warn", networkID, action+"失败："+localized.Error())
		return Network{}, localized
	}
	if b.ext != nil {
		b.ext.orch.TriggerReconcile()
	}
	net, nerr := b.currentNetwork(networkID)
	if nerr != nil {
		return Network{}, nerr
	}
	return net, nil
}

func (b *LiveBackend) RefreshVLAN(ctx context.Context, input RefreshVLANInput) (Network, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := b.mgr.RefreshVLAN(ctx, input.NetworkID)
	return b.vlanActionDone(input.NetworkID, "刷新虚拟局域网", err)
}

func (b *LiveBackend) CreateVLANRoom(ctx context.Context, input SaveVLANRoomInput) (Network, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := b.mgr.CreateVLANRoom(ctx, input.NetworkID, client.VLANRoomInput{
		Name: input.Name, Subnet: input.Subnet, PoolStart: input.PoolStart, PoolEnd: input.PoolEnd,
		StaticStart: input.StaticStart, StaticEnd: input.StaticEnd,
	})
	return b.vlanActionDone(input.NetworkID, "创建房间", err)
}

func (b *LiveBackend) UpdateVLANRoom(ctx context.Context, input SaveVLANRoomInput) (Network, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := b.mgr.UpdateVLANRoom(ctx, input.NetworkID, input.RoomID, client.VLANRoomInput{
		Name: input.Name, Subnet: input.Subnet, PoolStart: input.PoolStart, PoolEnd: input.PoolEnd,
		StaticStart: input.StaticStart, StaticEnd: input.StaticEnd,
	})
	return b.vlanActionDone(input.NetworkID, "更新房间", err)
}

func (b *LiveBackend) DeleteVLANRoom(ctx context.Context, input DeleteVLANRoomInput) (Network, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := b.mgr.DeleteVLANRoom(ctx, input.NetworkID, input.RoomID)
	return b.vlanActionDone(input.NetworkID, "删除房间", err)
}

func (b *LiveBackend) JoinVLAN(ctx context.Context, input VLANLeaseActionInput) (Network, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := b.mgr.JoinVLAN(ctx, input.NetworkID, input.RoomID, client.VLANJoinOptions{Mode: input.Mode, RequestedIP: input.RequestedIP})
	return b.vlanActionDone(input.NetworkID, "加入房间", err)
}

func (b *LiveBackend) RequestVLANLease(ctx context.Context, input VLANLeaseActionInput) (Network, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := b.mgr.RequestVLANLease(ctx, input.NetworkID, input.RoomID, client.VLANLeaseOptions{Mode: input.Mode, RequestedIP: input.RequestedIP})
	return b.vlanActionDone(input.NetworkID, "变更租约", err)
}

func (b *LiveBackend) LeaveVLAN(ctx context.Context, input LeaveVLANInput) (Network, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := b.mgr.LeaveVLAN(ctx, input.NetworkID, input.RoomID)
	return b.vlanActionDone(input.NetworkID, "离开房间", err)
}

// 编译期断言：LiveBackend 实现扩展/虚拟局域网绑定所需可选接口。
var (
	_ extensionController = (*LiveBackend)(nil)
	_ vlanController      = (*LiveBackend)(nil)
)
