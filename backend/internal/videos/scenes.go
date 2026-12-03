package videos

import (
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// MaxScenes is how many places one video may have (a short film rarely has more than a few).
const MaxScenes = 8

const maxSceneNameRunes = 60

// sceneDTO is the API JSON shape of one place of a video (see schema: video_scenes).
type sceneDTO struct {
	ID       string `json:"id"`
	Position int    `json:"position"`
	Name     string `json:"name"`
	// Scene is the place in English (what the picture model receives), SceneTh its Thai twin.
	Scene   string `json:"scene"`
	SceneTh string `json:"sceneTh"`
	// Sound is what the clips in this place sound like (Gemini Omni), SoundTh its Thai twin; "" = the default.
	Sound   string `json:"sound"`
	SoundTh string `json:"soundTh"`
	// ImageID is a stored picture of the place that goes along as the reference of the same place
	// ("" when none).
	ImageID string `json:"imageId"`
}

func toSceneDTO(s sqlc.VideoScene) sceneDTO {
	d := sceneDTO{
		ID: pgconv.UUIDString(s.ID), Position: int(s.Position),
		Name: s.Name, Scene: s.Scene, SceneTh: s.SceneTh, Sound: s.Sound, SoundTh: s.SoundTh,
	}
	if s.ImageID.Valid {
		d.ImageID = pgconv.UUIDString(s.ImageID)
	}
	return d
}

// sceneInput is what the screen sends to make or change a place: the whole of it at once.
type sceneInput struct {
	Name    string `json:"name"`
	Scene   string `json:"scene"`
	SceneTh string `json:"sceneTh"`
	// ImageID is a stored picture of the place ("" = none).
	ImageID string `json:"imageId"`
	// The sound of the place; left out = unchanged (none for a new place).
	Sound   *string `json:"sound"`
	SoundTh *string `json:"soundTh"`
}

// validate trims the input and returns a message per field; an empty map means it is valid. The
// English may not hold Thai letters (the picture model receives it), the same rule as videos.scene.
func (in *sceneInput) validate() map[string]string {
	errs := map[string]string{}
	in.Name = strings.TrimSpace(in.Name)
	in.Scene = strings.TrimSpace(in.Scene)
	in.SceneTh = strings.TrimSpace(in.SceneTh)
	in.ImageID = strings.TrimSpace(in.ImageID)
	if utf8.RuneCountInString(in.Name) > maxSceneNameRunes {
		errs["name"] = "The name must be 60 characters or fewer."
	}
	if utf8.RuneCountInString(in.Scene) > maxSceneRunes || utf8.RuneCountInString(in.SceneTh) > maxSceneRunes {
		errs["scene"] = "A scene must be 600 characters or fewer."
	}
	for _, c := range in.Scene {
		if unicode.In(c, unicode.Thai) {
			errs["scene"] = "The English scene may not contain Thai letters: translate it first."
			break
		}
	}
	if in.Sound != nil || in.SoundTh != nil {
		en, th := pickSound(in.Sound, in.SoundTh, "", "")
		if _, _, msg := checkSound(en, th); msg != "" {
			errs["sound"] = msg
		}
	}
	return errs
}

// saveSound writes the place's sound when the request sent it (nil halves keep the current text).
func (h *Handler) saveSound(r *http.Request, row sqlc.VideoScene, in sceneInput) (sqlc.VideoScene, error) {
	if in.Sound == nil && in.SoundTh == nil {
		return row, nil
	}
	en, th, _ := checkSound(pickSound(in.Sound, in.SoundTh, row.Sound, row.SoundTh))
	return h.q.SetSceneRowSound(r.Context(), sqlc.SetSceneRowSoundParams{ID: row.ID, Sound: en, SoundTh: th})
}

// resolveSceneImage checks a picture id for a scene: "" is none; otherwise it must be a stored picture.
func (h *Handler) resolveSceneImage(w http.ResponseWriter, r *http.Request, id string) (pgtype.UUID, bool) {
	if id == "" {
		return pgtype.UUID{}, true
	}
	u, err := pgconv.ParseUUID(id)
	if err != nil {
		writeFieldError(w, "imageId", "Invalid picture id.")
		return pgtype.UUID{}, false
	}
	ok, err := h.q.ImageExists(r.Context(), u)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to check the picture.")
		return pgtype.UUID{}, false
	}
	if !ok {
		writeFieldError(w, "imageId", "That picture no longer exists.")
		return pgtype.UUID{}, false
	}
	return u, true
}

func (h *Handler) loadScene(w http.ResponseWriter, r *http.Request, v sqlc.Video) (sqlc.VideoScene, bool) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "sceneId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid scene id.")
		return sqlc.VideoScene{}, false
	}
	s, err := h.q.GetSceneRow(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && s.VideoID != v.ID) {
		writeError(w, http.StatusNotFound, "Scene not found.")
		return sqlc.VideoScene{}, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the scene.")
		return sqlc.VideoScene{}, false
	}
	return s, true
}

// createScene adds a place to the video (at most MaxScenes).
func (h *Handler) createScene(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var in sceneInput
	if !decode(w, r, &in) {
		return
	}
	if errs := in.validate(); len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": errs})
		return
	}
	n, err := h.q.CountSceneRows(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to add the scene.")
		return
	}
	if int(n) >= MaxScenes {
		writeFieldError(w, "scenes", "A video can have at most 8 scenes.")
		return
	}
	imageID, ok := h.resolveSceneImage(w, r, in.ImageID)
	if !ok {
		return
	}
	row, err := h.q.CreateSceneRow(r.Context(), sqlc.CreateSceneRowParams{
		VideoID: v.ID, Name: in.Name, Scene: in.Scene, SceneTh: in.SceneTh, ImageID: imageID,
	})
	if err == nil {
		row, err = h.saveSound(r, row, in)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to add the scene.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"scene": toSceneDTO(row)})
}

// updateScene replaces a place's name, text and picture. A picture it no longer uses is removed when
// nothing else uses it.
func (h *Handler) updateScene(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	cur, ok := h.loadScene(w, r, v)
	if !ok {
		return
	}
	var in sceneInput
	if !decode(w, r, &in) {
		return
	}
	if errs := in.validate(); len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": errs})
		return
	}
	imageID, ok := h.resolveSceneImage(w, r, in.ImageID)
	if !ok {
		return
	}
	row, err := h.q.UpdateSceneRow(r.Context(), sqlc.UpdateSceneRowParams{
		ID: cur.ID, Name: in.Name, Scene: in.Scene, SceneTh: in.SceneTh, ImageID: imageID,
	})
	if err == nil {
		row, err = h.saveSound(r, row, in)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the scene.")
		return
	}
	if cur.ImageID.Valid && cur.ImageID != imageID {
		_ = h.q.DeleteImageIfUnused(r.Context(), cur.ImageID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"scene": toSceneDTO(row)})
}

// deleteScene removes a place; its shots go back to the video's own scene (the database sets
// video_shots.scene_id to NULL) and its picture is removed when nothing else uses it.
func (h *Handler) deleteScene(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	cur, ok := h.loadScene(w, r, v)
	if !ok {
		return
	}
	if _, err := h.q.DeleteSceneRow(r.Context(), cur.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete the scene.")
		return
	}
	if cur.ImageID.Valid {
		_ = h.q.DeleteImageIfUnused(r.Context(), cur.ImageID)
	}
	w.WriteHeader(http.StatusNoContent)
}

// assignment says in which place a shot happens ("" = the video's own scene).
type assignment struct {
	ShotID  string `json:"shotId"`
	SceneID string `json:"sceneId"`
}

// assignScenes sets the place of several shots at once. Every shot and every scene must belong to
// this video; nothing is changed unless all of them do. It returns the changed shots.
func (h *Handler) assignScenes(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		Assignments []assignment `json:"assignments"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Assignments) == 0 || len(body.Assignments) > MaxShots {
		writeFieldError(w, "assignments", "Give between 1 and 12 shots.")
		return
	}
	shots, err := h.q.ListShots(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the shots.")
		return
	}
	scenes, err := h.q.ListSceneRows(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the scenes.")
		return
	}
	shotIDs := make(map[string]bool, len(shots))
	for _, s := range shots {
		shotIDs[pgconv.UUIDString(s.ID)] = true
	}
	sceneIDs := make(map[string]bool, len(scenes))
	for _, s := range scenes {
		sceneIDs[pgconv.UUIDString(s.ID)] = true
	}
	type change struct {
		shot  pgtype.UUID
		scene pgtype.UUID
	}
	var changes []change
	for _, a := range body.Assignments {
		sid := strings.TrimSpace(a.ShotID)
		if !shotIDs[sid] {
			writeFieldError(w, "assignments", "A shot in the list does not belong to this video.")
			return
		}
		var scene pgtype.UUID // invalid (NULL) = the video's own scene
		if c := strings.TrimSpace(a.SceneID); c != "" {
			if !sceneIDs[c] {
				writeFieldError(w, "assignments", "A scene in the list does not belong to this video.")
				return
			}
			scene, _ = pgconv.ParseUUID(c)
		}
		shot, _ := pgconv.ParseUUID(sid)
		changes = append(changes, change{shot, scene})
	}
	out := make([]shotDTO, 0, len(changes))
	for _, c := range changes {
		row, err := h.q.SetShotSceneID(r.Context(), sqlc.SetShotSceneIDParams{ID: c.shot, SceneID: c.scene})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to set a shot's scene.")
			return
		}
		out = append(out, h.shotDTOFor(r.Context(), v.ID, row))
	}
	writeJSON(w, http.StatusOK, map[string]any{"shots": out})
}
