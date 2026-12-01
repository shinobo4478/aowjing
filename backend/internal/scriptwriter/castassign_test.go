package scriptwriter

import (
	"context"
	"strings"
	"testing"
)

func TestParseCastAssignment(t *testing.T) {
	cast := []CastNote{{Role: "hero", Name: "Soju"}, {Role: "prop", Name: "Bag"}}
	got, err := parseCastAssignment(`{"shots":[{"cast":["Bag","Nobody","Bag"]},{"cast":[]}]}`, 2, cast)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Shots[0]) != 1 || got.Shots[0][0] != "Bag" {
		t.Errorf("strangers and repeats are dropped: %v", got.Shots[0])
	}
	if got.Shots[1] == nil || len(got.Shots[1]) != 0 {
		t.Errorf("an empty list stays an empty list: %#v", got.Shots[1])
	}
	for name, raw := range map[string]string{
		"wrong count":  `{"shots":[{"cast":[]}]}`,
		"missing list": `{"shots":[{"cast":[]},{}]}`,
		"not json":     `nope`,
		"unreadable":   `{"shots": 3}`,
	} {
		if _, err := parseCastAssignment(raw, 2, cast); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestAssignCastPromptAndFakeModel(t *testing.T) {
	r := AssignCastRequest{
		Idea:  "Voyager",
		Cast:  []CastNote{{Role: "prop", Name: "ยาน", Note: "Small spacecraft"}},
		Shots: []AssignShot{{PicturePrompt: "A small spacecraft beside Earth.", MotionPrompt: "It slides away."}, {PicturePrompt: "A big planet."}},
	}
	p := assignCastPrompt(r)
	for _, want := range []string{"Assign the cast.", "ยาน", "1. Picture: A small spacecraft beside Earth.", "There are 2 shot(s)"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	res, err := assignCastFrom(context.Background(), fakeLLM{}, "fake", r)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Shots) != 2 || res.Model != "fake" {
		t.Errorf("fake model answer: %+v", res)
	}
}

func TestShotCastRulesForAModelWithoutReferences(t *testing.T) {
	cast := []CastNote{{Role: "hero", Name: "Soju"}}
	with := systemFor(Brief{Cast: cast, ShotCast: true})
	if !strings.Contains(with, "WHO IS IN EACH SHOT") || strings.Contains(with, "may ENTER the clip") {
		t.Errorf("a model without references is told who is in each starting picture only")
	}
	if strings.Contains(systemFor(Brief{Cast: cast}), "WHO IS IN EACH SHOT") {
		t.Errorf("no ShotCast, no cast list per shot")
	}
	if !strings.Contains(systemFor(Brief{Cast: cast, Refs: true, ShotCast: true}), "may ENTER the clip") {
		t.Errorf("a model with references keeps its own rule")
	}
}
