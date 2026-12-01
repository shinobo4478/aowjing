package videos

import (
	"net/http"
	"strings"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// setModel changes the video model and the sound setting of a video. It affects
// the attempts made AFTER the change: each attempt keeps the model it was asked for
// (generations.video_model), so clips already made are neither repriced nor
// relabelled. Shots whose length the new model does not take (Veo: 4, 6 or 8) are not
// touched here; making such a shot says what to change, before anything is paid for.
func (h *Handler) setModel(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		VideoModel string `json:"videoModel"`
		VideoAudio *bool  `json:"videoAudio"`
	}
	if !decode(w, r, &body) {
		return
	}
	// Left out, either value stays what it is now (not the profile's default).
	key, audio, err := studio.ResolveModel(body.VideoModel, body.VideoAudio, v.VideoModel, v.VideoAudio)
	if err != nil {
		writeFieldError(w, "videoModel", "Unknown video model.")
		return
	}
	if profile, perr := h.q.GetProfile(r.Context(), v.ProfileID); perr == nil {
		if msg := studio.ModelProviderProblem(key, profile.Provider); msg != "" {
			writeFieldError(w, "videoModel", msg)
			return
		}
	}
	// The video's frame shape must be one the new model can make (Veo: 9:16 and 16:9 only).
	if m := studio.ModelFor(string(key)); !m.TakesAspect(v.Aspect) {
		writeFieldError(w, "videoModel", m.Label+" cannot make "+v.Aspect+" video (it makes "+strings.Join(m.AspectRatios, ", ")+"). Choose another model or another shape.")
		return
	}
	updated, err := h.q.UpdateVideoModel(r.Context(), sqlc.UpdateVideoModelParams{
		ID: v.ID, VideoModel: string(key), VideoAudio: audio,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the video model.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"video": toVideoDTO(updated, 0, 0)})
}
