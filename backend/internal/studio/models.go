package studio

import (
	"errors"
	"math"
	"strconv"
)

// ModelKey names a video model, as stored on a Profile (profiles.video_model).
// Like a style, only the name is stored; what the model means lives below.
type ModelKey string

const (
	// ModelKlingV3 is Kling v3 Standard, the first model used.
	ModelKlingV3 ModelKey = "kling-v3"
	// ModelVeo31 is Google's Veo 3.1 on fal.
	ModelVeo31 ModelKey = "veo-3.1"
	// ModelVeo31Fast is the cheaper, faster Veo 3.1.
	ModelVeo31Fast ModelKey = "veo-3.1-fast"
	// ModelKling4 is Kling 4.0 at 720p (fal: kling/v4/image-to-video).
	ModelKling4 ModelKey = "kling-4"
	// ModelSeedance2 is ByteDance's Seedance 2.0 at 720p.
	ModelSeedance2 ModelKey = "seedance-2"
	// ModelSeedance2Fast is the cheaper, faster Seedance 2.0 at 720p.
	ModelSeedance2Fast ModelKey = "seedance-2-fast"
	// ModelGeminiOmni is Google's Gemini Omni 1.2 Flash at 720p, called on Google's own API (not fal).
	ModelGeminiOmni ModelKey = "gemini-omni-1.2"

	// DefaultModel is what a profile gets when none is given.
	DefaultModel = ModelKlingV3
)

// Wire says how fal's inputs are shaped for a model family. The shapes differ
// (field names, how the length is written, how an end picture is given), so the
// request builder in internal/generate switches on it.
type Wire string

const (
	WireKling Wire = "kling"
	WireVeo   Wire = "veo"
	// WireKling4 is Kling 4.0: the length is an INTEGER (Kling v3 takes a string), there is a
	// resolution, and there is no audio field at all.
	WireKling4 Wire = "kling4"
	// WireSeedance is Seedance 2.0 (and Fast): image_url, the length as a string "4".."15", a
	// resolution, an aspect_ratio and generate_audio (default ON on fal).
	WireSeedance Wire = "seedance"
	// WireOmni is Gemini Omni on Google's Interactions API: reference pictures, beats written as timecodes,
	// spoken lines inside the prompt, the clip comes back as inline bytes.
	WireOmni Wire = "omni"
)

// VideoModel is everything the app needs to know about one video model.
type VideoModel struct {
	Key   ModelKey
	Label string
	Wire  Wire

	// TextModel makes a clip from a prompt alone ("" = not supported: the clip
	// must start from a picture). ImageModel starts from a picture. Both are fal
	// model ids.
	TextModel  string
	ImageModel string
	// FirstLastModel is the endpoint for a clip that also has an END picture,
	// for models that take it as a separate endpoint (Veo). "" with EndPicture
	// true means the end picture is a field on ImageModel (Kling's
	// end_image_url).
	FirstLastModel string
	// EndPicture reports whether a clip can be given an end picture at all.
	EndPicture bool

	// Seconds lists the clip lengths the model accepts, and DefaultSeconds is
	// what a shot gets when no length is chosen.
	Seconds        []int
	DefaultSeconds int

	// USDPerSecond is the price of a silent clip, per second; USDPerSecondAudio
	// with sound. 0 means not known (the screen then says so rather than guess).
	USDPerSecond      float64
	USDPerSecondAudio float64
	// ConfirmedSilent: a real bill matched USDPerSecond. Kling's did (a 5 s clip
	// cost $0.42). Veo's are fal's listed prices, not yet seen on a bill.
	ConfirmedSilent bool
	// ConfirmedAudio: the same for the price with sound. Veo 3.1's was: a 6 s clip
	// with sound was billed $2.40 (2026-11-27).
	ConfirmedAudio bool

	// Resolution is the one this app asks for ("" = the model has no such field). Fixed per model
	// entry: the price depends on it, so another resolution would be another entry.
	Resolution string
	// SoundFixedOn: the model always makes sound and cannot be told not to (Kling 4.0 has no audio
	// field). The price is the same either way; the screen says so and the owner mutes it later.
	SoundFixedOn bool
	// AspectRatios lists the frame shapes the model can be TOLD to make (an aspect_ratio field),
	// best first. nil: it follows the starting picture's shape (Kling, Fabric, OmniHuman).
	AspectRatios []string
	// NoLiveCompare: fal's live price (GET /models/pricing) is one number per endpoint, the top of
	// its range (for Kling 4.0 the 4K price; Seedance is billed per token), so comparing it with
	// the table would raise a false "price changed" warning. Left out for these models.
	NoLiveCompare bool
	// MultiPrompt: one clip can hold several BEATS, each with its own prompt and length, and the model
	// cuts between them (Kling 4.0 multi_prompt, tried 2026-11-29: a hard cut to a view that is not in the
	// start picture). The others are one prompt per clip.
	MultiPrompt bool
	// MaxBeats and MinBeatSeconds are how many beats one clip may hold and how short a beat may be; 0 = the
	// cautious defaults (DefaultMaxBeats, DefaultMinBeatSeconds) of Kling 4.0, whose limits fal does not state.
	// Gemini Omni cuts on timecodes, so it is allowed more and shorter parts (a guess: tried only with 2 to 4).
	MaxBeats       int
	MinBeatSeconds int
	// Provider is who makes the model: ProviderFal (the default when empty) or ProviderGoogle (Gemini Omni: its own
	// key, no fal price check, no fal request id). A profile's generator decides which models it may use.
	Provider string
	// ReferenceImages is how many pictures a clip may be given BESIDES its first frame (the characters and the
	// product in it). 0 = the model takes none.
	ReferenceImages int
	// SpokenLines: a beat (or the shot) may carry a line the person says; the model speaks it in the clip.
	SpokenLines bool
}

// The beat limits of a model that does not set its own, and the widest any model may set (what a stored
// shot is checked against before its video's model is known).
const (
	DefaultMaxBeats       = 4
	DefaultMinBeatSeconds = 3
	CeilingMaxBeats       = 8
	CeilingMinBeatSeconds = 2
)

// BeatLimits is how many beats a clip of this model may hold and the shortest a beat may be; 0, 0 when the
// model cannot cut inside a clip.
func (m VideoModel) BeatLimits() (maxBeats, minSeconds int) {
	if !m.MultiPrompt {
		return 0, 0
	}
	maxBeats, minSeconds = m.MaxBeats, m.MinBeatSeconds
	if maxBeats == 0 {
		maxBeats = DefaultMaxBeats
	}
	if minSeconds == 0 {
		minSeconds = DefaultMinBeatSeconds
	}
	return maxBeats, minSeconds
}

func seq(from, to int) []int {
	out := make([]int, 0, to-from+1)
	for n := from; n <= to; n++ {
		out = append(out, n)
	}
	return out
}

// models is the registry, in the order shown in the UI. To add a model, add a
// ModelKey and an entry here (plus how fal wants its inputs, in internal/
// generate, if it is a new Wire). Prices are fal's list prices read on
// 2026-11-26; they are checked against a bill before they are marked
// confirmed.
var models = []VideoModel{
	{
		Key:   ModelKlingV3,
		Label: "Kling v3 Standard",
		Wire:  WireKling,

		TextModel:  "fal-ai/kling-video/v3/standard/text-to-video",
		ImageModel: "fal-ai/kling-video/v3/standard/image-to-video",
		EndPicture: true,

		Seconds:        seq(MinClipSeconds, KlingV3MaxSeconds),
		DefaultSeconds: DefaultClipSeconds,

		USDPerSecond: 0.084,
		// fal's pricing API (GET /v1/models/pricing) answered 0.14 on 2026-11-27,
		// the top price of the endpoint; an earlier read of the model page said
		// 0.126. The higher one is kept so an estimate is never low.
		USDPerSecondAudio: 0.14,
		ConfirmedSilent:   true,
	},
	{
		Key:   ModelVeo31,
		Label: "Veo 3.1",
		Wire:  WireVeo,

		AspectRatios: []string{"9:16", "16:9"},

		TextModel:      "fal-ai/veo3.1",
		ImageModel:     "fal-ai/veo3.1/image-to-video",
		FirstLastModel: "fal-ai/veo3.1/first-last-frame-to-video",
		EndPicture:     true,

		Seconds:        []int{4, 6, 8},
		DefaultSeconds: 4,

		USDPerSecond: 0.20,
		// 0.40 is what fal's pricing API lists and what a real 6 s clip with sound
		// was billed (2.4 / 6).
		USDPerSecondAudio: 0.40,
		ConfirmedAudio:    true,
	},
	{
		Key:   ModelVeo31Fast,
		Label: "Veo 3.1 Fast",
		Wire:  WireVeo,

		AspectRatios: []string{"9:16", "16:9"},

		// Only the image-to-video endpoint of Fast has been read. Its text and
		// first-last-frame endpoints have not, so they are not offered: a clip
		// must start from a picture, and there is no end picture.
		ImageModel: "fal-ai/veo3.1/fast/image-to-video",

		Seconds:        []int{4, 6, 8},
		DefaultSeconds: 4,

		USDPerSecond: 0.10,
		// From fal's pricing API (2026-11-27); not yet seen on a bill.
		USDPerSecondAudio: 0.15,
	},
	{
		// Kling 4.0 (fal: kling/v4/image-to-video), read from fal's page and tried 2026-11-29: 3 to 30 s,
		// a start picture, an end picture (and up to 8 middle pictures, not used), no aspect field (the
		// output follows the picture: 720x1260 from a 768x1344 one), no audio field: the clip comes WITH a
		// stereo track that cannot be switched off. Billed 5 s at 720p: $0.785 = 5 x $0.157.
		Key:   ModelKling4,
		Label: "Kling 4.0 (720p)",
		Wire:  WireKling4,

		ImageModel: "kling/v4/image-to-video",
		EndPicture: true,

		Seconds:        seq(MinClipSeconds, MaxClipSeconds),
		DefaultSeconds: DefaultClipSeconds,

		USDPerSecond: 0.157, USDPerSecondAudio: 0.157,
		ConfirmedSilent: true, ConfirmedAudio: true,

		Resolution:    "720p",
		SoundFixedOn:  true,
		NoLiveCompare: true,
		MultiPrompt:   true,
	},
	{
		// Seedance 2.0 (fal: bytedance/seedance-2.0/image-to-video): 4 to 15 s, a start and an end picture,
		// aspect_ratio (auto, 21:9, 16:9, 4:3, 1:1, 3:4, 9:16), generate_audio (default ON; the price is the
		// same on or off). fal lists $0.3034/s at 720p; the standard tier has not been run, so it is not
		// confirmed (the Fast tier was: see below).
		Key:   ModelSeedance2,
		Label: "Seedance 2.0 (720p)",
		Wire:  WireSeedance,

		ImageModel: "bytedance/seedance-2.0/image-to-video",
		EndPicture: true,

		Seconds:        seq(4, 15),
		DefaultSeconds: DefaultClipSeconds,

		USDPerSecond: 0.3034, USDPerSecondAudio: 0.3034,

		Resolution:    "720p",
		AspectRatios:  []string{"9:16", "16:9", "1:1", "3:4", "4:3", "21:9"},
		NoLiveCompare: true,
	},
	{
		// Seedance 2.0 Fast: the same schema on bytedance/seedance-2.0/fast/image-to-video. A 5 s silent 720p
		// clip was billed $1.2197 (token-billed), about $0.244/s; fal lists $0.2419/s, so the higher one is
		// kept (an estimate is never low). Output was exactly 720x1280 with aspect_ratio 9:16, silent with
		// generate_audio false.
		Key:   ModelSeedance2Fast,
		Label: "Seedance 2.0 Fast (720p)",
		Wire:  WireSeedance,

		ImageModel: "bytedance/seedance-2.0/fast/image-to-video",
		EndPicture: true,

		Seconds:        seq(4, 15),
		DefaultSeconds: DefaultClipSeconds,

		USDPerSecond: 0.244, USDPerSecondAudio: 0.244,
		ConfirmedSilent: true, ConfirmedAudio: true,

		Resolution:    "720p",
		AspectRatios:  []string{"9:16", "16:9", "1:1", "3:4", "4:3", "21:9"},
		NoLiveCompare: true,
	},
	{
		// Gemini Omni 1.2 Flash (Google Interactions API, tried 2026-12-01 by script and by the owner in AI Studio):
		// one start picture + up to 5 reference pictures, 9:16 or 16:9, 720p, cuts inside one clip written as
		// timecodes, spoken lines (Thai worked in the owner's PoC), sound that cannot be switched off. Billed by
		// output tokens: 5,792 per second at 720p x $12 per million = $0.0695/s (estimate from the usage, the
		// Google bill was not read), so 0.07 is kept. Lengths 3-15 s are the plan's guess (10 s and 8 s worked).
		Key:   ModelGeminiOmni,
		Label: "Gemini Omni 1.2 Flash (720p)",
		Wire:  WireOmni,

		ImageModel: "gemini-omni-1.2-flash",

		Seconds:        seq(MinClipSeconds, KlingV3MaxSeconds),
		DefaultSeconds: 10,

		USDPerSecond: 0.07, USDPerSecondAudio: 0.07,

		Resolution:      "720p",
		AspectRatios:    []string{"9:16", "16:9"},
		SoundFixedOn:    true,
		NoLiveCompare:   true,
		MultiPrompt:     true,
		MaxBeats:        8,
		MinBeatSeconds:  2,
		Provider:        ProviderGoogle,
		ReferenceImages: 5,
		SpokenLines:     true,
	},
}

// The generators that make video. A profile's provider names one; its models are those with the same Provider.
const (
	ProviderFal    = "fal"
	ProviderGoogle = "google"
)

// MadeBy is the provider that makes the model ("fal" when none is named).
func (m VideoModel) MadeBy() string {
	if m.Provider == "" {
		return ProviderFal
	}
	return m.Provider
}

// ModelsFor lists the video models a generator makes, in display order.
func ModelsFor(provider string) []VideoModel {
	var out []VideoModel
	for _, m := range models {
		if m.MadeBy() == provider {
			out = append(out, m)
		}
	}
	return out
}

// FirstModelFor is the model a profile of this generator starts with: the default for fal, else the first
// of the generator's list. ok is false for a generator that makes no video (text).
func FirstModelFor(provider string) (ModelKey, bool) {
	list := ModelsFor(provider)
	if len(list) == 0 {
		return "", false
	}
	if provider == ProviderFal {
		return DefaultModel, true
	}
	return list[0].Key, true
}

// ModelProviderProblem returns a sentence when the model is not made by the generator, "" when it fits. A
// generator that makes no video (text) accepts any key: the model is only stored there.
func ModelProviderProblem(key ModelKey, provider string) string {
	if len(ModelsFor(provider)) == 0 {
		return ""
	}
	m, ok := lookupModel(key)
	if !ok || m.MadeBy() == provider {
		return ""
	}
	return m.Label + " is made by " + m.MadeBy() + ", not by this profile's generator (" + provider + "). Choose a model of " + provider + ", or change the profile's generator."
}

// Models lists every video model in display order. The slice is a copy.
func Models() []VideoModel { return append([]VideoModel(nil), models...) }

// ValidModel reports whether s names a known video model.
func ValidModel(s string) bool {
	_, ok := lookupModel(ModelKey(s))
	return ok
}

// ModelFor returns the model for a key. An unknown key (which the API never
// stores) falls back to the default, so a clip can always be made.
func ModelFor(s string) VideoModel {
	if m, ok := lookupModel(ModelKey(s)); ok {
		return m
	}
	m, _ := lookupModel(DefaultModel)
	return m
}

func lookupModel(k ModelKey) (VideoModel, bool) {
	for _, m := range models {
		if m.Key == k {
			return m, true
		}
	}
	return VideoModel{}, false
}

// ValidSeconds reports whether n is a length this model accepts.
func (m VideoModel) ValidSeconds(n int) bool {
	for _, s := range m.Seconds {
		if s == n {
			return true
		}
	}
	return false
}

// SupportsText reports whether the model can make a clip from a prompt alone.
func (m VideoModel) SupportsText() bool { return m.TextModel != "" }

// ClipUSD is the price of one image-to-video clip of the given length, with or
// without sound, rounded to the fraction of a cent fal bills in. 0 means the
// price is not known. That the price scales linearly with the length is an
// assumption, only checked at 5 s on Kling so far.
func (m VideoModel) ClipUSD(seconds int, audio bool) float64 {
	per := m.USDPerSecond
	if audio {
		per = m.USDPerSecondAudio
	}
	return math.Round(per*float64(seconds)*10000) / 10000
}

// SecondsList renders the allowed lengths for a message: "4, 6 or 8".
func (m VideoModel) SecondsList() string {
	switch len(m.Seconds) {
	case 0:
		return ""
	case 1:
		return strconv.Itoa(m.Seconds[0])
	}
	s := ""
	for i, n := range m.Seconds[:len(m.Seconds)-1] {
		if i > 0 {
			s += ", "
		}
		s += strconv.Itoa(n)
	}
	return s + " or " + strconv.Itoa(m.Seconds[len(m.Seconds)-1])
}

// ErrUnknownModel is returned by ResolveModel for a model key that is not in the registry.
var ErrUnknownModel = errors.New("unknown video model")

// ResolveModel picks the video model and the sound setting for a new video: what the
// request asked for, else the profile's own setting (a profile's model is only the
// default offered when a video is made). An unknown model key is an error, so a typo
// is not quietly replaced by another model; `audio` nil means "the profile's".
func ResolveModel(requested string, audio *bool, profileModel string, profileAudio bool) (ModelKey, bool, error) {
	key := requested
	if key == "" {
		key = profileModel
	}
	m, ok := lookupModel(ModelKey(key))
	if !ok {
		if requested != "" {
			return "", false, ErrUnknownModel
		}
		// The profile's stored key is unknown (the API never stores one): the default.
		m, _ = lookupModel(DefaultModel)
	}
	if audio == nil {
		return m.Key, profileAudio, nil
	}
	return m.Key, *audio, nil
}
