package generations

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// video serves the stored copy of a clip. http.ServeContent answers Range requests,
// so a <video> element can seek. 404: never stored; 410: stored but expired.
func (h *Handler) video(w http.ResponseWriter, r *http.Request) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid generation id.")
		return
	}
	row, err := h.q.GetGeneration(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Generation not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load generation.")
		return
	}
	if !row.StoredUntil.Valid {
		writeError(w, http.StatusNotFound, "This clip was not stored.")
		return
	}
	if row.StoredPath == "" || !row.StoredUntil.Time.After(time.Now()) {
		writeError(w, http.StatusGone, "The stored file has expired.")
		return
	}
	f, err := h.store.Open(row.StoredPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// The file was removed by hand: say it is gone, as for an expired one.
			writeError(w, http.StatusGone, "The stored file is gone from the disk.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Failed to open the stored file.")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to read the stored file.")
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// keep renews a stored clip: it will be kept for {days} more days from now (default: the retention setting).
func (h *Handler) keep(w http.ResponseWriter, r *http.Request) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid generation id.")
		return
	}
	var body struct {
		Days int `json:"days"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body) // an empty body is fine
	days := body.Days
	if days == 0 {
		days = h.store.Days(r.Context())
	}
	if days < clipstore.MinDays || days > clipstore.MaxDays {
		writeFieldError(w, "days", "Days must be between 1 and 365.")
		return
	}
	until := time.Now().Add(time.Duration(days) * 24 * time.Hour)
	n, err := h.q.RenewGenerationStored(r.Context(), sqlc.RenewGenerationStoredParams{
		ID: id, StoredUntil: pgtype.Timestamptz{Time: until, Valid: true},
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to renew the clip.")
		return
	}
	if n == 0 {
		writeError(w, http.StatusConflict, "There is no stored file to renew (it was never stored, or has expired).")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"storedUntil": until.UTC().Format(time.RFC3339)})
}
