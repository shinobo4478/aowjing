package codefilms

// Phase 3 API: edit requests on a film (Claude Code runs in the film's folder, then the phase 2
// build) and reverting one. The worker does the work (edit.go); these routes only check, lock the
// film, create the edit row and queue it.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/spendcap"
)

// editDTO is one edit request (or revert) of a film. Log only comes with a single edit.
type editDTO struct {
	ID            string   `json:"id"`
	Number        int      `json:"number"`
	Kind          string   `json:"kind"`
	Request       string   `json:"request"`
	ParentNumber  int      `json:"parentNumber"`
	RevertsNumber int      `json:"revertsNumber"`
	Status        string   `json:"status"`
	SessionID     string   `json:"sessionId"`
	Model         string   `json:"model"`
	Reply         string   `json:"reply"`
	CostUsd       *float64 `json:"costUsd"`
	BudgetUsd     float64  `json:"budgetUsd"`
	Turns         int      `json:"turns"`
	ChangedFiles  string   `json:"changedFiles"`
	Voice         bool     `json:"voice"`
	VersionID     string   `json:"versionId"`
	VersionNumber int      `json:"versionNumber"`
	Error         string   `json:"error"`
	HasSnapshot   bool     `json:"hasSnapshot"`
	Auth          string   `json:"auth"`
	CreatedAt     string   `json:"createdAt"`
	StartedAt     string   `json:"startedAt"`
	FinishedAt    string   `json:"finishedAt"`
	Log           *string  `json:"log,omitempty"`
}

func editFromList(e sqlc.ListCodeFilmEditsRow) editDTO {
	return editDTO{
		ID: pgconv.UUIDString(e.ID), Number: int(e.Number), Kind: e.Kind, Request: e.Request,
		ParentNumber: int(e.ParentNumber), RevertsNumber: int(e.RevertsNumber), Status: e.Status,
		SessionID: e.SessionID, Model: e.Model, Reply: e.Reply, CostUsd: e.CostUsd, BudgetUsd: e.BudgetUsd,
		Turns: int(e.Turns), ChangedFiles: e.ChangedFiles, Voice: e.Voice, VersionID: uuidOrEmpty(e.VersionID),
		VersionNumber: int(e.VersionNumber), Error: e.Error, HasSnapshot: e.HasSnapshot, Auth: e.Auth,
		CreatedAt: pgconv.TimeString(e.CreatedAt), StartedAt: pgconv.TimeString(e.StartedAt), FinishedAt: pgconv.TimeString(e.FinishedAt),
	}
}

func uuidOrEmpty(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return pgconv.UUIDString(u)
}

// editDetail is one edit with its log (the numbers of the edits and the version it names are looked up).
func (h *Handler) editDetail(ctx context.Context, e sqlc.GetCodeFilmEditRow) editDTO {
	logText := e.Log
	d := editDTO{
		ID: pgconv.UUIDString(e.ID), Number: int(e.Number), Kind: e.Kind, Request: e.Request, Status: e.Status,
		SessionID: e.SessionID, Model: e.Model, Reply: e.Reply, CostUsd: e.CostUsd, BudgetUsd: e.BudgetUsd,
		Turns: int(e.Turns), ChangedFiles: e.ChangedFiles, Voice: e.Voice, VersionID: uuidOrEmpty(e.VersionID),
		Error: e.Error, HasSnapshot: e.HasSnapshot, Auth: e.Auth, Log: &logText,
		CreatedAt: pgconv.TimeString(e.CreatedAt), StartedAt: pgconv.TimeString(e.StartedAt), FinishedAt: pgconv.TimeString(e.FinishedAt),
	}
	if e.ParentID.Valid {
		if p, err := h.q.GetCodeFilmEdit(ctx, e.ParentID); err == nil {
			d.ParentNumber = int(p.Number)
		}
	}
	if e.RevertsID.Valid {
		if p, err := h.q.GetCodeFilmEdit(ctx, e.RevertsID); err == nil {
			d.RevertsNumber = int(p.Number)
		}
	}
	if e.VersionID.Valid {
		if v, err := h.q.GetCodeFilmVersion(ctx, sqlc.GetCodeFilmVersionParams{ID: e.VersionID, FilmID: e.FilmID}); err == nil {
			d.VersionNumber = int(v.Number)
		}
	}
	return d
}

func writeFieldError(w http.ResponseWriter, field, msg string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": msg, "errors": map[string]string{field: msg}})
}

// editProblem says what is missing for an edit on this film ("" = ready): the owner sees it on the page.
func (h *Handler) editProblem(ctx context.Context, d filmDTO, needKey bool) string {
	switch {
	case d.SourceDir == "":
		return "Set the film root folder in Settings → Code films first."
	case !d.SourceDirExists:
		return "The folder " + d.SourceDir + " is not on the computer that runs the app, so it cannot be edited here."
	}
	if st, err := os.Stat(filepath.Join(d.SourceDir, "build.sh")); err != nil || st.IsDir() {
		return "The folder " + d.SourceDir + " has no build.sh."
	}
	shSetting, _ := h.q.GetSetting(ctx, SettingShell)
	if _, err := FindShell(shSetting); err != nil {
		return capitalize(err.Error()) + "."
	}
	if needKey {
		authSetting, _ := h.q.GetSetting(ctx, SettingClaudeAuth)
		login := ClaudeAuth(authSetting) == AuthLogin
		if key, _ := h.q.GetSetting(ctx, SettingAnthropicKey); !login && strings.TrimSpace(key) == "" {
			return "Put your Anthropic API key in Settings → Code films first."
		}
		claudeSetting, _ := h.q.GetSetting(ctx, SettingClaude)
		bin, err := FindClaude(claudeSetting)
		if err != nil {
			return capitalize(err.Error()) + "."
		}
		if login {
			return loginProblem(h.loginStatus(ctx, bin, false))
		}
	}
	return ""
}

func (h *Handler) listEdits(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	rows, err := h.q.ListCodeFilmEdits(r.Context(), film.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list the edits.")
		return
	}
	out := make([]editDTO, len(rows))
	for i, e := range rows {
		out[i] = editFromList(e)
	}
	writeJSON(w, http.StatusOK, map[string]any{"edits": out})
}

// loadEdit reads {editId} and checks it belongs to the film.
func (h *Handler) loadEdit(w http.ResponseWriter, r *http.Request, film sqlc.CodeFilm) (sqlc.GetCodeFilmEditRow, bool) {
	eid, err := pgconv.ParseUUID(chi.URLParam(r, "editId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid edit id.")
		return sqlc.GetCodeFilmEditRow{}, false
	}
	e, err := h.q.GetCodeFilmEdit(r.Context(), eid)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && e.FilmID != film.ID) {
		writeError(w, http.StatusNotFound, "Edit not found.")
		return e, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the edit.")
		return e, false
	}
	return e, true
}

func (h *Handler) getEdit(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	e, ok := h.loadEdit(w, r, film)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"edit": h.editDetail(r.Context(), e)})
}

// startEdit locks the film, creates the edit row and queues it. It answers 202 {edit, film}.
func (h *Handler) startEdit(w http.ResponseWriter, r *http.Request, film sqlc.CodeFilm, p sqlc.CreateCodeFilmEditParams) {
	ctx := r.Context()
	if _, err := h.q.StartCodeFilmEdit(ctx, sqlc.StartCodeFilmEditParams{ID: film.ID, StaleMinutes: buildStaleMinutes}); errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, "A build or an edit of this film is already running.")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to start the edit.")
		return
	}
	releaseFilm := func(msg string) {
		_ = h.q.FinishCodeFilmBuild(ctx, sqlc.FinishCodeFilmBuildParams{ID: film.ID, Status: "failed", BuildError: msg})
	}
	number, err := h.q.NextCodeFilmEditNumber(ctx, film.ID)
	if err != nil {
		releaseFilm("Could not number the edit.")
		writeError(w, http.StatusInternalServerError, "Failed to start the edit.")
		return
	}
	p.FilmID, p.Number = film.ID, number
	id, err := h.q.CreateCodeFilmEdit(ctx, p)
	if err != nil {
		releaseFilm("Could not save the edit.")
		writeError(w, http.StatusInternalServerError, "Failed to save the edit.")
		return
	}
	if err := h.builds.EnqueueCodeFilmEdit(ctx, pgconv.UUIDString(id)); err != nil {
		msg := "Could not queue the edit: " + err.Error()
		_ = h.q.SaveCodeFilmEdit(ctx, sqlc.SaveCodeFilmEditParams{ID: id, Status: "failed", Error: msg})
		releaseFilm(msg)
		writeError(w, http.StatusInternalServerError, "Could not queue the edit (is Redis running?).")
		return
	}
	e, err := h.q.GetCodeFilmEdit(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Edit queued, but failed to reload it.")
		return
	}
	film, err = h.q.GetCodeFilm(ctx, film.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Edit queued, but failed to reload the film.")
		return
	}
	d, err := h.filmDetail(ctx, film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Edit queued, but failed to reload the film.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"edit": h.editDetail(ctx, e), "film": d})
}

// createEdit: POST /code-films/{id}/edits {request, parentId?}.
func (h *Handler) createEdit(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	if h.builds == nil {
		writeError(w, http.StatusServiceUnavailable, "Edits need the job queue, which this server does not have.")
		return
	}
	var body struct {
		Request  string `json:"request"`
		ParentID string `json:"parentId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return
	}
	request := strings.TrimSpace(body.Request)
	if n := utf8.RuneCountInString(request); n < 1 || n > MaxRequestRunes {
		writeFieldError(w, "request", "Write what to change, 1 to 4000 characters.")
		return
	}
	ctx := r.Context()
	d, err := h.filmDetail(ctx, film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the film.")
		return
	}
	if msg := h.editProblem(ctx, d, true); msg != "" {
		field := ""
		if strings.Contains(msg, "API key") {
			field = "key"
		}
		if field != "" {
			writeFieldError(w, field, msg)
		} else {
			writeError(w, http.StatusUnprocessableEntity, msg)
		}
		return
	}
	p := sqlc.CreateCodeFilmEditParams{Kind: "edit", Request: request}
	if strings.TrimSpace(body.ParentID) != "" {
		pid, err := pgconv.ParseUUID(body.ParentID)
		var parent sqlc.GetCodeFilmEditRow
		if err == nil {
			parent, err = h.q.GetCodeFilmEdit(ctx, pid)
		}
		if err != nil || parent.FilmID != film.ID || parent.Kind != "edit" || parent.SessionID == "" {
			writeFieldError(w, "parentId", "That earlier edit cannot be continued: it must be an edit of this film that ran.")
			return
		}
		p.ParentID, p.SessionID = pid, parent.SessionID
	}
	budgetSetting, _ := h.q.GetSetting(ctx, SettingEditBudget)
	modelSetting, _ := h.q.GetSetting(ctx, SettingEditModel)
	p.BudgetUsd, p.Model = EditBudget(budgetSetting), EditModel(modelSetting)
	authSetting, _ := h.q.GetSetting(ctx, SettingClaudeAuth)
	p.Auth = ClaudeAuth(authSetting)
	// A login edit costs the owner no money (the subscription's quota), so the daily limit does not apply.
	if p.Auth != AuthLogin {
		if over, err := spendcap.Check(ctx, h.q, p.BudgetUsd, time.Now()); err != nil {
			log.Printf("code film edit: spend limit check: %v", err)
		} else if over != nil {
			writeError(w, http.StatusPaymentRequired, over.Error())
			return
		}
	}
	h.startEdit(w, r, film, p)
}

// revertEdit: POST /code-films/{id}/edits/{editId}/revert puts the folder back as it was before that
// edit and builds again. It costs nothing.
func (h *Handler) revertEdit(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	if h.builds == nil {
		writeError(w, http.StatusServiceUnavailable, "Edits need the job queue, which this server does not have.")
		return
	}
	target, ok := h.loadEdit(w, r, film)
	if !ok {
		return
	}
	if target.Kind != "edit" || !target.HasSnapshot {
		writeError(w, http.StatusUnprocessableEntity, "Only an edit that has run can be reverted.")
		return
	}
	d, err := h.filmDetail(r.Context(), film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the film.")
		return
	}
	if msg := h.editProblem(r.Context(), d, false); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}
	h.startEdit(w, r, film, sqlc.CreateCodeFilmEditParams{Kind: "revert", RevertsID: target.ID, Auth: AuthAPIKey})
}

const loginCacheFor = 30 * time.Second

// loginStatus is `claude auth status`, kept for 30 s (fresh = ask again now).
func (h *Handler) loginStatus(ctx context.Context, bin string, fresh bool) (LoginStatus, error) {
	h.loginMu.Lock()
	defer h.loginMu.Unlock()
	if !fresh && h.loginBin == bin && !h.loginAt.IsZero() && time.Since(h.loginAt) < loginCacheFor {
		return h.loginState, h.loginErr
	}
	st, err := ClaudeLoginStatus(ctx, bin)
	h.loginBin, h.loginAt, h.loginState, h.loginErr = bin, time.Now(), st, err
	return st, err
}

// loginProblem is the sentence for the owner when the login cannot be used ("" = signed in).
func loginProblem(st LoginStatus, err error) string {
	switch {
	case err != nil:
		return "Could not check the Claude login of this computer: " + err.Error() + "."
	case !st.LoggedIn:
		return "Claude is not signed in on this computer: open PowerShell and run `claude auth login`, then press Check again in Settings → Code films."
	}
	return ""
}

// claudeAuth: GET /code-films/claude-auth is what the Settings screen shows for the login mode. It always asks claude again.
func (h *Handler) claudeAuth(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	authSetting, _ := h.q.GetSetting(ctx, SettingClaudeAuth)
	out := map[string]any{"auth": ClaudeAuth(authSetting), "loggedIn": false, "authMethod": "", "problem": ""}
	claudeSetting, _ := h.q.GetSetting(ctx, SettingClaude)
	bin, err := FindClaude(claudeSetting)
	if err != nil {
		out["problem"] = capitalize(err.Error()) + "."
		writeJSON(w, http.StatusOK, out)
		return
	}
	st, err := h.loginStatus(ctx, bin, true)
	out["loggedIn"], out["authMethod"] = st.LoggedIn, st.AuthMethod
	if st.Email != "" {
		out["email"] = st.Email
	}
	if st.SubscriptionType != "" {
		out["subscriptionType"] = st.SubscriptionType
	}
	out["problem"] = loginProblem(st, err)
	writeJSON(w, http.StatusOK, out)
}
