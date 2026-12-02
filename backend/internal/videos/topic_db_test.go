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

// stubDrafter answers Draft with two shots and nothing else; the other calls are not used here.
type stubDrafter struct{ Drafter }

func (stubDrafter) Draft(_ context.Context, b scriptwriter.Brief) (scriptwriter.Draft, error) {
	return scriptwriter.Draft{
		Title: "Stub draft", Scene: "A bathroom.", SceneTh: "ห้องน้ำ",
		Shots: []scriptwriter.Shot{
			{PicturePrompt: "The bear at the sink.", MotionPrompt: "The bear leans in. Static camera, no zoom.", Seconds: b.Seconds},
			{PicturePrompt: "The bear smiles.", MotionPrompt: "The bear smiles. Static camera, no zoom.", Seconds: b.Seconds},
		},
	}, nil
}

// TestDraftKeepsTheTopicAgainstPostgres: the topic typed for the AI draft is stored on the video and shown
// by GET /videos/{id}; a video made by hand has none. Skipped unless TEST_DATABASE_URL points at a
// THROWAWAY database made from db/schema.sql.
func TestDraftKeepsTheTopicAgainstPostgres(t *testing.T) {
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
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, stubDrafter{}, true).Routes())
	defer srv.Close()

	var profileID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche, provider) VALUES ('TMP topic test', 'testing', 'fal') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)

	call := func(method, path string, body map[string]any) (int, map[string]any) {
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

	topic := "น้องหมีง่วงมากแต่ต้องแปรงฟันก่อนนอน เจอเชื้อโรคตัวจิ๋วในอ่างล้างหน้า"
	code, out := call("POST", "/draft", map[string]any{"profileId": profileID, "topic": "  " + topic + "  ", "shots": 2, "seconds": 5})
	if code != http.StatusCreated {
		t.Fatalf("draft: %d %v", code, out)
	}
	video := out["video"].(map[string]any)
	if video["topic"] != topic {
		t.Fatalf("topic in the draft reply = %q (it is kept trimmed)", video["topic"])
	}
	// The format the draft was written in is kept too (a workflow started later reads it); here none was chosen.
	if video["mode"] != "" {
		t.Fatalf("mode in the draft reply = %q, want empty when no format was chosen", video["mode"])
	}
	code, out = call("POST", "/draft", map[string]any{"profileId": profileID, "topic": topic, "shots": 2, "seconds": 5, "mode": "film"})
	if code != http.StatusCreated || out["video"].(map[string]any)["mode"] != "film" {
		t.Fatalf("a film draft keeps its mode: %d %v", code, out["video"])
	}
	id := video["id"].(string)
	code, out = call("GET", "/"+id, nil)
	if code != http.StatusOK || out["video"].(map[string]any)["topic"] != topic {
		t.Fatalf("topic on GET: %d %v", code, out["video"])
	}

	// A video made by hand has no topic (the page then shows no topic box).
	code, out = call("POST", "/", map[string]any{"profileId": profileID, "title": "By hand"})
	if code != http.StatusCreated || out["video"].(map[string]any)["topic"] != "" {
		t.Fatalf("by hand: %d %v", code, out)
	}
}
