-- What the app has spent on Gemini clips since a moment (the owner types the Google balance; Google has no
-- balance API known to us, so the badge shows that balance minus this). Only clips with a recorded cost.
-- name: SumGeminiSpendSince :one
SELECT COALESCE(SUM(cost_usd), 0)::double precision AS spent
FROM generations
WHERE video_model LIKE 'gemini-%' AND cost_usd IS NOT NULL AND created_at >= $1;
