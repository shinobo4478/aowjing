package scriptwriter

import (
	"context"
	"strings"
	"testing"
)

// The owner's one-day Earth clock: ONE shot of 15 s on Omni came back as only the hook (64 characters, a 7 s clip).
const hookOnly = "ถ้าอายุของโลกเท่ากับหนึ่งวันเต็ม มนุษย์เราจะปรากฏขึ้นมาตอนไหนกัน"

func oneShotBrief() Brief {
	opts := make([]int, 0, 13)
	for s := 3; s <= 15; s++ {
		opts = append(opts, s)
	}
	return Brief{Mode: ModeExplainer, Topic: "เล่าเรื่องกำเนิดของมนุษย์", Shots: 1, Seconds: 15, SecondsOptions: opts}
}

func TestOneShotExplainerIsToldTheWholeStory(t *testing.T) {
	b := oneShotBrief()
	sys := systemFor(b)
	if !strings.Contains(sys, "ONE SHOT: this explainer has a SINGLE shot") || !strings.Contains(sys, "Never stop at the hook") {
		t.Error("a one-shot explainer must be told to carry hook, answer and close")
	}
	if p := userPrompt(b); !strings.Contains(p, "ONE shot of at most 15 seconds") || !strings.Contains(p, "127 to 151 characters") {
		t.Errorf("the request should state the one shot and its target:\n%s", p)
	}
	b.Shots = 3
	if strings.Contains(systemFor(b), "ONE SHOT:") || strings.Contains(userPrompt(b), "ONE shot") {
		t.Error("several shots keep the usual structure")
	}
	if strings.Contains(systemFor(Brief{Shots: 1}), "ONE SHOT:") {
		t.Error("only an explainer gets the one-shot rule")
	}
}

func TestOneShotExplainerTooShortIsAskedAgain(t *testing.T) {
	full := hookOnly + " คำตอบคือเกือบเที่ยงคืน มนุษย์ปรากฏในไม่กี่วินาทีสุดท้ายของวัน เราจึงเป็นแขกที่มาถึงช้ามาก"
	llm := &scripted{replies: []string{explainerReply(hookOnly), explainerReply(full)}}
	d, err := draftFrom(context.Background(), llm, "m", oneShotBrief())
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[0].NarrationTh != full || d.Shots[0].Seconds < 12 {
		t.Errorf("the second, whole answer is kept with its length: %d s %q", d.Shots[0].Seconds, d.Shots[0].NarrationTh)
	}
	if len(llm.prompts) != 2 || !strings.Contains(llm.prompts[1], "too short for a one-shot explainer") {
		t.Errorf("the retry says why: %v", llm.prompts)
	}
	if d.CostUSD < 0.019 {
		t.Errorf("both answers are paid for: %v", d.CostUSD)
	}
}

func TestOneShotExplainerKeepsTheShortDraftWhenTheRetryFails(t *testing.T) {
	for name, second := range map[string]string{"short again": explainerReply(hookOnly), "not JSON": "sorry"} {
		llm := &scripted{replies: []string{explainerReply(hookOnly), second}}
		d, err := draftFrom(context.Background(), llm, "m", oneShotBrief())
		if err != nil || d.Shots[0].NarrationTh != hookOnly {
			t.Errorf("%s: the draft is kept, never lost: %v %+v", name, err, d)
		}
	}
}

func TestSeveralShotsWithShortNarrationAreNotAskedAgain(t *testing.T) {
	b := oneShotBrief()
	b.Shots = 2
	llm := &scripted{replies: []string{explainerReply(hookOnly, hookOnly)}}
	if _, err := draftFrom(context.Background(), llm, "m", b); err != nil || len(llm.prompts) != 1 {
		t.Errorf("several short shots are fine: %v, %d calls", err, len(llm.prompts))
	}
}

func TestOneShotExplainerKeepsTheShortDraftWhenTheRetryCallErrors(t *testing.T) {
	llm := &scripted{replies: []string{explainerReply(hookOnly)}} // the second call errors
	d, err := draftFrom(context.Background(), llm, "m", oneShotBrief())
	if err != nil || d.Shots[0].NarrationTh != hookOnly {
		t.Errorf("a provider error on the retry keeps the first draft: %v %+v", err, d)
	}
}
