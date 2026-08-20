package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestCohortRepoInsertAndGet(t *testing.T) {
	db := newTestDB(t)
	repo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	cohort := makeCohort("bat_001", 1, now)
	require.NoError(t, repo.Insert(ctx, cohort))
	got, err := repo.GetByID(ctx, "bat_001")
	require.NoError(t, err)
	assert.Equal(t, cohort.ID, got.ID)
	assert.Equal(t, cohort.OrganizerCode, got.OrganizerCode)
	assert.Equal(t, cohort.TrainingSeq, got.TrainingSeq)
	assert.Equal(t, cohort.Status, got.Status)
}

func TestCohortRepoGetNotFound(t *testing.T) {
	db := newTestDB(t)
	repo := NewCohortRepo(db)
	_, err := repo.GetByID(context.Background(), "nonexistent")
	require.Error(t, err)
}

func TestCohortRepoUpdateStatus(t *testing.T) {
	db := newTestDB(t)
	repo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)
	cohort := makeCohort("bat_002", 2, now)
	require.NoError(t, repo.Insert(ctx, cohort))
	require.NoError(t, repo.UpdateStatus(ctx, "bat_002", domain.CohortStatusQueued, now.Add(time.Second)))
	got, err := repo.GetByID(ctx, "bat_002")
	require.NoError(t, err)
	assert.Equal(t, domain.CohortStatusQueued, got.Status)
}

func TestCohortRepoListByStatus(t *testing.T) {
	db := newTestDB(t)
	repo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	for i := 1; i <= 3; i++ {
		b := makeCohort("bat_l"+itoa2(i), i, now)
		b.Status = domain.CohortStatusQueued
		require.NoError(t, repo.Insert(ctx, b))
	}
	cohorts, err := repo.ListByStatus(ctx, domain.CohortStatusQueued)
	require.NoError(t, err)
	assert.Len(t, cohorts, 3)
}

func TestCohortRepoListPendingReschedule(t *testing.T) {
	db := newTestDB(t)
	repo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	b1 := makeCohort("bat_r1", 1, now)
	b1.Status = domain.CohortStatusVerified
	require.NoError(t, repo.Insert(ctx, b1))
	b2 := makeCohort("bat_r2", 2, now)
	b2.Status = domain.CohortStatusProcessing
	require.NoError(t, repo.Insert(ctx, b2))
	b3 := makeCohort("bat_r3", 3, now)
	b3.Status = domain.CohortStatusEntered
	require.NoError(t, repo.Insert(ctx, b3))
	pending, err := repo.ListPendingReschedule(ctx)
	require.NoError(t, err)
	assert.Len(t, pending, 2)
}

func TestCohortRepoCountByStatus(t *testing.T) {
	db := newTestDB(t)
	repo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	for i := 1; i <= 5; i++ {
		b := makeCohort("bat_c"+itoa2(i), i, now)
		require.NoError(t, repo.Insert(ctx, b))
	}
	count, err := repo.CountByStatus(ctx, domain.CohortStatusReceived)
	require.NoError(t, err)
	assert.Equal(t, 5, count)
}

func itoa2(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
