package scriptwriter

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// maxPromptRunes keeps a drafted prompt inside what a shot accepts (2000), with
// room for the scene line that is put in front of every picture prompt.
const maxPromptRunes = 1900

// maxNarrationRunes mirrors what a shot's narration accepts (studio.MaxVoiceSampleChars).
const maxNarrationRunes = studio.MaxVoiceSampleChars

// Brief is what the owner asks for.
type Brief struct {
	Topic   string
	Shots   int
	Seconds int // the length of each shot

	// Source is material the owner pasted (an article, notes, a script) that the
	// video must be based on: it is the only place facts, numbers and claims may
	// come from. Empty = the model writes from the topic alone.
	Source string

	// What the profile says about itself, so the shots fit its channel.
	ProfileName string
	Niche       string
	Description string
	// StoryTone and StoryPacing are how the channel tells a story (the profile's, in the owner's words and
	// any language): the voice of the writing and the rhythm of the shots. See storyStyleRules.
	StoryTone   string
	StoryPacing string
	// PictureText: the channel's pictures may hold short text (a label, a number, a title; Thai allowed) that the
	// picture prompt quotes exactly. See pictureTextRules. False = the studio's rule: no text in any picture.
	PictureText bool
	// NameCast: give a call name to every cast member that has none and use it (callNameRules; Draft only, so
	// the video's copies of the members get them).
	NameCast bool

	// Mode is the kind of video (empty = general). VideoStyle is the profile's style
	// name ("3d", "realistic"). Cast is the profile's recurring subjects and Product
	// the catalog product a product video is about; see modes.go.
	Mode       Mode
	VideoStyle string
	// MultiPrompt: the video model can cut between beats inside one clip (Kling 4.0), so the writer may
	// tell a shot as beats (see multiPromptRules). False for every other model.
	MultiPrompt bool
	// MaxBeats / MinBeatSeconds: the model's own limits for a shot told as beats (0 = the defaults).
	MaxBeats       int
	MinBeatSeconds int
	// Speaks: the model makes a person say Thai lines inside the clip (studio.VideoModel.SpokenLines).
	Speaks bool
	// Refs: the video model is given the reference pictures of the characters in a shot (Gemini Omni), so the
	// writer also says WHICH cast members are in each shot (Shot.Cast) and a character with pictures may enter
	// the clip later (the starting picture need not show them).
	Refs bool
	// Sound: the video model makes its own sound for each clip (Gemini Omni), so the writer also says what the
	// place sounds like (Draft.SceneSound), one sentence put at the end of every clip prompt so the shots sound alike.
	Sound bool
	// ShotCast: the writer says, for every shot, which of the cast are IN it (whatever the model): the
	// pictures of that shot are then made with exactly those members. With Refs the reference pictures
	// are also what the clip model is given.
	ShotCast bool
	// Camera is how the camera should behave: studio.CameraGentle (a slow small push-in on most shots) or
	// studio.CameraStatic (every shot static; also what an empty value means, the writer's original rule).
	Camera  string
	Cast    []CastNote
	Product *ProductNote

	// SecondsOptions are the clip lengths the profile's video model takes. In
	// explainer mode each shot's length is worked out from its narration and
	// rounded up to one of these; Seconds is then the LONGEST a shot may be.
	SecondsOptions []int
	// MaxSeconds is the longest clip the video model makes (a review is one clip of up to this long).
	MaxSeconds int
	// BeatShots: EVERY shot is told as timed beats (the model cuts between them inside one clip), so a video needs
	// fewer shots and fewer starting pictures. Needs MultiPrompt; in the explainer format the beats show what the
	// narration says and are fitted to the length the narration sets.
	BeatShots bool
}

// parseOptions are the parts of a Brief that decide how a reply is read.
type parseOptions struct {
	// BeatShots: every shot must come back told as beats (Brief.BeatShots).
	BeatShots bool
	// CastNames: the cast the writer may name per shot (Brief.Refs); empty = shots carry no cast list.
	CastNames []string
	// Narration: every shot must carry a usable narrationTh, and its length is
	// worked out from it (explainer mode).
	Narration      bool
	SecondsOptions []int
	// MultiPrompt: the video model can cut between beats inside one clip, so a shot may come back as
	// "beats". Ignored in a narrated (explainer) draft: there the narration sets the length.
	MultiPrompt bool
	// MaxBeats and MinBeatSeconds are the video model's own limits for a shot told as beats (0 = the defaults of
	// studio.DefaultMaxBeats / DefaultMinBeatSeconds).
	MaxBeats       int
	MinBeatSeconds int
	// SingleTake: ONE clip told as many timed beats (any story, not only a product review); the lines a person
	// says are optional and only read when Speaks (the model speaks inside the clip). MaxTotal is the clip's longest length.
	SingleTake bool
	Speaks     bool
	// Review: a UGC review in one clip: exactly one shot told as two to four beats, each with the Thai line the
	// person says. MaxTotal is the longest the clip may be (the video model's longest length).
	Review   bool
	MaxTotal int
}

// Beat is one beat of a shot that cuts between views inside one clip (Kling 4.0 multi_prompt).
type Beat struct {
	Prompt   string
	PromptTh string
	Seconds  int
	// Say is the Thai line the person speaks in this beat (a review draft), "" for none.
	Say string
}

// beatLimits are the most beats a shot may hold and the shortest a beat may be, for this reply.
func (o parseOptions) beatLimits() (maxBeats, minSeconds int) {
	maxBeats, minSeconds = o.MaxBeats, o.MinBeatSeconds
	if maxBeats == 0 {
		maxBeats = studio.DefaultMaxBeats
	}
	if minSeconds == 0 {
		minSeconds = studio.DefaultMinBeatSeconds
	}
	return maxBeats, minSeconds
}

const (
	maxDraftBeatSeconds = 15
	maxDraftShotSeconds = 30
)

// Shot is one drafted shot, ready to put into a Video.
type Shot struct {
	// PicturePrompt is what THIS shot's picture shows. The scene is kept once on the
	// video (Draft.Scene) and put in front of it when the picture is made.
	PicturePrompt string
	// EndPicturePrompt says what changes by the END picture (only a pose or
	// position), "" when the shot has no end picture because the next shot cuts to
	// a new angle or moment. Never set on the last shot.
	EndPicturePrompt string
	MotionPrompt     string
	Seconds          int

	// The same three prompts in Thai, for the owner to read and edit. A
	// convenience: a missing or unusable one is left empty, not an error, because
	// it can be made later with the translation helper.
	PicturePromptTh    string // the Thai twin of PicturePrompt (no scene)
	EndPicturePromptTh string
	MotionPromptTh     string

	// NarrationTh is what the narrator says over the shot (explainer mode only).
	// Thai letters only; the shot's Seconds is worked out from it.
	NarrationTh string
	// Cast: the names of the cast members who are IN this shot (only when the brief had Refs and a cast);
	// nil = the writer did not say, which means the whole cast.
	Cast []string
	// Beats: when the shot is told as two to four beats the clip cuts between them (only when the model
	// can). Then MotionPrompt and MotionPromptTh are the beats joined, Seconds their sum and
	// EndPicturePrompt empty.
	Beats []Beat
	// NarrationTooLong is true when the narration does not fit even the longest
	// allowed shot: the screen warns and the owner shortens it.
	NarrationTooLong bool
	// LinesTooLong is true when the spoken lines (say) of its beats cannot be said in the beats' seconds even
	// after the seconds are moved between beats: Draft asks the model to shorten them (tighten.go) and the flag
	// stays only if that did not work.
	LinesTooLong bool
}

// Draft is a drafted video.
type Draft struct {
	Title   string
	Scene   string
	SceneTh string // the Thai twin of Scene, "" when the model gave none
	// SceneSound is what the place sounds like (English, one sentence), SceneSoundTh its Thai twin; "" when not asked
	// for (Brief.Sound) or when the model gave none or gave one with Thai letters in the English.
	SceneSound   string
	SceneSoundTh string
	// CallNames are the call names the writer gave to cast members that had none (name -> call name, trimmed;
	// Brief.NameCast). Checked again when they are saved; a bad one is skipped.
	CallNames map[string]string
	Shots     []Shot
	CostUSD   float64 // what the LLM call cost, as fal reported it
	Model     string
	// Tightened is how many shots had their spoken lines or narration shortened by the model to fit their time.
	Tightened int
}

// replyBeat is one beat as the model writes it.
type replyBeat struct {
	MotionPrompt   string `json:"motionPrompt"`
	MotionPromptTh string `json:"motionPromptTh"`
	Seconds        int    `json:"seconds"`
	Say            string `json:"say"`
}

// reply is the JSON shape the model was asked for.
type reply struct {
	Title   string `json:"title"`
	Scene   string `json:"scene"`
	SceneTh string `json:"sceneTh"`
	// SceneSound / SceneSoundTh: only asked for when the model makes its own sound (Brief.Sound).
	SceneSound   string `json:"sceneSound"`
	SceneSoundTh string `json:"sceneSoundTh"`
	// CallNames: only asked for with Brief.NameCast.
	CallNames []struct {
		Name string `json:"name"`
		Call string `json:"call"`
	} `json:"callNames"`
	Shots []struct {
		PicturePrompt      string      `json:"picturePrompt"`
		PicturePromptTh    string      `json:"picturePromptTh"`
		EndPicturePrompt   string      `json:"endPicturePrompt"`
		EndPicturePromptTh string      `json:"endPicturePromptTh"`
		MotionPrompt       string      `json:"motionPrompt"`
		MotionPromptTh     string      `json:"motionPromptTh"`
		NarrationTh        string      `json:"narrationTh"`
		Cast               *[]string   `json:"cast"`
		Beats              []replyBeat `json:"beats"`
	} `json:"shots"`
}

// parse turns the model's text into a Draft. Models often wrap JSON in prose or
// a code fence despite being told not to, so it takes the outermost {...}. It
// refuses a reply with too few shots or an empty prompt rather than filling a
// video with gaps, and drops extra shots. The scene is returned once (Draft.Scene)
// for the video to keep; it is put in front of a picture prompt when the picture
// is made, so the pictures of one video describe the same place.
func parse(raw string, want, seconds int) (Draft, error) {
	return parseWith(raw, want, seconds, parseOptions{})
}

// parseWith is parse with the options of a mode (see parseOptions).
func parseWith(raw string, want, seconds int, opt parseOptions) (Draft, error) {
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return Draft{}, errors.New("the model did not answer with JSON")
	}
	var r reply
	if err := json.Unmarshal([]byte(raw[start:end+1]), &r); err != nil {
		return Draft{}, fmt.Errorf("the model's JSON could not be read: %w", err)
	}

	scene := strings.TrimSpace(r.Scene)
	if scene == "" {
		return Draft{}, errors.New("the model's draft has no scene")
	}
	if len(r.Shots) < want {
		return Draft{}, fmt.Errorf("the model wrote %d shots, not the %d asked for", len(r.Shots), want)
	}

	if hasThai(scene) {
		return Draft{}, errors.New("the scene contains Thai letters (it must be English; its Thai twin is sceneTh)")
	}
	d := Draft{Title: strings.TrimSpace(r.Title), Scene: scene, SceneTh: strings.TrimSpace(r.SceneTh)}
	for _, c := range r.CallNames {
		if name, call := strings.TrimSpace(c.Name), strings.TrimSpace(c.Call); name != "" && call != "" {
			if d.CallNames == nil {
				d.CallNames = map[string]string{}
			}
			d.CallNames[name] = call
		}
	}
	// The sound of the place is a help, not a requirement: a bad one is dropped (the default sentence is used),
	// never a reason to pay for the draft again.
	if snd := strings.TrimSpace(r.SceneSound); snd != "" && !hasThai(snd) && utf8.RuneCountInString(snd) <= maxSceneSoundRunes {
		d.SceneSound, d.SceneSoundTh = snd, strings.TrimSpace(r.SceneSoundTh)
		if utf8.RuneCountInString(d.SceneSoundTh) > maxSceneSoundRunes {
			d.SceneSoundTh = ""
		}
	}
	for i := 0; i < want; i++ {
		pic := strings.TrimSpace(r.Shots[i].PicturePrompt)
		motion := strings.TrimSpace(r.Shots[i].MotionPrompt)
		end := strings.TrimSpace(r.Shots[i].EndPicturePrompt)
		// A shot told as beats (only when the model can cut inside a clip): the beats replace the
		// single motion prompt and set the length.
		var beats []Beat
		linesTooLong := false
		if opt.Review && len(r.Shots[i].Beats) == 0 {
			return Draft{}, fmt.Errorf("shot %d has no beats: a review is one shot told as two to four beats, each with a say", i+1)
		}
		if opt.SingleTake && len(r.Shots[i].Beats) == 0 {
			return Draft{}, fmt.Errorf("shot %d has no beats: a single take is one shot told as timed beats", i+1)
		}
		if opt.BeatShots && len(r.Shots[i].Beats) == 0 {
			return Draft{}, fmt.Errorf("shot %d has no beats: every shot of this video is told as two or more timed beats", i+1)
		}
		if (opt.MultiPrompt || opt.Review || opt.SingleTake) && (!opt.Narration || opt.BeatShots) && len(r.Shots[i].Beats) > 0 {
			var berr error
			if beats, linesTooLong, berr = readBeats(i+1, r.Shots[i].Beats, opt); berr != nil {
				return Draft{}, berr
			}
			motion = joinBeats(beats, false)
			end = "" // a clip that cuts has no end picture
		}
		// A narrated explainer shot is one idea with its own diagram: no end picture, so the
		// next shot never starts from this one's end picture instead of its own (a Voyager draft
		// chained a gravity-swing shot onto the previous shot's picture and lost its planet).
		if opt.Narration {
			end = ""
		}
		if pic == "" || motion == "" {
			return Draft{}, fmt.Errorf("shot %d of the draft is missing a prompt", i+1)
		}
		// Nothing follows the last shot, so an end picture there would have no
		// next shot to meet: drop it rather than keep a note that goes nowhere.
		if i == want-1 {
			end = ""
		}
		// The scene goes in front of the picture prompt when the picture is made, so
		// the two together must still fit what a picture request accepts.
		if utf8.RuneCountInString(scene+" "+pic) > maxPromptRunes ||
			utf8.RuneCountInString(motion) > maxPromptRunes ||
			utf8.RuneCountInString(end) > maxPromptRunes {
			return Draft{}, fmt.Errorf("shot %d of the draft is too long", i+1)
		}
		s := Shot{PicturePrompt: pic, EndPicturePrompt: end, MotionPrompt: motion, Seconds: seconds, LinesTooLong: linesTooLong}
		if len(beats) > 0 {
			s.Beats, s.Seconds = beats, beatSeconds(beats)
		}

		// A narrated shot: the narration must be speakable Thai, and it (not the
		// brief) sets how long the shot is.
		if opt.Narration {
			narration := strings.TrimSpace(r.Shots[i].NarrationTh)
			if perr := narrationProblem(narration); perr != nil {
				return Draft{}, fmt.Errorf("the narration of shot %d %w", i+1, perr)
			}
			if utf8.RuneCountInString(narration) > maxNarrationRunes {
				return Draft{}, fmt.Errorf("the narration of shot %d is too long", i+1)
			}
			if err := s.setNarration(narration, opt); err != nil {
				return Draft{}, fmt.Errorf("shot %d %w", i+1, err)
			}
		}

		// The Thai versions: kept only if they are usable.
		s.PicturePromptTh = strings.TrimSpace(r.Shots[i].PicturePromptTh)
		s.MotionPromptTh = strings.TrimSpace(r.Shots[i].MotionPromptTh)
		if i != want-1 {
			s.EndPicturePromptTh = strings.TrimSpace(r.Shots[i].EndPicturePromptTh)
		}
		// A Thai prompt with no English twin (a cut shot has no end prompt) is
		// meaningless; one that is over the length limit is dropped, not fatal.
		if end == "" {
			s.EndPicturePromptTh = ""
		}
		if len(s.Beats) > 0 {
			s.MotionPromptTh = joinBeats(s.Beats, true)
		}
		for _, th := range []*string{&s.PicturePromptTh, &s.EndPicturePromptTh, &s.MotionPromptTh} {
			if utf8.RuneCountInString(*th) > maxPromptRunes {
				*th = ""
			}
		}
		if r.Shots[i].Cast != nil && len(opt.CastNames) > 0 {
			s.Cast = knownNames(*r.Shots[i].Cast, opt.CastNames)
		}
		d.Shots = append(d.Shots, s)
	}
	return d, nil
}

// setNarration puts a narration on a shot and works out the shot's length from it (the narration, not the brief,
// sets how long a narrated shot is); beats, if any, are rescaled to that length, never the other way round.
func (s *Shot) setNarration(narration string, opt parseOptions) error {
	s.NarrationTh = narration
	if secs, fits := studio.SecondsForNarration(narration, opt.SecondsOptions); secs > 0 {
		s.Seconds, s.NarrationTooLong = secs, !fits
	}
	if len(s.Beats) > 0 {
		_, minSec := opt.beatLimits()
		target, ok := beatTarget(s.Seconds, len(s.Beats), minSec, opt.SecondsOptions)
		if !ok {
			return fmt.Errorf("has %d beats, too many for the length its narration needs", len(s.Beats))
		}
		s.Beats, s.Seconds = fitBeats(s.Beats, target, minSec), target
	}
	return nil
}

// readBeats checks the beats of one shot: two to four, an English prompt each (no Thai letters), a
// whole number of seconds each, and a total a shot can be. A Thai twin that is missing is left empty.
// linesTooLong is true when the spoken lines cannot be said in the beats' seconds even after refitting: the
// beats are then returned as the writer gave them, and Draft asks the model to shorten the lines (tighten.go).
func readBeats(shot int, raw []replyBeat, opt parseOptions) (beats []Beat, linesTooLong bool, err error) {
	review, maxTotal := opt.Review, opt.MaxTotal
	maxBeats, minSeconds := opt.beatLimits()
	if len(raw) < 2 || len(raw) > maxBeats {
		return nil, false, fmt.Errorf("shot %d has %d beats; a shot with beats has two to %d (otherwise leave \"beats\" out)", shot, len(raw), maxBeats)
	}
	out := make([]Beat, 0, len(raw))
	total := 0
	for j, b := range raw {
		p := strings.TrimSpace(b.MotionPrompt)
		switch {
		case p == "":
			return nil, false, fmt.Errorf("beat %d of shot %d has no motionPrompt", j+1, shot)
		case hasThai(p):
			return nil, false, fmt.Errorf("beat %d of shot %d has Thai letters in motionPrompt (English only; the Thai goes in motionPromptTh)", j+1, shot)
		case b.Seconds < minSeconds || b.Seconds > maxDraftBeatSeconds:
			return nil, false, fmt.Errorf("beat %d of shot %d is %d seconds; a beat is %d to %d", j+1, shot, b.Seconds, minSeconds, maxDraftBeatSeconds)
		case utf8.RuneCountInString(p) > maxPromptRunes:
			return nil, false, fmt.Errorf("beat %d of shot %d is too long", j+1, shot)
		}
		th := strings.TrimSpace(b.MotionPromptTh)
		if utf8.RuneCountInString(th) > maxPromptRunes {
			th = ""
		}
		say := strings.TrimSpace(b.Say)
		if review {
			if perr := sayProblem(say); perr != nil {
				return nil, false, fmt.Errorf("the line (say) of beat %d of shot %d %w", j+1, shot, perr)
			}
		} else if opt.SingleTake {
			// A line is optional here (most single takes have none) and only a model that speaks can say it.
			if !opt.Speaks {
				say = ""
			} else if say != "" {
				if perr := sayProblem(say); perr != nil {
					return nil, false, fmt.Errorf("the line (say) of beat %d of shot %d %w", j+1, shot, perr)
				}
			}
		}
		out = append(out, Beat{Prompt: p, PromptTh: th, Seconds: b.Seconds, Say: say})
		total += b.Seconds
	}
	// The lines must be speakable inside their beats: the writer's seconds are only a guess, so each beat is
	// given what its line needs (taken from beats with room to spare); lines that cannot fit at all are flagged
	// for Draft to have them shortened.
	if fitted, ferr := fitBeatsToSay(out, minSeconds); ferr != nil {
		linesTooLong = true
	} else {
		out = fitted
	}
	if (review || opt.SingleTake) && maxTotal > 0 && total > maxTotal {
		return nil, false, fmt.Errorf("the beats of shot %d add up to %d seconds; this model makes at most %d", shot, total, maxTotal)
	}
	if total > maxDraftShotSeconds {
		return nil, false, fmt.Errorf("the beats of shot %d add up to %d seconds; a shot is at most %d", shot, total, maxDraftShotSeconds)
	}
	return out, linesTooLong, nil
}

// fitBeatsToSay gives every beat that has a spoken line at least the seconds its line needs (at
// studio.SpeechCharsPerSecond, plus a pause before the cut) and takes those seconds from the beats with room to
// spare, so the clip's length does not change. Beats without a line keep at least minSec. Returns an error that
// tells the writer to shorten the lines when even that cannot fit. Beats without any line are returned as they are.
func fitBeatsToSay(bs []Beat, minSec int) ([]Beat, error) {
	any := false
	for _, b := range bs {
		if b.Say != "" {
			any = true
		}
	}
	if !any {
		return bs, nil
	}
	out := append([]Beat(nil), bs...)
	total := beatSeconds(out)
	floor := make([]int, len(out)) // the least each beat may have
	needed := 0
	for i, b := range out {
		floor[i] = minSec
		if need := int(math.Ceil(studio.BeatSaySeconds(b.Say))); need > floor[i] {
			floor[i] = need
		}
		needed += floor[i]
	}
	if needed > total {
		chars := 0
		for _, b := range out {
			chars += studio.SpeechChars(b.Say)
		}
		return nil, fmt.Errorf("the spoken lines (%d Thai characters in all) need about %d seconds but the beats add up to %d: shorten the lines so that together they have at most about %d characters (a person says %d characters a second)", chars, needed, total, int(float64(total-len(out))*studio.SpeechCharsPerSecond), studio.SpeechCharsPerSecond)
	}
	for i := range out {
		if out[i].Seconds < floor[i] {
			out[i].Seconds = floor[i]
		}
	}
	// Take the extra seconds back from the beats with the most room.
	for beatSeconds(out) > total {
		best := -1
		for i := range out {
			if out[i].Seconds > floor[i] && (best < 0 || out[i].Seconds-floor[i] > out[best].Seconds-floor[best]) {
				best = i
			}
		}
		if best < 0 {
			break // cannot happen: the floors fit the total
		}
		out[best].Seconds--
	}
	return out, nil
}

func beatSeconds(bs []Beat) int {
	n := 0
	for _, b := range bs {
		n += b.Seconds
	}
	return n
}

// joinBeats is the beats' texts in order (Thai when th), the shot's own prompt while it has beats.
func joinBeats(bs []Beat, th bool) string {
	parts := make([]string, 0, len(bs))
	for _, b := range bs {
		t := b.Prompt
		if th {
			t = b.PromptTh
		}
		if t = strings.TrimSpace(t); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

// sayProblem says why a spoken line cannot be used (nil = fine): it must be Thai, short, and free of digits and
// symbols (the voice would read digits wrongly). The brand name in Latin letters is allowed.
func sayProblem(say string) error {
	switch {
	case say == "":
		return errors.New("is empty")
	case utf8.RuneCountInString(say) > maxSayRunes:
		return fmt.Errorf("is longer than %d characters", maxSayRunes)
	case !hasThai(say):
		return errors.New("has no Thai letters")
	case strings.ContainsAny(say, "0123456789%+=#@*"):
		return errors.New("has digits or symbols; write numbers out in Thai words")
	}
	return nil
}

// maxSayRunes mirrors the spoken line a beat accepts (videos.maxSayRunes).
const maxSayRunes = 200

// knownNames keeps, in the writer's order and without repeats, only the names that are in the cast (compared
// without case and edge spaces) and returns them as the cast spells them. An unknown name is dropped, never
// guessed. The result is never nil: an empty list means nobody is in the shot.
func knownNames(got, cast []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, g := range got {
		for _, c := range cast {
			if strings.EqualFold(strings.TrimSpace(g), strings.TrimSpace(c)) && !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// beatTarget is the length of a narrated shot told as n beats: the length its narration needs, raised to what n beats
// of at least minSec need, and rounded UP to a length the model takes. ok is false when no length holds the beats.
func beatTarget(secs, n, minSec int, options []int) (int, bool) {
	if need := n * minSec; secs < need {
		secs = need
	}
	if len(options) == 0 {
		return secs, secs <= maxDraftShotSeconds
	}
	for _, o := range options {
		if o >= secs {
			return o, true
		}
	}
	return 0, false
}

// fitBeats rescales the beats' seconds to add up to exactly total, keeping their proportions and every beat at
// least minSec (total must be at least len(bs)*minSec: see beatTarget). The prompts are not touched.
func fitBeats(bs []Beat, total, minSec int) []Beat {
	out := append([]Beat(nil), bs...)
	sum := beatSeconds(out)
	if sum == 0 || sum == total {
		return out
	}
	for i := range out {
		out[i].Seconds = max(minSec, out[i].Seconds*total/sum)
	}
	for diff := total - beatSeconds(out); diff != 0; diff = total - beatSeconds(out) {
		best := -1
		for i := range out {
			if diff < 0 && out[i].Seconds <= minSec {
				continue
			}
			if best < 0 || (diff > 0 && out[i].Seconds > out[best].Seconds) || (diff < 0 && out[i].Seconds > out[best].Seconds) {
				best = i
			}
		}
		if best < 0 {
			break // cannot happen when total >= len*minSec
		}
		if diff > 0 {
			out[best].Seconds++
		} else {
			out[best].Seconds--
		}
	}
	return out
}
