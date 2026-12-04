package scriptwriter

import (
	"context"
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
)

func planReq() ScenePlanRequest {
	return ScenePlanRequest{
		Brief: Brief{ProfileName: "Sport", VideoStyle: "realistic"},
		Idea:  "นักแบดซ้อมที่สนาม แล้วไปพักที่สวน",
		Scene: "An indoor badminton court.",
		Shots: []string{"The lead on the court.", "Close-up of the bottle on the court bench.", "The lead on a park bench."},
		Max:   3,
	}
}

const twoScenes = `{"scenes":[
 {"name":"สนาม","scene":"An indoor badminton court at dusk.","sceneTh":"สนามแบดมินตันในร่มตอนเย็น"},
 {"name":"สวน","scene":"A sunny park path in the morning.","sceneTh":"ทางเดินในสวนยามเช้า"}],
 "assign":[1,1,2]}`

func TestParseScenePlan(t *testing.T) {
	p, err := parseScenePlan(twoScenes, 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scenes) != 2 || p.Scenes[0].Name != "สนาม" || len(p.Assign) != 3 || p.Assign[0] != 0 || p.Assign[1] != 0 || p.Assign[2] != 1 {
		t.Fatalf("got %+v", p)
	}

	// A place no shot uses is dropped and the numbers after it shift down.
	unused := `{"scenes":[
	 {"name":"a","scene":"One place.","sceneTh":"สถานที่หนึ่ง"},
	 {"name":"b","scene":"Unused place.","sceneTh":"สถานที่ที่ไม่ได้ใช้"},
	 {"name":"c","scene":"Third place.","sceneTh":"สถานที่สาม"}],"assign":[1,3,3]}`
	p, err = parseScenePlan(unused, 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scenes) != 2 || p.Scenes[1].Name != "c" || p.Assign[0] != 0 || p.Assign[1] != 1 || p.Assign[2] != 1 {
		t.Errorf("the unused place must be dropped and shots renumbered: %+v", p)
	}
}

func TestParseScenePlanRefusesABadPlan(t *testing.T) {
	good := `{"name":"a","scene":"A place.","sceneTh":"สถานที่"}`
	for name, tc := range map[string]struct {
		raw  string
		want string
	}{
		"no json":             {"hello", "JSON"},
		"no scene":            {`{"scenes":[],"assign":[]}`, "no scene"},
		"too many":            {`{"scenes":[` + good + `,` + good + `],"assign":[1,2,1]}`, "at most"},
		"assign too short":    {`{"scenes":[` + good + `],"assign":[1,1]}`, "exactly one per shot"},
		"assign out of range": {`{"scenes":[` + good + `],"assign":[1,1,2]}`, "does not exist"},
		"assign zero":         {`{"scenes":[` + good + `],"assign":[1,0,1]}`, "does not exist"},
		"Thai in English":     {`{"scenes":[{"name":"a","scene":"สนาม","sceneTh":"สนาม"}],"assign":[1,1,1]}`, "English"},
		"no Thai twin":        {`{"scenes":[{"name":"a","scene":"A place.","sceneTh":"a place"}],"assign":[1,1,1]}`, "no Thai"},
	} {
		max := 1
		if name == "too many" {
			max = 1
		}
		if name != "too many" {
			max = 3
		}
		if _, err := parseScenePlan(tc.raw, 3, max); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to contain %q", name, err, tc.want)
		}
	}
}

func TestScenePlanPrompt(t *testing.T) {
	p := scenePlanPrompt(planReq())
	for _, want := range []string{"Plan the scenes.", "There are 3 shot(s)", "at most 3 scene(s)", "- Shot 3: The lead on a park bench.", "An indoor badminton court."} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, p)
		}
	}
}

func TestPlanScenesRetriesAndAddsCosts(t *testing.T) {
	llm := &scripted{replies: []string{"not json", twoScenes}}
	plan, err := planScenesFrom(context.Background(), llm, "m", planReq())
	if err != nil || len(plan.Scenes) != 2 || plan.CostUSD != 0.02 || len(llm.prompts) != 2 {
		t.Fatalf("got %+v, %v, %d calls", plan, err, len(llm.prompts))
	}
	if !strings.Contains(llm.prompts[1], "could not be used") {
		t.Error("the retry must say what was wrong")
	}
}

func TestFakeLLMPlansScenes(t *testing.T) {
	for _, n := range []int{1, 3, 5} {
		r := planReq()
		r.Shots = make([]string, n)
		for i := range r.Shots {
			r.Shots[i] = "shot"
		}
		res, err := fakeLLM{}.Complete(context.Background(), generate.LLMRequest{Prompt: scenePlanPrompt(r)})
		if err != nil {
			t.Fatal(err)
		}
		p, err := parseScenePlan(res.Text, n, 4)
		if err != nil || len(p.Assign) != n {
			t.Fatalf("n=%d: the fake plan is not usable: %v %+v", n, err, p)
		}
		if n == 1 && len(p.Scenes) != 1 {
			t.Errorf("one shot uses one place, got %d", len(p.Scenes))
		}
	}
}

// A place is never proposed as a cast member: the scene step plans the places.
func TestCastNeverProposesAPlace(t *testing.T) {
	raw := `{"members":[
	 {"role":"place","name":"สนาม","note":"","picturePrompt":"A court.","picturePromptTh":"สนาม"},
	 {"role":"prop","name":"กระติก","note":"green","picturePrompt":"A bottle.","picturePromptTh":"กระติก"}]}`
	got, err := parseCast(raw, 3, nil)
	if err != nil || len(got) != 1 || got[0].Role != "prop" {
		t.Fatalf("a place must be dropped: %+v %v", got, err)
	}
	if strings.Contains(castSystem, "\"place\" (a location") {
		t.Error("the cast prompt must not offer the place role")
	}
	if !strings.Contains(castSystem, "NEVER propose a place") {
		t.Error("the cast prompt must forbid proposing a place")
	}
}
