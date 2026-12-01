package credits

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// geminiResponse is the Gemini credit for the menu bar. Google's prepaid balance is not read from Google (no
// way to is known): the owner types the balance he sees in AI Studio (setting geminiBalanceUsd; the server
// stamps geminiBalanceAt when it changes), and the badge shows that balance minus what the app has recorded
// spending on Gemini clips since. So it is an ESTIMATE that drifts if Gemini is used outside the app.
type geminiResponse struct {
	// Configured: a Google key is saved. Without one the badge is not shown at all.
	Configured bool `json:"configured"`
	// HasBalance: the owner has typed a balance; Balance is then what is left by the app's own count.
	HasBalance bool     `json:"hasBalance"`
	Balance    *float64 `json:"balance,omitempty"`
	// Entered is the typed balance and EnteredAt when it was typed; Spent is the app-recorded spend since.
	Entered   *float64 `json:"entered,omitempty"`
	EnteredAt string   `json:"enteredAt,omitempty"`
	Spent     float64  `json:"spent"`
}

func (h *Handler) gemini(w http.ResponseWriter, r *http.Request) {
	get := func(key string) (string, error) {
		v, err := h.q.GetSetting(r.Context(), key)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return strings.TrimSpace(v), err
	}
	key, err := get("geminiApiKey")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to read settings."})
		return
	}
	if key == "" {
		writeJSON(w, http.StatusOK, geminiResponse{})
		return
	}
	resp := geminiResponse{Configured: true}
	balStr, _ := get("geminiBalanceUsd")
	atStr, _ := get("geminiBalanceAt")
	bal, perr := strconv.ParseFloat(balStr, 64)
	at, terr := time.Parse(time.RFC3339, atStr)
	since := time.Time{}
	if perr == nil && terr == nil {
		resp.HasBalance = true
		resp.Entered, resp.EnteredAt = &bal, at.UTC().Format(time.RFC3339)
		since = at
	}
	spent, err := h.q.SumGeminiSpendSince(r.Context(), pgtype.Timestamptz{Time: since, Valid: true})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to read the spend."})
		return
	}
	resp.Spent = spent
	if resp.HasBalance {
		left := bal - spent
		if left < 0 {
			left = 0
		}
		resp.Balance = &left
	}
	writeJSON(w, http.StatusOK, resp)
}
