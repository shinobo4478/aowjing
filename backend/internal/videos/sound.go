package videos

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/scriptwriter"
)

// maxSoundRunes is the most the sound of a place may hold: one sentence that goes at the end of every clip prompt.
const maxSoundRunes = 300

// checkSound trims the sound of a place (English, its Thai twin) and says what is wrong ("" = fine). The English is
// what the video model receives, so it may hold no Thai letters (the rule of every English prompt).
func checkSound(en, th string) (string, string, string) {
	en, th = strings.TrimSpace(en), strings.TrimSpace(th)
	if utf8.RuneCountInString(en) > maxSoundRunes || utf8.RuneCountInString(th) > maxSoundRunes {
		return en, th, "The sound must be 300 characters or fewer."
	}
	for _, c := range en {
		if unicode.In(c, unicode.Thai) {
			return en, th, "The English sound may not contain Thai letters: translate it first."
		}
	}
	return en, th, ""
}

// pickSound is the sound to save when a request may leave either half out (nil = keep what is there).
func pickSound(en, th *string, curEn, curTh string) (string, string) {
	if en != nil {
		curEn = *en
	}
	if th != nil {
		curTh = *th
	}
	return curEn, curTh
}

// musicAllowed: music inside the clip only for a video that is ONE clip (a review or a single take). A video of
// several shots would get different music in every shot, so its music is added in the editor instead.
func musicAllowed(mode string) bool {
	m := scriptwriter.Mode(mode)
	return m == scriptwriter.ModeReview || m == scriptwriter.ModeSingleTake
}

const musicRefused = "Music inside the clip is only for a one-clip video (a review or a single take); add music to a video of several shots in the editor."

// setMusic turns the music inside the clip on or off (PUT /videos/{id}/music {music}). It changes clips made after.
func (h *Handler) setMusic(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		Music bool `json:"music"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Music && !musicAllowed(v.Mode) {
		writeFieldError(w, "music", musicRefused)
		return
	}
	updated, err := h.q.SetVideoMusic(r.Context(), sqlc.SetVideoMusicParams{ID: v.ID, Music: body.Music})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the music setting.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"video": toVideoDTO(updated, 0, 0)})
}
