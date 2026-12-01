package videos

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/scriptwriter"
)

// reviewDrafter answers a review brief with one shot told as three beats with a Thai line each, and records
// the brief it was given.
type reviewDrafter struct {
	Drafter
	got *scriptwriter.Brief
}

func (d reviewDrafter) Draft(_ context.Context, b scriptwriter.Brief) (scriptwriter.Draft, error) {
	*d.got = b
	return scriptwriter.Draft{
		Title: "Review", Scene: "A riverside cafe.", SceneTh: "คาเฟ่ริมน้ำ",
		Shots: []scriptwriter.Shot{{
			PicturePrompt: "A woman films a selfie holding the product.", MotionPrompt: "She holds it up. She turns it. She smiles.", Seconds: 10,
			Beats: []scriptwriter.Beat{
				{Prompt: "She holds it up.", Seconds: 3, Say: "ทุกคน ขวดนี้ดีมาก"},
				{Prompt: "She turns it.", Seconds: 4, Say: "พกง่าย ไม่หกเลย"},
				{Prompt: "She smiles.", Seconds: 3, Say: "ตอนนี้ลดเหลือร้อยเจ็ดสิบสี่บาท"},
			},
		}},
	}, nil
}

// TestReviewDraftAgainstPostgres: a review draft on a Google profile makes one handheld shot with its beats and
// spoken lines, links the product (with the catalog price given to the writer), and is refused on a model that
// does not speak. A product can be linked and unlinked by hand. Skipped unless TEST_DATABASE_URL points at a
// THROWAWAY database made from db/schema.sql.
func TestReviewDraftAgainstPostgres(t *testing.T) {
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
	var seen scriptwriter.Brief
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, reviewDrafter{got: &seen}, true).Routes())
	defer srv.Close()

	one := func(sql string, args ...any) string {
		var id string
		if err := pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	google := one(`INSERT INTO profiles (name, niche, provider, video_model, video_style) VALUES ('TMP review g', 'testing', 'google', 'gemini-omni-1.2', 'realistic') RETURNING id::text`)
	fal := one(`INSERT INTO profiles (name, niche, provider) VALUES ('TMP review f', 'testing', 'fal') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id IN ($1, $2)`, google, fal)
	img := one(`INSERT INTO images (content_type, size_bytes, data) VALUES ('image/png', 3, 'P') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM images WHERE id = $1`, img)
	product := one(`INSERT INTO products (name, shopee_url, price_thb, note) VALUES ('TMP TYESO', 'https://example.test/p', 174, 'เก็บเย็น 16 ชั่วโมง') RETURNING id::text`)
	defer pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, product)
	if _, err := pool.Exec(ctx, `INSERT INTO product_images (product_id, image_id, position, label) VALUES ($1, $2, 1, 'cap closed')`, product, img); err != nil {
		t.Fatal(err)
	}

	call := func(method, path string, body map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// A review asked for 3 shots still becomes ONE; the camera defaults to handheld; the writer is told the price.
	code, out := call("POST", "/draft", map[string]any{"profileId": google, "topic": "รีวิวขวดน้ำ TYESO", "mode": "review", "productId": product, "shots": 3, "seconds": 10})
	if code != http.StatusCreated {
		t.Fatalf("review draft: %d %v", code, out)
	}
	if seen.Shots != 1 || seen.Camera != "handheld" || seen.MaxSeconds != 15 || seen.Product == nil || seen.Product.PriceTHB != 174 {
		t.Fatalf("what the writer was given: %+v product=%+v", seen, seen.Product)
	}
	video := out["video"].(map[string]any)
	if video["camera"] != "handheld" || video["productId"] != product || video["videoModel"] != "gemini-omni-1.2" {
		t.Fatalf("video: %v", video)
	}
	code, out = call("GET", "/"+video["id"].(string), nil)
	shots := out["shots"].([]any)
	if code != http.StatusOK || len(shots) != 1 {
		t.Fatalf("shots: %d %v", code, out)
	}
	beats := shots[0].(map[string]any)["beats"].([]any)
	if len(beats) != 3 || beats[2].(map[string]any)["say"] != "ตอนนี้ลดเหลือร้อยเจ็ดสิบสี่บาท" {
		t.Fatalf("beats with their lines were not stored: %v", beats)
	}

	// Unlink and link the product by hand.
	vid := video["id"].(string)
	if code, out = call("PUT", "/"+vid+"/product", map[string]any{"productId": ""}); code != http.StatusOK || out["video"].(map[string]any)["productId"] != "" {
		t.Fatalf("unlink: %d %v", code, out)
	}
	if code, out = call("PUT", "/"+vid+"/product", map[string]any{"productId": product}); code != http.StatusOK || out["video"].(map[string]any)["productId"] != product {
		t.Fatalf("link: %d %v", code, out)
	}
	if code, _ = call("PUT", "/"+vid+"/product", map[string]any{"productId": "00000000-0000-0000-0000-000000000000"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown product: %d", code)
	}

	// A model whose people do not speak cannot make a review.
	if code, _ = call("POST", "/draft", map[string]any{"profileId": fal, "topic": "รีวิวขวดน้ำ", "mode": "review", "productId": product, "shots": 1, "seconds": 10}); code != http.StatusUnprocessableEntity {
		t.Fatalf("review on a fal profile: %d", code)
	}
}
