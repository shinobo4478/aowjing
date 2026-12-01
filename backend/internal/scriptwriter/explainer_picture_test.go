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
