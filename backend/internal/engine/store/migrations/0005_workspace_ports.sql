-- Each live workspace owns the ports port_base .. port_base+9; archived workspaces give theirs back.
ALTER TABLE workspaces ADD COLUMN port_base INTEGER NOT NULL DEFAULT 0;

UPDATE workspaces
SET port_base = 40000 + 10 * (
    SELECT COUNT(*) FROM workspaces o
    WHERE o.status != 'archived' AND (o.created_at, o.id) < (workspaces.created_at, workspaces.id)
)
WHERE status != 'archived';

CREATE UNIQUE INDEX workspaces_port_base ON workspaces (port_base) WHERE status != 'archived';
