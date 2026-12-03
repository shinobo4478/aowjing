package scriptwriter

import (
	"strings"
	"testing"
)

// Rules borrowed from a film-directing guide (Lemo-Opuscar's DIRECTOR.md, read 2026-12-04): room for captions,
// framing that changes for a reason, the subject big enough at the key moments, one subject / one turn / an ending
// that echoes the opening, a signature shot, a breath before the turn, fewer extras, and faces written as what they do.
// They live in the standing prompt, so every writer that builds on it (Draft, rewrite one shot, review, fit to cast) has them.
func TestStandingPromptCarriesTheDirectorRules(t *testing.T) {
	rules := []string{
		"Leave room for captions",
		"upper two-thirds of the frame",
		"never give three shots in a row the same framing",
		"fills at least a third of the frame's height",
		"one main subject, one goal or question, and one turn",
		"echoing the opening",
		"signature shot",
		"give the viewer one breath",
		"Cut the extras",
		"eyebrows raised and drawn together",
	}
	b := Brief{Mode: ModeFilm}
	for name, sys := range map[string]string{
		"draft":  systemFor(b),
		"revise": reviseSystem(b),
		"review": reviewSystem(b),
		"fit":    fitCastSystem(b),
	} {
		for _, want := range rules {
			if !strings.Contains(sys, want) {
				t.Errorf("%s system prompt lacks %q", name, want)
			}
		}
	}
}

// The hook rule is kept (the story rule extends it, it does not replace it).
func TestStandingPromptKeepsTheHookAndLoop(t *testing.T) {
	sys := systemFor(Brief{})
	for _, want := range []string{"Shot 1 is a hook", "may lead back into shot 1 so the video loops"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
}
