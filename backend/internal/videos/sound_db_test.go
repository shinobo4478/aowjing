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

// soundDrafter answers with a scene sound when the brief asks for one (a model that makes its own sound).
type soundDrafter struct{ Drafter }

func (soundDrafter) Draft(_ context.Context, b scriptwriter.Brief) (scriptwriter.Draft, error) {
	d := scriptwriter.Draft{
		Title: "Stub", Scene: "A market.", SceneTh: "ตลาด",
		Shots: []scriptwriter.Shot{{PicturePrompt: "A stall.", MotionPrompt: "A vendor waves. Static camera, no zoom.", Seconds: 5}},
	}
	if b.Sound {
		d.SceneSound, d.SceneSoundTh = "A busy market.", "ตลาดคึกคัก"
	}
	return d, nil
}

// TestSoundAndMusicAgainstPostgres: a draft on Gemini Omni keeps the place's sound; music is refused for a video of
// several shots and allowed for a single take; PUT /scene without sound keeps it; a place keeps its own sound.
// Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestSoundAndMusicAgainstPostgres(t *testing.T) {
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
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, soundDrafter{}, true).Routes())
	defer srv.Close()

	var profileID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche, provider, video_model) VALUES ('TMP sound test', 'testing', 'google', 'gemini-omni-1.2') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)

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
	draft := func(mode string, music bool) (int, map[string]any) {
		return call("POST", "/draft", map[string]any{"profileId": profileID, "topic": "ตลาด", "shots": 1, "seconds": 5, "mode": mode, "music": music})
	}

	if code, _ := draft("general", true); code != http.StatusUnprocessableEntity {
		t.Errorf("music on a general video: %d, want 422", code)
	}
	code, out := draft("general", false)
	if code != http.StatusCreated {
		t.Fatalf("draft: %d %v", code, out)
	}
	v := out["video"].(map[string]any)
	id := v["id"].(string)
	if v["sceneSound"] != "A busy market." || v["sceneSoundTh"] != "ตลาดคึกคัก" || v["music"] != false {
		t.Errorf("draft did not keep the sound: %v", v)
	}
	if code, _ := call("PUT", "/"+id+"/music", map[string]any{"music": true}); code != http.StatusUnprocessableEntity {
		t.Errorf("music on a video of shots: %d, want 422", code)
	}
	if code, out := call("PUT", "/"+id+"/scene", map[string]any{"scene": "A night market.", "sceneTh": "ตลาดกลางคืน"}); code != http.StatusOK || out["video"].(map[string]any)["sceneSound"] != "A busy market." {
		t.Errorf("PUT /scene without sound must keep it: %d %v", code, out)
	}
	if code, _ := call("PUT", "/"+id+"/scene", map[string]any{"scene": "A market.", "sound": "ตลาด"}); code != http.StatusUnprocessableEntity {
		t.Errorf("Thai in the English sound: %d, want 422", code)
	}
	if code, out := call("PUT", "/"+id+"/scene", map[string]any{"scene": "A market.", "sound": "", "soundTh": ""}); code != http.StatusOK || out["video"].(map[string]any)["sceneSound"] != "" {
		t.Errorf("clearing the sound: %d %v", code, out)
	}
	code, out = call("POST", "/"+id+"/scenes", map[string]any{"name": "บ้าน", "scene": "A house.", "sound": "A quiet house."})
	if code != http.StatusCreated || out["scene"].(map[string]any)["sound"] != "A quiet house." {
		t.Fatalf("new place with a sound: %d %v", code, out)
	}
	sceneID := out["scene"].(map[string]any)["id"].(string)
	if code, out := call("PUT", "/"+id+"/scenes/"+sceneID, map[string]any{"name": "บ้าน", "scene": "A big house."}); code != http.StatusOK || out["scene"].(map[string]any)["sound"] != "A quiet house." {
		t.Errorf("editing a place without its sound must keep it: %d %v", code, out)
	}

	code, out = draft("singletake", true)
	if code != http.StatusCreated {
		t.Fatalf("single take with music: %d %v", code, out)
	}
	st := out["video"].(map[string]any)
	if st["music"] != true {
		t.Errorf("single take did not keep music: %v", st)
	}
	if code, out := call("PUT", "/"+st["id"].(string)+"/music", map[string]any{"music": false}); code != http.StatusOK || out["video"].(map[string]any)["music"] != false {
		t.Errorf("turning music off: %d %v", code, out)
	}
}
