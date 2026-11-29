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
)

func TestResolveCamera(t *testing.T) {
	tests := []struct {
		name, requested, profile, want string
		wantMsg                        bool
	}{
		{"asked for static", "static", "gentle", "static", false},
		{"asked for gentle", "gentle", "static", "gentle", false},
		{"left out: the profile's default", "", "static", "static", false},
		{"left out and the profile has none: gentle", "", "", "gentle", false},
		{"unknown is refused, not changed", "dynamic", "gentle", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, msg := resolveCamera(tt.requested, tt.profile)
			if got != tt.want || (msg != "") != tt.wantMsg {
				t.Errorf("resolveCamera(%q, %q) = %q, %q", tt.requested, tt.profile, got, msg)
			}
		})
	}
}

// TestCameraSettingAgainstPostgres creates videos and changes the setting through the routes. It is
// skipped unless TEST_DATABASE_URL points at a THROWAWAY database made from db/schema.sql.
func TestCameraSettingAgainstPostgres(t *testing.T) {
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
	srv := httptest.NewServer(NewHandler(pool, sqlc.New(pool), nil, nil, true).Routes())
	defer srv.Close()

	var profileID string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche, provider, default_camera) VALUES ('TMP camera test', 'testing', 'fal', 'static') RETURNING id::text`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profileID)

	send := func(method, path string, body map[string]any) (int, map[string]any) {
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
	camera := func(out map[string]any) any { return out["video"].(map[string]any)["camera"] }

	// Left out: the profile's default (static here).
	code, out := send("POST", "/", map[string]any{"profileId": profileID, "title": "A"})
	if code != http.StatusCreated || camera(out) != "static" {
		t.Fatalf("create without camera: %d %v", code, out)
	}
	// Asked for: gentle, whatever the profile says.
	code, out = send("POST", "/", map[string]any{"profileId": profileID, "title": "B", "camera": "gentle"})
	if code != http.StatusCreated || camera(out) != "gentle" {
		t.Fatalf("create with gentle: %d %v", code, out)
	}
	id := out["video"].(map[string]any)["id"].(string)
	// An unknown value is refused and no video is made.
	if code, _ = send("POST", "/", map[string]any{"profileId": profileID, "title": "C", "camera": "dynamic"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown camera on create: %d", code)
	}
	// Change it later.
	if code, out = send("PUT", "/"+id+"/camera", map[string]any{"camera": "static"}); code != http.StatusOK || camera(out) != "static" {
		t.Fatalf("set static: %d %v", code, out)
	}
	if code, _ = send("PUT", "/"+id+"/camera", map[string]any{"camera": "wobble"}); code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown camera on update: %d", code)
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT camera FROM videos WHERE id = $1`, id).Scan(&stored); err != nil || stored != "static" {
		t.Fatalf("stored = %q %v", stored, err)
	}
	// The list carries it too.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/?profileId="+profileID, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list struct {
		Videos []struct {
			Camera string `json:"camera"`
		} `json:"videos"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&list)
	if len(list.Videos) != 2 || list.Videos[0].Camera == "" {
		t.Fatalf("list = %+v", list)
	}
}
