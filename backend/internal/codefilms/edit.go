package codefilms

// Phase 3: carry out an edit request. The worker runs Claude Code headless in the film's folder
// (claude.go), then the phase 2 build (build.go); a success is a new version. Every edit keeps a
// zip of the folder's source files taken just before it ran (snapshot.go): a failed edit puts the
// folder back, and "revert" puts it back to that state later.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

const minSecondPassBudget = 0.10

// editPrompt is what Claude is asked. It never starts with "-" (it follows -p).
func editPrompt(request string) string {
	return "คำขอแก้ฟิล์มจากเจ้าของ (edit request from the owner):\n" + strings.TrimSpace(request)
}

// editSystem is appended to Claude Code's own system prompt.
func editSystem(lib string) string {
	s := `You edit the short film in the current folder. It was made with the Lemo-Opuscar library (a film drawn in code, voiced, mixed and subtitled).
The owner writes from a web page and cannot answer questions: do the edit, do not ask.
- Change only files in this folder. Never edit out/, stills/, the .mp4, poster.*, cover.jpg or the .srt files (build.sh writes them; cover.js, which draws the cover, you may edit), and do not edit build.sh unless the request is about the build.
- You cannot run commands. After you finish, the app runs "sh build.sh" (picture, mix, -14 LUFS master, subtitles, readcheck), so keep film.js a pure function of time t and keep the T timeline and the VO table consistent.
- The narration lines are in vo/lines.json: "text" is what is shown and subtitled, "say" is what is spoken (write numbers in Thai words). When you change a line the app voices it again and then asks you to update the VO table from vo/dur.json.
- Never add a fact that FACTS.md does not support; say so in your reply instead.
- Update TREATMENT.md when the structure of the film changes.
`
	if lib != "" {
		s += "- The library is at " + lib + " (read only): DIRECTOR.md, TECHNIQUE.md and styles/<slug>/STYLE.md are its guides.\n"
	}
	s += "Finish with a short reply IN THAI to the owner: what you changed (the files, the times in the film) and anything you could not do."
	return s
}

// FailInterruptedEdits marks edits left running by a worker that stopped. Called when the worker starts.
func (b *Builder) FailInterruptedEdits(ctx context.Context) (int64, error) {
	return b.q.FailInterruptedCodeFilmEdits(ctx, "The worker stopped while this edit was running: send it again.")
}

// editRec is the edit row as the worker builds it up.
type editRec struct {
	b       *Builder
	ctx     context.Context // not cancelled by a worker shutdown
	id      pgtype.UUID
	session string
	reply   string
	changed string
	errMsg  string
	cost    *float64
	turns   int32
	voice   bool
	version pgtype.UUID
	out     *logTail
}

func (e *editRec) addCost(c *float64) {
	if c == nil {
		return
	}
	v := *c
	if e.cost != nil {
		v += *e.cost
	}
	e.cost = &v
}

func (e *editRec) spent() float64 {
	if e.cost == nil {
		return 0
	}
	return *e.cost
}

func (e *editRec) save(status string) {
	logText := ""
	if e.out != nil {
		logText = e.out.String()
	}
	err := e.b.q.SaveCodeFilmEdit(e.ctx, sqlc.SaveCodeFilmEditParams{
		ID: e.id, Status: status, SessionID: e.session, Reply: e.reply, CostUsd: e.cost, Turns: e.turns,
		Log: logText, ChangedFiles: e.changed, Voice: e.voice, VersionID: e.version, Error: e.errMsg,
	})
	if err != nil {
		log.Printf("code film edit %s: save %s: %v", pgconv.UUIDString(e.id), status, err)
	}
}

func (e *editRec) fail(msg string) {
	e.errMsg = msg
	e.save("failed")
}

// claudeReason says why a run did not succeed ("" = it did).
func claudeReason(res *ClaudeResult, runErr error, budget float64) string {
	switch {
	case res != nil && res.IsError:
		switch res.Subtype {
		case "error_max_budget_usd":
			return fmt.Sprintf("ใช้ถึงเพดานต่อคำสั่ง $%.2f แล้ว Claude จึงหยุด (ไฟล์ถูกคืนกลับเป็นเดิม)", budget)
		case "error_max_turns":
			return fmt.Sprintf("Claude ทำถึงจำนวนรอบสูงสุด (%d) แล้วยังไม่เสร็จ", EditMaxTurns)
		}
		msg := strings.TrimSpace(res.Result)
		if len(res.Errors) > 0 {
			msg = strings.TrimSpace(msg + " " + strings.Join(res.Errors, "; "))
		}
		if msg == "" {
			msg = res.Subtype
		}
		if m := claudeAccountReason(msg); m != "" {
			return m
		}
		return "Claude หยุดโดยไม่สำเร็จ: " + clip(msg, 500)
	case runErr != nil:
		return runErr.Error()
	case res == nil:
		return "Claude จบโดยไม่ส่งผลลัพธ์กลับมา"
	}
	return ""
}

// claudePass runs Claude once, pushing its log to the edit row while it works. It returns the
// result and the reason it failed ("" = success). Session and cost are recorded on e either way.
func (b *Builder) claudePass(ctx context.Context, e *editRec, bin, dir, key string, run ClaudeRun) (*ClaudeResult, string) {
	stream := newClaudeStream(dir, e.out)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(logFlushEvery)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if s, dirty := e.out.take(); dirty {
					_ = b.q.SetCodeFilmEditLog(e.ctx, sqlc.SetCodeFilmEditLogParams{ID: e.id, Log: s})
				}
			}
		}
	}()
	runErr := runClaude(ctx, b.editLimit, bin, dir, claudeArgs(run), claudeEnv(key), stream)
	close(stop)
	<-done
	if s := stream.Session(); s != "" {
		e.session = s
	}
	res := stream.Result()
	if res != nil {
		e.addCost(res.TotalCostUSD)
		e.turns += int32(res.NumTurns)
	}
	return res, claudeReason(res, runErr, run.Budget)
}

// RunEdit carries out one queued edit. It returns nil whatever the outcome (stored on the edit):
// an edit is never retried by the queue.
func (b *Builder) RunEdit(ctx context.Context, editID string) error {
	id, err := pgconv.ParseUUID(editID)
	if err != nil {
		return nil
	}
	if _, err := b.q.TakeCodeFilmEdit(ctx, id); err != nil {
		return nil // swept, or it already ran
	}
	dbctx := context.WithoutCancel(ctx)
	e := &editRec{b: b, ctx: dbctx, id: id, out: newLogTail(maxLogBytes)}
	edit, err := b.q.GetCodeFilmEdit(ctx, id)
	if err != nil {
		e.fail("Could not load the edit: " + err.Error())
		return nil
	}
	e.session = edit.SessionID
	film, err := b.q.GetCodeFilm(ctx, edit.FilmID)
	if err != nil {
		e.fail("The film was deleted.")
		return nil
	}
	fid := film.ID

	b.mu.Lock()
	defer b.mu.Unlock()
	_ = b.q.SetCodeFilmPhase(dbctx, sqlc.SetCodeFilmPhaseParams{ID: fid, Status: "editing"})
	// failEdit: the film itself is unchanged, so it goes back to ready.
	failEdit := func(msg string) {
		e.fail(msg)
		b.finishFilm(dbctx, fid, "ready", "", "")
	}

	dir, err := b.filmDir(ctx, film)
	if err != nil {
		failEdit(err.Error())
		return nil
	}
	own, err := zipSource(dir)
	if err != nil {
		failEdit(err.Error())
		return nil
	}
	if err := b.q.SetCodeFilmEditSnapshot(dbctx, sqlc.SetCodeFilmEditSnapshotParams{ID: id, Snapshot: own}); err != nil {
		failEdit("Could not keep a copy of the folder: " + err.Error())
		return nil
	}
	before := snapshot(dir, film.Folder, false)

	switch edit.Kind {
	case "revert":
		snap, err := b.q.GetCodeFilmEditSnapshot(ctx, edit.RevertsID)
		if err != nil || len(snap) == 0 {
			failEdit("There is nothing to restore: the edit has no saved copy of the folder.")
			return nil
		}
		if err := restoreSource(dir, snap); err != nil {
			_ = restoreSource(dir, own)
			failEdit(err.Error())
			return nil
		}
		target, _ := b.q.GetCodeFilmEdit(ctx, edit.RevertsID)
		e.reply = fmt.Sprintf("คืนไฟล์ในโฟลเดอร์กลับเป็นก่อนคำสั่ง #%d", target.Number)
		fmt.Fprintln(e.out, e.reply)
	default:
		key := ""
		if edit.Auth != AuthLogin {
			k, _ := b.q.GetSetting(ctx, SettingAnthropicKey)
			key = strings.TrimSpace(k)
		}
		if edit.Auth != AuthLogin && key == "" {
			failEdit("No Anthropic API key is set in Settings → Code films.")
			return nil
		}
		claudeSetting, _ := b.q.GetSetting(ctx, SettingClaude)
		bin, err := FindClaude(claudeSetting)
		if err != nil {
			failEdit(capitalize(err.Error()) + ".")
			return nil
		}
		lib := LibFromBuildSh(dir)
		res, problem := b.claudePass(ctx, e, bin, dir, key, ClaudeRun{
			Prompt: editPrompt(edit.Request), Resume: edit.SessionID, Model: edit.Model, Budget: edit.BudgetUsd,
			Lib: lib, System: editSystem(lib),
		})
		if problem != "" {
			// The film goes back as it was; what was spent stays on the edit.
			if err := restoreSource(dir, own); err != nil {
				problem += " (และคืนไฟล์เดิมไม่สำเร็จ: " + err.Error() + ")"
			}
			failEdit(problem)
			return nil
		}
		e.reply = strings.TrimSpace(res.Result)
	}

	after := snapshot(dir, film.Folder, false)
	changed := changedFiles(before, after)
	e.changed = changed
	if changed == "" {
		e.save("done")
		b.finishFilm(dbctx, fid, "ready", "", "")
		return nil
	}
	e.voice = edit.Kind == "edit" && fileChanged(before, after, "vo/lines.json")
	e.save("building")
	_ = b.q.SetCodeFilmPhase(dbctx, sqlc.SetCodeFilmPhaseParams{ID: fid, Status: "building"})
	_ = b.q.SetCodeFilmBuildLog(dbctx, sqlc.SetCodeFilmBuildLogParams{ID: fid, BuildLog: ""})

	durBefore, _ := os.ReadFile(filepath.Join(dir, "vo", "dur.json"))
	vid, blog, err := b.buildLocked(ctx, fid, e.voice, edit.Kind)
	if errors.Is(err, errFilmGone) {
		e.fail("The film was deleted.")
		return nil
	}
	if err != nil {
		e.fail("build ไม่ผ่าน: " + err.Error() + " (ไฟล์ที่แก้แล้วยังอยู่ในโฟลเดอร์: สั่งต่อเพื่อให้แก้ หรือกดย้อนกลับ)")
		b.finishFilm(dbctx, fid, "failed", blog, err.Error())
		return nil
	}
	e.version = vid

	// The build voiced the narration again: the VO table at the top of film.js must follow vo/dur.json.
	if edit.Kind == "edit" && e.voice {
		durAfter, _ := os.ReadFile(filepath.Join(dir, "vo", "dur.json"))
		if string(durAfter) != string(durBefore) {
			blog = b.secondPass(ctx, e, edit, film, dir, string(durAfter), blog)
		}
	}
	e.save("done")
	b.finishFilm(dbctx, fid, "ready", blog, "")
	return nil
}

// secondPass asks Claude (same conversation) to bring the VO table in step with the new durations,
// then builds again. Failing here keeps the first version: the film was built. It returns the log of the
// last build.
func (b *Builder) secondPass(ctx context.Context, e *editRec, edit sqlc.GetCodeFilmEditRow, film sqlc.CodeFilm, dir, dur, blog string) string {
	dbctx := e.ctx
	remaining := edit.BudgetUsd - e.spent()
	if remaining < minSecondPassBudget {
		e.reply = strings.TrimSpace(e.reply + "\n\n(ปรับตาราง VO ไม่ได้: เพดานต่อคำสั่งเหลือไม่พอ)")
		return blog
	}
	key := ""
	if edit.Auth != AuthLogin {
		k, _ := b.q.GetSetting(ctx, SettingAnthropicKey)
		key = strings.TrimSpace(k)
	}
	claudeSetting, _ := b.q.GetSetting(ctx, SettingClaude)
	bin, err := FindClaude(claudeSetting)
	if err != nil {
		e.errMsg = "ปรับตาราง VO ไม่ได้: " + err.Error()
		return blog
	}
	_ = b.q.SetCodeFilmPhase(dbctx, sqlc.SetCodeFilmPhaseParams{ID: film.ID, Status: "editing"})
	copyBefore, zerr := zipSource(dir) // the folder as it was built: what a failed pass goes back to
	before := snapshot(dir, film.Folder, false)
	lib := LibFromBuildSh(dir)
	prompt := "The narration was voiced again by the build. vo/dur.json now holds:\n" + dur +
		"\nUpdate the VO table at the top of film.js (dur, and t where a line would now overlap the next) to match. " +
		"Change nothing else. Reply in one short Thai sentence."
	fmt.Fprintln(e.out, "\n— ปรับตาราง VO ตามเสียงที่อัดใหม่ —")
	res, problem := b.claudePass(ctx, e, bin, dir, key, ClaudeRun{
		Prompt: prompt, Resume: e.session, Model: edit.Model, Budget: remaining, Lib: lib, System: editSystem(lib),
	})
	if problem == "" && res != nil {
		if r := strings.TrimSpace(res.Result); r != "" {
			e.reply = strings.TrimSpace(e.reply + "\n\n" + r)
		}
	}
	fail := func(msg string) string {
		if zerr == nil {
			_ = restoreSource(dir, copyBefore)
		}
		e.errMsg = "ปรับตาราง VO ไม่สำเร็จ (ใช้ฟิล์มจาก build แรก): " + msg
		_ = b.q.SetCodeFilmPhase(dbctx, sqlc.SetCodeFilmPhaseParams{ID: film.ID, Status: "editing"})
		return blog
	}
	if problem != "" {
		return fail(problem)
	}
	changed := changedFiles(before, snapshot(dir, film.Folder, false))
	if changed == "" {
		return blog
	}
	e.changed = strings.TrimSpace(e.changed + "\n" + changed)
	_ = b.q.SetCodeFilmPhase(dbctx, sqlc.SetCodeFilmPhaseParams{ID: film.ID, Status: "building"})
	_ = b.q.SetCodeFilmBuildLog(dbctx, sqlc.SetCodeFilmBuildLogParams{ID: film.ID, BuildLog: ""})
	vid, blog2, err := b.buildLocked(ctx, film.ID, false, "edit")
	if errors.Is(err, errFilmGone) {
		return blog
	}
	if err != nil {
		e.errMsg = "build ครั้งที่สองไม่ผ่าน (ใช้ฟิล์มจาก build แรก): " + err.Error()
		return blog
	}
	e.version = vid
	return blog2
}

// fileChanged: the file was added, removed or changed between two snapshots.
func fileChanged(before, after map[string]fileStamp, rel string) bool {
	b, okB := before[rel]
	a, okA := after[rel]
	return okB != okA || b.size != a.size || !b.mod.Equal(a.mod)
}

// claudeAccountReason turns a usage-limit or not-signed-in message of claude into a Thai sentence that
// says what to do ("" = it is neither). Claude's own words stay in the parentheses.
func claudeAccountReason(msg string) string {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "usage limit"):
		return "โควตาการใช้ Claude ของแพ็กเกจหมดชั่วคราว ลองใหม่ภายหลัง (ข้อความจาก Claude: " + clip(msg, 300) + ")"
	case strings.Contains(low, "not logged in"), strings.Contains(low, "/login"), strings.Contains(low, "expired"):
		return "Claude ในเครื่องนี้ยังไม่ได้ล็อกอินหรือหมดอายุ: เปิด PowerShell แล้วรัน claude auth login (ข้อความจาก Claude: " + clip(msg, 300) + ")"
	}
	return ""
}
