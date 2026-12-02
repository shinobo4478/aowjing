package scriptwriter

import (
	"strings"
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

func TestValidMode(t *testing.T) {
	for s, want := range map[string]bool{
		"": true, "general": true, "product": true, "film": true,
		"Product": false, "ad": false, " ": false,
	} {
		if got := ValidMode(s); got != want {
			t.Errorf("ValidMode(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestSystemForAddsOnlyWhatTheBriefNeeds(t *testing.T) {
	tests := []struct {
		name       string
		brief      Brief
		has        []string
		hasNot     []string
		samePrompt bool // identical to the standing prompt
	}{
		{"plain brief is the standing prompt", Brief{}, nil, nil, true},
		{"general mode adds nothing", Brief{Mode: ModeGeneral, VideoStyle: "3d"}, nil, nil, true},
		{"product mode", Brief{Mode: ModeProduct},
			[]string{"PRODUCT VIDEO", "ONLY in the states listed", "the product"},
			[]string{"SHORT FILM", "PHOTOGRAPHIC", "CAST:"}, false},
		{"film mode", Brief{Mode: ModeFilm},
			[]string{"SHORT FILM", "PUNCHLINE", "No dialogue"},
			[]string{"PRODUCT VIDEO"}, false},
		{"realistic style", Brief{VideoStyle: "realistic"},
			[]string{"PHOTOGRAPHIC LIVE ACTION"}, []string{"PRODUCT VIDEO"}, false},
		{"cast", Brief{Cast: []CastNote{{Role: "hero", Name: "พี่แบด"}}},
			[]string{"CAST:", "the lead character"}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := systemFor(tt.brief)
			if !strings.HasPrefix(got, systemPrompt) {
				t.Fatal("the standing prompt must stay at the front")
			}
			if tt.samePrompt && got != systemPrompt {
				t.Errorf("expected the standing prompt unchanged, got %d extra bytes", len(got)-len(systemPrompt))
			}
			for _, w := range tt.has {
				if !strings.Contains(got, w) {
					t.Errorf("system prompt lacks %q", w)
				}
			}
			for _, w := range tt.hasNot {
				if strings.Contains(got, w) {
					t.Errorf("system prompt should not contain %q", w)
				}
			}
		})
	}
}

// The writer tells the model to call the hero "the lead character"; the picture
// step names the picture with the same words. If either side changes, the two
// must change together or the image model gets a prompt that does not match.
func TestCastWordsMatchThePicturePrompt(t *testing.T) {
	picture := studio.Recipe{}.KeyframePrompt("x", 0, []studio.CastRef{
		{Role: studio.RoleHero, Name: "n", Pictures: 1},
	}, false)
	if !strings.Contains(picture, "the lead character") {
		t.Fatalf("the picture prompt no longer says 'the lead character':\n%s", picture)
	}
	if !strings.Contains(castRules, "the lead character") {
		t.Error("castRules must tell the model to say 'the lead character'")
	}
}

func TestUserPromptCastAndProduct(t *testing.T) {
	b := Brief{
		Topic: "x y z", Shots: 3, Seconds: 4, Mode: ModeProduct,
		Cast: []CastNote{
			{Role: "hero", Name: "พี่แบด", Note: "ชุดแดง"},
			{Role: "prop", Name: "ไม้แบด"},
		},
		Product: &ProductNote{Name: "กระติกม่วง", Note: "เก็บความเย็น", States: []string{"cap closed", "cap open", ""}},
	}
	p := userPrompt(b)
	for _, want := range []string{
		`- hero: "พี่แบด" (ชุดแดง)`,
		`- prop: "ไม้แบด"`,
		"PRODUCT:",
		"Owner's note (the only claims the video may make): เก็บความเย็น",
		`for these states: "cap closed", "cap open".`,
		"1 more picture(s) have no state written",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("user prompt lacks %q:\n%s", want, p)
		}
	}
	if !strings.HasSuffix(p, "Reply with the JSON only.") {
		t.Error("the reply instruction must stay last")
	}

	// No note: the model is told to claim nothing.
	b.Product.Note = ""
	if p := userPrompt(b); !strings.Contains(p, "so make no claims about the product") {
		t.Errorf("a product without a note must say to make no claims:\n%s", p)
	}

	// No cast and no product: the prompt is as before.
	plain := userPrompt(Brief{Topic: "x y z", Shots: 3, Seconds: 4})
	if strings.Contains(plain, "CAST") || strings.Contains(plain, "PRODUCT") {
		t.Errorf("a plain brief must not mention cast or product:\n%s", plain)
	}
}

func TestBriefValidateModes(t *testing.T) {
	ok := Brief{Topic: "a topic", Shots: 3, Seconds: 4}
	tests := []struct {
		name      string
		mutate    func(*Brief)
		wantField string
	}{
		{"general", func(b *Brief) {}, ""},
		{"film", func(b *Brief) { b.Mode = ModeFilm }, ""},
		{"unknown mode", func(b *Brief) { b.Mode = "ad" }, "mode"},
		{"product mode needs a product", func(b *Brief) { b.Mode = ModeProduct }, "productId"},
		{"product mode with a product", func(b *Brief) {
			b.Mode = ModeProduct
			b.Product = &ProductNote{Name: "p", States: []string{"a"}}
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := ok
			tt.mutate(&b)
			errs := b.Validate()
			if tt.wantField == "" {
				if len(errs) != 0 {
					t.Fatalf("want valid, got %v", errs)
				}
				return
			}
			if _, has := errs[tt.wantField]; !has {
				t.Fatalf("want an error on %q, got %v", tt.wantField, errs)
			}
		})
	}
}

func TestSystemForFlatStyleAndStyleReferences(t *testing.T) {
	got := systemFor(Brief{VideoStyle: "2d"})
	if !strings.Contains(got, "FLAT 2D EDUCATIONAL ANIMATION") {
		t.Error("a 2d profile must get the flat rules")
	}
	if strings.Contains(systemFor(Brief{VideoStyle: "3d"}), "FLAT 2D") {
		t.Error("other styles must not get the flat rules")
	}
	// A style reference is not a story character: with only that in the cast the
	// writer is told nothing about a cast.
	onlyStyle := Brief{VideoStyle: "2d", Cast: []CastNote{{Role: "style", Name: "Frame"}}}
	if strings.Contains(systemFor(onlyStyle), "CAST:") || userCastBlock(onlyStyle.Cast) != "" {
		t.Error("a style reference alone must not produce a cast section")
	}
	withHero := Brief{Cast: []CastNote{{Role: "style", Name: "Frame"}, {Role: "hero", Name: "Mo"}}}
	block := userCastBlock(withHero.Cast)
	if !strings.Contains(block, `hero: "Mo"`) || strings.Contains(block, "Frame") {
		t.Errorf("the cast block should list the hero and hide the style reference:\n%s", block)
	}
}

// The 2D rules keep the scene to a bare background and put the icons of an idea
// that happens inside the character ON the character (found on a real draft: a
// bathroom scale in the scene, copied in front of every shot, fought the shot's
// own picture).
func TestFlatRulesKeepSceneToBackgroundAndLayerIdeasOnTheCharacter(t *testing.T) {
	got := systemFor(Brief{VideoStyle: "2d", Mode: ModeExplainer})
	for _, want := range []string{
		`"scene" (this replaces the scene rule above) is ONLY the background`,
		"no negative such as",
		"draw it on the character",
		"never set beside it as a separate diagram",
		"the starting picture is the moment before the action",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the 2d rules lost %q", want)
		}
	}
	if strings.Contains(systemFor(Brief{VideoStyle: "3d"}), "ONLY the background") {
		t.Error("other styles keep the place-style scene")
	}
}

// A call name is what tells two similar characters apart: the writer is shown it beside the member, told
// to use exactly those words (the picture step names the picture with the same words), and a member
// without one is written as before.
func TestCastCallNameReachesTheWriter(t *testing.T) {
	cast := []CastNote{
		{Role: "hero", Name: "มะลิ", Call: "the older sister"},
		{Role: "costar", Name: "ดอกไม้", Note: "pink dress", Call: "the younger sister"},
		{Role: "prop", Name: "ตุ๊กตา"},
	}
	p := userPrompt(Brief{Topic: "t", Shots: 2, Seconds: 4, Cast: cast})
	for _, want := range []string{
		`- hero: "มะลิ" | call name in the English fields: "the older sister"`,
		`- costar: "ดอกไม้" (pink dress) | call name in the English fields: "the younger sister"`,
		`- prop: "ตุ๊กตา"` + "\n",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("user prompt lacks %q:\n%s", want, p)
		}
	}
	if sys := systemFor(Brief{Cast: cast}); !strings.Contains(sys, "CALL NAME") || !strings.Contains(sys, "exactly those words") {
		t.Errorf("the cast rules must tell the writer to use the call names:\n%s", sys)
	}
	// The picture step names each picture with the same words.
	picture := studio.Recipe{}.KeyframePrompt("x", 0, []studio.CastRef{{Role: studio.RoleHero, Name: "มะลิ", Call: "the older sister", Pictures: 1}}, false)
	if !strings.Contains(picture, `"มะลิ", the older sister.`) {
		t.Errorf("the picture prompt must use the call name:\n%s", picture)
	}
}

// The channel's tone and pacing reach every prompt that tells the model about the channel, and the system
// prompt says how they rank against the studio's rules; a channel with neither reads exactly as before.
func TestStoryToneAndPacingReachTheWriter(t *testing.T) {
	b := Brief{Topic: "t", Shots: 2, Seconds: 4, ProfileName: "ช่องหมี", Niche: "kids",
		StoryTone: "ขี้เล่น พูดกับผู้ชมเหมือนเพื่อน", StoryPacing: "ฮุคใน 3 วินาที ช็อตละหนึ่งไอเดีย"}
	for name, p := range map[string]string{
		"draft":    userPrompt(b),
		"revise":   revisePrompt(ReviseRequest{Instruction: "x", Brief: b}),
		"review":   reviewPrompt(ReviewRequest{Brief: b}),
		"proposal": briefBlock(b),
	} {
		for _, want := range []string{
			"TONE of its storytelling",
			"ขี้เล่น พูดกับผู้ชมเหมือนเพื่อน",
			"PACING of its storytelling",
			"ฮุคใน 3 วินาที ช็อตละหนึ่งไอเดีย",
		} {
			if !strings.Contains(p, want) {
				t.Errorf("%s prompt lacks %q:\n%s", name, want, p)
			}
		}
	}
	sys := systemFor(b)
	if !strings.Contains(sys, "STORYTELLING STYLE") || !strings.Contains(sys, "never override a length") {
		t.Errorf("the system prompt must carry the style rules:\n%s", sys)
	}
	// Only a tone, or only a pacing, is enough.
	if !strings.Contains(systemFor(Brief{StoryPacing: "fast"}), "STORYTELLING STYLE") || !strings.Contains(systemFor(Brief{StoryTone: "dry"}), "STORYTELLING STYLE") {
		t.Error("either one alone turns the style rules on")
	}
	// A channel with neither: no rules, no lines.
	plain := Brief{Topic: "t", Shots: 2, Seconds: 4, ProfileName: "ช่องหมี", Niche: "kids"}
	if strings.Contains(systemFor(plain), "STORYTELLING STYLE") || strings.Contains(userPrompt(plain), "storytelling") {
		t.Error("a channel without a tone or pacing must read as before")
	}
	// A tone alone still makes the channel block (a profile with no other notes).
	if got := channelBlock(Brief{StoryTone: "dry"}); !strings.HasPrefix(got, "The channel this is for:\n") || !strings.Contains(got, "dry") {
		t.Errorf("tone alone: %q", got)
	}
}
