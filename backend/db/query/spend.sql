-- What the daily spending limit counts (internal/spendcap). Everything fal was
-- asked to make since `since`, with the model each clip was asked for, so a clip
-- whose bill has not arrived yet can be counted at its estimate instead of $0.

-- name: SpendClipsSince :many
SELECT g.cost_usd, g.seconds, g.status, g.video_model, g.video_audio
FROM generations g
WHERE g.provider IN ('fal', 'google') AND g.created_at >= sqlc.arg(since)::timestamptz;

-- Picture requests have no stored bill; they count at the model's list price.
-- A failed request is left out (nothing was made).
-- name: SpendKeyframesSince :many
SELECT model, count
FROM keyframes
WHERE status <> 'failed' AND created_at >= sqlc.arg(since)::timestamptz;

-- Code film edits (Claude Code): the cost Claude reported, else the budget it was given while it runs.
-- name: SpendCodeFilmEditsSince :many
SELECT cost_usd, budget_usd, status
FROM code_film_edits
WHERE kind = 'edit' AND auth = 'apikey' AND created_at >= sqlc.arg(since)::timestamptz;
