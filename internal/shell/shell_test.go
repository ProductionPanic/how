package shell

import (
	"reflect"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func parents(names ...string) func() []string {
	return func() []string { return names }
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		env     map[string]string
		parents []string
		want    string
		kind    Kind
	}{
		{"unix uses SHELL", "darwin", map[string]string{"SHELL": "/bin/zsh"}, nil, "zsh", POSIX},
		{"unix fallback", "linux", nil, nil, "sh", POSIX},
		{"HOW_SHELL wins on unix", "darwin", map[string]string{"SHELL": "/bin/zsh", "HOW_SHELL": "pwsh"}, nil, "pwsh", PowerShell},
		{"HOW_SHELL wins on windows", "windows", map[string]string{"HOW_SHELL": "cmd"}, []string{"pwsh.exe"}, "cmd", Cmd},
		{"windows parent pwsh", "windows", nil, []string{"pwsh.exe"}, "pwsh", PowerShell},
		{"windows parent powershell", "windows", nil, []string{"PowerShell.exe"}, "powershell", WindowsPowerShell},
		{"windows parent cmd", "windows", nil, []string{"cmd.exe"}, "cmd", Cmd},
		{"windows skips non-shell parents", "windows", nil, []string{"go.exe", "bash.exe"}, "bash", POSIX},
		{"windows parent beats SHELL", "windows", map[string]string{"SHELL": "/usr/bin/bash"}, []string{"pwsh.exe"}, "pwsh", PowerShell},
		{"windows SHELL (git bash)", "windows", map[string]string{"SHELL": "/usr/bin/bash"}, []string{"WindowsTerminal.exe"}, "bash", POSIX},
		{"windows PSModulePath pwsh", "windows", map[string]string{"PSModulePath": `C:\Users\me\Documents\PowerShell\Modules;C:\Program Files\PowerShell\Modules`}, nil, "pwsh", PowerShell},
		{"windows PSModulePath 5", "windows", map[string]string{"PSModulePath": `C:\Users\me\Documents\WindowsPowerShell\Modules;C:\Windows\system32\WindowsPowerShell\v1.0\Modules`}, nil, "powershell", WindowsPowerShell},
		{"windows system PSModulePath means cmd", "windows", map[string]string{"PSModulePath": `C:\Program Files\WindowsPowerShell\Modules;C:\Windows\system32\WindowsPowerShell\v1.0\Modules`}, nil, "cmd", Cmd},
		{"windows fallback cmd", "windows", nil, nil, "cmd", Cmd},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := detect(tt.goos, env(tt.env), parents(tt.parents...))
			if got.Name != tt.want || got.Kind != tt.kind {
				t.Errorf("got %s (%d), want %s (%d)", got.Name, got.Kind, tt.want, tt.kind)
			}
		})
	}
}

func TestArgs(t *testing.T) {
	tests := []struct {
		shell string
		want  []string
	}{
		{"/bin/zsh", []string{"/bin/zsh", "-c", "ls"}},
		{"bash", []string{"bash", "-c", "ls"}},
		{"pwsh", []string{"pwsh", "-NoProfile", "-Command", "ls"}},
		{"powershell.exe", []string{"powershell", "-NoProfile", "-Command", "ls"}},
		{"CMD.EXE", []string{"cmd", "/S", "/C", "ls"}},
		{`C:\Windows\System32\cmd.exe`, []string{"cmd", "/S", "/C", "ls"}},
	}
	for _, tt := range tests {
		if got := FromName(tt.shell).Args("ls"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("FromName(%q).Args = %q, want %q", tt.shell, got, tt.want)
		}
	}
}

func TestJoiner(t *testing.T) {
	for name, want := range map[string]string{"zsh": "&&", "pwsh": "&&", "cmd": "&&", "powershell": ";"} {
		if got := FromName(name).Joiner(); got != want {
			t.Errorf("%s: Joiner = %q, want %q", name, got, want)
		}
	}
}
