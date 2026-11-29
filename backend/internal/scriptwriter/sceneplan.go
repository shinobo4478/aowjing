package scriptwriter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
)

// maxPlannedScenes is how many places the plan may hold.
const maxPlannedScenes = 4

// maxSceneLabelRunes is the longest short label of a planned scene.
const maxSceneLabelRunes = 40

// ScenePlanRequest asks which places a video needs and which shot happens in which. It goes beyond
// ScenesRequest (alternatives for ONE place): this is the plan for a film that may have several.
type ScenePlanRequest struct {
	Brief Brief
	Idea  string
	// Scene is the draft's own scene (English), kept as scene 1 when it fits the story.
	Scene string
	// Shots are the shots' picture descriptions, in order.
	Shots []string
	// Max is the most places to propose (at most 4).
	Max int
}

// PlannedScene is one place of the plan: a short label, the place in English and its Thai twin.
type PlannedScene struct {
	Name    string
	Scene   string
	SceneTh string
}

// ScenePlan is the places and, per shot (in order), the index of the place it happens in.
type ScenePlan struct {
	Scenes  []PlannedScene
	Assign  []int // one per shot, 0-based into Scenes
	CostUSD float64
	Model   string
}

const scenePlanSystem = `You plan the PLACES of a short vertical video that may happen in more than one place, and say in which place each shot happens. You reply with JSON only: no prose, no markdown, no code fences.

The JSON has this shape:
{"scenes": [{"name": string, "scene": string, "sceneTh": string}], "assign": [number]}

Rules:
- Use as few places as the story needs: usually one or two, never more than the number asked. A story that stays in one place has exactly ONE scene and every shot is assigned to it. Never invent a place that no shot uses.
- Scene 1 is the current scene when it fits (keep its words as they are). Add another place only when a shot clearly happens elsewhere: its picture description or the idea says so.
- "name": a very short label for the owner, at most 4 words, in the language of the owner's idea (Thai if the idea is Thai).
- "scene" describes the PLACE only, in one or two concrete visual sentences: the room or setting, where the main furniture or objects stand, the lighting and the time of day. No people or animals. No camera framing or shot size ("wide view", "close-up"). No style word ("photo", "3D", "cartoon", "realistic", "cinematic"). Never a negative ("no", "not", "without", "nothing", "empty"). "scene" is English with no Thai letters; "sceneTh" is a faithful, natural Thai rendering of it.
- Several places must differ clearly from each other (a different room or setting, or clearly different light or time of day).
- "assign" has exactly one number per shot, in the order of the shots: the 1-based number of the scene that shot happens in. Every scene must be used by at least one shot.`

// scenePlanPrompt starts with "Plan the scenes." (the fake model keys on it).
func scenePlanPrompt(r ScenePlanRequest) string {
	var s strings.Builder
	s.WriteString("Plan the scenes.\n\n")
	fmt.Fprintf(&s, "The owner's idea (any language): %s\n", strings.TrimSpace(r.Idea))
	if r.Scene != "" {
		fmt.Fprintf(&s, "\nThe current scene (scene 1 when it fits): %s\n", r.Scene)
	}
	s.WriteString("\nThe shots, in order (what each starting picture shows):\n")
	s.WriteString(shotsBlock(r.Shots))
	s.WriteString(briefBlock(r.Brief))
	max := r.Max
	if max < 1 || max > maxPlannedScenes {
		max = maxPlannedScenes
	}
	fmt.Fprintf(&s, "\nThere are %d shot(s). Propose at most %d scene(s) and one number per shot in \"assign\".\nReply with the JSON only.", len(r.Shots), max)
	return s.String()
}

// parseScenePlan reads the model's reply. It checks every number so a bad plan is retried
// (told what was wrong) instead of reaching the screen: each assignment is in range, there is one per
// shot, the English holds no Thai letters and the Thai twin has Thai. A place no shot uses is dropped
// and the numbers after it shift down.
func parseScenePlan(raw string, shots, max int) (ScenePlan, error) {
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return ScenePlan{}, errors.New("the model did not answer with JSON")
	}
	var r struct {
		Scenes []struct {
			Name    string `json:"name"`
			Scene   string `json:"scene"`
			SceneTh string `json:"sceneTh"`
		} `json:"scenes"`
		Assign []int `json:"assign"`
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &r); err != nil {
		return ScenePlan{}, fmt.Errorf("the model's JSON could not be read: %w", err)
	}
	if max < 1 || max > maxPlannedScenes {
		max = maxPlannedScenes
	}
	if len(r.Scenes) == 0 {
		return ScenePlan{}, errors.New("no scene was proposed")
	}
	if len(r.Scenes) > max {
		return ScenePlan{}, fmt.Errorf("%d scenes were proposed, at most %d are allowed", len(r.Scenes), max)
	}
	if len(r.Assign) != shots {
		return ScenePlan{}, fmt.Errorf("\"assign\" has %d numbers, it needs exactly one per shot (%d)", len(r.Assign), shots)
	}
	planned := make([]PlannedScene, len(r.Scenes))
	for i, s := range r.Scenes {
		p := PlannedScene{Name: strings.TrimSpace(s.Name), Scene: strings.TrimSpace(s.Scene), SceneTh: strings.TrimSpace(s.SceneTh)}
		switch {
		case p.Scene == "" || hasThai(p.Scene) || utf8.RuneCountInString(p.Scene) > maxProposedScene:
			return ScenePlan{}, fmt.Errorf("scene %d: \"scene\" must be English (no Thai letters) and not empty", i+1)
		case !hasThai(p.SceneTh):
			return ScenePlan{}, fmt.Errorf("scene %d: \"sceneTh\" has no Thai text", i+1)
		}
		if utf8.RuneCountInString(p.Name) > maxSceneLabelRunes {
			p.Name = string([]rune(p.Name)[:maxSceneLabelRunes])
		}
		planned[i] = p
	}
	used := make([]bool, len(planned))
	assign := make([]int, shots)
	for i, n := range r.Assign {
		if n < 1 || n > len(planned) {
			return ScenePlan{}, fmt.Errorf("shot %d is assigned to scene %d, which does not exist", i+1, n)
		}
		assign[i] = n - 1
		used[n-1] = true
	}
	// Drop a place no shot uses, and renumber.
	remap := make([]int, len(planned))
	var kept []PlannedScene
	for i, p := range planned {
		if used[i] {
			remap[i] = len(kept)
			kept = append(kept, p)
		}
	}
	for i := range assign {
		assign[i] = remap[assign[i]]
	}
	return ScenePlan{Scenes: kept, Assign: assign}, nil
}

// PlanScenes asks the script model for the places of the video and which shot happens in which.
func (w *Writer) PlanScenes(ctx context.Context, r ScenePlanRequest) (ScenePlan, error) {
	llm, model, err := w.scriptModel(ctx)
	if err != nil {
		return ScenePlan{}, err
	}
	return planScenesFrom(ctx, llm, model, r)
}

func planScenesFrom(ctx context.Context, llm generate.LLM, model string, r ScenePlanRequest) (ScenePlan, error) {
	req := generate.LLMRequest{Model: model, System: scenePlanSystem, Prompt: scenePlanPrompt(r), MaxTokens: 2500, Temperature: 0.6}
	plan, spent, err := askTwice(ctx, llm, req, func(s string) (ScenePlan, error) { return parseScenePlan(s, len(r.Shots), r.Max) })
	if err != nil {
		return ScenePlan{}, err
	}
	plan.CostUSD, plan.Model = spent, model
	return plan, nil
}
