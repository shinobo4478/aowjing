package videos

import (
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

func TestResolveAspect(t *testing.T) {
	kling, veo, seed := studio.ModelFor("kling-v3"), studio.ModelFor("veo-3.1"), studio.ModelFor("seedance-2-fast")
	tests := []struct {
		name      string
		requested string
		m         studio.VideoModel
		want      string
		wantMsg   string // a part of the message; "" = no refusal
	}{
		{"nothing asked: the default shape", "", kling, "9:16", ""},
		{"spaces are trimmed", " 16:9 ", kling, "16:9", ""},
		{"a model that follows the picture takes any shape", "1:1", kling, "1:1", ""},
		{"Seedance takes the square", "1:1", seed, "1:1", ""},
		{"Veo takes 16:9", "16:9", veo, "16:9", ""},
		{"Veo refuses the square, saying what it makes", "1:1", veo, "", "9:16, 16:9"},
		{"an unknown shape is refused", "21:9", kling, "", "Unknown video shape"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, msg := resolveAspect(tt.requested, tt.m)
			if got != tt.want {
				t.Errorf("aspect = %q, want %q", got, tt.want)
			}
			if (tt.wantMsg == "") != (msg == "") || !strings.Contains(msg, tt.wantMsg) {
				t.Errorf("message = %q, want it to contain %q", msg, tt.wantMsg)
			}
		})
	}
}
