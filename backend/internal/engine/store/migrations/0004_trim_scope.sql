ALTER TABLE projects DROP COLUMN setup_script;
ALTER TABLE projects DROP COLUMN run_script;
ALTER TABLE projects DROP COLUMN sandbox_image;
ALTER TABLE projects DROP COLUMN code_remote;

-- The status CHECK still allows 'idle': changing it means rebuilding workspaces, which chats reference,
-- and migrations run in a transaction where PRAGMA foreign_keys can't be turned off.
UPDATE workspaces SET status = 'active' WHERE status = 'idle';
