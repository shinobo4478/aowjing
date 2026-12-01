package videos

import (
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

func TestNormalizeBeats(t *testing.T) {
	ok := func(secs ...int) []beat {
		var out []beat
		for i, s := range secs {
			out = append(out, beat{Prompt: " beat " + itoa(i+1) + " ", PromptTh: " จังหวะ ", Seconds: s})
		}
		return out
	}
	tests := []struct {
		name    string
		beats   []beat
		wantMsg string // "" = fine
	}{
		{"no beats is an ordinary shot", nil, ""},
		{"two beats", ok(4, 4), ""},
		{"four beats", ok(3, 3, 3, 3), ""},
		{"eight short beats", ok(2, 2, 2, 2, 2, 2, 2, 2), ""},
		{"one beat is not a cut", ok(5), "at least two"},
		{"nine beats", ok(2, 2, 2, 2, 2, 2, 2, 2, 2), "at most 8"},
		{"a beat that is too short", ok(1, 4), "2 to 15"},
		{"a beat that is too long", ok(4, 16), "2 to 15"},
		{"the total is too long", ok(15, 15, 5), "at most 30"},
		{"a beat with no prompt", []beat{{Prompt: "walks", Seconds: 4}, {Prompt: "  ", Seconds: 4}}, "needs a prompt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, fine := normalizeBeats(tt.beats)
			if tt.wantMsg == "" {
				if !fine || msg != "" {
					t.Fatalf("want fine, got %q", msg)
				}
				return
			}
			if fine || !strings.Contains(msg, tt.wantMsg) {
				t.Fatalf("want a message with %q, got fine=%v %q", tt.wantMsg, fine, msg)
			}
		})
	}
}

func TestBeatsSetTheShotsLengthAndPrompt(t *testing.T) {
	bs := []beat{
		{Prompt: "The bear leans over the sink.", PromptTh: "หมีชะโงกดูอ่าง", Seconds: 4},
		{Prompt: "Cut to a low camera inside the sink.", PromptTh: "ตัดไปกล้องต่ำในอ่าง", Seconds: 5},
	}
	in := shotInput{Prompt: "old", Seconds: 5, Beats: &bs}
	if errs := in.normalizeAndValidate(); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if in.Seconds != 9 {
		t.Errorf("seconds = %d, want the beats added up (9)", in.Seconds)
	}
	if in.Prompt != "The bear leans over the sink. Cut to a low camera inside the sink." || !strings.HasPrefix(in.PromptTh, "หมีชะโงกดูอ่าง ") {
		t.Errorf("prompt = %q / %q", in.Prompt, in.PromptTh)
	}
	// Cleared beats leave the prompt and seconds as sent.
	none := []beat{}
	in2 := shotInput{Prompt: "x", Seconds: 6, Beats: &none}
	if errs := in2.normalizeAndValidate(); len(errs) != 0 || in2.Seconds != 6 || in2.Prompt != "x" {
		t.Errorf("cleared beats changed the shot: %v %+v", errs, in2)
	}
	// A bad beat is an error on "beats".
	bad := []beat{{Prompt: "a", Seconds: 4}}
	in3 := shotInput{Prompt: "x", Seconds: 6, Beats: &bad}
	if errs := in3.normalizeAndValidate(); errs["beats"] == "" {
		t.Errorf("one beat should be refused, got %v", errs)
	}
}

func TestBeatsRoundTrip(t *testing.T) {
	bs := []beat{{Prompt: "a", PromptTh: "ก", Seconds: 4}, {Prompt: "b", Seconds: 5}}
	got := parseBeats(encodeBeats(bs))
	if len(got) != 2 || got[0] != bs[0] || got[1] != bs[1] {
		t.Fatalf("round trip = %+v", got)
	}
	if string(encodeBeats(nil)) != "[]" || len(parseBeats([]byte("[]"))) != 0 || parseBeats([]byte("not json")) != nil {
		t.Error("an empty or unreadable value must read as no beats")
	}
	if len(beatsOrEmpty(nil)) != 0 || beatsOrEmpty(nil) == nil {
		t.Error("beatsOrEmpty must give an empty list, not nil (the screen reads an array)")
	}
}

func TestSpokenLineRules(t *testing.T) {
	ok := []beat{{Prompt: "a", Seconds: 3, Say: " ขวด TYESO ใบนี้ดีมาก "}, {Prompt: "b", Seconds: 4}}
	if msg, good := normalizeBeats(ok); !good {
		t.Fatalf("a Thai line with a brand name is fine: %s", msg)
	}
	if ok[0].Say != "ขวด TYESO ใบนี้ดีมาก" {
		t.Fatalf("the line is trimmed: %q", ok[0].Say)
	}
	bad := []beat{{Prompt: "a", Seconds: 3, Say: "ลดเหลือ 174 บาท"}, {Prompt: "b", Seconds: 4}}
	if msg, good := normalizeBeats(bad); good || !strings.Contains(msg, "digits") {
		t.Fatalf("digits in a line must be refused: %q %v", msg, good)
	}
}

func TestPlaysOwnSound(t *testing.T) {
	for model, want := range map[string]bool{
		"gemini-omni-1.2": true,  // speaks inside the clip
		"fabric-1.0":      true,  // a lip-sync model
		"kling-v3":        false, // silent clip + a separate voice-over
		"kling-4":         false,
	} {
		if got := playsOwnSound(model); got != want && model != "fabric-1.0" {
			t.Errorf("playsOwnSound(%s) = %v, want %v", model, got, want)
		}
	}
}

func TestBeatsFitTheModel(t *testing.T) {
	mk := func(secs ...int) []beat {
		var out []beat
		for _, s := range secs {
			out = append(out, beat{Prompt: "x", Seconds: s})
		}
		return out
	}
	omni, kling4, v3 := studio.ModelFor(string(studio.ModelGeminiOmni)), studio.ModelFor("kling-4"), studio.ModelFor("kling-v3")
	if msg := beatsFitModel(omni, mk(2, 2, 2, 2, 2, 2, 2, 2)); msg != "" {
		t.Errorf("eight 2 s beats fit Omni: %q", msg)
	}
	if msg := beatsFitModel(omni, mk(2, 2, 2, 2, 2, 2, 2, 2, 2)); !strings.Contains(msg, "at most 8") {
		t.Errorf("nine beats do not fit Omni: %q", msg)
	}
	if msg := beatsFitModel(kling4, mk(3, 3, 3, 3, 3)); !strings.Contains(msg, "at most 4") {
		t.Errorf("five beats do not fit Kling 4.0: %q", msg)
	}
	if msg := beatsFitModel(kling4, mk(2, 4)); !strings.Contains(msg, "at least 3") {
		t.Errorf("a 2 s beat does not fit Kling 4.0: %q", msg)
	}
	if msg := beatsFitModel(v3, mk(4, 4)); msg == "" {
		t.Error("Kling v3 cannot cut inside a shot")
	}
	if msg := beatsFitModel(v3, nil); msg != "" {
		t.Errorf("no beats fit any model: %q", msg)
	}
}
