package scriptwriter

import (
	"context"
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
)

func castReq() CastRequest {
	return CastRequest{
		Brief:    Brief{ProfileName: "Sport", Niche: "bottles", VideoStyle: "realistic"},
		Idea:     "นักแบดดื่มน้ำจากกระติกเขียว",
		Scene:    "An indoor badminton court.",
		Shots:    []string{"Medium shot of the lead character on a bench.", "Close-up of the green bottle."},
		Existing: []CastNote{{Role: "style", Name: "Frame"}},
		Max:      3,
	}
}

func TestCastPrompt(t *testing.T) {
	p := castPrompt(castReq())
	for _, want := range []string{
		"Propose the cast.", "นักแบดดื่มน้ำจากกระติกเขียว", "The scene: An indoor badminton court.",
		"- Shot 1: Medium shot", "- Shot 2: Close-up", "- Name: Sport", "do not propose these again", `style: "Frame"`, "at most 3 member(s)",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, p)
		}
	}
}

func TestParseCast(t *testing.T) {
	raw := `Here: {"members":[
	 {"role":"hero","name":"พี่นักแบด","note":"man, yellow jersey","picturePrompt":"A man in a yellow jersey stands facing the camera.","picturePromptTh":"ผู้ชายสวมเสื้อสีเหลืองยืนหันหน้าเข้ากล้อง"},
	 {"role":"hero","name":"อีกคน","note":"","picturePrompt":"A second man.","picturePromptTh":"ผู้ชายคนที่สอง"},
	 {"role":"prop","name":"กระติก","note":"green bottle, cap open","picturePrompt":"A green bottle alone.","picturePromptTh":"ขวดสีเขียว"},
	 {"role":"villain","name":"x","note":"","picturePrompt":"y","picturePromptTh":"ย"},
	 {"role":"costar","name":"ไทย","note":"ภาษาไทย","picturePrompt":"A dog.","picturePromptTh":"สุนัข"},
	 {"role":"costar","name":"ภาพไทย","note":"","picturePrompt":"สุนัขสีน้ำตาล","picturePromptTh":"สุนัข"},
	 {"role":"place","name":"สนาม","note":"","picturePrompt":"An empty court.","picturePromptTh":"english only"}]}`
	got, err := parseCast(raw, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Unknown role, Thai in the note, Thai in the English prompt and a missing Thai twin
	// are dropped; the second hero becomes a co-star; at most `max` are kept.
	if len(got) != 3 || got[0].Role != "hero" || got[1].Role != "costar" || got[2].Role != "prop" {
		t.Fatalf("got %+v", got)
	}
	if _, err := parseCast(`{"members":[{"role":"villain","name":"x","picturePrompt":"y","picturePromptTh":"ย"}]}`, 3, nil); err == nil || !strings.Contains(err.Error(), "unknown role") {
		t.Errorf("no usable member must say why: %v", err)
	}
	if _, err := parseCast("no json", 3, nil); err == nil {
		t.Error("a reply with no JSON must be an error")
	}
}

func TestParseScenes(t *testing.T) {
	raw := `{"scenes":[
	 {"scene":"A quiet court at dusk.","sceneTh":"สนามเงียบตอนเย็น"},
	 {"scene":"สนามไทย","sceneTh":"สนาม"},
	 {"scene":"A sunny park.","sceneTh":"english"},
	 {"scene":"A night kitchen.","sceneTh":"ครัวตอนกลางคืน"},
	 {"scene":"A third usable scene.","sceneTh":"ฉากที่สาม"}]}`
	got, err := parseScenes(raw, 2)
	if err != nil || len(got) != 2 || got[0].Scene != "A quiet court at dusk." || got[1].Scene != "A night kitchen." {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := parseScenes(`{"scenes":[{"scene":"สนาม","sceneTh":"สนาม"}]}`, 2); err == nil {
		t.Error("no usable scene must be an error")
	}
}

func TestScenesPromptAsksForExactlyN(t *testing.T) {
	p := scenesPrompt(ScenesRequest{Idea: "x y z", Scene: "The current scene.", Shots: []string{"a"}, Count: 2})
	for _, want := range []string{"Propose scenes.", "different from it): The current scene.", "exactly 2 scenes"} {
		if !strings.Contains(p, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
}

func TestCastAndScenesRetryOnceAndAddCosts(t *testing.T) {
	good := `{"members":[{"role":"hero","name":"พี่","note":"man","picturePrompt":"A man.","picturePromptTh":"ผู้ชาย"}]}`
	llm := &scripted{replies: []string{"not json", good}}
	r, err := castFrom(context.Background(), llm, "m", castReq())
	if err != nil || r.CostUSD != 0.02 || len(r.Members) != 1 || len(llm.prompts) != 2 {
		t.Fatalf("got %+v, %v, %d calls", r, err, len(llm.prompts))
	}
	if !strings.Contains(llm.prompts[1], "could not be used") {
		t.Error("the retry must say what was wrong")
	}
	if _, err := scenesFrom(context.Background(), &scripted{replies: []string{"x", "y"}}, "m", ScenesRequest{Count: 2}); err == nil {
		t.Error("two bad replies must fail")
	}
}

func TestFakeLLMProposes(t *testing.T) {
	res, err := fakeLLM{}.Complete(context.Background(), generate.LLMRequest{Prompt: castPrompt(castReq())})
	if err != nil {
		t.Fatal(err)
	}
	if m, err := parseCast(res.Text, 3, nil); err != nil || len(m) != 2 {
		t.Fatalf("the fake cast is not usable: %v %+v", err, m)
	}
	res, err = fakeLLM{}.Complete(context.Background(), generate.LLMRequest{Prompt: scenesPrompt(ScenesRequest{Count: 2})})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := parseScenes(res.Text, 2); err != nil || len(s) != 2 {
		t.Fatalf("the fake scenes are not usable: %v %+v", err, s)
	}
}

// The owner's channel is Thai: a person the AI proposes must be Thai unless the idea says otherwise, and the
// picture prompt and note must say so (the picture model picked a foreign badminton player when they did not).
func TestCastSystemMakesPeopleThaiByDefault(t *testing.T) {
	for _, want := range []string{"PEOPLE ARE THAI", "Unless the owner's idea or the channel notes name another origin", `"picturePrompt" and "note"`} {
		if !strings.Contains(castSystem, want) {
			t.Errorf("the cast system prompt must contain %q", want)
		}
	}
}
