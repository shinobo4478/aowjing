package generations

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// TestOmniClipRefsChoiceAgainstPostgres: which pictures an Omni clip gets besides its first frame follows the shot's
// clip_refs: auto = the cast's pictures up to 10 s and none above; frame = none; refs = always. Skipped unless
// TEST_DATABASE_URL points at a THROWAWAY database.
func TestOmniClipRefsChoiceAgainstPostgres(t *testing.T) {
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
	profile := one(`INSERT INTO profiles (name, niche, provider, video_style) VALUES ('TMP clipref', 'x', 'google', 'realistic') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profile)
	video := one(`INSERT INTO videos (profile_id, title, video_model) VALUES ($1, 'v', 'gemini-omni-1.2') RETURNING id::text`, profile)
	img := one(`INSERT INTO images (content_type, size_bytes, data) VALUES ('image/png', 3, 'ABC') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM images WHERE id = $1`, img)
	shot := one(`INSERT INTO video_shots (video_id, position, prompt, seconds, image_id) VALUES ($1, 1, 'p', 7, $2) RETURNING id::text`, video, img)
	cast := one(`INSERT INTO cast_members (profile_id, video_id, role, name, position) VALUES ($1, $2, 'prop', 'ยาน', 1) RETURNING id::text`, profile, video)
	if _, err := pool.Exec(ctx, `INSERT INTO cast_member_images (cast_id, image_id, position) VALUES ($1, $2, 1)`, cast, img); err != nil {
		t.Fatal(err)
	}
	gen := func(seconds int) sqlc.GetGenerationRow {
		id := one(`INSERT INTO generations (profile_id, input_prompt, status, provider, shot_id, image_id, seconds, video_model, aspect)
			VALUES ($1, 'x', 'pending', 'google', $2, $3, $4, 'gemini-omni-1.2', '9:16') RETURNING id::text`, profile, shot, img, seconds)
		gid, _ := pgconv.ParseUUID(id)
		row, err := q.GetGeneration(ctx, gid)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	rn := NewRunner(q, false, nil)
	count := func(mode string, seconds int) int {
		if _, err := pool.Exec(ctx, `UPDATE video_shots SET clip_refs = $2 WHERE id = $1`, shot, mode); err != nil {
			t.Fatal(err)
		}
		refs, err := rn.omniReferences(ctx, gen(seconds), 5)
		if err != nil {
			t.Fatal(err)
		}
		return len(refs)
	}
	for _, c := range []struct {
		mode    string
		seconds int
		want    int
	}{
		{"auto", 7, 1}, {"auto", 10, 1}, {"auto", 14, 0},
		{"frame", 7, 0}, {"frame", 14, 0},
		{"refs", 7, 1}, {"refs", 14, 1},
		{"task", 7, 1}, {"task", 14, 1},
		{"refonly", 14, 1},
	} {
		if got := count(c.mode, c.seconds); got != c.want {
			t.Errorf("%s at %d s: %d reference pictures, want %d", c.mode, c.seconds, got, c.want)
		}
	}
}
