package codefilms

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// BuildQueue hands a build to the worker (queue.Client).
type BuildQueue interface {
	EnqueueCodeFilmBuild(ctx context.Context, filmID string, voice bool) error
	EnqueueCodeFilmEdit(ctx context.Context, editID string) error
}

// WithQueue lets the handler start builds (without it POST /build answers 503).
func (h *Handler) WithQueue(bq BuildQueue) *Handler {
	h.builds = bq
	return h
}

// build starts a rebuild of the film from its folder: POST /code-films/{id}/build {voice}.
// 422 when there is no root, the folder is not on this machine, it has no build.sh or no
// sh is found; 409 while a build of this film runs. 202 with the film (status "building").
func (h *Handler) build(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	if h.builds == nil {
		writeError(w, http.StatusServiceUnavailable, "Builds need the job queue, which this server does not have.")
		return
	}
	var body struct {
		Voice bool `json:"voice"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return
	}
	d, err := h.filmDetail(r.Context(), film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the film.")
		return
	}
	switch {
	case d.SourceDir == "":
		writeError(w, http.StatusUnprocessableEntity, "Set the film root folder in Settings → Code films first.")
		return
	case !d.SourceDirExists:
		writeError(w, http.StatusUnprocessableEntity, "The folder "+d.SourceDir+" is not on the computer that runs the app, so it cannot be built here.")
		return
	}
	if st, err := os.Stat(filepath.Join(d.SourceDir, "build.sh")); err != nil || st.IsDir() {
		writeError(w, http.StatusUnprocessableEntity, "The folder "+d.SourceDir+" has no build.sh.")
		return
	}
	shSetting, _ := h.q.GetSetting(r.Context(), SettingShell)
	if _, err := FindShell(shSetting); err != nil {
		writeError(w, http.StatusUnprocessableEntity, capitalize(err.Error())+".")
		return
	}
	film, err = h.q.StartCodeFilmBuild(r.Context(), sqlc.StartCodeFilmBuildParams{ID: film.ID, Voice: body.Voice, StaleMinutes: buildStaleMinutes})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, "A build of this film is already running.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to start the build.")
		return
	}
	if err := h.builds.EnqueueCodeFilmBuild(r.Context(), pgconv.UUIDString(film.ID), body.Voice); err != nil {
		_ = h.q.FinishCodeFilmBuild(r.Context(), sqlc.FinishCodeFilmBuildParams{ID: film.ID, Status: "failed", BuildError: "Could not queue the build: " + err.Error()})
		writeError(w, http.StatusInternalServerError, "Could not queue the build (is Redis running?).")
		return
	}
	d, err = h.filmDetail(r.Context(), film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Build queued, but failed to reload the film.")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"film": d})
}

// buildStatus is the small reply the page polls while a build runs: GET /code-films/{id}/build.
func (h *Handler) buildStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid film id.")
		return
	}
	b, err := h.q.GetCodeFilmBuild(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Film not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the build.")
		return
	}
	writeJSON(w, http.StatusOK, buildDTO{
		Status: b.Status, Log: b.BuildLog, Error: b.BuildError, Voice: b.BuildVoice,
		StartedAt: pgconv.TimeString(b.BuildStartedAt), FinishedAt: pgconv.TimeString(b.BuildFinishedAt),
	})
}

// buildDTO is the film's current or last build.
type buildDTO struct {
	Status     string `json:"status"`
	Log        string `json:"log"`
	Error      string `json:"error"`
	Voice      bool   `json:"voice"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt"`
}
