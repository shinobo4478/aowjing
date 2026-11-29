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

// TestDefaultFormatAgainstPostgres creates and edits a profile through the routes. It is skipped
// unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestDefaultFormatAgainstPostgres(t *testing.T) {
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

	// A profile made without the field is "general".
	code, out := send("POST", "/", map[string]any{"name": "TMP format test", "niche": "testing"})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	p := out["profile"].(map[string]any)
	id := p["id"].(string)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, id)
	if p["defaultFormat"] != "general" {
		t.Fatalf("default format = %v", p["defaultFormat"])
	}
	// Edit it to film; an unknown one is refused and changes nothing.
	code, out = send("PATCH", "/"+id, map[string]any{"name": "TMP format test", "niche": "testing", "defaultFormat": "film"})
	if code != http.StatusOK || out["profile"].(map[string]any)["defaultFormat"] != "film" {
		t.Fatalf("update: %d %v", code, out)
	}
	if code, _ = send("PATCH", "/"+id, map[string]any{"name": "TMP format test", "niche": "testing", "defaultFormat": "vlog"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown format: %d", code)
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT default_format FROM profiles WHERE id = $1`, id).Scan(&stored); err != nil || stored != "film" {
		t.Fatalf("stored = %q %v", stored, err)
	}
}
