package videos

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/scriptwriter"
)

// fitDrafter drafts two shots (the second told as two beats) and gives the hero a call name; its fit names the
// co-star, rewrites shot 2 (its beats) and puts both members in shot 1.
type fitDrafter struct {
	Drafter
	got *scriptwriter.FitCastRequest
}

func (fitDrafter) Draft(_ context.Context, b scriptwriter.Brief) (scriptwriter.Draft, error) {
	return scriptwriter.Draft{
		Title: "Fit", Scene: "A room.", SceneTh: "ห้อง",
		CallNames: map[string]string{"Soju": "the dog", "Nobody": "the ghost"},
		Shots: []scriptwriter.Shot{
			{PicturePrompt: "The dog sits.", MotionPrompt: "The dog yawns.", MotionPromptTh: "หาว", Seconds: 5, Cast: []string{"Soju"}},
			{PicturePrompt: "A bag lies.", Seconds: 6, Cast: []string{}, Beats: []scriptwriter.Beat{
				{Prompt: "It sways.", PromptTh: "แกว่ง", Seconds: 3}, {Prompt: "Hard cut to the bag.", PromptTh: "ตัด", Seconds: 3, Say: "ถุง"}}},
		},
	}, nil
}

func (d fitDrafter) FitCast(_ context.Context, r scriptwriter.FitCastRequest) (scriptwriter.CastFit, error) {
	*d.got = r
	return scriptwriter.CastFit{
		CallNames: map[string]string{"Mali": "the girl", "Soju": "the cat"}, // Soju already has one: ignored
		Shots: []scriptwriter.FitShotResult{
			{Cast: []string{"Soju", "Mali"}},
			{Cast: []string{"Mali"}, Rewritten: true, PicturePrompt: "The girl holds the bag.", PicturePromptTh: "เด็กหญิงถือถุง",
				Beats: []scriptwriter.FitBeat{{Prompt: "The girl swings the bag.", PromptTh: "แกว่งถุง"}, {Prompt: "Hard cut to the girl.", PromptTh: "ตัดไปเด็ก"}}},
		},
		CostUSD: 0.02, Model: "stub",
	}, nil
}

// TestFitCastAgainstPostgres: a draft gives a ticked member its call name and records its cast (not stale); adding a
// member makes the video stale; fit-cast saves the new call name (never replacing one), the rewritten beats (seconds and
// lines kept, the shot's own prompt joined from them), who is in each shot, and clears the stale flag; dismiss also clears
// it; a video without a cast is refused. Skipped unless TEST_DATABASE_URL points at a THROWAWAY database.
func TestFitCastAgainstPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var seen scriptwriter.FitCastRequest
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, fitDrafter{got: &seen}, true).Routes())
	defer srv.Close()

	one := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	profile := one(`INSERT INTO profiles (name, niche, provider, video_model, video_style) VALUES ('TMP fitcast', 'testing', 'google', 'gemini-omni-1.2', '3d') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profile)
	soju := one(`INSERT INTO cast_members (profile_id, role, name, position) VALUES ($1, 'hero', 'Soju', 1) RETURNING id::text`, profile)

	call := func(method, path string, body any) (int, map[string]any) {
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, srv.URL+path, rd)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	castOf := func(vid string) map[string]map[string]any {
		_, out := call("GET", "/"+vid+"/cast", nil)
		m := map[string]map[string]any{}
		for _, c := range out["cast"].([]any) {
			mm := c.(map[string]any)
			m[mm["name"].(string)] = mm
		}
		return m
	}

	// No cast: nothing to fit, and nothing is stale.
	code, out := call("POST", "/draft", map[string]any{"profileId": profile, "topic": "หมากับถุง", "shots": 2, "seconds": 6})
	if code != http.StatusCreated {
		t.Fatalf("draft: %d %v", code, out)
	}
	bare := out["video"].(map[string]any)["id"].(string)
	if _, out = call("GET", "/"+bare, nil); out["castStale"] != false {
		t.Fatalf("a video with no cast is not stale: %v", out["castStale"])
	}
	if code, _ = call("POST", "/"+bare+"/fit-cast", nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("a video with no cast must be refused: %d", code)
	}

	// A draft with Soju ticked: its copy gets the writer's call name ("Nobody" is not in the cast: skipped); not stale.
	code, out = call("POST", "/draft", map[string]any{"profileId": profile, "topic": "หมากับถุง", "shots": 2, "seconds": 6, "castIds": []string{soju}})
	if code != http.StatusCreated {
		t.Fatalf("draft with cast: %d %v", code, out)
	}
	vid := out["video"].(map[string]any)["id"].(string)
	if c := castOf(vid); c["Soju"]["callName"] != "the dog" || len(c) != 1 {
		t.Fatalf("the draft's call name on the copy: %v", c)
	}
	var libCall string
	_ = pool.QueryRow(ctx, `SELECT call_name FROM cast_members WHERE id = $1`, soju).Scan(&libCall)
	if libCall != "" {
		t.Fatalf("the library member is not changed: %q", libCall)
	}
	if _, out = call("GET", "/"+vid, nil); out["castStale"] != false {
		t.Fatalf("a fresh draft is written for its cast: %v", out["castStale"])
	}

	// A member added afterwards: stale.
	if code, out = call("POST", "/"+vid+"/cast", map[string]any{"role": "costar", "name": "Mali"}); code != http.StatusCreated {
		t.Fatalf("add Mali: %d %v", code, out)
	}
	_, out = call("GET", "/"+vid, nil)
	if out["castStale"] != true {
		t.Fatalf("a member added after the draft makes it stale: %v", out["castStale"])
	}
	shot2 := out["shots"].([]any)[1].(map[string]any)

	code, out = call("POST", "/"+vid+"/fit-cast", nil)
	if code != http.StatusOK {
		t.Fatalf("fit: %d %v", code, out)
	}
	if len(seen.Shots) != 2 || len(seen.Shots[1].Beats) != 2 || len(seen.Brief.Cast) != 2 || !seen.Brief.Refs {
		t.Fatalf("what the writer was given: %+v", seen)
	}
	if ch := out["changedShots"].([]any); len(ch) != 1 || ch[0].(float64) != 2 {
		t.Fatalf("changed shots: %v", ch)
	}
	if cn := out["callNames"].([]any); len(cn) != 1 || cn[0].(map[string]any)["call"] != "the girl" {
		t.Fatalf("call names saved: %v", cn)
	}
	c := castOf(vid)
	if c["Mali"]["callName"] != "the girl" || c["Soju"]["callName"] != "the dog" {
		t.Fatalf("Mali named, Soju kept: %v", c)
	}
	_, out = call("GET", "/"+vid, nil)
	if out["castStale"] != false {
		t.Fatalf("fitted: not stale: %v", out["castStale"])
	}
	shots := out["shots"].([]any)
	s1, s2 := shots[0].(map[string]any), shots[1].(map[string]any)
	if ids := s1["castIds"].([]any); len(ids) != 2 {
		t.Fatalf("shot 1 cast: %v", ids)
	}
	if ids := s2["castIds"].([]any); len(ids) != 1 || ids[0] != c["Mali"]["id"] {
		t.Fatalf("shot 2 cast: %v", ids)
	}
	if s1["picturePrompt"] != "The dog sits." {
		t.Fatalf("shot 1 was not rewritten: %v", s1["picturePrompt"])
	}
	beats := s2["beats"].([]any)
	b0, b1 := beats[0].(map[string]any), beats[1].(map[string]any)
	if s2["picturePrompt"] != "The girl holds the bag." || b0["prompt"] != "The girl swings the bag." || b0["seconds"].(float64) != 3 || b1["say"] != "ถุง" {
		t.Fatalf("shot 2 rewritten with its seconds and lines kept: %v", s2)
	}
	if s2["prompt"] != "The girl swings the bag. Hard cut to the girl." || s2["seconds"] != shot2["seconds"] {
		t.Fatalf("shot 2's own prompt is its beats joined, its length kept: %v / %v", s2["prompt"], s2["seconds"])
	}

	// Dismiss: a changed call name makes it stale; "dismiss" records the cast without asking the model.
	if code, _ = call("PATCH", "/"+vid+"/cast/"+c["Mali"]["id"].(string), map[string]any{"role": "costar", "name": "Mali", "note": "", "callName": "the little girl"}); code != http.StatusOK {
		t.Fatalf("rename Mali: %d", code)
	}
	if _, out = call("GET", "/"+vid, nil); out["castStale"] != true {
		t.Fatal("a new call name makes it stale")
	}
	seen = scriptwriter.FitCastRequest{}
	if code, _ = call("POST", "/"+vid+"/fit-cast", map[string]any{"dismiss": true}); code != http.StatusOK {
		t.Fatalf("dismiss: %d", code)
	}
	if _, out = call("GET", "/"+vid, nil); out["castStale"] != false || len(seen.Shots) != 0 {
		t.Fatalf("dismissed without a model call: %v %+v", out["castStale"], seen)
	}
}
