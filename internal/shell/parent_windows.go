//go:build windows

package shell

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// parentNames returns the image names of the parent processes, nearest
// first, at most a few levels up.
func parentNames() []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	type proc struct {
		parent uint32
		name   string
	}
	procs := map[uint32]proc{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		procs[e.ProcessID] = proc{e.ParentProcessID, windows.UTF16ToString(e.ExeFile[:])}
	}

	var names []string
	pid := uint32(os.Getpid())
	for range 4 {
		p, ok := procs[pid]
		if !ok {
			break
		}
		parent, ok := procs[p.parent]
		if !ok {
			break
		}
		names = append(names, parent.name)
		pid = p.parent
	}
	return names
}

// setCmdLine passes the command to cmd.exe as written: Go's argument
// quoting follows the C runtime rules, which cmd.exe does not use.
func setCmdLine(c *exec.Cmd, s Shell, command string) {
	if s.Kind != Cmd {
		return
	}
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: s.Path + ` /S /C "` + command + `"`}
}
