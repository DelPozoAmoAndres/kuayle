package migrations_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestGiteaPRClosedTransitionMigration guards 000043: workspaces that already
// had Gitea connected must receive the "PR closed without merge -> cancelled"
// rule, and rolling back must remove only that default rule.
func TestGiteaPRClosedTransitionMigration(t *testing.T) {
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

	require.NoError(t, migrator.Migrate(42))
	requireMigrationVersion(t, migrator, 42)

	db, err := sql.Open("pgx", testURL)
	require.NoError(t, err)
	require.NoError(t, db.Ping())
	t.Cleanup(func() { _ = db.Close() })

	userID, workspaceID := uuid.New(), uuid.New()
	mustExec(t, db, `INSERT INTO users (id,email,name,password_hash) VALUES ($1,'pr@example.test','PR','x')`, userID)
	mustExec(t, db, `INSERT INTO workspaces (id,name,slug,owner_id) VALUES ($1,'WS','ws-mig-43',$2)`, workspaceID, userID)
	mustExec(t, db, `INSERT INTO gitea_instances (id,workspace_id,instance_url,account_login,access_token,installed_by)
		VALUES ($1,$2,'https://gitea.example.lan','alnav','token',$3)`, uuid.New(), workspaceID, userID)

	require.NoError(t, migrator.Steps(1))
	requireMigrationVersion(t, migrator, 43)

	var target string
	require.NoError(t, db.QueryRow(`SELECT target_status FROM gitea_auto_transitions
		WHERE workspace_id = $1 AND event = 'pr_closed'`, workspaceID).Scan(&target))
	require.Equal(t, "cancelled", target)

	require.NoError(t, migrator.Steps(-1))
	requireMigrationVersion(t, migrator, 42)

	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM gitea_auto_transitions
		WHERE workspace_id = $1 AND event = 'pr_closed'`, workspaceID).Scan(&count))
	require.Zero(t, count)
}
