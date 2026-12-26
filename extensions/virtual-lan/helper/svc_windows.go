//go:build windows

package vlanhelper

import (
	"context"

	"golang.org/x/sys/windows/svc"
)

// Win32 power event types delivered through SERVICE_CONTROL_POWEREVENT.
const (
	pbtAPMResumeCritical  = 0x0003
	pbtAPMSuspend         = 0x0004
	pbtAPMResumeSuspend   = 0x0007
	pbtAPMResumeAutomatic = 0x0012
)

const serviceAccepts = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPowerEvent | svc.AcceptParamChange

// vlanService implements svc.Handler. It starts the engine (after a best-effort
// orphan cleanup), reports Running, routes Stop/Shutdown to cancellation and
// turns sleep/wake power notifications into asynchronous lease recovery
// signals. The engine emits a state event after restoring adapter/IP/rules so
// the desktop core can renegotiate the lease with enable/update_lease.
type vlanService struct {
	engine   *Engine
	listener Listener
	logf     func(format string, args ...any)
}

func (s *vlanService) Execute(args []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	s.logf("service starting (helper_version=%s)", s.engine.HelperVersion())
	changes <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		if err := s.engine.CleanupOrphans(ctx); err != nil {
			s.logf("startup orphan cleanup warning: %v", err)
		}
		monitorCtx, monitorCancel := context.WithCancel(ctx)
		defer monitorCancel()
		go s.engine.Monitor(monitorCtx)
		errCh <- s.engine.Serve(ctx, s.listener)
	}()
	changes <- svc.Status{State: svc.Running, Accepts: serviceAccepts}
	for {
		select {
		case err := <-errCh:
			if err != nil {
				s.logf("helper engine stopped unexpectedly: %v", err)
				return false, 1
			}
			return false, 0
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				changes <- svc.Status{State: svc.Running, Accepts: serviceAccepts}
			case svc.Stop, svc.Shutdown:
				s.logf("service stop requested (control=%d)", c.Cmd)
				changes <- svc.Status{State: svc.StopPending}
				cancel()
				if err := <-errCh; err != nil {
					s.logf("helper engine shutdown error: %v", err)
				}
				changes <- svc.Status{State: svc.Stopped}
				s.logf("service stopped")
				return false, 0
			case svc.PowerEvent:
				switch c.EventType {
				case pbtAPMSuspend:
					s.logf("system suspending; virtual LAN forwarding remains managed by the engine")
				case pbtAPMResumeAutomatic, pbtAPMResumeSuspend, pbtAPMResumeCritical:
					s.logf("system resumed (event=0x%x); requesting virtual LAN recovery", c.EventType)
					s.engine.NotifyResume("power_resume")
				}
			case svc.ParamChange:
				changes <- svc.Status{State: svc.Running, Accepts: serviceAccepts}
			}
		}
	}
}
