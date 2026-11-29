ALTER TABLE workspaces ADD COLUMN pull_request_url TEXT NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN merge_commit TEXT NOT NULL DEFAULT '';
