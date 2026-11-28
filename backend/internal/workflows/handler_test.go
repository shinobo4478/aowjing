package workflows

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
)

func TestValidateIdea(t *testing.T) {
	for _, c := range []struct {
		in      string
		wantErr bool
	}{
		{"ab", true}, {"  ชา  ", true}, {"นักแบดดื่มน้ำจากกระติกเขียว", false}, {strings.Repeat("ก", 1001), true}, {strings.Repeat("ก", 1000), false},
	} {
		if _, msg := validateIdea(c.in); (msg != "") != c.wantErr {
			t.Errorf("validateIdea(%.10q…) error = %q, want error %v", c.in, msg, c.wantErr)
		}
	}
	if got, _ := validateIdea("  an idea  "); got != "an idea" {
		t.Errorf("the idea must be trimmed, got %q", got)
	}
}

func TestValidateState(t *testing.T) {
	for _, c := range []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"object", `{"v":1,"cast":{"proposals":[]}}`, false},
		{"empty object", `{}`, false},
		{"array", `[1]`, true},
		{"null", `null`, true},
		{"string", `"x"`, true},
		{"not json", `{`, true},
		{"too large", `{"x":"` + strings.Repeat("a", maxStateBytes) + `"}`, true},
	} {
		if msg := validateState(json.RawMessage(c.raw)); (msg != "") != c.wantErr {
			t.Errorf("%s: error = %q, want error %v", c.name, msg, c.wantErr)
		}
	}
}

func TestIsRealisticOnly(t *testing.T) {
	if !isRealistic("realistic") || isRealistic("3d") || isRealistic("2d") || isRealistic("") {
		t.Error("only the realistic style has a workflow for now")
	}
}

func TestToDTOKeepsStateAndHidesADeletedVideo(t *testing.T) {
	d := toDTO(sqlc.Workflow{Idea: "x", State: []byte(`{"v":1}`)})
	if string(d.State) != `{"v":1}` || d.VideoID != "" {
		t.Errorf("got %+v", d)
	}
	if empty := toDTO(sqlc.Workflow{}); string(empty.State) != "{}" {
		t.Errorf("an empty state must come back as {}, got %q", empty.State)
	}
}
