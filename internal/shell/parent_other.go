//go:build !windows

package shell

import "os/exec"

// parentNames is only needed on Windows.
func parentNames() []string { return nil }

func setCmdLine(*exec.Cmd, Shell, string) {}
