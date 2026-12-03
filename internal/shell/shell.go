// Package shell works out which shell the user types commands in, so
// suggestions use its syntax and run in it.
package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Kind is a family of shells that share syntax.
type Kind int

const (
	POSIX             Kind = iota // sh, bash, zsh, fish, …
	PowerShell                    // PowerShell 7+ (pwsh)
	WindowsPowerShell             // Windows PowerShell 5 (powershell.exe)
	Cmd                           // cmd.exe
)

// Shell is the shell commands are suggested for and run in.
type Shell struct {
	Name string // shown to the model, e.g. "zsh" or "pwsh"
	Kind Kind
	Path string // program to start; for POSIX shells the full path when known
}

// IsPowerShell reports whether s is any PowerShell.
func (s Shell) IsPowerShell() bool { return s.Kind == PowerShell || s.Kind == WindowsPowerShell }

// Joiner is the operator that runs a second command after the first
// succeeds. Windows PowerShell 5 has no &&, so it gets ;.
func (s Shell) Joiner() string {
	if s.Kind == WindowsPowerShell {
		return ";"
	}
	return "&&"
}

// Args returns the program and arguments that run command in s.
func (s Shell) Args(command string) []string {
	switch s.Kind {
	case PowerShell, WindowsPowerShell:
		return []string{s.Path, "-NoProfile", "-Command", command}
	case Cmd:
		return []string{s.Path, "/S", "/C", command}
	default:
		return []string{s.Path, "-c", command}
	}
}

// Command returns an exec.Cmd that runs command in s.
func (s Shell) Command(command string) *exec.Cmd {
	a := s.Args(command)
	c := exec.Command(a[0], a[1:]...)
	setCmdLine(c, s, command)
	return c
}

var current = sync.OnceValue(func() Shell {
	return detect(runtime.GOOS, os.Getenv, parentNames)
})

// Current returns the user's shell. It is worked out once per run.
func Current() Shell { return current() }

// FromName maps a shell name or path (as in $SHELL or HOW_SHELL) to a Shell.
func FromName(name string) Shell {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(name, `\`, "/")))
	base = strings.TrimSuffix(base, ".exe")
	switch base {
	case "pwsh":
		return Shell{Name: "pwsh", Kind: PowerShell, Path: "pwsh"}
	case "powershell":
		return Shell{Name: "powershell", Kind: WindowsPowerShell, Path: "powershell"}
	case "cmd":
		return Shell{Name: "cmd", Kind: Cmd, Path: "cmd"}
	}
	path := name
	if !strings.ContainsAny(name, `/\`) {
		path = base
	}
	return Shell{Name: base, Kind: POSIX, Path: path}
}

// known reports whether name (a process image like "pwsh.exe") is a shell.
func known(name string) bool {
	switch strings.TrimSuffix(strings.ToLower(name), ".exe") {
	case "pwsh", "powershell", "cmd", "bash", "zsh", "sh", "fish", "dash", "ksh", "nu":
		return true
	}
	return false
}

// detect works out the shell. HOW_SHELL always wins. On Windows the closest
// parent process that is a shell decides, then $SHELL (Git Bash, MSYS),
// then PSModulePath, and otherwise cmd. Elsewhere $SHELL decides, with sh
// as the fallback.
func detect(goos string, getenv func(string) string, parents func() []string) Shell {
	if s := strings.TrimSpace(getenv("HOW_SHELL")); s != "" {
		return FromName(s)
	}
	if goos != "windows" {
		if s := getenv("SHELL"); s != "" {
			return FromName(s)
		}
		return Shell{Name: "sh", Kind: POSIX, Path: "/bin/sh"}
	}
	for _, p := range parents() {
		if known(p) {
			return FromName(p)
		}
	}
	if s := getenv("SHELL"); s != "" {
		return FromName(s)
	}
	// PowerShell adds the user's module folder to PSModulePath for its own
	// session; the system-wide value only names the Program Files folders.
	switch mp := strings.ToLower(getenv("PSModulePath")); {
	case strings.Contains(mp, `documents\powershell\modules`):
		return FromName("pwsh")
	case strings.Contains(mp, `documents\windowspowershell\modules`):
		return FromName("powershell")
	}
	return FromName("cmd")
}
