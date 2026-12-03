// Package generate defines the Generator seam for the "Generate" action.
//
// One interface, swappable implementations — nothing outside this package
// should reference a concrete provider. TextGenerator is the base/fallback
// (prompt text only, no external cost); provider-backed generators
// (e.g. fal.ai video) implement the same interface.
package generate

import (
	"context"
	"slices"
)

// Result is what a generator returns on success.
type Result struct {
	// Output is the generated text, or — when Kind is "video" — a URL.
	Output string
	// Kind is "text" or "video".
	Kind     string
	Provider string
	Model    string
	// RequestID is the provider's id for the job (fal's request_id), the key
	// for looking up what it really cost. Generators set it as soon as the job
	// is submitted, so it is also returned alongside an error that happens
	// later — fal may still bill a job that then timed out.
	RequestID string
	// Data, when set, is the finished clip as bytes (Gemini Omni sends it inline, with no link to fetch later);
	// Output is then empty and the runner keeps the bytes in the clip store.
	Data []byte
	// CostUSD is what the provider says the call cost, worked out from its usage (0 = not reported).
	CostUSD float64
}

// Request is what a generator is asked to make. It is a struct, not loose
// arguments, so a new input (a shot list, a voice) is a new field rather than a
// new signature on every implementation.
type Request struct {
	Prompt string
	// ImageURL, when set, is a public image the video starts from
	// (image-to-video). Generators that cannot use one ignore it.
	ImageURL string
	// EndImageURL, when set together with ImageURL, is a picture the clip should
	// end on (fal's end_image_url): the clip flows from the starting picture to
	// this one. Ignored without a starting picture.
	EndImageURL string
	// Seconds is the clip length for an image-to-video clip (fal takes 3 to
	// 15). 0 means the default, 5.
	Seconds int
	// AudioURL is the speech a talking (lip-sync) clip says, as a public link (not a data URI).
	// Only lip-sync models use it, and they require it; the clip is as long as the audio, so
	// Seconds is not sent to them.
	AudioURL string
	// AudioData and AudioContentType are the speech as bytes. A lip-sync model does not take
	// a data URI (fal refuses it), so the generator uploads these to fal and sends the link;
	// ignored when AudioURL is already set.
	AudioData        []byte
	AudioContentType string
	// Beats, when set, are the clip told as ordered beats the model cuts between (Kling 4.0
	// multi_prompt); Seconds is then their sum and Prompt is not sent.
	Beats []Beat
	// References are pictures that go along with the first frame (the characters and the product in the
	// clip), for models that take them (Gemini Omni). Each says what it shows, in the prompt.
	References []Reference
	// Say is the line the person speaks in a clip that is not told as beats (a beat carries its own).
	Say string
	// Voiceover: Say is read by an unseen narrator (an explainer), not by a person in the picture.
	Voiceover bool
	// Task, when set, forces Gemini Omni's mode (generation_config.video_config.task), e.g. "reference_to_video"
	// (an experiment: without it the model guesses each picture's role from the prompt).
	Task string
	// NoFirstFrame (an experiment, with Task): the pictures sent are only the References, no first frame; Opening says what
	// the clip starts on, in words.
	NoFirstFrame bool
	Opening      string
	// Sound is the sound of the place the shot happens in (one English sentence, the same for every shot of that
	// place, so the shots sound alike); "" = the default. Music lets the clip have music (a one-clip video);
	// otherwise the clip is asked for none, and music is added in the editor. Gemini Omni only (it always makes sound).
	Sound string
	Music bool
}

// Reference is one reference picture: its bytes and a short English label saying who or what it shows
// ("the lead character", "the product").
type Reference struct {
	Data  []byte
	Mime  string
	Label string
}

// Beat is one prompt of a multi-prompt clip and how many seconds it gets.
type Beat struct {
	Prompt  string `json:"prompt"`
	Seconds int    `json:"seconds"`
	// Say is the line spoken during this beat (Gemini Omni), "" for none.
	Say string `json:"say,omitempty"`
}

// Generator turns a request into a generation.
type Generator interface {
	// Name identifies the provider, recorded on every generation (including
	// failures).
	Name() string
	Generate(ctx context.Context, req Request) (Result, error)
}

// Providers lists the provider keys a Profile may select: "text" (prompt text only), "fal" (fal.ai video and
// pictures) and "google" (Gemini Omni video; the pictures it needs still come from fal).
func Providers() []string { return []string{"text", "fal", "google"} }

// MakesVideo reports whether a profile with this provider can make videos (and the pictures for them).
func MakesVideo(provider string) bool { return provider == "fal" || provider == "google" }

// ValidProvider reports whether s is a known provider key.
func ValidProvider(s string) bool { return slices.Contains(Providers(), s) }
