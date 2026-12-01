package generations

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// TestOmniClipAgainstPostgres runs a Gemini Omni attempt through the worker's Runner against a FAKE Google
// server: the first frame, the cast's pictures and the timecoded prompt with the spoken lines go out, the
// clip comes back inline, is kept in the clip store, and the row ends up succeeded with its cost and a route as
// output. Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestOmniClipAgainstPostgres(t *testing.T) {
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

	one := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	profile := one(`INSERT INTO profiles (name, niche, provider, video_style) VALUES ('TMP omni', 'x', 'google', 'realistic') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profile)
	video := one(`INSERT INTO videos (profile_id, title, video_model) VALUES ($1, 'v', 'gemini-omni-1.2') RETURNING id::text`, profile)
	startImg := one(`INSERT INTO images (content_type, size_bytes, data) VALUES ('image/jpeg', 5, 'START') RETURNING id::text`)
	botImg := one(`INSERT INTO images (content_type, size_bytes, data) VALUES ('image/png', 6, 'BOTTLE') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM images WHERE id IN ($1, $2)`, startImg, botImg)
	// The video's catalog product, with one real picture: it goes along BEFORE the props of the cast.
	prodImg := one(`INSERT INTO images (content_type, size_bytes, data) VALUES ('image/png', 7, 'PRODUCT') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM images WHERE id = $1`, prodImg)
	product := one(`INSERT INTO products (name, shopee_url) VALUES ('TMP TYESO', 'https://example.test/p') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, product)
	if _, err := pool.Exec(ctx, `INSERT INTO product_images (product_id, image_id, position, label) VALUES ($1, $2, 1, 'cap closed')`, product, prodImg); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE videos SET product_id = $2 WHERE id = $1`, video, product); err != nil {
		t.Fatal(err)
	}
	shot := one(`INSERT INTO video_shots (video_id, position, prompt, seconds, image_id) VALUES ($1, 1, 'p', 7, $2) RETURNING id::text`, video, startImg)
	cast := one(`INSERT INTO cast_members (profile_id, video_id, role, name, note, position) VALUES ($1, $2, 'prop', 'ขวด TYESO', 'purple', 1) RETURNING id::text`, profile, video)
	if _, err := pool.Exec(ctx, `INSERT INTO cast_member_images (cast_id, image_id, position) VALUES ($1, $2, 1)`, cast, botImg); err != nil {
		t.Fatal(err)
	}
	gen := one(`INSERT INTO generations (profile_id, input_prompt, status, provider, shot_id, image_id, seconds, video_model, aspect, beats)
		VALUES ($1, 'x', 'pending', 'google', $2, $3, 7, 'gemini-omni-1.2', '9:16',
		'[{"prompt":"She shows the bottle.","seconds":3,"say":"ขวดนี้ดีมาก"},{"prompt":"She smiles.","seconds":4}]') RETURNING id::text`, profile, shot, startImg)

	if err := q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: "geminiApiKey", Value: "test-key"}); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM settings WHERE key IN ('geminiApiKey', 'clipStoreDir')`)

	video1 := []byte("FAKE-MP4")
	var sent map[string]any
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "test-key" {
			http.Error(w, `{"error":{"message":"bad key"}}`, 403)
			return
		}
		if r.Method == "POST" {
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &sent)
			_, _ = io.WriteString(w, `{"id":"g1"}`)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed",
			"steps": []any{map[string]any{"content": []any{map[string]any{"type": "video", "data": base64.StdEncoding.EncodeToString(video1)}}}}})
	}))
	defer google.Close()

	store := clipstore.NewDisk(t.TempDir(), SettingReader(q))
	rn := NewRunner(q, false, store)
	rn.omniBase = google.URL
	if err := rn.Run(ctx, gen); err != nil {
		t.Fatal(err)
	}

	// What went out: first frame, the bottle picture, then the text with timecodes and the Thai line.
	in := sent["input"].([]any)
	if len(in) != 4 {
		t.Fatalf("input parts: %d", len(in))
	}
	if d, _ := base64.StdEncoding.DecodeString(in[0].(map[string]any)["data"].(string)); string(d) != "START" {
		t.Fatalf("first part is not the first frame: %q", d)
	}
	if d, _ := base64.StdEncoding.DecodeString(in[1].(map[string]any)["data"].(string)); string(d) != "PRODUCT" {
		t.Fatalf("second part is not the video's product picture: %q", d)
	}
	if d, _ := base64.StdEncoding.DecodeString(in[2].(map[string]any)["data"].(string)); string(d) != "BOTTLE" {
		t.Fatalf("third part is not the cast picture: %q", d)
	}
	text := in[3].(map[string]any)["text"].(string)
	for _, want := range []string{"Image 2 shows", "the product", "Image 3 shows", "an object", "[0-3s] She shows the bottle.", `says in Thai: "ขวดนี้ดีมาก"`, "[3-7s] She smiles."} {
		if !strings.Contains(text, want) {
			t.Errorf("prompt lacks %q:\n%s", want, text)
		}
	}
	rf := sent["response_format"].(map[string]any)
	if rf["duration"] != "7s" || rf["aspect_ratio"] != "9:16" {
		t.Fatalf("response_format: %v", rf)
	}

	// What was recorded.
	gid, _ := pgconv.ParseUUID(gen)
	row, err := q.GetGeneration(ctx, gid)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != "succeeded" || row.Provider != "google" || row.Output != "/generations/"+gen+"/video" || row.FalRequestID != "" {
		t.Fatalf("row: status=%s provider=%s output=%s fal=%q err=%s", row.Status, row.Provider, row.Output, row.FalRequestID, row.Error)
	}
	if row.StoredPath == "" || !row.StoredUntil.Valid {
		t.Fatal("the clip was not kept")
	}
	if b, err := os.ReadFile(row.StoredPath); err != nil || string(b) != "FAKE-MP4" {
		t.Fatalf("stored file: %q %v", b, err)
	}
	// The daily limit and the dashboard count a google clip like a fal one.
	spent, err := q.SpendClipsSince(ctx, pgtype.Timestamptz{Time: time.Now().Add(-time.Hour), Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	counted := false
	for _, s := range spent {
		if s.VideoModel == "gemini-omni-1.2" {
			counted = true
		}
	}
	if !counted {
		t.Fatal("the spending limit does not see the google clip")
	}
	if row.CostUsd == nil || *row.CostUsd < 0.48 || *row.CostUsd > 0.49 { // 7 s x 5,792 x $12/M, no usage reported
		t.Fatalf("cost = %v", row.CostUsd)
	}
}
