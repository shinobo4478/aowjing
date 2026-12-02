package generate

import (
	"context"
	"strings"
	"testing"
)

func TestOmniFailedReadsTheErrorsList(t *testing.T) {
	raw := []byte(`{"status":"failed","steps":[{"content":[{"type":"image","data":"` + strings.Repeat("A", 5000) + `"}]}],"errors":[{"message":"There was a problem.","code":"INVALID_ARGUMENT"}]}`)
	if got := shortBody(raw); strings.Contains(got, "AAAA") || !strings.Contains(got, "INVALID_ARGUMENT") {
		t.Errorf("shortBody must drop picture data and keep the errors: %s", got)
	}
}

func TestOmniRefusesALongClipWithReferencesBeforeAskingGoogle(t *testing.T) {
	g := NewGeminiOmniGenerator("k", OmniSpec{Model: "gemini-omni-1.2-flash", BaseURL: "http://127.0.0.1:1"})
	_, err := g.Generate(context.Background(), Request{Seconds: 14, References: []Reference{{Label: "x", Data: []byte("a"), Mime: "image/png"}}})
	if err == nil || !strings.Contains(err.Error(), "10 s") {
		t.Fatalf("a 14 s clip with a reference must be refused up front: %v", err)
	}
}

func TestOmniTaskIsSentAndLiftsTheTenSecondGuard(t *testing.T) {
	spec := OmniSpec{Model: "gemini-omni-1.2-flash", AspectRatio: "9:16", Resolution: "720p"}
	ref := []Reference{{Label: "x", Data: []byte("a"), Mime: "image/png"}}
	first := Reference{Data: []byte("f"), Mime: "image/png"}
	plain := omniRequestBody(spec, Request{Seconds: 14, References: ref}, first, 14)
	if _, ok := plain["generation_config"]; ok {
		t.Fatal("no task, no generation_config")
	}
	forced := omniRequestBody(spec, Request{Seconds: 14, References: ref, Task: "reference_to_video"}, first, 14)
	cfg, _ := forced["generation_config"].(map[string]any)
	vc, _ := cfg["video_config"].(map[string]any)
	if vc["task"] != "reference_to_video" {
		t.Fatalf("generation_config = %v", forced["generation_config"])
	}
	// The up-front refusal is for the guessing mode only.
	g := NewGeminiOmniGenerator("k", OmniSpec{Model: "gemini-omni-1.2-flash", BaseURL: "http://127.0.0.1:1"})
	_, err := g.Generate(context.Background(), Request{Seconds: 14, References: ref, Task: "reference_to_video"})
	if err != nil && strings.Contains(err.Error(), "refuses a clip over") {
		t.Fatalf("a forced mode must not be refused up front: %v", err)
	}
}

func TestOmniReferencesOnlyHasNoFirstFrame(t *testing.T) {
	spec := OmniSpec{Model: "gemini-omni-1.2-flash", AspectRatio: "9:16", Resolution: "720p"}
	req := Request{
		Seconds: 5, Task: "reference_to_video", NoFirstFrame: true, Opening: "A dark blue space. A small craft beside the Earth",
		Prompt:     "The craft slides away.",
		References: []Reference{{Label: `"Craft", an object`, Data: []byte("a"), Mime: "image/png"}},
	}
	body := omniRequestBody(spec, req, Reference{}, 5)
	in := body["input"].([]any)
	if len(in) != 2 { // the one reference picture and the text
		t.Fatalf("input parts = %d, want 2 (no first frame)", len(in))
	}
	text := in[1].(map[string]any)["text"].(string)
	for _, want := range []string{"The clip opens on this scene: A dark blue space. A small craft beside the Earth.", "Image 1 shows", "never for their background", "The craft slides away."} {
		if !strings.Contains(text, want) {
			t.Errorf("prompt lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "first frame") {
		t.Errorf("no first frame in this mode:\n%s", text)
	}
	// Nothing to send: refused before asking Google.
	g := NewGeminiOmniGenerator("k", OmniSpec{Model: "gemini-omni-1.2-flash", BaseURL: "http://127.0.0.1:1"})
	if _, err := g.Generate(context.Background(), Request{Seconds: 5, NoFirstFrame: true, Task: "reference_to_video"}); err == nil || !strings.Contains(err.Error(), "at least one cast member") {
		t.Fatalf("a references-only clip with no reference must be refused: %v", err)
	}
}
