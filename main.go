// no-coauthor is a Claude Code PreToolUse hook. It reads the hook's JSON from
// stdin and blocks a `git commit` whose message carries a Co-Authored-By
// trailer, telling Claude to commit again without it.
//
// Exit codes follow the Claude Code hook contract:
//
//	0  let the tool call go on (nothing found, or input this tool does not judge)
//	2  block the tool call; stderr is given to Claude as the reason
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const version = "0.1.0"

const (
	exitAllow = 0
	exitUsage = 1
	exitBlock = 2
)

// maxInput bounds what is read from stdin and from a commit message file.
const maxInput = 4 << 20

type hookInput struct {
	HookEventName string          `json:"hook_event_name"`
	ToolName      string          `json:"tool_name"`
	Cwd           string          `json:"cwd"`
	ToolInput     json.RawMessage `json:"tool_input"`
}

type shellInput struct {
	Command string `json:"command"`
}

var (
	// git, optional global options, then the commit subcommand, on one
	// command segment (`git -C repo commit`, `git.exe commit`, ...).
	gitCommitRe = regexp.MustCompile(`(?i)\bgit(?:\.exe)?\b[^\n;|&]*?\bcommit\b`)

	// A Co-Authored-By trailer and who it names, up to the closing `>` of the
	// address or the end of the line.
	trailerRe = regexp.MustCompile(`(?i)co-authored-by\s*:[^\n>]*>?`)

	// Who counts as Claude when --all is not given.
	claudeRe = regexp.MustCompile(`(?i)claude|anthropic`)

	// -F <file>, --file <file>, --file=<file>, with the path bare or quoted.
	messageFileRe = regexp.MustCompile(`(?:^|\s)(?:-F|--file)(?:\s+|=)(?:"([^"]+)"|'([^']+)'|([^\s"';|&]+))`)

	// Git Bash drive path: /c/Users/... -> C:/Users/...
	msysDriveRe = regexp.MustCompile(`^/([a-zA-Z])/`)
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return exitUsage
	}
	switch args[0] {
	case "hook":
		return runHook(args[1:], stdin, stderr)
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "no-coauthor", version)
		return exitAllow
	case "help", "--help", "-h":
		usage(stdout)
		return exitAllow
	default:
		fmt.Fprintf(stderr, "no-coauthor: unknown command %q\n\n", args[0])
		usage(stderr)
		return exitUsage
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `no-coauthor - Claude Code hook that blocks commits with a Co-Authored-By trailer

Usage:
  no-coauthor hook [--all]   read a PreToolUse hook's JSON from stdin and judge it
  no-coauthor version
  no-coauthor help

Options for hook:
  --all   block every Co-Authored-By trailer, not only the ones naming Claude or Anthropic

Exit codes for hook:
  0  allowed
  2  blocked; the reason on stderr is shown to Claude
`)
}

func runHook(args []string, stdin io.Reader, stderr io.Writer) int {
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	fs.SetOutput(stderr)
	all := fs.Bool("all", false, "block every Co-Authored-By trailer, not only Claude's")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}

	// Anything this tool cannot read is not its to judge: let it through
	// instead of breaking every shell command of the session.
	data, err := io.ReadAll(io.LimitReader(stdin, maxInput))
	if err != nil {
		return exitAllow
	}
	var in hookInput
	if err := json.Unmarshal(data, &in); err != nil {
		return exitAllow
	}
	if in.HookEventName != "" && in.HookEventName != "PreToolUse" {
		return exitAllow
	}
	var tool shellInput
	if err := json.Unmarshal(in.ToolInput, &tool); err != nil || tool.Command == "" {
		return exitAllow
	}

	trailer := findTrailer(tool.Command, in.Cwd, *all)
	if trailer == "" {
		return exitAllow
	}
	fmt.Fprintf(stderr, `Blocked by no-coauthor: this commit message has the trailer %q.
Do not add Co-Authored-By lines, or any other AI attribution, to commit messages here.
Remove that line and run the commit again with the rest of the message unchanged.
`, trailer)
	return exitBlock
}

// findTrailer returns the offending Co-Authored-By trailer of a git commit
// command, or "" when the command is not a commit or carries none.
func findTrailer(command, cwd string, all bool) string {
	if !gitCommitRe.MatchString(command) {
		return ""
	}
	// The whole command is searched, not just the commit segment: the message
	// may come from a heredoc or a variable set on another line.
	if t := matchTrailer(command, all); t != "" {
		return t
	}
	for _, m := range messageFileRe.FindAllStringSubmatch(command, -1) {
		path := m[1] + m[2] + m[3]
		if text, ok := readMessageFile(path, cwd); ok {
			if t := matchTrailer(text, all); t != "" {
				return t
			}
		}
	}
	return ""
}

func matchTrailer(text string, all bool) string {
	for _, t := range trailerRe.FindAllString(text, -1) {
		if all || claudeRe.MatchString(t) {
			return strings.TrimSpace(t)
		}
	}
	return ""
}

func readMessageFile(path, cwd string) (string, bool) {
	if path == "-" {
		return "", false
	}
	if runtime.GOOS == "windows" {
		path = msysDriveRe.ReplaceAllString(path, "$1:/")
	}
	if !filepath.IsAbs(path) && cwd != "" {
		path = filepath.Join(cwd, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxInput))
	if err != nil {
		return "", false
	}
	return string(data), true
}
