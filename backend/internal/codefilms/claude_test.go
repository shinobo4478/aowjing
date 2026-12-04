package codefilms

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func argAfter(a []string, flag string) (string, bool) {
	for i, x := range a {
		if x == flag && i+1 < len(a) {
			return a[i+1], true
		}
	}
	return "", false
}

func TestClaudeArgs(t *testing.T) {
	a := claudeArgs(ClaudeRun{Prompt: editPrompt("ทำ hook ให้สั้นลง"), Model: "sonnet", Budget: 2, System: "sys"})
	if a[0] != "-p" || !strings.HasPrefix(a[1], "คำขอแก้ฟิล์ม") || strings.HasPrefix(a[1], "-") {
		t.Fatalf("the prompt must follow -p: %q", a[:2])
	}
	has := func(s string) bool {
		for _, x := range a {
			if x == s {
				return true
			}
		}
		return false
	}
	if !has("--restricted") || !has("--verbose") {
		t.Fatalf("flags: %v", a)
	}
	if v, _ := argAfter(a, "--tools"); v != "Read,Edit,Write,Glob,Grep" {
		t.Fatalf("tools: %q", v)
	}
	if v, _ := argAfter(a, "--max-budget-usd"); v != "2.00" {
		t.Fatalf("budget: %q", v)
	}
	if v, _ := argAfter(a, "--model"); v != "sonnet" {
		t.Fatalf("model: %q", v)
	}
	if has("--resume") || has("--add-dir") {
		t.Fatalf("resume and add-dir only when set: %v", a)
	}
	if v, _ := argAfter(a, "--settings"); v != `{"permissions":{"deny":[]}}` {
		t.Fatalf("settings: %q", v)
	}

	lib := filepath.Join(t.TempDir(), "lib")
	a = claudeArgs(ClaudeRun{Prompt: "x", Resume: "sess-1", Model: "opus", Budget: 0.5, Lib: lib})
	if v, _ := argAfter(a, "--resume"); v != "sess-1" {
		t.Fatalf("resume: %v", a)
	}
	if v, _ := argAfter(a, "--add-dir"); v != lib {
		t.Fatalf("add-dir: %v", a)
	}
	if v, _ := argAfter(a, "--max-budget-usd"); v != "0.50" {
		t.Fatalf("budget: %q", v)
	}
	s, _ := argAfter(a, "--settings")
	if !strings.Contains(s, "Edit(") || !strings.Contains(s, "Write(") || !strings.Contains(s, "/**") {
		t.Fatalf("the library must be read-only: %s", s)
	}
}

func TestRuleRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		if got := ruleRoot(`C:\Users\x`); got != "//c/Users/x" {
			t.Fatalf("ruleRoot = %q", got)
		}
	}
	if got := ruleRoot("/home/x"); runtime.GOOS != "windows" && got != "//home/x" {
		t.Fatalf("ruleRoot = %q", got)
	}
}

func TestClaudeEnv(t *testing.T) {
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "tok")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "oauth")
	t.Setenv("ANTHROPIC_API_KEY", "old")
	env := claudeEnv("sk-new")
	keys := 0
	for _, kv := range env {
		name := strings.ToUpper(strings.SplitN(kv, "=", 2)[0])
		switch name {
		case "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN":
			t.Fatalf("%s must be dropped", name)
		case "ANTHROPIC_API_KEY":
			keys++
			if kv != "ANTHROPIC_API_KEY=sk-new" {
				t.Fatalf("the key: %q", kv)
			}
		}
	}
	if keys != 1 {
		t.Fatalf("expected exactly one ANTHROPIC_API_KEY, got %d", keys)
	}
}

func TestClaudeStream(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "film")
	out := newLogTail(maxLogBytes)
	s := newClaudeStream(dir, out)
	lines := []string{
		`{"type":"system","subtype":"init","session_id":"s-1","model":"claude-sonnet"}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"กำลังอ่านไฟล์"},{"type":"tool_use","name":"Read","input":{"file_path":` + jsonString(filepath.Join(dir, "film.js")) + `}}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Edit","input":{"file_path":` + jsonString(filepath.Join(dir, "vo", "lines.json")) + `}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","is_error":true,"content":"File not found\nsecond line"}]}}`,
		`not json at all`,
		`{"type":"result","subtype":"success","is_error":false,"result":"แก้แล้ว","session_id":"s-2","total_cost_usd":0.0456,"num_turns":4}`,
	}
	// Written in odd pieces: a line may arrive split.
	all := strings.Join(lines, "\n") + "\n"
	for i := 0; i < len(all); i += 37 {
		j := i + 37
		if j > len(all) {
			j = len(all)
		}
		_, _ = s.Write([]byte(all[i:j]))
	}
	s.flush()
	if s.Session() != "s-2" {
		t.Fatalf("session: %q", s.Session())
	}
	r := s.Result()
	if r == nil || r.IsError || r.Result != "แก้แล้ว" || r.TotalCostUSD == nil || *r.TotalCostUSD != 0.0456 || r.NumTurns != 4 {
		t.Fatalf("result: %+v", r)
	}
	log := out.String()
	for _, want := range []string{"model claude-sonnet", "กำลังอ่านไฟล์", "📖 Read film.js", "✎ Edit vo/lines.json", "✗ File not found", "not json at all", "จบ: success", "$0.0456"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if strings.Contains(log, "second line") {
		t.Errorf("only the first line of a tool error is logged:\n%s", log)
	}
}

func jsonString(s string) string {
	b := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
	return `"` + b + `"`
}

func TestFindClaudeWithSetting(t *testing.T) {
	f := filepath.Join(t.TempDir(), "claude")
	_ = os.WriteFile(f, []byte("x"), 0o755)
	if got, err := FindClaude(f); err != nil || got != f {
		t.Fatalf("FindClaude: %q %v", got, err)
	}
	if _, err := FindClaude(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("a missing program must be refused")
	}
}

func TestLibFromBuildSh(t *testing.T) {
	lib := t.TempDir()
	dir := t.TempDir()
	arg := lib
	if runtime.GOOS == "windows" {
		// Git Bash form: /c/Users/x
		v := filepath.ToSlash(lib)
		arg = "/" + strings.ToLower(v[:1]) + v[2:]
	}
	_ = os.WriteFile(filepath.Join(dir, "build.sh"), []byte("#!/bin/sh\nLIB=${LIB:-"+arg+"}\necho hi\n"), 0o644)
	if got := LibFromBuildSh(dir); !strings.EqualFold(got, lib) {
		t.Fatalf("LibFromBuildSh = %q, want %q", got, lib)
	}
	_ = os.WriteFile(filepath.Join(dir, "build.sh"), []byte("LIB=${LIB:-/no/such/place}\n"), 0o644)
	if got := LibFromBuildSh(dir); got != "" {
		t.Fatalf("a missing library must give empty, got %q", got)
	}
}

func TestEditSettings(t *testing.T) {
	for in, want := range map[string]float64{"": 2, "abc": 2, "0.01": 2, "99": 2, "1.5": 1.5, " 3 ": 3} {
		if got := EditBudget(in); got != want {
			t.Errorf("EditBudget(%q) = %v, want %v", in, got, want)
		}
	}
	for in, want := range map[string]string{"": "sonnet", "opus": "opus", " opus ": "opus", "two words": "sonnet", `a"b`: "sonnet"} {
		if got := EditModel(in); got != want {
			t.Errorf("EditModel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEditPromptNeverStartsWithDash(t *testing.T) {
	for _, req := range []string{"-rf", "--help", "  - item", "ปกติ"} {
		if p := editPrompt(req); strings.HasPrefix(p, "-") || !strings.HasSuffix(p, strings.TrimSpace(req)) {
			t.Errorf("editPrompt(%q) = %q", req, p)
		}
	}
}

func TestClaudeReason(t *testing.T) {
	if r := claudeReason(&ClaudeResult{IsError: true, Subtype: "error_max_budget_usd"}, nil, 2); !strings.Contains(r, "$2.00") {
		t.Fatalf("budget reason: %q", r)
	}
	if r := claudeReason(nil, nil, 2); r == "" {
		t.Fatal("no result is a failure")
	}
	if r := claudeReason(&ClaudeResult{Subtype: "success"}, nil, 2); r != "" {
		t.Fatalf("success: %q", r)
	}
}

func TestClaudeEnvLoginMode(t *testing.T) {
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT"} {
		t.Setenv(name, "inherited")
	}
	env := claudeEnv("")
	got := strings.Join(env, "\n")
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT"} {
		if strings.Contains(strings.ToUpper(got), name+"=") {
			t.Errorf("login mode must not carry %s", name)
		}
	}
	if !strings.Contains(got, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1") || !strings.Contains(got, "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1") {
		t.Error("the two DISABLE_* variables must stay")
	}
	if !strings.Contains(strings.Join(claudeEnv("sk-x"), "\n"), "ANTHROPIC_API_KEY=sk-x") {
		t.Error("api key mode must carry the key")
	}
}

func TestClaudeAuthSetting(t *testing.T) {
	for in, want := range map[string]string{"": AuthAPIKey, "apikey": AuthAPIKey, "login": AuthLogin, " login ": AuthLogin, "oauth": AuthAPIKey, "LOGIN": AuthAPIKey} {
		if got := ClaudeAuth(in); got != want {
			t.Errorf("ClaudeAuth(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseLoginStatus(t *testing.T) {
	st, err := ParseLoginStatus([]byte(`{"loggedIn": false, "authMethod": "none", "apiProvider": "firstParty", "loginExpiresAt": null}`))
	if err != nil || st.LoggedIn || st.AuthMethod != "none" {
		t.Fatalf("logged out: %+v %v", st, err)
	}
	st, err = ParseLoginStatus([]byte("\n" + `{"loggedIn": true, "authMethod": "claude.ai", "email": "a@b.c", "subscriptionType": "pro", "loginExpiresAt": "2027-01-01T00:00:00Z", "orgs": [1, 2], "extra": {"x": 1}}` + "\n"))
	if err != nil || !st.LoggedIn || st.AuthMethod != "claude.ai" || st.Email != "a@b.c" || st.SubscriptionType != "pro" || st.LoginExpiresAt == "" {
		t.Fatalf("logged in with extra fields: %+v %v", st, err)
	}
	st, err = ParseLoginStatus([]byte(`{"loggedIn": "yes", "authMethod": 5, "email": ["x"]}`))
	if err != nil || st.LoggedIn || st.Email != "" {
		t.Fatalf("odd types are ignored: %+v %v", st, err)
	}
	if _, err := ParseLoginStatus([]byte("Not logged in")); err == nil {
		t.Fatal("text that is not JSON must be an error")
	}
}

func TestClaudeAccountReason(t *testing.T) {
	limit := claudeReason(&ClaudeResult{IsError: true, Subtype: "success", Result: "Claude AI usage limit reached|1764900000"}, nil, 2)
	if !strings.HasPrefix(limit, "โควตาการใช้ Claude ของแพ็กเกจหมดชั่วคราว") || !strings.Contains(limit, "(ข้อความจาก Claude: Claude AI usage limit reached|1764900000)") {
		t.Errorf("usage limit: %q", limit)
	}
	for _, m := range []string{"Not logged in · Please run /login", "OAuth token has expired", "please /login again"} {
		r := claudeReason(&ClaudeResult{IsError: true, Subtype: "success", Result: m}, nil, 2)
		if !strings.HasPrefix(r, "Claude ในเครื่องนี้ยังไม่ได้ล็อกอินหรือหมดอายุ") || !strings.Contains(r, m) {
			t.Errorf("%q -> %q", m, r)
		}
	}
	if r := claudeReason(&ClaudeResult{IsError: true, Subtype: "success", Result: "something else"}, nil, 2); !strings.HasPrefix(r, "Claude หยุดโดยไม่สำเร็จ") {
		t.Errorf("other error: %q", r)
	}
}
