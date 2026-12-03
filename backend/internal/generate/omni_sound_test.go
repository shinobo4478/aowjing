package generate

import (
	"strings"
	"testing"
)

// TestOmniSound: every Omni prompt ends with what the clip should sound like; no music unless the video asks for it.
func TestOmniSound(t *testing.T) {
	for _, c := range []struct {
		name string
		req  Request
		want []string
		not  []string
	}{
		{"default", Request{}, []string{"only the natural sounds of what is seen", "No music"}, []string{"room tone", "Soft background music"}},
		{"narrator", Request{Voiceover: true}, []string{"narrator's voice, only a faint, quiet room tone", "No music"}, nil},
		{"place", Request{Sound: "A busy Thai market, steady murmur.", Voiceover: true}, []string{"Sound: A busy Thai market, steady murmur. Keep this ambience steady", "No music"}, []string{"room tone", ".."}},
		{"music", Request{Music: true}, []string{"Soft background music"}, []string{"No music"}},
	} {
		got := OmniSound(c.req)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", c.name, got, w)
			}
		}
		for _, w := range c.not {
			if strings.Contains(got, w) {
				t.Errorf("%s: %q should not hold %q", c.name, got, w)
			}
		}
	}
}

// TestOmniPromptEndsWithSound: both kinds of shot (ordinary, told as beats) end with the sound paragraph.
func TestOmniPromptEndsWithSound(t *testing.T) {
	sound := Request{Sound: "A quiet bedroom."}
	ordinary := sound
	ordinary.Prompt = "The cat yawns."
	beats := sound
	beats.Beats = []Beat{{Prompt: "a", Seconds: 3}, {Prompt: "b", Seconds: 3}}
	for name, req := range map[string]Request{"ordinary": ordinary, "beats": beats} {
		p := OmniPrompt(req)
		if !strings.HasSuffix(p, "\n\n"+OmniSound(req)) {
			t.Errorf("%s: prompt does not end with the sound paragraph:\n%s", name, p)
		}
	}
}
