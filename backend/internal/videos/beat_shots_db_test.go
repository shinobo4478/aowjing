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

// beatShotsDrafter answers two shots, each told as two beats, and records the brief.
type beatShotsDrafter struct {
	Drafter
	got *scriptwriter.Brief
}

func (d beatShotsDrafter) Draft(_ context.Context, b scriptwriter.Brief) (scriptwriter.Draft, error) {
	*d.got = b
	bs := []scriptwriter.Beat{{Prompt: "One.", PromptTh: "หนึ่ง", Seconds: 3}, {Prompt: "Hard cut to two.", PromptTh: "สอง", Seconds: 3}}
	return scriptwriter.Draft{Title: "Beats", Scene: "A room.", SceneTh: "ห้อง", Shots: []scriptwriter.Shot{
		{PicturePrompt: "A.", MotionPrompt: "One. Hard cut to two.", Seconds: 6, Beats: bs},
		{PicturePrompt: "B.", MotionPrompt: "One. Hard cut to two.", Seconds: 6, Beats: bs},
	}}, nil
}

// TestBeatShotsAgainstPostgres: "beatShots" on a Draft reaches the writer and the shots are stored as beats (so one
// starting picture carries a whole sequence); it is refused on a model that cannot cut inside a clip and ignored by the
// formats that are beats already. Skipped unless TEST_DATABASE_URL points at a THROWAWAY database.
func TestBeatShotsAgainstPostgres(t *testing.T) {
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
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, beatShotsDrafter{got: &seen}, true).Routes())
	defer srv.Close()
	one := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	google := one(`INSERT INTO profiles (name, niche, provider, video_model, video_style) VALUES ('TMP beats g', 'testing', 'google', 'gemini-omni-1.2', 'realistic') RETURNING id::text`)
	fal := one(`INSERT INTO profiles (name, niche, provider, video_model) VALUES ('TMP beats f', 'testing', 'fal', 'kling-v3') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id IN ($1, $2)`, google, fal)
	call := func(method, path string, body any) (int, map[string]any) {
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

	code, out := call("POST", "/draft", map[string]any{"profileId": google, "topic": "หนังสั้นหมากับถุง", "mode": "film", "shots": 2, "seconds": 6, "beatShots": true})
	if code != http.StatusCreated || !seen.BeatShots {
		t.Fatalf("beats in every shot: %d %v brief=%+v", code, out, seen)
	}
	_, got := call("GET", "/"+out["video"].(map[string]any)["id"].(string), nil)
	for _, s := range got["shots"].([]any) {
		if bs := s.(map[string]any)["beats"].([]any); len(bs) != 2 {
			t.Fatalf("each shot is stored as beats: %v", s)
		}
	}
	// Not asked for: the brief says so.
	if code, _ = call("POST", "/draft", map[string]any{"profileId": google, "topic": "หนังสั้นหมากับถุง", "mode": "film", "shots": 2, "seconds": 6}); code != http.StatusCreated || seen.BeatShots {
		t.Fatalf("beatShots off by default: %d %+v", code, seen)
	}
	// A single take is beats already: the option is ignored there.
	if code, _ = call("POST", "/draft", map[string]any{"profileId": google, "topic": "หนังสั้นหมากับถุง", "mode": "singletake", "beatShots": true}); code != http.StatusCreated || seen.BeatShots {
		t.Fatalf("single take ignores beatShots: %d %+v", code, seen)
	}
	// Kling v3 cannot cut inside a clip.
	if code, out = call("POST", "/draft", map[string]any{"profileId": fal, "topic": "หนังสั้นหมากับถุง", "mode": "film", "shots": 2, "seconds": 5, "beatShots": true}); code != http.StatusUnprocessableEntity {
		t.Fatalf("Kling v3 must be refused: %d %v", code, out)
	}
}
