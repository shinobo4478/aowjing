package scriptwriter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// Fitting the shots to the cast. Found on the owner's explainer of 2026-12-03 (the Earth's age as one day): the
// Workflow drafts BEFORE its Caster adds who appears, so shot 1 showed a clock and never the Earth although the
// Earth was the lead; the picture step sent the Earth's picture with a description that had no place for it. This
// step reads the whole video with its cast as it is NOW, gives every member without a call name one, rewrites the
// shots that do not show (or vaguely name) the members they need, and says who is in each shot.

// FitBeat is one beat's motion (English and its Thai twin).
type FitBeat struct {
	Prompt, PromptTh string
}

// FitShot is one shot as it is now.
type FitShot struct {
	PicturePrompt, PicturePromptTh       string
	EndPicturePrompt, EndPicturePromptTh string
	MotionPrompt, MotionPromptTh         string
	// Beats: the shot is told as beats (their motion only; seconds and lines are not the model's to change).
	Beats       []FitBeat
	NarrationTh string
	Seconds     int
}

// FitCastRequest is one video: its idea, its scene, the channel and the cast (Brief.Cast), and its shots.
type FitCastRequest struct {
	Idea  string
	Scene string
	Brief Brief
	Shots []FitShot
}

// FitShotResult is one shot's answer. Rewritten = the texts below replace the shot's; otherwise only Cast counts.
type FitShotResult struct {
	Cast                                 []string
	Rewritten                            bool
	PicturePrompt, PicturePromptTh       string
	EndPicturePrompt, EndPicturePromptTh string
	MotionPrompt, MotionPromptTh         string
	Beats                                []FitBeat
}

// CastFit is the whole answer: the call names given (member name -> call name) and one result per shot.
type CastFit struct {
	CallNames map[string]string
	Shots     []FitShotResult
	CostUSD   float64
	Model     string
}

// callNameRules (Draft, Brief.NameCast) ask the writer to give a call name to each member that has none and to use
// it; they override castRules' words for a member without one.
const callNameRules = `
CALL NAMES TO GIVE: some cast members have no call name yet. Add a top-level field "callNames": [{"name": string, "call": string}] with one entry for EVERY member listed without a call name: "name" exactly as in the CAST list, "call" in English, two to four words starting with "the", saying what it is in this story ("the Earth", "the older sister", "the spacecraft"), never its looks, different from every other member's call name. This overrides the rule for members without a call name: write each of them in every English field (picture and motion prompts) with exactly the call name you gave, as if it were in the CAST list.`

// fitCastTask follows the studio's standing rules (systemFor): what is different when the shots already exist.
const fitCastTask = `

THIS TIME THE TASK IS DIFFERENT. The video's shots are already written, but its CAST was chosen or changed afterwards, so the shots may not show the cast members the story needs, or may call them by vague words. You FIT the existing shots to the cast. Everything above still applies to the prompts you write, except the JSON shape. Reply with ONE JSON object only:
{"callNames": [{"name": string, "call": string}], "shots": [{"cast": [string], "rewrite": boolean, "picturePrompt": string, "picturePromptTh": string, "endPicturePrompt": string, "endPicturePromptTh": string, "motionPrompt": string, "motionPromptTh": string, "beats": [{"motionPrompt": string, "motionPromptTh": string}]}]}
- "callNames": one entry for EVERY cast member listed without a call name: "name" exactly as in the CAST list, "call" in English, two to four words starting with "the", saying what it is in this story ("the Earth", "the older sister", "the spacecraft"), never its looks, different from every other member's call name. Members that already have a call name keep it: do not list them. From now on every member is written in the English fields with exactly its call name.
- "shots" has exactly one entry per shot, in order. "cast" lists the names (exactly as in the CAST list) of the members drawn in that shot's starting picture or entering the clip later; an empty list when none.
- Judge each shot by what the story needs there (the owner's idea, the narration, what the shot is about). A member the story is about must be SEEN in the shots that are about it: when the picture shows a stand-in for it or nothing of it (for example a clock where the story is about the Earth's age), rewrite the picture so the member is in it, combined with what the shot already shows (the Earth inside the clock face), never as a second picture beside it. A member the shot does not need stays out.
- "rewrite": false when the shot already shows the members it needs and names each with its call name: then give only "cast". true when you change anything: then give every text of the shot, complete.
- When you rewrite, keep everything else the shot says (its idea, framing, actions, camera sentence, any quoted text) and change only what the cast needs: put each member the shot needs into the picture and say where it is in the frame and how big; replace every vague word for a member ("the lead character", "the character", "a planet") with its call name, in the picture prompt, the end picture prompt and the motion. Never describe a member's looks: its reference pictures fix them.
- "endPicturePrompt": only when the shot has one now (keep its "Only the ..." form); otherwise "" (and "endPicturePromptTh" "").
- A shot told as BEATS: give "beats" with exactly as many entries as it has now, each that beat's motion only (its seconds and spoken line stay as they are), and leave "motionPrompt" and "motionPromptTh" "". A shot without beats: "beats" is [] and "motionPrompt" is its motion.
- The narration and the scene are not yours to change; never repeat the scene in a picture prompt.
- Every non-empty English field has its Thai twin: a faithful, natural Thai rendering in which members are called by their names. English fields hold no Thai letters (a picture prompt may hold Thai only inside quotation marks, as text to draw, when the channel allows text in pictures).`

func fitCastSystem(b Brief) string {
	b.NameCast = false // fitCastTask asks for the call names itself
	return systemFor(b) + fitCastTask
}

// fitCastPrompt starts with "Fit the shots to the cast." (the fake model keys on it).
func fitCastPrompt(r FitCastRequest) string {
	var s strings.Builder
	s.WriteString("Fit the shots to the cast.\n\n")
	if idea := strings.TrimSpace(r.Idea); idea != "" {
		fmt.Fprintf(&s, "The owner's idea (any language): %s\n\n", idea)
	}
	if sc := strings.TrimSpace(r.Scene); sc != "" {
		fmt.Fprintf(&s, "The scene (put in front of every picture prompt automatically; do not repeat it): %s\n\n", sc)
	}
	if block := channelBlock(r.Brief); block != "" {
		s.WriteString(block)
	}
	s.WriteString(userCastBlock(r.Brief.Cast))
	s.WriteString("\nThe shots, in order:\n")
	for i, sh := range r.Shots {
		if len(sh.Beats) > 0 {
			fmt.Fprintf(&s, "Shot %d (%d s, %d beats)\n", i+1, sh.Seconds, len(sh.Beats))
		} else {
			fmt.Fprintf(&s, "Shot %d (%d s)\n", i+1, sh.Seconds)
		}
		fmt.Fprintf(&s, "- picturePrompt: %s\n", orNone(sh.PicturePrompt))
		fmt.Fprintf(&s, "- endPicturePrompt: %s\n", orNone(sh.EndPicturePrompt))
		if len(sh.Beats) > 0 {
			for j, b := range sh.Beats {
				fmt.Fprintf(&s, "- beat %d motion: %s\n", j+1, orNone(b.Prompt))
			}
		} else {
			fmt.Fprintf(&s, "- motionPrompt: %s\n", orNone(sh.MotionPrompt))
		}
		if n := strings.TrimSpace(sh.NarrationTh); n != "" {
			fmt.Fprintf(&s, "- narration (Thai, not yours to change): %s\n", n)
		}
	}
	fmt.Fprintf(&s, "\nThere are %d shot(s). Reply with the JSON only: one entry in \"shots\" per shot.", len(r.Shots))
	return s.String()
}

// fitReply is the JSON the model was asked for.
type fitReply struct {
	CallNames []struct {
		Name string `json:"name"`
		Call string `json:"call"`
	} `json:"callNames"`
	Shots []struct {
		Cast               *[]string `json:"cast"`
		Rewrite            bool      `json:"rewrite"`
		PicturePrompt      string    `json:"picturePrompt"`
		PicturePromptTh    string    `json:"picturePromptTh"`
		EndPicturePrompt   string    `json:"endPicturePrompt"`
		EndPicturePromptTh string    `json:"endPicturePromptTh"`
		MotionPrompt       string    `json:"motionPrompt"`
		MotionPromptTh     string    `json:"motionPromptTh"`
		Beats              []struct {
			MotionPrompt   string `json:"motionPrompt"`
			MotionPromptTh string `json:"motionPromptTh"`
		} `json:"beats"`
	} `json:"shots"`
}

// readCallNames keeps the call names given to members that had none: a known name, a call name the studio accepts
// and not the same words as another member's. missing lists members without a call name that got none.
func readCallNames(given []struct {
	Name string `json:"name"`
	Call string `json:"call"`
}, cast []CastNote) (names map[string]string, missing []string, problem error) {
	names = map[string]string{}
	taken := []string{}
	for _, c := range storyCast(cast) {
		if c.Call != "" {
			taken = append(taken, c.Call)
		}
	}
	for _, g := range given {
		name, call := strings.TrimSpace(g.Name), strings.TrimSpace(g.Call)
		known := false
		for _, c := range storyCast(cast) {
			if c.Name == name && c.Call == "" {
				known = true
				break
			}
		}
		if !known || call == "" || names[name] != "" {
			continue
		}
		if p := studio.CallNameProblem(call); p != "" {
			return nil, nil, fmt.Errorf("the call name %q for %q is not usable: %s", call, name, p)
		}
		for _, t := range taken {
			if studio.SameCallName(t, call) {
				return nil, nil, fmt.Errorf("the call name %q is given to two members; every member needs its own", call)
			}
		}
		names[name] = call
		taken = append(taken, call)
	}
	for _, c := range storyCast(cast) {
		if c.Call == "" && names[c.Name] == "" {
			missing = append(missing, c.Name)
		}
	}
	return names, missing, nil
}

// parseCastFit reads the reply. A usable one gives a call name to every member without one, has one entry per shot
// with a "cast" list, and every rewritten shot is complete (English without Thai letters, a Thai twin, beats as many
// as the shot has). An unknown member name in a "cast" list is dropped, never guessed.
func parseCastFit(raw string, r FitCastRequest) (CastFit, error) {
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return CastFit{}, errors.New("the model did not answer with JSON")
	}
	var rep fitReply
	if err := json.Unmarshal([]byte(raw[start:end+1]), &rep); err != nil {
		return CastFit{}, fmt.Errorf("the model's JSON could not be read: %w", err)
	}
	calls, missing, err := readCallNames(rep.CallNames, r.Brief.Cast)
	if err != nil {
		return CastFit{}, err
	}
	if len(missing) > 0 {
		return CastFit{}, fmt.Errorf("\"callNames\" has no call name for %s (every member without one needs one)", strings.Join(quoteAll(missing), ", "))
	}
	if len(rep.Shots) != len(r.Shots) {
		return CastFit{}, fmt.Errorf("\"shots\" has %d entries, it needs exactly one per shot (%d)", len(rep.Shots), len(r.Shots))
	}
	var names []string
	for _, c := range storyCast(r.Brief.Cast) {
		names = append(names, c.Name)
	}
	out := CastFit{CallNames: calls, Shots: make([]FitShotResult, len(rep.Shots))}
	for i, s := range rep.Shots {
		n := i + 1
		if s.Cast == nil {
			return CastFit{}, fmt.Errorf("shot %d has no \"cast\" list (use an empty list for none)", n)
		}
		res := FitShotResult{Cast: knownNames(*s.Cast, names)}
		if s.Rewrite {
			orig := r.Shots[i]
			res.Rewritten = true
			res.PicturePrompt, res.PicturePromptTh = strings.TrimSpace(s.PicturePrompt), strings.TrimSpace(s.PicturePromptTh)
			if err := englishPair(n, "picturePrompt", res.PicturePrompt, res.PicturePromptTh, true); err != nil {
				return CastFit{}, err
			}
			if strings.TrimSpace(orig.EndPicturePrompt) != "" {
				res.EndPicturePrompt, res.EndPicturePromptTh = strings.TrimSpace(s.EndPicturePrompt), strings.TrimSpace(s.EndPicturePromptTh)
				if err := englishPair(n, "endPicturePrompt", res.EndPicturePrompt, res.EndPicturePromptTh, true); err != nil {
					return CastFit{}, err
				}
			}
			if len(orig.Beats) > 0 {
				if len(s.Beats) != len(orig.Beats) {
					return CastFit{}, fmt.Errorf("shot %d has %d beats; \"beats\" must have exactly %d entries", n, len(orig.Beats), len(orig.Beats))
				}
				for j, b := range s.Beats {
					fb := FitBeat{Prompt: strings.TrimSpace(b.MotionPrompt), PromptTh: strings.TrimSpace(b.MotionPromptTh)}
					if err := englishPair(n, fmt.Sprintf("beat %d motionPrompt", j+1), fb.Prompt, fb.PromptTh, false); err != nil {
						return CastFit{}, err
					}
					res.Beats = append(res.Beats, fb)
				}
			} else {
				res.MotionPrompt, res.MotionPromptTh = strings.TrimSpace(s.MotionPrompt), strings.TrimSpace(s.MotionPromptTh)
				if err := englishPair(n, "motionPrompt", res.MotionPrompt, res.MotionPromptTh, false); err != nil {
					return CastFit{}, err
				}
			}
		}
		out.Shots[i] = res
	}
	return out, nil
}

// englishPair checks one rewritten English text and its Thai twin. picture: Thai is allowed inside quotation marks
// (text to draw); otherwise none at all.
func englishPair(shot int, field, en, th string, picture bool) error {
	switch {
	case en == "":
		return fmt.Errorf("shot %d: %s is empty", shot, field)
	case picture && hasThaiOutsideQuotes(en), !picture && hasThai(en):
		return fmt.Errorf("shot %d: %s contains Thai letters (English only; the Thai goes in its twin)", shot, field)
	case utf8.RuneCountInString(en) > maxPromptRunes:
		return fmt.Errorf("shot %d: %s is too long", shot, field)
	case !hasThai(th):
		return fmt.Errorf("shot %d: the Thai twin of %s is missing", shot, field)
	case utf8.RuneCountInString(th) > maxPromptRunes:
		return fmt.Errorf("shot %d: the Thai twin of %s is too long", shot, field)
	}
	return nil
}

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

// FitCast asks the script model to fit the shots to the cast. It saves nothing.
func (w *Writer) FitCast(ctx context.Context, r FitCastRequest) (CastFit, error) {
	llm, model, err := w.scriptModel(ctx)
	if err != nil {
		return CastFit{}, err
	}
	return fitCastFrom(ctx, llm, model, r)
}

func fitCastFrom(ctx context.Context, llm generate.LLM, model string, r FitCastRequest) (CastFit, error) {
	req := generate.LLMRequest{Model: model, System: fitCastSystem(r.Brief), Prompt: fitCastPrompt(r), MaxTokens: 8000, Temperature: 0.3}
	res, spent, err := askTwice(ctx, llm, req, func(s string) (CastFit, error) { return parseCastFit(s, r) })
	if err != nil {
		return CastFit{}, err
	}
	res.CostUSD, res.Model = spent, model
	return res, nil
}
