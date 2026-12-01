package videos

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// A shot may be told as BEATS: an ordered list of (prompt, seconds) that one clip cuts between
// (Kling 4.0 multi_prompt: one start picture, a prompt and a length per beat). Tried on 2026-11-29:
// a two-beat clip of 4 s + 4 s made a hard cut to a view that was not in the start picture. fal does
// not state the item limit, the least length of a beat or whether an end picture works with it, so
// those are cautious choices here (MaxBeats and MinBeatSeconds are the widest ANY model may take: each model has its own
// narrower limits, see studio.VideoModel.BeatLimits and beatsFitModel): at most MaxBeats beats of MinBeatSeconds to MaxBeatSeconds each,
// at least two (one beat is an ordinary shot), and no end picture.
const (
	MaxBeats        = studio.CeilingMaxBeats
	MinBeats        = 2
	MinBeatSeconds  = studio.CeilingMinBeatSeconds
	MaxBeatSeconds  = 15
	maxBeatsSeconds = studio.MaxClipSeconds
	// maxSayRunes bounds a spoken line: about 12 characters a second, so 200 is far more than a beat holds.
	maxSayRunes = 200
)

// beat is one beat as the screen sends it and the shot stores it.
type beat struct {
	// Prompt is what the clip model receives (English); PromptTh is the owner's Thai twin.
	Prompt   string `json:"prompt"`
	PromptTh string `json:"promptTh"`
	Seconds  int    `json:"seconds"`
	// Say is the line the person speaks in this beat (Thai), for a model that speaks (Gemini Omni); "" = silence.
	Say string `json:"say"`
}

// parseBeats reads the stored JSON; anything unreadable is "no beats" (an ordinary shot).
func parseBeats(raw []byte) []beat {
	if len(raw) == 0 {
		return nil
	}
	var out []beat
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// encodeBeats is the JSON stored in the table ("[]" for none).
func encodeBeats(bs []beat) []byte {
	if len(bs) == 0 {
		return []byte("[]")
	}
	b, _ := json.Marshal(bs)
	return b
}

// normalizeBeats trims the beats and returns a message when they are not usable (empty list is fine:
// no beats).
func normalizeBeats(bs []beat) (string, bool) {
	if len(bs) == 0 {
		return "", true
	}
	if len(bs) < MinBeats {
		return "A shot with beats has at least two; with one it is an ordinary shot.", false
	}
	if len(bs) > MaxBeats {
		return "A shot takes at most " + itoa(MaxBeats) + " beats.", false
	}
	total := 0
	for i := range bs {
		bs[i].Prompt = strings.TrimSpace(bs[i].Prompt)
		bs[i].PromptTh = strings.TrimSpace(bs[i].PromptTh)
		bs[i].Say = strings.TrimSpace(bs[i].Say)
		switch {
		case bs[i].Prompt == "":
			return "Beat " + itoa(i+1) + " needs a prompt.", false
		case utf8.RuneCountInString(bs[i].Prompt) > maxPromptRunes || utf8.RuneCountInString(bs[i].PromptTh) > maxPromptRunes:
			return "Beat " + itoa(i+1) + " is too long (2000 characters at most).", false
		case utf8.RuneCountInString(bs[i].Say) > maxSayRunes:
			return "The line of beat " + itoa(i+1) + " is too long (" + itoa(maxSayRunes) + " characters at most).", false
		case strings.ContainsAny(bs[i].Say, "0123456789"):
			return "The line of beat " + itoa(i+1) + " has digits: write numbers out in Thai words so the voice reads them right (e.g. ร้อยเจ็ดสิบสี่บาท).", false
		case bs[i].Seconds < MinBeatSeconds || bs[i].Seconds > MaxBeatSeconds:
			return "Beat " + itoa(i+1) + " is " + itoa(bs[i].Seconds) + " s; a beat is " + itoa(MinBeatSeconds) + " to " + itoa(MaxBeatSeconds) + " seconds.", false
		}
		total += bs[i].Seconds
	}
	if total > maxBeatsSeconds {
		return "The beats add up to " + itoa(total) + " s; a shot is at most " + itoa(maxBeatsSeconds) + " seconds.", false
	}
	return "", true
}

// beatsTotal is the shot's length: the beats added up.
func beatsTotal(bs []beat) int {
	n := 0
	for _, b := range bs {
		n += b.Seconds
	}
	return n
}

// beatsText joins the texts of the beats in order (English, or Thai when th is set): what a shot's
// own prompt and promptTh hold while it has beats, so lists, checks and the plan file still read it.
func beatsText(bs []beat, th bool) string {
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

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// beatsFitModel is a message when the beats are more, or shorter, than the video's model takes ("" = fine).
// normalizeBeats only knows the widest limits any model has; this is the check against the model in use.
func beatsFitModel(m studio.VideoModel, bs []beat) string {
	if len(bs) == 0 {
		return ""
	}
	maxBeats, minSeconds := m.BeatLimits()
	if maxBeats == 0 {
		return m.Label + " cannot cut between beats inside one shot."
	}
	if len(bs) > maxBeats {
		return m.Label + " takes at most " + itoa(maxBeats) + " beats in a shot."
	}
	for i, b := range bs {
		if b.Seconds < minSeconds {
			return "Beat " + itoa(i+1) + " is " + itoa(b.Seconds) + " s; " + m.Label + " takes beats of at least " + itoa(minSeconds) + " seconds."
		}
	}
	return ""
}
