package profiles

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
)

// TestStoryStyleAgainstPostgres: a profile keeps how it tells a story. An update that does not send the
// fields (an older screen) leaves them alone; sending "" clears them. Skipped unless TEST_DATABASE_URL
// points at a THROWAWAY database made from db/schema.sql.
func TestStoryStyleAgainstPostgres(t *testing.T) {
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
	profileOf := func(out map[string]any) map[string]any { return out["profile"].(map[string]any) }

	// A profile made without them has none.
	code, out := send("POST", "/", map[string]any{"name": "TMP story style", "niche": "testing"})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	id := profileOf(out)["id"].(string)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, id)
	if profileOf(out)["storyTone"] != "" || profileOf(out)["storyPacing"] != "" {
		t.Fatalf("a new profile has no style: %v", profileOf(out))
	}

	// Set them (trimmed, any language).
	base := map[string]any{"name": "TMP story style", "niche": "testing"}
	set := func(extra map[string]any) (int, map[string]any) {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return send("PATCH", "/"+id, m)
	}
	code, out = set(map[string]any{"storyTone": "  ขี้เล่น เป็นกันเอง  ", "storyPacing": "ฮุคใน 3 วินาที"})
	if code != http.StatusOK || profileOf(out)["storyTone"] != "ขี้เล่น เป็นกันเอง" || profileOf(out)["storyPacing"] != "ฮุคใน 3 วินาที" {
		t.Fatalf("set: %d %v", code, out)
	}
	// An update that does not send them keeps them (and still saves its other fields).
	code, out = set(map[string]any{"niche": "still testing"})
	if code != http.StatusOK || profileOf(out)["storyTone"] != "ขี้เล่น เป็นกันเอง" || profileOf(out)["storyPacing"] != "ฮุคใน 3 วินาที" || profileOf(out)["niche"] != "still testing" {
		t.Fatalf("left out must keep: %d %v", code, out)
	}
	// Only one of them sent: the other stays.
	code, out = set(map[string]any{"storyPacing": "ช้าๆ"})
	if code != http.StatusOK || profileOf(out)["storyTone"] != "ขี้เล่น เป็นกันเอง" || profileOf(out)["storyPacing"] != "ช้าๆ" {
		t.Fatalf("one of two: %d %v", code, out)
	}
	// Too long is refused and changes nothing; "" clears.
	if code, _ = set(map[string]any{"storyTone": strings.Repeat("ก", maxStoryRunes+1)}); code != http.StatusUnprocessableEntity {
		t.Fatalf("too long: %d", code)
	}
	code, out = set(map[string]any{"storyTone": ""})
	if code != http.StatusOK || profileOf(out)["storyTone"] != "" || profileOf(out)["storyPacing"] != "ช้าๆ" {
		t.Fatalf("clear: %d %v", code, out)
	}
	// A new profile may start with them.
	code, out = send("POST", "/", map[string]any{"name": "TMP story style 2", "niche": "testing", "storyTone": "dry", "storyPacing": "fast"})
	if code != http.StatusCreated || profileOf(out)["storyTone"] != "dry" || profileOf(out)["storyPacing"] != "fast" {
		t.Fatalf("create with: %d %v", code, out)
	}
	pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileOf(out)["id"])
}
