package studio

import "testing"

func TestValidCamera(t *testing.T) {
	for s, want := range map[string]bool{"static": true, "gentle": true, "": false, "Gentle": false, "dynamic": false} {
		if got := ValidCamera(s); got != want {
			t.Errorf("ValidCamera(%q) = %v, want %v", s, got, want)
		}
	}
	if DefaultCamera != CameraGentle {
		t.Error("a video starts on gentle camera movement")
	}
}
