-- name: ListProfiles :many
SELECT * FROM profiles
ORDER BY created_at DESC;

-- name: GetProfile :one
SELECT * FROM profiles
WHERE id = $1;

-- name: CreateProfile :one
INSERT INTO profiles (name, niche, description, provider, video_style, video_model, video_audio, look_notes, narrator_voice, default_format, default_camera, story_tone, story_pacing, picture_text)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: UpdateProfile :one
UPDATE profiles
SET name = $2,
    niche = $3,
    description = $4,
    provider = $5,
    video_style = $6,
    video_model = $7,
    video_audio = $8,
    look_notes = $9,
    narrator_voice = $10,
    default_format = $11,
    default_camera = $12,
    -- Left out of a request (NULL) = unchanged, so a client that does not know these fields cannot blank them.
    story_tone = COALESCE(sqlc.narg('story_tone')::text, story_tone),
    story_pacing = COALESCE(sqlc.narg('story_pacing')::text, story_pacing),
    picture_text = COALESCE(sqlc.narg('picture_text')::boolean, picture_text),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteProfile :execrows
DELETE FROM profiles
WHERE id = $1;

-- Sets (or, with NULL, clears) the cover picture. Does not touch updated_at: a
-- new cover is not an edit of the profile's settings.
-- name: SetProfileCover :one
UPDATE profiles
SET cover_image_id = $2
WHERE id = $1
RETURNING *;

-- For each profile that has one: the starting picture of shot 1 of its most recent video
-- whose shot 1 has a stored picture. Shown as the profile's cover when none was uploaded.
-- name: ListProfileAutoCovers :many
SELECT DISTINCT ON (v.profile_id) v.profile_id, s.image_id
FROM videos v
JOIN video_shots s ON s.video_id = v.id AND s.position = 1 AND s.image_id IS NOT NULL
ORDER BY v.profile_id, v.created_at DESC;

-- name: CountVideosByProfile :many
-- How many videos each profile has (profiles with none are left out), for the Profiles page.
SELECT profile_id, count(*)::int AS videos
FROM videos
GROUP BY profile_id;
