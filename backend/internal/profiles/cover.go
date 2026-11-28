package profiles

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/images"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// maxCoverBytes caps a cover upload. A cover is only shown small (a card or a list
// row), so it is kept as modest as a cast picture.
const maxCoverBytes = 4 << 20

// loadProfile reads {id} and loads the profile, writing the error response itself.
func (h *Handler) loadProfile(w http.ResponseWriter, r *http.Request) (sqlc.Profile, bool) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid profile id.")
		return sqlc.Profile{}, false
	}
	p, err := h.q.GetProfile(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Profile not found.")
		return sqlc.Profile{}, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load profile.")
		return sqlc.Profile{}, false
	}
	return p, true
}

// setCover stores the uploaded picture (multipart "file", JPG or PNG, up to 4 MB, the
// same size rules as every picture: at least 300 px a side, ratio 0.4 to 2.5) as the
// profile's cover and returns the profile. The previous cover, if any, is deleted when
// nothing else uses it.
func (h *Handler) setCover(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadProfile(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxCoverBytes+1<<10)
	file, _, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeFileError(w, coverTooLarge())
			return
		}
		writeFileError(w, "Choose an image file to upload.")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxCoverBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Could not read the upload.")
		return
	}
	if len(data) > maxCoverBytes {
		writeFileError(w, coverTooLarge())
		return
	}
	contentType, err := images.Check(data)
	if err != nil {
		writeFileError(w, err.Error())
		return
	}

	img, err := h.q.CreateImage(r.Context(), sqlc.CreateImageParams{
		ContentType: contentType,
		SizeBytes:   int32(len(data)),
		Data:        data,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the image.")
		return
	}
	updated, err := h.q.SetProfileCover(r.Context(), sqlc.SetProfileCoverParams{ID: p.ID, CoverImageID: img.ID})
	if err != nil {
		_ = h.q.DeleteImageIfUnused(r.Context(), img.ID) // do not leave it behind
		writeError(w, http.StatusInternalServerError, "Failed to set the cover.")
		return
	}
	h.dropOldCover(r, p.CoverImageID)
	writeJSON(w, http.StatusOK, map[string]any{"profile": toDTO(updated)})
}

// removeCover clears the cover and deletes its picture when nothing else uses it.
func (h *Handler) removeCover(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadProfile(w, r)
	if !ok {
		return
	}
	updated, err := h.q.SetProfileCover(r.Context(), sqlc.SetProfileCoverParams{ID: p.ID, CoverImageID: pgtype.UUID{}})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to remove the cover.")
		return
	}
	h.dropOldCover(r, p.CoverImageID)
	writeJSON(w, http.StatusOK, map[string]any{"profile": toDTO(updated)})
}

// dropOldCover deletes the picture a cover used, if nothing else uses it. A failure
// only leaves a stray picture behind, so it is not reported.
func (h *Handler) dropOldCover(r *http.Request, old pgtype.UUID) {
	if old.Valid {
		_ = h.q.DeleteImageIfUnused(r.Context(), old)
	}
}

func coverTooLarge() string {
	return "The picture is too large; a cover can be at most " + strconv.Itoa(maxCoverBytes>>20) + " MB."
}
