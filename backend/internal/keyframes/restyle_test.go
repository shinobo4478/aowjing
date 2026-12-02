package keyframes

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
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

type noQueue struct{}

func (noQueue) EnqueueKeyframeRun(context.Context, string) error { return nil }

// TestRestyleFromPhotoAgainstPostgres: a picture request may carry a source photo to redraw in the
// profile's style. The photo goes first among the references, the stored prompt says to redraw it, a
// realistic profile or scene pictures are refused, and discarding the request removes a photo nothing
// else uses. Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestRestyleFromPhotoAgainstPostgres(t *testing.T) {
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
	srv := httptest.NewServer(NewHandler(q, noQueue{}).Routes())
	defer srv.Close()

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var pid3d, pidReal string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche, provider, video_style, look_notes) VALUES ('TMP restyle 3d', '', 'fal', '3d', '') RETURNING id::text`).Scan(&pid3d); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche, provider, video_style, look_notes) VALUES ('TMP restyle real', '', 'fal', 'realistic', '') RETURNING id::text`).Scan(&pidReal); err != nil {
		t.Fatal(err)
	}
	newImage := func() string {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO images (content_type, data, size_bytes) VALUES ('image/jpeg', '\x00'::bytea, 1) RETURNING id::text`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	photo := newImage()
	other := newImage()
	defer func() {
		exec(`DELETE FROM keyframes WHERE profile_id IN ($1, $2)`, pid3d, pidReal)
		exec(`DELETE FROM profiles WHERE id IN ($1, $2)`, pid3d, pidReal)
		exec(`DELETE FROM images WHERE id IN ($1, $2)`, photo, other)
	}()

	post := func(body map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		resp, err := http.Post(srv.URL+"/", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	base := func(profile string) map[string]any {
		return map[string]any{"profileId": profile, "model": "nano-banana", "count": 1, "sourceImageId": photo}
	}

	// A 3d profile, no notes: accepted, the photo is the only reference, the stored prompt redraws it.
	code, out := post(base(pid3d))
	if code != http.StatusAccepted {
		t.Fatalf("restyle with no notes: %d %v", code, out)
	}
	kfID := out["keyframe"].(map[string]any)["id"].(string)
	id, _ := pgconv.ParseUUID(kfID)
	row, err := q.GetKeyframe(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(row.ExtraImageIds) != 1 || pgconv.UUIDString(row.ExtraImageIds[0]) != photo || row.ReferenceCount != 1 {
		t.Errorf("the photo should be the one reference, got %v (count %d)", row.ExtraImageIds, row.ReferenceCount)
	}
	if !strings.Contains(row.Prompt, "Picture 1 is a real photograph") || !strings.Contains(row.Prompt, "Pixar") {
		t.Errorf("the stored prompt should redraw the photo in the 3d style: %q", row.Prompt)
	}

	// Notes are carried.
	b := base(pid3d)
	b["prompt"] = "make the man a cheerful bear"
	if code, out = post(b); code != http.StatusAccepted {
		t.Fatalf("restyle with notes: %d %v", code, out)
	}
	k2 := out["keyframe"].(map[string]any)["id"].(string)
	id2, _ := pgconv.ParseUUID(k2)
	row2, _ := q.GetKeyframe(ctx, id2)
	if !strings.Contains(row2.Prompt, "cheerful bear") {
		t.Errorf("the notes should be in the prompt: %q", row2.Prompt)
	}

	// Refusals.
	if code, out = post(base(pidReal)); code != http.StatusUnprocessableEntity {
		t.Errorf("a realistic profile must be refused, got %d %v", code, out)
	}
	b = base(pid3d)
	b["sceneImageIds"] = []string{other}
	if code, _ = post(b); code != http.StatusUnprocessableEntity {
		t.Errorf("scene pictures with a photo must be refused, got %d", code)
	}
	b = base(pid3d)
	b["sourceImageId"] = "00000000-0000-0000-0000-000000000000"
	if code, _ = post(b); code != http.StatusUnprocessableEntity {
		t.Errorf("an unknown photo must be refused, got %d", code)
	}
	// Without a photo the description is still required.
	if code, _ = post(map[string]any{"profileId": pid3d, "model": "nano-banana", "count": 1}); code != http.StatusUnprocessableEntity {
		t.Errorf("no photo and no prompt must be refused, got %d", code)
	}

	exists := func(img string) bool {
		var n int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM images WHERE id = $1`, img).Scan(&n)
		return n == 1
	}
	del := func(kf string) {
		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/"+kf, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	// Two requests use the photo: dropping one keeps it, dropping the last removes it.
	del(kfID)
	if !exists(photo) {
		t.Error("the photo is still used by another request and must stay")
	}
	del(k2)
	if exists(photo) {
		t.Error("the photo nothing uses any more should be removed with the last request")
	}
}
