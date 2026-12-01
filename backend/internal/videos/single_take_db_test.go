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

// singleTakeDrafter answers with ONE shot told as five beats and records the brief it was given.
type singleTakeDrafter struct {
	Drafter
	got *scriptwriter.Brief
}

func (d singleTakeDrafter) Draft(_ context.Context, b scriptwriter.Brief) (scriptwriter.Draft, error) {
	*d.got = b
	var beats []scriptwriter.Beat
	for i := 0; i < 5; i++ {
		beats = append(beats, scriptwriter.Beat{Prompt: "He moves.", Seconds: 3})
	}
	return scriptwriter.Draft{
		Title: "Take", Scene: "A living room.", SceneTh: "ห้องนั่งเล่น",
		Shots: []scriptwriter.Shot{{PicturePrompt: "The dog sits by a bag.", MotionPrompt: "He moves.", Seconds: 15, Beats: beats}},
	}, nil
}

// TestSingleTakeAgainstPostgres: a single-take draft on Gemini Omni becomes ONE shot of the model's longest length
// even when more shots and no seconds were asked for, the writer is told the model's own beat limits, a shot may
// then keep eight short beats, and the mode is refused on a model that cannot cut inside a clip. Skipped unless
// TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestSingleTakeAgainstPostgres(t *testing.T) {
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
	var seen scriptwriter.Brief
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, singleTakeDrafter{got: &seen}, true).Routes())
	defer srv.Close()

	one := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	google := one(`INSERT INTO profiles (name, niche, provider, video_model, video_style) VALUES ('TMP take g', 'testing', 'google', 'gemini-omni-1.2', 'realistic') RETURNING id::text`)
	fal := one(`INSERT INTO profiles (name, niche, provider, video_model) VALUES ('TMP take f', 'testing', 'fal', 'kling-v3') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id IN ($1, $2)`, google, fal)

	call := func(method, path string, body map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// 4 shots and no length asked for: still ONE shot, 15 s, with Omni's beat limits and the speaking flag.
	code, out := call("POST", "/draft", map[string]any{"profileId": google, "topic": "หมาเล่นถุงของเล่น", "mode": "singletake", "shots": 4})
	if code != http.StatusCreated {
		t.Fatalf("single take draft: %d %v", code, out)
	}
	if seen.Shots != 1 || seen.Seconds != 15 || seen.MaxBeats != 8 || seen.MinBeatSeconds != 2 || !seen.Speaks || !seen.MultiPrompt {
		t.Fatalf("what the writer was given: %+v", seen)
	}
	video := out["video"].(map[string]any)
	code, out = call("GET", "/"+video["id"].(string), nil)
	shots := out["shots"].([]any)
	if code != http.StatusOK || len(shots) != 1 || len(shots[0].(map[string]any)["beats"].([]any)) != 5 {
		t.Fatalf("the one shot and its beats: %d %v", code, out)
	}
	shotID := shots[0].(map[string]any)["id"].(string)

	// Eight 2 s beats are fine on Omni (and 9 are not); Kling v3 cannot cut at all.
	beats := func(n int) []map[string]any {
		var bs []map[string]any
		for i := 0; i < n; i++ {
			bs = append(bs, map[string]any{"prompt": "He moves.", "promptTh": "ขยับ", "seconds": 2})
		}
		return bs
	}
	path := "/" + video["id"].(string) + "/shots/" + shotID
	if code, out = call("PATCH", path, map[string]any{"beats": beats(8)}); code != http.StatusOK {
		t.Fatalf("eight beats on Omni: %d %v", code, out)
	}
	if code, _ = call("PATCH", path, map[string]any{"beats": beats(9)}); code != http.StatusUnprocessableEntity {
		t.Fatalf("nine beats should be refused, got %d", code)
	}

	// The mode needs a model that cuts inside a clip.
	if code, out = call("POST", "/draft", map[string]any{"profileId": fal, "topic": "x", "mode": "singletake"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("Kling v3 cannot make a single take: %d %v", code, out)
	}
}
