package generations

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// TestStoredClipAgainstPostgres runs the whole life of a stored clip: the worker copies it, the route serves
// it (with Range), a renewal moves the date, the expiry job removes the file (410 afterwards), and
// deleting the row removes the file. Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made
// from db/schema.sql.
func TestStoredClipAgainstPostgres(t *testing.T) {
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

	// The folder comes from the SETTINGS table, as the owner chooses it.
	dir := t.TempDir()
	if err := q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: clipstore.SettingDir, Value: dir}); err != nil {
		t.Fatal(err)
	}
	defer q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: clipstore.SettingDir, Value: ""})
	store := clipstore.NewDisk(t.TempDir(), SettingReader(q))

	var profileID, genID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP clip store', 'x') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)
	if err := pool.QueryRow(ctx, `INSERT INTO generations (profile_id, input_prompt, status, provider, output, output_kind)
		VALUES ($1, 'p', 'succeeded', 'fal', 'x', 'video') RETURNING id::text`, profileID).Scan(&genID); err != nil {
		t.Fatal(err)
	}
	gid, _ := pgconv.ParseUUID(genID)

	// The "provider link": a local server holding 1000 bytes.
	payload := strings.Repeat("0123456789", 100)
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, payload) }))
	defer src.Close()

	rn := NewRunner(q, true, store)
	rn.storeClip(ctx, gid, src.URL+"/clip.mp4")

	row, err := q.GetGeneration(ctx, gid)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(row.StoredPath, dir) || !row.StoredUntil.Valid {
		t.Fatalf("not stored in the chosen folder: %q until %v", row.StoredPath, row.StoredUntil)
	}
	if d := time.Until(row.StoredUntil.Time); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("default retention is 30 days, got %v", d)
	}

	api := httptest.NewServer(NewHandler(q, nil, store).Routes())
	defer api.Close()
	get := func(path string, hdr map[string]string) (*http.Response, string) {
		req, _ := http.NewRequest("GET", api.URL+path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}

	if resp, body := get("/"+genID+"/video", nil); resp.StatusCode != 200 || body != payload || resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("serve: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if resp, body := get("/"+genID+"/video", map[string]string{"Range": "bytes=10-19"}); resp.StatusCode != http.StatusPartialContent || body != "0123456789" {
		t.Fatalf("range: %d %q", resp.StatusCode, body)
	}

	// The DTO says where to play it from.
	g, _ := q.GetGeneration(ctx, gid)
	dto := getRowDTO(g)
	if dto.StoredURL != "/generations/"+genID+"/video" || dto.StoredExpired || dto.StoredUntil == "" {
		t.Fatalf("dto: %+v", dto)
	}

	// Renew.
	post := func(path, body string) (int, map[string]any) {
		resp, err := http.Post(api.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	if code, _ := post("/"+genID+"/keep", `{"days": 90}`); code != 200 {
		t.Fatalf("keep: %d", code)
	}
	g, _ = q.GetGeneration(ctx, gid)
	if d := time.Until(g.StoredUntil.Time); d < 89*24*time.Hour {
		t.Fatalf("renewal did not move the date: %v", d)
	}
	if code, _ := post("/"+genID+"/keep", `{"days": 999}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("keep with 999 days: %d", code)
	}

	// Time is up: the job removes the file, the route says 410, the DTO says expired.
	if _, err := pool.Exec(ctx, `UPDATE generations SET stored_until = now() - interval '1 hour' WHERE id = $1`, genID); err != nil {
		t.Fatal(err)
	}
	if resp, _ := get("/"+genID+"/video", nil); resp.StatusCode != http.StatusGone {
		t.Fatalf("expired but not yet swept: %d", resp.StatusCode)
	}
	n, err := ExpireStoredClips(ctx, q, store)
	if err != nil || n != 1 {
		t.Fatalf("expiry job removed %d (%v)", n, err)
	}
	if _, err := os.Stat(row.StoredPath); !os.IsNotExist(err) {
		t.Fatalf("the file is still there: %v", err)
	}
	g, _ = q.GetGeneration(ctx, gid)
	if dto := getRowDTO(g); dto.StoredURL != "" || !dto.StoredExpired {
		t.Fatalf("dto after expiry: %+v", dto)
	}
	if code, _ := post("/"+genID+"/keep", `{}`); code != http.StatusConflict {
		t.Fatalf("an expired clip cannot be renewed: %d", code)
	}

	// A clip that was never stored is a 404.
	var other string
	_ = pool.QueryRow(ctx, `INSERT INTO generations (profile_id, input_prompt, status, provider) VALUES ($1, 'p', 'succeeded', 'fal') RETURNING id::text`, profileID).Scan(&other)
	if resp, _ := get("/"+other+"/video", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("never stored: %d", resp.StatusCode)
	}

	// Deleting a clip removes its file.
	rn.storeClip(ctx, gid, src.URL+"/clip.mp4")
	g, _ = q.GetGeneration(ctx, gid)
	if g.StoredPath == "" {
		t.Fatal("not stored the second time")
	}
	req, _ := http.NewRequest("DELETE", api.URL+"/"+genID, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %v %v", resp, err)
	}
	if _, err := os.Stat(g.StoredPath); !os.IsNotExist(err) {
		t.Fatalf("deleting the clip left its file: %v", err)
	}
}
