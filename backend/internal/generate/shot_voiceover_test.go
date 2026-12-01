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

func TestOmniPromptVoiceoverWithBeats(t *testing.T) {
	p := OmniPrompt(Request{
		Beats:     []Beat{{Prompt: "A stomach.", Seconds: 3}, {Prompt: "Hard cut to a close view.", Seconds: 3}},
		Say:       "กระเพาะย่อยอาหาร",
		Voiceover: true,
	})
	if !strings.Contains(p, "[0-3s]") || !strings.Contains(p, "[3-6s]") || !strings.Contains(p, "unseen narrator") {
		t.Errorf("timed beats plus a narrator over the whole clip: %q", p)
	}
	if strings.Contains(OmniPrompt(Request{Beats: []Beat{{Prompt: "A.", Seconds: 3}, {Prompt: "B.", Seconds: 3}}, Say: "สวัสดี"}), "unseen narrator") {
		t.Error("a line that is not a voice-over is not read by a narrator")
	}
}
