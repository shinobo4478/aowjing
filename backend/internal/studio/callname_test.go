package studio

import (
	"strings"
	"testing"
)

func TestCallNameProblem(t *testing.T) {
	long := strings.Repeat("a", MaxCallNameRunes+1)
	for name, tc := range map[string]struct {
		in      string
		problem bool
	}{
		"empty is fine":    {"", false},
		"plain":            {"the older sister", false},
		"max length":       {strings.Repeat("a", MaxCallNameRunes), false},
		"too long":         {long, true},
		"thai letters":     {"พี่สาว", true},
		"mixed thai":       {"the พี่", true},
		"quotation marks":  {`the "boss"`, true},
		"backslash":        {`the \ boss`, true},
		"line break":       {"the older\nsister", true},
		"apostrophe is ok": {"the boss's dog", false},
	} {
		if got := CallNameProblem(tc.in) != ""; got != tc.problem {
			t.Errorf("%s: CallNameProblem(%q) = %q", name, tc.in, CallNameProblem(tc.in))
		}
	}
}

func TestSameCallName(t *testing.T) {
	if !SameCallName("The Older Sister", " the older sister ") {
		t.Error("case and the spaces at the ends do not count")
	}
	if SameCallName("the older sister", "the younger sister") {
		t.Error("different words are different names")
	}
	if SameCallName("", "") {
		t.Error("two members with no call name are not clashing")
	}
}

func TestMemberPhraseAndTheCastInstruction(t *testing.T) {
	if got := MemberPhrase(RoleHero, ""); got != "the lead character" {
		t.Errorf("no call name keeps the role's words, got %q", got)
	}
	if got := MemberPhrase(RoleHero, "  the older sister "); got != "the older sister" {
		t.Errorf("a call name replaces them, got %q", got)
	}
	// Two similar characters are named apart in the picture request, with the words the prompts use.
	got := Recipe{}.KeyframePrompt("the older sister hugs the younger sister", 0, []CastRef{
		{Role: RoleHero, Name: "มะลิ", Call: "the older sister", Pictures: 1},
		{Role: RoleCostar, Name: "ดอกไม้", Call: "the younger sister", Note: "pink dress", Pictures: 2},
		{Role: RoleProp, Name: "Bottle", Pictures: 1},
	}, false)
	for _, want := range []string{
		`Picture 1 is "มะลิ", the older sister.`,
		`Pictures 2-3 are "ดอกไม้", the younger sister (pink dress).`,
		`Picture 4 is "Bottle", an object.`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "the lead character") {
		t.Errorf("a member with a call name is not also called by its role:\n%s", got)
	}
}
