package scriptwriter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// Tightening: a drafted line that is too long for its time is shortened by the model right inside Draft,
// instead of failing the whole draft or leaving the owner to cut it by hand. This is what automatic dubbing
// systems do (write, measure the time the speech needs, ask for a shorter version): the writer's first
// draft is kept, and only the lines that do not fit are sent back, each with its own budget of characters.
//
// Two kinds of line are tightened:
//   - the spoken lines (say) of a shot told as beats whose lines cannot be said in the beats' seconds even after
//     the seconds are moved between beats (Shot.LinesTooLong);
//   - an explainer's narration that needs a longer shot than the owner's longest (Brief.Seconds).

// tightenCharsPerSecond is the speed the budgets given to the model are worked out at: a little under
// studio.SpeechCharsPerSecond (the speed the result is checked at), so a line written to the budget fits.
const tightenCharsPerSecond = 10.0

// tightenTries is how many times the model is asked (each call costs a fraction of a cent).
const tightenTries = 2

// sayTarget is the most characters a beat's line should have when asked to shorten it.
func sayTarget(seconds int) int {
	return max(0, int((float64(seconds)-studio.BeatSayTailSeconds)*tightenCharsPerSecond))
}

// narrationTarget is the most characters a narration should have to fit a shot of the given seconds.
func narrationTarget(seconds int) int {
	return max(0, int((float64(seconds)-studio.NarrationTailSeconds)*tightenCharsPerSecond))
}

// narrationNeedsTightening: the narration needs a longer shot than the owner allowed (or than the model makes).
func narrationNeedsTightening(s Shot, maxSeconds int) bool {
	if s.NarrationTh == "" {
		return false
	}
	if s.NarrationTooLong {
		return true
	}
	need := float64(studio.SpeechChars(s.NarrationTh))/studio.SpeechCharsPerSecond + studio.NarrationTailSeconds
	return maxSeconds > 0 && need > float64(maxSeconds)
}

// tightenItem is one line sent to the model.
type tightenItem struct {
	ID        string // "s2b3" (shot 2, beat 3) or "s2n" (shot 2's narration)
	Shot      int    // index in Draft.Shots
	Beat      int    // index in the shot's beats; -1 for the narration
	Seconds   int
	Target    int // the most characters the new line should have
	Text      string
	OnScreen  string // what happens while it is said (context only)
	Optional  bool   // may be emptied (a single take's line)
	Narration bool
}

// tightenItems lists the lines to shorten, shot by shot. pending holds the indexes of the shots to look at.
func tightenItems(d Draft, pending []int, maxNarration int) []tightenItem {
	var out []tightenItem
	for _, i := range pending {
		s := d.Shots[i]
		if s.LinesTooLong {
			for j, b := range s.Beats {
				if b.Say == "" {
					continue
				}
				on := b.PromptTh
				if on == "" {
					on = b.Prompt
				}
				out = append(out, tightenItem{
					ID: fmt.Sprintf("s%db%d", i+1, j+1), Shot: i, Beat: j, Seconds: b.Seconds,
					Target: sayTarget(b.Seconds), Text: b.Say, OnScreen: on,
				})
			}
		}
		if narrationNeedsTightening(s, maxNarration) {
			on := s.PicturePromptTh
			if on == "" {
				on = s.PicturePrompt
			}
			out = append(out, tightenItem{
				ID: fmt.Sprintf("s%dn", i+1), Shot: i, Beat: -1, Seconds: maxNarration,
				Target: narrationTarget(maxNarration), Text: s.NarrationTh, OnScreen: on, Narration: true,
			})
		}
	}
	return out
}

const tightenSystem = `You are the script editor of a Thai short-video studio. Some lines of a draft are too long to be spoken in the time they have: a Thai voice says about 10 characters a second (count the Thai letters with their vowel and tone marks; white space is not counted), and a line that is too long is cut off when the clip ends.

Rewrite ONLY the lines you are given, each one to AT MOST its own number of characters (a little under is better). Rules:
- Keep what the line is for: its main point, the fact, the product's name and a price when the line has one; cut filler, repetition, polite padding, and a second example or reason.
- Keep the speaker's voice and the channel's tone: casual stays casual, a narrator stays a narrator. Natural spoken Thai, never a telegram.
- Never move content from one line to another, never merge or split lines, never add a fact or a claim the line does not have.
- No digits and no symbols such as % + = #: write numbers out in Thai words. A narration (kind "narration") is Thai letters only, no Latin letters at all, and starts with a Thai word. A spoken line (kind "say") may keep a brand name in Latin letters.

Reply with JSON only, no prose and no code fence: {"lines":[{"id":"<the id>","text":"<the new line in Thai>"}]} with every id you were given, once.`

// tightenPrompt is the user prompt: the channel and each line with its budget.
func tightenPrompt(b Brief, items []tightenItem) string {
	var s strings.Builder
	s.WriteString("Tighten the spoken lines.\n")
	if c := channelBlock(b); c != "" {
		s.WriteString(c)
	}
	if b.Topic != "" {
		fmt.Fprintf(&s, "The video is about: %s\n", b.Topic)
	}
	s.WriteString("\nThe lines to shorten:\n")
	for _, it := range items {
		kind := "say"
		if it.Narration {
			kind = "narration"
		}
		fmt.Fprintf(&s, "\nLine %s (kind %s, %d seconds, at most %d characters; now %d):\n%s\n", it.ID, kind, it.Seconds, it.Target, studio.SpeechChars(it.Text), it.Text)
		if it.OnScreen != "" {
			fmt.Fprintf(&s, "On screen meanwhile: %s\n", it.OnScreen)
		}
	}
	return s.String()
}

// readTightened reads the model's reply into id -> new text.
func readTightened(raw string) (map[string]string, error) {
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the reply is not JSON")
	}
	var r struct {
		Lines []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"lines"`
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &r); err != nil {
		return nil, fmt.Errorf("the JSON could not be read: %w", err)
	}
	out := map[string]string{}
	for _, l := range r.Lines {
		out[strings.TrimSpace(l.ID)] = strings.TrimSpace(l.Text)
	}
	return out, nil
}

// applyTightened puts the new lines of ONE shot on a copy of it and checks the result: every line usable and the
// shot's lines now fit their time. A shot that does not pass is returned with an error and left unchanged.
func applyTightened(s Shot, items []tightenItem, got map[string]string, opt parseOptions, maxNarration int) (Shot, error) {
	out := s
	out.Beats = append([]Beat(nil), s.Beats...)
	for _, it := range items {
		text, ok := got[it.ID]
		if !ok {
			return s, fmt.Errorf("line %s is missing from the reply", it.ID)
		}
		if it.Narration {
			if err := narrationProblem(text); err != nil {
				return s, fmt.Errorf("line %s %w", it.ID, err)
			}
			if err := out.setNarration(text, opt); err != nil {
				return s, fmt.Errorf("line %s: the shot %w", it.ID, err)
			}
			if narrationNeedsTightening(out, maxNarration) {
				return s, fmt.Errorf("line %s is still %d characters; at most %d", it.ID, studio.SpeechChars(text), it.Target)
			}
			continue
		}
		if !(it.Optional && text == "") {
			if err := sayProblem(text); err != nil {
				return s, fmt.Errorf("line %s %w", it.ID, err)
			}
		}
		out.Beats[it.Beat].Say = text
	}
	if s.LinesTooLong {
		_, minSec := opt.beatLimits()
		fitted, err := fitBeatsToSay(out.Beats, minSec)
		if err != nil {
			var long []string
			for _, it := range items {
				if !it.Narration && studio.SpeechChars(got[it.ID]) > it.Target {
					long = append(long, fmt.Sprintf("%s is %d characters, at most %d", it.ID, studio.SpeechChars(got[it.ID]), it.Target))
				}
			}
			return s, fmt.Errorf("the lines of shot %d still do not fit their seconds (%s)", items[0].Shot+1, strings.Join(long, "; "))
		}
		out.Beats, out.LinesTooLong = fitted, false
		out.Seconds = beatSeconds(out.Beats)
	}
	return out, nil
}

// tighten asks the model to shorten the lines of the draft that do not fit their time, at most tightenTries
// times; each try sends only the shots still too long and is told what was wrong last time. Shots that pass are
// changed (counted in Draft.Tightened); the others keep their flags (the screen warns). It never fails the draft: a
// provider error is logged and the draft is returned as it is. It returns the draft and what the calls cost.
func tighten(ctx context.Context, llm generate.LLM, model string, b Brief, opt parseOptions, d Draft) (Draft, float64) {
	maxNarration := 0
	if opt.Narration {
		maxNarration = b.Seconds
	}
	var pending []int
	for i, s := range d.Shots {
		if s.LinesTooLong || narrationNeedsTightening(s, maxNarration) {
			pending = append(pending, i)
		}
	}
	if len(pending) == 0 {
		return d, 0
	}
	var spent float64
	problems := ""
	for try := 0; try < tightenTries && len(pending) > 0; try++ {
		items := tightenItems(d, pending, maxNarration)
		for k := range items {
			items[k].Optional = opt.SingleTake
		}
		if len(items) == 0 {
			break
		}
		prompt := tightenPrompt(b, items)
		if problems != "" {
			prompt += "\nYour previous answer could not be used: " + problems + ". Make those lines shorter still.\n"
		}
		res, err := llm.Complete(ctx, generate.LLMRequest{
			Model: model, System: tightenSystem, Prompt: prompt,
			MaxTokens: 400 + 250*len(items), Temperature: 0.4,
		})
		if err != nil {
			log.Printf("draft: shortening the lines failed: %v", err)
			break
		}
		spent += res.CostUSD
		got, perr := readTightened(res.Text)
		if perr != nil {
			problems = perr.Error()
			continue
		}
		var still []int
		var why []string
		for _, i := range pending {
			var mine []tightenItem
			for _, it := range items {
				if it.Shot == i {
					mine = append(mine, it)
				}
			}
			s, aerr := applyTightened(d.Shots[i], mine, got, opt, maxNarration)
			if aerr != nil {
				still, why = append(still, i), append(why, aerr.Error())
				continue
			}
			d.Shots[i] = s
			d.Tightened++
		}
		pending, problems = still, strings.Join(why, "; ")
	}
	return d, spent
}
