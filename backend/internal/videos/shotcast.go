package videos

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// setShotCast says who is IN a shot: `castIds` is a list of the video's own cast members (only
// their pictures go to a model that takes reference pictures), an empty list means nobody, and
// null puts the shot back on the whole cast. It never touches the approval: references only.
func (h *Handler) setShotCast(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	shot, ok := h.loadShot(w, r, v)
	if !ok {
		return
	}
	var body struct {
		CastIDs *[]string `json:"castIds"`
	}
	if !decode(w, r, &body) {
		return
	}
	var ids []pgtype.UUID // nil = NULL = the whole cast
	if body.CastIDs != nil {
		members, err := h.q.ListVideoCastMembers(r.Context(), v.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to load the cast.")
			return
		}
		inVideo := map[pgtype.UUID]bool{}
		for _, m := range members {
			inVideo[m.ID] = true
		}
		ids = []pgtype.UUID{}
		seen := map[pgtype.UUID]bool{}
		for _, raw := range *body.CastIDs {
			id, err := pgconv.ParseUUID(raw)
			if err != nil || !inVideo[id] {
				writeFieldError(w, "castIds", "Every member must be in this video's cast.")
				return
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	updated, err := h.q.SetShotCast(r.Context(), sqlc.SetShotCastParams{ID: shot.ID, CastIds: ids})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save who is in the shot.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shot": h.shotDTOFor(r.Context(), v.ID, updated)})
}
