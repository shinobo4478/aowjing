package videos

import (
	"strings"
	"testing"
)

func TestCheckSound(t *testing.T) {
	if en, th, msg := checkSound("  A market. ", " ตลาด "); msg != "" || en != "A market." || th != "ตลาด" {
		t.Errorf("good sound: %q %q %q", en, th, msg)
	}
	if _, _, msg := checkSound("ตลาด", ""); msg == "" {
		t.Error("Thai letters in the English must be refused")
	}
	if _, _, msg := checkSound(strings.Repeat("a", 301), ""); msg == "" {
		t.Error("more than 300 characters must be refused")
	}
}

func TestMusicAllowed(t *testing.T) {
	for mode, want := range map[string]bool{"review": true, "singletake": true, "explainer": false, "film": false, "": false} {
		if musicAllowed(mode) != want {
			t.Errorf("musicAllowed(%q) = %v, want %v", mode, !want, want)
		}
	}
}

func TestPickSound(t *testing.T) {
	en := "new"
	if a, b := pickSound(&en, nil, "old", "เดิม"); a != "new" || b != "เดิม" {
		t.Errorf("one half sent: %q %q", a, b)
	}
	if a, b := pickSound(nil, nil, "old", "เดิม"); a != "old" || b != "เดิม" {
		t.Errorf("nothing sent: %q %q", a, b)
	}
}
