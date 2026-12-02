package videos

import (
	"net/http"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
)

// clipRefsModes are the choices of "which pictures does an Omni clip get besides its first frame".
// Two choices: "auto" (the shot's first frame; the cast's references too when the clip is 10 s or less) and
// "refonly" (no first frame: the references and Omni's reference_to_video mode, the opening scene in words).
var clipRefsModes = map[string]bool{"auto": true, "refonly": true}

// setShotClipRefs chooses what an Omni clip of the shot is given: "auto" (the cast's reference pictures
// up to 10 s, the first frame alone above that), "frame" (the first frame alone: who is in it is already
// drawn in the picture) or "refs" (always the references; Google refuses that over 10 s). It never touches
// the approval: it changes how the clip is asked for, not the plan.
func (h *Handler) setShotClipRefs(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	shot, ok := h.loadShot(w, r, v)
	if !ok {
		return
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !clipRefsModes[body.Mode] {
		writeFieldError(w, "mode", "Choose auto or refonly.")
		return
	}
	updated, err := h.q.SetShotClipRefs(r.Context(), sqlc.SetShotClipRefsParams{ID: shot.ID, ClipRefs: body.Mode})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the choice.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shot": h.shotDTOFor(r.Context(), v.ID, updated)})
}
