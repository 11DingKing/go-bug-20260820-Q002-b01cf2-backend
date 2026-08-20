package shard

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestManifestStoreSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	ms := NewManifestStore(dir)
	ctx := context.Background()
	now := time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC)
	m := &ShardManifest{
		ShardID:   "shard_test_01",
		DateKey:   "2026-08-19",
		StepCount: 5,
		Checksum:  "abc123",
		Status:    ManifestStatusActive,
		FilePath:  filepath.Join(dir, "2026-08-19", "shard_test_01.jsonl"),
		CreatedAt: now,
	}
	require.NoError(t, ms.Save(ctx, m))
	loaded, err := ms.Load(ctx, "shard_test_01", "2026-08-19")
	require.NoError(t, err)
	assert.Equal(t, "shard_test_01", loaded.ShardID)
	assert.Equal(t, 5, loaded.StepCount)
	assert.Equal(t, "abc123", loaded.Checksum)
}

func TestManifestStoreListByDate(t *testing.T) {
	dir := t.TempDir()
	ms := NewManifestStore(dir)
	ctx := context.Background()
	now := time.Now().UTC()
	for i := 1; i <= 3; i++ {
		m := &ShardManifest{
			ShardID:   "shard_l" + string(rune('0'+i)),
			DateKey:   "2026-08-19",
			StepCount: i,
			Checksum:  "c",
			Status:    ManifestStatusActive,
			FilePath:  "f",
			CreatedAt: now.Add(time.Duration(i) * time.Minute),
		}
		require.NoError(t, ms.Save(ctx, m))
	}
	manifests, err := ms.ListByDate(ctx, "2026-08-19")
	require.NoError(t, err)
	assert.Len(t, manifests, 3)
	assert.True(t, manifests[0].CreatedAt.Before(manifests[1].CreatedAt))
}

func TestRecoveryVerifyAllNoCorruption(t *testing.T) {
	dir := t.TempDir()
	clock := domain.NewMockClock(time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC))
	w := NewWriter(dir, clock)
	ctx := context.Background()
	ms := NewManifestStore(dir)
	content := StepContent{
		StepID:     "doc_rc_ok",
		CohortID:   "bat_ok",
		DocType:    "packing_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"v":1}`),
	}
	result, err := w.Write(ctx, content)
	require.NoError(t, err)
	manifest, err := w.SealShard(ctx, result.ShardID, result.DateKey)
	require.NoError(t, err)
	require.NoError(t, ms.Save(ctx, manifest))
	rc := NewRecovery(dir)
	reports, err := rc.VerifyAll(ctx)
	require.NoError(t, err)
	assert.Empty(t, reports)
}

func TestRecoveryDetectsCorruptedShard(t *testing.T) {
	dir := t.TempDir()
	clock := domain.NewMockClock(time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC))
	w := NewWriter(dir, clock)
	ctx := context.Background()
	ms := NewManifestStore(dir)
	content := StepContent{
		StepID:     "doc_rc_corr",
		CohortID:   "bat_corr",
		DocType:    "packing_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"v":1}`),
	}
	result, err := w.Write(ctx, content)
	require.NoError(t, err)
	manifest, err := w.SealShard(ctx, result.ShardID, result.DateKey)
	require.NoError(t, err)
	require.NoError(t, ms.Save(ctx, manifest))
	shardPath := filepath.Join(dir, result.DateKey, result.ShardID+".jsonl")
	require.NoError(t, os.WriteFile(shardPath, []byte("corrupted data"), 0o644))
	rc := NewRecovery(dir)
	reports, err := rc.VerifyAll(ctx)
	require.NoError(t, err)
	require.Len(t, reports, 1)
	assert.True(t, reports[0].Skipped)
	assert.Contains(t, reports[0].Reason, "checksum")
}

func TestRecoveryDetectsMissingShardFile(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	ms := NewManifestStore(dir)
	now := time.Now().UTC()
	m := &ShardManifest{
		ShardID:   "shard_missing",
		DateKey:   "2026-08-19",
		StepCount: 1,
		Checksum:  "c",
		Status:    ManifestStatusSealed,
		FilePath:  filepath.Join(dir, "2026-08-19", "shard_missing.jsonl"),
		CreatedAt: now,
	}
	require.NoError(t, ms.Save(ctx, m))
	rc := NewRecovery(dir)
	reports, err := rc.VerifyAll(ctx)
	require.NoError(t, err)
	require.Len(t, reports, 1)
	assert.Contains(t, reports[0].Reason, "missing")
}

func TestRecoverySkipCorrupted(t *testing.T) {
	dir := t.TempDir()
	clock := domain.NewMockClock(time.Date(2026, 8, 19, 8, 0, 0, 0, time.UTC))
	w := NewWriter(dir, clock)
	ctx := context.Background()
	ms := NewManifestStore(dir)
	content := StepContent{
		StepID:     "doc_skip",
		CohortID:   "bat_skip",
		DocType:    "packing_list",
		Format:     "json",
		RawContent: json.RawMessage(`{"v":1}`),
	}
	result, err := w.Write(ctx, content)
	require.NoError(t, err)
	manifest, err := w.SealShard(ctx, result.ShardID, result.DateKey)
	require.NoError(t, err)
	require.NoError(t, ms.Save(ctx, manifest))
	shardPath := filepath.Join(dir, result.DateKey, result.ShardID+".jsonl")
	require.NoError(t, os.WriteFile(shardPath, []byte("corrupt"), 0o644))
	rc := NewRecovery(dir)
	reports, err := rc.VerifyAll(ctx)
	require.NoError(t, err)
	require.Len(t, reports, 1)
	err = rc.SkipCorrupted(ctx, &reports[0])
	require.NoError(t, err)
	loaded, err := ms.Load(ctx, result.ShardID, result.DateKey)
	require.NoError(t, err)
	assert.Equal(t, ManifestStatusCorrupted, loaded.Status)
}
