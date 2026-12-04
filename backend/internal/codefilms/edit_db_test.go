package codefilms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/spendcap"
)

// buildFakeClaude compiles testdata/fakeclaude (a stand-in for the claude program: no network, no
// money) into a temporary folder and returns its path.
func buildFakeClaude(t *testing.T) string {
	t.Helper()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not on PATH: cannot build the fake claude")
	}
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(t.TempDir(), name)
	cmd := exec.Command(goBin, "build", "-o", out, "./testdata/fakeclaude")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the fake claude: %v\n%s", err, b)
	}
	return out
}

// TestCodeFilmEditAgainstPostgres runs edit requests with a FAKE claude and a fake build.sh: the
// refusals, a normal edit, a follow-up (--resume), a failed edit (the folder goes back), an edit
// that changes nothing, an edit of the narration (voiced build, then the VO table pass and a second
// build), a revert, the lock and the spending limit. Skipped unless TEST_DATABASE_URL points at a
// THROWAWAY database made from db/schema.sql.
func TestCodeFilmEditAgainstPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	if _, err := FindShell(""); err != nil {
		t.Skip("no sh on this machine:", err)
	}
	fake := buildFakeClaude(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	q := sqlc.New(pool)
	set := func(k, v string) { _ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: k, Value: v}) }

	store := clipstore.NewDisk(t.TempDir(), nil)
	var profileID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP code film edit', 'x') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)
	pid, _ := pgconv.ParseUUID(profileID)
	film, err := q.CreateCodeFilm(ctx, sqlc.CreateCodeFilmParams{ProfileID: pid, Folder: "tmp-film", Title: "TMP film"})
	if err != nil {
		t.Fatal(err)
	}
	filmID := pgconv.UUIDString(film.ID)
	root := t.TempDir()
	set(SettingRoot, root)
	set(SettingClaude, fake)
	set(SettingAnthropicKey, "")
	set(spendcap.KeyCap, "")
	defer func() {
		set(SettingRoot, "")
		set(SettingClaude, "")
		set(SettingAnthropicKey, "")
		set(spendcap.KeyCap, "")
	}()

	dir := filepath.Join(root, "tmp-film")
	_ = os.MkdirAll(filepath.Join(dir, "vo"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "src.bin"), testMP4(12000, 1080, 1920, 0), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "film.js"), []byte("// film\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "TREATMENT.md"), []byte("# Edited — Treatment\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "vo", "lines.json"), []byte(`[{"text": "เดิม", "say": "เดิม"}]`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "vo", "dur.json"), []byte("[0]"), 0o644)
	script := strings.Join([]string{
		"set -e",
		`echo "VOICE=$VOICE"`,
		"cp src.bin tmp-film.mp4",
		`printf '1\n00:00:00,000 --> 00:00:01,000\nhi\n' > subtitles_th.srt`,
		`if [ "$VOICE" = 1 ]; then echo "[9]" > vo/dur.json; fi`,
		`echo "    I:         -14.0 LUFS"`,
		`echo "done: tmp-film.mp4"`,
	}, "\n") + "\n"
	_ = os.WriteFile(filepath.Join(dir, "build.sh"), []byte(script), 0o755)
	filmJS := filepath.Join(dir, "film.js")
	readJS := func() string { b, _ := os.ReadFile(filmJS); return string(b) }

	fq := &fakeQueue{}
	api := httptest.NewServer(NewHandler(q, store).WithQueue(fq).Routes())
	defer api.Close()
	post := func(path, body string) (int, map[string]any) {
		res, err := http.Post(api.URL+"/"+filmID+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	edit := func(request, parent string) (int, map[string]any) {
		b, _ := json.Marshal(map[string]string{"request": request, "parentId": parent})
		return post("/edits", string(b))
	}
	errField := func(out map[string]any, field string) bool {
		m, _ := out["errors"].(map[string]any)
		_, ok := m[field]
		return ok
	}
	editID := func(out map[string]any) string {
		e, _ := out["edit"].(map[string]any)
		id, _ := e["id"].(string)
		return id
	}
	getEdit := func(id string) map[string]any {
		res, err := http.Get(api.URL + "/" + filmID + "/edits/" + id)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return out["edit"]
	}
	b := NewBuilder(q, store)
	run := func(id string) map[string]any {
		if err := b.RunEdit(ctx, id); err != nil {
			t.Fatal(err)
		}
		return getEdit(id)
	}
	filmStatus := func() string { f, _ := q.GetCodeFilm(ctx, film.ID); return f.Status }
	versionCount := func() int { v, _ := q.ListCodeFilmVersions(ctx, film.ID); return len(v) }

	// --- refusals ------------------------------------------------------------------------------
	if code, out := edit("  ", ""); code != 422 || !errField(out, "request") {
		t.Fatalf("an empty request: %d %v", code, out)
	}
	if code, out := edit(strings.Repeat("ก", MaxRequestRunes+1), ""); code != 422 || !errField(out, "request") {
		t.Fatalf("a request that is too long: %d %v", code, out)
	}
	if code, out := edit("shorter", ""); code != 422 || !errField(out, "key") {
		t.Fatalf("no key: %d %v", code, out)
	}
	set(SettingAnthropicKey, "sk-test-not-real")
	if code, out := edit("shorter", "not-an-id"); code != 422 || !errField(out, "parentId") {
		t.Fatalf("a bad parentId: %d %v", code, out)
	}
	set(SettingClaude, filepath.Join(root, "no-such-claude"))
	if code, _ := edit("shorter", ""); code != 422 {
		t.Fatalf("a claude program that does not exist: %d", code)
	}
	set(SettingClaude, fake)
	set(spendcap.KeyCap, "1")
	if code, out := edit("shorter", ""); code != 402 {
		t.Fatalf("the budget ($2) is above a $1 limit: %d %v", code, out)
	}
	set(spendcap.KeyCap, "")
	if versionCount() != 0 || filmStatus() == "editing" {
		t.Fatal("a refused request left something behind")
	}

	// The film's own state says whether edits can be sent.
	res, _ := http.Get(api.URL + "/" + filmID)
	var detail struct {
		Film struct {
			EditReady   bool   `json:"editReady"`
			EditProblem string `json:"editProblem"`
		} `json:"film"`
	}
	_ = json.NewDecoder(res.Body).Decode(&detail)
	res.Body.Close()
	if !detail.Film.EditReady || detail.Film.EditProblem != "" {
		t.Fatalf("editReady: %+v", detail.Film)
	}

	// --- a normal edit -------------------------------------------------------------------------
	js0 := readJS()
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_CLAUDE_ARGS", argsFile)
	code, out := edit("make the hook shorter", "")
	if code != 202 || len(fq.edits) != 1 || editID(out) != fq.edits[0] {
		t.Fatalf("start: %d %v", code, out)
	}
	if filmStatus() != "editing" {
		t.Fatalf("the film must be locked: %s", filmStatus())
	}
	if code, _ := edit("another", ""); code != 409 {
		t.Fatalf("a second edit while one is queued: %d", code)
	}
	if code, _ := post("/build", `{}`); code != 409 {
		t.Fatalf("a build while an edit is queued: %d", code)
	}
	e1 := run(editID(out))
	if e1["status"] != "done" || e1["costUsd"] != 0.0123 || e1["turns"] != float64(3) || e1["kind"] != "edit" ||
		e1["reply"] != "แก้แล้ว: make the hook shorter" || e1["versionNumber"] != float64(1) || e1["hasSnapshot"] != true || e1["sessionId"] == "" ||
		!strings.Contains(e1["changedFiles"].(string), "film.js") {
		t.Fatalf("edit 1: %+v", e1)
	}
	if !strings.Contains(e1["log"].(string), "✎ Edit film.js") {
		t.Fatalf("edit 1 log:\n%v", e1["log"])
	}
	js1 := readJS()
	if !strings.Contains(js1, "// edit: make the hook shorter") || filmStatus() != "ready" {
		t.Fatalf("film.js after edit 1: %q, status %s", js1, filmStatus())
	}
	versions, _ := q.ListCodeFilmVersions(ctx, film.ID)
	if len(versions) != 1 || versions[0].Source != "edit" {
		t.Fatalf("versions: %+v", versions)
	}
	if stored, _ := os.ReadFile(argsFile); !strings.Contains(string(stored), "--restricted") || strings.Contains(string(stored), "--resume") {
		t.Fatalf("args of a new conversation:\n%s", stored)
	}
	session1 := e1["sessionId"].(string)

	// --- a follow-up continues the conversation ---------------------------------------------------
	code, out = edit("and the end too", editID(map[string]any{"edit": e1}))
	if code != 202 {
		t.Fatalf("follow-up: %d %v", code, out)
	}
	e2 := run(editID(out))
	stored, _ := os.ReadFile(argsFile)
	if e2["status"] != "done" || e2["parentNumber"] != float64(1) || !strings.Contains(string(stored), "--resume\n"+session1+"\n") {
		t.Fatalf("follow-up: %+v\nargs:\n%s", e2, stored)
	}
	js2 := readJS()

	// --- a failed edit puts the folder back -------------------------------------------------------
	nBefore := versionCount()
	code, out = edit("please FAIL", "")
	if code != 202 {
		t.Fatalf("fail start: %d %v", code, out)
	}
	eF := run(editID(out))
	if eF["status"] != "failed" || eF["costUsd"] != 0.0123 || !strings.Contains(eF["error"].(string), "$2.00") ||
		eF["versionId"] != "" || versionCount() != nBefore || readJS() != js2 || filmStatus() != "ready" {
		t.Fatalf("failed edit: %+v\nfilm.js %q status %s", eF, readJS(), filmStatus())
	}
	if !strings.Contains(eF["log"].(string), "error_max_budget_usd") {
		t.Fatalf("log of the failed edit:\n%v", eF["log"])
	}

	// --- an edit that changes nothing -------------------------------------------------------------
	code, out = edit("NOCHANGE", "")
	if code != 202 {
		t.Fatalf("nochange start: %d %v", code, out)
	}
	eN := run(editID(out))
	if eN["status"] != "done" || eN["changedFiles"] != "" || eN["versionId"] != "" || versionCount() != nBefore || filmStatus() != "ready" {
		t.Fatalf("no-change edit: %+v", eN)
	}

	// --- the narration: a voiced build, then the VO table pass and a second build -----------------
	code, out = edit("NARRATION rewrite the first line", "")
	if code != 202 {
		t.Fatalf("narration start: %d %v", code, out)
	}
	eV := run(editID(out))
	if eV["status"] != "done" || eV["voice"] != true || eV["error"] != "" || eV["costUsd"] != 0.0246 || eV["turns"] != float64(6) ||
		versionCount() != nBefore+2 || eV["versionNumber"] != float64(nBefore+2) ||
		!strings.Contains(readJS(), "// VO table updated") || !strings.Contains(eV["reply"].(string), "แก้แล้ว: ") {
		t.Fatalf("narration edit: %+v\nfilm.js %q", eV, readJS())
	}
	if lines, _ := os.ReadFile(filepath.Join(dir, "vo", "lines.json")); !strings.Contains(string(lines), "บรรทัดใหม่ที่ถูกแก้") || !json.Valid(lines) {
		t.Fatalf("lines.json: %s", lines)
	}
	if st, _ := q.GetCodeFilmBuild(ctx, film.ID); st.Status != "ready" || !strings.Contains(st.BuildLog, "VOICE=0") {
		t.Fatalf("the last build was the second pass without voice: %+v", st)
	}

	// --- revert of edit 1 -------------------------------------------------------------------------
	code, out = post("/edits/"+e1["id"].(string)+"/revert", "")
	if code != 202 {
		t.Fatalf("revert: %d %v", code, out)
	}
	nBefore = versionCount()
	eR := run(editID(out))
	if eR["status"] != "done" || eR["revertsNumber"] != float64(1) || versionCount() != nBefore+1 ||
		readJS() != js0 || filmStatus() != "ready" {
		t.Fatalf("revert: %+v\nfilm.js %q", eR, readJS())
	}
	if eR["kind"] != "revert" {
		t.Fatalf("kind: %v", eR["kind"])
	}
	if lines, _ := os.ReadFile(filepath.Join(dir, "vo", "lines.json")); !strings.Contains(string(lines), "เดิม") {
		t.Fatalf("a revert brings back lines.json: %s", lines)
	}
	versions, _ = q.ListCodeFilmVersions(ctx, film.ID)
	if versions[0].Source != "revert" {
		t.Fatalf("latest version: %s", versions[0].Source)
	}
	if code, _ := post("/edits/"+eR["id"].(string)+"/revert", ""); code != 422 {
		t.Fatalf("a revert of a revert: %d", code)
	}

	// --- the daily limit counts the edits ---------------------------------------------------------
	spent := func() float64 {
		// Only this test makes edits, but other packages' tests share the database and make clips: count the edits alone.
		rows, err := q.SpendCodeFilmEditsSince(ctx, pgtype.Timestamptz{Time: spendcap.StartOfDay(time.Now(), time.UTC), Valid: true})
		if err != nil {
			t.Fatal(err)
		}
		return spendcap.EditsUSD(rows)
	}
	base := spent()
	want := 0.0123*4 + 0.0246 // edit 1, follow-up, failed (billed), no-change, narration (two passes)
	if d := base - want; d > 1e-9 || d < -1e-9 {
		t.Fatalf("spent today = %v, want %v", base, want)
	}
	n, _ := q.NextCodeFilmEditNumber(ctx, film.ID)
	if _, err := q.CreateCodeFilmEdit(ctx, sqlc.CreateCodeFilmEditParams{FilmID: film.ID, Number: n, Kind: "edit", Request: "queued", BudgetUsd: 2, Auth: AuthAPIKey}); err != nil {
		t.Fatal(err)
	}
	if d := spent() - base - 2; d > 1e-9 || d < -1e-9 {
		t.Fatalf("a queued edit counts its budget: %v -> %v", base, spent())
	}

	// --- the time limit stops Claude and the folder goes back -------------------------------------
	_, _ = pool.Exec(ctx, `DELETE FROM code_film_edits WHERE status = 'queued'`)
	_ = q.FinishCodeFilmBuild(ctx, sqlc.FinishCodeFilmBuildParams{ID: film.ID, Status: "ready"})
	b.editLimit = 2 * time.Second
	js3 := readJS()
	code, out = edit("SLOW please", "")
	if code != 202 {
		t.Fatalf("slow start: %d %v", code, out)
	}
	t0 := time.Now()
	eS := run(editID(out))
	if eS["status"] != "failed" || !strings.Contains(eS["error"].(string), "longer than") || time.Since(t0) > 25*time.Second || readJS() != js3 || filmStatus() != "ready" {
		t.Fatalf("time limit: %+v after %s", eS, time.Since(t0))
	}

	// A worker that starts again fails what it left running.
	_ = q.FinishCodeFilmBuild(ctx, sqlc.FinishCodeFilmBuildParams{ID: film.ID, Status: "ready"})
	code, out = edit("left running", "")
	if code != 202 {
		t.Fatalf("interrupted start: %d %v", code, out)
	}
	if _, err := q.TakeCodeFilmEdit(ctx, func() pgtype.UUID { u, _ := pgconv.ParseUUID(editID(out)); return u }()); err != nil {
		t.Fatal(err)
	}
	if n, err := b.FailInterruptedEdits(ctx); err != nil || n != 1 {
		t.Fatalf("interrupted edits: %d %v", n, err)
	}
	if e := getEdit(editID(out)); e["status"] != "failed" {
		t.Fatalf("interrupted edit: %v", e["status"])
	}

	// The list has every edit, newest first, without logs.
	res, _ = http.Get(api.URL + "/" + filmID + "/edits")
	var list struct {
		Edits []map[string]any `json:"edits"`
	}
	_ = json.NewDecoder(res.Body).Decode(&list)
	res.Body.Close()
	if len(list.Edits) < 8 || list.Edits[0]["number"].(float64) < list.Edits[1]["number"].(float64) || list.Edits[0]["log"] != nil {
		t.Fatalf("list: %d edits", len(list.Edits))
	}
}

// TestCodeFilmEditLoginAgainstPostgres: the Claude login of the machine instead of an API key (fake claude, fake
// build.sh). Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestCodeFilmEditLoginAgainstPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	if _, err := FindShell(""); err != nil {
		t.Skip("no sh on this machine:", err)
	}
	fake := buildFakeClaude(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	q := sqlc.New(pool)
	set := func(k, v string) { _ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: k, Value: v}) }

	var profileID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP code film login', 'x') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)
	pid, _ := pgconv.ParseUUID(profileID)
	film, err := q.CreateCodeFilm(ctx, sqlc.CreateCodeFilmParams{ProfileID: pid, Folder: "tmp-login", Title: "TMP login film"})
	if err != nil {
		t.Fatal(err)
	}
	filmID := pgconv.UUIDString(film.ID)
	root := t.TempDir()
	set(SettingRoot, root)
	set(SettingClaude, fake)
	set(SettingAnthropicKey, "")
	set(SettingClaudeAuth, AuthLogin)
	set(spendcap.KeyCap, "0.01")
	defer func() {
		for _, k := range []string{SettingRoot, SettingClaude, SettingAnthropicKey, SettingClaudeAuth, spendcap.KeyCap} {
			set(k, "")
		}
	}()
	dir := filepath.Join(root, "tmp-login")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "src.bin"), testMP4(12000, 1080, 1920, 0), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "film.js"), []byte("// film\n"), 0o644)
	script := "set -e\ncp src.bin tmp-login.mp4\necho \"    I:         -14.0 LUFS\"\necho \"done: tmp-login.mp4\"\n"
	_ = os.WriteFile(filepath.Join(dir, "build.sh"), []byte(script), 0o755)

	api := httptest.NewServer(NewHandler(q, clipstore.NewDisk(t.TempDir(), nil)).WithQueue(&fakeQueue{}).Routes())
	defer api.Close()
	getJSON := func(path string) map[string]any {
		res, err := http.Get(api.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return out
	}
	postEdit := func(request string) (int, map[string]any) {
		b, _ := json.Marshal(map[string]string{"request": request})
		res, err := http.Post(api.URL+"/"+filmID+"/edits", "application/json", strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	b := NewBuilder(q, clipstore.NewDisk(t.TempDir(), nil))
	run := func(out map[string]any) map[string]any {
		e, _ := out["edit"].(map[string]any)
		id, _ := e["id"].(string)
		if err := b.RunEdit(ctx, id); err != nil {
			t.Fatal(err)
		}
		return getJSON("/" + filmID + "/edits/" + id)["edit"].(map[string]any)
	}
	spendRows := func() int {
		rows, err := q.SpendCodeFilmEditsSince(ctx, pgtype.Timestamptz{Time: spendcap.StartOfDay(time.Now(), time.UTC), Valid: true})
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}

	// Not signed in: the film says so, an edit is refused, the check endpoint says no.
	st := getJSON("/claude-auth")
	if st["auth"] != "login" || st["loggedIn"] != false || !strings.Contains(st["problem"].(string), "not signed in") {
		t.Fatalf("claude-auth (logged out): %v", st)
	}
	f := getJSON("/" + filmID)["film"].(map[string]any)
	if f["editReady"] != false || f["editAuth"] != "login" || !strings.Contains(f["editProblem"].(string), "claude auth login") {
		t.Fatalf("film (logged out): %v", f)
	}
	if code, out := postEdit("shorter"); code != 422 {
		t.Fatalf("an edit while signed out: %d %v", code, out)
	}

	// Signed in: no API key is needed, the check refreshes the cached answer.
	t.Setenv("FAKE_CLAUDE_LOGIN", "1")
	st = getJSON("/claude-auth")
	if st["loggedIn"] != true || st["authMethod"] != "claude.ai" || st["email"] != "fake@example.com" || st["problem"] != "" {
		t.Fatalf("claude-auth (logged in): %v", st)
	}
	if f = getJSON("/" + filmID)["film"].(map[string]any); f["editReady"] != true {
		t.Fatalf("film (logged in): %v", f)
	}
	t.Setenv("ANTHROPIC_API_KEY", "inherited-must-not-reach-claude")
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_CLAUDE_ARGS", argsFile)
	// A cap of $0.01 does not refuse a login edit (its budget is $2), and the edit is not counted in it.
	rowsBefore := spendRows()
	code, out := postEdit("make the hook shorter")
	if code != 202 {
		t.Fatalf("login edit under a $0.01 limit: %d %v", code, out)
	}
	e1 := run(out)
	if e1["status"] != "done" || e1["auth"] != "login" || e1["costUsd"] != 0.0123 {
		t.Fatalf("login edit: %+v", e1)
	}
	if stored, _ := os.ReadFile(argsFile); !strings.Contains(string(stored), "\nKEY=no\n") {
		t.Fatalf("claude must see no API key in login mode:\n%s", stored)
	}
	if after := spendRows(); after != rowsBefore {
		t.Fatalf("the daily limit counted a login edit: %d rows before, %d after", rowsBefore, after)
	}

	// The subscription's usage limit becomes a Thai sentence.
	code, out = postEdit("please USAGELIMIT")
	if code != 202 {
		t.Fatalf("usage limit start: %d %v", code, out)
	}
	e2 := run(out)
	if e2["status"] != "failed" || !strings.HasPrefix(e2["error"].(string), "โควตาการใช้ Claude ของแพ็กเกจหมดชั่วคราว") ||
		!strings.Contains(e2["error"].(string), "usage limit reached") {
		t.Fatalf("usage limit: %+v", e2)
	}
}
