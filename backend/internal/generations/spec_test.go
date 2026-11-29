package generations

import "testing"

// A video's frame shape reaches the models that are told one (Veo, Seedance); the others follow the
// picture and are not told.
func TestFalSpecCarriesTheVideosShape(t *testing.T) {
	tests := []struct {
		model, aspect, want string
	}{
		{"seedance-2-fast", "16:9", "16:9"},
		{"seedance-2", "1:1", "1:1"},
		{"veo-3.1", "16:9", "16:9"},
		{"veo-3.1", "1:1", "9:16"}, // Veo cannot: its first shape (a video is not given a model that cannot)
		{"kling-v3", "16:9", ""},
		{"kling-4", "3:4", ""},
		{"fabric-1.0", "9:16", ""}, // a lip-sync model: no shape field
	}
	for _, tt := range tests {
		if got := falSpec(tt.model, false, tt.aspect).AspectRatio; got != tt.want {
			t.Errorf("falSpec(%s, %s).AspectRatio = %q, want %q", tt.model, tt.aspect, got, tt.want)
		}
	}
}
