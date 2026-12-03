package scriptwriter

import (
	"strings"
	"testing"
)

// The owner's "นาฬิกาแห่งโลก" (2026-12-03): the picture prompt said "the clock hands point near the twelve" and the
// picture came back at ten past ten. The writer must give hand directions, never a time.
func TestPicturePromptsGiveClockHandsAsDirections(t *testing.T) {
	sys := systemFor(Brief{Mode: ModeExplainer})
	for _, want := range []string{"ten past ten", "where each hand points", "both hands point straight up at the 12 mark"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
}
