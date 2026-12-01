package scriptwriter

import (
	"strings"
	"testing"
)

// The picture of an explainer shot must illustrate its narration (found on a
// Voyager draft: "leaves Earth" came back as a ringed planet, a gravity swing
// as a balance). Keep the rules that prevent it in the prompt.
func TestExplainerPicturesFollowTheNarration(t *testing.T) {
	if !strings.Contains(explainerRules, "THE PICTURE ILLUSTRATES THE NARRATION") {
		t.Error("explainer rules lost the rule that the picture shows what the narration names")
	}
	if !strings.Contains(flatRules, "never use a balance as a general symbol") {
		t.Error("flat rules lost the limit on the balance symbol")
	}
}

func TestExplainerPictureCompositionRules(t *testing.T) {
	for _, want := range []string{"DRAW ONLY WHAT THIS SHOT'S NARRATION NAMES", "COMPOSITION FOR A TALL FRAME"} {
		if !strings.Contains(explainerRules, want) {
			t.Errorf("explainer rules lost %q", want)
		}
	}
	if !strings.Contains(flatRules, `no framing word either ("wide shot"`) {
		t.Error("flat scene rule lost the ban on framing words")
	}
}

// An explainer shot never chains: an end picture would make the next shot start
// from it instead of from its own picture prompt.
func TestExplainerDropsEndPictures(t *testing.T) {
	reply := `{"title":"t","scene":"A plain room.","shots":[` +
		`{"picturePrompt":"p1","endPicturePrompt":"Only the craft moves.","motionPrompt":"m. Static camera, no zoom.","narrationTh":"การนอนหลับช่วยให้ร่างกายฟื้นตัว"},` +
		`{"picturePrompt":"p2","motionPrompt":"m. Static camera, no zoom.","narrationTh":"การนอนหลับช่วยให้ร่างกายฟื้นตัว"}]}`
	d, err := parseWith(reply, 2, 8, parseOptions{Narration: true, SecondsOptions: []int{4, 6, 8}})
	if err != nil {
		t.Fatal(err)
	}
	if d.Shots[0].EndPicturePrompt != "" {
		t.Errorf("an explainer shot kept its end picture prompt: %q", d.Shots[0].EndPicturePrompt)
	}
}
