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

// assignDrafter drafts two shots (shot 1 names Soju, shot 2 nobody) and answers "who is in each shot":
// Bag in shot 1 and Soju in shot 2 (the opposite of the draft, so a change is visible).
type assignDrafter struct{ castDrafter }

func (assignDrafter) AssignCast(_ context.Context, r scriptwriter.AssignCastRequest) (scriptwriter.CastAssignment, error) {
	return scriptwriter.CastAssignment{Shots: [][]string{{"Bag", "Stranger"}, {"Soju"}}, CostUSD: 0.01, Model: "stub"}, nil
}

// TestAssignCastAgainstPostgres: the AI answer is saved as the shots' cast_ids; a shot someone already set is left alone
// unless "all" is sent; a stranger's name is dropped; a video with no cast is refused. Skipped unless TEST_DATABASE_URL
// points at a THROWAWAY database.
func TestAssignCastAgainstPostgres(t *testing.T) {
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
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, assignDrafter{castDrafter{got: &seen}}, true).Routes())
	defer srv.Close()

	one := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	profile := one(`INSERT INTO profiles (name, niche, provider, video_model, video_style) VALUES ('TMP assigncast', 'testing', 'fal', 'kling-v3', '2d') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profile)
	soju := one(`INSERT INTO cast_members (profile_id, role, name, position) VALUES ($1, 'hero', 'Soju', 1) RETURNING id::text`, profile)
	bag := one(`INSERT INTO cast_members (profile_id, role, name, position) VALUES ($1, 'prop', 'Bag', 2) RETURNING id::text`, profile)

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

	// A draft with NO cast: nothing to assign.
	code, out := call("POST", "/draft", map[string]any{"profileId": profile, "topic": "สุนัขกับถุงของเล่น", "shots": 2, "seconds": 5})
	if code != http.StatusCreated {
		t.Fatalf("draft: %d %v", code, out)
	}
	bare := out["video"].(map[string]any)["id"].(string)
	if code, _ = call("POST", "/"+bare+"/assign-cast", nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("a video with no cast must be refused: %d", code)
	}
	// Whatever the model, the writer is asked for the cast of each shot.
	if !seen.ShotCast || seen.Refs {
		t.Fatalf("a fal draft asks who is in each shot, without reference pictures: %+v", seen)
	}

	// A draft with a cast: shot 1 = [Soju] and shot 2 = [] were set by the writer, so by default nothing changes.
	code, out = call("POST", "/draft", map[string]any{"profileId": profile, "topic": "สุนัขกับถุงของเล่น", "shots": 2, "seconds": 5, "castIds": []string{soju, bag}})
	if code != http.StatusCreated {
		t.Fatalf("draft with cast: %d %v", code, out)
	}
	vid := out["video"].(map[string]any)["id"].(string)
	_, got := call("GET", "/"+vid+"/cast", nil)
	var sojuCopy, bagCopy string
	for _, m := range got["cast"].([]any) {
		mm := m.(map[string]any)
		if mm["name"] == "Soju" {
			sojuCopy = mm["id"].(string)
		} else {
			bagCopy = mm["id"].(string)
		}
	}
	_, out = call("GET", "/"+vid, nil)
	s2 := out["shots"].([]any)[1].(map[string]any)["id"].(string)
	// The owner clears shot 2 back to "the whole cast" (null): only that shot is filled by the AI.
	if code, _ = call("PUT", "/"+vid+"/shots/"+s2+"/cast", map[string]any{"castIds": nil}); code != http.StatusOK {
		t.Fatalf("clear shot 2: %d", code)
	}
	code, out = call("POST", "/"+vid+"/assign-cast", nil)
	if code != http.StatusOK {
		t.Fatalf("assign: %d %v", code, out)
	}
	shots := out["shots"].([]any)
	first := shots[0].(map[string]any)["castIds"].([]any)
	second := shots[1].(map[string]any)["castIds"].([]any)
	if len(first) != 1 || first[0] != sojuCopy {
		t.Fatalf("shot 1 was set by the writer and must stay [Soju]: %v", first)
	}
	if len(second) != 1 || second[0] != sojuCopy {
		t.Fatalf("shot 2 must get the AI's answer [Soju]: %v", second)
	}
	if out["costUsd"].(float64) != 0.01 {
		t.Fatalf("the cost is returned: %v", out["costUsd"])
	}
	// "all" redoes every shot: shot 1 becomes [Bag] (the stranger is dropped).
	code, out = call("POST", "/"+vid+"/assign-cast", map[string]any{"all": true})
	if code != http.StatusOK {
		t.Fatalf("assign all: %d %v", code, out)
	}
	first = out["shots"].([]any)[0].(map[string]any)["castIds"].([]any)
	if len(first) != 1 || first[0] != bagCopy {
		t.Fatalf("with all, shot 1 follows the answer [Bag]: %v", first)
	}
}
