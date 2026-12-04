package youtube

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// publishFilm uploads one version of a code film (internal/codefilms) to the YouTube
// account connected to one of the film's profile's channels. The film file is read
// from the clip store's disk (it is kept there with no expiry). Captions are not sent
// (the subtitles are burned into the picture; sending the .srt would need the
// youtube.force-ssl scope: owner's choice 2026-12-04).
func (h *Handler) publishFilm(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.YouTubeConfigured() {
		writeError(w, http.StatusServiceUnavailable, "YouTube is not configured on the server.")
		return
	}
	var body struct {
		FilmID      string `json:"filmId"`
		VersionID   string `json:"versionId"`
		ChannelID   string `json:"channelId"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Privacy     string `json:"privacy"`
		Synthetic   bool   `json:"synthetic"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return
	}
	body.Title = strings.TrimSpace(body.Title)
	if p := metaProblem(body.Title, body.Description, body.Privacy); p != "" {
		writeError(w, http.StatusUnprocessableEntity, p)
		return
	}
	filmID, err1 := pgconv.ParseUUID(body.FilmID)
	versionID, err2 := pgconv.ParseUUID(body.VersionID)
	channelID, err3 := pgconv.ParseUUID(body.ChannelID)
	if err1 != nil || err2 != nil || err3 != nil {
		writeError(w, http.StatusBadRequest, "Valid filmId, versionId and channelId are required.")
		return
	}

	film, err := h.q.GetCodeFilm(r.Context(), filmID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Film not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the film.")
		return
	}
	version, err := h.q.GetCodeFilmVersion(r.Context(), sqlc.GetCodeFilmVersionParams{ID: versionID, FilmID: filmID})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Version not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the version.")
		return
	}
	channel, err := h.q.GetChannel(r.Context(), channelID)
	if err != nil || channel.ProfileID != film.ProfileID {
		writeError(w, http.StatusUnprocessableEntity, "That channel does not belong to the film's profile.")
		return
	}

	video, err := readFilmFile(version.VideoPath)
	if err != nil {
		writeError(w, http.StatusGone, "The film file could not be read: "+err.Error())
		return
	}
	client, ok := h.clientFor(w, r, channelID)
	if !ok {
		return
	}
	synthetic := body.Synthetic
	videoID, err := uploadVideo(r.Context(), client, videoMeta{
		Title: body.Title, Description: body.Description, Privacy: body.Privacy, Synthetic: &synthetic,
	}, video)
	if err != nil {
		writeError(w, http.StatusBadGateway, "YouTube rejected the upload: "+err.Error())
		return
	}
	up, err := h.q.CreateCodeFilmUpload(r.Context(), sqlc.CreateCodeFilmUploadParams{
		CodeFilmVersionID: versionID,
		ChannelID:         channelID,
		YoutubeVideoID:    videoID,
		Privacy:           body.Privacy,
		Title:             body.Title,
		Synthetic:         &synthetic,
	})
	if err != nil {
		// The upload landed; we just couldn't record it. Still a success.
		writeJSON(w, http.StatusOK, map[string]any{"videoId": videoID, "url": watchURL(videoID)})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"videoId": videoID, "url": watchURL(up.YoutubeVideoID)})
}

// metaProblem checks a post's title, description and privacy ("" = fine).
// YouTube counts the title in characters (100) and the description in bytes (5000).
func metaProblem(title, description, privacy string) string {
	switch {
	case title == "" || utf8.RuneCountInString(title) > 100:
		return "Title is required (max 100 characters)."
	case strings.ContainsAny(title, "<>"):
		return "The title may not hold < or >."
	case len(description) > 5000:
		return "Description must be 5000 bytes or fewer (a Thai letter takes 3)."
	case strings.ContainsAny(description, "<>"):
		return "The description may not hold < or >."
	}
	switch privacy {
	case "private", "unlisted", "public":
		return ""
	}
	return `Privacy must be "private", "unlisted" or "public".`
}

func readFilmFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("it is gone from the disk; import the folder again")
		}
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxVideoBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxVideoBytes {
		return nil, errors.New("it is larger than YouTube uploads here allow (256 MB)")
	}
	return b, nil
}

// clientFor returns an HTTP client carrying a fresh token of the channel's YouTube
// account (the refreshed token is saved), or writes the error and returns false.
func (h *Handler) clientFor(w http.ResponseWriter, r *http.Request, channelID pgtype.UUID) (*http.Client, bool) {
	acct, err := h.q.GetYouTubeAccount(r.Context(), channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnprocessableEntity, "That channel is not connected to YouTube.")
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the YouTube connection.")
		return nil, false
	}
	tok, err := freshToken(r.Context(), h.cfg, acct)
	if err != nil {
		writeError(w, http.StatusBadGateway, "Could not refresh the YouTube token — reconnect the channel.")
		return nil, false
	}
	if tok.AccessToken != acct.AccessToken {
		_ = h.q.UpdateYouTubeTokens(r.Context(), sqlc.UpdateYouTubeTokensParams{
			ChannelID:   channelID,
			AccessToken: tok.AccessToken,
			TokenExpiry: pgtype.Timestamptz{Time: tok.Expiry, Valid: true},
		})
	}
	return oauthConfig(h.cfg).Client(r.Context(), tok), true
}
