package generate

import (
	"context"
	"encoding/json"
	"testing"
)

func TestFalPlan(t *testing.T) {
	g := NewFalVideoGenerator("key", FalVideoSpec{Wire: "kling", TextModel: "fal/text-model", ImageModel: "fal/image-model", EndPicture: true})

	tests := []struct {
		name      string
		req       Request
		wantModel string
		want      map[string]any // the JSON body fal will receive
	}{
		{
			name:      "no image uses text-to-video, prompt only",
			req:       Request{Prompt: "a cat"},
			wantModel: "fal/text-model",
			want:      map[string]any{"prompt": "a cat"},
		},
		{
			name: "an end picture is sent as end_image_url",
			req: Request{
				Prompt: "pounce", ImageURL: "https://example.com/a.jpg",
				EndImageURL: "https://example.com/b.jpg", Seconds: 4,
			},
			wantModel: "fal/image-model",
			want: map[string]any{
				"prompt":          "pounce",
				"start_image_url": "https://example.com/a.jpg",
				"end_image_url":   "https://example.com/b.jpg",
				"duration":        "4",
				"generate_audio":  false,
			},
		},
		{
			name:      "an end picture without a start picture is ignored (text-to-video)",
			req:       Request{Prompt: "a cat", EndImageURL: "https://example.com/b.jpg"},
			wantModel: "fal/text-model",
			want:      map[string]any{"prompt": "a cat"},
		},
		{
			name:      "an explicit length is sent as a string",
			req:       Request{Prompt: "slow zoom", ImageURL: "https://example.com/p.jpg", Seconds: 8},
			wantModel: "fal/image-model",
			want: map[string]any{
				"prompt":          "slow zoom",
				"start_image_url": "https://example.com/p.jpg",
				"duration":        "8",
				"generate_audio":  false,
			},
		},
		{
			name:      "image uses image-to-video, silent, duration as a string",
			req:       Request{Prompt: "slow zoom", ImageURL: "https://example.com/p.jpg"},
			wantModel: "fal/image-model",
			want: map[string]any{
				"prompt":          "slow zoom",
				"start_image_url": "https://example.com/p.jpg",
				"duration":        "5",
				"generate_audio":  false,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, input, err := g.plan(tt.req)
			if err != nil {
				t.Fatal(err)
			}
			if model != tt.wantModel {
				t.Errorf("model = %q, want %q", model, tt.wantModel)
			}
			// Compare as JSON, which is what actually goes over the wire:
			// it shows duration is a string and generate_audio a real false.
			got, _ := json.Marshal(input)
			want, _ := json.Marshal(tt.want)
			if string(got) != string(want) {
				t.Errorf("body = %s, want %s", got, want)
			}
		})
	}
}

func TestFalPlanVeo(t *testing.T) {
	full := NewFalVideoGenerator("key", FalVideoSpec{
		Wire: "veo", TextModel: "fal/veo", ImageModel: "fal/veo-i2v", FirstLastModel: "fal/veo-flf",
		EndPicture: true, DefaultSeconds: 4,
	})
	fast := NewFalVideoGenerator("key", FalVideoSpec{Wire: "veo", ImageModel: "fal/veo-fast-i2v", DefaultSeconds: 4})
	withSound := NewFalVideoGenerator("key", FalVideoSpec{Wire: "veo", ImageModel: "fal/veo-i2v", DefaultSeconds: 4, Audio: true})

	tests := []struct {
		name      string
		g         *FalVideoGenerator
		req       Request
		wantModel string
		want      map[string]any
		wantErr   bool
	}{
		{
			name:      "a picture uses image_url and a length like 4s, 9:16 at 720p, silent",
			g:         full,
			req:       Request{Prompt: "slow zoom", ImageURL: "https://example.com/p.jpg", Seconds: 6},
			wantModel: "fal/veo-i2v",
			want: map[string]any{
				"prompt": "slow zoom", "image_url": "https://example.com/p.jpg",
				"aspect_ratio": "9:16", "duration": "6s", "resolution": "720p", "generate_audio": false,
			},
		},
		{
			name:      "no length uses the model default",
			g:         full,
			req:       Request{Prompt: "x", ImageURL: "https://example.com/p.jpg"},
			wantModel: "fal/veo-i2v",
			want: map[string]any{
				"prompt": "x", "image_url": "https://example.com/p.jpg",
				"aspect_ratio": "9:16", "duration": "4s", "resolution": "720p", "generate_audio": false,
			},
		},
		{
			name:      "an end picture switches to the first-last-frame endpoint",
			g:         full,
			req:       Request{Prompt: "pounce", ImageURL: "https://example.com/a.jpg", EndImageURL: "https://example.com/b.jpg", Seconds: 8},
			wantModel: "fal/veo-flf",
			want: map[string]any{
				"prompt": "pounce", "first_frame_url": "https://example.com/a.jpg", "last_frame_url": "https://example.com/b.jpg",
				"aspect_ratio": "9:16", "duration": "8s", "resolution": "720p", "generate_audio": false,
			},
		},
		{
			name:      "text-only works on a model with a text endpoint",
			g:         full,
			req:       Request{Prompt: "a cat", Seconds: 4},
			wantModel: "fal/veo",
			want: map[string]any{
				"prompt": "a cat", "aspect_ratio": "9:16", "duration": "4s", "resolution": "720p", "generate_audio": false,
			},
		},
		{
			name:      "the sound toggle is passed on",
			g:         withSound,
			req:       Request{Prompt: "x", ImageURL: "https://example.com/p.jpg", Seconds: 4},
			wantModel: "fal/veo-i2v",
			want: map[string]any{
				"prompt": "x", "image_url": "https://example.com/p.jpg",
				"aspect_ratio": "9:16", "duration": "4s", "resolution": "720p", "generate_audio": true,
			},
		},
		{name: "text-only on a model without a text endpoint is refused", g: fast, req: Request{Prompt: "a cat"}, wantErr: true},
		{
			name:    "an end picture on a model without the endpoint is refused, not dropped",
			g:       fast,
			req:     Request{Prompt: "x", ImageURL: "https://example.com/a.jpg", EndImageURL: "https://example.com/b.jpg"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, input, err := tt.g.plan(tt.req)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("want an error, got model %q", model)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if model != tt.wantModel {
				t.Errorf("model = %q, want %q", model, tt.wantModel)
			}
			got, _ := json.Marshal(input)
			want, _ := json.Marshal(tt.want)
			if string(got) != string(want) {
				t.Errorf("body = %s, want %s", got, want)
			}
		})
	}
}

func TestFalPlanKling4(t *testing.T) {
	g := NewFalVideoGenerator("key", FalVideoSpec{
		Wire: "kling4", ImageModel: "kling/v4/image-to-video", EndPicture: true,
		DefaultSeconds: 5, Resolution: "720p", Audio: true, // Audio must not be sent: the model has no such field
	})
	tests := []struct {
		name    string
		req     Request
		want    map[string]any
		wantErr bool
	}{
		{
			name: "start picture, an integer length, the resolution, and NO audio field",
			req:  Request{Prompt: "lifts the bottle", ImageURL: "https://f/a.jpg", Seconds: 12},
			want: map[string]any{"prompt": "lifts the bottle", "start_image_url": "https://f/a.jpg", "duration": 12, "resolution": "720p"},
		},
		{
			name: "no length: the model's default; an end picture is end_image_url",
			req:  Request{Prompt: "x", ImageURL: "https://f/a.jpg", EndImageURL: "https://f/b.jpg"},
			want: map[string]any{"prompt": "x", "start_image_url": "https://f/a.jpg", "end_image_url": "https://f/b.jpg", "duration": 5, "resolution": "720p"},
		},
		{
			name: "beats are sent as multi_prompt, the length is their sum and there is no top-level prompt",
			req: Request{
				Prompt: "ignored", ImageURL: "https://f/a.jpg", Seconds: 99,
				Beats: []Beat{{Prompt: "walks to the sink", Seconds: 4}, {Prompt: "Cut to a low camera inside the sink", Seconds: 4}},
			},
			want: map[string]any{
				"start_image_url": "https://f/a.jpg", "duration": 8, "resolution": "720p",
				"multi_prompt": []map[string]any{
					{"prompt": "walks to the sink", "duration": 4},
					{"prompt": "Cut to a low camera inside the sink", "duration": 4},
				},
			},
		},
		{name: "a picture is required", req: Request{Prompt: "x"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, input, err := g.plan(tt.req)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if model != "kling/v4/image-to-video" {
				t.Errorf("model = %q", model)
			}
			got, _ := json.Marshal(input)
			want, _ := json.Marshal(tt.want)
			if string(got) != string(want) {
				t.Errorf("body = %s, want %s", got, want)
			}
		})
	}
}

func TestFalPlanSeedance(t *testing.T) {
	silent := NewFalVideoGenerator("key", FalVideoSpec{
		Wire: "seedance", ImageModel: "bytedance/seedance-2.0/fast/image-to-video", EndPicture: true,
		DefaultSeconds: 5, Resolution: "720p", AspectRatio: "9:16",
	})
	withSound := NewFalVideoGenerator("key", FalVideoSpec{
		Wire: "seedance", ImageModel: "bytedance/seedance-2.0/image-to-video", DefaultSeconds: 5, Resolution: "720p", Audio: true,
	})
	tests := []struct {
		name      string
		g         *FalVideoGenerator
		req       Request
		wantModel string
		want      map[string]any
		wantErr   bool
	}{
		{
			name:      "image_url, a string length, the shape and resolution, and generate_audio false (fal's default is ON)",
			g:         silent,
			req:       Request{Prompt: "p", ImageURL: "https://f/a.jpg", Seconds: 8},
			wantModel: "bytedance/seedance-2.0/fast/image-to-video",
			want: map[string]any{
				"prompt": "p", "image_url": "https://f/a.jpg", "duration": "8", "resolution": "720p",
				"aspect_ratio": "9:16", "generate_audio": false,
			},
		},
		{
			name:      "no length: the default as a string, never auto; an end picture is end_image_url",
			g:         silent,
			req:       Request{Prompt: "p", ImageURL: "https://f/a.jpg", EndImageURL: "https://f/b.jpg"},
			wantModel: "bytedance/seedance-2.0/fast/image-to-video",
			want: map[string]any{
				"prompt": "p", "image_url": "https://f/a.jpg", "end_image_url": "https://f/b.jpg", "duration": "5",
				"resolution": "720p", "aspect_ratio": "9:16", "generate_audio": false,
			},
		},
		{
			name:      "sound asked for, no shape set: no aspect_ratio field (it follows the picture)",
			g:         withSound,
			req:       Request{Prompt: "p", ImageURL: "https://f/a.jpg", Seconds: 6},
			wantModel: "bytedance/seedance-2.0/image-to-video",
			want: map[string]any{
				"prompt": "p", "image_url": "https://f/a.jpg", "duration": "6", "resolution": "720p", "generate_audio": true,
			},
		},
		{name: "a picture is required", g: silent, req: Request{Prompt: "p"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, input, err := tt.g.plan(tt.req)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if model != tt.wantModel {
				t.Errorf("model = %q, want %q", model, tt.wantModel)
			}
			got, _ := json.Marshal(input)
			want, _ := json.Marshal(tt.want)
			if string(got) != string(want) {
				t.Errorf("body = %s, want %s", got, want)
			}
		})
	}
}

func TestPicturesBecomeLinksOnlyWhereTheModelWantsLinks(t *testing.T) {
	for wire, want := range map[string]bool{"kling": false, "veo": false, "kling4": true, "seedance": true, "omnihuman": true, "fabric": true} {
		if got := NewFalVideoGenerator("k", FalVideoSpec{Wire: wire}).wantsLinks(); got != want {
			t.Errorf("wantsLinks(%q) = %v, want %v", wire, got, want)
		}
	}
	g := NewFalVideoGenerator("k", FalVideoSpec{Wire: "seedance"})
	if got, err := g.linkFor(context.Background(), "https://f/a.jpg", "start"); err != nil || got != "https://f/a.jpg" {
		t.Errorf("a link stays as it is: %q, %v", got, err)
	}
	if got, err := g.linkFor(context.Background(), "", "end"); err != nil || got != "" {
		t.Errorf("empty stays empty: %q, %v", got, err)
	}
	if _, err := g.linkFor(context.Background(), "data:image/png;base64,@@@", "start"); err == nil {
		t.Error("a broken data URI must be an error, not sent on")
	}
}

func TestFalPlanVeoUsesTheVideosShape(t *testing.T) {
	wide := NewFalVideoGenerator("key", FalVideoSpec{Wire: "veo", ImageModel: "fal/veo-i2v", DefaultSeconds: 4, AspectRatio: "16:9"})
	_, input, err := wide.plan(Request{Prompt: "x", ImageURL: "https://example.com/p.jpg", Seconds: 4})
	if err != nil {
		t.Fatal(err)
	}
	if input["aspect_ratio"] != "16:9" {
		t.Errorf("aspect_ratio = %v, want the video's 16:9", input["aspect_ratio"])
	}
	plain := NewFalVideoGenerator("key", FalVideoSpec{Wire: "veo", ImageModel: "fal/veo-i2v", DefaultSeconds: 4})
	_, input, _ = plain.plan(Request{Prompt: "x", ImageURL: "https://example.com/p.jpg", Seconds: 4})
	if input["aspect_ratio"] != "9:16" {
		t.Errorf("with no shape given Veo keeps 9:16, got %v", input["aspect_ratio"])
	}
}
