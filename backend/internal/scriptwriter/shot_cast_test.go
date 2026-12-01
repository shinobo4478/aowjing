package scriptwriter

import (
	"reflect"
	"strings"
	"testing"
)

func TestKnownNames(t *testing.T) {
	cast := []string{"Soju", "ถุงของเล่น"}
	cases := []struct {
		got  []string
		want []string
	}{
		{[]string{" soju ", "Ghost", "Soju"}, []string{"Soju"}}, // case/edge spaces ignored, stranger dropped, no repeat
		{[]string{}, []string{}},                                // nobody stays an empty list, not nil
		{[]string{"ถุงของเล่น", "Soju"}, []string{"ถุงของเล่น", "Soju"}}, // the writer's order is kept
	}
	for _, c := range cases {
		got := knownNames(c.got, cast)
		if got == nil || (len(got)+len(c.want) > 0 && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("knownNames(%v) = %v, want %v", c.got, got, c.want)
		}
	}
}

func TestCastShotRulesOnlyForReferenceModels(t *testing.T) {
	cast := []CastNote{{Role: "hero", Name: "Soju"}}
	with := systemFor(Brief{Cast: cast, Refs: true})
	if !strings.Contains(with, "WHO IS IN EACH SHOT") {
		t.Error("a model with reference pictures should be asked who is in each shot")
	}
	if strings.Contains(systemFor(Brief{Cast: cast}), "WHO IS IN EACH SHOT") {
		t.Error("a model without reference pictures must not be asked")
	}
	if strings.Contains(systemFor(Brief{Refs: true}), "WHO IS IN EACH SHOT") {
		t.Error("no cast, nothing to name")
	}
}

func TestParseKeepsOnlyKnownCast(t *testing.T) {
	raw := `{"title":"t","scene":"A room.","sceneTh":"ห้อง","shots":[
	  {"picturePrompt":"a","motionPrompt":"b","cast":["Soju","Ghost"]},
	  {"picturePrompt":"c","motionPrompt":"d"}]}`
	d, err := parseWith(raw, 2, 5, parseOptions{CastNames: []string{"Soju"}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Shots[0].Cast, []string{"Soju"}) {
		t.Errorf("shot 1 cast = %v", d.Shots[0].Cast)
	}
	if d.Shots[1].Cast != nil {
		t.Errorf("a shot whose cast was not said keeps nil (the whole cast), got %v", d.Shots[1].Cast)
	}
}
