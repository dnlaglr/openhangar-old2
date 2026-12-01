-- name: InsertWorkspace :one
-- Takes the lowest block of 10 ports no live workspace holds, starting at 40000.
INSERT INTO workspaces (id, project_id, name, slug, status, created_at, updated_at, port_base)
VALUES (@id, @project_id, @name, @slug, @status, @created_at, @updated_at, (
    SELECT MIN(c.port_base) FROM (
        SELECT 40000 AS port_base
        UNION ALL
        SELECT port_base + 10 FROM workspaces WHERE status != 'archived'
    ) c
    WHERE NOT EXISTS (SELECT 1 FROM workspaces w WHERE w.status != 'archived' AND w.port_base = c.port_base)
))
RETURNING port_base;

-- name: GetWorkspace :one
SELECT * FROM workspaces WHERE id = ?;

-- name: ListWorkspaceSlugs :many
SELECT slug FROM workspaces WHERE project_id = ?;

-- name: UpdateWorkspaceStatus :execrows
UPDATE workspaces SET status = @to_status, updated_at = @updated_at WHERE id = @id AND status = @from_status;

-- name: DeleteWorkspace :exec
DELETE FROM workspaces WHERE id = ?;

-- name: ListWorkspaces :many
SELECT * FROM workspaces WHERE project_id = ? ORDER BY created_at, id;

-- name: ListWorkspacesByStatus :many
SELECT * FROM workspaces WHERE status = ? ORDER BY created_at, id;

-- name: UpdateWorkspacePullRequestURL :exec
UPDATE workspaces SET pull_request_url = @pull_request_url, updated_at = @updated_at WHERE id = @id;

-- name: UpdateWorkspaceMergeCommit :exec
UPDATE workspaces SET merge_commit = @merge_commit, updated_at = @updated_at WHERE id = @id;
