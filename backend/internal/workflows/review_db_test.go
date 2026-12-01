package workflows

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

// recordingProposer remembers the cast request it was given and answers with one reviewer.
type recordingProposer struct {
	Proposer
	got *scriptwriter.CastRequest
}

func (p recordingProposer) ProposeCast(_ context.Context, r scriptwriter.CastRequest) (scriptwriter.CastProposals, error) {
	*p.got = r
	return scriptwriter.CastProposals{Members: []scriptwriter.CastProposal{{Role: "hero", Name: "มะลิ", Note: "a Thai woman", PictureEn: "A Thai woman.", PictureTh: "ผู้หญิงไทย"}}}, nil
}

// TestReviewWorkflowAgainstPostgres: a workflow on a Google profile can be created, it keeps the "review" format in
// its state, and the cast proposal for a review asks for exactly one person (and is ordinary without the flag).
// Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestReviewWorkflowAgainstPostgres(t *testing.T) {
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
	var seen scriptwriter.CastRequest
	srv := httptest.NewServer(NewHandler(sqlc.New(pool), recordingProposer{got: &seen}).Routes())
	defer srv.Close()

	var profile, video string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche, provider, video_model, video_style) VALUES ('TMP wf review', 'testing', 'google', 'gemini-omni-1.2', 'realistic') RETURNING id::text`).Scan(&profile); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profile)
	if err := pool.QueryRow(ctx, `INSERT INTO videos (profile_id, title, video_model) VALUES ($1, 'v', 'gemini-omni-1.2') RETURNING id::text`, profile).Scan(&video); err != nil {
		t.Fatal(err)
	}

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

	code, out := call("POST", "/", map[string]any{"profileId": profile, "videoId": video, "idea": "รีวิวขวดน้ำ TYESO"})
	if code != http.StatusCreated {
		t.Fatalf("create on a google profile: %d %v", code, out)
	}
	id := out["workflow"].(map[string]any)["id"].(string)

	if code, _ = call("PUT", "/"+id+"/state", map[string]any{"state": map[string]any{"v": 1, "format": "review"}}); code != http.StatusOK {
		t.Fatalf("save state: %d", code)
	}
	if code, out = call("GET", "/"+id, nil); code != http.StatusOK || out["workflow"].(map[string]any)["state"].(map[string]any)["format"] != "review" {
		t.Fatalf("the review format is kept: %d %v", code, out)
	}

	if code, _ = call("POST", "/"+id+"/propose-cast?format=review", nil); code != http.StatusOK {
		t.Fatalf("propose (review): %d", code)
	}
	if !seen.Review || seen.Max != 1 {
		t.Fatalf("review request: review=%v max=%d", seen.Review, seen.Max)
	}
	if code, _ = call("POST", "/"+id+"/propose-cast", nil); code != http.StatusOK {
		t.Fatalf("propose: %d", code)
	}
	if seen.Review || seen.Max < 2 {
		t.Fatalf("an ordinary proposal must stay ordinary: review=%v max=%d", seen.Review, seen.Max)
	}
}
