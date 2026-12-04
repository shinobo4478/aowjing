package scriptwriter

import (
	"strings"
	"testing"
)

// The Caster proposes a call name with each member (the English words every English prompt uses for it), so
// two members of the same kind are told apart from the first draft on. A call name that is not usable is left
// empty, never fails the proposal.
func TestCastProposalsCarryCallNames(t *testing.T) {
	raw := `{"members":[
	{"role":"hero","name":"พี่สาว","callName":"the older sister","note":"a Thai girl, 12","picturePrompt":"A Thai girl of 12 stands.","picturePromptTh":"เด็กหญิงไทยอายุ 12 ยืน"},
	{"role":"costar","name":"น้องสาว","callName":"The Older Sister ","note":"a Thai girl, 7","picturePrompt":"A Thai girl of 7 stands.","picturePromptTh":"เด็กหญิงไทยอายุ 7 ยืน"},
	{"role":"prop","name":"จักรยาน","callName":"the bike","note":"red bike","picturePrompt":"A red bike.","picturePromptTh":"จักรยานสีแดง"},
	{"role":"prop","name":"หมวก","callName":"the หมวก","note":"cap","picturePrompt":"A cap.","picturePromptTh":"หมวก"},
	{"role":"prop","name":"ร่ม","callName":"","note":"umbrella","picturePrompt":"An umbrella.","picturePromptTh":"ร่ม"}]}`
	existing := []CastNote{{Role: "prop", Name: "จักรยานเก่า", Call: "the bike"}}
	got, err := parseCast(raw, 5, existing)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"the older sister", "", "", "", ""} // duplicate, taken by the existing cast, Thai letters, none
	for i, w := range want {
		if got[i].Call != w {
			t.Errorf("member %d (%s): call %q, want %q", i+1, got[i].Name, got[i].Call, w)
		}
	}
}

func TestCastPromptAsksForCallNamesAndListsTakenOnes(t *testing.T) {
	if !strings.Contains(castSystem, `"callName"`) || !strings.Contains(castSystem, `"the younger sister"`) {
		t.Error("the cast system prompt does not ask for call names that tell members apart")
	}
	p := castPrompt(CastRequest{Idea: "x", Max: 2, Existing: []CastNote{{Role: "hero", Name: "มะลิ", Call: "the nurse"}, {Role: "prop", Name: "ขวด"}}})
	if !strings.Contains(p, `call name "the nurse"`) || !strings.Contains(p, `- prop: "ขวด"`+"\n") {
		t.Errorf("existing cast block:\n%s", p)
	}
}
