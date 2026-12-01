package videos

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// TestShotBeatsAgainstPostgres saves, keeps, clears and plans a shot told as beats against a real
// database. It is skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from
// db/schema.sql.
func TestShotBeatsAgainstPostgres(t *testing.T) {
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

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var profileID, videoID, shotID, imgID, endID string
	must(pool.QueryRow(ctx, `INSERT INTO profiles (name, niche, provider, video_style) VALUES ('TMP beats test', 'testing', 'fal', '3d') RETURNING id::text`).Scan(&profileID))
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)
	must(pool.QueryRow(ctx, `INSERT INTO videos (profile_id, title, video_model) VALUES ($1, 'B', 'kling-4') RETURNING id::text`, profileID).Scan(&videoID))
	must(pool.QueryRow(ctx, `INSERT INTO images (content_type, size_bytes, data) VALUES ('image/png', 1, '\x00') RETURNING id::text`).Scan(&imgID))
	must(pool.QueryRow(ctx, `INSERT INTO images (content_type, size_bytes, data) VALUES ('image/png', 1, '\x00') RETURNING id::text`).Scan(&endID))
	must(pool.QueryRow(ctx, `INSERT INTO video_shots (video_id, position, prompt, seconds, image_id) VALUES ($1, 1, 'plain prompt', 5, $2) RETURNING id::text`, videoID, imgID).Scan(&shotID))

	patch := func(body map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/"+videoID+"/shots/"+shotID, bytes.NewReader(b))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	beats := []map[string]any{
		{"prompt": "The bear leans over the sink.", "promptTh": "หมีชะโงกดูอ่าง", "seconds": 4},
		{"prompt": "Cut to a low camera inside the sink.", "promptTh": "ตัดไปกล้องต่ำในอ่าง", "seconds": 5},
	}
	shotOf := func(out map[string]any) map[string]any { return out["shot"].(map[string]any) }
	plan := func() (clipPlan, *queueError) {
		v, err := q.GetVideo(ctx, mustUUID(t, videoID))
		must(err)
		p, err := q.GetProfile(ctx, v.ProfileID)
		must(err)
		s, err := q.GetShot(ctx, mustUUID(t, shotID))
		must(err)
		return h.planClip(ctx, v, p, s)
	}

	// Save beats: the shot's length and prompt become the beats added up and joined.
	code, out := patch(map[string]any{"prompt": "plain prompt", "seconds": 5, "imageId": imgID, "beats": beats})
	if code != http.StatusOK {
		t.Fatalf("save beats: %d %v", code, out)
	}
	s := shotOf(out)
	if s["seconds"].(float64) != 9 || len(s["beats"].([]any)) != 2 {
		t.Fatalf("shot after saving beats: %v", s)
	}
	if s["prompt"] != "The bear leans over the sink. Cut to a low camera inside the sink." {
		t.Fatalf("prompt = %v", s["prompt"])
	}

	// An older screen that sends no beats cannot put the prompt and length out of step.
	code, out = patch(map[string]any{"prompt": "typed over", "seconds": 5, "imageId": imgID})
	if code != http.StatusOK || shotOf(out)["seconds"].(float64) != 9 || shotOf(out)["prompt"] == "typed over" || len(shotOf(out)["beats"].([]any)) != 2 {
		t.Fatalf("beats left out must be kept: %d %v", code, shotOf(out))
	}

	// A bad list is refused and changes nothing.
	if code, _ = patch(map[string]any{"imageId": imgID, "beats": []map[string]any{{"prompt": "only one", "seconds": 4}}}); code != http.StatusUnprocessableEntity {
		t.Fatalf("one beat: %d", code)
	}

	// Planned on Kling 4.0: one clip of 9 s with the beats ready for fal, priced for 9 s.
	clip, qerr := plan()
	if qerr != nil {
		t.Fatalf("plan on kling-4: %+v", qerr)
	}
	var sent []map[string]any
	if err := json.Unmarshal(clip.beats, &sent); err != nil || len(sent) != 2 || sent[1]["seconds"].(float64) != 5 {
		t.Fatalf("beats for the attempt = %s %v", clip.beats, err)
	}
	if clip.seconds != 9 || clip.usd < 1.41 || clip.usd > 1.42 {
		t.Fatalf("plan = %d s, $%.3f (want 9 s, 9 x 0.157 = 1.413)", clip.seconds, clip.usd)
	}

	// Not with an end picture (not tried), and not on a model that cannot cut.
	_, err = pool.Exec(ctx, `UPDATE video_shots SET end_image_id = $2 WHERE id = $1`, shotID, endID)
	must(err)
	if _, qerr = plan(); qerr == nil || qerr.field != "endImageId" {
		t.Fatalf("beats with an end picture: %+v", qerr)
	}
	_, err = pool.Exec(ctx, `UPDATE video_shots SET end_image_id = NULL WHERE id = $1`, shotID)
	must(err)
	_, err = pool.Exec(ctx, `UPDATE videos SET video_model = 'kling-v3' WHERE id = $1`, videoID)
	must(err)
	if _, qerr = plan(); qerr == nil || qerr.field != "beats" {
		t.Fatalf("beats on kling-v3: %+v", qerr)
	}

	// A model that cannot use an end picture (Gemini Omni) is not refused for a shot that still carries one
	// (the screen hides the end picture for it): the picture is just not sent.
	_, err = pool.Exec(ctx, `UPDATE videos SET video_model = 'gemini-omni-1.2' WHERE id = $1`, videoID)
	must(err)
	_, err = pool.Exec(ctx, `UPDATE video_shots SET end_image_id = $2 WHERE id = $1`, shotID, endID)
	must(err)
	if clip, qerr = plan(); qerr != nil || clip.endImageID.Valid {
		t.Fatalf("an end picture on a model that cannot use one must be ignored, not refused: %+v %+v", qerr, clip.endImageID)
	}
	_, err = pool.Exec(ctx, `UPDATE video_shots SET end_image_id = NULL WHERE id = $1`, shotID)
	must(err)
	_, err = pool.Exec(ctx, `UPDATE videos SET video_model = 'kling-v3' WHERE id = $1`, videoID)
	must(err)

	// Cleared: an ordinary shot again, planned with one prompt and no beats.
	code, out = patch(map[string]any{"prompt": "plain again", "seconds": 5, "imageId": imgID, "beats": []map[string]any{}})
	if code != http.StatusOK || len(shotOf(out)["beats"].([]any)) != 0 || shotOf(out)["seconds"].(float64) != 5 {
		t.Fatalf("cleared: %d %v", code, shotOf(out))
	}
	clip, qerr = plan()
	if qerr != nil || len(clip.beats) != 0 || clip.seconds != 5 {
		t.Fatalf("ordinary plan after clearing: %+v %+v", clip, qerr)
	}
}

func mustUUID(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	id, err := pgconv.ParseUUID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
