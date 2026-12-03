package scriptwriter

import (
	"context"
	"strings"
	"testing"
)

// fitReq is the owner's Earth explainer: shot 1 shows a clock and never the Earth, shot 2 is told as two beats, and
// the cast is the Earth (no call name) and a clock prop that already has one.
func fitReq() FitCastRequest {
	return FitCastRequest{
		Idea:  "เล่าเรื่องกำเนิดของมนุษย์ เมื่อเทียบกับอายุของโลกนับเป็นหนึ่งวัน",
		Scene: "A plain flat pastel dark-blue background, soft even light.",
		Brief: Brief{VideoStyle: "2d", Cast: []CastNote{
			{Role: "hero", Name: "โลก"},
			{Role: "prop", Name: "นาฬิกา", Call: "the day clock"},
			{Role: "style", Name: "Look"},
		}},
		Shots: []FitShot{
			{PicturePrompt: "A circular clock face fills most of the frame.", PicturePromptTh: "หน้าปัดนาฬิกาเต็มเฟรม", MotionPrompt: "The hands sweep. Static camera, no zoom.", MotionPromptTh: "เข็มหมุน", NarrationTh: "ถ้าอัดอายุของโลกเหลือหนึ่งวัน", Seconds: 10},
			{PicturePrompt: "A tiny human icon.", PicturePromptTh: "ไอคอนมนุษย์", Beats: []FitBeat{{Prompt: "It grows.", PromptTh: "ขยาย"}, {Prompt: "Hard cut to the clock.", PromptTh: "ตัดไปนาฬิกา"}}, Seconds: 8},
			{PicturePrompt: "The day clock at midnight.", PicturePromptTh: "นาฬิกาตอนเที่ยงคืน", EndPicturePrompt: "Only the hands move.", EndPicturePromptTh: "เข็มขยับ", MotionPrompt: "The hands tick. Static camera, no zoom.", MotionPromptTh: "เข็มเดิน", Seconds: 5},
		},
	}
}

const goodFit = `{"callNames":[{"name":"โลก","call":"the Earth"}],"shots":[
{"cast":["โลก","นาฬิกา"],"rewrite":true,"picturePrompt":"The Earth sits in the centre of the day clock's face, filling half of it.","picturePromptTh":"โลกอยู่กลางหน้าปัดนาฬิกา","endPicturePrompt":"ignored","endPicturePromptTh":"ไม่ใช้","motionPrompt":"The hands sweep around the Earth. Static camera, no zoom.","motionPromptTh":"เข็มหมุนรอบโลก","beats":[]},
{"cast":["Stranger"],"rewrite":true,"picturePrompt":"A tiny human icon stands on the Earth with the text \"มนุษย์\" above it.","picturePromptTh":"ไอคอนมนุษย์บนโลก มีคำว่า \"มนุษย์\"","beats":[{"motionPrompt":"The icon grows on the Earth.","motionPromptTh":"ไอคอนขยายบนโลก"},{"motionPrompt":"Hard cut to the day clock.","motionPromptTh":"ตัดไปนาฬิกา"}]},
{"cast":["นาฬิกา"],"rewrite":false}]}`

func TestParseCastFit(t *testing.T) {
	r := fitReq()
	fit, err := parseCastFit(goodFit, r)
	if err != nil {
		t.Fatal(err)
	}
	if fit.CallNames["โลก"] != "the Earth" || len(fit.CallNames) != 1 {
		t.Errorf("call names: %v", fit.CallNames)
	}
	s1 := fit.Shots[0]
	if !s1.Rewritten || !strings.Contains(s1.PicturePrompt, "The Earth") || s1.EndPicturePrompt != "" || len(s1.Cast) != 2 {
		t.Errorf("shot 1 (no end picture now, so none kept): %+v", s1)
	}
	s2 := fit.Shots[1]
	if len(s2.Beats) != 2 || s2.MotionPrompt != "" || len(s2.Cast) != 0 {
		t.Errorf("shot 2 (beats; the stranger dropped; quoted Thai allowed in the picture): %+v", s2)
	}
	if fit.Shots[2].Rewritten || len(fit.Shots[2].Cast) != 1 {
		t.Errorf("shot 3 is kept, only its cast counts: %+v", fit.Shots[2])
	}
}

func TestParseCastFitRefusals(t *testing.T) {
	r := fitReq()
	for name, raw := range map[string]string{
		"no call name for the Earth":      strings.Replace(goodFit, `{"name":"โลก","call":"the Earth"}`, ``, 1),
		"the call name of another":        strings.Replace(goodFit, `"call":"the Earth"`, `"call":"The Day Clock"`, 1),
		"Thai letters in a call name":     strings.Replace(goodFit, `"call":"the Earth"`, `"call":"the โลก"`, 1),
		"one beat missing":                strings.Replace(goodFit, `,{"motionPrompt":"Hard cut to the day clock.","motionPromptTh":"ตัดไปนาฬิกา"}`, ``, 1),
		"Thai in a motion":                strings.Replace(goodFit, `"motionPrompt":"The hands sweep around the Earth.`, `"motionPrompt":"เข็มหมุน The hands sweep around the Earth.`, 1),
		"Thai outside quotes":             strings.Replace(goodFit, `A tiny human icon stands`, `มนุษย์ stands`, 1),
		"a shot without a cast list":      strings.Replace(goodFit, `{"cast":["นาฬิกา"],"rewrite":false}`, `{"rewrite":false}`, 1),
		"a missing end picture on shot 3": strings.Replace(goodFit, `{"cast":["นาฬิกา"],"rewrite":false}`, `{"cast":[],"rewrite":true,"picturePrompt":"The day clock.","picturePromptTh":"นาฬิกา","motionPrompt":"Tick.","motionPromptTh":"เดิน"}`, 1),
		"too few shots": strings.Replace(goodFit, `,
{"cast":["นาฬิกา"],"rewrite":false}`, ``, 1),
	} {
		if _, err := parseCastFit(raw, r); err == nil {
			t.Errorf("%s: must be refused", name)
		}
	}
}

func TestFitCastPromptAndSystem(t *testing.T) {
	r := fitReq()
	p := fitCastPrompt(r)
	for _, want := range []string{"Fit the shots to the cast.", "Shot 2 (8 s, 2 beats)", "beat 2 motion: Hard cut", "narration (Thai, not yours to change)", `"นาฬิกา"`, `call name in the English fields: "the day clock"`, "There are 3 shot(s)"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt is missing %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, `"Look"`) {
		t.Error("the style frame is not part of the story")
	}
	sys := fitCastSystem(Brief{NameCast: true, Cast: r.Brief.Cast})
	if !strings.Contains(sys, "FIT the existing shots") || strings.Contains(sys, "CALL NAMES TO GIVE") {
		t.Error("the fit asks for call names itself, not with the draft's rule")
	}
}

func TestDraftCallNameRules(t *testing.T) {
	unnamed := []CastNote{{Role: "hero", Name: "โลก"}}
	if !strings.Contains(systemFor(Brief{NameCast: true, Cast: unnamed}), "CALL NAMES TO GIVE") {
		t.Error("a draft with an unnamed member must ask for call names")
	}
	if strings.Contains(systemFor(Brief{NameCast: true, Cast: []CastNote{{Role: "hero", Name: "โลก", Call: "the Earth"}}}), "CALL NAMES TO GIVE") {
		t.Error("no call names to give when every member has one")
	}
	if strings.Contains(systemFor(Brief{Cast: unnamed}), "CALL NAMES TO GIVE") {
		t.Error("only a draft (NameCast) asks for call names")
	}
	d, err := parse(`{"title":"t","scene":"A room.","sceneTh":"ห้อง","callNames":[{"name":" โลก ","call":" the Earth "},{"name":"x","call":""}],"shots":[{"picturePrompt":"The Earth.","picturePromptTh":"โลก","endPicturePrompt":"","endPicturePromptTh":"","motionPrompt":"It turns. Static camera, no zoom.","motionPromptTh":"หมุน"}]}`, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if d.CallNames["โลก"] != "the Earth" || len(d.CallNames) != 1 {
		t.Errorf("draft call names: %v", d.CallNames)
	}
}

// TestFakeModelFitsTheCast: the local-dev model answers a fit the parser accepts, beats included.
func TestFakeModelFitsTheCast(t *testing.T) {
	r := fitReq()
	r.Shots[0], r.Shots[1] = r.Shots[1], r.Shots[0] // shot 1 told as beats
	fit, err := fitCastFrom(context.Background(), fakeLLM{}, "fake", r)
	if err != nil {
		t.Fatal(err)
	}
	if fit.CallNames["โลก"] == "" || !fit.Shots[0].Rewritten || len(fit.Shots[0].Beats) != 2 || fit.Shots[1].Rewritten {
		t.Errorf("fake fit: %+v", fit)
	}
}
