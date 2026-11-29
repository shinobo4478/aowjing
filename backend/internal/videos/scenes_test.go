package videos

import (
	"github.com/jackc/pgx/v5/pgtype"
	"strings"
	"testing"
)

func TestSceneInputValidate(t *testing.T) {
	tests := []struct {
		name string
		in   sceneInput
		want []string // fields with an error
	}{
		{"a plain scene", sceneInput{Name: " สนาม ", Scene: " An indoor court. ", SceneTh: "สนามในร่ม"}, nil},
		{"empty is allowed (a place being written)", sceneInput{}, nil},
		{"Thai in the English scene", sceneInput{Scene: "สนามแบด"}, []string{"scene"}},
		{"too long", sceneInput{Scene: strings.Repeat("a", 601)}, []string{"scene"}},
		{"Thai twin too long", sceneInput{SceneTh: strings.Repeat("ก", 601)}, []string{"scene"}},
		{"name too long", sceneInput{Name: strings.Repeat("ก", 61)}, []string{"name"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := tt.in
			errs := in.validate()
			if len(errs) != len(tt.want) {
				t.Fatalf("errors = %v, want fields %v", errs, tt.want)
			}
			for _, f := range tt.want {
				if errs[f] == "" {
					t.Errorf("want an error on %q, got %v", f, errs)
				}
			}
		})
	}
	in := sceneInput{Name: " สนาม ", Scene: " An indoor court. "}
	in.validate()
	if in.Name != "สนาม" || in.Scene != "An indoor court." {
		t.Errorf("validate must trim: %+v", in)
	}
}

func TestSceneIDString(t *testing.T) {
	if sceneIDString(zeroUUID()) != "" {
		t.Error("no scene is the empty string")
	}
}

func zeroUUID() (id pgtype.UUID) { return }
