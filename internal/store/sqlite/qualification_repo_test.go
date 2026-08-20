package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestQualificationRepoInsertAndGet(t *testing.T) {
	db := newTestDB(t)
	repo := NewQualificationRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("bat_l1", 1, now)))
	entry := &domain.QualificationEntry{
		ID:               "ldg_001",
		CohortID:         "bat_l1",
		EntrySeq:         1,
		SerialNumbers:    "SN001,SN002",
		ValidationResult: domain.ValidationResultPassed,
		EnteredBy:        "exec1",
		EnteredAt:        now,
		DataVersion:      1,
	}
	require.NoError(t, repo.Insert(ctx, entry))
	got, err := repo.GetByID(ctx, "ldg_001")
	require.NoError(t, err)
	assert.Equal(t, "ldg_001", got.ID)
	assert.Equal(t, 1, got.EntrySeq)
}

func TestQualificationRepoGetByCohort(t *testing.T) {
	db := newTestDB(t)
	repo := NewQualificationRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("bat_gb", 1, now)))
	for i := 1; i <= 3; i++ {
		entry := &domain.QualificationEntry{
			ID:               "ldg_gb" + itoa2(i),
			CohortID:         "bat_gb",
			EntrySeq:         i,
			SerialNumbers:    "SN" + itoa2(i),
			ValidationResult: domain.ValidationResultPassed,
			EnteredBy:        "exec1",
			EnteredAt:        now,
		}
		require.NoError(t, repo.Insert(ctx, entry))
	}
	entries, err := repo.GetByCohort(ctx, "bat_gb")
	require.NoError(t, err)
	assert.Len(t, entries, 3)
}

func TestQualificationRepoListPagination(t *testing.T) {
	db := newTestDB(t)
	repo := NewQualificationRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	for i := 1; i <= 25; i++ {
		require.NoError(t, cohortRepo.Insert(ctx, makeCohort("bat_p"+itoa2(i), i, now)))
		entry := &domain.QualificationEntry{
			ID:               "ldg_p" + itoa2(i),
			CohortID:         "bat_p" + itoa2(i),
			EntrySeq:         i,
			SerialNumbers:    "SN" + itoa2(i),
			ValidationResult: domain.ValidationResultPassed,
			EnteredBy:        "exec1",
			EnteredAt:        now,
		}
		require.NoError(t, repo.Insert(ctx, entry))
	}
	entries, total, err := repo.List(ctx, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 25, total)
	assert.Len(t, entries, 10)
	assert.Equal(t, 1, entries[0].EntrySeq)
	entries2, _, err := repo.List(ctx, 3, 10)
	require.NoError(t, err)
	assert.Len(t, entries2, 5)
}

func TestQualificationRepoMaxEntrySeq(t *testing.T) {
	db := newTestDB(t)
	repo := NewQualificationRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	max, err := repo.MaxEntrySeq(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, max)
	require.NoError(t, cohortRepo.Insert(ctx, makeCohort("bat_m", 1, now)))
	for i := 1; i <= 5; i++ {
		entry := &domain.QualificationEntry{
			ID:               "ldg_m" + itoa2(i),
			CohortID:         "bat_m",
			EntrySeq:         i * 2,
			SerialNumbers:    "SN" + itoa2(i),
			ValidationResult: domain.ValidationResultPassed,
			EnteredBy:        "exec1",
			EnteredAt:        now,
		}
		require.NoError(t, repo.Insert(ctx, entry))
	}
	max, err = repo.MaxEntrySeq(ctx)
	require.NoError(t, err)
	assert.Equal(t, 10, max)
}

func TestQualificationRepoCount(t *testing.T) {
	db := newTestDB(t)
	repo := NewQualificationRepo(db)
	cohortRepo := NewCohortRepo(db)
	ctx := context.Background()
	now := time.Now().UTC()
	cohort := makeCohort("bat_c", 1, now)
	require.NoError(t, cohortRepo.Insert(ctx, cohort))
	for i := 1; i <= 7; i++ {
		entry := &domain.QualificationEntry{
			ID:               "ldg_c" + itoa2(i),
			CohortID:         "bat_c",
			EntrySeq:         i,
			SerialNumbers:    "SN",
			ValidationResult: domain.ValidationResultPassed,
			EnteredBy:        "e",
			EnteredAt:        now,
		}
		require.NoError(t, repo.Insert(ctx, entry))
	}
	count, err := repo.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 7, count)
}
