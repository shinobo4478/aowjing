package videos

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/spendcap"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// clipPlan is what one attempt at a shot will be: the prompt, length, model and price, worked
// out from the shot and its video before anything is saved or paid for.
type clipPlan struct {
	prompt  string
	seconds int16
	// model is a video model key, or a lip-sync model key for a talking shot.
	model string
	audio bool
	// endImageID is the picture the clip ends on (never set for a talking clip).
	endImageID pgtype.UUID
	// beats, when set, are the beats the clip cuts between ([{"prompt": with the style wording,
	// "seconds": n}] as JSON, stored on the attempt and sent as multi_prompt); seconds is then their sum.
	beats []byte
	// usd is the list price of the attempt, for the confirmation and the spending limit.
	usd float64
}

// planClip checks a shot has what its kind of clip needs and works out the attempt.
//
// An ordinary shot (lipsync_model "") is made by the video's model from its starting picture
// and motion prompt, at the length set on the shot. A TALKING shot (a lip-sync model chosen)
// sends its starting picture and its voice-over to that model; the clip is as long as the
// voice-over (rounded up to a second), so the length on the shot is not used and the price
// follows the audio. A text-only clip is never made: a shot always starts from a picture.
func (h *Handler) planClip(ctx context.Context, v sqlc.Video, profile sqlc.Profile, shot sqlc.VideoShot) (clipPlan, *queueError) {
	hasPicture := shot.ImageUrl != "" || shot.ImageID.Valid

	if shot.LipsyncModel != "" {
		lm, ok := studio.LipsyncFor(shot.LipsyncModel)
		if !ok {
			return clipPlan{}, &queueError{field: "lipsyncModel", msg: "This shot's talking model is not known any more; choose another."}
		}
		if !hasPicture {
			return clipPlan{}, &queueError{field: "imageId", msg: "A talking shot needs a picture of the person: give the shot a starting picture first."}
		}
		audio, err := h.q.GetShotAudioForClip(ctx, shot.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return clipPlan{}, &queueError{field: "voice", msg: "A talking shot says its voice-over: make the shot's voice first."}
		}
		if err != nil {
			return clipPlan{}, &queueError{code: http.StatusInternalServerError, msg: "Failed to read the shot's voice-over."}
		}
		seconds, ok := studio.LipsyncSeconds(studio.LipsyncClipMs(int(audio.DurationMs)))
		if !ok {
			return clipPlan{}, &queueError{field: "voice", msg: "The voice-over with its short lead-in is " + strconv.Itoa(seconds) + " s; a talking shot takes up to " + strconv.Itoa(studio.LipsyncMaxSeconds) + " s. Shorten the narration and make the voice again."}
		}
		return clipPlan{
			// The motion prompt goes as written, with no style wording: that wording is for
			// the video models. It is optional here (OmniHuman's prompt is optional, Fabric has none).
			prompt:  shot.Prompt,
			seconds: int16(seconds),
			model:   string(lm.Key),
			usd:     studio.ClipUSDFor(string(lm.Key), seconds, false),
		}, nil
	}

	if shot.Prompt == "" {
		return clipPlan{}, &queueError{field: "prompt", msg: "Write the shot's prompt first."}
	}
	// A shot starts from a picture. That is the path whose length and price are
	// known; a text-only clip has neither a length setting nor a checked price.
	if !hasPicture {
		return clipPlan{}, &queueError{field: "imageId", msg: "Give the shot a starting picture first: make one, reuse one or upload one."}
	}
	// The video model decides which lengths exist (Veo: 4, 6 or 8) and whether an
	// end picture can be used. Checked here, before anything is paid for, so a
	// shot kept from before the model was switched says what to change.
	m := studio.ModelFor(v.VideoModel)
	if !m.ValidSeconds(int(shot.Seconds)) {
		return clipPlan{}, &queueError{field: "seconds", msg: m.Label + " makes shots of " + m.SecondsList() + " seconds; this shot is " + strconv.Itoa(int(shot.Seconds)) + " s. Change its length."}
	}
	// A model that cannot use an end picture (Gemini Omni, Veo Fast) simply does not get the shot's: the
	// screen hides the end picture for such a model, so refusing here would leave a shot nobody can fix
	// (an explainer drafted before this had chained end pictures). The stored picture is kept, unused.
	endID := shot.EndImageID
	if !m.EndPicture {
		endID = pgtype.UUID{}
	}
	// A shot told as beats is one clip that cuts between them, which only some models can do; the
	// length is the beats added up (already the shot's own seconds). Not tried with an end picture.
	if beats := parseBeats(shot.Beats); len(beats) > 0 {
		if !m.MultiPrompt {
			return clipPlan{}, &queueError{field: "beats", msg: m.Label + " cannot cut between beats inside one shot. Switch the video's model to one that can (Kling 4.0 or Gemini Omni), or turn the shot back into an ordinary one."}
		}
		if msg := beatsFitModel(m, beats); msg != "" {
			return clipPlan{}, &queueError{field: "beats", msg: msg + " Edit the beats, or switch the video's model."}
		}
		if endID.Valid {
			return clipPlan{}, &queueError{field: "endImageId", msg: "A shot with beats cannot use an end picture (not tried). Remove the end picture."}
		}
		style := studio.For(profile.VideoStyle)
		type sent struct {
			Prompt  string `json:"prompt"`
			Seconds int    `json:"seconds"`
			Say     string `json:"say,omitempty"`
		}
		out := make([]sent, len(beats))
		texts := make([]string, len(beats))
		for i, b := range beats {
			out[i] = sent{Prompt: style.Compose(b.Prompt, true), Seconds: b.Seconds, Say: b.Say}
			texts[i] = out[i].Prompt
		}
		raw, _ := json.Marshal(out)
		total := beatsTotal(beats)
		return clipPlan{
			prompt:  strings.Join(texts, " "),
			seconds: int16(total),
			model:   string(m.Key),
			audio:   v.VideoAudio,
			beats:   raw,
			usd:     spendcap.ClipUSD(m, total, v.VideoAudio),
		}, nil
	}
	return clipPlan{
		// The style's wording is added here, so the stored prompt is exactly what
		// fal receives (as for a clip made from a template).
		prompt:     studio.For(profile.VideoStyle).Compose(shot.Prompt, true),
		seconds:    shot.Seconds,
		model:      string(m.Key),
		audio:      v.VideoAudio,
		endImageID: endID,
		usd:        spendcap.ClipUSD(m, int(shot.Seconds), v.VideoAudio),
	}, nil
}
