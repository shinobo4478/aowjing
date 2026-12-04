// Package profiles implements the Profile CRUD HTTP endpoints.
package profiles

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/scriptwriter"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// Handler serves /profiles. It depends only on the generated query interface,
// which keeps it easy to test with a fake.
type Handler struct {
	q *sqlc.Queries
}

func NewHandler(q *sqlc.Queries) *Handler {
	return &Handler{q: q}
}

// Routes returns a router to be mounted at /profiles.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Get("/{id}", h.get)
	r.Patch("/{id}", h.update)
	r.Delete("/{id}", h.delete)

	// The cover picture shown in the Profiles list and cards (see cover.go).
	r.Put("/{id}/cover", h.setCover)
	r.Delete("/{id}/cover", h.removeCover)

	// The style frame: one example picture of the profile's drawing style (see style_frame.go).
	r.Get("/{id}/style-frame", h.getStyleFrame)
	r.Put("/{id}/style-frame", h.setStyleFrame)
	r.Delete("/{id}/style-frame", h.removeStyleFrame)

	// The cast: recurring characters, objects and places (see cast.go).
	r.Get("/{id}/cast", h.listCast)
	r.Post("/{id}/cast", h.createCast)
	r.Patch("/{id}/cast/{castId}", h.updateCast)
	r.Delete("/{id}/cast/{castId}", h.deleteCast)
	r.Post("/{id}/cast/{castId}/images", h.addCastImage)
	r.Post("/{id}/cast/{castId}/images/existing", h.addExistingCastImage)
	r.Delete("/{id}/cast/{castId}/images/{imageId}", h.removeCastImage)
	return r
}

// --- request payloads -------------------------------------------------------

// maxLookNotesRunes caps a profile's look notes (counted in characters).
const maxLookNotesRunes = 1200

// maxStoryRunes caps a profile's story tone and its story pacing (each, counted in characters).
const maxStoryRunes = 1000

type profileInput struct {
	Name        string `json:"name"`
	Niche       string `json:"niche"`
	Description string `json:"description"`
	// Which Generator this profile defaults to. Empty means "text".
	Provider string `json:"provider"`
	// Which video style its clips use. Empty means the default ("3d").
	VideoStyle string `json:"videoStyle"`
	// Which video model makes its clips. Empty means the default (Kling v3).
	VideoModel string `json:"videoModel"`
	// Whether clips are made with sound. Left out means off.
	VideoAudio bool `json:"videoAudio"`
	// This profile's own look, in English; added to every picture prompt (see
	// studio.Recipe.WithLook).
	LookNotes string `json:"lookNotes"`
	// NarratorVoice is the voice that speaks this profile's narration: a key from
	// studio/voices.go or "custom:<name>"; empty = none chosen.
	NarratorVoice string `json:"narratorVoice"`
	// DefaultFormat is the kind of film this profile mostly makes: general, product, film or explainer
	// (a scriptwriter mode). Left out = general. Only where the Draft and Workflow boxes start.
	DefaultFormat string `json:"defaultFormat"`
	// DefaultCamera is "gentle" or "static"; left out = gentle.
	DefaultCamera string `json:"defaultCamera"`
	// StoryTone and StoryPacing: how the channel tells a story (any language). Left out of an update =
	// unchanged (a pointer: an older screen that does not send them must not blank them); "" clears.
	StoryTone   *string `json:"storyTone"`
	StoryPacing *string `json:"storyPacing"`
	// PictureText: pictures may hold short text the prompt asks for (Thai allowed). Left out of an update =
	// unchanged; left out of a create = off.
	PictureText *bool `json:"pictureText"`
}

// trimPtr trims the text a pointer holds (a nil pointer stays nil: "not sent").
func trimPtr(p *string) {
	if p != nil {
		*p = strings.TrimSpace(*p)
	}
}

// textOrEmpty is the text a pointer holds, "" for nil.
func textOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// normalizeAndValidate trims fields and returns a map of field -> message.
// An empty map means the input is valid. Mirrors the frontend's rules so the
// two agree; the DB is still the last line of defence.
func (in *profileInput) normalizeAndValidate() map[string]string {
	in.Name = strings.TrimSpace(in.Name)
	in.Niche = strings.TrimSpace(in.Niche)
	in.Description = strings.TrimSpace(in.Description)
	in.LookNotes = strings.TrimSpace(in.LookNotes)
	in.NarratorVoice = strings.TrimSpace(in.NarratorVoice)
	trimPtr(in.StoryTone)
	trimPtr(in.StoryPacing)
	in.DefaultCamera = strings.TrimSpace(in.DefaultCamera)
	if in.DefaultCamera == "" {
		in.DefaultCamera = studio.DefaultCamera
	}
	in.DefaultFormat = strings.TrimSpace(in.DefaultFormat)
	if in.DefaultFormat == "" {
		in.DefaultFormat = string(scriptwriter.ModeGeneral)
	}
	in.Provider = strings.TrimSpace(in.Provider)
	if in.Provider == "" {
		in.Provider = "text"
	}
	in.VideoStyle = strings.TrimSpace(in.VideoStyle)
	if in.VideoStyle == "" {
		in.VideoStyle = string(studio.DefaultStyle)
	}

	in.VideoModel = strings.TrimSpace(in.VideoModel)
	if in.VideoModel == "" {
		in.VideoModel = string(studio.DefaultModel)
		// A generator with its own models (google) starts with its first one.
		if k, ok := studio.FirstModelFor(in.Provider); ok {
			in.VideoModel = string(k)
		}
	}

	errs := map[string]string{}
	switch {
	case utf8.RuneCountInString(in.Name) < 2:
		errs["name"] = "Name must be at least 2 characters."
	case utf8.RuneCountInString(in.Name) > 80:
		errs["name"] = "Name must be 80 characters or fewer."
	}
	if utf8.RuneCountInString(in.Niche) < 2 {
		errs["niche"] = "Niche must be at least 2 characters."
	}
	if !studio.ValidCamera(in.DefaultCamera) {
		errs["defaultCamera"] = "Choose gentle or static."
	}
	if !scriptwriter.ValidMode(in.DefaultFormat) {
		errs["defaultFormat"] = "Choose general, product, film or explainer."
	}
	if in.NarratorVoice != "" {
		if _, ok := studio.ResolveVoice(in.NarratorVoice); !ok {
			errs["narratorVoice"] = "That is not a voice the app knows."
		}
	}
	if utf8.RuneCountInString(in.LookNotes) > maxLookNotesRunes {
		errs["lookNotes"] = "Look notes must be " + strconv.Itoa(maxLookNotesRunes) + " characters or fewer."
	}
	if in.StoryTone != nil && utf8.RuneCountInString(*in.StoryTone) > maxStoryRunes {
		errs["storyTone"] = "The tone must be " + strconv.Itoa(maxStoryRunes) + " characters or fewer."
	}
	if in.StoryPacing != nil && utf8.RuneCountInString(*in.StoryPacing) > maxStoryRunes {
		errs["storyPacing"] = "The pacing must be " + strconv.Itoa(maxStoryRunes) + " characters or fewer."
	}
	if utf8.RuneCountInString(in.Description) > 600 {
		errs["description"] = "Description must be 600 characters or fewer."
	}
	if !generate.ValidProvider(in.Provider) {
		errs["provider"] = "Unknown provider."
	}
	if !studio.Valid(in.VideoStyle) {
		errs["videoStyle"] = "Unknown video style."
	}
	if !studio.ValidModel(in.VideoModel) {
		errs["videoModel"] = "Unknown video model."
	} else if msg := studio.ModelProviderProblem(studio.ModelKey(in.VideoModel), in.Provider); msg != "" {
		errs["videoModel"] = msg
	}
	return errs
}

// --- handlers -------------------------------------------------------------

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	rows, err := h.q.ListProfiles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list profiles.")
		return
	}
	profiles := toDTOs(rows)
	// A profile with no uploaded cover shows the first picture of its latest video. A failure
	// here only leaves the stripe alone, so it does not fail the list.
	if covers, err := h.q.ListProfileAutoCovers(r.Context()); err != nil {
		log.Printf("profiles: auto covers: %v", err)
	} else {
		byProfile := make(map[string]string, len(covers))
		for _, c := range covers {
			byProfile[pgconv.UUIDString(c.ProfileID)] = pgconv.UUIDString(c.ImageID)
		}
		for i := range profiles {
			profiles[i].AutoCoverImageID = byProfile[profiles[i].ID]
		}
	}
	// The number of videos on each card; a failure leaves the counts at 0 and does not fail the list.
	if counts, err := h.q.CountVideosByProfile(r.Context()); err != nil {
		log.Printf("profiles: video counts: %v", err)
	} else {
		byProfile := make(map[string]int, len(counts))
		for _, c := range counts {
			byProfile[pgconv.UUIDString(c.ProfileID)] = int(c.Videos)
		}
		for i := range profiles {
			profiles[i].VideoCount = byProfile[profiles[i].ID]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": profiles})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid profile id.")
		return
	}
	row, err := h.q.GetProfile(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Profile not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load profile.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": toDTO(row)})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput(w, r)
	if !ok {
		return
	}
	if errs := in.normalizeAndValidate(); len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": errs})
		return
	}

	row, err := h.q.CreateProfile(r.Context(), sqlc.CreateProfileParams{
		Name:          in.Name,
		Niche:         in.Niche,
		Description:   in.Description,
		Provider:      in.Provider,
		VideoStyle:    in.VideoStyle,
		VideoModel:    in.VideoModel,
		VideoAudio:    in.VideoAudio,
		LookNotes:     in.LookNotes,
		NarratorVoice: in.NarratorVoice,
		DefaultFormat: in.DefaultFormat,
		DefaultCamera: in.DefaultCamera,
		StoryTone:     textOrEmpty(in.StoryTone),
		StoryPacing:   textOrEmpty(in.StoryPacing),
		PictureText:   in.PictureText != nil && *in.PictureText,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to create profile.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"profile": toDTO(row)})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid profile id.")
		return
	}
	in, ok := decodeInput(w, r)
	if !ok {
		return
	}
	if errs := in.normalizeAndValidate(); len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": errs})
		return
	}

	row, err := h.q.UpdateProfile(r.Context(), sqlc.UpdateProfileParams{
		ID:            id,
		Name:          in.Name,
		Niche:         in.Niche,
		Description:   in.Description,
		Provider:      in.Provider,
		VideoStyle:    in.VideoStyle,
		VideoModel:    in.VideoModel,
		VideoAudio:    in.VideoAudio,
		LookNotes:     in.LookNotes,
		NarratorVoice: in.NarratorVoice,
		DefaultFormat: in.DefaultFormat,
		DefaultCamera: in.DefaultCamera,
		StoryTone:     in.StoryTone,
		StoryPacing:   in.StoryPacing,
		PictureText:   in.PictureText,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Profile not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to update profile.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profile": toDTO(row)})
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid profile id.")
		return
	}
	// Look first: once the profile is gone we can no longer tell which stored
	// pictures were its (clip starting images, reference pictures, keyframes).
	imageIDs, err := h.q.ListProfileImageIDs(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete profile.")
		return
	}
	// The files of its code films (kept on the clip store's disk, no expiry): their rows go with the profile.
	filmPaths, err := h.q.ListProfileCodeFilmPaths(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete profile.")
		return
	}
	n, err := h.q.DeleteProfile(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete profile.")
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "Profile not found.")
		return
	}
	for _, p := range filmPaths {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("delete code film file %s: %v", p, err)
		}
	}
	// Drop each picture nothing else uses. A failure only leaves a stray
	// picture behind, so it does not fail the delete.
	for _, imageID := range imageIDs {
		_ = h.q.DeleteImageIfUnused(r.Context(), imageID)
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- helpers -------------------------------------------------------------

// decodeInput reads a JSON body into profileInput, writing a 400 and returning
// ok=false on malformed input.
func decodeInput(w http.ResponseWriter, r *http.Request) (profileInput, bool) {
	var in profileInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return profileInput{}, false
	}
	return in, true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
