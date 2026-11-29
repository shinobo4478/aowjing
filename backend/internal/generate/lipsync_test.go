package generate

import (
	"encoding/json"
	"testing"
)

func TestFalPlanLipsync(t *testing.T) {
	omni := NewFalVideoGenerator("key", FalVideoSpec{Wire: "omnihuman", Endpoint: "fal/omni", Resolution: "720p"})
	fabric := NewFalVideoGenerator("key", FalVideoSpec{Wire: "fabric", Endpoint: "veed/fabric-1.0", Resolution: "720p"})
	const img, aud = "data:image/png;base64,AAA", "data:audio/mpeg;base64,BBB"

	tests := []struct {
		name      string
		g         *FalVideoGenerator
		req       Request
		wantModel string
		want      map[string]any
		wantErr   bool
	}{
		{
			name:      "omnihuman sends picture, audio, resolution and the prompt, no duration",
			g:         omni,
			req:       Request{Prompt: "nods slightly while speaking", ImageURL: img, AudioURL: aud, Seconds: 8},
			wantModel: "fal/omni",
			want:      map[string]any{"image_url": img, "audio_url": aud, "resolution": "720p", "prompt": "nods slightly while speaking"},
		},
		{
			name:      "omnihuman leaves the prompt out when there is none",
			g:         omni,
			req:       Request{ImageURL: img, AudioURL: aud},
			wantModel: "fal/omni",
			want:      map[string]any{"image_url": img, "audio_url": aud, "resolution": "720p"},
		},
		{
			name:      "fabric has no prompt field, so none is sent",
			g:         fabric,
			req:       Request{Prompt: "ignored", ImageURL: img, AudioURL: aud},
			wantModel: "veed/fabric-1.0",
			want:      map[string]any{"image_url": img, "audio_url": aud, "resolution": "720p"},
		},
		{name: "no picture is an error", g: omni, req: Request{AudioURL: aud}, wantErr: true},
		{name: "no audio is an error", g: fabric, req: Request{ImageURL: img}, wantErr: true},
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
