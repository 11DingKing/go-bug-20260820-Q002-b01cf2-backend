package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestCapacityRepoGetReturnsDefault(t *testing.T) {
	db := newTestDB(t)
	repo := NewCapacityRepo(db)
	usage, err := repo.Get(context.Background(), "2026-08-19")
	require.NoError(t, err)
	assert.Equal(t, 0, usage.Used)
	assert.Equal(t, 1000, usage.Limit)
}

func TestCapacityRepoIncrementUsed(t *testing.T) {
	db := newTestDB(t)
	repo := NewCapacityRepo(db)
	ctx := context.Background()
	require.NoError(t, repo.IncrementUsed(ctx, "2026-08-19"))
	require.NoError(t, repo.IncrementUsed(ctx, "2026-08-19"))
	usage, err := repo.Get(ctx, "2026-08-19")
	require.NoError(t, err)
	assert.Equal(t, 2, usage.Used)
}

func TestCapacityRepoIncrementAndDecrementQueued(t *testing.T) {
	db := newTestDB(t)
	repo := NewCapacityRepo(db)
	ctx := context.Background()
	require.NoError(t, repo.IncrementQueued(ctx, "2026-08-19"))
	require.NoError(t, repo.IncrementQueued(ctx, "2026-08-19"))
	require.NoError(t, repo.IncrementQueued(ctx, "2026-08-19"))
	usage, err := repo.Get(ctx, "2026-08-19")
	require.NoError(t, err)
	assert.Equal(t, 3, usage.Queued)
	require.NoError(t, repo.DecrementQueued(ctx, "2026-08-19"))
	usage, err = repo.Get(ctx, "2026-08-19")
	require.NoError(t, err)
	assert.Equal(t, 2, usage.Queued)
}

func TestCapacityRepoUpsert(t *testing.T) {
	db := newTestDB(t)
	repo := NewCapacityRepo(db)
	ctx := context.Background()
	usage := domain.NewCapacityUsage("2026-08-19", 500)
	usage.Used = 100
	usage.Queued = 20
	require.NoError(t, repo.Upsert(ctx, usage))
	got, err := repo.Get(ctx, "2026-08-19")
	require.NoError(t, err)
	assert.Equal(t, 100, got.Used)
	assert.Equal(t, 20, got.Queued)
	assert.Equal(t, 500, got.Limit)
}
