package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hookJSON(t *testing.T, tool, command, cwd string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"session_id":      "abc123",
		"cwd":             cwd,
		"hook_event_name": "PreToolUse",
		"tool_name":       tool,
		"tool_input":      map[string]any{"command": command, "description": "x"},
		"tool_use_id":     "toolu_01",
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHook(t *testing.T) {
	dir := t.TempDir()
	withTrailer := filepath.Join(dir, "msg-claude.txt")
	clean := filepath.Join(dir, "msg-clean.txt")
	os.WriteFile(withTrailer, []byte("Fix bug\n\nCo-Authored-By: Claude <noreply@anthropic.com>\n"), 0o644)
	os.WriteFile(clean, []byte("Fix bug\n"), 0o644)

	heredoc := "git commit -m \"$(cat <<'EOF'\nFix bug\n\nCo-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>\nEOF\n)\""

	tests := []struct {
		name    string
		args    []string
		tool    string
		command string
		want    int
	}{
		{"heredoc trailer", nil, "Bash", heredoc, exitBlock},
		{"inline -m", nil, "Bash", `git commit -m "Fix" -m "Co-Authored-By: Claude <noreply@anthropic.com>"`, exitBlock},
		{"lower case", nil, "Bash", `git commit -m "Fix" -m "co-authored-by: Claude <noreply@anthropic.com>"`, exitBlock},
		{"powershell here-string", nil, "PowerShell", "git commit -m @'\nFix\n\nCo-Authored-By: Claude <noreply@anthropic.com>\n'@", exitBlock},
		{"git -C and add first", nil, "Bash", `git add -A && git -C repo commit -m "x" -m "Co-Authored-By: Claude <noreply@anthropic.com>"`, exitBlock},
		{"amend", nil, "Bash", `git commit --amend -m "x` + "\n\n" + `Co-Authored-By: Claude Opus <noreply@anthropic.com>"`, exitBlock},
		{"message file", nil, "Bash", `git commit -F "` + withTrailer + `"`, exitBlock},
		{"message file relative", nil, "Bash", `git commit --file=msg-claude.txt`, exitBlock},
		{"clean message file", nil, "Bash", `git commit -F msg-clean.txt`, exitAllow},
		{"missing message file", nil, "Bash", `git commit -F nope.txt`, exitAllow},
		{"plain commit", nil, "Bash", `git commit -m "Fix bug"`, exitAllow},
		{"human co-author", nil, "Bash", `git commit -m "Fix" -m "Co-Authored-By: Kim <kim@example.com>"`, exitAllow},
		{"human co-author with --all", []string{"--all"}, "Bash", `git commit -m "Fix" -m "Co-Authored-By: Kim <kim@example.com>"`, exitBlock},
		{"not a commit", nil, "Bash", `grep -ri "Co-Authored-By: Claude" .`, exitAllow},
		{"git log", nil, "Bash", `git log --grep "Co-Authored-By: Claude"`, exitAllow},
		{"unrelated", nil, "Bash", `npm test`, exitAllow},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			in := strings.NewReader(hookJSON(t, tc.tool, tc.command, dir))
			got := run(append([]string{"hook"}, tc.args...), in, &out, &errOut)
			if got != tc.want {
				t.Fatalf("exit = %d, want %d (stderr: %s)", got, tc.want, errOut.String())
			}
			if got == exitBlock && !strings.Contains(errOut.String(), "Co-Authored-By") &&
				!strings.Contains(strings.ToLower(errOut.String()), "co-authored-by") {
				t.Fatalf("block reason does not name the trailer: %s", errOut.String())
			}
			if got == exitAllow && errOut.Len() != 0 {
				t.Fatalf("allowed but wrote stderr: %s", errOut.String())
			}
		})
	}
}

func TestHookLetsUnreadableInputThrough(t *testing.T) {
	inputs := []string{
		"",
		"not json",
		`{"hook_event_name":"PreToolUse","tool_name":"Read","tool_input":{"file_path":"a.txt"}}`,
		`{"hook_event_name":"PreToolUse","tool_name":"Bash"}`,
		`{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"git commit -m \"Co-Authored-By: Claude <noreply@anthropic.com>\""}}`,
	}
	for _, in := range inputs {
		var out, errOut bytes.Buffer
		if got := run([]string{"hook"}, strings.NewReader(in), &out, &errOut); got != exitAllow {
			t.Errorf("input %q: exit = %d, want %d", in, got, exitAllow)
		}
	}
}

func TestUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if got := run(nil, strings.NewReader(""), &out, &errOut); got != exitUsage {
		t.Errorf("no args: exit = %d, want %d", got, exitUsage)
	}
	if got := run([]string{"version"}, strings.NewReader(""), &out, &errOut); got != exitAllow {
		t.Errorf("version: exit = %d", got)
	}
}
