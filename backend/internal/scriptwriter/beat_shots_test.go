package scriptwriter

import (
	"strings"
	"testing"
)

func TestFitBeats(t *testing.T) {
	mk := func(secs ...int) []Beat {
		var bs []Beat
		for _, s := range secs {
			bs = append(bs, Beat{Prompt: "x", Seconds: s})
		}
		return bs
	}
	cases := []struct {
		in    []int
		total int
		min   int
	}{
		{[]int{3, 3, 3}, 12, 2}, // grow
		{[]int{5, 5}, 6, 2},     // shrink
		{[]int{2, 8}, 7, 2},     // keeps every beat at the minimum
		{[]int{4, 4, 4}, 6, 2},  // exactly n*min
		{[]int{3, 3}, 6, 3},     // already right
	}
	for _, c := range cases {
		got := fitBeats(mk(c.in...), c.total, c.min)
		sum := 0
		for _, b := range got {
			sum += b.Seconds
			if b.Seconds < c.min {
				t.Errorf("fitBeats(%v, %d): a beat of %d is under the minimum %d", c.in, c.total, b.Seconds, c.min)
			}
		}
		if sum != c.total {
			t.Errorf("fitBeats(%v, %d) adds up to %d", c.in, c.total, sum)
		}
	}
	if got := fitBeats(mk(2, 8), 10, 2); got[0].Seconds != 2 || got[1].Seconds != 8 {
		t.Errorf("a right total is left alone, got %v", got)
	}
}

func TestBeatTarget(t *testing.T) {
	opts := []int{4, 6, 8}
	if got, ok := beatTarget(4, 3, 3, opts); ok {
		t.Errorf("3 beats of 3 s need 9 s and the longest option is 8: refused, got %d", got)
	}
	if got, ok := beatTarget(5, 2, 2, opts); !ok || got != 6 {
		t.Errorf("5 s rounds up to the 6 s option, got %d %v", got, ok)
	}
	if got, ok := beatTarget(4, 3, 2, opts); !ok || got != 6 {
		t.Errorf("3 beats of 2 s need 6 s, got %d %v", got, ok)
	}
}

const beatReply = `{"title":"t","scene":"A room.","sceneTh":"ห้อง","shots":[
 {"picturePrompt":"a","motionPrompt":"","beats":[{"motionPrompt":"One.","motionPromptTh":"หนึ่ง","seconds":2},{"motionPrompt":"Hard cut to two.","motionPromptTh":"สอง","seconds":2}],"narrationTh":"สวัสดีครับ ยินดีต้อนรับ"}]}`

func TestParseBeatShots(t *testing.T) {
	// An ordinary shot is refused when every shot must carry beats.
	plain := `{"title":"t","scene":"A room.","sceneTh":"ห้อง","shots":[{"picturePrompt":"a","motionPrompt":"b"}]}`
	if _, err := parseWith(plain, 1, 5, parseOptions{MultiPrompt: true, BeatShots: true}); err == nil || !strings.Contains(err.Error(), "no beats") {
		t.Errorf("a shot without beats must be refused, got %v", err)
	}
	// Not asked for: the same reply is fine.
	if _, err := parseWith(plain, 1, 5, parseOptions{MultiPrompt: true}); err != nil {
		t.Errorf("beats are optional unless asked for: %v", err)
	}
	// An explainer: the narration sets the length (8 s here) and the beats are rescaled to it.
	d, err := parseWith(beatReply, 1, 8, parseOptions{Narration: true, SecondsOptions: []int{4, 6, 8}, MultiPrompt: true, BeatShots: true, MinBeatSeconds: 2})
	if err != nil {
		t.Fatal(err)
	}
	s := d.Shots[0]
	if len(s.Beats) != 2 || beatSeconds(s.Beats) != s.Seconds || s.NarrationTh == "" {
		t.Errorf("beats must add up to the shot length set by the narration: %+v", s)
	}
}

func TestBeatShotsRulesOnlyWhenAsked(t *testing.T) {
	on := systemFor(Brief{MultiPrompt: true, BeatShots: true, Mode: ModeFilm, MaxBeats: 8, MinBeatSeconds: 2})
	if !strings.Contains(on, "BEATS IN EVERY SHOT") || strings.Contains(on, "{MAXBEATS}") {
		t.Error("the beat-shot rules (with the limits filled in) belong to a draft that asked for them")
	}
	if strings.Contains(systemFor(Brief{MultiPrompt: true, Mode: ModeFilm}), "BEATS IN EVERY SHOT") {
		t.Error("not asked for: no rule")
	}
	ex := systemFor(Brief{MultiPrompt: true, BeatShots: true, Mode: ModeExplainer})
	if !strings.Contains(ex, "BEATS IN AN EXPLAINER") {
		t.Error("an explainer told in beats needs its own note")
	}
	if strings.Contains(systemFor(Brief{MultiPrompt: true, Mode: ModeExplainer}), "BEATS IN") {
		t.Error("an explainer without the option has no beats rules")
	}
}
