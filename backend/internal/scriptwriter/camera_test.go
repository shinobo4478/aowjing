package scriptwriter

import (
	"strings"
	"testing"
)

func TestGentleCameraRulesFollowTheVideosSetting(t *testing.T) {
	gentle := systemFor(Brief{Topic: "x", Camera: "gentle"})
	for _, want := range []string{
		"CAMERA MOVEMENT (this video asks for gentle camera movement)",
		"Very slow, slight push-in toward the [subject]",
		`Keep "Static camera, no zoom." for: a shot that chains`,
		"Only the push-in.",
	} {
		if !strings.Contains(gentle, want) {
			t.Errorf("the gentle camera rules lost %q", want)
		}
	}
	for _, camera := range []string{"static", ""} {
		if strings.Contains(systemFor(Brief{Topic: "x", Camera: camera}), "CAMERA MOVEMENT") {
			t.Errorf("camera %q must keep the original static rule only", camera)
		}
	}
}

func TestBeatsRulesMentionThePushInOnlyWithGentleCamera(t *testing.T) {
	// The beats text itself says what a beat may do when the video asks for movement; the push-in wording
	// comes from the gentle rules, which are only present for a gentle video.
	got := systemFor(Brief{Topic: "x", MultiPrompt: true, Camera: "gentle"})
	if !strings.Contains(got, "when this video asks for gentle camera movement, its slow push-in") || !strings.Contains(got, "CAMERA MOVEMENT") {
		t.Error("a gentle video with beats must offer the push-in to each beat")
	}
	if strings.Contains(systemFor(Brief{Topic: "x", MultiPrompt: true, Camera: "static"}), "CAMERA MOVEMENT") {
		t.Error("a static video must not be offered camera movement")
	}
}
