package generate

import (
	"strings"
	"testing"
)

func TestOmniPromptVoiceover(t *testing.T) {
	p := OmniPrompt(Request{Prompt: "A diagram of a stomach.", Say: "กระเพาะย่อยอาหาร", Voiceover: true})
	if !strings.Contains(p, "unseen narrator") || strings.Contains(p, "The person says") {
		t.Errorf("a voice-over is read by an unseen narrator: %q", p)
	}
	p = OmniPrompt(Request{Prompt: "A woman.", Say: "สวัสดี"})
	if !strings.Contains(p, "The person says in Thai") {
		t.Errorf("an on-camera line is said by the person: %q", p)
	}
}
