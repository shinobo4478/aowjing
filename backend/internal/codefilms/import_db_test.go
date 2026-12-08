package codefilms

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
)

// A JPEG's first bytes are enough for http.DetectContentType.
var jpegBytes = append([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0}, make([]byte, 200)...)

func importBody(t *testing.T, profileID, folder string, video []byte, extra map[string]string) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("profileId", profileID)
	_ = mw.WriteField("folder", folder)
	if video != nil {
		fw, _ := mw.CreateFormFile("video", folder+".mp4")
		_, _ = fw.Write(video)
	}
	for field, content := range extra {
		name := map[string]string{"poster": "poster.jpg", "cover": "cover.jpg", "srt": "subtitles_th.srt", "treatment": "TREATMENT.md", "facts": "FACTS.md", "credits": "CREDITS"}[field]
		fw, _ := mw.CreateFormFile(field, name)
		_, _ = io.WriteString(fw, content)
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

// TestCodeFilmAgainstPostgres imports a film, reads it back (list, detail, video with Range,
// poster, subtitles, post draft), imports the same folder again (version 2), checks an upload
// row must name exactly one source, and deletes the film (its files go). Skipped unless
// TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestCodeFilmAgainstPostgres(t *testing.T) {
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

	dir := t.TempDir()
	store := clipstore.NewDisk(dir, nil)
	var profileID, channelID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP code film', 'x') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)
	if err := pool.QueryRow(ctx, `INSERT INTO channels (profile_id, platform, name) VALUES ($1, 'youtube', 'TMP') RETURNING id::text`, profileID).Scan(&channelID); err != nil {
		t.Fatal(err)
	}
	_ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingRoot, Value: `H:\films`})
	defer q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingRoot, Value: ""})

	h := NewHandler(q, store)
	var opened []string
	h.openDir = func(d string) error { opened = append(opened, d); return nil }
	api := httptest.NewServer(h.Routes())
	defer api.Close()
	post := func(body *bytes.Buffer, ct string) (int, map[string]any) {
		res, err := http.Post(api.URL+"/", ct, body)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	get := func(path string, hdr ...string) (*http.Response, []byte) {
		req, _ := http.NewRequest("GET", api.URL+path, nil)
		if len(hdr) == 2 {
			req.Header.Set(hdr[0], hdr[1])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, b
	}
	strip := func(path string) string { return strings.TrimPrefix(path, "/code-films") }

	// Refusals: no film, a file that is not an MP4, a bad folder name.
	if code, _ := post(importBody(t, profileID, "x", nil, nil)); code != 422 {
		t.Fatalf("no video: %d", code)
	}
	if code, _ := post(importBody(t, profileID, "x", []byte("hello, not a film"), nil)); code != 422 {
		t.Fatalf("not an mp4: %d", code)
	}
	if code, _ := post(importBody(t, profileID, "a/b", testMP4(1000, 2, 2, 0), nil)); code != 422 {
		t.Fatalf("bad folder: %d", code)
	}
	if n, _ := os.ReadDir(dir); len(n) != 0 {
		t.Fatalf("a refused import left %d files behind", len(n))
	}

	film := testMP4(60000, 1080, 1920, 0)
	extra := map[string]string{
		"poster": string(jpegBytes), "cover": string(jpegBytes), "srt": "\ufeff1\r\n00:00:00,500 --> 00:00:03,047\r\nดาวสีแดง\r\n",
		"treatment": treatmentSample, "facts": factsSample, "credits": creditsSample,
	}
	code, out := post(importBody(t, profileID, "mars-water", film, extra))
	if code != 201 {
		t.Fatalf("import: %d %v", code, out)
	}
	f := out["film"].(map[string]any)
	id := f["id"].(string)
	if f["title"] != "น้ำบนดาวอังคาร (Water on Mars)" || f["sourceDir"] != `H:\films\mars-water` || f["status"] != "ready" {
		t.Fatalf("film: %v", f)
	}

	// Open folder: the root of the test (H:ilms) is not on this machine, so 404 and nothing is opened;
	// with a root that holds the folder it is opened.
	openFolder := func() int {
		res, err := http.Post(api.URL+"/"+id+"/open-folder", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if f["sourceDirExists"] != false || openFolder() != 404 || len(opened) != 0 {
		t.Fatalf("open a missing folder: %v %v", f["sourceDirExists"], opened)
	}
	root := t.TempDir()
	_ = os.Mkdir(filepath.Join(root, "mars-water"), 0o755)
	_ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingRoot, Value: root})
	if code := openFolder(); code != 200 || len(opened) != 1 || opened[0] != filepath.Join(root, "mars-water") {
		t.Fatalf("open folder: %d %v", code, opened)
	}
	_ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingRoot, Value: `H:ilms`})
	v := f["versions"].([]any)[0].(map[string]any)
	if v["number"].(float64) != 1 || v["durationMs"].(float64) != 60000 || v["width"].(float64) != 1080 || v["height"].(float64) != 1920 {
		t.Fatalf("version: %v", v)
	}
	if v["srt"] != "1\n00:00:00,500 --> 00:00:03,047\nดาวสีแดง\n" || !strings.HasPrefix(v["logline"].(string), "A small lens-eyed guide") {
		t.Fatalf("texts: %q / %q", v["srt"], v["logline"])
	}

	// The files.
	res, body := get(strip(v["videoUrl"].(string)), "Range", "bytes=0-9")
	if res.StatusCode != 206 || !bytes.Equal(body, film[:10]) {
		t.Fatalf("video range: %d %q", res.StatusCode, body)
	}
	res, body = get(strip(v["posterUrl"].(string)))
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" || len(body) != len(jpegBytes) {
		t.Fatalf("poster: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	res, body = get(strip(v["coverUrl"].(string)))
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" || len(body) != len(jpegBytes) {
		t.Fatalf("cover: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	res, body = get(strip(v["srtUrl"].(string)))
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Disposition"), "subtitles_th.srt") || !strings.Contains(string(body), "ดาวสีแดง") {
		t.Fatalf("srt: %d %s", res.StatusCode, res.Header.Get("Content-Disposition"))
	}

	// The post draft: title, the description without local paths, the synthetic tick on by default.
	_, body = get("/" + id + "/post-draft")
	var draft map[string]any
	_ = json.Unmarshal(body, &draft)
	if draft["title"] != "น้ำบนดาวอังคาร (Water on Mars)" || draft["synthetic"] != true ||
		strings.Contains(draft["description"].(string), "Users") || !strings.Contains(draft["description"].(string), "https://www.jpl.nasa.gov/a") {
		t.Fatalf("draft: %v", draft)
	}
	_ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingSynthetic, Value: "off"})
	_, body = get("/" + id + "/post-draft")
	_ = json.Unmarshal(body, &draft)
	_ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: SettingSynthetic, Value: ""})
	if draft["synthetic"] != false {
		t.Fatal("the setting \"off\" should start the tick off")
	}

	// The same folder again: version 2 of the SAME film; the list shows the newest.
	code, out = post(importBody(t, profileID, "mars-water", testMP4(30000, 1080, 1920, 1), nil))
	if code != 201 || out["film"].(map[string]any)["id"] != id || len(out["film"].(map[string]any)["versions"].([]any)) != 2 {
		t.Fatalf("re-import: %d %v", code, out)
	}
	_, body = get("/?profileId=" + profileID)
	var list struct {
		Films []filmSummaryDTO `json:"films"`
	}
	_ = json.Unmarshal(body, &list)
	if len(list.Films) != 1 || list.Films[0].VersionNumber != 2 || list.Films[0].DurationMs != 30000 || list.Films[0].PosterURL != "" || list.Films[0].CoverURL != "" {
		t.Fatalf("list: %+v", list.Films)
	}

	// An upload row names exactly one source.
	if _, err := pool.Exec(ctx, `INSERT INTO youtube_uploads (channel_id, youtube_video_id, privacy, title) VALUES ($1, 'x', 'private', 't')`, channelID); err == nil {
		t.Fatal("an upload with no source was accepted")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO youtube_uploads (code_film_version_id, channel_id, youtube_video_id, privacy, title, synthetic)
		VALUES ($1, $2, 'abc', 'private', 't', true)`, v["id"], channelID); err != nil {
		t.Fatal(err)
	}
	_, body = get("/" + id)
	var detail struct {
		Film filmDTO `json:"film"`
	}
	_ = json.Unmarshal(body, &detail)
	if len(detail.Film.Uploads) != 1 || detail.Film.Uploads[0].VersionNumber != 1 || detail.Film.Uploads[0].ChannelName != "TMP" {
		t.Fatalf("uploads: %+v", detail.Film.Uploads)
	}

	// Delete: rows and both files go.
	if n, _ := os.ReadDir(dir); len(n) != 2 {
		t.Fatalf("want 2 stored films, got %d", len(n))
	}
	req, _ := http.NewRequest("DELETE", api.URL+"/"+id, nil)
	res, err = http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 204 {
		t.Fatalf("delete: %v %v", err, res.StatusCode)
	}
	if n, _ := os.ReadDir(dir); len(n) != 0 {
		t.Fatalf("%d files left after delete", len(n))
	}
	if res, _ := get("/" + id); res.StatusCode != 404 {
		t.Fatalf("deleted film: %d", res.StatusCode)
	}
}
