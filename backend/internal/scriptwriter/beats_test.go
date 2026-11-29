package scriptwriter

import (
	"strings"
	"testing"
)

const beatsReply = `{"title":"t","scene":"A bathroom at night.","sceneTh":"ห้องน้ำตอนกลางคืน","shots":[
 {"picturePrompt":"The bear stands at the sink.","picturePromptTh":"หมียืนที่อ่าง","endPicturePrompt":"Only the pose changes.","motionPrompt":"","beats":[
   {"motionPrompt":"The bear leans over the sink. Static camera, no zoom.","motionPromptTh":"หมีชะโงกดูอ่าง","seconds":4},
   {"motionPrompt":"Cut to a low camera inside the sink looking up at the bear's face.","motionPromptTh":"ตัดไปกล้องต่ำในอ่าง","seconds":4}]},
 {"picturePrompt":"The bear brushes.","motionPrompt":"The bear brushes slowly. Static camera, no zoom."}]}`

func TestParseBeats(t *testing.T) {
	d, err := parseWith(beatsReply, 2, 5, parseOptions{MultiPrompt: true})
	if err != nil {
		t.Fatal(err)
	}
	s := d.Shots[0]
	if len(s.Beats) != 2 || s.Seconds != 8 {
		t.Fatalf("beats = %+v seconds = %d", s.Beats, s.Seconds)
	}
	if !strings.HasPrefix(s.MotionPrompt, "The bear leans over the sink.") || !strings.Contains(s.MotionPrompt, "Cut to a low camera") {
		t.Errorf("motion prompt = %q", s.MotionPrompt)
	}
	if !strings.Contains(s.MotionPromptTh, "ตัดไปกล้องต่ำในอ่าง") {
		t.Errorf("thai = %q", s.MotionPromptTh)
	}
	if s.EndPicturePrompt != "" {
		t.Errorf("a clip that cuts has no end picture, got %q", s.EndPicturePrompt)
	}
	if len(d.Shots[1].Beats) != 0 || d.Shots[1].Seconds != 5 {
		t.Errorf("an ordinary shot kept its length: %+v", d.Shots[1])
	}
}

func TestBeatsAreIgnoredForModelsThatCannotCut(t *testing.T) {
	// Without MultiPrompt the beats are not read; a shot with an empty motionPrompt is then a bad draft.
	if _, err := parseWith(beatsReply, 2, 5, parseOptions{}); err == nil {
		t.Fatal("beats must not be accepted when the model cannot cut")
	}
}

func TestBadBeatsAreRefusedWithAReason(t *testing.T) {
	cases := map[string]string{
		"one beat":    `{"title":"t","scene":"A bathroom.","shots":[{"picturePrompt":"The bear stands.","motionPrompt":"","beats":[{"motionPrompt":"The bear leans.","seconds":4}]},{"picturePrompt":"b","motionPrompt":"c"}]}`,
		"thai prompt": strings.Replace(beatsReply, "The bear leans over the sink. Static camera, no zoom.", "หมีชะโงกดูอ่าง", 1),
		"too short":   strings.Replace(beatsReply, `"seconds":4}]}`, `"seconds":1}]}`, 1),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseWith(raw, 2, 5, parseOptions{MultiPrompt: true}); err == nil {
				t.Fatal("expected the beats to be refused")
			}
		})
	}
}

func TestMultiPromptRulesOnlyForModelsThatCanCut(t *testing.T) {
	if strings.Contains(systemFor(Brief{Topic: "x"}), "BEATS (this video's model") {
		t.Error("beats rules must not be offered to a model that cannot cut")
	}
	got := systemFor(Brief{Topic: "x", MultiPrompt: true})
	if !strings.Contains(got, "BEATS (this video's model") || !strings.Contains(got, "REPLACES the rule above") {
		t.Error("beats rules missing for a model that can cut")
	}
	if strings.Contains(systemFor(Brief{Topic: "x", MultiPrompt: true, Mode: ModeExplainer}), "BEATS (this video's model") {
		t.Error("an explainer is timed by its narration: no beats")
	}
}
