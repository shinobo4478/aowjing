package videos

import (
	"net/http"
	"strings"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// resolveCamera picks the camera setting of a new video: the one asked for, else the profile's default (a
// profile made before the setting has the default column value, so it is never empty). msg is non-empty
// when the value is unknown: refused, never quietly changed.
func resolveCamera(requested, profileDefault string) (camera, msg string) {
	camera = strings.TrimSpace(requested)
	if camera == "" {
		camera = strings.TrimSpace(profileDefault)
	}
	if camera == "" {
		camera = studio.DefaultCamera
	}
	if !studio.ValidCamera(camera) {
		return "", "Choose gentle, static or handheld camera."
	}
	return camera, ""
}

// setCamera changes how the camera behaves in a video's clips. It only changes what the script helper
// writes from now on (Draft, "ให้ AI แก้ช็อตนี้", the reviewer); shots already written keep their camera
// sentence.
func (h *Handler) setCamera(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		Camera string `json:"camera"`
	}
	if !decode(w, r, &body) {
		return
	}
	camera, msg := resolveCamera(body.Camera, v.Camera)
	if msg != "" {
		writeFieldError(w, "camera", msg)
		return
	}
	updated, err := h.q.UpdateVideoCamera(r.Context(), sqlc.UpdateVideoCameraParams{ID: v.ID, Camera: camera})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the camera setting.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"video": toVideoDTO(updated, 0, 0)})
}
