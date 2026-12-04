package codefilms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

type fakeQueue struct{ calls, edits []string }

func (f *fakeQueue) EnqueueCodeFilmEdit(_ context.Context, id string) error {
	f.edits = append(f.edits, id)
	return nil
}

func (f *fakeQueue) EnqueueCodeFilmBuild(_ context.Context, id string, voice bool) error {
	f.calls = append(f.calls, id+map[bool]string{true: " voice", false: ""}[voice])
	return nil
}

// TestCodeFilmBuildAgainstPostgres runs a FAKE build.sh (Git Bash / sh) in a temporary film
// folder: the refusals of POST /build, a successful build (a new version with source "build",
// its log, loudness, readcheck problems and the owner's edit during the build), a failing
// build (status failed, its log kept, no version) and a build stopped by the time limit.
// Skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestCodeFilmBuildAgainstPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	if _, err := FindShell(""); err != nil {
		t.Skip("no sh on this machine:", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	q := sqlc.New(pool)

	store := clipstore.NewDisk(t.TempDir(), nil)
	var profileID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP code film build', 'x') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)
	pid, _ := pgconv.ParseUUID(profileID)
	film, err := q.CreateCodeFilm(ctx, sqlc.CreateCodeFilmParams{ProfileID: pid, Folder: "tmp-film", Title: "TMP film"})
	if err != nil {
		t.Fatal(err)
	}
	filmID := pgconv.UUIDString(film.ID)
	defer q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingRoot, Value: ""})

	fq := &fakeQueue{}
	api := httptest.NewServer(NewHandler(q, store).WithQueue(fq).Routes())
	defer api.Close()
	startBuild := func(voice bool) (int, string) {
		body := `{"voice":false}`
		if voice {
			body = `{"voice":true}`
		}
		res, err := http.Post(api.URL+"/"+filmID+"/build", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		msg, _ := out["error"].(string)
		return res.StatusCode, msg
	}

	// Refusals: no root, a folder not on this machine, no build.sh.
	_ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingRoot, Value: ""})
	if code, _ := startBuild(false); code != 422 {
		t.Fatalf("no root: %d", code)
	}
	root := t.TempDir()
	_ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingRoot, Value: root})
	if code, msg := startBuild(false); code != 422 || !strings.Contains(msg, "not on the computer") {
		t.Fatalf("missing folder: %d %s", code, msg)
	}
	dir := filepath.Join(root, "tmp-film")
	_ = os.Mkdir(dir, 0o755)
	if code, msg := startBuild(false); code != 422 || !strings.Contains(msg, "build.sh") {
		t.Fatalf("no build.sh: %d %s", code, msg)
	}

	// The fake film library: build.sh copies a ready mp4 into place like the real one writes
	// tmp-film.mp4, prints mux.sh's loudness and a readcheck line, and edits film.js (as if the
	// owner saved it during the build).
	_ = os.WriteFile(filepath.Join(dir, "src.bin"), testMP4(12000, 1080, 1920, 0), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "film.js"), []byte("a"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "TREATMENT.md"), []byte("# Built — Treatment\n"), 0o644)
	script := strings.Join([]string{
		"set -e",
		`echo "VOICE=$VOICE"`,
		"cp src.bin tmp-film.mp4",
		`printf '1\n00:00:00,000 --> 00:00:01,000\nhi\n' > subtitles_th.srt`,
		`echo "    I:         -13.6 LUFS"`,
		`echo "BAD NEXT STOP at 9.20s"`,
		"sleep 1; echo b >> film.js",
		`echo "done: tmp-film.mp4"`,
	}, "\n") + "\n"
	_ = os.WriteFile(filepath.Join(dir, "build.sh"), []byte(script), 0o755)

	if code, msg := startBuild(true); code != 202 || len(fq.calls) != 1 || fq.calls[0] != filmID+" voice" {
		t.Fatalf("start: %d %s %v", code, msg, fq.calls)
	}
	if code, _ := startBuild(false); code != 409 {
		t.Fatalf("a second build while one runs: %d", code)
	}

	b := NewBuilder(q, store)
	if err := b.Run(ctx, filmID, true); err != nil {
		t.Fatal(err)
	}
	got, _ := q.GetCodeFilm(ctx, film.ID)
	if got.Status != "ready" || got.BuildError != "" || !strings.Contains(got.BuildLog, "VOICE=1") || !got.BuildFinishedAt.Valid {
		t.Fatalf("after a good build: %q %q\n%s", got.Status, got.BuildError, got.BuildLog)
	}
	versions, _ := q.ListCodeFilmVersions(ctx, film.ID)
	if len(versions) != 1 {
		t.Fatalf("versions: %d", len(versions))
	}
	v := versions[0]
	if v.Source != "build" || v.VideoName != "tmp-film.mp4" || v.DurationMs != 12000 || v.Srt == "" ||
		v.LoudnessLufs == nil || *v.LoudnessLufs != -13.6 || v.Readcheck != "BAD NEXT STOP at 9.20s" ||
		v.FolderChanges != "film.js" || !strings.Contains(v.BuildLog, "done: tmp-film.mp4") || v.Treatment == "" {
		t.Fatalf("version: %+v", v)
	}

	// The small status reply the page polls.
	res, err := http.Get(api.URL + "/" + filmID + "/build")
	if err != nil {
		t.Fatal(err)
	}
	var st buildDTO
	_ = json.NewDecoder(res.Body).Decode(&st)
	res.Body.Close()
	if st.Status != "ready" || !st.Voice || st.FinishedAt == "" {
		t.Fatalf("status: %+v", st)
	}

	// A failing build: failed, log and reason kept, no new version.
	_ = os.WriteFile(filepath.Join(dir, "build.sh"), []byte("echo rendering\necho 'mux.sh: ffmpeg failed' >&2\nexit 3\n"), 0o755)
	if code, _ := startBuild(false); code != 202 {
		t.Fatalf("restart after a finished build: %d", code)
	}
	_ = b.Run(ctx, filmID, false)
	got, _ = q.GetCodeFilm(ctx, film.ID)
	if got.Status != "failed" || !strings.Contains(got.BuildError, "exit code 3") || !strings.Contains(got.BuildLog, "mux.sh: ffmpeg failed") {
		t.Fatalf("failed build: %q %q\n%s", got.Status, got.BuildError, got.BuildLog)
	}
	if versions, _ := q.ListCodeFilmVersions(ctx, film.ID); len(versions) != 1 {
		t.Fatalf("a failed build added a version: %d", len(versions))
	}

	// The time limit stops the build (and what it started).
	_ = os.WriteFile(filepath.Join(dir, "build.sh"), []byte("echo start\nsleep 30\necho never\n"), 0o755)
	_, _ = startBuild(false)
	b.limit = 2 * time.Second
	t0 := time.Now()
	_ = b.Run(ctx, filmID, false)
	got, _ = q.GetCodeFilm(ctx, film.ID)
	if got.Status != "failed" || !strings.Contains(got.BuildError, "longer than") || time.Since(t0) > 20*time.Second || strings.Contains(got.BuildLog, "never") {
		t.Fatalf("time limit: %q %q after %s", got.Status, got.BuildError, time.Since(t0))
	}

	// A worker that starts again fails a build left "building".
	_, _ = startBuild(false)
	if n, err := b.FailInterrupted(ctx); err != nil || n != 1 {
		t.Fatalf("interrupted: %d %v", n, err)
	}
}
