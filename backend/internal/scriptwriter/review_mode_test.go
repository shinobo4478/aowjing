package scriptwriter

import (
	"context"
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

const reviewReply = `{"title":"T","scene":"A cafe.","sceneTh":"คาเฟ่","shots":[{"picturePrompt":"A woman holds the product up in a selfie.","motionPrompt":"","beats":[
 {"motionPrompt":"She holds it up. Handheld phone footage, slight natural shake; nothing else about the camera changes.","motionPromptTh":"ชู","seconds":3,"say":"ทุกคน ขวด TYESO ใบนี้ดีมาก"},
 {"motionPrompt":"She turns it to show the lid.","seconds":4,"say":"เก็บเย็นนานสิบหกชั่วโมง"},
 {"motionPrompt":"She smiles and sets it down.","seconds":3,"say":"ตอนนี้ลดเหลือร้อยเจ็ดสิบสี่บาท"}]}]}`

func TestReviewDraftIsOneShotWithSpokenBeats(t *testing.T) {
	d, err := parseWith(reviewReply, 1, 10, parseOptions{Review: true, MaxTotal: 15})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Shots) != 1 || len(d.Shots[0].Beats) != 3 || d.Shots[0].Seconds != 10 {
		t.Fatalf("shape: %+v", d.Shots)
	}
	if d.Shots[0].Beats[0].Say != "ทุกคน ขวด TYESO ใบนี้ดีมาก" || d.Shots[0].EndPicturePrompt != "" {
		t.Fatalf("beats: %+v", d.Shots[0])
	}
	if !strings.Contains(d.Shots[0].MotionPrompt, "She holds it up.") {
		t.Fatalf("the shot's own prompt is the beats joined: %q", d.Shots[0].MotionPrompt)
	}
}

func TestReviewDraftRefusals(t *testing.T) {
	opt := parseOptions{Review: true, MaxTotal: 15}
	cases := map[string]string{
		"digit in a line":   strings.Replace(reviewReply, "ร้อยเจ็ดสิบสี่บาท", "174 บาท", 1),
		"empty line":        strings.Replace(reviewReply, `"say":"เก็บเย็นนานสิบหกชั่วโมง"`, `"say":""`, 1),
		"line without Thai": strings.Replace(reviewReply, "เก็บเย็นนานสิบหกชั่วโมง", "keeps cold", 1),
		"too long in all":   strings.Replace(reviewReply, `"seconds":4`, `"seconds":14`, 1),
		"no beats":          `{"title":"T","scene":"A cafe.","shots":[{"picturePrompt":"p","motionPrompt":"m"}]}`,
	}
	for name, raw := range cases {
		if _, err := parseWith(raw, 1, 10, opt); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}
}

func TestReviewAndHandheldRulesReachTheModel(t *testing.T) {
	sys := systemFor(Brief{Mode: ModeReview, Camera: studio.CameraHandheld, MultiPrompt: true, VideoStyle: "realistic"})
	for _, want := range []string{"PRODUCT REVIEW IN ONE CLIP", "handheld phone look", "Handheld phone footage, slight natural shake"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
	if strings.Contains(sys, "BEATS (this video's model can cut between views INSIDE one clip)") {
		t.Error("the Kling beats rules (a later beat starts with Cut to) must not be added to a review")
	}
	if strings.Contains(systemFor(Brief{Mode: ModeGeneral, Camera: studio.CameraGentle}), "handheld phone look") {
		t.Error("handheld rules only for a handheld video")
	}
	if !studio.ValidCamera("handheld") || !ValidMode("review") {
		t.Error("handheld and review must be valid")
	}
}

func TestReviewBriefNeedsOneShotAndAProduct(t *testing.T) {
	b := Brief{Topic: "รีวิวขวดน้ำ", Shots: 3, Seconds: 10, Mode: ModeReview}
	errs := b.Validate()
	if errs["shots"] == "" || errs["productId"] == "" {
		t.Fatalf("errors: %v", errs)
	}
	b = Brief{Topic: "รีวิวขวดน้ำ", Shots: 1, Seconds: 10, Mode: ModeReview, Product: &ProductNote{Name: "x", PriceTHB: 174}}
	if errs := b.Validate(); len(errs) != 0 {
		t.Fatalf("a good review brief: %v", errs)
	}
	if p := userProductBlock(b.Product); !strings.Contains(p, "174 baht") {
		t.Errorf("the catalog price must reach the model: %q", p)
	}
}

func TestReviewDraftThroughTheFakeModel(t *testing.T) {
	b := Brief{Topic: "รีวิวขวดน้ำ", Shots: 1, Seconds: 10, Mode: ModeReview, MultiPrompt: true, MaxSeconds: 15, Product: &ProductNote{Name: "x"}}
	d, err := draftFrom(context.Background(), fakeLLM{}, "m", b)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Shots) != 1 || d.Shots[0].Seconds != 10 || d.Shots[0].Beats[2].Say == "" {
		t.Fatalf("fake review: %+v", d.Shots)
	}
}
