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
