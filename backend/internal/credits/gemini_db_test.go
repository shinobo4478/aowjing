package credits

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
)

// TestGeminiCreditAgainstPostgres: no key = not configured; a key without a balance shows only the spend; a typed
// balance minus the cost of Gemini clips made after it is what is left. Skipped unless TEST_DATABASE_URL points
// at a THROWAWAY database made from db/schema.sql.
func TestGeminiCreditAgainstPostgres(t *testing.T) {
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
	defer pool.Exec(ctx, `DELETE FROM settings WHERE key LIKE 'gemini%'`)
	pool.Exec(ctx, `DELETE FROM settings WHERE key LIKE 'gemini%'`)

	call := func() geminiResponse {
		w := httptest.NewRecorder()
		NewHandler(q).Routes().ServeHTTP(w, httptest.NewRequest("GET", "/gemini", nil))
		var r geminiResponse
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	set := func(k, v string) { _ = q.UpsertSetting(ctx, sqlc.UpsertSettingParams{Key: k, Value: v}) }

	if r := call(); r.Configured {
		t.Fatalf("no key must not be configured: %+v", r)
	}
	set("geminiApiKey", "k")
	if r := call(); !r.Configured || r.HasBalance || r.Balance != nil {
		t.Fatalf("key only: %+v", r)
	}

	var profile string
	if err := pool.QueryRow(ctx, `INSERT INTO profiles (name, niche) VALUES ('TMP gem credit', 'x') RETURNING id::text`).Scan(&profile); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profile)
	add := func(model string, cost float64, ago time.Duration) {
		if _, err := pool.Exec(ctx, `INSERT INTO generations (profile_id, input_prompt, status, provider, video_model, cost_usd, created_at)
			VALUES ($1, 'x', 'succeeded', 'fal', $2, $3, now() - $4::interval)`, profile, model, cost, ago.String()); err != nil {
			t.Fatal(err)
		}
	}
	add("gemini-omni-1.2", 0.70, 48*time.Hour) // before the balance was typed
	add("kling-v3", 5, time.Minute)            // another model

	set("geminiBalanceUsd", "10")
	set("geminiBalanceAt", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339))
	add("gemini-omni-1.2", 0.50, time.Minute)
	add("gemini-omni-1.2", 0.25, 2*time.Minute)

	r := call()
	if !r.HasBalance || r.Balance == nil || *r.Balance < 9.249 || *r.Balance > 9.251 || r.Spent < 0.749 || r.Spent > 0.751 {
		t.Fatalf("balance 10 - 0.75 expected: %+v", r)
	}
}
