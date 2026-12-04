// fakeclaude stands in for the claude program in tests: it reads the same arguments, prints the same
// stream-json lines and edits files in its working directory by keywords in the prompt. It never
// calls any service. Built by the tests (buildFakeClaude).
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func emit(v any) {
	b, _ := json.Marshal(v)
	fmt.Println(string(b))
}

func main() {
	args := os.Args[1:]
	if len(args) >= 2 && args[0] == "auth" && args[1] == "status" {
		if os.Getenv("FAKE_CLAUDE_LOGIN") == "1" {
			fmt.Println(`{"loggedIn": true, "authMethod": "claude.ai", "email": "fake@example.com"}`)
		} else {
			fmt.Println(`{"loggedIn": false, "authMethod": "none", "apiProvider": "firstParty", "loginExpiresAt": null}`)
		}
		return
	}
	var prompt, model, resume string
	var hasRestricted, hasStream, hasTools bool
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case "-p":
			prompt = next()
		case "--restricted":
			hasRestricted = true
		case "--output-format":
			hasStream = next() == "stream-json"
		case "--tools":
			next()
			hasTools = true
		case "--model":
			model = next()
		case "--resume":
			resume = next()
		}
	}
	if p := os.Getenv("FAKE_CLAUDE_ARGS"); p != "" {
		key := "no"
		if os.Getenv("ANTHROPIC_API_KEY") != "" {
			key = "yes"
		}
		_ = os.WriteFile(p, []byte(strings.Join(args, "\n")+"\nKEY="+key+"\n"), 0o644)
	}
	session := resume
	if session == "" {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		session = "fake-" + hex.EncodeToString(b)
	}
	if prompt == "" || !hasRestricted || !hasStream || !hasTools {
		emit(map[string]any{"type": "result", "subtype": "error_during_execution", "is_error": true, "result": "bad arguments", "session_id": session})
		os.Exit(1)
	}
	if os.Getenv("ANTHROPIC_API_KEY") == "" && os.Getenv("FAKE_CLAUDE_LOGIN") != "1" {
		emit(map[string]any{"type": "result", "subtype": "error_during_execution", "is_error": true, "result": "Invalid API key", "session_id": session})
		os.Exit(1)
	}
	dir, _ := os.Getwd()
	film := filepath.Join(dir, "film.js")
	appendFile := func(s string) {
		f, err := os.OpenFile(film, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = f.WriteString(s)
			f.Close()
		}
	}
	if strings.Contains(prompt, "SLOW") {
		time.Sleep(30 * time.Second)
	}
	emit(map[string]any{"type": "system", "subtype": "init", "session_id": session, "model": model})
	emit(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
		map[string]any{"type": "text", "text": "กำลังแก้ film.js"},
		map[string]any{"type": "tool_use", "name": "Edit", "input": map[string]any{"file_path": film}},
	}}})
	emit(map[string]any{"type": "user", "message": map[string]any{"content": []any{
		map[string]any{"type": "tool_result", "is_error": false, "content": "ok"},
	}}})

	first := strings.TrimSpace(strings.SplitN(strings.TrimPrefix(prompt, "คำขอแก้ฟิล์มจากเจ้าของ (edit request from the owner):\n"), "\n", 2)[0])
	switch {
	case strings.Contains(prompt, "vo/dur.json now holds"):
		appendFile("\n// VO table updated\n")
	case strings.Contains(prompt, "USAGELIMIT"):
		emit(map[string]any{"type": "result", "subtype": "success", "is_error": true, "result": "Claude AI usage limit reached|1764900000", "session_id": session, "num_turns": 1})
		os.Exit(1)
	case strings.Contains(prompt, "NOCHANGE"):
	case strings.Contains(prompt, "FAIL"):
		appendFile("\n// half-done edit\n")
		emit(map[string]any{"type": "result", "subtype": "error_max_budget_usd", "is_error": true, "result": "", "session_id": session, "total_cost_usd": 0.0123, "num_turns": 3})
		os.Exit(1)
	case strings.Contains(prompt, "NARRATION"):
		p := filepath.Join(dir, "vo", "lines.json")
		if b, err := os.ReadFile(p); err == nil {
			s := string(b)
			if i := strings.Index(s, `"text"`); i >= 0 {
				if j := strings.Index(s[i:], `:`); j >= 0 {
					k := i + j + 1
					for k < len(s) && s[k] == ' ' {
						k++
					}
					if k < len(s) && s[k] == '"' {
						if e := strings.Index(s[k+1:], `"`); e >= 0 {
							s = s[:k+1] + "บรรทัดใหม่ที่ถูกแก้" + s[k+1+e:]
						}
					}
				}
			}
			_ = os.WriteFile(p, []byte(s), 0o644)
		}
	default:
		appendFile("\n// edit: " + first + "\n")
	}
	emit(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "แก้แล้ว: " + first,
		"session_id": session, "total_cost_usd": 0.0123, "num_turns": 3})
}
