package scriptwriter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// singleTakeReply is a single-take draft of one shot whose beats have the given seconds and lines.
func singleTakeReply(seconds []int, lines []string) string {
	beats := make([]map[string]any, len(seconds))
	for i := range seconds {
		beats[i] = map[string]any{"motionPrompt": "A shot.", "motionPromptTh": "ช็อต", "seconds": seconds[i], "say": lines[i]}
	}
	b, _ := json.Marshal(map[string]any{"title": "T", "scene": "A room.", "shots": []any{map[string]any{"picturePrompt": "p", "beats": beats}}})
	return string(b)
}

// linesReply answers a tightening call with the given text for each id.
func linesReply(lines map[string]string) string {
	var parts []string
	for id, text := range lines {
		parts = append(parts, fmt.Sprintf(`{"id":%q,"text":%q}`, id, text))
	}
	return `{"lines":[` + strings.Join(parts, ",") + `]}`
}

var singleTakeBrief = Brief{Topic: "น้ำบนดาวอังคาร", Mode: ModeSingleTake, Shots: 1, Seconds: 15, MultiPrompt: true, Speaks: true, MaxSeconds: 15, MaxBeats: 8, MinBeatSeconds: 2}

// The owner's Mars single take (2026-12-02): 288 characters of lines in 15 s. The draft is kept, the lines are sent
// back with a budget each, and the shortened lines fit their beats; both calls are paid for.
func TestDraftTightensLinesThatDoNotFit(t *testing.T) {
	llm := &scripted{replies: []string{
		singleTakeReply([]int{3, 3, 3, 4, 2}, []string{line(36), line(53), line(62), line(77), line(60)}),
		linesReply(map[string]string{"s1b1": line(20), "s1b2": line(25), "s1b3": line(25), "s1b4": line(30), "s1b5": line(15)}),
	}}
	d, err := draftFrom(context.Background(), llm, "m", singleTakeBrief)
	if err != nil {
		t.Fatal(err)
	}
	if len(llm.prompts) != 2 || !strings.HasPrefix(llm.prompts[1], "Tighten the spoken lines.") {
		t.Fatalf("a second call must ask for shorter lines: %q", llm.prompts)
	}
	for _, want := range []string{"Line s1b2 (kind say, 3 seconds, at most 27 characters; now 53)", "Line s1b5 (kind say, 2 seconds, at most 17 characters; now 60)", "น้ำบนดาวอังคาร"} {
		if !strings.Contains(llm.prompts[1], want) {
			t.Errorf("the tightening prompt lacks %q:\n%s", want, llm.prompts[1])
		}
	}
	s := d.Shots[0]
	if s.LinesTooLong || d.Tightened != 1 || s.Seconds != 15 {
		t.Errorf("the shot must now fit, in 15 s: tooLong=%v tightened=%d seconds=%d", s.LinesTooLong, d.Tightened, s.Seconds)
	}
	for _, b := range s.Beats {
		if studio.BeatSaySeconds(b.Say) > float64(b.Seconds) {
			t.Errorf("a line still does not fit its beat: %d characters in %d s", studio.SpeechChars(b.Say), b.Seconds)
		}
	}
	if d.CostUSD < 0.019 || d.CostUSD > 0.021 {
		t.Errorf("both calls are paid for: %v", d.CostUSD)
	}
}

// A first answer that is still too long is sent back once, told which lines; an answer that never fits leaves
// the draft as written, flagged (the screen warns), never fails it.
func TestTighteningRetriesThenGivesUp(t *testing.T) {
	draft := singleTakeReply([]int{3, 3, 3, 4, 2}, []string{line(36), line(53), line(62), line(77), line(60)})
	tooLong := linesReply(map[string]string{"s1b1": line(36), "s1b2": line(50), "s1b3": line(60), "s1b4": line(70), "s1b5": line(60)})
	ok := linesReply(map[string]string{"s1b1": line(20), "s1b2": line(20), "s1b3": line(20), "s1b4": line(25), "s1b5": line(12)})

	llm := &scripted{replies: []string{draft, tooLong, ok}}
	d, err := draftFrom(context.Background(), llm, "m", singleTakeBrief)
	if err != nil {
		t.Fatal(err)
	}
	if len(llm.prompts) != 3 || !strings.Contains(llm.prompts[2], "could not be used") || !strings.Contains(llm.prompts[2], "s1b2 is 50 characters, at most 27") {
		t.Fatalf("the retry must say which lines are still too long: %q", llm.prompts[len(llm.prompts)-1])
	}
	if d.Shots[0].LinesTooLong || d.Tightened != 1 {
		t.Errorf("the second answer fits: %+v", d.Shots[0])
	}

	llm = &scripted{replies: []string{draft, tooLong, tooLong}}
	d, err = draftFrom(context.Background(), llm, "m", singleTakeBrief)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Shots[0].LinesTooLong || d.Tightened != 0 || d.Shots[0].Beats[1].Say != line(53) || len(llm.prompts) != 3 {
		t.Errorf("after two tries the draft stays as written, flagged: %+v (%d calls)", d.Shots[0], len(llm.prompts))
	}

	// The provider fails while tightening (no more replies): the paid draft is kept, flagged.
	llm = &scripted{replies: []string{draft}}
	d, err = draftFrom(context.Background(), llm, "m", singleTakeBrief)
	if err != nil || !d.Shots[0].LinesTooLong {
		t.Errorf("a failed tightening must not lose the draft: %v %+v", err, d.Shots)
	}
}

// A shortened line must still be a usable line (Thai, no digits).
func TestTightenedLinesAreChecked(t *testing.T) {
	llm := &scripted{replies: []string{
		singleTakeReply([]int{3, 3}, []string{line(60), line(10)}),
		linesReply(map[string]string{"s1b1": "ลด 50% วันนี้", "s1b2": line(10)}),
		linesReply(map[string]string{"s1b1": line(20), "s1b2": line(10)}),
	}}
	d, err := draftFrom(context.Background(), llm, "m", Brief{Mode: ModeSingleTake, Shots: 1, Seconds: 6, MultiPrompt: true, Speaks: true, MaxSeconds: 15, MaxBeats: 8, MinBeatSeconds: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(llm.prompts[2], "digits") || d.Shots[0].Beats[0].Say != line(20) {
		t.Errorf("a line with digits must be sent back: %q / %+v", llm.prompts[2], d.Shots[0].Beats)
	}
}

// A draft whose lines fit makes no extra call.
func TestNoTighteningWhenLinesFit(t *testing.T) {
	llm := &scripted{replies: []string{singleTakeReply([]int{5, 5, 5}, []string{line(20), line(30), line(20)})}}
	d, err := draftFrom(context.Background(), llm, "m", singleTakeBrief)
	if err != nil || len(llm.prompts) != 1 || d.Tightened != 0 {
		t.Errorf("lines that fit need no tightening: %v, %d calls", err, len(llm.prompts))
	}
}

// An explainer narration longer than the owner's longest shot is shortened so the shot fits it.
func TestExplainerNarrationIsTightenedToTheLongestShot(t *testing.T) {
	long := "เรื่องนี้" + strings.Repeat("ยาวมาก", 20) // 129 characters: about 12 s, the longest allowed is 8 s
	reply, _ := json.Marshal(map[string]any{"title": "T", "scene": "A plain background.", "shots": []any{
		map[string]any{"picturePrompt": "p", "motionPrompt": "m", "narrationTh": long},
		map[string]any{"picturePrompt": "p2", "motionPrompt": "m2", "narrationTh": "สั้นพอดีแล้ว"},
	}})
	llm := &scripted{replies: []string{string(reply), linesReply(map[string]string{"s1n": "เรื่องนี้" + strings.Repeat("สั้น", 12)})}}
	b := Brief{Mode: ModeExplainer, Shots: 2, Seconds: 8, SecondsOptions: []int{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}}
	d, err := draftFrom(context.Background(), llm, "m", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(llm.prompts) != 2 || !strings.Contains(llm.prompts[1], "Line s1n (kind narration, 8 seconds, at most 75 characters") || strings.Contains(llm.prompts[1], "s2n") {
		t.Fatalf("only shot 1's narration must be sent, with the 8 s budget: %q", llm.prompts)
	}
	if d.Shots[0].Seconds > 8 || d.Tightened != 1 || !strings.HasPrefix(d.Shots[0].NarrationTh, "เรื่องนี้สั้น") {
		t.Errorf("shot 1 must now fit 8 s: %+v", d.Shots[0])
	}
}

// Dev mode (AI_FAKE_FAL=1) answers a tightening call with short lines for every id.
func TestFakeLLMTightens(t *testing.T) {
	llm := &scripted{replies: []string{singleTakeReply([]int{3, 3}, []string{line(60), line(10)})}}
	d, _ := draftFrom(context.Background(), llm, "m", Brief{Mode: ModeSingleTake, Shots: 1, Seconds: 6, MultiPrompt: true, Speaks: true, MaxSeconds: 15, MaxBeats: 8, MinBeatSeconds: 2})
	items := tightenItems(d, []int{0}, 0)
	res, err := fakeLLM{}.Complete(context.Background(), generate.LLMRequest{Prompt: tightenPrompt(Brief{}, items)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := readTightened(res.Text)
	if err != nil || got["s1b1"] == "" || got["s1b2"] == "" {
		t.Errorf("the fake must answer every id: %v %v", got, err)
	}
}
