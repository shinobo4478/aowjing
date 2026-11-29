package profiles

import (
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/images"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// The style frame: ONE example picture of the profile's drawing style (line, colours,
// how things are drawn). It is part of the profile's identity, like its look notes, not
// of any film's cast: every picture the profile makes copies its style, never its
// content. It is stored as the profile's library member with the role 'style'
// (cast_members, video_id NULL), so it travels with a picture request exactly like
// before; this route only gives it its own place: one frame, replaced by uploading
// another. A video's cast never holds one (videos/cast.go refuses the role).

const styleFrameName = "Style"

type styleFrameDTO struct {
	// CastID is the member that holds it, which picture requests tick ("" when none).
	CastID  string `json:"castId"`
	ImageID string `json:"imageId"`
}

// getStyleFrame answers {"styleFrame": null} or the frame.
func (h *Handler) getStyleFrame(w http.ResponseWriter, r *http.Request) {
	profileID, ok := h.profileFromPath(w, r)
	if !ok {
		return
	}
	m, err := h.q.GetProfileStyleMember(r.Context(), profileID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"styleFrame": nil})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the style frame.")
		return
	}
	ids, err := h.q.ListCastMemberImageIDs(r.Context(), m.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the style frame.")
		return
	}
	if len(ids) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"styleFrame": nil})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"styleFrame": styleFrameDTO{
		CastID: pgconv.UUIDString(m.ID), ImageID: pgconv.UUIDString(ids[0]),
	}})
}

// setStyleFrame takes a multipart form with one file field named "file" and makes it the
// profile's style frame, replacing the earlier one (its stored pictures are removed when
// nothing else uses them).
func (h *Handler) setStyleFrame(w http.ResponseWriter, r *http.Request) {
	profileID, ok := h.profileFromPath(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxReferenceBytes+1<<10)
	file, _, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeFileError(w, referenceTooLarge())
			return
		}
		writeFileError(w, "Choose an image file to upload.")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxReferenceBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Could not read the upload.")
		return
	}
	if len(data) > maxReferenceBytes {
		writeFileError(w, referenceTooLarge())
		return
	}
	contentType, err := images.Check(data)
	if err != nil {
		writeFileError(w, err.Error())
		return
	}

	m, err := h.q.GetProfileStyleMember(r.Context(), profileID)
	if errors.Is(err, pgx.ErrNoRows) {
		m, err = h.q.CreateCastMember(r.Context(), sqlc.CreateCastMemberParams{
			ProfileID: profileID, Role: string(studio.RoleStyle), Name: styleFrameName,
		})
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the style frame.")
		return
	}
	old, err := h.q.ListCastMemberImageIDs(r.Context(), m.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the style frame.")
		return
	}
	img, err := h.q.CreateImage(r.Context(), sqlc.CreateImageParams{
		ContentType: contentType, SizeBytes: int32(len(data)), Data: data,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the image.")
		return
	}
	// The old pictures go first so the new one takes position 1 of 4.
	for _, id := range old {
		if _, err := h.q.RemoveCastImage(r.Context(), sqlc.RemoveCastImageParams{CastID: m.ID, ImageID: id}); err != nil {
			_ = h.q.DeleteImageIfUnused(r.Context(), img.ID)
			writeError(w, http.StatusInternalServerError, "Failed to save the style frame.")
			return
		}
	}
	if _, err := h.q.AddCastImage(r.Context(), sqlc.AddCastImageParams{CastID: m.ID, ImageID: img.ID}); err != nil {
		_ = h.q.DeleteImageIfUnused(r.Context(), img.ID)
		writeError(w, http.StatusInternalServerError, "Failed to save the style frame.")
		return
	}
	for _, id := range old {
		_ = h.q.DeleteImageIfUnused(r.Context(), id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"styleFrame": styleFrameDTO{
		CastID: pgconv.UUIDString(m.ID), ImageID: pgconv.UUIDString(img.ID),
	}})
}

// removeStyleFrame deletes the style frame and its pictures (204 even when there is none).
func (h *Handler) removeStyleFrame(w http.ResponseWriter, r *http.Request) {
	profileID, ok := h.profileFromPath(w, r)
	if !ok {
		return
	}
	m, err := h.q.GetProfileStyleMember(r.Context(), profileID)
	if errors.Is(err, pgx.ErrNoRows) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to remove the style frame.")
		return
	}
	ids, err := h.q.ListCastMemberImageIDs(r.Context(), m.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to remove the style frame.")
		return
	}
	if _, err := h.q.DeleteCastMember(r.Context(), sqlc.DeleteCastMemberParams{ID: m.ID, ProfileID: profileID}); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to remove the style frame.")
		return
	}
	for _, id := range ids {
		_ = h.q.DeleteImageIfUnused(r.Context(), id)
	}
	w.WriteHeader(http.StatusNoContent)
}
