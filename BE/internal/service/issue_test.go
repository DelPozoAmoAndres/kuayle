package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/dto"
	"github.com/kuayle/kuayle-backend/internal/realtime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// --- Mocks ---

type mockIssueRepo struct {
	mock.Mock
}

func (m *mockIssueRepo) Create(ctx context.Context, tx *sqlx.Tx, issue *domain.Issue) error {
	args := m.Called(ctx, tx, issue)
	return args.Error(0)
}

func (m *mockIssueRepo) NextNumber(ctx context.Context, tx *sqlx.Tx, workspaceID uuid.UUID, prefix string) (int, error) {
	args := m.Called(ctx, tx, workspaceID, prefix)
	return args.Int(0), args.Error(1)
}

func (m *mockIssueRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Issue, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Issue), args.Error(1)
}

func (m *mockIssueRepo) GetByIdentifier(ctx context.Context, workspaceID uuid.UUID, identifier string) (*domain.Issue, error) {
	args := m.Called(ctx, workspaceID, identifier)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Issue), args.Error(1)
}

func (m *mockIssueRepo) List(ctx context.Context, workspaceID uuid.UUID, params dto.IssueFilterParams) ([]domain.Issue, int, error) {
	args := m.Called(ctx, workspaceID, params)
	return args.Get(0).([]domain.Issue), args.Int(1), args.Error(2)
}

func (m *mockIssueRepo) Update(ctx context.Context, issue *domain.Issue) error {
	args := m.Called(ctx, issue)
	return args.Error(0)
}

func (m *mockIssueRepo) UpdateProjectKey(ctx context.Context, tx *sqlx.Tx, issueID uuid.UUID, projectID *uuid.UUID, number int, identifier string) error {
	args := m.Called(ctx, tx, issueID, projectID, number, identifier)
	return args.Error(0)
}

func (m *mockIssueRepo) Delete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockIssueRepo) SetLabels(ctx context.Context, issueID uuid.UUID, labelIDs []uuid.UUID) error {
	args := m.Called(ctx, issueID, labelIDs)
	return args.Error(0)
}

func (m *mockIssueRepo) GetLabels(ctx context.Context, issueID uuid.UUID) ([]domain.Label, error) {
	args := m.Called(ctx, issueID)
	return args.Get(0).([]domain.Label), args.Error(1)
}

func (m *mockIssueRepo) GetLabelsForIssues(ctx context.Context, issueIDs []uuid.UUID) (map[uuid.UUID][]domain.Label, error) {
	args := m.Called(ctx, issueIDs)
	return args.Get(0).(map[uuid.UUID][]domain.Label), args.Error(1)
}

func (m *mockIssueRepo) ListSubIssues(ctx context.Context, parentID uuid.UUID) ([]domain.Issue, error) {
	args := m.Called(ctx, parentID)
	return args.Get(0).([]domain.Issue), args.Error(1)
}

func (m *mockIssueRepo) CountSubIssues(ctx context.Context, parentID uuid.UUID) (int, int, error) {
	args := m.Called(ctx, parentID)
	return args.Int(0), args.Int(1), args.Error(2)
}

func (m *mockIssueRepo) CountSubIssuesForIssues(ctx context.Context, issueIDs []uuid.UUID) (map[uuid.UUID]domain.SubIssueCount, error) {
	args := m.Called(ctx, issueIDs)
	return args.Get(0).(map[uuid.UUID]domain.SubIssueCount), args.Error(1)
}

func (m *mockIssueRepo) WouldCreateCycle(ctx context.Context, issueID, parentID uuid.UUID) (bool, error) {
	args := m.Called(ctx, issueID, parentID)
	return args.Bool(0), args.Error(1)
}

func (m *mockIssueRepo) CycleIsActive(ctx context.Context, cycleID uuid.UUID) (bool, error) {
	args := m.Called(ctx, cycleID)
	return args.Bool(0), args.Error(1)
}

func (m *mockIssueRepo) BulkUpdate(ctx context.Context, workspaceID uuid.UUID, issueIDs []uuid.UUID, status *string, priority *int, assigneeID *uuid.UUID, statusID *uuid.UUID) (int, error) {
	args := m.Called(ctx, workspaceID, issueIDs, status, priority, assigneeID, statusID)
	return args.Int(0), args.Error(1)
}

func (m *mockIssueRepo) BulkDelete(ctx context.Context, workspaceID uuid.UUID, issueIDs []uuid.UUID) (int, error) {
	args := m.Called(ctx, workspaceID, issueIDs)
	return args.Int(0), args.Error(1)
}

func (m *mockIssueRepo) SetAssignees(ctx context.Context, issueID uuid.UUID, userIDs []uuid.UUID) error {
	args := m.Called(ctx, issueID, userIDs)
	return args.Error(0)
}

func (m *mockIssueRepo) GetAssignees(ctx context.Context, issueID uuid.UUID) ([]uuid.UUID, error) {
	args := m.Called(ctx, issueID)
	return args.Get(0).([]uuid.UUID), args.Error(1)
}

func (m *mockIssueRepo) GetAssigneesForIssues(ctx context.Context, issueIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	args := m.Called(ctx, issueIDs)
	return args.Get(0).(map[uuid.UUID][]uuid.UUID), args.Error(1)
}

func (m *mockIssueRepo) BeginTx(ctx context.Context) (*sqlx.Tx, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*sqlx.Tx), args.Error(1)
}

func (m *mockIssueRepo) GetByGiteaIssueIndex(ctx context.Context, workspaceID uuid.UUID, giteaRepoID uuid.UUID, issueIndex int64) (*domain.Issue, error) {
	args := m.Called(ctx, workspaceID, giteaRepoID, issueIndex)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Issue), args.Error(1)
}

func (m *mockIssueRepo) GetByGiteaInstanceIssueIndex(ctx context.Context, workspaceID uuid.UUID, instanceID uuid.UUID, issueIndex int64) (*domain.Issue, error) {
	args := m.Called(ctx, workspaceID, instanceID, issueIndex)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Issue), args.Error(1)
}

type mockNotificationRepo struct {
	mock.Mock
}

func (m *mockNotificationRepo) Create(ctx context.Context, n *domain.Notification) error {
	args := m.Called(ctx, n)
	return args.Error(0)
}

func (m *mockNotificationRepo) CreateOrRefresh(ctx context.Context, n *domain.Notification, window time.Duration) error {
	args := m.Called(ctx, n, window)
	return args.Error(0)
}

func (m *mockNotificationRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Notification, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Notification), args.Error(1)
}

func (m *mockNotificationRepo) ListByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.Notification, error) {
	args := m.Called(ctx, userID, limit, offset)
	return args.Get(0).([]domain.Notification), args.Error(1)
}

func (m *mockNotificationRepo) ListSnoozed(ctx context.Context, userID uuid.UUID) ([]domain.Notification, error) {
	args := m.Called(ctx, userID)
	return args.Get(0).([]domain.Notification), args.Error(1)
}

func (m *mockNotificationRepo) ListArchived(ctx context.Context, userID uuid.UUID, limit int) ([]domain.Notification, error) {
	args := m.Called(ctx, userID, limit)
	return args.Get(0).([]domain.Notification), args.Error(1)
}

func (m *mockNotificationRepo) Update(ctx context.Context, n *domain.Notification) error {
	args := m.Called(ctx, n)
	return args.Error(0)
}

func (m *mockNotificationRepo) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	args := m.Called(ctx, userID)
	return args.Error(0)
}

func (m *mockNotificationRepo) UnreadCount(ctx context.Context, userID uuid.UUID) (int, error) {
	args := m.Called(ctx, userID)
	return args.Int(0), args.Error(1)
}

type mockIssueHistoryRepo struct {
	mock.Mock
}

func (m *mockIssueHistoryRepo) Create(ctx context.Context, issueID, userID uuid.UUID, field string, oldValue, newValue *string) error {
	args := m.Called(ctx, issueID, userID, field, oldValue, newValue)
	return args.Error(0)
}

func (m *mockIssueHistoryRepo) ListByIssue(ctx context.Context, issueID uuid.UUID) ([]domain.IssueHistory, error) {
	args := m.Called(ctx, issueID)
	return args.Get(0).([]domain.IssueHistory), args.Error(1)
}

type mockStatusRepo struct {
	mock.Mock
}

func (m *mockStatusRepo) Create(ctx context.Context, status *domain.WorkspaceStatus) error {
	args := m.Called(ctx, status)
	return args.Error(0)
}

func (m *mockStatusRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.WorkspaceStatus, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.WorkspaceStatus), args.Error(1)
}

func (m *mockStatusRepo) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.WorkspaceStatus, error) {
	args := m.Called(ctx, ids)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]domain.WorkspaceStatus), args.Error(1)
}

func (m *mockStatusRepo) GetByWorkspaceAndSlug(ctx context.Context, workspaceID uuid.UUID, slug string) (*domain.WorkspaceStatus, error) {
	args := m.Called(ctx, workspaceID, slug)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.WorkspaceStatus), args.Error(1)
}

func (m *mockStatusRepo) ListByWorkspace(ctx context.Context, workspaceID uuid.UUID) ([]domain.WorkspaceStatus, error) {
	args := m.Called(ctx, workspaceID)
	return args.Get(0).([]domain.WorkspaceStatus), args.Error(1)
}

func (m *mockStatusRepo) Update(ctx context.Context, status *domain.WorkspaceStatus) error {
	args := m.Called(ctx, status)
	return args.Error(0)
}

func (m *mockStatusRepo) Delete(ctx context.Context, id uuid.UUID) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockStatusRepo) NextPosition(ctx context.Context, workspaceID uuid.UUID) (int, error) {
	args := m.Called(ctx, workspaceID)
	return args.Int(0), args.Error(1)
}

// --- Helpers ---

func newTestNotifSvc() *NotificationService {
	return NewNotificationService(new(mockNotificationRepo))
}

// --- Tests ---

func TestIssueService_GetByIdentifier(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	issue := &domain.Issue{
		ID:         uuid.New(),
		Identifier: "ENG-1",
		Title:      "Test Issue",
	}

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-1").Return(issue, nil)

	result, err := svc.GetByIdentifier(ctx, wsID, "ENG-1")

	assert.NoError(t, err)
	assert.Equal(t, issue, result)
}

func TestIssueService_List(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	params := dto.IssueFilterParams{Status: "todo"}
	issues := []domain.Issue{
		{ID: uuid.New(), Title: "Issue 1"},
		{ID: uuid.New(), Title: "Issue 2"},
	}

	issueRepo.On("List", ctx, wsID, params).Return(issues, 2, nil)

	result, total, err := svc.List(ctx, wsID, params)

	assert.NoError(t, err)
	assert.Len(t, result, 2)
	assert.Equal(t, 2, total)
}

func TestIssueService_Delete(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	issueID := uuid.New()
	issue := &domain.Issue{
		ID:          issueID,
		WorkspaceID: wsID,
		Identifier:  "ENG-1",
	}

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-1").Return(issue, nil)
	issueRepo.On("Delete", ctx, issueID).Return(nil)
	issueRepo.On("GetAssignees", ctx, issueID).Return([]uuid.UUID{}, nil)

	err := svc.Delete(ctx, wsID, uuid.Nil, "ENG-1")

	assert.NoError(t, err)
	issueRepo.AssertExpectations(t)
}

func TestIssueService_Delete_NotFound(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-999").Return(nil, nil)

	err := svc.Delete(ctx, wsID, uuid.Nil, "ENG-999")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "issue not found")
}

func TestIssueService_Update(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	userID := uuid.New()
	issueID := uuid.New()
	issue := &domain.Issue{
		ID:          issueID,
		WorkspaceID: wsID,
		Identifier:  "ENG-1",
		Title:       "Old Title",
		Status:      domain.IssueStatusBacklog,
		Priority:    domain.PriorityNone,
	}

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-1").Return(issue, nil)
	issueRepo.On("Update", ctx, mock.AnythingOfType("*domain.Issue")).Return(nil)
	issueRepo.On("GetAssignees", ctx, issueID).Return([]uuid.UUID{}, nil)
	statusRepo.On("GetByWorkspaceAndSlug", ctx, wsID, "todo").Return(nil, nil)

	newTitle := "New Title"
	newStatus := "todo"
	historyRepo.On("Create", ctx, issueID, userID, "title", mock.AnythingOfType("*string"), &newTitle).Return(nil)
	historyRepo.On("Create", ctx, issueID, userID, "status", mock.AnythingOfType("*string"), &newStatus).Return(nil)

	req := dto.UpdateIssueRequest{
		Title:  &newTitle,
		Status: &newStatus,
	}

	result, err := svc.Update(ctx, wsID, userID, "ENG-1", req)

	assert.NoError(t, err)
	assert.Equal(t, "New Title", result.Title)
	assert.Equal(t, domain.IssueStatusTodo, result.Status)
}

func TestIssueService_Update_NoOpDescriptionDoesNotNotify(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	notifRepo := new(mockNotificationRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, NewNotificationService(notifRepo), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	userID := uuid.New()
	issueID := uuid.New()
	description := "<p>same</p>"
	issue := &domain.Issue{ID: issueID, WorkspaceID: wsID, Identifier: "ENG-1", Title: "Issue", Description: &description}

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-1").Return(issue, nil)
	issueRepo.On("Update", ctx, mock.AnythingOfType("*domain.Issue")).Return(nil)

	result, err := svc.Update(ctx, wsID, userID, "ENG-1", dto.UpdateIssueRequest{Description: &description})

	assert.NoError(t, err)
	assert.Equal(t, description, *result.Description)
	historyRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	notifRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	notifRepo.AssertNotCalled(t, "CreateOrRefresh", mock.Anything, mock.Anything, mock.Anything)
	issueRepo.AssertExpectations(t)
}

func TestIssueService_Update_ConsolidatesFieldNotifications(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	notifRepo := new(mockNotificationRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, NewNotificationService(notifRepo), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	userID := uuid.New()
	assigneeID := uuid.New()
	issueID := uuid.New()
	issue := &domain.Issue{ID: issueID, WorkspaceID: wsID, Identifier: "ENG-1", Title: "Old Title", Status: domain.IssueStatusBacklog, AssigneeID: &assigneeID}

	newTitle := "New Title"
	newStatus := "todo"
	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-1").Return(issue, nil)
	issueRepo.On("Update", ctx, mock.AnythingOfType("*domain.Issue")).Return(nil)
	issueRepo.On("GetAssignees", ctx, issueID).Return([]uuid.UUID{}, nil)
	statusRepo.On("GetByWorkspaceAndSlug", ctx, wsID, "todo").Return(nil, nil)
	historyRepo.On("Create", ctx, issueID, userID, "title", mock.AnythingOfType("*string"), &newTitle).Return(nil)
	historyRepo.On("Create", ctx, issueID, userID, "status", mock.AnythingOfType("*string"), &newStatus).Return(nil)
	notifRepo.On("CreateOrRefresh", ctx, mock.MatchedBy(func(n *domain.Notification) bool {
		return n.UserID == assigneeID && n.WorkspaceID == wsID && n.IssueID != nil && *n.IssueID == issueID && n.Type == "issue_updated" && n.Title == "ENG-1 updated: title, status"
	}), issueUpdateNotificationWindow).Return(nil).Once()

	_, err := svc.Update(ctx, wsID, userID, "ENG-1", dto.UpdateIssueRequest{Title: &newTitle, Status: &newStatus})

	assert.NoError(t, err)
	notifRepo.AssertExpectations(t)
	issueRepo.AssertExpectations(t)
	historyRepo.AssertExpectations(t)
}

func TestIssueService_Update_MentionNotificationStaysSeparate(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	notifRepo := new(mockNotificationRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, NewNotificationService(notifRepo), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	userID := uuid.New()
	assigneeID := uuid.New()
	mentionedID := uuid.New()
	issueID := uuid.New()
	oldDescription := "<p>old</p>"
	newDescription := `<p><span data-type="mention" data-id="` + mentionedID.String() + `">@user</span></p>`
	issue := &domain.Issue{ID: issueID, WorkspaceID: wsID, Identifier: "ENG-1", Title: "Issue", Description: &oldDescription, AssigneeID: &assigneeID}

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-1").Return(issue, nil)
	issueRepo.On("Update", ctx, mock.AnythingOfType("*domain.Issue")).Return(nil)
	issueRepo.On("GetAssignees", ctx, issueID).Return([]uuid.UUID{}, nil)
	historyRepo.On("Create", ctx, issueID, userID, "description", mock.AnythingOfType("*string"), mock.AnythingOfType("*string")).Return(nil)
	notifRepo.On("CreateOrRefresh", ctx, mock.MatchedBy(func(n *domain.Notification) bool {
		return n.UserID == assigneeID && n.Type == "issue_updated"
	}), issueUpdateNotificationWindow).Return(nil).Once()
	notifRepo.On("Create", ctx, mock.MatchedBy(func(n *domain.Notification) bool {
		return n.UserID == mentionedID && n.Type == "mentioned"
	})).Return(nil).Once()

	_, err := svc.Update(ctx, wsID, userID, "ENG-1", dto.UpdateIssueRequest{Description: &newDescription})

	assert.NoError(t, err)
	notifRepo.AssertExpectations(t)
	issueRepo.AssertExpectations(t)
	historyRepo.AssertExpectations(t)
}

func TestIssueService_Update_SetParent(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	userID := uuid.New()
	issueID := uuid.New()
	parentID := uuid.New()
	issue := &domain.Issue{ID: issueID, WorkspaceID: wsID, Identifier: "ENG-2", Title: "Child"}
	parent := &domain.Issue{ID: parentID, WorkspaceID: wsID, Identifier: "ENG-1", Title: "Parent"}
	parentIDString := parentID.String()

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-2").Return(issue, nil)
	issueRepo.On("GetByID", ctx, parentID).Return(parent, nil)
	issueRepo.On("WouldCreateCycle", ctx, issueID, parentID).Return(false, nil)
	issueRepo.On("Update", ctx, mock.AnythingOfType("*domain.Issue")).Return(nil)
	issueRepo.On("GetAssignees", ctx, issueID).Return([]uuid.UUID{}, nil)
	historyRepo.On("Create", ctx, issueID, userID, "parent", mock.AnythingOfType("*string"), mock.AnythingOfType("*string")).Return(nil)

	result, err := svc.Update(ctx, wsID, userID, "ENG-2", dto.UpdateIssueRequest{ParentID: &parentIDString})

	assert.NoError(t, err)
	assert.NotNil(t, result.ParentID)
	assert.Equal(t, parentID, *result.ParentID)
	issueRepo.AssertExpectations(t)
	historyRepo.AssertExpectations(t)
}

func TestIssueService_Update_RejectsSelfParent(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	userID := uuid.New()
	issueID := uuid.New()
	issue := &domain.Issue{ID: issueID, WorkspaceID: wsID, Identifier: "ENG-1", Title: "Issue"}
	parentIDString := issueID.String()

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-1").Return(issue, nil)

	_, err := svc.Update(ctx, wsID, userID, "ENG-1", dto.UpdateIssueRequest{ParentID: &parentIDString})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "own parent")
	issueRepo.AssertExpectations(t)
}

func TestIssueService_Update_RejectsParentCycle(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	userID := uuid.New()
	issueID := uuid.New()
	parentID := uuid.New()
	issue := &domain.Issue{ID: issueID, WorkspaceID: wsID, Identifier: "ENG-1", Title: "Issue"}
	parent := &domain.Issue{ID: parentID, WorkspaceID: wsID, Identifier: "ENG-2", Title: "Descendant"}
	parentIDString := parentID.String()

	issueRepo.On("GetByIdentifier", ctx, wsID, "ENG-1").Return(issue, nil)
	issueRepo.On("GetByID", ctx, parentID).Return(parent, nil)
	issueRepo.On("WouldCreateCycle", ctx, issueID, parentID).Return(true, nil)

	_, err := svc.Update(ctx, wsID, userID, "ENG-1", dto.UpdateIssueRequest{ParentID: &parentIDString})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cycle")
	issueRepo.AssertExpectations(t)
}

func TestIssueService_BulkUpdate_SetsStatus(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	wsID := uuid.New()
	userID := uuid.New()
	issueID := uuid.New()
	statusID := uuid.New()
	statusIDString := statusID.String()
	issue := &domain.Issue{ID: issueID, WorkspaceID: wsID}

	issueRepo.On("BulkUpdate", ctx, wsID, []uuid.UUID{issueID}, (*string)(nil), (*int)(nil), (*uuid.UUID)(nil), &statusID).Return(1, nil)
	issueRepo.On("GetByID", ctx, issueID).Return(issue, nil)
	issueRepo.On("GetAssignees", ctx, issueID).Return([]uuid.UUID{}, nil)

	updated, err := svc.BulkUpdate(ctx, wsID, userID, dto.BulkUpdateIssueRequest{
		IssueIDs: []string{issueID.String()},
		StatusID: &statusIDString,
	})

	assert.NoError(t, err)
	assert.Equal(t, 1, updated)
	issueRepo.AssertExpectations(t)
}

func TestIssueService_GetLabels(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	issueID := uuid.New()
	labels := []domain.Label{
		{ID: uuid.New(), Name: "Bug", Color: "#ff0000"},
	}

	issueRepo.On("GetLabels", ctx, issueID).Return(labels, nil)

	result, err := svc.GetLabels(ctx, issueID)

	assert.NoError(t, err)
	assert.Len(t, result, 1)
	assert.Equal(t, "Bug", result[0].Name)
}

func TestIssueService_GetHistory(t *testing.T) {
	issueRepo := new(mockIssueRepo)
	historyRepo := new(mockIssueHistoryRepo)
	hub := realtime.NewHub()
	statusRepo := new(mockStatusRepo)
	svc := NewIssueService(issueRepo, statusRepo, historyRepo, hub, newTestNotifSvc(), nil, nil)

	ctx := context.Background()
	issueID := uuid.New()
	history := []domain.IssueHistory{
		{ID: uuid.New(), Field: "status"},
	}

	historyRepo.On("ListByIssue", ctx, issueID).Return(history, nil)

	result, err := svc.GetHistory(ctx, issueID)

	assert.NoError(t, err)
	assert.Len(t, result, 1)
}
