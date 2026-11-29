package videos

import (
	"net/http"
	"strings"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// resolveAspect picks the frame shape of a new video: the one asked for, else the default. msg is
// non-empty (and aspect empty) when the shape is unknown or the model cannot make it (Veo makes only 9:16
// and 16:9), so the choice is refused instead of quietly changed.
func resolveAspect(requested string, m studio.VideoModel) (aspect, msg string) {
	aspect = strings.TrimSpace(requested)
	if aspect == "" {
		aspect = studio.DefaultAspect
	}
	if !studio.ValidAspect(aspect) {
		return "", "Unknown video shape."
	}
	if !m.TakesAspect(aspect) {
		return "", m.Label + " cannot make " + aspect + " video (it makes " + strings.Join(m.AspectRatios, ", ") + "). Choose another model or another shape."
	}
	return aspect, ""
}

// setAspect changes the frame shape of a video. It affects the pictures and clips made AFTER the change;
// what was made stays as it is (a picture in the old shape is flagged on screen). The model must be able
// to make the new shape.
func (h *Handler) setAspect(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		Aspect string `json:"aspect"`
	}
	if !decode(w, r, &body) {
		return
	}
	aspect, msg := resolveAspect(body.Aspect, studio.ModelFor(v.VideoModel))
	if msg != "" {
		writeFieldError(w, "aspect", msg)
		return
	}
	updated, err := h.q.UpdateVideoAspect(r.Context(), sqlc.UpdateVideoAspectParams{ID: v.ID, Aspect: aspect})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the video shape.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"video": toVideoDTO(updated, 0, 0)})
}
