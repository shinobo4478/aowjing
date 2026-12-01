package scriptwriter

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

func TestSingleTakeIsAMode(t *testing.T) {
	if !ValidMode("singletake") {
		t.Fatal("singletake must be a valid mode")
	}
	b := Brief{Topic: "x", Shots: 2, Seconds: 15, Mode: ModeSingleTake}
	if errs := b.Validate(); errs["shots"] == "" {
		t.Errorf("a single take is one shot, got %v", errs)
	}
}

func TestSingleTakeThroughTheFakeModel(t *testing.T) {
	b := Brief{Topic: "หมาเล่นของเล่น", Shots: 1, Seconds: 15, Mode: ModeSingleTake, MultiPrompt: true, MaxSeconds: 15, MaxBeats: 8, MinBeatSeconds: 2, Speaks: true}
	d, err := draftFrom(context.Background(), fakeLLM{}, "m", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Shots) != 1 || len(d.Shots[0].Beats) != 5 || d.Shots[0].Seconds != 15 || d.Shots[0].EndPicturePrompt != "" {
		t.Fatalf("fake single take: %+v", d.Shots)
	}
	if d.Shots[0].Beats[0].Say != "" {
		t.Errorf("a line is optional in a single take")
	}
}

func TestSingleTakeBeatLimitsFollowTheModel(t *testing.T) {
	reply := func(n, secs int) string {
		var bs []string
		for i := 0; i < n; i++ {
			bs = append(bs, `{"motionPrompt":"He moves.","seconds":`+itoaT(secs)+`,"say":""}`)
		}
		return `{"title":"T","scene":"A room.","shots":[{"picturePrompt":"p","beats":[` + strings.Join(bs, ",") + `]}]}`
	}
	omni := parseOptions{SingleTake: true, Speaks: true, MaxTotal: 15, MaxBeats: 8, MinBeatSeconds: 2}
	if d, err := parseWith(reply(7, 2), 1, 14, omni); err != nil || len(d.Shots[0].Beats) != 7 {
		t.Fatalf("seven beats of 2 s are fine on Omni: %v", err)
	}
	if _, err := parseWith(reply(9, 1), 1, 9, omni); err == nil {
		t.Error("nine beats are over Omni's limit of eight")
	}
	if _, err := parseWith(reply(3, 1), 1, 3, omni); err == nil {
		t.Error("a 1 s beat is under Omni's 2 s")
	}
	// Defaults (Kling 4.0): four beats of 3 s at most.
	kling := parseOptions{SingleTake: true, MaxTotal: 30}
	if _, err := parseWith(reply(5, 3), 1, 15, kling); err == nil {
		t.Error("five beats are over the default of four")
	}
	if _, err := parseWith(reply(4, 2), 1, 8, kling); err == nil {
		t.Error("a 2 s beat is under the default 3 s")
	}
	// The whole clip may not pass the model's longest length.
	if _, err := parseWith(reply(8, 2+1), 1, 24, omni); err == nil {
		t.Error("24 s is over the 15 s of Omni")
	}
}

func TestSingleTakeLinesAreOptionalAndOnlyForSpeakingModels(t *testing.T) {
	line := `{"title":"T","scene":"A room.","shots":[{"picturePrompt":"p","beats":[{"motionPrompt":"A","seconds":3,"say":"สวัสดีทุกคน"},{"motionPrompt":"B","seconds":3,"say":""}]}]}`
	d, err := parseWith(line, 1, 6, parseOptions{SingleTake: true, Speaks: true, MaxTotal: 15})
	if err != nil || d.Shots[0].Beats[0].Say != "สวัสดีทุกคน" {
		t.Fatalf("a line is kept when the model speaks: %v %+v", err, d.Shots)
	}
	d, err = parseWith(line, 1, 6, parseOptions{SingleTake: true, MaxTotal: 15})
	if err != nil || d.Shots[0].Beats[0].Say != "" {
		t.Fatalf("a line is dropped when the model does not speak: %v %+v", err, d.Shots)
	}
	bad := strings.Replace(line, "สวัสดีทุกคน", "ราคา 99 บาท", 1)
	if _, err := parseWith(bad, 1, 6, parseOptions{SingleTake: true, Speaks: true, MaxTotal: 15}); err == nil {
		t.Error("digits in a spoken line are refused")
	}
	if _, err := parseWith(`{"title":"T","scene":"A room.","shots":[{"picturePrompt":"p","motionPrompt":"m"}]}`, 1, 6, parseOptions{SingleTake: true, MaxTotal: 15}); err == nil {
		t.Error("a single take without beats is refused")
	}
}

func TestSingleTakeSystemPromptCarriesTheModelsLimits(t *testing.T) {
	sys := systemFor(Brief{Mode: ModeSingleTake, MultiPrompt: true, MaxBeats: 8, MinBeatSeconds: 2, Speaks: true})
	for _, want := range []string{"FORMAT: SINGLE TAKE", "at most 8 beats, each at least 2 seconds", "SPOKEN LINES"} {
		if !strings.Contains(sys, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(sys, "{MAXBEATS}") || strings.Contains(sys, "{MINSEC}") {
		t.Error("a placeholder was left in the prompt")
	}
	if strings.Contains(systemFor(Brief{Mode: ModeSingleTake, MultiPrompt: true}), "SPOKEN LINES") {
		t.Error("a model that does not speak gets no spoken-line rules")
	}
	// The ordinary beats rules follow the model too, and the single take never gets them.
	gen := systemFor(Brief{MultiPrompt: true, MaxBeats: 8, MinBeatSeconds: 2})
	if !strings.Contains(gen, "two to 8 of them") || !strings.Contains(gen, "Each beat is 2 to 15 seconds") || strings.Contains(sys, "BEATS (this video's model can cut") {
		t.Error("ordinary beats rules did not take the model's limits")
	}
	if !strings.Contains(systemFor(Brief{MultiPrompt: true}), "two to 4 of them") {
		t.Error("the default limits are the cautious four")
	}
	_ = studio.DefaultMaxBeats
}

func itoaT(n int) string { return strconv.Itoa(n) }
