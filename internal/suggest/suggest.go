// Package suggest turns a natural-language question into a shell command.
package suggest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/ProductionPanic/how/internal/ollama"
	"github.com/ProductionPanic/how/internal/shell"
)

// sh is the shell suggestions are written for, and goos the OS they run
// on. Tests replace them.
var (
	sh   = shell.Current()
	goos = runtime.GOOS
)

type Suggestion struct {
	Command     string `json:"command"`
	Explanation string `json:"explanation"`
	Dangerous   bool   `json:"dangerous"`
}

var schema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"command":     map[string]any{"type": "string"},
		"explanation": map[string]any{"type": "string"},
		"dangerous":   map[string]any{"type": "boolean"},
	},
	"required": []string{"command", "explanation", "dangerous"},
}

func osName() string {
	switch goos {
	case "darwin":
		return "macOS (BSD userland: use BSD flags for sed, date, stat, etc.)"
	case "linux":
		return "Linux (GNU userland)"
	case "windows":
		return "Windows (no GNU coreutils by default)"
	default:
		return goos
	}
}

func systemPrompt() string {
	cwd, _ := os.Getwd()
	files := ""
	if l := dirListing(cwd); l != "" {
		files = "\n- Files in the current directory: " + l
	}
	return fmt.Sprintf(`You are a command-line expert. The user describes something they want to do in their terminal. Reply with exactly one %s command that does it.

Environment:
- OS: %s (%s)
- Shell: %s
- Current directory: %s%s

Rules:
- "command" is a single line that can be pasted and run as-is. Use pipes or %s to combine steps. No markdown, no code fences, no prompt prefix such as "$ " or "PS> ", no comments.
- Prefer tools that are installed by default on this OS. Use the simplest, most common command.
- When the user clearly means one of the files in the current directory, use its name.
- Only use placeholders when the user did not give a value that is required. Write them as <name> with a short descriptive name, like <file>, <logfile> or <branch>.
- A message after an earlier answer is a follow-up on that command. Reply with the complete new command: keep the earlier steps and combine them with %s or a pipe when the user adds something, or replace the command when they ask for a different way.
- "explanation" is one short sentence describing what the command does.
- "dangerous" is true when the command deletes or overwrites data, changes system settings, kills processes, rewrites git history or force-pushes; otherwise false.`,
		shellLabel(), osName(), runtime.GOARCH, sh.Name, cwd, files, sh.Joiner(), sh.Joiner())
}

// shellLabel names the kind of command the model should write.
func shellLabel() string {
	switch {
	case sh.IsPowerShell():
		return "PowerShell"
	case sh.Kind == shell.Cmd:
		return "cmd.exe"
	}
	return "shell"
}

// examples returns the few-shot examples for the user's shell. They help
// small models stick to the format and to the shell's syntax.
func examples() []ollama.Message {
	switch {
	case sh.IsPowerShell():
		return powershellExamples
	case sh.Kind == shell.Cmd:
		return cmdExamples
	}
	return posixExamples
}

var posixExamples = []ollama.Message{
	{Role: "user", Content: "what is my git remote url"},
	{Role: "assistant", Content: `{"command":"git remote get-url origin","explanation":"Prints the URL of the 'origin' remote.","dangerous":false}`},
	{Role: "user", Content: "delete all .log files in this folder and below"},
	{Role: "assistant", Content: `{"command":"find . -type f -name '*.log' -delete","explanation":"Recursively finds and deletes every .log file under the current directory.","dangerous":true}`},
	{Role: "user", Content: "how big is this folder"},
	{Role: "assistant", Content: `{"command":"du -sh .","explanation":"Shows the total size of the current directory.","dangerous":false}`},
	{Role: "user", Content: "and save that to a file"},
	{Role: "assistant", Content: `{"command":"du -sh . > size.txt","explanation":"Writes the total size of the current directory to size.txt.","dangerous":false}`},
}

var powershellExamples = []ollama.Message{
	{Role: "user", Content: "what is my git remote url"},
	{Role: "assistant", Content: `{"command":"git remote get-url origin","explanation":"Prints the URL of the 'origin' remote.","dangerous":false}`},
	{Role: "user", Content: "delete all .log files in this folder and below"},
	{Role: "assistant", Content: `{"command":"Get-ChildItem -Recurse -File -Filter *.log | Remove-Item","explanation":"Recursively finds and deletes every .log file under the current directory.","dangerous":true}`},
	{Role: "user", Content: "how big is this folder"},
	{Role: "assistant", Content: `{"command":"(Get-ChildItem -Recurse -File | Measure-Object -Property Length -Sum).Sum / 1MB","explanation":"Shows the total size of the current directory in MB.","dangerous":false}`},
	{Role: "user", Content: "and save that to a file"},
	{Role: "assistant", Content: `{"command":"(Get-ChildItem -Recurse -File | Measure-Object -Property Length -Sum).Sum / 1MB | Out-File size.txt","explanation":"Writes the total size of the current directory in MB to size.txt.","dangerous":false}`},
}

var cmdExamples = []ollama.Message{
	{Role: "user", Content: "what is my git remote url"},
	{Role: "assistant", Content: `{"command":"git remote get-url origin","explanation":"Prints the URL of the 'origin' remote.","dangerous":false}`},
	{Role: "user", Content: "delete all .log files in this folder and below"},
	{Role: "assistant", Content: `{"command":"del /s /q *.log","explanation":"Deletes every .log file in the current directory and its subdirectories without asking.","dangerous":true}`},
	{Role: "user", Content: "how big is this folder"},
	{Role: "assistant", Content: `{"command":"dir /s","explanation":"Lists every file under the current directory and ends with their total size.","dangerous":false}`},
	{Role: "user", Content: "and save that to a file"},
	{Role: "assistant", Content: `{"command":"dir /s > size.txt","explanation":"Writes the listing and total size of the current directory to size.txt.","dangerous":false}`},
}

// Turn is an earlier question and the answer the model gave to it.
type Turn struct {
	Question string
	Answer   Suggestion
}

// messages builds the chat: system prompt, examples, the earlier turns and
// then the new question, so a follow-up can build on the previous command.
func messages(history []Turn, question string) []ollama.Message {
	msgs := []ollama.Message{{Role: "system", Content: systemPrompt()}}
	msgs = append(msgs, examples()...)
	for _, t := range history {
		// Keep < > & as-is, so the model sees its own placeholders.
		var answer bytes.Buffer
		enc := json.NewEncoder(&answer)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(t.Answer)
		msgs = append(msgs,
			ollama.Message{Role: "user", Content: t.Question},
			ollama.Message{Role: "assistant", Content: strings.TrimSpace(answer.String())},
		)
	}
	return append(msgs, ollama.Message{Role: "user", Content: question})
}

// Ask asks the model for a command. history holds the earlier turns of the
// conversation when question is a follow-up; it is nil for a new question.
func Ask(ctx context.Context, c *ollama.Client, model string, history []Turn, question string) (Suggestion, error) {
	msgs := messages(history, question)

	out, err := c.Chat(ctx, ollama.ChatRequest{
		Model:    model,
		Messages: msgs,
		Format:   schema,
		Options:  map[string]any{"temperature": 0.1},
	})
	if err != nil {
		return Suggestion{}, err
	}
	var s Suggestion
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		return Suggestion{}, fmt.Errorf("model returned an unexpected answer: %s", strings.TrimSpace(out))
	}
	s.Command = cleanCommand(s.Command)
	if s.Command == "" {
		return Suggestion{}, fmt.Errorf("model did not suggest a command")
	}
	return s, nil
}

func cleanCommand(c string) string {
	c = strings.TrimSpace(c)
	c = strings.Trim(c, "`")
	c = strings.TrimPrefix(c, "$ ")
	return strings.TrimSpace(c)
}
