// Package settings serves the global key/value settings store — provider
// credentials and similar, one row per key, never per profile.
package settings

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/codefilms"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/spendcap"
)

// knownKeys is the whitelist the API accepts. Add a key here when a new
// provider needs a credential.
//
//   - falApiKey: the key used to make clips and pictures (needs the API preset).
//   - geminiApiKey: the Google (Gemini) API key, used for Gemini Omni clips; entered in the app, never returned elsewhere.
//   - falBillingKey: optional, a separate key on fal's BILLING preset, used only
//     to read the credit balance for the menu bar. Kept apart so the key that
//     makes clips does not need billing access.
//   - scriptModel: optional, the model id the script helper writes drafts with
//     (OpenRouter style, e.g. "anthropic/claude-sonnet-5"); empty means the
//     built-in default.
//   - translateModel: optional, the model id that translates prompts between Thai
//     and English; empty means the script model (scriptModel), then the built-in
//     default. A smaller, cheaper model is usually enough for translation.
//   - dailyCapUsd / dailyCapTz: optional daily spending limit in USD (empty = no
//     limit) and the owner's IANA time zone, which the screen saves with it so
//     "today" starts at the owner's midnight (see internal/spendcap).
//   - clipStoreDir / clipRetentionDays: the folder finished clips are copied to (empty = the
//     server's default) and how many days a copy is kept (empty = 30); see internal/clipstore.
//   - codeFilmRoot / youtubeSynthetic: the folder holding the code film folders on the owner's
//     machine (recorded for phase 2's build) and whether "altered or synthetic content" starts
//     ticked when a code film is posted ("off" = unticked); see internal/codefilms.
//   - codeFilmShell: the sh that runs a code film's build.sh ("" = sh on PATH, else Git Bash).
//   - codeFilmClaudeAuth: "apikey" (default) or "login" (the Claude login of this machine); see codefilms.ClaudeAuth.
//   - anthropicApiKey / codeFilmClaude / codeFilmEditModel / codeFilmEditBudgetUsd: what edit requests on a code film
//     need (phase 3): the Anthropic API key Claude Code is billed to (typed by the owner, never returned elsewhere),
//     the path of the claude program ("" = claude on PATH), the model (empty = sonnet) and the most one request
//     may cost in USD (empty = 2).
var knownKeys = []string{"falApiKey", "falBillingKey", "scriptModel", "translateModel", "dailyCapUsd", "dailyCapTz", "geminiApiKey", "geminiBalanceUsd", "geminiBalanceAt", clipstore.SettingDir, clipstore.SettingDays, codefilms.SettingRoot, codefilms.SettingSynthetic, codefilms.SettingShell, codefilms.SettingAnthropicKey, codefilms.SettingClaude, codefilms.SettingEditModel, codefilms.SettingEditBudget, codefilms.SettingClaudeAuth}

type Handler struct {
	q     *sqlc.Queries
	store *clipstore.DiskStore
}

func NewHandler(q *sqlc.Queries, store *clipstore.DiskStore) *Handler {
	return &Handler{q: q, store: store}
}

// Routes returns the router to mount at /settings.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.get)
	r.Put("/", h.put)
	return r
}

// current reads every known key, defaulting missing ones to "".
func (h *Handler) current(r *http.Request) (map[string]string, error) {
	out := make(map[string]string, len(knownKeys))
	for _, k := range knownKeys {
		out[k] = ""
	}
	rows, err := h.q.ListSettings(r.Context())
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if _, ok := out[row.Key]; ok {
			out[row.Key] = row.Value
		}
	}
	return out, nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	settings, err := h.current(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load settings.")
		return
	}
	writeJSON(w, http.StatusOK, h.reply(r, settings))
}

func (h *Handler) put(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return
	}

	for key := range body {
		if !slices.Contains(knownKeys, key) {
			writeError(w, http.StatusBadRequest, "Unknown setting: "+key)
			return
		}
	}
	if v := strings.TrimSpace(body["dailyCapUsd"]); v != "" && spendcap.ParseCap(v) <= 0 {
		writeError(w, http.StatusBadRequest, "The daily limit must be a number above 0 (leave it empty for no limit).")
		return
	}
	if v, ok := body[clipstore.SettingDir]; ok {
		if err := clipstore.Check(v); err != nil {
			writeError(w, http.StatusBadRequest, "Clip folder: "+err.Error())
			return
		}
	}
	if v := strings.TrimSpace(body[clipstore.SettingDays]); v != "" {
		if n, err := strconv.Atoi(v); err != nil || n < clipstore.MinDays || n > clipstore.MaxDays {
			writeError(w, http.StatusBadRequest, "Days to keep a clip must be a whole number from 1 to 365 (leave it empty for 30).")
			return
		}
	}
	if v := strings.TrimSpace(body[codefilms.SettingEditBudget]); v != "" {
		if n, err := strconv.ParseFloat(v, 64); err != nil || n < codefilms.MinEditBudget || n > codefilms.MaxEditBudget {
			writeError(w, http.StatusBadRequest, "The most one edit request may cost must be a number from "+strconv.FormatFloat(codefilms.MinEditBudget, 'f', -1, 64)+" to "+strconv.FormatFloat(codefilms.MaxEditBudget, 'f', -1, 64)+" dollars (leave it empty for 2).")
			return
		}
	}
	if v := strings.TrimSpace(body[codefilms.SettingClaudeAuth]); v != "" && v != codefilms.AuthAPIKey && v != codefilms.AuthLogin {
		writeError(w, http.StatusBadRequest, "Claude for code film edits must be apikey or login (leave it empty for apikey).")
		return
	}
	if v := strings.TrimSpace(body[codefilms.SettingEditModel]); v != "" && strings.ContainsAny(v, " \t\r\n\"'") {
		writeError(w, http.StatusBadRequest, "The Claude model must be one word, like sonnet or opus (leave it empty for sonnet).")
		return
	}
	if tz := strings.TrimSpace(body["dailyCapTz"]); tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			writeError(w, http.StatusBadRequest, "Unknown time zone: "+tz)
			return
		}
	}

	delete(body, "geminiBalanceAt") // only the server stamps it
	// A new Gemini balance is stamped with the moment it was typed: the badge subtracts what is spent after it.
	if v, ok := body["geminiBalanceUsd"]; ok {
		old, _ := h.q.GetSetting(r.Context(), "geminiBalanceUsd")
		if strings.TrimSpace(v) != strings.TrimSpace(old) {
			body["geminiBalanceAt"] = time.Now().UTC().Format(time.RFC3339)
		}
	}
	if v := strings.TrimSpace(body["geminiBalanceUsd"]); v != "" && spendcap.ParseCap(v) <= 0 {
		writeError(w, http.StatusBadRequest, "The Google balance must be a number above 0 (leave it empty if you do not track it).")
		return
	}
	for key, value := range body {
		if err := h.q.UpsertSetting(r.Context(), sqlc.UpsertSettingParams{
			Key:   key,
			Value: value,
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to save settings.")
			return
		}
	}

	settings, err := h.current(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Saved, but failed to reload settings.")
		return
	}
	writeJSON(w, http.StatusOK, h.reply(r, settings))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// reply is the settings plus what the screen needs to explain the clip store: the folder in
// use now, the folder used when the setting is empty, and the days a clip is kept.
func (h *Handler) reply(r *http.Request, settings map[string]string) map[string]any {
	out := map[string]any{"settings": settings}
	if h.store != nil {
		out["clipStore"] = map[string]any{
			"dir":        h.store.Dir(r.Context()),
			"defaultDir": h.store.Fallback(),
			"days":       h.store.Days(r.Context()),
		}
	}
	return out
}
