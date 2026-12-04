package codefilms

import (
	"os"
	"strings"
	"testing"
)

const treatmentSample = `# น้ำบนดาวอังคาร (Water on Mars) — Treatment

Style: Scale Zoom Explainer.

## 1. Three candidate structures

1. **The water hunt.** Mars looks dry.

## 2. Logline and arc

A small lens-eyed guide asks where the water of the "dry red planet" went, and finds it *frozen* at the pole.

- **Setup (0–10 s):** one red dot.
`

const factsSample = `| Claim | Source |
|---|---|
| Mars is 6,780 km | NASA JPL — https://www.jpl.nasa.gov/a ; NASA — https://science.nasa.gov/mars/facts/ |
| Jezero | NASA JPL — https://www.jpl.nasa.gov/a |
| Water | PNAS (2024) — https://pmc.ncbi.nlm.nih.gov/articles/PMC1 ; UC Berkeley — https://news.berkeley.edu/x/). |
`

const creditsSample = `น้ำบนดาวอังคาร — credits

CODE
  flat.js is adapted from the Lemo-Opuscar library, MIT License.
  The MIT notice is in the library's LICENSE file (C:/Users/Someone/lemo-opuscar/LICENSE); keep it.
  Built from /c/Users/someone/project by a script.

FONTS
  Jost — Owen Earl
`

func TestTitleFrom(t *testing.T) {
	cases := map[string]string{
		treatmentSample:               "น้ำบนดาวอังคาร (Water on Mars)",
		"# Plain title\n":             "Plain title",
		"# Moon - treatment\n":        "Moon",
		"no heading\n## Sub\n":        "",
		"# A — B — Treatment\nbody\n": "A — B",
	}
	for in, want := range cases {
		if got := TitleFrom(in); got != want {
			t.Errorf("TitleFrom(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoglineFrom(t *testing.T) {
	got := LoglineFrom(treatmentSample)
	want := `A small lens-eyed guide asks where the water of the "dry red planet" went, and finds it frozen at the pole.`
	if got != want {
		t.Fatalf("got %q", got)
	}
	if LoglineFrom("# T\n\nno logline here\n") != "" {
		t.Fatal("a treatment without a logline heading gives none")
	}
}

func TestSourcesFrom(t *testing.T) {
	got := SourcesFrom(factsSample)
	want := []string{"https://www.jpl.nasa.gov/a", "https://science.nasa.gov/mars/facts/", "https://pmc.ncbi.nlm.nih.gov/articles/PMC1", "https://news.berkeley.edu/x/"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %q", got)
	}
}

func TestPublicCreditsDropsLocalPaths(t *testing.T) {
	got := PublicCredits(creditsSample)
	if strings.Contains(got, "Users") || strings.Contains(got, "LICENSE file") {
		t.Fatalf("a local path was kept:\n%s", got)
	}
	if !strings.Contains(got, "MIT License") || !strings.Contains(got, "Jost — Owen Earl") {
		t.Fatalf("lost a public line:\n%s", got)
	}
}

func TestDraftDescription(t *testing.T) {
	d := DraftDescription(treatmentSample, factsSample, creditsSample)
	for _, want := range []string{"A small lens-eyed guide", "แหล่งอ้างอิง · Sources\nhttps://www.jpl.nasa.gov/a", "Jost — Owen Earl"} {
		if !strings.Contains(d, want) {
			t.Fatalf("missing %q in\n%s", want, d)
		}
	}
	if strings.Contains(d, "C:/") {
		t.Fatal("a local path reached the description")
	}
	// Too long: the credits go first, then sources, never past YouTube's limit.
	long := strings.Repeat("ยาว", 1000) // 9000 bytes of credits
	d = DraftDescription(treatmentSample, factsSample, long)
	if len(d) > MaxDescriptionBytes || strings.Contains(d, "ยาว") || !strings.Contains(d, "Sources") {
		t.Fatalf("len %d:\n%.200s", len(d), d)
	}
}

func TestFolderProblem(t *testing.T) {
	for _, ok := range []string{"mars-water", "น้ำบนดาวอังคาร", "a b"} {
		if p := FolderProblem(ok); p != "" {
			t.Errorf("%q refused: %s", ok, p)
		}
	}
	for _, bad := range []string{"", "a/b", `a\b`, "C:", "..", strings.Repeat("x", 101)} {
		if FolderProblem(bad) == "" {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The owner's real folder, when this machine has it: no local path reaches the draft.
func TestDraftForOwnersFilm(t *testing.T) {
	dir := `H:\Workspace\opuscar-project\mars-water\`
	read := func(name string) string {
		b, err := os.ReadFile(dir + name)
		if err != nil {
			t.Skip("the mars-water folder is not on this machine")
		}
		return string(b)
	}
	tr, facts, credits := read("TREATMENT.md"), read("FACTS.md"), read("CREDITS")
	if got := TitleFrom(tr); got != "น้ำบนดาวอังคาร (Water on Mars)" {
		t.Fatalf("title %q", got)
	}
	d := DraftDescription(tr, facts, credits)
	if strings.Contains(d, "Users") || len(d) > MaxDescriptionBytes || len(SourcesFrom(facts)) < 8 {
		t.Fatalf("draft:\n%s", d)
	}
	t.Logf("%d bytes:\n%s", len(d), d)
}
