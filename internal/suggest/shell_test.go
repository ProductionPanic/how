package suggest

import (
	"os"
	"strings"
	"testing"

	"github.com/ProductionPanic/how/internal/shell"
)

// Tests run against bash unless they pick another shell, so the user's own
// shell or HOW_SHELL does not change the results.
func TestMain(m *testing.M) {
	sh = shell.FromName("bash")
	os.Exit(m.Run())
}

func withShell(t *testing.T, name string) {
	t.Helper()
	old := sh
	sh = shell.FromName(name)
	t.Cleanup(func() { sh = old })
}

func TestExamplesPerShell(t *testing.T) {
	tests := []struct {
		shell, want, notWant string
	}{
		{"zsh", "find . -type f", "Get-ChildItem"},
		{"pwsh", "Get-ChildItem", "find ."},
		{"powershell", "Get-ChildItem", "find ."},
		{"cmd", "del /s /q", "find ."},
	}
	for _, tt := range tests {
		t.Run(tt.shell, func(t *testing.T) {
			withShell(t, tt.shell)
			ex := examples()
			if len(ex) != 8 {
				t.Fatalf("got %d example messages, want 8 (with the follow-up)", len(ex))
			}
			var all strings.Builder
			for _, m := range ex {
				all.WriteString(m.Content + "\n")
			}
			if !strings.Contains(all.String(), tt.want) || strings.Contains(all.String(), tt.notWant) {
				t.Errorf("examples for %s should contain %q and not %q", tt.shell, tt.want, tt.notWant)
			}
		})
	}
}

func TestSystemPromptNamesShell(t *testing.T) {
	tests := []struct{ shell, want, joiner string }{
		{"zsh", "Reply with exactly one shell command", "&&"},
		{"pwsh", "Reply with exactly one PowerShell command", "&&"},
		{"powershell", "Reply with exactly one PowerShell command", ";"},
		{"cmd", "Reply with exactly one cmd.exe command", "&&"},
	}
	for _, tt := range tests {
		t.Run(tt.shell, func(t *testing.T) {
			withShell(t, tt.shell)
			p := systemPrompt()
			if !strings.Contains(p, tt.want) || !strings.Contains(p, "- Shell: "+tt.shell+"\n") {
				t.Errorf("prompt does not name the shell:\n%s", p)
			}
			if !strings.Contains(p, "Use pipes or "+tt.joiner+" to combine steps") {
				t.Errorf("prompt should combine steps with %q:\n%s", tt.joiner, p)
			}
		})
	}
}

func TestQuotePowerShell(t *testing.T) {
	withShell(t, "pwsh")
	cases := map[string]string{
		"app.log":         "app.log",
		`C:\logs\app.log`: `C:\logs\app.log`,
		"":                "''",
		"a b":             "'a b'",
		"it's":            "'it''s'",
		"$env:PATH":       "'$env:PATH'",
		"a,b":             "'a,b'",
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Fill(`Write-Output "<name>"`, map[string]string{"name": "a\"$b`"}); got != "Write-Output \"a`\"`$b``\"" {
		t.Errorf("Fill in double quotes = %q", got)
	}
	if got := Fill(`Get-Content '<file>'`, map[string]string{"file": "it's"}); got != `Get-Content 'it''s'` {
		t.Errorf("Fill in single quotes = %q", got)
	}
}

func TestQuoteCmd(t *testing.T) {
	withShell(t, "cmd")
	cases := map[string]string{
		"app.log":         "app.log",
		`C:\logs\app.log`: `C:\logs\app.log`,
		"":                `""`,
		"a b":             `"a b"`,
		`say "hi"`:        `"say ""hi"""`,
		"a&b":             `"a&b"`,
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Fill(`type "<file>"`, map[string]string{"file": `a "b"`}); got != `type "a ""b"""` {
		t.Errorf("Fill in double quotes = %q", got)
	}
}
