package studio

import (
	"strings"
	"testing"
)

// TestWithText: a profile whose pictures may hold text gets the quoted-text rule instead of the no-text rule
// (2D states one; 3d and realistic get it added), and a profile without it keeps the original wording.
func TestWithText(t *testing.T) {
	for _, r := range Recipes() {
		off := r.WithText(false)
		if off.KeyframeSuffix != r.KeyframeSuffix || off.TextSuffix != r.TextSuffix {
			t.Errorf("%s: WithText(false) changed the recipe", r.Style)
		}
		on := r.WithText(true)
		if strings.Contains(on.KeyframeSuffix, "No text or letters") || strings.Contains(on.TextSuffix, "No text or letters") {
			t.Errorf("%s: the no-text rule is still there: %q", r.Style, on.KeyframeSuffix)
		}
		if !strings.Contains(on.KeyframeSuffix, "exactly the words it gives in quotation marks") {
			t.Errorf("%s: pictures do not get the quoted-text rule: %q", r.Style, on.KeyframeSuffix)
		}
		if on.ImageSuffix != r.ImageSuffix {
			t.Errorf("%s: a clip from a picture must keep its wording", r.Style)
		}
	}
	if !strings.Contains(For("2d").KeyframeSuffix, "No text or letters") {
		t.Error("2D pictures must keep the no-text rule by default")
	}
}
