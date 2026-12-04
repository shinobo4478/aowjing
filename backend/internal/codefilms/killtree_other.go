//go:build !windows

package codefilms

import (
	"os/exec"
	"syscall"
)

// procTree: build.sh runs in its own process group, so everything it started can be stopped.
type procTree struct{ pid int }

func newTree() *procTree { return &procTree{} }

func (t *procTree) prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func (t *procTree) attach(cmd *exec.Cmd) {
	if cmd.Process != nil {
		t.pid = cmd.Process.Pid
	}
}

func (t *procTree) kill(cmd *exec.Cmd) error {
	if t.pid == 0 {
		return nil
	}
	// A negative pid is the whole process group.
	if err := syscall.Kill(-t.pid, syscall.SIGKILL); err != nil && cmd.Process != nil {
		return cmd.Process.Kill()
	}
	return nil
}

func (t *procTree) close() {}
