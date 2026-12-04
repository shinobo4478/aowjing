-- Code films: finished films made outside the app (see schema.sql).

-- name: GetCodeFilmByFolder :one
SELECT * FROM code_films WHERE profile_id = $1 AND folder = $2;

-- name: CreateCodeFilm :one
INSERT INTO code_films (profile_id, folder, title)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetCodeFilm :one
SELECT * FROM code_films WHERE id = $1;

-- name: RenameCodeFilm :one
UPDATE code_films SET title = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: TouchCodeFilm :exec
UPDATE code_films SET updated_at = now() WHERE id = $1;

-- name: DeleteCodeFilm :execrows
DELETE FROM code_films WHERE id = $1;

-- The films of a profile, newest change first, with what the list shows of their latest version.
-- name: ListCodeFilms :many
SELECT f.*,
       v.id AS version_id, v.number AS version_number, v.duration_ms, v.width, v.height, v.size_bytes,
       (v.poster IS NOT NULL)::boolean AS has_poster,
       (SELECT COUNT(*) FROM youtube_uploads u JOIN code_film_versions x ON x.id = u.code_film_version_id
        WHERE x.film_id = f.id)::bigint AS upload_count
FROM code_films f
JOIN LATERAL (
    SELECT * FROM code_film_versions cv WHERE cv.film_id = f.id ORDER BY cv.number DESC LIMIT 1
) v ON true
WHERE f.profile_id = $1
ORDER BY f.updated_at DESC;

-- name: NextCodeFilmVersionNumber :one
SELECT (COALESCE(MAX(number), 0) + 1)::integer FROM code_film_versions WHERE film_id = $1;

-- name: CreateCodeFilmVersion :one
INSERT INTO code_film_versions (film_id, number, source, video_path, video_name, size_bytes, duration_ms,
    width, height, poster, poster_type, srt, srt_name, treatment, facts, credits,
    build_log, loudness_lufs, readcheck, folder_changes)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
RETURNING id, film_id, number, created_at;

-- Versions without the poster bytes (the page lists them; the poster has its own route).
-- name: ListCodeFilmVersions :many
SELECT id, film_id, number, source, video_path, video_name, size_bytes, duration_ms, width, height,
       (poster IS NOT NULL)::boolean AS has_poster, srt, srt_name, treatment, facts, credits,
       build_log, loudness_lufs, readcheck, folder_changes, created_at
FROM code_film_versions WHERE film_id = $1 ORDER BY number DESC;

-- name: GetCodeFilmVersion :one
SELECT * FROM code_film_versions WHERE id = $1 AND film_id = $2;

-- name: ListCodeFilmVideoPaths :many
SELECT video_path FROM code_film_versions WHERE film_id = $1;

-- Every film file a profile owns, read BEFORE the profile is deleted (the rows go with it, the files must be removed by hand).
-- name: ListProfileCodeFilmPaths :many
SELECT v.video_path FROM code_film_versions v JOIN code_films f ON f.id = v.film_id WHERE f.profile_id = $1;

-- name: ListCodeFilmUploads :many
SELECT u.*, v.number AS version_number, c.name AS channel_name
FROM youtube_uploads u
JOIN code_film_versions v ON v.id = u.code_film_version_id
JOIN channels c ON c.id = u.channel_id
WHERE v.film_id = $1
ORDER BY u.created_at DESC;

-- name: CreateCodeFilmUpload :one
INSERT INTO youtube_uploads (code_film_version_id, channel_id, youtube_video_id, privacy, title, synthetic)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- Phase 2: a build of the film's folder. Marks the film building unless a build is already
-- running; one that started more than stale_minutes ago is taken as dead (the worker stopped).
-- name: StartCodeFilmBuild :one
UPDATE code_films
SET status = 'building', build_log = '', build_error = '', build_voice = sqlc.arg(voice)::boolean,
    build_started_at = now(), build_finished_at = NULL, updated_at = now()
WHERE id = sqlc.arg(id)
  AND (status <> 'building' OR build_started_at IS NULL
       OR build_started_at < now() - make_interval(mins => sqlc.arg(stale_minutes)::integer))
RETURNING *;

-- The worker begins the build (it may have waited behind another one).
-- name: RunningCodeFilmBuild :exec
UPDATE code_films SET status = 'building', build_error = '', build_started_at = now(), build_log = $2
WHERE id = $1;

-- name: SetCodeFilmBuildLog :exec
UPDATE code_films SET build_log = $2 WHERE id = $1;

-- name: FinishCodeFilmBuild :exec
UPDATE code_films
SET status = sqlc.arg(status), build_log = sqlc.arg(build_log), build_error = sqlc.arg(build_error),
    build_finished_at = now(), updated_at = now()
WHERE id = sqlc.arg(id);

-- A worker that starts again finds builds it was running when it stopped.
-- name: FailInterruptedCodeFilmBuilds :execrows
UPDATE code_films SET status = 'failed', build_error = $1, build_finished_at = now()
WHERE status = 'building';

-- name: GetCodeFilmBuild :one
SELECT status, build_log, build_error, build_voice, build_started_at, build_finished_at
FROM code_films WHERE id = $1;
