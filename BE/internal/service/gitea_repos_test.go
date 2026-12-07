package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/dto"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/kuayle/kuayle-backend/pkg/crypto"
	"github.com/stretchr/testify/require"
)

// --- stubs -----------------------------------------------------------------

type stubProjectRepo struct {
	repository.ProjectRepo
	byName  map[string]*domain.Project
	created []*domain.Project
}

func newStubProjectRepo() *stubProjectRepo {
	return &stubProjectRepo{byName: map[string]*domain.Project{}}
}

func (s *stubProjectRepo) FindByName(_ context.Context, _ uuid.UUID, name string) (*domain.Project, error) {
	return s.byName[strings.ToLower(strings.TrimSpace(name))], nil
}

func (s *stubProjectRepo) Create(_ context.Context, project *domain.Project) error {
	s.created = append(s.created, project)
	s.byName[strings.ToLower(strings.TrimSpace(project.Name))] = project
	return nil
}

type stubLinkRepo struct {
	repository.GiteaRepo
	inst    *domain.GiteaInstance
	linked  map[int64]*domain.GiteaRepoModel
	created []*domain.GiteaRepoModel
}

func (s *stubLinkRepo) GetInstanceByWorkspace(_ context.Context, _ uuid.UUID) (*domain.GiteaInstance, error) {
	return s.inst, nil
}

func (s *stubLinkRepo) GetRepoByGiteaID(_ context.Context, _ uuid.UUID, id int64) (*domain.GiteaRepoModel, error) {
	return s.linked[id], nil
}

func (s *stubLinkRepo) CreateRepo(_ context.Context, repo *domain.GiteaRepoModel) error {
	if repo.ID == uuid.Nil {
		repo.ID = uuid.New()
	}
	s.linked[repo.GiteaRepoID] = repo
	s.created = append(s.created, repo)
	return nil
}

func (s *stubLinkRepo) SetRepoProject(_ context.Context, repoID, projectID uuid.UUID) error {
	for _, repo := range s.linked {
		if repo.ID == repoID {
			id := projectID
			repo.ProjectID = &id
		}
	}
	return nil
}

// --- LinkRepos: no duplicate projects on reconnect -------------------------

func TestLinkReposReusesProjectsAcrossReconnects(t *testing.T) {
	key := crypto.DeriveKey("gitea-link-test")
	encryptedToken, err := crypto.Encrypt("pat", key)
	require.NoError(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/repos/search" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":    true,
			"count": 2,
			"data": []map[string]any{
				{"id": 1, "full_name": "acme/backend", "default_branch": "main"},
				{"id": 2, "full_name": "acme/frontend", "default_branch": "main"},
			},
		})
	}))
	defer server.Close()

	inst := &domain.GiteaInstance{
		ID:          uuid.New(),
		WorkspaceID: uuid.New(),
		InstanceURL: server.URL,
		AccessToken: encryptedToken,
	}

	projects := newStubProjectRepo()
	gtRepo := &stubLinkRepo{inst: inst, linked: map[int64]*domain.GiteaRepoModel{}}
	svc := &GiteaService{gtRepo: gtRepo, projectRepo: projects, encryptionKey: key}

	req := dto.LinkGiteaReposRequest{GiteaRepoIDs: []int64{1, 2}}
	require.NoError(t, svc.LinkRepos(context.Background(), inst.WorkspaceID, req))
	require.Len(t, projects.created, 2, "one project per linked repository")
	require.Len(t, gtRepo.created, 2)
	for _, repo := range gtRepo.created {
		require.NotNil(t, repo.ProjectID, "linked repo must point at its project")
		require.Equal(t, projects.byName[repo.FullName].ID, *repo.ProjectID)
	}

	// Disconnect deletes the linked repo rows (gitea_instances cascade) but the
	// projects stay in Kuayle. Re-linking must reconnect them, not duplicate.
	gtRepo.linked = map[int64]*domain.GiteaRepoModel{}
	gtRepo.created = nil

	require.NoError(t, svc.LinkRepos(context.Background(), inst.WorkspaceID, req))
	require.Len(t, projects.created, 2, "re-linking must not create new projects")
	require.Len(t, gtRepo.created, 2)
	for _, repo := range gtRepo.created {
		existing := projects.byName[repo.FullName]
		require.NotNil(t, existing)
		require.NotNil(t, repo.ProjectID)
		require.Equal(t, existing.ID, *repo.ProjectID, "repo must be reconnected to the existing project")
	}

	// Unlinking keeps the row (inactive) so the project link survives.
	gtRepo.linked[1].IsActive = false
	gtRepo.created = nil
	require.NoError(t, svc.LinkRepos(context.Background(), inst.WorkspaceID, dto.LinkGiteaReposRequest{GiteaRepoIDs: []int64{1}}))
	require.True(t, gtRepo.linked[1].IsActive, "re-linking must reactivate the repo")
	require.Len(t, projects.created, 2, "reactivating must not create a project")
	require.Equal(t, projects.byName["acme/backend"].ID, *gtRepo.linked[1].ProjectID)
}

// --- getRepoForIssue: the issue's repo, never an arbitrary one -------------

type stubReposForIssue struct {
	repository.GiteaRepo
	inst      *domain.GiteaInstance
	byID      map[uuid.UUID]*domain.GiteaRepoModel
	byProject map[uuid.UUID]*domain.GiteaRepoModel
	listed    []domain.GiteaRepoModel
}

func (s *stubReposForIssue) GetInstanceByWorkspace(_ context.Context, _ uuid.UUID) (*domain.GiteaInstance, error) {
	return s.inst, nil
}

func (s *stubReposForIssue) GetRepoByID(_ context.Context, id uuid.UUID) (*domain.GiteaRepoModel, error) {
	return s.byID[id], nil
}

func (s *stubReposForIssue) GetRepoByProjectID(_ context.Context, _, projectID uuid.UUID) (*domain.GiteaRepoModel, error) {
	return s.byProject[projectID], nil
}

func (s *stubReposForIssue) ListReposByWorkspace(_ context.Context, _ uuid.UUID) ([]domain.GiteaRepoModel, error) {
	return s.listed, nil
}

func TestGetRepoForIssueUsesTheRepositoryOfItsProject(t *testing.T) {
	workspaceID := uuid.New()
	inst := &domain.GiteaInstance{ID: uuid.New(), WorkspaceID: workspaceID}
	repoA := &domain.GiteaRepoModel{ID: uuid.New(), WorkspaceID: workspaceID, FullName: "acme/a", IsActive: true}
	repoB := &domain.GiteaRepoModel{ID: uuid.New(), WorkspaceID: workspaceID, FullName: "acme/b", IsActive: true}
	projectB := uuid.New()

	svc := &GiteaService{gtRepo: &stubReposForIssue{
		inst:      inst,
		byID:      map[uuid.UUID]*domain.GiteaRepoModel{repoA.ID: repoA, repoB.ID: repoB},
		byProject: map[uuid.UUID]*domain.GiteaRepoModel{projectB: repoB},
		// Alphabetically first: the old implementation always returned this one.
		listed: []domain.GiteaRepoModel{*repoA, *repoB},
	}}

	issue := &domain.Issue{
		ID: uuid.New(), WorkspaceID: workspaceID, Identifier: "APP-1",
		ProjectID: &projectB,
	}

	repo, _, err := svc.getRepoForIssue(context.Background(), issue)
	require.NoError(t, err)
	require.Equal(t, repoB.ID, repo.ID, "must use the repo mapped to the issue's project")

	// An explicit repository on the issue wins (e.g. the issue was moved).
	issue.GiteaRepoID = &repoA.ID
	repo, _, err = svc.getRepoForIssue(context.Background(), issue)
	require.NoError(t, err)
	require.Equal(t, repoA.ID, repo.ID)

	// Ambiguous: several repos and nothing links the issue to one of them.
	issue.GiteaRepoID = nil
	issue.ProjectID = nil
	_, _, err = svc.getRepoForIssue(context.Background(), issue)
	require.Error(t, err, "must not guess between several repositories")
}

func TestIssueWebURL(t *testing.T) {
	workspaceID := uuid.New()
	inst := &domain.GiteaInstance{ID: uuid.New(), WorkspaceID: workspaceID, InstanceURL: "https://gitea.example.lan/"}
	repo := &domain.GiteaRepoModel{ID: uuid.New(), WorkspaceID: workspaceID, FullName: "acme/app", IsActive: true}
	projectID := uuid.New()
	index := int64(42)

	svc := &GiteaService{gtRepo: &stubReposForIssue{
		inst:      inst,
		byID:      map[uuid.UUID]*domain.GiteaRepoModel{repo.ID: repo},
		byProject: map[uuid.UUID]*domain.GiteaRepoModel{projectID: repo},
		listed:    []domain.GiteaRepoModel{*repo},
	}}

	issue := &domain.Issue{
		ID: uuid.New(), WorkspaceID: workspaceID, Identifier: "APP-42",
		ProjectID: &projectID, GiteaIssueIndex: &index,
	}
	require.Equal(t, "https://gitea.example.lan/acme/app/issues/42", svc.IssueWebURL(context.Background(), issue))

	unlinked := &domain.Issue{ID: uuid.New(), WorkspaceID: workspaceID, ProjectID: &projectID}
	require.Empty(t, svc.IssueWebURL(context.Background(), unlinked), "issues not mirrored to Gitea have no URL")
}

// --- outgoing sync: the issue is created in ITS repo -----------------------

type stubOutgoingIssueRepo struct {
	repository.IssueRepo
	updated bool
}

func (r *stubOutgoingIssueRepo) Update(_ context.Context, _ *domain.Issue) error {
	r.updated = true
	return nil
}

func TestSyncIssueToGiteaCreatesInTheProjectsRepository(t *testing.T) {
	key := crypto.DeriveKey("gitea-outgoing-test")
	encryptedToken, err := crypto.Encrypt("pat", key)
	require.NoError(t, err)

	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"number": 7, "title": "hello"})
	}))
	defer server.Close()

	workspaceID := uuid.New()
	inst := &domain.GiteaInstance{
		ID: uuid.New(), WorkspaceID: workspaceID, InstanceURL: server.URL, AccessToken: encryptedToken,
	}
	repoA := &domain.GiteaRepoModel{ID: uuid.New(), InstanceID: inst.ID, WorkspaceID: workspaceID, FullName: "acme/a", IsActive: true}
	repoB := &domain.GiteaRepoModel{ID: uuid.New(), InstanceID: inst.ID, WorkspaceID: workspaceID, FullName: "acme/b", IsActive: true}
	projectB := uuid.New()
	issueRepo := &stubOutgoingIssueRepo{}

	svc := &GiteaService{
		gtRepo: &stubReposForIssue{
			inst:      inst,
			byID:      map[uuid.UUID]*domain.GiteaRepoModel{repoA.ID: repoA, repoB.ID: repoB},
			byProject: map[uuid.UUID]*domain.GiteaRepoModel{projectB: repoB},
			listed:    []domain.GiteaRepoModel{*repoA, *repoB},
		},
		issueRepo:     issueRepo,
		encryptionKey: key,
	}

	// A new Kuayle issue (no Gitea index yet) whose project maps to repo B.
	issue := &domain.Issue{
		ID: uuid.New(), WorkspaceID: workspaceID, Identifier: "APP-1",
		Title: "hello", ProjectID: &projectB, Status: domain.IssueStatusBacklog,
	}
	require.NoError(t, svc.SyncIssueToGitea(context.Background(), issue))

	require.Equal(t, "/api/v1/repos/acme/b/issues", gotPath, "must create the issue in the project's repository")
	require.NotNil(t, issue.GiteaIssueIndex)
	require.Equal(t, int64(7), *issue.GiteaIssueIndex)
	require.NotNil(t, issue.GiteaRepoID)
	require.Equal(t, repoB.ID, *issue.GiteaRepoID)
	require.True(t, issueRepo.updated)
}

// --- incoming webhooks: issues are scoped by repository --------------------

type stubScopedIssueRepo struct {
	repository.IssueRepo
	byRepo   map[uuid.UUID]*domain.Issue
	seenRepo uuid.UUID
}

func (s *stubScopedIssueRepo) GetByGiteaIssueIndex(_ context.Context, _ uuid.UUID, repoID uuid.UUID, _ int64) (*domain.Issue, error) {
	s.seenRepo = repoID
	return s.byRepo[repoID], nil
}

func (s *stubScopedIssueRepo) GetByGiteaInstanceIssueIndex(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ int64) (*domain.Issue, error) {
	return nil, nil
}

func TestFindIssueForGiteaEventScopesByRepository(t *testing.T) {
	workspaceID := uuid.New()
	inst := &domain.GiteaInstance{ID: uuid.New(), WorkspaceID: workspaceID}
	repoA := &domain.GiteaRepoModel{ID: uuid.New(), WorkspaceID: workspaceID, FullName: "acme/a"}
	repoB := &domain.GiteaRepoModel{ID: uuid.New(), WorkspaceID: workspaceID, FullName: "acme/b"}
	issueA := &domain.Issue{ID: uuid.New(), WorkspaceID: workspaceID, Identifier: "A-1"}
	issueB := &domain.Issue{ID: uuid.New(), WorkspaceID: workspaceID, Identifier: "B-1"}

	repo := &stubScopedIssueRepo{byRepo: map[uuid.UUID]*domain.Issue{repoA.ID: issueA, repoB.ID: issueB}}
	svc := &GiteaService{issueRepo: repo}

	// Both Gitea repositories have an issue with number 1.
	got := svc.findIssueForGiteaEvent(context.Background(), workspaceID, inst, repoB, 1)
	require.NotNil(t, got)
	require.Equal(t, issueB.ID, got.ID)
	require.Equal(t, repoB.ID, repo.seenRepo)

	got = svc.findIssueForGiteaEvent(context.Background(), workspaceID, inst, repoA, 1)
	require.NotNil(t, got)
	require.Equal(t, issueA.ID, got.ID)
}
