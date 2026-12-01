package videos

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

func TestCastInputValidate(t *testing.T) {
	tests := []struct {
		name    string
		in      castInput
		wantKey string // "" = valid
	}{
		{"valid", castInput{Role: "hero", Name: " Mali ", Note: "red kit"}, ""},
		{"a style frame is the profile's, not a film's cast", castInput{Role: "style", Name: "Frame"}, "role"},
		{"unknown role", castInput{Role: "villain", Name: "X"}, "role"},
		{"product is not a cast role", castInput{Role: "product", Name: "X"}, "role"},
		{"empty name", castInput{Role: "hero", Name: "  "}, "name"},
		{"long name", castInput{Role: "hero", Name: strings.Repeat("ก", 61)}, "name"},
		{"long note", castInput{Role: "hero", Name: "X", Note: strings.Repeat("a", maxCastNoteRunes+1)}, "note"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := tt.in.validate()
			if tt.wantKey == "" && len(errs) != 0 {
				t.Fatalf("unexpected errors: %v", errs)
			}
			if tt.wantKey != "" {
				if _, ok := errs[tt.wantKey]; !ok {
					t.Fatalf("want an error on %q, got %v", tt.wantKey, errs)
				}
			}
		})
	}
}

// TestVideoCastAgainstPostgres runs the video cast routes against a real database. It is
// skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql
// (it writes rows and removes them, but never aim it at data you want to keep).
func TestVideoCastAgainstPostgres(t *testing.T) {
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
	h := NewHandler(pool, q, nil, nil, true)
	srv := httptest.NewServer(h.Routes())
	defer srv.Close()

	// A profile with one library member (with a picture) and two videos.
	var profileID, videoA, videoB, libID, imgID string
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP cast test', 'x') RETURNING id::text`).Scan(&profileID))
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)
	must(pool.QueryRow(ctx, `INSERT INTO videos (profile_id, title) VALUES ($1, 'A') RETURNING id::text`, profileID).Scan(&videoA))
	must(pool.QueryRow(ctx, `INSERT INTO videos (profile_id, title) VALUES ($1, 'B') RETURNING id::text`, profileID).Scan(&videoB))
	must(pool.QueryRow(ctx, `INSERT INTO images (content_type, size_bytes, data) VALUES ('image/png', 1, '\x00') RETURNING id::text`).Scan(&imgID))
	must(pool.QueryRow(ctx, `INSERT INTO cast_members (profile_id, role, name, position) VALUES ($1, 'hero', 'Library hero', 1) RETURNING id::text`, profileID).Scan(&libID))
	_, err = pool.Exec(ctx, `INSERT INTO cast_member_images (cast_id, image_id, position) VALUES ($1, $2, 1)`, libID, imgID)
	must(err)

	call := func(method, path string, body any) (int, map[string]any) {
		t.Helper()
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
	castLen := func(out map[string]any) int { return len(out["cast"].([]any)) }

	// A new member goes to video A only.
	code, out := call("POST", "/"+videoA+"/cast", map[string]string{"role": "hero", "name": "Mali", "note": "red kit"})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, out)
	}
	memberID := out["member"].(map[string]any)["id"].(string)
	if code, out = call("GET", "/"+videoA+"/cast", nil); code != 200 || castLen(out) != 1 {
		t.Fatalf("video A cast: %d %v", code, out)
	}
	if code, out = call("GET", "/"+videoB+"/cast", nil); code != 200 || castLen(out) != 0 {
		t.Fatalf("video B must not see A's cast: %d %v", code, out)
	}
	// The profile's library is unchanged by it (still only the library member).
	members, err := q.ListCastMembers(ctx, func() pgtype.UUID { u, e := pgconv.ParseUUID(profileID); must(e); return u }())
	must(err)
	if len(members) != 1 || members[0].Name != "Library hero" {
		t.Fatalf("library changed: %+v", members)
	}

	// Another video cannot edit or delete A's member.
	if code, _ = call("PATCH", "/"+videoB+"/cast/"+memberID, map[string]string{"role": "hero", "name": "Hacked"}); code != http.StatusNotFound {
		t.Fatalf("cross-video update: %d", code)
	}
	if code, _ = call("DELETE", "/"+videoB+"/cast/"+memberID, nil); code != http.StatusNotFound {
		t.Fatalf("cross-video delete: %d", code)
	}
	// Bad input.
	if code, _ = call("POST", "/"+videoA+"/cast", map[string]string{"role": "style", "name": "Frame"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("style role in a video: %d", code)
	}
	if code, _ = call("POST", "/"+videoA+"/cast", map[string]string{"role": "villain", "name": "X"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("bad role: %d", code)
	}

	// Import the library member into B: same pictures, linked; a second copy is a new member.
	code, out = call("POST", "/"+videoB+"/cast/import", map[string]string{"castId": libID})
	if code != http.StatusCreated || castLen(out) != 1 {
		t.Fatalf("import: %d %v", code, out)
	}
	imported := out["cast"].([]any)[0].(map[string]any)
	if imported["name"] != "Library hero" || len(imported["imageIds"].([]any)) != 1 || imported["imageIds"].([]any)[0] != imgID {
		t.Fatalf("imported member: %v", imported)
	}
	// A member of a video is not importable (only the library is).
	if code, _ = call("POST", "/"+videoB+"/cast/import", map[string]string{"castId": memberID}); code != http.StatusNotFound {
		t.Fatalf("import of a video's member: %d", code)
	}
	var styleID string
	must(pool.QueryRow(ctx, `INSERT INTO cast_members (profile_id, role, name, position) VALUES ($1, 'style', 'Style', 2) RETURNING id::text`, profileID).Scan(&styleID))
	if code, _ = call("POST", "/"+videoB+"/cast/import", map[string]string{"castId": styleID}); code != http.StatusNotFound {
		t.Fatalf("import of the style frame: %d", code)
	}
	// Removing the copy keeps the library's member and its picture.
	if code, _ = call("DELETE", "/"+videoB+"/cast/"+imported["id"].(string), nil); code != http.StatusNoContent {
		t.Fatalf("delete copy: %d", code)
	}
	var left int
	must(pool.QueryRow(ctx, `SELECT count(*) FROM images WHERE id = $1`, imgID).Scan(&left))
	if left != 1 {
		t.Fatal("the library member's picture was deleted with the copy")
	}

	// What Draft uses: library members by id; a video's member, the style frame, or an unknown id is refused with a message.
	pid := func() pgtype.UUID { u, e := pgconv.ParseUUID(profileID); must(e); return u }()
	got, msg, err := h.libraryMembers(ctx, pid, []string{libID, libID})
	if err != nil || msg != "" || len(got) != 1 || got[0].Name != "Library hero" {
		t.Fatalf("libraryMembers: %v %q %v", got, msg, err)
	}
	for _, bad := range []string{memberID, styleID, "00000000-0000-0000-0000-000000000000"} {
		if _, msg, err = h.libraryMembers(ctx, pid, []string{bad}); err != nil || msg == "" {
			t.Fatalf("libraryMembers(%s) should be refused: %q %v", bad, msg, err)
		}
	}

	// The limit.
	for i := 0; i < 7; i++ {
		if code, out = call("POST", "/"+videoA+"/cast", map[string]string{"role": "prop", "name": "P"}); code != http.StatusCreated {
			t.Fatalf("fill %d: %d %v", i, code, out)
		}
	}
	if code, _ = call("POST", "/"+videoA+"/cast", map[string]string{"role": "prop", "name": "one too many"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("limit: %d", code)
	}

	// Deleting the video removes its cast.
	if code, _ = call("DELETE", "/"+videoA, nil); code != http.StatusNoContent {
		t.Fatalf("delete video: %d", code)
	}
	must(pool.QueryRow(ctx, `SELECT count(*) FROM cast_members WHERE video_id = $1`, videoA).Scan(&left))
	if left != 0 {
		t.Fatalf("%d cast rows left after the video was deleted", left)
	}
}
