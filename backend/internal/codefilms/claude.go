package codefilms

// Phase 3: Claude Code, run headless in a film's folder to carry out an edit request. It runs in
// --restricted mode with the file tools only (Read, Edit, Write, Glob, Grep): no shell, no web, no
// plugins, hooks or MCP from the owner's own settings, file tools confined to the folder (and the
// Lemo-Opuscar library, added read-only for its guides). The app builds afterwards (build.go).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// SettingAnthropicKey is the Anthropic API key Claude Code bills to (typed by the owner in Settings).
	SettingAnthropicKey = "anthropicApiKey"
	// SettingClaude is the path of the claude program ("" = claude on PATH).
	SettingClaude = "codeFilmClaude"
	// SettingEditModel is the model Claude Code edits with ("" = DefaultEditModel).
	SettingEditModel = "codeFilmEditModel"
	// SettingEditBudget is the most one edit request may cost, in USD ("" = DefaultEditBudget).
	SettingEditBudget = "codeFilmEditBudgetUsd"
	// SettingClaudeAuth says what Claude Code is paid with: "apikey" (default) or "login" (the Claude Pro/Max
	// login stored on this machine by `claude auth login`).
	SettingClaudeAuth = "codeFilmClaudeAuth"
	AuthAPIKey        = "apikey"
	AuthLogin         = "login"

	DefaultEditModel  = "sonnet" // owner's choice 2026-12-04
	DefaultEditBudget = 2.0      // owner's choice 2026-12-04
	MinEditBudget     = 0.1
	MaxEditBudget     = 20.0
	// EditMaxTurns and EditLimit bound one Claude run (owner's plan 2026-12-04).
	EditMaxTurns = 40
	EditLimit    = 15 * time.Minute
	// MaxRequestRunes caps the owner's request.
	MaxRequestRunes = 4000
	// editTools are the only tools Claude gets.
	editTools = "Read,Edit,Write,Glob,Grep"
)

// ClaudeAuth reads the auth setting: login, or apikey for anything else (also empty or unknown).
func ClaudeAuth(setting string) string {
	if strings.TrimSpace(setting) == AuthLogin {
		return AuthLogin
	}
	return AuthAPIKey
}

// EditBudget reads the per-request cap from its setting (default when empty or out of range).
func EditBudget(setting string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(setting), 64)
	if err != nil || v < MinEditBudget || v > MaxEditBudget {
		return DefaultEditBudget
	}
	return v
}

// EditModel reads the model setting (an alias like sonnet/opus or a full model name).
func EditModel(setting string) string {
	s := strings.TrimSpace(setting)
	if s == "" || strings.ContainsAny(s, " \t\r\n\"'") {
		return DefaultEditModel
	}
	return s
}

// FindClaude picks the claude program: the setting when given (it must exist), else claude on
// PATH. On Windows npm installs claude.cmd, a batch wrapper around claude.exe: the exe beside it is
// used instead, because a batch file would pass the request through cmd.exe's quoting.
func FindClaude(setting string) (string, error) {
	if s := strings.TrimSpace(setting); s != "" {
		if st, err := os.Stat(s); err != nil || st.IsDir() {
			return "", fmt.Errorf("the claude program %s set in Settings → Code films does not exist", s)
		}
		return s, nil
	}
	p, err := exec.LookPath("claude")
	if err != nil {
		return "", errors.New("claude (Claude Code) was not found: install it, or set its path in Settings → Code films")
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".exe" {
			exe := filepath.Join(filepath.Dir(p), "node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe")
			if st, err := os.Stat(exe); err == nil && !st.IsDir() {
				return exe, nil
			}
			return "", fmt.Errorf("claude was found as %s, not as a program: set the path of claude.exe in Settings → Code films", p)
		}
	}
	return p, nil
}

var libLine = regexp.MustCompile(`(?m)^\s*LIB=\$\{LIB:-([^}]+)\}`)

// LibFromBuildSh finds the Lemo-Opuscar library a film's build.sh uses (LIB=${LIB:-/c/…}), as a
// path of this machine ("" when not found or not a folder).
func LibFromBuildSh(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "build.sh"))
	if err != nil {
		return ""
	}
	m := libLine.FindSubmatch(b)
	if m == nil {
		return ""
	}
	p := strings.Trim(strings.TrimSpace(string(m[1])), `"'`)
	p = fromMsysPath(p)
	if !isDir(p) {
		return ""
	}
	return p
}

// fromMsysPath turns Git Bash's /c/Users/x into C:\Users\x on Windows.
func fromMsysPath(p string) string {
	if runtime.GOOS != "windows" {
		return p
	}
	if len(p) >= 3 && p[0] == '/' && p[2] == '/' && isLetter(p[1]) {
		return strings.ToUpper(p[1:2]) + `:\` + filepath.FromSlash(p[3:])
	}
	return filepath.FromSlash(p)
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// ruleRoot is a folder as a Claude Code permission path: //c/Users/x on Windows, //home/x elsewhere.
func ruleRoot(dir string) string {
	p := filepath.ToSlash(filepath.Clean(dir))
	if len(p) >= 2 && p[1] == ':' {
		p = "/" + strings.ToLower(p[:1]) + p[2:]
	}
	return "/" + p
}

// claudeSettings forbids writing to the library (it is added only so its guides can be read).
func claudeSettings(lib string) string {
	deny := []string{}
	if lib != "" {
		r := ruleRoot(lib) + "/**"
		deny = append(deny, "Edit("+r+")", "Write("+r+")")
	}
	b, _ := json.Marshal(map[string]any{"permissions": map[string]any{"deny": deny}})
	return string(b)
}

// ClaudeRun is one headless run.
type ClaudeRun struct {
	Prompt string
	// Resume continues this conversation ("" = a new one).
	Resume string
	Model  string
	Budget float64
	// Lib is the library folder ("" = none).
	Lib    string
	System string
}

// claudeArgs are the command-line arguments of a run. The prompt goes right after -p: a flag
// that takes several values (--add-dir, --tools) would swallow a prompt put last. The prompt
// never starts with "-" (editPrompt starts it with its own words).
func claudeArgs(r ClaudeRun) []string {
	a := []string{
		"-p", r.Prompt,
		"--output-format", "stream-json", "--verbose",
		"--restricted",
		"--tools", editTools,
		"--permission-mode", "acceptEdits",
		"--max-turns", strconv.Itoa(EditMaxTurns),
		"--max-budget-usd", strconv.FormatFloat(r.Budget, 'f', 2, 64),
		"--model", r.Model,
		"--settings", claudeSettings(r.Lib),
	}
	if r.Lib != "" {
		a = append(a, "--add-dir", r.Lib)
	}
	if r.System != "" {
		a = append(a, "--append-system-prompt", r.System)
	}
	if r.Resume != "" {
		a = append(a, "--resume", r.Resume)
	}
	return a
}

// claudeEnv is the worker's environment for claude. Every Anthropic credential inherited from the
// worker's own surroundings is removed (so a key or token of a Claude session that started the worker
// is never used or billed). With a key it is the only credential (the API key is billed); with an empty
// key (login mode) none is added and claude uses the login stored on this machine. No background traffic.
func claudeEnv(key string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name := strings.ToUpper(strings.SplitN(kv, "=", 2)[0])
		switch name {
		case "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT":
			continue
		}
		env = append(env, kv)
	}
	if key != "" {
		env = append(env, "ANTHROPIC_API_KEY="+key)
	}
	return append(env,
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
	)
}

// LoginStatus is what `claude auth status --json` says. Only loggedIn and authMethod are relied on;
// the rest is shown when present and unknown fields are ignored.
type LoginStatus struct {
	LoggedIn         bool   `json:"loggedIn"`
	AuthMethod       string `json:"authMethod"`
	Email            string `json:"email,omitempty"`
	SubscriptionType string `json:"subscriptionType,omitempty"`
	LoginExpiresAt   string `json:"loginExpiresAt,omitempty"`
}

// ParseLoginStatus reads the JSON loosely (a field of another type is ignored, never an error).
func ParseLoginStatus(b []byte) (LoginStatus, error) {
	var raw map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(b), &raw); err != nil {
		return LoginStatus{}, fmt.Errorf("claude auth status did not answer with JSON: %w", err)
	}
	str := func(k string) string {
		switch v := raw[k].(type) {
		case string:
			return v
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
		return ""
	}
	loggedIn, _ := raw["loggedIn"].(bool)
	return LoginStatus{
		LoggedIn: loggedIn, AuthMethod: str("authMethod"), Email: str("email"),
		SubscriptionType: str("subscriptionType"), LoginExpiresAt: str("loginExpiresAt"),
	}, nil
}

// ClaudeLoginStatus asks claude whether this machine is signed in (10 s at most, no credentials in the environment).
func ClaudeLoginStatus(ctx context.Context, bin string) (LoginStatus, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, "auth", "status", "--json")
	cmd.Env = claudeEnv("")
	var out bytes.Buffer
	cmd.Stdout = &out
	// A logged-out claude may exit non-zero and still print its JSON: the output decides.
	err := cmd.Run()
	if st, perr := ParseLoginStatus(out.Bytes()); perr == nil {
		return st, nil
	} else if cctx.Err() != nil {
		return LoginStatus{}, errors.New("claude auth status took longer than 10 seconds")
	} else if err != nil {
		return LoginStatus{}, fmt.Errorf("could not run claude auth status: %v", err)
	} else {
		return LoginStatus{}, perr
	}
}

// --- the run ------------------------------------------------------------------

// ClaudeResult is the final "result" line of a run.
type ClaudeResult struct {
	Subtype      string   `json:"subtype"`
	IsError      bool     `json:"is_error"`
	Result       string   `json:"result"`
	SessionID    string   `json:"session_id"`
	TotalCostUSD *float64 `json:"total_cost_usd"`
	NumTurns     int      `json:"num_turns"`
	Errors       []string `json:"errors"`
}

// runClaude runs claude in dir and reads its output into s. The error is a sentence for the owner
// (nil = it exited 0); s holds what was seen either way (the session, the result, a cost).
func runClaude(ctx context.Context, limit time.Duration, bin, dir string, args, env []string, s *claudeStream) error {
	cctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = nil
	cmd.Stdout = s
	cmd.Stderr = &stderrLines{s: s}
	tree := newTree()
	defer tree.close()
	tree.prepare(cmd)
	cmd.Cancel = func() error { return tree.kill(cmd) }
	cmd.WaitDelay = 15 * time.Second
	err := cmd.Start()
	if err == nil {
		tree.attach(cmd)
		err = cmd.Wait()
	}
	s.flush()
	switch {
	case err == nil:
		return nil
	case errors.Is(cctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("Claude ran longer than %s and was stopped.", limitText(limit))
	case ctx.Err() != nil:
		return errors.New("The worker stopped while Claude was working: send the request again.")
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return fmt.Errorf("claude stopped with exit code %d.", ee.ExitCode())
	}
	return fmt.Errorf("Could not run claude: %v.", err)
}

// claudeStream reads claude's stream-json output line by line: it keeps the session, the final
// result, and a readable log for the page (what Claude said, which files it read or changed).
type claudeStream struct {
	mu      sync.Mutex
	dir     string
	log     *logTail
	partial []byte
	session string
	model   string
	result  *ClaudeResult
}

func newClaudeStream(dir string, log *logTail) *claudeStream {
	return &claudeStream{dir: dir, log: log}
}

func (s *claudeStream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.partial = append(s.partial, p...)
	for {
		i := bytes.IndexByte(s.partial, '\n')
		if i < 0 {
			break
		}
		s.line(s.partial[:i])
		s.partial = s.partial[i+1:]
	}
	if len(s.partial) > 8<<20 { // a line this long is not one we can use
		s.partial = nil
	}
	return len(p), nil
}

func (s *claudeStream) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(bytes.TrimSpace(s.partial)) > 0 {
		s.line(s.partial)
	}
	s.partial = nil
}

// Session is the conversation id (from the init line or the result).
func (s *claudeStream) Session() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result != nil && s.result.SessionID != "" {
		return s.result.SessionID
	}
	return s.session
}

// Result is the final result line (nil when none came).
func (s *claudeStream) Result() *ClaudeResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.result
}

func (s *claudeStream) say(format string, a ...any) {
	fmt.Fprintf(s.log, format+"\n", a...)
}

func (s *claudeStream) line(raw []byte) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return
	}
	var ev struct {
		Type      string          `json:"type"`
		Subtype   string          `json:"subtype"`
		SessionID string          `json:"session_id"`
		Model     string          `json:"model"`
		Message   json.RawMessage `json:"message"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		s.say("%s", clip(string(raw), 400))
		return
	}
	switch ev.Type {
	case "system":
		if ev.Subtype == "init" {
			s.session, s.model = ev.SessionID, ev.Model
			s.say("● Claude เริ่มทำงาน (model %s)", ev.Model)
		}
	case "assistant":
		var m struct {
			Content []struct {
				Type  string          `json:"type"`
				Text  string          `json:"text"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"content"`
		}
		_ = json.Unmarshal(ev.Message, &m)
		for _, c := range m.Content {
			switch c.Type {
			case "text":
				if t := strings.TrimSpace(c.Text); t != "" {
					s.say("💬 %s", clip(t, 2000))
				}
			case "tool_use":
				s.say("%s", s.toolLine(c.Name, c.Input))
			}
		}
	case "user":
		var m struct {
			Content json.RawMessage `json:"content"`
		}
		_ = json.Unmarshal(ev.Message, &m)
		var items []struct {
			Type    string          `json:"type"`
			IsError bool            `json:"is_error"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(m.Content, &items) == nil {
			for _, it := range items {
				if it.Type == "tool_result" && it.IsError {
					s.say("   ✗ %s", clip(firstLine(contentText(it.Content)), 300))
				}
			}
		}
	case "result":
		var r ClaudeResult
		if err := json.Unmarshal(raw, &r); err == nil {
			s.result = &r
			cost := "?"
			if r.TotalCostUSD != nil {
				cost = "$" + strconv.FormatFloat(*r.TotalCostUSD, 'f', 4, 64)
			}
			s.say("■ จบ: %s · %d turns · %s", r.Subtype, r.NumTurns, cost)
			for _, e := range r.Errors {
				s.say("   ✗ %s", clip(e, 500))
			}
		}
	}
}

// toolLine says what a tool call does, with paths relative to the film folder.
func (s *claudeStream) toolLine(name string, input json.RawMessage) string {
	var in struct {
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
		Pattern  string `json:"pattern"`
	}
	_ = json.Unmarshal(input, &in)
	target := in.FilePath
	if target == "" {
		target = in.Path
	}
	if target != "" && s.dir != "" {
		if rel, err := filepath.Rel(s.dir, target); err == nil && !strings.HasPrefix(rel, "..") {
			target = filepath.ToSlash(rel)
		}
	}
	icon := "🔧"
	switch name {
	case "Read":
		icon = "📖"
	case "Edit", "MultiEdit", "Write":
		icon = "✎"
	case "Glob", "Grep":
		icon = "🔍"
	}
	parts := []string{icon, name}
	if in.Pattern != "" {
		parts = append(parts, strconv.Quote(clip(in.Pattern, 80)))
	}
	if target != "" {
		parts = append(parts, target)
	}
	return strings.Join(parts, " ")
}

// contentText is a tool result's text (a string, or a list of {type:text,text}).
func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
		}
		return b.String()
	}
	return string(raw)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// stderrLines puts claude's stderr into the log, line by line.
type stderrLines struct {
	s       *claudeStream
	partial []byte
}

func (e *stderrLines) Write(p []byte) (int, error) {
	e.partial = append(e.partial, p...)
	for {
		i := bytes.IndexByte(e.partial, '\n')
		if i < 0 {
			break
		}
		if t := strings.TrimSpace(string(e.partial[:i])); t != "" {
			e.s.say("! %s", clip(t, 500))
		}
		e.partial = e.partial[i+1:]
	}
	if len(e.partial) > 64<<10 {
		e.partial = nil
	}
	return len(p), nil
}
