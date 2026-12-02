package generations

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"

	"github.com/shinobo4478/aowjing/backend/internal/audiopad"
	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/images"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// Runner executes a queued generation: load it, pick the generator for its
// provider, run it over the stored prompt, and record the outcome. Called by
// cmd/worker.
type Runner struct {
	q       *sqlc.Queries
	fakeFal bool
	store   *clipstore.DiskStore // nil = clips are not kept
	// omniBase points the Omni generator at another host; only tests set it.
	omniBase string
}

func NewRunner(q *sqlc.Queries, fakeFal bool, store *clipstore.DiskStore) *Runner {
	return &Runner{q: q, fakeFal: fakeFal, store: store}
}

// generatorFor maps a clip's provider key to a Generator. "fal" reads the
// API key from the settings store each time (it may have just been set); which
// fal models it calls, and whether the clip has sound, come from the video model
// and sound setting the clip was asked for (see studio.VideoModel).
func (rn *Runner) generatorFor(ctx context.Context, provider, videoModel string, videoAudio bool, aspect string) (generate.Generator, error) {
	if provider == "fal" || provider == "google" {
		if rn.fakeFal {
			return generate.FakeFalGenerator{}, nil
		}
		// Gemini Omni is on Google's own API, with its own key.
		if _, talking := studio.LipsyncFor(videoModel); !talking {
			if m := studio.ModelFor(videoModel); m.Wire == studio.WireOmni {
				key, err := rn.q.GetSetting(ctx, "geminiApiKey")
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return nil, err
				}
				return generate.NewGeminiOmniGenerator(key, generate.OmniSpec{Model: m.ImageModel, AspectRatio: m.AspectFor(aspect), Resolution: m.Resolution, BaseURL: rn.omniBase}), nil
			}
		}
		key, err := rn.q.GetSetting(ctx, "falApiKey")
		if errors.Is(err, pgx.ErrNoRows) {
			key = "" // NewFalVideoGenerator reports the missing-key error itself
		} else if err != nil {
			return nil, err
		}
		return generate.NewFalVideoGenerator(key, falSpec(videoModel, videoAudio, aspect)), nil
	}
	return generate.TextGenerator{}, nil
}

// falSpec turns a video model key and a sound setting into the fal models
// and input shape the generator uses.
func falSpec(videoModel string, videoAudio bool, aspect string) generate.FalVideoSpec {
	// A talking clip names a lip-sync model: one endpoint, one resolution, no sound setting.
	if lm, ok := studio.LipsyncFor(videoModel); ok {
		return generate.FalVideoSpec{Wire: lm.Wire, Endpoint: lm.Endpoint, Resolution: lm.Resolution}
	}
	m := studio.ModelFor(videoModel)
	return generate.FalVideoSpec{
		Wire:           string(m.Wire),
		TextModel:      m.TextModel,
		ImageModel:     m.ImageModel,
		FirstLastModel: m.FirstLastModel,
		EndPicture:     m.EndPicture,
		DefaultSeconds: m.DefaultSeconds,
		Audio:          videoAudio,
		Resolution:     m.Resolution,
		// A model that can be told the frame shape (Veo, Seedance) gets the video's, or its first when
		// it cannot make that one; the others follow the picture, which is cut to the shape.
		AspectRatio: m.AspectFor(aspect),
	}
}

// imageFor returns the starting image to hand the generator: the pasted link,
// or — for an uploaded picture — a data URI ("data:image/png;base64,…"), which
// fal accepts in place of a public URL. "" means no image.
func (rn *Runner) imageFor(ctx context.Context, row sqlc.GetGenerationRow) (string, error) {
	if !row.ImageID.Valid {
		return row.ImageUrl, nil
	}
	img, err := rn.q.GetImage(ctx, row.ImageID)
	if err != nil {
		return "", err
	}
	return images.DataURI(img.ContentType, img.Data), nil
}

// Run processes one generation by id. A provider failure is stored on the row
// (status "failed") and is not returned — the job is done. A real error (bad
// id, DB down) is returned so asynq retries.
func (rn *Runner) Run(ctx context.Context, generationID string) error {
	id, err := pgconv.ParseUUID(generationID)
	if err != nil {
		return err
	}
	row, err := rn.q.GetGeneration(ctx, id)
	if err != nil {
		return err
	}

	gen, err := rn.generatorFor(ctx, row.Provider, row.VideoModel, row.VideoAudio, row.Aspect)
	if err != nil {
		return err
	}

	imageURL, err := rn.imageFor(ctx, row)
	if err != nil {
		return err
	}
	// The picture the clip should end on, if the shot has one (a stored picture;
	// a data URI like the starting one).
	endURL := ""
	if row.EndImageID.Valid {
		end, err := rn.q.GetImage(ctx, row.EndImageID)
		if err != nil {
			return err
		}
		endURL = images.DataURI(end.ContentType, end.Data)
	}

	finish := sqlc.FinishGenerationParams{ID: id, Provider: row.Provider, OutputKind: "text"}
	req := generate.Request{Prompt: row.InputPrompt, ImageURL: imageURL, EndImageURL: endURL, Seconds: int(row.Seconds)}
	// A clip told as beats (Kling 4.0 multi_prompt): the beats were saved on the row when it was queued.
	if len(row.Beats) > 0 {
		var beats []generate.Beat
		if err := json.Unmarshal(row.Beats, &beats); err == nil && len(beats) > 0 {
			req.Beats = beats
		}
	}

	// Gemini Omni takes the characters' pictures along with the first frame, and its people speak the lines.
	om := studio.ModelFor(row.VideoModel)
	isOmni := om.Wire == studio.WireOmni
	if _, talkingModel := studio.LipsyncFor(row.VideoModel); talkingModel {
		isOmni = false
	}
	if isOmni {
		refs, err := rn.omniReferences(ctx, row, om.ReferenceImages)
		if err != nil {
			return err
		}
		req.References = refs
		// The experiment: the shot asks for Omni's mode to be forced to "reference_to_video".
		if row.ShotID.Valid {
			if shot, err := rn.q.GetShot(ctx, row.ShotID); err == nil {
				switch {
				case shot.ClipRefs == "task" && len(refs) > 0:
					req.Task = "reference_to_video"
				case shot.ClipRefs == "refonly":
					// No first frame at all: the subjects come from the references, the opening scene from words.
					req.Task, req.NoFirstFrame, req.Opening = "reference_to_video", true, rn.openingText(ctx, shot)
				}
			}
		}
		line, voiceover := rn.shotLine(ctx, row)
		if len(req.Beats) == 0 {
			req.Say, req.Voiceover = line, voiceover
		} else if voiceover {
			// An explainer told as beats: the narration is read over the whole shot by an unseen narrator.
			req.Say, req.Voiceover = line, true
		}
	}

	// A talking clip also carries the shot's voice-over, read now (the row was queued with
	// the shot's audio in place; if it is gone, say so rather than ask the model without it).
	var res generate.Result
	var genErr error
	if _, talking := studio.LipsyncFor(row.VideoModel); talking {
		audio, err := rn.q.GetShotAudioForClip(ctx, row.ShotID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			genErr = errors.New("the shot's voice-over is gone; make the voice again, then generate")
		case err != nil:
			return err
		default:
			// The generator uploads these bytes to fal (a lip-sync model refuses a data URI).
			req.AudioData, req.AudioContentType = leadIn(audio.Data, audio.ContentType)
			res, genErr = gen.Generate(ctx, req)
		}
	} else {
		res, genErr = gen.Generate(ctx, req)
	}
	// Keep fal's request id even when the clip failed after it was submitted:
	// the bill can still exist, and the id is how to find it.
	if !isOmni {
		finish.FalRequestID = res.RequestID // Google's request id is no key for fal's billing lookup
	}
	if genErr != nil {
		finish.Status = "failed"
		finish.Error = genErr.Error()
	} else {
		finish.Status = "succeeded"
		finish.Output = res.Output
		finish.OutputKind = res.Kind
		finish.Provider = res.Provider
		if isOmni {
			// Keep the app's "video provider" bucket: the daily limit and the dashboard count provider = fal.
			finish.Provider = row.Provider
		}
		finish.Model = res.Model
	}
	var after func(context.Context)
	if genErr == nil && len(res.Data) > 0 {
		after = rn.finishInline(ctx, id, res, &finish)
	}
	if err := rn.q.FinishGeneration(ctx, finish); err != nil {
		return err
	}
	if after != nil {
		after(ctx)
	}
	if genErr == nil && finish.OutputKind == "video" {
		rn.storeClip(ctx, id, finish.Output)
	}
	return nil
}

// leadIn puts the talking-clip lead-in (studio.LipsyncLeadInMs of silence) before the voice-over, so
// the lip-sync model has a calm start instead of articulating from the first frame. A file it cannot
// pad (not the MP3 the voice-overs are) is sent as it is: the clip is then simply made without the
// lead-in, and the log says so.
func leadIn(data []byte, contentType string) ([]byte, string) {
	padded, err := audiopad.PrependSilenceMP3(data, studio.LipsyncLeadInMs)
	if err != nil {
		log.Printf("talking clip: no lead-in (%s): %v", contentType, err)
		return data, contentType
	}
	return padded, contentType
}
