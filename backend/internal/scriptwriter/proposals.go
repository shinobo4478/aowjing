package scriptwriter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// Proposals for a workflow (internal/workflows): after a draft exists, the same LLM
// route proposes the CAST the story needs and alternative SCENES, as text. The owner
// then makes a picture of each and chooses; nothing here makes a picture.

// CastRoles a proposal may use (a style reference is the owner's own picture, never
// proposed).
// proposalRoles are the roles a proposed cast member may have. NOT "place": the places of the film
// are planned in the scene step (several allowed, each shot in one of them); a place in the cast too
// would put a second, different picture of the same place into every shot.
var proposalRoles = map[string]bool{"hero": true, "costar": true, "prop": true}

const (
	maxNameRunes     = 40
	maxNoteRunes     = 200
	maxPictureRunes  = 600
	maxProposedScene = 600
)

// CastProposal is one subject proposed for the cast.
type CastProposal struct {
	Role      string // hero | costar | prop | place
	Name      string // short, in the owner's language
	Note      string // English, what must stay fixed (sent to the picture model as typed)
	PictureEn string // English: a reference picture of this subject alone
	PictureTh string
	// Call is the member's call name: the English words every English prompt uses for it ("the older sister").
	// "" when the model gave none usable (too long, Thai letters, or the same as another member's).
	Call string
}

// CastRequest asks for a cast.
type CastRequest struct {
	Brief    Brief // profile name, niche, notes and style
	Idea     string
	Scene    string   // the draft's scene (English), may be ""
	Shots    []string // the shots' picture prompts (English)
	Existing []CastNote
	Max      int // at most this many members (the profile's cast has room for it)
	// Review: the video is a one-clip product review (see reviewRules): propose exactly ONE member, the
	// person who reviews. The product is real and comes from its own pictures, so it is never proposed.
	Review bool
}

// CastProposals is the proposal and what it cost.
type CastProposals struct {
	Members []CastProposal
	CostUSD float64
	Model   string
}

// SceneOption is one proposed scene: the place only, English with its Thai twin.
type SceneOption struct {
	Scene   string
	SceneTh string
}

// ScenesRequest asks for alternative scenes.
type ScenesRequest struct {
	Brief Brief
	Idea  string
	Scene string   // the draft's own scene, so the new ones differ from it
	Shots []string // the shots' picture prompts, so the places fit the story
	Count int
}

// ScenesProposal is the options and what the call cost.
type ScenesProposal struct {
	Scenes  []SceneOption
	CostUSD float64
	Model   string
}

const castSystem = `You design the recurring CAST of a short vertical video: the few subjects whose look must stay the same from shot to shot (a person, an animal, an object). You reply with JSON only: no prose, no markdown, no code fences.

The JSON has this shape:
{"members": [{"role": string, "name": string, "callName": string, "note": string, "picturePrompt": string, "picturePromptTh": string}]}

Rules:
- Propose only what the story needs, as few as possible, never more than the number asked. Never invent a subject that no shot uses. Do not repeat a subject that is already in the existing cast.
- "role" is one of: "hero" (the lead character; at most one), "costar" (another character: a person or an animal), "prop" (an object that must look the same every time). NEVER propose a place or location: the places of the video are planned in a separate step.
- "name": a short name for the owner to read, in the language of the owner's idea (Thai if the idea is Thai).
- "callName": English, two to four words starting with "the": the words every English prompt of the video will use for this member, saying what it is in THIS story ("the older sister", "the coach", "the spacecraft", "the green bottle"), never a name and never its looks in detail. Every member's call name differs from every other member's, and from the call names of the existing cast. Two members of the same kind must be told apart by it ("the older sister" and "the younger sister", never "the sister" twice).
- "note": English, at most 150 characters: only what must stay fixed and can be seen (clothes and their colours, hair, build, a state such as "cap open"). It is sent to the picture model exactly as written. No Thai letters.
- "picturePrompt": English. A reference picture of THIS subject ALONE: a person or an animal standing facing the camera, full body, relaxed neutral pose, on a plain neutral light background; an object alone on a plain background, shown in the state the story needs; a place with nobody in it. One subject per picture. Describe the look concretely (age, build, clothes, colours, material). No text, logos or readable writing anywhere. Never write a negative ("no", "not", "without", "empty"). Never use a style word ("photo", "photograph", "3D", "cartoon", "illustration", "realistic", "cinematic"): the studio adds the style itself.
- PEOPLE ARE THAI by default. Unless the owner's idea or the channel notes name another origin, every PERSON (a hero or a co-star who is a person) has a Thai appearance, and you say so in both "picturePrompt" and "note" ("a Thai man in his fifties", "a Thai woman with long black hair"). Never leave a person's origin unstated: the picture model would choose one.
- "picturePromptTh": a faithful, natural Thai rendering of "picturePrompt", nothing added and nothing left out.
- Everything except "name" and "picturePromptTh" is written in English, whatever language the idea is in.`

const scenesSystem = `You propose alternative SCENES for a short vertical video: the single place where ALL its shots happen. You reply with JSON only: no prose, no markdown, no code fences.

The JSON has this shape:
{"scenes": [{"scene": string, "sceneTh": string}]}

Rules:
- Each scene is one or two sentences describing the PLACE only: the room or setting, where the main furniture or objects stand, the lighting and the time of day. Make it concrete and visual.
- No people or animals in it. No camera framing or shot size ("wide view", "close-up"). No style word ("photo", "3D", "cartoon", "realistic", "cinematic"). Never a negative ("no", "not", "without", "nothing", "empty").
- Every option must fit the story (the shots are given) and the options must differ clearly from each other and from the current scene: a different place, or clearly different light or time of day.
- "scene" is English with no Thai letters. "sceneTh" is a faithful, natural Thai rendering of it.`

func shotsBlock(shots []string) string {
	var b strings.Builder
	for i, s := range shots {
		fmt.Fprintf(&b, "- Shot %d: %s\n", i+1, strings.TrimSpace(s))
	}
	return b.String()
}

func briefBlock(b Brief) string {
	if block := channelBlock(b); block != "" {
		return "\n" + block
	}
	return ""
}

// castPrompt starts with "Propose the cast." which is also how the fake model (local
// dev) recognises it.
func castPrompt(r CastRequest) string {
	var s strings.Builder
	s.WriteString("Propose the cast.\n\n")
	fmt.Fprintf(&s, "The owner's idea (any language): %s\n", strings.TrimSpace(r.Idea))
	if r.Scene != "" {
		fmt.Fprintf(&s, "\nThe scene: %s\n", r.Scene)
	}
	if len(r.Shots) > 0 {
		s.WriteString("\nThe shots (their starting pictures):\n")
		s.WriteString(shotsBlock(r.Shots))
	}
	s.WriteString(briefBlock(r.Brief))
	if len(r.Existing) > 0 {
		s.WriteString("\nThe cast that already exists (do not propose these again):\n")
		for _, c := range r.Existing {
			if c.Call != "" {
				fmt.Fprintf(&s, "- %s: %q, call name %q\n", c.Role, c.Name, c.Call)
			} else {
				fmt.Fprintf(&s, "- %s: %q\n", c.Role, c.Name)
			}
		}
	}
	if r.Review {
		s.WriteString("\nThis video is a ONE-CLIP PRODUCT REVIEW by a person talking to the camera like a creator filming on a phone. Propose EXACTLY ONE member: role \"hero\", the person who reviews the product (a believable everyday person who fits the channel: age, build, hair and clothes described concretely, looking relaxed and friendly). Do NOT propose the product or any prop: the real product comes from its own pictures. Do not propose a second person.\n")
		fmt.Fprintf(&s, "\nPropose exactly 1 member.\nReply with the JSON only.")
		return s.String()
	}
	fmt.Fprintf(&s, "\nPropose at most %d member(s).\nReply with the JSON only.", r.Max)
	return s.String()
}

// scenesPrompt starts with "Propose scenes." (the fake model keys on it).
func scenesPrompt(r ScenesRequest) string {
	var s strings.Builder
	s.WriteString("Propose scenes.\n\n")
	fmt.Fprintf(&s, "The owner's idea (any language): %s\n", strings.TrimSpace(r.Idea))
	if r.Scene != "" {
		fmt.Fprintf(&s, "\nThe current scene (make the new ones different from it): %s\n", r.Scene)
	}
	if len(r.Shots) > 0 {
		s.WriteString("\nThe shots (their starting pictures):\n")
		s.WriteString(shotsBlock(r.Shots))
	}
	s.WriteString(briefBlock(r.Brief))
	fmt.Fprintf(&s, "\nPropose exactly %d scenes.\nReply with the JSON only.", r.Count)
	return s.String()
}

// rawCastMember is one member as the model wrote it.
type rawCastMember struct {
	Role            string `json:"role"`
	Name            string `json:"name"`
	CallName        string `json:"callName"`
	Note            string `json:"note"`
	PicturePrompt   string `json:"picturePrompt"`
	PicturePromptTh string `json:"picturePromptTh"`
}

// parseCast reads the model's reply. A usable member has a known role, a name, an
// English note and picture prompt without Thai letters, and a Thai twin of the picture
// prompt. A second hero becomes a co-star; members past max are dropped; a reply with
// none usable is an error.
func parseCast(raw string, max int, existing []CastNote) ([]CastProposal, error) {
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model did not answer with JSON")
	}
	var r struct {
		Members []rawCastMember `json:"members"`
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &r); err != nil {
		return nil, fmt.Errorf("the model's JSON could not be read: %w", err)
	}
	var out []CastProposal
	hero := false
	var problems []string
	for i, m := range r.Members {
		p := CastProposal{
			Role: strings.TrimSpace(m.Role), Name: strings.TrimSpace(m.Name), Note: strings.TrimSpace(m.Note),
			PictureEn: strings.TrimSpace(m.PicturePrompt), PictureTh: strings.TrimSpace(m.PicturePromptTh),
		}
		switch {
		case !proposalRoles[p.Role]:
			problems = append(problems, fmt.Sprintf("member %d has an unknown role", i+1))
		case p.Name == "" || utf8.RuneCountInString(p.Name) > maxNameRunes:
			problems = append(problems, fmt.Sprintf("member %d has no usable name", i+1))
		case p.PictureEn == "" || hasThai(p.PictureEn) || utf8.RuneCountInString(p.PictureEn) > maxPictureRunes:
			problems = append(problems, fmt.Sprintf("member %d: picturePrompt must be English and non-empty", i+1))
		case hasThai(p.Note) || utf8.RuneCountInString(p.Note) > maxNoteRunes:
			problems = append(problems, fmt.Sprintf("member %d: note must be English and short", i+1))
		case !hasThai(p.PictureTh):
			problems = append(problems, fmt.Sprintf("member %d: picturePromptTh has no Thai text", i+1))
		default:
			if p.Role == "hero" {
				if hero {
					p.Role = "costar" // one lead character only
				}
				hero = true
			}
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		if len(problems) > 0 {
			return nil, errors.New(strings.Join(problems, "; "))
		}
		return nil, errors.New("the model proposed no cast")
	}
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	keepCallNames(out, r.Members, existing)
	return out, nil
}

// keepCallNames sets each proposal's call name from the reply when it is usable: it passes the studio's check
// (English, short, no quotes) and is not the same as an existing member's or an earlier proposal's. A call name
// that is not usable is left empty: the owner can type one, and Draft / the fit to the cast can give one later.
func keepCallNames(out []CastProposal, raw []rawCastMember, existing []CastNote) {
	calls := map[string]string{} // name -> call name, from the reply
	for _, m := range raw {
		calls[strings.TrimSpace(m.Name)] = strings.TrimSpace(m.CallName)
	}
	taken := func(c string, upto int) bool {
		for _, e := range existing {
			if studio.SameCallName(e.Call, c) {
				return true
			}
		}
		for j := 0; j < upto; j++ {
			if studio.SameCallName(out[j].Call, c) {
				return true
			}
		}
		return false
	}
	for i := range out {
		c := calls[out[i].Name]
		if c == "" || studio.CallNameProblem(c) != "" || taken(c, i) {
			continue
		}
		out[i].Call = c
	}
}

// parseScenes reads the model's reply: English scenes with no Thai letters and a Thai
// twin each; unusable ones are dropped, none usable is an error.
func parseScenes(raw string, count int) ([]SceneOption, error) {
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model did not answer with JSON")
	}
	var r struct {
		Scenes []struct {
			Scene   string `json:"scene"`
			SceneTh string `json:"sceneTh"`
		} `json:"scenes"`
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &r); err != nil {
		return nil, fmt.Errorf("the model's JSON could not be read: %w", err)
	}
	var out []SceneOption
	for _, s := range r.Scenes {
		o := SceneOption{Scene: strings.TrimSpace(s.Scene), SceneTh: strings.TrimSpace(s.SceneTh)}
		if o.Scene == "" || hasThai(o.Scene) || utf8.RuneCountInString(o.Scene) > maxProposedScene || !hasThai(o.SceneTh) {
			continue
		}
		out = append(out, o)
	}
	if len(out) == 0 {
		return nil, errors.New("the model proposed no usable scene (English with a Thai twin)")
	}
	if count > 0 && len(out) > count {
		out = out[:count]
	}
	return out, nil
}

// askTwice runs one request, parses, and asks once more (told what was wrong) if the
// reply cannot be used. Both costs are added.
func askTwice[T any](ctx context.Context, llm generate.LLM, req generate.LLMRequest, parse func(string) (T, error)) (T, float64, error) {
	var zero T
	var spent float64
	var lastErr error
	base := req.Prompt
	for attempt := 0; attempt < 2; attempt++ {
		res, err := llm.Complete(ctx, req)
		if err != nil {
			return zero, spent, err
		}
		spent += res.CostUSD
		v, perr := parse(res.Text)
		if perr == nil {
			return v, spent, nil
		}
		lastErr = perr
		req.Prompt = base + "\n\nYour previous reply could not be used (" + perr.Error() + "). Reply again with the JSON only."
	}
	return zero, spent, fmt.Errorf("the proposal could not be used after two tries: %w", lastErr)
}

func castFrom(ctx context.Context, llm generate.LLM, model string, r CastRequest) (CastProposals, error) {
	req := generate.LLMRequest{Model: model, System: castSystem, Prompt: castPrompt(r), MaxTokens: 3000, Temperature: 0.7}
	members, spent, err := askTwice(ctx, llm, req, func(s string) ([]CastProposal, error) { return parseCast(s, r.Max, r.Existing) })
	if err != nil {
		return CastProposals{}, err
	}
	return CastProposals{Members: members, CostUSD: spent, Model: model}, nil
}

func scenesFrom(ctx context.Context, llm generate.LLM, model string, r ScenesRequest) (ScenesProposal, error) {
	req := generate.LLMRequest{Model: model, System: scenesSystem, Prompt: scenesPrompt(r), MaxTokens: 2000, Temperature: 0.8}
	scenes, spent, err := askTwice(ctx, llm, req, func(s string) ([]SceneOption, error) { return parseScenes(s, r.Count) })
	if err != nil {
		return ScenesProposal{}, err
	}
	return ScenesProposal{Scenes: scenes, CostUSD: spent, Model: model}, nil
}

// scriptModel is the model the proposals use: the owner's script model setting, else
// the default.
func (w *Writer) scriptModel(ctx context.Context) (generate.LLM, string, error) {
	llm, err := w.llm(ctx)
	if err != nil {
		return nil, "", err
	}
	model, err := w.setting(ctx, "scriptModel")
	if err != nil {
		return nil, "", err
	}
	if model == "" {
		model = DefaultModel
	}
	return llm, model, nil
}

// ProposeCast proposes the cast a drafted video needs.
func (w *Writer) ProposeCast(ctx context.Context, r CastRequest) (CastProposals, error) {
	llm, model, err := w.scriptModel(ctx)
	if err != nil {
		return CastProposals{}, err
	}
	return castFrom(ctx, llm, model, r)
}

// ProposeScenes proposes alternative scenes for a drafted video.
func (w *Writer) ProposeScenes(ctx context.Context, r ScenesRequest) (ScenesProposal, error) {
	llm, model, err := w.scriptModel(ctx)
	if err != nil {
		return ScenesProposal{}, err
	}
	return scenesFrom(ctx, llm, model, r)
}
