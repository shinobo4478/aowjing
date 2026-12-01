package generate

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOmniPromptNamesPicturesAndWritesTimecodes(t *testing.T) {
	req := Request{
		References: []Reference{
			{Label: `"Mali", the lead character`}, {Label: `"Mali", the lead character`},
			{Label: `"Bottle", the product`},
		},
		Beats: []Beat{
			{Prompt: "She holds up the bottle to the camera.", Seconds: 3, Say: "ทุกคน ขวดนี้ดีมาก"},
			{Prompt: "She turns the bottle to show the lid.", Seconds: 4},
		},
	}
	got := OmniPrompt(req)
	for _, want := range []string{
		"Image 1 is the first frame of the clip.",
		`Images 2-3 show "Mali", the lead character.`,
		`Image 4 shows "Bottle", the product.`,
		"[0-3s] She holds up the bottle to the camera. The person says in Thai: \"ทุกคน ขวดนี้ดีมาก\"",
		"[3-7s] She turns the bottle to show the lid.",
		"no cut inside a part",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt lacks %q:\n%s", want, got)
		}
	}
	// No beats, no references: just the prompt (plus the line).
	plain := OmniPrompt(Request{Prompt: "A cat walks.", Say: "สวัสดี"})
	if !strings.HasPrefix(plain, "Image 1 is the first frame of the clip.") || !strings.Contains(plain, "A cat walks. The person says in Thai: \"สวัสดี\"") || strings.Contains(plain, "exactly like") {
		t.Errorf("plain prompt: %s", plain)
	}
}

func TestOmniGenerateAgainstAFakeGoogle(t *testing.T) {
	video := []byte("not really an mp4")
	var polls atomic.Int32
	var seen map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "k" {
			http.Error(w, `{"error":{"message":"bad key"}}`, 403)
			return
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/v1beta/interactions":
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &seen)
			_, _ = io.WriteString(w, `{"id":"abc","status":"in_progress"}`)
		case r.Method == "GET" && r.URL.Path == "/v1beta/interactions/abc":
			if polls.Add(1) < 2 {
				_, _ = io.WriteString(w, `{"id":"abc","status":"in_progress"}`)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "abc", "status": "completed",
				"steps": []any{map[string]any{"content": []any{map[string]any{"type": "video", "data": base64.StdEncoding.EncodeToString(video)}}}},
				"usage": map[string]any{
					"total_input_tokens":        1000,
					"output_tokens_by_modality": []any{map[string]any{"modality": "VIDEO", "tokens": 57920}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	g := NewGeminiOmniGenerator("k", OmniSpec{Model: "gemini-omni-1.2-flash", AspectRatio: "9:16", Resolution: "720p"})
	g.base, g.every = srv.URL, time.Millisecond
	pic := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString([]byte("jpeg"))
	res, err := g.Generate(context.Background(), Request{
		Prompt: "A cat walks.", ImageURL: pic, Seconds: 10,
		References: []Reference{{Data: []byte("ref"), Mime: "image/png", Label: "the lead character"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Data) != string(video) || res.Kind != "video" || res.RequestID != "abc" || res.Output != "" {
		t.Fatalf("result: %+v", res)
	}
	// 57,920 video tokens x $12/M + 1,000 input x $1.50/M = 0.69504 + 0.0015
	if res.CostUSD < 0.696 || res.CostUSD > 0.697 {
		t.Fatalf("cost = %v", res.CostUSD)
	}
	rf := seen["response_format"].(map[string]any)
	if rf["type"] != "video" || rf["duration"] != "10s" || rf["aspect_ratio"] != "9:16" || rf["resolution"] != "720p" || seen["background"] != true {
		t.Fatalf("response_format: %v", rf)
	}
	in := seen["input"].([]any)
	if len(in) != 3 || in[0].(map[string]any)["type"] != "image" || in[1].(map[string]any)["mime_type"] != "image/png" || in[2].(map[string]any)["type"] != "text" {
		t.Fatalf("input order: %v", in)
	}
}

func TestOmniErrorsAreReadable(t *testing.T) {
	g := NewGeminiOmniGenerator("", OmniSpec{})
	if _, err := g.Generate(context.Background(), Request{ImageURL: "x"}); err == nil || !strings.Contains(err.Error(), "Settings") {
		t.Fatalf("no key: %v", err)
	}
	for status, want := range map[int]string{429: "prepaid", 403: "key", 400: "refused the request"} {
		if err := omniError(status, []byte(`{"error":{"message":"m"}}`)); !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", status, err)
		}
	}
	// A finished interaction with no video is an error, with Google's text when there is one.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			_, _ = io.WriteString(w, `{"id":"z"}`)
			return
		}
		_, _ = io.WriteString(w, `{"status":"completed","steps":[{"content":[{"type":"text","text":"I cannot make that."}]}]}`)
	}))
	defer srv.Close()
	g = NewGeminiOmniGenerator("k", OmniSpec{Model: "m"})
	g.base, g.every = srv.URL, time.Millisecond
	_, err := g.Generate(context.Background(), Request{ImageURL: "data:image/png;base64,AAAA"})
	if err == nil || !strings.Contains(err.Error(), "I cannot make that") {
		t.Fatalf("refusal: %v", err)
	}
}

func TestOmniCostFallsBackToTheEstimate(t *testing.T) {
	// No usage at all: 10 s x 5,792 tokens x $12/M.
	if c := omniCost(nil, 10); c < 0.695 || c > 0.696 {
		t.Fatalf("fallback cost = %v", c)
	}
	// The map shape.
	if c := omniCost(map[string]any{"output_tokens_by_modality": map[string]any{"VIDEO": 10000.0}}, 10); c != 0.12 {
		t.Fatalf("map shape cost = %v", c)
	}
}
