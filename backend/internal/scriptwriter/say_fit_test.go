package scriptwriter

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

func line(n int) string { return strings.Repeat("ก", n) }

func TestFitBeatsToSay(t *testing.T) {
	// A short beat is lengthened from the beat with room to spare; the total stays.
	got, err := fitBeatsToSay([]Beat{
		{Prompt: "a", Seconds: 2, Say: line(20)},
		{Prompt: "b", Seconds: 6},
		{Prompt: "c", Seconds: 4, Say: line(40)},
	}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if secs := []int{got[0].Seconds, got[1].Seconds, got[2].Seconds}; secs[0] != 3 || secs[1] != 5 || secs[2] != 4 || beatSeconds(got) != 12 {
		t.Errorf("seconds = %v, want [3 5 4] (total 12)", secs)
	}

	// Lines that fit already are left alone.
	same, err := fitBeatsToSay([]Beat{{Seconds: 5, Say: line(30)}, {Seconds: 5, Say: line(30)}}, 2)
	if err != nil || same[0].Seconds != 5 || same[1].Seconds != 5 {
		t.Errorf("fitting lines must not change: %v %v", same, err)
	}

	// No lines at all: nothing to do, whatever the beats.
	none := []Beat{{Seconds: 2}, {Seconds: 3}}
	if got, err := fitBeatsToSay(none, 2); err != nil || got[0].Seconds != 2 || got[1].Seconds != 3 {
		t.Errorf("no lines: %v %v", got, err)
	}

	// The owner's real Mars draft (2026-12-02): 5 beats of 3, 3, 3, 4, 2 s with lines of 36, 53, 62, 77
	// and 60 characters need about 30 s of speech in a 15 s clip: refused, told how much fits.
	owner := []Beat{
		{Seconds: 3, Say: line(36)}, {Seconds: 3, Say: line(53)}, {Seconds: 3, Say: line(62)},
		{Seconds: 4, Say: line(77)}, {Seconds: 2, Say: line(60)},
	}
	_, err = fitBeatsToSay(owner, 2)
	if err == nil {
		t.Fatal("lines of 288 characters cannot be said in 15 s")
	}
	if !strings.Contains(err.Error(), "shorten the lines") || !strings.Contains(err.Error(), "288") {
		t.Errorf("the error must tell the writer to shorten the lines and how long they are: %v", err)
	}
}

func TestBeatSayHelpers(t *testing.T) {
	if studio.BeatSaySeconds("") != 0 {
		t.Error("no line takes no time")
	}
	if got := studio.BeatSayBudget(3); got != 29 { // (3 - 0.3) * 11
		t.Errorf("budget of 3 s = %d, want 29", got)
	}
	if studio.BeatSayBudget(0) != 0 {
		t.Error("a 0 s beat holds nothing")
	}
}

// A single take on a speaking model: the draft's lines are fitted to their beats, and a draft whose lines
// cannot be said in the clip is kept and flagged for tightening.
func TestSingleTakeLinesAreFittedToTheirBeats(t *testing.T) {
	mk := func(seconds []int, lines []int) string {
		beats := make([]map[string]any, len(seconds))
		for i := range seconds {
			beats[i] = map[string]any{"motionPrompt": "A shot.", "motionPromptTh": "ช็อต", "seconds": seconds[i], "say": line(lines[i])}
		}
		b, _ := json.Marshal(map[string]any{"title": "T", "scene": "A room.", "shots": []any{map[string]any{"picturePrompt": "p", "beats": beats}}})
		return string(b)
	}
	opt := parseOptions{SingleTake: true, Speaks: true, MaxTotal: 15, MaxBeats: 8, MinBeatSeconds: 2}

	d, err := parseWith(mk([]int{5, 5, 5}, []int{20, 55, 20}), 1, 15, opt)
	if err != nil {
		t.Fatal(err)
	}
	bs := d.Shots[0].Beats
	if bs[1].Seconds < 6 || d.Shots[0].Seconds != 15 {
		t.Errorf("the beat with the long line must get more seconds and the clip stays 15 s: %v (shot %d s)", bs, d.Shots[0].Seconds)
	}
	for _, b := range bs {
		if studio.BeatSaySeconds(b.Say) > float64(b.Seconds) {
			t.Errorf("a line still does not fit its beat: %+v", b)
		}
	}

	// The owner's draft: kept as written and flagged, so Draft asks the model to shorten the lines (tighten.go).
	long, err := parseWith(mk([]int{3, 3, 3, 4, 2}, []int{36, 53, 62, 77, 60}), 1, 15, opt)
	if err != nil || !long.Shots[0].LinesTooLong || long.Shots[0].Beats[1].Seconds != 3 {
		t.Errorf("the owner's draft must be kept with LinesTooLong and its seconds untouched: %v %+v", err, long.Shots)
	}
}

func TestSpeechSpeedIsInTheSpokenLinePrompts(t *testing.T) {
	for name, sys := range map[string]string{
		"review":      systemFor(Brief{Mode: ModeReview, MultiPrompt: true, Speaks: true}),
		"single take": systemFor(Brief{Mode: ModeSingleTake, MultiPrompt: true, Speaks: true}),
	} {
		if !strings.Contains(sys, "SPEECH SPEED") {
			t.Errorf("%s: the writer must be told how fast a person speaks", name)
		}
	}
}
