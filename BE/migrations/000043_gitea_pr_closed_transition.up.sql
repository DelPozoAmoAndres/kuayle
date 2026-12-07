-- Pull requests closed without merging now cancel the issue they were working
-- on. Workspaces that connected Gitea before this rule existed get it here;
-- new connections seed it in Connect.
INSERT INTO gitea_auto_transitions (workspace_id, event, target_status, is_active)
SELECT i.workspace_id, 'pr_closed', 'cancelled', true
FROM gitea_instances i
ON CONFLICT (workspace_id, event) DO NOTHING;
