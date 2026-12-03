package scriptwriter

import (
	"strings"
	"testing"
)

// TestSceneSoundParse: the sound of the place is kept when it is good and dropped (never a failed draft) when its
// English holds Thai letters.
func TestSceneSoundParse(t *testing.T) {
	const shot = `"shots":[{"picturePrompt":"A cat on a rug.","picturePromptTh":"แมวบนพรม","endPicturePrompt":"","endPicturePromptTh":"","motionPrompt":"The cat yawns. Static camera, no zoom.","motionPromptTh":"แมวหาว"}]}`
	d, err := parse(`{"title":"t","scene":"A room.","sceneTh":"ห้อง","sceneSound":"A quiet room, a soft fan hum.","sceneSoundTh":"ห้องเงียบ เสียงพัดลมเบาๆ",`+shot, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if d.SceneSound != "A quiet room, a soft fan hum." || d.SceneSoundTh != "ห้องเงียบ เสียงพัดลมเบาๆ" {
		t.Errorf("sound not kept: %q / %q", d.SceneSound, d.SceneSoundTh)
	}
	d, err = parse(`{"title":"t","scene":"A room.","sceneTh":"ห้อง","sceneSound":"ห้องเงียบ","sceneSoundTh":"ห้องเงียบ",`+shot, 1, 5)
	if err != nil {
		t.Fatalf("a bad sound must not fail the draft: %v", err)
	}
	if d.SceneSound != "" || d.SceneSoundTh != "" {
		t.Errorf("a sound with Thai in the English must be dropped: %q / %q", d.SceneSound, d.SceneSoundTh)
	}
}

// TestSoundRulesOnlyForAModelThatMakesSound: the writer is asked for the sound of the place only when the model makes
// its own sound (Gemini Omni).
func TestSoundRulesOnlyForAModelThatMakesSound(t *testing.T) {
	if !strings.Contains(systemFor(Brief{Sound: true}), "SOUND OF THE PLACE") {
		t.Error("a model that makes sound must get the sound rules")
	}
	if strings.Contains(systemFor(Brief{}), "SOUND OF THE PLACE") {
		t.Error("a silent model must not get the sound rules")
	}
}
