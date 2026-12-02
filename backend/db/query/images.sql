-- name: CreateImage :one
INSERT INTO images (content_type, size_bytes, data)
VALUES ($1, $2, $3)
RETURNING id, content_type, size_bytes, created_at;

-- name: ImageExists :one
SELECT EXISTS (SELECT 1 FROM images WHERE id = $1);

-- name: GetImage :one
SELECT id, content_type, size_bytes, data
FROM images
WHERE id = $1;

-- Removes an image once nothing uses it: not a clip's starting or ending image,
-- not a cast member or product picture, not a keyframe candidate, not a shot's
-- starting or ending picture. Called after the thing that used it is deleted.
-- (The cascades on cast_member_images and keyframe_images would otherwise
-- silently drop those links.)
-- name: DeleteImageIfUnused :exec
DELETE FROM images i
WHERE i.id = $1
  AND NOT EXISTS (SELECT 1 FROM generations g WHERE g.image_id = i.id OR g.end_image_id = i.id)
  AND NOT EXISTS (SELECT 1 FROM cast_member_images c WHERE c.image_id = i.id)
  AND NOT EXISTS (SELECT 1 FROM product_images pi WHERE pi.image_id = i.id)
  AND NOT EXISTS (SELECT 1 FROM keyframe_images k WHERE k.image_id = i.id)
  AND NOT EXISTS (SELECT 1 FROM keyframes kf WHERE i.id = ANY (kf.extra_image_ids) OR i.id = ANY (kf.cast_image_ids))
  AND NOT EXISTS (SELECT 1 FROM video_shots s WHERE s.image_id = i.id OR s.end_image_id = i.id)
  AND NOT EXISTS (SELECT 1 FROM profiles p WHERE p.cover_image_id = i.id);

-- Every picture a profile owns, collected BEFORE the profile is deleted so the
-- ones nothing else uses can be removed afterwards.
-- name: ListProfileImageIDs :many
SELECT g.image_id AS image_id FROM generations g
WHERE g.profile_id = $1 AND g.image_id IS NOT NULL
UNION
SELECT g.end_image_id FROM generations g
WHERE g.profile_id = $1 AND g.end_image_id IS NOT NULL
UNION
SELECT c.image_id FROM cast_member_images c JOIN cast_members m ON m.id = c.cast_id WHERE m.profile_id = $1
UNION
SELECT k.image_id
FROM keyframe_images k
JOIN keyframes f ON f.id = k.keyframe_id
WHERE f.profile_id = $1
UNION
SELECT s.image_id
FROM video_shots s
JOIN videos v ON v.id = s.video_id
WHERE v.profile_id = $1 AND s.image_id IS NOT NULL
UNION
SELECT s.end_image_id
FROM video_shots s
JOIN videos v ON v.id = s.video_id
WHERE v.profile_id = $1 AND s.end_image_id IS NOT NULL
UNION
SELECT p.cover_image_id
FROM profiles p
WHERE p.id = $1 AND p.cover_image_id IS NOT NULL;
