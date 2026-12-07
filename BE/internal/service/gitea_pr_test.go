package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/stretchr/testify/require"
)

type stubPRGiteaRepo struct {
	repository.GiteaRepo
	repo      *domain.GiteaRepoModel
	rules     map[string]*domain.GiteaAutoTransition
	lastPR    *domain.GiteaPullRequest
	lastEvent string
}

func (s *stubPRGiteaRepo) GetRepoByGiteaID(_ context.Context, _ uuid.UUID, _ int64) (*domain.GiteaRepoModel, error) {
	return s.repo, nil
}

func (s *stubPRGiteaRepo) UpsertPullRequest(_ context.Context, pr *domain.GiteaPullRequest) error {
	s.lastPR = pr
	return nil
}

func (s *stubPRGiteaRepo) GetAutoTransitionByEvent(_ context.Context, _ uuid.UUID, event string) (*domain.GiteaAutoTransition, error) {
	s.lastEvent = event
	return s.rules[event], nil
}

type stubPRIssueRepo struct {
	repository.IssueRepo
	byIdentifier map[string]*domain.Issue
	updated      []*domain.Issue
}

func (r *stubPRIssueRepo) GetByIdentifier(_ context.Context, _ uuid.UUID, identifier string) (*domain.Issue, error) {
	return r.byIdentifier[identifier], nil
}

func (r *stubPRIssueRepo) Update(_ context.Context, issue *domain.Issue) error {
	r.updated = append(r.updated, issue)
	return nil
}

func (r *stubPRIssueRepo) ListSubIssues(_ context.Context, _ uuid.UUID) ([]domain.Issue, error) {
	return nil, nil
}

func (r *stubPRIssueRepo) GetByID(_ context.Context, _ uuid.UUID) (*domain.Issue, error) { return nil, nil }

func (r *stubPRIssueRepo) CountSubIssues(_ context.Context, _ uuid.UUID) (int, int, error) {
	return 0, 0, nil
}

type stubPRStatusRepo struct {
	repository.StatusRepo
	bySlug map[string]*domain.WorkspaceStatus
}

func (r *stubPRStatusRepo) GetByWorkspaceAndSlug(_ context.Context, _ uuid.UUID, slug string) (*domain.WorkspaceStatus, error) {
	return r.bySlug[slug], nil
}

func (r *stubPRStatusRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.WorkspaceStatus, error) {
	for _, status := range r.bySlug {
		if status.ID == id {
			return status, nil
		}
	}
	return nil, nil
}

type stubPRHistoryRepo struct{ repository.IssueHistoryRepo }

func (r *stubPRHistoryRepo) Create(_ context.Context, _, _ uuid.UUID, _ string, _, _ *string) error {
	return nil
}

// Merging a PR completes the issues it references; closing it without merging
// cancels them.
func TestProcessPullRequestEventMovesLinkedIssues(t *testing.T) {
	cases := []struct {
		name       string
		merged     bool
		wantEvent  string
		wantStatus domain.IssueStatus
	}{
		{"merged PR completes the issue", true, "pr_merged", domain.IssueStatusDone},
		{"closed PR without merge cancels the issue", false, "pr_closed", domain.IssueStatusCancelled},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workspaceID := uuid.New()
			repo := &domain.GiteaRepoModel{ID: uuid.New(), WorkspaceID: workspaceID, FullName: "acme/app"}
			issue1 := &domain.Issue{ID: uuid.New(), WorkspaceID: workspaceID, Identifier: "APP-1", Status: domain.IssueStatusInReview}
			issue2 := &domain.Issue{ID: uuid.New(), WorkspaceID: workspaceID, Identifier: "APP-2", Status: domain.IssueStatusInReview}

			statuses := map[string]*domain.WorkspaceStatus{
				"done":      {ID: uuid.New(), Name: "Done", Slug: "done", Category: domain.StatusCategoryCompleted},
				"cancelled": {ID: uuid.New(), Name: "Cancelled", Slug: "cancelled", Category: domain.StatusCategoryCancelled},
			}
			gtRepo := &stubPRGiteaRepo{
				repo: repo,
				rules: map[string]*domain.GiteaAutoTransition{
					"pr_merged": {ID: uuid.New(), WorkspaceID: workspaceID, Event: "pr_merged", TargetStatus: "done", IsActive: true},
					"pr_closed": {ID: uuid.New(), WorkspaceID: workspaceID, Event: "pr_closed", TargetStatus: "cancelled", IsActive: true},
				},
			}
			issues := &stubPRIssueRepo{byIdentifier: map[string]*domain.Issue{
				"APP-1": issue1,
				"APP-2": issue2,
			}}
			svc := &GiteaService{
				gtRepo:      gtRepo,
				issueRepo:   issues,
				statusRepo:  &stubPRStatusRepo{bySlug: statuses},
				historyRepo: &stubPRHistoryRepo{},
			}

			payload, err := json.Marshal(map[string]any{
				"action": "closed",
				"number": 7,
				"pull_request": map[string]any{
					"id": 99, "number": 7, "title": "Fix APP-1", "body": "Closes APP-2",
					"state": "closed", "merged": tc.merged,
					"head": map[string]any{"ref": "fix/APP-1"},
					"user": map[string]any{"login": "alnav", "avatar_url": ""},
				},
				"repository": map[string]any{"id": 42},
			})
			require.NoError(t, err)

			require.NoError(t, svc.processPullRequestEvent(context.Background(), workspaceID, payload))

			require.Equal(t, tc.wantEvent, gtRepo.lastEvent)
			for _, issue := range []*domain.Issue{issue1, issue2} {
				require.Equal(t, tc.wantStatus, issue.Status)
				require.NotNil(t, issue.StatusID)
				require.Equal(t, statuses[string(tc.wantStatus)].ID, *issue.StatusID)
			}
			require.NotNil(t, gtRepo.lastPR)
			require.NotNil(t, gtRepo.lastPR.IssueID)
			require.Equal(t, issue1.ID, *gtRepo.lastPR.IssueID)
		})
	}
}

// Opening a PR that references an issue keeps the previous behaviour.
func TestProcessPullRequestEventOpenedMovesIssueToReview(t *testing.T) {
	workspaceID := uuid.New()
	repo := &domain.GiteaRepoModel{ID: uuid.New(), WorkspaceID: workspaceID, FullName: "acme/app"}
	issue := &domain.Issue{ID: uuid.New(), WorkspaceID: workspaceID, Identifier: "APP-1", Status: domain.IssueStatusInProgress}
	inReview := &domain.WorkspaceStatus{ID: uuid.New(), Name: "In Review", Slug: "in_review", Category: domain.StatusCategoryStarted}

	gtRepo := &stubPRGiteaRepo{repo: repo, rules: map[string]*domain.GiteaAutoTransition{
		"pr_opened": {ID: uuid.New(), WorkspaceID: workspaceID, Event: "pr_opened", TargetStatus: "in_review", IsActive: true},
	}}
	svc := &GiteaService{
		gtRepo:      gtRepo,
		issueRepo:   &stubPRIssueRepo{byIdentifier: map[string]*domain.Issue{"APP-1": issue}},
		statusRepo:  &stubPRStatusRepo{bySlug: map[string]*domain.WorkspaceStatus{"in_review": inReview}},
		historyRepo: &stubPRHistoryRepo{},
	}

	payload, err := json.Marshal(map[string]any{
		"action": "opened",
		"number": 7,
		"pull_request": map[string]any{
			"id": 99, "number": 7, "title": "Fix APP-1", "state": "open",
			"head": map[string]any{"ref": "fix/APP-1"},
			"user": map[string]any{"login": "alnav", "avatar_url": ""},
		},
		"repository": map[string]any{"id": 42},
	})
	require.NoError(t, err)

	require.NoError(t, svc.processPullRequestEvent(context.Background(), workspaceID, payload))
	require.Equal(t, "pr_opened", gtRepo.lastEvent)
	require.Equal(t, domain.IssueStatusInReview, issue.Status)
	require.NotNil(t, issue.StatusID)
	require.Equal(t, inReview.ID, *issue.StatusID)
}
