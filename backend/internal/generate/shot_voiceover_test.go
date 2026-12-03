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

func TestVoiceoverSaysTheWordsOnceAndNothingElse(t *testing.T) {
	for _, req := range []Request{
		{Prompt: "A clock.", Say: "สวัสดีครับ", Voiceover: true},
		{Beats: []Beat{{Prompt: "A.", Seconds: 3}, {Prompt: "B.", Seconds: 3}}, Say: "สวัสดีครับ", Voiceover: true},
	} {
		p := OmniPrompt(req)
		for _, want := range []string{"\"สวัสดีครับ\"", "exactly these words once", "nothing else", "no one speaks again"} {
			if !strings.Contains(p, want) {
				t.Errorf("voice-over prompt lacks %q: %q", want, p)
			}
		}
		if strings.Index(p, "no one speaks again") > strings.Index(p, "Sound: ") {
			t.Errorf("the voice-over sentence must come before the sound paragraph: %q", p)
		}
	}
	if p := OmniPrompt(Request{Prompt: "A.", Say: "สวัสดี"}); strings.Contains(p, "exactly these words once") {
		t.Errorf("a person's line is not a voice-over: %q", p)
	}
}
