-- name: CreateVideo :one
INSERT INTO videos (profile_id, title, scene, scene_th, video_model, video_audio, aspect, camera, topic, mode)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetVideo :one
SELECT * FROM videos
WHERE id = $1;

-- name: ListVideosByProfile :many
SELECT v.id, v.profile_id, v.title, v.created_at, v.updated_at, v.video_model, v.video_audio, v.aspect, v.camera,
       COUNT(s.id)::int AS shot_count,
       COALESCE(SUM(s.seconds), 0)::int AS total_seconds,
       (SELECT s1.image_id FROM video_shots s1 WHERE s1.video_id = v.id AND s1.position = 1) AS thumb_image_id
FROM videos v
LEFT JOIN video_shots s ON s.video_id = v.id
WHERE v.profile_id = $1
GROUP BY v.id
ORDER BY v.created_at DESC;

-- name: UpdateVideoTitle :one
UPDATE videos
SET title = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateVideoScene :one
UPDATE videos
SET scene = $2,
    scene_th = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteVideo :execrows
DELETE FROM videos
WHERE id = $1;

-- Every picture of a video's shots, collected BEFORE the video is deleted so
-- the ones nothing else uses can be removed afterwards.
-- name: ListVideoImageIDs :many
SELECT s.image_id AS image_id
FROM video_shots s
WHERE s.video_id = $1 AND s.image_id IS NOT NULL
UNION
SELECT e.end_image_id
FROM video_shots e
WHERE e.video_id = $1 AND e.end_image_id IS NOT NULL
UNION
SELECT c.image_id
FROM video_scenes c
WHERE c.video_id = $1 AND c.image_id IS NOT NULL
UNION
SELECT m.image_id
FROM cast_member_images m JOIN cast_members cm ON cm.id = m.cast_id
WHERE cm.video_id = $1;

-- name: ListShots :many
SELECT * FROM video_shots
WHERE video_id = $1
ORDER BY position;

-- name: GetShot :one
SELECT * FROM video_shots
WHERE id = $1;

-- name: CountShots :one
SELECT COUNT(*)::int FROM video_shots
WHERE video_id = $1;

-- Adds a shot at the end.
-- name: CreateShot :one
INSERT INTO video_shots (video_id, position, prompt, seconds)
VALUES (
    $1,
    (SELECT COALESCE(MAX(position), 0) + 1 FROM video_shots WHERE video_id = $1),
    $2,
    $3
)
RETURNING *;

-- Adds a drafted shot (from the script helper) at the end, with its picture
-- prompt already filled in.
-- name: CreateShotWithPlan :one
INSERT INTO video_shots (video_id, position, prompt, seconds, picture_prompt, end_picture_prompt,
                         prompt_th, picture_prompt_th, end_picture_prompt_th, narration_th)
VALUES (
    $1,
    (SELECT COALESCE(MAX(position), 0) + 1 FROM video_shots WHERE video_id = $1),
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8,
    $9
)
RETURNING *;

-- Changing the plan clears the approval: it applied to the plan that was
-- looked at, not to whatever the shot becomes.
-- name: UpdateShot :one
UPDATE video_shots
SET approved = CASE
        WHEN prompt = $2 AND seconds = $3 AND image_url = $4
             AND image_id IS NOT DISTINCT FROM sqlc.narg('image_id')::uuid
             AND end_image_id IS NOT DISTINCT FROM sqlc.narg('end_image_id')::uuid
        THEN approved ELSE false END,
    prompt = $2,
    seconds = $3,
    image_url = $4,
    image_id = sqlc.narg('image_id')::uuid,
    end_image_id = sqlc.narg('end_image_id')::uuid,
    picture_prompt = sqlc.arg('picture_prompt')::text,
    end_picture_prompt = sqlc.arg('end_picture_prompt')::text,
    prompt_th = sqlc.arg('prompt_th')::text,
    picture_prompt_th = sqlc.arg('picture_prompt_th')::text,
    end_picture_prompt_th = sqlc.arg('end_picture_prompt_th')::text,
    narration_th = sqlc.arg('narration_th')::text,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetShotApproved :one
UPDATE video_shots
SET approved = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteShot :execrows
DELETE FROM video_shots
WHERE id = $1;

-- Closes the gap a deleted shot leaves: 1, 2, 4 becomes 1, 2, 3. One statement;
-- the unique constraint on position is deferred, so the temporary overlap while
-- it runs is fine.
-- name: CompactShotPositions :exec
UPDATE video_shots s
SET position = r.n
FROM (
    SELECT t.id, ROW_NUMBER() OVER (ORDER BY t.position)::smallint AS n
    FROM video_shots t
    WHERE t.video_id = $1
) r
WHERE s.id = r.id AND s.position <> r.n;

-- name: SetShotPosition :exec
UPDATE video_shots
SET position = $3
WHERE id = $1 AND video_id = $2;

-- Every attempt at one shot, newest first, for choosing the take to use.
-- name: ListShotAttempts :many
SELECT g.id AS id,
       g.status AS status,
       g.output AS output,
       g.error AS error,
       g.seconds AS seconds,
       g.video_model AS video_model,
       g.stored_path AS stored_path,
       g.stored_until AS stored_until,
       g.created_at AS created_at
FROM generations g
WHERE g.shot_id = $1
ORDER BY g.created_at DESC;

-- Picks (or, with NULL, clears) the take of a shot. The handler has checked the
-- attempt belongs to the shot and succeeded.
-- name: SetShotChosen :one
UPDATE video_shots
SET chosen_generation_id = sqlc.narg('generation_id')::uuid,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- The take of each shot of a video: the one the owner chose if it succeeded,
-- else the newest successful attempt. `chosen` says which of the two it is.
-- name: ListShotTakes :many
SELECT DISTINCT ON (s.id)
       s.id AS shot_id,
       g.id AS id,
       g.status AS status,
       g.output AS output,
       g.error AS error,
       g.seconds AS seconds,
       g.video_model AS video_model,
       g.stored_path AS stored_path,
       g.stored_until AS stored_until,
       g.created_at AS created_at,
       COALESCE(g.id = s.chosen_generation_id, false)::boolean AS chosen
FROM video_shots s
JOIN generations g ON g.shot_id = s.id AND g.status = 'succeeded'
WHERE s.video_id = $1
ORDER BY s.id, COALESCE(g.id = s.chosen_generation_id, false) DESC, g.created_at DESC;

-- The newest attempt at each shot of a video, and how many attempts there have
-- been, so the page can show each shot's current result without a request per
-- shot.
-- name: ListShotLatestGenerations :many
SELECT DISTINCT ON (g.shot_id)
       g.shot_id AS shot_id,
       g.id AS id,
       g.status AS status,
       g.output AS output,
       g.error AS error,
       g.seconds AS seconds,
       g.video_model AS video_model,
       g.stored_path AS stored_path,
       g.stored_until AS stored_until,
       g.created_at AS created_at,
       (SELECT COUNT(*) FROM generations x WHERE x.shot_id = g.shot_id)::int AS attempts
FROM generations g
WHERE g.shot_id IN (SELECT id FROM video_shots WHERE video_id = $1)
ORDER BY g.shot_id, g.created_at DESC;

-- name: UpdateVideoModel :one
UPDATE videos
SET video_model = $2,
    video_audio = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- Sets which lip-sync model makes this shot ('' = an ordinary clip). It changes what the
-- clip will be, so the approval is cleared like any change to the plan.
-- name: SetShotLipsync :one
UPDATE video_shots
SET lipsync_model = $2,
    approved = CASE WHEN lipsync_model = $2 THEN approved ELSE false END,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateVideoCamera :one
UPDATE videos
SET camera = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateVideoAspect :one
UPDATE videos
SET aspect = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- The places of a video (video_scenes).
-- name: ListSceneRows :many
SELECT * FROM video_scenes
WHERE video_id = $1
ORDER BY position;

-- name: GetSceneRow :one
SELECT * FROM video_scenes
WHERE id = $1;

-- name: CountSceneRows :one
SELECT COUNT(*)::int FROM video_scenes
WHERE video_id = $1;

-- name: CreateSceneRow :one
INSERT INTO video_scenes (video_id, position, name, scene, scene_th, image_id)
VALUES (
    $1,
    (SELECT COALESCE(MAX(position), 0) + 1 FROM video_scenes WHERE video_id = $1),
    $2, $3, $4, sqlc.narg('image_id')::uuid
)
RETURNING *;

-- name: UpdateSceneRow :one
UPDATE video_scenes
SET name = $2,
    scene = $3,
    scene_th = $4,
    image_id = sqlc.narg('image_id')::uuid,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteSceneRow :execrows
DELETE FROM video_scenes
WHERE id = $1;

-- Which scene a shot happens in (NULL = the video's own). It changes what the shot's PICTURE is made
-- from, not the clip, so it does not clear the shot's OK (like the picture prompt).
-- name: SetShotSceneID :one
UPDATE video_shots
SET scene_id = sqlc.narg('scene_id')::uuid,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- Sets (or clears, with '[]') a shot's beats. Approval is lost when they change.
-- name: SetShotBeats :one
UPDATE video_shots
SET approved = CASE WHEN beats = sqlc.arg('beats')::jsonb THEN approved ELSE false END,
    beats = sqlc.arg('beats')::jsonb,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- The product a video is about (NULL = none).
-- name: SetVideoProduct :one
UPDATE videos
SET product_id = sqlc.narg('product_id')::uuid,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- Who is in this shot: NULL = the whole cast, an array = only those members (empty = nobody).
-- References only, so the approval is not touched.
-- name: SetShotCast :one
UPDATE video_shots
SET cast_ids = sqlc.narg('cast_ids')::uuid[],
    updated_at = now()
WHERE id = $1
RETURNING *;

-- Which pictures an Omni clip of this shot gets besides its first frame: auto | frame | refs.
-- name: SetShotClipRefs :one
UPDATE video_shots
SET clip_refs = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- A cast member left the video: take it out of every shot's list (a list that was NULL stays NULL).
-- name: RemoveCastFromShots :exec
UPDATE video_shots
SET cast_ids = array_remove(cast_ids, $2::uuid)
WHERE video_id = $1 AND cast_ids IS NOT NULL;

-- name: SetVideoVoiceover :one
UPDATE videos SET voiceover = $2, updated_at = now() WHERE id = $1
RETURNING *;

-- The sound of the video's own place (Gemini Omni clips); see videos.scene_sound.
-- name: SetVideoSceneSound :one
UPDATE videos SET scene_sound = $2, scene_sound_th = $3, updated_at = now() WHERE id = $1
RETURNING *;

-- The sound of one place of a video; see video_scenes.sound.
-- name: SetSceneRowSound :one
UPDATE video_scenes SET sound = $2, sound_th = $3, updated_at = now() WHERE id = $1
RETURNING *;

-- Music inside the clip (a one-clip video on Gemini Omni); see videos.music.
-- name: SetVideoMusic :one
UPDATE videos SET music = $2, updated_at = now() WHERE id = $1
RETURNING *;

-- The cast the shots were last written or fitted for (see videos.cast_sig).
-- name: SetVideoCastSig :one
UPDATE videos SET cast_sig = $2 WHERE id = $1
RETURNING *;
