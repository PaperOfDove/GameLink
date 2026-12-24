// Package shell 提供桌面外壳（托盘 / 关闭行为 / 本机偏好）与 Wails 无关的纯 Go 状态机，
// 可在没有桌面窗口的单元测试中验证；真正的 Win32 托盘与 Wails 钩子接入位于 main 包。
package shell

import (
	"errors"
	"sync"
)

// CloseBehavior 是“关闭主窗口时”的本机偏好。
type CloseBehavior string

const (
	// CloseAsk 每次询问：X 关闭弹出询问框（默认）。
	CloseAsk CloseBehavior = "ask"
	// CloseTray 最小化到托盘：隐藏主窗口并保持后台运行。
	CloseTray CloseBehavior = "tray"
	// CloseQuit 直接退出：立即真实退出客户端。
	CloseQuit CloseBehavior = "quit"
)

// ValidCloseBehavior 报告 b 是否为支持的关闭偏好。
func ValidCloseBehavior(b CloseBehavior) bool {
	return b == CloseAsk || b == CloseTray || b == CloseQuit
}

// NormalizeCloseBehavior 把未知/空值归一为默认值 CloseAsk。
func NormalizeCloseBehavior(b CloseBehavior) CloseBehavior {
	if ValidCloseBehavior(b) {
		return b
	}
	return CloseAsk
}

// CloseAction 是关闭询问弹窗中用户作出的选择。
type CloseAction string

const (
	ActionTray CloseAction = "tray"
	ActionQuit CloseAction = "quit"
)

// ValidCloseAction 报告 action 是否为合法选择。
func ValidCloseAction(action CloseAction) bool {
	return action == ActionTray || action == ActionQuit
}

// Decision 是窗口收到关闭请求（X / Alt+F4 / 任务栏关闭 / runtime.Quit）时的处理决定。
type Decision string

const (
	// DecisionAsk 阻止本次关闭并弹出询问框。
	DecisionAsk Decision = "ask"
	// DecisionHideTray 隐藏主窗口到托盘并阻止关闭（进程、连接与隧道保持运行）。
	DecisionHideTray Decision = "hide-tray"
	// DecisionAllowClose 允许 Wails 真正关闭窗口并退出应用。
	DecisionAllowClose Decision = "allow-close"
)

// ErrInvalidCloseAction 表示关闭询问选择既不是 tray 也不是 quit。
var ErrInvalidCloseAction = errors.New("shell: invalid close action")

// CloseController 是关闭行为状态机（并发安全，无平台依赖）：
//
//	HandleWindowClose():
//	  - 已请求真实退出（托盘退出 / 直接退出 / 弹窗“关闭客户端”）→ AllowClose；
//	  - 已收到 OS 关机/注销通知（WM_QUERYENDSESSION / WM_ENDSESSION）→ AllowClose；
//	  - 偏好 ask  → Ask（由外壳弹询问框并阻止关闭）；
//	  - 偏好 tray → HideTray（由外壳隐藏窗口并阻止关闭）；
//	  - 偏好 quit → 记为真实退出并 AllowClose。
//
// 注意 Wails v2 的 OnBeforeClose 语义：返回 true 表示“阻止关闭”；runtime.Quit 也会再次
// 经过 OnBeforeClose，因此真实退出必须先经 RequestQuit / ResolveAsk(quit) 置位，再返回 false。
type CloseController struct {
	mu           sync.Mutex
	behavior     CloseBehavior
	explicitQuit bool
	osEnding     bool
}

// NewCloseController 创建状态机；未知初始值归一为 CloseAsk（默认每次询问）。
func NewCloseController(initial CloseBehavior) *CloseController {
	return &CloseController{behavior: NormalizeCloseBehavior(initial)}
}

// Behavior 返回当前关闭偏好。
func (c *CloseController) Behavior() CloseBehavior {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.behavior
}

// SetBehavior 校验并更新关闭偏好（仅影响之后到达的关闭请求，不会立即退出）。
func (c *CloseController) SetBehavior(next CloseBehavior) error {
	if !ValidCloseBehavior(next) {
		return errors.New("shell: invalid close behavior")
	}
	c.mu.Lock()
	c.behavior = next
	c.mu.Unlock()
	return nil
}

// RequestQuit 标记用户显式请求真实退出（托盘“退出 Game Link”、直接退出等）。
// 之后由外壳调用 Wails 的退出流程；OnBeforeClose 将放行。
func (c *CloseController) RequestQuit() {
	c.mu.Lock()
	c.explicitQuit = true
	c.mu.Unlock()
}

// OnOSShutdown 标记操作系统正在关机/注销：窗口关闭请求一律直接放行，不再拦截为托盘或询问。
func (c *CloseController) OnOSShutdown() {
	c.mu.Lock()
	c.osEnding = true
	c.mu.Unlock()
}

// OSShutdownNotified 报告是否已收到 OS 关机通知。
func (c *CloseController) OSShutdownNotified() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.osEnding
}

// ExplicitQuit 报告是否已进入显式退出流程。
func (c *CloseController) ExplicitQuit() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.explicitQuit
}

// HandleWindowClose 处理一次关闭请求并返回决定。
func (c *CloseController) HandleWindowClose() Decision {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.explicitQuit || c.osEnding {
		return DecisionAllowClose
	}
	switch c.behavior {
	case CloseTray:
		return DecisionHideTray
	case CloseQuit:
		c.explicitQuit = true
		return DecisionAllowClose
	default:
		return DecisionAsk
	}
}

// ResolveAsk 应用询问弹窗中的选择：action=quit 置位真实退出；remember=true 时把本次选择
// 记住为后续关闭偏好（tray→最小化到托盘，quit→直接退出）；未记住则偏好保持不变。
// 返回后续应执行的决定（HideTray 或 AllowClose）。
func (c *CloseController) ResolveAsk(action CloseAction, remember bool) (Decision, error) {
	if !ValidCloseAction(action) {
		return "", ErrInvalidCloseAction
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var decision Decision
	switch action {
	case ActionTray:
		decision = DecisionHideTray
	case ActionQuit:
		c.explicitQuit = true
		decision = DecisionAllowClose
	}
	if remember {
		if action == ActionTray {
			c.behavior = CloseTray
		} else {
			c.behavior = CloseQuit
		}
	}
	return decision, nil
}
