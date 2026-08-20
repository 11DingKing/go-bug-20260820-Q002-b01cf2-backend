package deadletter

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

type mockRepo struct {
	mu           sync.Mutex
	failures     map[string]*domain.PermanentFailure
	byEntity     map[string]string // "type:id" -> failure id
	requeueCalls []requeueCall
	insertErr    error
	requeueErr   error
}

type requeueCall struct {
	FailureID  string
	EntityType string
	EntityID   string
	Now        time.Time
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		failures: make(map[string]*domain.PermanentFailure),
		byEntity: make(map[string]string),
	}
}

func (m *mockRepo) Insert(ctx context.Context, f *domain.PermanentFailure) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.insertErr != nil {
		return m.insertErr
	}
	cp := *f
	m.failures[f.ID] = &cp
	m.byEntity[f.EntityType+":"+f.EntityID] = f.ID
	return nil
}

func (m *mockRepo) GetByID(ctx context.Context, id string) (*domain.PermanentFailure, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.failures[id]
	if !ok {
		return nil, fmt.Errorf("%w", domain.ErrPermanentFailure)
	}
	cp := *f
	return &cp, nil
}

func (m *mockRepo) GetActiveByEntity(ctx context.Context, entityType, entityID string) (*domain.PermanentFailure, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byEntity[entityType+":"+entityID]
	if !ok {
		return nil, fmt.Errorf("%w", domain.ErrPermanentFailure)
	}
	f := m.failures[id]
	if f.Status == domain.FailureStatusRetried {
		return nil, fmt.Errorf("%w", domain.ErrPermanentFailure)
	}
	cp := *f
	return &cp, nil
}

func (m *mockRepo) List(ctx context.Context, status domain.FailureStatus, page, pageSize int) ([]domain.PermanentFailure, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 50
	}
	var all []domain.PermanentFailure
	for _, f := range m.failures {
		if status == "" || f.Status == status {
			cp := *f
			all = append(all, cp)
		}
	}
	total := len(all)
	offset := (page - 1) * pageSize
	if offset >= total {
		return nil, total, nil
	}
	end := offset + pageSize
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}

func (m *mockRepo) Requeue(ctx context.Context, failureID string, entityType string, entityID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.requeueErr != nil {
		return m.requeueErr
	}
	m.requeueCalls = append(m.requeueCalls, requeueCall{failureID, entityType, entityID, now})
	f, ok := m.failures[failureID]
	if ok {
		f.Status = domain.FailureStatusManualRetryPending
		f.UpdatedAt = now
	}
	return nil
}

type stubIDGen struct{ counter int }

func (s *stubIDGen) NewID() string {
	s.counter++
	return "flr_test_" + fmt.Sprintf("%d", s.counter)
}

func testBaseTime() time.Time {
	return time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC)
}

func TestBuryCreatesDeadLetter(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo, &stubIDGen{}, domain.NewMockClock(testBaseTime()))
	f, err := svc.Bury(context.Background(), BuryRequest{
		EntityType: EntityCallback, EntityID: "cbk_1", LastError: "timeout", Attempts: 5,
	})
	require.NoError(t, err)
	assert.Equal(t, "cbk_1", f.EntityID)
	assert.Equal(t, domain.FailureStatusDeadLetter, f.Status)
	assert.Equal(t, 5, f.Attempts)
}

func TestBuryDedupReturnsExistingActive(t *testing.T) {
	repo := newMockRepo()
	idGen := &stubIDGen{}
	svc := NewService(repo, idGen, domain.NewMockClock(testBaseTime()))
	first, err := svc.Bury(context.Background(), BuryRequest{
		EntityType: EntityOperation, EntityID: "tsk_1", LastError: "boom", Attempts: 3,
	})
	require.NoError(t, err)
	require.Len(t, repo.failures, 1)
	second, err := svc.Bury(context.Background(), BuryRequest{
		EntityType: EntityOperation, EntityID: "tsk_1", LastError: "boom again", Attempts: 3,
	})
	require.NoError(t, err)
	assert.Equal(t, first.ID, second.ID, "dedup should return the same record")
	assert.Len(t, repo.failures, 1, "no duplicate should be inserted")
	assert.Equal(t, 1, idGen.counter, "id generator called once")
}

func TestBuryRejectsEmptyEntity(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo, &stubIDGen{}, domain.NewMockClock(testBaseTime()))
	_, err := svc.Bury(context.Background(), BuryRequest{EntityType: "", EntityID: ""})
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrValidationFailed)
}

func TestRequeueResetsSourceTransactionally(t *testing.T) {
	repo := newMockRepo()
	clock := domain.NewMockClock(testBaseTime())
	svc := NewService(repo, &stubIDGen{}, clock)
	failure, err := svc.Bury(context.Background(), BuryRequest{
		EntityType: EntityCallback, EntityID: "cbk_99", LastError: "exhausted", Attempts: 5,
	})
	require.NoError(t, err)
	result, err := svc.Requeue(context.Background(), failure.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.FailureStatusManualRetryPending, result.Status)
	require.Len(t, repo.requeueCalls, 1)
	call := repo.requeueCalls[0]
	assert.Equal(t, failure.ID, call.FailureID)
	assert.Equal(t, string(EntityCallback), call.EntityType)
	assert.Equal(t, "cbk_99", call.EntityID)
}

func TestRequeueRejectsTerminalFailure(t *testing.T) {
	repo := newMockRepo()
	clock := domain.NewMockClock(testBaseTime())
	svc := NewService(repo, &stubIDGen{}, clock)
	failure, err := svc.Bury(context.Background(), BuryRequest{
		EntityType: EntityOperation, EntityID: "tsk_5", LastError: "dead", Attempts: 3,
	})
	require.NoError(t, err)
	failure.MarkRetried(clock.Now())
	repo.failures[failure.ID] = failure
	_, err = svc.Requeue(context.Background(), failure.ID)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrPermanentFailure)
	assert.Empty(t, repo.requeueCalls, "no requeue should be attempted")
}

func TestRequeuePropagatesTransactionError(t *testing.T) {
	repo := newMockRepo()
	clock := domain.NewMockClock(testBaseTime())
	svc := NewService(repo, &stubIDGen{}, clock)
	failure, err := svc.Bury(context.Background(), BuryRequest{
		EntityType: EntityCallback, EntityID: "cbk_x", LastError: "dead", Attempts: 5,
	})
	require.NoError(t, err)
	repo.requeueErr = errors.New("tx conflict")
	_, err = svc.Requeue(context.Background(), failure.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deadletter requeue tx")
}

func TestListPaginatesDeadLetters(t *testing.T) {
	repo := newMockRepo()
	clock := domain.NewMockClock(testBaseTime())
	svc := NewService(repo, &stubIDGen{}, clock)
	for i := 0; i < 3; i++ {
		_, err := svc.Bury(context.Background(), BuryRequest{
			EntityType: EntityCallback, EntityID: "cbk_" + string(rune('A'+i)), LastError: "e", Attempts: 5,
		})
		require.NoError(t, err)
	}
	items, total, err := svc.List(context.Background(), "", 1, 2)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Len(t, items, 2, "page size 2 returns at most 2")
}
