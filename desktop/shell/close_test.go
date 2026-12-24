package shell

import (
	"errors"
	"testing"
)

func TestCloseControllerDefaultsToAsk(t *testing.T) {
	for _, initial := range []CloseBehavior{CloseAsk, CloseTray, CloseQuit, "", "bogus"} {
		c := NewCloseController(initial)
		want := NormalizeCloseBehavior(initial)
		if got := c.Behavior(); got != want {
			t.Fatalf("initial=%q: Behavior()=%q want %q", initial, got, want)
		}
	}
	c := NewCloseController("")
	if c.Behavior() != CloseAsk {
		t.Fatalf("zero initial behavior must default to ask, got %q", c.Behavior())
	}
	if c.ExplicitQuit() || c.OSShutdownNotified() {
		t.Fatal("new controller must not be quitting or OS-ending")
	}
	if got := c.HandleWindowClose(); got != DecisionAsk {
		t.Fatalf("default X close decision = %q, want ask", got)
	}
}

func TestCloseControllerAskFlow(t *testing.T) {
	c := NewCloseController(CloseAsk)

	// 未勾选“不再询问”：选择最小化到托盘 → HideTray，偏好仍为 ask，下次继续弹。
	decision, err := c.ResolveAsk(ActionTray, false)
	if err != nil || decision != DecisionHideTray {
		t.Fatalf("ResolveAsk(tray,false) = %q,%v; want hide-tray,nil", decision, err)
	}
	if c.Behavior() != CloseAsk {
		t.Fatalf("behavior changed without remember: %q", c.Behavior())
	}
	if c.ExplicitQuit() {
		t.Fatal("tray action must not mark explicit quit")
	}
	if got := c.HandleWindowClose(); got != DecisionAsk {
		t.Fatalf("next X close must ask again, got %q", got)
	}

	// 勾选“不再询问” + 关闭客户端 → 记住本次选择为 quit，并进入真实退出流程。
	decision, err = c.ResolveAsk(ActionQuit, true)
	if err != nil || decision != DecisionAllowClose {
		t.Fatalf("ResolveAsk(quit,true) = %q,%v; want allow-close,nil", decision, err)
	}
	if c.Behavior() != CloseQuit {
		t.Fatalf("remembered quit not persisted to controller: %q", c.Behavior())
	}
	if !c.ExplicitQuit() {
		t.Fatal("quit action must mark explicit quit")
	}
	// runtime.Quit 再次经过 OnBeforeClose：必须放行。
	if got := c.HandleWindowClose(); got != DecisionAllowClose {
		t.Fatalf("HandleWindowClose after explicit quit = %q, want allow-close", got)
	}
}

func TestCloseControllerRememberTray(t *testing.T) {
	c := NewCloseController(CloseAsk)
	decision, err := c.ResolveAsk(ActionTray, true)
	if err != nil || decision != DecisionHideTray {
		t.Fatalf("ResolveAsk(tray,true) = %q,%v", decision, err)
	}
	if c.Behavior() != CloseTray {
		t.Fatalf("behavior = %q, want tray", c.Behavior())
	}
	if c.ExplicitQuit() {
		t.Fatal("remembered tray must not be explicit quit")
	}
	// 之后 X 关闭：按偏好直接隐藏到托盘，不弹询问框也不退出。
	for i := 0; i < 3; i++ {
		if got := c.HandleWindowClose(); got != DecisionHideTray {
			t.Fatalf("close #%d = %q, want hide-tray", i+1, got)
		}
	}
	if c.ExplicitQuit() {
		t.Fatal("hide-tray must never become quit")
	}
}

func TestCloseControllerSetBehavior(t *testing.T) {
	c := NewCloseController(CloseAsk)
	if err := c.SetBehavior(CloseTray); err != nil {
		t.Fatalf("SetBehavior(tray): %v", err)
	}
	if got := c.HandleWindowClose(); got != DecisionHideTray {
		t.Fatalf("with tray preference = %q, want hide-tray", got)
	}
	if c.ExplicitQuit() {
		t.Fatal("preference tray must not quit")
	}
	if err := c.SetBehavior(CloseQuit); err != nil {
		t.Fatalf("SetBehavior(quit): %v", err)
	}
	// 偏好 quit：X 关闭直接退出（记为显式退出并放行）。
	if got := c.HandleWindowClose(); got != DecisionAllowClose {
		t.Fatalf("with quit preference = %q, want allow-close", got)
	}
	if !c.ExplicitQuit() {
		t.Fatal("quit preference must mark explicit quit when close handled")
	}
	// 切回“每次询问”后：显式退出标志不影响新窗口（已退出）；新建 controller 验证恢复询问。
	c2 := NewCloseController(CloseAsk)
	if got := c2.HandleWindowClose(); got != DecisionAsk {
		t.Fatalf("ask preference = %q, want ask", got)
	}
	for _, invalid := range []CloseBehavior{"", "close", "Tray", "ASK"} {
		if err := c2.SetBehavior(invalid); err == nil {
			t.Fatalf("SetBehavior(%q) must fail", invalid)
		}
		if c2.Behavior() != CloseAsk {
			t.Fatalf("invalid SetBehavior changed behavior to %q", c2.Behavior())
		}
	}
}

func TestCloseControllerTrayExitAndOSShutdown(t *testing.T) {
	// 偏好为“每次询问”时，托盘菜单“退出 Game Link”直接真实退出、不二次确认。
	c := NewCloseController(CloseAsk)
	c.RequestQuit()
	if !c.ExplicitQuit() {
		t.Fatal("RequestQuit must mark explicit quit")
	}
	if got := c.HandleWindowClose(); got != DecisionAllowClose {
		t.Fatalf("tray exit with ask preference = %q, want allow-close (no confirm)", got)
	}

	// 偏好为“最小化到托盘”时，OS 关机/注销通知到达后关闭请求一律放行。
	for _, behavior := range []CloseBehavior{CloseAsk, CloseTray, CloseQuit} {
		c := NewCloseController(behavior)
		c.OnOSShutdown()
		if !c.OSShutdownNotified() {
			t.Fatal("OSShutdownNotified must be true")
		}
		if got := c.HandleWindowClose(); got != DecisionAllowClose {
			t.Fatalf("behavior=%q: OS shutdown close = %q, want allow-close", behavior, got)
		}
	}

	// 非法 ResolveAsk 选择不改变任何状态。
	c = NewCloseController(CloseAsk)
	if _, err := c.ResolveAsk(CloseAction("minimize"), true); !errors.Is(err, ErrInvalidCloseAction) {
		t.Fatalf("ResolveAsk(invalid) err = %v, want ErrInvalidCloseAction", err)
	}
	if c.Behavior() != CloseAsk || c.ExplicitQuit() {
		t.Fatal("invalid resolve must not mutate state")
	}
}
