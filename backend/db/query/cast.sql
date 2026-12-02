-- Cast members: recurring characters, objects and places (see schema.sql). A member
-- belongs to the PROFILE's library (video_id IS NULL) or to ONE VIDEO (video_id set).
-- The profile queries below see the library only, so everything built before the
-- video cast existed behaves as it did.

-- name: ListCastMembers :many
SELECT * FROM cast_members
WHERE profile_id = $1 AND video_id IS NULL
ORDER BY position, created_at;

-- Every picture of a profile's library, grouped by the caller.
-- name: ListCastPictures :many
SELECT ci.cast_id, ci.image_id, ci.position
FROM cast_member_images ci
JOIN cast_members m ON m.id = ci.cast_id
WHERE m.profile_id = $1 AND m.video_id IS NULL
ORDER BY m.position, m.created_at, ci.position;

-- Any member of the profile, library or video's (the picture routes use this).
-- name: GetCastMember :one
SELECT * FROM cast_members
WHERE id = $1 AND profile_id = $2;

-- name: CountCastMembers :one
SELECT count(*) FROM cast_members WHERE profile_id = $1 AND video_id IS NULL;

-- name: CreateCastMember :one
INSERT INTO cast_members (profile_id, role, name, note, call_name, position)
VALUES ($1, $2, $3, $4, $5,
        COALESCE((SELECT max(position) FROM cast_members WHERE profile_id = $1 AND video_id IS NULL), 0) + 1)
RETURNING *;

-- name: UpdateCastMember :one
UPDATE cast_members
SET role = $3, name = $4, note = $5, call_name = $6
WHERE id = $1 AND profile_id = $2
RETURNING *;

-- The pictures of one member, collected BEFORE it is deleted so the ones
-- nothing else uses can be removed afterwards.
-- name: ListCastMemberImageIDs :many
SELECT image_id FROM cast_member_images WHERE cast_id = $1;

-- name: DeleteCastMember :execrows
DELETE FROM cast_members
WHERE id = $1 AND profile_id = $2;

-- Takes the lowest free position (1-4), or no row when all four are taken.
-- name: AddCastImage :one
INSERT INTO cast_member_images (cast_id, image_id, position)
SELECT $1, $2, p.n
FROM generate_series(1, 4) AS p(n)
WHERE NOT EXISTS (
    SELECT 1 FROM cast_member_images c
    WHERE c.cast_id = $1 AND c.position = p.n
)
ORDER BY p.n
LIMIT 1
RETURNING position;

-- name: RemoveCastImage :execrows
DELETE FROM cast_member_images
WHERE cast_id = $1 AND image_id = $2;

-- The members a picture request ticked (of that profile: its library or the cast of
-- any of its videos), in the cast's own order, for the handler to describe in the prompt.
-- name: ListCastMembersByIDs :many
SELECT * FROM cast_members
WHERE profile_id = $1 AND id = ANY($2::uuid[])
ORDER BY position, created_at;

-- name: ListCastPicturesByCast :many
SELECT cast_id, image_id, position
FROM cast_member_images
WHERE cast_id = ANY($1::uuid[])
ORDER BY cast_id, position;

-- --- the cast of ONE video ---------------------------------------------------

-- name: ListVideoCastMembers :many
SELECT * FROM cast_members
WHERE video_id = $1
ORDER BY position, created_at;

-- name: ListVideoCastPictures :many
SELECT ci.cast_id, ci.image_id, ci.position
FROM cast_member_images ci
JOIN cast_members m ON m.id = ci.cast_id
WHERE m.video_id = $1
ORDER BY m.position, m.created_at, ci.position;

-- name: GetVideoCastMember :one
SELECT * FROM cast_members
WHERE id = $1 AND video_id = $2;

-- name: CountVideoCastMembers :one
SELECT count(*) FROM cast_members WHERE video_id = $1;

-- name: CreateVideoCastMember :one
INSERT INTO cast_members (profile_id, video_id, role, name, note, call_name, position)
VALUES ($1, $2, $3, $4, $5, $6,
        COALESCE((SELECT max(position) FROM cast_members WHERE video_id = $2), 0) + 1)
RETURNING *;

-- name: UpdateVideoCastMember :one
UPDATE cast_members
SET role = $3, name = $4, note = $5, call_name = $6
WHERE id = $1 AND video_id = $2
RETURNING *;

-- name: DeleteVideoCastMember :execrows
DELETE FROM cast_members
WHERE id = $1 AND video_id = $2;

-- The pictures of a library member, linked (not copied) to its copy in a video: the
-- stored image is shared, and DeleteImageIfUnused keeps it while any member uses it.
-- name: CopyCastImages :exec
INSERT INTO cast_member_images (cast_id, image_id, position)
SELECT $2::uuid, s.image_id, s.position FROM cast_member_images s WHERE s.cast_id = $1;

-- --- the profile's style frame ----------------------------------------------

-- The profile's style frame: its one library member with the role 'style' (an example
-- frame of the profile's drawing style). A profile's look, not part of any film's cast.
-- name: GetProfileStyleMember :one
SELECT * FROM cast_members
WHERE profile_id = $1 AND video_id IS NULL AND role = 'style'
ORDER BY position, created_at
LIMIT 1;
