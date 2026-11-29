package generate

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FalVideoSpec says which fal models a video generator calls and how their
// inputs are shaped. It is plain data so this package does not depend on the
// studio package that owns the model registry; the worker fills it from there.
type FalVideoSpec struct {
	// Wire is "kling", "veo", "kling4" or "seedance" (video models), or "omnihuman" or
	// "fabric" (lip-sync models, which make a person talk from a picture and an audio file):
	// the family whose input shape to use.
	Wire string
	// Endpoint is for the lip-sync wires: the one fal model id to call. Resolution is the one
	// to ask for on the wires that have the field (the lip-sync ones, kling4, seedance).
	Endpoint   string
	Resolution string
	// AspectRatio is the frame shape to ask for ("9:16") on the wires that take one
	// (seedance); "" leaves it to the model (it follows the picture).
	AspectRatio string
	// TextModel makes a clip from a prompt alone ("" = a picture is required);
	// ImageModel starts from a picture; FirstLastModel is a separate endpoint for
	// a clip that also has an end picture ("" = the model takes it as a field on
	// ImageModel, as Kling does, or not at all when EndPicture is false).
	TextModel      string
	ImageModel     string
	FirstLastModel string
	EndPicture     bool
	// DefaultSeconds is the length used when a request does not say.
	DefaultSeconds int
	// Audio asks fal for sound. Off by default: Thai narration is added
	// separately and the models' sound costs more.
	Audio bool
}

// FalVideoGenerator runs a prompt through fal.ai's queue API and returns the
// URL of the generated video. The queue plumbing is shared with the picture
// generator in falClient.
type FalVideoGenerator struct {
	fal  *falClient
	spec FalVideoSpec
}

func NewFalVideoGenerator(apiKey string, spec FalVideoSpec) *FalVideoGenerator {
	if spec.DefaultSeconds == 0 {
		spec.DefaultSeconds = defaultClipSeconds
	}
	return &FalVideoGenerator{fal: newFalClient(apiKey), spec: spec}
}

func (g *FalVideoGenerator) Name() string { return "fal" }

const (
	// falVideoMaxWait is how long to wait for a clip. The first real Kling clip
	// took about 8 minutes.
	// (Kling 4.0 clips run up to 30 s and Seedance took 161 s for 5 s, so the wait is long.)
	falVideoMaxWait = 25 * time.Minute

	// defaultClipSeconds is the length of an image-to-video clip when the
	// request does not say. fal takes 3 to 15, as a string.
	defaultClipSeconds = 5
)

type falVideoResult struct {
	Video struct {
		URL string `json:"url"`
	} `json:"video"`
}

func (g *FalVideoGenerator) Generate(ctx context.Context, req Request) (Result, error) {
	if g.fal.apiKey == "" {
		return Result{}, errNoFalKey
	}

	// A talking clip's audio goes up to fal's CDN first: its model wants a link, not a data URI.
	if g.isLipsync() && req.AudioURL == "" && len(req.AudioData) > 0 {
		url, err := g.fal.upload(ctx, "voice"+audioExt(req.AudioContentType), req.AudioContentType, req.AudioData)
		if err != nil {
			return Result{}, fmt.Errorf("could not upload the voice-over to fal: %w", err)
		}
		req.AudioURL = url
	}
	// ...and so do the pictures when they came as data URIs, on the models whose input is checked as
	// a link: Fabric refuses an image_url longer than 2083 characters (422 url_too_long) and a picture
	// as a data URI is far longer; Kling 4.0 and Seedance were tried (2026-11-29) only with links, so
	// they get links too. OmniHuman took a data URI, but gets a link for the same footing.
	if g.wantsLinks() {
		var err error
		if req.ImageURL, err = g.linkFor(ctx, req.ImageURL, "start"); err != nil {
			return Result{}, fmt.Errorf("could not upload the starting picture to fal: %w", err)
		}
		if req.EndImageURL, err = g.linkFor(ctx, req.EndImageURL, "end"); err != nil {
			return Result{}, fmt.Errorf("could not upload the end picture to fal: %w", err)
		}
	}

	model, input, err := g.plan(req)
	if err != nil {
		return Result{}, err
	}
	sub, err := g.fal.submit(ctx, model, input)
	if err != nil {
		return Result{}, err
	}

	if err := g.fal.waitForCompletion(ctx, sub.StatusURL, falVideoMaxWait); err != nil {
		return Result{RequestID: sub.RequestID}, err
	}

	var res falVideoResult
	if err := g.fal.result(ctx, sub.ResponseURL, &res); err != nil {
		return Result{RequestID: sub.RequestID}, err
	}
	if res.Video.URL == "" {
		return Result{RequestID: sub.RequestID}, errors.New("fal result: no video url in reply")
	}
	return Result{Output: res.Video.URL, Kind: "video", Provider: "fal", Model: model, RequestID: sub.RequestID}, nil
}

// wantsLinks: the model's picture inputs must be links, not data URIs (see Generate).
func (g *FalVideoGenerator) wantsLinks() bool {
	return g.isLipsync() || g.spec.Wire == "kling4" || g.spec.Wire == "seedance"
}

// linkFor returns raw as it is when it is empty or already a link, and uploads it to fal's CDN
// when it is a data URI (a stored picture), returning the public link.
func (g *FalVideoGenerator) linkFor(ctx context.Context, raw, name string) (string, error) {
	if !strings.HasPrefix(raw, "data:") {
		return raw, nil
	}
	contentType, data, ok := decodeDataURI(raw)
	if !ok {
		return "", errors.New("the picture could not be read; choose it again")
	}
	return g.fal.upload(ctx, name+imageExt(contentType), contentType, data)
}

func (g *FalVideoGenerator) isLipsync() bool {
	return g.spec.Wire == "omnihuman" || g.spec.Wire == "fabric"
}

// audioExt is the file extension for the audio types the voice-overs come in.
func audioExt(contentType string) string {
	switch contentType {
	case "audio/mpeg", "audio/mp3":
		return ".mp3"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	}
	return ""
}

// plan picks the model and builds its JSON input, in the shape the model's
// family wants. It returns an error when the model has no endpoint for what was
// asked (a text-only clip, or an end picture, on a model that cannot).
func (g *FalVideoGenerator) plan(req Request) (model string, input map[string]any, err error) {
	switch g.spec.Wire {
	case "veo":
		return g.planVeo(req)
	case "kling4":
		return g.planKling4(req)
	case "seedance":
		return g.planSeedance(req)
	case "omnihuman", "fabric":
		return g.planLipsync(req)
	}
	return g.planKling(req)
}

// planLipsync: a talking clip. Both models take image_url + audio_url (a link or a data
// URI) and resolution; the length is the audio's, so no duration is sent. OmniHuman also
// takes an optional text prompt that guides the video, sent when there is one; Fabric has
// no prompt field. Read from fal's API pages, 2026-11-29. audio_url must be a LINK: fal
// refused a base64 data URI there (422 file_download_error), so Generate uploads the audio to
// fal's CDN first (falClient.upload). The picture is uploaded too: OmniHuman took it as a data
// URI but Fabric refused it (422 url_too_long, image_url at most 2083 characters).
func (g *FalVideoGenerator) planLipsync(req Request) (string, map[string]any, error) {
	if req.ImageURL == "" {
		return "", nil, errors.New("a talking clip needs a picture of the person; give the shot a starting picture")
	}
	if req.AudioURL == "" {
		return "", nil, errors.New("a talking clip needs the shot's voice-over; make the voice first")
	}
	input := map[string]any{
		"image_url":  req.ImageURL,
		"audio_url":  req.AudioURL,
		"resolution": g.spec.Resolution,
	}
	if g.spec.Wire == "omnihuman" && req.Prompt != "" {
		input["prompt"] = req.Prompt
	}
	return g.spec.Endpoint, input, nil
}

// planKling: with an image it uses the image-to-video model, whose image field
// is start_image_url (not image_url) and whose length is a string of seconds
// ("5"). The end picture is a field on the same model (end_image_url).
func (g *FalVideoGenerator) planKling(req Request) (string, map[string]any, error) {
	if req.ImageURL == "" {
		return g.spec.TextModel, map[string]any{"prompt": req.Prompt}, nil
	}
	seconds := req.Seconds
	if seconds == 0 {
		seconds = g.spec.DefaultSeconds
	}
	input := map[string]any{
		"prompt":          req.Prompt,
		"start_image_url": req.ImageURL,
		"duration":        strconv.Itoa(seconds), // a string on fal, not a number
		"generate_audio":  g.spec.Audio,
	}
	if req.EndImageURL != "" {
		input["end_image_url"] = req.EndImageURL
	}
	return g.spec.ImageModel, input, nil
}

// planKling4: Kling 4.0 (kling/v4/image-to-video), read from fal's page and tried 2026-11-29. The
// picture is start_image_url as for v3, but the length is an INTEGER, there is a resolution, and there
// is NO audio field (the clip comes with a track that cannot be switched off). It is image-to-video
// only here. The end picture is end_image_url.
func (g *FalVideoGenerator) planKling4(req Request) (string, map[string]any, error) {
	if req.ImageURL == "" {
		return "", nil, errors.New("this video model needs a starting picture; give the clip one")
	}
	seconds := req.Seconds
	if seconds == 0 {
		seconds = g.spec.DefaultSeconds
	}
	input := map[string]any{
		"prompt":          req.Prompt,
		"start_image_url": req.ImageURL,
		"duration":        seconds, // an integer on this endpoint, not the string v3 takes
	}
	if len(req.Beats) > 0 {
		// One start picture, a prompt and a length per beat; the clip cuts between them (tried
		// 2026-11-29: 4 s + 4 s gave a hard cut to a view that was not in the picture). The total is
		// the sum of the beats, and there is no top-level prompt. No end picture with beats.
		items := make([]map[string]any, len(req.Beats))
		total := 0
		for i, b := range req.Beats {
			items[i] = map[string]any{"prompt": b.Prompt, "duration": b.Seconds}
			total += b.Seconds
		}
		delete(input, "prompt")
		input["multi_prompt"] = items
		input["duration"] = total
	}
	if g.spec.Resolution != "" {
		input["resolution"] = g.spec.Resolution
	}
	if req.EndImageURL != "" {
		input["end_image_url"] = req.EndImageURL
	}
	return g.spec.ImageModel, input, nil
}

// planSeedance: Seedance 2.0 and Fast (same schema), read from fal's page and tried 2026-11-29. The
// picture is image_url; the length is a string "4".."15" (never "auto": the price needs a known
// length); generate_audio defaults to ON on fal, so it is always sent, false unless sound was asked
// for (the price is the same either way); aspect_ratio is sent when the recipe has one, which makes
// the frame exactly that shape; the end picture is end_image_url.
func (g *FalVideoGenerator) planSeedance(req Request) (string, map[string]any, error) {
	if req.ImageURL == "" {
		return "", nil, errors.New("this video model needs a starting picture; give the clip one")
	}
	seconds := req.Seconds
	if seconds == 0 {
		seconds = g.spec.DefaultSeconds
	}
	input := map[string]any{
		"prompt":         req.Prompt,
		"image_url":      req.ImageURL,
		"duration":       strconv.Itoa(seconds),
		"generate_audio": g.spec.Audio,
	}
	if g.spec.Resolution != "" {
		input["resolution"] = g.spec.Resolution
	}
	if g.spec.AspectRatio != "" {
		input["aspect_ratio"] = g.spec.AspectRatio
	}
	if req.EndImageURL != "" {
		input["end_image_url"] = req.EndImageURL
	}
	return g.spec.ImageModel, input, nil
}

// planVeo: Veo's inputs differ from Kling's. The picture is image_url; the
// length is "4s", "6s" or "8s"; the shape of the clip is set with aspect_ratio
// (we make 9:16 clips) and resolution (720p, the cheapest). An end picture is
// not a field: it needs the first-last-frame endpoint, which takes both pictures
// as first_frame_url and last_frame_url. Read from fal's model pages, 2026-11-27.
func (g *FalVideoGenerator) planVeo(req Request) (string, map[string]any, error) {
	seconds := req.Seconds
	if seconds == 0 {
		seconds = g.spec.DefaultSeconds
	}
	common := map[string]any{
		"prompt":         req.Prompt,
		"aspect_ratio":   g.veoAspect(),
		"duration":       fmt.Sprintf("%ds", seconds),
		"resolution":     "720p",
		"generate_audio": g.spec.Audio,
	}
	if req.ImageURL == "" {
		if g.spec.TextModel == "" {
			return "", nil, errors.New("this video model needs a starting picture; give the clip one")
		}
		return g.spec.TextModel, common, nil
	}
	if req.EndImageURL != "" {
		if g.spec.FirstLastModel == "" {
			return "", nil, errors.New("this video model cannot take an end picture")
		}
		common["first_frame_url"] = req.ImageURL
		common["last_frame_url"] = req.EndImageURL
		return g.spec.FirstLastModel, common, nil
	}
	common["image_url"] = req.ImageURL
	return g.spec.ImageModel, common, nil
}

// veoAspect is the frame shape to ask Veo for: the recipe's (the video's), 9:16 when none is given.
func (g *FalVideoGenerator) veoAspect() string {
	if g.spec.AspectRatio != "" {
		return g.spec.AspectRatio
	}
	return "9:16"
}
