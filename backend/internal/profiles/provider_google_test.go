package profiles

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
)

// TestGoogleGeneratorAgainstPostgres: a profile whose generator is google starts on Gemini Omni, a model of the
// other generator is refused both ways, and a fal profile still starts on its own default. Skipped unless
// TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestGoogleGeneratorAgainstPostgres(t *testing.T) {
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
	srv := httptest.NewServer(NewHandler(sqlc.New(pool)).Routes())
	defer srv.Close()

	send := func(method, path string, body map[string]any) (int, map[string]any) {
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
	var ids []string
	defer func() {
		for _, id := range ids {
			pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, id)
		}
	}()
	make := func(body map[string]any) (int, map[string]any) {
		code, out := send("POST", "/", body)
		if code == http.StatusCreated {
			ids = append(ids, out["profile"].(map[string]any)["id"].(string))
		}
		return code, out
	}

	// google, no model named: starts on Omni.
	code, out := make(map[string]any{"name": "TMP google", "niche": "testing", "provider": "google"})
	if code != http.StatusCreated || out["profile"].(map[string]any)["videoModel"] != "gemini-omni-1.2" {
		t.Fatalf("google profile: %d %v", code, out)
	}
	// fal, no model named: the fal default, as before.
	code, out = make(map[string]any{"name": "TMP fal", "niche": "testing", "provider": "fal"})
	if code != http.StatusCreated || out["profile"].(map[string]any)["videoModel"] != "kling-v3" {
		t.Fatalf("fal profile: %d %v", code, out)
	}
	// A model of the other generator is refused.
	if code, _ = make(map[string]any{"name": "TMP bad1", "niche": "testing", "provider": "google", "videoModel": "kling-v3"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("google + kling: %d", code)
	}
	if code, _ = make(map[string]any{"name": "TMP bad2", "niche": "testing", "provider": "fal", "videoModel": "gemini-omni-1.2"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("fal + omni: %d", code)
	}
	// Switching an existing fal profile to google needs a google model too.
	id := out["profile"].(map[string]any)["id"].(string)
	if code, _ = send("PATCH", "/"+id, map[string]any{"name": "TMP fal", "niche": "testing", "provider": "google", "videoModel": "kling-v3"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("switch without changing the model: %d", code)
	}
	if code, out = send("PATCH", "/"+id, map[string]any{"name": "TMP fal", "niche": "testing", "provider": "google", "videoModel": "gemini-omni-1.2"}); code != http.StatusOK {
		t.Fatalf("switch with the model: %d %v", code, out)
	}
}
