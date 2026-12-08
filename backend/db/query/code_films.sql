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
       (v.poster IS NOT NULL)::boolean AS has_poster, (v.cover IS NOT NULL)::boolean AS has_cover,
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
    build_log, loudness_lufs, readcheck, folder_changes, cover, cover_type)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
RETURNING id, film_id, number, created_at;

-- Versions without the poster and cover bytes (the page lists them; each picture has its own route).
-- name: ListCodeFilmVersions :many
SELECT id, film_id, number, source, video_path, video_name, size_bytes, duration_ms, width, height,
       (poster IS NOT NULL)::boolean AS has_poster, (cover IS NOT NULL)::boolean AS has_cover, srt, srt_name, treatment, facts, credits,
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
  AND (status NOT IN ('building', 'editing') OR build_started_at IS NULL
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
WHERE status IN ('building', 'editing');

-- name: GetCodeFilmBuild :one
SELECT status, build_log, build_error, build_voice, build_started_at, build_finished_at
FROM code_films WHERE id = $1;

-- Phase 3: edit requests (Claude Code in the folder, then a build). An edit takes the same lock as a
-- build: the film goes 'editing' unless a build or another edit runs (or one is stale).
-- name: StartCodeFilmEdit :one
UPDATE code_films
SET status = 'editing', build_log = '', build_error = '', build_voice = false,
    build_started_at = now(), build_finished_at = NULL, updated_at = now()
WHERE id = sqlc.arg(id)
  AND (status NOT IN ('building', 'editing') OR build_started_at IS NULL
       OR build_started_at < now() - make_interval(mins => sqlc.arg(stale_minutes)::integer))
RETURNING *;

-- The worker moves the film to another phase (editing → building) and restarts its clock.
-- name: SetCodeFilmPhase :exec
UPDATE code_films SET status = $2, build_error = '', build_started_at = now() WHERE id = $1;

-- name: NextCodeFilmEditNumber :one
SELECT (COALESCE(MAX(number), 0) + 1)::integer FROM code_film_edits WHERE film_id = $1;

-- name: CreateCodeFilmEdit :one
INSERT INTO code_film_edits (film_id, number, kind, request, parent_id, reverts_id, session_id, model, budget_usd, auth)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id;

-- Edits without their snapshot and log (the list); the version they made, by number.
-- name: ListCodeFilmEdits :many
SELECT e.id, e.film_id, e.number, e.kind, e.request, e.parent_id, e.reverts_id, e.status, e.session_id, e.model,
       e.reply, e.cost_usd, e.budget_usd, e.turns, e.changed_files, e.voice, e.version_id, e.error, e.auth,
       e.created_at, e.started_at, e.finished_at,
       (e.snapshot IS NOT NULL)::boolean AS has_snapshot,
       COALESCE(v.number, 0)::integer AS version_number,
       COALESCE(p.number, 0)::integer AS parent_number,
       COALESCE(r.number, 0)::integer AS reverts_number
FROM code_film_edits e
LEFT JOIN code_film_versions v ON v.id = e.version_id
LEFT JOIN code_film_edits p ON p.id = e.parent_id
LEFT JOIN code_film_edits r ON r.id = e.reverts_id
WHERE e.film_id = $1
ORDER BY e.number DESC;

-- One edit with its log (not the snapshot).
-- name: GetCodeFilmEdit :one
SELECT id, film_id, number, kind, request, parent_id, reverts_id, status, session_id, model, reply, cost_usd,
       budget_usd, turns, log, changed_files, voice, version_id, error, auth, created_at, started_at, finished_at,
       (snapshot IS NOT NULL)::boolean AS has_snapshot
FROM code_film_edits WHERE id = $1;

-- name: GetCodeFilmEditSnapshot :one
SELECT snapshot FROM code_film_edits WHERE id = $1;

-- The worker takes a queued edit (anything else was swept or already ran).
-- name: TakeCodeFilmEdit :one
UPDATE code_film_edits SET status = 'editing', started_at = now()
WHERE id = $1 AND status = 'queued'
RETURNING id;

-- name: SetCodeFilmEditSnapshot :exec
UPDATE code_film_edits SET snapshot = $2 WHERE id = $1;

-- name: SetCodeFilmEditLog :exec
UPDATE code_film_edits SET log = $2 WHERE id = $1;

-- name: SaveCodeFilmEdit :exec
UPDATE code_film_edits
SET status = sqlc.arg(status), session_id = sqlc.arg(session_id), reply = sqlc.arg(reply),
    cost_usd = sqlc.narg(cost_usd), turns = sqlc.arg(turns), log = sqlc.arg(log),
    changed_files = sqlc.arg(changed_files), voice = sqlc.arg(voice), version_id = sqlc.narg(version_id),
    error = sqlc.arg(error),
    finished_at = CASE WHEN sqlc.arg(status)::text IN ('done', 'failed') THEN now() ELSE finished_at END
WHERE id = sqlc.arg(id);

-- A worker that starts again: edits it was running when it stopped never finish.
-- name: FailInterruptedCodeFilmEdits :execrows
UPDATE code_film_edits SET status = 'failed', error = $1, finished_at = now()
WHERE status IN ('editing', 'building');
