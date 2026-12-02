package videos

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// The cast of ONE video: who appears in THIS film (hero, co-stars, props, a style
// frame). It is the video's own, not the profile's: a profile makes many different
// films, so characters are chosen per film. The profile keeps only a library of
// subjects (cast_members with video_id NULL) that can be imported into a video.
//
// Pictures of a member (upload, add a stored picture, remove) use the profile's routes
// (/profiles/{id}/cast/{castId}/images...): they only need the member to belong to the
// profile, and a video's member does.
const (
	maxCastNameRunes = 60
	maxCastNoteRunes = 150
)

type castDTO struct {
	ID   string `json:"id"`
	Role string `json:"role"`
	Name string `json:"name"`
	Note string `json:"note"`
	// CallName is the English words the prompts use for this member ("" = its role's own words).
	CallName string   `json:"callName"`
	ImageIDs []string `json:"imageIds"`
}

func toCastDTO(m sqlc.CastMember, imageIDs []string) castDTO {
	if imageIDs == nil {
		imageIDs = []string{}
	}
	return castDTO{ID: pgconv.UUIDString(m.ID), Role: m.Role, Name: m.Name, Note: m.Note, CallName: m.CallName, ImageIDs: imageIDs}
}

type castInput struct {
	Role string `json:"role"`
	Name string `json:"name"`
	Note string `json:"note"`
	// CallName: see castDTO. Optional; English only.
	CallName string `json:"callName"`
}

// validate trims the input and returns the field errors, empty when fine.
func (in *castInput) validate() map[string]string {
	in.Name = strings.TrimSpace(in.Name)
	in.Note = strings.TrimSpace(in.Note)
	in.CallName = strings.TrimSpace(in.CallName)
	errs := map[string]string{}
	if !studio.ValidCastRole(in.Role) || in.Role == string(studio.RoleStyle) {
		// A style frame is the profile's look, kept on the profile (profiles/style_frame.go), never in a film's cast.
		errs["role"] = "Choose hero, costar, prop or place."
	}
	if in.Name == "" {
		errs["name"] = "Give it a name."
	} else if utf8.RuneCountInString(in.Name) > maxCastNameRunes {
		errs["name"] = "The name must be " + strconv.Itoa(maxCastNameRunes) + " characters or fewer."
	}
	if utf8.RuneCountInString(in.Note) > maxCastNoteRunes {
		errs["note"] = "The note must be " + strconv.Itoa(maxCastNoteRunes) + " characters or fewer."
	}
	if msg := studio.CallNameProblem(in.CallName); msg != "" {
		errs["callName"] = msg
	}
	return errs
}

func decodeCastInput(w http.ResponseWriter, r *http.Request) (castInput, bool) {
	var in castInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return in, false
	}
	if errs := in.validate(); len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": errs})
		return in, false
	}
	return in, true
}

// castFull answers with the video's cast (members with their pictures) and the limits
// the screen shows.
func (h *Handler) castFull(w http.ResponseWriter, r *http.Request, v sqlc.Video, code int) {
	members, err := h.q.ListVideoCastMembers(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list the cast.")
		return
	}
	pics, err := h.q.ListVideoCastPictures(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list the cast pictures.")
		return
	}
	byCast := map[string][]string{}
	for _, p := range pics { // ordered by member, then position
		k := pgconv.UUIDString(p.CastID)
		byCast[k] = append(byCast[k], pgconv.UUIDString(p.ImageID))
	}
	out := make([]castDTO, len(members))
	for i, m := range members {
		out[i] = toCastDTO(m, byCast[pgconv.UUIDString(m.ID)])
	}
	writeJSON(w, code, map[string]any{
		"cast":              out,
		"maxMembers":        studio.MaxCastMembers,
		"maxMemberPictures": studio.MaxMemberPictures,
	})
}

// listCast returns the video's cast in order, each with its pictures.
func (h *Handler) listCast(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	h.castFull(w, r, v, http.StatusOK)
}

// callNameTaken: another member of list (not self) already has this call name.
func callNameTaken(list []sqlc.CastMember, self pgtype.UUID, call string) bool {
	for _, m := range list {
		if m.ID != self && studio.SameCallName(m.CallName, call) {
			return true
		}
	}
	return false
}

func callNameTakenBody() map[string]any {
	return map[string]any{"errors": map[string]string{
		"callName": "Another member of this cast already has that call name. Give each one its own words.",
	}}
}

// castFullBody is the 422 for a video whose cast has reached the limit.
func castFullBody() map[string]any {
	return map[string]any{"errors": map[string]string{
		"name": "A video can have up to " + strconv.Itoa(studio.MaxCastMembers) + " cast members. Remove one first.",
	}}
}

// createCast adds a member with no pictures yet to the video.
func (h *Handler) createCast(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	in, ok := decodeCastInput(w, r)
	if !ok {
		return
	}
	own, err := h.q.ListVideoCastMembers(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to add to the cast.")
		return
	}
	if len(own) >= studio.MaxCastMembers {
		writeJSON(w, http.StatusUnprocessableEntity, castFullBody())
		return
	}
	if callNameTaken(own, pgtype.UUID{}, in.CallName) {
		writeJSON(w, http.StatusUnprocessableEntity, callNameTakenBody())
		return
	}
	m, err := h.q.CreateVideoCastMember(r.Context(), sqlc.CreateVideoCastMemberParams{
		ProfileID: v.ProfileID, VideoID: v.ID, Role: in.Role, Name: in.Name, Note: in.Note, CallName: in.CallName,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to add to the cast.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"member": toCastDTO(m, nil)})
}

// importCast copies a member of the profile's library into this video: the same role,
// name and note and the SAME stored pictures (linked, not copied). Changing or removing
// the copy never touches the library's member, and the other way round.
func (h *Handler) importCast(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		CastID string `json:"castId"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return
	}
	srcID, err := pgconv.ParseUUID(body.CastID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid castId is required.")
		return
	}
	src, err := h.q.GetCastMember(r.Context(), sqlc.GetCastMemberParams{ID: srcID, ProfileID: v.ProfileID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (src.VideoID.Valid || src.Role == string(studio.RoleStyle))) {
		// Not found, another profile's, a member of some video, or the style frame (only library cast is imported).
		writeError(w, http.StatusNotFound, "That library member was not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the library member.")
		return
	}
	own, err := h.q.ListVideoCastMembers(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to add to the cast.")
		return
	}
	if len(own) >= studio.MaxCastMembers {
		writeJSON(w, http.StatusUnprocessableEntity, castFullBody())
		return
	}
	if hasSameMember(own, src.Role, src.Name) {
		writeError(w, http.StatusConflict, "This video's cast already has that library member.")
		return
	}
	if callNameTaken(own, pgtype.UUID{}, src.CallName) {
		writeError(w, http.StatusConflict, "Another member of this video's cast already has the call name \""+src.CallName+"\". Change one of them first.")
		return
	}
	// One transaction: a member without its pictures would be a half copy.
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to add to the cast.")
		return
	}
	defer tx.Rollback(r.Context()) // a no-op after Commit
	qtx := h.q.WithTx(tx)
	m, err := qtx.CreateVideoCastMember(r.Context(), sqlc.CreateVideoCastMemberParams{
		ProfileID: v.ProfileID, VideoID: v.ID, Role: src.Role, Name: src.Name, Note: src.Note, CallName: src.CallName,
	})
	if err == nil {
		err = qtx.CopyCastImages(r.Context(), sqlc.CopyCastImagesParams{CastID: src.ID, Column2: m.ID})
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to add to the cast.")
		return
	}
	h.castFull(w, r, v, http.StatusCreated)
}

// hasSameMember: a member with the same role and name (ignoring case and spaces at the ends) is
// already in the list. The same person is never added twice between a library and a video.
func hasSameMember(list []sqlc.CastMember, role, name string) bool {
	for _, m := range list {
		if m.Role == role && strings.EqualFold(strings.TrimSpace(m.Name), strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

// toLibrary copies a member made in this video into the profile's library (same role, name,
// note and the SAME stored pictures, linked) so other films can import it. A member the library
// already has (same role and name) is refused with 409, never duplicated.
func (h *Handler) toLibrary(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	castID, ok := h.castFromPath(w, r, v)
	if !ok {
		return
	}
	src, err := h.q.GetVideoCastMember(r.Context(), sqlc.GetVideoCastMemberParams{ID: castID, VideoID: v.ID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the cast member.")
		return
	}
	if src.Role == string(studio.RoleStyle) {
		writeError(w, http.StatusUnprocessableEntity, "The style frame is not saved to the library this way.")
		return
	}
	lib, err := h.q.ListCastMembers(r.Context(), v.ProfileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the library.")
		return
	}
	if hasSameMember(lib, src.Role, src.Name) {
		writeError(w, http.StatusConflict, "The library already has that member.")
		return
	}
	if callNameTaken(lib, pgtype.UUID{}, src.CallName) {
		writeError(w, http.StatusConflict, "Another library member already has the call name \""+src.CallName+"\". Change one of them first.")
		return
	}
	if len(lib) >= studio.MaxCastMembers {
		writeJSON(w, http.StatusUnprocessableEntity, castFullBody())
		return
	}
	tx, err := h.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save to the library.")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.q.WithTx(tx)
	m, err := qtx.CreateCastMember(r.Context(), sqlc.CreateCastMemberParams{
		ProfileID: v.ProfileID, Role: src.Role, Name: src.Name, Note: src.Note, CallName: src.CallName,
	})
	if err == nil {
		err = qtx.CopyCastImages(r.Context(), sqlc.CopyCastImagesParams{CastID: src.ID, Column2: m.ID})
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save to the library.")
		return
	}
	h.castFull(w, r, v, http.StatusCreated)
}

// castFromPath reads {castId} and checks the member belongs to the video v.
func (h *Handler) castFromPath(w http.ResponseWriter, r *http.Request, v sqlc.Video) (pgtype.UUID, bool) {
	castID, err := pgconv.ParseUUID(chi.URLParam(r, "castId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid cast member id.")
		return castID, false
	}
	if _, err := h.q.GetVideoCastMember(r.Context(), sqlc.GetVideoCastMemberParams{ID: castID, VideoID: v.ID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "Cast member not found.")
		} else {
			writeError(w, http.StatusInternalServerError, "Failed to load the cast member.")
		}
		return castID, false
	}
	return castID, true
}

// updateCast changes a member's role, name and note (pictures have their own routes).
func (h *Handler) updateCast(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	castID, ok := h.castFromPath(w, r, v)
	if !ok {
		return
	}
	in, ok := decodeCastInput(w, r)
	if !ok {
		return
	}
	own, err := h.q.ListVideoCastMembers(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to update the cast member.")
		return
	}
	if callNameTaken(own, castID, in.CallName) {
		writeJSON(w, http.StatusUnprocessableEntity, callNameTakenBody())
		return
	}
	m, err := h.q.UpdateVideoCastMember(r.Context(), sqlc.UpdateVideoCastMemberParams{
		ID: castID, VideoID: v.ID, Role: in.Role, Name: in.Name, Note: in.Note, CallName: in.CallName,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Cast member not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to update the cast member.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"member": toCastDTO(m, nil)})
}

// deleteCast removes a member from the video, and every picture of it nothing else uses.
func (h *Handler) deleteCast(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	castID, ok := h.castFromPath(w, r, v)
	if !ok {
		return
	}
	// Collected first: the cascade drops the links, and then nothing says which
	// pictures to clean up.
	imageIDs, err := h.q.ListCastMemberImageIDs(r.Context(), castID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to remove the cast member.")
		return
	}
	_ = h.q.RemoveCastFromShots(r.Context(), sqlc.RemoveCastFromShotsParams{VideoID: v.ID, Column2: castID}) // best effort: a stale id is ignored anyway
	n, err := h.q.DeleteVideoCastMember(r.Context(), sqlc.DeleteVideoCastMemberParams{ID: castID, VideoID: v.ID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to remove the cast member.")
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "Cast member not found.")
		return
	}
	for _, id := range imageIDs {
		_ = h.q.DeleteImageIfUnused(r.Context(), id)
	}
	w.WriteHeader(http.StatusNoContent)
}

// copyIntoVideo makes a copy of a library member in the video's cast: the same role, name
// and note and the same stored pictures (linked). q may be a transaction.
func copyIntoVideo(ctx context.Context, q *sqlc.Queries, v sqlc.Video, src sqlc.CastMember) (sqlc.CastMember, error) {
	m, err := q.CreateVideoCastMember(ctx, sqlc.CreateVideoCastMemberParams{
		ProfileID: v.ProfileID, VideoID: v.ID, Role: src.Role, Name: src.Name, Note: src.Note, CallName: src.CallName,
	})
	if err != nil {
		return m, err
	}
	return m, q.CopyCastImages(ctx, sqlc.CopyCastImagesParams{CastID: src.ID, Column2: m.ID})
}

// libraryMembers loads the profile's library members a request named, in the library's order.
// A message (not an error) says what is wrong with the ids: a repeat, an unknown member, another
// profile's, a member of some video or the style frame, or more than a video can hold.
func (h *Handler) libraryMembers(ctx context.Context, profileID pgtype.UUID, raw []string) ([]sqlc.CastMember, string, error) {
	if len(raw) == 0 {
		return nil, "", nil
	}
	if len(raw) > studio.MaxCastMembers {
		return nil, "Too many cast members ticked.", nil
	}
	ids := make([]pgtype.UUID, 0, len(raw))
	seen := map[string]bool{}
	for _, s := range raw {
		id, err := pgconv.ParseUUID(s)
		if err != nil {
			return nil, "Invalid cast member id.", nil
		}
		if k := pgconv.UUIDString(id); !seen[k] {
			seen[k] = true
			ids = append(ids, id)
		}
	}
	members, err := h.q.ListCastMembersByIDs(ctx, sqlc.ListCastMembersByIDsParams{ProfileID: profileID, Column2: ids})
	if err != nil {
		return nil, "", err
	}
	if len(members) != len(ids) {
		return nil, "One of those cast members no longer exists.", nil
	}
	for _, m := range members {
		if m.VideoID.Valid || m.Role == string(studio.RoleStyle) {
			return nil, "Only the profile's own cast can be used here.", nil
		}
	}
	return members, "", nil
}
