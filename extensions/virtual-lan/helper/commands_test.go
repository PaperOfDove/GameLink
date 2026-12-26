package vlanhelper

import (
	"context"
	"sync"
	"testing"
)

// fakeExec records commands and optionally scripts failures per call index.
type fakeExec struct {
	mu      sync.Mutex
	cmds    []Command
	handler func(index int, cmd Command) (CommandResult, error)
}

func (f *fakeExec) Run(ctx context.Context, cmd Command) (CommandResult, error) {
	f.mu.Lock()
	idx := len(f.cmds)
	cp := Command{Name: cmd.Name, Args: append([]string(nil), cmd.Args...), Description: cmd.Description}
	f.cmds = append(f.cmds, cp)
	h := f.handler
	f.mu.Unlock()
	if h != nil {
		return h(idx, cp)
	}
	return CommandResult{}, nil
}

func (f *fakeExec) snapshot() []Command {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Command, len(f.cmds))
	copy(out, f.cmds)
	return out
}

func (f *fakeExec) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.cmds)
}

func lastCommandLine(cmd Command) string {
	return formatArgs(cmd)
}

func TestFakeExecImplementsInterface(t *testing.T) {
	var _ CommandExecutor = (*fakeExec)(nil)
}
