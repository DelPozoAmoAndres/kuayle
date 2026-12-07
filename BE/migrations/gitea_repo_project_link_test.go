package migrations_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestGiteaRepoProjectLinkMigration guards 000042: each Gitea repo must be
// linked to its project (reusing duplicates) and each synced issue to the repo
// it came from, which is what fixes multi-repo webhooks and duplicate projects.
func TestGiteaRepoProjectLinkMigration(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured")
	}

	admin, err := sql.Open("pgx", databaseURL)
	require.NoError(t, err)
	defer func() { _ = admin.Close() }()

	databaseName := "kuayle_migration_" + uuid.NewString()
	_, err = admin.Exec(`CREATE DATABASE "` + databaseName + `"`)
	if postgresCode(err) == "42501" {
		t.Skip("DATABASE_URL user cannot create an isolated migration database")
	}
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = admin.Exec(`DROP DATABASE "` + databaseName + `" WITH (FORCE)`) })

	testURL := databaseURLWithName(t, databaseURL, databaseName)
	migrator, err := migrate.New("file://.", testURL)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = migrator.Close() })

	require.NoError(t, migrator.Migrate(41))
	requireMigrationVersion(t, migrator, 41)

	db, err := sql.Open("pgx", testURL)
	require.NoError(t, err)
	require.NoError(t, db.Ping())
	t.Cleanup(func() { _ = db.Close() })

	userID, workspaceID := uuid.New(), uuid.New()
	instanceID := uuid.New()
	repoA, repoB := uuid.New(), uuid.New()
	projectA, projectADuplicate, projectB := uuid.New(), uuid.New(), uuid.New()
	issueA, issueB, issueUnmapped := uuid.New(), uuid.New(), uuid.New()

	mustExec(t, db, `INSERT INTO users (id,email,name,password_hash) VALUES ($1,'m@example.test','M','x')`, userID)
	mustExec(t, db, `INSERT INTO workspaces (id,name,slug,owner_id) VALUES ($1,'WS','ws-mig-42',$2)`, workspaceID, userID)
	mustExec(t, db, `INSERT INTO gitea_instances (id,workspace_id,instance_url,account_login,access_token,installed_by)
		VALUES ($1,$2,'https://gitea.example.lan','alnav','token',$3)`, instanceID, workspaceID, userID)

	// Two linked repos.
	mustExec(t, db, `INSERT INTO gitea_repos (id,instance_id,workspace_id,gitea_repo_id,full_name,default_branch,is_active)
		VALUES ($1,$2,$3,101,'acme/backend','main',true)`, repoA, instanceID, workspaceID)
	mustExec(t, db, `INSERT INTO gitea_repos (id,instance_id,workspace_id,gitea_repo_id,full_name,default_branch,is_active)
		VALUES ($1,$2,$3,102,'acme/frontend','main',true)`, repoB, instanceID, workspaceID)

	// "acme/backend" was duplicated by the old linking bug; the copy with the
	// issue must win. "acme/frontend" has a single project.
	mustExec(t, db, `INSERT INTO projects (id,workspace_id,name) VALUES ($1,$2,'acme/backend')`, projectADuplicate, workspaceID)
	mustExec(t, db, `INSERT INTO projects (id,workspace_id,name) VALUES ($1,$2,'acme/backend')`, projectA, workspaceID)
	mustExec(t, db, `INSERT INTO projects (id,workspace_id,name) VALUES ($1,$2,'acme/frontend')`, projectB, workspaceID)

	// Both issues share the same Gitea number (1) but live in different repos.
	mustExec(t, db, `INSERT INTO issues (id,workspace_id,project_id,number,identifier_text,title,creator_id,status,gitea_issue_index,gitea_instance_id)
		VALUES ($1,$2,$3,1,'BACK-1','backend issue',$4,'todo',1,$5)`, issueA, workspaceID, projectA, userID, instanceID)
	mustExec(t, db, `INSERT INTO issues (id,workspace_id,project_id,number,identifier_text,title,creator_id,status,gitea_issue_index,gitea_instance_id)
		VALUES ($1,$2,$3,1,'FRONT-1','frontend issue',$4,'todo',1,$5)`, issueB, workspaceID, projectB, userID, instanceID)
	// An issue whose project has no linked repo: the single-repo fallback does
	// not apply here (two repos), so it must stay unmapped instead of guessing.
	unmappedProject := uuid.New()
	mustExec(t, db, `INSERT INTO projects (id,workspace_id,name) VALUES ($1,$2,'manual project')`, unmappedProject, workspaceID)
	mustExec(t, db, `INSERT INTO issues (id,workspace_id,project_id,number,identifier_text,title,creator_id,status,gitea_issue_index,gitea_instance_id)
		VALUES ($1,$2,$3,2,'MAN-1','manual issue',$4,'todo',2,$5)`, issueUnmapped, workspaceID, unmappedProject, userID, instanceID)

	require.NoError(t, migrator.Steps(1))
	requireMigrationVersion(t, migrator, 42)

	var repoAProject, repoBProject uuid.NullUUID
	require.NoError(t, db.QueryRow(`SELECT project_id FROM gitea_repos WHERE id=$1`, repoA).Scan(&repoAProject))
	require.NoError(t, db.QueryRow(`SELECT project_id FROM gitea_repos WHERE id=$1`, repoB).Scan(&repoBProject))
	require.True(t, repoAProject.Valid)
	require.Equal(t, projectA, repoAProject.UUID, "must pick the duplicate that already holds work")
	require.True(t, repoBProject.Valid)
	require.Equal(t, projectB, repoBProject.UUID)

	var issueARepo, issueBRepo uuid.NullUUID
	require.NoError(t, db.QueryRow(`SELECT gitea_repo_id FROM issues WHERE id=$1`, issueA).Scan(&issueARepo))
	require.NoError(t, db.QueryRow(`SELECT gitea_repo_id FROM issues WHERE id=$1`, issueB).Scan(&issueBRepo))
	require.True(t, issueARepo.Valid)
	require.Equal(t, repoA, issueARepo.UUID)
	require.True(t, issueBRepo.Valid)
	require.Equal(t, repoB, issueBRepo.UUID, "same Gitea number in another repo must map to its own repo")

	var unmapped uuid.NullUUID
	require.NoError(t, db.QueryRow(`SELECT gitea_repo_id FROM issues WHERE id=$1`, issueUnmapped).Scan(&unmapped))
	require.False(t, unmapped.Valid, "must not guess when the project has no repo and several are linked")

	// The point of the migration: the same Gitea number in two repos can be
	// looked up by repo without ambiguity.
	var sameNumber int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM issues WHERE gitea_repo_id IS NOT NULL AND gitea_issue_index = 1`).Scan(&sameNumber))
	require.Equal(t, 2, sameNumber)

	// Rollback removes both links.
	require.NoError(t, migrator.Steps(-1))
	requireMigrationVersion(t, migrator, 41)
	requireColumnMissing(t, db, "issues", "gitea_repo_id")
	requireColumnMissing(t, db, "gitea_repos", "project_id")
}
