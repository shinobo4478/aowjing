// Package codefilms keeps "code films": finished short films made OUTSIDE this app
// with the Lemo-Opuscar Claude Code plugin (picture rendered in code, sound mixed,
// subtitles burned in). Phase 1 imports a film's folder from the browser, plays it
// and hands it to the YouTube uploader; nothing here calls an AI or renders.
// Mounted at /code-films.
//
// A film is one folder per profile; each import of that folder is a new VERSION
// (phase 2's rebuild job will add versions the same way). The mp4 goes to the clip
// store's folder with no expiry (owner's decision 2026-12-04), the poster and the
// text files go in the row.
package codefilms

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

const (
	// SettingRoot is the folder on the owner's machine that holds the film folders
	// (e.g. H:\Workspace\opuscar-project). Only recorded for phase 2 (build.sh runs there).
	SettingRoot = "codeFilmRoot"
	// SettingSynthetic is the default of the "altered or synthetic content" tick when posting: "off" = unticked, anything else = ticked.
	SettingSynthetic = "youtubeSynthetic"

	maxTextBytes   = 256 << 10
	maxSrtBytes    = 1 << 20
	maxPosterBytes = 8 << 20
	maxFolderLen   = 100
	maxTitleLen    = 200
	// The whole import request: the film plus a few small files.
	maxImportBytes = clipstore.MaxBytes + 16<<20
)

// Store is what the handler needs of the clip store.
type Store interface {
	Put(ctx context.Context, name string, r io.Reader) (string, error)
	Open(path string) (*os.File, error)
	Delete(path string) error
}

type Handler struct {
	q     *sqlc.Queries
	store Store
	// openDir shows a folder in the file manager of the machine the api runs on (a field so tests do not open windows).
	openDir func(dir string) error
}

func NewHandler(q *sqlc.Queries, store Store) *Handler {
	return &Handler{q: q, store: store, openDir: openInFileManager}
}

// Routes returns the router to mount at /code-films.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.importFilm)
	r.Get("/{id}", h.get)
	r.Patch("/{id}", h.rename)
	r.Delete("/{id}", h.delete)
	r.Get("/{id}/post-draft", h.postDraft)
	r.Post("/{id}/open-folder", h.openFolder)
	r.Get("/{id}/versions/{vid}/video", h.video)
	r.Get("/{id}/versions/{vid}/poster", h.poster)
	r.Get("/{id}/versions/{vid}/subtitles", h.subtitles)
	return r
}

// --- list / get -----------------------------------------------------------

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	profileID, err := pgconv.ParseUUID(r.URL.Query().Get("profileId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid profileId query parameter is required.")
		return
	}
	rows, err := h.q.ListCodeFilms(r.Context(), profileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list films.")
		return
	}
	out := make([]filmSummaryDTO, len(rows))
	for i, f := range rows {
		id, vid := pgconv.UUIDString(f.ID), pgconv.UUIDString(f.VersionID)
		out[i] = filmSummaryDTO{
			ID: id, Folder: f.Folder, Title: f.Title, Status: f.Status,
			UpdatedAt: pgconv.TimeString(f.UpdatedAt), VersionNumber: int(f.VersionNumber),
			DurationMs: int(f.DurationMs), Width: int(f.Width), Height: int(f.Height), SizeBytes: f.SizeBytes,
			VideoURL: versionURL(id, vid, "video"), UploadCount: int(f.UploadCount),
		}
		if f.HasPoster {
			out[i].PosterURL = versionURL(id, vid, "poster")
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"films": out})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	d, err := h.filmDetail(r.Context(), film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the film.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"film": d})
}

func (h *Handler) filmDetail(ctx context.Context, film sqlc.CodeFilm) (filmDTO, error) {
	id := pgconv.UUIDString(film.ID)
	d := filmDTO{
		ID: id, ProfileID: pgconv.UUIDString(film.ProfileID), Folder: film.Folder, Title: film.Title,
		Status: film.Status, CreatedAt: pgconv.TimeString(film.CreatedAt), UpdatedAt: pgconv.TimeString(film.UpdatedAt),
		Versions: []versionDTO{}, Uploads: []uploadDTO{},
	}
	if root, _ := h.q.GetSetting(ctx, SettingRoot); strings.TrimSpace(root) != "" {
		d.SourceDir = filepath.Join(strings.TrimSpace(root), film.Folder)
		d.SourceDirExists = isDir(d.SourceDir)
	}
	versions, err := h.q.ListCodeFilmVersions(ctx, film.ID)
	if err != nil {
		return d, err
	}
	for _, v := range versions {
		vid := pgconv.UUIDString(v.ID)
		vd := versionDTO{
			ID: vid, Number: int(v.Number), Source: v.Source, VideoName: v.VideoName, SizeBytes: v.SizeBytes,
			DurationMs: int(v.DurationMs), Width: int(v.Width), Height: int(v.Height),
			SrtName: v.SrtName, Srt: v.Srt, Treatment: v.Treatment, Facts: v.Facts, Credits: v.Credits,
			BuildLog: v.BuildLog, LoudnessLufs: v.LoudnessLufs, Readcheck: v.Readcheck,
			CreatedAt: pgconv.TimeString(v.CreatedAt), VideoURL: versionURL(id, vid, "video"),
			Sources: SourcesFrom(v.Facts), Logline: LoglineFrom(v.Treatment),
		}
		if _, err := os.Stat(v.VideoPath); err != nil {
			vd.FileMissing = true
			vd.VideoURL = ""
		}
		if v.HasPoster {
			vd.PosterURL = versionURL(id, vid, "poster")
		}
		if v.Srt != "" {
			vd.SrtURL = versionURL(id, vid, "subtitles")
		}
		d.Versions = append(d.Versions, vd)
	}
	uploads, err := h.q.ListCodeFilmUploads(ctx, film.ID)
	if err != nil {
		return d, err
	}
	for _, u := range uploads {
		d.Uploads = append(d.Uploads, uploadDTO{
			ID: pgconv.UUIDString(u.ID), VersionNumber: int(u.VersionNumber), ChannelName: u.ChannelName,
			YoutubeVideoID: u.YoutubeVideoID, URL: "https://www.youtube.com/watch?v=" + u.YoutubeVideoID,
			Privacy: u.Privacy, Title: u.Title, Synthetic: u.Synthetic, CreatedAt: pgconv.TimeString(u.CreatedAt),
		})
	}
	return d, nil
}

// --- import ---------------------------------------------------------------

// importFilm takes the film folder's files as multipart parts: profileId, folder
// (the folder's name), video (the finished mp4, required), and optionally poster,
// srt, treatment, facts, credits. The same folder again = a new version.
func (h *Handler) importFilm(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	// Parts above 32 MB spill to temporary files (removed by RemoveAll below).
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "Could not read the upload (is the film larger than 300 MB?).")
		return
	}
	defer r.MultipartForm.RemoveAll()

	fieldErr := func(field, msg string) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": msg, "errors": map[string]string{field: msg}})
	}
	profileID, err := pgconv.ParseUUID(r.FormValue("profileId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid profileId is required.")
		return
	}
	if _, err := h.q.GetProfile(r.Context(), profileID); err != nil {
		writeError(w, http.StatusNotFound, "Profile not found.")
		return
	}
	folder := strings.TrimSpace(r.FormValue("folder"))
	if p := FolderProblem(folder); p != "" {
		fieldErr("folder", p)
		return
	}

	vf, vh, err := r.FormFile("video")
	if err != nil {
		fieldErr("video", "The folder has no finished .mp4 film.")
		return
	}
	defer vf.Close()
	if vh.Size > clipstore.MaxBytes {
		fieldErr("video", "The film is larger than 300 MB.")
		return
	}

	texts := map[string]string{}
	for _, name := range []string{"treatment", "facts", "credits"} {
		t, problem := readText(r, name, maxTextBytes)
		if problem != "" {
			fieldErr(name, problem)
			return
		}
		texts[name] = t
	}
	srt, problem := readText(r, "srt", maxSrtBytes)
	if problem != "" {
		fieldErr("srt", problem)
		return
	}
	srtName := ""
	if _, sh, err := r.FormFile("srt"); err == nil {
		srtName = filepath.Base(sh.Filename)
	}
	poster, posterType, problem := readPoster(r)
	if problem != "" {
		fieldErr("poster", problem)
		return
	}

	// Store the film, then read its header from the stored file.
	path, err := h.store.Put(r.Context(), "film-"+randomName(), vf)
	if err != nil {
		if errors.Is(err, clipstore.ErrTooLarge) {
			fieldErr("video", "The film is larger than 300 MB.")
			return
		}
		log.Printf("code film: store %s: %v", folder, err)
		writeError(w, http.StatusInternalServerError, "Could not store the film file.")
		return
	}
	keep := false
	defer func() {
		if !keep {
			_ = h.store.Delete(path)
		}
	}()
	f, err := h.store.Open(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Could not read the stored film.")
		return
	}
	st, _ := f.Stat()
	info, err := ReadMP4(f, st.Size())
	_ = f.Close()
	if err != nil {
		fieldErr("video", "That file is not an MP4 film this app can read.")
		return
	}

	film, err := h.q.GetCodeFilmByFolder(r.Context(), sqlc.GetCodeFilmByFolderParams{ProfileID: profileID, Folder: folder})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		title := TitleFrom(texts["treatment"])
		if title == "" {
			title = folder
		}
		film, err = h.q.CreateCodeFilm(r.Context(), sqlc.CreateCodeFilmParams{ProfileID: profileID, Folder: folder, Title: truncateRunes(title, maxTitleLen)})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to save the film.")
			return
		}
	case err != nil:
		writeError(w, http.StatusInternalServerError, "Failed to look up the film.")
		return
	}
	number, err := h.q.NextCodeFilmVersionNumber(r.Context(), film.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to number the version.")
		return
	}
	if _, err := h.q.CreateCodeFilmVersion(r.Context(), sqlc.CreateCodeFilmVersionParams{
		FilmID: film.ID, Number: number, Source: "import", VideoPath: path, VideoName: filepath.Base(vh.Filename),
		SizeBytes: st.Size(), DurationMs: int32(info.DurationMs), Width: int32(info.Width), Height: int32(info.Height),
		Poster: poster, PosterType: posterType, Srt: srt, SrtName: srtName,
		Treatment: texts["treatment"], Facts: texts["facts"], Credits: texts["credits"],
	}); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the version.")
		return
	}
	keep = true
	_ = h.q.TouchCodeFilm(r.Context(), film.ID)
	d, err := h.filmDetail(r.Context(), film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Imported, but failed to reload the film.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"film": d})
}

// FolderProblem says what is wrong with a film folder's name ("" = fine).
func FolderProblem(folder string) string {
	switch {
	case folder == "":
		return "The folder name is missing."
	case utf8.RuneCountInString(folder) > maxFolderLen:
		return "The folder name is longer than 100 characters."
	case strings.ContainsAny(folder, `/\:`) || folder == "." || folder == "..":
		return "The folder name may not hold / \\ or :."
	}
	return ""
}

// readText reads an optional text part (UTF-8, a byte-order mark dropped, CRLF kept as LF).
func readText(r *http.Request, field string, max int64) (string, string) {
	f, h, err := r.FormFile(field)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	if h.Size > max {
		return "", "The file " + h.Filename + " is too large."
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(b)) > max {
		return "", "Could not read " + h.Filename + "."
	}
	b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
	if !utf8.Valid(b) {
		return "", h.Filename + " is not UTF-8 text."
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n"), ""
}

func readPoster(r *http.Request) ([]byte, string, string) {
	f, h, err := r.FormFile("poster")
	if err != nil {
		return nil, "", ""
	}
	defer f.Close()
	if h.Size > maxPosterBytes {
		return nil, "", "The poster is larger than 8 MB."
	}
	b, err := io.ReadAll(io.LimitReader(f, maxPosterBytes+1))
	if err != nil || len(b) > maxPosterBytes {
		return nil, "", "Could not read the poster."
	}
	ct := http.DetectContentType(b)
	if ct != "image/jpeg" && ct != "image/png" {
		return nil, "", "The poster must be a JPG or PNG picture."
	}
	return b, ct, ""
}

func randomName() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// --- rename / delete ------------------------------------------------------

func (h *Handler) rename(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleLen {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "A title of 1 to 200 characters is required.", "errors": map[string]string{"title": "1 to 200 characters."}})
		return
	}
	film, err := h.q.RenameCodeFilm(r.Context(), sqlc.RenameCodeFilmParams{ID: film.ID, Title: title})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to rename the film.")
		return
	}
	d, err := h.filmDetail(r.Context(), film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Renamed, but failed to reload the film.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"film": d})
}

// delete removes the film, its versions, their files and their upload records
// (the videos on YouTube stay). The owner's own folder is never touched.
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	paths, err := h.q.ListCodeFilmVideoPaths(r.Context(), film.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete the film.")
		return
	}
	if _, err := h.q.DeleteCodeFilm(r.Context(), film.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete the film.")
		return
	}
	for _, p := range paths {
		if err := h.store.Delete(p); err != nil {
			log.Printf("code film: delete %s: %v", p, err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- files ----------------------------------------------------------------

// video serves a version's mp4 (Range requests work, so a <video> can seek).
func (h *Handler) video(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVersion(w, r)
	if !ok {
		return
	}
	f, err := h.store.Open(v.VideoPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusGone, "The film file is gone from the disk: import the folder again.")
			return
		}
		writeError(w, http.StatusInternalServerError, "Failed to open the film.")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to read the film.")
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if r.URL.Query().Get("download") != "" {
		w.Header().Set("Content-Disposition", attachment(v.VideoName))
	}
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (h *Handler) poster(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVersion(w, r)
	if !ok {
		return
	}
	if len(v.Poster) == 0 {
		writeError(w, http.StatusNotFound, "This version has no poster.")
		return
	}
	w.Header().Set("Content-Type", v.PosterType)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(v.Poster)
}

func (h *Handler) subtitles(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVersion(w, r)
	if !ok {
		return
	}
	if v.Srt == "" {
		writeError(w, http.StatusNotFound, "This version has no subtitles file.")
		return
	}
	name := v.SrtName
	if name == "" {
		name = "subtitles.srt"
	}
	w.Header().Set("Content-Type", "application/x-subrip; charset=utf-8")
	w.Header().Set("Content-Disposition", attachment(name))
	_, _ = io.WriteString(w, v.Srt)
}

// attachment is a Content-Disposition that keeps a Thai or other non-ASCII name.
func attachment(name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return `attachment; filename="` + ascii + `"; filename*=UTF-8''` + url.PathEscape(name)
}

// --- post draft -----------------------------------------------------------

// postDraft proposes the title and description for posting a version (the latest
// unless ?versionId=), and whether the synthetic-content tick starts on.
func (h *Handler) postDraft(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	versions, err := h.q.ListCodeFilmVersions(r.Context(), film.ID)
	if err != nil || len(versions) == 0 {
		writeError(w, http.StatusInternalServerError, "Failed to load the film's versions.")
		return
	}
	v := versions[0]
	if want := r.URL.Query().Get("versionId"); want != "" {
		found := false
		for _, x := range versions {
			if pgconv.UUIDString(x.ID) == want {
				v, found = x, true
			}
		}
		if !found {
			writeError(w, http.StatusNotFound, "Version not found.")
			return
		}
	}
	synth, _ := h.q.GetSetting(r.Context(), SettingSynthetic)
	writeJSON(w, http.StatusOK, map[string]any{
		"versionId":   pgconv.UUIDString(v.ID),
		"title":       truncateRunes(film.Title, 100),
		"description": DraftDescription(v.Treatment, v.Facts, v.Credits),
		"synthetic":   strings.TrimSpace(synth) != "off",
	})
}

// --- helpers ----------------------------------------------------------------

func (h *Handler) loadFilm(w http.ResponseWriter, r *http.Request) (sqlc.CodeFilm, bool) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid film id.")
		return sqlc.CodeFilm{}, false
	}
	film, err := h.q.GetCodeFilm(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Film not found.")
		return film, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the film.")
		return film, false
	}
	return film, true
}

func (h *Handler) loadVersion(w http.ResponseWriter, r *http.Request) (sqlc.CodeFilmVersion, bool) {
	filmID, err1 := pgconv.ParseUUID(chi.URLParam(r, "id"))
	vid, err2 := pgconv.ParseUUID(chi.URLParam(r, "vid"))
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, "Invalid film or version id.")
		return sqlc.CodeFilmVersion{}, false
	}
	v, err := h.q.GetCodeFilmVersion(r.Context(), sqlc.GetCodeFilmVersionParams{ID: vid, FilmID: filmID})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Version not found.")
		return v, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the version.")
		return v, false
	}
	return v, true
}

func versionURL(filmID, versionID, what string) string {
	return "/code-films/" + filmID + "/versions/" + versionID + "/" + what
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// --- DTOs -------------------------------------------------------------------

type filmSummaryDTO struct {
	ID            string `json:"id"`
	Folder        string `json:"folder"`
	Title         string `json:"title"`
	Status        string `json:"status"`
	UpdatedAt     string `json:"updatedAt"`
	VersionNumber int    `json:"versionNumber"`
	DurationMs    int    `json:"durationMs"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	SizeBytes     int64  `json:"sizeBytes"`
	VideoURL      string `json:"videoUrl"`
	PosterURL     string `json:"posterUrl"`
	UploadCount   int    `json:"uploadCount"`
}

type filmDTO struct {
	ID        string `json:"id"`
	ProfileID string `json:"profileId"`
	Folder    string `json:"folder"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	// SourceDir is codeFilmRoot + folder ("" while no root is set): where phase 2 will build.
	SourceDir string `json:"sourceDir"`
	// SourceDirExists: that folder is on the machine the api runs on, so "open folder" can show it.
	SourceDirExists bool         `json:"sourceDirExists"`
	CreatedAt       string       `json:"createdAt"`
	UpdatedAt       string       `json:"updatedAt"`
	Versions        []versionDTO `json:"versions"`
	Uploads         []uploadDTO  `json:"uploads"`
}

type versionDTO struct {
	ID           string   `json:"id"`
	Number       int      `json:"number"`
	Source       string   `json:"source"`
	VideoName    string   `json:"videoName"`
	SizeBytes    int64    `json:"sizeBytes"`
	DurationMs   int      `json:"durationMs"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	VideoURL     string   `json:"videoUrl"`
	FileMissing  bool     `json:"fileMissing"`
	PosterURL    string   `json:"posterUrl"`
	SrtURL       string   `json:"srtUrl"`
	SrtName      string   `json:"srtName"`
	Srt          string   `json:"srt"`
	Treatment    string   `json:"treatment"`
	Logline      string   `json:"logline"`
	Facts        string   `json:"facts"`
	Sources      []string `json:"sources"`
	Credits      string   `json:"credits"`
	BuildLog     string   `json:"buildLog"`
	LoudnessLufs *float64 `json:"loudnessLufs"`
	Readcheck    string   `json:"readcheck"`
	CreatedAt    string   `json:"createdAt"`
}

type uploadDTO struct {
	ID             string `json:"id"`
	VersionNumber  int    `json:"versionNumber"`
	ChannelName    string `json:"channelName"`
	YoutubeVideoID string `json:"youtubeVideoId"`
	URL            string `json:"url"`
	Privacy        string `json:"privacy"`
	Title          string `json:"title"`
	Synthetic      *bool  `json:"synthetic"`
	CreatedAt      string `json:"createdAt"`
}
