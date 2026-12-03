//go:build !windows

package shell

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestCommandRunsInShell(t *testing.T) {
	out, err := FromName("/bin/sh").Command(`echo "a b" | tr a-z A-Z; exit 3`).Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("want exit code 3, got %v", err)
	}
	if strings.TrimSpace(string(out)) != "A B" {
		t.Errorf("output = %q", out)
	}
}
