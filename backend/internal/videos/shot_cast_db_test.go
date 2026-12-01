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

// castDrafter answers an explainer-or-story draft of two shots; the first names only "Soju", the second nobody.
type castDrafter struct {
	Drafter
	got *scriptwriter.Brief
}

func (d castDrafter) Draft(_ context.Context, b scriptwriter.Brief) (scriptwriter.Draft, error) {
	*d.got = b
	return scriptwriter.Draft{
		Title: "Cast", Scene: "A room.", SceneTh: "ห้อง",
		Shots: []scriptwriter.Shot{
			{PicturePrompt: "A dog sits.", MotionPrompt: "He moves.", Seconds: 5, NarrationTh: "สุนัขนั่งอยู่", Cast: []string{"Soju"}},
			{PicturePrompt: "A bag lies.", MotionPrompt: "It sways.", Seconds: 5, NarrationTh: "ถุงวางอยู่", Cast: []string{}},
		},
	}, nil
}

// TestShotCastAgainstPostgres: a draft on Gemini Omni asks the writer who is in each shot and stores the answer as ids of the
// video's own cast; PUT .../cast changes it (null = the whole cast, [] = nobody, a stranger refused) and removing a member takes
// it out of the shots; an explainer on Omni is marked as a voice-over. Skipped unless TEST_DATABASE_URL points at a THROWAWAY database.
func TestShotCastAgainstPostgres(t *testing.T) {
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
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, castDrafter{got: &seen}, true).Routes())
	defer srv.Close()

	one := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	profile := one(`INSERT INTO profiles (name, niche, provider, video_model, video_style) VALUES ('TMP shotcast', 'testing', 'google', 'gemini-omni-1.2', 'realistic') RETURNING id::text`)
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

	code, out := call("POST", "/draft", map[string]any{"profileId": profile, "topic": "สุนัขกับถุงของเล่น", "mode": "explainer", "shots": 2, "seconds": 8, "castIds": []string{soju, bag}})
	if code != http.StatusCreated {
		t.Fatalf("draft: %d %v", code, out)
	}
	if !seen.Refs || len(seen.Cast) != 2 {
		t.Fatalf("the writer must be told the model takes reference pictures and the cast: %+v", seen)
	}
	video := out["video"].(map[string]any)
	if video["voiceover"] != true {
		t.Fatalf("an explainer on Omni is a voice-over: %v", video)
	}
	vid := video["id"].(string)
	code, out = call("GET", "/"+vid, nil)
	shots := out["shots"].([]any)
	s1, s2 := shots[0].(map[string]any), shots[1].(map[string]any)
	if ids, _ := s1["castIds"].([]any); len(ids) != 1 {
		t.Fatalf("shot 1 names Soju only: %v", s1["castIds"])
	}
	if ids, ok := s2["castIds"].([]any); !ok || len(ids) != 0 {
		t.Fatalf("shot 2 names nobody ([] not null): %v", s2["castIds"])
	}
	// The ids are the VIDEO's own copies.
	_, cast := call("GET", "/"+vid+"/cast", nil)
	var sojuCopy, bagCopy string
	for _, m := range cast["cast"].([]any) {
		mm := m.(map[string]any)
		if mm["name"] == "Soju" {
			sojuCopy = mm["id"].(string)
		} else {
			bagCopy = mm["id"].(string)
		}
	}
	if s1["castIds"].([]any)[0] != sojuCopy {
		t.Fatalf("shot 1 should name the video's copy of Soju")
	}

	shot2 := "/" + vid + "/shots/" + s2["id"].(string)
	if code, _ = call("PUT", shot2+"/cast", map[string]any{"castIds": []string{bagCopy, bagCopy}}); code != http.StatusOK {
		t.Fatalf("set cast: %d", code)
	}
	if code, _ = call("PUT", shot2+"/cast", map[string]any{"castIds": []string{soju}}); code != http.StatusUnprocessableEntity {
		t.Fatalf("a library member (not this video's) must be refused: %d", code)
	}
	code, out = call("PUT", shot2+"/cast", map[string]any{"castIds": nil})
	if code != http.StatusOK || out["shot"].(map[string]any)["castIds"] != nil {
		t.Fatalf("null puts the shot back on the whole cast: %d %v", code, out)
	}
	call("PUT", shot2+"/cast", map[string]any{"castIds": []string{bagCopy}})
	// Removing the member takes it out of the shot's list (the list stays a list: nobody).
	if code, _ = call("DELETE", "/"+vid+"/cast/"+bagCopy, nil); code != http.StatusNoContent {
		t.Fatalf("delete member: %d", code)
	}
	_, out = call("GET", "/"+vid, nil)
	got := out["shots"].([]any)[1].(map[string]any)["castIds"]
	if ids, ok := got.([]any); !ok || len(ids) != 0 {
		t.Fatalf("the removed member must leave the shot's list: %v", got)
	}
}
