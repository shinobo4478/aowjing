//go:build windows

package codefilms

import (
	"os/exec"
	"syscall"
	"unsafe"
)

// On Windows build.sh's children (node, ffmpeg, python, started through Git Bash's own
// process chain) are not reliably found by walking parent ids, so the build is put in a
// Job Object: every process it starts joins the job, and ending the job ends them all.
// The calls go to kernel32 directly (no new dependency).

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW        = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJob      = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject      = kernel32.NewProc("TerminateJobObject")
)

const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x2000
	processSetQuota                   = 0x0100
	processTerminate                  = 0x0001
)

// The Win32 JOBOBJECT_EXTENDED_LIMIT_INFORMATION layout (64-bit field sizes follow uintptr).
type ioCounters struct{ a, b, c, d, e, f uint64 }
type basicLimit struct {
	perProcessUserTimeLimit int64
	perJobUserTimeLimit     int64
	limitFlags              uint32
	minimumWorkingSetSize   uintptr
	maximumWorkingSetSize   uintptr
	activeProcessLimit      uint32
	affinity                uintptr
	priorityClass           uint32
	schedulingClass         uint32
}
type extendedLimit struct {
	basic                 basicLimit
	io                    ioCounters
	processMemoryLimit    uintptr
	jobMemoryLimit        uintptr
	peakProcessMemoryUsed uintptr
	peakJobMemoryUsed     uintptr
}

type procTree struct {
	job syscall.Handle
}

// newTree makes the job (0 handle = could not: then only the shell itself can be killed).
func newTree() *procTree {
	h, _, _ := procCreateJobObjectW.Call(0, 0)
	if h == 0 {
		return &procTree{}
	}
	info := extendedLimit{basic: basicLimit{limitFlags: jobObjectLimitKillOnJobClose}}
	_, _, _ = procSetInformationJobObject.Call(h, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	return &procTree{job: syscall.Handle(h)}
}

func (t *procTree) prepare(cmd *exec.Cmd) {}

// attach puts the started shell in the job; what it starts from then on joins too.
func (t *procTree) attach(cmd *exec.Cmd) {
	if t.job == 0 || cmd.Process == nil {
		return
	}
	p, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(cmd.Process.Pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(p)
	_, _, _ = procAssignProcessToJob.Call(uintptr(t.job), uintptr(p))
}

func (t *procTree) kill(cmd *exec.Cmd) error {
	if t.job != 0 {
		if r, _, _ := procTerminateJobObject.Call(uintptr(t.job), 1); r != 0 {
			return nil
		}
	}
	if cmd.Process != nil {
		return cmd.Process.Kill()
	}
	return nil
}

// close ends whatever the build left running (kill-on-close) and frees the job.
func (t *procTree) close() {
	if t.job != 0 {
		_ = syscall.CloseHandle(t.job)
		t.job = 0
	}
}
