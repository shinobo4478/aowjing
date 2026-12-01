-- name: ListGenerationsByProfile :many
SELECT g.*, pt.name AS template_name
FROM generations g
LEFT JOIN prompt_templates pt ON pt.id = g.prompt_template_id
WHERE g.profile_id = $1
ORDER BY g.created_at DESC;

-- name: GetGeneration :one
SELECT g.*, pt.name AS template_name
FROM generations g
LEFT JOIN prompt_templates pt ON pt.id = g.prompt_template_id
WHERE g.id = $1;

-- name: CreateGeneration :one
INSERT INTO generations (
    profile_id, prompt_template_id, input_prompt, image_url, image_id, output, status, error, provider, model,
    seconds, shot_id, end_image_id, video_model, video_audio, aspect
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
RETURNING *;

-- name: FinishGeneration :exec
UPDATE generations
SET status = $2,
    output = $3,
    output_kind = $4,
    error = $5,
    provider = $6,
    model = $7,
    fal_request_id = $8
WHERE id = $1;

-- name: ListGenerationsToCost :many
-- Clips whose real cost we still need to ask fal for.
SELECT id, fal_request_id, created_at
FROM generations
WHERE id = ANY($1::uuid[])
  AND fal_request_id <> ''
  AND cost_usd IS NULL;

-- name: SetGenerationCost :exec
UPDATE generations SET cost_usd = $2 WHERE id = $1;

-- name: DeleteGeneration :execrows
DELETE FROM generations
WHERE id = $1;

-- The beats a shot attempt was asked for (see generations.beats).
-- name: SetGenerationBeats :exec
UPDATE generations SET beats = sqlc.arg('beats')::jsonb WHERE id = $1;

-- A stored copy of a finished clip (see internal/clipstore).
-- name: SetGenerationStored :exec
UPDATE generations SET stored_path = $2, stored_until = $3 WHERE id = $1;

-- Renews a stored clip. Only a clip whose file still exists can be renewed.
-- name: RenewGenerationStored :execrows
UPDATE generations SET stored_until = $2 WHERE id = $1 AND stored_path <> '';

-- Files whose time is up; the worker deletes each file, then clears the path.
-- name: ListExpiredStoredClips :many
SELECT id, stored_path FROM generations
WHERE stored_path <> '' AND stored_until < now()
LIMIT 200;

-- name: ClearGenerationStored :exec
UPDATE generations SET stored_path = '' WHERE id = $1;
