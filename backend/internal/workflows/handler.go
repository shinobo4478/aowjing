// Package workflows takes a drafted video through the steps that follow a draft: the
// cast it needs, its scene, and the pictures of every shot, up to the button that
// makes the clips. It is semi-manual for now: the screen drives it, each paid step asks
// first, and this package stores the workflow and proposes the cast and the scenes
// with the LLM (see internal/scriptwriter/proposals.go). It makes no picture itself:
// pictures are requests to /keyframes, shots are changed through /videos.
package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/scriptwriter"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

const (
	minIdeaRunes = 3
	maxIdeaRunes = 1000

	// maxStateBytes caps what the screen may keep in a workflow's state.
	maxStateBytes = 64 << 10

	// maxProposedCast is the most members one proposal asks for (the video's cast
	// has room for 8 in all).
	maxProposedCast = 4

	// proposeTimeout covers the model's reply (fal's queue wait is up to 3 minutes).
	proposeTimeout = 4 * time.Minute
)

// Proposer proposes a cast and scenes. *scriptwriter.Writer satisfies it.
type Proposer interface {
	ProposeCast(ctx context.Context, r scriptwriter.CastRequest) (scriptwriter.CastProposals, error)
	ProposeScenes(ctx context.Context, r scriptwriter.ScenesRequest) (scriptwriter.ScenesProposal, error)
	PlanScenes(ctx context.Context, r scriptwriter.ScenePlanRequest) (scriptwriter.ScenePlan, error)
}

// Handler serves /workflows.
type Handler struct {
	q        *sqlc.Queries
	proposer Proposer
}

func NewHandler(q *sqlc.Queries, p Proposer) *Handler { return &Handler{q: q, proposer: p} }

// Routes returns the router to mount at /workflows.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Get("/{id}", h.get)
	r.Put("/{id}/state", h.setState)
	r.Delete("/{id}", h.delete)
	r.Post("/{id}/propose-cast", h.proposeCast)
	r.Post("/{id}/propose-scenes", h.proposeScenes)
	r.Post("/{id}/plan-scenes", h.planScenes)
	return r
}

// workflowDTO is the API shape. State is the screen's own JSON, passed through.
type workflowDTO struct {
	ID        string          `json:"id"`
	ProfileID string          `json:"profileId"`
	VideoID   string          `json:"videoId"` // "" when the video was deleted
	Idea      string          `json:"idea"`
	State     json.RawMessage `json:"state"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
}

func toDTO(w sqlc.Workflow) workflowDTO {
	state := json.RawMessage(w.State)
	if len(state) == 0 {
		state = json.RawMessage("{}")
	}
	d := workflowDTO{
		ID: pgconv.UUIDString(w.ID), ProfileID: pgconv.UUIDString(w.ProfileID),
		Idea: w.Idea, State: state,
		CreatedAt: pgconv.TimeString(w.CreatedAt), UpdatedAt: pgconv.TimeString(w.UpdatedAt),
	}
	if w.VideoID.Valid {
		d.VideoID = pgconv.UUIDString(w.VideoID)
	}
	return d
}

// validateIdea trims the idea and checks its length.
func validateIdea(s string) (string, string) {
	s = strings.TrimSpace(s)
	switch n := utf8.RuneCountInString(s); {
	case n < minIdeaRunes:
		return s, "Describe the idea (at least 3 characters)."
	case n > maxIdeaRunes:
		return s, "The idea must be 1000 characters or fewer."
	}
	return s, ""
}

// validateState checks the screen's state: a JSON object of reasonable size.
func validateState(raw json.RawMessage) string {
	if len(raw) > maxStateBytes {
		return "The workflow state is too large."
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return "The state must be a JSON object."
	}
	return ""
}

// hasWorkflow reports whether the workflow is available for this profile's style: every style the studio
// knows (3d, 2d, realistic). Its prompts name no style word (the studio adds the style itself), so one
// pipeline serves all of them; only realistic was tried on real models so far.
func hasWorkflow(style string) bool { return studio.Valid(style) }

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	profileID, err := pgconv.ParseUUID(r.URL.Query().Get("profileId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid profileId query parameter is required.")
		return
	}
	rows, err := h.q.ListWorkflowsByProfile(r.Context(), profileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list workflows.")
		return
	}
	out := make([]workflowDTO, len(rows))
	for i, row := range rows {
		out[i] = toDTO(row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"workflows": out})
}

// create starts a workflow for a video that was just drafted: the draft itself is an
// ordinary video made by POST /videos/draft; this stores the idea and the workflow around
// it. Any fal profile (every style).
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProfileID string `json:"profileId"`
		VideoID   string `json:"videoId"`
		Idea      string `json:"idea"`
	}
	if !decode(w, r, &body) {
		return
	}
	profileID, err := pgconv.ParseUUID(body.ProfileID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid profileId is required.")
		return
	}
	videoID, err := pgconv.ParseUUID(body.VideoID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid videoId is required.")
		return
	}
	idea, msg := validateIdea(body.Idea)
	if msg != "" {
		writeFieldError(w, "idea", msg)
		return
	}
	profile, err := h.q.GetProfile(r.Context(), profileID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Profile not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load profile.")
		return
	}
	if !generate.MakesVideo(profile.Provider) || !hasWorkflow(profile.VideoStyle) {
		writeFieldError(w, "profileId", "Workflows are built for fal.ai video profiles.")
		return
	}
	video, err := h.q.GetVideo(r.Context(), videoID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && video.ProfileID != profileID) {
		writeError(w, http.StatusNotFound, "Video not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the video.")
		return
	}
	row, err := h.q.CreateWorkflow(r.Context(), sqlc.CreateWorkflowParams{ProfileID: profileID, VideoID: videoID, Idea: idea})
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" { // unique_violation: one workflow per video
			writeError(w, http.StatusConflict, "This video already has a workflow.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Failed to start the workflow.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"workflow": toDTO(row)})
}

func (h *Handler) load(w http.ResponseWriter, r *http.Request) (sqlc.Workflow, bool) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid workflow id.")
		return sqlc.Workflow{}, false
	}
	row, err := h.q.GetWorkflow(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Workflow not found.")
		return sqlc.Workflow{}, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the workflow.")
		return sqlc.Workflow{}, false
	}
	return row, true
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	row, ok := h.load(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workflow": toDTO(row)})
}

// setState replaces the state the screen keeps. The server does not interpret it.
func (h *Handler) setState(w http.ResponseWriter, r *http.Request) {
	row, ok := h.load(w, r)
	if !ok {
		return
	}
	var body struct {
		State json.RawMessage `json:"state"`
	}
	if !decode(w, r, &body) {
		return
	}
	if msg := validateState(body.State); msg != "" {
		writeFieldError(w, "state", msg)
		return
	}
	updated, err := h.q.SetWorkflowState(r.Context(), sqlc.SetWorkflowStateParams{ID: row.ID, State: body.State})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the workflow.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workflow": toDTO(updated)})
}

// delete removes the workflow; its video stays. Picture requests it kept (cast and scene
// candidates) are swept away the next time a picture request is made.
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	row, ok := h.load(w, r)
	if !ok {
		return
	}
	if _, err := h.q.DeleteWorkflow(r.Context(), row.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete the workflow.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// context gathers what both proposals need: the profile, the video's scene and the
// starting-picture prompts of its shots, and the VIDEO's cast (who is already in this film).
type proposalContext struct {
	profile sqlc.Profile
	video   sqlc.Video
	shots   []string
	cast    []scriptwriter.CastNote
}

func (h *Handler) proposalContext(w http.ResponseWriter, r *http.Request, row sqlc.Workflow) (proposalContext, bool) {
	var pc proposalContext
	if !row.VideoID.Valid {
		writeError(w, http.StatusConflict, "The video of this workflow was deleted.")
		return pc, false
	}
	var err error
	if pc.profile, err = h.q.GetProfile(r.Context(), row.ProfileID); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load profile.")
		return pc, false
	}
	if pc.video, err = h.q.GetVideo(r.Context(), row.VideoID); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the video.")
		return pc, false
	}
	shots, err := h.q.ListShots(r.Context(), row.VideoID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the shots.")
		return pc, false
	}
	for _, s := range shots {
		pc.shots = append(pc.shots, s.PicturePrompt)
	}
	members, err := h.q.ListVideoCastMembers(r.Context(), row.VideoID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the cast.")
		return pc, false
	}
	for _, m := range members {
		pc.cast = append(pc.cast, scriptwriter.CastNote{Role: m.Role, Name: m.Name, Note: m.Note, Call: m.CallName})
	}
	return pc, true
}

func (pc proposalContext) brief() scriptwriter.Brief {
	return scriptwriter.Brief{
		ProfileName: pc.profile.Name, Niche: pc.profile.Niche, Description: pc.profile.Description,
		StoryTone: pc.profile.StoryTone, StoryPacing: pc.profile.StoryPacing,
		VideoStyle: pc.profile.VideoStyle,
	}
}

// proposeCast asks the LLM which cast the story needs. It saves nothing and makes no
// picture: the screen shows the members, makes their pictures (asking first) and adds the
// chosen ones to the video's cast. The only cost is the model's reply.
func (h *Handler) proposeCast(w http.ResponseWriter, r *http.Request) {
	row, ok := h.load(w, r)
	if !ok {
		return
	}
	pc, ok := h.proposalContext(w, r, row)
	if !ok {
		return
	}
	room := studio.MaxCastMembers - len(pc.cast)
	if room <= 0 {
		writeFieldError(w, "cast", "This video's cast is full; remove a member first or skip this step.")
		return
	}
	if room > maxProposedCast {
		room = maxProposedCast
	}
	// A one-clip product review has ONE person (?format=review): the product comes from its own pictures.
	review := r.URL.Query().Get("format") == "review"
	if review {
		room = 1
	}
	ctx, cancel := context.WithTimeout(r.Context(), proposeTimeout)
	defer cancel()
	res, err := h.proposer.ProposeCast(ctx, scriptwriter.CastRequest{
		Brief: pc.brief(), Idea: row.Idea, Scene: pc.video.Scene, Shots: pc.shots, Existing: pc.cast, Max: room, Review: review,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "The cast could not be proposed: "+err.Error())
		return
	}
	type memberDTO struct {
		Role      string `json:"role"`
		Name      string `json:"name"`
		CallName  string `json:"callName"`
		Note      string `json:"note"`
		PictureEn string `json:"pictureEn"`
		PictureTh string `json:"pictureTh"`
	}
	out := make([]memberDTO, len(res.Members))
	for i, m := range res.Members {
		out[i] = memberDTO{Role: m.Role, Name: m.Name, CallName: m.Call, Note: m.Note, PictureEn: m.PictureEn, PictureTh: m.PictureTh}
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": out, "costUsd": res.CostUSD, "model": res.Model, "room": room})
}

// proposeScenes asks the LLM for alternative scenes (the draft's own scene stays an option
// on the screen). It saves nothing and makes no picture.
func (h *Handler) proposeScenes(w http.ResponseWriter, r *http.Request) {
	row, ok := h.load(w, r)
	if !ok {
		return
	}
	pc, ok := h.proposalContext(w, r, row)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), proposeTimeout)
	defer cancel()
	res, err := h.proposer.ProposeScenes(ctx, scriptwriter.ScenesRequest{
		Brief: pc.brief(), Idea: row.Idea, Scene: pc.video.Scene, Shots: pc.shots, Count: 2,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "The scenes could not be proposed: "+err.Error())
		return
	}
	type sceneDTO struct {
		Scene   string `json:"scene"`
		SceneTh string `json:"sceneTh"`
	}
	out := make([]sceneDTO, len(res.Scenes))
	for i, s := range res.Scenes {
		out[i] = sceneDTO{Scene: s.Scene, SceneTh: s.SceneTh}
	}
	writeJSON(w, http.StatusOK, map[string]any{"scenes": out, "costUsd": res.CostUSD, "model": res.Model})
}

// planScenes asks the LLM which places the film needs (one or several, at most 4) and which shot
// happens in which. It saves nothing and makes no picture: the screen shows the plan to choose from
// and edit.
func (h *Handler) planScenes(w http.ResponseWriter, r *http.Request) {
	row, ok := h.load(w, r)
	if !ok {
		return
	}
	pc, ok := h.proposalContext(w, r, row)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), proposeTimeout)
	defer cancel()
	res, err := h.proposer.PlanScenes(ctx, scriptwriter.ScenePlanRequest{
		Brief: pc.brief(), Idea: row.Idea, Scene: pc.video.Scene, Shots: pc.shots, Max: 4,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "The scenes could not be planned: "+err.Error())
		return
	}
	type plannedDTO struct {
		Name    string `json:"name"`
		Scene   string `json:"scene"`
		SceneTh string `json:"sceneTh"`
	}
	out := make([]plannedDTO, len(res.Scenes))
	for i, s := range res.Scenes {
		out[i] = plannedDTO{Name: s.Name, Scene: s.Scene, SceneTh: s.SceneTh}
	}
	writeJSON(w, http.StatusOK, map[string]any{"scenes": out, "assign": res.Assign, "costUsd": res.CostUSD, "model": res.Model})
}

// --- helpers ----------------------------------------------------------------

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeFieldError(w http.ResponseWriter, field, msg string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": map[string]string{field: msg}})
}
