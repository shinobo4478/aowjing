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
)

// TestCastCallNameAgainstPostgres: a call name is stored and returned, must be English, is unique within
// one video's cast, is copied by import and "save to the library", and a clash refuses both.
// Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestCastCallNameAgainstPostgres(t *testing.T) {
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
	q := sqlc.New(pool)
	srv := httptest.NewServer(NewHandler(pool, q, nil, nil, true).Routes())
	defer srv.Close()

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var profileID, videoID, libID string
	must(pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP call name', 'x') RETURNING id::text`).Scan(&profileID))
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)
	must(pool.QueryRow(ctx, `INSERT INTO videos (profile_id, title) VALUES ($1, 'A') RETURNING id::text`, profileID).Scan(&videoID))
	must(pool.QueryRow(ctx, `INSERT INTO cast_members (profile_id, role, name, call_name, position) VALUES ($1, 'costar', 'Library sister', 'the younger sister', 1) RETURNING id::text`, profileID).Scan(&libID))

	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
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
	errOf := func(out map[string]any, field string) string {
		e, _ := out["errors"].(map[string]any)
		s, _ := e[field].(string)
		return s
	}

	// Created with a call name, it comes back on the member and is stored.
	code, out := call("POST", "/"+videoID+"/cast", map[string]string{"role": "hero", "name": "Mali", "callName": "  the older sister "})
	if code != http.StatusCreated || out["member"].(map[string]any)["callName"] != "the older sister" {
		t.Fatalf("create: %d %v", code, out)
	}
	heroID := out["member"].(map[string]any)["id"].(string)

	// English only, and not a name taken in the same cast.
	if code, out = call("POST", "/"+videoID+"/cast", map[string]string{"role": "costar", "name": "Dok", "callName": "พี่สาว"}); code != 422 || errOf(out, "callName") == "" {
		t.Fatalf("thai call name: %d %v", code, out)
	}
	if code, out = call("POST", "/"+videoID+"/cast", map[string]string{"role": "costar", "name": "Dok", "callName": "The Older Sister"}); code != 422 || errOf(out, "callName") == "" {
		t.Fatalf("a taken call name: %d %v", code, out)
	}
	// Saving a member again with its own call name is not a clash with itself; two members with none are fine.
	if code, out = call("PATCH", "/"+videoID+"/cast/"+heroID, map[string]string{"role": "hero", "name": "Mali", "callName": "the older sister", "note": "x"}); code != 200 {
		t.Fatalf("update own call name: %d %v", code, out)
	}
	for _, name := range []string{"Prop one", "Prop two"} {
		if code, out = call("POST", "/"+videoID+"/cast", map[string]string{"role": "prop", "name": name}); code != http.StatusCreated {
			t.Fatalf("members without a call name: %d %v", code, out)
		}
	}

	// Import copies the call name; importing it while another member holds the same words is a 409.
	if code, out = call("POST", "/"+videoID+"/cast/import", map[string]string{"castId": libID}); code != http.StatusCreated {
		t.Fatalf("import: %d %v", code, out)
	}
	var imported string
	must(pool.QueryRow(ctx, `SELECT call_name FROM cast_members WHERE video_id = $1 AND name = 'Library sister'`, videoID).Scan(&imported))
	if imported != "the younger sister" {
		t.Fatalf("imported call name = %q", imported)
	}
	if _, err := pool.Exec(ctx, `UPDATE cast_members SET call_name = 'the older sister' WHERE id = $1`, libID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM cast_members WHERE video_id = $1 AND name = 'Library sister'`, videoID); err != nil {
		t.Fatal(err)
	}
	if code, out = call("POST", "/"+videoID+"/cast/import", map[string]string{"castId": libID}); code != http.StatusConflict {
		t.Fatalf("import with a taken call name: %d %v", code, out)
	}

	// "Save to the library": the copy keeps the call name; a library member with the same words refuses it.
	var libHero string
	_, err = pool.Exec(ctx, `UPDATE cast_members SET call_name = 'the little one' WHERE id = $1`, libID)
	must(err)
	if code, out = call("POST", "/"+videoID+"/cast/"+heroID+"/to-library", nil); code != http.StatusCreated {
		t.Fatalf("to library: %d %v", code, out)
	}
	must(pool.QueryRow(ctx, `SELECT call_name FROM cast_members WHERE profile_id = $1 AND video_id IS NULL AND name = 'Mali'`, profileID).Scan(&libHero))
	if libHero != "the older sister" {
		t.Fatalf("library copy call name = %q", libHero)
	}
	var otherVideo string
	must(pool.QueryRow(ctx, `INSERT INTO videos (profile_id, title) VALUES ($1, 'B') RETURNING id::text`, profileID).Scan(&otherVideo))
	if code, out = call("POST", "/"+otherVideo+"/cast", map[string]string{"role": "hero", "name": "Other", "callName": "the older sister"}); code != http.StatusCreated {
		t.Fatalf("the same words in another video are fine: %d %v", code, out)
	}
	var other string
	must(pool.QueryRow(ctx, `SELECT id::text FROM cast_members WHERE video_id = $1`, otherVideo).Scan(&other))
	if code, out = call("POST", "/"+otherVideo+"/cast/"+other+"/to-library", nil); code != http.StatusConflict {
		t.Fatalf("to library with a taken call name: %d %v", code, out)
	}

	// The writer's notes carry it.
	notes, err := (&Handler{q: q}).castNotes(ctx, mustUUID(t, videoID))
	must(err)
	found := false
	for _, n := range notes {
		if n.Name == "Mali" && n.Call == "the older sister" {
			found = true
		}
	}
	if !found {
		t.Fatalf("castNotes lacks the call name: %+v", notes)
	}
}
