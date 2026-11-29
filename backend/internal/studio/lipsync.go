package studio

import "math"

// A talking shot is made by a LIP-SYNC model, not a video model: it takes ONE picture of a
// person and the shot's voice-over (the Thai narration spoken by the TTS) and returns a
// video of that person saying it, mouth moving with the audio. The clip is as long as the
// audio, so its length and price follow the voice-over, not a length chosen on the shot.
//
// These are kept apart from the video models (models.go) on purpose: a lip-sync model must
// not be offered as the model of a whole video (ValidModel does not know them), it is chosen
// per SHOT, and its inputs are different (audio in, no end picture, length from the audio).
// A generation made by one stores its key in generations.video_model, like a video model's.

// LipsyncKey names a lip-sync model, as stored on a shot (video_shots.lipsync_model).
type LipsyncKey string

const (
	// LipsyncOmniHuman is ByteDance's OmniHuman 1.5 on fal: image + audio, optional text
	// prompt, 720p or 1080p.
	LipsyncOmniHuman LipsyncKey = "omnihuman-1.5"
	// LipsyncFabric is VEED's Fabric 1.0 on fal: image + audio + resolution, no prompt.
	LipsyncFabric LipsyncKey = "fabric-1.0"
)

// LipsyncMaxSeconds is the longest voice-over a talking shot takes: a generation row holds
// 3 to 30 seconds now, but the lip-sync models and a talking shot's narration budget stay at 15 (the voice-over plus its lead-in).
const LipsyncMaxSeconds = 15

// LipsyncModel is everything the app needs to know about one lip-sync model.
type LipsyncModel struct {
	Key   LipsyncKey
	Label string
	// Wire says how fal's input is shaped: "omnihuman" or "fabric" (internal/generate).
	Wire string
	// Endpoint is the fal model id (queue path). Fabric's has no "fal-ai/" prefix.
	Endpoint string
	// Resolution is the one this app asks for (both are 720p so the two can be compared).
	Resolution string
	// TakesPrompt: the model accepts a text prompt that guides the video (OmniHuman's
	// optional `prompt`). fal's page does not say what the prompt controls (gestures,
	// expression, camera), so what it does is unverified.
	TakesPrompt bool
	// USDPerSecond is the price per second of AUDIO, as fal lists it (not yet seen on a bill;
	// fal's page for OmniHuman gives one number with no split by resolution).
	USDPerSecond float64
}

// The order is the display order and the FIRST is what a shot switched to "talking" starts with:
// Fabric, whose mouth the owner judged the most natural (better than OmniHuman 1.5 and than
// video-to-video lip-sync), then OmniHuman (the one with a text prompt).
var lipsyncModels = []LipsyncModel{
	{
		Key: LipsyncFabric, Label: "VEED Fabric 1.0 (talking person)", Wire: "fabric",
		Endpoint: "veed/fabric-1.0", Resolution: "720p",
		// Billed 2026-11-29: $0.08 per half second at 720p (11 units for a 5.72 s voice, 12 for 6.12 s), i.e. about
		// $0.154-0.157 per second; fal's page says $0.15. 0.16 keeps the estimate from being low.
		USDPerSecond: 0.16,
	},
	{
		Key: LipsyncOmniHuman, Label: "OmniHuman 1.5 (talking person)", Wire: "omnihuman",
		Endpoint: "fal-ai/bytedance/omnihuman/v1.5", Resolution: "720p",
		TakesPrompt: true, USDPerSecond: 0.16,
	},
}

// LipsyncModels lists the lip-sync models in display order. The slice is a copy.
func LipsyncModels() []LipsyncModel { return append([]LipsyncModel(nil), lipsyncModels...) }

// LipsyncFor finds a lip-sync model by key.
func LipsyncFor(key string) (LipsyncModel, bool) {
	for _, m := range lipsyncModels {
		if string(m.Key) == key {
			return m, true
		}
	}
	return LipsyncModel{}, false
}

// ValidLipsync reports whether key names a lip-sync model.
func ValidLipsync(key string) bool {
	_, ok := LipsyncFor(key)
	return ok
}

// LipsyncSeconds is the length a talking shot is made (and billed) at: the voice-over's
// length rounded UP to a whole second, never under the 3 seconds a generation row holds.
// ok is false when the audio is longer than LipsyncMaxSeconds.
func LipsyncSeconds(durationMs int) (seconds int, ok bool) {
	s := int(math.Ceil(float64(durationMs) / 1000))
	if s < MinClipSeconds {
		s = MinClipSeconds
	}
	return s, s <= LipsyncMaxSeconds
}

// ClipUSDFor is the price of a clip made with the model named by key (a video model or a
// lip-sync model), for `seconds` and the sound setting. 0 means not known.
func ClipUSDFor(key string, seconds int, audio bool) float64 {
	if m, ok := LipsyncFor(key); ok {
		return math.Round(m.USDPerSecond*float64(seconds)*10000) / 10000
	}
	return ModelFor(key).ClipUSD(seconds, audio)
}

// ClipLabel is the name to show for the model of a clip, whichever kind it is.
func ClipLabel(key string) string {
	if m, ok := LipsyncFor(key); ok {
		return m.Label
	}
	return ModelFor(key).Label
}

// LipsyncLeadInMs is the silence put in front of a talking shot's voice-over before it goes to the
// lip-sync model. Without it the clip starts articulating at once (ElevenLabs' audio has its first
// word at about 25 ms) and the first frame already shows a rounded mouth that is not in the
// starting picture; with it the face settles first, and the cut from the shot before is calm.
// The clip is longer by about this much (whole 26 ms frames: audiopad.SilenceMs), and so is its price.
const LipsyncLeadInMs = 400

// LipsyncClipMs is the length of audio a talking clip is made from: the voice-over plus the lead-in.
func LipsyncClipMs(voiceMs int) int { return voiceMs + LipsyncLeadInMs }
