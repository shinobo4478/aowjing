package profiles

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
)

func pngBytes(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestStyleFrameAgainstPostgres runs the style-frame routes against a real database. It is
// skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestStyleFrameAgainstPostgres(t *testing.T) {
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
	h := NewHandler(sqlc.New(pool))
	srv := httptest.NewServer(h.Routes())
	defer srv.Close()

	var profileID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP style test', 'x') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)

	get := func() map[string]any {
		resp, err := http.Get(srv.URL + "/" + profileID + "/style-frame")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}
	put := func(data []byte) (int, map[string]any) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "frame.png")
		fw.Write(data)
		mw.Close()
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/"+profileID+"/style-frame", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	count := func(q string, args ...any) int {
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if get()["styleFrame"] != nil {
		t.Fatal("a new profile has no style frame")
	}
	code, out := put(pngBytes(t, 400, 600, color.RGBA{200, 30, 30, 255}))
	if code != http.StatusOK {
		t.Fatalf("set: %d %v", code, out)
	}
	first := out["styleFrame"].(map[string]any)["imageId"].(string)
	if g := get()["styleFrame"].(map[string]any); g["imageId"] != first {
		t.Fatalf("get after set: %v", g)
	}
	// Replacing keeps ONE member and ONE picture; the old picture is gone.
	code, out = put(pngBytes(t, 400, 600, color.RGBA{30, 30, 200, 255}))
	if code != http.StatusOK {
		t.Fatalf("replace: %d %v", code, out)
	}
	second := out["styleFrame"].(map[string]any)["imageId"].(string)
	if second == first {
		t.Fatal("the frame was not replaced")
	}
	if n := count(`SELECT count(*) FROM cast_members WHERE profile_id = $1 AND role = 'style'`, profileID); n != 1 {
		t.Fatalf("%d style members", n)
	}
	if n := count(`SELECT count(*) FROM images WHERE id = $1`, first); n != 0 {
		t.Fatal("the replaced picture is still stored")
	}
	// A file that is not a picture is refused and changes nothing.
	if code, _ = put([]byte("not a picture")); code != http.StatusUnprocessableEntity {
		t.Fatalf("bad file: %d", code)
	}
	if g := get()["styleFrame"].(map[string]any); g["imageId"] != second {
		t.Fatalf("a refused upload changed the frame: %v", g)
	}
	// Remove.
	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/"+profileID+"/style-frame", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %v %v", resp, err)
	}
	if get()["styleFrame"] != nil || count(`SELECT count(*) FROM images WHERE id = $1`, second) != 0 {
		t.Fatal("the frame or its picture is still there")
	}
}
