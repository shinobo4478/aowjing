package scriptwriter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
)

// AssignShot is what the model is shown of one shot: what its starting picture shows, what moves, and
// what the narrator says.
type AssignShot struct {
	PicturePrompt string
	MotionPrompt  string
	NarrationTh   string
}

// AssignCastRequest asks who of the cast is IN each shot of a video that already has its shots.
type AssignCastRequest struct {
	Idea  string
	Shots []AssignShot
	Cast  []CastNote
}

// CastAssignment is, per shot (in order), the names of the cast members in it. An empty list is a
// real answer: nobody from the cast is in that shot.
type CastAssignment struct {
	Shots   [][]string
	CostUSD float64
	Model   string
}

const assignCastSystem = `You decide WHO of a video's cast is in each shot, so each shot's starting picture is made with the reference pictures of exactly those members. You reply with JSON only: no prose, no markdown, no code fences.

The JSON has this shape:
{"shots": [{"cast": [string]}]}

Rules:
- "shots" has exactly one entry per shot, in the order given.
- "cast" lists names of cast members, spelled EXACTLY as in the CAST list, who must be drawn in that shot's starting picture. Use no other name.
- A member is in a shot when the shot's picture description shows it, or when what the shot is about (its motion and narration) needs it drawn. A prop that the picture description does not show and the story does not need there is NOT in the shot.
- Leave out everyone the shot does not show: a reference picture of someone absent makes the picture model draw them. An empty list is correct for a shot that shows none of the cast (a diagram, an empty place, a different subject).
- Never add a member only because the story is about them in general; judge each shot on its own description. The lead character is not in every shot by default.
- Descriptions may call a member by a plain role word instead of its name ("the lead character", "the spacecraft", "the bottle"): match by what it is, using the member's role and note. A member with a call name is written with exactly those words in the descriptions (for example "the older sister"): match it by them.`

// assignCastPrompt starts with "Assign the cast." (the fake model keys on it).
func assignCastPrompt(r AssignCastRequest) string {
	var s strings.Builder
	s.WriteString("Assign the cast.\n\n")
	if idea := strings.TrimSpace(r.Idea); idea != "" {
		fmt.Fprintf(&s, "The owner's idea (any language): %s\n\n", idea)
	}
	s.WriteString(strings.TrimPrefix(userCastBlock(r.Cast), "\n"))
	s.WriteString("\nThe shots, in order:\n")
	for i, sh := range r.Shots {
		fmt.Fprintf(&s, "%d. Picture: %s\n", i+1, strings.TrimSpace(sh.PicturePrompt))
		if m := strings.TrimSpace(sh.MotionPrompt); m != "" {
			fmt.Fprintf(&s, "   Motion: %s\n", m)
		}
		if n := strings.TrimSpace(sh.NarrationTh); n != "" {
			fmt.Fprintf(&s, "   Narration (Thai): %s\n", n)
		}
	}
	fmt.Fprintf(&s, "\nThere are %d shot(s). Reply with the JSON only: one entry in \"shots\" per shot.", len(r.Shots))
	return s.String()
}

// parseCastAssignment reads the reply: one entry per shot, and only names that are in the cast (a
// stranger is dropped, never guessed; an entry without a list is a bad reply and is retried).
func parseCastAssignment(raw string, shots int, cast []CastNote) (CastAssignment, error) {
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return CastAssignment{}, errors.New("the model did not answer with JSON")
	}
	var r struct {
		Shots []struct {
			Cast *[]string `json:"cast"`
		} `json:"shots"`
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &r); err != nil {
		return CastAssignment{}, fmt.Errorf("the model's JSON could not be read: %w", err)
	}
	if len(r.Shots) != shots {
		return CastAssignment{}, fmt.Errorf("\"shots\" has %d entries, it needs exactly one per shot (%d)", len(r.Shots), shots)
	}
	var names []string
	for _, c := range storyCast(cast) {
		names = append(names, c.Name)
	}
	out := make([][]string, shots)
	for i, s := range r.Shots {
		if s.Cast == nil {
			return CastAssignment{}, fmt.Errorf("shot %d has no \"cast\" list (use an empty list for none)", i+1)
		}
		out[i] = knownNames(*s.Cast, names)
		if out[i] == nil {
			out[i] = []string{}
		}
	}
	return CastAssignment{Shots: out}, nil
}

// AssignCast asks the script model who of the cast is in each shot. It saves nothing.
func (w *Writer) AssignCast(ctx context.Context, r AssignCastRequest) (CastAssignment, error) {
	llm, model, err := w.scriptModel(ctx)
	if err != nil {
		return CastAssignment{}, err
	}
	return assignCastFrom(ctx, llm, model, r)
}

func assignCastFrom(ctx context.Context, llm generate.LLM, model string, r AssignCastRequest) (CastAssignment, error) {
	req := generate.LLMRequest{Model: model, System: assignCastSystem, Prompt: assignCastPrompt(r), MaxTokens: 1500, Temperature: 0.2}
	res, spent, err := askTwice(ctx, llm, req, func(s string) (CastAssignment, error) {
		return parseCastAssignment(s, len(r.Shots), r.Cast)
	})
	if err != nil {
		return CastAssignment{}, err
	}
	res.CostUSD, res.Model = spent, model
	return res, nil
}
