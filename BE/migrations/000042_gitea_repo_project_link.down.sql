DROP INDEX IF EXISTS idx_issues_gitea_repo;
ALTER TABLE issues DROP COLUMN IF EXISTS gitea_repo_id;

DROP INDEX IF EXISTS idx_gitea_repos_project;
ALTER TABLE gitea_repos DROP COLUMN IF EXISTS project_id;
