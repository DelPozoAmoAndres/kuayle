-- Link each Gitea repository to its Kuayle project and each synced issue to
-- the repository it belongs to.
--
-- Why: Gitea issue numbers are scoped to a repository, so issues coming from
-- two linked repos can share the same number. Before this migration Kuayle
-- only stored (gitea_instance_id, gitea_issue_index), which made those issues
-- collide and sent outgoing updates to whichever repo happened to be first.
-- The repo -> project mapping also lets re-linking a repo reuse the project
-- that already exists instead of creating a duplicate.

-- 1. Stable repository -> project link
ALTER TABLE gitea_repos ADD COLUMN IF NOT EXISTS project_id UUID REFERENCES projects(id) ON DELETE SET NULL;

-- Backfill from the project with the same name. When several projects share a
-- name (duplicates created by the old linking bug) prefer the one with more
-- issues, then the oldest one.
WITH candidates AS (
    SELECT DISTINCT ON (p.workspace_id, lower(trim(p.name)))
           p.id, p.workspace_id, lower(trim(p.name)) AS normalized_name
    FROM projects p
    ORDER BY p.workspace_id, lower(trim(p.name)),
             (SELECT count(*) FROM issues i WHERE i.project_id = p.id) DESC,
             p.created_at, p.id
)
UPDATE gitea_repos r
SET project_id = c.id
FROM candidates c
WHERE r.project_id IS NULL
  AND c.workspace_id = r.workspace_id
  AND c.normalized_name = lower(trim(r.full_name));

CREATE INDEX IF NOT EXISTS idx_gitea_repos_project ON gitea_repos(project_id);

-- 2. Issue -> repository link (repo numbers are not unique per instance)
ALTER TABLE issues ADD COLUMN IF NOT EXISTS gitea_repo_id UUID REFERENCES gitea_repos(id) ON DELETE SET NULL;

UPDATE issues i
SET gitea_repo_id = r.id
FROM gitea_repos r
WHERE i.gitea_repo_id IS NULL
  AND i.project_id IS NOT NULL
  AND r.project_id = i.project_id;

-- Best effort for issues whose project could not be mapped: when the
-- workspace has a single linked repo that must be it.
UPDATE issues i
SET gitea_repo_id = r.id
FROM gitea_repos r
WHERE i.gitea_repo_id IS NULL
  AND i.gitea_instance_id IS NOT NULL
  AND r.workspace_id = i.workspace_id
  AND (SELECT count(*) FROM gitea_repos r2 WHERE r2.workspace_id = i.workspace_id) = 1;

CREATE INDEX IF NOT EXISTS idx_issues_gitea_repo ON issues(gitea_repo_id, gitea_issue_index);
