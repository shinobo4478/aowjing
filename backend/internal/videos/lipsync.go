package videos

import (
	"net/http"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// setLipsync chooses how a shot's clip is made: "" for an ordinary clip by the video's model,
// or a lip-sync model key to make it a talking shot (its picture and voice-over go to that
// model; the clip is as long as the voice-over). It changes what the clip will be, so the
// shot's OK is cleared. It is its own call, not part of the shot's plan, so saving a plan can
// never reset it by leaving it out.
func (h *Handler) setLipsync(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	shot, ok := h.loadShot(w, r, v)
	if !ok {
		return
	}
	var body struct {
		LipsyncModel string `json:"lipsyncModel"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.LipsyncModel != "" && !studio.ValidLipsync(body.LipsyncModel) {
		writeFieldError(w, "lipsyncModel", "Unknown talking model.")
		return
	}
	if body.LipsyncModel != "" && studio.ModelFor(v.VideoModel).SpokenLines {
		writeFieldError(w, "lipsyncModel", "This video's model already makes people speak inside the clip; a separate talking shot is not needed.")
		return
	}
	updated, err := h.q.SetShotLipsync(r.Context(), sqlc.SetShotLipsyncParams{ID: shot.ID, LipsyncModel: body.LipsyncModel})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to change how the shot is made.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shot": h.shotDTOFor(r.Context(), v.ID, updated)})
}
