package generations

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// TestShotSoundAgainstPostgres: an Omni clip's sound is its own place's sound when the shot happens in a place of its
// own (never the video's, which is another place), else the video's; music follows the video. Skipped unless
// TEST_DATABASE_URL points at a THROWAWAY database.
func TestShotSoundAgainstPostgres(t *testing.T) {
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
	profile := one(`INSERT INTO profiles (name, niche, provider, video_style) VALUES ('TMP sound', 'x', 'google', 'realistic') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profile)
	video := one(`INSERT INTO videos (profile_id, title, video_model, scene_sound, music) VALUES ($1, 'v', 'gemini-omni-1.2', 'A quiet room.', true) RETURNING id::text`, profile)
	market := one(`INSERT INTO video_scenes (video_id, position, name, scene, sound) VALUES ($1, 1, 'ตลาด', 'A market.', 'A busy market.') RETURNING id::text`, video)
	silent := one(`INSERT INTO video_scenes (video_id, position, name, scene) VALUES ($1, 2, 'บ้าน', 'A house.') RETURNING id::text`, video)
	shot := func(pos int, scene any) string {
		return one(`INSERT INTO video_shots (video_id, position, prompt, seconds, scene_id) VALUES ($1, $2, 'p', 5, $3) RETURNING id::text`, video, pos, scene)
	}
	rn := NewRunner(q, false, nil)
	soundOf := func(shotID string) (string, bool) {
		id := one(`INSERT INTO generations (profile_id, input_prompt, status, provider, shot_id, seconds, video_model, aspect)
			VALUES ($1, 'x', 'pending', 'google', $2, 5, 'gemini-omni-1.2', '9:16') RETURNING id::text`, profile, shotID)
		gid, _ := pgconv.ParseUUID(id)
		row, err := q.GetGeneration(ctx, gid)
		if err != nil {
			t.Fatal(err)
		}
		return rn.shotSound(ctx, row)
	}
	for _, c := range []struct {
		name  string
		shot  string
		sound string
	}{
		{"video's own place", shot(1, nil), "A quiet room."},
		{"a place with a sound", shot(2, market), "A busy market."},
		{"a place without one keeps the default, not the video's", shot(3, silent), ""},
	} {
		sound, music := soundOf(c.shot)
		if sound != c.sound || !music {
			t.Errorf("%s: sound %q music %v, want %q and true", c.name, sound, music, c.sound)
		}
	}
}
