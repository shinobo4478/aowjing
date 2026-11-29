package profiles

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// addExistingCastImage puts a picture that is ALREADY stored (for example a candidate the
// image model made for a workflow's cast proposal) on a cast member, instead of uploading a
// file. The picture is then used by the member, so deleting the request it came from keeps it.
// A member keeps up to studio.MaxMemberPictures pictures.
func (h *Handler) addExistingCastImage(w http.ResponseWriter, r *http.Request) {
	_, castID, ok := h.castFromPath(w, r)
	if !ok {
		return
	}
	var body struct {
		ImageID string `json:"imageId"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return
	}
	imageID, err := pgconv.ParseUUID(body.ImageID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid imageId is required.")
		return
	}
	exists, err := h.q.ImageExists(r.Context(), imageID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to check the picture.")
		return
	}
	if !exists {
		writeFileError(w, "That picture no longer exists.")
		return
	}
	if _, err := h.q.AddCastImage(r.Context(), sqlc.AddCastImageParams{CastID: castID, ImageID: imageID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeFileError(w, "A cast member can have up to "+strconv.Itoa(studio.MaxMemberPictures)+" pictures. Remove one first.")
			return
		}
		// The same picture twice on one member is refused by the table's unique key.
		writeError(w, http.StatusConflict, "That picture is already on this member.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"imageId": pgconv.UUIDString(imageID)})
}
