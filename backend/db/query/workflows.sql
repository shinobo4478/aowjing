-- name: CreateWorkflow :one
INSERT INTO workflows (profile_id, video_id, idea)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetWorkflow :one
SELECT * FROM workflows
WHERE id = $1;

-- A profile's workflows, newest first.
-- name: ListWorkflowsByProfile :many
SELECT * FROM workflows
WHERE profile_id = $1
ORDER BY created_at DESC;

-- name: SetWorkflowState :one
UPDATE workflows
SET state = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteWorkflow :execrows
DELETE FROM workflows
WHERE id = $1;
