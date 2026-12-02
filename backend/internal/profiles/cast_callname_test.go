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

// TestLibraryCallNameAgainstPostgres: the library's members take an English call name, one each.
// Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestLibraryCallNameAgainstPostgres(t *testing.T) {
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
	var profileID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP library call name', 'x') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)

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

	code, out := send("POST", "/"+profileID+"/cast", map[string]any{"role": "hero", "name": "Mali", "callName": " the older sister "})
	if code != http.StatusCreated || out["member"].(map[string]any)["callName"] != "the older sister" {
		t.Fatalf("create: %d %v", code, out)
	}
	firstID := out["member"].(map[string]any)["id"].(string)
	// A second member with the same words, or with Thai letters, is refused with a message on the field.
	for _, call := range []string{"The older sister", "พี่สาว"} {
		code, out = send("POST", "/"+profileID+"/cast", map[string]any{"role": "costar", "name": "Dok", "callName": call})
		if code != http.StatusUnprocessableEntity || out["errors"].(map[string]any)["callName"] == nil {
			t.Fatalf("call name %q: %d %v", call, code, out)
		}
	}
	// Another member with another name; then renaming it to the first's words is refused, but the first
	// can be saved again with its own.
	code, out = send("POST", "/"+profileID+"/cast", map[string]any{"role": "costar", "name": "Dok", "callName": "the younger sister"})
	if code != http.StatusCreated {
		t.Fatalf("second: %d %v", code, out)
	}
	secondID := out["member"].(map[string]any)["id"].(string)
	if code, _ = send("PATCH", "/"+profileID+"/cast/"+secondID, map[string]any{"role": "costar", "name": "Dok", "callName": "the older sister"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("rename into a taken call name: %d", code)
	}
	if code, out = send("PATCH", "/"+profileID+"/cast/"+firstID, map[string]any{"role": "hero", "name": "Mali", "callName": "the older sister", "note": "red"}); code != http.StatusOK {
		t.Fatalf("save the first again: %d %v", code, out)
	}
	// Clearing it is allowed.
	if code, out = send("PATCH", "/"+profileID+"/cast/"+secondID, map[string]any{"role": "costar", "name": "Dok", "callName": ""}); code != http.StatusOK || out["member"].(map[string]any)["callName"] != "" {
		t.Fatalf("clear: %d %v", code, out)
	}
}
